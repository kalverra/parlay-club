package web_test

import (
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
