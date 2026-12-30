package web_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func seedBestFitsSlate(t *testing.T, fixture *slipFixture) (db.Game, db.Game) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	game1 := db.Game{
		ID:        "bf-game-1",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   gameKickoff(),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	game2 := db.Game{
		ID:        "bf-game-2",
		WeekID:    fixture.week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "DEN",
		Kickoff:   gameKickoff().Add(3 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	game3 := db.Game{
		ID:        "bf-game-3",
		WeekID:    fixture.week.ID,
		HomeTeam:  "SF",
		AwayTeam:  "SEA",
		Kickoff:   gameKickoff().Add(6 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	for _, g := range []db.Game{game1, game2, game3} {
		_, err := fixture.store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	line35 := -3.5
	linePlus35 := 3.5
	line65 := -6.5
	linePlus65 := 6.5
	line25 := -2.5
	linePlus25 := 2.5

	_, err := fixture.store.UpsertOdds(ctx, []db.Odds{
		// Game 1: sharp Pinnacle edge on BUF -3.5 (+110 vs Pinnacle -115/+100)
		{
			GameID:     game1.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      110,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -130,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      -108,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -112,
			FetchedAt:  now,
		},

		// Game 2: fair two-way lines (no +EV)
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       &line65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &linePlus65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       &line65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &linePlus65,
			Price:      -110,
			FetchedAt:  now,
		},

		// Game 3: fair two-way lines (no +EV)
		{
			GameID:     game3.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "SF",
			Side:       "TEAM",
			Line:       &line25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "SEA",
			Side:       "TEAM",
			Line:       &linePlus25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "SF",
			Side:       "TEAM",
			Line:       &line25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "SEA",
			Side:       "TEAM",
			Line:       &linePlus25,
			Price:      -110,
			FetchedAt:  now,
		},

		// One-way ATD prop: must never render a +EV badge.
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "ATD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Price:      120,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	return game1, game2
}
