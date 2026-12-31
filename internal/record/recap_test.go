package record_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestBuildWeeklyRecapAllModesAndAwards(t *testing.T) {
	t.Parallel()

	week := db.Week{ID: 10, Season: 2025, SeasonType: 2, WeekNum: 7}
	base := time.Date(2025, 10, 19, 17, 0, 0, 0, time.UTC)

	ada := db.User{ID: 1, Name: "Ada"}
	ben := db.User{ID: 2, Name: "Ben"}
	cam := db.User{ID: 3, Name: "Cam"}
	users := []db.User{ada, ben, cam}

	// Co-Op slip 1: WON with deep dip (20% in Q3) -> Cardiologist's Nightmare.
	coopWin := db.SlipWithLegs{
		Slip: db.Slip{
			ID:        101,
			Name:      "Sunday Comeback",
			Mode:      db.SlipModeCoOp,
			Status:    db.SlipGraded,
			Result:    parlay.Won,
			CreatedAt: base.Add(time.Hour),
		},
		Legs: []db.Leg{
			{ID: 1, SlipID: 101, UserID: ada.ID, Odds: -110, Selection: "BUF ML", Result: parlay.Won},
			{ID: 2, SlipID: 101, UserID: ben.ID, Odds: 150, Selection: "DET -3.5", Result: parlay.Won},
		},
	}

	// Co-Op slip 2: LOST with high peak (84% in Q4) and sole killer Cam -> Brutal Beat + Terrorist.
	coopLoss := db.SlipWithLegs{
		Slip: db.Slip{
			ID:        102,
			Name:      "Late Collapse",
			Mode:      db.SlipModeCoOp,
			Status:    db.SlipGraded,
			Result:    parlay.Lost,
			CreatedAt: base,
		},
		Legs: []db.Leg{
			{ID: 3, SlipID: 102, UserID: ada.ID, Odds: 120, Selection: "KC ML", Result: parlay.Won},
			{ID: 4, SlipID: 102, UserID: cam.ID, Odds: -110, Selection: "DAL -2.5", Result: parlay.Lost},
		},
	}

	// Versus slip: Ben cashes +350, Ada busts -> House Slayer = Ben.
	versus := db.SlipWithLegs{
		Slip: db.Slip{
			ID:            201,
			Name:          "Versus Showdown",
			Mode:          db.SlipModeVersus,
			LegsPerMember: 2,
			Status:        db.SlipGraded,
			Result:        parlay.Won,
			CreatedAt:     base.Add(2 * time.Hour),
		},
		Legs: []db.Leg{
			{ID: 5, SlipID: 201, UserID: ben.ID, Odds: 100, Selection: "BAL ML", Result: parlay.Won},
			{ID: 6, SlipID: 201, UserID: ben.ID, Odds: 125, Selection: "PHI ML", Result: parlay.Won},
			{ID: 7, SlipID: 201, UserID: ada.ID, Odds: -110, Selection: "SF ML", Result: parlay.Lost},
			{ID: 8, SlipID: 201, UserID: ada.ID, Odds: 110, Selection: "GB ML", Result: parlay.Won},
		},
	}

	// Open slip must be ignored completely.
	openSlip := db.SlipWithLegs{
		Slip: db.Slip{
			ID:     301,
			Name:   "Ignored Open",
			Mode:   db.SlipModeCoOp,
			Status: db.SlipOpen,
		},
		Legs: []db.Leg{
			{ID: 9, SlipID: 301, UserID: cam.ID, Odds: 500, Selection: "NYJ ML", Result: parlay.Won},
		},
	}

	snapshots := map[int64][]db.LiveProbSnapshot{
		101: {
			{ID: 1, SlipID: 101, RecordedAt: base, ProbBps: 4500, State: "SCHEDULED"},
			{ID: 2, SlipID: 101, RecordedAt: base.Add(time.Hour), ProbBps: 2000, State: "LIVE", ClockLabel: "Q3 8:12"},
			{
				ID:         3,
				SlipID:     101,
				RecordedAt: base.Add(2 * time.Hour),
				ProbBps:    7800,
				State:      "LIVE",
				ClockLabel: "Q4 1:05",
				EventNote:  "42-yard TD bomb",
			},
			{ID: 4, SlipID: 101, RecordedAt: base.Add(3 * time.Hour), ProbBps: 10000, State: "CASHED"},
		},
		102: {
			{ID: 5, SlipID: 102, RecordedAt: base, ProbBps: 5000, State: "SCHEDULED"},
			{ID: 6, SlipID: 102, RecordedAt: base.Add(time.Hour), ProbBps: 8400, State: "LIVE", ClockLabel: "Q4 2:10"},
			{
				ID:         7,
				SlipID:     102,
				RecordedAt: base.Add(2 * time.Hour),
				ProbBps:    2200,
				State:      "LIVE",
				ClockLabel: "Q4 0:42",
				EventNote:  "3rd & 8 sack",
			},
			{ID: 8, SlipID: 102, RecordedAt: base.Add(3 * time.Hour), ProbBps: 0, State: "BUSTED"},
		},
	}

	pickEm := []db.PickEmPick{
		{ID: 1, UserID: ada.ID, Result: parlay.Won},
		{ID: 2, UserID: ada.ID, Result: parlay.Won},
		{ID: 3, UserID: ben.ID, Result: parlay.Won},
		{ID: 4, UserID: ben.ID, Result: parlay.Won},
		{ID: 5, UserID: cam.ID, Result: parlay.Lost},
		{ID: 6, UserID: cam.ID, Result: parlay.Push},
		{ID: 7, UserID: cam.ID, Result: parlay.Pending},
	}

	grades := replay.RecordGrades{
		SlipSummaries: map[int64]replay.SlipReviewSummary{
			101: {Checked: true, CutShare: 0.04},
			102: {Checked: true, CalloutCode: analyzer.CalloutConflict, CutShare: 0.08},
		},
	}

	recap := record.BuildWeeklyRecap(
		week,
		[]db.Week{week},
		[]db.SlipWithLegs{coopLoss, coopWin, versus, openSlip},
		snapshots,
		pickEm,
		users,
		grades,
	)

	// Co-Op rollup (newest-first).
	assert.Equal(t, 2, recap.CoOp.TotalSlips)
	assert.Equal(t, 1, recap.CoOp.Wins)
	assert.Equal(t, 1, recap.CoOp.Losses)
	assert.Equal(t, 0, recap.CoOp.Pushes)
	require.Len(t, recap.CoOp.Slips, 2)
	assert.Equal(t, int64(101), recap.CoOp.Slips[0].Slip.ID)
	assert.True(t, recap.CoOp.Slips[0].Checked)
	assert.InDelta(t, 0.04, recap.CoOp.Slips[0].CutShare, 1e-9)
	assert.Equal(t, "clean_hit", recap.CoOp.Slips[0].ProcessOutcome.Key)
	assert.True(t, recap.CoOp.Slips[0].Autopsy.Show)
	assert.Equal(t, int64(102), recap.CoOp.Slips[1].Slip.ID)
	assert.Equal(t, "book_donation", recap.CoOp.Slips[1].ProcessOutcome.Key)
	assert.Equal(t, cam.ID, recap.CoOp.Slips[1].Autopsy.SoleKillerUserID)

	// Versus rollup.
	assert.Equal(t, 1, recap.Versus.TotalMatches)
	assert.Equal(t, 1, recap.Versus.GroupBeatsHouse)
	assert.Equal(t, 0, recap.Versus.HouseWins)
	assert.Equal(t, 1, recap.Versus.TotalCashers)
	require.Len(t, recap.Versus.Matches, 1)
	assert.Equal(t, "Ben", recap.Versus.Matches[0].WinnerName)
	assert.False(t, recap.Versus.Matches[0].WinnerIsHouse)
	assert.Equal(t, 350, recap.Versus.Matches[0].WinningOdds)

	// Pick-Em rollup (Ada & Ben tied at 2-0).
	assert.Equal(t, 6, recap.PickEm.TotalPicks)
	assert.Equal(t, 4, recap.PickEm.Wins)
	assert.Equal(t, 1, recap.PickEm.Losses)
	assert.Equal(t, 1, recap.PickEm.Pushes)
	assert.InDelta(t, 80.0, recap.PickEm.HitPct, 0.01)
	assert.Equal(t, []string{"Ada", "Ben"}, recap.PickEm.TopPickers)
	assert.Equal(t, 2, recap.PickEm.TopWins)
	assert.Equal(t, 2, recap.PickEm.TopDecided)

	// All 5 superlatives earned in deterministic order.
	require.Len(t, recap.Awards, 5)

	assert.Equal(t, record.AwardWeeklyMVP, recap.Awards[0].Code)
	assert.Equal(t, "Ben", recap.Awards[0].WinnerName) // 3-0 (100%) vs Ada 3-1 (75%)
	assert.Equal(t, "praise", recap.Awards[0].Tone)
	assert.Contains(t, recap.Awards[0].Detail, "% implied")

	assert.Equal(t, record.AwardCardiologistNightmare, recap.Awards[1].Code)
	assert.Equal(t, "Sunday Comeback", recap.Awards[1].WinnerName)
	assert.Contains(t, recap.Awards[1].StatLine, "20%")
	assert.Contains(t, recap.Awards[1].StatLine, "Q3 8:12")
	assert.Equal(t, int64(101), recap.Awards[1].SlipID)

	assert.Equal(t, record.AwardBrutalBeat, recap.Awards[2].Code)
	assert.Equal(t, "Late Collapse", recap.Awards[2].WinnerName)
	assert.Contains(t, recap.Awards[2].StatLine, "84%")
	assert.Contains(t, recap.Awards[2].StatLine, "3rd & 8 sack")
	assert.Contains(t, recap.Awards[2].Detail, "DAL -2.5")
	assert.Equal(t, int64(102), recap.Awards[2].SlipID)

	assert.Equal(t, record.AwardWeeklyTerrorist, recap.Awards[3].Code)
	assert.Equal(t, "Cam", recap.Awards[3].WinnerName)
	assert.Equal(t, "1 sole killer", recap.Awards[3].StatLine)
	assert.Contains(t, recap.Awards[3].Detail, "DAL -2.5")
	assert.Contains(t, recap.Awards[3].Detail, "% implied")

	assert.Equal(t, record.AwardHouseSlayer, recap.Awards[4].Code)
	assert.Equal(t, "Ben", recap.Awards[4].WinnerName)
	assert.Contains(t, recap.Awards[4].StatLine, "+350")
	assert.Contains(t, recap.Awards[4].StatLine, "% implied")
	assert.Equal(t, int64(201), recap.Awards[4].SlipID)
}

func TestBuildWeeklyRecapAwardThresholdsAndOmissions(t *testing.T) {
	t.Parallel()

	week := db.Week{ID: 1, Season: 2025, SeasonType: 2, WeekNum: 1}
	base := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	ada := db.User{ID: 1, Name: "Ada"}
	ben := db.User{ID: 2, Name: "Ben"}

	t.Run("snapshot thresholds and missing snapshots omit swing awards", func(t *testing.T) {
		t.Parallel()
		winMild := db.SlipWithLegs{
			Slip: db.Slip{ID: 1, Name: "Mild Win", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Won},
			Legs: []db.Leg{{ID: 1, SlipID: 1, UserID: ada.ID, Odds: -110, Selection: "BUF ML", Result: parlay.Won}},
		}
		lossMild := db.SlipWithLegs{
			Slip: db.Slip{ID: 2, Name: "Mild Loss", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Lost},
			Legs: []db.Leg{
				{ID: 2, SlipID: 2, UserID: ada.ID, Odds: -110, Selection: "MIA ML", Result: parlay.Lost},
				{ID: 3, SlipID: 2, UserID: ben.ID, Odds: -110, Selection: "NE ML", Result: parlay.Lost},
			},
		}
		snaps := map[int64][]db.LiveProbSnapshot{
			// Trough 40% (> 35%) -> no Cardiologist's Nightmare.
			1: {
				{ID: 1, SlipID: 1, RecordedAt: base, ProbBps: 5000, State: "SCHEDULED"},
				{ID: 2, SlipID: 1, RecordedAt: base.Add(time.Hour), ProbBps: 4000, State: "LIVE"},
				{ID: 3, SlipID: 1, RecordedAt: base.Add(2 * time.Hour), ProbBps: 10000, State: "CASHED"},
			},
			// Peak 45% (< 50%) -> no Brutal Beat.
			2: {
				{ID: 4, SlipID: 2, RecordedAt: base, ProbBps: 4000, State: "SCHEDULED"},
				{ID: 5, SlipID: 2, RecordedAt: base.Add(time.Hour), ProbBps: 4500, State: "LIVE"},
				{ID: 6, SlipID: 2, RecordedAt: base.Add(2 * time.Hour), ProbBps: 0, State: "BUSTED"},
			},
		}

		recap := record.BuildWeeklyRecap(
			week,
			[]db.Week{week},
			[]db.SlipWithLegs{winMild, lossMild},
			snaps,
			nil,
			[]db.User{ada, ben},
			replay.RecordGrades{},
		)
		codes := awardCodes(recap.Awards)
		assert.NotContains(t, codes, record.AwardCardiologistNightmare)
		assert.NotContains(t, codes, record.AwardBrutalBeat)
		assert.NotContains(t, codes, record.AwardWeeklyTerrorist)
		assert.NotContains(t, codes, record.AwardHouseSlayer)
		assert.Contains(t, codes, record.AwardWeeklyMVP) // Ada is 1-1 (2 decided legs)
	})

	t.Run("MVP falls back to longest dog win >= +120 when nobody has 2 decided legs", func(t *testing.T) {
		t.Parallel()
		slip := db.SlipWithLegs{
			Slip: db.Slip{ID: 1, Name: "Single", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Won},
			Legs: []db.Leg{
				{ID: 1, SlipID: 1, UserID: ada.ID, Odds: 110, Selection: "Short dog", Result: parlay.Won},
				{ID: 2, SlipID: 1, UserID: ben.ID, Odds: 185, Selection: "Big dog", Result: parlay.Won},
			},
		}
		recap := record.BuildWeeklyRecap(
			week,
			[]db.Week{week},
			[]db.SlipWithLegs{slip},
			nil,
			nil,
			[]db.User{ada, ben},
			replay.RecordGrades{},
		)
		require.Len(t, recap.Awards, 1)
		assert.Equal(t, record.AwardWeeklyMVP, recap.Awards[0].Code)
		assert.Equal(t, "Ben", recap.Awards[0].WinnerName)
		assert.Contains(t, recap.Awards[0].StatLine, "+185 (35% implied)")
	})

	t.Run("MVP omitted when nobody has 2 decided legs and no win >= +120", func(t *testing.T) {
		t.Parallel()
		slip := db.SlipWithLegs{
			Slip: db.Slip{ID: 1, Name: "Chalk", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Won},
			Legs: []db.Leg{
				{ID: 1, SlipID: 1, UserID: ada.ID, Odds: -150, Selection: "Heavy fav", Result: parlay.Won},
			},
		}
		recap := record.BuildWeeklyRecap(
			week,
			[]db.Week{week},
			[]db.SlipWithLegs{slip},
			nil,
			nil,
			[]db.User{ada},
			replay.RecordGrades{},
		)
		assert.Empty(t, recap.Awards)
	})

	t.Run("House Slayer omitted when House wins Versus match", func(t *testing.T) {
		t.Parallel()
		vs := db.SlipWithLegs{
			Slip: db.Slip{
				ID:            10,
				Name:          "House Sweep",
				Mode:          db.SlipModeVersus,
				LegsPerMember: 1,
				Status:        db.SlipGraded,
				Result:        parlay.Lost,
			},
			Legs: []db.Leg{
				{ID: 1, SlipID: 10, UserID: ada.ID, Odds: -110, Selection: "BUF ML", Result: parlay.Lost},
			},
		}
		recap := record.BuildWeeklyRecap(
			week,
			[]db.Week{week},
			[]db.SlipWithLegs{vs},
			nil,
			nil,
			[]db.User{ada},
			replay.RecordGrades{},
		)
		assert.Equal(t, 1, recap.Versus.HouseWins)
		assert.Equal(t, 0, recap.Versus.GroupBeatsHouse)
		assert.NotContains(t, awardCodes(recap.Awards), record.AwardHouseSlayer)
		// Versus sole loser must NOT trigger Co-Op Terrorist of the Week.
		assert.NotContains(t, awardCodes(recap.Awards), record.AwardWeeklyTerrorist)
	})
}

func TestBuildWeeklyRecapTerroristTieIsShared(t *testing.T) {
	t.Parallel()

	week := db.Week{ID: 1, Season: 2025, SeasonType: 2, WeekNum: 2}
	ada := db.User{ID: 1, Name: "Ada"}
	ben := db.User{ID: 2, Name: "Ben"}

	slip1 := db.SlipWithLegs{
		Slip: db.Slip{ID: 1, Name: "S1", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Lost},
		Legs: []db.Leg{
			{ID: 1, SlipID: 1, UserID: ben.ID, Odds: -110, Selection: "BUF ML", Result: parlay.Lost},
			{ID: 2, SlipID: 1, UserID: ada.ID, Odds: -110, Selection: "KC ML", Result: parlay.Won},
		},
	}
	slip2 := db.SlipWithLegs{
		Slip: db.Slip{ID: 2, Name: "S2", Mode: db.SlipModeCoOp, Status: db.SlipGraded, Result: parlay.Lost},
		Legs: []db.Leg{
			{ID: 3, SlipID: 2, UserID: ada.ID, Odds: -110, Selection: "SF ML", Result: parlay.Lost},
			{ID: 4, SlipID: 2, UserID: ben.ID, Odds: -110, Selection: "BAL ML", Result: parlay.Won},
		},
	}

	recap := record.BuildWeeklyRecap(
		week,
		[]db.Week{week},
		[]db.SlipWithLegs{slip1, slip2},
		nil,
		nil,
		[]db.User{ada, ben},
		replay.RecordGrades{},
	)

	var terrorist *record.WeeklyAward
	for i := range recap.Awards {
		if recap.Awards[i].Code == record.AwardWeeklyTerrorist {
			terrorist = &recap.Awards[i]
		}
	}
	require.NotNil(t, terrorist)
	assert.Equal(t, "Ada & Ben", terrorist.WinnerName)
	assert.Equal(t, "1 sole killer", terrorist.StatLine)
	assert.Contains(t, terrorist.Detail, "SF ML")
	assert.Contains(t, terrorist.Detail, "BUF ML")
}

func TestBuildWeeklyRecapEmptyModes(t *testing.T) {
	t.Parallel()

	week := db.Week{ID: 1, Season: 2025, SeasonType: 2, WeekNum: 1}
	recap := record.BuildWeeklyRecap(week, nil, nil, nil, nil, nil, replay.RecordGrades{})
	assert.Equal(t, week, recap.Week)
	assert.Equal(t, 0, recap.CoOp.TotalSlips)
	assert.Equal(t, 0, recap.Versus.TotalMatches)
	assert.Equal(t, 0, recap.PickEm.TotalPicks)
	assert.Empty(t, recap.Awards)
}

func awardCodes(awards []record.WeeklyAward) []record.WeeklyAwardCode {
	out := make([]record.WeeklyAwardCode, 0, len(awards))
	for _, a := range awards {
		out = append(out, a.Code)
	}
	return out
}
