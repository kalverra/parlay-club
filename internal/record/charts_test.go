package record_test

import (
	"fmt"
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
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

func makeSlipEntry(
	id int64,
	weekNum int,
	name string,
	result parlay.Result,
	units float64,
	checked, flagged bool,
	cutDollars int,
) record.SlipEntry {
	callout := ""
	if flagged {
		callout = analyzer.CalloutConflict
	}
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
		Checked:        checked,
		CalloutCode:    callout,
		CutShare:       float64(cutDollars) / 100,
		UnitsPL:        units,
		ProcessOutcome: analyzer.ClassifyProcessResult(checked, flagged, result),
	}
}

func TestBuildUnitsCurveSuppression(t *testing.T) {
	t.Parallel()

	assert.False(t, record.BuildUnitsCurve(nil, record.Period{Season: 2025}).Show)
	assert.False(t, record.BuildUnitsCurve([]record.SlipEntry{
		makeSlipEntry(1, 1, "Only One", parlay.Won, 2.5, true, false, 90),
	}, record.Period{Season: 2025}).Show)
	// Pending / void entries do not count toward settled threshold.
	assert.False(t, record.BuildUnitsCurve([]record.SlipEntry{
		makeSlipEntry(1, 1, "Settled", parlay.Won, 2.5, true, false, 90),
		makeSlipEntry(2, 2, "Pending", parlay.Pending, 0, false, false, 0),
	}, record.Period{Season: 2025}).Show)
}

func TestBuildUnitsCurveChronologicalAndZeroLine(t *testing.T) {
	t.Parallel()

	t.Run("mixed newest-first input accumulates oldest to newest with tones", func(t *testing.T) {
		t.Parallel()
		// Supplied newest-first like SeasonReport.Slips.
		entries := []record.SlipEntry{
			makeSlipEntry(5, 5, "Week Five", parlay.Push, 0, false, false, 0),
			makeSlipEntry(4, 4, "Week Four", parlay.Lost, -1.0, true, true, 50),
			makeSlipEntry(3, 3, "Week Three", parlay.Won, 2.5, true, true, 65),
			makeSlipEntry(2, 2, "Week Two", parlay.Lost, -1.0, true, false, 78),
			makeSlipEntry(1, 1, "Week One", parlay.Won, 3.0, true, false, 90),
		}

		chart := record.BuildUnitsCurve(entries, record.Period{Season: 2025})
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
		assert.Contains(t, chart.Points[0].Subtitle, "+3.0u (cum +3.0u) · Cut ~$90 · Clean Hit")

		assert.Equal(t, "/slips/2", chart.Points[1].Href)
		assert.Equal(t, "accent", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "-1.0u (cum +2.0u) · Cut ~$78 · Tough Beat")

		assert.Equal(t, "/slips/3", chart.Points[2].Href)
		assert.Equal(t, "warning", chart.Points[2].Tone)
		assert.Contains(t, chart.Points[2].Subtitle, "+2.5u (cum +4.5u) · Cut ~$65 · Total Bailout")

		assert.Equal(t, "/slips/4", chart.Points[3].Href)
		assert.Equal(t, "danger", chart.Points[3].Tone)
		assert.Contains(t, chart.Points[3].Subtitle, "-1.0u (cum +3.5u) · Cut ~$50 · Book Donation")

		assert.Equal(t, "/slips/5", chart.Points[4].Href)
		assert.Equal(t, "neutral", chart.Points[4].Tone)
		assert.Equal(t, "0.0u (cum +3.5u) · Push", chart.Points[4].Subtitle)
		for _, pt := range chart.Points {
			assert.NotContains(t, pt.Subtitle, "Parlay")
			assert.NotContains(t, pt.Subtitle, "Grade")
		}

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
			makeSlipEntry(1, 1, "Miss 1", parlay.Lost, -1.0, true, true, 40),
			makeSlipEntry(2, 2, "Miss 2", parlay.Lost, -1.0, true, true, 62),
		}

		chart := record.BuildUnitsCurve(entries, record.Period{Season: 2025})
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
			makeSlipEntry(1, 1, "Push 1", parlay.Push, 0, false, false, 0),
			makeSlipEntry(2, 2, "Push 2", parlay.Push, 0, false, false, 0),
		}

		chart := record.BuildUnitsCurve(entries, record.Period{Season: 2025})
		require.True(t, chart.Show)
		for _, pt := range chart.Points {
			assert.InDelta(t, chart.ZeroY, pt.Y, 0.2)
			assert.False(t, math.IsNaN(pt.X) || math.IsNaN(pt.Y))
		}
	})
}

func TestBuildProcessMatrix(t *testing.T) {
	t.Parallel()

	t.Run("suppresses fewer than two checked decided slips", func(t *testing.T) {
		t.Parallel()
		assert.False(t, record.BuildProcessMatrix(nil, record.Period{Season: 2025}).Show)
		unchecked := makeSlipEntry(2, 2, "Unchecked", parlay.Lost, -1.0, false, true, 80)
		uncheckedWin := makeSlipEntry(4, 4, "Unchecked Win", parlay.Won, 1.0, false, false, 40)
		assert.False(t, record.BuildProcessMatrix([]record.SlipEntry{
			makeSlipEntry(1, 1, "Checked", parlay.Won, 2.0, true, false, 90),
			unchecked,
			makeSlipEntry(3, 3, "Push", parlay.Push, 0, true, false, 80),
		}, record.Period{Season: 2025}).Show)
		assert.False(t, record.BuildProcessMatrix([]record.SlipEntry{
			unchecked,
			uncheckedWin,
		}, record.Period{Season: 2025}).Show, "unchecked slips never enter the matrix")
	})

	t.Run("places flagged and not-flagged columns with positions by cut", func(t *testing.T) {
		t.Parallel()
		entries := []record.SlipEntry{
			makeSlipEntry(1, 1, "Clean", parlay.Won, 3.0, true, false, 45),
			makeSlipEntry(2, 2, "Clean Twin", parlay.Won, 2.0, true, false, 45),
			makeSlipEntry(3, 3, "Tough", parlay.Lost, -1.0, true, false, 5),
			makeSlipEntry(4, 4, "Bailout", parlay.Won, 4.0, true, true, 5),
			makeSlipEntry(5, 5, "Donation", parlay.Lost, -1.0, true, true, 40),
		}

		chart := record.BuildProcessMatrix(entries, record.Period{Season: 2025})
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 160", chart.ViewBox)
		assert.Equal(t, 2, chart.CleanHits)
		assert.Equal(t, 1, chart.ToughBeats)
		assert.Equal(t, 1, chart.TotalBailouts)
		assert.Equal(t, 1, chart.BookDonations)
		assert.InDelta(t, 160.0, chart.DividerX, 0.1)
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

		// Flagged slips left of DividerX; not flagged right of DividerX.
		assert.Greater(t, byHref["/slips/1"].X, chart.DividerX)
		assert.Greater(t, byHref["/slips/2"].X, chart.DividerX)
		assert.Greater(t, byHref["/slips/3"].X, chart.DividerX)
		assert.Less(t, byHref["/slips/4"].X, chart.DividerX)
		assert.Less(t, byHref["/slips/5"].X, chart.DividerX)

		// Inside each column, higher cut sits farther right.
		assert.Greater(t, byHref["/slips/1"].X, byHref["/slips/3"].X)
		assert.Greater(t, byHref["/slips/5"].X, byHref["/slips/4"].X)

		// WON above DividerY (smaller Y); LOST below DividerY (larger Y).
		assert.Less(t, byHref["/slips/1"].Y, chart.DividerY)
		assert.Less(t, byHref["/slips/2"].Y, chart.DividerY)
		assert.Less(t, byHref["/slips/4"].Y, chart.DividerY)
		assert.Greater(t, byHref["/slips/3"].Y, chart.DividerY)
		assert.Greater(t, byHref["/slips/5"].Y, chart.DividerY)

		// Overlapping identical Clean Hits are offset cleanly.
		dist := math.Hypot(byHref["/slips/1"].X-byHref["/slips/2"].X, byHref["/slips/1"].Y-byHref["/slips/2"].Y)
		assert.GreaterOrEqual(t, dist, 8.0)

		// Popover labels show the cut chip and outcome, never a letter or score.
		assert.Contains(t, byHref["/slips/1"].Subtitle, "Cut ~$45")
		assert.Contains(t, byHref["/slips/1"].Subtitle, "Clean Hit")
		assert.Contains(t, byHref["/slips/5"].Subtitle, "Cut ~$40")
		assert.Contains(t, byHref["/slips/5"].Subtitle, "Book Donation")
		for _, pt := range chart.Points {
			assert.NotContains(t, pt.Subtitle, "Parlay")
			assert.NotContains(t, pt.Subtitle, "Score")
		}

		// Determinism check.
		again := record.BuildProcessMatrix(entries, record.Period{Season: 2025})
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
		assert.False(t, record.BuildSkillChalkScatter(rows, record.Period{Season: 2025}).Show)
	})

	t.Run("computes implied axis, break-even diagonal, and offsets colliding labels", func(t *testing.T) {
		t.Parallel()
		rows := []record.MemberRow{
			{UserID: 1, Name: "Ada Lovelace", HitPct: f(62), ImpliedLift: f(8), WonLegs: 12, LostLegs: 7},
			{UserID: 2, Name: "Alan Turing", HitPct: f(62), ImpliedLift: f(7.5), WonLegs: 12, LostLegs: 7},
			{UserID: 3, Name: "Ben", HitPct: f(44), ImpliedLift: f(-6), WonLegs: 8, LostLegs: 10},
			{UserID: 4, Name: "Newbie", HitPct: nil, ImpliedLift: nil},
		}

		chart := record.BuildSkillChalkScatter(rows, record.Period{Season: 2025})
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

	svc := record.New(store, nil, zerolog.Nop())
	report, err := svc.LoadSeason(ctx, g.ID, record.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, report.Slips, 1)
	assert.InDelta(t, report.Book.UnitsPL, report.Slips[0].UnitsPL, 1e-9)
	assert.InDelta(t, 2.0, report.Slips[0].UnitsPL, 1e-9)
	assert.False(t, report.Slips[0].Checked)
}

func TestBuildVersusTrend(t *testing.T) {
	t.Parallel()

	makeVersus := func(id int64, weekNum int, name, winner string, cashers int, houseWon bool) record.VersusSlipEntry {
		return record.VersusSlipEntry{
			Slip: db.Slip{
				ID:        id,
				Name:      name,
				Mode:      db.SlipModeVersus,
				Status:    db.SlipGraded,
				CreatedAt: time.Date(2025, 9, 1+weekNum, 17, 0, 0, 0, time.UTC),
			},
			Week: db.Week{
				Season:     2025,
				SeasonType: nflverse.SeasonTypeRegular,
				WeekNum:    weekNum,
			},
			WinnerName:    winner,
			WinnerIsHouse: houseWon,
			CasherCount:   cashers,
			HouseWon:      houseWon,
		}
	}

	t.Run("suppresses fewer than two graded matches", func(t *testing.T) {
		t.Parallel()
		assert.False(t, record.BuildVersusTrend(nil, record.Period{Season: 2025}).Show)
		assert.False(t, record.BuildVersusTrend([]record.VersusSlipEntry{
			makeVersus(1, 1, "Only Match", "Ada", 1, false),
		}, record.Period{Season: 2025}).Show)
	})

	t.Run("accumulates club vs house score chronologically with zero line", func(t *testing.T) {
		t.Parallel()
		// Newest-first like VersusBook.Slips.
		entries := []record.VersusSlipEntry{
			makeVersus(4, 4, "Match 4", "Ben", 1, false),      // +1 -> cum +1
			makeVersus(3, 3, "Match 3", "Push", 0, false),     //  0 -> cum  0
			makeVersus(2, 2, "Match 2", "The House", 0, true), // -1 -> cum  0
			makeVersus(1, 1, "Match 1", "Ada", 2, false),      // +1 -> cum +1
		}

		chart := record.BuildVersusTrend(entries, record.Period{Season: 2025})
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 124", chart.ViewBox)
		assert.True(t, chart.HasZeroLine)
		assert.Equal(t, "Wk 1", chart.StartLabel)
		assert.Equal(t, "Wk 4", chart.EndLabel)
		assert.Contains(t, chart.PathD, " C ")
		assert.Contains(t, chart.AreaPathD, " Z")
		require.Len(t, chart.Points, 4)

		assert.Equal(t, "/slips/1", chart.Points[0].Href)
		assert.Equal(t, "positive", chart.Points[0].Tone)
		assert.Contains(t, chart.Points[0].Subtitle, "Ada won (2 cashed) · cum +1")
		assert.Less(t, chart.Points[0].Y, chart.ZeroY)

		assert.Equal(t, "/slips/2", chart.Points[1].Href)
		assert.Equal(t, "danger", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "The House won (0 cashed) · cum 0")
		assert.InDelta(t, chart.ZeroY, chart.Points[1].Y, 0.2)

		assert.Equal(t, "/slips/3", chart.Points[2].Href)
		assert.Equal(t, "neutral", chart.Points[2].Tone)
		assert.Contains(t, chart.Points[2].Subtitle, "Push (0 cashed) · cum 0")

		assert.Equal(t, "/slips/4", chart.Points[3].Href)
		assert.Equal(t, "positive", chart.Points[3].Tone)
		// GroupBeatsHouse (2) - HouseWins (1) = +1.
		assert.Contains(t, chart.Points[3].Subtitle, "cum +1")
	})
}

func TestBuildPickEmTrend(t *testing.T) {
	t.Parallel()

	f := func(v float64) *float64 { return &v }
	makeWeek := func(weekNum, wins, losses, pushes int, pct *float64, top ...string) pickem.WeekRow {
		return pickem.WeekRow{
			Week: db.Week{
				Season:     2025,
				SeasonType: nflverse.SeasonTypeRegular,
				WeekNum:    weekNum,
			},
			Label: fmt.Sprintf("Week %d", weekNum),
			Totals: pickem.Totals{
				Wins:    wins,
				Losses:  losses,
				Pushes:  pushes,
				Decided: wins + losses,
				WinPct:  pct,
			},
			TopPickers: top,
		}
	}

	t.Run("suppresses fewer than two graded weeks", func(t *testing.T) {
		t.Parallel()
		assert.False(t, record.BuildPickEmTrend(nil, record.Period{Season: 2025}).Show)
		assert.False(t, record.BuildPickEmTrend([]pickem.WeekRow{
			makeWeek(1, 5, 3, 0, f(62.5), "Ada"),
			makeWeek(2, 0, 0, 1, nil),
		}, record.Period{Season: 2025}).Show)
	})

	t.Run("plots weekly win pct chronologically with 50% reference line", func(t *testing.T) {
		t.Parallel()
		// Newest-first like pickem.Record.WeeklyRows.
		weeks := []pickem.WeekRow{
			makeWeek(3, 6, 2, 1, f(75), "Ada", "Ben"),
			makeWeek(2, 4, 4, 0, f(50), "Ben"),
			makeWeek(1, 2, 6, 0, f(25), "Ada"),
		}

		chart := record.BuildPickEmTrend(weeks, record.Period{Season: 2025})
		require.True(t, chart.Show)
		assert.Equal(t, "0 0 320 124", chart.ViewBox)
		assert.True(t, chart.HasZeroLine)
		assert.Equal(t, "0%", chart.YMinLabel)
		assert.Equal(t, "100%", chart.YMaxLabel)
		assert.Equal(t, "Wk 1", chart.StartLabel)
		assert.Equal(t, "Wk 3", chart.EndLabel)
		// Midpoint of plot area [14, 102] is 58.
		assert.InDelta(t, 58.0, chart.ZeroY, 0.2)
		require.Len(t, chart.Points, 3)

		assert.Equal(t, "danger", chart.Points[0].Tone)
		assert.Greater(t, chart.Points[0].Y, chart.ZeroY)
		assert.Contains(t, chart.Points[0].Subtitle, "25% (2-6) · Top: Ada")

		assert.Equal(t, "neutral", chart.Points[1].Tone)
		assert.InDelta(t, chart.ZeroY, chart.Points[1].Y, 0.2)
		assert.Contains(t, chart.Points[1].Subtitle, "50% (4-4) · Top: Ben")

		assert.Equal(t, "positive", chart.Points[2].Tone)
		assert.Less(t, chart.Points[2].Y, chart.ZeroY)
		assert.Contains(t, chart.Points[2].Subtitle, "75% (6-2-1) · Top: Ada, Ben")
	})
}

func TestBuildMemberTrend(t *testing.T) {
	t.Parallel()

	f := func(v float64) *float64 { return &v }

	t.Run("suppresses unknown mode and enforces mode isolation", func(t *testing.T) {
		t.Parallel()
		bets := []record.MemberBet{
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1},
				Slip: db.Slip{ID: 1},
				Leg:  db.Leg{ID: 1, Odds: 100, Result: parlay.Won},
			},
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2},
				Slip: db.Slip{ID: 2},
				Leg:  db.Leg{ID: 2, Odds: -110, Result: parlay.Lost},
			},
		}
		assert.False(
			t,
			record.BuildMemberTrend(
				record.MemberTrendInput{Mode: "unknown", Period: record.Period{Season: 2025}, CoOpBets: bets},
			).Show,
		)
		assert.False(
			t,
			record.BuildMemberTrend(
				record.MemberTrendInput{Mode: "versus", Period: record.Period{Season: 2025}, CoOpBets: bets},
			).Show,
		)
		assert.False(
			t,
			record.BuildMemberTrend(
				record.MemberTrendInput{Mode: "pickem", Period: record.Period{Season: 2025}, CoOpBets: bets},
			).Show,
		)
	})

	t.Run("co-op mode accumulates flat-unit decided leg P/L", func(t *testing.T) {
		t.Parallel()
		bets := []record.MemberBet{
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 3},
				Slip: db.Slip{ID: 3, CreatedAt: time.Date(2025, 9, 21, 17, 0, 0, 0, time.UTC)},
				Leg:  db.Leg{ID: 3, Selection: "KC ML", Odds: 100, Result: parlay.Push}, // ignored
			},
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2},
				Slip: db.Slip{ID: 2, CreatedAt: time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC)},
				Leg:  db.Leg{ID: 2, Selection: "SF -3", Odds: -110, Result: parlay.Lost}, // -1.0u -> cum +1.0u
			},
			{
				Week:         db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1},
				Slip:         db.Slip{ID: 1, CreatedAt: time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)},
				SlipChecked:  true,
				SlipCutShare: 0.10,
				Leg:          db.Leg{ID: 1, Selection: "BUF ML", Odds: 200, Result: parlay.Won}, // +2.0u -> cum +2.0u
				LegGrade:     string(analyzer.PriceTagGood),
			},
		}

		// Single decided leg suppresses.
		assert.False(t, record.BuildMemberTrend(record.MemberTrendInput{
			Mode:     "parlays",
			Period:   record.Period{Season: 2025},
			CoOpBets: []record.MemberBet{bets[0], bets[2]},
		}).Show)

		chart := record.BuildMemberTrend(record.MemberTrendInput{
			Mode:     "parlays",
			Period:   record.Period{Season: 2025},
			CoOpBets: bets,
		})
		require.True(t, chart.Show)
		assert.True(t, chart.HasZeroLine)
		require.Len(t, chart.Points, 2)
		assert.Equal(t, "/slips/1", chart.Points[0].Href)
		assert.Equal(t, "positive", chart.Points[0].Tone)
		assert.Contains(t, chart.Points[0].Subtitle, "+2.0u (cum +2.0u) · Cut ~$10 · Won")
		assert.Equal(t, "/slips/2", chart.Points[1].Href)
		assert.Equal(t, "danger", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "-1.0u (cum +1.0u) · Lost")
	})

	t.Run("versus mode matches BuildVersus UnitsPL", func(t *testing.T) {
		t.Parallel()
		matches := []record.VersusMemberMatch{
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 3},
				Slip: db.Slip{
					ID:        30,
					Name:      "Week 3 Versus",
					CreatedAt: time.Date(2025, 9, 21, 17, 0, 0, 0, time.UTC),
				},
				Rank:            2,
				Status:          slips.VersusStatusPush,
				CombinedDecimal: 3.0,
			},
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2},
				Slip: db.Slip{
					ID:        20,
					Name:      "Week 2 Versus",
					CreatedAt: time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC),
				},
				Rank:            3,
				Status:          slips.VersusStatusLost,
				CombinedDecimal: 4.0, // -1.0u -> cum +2.5u
			},
			{
				Week: db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1},
				Slip: db.Slip{
					ID:        10,
					Name:      "Week 1 Versus",
					CreatedAt: time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
				},
				Rank:            1,
				Status:          slips.VersusStatusWon,
				CombinedDecimal: 4.5, // +3.5u -> cum +3.5u
			},
		}

		assert.False(t, record.BuildMemberTrend(record.MemberTrendInput{
			Mode:          "versus",
			Period:        record.Period{Season: 2025},
			VersusMatches: matches[:1],
		}).Show)

		chart := record.BuildMemberTrend(record.MemberTrendInput{
			Mode:          "versus",
			Period:        record.Period{Season: 2025},
			VersusMatches: matches,
		})
		require.True(t, chart.Show)
		assert.True(t, chart.HasZeroLine)
		require.Len(t, chart.Points, 3)

		assert.Equal(t, "/slips/10", chart.Points[0].Href)
		assert.Equal(t, "positive", chart.Points[0].Tone)
		assert.Contains(t, chart.Points[0].Subtitle, "+3.5u (cum +3.5u) · Cashed · #1")

		assert.Equal(t, "/slips/20", chart.Points[1].Href)
		assert.Equal(t, "danger", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "-1.0u (cum +2.5u) · Bust · #3")

		assert.Equal(t, "/slips/30", chart.Points[2].Href)
		assert.Equal(t, "neutral", chart.Points[2].Tone)
		assert.Contains(t, chart.Points[2].Subtitle, "0.0u (cum +2.5u) · Push · #2")
	})

	t.Run("pickem mode plots weekly win pct with 50% line", func(t *testing.T) {
		t.Parallel()
		weeks := []pickem.MemberWeekHistory{
			{
				Week:   db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2},
				Label:  "Week 2",
				Totals: pickem.Totals{Wins: 3, Losses: 1, Decided: 4, WinPct: f(75)},
			},
			{
				Week:   db.Week{Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1},
				Label:  "Week 1",
				Totals: pickem.Totals{Wins: 1, Losses: 3, Decided: 4, WinPct: f(25)},
			},
		}

		assert.False(t, record.BuildMemberTrend(record.MemberTrendInput{
			Mode:        "pickem",
			Period:      record.Period{Season: 2025},
			PickEmWeeks: weeks[:1],
		}).Show)

		chart := record.BuildMemberTrend(record.MemberTrendInput{
			Mode:        "pickem",
			Period:      record.Period{Season: 2025},
			PickEmWeeks: weeks,
		})
		require.True(t, chart.Show)
		assert.True(t, chart.HasZeroLine)
		assert.Equal(t, "0%", chart.YMinLabel)
		assert.Equal(t, "100%", chart.YMaxLabel)
		assert.InDelta(t, 58.0, chart.ZeroY, 0.2)
		require.Len(t, chart.Points, 2)
		assert.Equal(t, "danger", chart.Points[0].Tone)
		assert.Contains(t, chart.Points[0].Subtitle, "25% (1-3)")
		assert.Equal(t, "positive", chart.Points[1].Tone)
		assert.Contains(t, chart.Points[1].Subtitle, "75% (3-1)")
	})
}

func TestBuildUnitsCurveMarksOnlyExtremesAndLatestOnLongCurves(t *testing.T) {
	t.Parallel()

	entries := make([]record.SlipEntry, 45)
	for i := range entries {
		units := 0.0
		result := parlay.Push
		switch i {
		case 5:
			units = -10
			result = parlay.Lost
		case 20:
			units = 30
			result = parlay.Won
		case 44:
			units = 1
			result = parlay.Won
		default:
			if i > 20 {
				units = -0.05
				result = parlay.Lost
			}
		}
		entries[i] = makeSlipEntry(int64(i+1), i+1, fmt.Sprintf("Slip %d", i+1), result, units, false, false, 0)
	}

	chart := record.BuildUnitsCurve(entries, record.Period{Season: 2025})
	require.True(t, chart.Show)
	require.Len(t, chart.Points, 45)
	assert.Contains(t, chart.PathD, " C ", "the full long line still draws")
	marked := 0
	for i, pt := range chart.Points {
		if pt.Marked {
			marked++
			assert.Contains(t, []int{5, 20, 44}, i)
		}
	}
	assert.Equal(t, 3, marked)
	assert.True(t, chart.Points[5].Marked, "low")
	assert.True(t, chart.Points[20].Marked, "high")
	assert.True(t, chart.Points[44].Marked, "latest")

	short := record.BuildUnitsCurve(entries[:3], record.Period{Season: 2025})
	require.True(t, short.Show)
	for _, pt := range short.Points {
		assert.True(t, pt.Marked, "short curves keep every point marked")
	}
}

func TestChartWeekLabelsIncludeYearOnlyForAllTime(t *testing.T) {
	t.Parallel()

	first := makeSlipEntry(1, 1, "First", parlay.Won, 1, false, false, 0)
	first.Week.Season = 2025
	second := makeSlipEntry(2, 2, "Second", parlay.Won, 1, false, false, 0)
	second.Week.Season = 2026

	allTime := record.BuildUnitsCurve([]record.SlipEntry{first, second}, record.Period{})
	require.True(t, allTime.Show)
	assert.Equal(t, "2025 Wk 1", allTime.StartLabel)
	assert.Equal(t, "2026 Wk 2", allTime.EndLabel)
	assert.Contains(t, allTime.Points[0].Title, "2025 · Week 1")

	named := record.BuildUnitsCurve([]record.SlipEntry{first, second}, record.Period{Season: 2025})
	require.True(t, named.Show)
	assert.Equal(t, "Wk 1", named.StartLabel)
	assert.Equal(t, "Wk 2", named.EndLabel)
	assert.Contains(t, named.Points[0].Title, "Week 1")
	assert.NotContains(t, named.Points[0].Title, "2025 ·")
}

func TestBuildSkillChalkScatterPeriodLinks(t *testing.T) {
	t.Parallel()

	f := func(v float64) *float64 { return &v }
	rows := []record.MemberRow{
		{UserID: 1, Name: "Ada Lovelace", HitPct: f(60), ImpliedLift: f(5), WonLegs: 6, LostLegs: 4},
		{UserID: 2, Name: "Ben", HitPct: f(50), ImpliedLift: f(-2), WonLegs: 5, LostLegs: 5},
	}

	named := record.BuildSkillChalkScatter(rows, record.Period{Season: 2025})
	require.True(t, named.Show)
	assert.Equal(t, "/record/members/1?season=2025", named.Points[0].Href)

	allTime := record.BuildSkillChalkScatter(rows, record.Period{})
	require.True(t, allTime.Show)
	assert.Equal(t, "/record/members/1", allTime.Points[0].Href)
}
