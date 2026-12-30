package record_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

func convictionBet(
	id int64,
	weekNum int,
	result parlay.Result,
	est, vegas *int,
	tier, tags string,
) record.MemberBet {
	return record.MemberBet{
		Week: db.Week{
			Season:     2025,
			SeasonType: nflverse.SeasonTypeRegular,
			WeekNum:    weekNum,
		},
		Slip: db.Slip{
			ID:        id,
			CreatedAt: time.Date(2025, 9, 1+weekNum, 17, 0, 0, 0, time.UTC),
		},
		Leg: db.Leg{
			ID:             id,
			SlipID:         id,
			Result:         result,
			EstHitPct:      est,
			VegasHitPct:    vegas,
			ConvictionTier: tier,
			ReasonTags:     tags,
		},
	}
}

func calibrationInput(bets ...record.MemberBet) record.ConvictionInput {
	return record.ConvictionInput{
		Mode:     "parlays",
		Period:   record.Period{Season: 2025},
		CoOpBets: bets,
	}
}

func TestBuildConvictionCalibrationThresholdAndFiltering(t *testing.T) {
	t.Parallel()

	bets := make([]record.MemberBet, 0, 14)
	for i := range 9 {
		result := parlay.Won
		if i%2 == 1 {
			result = parlay.Lost
		}
		bets = append(bets, convictionBet(
			int64(i+1), 1, result,
			new(60), new(55),
			slips.ConvictionSame, "",
		))
	}
	// Pushes, voids, Pure vibes, and unrated legs neither count nor draw.
	bets = append(bets,
		convictionBet(100, 1, parlay.Push, new(70), new(60), slips.ConvictionStrong, ""),
		convictionBet(101, 1, parlay.Void, new(70), new(60), slips.ConvictionStrong, ""),
		convictionBet(102, 1, parlay.Won, nil, nil, slips.ConvictionVibes, ""),
		convictionBet(103, 1, parlay.Won, nil, nil, slips.ConvictionUnset, ""),
	)

	below := record.BuildConvictionCalibration(calibrationInput(bets...))
	assert.False(t, below.Show)
	assert.Equal(t, 9, below.RatedCount)
	assert.Equal(t, record.MinConvictionCalibrationPicks, below.RequiredCount)
	assert.Empty(t, below.PlayerPoints)
	assert.Empty(t, below.VegasPoints)
	assert.Empty(t, below.SummaryLine)

	bets = append(bets, convictionBet(
		104, 2, parlay.Won,
		new(60), new(55),
		slips.ConvictionSame, "",
	))
	shown := record.BuildConvictionCalibration(calibrationInput(bets...))
	assert.True(t, shown.Show)
	assert.Equal(t, 10, shown.RatedCount)
	assert.NotEmpty(t, shown.SummaryLine)
	assert.Contains(t, shown.AriaLabel, shown.SummaryLine)
}

func TestBuildConvictionCalibrationBandsFadingAndBounds(t *testing.T) {
	t.Parallel()

	var bets []record.MemberBet
	id := int64(1)
	add := func(count, est, wins int) {
		for i := range count {
			result := parlay.Lost
			if i < wins {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				id, 1, result,
				new(est), new(60),
				slips.ConvictionCustom, "",
			))
			id++
		}
	}
	// Player bands: 5 at 70% (3 wins), 5 at 50% (2 wins), 4 at 30% (1 win).
	add(5, 70, 3)
	add(5, 50, 2)
	add(4, 30, 1)

	chart := record.BuildConvictionCalibration(calibrationInput(bets...))
	require.True(t, chart.Show)
	assert.Equal(t, 14, chart.RatedCount)
	require.Len(t, chart.PlayerPoints, 3)
	require.Len(t, chart.VegasPoints, 1)

	// Player bands are grouped by est_hit_pct with their own averages.
	p1 := chart.PlayerPoints[0]
	assert.Equal(t, 1, p1.Band)
	assert.Equal(t, 5, p1.Count)
	assert.InDelta(t, 70, p1.ChancePct, 0.001)
	assert.InDelta(t, 60, p1.ActualPct, 0.001)
	assert.False(t, p1.Faded)

	p2 := chart.PlayerPoints[1]
	assert.Equal(t, 2, p2.Band)
	assert.Equal(t, 5, p2.Count)
	assert.InDelta(t, 50, p2.ChancePct, 0.001)
	assert.InDelta(t, 40, p2.ActualPct, 0.001)
	assert.False(t, p2.Faded)

	p3 := chart.PlayerPoints[2]
	assert.Equal(t, 3, p3.Band)
	assert.Equal(t, 4, p3.Count)
	assert.InDelta(t, 30, p3.ChancePct, 0.001)
	assert.InDelta(t, 25, p3.ActualPct, 0.001)
	assert.True(t, p3.Faded, "bands under 5 picks fade out of the line")

	assert.Equal(t, 2, countPoints(chart.PlayerLine))
	assert.True(t, chart.ShowPlayerLine)

	// Vegas groups the same 14 legs by vegas_hit_pct (all 60%).
	v1 := chart.VegasPoints[0]
	assert.Equal(t, 2, v1.Band)
	assert.Equal(t, 14, v1.Count)
	assert.InDelta(t, 60, v1.ChancePct, 0.001)
	assert.InDelta(t, 6.0/14.0*100, v1.ActualPct, 0.05)
	assert.False(t, v1.Faded)
	assert.False(t, chart.ShowVegasLine)

	assert.Equal(
		t,
		"You said 51%, Vegas said 60%, they hit 43%.",
		chart.SummaryLine,
	)

	for _, point := range append(chart.PlayerPoints, chart.VegasPoints...) {
		assert.GreaterOrEqual(t, point.X, 40.0)
		assert.LessOrEqual(t, point.X, 304.0)
		assert.GreaterOrEqual(t, point.Y, 16.0)
		assert.LessOrEqual(t, point.Y, 172.0)
		assert.Contains(t, point.Subtitle, "%")
		assert.Contains(t, point.Subtitle, "pick")
	}
}

func countPoints(line string) int {
	if line == "" {
		return 0
	}
	count := 1
	for _, r := range line {
		if r == ' ' {
			count++
		}
	}
	return count
}

func TestBuildConvictionCalibrationComparisonEndings(t *testing.T) {
	t.Parallel()

	t.Run("player closer", func(t *testing.T) {
		t.Parallel()
		var bets []record.MemberBet
		for i := range 10 {
			bets = append(bets, convictionBet(
				int64(i+1), 1, parlay.Won,
				new(90), new(50),
				slips.ConvictionCustom, "",
			))
		}
		chart := record.BuildConvictionCalibration(calibrationInput(bets...))
		assert.Equal(t, "You're closer so far.", chart.Comparison)
		assert.Contains(t, chart.SummaryLine, "You said 90%, Vegas said 50%, they hit 100%.")
	})

	t.Run("vegas closer", func(t *testing.T) {
		t.Parallel()
		var bets []record.MemberBet
		for i := range 10 {
			bets = append(bets, convictionBet(
				int64(i+1), 1, parlay.Won,
				new(50), new(90),
				slips.ConvictionCustom, "",
			))
		}
		chart := record.BuildConvictionCalibration(calibrationInput(bets...))
		assert.Equal(t, "Vegas is closer so far.", chart.Comparison)
	})

	t.Run("copying Vegas draws identical lines and a tie", func(t *testing.T) {
		t.Parallel()
		var bets []record.MemberBet
		id := int64(1)
		for i := range 6 {
			result := parlay.Lost
			if i < 4 {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				id, 1, result,
				new(70), new(70),
				slips.ConvictionSame, "",
			))
			id++
		}
		for i := range 6 {
			result := parlay.Lost
			if i < 3 {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				id, 1, result,
				new(50), new(50),
				slips.ConvictionSame, "",
			))
			id++
		}
		chart := record.BuildConvictionCalibration(calibrationInput(bets...))
		require.True(t, chart.ShowPlayerLine)
		require.True(t, chart.ShowVegasLine)
		assert.Equal(t, chart.PlayerLine, chart.VegasLine)
		require.Len(t, chart.PlayerPoints, len(chart.VegasPoints))
		for i := range chart.PlayerPoints {
			assert.InDelta(t, chart.PlayerPoints[i].X, chart.VegasPoints[i].X, 0.001)
			assert.InDelta(t, chart.PlayerPoints[i].Y, chart.VegasPoints[i].Y, 0.001)
			assert.InDelta(t, chart.PlayerPoints[i].ChancePct, chart.VegasPoints[i].ChancePct, 0.001)
			assert.InDelta(t, chart.PlayerPoints[i].ActualPct, chart.VegasPoints[i].ActualPct, 0.001)
		}
		assert.Equal(t, "Too close to call.", chart.Comparison)
	})
}

func TestBuildConvictionCalibrationVersusMode(t *testing.T) {
	t.Parallel()

	match := record.VersusMemberMatch{
		Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1},
		Slip: db.Slip{ID: 1, CreatedAt: time.Date(2025, 9, 2, 17, 0, 0, 0, time.UTC)},
	}
	for i := range 10 {
		match.Legs = append(match.Legs, db.Leg{
			ID:          int64(i + 1),
			SlipID:      1,
			Result:      parlay.Won,
			EstHitPct:   new(80),
			VegasHitPct: new(60),
		})
	}
	input := record.ConvictionInput{
		Mode:          "versus",
		Period:        record.Period{Season: 2025},
		VersusMatches: []record.VersusMemberMatch{match},
		CoOpBets: []record.MemberBet{
			convictionBet(99, 1, parlay.Won, new(10), new(10), slips.ConvictionCustom, ""),
		},
	}
	chart := record.BuildConvictionCalibration(input)
	require.True(t, chart.Show)
	assert.Equal(t, 10, chart.RatedCount)
	assert.Contains(t, chart.SummaryLine, "You said 80%, Vegas said 60%, they hit 100%.")
}

func TestBuildConvictionRows(t *testing.T) {
	t.Parallel()

	bets := []record.MemberBet{
		convictionBet(1, 1, parlay.Won, new(70), new(55), slips.ConvictionStrong, "matchup,volume"),
		convictionBet(2, 1, parlay.Lost, new(60), new(55), slips.ConvictionStrong, "matchup"),
		convictionBet(3, 1, parlay.Lost, new(45), new(50), slips.ConvictionLess, "volume"),
		convictionBet(4, 1, parlay.Won, nil, nil, slips.ConvictionVibes, "vibes"),
		convictionBet(5, 1, parlay.Won, new(80), new(50), slips.ConvictionStrong, "weather"),
		convictionBet(6, 1, parlay.Push, new(80), new(50), slips.ConvictionStrong, "weather"),
		convictionBet(7, 1, parlay.Won, new(80), new(50), slips.ConvictionStrong, "weather"),
	}

	rows := record.BuildConvictionRows(calibrationInput(bets...))

	require.Len(t, rows.Tiers, 3)
	assert.Equal(t, []string{"Strong", "Less likely", "Pure vibes"}, []string{
		rows.Tiers[0].Label, rows.Tiers[1].Label, rows.Tiers[2].Label,
	})

	strong := rows.Tiers[0]
	assert.Equal(t, 3, strong.Wins)
	assert.Equal(t, 1, strong.Losses)
	require.NotNil(t, strong.YourAvgPct)
	assert.InDelta(t, 72.5, *strong.YourAvgPct, 0.001)
	require.NotNil(t, strong.VegasAvgPct)
	assert.InDelta(t, 52.5, *strong.VegasAvgPct, 0.001)
	assert.InDelta(t, 75, strong.ActualPct, 0.001)

	less := rows.Tiers[1]
	assert.Equal(t, 0, less.Wins)
	assert.Equal(t, 1, less.Losses)
	require.NotNil(t, less.YourAvgPct)
	assert.InDelta(t, 45, *less.YourAvgPct, 0.001)
	assert.InDelta(t, 0, less.ActualPct, 0.001)

	vibes := rows.Tiers[2]
	assert.Equal(t, 1, vibes.Wins)
	assert.Equal(t, 0, vibes.Losses)
	assert.Nil(t, vibes.YourAvgPct)
	assert.Nil(t, vibes.VegasAvgPct)
	assert.InDelta(t, 100, vibes.ActualPct, 0.001)

	// Reason tags need 2+ decided legs, pushes are ignored, and canonical order
	// puts Vibes last (it has only one decided leg here).
	require.Len(t, rows.Reasons, 3)
	assert.Equal(t, []string{"Matchup", "Volume", "Weather"}, []string{
		rows.Reasons[0].Label, rows.Reasons[1].Label, rows.Reasons[2].Label,
	})
	matchup := rows.Reasons[0]
	assert.Equal(t, 1, matchup.Wins)
	assert.Equal(t, 1, matchup.Losses)
	require.NotNil(t, matchup.YourAvgPct)
	assert.InDelta(t, 65, *matchup.YourAvgPct, 0.001)
	assert.InDelta(t, 50, matchup.ActualPct, 0.001)

	volume := rows.Reasons[1]
	assert.Equal(t, 1, volume.Wins)
	assert.Equal(t, 1, volume.Losses)
	require.NotNil(t, volume.YourAvgPct)
	assert.InDelta(t, 57.5, *volume.YourAvgPct, 0.001)
	assert.InDelta(t, 50, volume.ActualPct, 0.001)

	weather := rows.Reasons[2]
	assert.Equal(t, 2, weather.Wins)
	assert.Equal(t, 0, weather.Losses)
	require.NotNil(t, weather.YourAvgPct)
	assert.InDelta(t, 80, *weather.YourAvgPct, 0.001)
	assert.InDelta(t, 100, weather.ActualPct, 0.001)
}
