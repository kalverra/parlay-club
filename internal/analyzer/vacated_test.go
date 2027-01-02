package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestEnrichGameInjuriesAndVacated(t *testing.T) {
	t.Parallel()

	mkWeek := func(id, name, team, pos string, week, snaps int, snapPct, ts, cs float64, targets, carries int) db.NFLversePlayerWeek {
		return db.NFLversePlayerWeek{
			ESPNID:       id,
			Season:       2026,
			SeasonType:   2,
			WeekNum:      week,
			Team:         team,
			PlayerName:   name,
			Position:     pos,
			OffenseSnaps: snaps,
			OffensePct:   snapPct,
			TargetShare:  ts,
			CarryShare:   cs,
			Targets:      targets,
			Carries:      carries,
		}
	}

	t.Run("filters practice squad, low-usage, and stale IR while keeping fresh starters", func(t *testing.T) {
		t.Parallel()

		// Weeks 1-4 played by BUF. We evaluate for Week 5 (beforeWeek = 5).
		// - WR1 (wr1): played wks 1-4, 24% target share -> fresh out wk 5 (0 consec missed)
		// - WR_low (wr_low): played wks 1-4, 5% target share -> low usage, must be ignored
		// - WR_stale (wr_stale): played wks 1-2, missed wks 3-4 (2 consec missed) -> stale IR, must be ignored
		// - WR_ps (wr_ps): 0 prior games -> practice squad / preseason IR, must be ignored
		// - WR2 (wr2): active, 18% target share -> top-3 active pass catcher -> beneficiary
		// - TE1 (te1): active, 15% target share -> cross-position top-3 pass catcher -> beneficiary
		// - WR4 (wr4): active, 4% target share (rank 4) -> not a beneficiary
		rows := []db.NFLversePlayerWeek{
			// Week 1
			mkWeek("wr1", "Star WR", "BUF", "WR", 1, 55, 0.88, 0.24, 0, 8, 0),
			mkWeek("wr_low", "Depth WR", "BUF", "WR", 1, 15, 0.22, 0.05, 0, 2, 0),
			mkWeek("wr_stale", "Stale WR", "BUF", "WR", 1, 50, 0.80, 0.20, 0, 7, 0),
			mkWeek("wr2", "Next WR", "BUF", "WR", 1, 48, 0.76, 0.18, 0, 6, 0),
			mkWeek("te1", "Starting TE", "BUF", "TE", 1, 45, 0.72, 0.15, 0, 5, 0),
			mkWeek("wr3", "Slot WR", "BUF", "WR", 1, 35, 0.56, 0.12, 0, 4, 0),
			mkWeek("wr4", "Deep Bench WR", "BUF", "WR", 1, 12, 0.18, 0.04, 0, 1, 0),
			// Week 2
			mkWeek("wr1", "Star WR", "BUF", "WR", 2, 54, 0.86, 0.24, 0, 8, 0),
			mkWeek("wr_low", "Depth WR", "BUF", "WR", 2, 14, 0.20, 0.05, 0, 2, 0),
			mkWeek("wr_stale", "Stale WR", "BUF", "WR", 2, 48, 0.78, 0.20, 0, 7, 0),
			mkWeek("wr2", "Next WR", "BUF", "WR", 2, 46, 0.74, 0.18, 0, 6, 0),
			mkWeek("te1", "Starting TE", "BUF", "TE", 2, 44, 0.70, 0.15, 0, 5, 0),
			mkWeek("wr3", "Slot WR", "BUF", "WR", 2, 34, 0.55, 0.12, 0, 4, 0),
			mkWeek("wr4", "Deep Bench WR", "BUF", "WR", 2, 10, 0.16, 0.04, 0, 1, 0),
			// Week 3 (wr_stale absent)
			mkWeek("wr1", "Star WR", "BUF", "WR", 3, 56, 0.89, 0.24, 0, 8, 0),
			mkWeek("wr_low", "Depth WR", "BUF", "WR", 3, 12, 0.19, 0.05, 0, 2, 0),
			mkWeek("wr2", "Next WR", "BUF", "WR", 3, 47, 0.75, 0.18, 0, 6, 0),
			mkWeek("te1", "Starting TE", "BUF", "TE", 3, 43, 0.69, 0.15, 0, 5, 0),
			mkWeek("wr3", "Slot WR", "BUF", "WR", 3, 36, 0.57, 0.12, 0, 4, 0),
			mkWeek("wr4", "Deep Bench WR", "BUF", "WR", 3, 11, 0.17, 0.04, 0, 1, 0),
			// Week 4 (wr_stale absent again -> 2 consec missed)
			mkWeek("wr1", "Star WR", "BUF", "WR", 4, 52, 0.85, 0.24, 0, 8, 0),
			mkWeek("wr_low", "Depth WR", "BUF", "WR", 4, 13, 0.21, 0.05, 0, 2, 0),
			mkWeek("wr2", "Next WR", "BUF", "WR", 4, 49, 0.78, 0.18, 0, 6, 0),
			mkWeek("te1", "Starting TE", "BUF", "TE", 4, 45, 0.71, 0.15, 0, 5, 0),
			mkWeek("wr3", "Slot WR", "BUF", "WR", 4, 33, 0.54, 0.12, 0, 4, 0),
			mkWeek("wr4", "Deep Bench WR", "BUF", "WR", 4, 10, 0.16, 0.04, 0, 1, 0),
			// Week 5 (future leak check: must be ignored when beforeWeek=5)
			mkWeek("wr_ps", "Practice Squad WR", "BUF", "WR", 5, 50, 0.80, 0.25, 0, 9, 0),
		}

		game := analyzer.Game{
			Home: "BUF",
			Away: "MIA",
			Injuries: map[string][]analyzer.Injury{
				"BUF": {
					{AthleteID: "wr_ps", FullName: "Practice Squad WR", Position: "WR", Status: "Injured Reserve"},
					{AthleteID: "wr_low", FullName: "Depth WR", Position: "WR", Status: "Out"},
					{AthleteID: "wr_stale", FullName: "Stale WR", Position: "WR", Status: "Injured Reserve"},
					{AthleteID: "wr1", FullName: "Star WR", Position: "WR", Status: "Out"},
				},
			},
		}

		analyzer.EnrichGameInjuriesAndVacated(&game, rows, 5)

		// All BUF injuries should be marked HasUsageHistory=true
		for _, inj := range game.Injuries["BUF"] {
			assert.True(t, inj.HasUsageHistory, "expected HasUsageHistory for %s", inj.FullName)
		}

		// WR2 and cross-position TE1 should get receiving vacated impact from Star WR ONLY.
		wr2Imp, ok := game.LookupVacatedImpact("BUF", "wr2", "Next WR")
		require.True(t, ok, "WR2 should receive vacated receiving impact")
		assert.True(t, wr2Imp.Receiving)
		assert.False(t, wr2Imp.Rushing)
		assert.Equal(t, []string{"Star WR"}, wr2Imp.ReceivingOut)

		te1Imp, ok := game.LookupVacatedImpact("BUF", "te1", "Starting TE")
		require.True(t, ok, "TE1 (top-3 pass catcher) should receive cross-pos vacated receiving impact")
		assert.True(t, te1Imp.Receiving)
		assert.Equal(t, []string{"Star WR"}, te1Imp.ReceivingOut)

		// WR4 (rank 4, 4% target share) should NOT be a beneficiary.
		_, ok = game.LookupVacatedImpact("BUF", "wr4", "Deep Bench WR")
		assert.False(t, ok, "deep bench WR4 should not receive vacated impact")
	})

	t.Run("fresh lead RB out boosts top-2 active RBs only, not WRs", func(t *testing.T) {
		t.Parallel()

		rows := []db.NFLversePlayerWeek{
			mkWeek("rb1", "Lead RB", "DET", "RB", 1, 45, 0.70, 0.08, 0.62, 3, 18),
			mkWeek("rb2", "Backup RB", "DET", "RB", 1, 18, 0.28, 0.04, 0.28, 1, 8),
			mkWeek("wr1", "Alpha WR", "DET", "WR", 1, 55, 0.88, 0.26, 0, 9, 0),
			mkWeek("rb1", "Lead RB", "DET", "RB", 2, 44, 0.68, 0.07, 0.60, 2, 17),
			mkWeek("rb2", "Backup RB", "DET", "RB", 2, 19, 0.30, 0.05, 0.30, 2, 9),
			mkWeek("wr1", "Alpha WR", "DET", "WR", 2, 54, 0.86, 0.25, 0, 8, 0),
		}
		game := analyzer.Game{
			Home: "DET",
			Away: "CHI",
			Injuries: map[string][]analyzer.Injury{
				"DET": {
					{AthleteID: "rb1", FullName: "Lead RB", Position: "RB", Status: "Out"},
				},
			},
		}

		analyzer.EnrichGameInjuriesAndVacated(&game, rows, 3)

		rb2Imp, ok := game.LookupVacatedImpact("DET", "rb2", "Backup RB")
		require.True(t, ok)
		assert.True(t, rb2Imp.Rushing)
		assert.False(t, rb2Imp.Receiving)
		assert.Equal(t, []string{"Lead RB"}, rb2Imp.RushingOut)

		_, ok = game.LookupVacatedImpact("DET", "wr1", "Alpha WR")
		assert.False(t, ok, "RB out should not boost WR")
	})

	t.Run("starting QB freshly out suppresses receiving vacated boost", func(t *testing.T) {
		t.Parallel()

		rows := []db.NFLversePlayerWeek{
			mkWeek("qb1", "Starter QB", "CIN", "QB", 1, 62, 1.00, 0, 0.05, 0, 2),
			mkWeek("wr1", "Star WR", "CIN", "WR", 1, 56, 0.90, 0.26, 0, 9, 0),
			mkWeek("wr2", "Next WR", "CIN", "WR", 1, 50, 0.80, 0.18, 0, 6, 0),
			mkWeek("qb1", "Starter QB", "CIN", "QB", 2, 60, 1.00, 0, 0.05, 0, 2),
			mkWeek("wr1", "Star WR", "CIN", "WR", 2, 54, 0.88, 0.25, 0, 8, 0),
			mkWeek("wr2", "Next WR", "CIN", "WR", 2, 48, 0.78, 0.18, 0, 6, 0),
		}
		game := analyzer.Game{
			Home: "CIN",
			Away: "BAL",
			Injuries: map[string][]analyzer.Injury{
				"CIN": {
					{AthleteID: "qb1", FullName: "Starter QB", Position: "QB", Status: "Out"},
					{AthleteID: "wr1", FullName: "Star WR", Position: "WR", Status: "Out"},
				},
			},
		}

		analyzer.EnrichGameInjuriesAndVacated(&game, rows, 3)

		_, ok := game.LookupVacatedImpact("CIN", "wr2", "Next WR")
		assert.False(t, ok, "starting QB out should suppress receiving vacated boost")
	})

	t.Run("empirical with/without split promotes correlated depth teammate", func(t *testing.T) {
		t.Parallel()

		// WR4 has low overall target_share (rank 4), EXCEPT in weeks 2 & 3 when WR1 was out,
		// WR4 jumped from 2 targets (with WR1 in wks 1, 4) to 7 targets (without WR1 in wks 2, 3).
		// WR1 played wk 4 (so fresh out in wk 5: consec missed = 0).
		rows := []db.NFLversePlayerWeek{
			// Wk 1: WR1 plays
			mkWeek("wr1", "Star WR", "KC", "WR", 1, 55, 0.88, 0.25, 0, 9, 0),
			mkWeek("wr2", "WR2", "KC", "WR", 1, 50, 0.80, 0.18, 0, 6, 0),
			mkWeek("te1", "TE1", "KC", "TE", 1, 48, 0.76, 0.16, 0, 5, 0),
			mkWeek("wr3", "WR3", "KC", "WR", 1, 40, 0.64, 0.12, 0, 4, 0),
			mkWeek("wr4", "Direct Backup WR", "KC", "WR", 1, 12, 0.18, 0.04, 0, 2, 0),
			// Wk 2: WR1 out -> WR4 gets 7 targets
			mkWeek("wr2", "WR2", "KC", "WR", 2, 50, 0.80, 0.18, 0, 6, 0),
			mkWeek("te1", "TE1", "KC", "TE", 2, 48, 0.76, 0.16, 0, 5, 0),
			mkWeek("wr3", "WR3", "KC", "WR", 2, 40, 0.64, 0.12, 0, 4, 0),
			mkWeek("wr4", "Direct Backup WR", "KC", "WR", 2, 48, 0.76, 0.10, 0, 7, 0),
			// Wk 3: WR1 out -> WR4 gets 7 targets
			mkWeek("wr2", "WR2", "KC", "WR", 3, 50, 0.80, 0.18, 0, 6, 0),
			mkWeek("te1", "TE1", "KC", "TE", 3, 48, 0.76, 0.16, 0, 5, 0),
			mkWeek("wr3", "WR3", "KC", "WR", 3, 40, 0.64, 0.12, 0, 4, 0),
			mkWeek("wr4", "Direct Backup WR", "KC", "WR", 3, 48, 0.76, 0.10, 0, 7, 0),
			// Wk 4: WR1 back -> WR4 drops back to 2 targets
			mkWeek("wr1", "Star WR", "KC", "WR", 4, 55, 0.88, 0.25, 0, 9, 0),
			mkWeek("wr2", "WR2", "KC", "WR", 4, 50, 0.80, 0.18, 0, 6, 0),
			mkWeek("te1", "TE1", "KC", "TE", 4, 48, 0.76, 0.16, 0, 5, 0),
			mkWeek("wr3", "WR3", "KC", "WR", 4, 40, 0.64, 0.12, 0, 4, 0),
			mkWeek("wr4", "Direct Backup WR", "KC", "WR", 4, 12, 0.18, 0.04, 0, 2, 0),
		}
		game := analyzer.Game{
			Home: "KC",
			Away: "LV",
			Injuries: map[string][]analyzer.Injury{
				"KC": {
					{AthleteID: "wr1", FullName: "Star WR", Position: "WR", Status: "Out"},
				},
			},
		}

		analyzer.EnrichGameInjuriesAndVacated(&game, rows, 5)

		imp, ok := game.LookupVacatedImpact("KC", "wr4", "Direct Backup WR")
		require.True(t, ok, "empirically correlated backup WR4 should be promoted")
		assert.True(t, imp.Receiving)
		assert.Equal(t, []string{"Star WR"}, imp.ReceivingOut)
		assert.GreaterOrEqual(t, imp.EmpTargetDelta, 4.0)
	})
}
