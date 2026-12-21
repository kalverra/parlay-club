package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/market"
)

func TestCheckComboConflict(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		candidate    analyzer.Leg
		existing     []analyzer.Leg
		wantOK       bool
		wantRule     string
		wantSeverity analyzer.Severity
	}{
		{
			name:      "candidate ML conflicts with existing same-team spread",
			candidate: leg(0, "", "buf-mia", "ML", "BUF", "", "TEAM", nil, -175),
			existing: []analyzer.Leg{
				leg(10, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
			},
			wantOK:       true,
			wantRule:     "book_combo_ineligible",
			wantSeverity: analyzer.Danger,
		},
		{
			name: "candidate kicker pts warns against existing total",
			candidate: withPlayerID(
				leg(0, "", "buf-mia", "KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5), -115),
				"bass",
			),
			existing: []analyzer.Leg{
				leg(10, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(47.5), -110),
			},
			wantOK:       true,
			wantRule:     "book_combo_restricted",
			wantSeverity: analyzer.Warn,
		},
		{
			name:      "short-circuits to highest severity Danger over Warn",
			candidate: leg(0, "", "buf-mia", "TOTAL", "", "", "OVER", new(47.5), -110),
			existing: []analyzer.Leg{
				withPlayerID(
					leg(10, "Adam", "buf-mia", "KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5), -115),
					"bass",
				),
				leg(11, "Ben", "buf-mia", "TOTAL", "", "", "UNDER", new(47.5), -110),
			},
			wantOK:       true,
			wantRule:     "book_combo_ineligible",
			wantSeverity: analyzer.Danger,
		},
		{
			name:      "candidate total under triggers 3-leg team total contradiction",
			candidate: leg(0, "", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
			existing: []analyzer.Leg{
				leg(10, "Adam", "buf-mia", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
				leg(11, "Ben", "buf-mia", "TEAM_TOTAL", "MIA", "", "OVER", new(21.5), -110),
			},
			wantOK:       true,
			wantRule:     "book_combo_ineligible",
			wantSeverity: analyzer.Danger,
		},
		{
			name: "no conflict for valid same-game QB plus WR",
			candidate: withPlayerID(
				leg(0, "", "buf-mia", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
				"shakir",
			),
			existing: []analyzer.Leg{
				withPlayerID(
					leg(10, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(265.5), -110),
					"allen",
				),
			},
			wantOK: false,
		},
		{
			name:      "skips candidate with empty GameID",
			candidate: leg(0, "", "", "ML", "BUF", "", "TEAM", nil, -175),
			existing: []analyzer.Leg{
				leg(10, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
			},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := analyzer.CheckComboConflict(tc.candidate, tc.existing)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.wantRule, got.Rule)
				assert.Equal(t, tc.wantSeverity, got.Severity)
				assert.NotEmpty(t, got.Message)
				assert.NotContains(t, got.Message, "don't")
			}
		})
	}
}

func TestCheckComboConflict_PreviouslyMissedPlayerProps(t *testing.T) {
	t.Parallel()

	// All 14 player prop markets that were missing from the old analyzer
	// isPlayerPropMarket switch (and not added back by isComboPlayerPropMarket).
	missedMarkets := []string{
		market.PassComp,
		market.PassAtt,
		market.PassInt,
		market.PassRushYds,
		market.LongestRush,
		market.RushTDs,
		market.Targets,
		market.LongestRec,
		market.RecTDs,
		market.FGMade,
		market.XPMade,
		market.Sacks,
		market.SoloTackles,
		market.TacklesAssists,
	}

	for _, m := range missedMarkets {
		t.Run(m, func(t *testing.T) {
			t.Parallel()
			line1 := 1.5
			line2 := 2.5

			t.Run("duplicate selection", func(t *testing.T) {
				t.Parallel()
				cand := withPlayerID(leg(0, "Ben", "buf-mia", m, "BUF", "Test Player", "OVER", &line1, -110), "p1")
				existing := []analyzer.Leg{
					withPlayerID(leg(10, "Adam", "buf-mia", m, "BUF", "Test Player", "OVER", &line1, -110), "p1"),
				}
				got, ok := analyzer.CheckComboConflict(cand, existing)
				assert.True(t, ok, "expected duplicate selection conflict for %s", m)
				assert.Equal(t, "book_combo_ineligible", got.Rule)
				assert.Equal(t, analyzer.Danger, got.Severity)
				assert.Contains(t, got.Message, "same selection")
			})

			t.Run("duplicate player milestone", func(t *testing.T) {
				t.Parallel()
				cand := withPlayerID(leg(0, "Ben", "buf-mia", m, "BUF", "Test Player", "OVER", &line2, -110), "p1")
				existing := []analyzer.Leg{
					withPlayerID(leg(10, "Adam", "buf-mia", m, "BUF", "Test Player", "OVER", &line1, -110), "p1"),
				}
				got, ok := analyzer.CheckComboConflict(cand, existing)
				assert.True(t, ok, "expected duplicate milestone conflict for %s", m)
				assert.Equal(t, "book_combo_restricted", got.Rule)
				assert.Equal(t, analyzer.Warn, got.Severity)
				assert.Contains(t, got.Message, "combining two")
			})

			t.Run("opposite sides", func(t *testing.T) {
				t.Parallel()
				cand := withPlayerID(leg(0, "Ben", "buf-mia", m, "BUF", "Test Player", "UNDER", &line1, -110), "p1")
				existing := []analyzer.Leg{
					withPlayerID(leg(10, "Adam", "buf-mia", m, "BUF", "Test Player", "OVER", &line1, -110), "p1"),
				}
				got, ok := analyzer.CheckComboConflict(cand, existing)
				assert.True(t, ok, "expected opposite-side conflict for %s", m)
				assert.Equal(t, "book_combo_ineligible", got.Rule)
				assert.Equal(t, analyzer.Danger, got.Severity)
				assert.Contains(t, got.Message, "opposite sides")
			})
		})
	}
}
