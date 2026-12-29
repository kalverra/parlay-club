package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestWeeklyRecapEmptyStateAndInvalidWeek(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, f.store, f.user, &f.group, time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC), spy)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/recap", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Weekly Club Recap")
	assert.Contains(t, body, "No settled weeks yet.")
	assert.Empty(t, spy.calls, "GET /recap must not trigger metered refresh calls")

	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequestWithContext(ctx, http.MethodGet, "/recap?week=abc", nil))
	assert.Equal(t, http.StatusBadRequest, bad.Code)

	zero := httptest.NewRecorder()
	handler.ServeHTTP(zero, httptest.NewRequestWithContext(ctx, http.MethodGet, "/recap?week=0", nil))
	assert.Equal(t, http.StatusBadRequest, zero.Code)

	// Entry links must not appear when no settled weeks exist.
	weekRec := httptest.NewRecorder()
	handler.ServeHTTP(
		weekRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/groups/%d/week", f.group.ID), nil),
	)
	require.Equal(t, http.StatusOK, weekRec.Code)
	assert.NotContains(t, weekRec.Body.String(), "data-recap-link")

	rbRec := httptest.NewRecorder()
	handler.ServeHTTP(rbRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record", nil))
	require.Equal(t, http.StatusOK, rbRec.Code)
	assert.NotContains(t, rbRec.Body.String(), "data-recap-link")
}

func TestWeeklyRecapNoGroup(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, f.store, f.user, nil, time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC), spy)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/recap", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Join or create a group to see its Weekly Club Recap.")
	assert.Empty(t, spy.calls)
}

func TestWeeklyRecapCrossModeAwardsIsolationAndEntryLinks(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	otherGroup, err := f.store.Create(ctx, bob.ID, "Other Crew")
	require.NoError(t, err)

	// Week 1 settled (older)
	wk1, err := f.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	wk1Slip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk1.ID, nil, "Week 1 Heater", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	wk1Leg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: wk1Slip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "KC ML", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, wk1Leg.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, wk1Slip.ID, parlay.Won, db.SlipGraded))

	// Week 2 settled (newest) for f.group: Co-Op lost with snapshot swing + sole killer, Versus won, Pick-Em graded.
	wk2, err := f.store.UpsertWeek(ctx, 2026, 2, 2)
	require.NoError(t, err)

	coopSlip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk2.ID, nil, "Week 2 Sunday Sweat", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	l1, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: coopSlip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "BUF ML", Odds: 130,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, l1.ID, parlay.Won, f.user.Name))
	l2, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: coopSlip.ID, UserID: bob.ID, MarketType: "ML", Selection: "NYJ ML", Odds: 110,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, l2.ID, parlay.Lost, bob.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, coopSlip.ID, parlay.Lost, db.SlipGraded))

	// Personal wager must NEVER render on /recap.
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: coopSlip.ID, UserID: f.user.ID, Stake: 420.69, Odds: 300})
	require.NoError(t, err)

	t0 := time.Date(2026, 9, 20, 17, 0, 0, 0, time.UTC)
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, coopSlip.ID, t0.Add(time.Hour), []db.LiveProbSeriesSample{
		{PreGameProb: 0.25, AnchorAt: t0, Prob: 0.88, State: "LIVE", ClockLabel: "Q4 2:10"},
	}))
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, coopSlip.ID, t0.Add(2*time.Hour), []db.LiveProbSeriesSample{
		{Prob: 0.12, State: "LIVE", ClockLabel: "Q4 0:42", EventNote: "4th & goal interception"},
	}))

	// Versus match on wk2 where Ada beats The House.
	vsSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		wk2.ID,
		nil,
		"Week 2 Versus Duel",
		db.SlateScopeFullWeek,
		1,
		[]int64{f.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	vlAda, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: vsSlip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "PHI ML", Odds: 150,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, vlAda.ID, parlay.Won, f.user.Name))
	vlBob, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: vsSlip.ID, UserID: bob.ID, MarketType: "ML", Selection: "DAL ML", Odds: 140,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, vlBob.ID, parlay.Lost, bob.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, vsSlip.ID, parlay.Won, db.SlipGraded))

	// Pick-Em pick on wk2.
	game := db.Game{
		ID:       "wk2-recap-g1",
		WeekID:   wk2.ID,
		HomeTeam: "KC",
		AwayTeam: "BAL",
		Kickoff:  t0,
		Status:   db.GameFinal,
	}
	_, err = f.store.UpsertGame(ctx, game)
	require.NoError(t, err)
	pick, err := f.store.UpsertPickEmPick(ctx, f.group.ID, wk2.ID, game.ID, f.user.ID, "KC", t0)
	require.NoError(t, err)
	_, err = f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{{ID: pick.ID, Result: parlay.Won}})
	require.NoError(t, err)

	// Foreign group settled week 3 must not leak and must 404 when requested.
	wk3, err := f.store.UpsertWeek(ctx, 2026, 2, 3)
	require.NoError(t, err)
	otherSlip, err := f.store.CreateSlip(
		ctx, otherGroup.ID, wk3.ID, nil, "Secret Foreign Slip", db.SlateScopeFullWeek, 1, []int64{bob.ID},
	)
	require.NoError(t, err)
	require.NoError(t, f.store.SetSlipGrade(ctx, otherSlip.ID, parlay.Won, db.SlipGraded))

	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, f.store, f.user, &f.group, t0.Add(24*time.Hour), spy)

	// Default /recap loads wk2 (newest settled week for f.group).
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/recap", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, "Week 2 Recap")
	assert.Contains(t, body, "Week 2 Sunday Sweat")
	assert.Contains(t, body, "Week 2 Versus Duel")
	assert.Contains(t, body, "Pick-Em")
	assert.Contains(t, body, "Brutal Beat")
	assert.Contains(t, body, "Terrorist of the Week")
	assert.Contains(t, body, "House Slayer")
	assert.Contains(t, body, "4th & goal interception")
	assert.Contains(t, body, "NYJ ML")
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, "21% implied")
	assert.Contains(t, body, "+383")
	assert.Contains(t, body, "40% implied")
	assert.Contains(t, body, "+150")
	assert.NotContains(t, body, "Secret Foreign Slip")
	assert.NotContains(t, body, "420.69", "personal wagers must not render on /recap")
	assert.NotContains(t, body, "$420", "personal wagers must not render on /recap")

	// Verify #recap-share-card and Share Recap button.
	assert.Contains(t, body, `data-share-card-image`)
	assert.Contains(t, body, `data-share-target="#recap-share-card"`)
	assert.Contains(t, body, fmt.Sprintf(`data-share-filename="recap-week-%d.png"`, wk2.ID))
	assert.Contains(t, body, `data-share-feedback="#recap-share-feedback"`)
	assert.Contains(t, body, `id="recap-share-feedback"`)
	assert.Contains(t, body, "Share Recap")

	recapCardStart := strings.Index(body, `id="recap-share-card"`)
	require.NotEqual(t, -1, recapCardStart, "expected #recap-share-card in response")
	// Grab the full #recap-share-card block up to the closing </section> of the page.
	pageEnd := strings.LastIndex(body, `</section>`)
	require.Greater(t, pageEnd, recapCardStart)
	recapCard := body[recapCardStart:pageEnd]
	assert.Contains(t, recapCard, "Sunday Parlay Club")
	assert.Contains(t, recapCard, "Week 2 Recap")
	assert.Contains(t, recapCard, "Brutal Beat")
	assert.Contains(t, recapCard, "House Slayer")
	assert.NotContains(t, recapCard, "420.69", "personal wagers must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, "$420", "personal wagers must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, `<form`, "admin/navigation forms must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, `/manage`, "admin links must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, `Reopen to edit`, "admin controls must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, `hx-post=`, "mutation controls must not appear in #recap-share-card")
	assert.NotContains(t, recapCard, `data-share-card-image`, "capture button must sit outside #recap-share-card")

	assert.Empty(t, spy.calls, "GET /recap must not trigger metered refresh calls")

	// Switching to wk1 shows Week 1 recap.
	recW1 := httptest.NewRecorder()
	handler.ServeHTTP(
		recW1,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/recap?week=%d", wk1.ID), nil),
	)
	require.Equal(t, http.StatusOK, recW1.Code)
	bodyW1 := html.UnescapeString(recW1.Body.String())
	assert.Contains(t, bodyW1, "Week 1 Recap")
	assert.Contains(t, bodyW1, "Week 1 Heater")
	assert.NotContains(t, bodyW1, "Week 2 Sunday Sweat")

	// Requesting another group's settled week returns 404.
	foreign := httptest.NewRecorder()
	handler.ServeHTTP(
		foreign,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/recap?week=%d", wk3.ID), nil),
	)
	assert.Equal(t, http.StatusNotFound, foreign.Code)

	// Entry links appear on /groups/{id}/week and /record.
	weekRec := httptest.NewRecorder()
	handler.ServeHTTP(
		weekRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/groups/%d/week", f.group.ID), nil),
	)
	require.Equal(t, http.StatusOK, weekRec.Code)
	assert.Contains(t, html.UnescapeString(weekRec.Body.String()), fmt.Sprintf(`href="/recap?week=%d"`, wk2.ID))
	assert.Contains(t, html.UnescapeString(weekRec.Body.String()), "Week 2 Recap")

	rbRec := httptest.NewRecorder()
	handler.ServeHTTP(rbRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record", nil))
	require.Equal(t, http.StatusOK, rbRec.Code)
	assert.Contains(t, html.UnescapeString(rbRec.Body.String()), fmt.Sprintf(`href="/recap?week=%d"`, wk2.ID))
	assert.Contains(t, html.UnescapeString(rbRec.Body.String()), "Week 2 Recap")

	assert.Empty(t, spy.calls, "recap and entry link views must not trigger metered refresh calls")
}
