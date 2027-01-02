package signals_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/signals"
)

func TestVacatedUsageEnrichedAndLineBumpGate(t *testing.T) {
	t.Parallel()

	f64 := func(v float64) *float64 { return &v }

	enrichedGame := analyzer.Game{
		Home: "BUF",
		Away: "MIA",
		HomeEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 25,
		},
		AwayEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 28,
			DefRushEPAAllowedRank: 26,
		},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {
				{
					AthleteID:       "ps_wr",
					FullName:        "Practice Squad WR",
					Position:        "WR",
					Status:          "Injured Reserve",
					HasUsageHistory: true,
					GamesPlayed:     0,
				},
				{
					AthleteID:       "star_wr",
					FullName:        "Star WR",
					Position:        "WR",
					Status:          "Out",
					HasUsageHistory: true,
					GamesPlayed:     5,
					AvgTargetShare:  0.24,
				},
			},
		},
		VacatedImpact: map[string]map[string]analyzer.VacatedImpact{
			"BUF": {
				"wr2": {
					Receiving:     true,
					ReceivingOut:  []string{"Star WR"},
					VacatedTgtShr: 0.24,
				},
				"te1": {
					Receiving:     true,
					ReceivingOut:  []string{"Star WR"},
					VacatedTgtShr: 0.24,
				},
				"rb2": {
					Rushing:       true,
					RushingOut:    []string{"Lead RB"},
					VacatedCarShr: 0.55,
				},
			},
		},
		HasVacatedHistory: map[string]bool{"BUF": true},
	}

	wrStats := analyzer.PlayerStats{
		Position: "WR",
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 5,
			RecYds:      55.0,
			ExpRecYds:   60.0,
			Receptions:  4.5,
		},
	}
	teStats := analyzer.PlayerStats{
		Position: "TE",
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 5,
			RecYds:      42.0,
			ExpRecYds:   45.0,
		},
	}
	rbStats := analyzer.PlayerStats{
		Position: "RB",
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 5,
			RushYds:     30.0,
			ExpRushYds:  32.0,
			Carries:     7.0,
		},
	}

	cases := []struct {
		name        string
		in          signals.LegInput
		stats       analyzer.PlayerStats
		wantVacated bool
		wantStory   signals.StoryKind
	}{
		{
			name: "fresh starter out + unbumped line fires vacated and NextManUp",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "WR",
				PlayerID:   "wr2",
				PlayerName: "Next WR",
				Line:       f64(54.5), // 0.99x baseline (<= 1.10x)
			},
			stats:       wrStats,
			wantVacated: true,
			wantStory:   signals.StoryNextManUp,
		},
		{
			name: "fresh starter out + ALREADY bumped line suppresses vacated",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "WR",
				PlayerID:   "wr2",
				PlayerName: "Next WR",
				Line:       f64(74.5), // 1.35x baseline (> 1.10x) -> priced in!
			},
			stats:       wrStats,
			wantVacated: false,
		},
		{
			name: "cross-position TE1 benefits from WR1 out when line unbumped",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "TE",
				PlayerID:   "te1",
				PlayerName: "Starting TE",
				Line:       f64(42.5), // 1.01x baseline
			},
			stats:       teStats,
			wantVacated: true,
			wantStory:   signals.StoryNextManUp,
		},
		{
			name: "non-beneficiary bench WR4 does not fire vacated despite out WR",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "WR",
				PlayerID:   "wr4",
				PlayerName: "Bench WR",
				Line:       f64(15.5),
			},
			stats:       wrStats,
			wantVacated: false,
		},
		{
			name: "rushing beneficiary fires on RushYds when unbumped",
			in: signals.LegInput{
				Market:     market.RushYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "RB",
				PlayerID:   "rb2",
				PlayerName: "Backup RB",
				Line:       f64(31.5), // 1.05x baseline
			},
			stats:       rbStats,
			wantVacated: true,
			wantStory:   signals.StoryNextManUp,
		},
		{
			name: "rushing beneficiary does NOT fire on RecYds",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "OVER",
				Position:   "RB",
				PlayerID:   "rb2",
				PlayerName: "Backup RB",
				Line:       f64(12.5),
			},
			stats:       rbStats,
			wantVacated: false,
		},
		{
			name: "Anytime TD does not fire vacated volume cue",
			in: signals.LegInput{
				Market:     market.AnytimeTD,
				Team:       "BUF",
				Side:       "YES",
				Position:   "WR",
				PlayerID:   "wr2",
				PlayerName: "Next WR",
				Line:       f64(0.5),
			},
			stats:       wrStats,
			wantVacated: false,
		},
		{
			name: "UNDER side never fires vacated",
			in: signals.LegInput{
				Market:     market.RecYds,
				Team:       "BUF",
				Side:       "UNDER",
				Position:   "WR",
				PlayerID:   "wr2",
				PlayerName: "Next WR",
				Line:       f64(54.5),
			},
			stats:       wrStats,
			wantVacated: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ev := signals.EvaluatePromising(tc.in, enrichedGame, tc.stats, false)
			hasVac := false
			for _, c := range ev.Cues {
				if c.Kind == signals.CueVacated {
					hasVac = true
				}
			}
			assert.Equal(t, tc.wantVacated, hasVac)
			if tc.wantStory != "" {
				assert.Equal(t, tc.wantStory, ev.Story.Kind)
			}
		})
	}
}

func TestOutSamePosTeammatesFiltersJunkWhenUsageHistoryPresent(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		Home: "BUF",
		Away: "MIA",
		Injuries: map[string][]analyzer.Injury{
			"BUF": {
				{
					AthleteID:         "ps",
					FullName:          "Practice Squad WR",
					Position:          "WR",
					Status:            "Injured Reserve",
					HasUsageHistory:   true,
					GamesPlayed:       0,
					ConsecMissedGames: 6,
				},
				{
					AthleteID:         "stale",
					FullName:          "Stale Starter WR",
					Position:          "WR",
					Status:            "Injured Reserve",
					HasUsageHistory:   true,
					GamesPlayed:       3,
					AvgTargetShare:    0.22,
					ConsecMissedGames: 4,
				},
				{
					AthleteID:         "fresh",
					FullName:          "Fresh Starter WR",
					Position:          "WR",
					Status:            "Out",
					HasUsageHistory:   true,
					GamesPlayed:       5,
					AvgTargetShare:    0.20,
					ConsecMissedGames: 0,
				},
			},
		},
	}

	got := signals.OutSamePosTeammates(game, "BUF", "WR", "wr2", "Next WR")
	assert.Equal(t, []string{"Fresh Starter WR"}, got)
}
