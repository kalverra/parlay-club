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

// ServeManyOptions selects optional behavior for a multi-topic stream.
type ServeManyOptions struct {
	// ContinuousLive keeps the stream open without a 15-minute live cutoff while
	// any tracked week is in its live window, winding down to idle deadlines once
	// all tracked weeks leave their live window.
	ContinuousLive bool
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

// ServeMany streams change signals for multiple slips and weeks over one SSE
// connection. Inputs are deduplicated. When both slipIDs and weekIDs are empty,
// the stream emits live-state (live: false) and bye, then returns immediately.
func (s *Stream) ServeMany(
	w http.ResponseWriter,
	r *http.Request,
	slipIDs []int64,
	weekIDs []int64,
	opts ServeManyOptions,
) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	slipIDs = dedupeIDs(slipIDs)
	weekIDs = dedupeIDs(weekIDs)

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	if len(slipIDs) == 0 && len(weekIDs) == 0 {
		if err := writeFrame(w, flusher, liveStateFrame(false, 0)); err != nil {
			return
		}
		_ = writeFrame(w, flusher, "event: bye\ndata: {}\n\n")
		return
	}

	slipUpdates, stopSlips := s.subscribeTopics("slip", slipIDs)
	defer stopSlips()
	weekUpdates, stopWeeks := s.subscribeTopics("week", weekIDs)
	defer stopWeeks()

	ms := newMultiStream(s, w, flusher, weekIDs, opts)
	defer ms.stop()

	if err := writeFrame(w, flusher, liveStateFrame(ms.live, ms.window)); err != nil {
		return
	}
	if ms.closed(r) {
		return
	}
	ms.tickInitial()
	ms.run(r, slipUpdates, weekUpdates)
}

// multiStream holds the timer and live-to-idle state for one ServeMany connection.
type multiStream struct {
	stream        *Stream
	w             http.ResponseWriter
	flusher       http.Flusher
	weekIDs       []int64
	liveWeeks     []int64
	live          bool
	continuous    bool
	window        time.Duration
	ping          Timer
	deadline      Timer
	deadlineCh    <-chan time.Time
	maxDeadline   Timer
	maxDeadlineCh <-chan time.Time
	liveTick      Timer
	liveTickCh    <-chan time.Time
}

func newMultiStream(
	s *Stream,
	w http.ResponseWriter,
	flusher http.Flusher,
	weekIDs []int64,
	opts ServeManyOptions,
) *multiStream {
	liveWeeks := s.liveWeeks(weekIDs)
	live := len(liveWeeks) > 0
	continuous := live && opts.ContinuousLive

	ms := &multiStream{
		stream:     s,
		w:          w,
		flusher:    flusher,
		weekIDs:    weekIDs,
		liveWeeks:  liveWeeks,
		live:       live,
		continuous: continuous,
		ping:       s.clock.NewTimer(pingEvery),
	}
	if !continuous {
		ms.window = deadlineFor(live)
		ms.deadline = s.clock.NewTimer(ms.window)
		ms.deadlineCh = ms.deadline.C()
	}
	if !live {
		ms.maxDeadline = s.clock.NewTimer(maxIdleLifetime)
		ms.maxDeadlineCh = ms.maxDeadline.C()
	}
	if live && s.liveTick != nil && s.liveTickEvery > 0 {
		ms.liveTick = s.clock.NewTimer(s.liveTickEvery)
		ms.liveTickCh = ms.liveTick.C()
	}
	return ms
}

func (ms *multiStream) stop() {
	stopTimer(ms.ping)
	stopTimer(ms.deadline)
	stopTimer(ms.maxDeadline)
	stopTimer(ms.liveTick)
}

func (ms *multiStream) closed(r *http.Request) bool {
	select {
	case <-ms.stream.done:
		return true
	case <-r.Context().Done():
		return true
	default:
		return false
	}
}

func (ms *multiStream) tickInitial() {
	if !ms.live || ms.stream.liveTick == nil {
		return
	}
	for _, weekID := range ms.liveWeeks {
		ms.stream.liveTick(0, weekID)
	}
}

func (ms *multiStream) windDownToIdle() bool {
	stopTimer(ms.liveTick)
	ms.liveTickCh = nil
	if !ms.continuous {
		return true
	}
	ms.live = false
	ms.continuous = false
	if err := writeFrame(ms.w, ms.flusher, liveStateFrame(false, idleDeadline)); err != nil {
		return false
	}
	ms.deadline = ms.stream.clock.NewTimer(idleDeadline)
	ms.deadlineCh = ms.deadline.C()
	ms.maxDeadline = ms.stream.clock.NewTimer(maxIdleLifetime)
	ms.maxDeadlineCh = ms.maxDeadline.C()
	return true
}

func (ms *multiStream) onPing() bool {
	ms.ping.Reset(pingEvery)
	if err := writeFrame(ms.w, ms.flusher, ": ping\n\n"); err != nil {
		return false
	}
	if ms.continuous && ms.liveTickCh == nil && len(ms.stream.liveWeeks(ms.weekIDs)) == 0 {
		return ms.windDownToIdle()
	}
	return true
}

func (ms *multiStream) onLiveTick() bool {
	ms.liveWeeks = ms.stream.liveWeeks(ms.weekIDs)
	if len(ms.liveWeeks) == 0 {
		return ms.windDownToIdle()
	}
	ms.liveTick.Reset(ms.stream.liveTickEvery)
	for _, weekID := range ms.liveWeeks {
		ms.stream.liveTick(0, weekID)
	}
	return true
}

func (ms *multiStream) onUpdate(frame string) bool {
	if err := writeFrame(ms.w, ms.flusher, frame); err != nil {
		return false
	}
	if !ms.live && ms.deadline != nil {
		ms.deadline.Reset(idleDeadline)
	}
	return true
}

func (ms *multiStream) run(r *http.Request, slipUpdates, weekUpdates <-chan struct{}) {
	for {
		select {
		case <-ms.stream.done:
			return
		case <-r.Context().Done():
			return
		case <-ms.ping.C():
			if !ms.onPing() {
				return
			}
		case <-ms.liveTickCh:
			if !ms.onLiveTick() {
				return
			}
		case <-slipUpdates:
			if !ms.onUpdate("event: slip-updated\ndata: {}\n\n") {
				return
			}
		case <-weekUpdates:
			if !ms.onUpdate("event: board-updated\ndata: {}\n\n") {
				return
			}
		case <-ms.deadlineCh:
			_ = writeFrame(ms.w, ms.flusher, "event: bye\ndata: {}\n\n")
			return
		case <-ms.maxDeadlineCh:
			_ = writeFrame(ms.w, ms.flusher, "event: bye\ndata: {}\n\n")
			return
		}
	}
}

func stopTimer(t Timer) {
	if t != nil {
		t.Stop()
	}
}

func (s *Stream) liveWeeks(weekIDs []int64) []int64 {
	if s.isLive == nil {
		return nil
	}
	var active []int64
	for _, weekID := range weekIDs {
		if s.isLive(weekID) {
			active = append(active, weekID)
		}
	}
	return active
}

// subscribeTopics subscribes to "<prefix>:<id>" for each id and merges all
// signals onto a single buffered-1 channel. The returned cleanup func stops all
// forwarders and unsubscribes every topic before returning.
func (s *Stream) subscribeTopics(prefix string, ids []int64) (<-chan struct{}, func()) {
	if len(ids) == 0 {
		return nil, func() {}
	}
	if len(ids) == 1 {
		return s.hub.Subscribe(fmt.Sprintf("%s:%d", prefix, ids[0]))
	}

	merged := make(chan struct{}, 1)
	stop := make(chan struct{})
	unsubs := make([]func(), 0, len(ids))
	var wg sync.WaitGroup

	for _, id := range ids {
		ch, unsub := s.hub.Subscribe(fmt.Sprintf("%s:%d", prefix, id))
		unsubs = append(unsubs, unsub)
		wg.Add(1)
		go func(src <-chan struct{}) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				case <-src:
					select {
					case merged <- struct{}{}:
					default:
					}
				}
			}
		}(ch)
	}

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			close(stop)
			wg.Wait()
			for _, unsub := range unsubs {
				unsub()
			}
		})
	}
	return merged, cleanup
}

func dedupeIDs(ids []int64) []int64 {
	if len(ids) <= 1 {
		return ids
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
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
