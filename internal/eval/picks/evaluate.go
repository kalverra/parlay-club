package picks

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

const (
	defaultFallbackOdds = -110
	floatEpsilon        = 1e-9
)

// Evaluate grades external picks against archived pre-kickoff odds, rosters,
// and ESPN box scores in store, falling back to nflverse_player_weeks when no
// archived ESPN summary exists. It never writes to store.
func Evaluate(ctx context.Context, store *db.Store, picks []Pick, opts Options) (Report, error) {
	reg := opts.Registry
	if reg == nil {
		reg = DefaultRegistry()
	}

	filtered := filterPicks(picks, opts)
	var coverage Coverage
	coverage.RowsParsed = len(filtered)
	if len(filtered) == 0 {
		return buildReport(coverage, nil, nil), nil
	}

	excludedSlips := make(map[slipKey]bool)
	for _, p := range filtered {
		if p.Modifier.IsExcludedDFS() {
			coverage.ExcludedModifiers++
			if p.SlipID != "" {
				excludedSlips[makeSlipKey(p)] = true
			}
		}
	}
	coverage.ExcludedSlips = len(excludedSlips)

	idx, err := loadBacktestIndex(ctx, store, filtered)
	if err != nil {
		return Report{}, err
	}

	var evalLegs []evaluatedLeg
	slipOrder := make([]slipKey, 0)
	slipLegs := make(map[slipKey][]evaluatedLeg)
	incompleteSlips := make(map[slipKey]bool)

	for _, p := range filtered {
		if p.Modifier.IsExcludedDFS() {
			continue
		}

		sk, hasSlip := slipKeyForPick(p)
		el, status := evaluatePick(p, reg, idx, &coverage)
		if !status.includeLeg {
			if hasSlip {
				incompleteSlips[sk] = true
			}
			continue
		}
		if status.hasResult {
			evalLegs = append(evalLegs, el)
		}

		if !hasSlip || excludedSlips[sk] {
			continue
		}
		if !status.hasResult {
			incompleteSlips[sk] = true
			continue
		}
		if _, seen := slipLegs[sk]; !seen {
			slipOrder = append(slipOrder, sk)
		}
		slipLegs[sk] = append(slipLegs[sk], el)
	}

	var evalSlips []evaluatedSlip
	for _, sk := range slipOrder {
		if incompleteSlips[sk] {
			continue
		}
		legs := slipLegs[sk]
		if es, ok := settleSlip(sk, legs, reg); ok {
			evalSlips = append(evalSlips, es)
		}
	}

	return buildReport(coverage, evalLegs, evalSlips), nil
}

type evalStatus struct {
	includeLeg bool
	hasResult  bool
}

type slipKey struct {
	source   string
	picker   string
	format   string
	slipID   string
	slipType string
	row      int // non-zero only for standalone single-leg slips without slip_id
}

func makeSlipKey(p Pick) slipKey {
	return slipKey{
		source: strings.ToLower(strings.TrimSpace(p.Source)),
		picker: strings.ToLower(strings.TrimSpace(p.Picker)),
		format: strings.ToLower(strings.TrimSpace(p.Format)),
		slipID: strings.TrimSpace(p.SlipID),
	}
}

func slipKeyForPick(p Pick) (slipKey, bool) {
	if p.SlipID != "" {
		return makeSlipKey(p), true
	}
	f := strings.ToLower(strings.TrimSpace(p.Format))
	if f == FormatStraight || f == FormatStartOfWeek {
		return slipKey{
			source:   strings.ToLower(strings.TrimSpace(p.Source)),
			picker:   strings.ToLower(strings.TrimSpace(p.Picker)),
			format:   f,
			slipType: f,
			row:      p.Row,
		}, true
	}
	return slipKey{}, false
}

func filterPicks(picks []Pick, opts Options) []Pick {
	src := strings.ToLower(strings.TrimSpace(opts.Source))
	picker := strings.ToLower(strings.TrimSpace(opts.Picker))
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if src == "" && picker == "" && format == "" {
		return picks
	}
	out := make([]Pick, 0, len(picks))
	for _, p := range picks {
		if src != "" && strings.ToLower(strings.TrimSpace(p.Source)) != src {
			continue
		}
		if picker != "" && strings.ToLower(strings.TrimSpace(p.Picker)) != picker {
			continue
		}
		if format != "" && strings.ToLower(strings.TrimSpace(p.Format)) != format {
			continue
		}
		out = append(out, p)
	}
	return out
}

type weekKey struct {
	season     int
	seasonType int
	weekNum    int
}

type seasonTypeKey struct {
	season     int
	seasonType int
}

type gameData struct {
	game     db.Game
	score    grader.GameScore
	preGame  analyzer.Game
	slate    GameSlate
	box      *espn.BoxScore
	roster   []db.RosterPlayer
	resolver *db.BatchPlayerResolver
	closing  map[closingKey]float64
}

type closingKey struct {
	market    string
	team      string
	playerKey string
	side      string
}

type nflverseWeekData struct {
	byESPNID map[string]db.NFLversePlayerWeek
	byName   map[string][]db.NFLversePlayerWeek
}

type backtestIndex struct {
	gamesByWeek map[weekKey][]*gameData
	nflvByWeek  map[weekKey]*nflverseWeekData
	aliasByNorm map[string][]string
}

func loadBacktestIndex(ctx context.Context, store *db.Store, picks []Pick) (*backtestIndex, error) {
	neededWeeks := make(map[weekKey]bool)
	neededSeasons := make(map[seasonTypeKey]bool)
	for _, p := range picks {
		wk := weekKey{season: p.Season, seasonType: p.SeasonType, weekNum: p.Week}
		neededWeeks[wk] = true
		neededSeasons[seasonTypeKey{season: p.Season, seasonType: p.SeasonType}] = true
	}

	idx := &backtestIndex{
		gamesByWeek: make(map[weekKey][]*gameData),
		nflvByWeek:  make(map[weekKey]*nflverseWeekData),
		aliasByNorm: make(map[string][]string),
	}

	allESPNIDs := make(map[string]bool)
	for st := range neededSeasons {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, err := store.NFLversePlayerWeeksForSeasonTypes(ctx, st.season, st.seasonType)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.ESPNID != "" {
				allESPNIDs[row.ESPNID] = true
			}
			wk := weekKey{season: row.Season, seasonType: row.SeasonType, weekNum: row.WeekNum}
			if !neededWeeks[wk] {
				continue
			}
			wd := idx.nflvByWeek[wk]
			if wd == nil {
				wd = &nflverseWeekData{
					byESPNID: make(map[string]db.NFLversePlayerWeek),
					byName:   make(map[string][]db.NFLversePlayerWeek),
				}
				idx.nflvByWeek[wk] = wd
			}
			if row.ESPNID != "" {
				wd.byESPNID[row.ESPNID] = row
			}
			if norm := db.NormalizePlayerName(row.PlayerName); norm != "" {
				wd.byName[norm] = append(wd.byName[norm], row)
			}
		}
	}

	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return nil, err
	}
	weekLookup := make(map[weekKey]db.Week, len(allWeeks))
	for _, w := range allWeeks {
		weekLookup[weekKey{season: w.Season, seasonType: w.SeasonType, weekNum: w.WeekNum}] = w
	}

	type rawWeekGame struct {
		wk      weekKey
		game    db.Game
		odds    []db.Odds
		roster  []db.RosterPlayer
		box     *espn.BoxScore
		preGame analyzer.Game
	}
	var rawGames []rawWeekGame

	for wk := range neededWeeks {
		w, ok := weekLookup[wk]
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		weekGames, err := store.GamesForWeek(ctx, w.ID)
		if err != nil {
			return nil, err
		}
		matchGames := replay.BuildMatchGames(weekGames)
		archiveCache := replay.NewArchiveCache()
		for _, g := range weekGames {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			_, rosterPlayers := replay.LoadArchivedGameRoster(ctx, store, g)
			for _, rp := range rosterPlayers {
				if rp.AthleteID != "" {
					allESPNIDs[rp.AthleteID] = true
				}
			}
			preKickoffOdds := replay.LoadPreKickoffGameOdds(
				ctx,
				store,
				g,
				matchGames,
				rosterPlayers,
				archiveCache,
			)
			preGame := replay.BuildBasePreKickoffGame(g)
			replay.AttachPreKickoffOddsSignals(&preGame, g, preKickoffOdds)
			box := loadArchivedBoxScore(ctx, store, g.ID)
			rawGames = append(rawGames, rawWeekGame{
				wk:      wk,
				game:    g,
				odds:    preKickoffOdds,
				roster:  rosterPlayers,
				box:     box,
				preGame: preGame,
			})
		}
	}

	var aliases []db.NFLversePlayerAlias
	if len(allESPNIDs) > 0 {
		ids := make([]string, 0, len(allESPNIDs))
		for id := range allESPNIDs {
			ids = append(ids, id)
		}
		aliases, err = store.NFLversePlayerAliasesForESPNIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, a := range aliases {
			if a.NormName != "" && a.ESPNID != "" {
				idx.aliasByNorm[a.NormName] = append(idx.aliasByNorm[a.NormName], a.ESPNID)
			}
		}
	}

	for _, rg := range rawGames {
		slate, closing := buildGameSlateAndClosing(rg.game, rg.wk, rg.odds, rg.roster, rg.preGame)
		resolver := db.NewBatchPlayerResolver(rg.roster, nil).WithAliases(aliases)
		gd := &gameData{
			game: rg.game,
			score: grader.GameScore{
				HomeTeam:  rg.game.HomeTeam,
				AwayTeam:  rg.game.AwayTeam,
				HomeScore: rg.game.HomeScore,
				AwayScore: rg.game.AwayScore,
				Final:     rg.game.Status == db.GameFinal,
			},
			preGame:  rg.preGame,
			slate:    slate,
			box:      rg.box,
			roster:   rg.roster,
			resolver: resolver,
			closing:  closing,
		}
		idx.gamesByWeek[rg.wk] = append(idx.gamesByWeek[rg.wk], gd)
	}

	return idx, nil
}

func loadArchivedBoxScore(ctx context.Context, store *db.Store, gameID string) *espn.BoxScore {
	resp, ok, err := store.LatestAPIResponse(ctx, db.ArchiveSummaryKey(gameID))
	if err != nil || !ok {
		return nil
	}
	body, err := store.APIResponseBody(ctx, resp.BodySHA256)
	if err != nil {
		return nil
	}
	box, err := espn.ParseBoxScoreJSON(body)
	if err != nil {
		return nil
	}
	return &box
}

type slateGroupKey struct {
	market     string
	team       string
	playerKey  string
	side       string
	hasLine    bool
	lineScaled int64
	isAlt      bool
}

type slateGroup struct {
	playerID   string
	playerName string
	team       string
	position   string
	market     string
	side       string
	line       *float64
	isAlt      bool
	byBook     map[string]float64
	allProbs   []float64
}

func buildGameSlateAndClosing(
	g db.Game,
	wk weekKey,
	rows []db.Odds,
	roster []db.RosterPlayer,
	preGame analyzer.Game,
) (GameSlate, map[closingKey]float64) {
	groups, closing := groupOddsForSlate(g, rows, roster)
	legs := buildSlateLegs(g.ID, groups, preGame)
	return GameSlate{
		GameID:   g.ID,
		Season:   wk.season,
		Week:     wk.weekNum,
		HomeTeam: strings.ToUpper(strings.TrimSpace(g.HomeTeam)),
		AwayTeam: strings.ToUpper(strings.TrimSpace(g.AwayTeam)),
		Legs:     legs,
	}, closing
}

func groupOddsForSlate(
	g db.Game,
	rows []db.Odds,
	roster []db.RosterPlayer,
) (map[slateGroupKey]*slateGroup, map[closingKey]float64) {
	rosterIdx := indexRoster(roster)
	groups := make(map[slateGroupKey]*slateGroup, len(rows))
	closingLines := make(map[closingKey][]float64)
	homeTeam := strings.ToUpper(strings.TrimSpace(g.HomeTeam))
	awayTeam := strings.ToUpper(strings.TrimSpace(g.AwayTeam))

	for _, row := range rows {
		prob := parlay.ImpliedProb(row.Price)
		if !(prob > 0 && prob < 1) {
			continue
		}
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		if market == "" {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		side := strings.ToUpper(strings.TrimSpace(row.Side))
		if market == MarketAnytimeTD && side == "" {
			side = SideYes
		}
		if market == MarketTotal {
			team = ""
		}

		playerName := strings.TrimSpace(row.PlayerName)
		normPlayer := db.NormalizePlayerName(playerName)
		var playerID, position string
		if normPlayer != "" {
			if entry, ok := lookupRoster(rosterIdx, normPlayer, team); ok {
				playerID = entry.athleteID
				position = entry.position
				if team == "" && market != MarketTotal && (entry.team == homeTeam || entry.team == awayTeam) {
					team = entry.team
				}
			}
		}

		playerKey := normPlayer
		if playerID != "" {
			playerKey = playerID
		}

		key := slateGroupKey{
			market:    market,
			team:      team,
			playerKey: playerKey,
			side:      side,
			isAlt:     row.IsAlt,
		}
		if row.Line != nil {
			key.hasLine = true
			key.lineScaled = int64(math.Round(*row.Line * 1e6))
			if !row.IsAlt {
				ck := closingKey{market: market, team: team, playerKey: normPlayer, side: side}
				closingLines[ck] = append(closingLines[ck], *row.Line)
				if playerID != "" {
					ckID := closingKey{market: market, team: team, playerKey: playerID, side: side}
					closingLines[ckID] = append(closingLines[ckID], *row.Line)
				}
			}
		}

		grp, exists := groups[key]
		if !exists {
			var lineCopy *float64
			if row.Line != nil {
				v := *row.Line
				lineCopy = &v
			}
			grp = &slateGroup{
				playerID:   playerID,
				playerName: playerName,
				team:       team,
				position:   position,
				market:     market,
				side:       side,
				line:       lineCopy,
				isAlt:      row.IsAlt,
				byBook:     make(map[string]float64),
			}
			groups[key] = grp
		}
		book := strings.ToLower(strings.TrimSpace(row.Book))
		if book != "" {
			if _, seen := grp.byBook[book]; !seen {
				grp.byBook[book] = prob
			}
		} else {
			grp.allProbs = append(grp.allProbs, prob)
		}
	}

	closing := make(map[closingKey]float64, len(closingLines))
	for ck, vals := range closingLines {
		closing[ck] = medianFloat64(vals)
	}
	return groups, closing
}

func buildSlateLegs(
	gameID string,
	groups map[slateGroupKey]*slateGroup,
	preGame analyzer.Game,
) []SlateLeg {
	keys := make([]slateGroupKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, compareSlateGroupKeys)

	legs := make([]SlateLeg, 0, len(keys))
	for _, k := range keys {
		grp := groups[k]
		probs := make([]float64, 0, len(grp.byBook)+len(grp.allProbs))
		for _, p := range grp.byBook {
			probs = append(probs, p)
		}
		probs = append(probs, grp.allProbs...)
		if len(probs) == 0 {
			continue
		}
		medProb := medianFloat64(probs)
		if !(medProb > 0 && medProb < 1) {
			continue
		}
		american := parlay.DecimalToAmerican(1.0 / medProb)
		if american == 0 {
			continue
		}
		rep := analyzer.GradeLeg(analyzer.Leg{
			GameID:     gameID,
			Market:     grp.market,
			Team:       grp.team,
			PlayerID:   grp.playerID,
			PlayerName: grp.playerName,
			Position:   grp.position,
			Side:       grp.side,
			Line:       grp.line,
			Odds:       american,
		}, preGame, true)
		var fairProb float64
		if rep.Hit.NoVig {
			fairProb = rep.Hit.Prob
		}
		legs = append(legs, SlateLeg{
			PlayerID:   grp.playerID,
			PlayerName: grp.playerName,
			Team:       grp.team,
			Position:   grp.position,
			Market:     grp.market,
			Side:       grp.side,
			Line:       grp.line,
			Odds:       american,
			FairProb:   fairProb,
			IsAlt:      grp.isAlt,
		})
	}
	return legs
}

func compareSlateGroupKeys(a, b slateGroupKey) int {
	if c := cmp.Compare(a.market, b.market); c != 0 {
		return c
	}
	if c := cmp.Compare(a.team, b.team); c != 0 {
		return c
	}
	if c := cmp.Compare(a.playerKey, b.playerKey); c != 0 {
		return c
	}
	if c := cmp.Compare(a.side, b.side); c != 0 {
		return c
	}
	if a.isAlt != b.isAlt {
		if !a.isAlt {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.lineScaled, b.lineScaled)
}

type rosterEntry struct {
	athleteID string
	position  string
	team      string
}

func indexRoster(players []db.RosterPlayer) map[string]rosterEntry {
	idx := make(map[string]rosterEntry, len(players)*2)
	for _, p := range players {
		norm := p.NormName
		if norm == "" {
			norm = db.NormalizePlayerName(p.FullName)
		}
		if norm == "" || p.AthleteID == "" {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(p.Team))
		entry := rosterEntry{
			athleteID: p.AthleteID,
			position:  strings.ToUpper(strings.TrimSpace(p.Position)),
			team:      team,
		}
		if team != "" {
			idx[norm+"|"+team] = entry
		}
		if _, ok := idx[norm]; !ok {
			idx[norm] = entry
		}
	}
	return idx
}

func lookupRoster(idx map[string]rosterEntry, normName, team string) (rosterEntry, bool) {
	if team != "" {
		if entry, ok := idx[normName+"|"+team]; ok {
			return entry, true
		}
	}
	entry, ok := idx[normName]
	return entry, ok
}

type resolvedLeg struct {
	pick       Pick
	market     string
	side       string
	line       *float64
	odds       int
	playerID   string
	playerName string
	team       string
	pos        string
	game       *gameData
	nflv       *db.NFLversePlayerWeek
	proxyUsed  bool
	proxyFair  float64
}

func evaluatePick(p Pick, reg *Registry, idx *backtestIndex, cov *Coverage) (evaluatedLeg, evalStatus) {
	rl, ok := resolvePickTarget(p, reg, idx, cov)
	if !ok {
		return evaluatedLeg{}, evalStatus{}
	}

	result := gradeResolvedPick(rl, cov)
	switch result {
	case parlay.Pending:
		cov.Pending++
		return evaluatedLeg{}, evalStatus{}
	case parlay.NeedsGrading:
		cov.NeedsGrading++
		return evaluatedLeg{}, evalStatus{}
	}

	breakEvenProb, hasBreakEven := resolveBreakEven(&rl, reg, cov)
	el := evaluatedLeg{
		pick:          p,
		market:        rl.market,
		side:          rl.side,
		line:          rl.line,
		odds:          rl.odds,
		result:        result,
		breakEvenProb: breakEvenProb,
		hasBreakEven:  hasBreakEven,
	}
	if rl.odds != 0 {
		el.decimalOdds = parlay.AmericanToDecimal(rl.odds)
		if el.decimalOdds > 1 {
			el.priced = true
			switch result {
			case parlay.Won:
				el.unitPL = el.decimalOdds - 1.0
			case parlay.Lost:
				el.unitPL = -1.0
			case parlay.Push, parlay.Void:
				el.unitPL = 0
			}
		}
	}

	attachLegCLV(&el, rl, cov)
	return el, evalStatus{includeLeg: true, hasResult: true}
}

func resolvePickTarget(p Pick, reg *Registry, idx *backtestIndex, cov *Coverage) (resolvedLeg, bool) {
	wk := weekKey{season: p.Season, seasonType: p.SeasonType, weekNum: p.Week}
	mapper, isLineLess := reg.ProxyMapper(p.Format)
	rl := resolvedLeg{
		pick:       p,
		market:     p.Market,
		side:       p.Side,
		line:       p.Line,
		odds:       p.Odds,
		playerName: p.Player,
		team:       p.Team,
		pos:        p.Position,
	}

	if isTeamMarket(rl.market) || rl.market == MarketTotal {
		rl.game = findGameByTeam(idx.gamesByWeek[wk], rl.team)
		if rl.game == nil {
			cov.NeedsGrading++
			return resolvedLeg{}, false
		}
	} else {
		rl.game, rl.nflv, rl.playerID, rl.playerName, rl.team, rl.pos = resolvePlayer(
			p,
			idx.gamesByWeek[wk],
			idx.nflvByWeek[wk],
			idx.aliasByNorm,
		)
		if rl.game == nil && rl.nflv == nil {
			cov.UnmatchedPlayer++
			return resolvedLeg{}, false
		}
	}

	if isLineLess && rl.market == "" {
		if rl.game == nil || len(rl.game.slate.Legs) == 0 {
			cov.UnmatchedProxy++
			return resolvedLeg{}, false
		}
		proxyPick := p
		if rl.playerName != "" {
			proxyPick.Player = rl.playerName
		}
		proxyPick.Team = rl.team
		proxyPick.Position = rl.pos
		mapped, ok := mapper.Map(proxyPick, rl.game.slate)
		if !ok {
			cov.UnmatchedProxy++
			return resolvedLeg{}, false
		}
		rl.market = mapped.Market
		rl.side = mapped.Side
		rl.line = mapped.Line
		rl.odds = mapped.Odds
		rl.playerID = mapped.PlayerID
		if mapped.PlayerName != "" {
			rl.playerName = mapped.PlayerName
		}
		if mapped.Team != "" {
			rl.team = mapped.Team
		}
		if mapped.Position != "" {
			rl.pos = mapped.Position
		}
		rl.proxyFair = mapped.FairProb
		rl.proxyUsed = true
	}

	return rl, true
}

func gradeResolvedPick(rl resolvedLeg, cov *Coverage) parlay.Result {
	switch {
	case rl.game != nil && (isTeamMarket(rl.market) || rl.market == MarketTotal):
		res := grader.GradeLeg(grader.LegInput{
			Market: rl.market,
			Team:   rl.team,
			Side:   rl.side,
			Line:   rl.line,
		}, rl.game.score, rl.game.box)
		if res != parlay.Pending && res != parlay.NeedsGrading {
			cov.GradedArchive++
		}
		return res
	case rl.game != nil && rl.game.box != nil && rl.game.box.HasStats:
		res := grader.GradeLeg(grader.LegInput{
			Market:     rl.market,
			Team:       rl.team,
			PlayerID:   rl.playerID,
			PlayerName: rl.playerName,
			Side:       rl.side,
			Line:       rl.line,
		}, rl.game.score, rl.game.box)
		if res != parlay.Pending && res != parlay.NeedsGrading {
			cov.GradedArchive++
		}
		return res
	case rl.nflv != nil:
		res := gradeNFLversePlayerProp(rl.market, rl.side, rl.line, *rl.nflv)
		if res != parlay.NeedsGrading {
			cov.GradedNFLverse++
		}
		return res
	case rl.game != nil && !rl.game.score.Final:
		return parlay.Pending
	default:
		return parlay.NeedsGrading
	}
}

func resolveBreakEven(rl *resolvedLeg, reg *Registry, cov *Coverage) (float64, bool) {
	if model, ok := reg.PayoutModel(rl.pick.Format); ok && rl.pick.SlipType != "" {
		if be, hasBE := model.BreakEvenProb(rl.pick.SlipType); hasBE {
			return be, true
		}
	}
	if rl.odds == 0 && (rl.pick.Format == FormatStraight || rl.pick.Format == FormatStartOfWeek || rl.proxyUsed) {
		rl.odds = defaultFallbackOdds
		cov.UnpricedFallback++
	}
	if rl.odds != 0 {
		if ip := parlay.ImpliedProb(rl.odds); ip > 0 && ip < 1 {
			return ip, true
		}
	}
	return 0, false
}

func attachLegCLV(el *evaluatedLeg, rl resolvedLeg, cov *Coverage) {
	if rl.game == nil {
		return
	}
	closingLine, hasClosing := lookupClosingLine(
		rl.game.closing,
		rl.market,
		rl.team,
		rl.playerID,
		rl.playerName,
		rl.side,
	)
	sameLine := true
	if hasClosing && rl.line != nil {
		switch rl.side {
		case SideOver:
			el.lineCLV = closingLine - *rl.line
			el.hasLineCLV = true
		case SideUnder:
			el.lineCLV = *rl.line - closingLine
			el.hasLineCLV = true
		}
		sameLine = math.Abs(closingLine-*rl.line) < floatEpsilon
		if el.hasLineCLV {
			cov.CLVLineSamples++
		}
	}

	var fairProb float64
	if rl.proxyUsed && rl.proxyFair > 0 && rl.proxyFair < 1 {
		fairProb = rl.proxyFair
	} else if len(rl.game.preGame.Quotes) > 0 {
		rep := analyzer.GradeLeg(analyzer.Leg{
			GameID:     rl.game.game.ID,
			Market:     rl.market,
			Team:       rl.team,
			PlayerID:   rl.playerID,
			PlayerName: rl.playerName,
			Position:   rl.pos,
			Side:       rl.side,
			Line:       rl.line,
			Odds:       rl.odds,
		}, rl.game.preGame, true)
		if rep.Hit.NoVig && rep.Hit.Prob > 0 && rep.Hit.Prob < 1 {
			fairProb = rep.Hit.Prob
		}
	}

	if (rl.proxyUsed || rl.line == nil || !hasClosing || sameLine) &&
		fairProb > 0 && fairProb < 1 && el.hasBreakEven {
		el.probCLV = fairProb - el.breakEvenProb
		el.hasProbCLV = true
		cov.CLVProbSamples++
	}
}

func findGameByTeam(games []*gameData, team string) *gameData {
	t := strings.ToUpper(strings.TrimSpace(team))
	if t == "" {
		return nil
	}
	for _, gd := range games {
		if strings.EqualFold(gd.game.HomeTeam, t) || strings.EqualFold(gd.game.AwayTeam, t) {
			return gd
		}
	}
	return nil
}

func resolvePlayer(
	p Pick,
	games []*gameData,
	nflv *nflverseWeekData,
	aliasByNorm map[string][]string,
) (gd *gameData, nw *db.NFLversePlayerWeek, playerID, playerName, team, pos string) {
	normName := db.NormalizePlayerName(p.Player)
	playerName = p.Player
	team = strings.ToUpper(strings.TrimSpace(p.Team))
	pos = strings.ToUpper(strings.TrimSpace(p.Position))

	// First try archived games in the week.
	gd, playerID, playerName, team, pos = resolveArchivedGamePlayer(games, p.Player, normName, playerName, team, pos)

	// Look up matching nflverse_player_weeks row (used as fallback grader or for position inference).
	if nflv != nil {
		if playerID != "" {
			if row, ok := nflv.byESPNID[playerID]; ok {
				r := row
				nw = &r
				if playerName == p.Player && row.PlayerName != "" {
					playerName = row.PlayerName
				}
			}
		}
		if nw == nil && normName != "" {
			if row, ok := findNFLverseByName(nflv, normName, team, aliasByNorm); ok {
				r := row
				nw = &r
				if playerID == "" {
					playerID = row.ESPNID
				}
				if row.PlayerName != "" {
					playerName = row.PlayerName
				}
				if team == "" {
					team = strings.ToUpper(strings.TrimSpace(row.Team))
				}
				if pos == "" {
					pos = strings.ToUpper(strings.TrimSpace(row.Position))
				}
			}
		}
		if gd == nil && nw != nil && nw.Team != "" {
			gd = findGameByTeam(games, nw.Team)
		}
	}

	return gd, nw, playerID, playerName, team, pos
}

func resolveArchivedGamePlayer(
	games []*gameData,
	rawName, normName, playerName, team, pos string,
) (gd *gameData, playerID, outName, outTeam, outPos string) {
	outName, outTeam, outPos = playerName, team, pos
	for _, g := range games {
		if outTeam != "" && !strings.EqualFold(g.game.HomeTeam, outTeam) &&
			!strings.EqualFold(g.game.AwayTeam, outTeam) {
			continue
		}
		if g.resolver != nil && normName != "" {
			if rp := g.resolver.ResolveGamePlayer(
				g.game.ID,
				rawName,
				outTeam,
				g.game.HomeTeam,
				g.game.AwayTeam,
			); rp.AthleteID != "" {
				playerID = rp.AthleteID
				if rp.Name != "" {
					outName = rp.Name
				}
				if outTeam == "" {
					outTeam = strings.ToUpper(strings.TrimSpace(rp.Team))
				}
				if outPos == "" {
					outPos = strings.ToUpper(strings.TrimSpace(rp.Position))
				}
				return g, playerID, outName, outTeam, outPos
			}
		}
		// Also check archived box score players if roster was empty.
		if g.box != nil && normName != "" {
			if bp, ok := grader.FindPlayer(g.box.Players, "", normName, outTeam); ok {
				playerID = bp.PlayerID
				if bp.DisplayName != "" {
					outName = bp.DisplayName
				}
				if outTeam == "" {
					outTeam = strings.ToUpper(strings.TrimSpace(bp.TeamAbbrev))
				}
				return g, playerID, outName, outTeam, outPos
			}
		}
	}
	return nil, "", outName, outTeam, outPos
}

func findNFLverseByName(
	nflv *nflverseWeekData,
	normName, team string,
	aliasByNorm map[string][]string,
) (db.NFLversePlayerWeek, bool) {
	if rows := nflv.byName[normName]; len(rows) > 0 {
		if team != "" {
			for _, r := range rows {
				if strings.EqualFold(r.Team, team) {
					return r, true
				}
			}
		}
		if len(rows) == 1 || team == "" {
			return rows[0], true
		}
	}
	for _, espnID := range aliasByNorm[normName] {
		if row, ok := nflv.byESPNID[espnID]; ok {
			if team == "" || strings.EqualFold(row.Team, team) {
				return row, true
			}
		}
	}
	return db.NFLversePlayerWeek{}, false
}

func gradeNFLversePlayerProp(market, side string, line *float64, row db.NFLversePlayerWeek) parlay.Result {
	m := strings.ToUpper(strings.TrimSpace(market))
	s := strings.ToUpper(strings.TrimSpace(side))
	if m == MarketAnytimeTD {
		if s == "" {
			s = SideYes
		}
		target := db.TDTarget(line)
		// nflverse_player_weeks tracks rushing and receiving TDs (not return TDs).
		scored := row.RushTDs+row.RecTDs >= target
		switch s {
		case SideYes:
			if scored {
				return parlay.Won
			}
			return parlay.Lost
		case SideNo:
			if scored {
				return parlay.Lost
			}
			return parlay.Won
		default:
			return parlay.NeedsGrading
		}
	}
	if line == nil || (s != SideOver && s != SideUnder) {
		return parlay.NeedsGrading
	}
	var stat float64
	switch m {
	case MarketPassYds:
		stat = float64(row.PassYds)
	case MarketPassTDs:
		stat = float64(row.PassTDs)
	case MarketPassAtt:
		stat = float64(row.PassAtt)
	case MarketPassRushYds:
		stat = float64(row.PassYds + row.RushYds)
	case MarketRushYds:
		stat = float64(row.RushYds)
	case MarketRushAtt:
		stat = float64(row.Carries)
	case MarketRushTDs:
		stat = float64(row.RushTDs)
	case MarketRecYds:
		stat = float64(row.RecYds)
	case MarketReceptions:
		stat = float64(row.Receptions)
	case MarketTargets:
		stat = float64(row.Targets)
	case MarketRecTDs:
		stat = float64(row.RecTDs)
	case MarketRushRecYds:
		stat = float64(row.RushYds + row.RecYds)
	case MarketKickerPts:
		stat = float64(row.KickerPts)
	default:
		return parlay.NeedsGrading
	}
	diff := stat - *line
	if math.Abs(diff) < floatEpsilon {
		return parlay.Push
	}
	if s == SideOver {
		if diff > 0 {
			return parlay.Won
		}
		return parlay.Lost
	}
	if diff < 0 {
		return parlay.Won
	}
	return parlay.Lost
}

func lookupClosingLine(
	closing map[closingKey]float64,
	market, team, playerID, playerName, side string,
) (float64, bool) {
	if len(closing) == 0 {
		return 0, false
	}
	m := strings.ToUpper(strings.TrimSpace(market))
	t := strings.ToUpper(strings.TrimSpace(team))
	if m == MarketTotal {
		t = ""
	}
	s := strings.ToUpper(strings.TrimSpace(side))
	if playerID != "" {
		if v, ok := closing[closingKey{market: m, team: t, playerKey: playerID, side: s}]; ok {
			return v, true
		}
		if t != "" {
			if v, ok := closing[closingKey{market: m, team: "", playerKey: playerID, side: s}]; ok {
				return v, true
			}
		}
	}
	norm := db.NormalizePlayerName(playerName)
	if v, ok := closing[closingKey{market: m, team: t, playerKey: norm, side: s}]; ok {
		return v, true
	}
	if t != "" {
		if v, ok := closing[closingKey{market: m, team: "", playerKey: norm, side: s}]; ok {
			return v, true
		}
	}
	return 0, false
}

func settleSlip(sk slipKey, legs []evaluatedLeg, reg *Registry) (evaluatedSlip, bool) {
	if len(legs) == 0 {
		return evaluatedSlip{}, false
	}
	model, ok := reg.PayoutModel(sk.format)
	if !ok {
		return evaluatedSlip{}, false
	}
	slipType := sk.slipType
	if slipType == "" {
		slipType = legs[0].pick.SlipType
	}
	if slipType == "" {
		slipType = sk.format
	}

	results := make([]parlay.Result, len(legs))
	decimalOdds := make([]float64, len(legs))
	active := 0
	wins := 0
	combinedProb := 1.0
	hasCombinedProb := true
	for i, el := range legs {
		results[i] = el.result
		decimalOdds[i] = el.decimalOdds
		switch el.result {
		case parlay.Won:
			active++
			wins++
		case parlay.Lost:
			active++
		}
		if el.decimalOdds > 1 {
			combinedProb *= 1.0 / el.decimalOdds
		} else {
			hasCombinedProb = false
		}
	}

	ret, settled := model.Settle(slipType, results, decimalOdds)
	if !settled {
		return evaluatedSlip{}, false
	}

	var outcome slipOutcome
	switch {
	case active == 0 || math.Abs(ret-1.0) < floatEpsilon:
		outcome = slipOutcomeRefund
	case wins == active:
		outcome = slipOutcomeWon
	case ret > 0:
		outcome = slipOutcomePartial
	default:
		outcome = slipOutcomeLost
	}

	beProb, hasBE := model.BreakEvenProb(slipType)
	if !hasBE && hasCombinedProb && combinedProb > 0 && combinedProb < 1 {
		beProb = combinedProb
		hasBE = true
	}

	return evaluatedSlip{
		source:        legs[0].pick.Source,
		picker:        legs[0].pick.Picker,
		format:        legs[0].pick.Format,
		slipType:      slipType,
		outcome:       outcome,
		returnMult:    ret,
		breakEvenProb: beProb,
		hasBreakEven:  hasBE,
		legWins:       wins,
		legDecided:    active,
	}, true
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := slices.Clone(vals)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2.0
}
