package db

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
)

const slowQueryThreshold = 100 * time.Millisecond

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// Store runs the app's hand-written SQL against the database.
type Store struct {
	db          *sql.DB
	readDB      *sql.DB
	readPoolErr error
	tx          *sql.Tx
	txOddsInv   *txOddsInvalidation
	txSigDirty  *atomic.Bool
	oddsCache   *oddsCache
	signalsVer  *atomic.Uint64
	writeSem    chan struct{}
	logger      zerolog.Logger
}

type txOddsInvalidation struct {
	mu      sync.Mutex
	all     bool
	weekIDs map[int64]struct{}
}

func (i *txOddsInvalidation) apply(c *oddsCache) {
	i.mu.Lock()
	all := i.all
	var weeks []int64
	if !all && len(i.weekIDs) > 0 {
		weeks = make([]int64, 0, len(i.weekIDs))
		for w := range i.weekIDs {
			weeks = append(weeks, w)
		}
	}
	i.mu.Unlock()

	if all {
		c.invalidateAll()
	} else if len(weeks) > 0 {
		c.invalidateWeeks(weeks)
	}
}

func (s *Store) markOddsWeeksDirty(weekIDs ...int64) {
	if s.txOddsInv == nil || len(weekIDs) == 0 {
		return
	}
	s.txOddsInv.mu.Lock()
	defer s.txOddsInv.mu.Unlock()
	if s.txOddsInv.all {
		return
	}
	if s.txOddsInv.weekIDs == nil {
		s.txOddsInv.weekIDs = make(map[int64]struct{}, len(weekIDs))
	}
	for _, id := range weekIDs {
		s.txOddsInv.weekIDs[id] = struct{}{}
	}
}

func (s *Store) markOddsAllDirty() {
	if s.txOddsInv == nil {
		return
	}
	s.txOddsInv.mu.Lock()
	s.txOddsInv.all = true
	s.txOddsInv.weekIDs = nil
	s.txOddsInv.mu.Unlock()
}

type cachedWeekOdds struct {
	rows []Odds
}

type oddsCacheToken struct {
	globalEpoch uint64
	weekVer     uint64
}

type oddsCache struct {
	mu          sync.RWMutex
	version     atomic.Uint64
	globalEpoch uint64
	weekVer     map[int64]uint64
	byWeek      map[int64]cachedWeekOdds
}

func newOddsCache() *oddsCache {
	return &oddsCache{
		weekVer: make(map[int64]uint64),
		byWeek:  make(map[int64]cachedWeekOdds),
	}
}

func (c *oddsCache) get(weekID int64) ([]Odds, oddsCacheToken, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	token := oddsCacheToken{
		globalEpoch: c.globalEpoch,
		weekVer:     c.weekVer[weekID],
	}
	entry, ok := c.byWeek[weekID]
	if !ok {
		return nil, token, false
	}
	return entry.rows, token, true
}

func (c *oddsCache) set(weekID int64, token oddsCacheToken, rows []Odds) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.globalEpoch != token.globalEpoch || c.weekVer[weekID] != token.weekVer {
		return
	}
	c.byWeek[weekID] = cachedWeekOdds{rows: slices.Clone(rows)}
}

func (c *oddsCache) invalidateWeeks(weekIDs []int64) {
	if len(weekIDs) == 0 {
		return
	}
	c.mu.Lock()
	c.version.Add(1)
	for _, id := range weekIDs {
		c.weekVer[id]++
		delete(c.byWeek, id)
	}
	c.mu.Unlock()
}

func (c *oddsCache) invalidateAll() {
	c.mu.Lock()
	c.version.Add(1)
	c.globalEpoch++
	clear(c.byWeek)
	c.mu.Unlock()
}

// NewStore wraps database in a Store. For file-backed databases it opens a
// multi-connection query_only=ON read pool alongside the single-writer handle;
// for :memory: databases it reuses the single handle. The caller keeps
// ownership of the writer handle.
func NewStore(database *sql.DB) *Store {
	readDB := database
	var readPoolErr error
	if file := dbFilePath(database); file != "" {
		pool, err := openReadDB(file)
		if err != nil {
			readPoolErr = err
		} else {
			readDB = pool
		}
	}
	return &Store{
		db:          database,
		readDB:      readDB,
		readPoolErr: readPoolErr,
		oddsCache:   newOddsCache(),
		signalsVer:  &atomic.Uint64{},
		writeSem:    make(chan struct{}, 1),
		logger:      zerolog.Nop(),
	}
}

// WithLogger returns a shallow copy of s configured to emit slow-query warnings
// to logger. If opening the separate read pool failed, it logs the fallback once.
func (s *Store) WithLogger(logger zerolog.Logger) *Store {
	if s.readPoolErr != nil {
		logger.Warn().Err(s.readPoolErr).Msg("open sqlite read pool; falling back to writer handle")
	}
	return &Store{
		db:         s.db,
		readDB:     s.readDB,
		tx:         s.tx,
		txOddsInv:  s.txOddsInv,
		txSigDirty: s.txSigDirty,
		oddsCache:  s.oddsCache,
		signalsVer: s.signalsVer,
		writeSem:   s.writeSem,
		logger:     logger,
	}
}

// OddsVersion returns a monotonic counter incremented whenever committed odds
// writes invalidate the in-memory week odds cache.
func (s *Store) OddsVersion() uint64 {
	if s.oddsCache == nil {
		return 0
	}
	return s.oddsCache.version.Load()
}

// SignalsVersion returns a monotonic counter incremented whenever committed
// writes touch any table that shapes analyzer board signals (odds, games,
// weather, injuries, rosters, player game logs, nflverse stats, or sync state).
func (s *Store) SignalsVersion() uint64 {
	v := s.OddsVersion()
	if s.signalsVer != nil {
		v += s.signalsVer.Load()
	}
	return v
}

func (s *Store) bumpSignalsVersion() {
	if s.tx != nil && s.txSigDirty != nil {
		s.txSigDirty.Store(true)
		return
	}
	if s.signalsVer != nil {
		s.signalsVer.Add(1)
	}
}

// Close closes the read pool when the store opened one separate from the
// writer handle. The caller keeps ownership of the writer handle.
func (s *Store) Close() error {
	if s.readDB != nil && s.readDB != s.db {
		return s.readDB.Close()
	}
	return nil
}

// ReadDB returns the read pool, or the writer handle when sharing one handle
// (such as :memory: databases).
func (s *Store) ReadDB() *sql.DB {
	if s.readDB != nil {
		return s.readDB
	}
	return s.db
}

// Tx runs fn in one transaction and commits when fn returns nil. The Store
// passed to fn uses that transaction, and it must not outlive fn. Calling Tx on
// a store already inside a transaction reuses it.
func (s *Store) Tx(ctx context.Context, fn func(*Store) error) error {
	return s.TxNamed(ctx, "tx", fn)
}

// TxNamed runs fn in one transaction labeled with op for slow-transaction
// logs, and commits when fn returns nil. It records lock-wait time (BeginTx)
// separately from execution time (fn + Commit). Calling TxNamed on a store
// already inside a transaction reuses it.
func (s *Store) TxNamed(ctx context.Context, op string, fn func(*Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	if op == "" {
		op = "tx"
	}

	waitStart := time.Now()
	release, err := s.acquireWrite(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer release()

	tx, err := s.db.BeginTx(ctx, nil)
	waitElapsed := time.Since(waitStart)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	execStart := time.Now()
	txStore := &Store{
		db:         s.db,
		readDB:     s.readDB,
		tx:         tx,
		txOddsInv:  &txOddsInvalidation{},
		txSigDirty: &atomic.Bool{},
		oddsCache:  s.oddsCache,
		signalsVer: s.signalsVer,
		writeSem:   s.writeSem,
		logger:     s.logger,
	}
	if err := fn(txStore); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	execElapsed := time.Since(execStart)
	if s.oddsCache != nil && txStore.txOddsInv != nil {
		txStore.txOddsInv.apply(s.oddsCache)
	}
	if s.signalsVer != nil && txStore.txSigDirty != nil && txStore.txSigDirty.Load() {
		s.signalsVer.Add(1)
	}
	if total := waitElapsed + execElapsed; total >= slowQueryThreshold {
		s.logger.Warn().
			Str("op", op).
			Float64("duration_ms", durationMS(total)).
			Float64("wait_ms", durationMS(waitElapsed)).
			Float64("exec_ms", durationMS(execElapsed)).
			Msg("slow sqlite tx")
	}
	return nil
}

// acquireWrite claims the Store's single-writer semaphore so SQLite writers
// wait in FIFO order with context cancellation. Calls already inside a
// transaction (s.tx != nil) are re-entrant and return a no-op release.
func (s *Store) acquireWrite(ctx context.Context) (func(), error) {
	if s.tx != nil || s.writeSem == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.writeSem <- struct{}{}:
		return func() { <-s.writeSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// withWriteLock runs fn while holding the Store's single-writer semaphore.
func (s *Store) withWriteLock(ctx context.Context, fn func() error) error {
	release, err := s.acquireWrite(ctx)
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

// conn returns the transaction in progress, or a write-gated wrapper over the
// writer database when there is none.
func (s *Store) conn() queryer {
	if s.tx != nil {
		return s.tx
	}
	return gatedDB{store: s}
}

// gatedDB wraps the writer *sql.DB so non-transactional ExecContext writes
// serialize through Store.writeSem. Reads and PrepareContext delegate directly.
type gatedDB struct {
	store *Store
}

func (g gatedDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	release, err := g.store.acquireWrite(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return g.store.db.ExecContext(ctx, query, args...)
}

func (g gatedDB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return g.store.db.PrepareContext(ctx, query)
}

func (g gatedDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return g.store.db.QueryContext(ctx, query, args...)
}

func (g gatedDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return g.store.db.QueryRowContext(ctx, query, args...)
}

// readConn returns the transaction in progress, or the read pool when there is none.
func (s *Store) readConn() queryer {
	if s.tx != nil {
		return s.tx
	}
	if s.readDB != nil {
		return s.readDB
	}
	return s.db
}

// queryer is the slice of *sql.DB and *sql.Tx the store's queries use.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func dbFilePath(database *sql.DB) string {
	rows, err := database.QueryContext(context.Background(), "PRAGMA database_list")
	if err != nil {
		return ""
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var seq int
		var name, file string
		if err := rows.Scan(&seq, &name, &file); err != nil {
			return ""
		}
		if name == "main" {
			return file
		}
	}
	return ""
}
