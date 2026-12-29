package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestQuickAddChipsPairPricesWithChances(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedPlayerPageRoster(t, fixture.store, "3918298", "Josh Allen", "BUF", "QB")
	fetched := time.Now().UTC()
	row := func(book, market, player, side string, line float64, price int) db.Odds {
		odds := db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: market,
			Team:       "BUF",
			PlayerName: player,
			Side:       side,
			Line:       new(line),
			Price:      price,
			FetchedAt:  fetched,
		}
		return odds
	}
	// Two-way team totals resolve a fair 50% chance; the one-sided prop falls
	// back to its price's labeled implied chance.
	rows := []db.Odds{
		row("draftkings", "TEAM_TOTAL", "", "OVER", 24.5, -110),
		row("draftkings", "TEAM_TOTAL", "", "UNDER", 24.5, -110),
		row("fanduel", "TEAM_TOTAL", "", "OVER", 24.5, -110),
		row("fanduel", "TEAM_TOTAL", "", "UNDER", 24.5, -110),
		row("draftkings", "PASS_YDS", "Josh Allen", "OVER", 265.5, -110),
		row("fanduel", "PASS_YDS", "Josh Allen", "OVER", 265.5, -110),
	}
	_, err := fixture.store.UpsertOdds(t.Context(), rows)
	require.NoError(t, err)

	refresher := &stubRefresher{}
	handler := gamesHandlerWithRefresher(t, fixture, fixture.user, refresher)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/games/"+game.ID+"/props", nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, "data-price-chance")
	assert.Contains(t, body, "BUF Over 24.5")
	assert.Contains(t, body, "50%", "the paired team total shows its fair chance")
	assert.Contains(t, body, "52% implied", "the one-sided prop labels its raw chance")
	assert.Empty(t, refresher.propsSynced, "external props sync must not block on GET")
}

func TestResearchBetSnapshotsPairEachBookPriceWithItsOwnChance(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
		"from":      {"/research"},
	}
	previewRec := httptest.NewRecorder()
	handler.ServeHTTP(previewRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet/preview?"+values.Encode(), nil,
	))
	require.Equal(t, http.StatusOK, previewRec.Code, previewRec.Body.String())
	preview := html.UnescapeString(previewRec.Body.String())
	assert.Contains(t, preview, "data-preview-fdk-snapshot")
	assert.Contains(t, preview, "data-price-chance")
	assert.Contains(t, preview, "52% implied", "DraftKings -110 shows its own implied chance")
	assert.Contains(t, preview, "51% implied", "FanDuel -105 shows its own implied chance")
	assert.Contains(t, preview, "data-preview-hit")
	assert.Contains(t, preview, "50% chance at -110", "the bet's fair chance sits beside its price")
	assert.NotContains(t, preview, "data-preview-implied")

	betRec := httptest.NewRecorder()
	handler.ServeHTTP(betRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research/bet?"+values.Encode(), nil,
	))
	require.Equal(t, http.StatusOK, betRec.Code, betRec.Body.String())
	body := html.UnescapeString(betRec.Body.String())

	snapshotIdx := strings.Index(body, "data-snapshot-section")
	require.Greater(t, snapshotIdx, -1)
	header := body[:snapshotIdx]
	assert.Contains(t, header, "data-price-chance")
	assert.Contains(t, header, "data-chance-pill")
	assert.NotContains(t, header, "implied", "the bet's fair chance is not labeled implied")

	snapshotEnd := strings.Index(body[snapshotIdx:], "data-line-context")
	require.Greater(t, snapshotEnd, -1)
	snapshot := body[snapshotIdx : snapshotIdx+snapshotEnd]
	assert.Contains(t, snapshot, `data-snapshot-book="draftkings"`)
	assert.Contains(t, snapshot, `data-snapshot-book="fanduel"`)
	assert.Contains(t, snapshot, "52% implied")
	assert.Contains(t, snapshot, "51% implied")

	allBooksIdx := strings.Index(body, "data-all-books")
	require.Greater(t, allBooksIdx, -1)
	allBooks := body[allBooksIdx:]
	assert.Contains(t, allBooks, "51% implied")
	assert.Contains(t, allBooks, "52% implied")
	assert.Contains(t, allBooks, "53% implied", "betmgm -115 shows its own implied chance")
	assert.GreaterOrEqual(t, strings.Count(allBooks, "data-price-chance"), 3)
}

func TestResearchPricesRenderThroughTheSharedPair(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	exploreRec := httptest.NewRecorder()
	handler.ServeHTTP(exploreRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/research?view=explore", nil,
	))
	require.Equal(t, http.StatusOK, exploreRec.Code, exploreRec.Body.String())
	explore := html.UnescapeString(exploreRec.Body.String())
	assert.Contains(t, explore, "data-research-card")
	assert.Contains(t, explore, "data-price-chance")
	assert.GreaterOrEqual(t, strings.Count(explore, "data-price-chance"), 3)

	playerFixture := newSlipFixture(t, 2)
	playerGame := addSecondGameAt(
		t,
		playerFixture,
		"401772001",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	seedPlayerPageRoster(t, playerFixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	addPlayerPropPair(t, playerFixture.store, playerGame.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)

	playerRec := httptest.NewRecorder()
	playerFixture.handler.ServeHTTP(playerRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/players/3139477", nil,
	))
	require.Equal(t, http.StatusOK, playerRec.Code, playerRec.Body.String())
	playerBody := html.UnescapeString(playerRec.Body.String())
	assert.Contains(t, playerBody, "data-price-chance")
	assert.Contains(t, playerBody, "data-chance-pill")
	assert.Contains(t, playerBody, "50%", "the paired prop shows its fair chance")
	assert.NotContains(t, playerBody, "Implied chance from odds")
}

func TestExportLinkListPairsLivePricesWithChances(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	rows := []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -150,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=ml-buf"),
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "MIA",
			Side:       "TEAM",
			Price:      130,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -105,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=over"),
			FetchedAt:  fetched,
		},
	}
	_, err := fixture.store.UpsertOdds(t.Context(), rows)
	require.NoError(t, err)

	addExportLeg(t, fixture, url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"selection":   {"BUF ML"},
		"odds":        {"-110"},
	})
	addExportLeg(t, fixture, url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"selection":   {"Over 47.5"},
		"odds":        {"-110"},
	})
	lockSlip(t, fixture)

	rec := getExport(t, fixture.handler, fixture.slip.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "data-price-chance")

	mlLeg := db.Leg{
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -150,
	}
	mlHit := analyzer.NewFairProbResolver(rows).HitChance(mlLeg)
	require.NotEmpty(t, mlHit.Percent)
	label := "chance"
	if !mlHit.NoVig {
		label = "implied"
	}
	assert.Contains(t, body, fmt.Sprintf("%s %s at -150", mlHit.Percent, label))
	assert.Contains(t, body, "51% implied at -105")
}

func TestHomeDraftCardPairsCombinedPriceWithChance(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	draftCardSlice := func(t *testing.T, fixture *slipFixture) string {
		t.Helper()
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/groups/%d/week", fixture.group.ID), nil,
		))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())
		start := strings.Index(body, "data-draft-card")
		require.Greater(t, start, -1)
		end := strings.Index(body[start:], "</article>")
		require.Greater(t, end, -1)
		return body[start : start+end]
	}

	t.Run("uses the loaded week odds for a fair combined chance", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
		rows := []db.Odds{
			{
				GameID: games[0].ID, Book: "pinnacle", MarketType: "ML",
				Team: "BUF", Side: "TEAM", Price: -180, FetchedAt: now,
			},
			{
				GameID: games[0].ID, Book: "pinnacle", MarketType: "ML",
				Team: "KC", Side: "TEAM", Price: 160, FetchedAt: now,
			},
		}
		_, err := fixture.store.UpsertOdds(t.Context(), rows)
		require.NoError(t, err)
		// A regular leg on the week page makes the handler load the week's odds.
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(games[0].ID),
			MarketType: "ML",
			Team:       new("KC"),
			Side:       new("TEAM"),
			Selection:  "KC ML",
			Odds:       160,
		})
		draft, err := fixture.store.FindOrCreateDraftSlip(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)
		draftLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     draft.ID,
			UserID:     fixture.user.ID,
			GameID:     new(games[0].ID),
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  "BUF ML",
			Odds:       -180,
		})
		require.NoError(t, err)

		hit := analyzer.NewFairProbResolver(rows).HitChance(draftLeg)
		require.True(t, hit.NoVig)
		card := draftCardSlice(t, fixture)
		assert.Contains(t, card, "data-price-chance")
		assert.Contains(t, card, fmt.Sprintf(`aria-label="%s chance at -180"`, hit.Percent))
		assert.NotContains(t, card, "implied")
	})

	t.Run("labels the combined chance implied without loaded odds", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
		draft, err := fixture.store.FindOrCreateDraftSlip(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     draft.ID,
			UserID:     fixture.user.ID,
			GameID:     new(games[0].ID),
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  "BUF ML",
			Odds:       -110,
		})
		require.NoError(t, err)

		card := draftCardSlice(t, fixture)
		assert.Contains(t, card, "data-price-chance")
		assert.Contains(t, card, "52% implied at -110")
	})
}
