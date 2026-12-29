package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/kalverra/parlay-club/internal/db"
)

const (
	// SnapshotVersion bumps whenever analyzer/eval semantics or the Report
	// JSON schema change, invalidating older persisted rows.
	SnapshotVersion = "v2"

	// MarketScopeKey is the eval_snapshots primary key for the full-slate report.
	MarketScopeKey = "market:all"

	defaultReplayTimeout = 90 * time.Second
	defaultSaveTimeout   = 10 * time.Second
)

// Snapshot holds one cached market-wide evaluation report and its provenance.
type Snapshot struct {
	Report     Report
	Watermark  string
	Version    string
	ComputedAt time.Time
}

// SnapshotCache caches the market-wide eval Report in memory and SQLite so
// HTTP requests never scan the archive.
type SnapshotCache struct {
	mu            sync.RWMutex
	current       *Snapshot
	group         singleflight.Group
	GamePace      time.Duration
	ReplayTimeout time.Duration
	SaveTimeout   time.Duration

	// loadSlate defaults to LoadMarketSlateCached; tests override it to count
	// scans and exercise concurrent singleflight deduplication.
	loadSlate func(context.Context, *db.Store, Filter) (MarketSlate, error)

	// saveSnapshot defaults to store.UpsertEvalSnapshot; tests override it to
	// verify save timeout isolation and parent-context cancellation.
	saveSnapshot func(context.Context, *db.Store, db.EvalSnapshotRow) error
}

// SnapshotCacheOption configures optional behavior on SnapshotCache.
type SnapshotCacheOption func(*SnapshotCache)

// WithGamePace configures the per-final-game pause used during background
// archive replay so concurrent HTTP requests retain CPU and SQLite read-pool
// slots.
func WithGamePace(d time.Duration) SnapshotCacheOption {
	return func(c *SnapshotCache) {
		if d > 0 {
			c.GamePace = d
		}
	}
}

// WithReplayTimeout configures the timeout for reading the watermark and
// replaying the archived market slate.
func WithReplayTimeout(d time.Duration) SnapshotCacheOption {
	return func(c *SnapshotCache) {
		if d > 0 {
			c.ReplayTimeout = d
		}
	}
}

// WithSaveTimeout configures the separate timeout for persisting a computed
// snapshot after replay finishes.
func WithSaveTimeout(d time.Duration) SnapshotCacheOption {
	return func(c *SnapshotCache) {
		if d > 0 {
			c.SaveTimeout = d
		}
	}
}

// NewSnapshotCache creates a SnapshotCache with the given options.
func NewSnapshotCache(opts ...SnapshotCacheOption) *SnapshotCache {
	c := &SnapshotCache{}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Get returns the cached snapshot from memory or SQLite without scanning the
// archive. Missing, version-mismatched, or unreadable persisted rows return
// (nil, false, nil) so callers can render a warming state.
func (c *SnapshotCache) Get(ctx context.Context, store *db.Store) (*Snapshot, bool, error) {
	c.mu.RLock()
	cur := c.current
	c.mu.RUnlock()
	if cur != nil && cur.Version == SnapshotVersion {
		return cur, true, nil
	}
	if store == nil {
		return nil, false, nil
	}

	row, err := store.EvalSnapshot(ctx, MarketScopeKey)
	if errors.Is(err, db.ErrEvalSnapshotNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("eval snapshot cache get: %w", err)
	}
	if row.Version != SnapshotVersion {
		return nil, false, nil
	}

	var report Report
	if unmarshalErr := json.Unmarshal([]byte(row.PayloadJSON), &report); unmarshalErr != nil {
		// Treat schema-drifted or corrupted cached JSON as a cache miss so the
		// caller renders a warming state while background refresh rebuilds.
		return nil, false, nil //nolint:nilerr // intentional degrade to cache miss
	}

	snap := &Snapshot{
		Report:     report,
		Watermark:  row.Watermark,
		Version:    row.Version,
		ComputedAt: row.ComputedAt,
	}
	c.mu.Lock()
	if c.current != nil && c.current.Version == SnapshotVersion {
		snap = c.current
	} else {
		c.current = snap
	}
	c.mu.Unlock()
	return snap, true, nil
}

// RefreshIfStale checks the settled-data watermark and recomputes the market
// snapshot in SQLite and memory when the watermark or SnapshotVersion changed.
// Replay and persistence use separate timeouts derived from ctx so a slow
// replay that completes near its deadline still gets a full save window while
// parent-context cancellation aborts both phases promptly. Concurrent callers
// coalesce via singleflight.
func (c *SnapshotCache) RefreshIfStale(ctx context.Context, store *db.Store, now time.Time) (bool, error) {
	if store == nil {
		return false, errors.New("eval snapshot cache: nil store")
	}
	replayCtx, replayCancel := context.WithTimeout(ctx, c.replayTimeout())
	defer replayCancel()

	watermark, err := store.EvalWatermark(replayCtx)
	if err != nil {
		return false, fmt.Errorf("eval snapshot cache watermark: %w", err)
	}
	if c.isFresh(replayCtx, store, watermark) {
		return false, nil
	}

	res, err, _ := c.group.Do(MarketScopeKey, func() (any, error) {
		wm, err := store.EvalWatermark(replayCtx)
		if err != nil {
			return false, fmt.Errorf("eval snapshot cache watermark: %w", err)
		}
		if c.isFresh(replayCtx, store, wm) {
			return false, nil
		}

		loader := c.loadSlate
		if loader == nil {
			loader = LoadMarketSlateCached
		}
		report, err := func() (Report, error) {
			slate, loadErr := loader(replayCtx, store, Filter{GamePace: c.GamePace})
			if loadErr != nil {
				return Report{}, fmt.Errorf("eval snapshot cache load slate: %w", loadErr)
			}
			rep, evalErr := EvaluateSlateWithContext(
				replayCtx,
				slate,
				Options{MinPairSamples: DefaultMinPairSamples},
			)
			if evalErr != nil {
				return Report{}, fmt.Errorf("eval snapshot cache evaluate slate: %w", evalErr)
			}
			return rep, nil
		}()
		replayCancel()
		if err != nil {
			return false, err
		}
		payload, err := json.Marshal(report)
		if err != nil {
			return false, fmt.Errorf("eval snapshot cache marshal: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return false, fmt.Errorf("eval snapshot cache upsert: %w", err)
		}

		computedAt := now.UTC()
		if now.IsZero() {
			computedAt = time.Now().UTC()
		}
		saveCtx, saveCancel := context.WithTimeout(ctx, c.saveTimeout())
		defer saveCancel()
		saver := c.saveSnapshot
		if saver == nil {
			saver = func(sctx context.Context, s *db.Store, row db.EvalSnapshotRow) error {
				return s.UpsertEvalSnapshot(sctx, row)
			}
		}
		if err := saver(saveCtx, store, db.EvalSnapshotRow{
			ScopeKey:    MarketScopeKey,
			Watermark:   wm,
			Version:     SnapshotVersion,
			PayloadJSON: string(payload),
			ComputedAt:  computedAt,
		}); err != nil {
			return false, fmt.Errorf("eval snapshot cache upsert: %w", err)
		}

		snap := &Snapshot{
			Report:     report,
			Watermark:  wm,
			Version:    SnapshotVersion,
			ComputedAt: computedAt,
		}
		c.mu.Lock()
		c.current = snap
		c.mu.Unlock()
		return true, nil
	})
	if err != nil {
		return false, err
	}
	rebuilt, _ := res.(bool)
	return rebuilt, nil
}

// Invalidate clears the in-memory snapshot so the next read or refresh
// reloads from SQLite.
func (c *SnapshotCache) Invalidate() {
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
}

func (c *SnapshotCache) replayTimeout() time.Duration {
	if c.ReplayTimeout > 0 {
		return c.ReplayTimeout
	}
	return defaultReplayTimeout
}

func (c *SnapshotCache) saveTimeout() time.Duration {
	if c.SaveTimeout > 0 {
		return c.SaveTimeout
	}
	return defaultSaveTimeout
}

func (c *SnapshotCache) isFresh(ctx context.Context, store *db.Store, watermark string) bool {
	c.mu.RLock()
	cur := c.current
	c.mu.RUnlock()
	if cur != nil && cur.Version == SnapshotVersion && cur.Watermark == watermark {
		return true
	}
	if cur != nil {
		return false
	}

	// On a cold start before Get has been called, reuse a matching persisted
	// snapshot from SQLite instead of rescanning the archive.
	row, err := store.EvalSnapshot(ctx, MarketScopeKey)
	if err != nil || row.Version != SnapshotVersion || row.Watermark != watermark {
		return false
	}
	var report Report
	if err := json.Unmarshal([]byte(row.PayloadJSON), &report); err != nil {
		return false
	}
	snap := &Snapshot{
		Report:     report,
		Watermark:  row.Watermark,
		Version:    row.Version,
		ComputedAt: row.ComputedAt,
	}
	c.mu.Lock()
	if c.current == nil {
		c.current = snap
	}
	c.mu.Unlock()
	return true
}
