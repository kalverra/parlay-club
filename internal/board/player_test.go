package board_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestBuildPlayerLinesNotFoundStates(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	games := []db.Game{game("g1", now.Add(2*time.Hour))}
	roster := []db.RosterPlayer{
		{AthleteID: "p1", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "p_bye", FullName: "Patrick Mahomes", Team: "KC", Position: "QB"},
	}

	t.Run("empty player id", func(t *testing.T) {
		t.Parallel()
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "   ",
			Games:    games,
			Roster:   roster,
			Now:      now,
		})
		assert.True(t, view.NotFound)
		assert.False(t, view.HasGame)
		assert.Empty(t, view.Sections)
	})

	t.Run("missing from roster", func(t *testing.T) {
		t.Parallel()
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "unknown",
			Games:    games,
			Roster:   roster,
			Now:      now,
		})
		assert.True(t, view.NotFound)
		assert.Equal(t, "unknown", view.PlayerID)
		assert.False(t, view.HasGame)
	})

	t.Run("no game in scope", func(t *testing.T) {
		t.Parallel()
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "p_bye",
			Games:    games,
			Roster:   roster,
			Now:      now,
		})
		assert.True(t, view.NotFound)
		assert.Equal(t, "Patrick Mahomes", view.Name)
		assert.False(t, view.HasGame)
	})
}

func TestBuildPlayerLinesGameStarted(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	roster := []db.RosterPlayer{
		{AthleteID: "p1", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
	}

	t.Run("kicked off", func(t *testing.T) {
		t.Parallel()
		started := game("g_started", now.Add(-15*time.Minute))
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "p1",
			Games:    []db.Game{started},
			Rows: []board.Row{
				{
					GameID:     "g_started",
					Market:     "PASS_YDS",
					Team:       "BUF",
					PlayerID:   "p1",
					PlayerName: "Josh Allen",
					Side:       "OVER",
					Line:       new(260.5),
					Odds:       -110,
					Category:   board.CategoryPassing,
				},
			},
			Roster: roster,
			Now:    now,
		})
		assert.False(t, view.NotFound)
		assert.True(t, view.HasGame)
		assert.True(t, view.GameStarted)
		assert.False(t, view.GameUnloaded)
		assert.False(t, view.NoProps)
		assert.Empty(t, view.Sections)
	})

	t.Run("final status", func(t *testing.T) {
		t.Parallel()
		finalGame := game("g_final", now.Add(time.Hour))
		finalGame.Status = db.GameFinal
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "p1",
			Games:    []db.Game{finalGame},
			Roster:   roster,
			Now:      now,
		})
		assert.False(t, view.NotFound)
		assert.True(t, view.HasGame)
		assert.True(t, view.GameStarted)
		assert.Empty(t, view.Sections)
	})
}

func TestBuildPlayerLinesGameUnloadedAndNoProps(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	upcoming := game("g1", now.Add(2*time.Hour))
	roster := []db.RosterPlayer{
		{AthleteID: "p1", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "p2", FullName: "Dalton Kincaid", Team: "BUF", Position: "TE"},
	}

	t.Run("game has only game lines (unloaded props)", func(t *testing.T) {
		t.Parallel()
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "p1",
			Games:    []db.Game{upcoming},
			Rows: []board.Row{
				{
					GameID:   "g1",
					Market:   "SPREAD",
					Team:     "BUF",
					Side:     "BUF",
					Line:     new(-3.5),
					Odds:     -110,
					Category: board.CategoryLines,
				},
			},
			Roster: roster,
			Now:    now,
		})
		assert.False(t, view.NotFound)
		assert.False(t, view.GameStarted)
		assert.True(t, view.GameUnloaded)
		assert.False(t, view.NoProps)
		assert.Empty(t, view.Sections)
	})

	t.Run("game has props for other players only", func(t *testing.T) {
		t.Parallel()
		view := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: "p2",
			Games:    []db.Game{upcoming},
			Rows: []board.Row{
				{
					GameID:     "g1",
					Market:     "PASS_YDS",
					Team:       "BUF",
					PlayerID:   "p1",
					PlayerName: "Josh Allen",
					Side:       "OVER",
					Line:       new(260.5),
					Odds:       -110,
					Category:   board.CategoryPassing,
				},
			},
			Roster: roster,
			Now:    now,
		})
		assert.False(t, view.NotFound)
		assert.False(t, view.GameStarted)
		assert.False(t, view.GameUnloaded)
		assert.True(t, view.NoProps)
		assert.Empty(t, view.Sections)
	})
}

func TestBuildPlayerLinesGroupsByCategoryAndPreservesScoring(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	kcLogo := "https://a.espncdn.com/kc.png"
	bufLogo := "https://a.espncdn.com/buf.png"

	upcoming := db.Game{
		ID:       "g_kc_buf",
		AwayTeam: "BUF",
		HomeTeam: "KC",
		AwayLogo: &bufLogo,
		HomeLogo: &kcLogo,
		Kickoff:  now.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	}
	started := db.Game{
		ID:       "g_old",
		AwayTeam: "KC",
		HomeTeam: "LAC",
		Kickoff:  now.Add(-24 * time.Hour),
		Status:   db.GameFinal,
	}

	roster := []db.RosterPlayer{
		{
			AthleteID:   "p_mahomes",
			FullName:    "Patrick Mahomes",
			Team:        "KC",
			Position:    "QB",
			HeadshotURL: "https://a.espncdn.com/mahomes.png",
		},
	}

	rows := []board.Row{
		// Rushing Under placed before Over to verify Pair orders Over first.
		{
			GameID:     "g_kc_buf",
			Market:     "RUSH_YDS",
			Team:       "KC",
			PlayerID:   "p_mahomes",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "UNDER",
			Line:       new(24.5),
			Odds:       -115,
			Category:   board.CategoryRushing,
		},
		{
			GameID:     "g_kc_buf",
			Market:     "RUSH_YDS",
			Team:       "KC",
			PlayerID:   "p_mahomes",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(24.5),
			Odds:       -105,
			Category:   board.CategoryRushing,
		},
		// Passing Over + Under with empty PlayerID (fallback name+team match) and ScoreRows report.
		{
			GameID:     "g_kc_buf",
			Market:     "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(274.5),
			Odds:       -110,
			Category:   board.CategoryPassing,
			Report: analyzer.LegReport{
				Value: analyzer.ValueGrade{Tag: "Fair", Score: 72},
			},
		},
		{
			GameID:     "g_kc_buf",
			Market:     "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "UNDER",
			Line:       new(274.5),
			Odds:       -110,
			Category:   board.CategoryPassing,
		},
		// Anytime TD.
		{
			GameID:     "g_kc_buf",
			Market:     "ANYTIME_TD",
			Team:       "KC",
			PlayerID:   "p_mahomes",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "YES",
			Odds:       +260,
			Category:   board.CategoryTDs,
		},
		// Different player with same name must be excluded when PlayerID is set.
		{
			GameID:     "g_kc_buf",
			Market:     "PASS_YDS",
			Team:       "KC",
			PlayerID:   "other_id",
			PlayerName: "Patrick Mahomes",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(199.5),
			Odds:       -110,
			Category:   board.CategoryPassing,
		},
	}

	view := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: "p_mahomes",
		Games:    []db.Game{started, upcoming},
		Rows:     rows,
		Roster:   roster,
		Now:      now,
	})

	assert.False(t, view.NotFound)
	assert.False(t, view.GameStarted)
	assert.False(t, view.GameUnloaded)
	assert.False(t, view.NoProps)

	assert.Equal(t, "p_mahomes", view.PlayerID)
	assert.Equal(t, "Patrick Mahomes", view.Name)
	assert.Equal(t, "QB", view.Position)
	assert.Equal(t, "KC", view.Team)
	assert.Equal(t, kcLogo, view.TeamLogo)
	assert.Equal(t, "https://a.espncdn.com/mahomes.png", view.HeadshotURL)
	assert.Equal(t, "PM", view.Initials)
	assert.True(t, view.HasGame)
	assert.Equal(t, "g_kc_buf", view.Game.ID)
	assert.Equal(t, "BUF @ KC", view.Matchup)
	assert.Equal(t, bufLogo, view.AwayLogo)
	assert.Equal(t, kcLogo, view.HomeLogo)
	assert.Equal(t, 3, view.LineCount)

	require.Len(t, view.Sections, 3)
	assert.Equal(t, board.CategoryPassing, view.Sections[0].Category)
	assert.Equal(t, "Passing", view.Sections[0].Label)
	assert.Equal(t, board.CategoryRushing, view.Sections[1].Category)
	assert.Equal(t, "Rushing", view.Sections[1].Label)
	assert.Equal(t, board.CategoryTDs, view.Sections[2].Category)
	assert.Equal(t, "TDs", view.Sections[2].Label)

	// Passing line group: Over first, Report preserved.
	require.Len(t, view.Sections[0].Lines, 1)
	passGroup := view.Sections[0].Lines[0]
	require.Len(t, passGroup.Options, 2)
	assert.Equal(t, "OVER", passGroup.Options[0].Side)
	assert.Equal(t, analyzer.PriceTag("Fair"), passGroup.Options[0].Report.Value.Tag)
	assert.Equal(t, "UNDER", passGroup.Options[1].Side)

	// Rushing line group: Over hoisted before Under.
	require.Len(t, view.Sections[1].Lines, 1)
	rushGroup := view.Sections[1].Lines[0]
	require.Len(t, rushGroup.Options, 2)
	assert.Equal(t, "OVER", rushGroup.Options[0].Side)
	assert.Equal(t, "UNDER", rushGroup.Options[1].Side)

	// TDs line group: single YES option.
	require.Len(t, view.Sections[2].Lines, 1)
	assert.Equal(t, "YES", view.Sections[2].Lines[0].Options[0].Side)
}

func TestBuildPlayerLinesWithAltsAndPickedAlt(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	games := []db.Game{
		{
			ID:       "g_kc_buf",
			AwayTeam: "BUF",
			HomeTeam: "KC",
			Kickoff:  now.Add(3 * time.Hour),
			Status:   db.GameScheduled,
		},
	}
	roster := []db.RosterPlayer{
		{
			AthleteID: "p_mahomes",
			FullName:  "Patrick Mahomes",
			NormName:  db.NormalizePlayerName("Patrick Mahomes"),
			Position:  "QB",
			Team:      "KC",
		},
	}

	raw := []db.Odds{
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(274.5),
			Price:      -110,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(274.5),
			Price:      -112,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "UNDER",
			Line:       new(274.5),
			Price:      -110,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "UNDER",
			Line:       new(274.5),
			Price:      -108,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -350,
			IsAlt:      true,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -360,
			IsAlt:      true,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(299.5),
			Price:      145,
			IsAlt:      true,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(299.5),
			Price:      150,
			IsAlt:      true,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Price:      260,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Price:      265,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Line:       new(1.5),
			Price:      1400,
			IsAlt:      true,
		},
		{
			GameID:     "g_kc_buf",
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Line:       new(1.5),
			Price:      1450,
			IsAlt:      true,
		},
	}

	mine := []db.Leg{
		{
			ID:         55,
			GameID:     new("g_kc_buf"),
			MarketType: "PASS_YDS",
			Team:       new("KC"),
			PlayerName: new("Patrick Mahomes"),
			PlayerID:   new("p_mahomes"),
			Side:       new("OVER"),
			Line:       new(199.5),
			Odds:       -360,
			IsAlt:      true,
		},
	}

	rows := board.BuildDualBookWithAlts(games, raw, roster, "fanduel", mine, now)
	view := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: "p_mahomes",
		Games:    games,
		Rows:     rows,
		Roster:   roster,
		Now:      now,
	})

	assert.Equal(t, 2, view.LineCount)
	require.Len(t, view.Sections, 2)

	passGroup := view.Sections[0].Lines[0]
	assert.Equal(t, "PASS_YDS", passGroup.Market)
	require.Len(t, passGroup.Options, 2)
	assert.Equal(t, int64(0), passGroup.Options[0].Picked)
	require.Len(t, passGroup.Alts, 2)
	assert.InDelta(t, 199.5, *passGroup.Alts[0].Line, 1e-9)
	assert.InDelta(t, 299.5, *passGroup.Alts[1].Line, 1e-9)
	require.NotNil(t, passGroup.PickedAlt)
	assert.Equal(t, int64(55), passGroup.PickedAlt.Picked)
	assert.InDelta(t, 199.5, *passGroup.PickedAlt.Line, 1e-9)

	tdGroup := view.Sections[1].Lines[0]
	assert.Equal(t, "ANYTIME_TD", tdGroup.Market)
	require.Len(t, tdGroup.Options, 1)
	require.Len(t, tdGroup.Alts, 1)
	assert.InDelta(t, 1.5, *tdGroup.Alts[0].Line, 1e-9)
	assert.Nil(t, tdGroup.PickedAlt)
}
