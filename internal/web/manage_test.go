package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestSlipPageHasSecondaryManageLink(t *testing.T) {
	t.Parallel()

	fix := newSlipFixture(t, 1)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fix.slip.ID), nil)
	rec := httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d/manage"`, fix.slip.ID))
	assert.Contains(t, body, "Manage slip")

	// Live mode keeps the Manage slip link inside the secondary details block.
	now := time.Now().UTC()
	liveGame, err := fix.store.UpsertGame(t.Context(), db.Game{
		ID:         "game-live-1",
		WeekID:     fix.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "BUF",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Buffalo Bills",
		HomeESPNID: "12",
		AwayESPNID: "2",
		Kickoff:    now.Add(-30 * time.Minute).Truncate(time.Second),
		Status:     db.GameLive,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	gameID := liveGame.ID
	_, err = fix.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fix.slip.ID,
		UserID:     fix.user.ID,
		GameID:     &gameID,
		MarketType: "spread",
		Selection:  "KC -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fix.store.SetSlipStatus(t.Context(), fix.slip.ID, db.SlipLocked))

	reqLive := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fix.slip.ID), nil)
	recLive := httptest.NewRecorder()
	fix.handler.ServeHTTP(recLive, reqLive)

	require.Equal(t, http.StatusOK, recLive.Code)
	liveBody := recLive.Body.String()
	assert.Contains(t, liveBody, `data-live-secondary`)
	assert.Contains(t, liveBody, fmt.Sprintf(`href="/slips/%d/manage"`, fix.slip.ID))
}

func TestManageSlipPageStatesAndAccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	fix := newSlipFixtureAt(t, 2, func() time.Time { return now })

	bob, err := fix.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fix.store.JoinByToken(t.Context(), bob.ID, fix.group.InviteToken)
	require.NoError(t, err)

	g1, err := fix.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-sun-1",
		WeekID:     fix.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "BUF",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Buffalo Bills",
		HomeESPNID: "12",
		AwayESPNID: "2",
		Kickoff:    now.Add(3 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	_, err = fix.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-sun-2",
		WeekID:     fix.week.ID,
		HomeTeam:   "DAL",
		AwayTeam:   "PHI",
		HomeName:   "Dallas Cowboys",
		AwayName:   "Philadelphia Eagles",
		HomeESPNID: "6",
		AwayESPNID: "21",
		Kickoff:    now.Add(6 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	// Add a leg for Ada on g1 so Ada and g1 are locked in the manage form.
	g1ID := g1.ID
	_, err = fix.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fix.slip.ID,
		UserID:     fix.user.ID,
		GameID:     &g1ID,
		MarketType: "spread",
		Selection:  "KC -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	t.Run("non-group member gets 404", func(t *testing.T) {
		t.Parallel()
		f := newSlipFixtureAt(t, 2, func() time.Time { return now })
		otherUser, err := f.store.CreateUserWithIdentity(t.Context(), "Eve", "eve2@example.com", "google-eve2", "")
		require.NoError(t, err)
		otherGroup, err := f.store.Create(t.Context(), otherUser.ID, "Outsider Club")
		require.NoError(t, err)
		otherSlip, err := f.store.CreateSlip(
			t.Context(),
			otherGroup.ID,
			f.week.ID,
			nil,
			"Outsider Slip",
			db.SlateScopeFullWeek,
			1,
			[]int64{otherUser.ID},
		)
		require.NoError(t, err)

		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, fmt.Sprintf("/slips/%d/manage", otherSlip.ID)},
			{http.MethodPost, fmt.Sprintf("/slips/%d/rename", otherSlip.ID)},
			{http.MethodPost, fmt.Sprintf("/slips/%d/settings", otherSlip.ID)},
			{http.MethodPost, fmt.Sprintf("/slips/%d/delete", otherSlip.ID)},
		} {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s", tc.method, tc.path)
		}
	})

	t.Run("OPEN slip shows locked member and game badges", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", fix.slip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		fix.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "Manage Week 9")
		assert.Contains(t, body, fmt.Sprintf(`action="/slips/%d/rename"`, fix.slip.ID))
		assert.Contains(t, body, fmt.Sprintf(`action="/slips/%d/settings"`, fix.slip.ID))
		assert.Contains(t, body, "1 leg")
		assert.Contains(t, body, "Has legs")
		assert.Contains(t, body, fmt.Sprintf(`<input type="hidden" name="member_id" value="%d">`, fix.user.ID))
		assert.Contains(t, body, `<input type="hidden" name="game_id" value="g-sun-1">`)
		assert.NotContains(t, body, `data-ack-recurring`)
	})

	t.Run("recurring group OPEN slip shows warning and ack checkbox", func(t *testing.T) {
		t.Parallel()
		sched, err := fix.store.CreateGroupSlipSchedule(
			t.Context(),
			fix.group.ID,
			"Sunday Club",
			db.SlateScopeSundayMain,
			2,
		)
		require.NoError(t, err)
		recSlip, err := fix.store.CreateSlip(
			t.Context(),
			fix.group.ID,
			fix.week.ID,
			&sched.ID,
			"Sunday Club",
			db.SlateScopeSundayMain,
			2,
			[]int64{fix.user.ID, bob.ID},
		)
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", recSlip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		fix.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "Renames only this week")
		assert.Contains(t, body, `data-ack-recurring`)
		assert.Contains(t, body, "Recurring group slip")
	})

	t.Run("LOCKED slip shows read-only summary and reopen form", func(t *testing.T) {
		t.Parallel()
		lockedSlip, err := fix.store.CreateSlip(
			t.Context(),
			fix.group.ID,
			fix.week.ID,
			nil,
			"Locked Slip",
			db.SlateScopeFullWeek,
			1,
			[]int64{fix.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fix.store.SetSlipStatus(t.Context(), lockedSlip.ID, db.SlipLocked))
		placedAt := now
		require.NoError(t, fix.store.SetSlipMemberPlaced(t.Context(), lockedSlip.ID, fix.user.ID, &placedAt))

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", lockedSlip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		fix.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, fmt.Sprintf(`action="/slips/%d/settings"`, lockedSlip.ID))
		assert.Contains(t, body, fmt.Sprintf(`action="/slips/%d/reopen"`, lockedSlip.ID))
		assert.Contains(t, body, "1 member already placed this slip (Ada). Reopen to edit anyway?")
	})

	t.Run("GRADED slip shows Record Book locked note", func(t *testing.T) {
		t.Parallel()
		gradedSlip, err := fix.store.CreateSlip(
			t.Context(),
			fix.group.ID,
			fix.week.ID,
			nil,
			"Graded Slip",
			db.SlateScopeFullWeek,
			1,
			[]int64{fix.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fix.store.SetSlipStatus(t.Context(), gradedSlip.ID, db.SlipGraded))

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", gradedSlip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		fix.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "Settings are locked for Record Book history.")
		assert.NotContains(t, body, fmt.Sprintf(`action="/slips/%d/reopen"`, gradedSlip.ID))
	})
}

func TestRenameSlipHandler(t *testing.T) {
	t.Parallel()

	fix := newSlipFixture(t, 1)

	// Valid rename on OPEN slip.
	form := url.Values{"name": {"Sunday Special"}}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/rename", fix.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Slip name saved.")
	got, err := fix.store.SlipByID(t.Context(), fix.slip.ID)
	require.NoError(t, err)
	assert.Equal(t, "Sunday Special", got.Name)

	// Rename still works when GRADED.
	require.NoError(t, fix.store.SetSlipStatus(t.Context(), fix.slip.ID, db.SlipGraded))

	form = url.Values{"name": {"Graded Classic"}}
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/rename", fix.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	got, err = fix.store.SlipByID(t.Context(), fix.slip.ID)
	require.NoError(t, err)
	assert.Equal(t, "Graded Classic", got.Name)

	// Blank name returns 422.
	form = url.Values{"name": {"   "}}
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/rename", fix.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), db.ErrSlipNameRequired.Error())
}

func TestUpdateSlipSettingsHandlerAndReminderSync(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	fix := newSlipFixtureAt(t, 1, func() time.Time { return now })

	bob, err := fix.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fix.store.JoinByToken(t.Context(), bob.ID, fix.group.InviteToken)
	require.NoError(t, err)

	_, err = fix.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-1",
		WeekID:     fix.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "BUF",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Buffalo Bills",
		HomeESPNID: "12",
		AwayESPNID: "2",
		Kickoff:    now.Add(3 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	_, err = fix.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-2",
		WeekID:     fix.week.ID,
		HomeTeam:   "DAL",
		AwayTeam:   "PHI",
		HomeName:   "Dallas Cowboys",
		AwayName:   "Philadelphia Eagles",
		HomeESPNID: "6",
		AwayESPNID: "21",
		Kickoff:    now.Add(6 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	// Manage page settings form must not carry a hidden name input that could
	// overwrite a concurrent rename.
	getReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/manage", fix.slip.ID), nil,
	)
	getRec := httptest.NewRecorder()
	fix.handler.ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	assert.NotContains(t, getRec.Body.String(), `<input type="hidden" name="name"`)

	// Concurrent rename while the Manage page is open.
	_, err = fix.store.UpdateSlipName(t.Context(), fix.slip.ID, "Renamed Mid-Edit")
	require.NoError(t, err)

	// Change legs_per_member and members without changing scope or posting name:
	// preserves the concurrent rename and triggers no reminder sync.
	form := url.Values{
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(fix.user.ID, 10), strconv.FormatInt(bob.ID, 10)},
		"slate_scope":     {string(db.SlateScopeFullWeek)},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/settings", fix.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Slip settings saved.")
	assert.Equal(t, 0, fix.reminders.calls)
	afterSettings, err := fix.store.SlipByID(t.Context(), fix.slip.ID)
	require.NoError(t, err)
	assert.Equal(t, "Renamed Mid-Edit", afterSettings.Name)

	// Change scope to custom with g-1: syncs reminders.
	form = url.Values{
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(fix.user.ID, 10), strconv.FormatInt(bob.ID, 10)},
		"slate_scope":     {string(db.SlateScopeCustom)},
		"game_id":         {"g-1"},
	}
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/settings", fix.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, fix.reminders.calls)
	updated, err := fix.store.SlipByID(t.Context(), fix.slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeCustom, updated.SlateScope)
	assert.Equal(t, []string{"g-1"}, updated.GameIDs)

	// Recurring group slip requires ack_recurring=1.
	sched, err := fix.store.CreateGroupSlipSchedule(
		t.Context(),
		fix.group.ID,
		"Sunday Club",
		db.SlateScopeSundayMain,
		2,
	)
	require.NoError(t, err)
	recSlip, err := fix.store.CreateSlip(
		t.Context(),
		fix.group.ID,
		fix.week.ID,
		&sched.ID,
		"Sunday Club",
		db.SlateScopeSundayMain,
		2,
		[]int64{fix.user.ID, bob.ID},
	)
	require.NoError(t, err)

	form = url.Values{
		"name":            {recSlip.Name},
		"legs_per_member": {"3"},
		"member_id":       {strconv.FormatInt(fix.user.ID, 10), strconv.FormatInt(bob.ID, 10)},
		"slate_scope":     {string(db.SlateScopeSundayMain)},
	}
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/settings", recSlip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "Confirm that you want to edit")

	form.Set("ack_recurring", "1")
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/settings", recSlip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	fix.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	gotRec, err := fix.store.SlipByID(t.Context(), recSlip.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, gotRec.LegsPerMember)
}

func TestManageSlipDeleteTiersAndFlow(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	t.Run("low-tier throwaway open one-off deletes in one step and clears share link", func(t *testing.T) {
		t.Parallel()
		fix := newSlipFixtureAt(t, 1, func() time.Time { return now })
		token, err := fix.store.EnsureSlipShareToken(t.Context(), fix.slip.ID)
		require.NoError(t, err)

		// Manage page renders low-tier delete card without Danger zone.
		getReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", fix.slip.ID),
			nil,
		)
		getRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(getRec, getReq)
		require.Equal(t, http.StatusOK, getRec.Code)
		getBody := getRec.Body.String()
		assert.Contains(t, getBody, `data-delete-low`)
		assert.Contains(t, getBody, fmt.Sprintf(`hx-post="/slips/%d/rename"`, fix.slip.ID))
		assert.Contains(t, getBody, fmt.Sprintf(`hx-post="/slips/%d/settings"`, fix.slip.ID))
		assert.Contains(t, getBody, fmt.Sprintf(`hx-post="/slips/%d/delete"`, fix.slip.ID))
		assert.NotContains(t, getBody, `data-danger-zone`)
		assert.NotContains(t, getBody, `name="confirm_name"`)

		// Delete succeeds without confirm_name and redirects to group week.
		delReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/delete", fix.slip.ID),
			strings.NewReader(""),
		)
		delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		delRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(delRec, delReq)
		require.Equal(t, http.StatusSeeOther, delRec.Code)
		assert.Equal(t, fmt.Sprintf("/groups/%d/week", fix.group.ID), delRec.Header().Get("Location"))

		// Deleted slip and its share token both return 404.
		slipReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fix.slip.ID),
			nil,
		)
		slipRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(slipRec, slipReq)
		assert.Equal(t, http.StatusNotFound, slipRec.Code)

		shareReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/"+token, nil)
		shareRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(shareRec, shareReq)
		assert.Equal(t, http.StatusNotFound, shareRec.Code)
	})

	t.Run("unused closed recurring slip renders low-tier delete and stays skipped for the week", func(t *testing.T) {
		t.Parallel()
		fix := newSlipFixtureAt(t, 1, func() time.Time { return now })
		bob, err := fix.store.CreateUserWithIdentity(t.Context(), "Bob", "bob-closed@example.com", "google-bob-c", "")
		require.NoError(t, err)
		_, err = fix.store.JoinByToken(t.Context(), bob.ID, fix.group.InviteToken)
		require.NoError(t, err)

		// Past kickoff game so the slip is closed (both members short of legs, no games left).
		_, err = fix.store.UpsertGame(t.Context(), db.Game{
			ID:         "g-past-1",
			WeekID:     fix.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    now.Add(-2 * time.Hour),
			Status:     db.GameFinal,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		sched, err := fix.store.CreateGroupSlipSchedule(
			t.Context(),
			fix.group.ID,
			"Closed Club",
			db.SlateScopeFullWeek,
			1,
		)
		require.NoError(t, err)
		recSlip, err := fix.store.CreateSlip(
			t.Context(),
			fix.group.ID,
			fix.week.ID,
			&sched.ID,
			"Closed Club",
			db.SlateScopeFullWeek,
			1,
			[]int64{fix.user.ID, bob.ID},
		)
		require.NoError(t, err)

		getReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", recSlip.ID),
			nil,
		)
		getRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(getRec, getReq)
		require.Equal(t, http.StatusOK, getRec.Code)
		assert.Contains(t, getRec.Body.String(), `data-delete-low`)
		assert.Contains(t, getRec.Body.String(), "Closed slip")

		// HTMX delete returns 200 with HX-Redirect.
		delReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/delete", recSlip.ID),
			strings.NewReader(""),
		)
		delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		delReq.Header.Set("Hx-Request", "true")
		delRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(delRec, delReq)
		require.Equal(t, http.StatusOK, delRec.Code)
		assert.Equal(t, fmt.Sprintf("/groups/%d/week", fix.group.ID), delRec.Header().Get("Hx-Redirect"))

		// Visiting the group's week overview does not recreate the skipped recurring slip.
		weekReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/groups/%d/week", fix.group.ID),
			nil,
		)
		weekRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(weekRec, weekReq)
		require.Equal(t, http.StatusOK, weekRec.Code)
		weekSlips, err := fix.store.SlipsForWeek(t.Context(), fix.group.ID, fix.week.ID)
		require.NoError(t, err)
		for _, s := range weekSlips {
			assert.NotEqual(t, "Closed Club", s.Name)
		}
	})

	t.Run("high-tier danger zone requires typed slip name and rejects stale tier race", func(t *testing.T) {
		t.Parallel()
		fix := newSlipFixtureAt(t, 1, func() time.Time { return now })
		bob, err := fix.store.CreateUserWithIdentity(t.Context(), "Bob", "bob-race@example.com", "google-bob-r", "")
		require.NoError(t, err)
		_, err = fix.store.JoinByToken(t.Context(), bob.ID, fix.group.InviteToken)
		require.NoError(t, err)
		require.NoError(t, fix.store.AddSlipMember(t.Context(), fix.slip.ID, bob.ID))

		// Initially TierLow (no other legs).
		getReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", fix.slip.ID),
			nil,
		)
		getRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(getRec, getReq)
		require.Equal(t, http.StatusOK, getRec.Code)
		assert.Contains(t, getRec.Body.String(), `data-delete-low`)

		// Bob adds a leg before Ada submits delete -> TierHigh now applies.
		_, err = fix.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     fix.slip.ID,
			UserID:     bob.ID,
			MarketType: "spread",
			Selection:  "BUF +3.5",
			Odds:       -110,
		})
		require.NoError(t, err)

		// Empty confirm_name fails 422 and re-renders Danger zone.
		emptyReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/delete", fix.slip.ID),
			strings.NewReader(""),
		)
		emptyReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		emptyRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(emptyRec, emptyReq)
		require.Equal(t, http.StatusUnprocessableEntity, emptyRec.Code)
		emptyBody := emptyRec.Body.String()
		assert.Contains(t, emptyBody, `data-danger-zone`)
		assert.Contains(t, emptyBody, "type the slip name to confirm deletion")
		assert.Contains(t, emptyBody, "Includes 1 leg added by other members.")

		// Matching confirm_name (case-insensitive + whitespace) succeeds.
		form := url.Values{"confirm_name": {"  " + strings.ToLower(fix.slip.Name) + "  "}}
		okReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/delete", fix.slip.ID),
			strings.NewReader(form.Encode()),
		)
		okReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		okRec := httptest.NewRecorder()
		fix.handler.ServeHTTP(okRec, okReq)
		require.Equal(t, http.StatusSeeOther, okRec.Code)
		assert.Equal(t, fmt.Sprintf("/groups/%d/week", fix.group.ID), okRec.Header().Get("Location"))
	})

	t.Run("locked, live, and graded slips render danger zone with blast-radius details", func(t *testing.T) {
		t.Parallel()
		fix := newSlipFixtureAt(t, 1, func() time.Time { return now })
		liveGame, err := fix.store.UpsertGame(t.Context(), db.Game{
			ID:         "g-live-del",
			WeekID:     fix.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    now.Add(-20 * time.Minute),
			Status:     db.GameLive,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		gID := liveGame.ID
		_, err = fix.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     fix.slip.ID,
			UserID:     fix.user.ID,
			GameID:     &gID,
			MarketType: "spread",
			Selection:  "KC -3.5",
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fix.store.SetSlipStatus(t.Context(), fix.slip.ID, db.SlipLocked))

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", fix.slip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		fix.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-danger-zone`)
		assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/reopen"`, fix.slip.ID))
		assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/delete"`, fix.slip.ID))
		assert.Contains(t, body, "Live slip:")

		require.NoError(t, fix.store.SetSlipStatus(t.Context(), fix.slip.ID, db.SlipGraded))
		reqGraded := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/manage", fix.slip.ID),
			nil,
		)
		recGraded := httptest.NewRecorder()
		fix.handler.ServeHTTP(recGraded, reqGraded)
		require.Equal(t, http.StatusOK, recGraded.Code)
		gradedBody := recGraded.Body.String()
		assert.Contains(t, gradedBody, `data-danger-zone`)
		assert.Contains(t, gradedBody, "Settled slip:")
		assert.Contains(t, gradedBody, "Record Book stats and results")
	})
}
