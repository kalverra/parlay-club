package web_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type researchTestRefresher struct {
	propsSynced []string
}

func (r *researchTestRefresher) SyncGameProps(_ context.Context, gameID string) error {
	r.propsSynced = append(r.propsSynced, gameID)
	return nil
}

func (r *researchTestRefresher) KickGameProps(_ context.Context, _ string) {}

func (r *researchTestRefresher) KickPickLines(_ context.Context, _ int64) {}

func (r *researchTestRefresher) KickPickGame(_ context.Context, _ int64, _ string) {}

func (r *researchTestRefresher) KickSlipExportEnrich(_ context.Context, _ int64) {}

func (r *researchTestRefresher) ForcePickRefresh(_ context.Context, _ int64, _ string) error {
	return nil
}

func (r *researchTestRefresher) ForceLiveRefresh(_ context.Context, _, _ int64) error {
	return nil
}

func researchHandlerWithRefresher(
	t *testing.T,
	fixture *slipFixture,
	user db.User,
	refresher webui.Refresher,
) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: fixture.group.ID, Name: fixture.group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return fixture.group, true
		},
		Store:   fixture.store,
		Slips:   slips.New(fixture.store, hub, nil),
		Stream:  live.NewStream(hub, func(int64) bool { return false }),
		Refresh: refresher,
	})
}

func TestResearchGameHandler(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// 1. Missing game returns 404
	req404 := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/missing", nil)
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, req404)
	assert.Equal(t, http.StatusNotFound, rec404.Code)

	// 2. Set injuries JSON on game: includes key positions (QB, WR, CB) and non-key (K)
	injuriesJSON := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Questionable",
					"athlete": {"id": "3918298", "fullName": "Josh Allen", "position": {"abbreviation": "QB"}},
					"details": {"type": "Ankle"}
				},
				{
					"status": "Out",
					"athlete": {"id": "99999", "fullName": "Tyler Bass", "position": {"abbreviation": "PK"}},
					"details": {"type": "Hip"}
				}
			]
		},
		{
			"team": {"id": "15", "displayName": "Miami Dolphins", "abbreviation": "MIA"},
			"injuries": [
				{
					"status": "Doubtful",
					"athlete": {"id": "4241479", "fullName": "Jaylen Waddle", "position": {"abbreviation": "WR"}},
					"details": {"type": "Hamstring"}
				}
			]
		}
	]`
	_, err := fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)

	// Add roster players
	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
		{
			AthleteID:  "4241479",
			Team:       "MIA",
			ESPNTeamID: "15",
			FullName:   "Jaylen Waddle",
			Position:   "WR",
			UpdatedAt:  now,
		},
	}))

	// Add prop odds for one matched and one unmatched player
	oddsFetched := time.Date(2026, time.November, 9, 14, 0, 0, 0, time.UTC)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  oddsFetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "MIA",
			PlayerName: "G. Davis",
			Side:       "OVER",
			Line:       new(45.5),
			Price:      -110,
			FetchedAt:  oddsFetched,
		},
	})
	require.NoError(t, err)

	// Fetch GET /build/games/{id}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/"+game.ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Verify key injuries are present
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "QB")
	assert.Contains(t, body, "Questionable")
	assert.Contains(t, body, "Jaylen Waddle")
	assert.Contains(t, body, "WR")
	assert.Contains(t, body, "Doubtful")

	// Verify non-key injury (K / PK) was filtered out
	assert.NotContains(t, body, "Tyler Bass")

	// Verify player matches section
	assert.Contains(t, body, "Player Matches")
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "Auto")
	assert.Contains(t, body, "G. Davis")
	assert.Contains(t, body, "Unmatched")
	assert.Contains(t, body, "Manual match fix")
}

func TestResearchPlayerHandler(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// 1. Missing athlete returns 404
	req404 := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/999999", nil)
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, req404)
	assert.Equal(t, http.StatusNotFound, rec404.Code)

	// Add roster player
	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
	}))

	// Add gamelog: last 5 games are [280, 310, 195, 240, 265]
	// L5 values: 280, 310, 195, 240, 265 -> sorted: 195, 240, 265, 280, 310 -> Median = 265
	// Mean of all 5: (280+310+195+240+265)/5 = 258.0
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280.0, 310.0, 195.0, 240.0, 265.0], "RUSH_YDS":[45.0, 30.0, 55.0, 20.0, 40.0]}`,
		UpdatedAt:   now,
	}))

	// 2. Test market & line from ?market=PASS_YDS&line=250.5
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/build/players/3918298?market=PASS_YDS&line=250.5",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "5 GP")
	assert.Contains(t, body, "250.5") // Line
	assert.Contains(t, body, "265")   // Median
	assert.Contains(t, body, "258.0") // Mean
	assert.Contains(t, body, "OVER")  // Games with > 250.5
	assert.Contains(t, body, "UNDER") // Games with < 250.5

	// 3. Test comparison line resolved from ?leg_id=
	// Create a leg on slip with Line = 270.0
	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 270.0 Pass Yds",
		PlayerID:   new("3918298"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(270.0),
		Odds:       -110,
	})
	require.NoError(t, err)

	reqLeg := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/build/players/3918298?leg_id="+strconv.FormatInt(leg.ID, 10),
		nil,
	)
	recLeg := httptest.NewRecorder()
	handler.ServeHTTP(recLeg, reqLeg)
	assert.Equal(t, http.StatusOK, recLeg.Code)
	bodyLeg := recLeg.Body.String()
	assert.Contains(t, bodyLeg, `O/U 270`)

	// 4. Test comparison line resolved from latest prop in odds
	oddsFetched := time.Date(2026, time.November, 9, 14, 0, 0, 0, time.UTC)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  oddsFetched,
		},
	})
	require.NoError(t, err)

	reqOdds := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/build/players/3918298",
		nil,
	)
	recOdds := httptest.NewRecorder()
	handler.ServeHTTP(recOdds, reqOdds)
	assert.Equal(t, http.StatusOK, recOdds.Code)
	bodyOdds := recOdds.Body.String()
	assert.Contains(t, bodyOdds, `O/U 245.5`)
}

func TestResearchSheetsRenderFullPageForPlainVisitsAndFragmentForHTMX(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	cases := []struct {
		name         string
		path         string
		rootID       string
		swapTarget   string
		wantFragment string
	}{
		{
			name:         "game sheet",
			path:         "/build/games/" + game.ID,
			rootID:       `id="research-game"`,
			swapTarget:   `hx-target="#research-game"`,
			wantFragment: "Player Matches",
		},
		{
			name:         "player sheet",
			path:         "/build/players/3918298",
			rootID:       `id="research-player"`,
			swapTarget:   `hx-target="#research-player"`,
			wantFragment: "Last 5 Games",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plain := httptest.NewRecorder()
			handler.ServeHTTP(plain, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, plain.Code, plain.Body.String())
			plainBody := plain.Body.String()
			assert.Contains(t, plainBody, "<!doctype html>")
			assert.Contains(t, plainBody, `data-back`)
			assert.Contains(t, plainBody, `href="/build"`)
			assert.Contains(t, plainBody, tc.rootID)
			assert.Contains(t, plainBody, tc.swapTarget)
			assert.Contains(t, plainBody, tc.wantFragment)

			htmx := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
			htmx.Header.Set("Hx-Request", "true")
			fragment := httptest.NewRecorder()
			handler.ServeHTTP(fragment, htmx)
			require.Equal(t, http.StatusOK, fragment.Code, fragment.Body.String())
			fragmentBody := fragment.Body.String()
			assert.NotContains(t, fragmentBody, "<!doctype html>")
			assert.Contains(t, fragmentBody, tc.rootID)
			assert.Contains(t, fragmentBody, tc.swapTarget)
			assert.Contains(t, fragmentBody, tc.wantFragment)
		})
	}
}

func TestResearchPlayerWindowQuery(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	_ = addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 12,
		StatsJSON: `{"PASS_YDS":[91812,91811,91810,91809,91808,` +
			`91807,91806,91805,91804,91803,91802,91801]}`,
		UpdatedAt: now,
	}))

	get := func(query string) string {
		t.Helper()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/build/players/3918298"+query,
			nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}

	l5 := get("")
	assert.Contains(t, l5, "91808")
	assert.NotContains(t, l5, "91807", "default window shows only the last five games")
	assert.Contains(t, l5, "Last 5 Games · Pass Yds")
	assert.Contains(t, l5, `data-track="research-window-toggle"`)
	assert.Contains(t, l5, "window=l10")
	assert.Contains(t, l5, "window=season")
	assert.Contains(t, l5, `class="" data-player-chart-scroll`, "L5 fits a phone without chart scrolling")
	assert.NotContains(t, l5, `data-chart-dense`)

	l10 := get("?window=l10")
	assert.Contains(t, l10, "91803")
	assert.NotContains(t, l10, "91802", "l10 shows ten games")
	assert.Contains(t, l10, "Last 10 Games · Pass Yds")
	assert.Contains(t, l10, "overflow-x-auto")
	assert.Contains(t, l10, "min-width: ")
	assert.Contains(t, l10, `data-chart-dense="true"`)
	assert.Contains(t, l10, "--chart-compact-min-width: 384px")
	assert.NotContains(t, l10, `data-chart-hide-results`)

	season := get("?window=season")
	assert.Contains(t, season, "91801")
	assert.Contains(t, season, "Season · Pass Yds")
	assert.Contains(t, season, `data-chart-hide-results="true"`)
	assert.Contains(t, season, "--chart-compact-min-width: 444px")

	fallback := get("?window=bogus")
	assert.NotContains(t, fallback, "91807", "unknown windows fall back to l5")
}

func TestResearchPlayerVisualSummaryHistoricalLinesAndCorrelatedTrends(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)
	ctx := t.Context()
	now := time.Now().UTC()

	require.NoError(t, fixture.store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID:  "4241479",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Khalil Shakir",
			Position:   "WR",
			UpdatedAt:  now,
		},
	}))

	// Five played weeks plus one current prop line for the target overlay.
	opponents := []string{"KC", "BAL", "NYJ", "NE", "CIN"}
	gameIDs := make([]string, 0, len(opponents))
	for i, opp := range opponents {
		id := fmt.Sprintf("hist-g%d", i+1)
		gameIDs = append(gameIDs, id)
		home := "BUF"
		away := opp
		if i%2 == 1 {
			home, away = opp, "BUF"
		}
		_, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        id,
			WeekID:    fixture.week.ID,
			HomeTeam:  home,
			AwayTeam:  away,
			HomeName:  home,
			AwayName:  away,
			Kickoff:   now.Add(-time.Duration(6-i) * 24 * time.Hour),
			Status:    db.GameFinal,
			UpdatedAt: now,
		})
		require.NoError(t, err)
	}

	require.NoError(t, fixture.store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "4241479",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[90,80,70,60,50]}`,
		GamesJSON: `[
			{"eventId":"hist-g5","week":5,"opponent":"KC","atVs":"@"},
			{"eventId":"hist-g4","week":4,"opponent":"BAL","atVs":"vs"},
			{"eventId":"hist-g3","week":3,"opponent":"NYJ","atVs":"@"},
			{"eventId":"hist-g2","week":2,"opponent":"NE","atVs":"vs"},
			{"eventId":"hist-g1","week":1,"opponent":"CIN","atVs":"@"}
		]`,
		UpdatedAt: now,
	}))
	_, err := fixture.store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(55.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	historical := make([]db.HistoricalLine, 0, len(gameIDs))
	for _, id := range gameIDs {
		line := 60.0
		historical = append(historical, db.HistoricalLine{
			GameID:     id,
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerID:   "4241479",
			PlayerName: "Khalil Shakir",
			Line:       line,
			CapturedAt: now,
		})
	}
	written, err := fixture.store.UpsertHistoricalLines(ctx, historical)
	require.NoError(t, err)
	require.Equal(t, len(historical), written)

	require.NoError(t, fixture.store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     1,
			ESPNID:      "4241479",
			PlayerName:  "Khalil Shakir",
			Team:        "BUF",
			Opponent:    "CIN",
			Position:    "WR",
			OffensePct:  0.60,
			Targets:     4,
			TargetShare: 0.18,
			RecYds:      50,
			UpdatedAt:   now,
		},
		{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     2,
			ESPNID:      "4241479",
			PlayerName:  "Khalil Shakir",
			Team:        "BUF",
			Opponent:    "NE",
			Position:    "WR",
			OffensePct:  0.65,
			Targets:     5,
			TargetShare: 0.20,
			RecYds:      60,
			UpdatedAt:   now,
		},
		{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     3,
			ESPNID:      "4241479",
			PlayerName:  "Khalil Shakir",
			Team:        "BUF",
			Opponent:    "NYJ",
			Position:    "WR",
			OffensePct:  0.80,
			Targets:     8,
			TargetShare: 0.28,
			RecYds:      70,
			UpdatedAt:   now,
		},
		{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     4,
			ESPNID:      "4241479",
			PlayerName:  "Khalil Shakir",
			Team:        "BUF",
			Opponent:    "BAL",
			Position:    "WR",
			OffensePct:  0.85,
			Targets:     9,
			TargetShare: 0.30,
			RecYds:      80,
			UpdatedAt:   now,
		},
		{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     5,
			ESPNID:      "4241479",
			PlayerName:  "Khalil Shakir",
			Team:        "BUF",
			Opponent:    "KC",
			Position:    "WR",
			OffensePct:  0.90,
			Targets:     10,
			TargetShare: 0.32,
			RecYds:      90,
			UpdatedAt:   now,
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/build/players/4241479", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Beat own line pill and condensed shape summary.
	assert.NotContains(t, body, "data-hit-dot-strip")
	assert.Contains(t, body, "Beat own line")
	assert.Contains(t, body, "3/5", "three of five games cleared the 60-yard historical line")
	assert.Contains(t, body, `data-bar-own-line="Week line 60 &middot; Beat"`)
	assert.Contains(t, body, `data-bar-own-line="Week line 60 &middot; Missed"`)

	// Range bullet with shared scale.
	assert.Contains(t, body, "data-range-bullet")
	assert.Contains(t, body, "L5 range")
	assert.Contains(t, body, "L5 median")
	assert.Contains(t, body, "Season mean")

	// Per-bar historical line ticks and tap-detail labels.
	assert.Contains(t, body, "data-own-line-tick")
	assert.Contains(t, body, "Week line 60")
	assert.Contains(t, body, `data-track="research-bar-inspect"`)
	assert.Contains(t, body, `data-bar-inspect="1"`)
	assert.Contains(t, body, "data-bar-detail-strip")
	assert.Contains(t, body, "data-chart-cols")

	// Correlated trend rows aligned under the chart.
	assert.Contains(t, body, "data-correlated-stats")
	assert.Contains(t, body, `data-correlated-stat="snap_pct"`)
	assert.Contains(t, body, `data-correlated-stat="targets"`)
	assert.Contains(t, body, `data-correlated-stat="target_share"`)
	assert.Contains(t, body, `data-trend="up"`)
	assert.Contains(t, body, `data-track="research-overlay-toggle"`)
	assert.Contains(t, body, `data-overlay-toggle="snap_pct"`)
	assert.Contains(t, body, "data-player-chart-overlay")
	assert.Contains(t, body, `data-overlay-series="snap_pct"`)
	assert.Contains(t, body, "ui-overlay-dot")
	assert.Contains(t, body, "Snap %")
	assert.Contains(t, body, "Targets")
	assert.Contains(t, body, "Target Share")
	assert.Contains(t, body, `title="Recent 3 avg 85% vs season 76% (&#43;9%)"`)
	assert.Contains(t, body, `title="Recent 3 avg 30% vs season 26% (&#43;4%)"`,
		"percent metrics format their delta in percentage points")
	assert.Contains(t, body, "&#43;4%")
	assert.NotContains(t, body, "&#43;0.0")

	// Window toggle links keep the active market.
	assert.Contains(t, body, `data-track="research-window-toggle"`)
	assert.Contains(t, body, "/build/players/4241479?market=REC_YDS")
	assert.Contains(t, body, "window=l10")
	assert.Contains(t, body, "window=season")
}

func TestResearchBetWindowQuery(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 12,
		StatsJSON: `{"PASS_YDS":[91812,91811,91810,91809,91808,` +
			`91807,91806,91805,91804,91803,91802,91801]}`,
		UpdatedAt: now,
	}))

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	get := func(window string) string {
		t.Helper()
		query := values.Encode()
		if window != "" {
			query += "&window=" + window
		}
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+query, nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}

	season := get("season")
	assert.Contains(t, season, "91801", "the bet page honors the window query")

	fallback := get("")
	assert.NotContains(t, fallback, "91802", "the bet page defaults to l5")
}

func TestResearchMatchesHandler(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "4241479",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Gabriel Davis",
			Position:   "WR",
			UpdatedAt:  now,
		},
	}))
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Gabe Davis",
			Side:       "OVER",
			Line:       new(45.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// 1. Missing required fields returns 400
	formBad := url.Values{
		"odds_name": {""},
		"team":      {"BUF"},
	}
	reqBad := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/build/matches",
		strings.NewReader(formBad.Encode()),
	)
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	assert.Equal(t, http.StatusBadRequest, recBad.Code)

	// 2. Successful match fix saves manual=1 and redirects
	formGood := url.Values{
		"odds_name":  {"Gabe Davis"},
		"team":       {"BUF"},
		"athlete_id": {"4241479"},
		"game_id":    {game.ID},
	}
	reqGood := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/build/matches",
		strings.NewReader(formGood.Encode()),
	)
	reqGood.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recGood := httptest.NewRecorder()
	handler.ServeHTTP(recGood, reqGood)
	assert.Equal(t, http.StatusSeeOther, recGood.Code)
	assert.Equal(t, "/build", recGood.Header().Get("Location"))

	// Verify player match resolved
	aid, team, err := fixture.store.ResolvePlayerMatch(t.Context(), "Gabe Davis", "BUF", "MIA")
	require.NoError(t, err)
	assert.Equal(t, "4241479", aid)
	assert.Equal(t, "BUF", team)

	// 3. HTMX submission returns updated partial
	reqHTMX := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/build/matches",
		strings.NewReader(formGood.Encode()),
	)
	reqHTMX.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqHTMX.Header.Set("Hx-Request", "true")
	recHTMX := httptest.NewRecorder()
	handler.ServeHTTP(recHTMX, reqHTMX)
	assert.Equal(t, http.StatusOK, recHTMX.Code)
	bodyHTMX := recHTMX.Body.String()
	assert.NotContains(t, bodyHTMX, "<!doctype html>")
	assert.Contains(t, bodyHTMX, "Key Injuries")
	assert.Contains(t, bodyHTMX, "Manual")
}

func TestResearchLinksOnSlipLegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	upcomingGame := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, upcomingGame)
	startedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "401772099",
		WeekID:    fixture.week.ID,
		HomeTeam:  "NYJ",
		AwayTeam:  "KC",
		Kickoff:   time.Now().UTC().Add(-2 * time.Hour),
		Status:    db.GameFinal,
		UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// Add upcoming player leg with PlayerID -> /build/bet
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &upcomingGame.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 265.5 Pass Yds",
		PlayerID:   new("3918298"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(265.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// Add upcoming game market leg -> /build/bet
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &upcomingGame.ID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "Bills -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Add OTHER custom leg on upcoming game -> falls back to /build sheet
	otherLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &upcomingGame.ID,
		MarketType: "OTHER",
		Selection:  "Custom boost",
		Odds:       150,
	})
	require.NoError(t, err)

	// Add kicked-off player leg -> falls back to /build sheet
	startedLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &startedGame.ID,
		MarketType: "RUSH_YDS",
		Selection:  "Isiah Pacheco Over 60.5 Rush Yds",
		PlayerID:   new("4361529"),
		PlayerName: new("Isiah Pacheco"),
		Side:       new("OVER"),
		Line:       new(60.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// Render slip
	slipIDText := strconv.FormatInt(fixture.slip.ID, 10)
	slipPath := "/slips/" + slipIDText
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPath, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Upcoming non-OTHER legs expand an inline preview at /build/bet/preview
	// that links to /build/bet with from and slip_id.
	playerQuery := url.Values{
		"from":        {slipPath},
		"game_id":     {upcomingGame.ID},
		"market":      {"PASS_YDS"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"slip_id":     {slipIDText},
	}.Encode()
	spreadQuery := url.Values{
		"from":    {slipPath},
		"game_id": {upcomingGame.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"slip_id": {slipIDText},
		"team":    {"BUF"},
	}.Encode()
	expectedPlayerPreview := "/build/bet/preview?" + playerQuery
	expectedSpreadPreview := "/build/bet/preview?" + spreadQuery
	expectedPlayerHref := "/build/bet?" + playerQuery
	escapeAttrURL := func(u string) string {
		return strings.ReplaceAll(strings.ReplaceAll(u, "&", "&amp;"), "+", "&#43;")
	}
	assert.Contains(t, body, `hx-get="`+escapeAttrURL(expectedPlayerPreview)+`"`)
	assert.Contains(t, body, `hx-get="`+escapeAttrURL(expectedSpreadPreview)+`"`)
	assert.Contains(t, body, `hx-trigger="click"`)
	assert.Contains(t, body, `data-load-once`)
	assert.NotContains(t, body, `hx-trigger="click once"`)

	// Opening the preview loads the inline summary and links to the detailed research page.
	previewReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, expectedPlayerPreview, nil)
	previewRec := httptest.NewRecorder()
	handler.ServeHTTP(previewRec, previewReq)
	assert.Equal(t, http.StatusOK, previewRec.Code)
	assert.Contains(t, previewRec.Body.String(), escapeAttrURL(expectedPlayerHref))
	assert.Contains(t, previewRec.Body.String(), "Full breakdown &amp; charts &rarr;")

	// OTHER and kicked-off legs fall back to /build player or game sheets.
	assert.Contains(
		t,
		body,
		"/build/games/"+upcomingGame.ID+"?leg_id="+strconv.FormatInt(otherLeg.ID, 10),
	)
	assert.Contains(
		t,
		body,
		"/build/players/4361529?leg_id="+strconv.FormatInt(
			startedLeg.ID,
			10,
		)+"&amp;line=60.5&amp;market=RUSH_YDS",
	)
	assert.Contains(t, body, "<span>Research</span>")
}

func TestResearchGameRendersLogosAndPortraits(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Now().UTC()
	injuriesJSON := `[
		{
			"team": {
				"id": "2",
				"displayName": "Buffalo Bills",
				"abbreviation": "BUF",
				"logo": "https://a.espncdn.com/i/teamlogos/nfl/500/buf-inj.png"
			},
			"injuries": [
				{
					"status": "Questionable",
					"athlete": {
						"id": "4362628",
						"fullName": "Dalton Kincaid",
						"position": {"abbreviation": "TE"},
						"headshot": {"href": "https://a.espncdn.com/i/headshots/nfl/players/full/4362628.png"}
					},
					"details": {"type": "Knee", "detail": "Limited"}
				},
				{
					"status": "Out",
					"athlete": {
						"id": "9999999",
						"fullName": "Rookie Tackle",
						"position": {"abbreviation": "OT"}
					},
					"details": {"type": "Ankle", "detail": "DNP"}
				}
			]
		}
	]`

	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772099",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"),
		AwayLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"),
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    gameKickoff(),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	_, err = fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)

	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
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
	}))

	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/"+game.ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	// Matchup header logos
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"`)
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)
	// Injury team logo
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf-inj.png"`)
	// Injury row portrait + missing headshot initials fallback
	assert.Contains(t, body, `src="https://a.espncdn.com/i/headshots/nfl/players/full/4362628.png"`)
	assert.Contains(t, body, `>DK</span>`)
	assert.Contains(t, body, `>RT</span>`)
	// Matched player portrait
	assert.Contains(t, body, `src="https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png"`)
	assert.Contains(t, body, `>JA</span>`)
}

func TestResearchPlayerRendersPortraitAndTeamLogo(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Now().UTC()

	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772088",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"),
		AwayLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"),
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    gameKickoff(),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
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
			AthleteID:   "4361579",
			Team:        "MIA",
			ESPNTeamID:  "15",
			FullName:    "De'Von Achane",
			Position:    "RB",
			HeadshotURL: "",
			UpdatedAt:   now,
		},
	}))

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/3918298", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `src="https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png"`)
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)
	assert.Contains(t, body, `>JA</span>`)
	assert.Contains(t, body, `data-player-jersey>#17</span>`)

	reqNoImg := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/4361579", nil)
	recNoImg := httptest.NewRecorder()
	handler.ServeHTTP(recNoImg, reqNoImg)
	assert.Equal(t, http.StatusOK, recNoImg.Code)
	bodyNoImg := recNoImg.Body.String()
	assert.Contains(t, bodyNoImg, `src="https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"`)
	assert.Contains(t, bodyNoImg, `>DA</span>`)
	assert.NotContains(t, bodyNoImg, `src=""`)
	assert.NotContains(t, bodyNoImg, `data-player-jersey`)
}

func TestResearchPlayerSurfacesNFLverseMetricsAndHTMX(t *testing.T) {
	t.Parallel()

	seedResearchNFLverse := func(t *testing.T, fixture *slipFixture, syncedAt time.Time) {
		t.Helper()
		addGame(t, fixture, gameKickoff())
		require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
			{AthleteID: "3918298", FullName: "James Cook", Team: "BUF", Position: "RB", UpdatedAt: syncedAt},
		}))
		statsJSON := `{"RUSH_YDS":[95,82,74,110,68],"REC_YDS":[25,18,32,12,20],"RUSH_REC_YDS":[120,100,106,122,88]}`
		require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
			AthleteID: "3918298", GamesPlayed: 5, StatsJSON: statsJSON, UpdatedAt: syncedAt,
		}))

		teams := []string{"BUF", "MIA", "BAL", "SF"}
		teamWeeks := make([]db.NFLverseTeamWeek, 0, len(teams))
		for i, abbr := range teams {
			teamWeeks = append(teamWeeks, db.NFLverseTeamWeek{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              abbr,
				DefPassEPAAllowed: float64(i) * 0.05,            // MIA is #2 pass def
				DefRushEPAAllowed: float64(len(teams)-i) * 0.05, // MIA is #3 rush def
				UpdatedAt:         syncedAt,
			})
		}
		_, err := fixture.store.UpsertNFLverseTeamWeeks(t.Context(), teamWeeks)
		require.NoError(t, err)
		require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", syncedAt, nil))

		var playerWeeks []db.NFLversePlayerWeek
		for wk := 1; wk <= 3; wk++ {
			playerWeeks = append(playerWeeks, db.NFLversePlayerWeek{
				Season:      2026,
				SeasonType:  2,
				WeekNum:     wk,
				ESPNID:      "3918298",
				Team:        "BUF",
				OffensePct:  0.72,
				TargetShare: 0.14,
				WOPR:        0.38,
				UpdatedAt:   syncedAt,
			})
		}
		_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), playerWeeks)
		require.NoError(t, err)
	}

	t.Run("fresh nflverse surfaces position usage tiles and HTMX market swap", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		seedResearchNFLverse(t, fixture, time.Now().UTC())
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		// 1. HTMX partial swap via GET /build/players/3918298 (RB defaults to RUSH_YDS).
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/3918298", nil)
		req.Header.Set("Hx-Request", "true")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "Snap % (L3)")
		assert.Contains(t, body, "72%")
		assert.Contains(t, body, "Carries/g (L3)")
		assert.Contains(t, body, "Targets/g (L3)")
		assert.Contains(t, body, "RZ Opps/g")
		assert.Contains(t, body, "Last 5 Games · Rush Yds")
		// Partial response should not include full page wrapper.
		assert.NotContains(t, body, `id="research-panel"`)

		// 2. HTMX market tab swap to REC_YDS switches active market chart.
		reqRec := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/players/3918298?market=REC_YDS", nil,
		)
		reqRec.Header.Set("Hx-Request", "true")
		recSwap := httptest.NewRecorder()
		handler.ServeHTTP(recSwap, reqRec)
		require.Equal(t, http.StatusOK, recSwap.Code)

		swapBody := recSwap.Body.String()
		assert.Contains(t, swapBody, "Last 5 Games · Rec Yds")

		// 3. HTMX market tab swap to RUSH_REC_YDS switches the chart to the
		// combined scrimmage-yards series and keeps its tab selected.
		reqCombined := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/players/3918298?market=RUSH_REC_YDS", nil,
		)
		reqCombined.Header.Set("Hx-Request", "true")
		recCombined := httptest.NewRecorder()
		handler.ServeHTTP(recCombined, reqCombined)
		require.Equal(t, http.StatusOK, recCombined.Code)

		combinedBody := html.UnescapeString(recCombined.Body.String())
		assert.Contains(t, combinedBody, "Last 5 Games · Rush + Rec Yds")
		assert.Contains(t, combinedBody, `href="/build/players/3918298?market=RUSH_REC_YDS"`)
	})

	t.Run("stale nflverse fails soft without usage tiles", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		seedResearchNFLverse(t, fixture, time.Now().UTC().Add(-8*24*time.Hour))
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/3918298", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "James Cook")
		assert.NotContains(t, body, "Snap % (L3)")
		assert.NotContains(t, body, "Target share")
		assert.NotContains(t, body, "WOPR")
		assert.NotContains(t, body, "Opp Rush Def")
	})
}

func TestResearchGameResolvesTeamHintInMemory(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:   "5001",
			Team:        "BUF",
			ESPNTeamID:  "2",
			FullName:    "Ollie Gordon",
			Position:    "RB",
			HeadshotURL: "https://example.com/buf-ollie.png",
			UpdatedAt:   now,
		},
		{
			AthleteID:   "5002",
			Team:        "MIA",
			ESPNTeamID:  "15",
			FullName:    "Ollie Gordon II",
			Position:    "RB",
			HeadshotURL: "https://example.com/mia-ollie.png",
			UpdatedAt:   now,
		},
		{
			AthleteID:  "6001",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Chris Jones",
			Position:   "DT",
			UpdatedAt:  now,
		},
		{
			AthleteID:  "6002",
			Team:       "MIA",
			ESPNTeamID: "15",
			FullName:   "Chris Jones",
			Position:   "DT",
			UpdatedAt:  now,
		},
	}))

	oddsFetched := time.Date(2026, time.November, 9, 14, 0, 0, 0, time.UTC)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			Team:       "",
			PlayerName: "Ollie Gordon II (MIA)",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      -110,
			FetchedAt:  oddsFetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "",
			PlayerName: "Chris Jones",
			Side:       "YES",
			Price:      +500,
			FetchedAt:  oddsFetched,
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/"+game.ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Ollie Gordon II (MIA)")
	assert.Contains(t, body, "Ollie Gordon II")
	assert.Contains(t, body, "https://example.com/mia-ollie.png")
	assert.Contains(t, body, "Auto")
	assert.Contains(t, body, "Chris Jones")
	assert.Contains(t, body, "Unmatched")
}

func TestResearchGameDropsStalePropPlayers(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	staleFetch := time.Date(2026, time.November, 9, 10, 0, 0, 0, time.UTC)
	freshFetch := time.Date(2026, time.November, 9, 14, 0, 0, 0, time.UTC)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			PlayerName: "Stale Runner",
			Side:       "OVER",
			Line:       new(30.5),
			Price:      -110,
			FetchedAt:  staleFetch,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -110,
			FetchedAt:  freshFetch,
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/"+game.ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Josh Allen")
	assert.NotContains(t, body, "Stale Runner")
}

func TestResearchGameIncludesTruncatedRosterInjuries(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	injuriesJSON := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Out",
					"athlete": {"id": "999", "fullName": "Curtis Samuel", "position": {"abbreviation": "WR"}},
					"details": {"type": "Foot"}
				}
			]
		}
	]`
	_, err := fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:    "4362887",
			Team:         "BUF",
			ESPNTeamID:   "2",
			FullName:     "Dalton Kincaid",
			Position:     "TE",
			HeadshotURL:  "https://a.espncdn.com/i/headshots/nfl/players/full/4362887.png",
			InjuryStatus: "Out",
			InjuryDate:   "2026-11-20T17:00Z",
			UpdatedAt:    now,
		},
		{
			AthleteID:    "5550001",
			Team:         "BUF",
			ESPNTeamID:   "2",
			FullName:     "Depth Linebacker",
			Position:     "LB",
			InjuryStatus: "Out",
			InjuryDate:   "2026-11-20T17:00Z",
			UpdatedAt:    now,
		},
	}))

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/games/"+game.ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Key Injuries")
	assert.Contains(t, body, "Curtis Samuel")
	assert.Contains(t, body, "Dalton Kincaid")
	assert.NotContains(t, body, "Depth Linebacker")
}

func TestResearchPlayerMarketTabResolvesOwnLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID: "3918298",
			Team:      "BUF",
			FullName:  "Josh Allen",
			Position:  "QB",
			UpdatedAt: now,
		},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280,310,195,240,265],"RUSH_YDS":[45,30,55,20,40]}`,
		UpdatedAt:   now,
	}))

	fetched := time.Date(2026, time.November, 9, 14, 0, 0, 0, time.UTC)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	// Pass Yards tab: resolves 245.5 and tab links omit &line=.
	reqPass := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/players/3918298?market=PASS_YDS", nil,
	)
	recPass := httptest.NewRecorder()
	handler.ServeHTTP(recPass, reqPass)
	require.Equal(t, http.StatusOK, recPass.Code)
	passBody := recPass.Body.String()
	assert.Contains(t, passBody, `O/U 245.5`)
	assert.Contains(t, passBody, `href="/build/players/3918298?market=RUSH_YDS"`)
	assert.NotContains(t, passBody, `market=RUSH_YDS&amp;line=`)
	assert.NotContains(t, passBody, `market=RUSH_YDS&line=`)

	// Rush Yards tab: resolves its own 42.5 line instead of carrying 245.5.
	reqRush := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/players/3918298?market=RUSH_YDS", nil,
	)
	recRush := httptest.NewRecorder()
	handler.ServeHTTP(recRush, reqRush)
	require.Equal(t, http.StatusOK, recRush.Code)
	assert.Contains(
		t,
		recRush.Body.String(),
		`O/U 42.5`,
	)

	// Explicit ?line= still overrides.
	reqOverride := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/players/3918298?market=RUSH_YDS&line=50.5", nil,
	)
	recOverride := httptest.NewRecorder()
	handler.ServeHTTP(recOverride, reqOverride)
	require.Equal(t, http.StatusOK, recOverride.Code)
	assert.Contains(
		t,
		recOverride.Body.String(),
		`O/U 50.5`,
	)
}

func TestResearchPlayerRichChartsAndMatchupContext(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff()) // BUF (home) vs MIA (away)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:    "4241479",
			Team:         "BUF",
			FullName:     "Khalil Shakir",
			Position:     "WR",
			InjuryStatus: "Questionable",
			UpdatedAt:    now,
		},
	}))

	// 6 games most-recent first: 5 of 6 over 74.5; L5 is [90, 80, 110, 50, 85] -> 4/5 hit, range 50–110.
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "4241479",
		GamesPlayed: 6,
		StatsJSON:   `{"REC_YDS":[90,80,110,50,85,100]}`,
		GamesJSON: `[
			{"eventId":"6","week":6,"opponent":"KC","atVs":"@","result":"W","score":"24-20"},
			{"eventId":"5","week":5,"opponent":"BAL","atVs":"vs","result":"L","score":"20-27"},
			{"eventId":"4","week":4,"opponent":"NYJ","atVs":"@","result":"W","score":"30-10"},
			{"eventId":"3","week":3,"opponent":"NE","atVs":"vs","result":"W","score":"28-14"},
			{"eventId":"2","week":2,"opponent":"CIN","atVs":"@","result":"L","score":"17-24"}
		]`,
		UpdatedAt: now,
	}))

	// Cached game weather + spread/total + player prop line.
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 42.0, 14.0, 0, 0, now)
	require.NoError(t, err)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "HOME",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(48.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(74.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// Fresh nflverse team + player weeks for overall/pos defense ranks and Opp Defense L5.
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "KC",
			DefPassEPAAllowed: 0.05,
			DefRushEPAAllowed: 0.05,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "MIA",
			DefPassEPAAllowed: 0.25,
			DefRushEPAAllowed: 0.25,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BAL",
			DefPassEPAAllowed: 0.10,
			DefRushEPAAllowed: 0.10,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)
	_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       1,
			ESPNID:        "4241479",
			PlayerName:    "Khalil Shakir",
			Team:          "BUF",
			Opponent:      "KC",
			Position:      "WR",
			OffensePct:    0.82,
			TargetShare:   0.26,
			AirYardsShare: 0.31,
			WOPR:          0.62,
			RecYds:        90,
			UpdatedAt:     now,
		},
		{
			Season:     2026,
			SeasonType: 2,
			WeekNum:    1,
			ESPNID:     "4362628",
			PlayerName: "Ja'Marr Chase",
			Team:       "CIN",
			Opponent:   "MIA",
			Position:   "WR",
			RecYds:     112,
			UpdatedAt:  now,
		},
		{
			Season:     2026,
			SeasonType: 2,
			WeekNum:    2,
			ESPNID:     "4047646",
			PlayerName: "Garrett Wilson",
			Team:       "NYJ",
			Opponent:   "MIA",
			Position:   "WR",
			RecYds:     68,
			UpdatedAt:  now,
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/4241479", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()

	// Injury badge & phone-first matchup strip.
	assert.Contains(t, body, "Questionable")
	assert.Contains(t, body, "vs MIA")
	assert.Contains(t, body, `Spread <span class="font-mono font-semibold tabular-nums text-surface-ink">-3.5</span>`)
	assert.Contains(t, body, `O/U <span class="font-mono font-semibold tabular-nums text-surface-ink">48.5</span>`)
	assert.Contains(t, body, "42°F · 14 mph")

	// Condensed shape summary: range bullet stays in the chart card; the
	// duplicate hit-dot and season-hit strips are gone.
	assert.NotContains(t, body, "data-hit-dot-strip")
	assert.NotContains(t, body, "data-season-hit-strip")
	assert.Contains(t, body, "L5 range")
	assert.Contains(t, body, "50–110")

	// WR position-tailored usage tiles.
	assert.Contains(t, body, "Snap % (L3)")
	assert.Contains(t, body, "82%")
	assert.Contains(t, body, "Target share")
	assert.Contains(t, body, "26.0%")
	assert.Contains(t, body, "Air Yards %")
	assert.Contains(t, body, "31.0%")
	assert.Contains(t, body, "WOPR")
	assert.Contains(t, body, "0.62")

	// Dotted O/U reference line appears on both charts (player L5 + opp defense L5),
	// and each chart's legend names the line above the plot instead of stacking a
	// badge on top of the bars.
	assert.Equal(t, 2, strings.Count(
		body,
		`class="pointer-events-none absolute inset-x-0 z-10 border-t-2 border-dashed border-warning"`,
	))
	assert.Equal(t, 2, strings.Count(
		body,
		`<span class="font-mono font-semibold tabular-nums text-warning-ink">O/U 74.5</span>`,
	))

	// Player L5 bar opponent labels and defense-rank badges.
	assert.Contains(t, body, "@KC")
	assert.Contains(t, body, "vs BAL")
	assert.Contains(t, body, "Def #1")
	assert.Contains(t, body, "vs WR #1")
	assert.Contains(t, body, "bar-hit")
	assert.Contains(t, body, "bar-miss")
	assert.Contains(t, body, "badge-lost")

	// Opposing defense L5 chart.
	assert.Contains(t, body, "MIA Defense · Last 5 vs WR1 · Rec Yds")
	assert.Contains(t, body, "Def #3")
	assert.Contains(t, body, "vs WR #2")
	assert.Contains(t, body, "J. Chase")
	assert.Contains(t, body, "CIN · W1")
	assert.Contains(t, body, "G. Wilson")
	assert.Contains(t, body, "NYJ · W2")
}

func TestResearchPlayerNFLverseFallbackForWR(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	ctx := t.Context()
	now := time.Now().UTC()

	week, err := fixture.store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	_, err = fixture.store.UpsertGame(ctx, db.Game{
		ID:       "401999101",
		WeekID:   week.ID,
		HomeTeam: "PHI",
		AwayTeam: "DAL",
		HomeName: "Philadelphia Eagles",
		AwayName: "Dallas Cowboys",
		Kickoff:  now.Add(48 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "5083754",
			Team:      "DAL",
			FullName:  "Ryan Flournoy",
			Position:  "WR",
			UpdatedAt: now,
		},
	}))
	_, err = fixture.store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     "401999101",
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "DAL",
			PlayerName: "Ryan Flournoy",
			Side:       "OVER",
			Line:       new(32.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	// Intentionally no player_gamelogs row — only nflverse_player_weeks.
	_, err = fixture.store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			ESPNID:     "5083754",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    9,
			Team:       "DAL",
			Opponent:   "IND",
			PlayerName: "Ryan Flournoy",
			Position:   "WR",
			RecYds:     53,
			Receptions: 4,
			OffensePct: 0.72,
			UpdatedAt:  now,
		},
		{
			ESPNID:     "5083754",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    8,
			Team:       "DAL",
			Opponent:   "NYG",
			PlayerName: "Ryan Flournoy",
			Position:   "WR",
			RecYds:     28,
			Receptions: 2,
			OffensePct: 0.65,
			UpdatedAt:  now,
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/build/players/5083754", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Ryan Flournoy")
	assert.Contains(t, body, "Last 5 Games · Rec Yds")
	assert.NotContains(t, body, "No game log stats available for this market.")
	assert.Contains(t, body, "53")
	assert.Contains(t, body, "28")
	assert.Contains(t, body, "IND")
	assert.Contains(t, body, "NYG")
	assert.Contains(t, body, "2 GP")
}

// seedResearchExplorer writes one upcoming game, a rostered player, and a mix
// of game and prop odds the explorer can read from cache.
func seedResearchExplorer(t *testing.T, fixture *slipFixture, game db.Game) {
	t.Helper()

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
	}))
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      +120,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      +120,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
}

func TestResearchGamePropsLoadsPropsAndReturnsGameSheet(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	form := url.Values{"game_id": {game.ID}}
	reqProps := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/build/games/"+game.ID+"/props",
		strings.NewReader(form.Encode()),
	)
	reqProps.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqProps.Header.Set("Hx-Request", "true")
	recProps := httptest.NewRecorder()
	handler.ServeHTTP(recProps, reqProps)
	require.Equal(t, http.StatusOK, recProps.Code)
	assert.Equal(t, []string{game.ID}, refresher.propsSynced)
	body := recProps.Body.String()
	assert.NotContains(t, body, "<!doctype html>")
	assert.Contains(t, body, "Key Injuries")
	assert.Contains(t, body, "Player Matches")
}

func seedBetResearchPlayer(t *testing.T, fixture *slipFixture, game db.Game) {
	t.Helper()

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280,310,195,240,265]}`,
		UpdatedAt:   now,
	}))

	row := func(book, side string, price int) db.Odds {
		return db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       side,
			Line:       new(265.5),
			Price:      price,
			FetchedAt:  now,
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		row("betmgm", "OVER", -115),
		row("betmgm", "UNDER", -105),
		row("draftkings", "OVER", -110),
		row("draftkings", "UNDER", -110),
		row("fanduel", "OVER", -105),
		row("fanduel", "UNDER", -115),
	})
	require.NoError(t, err)
}

func TestResearchBetPlayerPropRendersPlayerResearchAndPrices(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	homeBook := "fanduel"
	updated, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, &homeBook)
	require.NoError(t, err)

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, updated, refresher)

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
		"from":      {"/build?cat=passing"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
	assert.Contains(t, body, "MIA @ BUF")
	assert.Contains(t, body, "Book prices (3)")
	assert.Contains(t, body, "Your book")
	assert.Contains(t, body, "De-vig fair")
	assert.Contains(t, body, ">fanduel<")
	assert.Contains(t, body, `data-provenance="Fair No-Vig Est."`)
	assert.Contains(t, body, `data-term-tip="fair-odds"`)
	assert.Contains(t, body, `data-track="research-books-toggle"`)
	assert.Contains(t, body, "Fair reference")

	summaryStart := strings.Index(body, "data-bet-summary")
	playerStart := strings.Index(body, `id="research-panel"`)
	require.Greater(t, summaryStart, -1)
	require.Greater(t, playerStart, summaryStart)
	summary := html.UnescapeString(body[summaryStart:playerStart])
	assert.Contains(t, summary, "Josh Allen Over 265.5 Pass Yds", "selection lives in the unified top card")
	assert.Contains(t, summary, "data-price-chance")
	assert.Contains(t, summary, "Add to slip")
	assert.Contains(t, body, "De-vig fair")
	assert.Contains(t, body, `data-term-tip="fair-odds"`)
	assert.Contains(t, body, "data-fdk-snapshot")
	assert.Contains(t, body, "data-all-books")
	assert.NotContains(t, summary, ">Consensus<", "the redundant consensus card is removed")
	assert.NotContains(t, summary, "Best price", "the redundant best-price card is removed")
	assert.NotContains(t, summary, ">Home book<", "the redundant home-book card is removed")
	assert.Contains(t, body, "data-leg-review")
	assert.NotContains(t, body, "lg:overflow-hidden", "standalone research page must scroll on desktop")
	assert.Contains(t, body, `data-chance-pill="`)
	assert.Contains(t, body, `data-value-pill="`)
	assert.Contains(t, body, "data-chance-receipt")
	assert.Contains(t, body, "data-value-receipt")
	assert.NotContains(t, body, "data-line-context")
	assert.NotContains(t, body, "Why this line is here")
	assert.NotContains(t, body, "data-bet-thesis")
	assert.NotContains(t, body, `data-track="research-why-toggle"`)
	assert.NotContains(t, body, "data-line-context-drivers")
	assert.NotContains(t, body, "data-expected-vs-actual")
	assert.NotContains(t, body, `data-line-context-row="Injury"`)
	assert.NotContains(t, body, `data-line-context-row="Last-5 median"`)
	assert.NotContains(t, body, "data-research-pillars")
	assert.NotContains(t, body, "data-research-warnings")
	assert.NotContains(t, body, "data-grade-breakdown")
	assert.NotContains(t, body, "data-build-descriptor")
	assert.NotContains(t, body, "Grade &amp; analyzer")
	assert.NotContains(t, body, "Build grade")
	assert.NotContains(t, body, "No scoring factors were applied to this bet.")
	assert.NotContains(t, body, `data-provenance="Vegas Implied"`)
	assert.NotContains(t, body, `data-provenance="Model Context"`)
	assert.NotContains(t, body, "Lottery ticket")
	assert.NotContains(t, body, "+EV")
	assert.Contains(t, body, "Last 5 Games · Pass Yds")
	assert.Contains(t, body, "L5 range")
	assert.Contains(t, body, "data-book-prices-table")
	assert.Contains(t, body, `data-book-logo="fanduel"`)
	assert.Contains(t, body, `data-book-logo="draftkings"`)
	assert.Contains(t, body, `data-player-embedded="true"`)
	assert.NotContains(t, body, "data-player-header", "embedded player omits the duplicate header")
	assert.NotContains(t, body, "data-player-matchup", "embedded player omits the duplicate matchup strip")
	assert.NotContains(t, body, "Full player sheet")
	assert.NotContains(t, body, "Full game sheet")
	assert.NotContains(t, body, "Team context")
	assert.Contains(t, body, `href="/build?cat=passing"`)
	assert.Contains(t, body, "formaction=\"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/legs\"")

	assert.Empty(t, refresher.propsSynced, "bet research must not fetch props")
}

func TestResearchBetLineContextShowsForecastInjuryMedianAndRank(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:    "3918298",
			Team:         "BUF",
			ESPNTeamID:   "2",
			FullName:     "Josh Allen",
			Position:     "QB",
			InjuryStatus: "Questionable",
			UpdatedAt:    now,
		},
		{
			AthleteID:    "4038941",
			Team:         "BUF",
			ESPNTeamID:   "2",
			FullName:     "Mitchell Trubisky",
			Position:     "QB",
			InjuryStatus: "Out",
			UpdatedAt:    now,
		},
	}))
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 55, 14, 22, 0.18, now)
	require.NoError(t, err)

	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BUF",
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "MIA",
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.NotContains(t, body, "data-line-context")
	assert.NotContains(t, body, "Why this line is here")
	assert.NotContains(t, body, "data-bet-thesis")
	assert.NotContains(t, body, "data-line-context-row")
	assert.Contains(t, body, "Questionable")
}

func TestResearchBetGameMarketRendersTeamContext(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 61, 9, 15, 0, now)
	require.NoError(t, err)

	row := func(book, market, team, side string, line *float64, price int) db.Odds {
		return db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: market,
			Team:       team,
			Side:       side,
			Line:       line,
			Price:      price,
			FetchedAt:  now,
		}
	}
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		row("draftkings", "SPREAD", "BUF", "TEAM", new(-3.5), -110),
		row("draftkings", "SPREAD", "MIA", "TEAM", new(3.5), -110),
		row("fanduel", "SPREAD", "BUF", "TEAM", new(-3.0), -105),
		row("fanduel", "SPREAD", "MIA", "TEAM", new(3.0), -115),
		row("betmgm", "SPREAD", "BUF", "TEAM", new(-3.0), -115),
		row("betmgm", "SPREAD", "MIA", "TEAM", new(3.0), -105),
		row("draftkings", "TOTAL", "", "OVER", new(47.5), -110),
		row("fanduel", "TOTAL", "", "OVER", new(47.5), -110),
		row("draftkings", "TOTAL", "", "UNDER", new(47.5), -110),
		row("fanduel", "TOTAL", "", "UNDER", new(47.5), -110),
		row("draftkings", "TEAM_TOTAL", "BUF", "OVER", new(21.5), -110),
		row("draftkings", "TEAM_TOTAL", "BUF", "UNDER", new(21.5), -110),
		row("fanduel", "TEAM_TOTAL", "BUF", "OVER", new(21.5), -110),
		row("fanduel", "TEAM_TOTAL", "BUF", "UNDER", new(21.5), -110),
	})
	require.NoError(t, err)

	injuriesJSON := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Questionable",
					"athlete": {"id": "3918298", "fullName": "Josh Allen", "position": {"abbreviation": "QB"}},
					"details": {"type": "Ankle"}
				}
			]
		}
	]`
	_, err = fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)

	// Prior settled games feed the recent L5 margin and total bars.
	prevWeek, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 8)
	require.NoError(t, err)
	addFinal := func(id, home, away string, homeScore, awayScore int) {
		t.Helper()
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:        id,
			WeekID:    prevWeek.ID,
			HomeTeam:  home,
			AwayTeam:  away,
			HomeName:  home,
			AwayName:  away,
			Kickoff:   now.Add(-72 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(homeScore),
			AwayScore: new(awayScore),
			UpdatedAt: now,
		})
		require.NoError(t, err)
	}
	addFinal("prev-buf-1", "BUF", "CLE", 24, 17)
	addFinal("prev-buf-2", "PIT", "BUF", 27, 20)
	addFinal("prev-buf-3", "BUF", "NYJ", 30, 20)
	_, err = fixture.store.UpsertHistoricalLines(t.Context(), []db.HistoricalLine{
		{GameID: "prev-buf-1", MarketType: "SPREAD", Team: "BUF", Line: -4.5, CapturedAt: now},
		{GameID: "prev-buf-1", MarketType: "TOTAL", Line: 44.5, CapturedAt: now},
		{GameID: "prev-buf-2", MarketType: "SPREAD", Team: "BUF", Line: 3.5, CapturedAt: now},
		{GameID: "prev-buf-2", MarketType: "TOTAL", Line: 45.5, CapturedAt: now},
		{GameID: "prev-buf-3", MarketType: "SPREAD", Team: "BUF", Line: -4.0, CapturedAt: now},
		{GameID: "prev-buf-3", MarketType: "TOTAL", Line: 48.5, CapturedAt: now},
	})
	require.NoError(t, err)

	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BUF",
			OffPassEPA:        0.12,
			OffRushEPA:        0.04,
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			PlaysPerGame:      68.5,
			PassRate:          0.62,
			SacksSuffered:     2,
			DefSacks:          3,
			DefQBHits:         4,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "MIA",
			OffPassEPA:        0.09,
			OffRushEPA:        0.01,
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			PlaysPerGame:      61.0,
			PassRate:          0.54,
			SacksSuffered:     3,
			DefSacks:          2,
			DefQBHits:         2,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	values := url.Values{
		"game_id": {game.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"team":    {"BUF"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, "data-team-context")
	assert.Contains(t, body, "data-team-hero")
	assert.Contains(t, body, "Head-to-head EPA matchup")
	assert.Contains(t, body, "data-epa-matchup-chart")
	for _, key := range []string{
		"away_off_pass_vs_home_def_pass",
		"away_off_rush_vs_home_def_rush",
		"home_off_pass_vs_away_def_pass",
		"home_off_rush_vs_away_def_rush",
	} {
		assert.Contains(t, body, `data-epa-matchup-row="`+key+`"`)
	}
	assert.Contains(t, body, "Soft #32")
	assert.Contains(t, body, "BUF")
	assert.Contains(t, body, "MIA")
	assert.Contains(t, body, "data-team-style-matchup")
	assert.Contains(t, body, `data-team-style-row="pace_plays"`)
	assert.Contains(t, body, `data-team-style-row="pace_pass_rate"`)
	assert.Contains(t, body, `data-team-style-row="away_ol_vs_home_pass_rush"`)
	assert.Contains(t, body, `data-team-style-row="home_ol_vs_away_pass_rush"`)
	assert.NotContains(t, body, "data-style-tier")
	assert.Contains(t, body, `data-term-tip="pace"`)
	assert.Contains(t, body, `data-term-tip="pass-rate"`)
	assert.Contains(t, body, `data-term-tip="pass-rush"`)
	assert.Contains(t, body, "62%")
	assert.NotContains(t, body, ">Market<", "the redundant 1-tile Market box is dropped")
	assert.Contains(t, body, "data-team-form-chart")
	assert.Contains(t, body, `data-default-mode="margin"`)
	assert.Contains(t, body, `data-team-form-panel="margin" data-bar-group`)
	assert.Contains(t, body, `data-team-form-panel="total" data-bar-group hidden`)
	assert.Contains(t, body, `data-team-form-toggle="margin"`)
	assert.Contains(t, body, `data-team-form-toggle="total"`)
	assert.Contains(t, body, `data-track="research-team-chart-toggle"`)
	assert.Contains(t, body, `data-track="research-epa-view-toggle"`)
	assert.Contains(t, body, `data-epa-view-toggle="matchup"`)
	assert.Contains(t, body, `data-epa-view-toggle="overall"`)
	assert.Contains(t, body, `data-epa-view-panel="matchup"`)
	assert.Contains(t, body, `data-epa-view-panel="overall" data-epa-overall hidden`)
	assert.Contains(t, body, `data-term-tip="epa"`)
	assert.NotContains(t, body, "data-bar-detail-strip")
	assert.Contains(t, body, "Tap a bar to highlight its line")
	assert.Contains(t, body, "data-chart-cols")
	assert.Contains(t, body, `data-track="research-bar-inspect"`)
	assert.Contains(t, body, `data-bar-inspect="margin-1"`)
	assert.Contains(t, body, `data-bar-inspect="total-1"`)
	assert.Contains(t, body, "2-1 vs -3", "margin bars compare against the current spread")
	assert.Contains(t, body, "Cover -4.5", "cached closing spreads show ATS results on bars")
	assert.Contains(t, body, "Under 44.5", "cached closing totals show O/U results on bars")
	assert.Contains(t, body, "L3 avg 46.0")
	assert.Contains(t, body, "Overall EPA ranks")
	assert.Contains(t, body, "data-epa-spectrum")
	assert.Contains(t, body, `data-epa-rank="off_pass"`)
	assert.Contains(t, body, `data-epa-rank="def_overall"`)
	assert.Contains(t, body, "Off pass")
	assert.Contains(t, body, "Def overall")
	assert.Contains(t, body, "data-team-conditions")
	assert.Contains(t, body, "Conditions &amp; key injuries")
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "Questionable")
	assert.NotContains(t, body, "Full game sheet")
	assert.NotContains(t, body, "Full player sheet")
	assert.Contains(t, body, "De-vig fair")
	assert.NotContains(t, body, "data-line-context")
	assert.NotContains(t, body, "Why this line is here")
	assert.NotContains(t, body, "data-bet-thesis")
	assert.Less(t, strings.Index(body, "data-team-hero"), strings.Index(body, "data-team-conditions"))
	assert.NotContains(t, body, "data-research-warnings")
	assert.NotContains(t, body, "More in this game")
	assert.NotContains(t, body, "Player research")
	assert.Empty(t, refresher.propsSynced)

	teamTotalValues := url.Values{
		"game_id": {game.ID},
		"market":  {"TEAM_TOTAL"},
		"side":    {"OVER"},
		"team":    {"BUF"},
	}
	teamTotalReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+teamTotalValues.Encode(), nil,
	)
	teamTotalRec := httptest.NewRecorder()
	handler.ServeHTTP(teamTotalRec, teamTotalReq)
	require.Equal(t, http.StatusOK, teamTotalRec.Code)
	teamTotalBody := teamTotalRec.Body.String()
	assert.Contains(t, teamTotalBody, `data-default-mode="total"`)
	assert.Contains(t, teamTotalBody, "Team totals")
	assert.NotContains(t, teamTotalBody, ">Game totals<",
		"the team-total panel heading names the team's own scoring")
	assert.Contains(t, teamTotalBody, "2-1 O/U 21.5 · avg 24.7",
		"the team-total summary uses the same team scores as the bars")
	assert.Contains(t, teamTotalBody, `data-bar-meta="Total 24"`)
	assert.Contains(t, teamTotalBody, `data-bar-meta="Total 20"`)
	assert.Contains(t, teamTotalBody, `data-bar-meta="Total 30"`)
	assert.NotContains(t, teamTotalBody, `data-bar-meta="Total 41"`,
		"team-total bars do not show combined game points")
	assert.NotContains(t, teamTotalBody, "Under 44.5",
		"cached combined closing totals are dropped from the team-total panel")

	// Inline game-line previews lead with the recent-form visual.
	spreadPreviewRec := httptest.NewRecorder()
	handler.ServeHTTP(
		spreadPreviewRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, spreadPreviewRec.Code)
	spreadPreview := spreadPreviewRec.Body.String()
	assert.Contains(t, spreadPreview, `data-preview-team-form="margin"`)
	assert.Contains(t, spreadPreview, "data-preview-team-form-plot")
	assert.Contains(t, spreadPreview, "2-1 vs -3")
	assert.Contains(t, spreadPreview, "Cover -4.5")

	totalPreviewRec := httptest.NewRecorder()
	handler.ServeHTTP(
		totalPreviewRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/build/bet/preview?"+teamTotalValues.Encode(),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, totalPreviewRec.Code)
	totalPreview := totalPreviewRec.Body.String()
	assert.Contains(t, totalPreview, `data-preview-team-form="total"`)
	assert.Contains(t, totalPreview, "2-1 O/U 21.5")
	assert.Contains(t, totalPreview, "Team totals")
	assert.Empty(t, refresher.propsSynced)
}

func TestResearchBetExpectedVsActualCallout(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	now := time.Now().UTC()

	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	timeToThrow := 2.4
	aggressiveness := 18.0
	intendedAirYards := 8.5
	weeks := make([]db.NFLversePlayerWeek, 0, 5)
	for week := 1; week <= 5; week++ {
		weeks = append(weeks, db.NFLversePlayerWeek{
			Season:              2026,
			SeasonType:          2,
			WeekNum:             week,
			ESPNID:              "3918298",
			PlayerName:          "Josh Allen",
			Team:                "BUF",
			Position:            "QB",
			PassAtt:             35,
			PassYds:             300,
			ExpPassYds:          200,
			OffensePct:          0.95,
			TotalEPA:            0.4,
			NGSTimeToThrow:      &timeToThrow,
			NGSAggressiveness:   &aggressiveness,
			NGSIntendedAirYards: &intendedAirYards,
			UpdatedAt:           now,
		})
	}
	_, err := fixture.store.UpsertNFLversePlayerWeeks(t.Context(), weeks)
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-expected-vs-actual")
	assert.Contains(t, body, `data-term-tip="xyds"`)
	assert.Contains(t, body, `data-term-tip="time-to-throw"`)
	assert.Contains(t, body, `data-term-tip="tight-window-pct"`)
	assert.Contains(t, body, `data-term-tip="adot"`)
	assert.Contains(t, body, "Time to Throw")
	assert.Contains(t, body, "Tight-Window %")
	assert.Contains(t, body, "aDOT")
	assert.Contains(t, body, "Actual 300 vs 200 exp yds")
	assert.Contains(t, body, "Actual")
	assert.Contains(t, body, "Expected")
	assert.Contains(t, body, "width: 100%")
	assert.Contains(t, body, "width: 67%")
	panelIdx := strings.Index(body, `id="research-panel"`)
	chartIdx := strings.Index(body, `data-player-chart-card`)
	shapeIdx := strings.Index(body, `data-shape-usage`)
	evaIdx := strings.Index(body, "data-expected-vs-actual")
	require.Greater(t, panelIdx, -1)
	require.Greater(t, chartIdx, -1)
	require.Greater(t, shapeIdx, -1)
	require.Greater(t, evaIdx, -1)
	assert.Less(t, panelIdx, chartIdx, "the game log chart leads the embedded player section")
	assert.Less(t, chartIdx, shapeIdx, "the shape card follows the game log chart")
	assert.Less(t, shapeIdx, evaIdx, "actual vs expected lives inside the shape card")
}

func TestResearchPlayerEmbeddedAndStandaloneRoutes(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	addGameOdds(t, fixture.store, game.ID)
	now := time.Now().UTC()
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 55, 14, 22, 0.18, now)
	require.NoError(t, err)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:    "3918298",
			Team:         "BUF",
			ESPNTeamID:   "2",
			FullName:     "Josh Allen",
			Position:     "QB",
			InjuryStatus: "Questionable",
			UpdatedAt:    now,
		},
	}))
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			Season:     2026,
			SeasonType: 2,
			WeekNum:    1,
			ESPNID:     "3918298",
			PlayerName: "Josh Allen",
			Team:       "BUF",
			Position:   "QB",
			PassAtt:    30,
			OffensePct: 0.75,
			UpdatedAt:  now,
		},
		{
			Season:     2026,
			SeasonType: 2,
			WeekNum:    2,
			ESPNID:     "3918298",
			PlayerName: "Josh Allen",
			Team:       "BUF",
			Position:   "QB",
			PassAtt:    40,
			OffensePct: 0.85,
			UpdatedAt:  now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	betURL := "/build/bet?" + url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}.Encode()

	betRec := httptest.NewRecorder()
	handler.ServeHTTP(
		betRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil),
	)
	require.Equal(t, http.StatusOK, betRec.Code)
	betBody := betRec.Body.String()
	assert.Contains(t, betBody, `data-player-embedded="true"`)
	assert.NotContains(t, betBody, "data-player-header")
	assert.NotContains(t, betBody, "data-player-matchup")
	assert.Contains(t, betBody, `data-player-embedded-meta`)
	assert.Contains(t, betBody, "Questionable")
	assert.Contains(t, betBody, "5 GP")
	assert.Contains(t, betBody, "Spread")
	assert.Contains(t, betBody, "55°F")
	assert.Contains(t, betBody, `data-shape-usage`)
	assert.Contains(t, betBody, `data-usage-sparkline`)
	assert.Contains(t, betBody, `viewBox="0 0 48 16"`)

	panelIdx := strings.Index(betBody, `id="research-panel"`)
	chartIdx := strings.Index(betBody, `data-player-chart-card`)
	shapeIdx := strings.Index(betBody, `data-shape-usage`)
	require.Greater(t, panelIdx, -1)
	require.Greater(t, chartIdx, -1)
	require.Greater(t, shapeIdx, -1)
	assert.Less(t, panelIdx, chartIdx)
	assert.Less(t, chartIdx, shapeIdx)

	unescapedBet := html.UnescapeString(betBody)
	assert.Regexp(
		t,
		`href="/build/players/3918298\?embedded=1&market=PASS_YDS"`,
		unescapedBet,
		"market tab keeps the embedded flag",
	)
	assert.Regexp(
		t,
		`href="/build/players/3918298\?[^"]*embedded=1[^"]*window=l10"`,
		unescapedBet,
		"window toggle keeps the embedded flag",
	)

	// HTMX market/window swaps on the embedded route keep the embedded layout
	// and the embedded=1 query parameter.
	swapReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/build/players/3918298?market=PASS_YDS&window=l10&embedded=1",
		nil,
	)
	swapReq.Header.Set("Hx-Request", "true")
	swapRec := httptest.NewRecorder()
	handler.ServeHTTP(swapRec, swapReq)
	require.Equal(t, http.StatusOK, swapRec.Code)
	swapBody := swapRec.Body.String()
	assert.NotContains(t, swapBody, "<!doctype html>")
	assert.Contains(t, swapBody, `data-player-embedded="true"`)
	assert.NotContains(t, swapBody, "data-player-header")
	assert.NotContains(t, swapBody, "data-player-matchup")
	assert.Contains(t, swapBody, "Last 10 Games · Pass Yds")
	assert.Regexp(t, `href="/build/players/3918298\?[^"]*embedded=1[^"]*window=l10"`, html.UnescapeString(swapBody))

	// A plain visit to a swap href (middle-click, new tab, or no JS) renders the
	// full self-contained sheet with its header instead of a headerless fragment.
	plainReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/build/players/3918298?market=PASS_YDS&window=l10&embedded=1",
		nil,
	)
	plainRec := httptest.NewRecorder()
	handler.ServeHTTP(plainRec, plainReq)
	require.Equal(t, http.StatusOK, plainRec.Code)
	plainBody := plainRec.Body.String()
	assert.Contains(t, plainBody, "<!doctype html>")
	assert.Contains(t, plainBody, `data-player-embedded="false"`)
	assert.Contains(t, plainBody, "data-player-header")
	assert.Contains(t, plainBody, "data-player-matchup")
	assert.Contains(t, plainBody, "Josh Allen")
	assert.Contains(t, plainBody, "5 GP")
	assert.NotContains(t, plainBody, "embedded=1")

	// Standalone route remains self-contained with its header and matchup strip.
	standaloneRec := httptest.NewRecorder()
	handler.ServeHTTP(
		standaloneRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/players/3918298", nil),
	)
	require.Equal(t, http.StatusOK, standaloneRec.Code)
	standaloneBody := standaloneRec.Body.String()
	assert.Contains(t, standaloneBody, `data-player-embedded="false"`)
	assert.Contains(t, standaloneBody, "data-player-header")
	assert.Contains(t, standaloneBody, "data-player-matchup")
	assert.Contains(t, standaloneBody, "Josh Allen")
	assert.Contains(t, standaloneBody, "5 GP")
	assert.NotContains(t, standaloneBody, "embedded=1")
	assert.Less(t, strings.Index(standaloneBody, "data-player-header"),
		strings.Index(standaloneBody, "data-player-chart-card"))
	assert.Less(t, strings.Index(standaloneBody, "data-player-chart-card"),
		strings.Index(standaloneBody, "data-shape-usage"))
}

func TestResearchBetMissingSelectionReturnsNotFound(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	cases := []string{
		"/build/bet",
		"/build/bet?game_id=missing&market=SPREAD&side=TEAM&team=BUF",
		"/build/bet?game_id=" + game.ID + "&market=SPREAD&side=OVER&team=BUF",
	}
	for _, path := range cases {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "Bet not found", path)
		assert.Contains(t, rec.Body.String(), `href="/build"`, path)
	}
}

func TestResearchBetAddToSlipOnlyWhenOpenSlipIsPicking(t *testing.T) {
	t.Parallel()

	t.Run("open slip in the pick step offers the add", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":   {game.ID},
			"market":    {"PASS_YDS"},
			"side":      {"OVER"},
			"team":      {"BUF"},
			"player_id": {"3918298"},
		}
		betURL := "/build/bet?" + values.Encode()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "Add to slip")
		assert.Contains(t, body, "+ Week 9")
		slipPath := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10) + "/legs"
		assert.Contains(t, body, "formaction=\""+slipPath+"\"")
		assert.Contains(t, body, "hx-post=\""+slipPath+"\"")
		assert.Contains(t, body, `hx-include="closest form"`)

		// The form posts the existing add-leg route and returns to this bet.
		form := url.Values{
			"quick":       {"1"},
			"from":        {"research"},
			"return":      {betURL},
			"game_id":     {game.ID},
			"market_type": {"PASS_YDS"},
			"team":        {"BUF"},
			"player_name": {"Josh Allen"},
			"player_id":   {"3918298"},
			"side":        {"OVER"},
			"line":        {"265.5"},
			"odds":        {"-105"},
		}
		reqAdd := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/legs",
			strings.NewReader(form.Encode()),
		)
		reqAdd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recAdd := httptest.NewRecorder()
		handler.ServeHTTP(recAdd, reqAdd)
		assert.Equal(t, http.StatusSeeOther, recAdd.Code)
		assert.Equal(t, betURL, recAdd.Header().Get("Location"))
	})

	t.Run("a game outside the slip's week offers the draft", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		otherWeek, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 10)
		require.NoError(t, err)
		game, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401772099",
			WeekID:     otherWeek.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "MIA",
			HomeESPNID: "2",
			AwayESPNID: "15",
			Kickoff:    gameKickoff(),
			Status:     db.GameScheduled,
			UpdatedAt:  time.Now().UTC(),
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       new(-3.5),
				Price:      -110,
				FetchedAt:  time.Now().UTC(),
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       new(-3.5),
				Price:      -110,
				FetchedAt:  time.Now().UTC(),
			},
		})
		require.NoError(t, err)

		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
		values := url.Values{
			"game_id": {game.ID},
			"market":  {"SPREAD"},
			"side":    {"TEAM"},
			"team":    {"BUF"},
		}
		betURL := "/build/bet?" + values.Encode()
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, betURL, nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "BUF -3.5")
		assert.Contains(t, body, "Add to slip")
		assert.Contains(t, body, "+ Start a draft")
		assert.Contains(t, body, `data-track="add-to-draft"`)
		assert.Contains(t, body, `action="/slips/draft/legs"`)
		assert.Contains(t, body, `name="return" value="`+html.EscapeString(betURL)+`"`)
		assert.NotContains(t, body, fmt.Sprintf(`formaction="/slips/%d/legs"`, fixture.slip.ID))
	})

	t.Run("a slip that is no longer open offers the draft", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":   {game.ID},
			"market":    {"PASS_YDS"},
			"side":      {"OVER"},
			"team":      {"BUF"},
			"player_id": {"3918298"},
		}
		betURL := "/build/bet?" + values.Encode()
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, betURL, nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
		assert.Contains(t, body, "Add to slip")
		assert.Contains(t, body, "+ Start a draft")
		assert.Contains(t, body, `action="/slips/draft/legs"`)
		assert.Contains(t, body, `name="return" value="`+html.EscapeString(betURL)+`"`)
		assert.NotContains(t, body, fmt.Sprintf(`formaction="/slips/%d/legs"`, fixture.slip.ID))
	})
}

// The app puts auth.CSRF in front of every non-GET route. The bet page's slip
// buttons must carry the HTMX header, or the production guard rejects the add.
func TestResearchBetAddToSlipPassesCSRF(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	guard := auth.NewHandlers(zerolog.Nop(), nil, nil, nil, nil, false).CSRF(handler)

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	betURL := "/build/bet?" + values.Encode()
	form := url.Values{
		"quick":       {"1"},
		"from":        {"research"},
		"return":      {betURL},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"3918298"},
		"side":        {"OVER"},
		"line":        {"265.5"},
		"odds":        {"-105"},
	}
	path := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10) + "/legs"

	// A plain form post, which is what the page would send without htmx, is
	// rejected before the handler runs.
	reqPlain := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()),
	)
	reqPlain.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recPlain := httptest.NewRecorder()
	guard.ServeHTTP(recPlain, reqPlain)
	assert.Equal(t, http.StatusForbidden, recPlain.Code)

	// An HTMX post passes the guard and asks htmx to navigate back to the bet.
	reqHTMX := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()),
	)
	reqHTMX.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqHTMX.Header.Set("Hx-Request", "true")
	recHTMX := httptest.NewRecorder()
	guard.ServeHTTP(recHTMX, reqHTMX)
	require.Equal(t, http.StatusOK, recHTMX.Code)
	assert.Equal(t, betURL, recHTMX.Header().Get("Hx-Redirect"))
}

func TestResearchBetRendersSplitLinesWithHomeBookFirst(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.0),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(263.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(263.5),
			Price:      -105,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	betURL := "/build/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
	}.Encode()

	// DraftKings viewer sees DK first on bet detail.
	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	dkHandler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	betDK := httptest.NewRecorder()
	dkHandler.ServeHTTP(betDK, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, betDK.Code)
	betDKBody := betDK.Body.String()
	assert.Contains(t, visibleText(betDKBody), "DK 265.5 50% -110 FD 263.5 51% -115")

	// FanDuel viewer sees FD first on bet detail.
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fdHandler := researchHandlerWithRefresher(t, fixture, fdUser, &researchTestRefresher{})

	betFD := httptest.NewRecorder()
	fdHandler.ServeHTTP(betFD, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, betFD.Code)
	betFDBody := betFD.Body.String()
	assert.Contains(t, visibleText(betFDBody), "FD 263.5 51% -115 DK 265.5 50% -110")
}

func TestResearchBetVisualHierarchyAndFDDKSnapshot(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	betURL := "/build/bet?" + url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}.Encode()

	// DraftKings homeBook: DK card appears before FD card in the snapshot.
	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	dkHandler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	recDK := httptest.NewRecorder()
	dkHandler.ServeHTTP(recDK, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, recDK.Code)
	bodyDK := recDK.Body.String()

	assert.Contains(t, bodyDK, `data-side-badge="OVER"`)
	assert.NotContains(t, bodyDK, "data-line-context")
	assert.NotContains(t, bodyDK, "Why this line is here")
	assert.NotContains(t, bodyDK, "data-bet-thesis")
	assert.Contains(t, bodyDK, "Compare all 3 books")

	summaryIdx := strings.Index(bodyDK, "data-bet-summary")
	playerIdx := strings.Index(bodyDK, `id="research-panel"`)
	allBooksIdx := strings.Index(bodyDK, "data-all-books")
	snapshotIdx := strings.Index(bodyDK, "data-fdk-snapshot")
	fairIdx := strings.Index(bodyDK, "data-fair-reference")

	require.Greater(t, summaryIdx, -1)
	require.Greater(t, playerIdx, summaryIdx)
	require.Greater(t, allBooksIdx, playerIdx)
	require.Greater(t, snapshotIdx, allBooksIdx)
	require.Greater(t, fairIdx, snapshotIdx)
	assert.Contains(t, bodyDK, "data-book-prices-table")
	assert.Contains(t, bodyDK, `data-book-logo="draftkings"`)
	assert.Contains(t, bodyDK, `data-book-logo="fanduel"`)

	// Collapsed <details> must not start open.
	allBooksTagStart := strings.LastIndex(bodyDK[:allBooksIdx], "<details")
	require.Greater(t, allBooksTagStart, -1)
	assert.NotContains(t, bodyDK[allBooksTagStart:allBooksIdx+10], " open")

	// Snapshot summary contains DK before FD, and excludes betmgm.
	snapshotEnd := strings.Index(bodyDK[snapshotIdx:], "</summary>")
	require.Greater(t, snapshotEnd, -1)
	snapshotBlock := bodyDK[snapshotIdx : snapshotIdx+snapshotEnd]
	dkCardIdx := strings.Index(snapshotBlock, `data-snapshot-book="draftkings"`)
	fdCardIdx := strings.Index(snapshotBlock, `data-snapshot-book="fanduel"`)
	require.Greater(t, dkCardIdx, -1)
	require.Greater(t, fdCardIdx, dkCardIdx)
	assert.NotContains(t, snapshotBlock, "betmgm")
	assert.Contains(t, bodyDK[allBooksIdx:], ">betmgm<")

	// FanDuel homeBook: FD chip appears before DK chip in the snapshot summary.
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fdHandler := researchHandlerWithRefresher(t, fixture, fdUser, &researchTestRefresher{})

	recFD := httptest.NewRecorder()
	fdHandler.ServeHTTP(recFD, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, recFD.Code)
	bodyFD := recFD.Body.String()

	fdSnapStart := strings.Index(bodyFD, "data-fdk-snapshot")
	require.Greater(t, fdSnapStart, -1)
	fdSnapLen := strings.Index(bodyFD[fdSnapStart:], "</summary>")
	require.Greater(t, fdSnapLen, -1)
	fdSnapshotBlock := bodyFD[fdSnapStart : fdSnapStart+fdSnapLen]
	assert.Less(t,
		strings.Index(fdSnapshotBlock, `data-snapshot-book="fanduel"`),
		strings.Index(fdSnapshotBlock, `data-snapshot-book="draftkings"`),
	)
}

func TestBetResearchHrefSharedAcrossSurfaces(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	slipIDText := strconv.FormatInt(fixture.slip.ID, 10)

	escapeAttrURL := func(u string) string {
		return strings.ReplaceAll(strings.ReplaceAll(u, "&", "&amp;"), "+", "&#43;")
	}

	// 1. Pick board options (Lines SPREAD and Passing O/U PASS_YDS) expand an
	// inline preview at /build/bet/preview whose response links to /build/bet.
	pickPath := "/slips/" + slipIDText + "/pick?game=" + game.ID
	pickRec := httptest.NewRecorder()
	handler.ServeHTTP(pickRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, pickPath, nil))
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()

	spreadQuery := url.Values{
		"from":    {pickPath},
		"game_id": {game.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"slip_id": {slipIDText},
		"team":    {"BUF"},
	}.Encode()
	expectedSpreadPreview := "/build/bet/preview?" + spreadQuery
	expectedSpreadFull := "/build/bet?" + spreadQuery
	assert.Contains(t, pickBody, `hx-get="`+escapeAttrURL(expectedSpreadPreview)+`"`)
	assert.Contains(t, pickBody, `data-ticket-research-toggle`)
	assert.Contains(t, pickBody, `data-bet-preview-drawer`)
	assert.Contains(t, pickBody, `data-bet-preview-body`)
	assert.Contains(t, pickBody, `Research`)

	spreadPreviewRec := httptest.NewRecorder()
	handler.ServeHTTP(
		spreadPreviewRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, expectedSpreadPreview, nil),
	)
	require.Equal(t, http.StatusOK, spreadPreviewRec.Code)
	assert.Contains(t, spreadPreviewRec.Body.String(), "data-bet-preview")
	assert.Contains(t, spreadPreviewRec.Body.String(), escapeAttrURL(expectedSpreadFull))

	passingRec := httptest.NewRecorder()
	handler.ServeHTTP(
		passingRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, pickPath+"&cat=passing", nil),
	)
	require.Equal(t, http.StatusOK, passingRec.Code)
	passingBody := passingRec.Body.String()

	passOverQuery := url.Values{
		"from":        {pickPath},
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"slip_id":     {slipIDText},
		"team":        {"BUF"},
	}.Encode()
	expectedPassOverPreview := "/build/bet/preview?" + passOverQuery
	expectedPassOverFull := "/build/bet?" + passOverQuery
	assert.Contains(t, passingBody, `hx-get="`+escapeAttrURL(expectedPassOverPreview)+`"`)
	assert.Contains(t, passingBody, `data-ticket-research-toggle`)
	assert.Contains(t, passingBody, `data-bet-preview-drawer`)
	assert.Contains(t, passingBody, `data-bet-preview-body`)

	passPreviewRec := httptest.NewRecorder()
	handler.ServeHTTP(
		passPreviewRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, expectedPassOverPreview, nil),
	)
	require.Equal(t, http.StatusOK, passPreviewRec.Code)
	assert.Contains(t, passPreviewRec.Body.String(), "data-bet-preview")
	assert.Contains(t, passPreviewRec.Body.String(), escapeAttrURL(expectedPassOverFull))

	// 2. Slip highlights strip (single legs and parlay legs) via lazy endpoint.
	slipPath := "/slips/" + slipIDText
	slipRec := httptest.NewRecorder()
	handler.ServeHTTP(slipRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPath+"/highlights", nil))
	require.Equal(t, http.StatusOK, slipRec.Code)
	slipBody := slipRec.Body.String()

	if idx := strings.Index(slipBody, "data-highlights "); idx != -1 {
		highlightsBlock := slipBody[idx:]
		assert.Contains(t, highlightsBlock, `hx-get="/build/bet/preview?`)
		assert.Contains(t, highlightsBlock, "slip_id="+slipIDText)
		assert.Contains(t, highlightsBlock, `data-bet-preview-body`)
		assert.Contains(t, highlightsBlock, `<span>Research</span>`)
	}
}

func TestBetAddSheetListsEligibleSlipsAndEmptyState(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// 1. Missing or invalid params return 404.
	for _, path := range []string{
		"/bets/add-sheet",
		"/bets/add-sheet?game_id=" + game.ID,
		"/bets/add-sheet?game_id=missing&market=SPREAD",
		"/bets/add-sheet?game_id=" + game.ID + "&market=OTHER",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
	}

	// 2. Create additional slips: one out-of-scope (CUSTOM on a different game),
	// one full (locked-in step), and one eligible open slip.
	eligibleSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Eligible Sunday",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	otherGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "401772002",
		WeekID:    fixture.week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LV",
		Kickoff:   gameKickoff().Add(3 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	_, err = fixture.store.CreateSlipWithGames(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Out of Scope",
		db.SlateScopeCustom,
		2,
		[]int64{fixture.user.ID},
		[]string{otherGame.ID},
	)
	require.NoError(t, err)

	fullSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Full Slip",
		db.SlateScopeFullWeek,
		1,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fullSlip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -150,
	})
	require.NoError(t, err)

	sheetURL := "/bets/add-sheet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"265.5"},
		"odds":        {"-110"},
		"return":      {"/build"},
	}.Encode()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, "Add to slip")
	assert.Contains(t, body, "data-close-bet-add-dialog")
	assert.Contains(t, body, fixture.slip.Name)
	assert.Contains(t, body, "Eligible Sunday")
	assert.NotContains(t, body, "Out of Scope")
	assert.NotContains(t, body, "Full Slip")
	assert.Contains(t, body, fmt.Sprintf(`action="/slips/%d/legs"`, eligibleSlip.ID))
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs"`, eligibleSlip.ID))
	assert.Contains(t, body, `name="quick" value="1"`)
	assert.Contains(t, body, `name="from" value="research"`)

	// 3. Submitting to Eligible Sunday adds the leg and redirects to /build.
	addRec := postForm(t, handler, fmt.Sprintf("/slips/%d/legs", eligibleSlip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"research"},
		"return":      {"/build"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"side":        {"OVER"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"265.5"},
		"odds":        {"-110"},
	})
	assert.Equal(t, http.StatusOK, addRec.Code)
	assert.Equal(t, "/build", addRec.Header().Get("Hx-Redirect"))
	legs, err := fixture.store.LegsForSlip(t.Context(), eligibleSlip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, "PASS_YDS", legs[0].MarketType)

	// 4. When no eligible open slip remains in a solo group, the sheet offers to start a draft.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), eligibleSlip.ID, db.SlipLocked))

	emptyRec := httptest.NewRecorder()
	handler.ServeHTTP(emptyRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL, nil))
	require.Equal(t, http.StatusOK, emptyRec.Code)
	emptyBody := emptyRec.Body.String()
	assert.Contains(t, emptyBody, "+ Start a draft")
	assert.Contains(t, emptyBody, `/slips/draft/legs`)
	assert.NotContains(t, emptyBody, `data-track="add-to-slip"`)

	// 5. Kicked-off game shows closed-lines empty state.
	startedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "401772098",
		WeekID:    fixture.week.ID,
		HomeTeam:  "NYJ",
		AwayTeam:  "KC",
		Kickoff:   time.Now().UTC().Add(-2 * time.Hour),
		Status:    db.GameFinal,
		UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	startedSheet := "/bets/add-sheet?game_id=" + startedGame.ID + "&market=SPREAD&side=TEAM&team=KC"
	startedRec := httptest.NewRecorder()
	handler.ServeHTTP(startedRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, startedSheet, nil))
	require.Equal(t, http.StatusOK, startedRec.Code)
	assert.Contains(t, startedRec.Body.String(), "This game has kicked off, so its lines are closed.")
}

func TestResearchBetPreviewPlayerProp(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID: "3918298",
			Team:      "BUF",
			FullName:  "Josh Allen",
			Position:  "QB",
			UpdatedAt: now,
		},
		{
			AthleteID:    "4038941",
			Team:         "BUF",
			FullName:     "Mitchell Trubisky",
			Position:     "QB",
			InjuryStatus: "Out",
			UpdatedAt:    now,
		},
	}))
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 55, 14, 22, 0.18, now)
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BUF",
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "MIA",
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, dkUser, refresher)

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
		"from":      {"/build"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-bet-preview")
	assert.Contains(t, body, "data-preview-player-chart")
	assert.Contains(t, body, "O/U")
	assert.Contains(t, body, "265.5")
	assert.NotContains(
		t,
		body,
		"data-bet-preview-thesis",
		"visual-first preview omits raw thesis text when charts exist",
	)
	assert.NotContains(t, body, "data-bet-preview-drivers", "visual-first preview omits text driver clutter")
	assert.NotContains(
		t,
		body,
		"data-preview-fdk-snapshot",
		"preview must not repeat the books' lines from the row above",
	)
	assert.Contains(t, body, "data-preview-fair")
	assert.Contains(t, body, `data-term-tip="fair-odds"`)
	assert.NotContains(t, body, "data-preview-hit", "preview must not repeat the tapped row's own price")
	assert.Contains(t, body, "Full breakdown &amp; charts")
	assert.Contains(t, body, `href="/build/bet?`)
	assert.NotContains(t, body, "+ Add", "paired over/under preview must not show a single + Add button")
	assert.Empty(t, refresher.propsSynced)
}

func TestResearchBetPreviewGameLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	injuriesJSON := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Questionable",
					"athlete": {"id": "3918298", "fullName": "Josh Allen", "position": {"abbreviation": "QB"}},
					"details": {"type": "Ankle"}
				},
				{
					"status": "Out",
					"athlete": {"id": "99999", "fullName": "Gabe Davis", "position": {"abbreviation": "WR"}},
					"details": {"type": "Hip"}
				}
			]
		},
		{
			"team": {"id": "15", "displayName": "Miami Dolphins", "abbreviation": "MIA"},
			"injuries": [
				{
					"status": "Doubtful",
					"athlete": {"id": "4241479", "fullName": "Jaylen Waddle", "position": {"abbreviation": "WR"}},
					"details": {"type": "Hamstring"}
				}
			]
		}
	]`
	_, err = fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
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
			WeekNum:           1,
			Team:              "MIA",
			OffPassEPA:        0.09,
			OffRushEPA:        0.01,
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	values := url.Values{
		"game_id": {game.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"team":    {"BUF"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-preview-epa-matchup")
	assert.Contains(t, body, `data-preview-epa-row="away_off_pass_vs_home_def_pass"`)
	assert.Contains(t, body, `data-preview-epa-row="away_off_rush_vs_home_def_rush"`)
	assert.Contains(t, body, `data-preview-epa-row="home_off_pass_vs_away_def_pass"`)
	assert.Contains(t, body, `data-preview-epa-row="home_off_rush_vs_away_def_rush"`)
	assert.NotContains(
		t,
		body,
		"data-bet-preview-thesis",
		"visual-first preview omits raw thesis text when charts exist",
	)
	assert.NotContains(
		t,
		body,
		"data-bet-preview-drivers",
		"visual-first preview omits text driver clutter",
	)
	assert.NotContains(
		t,
		body,
		"data-preview-injuries",
		"injuries stay on the full bet breakdown instead of raw preview text",
	)
	assert.NotContains(
		t,
		body,
		"data-preview-fdk-snapshot",
		"preview must not repeat the books' lines from the row above",
	)
	assert.NotContains(t, body, "data-preview-hit", "preview must not repeat the tapped row's own price")
	assert.Contains(t, body, "Full breakdown &amp; charts")
}

func TestResearchBetPreviewOmitsCalmWeatherAndRedundantMatchup(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	// Calm 66F, 6 mph wind, 16 mph gusts, 0 rain should stay out of the compact preview.
	_, err = fixture.store.SetGameWeather(t.Context(), game.ID, 66, 6, 16, 0, now)
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	values := url.Values{
		"game_id": {game.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"team":    {"BUF"},
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, `data-preview-driver="Weather"`, "calm weather should not clutter inline preview")
	assert.NotContains(t, body, `data-bet-preview-drivers`, "calm weather with no other drivers omits the driver strip")
}

func TestResearchBetPreviewChartDrawsLineAndBarsOnOneScale(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	raw, err := renderer.RenderPartial("research-bet-preview", webui.BetPreviewView{
		Thesis: "Line sits near a 303 L5 median.",
		PlayerChart: &webui.BarChartView{
			HasLine: true,
			LineStr: "236.5",
			LinePct: 78,
			Bars: []webui.HitBarView{
				{Index: 1, Label: "@BUF", ValueStr: "303", HeightPct: 100, ResultClass: "bar-hit"},
				{Index: 2, Label: "@MIA", ValueStr: "221", HeightPct: 73, ResultClass: "bar-miss"},
			},
		},
	})
	require.NoError(t, err)
	body := string(raw)

	plot := strings.Index(body, `data-preview-player-chart-plot`)
	require.Greater(t, plot, -1, "the chart wraps its plot in one scaled box")
	line := strings.Index(body, `data-preview-line`)
	firstBar := strings.Index(body, `data-preview-bar`)
	labels := strings.Index(body, `mt-0.5 flex items-start justify-around`)
	require.Greater(t, line, plot, "the O/U line is drawn inside the plot box")
	require.Greater(t, firstBar, line)
	require.Greater(t, labels, firstBar, "the line and the bars come before the opponent labels")

	scale := body[plot:labels]
	assert.Contains(t, scale, `style="bottom: 78%;"`)
	assert.Contains(t, scale, `style="height: 100%; min-height: 2px;"`)
	assert.Contains(t, scale, `style="height: 73%; min-height: 2px;"`)
}

func TestResearchBetPreviewPropFallbackWithoutChart(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	raw, err := renderer.RenderPartial("research-bet-preview", webui.BetPreviewView{
		Thesis:     "Line sits near a 265 L5 median.",
		PropBar:    &webui.BetPreviewPropBarView{Median: "265", Line: "265.5", HitRate: "3/5"},
		DetailHref: "/build/bet?game_id=g1",
	})
	require.NoError(t, err)
	body := string(raw)
	assert.Contains(t, body, "data-preview-prop-fallback")
	assert.Contains(t, body, `data-preview-driver="Last-5 median"`)
	assert.NotContains(t, body, "data-preview-player-chart")
}

// TestResearchPreviewTermExplainersUseContextAndAnnotateProse checks the Fair
// badge leads with its preview-specific note and the preview thesis links
// curated jargon once without touching everyday words or nesting details.
func TestResearchPreviewTermExplainersUseContextAndAnnotateProse(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	pricingRaw, err := renderer.RenderPartial(
		"research-preview-pricing",
		webui.BetPricingView{DevigEdge: "Fair -2.0%"},
	)
	require.NoError(t, err)
	pricing := string(pricingRaw)
	assert.Contains(t, pricing, `data-term-tip="fair-odds"`)
	assert.Contains(t, pricing, "data-term-tip-context")
	assert.Contains(t, pricing, "In this preview, Fair is the no-")
	assert.Contains(t, pricing, "fair chance compared with the best book")
	assert.Contains(t, pricing, `data-term-drill="vig"`)
	contextAt := strings.Index(pricing, "data-term-tip-context")
	summaryAt := strings.Index(pricing, "data-term-tip-summary")
	require.NotEqual(t, -1, contextAt)
	require.NotEqual(t, -1, summaryAt)
	assert.Less(t, contextAt, summaryAt, "Fair's context note leads the general definition")

	previewRaw, err := renderer.RenderPartial("research-bet-preview", webui.BetPreviewView{
		From: "/slips/7",
		Thesis: "The fair odds and reference price set the SGP tax. " +
			"Pace, hold, fair, line, and push stay plain.",
	})
	require.NoError(t, err)
	preview := string(previewRaw)
	for _, slug := range []string{"fair-odds", "reference-odds", "sgp-tax"} {
		assert.Containsf(t, preview, `data-term-drill="`+slug+`"`, "thesis should link %s", slug)
	}
	assert.Contains(t, preview, `href="/docs/glossary?from=%2Fslips%2F7#term-fair-odds"`)
	assert.Contains(t, preview, "Pace, hold, fair, line, and push stay plain.")
	assert.NotContains(t, preview, `data-term-drill="pace"`)
	assert.NotContains(t, preview, `data-term-drill="chalk"`)
	assert.NotContains(t, preview, "<details", "preview prose uses drill links, not nested cards")
}

// TestAnalyzerTermDrillLinksInsideDisclosures covers the analyzer receipts that
// render inside existing details disclosures: curated jargon drill-links with
// the current screen path while everyday words stay plain and no term card
// nests inside another disclosure.
func TestAnalyzerTermDrillLinksInsideDisclosures(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	valueRaw, err := renderer.RenderPartial("leg-value-pill", webui.LegReviewView{
		From: "/slips/7",
		Value: webui.ValuePillView{
			Has:     true,
			Badge:   true,
			Tag:     "Good Price",
			Slug:    "good",
			Score:   91,
			Verdict: "The fair odds beat the reference price.",
			Rows: []webui.ExplanationView{{
				Code:   "hold",
				Label:  "Low vig",
				Detail: "Pace and hold stay plain.",
			}},
		},
	})
	require.NoError(t, err)
	valueBody := string(valueRaw)
	for _, slug := range []string{"fair-odds", "reference-odds", "vig"} {
		assert.Containsf(t, valueBody, `data-term-drill="`+slug+`"`, "value receipt should link %s", slug)
	}
	assert.Contains(t, valueBody, `href="/docs/glossary?from=%2Fslips%2F7#term-fair-odds"`)
	assert.Contains(t, valueBody, "Pace and hold stay plain.")
	assert.NotContains(t, valueBody, `data-term-drill="pace"`)
	assert.NotContains(t, valueBody, `data-term-drill="hold"`)
	assert.NotContains(t, valueBody, "data-term-tip=", "receipts inside disclosures use drill links")
	assertNoTermTipsUnderDetails(t, valueBody)

	hitRaw, err := renderer.RenderPartial("leg-review-pills", webui.LegReviewView{
		From: "/slips/7",
		Hit: webui.HitChanceView{
			Has:     true,
			Percent: "55%",
			Band:    2,
			Summary: "The fair odds and vig set the chance.",
		},
	})
	require.NoError(t, err)
	hitBody := string(hitRaw)
	assert.Contains(t, hitBody, `data-term-drill="fair-odds"`)
	assert.Contains(t, hitBody, `data-term-drill="vig"`)
	assert.NotContains(t, hitBody, "data-term-tip=")
	assertNoTermTipsUnderDetails(t, hitBody)

	reviewRaw, err := renderer.RenderPartial("slip-review-tags", webui.SlipReviewView{
		From: "/slips/7",
		Cut: webui.BookCutView{
			Has:      true,
			Headline: "The SGP tax trims the fair odds.",
			Short:    "Cut ~$12",
			Compare:  "A single -110 bet: about $5",
			Notes:    []string{"Pace stays plain."},
		},
		Pacing: webui.PacingView{
			Line: "2 games",
			Note: "De-vigged fair odds move the pace.",
		},
		Rows: []webui.LegLinkView{{
			Code:          "stack",
			Kind:          "together",
			KindLabel:     "Together",
			Symbol:        "≈",
			Short:         "Fair odds stack",
			SeverityLabel: "Yellow",
			SeverityKey:   "yellow",
			Class:         "lint-yellow",
			Title:         "Fair odds stack",
			Detail:        "A +EV leg and a line drift.",
			From:          "/slips/7",
			Legs: []webui.AnalyzerLegView{{
				LegID:     1,
				Owner:     "Ada",
				Selection: "A +EV leg",
			}},
		}},
	})
	require.NoError(t, err)
	reviewBody := string(reviewRaw)
	for _, slug := range []string{"sgp-tax", "fair-odds", "de-vig", "ev", "line-drift"} {
		assert.Containsf(t, reviewBody, `data-term-drill="`+slug+`"`, "slip review should link %s", slug)
	}
	assert.Contains(t, reviewBody, `href="/docs/glossary?from=%2Fslips%2F7#term-sgp-tax"`)
	assert.Contains(t, reviewBody, "Pace stays plain.")
	assert.NotContains(t, reviewBody, `data-term-drill="pace"`)
	assert.NotContains(t, reviewBody, "data-term-tip=", "receipts inside disclosures use drill links")
	assertNoTermTipsUnderDetails(t, reviewBody)
	assert.Equal(t, strings.Count(reviewBody, "<details"), strings.Count(reviewBody, "</details>"))
}

// TestResearchSGPTaxBadgesUseContextNotes checks the featured shelf SGP tax
// notes and stack badge open with their in-context explanation first.
func TestResearchSGPTaxBadgesUseContextNotes(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	raw, err := renderer.RenderPartial("featured-shelf", webui.FeaturedShelfView{
		Kind:  "game_best_fits",
		Title: "Best fits in this game",
		QuickPicks: []webui.FeaturedQuickPickView{{
			Style:   "quick",
			Name:    "Quick pick",
			SGPNote: "Books trim correlated same-game payouts",
		}},
		Stack: &webui.FeaturedStackCardView{
			Name:    "Same-game stack",
			SGPNote: "Books trim correlated same-game payouts",
		},
	})
	require.NoError(t, err)
	body := string(raw)
	assert.Equal(t, 3, strings.Count(body, `data-term-tip="sgp-tax"`),
		"quick pick note, stack badge, and stack note each carry an SGP tax explainer")
	assert.Contains(t, body, "data-term-tip-context")
	assert.Contains(t, body, "This note shows up when legs share a game.")
	assert.Contains(t, body, "A same-game stack bundles legs from one game")
}

func TestResearchBetPreviewMissingAndKickedOffReturnInlineEmpty(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	pastGame := addGame(t, fixture, time.Now().UTC().Add(-time.Hour))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	missingReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet/preview?game_id=nope&market=PASS_YDS&side=OVER", nil,
	)
	missingRec := httptest.NewRecorder()
	handler.ServeHTTP(missingRec, missingReq)
	require.Equal(t, http.StatusOK, missingRec.Code)
	assert.Contains(t, missingRec.Body.String(), "data-bet-preview-empty")
	assert.Contains(t, missingRec.Body.String(), "match that bet")

	kickedOffReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		"/build/bet/preview?game_id="+url.QueryEscape(pastGame.ID)+"&market=SPREAD&side=TEAM&team=BUF",
		nil,
	)
	kickedOffRec := httptest.NewRecorder()
	handler.ServeHTTP(kickedOffRec, kickedOffReq)
	require.Equal(t, http.StatusOK, kickedOffRec.Code)
	assert.Contains(t, kickedOffRec.Body.String(), "data-bet-preview-empty")
	assert.Contains(t, kickedOffRec.Body.String(), "kicked off")
}

func TestResearchLegPreviewSharedPartialsAndVersusPrivacy(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 2)
	revealNow := f.game1.Kickoff.Add(time.Minute)

	require.NoError(t, f.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{{
		AthleteID: "p-preview-allen",
		Team:      "BUF",
		FullName:  "Josh Allen",
		Position:  "QB",
		Jersey:    "17",
		UpdatedAt: revealNow,
	}}))
	require.NoError(t, f.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "p-preview-allen",
		GamesPlayed: 3,
		StatsJSON:   `{"PASS_YDS":[280,240,310]}`,
		UpdatedAt:   revealNow,
	}))
	require.NoError(t, f.store.RecordSync(t.Context(), "nflverse:season:2026", revealNow, nil))
	_, err := f.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           9,
			Team:              "BUF",
			OffPassEPA:        0.12,
			OffRushEPA:        0.04,
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			UpdatedAt:         revealNow,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           9,
			Team:              "KC",
			OffPassEPA:        0.09,
			OffRushEPA:        0.01,
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         revealNow,
		},
	})
	require.NoError(t, err)

	playerID := "p-preview-allen"
	line := 250.5
	playerLeg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID: slip.ID, UserID: f.ada.ID, GameID: new(f.game1.ID),
		MarketType: "PASS_YDS", PlayerID: &playerID, PlayerName: new("Josh Allen"),
		Side: new("OVER"), Line: &line, Selection: "Josh Allen Over 250.5 Pass Yds", Odds: -110,
	})
	require.NoError(t, err)
	spread := -3.5
	teamLeg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID: slip.ID, UserID: f.ada.ID, GameID: new(f.game1.ID),
		MarketType: "SPREAD", Team: new("BUF"), Side: new("TEAM"),
		Line: &spread, Selection: "BUF -3.5", Odds: -110,
	})
	require.NoError(t, err)

	opponent := f.handlerAs(f.ben)
	for _, leg := range []db.Leg{playerLeg, teamLeg} {
		rec := httptest.NewRecorder()
		opponent.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/build/legs/%d/preview", leg.ID), nil,
		))
		assert.Equal(t, http.StatusNotFound, rec.Code, "hidden Versus leg preview must stay private")
	}

	f.now = revealNow

	rec := httptest.NewRecorder()
	opponent.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/build/legs/%d/preview", playerLeg.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	pBody := rec.Body.String()
	assert.Contains(t, pBody, "data-leg-research-preview")
	assert.Contains(t, pBody, "data-preview-player-chart")
	assert.Contains(t, pBody, "Josh Allen")
	assert.NotContains(t, pBody, "data-preview-fdk-snapshot")

	rec = httptest.NewRecorder()
	opponent.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/build/legs/%d/preview", teamLeg.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	tBody := rec.Body.String()
	assert.Contains(t, tBody, "data-leg-research-preview")
	assert.Contains(t, tBody, "data-preview-epa-matchup")
	assert.Contains(t, tBody, `data-preview-epa-row="away_off_pass_vs_home_def_pass"`)
	assert.NotContains(t, tBody, "data-preview-fdk-snapshot")
}

func TestPickBoardResearchControlFallbackAndHighlights(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// Board highlights strip renders inline preview dropdowns with open:basis-full.
	pickPath := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10) + "/pick?game=" + game.ID
	pickRec := httptest.NewRecorder()
	handler.ServeHTTP(pickRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, pickPath, nil))
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()
	if idx := strings.Index(pickBody, "data-highlights "); idx != -1 {
		endIdx := strings.Index(pickBody[idx:], "</section>")
		require.Positive(t, endIdx)
		highlightsBlock := pickBody[idx : idx+endIdx]
		assert.Contains(t, highlightsBlock, `hx-get="/build/bet/preview?`)
		assert.Contains(t, highlightsBlock, `open:basis-full`)
		assert.Contains(t, highlightsBlock, `data-bet-preview-body`)
	}

	// Fallback: when ResearchPreviewURL is empty and ResearchURL is set, pick-option
	// and pick-ou-option render the direct <a href="...">Research -></a> link without <details>.
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	rowFallback := webui.PickRowView{
		SlipID:      fixture.slip.ID,
		GameID:      game.ID,
		Market:      "SPREAD",
		Team:        "BUF",
		Side:        "TEAM",
		Odds:        -110,
		Price:       "-110",
		Text:        "BUF -3.5",
		ResearchURL: "/build/bet?game_id=" + game.ID,
	}
	fallbackBytes, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:      "pick-line-fallback",
		Options: []webui.PickRowView{rowFallback},
	})
	require.NoError(t, err)
	fallbackHTML := string(fallbackBytes)
	assert.Contains(t, fallbackHTML, `<a`)
	assert.Contains(t, fallbackHTML, `href="/build/bet?game_id=`+game.ID+`"`)
	assert.Contains(t, fallbackHTML, `Research`)
	assert.NotContains(t, fallbackHTML, `<details`)

	ouFallbackBytes, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:   "pick-line-ou-fallback",
		IsOU: true,
		Options: []webui.PickRowView{
			{
				SlipID:      fixture.slip.ID,
				GameID:      game.ID,
				Market:      "TOTAL",
				Side:        "OVER",
				Line:        "47.5",
				Odds:        -110,
				Price:       "-110",
				Text:        "Over 47.5",
				ResearchURL: "/build/bet?game_id=" + game.ID,
			},
		},
	})
	require.NoError(t, err)
	ouFallbackHTML := string(ouFallbackBytes)
	assert.Contains(t, ouFallbackHTML, `href="/build/bet?game_id=`+game.ID+`"`)
	assert.NotContains(t, ouFallbackHTML, `<details`)

	// Paired Over/Under renders one full-width research toggle and lazy drawer,
	// not duplicated inside each Over/Under option column.
	ouPairedBytes, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:         "pick-line-ou-paired",
		IsOU:       true,
		SharedLine: "187.5",
		Options: []webui.PickRowView{
			{
				SlipID:             fixture.slip.ID,
				GameID:             game.ID,
				Market:             "PASS_YDS",
				Side:               "OVER",
				Line:               "187.5",
				Odds:               -114,
				Price:              "-114",
				ResearchPreviewURL: "/build/bet/preview?game_id=" + game.ID + "&side=OVER",
			},
			{
				SlipID:             fixture.slip.ID,
				GameID:             game.ID,
				Market:             "PASS_YDS",
				Side:               "UNDER",
				Line:               "187.5",
				Odds:               -114,
				Price:              "-114",
				ResearchPreviewURL: "/build/bet/preview?game_id=" + game.ID + "&side=UNDER",
			},
		},
	})
	require.NoError(t, err)
	ouPairedHTML := string(ouPairedBytes)
	assert.Equal(t, 1, strings.Count(ouPairedHTML, "data-ticket-research-toggle"))
	assert.Contains(t, ouPairedHTML, "data-bet-preview-drawer")
	assert.Contains(t, ouPairedHTML, "data-bet-preview-body")
	assert.Contains(t, ouPairedHTML, `hx-get="/build/bet/preview?game_id=`+game.ID+`&amp;side=OVER"`)
	assert.NotContains(t, ouPairedHTML, `side=UNDER`)
}

func TestResearchBetAliasMatchedPropRendersFullPlayerResearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Now().UTC()
	kickoff := gameKickoff()
	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "game-dal-wsh",
		WeekID:     fixture.week.ID,
		HomeTeam:   "WSH",
		AwayTeam:   "DAL",
		HomeName:   "Washington Commanders",
		AwayName:   "Dallas Cowboys",
		HomeESPNID: "28",
		AwayESPNID: "6",
		Kickoff:    kickoff,
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	headshotURL := "https://a.espncdn.com/i/headshots/nfl/players/full/4360635.png"
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:   "4360635",
			Team:        "WSH",
			ESPNTeamID:  "28",
			FullName:    "Chig Okonkwo",
			Position:    "TE",
			HeadshotURL: headshotURL,
			UpdatedAt:   now,
		},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "4360635",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[48,62,31,55,41]}`,
		UpdatedAt:   now,
	}))

	// Seed unlinked prop rows using the legal first name ("Chigoziem Okonkwo")
	// across DraftKings and FanDuel for dual-book matching.
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			PlayerName: "Chigoziem Okonkwo",
			Side:       "OVER",
			Line:       new(38.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			PlayerName: "Chigoziem Okonkwo",
			Side:       "UNDER",
			Line:       new(38.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "REC_YDS",
			PlayerName: "Chigoziem Okonkwo",
			Side:       "OVER",
			Line:       new(38.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "REC_YDS",
			PlayerName: "Chigoziem Okonkwo",
			Side:       "UNDER",
			Line:       new(38.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// Sync the nflverse alias and run canonical backfill so the unlinked prop
	// reconciles to Chig Okonkwo (WSH, 4360635).
	changed, err := fixture.store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{
			ESPNID:    "4360635",
			NormName:  "chigoziem okonkwo",
			UpdatedAt: now,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	require.NoError(t, fixture.store.BackfillCanonicalPlayers(t.Context()))

	oddsRows, err := fixture.store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, oddsRows, 4)
	assert.Equal(t, "Chig Okonkwo", oddsRows[0].PlayerName)
	assert.Equal(t, "WSH", oddsRows[0].Team)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// Verify /build/bet renders full player research (portrait, TE position,
	// and Last 5 Games / line context) for the alias-matched prop.
	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"REC_YDS"},
		"side":      {"OVER"},
		"team":      {"WSH"},
		"player_id": {"4360635"},
		"from":      {"/build"},
	}
	betReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	)
	betRec := httptest.NewRecorder()
	handler.ServeHTTP(betRec, betReq)
	require.Equal(t, http.StatusOK, betRec.Code)

	body := betRec.Body.String()
	assert.Contains(t, body, "Chig Okonkwo Over 38.5 Rec Yds")
	assert.Contains(t, body, headshotURL)
	assert.Contains(t, body, "TE")
	assert.Contains(t, body, "Last 5 Games · Rec Yds")
	assert.NotContains(t, body, "data-line-context")
	assert.NotContains(t, body, `data-line-context-row="Last-5 median"`)
}

func TestResearchBetAndPreviewExactLineAltsAndMultiTDs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	// Reuse the seed batch's FetchedAt so CurrentOdds does not drop the seeded
	// DK/FD primary PASS_YDS rows when the clock advances between calls.
	seeded, err := fixture.store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.NotEmpty(t, seeded)
	now := seeded[0].FetchedAt
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280,310,195,240,265],"ANYTIME_TD":[2,1,0,2,1]}`,
		UpdatedAt:   now,
	}))
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		// Alt PASS_YDS 199.5 on DK + FD
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -240,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -230,
			IsAlt:      true,
			FetchedAt:  now,
		},
		// Third book (BetMGM) only quotes primary 265.5 — must not leak into exact-line comparison for 199.5.
		{
			GameID:     game.ID,
			Book:       "betmgm",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -115,
			IsAlt:      false,
			FetchedAt:  now,
		},
		// Primary ANYTIME_TD + 2+ TDs (1.5) on DK + FD
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Line:       nil,
			Price:      115,
			IsAlt:      false,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Line:       nil,
			Price:      120,
			IsAlt:      false,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Line:       new(1.5),
			Price:      450,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Line:       new(1.5),
			Price:      425,
			IsAlt:      true,
			FetchedAt:  now,
		},
		// Caesars only quotes alt 2+ TDs (1.5) — must not leak into primary Anytime TD pricing.
		{
			GameID:     game.ID,
			Book:       "caesars",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Line:       new(1.5),
			Price:      475,
			IsAlt:      true,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// 1. /bets/add-sheet preserves is_alt=1.
	sheetURL := "/bets/add-sheet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"199.5"},
		"odds":        {"-240"},
		"is_alt":      {"1"},
	}.Encode()
	sheetRec := httptest.NewRecorder()
	handler.ServeHTTP(sheetRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL, nil))
	require.Equal(t, http.StatusOK, sheetRec.Code)
	assert.Contains(t, sheetRec.Body.String(), `name="is_alt" value="1"`)

	// 2. /build/bet with line=199.5 resolves exact alt row, exact-line L5 comparison, and excludes primary-only betmgm.
	altBetURL := "/build/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"199.5"},
	}.Encode()
	altBetRec := httptest.NewRecorder()
	handler.ServeHTTP(altBetRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, altBetURL, nil))
	require.Equal(t, http.StatusOK, altBetRec.Code)
	altBody := altBetRec.Body.String()
	assert.Contains(t, altBody, "Josh Allen Over 199.5 Pass Yds")
	assert.Contains(t, altBody, `name="is_alt" value="1"`)
	assert.Contains(t, altBody, "Book prices (2)")
	assert.NotContains(t, altBody, "betmgm")
	assert.Contains(t, altBody, "O/U 199.5")

	// 3. /build/bet/preview with line=199.5 preserves line=199.5 in DetailHref.
	altPrevURL := "/build/bet/preview?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"199.5"},
	}.Encode()
	altPrevRec := httptest.NewRecorder()
	handler.ServeHTTP(altPrevRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, altPrevURL, nil))
	require.Equal(t, http.StatusOK, altPrevRec.Code)
	prevBody := altPrevRec.Body.String()
	assert.Contains(t, prevBody, "data-preview-player-chart")
	assert.Contains(t, prevBody, "O/U")
	assert.Contains(t, prevBody, "199.5")
	assert.Contains(t, prevBody, "line=199.5")

	// 4. /build/bet with line=1.5 for ANYTIME_TD resolves 2+ TDs.
	tdBetURL := "/build/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"ANYTIME_TD"},
		"side":        {"YES"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"line":        {"1.5"},
	}.Encode()
	tdBetRec := httptest.NewRecorder()
	handler.ServeHTTP(tdBetRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tdBetURL, nil))
	require.Equal(t, http.StatusOK, tdBetRec.Code)
	tdBody := tdBetRec.Body.String()
	assert.Contains(t, tdBody, "Josh Allen 2&#43; TDs")
	assert.Contains(t, tdBody, `name="is_alt" value="1"`)
	assert.Contains(t, tdBody, "&#43;450")
	assert.Contains(t, tdBody, "O/U 1.5")

	// 5. Line-free primary /build/bet still resolves the primary row (265.5) and includes betmgm.
	primBetURL := "/build/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
	}.Encode()
	primBetRec := httptest.NewRecorder()
	handler.ServeHTTP(primBetRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, primBetURL, nil))
	require.Equal(t, http.StatusOK, primBetRec.Code)
	primBody := primBetRec.Body.String()
	assert.Contains(t, primBody, "Josh Allen Over 265.5 Pass Yds")
	assert.Contains(t, primBody, "Book prices (3)")
	assert.Contains(t, primBody, "betmgm")

	// 6. Line-free primary ANYTIME_TD excludes Caesars' alt-only 2+ TDs row from all-book pricing.
	primTDURL := "/build/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"ANYTIME_TD"},
		"side":        {"YES"},
		"team":        {"BUF"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
	}.Encode()
	primTDRec := httptest.NewRecorder()
	handler.ServeHTTP(primTDRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, primTDURL, nil))
	require.Equal(t, http.StatusOK, primTDRec.Code)
	primTDBody := primTDRec.Body.String()
	assert.Contains(t, primTDBody, "Josh Allen Anytime TD")
	assert.Contains(t, primTDBody, "Book prices (2)")
	assert.NotContains(t, primTDBody, "caesars")
}

func TestResearchBetAndPreviewSignalVsNoise(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	now := time.Now().UTC()
	_, err := fixture.store.SetGameWeather(t.Context(), game.ID, 55, 14, 22, 0.18, now)
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BUF",
			DefPassEPAAllowed: 0.03,
			DefRushEPAAllowed: 0.08,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "MIA",
			DefPassEPAAllowed: 0.14,
			DefRushEPAAllowed: 0.11,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
		"from":      {"/build"},
	}

	// 1. Without nflverse_player_weeks, both preview and detail omit Signal vs. noise.
	prevEmpty := httptest.NewRecorder()
	handler.ServeHTTP(
		prevEmpty,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, prevEmpty.Code)
	assert.NotContains(t, prevEmpty.Body.String(), "Signal vs. noise")

	betEmpty := httptest.NewRecorder()
	handler.ServeHTTP(
		betEmpty,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, betEmpty.Code)
	assert.NotContains(t, betEmpty.Body.String(), "Signal vs. noise")

	// 2. With 3 nflverse_player_weeks carrying FFOpportunity and CPOE, both endpoints render it
	// alongside Matchup rank and Weather while omitting healthy "None" injury rows
	// when >5 drivers exist.
	var weeks []db.NFLversePlayerWeek
	for wk := 1; wk <= 3; wk++ {
		weeks = append(weeks, db.NFLversePlayerWeek{
			ESPNID:     "3918298",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    wk,
			Team:       "BUF",
			Opponent:   "MIA",
			PlayerName: "Josh Allen",
			Position:   "QB",
			OffensePct: 1.0,
			PassAtt:    34,
			PassYds:    285,
			PassTDs:    2,
			ExpPassYds: 235,
			ExpPassTDs: 1.5,
			CPOE:       4.2,
			UpdatedAt:  now,
		})
	}
	_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), weeks)
	require.NoError(t, err)

	prevRec := httptest.NewRecorder()
	handler.ServeHTTP(
		prevRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/bet/preview?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, prevRec.Code)
	prevBody := prevRec.Body.String()
	assert.Contains(t, prevBody, "data-preview-player-chart")
	assert.Contains(t, prevBody, "data-preview-fair")
	assert.NotContains(t, prevBody, "data-bet-preview-drivers", "preview stays visual-only without raw driver text")
	assert.NotContains(t, prevBody, "data-bet-preview-thesis", "preview omits thesis text when chart renders")

	betRec := httptest.NewRecorder()
	handler.ServeHTTP(
		betRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, betRec.Code)
	betBody := betRec.Body.String()
	assert.NotContains(t, betBody, "data-line-context")
	assert.NotContains(t, betBody, "data-line-context-row")
	assert.NotContains(t, betBody, "Why this line is here")

	// 3. Explorer cards (/build) do not gain Signal vs. noise badges.
	exploreRec := httptest.NewRecorder()
	handler.ServeHTTP(
		exploreRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil),
	)
	require.Equal(t, http.StatusOK, exploreRec.Code)
	assert.NotContains(t, exploreRec.Body.String(), "Signal vs. noise")
}

func TestResearchBetSlipContextOnSlipAndRemove(t *testing.T) {
	t.Parallel()

	t.Run("open slip shows badge and 1-tap remove button", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		leg := addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("3918298"),
			Side:       new("OVER"),
			Line:       new(265.5),
			Odds:       -105,
			Selection:  "Josh Allen Over 265.5 Pass Yds",
		})
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":   {game.ID},
			"market":    {"PASS_YDS"},
			"side":      {"OVER"},
			"team":      {"BUF"},
			"player_id": {"3918298"},
			"slip_id":   {strconv.FormatInt(fixture.slip.ID, 10)},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "data-bet-slip-context")
		assert.Contains(t, body, "data-bet-on-slip")
		assert.Contains(t, body, "On Week 9")
		assert.Contains(t, body, fmt.Sprintf(`hx-delete="/legs/%d?from=research`, leg.ID))
		assert.Contains(t, body, "Remove")
		assert.NotContains(t, body, "ui-btn--primary")

		// Also verify the bar-value label pill fix on the player chart.
		assert.Contains(t, body, "ui-bar-value")
		assert.Contains(t, body, "z-20")
		assert.Contains(t, body, "bg-surface/90")

		// Confirm DELETE /legs/{id} succeeds via HTMX and removes the leg.
		delReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodDelete,
			fmt.Sprintf("/legs/%d?from=research", leg.ID),
			nil,
		)
		delReq.Header.Set("Hx-Request", "true")
		delRec := httptest.NewRecorder()
		handler.ServeHTTP(delRec, delReq)
		require.Equal(t, http.StatusOK, delRec.Code, delRec.Body.String())
		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		assert.Empty(t, legs)
	})

	t.Run("locked slip hides remove button", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("3918298"),
			Side:       new("OVER"),
			Line:       new(265.5),
			Odds:       -105,
			Selection:  "Josh Allen Over 265.5 Pass Yds",
		})
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":   {game.ID},
			"market":    {"PASS_YDS"},
			"side":      {"OVER"},
			"team":      {"BUF"},
			"player_id": {"3918298"},
			"slip_id":   {strconv.FormatInt(fixture.slip.ID, 10)},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "data-bet-on-slip")
		assert.Contains(t, body, "On Week 9")
		assert.Contains(t, body, "Locked")
		assert.NotContains(t, body, "hx-delete=")
	})

	t.Run("draft slip shows friendly Draft name", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		draft, err := fixture.store.FindOrCreateDraftSlip(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     draft.ID,
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("3918298"),
			Side:       new("OVER"),
			Line:       new(265.5),
			Odds:       -105,
			Selection:  "Josh Allen Over 265.5 Pass Yds",
		})
		require.NoError(t, err)
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":   {game.ID},
			"market":    {"PASS_YDS"},
			"side":      {"OVER"},
			"team":      {"BUF"},
			"player_id": {"3918298"},
			"slip_id":   {strconv.FormatInt(draft.ID, 10)},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "On Draft")
		assert.NotContains(t, body, draft.Name)
	})
}

func TestResearchBetSlipContextConflictAndStack(t *testing.T) {
	t.Parallel()

	t.Run("red conflict warns without blocking add", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		fetched := time.Now().UTC()
		_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
				Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetched,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
				Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetched,
			},
		})
		require.NoError(t, err)
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-7.5),
			Odds:       -110,
			Selection:  "BUF -7.5",
		})
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id": {game.ID},
			"market":  {"TOTAL"},
			"side":    {"UNDER"},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "data-bet-slip-context")
		assert.Contains(t, body, `data-bet-fit="conflict"`)
		assert.Contains(t, body, "Add to slip", "conflict warns and never blocks adding")
		assert.NotContains(t, body, "ui-btn--primary")
	})

	t.Run("green stack surfaces same-team pass and receiving stack", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		fetched := time.Now().UTC()
		_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: new(55.5), Price: -110, FetchedAt: fetched,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS",
				Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER",
				Line: new(55.5), Price: -110, FetchedAt: fetched,
			},
		})
		require.NoError(t, err)
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("3918298"),
			Side:       new("OVER"),
			Line:       new(265.5),
			Odds:       -105,
			Selection:  "Josh Allen Over 265.5 Pass Yds",
		})
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id":     {game.ID},
			"market":      {"REC_YDS"},
			"side":        {"OVER"},
			"team":        {"BUF"},
			"player_name": {"Khalil Shakir"},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "data-bet-slip-context")
		assert.Contains(t, body, `data-bet-fit="stack"`)
	})

	t.Run("versus slip hides opponent picks from conflict check", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		other, err := fixture.store.CreateUserWithIdentity(
			t.Context(), "Opponent", "opponent@example.com", "google-opponent-research", "",
		)
		require.NoError(t, err)
		game := addGame(t, fixture, gameKickoff())
		fetched := time.Now().UTC()
		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
				Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetched,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
				Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetched,
			},
		})
		require.NoError(t, err)
		versus, err := fixture.store.CreateSlipWithOptions(
			t.Context(), fixture.group.ID, fixture.week.ID, nil,
			"Versus Clash", db.SlateScopeFullWeek, 2,
			[]int64{fixture.user.ID, other.ID},
			db.SlipCreateOptions{Mode: db.SlipModeVersus},
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     versus.ID,
			UserID:     other.ID,
			GameID:     new(game.ID),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-7.5),
			Odds:       -110,
			Selection:  "BUF -7.5",
		})
		require.NoError(t, err)
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		values := url.Values{
			"game_id": {game.ID},
			"market":  {"TOTAL"},
			"side":    {"UNDER"},
			"slip_id": {strconv.FormatInt(versus.ID, 10)},
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.NotContains(
			t, body, `data-bet-fit="conflict"`,
			"opponent Versus picks must never leak into conflict hints",
		)
	})
}

func TestResearchBetSlipContextBoostFloorAndReturnParams(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		buildQuery  func(gameID string, slipID int64) url.Values
		wantWarning bool
		wantLabel   string
		wantReturn  []string
	}{
		{
			name: "direct boost params below floor show warning",
			buildQuery: func(gameID string, slipID int64) url.Values {
				return url.Values{
					"game_id":   {gameID},
					"market":    {"PASS_YDS"},
					"side":      {"OVER"},
					"team":      {"BUF"},
					"player_id": {"3918298"},
					"slip_id":   {strconv.FormatInt(slipID, 10)},
					"bb":        {"draftkings"},
					"bp":        {"30"},
					"bt":        {"sgp"},
					"bl":        {"3"},
					"bo":        {"300"},
					"blo":       {"-100"},
					"bg":        {gameID},
				}
			},
			wantWarning: true,
			wantLabel:   "Below -100 boost leg floor",
			wantReturn:  []string{"bb=draftkings", "bp=30", "bt=sgp", "bl=3", "bo=300", "blo=-100", "bg="},
		},
		{
			name: "nested boost params inside from URL show warning and preserve return params",
			buildQuery: func(gameID string, slipID int64) url.Values {
				from := fmt.Sprintf(
					"/slips/%d/pick?bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300&blo=-100&bg=%s",
					slipID, gameID,
				)
				return url.Values{
					"game_id":   {gameID},
					"market":    {"PASS_YDS"},
					"side":      {"OVER"},
					"team":      {"BUF"},
					"player_id": {"3918298"},
					"from":      {from},
				}
			},
			wantWarning: true,
			wantLabel:   "Below -100 boost leg floor",
			wantReturn:  []string{"bb=draftkings", "bp=25", "bt=sgp_plus", "bl=3", "bo=300", "blo=-100", "bg="},
		},
		{
			name: "meeting boost leg floor hides warning",
			buildQuery: func(gameID string, _ int64) url.Values {
				return url.Values{
					"game_id":   {gameID},
					"market":    {"PASS_YDS"},
					"side":      {"OVER"},
					"team":      {"BUF"},
					"player_id": {"3918298"},
					"bb":        {"draftkings"},
					"blo":       {"-200"},
				}
			},
			wantWarning: false,
			wantReturn:  []string{"bb=draftkings", "blo=-200"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := newSlipFixture(t, 2)
			game := addGame(t, fixture, gameKickoff())
			seedBetResearchPlayer(t, fixture, game)
			handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, "/build/bet?"+tc.buildQuery(game.ID, fixture.slip.ID).Encode(), nil,
			))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			body := html.UnescapeString(rec.Body.String())

			if tc.wantWarning {
				assert.Contains(t, body, "data-bet-boost-floor")
				assert.Contains(t, body, tc.wantLabel)
				assert.Contains(t, body, "Add to slip", "boost floor warning never blocks adding")
			} else {
				assert.NotContains(t, body, "data-bet-boost-floor")
			}

			// Check hidden return input preserves boost query params.
			idx := strings.Index(body, `name="return" value="`)
			require.Greater(t, idx, -1)
			rest := body[idx+len(`name="return" value="`):]
			end := strings.IndexByte(rest, '"')
			require.Greater(t, end, -1)
			returnVal := html.UnescapeString(rest[:end])
			for _, want := range tc.wantReturn {
				assert.Contains(t, returnVal, want)
			}
		})
	}
}
