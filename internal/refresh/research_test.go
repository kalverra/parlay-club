package refresh

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

type fakeESPNResearch struct {
	mu           sync.Mutex
	rosters      map[string][]espn.RosterPlayer
	rosterCalls  int
	summaries    map[string]string
	summaryCalls int
	gamelogs     map[string]espn.GameLog
	gamelogCalls int
}

func (f *fakeESPNResearch) Scoreboard(context.Context, espn.ScoreboardParams) (espn.Scoreboard, error) {
	return espn.Scoreboard{}, nil
}

func (f *fakeESPNResearch) Roster(_ context.Context, espnTeamID string) ([]espn.RosterPlayer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rosterCalls++
	return f.rosters[espnTeamID], nil
}

func (f *fakeESPNResearch) SummaryInjuries(_ context.Context, eventID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.summaryCalls++
	return f.summaries[eventID], nil
}

func (f *fakeESPNResearch) GameLog(_ context.Context, athleteID string) (espn.GameLog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gamelogCalls++
	return f.gamelogs[athleteID], nil
}

type fakePropsClient struct {
	mu            sync.Mutex
	events        []odds.Event
	eventsCredits odds.Credits
	eventsCalls   int
	props         map[string][]odds.Prop
	propsCredits  odds.Credits
	propsErr      error
	propsCalls    int
}

func (f *fakePropsClient) Events(context.Context) ([]odds.Event, odds.Credits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.eventsCalls++
	return f.events, f.eventsCredits, nil
}

func (f *fakePropsClient) Props(_ context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.propsCalls++
	if f.propsErr != nil {
		return nil, odds.Credits{}, f.propsErr
	}
	return f.props[eventID], f.propsCredits, nil
}

type scopedPropReq struct {
	eventID    string
	markets    []string
	bookmakers []string
}

type fakeFallbackPropsClient struct {
	mu                sync.Mutex
	events            []odds.Event
	eventsCredits     odds.Credits
	eventsCalls       int
	eventProps        map[string][]odds.Prop
	eventPropsCredits odds.Credits
	eventPropsCalls   int
	scopedCalls       int
	propMarketReqs    []scopedPropReq
}

func (f *fakeFallbackPropsClient) Events(context.Context) ([]odds.Event, odds.Credits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.eventsCalls++
	return f.events, f.eventsCredits, nil
}

func (f *fakeFallbackPropsClient) EventProps(_ context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.eventPropsCalls++
	return f.eventProps[eventID], f.eventPropsCredits, nil
}

func (f *fakeFallbackPropsClient) EventPropsForMarkets(
	_ context.Context,
	eventID string,
	markets []string,
	bookmakers []string,
) ([]odds.Prop, odds.Credits, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.eventPropsCalls++
	f.scopedCalls++
	f.propMarketReqs = append(f.propMarketReqs, scopedPropReq{
		eventID:    eventID,
		markets:    append([]string(nil), markets...),
		bookmakers: append([]string(nil), bookmakers...),
	})
	return f.eventProps[eventID], f.eventPropsCredits, nil
}

func setupTestGame(t *testing.T, store *db.Store, kickoff time.Time, status db.GameStatus) db.Game {
	t.Helper()
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	game, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "401",
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    kickoff,
		Status:     status,
		UpdatedAt:  kickoff.Add(-24 * time.Hour),
	})
	require.NoError(t, err)
	return game
}

func TestOpeningSameGameTwiceWithinCacheWindowSpendsCreditsOnce(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	setupTestGame(t, store, kickoff, db.GameScheduled)

	espnClient := &fakeESPNResearch{
		rosters: map[string][]espn.RosterPlayer{
			"2": {{
				ID:          "3918298",
				FullName:    "Josh Allen",
				Position:    "QB",
				HeadshotURL: "https://a.espncdn.com/allen.png",
			}},
			"15": {{ID: "4241479", FullName: "Tua Tagovailoa", Position: "QB"}},
		},
	}
	propsClient := &fakePropsClient{
		events: []odds.Event{
			{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 200},
		props: map[string][]odds.Prop{
			"parlay-401": {
				{
					EventID:    "parlay-401",
					Book:       "fanduel",
					MarketType: odds.MarketPassYds,
					PlayerName: "Josh Allen",
					Side:       odds.SideOver,
					Line:       new(250.5),
					Price:      -110,
				},
			},
		},
		propsCredits: odds.Credits{Remaining: 197},
	}

	service := New(Deps{
		Store:       store,
		ESPN:        espnClient,
		PrimaryOdds: adaptPrimary(nil, propsClient),
		Now:         clock.Now,
		Logger:      zerolog.Nop(),
	})

	// 1. First open: cache is empty, fetches props and spends credits.
	err := service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 1, propsClient.eventsCalls)
	assert.Equal(t, 1, propsClient.propsCalls)
	propsClient.mu.Unlock()

	oddsRows, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)
	require.Len(t, oddsRows, 1)
	assert.Equal(t, "Josh Allen", oddsRows[0].PlayerName)
	assert.Equal(t, "BUF", oddsRows[0].Team, "resolved team via player matching")

	allen, err := store.RosterPlayerByID(t.Context(), "3918298")
	require.NoError(t, err)
	assert.Equal(t, "https://a.espncdn.com/allen.png", allen.HeadshotURL)

	// 2. Open again within the 30-minute game-day cache window (20 minutes later).
	clock.Advance(20 * time.Minute)
	err = service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 1, propsClient.propsCalls, "within 30m game-day window, no second props call was made")
	propsClient.mu.Unlock()

	// 3. Open after the 30-minute cache window expires (another 11 minutes later = 31m total).
	clock.Advance(11 * time.Minute)
	err = service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 2, propsClient.propsCalls, "after 30m game-day window, a second props call was made")
	propsClient.mu.Unlock()
}

func TestPropsSkippedAfterKickoff(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	kickoff := novemberTime(8, 13, 0)
	clock := &fakeClock{now: kickoff.Add(5 * time.Minute)} // 5 min after kickoff
	setupTestGame(t, store, kickoff, db.GameLive)

	propsClient := &fakePropsClient{
		events: []odds.Event{
			{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 200},
	}
	service := New(Deps{
		Store:       store,
		PrimaryOdds: adaptPrimary(nil, propsClient),
		Now:         clock.Now,
		Logger:      zerolog.Nop(),
	})

	err := service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 0, propsClient.propsCalls, "props skipped after kickoff")
	propsClient.mu.Unlock()
}

func TestParlayAPICreditFloorAndFallback(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	setupTestGame(t, store, kickoff, db.GameScheduled)

	// Parlay API sits below the 150-credit floor (140 remaining).
	propsClient := &fakePropsClient{
		events: []odds.Event{
			{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 140},
	}
	// The Odds API has 50 credits (>= 25 fallback floor).
	fallbackProps := &fakeFallbackPropsClient{
		events: []odds.Event{
			{ID: "toa-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 50},
		eventProps: map[string][]odds.Prop{
			"toa-401": {
				{
					EventID:    "toa-401",
					Book:       "draftkings",
					MarketType: odds.MarketPassYds,
					PlayerName: "Josh Allen",
					Side:       odds.SideOver,
					Line:       new(245.5),
					Price:      -115,
					Link:       "https://sportsbook.draftkings.com/event/toa-401",
				},
			},
		},
		eventPropsCredits: odds.Credits{Remaining: 49},
	}

	service := New(Deps{
		Store:        store,
		PrimaryOdds:  adaptPrimary(nil, propsClient),
		FallbackOdds: adaptFallback(nil, fallbackProps),
		Now:          clock.Now,
		Logger:       zerolog.Nop(),
	})

	err := service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 0, propsClient.propsCalls, "parlay API skipped below 150 credit floor")
	propsClient.mu.Unlock()

	fallbackProps.mu.Lock()
	assert.Equal(t, 1, fallbackProps.eventPropsCalls, "fallback to The Odds API occurred")
	fallbackProps.mu.Unlock()

	oddsRows, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)
	require.Len(t, oddsRows, 1)
	assert.Equal(t, "draftkings", oddsRows[0].Book)
	assert.Equal(t, new("https://sportsbook.draftkings.com/event/toa-401"), oddsRows[0].Link)
}

func TestSyncGamePropsSkipsTheOddsAPIWhenParlaySucceeds(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	setupTestGame(t, store, kickoff, db.GameScheduled)

	// Parlay API succeeds (200 credits remaining).
	propsClient := &fakePropsClient{
		events: []odds.Event{
			{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 200},
		props: map[string][]odds.Prop{
			"parlay-401": {
				{
					EventID:    "parlay-401",
					Book:       "draftkings",
					MarketType: odds.MarketPassYds,
					PlayerName: "Josh Allen",
					Side:       odds.SideOver,
					Line:       new(250.5),
					Price:      -110,
				},
			},
		},
		propsCredits: odds.Credits{Remaining: 197},
	}
	// The Odds API has plenty of credits, but must not be called when Parlay succeeds.
	fallbackProps := &fakeFallbackPropsClient{
		events: []odds.Event{
			{ID: "toa-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 150},
		eventProps: map[string][]odds.Prop{
			"toa-401": {
				{
					EventID:    "toa-401",
					Book:       "draftkings",
					MarketType: odds.MarketPassYds,
					PlayerName: "Josh Allen",
					Side:       odds.SideOver,
					Line:       new(250.5),
					Price:      -110,
					Link:       "https://sportsbook.draftkings.com/event/toa-401",
					Sid:        "dk-sid-1",
				},
			},
		},
		eventPropsCredits: odds.Credits{Remaining: 149},
	}

	service := New(Deps{
		Store:        store,
		PrimaryOdds:  adaptPrimary(nil, propsClient),
		FallbackOdds: adaptFallback(nil, fallbackProps),
		Now:          clock.Now,
		Logger:       zerolog.Nop(),
	})

	err := service.SyncGameProps(t.Context(), "401")
	require.NoError(t, err)

	propsClient.mu.Lock()
	assert.Equal(t, 1, propsClient.propsCalls)
	propsClient.mu.Unlock()

	fallbackProps.mu.Lock()
	assert.Equal(t, 0, fallbackProps.eventsCalls, "The Odds API Events must not be called when Parlay succeeds")
	assert.Equal(t, 0, fallbackProps.eventPropsCalls, "The Odds API EventProps must not be called when Parlay succeeds")
	fallbackProps.mu.Unlock()

	oddsRows, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)
	require.Len(t, oddsRows, 1)
	assert.Nil(t, oddsRows[0].Link)
}

func TestSyncOddsPropsFallsBackOnParlayErrorAndZeroProps(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		propsErr  error
		propsList []odds.Prop
	}{
		{name: "parlay error", propsErr: errors.New("parlay timeout")},
		{name: "zero parlay props", propsList: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := openTestStore(t)
			t0 := novemberTime(8, 10, 0)
			clock := &fakeClock{now: t0}
			kickoff := novemberTime(8, 13, 0)
			game := setupTestGame(t, store, kickoff, db.GameScheduled)

			propsClient := &fakePropsClient{
				events: []odds.Event{
					{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
				},
				eventsCredits: odds.Credits{Remaining: 200},
				propsErr:      tc.propsErr,
				props: map[string][]odds.Prop{
					"parlay-401": tc.propsList,
				},
				propsCredits: odds.Credits{Remaining: 197},
			}
			fallbackProps := &fakeFallbackPropsClient{
				events: []odds.Event{
					{ID: "toa-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
				},
				eventsCredits: odds.Credits{Remaining: 50},
				eventProps: map[string][]odds.Prop{
					"toa-401": {{
						EventID:    "toa-401",
						Book:       "draftkings",
						MarketType: odds.MarketPassYds,
						PlayerName: "Josh Allen",
						Side:       odds.SideOver,
						Line:       new(245.5),
						Price:      -115,
						Link:       "https://sportsbook.draftkings.com/event/toa-401",
					}},
				},
				eventPropsCredits: odds.Credits{Remaining: 49},
			}

			service := New(Deps{
				Store:        store,
				PrimaryOdds:  adaptPrimary(nil, propsClient),
				FallbackOdds: adaptFallback(nil, fallbackProps),
				Now:          clock.Now,
				Logger:       zerolog.Nop(),
			})

			changed, err := service.syncOddsProps(t.Context(), game, t0)
			require.NoError(t, err)
			assert.True(t, changed)

			fallbackProps.mu.Lock()
			assert.Equal(t, 1, fallbackProps.eventPropsCalls)
			fallbackProps.mu.Unlock()

			oddsRows, err := store.OddsForGame(t.Context(), "401")
			require.NoError(t, err)
			require.Len(t, oddsRows, 1)
			assert.Equal(t, new("https://sportsbook.draftkings.com/event/toa-401"), oddsRows[0].Link)
		})
	}
}

func TestSyncGameResearchInjuriesAndRosters(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	setupTestGame(t, store, kickoff, db.GameScheduled)

	espnClient := &fakeESPNResearch{
		rosters: map[string][]espn.RosterPlayer{
			"2":  {{ID: "3918298", FullName: "Josh Allen", Position: "QB"}},
			"15": {{ID: "4241479", FullName: "Tua Tagovailoa", Position: "QB"}},
		},
		summaries: map[string]string{
			"401": `[{"athlete_id":"3918298","status":"Questionable"}]`,
		},
	}

	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    clock.Now,
		Logger: zerolog.Nop(),
	})

	err := service.SyncGameResearch(t.Context(), "401")
	require.NoError(t, err)

	espnClient.mu.Lock()
	assert.Equal(t, 1, espnClient.summaryCalls)
	assert.Equal(t, 2, espnClient.rosterCalls)
	espnClient.mu.Unlock()

	game, err := store.GameByID(t.Context(), "401")
	require.NoError(t, err)
	require.NotNil(t, game.InjuriesJSON)
	assert.JSONEq(t, `[{"athlete_id":"3918298","status":"Questionable"}]`, *game.InjuriesJSON)

	roster, err := store.RosterForTeam(t.Context(), "BUF")
	require.NoError(t, err)
	require.Len(t, roster, 1)
	assert.Equal(t, "Josh Allen", roster[0].FullName)
}

func TestSyncPlayerResearchGameLog(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}

	espnClient := &fakeESPNResearch{
		gamelogs: map[string]espn.GameLog{
			"3918298": {
				AthleteID:   "3918298",
				GamesPlayed: 6,
				Markets: map[string][]float64{
					"PASS_YDS": {280.0, 310.0, 240.0},
				},
				Entries: []espn.GameLogEntry{
					{EventID: "401", Week: 9, Opponent: "BAL", AtVs: "vs", Result: "W", Score: "31-24"},
				},
			},
		},
	}

	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    clock.Now,
		Logger: zerolog.Nop(),
	})

	err := service.SyncPlayerResearch(t.Context(), "3918298")
	require.NoError(t, err)

	espnClient.mu.Lock()
	assert.Equal(t, 1, espnClient.gamelogCalls)
	espnClient.mu.Unlock()

	log, err := store.PlayerGameLog(t.Context(), "3918298")
	require.NoError(t, err)
	assert.Equal(t, 6, log.GamesPlayed)
	assert.JSONEq(t, `{"PASS_YDS":[280.0,310.0,240.0]}`, log.StatsJSON)
	assert.JSONEq(
		t,
		`[{"eventId":"401","week":9,"opponent":"BAL","atVs":"vs","result":"W","score":"31-24"}]`,
		log.GamesJSON,
	)

	// Within 1h game-day window, no second fetch.
	clock.Advance(30 * time.Minute)
	err = service.SyncPlayerResearch(t.Context(), "3918298")
	require.NoError(t, err)

	espnClient.mu.Lock()
	assert.Equal(t, 1, espnClient.gamelogCalls)
	espnClient.mu.Unlock()

	// After 1h, re-fetches.
	clock.Advance(31 * time.Minute)
	err = service.SyncPlayerResearch(t.Context(), "3918298")
	require.NoError(t, err)

	espnClient.mu.Lock()
	assert.Equal(t, 2, espnClient.gamelogCalls)
	espnClient.mu.Unlock()
}

func TestKickRefreshesSlipLegGameLogs(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	game := setupTestGame(t, store, kickoff, db.GameScheduled)

	// Create user, group, slip, leg with PlayerID
	user, err := store.CreateUserWithIdentity(t.Context(), "Alice", "alice@test.com", "gid-alice", "blue")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Club")
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		game.WeekID,
		nil,
		"Week 9 Slip",
		db.SlateScopeSundayMain,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)
	playerID := "3918298"
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 250.5",
		Line:       new(250.5),
		Odds:       -110,
		PlayerName: new("Josh Allen"),
		PlayerID:   &playerID,
	})
	require.NoError(t, err)

	espnClient := &fakeESPNResearch{
		gamelogs: map[string]espn.GameLog{
			"3918298": {
				AthleteID:   "3918298",
				GamesPlayed: 8,
				Markets:     map[string][]float64{"PASS_YDS": {290.0}},
			},
		},
	}

	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    clock.Now,
		Logger: zerolog.Nop(),
	})

	service.KickContext(t.Context())
	service.wait()

	espnClient.mu.Lock()
	assert.Equal(t, 1, espnClient.gamelogCalls, "Kick() synced gamelog for slip leg athlete")
	espnClient.mu.Unlock()

	log, err := store.PlayerGameLog(t.Context(), "3918298")
	require.NoError(t, err)
	assert.Equal(t, 8, log.GamesPlayed)
}

func TestSyncPropsCanonicalizesOllieGordonVariants(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 10, 0)
	clock := &fakeClock{now: t0}
	kickoff := novemberTime(8, 13, 0)
	game := setupTestGame(t, store, kickoff, db.GameScheduled)

	espnClient := &fakeESPNResearch{
		rosters: map[string][]espn.RosterPlayer{
			"2":  {{ID: "3918298", FullName: "Josh Allen", Position: "QB"}},
			"15": {{ID: "5123456", FullName: "Ollie Gordon II", Position: "RB"}},
		},
	}

	propsClient := &fakePropsClient{
		events: []odds.Event{
			{ID: "parlay-401", HomeTeam: "Buffalo Bills", AwayTeam: "Miami Dolphins", CommenceTime: kickoff},
		},
		eventsCredits: odds.Credits{Remaining: 200},
		props: map[string][]odds.Prop{
			"parlay-401": {
				{
					EventID:    "parlay-401",
					Book:       "draftkings",
					MarketType: odds.MarketRushYds,
					PlayerName: "Ollie Gordon II",
					Side:       odds.SideOver,
					Line:       new(34.5),
					Price:      -115,
				},
				{
					EventID:    "parlay-401",
					Book:       "sleeper",
					MarketType: odds.MarketRushYds,
					PlayerName: "Ollie Gordon",
					Side:       odds.SideOver,
					Line:       new(34.5),
					Price:      -110,
				},
				{
					EventID:    "parlay-401",
					Book:       "bovada",
					MarketType: odds.MarketRushYds,
					PlayerName: "Ollie Gordon II",
					Side:       odds.SideOver,
					Line:       new(34.5),
					Price:      -120,
				},
				{
					EventID:    "parlay-401",
					Book:       "bovada",
					MarketType: odds.MarketRushYds,
					PlayerName: "Ollie Gordon II (MIA)",
					Side:       odds.SideOver,
					Line:       new(34.5),
					Price:      -112,
					Link:       "https://sportsbook.bovada.lv/ollie-gordon",
				},
			},
		},
		propsCredits: odds.Credits{Remaining: 199},
	}

	service := New(Deps{
		Store:       store,
		ESPN:        espnClient,
		PrimaryOdds: adaptPrimary(nil, propsClient),
		Now:         clock.Now,
		Logger:      zerolog.Nop(),
	})

	require.NoError(t, service.SyncGameProps(t.Context(), "401"))

	oddsRows, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)
	require.Len(t, oddsRows, 3, "same-book Bovada collision deduplicated to 3 books")

	byBook := make(map[string]db.Odds, len(oddsRows))
	for _, row := range oddsRows {
		assert.Equal(t, "Ollie Gordon II", row.PlayerName)
		assert.Equal(t, "MIA", row.Team)
		byBook[row.Book] = row
	}
	assert.Equal(t, -112, byBook["bovada"].Price, "richer Bovada row with link won collision")
	assert.Equal(t, new("https://sportsbook.bovada.lv/ollie-gordon"), byBook["bovada"].Link)

	matches, err := store.PlayerMatchesForTeams(t.Context(), []string{"MIA"})
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "ollie gordon", matches[0].OddsName)
	assert.Equal(t, "5123456", matches[0].ESPNAthleteID)

	roster, err := store.RosterForTeams(t.Context(), []string{"BUF", "MIA"})
	require.NoError(t, err)
	boardRows := board.Build([]db.Game{game}, oddsRows, roster, "draftkings", nil, t0)
	detail := board.Detail(game, boardRows, board.Query{Category: board.CategoryRushing})
	require.Len(t, detail.Players, 1, "all Ollie Gordon variants collapse into one player card")
	assert.Equal(t, "5123456", detail.Players[0].PlayerID)
	assert.Equal(t, "Ollie Gordon II", detail.Players[0].Name)
	assert.Equal(t, "MIA", detail.Players[0].Team)
}

func TestMapPropsToOddsUnmatchedCasingAndCollisions(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 10, 0)
	kickoff := novemberTime(8, 13, 0)
	game := setupTestGame(t, store, kickoff, db.GameScheduled)

	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "1001", Team: "BUF", FullName: "Josh Allen", UpdatedAt: now},
		{AthleteID: "2002", Team: "MIA", FullName: "Josh Allen", UpdatedAt: now},
		{AthleteID: "3003", Team: "MIA", FullName: "De'Von Achane", UpdatedAt: now},
	}))
	// Manual override for an alias not matching roster_players directly.
	require.NoError(t, store.SaveManualPlayerMatch(t.Context(), "Devon Achane", "MIA", "3003"))

	service := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	props := []odds.Prop{
		// Unmatched player across two books with different casing and a team tag.
		{
			Book:       "draftkings",
			MarketType: odds.MarketRecYds,
			PlayerName: "DeMario Douglas",
			Side:       odds.SideOver,
			Line:       new(40.5),
			Price:      -110,
		},
		{
			Book:       "bovada",
			MarketType: odds.MarketRecYds,
			PlayerName: "Demario Douglas (MIA)",
			Side:       odds.SideOver,
			Line:       new(40.5),
			Price:      -115,
		},
		// Same-name opposing-team disambiguation: (MIA) resolves, untagged stays unmatched.
		{
			Book:       "bovada",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen (MIA)",
			Side:       odds.SideOver,
			Line:       new(210.5),
			Price:      -110,
		},
		{
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(250.5),
			Price:      -110,
		},
		// Manual override resolves to canonical FullName.
		{
			Book:       "sleeper",
			MarketType: odds.MarketRushYds,
			PlayerName: "Devon Achane",
			Side:       odds.SideOver,
			Line:       new(65.5),
			Price:      -115,
		},
	}

	rows := mapTestProps(t, service.store, game, props, now)
	require.Len(t, rows, 5)

	// Unmatched casing unified to first-seen spelling "DeMario Douglas".
	assert.Equal(t, "DeMario Douglas", rows[0].PlayerName)
	assert.Empty(t, rows[0].Team)
	assert.Equal(t, "DeMario Douglas", rows[1].PlayerName)
	assert.Equal(t, "MIA", rows[1].Team)

	// Opposing-team disambiguation.
	assert.Equal(t, "Josh Allen", rows[2].PlayerName)
	assert.Equal(t, "MIA", rows[2].Team)
	assert.Equal(t, "Josh Allen", rows[3].PlayerName)
	assert.Empty(t, rows[3].Team)

	// Manual override canonicalized to roster FullName.
	assert.Equal(t, "De'Von Achane", rows[4].PlayerName)
	assert.Equal(t, "MIA", rows[4].Team)

	// A second mapPropsToOdds call must keep untagged "Josh Allen" unmatched
	// even after "Josh Allen (MIA)" resolved on the first call.
	rows2 := mapTestProps(t, service.store, game, props, now)
	require.Len(t, rows2, 5)
	assert.Equal(t, "Josh Allen", rows2[2].PlayerName)
	assert.Equal(t, "MIA", rows2[2].Team)
	assert.Equal(t, "Josh Allen", rows2[3].PlayerName)
	assert.Empty(t, rows2[3].Team)
}

func TestSyncRosterPersistsAndClearsInjuries(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 10, 0)
	espnClient := &fakeESPNResearch{
		rosters: map[string][]espn.RosterPlayer{
			"2": {
				{
					ID:           "4385690",
					FullName:     "Dalton Kincaid",
					Position:     "TE",
					InjuryStatus: "Out",
					InjuryDate:   "2026-11-08T15:00Z",
				},
				{
					ID:       "3918298",
					FullName: "Josh Allen",
					Position: "QB",
				},
			},
		},
	}

	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	changed, err := service.syncRoster(t.Context(), "BUF", "2", now)
	require.NoError(t, err)
	assert.True(t, changed)

	kincaid, err := store.RosterPlayerByID(t.Context(), "4385690")
	require.NoError(t, err)
	assert.Equal(t, "Out", kincaid.InjuryStatus)
	assert.Equal(t, "2026-11-08T15:00Z", kincaid.InjuryDate)

	allen, err := store.RosterPlayerByID(t.Context(), "3918298")
	require.NoError(t, err)
	assert.Empty(t, allen.InjuryStatus)
	assert.Empty(t, allen.InjuryDate)

	// Next refresh with empty injury fields clears the stored status.
	espnClient.rosters["2"][0].InjuryStatus = ""
	espnClient.rosters["2"][0].InjuryDate = ""
	changed, err = service.syncRoster(t.Context(), "BUF", "2", now.Add(2*time.Hour))
	require.NoError(t, err)
	assert.True(t, changed)

	kincaid, err = store.RosterPlayerByID(t.Context(), "4385690")
	require.NoError(t, err)
	assert.Empty(t, kincaid.InjuryStatus)
	assert.Empty(t, kincaid.InjuryDate)
}

type fakeESPNSummaryClient struct {
	fakeESPNResearch
	gameSummaries map[string]espn.GameSummary
	combinedCalls map[string]int
}

func (f *fakeESPNSummaryClient) Summary(_ context.Context, eventID string) (espn.GameSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.combinedCalls == nil {
		f.combinedCalls = make(map[string]int)
	}
	f.combinedCalls[eventID]++
	f.summaryCalls++
	return f.gameSummaries[eventID], nil
}

func (f *fakeESPNSummaryClient) callsFor(eventID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.combinedCalls[eventID]
}

func TestSyncSummaryPersistsLiveBoxScoreAndSchedulesOnlyInjuries(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 14, 0)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	liveGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "401",
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    now.Add(-time.Hour),
		Status:     db.GameLive,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	schedGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "402",
		WeekID:     week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "LV",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Las Vegas Raiders",
		HomeESPNID: "12",
		AwayESPNID: "13",
		Kickoff:    now.Add(2 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	espnClient := &fakeESPNSummaryClient{
		gameSummaries: map[string]espn.GameSummary{
			"401": {
				InjuriesJSON: `[{"team":"BUF"}]`,
				BoxScore: espn.BoxScore{
					HasStats: true,
					Players: []espn.PlayerBoxStats{{
						PlayerID:    "3918298",
						DisplayName: "Josh Allen",
						TeamAbbrev:  "BUF",
						Passing:     espn.PassingStats{PassingYards: 185, PassingTDs: 2},
					}},
				},
			},
			"402": {
				InjuriesJSON: `[{"team":"KC"}]`,
				BoxScore:     espn.BoxScore{HasStats: false},
			},
		},
	}

	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	changed, err := service.syncSummary(t.Context(), liveGame, now)
	require.NoError(t, err)
	assert.True(t, changed)

	gotLive, err := store.GameByID(t.Context(), "401")
	require.NoError(t, err)
	require.NotNil(t, gotLive.InjuriesJSON)
	assert.JSONEq(t, `[{"team":"BUF"}]`, *gotLive.InjuriesJSON)
	require.NotNil(t, gotLive.BoxScoreJSON)

	var decoded espn.BoxScore
	require.NoError(t, json.Unmarshal([]byte(*gotLive.BoxScoreJSON), &decoded))
	assert.True(t, decoded.HasStats)
	require.Len(t, decoded.Players, 1)
	assert.Equal(t, 185, decoded.Players[0].Passing.PassingYards)

	changed, err = service.syncSummary(t.Context(), schedGame, now)
	require.NoError(t, err)
	assert.True(t, changed)

	gotSched, err := store.GameByID(t.Context(), "402")
	require.NoError(t, err)
	require.NotNil(t, gotSched.InjuriesJSON)
	assert.JSONEq(t, `[{"team":"KC"}]`, *gotSched.InjuriesJSON)
	assert.Nil(t, gotSched.BoxScoreJSON)
}

func TestLiveSummaryTwoMinuteCadenceScopedToGamesWithSlipLegs(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	t0 := novemberTime(8, 14, 0)
	clock := &fakeClock{now: t0}

	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	// 401 is LIVE and has an active slip leg -> 2m cadence.
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID: "401", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: t0.Add(-time.Hour), Status: db.GameLive, UpdatedAt: t0,
	})
	require.NoError(t, err)

	// 402 is LIVE without any slip legs -> 15m game-day cadence.
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID: "402", WeekID: week.ID, HomeTeam: "KC", AwayTeam: "LV",
		HomeName: "Kansas City Chiefs", AwayName: "Las Vegas Raiders",
		Kickoff: t0.Add(-time.Hour), Status: db.GameLive, UpdatedAt: t0,
	})
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		t.Context(), group.ID, week.ID, nil, "Week 9", db.SlateScopeSundayMain, 1, []int64{user.ID},
	)
	require.NoError(t, err)
	gameID := "401"
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &gameID, MarketType: "ML", Selection: "BUF", Odds: -120,
	})
	require.NoError(t, err)

	espnClient := &fakeESPNSummaryClient{
		gameSummaries: map[string]espn.GameSummary{
			"401": {InjuriesJSON: "[]", BoxScore: espn.BoxScore{HasStats: true}},
			"402": {InjuriesJSON: "[]", BoxScore: espn.BoxScore{HasStats: true}},
		},
	}
	service := New(Deps{
		Store:  store,
		ESPN:   espnClient,
		Now:    clock.Now,
		Logger: zerolog.Nop(),
	})

	require.NoError(t, service.RunOnce(t.Context()))
	assert.Equal(t, 1, espnClient.callsFor("401"))
	assert.Equal(t, 1, espnClient.callsFor("402"))

	// At +2 minutes, only 401 (with slip legs) refreshes.
	clock.Advance(2 * time.Minute)
	require.NoError(t, service.RunOnce(t.Context()))
	assert.Equal(t, 2, espnClient.callsFor("401"))
	assert.Equal(t, 1, espnClient.callsFor("402"))

	// At +15 minutes from t0, 402 refreshes too.
	clock.Advance(13 * time.Minute)
	require.NoError(t, service.RunOnce(t.Context()))
	assert.Equal(t, 3, espnClient.callsFor("401"))
	assert.Equal(t, 2, espnClient.callsFor("402"))
}

func TestMapPropsToOddsPropagatesIsAltAndPreservesDistinctLines(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 10, 0)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), db.Game{
		ID: "401", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: now.Add(3 * time.Hour), Status: db.GameScheduled, UpdatedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "3918298", Team: "BUF", FullName: "Josh Allen", Position: "QB", UpdatedAt: now},
	}))

	service := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	props := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(244.5),
			Price:      -115,
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(199.5),
			Price:      -280,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2",
			Sid:        "2",
			IsAlt:      true,
		},
		// Unlinked duplicate at the same alt line (e.g. from alias/tag variant) must dedupe.
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen (BUF)",
			Side:       odds.SideOver,
			Line:       new(199.5),
			Price:      -275,
			IsAlt:      true,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Josh Allen",
			Side:       odds.SideYES,
			Price:      120,
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Josh Allen",
			Side:       odds.SideYES,
			Line:       new(1.5),
			Price:      650,
			IsAlt:      true,
		},
	}

	rows := mapTestProps(t, service.store, game, props, now)
	require.Len(t, rows, 4)

	assert.False(t, rows[0].IsAlt)
	assert.Equal(t, new(244.5), rows[0].Line)

	assert.True(t, rows[1].IsAlt)
	assert.Equal(t, new(199.5), rows[1].Line)
	require.NotNil(t, rows[1].Link)

	assert.False(t, rows[2].IsAlt)
	assert.Nil(t, rows[2].Line)

	assert.True(t, rows[3].IsAlt)
	assert.Equal(t, new(1.5), rows[3].Line)
}

func TestCommitGamePropsEnrichLeavesStoredAltRowsIntact(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 10, 0)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), db.Game{
		ID: "401", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: now.Add(30 * time.Minute), Status: db.GameScheduled, UpdatedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "3918298", Team: "BUF", FullName: "Josh Allen", Position: "QB", UpdatedAt: now},
	}))

	primLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=1"
	altLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2"
	td2Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.201&selectionId=21"
	_, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(244.5), IsAlt: false,
			Price: -115, Link: &primLink, Sid: new("1"), FetchedAt: now.Add(-10 * time.Minute),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(199.5), IsAlt: true,
			Price: -280, Link: &altLink, Sid: new("2"), FetchedAt: now.Add(-10 * time.Minute),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketAnytimeTD, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideYES, Line: new(1.5), IsAlt: true,
			Price: 650, Link: &td2Link, Sid: new("21"), FetchedAt: now.Add(-10 * time.Minute),
		},
	})
	require.NoError(t, err)

	service := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	enrichedProps := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(245.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50",
			Sid:        "50",
			EventSid:   "35601111",
			IsAlt:      false,
		},
	}

	changed, err := commitTestGamePropsEnrich(t, service.store, game, enrichedProps, []string{"player_pass_yds"}, now)
	require.NoError(t, err)
	assert.True(t, changed)

	stored, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)

	var foundPrim245, foundAlt199, foundTD2 *db.Odds
	for i := range stored {
		row := &stored[i]
		if row.MarketType == odds.MarketPassYds && !row.IsAlt && row.Line != nil && *row.Line == 245.5 {
			foundPrim245 = row
		}
		if row.MarketType == odds.MarketPassYds && row.IsAlt && row.Line != nil && *row.Line == 199.5 {
			foundAlt199 = row
		}
		if row.MarketType == odds.MarketAnytimeTD && row.IsAlt && row.Line != nil && *row.Line == 1.5 {
			foundTD2 = row
		}
	}
	require.NotNil(t, foundPrim245, "primary row adopts 42.* link and moved line")
	require.NotNil(t, foundPrim245.Link)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50", *foundPrim245.Link)

	require.NotNil(t, foundAlt199, "stored alt row remains intact")
	assert.Equal(t, -280, foundAlt199.Price)
	require.NotNil(t, foundAlt199.Link)
	assert.Equal(t, altLink, *foundAlt199.Link)

	require.NotNil(t, foundTD2, "stored 2+ TD row remains intact")
	assert.Equal(t, 650, foundTD2.Price)
	require.NotNil(t, foundTD2.Link)
	assert.Equal(t, td2Link, *foundTD2.Link)
}

func TestCommitGamePropsEnrichDropsCollidingAltWhenPrimaryMovesOntoAltRung(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 10, 0)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), db.Game{
		ID: "401", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: now.Add(30 * time.Minute), Status: db.GameScheduled, UpdatedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "3918298", Team: "BUF", FullName: "Josh Allen", Position: "QB", UpdatedAt: now},
	}))

	primLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=1"
	alt249Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.103&selectionId=4"
	alt199Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2"
	_, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(244.5), IsAlt: false,
			Price: -115, Link: &primLink, Sid: new("1"), FetchedAt: now.Add(-10 * time.Minute),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(249.5), IsAlt: true,
			Price: 125, Link: &alt249Link, Sid: new("4"), FetchedAt: now.Add(-10 * time.Minute),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(199.5), IsAlt: true,
			Price: -280, Link: &alt199Link, Sid: new("2"), FetchedAt: now.Add(-10 * time.Minute),
		},
	})
	require.NoError(t, err)

	service := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	enrichedProps := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(249.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50",
			Sid:        "50",
			EventSid:   "35601111",
			IsAlt:      false,
		},
	}

	changed, err := commitTestGamePropsEnrich(t, service.store, game, enrichedProps, []string{"player_pass_yds"}, now)
	require.NoError(t, err)
	assert.True(t, changed)

	stored, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)

	var at249 []db.Odds
	var foundAlt199 *db.Odds
	for i := range stored {
		row := stored[i]
		if row.MarketType == odds.MarketPassYds && row.Line != nil && *row.Line == 249.5 {
			at249 = append(at249, row)
		}
		if row.MarketType == odds.MarketPassYds && row.IsAlt && row.Line != nil && *row.Line == 199.5 {
			foundAlt199 = &stored[i]
		}
	}
	require.Len(t, at249, 1, "exactly one row at 249.5 after primary moves onto former alt rung")
	assert.False(t, at249[0].IsAlt, "primary row must not be overwritten by stale alt")
	assert.Equal(t, -110, at249[0].Price)
	require.NotNil(t, at249[0].Link)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50", *at249[0].Link)

	require.NotNil(t, foundAlt199, "unrelated alt row remains intact")
	assert.Equal(t, -280, foundAlt199.Price)
}

func TestMergeOddsDropsAltWhenPrimaryMovesOntoSameLine(t *testing.T) {
	t.Parallel()

	primLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=1"
	alt249Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.103&selectionId=4"
	alt199Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2"
	secLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50"

	primary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(244.5), IsAlt: false,
			Price: -115, Link: &primLink, Sid: new("1"),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(249.5), IsAlt: true,
			Price: 125, Link: &alt249Link, Sid: new("4"),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(199.5), IsAlt: true,
			Price: -280, Link: &alt199Link, Sid: new("2"),
		},
	}
	secondary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(249.5), IsAlt: false,
			Price: -110, Link: &secLink, Sid: new("50"),
		},
	}

	merged := oddsync.MergeOdds(primary, secondary)
	require.Len(t, merged, 2, "colliding alt at 249.5 must be dropped while 199.5 alt stays")
	assert.False(t, merged[0].IsAlt)
	assert.Equal(t, new(249.5), merged[0].Line)
	assert.Equal(t, -110, merged[0].Price)
	require.NotNil(t, merged[0].Link)
	assert.Equal(t, secLink, *merged[0].Link)

	assert.True(t, merged[1].IsAlt)
	assert.Equal(t, new(199.5), merged[1].Line)
}

func TestMatchTeamTotalSubject(t *testing.T) {
	t.Parallel()

	game := db.Game{
		HomeTeam: "PHI",
		HomeName: "Philadelphia Eagles",
		AwayTeam: "SEA",
		AwayName: "Seattle Seahawks",
	}

	cases := []struct {
		subject string
		want    string
		wantOK  bool
	}{
		{subject: "Philadelphia Eagles", want: "PHI", wantOK: true},
		{subject: "Seattle Seahawks", want: "SEA", wantOK: true},
		{subject: "PHI", want: "PHI", wantOK: true},
		{subject: "sea", want: "SEA", wantOK: true},
		{subject: "PHI Eagles", want: "PHI", wantOK: true},
		{subject: "SEA Seahawks", want: "SEA", wantOK: true},
		{subject: "phi eagles", want: "PHI", wantOK: true},
		{subject: "", want: "", wantOK: false},
		{subject: "DAL Cowboys", want: "", wantOK: false},
	}

	for _, tc := range cases {
		got, ok := oddsync.MatchTeamTotalSubject(tc.subject, game)
		assert.Equal(t, tc.wantOK, ok, "subject=%q", tc.subject)
		assert.Equal(t, tc.want, got, "subject=%q", tc.subject)
	}
}

func mapTestProps(
	t *testing.T,
	store *db.Store,
	game db.Game,
	props []odds.Prop,
	now time.Time,
) []db.Odds {
	t.Helper()
	ctx := t.Context()
	var teams []string
	if game.HomeTeam != "" {
		teams = append(teams, game.HomeTeam)
	}
	if game.AwayTeam != "" && game.AwayTeam != game.HomeTeam {
		teams = append(teams, game.AwayTeam)
	}
	rosterPlayers, err := store.RosterForTeams(ctx, teams)
	require.NoError(t, err)
	playerMatches, err := store.PlayerMatchesForTeams(ctx, teams)
	require.NoError(t, err)
	aliases, err := store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(rosterPlayers))
	require.NoError(t, err)
	resolver := db.NewBatchPlayerResolver(rosterPlayers, playerMatches).WithAliases(aliases)
	rows := oddsync.MapProps(game, props, resolver, now, nil)
	if matches := resolver.NewMatches(); len(matches) > 0 {
		require.NoError(t, store.UpsertPlayerMatches(ctx, matches))
	}
	return rows
}

func commitTestGamePropsEnrich(
	t *testing.T,
	store *db.Store,
	game db.Game,
	props []odds.Prop,
	markets []string,
	now time.Time,
) (bool, error) {
	t.Helper()
	coord := oddsync.New(oddsync.Config{
		Store: store,
		Fallback: &oddsync.MemoryProvider{
			OnEventPropsForMarkets: func(context.Context, string, []string, []string) ([]odds.Prop, odds.Credits, error) {
				return props, odds.Credits{Remaining: 100}, nil
			},
		},
		Logger: zerolog.Nop(),
	})
	return coord.EnrichGameProps(t.Context(), game, "evt-test", markets, now)
}
