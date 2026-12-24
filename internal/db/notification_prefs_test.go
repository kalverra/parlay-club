package db_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationPrefsDefaultToNoStoredOverrides(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")

	prefs, err := store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Empty(t, prefs)
}

func TestSetNotificationPrefStoresOnlyDifferencesFromDefault(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")

	// Default-on kind: turning it off stores a row; turning it back on deletes it.
	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "ready", false, true))
	prefs, err := store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"ready": false}, prefs)

	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "ready", true, true))
	prefs, err = store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Empty(t, prefs)

	// Default-off kind: opting in stores a row; setting the default back deletes it.
	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "friend_pick", true, false))
	prefs, err = store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"friend_pick": true}, prefs)

	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "friend_pick", false, false))
	prefs, err = store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Empty(t, prefs)
}

func TestNotificationPrefsLeaveAnotherUserUntouched(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")

	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "ready", false, true))

	adaPrefs, err := store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"ready": false}, adaPrefs)

	samPrefs, err := store.NotificationPrefs(t.Context(), sam.ID)
	require.NoError(t, err)
	assert.Empty(t, samPrefs, "another person's settings stay at the defaults")

	all, err := store.NotificationPrefsForUsers(t.Context(), []int64{ada.ID, sam.ID})
	require.NoError(t, err)
	assert.Equal(t, map[int64]map[string]bool{
		ada.ID: {"ready": false},
	}, all)
}

func TestNotificationPrefsCascadeWithTheirUser(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	require.NoError(t, store.SetNotificationPref(t.Context(), ada.ID, "ready", false, true))

	_, err := database.ExecContext(t.Context(), "DELETE FROM users WHERE id = ?", ada.ID)
	require.NoError(t, err)

	prefs, err := store.NotificationPrefs(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.Empty(t, prefs)
}
