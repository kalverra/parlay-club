package replay

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ReplayFilter narrows which weeks and slips LoadDataset replays.
type ReplayFilter struct { //nolint:revive // Kept from the eval package so callers keep their names.
	Season   int   // 0 = all seasons
	FromWeek int   // 0 = unbounded
	ToWeek   int   // 0 = unbounded
	GroupID  int64 // 0 = all groups
}

// LoadDataset reconstructs the leak-free pre-kickoff inputs the Record Book
// needs and pairs them with settled slips from store. It reads pre-kickoff
// roster positions and pre-kickoff api_archive odds (fetched_at <
// game.Kickoff), failing soft when archive entries are missing without ever
// falling back to overwritten live tables (roster_players, odds).
func LoadDataset(ctx context.Context, store *db.Store, filter ReplayFilter) (ReplayDataset, error) {
	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return ReplayDataset{}, fmt.Errorf("load weeks: %w", err)
	}
	weeks := FilterWeeks(allWeeks, filter)

	var dataset ReplayDataset
	for _, week := range weeks {
		rw, ok, weekErr := loadSlipsWeek(ctx, store, week, filter.GroupID)
		if weekErr != nil {
			return ReplayDataset{}, weekErr
		}
		if ok {
			dataset.Weeks = append(dataset.Weeks, rw)
		}
	}

	return dataset, nil
}

func loadSlipsWeek(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	groupID int64,
) (ReplayedWeek, bool, error) {
	slips, err := loadWeekSlips(ctx, store, week.ID, groupID)
	if err != nil {
		return ReplayedWeek{}, false, fmt.Errorf("load week %d slips: %w", week.ID, err)
	}
	if len(slips) == 0 {
		return ReplayedWeek{}, false, nil
	}

	weekGames, err := store.GamesForWeek(ctx, week.ID)
	if err != nil {
		return ReplayedWeek{}, false, fmt.Errorf("load week %d games: %w", week.ID, err)
	}

	gamesMap := make(map[string]analyzer.Game, len(weekGames))
	positionByID := make(map[string]string)
	referencedGames := referencedGamesFromSlips(slips)
	matchGames := BuildMatchGames(weekGames)
	archiveCache := NewArchiveCache()

	for _, g := range weekGames {
		converted := BuildBasePreKickoffGame(g)

		if referencedGames[g.ID] {
			rosterPositions, rosterPlayers := LoadArchivedGameRoster(ctx, store, g)
			mergePositions(positionByID, rosterPositions)

			preKickoffOdds := LoadPreKickoffGameOdds(
				ctx,
				store,
				g,
				matchGames,
				rosterPlayers,
				archiveCache,
			)
			AttachPreKickoffOddsSignals(&converted, g, preKickoffOdds)
		}
		gamesMap[g.ID] = converted
	}

	statsMap := make(map[string]analyzer.PlayerStats, len(positionByID))
	for id, pos := range positionByID {
		statsMap[id] = analyzer.PlayerStats{Position: pos}
	}

	return ReplayedWeek{
		Season:   week.Season,
		WeekNum:  week.WeekNum,
		WeekType: WeekTypeLabel(week.SeasonType),
		Games:    gamesMap,
		Stats:    statsMap,
		Slips:    slips,
	}, true, nil
}

// BuildBasePreKickoffGame reconstructs a scheduled pre-kickoff analyzer.Game
// from a database game row without any live odds or final-score leakage.
func BuildBasePreKickoffGame(g db.Game) analyzer.Game {
	// Reconstruct pre-kickoff game state as scheduled for a stable snapshot.
	preKickoffGame := g
	preKickoffGame.Status = db.GameScheduled
	return analyzer.GameFromDB(preKickoffGame, nil)
}

func mergePositions(dst, src map[string]string) {
	for id, pos := range src {
		if _, exists := dst[id]; !exists {
			dst[id] = pos
		}
	}
}

// AttachPreKickoffOddsSignals populates sharp benchmarks and market quotes on
// converted from pre-kickoff odds rows.
func AttachPreKickoffOddsSignals(converted *analyzer.Game, g db.Game, preKickoffOdds []db.Odds) {
	if len(preKickoffOdds) == 0 {
		return
	}
	if sharpByGame := analyzer.BuildSharpBenchmarks(preKickoffOdds); len(sharpByGame) > 0 {
		converted.Sharp = sharpByGame[g.ID]
	}
	if sharpLineByGame := analyzer.BuildSharpLineBenchmarks(preKickoffOdds); len(sharpLineByGame) > 0 {
		converted.SharpByLine = sharpLineByGame[g.ID]
	}
	if quotesByGame := analyzer.BuildMarketQuotes(preKickoffOdds); len(quotesByGame) > 0 {
		converted.Quotes = quotesByGame[g.ID]
	}
}

func referencedGamesFromSlips(slips []ReplayedSlip) map[string]bool {
	referenced := make(map[string]bool, len(slips))
	for _, s := range slips {
		for _, rl := range s.Legs {
			if rl.Leg.GameID != "" {
				referenced[rl.Leg.GameID] = true
			}
		}
	}
	return referenced
}

// FilterWeeks narrows weeks according to filter and sorts them chronologically.
func FilterWeeks(weeks []db.Week, filter ReplayFilter) []db.Week {
	out := make([]db.Week, 0, len(weeks))
	for _, w := range weeks {
		if filter.Season != 0 && w.Season != filter.Season {
			continue
		}
		if filter.FromWeek != 0 && w.WeekNum < filter.FromWeek {
			continue
		}
		if filter.ToWeek != 0 && w.WeekNum > filter.ToWeek {
			continue
		}
		out = append(out, w)
	}
	slices.SortFunc(out, func(a, b db.Week) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
			return c
		}
		return cmp.Compare(a.WeekNum, b.WeekNum)
	})
	return out
}

// WeekTypeLabel returns "POST" for postseason weeks and "REG" otherwise.
func WeekTypeLabel(seasonType int) string {
	if seasonType == nflverse.SeasonTypePostseason {
		return "POST"
	}
	return "REG"
}

func loadWeekSlips(
	ctx context.Context,
	store *db.Store,
	weekID int64,
	groupID int64,
) ([]ReplayedSlip, error) {
	rows, err := store.SlipsWithLegsForWeek(ctx, weekID, groupID, db.SlipGraded)
	if err != nil {
		return nil, err
	}

	var slips []ReplayedSlip
	for _, row := range rows {
		slip := row.Slip
		dbLegs := row.Legs

		replayedLegs := make([]ReplayedLeg, 0, len(dbLegs))
		parlayLegs := make([]parlay.Leg, 0, len(dbLegs))
		allLegsValidOdds := true

		for _, dl := range dbLegs {
			dec := 0.0
			if dl.Odds != 0 {
				dec = parlay.AmericanToDecimal(dl.Odds)
			}
			if isSettledResult(dl.Result) && dl.Result.Counts() {
				if dec > 1 {
					parlayLegs = append(parlayLegs, parlay.Leg{
						Decimal: dec,
						Result:  dl.Result,
					})
				} else {
					allLegsValidOdds = false
				}
			}
			replayedLegs = append(replayedLegs, ReplayedLeg{
				Leg:         analyzer.LegFromDB(dl, ""),
				Result:      dl.Result,
				DecimalOdds: dec,
			})
		}

		if len(replayedLegs) == 0 {
			continue
		}
		combined := 0.0
		if allLegsValidOdds && len(parlayLegs) > 0 {
			combined = parlay.CombinedOdds(parlayLegs)
		}
		slips = append(slips, ReplayedSlip{
			SlipID:       slip.ID,
			Result:       slip.Result,
			CombinedOdds: combined,
			Legs:         replayedLegs,
		})
	}
	return slips, nil
}

func isSettledResult(r parlay.Result) bool {
	return r == parlay.Won || r == parlay.Lost || r == parlay.Push || r == parlay.Void
}

// LoadArchivedGameRoster reads the pre-kickoff ESPN roster snapshots for a
// game's two teams. The returned positions are the only player data the review
// needs; the roster rows resolve archived prop names back to players.
func LoadArchivedGameRoster(
	ctx context.Context,
	store *db.Store,
	game db.Game,
) (map[string]string, []db.RosterPlayer) {
	positions := make(map[string]string)
	if game.Kickoff.IsZero() {
		return positions, nil
	}

	var rosterPlayers []db.RosterPlayer
	teamCandidates := []struct {
		abbr   string
		espnID string
	}{
		{abbr: game.AwayTeam, espnID: game.AwayESPNID},
		{abbr: game.HomeTeam, espnID: game.HomeESPNID},
	}
	for _, tc := range teamCandidates {
		if tc.abbr == "" {
			continue
		}
		var raw []byte
		var found bool
		if tc.espnID != "" {
			key := db.ArchiveRosterKey(tc.espnID)
			raw, found = latestArchivedBodyBefore(ctx, store, key, game.Kickoff)
		}
		if !found {
			key := db.ArchiveRosterKey(tc.abbr)
			raw, found = latestArchivedBodyBefore(ctx, store, key, game.Kickoff)
		}
		if !found {
			continue
		}
		players, err := espn.ParseRosterJSON(raw)
		if err != nil {
			continue
		}
		for _, p := range players {
			if p.Position != "" {
				positions[p.ID] = p.Position
			}
			rosterPlayers = append(rosterPlayers, db.RosterPlayer{
				AthleteID:   p.ID,
				Team:        tc.abbr,
				ESPNTeamID:  tc.espnID,
				FullName:    p.FullName,
				NormName:    db.NormalizePlayerName(p.FullName),
				Position:    p.Position,
				HeadshotURL: p.HeadshotURL,
			})
		}
	}
	return positions, rosterPlayers
}

// ArchiveCache memoizes decoded archive snapshots across games in a week or slate.
type ArchiveCache struct {
	lines map[string]decodedLinesSnapshot
}

// NewArchiveCache returns an initialized ArchiveCache.
func NewArchiveCache() *ArchiveCache {
	return &ArchiveCache{
		lines: make(map[string]decodedLinesSnapshot),
	}
}

type decodedLinesSnapshot struct {
	fetchedAt    time.Time
	events       []odds.Event
	linesByEvent map[string][]odds.Line
}

// BuildMatchGames converts database games into odds.MatchGame entries for event matching.
func BuildMatchGames(games []db.Game) []odds.MatchGame {
	out := make([]odds.MatchGame, 0, len(games))
	for _, g := range games {
		out = append(out, odds.MatchGame{
			ID:       g.ID,
			HomeName: g.HomeName,
			AwayName: g.AwayName,
			Kickoff:  g.Kickoff,
		})
	}
	return out
}

// LoadPreKickoffGameOdds loads archived game lines and player props fetched
// strictly before game.Kickoff.
func LoadPreKickoffGameOdds(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	matchGames []odds.MatchGame,
	rosterPlayers []db.RosterPlayer,
	cache *ArchiveCache,
) []db.Odds {
	if game.Kickoff.IsZero() {
		return nil
	}
	var linesCache map[string]decodedLinesSnapshot
	if cache != nil {
		if cache.lines == nil {
			cache.lines = make(map[string]decodedLinesSnapshot)
		}
		linesCache = cache.lines
	} else {
		linesCache = make(map[string]decodedLinesSnapshot)
	}
	return loadArchivedGameOddsAt(
		ctx,
		store,
		game,
		beforeKickoff(game.Kickoff),
		game.Kickoff,
		matchGames,
		rosterPlayers,
		linesCache,
		nil,
	)
}

func loadArchivedGameOddsAt(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	queryBefore time.Time,
	strictBefore time.Time,
	matchGames []odds.MatchGame,
	rosterPlayers []db.RosterPlayer,
	linesCache map[string]decodedLinesSnapshot,
	propsCache map[string][]db.Odds,
) []db.Odds {
	var rows []db.Odds

	if snap, ok := loadArchivedLinesSnapshotAt(ctx, store, queryBefore, strictBefore, linesCache); ok {
		eventID := resolveOddsEventID(game, snap, matchGames)
		if eventID != "" {
			for _, line := range snap.linesByEvent[eventID] {
				if row, ok := mapLineToDBOdds(game, line); ok {
					row.FetchedAt = snap.fetchedAt
					rows = append(rows, row)
				}
			}
		}
	}

	propsKey := db.ArchiveOddsPropsKey(game.ID)
	resp, ok, err := store.LatestAPIResponseBefore(ctx, propsKey, queryBefore)
	if err == nil && ok && (strictBefore.IsZero() || resp.FetchedAt.Before(strictBefore)) {
		if propsCache != nil {
			if cached, hit := propsCache[resp.BodySHA256]; hit {
				rows = append(rows, cached...)
				return rows
			}
		}
		if rawProps, bodyErr := store.APIResponseBody(ctx, resp.BodySHA256); bodyErr == nil {
			if props, parseErr := odds.ParsePropsJSON(rawProps); parseErr == nil && len(props) > 0 {
				aliases, aliasErr := store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(rosterPlayers))
				if aliasErr != nil {
					aliases = nil
				}
				mapped := mapPropsToArchivedOdds(game, props, rosterPlayers, aliases, resp)
				if propsCache != nil {
					propsCache[resp.BodySHA256] = mapped
				}
				rows = append(rows, mapped...)
			}
		}
	}

	return rows
}

func loadArchivedLinesSnapshotAt(
	ctx context.Context,
	store *db.Store,
	queryBefore time.Time,
	strictBefore time.Time,
	cache map[string]decodedLinesSnapshot,
) (decodedLinesSnapshot, bool) {
	resp, ok, err := store.LatestAPIResponseBefore(ctx, db.ArchiveOddsLinesKey, queryBefore)
	if err != nil || !ok || (!strictBefore.IsZero() && !resp.FetchedAt.Before(strictBefore)) {
		return decodedLinesSnapshot{}, false
	}
	if cached, hit := cache[resp.BodySHA256]; hit {
		return cached, true
	}

	var snap decodedLinesSnapshot
	body, err := store.APIResponseBody(ctx, resp.BodySHA256)
	if err == nil {
		if events, lines, parseErr := odds.ParseLinesSnapshotJSON(body); parseErr == nil {
			byEvent := make(map[string][]odds.Line)
			for _, line := range lines {
				byEvent[line.EventID] = append(byEvent[line.EventID], line)
			}
			snap = decodedLinesSnapshot{
				fetchedAt:    resp.FetchedAt,
				events:       events,
				linesByEvent: byEvent,
			}
		}
	}
	cache[resp.BodySHA256] = snap
	return snap, true
}

func resolveOddsEventID(game db.Game, snap decodedLinesSnapshot, matchGames []odds.MatchGame) string {
	if game.OddsEventID != nil && *game.OddsEventID != "" && len(snap.linesByEvent[*game.OddsEventID]) > 0 {
		return *game.OddsEventID
	}
	if len(snap.events) == 0 {
		return ""
	}
	matches, _ := odds.MatchEvents(snap.events, matchGames)
	return matches[game.ID]
}

func mapLineToDBOdds(game db.Game, line odds.Line) (db.Odds, bool) {
	team := ""
	switch line.MarketType {
	case odds.MarketML, odds.MarketSpread:
		switch line.Team {
		case game.HomeName, game.HomeTeam:
			team = game.HomeTeam
		case game.AwayName, game.AwayTeam:
			team = game.AwayTeam
		default:
			return db.Odds{}, false
		}
	case odds.MarketTotal:
		if line.Team != "" {
			return db.Odds{}, false
		}
	default:
		return db.Odds{}, false
	}

	return db.Odds{
		GameID:     game.ID,
		Book:       line.Book,
		MarketType: line.MarketType,
		Team:       team,
		Side:       line.Side,
		Line:       line.Line,
		Price:      line.Price,
	}, true
}

func mapPropsToArchivedOdds(
	game db.Game,
	props []odds.Prop,
	rosterPlayers []db.RosterPlayer,
	aliases []db.NFLversePlayerAlias,
	resp db.APIResponse,
) []db.Odds {
	resolver := db.NewBatchPlayerResolver(rosterPlayers, nil).WithAliases(aliases)

	type oddsKey struct {
		book       string
		marketType string
		team       string
		playerName string
		side       string
		lineKey    string
	}
	type mappedOdds struct {
		row  db.Odds
		pref db.OddsCandidate
	}

	mapped := make([]mappedOdds, 0, len(props))
	indexByKey := make(map[oddsKey]int, len(props))

	for _, prop := range props {
		row := db.Odds{
			GameID:     game.ID,
			Book:       prop.Book,
			MarketType: prop.MarketType,
			Side:       prop.Side,
			Line:       prop.Line,
			IsAlt:      prop.IsAlt,
			Price:      prop.Price,
			Link:       db.OptionalString(prop.Link),
			Sid:        db.OptionalString(prop.Sid),
			EventSid:   db.OptionalString(prop.EventSid),
			FetchedAt:  resp.FetchedAt,
		}
		linked := false
		if prop.MarketType == odds.MarketTeamTotal {
			switch prop.Team {
			case game.HomeName, game.HomeTeam:
				row.Team = game.HomeTeam
			case game.AwayName, game.AwayTeam:
				row.Team = game.AwayTeam
			default:
				continue
			}
		} else {
			resolved := resolver.ResolveGamePlayer(game.ID, prop.PlayerName, "", game.HomeTeam, game.AwayTeam)
			row.PlayerName = resolved.Name
			row.Team = resolved.Team
			linked = resolved.Linked
		}

		cand := mappedOdds{
			row: row,
			pref: db.OddsCandidate{
				Linked:   linked,
				Richness: db.OddsRichness(row),
			},
		}
		key := oddsKey{
			book:       row.Book,
			marketType: row.MarketType,
			team:       row.Team,
			playerName: row.PlayerName,
			side:       row.Side,
			lineKey:    db.FormatLineKey(row.Line),
		}
		if idx, exists := indexByKey[key]; exists {
			if db.PreferOddsCandidate(cand.pref, mapped[idx].pref) {
				mapped[idx] = cand
			}
			continue
		}
		indexByKey[key] = len(mapped)
		mapped = append(mapped, cand)
	}

	out := make([]db.Odds, len(mapped))
	for i, m := range mapped {
		out[i] = m.row
	}
	return out
}

func beforeKickoff(kickoff time.Time) time.Time {
	if kickoff.Nanosecond() > 0 {
		return kickoff.Truncate(time.Second)
	}
	return kickoff.Add(-time.Second)
}

func latestArchivedRecordBefore(
	ctx context.Context,
	store *db.Store,
	key string,
	kickoff time.Time,
) (db.APIResponse, []byte, bool) {
	resp, ok, err := store.LatestAPIResponseBefore(ctx, key, beforeKickoff(kickoff))
	if err != nil || !ok || !resp.FetchedAt.Before(kickoff) {
		return db.APIResponse{}, nil, false
	}
	body, err := store.APIResponseBody(ctx, resp.BodySHA256)
	if err != nil {
		return db.APIResponse{}, nil, false
	}
	return resp, body, true
}

func latestArchivedBodyBefore(
	ctx context.Context,
	store *db.Store,
	key string,
	kickoff time.Time,
) ([]byte, bool) {
	_, body, ok := latestArchivedRecordBefore(ctx, store, key, kickoff)
	return body, ok
}
