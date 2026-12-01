package replay

import (
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/modelv2"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func testBundleWithCalWeeks(t *testing.T, calWeeks []string) *modelv2.ArtifactBundle {
	t.Helper()
	base, err := modelv2.LoadEmbedded()
	require.NoError(t, err)
	cloned := *base
	cloned.CalWeeks = append([]string(nil), calWeeks...)
	cloned.PropModels = maps.Clone(base.PropModels)
	return &cloned
}

func makeGateTestDataset(weekNum, count int) ReplayDataset {
	const season = 2026
	line := 215.5
	game := analyzer.Game{
		ID:     "g1",
		Home:   "MIA",
		Away:   "BUF",
		Indoor: true,
		MarketScript: analyzer.MarketScript{
			HasSpread:        true,
			HomeSpread:       3.5,
			HasTotal:         true,
			GameTotal:        49.5,
			HomeImpliedTotal: 23.0,
			AwayImpliedTotal: 26.5,
		},
		HomeEPA: &analyzer.TeamDefenseProfile{
			PlaysPerGame:      62.0,
			PassRate:          0.58,
			DefPassEPAAllowed: 0.10,
			DefRushEPAAllowed: -0.02,
		},
		AwayEPA: &analyzer.TeamDefenseProfile{
			PlaysPerGame:      64.0,
			PassRate:          0.60,
			DefPassEPAAllowed: 0.05,
			DefRushEPAAllowed: -0.04,
		},
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{
				MarketType: "PASS_YDS",
				Team:       "BUF",
				PlayerName: "josh allen",
				Side:       "OVER",
			}: {
				Line:          &line,
				FairProb:      0.50,
				PowerFairProb: 0.50,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}

	stats := map[string]analyzer.PlayerStats{
		"allen-1": {
			Position: "QB",
			Role:     analyzer.RoleQB,
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 8,
				OffensePct:  1.0,
				PassAtt:     36.0,
				PassYds:     285.0,
				PassTDs:     2.2,
				ExpPassYds:  275.0,
				ExpPassTDs:  2.0,
				TotalEPA:    10.5,
				CPOE:        4.2,
				Carries:     6.5,
				RushYds:     38.0,
				RZOpps:      2.0,
			},
		},
	}

	legs := make([]ReplayedLeg, 0, count)
	for i := range count {
		res := parlay.Won
		if i%3 == 0 {
			res = parlay.Lost
		}
		legs = append(legs, ReplayedLeg{
			Leg: analyzer.Leg{
				ID:         int64(i + 1),
				GameID:     "g1",
				Market:     "PASS_YDS",
				Team:       "BUF",
				PlayerID:   "allen-1",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       &line,
				Odds:       105,
			},
			Result:      res,
			DecimalOdds: 2.05,
		})
	}

	return ReplayDataset{
		DataSource: "archive",
		Books:      []string{"draftkings", "fanduel", "pinnacle"},
		Coverage: DataCoverage{
			TotalLegs: len(legs),
			WithOdds:  len(legs),
			WithSharp: len(legs),
		},
		Weeks: []ReplayedWeek{
			{
				Season:     season,
				WeekNum:    weekNum,
				WeekType:   "REG",
				Games:      map[string]analyzer.Game{"g1": game},
				Stats:      stats,
				MarketLegs: legs,
			},
		},
	}
}

func TestEvaluateGates_RefusesEmptyAndOverlappingWeeks(t *testing.T) {
	t.Parallel()

	bundle := testBundleWithCalWeeks(t, []string{"2026-REG-8", "2026-REG-9"})
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	t.Run("empty week range", func(t *testing.T) {
		t.Parallel()
		_, err := EvaluateGates(ReplayDataset{DataSource: "archive"}, bundle, now)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "empty")
	})

	t.Run("overlapping cal_weeks", func(t *testing.T) {
		t.Parallel()
		ds := makeGateTestDataset(9, 10)
		_, err := EvaluateGates(ds, bundle, now)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "strictly after cal_weeks")
	})

	t.Run("preceding cal_weeks", func(t *testing.T) {
		t.Parallel()
		ds := makeGateTestDataset(7, 10)
		_, err := EvaluateGates(ds, bundle, now)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "strictly after cal_weeks")
	})

	t.Run("per-market cal_weeks overlap", func(t *testing.T) {
		t.Parallel()
		b := testBundleWithCalWeeks(t, nil)
		pm := b.PropModels["PASS_YDS"]
		pm.Provenance = &modelv2.Provenance{
			DataSource: "archive",
			CalWeeks:   []string{"2026-REG-10"},
		}
		b.PropModels["PASS_YDS"] = pm

		ds := makeGateTestDataset(10, 10)
		_, err := EvaluateGates(ds, b, now)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "strictly after cal_weeks")
	})
}

func TestEvaluateGates_Under250SamplesWritesPassedFalse(t *testing.T) {
	t.Parallel()

	bundle := testBundleWithCalWeeks(t, []string{"2026-REG-8", "2026-REG-9"})
	ds := makeGateTestDataset(10, 40)
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	gf, err := EvaluateGates(ds, bundle, now)
	require.NoError(t, err)
	require.NotNil(t, gf)
	assert.Equal(t, bundle.SHA256, gf.ArtifactSHA256)
	assert.Equal(t, "2026-11-15T12:00:00Z", gf.GeneratedAt)

	mg, ok := gf.Markets["PASS_YDS"]
	require.True(t, ok, "PASS_YDS market gate should be emitted")
	assert.False(t, mg.Passed, "under-250 samples must write Passed=false")
	assert.Equal(t, "archive", mg.Provenance.DataSource)
	assert.Equal(t, 40, mg.Provenance.Samples)
	assert.Equal(t, []string{"2026-REG-10"}, mg.Provenance.Weeks)
	assert.Equal(t, []string{"draftkings", "fanduel", "pinnacle"}, mg.Provenance.Books)
	assert.Equal(t, []string{"2026-REG-8", "2026-REG-9"}, mg.Provenance.CalWeeks)
	assert.NoError(t, modelv2.ValidateGateProvenance(gf, bundle.SHA256))
}

func TestSuiteReportProvenance(t *testing.T) {
	t.Parallel()

	ds := makeGateTestDataset(10, 12)
	suite := EvaluateAllEngines(ds, analyzer.BuiltInEngines())

	assert.Equal(t, "archive", suite.Provenance.DataSource)
	assert.Equal(t, 12, suite.Provenance.Samples)
	assert.Equal(t, []string{"2026-REG-10"}, suite.Provenance.Weeks)
	assert.Equal(t, []string{"draftkings", "fanduel", "pinnacle"}, suite.Provenance.Books)

	require.NotEmpty(t, suite.Reports)
	rep := suite.Reports[0]
	assert.Equal(t, "archive", rep.Provenance.DataSource)
	assert.Equal(t, 12, rep.Provenance.Samples)
	assert.Equal(t, []string{"2026-REG-10"}, rep.Provenance.Weeks)
	assert.Equal(t, []string{"draftkings", "fanduel", "pinnacle"}, rep.Provenance.Books)
	assert.Equal(t, "archive", rep.Calibration.Provenance.DataSource)
	assert.Equal(t, "archive", rep.MarketExplanation.Provenance.DataSource)
	assert.Equal(t, rep.MarketExplanation.SampleCount, rep.MarketExplanation.Provenance.Samples)
	assert.Equal(t, "archive", rep.MarketBeating.Provenance.DataSource)
	assert.Equal(t, rep.MarketBeating.SampleCount, rep.MarketBeating.Provenance.Samples)
}
