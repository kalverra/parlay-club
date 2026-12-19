package grader_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func sampleBox() *espn.BoxScore {
	return &espn.BoxScore{
		Completed: true,
		HasStats:  true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "3918298",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingYards: 280, PassingTDs: 2},
				Rushing:     espn.RushingStats{RushingAttempts: 6, RushingYards: 32, RushingTDs: 0},
			},
			{
				PlayerID:    "4379399",
				DisplayName: "James Cook III",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingAttempts: 18, RushingYards: 95, RushingTDs: 1},
				// Appears in rushing only; receiving stats are 0 (played, not DNP).
			},
			{
				PlayerID:    "4241457",
				DisplayName: "Tyreek Hill",
				TeamAbbrev:  "MIA",
				Receiving:   espn.ReceivingStats{Receptions: 7, ReceivingYards: 112, ReceivingTDs: 1},
			},
			{
				PlayerID:    "4035687",
				DisplayName: "Braxton Berrios",
				TeamAbbrev:  "MIA",
				OtherTDs:    1, // punt/kick return TD
			},
			{
				PlayerID:    "3051909",
				DisplayName: "Tyler Bass",
				TeamAbbrev:  "BUF",
				Kicking:     espn.KickingStats{FieldGoalsMade: 2, ExtraPointsMade: 3, TotalKickingPoints: 9},
			},
			{
				PlayerID:    "4360234",
				DisplayName: "Jason Sanders",
				TeamAbbrev:  "MIA",
				// TotalKickingPoints omitted (0): fallback 2*3 + 4 = 10.
				Kicking: espn.KickingStats{FieldGoalsMade: 2, ExtraPointsMade: 4},
			},
		},
	}
}

func finalGame(homeScore int) grader.GameScore {
	return grader.GameScore{
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeScore: new(homeScore),
		AwayScore: new(20),
		Final:     true,
	}
}

func TestGradeLeg_GameAndTeamMarkets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		leg  grader.LegInput
		game grader.GameScore
		want parlay.Result
	}{
		// Non-final
		{
			name: "non-final game returns pending",
			leg:  grader.LegInput{Market: "ML", Team: "BUF", Side: "TEAM"},
			game: grader.GameScore{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: new(14),
				AwayScore: new(7),
				Final:     false,
			},
			want: parlay.Pending,
		},
		// SPREAD
		{
			name: "spread home favorite wins",
			leg:  grader.LegInput{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "spread home favorite loses",
			leg:  grader.LegInput{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-7.5)},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "spread integer push",
			leg:  grader.LegInput{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-7.0)},
			game: finalGame(27),
			want: parlay.Push,
		},
		{
			name: "spread away underdog wins",
			leg:  grader.LegInput{Market: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(7.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "spread away underdog loses",
			leg:  grader.LegInput{Market: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(6.5)},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "spread missing line",
			leg:  grader.LegInput{Market: "SPREAD", Team: "BUF", Side: "TEAM"},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		{
			name: "spread unmatched team",
			leg:  grader.LegInput{Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.5)},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		{
			name: "spread missing scores",
			leg:  grader.LegInput{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5)},
			game: grader.GameScore{HomeTeam: "BUF", AwayTeam: "MIA", Final: true},
			want: parlay.NeedsGrading,
		},
		// ML
		{
			name: "ml home wins",
			leg:  grader.LegInput{Market: "ML", Team: "BUF", Side: "TEAM"},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "ml away loses",
			leg:  grader.LegInput{Market: "ML", Team: "MIA", Side: "TEAM"},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "ml tie pushes",
			leg:  grader.LegInput{Market: "ML", Team: "BUF", Side: "TEAM"},
			game: finalGame(20),
			want: parlay.Push,
		},
		{
			name: "ml unmatched team",
			leg:  grader.LegInput{Market: "ML", Team: "NYJ", Side: "TEAM"},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		{
			name: "ml missing scores",
			leg:  grader.LegInput{Market: "ML", Team: "BUF", Side: "TEAM"},
			game: grader.GameScore{HomeTeam: "BUF", AwayTeam: "MIA", Final: true},
			want: parlay.NeedsGrading,
		},
		// TOTAL
		{
			name: "total over wins",
			leg:  grader.LegInput{Market: "TOTAL", Side: "OVER", Line: new(46.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "total over loses",
			leg:  grader.LegInput{Market: "TOTAL", Side: "OVER", Line: new(47.5)},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "total under wins",
			leg:  grader.LegInput{Market: "TOTAL", Side: "UNDER", Line: new(47.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "total under loses",
			leg:  grader.LegInput{Market: "TOTAL", Side: "UNDER", Line: new(46.5)},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "total integer push",
			leg:  grader.LegInput{Market: "TOTAL", Side: "OVER", Line: new(47.0)},
			game: finalGame(27),
			want: parlay.Push,
		},
		{
			name: "total missing line",
			leg:  grader.LegInput{Market: "TOTAL", Side: "OVER"},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		{
			name: "total invalid side",
			leg:  grader.LegInput{Market: "TOTAL", Side: "TEAM", Line: new(47.5)},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		// TEAM_TOTAL
		{
			name: "team total home over wins",
			leg:  grader.LegInput{Market: "TEAM_TOTAL", Team: "BUF", Side: "OVER", Line: new(26.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "team total away under wins",
			leg:  grader.LegInput{Market: "TEAM_TOTAL", Team: "MIA", Side: "UNDER", Line: new(20.5)},
			game: finalGame(27),
			want: parlay.Won,
		},
		{
			name: "team total away over loses",
			leg:  grader.LegInput{Market: "TEAM_TOTAL", Team: "MIA", Side: "OVER", Line: new(20.5)},
			game: finalGame(27),
			want: parlay.Lost,
		},
		{
			name: "team total integer push",
			leg:  grader.LegInput{Market: "TEAM_TOTAL", Team: "MIA", Side: "UNDER", Line: new(20.0)},
			game: finalGame(27),
			want: parlay.Push,
		},
		{
			name: "team total unmatched team",
			leg:  grader.LegInput{Market: "TEAM_TOTAL", Team: "NE", Side: "OVER", Line: new(20.5)},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		// OTHER & unknown
		{
			name: "other always needs grading",
			leg:  grader.LegInput{Market: "OTHER"},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
		{
			name: "unknown market needs grading",
			leg:  grader.LegInput{Market: "FIRST_TD", Team: "BUF"},
			game: finalGame(27),
			want: parlay.NeedsGrading,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, tt.game, nil))
		})
	}
}

func TestGradeLeg_PlayerProps(t *testing.T) {
	t.Parallel()

	game := finalGame(27)
	box := sampleBox()

	tests := []struct {
		name string
		leg  grader.LegInput
		box  *espn.BoxScore
		want parlay.Result
	}{
		// PASS_YDS (Josh Allen: 280)
		{
			name: "pass yds over wins",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "OVER", Line: new(279.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "pass yds over loses",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "OVER", Line: new(280.5)},
			box:  box,
			want: parlay.Lost,
		},
		{
			name: "pass yds integer push",
			leg: grader.LegInput{
				Market:   "PASS_YDS",
				PlayerID: "3918298",
				Team:     "BUF",
				Side:     "UNDER",
				Line:     new(280.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// PASS_TDS (Josh Allen: 2)
		{
			name: "pass tds over wins",
			leg:  grader.LegInput{Market: "PASS_TDS", PlayerID: "3918298", Team: "BUF", Side: "OVER", Line: new(1.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "pass tds under loses",
			leg:  grader.LegInput{Market: "PASS_TDS", PlayerID: "3918298", Team: "BUF", Side: "UNDER", Line: new(1.5)},
			box:  box,
			want: parlay.Lost,
		},
		{
			name: "pass tds push",
			leg: grader.LegInput{
				Market:   "PASS_TDS",
				PlayerID: "3918298",
				Team:     "BUF",
				Side:     "OVER",
				Line:     new(2.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// RUSH_YDS (James Cook III: 95)
		{
			name: "rush yds over wins",
			leg:  grader.LegInput{Market: "RUSH_YDS", PlayerID: "4379399", Team: "BUF", Side: "OVER", Line: new(89.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "rush yds under wins",
			leg:  grader.LegInput{Market: "RUSH_YDS", PlayerID: "4379399", Team: "BUF", Side: "UNDER", Line: new(99.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "rush yds push",
			leg: grader.LegInput{
				Market:   "RUSH_YDS",
				PlayerID: "4379399",
				Team:     "BUF",
				Side:     "OVER",
				Line:     new(95.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// RUSH_ATT (James Cook III: 18)
		{
			name: "rush att over wins",
			leg:  grader.LegInput{Market: "RUSH_ATT", PlayerID: "4379399", Team: "BUF", Side: "OVER", Line: new(17.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "rush att under loses",
			leg:  grader.LegInput{Market: "RUSH_ATT", PlayerID: "4379399", Team: "BUF", Side: "UNDER", Line: new(17.5)},
			box:  box,
			want: parlay.Lost,
		},
		{
			name: "rush att push",
			leg: grader.LegInput{
				Market:   "RUSH_ATT",
				PlayerID: "4379399",
				Team:     "BUF",
				Side:     "UNDER",
				Line:     new(18.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// REC_YDS (Tyreek Hill: 112)
		{
			name: "rec yds over wins",
			leg:  grader.LegInput{Market: "REC_YDS", PlayerID: "4241457", Team: "MIA", Side: "OVER", Line: new(99.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "rec yds over loses",
			leg:  grader.LegInput{Market: "REC_YDS", PlayerID: "4241457", Team: "MIA", Side: "OVER", Line: new(115.5)},
			box:  box,
			want: parlay.Lost,
		},
		// RECEPTIONS (Tyreek Hill: 7)
		{
			name: "receptions over wins",
			leg:  grader.LegInput{Market: "RECEPTIONS", PlayerID: "4241457", Team: "MIA", Side: "OVER", Line: new(6.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "receptions push",
			leg: grader.LegInput{
				Market:   "RECEPTIONS",
				PlayerID: "4241457",
				Team:     "MIA",
				Side:     "OVER",
				Line:     new(7.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// KICKER_PTS (Tyler Bass: 9 via TotalKickingPoints; Jason Sanders: 10 via fallback 2*3+4)
		{
			name: "kicker pts totalKickingPoints over wins",
			leg:  grader.LegInput{Market: "KICKER_PTS", PlayerID: "3051909", Team: "BUF", Side: "OVER", Line: new(8.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "kicker pts fallback calculation over wins",
			leg:  grader.LegInput{Market: "KICKER_PTS", PlayerID: "4360234", Team: "MIA", Side: "OVER", Line: new(9.5)},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "kicker pts push",
			leg: grader.LegInput{
				Market:   "KICKER_PTS",
				PlayerID: "4360234",
				Team:     "MIA",
				Side:     "UNDER",
				Line:     new(10.0),
			},
			box:  box,
			want: parlay.Push,
		},
		// ANYTIME_TD
		{
			name: "anytime td rushing td wins",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "4379399", Team: "BUF", Side: "YES"},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "anytime td receiving td wins",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "4241457", Team: "MIA", Side: "YES"},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "anytime td return/other td wins",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "4035687", Team: "MIA", Side: "YES"},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "anytime td excludes passing tds",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "3918298", Team: "BUF", Side: "YES"},
			box:  box,
			want: parlay.Lost,
		},
		{
			name: "anytime td side NO wins when 0 rush/rec/other tds",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "3918298", Team: "BUF", Side: "NO"},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "anytime td side NO loses when scored",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "4379399", Team: "BUF", Side: "NO"},
			box:  box,
			want: parlay.Lost,
		},
		{
			name: "anytime td empty side defaults to YES",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "4379399", Team: "BUF"},
			box:  box,
			want: parlay.Won,
		},
		// Player active in another category (0, not VOID)
		{
			name: "player active in rushing has 0 receptions (not void)",
			leg: grader.LegInput{
				Market:   "RECEPTIONS",
				PlayerID: "4379399",
				Team:     "BUF",
				Side:     "UNDER",
				Line:     new(0.5),
			},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "player active in rushing loses over 0.5 receptions",
			leg:  grader.LegInput{Market: "RECEPTIONS", PlayerID: "4379399", Team: "BUF", Side: "OVER", Line: new(0.5)},
			box:  box,
			want: parlay.Lost,
		},
		// Name fallback matching & team narrowing
		{
			name: "name fallback matches normalized name without suffix",
			leg: grader.LegInput{
				Market:     "RUSH_YDS",
				PlayerName: "james cook",
				Team:       "BUF",
				Side:       "OVER",
				Line:       new(89.5),
			},
			box:  box,
			want: parlay.Won,
		},
		{
			name: "name fallback narrowed by team avoids wrong team",
			leg: grader.LegInput{
				Market:     "RUSH_YDS",
				PlayerName: "James Cook",
				Team:       "MIA",
				Side:       "OVER",
				Line:       new(89.5),
			},
			box:  box,
			want: parlay.Void,
		},
		// DNP vs missing stats
		{
			name: "absent player in populated box score is void (DNP)",
			leg: grader.LegInput{
				Market:     "REC_YDS",
				PlayerID:   "9999999",
				PlayerName: "Keon Coleman",
				Team:       "BUF",
				Side:       "OVER",
				Line:       new(39.5),
			},
			box:  box,
			want: parlay.Void,
		},
		{
			name: "empty box score (HasStats false) returns needs grading",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "OVER", Line: new(245.5)},
			box:  &espn.BoxScore{Completed: true, HasStats: false},
			want: parlay.NeedsGrading,
		},
		{
			name: "nil box score returns needs grading",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "OVER", Line: new(245.5)},
			box:  nil,
			want: parlay.NeedsGrading,
		},
		{
			name: "prop with no player id and no player name returns needs grading",
			leg:  grader.LegInput{Market: "PASS_YDS", Team: "BUF", Side: "OVER", Line: new(245.5)},
			box:  box,
			want: parlay.NeedsGrading,
		},
		{
			name: "prop with missing line returns needs grading",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "OVER"},
			box:  box,
			want: parlay.NeedsGrading,
		},
		{
			name: "prop with invalid side returns needs grading",
			leg:  grader.LegInput{Market: "PASS_YDS", PlayerID: "3918298", Team: "BUF", Side: "YES", Line: new(245.5)},
			box:  box,
			want: parlay.NeedsGrading,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, tt.box))
		})
	}
}

func TestGradeLeg_PlayerNameNormalization(t *testing.T) {
	t.Parallel()

	game := grader.GameScore{
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeScore: new(27),
		AwayScore: new(20),
		Final:     true,
	}
	box := &espn.BoxScore{
		Completed: true,
		HasStats:  true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "1001",
				DisplayName: "José Ramírez",
				TeamAbbrev:  "BUF",
				Receiving:   espn.ReceivingStats{Receptions: 6, ReceivingYards: 78},
			},
			{
				PlayerID:    "1002",
				DisplayName: "Ollie Gordon",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingYards: 22},
			},
			{
				PlayerID:    "1003",
				DisplayName: "Ollie Gordon II",
				TeamAbbrev:  "MIA",
				Rushing:     espn.RushingStats{RushingYards: 88},
			},
		},
	}

	tests := []struct {
		name string
		leg  grader.LegInput
		want parlay.Result
	}{
		{
			name: "unaccented leg matches accented box score player",
			leg: grader.LegInput{
				Market:     "REC_YDS",
				PlayerName: "Jose Ramirez",
				Team:       "BUF",
				Side:       "OVER",
				Line:       new(65.5),
			},
			want: parlay.Won,
		},
		{
			name: "accented leg matches accented box score player",
			leg: grader.LegInput{
				Market:     "RECEPTIONS",
				PlayerName: "José Ramírez",
				Team:       "BUF",
				Side:       "OVER",
				Line:       new(5.5),
			},
			want: parlay.Won,
		},
		{
			name: "TEAM tag strips suffix and disambiguates team when leg team is empty",
			leg: grader.LegInput{
				Market:     "RUSH_YDS",
				PlayerName: "Ollie Gordon II (MIA)",
				Side:       "OVER",
				Line:       new(50.5),
			},
			want: parlay.Won,
		},
		{
			name: "TEAM tag BUF selects BUF player instead of MIA namesake",
			leg: grader.LegInput{
				Market:     "RUSH_YDS",
				PlayerName: "Ollie Gordon (BUF)",
				Side:       "OVER",
				Line:       new(50.5),
			},
			want: parlay.Lost,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, box))
		})
	}
}

func TestGradeLeg_RushRecYds(t *testing.T) {
	t.Parallel()

	game := finalGame(27)
	box := &espn.BoxScore{
		Completed: true,
		HasStats:  true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "2001",
				DisplayName: "Dual Threat Back",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingAttempts: 14, RushingYards: 55},
				Receiving:   espn.ReceivingStats{Receptions: 5, ReceivingYards: 42},
			},
			{
				PlayerID:    "2002",
				DisplayName: "Negative Rush Wideout",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingAttempts: 1, RushingYards: -7},
				Receiving:   espn.ReceivingStats{Receptions: 2, ReceivingYards: 18},
			},
			{
				PlayerID:    "2003",
				DisplayName: "Quiet Game",
				TeamAbbrev:  "MIA",
			},
		},
	}

	tests := []struct {
		name string
		leg  grader.LegInput
		box  *espn.BoxScore
		want parlay.Result
	}{
		// Dual Threat Back: 55 rush + 42 rec = 97.
		{
			name: "combined yards over wins",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2001", Team: "BUF", Side: "OVER", Line: new(96.5)},
			want: parlay.Won,
		},
		{
			name: "combined yards under wins",
			leg: grader.LegInput{
				Market:   "RUSH_REC_YDS",
				PlayerID: "2001",
				Team:     "BUF",
				Side:     "UNDER",
				Line:     new(97.5),
			},
			want: parlay.Won,
		},
		{
			name: "combined yards integer push",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2001", Team: "BUF", Side: "OVER", Line: new(97.0)},
			want: parlay.Push,
		},
		{
			name: "combined yards lower case market and side",
			leg:  grader.LegInput{Market: "rush_rec_yds", PlayerID: "2001", Team: "BUF", Side: "over", Line: new(96.5)},
			want: parlay.Won,
		},
		// Negative Rush Wideout: -7 rush + 18 rec = 11.
		{
			name: "negative rushing yards still sum with receiving",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2002", Team: "BUF", Side: "OVER", Line: new(10.5)},
			want: parlay.Won,
		},
		{
			name: "negative rushing yards lose a higher over",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2002", Team: "BUF", Side: "OVER", Line: new(11.5)},
			want: parlay.Lost,
		},
		// Zero combined yards.
		{
			name: "zero combined yards under wins",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2003", Team: "MIA", Side: "UNDER", Line: new(0.5)},
			want: parlay.Won,
		},
		{
			name: "zero combined yards over loses",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2003", Team: "MIA", Side: "OVER", Line: new(0.5)},
			want: parlay.Lost,
		},
		{
			name: "zero combined yards against zero line pushes",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2003", Team: "MIA", Side: "OVER", Line: new(0.0)},
			want: parlay.Push,
		},
		// Void / missing grading inputs.
		{
			name: "absent player voids",
			leg: grader.LegInput{
				Market:   "RUSH_REC_YDS",
				PlayerID: "9999999",
				Team:     "BUF",
				Side:     "OVER",
				Line:     new(40.5),
			},
			want: parlay.Void,
		},
		{
			name: "missing line needs grading",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2001", Team: "BUF", Side: "OVER"},
			want: parlay.NeedsGrading,
		},
		{
			name: "invalid side needs grading",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2001", Team: "BUF", Side: "YES", Line: new(96.5)},
			want: parlay.NeedsGrading,
		},
		{
			name: "unpopulated box needs grading",
			leg:  grader.LegInput{Market: "RUSH_REC_YDS", PlayerID: "2001", Team: "BUF", Side: "OVER", Line: new(96.5)},
			box:  &espn.BoxScore{Completed: true, HasStats: false},
			want: parlay.NeedsGrading,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.box != nil {
				assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, tt.box))
				return
			}
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, box))
		})
	}
}

func TestIsPlayerMarket(t *testing.T) {
	t.Parallel()

	playerMarkets := []string{
		"PASS_YDS", "PASS_TDS", "PASS_COMP", "PASS_ATT", "PASS_INT", "PASS_RUSH_YDS",
		"RUSH_YDS", "RUSH_ATT", "LONGEST_RUSH", "RUSH_TDS",
		"REC_YDS", "RECEPTIONS", "TARGETS", "LONGEST_REC", "REC_TDS", "RUSH_REC_YDS",
		"ANYTIME_TD", "KICKER_PTS", "FG_MADE", "XP_MADE",
		"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS",
	}
	for _, m := range playerMarkets {
		assert.True(t, db.IsPlayerMarket(m), m)
	}

	nonPlayerMarkets := []string{"SPREAD", "ML", "TOTAL", "TEAM_TOTAL", "OTHER", ""}
	for _, m := range nonPlayerMarkets {
		assert.False(t, db.IsPlayerMarket(m), m)
	}
}

func TestGradeLeg_MultiTDs(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		Completed: true,
		HasStats:  true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "qb1",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingTDs: 3},
				Rushing:     espn.RushingStats{RushingTDs: 1},
			},
			{
				PlayerID:    "rb1",
				DisplayName: "James Cook",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingTDs: 1},
				Receiving:   espn.ReceivingStats{ReceivingTDs: 1},
			},
			{
				PlayerID:    "wr1",
				DisplayName: "Tyreek Hill",
				TeamAbbrev:  "MIA",
				Receiving:   espn.ReceivingStats{ReceivingTDs: 2},
				OtherTDs:    1,
			},
		},
	}
	game := finalGame(27)

	tests := []struct {
		name string
		leg  grader.LegInput
		want parlay.Result
	}{
		{
			name: "2+ TDs loses when player has 1 rushing TD and 3 passing TDs",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "qb1", Team: "BUF", Side: "YES", Line: new(1.5)},
			want: parlay.Lost,
		},
		{
			name: "2+ TDs wins when player has 1 rushing + 1 receiving TD",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "rb1", Team: "BUF", Side: "YES", Line: new(1.5)},
			want: parlay.Won,
		},
		{
			name: "3+ TDs loses when player has 2 non-passing TDs",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "rb1", Team: "BUF", Side: "YES", Line: new(2.5)},
			want: parlay.Lost,
		},
		{
			name: "3+ TDs wins when player has 2 receiving + 1 return TD",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "wr1", Team: "MIA", Side: "YES", Line: new(2.5)},
			want: parlay.Won,
		},
		{
			name: "2+ TDs side NO wins with 1 non-passing TD and loses with 2",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "qb1", Team: "BUF", Side: "NO", Line: new(1.5)},
			want: parlay.Won,
		},
		{
			name: "2+ TDs side NO loses with 2 non-passing TDs",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "rb1", Team: "BUF", Side: "NO", Line: new(1.5)},
			want: parlay.Lost,
		},
		{
			name: "explicit 0.5 line grades as 1+ TD",
			leg:  grader.LegInput{Market: "ANYTIME_TD", PlayerID: "qb1", Team: "BUF", Side: "YES", Line: new(0.5)},
			want: parlay.Won,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, box))
		})
	}
}

func TestGradeLeg_ExpandedMarkets(t *testing.T) {
	t.Parallel()

	game := finalGame(27)
	box := &espn.BoxScore{
		Completed: true,
		HasStats:  true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "qb1",
				DisplayName: "Joe Burrow",
				TeamAbbrev:  "BUF",
				Passing: espn.PassingStats{
					Completions:     26,
					PassingAttempts: 43,
					PassingYards:    310,
					PassingTDs:      2,
					Interceptions:   1,
				},
				Rushing: espn.RushingStats{
					RushingAttempts: 4,
					RushingYards:    22,
					RushingTDs:      1,
					LongRushing:     14,
				},
			},
			{
				PlayerID:    "wr1",
				DisplayName: "Ja'Marr Chase",
				TeamAbbrev:  "BUF",
				Receiving: espn.ReceivingStats{
					Receptions:     8,
					Targets:        12,
					ReceivingYards: 124,
					ReceivingTDs:   2,
					LongReception:  42,
				},
			},
			{
				PlayerID:    "k1",
				DisplayName: "Tyler Bass",
				TeamAbbrev:  "BUF",
				Kicking:     espn.KickingStats{FieldGoalsMade: 2, ExtraPointsMade: 3, TotalKickingPoints: 9},
			},
			{
				PlayerID:    "def1",
				DisplayName: "Greg Rousseau",
				TeamAbbrev:  "BUF",
				Defense:     espn.DefensiveStats{Sacks: 0.5, SoloTackles: 4, TotalTackles: 7},
			},
			{
				PlayerID:    "def2",
				DisplayName: "Von Miller",
				TeamAbbrev:  "BUF",
				Defense:     espn.DefensiveStats{Sacks: 1.5, SoloTackles: 2, TotalTackles: 3},
			},
		},
	}

	tests := []struct {
		name string
		leg  grader.LegInput
		want parlay.Result
	}{
		{
			name: "PASS_COMP over wins",
			leg:  grader.LegInput{Market: "PASS_COMP", PlayerID: "qb1", Team: "BUF", Side: "OVER", Line: new(25.5)},
			want: parlay.Won,
		},
		{
			name: "PASS_COMP push",
			leg:  grader.LegInput{Market: "PASS_COMP", PlayerID: "qb1", Team: "BUF", Side: "OVER", Line: new(26.0)},
			want: parlay.Push,
		},
		{
			name: "PASS_ATT under wins",
			leg:  grader.LegInput{Market: "PASS_ATT", PlayerID: "qb1", Team: "BUF", Side: "UNDER", Line: new(43.5)},
			want: parlay.Won,
		},
		{
			name: "PASS_INT over wins",
			leg:  grader.LegInput{Market: "PASS_INT", PlayerID: "qb1", Team: "BUF", Side: "OVER", Line: new(0.5)},
			want: parlay.Won,
		},
		{
			name: "PASS_RUSH_YDS sums pass and rush yards",
			leg: grader.LegInput{
				Market:   "PASS_RUSH_YDS",
				PlayerID: "qb1",
				Team:     "BUF",
				Side:     "OVER",
				Line:     new(331.5),
			},
			want: parlay.Won,
		},
		{
			name: "PASS_RUSH_YDS push",
			leg: grader.LegInput{
				Market:   "PASS_RUSH_YDS",
				PlayerID: "qb1",
				Team:     "BUF",
				Side:     "UNDER",
				Line:     new(332.0),
			},
			want: parlay.Push,
		},
		{
			name: "LONGEST_RUSH over wins",
			leg:  grader.LegInput{Market: "LONGEST_RUSH", PlayerID: "qb1", Team: "BUF", Side: "OVER", Line: new(13.5)},
			want: parlay.Won,
		},
		{
			name: "RUSH_TDS over wins",
			leg:  grader.LegInput{Market: "RUSH_TDS", PlayerID: "qb1", Team: "BUF", Side: "OVER", Line: new(0.5)},
			want: parlay.Won,
		},
		{
			name: "TARGETS over wins",
			leg:  grader.LegInput{Market: "TARGETS", PlayerID: "wr1", Team: "BUF", Side: "OVER", Line: new(11.5)},
			want: parlay.Won,
		},
		{
			name: "LONGEST_REC under loses",
			leg:  grader.LegInput{Market: "LONGEST_REC", PlayerID: "wr1", Team: "BUF", Side: "UNDER", Line: new(41.5)},
			want: parlay.Lost,
		},
		{
			name: "REC_TDS over wins",
			leg:  grader.LegInput{Market: "REC_TDS", PlayerID: "wr1", Team: "BUF", Side: "OVER", Line: new(1.5)},
			want: parlay.Won,
		},
		{
			name: "FG_MADE over wins",
			leg:  grader.LegInput{Market: "FG_MADE", PlayerID: "k1", Team: "BUF", Side: "OVER", Line: new(1.5)},
			want: parlay.Won,
		},
		{
			name: "XP_MADE push",
			leg:  grader.LegInput{Market: "XP_MADE", PlayerID: "k1", Team: "BUF", Side: "OVER", Line: new(3.0)},
			want: parlay.Push,
		},
		{
			name: "SACKS half sack vs 0.5 line pushes",
			leg:  grader.LegInput{Market: "SACKS", PlayerID: "def1", Team: "BUF", Side: "OVER", Line: new(0.5)},
			want: parlay.Push,
		},
		{
			name: "SACKS half sack vs 0.25 line wins over",
			leg:  grader.LegInput{Market: "SACKS", PlayerID: "def1", Team: "BUF", Side: "OVER", Line: new(0.25)},
			want: parlay.Won,
		},
		{
			name: "SACKS half sack vs 1.5 line loses over",
			leg:  grader.LegInput{Market: "SACKS", PlayerID: "def1", Team: "BUF", Side: "OVER", Line: new(1.5)},
			want: parlay.Lost,
		},
		{
			name: "SACKS 1.5 sacks vs 1.25 wins over",
			leg:  grader.LegInput{Market: "SACKS", PlayerID: "def2", Team: "BUF", Side: "OVER", Line: new(1.25)},
			want: parlay.Won,
		},
		{
			name: "SOLO_TACKLES over wins",
			leg:  grader.LegInput{Market: "SOLO_TACKLES", PlayerID: "def1", Team: "BUF", Side: "OVER", Line: new(3.5)},
			want: parlay.Won,
		},
		{
			name: "TACKLES_ASSISTS over wins",
			leg: grader.LegInput{
				Market:   "TACKLES_ASSISTS",
				PlayerID: "def1",
				Team:     "BUF",
				Side:     "OVER",
				Line:     new(6.5),
			},
			want: parlay.Won,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grader.GradeLeg(tt.leg, game, box))
		})
	}
}
