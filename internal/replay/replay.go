package replay

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// LoadDatasetJSON reads a JSON-encoded ReplayDataset from path.
func LoadDatasetJSON(path string) (ReplayDataset, error) {
	// #nosec G304 -- caller-supplied replay dataset JSON path.
	raw, err := os.ReadFile(path)
	if err != nil {
		return ReplayDataset{}, fmt.Errorf("read dataset %s: %w", path, err)
	}
	var dataset ReplayDataset
	if err := json.Unmarshal(raw, &dataset); err != nil {
		return ReplayDataset{}, fmt.Errorf("decode dataset %s: %w", path, err)
	}
	if dataset.Coverage.TotalLegs == 0 {
		for _, w := range dataset.Weeks {
			for _, s := range w.Slips {
				dataset.Coverage.TotalLegs += len(s.Legs)
			}
			dataset.Coverage.TotalLegs += len(w.MarketLegs)
		}
	}
	return dataset, nil
}

// ReplayFilter narrows which weeks and slips LoadDataset replays.
type ReplayFilter struct { //nolint:revive // Kept from the eval package so callers keep their names.
	Season   int        // 0 = all seasons
	FromWeek int        // 0 = unbounded
	ToWeek   int        // 0 = unbounded
	GroupID  int64      // 0 = all groups (ModeSlips only)
	Mode     ReplayMode // "" defaults to ModeSlips
}

// LoadDataset reconstructs leak-free pre-kickoff analyzer inputs and settled
// slips/legs (or market-wide candidate legs when Mode == ModeMarket) from store.
// It reads prior-week nflverse rows (week_num < target) and pre-kickoff
// api_archive payloads (fetched_at < game.Kickoff), failing soft when archive
// entries are missing without ever falling back to overwritten live tables
// (player_gamelogs, roster_players, odds).
func LoadDataset(ctx context.Context, store *db.Store, filter ReplayFilter) (ReplayDataset, error) {
	mode := filter.Mode
	if mode == "" {
		mode = ModeSlips
	}
	if mode != ModeSlips && mode != ModeMarket {
		return ReplayDataset{}, fmt.Errorf("invalid replay mode %q", filter.Mode)
	}

	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return ReplayDataset{}, fmt.Errorf("load weeks: %w", err)
	}
	weeks := filterWeeks(allWeeks, filter)

	dataset := ReplayDataset{
		DataSource: dataSourceForMode(mode),
	}
	bookSet := make(map[string]bool)
	for _, week := range weeks {
		var (
			rw ReplayedWeek
			ok bool
		)
		if mode == ModeMarket {
			rw, ok, err = loadMarketWeek(ctx, store, week, &dataset.Coverage, bookSet)
		} else {
			rw, ok, err = loadSlipsWeek(ctx, store, week, filter.GroupID, &dataset.Coverage, bookSet)
		}
		if err != nil {
			return ReplayDataset{}, err
		}
		if ok {
			dataset.Weeks = append(dataset.Weeks, rw)
		}
	}
	dataset.Books = sortedSetKeys(bookSet)

	return dataset, nil
}

func dataSourceForMode(mode ReplayMode) string {
	if mode == ModeMarket {
		return "archive"
	}
	return "slips"
}

func recordPreKickoffBooks(bookSet map[string]bool, rows []db.Odds) {
	if bookSet == nil {
		return
	}
	for _, row := range rows {
		if b := db.NormalizeBook(row.Book); b != "" {
			bookSet[b] = true
		}
	}
}

func sortedSetKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func loadSlipsWeek(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	groupID int64,
	cov *DataCoverage,
	bookSet map[string]bool,
) (ReplayedWeek, bool, error) {
	slips, rawLegs, err := loadWeekSlips(ctx, store, week.ID, groupID)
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
	gameByDBID, gameIDs := indexWeekGames(weekGames)

	athleteIDs := analyzer.DistinctLegPlayerIDs(rawLegs)
	nflverseData := loadPriorNFLverse(ctx, store, week, athleteIDs)

	nfeloByGame, err := store.NfeloForGames(ctx, gameIDs)
	if err != nil {
		nfeloByGame = nil
	}

	gamesMap := make(map[string]analyzer.Game, len(weekGames))
	positionByID := make(map[string]string)
	gameHasInjuries := make(map[string]bool, len(weekGames))
	gameHasArchivedOdds := make(map[string]bool, len(weekGames))
	referencedGames, gameNeedsOddsCheck := referencedGamesFromSlips(slips)
	matchGames := buildMatchGames(weekGames)
	linesCache := make(map[string]decodedLinesSnapshot)
	preKickoffOddsByGame := make(map[string][]db.Odds, len(referencedGames))
	rosterByGame := make(map[string][]db.RosterPlayer, len(referencedGames))

	for _, g := range weekGames {
		converted := buildBasePreKickoffGame(g, nfeloByGame, nflverseData)

		if referencedGames[g.ID] {
			injuries, rosterPositions, rosterPlayers, hasInj := loadArchivedGameInjuries(ctx, store, g)
			if len(injuries) > 0 {
				converted.Injuries = injuries
			}
			gameHasInjuries[g.ID] = hasInj
			mergePositions(positionByID, rosterPositions)
			rosterByGame[g.ID] = rosterPlayers

			preKickoffOdds, hasArchivedOdds := loadPreKickoffGameOdds(
				ctx,
				store,
				g,
				matchGames,
				rosterPlayers,
				nflverseData.playersByTeam,
				linesCache,
			)
			if len(preKickoffOdds) > 0 {
				preKickoffOddsByGame[g.ID] = preKickoffOdds
			}
			attachPreKickoffOddsSignals(&converted, g, preKickoffOdds)
			recordPreKickoffBooks(bookSet, preKickoffOdds)
			if gameNeedsOddsCheck[g.ID] {
				gameHasArchivedOdds[g.ID] = hasArchivedOdds
			}
		}
		gamesMap[g.ID] = converted
	}

	attachSlipLegLineMoves(
		ctx,
		store,
		slips,
		rawLegs,
		gameByDBID,
		preKickoffOddsByGame,
		matchGames,
		rosterByGame,
		nflverseData.playersByTeam,
		linesCache,
	)

	statsMap, playerHasGameLog, playerHasL5Fallback := loadArchivedPlayerStats(
		ctx,
		store,
		rawLegs,
		gameByDBID,
		nflverseData,
		positionByID,
	)

	for _, s := range slips {
		for _, rl := range s.Legs {
			accumulateLegCoverage(
				cov,
				rl,
				gamesMap,
				statsMap,
				playerHasGameLog,
				playerHasL5Fallback,
				gameHasInjuries,
				gameHasArchivedOdds,
			)
		}
	}

	return ReplayedWeek{
		Season:   week.Season,
		WeekNum:  week.WeekNum,
		WeekType: weekTypeLabel(week.SeasonType),
		Games:    gamesMap,
		Stats:    statsMap,
		Slips:    slips,
	}, true, nil
}

func loadMarketWeek(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	cov *DataCoverage,
	bookSet map[string]bool,
) (ReplayedWeek, bool, error) {
	weekGames, err := store.GamesForWeek(ctx, week.ID)
	if err != nil {
		return ReplayedWeek{}, false, fmt.Errorf("load week %d games: %w", week.ID, err)
	}
	hasFinal := false
	for _, g := range weekGames {
		if g.Status == db.GameFinal {
			hasFinal = true
			break
		}
	}
	if !hasFinal {
		return ReplayedWeek{}, false, nil
	}

	gameByDBID, gameIDs := indexWeekGames(weekGames)
	nflverseData := loadPriorNFLverse(ctx, store, week, nil)

	nfeloByGame, err := store.NfeloForGames(ctx, gameIDs)
	if err != nil {
		nfeloByGame = nil
	}

	gamesMap := make(map[string]analyzer.Game, len(weekGames))
	positionByID := make(map[string]string)
	gameHasInjuries := make(map[string]bool, len(weekGames))
	gameHasArchivedOdds := make(map[string]bool, len(weekGames))
	matchGames := buildMatchGames(weekGames)
	linesCache := make(map[string]decodedLinesSnapshot)
	var allCandidates []analyzer.Leg

	for _, g := range weekGames {
		converted := buildBasePreKickoffGame(g, nfeloByGame, nflverseData)
		if g.Status == db.GameFinal {
			injuries, rosterPositions, rosterPlayers, hasInj := loadArchivedGameInjuries(ctx, store, g)
			if len(injuries) > 0 {
				converted.Injuries = injuries
			}
			gameHasInjuries[g.ID] = hasInj
			mergePositions(positionByID, rosterPositions)

			preKickoffOdds, hasArchivedOdds := loadPreKickoffGameOdds(
				ctx,
				store,
				g,
				matchGames,
				rosterPlayers,
				nflverseData.playersByTeam,
				linesCache,
			)
			attachPreKickoffOddsSignals(&converted, g, preKickoffOdds)
			recordPreKickoffBooks(bookSet, preKickoffOdds)
			gameHasArchivedOdds[g.ID] = hasArchivedOdds

			combinedRoster := combinePreKickoffRoster(g, rosterPlayers, nflverseData.playersByTeam)
			allCandidates = append(allCandidates, BuildMarketCandidates(g, preKickoffOdds, combinedRoster)...)
		}
		gamesMap[g.ID] = converted
	}

	if len(allCandidates) == 0 {
		return ReplayedWeek{}, false, nil
	}

	marketGrader := NewMarketGrader(ctx, store, week)
	marketLegs := marketGrader.GradeCandidates(ctx, store, gameByDBID, allCandidates)
	if len(marketLegs) == 0 {
		return ReplayedWeek{}, false, nil
	}

	athleteIDs, kickoffByAthlete := marketLegAthletes(marketLegs, gameByDBID)
	populatePriorNFLversePlayers(athleteIDs, &nflverseData)
	statsMap, playerHasGameLog, playerHasL5Fallback := loadArchivedPlayerStatsForAthletes(
		ctx,
		store,
		athleteIDs,
		kickoffByAthlete,
		nflverseData,
		positionByID,
	)

	for _, rl := range marketLegs {
		accumulateLegCoverage(
			cov,
			rl,
			gamesMap,
			statsMap,
			playerHasGameLog,
			playerHasL5Fallback,
			gameHasInjuries,
			gameHasArchivedOdds,
		)
	}

	return ReplayedWeek{
		Season:     week.Season,
		WeekNum:    week.WeekNum,
		WeekType:   weekTypeLabel(week.SeasonType),
		Games:      gamesMap,
		Stats:      statsMap,
		MarketLegs: marketLegs,
	}, true, nil
}

func indexWeekGames(weekGames []db.Game) (map[string]db.Game, []string) {
	gameByDBID := make(map[string]db.Game, len(weekGames))
	gameIDs := make([]string, 0, len(weekGames))
	for _, g := range weekGames {
		gameByDBID[g.ID] = g
		gameIDs = append(gameIDs, g.ID)
	}
	return gameByDBID, gameIDs
}

func buildBasePreKickoffGame(
	g db.Game,
	nfeloByGame map[string]db.NfeloGame,
	nflverseData priorNFLverseData,
) analyzer.Game {
	var proj *db.NfeloGame
	if p, ok := nfeloByGame[g.ID]; ok {
		proj = &p
	}
	// Reconstruct pre-kickoff game state as scheduled so GameFromDB attaches nfelo.
	preKickoffGame := g
	preKickoffGame.Status = db.GameScheduled
	converted := analyzer.GameFromDB(preKickoffGame, proj, nflverseData.teamEPA)
	if len(nflverseData.roleDefenseByTeam) > 0 {
		converted.HomeRoleDefense = nflverseData.roleDefenseByTeam[g.HomeTeam]
		converted.AwayRoleDefense = nflverseData.roleDefenseByTeam[g.AwayTeam]
	}
	return converted
}

func mergePositions(dst, src map[string]string) {
	for id, pos := range src {
		if _, exists := dst[id]; !exists {
			dst[id] = pos
		}
	}
}

func attachPreKickoffOddsSignals(converted *analyzer.Game, g db.Game, preKickoffOdds []db.Odds) {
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
	converted.MarketScript = analyzer.BuildMarketScript(g.HomeTeam, g.AwayTeam, preKickoffOdds)
}

func marketLegAthletes(legs []ReplayedLeg, games map[string]db.Game) ([]string, map[string]time.Time) {
	seen := make(map[string]bool)
	var athleteIDs []string
	kickoffByAthlete := make(map[string]time.Time)
	for _, rl := range legs {
		id := rl.Leg.PlayerID
		if id == "" {
			continue
		}
		if !seen[id] {
			seen[id] = true
			athleteIDs = append(athleteIDs, id)
		}
		if rl.Leg.GameID == "" {
			continue
		}
		g, ok := games[rl.Leg.GameID]
		if !ok || g.Kickoff.IsZero() {
			continue
		}
		if prev, exists := kickoffByAthlete[id]; !exists || g.Kickoff.Before(prev) {
			kickoffByAthlete[id] = g.Kickoff
		}
	}
	return athleteIDs, kickoffByAthlete
}

func referencedGamesFromSlips(slips []ReplayedSlip) (map[string]bool, map[string]bool) {
	referenced := make(map[string]bool, len(slips))
	needsOddsCheck := make(map[string]bool, len(slips))
	for _, s := range slips {
		for _, rl := range s.Legs {
			if rl.Leg.GameID == "" {
				continue
			}
			referenced[rl.Leg.GameID] = true
			if rl.DecimalOdds <= 1 {
				needsOddsCheck[rl.Leg.GameID] = true
			}
		}
	}
	return referenced, needsOddsCheck
}

func accumulateLegCoverage(
	cov *DataCoverage,
	rl ReplayedLeg,
	gamesMap map[string]analyzer.Game,
	statsMap map[string]analyzer.PlayerStats,
	playerHasGameLog map[string]bool,
	playerHasL5Fallback map[string]bool,
	gameHasInjuries map[string]bool,
	gameHasArchivedOdds map[string]bool,
) {
	cov.TotalLegs++
	if rl.Leg.PlayerID != "" {
		if playerHasGameLog[rl.Leg.PlayerID] {
			cov.WithGameLogs++
		} else if playerHasL5Fallback[rl.Leg.PlayerID] {
			cov.WithL5Fallback++
		}
	}
	if rl.Leg.GameID == "" {
		if rl.DecimalOdds > 1 {
			cov.WithOdds++
		}
		return
	}
	if gameHasInjuries[rl.Leg.GameID] {
		cov.WithInjuries++
	}
	if g, ok := gamesMap[rl.Leg.GameID]; ok {
		if g.Nfelo != nil {
			cov.WithNfelo++
		}
		if analyzer.HasSharpBenchmark(g, rl.Leg) {
			cov.WithSharp++
		}
		hasNFLV := g.HomeEPA != nil || g.AwayEPA != nil
		if !hasNFLV && rl.Leg.PlayerID != "" {
			if ps, ok := statsMap[rl.Leg.PlayerID]; ok && ps.Usage != nil {
				hasNFLV = true
			}
		}
		if hasNFLV {
			cov.WithNFLVerse++
		}
	}
	if gameHasArchivedOdds[rl.Leg.GameID] || rl.DecimalOdds > 1 {
		cov.WithOdds++
	}
}

func filterWeeks(weeks []db.Week, filter ReplayFilter) []db.Week {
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

func weekTypeLabel(seasonType int) string {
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
) ([]ReplayedSlip, []db.Leg, error) {
	rows, err := store.SlipsWithLegsForWeek(ctx, weekID, groupID, db.SlipGraded)
	if err != nil {
		return nil, nil, err
	}

	var slips []ReplayedSlip
	var allLegs []db.Leg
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
			allLegs = append(allLegs, dl)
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
	attachWagerOdds(ctx, store, slips)
	return slips, allLegs, nil
}

// attachWagerOdds records each member's logged ticket odds on the replay slips
// so offline evals can compare the estimated same-game payout with what a book
// actually paid.
func attachWagerOdds(ctx context.Context, store *db.Store, slips []ReplayedSlip) {
	if len(slips) == 0 {
		return
	}
	slipIDs := make([]int64, len(slips))
	for i, slip := range slips {
		slipIDs[i] = slip.SlipID
	}
	wagersBySlip, err := store.WagersForSlips(ctx, slipIDs)
	if err != nil {
		return
	}
	for i := range slips {
		for _, wager := range wagersBySlip[slips[i].SlipID] {
			if dec := parlay.AmericanToDecimal(wager.Odds); dec > 1 {
				slips[i].WagerOdds = append(slips[i].WagerOdds, dec)
			}
		}
	}
}

func isSettledResult(r parlay.Result) bool {
	return r == parlay.Won || r == parlay.Lost || r == parlay.Push || r == parlay.Void
}

type priorNFLverseData struct {
	teamEPA           map[string]*analyzer.TeamDefenseProfile
	roleDefenseByTeam map[string]map[analyzer.RoleArchetype]*analyzer.RoleDefenseProfile
	roleProfiles      map[string]analyzer.PlayerRoleProfile
	usageByPlayer     map[string]*analyzer.PlayerUsage
	ewmaByPlayer      map[string]*analyzer.PlayerEWMAUsage
	roleByPlayer      map[string]analyzer.RoleArchetype
	gamesByPlayer     map[string]map[string][]float64
	positionByID      map[string]string
	playersByTeam     map[string][]db.RosterPlayer
	priorByPlayer     map[string][]db.NFLversePlayerWeek
}

func loadPriorNFLverse(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	athleteIDs []string,
) priorNFLverseData {
	seasonTypes := analyzer.NFLverseSeasonTypes(week.SeasonType)
	out := priorNFLverseData{
		playersByTeam: make(map[string][]db.RosterPlayer),
		priorByPlayer: make(map[string][]db.NFLversePlayerWeek),
	}

	if rows, err := store.NFLverseTeamWeeksForSeasonTypes(ctx, week.Season, seasonTypes...); err == nil {
		filtered := make([]db.NFLverseTeamWeek, 0, len(rows))
		for _, r := range rows {
			if isPriorNFLverseWeek(r.SeasonType, r.WeekNum, week) {
				filtered = append(filtered, r)
			}
		}
		out.teamEPA = analyzer.BuildTeamDefenseProfiles(filtered)
	}

	seenPlayers := make(map[string]bool)
	var priorRows []db.NFLversePlayerWeek
	if rows, err := store.NFLversePlayerWeeksForSeasonTypes(ctx, week.Season, seasonTypes...); err == nil {
		for _, r := range rows {
			if !isPriorNFLverseWeek(r.SeasonType, r.WeekNum, week) {
				continue
			}
			priorRows = append(priorRows, r)
			if r.ESPNID != "" {
				out.priorByPlayer[r.ESPNID] = append(out.priorByPlayer[r.ESPNID], r)
			}
			if r.ESPNID == "" || r.Team == "" || r.PlayerName == "" || seenPlayers[r.ESPNID] {
				continue
			}
			seenPlayers[r.ESPNID] = true
			out.playersByTeam[r.Team] = append(out.playersByTeam[r.Team], db.RosterPlayer{
				AthleteID: r.ESPNID,
				Team:      r.Team,
				FullName:  r.PlayerName,
				NormName:  db.NormalizePlayerName(r.PlayerName),
				Position:  r.Position,
			})
		}
	}

	if len(priorRows) > 0 {
		out.roleProfiles = analyzer.BuildPlayerRoleProfiles(priorRows)
		out.roleDefenseByTeam = analyzer.BuildOppRoleDefenseProfiles(priorRows, out.roleProfiles)
	}

	populatePriorNFLversePlayers(athleteIDs, &out)
	return out
}

func populatePriorNFLversePlayers(
	athleteIDs []string,
	out *priorNFLverseData,
) {
	if len(athleteIDs) == 0 {
		return
	}
	if out.usageByPlayer == nil {
		out.usageByPlayer = make(map[string]*analyzer.PlayerUsage, len(athleteIDs))
	}
	if out.ewmaByPlayer == nil {
		out.ewmaByPlayer = make(map[string]*analyzer.PlayerEWMAUsage, len(athleteIDs))
	}
	if out.roleByPlayer == nil {
		out.roleByPlayer = make(map[string]analyzer.RoleArchetype, len(athleteIDs))
	}
	if out.gamesByPlayer == nil {
		out.gamesByPlayer = make(map[string]map[string][]float64, len(athleteIDs))
	}
	if out.positionByID == nil {
		out.positionByID = make(map[string]string, len(athleteIDs))
	}
	for _, id := range athleteIDs {
		filtered := out.priorByPlayer[id]
		if len(filtered) == 0 {
			continue
		}
		if u := analyzer.BuildPlayerUsage(filtered); u != nil {
			out.usageByPlayer[id] = u
		}
		if prof, ok := out.roleProfiles[id]; ok {
			out.ewmaByPlayer[id] = prof.EWMA
			out.roleByPlayer[id] = prof.Role
			if prof.Position != "" {
				out.positionByID[id] = prof.Position
			}
		} else if ewma := analyzer.BuildPlayerEWMAUsage(filtered); ewma != nil {
			out.ewmaByPlayer[id] = ewma
		}
		out.gamesByPlayer[id] = buildNFLversePlayerGames(filtered)
		if out.positionByID[id] == "" {
			for _, r := range filtered {
				if r.Position != "" {
					out.positionByID[id] = r.Position
					break
				}
			}
		}
	}
}

// buildNFLversePlayerGames constructs per-market stat slices (most recent game
// first) from strictly prior-week nflverse rows ordered season_type DESC,
// week_num DESC.
func buildNFLversePlayerGames(rows []db.NFLversePlayerWeek) map[string][]float64 {
	if len(rows) == 0 {
		return nil
	}
	n := len(rows)
	games := map[string][]float64{
		"PASS_YDS":     make([]float64, 0, n),
		"PASS_TDS":     make([]float64, 0, n),
		"RUSH_YDS":     make([]float64, 0, n),
		"RUSH_ATT":     make([]float64, 0, n),
		"REC_YDS":      make([]float64, 0, n),
		"RUSH_REC_YDS": make([]float64, 0, n),
		"RECEPTIONS":   make([]float64, 0, n),
		"ANYTIME_TD":   make([]float64, 0, n),
		"KICKER_PTS":   make([]float64, 0, n),
	}
	for _, r := range rows {
		games["PASS_YDS"] = append(games["PASS_YDS"], float64(r.PassYds))
		games["PASS_TDS"] = append(games["PASS_TDS"], float64(r.PassTDs))
		games["RUSH_YDS"] = append(games["RUSH_YDS"], float64(r.RushYds))
		games["RUSH_ATT"] = append(games["RUSH_ATT"], float64(r.Carries))
		games["REC_YDS"] = append(games["REC_YDS"], float64(r.RecYds))
		games["RUSH_REC_YDS"] = append(games["RUSH_REC_YDS"], float64(r.RushYds+r.RecYds))
		games["RECEPTIONS"] = append(games["RECEPTIONS"], float64(r.Receptions))
		games["ANYTIME_TD"] = append(games["ANYTIME_TD"], float64(r.RushTDs+r.RecTDs))
		games["KICKER_PTS"] = append(games["KICKER_PTS"], float64(r.KickerPts))
	}
	return games
}

func isPriorNFLverseWeek(rowSeasonType, rowWeekNum int, target db.Week) bool {
	if target.SeasonType == nflverse.SeasonTypePostseason {
		if rowSeasonType == nflverse.SeasonTypeRegular {
			return true
		}
		return rowSeasonType == nflverse.SeasonTypePostseason && rowWeekNum < target.WeekNum
	}
	return rowSeasonType == target.SeasonType && rowWeekNum < target.WeekNum
}

func loadArchivedPlayerStats(
	ctx context.Context,
	store *db.Store,
	legs []db.Leg,
	games map[string]db.Game,
	nflverseData priorNFLverseData,
	positionByID map[string]string,
) (map[string]analyzer.PlayerStats, map[string]bool, map[string]bool) {
	kickoffByAthlete := make(map[string]time.Time)
	for _, l := range legs {
		if l.PlayerID == nil || *l.PlayerID == "" || l.GameID == nil || *l.GameID == "" {
			continue
		}
		g, ok := games[*l.GameID]
		if !ok || g.Kickoff.IsZero() {
			continue
		}
		id := *l.PlayerID
		if prev, exists := kickoffByAthlete[id]; !exists || g.Kickoff.Before(prev) {
			kickoffByAthlete[id] = g.Kickoff
		}
	}

	athleteIDs := analyzer.DistinctLegPlayerIDs(legs)
	return loadArchivedPlayerStatsForAthletes(ctx, store, athleteIDs, kickoffByAthlete, nflverseData, positionByID)
}

func loadArchivedPlayerStatsForAthletes(
	ctx context.Context,
	store *db.Store,
	athleteIDs []string,
	kickoffByAthlete map[string]time.Time,
	nflverseData priorNFLverseData,
	positionByID map[string]string,
) (map[string]analyzer.PlayerStats, map[string]bool, map[string]bool) {
	stats := make(map[string]analyzer.PlayerStats, len(athleteIDs))
	hasGameLog := make(map[string]bool, len(athleteIDs))
	hasL5Fallback := make(map[string]bool, len(athleteIDs))

	for _, id := range athleteIDs {
		var markets map[string][]float64
		if kickoff, ok := kickoffByAthlete[id]; ok {
			key := db.ArchiveGameLogKey(id)
			if raw, found := latestArchivedBodyBefore(ctx, store, key, kickoff); found {
				if parsed, err := espn.ParseGameLogJSON(raw); err == nil && len(parsed) > 0 {
					markets = parsed
					hasGameLog[id] = true
				}
			}
		}
		if len(markets) == 0 {
			if fallback := nflverseData.gamesByPlayer[id]; len(fallback) > 0 {
				markets = fallback
				hasL5Fallback[id] = true
			}
		}
		usage := nflverseData.usageByPlayer[id]
		ewma := nflverseData.ewmaByPlayer[id]
		role := nflverseData.roleByPlayer[id]
		pos := positionByID[id]
		if pos == "" {
			pos = nflverseData.positionByID[id]
		}
		if role == analyzer.RoleUnknown && db.NormalizePosition(pos) == "QB" {
			role = analyzer.RoleQB
		}
		if len(markets) == 0 && usage == nil && ewma == nil && pos == "" && role == analyzer.RoleUnknown {
			continue
		}
		stats[id] = analyzer.PlayerStats{
			Position: pos,
			Role:     role,
			Games:    markets,
			Usage:    usage,
			EWMA:     ewma,
		}
	}

	return stats, hasGameLog, hasL5Fallback
}

func loadArchivedGameInjuries(
	ctx context.Context,
	store *db.Store,
	game db.Game,
) (map[string][]analyzer.Injury, map[string]string, []db.RosterPlayer, bool) {
	positions := make(map[string]string)
	if game.Kickoff.IsZero() {
		return nil, positions, nil, false
	}

	hasArchive := false
	summaryByTeam := make(map[string][]espn.Injury)
	sumKey := db.ArchiveSummaryKey(game.ID)
	if raw, ok := latestArchivedBodyBefore(ctx, store, sumKey, game.Kickoff); ok {
		hasArchive = true
		if injJSON, ok := extractSummaryInjuriesJSON(raw); ok {
			if teamInjuries, err := espn.ParseInjuries(injJSON); err == nil {
				for _, ti := range teamInjuries {
					if ti.Abbreviation != "" && len(ti.Injuries) > 0 {
						summaryByTeam[ti.Abbreviation] = ti.Injuries
					}
				}
			}
		}
	}

	rosterByTeam := make(map[string][]espn.Injury, 2)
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
		hasArchive = true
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
			if strings.TrimSpace(p.InjuryStatus) == "" || !espn.IsKeyInjuryPosition(p.Position) {
				continue
			}
			rosterByTeam[tc.abbr] = append(rosterByTeam[tc.abbr], espn.Injury{
				AthleteID:   p.ID,
				FullName:    p.FullName,
				Position:    p.Position,
				HeadshotURL: p.HeadshotURL,
				Status:      p.InjuryStatus,
			})
		}
	}

	merged := analyzer.MergeInjuryFeeds(summaryByTeam, rosterByTeam)
	return merged, positions, rosterPlayers, hasArchive
}

func extractSummaryInjuriesJSON(raw []byte) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", false
	}
	if trimmed[0] == '[' {
		return string(trimmed), true
	}
	var obj struct {
		Injuries json.RawMessage `json:"injuries"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return "", false
	}
	if len(obj.Injuries) == 0 || string(obj.Injuries) == "null" {
		return "[]", true
	}
	return string(obj.Injuries), true
}

type decodedLinesSnapshot struct {
	archiveKey   string
	archiveHash  string
	fetchedAt    time.Time
	events       []odds.Event
	linesByEvent map[string][]odds.Line
}

type archivedOddsRow struct {
	odds        db.Odds
	playerID    string
	archiveKey  string
	archiveHash string
	fetchedAt   time.Time
}

func buildMatchGames(games []db.Game) []odds.MatchGame {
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

func loadPreKickoffGameOdds(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	matchGames []odds.MatchGame,
	rosterPlayers []db.RosterPlayer,
	priorNFLverseByTeam map[string][]db.RosterPlayer,
	linesCache map[string]decodedLinesSnapshot,
) ([]db.Odds, bool) {
	archived, hasArchived := loadPreKickoffGameOddsWithProvenance(
		ctx, store, game, matchGames, rosterPlayers, priorNFLverseByTeam, linesCache,
	)
	if len(archived) == 0 {
		return nil, hasArchived
	}
	rows := make([]db.Odds, len(archived))
	for i, a := range archived {
		rows[i] = a.odds
	}
	return rows, hasArchived
}

func loadPreKickoffGameOddsWithProvenance(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	matchGames []odds.MatchGame,
	rosterPlayers []db.RosterPlayer,
	priorNFLverseByTeam map[string][]db.RosterPlayer,
	linesCache map[string]decodedLinesSnapshot,
) ([]archivedOddsRow, bool) {
	if game.Kickoff.IsZero() {
		return nil, false
	}
	return loadArchivedGameOddsAt(
		ctx,
		store,
		game,
		beforeKickoff(game.Kickoff),
		game.Kickoff,
		matchGames,
		rosterPlayers,
		priorNFLverseByTeam,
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
	priorNFLverseByTeam map[string][]db.RosterPlayer,
	linesCache map[string]decodedLinesSnapshot,
	propsCache map[string][]archivedOddsRow,
) ([]archivedOddsRow, bool) {
	var rows []archivedOddsRow
	hasArchived := false

	if snap, ok := loadArchivedLinesSnapshotAt(ctx, store, queryBefore, strictBefore, linesCache); ok {
		hasArchived = true
		eventID := resolveOddsEventID(game, snap, matchGames)
		if eventID != "" {
			for _, line := range snap.linesByEvent[eventID] {
				if row, ok := mapLineToDBOdds(game, line); ok {
					row.FetchedAt = snap.fetchedAt
					rows = append(rows, archivedOddsRow{
						odds:        row,
						archiveKey:  snap.archiveKey,
						archiveHash: snap.archiveHash,
						fetchedAt:   snap.fetchedAt,
					})
				}
			}
		}
	}

	propsKey := db.ArchiveOddsPropsKey(game.ID)
	resp, ok, err := store.LatestAPIResponseBefore(ctx, propsKey, queryBefore)
	if err == nil && ok && (strictBefore.IsZero() || resp.FetchedAt.Before(strictBefore)) {
		hasArchived = true
		if propsCache != nil {
			if cached, hit := propsCache[resp.BodySHA256]; hit {
				rows = append(rows, cached...)
				return rows, hasArchived
			}
		}
		if rawProps, bodyErr := store.APIResponseBody(ctx, resp.BodySHA256); bodyErr == nil {
			if props, parseErr := odds.ParsePropsJSON(rawProps); parseErr == nil && len(props) > 0 {
				mapped := mapPropsToArchivedOdds(
					game, props, rosterPlayers, priorNFLverseByTeam, resp,
				)
				if propsCache != nil {
					propsCache[resp.BodySHA256] = mapped
				}
				rows = append(rows, mapped...)
			}
		}
	}

	return rows, hasArchived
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
				archiveKey:   resp.Key,
				archiveHash:  resp.BodySHA256,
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
	priorNFLverseByTeam map[string][]db.RosterPlayer,
	resp db.APIResponse,
) []archivedOddsRow {
	combined := combinePreKickoffRoster(game, rosterPlayers, priorNFLverseByTeam)
	resolver := db.NewBatchPlayerResolver(combined, nil)

	type oddsKey struct {
		book       string
		marketType string
		team       string
		playerName string
		side       string
	}
	type mappedOdds struct {
		row      db.Odds
		playerID string
		pref     db.OddsCandidate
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
			Price:      prop.Price,
			Link:       db.OptionalString(prop.Link),
			Sid:        db.OptionalString(prop.Sid),
			EventSid:   db.OptionalString(prop.EventSid),
			FetchedAt:  resp.FetchedAt,
		}
		linked := false
		playerID := ""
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
			playerID = resolved.AthleteID
			linked = resolved.Linked
		}

		cand := mappedOdds{
			row:      row,
			playerID: playerID,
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

	out := make([]archivedOddsRow, len(mapped))
	for i, m := range mapped {
		out[i] = archivedOddsRow{
			odds:        m.row,
			playerID:    m.playerID,
			archiveKey:  resp.Key,
			archiveHash: resp.BodySHA256,
			fetchedAt:   resp.FetchedAt,
		}
	}
	return out
}

func combinePreKickoffRoster(
	game db.Game,
	rosterPlayers []db.RosterPlayer,
	priorNFLverseByTeam map[string][]db.RosterPlayer,
) []db.RosterPlayer {
	combined := make([]db.RosterPlayer, 0, len(rosterPlayers))
	seen := make(map[string]bool, len(rosterPlayers))
	for _, rp := range rosterPlayers {
		combined = append(combined, rp)
		if rp.AthleteID != "" {
			seen[rp.AthleteID] = true
		}
	}
	for _, team := range []string{game.AwayTeam, game.HomeTeam} {
		if team == "" {
			continue
		}
		for _, rp := range priorNFLverseByTeam[team] {
			if rp.AthleteID != "" && seen[rp.AthleteID] {
				continue
			}
			if rp.AthleteID != "" {
				seen[rp.AthleteID] = true
			}
			combined = append(combined, rp)
		}
	}
	return combined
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

func attachSlipLegLineMoves(
	ctx context.Context,
	store *db.Store,
	slips []ReplayedSlip,
	rawLegs []db.Leg,
	gameByDBID map[string]db.Game,
	preKickoffOddsByGame map[string][]db.Odds,
	matchGames []odds.MatchGame,
	rosterByGame map[string][]db.RosterPlayer,
	priorNFLverseByTeam map[string][]db.RosterPlayer,
	linesCache map[string]decodedLinesSnapshot,
) {
	rawByID := make(map[int64]db.Leg, len(rawLegs))
	for _, dl := range rawLegs {
		rawByID[dl.ID] = dl
	}
	propsCache := make(map[string][]archivedOddsRow)

	for si := range slips {
		for li := range slips[si].Legs {
			rl := &slips[si].Legs[li]
			dl, ok := rawByID[rl.Leg.ID]
			if !ok || dl.GameID == nil || *dl.GameID == "" {
				continue
			}
			gameID := *dl.GameID
			preKickoffOdds := preKickoffOddsByGame[gameID]
			if len(preKickoffOdds) == 0 {
				continue
			}
			g, hasGame := gameByDBID[gameID]
			if !hasGame {
				continue
			}
			var creationOdds []db.Odds
			if !dl.CreatedAt.IsZero() && (g.Kickoff.IsZero() || dl.CreatedAt.Before(g.Kickoff)) {
				archived, _ := loadArchivedGameOddsAt(
					ctx,
					store,
					g,
					dl.CreatedAt,
					g.Kickoff,
					matchGames,
					rosterByGame[gameID],
					priorNFLverseByTeam,
					linesCache,
					propsCache,
				)
				if len(archived) > 0 {
					creationOdds = make([]db.Odds, len(archived))
					for i, a := range archived {
						creationOdds[i] = a.odds
					}
				}
			}
			rl.LineMove = computeLegLineMove(dl, creationOdds, preKickoffOdds)
		}
	}
}

// computeLegLineMove compares leg's implied probability at creation against the
// newest archived pre-kickoff price for the same book (when creationOdds
// uniquely identifies one book at that line and price) or the pre-kickoff
// consensus at the same line. Returns nil when no pre-kickoff row matches the
// leg's selection and exact line.
func computeLegLineMove(leg db.Leg, creationOdds, preKickoffOdds []db.Odds) *float64 {
	if leg.Odds == 0 {
		return nil
	}
	entryProb := parlay.ImpliedProb(leg.Odds)
	if entryProb <= 0 {
		return nil
	}

	closingByBook := make(map[string]float64)
	for _, row := range preKickoffOdds {
		if !row.MatchesSelection(leg) || !db.SameLine(row.Line, leg.Line) {
			continue
		}
		prob := parlay.ImpliedProb(row.Price)
		if prob <= 0 {
			continue
		}
		book := db.NormalizeBook(row.Book)
		if book == "" {
			continue
		}
		if _, exists := closingByBook[book]; !exists {
			closingByBook[book] = prob
		}
	}
	if len(closingByBook) == 0 {
		return nil
	}

	matchedBook := ""
	bookMatches := 0
	seenCreationBooks := make(map[string]bool)
	for _, row := range creationOdds {
		if !row.MatchesSelection(leg) || !db.SameLine(row.Line, leg.Line) || row.Price != leg.Odds {
			continue
		}
		book := db.NormalizeBook(row.Book)
		if book == "" || seenCreationBooks[book] {
			continue
		}
		seenCreationBooks[book] = true
		matchedBook = book
		bookMatches++
	}

	if bookMatches == 1 {
		if closingProb, ok := closingByBook[matchedBook]; ok {
			move := closingProb - entryProb
			return &move
		}
	}

	sum := 0.0
	for _, prob := range closingByBook {
		sum += prob
	}
	consensusProb := sum / float64(len(closingByBook))
	move := consensusProb - entryProb
	return &move
}
