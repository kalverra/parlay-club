package push_test

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/push"
)

func TestAlertTypesMatchTheSettingsTable(t *testing.T) {
	t.Parallel()

	expected := []struct {
		kind      push.AlertKind
		label     string
		defaultOn bool
	}{
		{kind: push.AlertNewSlip, label: "New slips", defaultOn: true},
		{kind: push.AlertReminder, label: "Kickoff reminders", defaultOn: true},
		{kind: push.AlertReady, label: "Ready to place", defaultOn: true},
		{kind: push.AlertMyResult, label: "My results", defaultOn: true},
		{kind: push.AlertFriendPick, label: "Friends' picks", defaultOn: false},
		{kind: push.AlertFriendLeg, label: "Friends' legs", defaultOn: false},
	}
	require.Len(t, push.AlertTypes, len(expected))
	for i, want := range expected {
		got := push.AlertTypes[i]
		assert.Equal(t, want.kind, got.Kind)
		assert.Equal(t, want.label, got.Label)
		assert.Equal(t, want.defaultOn, got.DefaultOn)
		assert.NotEmpty(t, got.Help, "%s needs help text", want.kind)

		found, ok := push.AlertTypeFor(want.kind)
		require.True(t, ok)
		assert.Equal(t, got, found)
	}
	_, ok := push.AlertTypeFor("made_up")
	assert.False(t, ok, "an unknown kind has no alert type")
}

func TestSendToUsersFiltersEachAlertTypeByItsSetting(t *testing.T) {
	t.Parallel()

	for _, alert := range push.AlertTypes {
		t.Run(string(alert.Kind), func(t *testing.T) {
			t.Parallel()

			store := newStore(t)
			recorder, handler := recordPushRequests(nil)
			server := httptest.NewServer(handler)
			t.Cleanup(server.Close)
			user := newUser(t, store, "Ada")
			storeSubscriptions(t, store, user, server.URL+"/device")
			service := serviceForServer(t, store, 0)

			sent := func() int {
				before := len(recorder.snapshot())
				service.SendToUsers(t.Context(), []int64{user.ID}, push.Message{
					Kind:  alert.Kind,
					Title: "Sunday Slate",
				})
				return len(recorder.snapshot()) - before
			}
			wantDefault := 0
			if alert.DefaultOn {
				wantDefault = 1
			}
			assert.Equal(t, wantDefault, sent(), "no stored rows use the default")

			opposite := !alert.DefaultOn
			require.NoError(t, store.SetNotificationPref(
				t.Context(), user.ID, string(alert.Kind), opposite, alert.DefaultOn))
			assert.Equal(t, 1-wantDefault, sent(), "the opposite setting flips the send")

			require.NoError(t, store.SetNotificationPref(
				t.Context(), user.ID, string(alert.Kind), alert.DefaultOn, alert.DefaultOn))
			assert.Equal(t, wantDefault, sent(), "choosing the default again clears the override")
		})
	}
}

func TestSendToUsersLeavesAnotherPersonsAlertSettingsAlone(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), ada.ID, string(push.AlertReady), false, true))
	require.NoError(t, store.SetNotificationPref(
		t.Context(), sam.ID, string(push.AlertFriendPick), true, false))
	service := serviceForServer(t, store, 0)

	service.SendToUsers(t.Context(), []int64{ada.ID, sam.ID}, push.Message{
		Kind:  push.AlertReady,
		Title: "Sunday Slate",
	})
	assert.ElementsMatch(t, []string{"/sam"}, sentPaths(recorder),
		"Ada muted ready; Sam's settings leave him subscribed")

	before := len(recorder.snapshot())
	service.SendToUsers(t.Context(), []int64{ada.ID, sam.ID}, push.Message{
		Kind:  push.AlertFriendPick,
		Title: "Sunday Slate",
	})
	requests := recorder.snapshot()[before:]
	require.Len(t, requests, 1)
	assert.Equal(t, "/sam", requests[0].Path,
		"Sam opted into friends' picks; Ada's settings leave her at the default")
}

func TestSendToUsersEmptyKindAlwaysSendsRegardlessOfSettings(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	user := newUser(t, store, "Ada")
	storeSubscriptions(t, store, user, server.URL+"/device")
	for _, alert := range push.AlertTypes {
		require.NoError(t, store.SetNotificationPref(
			t.Context(), user.ID, string(alert.Kind), !alert.DefaultOn, alert.DefaultOn))
	}
	service := serviceForServer(t, store, 0)

	service.SendToUsers(t.Context(), []int64{user.ID}, push.Message{
		Title: "Sunday Slate",
		Body:  "Notifications are on for this device.",
	})

	assert.Len(t, recorder.snapshot(), 1, "Send test has no kind and always goes through")
}

func TestSendToUsersFallsBackToDefaultsWhenPrefsReadFails(t *testing.T) {
	t.Parallel()

	store, database := dbtest.OpenStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	user := newUser(t, store, "Ada")
	storeSubscriptions(t, store, user, server.URL+"/device")

	var logBuf bytes.Buffer
	service := push.New(store, zerolog.New(&logBuf), testKeys(t), push.Options{
		Subject: "https://parlay.example.com",
	})
	_, err := database.ExecContext(t.Context(), "DROP TABLE notification_prefs")
	require.NoError(t, err)

	service.SendToUsers(t.Context(), []int64{user.ID}, push.Message{
		Kind:  push.AlertMyResult,
		Title: "Sunday Slate",
	})
	assert.Len(t, recorder.snapshot(), 1, "a default-on alert still sends when prefs cannot be read")

	service.SendToUsers(t.Context(), []int64{user.ID}, push.Message{
		Kind:  push.AlertFriendPick,
		Title: "Sunday Slate",
	})
	assert.Len(t, recorder.snapshot(), 1, "a default-off alert stays off when prefs cannot be read")
	assert.Contains(t, logBuf.String(), "load notification prefs")
}
