package replay

import (
	"context"
	"errors"
	"sync"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

type cacheKey struct {
	mode    ReplayMode
	groupID int64
	season  int
}

type cacheGen struct {
	global uint64
	group  uint64
	market uint64
}

// Cache memoizes RecordGrades keyed by (groupID, season) until invalidated by
// leg/slip settlement or a sandbox reset. groupID 0 caches global (all-group)
// slips and is invalidated whenever any group is invalidated.
//
// The legacy results page still reads cached SuiteReports through
// GetOrComputeMode until that page is deleted; its entries share the same
// invalidation generations.
type Cache struct {
	mu        sync.RWMutex
	records   map[cacheKey]RecordGrades
	entries   map[cacheKey]SuiteReport
	gen       uint64
	groupGen  map[int64]uint64
	marketGen uint64
}

// NewCache constructs an empty in-memory replay Cache.
func NewCache() *Cache {
	return &Cache{
		records:  make(map[cacheKey]RecordGrades),
		entries:  make(map[cacheKey]SuiteReport),
		groupGen: make(map[int64]uint64),
	}
}

// GetOrCompute returns the cached RecordGrades for (groupID, season), or
// replays the group's settled slips and grades them on a cache miss.
func (c *Cache) GetOrCompute(
	ctx context.Context,
	store *db.Store,
	groupID int64,
	season int,
) (RecordGrades, error) {
	key := cacheKey{groupID: groupID, season: season}

	c.mu.RLock()
	if grades, ok := c.records[key]; ok {
		c.mu.RUnlock()
		return grades, nil
	}
	startGen := cacheGen{
		global: c.gen,
		group:  c.groupGen[groupID],
	}
	c.mu.RUnlock()

	if store == nil {
		return RecordGrades{}, errors.New("replay cache: nil store")
	}

	dataset, err := LoadDataset(ctx, store, ReplayFilter{
		GroupID: groupID,
		Season:  season,
	})
	if err != nil {
		return RecordGrades{}, err
	}
	grades := BuildRecordGrades(dataset)

	c.mu.Lock()
	if c.records == nil {
		c.records = make(map[cacheKey]RecordGrades)
	}
	if c.gen == startGen.global && c.groupGen[groupID] == startGen.group {
		c.records[key] = grades
	}
	c.mu.Unlock()

	return grades, nil
}

// GetOrComputeMode returns the cached SuiteReport for (mode, groupID, season),
// or replays and evaluates the dataset from store on a cache miss. The legacy
// results page is its only caller; the Record Book reads GetOrCompute instead.
func (c *Cache) GetOrComputeMode(
	ctx context.Context,
	store *db.Store,
	mode ReplayMode,
	groupID int64,
	season int,
) (SuiteReport, error) {
	if mode == "" {
		mode = ModeSlips
	}
	if mode == ModeMarket {
		groupID = 0
	}
	key := cacheKey{mode: mode, groupID: groupID, season: season}

	c.mu.RLock()
	if report, ok := c.entries[key]; ok {
		c.mu.RUnlock()
		return report, nil
	}
	startGen := cacheGen{
		global: c.gen,
		group:  c.groupGen[groupID],
		market: c.marketGen,
	}
	c.mu.RUnlock()

	if store == nil {
		return SuiteReport{}, errors.New("replay cache: nil store")
	}

	dataset, err := LoadDataset(ctx, store, ReplayFilter{
		GroupID: groupID,
		Season:  season,
		Mode:    mode,
	})
	if err != nil {
		return SuiteReport{}, err
	}
	report := EvaluateAllEngines(dataset, analyzer.BuiltInEngines())

	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[cacheKey]SuiteReport)
	}
	genMatch := c.gen == startGen.global &&
		((mode == ModeSlips && c.groupGen[groupID] == startGen.group) ||
			(mode == ModeMarket && c.marketGen == startGen.market))
	if genMatch {
		c.entries[key] = report
	}
	c.mu.Unlock()

	return report, nil
}

// InvalidateGroup drops all cached grades for groupID as well as any global
// (groupID 0) entries that aggregate across groups.
func (c *Cache) InvalidateGroup(groupID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.groupGen == nil {
		c.groupGen = make(map[int64]uint64)
	}
	c.groupGen[groupID]++
	if groupID != 0 {
		c.groupGen[0]++
	}
	for key := range c.records {
		if key.groupID == groupID || key.groupID == 0 {
			delete(c.records, key)
		}
	}
	for key := range c.entries {
		if key.mode == ModeSlips && (key.groupID == groupID || key.groupID == 0) {
			delete(c.entries, key)
		}
	}
}

// InvalidateMarket drops all cached ModeMarket suite entries without evicting
// Record Book grades or ModeSlips entries.
func (c *Cache) InvalidateMarket() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.marketGen++
	for key := range c.entries {
		if key.mode == ModeMarket {
			delete(c.entries, key)
		}
	}
}

// InvalidateAll clears every cached entry across all groups and seasons.
func (c *Cache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.gen++
	clear(c.records)
	clear(c.entries)
}
