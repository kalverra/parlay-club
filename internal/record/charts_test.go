package record_test

import (
	"math"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

func makeSlipEntry(
	id int64,
	weekNum int,
	name string,
	result parlay.Result,
	units float64,
	grade string,
	score int,
) record.SlipEntry {
	return record.SlipEntry{
		Slip: db.Slip{
			ID:        id,
			Name:      name,
			Result:    result,
			Status:    db.SlipGraded,
			CreatedAt: time.Date(2025, 9, 1+weekNum, 17, 0, 0, 0, time.UTC),
		},
		Week: db.Week{
			Season:     2025,
			SeasonType: nflverse.SeasonTypeRegular,
			WeekNum:    weekNum,
		},
		ParlayGrade:    grade,
		ParlayScore:    score,
		UnitsPL:        units,
		ProcessOutcome: analyzer.ClassifyProcessResult(grade, result),
	}
}

func TestBuildUnitsCurveSuppression(t *testing.T) {
	t.Parallel()

	assert.False(t, record.BuildUnitsCurve(nil).Show)
	assert.False(t, record.BuildUnitsCurve([]record.SlipEntry{
		makeSlipEntry(1, 1, "Only One", parlay.Won, 2.5, "A", 90),
	}).Show)
	// Pending / void entries do not count toward settled threshold.
	assert.False(t, record.BuildUnitsCurve([]record.SlipEntry{
		makeSlipEntry(1, 1, "Settled", parlay.Won, 2.5, "A", 90),
		makeSlipEntry(2, 2, "Pending", parlay.Pending, 0, "", 0),
	}).Show)
}

func TestBuildUnitsCurveChronologicalAndZeroLine(t *testing.T) {
	t.Parallel()

	t.Run("mixed newest-first input accumulates oldest to newest with tones", func(t *testing.T) {
		t.Parallel()
		// Supplied newest-first like SeasonReport.Slips.
		entries := []record.SlipEntry{
			makeSlipEntry(5, 5, "Week Five", parlay.Push, 0, "", 0),
			makeSlipEntry(4, 4, "Week Four", parlay.Lost, -1.0, "D", 50),
			makeSlipEntry(3, 3, "Week Three", parlay.Won, 2.5, "C", 65),
			makeSlipEntry(2, 2, "Week Two", parlay.Lost, -1.0, "B", 78),
			makeSlipEntry(1, 1, "Week One", parlay.Won, 3.0, "A", 90),
		}

		chart := record.BuildUnitsCurve(entries)
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 124", chart.ViewBox)
		assert.True(t, chart.HasZeroLine)
		assert.Equal(t, "Wk 1", chart.StartLabel)
		assert.Equal(t, "Wk 5", chart.EndLabel)
		assert.Contains(t, chart.PathD, " C ")
		assert.Contains(t, chart.AreaPathD, " Z")
		require.Len(t, chart.Points, 5)

		// Chronological order: 1, 2, 3, 4, 5.
		assert.Equal(t, "/slips/1", chart.Points[0].Href)
		assert.Equal(t, "positive", chart.Points[0].Tone)
		assert.Contains(t, chart.Points[0].Subtitle, "+3.0u (cum +3.0u)")

		assert.Equal(t, "/slips/2", chart.Points[1].Href)
		assert.Equal(t, "accent", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "-1.0u (cum +2.0u)")

		assert.Equal(t, "/slips/3", chart.Points[2].Href)
		assert.Equal(t, "warning", chart.Points[2].Tone)
		assert.Contains(t, chart.Points[2].Subtitle, "+2.5u (cum +4.5u)")

		assert.Equal(t, "/slips/4", chart.Points[3].Href)
		assert.Equal(t, "danger", chart.Points[3].Tone)
		assert.Contains(t, chart.Points[3].Subtitle, "-1.0u (cum +3.5u)")

		assert.Equal(t, "/slips/5", chart.Points[4].Href)
		assert.Equal(t, "neutral", chart.Points[4].Tone)
		assert.Contains(t, chart.Points[4].Subtitle, "0.0u (cum +3.5u)")

		// All cumulative values > 0, so every point sits above the zero line (smaller Y).
		for _, pt := range chart.Points {
			assert.Less(t, pt.Y, chart.ZeroY)
			assert.False(t, math.IsNaN(pt.X) || math.IsNaN(pt.Y))
		}
		assert.GreaterOrEqual(t, chart.ZeroY, 14.0)
		assert.LessOrEqual(t, chart.ZeroY, 102.0)
	})

	t.Run("all-negative season stays below zero line", func(t *testing.T) {
		t.Parallel()
		entries := []record.SlipEntry{
			makeSlipEntry(1, 1, "Miss 1", parlay.Lost, -1.0, "F", 40),
			makeSlipEntry(2, 2, "Miss 2", parlay.Lost, -1.0, "C", 62),
		}

		chart := record.BuildUnitsCurve(entries)
		require.True(t, chart.Show)
		assert.True(t, chart.HasZeroLine)
		assert.GreaterOrEqual(t, chart.ZeroY, 14.0)
		assert.LessOrEqual(t, chart.ZeroY, 102.0)
		for _, pt := range chart.Points {
			assert.Greater(t, pt.Y, chart.ZeroY)
		}
	})

	t.Run("all-push season centers on zero line without NaN", func(t *testing.T) {
		t.Parallel()
		entries := []record.SlipEntry{
			makeSlipEntry(1, 1, "Push 1", parlay.Push, 0, "", 0),
			makeSlipEntry(2, 2, "Push 2", parlay.Push, 0, "", 0),
		}

		chart := record.BuildUnitsCurve(entries)
		require.True(t, chart.Show)
		for _, pt := range chart.Points {
			assert.InDelta(t, chart.ZeroY, pt.Y, 0.2)
			assert.False(t, math.IsNaN(pt.X) || math.IsNaN(pt.Y))
		}
	})
}

func TestBuildProcessMatrix(t *testing.T) {
	t.Parallel()

	t.Run("suppresses fewer than two replay-graded decided slips", func(t *testing.T) {
		t.Parallel()
		assert.False(t, record.BuildProcessMatrix(nil).Show)
		assert.False(t, record.BuildProcessMatrix([]record.SlipEntry{
			makeSlipEntry(1, 1, "Graded", parlay.Won, 2.0, "A", 90),
			makeSlipEntry(2, 2, "Ungraded", parlay.Lost, -1.0, "", 0),
			makeSlipEntry(3, 3, "Push", parlay.Push, 0, "B", 80),
		}).Show)
	})

	t.Run("places quadrants, letter fallback, and spreads overlaps deterministically", func(t *testing.T) {
		t.Parallel()
		entries := []record.SlipEntry{
			makeSlipEntry(1, 1, "Clean", parlay.Won, 3.0, "A", 92),
			makeSlipEntry(2, 2, "Clean Twin", parlay.Won, 2.0, "A", 92),
			makeSlipEntry(3, 3, "Tough", parlay.Lost, -1.0, "B", 0), // letter fallback 79
			makeSlipEntry(4, 4, "Bailout", parlay.Won, 4.0, "C", 0), // letter fallback 66
			makeSlipEntry(5, 5, "Donation", parlay.Lost, -1.0, "F", 40),
		}

		chart := record.BuildProcessMatrix(entries)
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 160", chart.ViewBox)
		assert.Equal(t, 2, chart.CleanHits)
		assert.Equal(t, 1, chart.ToughBeats)
		assert.Equal(t, 1, chart.TotalBailouts)
		assert.Equal(t, 1, chart.BookDonations)
		require.Len(t, chart.Points, 5)

		byHref := make(map[string]record.ChartPoint, len(chart.Points))
		for _, pt := range chart.Points {
			assert.False(t, math.IsNaN(pt.X) || math.IsNaN(pt.Y))
			assert.GreaterOrEqual(t, pt.X, 18.0)
			assert.LessOrEqual(t, pt.X, 302.0)
			assert.GreaterOrEqual(t, pt.Y, 22.0)
			assert.LessOrEqual(t, pt.Y, 138.0)
			byHref[pt.Href] = pt
		}

		// A/B right of DividerX; C/F left of DividerX.
		assert.Greater(t, byHref["/slips/1"].X, chart.DividerX)
		assert.Greater(t, byHref["/slips/2"].X, chart.DividerX)
		assert.Greater(t, byHref["/slips/3"].X, chart.DividerX)
		assert.Less(t, byHref["/slips/4"].X, chart.DividerX)
		assert.Less(t, byHref["/slips/5"].X, chart.DividerX)

		// WON above DividerY (smaller Y); LOST below DividerY (larger Y).
		assert.Less(t, byHref["/slips/1"].Y, chart.DividerY)
		assert.Less(t, byHref["/slips/2"].Y, chart.DividerY)
		assert.Less(t, byHref["/slips/4"].Y, chart.DividerY)
		assert.Greater(t, byHref["/slips/3"].Y, chart.DividerY)
		assert.Greater(t, byHref["/slips/5"].Y, chart.DividerY)

		// Overlapping identical Clean Hits are offset cleanly.
		dist := math.Hypot(byHref["/slips/1"].X-byHref["/slips/2"].X, byHref["/slips/1"].Y-byHref["/slips/2"].Y)
		assert.GreaterOrEqual(t, dist, 8.0)

		// Determinism check.
		again := record.BuildProcessMatrix(entries)
		assert.Equal(t, chart.Points, again.Points)
	})
}

func TestBuildSkillChalkScatter(t *testing.T) {
	t.Parallel()

	f := func(v float64) *float64 { return &v }

	t.Run("suppresses fewer than two qualified members", func(t *testing.T) {
		t.Parallel()
		rows := []record.MemberRow{
			{UserID: 1, Name: "Ada Lovelace", HitPct: f(60), ImpliedLift: f(5)},
			{UserID: 2, Name: "Unqualified", HitPct: nil, ImpliedLift: nil},
		}
		assert.False(t, record.BuildSkillChalkScatter(rows, 2025).Show)
	})

	t.Run("computes implied axis, break-even diagonal, and offsets colliding labels", func(t *testing.T) {
		t.Parallel()
		rows := []record.MemberRow{
			{UserID: 1, Name: "Ada Lovelace", HitPct: f(62), ImpliedLift: f(8), WonLegs: 12, LostLegs: 7},
			{UserID: 2, Name: "Alan Turing", HitPct: f(62), ImpliedLift: f(7.5), WonLegs: 12, LostLegs: 7},
			{UserID: 3, Name: "Ben", HitPct: f(44), ImpliedLift: f(-6), WonLegs: 8, LostLegs: 10},
			{UserID: 4, Name: "Newbie", HitPct: nil, ImpliedLift: nil},
		}

		chart := record.BuildSkillChalkScatter(rows, 2025)
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 168", chart.ViewBox)
		require.Len(t, chart.Points, 3)

		// Break-even diagonal sits inside the plot box and runs bottom-left to top-right.
		assert.Less(t, chart.BreakEvenX1, chart.BreakEvenX2)
		assert.Greater(t, chart.BreakEvenY1, chart.BreakEvenY2)
		assert.GreaterOrEqual(t, chart.BreakEvenX1, 36.0)
		assert.LessOrEqual(t, chart.BreakEvenX2, 302.0)

		assert.Equal(t, "AL", chart.Points[0].Label)
		assert.Equal(t, "positive", chart.Points[0].Tone)
		assert.Equal(t, "/record/members/1?season=2025", chart.Points[0].Href)
		assert.Contains(t, chart.Points[0].Subtitle, "62% hit · 54% implied (+8.0% lift)")

		assert.Equal(t, "AT", chart.Points[1].Label)
		assert.Equal(t, "positive", chart.Points[1].Tone)

		assert.Equal(t, "BE", chart.Points[2].Label)
		assert.Equal(t, "danger", chart.Points[2].Tone)

		// Ada and Alan sit right next to each other; their labels should offset apart.
		l1x, l1y := chart.Points[0].X+chart.Points[0].LabelDX, chart.Points[0].Y+chart.Points[0].LabelDY
		l2x, l2y := chart.Points[1].X+chart.Points[1].LabelDX, chart.Points[1].Y+chart.Points[1].LabelDY
		assert.GreaterOrEqual(t, math.Hypot(l1x-l2x, l1y-l2y), 20.0)
	})
}

func TestServiceLoadSeasonExposesUnitsPLOnSlipEntry(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	g, err := store.Create(ctx, u.ID, "Sunday Club")
	require.NoError(t, err)
	wk1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	g1 := "g-units-1"
	seedGameWithOdds(t, store, wk1.ID, g1, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))

	seedGradedSlip(t, store, g.ID, wk1.ID, "Plus Money", parlay.Won, []db.Leg{
		{
			UserID:     u.ID,
			GameID:     &g1,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       200,
			Selection:  "BUF ML",
			Result:     parlay.Won,
		},
	})

	svc := record.New(store, nil, zerolog.Nop(), nil)
	report, err := svc.LoadSeason(ctx, g.ID, 2025)
	require.NoError(t, err)
	require.Len(t, report.Slips, 1)
	assert.InDelta(t, report.Book.UnitsPL, report.Slips[0].UnitsPL, 1e-9)
	assert.InDelta(t, 2.0, report.Slips[0].UnitsPL, 1e-9)
	assert.Equal(t, 0, report.Slips[0].ParlayScore)
}
