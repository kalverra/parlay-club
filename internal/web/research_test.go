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
	"github.com/kalverra/parlay-club/internal/board"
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

func TestResearchPage(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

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
	}))

	// 1. GET /research?view=explore renders Explore selectors and placeholder
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?view=explore", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Slip Builder")
	assert.Contains(t, body, "max-w-6xl")
	assert.Contains(t, body, "Find a leg across every cached line this week.")
	assert.Contains(t, body, "Bet type")
	assert.Contains(t, body, "Best grade")
	assert.Regexp(
		t,
		`<a\s+href="/build"\s+class="flex flex-col[^>]*aria-current="page"`,
		body,
		"the Build tab is the current destination",
	)
	assert.Contains(t, body, game.HomeTeam)
	assert.NotContains(t, body, "Josh Allen")
	assert.Empty(t, refresher.propsSynced)

	// 2. GET /research?game_id={id} pre-loads game research
	reqGame := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?game_id="+game.ID, nil)
	recGame := httptest.NewRecorder()
	handler.ServeHTTP(recGame, reqGame)
	assert.Equal(t, http.StatusOK, recGame.Code)
	bodyGame := recGame.Body.String()
	assert.Contains(t, bodyGame, game.AwayTeam+" @ "+game.HomeTeam)
	assert.Contains(t, bodyGame, "Key Injuries")
	assert.Contains(t, bodyGame, "Player Matches")

	// 3. GET /research?player_id={espnID} pre-loads player research
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "3918298",
		GamesPlayed: 8,
		StatsJSON:   `{"PASS_YDS":[280.0, 310.0, 195.0, 240.0, 265.0]}`,
		UpdatedAt:   now,
	}))

	reqPlayer := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?player_id=3918298", nil)
	recPlayer := httptest.NewRecorder()
	handler.ServeHTTP(recPlayer, reqPlayer)
	assert.Equal(t, http.StatusOK, recPlayer.Code)
	bodyPlayer := recPlayer.Body.String()
	assert.Contains(t, bodyPlayer, "Josh Allen")
	assert.Contains(t, bodyPlayer, "8 GP")
	assert.Contains(t, bodyPlayer, "L5 Median")
	assert.Contains(t, bodyPlayer, "Season Mean")

	// 4. GET /research?player=Josh+Allen resolves athlete ID
	reqSearch := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?player=Josh+Allen", nil)
	recSearch := httptest.NewRecorder()
	handler.ServeHTTP(recSearch, reqSearch)
	assert.Equal(t, http.StatusOK, recSearch.Code)
	bodySearch := recSearch.Body.String()
	assert.Contains(t, bodySearch, "Josh Allen")
	assert.Contains(t, bodySearch, "8 GP")

	// 5. HTMX requests return partials
	reqHTMXGame := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?game_id="+game.ID, nil)
	reqHTMXGame.Header.Set("Hx-Request", "true")
	recHTMXGame := httptest.NewRecorder()
	handler.ServeHTTP(recHTMXGame, reqHTMXGame)
	assert.Equal(t, http.StatusOK, recHTMXGame.Code)
	bodyHTMXGame := recHTMXGame.Body.String()
	assert.NotContains(t, bodyHTMXGame, "<!doctype html>")
	assert.Contains(t, bodyHTMXGame, "Key Injuries")

	reqHTMXPlayer := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?player_id=3918298", nil)
	reqHTMXPlayer.Header.Set("Hx-Request", "true")
	recHTMXPlayer := httptest.NewRecorder()
	handler.ServeHTTP(recHTMXPlayer, reqHTMXPlayer)
	assert.Equal(t, http.StatusOK, recHTMXPlayer.Code)
	bodyHTMXPlayer := recHTMXPlayer.Body.String()
	assert.NotContains(t, bodyHTMXPlayer, "<!doctype html>")
	assert.Contains(t, bodyHTMXPlayer, "Josh Allen")
}

func TestResearchGameHandler(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// 1. Missing game returns 404
	req404 := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/missing", nil)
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

	// Fetch GET /research/games/{id}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/"+game.ID, nil)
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
	req404 := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/players/999999", nil)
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
		"/research/players/3918298?market=PASS_YDS&line=250.5",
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
		"/research/players/3918298?leg_id="+strconv.FormatInt(leg.ID, 10),
		nil,
	)
	recLeg := httptest.NewRecorder()
	handler.ServeHTTP(recLeg, reqLeg)
	assert.Equal(t, http.StatusOK, recLeg.Code)
	bodyLeg := recLeg.Body.String()
	assert.Contains(t, bodyLeg, `Target: <span class="font-mono font-semibold tabular-nums text-ink">270</span>`)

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
		"/research/players/3918298",
		nil,
	)
	recOdds := httptest.NewRecorder()
	handler.ServeHTTP(recOdds, reqOdds)
	assert.Equal(t, http.StatusOK, recOdds.Code)
	bodyOdds := recOdds.Body.String()
	assert.Contains(t, bodyOdds, `Target: <span class="font-mono font-semibold tabular-nums text-ink">245.5</span>`)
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
			"/research/players/3918298"+query,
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
	assert.NotContains(t, l5, "overflow-x-auto", "L5 fits a phone without scrolling")

	l10 := get("?window=l10")
	assert.Contains(t, l10, "91803")
	assert.NotContains(t, l10, "91802", "l10 shows ten games")
	assert.Contains(t, l10, "Last 10 Games · Pass Yds")
	assert.Contains(t, l10, "overflow-x-auto")
	assert.Contains(t, l10, "min-width: ")

	season := get("?window=season")
	assert.Contains(t, season, "91801")
	assert.Contains(t, season, "Season · Pass Yds")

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

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/players/4241479", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Hit-dot strip and Beat own line pill.
	assert.Contains(t, body, "data-hit-dot-strip")
	assert.Contains(t, body, "Beat own line")
	assert.Contains(t, body, "3/5", "three of five games cleared the 60-yard historical line")
	assert.Contains(t, body, "bg-positive")
	assert.Contains(t, body, "bg-danger")

	// Range bullet with shared scale.
	assert.Contains(t, body, "data-range-bullet")
	assert.Contains(t, body, "L5 Range")
	assert.Contains(t, body, "L5 Median")
	assert.Contains(t, body, "Season Mean")

	// Per-bar historical line ticks and vs labels.
	assert.Contains(t, body, "data-own-line-tick")
	assert.Contains(t, body, "vs 60")

	// Correlated trend rows aligned under the chart.
	assert.Contains(t, body, "data-correlated-stats")
	assert.Contains(t, body, `data-correlated-stat="snap_pct"`)
	assert.Contains(t, body, `data-correlated-stat="targets"`)
	assert.Contains(t, body, `data-correlated-stat="target_share"`)
	assert.Contains(t, body, `data-trend="up"`)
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
	assert.Contains(t, body, "/research/players/4241479?market=REC_YDS")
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
			t.Context(), http.MethodGet, "/research/bet?"+query, nil,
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
		"/research/matches",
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
		"/research/matches",
		strings.NewReader(formGood.Encode()),
	)
	reqGood.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recGood := httptest.NewRecorder()
	handler.ServeHTTP(recGood, reqGood)
	assert.Equal(t, http.StatusSeeOther, recGood.Code)
	assert.Equal(t, "/research?game_id="+game.ID, recGood.Header().Get("Location"))

	// Verify player match resolved
	aid, team, err := fixture.store.ResolvePlayerMatch(t.Context(), "Gabe Davis", "BUF", "MIA")
	require.NoError(t, err)
	assert.Equal(t, "4241479", aid)
	assert.Equal(t, "BUF", team)

	// 3. HTMX submission returns updated partial
	reqHTMX := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/research/matches",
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

	// Add upcoming player leg with PlayerID -> /research/bet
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

	// Add upcoming game market leg -> /research/bet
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

	// Add OTHER custom leg on upcoming game -> falls back to /research sheet
	otherLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &upcomingGame.ID,
		MarketType: "OTHER",
		Selection:  "Custom boost",
		Odds:       150,
	})
	require.NoError(t, err)

	// Add kicked-off player leg -> falls back to /research sheet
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

	// Upcoming non-OTHER legs expand an inline preview at /research/bet/preview
	// that links to /research/bet with from and slip_id.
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
	expectedPlayerPreview := "/research/bet/preview?" + playerQuery
	expectedSpreadPreview := "/research/bet/preview?" + spreadQuery
	expectedPlayerHref := "/research/bet?" + playerQuery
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

	// OTHER and kicked-off legs fall back to /research player or game sheets.
	assert.Contains(t, body, "/research?game_id="+upcomingGame.ID+"&amp;leg_id="+strconv.FormatInt(otherLeg.ID, 10))
	assert.Contains(
		t,
		body,
		"/research?leg_id="+strconv.FormatInt(
			startedLeg.ID,
			10,
		)+"&amp;line=60.5&amp;market=RUSH_YDS&amp;player_id=4361529",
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
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/"+game.ID, nil)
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

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/players/3918298", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `src="https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png"`)
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)
	assert.Contains(t, body, `>JA</span>`)
	assert.Contains(t, body, `data-player-jersey>#17</span>`)

	reqNoImg := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/players/4361579", nil)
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

		// 1. HTMX partial swap via GET /research?player_id=3918298 (RB defaults to RUSH_YDS).
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?player_id=3918298", nil)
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
		// Mobile-width 2-column grid layout on phone screens.
		assert.Contains(t, body, "grid-cols-2 gap-2 sm:grid-cols-4")
		// Partial response should not include full page wrapper.
		assert.NotContains(t, body, `id="research-panel"`)

		// 2. HTMX market tab swap to REC_YDS switches active market chart.
		reqRec := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/research/players/3918298?market=REC_YDS", nil,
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
			t.Context(), http.MethodGet, "/research/players/3918298?market=RUSH_REC_YDS", nil,
		)
		reqCombined.Header.Set("Hx-Request", "true")
		recCombined := httptest.NewRecorder()
		handler.ServeHTTP(recCombined, reqCombined)
		require.Equal(t, http.StatusOK, recCombined.Code)

		combinedBody := html.UnescapeString(recCombined.Body.String())
		assert.Contains(t, combinedBody, "Last 5 Games · Rush + Rec Yds")
		assert.Contains(t, combinedBody, `href="/research/players/3918298?market=RUSH_REC_YDS"`)
	})

	t.Run("stale nflverse fails soft without usage tiles", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		seedResearchNFLverse(t, fixture, time.Now().UTC().Add(-8*24*time.Hour))
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/players/3918298", nil)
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

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/"+game.ID, nil)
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

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/"+game.ID, nil)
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
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/games/"+game.ID, nil)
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
		t.Context(), http.MethodGet, "/research/players/3918298?market=PASS_YDS", nil,
	)
	recPass := httptest.NewRecorder()
	handler.ServeHTTP(recPass, reqPass)
	require.Equal(t, http.StatusOK, recPass.Code)
	passBody := recPass.Body.String()
	assert.Contains(t, passBody, `Target: <span class="font-mono font-semibold tabular-nums text-ink">245.5</span>`)
	assert.Contains(t, passBody, `href="/research/players/3918298?market=RUSH_YDS"`)
	assert.NotContains(t, passBody, `market=RUSH_YDS&amp;line=`)
	assert.NotContains(t, passBody, `market=RUSH_YDS&line=`)

	// Rush Yards tab: resolves its own 42.5 line instead of carrying 245.5.
	reqRush := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/players/3918298?market=RUSH_YDS", nil,
	)
	recRush := httptest.NewRecorder()
	handler.ServeHTTP(recRush, reqRush)
	require.Equal(t, http.StatusOK, recRush.Code)
	assert.Contains(
		t,
		recRush.Body.String(),
		`Target: <span class="font-mono font-semibold tabular-nums text-ink">42.5</span>`,
	)

	// Explicit ?line= still overrides.
	reqOverride := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/players/3918298?market=RUSH_YDS&line=50.5", nil,
	)
	recOverride := httptest.NewRecorder()
	handler.ServeHTTP(recOverride, reqOverride)
	require.Equal(t, http.StatusOK, recOverride.Code)
	assert.Contains(
		t,
		recOverride.Body.String(),
		`Target: <span class="font-mono font-semibold tabular-nums text-ink">50.5</span>`,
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

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/players/4241479", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()

	// Injury badge & phone-first matchup strip.
	assert.Contains(t, body, "Questionable")
	assert.Contains(t, body, "vs MIA")
	assert.Contains(t, body, `Spread <span class="font-mono font-semibold tabular-nums text-ink">-3.5</span>`)
	assert.Contains(t, body, `O/U <span class="font-mono font-semibold tabular-nums text-ink">48.5</span>`)
	assert.Contains(t, body, "42°F · 14 mph")

	// Hit-rate & L5 range tiles.
	assert.Contains(t, body, "L5 Hit")
	assert.Contains(t, body, "4/5")
	assert.Contains(t, body, "Season Hit")
	assert.Contains(t, body, "5/6")
	assert.Contains(t, body, "L5 Range")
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

	// Dotted O/U reference line appears on both charts (player L5 + opp defense L5).
	assert.Equal(t, 2, strings.Count(body, "border-dashed border-warning"))
	assert.Equal(t, 2, strings.Count(body, "O/U 74.5"))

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
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/players/5083754", nil),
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

func TestResearchExplorerBrowsesCachedBetsWithoutRefresh(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?view=explore", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Find a leg across every cached line this week.")
	assert.Contains(t, body, "Bet type")
	assert.Contains(t, body, "Best grade")
	assert.Contains(t, body, "Good Price")
	assert.Contains(t, body, "Fair Price")
	assert.Contains(t, body, "Rip Off")
	assert.Contains(t, body, "grade=good")
	assert.Contains(t, body, "grade=fair")
	assert.Contains(t, body, "grade=rip_off")
	assert.Contains(t, body, "3 bets match")
	assert.Contains(t, body, "MIA @ BUF")
	assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
	assert.Contains(t, body, "Josh Allen Over 42.5 Rush Yds")
	assert.NotContains(t, body, "Research bet &rarr;")
	assert.NotContains(t, body, "Player sheet &rarr;")
	assert.NotContains(t, body, "Game sheet &rarr;")
	assert.Contains(t, body, "<details")
	assert.Contains(t, body, "Why this line?")
	assert.Contains(t, body, `hx-get="/research/bet/preview?`)
	assert.Contains(t, body, `hx-trigger="click"`)
	assert.Contains(t, body, `data-load-once`)
	assert.NotContains(t, body, `hx-trigger="click once"`)
	assert.Contains(t, body, `hx-target="next [data-bet-preview-body]"`)
	assert.Contains(t, body, `data-bet-preview-body`)
	assert.Contains(t, body, "from=%2Fresearch")
	assert.Contains(t, body, `hx-post="/slips/`+strconv.FormatInt(fixture.slip.ID, 10)+`/legs"`)
	assert.Contains(t, body, `name="from" value="build"`)
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-leg-review`)
	assert.Contains(t, body, `data-chance-pill="`)
	assert.Contains(t, body, `data-value-pill="`)
	assert.NotContains(t, body, `data-leg-grade`)
	assert.Contains(t, body, `class="ui-ticket-card"`)
	assert.Contains(t, body, `class="ui-ticket-row"`)
	assert.Contains(t, body, `data-research-card`)
	assert.Contains(t, body, `ui-ticket-cell--`)
	cardIdx := strings.Index(body, `data-research-card`)
	require.Greater(t, cardIdx, -1)
	assert.Contains(t, body[cardIdx:], "52% implied", "raw-price research cards label their chance implied")

	// Second tap: lazy-loading the card's preview URL renders the inline
	// summary and links into /research/bet alongside + Add.
	previewHref := "/research/bet/preview?" + url.Values{
		"from":        {"/research"},
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"team":        {"BUF"},
	}.Encode()
	previewReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, previewHref, nil)
	previewRec := httptest.NewRecorder()
	handler.ServeHTTP(previewRec, previewReq)
	require.Equal(t, http.StatusOK, previewRec.Code)
	previewBody := previewRec.Body.String()
	assert.Contains(t, previewBody, "data-bet-preview-thesis")
	assert.Contains(t, previewBody, "/research/bet?")
	assert.Contains(t, previewBody, "Full breakdown &amp; charts &rarr;")
	assert.Contains(t, previewBody, "+ Add")

	assert.Empty(t, refresher.propsSynced, "browsing must not fetch props")
}

func TestResearchExploreFiltersSortsAndPushesURL(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// Passing only, sorted by odds. The partial swaps in place and pushes the
	// matching full-page URL.
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&cat=passing&sort=odds", nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/research?cat=passing&slip_id=%d&sort=odds&view=explore", fixture.slip.ID),
		rec.Header().Get("Hx-Push-Url"),
	)

	body := rec.Body.String()
	assert.NotContains(t, body, "<!doctype html>")
	assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
	assert.NotContains(t, body, "Josh Allen Over 42.5 Rush Yds", "the bet-type chip filters rushing out")
	assert.Contains(t, body, ">Passing<span", "the Passing chip is current")

	// Odds sort puts the shorter price first.
	reqOdds := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&q=allen&sort=odds", nil,
	)
	recOdds := httptest.NewRecorder()
	handler.ServeHTTP(recOdds, reqOdds)
	require.Equal(t, http.StatusOK, recOdds.Code)
	oddsBody := recOdds.Body.String()
	passAt := strings.Index(oddsBody, "Josh Allen Over 265.5 Pass Yds")
	rushAt := strings.Index(oddsBody, "Josh Allen Over 42.5 Rush Yds")
	require.Positive(t, passAt)
	require.Positive(t, rushAt)
	assert.Less(t, passAt, rushAt, "-110 sorts before +120")

	// A search with no match gets a friendly empty state.
	reqEmpty := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&q=nobody", nil,
	)
	recEmpty := httptest.NewRecorder()
	handler.ServeHTTP(recEmpty, reqEmpty)
	require.Equal(t, http.StatusOK, recEmpty.Code)
	assert.Contains(t, recEmpty.Body.String(), "Nothing matches those filters.")

	// Targeting a game through the explorer stays on cached data.
	reqGame := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&game_id="+game.ID, nil,
	)
	recGame := httptest.NewRecorder()
	handler.ServeHTTP(recGame, reqGame)
	require.Equal(t, http.StatusOK, recGame.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/research?game_id=%s&slip_id=%d&view=explore", game.ID, fixture.slip.ID),
		recGame.Header().Get("Hx-Push-Url"),
	)

	// Filtering by price-tag slug keeps matching rows and pushes the normalized URL.
	reqTag := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&grade=good", nil,
	)
	recTag := httptest.NewRecorder()
	handler.ServeHTTP(recTag, reqTag)
	require.Equal(t, http.StatusOK, recTag.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/research?grade=good&slip_id=%d&view=explore", fixture.slip.ID),
		recTag.Header().Get("Hx-Push-Url"),
	)
	assert.Contains(t, recTag.Body.String(), `aria-current="true"`)

	// Legacy ?signal= query params are ignored without error and without rendering
	// a Signals chip bar.
	reqSignal := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?view=explore&signal=role_bump", nil,
	)
	recSignal := httptest.NewRecorder()
	handler.ServeHTTP(recSignal, reqSignal)
	require.Equal(t, http.StatusOK, recSignal.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/research?slip_id=%d&view=explore", fixture.slip.ID),
		recSignal.Header().Get("Hx-Push-Url"),
	)
	signalBody := recSignal.Body.String()
	assert.Contains(t, signalBody, "Josh Allen Over 265.5 Pass Yds")
	assert.NotContains(t, signalBody, ">Signals<")

	assert.Empty(t, refresher.propsSynced, "exploring must not fetch props")
}

func TestResearchExploreReplacesOpenSheet(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// Targeting a game loads its sheet into the out-of-band panel.
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?game_id="+game.ID, nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `id="research-panel" hx-swap-oob="true"`)
	assert.Contains(t, body, "Game sheet")
	assert.Contains(t, body, "Key Injuries")

	// Switching the targeted game replaces the sheet rather than leaving the
	// old one above a list that now names another game.
	other, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772002",
		WeekID:     fixture.week.ID,
		HomeTeam:   "DAL",
		AwayTeam:   "PHI",
		HomeName:   "Dallas Cowboys",
		AwayName:   "Philadelphia Eagles",
		HomeESPNID: "6",
		AwayESPNID: "21",
		Kickoff:    gameKickoff(),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	reqOther := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore?game_id="+other.ID, nil,
	)
	recOther := httptest.NewRecorder()
	handler.ServeHTTP(recOther, reqOther)
	require.Equal(t, http.StatusOK, recOther.Code)
	otherBody := recOther.Body.String()
	assert.Contains(t, otherBody, ">PHI @ DAL</h2>")
	assert.Contains(t, otherBody, "Game sheet")
	assert.NotContains(t, otherBody, ">MIA @ BUF</h2>", "the previous game's sheet is gone")

	// Clearing the target empties the panel, so no sheet lingers at all.
	reqClear := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/explore", nil,
	)
	recClear := httptest.NewRecorder()
	handler.ServeHTTP(recClear, reqClear)
	require.Equal(t, http.StatusOK, recClear.Code)
	clearBody := recClear.Body.String()
	assert.Contains(t, clearBody, `id="research-panel" hx-swap-oob="true"`)
	assert.NotContains(t, clearBody, ">Game sheet</p>")
	assert.NotContains(t, clearBody, ">Player sheet</p>")
}

func TestResearchTargetedGameOffersPropsButton(t *testing.T) {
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
	})
	require.NoError(t, err)

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	// A targeted game with lines but no props offers the explicit load button.
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research?view=explore&game_id="+game.ID, nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Props for MIA @ BUF aren&rsquo;t loaded yet.")
	assert.Contains(t, body, "Load props")
	assert.Contains(t, body, "Key Injuries", "the targeted game sheet still renders")

	// The button is the one path that fetches props.
	form := url.Values{"game_id": {game.ID}}
	reqProps := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/research/games/"+game.ID+"/props",
		strings.NewReader(form.Encode()),
	)
	reqProps.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqProps.Header.Set("Hx-Request", "true")
	recProps := httptest.NewRecorder()
	handler.ServeHTTP(recProps, reqProps)
	require.Equal(t, http.StatusOK, recProps.Code)
	assert.Equal(t, []string{game.ID}, refresher.propsSynced)
	assert.NotContains(t, recProps.Body.String(), "<!doctype html>")

	// Once cached props exist, the button drops away.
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
	})
	require.NoError(t, err)

	reqWithProps := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research?game_id="+game.ID, nil,
	)
	recWithProps := httptest.NewRecorder()
	handler.ServeHTTP(recWithProps, reqWithProps)
	require.Equal(t, http.StatusOK, recWithProps.Code)
	withPropsBody := recWithProps.Body.String()
	assert.NotContains(t, withPropsBody, "Load props")
	assert.Contains(t, withPropsBody, "Josh Allen Over 265.5 Pass Yds")
}

// seedBetResearchPlayer writes a rostered passer with a game log and three
// books on both sides of one prop line.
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
		"from":      {"/research?cat=passing"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
	assert.Contains(t, body, "MIA @ BUF")
	assert.Contains(t, body, "Book prices")
	assert.Contains(t, body, "Best price")
	assert.Contains(t, body, "Your book")
	assert.Contains(t, body, "De-vig fair")
	assert.Contains(t, body, ">fanduel<")
	assert.Contains(t, body, `data-provenance="Fair No-Vig Est."`)
	assert.Contains(t, body, "data-leg-review")
	assert.Contains(t, body, `data-chance-pill="`)
	assert.Contains(t, body, `data-value-pill="`)
	assert.Contains(t, body, "data-chance-receipt")
	assert.Contains(t, body, "data-value-receipt")
	assert.Contains(t, body, "data-line-context")
	assert.Contains(t, body, "Why this line is here")
	assert.Contains(t, body, "data-bet-thesis")
	assert.Contains(t, body, `data-track="research-why-toggle"`)
	assert.Contains(t, body, "data-line-context-drivers")
	driversIdx := strings.Index(body, "data-line-context-drivers")
	require.Greater(t, driversIdx, -1)
	assert.NotContains(t, body[driversIdx:driversIdx+60], " open", "driver rows start collapsed")
	assert.NotContains(t, body, "data-expected-vs-actual")
	assert.Contains(t, body, `data-line-context-row="Injury report"`)
	assert.Contains(t, body, `data-line-context-row="Last-5 median"`)
	assert.Contains(t, body, "265 vs. 265.5")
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
	assert.Contains(t, body, "L5 Hit")
	assert.NotContains(t, body, "Full player sheet")
	assert.NotContains(t, body, "Full game sheet")
	assert.NotContains(t, body, "Team context")
	assert.Contains(t, body, `href="/research?cat=passing"`)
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
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-line-context")
	assert.Contains(t, body, "Why this line is here")
	assert.Contains(t, body, "data-bet-thesis")
	assert.Contains(t, body, "265 L5 median")
	assert.Contains(t, body, `data-line-context-row="Role &amp; usage"`)
	assert.Contains(t, body, "Mitchell Trubisky")
	assert.Contains(t, body, `data-line-context-row="Weather"`)
	assert.Contains(t, body, "14 mph wind")
	assert.Contains(t, body, "0.18 in rain")
	assert.Contains(t, body, `data-line-context-row="Injury report"`)
	assert.Contains(t, body, "Questionable")
	assert.Contains(t, body, `data-line-context-row="Last-5 median"`)
	assert.Contains(t, body, "265 vs. 265.5")
	assert.Contains(t, body, `data-line-context-row="Matchup rank"`)
	assert.Contains(t, body, "Def #2")
	assert.Less(t, strings.Index(body, "data-line-context"), strings.Index(body, `id="research-panel"`))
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

	refresher := &researchTestRefresher{}
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, refresher)

	values := url.Values{
		"game_id": {game.ID},
		"market":  {"SPREAD"},
		"side":    {"TEAM"},
		"team":    {"BUF"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, "Team context")
	assert.Contains(t, body, "EPA ranks")
	assert.Contains(t, body, "Off pass")
	assert.Contains(t, body, "Def overall")
	assert.Contains(t, body, "data-epa-spectrum")
	assert.Contains(t, body, `data-epa-rank="off_pass"`)
	assert.Contains(t, body, `data-epa-rank="def_overall"`)
	assert.Contains(t, body, "Soft #32")
	assert.Contains(t, body, "BUF")
	assert.Contains(t, body, "MIA")
	assert.Contains(t, body, "Key injuries")
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "Questionable")
	assert.NotContains(t, body, "Full game sheet")
	assert.NotContains(t, body, "Full player sheet")
	assert.Contains(t, body, "De-vig fair")
	assert.Contains(t, body, "Why this line is here")
	assert.Contains(t, body, "data-bet-thesis")
	assert.Contains(t, body, `data-line-context-row="Team offense"`)
	assert.Contains(t, body, `data-line-context-row="Injury report"`)
	assert.Contains(t, body, `data-line-context-row="Weather"`)
	assert.Contains(t, body, "9 mph wind")
	assert.Contains(t, body, `data-line-context-row="Matchup rank"`)
	assert.Contains(t, body, "MIA defense #2")
	assert.Less(t, strings.Index(body, "data-line-context"), strings.Index(body, "Team context"))
	assert.NotContains(t, body, "data-research-warnings")
	assert.Contains(t, body, "More in this game", "the same game's other markets stay reachable")
	assert.NotContains(t, body, "Player research")
	assert.Empty(t, refresher.propsSynced)
}

func TestResearchBetExpectedVsActualCallout(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	now := time.Now().UTC()

	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	weeks := make([]db.NFLversePlayerWeek, 0, 5)
	for week := 1; week <= 5; week++ {
		weeks = append(weeks, db.NFLversePlayerWeek{
			Season:     2026,
			SeasonType: 2,
			WeekNum:    week,
			ESPNID:     "3918298",
			PlayerName: "Josh Allen",
			Team:       "BUF",
			Position:   "QB",
			PassAtt:    35,
			PassYds:    300,
			ExpPassYds: 200,
			OffensePct: 0.95,
			TotalEPA:   0.4,
			UpdatedAt:  now,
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
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-expected-vs-actual")
	assert.Contains(t, body, "Actual 300 vs 200 exp yds")
	assert.Contains(t, body, "Actual")
	assert.Contains(t, body, "Expected")
	assert.Contains(t, body, "width: 100%")
	assert.Contains(t, body, "width: 67%")
	assert.Less(t, strings.Index(body, "data-expected-vs-actual"), strings.Index(body, `id="research-panel"`))
}

func TestResearchBetMissingSelectionReturnsNotFound(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	cases := []string{
		"/research/bet",
		"/research/bet?game_id=missing&market=SPREAD&side=TEAM&team=BUF",
		"/research/bet?game_id=" + game.ID + "&market=SPREAD&side=OVER&team=BUF",
	}
	for _, path := range cases {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "Bet not found", path)
		assert.Contains(t, rec.Body.String(), `href="/research"`, path)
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
		betURL := "/research/bet?" + values.Encode()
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

	t.Run("a game outside the slip's week offers nothing", func(t *testing.T) {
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
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "BUF -3.5")
		assert.NotContains(t, body, "Add to slip")
	})

	t.Run("a slip that is no longer open offers nothing", func(t *testing.T) {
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
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := rec.Body.String()
		assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
		assert.NotContains(t, body, "Add to slip")
		assert.NotContains(t, body, "formaction=\"/slips/")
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
	betURL := "/research/bet?" + values.Encode()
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

func TestResearchExploreAndBetRenderSplitLinesWithHomeBookFirst(t *testing.T) {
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

	betURL := "/research/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"side":        {"OVER"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
	}.Encode()

	// DraftKings viewer sees DK first on explorer cards and bet detail.
	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	dkHandler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	exploreDK := httptest.NewRecorder()
	dkHandler.ServeHTTP(
		exploreDK,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?view=explore", nil),
	)
	require.Equal(t, http.StatusOK, exploreDK.Code)
	exploreDKBody := exploreDK.Body.String()
	assert.Contains(t, visibleText(exploreDKBody), "DK 265.5 52% implied -110 · FD 263.5 53% implied -115")
	assert.Contains(t, visibleText(exploreDKBody), "DK -3.5 52% implied -110 · FD -3 53% implied -115")
	assert.Contains(t, exploreDKBody, `data-price-chance`)
	assert.Contains(t, exploreDKBody, `>52% implied</span>`)
	assert.NotContains(t, exploreDKBody, "DK 47.5")

	betDK := httptest.NewRecorder()
	dkHandler.ServeHTTP(betDK, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, betDK.Code)
	betDKBody := betDK.Body.String()
	assert.Contains(t, visibleText(betDKBody), "DK 265.5 52% implied -110 · FD 263.5 53% implied -115")

	// FanDuel viewer sees FD first on explorer cards and bet detail.
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fdHandler := researchHandlerWithRefresher(t, fixture, fdUser, &researchTestRefresher{})

	exploreFD := httptest.NewRecorder()
	fdHandler.ServeHTTP(
		exploreFD,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?view=explore", nil),
	)
	require.Equal(t, http.StatusOK, exploreFD.Code)
	exploreFDBody := exploreFD.Body.String()
	assert.Contains(t, visibleText(exploreFDBody), "FD 263.5 53% implied -115 · DK 265.5 52% implied -110")
	assert.Contains(t, visibleText(exploreFDBody), "FD -3 53% implied -115 · DK -3.5 52% implied -110")

	betFD := httptest.NewRecorder()
	fdHandler.ServeHTTP(betFD, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, betFD.Code)
	betFDBody := betFD.Body.String()
	assert.Contains(t, visibleText(betFDBody), "FD 263.5 53% implied -115 · DK 265.5 52% implied -110")
}

func TestResearchBetVisualHierarchyAndFDDKSnapshot(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)

	betURL := "/research/bet?" + url.Values{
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
	assert.Contains(t, bodyDK, "data-line-context")
	assert.Contains(t, bodyDK, "Why this line is here")
	assert.Contains(t, bodyDK, "data-bet-thesis")
	assert.Contains(t, bodyDK, "Compare all 3 books")

	snapshotIdx := strings.Index(bodyDK, "data-fdk-snapshot")
	contextIdx := strings.Index(bodyDK, "data-line-context")
	playerIdx := strings.Index(bodyDK, `id="research-panel"`)
	allBooksIdx := strings.Index(bodyDK, "data-all-books")

	require.Greater(t, snapshotIdx, -1)
	require.Greater(t, contextIdx, snapshotIdx)
	require.Greater(t, playerIdx, contextIdx)
	require.Greater(t, allBooksIdx, playerIdx)

	// Collapsed <details> must not start open.
	assert.NotContains(t, bodyDK[allBooksIdx:allBooksIdx+40], " open")

	// Snapshot contains DK before FD, and excludes betmgm.
	snapshotBlock := bodyDK[snapshotIdx:contextIdx]
	dkCardIdx := strings.Index(snapshotBlock, `data-snapshot-book="draftkings"`)
	fdCardIdx := strings.Index(snapshotBlock, `data-snapshot-book="fanduel"`)
	require.Greater(t, dkCardIdx, -1)
	require.Greater(t, fdCardIdx, dkCardIdx)
	assert.NotContains(t, snapshotBlock, "betmgm")
	assert.Contains(t, bodyDK[allBooksIdx:], ">betmgm<")

	// FanDuel homeBook: FD card appears before DK card in the snapshot.
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fdHandler := researchHandlerWithRefresher(t, fixture, fdUser, &researchTestRefresher{})

	recFD := httptest.NewRecorder()
	fdHandler.ServeHTTP(recFD, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, recFD.Code)
	bodyFD := recFD.Body.String()

	fdSnapStart := strings.Index(bodyFD, "data-fdk-snapshot")
	fdSnapEnd := strings.Index(bodyFD, "data-line-context")
	require.Greater(t, fdSnapStart, -1)
	require.Greater(t, fdSnapEnd, fdSnapStart)
	fdSnapshotBlock := bodyFD[fdSnapStart:fdSnapEnd]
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
	// inline preview at /research/bet/preview whose response links to /research/bet.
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
	expectedSpreadPreview := "/research/bet/preview?" + spreadQuery
	expectedSpreadFull := "/research/bet?" + spreadQuery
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
	expectedPassOverPreview := "/research/bet/preview?" + passOverQuery
	expectedPassOverFull := "/research/bet?" + passOverQuery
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
		assert.Contains(t, highlightsBlock, `hx-get="/research/bet/preview?`)
		assert.Contains(t, highlightsBlock, "slip_id="+slipIDText)
		assert.Contains(t, highlightsBlock, `data-bet-preview-body`)
		assert.Contains(t, highlightsBlock, `<span>Research</span>`)
	}

	// 3. Related bets on /research/bet preserve slip_id and include Research -> link.
	betURL := "/research/bet?" + url.Values{
		"from":        {slipPath},
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"slip_id":     {slipIDText},
	}.Encode()
	betRec := httptest.NewRecorder()
	handler.ServeHTTP(betRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, betRec.Code)
	betBody := betRec.Body.String()

	relatedIdx := strings.Index(betBody, "More in this game")
	require.Greater(t, relatedIdx, -1)
	relatedBlock := betBody[relatedIdx:]
	assert.Contains(t, relatedBlock, "/research/bet?")
	assert.Contains(t, relatedBlock, "slip_id="+slipIDText)
	assert.Contains(t, relatedBlock, "Research &rarr;")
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
		"return":      {"/research"},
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

	// 3. Submitting to Eligible Sunday adds the leg and redirects to /research.
	addRec := postForm(t, handler, fmt.Sprintf("/slips/%d/legs", eligibleSlip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"research"},
		"return":      {"/research"},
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
	assert.Equal(t, "/research", addRec.Header().Get("Hx-Redirect"))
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

func TestAddButtonsOnResearchCardsAndRelatedBets(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// 1. Research Explorer mounts #bet-add-dialog and wires + Add on cards directly to the active target slip.
	resRec := httptest.NewRecorder()
	handler.ServeHTTP(resRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research", nil))
	require.Equal(t, http.StatusOK, resRec.Code)
	resBody := resRec.Body.String()
	assert.Contains(t, resBody, `<dialog id="bet-add-dialog" class="leg-sheet"`)
	assert.Contains(t, resBody, `id="bet-add-dialog-body"`)
	assert.Contains(t, resBody, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
	assert.Contains(t, resBody, `name="from" value="build"`)
	assert.Contains(t, resBody, "+ Add")

	// 2. /research/bet without slip_id wires Related bets + Add to /bets/add-sheet.
	baseBetURL := "/research/bet?" + url.Values{
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"player_id":   {"3918298"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
	}.Encode()
	noSlipRec := httptest.NewRecorder()
	handler.ServeHTTP(noSlipRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, baseBetURL, nil))
	require.Equal(t, http.StatusOK, noSlipRec.Code)
	noSlipBody := noSlipRec.Body.String()
	relatedStart := strings.Index(noSlipBody, "More in this game")
	require.Greater(t, relatedStart, -1)
	relatedNoSlip := noSlipBody[relatedStart:]
	assert.Contains(t, relatedNoSlip, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, relatedNoSlip, `hx-target="#bet-add-dialog-body"`)
	assert.Contains(t, relatedNoSlip, "+ Add")

	// 3. /research/bet with eligible slip_id wires Related bets + Add directly to /slips/{id}/legs.
	slipIDText := strconv.FormatInt(fixture.slip.ID, 10)
	withSlipURL := baseBetURL + "&slip_id=" + slipIDText
	withSlipRec := httptest.NewRecorder()
	handler.ServeHTTP(withSlipRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, withSlipURL, nil))
	require.Equal(t, http.StatusOK, withSlipRec.Code)
	withSlipBody := withSlipRec.Body.String()
	relatedWithSlipStart := strings.Index(withSlipBody, "More in this game")
	require.Greater(t, relatedWithSlipStart, -1)
	relatedWithSlip := withSlipBody[relatedWithSlipStart:]
	assert.Contains(t, relatedWithSlip, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
	assert.NotContains(t, relatedWithSlip, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, relatedWithSlip, "+ Add")

	// 4. When slip_id is locked (ineligible), Related bets fall back to /bets/add-sheet.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	lockedRec := httptest.NewRecorder()
	handler.ServeHTTP(lockedRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, withSlipURL, nil))
	require.Equal(t, http.StatusOK, lockedRec.Code)
	lockedBody := lockedRec.Body.String()
	relatedLockedStart := strings.Index(lockedBody, "More in this game")
	require.Greater(t, relatedLockedStart, -1)
	relatedLocked := lockedBody[relatedLockedStart:]
	assert.Contains(t, relatedLocked, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, relatedLocked, `hx-target="#bet-add-dialog-body"`)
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
		"from":      {"/research"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet/preview?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-bet-preview")
	assert.Contains(t, body, "data-bet-preview-thesis")
	assert.Contains(t, body, "265 L5 median")
	assert.Contains(t, body, `data-preview-driver="Last-5 median"`)
	assert.Contains(t, body, `data-preview-driver="Role &amp; usage"`)
	assert.Contains(t, body, "Mitchell Trubisky")
	assert.Contains(t, body, `data-preview-driver="Matchup rank"`)
	assert.Contains(t, body, `data-preview-driver="Weather"`)
	assert.Contains(t, body, "data-preview-fdk-snapshot")
	assert.Contains(t, body, "data-preview-hit")
	assert.Contains(t, body, "52% implied")
	assert.Less(t,
		strings.Index(body, `data-snapshot-book="draftkings"`),
		strings.Index(body, `data-snapshot-book="fanduel"`),
	)
	assert.Contains(t, body, "Full breakdown &amp; charts")
	assert.Contains(t, body, `href="/research/bet?`)
	assert.Contains(t, body, "+ Add")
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
		t.Context(), http.MethodGet, "/research/bet/preview?"+values.Encode(), nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "data-bet-preview-thesis")
	assert.Contains(t, body, `data-preview-driver="Team offense"`)
	assert.Contains(t, body, `data-preview-driver="Matchup rank"`)
	assert.Contains(t, body, "MIA defense #2")
	assert.Contains(t, body, "data-preview-fdk-snapshot")
	assert.Contains(t, body, "data-preview-hit")
	assert.Contains(t, body, "implied")
	assert.Contains(t, body, "Full breakdown &amp; charts")
}

func TestResearchBetPreviewMissingAndKickedOffReturnInlineEmpty(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	pastGame := addGame(t, fixture, time.Now().UTC().Add(-time.Hour))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	missingReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet/preview?game_id=nope&market=PASS_YDS&side=OVER", nil,
	)
	missingRec := httptest.NewRecorder()
	handler.ServeHTTP(missingRec, missingReq)
	require.Equal(t, http.StatusOK, missingRec.Code)
	assert.Contains(t, missingRec.Body.String(), "data-bet-preview-empty")
	assert.Contains(t, missingRec.Body.String(), "match that bet")

	kickedOffReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		"/research/bet/preview?game_id="+url.QueryEscape(pastGame.ID)+"&market=SPREAD&side=TEAM&team=BUF",
		nil,
	)
	kickedOffRec := httptest.NewRecorder()
	handler.ServeHTTP(kickedOffRec, kickedOffReq)
	require.Equal(t, http.StatusOK, kickedOffRec.Code)
	assert.Contains(t, kickedOffRec.Body.String(), "data-bet-preview-empty")
	assert.Contains(t, kickedOffRec.Body.String(), "kicked off")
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
		assert.Contains(t, highlightsBlock, `hx-get="/research/bet/preview?`)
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
		ResearchURL: "/research/bet?game_id=" + game.ID,
	}
	fallbackBytes, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:      "pick-line-fallback",
		Options: []webui.PickRowView{rowFallback},
	})
	require.NoError(t, err)
	fallbackHTML := string(fallbackBytes)
	assert.Contains(t, fallbackHTML, `<a`)
	assert.Contains(t, fallbackHTML, `href="/research/bet?game_id=`+game.ID+`"`)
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
				ResearchURL: "/research/bet?game_id=" + game.ID,
			},
		},
	})
	require.NoError(t, err)
	ouFallbackHTML := string(ouFallbackBytes)
	assert.Contains(t, ouFallbackHTML, `href="/research/bet?game_id=`+game.ID+`"`)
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
				ResearchPreviewURL: "/research/bet/preview?game_id=" + game.ID + "&side=OVER",
			},
			{
				SlipID:             fixture.slip.ID,
				GameID:             game.ID,
				Market:             "PASS_YDS",
				Side:               "UNDER",
				Line:               "187.5",
				Odds:               -114,
				Price:              "-114",
				ResearchPreviewURL: "/research/bet/preview?game_id=" + game.ID + "&side=UNDER",
			},
		},
	})
	require.NoError(t, err)
	ouPairedHTML := string(ouPairedBytes)
	assert.Equal(t, 1, strings.Count(ouPairedHTML, "data-ticket-research-toggle"))
	assert.Contains(t, ouPairedHTML, "data-bet-preview-drawer")
	assert.Contains(t, ouPairedHTML, "data-bet-preview-body")
	assert.Contains(t, ouPairedHTML, `hx-get="/research/bet/preview?game_id=`+game.ID+`&amp;side=OVER"`)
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

	// Verify /research?game_id=... surfaces the canonicalized prop.
	gameReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research?game_id="+game.ID, nil,
	)
	gameRec := httptest.NewRecorder()
	handler.ServeHTTP(gameRec, gameReq)
	require.Equal(t, http.StatusOK, gameRec.Code)
	assert.Contains(t, gameRec.Body.String(), "Chig Okonkwo Over 38.5 Rec Yds")

	// Verify /research/bet renders full player research (portrait, TE position,
	// and Last 5 Games / line context) for the alias-matched prop.
	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"REC_YDS"},
		"side":      {"OVER"},
		"team":      {"WSH"},
		"player_id": {"4360635"},
		"from":      {"/research?game_id=" + game.ID},
	}
	betReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	)
	betRec := httptest.NewRecorder()
	handler.ServeHTTP(betRec, betReq)
	require.Equal(t, http.StatusOK, betRec.Code)

	body := betRec.Body.String()
	assert.Contains(t, body, "Chig Okonkwo Over 38.5 Rec Yds")
	assert.Contains(t, body, headshotURL)
	assert.Contains(t, body, "TE")
	assert.Contains(t, body, "Last 5 Games · Rec Yds")
	assert.Contains(t, body, `data-line-context-row="Last-5 median"`)
	assert.Contains(t, body, "48 vs. 38.5")
}

func TestResearchExploreRendersSearchAutofillCombobox(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	_ = addGame(t, fixture, gameKickoff())
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research?view=explore", nil)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `data-search-combobox`)
	assert.Contains(t, body, `id="research-q"`)
	assert.Contains(t, body, `hx-get="/research/suggest"`)
	assert.Contains(t, body, `hx-target="#research-suggestions"`)
	assert.Contains(t, body, `hx-trigger="input changed delay:150ms"`)
	assert.Contains(t, body, `role="combobox"`)
	assert.Contains(t, body, `aria-autocomplete="list"`)
	assert.Contains(t, body, `aria-controls="research-suggestions"`)
	assert.Contains(t, body, `aria-haspopup="listbox"`)
	assert.Contains(t, body, `id="research-suggestions"`)
	assert.Contains(t, body, `role="listbox"`)
	assert.Contains(t, body, `hx-preserve`)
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

	// 2. /research/bet with line=199.5 resolves exact alt row, exact-line L5 comparison, and excludes primary-only betmgm.
	altBetURL := "/research/bet?" + url.Values{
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
	assert.Contains(t, altBody, "vs. 199.5")

	// 3. /research/bet/preview with line=199.5 preserves line=199.5 in DetailHref and is_alt=1 in AddHref.
	altPrevURL := "/research/bet/preview?" + url.Values{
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
	assert.Contains(t, prevBody, "Line 199.5")
	assert.Contains(t, prevBody, "line=199.5")
	assert.Contains(t, prevBody, "is_alt=1")

	// 4. /research/bet with line=1.5 for ANYTIME_TD resolves 2+ TDs.
	tdBetURL := "/research/bet?" + url.Values{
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
	assert.Contains(t, tdBody, "vs. 1.5")

	// 5. Line-free primary /research/bet still resolves the primary row (265.5) and includes betmgm.
	primBetURL := "/research/bet?" + url.Values{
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
	primTDURL := "/research/bet?" + url.Values{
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
		"from":      {"/research"},
	}

	// 1. Without nflverse_player_weeks, both preview and detail omit Signal vs. noise.
	prevEmpty := httptest.NewRecorder()
	handler.ServeHTTP(
		prevEmpty,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/bet/preview?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, prevEmpty.Code)
	assert.NotContains(t, prevEmpty.Body.String(), "Signal vs. noise")

	betEmpty := httptest.NewRecorder()
	handler.ServeHTTP(
		betEmpty,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, betEmpty.Code)
	assert.NotContains(t, betEmpty.Body.String(), "Signal vs. noise")

	// 2. With 3 nflverse_player_weeks carrying FFOpportunity and CPOE, both endpoints render it
	// alongside Matchup rank and Weather while omitting healthy "No designation" injury rows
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
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/bet/preview?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, prevRec.Code)
	prevBody := prevRec.Body.String()
	assert.Contains(t, prevBody, `data-preview-driver="Signal vs. noise"`)
	assert.Contains(t, prevBody, "285 vs 235 exp yds/g")
	assert.Contains(t, prevBody, "&#43;4.2% CPOE")
	assert.Contains(t, prevBody, `data-preview-driver="Matchup rank"`)
	assert.Contains(t, prevBody, `data-preview-driver="Weather"`)
	assert.NotContains(t, prevBody, `data-preview-driver="Injury report"`)

	betRec := httptest.NewRecorder()
	handler.ServeHTTP(
		betRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, betRec.Code)
	betBody := betRec.Body.String()
	assert.Contains(t, betBody, `data-line-context-row="Signal vs. noise"`)
	assert.Contains(t, betBody, "285 vs 235 exp yds/g")
	assert.Contains(t, betBody, "&#43;4.2% CPOE")
	assert.Contains(t, betBody, "Running above expected opportunity")
	assert.Contains(t, betBody, `data-line-context-row="Matchup rank"`)
	assert.Contains(t, betBody, `data-line-context-row="Weather"`)
	assert.NotContains(t, betBody, `data-line-context-row="Injury report"`)

	// 3. When the player carries an active injury designation, all 6 drivers render
	// so Signal vs. noise never crowds out Matchup rank or Weather.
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
	injuredRec := httptest.NewRecorder()
	handler.ServeHTTP(
		injuredRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil),
	)
	require.Equal(t, http.StatusOK, injuredRec.Code)
	injuredBody := injuredRec.Body.String()
	assert.Contains(t, injuredBody, `data-line-context-row="Signal vs. noise"`)
	assert.Contains(t, injuredBody, `data-line-context-row="Injury report"`)
	assert.Contains(t, injuredBody, `data-line-context-row="Matchup rank"`)
	assert.Contains(t, injuredBody, `data-line-context-row="Weather"`)

	// 4. Explorer cards (/research) do not gain Signal vs. noise badges.
	exploreRec := httptest.NewRecorder()
	handler.ServeHTTP(
		exploreRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research", nil),
	)
	require.Equal(t, http.StatusOK, exploreRec.Code)
	assert.NotContains(t, exploreRec.Body.String(), "Signal vs. noise")
}

func TestResearchExploreLimitPlayersAndSizeCap(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC().Truncate(time.Second)

	// 800 rostered players, matching sandbox scale; only the first 60 get lines.
	const totalRoster = 800
	const withLines = 60
	roster := make([]db.RosterPlayer, 0, totalRoster)
	odds := make([]db.Odds, 0, withLines*2)
	for i := range totalRoster {
		team := "BUF"
		if i%2 == 1 {
			team = "MIA"
		}
		id := fmt.Sprintf("ath-%04d", i)
		name := fmt.Sprintf("Player %04d", i)
		roster = append(roster, db.RosterPlayer{
			AthleteID:  id,
			Team:       team,
			ESPNTeamID: "2",
			FullName:   name,
			Position:   "WR",
			UpdatedAt:  now,
		})
		if i < withLines {
			line := 45.5 + float64(i)*0.5
			for _, book := range []string{"draftkings", "fanduel"} {
				odds = append(odds, db.Odds{
					GameID:     game.ID,
					Book:       book,
					MarketType: "REC_YDS",
					Side:       "OVER",
					Line:       &line,
					Price:      -110,
					PlayerName: name,
					Team:       team,
					FetchedAt:  now,
				})
			}
		}
	}
	require.NoError(t, fixture.store.UpsertRosterPlayers(ctx, roster))
	_, err := fixture.store.UpsertOdds(ctx, odds)
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	// 1. Default Best Fits page stays under 150 KB and caps initial cards at 15.
	fitsRec := httptest.NewRecorder()
	handler.ServeHTTP(fitsRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/research", nil))
	require.Equal(t, http.StatusOK, fitsRec.Code)
	fitsBody := fitsRec.Body.String()
	assert.Less(t, len(fitsBody), 150*1024, "Best Fits HTML must stay under 150 KB")
	assert.Equal(t, 15, strings.Count(fitsBody, `data-best-fit-card`))

	// 2. Explore page shows 20 cards, Show more links to limit=40, excludes
	// roster-only players, and stays under 150 KB.
	assert.Equal(t, 20, board.DefaultExploreLimit)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/research?view=explore", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Less(t, len(body), 150*1024, "Research HTML must stay under 150 KB")
	assert.Contains(t, body, "60 bets match")
	assert.Equal(t, 20, strings.Count(body, "Why this line?"))
	assert.Contains(t, body, fmt.Sprintf(`href="/research?limit=40&amp;slip_id=%d&amp;view=explore"`, fixture.slip.ID))
	assert.Contains(
		t,
		body,
		fmt.Sprintf(`hx-get="/research/explore?limit=40&amp;slip_id=%d&amp;view=explore"`, fixture.slip.ID),
	)
	assert.Contains(t, body, `value="ath-0000"`)
	assert.NotContains(t, body, `value="ath-0799"`)

	// 3. Explicit limit query keeps working and advances by 20.
	limitRec := httptest.NewRecorder()
	handler.ServeHTTP(
		limitRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore?view=explore&limit=25", nil),
	)
	require.Equal(t, http.StatusOK, limitRec.Code)
	limitBody := limitRec.Body.String()
	assert.Equal(t, 25, strings.Count(limitBody, "Why this line?"))
	assert.Contains(
		t,
		limitBody,
		fmt.Sprintf(`href="/research?limit=45&amp;slip_id=%d&amp;view=explore"`, fixture.slip.ID),
	)
	assert.Equal(
		t,
		fmt.Sprintf("/research?limit=25&slip_id=%d&view=explore", fixture.slip.ID),
		limitRec.Header().Get("Hx-Push-Url"),
	)

	// 3. Default limit stays out of HX-Push-Url while active slip_id stays pinned.
	defaultExploreRec := httptest.NewRecorder()
	handler.ServeHTTP(defaultExploreRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore", nil))
	require.Equal(t, http.StatusOK, defaultExploreRec.Code)
	assert.Equal(t, fmt.Sprintf("/research?slip_id=%d", fixture.slip.ID), defaultExploreRec.Header().Get("Hx-Push-Url"))

	// 4. Selecting a roster-only player keeps them in the player menu.
	selectedRec := httptest.NewRecorder()
	handler.ServeHTTP(
		selectedRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/research?view=explore&player_id=ath-0799", nil),
	)
	require.Equal(t, http.StatusOK, selectedRec.Code)
	selectedBody := selectedRec.Body.String()
	assert.Contains(t, selectedBody, `<option value="ath-0799" selected>`)
	assert.NotContains(t, selectedBody, `value="ath-0798"`)
	assert.Contains(t, selectedBody, "0 bets match")

	// 5. Legacy ?player= name deep link still resolves a roster-only player.
	legacyRec := httptest.NewRecorder()
	handler.ServeHTTP(
		legacyRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/research?view=explore&player=Player+0799", nil),
	)
	require.Equal(t, http.StatusOK, legacyRec.Code)
	assert.Contains(t, legacyRec.Body.String(), `<option value="ath-0799" selected>`)
}
