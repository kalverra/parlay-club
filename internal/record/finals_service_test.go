package record_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

// TestServiceHighlightFinalsFillTheGroupCardsAndKeepBoxReadsBounded proves the
// main Record Book page shows the final number behind the group's own best bet
// while the closest-call part fills every highlight leg.
func TestServiceHighlightFinalsFillTheGroupCardsAndKeepBoxReadsBounded(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada-finals@example.com", "sub-ada-finals", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Finals Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	gameID := "g-finals"
	homeScore, awayScore := 24, 17
	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: kickoff, Status: db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	seedGradedSlip(t, store, group.ID, week.ID, "Finals", parlay.Won, []db.Leg{
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "PASS_YDS",
			PlayerID: new("1"), PlayerName: new("Josh Allen"), Side: new("OVER"),
			Line: new(250.5), Odds: 300, Selection: "Josh Allen Over 250.5 Pass Yds",
			Result: parlay.Won,
		},
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "PASS_YDS",
			PlayerID: new("1"), PlayerName: new("Josh Allen"), Side: new("UNDER"),
			Line: new(260.5), Odds: 100, Selection: "Josh Allen Under 260.5 Pass Yds",
			Result: parlay.Won,
		},
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
			Side: new("TEAM"), Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
	})
	archiveBoxSummary(t, store, gameID, kickoff.Add(3*time.Hour), summaryJSON(true, 253))

	svc := record.New(store, nil, zerolog.Nop())
	period := record.Period{Season: 2025}

	main, err := svc.LoadSeason(ctx, group.ID, period)
	require.NoError(t, err)

	best, ok := main.GroupBestBet()
	require.True(t, ok)
	assert.Equal(t, 300, best.Odds)
	require.NotNil(t, best.Final, "the group best bet shows its final number")
	assert.Equal(t, "253 Pass Yds", best.Final.Stat)
	assert.Equal(t, "Cleared by 2.5", best.Final.Gap)

	// The member's other highlight legs keep their score-only numbers, so the
	// main page reads one archived box score per group card at most.
	profile := main.Profile(ada.ID)
	var moneyline record.ProfileLeg
	for _, leg := range profile.BestBets {
		if leg.MarketType == "ML" {
			moneyline = leg
		}
	}
	require.NotZero(t, moneyline.LegID)
	require.NotNil(t, moneyline.Final)
	assert.Equal(t, "BUF 24, MIA 17", moneyline.Final.Stat)
	assert.Equal(t, "Won by 7", moneyline.Final.Gap)

	closest, err := svc.LoadSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	for _, leg := range closest.Profile(ada.ID).BestBets {
		if leg.MarketType == "PASS_YDS" && leg.Odds == 100 {
			require.NotNil(t, leg.Final, "the closest part fills every highlight leg")
			assert.Equal(t, "253 Pass Yds", leg.Final.Stat)
		}
	}
}
