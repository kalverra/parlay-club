package web_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/refresh"
)

func TestSlipEventsTicksPreGameOddsOnlyForOpenPickBoards(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mode   string
		locked bool
		want   bool
	}{
		{name: "open pick board", mode: "pick", want: true},
		{name: "open slip page", mode: "", want: false},
		{name: "locked pick board", mode: "pick", locked: true, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			clock := newWebClock()
			ticks := make(chan int64, 4)
			fixture := newSlipFixtureWithStream(
				t,
				2,
				live.WithClock(clock),
				live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
			)
			if test.locked {
				require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
			}

			server := httptest.NewServer(fixture.handler)
			t.Cleanup(server.Close)

			eventsURL := fmt.Sprintf("%s/slips/%d/events", server.URL, fixture.slip.ID)
			if test.mode != "" {
				eventsURL += "?mode=" + test.mode
			}
			reader := openSSEStream(t, eventsURL)
			assert.Equal(t, "live-state", readSSEFrame(t, reader).event)

			clock.Fire(time.Minute)
			if test.want {
				assert.Equal(t, fixture.week.ID, awaitPreGameTick(t, ticks))
				return
			}
			assertNoPreGameTick(t, ticks)
		})
	}
}

func TestGradedSlipPickStreamNeverTicks(t *testing.T) {
	t.Parallel()

	clock := newWebClock()
	ticks := make(chan int64, 2)
	fixture := newSlipFixtureWithStream(
		t,
		2,
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
	)
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/events?mode=pick", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "event: bye\ndata: {}\n\n", recorder.Body.String())

	clock.Fire(time.Minute)
	assertNoPreGameTick(t, ticks)
}

func TestPickStreamPreGameTickSpendsNoCreditsInsideTheStalenessWindow(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(-3 * time.Hour)
	lines := &countingLinesClient{
		events: []odds.Event{{
			ID:           "evt-401",
			HomeTeam:     "Buffalo Bills",
			AwayTeam:     "Miami Dolphins",
			CommenceTime: kickoff,
		}},
		lines: []odds.Line{{
			EventID:    "evt-401",
			Book:       "draftkings",
			MarketType: odds.MarketSpread,
			Side:       odds.SideTeam,
			Team:       "Buffalo Bills",
			Line:       new(-3.5),
			Price:      -110,
		}},
	}

	clock := newWebClock()
	ticks := make(chan int64, 4)
	var refresher *refresh.Service
	fixture := newSlipFixtureWithStream(
		t,
		2,
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) {
			refresher.KickPickLines(context.Background(), weekID)
			ticks <- weekID
		}),
	)
	addGame(t, fixture, kickoff)
	refresher = refresh.New(refresh.Deps{
		Store:  fixture.store,
		Lines:  lines,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	server := httptest.NewServer(fixture.handler)
	t.Cleanup(server.Close)

	reader := openSSEStream(
		t,
		fmt.Sprintf("%s/slips/%d/events?mode=pick", server.URL, fixture.slip.ID),
	)
	assert.Equal(t, "live-state", readSSEFrame(t, reader).event)

	clock.Fire(time.Minute)
	assert.Equal(t, fixture.week.ID, awaitPreGameTick(t, ticks))
	awaitFreshLines(t, fixture.store)
	assert.Equal(t, int32(1), lines.calls.Load())

	// The same stream asks again inside the 15-minute window: the cached lines
	// stay fresh, so no upstream call happens.
	clock.Fire(time.Minute)
	assert.Equal(t, fixture.week.ID, awaitPreGameTick(t, ticks))
	require.NoError(t, refresher.Shutdown(context.Background()))
	assert.Equal(t, int32(1), lines.calls.Load(), "the staleness window must stop a second buy")
}

// countingLinesClient counts Parlay API game-line fetches so a test can prove a
// tick made no upstream call.
type countingLinesClient struct {
	events []odds.Event
	lines  []odds.Line
	calls  atomic.Int32
}

func (c *countingLinesClient) Events(context.Context) ([]odds.Event, odds.Credits, error) {
	return c.events, odds.Credits{Remaining: 400}, nil
}

func (c *countingLinesClient) Lines(context.Context) ([]odds.Line, odds.Credits, error) {
	c.calls.Add(1)
	return c.lines, odds.Credits{Remaining: 97}, nil
}

// openSSEStream dials an events endpoint and checks the stream headers.
func openSSEStream(t *testing.T, eventsURL string) *bufio.Reader {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, eventsURL, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Logf("close stream body: %v", err)
		}
	})
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))
	return bufio.NewReader(response.Body)
}

type sseFrame struct {
	event string
	data  string
}

// readSSEFrame reads one event frame, skipping ping comments and blank lines.
func readSSEFrame(t *testing.T, reader *bufio.Reader) sseFrame {
	t.Helper()

	var parsed sseFrame
	for {
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if parsed.event != "" || parsed.data != "" {
				return parsed
			}
		case strings.HasPrefix(line, "event:"):
			parsed.event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			parsed.data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
}

// awaitFreshLines waits for the background refresh to commit its sync state,
// so the next tick sees fresh lines.
func awaitFreshLines(t *testing.T, store *db.Store) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for {
		state, err := store.SyncState(t.Context(), refresh.OddsLinesSource)
		if err == nil && !state.FetchedAt.IsZero() {
			return
		}
		require.True(t, time.Now().Before(deadline), "timed out waiting for fresh odds lines")
		time.Sleep(5 * time.Millisecond)
	}
}

func awaitPreGameTick(t *testing.T, ticks <-chan int64) int64 {
	t.Helper()

	select {
	case weekID := <-ticks:
		return weekID
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the pre-game odds tick")
		return 0
	}
}

func assertNoPreGameTick(t *testing.T, ticks <-chan int64) {
	t.Helper()

	select {
	case weekID := <-ticks:
		t.Fatalf("unexpected pre-game odds tick for week %d", weekID)
	case <-time.After(150 * time.Millisecond):
	}
}

// webClock hands out timers the test fires by duration, so stream tests do not
// sleep through their deadlines.
type webClock struct {
	mu     sync.Mutex
	timers []*webTimer
}

func newWebClock() *webClock {
	return &webClock{}
}

func (c *webClock) NewTimer(d time.Duration) live.Timer {
	timer := &webTimer{duration: d, ch: make(chan time.Time, 1)}

	c.mu.Lock()
	c.timers = append(c.timers, timer)
	c.mu.Unlock()

	return timer
}

// Fire fires every running timer with that duration.
func (c *webClock) Fire(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, timer := range c.timers {
		timer.fire(d)
	}
}

type webTimer struct {
	mu       sync.Mutex
	ch       chan time.Time
	duration time.Duration
	stopped  bool
}

var _ live.Timer = (*webTimer)(nil)

func (t *webTimer) C() <-chan time.Time {
	return t.ch
}

func (t *webTimer) Stop() {
	t.mu.Lock()
	t.stopped = true
	t.mu.Unlock()
}

func (t *webTimer) Reset(d time.Duration) {
	t.mu.Lock()
	t.duration = d
	t.stopped = false
	select {
	case <-t.ch:
	default:
	}
	t.mu.Unlock()
}

func (t *webTimer) fire(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.stopped || t.duration != d {
		return
	}
	select {
	case t.ch <- time.Time{}:
	default:
	}
	t.stopped = true
}
