package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func seedStarterPickGames(t *testing.T, fixture *slipFixture) []db.Game {
	t.Helper()

	kickoff := gameKickoff()
	game1 := addGame(t, fixture, kickoff)
	game2 := addSecondGameAt(
		t, fixture, "401772002", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos", kickoff.Add(time.Hour),
	)
	game3 := addSecondGameAt(
		t, fixture, "401772003", "PHI", "DAL", "Philadelphia Eagles", "Dallas Cowboys", kickoff.Add(2*time.Hour),
	)
	for _, game := range []db.Game{game1, game2, game3} {
		seedStarterHubLineOdds(t, fixture, game)
	}
	return []db.Game{game1, game2, game3}
}

func starterBatchLegGameIDs(values url.Values) []string {
	var ids []string
	for key, vals := range values {
		if strings.HasPrefix(key, "legs[") && strings.HasSuffix(key, "[game_id]") {
			ids = append(ids, vals...)
		}
	}
	return ids
}

func TestPickBoardEmptyStarterBasesLoadAndRefreshDockAndTray(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)

	// An empty pick-board slate opens with Quick Picks above the game cards.
	boardRec := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, boardRec.Code, boardRec.Body.String())
	body := boardRec.Body.String()
	assert.Contains(t, body, `id="pick-slate-shelf"`)
	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.Contains(t, body, `data-featured-card="quick-pick"`)
	assert.Contains(t, body, "data-featured-leg")
	assert.Contains(t, body, "Quick Picks")
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-track="quick-pick-add"`)
	assert.Contains(t, body, `hx-include="#pick-state"`)
	assert.Contains(t, body, `hx-target="#pick-body"`)
	basesIdx := strings.Index(body, `id="pick-slate-shelf"`)
	gameIdx := strings.Index(body, fmt.Sprintf(`href="/slips/%d/pick?game=%s"`, fixture.slip.ID, games[0].ID))
	require.Greater(t, basesIdx, -1)
	require.Greater(t, gameIdx, -1)
	assert.Less(t, basesIdx, gameIdx, "Quick Picks sit above the game cards")

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, "pick", values.Get("from"))
		assert.LessOrEqual(t, starterBatchLegCount(values), 2, "empty slip caps bases to open slots")
		for _, gameID := range starterBatchLegGameIDs(values) {
			assert.NotEmpty(t, gameID)
		}
	}

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	require.Equal(t, 2, added)
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	pickBody := submitted.Body.String()
	assert.Contains(t, pickBody, `id="pick-body"`)
	assert.NotContains(t, pickBody, `data-featured-shelf="quick_picks"`, "loaded legs replace the empty-slate shelf")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, added)

	// The dock and tray pick up the loaded legs for immediate swap or removal.
	dockRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(dockRec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, dockRec.Code, dockRec.Body.String())
	dockBody := dockRec.Body.String()
	assert.Equal(t, added, strings.Count(dockBody, `data-dock-tile="`))

	trayRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(trayRec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, trayRec.Code, trayRec.Body.String())
	assert.Equal(t, added, strings.Count(trayRec.Body.String(), "ui-leg-remove-btn"))
}

func TestPickBoardGameDetailUsesSameGameStarterBases(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	game1 := games[0]

	detailRec := pickDetail(t, fixture, "game="+game1.ID)
	require.Equal(t, http.StatusOK, detailRec.Code, detailRec.Body.String())
	body := detailRec.Body.String()
	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, body, "Best fits in this game")
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(t, body, `data-best-fit-card`)
	if strings.Contains(body, `data-featured-card="same-game-stack"`) {
		assert.Contains(t, body, "data-sgp-tax-note")
	}
	assert.NotContains(t, body, "Cleanest builds in this game")

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs", fixture.slip.ID))
	assert.Equal(t, game1.ID, form.values.Get("game_id"), "game detail only suggests legs in the open game")
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Body.String(), `id="pick-body"`)

	// After loading a leg, the game shelf offers remaining fits instead of stale picks.
	boardRec := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, boardRec.Code, boardRec.Body.String())
	assert.NotContains(t, boardRec.Body.String(), `id="pick-slate-bases"`)
}

func TestPickBoardCoOpStarterBasesRespectTeammateLegsAndOpenSlots(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	game1 := games[0]

	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, teammate.ID))

	teammateLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     teammate.ID,
		GameID:     new(game1.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerID:   new("p-allen"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -105,
		Selection:  "Josh Allen Over 245.5 Pass Yds",
	})
	require.NoError(t, err)

	boardRec := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, boardRec.Code, boardRec.Body.String())
	body := boardRec.Body.String()
	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.NotContains(t, body, `value="PASS_YDS"`, "teammate leg never appears in a viewer quick pick")

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.LessOrEqual(t, starterBatchLegCount(values), 2, "Co-Op open-slot cap holds")
	}
	assert.NotContains(t, body, `name="legs[2]`)

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	var teammateLegs, viewerLegs int
	for _, leg := range legs {
		switch leg.UserID {
		case teammate.ID:
			teammateLegs++
			assert.Equal(t, teammateLeg.ID, leg.ID)
		case fixture.user.ID:
			viewerLegs++
		}
	}
	assert.Equal(t, 1, teammateLegs, "teammate picks are never overwritten or removed")
	assert.Equal(t, added, viewerLegs, "+ Add fills only the viewer's own open slots")
}

func TestPickBoardGameDetailKeepsOtherGameLegsInTicket(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	game1, game2 := games[0], games[1]

	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, teammate.ID))

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     teammate.ID,
		GameID:     new(game2.ID),
		MarketType: "PASS_YDS",
		Team:       new(game2.HomeTeam),
		PlayerID:   new("p-other-game"),
		PlayerName: new("Other Game Passer"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -105,
		Selection:  "Other Game Passer Over 245.5 Pass Yds",
	})
	require.NoError(t, err)

	rec := pickDetail(t, fixture, "game="+game1.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	shelfIdx := strings.Index(body, `data-featured-shelf="game_best_fits"`)
	require.Greater(t, shelfIdx, -1)
	shelfEnd := strings.Index(body[shelfIdx:], "</section>")
	require.Greater(t, shelfEnd, -1)
	assertEveryPriceChanceHasPercent(t, body[shelfIdx:shelfIdx+shelfEnd])
}

func TestPickBoardGameDetailFullSlateBoostUsesLegacyHighlights(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	game1 := games[0]

	query := fmt.Sprintf(
		"game=%s&bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300",
		game1.ID,
	)
	rec := pickDetail(t, fixture, query)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "data-highlights-wrap")
	assert.NotContains(t, body, "Cleanest builds in this game")
	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
}

func TestPickGameDetailFallsBackWhenStarterShelfEmpty(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGoodPriceSpreadOdds(t, fixture.store, game.ID, "BUF")

	detail := pickDetail(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	body := detail.Body.String()
	assert.NotContains(t, body, "Cleanest builds in this game")
	assert.NotContains(t, body, "data-highlight-leg")
	assert.NotContains(t, body, "data-highlights-wrap")

	hlRec := httptest.NewRecorder()
	hlReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/highlights?game=%s", fixture.slip.ID, game.ID),
		nil,
	)
	fixture.handler.ServeHTTP(hlRec, hlReq)
	require.Equal(t, http.StatusOK, hlRec.Code, hlRec.Body.String())
	assert.Contains(t, hlRec.Body.String(), "Cleanest builds in this game")
	assert.Contains(t, hlRec.Body.String(), "data-highlight-leg")
	assert.NotContains(t, hlRec.Body.String(), "data-quick-picks")
}

func TestPickGameDetailPrioritizesGameScriptStack(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)
	fetched := time.Now().UTC().Add(time.Minute)
	propRow := func(book, market, player, side string, line float64, price int) db.Odds {
		return db.Odds{
			GameID: game.ID, Book: book, MarketType: market, Team: "BUF",
			PlayerName: player, Side: side, Line: new(line), Price: price, FetchedAt: fetched,
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		propRow("pinnacle", "PASS_YDS", "Josh Allen", "OVER", 245.5, -200),
		propRow("pinnacle", "PASS_YDS", "Josh Allen", "UNDER", 245.5, 165),
		propRow("draftkings", "PASS_YDS", "Josh Allen", "OVER", 245.5, -105),
		propRow("draftkings", "PASS_YDS", "Josh Allen", "UNDER", 245.5, -115),
		propRow("fanduel", "PASS_YDS", "Josh Allen", "OVER", 245.5, -105),
		propRow("fanduel", "PASS_YDS", "Josh Allen", "UNDER", 245.5, -115),
		propRow("pinnacle", "REC_YDS", "James Cook", "OVER", 42.5, -200),
		propRow("pinnacle", "REC_YDS", "James Cook", "UNDER", 42.5, 165),
		propRow("draftkings", "REC_YDS", "James Cook", "OVER", 42.5, -105),
		propRow("draftkings", "REC_YDS", "James Cook", "UNDER", 42.5, -115),
		propRow("fanduel", "REC_YDS", "James Cook", "OVER", 42.5, -105),
		propRow("fanduel", "REC_YDS", "James Cook", "UNDER", 42.5, -115),
	})
	require.NoError(t, err)
	seedPromisingStackStats(t, fixture, game, "p-allen", "QB", "p-cook", "RB")

	rec := pickDetail(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-featured-card="same-game-stack"`)
	assert.Contains(t, body, `data-stack-tag`)
	assert.Contains(t, body, "data-sgp-tax-note")
	assert.Contains(t, body, "Books trim correlated same-game payouts")
}

// seedPromisingStackStats seeds nflverse team defense EPA (making game.AwayTeam
// rank #32 pass defense) and EWMA usage gaps for two players on game.HomeTeam
// so both players qualify as Promising Picks for Game-Script Stack tests.
func seedPromisingStackStats(
	t *testing.T,
	fixture *slipFixture,
	game db.Game,
	qbID, qbPos, recID, recPos string,
) {
	t.Helper()
	now := time.Now().UTC()
	teams := []string{
		"BUF", "NE", "NYJ", "BAL", "CIN", "CLE", "PIT",
		"HOU", "IND", "JAX", "TEN", "DEN", "KC", "LV", "LAC",
		"DAL", "NYG", "PHI", "WAS", "CHI", "DET", "GB", "MIN",
		"ATL", "CAR", "NO", "TB", "ARI", "LAR", "SF", "SEA", "MIA",
	}
	teamWeeks := make([]db.NFLverseTeamWeek, 0, len(teams))
	for i, team := range teams {
		epa := float64(i) * 0.02
		if team == game.AwayTeam {
			epa = 9.9
		}
		teamWeeks = append(teamWeeks, db.NFLverseTeamWeek{
			Season: fixture.week.Season, SeasonType: fixture.week.SeasonType, WeekNum: 1,
			Team: team, DefPassEPAAllowed: epa, PlaysPerGame: 62, PassRate: 0.56, UpdatedAt: now,
		})
	}
	_, err := fixture.store.UpsertNFLverseTeamWeeks(t.Context(), teamWeeks)
	require.NoError(t, err)
	playerWeeks := make([]db.NFLversePlayerWeek, 0, 10)
	for wk := 1; wk <= 5; wk++ {
		playerWeeks = append(playerWeeks,
			db.NFLversePlayerWeek{
				ESPNID: qbID, Season: fixture.week.Season, SeasonType: fixture.week.SeasonType, WeekNum: wk,
				Team: game.HomeTeam, Position: qbPos, PassYds: 220, ExpPassYds: 270, UpdatedAt: now,
			},
			db.NFLversePlayerWeek{
				ESPNID: recID, Season: fixture.week.Season, SeasonType: fixture.week.SeasonType, WeekNum: wk,
				Team: game.HomeTeam, Position: recPos, RecYds: 40, ExpRecYds: 62, UpdatedAt: now,
			},
		)
	}
	_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), playerWeeks)
	require.NoError(t, err)
	// Keep L5 at 3/5 so the hot-streak veto (>=4/5) does not exclude the QB.
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   qbID,
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280.0, 270.0, 260.0, 220.0, 210.0]}`,
		UpdatedAt:   now,
	}))
	require.NoError(t, fixture.store.RecordSync(
		t.Context(),
		fmt.Sprintf("nflverse:season:%d", fixture.week.Season),
		now,
		nil,
	))
}
