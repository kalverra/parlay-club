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

func TestBuildConfidenceByWeekThresholdFadingAndGaps(t *testing.T) {
	t.Parallel()

	var bets []record.MemberBet
	id := int64(1)
	addWeek := func(week, count, est, vegas, wins int) {
		for i := range count {
			result := parlay.Lost
			if i < wins {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				id, week, result, new(est), new(vegas),
				slips.ConvictionCustom, "",
			))
			id++
		}
	}
	addWeek(1, 5, 70, 50, 2)
	addWeek(2, 4, 30, 40, 3)
	// Pushes, voids, Pure vibes, and unrated legs never add a bar or count.
	bets = append(bets,
		convictionBet(id, 1, parlay.Push, new(99), new(99), slips.ConvictionStrong, ""),
		convictionBet(id+1, 1, parlay.Void, new(99), new(99), slips.ConvictionStrong, ""),
		convictionBet(id+2, 1, parlay.Won, nil, nil, slips.ConvictionVibes, ""),
		convictionBet(id+3, 2, parlay.Lost, nil, nil, slips.ConvictionUnset, ""),
	)

	chart := record.BuildConfidenceByWeek(calibrationInput(bets...))
	require.True(t, chart.Show)
	assert.Equal(t, 2, chart.WeekCount)
	assert.Equal(t, 9, chart.RatedCount)
	assert.Equal(t, record.MinConfidenceByWeekWeeks, chart.RequiredWeeks)
	assert.Equal(t, 320, chart.Width)
	assert.False(t, chart.Scrollable)
	require.Len(t, chart.Bars, 2)

	first := chart.Bars[0]
	assert.Equal(t, "Week 1", first.Title)
	assert.Equal(t, 5, first.Count)
	assert.Equal(t, 2, first.Wins)
	assert.InDelta(t, 70, first.YourAvgPct, 0.001)
	assert.InDelta(t, 50, first.VegasAvgPct, 0.001)
	assert.InDelta(t, 40, first.ActualPct, 0.001)
	assert.InDelta(t, 30, first.YourGap, 0.001)
	assert.InDelta(t, 10, first.VegasGap, 0.001)
	assert.False(t, first.Faded)
	assert.Less(t, first.Y, chart.ZeroY, "too-confident weeks draw upward")
	assert.InDelta(t, chart.ZeroY-first.Y, first.Height, 0.11)
	assert.Less(t, first.TickY, chart.ZeroY)
	assert.Contains(t, first.Subtitle, "you said 70%, Vegas said 50%, they hit 40% (2 of 5 picks)")
	assert.Contains(t, first.Subtitle, "+30 pts")
	assert.Contains(t, first.Subtitle, "+10 pts")

	second := chart.Bars[1]
	assert.Equal(t, "Week 2", second.Title)
	assert.InDelta(t, -45, second.YourGap, 0.001)
	assert.True(t, second.Faded, "weeks under 5 rated picks fade")
	assert.InDelta(t, chart.ZeroY, second.Y, 0.001, "under-confident weeks draw downward from zero")
	assert.Greater(t, second.TickY, chart.ZeroY)
	assert.Contains(t, second.Subtitle, "you said 30%, Vegas said 40%, they hit 75% (3 of 4 picks)")
	assert.Contains(t, second.Subtitle, "-45 pts")

	for _, bar := range chart.Bars {
		assert.GreaterOrEqual(t, bar.X, 46.0)
		assert.LessOrEqual(t, bar.X+bar.Width, 312.0)
		assert.GreaterOrEqual(t, bar.Y, chart.TopY)
		assert.LessOrEqual(t, bar.Y+bar.Height, chart.BottomY)
		assert.GreaterOrEqual(t, bar.TickY, chart.TopY)
		assert.LessOrEqual(t, bar.TickY, chart.BottomY)
		assert.GreaterOrEqual(t, bar.HitX, 46.0)
		assert.LessOrEqual(t, bar.HitX+bar.HitWidth, 312.0)
	}

	single := record.BuildConfidenceByWeek(calibrationInput(bets[:5]...))
	assert.False(t, single.Show)
	assert.Equal(t, 1, single.WeekCount)
	assert.Empty(t, single.Bars)
}

func TestBuildConfidenceByWeekClampsBarsAndScrolls(t *testing.T) {
	t.Parallel()

	var bets []record.MemberBet
	id := int64(1)
	addWeek := func(week, count, est, vegas, wins int) {
		for i := range count {
			result := parlay.Lost
			if i < wins {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				id, week, result, new(est), new(vegas),
				slips.ConvictionCustom, "",
			))
			id++
		}
	}
	addWeek(1, 5, 99, 99, 0)
	addWeek(2, 5, 1, 1, 5)

	clamped := record.BuildConfidenceByWeek(calibrationInput(bets...))
	require.Len(t, clamped.Bars, 2)
	over := clamped.Bars[0]
	assert.True(t, over.Clamped)
	assert.InDelta(t, 59.0, over.Height, 0.001)
	assert.InDelta(t, clamped.TopY, over.Y, 0.001)
	assert.Contains(t, over.Subtitle, "+99 pts", "clamped bars keep their true gap in the popover")
	under := clamped.Bars[1]
	assert.True(t, under.Clamped)
	assert.InDelta(t, 59.0, under.Height, 0.001)
	assert.InDelta(t, clamped.ZeroY, under.Y, 0.001)
	assert.Contains(t, under.Subtitle, "-99 pts")
	assert.InDelta(t, clamped.ZeroY+59, under.TickY, 0.001)

	var many []record.MemberBet
	for week := 1; week <= 13; week++ {
		many = append(many, convictionBet(
			int64(week), week, parlay.Won,
			new(60), new(50), slips.ConvictionCustom, "",
		))
	}
	wide := record.BuildConfidenceByWeek(calibrationInput(many...))
	require.True(t, wide.Show)
	assert.True(t, wide.Scrollable)
	assert.Greater(t, wide.Width, 320)
	assert.Equal(t, 13, wide.WeekCount)
	for _, bar := range wide.Bars {
		assert.LessOrEqual(t, bar.X+bar.Width, float64(wide.Width)-8+0.01)
	}
}

func TestBuildAccuracyTrendThresholdRollingAndCaptions(t *testing.T) {
	t.Parallel()

	var nineteen []record.MemberBet
	for i := range 19 {
		nineteen = append(nineteen, convictionBet(
			int64(i+1), 1, parlay.Won,
			new(60), new(50), slips.ConvictionCustom, "",
		))
	}
	below := record.BuildAccuracyTrend(calibrationInput(nineteen...))
	assert.False(t, below.Show)
	assert.Equal(t, 19, below.RatedCount)
	assert.Equal(t, record.MinConvictionAccuracyPicks, below.RequiredCount)
	assert.Empty(t, below.Points)
	assert.Empty(t, below.Caption)

	twenty := make([]record.MemberBet, 0, len(nineteen)+1)
	twenty = append(twenty, nineteen...)
	twenty = append(twenty, convictionBet(
		20, 1, parlay.Lost,
		new(60), new(50), slips.ConvictionCustom, "",
	))
	shown := record.BuildAccuracyTrend(calibrationInput(twenty...))
	require.True(t, shown.Show)
	assert.Equal(t, 20, shown.RatedCount)
	require.Len(t, shown.Points, 1)
	point := shown.Points[0]
	assert.True(t, point.Marked)
	assert.False(t, shown.ShowLine)
	assert.Empty(t, shown.PathD)
	assert.Contains(t, point.Title, "Last 20 picks")
	assert.Contains(t, point.Subtitle, "You said 60%, Vegas said 50%, they hit 95% (19 of 20 picks).")
	assert.Contains(t, point.Subtitle, "You're closer.")
	assert.Equal(
		t,
		"Ahead of Vegas over these 20 picks. That's too few to prove anything.",
		shown.Caption,
	)

	// Pushes, voids, Pure vibes, and unrated legs never enter the window.
	var extra []record.MemberBet
	for i := range 5 {
		extra = append(extra, convictionBet(
			int64(100+i), 2, parlay.Push,
			new(10), new(10), slips.ConvictionStrong, "",
		))
	}
	extra = append(extra,
		convictionBet(200, 2, parlay.Void, new(10), new(10), slips.ConvictionStrong, ""),
		convictionBet(201, 2, parlay.Won, nil, nil, slips.ConvictionVibes, ""),
		convictionBet(202, 2, parlay.Lost, nil, nil, slips.ConvictionUnset, ""),
	)
	padded := record.BuildAccuracyTrend(calibrationInput(append(twenty, extra...)...))
	assert.Equal(t, shown.RatedCount, padded.RatedCount)
	require.Len(t, padded.Points, 1)
	assert.InDelta(t, point.Delta, padded.Points[0].Delta, 0.000001)
	assert.InDelta(t, point.Y, padded.Points[0].Y, 0.001)

	// Copying Vegas gives exactly zero, level with Vegas.
	var copyVegas []record.MemberBet
	for i := range 20 {
		result := parlay.Lost
		if i%2 == 0 {
			result = parlay.Won
		}
		copyVegas = append(copyVegas, convictionBet(
			int64(300+i), 1, result,
			new(60), new(60), slips.ConvictionSame, "",
		))
	}
	tied := record.BuildAccuracyTrend(calibrationInput(copyVegas...))
	require.True(t, tied.Show)
	require.Len(t, tied.Points, 1)
	assert.InDelta(t, 0, tied.Points[0].Delta, 0.000001)
	assert.InDelta(t, tied.ZeroY, tied.Points[0].Y, 0.001)
	assert.Equal(t, "Last 20 picks: Too close to call.", tied.Caption)
	assert.Contains(t, tied.AriaLabel, "Too close to call")

	// A player further from results than Vegas drops below zero.
	var worse []record.MemberBet
	for i := range 20 {
		worse = append(worse, convictionBet(
			int64(350+i), 1, parlay.Won,
			new(50), new(99), slips.ConvictionCustom, "",
		))
	}
	behind := record.BuildAccuracyTrend(calibrationInput(worse...))
	require.True(t, behind.Show)
	require.Len(t, behind.Points, 1)
	assert.Less(t, behind.Points[0].Delta, 0.0)
	assert.Greater(t, behind.Points[0].Y, behind.ZeroY, "worse than Vegas draws downward")
	assert.Equal(t, "Last 20 picks: Vegas is still closer.", behind.Caption)

	// Player closer than Vegas on every pick stays above zero over 25 picks.
	var sharp []record.MemberBet
	for i := range 25 {
		sharp = append(sharp, convictionBet(
			int64(400+i), 1+i/10, parlay.Won,
			new(99), new(50), slips.ConvictionCustom, "",
		))
	}
	ahead := record.BuildAccuracyTrend(calibrationInput(sharp...))
	require.True(t, ahead.Show)
	require.Len(t, ahead.Points, 6)
	assert.True(t, ahead.ShowLine)
	assert.NotEmpty(t, ahead.PathD)
	assert.Equal(
		t,
		"Ahead of Vegas over these 20 picks. That's too few to prove anything.",
		ahead.Caption,
	)
	assert.NotContains(t, ahead.Caption, "beating Vegas")
	for _, p := range ahead.Points {
		assert.Greater(t, p.Delta, 0.0)
		assert.Less(t, p.Y, ahead.ZeroY, "better than Vegas draws upward")
		assert.GreaterOrEqual(t, p.X, 14.0)
		assert.LessOrEqual(t, p.X, 310.0)
		assert.GreaterOrEqual(t, p.Y, ahead.TopY)
		assert.LessOrEqual(t, p.Y, ahead.BottomY)
		assert.Contains(t, p.Subtitle, "%")
	}
}

func TestBuildGroupConvictionScatterThresholdAndFiltering(t *testing.T) {
	t.Parallel()

	makeBets := func(est, vegas, wins, total int) []record.MemberBet {
		bets := make([]record.MemberBet, 0, total)
		for i := range total {
			result := parlay.Lost
			if i < wins {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				int64(i+1), 1, result,
				new(est), new(vegas),
				slips.ConvictionCustom, "",
			))
		}
		return bets
	}

	// One qualified member and one member short of the 5-pick threshold stay hidden.
	below := record.BuildGroupConvictionScatter(record.GroupConvictionInput{
		Period: record.Period{Season: 2025},
		Members: []record.GroupConvictionMember{
			{UserID: 1, Name: "Ada Lovelace", Bets: makeBets(70, 60, 3, 5)},
			{UserID: 2, Name: "Bob Short", Bets: makeBets(70, 60, 3, 4)},
		},
	})
	assert.False(t, below.Show)
	assert.Equal(t, 0, below.MemberCount)
	assert.Empty(t, below.Members)
	assert.Empty(t, below.AriaLabel)

	// Pushes, voids, Pure vibes, and unrated legs neither qualify a member nor enter dots.
	unratedBets := append(makeBets(70, 60, 3, 4),
		convictionBet(50, 1, parlay.Push, new(70), new(60), slips.ConvictionCustom, ""),
		convictionBet(51, 1, parlay.Void, new(70), new(60), slips.ConvictionCustom, ""),
		convictionBet(52, 1, parlay.Won, nil, nil, slips.ConvictionVibes, ""),
		convictionBet(53, 1, parlay.Won, nil, nil, slips.ConvictionUnset, ""),
	)
	filtered := record.BuildGroupConvictionScatter(record.GroupConvictionInput{
		Members: []record.GroupConvictionMember{
			{UserID: 1, Name: "Ada", Bets: makeBets(70, 60, 3, 5)},
			{UserID: 2, Name: "Bob", Bets: unratedBets},
		},
	})
	assert.False(t, filtered.Show)
}

func TestBuildGroupConvictionScatterDotsAndGeometry(t *testing.T) {
	t.Parallel()

	makeBets := func(est, vegas, wins, total int) []record.MemberBet {
		bets := make([]record.MemberBet, 0, total)
		for i := range total {
			result := parlay.Lost
			if i < wins {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				int64(i+1), 1, result,
				new(est), new(vegas),
				slips.ConvictionCustom, "",
			))
		}
		return bets
	}

	chart := record.BuildGroupConvictionScatter(record.GroupConvictionInput{
		Period: record.Period{Season: 2025},
		Members: []record.GroupConvictionMember{
			{UserID: 1, Name: "Ada Lovelace", Bets: makeBets(70, 60, 3, 5)},
			{UserID: 2, Name: "Bob Builder", Bets: makeBets(50, 55, 4, 5)},
		},
	})
	require.True(t, chart.Show)
	assert.Equal(t, 2, chart.MemberCount)
	assert.Equal(t, "0 0 320 168", chart.ViewBox)
	assert.Contains(t, chart.AriaLabel, "2 members")
	assert.Contains(t, chart.AriaLabel, "solid dots")
	assert.Contains(t, chart.AriaLabel, "hollow dots")
	require.Len(t, chart.Members, 2)

	ada := chart.Members[0]
	assert.Equal(t, int64(1), ada.UserID)
	assert.Equal(t, "Ada Lovelace", ada.Name)
	assert.Equal(t, "AL", ada.Initials)
	assert.Equal(t, "/record/members/1?season=2025", ada.Href)
	assert.InDelta(t, 70, ada.PlayerAvgPct, 0.001)
	assert.InDelta(t, 60, ada.VegasAvgPct, 0.001)
	assert.InDelta(t, 60, ada.ActualPct, 0.001)
	assert.Equal(t, 5, ada.Count)
	assert.Equal(t, 3, ada.Won)
	assert.Equal(t, 2, ada.Lost)
	assert.True(t, ada.HasLine)
	assert.Less(t, ada.VegasX, ada.X, "lower Vegas average sits left of the player dot")
	assert.InDelta(t, ada.Y, ada.VegasY, 0.001, "both dots share the same actual hit rate")
	assert.Equal(t, "Ada Lovelace", ada.PlayerTitle)
	assert.Equal(t, "Ada Lovelace · Vegas", ada.VegasTitle)
	assert.Contains(t, ada.PlayerSubtitle, "Said 70%, Vegas said 60%, hit 60% (3 of 5 picks).")
	assert.Contains(t, ada.VegasSubtitle, "Said 60%, hit 60% (3 of 5 picks).")

	bob := chart.Members[1]
	assert.Equal(t, "BB", bob.Initials)
	assert.InDelta(t, 80, bob.ActualPct, 0.001)
	assert.Less(t, bob.X, bob.VegasX, "lower player average sits left of Vegas")
	assert.True(t, bob.HasLine)
	assert.Less(t, bob.Y, ada.Y, "80% actual hit sits above 60%")

	for _, m := range chart.Members {
		for _, x := range []float64{m.X, m.VegasX, m.LabelX} {
			assert.GreaterOrEqual(t, x, 36.0)
			assert.LessOrEqual(t, x, 302.0)
		}
		for _, y := range []float64{m.Y, m.VegasY, m.LabelY} {
			assert.GreaterOrEqual(t, y, 16.0)
			assert.LessOrEqual(t, y, 156.0)
		}
	}
}

func TestBuildGroupConvictionScatterCopyVegasAndAllTimeLink(t *testing.T) {
	t.Parallel()

	makeBets := func(est, vegas int) []record.MemberBet {
		bets := make([]record.MemberBet, 0, 5)
		for i := range 5 {
			result := parlay.Lost
			if i < 3 {
				result = parlay.Won
			}
			bets = append(bets, convictionBet(
				int64(i+1), 1, result,
				new(est), new(vegas),
				slips.ConvictionSame, "",
			))
		}
		return bets
	}

	chart := record.BuildGroupConvictionScatter(record.GroupConvictionInput{
		Members: []record.GroupConvictionMember{
			{UserID: 1, Name: "Ada Lovelace", Bets: makeBets(60, 60)},
			{UserID: 2, Name: "Bob Builder", Bets: makeBets(70, 55)},
		},
	})
	require.True(t, chart.Show)
	require.Len(t, chart.Members, 2)

	copyVegas := chart.Members[0]
	assert.InDelta(t, copyVegas.X, copyVegas.VegasX, 0.001)
	assert.InDelta(t, copyVegas.Y, copyVegas.VegasY, 0.001)
	assert.False(t, copyVegas.HasLine, "copying Vegas draws the two dots in the same place with no line")
	assert.Equal(t, "/record/members/1", copyVegas.Href, "all-time member link omits the season query")
	assert.Equal(t, "/record/members/2", chart.Members[1].Href)
	assert.Greater(t, chart.Members[1].X, chart.Members[1].VegasX)
	assert.InDelta(t, chart.Members[1].Y, chart.Members[1].VegasY, 0.001)
	assert.True(t, chart.Members[1].HasLine)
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
