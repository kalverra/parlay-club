package refresh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

// oddsTestStore writes the week and the one stored game the odds tests use.
func oddsTestStore(t *testing.T, now time.Time) (*db.Store, db.Game) {
	t.Helper()

	store := openTestStore(t)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), scheduledGame(week.ID, now))
	require.NoError(t, err)
	return store, game
}

// primaryOdds is Parlay API's usual board: FanDuel rows carry links, DraftKings
// rows do not, and no row has a useful event ID for DraftKings.
func primaryOdds(game db.Game) *oddsync.MemoryProvider {
	events := []odds.Event{{
		ID: "evt-primary", HomeTeam: game.HomeName, AwayTeam: game.AwayName,
		CommenceTime: game.Kickoff,
	}}
	lines := []odds.Line{
		{
			EventID: "evt-primary", Book: "fanduel", MarketType: odds.MarketML,
			Team: game.HomeName, Side: odds.SideTeam, Price: -155,
			Link: "https://sportsbook.fanduel.com/buf", Sid: "fd-buf", EventSid: "fd-event",
		},
		{
			EventID: "evt-primary", Book: "draftkings", MarketType: odds.MarketML,
			Team: game.HomeName, Side: odds.SideTeam, Price: -150,
		},
		{
			EventID: "evt-primary", Book: "draftkings", MarketType: odds.MarketTotal,
			Side: odds.SideOver, Line: new(45.5), Price: -108,
		},
	}
	p := &oddsync.MemoryProvider{
		EventsData: events,
		LinesData:  lines,
		Credits:    odds.Credits{Remaining: 400},
	}
	p.OnLines = func(context.Context) ([]odds.Line, odds.Credits, error) {
		return p.LinesData, odds.Credits{Remaining: 397}, p.LinesErr
	}
	return p
}

// secondaryOdds is The Odds API board, carrying DraftKings links, a different
// total number, and a book Parlay API did not quote.
func secondaryOdds(game db.Game) *oddsync.MemoryProvider {
	events := []odds.Event{{
		ID: "evt-secondary", HomeTeam: game.HomeName, AwayTeam: game.AwayName,
		CommenceTime: game.Kickoff,
	}}
	lines := []odds.Line{
		{
			EventID: "evt-secondary", Book: "draftkings", MarketType: odds.MarketML,
			Team: game.HomeName, Side: odds.SideTeam, Price: -148,
			Link: "https://sportsbook.draftkings.com/?outcomes=dk-buf", Sid: "dk-buf",
			EventSid: "34118128",
		},
		{
			EventID: "evt-secondary", Book: "draftkings", MarketType: odds.MarketTotal,
			Side: odds.SideOver, Line: new(46.0), Price: -105,
			Link: "https://sportsbook.draftkings.com/?outcomes=dk-over", Sid: "dk-over",
			EventSid: "34118128",
		},
		{
			EventID: "evt-secondary", Book: "fanduel", MarketType: odds.MarketML,
			Team: game.HomeName, Side: odds.SideTeam, Price: -160,
			Link: "https://sportsbook.fanduel.com/other", Sid: "fd-other", EventSid: "fd-event",
		},
		{
			EventID: "evt-secondary", Book: "betmgm", MarketType: odds.MarketML,
			Team: game.AwayName, Side: odds.SideTeam, Price: 130,
			Link: "https://sports.betmgm.com/mia", Sid: "mgm-mia", EventSid: "mgm-event",
		},
	}
	p := &oddsync.MemoryProvider{
		EventsData: events,
		LinesData:  lines,
		Credits:    odds.Credits{Remaining: 320},
	}
	p.OnLines = func(context.Context) ([]odds.Line, odds.Credits, error) {
		return p.LinesData, odds.Credits{Remaining: 317}, p.LinesErr
	}
	return p
}

func TestMergeOddsEnrichesUnlinkedRowsAndKeepsLinkedPrimary(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	primary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -155,
			Link: new("https://sportsbook.fanduel.com/buf"), Sid: new("fd-buf"),
			EventSid: new("fd-event"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -150, FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "MIA", Side: odds.SideTeam, Line: new(3.0), Price: -110, FetchedAt: now,
		},
	}
	secondary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -160,
			Link: new("https://sportsbook.fanduel.com/other"), Sid: new("fd-other"),
			EventSid: new("fd-event"), FetchedAt: now,
		},
		{
			// Attaching DraftKings' link also adopts its half point.
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "MIA", Side: odds.SideTeam, Line: new(3.5), Price: -105,
			Link: new("https://sportsbook.draftkings.com/?outcomes=dk-mia"), Sid: new("dk-mia"),
			EventSid: new("34118128"), FetchedAt: now,
		},
		{
			// This row's event ID backfills the unlinked DraftKings moneyline too.
			GameID: "401", Book: "draftkings", MarketType: odds.MarketTotal,
			Side: odds.SideOver, Line: new(46.0), Price: -105,
			Link: new("https://sportsbook.draftkings.com/?outcomes=dk-over"), Sid: new("dk-over"),
			EventSid: new("34118128"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "betmgm", MarketType: odds.MarketML,
			Team: "MIA", Side: odds.SideTeam, Price: 130,
			Link: new("https://sports.betmgm.com/mia"), Sid: new("mgm-mia"),
			EventSid: new("mgm-event"), FetchedAt: now,
		},
	}

	rows := oddsync.MergeOdds(primary, secondary)
	require.Len(t, rows, 5, "secondary-only markets are appended")

	bySelection := make(map[string]db.Odds, len(rows))
	for _, row := range rows {
		bySelection[row.Book+"|"+row.MarketType+"|"+row.Team+"|"+row.Side] = row
	}

	fanDuel := bySelection["fanduel|ML|BUF|TEAM"]
	assert.Equal(t, -155, fanDuel.Price, "a linked primary keeps its price")
	assert.Equal(t, new("https://sportsbook.fanduel.com/buf"), fanDuel.Link)
	assert.Equal(t, new("fd-buf"), fanDuel.Sid)

	draftKingsML := bySelection["draftkings|ML|BUF|TEAM"]
	assert.Nil(t, draftKingsML.Link, "a secondary row for another selection does not link it")
	assert.Equal(t, new("34118128"), draftKingsML.EventSid,
		"the book's event ID backfills from another market")

	draftKingsSpread := bySelection["draftkings|SPREAD|MIA|TEAM"]
	assert.Equal(t, new(3.5), draftKingsSpread.Line, "the adopted link carries its own line")
	assert.Equal(t, -105, draftKingsSpread.Price)
	assert.Equal(t, new("https://sportsbook.draftkings.com/?outcomes=dk-mia"), draftKingsSpread.Link)
	assert.Equal(t, new("dk-mia"), draftKingsSpread.Sid)
	assert.Equal(t, new("34118128"), draftKingsSpread.EventSid)

	draftKingsTotal := bySelection["draftkings|TOTAL||OVER"]
	assert.Equal(t, new(46.0), draftKingsTotal.Line)
	assert.Equal(t, new("dk-over"), draftKingsTotal.Sid)

	assert.Equal(t, new("mgm-mia"), bySelection["betmgm|ML|MIA|TEAM"].Sid)
}

func TestMergeOddsReturnsTheProviderThatHasRows(t *testing.T) {
	t.Parallel()

	row := db.Odds{GameID: "401", Book: "draftkings", MarketType: odds.MarketML, Team: "BUF"}

	assert.Equal(t, []db.Odds{row}, oddsync.MergeOdds(nil, []db.Odds{row}))
	assert.Equal(t, []db.Odds{row}, oddsync.MergeOdds([]db.Odds{row}, nil))
	assert.Empty(t, oddsync.MergeOdds(nil, nil))
}

func TestSyncOddsSkipsTheOddsAPIWhenParlaySucceeds(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)
	primary := primaryOdds(game)
	fallback := secondaryOdds(game)
	service := New(Deps{
		Store:        store,
		PrimaryOdds:  primary,
		FallbackOdds: fallback,
		Logger:       zerolog.Nop(),
	})

	changed, err := service.syncOdds(t.Context(), []db.Game{game}, now)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Empty(t, fallback.Calls, "healthy primary skips The Odds API")

	stored, err := store.GameByID(t.Context(), game.ID)
	require.NoError(t, err)
	assert.Equal(t, new("evt-primary"), stored.OddsEventID)

	rows, err := store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, rows, 3, "only primary rows land")

	linesState, err := store.SyncState(t.Context(), OddsLinesSource)
	require.NoError(t, err)
	require.NotNil(t, linesState.OddsCreditsRemaining)
	assert.Equal(t, 397, *linesState.OddsCreditsRemaining)
	assert.Equal(t, now, linesState.FetchedAt)

	_, err = store.SyncState(t.Context(), TheOddsAPISource)
	require.ErrorIs(t, err, db.ErrSyncStateNotFound)
}

func TestSyncOddsArchivesEachProvidersCallsUnderItsOwnKey(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)

	server := func(eventID string, emptyLines bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Requests-Remaining", "300")
			if r.URL.Path == "/events" {
				_, _ = fmt.Fprintf(w, `[{
					"id": %q,
					"commence_time": "2026-11-08T18:00:00Z",
					"home_team": "Buffalo Bills",
					"away_team": "Miami Dolphins"
				}]`, eventID)
				return
			}
			if emptyLines {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = fmt.Fprintf(w, `[{
				"id": %q,
				"commence_time": "2026-11-08T18:00:00Z",
				"home_team": "Buffalo Bills",
				"away_team": "Miami Dolphins",
				"bookmakers": [{
					"key": "draftkings",
					"sid": "dk-event",
					"markets": [{
						"key": "h2h",
						"outcomes": [{"name": "Buffalo Bills", "price": -150, "link": "https://dk/buf", "sid": "dk-buf"}]
					}]
				}]
			}]`, eventID)
		}))
	}
	primaryServer := server("evt-primary", true)
	t.Cleanup(primaryServer.Close)
	fallbackServer := server("evt-fallback", false)
	t.Cleanup(fallbackServer.Close)

	httpClient := &http.Client{Transport: archive.NewTransport(http.DefaultTransport, store, nil)}
	service := New(Deps{
		Store:        store,
		PrimaryOdds:  odds.NewClient(primaryServer.URL, "primary-key", httpClient),
		FallbackOdds: odds.NewClient(fallbackServer.URL, "fallback-key", httpClient),
		Logger:       zerolog.Nop(),
	})

	ctx := archive.WithKey(t.Context(), OddsLinesSource)
	_, err := service.syncOdds(ctx, []db.Game{game}, now)
	require.NoError(t, err)

	responses, err := store.ListAPIResponses(t.Context(), db.APIResponseFilter{})
	require.NoError(t, err)
	require.Len(t, responses, 4)

	counts := make(map[string]int, 2)
	for _, response := range responses {
		counts[response.Key]++
		assert.Equal(t, archive.SourceOdds, response.Source)
	}
	assert.Equal(t, map[string]int{OddsLinesSource: 2, TheOddsAPISource: 2}, counts)
}

func TestSyncOddsSkipsFallbackBelowTheOddsAPIFallbackFloor(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)
	primary := primaryOdds(game)
	primary.Credits = odds.Credits{Remaining: OddsLinesFloor - 1}
	fallback := secondaryOdds(game)
	fallback.Credits = odds.Credits{Remaining: TheOddsAPIFallbackFloor - 1}
	service := New(Deps{
		Store:        store,
		PrimaryOdds:  primary,
		FallbackOdds: fallback,
		Logger:       zerolog.Nop(),
	})

	_, err := service.syncOdds(t.Context(), []db.Game{game}, now)
	require.NoError(t, err)
	assert.NotContains(t, primary.Calls, "Lines", "primary stays under its floor")
	assert.NotContains(t, fallback.Calls, "Lines", "fallback waits for a healthy reserve")

	rows, err := store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Empty(t, rows)

	fallbackState, err := store.SyncState(t.Context(), TheOddsAPISource)
	require.NoError(t, err)
	require.NotNil(t, fallbackState.OddsCreditsRemaining)
	assert.Equal(t, TheOddsAPIFallbackFloor-1, *fallbackState.OddsCreditsRemaining,
		"the free event list still refreshes the fallback balance")
	assert.Equal(t, now, fallbackState.FetchedAt)
}

func TestSyncOddsFallsBackBelowTheParlayCreditFloor(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)
	primary := primaryOdds(game)
	primary.Credits = odds.Credits{Remaining: OddsLinesFloor - 1}
	fallback := secondaryOdds(game)
	fallback.Credits = odds.Credits{Remaining: TheOddsAPIFallbackFloor + 55}
	service := New(Deps{
		Store:        store,
		PrimaryOdds:  primary,
		FallbackOdds: fallback,
		Logger:       zerolog.Nop(),
	})

	changed, err := service.syncOdds(t.Context(), []db.Game{game}, now)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.NotContains(t, primary.Calls, "Lines", "the primary stays under its floor")
	assert.Equal(t, 1, countCalls(fallback.Calls, "Lines"), "the fallback buys the week's lines")

	stored, err := store.GameByID(t.Context(), game.ID)
	require.NoError(t, err)
	assert.Equal(t, new("evt-primary"), stored.OddsEventID,
		"the primary's free match wins while it is healthy")

	rows, err := store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, rows, 4)
	bySelection := make(map[string]db.Odds, len(rows))
	for _, row := range rows {
		bySelection[row.Book+"|"+row.MarketType+"|"+row.Team+"|"+row.Side] = row
	}
	assert.Equal(t, new("dk-buf"), bySelection["draftkings|ML|BUF|TEAM"].Sid)
	assert.Equal(t, new("mgm-mia"), bySelection["betmgm|ML|MIA|TEAM"].Sid)

	fallbackState, err := store.SyncState(t.Context(), TheOddsAPISource)
	require.NoError(t, err)
	require.NotNil(t, fallbackState.OddsCreditsRemaining)
	assert.Equal(t, 317, *fallbackState.OddsCreditsRemaining)
}

func TestSyncOddsCommitsPrimaryWhenFallbackFails(t *testing.T) {
	t.Parallel()

	tests := map[string]error{
		"disabled": odds.ErrNoAPIKey,
		"outage":   errors.New("503 service unavailable"),
	}
	for name, fallbackErr := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			now := novemberTime(7, 11, 0)
			store, game := oddsTestStore(t, now)
			primary := primaryOdds(game)
			fallback := secondaryOdds(game)
			fallback.EventsErr = fallbackErr
			service := New(Deps{
				Store:        store,
				PrimaryOdds:  primary,
				FallbackOdds: fallback,
				Logger:       zerolog.Nop(),
			})

			changed, err := service.syncOdds(t.Context(), []db.Game{game}, now)
			require.NoError(t, err, "one healthy provider is enough")
			assert.True(t, changed)

			rows, err := store.OddsForGame(t.Context(), game.ID)
			require.NoError(t, err)
			require.Len(t, rows, 3)

			state, err := store.SyncState(t.Context(), OddsLinesSource)
			require.NoError(t, err)
			assert.Equal(t, now, state.FetchedAt, "the sync is recorded, so it does not back off")
		})
	}
}

func TestSyncOddsCommitsFallbackWhenPrimaryFails(t *testing.T) {
	t.Parallel()

	tests := map[string]error{
		"disabled": odds.ErrNoAPIKey,
		"outage":   errors.New("503 service unavailable"),
	}
	for name, primaryErr := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			now := novemberTime(7, 11, 0)
			store, game := oddsTestStore(t, now)
			_, err := store.SetGameOddsEvent(t.Context(), game.ID, "evt-old")
			require.NoError(t, err)
			game, err = store.GameByID(t.Context(), game.ID)
			require.NoError(t, err)

			primary := primaryOdds(game)
			primary.EventsErr = primaryErr
			fallback := secondaryOdds(game)

			// A known balance should survive a sync that never reached the
			// primary's paid call.
			seeded := 42
			require.NoError(t, store.RecordSync(t.Context(), OddsLinesSource, now.Add(-48*time.Hour), &seeded))

			service := New(Deps{
				Store:        store,
				PrimaryOdds:  primary,
				FallbackOdds: fallback,
				Logger:       zerolog.Nop(),
			})

			changed, err := service.syncOdds(t.Context(), []db.Game{game}, now)
			require.NoError(t, err, "the fallback serves the week")
			assert.True(t, changed)

			state, err := store.SyncState(t.Context(), OddsLinesSource)
			require.NoError(t, err)
			require.NotNil(t, state.OddsCreditsRemaining, "a primary outage must not erase the stored balance")
			assert.Equal(t, seeded, *state.OddsCreditsRemaining)
			assert.Equal(t, now, state.FetchedAt)

			stored, err := store.GameByID(t.Context(), game.ID)
			require.NoError(t, err)
			assert.Equal(t, new("evt-old"), stored.OddsEventID,
				"a transient primary outage must not churn the event ID")

			rows, err := store.OddsForGame(t.Context(), game.ID)
			require.NoError(t, err)
			require.Len(t, rows, 4)
		})
	}
}

func TestSyncOddsReturnsTheErrorWhenEveryConfiguredProviderFails(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)
	primary := primaryOdds(game)
	primary.EventsErr = errors.New("primary is down")
	fallback := secondaryOdds(game)
	fallback.EventsErr = errors.New("fallback is down")
	service := New(Deps{
		Store:        store,
		PrimaryOdds:  primary,
		FallbackOdds: fallback,
		Logger:       zerolog.Nop(),
	})

	_, err := service.syncOdds(t.Context(), []db.Game{game}, now)
	require.Error(t, err)
	require.ErrorContains(t, err, "primary is down")
	require.ErrorContains(t, err, "fallback is down")

	state, stateErr := store.SyncState(t.Context(), OddsLinesSource)
	require.ErrorIs(t, stateErr, db.ErrSyncStateNotFound)
	assert.Zero(t, state.FetchedAt, "a failed sync does not look fresh")
}

func TestSyncOddsReturnsErrNoAPIKeyWhenEveryProviderIsDisabled(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, game := oddsTestStore(t, now)
	service := New(Deps{Store: store, Logger: zerolog.Nop()})

	_, err := service.syncOdds(t.Context(), []db.Game{game}, now)
	require.ErrorIs(t, err, odds.ErrNoAPIKey)

	disabled := &oddsync.MemoryProvider{EventsErr: odds.ErrNoAPIKey}
	service = New(Deps{
		Store:        store,
		PrimaryOdds:  disabled,
		FallbackOdds: disabled,
		Logger:       zerolog.Nop(),
	})
	_, err = service.syncOdds(t.Context(), []db.Game{game}, now)
	require.ErrorIs(t, err, odds.ErrNoAPIKey)
}

func TestSourceKeysMatchArchiveKeys(t *testing.T) {
	t.Parallel()

	assert.Equal(t, db.ArchiveOddsLinesKey, OddsLinesSource)
	assert.Equal(t, db.ArchiveOddsPropsKey("401"), OddsPropsSource("401"))
	assert.Equal(t, db.ArchiveRosterKey("2"), RosterSource("2"))
	assert.Equal(t, db.ArchiveGameLogKey("3139477"), GameLogSource("3139477"))
	assert.Equal(t, db.ArchiveSummaryKey("401"), SummarySource("401"))
}

func TestMergeEnrichedOddsUpdatesStaleLinksAndMovedLines(t *testing.T) {
	t.Parallel()

	oldTime := novemberTime(8, 9, 0)
	now := novemberTime(8, 12, 0)
	existing := []db.Odds{
		{
			// Stale FanDuel 42.* link on a moved line must be replaced by fresh 42.* link.
			GameID: "401", Book: "fanduel", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -110,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.100&selectionId=old-fd"),
			Sid:  new("old-fd"), FetchedAt: oldTime,
		},
		{
			// Stale DraftKings link on unchanged line number (price/sid rotated) must update.
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -110,
			Link: new("https://sportsbook.draftkings.com/?outcomes=old-dk"),
			Sid:  new("old-dk"), FetchedAt: oldTime,
		},
		{
			// Preferred 42.* FanDuel link on unchanged line must not be downgraded to 734.*.
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -155,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=keep-fd"),
			Sid:  new("keep-fd"), FetchedAt: oldTime,
		},
	}
	incoming := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-4.0), Price: -112,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.999&selectionId=new-fd"),
			Sid:  new("new-fd"), EventSid: new("fd-ev"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -118,
			Link: new("https://sportsbook.draftkings.com/?outcomes=new-dk"),
			Sid:  new("new-dk"), EventSid: new("dk-ev"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -160,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=734.888&selectionId=bad-fd"),
			Sid:  new("bad-fd"), EventSid: new("fd-ev"), FetchedAt: now,
		},
	}

	rows := oddsync.MergeEnrichedOdds(existing, incoming)
	require.Len(t, rows, 3)

	byKey := make(map[string]db.Odds, len(rows))
	for _, row := range rows {
		byKey[row.Book+"|"+row.MarketType] = row
	}

	fdSpread := byKey["fanduel|SPREAD"]
	assert.Equal(t, new(-4.0), fdSpread.Line)
	assert.Equal(t, -112, fdSpread.Price)
	assert.Equal(
		t,
		new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.999&selectionId=new-fd"),
		fdSpread.Link,
	)
	assert.Equal(t, new("new-fd"), fdSpread.Sid)

	dkSpread := byKey["draftkings|SPREAD"]
	assert.Equal(t, -118, dkSpread.Price)
	assert.Equal(t, new("https://sportsbook.draftkings.com/?outcomes=new-dk"), dkSpread.Link)
	assert.Equal(t, new("new-dk"), dkSpread.Sid)

	fdML := byKey["fanduel|ML"]
	assert.Equal(t, new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=keep-fd"), fdML.Link)
	assert.Equal(t, new("keep-fd"), fdML.Sid)
	assert.Equal(t, new("fd-ev"), fdML.EventSid)
}

type barrierESPNResearch struct {
	rosterArrived  chan struct{}
	summaryArrived chan struct{}
	proceed        chan struct{}
	onceRoster     sync.Once
	onceSummary    sync.Once
}

func (b *barrierESPNResearch) Roster(ctx context.Context, espnTeamID string) ([]espn.RosterPlayer, error) {
	b.onceRoster.Do(func() { close(b.rosterArrived) })
	select {
	case <-b.proceed:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []espn.RosterPlayer{
		{
			ID:           "ath-" + espnTeamID,
			FullName:     "Player " + espnTeamID,
			Position:     "WR",
			InjuryStatus: "Active",
		},
	}, nil
}

func (b *barrierESPNResearch) SummaryInjuries(ctx context.Context, _ string) (string, error) {
	b.onceSummary.Do(func() { close(b.summaryArrived) })
	select {
	case <-b.proceed:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return `[]`, nil
}

func (b *barrierESPNResearch) GameLog(_ context.Context, athleteID string) (espn.GameLog, error) {
	return espn.GameLog{
		AthleteID:   athleteID,
		GamesPlayed: 4,
		Markets:     map[string][]float64{"receiving_yds": {70, 55, 80, 62}},
		Entries: []espn.GameLogEntry{
			{EventID: "e1", Week: 1, Opponent: "BUF", AtVs: "@", Result: "W", Score: "24-21"},
		},
	}, nil
}

func TestConcurrentRefreshFetchesParallelSerializesWrites(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	store, week, firstGame := weekTestStore(t, now)

	games := []db.Game{firstGame}
	for i := 1; i < 6; i++ {
		g := storedGame(week.ID, now)
		g.ID = fmt.Sprintf("game-%d", i)
		g.HomeTeam = fmt.Sprintf("H%d", i)
		g.AwayTeam = fmt.Sprintf("A%d", i)
		saved, err := store.UpsertGame(t.Context(), g)
		require.NoError(t, err)
		games = append(games, saved)
	}

	barrier := &barrierESPNResearch{
		rosterArrived:  make(chan struct{}),
		summaryArrived: make(chan struct{}),
		proceed:        make(chan struct{}),
	}
	svc := New(Deps{
		Store:  store,
		ESPN:   barrier,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	// Verify roster and summary HTTP fetches execute concurrently before either writes.
	var wg sync.WaitGroup
	errs := make(chan error, 64)

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := svc.syncRoster(ctx, firstGame.HomeTeam, "1", now)
		if err != nil {
			errs <- fmt.Errorf("barrier roster: %w", err)
		}
	}()
	go func() {
		defer wg.Done()
		_, err := svc.syncSummary(ctx, firstGame, now)
		if err != nil {
			errs <- fmt.Errorf("barrier summary: %w", err)
		}
	}()

	select {
	case <-barrier.rosterArrived:
	case <-ctx.Done():
		t.Fatal("roster fetch did not start concurrently")
	}
	select {
	case <-barrier.summaryArrived:
	case <-ctx.Done():
		t.Fatal("summary fetch did not start concurrently")
	}
	close(barrier.proceed)

	// Hammer concurrent writes (roster, summary, game log, odds props) and foreground reads.
	for i, g := range games {
		wg.Add(4)
		go func(idx int, game db.Game) {
			defer wg.Done()
			for j := range 4 {
				if _, err := svc.syncRoster(ctx, game.HomeTeam, strconv.Itoa(100+idx*10+j), now); err != nil {
					errs <- fmt.Errorf("roster %d-%d: %w", idx, j, err)
					return
				}
			}
		}(i, g)
		go func(idx int, game db.Game) {
			defer wg.Done()
			for j := range 4 {
				if _, err := svc.syncSummary(ctx, game, now); err != nil {
					errs <- fmt.Errorf("summary %d-%d: %w", idx, j, err)
					return
				}
			}
		}(i, g)
		go func(idx int) {
			defer wg.Done()
			for j := range 4 {
				if _, err := svc.syncGameLog(ctx, fmt.Sprintf("ath-%d-%d", idx, j), now); err != nil {
					errs <- fmt.Errorf("gamelog %d-%d: %w", idx, j, err)
					return
				}
			}
		}(i)
		go func(idx int, game db.Game) {
			defer wg.Done()
			for j := range 4 {
				rows := []db.Odds{
					{
						GameID:     game.ID,
						Book:       "draftkings",
						MarketType: "player_pass_yds",
						PlayerName: fmt.Sprintf("QB %d", idx),
						Side:       "over",
						Line:       new(250.5),
						Price:      -110 + j,
						FetchedAt:  now.Add(time.Duration(j) * time.Second),
					},
				}
				if _, err := svc.store.UpsertOdds(ctx, rows); err != nil {
					errs <- fmt.Errorf("odds %d-%d: %w", idx, j, err)
					return
				}
				if err := svc.store.RecordSync(
					ctx,
					OddsPropsSource(game.ID),
					now.Add(time.Duration(j)*time.Second),
					nil,
				); err != nil {
					errs <- fmt.Errorf("odds %d-%d: %w", idx, j, err)
					return
				}
			}
		}(i, g)
	}

	stopReads := make(chan struct{})
	var readWG sync.WaitGroup
	for range 4 {
		readWG.Go(func() {
			for {
				select {
				case <-stopReads:
					return
				default:
				}
				if _, err := store.GamesForWeek(ctx, week.ID); err != nil {
					errs <- fmt.Errorf("read games: %w", err)
					return
				}
				if _, err := store.OddsForWeek(ctx, week.ID); err != nil {
					errs <- fmt.Errorf("read odds: %w", err)
					return
				}
				if _, err := store.RosterForTeams(ctx, []string{"1", "100", "110"}); err != nil {
					errs <- fmt.Errorf("read roster: %w", err)
					return
				}
			}
		})
	}

	wg.Wait()
	close(stopReads)
	readWG.Wait()
	close(errs)

	var got []error
	for err := range errs {
		got = append(got, err)
	}
	require.Empty(t, got, "concurrent refresh workers and readers hit errors")

	oddsRows, err := store.OddsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	assert.Len(t, oddsRows, len(games))
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestSingleflightFailureLogsOnce(t *testing.T) {
	t.Parallel()

	t.Run("refreshSyncReport", func(t *testing.T) {
		t.Parallel()

		var logs syncBuffer
		now := novemberTime(7, 11, 0)
		store := openTestStore(t)
		svc := New(Deps{
			Store:  store,
			Logger: zerolog.New(&logs),
		})

		const callers = 3
		wantErr := errors.New("boom")
		entered := make(chan struct{})
		release := make(chan struct{})
		allDue := make(chan struct{})
		var dueCalls atomic.Int32
		var calls atomic.Int32
		src := source{
			key: "test:fail",
			due: func(context.Context, db.SyncState) (bool, error) {
				// Caller 1 calls due twice (pre-flight and inside flight.Do);
				// callers 2 and 3 each call it once before blocking in flight.Do.
				if dueCalls.Add(1) == callers+1 {
					close(allDue)
				}
				return true, nil
			},
			run: func(context.Context) (bool, error) {
				if calls.Add(1) == 1 {
					close(entered)
				}
				<-release
				return false, wantErr
			},
		}

		errs := make([]error, callers)
		var wg sync.WaitGroup
		wg.Go(func() {
			_, errs[0] = svc.refreshSyncReport(t.Context(), src, now)
		})
		<-entered
		for i := 1; i < callers; i++ {
			wg.Go(func() {
				_, errs[i] = svc.refreshSyncReport(t.Context(), src, now)
			})
		}
		<-allDue
		// Let callers 2 and 3 step from due() into flight.Do before failing.
		time.Sleep(20 * time.Millisecond)
		close(release)
		wg.Wait()

		for i, err := range errs {
			require.ErrorIs(t, err, wantErr, "caller %d", i)
		}
		assert.Equal(t, int32(1), calls.Load())
		assert.Equal(t, 1, strings.Count(logs.String(), `"message":"refresh failed"`), logs.String())
		assert.True(t, svc.paused(src.key, now))
	})

	t.Run("runFlightEnrich", func(t *testing.T) {
		t.Parallel()

		var logs syncBuffer
		now := novemberTime(7, 11, 0)
		store := openTestStore(t)
		svc := New(Deps{
			Store:  store,
			Logger: zerolog.New(&logs),
		})

		const callers = 3
		const key = "test:enrich-fail"
		wantErr := errors.New("enrich boom")
		entered := make(chan struct{})
		release := make(chan struct{})
		var calls atomic.Int32

		run := func(context.Context) (bool, error) {
			if calls.Add(1) == 1 {
				close(entered)
			}
			<-release
			return false, wantErr
		}

		errs := make([]error, callers)
		ready := make(chan struct{}, callers)
		var wg sync.WaitGroup
		wg.Go(func() {
			ready <- struct{}{}
			errs[0] = svc.runFlightEnrich(t.Context(), key, now, run)
		})
		<-entered
		for i := 1; i < callers; i++ {
			wg.Go(func() {
				ready <- struct{}{}
				errs[i] = svc.runFlightEnrich(t.Context(), key, now, run)
			})
		}
		for range callers {
			<-ready
		}
		// Let callers 2 and 3 step into flight.Do before failing.
		time.Sleep(100 * time.Millisecond)
		close(release)
		wg.Wait()

		for i, err := range errs {
			require.ErrorIs(t, err, wantErr, "caller %d", i)
		}
		assert.Equal(t, int32(1), calls.Load())
		assert.Equal(t, 1, strings.Count(logs.String(), `"message":"refresh failed"`), logs.String())
		assert.True(t, svc.paused(key, now))
	})
}
