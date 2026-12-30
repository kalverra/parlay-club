package board_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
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

func TestSearchEmptyQueryReturnsUpcomingGamesByKickoff(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := []db.Game{
		{ID: "g6", AwayTeam: "AAA", HomeTeam: "BBB", Kickoff: now.Add(6 * time.Hour), Status: db.GameScheduled},
		{ID: "g3", AwayTeam: "CCC", HomeTeam: "DDD", Kickoff: now.Add(3 * time.Hour), Status: db.GameScheduled},
		{ID: "g1", AwayTeam: "EEE", HomeTeam: "FFF", Kickoff: now.Add(time.Hour), Status: db.GameScheduled},
		{ID: "g_started", AwayTeam: "GGG", HomeTeam: "HHH", Kickoff: now.Add(-time.Minute), Status: db.GameLive},
		{ID: "g_final", AwayTeam: "III", HomeTeam: "JJJ", Kickoff: now.Add(2 * time.Hour), Status: db.GameFinal},
		{ID: "g5", AwayTeam: "KKK", HomeTeam: "LLL", Kickoff: now.Add(5 * time.Hour), Status: db.GameScheduled},
		{ID: "g2", AwayTeam: "MMM", HomeTeam: "NNN", Kickoff: now.Add(2 * time.Hour), Status: db.GameScheduled},
		{ID: "g4", AwayTeam: "OOO", HomeTeam: "PPP", Kickoff: now.Add(4 * time.Hour), Status: db.GameScheduled},
	}

	res := board.Search(board.SearchInput{Query: "   ", Games: games, Now: now})
	require.Len(t, res.Games, 5)
	assert.Equal(t, []string{"g1", "g2", "g3", "g4", "g5"}, []string{
		res.Games[0].GameID,
		res.Games[1].GameID,
		res.Games[2].GameID,
		res.Games[3].GameID,
		res.Games[4].GameID,
	})
	assert.Empty(t, res.Players)
	assert.Empty(t, res.Lines)

	custom := board.Search(board.SearchInput{
		Query:         "",
		Games:         games,
		Now:           now,
		MaxQuickGames: 2,
	})
	require.Len(t, custom.Games, 2)
	assert.Equal(t, []string{"g1", "g2"}, []string{custom.Games[0].GameID, custom.Games[1].GameID})
}

func TestSearchPlayersUseOffensiveTiersAliasesAndLimits(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	game := db.Game{
		ID:       "g_buf_kc",
		AwayTeam: "BUF",
		HomeTeam: "KC",
		AwayName: "Buffalo Bills",
		HomeName: "Kansas City Chiefs",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	roster := []db.RosterPlayer{
		{AthleteID: "chig_id", FullName: "Chig Okonkwo", Team: "BUF", Position: "TE"},
	}
	res := board.Search(board.SearchInput{
		Query:  "Chigoziem",
		Games:  []db.Game{game},
		Roster: roster,
		Aliases: map[string][]string{
			"chig_id": {"chigoziem okonkwo"},
		},
		Now: now,
	})
	require.Len(t, res.Players, 1)
	assert.Equal(t, "chig_id", res.Players[0].PlayerID)

	manyPlayers := make([]db.RosterPlayer, 8)
	for i := range manyPlayers {
		manyPlayers[i] = db.RosterPlayer{
			AthleteID: fmt.Sprintf("p%02d", i),
			FullName:  fmt.Sprintf("Alpha Player %02d", i),
			Team:      "AAA",
			Position:  "WR",
		}
	}
	manyGames := make([]db.Game, 6)
	for i := range manyGames {
		manyGames[i] = db.Game{
			ID:       fmt.Sprintf("g%d", i),
			AwayTeam: "AAA",
			HomeTeam: "BBB",
			AwayName: "Alpha Team",
			HomeName: "Beta Team",
			Kickoff:  now.Add(time.Duration(i+1) * time.Hour),
			Status:   db.GameScheduled,
		}
	}
	limited := board.Search(board.SearchInput{
		Query:  "Alpha",
		Games:  manyGames,
		Roster: manyPlayers,
		Now:    now,
	})
	assert.Len(t, limited.Players, 6)
	assert.Len(t, limited.Games, 4)
}

func TestSearchGamesMatchTeamNamesAndVenue(t *testing.T) {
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
	for _, query := range []string{"KC", "Chiefs", "Arrowhead"} {
		res := board.Search(board.SearchInput{
			Query: query,
			Games: games,
			Now:   now,
		})
		require.Len(t, res.Games, 1, "query %q", query)
		assert.Equal(t, "g_kc", res.Games[0].GameID)
	}
}

func TestSearchLinesMatchMultiTokenQueries(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	started := now.Add(-time.Minute)
	games := []db.Game{
		{
			ID:       "g_buf_kc",
			AwayTeam: "BUF",
			HomeTeam: "KC",
			AwayName: "Buffalo Bills",
			HomeName: "Kansas City Chiefs",
			Kickoff:  now.Add(2 * time.Hour),
			Status:   db.GameScheduled,
		},
		{
			ID:       "g_started",
			AwayTeam: "MIA",
			HomeTeam: "NYJ",
			AwayName: "Miami Dolphins",
			HomeName: "New York Jets",
			Kickoff:  started,
			Status:   db.GameLive,
		},
	}
	kickoff := now.Add(2 * time.Hour)
	rows := []board.Row{
		{
			GameID:     "g_buf_kc",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "josh_allen",
			PlayerName: "Josh Allen",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(250.5),
			Odds:       -110,
			Kickoff:    kickoff,
			Text:       "Josh Allen Over 250.5 Pass Yds",
			Picked:     99,
		},
		{
			GameID:     "g_buf_kc",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "josh_allen",
			PlayerName: "Josh Allen",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(300.5),
			Odds:       150,
			IsAlt:      true,
			Kickoff:    kickoff,
			Text:       "Josh Allen Over 300.5 Pass Yds",
		},
		{
			GameID:     "g_buf_kc",
			Market:     "REC_YDS",
			Team:       "KC",
			PlayerID:   "travis_kelce",
			PlayerName: "Travis Kelce",
			Position:   "TE",
			Side:       "OVER",
			Line:       new(65.5),
			Odds:       -115,
			Kickoff:    kickoff,
			Text:       "Travis Kelce Over 65.5 Rec Yds",
		},
		{
			GameID:   "g_buf_kc",
			Market:   "SPREAD",
			Team:     "BUF",
			Side:     "AWAY",
			Line:     new(3.0),
			Odds:     -110,
			Kickoff:  kickoff,
			Text:     "BUF +3",
			Category: board.CategoryLines,
		},
		{
			GameID:   "g_buf_kc",
			Market:   "SPREAD",
			Team:     "KC",
			Side:     "HOME",
			Line:     new(-3.0),
			Odds:     -110,
			Kickoff:  kickoff,
			Text:     "KC -3",
			Category: board.CategoryLines,
		},
		{
			GameID:   "g_buf_kc",
			Market:   "TOTAL",
			Side:     "OVER",
			Line:     new(45.5),
			Odds:     -110,
			Kickoff:  kickoff,
			Text:     "Over 45.5",
			Category: board.CategoryLines,
		},
		{
			GameID:     "g_buf_kc",
			Market:     "TACKLES_ASSISTS",
			Team:       "BUF",
			PlayerID:   "matt_milano",
			PlayerName: "Matt Milano",
			Position:   "LB",
			Side:       "OVER",
			Line:       new(6.5),
			Odds:       -110,
			Kickoff:    kickoff,
			Text:       "Matt Milano Over 6.5 Tackles + Ast",
		},
		{
			GameID:     "g_started",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "josh_allen",
			PlayerName: "Josh Allen",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(250.5),
			Odds:       -110,
			Kickoff:    started,
			Text:       "Josh Allen Over 250.5 Pass Yds",
		},
	}

	search := func(query string) []board.LineSuggestion {
		res := board.Search(board.SearchInput{
			Query: query,
			Games: games,
			Rows:  rows,
			Now:   now,
		})
		return res.Lines
	}

	allenPass := search("allen pass")
	require.Len(t, allenPass, 1)
	assert.Equal(t, "Josh Allen", allenPass[0].Row.PlayerName)
	assert.Equal(t, "PASS_YDS", allenPass[0].Row.Market)
	assert.Equal(t, int64(99), allenPass[0].Row.Picked)
	assert.NotEmpty(t, allenPass[0].HitChance.Percent)
	assert.Equal(t, allenPass[0].HitChance, allenPass[0].Row.Report.Hit)

	kelceLine := search("kelce 65")
	require.Len(t, kelceLine, 1)
	assert.Equal(t, "Travis Kelce", kelceLine[0].Row.PlayerName)
	require.NotNil(t, kelceLine[0].Row.Line)
	assert.InDelta(t, 65.5, *kelceLine[0].Row.Line, 1e-9)

	bufSpread := search("buf spread")
	require.NotEmpty(t, bufSpread)
	assert.Equal(t, "BUF", bufSpread[0].Row.Team)
	assert.Equal(t, "SPREAD", bufSpread[0].Row.Market)
	assert.Equal(t, "BUF +3", bufSpread[0].Row.Text)

	chiefsSpread := search("chiefs -3")
	require.Len(t, chiefsSpread, 1)
	assert.Equal(t, "KC", chiefsSpread[0].Row.Team)
	assert.Equal(t, "SPREAD", chiefsSpread[0].Row.Market)
	assert.Equal(t, "KC -3", chiefsSpread[0].Row.Text)

	totalOver := search("over 45")
	require.Len(t, totalOver, 1)
	assert.Equal(t, "TOTAL", totalOver[0].Row.Market)
	assert.Equal(t, "OVER", totalOver[0].Row.Side)
	require.NotNil(t, totalOver[0].Row.Line)
	assert.InDelta(t, 45.5, *totalOver[0].Row.Line, 1e-9)

	altQuery := search("allen 300")
	assert.Empty(t, altQuery, "alternate rows should not surface in search")

	startedQuery := search("josh allen")
	require.Len(t, startedQuery, 1)
	assert.Equal(t, "g_buf_kc", startedQuery[0].Row.GameID)

	bufLines := search("buf")
	require.GreaterOrEqual(t, len(bufLines), 3)
	assert.Equal(t, "SPREAD", bufLines[0].Row.Market)
	allenIdx, milanoIdx := -1, -1
	for i, line := range bufLines {
		switch line.Row.PlayerName {
		case "Josh Allen":
			allenIdx = i
		case "Matt Milano":
			milanoIdx = i
		}
	}
	require.NotEqual(t, -1, allenIdx)
	require.NotEqual(t, -1, milanoIdx)
	assert.Less(t, allenIdx, milanoIdx, "offensive props rank ahead of defensive props")
}

func TestSearchLinesPairAnalyzerHitChances(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	game := db.Game{
		ID:       "g_ml",
		AwayTeam: "BUF",
		HomeTeam: "KC",
		AwayName: "Buffalo Bills",
		HomeName: "Kansas City Chiefs",
		Kickoff:  now.Add(time.Hour),
		Status:   db.GameScheduled,
	}
	rows := []board.Row{
		{
			GameID:  "g_ml",
			Market:  "ML",
			Team:    "BUF",
			Side:    "TEAM",
			Odds:    -110,
			Kickoff: game.Kickoff,
			Text:    "BUF ML",
		},
		{
			GameID:  "g_ml",
			Market:  "ML",
			Team:    "KC",
			Side:    "TEAM",
			Odds:    -110,
			Kickoff: game.Kickoff,
			Text:    "KC ML",
			Report: analyzer.LegReport{
				Hit: analyzer.HitChance{Prob: 0.61, Percent: "61%", Band: 3, NoVig: true},
			},
		},
	}
	odds := []db.Odds{
		{GameID: "g_ml", Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160},
		{GameID: "g_ml", Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140},
	}

	res := board.Search(board.SearchInput{
		Query: "ML",
		Games: []db.Game{game},
		Rows:  rows,
		Odds:  odds,
		Now:   now,
	})
	require.Len(t, res.Lines, 2)

	var bufLine, kcLine board.LineSuggestion
	for _, line := range res.Lines {
		switch line.Row.Team {
		case "BUF":
			bufLine = line
		case "KC":
			kcLine = line
		}
	}
	require.Equal(t, "BUF", bufLine.Row.Team)
	require.Equal(t, "KC", kcLine.Row.Team)

	want := analyzer.NewFairProbResolver(odds).HitChance(db.Leg{
		GameID:     db.OptionalString("g_ml"),
		MarketType: "ML",
		Team:       db.OptionalString("BUF"),
		Side:       db.OptionalString("TEAM"),
		Odds:       -110,
	})
	assert.Equal(t, want, bufLine.HitChance)
	assert.True(t, bufLine.HitChance.NoVig)
	assert.Equal(t, bufLine.HitChance, bufLine.Row.Report.Hit)
	assert.Equal(t, "61%", kcLine.HitChance.Percent)
	assert.Equal(t, kcLine.Row.Report.Hit, kcLine.HitChance)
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
