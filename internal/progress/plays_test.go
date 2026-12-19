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

func TestNotablePlaysSentimentAndImpacts(t *testing.T) {
	t.Parallel()

	bufTD := espn.Play{
		ID:          "buf-td",
		Period:      1,
		Clock:       "10:00",
		Type:        "Passing Touchdown",
		TeamAbbrev:  "BUF",
		Yards:       25,
		ScoringPlay: true,
		Text:        "J.Allen pass deep right to K.Shakir for 25 yards, TOUCHDOWN.",
	}
	miaTD := espn.Play{
		ID:          "mia-td",
		Period:      2,
		Clock:       "8:00",
		Type:        "Rushing Touchdown",
		TeamAbbrev:  "MIA",
		Yards:       12,
		ScoringPlay: true,
		Text:        "D.Achane 12 yd run, TOUCHDOWN.",
	}
	bufTurnover := espn.Play{
		ID:         "buf-int",
		Period:     2,
		Clock:      "3:00",
		Type:       "Pass Interception Return",
		TeamAbbrev: "BUF",
		Turnover:   true,
		Text:       "J.Allen pass INTERCEPTED by J.Ramsey.",
	}
	miaTurnover := espn.Play{
		ID:         "mia-fumble",
		Period:     3,
		Clock:      "11:00",
		Type:       "Fumble Recovery (Opponent)",
		TeamAbbrev: "MIA",
		Turnover:   true,
		Text:       "T.Tagovailoa FUMBLES, recovered by BUF.",
	}

	t.Run("team and total markets", func(t *testing.T) {
		t.Parallel()
		box := &espn.BoxScore{Plays: []espn.Play{bufTD, miaTD, bufTurnover, miaTurnover}}

		tests := []struct {
			name      string
			leg       db.Leg
			wantIDs   []string
			wantSents []progress.PlaySentiment
		}{
			{
				name:    "SPREAD BUF",
				leg:     db.Leg{ID: 1, MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF")},
				wantIDs: []string{"buf-td", "mia-td", "buf-int", "mia-fumble"},
				wantSents: []progress.PlaySentiment{
					progress.SentimentHelps,
					progress.SentimentHurts,
					progress.SentimentHurts,
					progress.SentimentHelps,
				},
			},
			{
				name:    "ML BUF parsed from selection",
				leg:     db.Leg{ID: 2, MarketType: "ML", Selection: "BUF ML"},
				wantIDs: []string{"buf-td", "mia-td", "buf-int", "mia-fumble"},
				wantSents: []progress.PlaySentiment{
					progress.SentimentHelps,
					progress.SentimentHurts,
					progress.SentimentHurts,
					progress.SentimentHelps,
				},
			},
			{
				name:    "TOTAL OVER",
				leg:     db.Leg{ID: 3, MarketType: "TOTAL", Selection: "Over 48.5", Side: new("OVER")},
				wantIDs: []string{"buf-td", "mia-td", "buf-int", "mia-fumble"},
				wantSents: []progress.PlaySentiment{
					progress.SentimentHelps,
					progress.SentimentHelps,
					progress.SentimentHurts,
					progress.SentimentHurts,
				},
			},
			{
				name:    "TOTAL UNDER",
				leg:     db.Leg{ID: 4, MarketType: "TOTAL", Selection: "Under 48.5", Side: new("UNDER")},
				wantIDs: []string{"buf-td", "mia-td", "buf-int", "mia-fumble"},
				wantSents: []progress.PlaySentiment{
					progress.SentimentHurts,
					progress.SentimentHurts,
					progress.SentimentHelps,
					progress.SentimentHelps,
				},
			},
			{
				name: "TEAM_TOTAL BUF OVER scopes to BUF plays only",
				leg: db.Leg{
					ID:         5,
					MarketType: "TEAM_TOTAL",
					Selection:  "BUF Over 24.5",
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantIDs:   []string{"buf-td", "buf-int"},
				wantSents: []progress.PlaySentiment{progress.SentimentHelps, progress.SentimentHurts},
			},
			{
				name: "TEAM_TOTAL BUF UNDER scopes to BUF plays only",
				leg: db.Leg{
					ID:         6,
					MarketType: "TEAM_TOTAL",
					Selection:  "BUF Under 24.5",
					Team:       new("BUF"),
					Side:       new("UNDER"),
				},
				wantIDs:   []string{"buf-td", "buf-int"},
				wantSents: []progress.PlaySentiment{progress.SentimentHurts, progress.SentimentHelps},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				got := progress.NotablePlaysForLegs(box, []db.Leg{tc.leg})
				require.Len(t, got, len(tc.wantIDs))
				for i, p := range got {
					assert.Equal(t, tc.wantIDs[i], p.ID)
					assert.Equal(t, tc.wantSents[i], p.Sentiment)
					require.Len(t, p.Impacts, 1)
					assert.Equal(t, tc.leg.ID, p.Impacts[0].LegID)
					assert.Equal(t, tc.leg.Selection, p.Impacts[0].Selection)
					assert.Equal(t, tc.wantSents[i], p.Impacts[0].Sentiment)
					assert.NotEmpty(t, p.Impacts[0].Summary)
				}
			})
		}
	})

	t.Run("player props positive, negative, and turnover polarity", func(t *testing.T) {
		t.Parallel()
		box := &espn.BoxScore{
			Plays: []espn.Play{
				{
					ID:         "pass-gain",
					Period:     1,
					Clock:      "12:00",
					Type:       "Pass Reception",
					TeamAbbrev: "BUF",
					Yards:      18,
					Text:       "J.Allen pass short middle to K.Shakir for 18 yards.",
				},
				{
					ID:         "rush-loss",
					Period:     2,
					Clock:      "9:00",
					Type:       "Rush",
					TeamAbbrev: "BUF",
					Yards:      -5,
					Text:       "J.Cook right end for -5 yards.",
				},
				{
					ID:         "short-rec",
					Period:     2,
					Clock:      "6:00",
					Type:       "Pass Reception",
					TeamAbbrev: "BUF",
					Yards:      4,
					Text:       "J.Allen pass short left to K.Shakir for 4 yards.",
				},
				{
					ID:          "fg-good",
					Period:      3,
					Clock:       "4:00",
					Type:        "Field Goal Good",
					TeamAbbrev:  "BUF",
					Yards:       42,
					ScoringPlay: true,
					Text:        "T.Bass 42 yard field goal is GOOD.",
				},
				bufTD,
				bufTurnover,
			},
		}

		tests := []struct {
			name       string
			leg        db.Leg
			wantPlayID string
			wantSent   progress.PlaySentiment
			wantSubstr string
		}{
			{
				name: "PASS_YDS OVER positive gain helps",
				leg: db.Leg{
					ID:         10,
					MarketType: "PASS_YDS",
					Selection:  "Josh Allen Over 245.5 Pass Yds",
					PlayerName: new("Josh Allen"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "pass-gain",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "+18 yds",
			},
			{
				name: "PASS_YDS UNDER positive gain hurts",
				leg: db.Leg{
					ID:         11,
					MarketType: "PASS_YDS",
					Selection:  "Josh Allen Under 245.5 Pass Yds",
					PlayerName: new("Josh Allen"),
					Team:       new("BUF"),
					Side:       new("UNDER"),
				},
				wantPlayID: "pass-gain",
				wantSent:   progress.SentimentHurts,
				wantSubstr: "+18 yds",
			},
			{
				name: "PASS_YDS OVER turnover hurts",
				leg: db.Leg{
					ID:         12,
					MarketType: "PASS_YDS",
					Selection:  "Josh Allen Over 245.5 Pass Yds",
					PlayerName: new("Josh Allen"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "buf-int",
				wantSent:   progress.SentimentHurts,
				wantSubstr: "Turnover hurts",
			},
			{
				name: "PASS_YDS UNDER turnover helps",
				leg: db.Leg{
					ID:         13,
					MarketType: "PASS_YDS",
					Selection:  "Josh Allen Under 245.5 Pass Yds",
					PlayerName: new("Josh Allen"),
					Team:       new("BUF"),
					Side:       new("UNDER"),
				},
				wantPlayID: "buf-int",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "Turnover helps",
			},
			{
				name: "RUSH_YDS OVER negative yards hurts",
				leg: db.Leg{
					ID:         14,
					MarketType: "RUSH_YDS",
					Selection:  "James Cook Over 65.5 Rush Yds",
					PlayerName: new("James Cook"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "rush-loss",
				wantSent:   progress.SentimentHurts,
				wantSubstr: "-5 yds",
			},
			{
				name: "RUSH_YDS UNDER negative yards helps",
				leg: db.Leg{
					ID:         15,
					MarketType: "RUSH_YDS",
					Selection:  "James Cook Under 65.5 Rush Yds",
					PlayerName: new("James Cook"),
					Team:       new("BUF"),
					Side:       new("UNDER"),
				},
				wantPlayID: "rush-loss",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "-5 yds",
			},
			{
				name: "RECEPTIONS OVER short reception helps",
				leg: db.Leg{
					ID:         16,
					MarketType: "RECEPTIONS",
					Selection:  "Khalil Shakir Over 4.5 Rec",
					PlayerName: new("Khalil Shakir"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "short-rec",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "+1 rec",
			},
			{
				name: "RECEPTIONS UNDER short reception hurts",
				leg: db.Leg{
					ID:         17,
					MarketType: "RECEPTIONS",
					Selection:  "Khalil Shakir Under 4.5 Rec",
					PlayerName: new("Khalil Shakir"),
					Team:       new("BUF"),
					Side:       new("UNDER"),
				},
				wantPlayID: "short-rec",
				wantSent:   progress.SentimentHurts,
				wantSubstr: "+1 rec",
			},
			{
				name: "PASS_TDS OVER TD helps",
				leg: db.Leg{
					ID:         18,
					MarketType: "PASS_TDS",
					Selection:  "Josh Allen Over 1.5 Pass TDs",
					PlayerName: new("Josh Allen"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "buf-td",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "Scoring play helps",
			},
			{
				name: "ANYTIME_TD empty side defaults to helps",
				leg: db.Leg{
					ID:         19,
					MarketType: "ANYTIME_TD",
					Selection:  "Khalil Shakir Anytime TD",
					PlayerName: new("Khalil Shakir"),
					Team:       new("BUF"),
				},
				wantPlayID: "buf-td",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "Scoring play helps",
			},
			{
				name: "ANYTIME_TD NO hurts on TD",
				leg: db.Leg{
					ID:         20,
					MarketType: "ANYTIME_TD",
					Selection:  "Khalil Shakir No TD",
					PlayerName: new("Khalil Shakir"),
					Team:       new("BUF"),
					Side:       new("NO"),
				},
				wantPlayID: "buf-td",
				wantSent:   progress.SentimentHurts,
				wantSubstr: "Scoring play hurts",
			},
			{
				name: "KICKER_PTS OVER made FG helps",
				leg: db.Leg{
					ID:         21,
					MarketType: "KICKER_PTS",
					Selection:  "Tyler Bass Over 7.5 Kicking Pts",
					PlayerName: new("Tyler Bass"),
					Team:       new("BUF"),
					Side:       new("OVER"),
				},
				wantPlayID: "fg-good",
				wantSent:   progress.SentimentHelps,
				wantSubstr: "Scoring play helps",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				got := progress.NotablePlaysForLegs(box, []db.Leg{tc.leg})
				var found *progress.NotablePlay
				for i := range got {
					if got[i].ID == tc.wantPlayID {
						found = &got[i]
						break
					}
				}
				require.NotNil(t, found, "expected play %s to match", tc.wantPlayID)
				assert.Equal(t, tc.wantSent, found.Sentiment)
				require.Len(t, found.Impacts, 1)
				assert.Equal(t, tc.wantSent, found.Impacts[0].Sentiment)
				assert.Contains(t, found.Impacts[0].Summary, tc.wantSubstr)
			})
		}
	})

	t.Run("multi-leg same-game play aggregates mixed and aligned impacts", func(t *testing.T) {
		t.Parallel()
		box := &espn.BoxScore{Plays: []espn.Play{bufTD}}
		legs := []db.Leg{
			{ID: 101, MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF")},
			{ID: 102, MarketType: "TOTAL", Selection: "Under 48.5", Side: new("UNDER")},
			{
				ID:         103,
				MarketType: "PASS_YDS",
				Selection:  "Josh Allen Over 245.5 Pass Yds",
				PlayerName: new("Josh Allen"),
				Team:       new("BUF"),
				Side:       new("OVER"),
			},
		}
		got := progress.NotablePlaysForLegs(box, legs)
		require.Len(t, got, 1)
		assert.Equal(t, progress.SentimentMixed, got[0].Sentiment)
		require.Len(t, got[0].Impacts, 3)
		assert.Equal(t, progress.SentimentHelps, got[0].Impacts[0].Sentiment)
		assert.Equal(t, progress.SentimentHurts, got[0].Impacts[1].Sentiment)
		assert.Equal(t, progress.SentimentHelps, got[0].Impacts[2].Sentiment)

		aligned := progress.NotablePlaysForLegs(box, []db.Leg{legs[0], legs[2]})
		require.Len(t, aligned, 1)
		assert.Equal(t, progress.SentimentHelps, aligned[0].Sentiment)
		require.Len(t, aligned[0].Impacts, 2)
	})

	t.Run("missing team abbrev or side degrades to neutral", func(t *testing.T) {
		t.Parallel()
		box := &espn.BoxScore{
			Plays: []espn.Play{
				{ID: "no-team-td", Period: 1, Clock: "5:00", Text: "Touchdown", ScoringPlay: true},
			},
		}
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{ID: 201, MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF")},
			{ID: 202, MarketType: "TOTAL", Selection: "Total 48.5"},
		})
		require.Len(t, got, 1)
		assert.Equal(t, progress.SentimentNeutral, got[0].Sentiment)
		require.Len(t, got[0].Impacts, 2)
		assert.Equal(t, progress.SentimentNeutral, got[0].Impacts[0].Sentiment)
		assert.Equal(t, progress.SentimentNeutral, got[0].Impacts[1].Sentiment)
	})
}

func TestNotablePlaysMarketTypeIsolation(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "darnold-pass",
				Period:     1,
				Clock:      "4:13",
				Type:       "Pass Reception",
				TeamAbbrev: "SEA",
				Yards:      19,
				Text:       "S.Darnold pass deep left to R.Shaheed pushed ob at SEA 44 for 19 yards (J.Thompson).",
			},
			{
				ID:         "darnold-pass-empty-type",
				Period:     1,
				Clock:      "3:50",
				TeamAbbrev: "SEA",
				Yards:      15,
				Text:       "S.Darnold pass short right to R.Shaheed for 15 yards.",
			},
			{
				ID:         "darnold-sack",
				Period:     1,
				Clock:      "3:10",
				Type:       "Sack",
				TeamAbbrev: "SEA",
				Yards:      -8,
				Text:       "S.Darnold sacked at SEA 36 for -8 yards.",
			},
			{
				ID:         "darnold-int",
				Period:     2,
				Clock:      "12:00",
				Type:       "Pass Interception Return",
				TeamAbbrev: "SEA",
				Turnover:   true,
				Text:       "S.Darnold pass deep middle INTERCEPTED by J.Thompson.",
			},
			{
				ID:         "darnold-rush",
				Period:     2,
				Clock:      "8:30",
				Type:       "Rush",
				TeamAbbrev: "SEA",
				Yards:      12,
				Text:       "S.Darnold scrambles right end for 12 yards.",
			},
			{
				ID:         "walker-rush",
				Period:     3,
				Clock:      "10:00",
				Type:       "Rush",
				TeamAbbrev: "SEA",
				Yards:      16,
				Text:       "K.Walker right tackle for 16 yards.",
			},
		},
	}

	t.Run("RUSH_YDS skips passing plays, sacks, and interceptions", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         1,
				MarketType: "RUSH_YDS",
				Selection:  "Sam Darnold Over 5.5 Rush Yds",
				PlayerName: new("Sam Darnold"),
				Team:       new("SEA"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, got, 1)
		assert.Equal(t, "darnold-rush", got[0].ID)
	})

	t.Run("PASS_YDS skips rushing plays and sacks", func(t *testing.T) {
		t.Parallel()
		got := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         2,
				MarketType: "PASS_YDS",
				Selection:  "Sam Darnold Over 225.5 Pass Yds",
				PlayerName: new("Sam Darnold"),
				Team:       new("SEA"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, got, 3)
		assert.Equal(t,
			[]string{"darnold-pass", "darnold-pass-empty-type", "darnold-int"},
			[]string{got[0].ID, got[1].ID, got[2].ID},
		)
	})

	t.Run("REC_YDS and RECEPTIONS skip rushing plays", func(t *testing.T) {
		t.Parallel()
		for _, market := range []string{"REC_YDS", "RECEPTIONS"} {
			got := progress.NotablePlaysForLegs(box, []db.Leg{
				{
					ID:         3,
					MarketType: market,
					Selection:  "Kenneth Walker",
					PlayerName: new("Kenneth Walker"),
					Team:       new("SEA"),
					Side:       new("OVER"),
				},
			})
			assert.Empty(t, got, market)
		}
	})

	t.Run("RUSH_REC_YDS scopes passing plays to receiver only", func(t *testing.T) {
		t.Parallel()
		darnold := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         4,
				MarketType: "RUSH_REC_YDS",
				Selection:  "Sam Darnold Over 10.5 Rush + Rec Yds",
				PlayerName: new("Sam Darnold"),
				Team:       new("SEA"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, darnold, 1)
		assert.Equal(t, "darnold-rush", darnold[0].ID)

		shaheed := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         5,
				MarketType: "RUSH_REC_YDS",
				Selection:  "Rashid Shaheed Over 45.5 Rush + Rec Yds",
				PlayerName: new("Rashid Shaheed"),
				Team:       new("SEA"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, shaheed, 2)
		assert.Equal(t, []string{"darnold-pass", "darnold-pass-empty-type"}, []string{shaheed[0].ID, shaheed[1].ID})
	})
}

func TestNotablePlaysExpandedMarkets(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "allen-int",
				Period:     1,
				Clock:      "9:15",
				Type:       "Pass Interception Return",
				TeamAbbrev: "BUF",
				Turnover:   true,
				Text:       "J.Allen pass deep middle INTERCEPTED by J.Ramsey at MIA 20.",
			},
			{
				ID:         "chubb-sack",
				Period:     2,
				Clock:      "7:40",
				Type:       "Sack",
				TeamAbbrev: "BUF",
				Yards:      -9,
				Text:       "J.Allen sacked at BUF 22 for -9 yards (B.Chubb).",
			},
			{
				ID:         "chubb-strip-sack",
				Period:     2,
				Clock:      "4:05",
				Type:       "Sack",
				TeamAbbrev: "BUF",
				Yards:      -7,
				Turnover:   true,
				Text:       "J.Allen sacked at BUF 18 for -7 yards (B.Chubb). FUMBLES, recovered by MIA.",
			},
			{
				ID:          "bass-fg-missed",
				Period:      3,
				Clock:       "8:12",
				Type:        "Field Goal Missed",
				TeamAbbrev:  "BUF",
				Yards:       51,
				ScoringPlay: false,
				Text:        "T.Bass 51 yard field goal is No Good, Wide Right.",
			},
			{
				ID:          "bass-fg-good",
				Period:      3,
				Clock:       "3:30",
				Type:        "Field Goal Good",
				TeamAbbrev:  "BUF",
				Yards:       39,
				ScoringPlay: true,
				Text:        "T.Bass 39 yard field goal is GOOD.",
			},
			{
				ID:          "buf-td-xp",
				Period:      4,
				Clock:       "1:50",
				Type:        "Passing Touchdown",
				TeamAbbrev:  "BUF",
				Yards:       14,
				ScoringPlay: true,
				Text:        "J.Allen pass short right to K.Shakir for 14 yards, TOUCHDOWN. T.Bass extra point is GOOD.",
			},
		},
	}

	t.Run("PASS_INT helps OVER, hurts UNDER, and scopes to passer", func(t *testing.T) {
		t.Parallel()
		over := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         1,
				MarketType: "PASS_INT",
				Selection:  "Josh Allen Over 0.5 Pass INT",
				PlayerName: new("Josh Allen"),
				Team:       new("BUF"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, over, 1)
		assert.Equal(t, "allen-int", over[0].ID)
		assert.Equal(t, progress.SentimentHelps, over[0].Sentiment)
		assert.Contains(t, over[0].Impacts[0].Summary, "Interception helps")

		under := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         2,
				MarketType: "PASS_INT",
				Selection:  "Josh Allen Under 0.5 Pass INT",
				PlayerName: new("Josh Allen"),
				Team:       new("BUF"),
				Side:       new("UNDER"),
			},
		})
		require.Len(t, under, 1)
		assert.Equal(t, "allen-int", under[0].ID)
		assert.Equal(t, progress.SentimentHurts, under[0].Sentiment)
		assert.Contains(t, under[0].Impacts[0].Summary, "Interception hurts")

		interceptor := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         3,
				MarketType: "PASS_INT",
				Selection:  "Jalen Ramsey Over 0.5 Pass INT",
				PlayerName: new("Jalen Ramsey"),
				Team:       new("BUF"),
				Side:       new("OVER"),
			},
		})
		assert.Empty(t, interceptor)
	})

	t.Run("SACKS helps OVER and hurts UNDER on sack and strip-sack plays", func(t *testing.T) {
		t.Parallel()
		over := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         4,
				MarketType: "SACKS",
				Selection:  "Bradley Chubb Over 0.5 Sacks",
				PlayerName: new("Bradley Chubb"),
				Team:       new("MIA"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, over, 2)
		assert.Equal(t, []string{"chubb-sack", "chubb-strip-sack"}, []string{over[0].ID, over[1].ID})
		assert.Equal(t, progress.SentimentHelps, over[0].Sentiment)
		assert.Contains(t, over[0].Impacts[0].Summary, "Sack helps")
		assert.Equal(t, progress.SentimentHelps, over[1].Sentiment)
		assert.Contains(t, over[1].Impacts[0].Summary, "Sack helps")

		under := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         5,
				MarketType: "SACKS",
				Selection:  "Bradley Chubb Under 0.5 Sacks",
				PlayerName: new("Bradley Chubb"),
				Team:       new("MIA"),
				Side:       new("UNDER"),
			},
		})
		require.Len(t, under, 2)
		assert.Equal(t, progress.SentimentHurts, under[0].Sentiment)
		assert.Contains(t, under[0].Impacts[0].Summary, "Sack hurts")
		assert.Equal(t, progress.SentimentHurts, under[1].Sentiment)
		assert.Contains(t, under[1].Impacts[0].Summary, "Sack hurts")
	})

	t.Run("FG_MADE and XP_MADE match scoring plays and skip missed FG", func(t *testing.T) {
		t.Parallel()
		fg := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         6,
				MarketType: "FG_MADE",
				Selection:  "Tyler Bass Over 1.5 FG Made",
				PlayerName: new("Tyler Bass"),
				Team:       new("BUF"),
				Side:       new("OVER"),
			},
		})
		require.Len(t, fg, 2)
		assert.Equal(t, []string{"bass-fg-good", "buf-td-xp"}, []string{fg[0].ID, fg[1].ID})
		assert.Equal(t, progress.SentimentHelps, fg[0].Sentiment)
		assert.Contains(t, fg[0].Impacts[0].Summary, "Scoring play helps")

		xp := progress.NotablePlaysForLegs(box, []db.Leg{
			{
				ID:         7,
				MarketType: "XP_MADE",
				Selection:  "Tyler Bass Under 2.5 XP Made",
				PlayerName: new("Tyler Bass"),
				Team:       new("BUF"),
				Side:       new("UNDER"),
			},
		})
		require.Len(t, xp, 2)
		assert.Equal(t, []string{"bass-fg-good", "buf-td-xp"}, []string{xp[0].ID, xp[1].ID})
		assert.Equal(t, progress.SentimentHurts, xp[1].Sentiment)
		assert.Contains(t, xp[1].Impacts[0].Summary, "Scoring play hurts")
	})
}
