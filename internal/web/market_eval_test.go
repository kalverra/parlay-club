package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/eval"
	webui "github.com/kalverra/parlay-club/internal/web"
	"github.com/kalverra/parlay-club/web"
)

type countingReportSource struct {
	inner eval.ReportSource
	mu    sync.Mutex
	calls int
}

func (s *countingReportSource) Load(
	ctx context.Context,
	currentKey string,
) (*eval.Snapshot, string, bool, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	return s.inner.Load(ctx, currentKey)
}

func (s *countingReportSource) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func newReportCacheForSnapshot(
	t *testing.T,
	snap *eval.Snapshot,
) (*eval.ReportCache, *countingReportSource) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "market-eval.json")
	payload, err := json.Marshal(eval.SnapshotPayload{
		Version:    eval.SnapshotVersion,
		ComputedAt: snap.ComputedAt,
		Report:     snap.Report,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, payload, 0o600))
	source := &countingReportSource{inner: eval.NewFileReportSource(path)}
	return eval.NewReportCache(source), source
}

func newMarketEvalHandler(t *testing.T, evalCache *eval.ReportCache) http.Handler {
	t.Helper()
	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "", "")
	require.NoError(t, err)
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	return webui.NewWithDeps(webui.Dependencies{
		Logger:     zerolog.Nop(),
		Renderer:   renderer,
		UserFrom:   func(context.Context) (db.User, bool) { return user, true },
		GroupsFrom: func(context.Context) []webui.GroupOption { return nil },
		Store:      store,
		EvalCache:  evalCache,
	})
}

func TestMarketEvalUnavailableAndEmptyStates(t *testing.T) {
	t.Parallel()

	t.Run("no snapshot renders unavailable card", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
		fixture.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "Market-Wide Eval")
		assert.Contains(t, body, "data-market-eval-unavailable")
		assert.Contains(t, body, "Market-wide report is not published yet")
		assert.Contains(t, body, "Reports are computed nightly from archived final games.")
		assert.NotContains(t, body, "data-market-eval-warming")
		assert.NotContains(t, body, "Snapshot is building in the background")
		assert.NotContains(t, body, `viewBox="0 0 320`)
	})

	t.Run("zero settled legs renders empty card", func(t *testing.T) {
		t.Parallel()

		evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
			Report: eval.Report{
				Coverage: eval.DataCoverage{TotalGames: 16, FinalGames: 0, SettledLegs: 0},
			},
			Version:    eval.SnapshotVersion,
			ComputedAt: time.Date(2026, 9, 10, 18, 0, 0, 0, time.UTC),
		})
		handler := newMarketEvalHandler(t, evalCache)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "data-market-eval-empty")
		assert.Contains(t, body, "No settled NFL market legs yet")
		assert.NotContains(t, body, `viewBox="0 0 320`)
	})
}

func TestMarketEvalPopulatedChartsAndWarmReads(t *testing.T) {
	t.Parallel()

	report := sampleMarketEvalReport()
	evalCache, source := newReportCacheForSnapshot(t, &eval.Snapshot{
		Report:     report,
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC),
	})
	handler := newMarketEvalHandler(t, evalCache)

	// First request loads the report into memory; second hits memory.
	for i := range 2 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
		handler.ServeHTTP(rec, req)

		require.Equalf(t, http.StatusOK, rec.Code, "attempt %d", i)
		body := rec.Body.String()

		assert.Contains(t, body, "Full-slate archived NFL markets")
		assert.Contains(t, body, "data-market-eval-coverage")
		assert.Contains(t, body, "Computed Nov 22, 2026 3:30 PM ET")
		assert.Contains(t, body, "refreshed nightly")
		assert.Contains(t, body, "Hit-chance calibration")
		assert.Contains(t, body, "Price tag efficiency")
		assert.Contains(t, body, "Parlay grade (A&ndash;F)")
		assert.Contains(t, body, "Overlapping legs across slips mean outcomes are not independent")
		assert.Contains(t, body, "Policy backtests")
		assert.Contains(t, body, "Construction linter lift")

		// Calibration SVG + family table
		assert.Contains(t, body, "<polyline")
		assert.Contains(t, body, `class="stroke-accent"`)
		assert.Contains(t, body, `class="fill-accent stroke-surface"`)
		assert.Contains(t, body, "Game Lines")
		assert.Contains(t, body, "Yardage &amp; Receptions")

		// Price tag & Parlay grade diverging SVG bars
		assert.Contains(t, body, `class="fill-positive"`)
		assert.Contains(t, body, `class="fill-danger"`)
		assert.Contains(t, body, "Good Price")
		assert.Contains(t, body, "Fair Price")
		assert.Contains(t, body, "Rip Off")
		assert.Contains(t, body, "data-price-chance")
		assert.Contains(t, body, "50% implied")
		assert.Contains(t, body, "-102")
		assert.Contains(t, body, "52% implied")
		assert.Contains(t, body, "56% implied")
		assert.Contains(t, body, "Parlay A")
		assert.Contains(t, body, "Parlay F")

		// Ticket calibration section
		assert.Contains(t, body, "Do whole tickets land as often as we say?")
		assert.Contains(
			t,
			body,
			"We built practice tickets from past games and checked how often they landed. Tickets across different games are the control: if both miss the same way, the legs were off, not the combination.",
		)
		assert.Contains(t, body, "4 weeks of one season. This checks our math. It is not a way to win.")
		assert.Contains(t, body, "data-ticket-calibration-table")
		assert.Contains(t, body, "data-ticket-buckets")
		assert.Contains(t, body, "By predicted chance")
		assert.Contains(t, body, "Too few to say")
		assert.Contains(t, body, "Same-game extra")
		assert.Contains(t, body, "Over 2–3 legs")
		assert.Contains(t, body, "Under 2–3 legs")
		assert.Contains(t, body, "Under 4–6 legs")
		assert.Contains(t, body, "10–20%")
		assert.Contains(t, body, "&#43;7.2%")
		assert.Contains(t, body, "&#43;0.2%")
		ticketChart := regexp.MustCompile(`(?s)<svg\b[^>]*data-ticket-calibration-chart[^>]*>.*?</svg>`).
			FindString(body)
		require.NotEmpty(t, ticketChart)
		assert.Contains(t, ticketChart, `class="fill-line-strong"`)
		assert.NotContains(t, ticketChart, "fill-positive")
		assert.NotContains(t, ticketChart, "fill-danger")

		// Phone-width negative Units P/L must use danger-ink without muted-ink overriding it.
		assert.NotContains(t, body, "text-ink-muted text-danger-ink")
		assert.NotContains(t, body, "text-ink-muted text-positive-ink")
		assert.Contains(t, body, `<p class="text-danger-ink">-4.50u</p>`)
		assert.Contains(t, body, `<p class="text-danger-ink">-3.00u</p>`)

		// Policy & linter rows
		assert.Contains(t, body, "2-Leg Good Price")
		assert.Contains(t, body, "2-leg Safe (Good Price)")
		assert.Contains(t, body, "5-leg Safe (Good Price)")
		assert.Contains(t, body, `data-policy="2-leg Safe (Good Price)"`)
		assert.Contains(t, body, "2 legs &middot; 0 slips &middot; Hit –")
		assert.Contains(t, body, "Core builds (2–3 legs)")
		assert.Contains(t, body, "Higher-leg group builds (4–6 legs)")
		assert.Contains(t, body, `data-policy-group="small"`)
		assert.Contains(t, body, `data-policy-group="large"`)
		assert.Contains(t, body, "Avg payout")
		// Phone cards keep payout, hold, and ROI readable without scrolling.
		assert.Contains(t, body, `data-policy="2-Leg Good Price"`)
		assert.Contains(t, body, "Payout 3.60x")
		assert.Contains(t, body, "Payout 18.40x")
		assert.Less(t, strings.Index(body, "Core builds"), strings.Index(body, "Higher-leg group builds"))
		assert.Less(t, strings.Index(body, "2-Leg Good Price"), strings.Index(body, "Higher-leg group builds"))
		assert.Greater(
			t,
			strings.Index(body, "5-leg Safe (Good Price)"),
			strings.Index(body, "Higher-leg group builds"),
		)
		assert.Contains(t, body, "Pass-catch stack")
		assert.Contains(t, body, "Favorite and the under")
		assert.Contains(t, body, "&#43;18.4%")
	}
	assert.Equal(t, 1, source.Calls(), "warm reads should be served from memory")
}

func TestMarketEvalTicketCalibrationSparseAndNoteCopy(t *testing.T) {
	t.Parallel()

	report := sampleMarketEvalReport()
	report.TicketCalibration = eval.TicketCalibration{
		WeeksEvaluated: 7,
		Rows: []eval.TicketCalibrationRow{
			{
				Lean:      "over",
				Size:      "2-3",
				Same:      eval.TicketGap{Tickets: 2, Games: 1, Won: 1, ExpectedPct: 25, ActualPct: 50, GapPct: 25},
				Cross:     eval.TicketGap{Tickets: 2, Games: 1, Won: 0, ExpectedPct: 25, ActualPct: 0, GapPct: -25},
				ExcessPct: 50,
				Enough:    false,
			},
			{
				Lean:   "mixed",
				Size:   "4-6",
				Enough: false,
			},
		},
	}
	evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
		Report:     report,
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC),
	})
	handler := newMarketEvalHandler(t, evalCache)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Do whole tickets land as often as we say?")
	assert.Contains(t, body, "7 weeks of one season. This checks our math. It is not a way to win.")
	assert.Contains(t, body, "Too few to say")
	assert.NotContains(t, body, "data-ticket-buckets")
	assert.Contains(t, body, `data-ticket-row="Over 2–3 legs"`)
	assert.Contains(t, body, `data-ticket-row="Mixed 4–6 legs"`)
	// Two sparse rows still draw the chart with two bars and no filled excess bars.
	ticketChart := regexp.MustCompile(`(?s)<svg\b[^>]*data-ticket-calibration-chart[^>]*>.*?</svg>`).FindString(body)
	require.NotEmpty(t, ticketChart)
	assert.Contains(t, ticketChart, "Over 2–3")
	assert.Contains(t, ticketChart, "Mixed 4–6")
	assert.NotContains(t, ticketChart, "<rect")
}

func TestMarketEvalBackLinkAndLegacyRedirects(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	t.Run("safe from parameter renders back link and forwards on docs nav", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval?from=/record", nil)
		fixture.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assertBackLink(t, body, "/record")
		assert.Contains(t, body, `href="/docs/grading?from=%2Frecord"`)
	})

	t.Run("unsafe from parameter is dropped", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/docs/market-eval?from=https://evil.example/phish",
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, "evil.example")
		assertBackLink(t, body, "/docs")
	})

	t.Run("legacy eval redirects remain 301 to /docs/grading", func(t *testing.T) {
		t.Parallel()

		for _, path := range []string{"/docs/evals", "/analyzer/results"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			fixture.handler.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusMovedPermanently, rec.Code)
			assert.Equal(t, "/docs/grading", rec.Header().Get("Location"))
		}
	})
}

func TestMarketEvalRequiresAuth(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	authHandlers := auth.NewHandlers(zerolog.Nop(), store, cookies, nil, nil, false)

	renderer, err := webui.NewRenderer(web.Templates, false)
	require.NoError(t, err)
	appHandler := webui.NewWithDeps(webui.Dependencies{
		Logger:     zerolog.Nop(),
		Renderer:   renderer,
		UserFrom:   auth.UserFrom,
		GroupsFrom: func(context.Context) []webui.GroupOption { return nil },
		Store:      store,
		EvalCache:  eval.NewReportCache(nil),
	})

	protected := authHandlers.RequireUser(appHandler)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
	protected.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
}

func TestMarketEvalSVGUsesSemanticThemeTokensAcrossThemes(t *testing.T) {
	t.Parallel()

	evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
		Report:     sampleMarketEvalReport(),
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC),
	})
	handler := newMarketEvalHandler(t, evalCache)

	svgBlockRe := regexp.MustCompile(`(?s)<svg\b[^>]*viewBox="0 0 320[^"]*"[^>]*>.*?</svg>`)
	hexColorRe := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)

	for _, theme := range []webui.ThemeID{webui.ThemePaperTurf, webui.ThemeRedZone, webui.ThemeAlmanac} {
		t.Run(string(theme), func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval", nil)
			req.AddCookie(&http.Cookie{
				Name:     webui.ThemeCookie,
				Value:    string(theme),
				Secure:   true,
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			})
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			assert.Contains(t, body, `data-theme="`+string(theme)+`"`)

			svgs := svgBlockRe.FindAllString(body, -1)
			require.Len(t, svgs, 4, "expected 4 inline SVGs (calibration, tickets, price tags, parlay grades)")
			for _, svg := range svgs {
				assert.NotRegexp(t, hexColorRe, svg, "SVG must use semantic theme tokens, not hardcoded hex colors")
			}
		})
	}
}

func sampleMarketEvalReport() eval.Report {
	return eval.Report{
		Coverage: eval.DataCoverage{
			TotalGames:  32,
			FinalGames:  32,
			SettledLegs: 240,
			WonLegs:     124,
			LostLegs:    116,
		},
		OverallCalibration: eval.CalibrationSummary{
			N:                   240,
			ExpectedHitPct:      52.0,
			ActualHitPct:        51.7,
			CalibrationErrorPct: -0.3,
			BrierScore:          0.2381,
			Bands: []eval.CalibrationBucket{
				{
					Label:               "0-25%",
					MinProb:             0,
					MaxProb:             25,
					N:                   30,
					ExpectedHitPct:      18.5,
					ActualHitPct:        16.7,
					CalibrationErrorPct: -1.8,
					BrierScore:          0.1400,
				},
				{
					Label:               "25-50%",
					MinProb:             25,
					MaxProb:             50,
					N:                   80,
					ExpectedHitPct:      41.2,
					ActualHitPct:        42.5,
					CalibrationErrorPct: 1.3,
					BrierScore:          0.2410,
				},
				{
					Label:               "50-75%",
					MinProb:             50,
					MaxProb:             75,
					N:                   100,
					ExpectedHitPct:      61.0,
					ActualHitPct:        60.0,
					CalibrationErrorPct: -1.0,
					BrierScore:          0.2390,
				},
				{
					Label:               "75-100%",
					MinProb:             75,
					MaxProb:             100,
					N:                   30,
					ExpectedHitPct:      84.0,
					ActualHitPct:        83.3,
					CalibrationErrorPct: -0.7,
					BrierScore:          0.1380,
				},
			},
		},
		FamilyCalibrations: []eval.FamilyCalibration{
			{
				Family: eval.FamilyGameLines,
				Summary: eval.CalibrationSummary{
					N: 120, ExpectedHitPct: 53.0, ActualHitPct: 52.5, CalibrationErrorPct: -0.5, BrierScore: 0.2412,
				},
			},
			{
				Family: eval.FamilyYardageReceptions,
				Summary: eval.CalibrationSummary{
					N: 120, ExpectedHitPct: 51.0, ActualHitPct: 50.8, CalibrationErrorPct: -0.2, BrierScore: 0.2350,
				},
			},
		},
		PriceTagEfficiency: []eval.PriceTagEfficiencyRow{
			{
				Tag:         analyzer.PriceTagGood,
				DecidedLegs: 90,
				WonLegs:     50,
				LostLegs:    40,
				HitPct:      55.6,
				AvgHoldPct:  3.12,
				HoldSamples: 90,
				UnitsPL:     6.45,
				ROIPct:      7.2,
				AvgOdds:     -102,
			},
			{
				Tag:         analyzer.PriceTagFair,
				DecidedLegs: 100,
				WonLegs:     50,
				LostLegs:    50,
				HitPct:      50.0,
				AvgHoldPct:  4.55,
				HoldSamples: 100,
				UnitsPL:     -4.50,
				ROIPct:      -4.5,
				AvgOdds:     -110,
			},
			{
				Tag:         analyzer.PriceTagRipOff,
				DecidedLegs: 50,
				WonLegs:     24,
				LostLegs:    26,
				HitPct:      48.0,
				AvgHoldPct:  7.40,
				HoldSamples: 50,
				UnitsPL:     -6.10,
				ROIPct:      -12.2,
				AvgOdds:     -125,
			},
		},
		LinterCorrelations: []eval.LinterCorrelationRow{
			{
				Code:              "pass_catch_stack",
				Severity:          "green",
				Pairs:             42,
				JointHits:         19,
				EmpiricalJointPct: 45.2,
				ExpectedJointPct:  26.8,
				LiftPct:           18.4,
			},
			{
				Code:              "fav_spread_under",
				Severity:          "red",
				Pairs:             35,
				JointHits:         7,
				EmpiricalJointPct: 20.0,
				ExpectedJointPct:  25.4,
				LiftPct:           -5.4,
			},
		},
		PolicyBacktests: []eval.PolicyBacktestRow{
			{
				Policy:   "2leg_safe",
				Label:    "2-leg Safe (Good Price)",
				LegCount: 2,
			},
			{
				Policy:           "good_2leg",
				Label:            "2-Leg Good Price",
				LegCount:         2,
				Slips:            16,
				WonSlips:         5,
				LostSlips:        11,
				HitPct:           31.3,
				AvgPayoutDecimal: 3.60,
				AvgTicketHoldPct: 6.10,
				HoldSamples:      16,
				UnitsPL:          2.00,
				ROIPct:           12.5,
			},
			{
				Policy:           "5leg_safe",
				Label:            "5-leg Safe (Good Price)",
				LegCount:         5,
				Slips:            8,
				WonSlips:         1,
				LostSlips:        7,
				HitPct:           12.5,
				AvgPayoutDecimal: 18.40,
				AvgTicketHoldPct: 9.30,
				HoldSamples:      8,
				UnitsPL:          -2.50,
				ROIPct:           -31.3,
			},
		},
		ParlayGrades: eval.ParlayGradeSummary{
			WeeksEvaluated: 4,
			UniqueGames:    32,
			SampledSlips:   500,
			Rows: []eval.ParlayGradeRow{
				{
					Grade:            "A",
					Slips:            60,
					WonSlips:         18,
					LostSlips:        42,
					HitPct:           30.0,
					AvgPayoutDecimal: 3.70,
					AvgTicketHoldPct: 5.80,
					HoldSamples:      60,
					UnitsPL:          6.60,
					ROIPct:           11.0,
				},
				{
					Grade:            "B",
					Slips:            120,
					WonSlips:         26,
					LostSlips:        94,
					HitPct:           21.7,
					AvgPayoutDecimal: 4.50,
					AvgTicketHoldPct: 7.20,
					HoldSamples:      120,
					UnitsPL:          -3.00,
					ROIPct:           -2.5,
				},
				{
					Grade:            "C",
					Slips:            150,
					WonSlips:         24,
					LostSlips:        126,
					HitPct:           16.0,
					AvgPayoutDecimal: 5.40,
					AvgTicketHoldPct: 9.10,
					HoldSamples:      150,
					UnitsPL:          -20.40,
					ROIPct:           -13.6,
				},
				{
					Grade:            "D",
					Slips:            100,
					WonSlips:         11,
					LostSlips:        89,
					HitPct:           11.0,
					AvgPayoutDecimal: 6.80,
					AvgTicketHoldPct: 11.40,
					HoldSamples:      100,
					UnitsPL:          -25.20,
					ROIPct:           -25.2,
				},
				{
					Grade:            "F",
					Slips:            70,
					WonSlips:         4,
					LostSlips:        66,
					HitPct:           5.7,
					AvgPayoutDecimal: 9.50,
					AvgTicketHoldPct: 14.80,
					HoldSamples:      70,
					UnitsPL:          -32.00,
					ROIPct:           -45.7,
				},
			},
		},
		TicketCalibration: eval.TicketCalibration{
			WeeksEvaluated: 4,
			Rows: []eval.TicketCalibrationRow{
				sampleTicketRow(
					"over", "2-3",
					sampleTicketGap(480, 32, 250, 50.0, 52.1, 2.1, 0.8, 3.4, true),
					sampleTicketGap(960, 36, 500, 50.0, 52.1, 2.1, 1.0, 3.2, true),
					0.0, -1.7, 1.7, true,
				),
				sampleTicketRow(
					"over", "4-6",
					sampleTicketGap(4, 2, 1, 12.0, 25.0, 13.0, 0, 0, false),
					sampleTicketGap(4, 2, 0, 12.0, 0.0, -12.0, 0, 0, false),
					25.0, 0, 0, false,
				),
				sampleTicketRow(
					"under", "2-3",
					sampleTicketGap(500, 32, 286, 50.0, 57.2, 7.2, 3.6, 10.8, true),
					sampleTicketGap(980, 36, 559, 50.0, 57.0, 7.0, 2.3, 11.8, true),
					0.2, -2.6, 3.0, true,
				),
				sampleTicketRow(
					"under", "4-6",
					sampleTicketGap(4, 2, 0, 12.0, 0.0, -12.0, 0, 0, false),
					sampleTicketGap(4, 2, 1, 12.0, 25.0, 13.0, 0, 0, false),
					-25.0, 0, 0, false,
				),
				sampleTicketRow("mixed", "2-3", eval.TicketGap{}, eval.TicketGap{}, 0, 0, 0, false),
				sampleTicketRow("mixed", "4-6", eval.TicketGap{}, eval.TicketGap{}, 0, 0, 0, false),
			},
			Buckets: []eval.TicketChanceBucket{
				{
					Lean:  "under",
					Scope: "same",
					Label: "10–20%",
					Gap:   sampleTicketGap(120, 24, 17, 15.0, 14.2, -0.8, -2.0, 0.4, true),
				},
				{
					Lean:  "under",
					Scope: "cross",
					Label: "10–20%",
					Gap:   sampleTicketGap(200, 30, 30, 15.0, 15.0, 0.0, -1.5, 1.5, true),
				},
				{
					Lean:  "over",
					Scope: "same",
					Label: "0–5%",
					Gap:   sampleTicketGap(3, 2, 0, 4.0, 0.0, -4.0, 0, 0, false),
				},
			},
		},
	}
}

func sampleTicketRow(
	lean, size string,
	same, cross eval.TicketGap,
	excess, excessLow, excessHigh float64,
	enough bool,
) eval.TicketCalibrationRow {
	return eval.TicketCalibrationRow{
		Lean:       lean,
		Size:       size,
		Same:       same,
		Cross:      cross,
		ExcessPct:  excess,
		ExcessLow:  excessLow,
		ExcessHigh: excessHigh,
		Enough:     enough,
	}
}

func sampleTicketGap(
	tickets, games, won int,
	expected, actual, gap, low, high float64,
	enough bool,
) eval.TicketGap {
	return eval.TicketGap{
		Tickets:     tickets,
		Games:       games,
		Won:         won,
		ExpectedPct: expected,
		ActualPct:   actual,
		GapPct:      gap,
		LowPct:      low,
		HighPct:     high,
		Enough:      enough,
	}
}

func TestMarketEvalCrossPageLinksAndBackRoundTrips(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	for _, tc := range []struct {
		sourcePath string
		wantHref   string
	}{
		{sourcePath: "/me", wantHref: "/docs/market-eval?from=/me"},
		{sourcePath: "/docs/grading", wantHref: "/docs/market-eval?from=/docs/grading"},
	} {
		t.Run("link from "+tc.sourcePath, func(t *testing.T) {
			t.Parallel()

			srcRec := httptest.NewRecorder()
			srcReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.sourcePath, nil)
			fixture.handler.ServeHTTP(srcRec, srcReq)
			require.Equal(t, http.StatusOK, srcRec.Code)
			srcBody := srcRec.Body.String()
			assert.Contains(t, srcBody, `href="`+tc.wantHref+`"`)
			assert.Contains(t, srcBody, "See how the math held up across the NFL")

			evalRec := httptest.NewRecorder()
			evalReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.wantHref, nil)
			fixture.handler.ServeHTTP(evalRec, evalReq)
			require.Equal(t, http.StatusOK, evalRec.Code)
			evalBody := evalRec.Body.String()
			assertBackLink(t, evalBody, tc.sourcePath)
		})
	}

	t.Run("round trip from /record", func(t *testing.T) {
		t.Parallel()

		evalRec := httptest.NewRecorder()
		evalReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/market-eval?from=/record", nil)
		fixture.handler.ServeHTTP(evalRec, evalReq)
		require.Equal(t, http.StatusOK, evalRec.Code)
		evalBody := evalRec.Body.String()
		assertBackLink(t, evalBody, "/record")

		backRec := httptest.NewRecorder()
		backReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record", nil)
		fixture.handler.ServeHTTP(backRec, backReq)
		require.Equal(t, http.StatusOK, backRec.Code)
	})
}
