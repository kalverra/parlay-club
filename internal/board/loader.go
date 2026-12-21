package board

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

// Loader owns OddsVersion-keyed week board caching, viewer-isolated row
// assembly, and scoped single-game board loading over a db.Store.
type Loader struct {
	store *db.Store
	cache weekBoardCache
}

// NewLoader constructs a board Loader backed by store.
func NewLoader(store *db.Store) *Loader {
	return &Loader{store: store}
}

// CacheStats returns cumulative week-board cache hit and miss counts.
func (l *Loader) CacheStats() (hits, misses uint64) {
	return l.cache.hits.Load(), l.cache.misses.Load()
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
type WeekBoard struct {
	Rows  []Row
	Games map[string]analyzer.Game
	Stats map[string]analyzer.PlayerStats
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
type GameBoard struct {
	Game   db.Game
	Odds   []db.Odds
	Roster []db.RosterPlayer
	Rows   []Row
	Games  map[string]analyzer.Game
	Stats  map[string]analyzer.PlayerStats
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
		if req.IncludeAlts {
			baseRows = BuildDualBookWithAlts(allGames, odds, baseRoster, req.HomeBook, nil, time.Time{})
		} else {
			baseRows = BuildDualBook(allGames, odds, baseRoster, req.HomeBook, nil, time.Time{})
		}
		if l.store.OddsVersion() == version {
			l.cache.set(key, version, baseRows)
		}
	}

	rows := filterWeekRows(baseRows, allGames, games, req.Now)
	OverlayMine(rows, req.Mine)

	out := WeekBoard{Rows: rows}
	if req.WithSignals && len(rows) > 0 {
		playerIDs := collectPlayerIDs(rows, nil)
		boardGames, boardStats := analyzer.LoadBoardSignals(ctx, l.store, req.Now, req.WeekID, games, playerIDs)
		out.Rows = ScoreRows(rows, boardGames)
		out.Games = boardGames
		out.Stats = boardStats
	}
	return out, nil
}

// LoadGame loads one game's odds and two-team roster directly from Store
// without reading or mutating the week board cache.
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

	odds, err := l.store.OddsForGame(ctx, game.ID)
	if err != nil {
		return GameBoard{}, err
	}
	roster, err := l.store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam})
	if err != nil {
		return GameBoard{}, err
	}

	gameSlice := []db.Game{game}
	var rows []Row
	if req.IncludeAlts {
		rows = BuildDualBookWithAlts(gameSlice, odds, roster, req.HomeBook, req.Mine, req.Now)
	} else {
		rows = BuildDualBook(gameSlice, odds, roster, req.HomeBook, req.Mine, req.Now)
	}

	out := GameBoard{
		Game:   game,
		Odds:   odds,
		Roster: roster,
		Rows:   rows,
	}
	if req.WithSignals && len(rows) > 0 {
		signalGames := req.SignalGames
		if len(signalGames) == 0 {
			signalGames = gameSlice
		}
		playerIDs := collectPlayerIDs(rows, req.SlipLegs)
		boardGames, boardStats := analyzer.LoadBoardSignals(ctx, l.store, req.Now, game.WeekID, signalGames, playerIDs)
		out.Rows = ScoreRows(rows, boardGames)
		out.Games = boardGames
		out.Stats = boardStats
	}
	return out, nil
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
