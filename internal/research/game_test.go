package research_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestLoadGameMergesInjuriesAndPersistsAliasMatches(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	injuriesJSON := `[
		{
			"team": {"displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Questionable",
					"shortComment": "Limited in practice",
					"athlete": {
						"id": "buf-1",
						"fullName": "Josh Allen",
						"position": {"abbreviation": "QB"}
					}
				}
			]
		}
	]`
	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-kc-buf",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "BUF",
		HomeName: "Kansas City Chiefs",
		AwayName: "Buffalo Bills",
		HomeLogo: new("https://img.example/kc.png"),
		AwayLogo: new("https://img.example/buf.png"),
		Kickoff:  time.Date(2026, time.November, 8, 21, 25, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.SetGameInjuries(ctx, game.ID, injuriesJSON)
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			Team:        "BUF",
			AthleteID:   "buf-1",
			FullName:    "Josh Allen",
			Position:    "QB",
			HeadshotURL: "https://img.example/allen.png",
		},
		{
			Team:         "KC",
			AthleteID:    "kc-inj",
			FullName:     "Isiah Pacheco",
			Position:     "RB",
			InjuryStatus: "Out",
		},
		{
			Team:      "KC",
			AthleteID: "kc-wr",
			FullName:  "Marquise Brown",
			Position:  "WR",
		},
		{
			Team:      "BUF",
			AthleteID: "buf-wr",
			FullName:  "Khalil Shakir",
			Position:  "WR",
		},
	}))

	_, err = store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:   "kc-wr",
			NormName: db.NormalizePlayerName("Hollywood Brown"),
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertPlayerMatches(ctx, []db.PlayerMatch{
		{
			OddsName:      db.NormalizePlayerName("K. Shakir"),
			Team:          "BUF",
			ESPNAthleteID: "buf-wr",
			Manual:        true,
		},
	}))

	line := 48.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RECEIVING_YDS",
			Team:       "KC",
			PlayerName: "Hollywood Brown",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
			FetchedAt:  time.Date(2026, time.November, 8, 15, 0, 0, 0, time.UTC),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RECEIVING_YDS",
			Team:       "BUF",
			PlayerName: "K. Shakir",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
			FetchedAt:  time.Date(2026, time.November, 8, 15, 0, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time {
		return time.Date(2026, time.November, 8, 16, 0, 0, 0, time.UTC)
	}, zerolog.Nop())

	report, err := svc.LoadGame(ctx, game.ID)
	require.NoError(t, err)
	require.NotNil(t, report)

	assert.Equal(t, game.ID, report.Game.ID)
	assert.Equal(t, "BUF @ KC", report.GameTitle)
	assert.Equal(t, "https://img.example/kc.png", report.HomeLogo)
	assert.Equal(t, "https://img.example/buf.png", report.AwayLogo)
	assert.True(t, report.HasProps)

	require.Len(t, report.RosterOptions, 4)
	assert.Equal(t, "Isiah Pacheco", report.RosterOptions[0].FullName)
	assert.Equal(t, "Josh Allen", report.RosterOptions[1].FullName)
	assert.Equal(t, "Khalil Shakir", report.RosterOptions[2].FullName)
	assert.Equal(t, "Marquise Brown", report.RosterOptions[3].FullName)

	require.Len(t, report.Injuries, 2)
	assert.Equal(t, "BUF", report.Injuries[0].Abbreviation)
	assert.Equal(t, "https://img.example/buf.png", report.Injuries[0].LogoURL)
	require.Len(t, report.Injuries[0].Injuries, 1)
	assert.Equal(t, "https://img.example/allen.png", report.Injuries[0].Injuries[0].HeadshotURL)
	assert.Equal(t, "KC", report.Injuries[1].Abbreviation)
	assert.Equal(t, "Kansas City Chiefs", report.Injuries[1].Team)
	assert.Equal(t, "https://img.example/kc.png", report.Injuries[1].LogoURL)
	require.Len(t, report.Injuries[1].Injuries, 1)
	assert.Equal(t, "Isiah Pacheco", report.Injuries[1].Injuries[0].FullName)

	require.Len(t, report.Matches, 2)
	assert.Equal(t, "Hollywood Brown", report.Matches[0].OddsName)
	assert.True(t, report.Matches[0].Matched)
	assert.False(t, report.Matches[0].Manual)
	assert.Equal(t, "kc-wr", report.Matches[0].ESPNAthleteID)
	assert.Equal(t, "Marquise Brown", report.Matches[0].AthleteName)
	assert.Equal(t, "KC", report.Matches[0].Team)

	assert.Equal(t, "K. Shakir", report.Matches[1].OddsName)
	assert.True(t, report.Matches[1].Matched)
	assert.True(t, report.Matches[1].Manual)
	assert.Equal(t, "buf-wr", report.Matches[1].ESPNAthleteID)

	persisted, err := store.PlayerMatchesForTeams(ctx, []string{"KC", "BUF"})
	require.NoError(t, err)
	var foundAlias bool
	for _, m := range persisted {
		if m.OddsName == db.NormalizePlayerName("Hollywood Brown") && m.ESPNAthleteID == "kc-wr" {
			foundAlias = true
			assert.False(t, m.Manual)
		}
	}
	assert.True(t, foundAlias, "expected alias-resolved player match to be persisted")
}

func TestLoadGameNoPropsAndFallbackTitle(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	week, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:      "game-empty",
		WeekID:  week.ID,
		Kickoff: time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC),
		Status:  db.GameScheduled,
	})
	require.NoError(t, err)

	svc := research.New(store, nil, zerolog.Nop())
	report, err := svc.LoadGame(ctx, game.ID)
	require.NoError(t, err)
	assert.Equal(t, "game-empty", report.GameTitle)
	assert.False(t, report.HasProps)
	assert.Empty(t, report.Matches)
	assert.Empty(t, report.Injuries)
}
