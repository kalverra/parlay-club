package progress_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestNotablePlaysForLegsEmptyInputs(t *testing.T) {
	t.Parallel()

	plays := []espn.Play{
		{ID: "1", Period: 1, Clock: "10:00", Text: "J.Chase 25 yd TD", ScoringPlay: true},
	}
	legs := []db.Leg{
		{MarketType: "TOTAL"},
	}

	assert.Nil(t, progress.NotablePlaysForLegs(nil, legs))
	assert.Nil(t, progress.NotablePlaysForLegs(&espn.BoxScore{}, legs))
	assert.Nil(t, progress.NotablePlaysForLegs(&espn.BoxScore{Plays: plays}, nil))
}

func TestNotablePlaysGamePctTimeline(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Plays: []espn.Play{
			{ID: "q1-start", Period: 1, Clock: "15:00", Text: "TD 1", ScoringPlay: true},
			{ID: "q1-end", Period: 1, Clock: "0:00", Text: "TD 2", ScoringPlay: true},
			{ID: "q2-mid", Period: 2, Clock: "7:30", Text: "TD 3", ScoringPlay: true},
			{ID: "q3-end", Period: 3, Clock: "0:00", Text: "TD 4", ScoringPlay: true},
			{ID: "q4-end", Period: 4, Clock: "0:00", Text: "TD 5", ScoringPlay: true},
			{ID: "ot-mid", Period: 5, Clock: "5:00", Text: "TD 6", ScoringPlay: true},
		},
	}

	got := progress.NotablePlaysForLegs(box, []db.Leg{{MarketType: "ML"}})
	require.Len(t, got, 6)

	assert.InDelta(t, 0.0, got[0].GamePct, 0.01)
	assert.Equal(t, "Q1 15:00", got[0].ClockLabel)

	assert.InDelta(t, 25.0, got[1].GamePct, 0.01)
	assert.Equal(t, "Q1 0:00", got[1].ClockLabel)

	assert.InDelta(t, 37.5, got[2].GamePct, 0.01)
	assert.Equal(t, "Q2 7:30", got[2].ClockLabel)

	assert.InDelta(t, 75.0, got[3].GamePct, 0.01)
	assert.Equal(t, "Q3 0:00", got[3].ClockLabel)

	assert.InDelta(t, 99.5, got[4].GamePct, 0.01)
	assert.Equal(t, "Q4 0:00", got[4].ClockLabel)

	assert.InDelta(t, (1.0-300.0/3600.0)*100.0, got[5].GamePct, 0.01)
	assert.Equal(t, "OT 5:00", got[5].ClockLabel)
}

func TestNotablePlaysTeamAndTotalMarkets(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Plays: []espn.Play{
			{ID: "1", Period: 1, Clock: "12:00", Type: "Rush", Text: "B.Robinson 5 yd rush", Yards: 5},
			{
				ID:       "2",
				Period:   1,
				Clock:    "9:30",
				Type:     "Pass Interception Return",
				Text:     "M.Penix INTERCEPTED",
				Turnover: true,
			},
			{
				ID:          "3",
				Period:      2,
				Clock:       "4:15",
				Type:        "Passing Touchdown",
				Text:        "J.Burrow TD pass to J.Chase",
				Yards:       47,
				ScoringPlay: true,
			},
		},
	}

	for _, market := range []string{"SPREAD", "ML", "TOTAL", "TEAM_TOTAL"} {
		t.Run(market, func(t *testing.T) {
			t.Parallel()
			got := progress.NotablePlaysForLegs(box, []db.Leg{{MarketType: market}})
			require.Len(t, got, 2)
			assert.Equal(t, "2", got[0].ID)
			assert.True(t, got[0].Turnover)
			assert.Equal(t, "3", got[1].ID)
			assert.True(t, got[1].ScoringPlay)
		})
	}

	t.Run("OTHER market is ignored", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{{MarketType: "OTHER"}})
		assert.Empty(t, got)
	})
}

func TestNotablePlaysPlayerProps(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Players: []espn.PlayerBoxStats{
			{PlayerID: "p-chase", DisplayName: "Ja'Marr Chase", TeamAbbrev: "CIN"},
			{PlayerID: "p-burrow", DisplayName: "Joe Burrow", TeamAbbrev: "CIN"},
			{PlayerID: "p-folk", DisplayName: "Nick Folk", TeamAbbrev: "ATL"},
		},
		Plays: []espn.Play{
			{
				ID:         "short-rec",
				Period:     1,
				Clock:      "14:00",
				Type:       "Pass Reception",
				TeamAbbrev: "CIN",
				Yards:      4,
				Text:       "(Shotgun) J.Burrow pass short right to J.Chase to CIN 29 for 4 yards (S.Brown).",
			},
			{
				ID:         "long-rec",
				Period:     1,
				Clock:      "11:00",
				Type:       "Pass Reception",
				TeamAbbrev: "CIN",
				Yards:      18,
				Text:       "(Shotgun) J.Burrow pass deep middle to J.Chase to ATL 45 for 18 yards (J.Bates).",
			},
			{
				ID:          "td-pass",
				Period:      2,
				Clock:       "8:49",
				Type:        "Passing Touchdown",
				TeamAbbrev:  "CIN",
				Yards:       47,
				ScoringPlay: true,
				Text:        "(Shotgun) J.Burrow pass deep right to J.Chase for 47 yards, TOUCHDOWN. E.McPherson extra point is GOOD.",
			},
			{
				ID:         "short-rush",
				Period:     2,
				Clock:      "5:00",
				Type:       "Rush",
				TeamAbbrev: "ATL",
				Yards:      3,
				Text:       "B.Robinson left guard to ATL 33 for 3 yards.",
			},
			{
				ID:         "long-rush",
				Period:     2,
				Clock:      "4:20",
				Type:       "Rush",
				TeamAbbrev: "ATL",
				Yards:      19,
				Text:       "B.Robinson left end pushed ob at CIN 49 for 19 yards (J.Battle).",
			},
			{
				ID:         "penalty-15",
				Period:     3,
				Clock:      "10:00",
				Type:       "Penalty",
				TeamAbbrev: "CIN",
				Yards:      15,
				Text:       "J.Burrow pass incomplete to J.Chase. PENALTY on ATL, Defensive Pass Interference, 15 yards - No Play.",
			},
			{
				ID:          "fg-missed",
				Period:      3,
				Clock:       "6:00",
				Type:        "Field Goal Missed",
				TeamAbbrev:  "ATL",
				Yards:       38,
				ScoringPlay: false,
				Text:        "N.Folk 38 yard field goal is No Good, Wide Left.",
			},
			{
				ID:          "fg-good",
				Period:      4,
				Clock:       "2:00",
				Type:        "Field Goal Good",
				TeamAbbrev:  "ATL",
				Yards:       31,
				ScoringPlay: true,
				Text:        "N.Folk 31 yard field goal is GOOD, Center-L.McCullough, Holder-J.Bailey.",
			},
			{
				ID:         "kickoff-return",
				Period:     4,
				Clock:      "1:55",
				Type:       "Kickoff",
				TeamAbbrev: "CIN",
				Yards:      24,
				Text:       "N.Folk kicks 59 yards. B.Robinson to CIN 30 for 24 yards.",
			},
		},
	}

	t.Run("REC_YDS matches >= 10 yd gains and TDs, skips 4 yd reception and penalty", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "REC_YDS", PlayerName: new("Ja'Marr Chase"), Team: new("CIN")},
		})
		require.Len(t, got, 2)
		assert.Equal(t, "long-rec", got[0].ID)
		assert.Equal(t, "td-pass", got[1].ID)
	})

	t.Run("RECEPTIONS includes 4 yd reception", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "RECEPTIONS", PlayerName: new("Ja'Marr Chase"), Team: new("CIN")},
		})
		require.Len(t, got, 3)
		assert.Equal(t, []string{"short-rec", "long-rec", "td-pass"}, []string{got[0].ID, got[1].ID, got[2].ID})
	})

	t.Run("PASS_YDS matches passer only", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "PASS_YDS", PlayerID: new("p-burrow")},
		})
		require.Len(t, got, 2)
		assert.Equal(t, []string{"long-rec", "td-pass"}, []string{got[0].ID, got[1].ID})
	})

	t.Run("PASS_TDS matches passer on TD, ANYTIME_TD matches receiver only", func(t *testing.T) {
		t.Parallel()
		passTD := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "PASS_TDS", PlayerName: new("Joe Burrow"), Team: new("CIN")},
		})
		require.Len(t, passTD, 1)
		assert.Equal(t, "td-pass", passTD[0].ID)

		qbAnytime := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "ANYTIME_TD", PlayerName: new("Joe Burrow"), Team: new("CIN")},
		})
		assert.Empty(t, qbAnytime)

		wrAnytime := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "ANYTIME_TD", PlayerName: new("Ja'Marr Chase"), Team: new("CIN")},
		})
		require.Len(t, wrAnytime, 1)
		assert.Equal(t, "td-pass", wrAnytime[0].ID)
	})

	t.Run("RUSH_YDS skips short rushes and kickoffs", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "RUSH_YDS", PlayerName: new("Bijan Robinson (ATL)")},
		})
		require.Len(t, got, 1)
		assert.Equal(t, "long-rush", got[0].ID)
	})

	t.Run("KICKER_PTS matches made FG and skips missed FG", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "KICKER_PTS", PlayerName: new("Nick Folk"), Team: new("ATL")},
		})
		require.Len(t, got, 1)
		assert.Equal(t, "fg-good", got[0].ID)
	})

	t.Run("multiple legs matching same play deduplicate and preserve order", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "PASS_YDS", PlayerName: new("Joe Burrow"), Team: new("CIN")},
			{MarketType: "REC_YDS", PlayerName: new("Ja'Marr Chase"), Team: new("CIN")},
			{MarketType: "RUSH_YDS", PlayerName: new("Bijan Robinson"), Team: new("ATL")},
		})
		require.Len(t, got, 3)
		assert.Equal(t, []string{"long-rec", "td-pass", "long-rush"}, []string{got[0].ID, got[1].ID, got[2].ID})
	})
}

func TestNotablePlaysNameEdgeCasesAndTeamIsolation(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "wsh-jackson",
				Period:     1,
				Clock:      "10:00",
				Type:       "Pass Reception",
				TeamAbbrev: "WSH",
				Yards:      14,
				Text:       "J.Daniels pass short right to D.Jackson for 14 yards.",
			},
			{
				ID:         "lar-jackson",
				Period:     1,
				Clock:      "8:00",
				Type:       "Pass Reception",
				TeamAbbrev: "LAR",
				Yards:      16,
				Text:       "M.Stafford pass short left to D.Jackson for 16 yards.",
			},
			{
				ID:         "mahomes",
				Period:     2,
				Clock:      "12:00",
				Type:       "Rush",
				TeamAbbrev: "KC",
				Yards:      12,
				Text:       "P.Mahomes scrambles right end for 12 yards.",
			},
			{
				ID:         "stroud",
				Period:     2,
				Clock:      "9:00",
				Type:       "Rush",
				TeamAbbrev: "HOU",
				Yards:      11,
				Text:       "C.J. Stroud scrambles up the middle for 11 yards.",
			},
			{
				ID:         "stbrown",
				Period:     3,
				Clock:      "7:00",
				Type:       "Pass Reception",
				TeamAbbrev: "DET",
				Yards:      22,
				Text:       "J.Goff pass deep middle to A.St. Brown for 22 yards.",
			},
			{
				ID:         "browning",
				Period:     4,
				Clock:      "5:00",
				Type:       "Pass Reception",
				TeamAbbrev: "PHI",
				Yards:      15,
				Text:       "J.Hurts pass short right to A.Browning for 15 yards.",
			},
		},
	}

	t.Run("team abbreviation prevents cross-team last-name collision", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "REC_YDS", PlayerName: new("DeSean Jackson"), Team: new("WSH")},
		})
		require.Len(t, got, 1)
		assert.Equal(t, "wsh-jackson", got[0].ID)
	})

	t.Run("suffix stripped, initials, and compound last name", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "RUSH_YDS", PlayerName: new("Patrick Mahomes II"), Team: new("KC")},
			{MarketType: "RUSH_YDS", PlayerName: new("C.J. Stroud"), Team: new("HOU")},
			{MarketType: "REC_YDS", PlayerName: new("Amon-Ra St. Brown"), Team: new("DET")},
		})
		require.Len(t, got, 3)
		assert.Equal(t, []string{"mahomes", "stroud", "stbrown"}, []string{got[0].ID, got[1].ID, got[2].ID})
	})

	t.Run("word boundary prevents prefix false positive", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{MarketType: "REC_YDS", PlayerName: new("A.J. Brown"), Team: new("PHI")},
		})
		assert.Empty(t, got)
	})
}
