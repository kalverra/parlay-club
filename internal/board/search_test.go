package board_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestSuggestEmptyQuery(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	res := board.Suggest(board.SuggestInput{
		Query:  "   ",
		Games:  []db.Game{game("g1", now.Add(time.Hour))},
		Roster: []db.RosterPlayer{{AthleteID: "p1", FullName: "Patrick Mahomes", Team: "KC", Position: "QB"}},
		Now:    now,
	})
	assert.Empty(t, res.Players)
	assert.Empty(t, res.Games)
}

func TestSuggestOffensivePlayerRankingTiers(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	kcLogo := "https://a.espncdn.com/kc.png"
	bufLogo := "https://a.espncdn.com/buf.png"
	miaLogo := "https://a.espncdn.com/mia.png"
	nyjLogo := "https://a.espncdn.com/nyj.png"

	games := []db.Game{
		{
			ID:       "g_loaded",
			AwayTeam: "MIA",
			HomeTeam: "BUF",
			AwayName: "Miami Dolphins",
			HomeName: "Buffalo Bills",
			AwayLogo: &miaLogo,
			HomeLogo: &bufLogo,
			Kickoff:  now.Add(2 * time.Hour),
			Status:   db.GameScheduled,
		},
		{
			ID:       "g_unloaded",
			AwayTeam: "NYJ",
			HomeTeam: "KC",
			AwayName: "New York Jets",
			HomeName: "Kansas City Chiefs",
			AwayLogo: &nyjLogo,
			HomeLogo: &kcLogo,
			Kickoff:  now.Add(3 * time.Hour),
			Status:   db.GameScheduled,
		},
	}

	roster := []db.RosterPlayer{
		// Tier 4: defensive player on loaded game, even with a full-prefix match.
		{AthleteID: "def_1", FullName: "Alex Defender", Team: "BUF", Position: "LB"},
		// Tier 3: offensive player on loaded game, zero props of his own.
		{AthleteID: "off_zero", FullName: "Alex ZeroProps", Team: "BUF", Position: "WR"},
		// Tier 2: offensive player on unloaded game (no props loaded for g_unloaded).
		{AthleteID: "off_unloaded", FullName: "Alex Unloaded", Team: "KC", Position: "RB"},
		// Tier 1: offensive player on loaded game with active paired lines.
		{
			AthleteID:   "off_active",
			FullName:    "Alex Active",
			Team:        "MIA",
			Position:    "QB",
			HeadshotURL: "https://a.espncdn.com/alex.png",
		},
	}

	// Only g_loaded has props (Over + Under for Alex Active on PASS_YDS -> 1 line group).
	rows := []board.Row{
		{
			GameID:     "g_loaded",
			Market:     "PASS_YDS",
			Team:       "MIA",
			PlayerID:   "off_active",
			PlayerName: "Alex Active",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(250.5),
			Odds:       -110,
			Category:   board.CategoryPassing,
		},
		{
			GameID:     "g_loaded",
			Market:     "PASS_YDS",
			Team:       "MIA",
			PlayerID:   "off_active",
			PlayerName: "Alex Active",
			Position:   "QB",
			Side:       "UNDER",
			Line:       new(250.5),
			Odds:       -110,
			Category:   board.CategoryPassing,
		},
	}

	res := board.Suggest(board.SuggestInput{
		Query:  "Alex",
		Games:  games,
		Rows:   rows,
		Roster: roster,
		Now:    now,
	})

	require.Len(t, res.Players, 4)
	assert.Equal(t, []string{"off_active", "off_unloaded", "off_zero", "def_1"}, []string{
		res.Players[0].PlayerID,
		res.Players[1].PlayerID,
		res.Players[2].PlayerID,
		res.Players[3].PlayerID,
	})

	active := res.Players[0]
	assert.Equal(t, "Alex Active", active.Name)
	assert.Equal(t, "QB", active.Position)
	assert.Equal(t, "MIA", active.Team)
	assert.Equal(t, miaLogo, active.TeamLogo)
	assert.Equal(t, "https://a.espncdn.com/alex.png", active.HeadshotURL)
	assert.Equal(t, "AA", active.Initials)
	assert.Equal(t, "g_loaded", active.GameID)
	assert.Equal(t, "MIA @ BUF", active.Matchup)
	assert.Equal(t, 1, active.LineCount)
	assert.True(t, active.GameHasProps)

	assert.False(t, res.Players[1].GameHasProps)
	assert.Equal(t, 0, res.Players[1].LineCount)
	assert.True(t, res.Players[2].GameHasProps)
	assert.Equal(t, 0, res.Players[2].LineCount)
}

func TestSuggestTieBreakers(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := []db.Game{game("g1", now.Add(time.Hour))}

	roster := []db.RosterPlayer{
		// Substring match, 1 line
		{AthleteID: "p_sub", FullName: "Bramwell", Team: "BUF", Position: "QB"},
		// Alias prefix match, 1 line
		{AthleteID: "p_alias", FullName: "Greg Other", Team: "BUF", Position: "QB"},
		// Word prefix match, 1 line
		{AthleteID: "p_word", FullName: "Chris Ram", Team: "BUF", Position: "QB"},
		// Full prefix match, 1 line, RB
		{AthleteID: "p_full_rb", FullName: "Ram Alpha", Team: "BUF", Position: "RB"},
		// Full prefix match, 1 line, QB (beats RB on position priority)
		{AthleteID: "p_full_qb", FullName: "Ram Beta", Team: "BUF", Position: "QB"},
		// Full prefix match, 2 lines, WR (beats 1-line QB on higher LineCount)
		{AthleteID: "p_full_2lines", FullName: "Ram TwoLines", Team: "BUF", Position: "WR"},
	}

	rows := []board.Row{
		{
			GameID:     "g1",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "p_sub",
			PlayerName: "Bramwell",
			Category:   board.CategoryPassing,
		},
		{
			GameID:     "g1",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "p_alias",
			PlayerName: "Greg Other",
			Category:   board.CategoryPassing,
		},
		{
			GameID:     "g1",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "p_word",
			PlayerName: "Chris Ram",
			Category:   board.CategoryPassing,
		},
		{
			GameID:     "g1",
			Market:     "RUSH_YDS",
			Team:       "BUF",
			PlayerID:   "p_full_rb",
			PlayerName: "Ram Alpha",
			Category:   board.CategoryRushing,
		},
		{
			GameID:     "g1",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "p_full_qb",
			PlayerName: "Ram Beta",
			Category:   board.CategoryPassing,
		},
		{
			GameID:     "g1",
			Market:     "REC_YDS",
			Team:       "BUF",
			PlayerID:   "p_full_2lines",
			PlayerName: "Ram TwoLines",
			Category:   board.CategoryReceiving,
		},
		{
			GameID:     "g1",
			Market:     "REC_TD",
			Team:       "BUF",
			PlayerID:   "p_full_2lines",
			PlayerName: "Ram TwoLines",
			Category:   board.CategoryTDs,
		},
	}

	res := board.Suggest(board.SuggestInput{
		Query:  "ram",
		Games:  games,
		Rows:   rows,
		Roster: roster,
		Aliases: map[string][]string{
			"p_alias": {"rambo other"},
		},
		Now: now,
	})

	require.Len(t, res.Players, 6)
	assert.Equal(t, []string{
		"p_full_2lines",
		"p_full_qb",
		"p_full_rb",
		"p_word",
		"p_alias",
		"p_sub",
	}, []string{
		res.Players[0].PlayerID,
		res.Players[1].PlayerID,
		res.Players[2].PlayerID,
		res.Players[3].PlayerID,
		res.Players[4].PlayerID,
		res.Players[5].PlayerID,
	})
}

func TestSuggestAliasResolution(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := []db.Game{
		{
			ID:       "g_ten",
			AwayTeam: "TEN",
			HomeTeam: "IND",
			AwayName: "Tennessee Titans",
			HomeName: "Indianapolis Colts",
			Kickoff:  now.Add(2 * time.Hour),
			Status:   db.GameScheduled,
		},
	}
	roster := []db.RosterPlayer{
		{AthleteID: "chig_id", FullName: "Chig Okonkwo", Team: "TEN", Position: "TE"},
	}

	res := board.Suggest(board.SuggestInput{
		Query:  "Chigoziem",
		Games:  games,
		Roster: roster,
		Aliases: map[string][]string{
			"chig_id": {"chigoziem okonkwo"},
		},
		Now: now,
	})

	require.Len(t, res.Players, 1)
	assert.Equal(t, "chig_id", res.Players[0].PlayerID)
	assert.Equal(t, "Chig Okonkwo", res.Players[0].Name)
	assert.Equal(t, "CO", res.Players[0].Initials)
	assert.Empty(t, res.Games)
}

func TestSuggestTeamQuerySurfacesGameNotRoster(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	venue := "GEHA Field at Arrowhead Stadium"
	games := []db.Game{
		{
			ID:        "g_kc",
			AwayTeam:  "LV",
			HomeTeam:  "KC",
			AwayName:  "Las Vegas Raiders",
			HomeName:  "Kansas City Chiefs",
			VenueName: &venue,
			Kickoff:   now.Add(2 * time.Hour),
			Status:    db.GameScheduled,
		},
	}
	roster := []db.RosterPlayer{
		{AthleteID: "kc_qb", FullName: "Patrick Mahomes", Team: "KC", Position: "QB"},
		{AthleteID: "kc_te", FullName: "Travis Kelce", Team: "KC", Position: "TE"},
	}

	for _, q := range []string{"KC", "Chiefs", "Arrowhead"} {
		res := board.Suggest(board.SuggestInput{
			Query:  q,
			Games:  games,
			Roster: roster,
			Now:    now,
		})
		assert.Empty(t, res.Players, "query %q should not match roster by team", q)
		require.Len(t, res.Games, 1, "query %q should match game", q)
		assert.Equal(t, "g_kc", res.Games[0].GameID)
		assert.Equal(t, "LV @ KC", res.Games[0].Matchup)
	}
}

func TestSuggestExcludesKickedOffAndFinalGames(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 13, 0)
	games := []db.Game{
		{
			ID:       "g_started",
			AwayTeam: "MIA",
			HomeTeam: "BUF",
			Kickoff:  now.Add(-time.Minute),
			Status:   db.GameLive,
		},
		{
			ID:       "g_final",
			AwayTeam: "NYJ",
			HomeTeam: "NE",
			Kickoff:  now.Add(time.Hour),
			Status:   db.GameFinal,
		},
		{
			ID:       "g_upcoming",
			AwayTeam: "CIN",
			HomeTeam: "BAL",
			Kickoff:  now.Add(time.Hour),
			Status:   db.GameScheduled,
		},
	}
	roster := []db.RosterPlayer{
		{AthleteID: "p_started", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "p_final", FullName: "Josh Final", Team: "NE", Position: "QB"},
		{AthleteID: "p_upcoming", FullName: "Josh Upcoming", Team: "BAL", Position: "RB"},
	}

	res := board.Suggest(board.SuggestInput{
		Query:  "Josh",
		Games:  games,
		Roster: roster,
		Now:    now,
	})
	require.Len(t, res.Players, 1)
	assert.Equal(t, "p_upcoming", res.Players[0].PlayerID)

	neRes := board.Suggest(board.SuggestInput{
		Query: "NE",
		Games: games,
		Now:   now,
	})
	assert.Empty(t, neRes.Games)

	bufRes := board.Suggest(board.SuggestInput{
		Query: "BUF",
		Games: games,
		Now:   now,
	})
	assert.Empty(t, bufRes.Games)

	balRes := board.Suggest(board.SuggestInput{
		Query: "BAL",
		Games: games,
		Now:   now,
	})
	require.Len(t, balRes.Games, 1)
	assert.Equal(t, "g_upcoming", balRes.Games[0].GameID)
}

func TestSuggestRespectsDefaultAndCustomLimits(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := make([]db.Game, 5)
	for i := range games {
		games[i] = db.Game{
			ID:       fmt.Sprintf("g%d", i),
			AwayTeam: "AAA",
			HomeTeam: "BBB",
			AwayName: "Alpha Team",
			HomeName: "Beta Team",
			Kickoff:  now.Add(time.Duration(i+1) * time.Hour),
			Status:   db.GameScheduled,
		}
	}

	roster := make([]db.RosterPlayer, 12)
	for i := range roster {
		roster[i] = db.RosterPlayer{
			AthleteID: fmt.Sprintf("p%02d", i),
			FullName:  fmt.Sprintf("Alpha Player %02d", i),
			Team:      "AAA",
			Position:  "WR",
		}
	}

	defaultRes := board.Suggest(board.SuggestInput{
		Query:  "Alpha",
		Games:  games,
		Roster: roster,
		Now:    now,
	})
	assert.Len(t, defaultRes.Players, 8)
	assert.Len(t, defaultRes.Games, 3)

	customRes := board.Suggest(board.SuggestInput{
		Query:      "Alpha",
		Games:      games,
		Roster:     roster,
		Now:        now,
		MaxPlayers: 2,
		MaxGames:   1,
	})
	assert.Len(t, customRes.Players, 2)
	assert.Len(t, customRes.Games, 1)
}

func TestSuggestFallbackNameTeamLineCount(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := []db.Game{game("g1", now.Add(time.Hour))}
	roster := []db.RosterPlayer{
		{AthleteID: "p_no_id_row", FullName: "James Cook", Team: "BUF", Position: "RB"},
		{AthleteID: "p_other", FullName: "James Other", Team: "BUF", Position: "WR"},
	}
	rows := []board.Row{
		{
			GameID:     "g1",
			Market:     "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Category:   board.CategoryRushing,
		},
	}

	res := board.Suggest(board.SuggestInput{
		Query:  "James",
		Games:  games,
		Rows:   rows,
		Roster: roster,
		Now:    now,
	})
	require.Len(t, res.Players, 2)
	assert.Equal(t, "p_no_id_row", res.Players[0].PlayerID)
	assert.Equal(t, 1, res.Players[0].LineCount)
	assert.Equal(t, "p_other", res.Players[1].PlayerID)
	assert.Equal(t, 0, res.Players[1].LineCount)
}
