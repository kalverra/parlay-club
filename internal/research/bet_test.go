package research_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestLoadBetPlayerPropAndGameLine(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	now := time.Date(2026, time.November, 8, 16, 0, 0, 0, time.UTC)
	kickoff := now.Add(2 * time.Hour)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	temp := 58.0
	wind := 14.0
	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-bet-1",
		WeekID:   week.ID,
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Kickoff:  kickoff,
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.SetGameWeather(ctx, game.ID, temp, wind, 0, 0, now)
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "p-chase",
			FullName:  "Ja'Marr Chase",
			Team:      "CIN",
			Position:  "WR",
		},
	}))
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "p-chase",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[80,70,68,55,90]}`,
	}))

	recLine := 64.5
	altLine := 79.5
	homeSpread := -3.5
	awaySpread := 3.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &recLine,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "UNDER",
			PlayerName: "Ja'Marr Chase",
			Line:       &recLine,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &recLine,
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &altLine,
			Price:      +155,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &altLine,
			Price:      +150,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "FanDuel",
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
			Line:       &homeSpread,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "FanDuel",
			MarketType: "SPREAD",
			Team:       "BAL",
			Side:       "TEAM",
			Line:       &awaySpread,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "DraftKings",
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
			Line:       &homeSpread,
			Price:      -108,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "DraftKings",
			MarketType: "SPREAD",
			Team:       "BAL",
			Side:       "TEAM",
			Line:       &awaySpread,
			Price:      -112,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	// Missing game returns Missing = true.
	missing := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{GameID: "nope", MarketType: "SPREAD", Team: "CIN", Side: "TEAM"},
	})
	assert.True(t, missing.Missing)

	// Primary player prop resolves player report, pricing, story, and prop bar.
	prop := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     game.ID,
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerID:   "p-chase",
			PlayerName: "Ja'Marr Chase",
		},
		HomeBook: "DraftKings",
	})
	assert.False(t, prop.Missing)
	require.NotNil(t, prop.Player)
	assert.Equal(t, "Ja'Marr Chase", prop.Player.Name)
	assert.True(t, prop.Pricing.HasPrices)
	assert.Equal(t, "DraftKings", prop.Pricing.BestBook)
	assert.Equal(t, -105, prop.Pricing.BestOdds)
	require.True(t, prop.Report.EV.Valid)
	assert.True(t, prop.Pricing.HasDevig)
	assert.InDelta(t, prop.Report.Hit.Prob, prop.Pricing.DevigFairProb, 1e-12)
	assert.Equal(t,
		edgeText(prop.Report.Hit.Prob, parlay.ImpliedProb(prop.Pricing.BestOdds)),
		prop.Pricing.DevigEdge,
	)
	require.NotNil(t, prop.PropBar)
	assert.True(t, prop.PropBar.Favorable)
	assert.InDelta(t, 70.0, prop.PropBar.Median, 0.001)
	assert.InDelta(t, 64.5, prop.PropBar.Line, 0.001)
	assert.NotEmpty(t, prop.Story.Thesis)

	// Exact-line alt matches the alt rung and filters pricing to that line.
	alt := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     game.ID,
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerID:   "p-chase",
			PlayerName: "Ja'Marr Chase",
		},
		WantLine: &altLine,
		HomeBook: "FanDuel",
	})
	assert.False(t, alt.Missing)
	assert.True(t, alt.Bet.IsAlt)
	require.NotNil(t, alt.Bet.Line)
	assert.InDelta(t, 79.5, *alt.Bet.Line, 0.001)
	assert.Equal(t, 2, alt.Pricing.BookCount)
	assert.Equal(t, "FanDuel", alt.Pricing.BestBook)
	assert.Equal(t, 155, alt.Pricing.BestOdds)

	// Game-line bet resolves TeamContext and spread market line.
	spread := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     game.ID,
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
		},
		HomeBook: "FanDuel",
	})
	assert.False(t, spread.Missing)
	require.NotNil(t, spread.TeamContext)
	assert.Equal(t, "Spread", spread.TeamContext.MarketLabel)
	assert.Equal(t, "CIN -3.5", spread.TeamContext.MarketValue)
	assert.Equal(t, "58°F · 14 mph wind · 0 mph gusts", spread.TeamContext.Weather)

	// Kicked-off game returns Missing with closed message.
	closedSvc := research.New(store, func() time.Time { return kickoff.Add(time.Minute) }, zerolog.Nop())
	closed := closedSvc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     game.ID,
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
		},
	})
	assert.True(t, closed.Missing)
	assert.Contains(t, closed.MissingMessage, "kicked off")
}
