package live

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Stream timing. Pings keep proxies from closing an idle connection. A stream
// for a week with a game close to kickoff lives longer, because that is when
// updates matter most.
const (
	pingEvery       = 25 * time.Second
	idleDeadline    = 3 * time.Minute
	liveDeadline    = 15 * time.Minute
	maxIdleLifetime = 15 * time.Minute
)

// IsLive reports whether weekID has a game that is live or kicks off soon. The
// server supplies the game-aware rule; tests supply a fixed answer.
type IsLive func(weekID int64) bool

// Tick is called on connect and periodically while a live SSE stream is
// open. The server supplies refresh.KickLive.
type Tick func(slipID, weekID int64)

// PreGameTick is called every interval while a stream opened with
// ServeSlipOptions{PreGameOdds: true} remains open. The server supplies a func
// that calls refresh.KickPickLines for weekID.
type PreGameTick func(weekID int64)

// ServeSlipOptions selects optional behavior for one stream. The zero value
// keeps ServeSlip's behavior.
type ServeSlipOptions struct {
	// PreGameOdds runs the configured pre-game odds tick. Callers set it only
	// for an open slip's pick board, where lines may change before kickoff.
	PreGameOdds bool
}

// Clock supplies the stream's timers. Tests substitute one they fire by hand.
type Clock interface {
	NewTimer(time.Duration) Timer
}

// Timer is the part of a timer a stream uses. It matches *time.Timer.
type Timer interface {
	C() <-chan time.Time
	Stop()
	Reset(time.Duration)
}

// Stream serves one SSE connection per slip page. Every event is only a signal:
// the browser refetches the partials it shows, so no per-user HTML travels
// through the hub.
type Stream struct {
	hub              *Hub
	isLive           IsLive
	clock            Clock
	liveTick         Tick
	liveTickEvery    time.Duration
	preGameTick      PreGameTick
	preGameTickEvery time.Duration
	done             chan struct{}
	stop             sync.Once
}

// StreamOption configures a Stream.
type StreamOption func(*Stream)

// WithClock makes the stream take its timers from clock. Tests use it to reach
// the deadlines without waiting.
func WithClock(clock Clock) StreamOption {
	return func(s *Stream) {
		s.clock = clock
	}
}

// WithLiveTick calls fn on connect and every interval while a live SSE stream
// remains open. It does not run when IsLive returns false.
func WithLiveTick(interval time.Duration, fn Tick) StreamOption {
	return func(s *Stream) {
		if interval > 0 && fn != nil {
			s.liveTickEvery = interval
			s.liveTick = fn
		}
	}
}

// WithPreGameOddsTick calls fn every interval while a stream opened with
// ServeSlipOptions{PreGameOdds: true} remains open. It does not fire on
// connect, because opening the pick board already refreshes its lines.
func WithPreGameOddsTick(interval time.Duration, fn PreGameTick) StreamOption {
	return func(s *Stream) {
		if interval > 0 && fn != nil {
			s.preGameTickEvery = interval
			s.preGameTick = fn
		}
	}
}

// NewStream builds a Stream over hub. A nil isLive means no week is in its live
// window.
func NewStream(hub *Hub, isLive IsLive, opts ...StreamOption) *Stream {
	stream := &Stream{hub: hub, isLive: isLive, clock: systemClock{}, done: make(chan struct{})}
	for _, opt := range opts {
		opt(stream)
	}
	return stream
}

// Shutdown ends every open stream. ServeSlip returns without a bye event so the
// browser reconnects to the replacement instance instead of waiting for its tab
// to become visible. It is safe to call more than once.
func (s *Stream) Shutdown() {
	s.stop.Do(func() { close(s.done) })
}

// ServeSlip streams change signals for one slip and its week. It blocks until
// the client goes away, a deadline fires, or the stream shuts down. Both
// deadlines end with a bye event so the client knows to reopen the stream later
// instead of retrying at once. A shutdown ends the stream without a bye so
// EventSource reconnects on its own.
func (s *Stream) ServeSlip(w http.ResponseWriter, r *http.Request, slipID, weekID int64) {
	s.ServeSlipWithOptions(w, r, slipID, weekID, ServeSlipOptions{})
}

// ServeSlipWithOptions is ServeSlip with per-connection options. The first
// frame always reports the stream's state: event: live-state with data
// {"live":<bool>,"deadlineSec":<int>}, so the browser knows which deadline the
// server chose without guessing.
func (s *Stream) ServeSlipWithOptions(
	w http.ResponseWriter,
	r *http.Request,
	slipID, weekID int64,
	opts ServeSlipOptions,
) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	slipUpdates, unsubscribeSlip := s.hub.Subscribe(fmt.Sprintf("slip:%d", slipID))
	defer unsubscribeSlip()
	weekUpdates, unsubscribeWeek := s.hub.Subscribe(fmt.Sprintf("week:%d", weekID))
	defer unsubscribeWeek()

	ping := s.clock.NewTimer(pingEvery)
	defer ping.Stop()

	live := s.isLive != nil && s.isLive(weekID)
	window := deadlineFor(live)
	deadline := s.clock.NewTimer(window)
	defer deadline.Stop()

	var maxDeadline Timer
	var maxDeadlineCh <-chan time.Time
	if !live {
		maxDeadline = s.clock.NewTimer(maxIdleLifetime)
		defer maxDeadline.Stop()
		maxDeadlineCh = maxDeadline.C()
	}

	var liveTick Timer
	var liveTickCh <-chan time.Time
	if live && s.liveTick != nil && s.liveTickEvery > 0 {
		liveTick = s.clock.NewTimer(s.liveTickEvery)
		defer liveTick.Stop()
		liveTickCh = liveTick.C()
	}

	var preGameTick Timer
	var preGameTickCh <-chan time.Time
	if opts.PreGameOdds && s.preGameTick != nil && s.preGameTickEvery > 0 {
		preGameTick = s.clock.NewTimer(s.preGameTickEvery)
		defer preGameTick.Stop()
		preGameTickCh = preGameTick.C()
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	if err := writeFrame(w, flusher, liveStateFrame(live, window)); err != nil {
		return
	}

	select {
	case <-s.done:
		return
	case <-r.Context().Done():
		return
	default:
	}

	if live && s.liveTick != nil {
		s.liveTick(slipID, weekID)
	}

	for {
		select {
		case <-s.done:
			return
		case <-r.Context().Done():
			return
		case <-ping.C():
			ping.Reset(pingEvery)
			if err := writeFrame(w, flusher, ": ping\n\n"); err != nil {
				return
			}
		case <-liveTickCh:
			liveTick.Reset(s.liveTickEvery)
			s.liveTick(slipID, weekID)
		case <-preGameTickCh:
			preGameTick.Reset(s.preGameTickEvery)
			s.preGameTick(weekID)
		case <-slipUpdates:
			if err := writeFrame(w, flusher, "event: slip-updated\ndata: {}\n\n"); err != nil {
				return
			}
			if !live {
				deadline.Reset(idleDeadline)
			}
		case <-weekUpdates:
			if err := writeFrame(w, flusher, "event: board-updated\ndata: {}\n\n"); err != nil {
				return
			}
			if !live {
				deadline.Reset(idleDeadline)
			}
		case <-deadline.C():
			_ = writeFrame(w, flusher, "event: bye\ndata: {}\n\n")
			return
		case <-maxDeadlineCh:
			_ = writeFrame(w, flusher, "event: bye\ndata: {}\n\n")
			return
		}
	}
}

// deadlineFor picks how long a stream may live. A live window is fixed from
// kickoff; otherwise the deadline is an idle timeout that each event resets.
func deadlineFor(live bool) time.Duration {
	if live {
		return liveDeadline
	}
	return idleDeadline
}

// liveStateFrame builds the handshake frame that opens every stream. It tells
// the browser which deadline the server chose, so the client can pause in step
// with the server instead of guessing from a timer of its own.
func liveStateFrame(live bool, window time.Duration) string {
	return fmt.Sprintf(
		"event: live-state\ndata: {\"live\":%t,\"deadlineSec\":%d}\n\n",
		live,
		int(window/time.Second),
	)
}

// writeFrame sends one SSE frame and flushes it so Cloud Run and proxies do not
// hold it back.
func writeFrame(w http.ResponseWriter, flusher http.Flusher, frame string) error {
	if _, err := io.WriteString(w, frame); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// systemClock is the wall-clock Clock used by the server.
type systemClock struct{}

// NewTimer starts a wall-clock timer.
func (systemClock) NewTimer(d time.Duration) Timer {
	return systemTimer{timer: time.NewTimer(d)}
}

// systemTimer adapts *time.Timer to Timer.
type systemTimer struct {
	timer *time.Timer
}

func (t systemTimer) C() <-chan time.Time {
	return t.timer.C
}

func (t systemTimer) Stop() {
	t.timer.Stop()
}

func (t systemTimer) Reset(d time.Duration) {
	t.timer.Reset(d)
}
