package live_test

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/live"
)

func TestStreamLiveStateFrameReportsTheServerWindow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		isLive bool
		want   string
	}{
		{name: "live window", isLive: true, want: `{"live":true,"deadlineSec":900}`},
		{name: "idle window", isLive: false, want: `{"live":false,"deadlineSec":180}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var hub live.Hub
			stream := live.NewStream(
				&hub,
				func(int64) bool { return test.isLive },
				live.WithClock(newFakeClock()),
			)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				stream.ServeSlip(w, r, 7, 2026209)
			}))
			t.Cleanup(server.Close)

			client := dial(t, server.URL)
			handshake := readFrame(t, client.reader)
			assert.Equal(t, "live-state", handshake.event)
			assert.JSONEq(t, test.want, handshake.data)
		})
	}
}

func TestStreamPreGameOddsTickFiresOnIntervalWhenEnabled(t *testing.T) {
	t.Parallel()

	var hub live.Hub
	clock := newFakeClock()
	ticks := make(chan int64, 8)
	stream := live.NewStream(
		&hub,
		func(int64) bool { return false },
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stream.ServeSlipWithOptions(w, r, 7, 2026209, live.ServeSlipOptions{PreGameOdds: true})
	}))
	t.Cleanup(server.Close)

	client := dial(t, server.URL)
	assert.Equal(t, "live-state", readFrame(t, client.reader).event)
	assertNoPreGameTick(t, ticks, "the tick must wait for its interval")

	clock.Fire(time.Minute)
	assert.Equal(t, int64(2026209), awaitPreGameTick(t, ticks))
	// Reading the ping proves the loop finished the tick and reset its timer.
	clock.Fire(25 * time.Second)
	assert.Equal(t, "ping", readFrame(t, client.reader).comment)

	clock.Fire(time.Minute)
	assert.Equal(t, int64(2026209), awaitPreGameTick(t, ticks))
	clock.Fire(25 * time.Second)
	assert.Equal(t, "ping", readFrame(t, client.reader).comment)

	clock.Fire(3 * time.Minute)
	bye := readFrame(t, client.reader)
	assert.Equal(t, "bye", bye.event)
	_, err := client.reader.ReadByte()
	require.ErrorIs(t, err, io.EOF, "the server should close the stream after bye")

	clock.Fire(time.Minute)
	assertNoPreGameTick(t, ticks, "bye must stop the pre-game tick")
}

func TestStreamPreGameOddsTickSkippedWithoutTheOption(t *testing.T) {
	t.Parallel()

	var hub live.Hub
	clock := newFakeClock()
	ticks := make(chan int64, 4)
	stream := live.NewStream(
		&hub,
		func(int64) bool { return false },
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stream.ServeSlip(w, r, 7, 2026209)
	}))
	t.Cleanup(server.Close)

	client := dial(t, server.URL)
	assert.Equal(t, "live-state", readFrame(t, client.reader).event)

	clock.Fire(time.Minute)
	assertNoPreGameTick(t, ticks, "a stream without PreGameOdds must not tick")
}

func TestStreamPreGameOddsTickStopsOnDisconnect(t *testing.T) {
	t.Parallel()

	var hub live.Hub
	clock := newFakeClock()
	ticks := make(chan int64, 4)
	done := make(chan struct{})
	stream := live.NewStream(
		&hub,
		func(int64) bool { return false },
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		stream.ServeSlipWithOptions(w, r, 7, 2026209, live.ServeSlipOptions{PreGameOdds: true})
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	assert.Equal(t, "live-state", readFrame(t, reader).event)

	require.NoError(t, resp.Body.Close())
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ServeSlip did not return after client disconnect")
	}

	clock.Fire(time.Minute)
	assertNoPreGameTick(t, ticks, "disconnect must stop the pre-game tick")
}

func TestStreamPreGameOddsTickStopsOnShutdown(t *testing.T) {
	t.Parallel()

	var hub live.Hub
	clock := newFakeClock()
	ticks := make(chan int64, 4)
	done := make(chan struct{})
	stream := live.NewStream(
		&hub,
		func(int64) bool { return false },
		live.WithClock(clock),
		live.WithPreGameOddsTick(time.Minute, func(weekID int64) { ticks <- weekID }),
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		stream.ServeSlipWithOptions(w, r, 7, 2026209, live.ServeSlipOptions{PreGameOdds: true})
	}))
	t.Cleanup(server.Close)

	client := dial(t, server.URL)
	assert.Equal(t, "live-state", readFrame(t, client.reader).event)

	stream.Shutdown()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ServeSlip did not return after Shutdown")
	}

	clock.Fire(time.Minute)
	assertNoPreGameTick(t, ticks, "Shutdown must stop the pre-game tick")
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

func assertNoPreGameTick(t *testing.T, ticks <-chan int64, message string) {
	t.Helper()

	select {
	case weekID := <-ticks:
		t.Fatalf("%s: unexpected pre-game odds tick for week %d", message, weekID)
	case <-time.After(30 * time.Millisecond):
	}
}
