package board

import (
	"context"
	"hash/fnv"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

const (
	gameBoardCacheTTL      = 5 * time.Minute
	maxGameCacheEntries    = 64
	maxStarterCacheEntries = 64 // Cleared on overflow, matching the game board cache.
)

// Loader owns OddsVersion-keyed week and game board caching, viewer-isolated
// row assembly, and scoped single-game board loading over a db.Store.
type Loader struct {
	store        *db.Store
	cache        weekBoardCache
	signalsCache weekSignalsCache
	gameCache    gameBoardCache
	starterCache starterBaseCache
	openings     openingCache
}

// NewLoader constructs a board Loader backed by store.
func NewLoader(store *db.Store) *Loader {
	return &Loader{store: store}
}

// CacheStats returns cumulative week-board cache hit and miss counts.
func (l *Loader) CacheStats() (hits, misses uint64) {
	return l.cache.hits.Load(), l.cache.misses.Load()
}

// GameCacheStats returns cumulative per-game board cache hit and miss counts.
func (l *Loader) GameCacheStats() (hits, misses uint64) {
	return l.gameCache.hits.Load(), l.gameCache.misses.Load()
}

// StarterCacheStats returns cumulative starter-base cache hit and miss counts.
func (l *Loader) StarterCacheStats() (hits, misses uint64) {
	return l.starterCache.hits.Load(), l.starterCache.misses.Load()
}

// WeekSignalsCacheStats returns cumulative scored week-signals cache hit and
// miss counts.
func (l *Loader) WeekSignalsCacheStats() (hits, misses uint64) {
	return l.signalsCache.hits.Load(), l.signalsCache.misses.Load()
}

// WeekRequest configures a cached week-board load.
type WeekRequest struct {
	WeekID      int64
	AllGames    []db.Game         // optional; loaded via GamesForWeek when nil
	Games       []db.Game         // scoped subset to return; defaults to AllGames
	Roster      []db.RosterPlayer // optional; reused when covering AllGames
	HomeBook    string
	Mine        []db.Leg
	Now         time.Time // zero keeps started games
	IncludeAlts bool
	WithSignals bool
}

// WeekBoard holds viewer-isolated board rows and optional analyzer signals for
// a week request.
//
// Games, Stats, TeamEPA, and PlayerUsage may be backed by the week-signals
// cache and must be treated as read-only by callers.
type WeekBoard struct {
	Rows        []Row
	Games       map[string]analyzer.Game
	Stats       map[string]analyzer.PlayerStats
	TeamEPA     map[string]*analyzer.TeamDefenseProfile
	PlayerUsage map[string]*analyzer.PlayerUsage
}

// GameRequest configures a scoped single-game board load that bypasses the
// week board cache and full-week odds/roster queries.
type GameRequest struct {
	GameID      string
	Game        *db.Game // optional; skips GameByID when already loaded
	HomeBook    string
	Mine        []db.Leg
	Now         time.Time // zero keeps started game (e.g., game props)
	IncludeAlts bool
	WithSignals bool
	// Cross-game slip-leg signal invariant: when a slip has legs in other games,
	// SignalGames provides the slip's eligible games and SlipLegs supplies their
	// player IDs so LoadBoardSignals covers every slip game and leg player.
	SignalGames []db.Game
	SlipLegs    []db.Leg
}

// GameBoard holds the loaded game, raw scoped odds/roster, built rows, and
// optional analyzer signals for a single-game request.
//
// Odds, Roster, Games, Stats, TeamEPA, and PlayerUsage may be backed by the
// per-game cache and must be treated as read-only by callers.
type GameBoard struct {
	Game        db.Game
	Odds        []db.Odds
	Roster      []db.RosterPlayer
	Rows        []Row
	Games       map[string]analyzer.Game
	Stats       map[string]analyzer.PlayerStats
	TeamEPA     map[string]*analyzer.TeamDefenseProfile
	PlayerUsage map[string]*analyzer.PlayerUsage
}

type gameCacheKey struct {
	gameID      string
	homeBook    string
	includeAlts bool
	withSignals bool
}

type gameCacheEntry struct {
	version  uint64
	cachedAt time.Time
	game     db.Game
	odds     []db.Odds
	roster   []db.RosterPlayer
	rows     []Row // viewer-independent rows (Picked == 0), scored when withSignals is true
	games    map[string]analyzer.Game
	stats    map[string]analyzer.PlayerStats
	teamEPA  map[string]*analyzer.TeamDefenseProfile
	usage    map[string]*analyzer.PlayerUsage
}

type gameBoardCache struct {
	mu      sync.RWMutex
	version uint64
	entries map[gameCacheKey]gameCacheEntry
	hits    atomic.Uint64
	misses  atomic.Uint64
}

func (c *gameBoardCache) get(key gameCacheKey, version uint64, now time.Time, game *db.Game) (gameCacheEntry, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || entry.version != version {
		c.misses.Add(1)
		return gameCacheEntry{}, false
	}
	if !now.IsZero() && (now.Before(entry.cachedAt) || now.Sub(entry.cachedAt) >= gameBoardCacheTTL) {
		c.misses.Add(1)
		return gameCacheEntry{}, false
	}
	if game != nil && (entry.game.Status != game.Status || !entry.game.UpdatedAt.Equal(game.UpdatedAt)) {
		c.misses.Add(1)
		return gameCacheEntry{}, false
	}
	c.hits.Add(1)
	return entry, true
}

func (c *gameBoardCache) set(key gameCacheKey, entry gameCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry.version < c.version {
		return
	}
	if c.entries == nil {
		c.entries = make(map[gameCacheKey]gameCacheEntry)
	}
	if c.version != entry.version {
		clear(c.entries)
		c.version = entry.version
	}
	if len(c.entries) >= maxGameCacheEntries {
		clear(c.entries)
	}
	if existing, ok := c.entries[key]; ok && existing.version == entry.version {
		if entry.game.UpdatedAt.Before(existing.game.UpdatedAt) {
			return
		}
		sameMeta := entry.game.Status == existing.game.Status && entry.game.UpdatedAt.Equal(existing.game.UpdatedAt)
		if sameMeta && !entry.cachedAt.After(existing.cachedAt) {
			return
		}
	}
	c.entries[key] = entry
}

// openingCache memoizes FirstSeenOddsForWeek by week and Store.OddsVersion so
// opening quotes cost one indexed query per week per odds version.
type openingCache struct {
	mu      sync.RWMutex
	version uint64
	entries map[int64][]db.Odds
}

func (c *openingCache) get(weekID int64, version uint64) ([]db.Odds, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.version != version {
		return nil, false
	}
	odds, ok := c.entries[weekID]
	return odds, ok
}

func (c *openingCache) set(weekID int64, version uint64, odds []db.Odds) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version < c.version {
		return
	}
	if c.entries == nil {
		c.entries = make(map[int64][]db.Odds)
	}
	if c.version != version {
		clear(c.entries)
		c.version = version
	}
	c.entries[weekID] = odds
}

type weekCacheKey struct {
	weekID      int64
	homeBook    string
	includeAlts bool
}

type weekCacheEntry struct {
	version uint64
	rows    []Row
}

type weekBoardCache struct {
	mu      sync.RWMutex
	entries map[weekCacheKey]weekCacheEntry
	hits    atomic.Uint64
	misses  atomic.Uint64
}

func (c *weekBoardCache) get(key weekCacheKey, version uint64) ([]Row, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || entry.version != version {
		c.misses.Add(1)
		return nil, false
	}
	c.hits.Add(1)
	return entry.rows, true
}

func (c *weekBoardCache) set(key weekCacheKey, version uint64, rows []Row) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[weekCacheKey]weekCacheEntry)
	}
	if existing, ok := c.entries[key]; ok && existing.version >= version {
		return
	}
	c.entries[key] = weekCacheEntry{
		version: version,
		rows:    rows,
	}
}

type weekSignalsEntry struct {
	signalsVersion  uint64
	cachedAt        time.Time
	earliestKickoff time.Time
	scoredRows      []Row
	games           map[string]analyzer.Game
	stats           map[string]analyzer.PlayerStats
	teamEPA         map[string]*analyzer.TeamDefenseProfile
	playerUsage     map[string]*analyzer.PlayerUsage
}

type weekSignalsCache struct {
	mu      sync.RWMutex
	version uint64
	entries map[weekCacheKey]weekSignalsEntry
	hits    atomic.Uint64
	misses  atomic.Uint64
}

func (c *weekSignalsCache) get(key weekCacheKey, signalsVersion uint64, now time.Time) (weekSignalsEntry, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || entry.signalsVersion != signalsVersion {
		c.misses.Add(1)
		return weekSignalsEntry{}, false
	}
	if !now.IsZero() && (now.Before(entry.cachedAt) || now.Sub(entry.cachedAt) >= gameBoardCacheTTL) {
		c.misses.Add(1)
		return weekSignalsEntry{}, false
	}
	if !now.IsZero() && !entry.earliestKickoff.IsZero() && !now.Before(entry.earliestKickoff) {
		c.misses.Add(1)
		return weekSignalsEntry{}, false
	}
	c.hits.Add(1)
	return entry, true
}

func (c *weekSignalsCache) set(key weekCacheKey, entry weekSignalsEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry.signalsVersion < c.version {
		return
	}
	if c.entries == nil {
		c.entries = make(map[weekCacheKey]weekSignalsEntry)
	}
	if c.version != entry.signalsVersion {
		clear(c.entries)
		c.version = entry.signalsVersion
	}
	c.entries[key] = entry
}

func earliestUpcomingGameKickoff(games []db.Game, now time.Time) time.Time {
	var earliest time.Time
	for _, g := range games {
		if g.Kickoff.IsZero() || (!now.IsZero() && !g.Kickoff.After(now)) {
			continue
		}
		if earliest.IsZero() || g.Kickoff.Before(earliest) {
			earliest = g.Kickoff
		}
	}
	return earliest
}

func filterAnalyzerGames(all map[string]analyzer.Game, allGames, games []db.Game) map[string]analyzer.Game {
	if len(all) == 0 || len(games) >= len(allGames) {
		return all
	}
	out := make(map[string]analyzer.Game, len(games))
	for _, g := range games {
		if ag, ok := all[g.ID]; ok {
			out[g.ID] = ag
		}
	}
	return out
}

type starterCacheKey struct {
	weekID       int64
	scopeKey     string // sorted eligible game IDs hash, or a single gameID
	lockedGameID string
	homeBook     string
	sameGame     bool
	maxLegs      int
	maxBases     int
}

type starterCacheEntry struct {
	version         uint64
	earliestKickoff time.Time
	bases           []StarterBase
}

type starterBaseCache struct {
	mu      sync.RWMutex
	version uint64
	entries map[starterCacheKey]starterCacheEntry
	hits    atomic.Uint64
	misses  atomic.Uint64
}

func (c *starterBaseCache) get(key starterCacheKey, version uint64, now time.Time) (starterCacheEntry, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || entry.version != version {
		c.misses.Add(1)
		return starterCacheEntry{}, false
	}
	if !entry.earliestKickoff.IsZero() && !now.Before(entry.earliestKickoff) {
		c.misses.Add(1)
		return starterCacheEntry{}, false
	}
	c.hits.Add(1)
	return entry, true
}

func (c *starterBaseCache) set(key starterCacheKey, entry starterCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry.version < c.version {
		return
	}
	if c.entries == nil {
		c.entries = make(map[starterCacheKey]starterCacheEntry)
	}
	if c.version != entry.version {
		clear(c.entries)
		c.version = entry.version
	}
	if len(c.entries) >= maxStarterCacheEntries {
		clear(c.entries)
	}
	c.entries[key] = entry
}

// StarterRequest configures a starter-base shelf load over already-loaded board
// rows and analyzer games.
type StarterRequest struct {
	WeekID   int64
	HomeBook string
	Now      time.Time
	Rows     []Row
	Games    map[string]analyzer.Game
	Options  StarterBaseOptions
}

// LoadStarterBases builds deterministic starter parlay bases for req. It
// memoizes unconstrained requests keyed by week, scoped and locked games, home
// book, and shelf shape, invalidating entries when Store.OddsVersion advances
// or a scoped game's kickoff arrives. Requests with existing slip legs, Versus
// leg or ticket bounds, a locked leg count, an active Boost goal, or
// viewer-picked rows bypass the cache.
func (l *Loader) LoadStarterBases(req StarterRequest) []StarterBase {
	if len(req.Rows) == 0 || len(req.Games) == 0 {
		return nil
	}
	if !starterRequestCacheable(req) {
		return BuildStarterBases(req.Rows, req.Games, req.Options)
	}
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	version := l.store.SignalsVersion()
	key := starterCacheKey{
		weekID:       req.WeekID,
		scopeKey:     starterScopeKey(req.Games, req.Rows),
		lockedGameID: strings.TrimSpace(req.Options.LockedGameID),
		homeBook:     req.HomeBook,
		sameGame:     req.Options.SameGameOnly,
		maxLegs:      req.Options.MaxLegs,
		maxBases:     resolveLimit(req.Options.MaxBases, defaultStarterMaxBases),
	}
	if entry, ok := l.starterCache.get(key, version, now); ok {
		return slices.Clone(entry.bases)
	}
	bases := BuildStarterBases(req.Rows, req.Games, req.Options)
	if l.store.SignalsVersion() == version {
		l.starterCache.set(key, starterCacheEntry{
			version:         version,
			earliestKickoff: starterEarliestKickoff(req.Rows, req.Games, now),
			bases:           slices.Clone(bases),
		})
	}
	return bases
}

func starterRequestCacheable(req StarterRequest) bool {
	opts := req.Options
	if len(opts.SlipLegs) > 0 || opts.ExactLegs > 0 {
		return false
	}
	if opts.MinHitPct > 0 || opts.MaxHitPct > 0 ||
		opts.TicketMinHitPct > 0 || opts.TicketMaxHitPct > 0 {
		return false
	}
	if opts.Boost != nil && opts.Boost.Active() {
		return false
	}
	for _, row := range req.Rows {
		if row.Picked != 0 {
			return false
		}
	}
	return true
}

func starterScopeKey(games map[string]analyzer.Game, rows []Row) string {
	seen := make(map[string]struct{}, len(games))
	ids := make([]string, 0, len(games))
	for id := range games {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		for _, row := range rows {
			if row.GameID == "" {
				continue
			}
			if _, ok := seen[row.GameID]; ok {
				continue
			}
			seen[row.GameID] = struct{}{}
			ids = append(ids, row.GameID)
		}
	}
	slices.Sort(ids)
	if len(ids) == 1 {
		return ids[0]
	}
	h := fnv.New64a()
	for _, id := range ids {
		_, _ = h.Write([]byte(id))
		_, _ = h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 16)
}

func starterEarliestKickoff(rows []Row, games map[string]analyzer.Game, now time.Time) time.Time {
	var earliest time.Time
	consider := func(kickoff time.Time) {
		if kickoff.IsZero() || !kickoff.After(now) {
			return
		}
		if earliest.IsZero() || kickoff.Before(earliest) {
			earliest = kickoff
		}
	}
	for _, game := range games {
		consider(game.Kickoff)
	}
	for _, row := range rows {
		consider(row.Kickoff)
	}
	return earliest
}

// firstSeenOdds returns the week's cached first-seen pre-kickoff quotes.
func (l *Loader) firstSeenOdds(ctx context.Context, weekID int64) ([]db.Odds, error) {
	version := l.store.OddsVersion()
	if cached, ok := l.openings.get(weekID, version); ok {
		return cached, nil
	}
	odds, err := l.store.FirstSeenOddsForWeek(ctx, weekID)
	if err != nil {
		return nil, err
	}
	if l.store.OddsVersion() == version {
		l.openings.set(weekID, version, odds)
	}
	return odds, nil
}

// LoadWeek returns viewer-isolated dual-book rows for req.Games (or all games
// in req.WeekID when req.Games is nil), reusing cached viewer-independent base
// rows keyed by (weekID, homeBook, includeAlts) and Store.OddsVersion().
func (l *Loader) LoadWeek(ctx context.Context, req WeekRequest) (WeekBoard, error) {
	allGames := req.AllGames
	if allGames == nil {
		loaded, err := l.store.GamesForWeek(ctx, req.WeekID)
		if err != nil {
			return WeekBoard{}, err
		}
		allGames = loaded
	}
	games := req.Games
	if games == nil {
		games = allGames
	}
	if len(games) == 0 {
		return WeekBoard{}, nil
	}

	version := l.store.OddsVersion()
	key := weekCacheKey{
		weekID:      req.WeekID,
		homeBook:    req.HomeBook,
		includeAlts: req.IncludeAlts,
	}
	baseRows, ok := l.cache.get(key, version)
	if !ok {
		odds, err := l.store.OddsForWeek(ctx, req.WeekID)
		if err != nil {
			return WeekBoard{}, err
		}
		baseRoster := req.Roster
		if baseRoster == nil || len(games) < len(allGames) {
			baseRoster, err = l.store.RosterForTeams(ctx, weekTeams(allGames))
			if err != nil {
				return WeekBoard{}, err
			}
		}
		opening, err := l.firstSeenOdds(ctx, req.WeekID)
		if err != nil {
			return WeekBoard{}, err
		}
		if req.IncludeAlts {
			baseRows = BuildDualBookWithAlts(allGames, odds, baseRoster, req.HomeBook, nil, time.Time{})
		} else {
			baseRows = BuildDualBook(allGames, odds, baseRoster, req.HomeBook, nil, time.Time{})
		}
		attachOpeningQuotes(baseRows, opening, req.HomeBook)
		if l.store.OddsVersion() == version {
			l.cache.set(key, version, baseRows)
		}
	}

	if req.WithSignals {
		cacheNow := req.Now
		if cacheNow.IsZero() {
			cacheNow = time.Now()
		}
		sigVersion := l.store.SignalsVersion()
		if entry, hit := l.signalsCache.get(key, sigVersion, cacheNow); hit {
			rows := filterWeekRows(entry.scoredRows, allGames, games, req.Now)
			OverlayMine(rows, req.Mine)
			return WeekBoard{
				Rows:        rows,
				Games:       filterAnalyzerGames(entry.games, allGames, games),
				Stats:       entry.stats,
				TeamEPA:     entry.teamEPA,
				PlayerUsage: entry.playerUsage,
			}, nil
		}

		// Score and cache allGames once so every scoped slip, dock, tray,
		// slate, and signals view in this week shares one signal load.
		scoredBase := slices.Clone(baseRows)
		var sig analyzer.BoardSignals
		if len(scoredBase) > 0 {
			playerIDs := collectPlayerIDs(scoredBase, nil)
			sig = analyzer.LoadBoardSignalsDetailed(
				ctx, l.store, cacheNow, req.WeekID, allGames, playerIDs,
				analyzer.BoardSignalsOptions{},
			)
			scoredBase = ScoreRowsWithStats(scoredBase, sig.Games, sig.Stats)
		}
		if l.store.SignalsVersion() == sigVersion {
			l.signalsCache.set(key, weekSignalsEntry{
				signalsVersion:  sigVersion,
				cachedAt:        cacheNow,
				earliestKickoff: earliestUpcomingGameKickoff(allGames, cacheNow),
				scoredRows:      scoredBase,
				games:           sig.Games,
				stats:           sig.Stats,
				teamEPA:         sig.TeamEPA,
				playerUsage:     sig.PlayerUsage,
			})
		}
		rows := filterWeekRows(scoredBase, allGames, games, req.Now)
		OverlayMine(rows, req.Mine)
		return WeekBoard{
			Rows:        rows,
			Games:       filterAnalyzerGames(sig.Games, allGames, games),
			Stats:       sig.Stats,
			TeamEPA:     sig.TeamEPA,
			PlayerUsage: sig.PlayerUsage,
		}, nil
	}

	rows := filterWeekRows(baseRows, allGames, games, req.Now)
	OverlayMine(rows, req.Mine)
	return WeekBoard{Rows: rows}, nil
}

// LoadGame loads one game's odds, two-team roster, viewer-independent rows, and
// optional analyzer signals using an OddsVersion-keyed and TTL-bounded per-game
// cache, then filters by req.Now and overlays req.Mine on a shallow copy. It
// never reads or mutates the week board cache.
func (l *Loader) LoadGame(ctx context.Context, req GameRequest) (GameBoard, error) {
	var game db.Game
	if req.Game != nil {
		game = *req.Game
	} else {
		loaded, err := l.store.GameByID(ctx, req.GameID)
		if err != nil {
			return GameBoard{}, err
		}
		game = loaded
	}

	version := l.store.OddsVersion()
	if req.WithSignals {
		version = l.store.SignalsVersion()
	}
	key := gameCacheKey{
		gameID:      game.ID,
		homeBook:    req.HomeBook,
		includeAlts: req.IncludeAlts,
		withSignals: req.WithSignals,
	}
	cacheNow := req.Now
	if cacheNow.IsZero() {
		cacheNow = time.Now()
	}

	entry, ok := l.gameCache.get(key, version, cacheNow, &game)
	if !ok {
		odds, err := l.store.OddsForGame(ctx, game.ID)
		if err != nil {
			return GameBoard{}, err
		}
		roster, err := l.store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam})
		if err != nil {
			return GameBoard{}, err
		}

		gameSlice := []db.Game{game}
		var baseRows []Row
		if req.IncludeAlts {
			baseRows = BuildDualBookWithAlts(gameSlice, odds, roster, req.HomeBook, nil, time.Time{})
		} else {
			baseRows = BuildDualBook(gameSlice, odds, roster, req.HomeBook, nil, time.Time{})
		}
		var opening []db.Odds
		if game.WeekID != 0 {
			opening, err = l.firstSeenOdds(ctx, game.WeekID)
			if err != nil {
				return GameBoard{}, err
			}
			attachOpeningQuotes(baseRows, opening, req.HomeBook)
		}

		entry = gameCacheEntry{
			version:  version,
			cachedAt: cacheNow,
			game:     game,
			odds:     odds,
			roster:   roster,
			rows:     baseRows,
		}
		if req.WithSignals && len(baseRows) > 0 {
			playerIDs := collectPlayerIDs(baseRows, nil)
			sig := analyzer.LoadBoardSignalsDetailed(
				ctx, l.store, cacheNow, game.WeekID, gameSlice, playerIDs,
				analyzer.BoardSignalsOptions{
					Odds:         odds,
					OddsGameID:   game.ID,
					Roster:       roster,
					RosterGameID: game.ID,
				},
			)
			entry.rows = ScoreRowsWithStats(baseRows, sig.Games, sig.Stats)
			entry.games = sig.Games
			entry.stats = sig.Stats
			entry.teamEPA = sig.TeamEPA
			entry.usage = sig.PlayerUsage
		}
		currentVersion := l.store.OddsVersion()
		if req.WithSignals {
			currentVersion = l.store.SignalsVersion()
		}
		if currentVersion == version {
			l.gameCache.set(key, entry)
		}
	}

	rows := filterGameRows(entry.rows, req.Now)
	OverlayMine(rows, req.Mine)

	out := GameBoard{
		Game:        entry.game,
		Odds:        entry.odds,
		Roster:      entry.roster,
		Rows:        rows,
		Games:       entry.games,
		Stats:       entry.stats,
		TeamEPA:     entry.teamEPA,
		PlayerUsage: entry.usage,
	}
	if req.WithSignals && (len(req.SignalGames) > 0 || len(req.SlipLegs) > 0) {
		extraGames, extraPlayers := extraSlipSignals(game.ID, entry.rows, req.SignalGames, req.SlipLegs)
		if len(extraGames) > 0 || len(extraPlayers) > 0 {
			extra := analyzer.LoadBoardSignalsDetailed(
				ctx, l.store, cacheNow, game.WeekID, extraGames, extraPlayers,
				analyzer.BoardSignalsOptions{SkipWeekCache: true},
			)
			out.Games = mergeMaps(out.Games, extra.Games)
			out.Stats = mergeMaps(out.Stats, extra.Stats)
			out.PlayerUsage = mergeMaps(out.PlayerUsage, extra.PlayerUsage)
			if out.TeamEPA == nil && extra.TeamEPA != nil {
				out.TeamEPA = extra.TeamEPA
			}
		}
	}
	return out, nil
}

func filterGameRows(baseRows []Row, now time.Time) []Row {
	rows := make([]Row, 0, len(baseRows))
	for _, row := range baseRows {
		if !now.IsZero() && !now.Before(row.Kickoff) {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func extraSlipSignals(
	primaryGameID string,
	baseRows []Row,
	signalGames []db.Game,
	slipLegs []db.Leg,
) ([]db.Game, []string) {
	var extraGames []db.Game
	for _, g := range signalGames {
		if g.ID != primaryGameID {
			extraGames = append(extraGames, g)
		}
	}
	var extraPlayers []string
	if len(slipLegs) > 0 {
		covered := make(map[string]struct{}, len(baseRows))
		for _, row := range baseRows {
			if row.PlayerID != "" {
				covered[row.PlayerID] = struct{}{}
			}
		}
		for _, leg := range slipLegs {
			if leg.PlayerID == nil || *leg.PlayerID == "" {
				continue
			}
			id := *leg.PlayerID
			if _, ok := covered[id]; ok {
				continue
			}
			covered[id] = struct{}{}
			extraPlayers = append(extraPlayers, id)
		}
	}
	return extraGames, extraPlayers
}

func mergeMaps[K comparable, V any](base, extra map[K]V) map[K]V {
	if len(extra) == 0 {
		return base
	}
	merged := make(map[K]V, len(base)+len(extra))
	maps.Copy(merged, base)
	maps.Copy(merged, extra)
	return merged
}

func filterWeekRows(baseRows []Row, allGames, games []db.Game, now time.Time) []Row {
	var allowed map[string]struct{}
	if len(games) < len(allGames) {
		allowed = make(map[string]struct{}, len(games))
		for _, g := range games {
			allowed[g.ID] = struct{}{}
		}
	}
	rows := make([]Row, 0, len(baseRows))
	for _, row := range baseRows {
		if allowed != nil {
			if _, ok := allowed[row.GameID]; !ok {
				continue
			}
		}
		if !now.IsZero() && !now.Before(row.Kickoff) {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func collectPlayerIDs(rows []Row, slipLegs []db.Leg) []string {
	playerIDs := make([]string, 0, len(rows)+len(slipLegs))
	for _, row := range rows {
		if row.PlayerID != "" {
			playerIDs = append(playerIDs, row.PlayerID)
		}
	}
	for _, leg := range slipLegs {
		if leg.PlayerID != nil && *leg.PlayerID != "" {
			playerIDs = append(playerIDs, *leg.PlayerID)
		}
	}
	return playerIDs
}

func weekTeams(games []db.Game) []string {
	seen := make(map[string]bool, len(games)*2)
	teams := make([]string, 0, len(games)*2)
	for _, game := range games {
		for _, team := range []string{game.AwayTeam, game.HomeTeam} {
			if team == "" || seen[team] {
				continue
			}
			seen[team] = true
			teams = append(teams, team)
		}
	}
	return teams
}

type openingQuoteKey struct {
	gameID, book, market, team, player, side string
}

func openingKeyForOdds(row db.Odds) openingQuoteKey {
	return openingQuoteKey{
		gameID: row.GameID,
		book:   db.NormalizeBook(row.Book),
		market: strings.ToUpper(strings.TrimSpace(row.MarketType)),
		team:   strings.ToUpper(strings.TrimSpace(row.Team)),
		player: db.NormalizePlayerName(row.PlayerName),
		side:   strings.ToUpper(strings.TrimSpace(row.Side)),
	}
}

// attachOpeningQuotes copies the first-seen pre-kickoff quote for each primary
// row's primary book onto the row. Alternate rows and rows with no stored
// opening snapshot stay untouched.
func attachOpeningQuotes(rows []Row, opening []db.Odds, homeBook string) {
	if len(rows) == 0 || len(opening) == 0 {
		return
	}
	byKey := make(map[openingQuoteKey]db.Odds, len(opening))
	for _, row := range opening {
		byKey[openingKeyForOdds(row)] = row
	}
	book := "fanduel"
	if db.NormalizeBook(homeBook) == "draftkings" {
		book = "draftkings"
	}
	for i := range rows {
		row := &rows[i]
		if row.IsAlt {
			continue
		}
		key := openingQuoteKey{
			gameID: row.GameID,
			book:   book,
			market: strings.ToUpper(strings.TrimSpace(row.Market)),
			team:   strings.ToUpper(strings.TrimSpace(row.Team)),
			player: db.NormalizePlayerName(row.PlayerName),
			side:   strings.ToUpper(strings.TrimSpace(row.Side)),
		}
		opened, ok := byKey[key]
		if !ok || opened.Price == 0 {
			continue
		}
		row.OpeningLine = cloneLine(opened.Line)
		row.OpeningPrice = opened.Price
	}
}
