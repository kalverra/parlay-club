package pickem_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
)

func TestWeekLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		week db.Week
		want string
	}{
		{name: "preseason", week: db.Week{SeasonType: 1, WeekNum: 2}, want: "Preseason Week 2"},
		{name: "regular season", week: db.Week{SeasonType: 2, WeekNum: 9}, want: "Week 9"},
		{name: "wild card", week: db.Week{SeasonType: 3, WeekNum: 1}, want: "Wild Card"},
		{name: "divisional", week: db.Week{SeasonType: 3, WeekNum: 2}, want: "Divisional"},
		{name: "conference", week: db.Week{SeasonType: 3, WeekNum: 3}, want: "Conference"},
		{name: "super bowl 4", week: db.Week{SeasonType: 3, WeekNum: 4}, want: "Super Bowl"},
		{name: "super bowl 5", week: db.Week{SeasonType: 3, WeekNum: 5}, want: "Super Bowl"},
		{name: "postseason fallback", week: db.Week{SeasonType: 3, WeekNum: 6}, want: "Postseason Week 6"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, pickem.WeekLabel(tc.week))
		})
	}
}

func TestBuildRecord_EmptyAndFiltering(t *testing.T) {
	t.Parallel()

	week1 := db.Week{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 1}
	oldWeek := db.Week{ID: 99, Season: 2025, SeasonType: 2, WeekNum: 1}

	tests := []struct {
		name   string
		season int
		picks  []db.SeasonPickEmPick
	}{
		{
			name:   "no picks",
			season: 2026,
			picks:  nil,
		},
		{
			name:   "only pending picks",
			season: 2026,
			picks: []db.SeasonPickEmPick{
				{
					Week: week1,
					Pick: db.PickEmPick{ID: 1, UserID: 1, GameID: "g1", Result: parlay.Pending},
				},
			},
		},
		{
			name:   "only other season picks",
			season: 2026,
			picks: []db.SeasonPickEmPick{
				{
					Week: oldWeek,
					Pick: db.PickEmPick{ID: 1, UserID: 1, GameID: "g1", Result: parlay.Won},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := pickem.BuildRecord(tc.season, tc.picks, nil, nil)
			assert.Equal(t, tc.season, rec.Season)
			assert.Equal(t, 0, rec.GroupTotals.TotalPicks)
			assert.Nil(t, rec.GroupTotals.WinPct)
			assert.Empty(t, rec.Leaderboard)
			assert.Empty(t, rec.WeeklyRows)
			assert.Empty(t, rec.MemberHistory)
		})
	}
}

func TestBuildRecord_LeaderboardQualificationAndStreaks(t *testing.T) {
	t.Parallel()

	w1 := db.Week{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 1}
	w2 := db.Week{ID: 2, Season: 2026, SeasonType: 2, WeekNum: 2}
	t0 := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)

	games := []db.Game{
		{ID: "g1", WeekID: 1, Kickoff: t0},
		{ID: "g2", WeekID: 1, Kickoff: t0.Add(time.Hour)},
		{ID: "g3", WeekID: 1, Kickoff: t0.Add(2 * time.Hour)},
		{ID: "g4", WeekID: 2, Kickoff: t0.Add(7 * 24 * time.Hour)},
		{ID: "g5", WeekID: 2, Kickoff: t0.Add(7*24*time.Hour + time.Hour)},
		{ID: "g6", WeekID: 2, Kickoff: t0.Add(7*24*time.Hour + 2*time.Hour)},
		{ID: "g7", WeekID: 2, Kickoff: t0.Add(7*24*time.Hour + 3*time.Hour)},
	}
	members := []pickem.Member{
		{ID: 1, Name: "Alice", AvatarColor: "#111111"},
		{ID: 2, Name: "Bob", AvatarColor: "#222222"},
		{ID: 3, Name: "Cara", AvatarColor: "#333333"},
	}

	makePick := func(id, userID int64, week db.Week, gameID, team string, res parlay.Result) db.SeasonPickEmPick {
		return db.SeasonPickEmPick{
			Week: week,
			Pick: db.PickEmPick{
				ID:         id,
				GroupID:    1,
				WeekID:     week.ID,
				GameID:     gameID,
				UserID:     userID,
				PickedTeam: team,
				Result:     res,
			},
		}
	}

	// Alice: W-W-L-PUSH-W-W-L (4-2-1, 6 decided -> 66.7%, longest win 2, longest loss 1, current loss 1).
	// Bob:   L-L-W-W-W-W      (4-2-0, 6 decided -> 66.7%, longest win 4, longest loss 2, current win 4).
	// Cara:  W-W-W-W          (4-0-0, 4 decided -> unqualified, ranked below Alice & Bob).
	picks := []db.SeasonPickEmPick{
		// Deliberately out of order to verify chronological sorting.
		makePick(10, 1, w2, "g7", "BUF", parlay.Lost),
		makePick(1, 1, w1, "g1", "KC", parlay.Won),
		makePick(2, 1, w1, "g2", "SF", parlay.Won),
		makePick(3, 1, w1, "g3", "DAL", parlay.Lost),
		makePick(4, 1, w2, "g4", "PHI", parlay.Push),
		makePick(5, 1, w2, "g5", "DET", parlay.Won),
		makePick(6, 1, w2, "g6", "BAL", parlay.Won),
		makePick(7, 1, w2, "g7", "MIA", parlay.Pending), // ignored

		makePick(20, 2, w1, "g1", "KC", parlay.Lost),
		makePick(21, 2, w1, "g2", "SF", parlay.Lost),
		makePick(22, 2, w1, "g3", "DAL", parlay.Won),
		makePick(23, 2, w2, "g4", "PHI", parlay.Won),
		makePick(24, 2, w2, "g5", "DET", parlay.Won),
		makePick(25, 2, w2, "g6", "BAL", parlay.Won),

		makePick(30, 3, w1, "g1", "KC", parlay.Won),
		makePick(31, 3, w1, "g2", "SF", parlay.Won),
		makePick(32, 3, w2, "g4", "PHI", parlay.Won),
		makePick(33, 3, w2, "g5", "DET", parlay.Won),
	}

	rec := pickem.BuildRecord(2026, picks, games, members)

	assert.Equal(t, 2026, rec.Season)
	assert.Equal(t, 17, rec.GroupTotals.TotalPicks)
	assert.Equal(t, 12, rec.GroupTotals.Wins)
	assert.Equal(t, 4, rec.GroupTotals.Losses)
	assert.Equal(t, 1, rec.GroupTotals.Pushes)
	assert.Equal(t, 16, rec.GroupTotals.Decided)
	require.NotNil(t, rec.GroupTotals.WinPct)
	assert.InDelta(t, 75.0, *rec.GroupTotals.WinPct, 0.01)

	require.Len(t, rec.Leaderboard, 3)

	// Alice and Bob tie at 66.7%, 4 wins, 6 decided; tiebreak is alphabetical name.
	alice := rec.Leaderboard[0]
	assert.Equal(t, "Alice", alice.Name)
	assert.Equal(t, 7, alice.TotalPicks)
	assert.Equal(t, 4, alice.Wins)
	assert.Equal(t, 2, alice.Losses)
	assert.Equal(t, 1, alice.Pushes)
	assert.Equal(t, 6, alice.Decided)
	assert.Equal(t, 2, alice.WeeksPlayed)
	require.NotNil(t, alice.WinPct)
	assert.InDelta(t, 66.67, *alice.WinPct, 0.01)
	assert.Equal(t, 2, alice.LongestWin)
	assert.Equal(t, 1, alice.LongestLoss)
	assert.Equal(t, 0, alice.CurrentWinStreak)
	assert.Equal(t, 1, alice.CurrentLossStreak)
	assert.Equal(t, -1, alice.CurrentStreak)

	bob := rec.Leaderboard[1]
	assert.Equal(t, "Bob", bob.Name)
	assert.Equal(t, 4, bob.LongestWin)
	assert.Equal(t, 2, bob.LongestLoss)
	assert.Equal(t, 4, bob.CurrentWinStreak)
	assert.Equal(t, 0, bob.CurrentLossStreak)
	assert.Equal(t, 4, bob.CurrentStreak)

	cara := rec.Leaderboard[2]
	assert.Equal(t, "Cara", cara.Name)
	assert.Nil(t, cara.WinPct, "fewer than MinDecidedPicks stays unqualified")
	assert.Equal(t, 4, cara.Wins)
	assert.Equal(t, 0, cara.Losses)
	assert.Equal(t, 4, cara.CurrentStreak)
}

func TestBuildRecord_PushResetsStreak(t *testing.T) {
	t.Parallel()

	w1 := db.Week{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 1}
	t0 := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)
	games := []db.Game{
		{ID: "g1", WeekID: 1, Kickoff: t0},
		{ID: "g2", WeekID: 1, Kickoff: t0.Add(time.Hour)},
		{ID: "g3", WeekID: 1, Kickoff: t0.Add(2 * time.Hour)},
	}
	picks := []db.SeasonPickEmPick{
		{Week: w1, Pick: db.PickEmPick{ID: 1, UserID: 1, GameID: "g1", Result: parlay.Won}},
		{Week: w1, Pick: db.PickEmPick{ID: 2, UserID: 1, GameID: "g2", Result: parlay.Won}},
		{Week: w1, Pick: db.PickEmPick{ID: 3, UserID: 1, GameID: "g3", Result: parlay.Push}},
	}

	rec := pickem.BuildRecord(2026, picks, games, []pickem.Member{{ID: 1, Name: "Sam"}})
	require.Len(t, rec.Leaderboard, 1)
	row := rec.Leaderboard[0]
	assert.Equal(t, 2, row.LongestWin)
	assert.Equal(t, 0, row.CurrentWinStreak)
	assert.Equal(t, 0, row.CurrentLossStreak)
	assert.Equal(t, 0, row.CurrentStreak)
}

func TestBuildRecord_WeeklyRowsAndMemberHistory(t *testing.T) {
	t.Parallel()

	w1 := db.Week{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 1}
	w2 := db.Week{ID: 2, Season: 2026, SeasonType: 2, WeekNum: 2}
	t1 := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 9, 20, 17, 0, 0, 0, time.UTC)

	homeScore := 24
	awayScore := 17
	games := []db.Game{
		{
			ID:        "g1",
			WeekID:    1,
			Kickoff:   t1,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			HomeScore: &homeScore,
			AwayScore: &awayScore,
		},
		{ID: "g2", WeekID: 2, Kickoff: t2, HomeTeam: "KC", AwayTeam: "CIN"},
		{ID: "g3", WeekID: 2, Kickoff: t2.Add(3 * time.Hour), HomeTeam: "SF", AwayTeam: "LAR"},
	}

	picks := []db.SeasonPickEmPick{
		// Week 1: both lose (0 wins -> no top picker).
		{Week: w1, Pick: db.PickEmPick{ID: 1, UserID: 1, GameID: "g1", PickedTeam: "MIA", Result: parlay.Lost}},
		// Unknown member fallback.
		{Week: w1, Pick: db.PickEmPick{ID: 2, UserID: 99, GameID: "g1", PickedTeam: "MIA", Result: parlay.Lost}},
		// Week 2: Alice 1-1, Member 99 1-1 (tie for top picker).
		{Week: w2, Pick: db.PickEmPick{ID: 3, UserID: 1, GameID: "g3", PickedTeam: "SF", Result: parlay.Won}},
		{Week: w2, Pick: db.PickEmPick{ID: 4, UserID: 1, GameID: "g2", PickedTeam: "CIN", Result: parlay.Lost}},
		{Week: w2, Pick: db.PickEmPick{ID: 5, UserID: 99, GameID: "g2", PickedTeam: "KC", Result: parlay.Won}},
		{Week: w2, Pick: db.PickEmPick{ID: 6, UserID: 99, GameID: "g3", PickedTeam: "LAR", Result: parlay.Lost}},
		// Week 2 pick with missing game row.
		{Week: w2, Pick: db.PickEmPick{ID: 7, UserID: 1, GameID: "missing", PickedTeam: "GB", Result: parlay.Push}},
	}

	rec := pickem.BuildRecord(2026, picks, games, []pickem.Member{{ID: 1, Name: "Alice"}})

	// WeeklyRows are newest week first.
	require.Len(t, rec.WeeklyRows, 2)
	assert.Equal(t, "Week 2", rec.WeeklyRows[0].Label)
	assert.Equal(t, []string{"Alice", "Member 99"}, rec.WeeklyRows[0].TopPickers)
	assert.True(t, rec.WeeklyRows[0].Members[0].TopPicker)
	assert.True(t, rec.WeeklyRows[0].Members[1].TopPicker)

	assert.Equal(t, "Week 1", rec.WeeklyRows[1].Label)
	assert.Empty(t, rec.WeeklyRows[1].TopPickers, "0-win week has no top picker")
	assert.False(t, rec.WeeklyRows[1].Members[0].TopPicker)

	// MemberHistory is grouped newest week first, picks ordered by kickoff then game ID.
	aliceHist := rec.MemberHistory[1]
	require.Len(t, aliceHist, 2)
	assert.Equal(t, "Week 2", aliceHist[0].Label)
	assert.Equal(t, 1, aliceHist[0].Totals.Wins)
	assert.Equal(t, 1, aliceHist[0].Totals.Losses)
	assert.Equal(t, 1, aliceHist[0].Totals.Pushes)
	require.Len(t, aliceHist[0].Picks, 3)
	assert.Equal(t, "g2", aliceHist[0].Picks[0].Pick.GameID)
	assert.True(t, aliceHist[0].Picks[0].HasGame)
	assert.Equal(t, "g3", aliceHist[0].Picks[1].Pick.GameID)
	assert.Equal(t, "missing", aliceHist[0].Picks[2].Pick.GameID)
	assert.False(t, aliceHist[0].Picks[2].HasGame)

	assert.Equal(t, "Week 1", aliceHist[1].Label)
	require.Len(t, aliceHist[1].Picks, 1)
	assert.Equal(t, "BUF", aliceHist[1].Picks[0].Game.HomeTeam)
	assert.Equal(t, parlay.Lost, aliceHist[1].Picks[0].Result)
}
