package web_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval"
)

func TestMarketEvalPromisingSectionAndSparseGuard(t *testing.T) {
	t.Parallel()

	report := sampleMarketEvalReport()
	report.Promising = eval.PromisingSummary{
		MinSamples: 50,
		MinGames:   15,
		Tiers: []eval.PromisingBucketRow{
			{
				Key: "none", Label: "0 cues (baseline)", N: 200, Games: 40,
				ExpectedHitPct: 50, ActualHitPct: 49.5, HitEdgePct: -0.5, Enough: true,
			},
			{
				Key: "1", Label: "1 cue", N: 120, Games: 30,
				ExpectedHitPct: 50, ActualHitPct: 50.8, HitEdgePct: 0.8, Enough: true,
			},
			{
				Key: "2", Label: "2 cues agree", N: 80, Games: 25,
				ExpectedHitPct: 50, ActualHitPct: 53.8, HitEdgePct: 3.8, Enough: true,
			},
			{
				Key: "3+", Label: "3+ cues agree", N: 18, Games: 10,
				ExpectedHitPct: 50, ActualHitPct: 61.1, HitEdgePct: 11.1, Enough: false,
			},
		},
		Cues: []eval.PromisingBucketRow{
			{
				Key: "last_five", Label: "Last 5", N: 90, Games: 28,
				ExpectedHitPct: 50, ActualHitPct: 52.2, HitEdgePct: 2.2, Enough: true,
			},
			{
				Key: "usage", Label: "Usage", N: 60, Games: 20,
				ExpectedHitPct: 50, ActualHitPct: 55.0, HitEdgePct: 5.0, Enough: true,
			},
			{
				Key: "defense", Label: "Defense", N: 70, Games: 22,
				ExpectedHitPct: 50, ActualHitPct: 51.4, HitEdgePct: 1.4, Enough: true,
			},
			{
				Key: "vacated", Label: "Teammate out", N: 14, Games: 8,
				ExpectedHitPct: 50, ActualHitPct: 57.1, HitEdgePct: 7.1, Enough: false,
			},
		},
	}

	evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
		Report:     report,
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	})
	handler := newMarketEvalHandler(t, evalCache)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `id="promising"`)
	assert.Contains(t, body, "Promising Picks")
	assert.Contains(t, body, "Small samples lie")
	assert.Contains(t, body, "2 cues agree")
	assert.Contains(t, body, "Too few legs yet (n=18)")
	assert.Contains(t, body, "Too few legs yet (n=14)")
	assert.Contains(t, body, "Usage")
	assert.Contains(t, body, "Last 5")
	assert.Contains(t, body, "Defense")
	assert.Contains(t, body, "Teammate out")
}

func TestMarketEvalPromisingStoriesExplainersAndCueGroups(t *testing.T) {
	t.Parallel()

	report := sampleMarketEvalReport()
	report.Promising = eval.PromisingSummary{
		MinSamples: 50,
		MinGames:   15,
		Tiers: []eval.PromisingBucketRow{
			{
				Key: "2", Label: "2 cues agree", N: 120, Games: 30, LegsPerGame: 4.0,
				ExpectedHitPct: 50.0, ActualHitPct: 53.3, HitEdgePct: 3.3,
				HitEdgeLowPct: -1.2, HitEdgeHighPct: 7.8, ROIPct: 1.8, Enough: true,
			},
		},
		Stories: []eval.PromisingBucketRow{
			{
				Key: "bounce_back", Label: "Bounce-back", N: 100, Games: 25, LegsPerGame: 4.0,
				ExpectedHitPct: 49.0, ActualHitPct: 53.0, HitEdgePct: 4.0,
				HitEdgeLowPct: -2.0, HitEdgeHighPct: 10.0, ROIPct: 1.3, Enough: true,
			},
			{
				Key: "due_volume", Label: "Due for volume", N: 60, Games: 20, LegsPerGame: 3.0,
				ExpectedHitPct: 50.0, ActualHitPct: 55.0, HitEdgePct: 5.0,
				HitEdgeLowPct: -4.0, HitEdgeHighPct: 14.0, ROIPct: 2.6, Enough: true,
			},
			{
				Key: "next_man_up", Label: "Next man up", N: 0, Games: 0, Enough: false,
			},
			{
				Key: "red_zone", Label: "Red-zone role", N: 0, Games: 0, Enough: false,
			},
			{
				Key: "env_funnel", Label: "Game script", N: 0, Games: 0, Enough: false,
			},
		},
		Cues: []eval.PromisingBucketRow{
			{
				Key: "usage", Label: "Usage", N: 90, Games: 25, LegsPerGame: 3.6,
				ExpectedHitPct: 48.0, ActualHitPct: 51.0, HitEdgePct: 3.0,
				HitEdgeLowPct: -1.5, HitEdgeHighPct: 7.5, ROIPct: -2.0, Enough: true,
			},
			{
				Key: "defense", Label: "Defense", N: 100, Games: 30, LegsPerGame: 3.3,
				ExpectedHitPct: 50.0, ActualHitPct: 52.5, HitEdgePct: 2.5,
				HitEdgeLowPct: -0.8, HitEdgeHighPct: 5.8, ROIPct: -0.9, Enough: true,
			},
			{
				Key: "vacated", Label: "Teammate out", N: 0, Games: 0, Enough: false,
			},
			{
				Key: "red_zone", Label: "Red zone", N: 0, Games: 0, Enough: false,
			},
			{
				Key: "last_five", Label: "Last 5", N: 150, Games: 30, LegsPerGame: 5.0,
				ExpectedHitPct: 51.0, ActualHitPct: 49.5, HitEdgePct: -1.5,
				HitEdgeLowPct: -3.9, HitEdgeHighPct: 0.9, ROIPct: -8.9, Enough: true,
			},
			{
				Key: "game_env", Label: "Game script", N: 120, Games: 28, LegsPerGame: 4.3,
				ExpectedHitPct: 46.0, ActualHitPct: 41.2, HitEdgePct: -4.8,
				HitEdgeLowPct: -7.9, HitEdgeHighPct: -1.7, ROIPct: -16.2, Enough: true,
			},
			{
				Key: "separation", Label: "Separation", N: 80, Games: 22, LegsPerGame: 3.6,
				ExpectedHitPct: 50.0, ActualHitPct: 50.5, HitEdgePct: 0.5,
				HitEdgeLowPct: -7.0, HitEdgeHighPct: 8.0, ROIPct: -5.1, Enough: true,
			},
			{
				Key: "revenge", Label: "Revenge", N: 0, Games: 0, Enough: false,
			},
		},
	}

	evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
		Report:     report,
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	})
	handler := newMarketEvalHandler(t, evalCache)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Visual guide & legend.
	assert.Contains(t, body, "How a pick qualifies")
	assert.Contains(t, body, "Actual hit %")
	assert.Contains(t, body, "Vegas expected %")

	// Story categories with plain-English explainers & stats.
	assert.Contains(t, body, `data-promising-eval-story="bounce_back"`)
	assert.Contains(t, body, `data-promising-eval-story="due_volume"`)
	assert.Contains(t, body, "Bounce-back")
	assert.Contains(t, body, "Due for volume")
	assert.Contains(t, body, "4.0/game")
	assert.Contains(t, html.UnescapeString(body), "[-2.0%, +10.0%]")

	// Qualifying vs context-only cue groups.
	assert.Contains(t, body, "Qualifying cues")
	assert.Contains(t, body, "Context &amp; flavor cues")
	assert.Contains(t, body, `data-promising-eval-cue="separation"`)
	assert.Contains(t, body, `data-promising-eval-cue="revenge"`)
	assert.Contains(t, body, "Not counted toward the gate")
}
