package refresh

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

func TestWithWriteLockRespectsContext(t *testing.T) {
	t.Parallel()

	svc := New(Deps{Logger: zerolog.Nop()})

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- svc.withWriteLock(t.Context(), func() error {
			close(entered)
			<-release
			return nil
		})
	}()

	<-entered

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	var ran atomic.Bool
	err := svc.withWriteLock(ctx, func() error {
		ran.Store(true)
		return nil
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, ran.Load())

	close(release)
	require.NoError(t, <-done)

	// Gate is released and usable again.
	require.NoError(t, svc.withWriteLock(t.Context(), func() error {
		ran.Store(true)
		return nil
	}))
	assert.True(t, ran.Load())
}

func TestWithWriteLockAlreadyCanceled(t *testing.T) {
	t.Parallel()

	svc := New(Deps{Logger: zerolog.Nop()})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var ran atomic.Bool
	err := svc.withWriteLock(ctx, func() error {
		ran.Store(true)
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, ran.Load())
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
				if _, err := svc.writeOddsProps(
					ctx,
					game,
					rows,
					now.Add(time.Duration(j)*time.Second),
					false,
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

//go:fix inline
func floatPtr(v float64) *float64 { return new(v) }
