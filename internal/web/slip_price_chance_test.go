package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestLockedSlipLegAndCombinedRowsShowChances(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	lockSlip(t, fixture)

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-locked-game`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, `data-slip-combined-odds`)
	assert.Contains(t, body, "-110 combined")
	assert.Contains(t, body, `data-chance-pill`)
}

func TestLiveSlipLegStatesFollowTheLiveRule(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 3, func() time.Time { return now })
	liveGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "live-leg-game",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   now.Add(-time.Hour),
		Status:    db.GameLive,
		HomeScore: new(21),
		AwayScore: new(17),
		Period:    new(3),
		Clock:     new("8:42"),
	})
	require.NoError(t, err)
	schedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "scheduled-leg-game",
		WeekID:   fixture.week.ID,
		HomeTeam: "DAL",
		AwayTeam: "PHI",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	finalGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "final-leg-game",
		WeekID:    fixture.week.ID,
		HomeTeam:  "NYJ",
		AwayTeam:  "NE",
		Kickoff:   now.Add(-4 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(20),
		AwayScore: new(17),
	})
	require.NoError(t, err)

	liveLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(liveGame.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -120,
	})
	schedLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(schedGame.ID),
		MarketType: "ML",
		Team:       new("DAL"),
		Side:       new("TEAM"),
		Selection:  "DAL ML",
		Odds:       145,
	})
	finalLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(finalGame.ID),
		MarketType: "ML",
		Team:       new("NYJ"),
		Side:       new("TEAM"),
		Selection:  "NYJ ML",
		Odds:       -110,
	})
	lockSlip(t, fixture)

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	headerStart := strings.Index(body, `data-live-header`)
	require.Greater(t, headerStart, -1)
	headerEnd := strings.Index(body[headerStart:], "</header>")
	require.Greater(t, headerEnd, -1)
	liveHeader := body[headerStart : headerStart+headerEnd]
	assert.Contains(t, liveHeader, `data-slip-combined-odds`)
	assert.Contains(t, liveHeader, "combined")
	assert.NotContains(t, liveHeader, "%", "live header keeps Before and Now as its only chances")

	rowFor := func(id int64) string {
		return slipRowSlice(t, body, id)
	}

	liveRow := rowFor(liveLeg.ID)
	assert.Contains(t, liveRow, "Before ")
	assert.Contains(t, liveRow, "Now ")
	assert.Contains(t, liveRow, `aria-label="-120"`, "a live pair leaves only the price in the price-chance pair")
	assert.NotContains(t, liveRow, `% implied`)

	schedRow := rowFor(schedLeg.ID)
	assert.NotContains(t, schedRow, "Before ")
	assert.NotContains(t, schedRow, "Now ")
	assert.Contains(t, schedRow, `data-price-chance`)
	assert.Contains(t, schedRow, "+145")
	assert.Contains(t, schedRow, "implied at +145", "scheduled leg shows its pre-game chance")

	finalRow := rowFor(finalLeg.ID)
	assert.Contains(t, finalRow, "pre-game")
	assert.NotContains(t, finalRow, "Before ")
}

func TestSettledLegWithoutLivePairShowsPreGameChance(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 23, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "settled-final-game",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   now.Add(-4 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)
	wonLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -110,
	})
	pendingLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Selection:  "Over 47.5",
		Odds:       +150,
	})
	require.NoError(t, fixture.store.SetLegResult(t.Context(), wonLeg.ID, parlay.Won, "auto"))
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	rowFor := func(id int64) string {
		return slipRowSlice(t, body, id)
	}
	wonRow := rowFor(wonLeg.ID)
	assert.Contains(t, wonRow, "Before ")
	assert.Contains(t, wonRow, "Now ")
	assert.Contains(t, wonRow, `aria-label="-110"`)

	pendingRow := rowFor(pendingLeg.ID)
	assert.Contains(t, pendingRow, "implied pre-game")
	assert.Contains(t, pendingRow, "+150")
}

func TestVersusStandingsAndTicketHeadersPairPricesWithChances(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, _, adaLeg1, adaLeg2, benLeg1, benLeg2 := f.createThreePlayerVersusSlip(t)

	f.now = f.game1.Kickoff.Add(4 * time.Hour)
	for _, game := range []db.Game{f.game1, f.game2} {
		game.Status = db.GameFinal
		home, away := 24, 17
		game.HomeScore, game.AwayScore = &home, &away
		_, err := f.store.UpsertGame(ctx, game)
		require.NoError(t, err)
	}
	for _, id := range []int64{adaLeg1.ID, adaLeg2.ID, benLeg2.ID} {
		_, err := f.svc.SetLegResult(ctx, f.ada.ID, id, parlay.Won)
		require.NoError(t, err)
	}
	_, err := f.svc.SetLegResult(ctx, f.ben.ID, benLeg1.ID, parlay.Lost)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	f.handlerAs(f.ada).ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-versus-leaderboard`)
	assert.Contains(t, body, `data-versus-ticket="`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, "Hit ")
	assert.Contains(t, body, "pre-game")
}

func TestLockedSlipRawPricePillSaysImplied(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	lockSlip(t, fixture)

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	row := slipRowSlice(t, html.UnescapeString(rec.Body.String()), legs[0].ID)
	assert.Contains(t, row, `aria-label="-110"`, "the price-only pair hides its chance")
	assert.Contains(t, row, "52% implied", "the chance pill still says implied")
	assert.Contains(t, row, `title="Chance to hit 52% implied"`)
}

func TestVersusLiveStandingsAndTicketsShowLiveOrPreGameChances(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, _, adaLeg1, _, benLeg1, benLeg2 := f.createThreePlayerVersusSlip(t)

	f.now = f.game1.Kickoff.Add(90 * time.Minute)
	f.game1.Status = db.GameFinal
	home1, away1 := 24, 17
	f.game1.HomeScore, f.game1.AwayScore = &home1, &away1
	_, err := f.store.UpsertGame(ctx, f.game1)
	require.NoError(t, err)

	f.game2.Status = db.GameLive
	home2, away2 := 14, 10
	quarter, clock := 3, "8:12"
	f.game2.HomeScore, f.game2.AwayScore = &home2, &away2
	f.game2.Period, f.game2.Clock = &quarter, &clock
	_, err = f.store.UpsertGame(ctx, f.game2)
	require.NoError(t, err)

	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg1.ID, parlay.Won)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg1.ID, parlay.Lost)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg2.ID, parlay.Won)
	require.NoError(t, err)

	handler := f.handlerAs(f.ada)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	start := strings.Index(body, `data-versus-leaderboard`)
	require.Greater(t, start, -1)
	rest := body[start:]
	end := strings.Index(rest, `data-versus-tickets`)
	require.Greater(t, end, -1)
	leaderboard := rest[:end]
	assert.Contains(t, leaderboard, `data-price-chance`)
	assert.Contains(t, leaderboard, "Hit ")
	adaRow := versusLeaderboardRow(t, leaderboard, f.ada.ID)
	benRow := versusLeaderboardRow(t, leaderboard, f.ben.ID)
	assert.NotContains(t, adaRow, "pre-game", "an alive row keeps only its live chance")
	assert.Contains(t, benRow, "pre-game", "a busted row falls back to its pre-game chances")
	assert.Equal(
		t,
		2,
		strings.Count(benRow, "pre-game</span>"),
		"combined and Hit prices both show the pre-game chance",
	)

	adaHeader := versusTicketHeader(t, body, f.ada.ID)
	benHeader := versusTicketHeader(t, body, f.ben.ID)
	assert.Contains(t, adaHeader, `data-price-chance`)
	assert.NotContains(t, adaHeader, "pre-game", "an alive ticket header keeps only its live chance")
	assert.Contains(t, benHeader, `data-price-chance`)
	assert.Contains(t, benHeader, "pre-game", "a busted ticket header shows its pre-game chance")

	liveRec := httptest.NewRecorder()
	handler.ServeHTTP(liveRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/live", nil))
	require.Equal(t, http.StatusOK, liveRec.Code, liveRec.Body.String())
	liveBody := html.UnescapeString(liveRec.Body.String())
	liveStart := strings.Index(liveBody, `data-live-versus-board`)
	require.Greater(t, liveStart, -1)
	liveRest := liveBody[liveStart:]
	liveEnd := strings.Index(liveRest, `</ol>`)
	require.Greater(t, liveEnd, -1)
	liveBoard := liveRest[:liveEnd]
	assert.Contains(t, liveBoard, `data-price-chance`)
	adaLiveRow := versusMemberRow(t, liveBoard, f.ada.ID)
	benLiveRow := versusMemberRow(t, liveBoard, f.ben.ID)
	assert.Contains(t, adaLiveRow, `data-price-chance`, "an alive row pairs its price with its live chance")
	assert.NotContains(t, adaLiveRow, "pre-game", "an alive row keeps only its live chance")
	assert.Contains(t, benLiveRow, `data-price-chance`, "a busted row pairs its price with its chance")
	assert.Contains(t, benLiveRow, "pre-game", "a busted row falls back to its pre-game chance")
}

func TestPickMarketButtonLabelsRawPriceImplied(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedPlayerPageRoster(t, fixture.store, "3918298", "Josh Allen", "BUF", "QB")
	fetched := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  fetched,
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
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	rec := pickDetail(t, fixture, "game="+game.ID+"&cat=passing")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "ui-market-btn")
	assert.Contains(t, body, `title="Chance to hit 52% implied"`)
	assert.Contains(t, body, "52% implied")
	assert.Contains(t, body, "ui-badge ui-badge--pill chance-2")
	assert.Contains(t, body, "ui-odds")
}

func TestPickSurfacesShareChancePillAndOddsBadgeGrammar(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	pickButtonRE := regexp.MustCompile(`(?s)<button[^>]*class="ui-(?:ticket-cell|market-btn)[^"]*"[^>]*>.*?</button>`)
	for _, query := range []string{"cat=lines", "cat=passing"} {
		rec := pickDetail(t, fixture, "game="+game.ID+"&"+query)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())
		buttons := pickButtonRE.FindAllString(body, -1)
		require.NotEmptyf(t, buttons, "%s should render pick buttons", query)
		for _, button := range buttons {
			assert.Containsf(t, button, "ui-odds", "%s button keeps the shared odds badge", query)
			assert.Containsf(t, button, `data-chance-pill="`, "%s button keeps its chance pill", query)
			assert.Containsf(t, button, "ui-badge ui-badge--pill chance-", "%s button uses the band-tinted pill", query)
		}
	}
}

func TestShareSlipRowsUseSharedPriceChancePartial(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
	store, _, handler := newShareTestSetup(t, now)
	ctx := t.Context()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Share Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx, group.ID, week.ID, nil, "Week 6 Share", db.SlateScopeFullWeek, 1, []int64{user.ID},
	)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "share-open-game",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	token, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-share-leg`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, `data-slip-combined-implied`)
	assert.Contains(t, body, "52% implied")
}

func versusLeaderboardRow(t *testing.T, leaderboard string, userID int64) string {
	t.Helper()
	marker := fmt.Sprintf(`href="#versus-ticket-%d"`, userID)
	idx := strings.Index(leaderboard, marker)
	require.Greater(t, idx, -1, "missing leaderboard row for user %d", userID)
	start := strings.LastIndex(leaderboard[:idx], "<li")
	require.Greater(t, start, -1, "missing row start for user %d", userID)
	end := strings.Index(leaderboard[idx:], "</li>")
	require.Greater(t, end, -1, "missing row end for user %d", userID)
	return leaderboard[start : idx+end]
}

func versusMemberRow(t *testing.T, board string, userID int64) string {
	t.Helper()
	marker := fmt.Sprintf(`data-versus-member="%d"`, userID)
	idx := strings.Index(board, marker)
	require.Greater(t, idx, -1, "missing versus member row for user %d", userID)
	start := strings.LastIndex(board[:idx], "<li")
	require.Greater(t, start, -1, "missing row start for user %d", userID)
	end := strings.Index(board[idx:], "</li>")
	require.Greater(t, end, -1, "missing row end for user %d", userID)
	return board[start : idx+end]
}

func versusTicketHeader(t *testing.T, body string, userID int64) string {
	t.Helper()
	start := strings.Index(body, fmt.Sprintf(`data-versus-ticket="%d"`, userID))
	require.Greater(t, start, -1, "missing ticket for user %d", userID)
	rest := body[start:]
	end := strings.Index(rest, "</summary>")
	require.Greater(t, end, -1, "missing ticket header end for user %d", userID)
	return rest[:end]
}

func slipRowSlice(t *testing.T, body string, id int64) string {
	t.Helper()
	start := strings.Index(body, fmt.Sprintf(`id="slip-leg-%d"`, id))
	require.Greater(t, start, -1)
	rest := body[start+1:]
	end := len(rest)
	for _, marker := range []string{`id="slip-leg-`, "</section>"} {
		if idx := strings.Index(rest, marker); idx >= 0 && idx < end {
			end = idx
		}
	}
	return rest[:end]
}
