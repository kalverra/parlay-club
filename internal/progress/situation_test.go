package progress

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestParseSituation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		raw    *string
		home   string
		away   string
		want   Situation
		wantOK bool
	}{
		{
			name:   "standard opponent territory",
			raw:    new("DAL · 2nd & 9 at HOU 44"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 2, Distance: 9, YardsToGoal: 44},
			wantOK: true,
		},
		{
			name:   "own territory",
			raw:    new("DAL · 1st & 10 at DAL 25"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 1, Distance: 10, YardsToGoal: 75},
			wantOK: true,
		},
		{
			name:   "goal to go",
			raw:    new("DAL · 1st & Goal at HOU 5"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 1, Distance: 5, YardsToGoal: 5, IsGoal: true},
			wantOK: true,
		},
		{
			name:   "inches",
			raw:    new("HOU · 3rd & Inches at HOU 49"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "HOU", Down: 3, Distance: 1, YardsToGoal: 51},
			wantOK: true,
		},
		{
			name:   "midfield 50 without team",
			raw:    new("DAL · 1st & 10 at 50"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 1, Distance: 10, YardsToGoal: 50},
			wantOK: true,
		},
		{
			name:   "midfield 50 with team",
			raw:    new("DAL · 2nd & 4 at DAL 50"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 2, Distance: 4, YardsToGoal: 50},
			wantOK: true,
		},
		{
			name:   "spot only fallback",
			raw:    new("DAL at HOU 44"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "DAL", Down: 0, Distance: 0, YardsToGoal: 44},
			wantOK: true,
		},
		{
			name:   "spot only midfield",
			raw:    new("HOU at 50"),
			home:   "HOU",
			away:   "DAL",
			want:   Situation{Possession: "HOU", Down: 0, Distance: 0, YardsToGoal: 50},
			wantOK: true,
		},
		{
			name:   "espn aliases normalized",
			raw:    new("HST · 4th & 2 at WSH 18"),
			home:   "WAS",
			away:   "HOU",
			want:   Situation{Possession: "HOU", Down: 4, Distance: 2, YardsToGoal: 18},
			wantOK: true,
		},
		{
			name:   "espn aliases on game teams too",
			raw:    new("LAR · 1st & 10 at JAC 30"),
			home:   "JAX",
			away:   "LA",
			want:   Situation{Possession: "LA", Down: 1, Distance: 10, YardsToGoal: 30},
			wantOK: true,
		},
		{
			name:   "remaining aliases BLT CLV ARZ",
			raw:    new("BLT · 2nd & 5 at CLV 22"),
			home:   "CLE",
			away:   "BAL",
			want:   Situation{Possession: "BAL", Down: 2, Distance: 5, YardsToGoal: 22},
			wantOK: true,
		},
		{
			name:   "ARZ alias",
			raw:    new("ARZ · 3rd & 7 at LA 35"),
			home:   "LAR",
			away:   "ARI",
			want:   Situation{Possession: "ARI", Down: 3, Distance: 7, YardsToGoal: 35},
			wantOK: true,
		},
		{
			name:   "nil raw",
			raw:    nil,
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "empty raw",
			raw:    new("   "),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "unknown possession team",
			raw:    new("KC · 1st & 10 at HOU 25"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "unknown field side team",
			raw:    new("DAL · 1st & 10 at KC 25"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "missing possession prefix",
			raw:    new("2nd & 9 at HOU 44"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "yard out of range",
			raw:    new("DAL · 1st & 10 at HOU 55"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "yard zero",
			raw:    new("DAL · 1st & 10 at HOU 0"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "invalid down",
			raw:    new("DAL · 5th & 10 at HOU 20"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
		{
			name:   "malformed non-down text",
			raw:    new("DAL · PAT"),
			home:   "HOU",
			away:   "DAL",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := parseSituation(tc.raw, tc.home, tc.away)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestExpectedPoints(t *testing.T) {
	t.Parallel()

	t.Run("first down decreases with yards to goal", func(t *testing.T) {
		t.Parallel()
		prev := expectedPoints(Situation{Down: 1, Distance: 1, YardsToGoal: 1})
		assert.InDelta(t, 6.2, prev, 1e-6)
		for _, y := range []int{5, 10, 20, 35, 50, 75, 90, 99} {
			ep := expectedPoints(Situation{Down: 1, Distance: 10, YardsToGoal: y})
			assert.Less(t, ep, prev, "expected EP at %d yds to be < prev", y)
			prev = ep
		}
		assert.InDelta(t, -1.2, prev, 1e-6)
	})

	t.Run("down and distance penalties", func(t *testing.T) {
		t.Parallel()
		first := expectedPoints(Situation{Down: 1, Distance: 10, YardsToGoal: 40})
		second := expectedPoints(Situation{Down: 2, Distance: 10, YardsToGoal: 40})
		thirdShort := expectedPoints(Situation{Down: 3, Distance: 2, YardsToGoal: 40})
		thirdLong := expectedPoints(Situation{Down: 3, Distance: 14, YardsToGoal: 40})

		assert.Greater(t, first, second)
		assert.Greater(t, second, thirdLong)
		assert.Greater(t, thirdShort, thirdLong)
	})

	t.Run("fourth down FG range vs out of range", func(t *testing.T) {
		t.Parallel()
		fg20 := expectedPoints(Situation{Down: 4, Distance: 8, YardsToGoal: 20})
		assert.InDelta(t, 2.55, fg20, 0.1)

		fg35 := expectedPoints(Situation{Down: 4, Distance: 10, YardsToGoal: 35})
		assert.InDelta(t, 1.8, fg35, 0.05)

		goGoal := expectedPoints(Situation{Down: 4, Distance: 1, YardsToGoal: 2})
		assert.Greater(t, goGoal, 4.0)

		puntMid := expectedPoints(Situation{Down: 4, Distance: 10, YardsToGoal: 50})
		puntOwn := expectedPoints(Situation{Down: 4, Distance: 10, YardsToGoal: 80})
		assert.Less(t, puntMid, 0.3)
		assert.Greater(t, puntMid, puntOwn)
		assert.GreaterOrEqual(t, puntOwn, -1.4)
	})

	t.Run("spot only attenuates toward neutralDriveEP", func(t *testing.T) {
		t.Parallel()
		first := expectedPoints(Situation{Down: 1, Distance: 10, YardsToGoal: 20})
		spotOnly := expectedPoints(Situation{Down: 0, YardsToGoal: 20})
		assert.InDelta(t, 0.5*(first-neutralDriveEP)+neutralDriveEP, spotOnly, 1e-6)
	})
}

func TestEffectiveRemainingFraction(t *testing.T) {
	t.Parallel()

	makeGame := func(period int, clock string, homeScore, awayScore int) *db.Game {
		return &db.Game{
			Status:    db.GameLive,
			HomeTeam:  "HOU",
			AwayTeam:  "DAL",
			Period:    new(period),
			Clock:     new(clock),
			HomeScore: new(homeScore),
			AwayScore: new(awayScore),
		}
	}

	t.Run("neutral in Q1-Q3 and OT", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			period int
			clock  string
		}{
			{1, "1:00"},
			{2, "0:30"},
			{3, "1:10"},
			{5, "1:00"},
		} {
			g := makeGame(tc.period, tc.clock, 28, 10)
			base := RemainingFraction(g.Status, g.Period, g.Clock)
			eff := effectiveRemainingFraction(g, base, Situation{Possession: "HOU"}, true)
			assert.InDelta(t, base, eff, 1e-9)
		}
	})

	t.Run("neutral in Q4 before 3:00", func(t *testing.T) {
		t.Parallel()
		g := makeGame(4, "3:05", 28, 10)
		base := RemainingFraction(g.Status, g.Period, g.Clock)
		eff := effectiveRemainingFraction(g, base, Situation{Possession: "HOU"}, true)
		assert.InDelta(t, base, eff, 1e-9)
	})

	t.Run("multi-score lead in Q4 bleeds clock", func(t *testing.T) {
		t.Parallel()
		g := makeGame(4, "1:30", 28, 14)
		base := RemainingFraction(g.Status, g.Period, g.Clock)

		effLeaderBall := effectiveRemainingFraction(g, base, Situation{Possession: "HOU"}, true)
		effNoSit := effectiveRemainingFraction(g, base, Situation{}, false)

		assert.InDelta(t, base*0.25, effLeaderBall, 1e-6)
		assert.InDelta(t, base*0.35, effNoSit, 1e-6)
		assert.Less(t, effLeaderBall, effNoSit)
	})

	t.Run("one-score victory formation only when leader has ball under 75s", func(t *testing.T) {
		t.Parallel()
		g75 := makeGame(4, "1:15", 24, 20)
		base75 := RemainingFraction(g75.Status, g75.Period, g75.Clock)
		assert.InDelta(t, base75, effectiveRemainingFraction(g75, base75, Situation{Possession: "HOU"}, true), 1e-9)

		g50 := makeGame(4, "0:50", 24, 20)
		base50 := RemainingFraction(g50.Status, g50.Period, g50.Clock)
		effLeader := effectiveRemainingFraction(g50, base50, Situation{Possession: "HOU"}, true)
		effTrailing := effectiveRemainingFraction(g50, base50, Situation{Possession: "DAL"}, true)
		effNoSit := effectiveRemainingFraction(g50, base50, Situation{}, false)

		// At 50s, t = (75-50)/35 = 5/7, bleedFactor = 1 - (5/7)*0.7 = 0.5.
		assert.InDelta(t, base50*0.5, effLeader, 1e-6)
		assert.InDelta(t, base50, effTrailing, 1e-9)
		assert.InDelta(t, base50, effNoSit, 1e-9)

		g40 := makeGame(4, "0:40", 24, 20)
		base40 := RemainingFraction(g40.Status, g40.Period, g40.Clock)
		assert.InDelta(
			t,
			minLiveRemFrac,
			effectiveRemainingFraction(g40, base40, Situation{Possession: "HOU"}, true),
			1e-9,
		)
	})

	t.Run("one-score Q4 bleed scales earlier with 0 or 1 defensive timeouts", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name        string
			clock       string
			homeScore   int
			awayScore   int
			poss        string
			homeTO      *int
			awayTO      *int
			wantFactor  float64
			wantClamped bool
		}{
			{
				name:       "0 def timeouts at 1:45 bleeds sharply",
				clock:      "1:45",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				homeTO:     new(2),
				awayTO:     new(0),
				wantFactor: 0.58, // t = (120-105)/25 = 0.6 -> 1 - 0.6*0.7
			},
			{
				name:       "0 def timeouts at 1:35 hits full bleed",
				clock:      "1:35",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				homeTO:     new(2),
				awayTO:     new(0),
				wantFactor: 0.30,
			},
			{
				name:       "1 def timeout at 1:45 does not bleed yet",
				clock:      "1:45",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				homeTO:     new(2),
				awayTO:     new(1),
				wantFactor: 1.0,
			},
			{
				name:       "1 def timeout at 1:20 bleeds moderately",
				clock:      "1:20",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				homeTO:     new(2),
				awayTO:     new(1),
				wantFactor: 0.65, // t = (95-80)/30 = 0.5 -> 1 - 0.5*0.7
			},
			{
				name:       "2 def timeouts at 1:20 falls back to baseline",
				clock:      "1:20",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				homeTO:     new(0),
				awayTO:     new(2),
				wantFactor: 1.0,
			},
			{
				name:       "nil def timeouts at 1:20 falls back to baseline",
				clock:      "1:20",
				homeScore:  24,
				awayScore:  20,
				poss:       "HOU",
				wantFactor: 1.0,
			},
			{
				name:       "away leader uses home timeouts",
				clock:      "1:45",
				homeScore:  17,
				awayScore:  21,
				poss:       "DAL",
				homeTO:     new(0),
				awayTO:     new(3),
				wantFactor: 0.58,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				g := makeGame(4, tc.clock, tc.homeScore, tc.awayScore)
				g.HomeTimeouts = tc.homeTO
				g.AwayTimeouts = tc.awayTO
				base := RemainingFraction(g.Status, g.Period, g.Clock)
				eff := effectiveRemainingFraction(g, base, Situation{Possession: tc.poss}, true)
				if tc.wantClamped {
					assert.InDelta(t, minLiveRemFrac, eff, 1e-9)
				} else {
					assert.InDelta(t, base*tc.wantFactor, eff, 1e-6)
				}
			})
		}
	})

	t.Run("tie game never bleeds", func(t *testing.T) {
		t.Parallel()
		g := makeGame(4, "0:20", 21, 21)
		base := RemainingFraction(g.Status, g.Period, g.Clock)
		eff := effectiveRemainingFraction(g, base, Situation{Possession: "HOU"}, true)
		assert.InDelta(t, base, eff, 1e-9)
	})

	t.Run("clamped to minLiveRemFrac", func(t *testing.T) {
		t.Parallel()
		g := makeGame(4, "0:02", 35, 10)
		base := RemainingFraction(g.Status, g.Period, g.Clock)
		eff := effectiveRemainingFraction(g, base, Situation{Possession: "HOU"}, true)
		assert.GreaterOrEqual(t, eff, minLiveRemFrac)
		assert.False(t, math.IsNaN(eff))
	})

	t.Run("nil or unparseable game state falls back to baseRemFrac", func(t *testing.T) {
		t.Parallel()
		require.InDelta(t, 0.5, effectiveRemainingFraction(nil, 0.5, Situation{}, false), 1e-9)
		g := makeGame(4, "End of 4th", 28, 14)
		assert.InDelta(t, minLiveRemFrac, effectiveRemainingFraction(g, minLiveRemFrac, Situation{}, false), 1e-9)
	})
}

func TestScriptMultiplier(t *testing.T) {
	t.Parallel()

	t.Run("Q1 and OT are always neutral", func(t *testing.T) {
		t.Parallel()
		for _, period := range []int{1, 5, 6} {
			for _, market := range []string{
				"PASS_YDS", "PASS_TDS", "REC_YDS", "RECEPTIONS",
				"RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "ANYTIME_TD", "KICKER_PTS",
			} {
				assert.InDelta(t, 1.0, scriptMultiplier(market, -21, period), 1e-9)
				assert.InDelta(t, 1.0, scriptMultiplier(market, 21, period), 1e-9)
			}
		}
	})

	t.Run("trailing vs leading passing and rushing in Q4", func(t *testing.T) {
		t.Parallel()
		for _, m := range []string{"PASS_YDS", "PASS_TDS", "REC_YDS", "RECEPTIONS"} {
			assert.InDelta(t, 1.22, scriptMultiplier(m, -14, 4), 1e-9)
			assert.InDelta(t, 0.78, scriptMultiplier(m, 14, 4), 1e-9)
		}
		for _, m := range []string{"RUSH_YDS", "RUSH_ATT"} {
			assert.InDelta(t, 0.78, scriptMultiplier(m, -14, 4), 1e-9)
			assert.InDelta(t, 1.22, scriptMultiplier(m, 14, 4), 1e-9)
		}
		assert.InDelta(t, 1.0, scriptMultiplier("RUSH_REC_YDS", -14, 4), 1e-9)
		assert.InDelta(t, 1.0, scriptMultiplier("RUSH_REC_YDS", 14, 4), 1e-9)
	})

	t.Run("stage weights scale Q2 and Q3", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(t, 1.0+0.22*0.35, scriptMultiplier("PASS_YDS", -14, 2), 1e-9)
		assert.InDelta(t, 1.0+0.22*0.75, scriptMultiplier("PASS_YDS", -14, 3), 1e-9)
	})

	t.Run("ANYTIME_TD and KICKER_PTS special rules", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(t, 0.85, scriptMultiplier("ANYTIME_TD", 14, 4), 1e-9)
		assert.InDelta(t, 1.0, scriptMultiplier("ANYTIME_TD", 13, 4), 1e-9)
		assert.InDelta(t, 1.0, scriptMultiplier("ANYTIME_TD", 14, 3), 1e-9)

		assert.InDelta(t, 0.75, scriptMultiplier("KICKER_PTS", -10, 4), 1e-9)
		assert.InDelta(t, 1.10, scriptMultiplier("KICKER_PTS", 7, 4), 1e-9)
		assert.InDelta(t, 1.0, scriptMultiplier("KICKER_PTS", 0, 4), 1e-9)
		assert.InDelta(t, 1.0, scriptMultiplier("KICKER_PTS", 14, 4), 1e-9)
	})
}

func TestScoringPropBoost(t *testing.T) {
	t.Parallel()

	t.Run("ANYTIME_TD red-zone ramp and 3rd/4th down rules", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(
			t,
			0.24,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 1, Distance: 3, YardsToGoal: 3},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.08,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 1, Distance: 10, YardsToGoal: 20},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.12,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 3, Distance: 3, YardsToGoal: 3},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.24,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 4, Distance: 2, YardsToGoal: 2},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.0,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 4, Distance: 3, YardsToGoal: 3},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.0,
			scoringPropBoost(
				"ANYTIME_TD",
				Situation{Possession: "BUF", Down: 1, Distance: 10, YardsToGoal: 21},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
	})

	t.Run("PASS_TDS red-zone ramp", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(
			t,
			0.18,
			scoringPropBoost(
				"PASS_TDS",
				Situation{Possession: "BUF", Down: 1, Distance: 5, YardsToGoal: 5},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.06,
			scoringPropBoost(
				"PASS_TDS",
				Situation{Possession: "BUF", Down: 1, Distance: 10, YardsToGoal: 20},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.09,
			scoringPropBoost(
				"PASS_TDS",
				Situation{Possession: "BUF", Down: 3, Distance: 5, YardsToGoal: 5},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.18,
			scoringPropBoost(
				"PASS_TDS",
				Situation{Possession: "BUF", Down: 4, Distance: 3, YardsToGoal: 3},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.0,
			scoringPropBoost(
				"PASS_TDS",
				Situation{Possession: "BUF", Down: 4, Distance: 4, YardsToGoal: 4},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
	})

	t.Run("KICKER_PTS FG range 4th down vs early downs", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(
			t,
			1.8+(13.0/30.0)*0.7,
			scoringPropBoost(
				"KICKER_PTS",
				Situation{Possession: "BUF", Down: 4, Distance: 8, YardsToGoal: 22},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			2.5,
			scoringPropBoost(
				"KICKER_PTS",
				Situation{Possession: "BUF", Down: 4, Distance: 5, YardsToGoal: 5},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.95,
			scoringPropBoost(
				"KICKER_PTS",
				Situation{Possession: "BUF", Down: 1, Distance: 10, YardsToGoal: 20},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
		assert.InDelta(
			t,
			0.0,
			scoringPropBoost(
				"KICKER_PTS",
				Situation{Possession: "BUF", Down: 4, Distance: 8, YardsToGoal: 36},
				true,
				false,
				"BUF",
			),
			1e-9,
		)
	})

	t.Run("requires matching possession, non-kickoff, and valid situation", func(t *testing.T) {
		t.Parallel()
		sit := Situation{Possession: "KC", Down: 1, Distance: 5, YardsToGoal: 5}
		assert.Zero(t, scoringPropBoost("ANYTIME_TD", sit, true, false, "BUF"))
		assert.Zero(t, scoringPropBoost("ANYTIME_TD", sit, false, false, "KC"))
		assert.Zero(t, scoringPropBoost("ANYTIME_TD", sit, true, true, "KC"))
		assert.Zero(t, scoringPropBoost("ANYTIME_TD", sit, true, false, ""))
	})
}
