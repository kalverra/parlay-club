package web_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type liveTestEnv struct {
	handler http.Handler
	store   *db.Store
	hub     *live.Hub
	stream  *live.Stream
	now     time.Time
	user    db.User
	group   *db.Group // active group for slip routes; nil leaves them 404
}

func newLiveTestEnv(t *testing.T, now time.Time) *liveTestEnv {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	stream := live.NewStream(hub, func(int64) bool { return false })
	t.Cleanup(stream.Shutdown)

	env := &liveTestEnv{
		store:  store,
		hub:    hub,
		stream: stream,
		now:    now,
	}
	user, err := store.CreateUserWithIdentity(t.Context(), "Viewer Alice", "viewer@example.com", "live-viewer", "")
	require.NoError(t, err)
	env.user = user

	env.handler = webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) { return env.user, true },
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: 1, Name: "Sunday Club", Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			if env.group == nil {
				return db.Group{}, false
			}
			return *env.group, true
		},
		Store:  store,
		Slips:  slips.New(store, hub, func() time.Time { return env.now }),
		Stream: stream,
		Now:    func() time.Time { return env.now },
	})
	return env
}

func addUserToGroup(t *testing.T, store *db.Store, group db.Group, userID int64) {
	t.Helper()
	_, err := store.JoinByToken(t.Context(), userID, group.InviteToken)
	require.NoError(t, err)
}

func seedLiveGame(
	t *testing.T,
	store *db.Store,
	weekID int64,
	id, away, home string,
	status db.GameStatus,
	kickoff time.Time,
	awayScore, homeScore int,
	clock, situation string,
) db.Game {
	t.Helper()
	g := db.Game{
		ID:       id,
		WeekID:   weekID,
		AwayTeam: away,
		HomeTeam: home,
		Kickoff:  kickoff,
		Status:   status,
	}
	if status != db.GameScheduled {
		g.AwayScore = new(awayScore)
		g.HomeScore = new(homeScore)
	}
	if clock != "" {
		g.Clock = new(clock)
	}
	if situation != "" {
		g.Situation = new(situation)
	}
	saved, err := store.UpsertGame(t.Context(), g)
	require.NoError(t, err)
	return saved
}

func TestLivePageMultiGroupModesChartsAndPrivacy(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	bob, err := env.store.CreateUserWithIdentity(ctx, "Bob Rival", "bob@example.com", "live-bob", "")
	require.NoError(t, err)
	outsider, err := env.store.CreateUserWithIdentity(ctx, "Eve Outsider", "out@example.com", "live-out", "")
	require.NoError(t, err)

	coopGroup, err := env.store.Create(ctx, env.user.ID, "Sunday Co-Op")
	require.NoError(t, err)
	addUserToGroup(t, env.store, coopGroup, bob.ID)

	soloGroup, err := env.store.Create(ctx, env.user.ID, "Solo Sweat")
	require.NoError(t, err)

	versusGroup, err := env.store.Create(ctx, env.user.ID, "Versus Arena")
	require.NoError(t, err)
	addUserToGroup(t, env.store, versusGroup, bob.ID)

	unjoinedGroup, err := env.store.Create(ctx, outsider.ID, "Secret Club")
	require.NoError(t, err)

	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	liveGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-live-1",
		"KC",
		"BUF",
		db.GameLive,
		now.Add(-time.Hour),
		21,
		17,
		"Q3 08:12",
		"2nd & 6 at BUF 34",
	)
	futureGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-fut-1",
		"SF",
		"DAL",
		db.GameScheduled,
		now.Add(3*time.Hour),
		0,
		0,
		"",
		"",
	)

	// 1. Live Co-Op slip (shares g-live-1)
	coopSlip, err := env.store.CreateSlipWithOptions(
		ctx, coopGroup.ID, week.ID, nil, "Club Main Parlay", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	coopLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: coopSlip.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "KC Chiefs ML", Odds: -120, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, coopSlip.ID, db.SlipLocked))

	// Seed snapshots so the Hit chance chart and leg sparkline render.
	legID := coopLeg.ID
	anchor := now.Add(-60 * time.Minute)
	require.NoError(
		t,
		env.store.RecordLiveProbSnapshots(ctx, coopSlip.ID, now.Add(-30*time.Minute), []db.LiveProbSeriesSample{
			{LegID: nil, PreGameProb: 0.45, AnchorAt: anchor, Prob: 0.50, State: "LIVE", ClockLabel: "Q1 12:00"},
			{LegID: &legID, PreGameProb: 0.45, AnchorAt: anchor, Prob: 0.50, State: "LIVE", ClockLabel: "Q1 12:00"},
		}),
	)
	require.NoError(
		t,
		env.store.RecordLiveProbSnapshots(ctx, coopSlip.ID, now.Add(-5*time.Minute), []db.LiveProbSeriesSample{
			{LegID: nil, PreGameProb: 0.45, AnchorAt: anchor, Prob: 0.68, State: "LIVE", ClockLabel: "Q3 08:12"},
			{LegID: &legID, PreGameProb: 0.45, AnchorAt: anchor, Prob: 0.68, State: "LIVE", ClockLabel: "Q3 08:12"},
		}),
	)

	// 2. Live Single-Player slip (also shares g-live-1 to test slip-scoped data-live-key)
	soloSlip, err := env.store.CreateSlipWithOptions(
		ctx, soloGroup.ID, week.ID, nil, "My Solo Ticket", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: soloSlip.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "BUF Bills +3.5", Odds: -110, MarketType: "SPREAD",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, soloSlip.ID, db.SlipLocked))

	// 3. Revealed Versus live slip (viewer entered + Bob entered)
	versusSlip, err := env.store.CreateSlipWithOptions(
		ctx, versusGroup.ID, week.ID, nil, "Sunday Duel", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusSlip.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "Viewer Versus Pick", Odds: 110, MarketType: "ML",
	})
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusSlip.ID, UserID: bob.ID, GameID: new(liveGame.ID),
		Selection: "Bob Hidden Card Pick", Odds: 120, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, versusSlip.ID, db.SlipLocked))

	// 4. Pre-reveal Versus slip (scheduled custom game) — must NEVER leak Bob's pick.
	preVersus, err := env.store.CreateSlipWithOptions(
		ctx, versusGroup.ID, week.ID, nil, "Evening Showdown", db.SlateScopeCustom, 1,
		[]int64{env.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, GameIDs: []string{futureGame.ID}},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: preVersus.ID, UserID: bob.ID, GameID: new(futureGame.ID),
		Selection: "TOP SECRET BOB PICK", Odds: 140, MarketType: "ML",
	})
	require.NoError(t, err)
	readyAt := now.Add(-10 * time.Minute)
	require.NoError(t, env.store.SetSlipMemberReady(ctx, preVersus.ID, bob.ID, &readyAt))

	// 5. Unjoined group slip — must NEVER appear.
	secretSlip, err := env.store.CreateSlipWithOptions(
		ctx, unjoinedGroup.ID, week.ID, nil, "Unjoined Club Parlay", db.SlateScopeSundayMain, 1,
		[]int64{outsider.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: secretSlip.ID, UserID: outsider.ID, GameID: new(liveGame.ID),
		Selection: "Outsider Pick", Odds: -105, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, secretSlip.ID, db.SlipLocked))

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Bottom nav marks Live current in the slim icon bar.
	assert.Contains(t, body, `href="/live"`)
	assert.Regexp(t, `(?s)<a\s+href="/live"[^>]*aria-current="page"[^>]*>.*?Live</a`, body)
	assert.Contains(t, body, `data-live-url="/live/events"`)
	assert.Contains(t, body, `data-live-status`)
	assert.Contains(t, body, `data-live-resume`)

	// All three joined groups' live slips render with links and group badges.
	assert.Contains(t, body, "Sunday Co-Op")
	assert.Contains(t, body, "Club Main Parlay")
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d"`, coopSlip.ID))
	assert.Contains(t, body, "Solo Sweat")
	assert.Contains(t, body, "My Solo Ticket")
	assert.Contains(t, body, "Single-Player")
	assert.Contains(t, body, "Versus Arena")
	assert.Contains(t, body, "Sunday Duel")

	// Live strip items carry mode emblems and data-mode attributes.
	assert.Contains(t, body, `data-mode="coop"`)
	assert.Contains(t, body, `data-mode="single_player"`)
	assert.Contains(t, body, `data-mode="versus"`)
	assert.Contains(t, body, `<span aria-hidden="true">CO-OP</span>`)
	assert.Contains(t, body, `<span aria-hidden="true">1P</span>`)
	assert.Contains(t, body, `<span aria-hidden="true">VS</span>`)

	// Board renders viewer's own Versus leg and never leaks Bob's pick.
	assert.Contains(t, body, "data-live-board")
	assert.Contains(t, body, "Viewer Versus Pick")
	assert.NotContains(t, body, "Bob Hidden Card Pick")

	// Pre-reveal Versus renders in Upcoming without leaking opponent pick.
	assert.Contains(t, body, "data-live-upcoming")
	assert.Contains(t, body, "Evening Showdown")
	assert.Contains(t, body, "1 of 2 ready")
	assert.NotContains(t, body, "TOP SECRET BOB PICK")
	upcomingStart := strings.Index(body, "data-live-upcoming")
	require.NotEqual(t, -1, upcomingStart)
	upcomingBody := body[upcomingStart:]
	assert.Contains(t, upcomingBody, `<div class="ui-mode-banner" data-mode="versus">`)
	assert.Contains(t, upcomingBody, "data-versus-prereveal")

	// Unjoined group slip never appears.
	assert.NotContains(t, body, "Secret Club")
	assert.NotContains(t, body, "Unjoined Club Parlay")
	assert.NotContains(t, body, "Outsider Pick")

	// Shared game across three live slips merges into exactly one board card with per-game keys.
	assert.Equal(t, 1, strings.Count(body, fmt.Sprintf(`data-live-game="%s"`, liveGame.ID)))
	for _, prefix := range []string{"score", "clock", "situation"} {
		assert.Contains(t, body, fmt.Sprintf(`data-live-key="%s:%s"`, prefix, liveGame.ID))
		assert.NotContains(t, body, fmt.Sprintf(`data-live-key="%s:%d:%s"`, prefix, coopSlip.ID, liveGame.ID))
		assert.NotContains(t, body, fmt.Sprintf(`data-live-key="%s:%d:%s"`, prefix, soloSlip.ID, liveGame.ID))
		assert.NotContains(t, body, fmt.Sprintf(`data-live-key="%s:%d:%s"`, prefix, versusSlip.ID, liveGame.ID))
	}

	// HTMX panel partial also renders cleanly.
	panelReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live/panel", nil)
	panelRec := httptest.NewRecorder()
	env.handler.ServeHTTP(panelRec, panelReq)
	require.Equal(t, http.StatusOK, panelRec.Code)
	assert.Contains(t, panelRec.Body.String(), `id="live-panel"`)
	assert.NotContains(t, panelRec.Body.String(), "TOP SECRET BOB PICK")
}

func TestLivePageVersusDNSFallback(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	bob, err := env.store.CreateUserWithIdentity(ctx, "Bob Rival", "bob@example.com", "dns-bob", "")
	require.NoError(t, err)
	group, err := env.store.Create(ctx, env.user.ID, "Versus DNS Club")
	require.NoError(t, err)
	addUserToGroup(t, env.store, group, bob.ID)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	liveGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-dns",
		"KC",
		"BUF",
		db.GameLive,
		now.Add(-time.Hour),
		14,
		10,
		"Q2 04:00",
		"",
	)

	versusSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "DNS Duel", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	// Only Bob submitted a pick; viewer sat out.
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusSlip.ID, UserID: bob.ID, GameID: new(liveGame.ID),
		Selection: "Bob Only Pick", Odds: -110, MarketType: "ML", Result: parlay.Pending,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, versusSlip.ID, db.SlipLocked))

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, "DNS Duel")
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d"`, versusSlip.ID))
	assert.NotContains(t, body, "data-live-board-card")
	assert.NotContains(t, body, "Bob Only Pick")
	assert.NotContains(t, body, "data-versus-viewer-game")
}

func TestLivePageEmptyAndUpcomingStates(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	// Completely empty state: no stream URL, clean empty message + links.
	emptyReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil)
	emptyRec := httptest.NewRecorder()
	env.handler.ServeHTTP(emptyRec, emptyReq)
	require.Equal(t, http.StatusOK, emptyRec.Code)
	emptyBody := emptyRec.Body.String()
	assert.Contains(t, emptyBody, "data-live-empty")
	assert.Contains(t, emptyBody, "Nothing live right now")
	assert.NotContains(t, emptyBody, "data-live-url=")

	// Upcoming locked slip before kickoff: shows Upcoming + data-live-url + data-next-kickoff.
	group, err := env.store.Create(ctx, env.user.ID, "Early Club")
	require.NoError(t, err)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	kickoff := now.Add(2 * time.Hour)
	schedGame := seedLiveGame(t, env.store, week.ID, "g-early", "NE", "MIA", db.GameScheduled, kickoff, 0, 0, "", "")
	slip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Locked Early", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: env.user.ID, GameID: new(schedGame.ID),
		Selection: "NE ML", Odds: 105, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	upReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil)
	upRec := httptest.NewRecorder()
	env.handler.ServeHTTP(upRec, upReq)
	require.Equal(t, http.StatusOK, upRec.Code)
	upBody := upRec.Body.String()
	assert.Contains(t, upBody, "data-live-board-quiet")
	assert.Contains(t, upBody, "1 pending leg")
	assert.Contains(t, upBody, "across 1 slip")
	assert.Contains(t, upBody, "data-live-upcoming")
	assert.Contains(t, upBody, "Locked Early")
	assert.Contains(t, upBody, "1 leg locked")
	assert.Contains(t, upBody, `data-live-url="/live/events"`)
	assert.Contains(t, upBody, `data-live-resume`)
	assert.Contains(t, upBody, fmt.Sprintf(`data-next-kickoff="%s"`, kickoff.UTC().Format(time.RFC3339)))
}

func TestLivePageOrdersActiveLiveGamesBeforeSplitSlate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	group, err := env.store.Create(ctx, env.user.ID, "Ordering Club")
	require.NoError(t, err)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	finalGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-final",
		"DET",
		"GB",
		db.GameFinal,
		now.Add(-4*time.Hour),
		24,
		20,
		"",
		"",
	)
	liveGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-live",
		"KC",
		"BUF",
		db.GameLive,
		now.Add(-time.Hour),
		14,
		10,
		"Q2 05:00",
		"",
	)
	schedGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"g-sched",
		"SF",
		"DAL",
		db.GameScheduled,
		now.Add(3*time.Hour),
		0,
		0,
		"",
		"",
	)

	// Older slip with an actively LIVE game.
	activeSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Active Live Slip", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: activeSlip.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "KC ML", Odds: -110, MarketType: "ML", Result: parlay.Pending,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, activeSlip.ID, db.SlipLocked))

	// Newer slip that is only in live mode via a FINAL game plus a SCHEDULED game.
	splitSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Split Slate Slip", db.SlateScopeFullWeek, 2,
		[]int64{env.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: splitSlip.ID, UserID: env.user.ID, GameID: new(finalGame.ID),
		Selection: "DET ML", Odds: -110, MarketType: "ML", Result: parlay.Won,
	})
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: splitSlip.ID, UserID: env.user.ID, GameID: new(schedGame.ID),
		Selection: "SF ML", Odds: -110, MarketType: "ML", Result: parlay.Pending,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, splitSlip.ID, db.SlipLocked))

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	activeIdx := strings.Index(body, fmt.Sprintf(`data-live-slip="%d"`, activeSlip.ID))
	splitIdx := strings.Index(body, fmt.Sprintf(`data-live-slip="%d"`, splitSlip.ID))
	require.NotEqual(t, -1, activeIdx, "expected active slip in response")
	require.NotEqual(t, -1, splitIdx, "expected split-slate slip in response")
	assert.Less(t, activeIdx, splitIdx, "slip with LIVE game should render ahead of newer FINAL+SCHEDULED slip")
}

func TestLiveEventsSubscribesOnlyToJoinedSlips(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	outsider, err := env.store.CreateUserWithIdentity(ctx, "Eve", "out@example.com", "sse-out", "")
	require.NoError(t, err)
	joinedGroup, err := env.store.Create(ctx, env.user.ID, "Joined")
	require.NoError(t, err)
	otherGroup, err := env.store.Create(ctx, outsider.ID, "Unjoined")
	require.NoError(t, err)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	joinedSlip, err := env.store.CreateSlipWithOptions(
		ctx, joinedGroup.ID, week.ID, nil, "Joined Slip", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	otherSlip, err := env.store.CreateSlipWithOptions(
		ctx, otherGroup.ID, week.ID, nil, "Other Slip", db.SlateScopeSundayMain, 1,
		[]int64{outsider.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)

	server := httptest.NewServer(env.handler)
	t.Cleanup(server.Close)

	streamCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(streamCtx, http.MethodGet, server.URL+"/live/events", nil)
	require.NoError(t, err)
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	// Read initial live-state event.
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Contains(t, line, "event: live-state")

	// Publish to unjoined slip first (should not emit), then joined slip (should emit).
	env.hub.Publish(fmt.Sprintf("slip:%d", otherSlip.ID))
	env.hub.Publish(fmt.Sprintf("slip:%d", joinedSlip.ID))

	var seen strings.Builder
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		l, readErr := reader.ReadString('\n')
		if readErr != nil {
			break
		}
		seen.WriteString(l)
		if strings.Contains(seen.String(), "event: slip-updated") {
			break
		}
	}
	assert.Contains(t, seen.String(), "event: slip-updated")
	cancel()
}

// Live and the slip page must anchor Hit chance to the same fair reference.
func TestLivePageMatchesSlipPageFairReference(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)
	group, err := env.store.Create(ctx, env.user.ID, "Solo")
	require.NoError(t, err)
	env.group = &group
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	game := seedLiveGame(
		t, env.store, week.ID, "fair-1", "KC", "BUF", db.GameLive, now.Add(-time.Minute), 0, 0, "Q1 15:00", "",
	)
	line := 47.5
	odds := make([]db.Odds, 0, 4)
	for _, book := range []string{"draftkings", "fanduel"} {
		for _, side := range []string{"OVER", "UNDER"} {
			odds = append(odds, db.Odds{
				GameID: game.ID, Book: book, MarketType: "TOTAL", Side: side,
				Line: &line, Price: -110, FetchedAt: now.Add(-time.Hour),
			})
		}
	}
	_, err = env.store.UpsertOdds(ctx, odds)
	require.NoError(t, err)
	slip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Fair Ticket", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	// The leg's own -150 implies 60%, but the de-vigged market says 50%.
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: env.user.ID, GameID: &game.ID, MarketType: "TOTAL",
		Side: new("OVER"), Line: &line, Selection: "Over 47.5", Odds: -150,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	body := func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, path)
		return rec.Body.String()
	}
	assert.Contains(t, body(fmt.Sprintf("/slips/%d", slip.ID)), "Before 50%")
	assert.Contains(t, body("/live"), "Before 50%")
}

func TestLivePageRendersPlayerJersey(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)
	group, err := env.store.Create(ctx, env.user.ID, "Jersey Crew")
	require.NoError(t, err)
	env.group = &group
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	game := seedLiveGame(
		t, env.store, week.ID, "jersey-1", "MIA", "BUF", db.GameLive, now.Add(-time.Hour), 14, 21, "Q3 8:00", "",
	)
	require.NoError(t, env.store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID:   "3918298",
			Team:        "BUF",
			ESPNTeamID:  "2",
			FullName:    "Josh Allen",
			Position:    "QB",
			Jersey:      "17",
			HeadshotURL: "https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png",
			UpdatedAt:   now,
		},
		{
			AthleteID:   "4241479",
			Team:        "MIA",
			ESPNTeamID:  "15",
			FullName:    "Tua Tagovailoa",
			Position:    "QB",
			Jersey:      "",
			HeadshotURL: "",
			UpdatedAt:   now,
		},
	}))
	slip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Jersey Ticket", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     env.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		PlayerID:   new("3918298"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     env.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Tua Tagovailoa Over 225.5",
		Team:       new("MIA"),
		PlayerName: new("Tua Tagovailoa"),
		PlayerID:   new("4241479"),
		Side:       new("OVER"),
		Line:       new(225.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `data-player-jersey>17</span>`)
	tuaIdx := strings.Index(body, "Tua Tagovailoa Over 225.5")
	require.Positive(t, tuaIdx)
	tuaLiStart := strings.LastIndex(body[:tuaIdx], "<li ")
	require.Positive(t, tuaLiStart)
	assert.NotContains(t, body[tuaLiStart:tuaIdx], "data-player-jersey")
}

func TestLivePageCollapsibleSlipsSortFilterAndDimWonLegs(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	bob, err := env.store.CreateUserWithIdentity(ctx, "Bob Rival", "bob@example.com", "col-bob", "")
	require.NoError(t, err)
	group, err := env.store.Create(ctx, env.user.ID, "Collapse Club")
	require.NoError(t, err)
	addUserToGroup(t, env.store, group, bob.ID)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	finalGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"c-final",
		"DET",
		"GB",
		db.GameFinal,
		now.Add(-4*time.Hour),
		24,
		20,
		"",
		"",
	)
	liveGame := seedLiveGame(
		t,
		env.store,
		week.ID,
		"c-live",
		"KC",
		"BUF",
		db.GameLive,
		now.Add(-time.Hour),
		14,
		10,
		"Q2 05:00",
		"",
	)

	// 1. Busted Co-Op slip (1 WON, 1 LOST) — should be collapsed and sorted after alive/cashed.
	bustedSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Busted Parlay", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	bustedWonLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: bustedSlip.ID, UserID: env.user.ID, GameID: &finalGame.ID,
		Selection: "Busted Won Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, bustedWonLeg.ID, parlay.Won, "test"))
	bustedLostLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: bustedSlip.ID, UserID: env.user.ID, GameID: &finalGame.ID,
		Selection: "Busted Lost Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, bustedLostLeg.ID, parlay.Lost, "test"))
	require.NoError(t, env.store.SetSlipStatus(ctx, bustedSlip.ID, db.SlipLocked))

	// 2. Cashed Co-Op slip — should be collapsed and sorted after alive, before busted.
	cashedSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Cashed Parlay", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	cashedWonLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: cashedSlip.ID, UserID: env.user.ID, GameID: &finalGame.ID,
		Selection: "Cashed Won Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, cashedWonLeg.ID, parlay.Won, "test"))
	require.NoError(t, env.store.SetSlipStatus(ctx, cashedSlip.ID, db.SlipLocked))

	// 3. Alive Co-Op slip with lower odds (longshot) — open, after higher-chance alive slip.
	lowAlive, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Longshot Live", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: lowAlive.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		Selection: "Longshot Pending", Odds: 400, MarketType: "SPREAD",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, lowAlive.ID, db.SlipLocked))

	// 4. Alive Co-Op slip with 1 WON leg + 1 live pending favorite — open, first, WON leg dimmed.
	highAlive, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Favorite Live", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	wonLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: highAlive.ID, UserID: env.user.ID, GameID: &finalGame.ID,
		Selection: "Active Won Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, wonLeg.ID, parlay.Won, "test"))
	pendLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: highAlive.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		Selection: "Active Pending Leg", Odds: -400, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, highAlive.ID, db.SlipLocked))

	// 5. Revealed Versus slip where viewer busted while Bob is still alive.
	versusBusted, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Versus Viewer Busted", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID, bob.ID}, db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	viewerDeadLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusBusted.ID, UserID: env.user.ID, GameID: &finalGame.ID,
		Selection: "Viewer Dead Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, viewerDeadLeg.ID, parlay.Lost, "test"))
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusBusted.ID, UserID: bob.ID, GameID: &liveGame.ID,
		Selection: "Bob Alive Leg", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, versusBusted.ID, db.SlipLocked))

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Top summary strip and filter toggle.
	assert.Contains(t, body, `data-live-summary-strip`)
	assert.Contains(t, body, `>2 alive · 2 busted · 1 cashed</p>`)
	assert.Contains(t, body, `data-live-filter-alive`)
	assert.Contains(t, body, `data-track="live-filter-alive"`)

	// Sort order: highAlive -> lowAlive -> cashedSlip -> busted slips.
	highIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, highAlive.ID))
	lowIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, lowAlive.ID))
	cashedIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, cashedSlip.ID))
	bustedIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, bustedSlip.ID))
	vsBustedIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, versusBusted.ID))
	require.NotEqual(t, -1, highIdx)
	require.NotEqual(t, -1, lowIdx)
	require.NotEqual(t, -1, cashedIdx)
	require.NotEqual(t, -1, bustedIdx)
	require.NotEqual(t, -1, vsBustedIdx)
	assert.Less(t, highIdx, lowIdx)
	assert.Less(t, lowIdx, cashedIdx)
	assert.Less(t, cashedIdx, bustedIdx)
	assert.Less(t, cashedIdx, vsBustedIdx)

	// Helper to slice one slip strip <a> opening tag.
	slipTag := func(slipID int64) string {
		marker := fmt.Sprintf(`data-live-slip-card="%d"`, slipID)
		idx := strings.Index(body, marker)
		require.NotEqual(t, -1, idx)
		start := strings.LastIndex(body[:idx], "<a")
		end := strings.Index(body[idx:], ">")
		return body[start : idx+end+1]
	}

	assert.Contains(t, slipTag(highAlive.ID), `data-live-slip-state="alive"`)
	assert.Contains(t, slipTag(highAlive.ID), fmt.Sprintf(`href="/slips/%d"`, highAlive.ID))
	assert.Contains(t, slipTag(lowAlive.ID), `data-live-slip-state="alive"`)
	assert.Contains(t, slipTag(cashedSlip.ID), `data-live-slip-state="cashed"`)
	assert.Contains(t, slipTag(bustedSlip.ID), `data-live-slip-state="busted"`)
	assert.Contains(t, slipTag(versusBusted.ID), `data-live-slip-state="busted"`)

	// Summary lines and status pills.
	assert.Contains(t, body, `data-live-slip-summary>1/2 hit · 1 leg lost</span>`)
	assert.Contains(t, body, `data-live-slip-summary>1/1 hit</span>`)
	assert.Contains(t, body, `data-live-slip-status-pill>BUSTED</span>`)
	assert.Contains(t, body, `data-live-slip-status-pill>CASHED</span>`)

	// WON leg inside active slip is dimmed; pending leg is not.
	legTag := func(legID int64) string {
		marker := fmt.Sprintf(`data-live-leg="%d"`, legID)
		idx := strings.Index(body, marker)
		require.NotEqual(t, -1, idx)
		start := strings.LastIndex(body[:idx], "<li ")
		end := strings.Index(body[idx:], ">")
		return body[start : idx+end+1]
	}
	assert.Contains(t, legTag(wonLeg.ID), "opacity-70")
	assert.NotContains(t, legTag(pendLeg.ID), "opacity-70")
}

func TestLiveLegResearchPreviewAndDisclosure(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	group, err := env.store.Create(ctx, env.user.ID, "Sunday Club")
	require.NoError(t, err)
	env.group = &group

	otherUser, err := env.store.CreateUserWithIdentity(ctx, "Outsider", "out@example.com", "sub-out", "")
	require.NoError(t, err)
	otherGroup, err := env.store.Create(ctx, otherUser.ID, "Other Club")
	require.NoError(t, err)

	week, err := env.store.UpsertWeek(ctx, 2026, 2, 2)
	require.NoError(t, err)

	liveGame := seedLiveGame(
		t, env.store, week.ID, "espn-live-prev", "BUF", "MIA",
		db.GameLive, now.Add(-time.Hour), 14, 10, "Q2 4:20", "BUF ball",
	)
	_, err = env.store.SetGameWeather(ctx, liveGame.ID, 68.0, 9.0, 0, 0, now)
	require.NoError(t, err)

	// Seed cached player roster + game log for post-kickoff prop preview.
	require.NoError(t, env.store.UpsertRosterPlayers(ctx, []db.RosterPlayer{{
		AthleteID: "p-allen",
		Team:      "BUF",
		FullName:  "Josh Allen",
		NormName:  db.NormalizePlayerName("Josh Allen"),
		Position:  "QB",
		Jersey:    "17",
		UpdatedAt: now,
	}}))
	require.NoError(t, env.store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "p-allen",
		GamesPlayed: 3,
		StatsJSON:   `{"PASS_YDS":[275.0,220.0,305.0]}`,
		UpdatedAt:   now,
	}))
	require.NoError(t, env.store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = env.store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           2,
			Team:              "BUF",
			OffPassEPA:        0.12,
			OffRushEPA:        0.04,
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           2,
			Team:              "MIA",
			OffPassEPA:        0.09,
			OffRushEPA:        0.01,
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	slip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Live Research Slip", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	playerID := "p-allen"
	line := 250.5
	playerLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		MarketType: "PASS_YDS", PlayerID: &playerID, PlayerName: new("Josh Allen"),
		Side: new("OVER"), Line: &line, Selection: "Josh Allen Over 250.5 Pass Yds", Odds: -110,
	})
	require.NoError(t, err)

	spread := -3.5
	teamLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		MarketType: "SPREAD", Team: new("BUF"), Side: new("TEAM"),
		Line: &spread, Selection: "BUF -3.5", Odds: -110,
	})
	require.NoError(t, err)

	otherLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		MarketType: "OTHER", Selection: "Wild custom bet", Odds: 200,
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	// Other group's leg must return 404.
	otherSlip, err := env.store.CreateSlipWithOptions(
		ctx, otherGroup.ID, week.ID, nil, "Secret Other", db.SlateScopeFullWeek, 1,
		[]int64{otherUser.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	foreignLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: otherSlip.ID, UserID: otherUser.ID, GameID: &liveGame.ID,
		MarketType: "SPREAD", Team: new("MIA"), Side: new("TEAM"),
		Line: new(3.5), Selection: "MIA +3.5", Odds: -110,
	})
	require.NoError(t, err)

	// 1. /live renders lazy Research disclosure on linked non-OTHER legs and omits it on OTHER.
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, fmt.Sprintf(`data-live-leg-research="%d"`, playerLeg.ID))
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/build/legs/%d/preview"`, playerLeg.ID))
	assert.Contains(t, body, `hx-trigger="toggle once"`)
	assert.Contains(t, body, `data-track="live-leg-research"`)
	assert.Contains(t, body, fmt.Sprintf(`data-live-leg-research="%d"`, teamLeg.ID))
	assert.NotContains(t, body, fmt.Sprintf(`data-live-leg-research="%d"`, otherLeg.ID))

	// 1b. Single-slip live view (GET /slips/{id}) also renders lazy Research disclosure.
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	slipBody := rec.Body.String()
	assert.Contains(t, slipBody, fmt.Sprintf(`data-live-leg-research="%d"`, playerLeg.ID))
	assert.Contains(t, slipBody, fmt.Sprintf(`data-live-leg-research="%d"`, teamLeg.ID))
	assert.NotContains(t, slipBody, fmt.Sprintf(`data-live-leg-research="%d"`, otherLeg.ID))

	// 2. Player prop leg preview returns 200 after kickoff with cached data.
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/build/legs/%d/preview", playerLeg.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	pBody := rec.Body.String()
	assert.Contains(t, pBody, fmt.Sprintf(`data-leg-research-preview="%d"`, playerLeg.ID))
	assert.Contains(t, pBody, "Josh Allen")
	assert.Contains(t, pBody, "#17")
	assert.Contains(t, pBody, "data-preview-player-chart")
	assert.Contains(t, pBody, "305")
	assert.Contains(t, pBody, "Full player research")

	// 3. Team/game market leg preview returns 200 after kickoff with shared compact EPA bars.
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/build/legs/%d/preview", teamLeg.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	tBody := rec.Body.String()
	assert.Contains(t, tBody, fmt.Sprintf(`data-leg-research-preview="%d"`, teamLeg.ID))
	assert.Contains(t, tBody, "data-preview-epa-matchup")
	assert.Contains(t, tBody, `data-preview-epa-row="away_off_pass_vs_home_def_pass"`)
	assert.NotContains(t, tBody, "<table", "compact EPA bars replace the old six-column table")
	assert.Contains(t, tBody, "68°F")
	assert.Contains(t, tBody, "Full game research")

	// 4. Foreign-group and malformed IDs return 404.
	for _, path := range []string{
		fmt.Sprintf("/build/legs/%d/preview", foreignLeg.ID),
		"/build/legs/not-an-id/preview",
		"/build/legs/999999/preview",
	} {
		rec = httptest.NewRecorder()
		env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, "path %s", path)
	}
}

func TestLiveVersusSortUsesViewerHitProb(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 18, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	group, err := env.store.Create(ctx, env.user.ID, "Versus Club")
	require.NoError(t, err)
	env.group = &group
	rival, err := env.store.CreateUserWithIdentity(ctx, "Bob", "bob-vs@example.com", "sub-bob-vs", "")
	require.NoError(t, err)
	addUserToGroup(t, env.store, group, rival.ID)

	week, err := env.store.UpsertWeek(ctx, 2026, 2, 3)
	require.NoError(t, err)
	finalGame := seedLiveGame(
		t, env.store, week.ID, "vs-sort-final", "BUF", "MIA",
		db.GameFinal, now.Add(-4*time.Hour), 24, 17, "Final", "",
	)
	liveGame := seedLiveGame(
		t, env.store, week.ID, "vs-sort-live", "KC", "DEN",
		db.GameLive, now.Add(-time.Hour), 14, 10, "Q2 05:00", "",
	)

	// Lower-probability alive Co-Op slip (longshot +400).
	longshot, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Longshot CoOp", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: longshot.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		Selection: "DEN ML", Odds: 400, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, longshot.ID, db.SlipLocked))

	// Versus slip where viewer has a heavy live favorite (-400) while rival already busted.
	versusSlip, err := env.store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Versus Favorite", db.SlateScopeFullWeek, 1,
		[]int64{env.user.ID, rival.ID}, db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusSlip.ID, UserID: env.user.ID, GameID: &liveGame.ID,
		Selection: "KC ML", Odds: -400, MarketType: "ML",
	})
	require.NoError(t, err)
	rivalLost, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: versusSlip.ID, UserID: rival.ID, GameID: &finalGame.ID,
		Selection: "MIA ML", Odds: -110, MarketType: "ML",
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, rivalLost.ID, parlay.Lost, "test"))
	require.NoError(t, env.store.SetSlipStatus(ctx, versusSlip.ID, db.SlipLocked))

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	vsIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, versusSlip.ID))
	longIdx := strings.Index(body, fmt.Sprintf(`data-live-slip-card="%d"`, longshot.ID))
	require.NotEqual(t, -1, vsIdx)
	require.NotEqual(t, -1, longIdx)
	assert.Less(t, vsIdx, longIdx, "alive Versus slip should sort by viewer LiveHitProb even when rival busted")
}

func TestLiveBoardMergesGamesSortsFinalAndShowsPushedLeg(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 19, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	groupA, err := env.store.Create(ctx, env.user.ID, "Alpha Club")
	require.NoError(t, err)
	groupB, err := env.store.Create(ctx, env.user.ID, "Beta Club")
	require.NoError(t, err)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	liveGame := seedLiveGame(
		t, env.store, week.ID, "g-board-live", "KC", "BUF",
		db.GameLive, now.Add(-time.Hour), 14, 17, "Q3 08:00", "BUF 1st & 10",
	)
	schedGame := seedLiveGame(
		t, env.store, week.ID, "g-board-sched", "DAL", "PHI",
		db.GameScheduled, now.Add(2*time.Hour), 0, 0, "", "",
	)
	finalGame := seedLiveGame(
		t, env.store, week.ID, "g-board-final", "NE", "MIA",
		db.GameFinal, now.Add(-4*time.Hour), 21, 21, "Final", "",
	)

	slipA, err := env.store.CreateSlipWithOptions(
		ctx, groupA.ID, week.ID, nil, "Alpha Sunday", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	liveLegA, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slipA.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "BUF -3.5", Odds: -110, MarketType: "SPREAD", Team: new("BUF"), Line: new(-3.5),
	})
	require.NoError(t, err)
	_, err = env.store.CreateLeg(ctx, db.Leg{
		SlipID: slipA.ID, UserID: env.user.ID, GameID: new(schedGame.ID),
		Selection: "DAL ML", Odds: 110, MarketType: "ML", Team: new("DAL"),
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, slipA.ID, db.SlipLocked))

	slipB, err := env.store.CreateSlipWithOptions(
		ctx, groupB.ID, week.ID, nil, "Beta Sunday", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	liveLegB, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slipB.ID, UserID: env.user.ID, GameID: new(liveGame.ID),
		Selection: "KC +3.5", Odds: -110, MarketType: "SPREAD", Team: new("KC"), Line: new(3.5),
	})
	require.NoError(t, err)
	pushedLeg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: slipB.ID, UserID: env.user.ID, GameID: new(finalGame.ID),
		Selection: "MIA PK", Odds: -110, MarketType: "SPREAD", Team: new("MIA"), Line: new(0.0),
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetLegResult(ctx, pushedLeg.ID, parlay.Push, "test"))
	require.NoError(t, env.store.SetSlipStatus(ctx, slipB.ID, db.SlipLocked))

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Shared live game merges into one board card carrying both slips grouped in collapsible <details>.
	assert.Equal(t, 1, strings.Count(body, `data-live-game="g-board-live"`))
	assert.Contains(t, body, "BUF -3.5")
	assert.Contains(t, body, "KC &#43;3.5")
	assert.Contains(t, body, "Alpha Sunday")
	assert.Contains(t, body, "Beta Sunday")
	assert.Contains(t, body, fmt.Sprintf(`data-live-key="leg-prob:%d"`, liveLegA.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-live-key="leg-prob:%d"`, liveLegB.ID))
	slipADetails := fmt.Sprintf(`data-live-board-slip="g-board-live:%d"`, slipA.ID)
	slipBDetails := fmt.Sprintf(`data-live-board-slip="g-board-live:%d"`, slipB.ID)
	assert.Contains(t, body, slipADetails)
	assert.Contains(t, body, slipBDetails)
	assert.NotContains(
		t,
		body,
		fmt.Sprintf(`data-live-board-slip="g-board-sched:%d"`, slipA.ID),
		"single-slip game should not wrap legs in collapsible slip details",
	)
	assert.NotContains(
		t,
		body,
		fmt.Sprintf(`data-live-board-slip="g-board-final:%d"`, slipB.ID),
		"single-slip game should not wrap legs in collapsible slip details",
	)
	openRe := regexp.MustCompile(
		fmt.Sprintf(`data-live-board-slip="g-board-live:(%d|%d)"[^>]*\bopen\b`, slipA.ID, slipB.ID),
	)
	assert.Len(t, openRe.FindAllString(body, -1), 1, "exactly one slip group should default open on a multi-slip game")

	// Board order: LIVE -> SCHEDULED -> FINAL.
	liveIdx := strings.Index(body, `data-live-game="g-board-live"`)
	schedIdx := strings.Index(body, `data-live-game="g-board-sched"`)
	finalIdx := strings.Index(body, `data-live-game="g-board-final"`)
	require.NotEqual(t, -1, liveIdx)
	require.NotEqual(t, -1, schedIdx)
	require.NotEqual(t, -1, finalIdx)
	assert.Less(t, liveIdx, schedIdx)
	assert.Less(t, schedIdx, finalIdx)

	// Final game with only a pushed leg still renders and shows PUSH.
	assert.Contains(t, body, "MIA PK")
	assert.Contains(t, body, "21 - 21")
	assert.Contains(t, body, `data-leg-result="PUSH"`)
	assert.Contains(t, body, `ui-settled-row`)
	assert.Contains(t, body, `data-leg-outcome="PUSH"`)
	assert.Contains(t, body, ">Push</span>")
	assert.Contains(t, body, "&middot; test")
}

func TestLiveBoardHidesOwnerBadgeForSinglePlayerAndInlinesResearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 9, 13, 19, 0, 0, 0, time.UTC)
	env := newLiveTestEnv(t, now)

	soloGroup, err := env.store.Create(ctx, env.user.ID, "Me")
	require.NoError(t, err)
	week, err := env.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	game := seedLiveGame(
		t, env.store, week.ID, "g-board-solo", "WSH", "JAX",
		db.GameLive, now.Add(-time.Hour), 7, 7, "Q2 10:00", "WSH 1st & 10",
	)
	soloSlip, err := env.store.CreateSlipWithOptions(
		ctx, soloGroup.ID, week.ID, nil, "Reality", db.SlateScopeSundayMain, 1,
		[]int64{env.user.ID}, db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	leg, err := env.store.CreateLeg(ctx, db.Leg{
		SlipID: soloSlip.ID, UserID: env.user.ID, GameID: new(game.ID),
		Selection: "WSH +3.5", Odds: -110, MarketType: "SPREAD", Team: new("WSH"), Line: new(3.5),
	})
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipStatus(ctx, soloSlip.ID, db.SlipLocked))

	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, fmt.Sprintf(`data-live-leg="%d"`, leg.ID))
	assert.NotContains(t, body, `data-owner-badge`, "single-player board rows should omit redundant owner badge")
	assert.Contains(
		t,
		body,
		`data-live-leg-research-row`,
		"live board research disclosure should sit inline with the progress footer row",
	)
	assert.Contains(t, body, fmt.Sprintf(`data-live-leg-research="%d"`, leg.ID))
}
