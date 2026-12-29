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
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func recordHighlightCard(t *testing.T, body, marker string) string {
	t.Helper()
	start := strings.Index(body, marker)
	require.NotEqual(t, -1, start, "missing %s", marker)
	end := strings.Index(body[start:], "</a>")
	require.NotEqual(t, -1, end, "missing card end after %s", marker)
	return body[start : start+end]
}

func seedRecordChanceGame(t *testing.T, f *slipFixture, week db.Week) (string, time.Time) {
	t.Helper()
	ctx := t.Context()
	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	gameID := "g-rec-price-chance"
	_, err := f.store.UpsertGame(ctx, db.Game{
		ID:       gameID,
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  kickoff,
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)
	linesBody := `[
		{
			"id": "g-rec-price-chance",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "h2h",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110},
							{"name": "Miami Dolphins", "price": -110}
						]
					}]
				}
			]
		}
	]`
	require.NoError(t, f.store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(linesBody),
	}))
	_, err = f.store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      150,
			FetchedAt:  kickoff.Add(-time.Hour),
		},
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "MIA",
			Side:       "TEAM",
			Price:      -120,
			FetchedAt:  kickoff.Add(-time.Hour),
		},
	})
	require.NoError(t, err)
	return gameID, kickoff
}

func TestRecordBookCarriesReplayedChanceAfterPruneAndFallsBackWhenCold(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	gameID, _ := seedRecordChanceGame(t, f, week)

	seedWebGradedSlip(t, f, week.ID, "Win +150", parlay.Won, []db.Leg{{
		UserID:     f.user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       150,
		Result:     parlay.Won,
	}})
	seedWebGradedSlip(t, f, week.ID, "Loss -120", parlay.Lost, []db.Leg{{
		UserID:     f.user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Team:       new("MIA"),
		Side:       new("TEAM"),
		Selection:  "MIA ML",
		Odds:       -120,
		Result:     parlay.Lost,
	}})

	// Warm replay grades while odds still exist, then prune the settled week's
	// stored odds. The Record Book keeps the replayed fair chance.
	f.warmRecordGrades(t, 2025)
	nextWeek, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)
	pruned, err := f.store.PruneSettledWeeks(ctx, nextWeek.ID)
	require.NoError(t, err)
	require.True(t, pruned)
	odds, err := f.store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	assert.Empty(t, odds, "settled week odds must be pruned")

	get := func(path string) string {
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, path)
		return html.UnescapeString(rec.Body.String())
	}

	groupBody := get("/record?season=2025")
	assert.Contains(t, groupBody, `data-price-chance`)
	bestCard := recordHighlightCard(t, groupBody, `data-record-highlight="best-bet"`)
	assert.Contains(t, bestCard, "50% pre-game")
	assert.Contains(t, bestCard, "+150")
	assert.NotContains(t, bestCard, "implied")
	worstCard := recordHighlightCard(t, groupBody, `data-record-highlight="worst-beat"`)
	assert.Contains(t, worstCard, "50% pre-game")
	assert.Contains(t, worstCard, "-120")
	assert.NotContains(t, worstCard, "implied")
	assert.Contains(t, groupBody, "46% implied")
	assert.Contains(t, groupBody, "+117")

	memberPath := fmt.Sprintf("/record/members/%d?season=2025", f.user.ID)
	memberBody := get(memberPath)
	memberBest := recordHighlightCard(t, memberBody, `data-record-highlight="best-bets"`)
	assert.Contains(t, memberBest, "50% pre-game")
	assert.Contains(t, memberBest, "+150")
	memberWorstBeat := recordHighlightCard(t, memberBody, `data-record-highlight="worst-beats"`)
	assert.Contains(t, memberWorstBeat, "50% pre-game")
	assert.Contains(t, memberWorstBeat, "-120")
	assert.Contains(t, memberBody, "46% implied")
	assert.Contains(t, memberBody, "+117")

	historyBody := html.UnescapeString(
		getRecordPart(t, f, fmt.Sprintf("/record/members/%d/parts/history?season=2025", f.user.ID)).Body.String(),
	)
	assert.Contains(t, historyBody, "50% pre-game")
	assert.Contains(t, historyBody, "+150")
	assert.Contains(t, historyBody, "-120")
	assert.NotContains(t, historyBody, "implied")

	// Cold replay cache: the main page never waits for a replay and falls back
	// to the stored price's implied chance, honestly labeled.
	f.replayCache.InvalidateAll()
	coldBody := get("/record?season=2025")
	_, cached := f.replayCache.GetCached(f.group.ID, 2025)
	assert.False(t, cached, "Record Book main page must not replay a cold cache")
	coldBest := recordHighlightCard(t, coldBody, `data-record-highlight="best-bet"`)
	assert.Contains(t, coldBest, "40% implied pre-game")
	assert.Contains(t, coldBest, "+150")
	assert.NotContains(t, coldBest, "50%")
	coldWorst := recordHighlightCard(t, coldBody, `data-record-highlight="worst-beat"`)
	assert.Contains(t, coldWorst, "55% implied pre-game")
	assert.Contains(t, coldWorst, "-120")

	coldMember := get(memberPath)
	coldMemberBest := recordHighlightCard(t, coldMember, `data-record-highlight="best-bets"`)
	assert.Contains(t, coldMemberBest, "40% implied pre-game")
	assert.Contains(t, coldMemberBest, "+150")
	_, cached = f.replayCache.GetCached(f.group.ID, 2025)
	assert.False(t, cached, "member main page must not replay a cold cache")

	// The lazy history part does replay the archived odds and restores the fair
	// chance even after the settled week's odds rows were pruned.
	replayedHistory := html.UnescapeString(
		getRecordPart(t, f, fmt.Sprintf("/record/members/%d/parts/history?season=2025", f.user.ID)).Body.String(),
	)
	assert.Contains(t, replayedHistory, "50% pre-game")
	assert.Contains(t, replayedHistory, "+150")
	_, cached = f.replayCache.GetCached(f.group.ID, 2025)
	assert.True(t, cached)
}

func TestRecordBookVersusHistoryPairsPricesWithChances(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	slip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		week.ID,
		nil,
		"Versus History",
		db.SlateScopeSundayMain,
		2,
		[]int64{f.user.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone},
		},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		selection string
		odds      int
		result    parlay.Result
	}{
		{"BUF ML", 150, parlay.Won},
		{"MIA ML", -120, parlay.Lost},
	} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: f.user.ID, MarketType: "ML",
			Selection: spec.selection, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.result, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))

	body := html.UnescapeString(
		getRecordPart(
			t,
			f,
			fmt.Sprintf("/record/members/%d/parts/history?mode=versus&season=2025", f.user.ID),
		).Body.String(),
	)
	assert.Contains(t, body, `data-versus-history`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, "40% implied pre-game")
	assert.Contains(t, body, "+150")
	assert.Contains(t, body, "55% implied pre-game")
	assert.Contains(t, body, "-120")
	assert.Contains(t, body, "22% implied pre-game")
	assert.Contains(t, body, "+358")
	assert.Contains(t, body, "Hit +150")
	_, cached := f.replayCache.GetCached(f.group.ID, 2025)
	assert.False(t, cached, "Versus history must not wait for a cold replay")
}
