package analyzer

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	lineMatchEpsilon   = 1e-6
	minTier3BookCount  = 3
	sharpTier1         = 1
	sharpTier2         = 2
	sharpTier3         = 3
	sharpTier4         = 4
	consensusBookLabel = "market consensus"
)

// SharpKey identifies a single pickable selection for sharp-book comparison.
type SharpKey struct {
	MarketType string
	Team       string // normalized upper; "" for TOTAL
	PlayerName string // normalized lower via db.NormalizePlayerName; "" for game/team markets
	Side       string // TEAM, OVER, UNDER
}

// SharpLineKey identifies a single pickable selection at a specific line for
// line-exact Tier 3 consensus and Tier 4 same-book two-way lookup.
type SharpLineKey struct {
	SharpKey
	HasLine    bool
	LineScaled int64 // int64(math.Round(*line * 1e6)) when HasLine is true
}

func makeSharpLineKey(key SharpKey, line *float64) SharpLineKey {
	lk := SharpLineKey{SharpKey: key}
	if line != nil {
		lk.HasLine = true
		lk.LineScaled = int64(math.Round(*line * 1e6))
	}
	return lk
}

// SharpQuote holds the de-vigged fair benchmark for one selection.
type SharpQuote struct {
	Line          *float64
	FairProb      float64 // de-vigged probability (0..1)
	PowerFairProb float64 // Power-method de-vigged probability (0..1)
	VigPct        float64 // overround vig as a decimal fraction (overround - 1)
	FairAmerican  int     // DecimalToAmerican(1 / FairProb)
	Source        string  // "Pinnacle", "Circa", "Bookmaker", "LowVig", "BetOnline", or "market consensus"
	Tier          int     // 1 = sharpest, 2 = sharp US-region, 3 = consensus
	BookCount     int     // number of books contributing to the selected tier/bucket
}

type bookTierInfo struct {
	tier     int
	priority int
	label    string
}

var sharpBookTiers = map[string]bookTierInfo{
	"pinnacle":    {tier: sharpTier1, priority: 1, label: "Pinnacle"},
	"circa":       {tier: sharpTier1, priority: 2, label: "Circa"},
	"bookmaker":   {tier: sharpTier1, priority: 3, label: "Bookmaker"},
	"lowvig":      {tier: sharpTier2, priority: 1, label: "LowVig"},
	"betonlineag": {tier: sharpTier2, priority: 2, label: "BetOnline"},
}

// excludedTier3Books lists DFS pick'em apps and peer-to-peer exchanges whose
// pricing models or liquidity differ from traditional sportsbooks.
var excludedTier3Books = map[string]bool{
	"prizepicks":       true,
	"underdog":         true,
	"sleeper":          true,
	"betr":             true,
	"betr_us_dfs":      true,
	"dabble":           true,
	"parlayplay":       true,
	"boom":             true,
	"chalkboard":       true,
	"jockmkt":          true,
	"ownersbox":        true,
	"splash":           true,
	"thrive":           true,
	"novig":            true,
	"prophetx":         true,
	"prophet_exchange": true,
	"betopenly":        true,
	"kalshi":           true,
	"polymarket":       true,
	"sporttrade":       true,
	"betfair":          true,
	"betfair_ex_eu":    true,
	"betfair_ex_uk":    true,
	"smarkets":         true,
	"matchbook":        true,
}

type bookCandidate struct {
	book          string
	tier          int
	priority      int
	label         string
	line          *float64
	fairProb      float64
	powerFairProb float64
	vigPct        float64
}

type gameBookGroup struct {
	gameID string
	book   string
}

type overUnderKey struct {
	marketType string
	team       string
	playerName string
}

// BuildSharpBenchmarks computes tiered, de-vigged sharp benchmarks per game and
// selection from current odds rows (typically db.CurrentOdds). One-sided
// markets, DFS/exchange books in Tier 3, and pairs with invalid overround are
// skipped cleanly.
func BuildSharpBenchmarks(rows []db.Odds) map[string]map[SharpKey]SharpQuote {
	byGameBook := groupOddsByGameBook(rows)
	if len(byGameBook) == 0 {
		return nil
	}

	// candidates[gameID][SharpKey] -> list of per-book de-vigged candidates.
	candidates := make(map[string]map[SharpKey][]bookCandidate)

	for gb, bookRows := range byGameBook {
		info, isSharp := sharpBookTiers[gb.book]
		if !isSharp {
			if excludedTier3Books[gb.book] {
				continue
			}
			info = bookTierInfo{tier: sharpTier3, priority: 99, label: consensusBookLabel}
		}

		paired := pairBookRows(bookRows)
		if len(paired) == 0 {
			continue
		}
		gameMap := candidates[gb.gameID]
		if gameMap == nil {
			gameMap = make(map[SharpKey][]bookCandidate)
			candidates[gb.gameID] = gameMap
		}
		for key, quote := range paired {
			gameMap[key] = append(gameMap[key], bookCandidate{
				book:          gb.book,
				tier:          info.tier,
				priority:      info.priority,
				label:         info.label,
				line:          quote.line,
				fairProb:      quote.fairProb,
				powerFairProb: quote.powerFairProb,
				vigPct:        quote.vigPct,
			})
		}
	}

	out := make(map[string]map[SharpKey]SharpQuote, len(candidates))
	for gameID, byKey := range candidates {
		gameOut := make(map[SharpKey]SharpQuote)
		for key, list := range byKey {
			if sq, ok := selectTieredQuote(list); ok {
				gameOut[key] = sq
			}
		}
		if len(gameOut) > 0 {
			out[gameID] = gameOut
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// BuildSharpLineBenchmarks computes line-keyed, de-vigged benchmarks per game,
// selection, and line. Unlike BuildSharpBenchmarks, it retains every line where
// a book posts both sides and falls back to Tier 4 (same-book two-way de-vig)
// when fewer than 3 traditional books quote that exact line.
func BuildSharpLineBenchmarks(rows []db.Odds) map[string]map[SharpLineKey]SharpQuote {
	byGameBook := groupOddsByGameBook(rows)
	if len(byGameBook) == 0 {
		return nil
	}

	candidates := make(map[string]map[SharpLineKey][]bookCandidate)

	for gb, bookRows := range byGameBook {
		info, isSharp := sharpBookTiers[gb.book]
		if !isSharp {
			if excludedTier3Books[gb.book] {
				continue
			}
			info = bookTierInfo{tier: sharpTier3, priority: 99, label: consensusBookLabel}
		}

		paired := pairBookRowsAllLines(bookRows)
		if len(paired) == 0 {
			continue
		}
		gameMap := candidates[gb.gameID]
		if gameMap == nil {
			gameMap = make(map[SharpLineKey][]bookCandidate)
			candidates[gb.gameID] = gameMap
		}
		for key, quote := range paired {
			gameMap[key] = append(gameMap[key], bookCandidate{
				book:          gb.book,
				tier:          info.tier,
				priority:      info.priority,
				label:         info.label,
				line:          quote.line,
				fairProb:      quote.fairProb,
				powerFairProb: quote.powerFairProb,
				vigPct:        quote.vigPct,
			})
		}
	}

	out := make(map[string]map[SharpLineKey]SharpQuote, len(candidates))
	for gameID, byKey := range candidates {
		gameOut := make(map[SharpLineKey]SharpQuote)
		for key, list := range byKey {
			if sq, ok := selectLineTieredQuote(list); ok {
				gameOut[key] = sq
			}
		}
		if len(gameOut) > 0 {
			out[gameID] = gameOut
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func groupOddsByGameBook(rows []db.Odds) map[gameBookGroup][]db.Odds {
	if len(rows) == 0 {
		return nil
	}
	byGameBook := make(map[gameBookGroup][]db.Odds)
	for _, row := range rows {
		book := db.NormalizeBook(row.Book)
		if row.GameID == "" || book == "" || row.Price == 0 {
			continue
		}
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		side := strings.ToUpper(strings.TrimSpace(row.Side))
		if market == "" || market == "ANYTIME_TD" || side == "YES" {
			continue
		}
		if side != "TEAM" && side != "OVER" && side != "UNDER" {
			continue
		}
		key := gameBookGroup{gameID: row.GameID, book: book}
		byGameBook[key] = append(byGameBook[key], row)
	}
	return byGameBook
}

type pairedSide struct {
	line          *float64
	fairProb      float64
	powerFairProb float64
	vigPct        float64
}

func pairBookRows(rows []db.Odds) map[SharpKey]pairedSide {
	primary := make([]db.Odds, 0, len(rows))
	hasAlt := false
	for _, row := range rows {
		if row.IsAlt {
			hasAlt = true
			continue
		}
		primary = append(primary, row)
	}
	if !hasAlt {
		return pairBookRowsSingle(rows)
	}
	out := pairBookRowsSingle(rows)
	maps.Copy(out, pairBookRowsSingle(primary))
	return out
}

func pairBookRowsSingle(rows []db.Odds) map[SharpKey]pairedSide {
	mlRows, spreadRows, ouRows := splitBookRows(rows)
	out := make(map[SharpKey]pairedSide)
	pairML(mlRows, func(k SharpKey, s pairedSide) { out[k] = s })
	pairSpread(spreadRows, out)
	pairOverUnder(ouRows, out)
	return out
}

func pairBookRowsAllLines(rows []db.Odds) map[SharpLineKey]pairedSide {
	mlRows, spreadRows, ouRows := splitBookRows(rows)
	out := make(map[SharpLineKey]pairedSide)
	pairML(mlRows, func(k SharpKey, s pairedSide) {
		out[makeSharpLineKey(k, s.line)] = s
	})
	pairSpreadAllLines(spreadRows, out)
	pairOverUnderAllLines(ouRows, out)
	return out
}

func splitBookRows(rows []db.Odds) (mlRows, spreadRows, ouRows []db.Odds) {
	for _, row := range rows {
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		side := strings.ToUpper(strings.TrimSpace(row.Side))
		switch {
		case market == "ML" && side == "TEAM":
			mlRows = append(mlRows, row)
		case market == "SPREAD" && side == "TEAM":
			spreadRows = append(spreadRows, row)
		case side == "OVER" || side == "UNDER":
			ouRows = append(ouRows, row)
		}
	}
	return mlRows, spreadRows, ouRows
}

func pairML(rows []db.Odds, emit func(SharpKey, pairedSide)) {
	if len(rows) < 2 {
		return
	}
	seen := make(map[string]db.Odds, 2)
	teams := make([]string, 0, 2)
	for _, row := range rows {
		if row.Line != nil {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if team == "" {
			continue
		}
		if _, exists := seen[team]; !exists {
			seen[team] = row
			teams = append(teams, team)
		}
	}
	if len(teams) != 2 {
		return
	}
	a, b := seen[teams[0]], seen[teams[1]]
	probA, probB, ok := parlay.DevigTwoWay(a.Price, b.Price)
	if !ok {
		return
	}
	powerA, powerB, vig, powerOK := parlay.DevigTwoWayPower(a.Price, b.Price)
	if !powerOK {
		return
	}
	emit(SharpKey{MarketType: "ML", Team: teams[0], Side: "TEAM"}, pairedSide{
		fairProb:      probA,
		powerFairProb: powerA,
		vigPct:        vig,
	})
	emit(SharpKey{MarketType: "ML", Team: teams[1], Side: "TEAM"}, pairedSide{
		fairProb:      probB,
		powerFairProb: powerB,
		vigPct:        vig,
	})
}

func pairSpread(rows []db.Odds, out map[SharpKey]pairedSide) {
	if len(rows) < 2 {
		return
	}
	type spreadEntry struct {
		team  string
		line  float64
		price int
	}
	entries := make([]spreadEntry, 0, len(rows))
	for _, row := range rows {
		if row.Line == nil {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if team == "" {
			continue
		}
		entries = append(entries, spreadEntry{
			team:  team,
			line:  *row.Line,
			price: row.Price,
		})
	}
	if len(entries) < 2 {
		return
	}

	var bestFound bool
	var bestBalance float64
	var bestA, bestB spreadEntry
	var bestProbA, bestProbB float64
	var bestPowerA, bestPowerB, bestVig float64

	for i := range entries {
		for j := i + 1; j < len(entries); j++ {
			a, b := entries[i], entries[j]
			if a.team == b.team || math.Abs(a.line+b.line) > lineMatchEpsilon {
				continue
			}
			probA, probB, ok := parlay.DevigTwoWay(a.price, b.price)
			if !ok {
				continue
			}
			powerA, powerB, vig, powerOK := parlay.DevigTwoWayPower(a.price, b.price)
			if !powerOK {
				continue
			}
			balance := math.Abs(probA - 0.5)
			if !bestFound || balance < bestBalance {
				bestFound = true
				bestBalance = balance
				bestA, bestB = a, b
				bestProbA, bestProbB = probA, probB
				bestPowerA, bestPowerB = powerA, powerB
				bestVig = vig
			}
		}
	}
	if !bestFound {
		return
	}

	lineA := bestA.line
	lineB := bestB.line
	out[SharpKey{MarketType: "SPREAD", Team: bestA.team, Side: "TEAM"}] = pairedSide{
		line:          &lineA,
		fairProb:      bestProbA,
		powerFairProb: bestPowerA,
		vigPct:        bestVig,
	}
	out[SharpKey{MarketType: "SPREAD", Team: bestB.team, Side: "TEAM"}] = pairedSide{
		line:          &lineB,
		fairProb:      bestProbB,
		powerFairProb: bestPowerB,
		vigPct:        bestVig,
	}
}

func pairSpreadAllLines(rows []db.Odds, out map[SharpLineKey]pairedSide) {
	if len(rows) < 2 {
		return
	}
	type spreadEntry struct {
		team  string
		line  float64
		price int
	}
	entries := make([]spreadEntry, 0, len(rows))
	for _, row := range rows {
		if row.Line == nil {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if team == "" {
			continue
		}
		entries = append(entries, spreadEntry{team: team, line: *row.Line, price: row.Price})
	}
	if len(entries) < 2 {
		return
	}

	bestBalance := make(map[SharpLineKey]float64)
	for i := range entries {
		for j := i + 1; j < len(entries); j++ {
			a, b := entries[i], entries[j]
			if a.team == b.team || math.Abs(a.line+b.line) > lineMatchEpsilon {
				continue
			}
			probA, probB, ok := parlay.DevigTwoWay(a.price, b.price)
			if !ok {
				continue
			}
			powerA, powerB, vig, powerOK := parlay.DevigTwoWayPower(a.price, b.price)
			if !powerOK {
				continue
			}
			balance := math.Abs(probA - 0.5)
			lineA := a.line
			lineB := b.line
			keyA := makeSharpLineKey(SharpKey{MarketType: "SPREAD", Team: a.team, Side: "TEAM"}, &lineA)
			keyB := makeSharpLineKey(SharpKey{MarketType: "SPREAD", Team: b.team, Side: "TEAM"}, &lineB)
			if prev, exists := bestBalance[keyA]; !exists || balance < prev {
				bestBalance[keyA] = balance
				out[keyA] = pairedSide{line: &lineA, fairProb: probA, powerFairProb: powerA, vigPct: vig}
			}
			if prev, exists := bestBalance[keyB]; !exists || balance < prev {
				bestBalance[keyB] = balance
				out[keyB] = pairedSide{line: &lineB, fairProb: probB, powerFairProb: powerB, vigPct: vig}
			}
		}
	}
}

func pairOverUnder(rows []db.Odds, out map[SharpKey]pairedSide) {
	if len(rows) < 2 {
		return
	}
	type sideSides struct {
		overs  []db.Odds
		unders []db.Odds
	}
	groups := make(map[overUnderKey]*sideSides)

	for _, row := range rows {
		if row.Line == nil {
			continue
		}
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if market == "TOTAL" {
			team = ""
		}
		var player string
		if db.IsPlayerMarket(market) || row.PlayerName != "" {
			player = db.NormalizePlayerName(row.PlayerName)
			if player == "" {
				continue
			}
		}
		k := overUnderKey{marketType: market, team: team, playerName: player}
		g := groups[k]
		if g == nil {
			g = &sideSides{}
			groups[k] = g
		}
		switch strings.ToUpper(strings.TrimSpace(row.Side)) {
		case "OVER":
			g.overs = append(g.overs, row)
		case "UNDER":
			g.unders = append(g.unders, row)
		}
	}

	for k, g := range groups {
		if len(g.overs) == 0 || len(g.unders) == 0 {
			continue
		}
		var bestFound bool
		var bestBalance float64
		var bestLine float64
		var bestProbOver, bestProbUnder float64
		var bestPowerOver, bestPowerUnder, bestVig float64

		for _, over := range g.overs {
			for _, under := range g.unders {
				if math.Abs(*over.Line-*under.Line) > lineMatchEpsilon {
					continue
				}
				probOver, probUnder, ok := parlay.DevigTwoWay(over.Price, under.Price)
				if !ok {
					continue
				}
				powerOver, powerUnder, vig, powerOK := parlay.DevigTwoWayPower(over.Price, under.Price)
				if !powerOK {
					continue
				}
				balance := math.Abs(probOver - 0.5)
				if !bestFound || balance < bestBalance {
					bestFound = true
					bestBalance = balance
					bestLine = *over.Line
					bestProbOver = probOver
					bestProbUnder = probUnder
					bestPowerOver = powerOver
					bestPowerUnder = powerUnder
					bestVig = vig
				}
			}
		}
		if !bestFound {
			continue
		}

		lineOver := bestLine
		lineUnder := bestLine
		out[SharpKey{MarketType: k.marketType, Team: k.team, PlayerName: k.playerName, Side: "OVER"}] = pairedSide{
			line:          &lineOver,
			fairProb:      bestProbOver,
			powerFairProb: bestPowerOver,
			vigPct:        bestVig,
		}
		out[SharpKey{MarketType: k.marketType, Team: k.team, PlayerName: k.playerName, Side: "UNDER"}] = pairedSide{
			line:          &lineUnder,
			fairProb:      bestProbUnder,
			powerFairProb: bestPowerUnder,
			vigPct:        bestVig,
		}
	}
}

func pairOverUnderAllLines(rows []db.Odds, out map[SharpLineKey]pairedSide) {
	if len(rows) < 2 {
		return
	}
	type sideSides struct {
		overs  []db.Odds
		unders []db.Odds
	}
	groups := make(map[overUnderKey]*sideSides)

	for _, row := range rows {
		if row.Line == nil {
			continue
		}
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if market == "TOTAL" {
			team = ""
		}
		var player string
		if db.IsPlayerMarket(market) || row.PlayerName != "" {
			player = db.NormalizePlayerName(row.PlayerName)
			if player == "" {
				continue
			}
		}
		k := overUnderKey{marketType: market, team: team, playerName: player}
		g := groups[k]
		if g == nil {
			g = &sideSides{}
			groups[k] = g
		}
		switch strings.ToUpper(strings.TrimSpace(row.Side)) {
		case "OVER":
			g.overs = append(g.overs, row)
		case "UNDER":
			g.unders = append(g.unders, row)
		}
	}

	bestBalance := make(map[SharpLineKey]float64)
	for k, g := range groups {
		if len(g.overs) == 0 || len(g.unders) == 0 {
			continue
		}
		for _, over := range g.overs {
			for _, under := range g.unders {
				if math.Abs(*over.Line-*under.Line) > lineMatchEpsilon {
					continue
				}
				probOver, probUnder, ok := parlay.DevigTwoWay(over.Price, under.Price)
				if !ok {
					continue
				}
				powerOver, powerUnder, vig, powerOK := parlay.DevigTwoWayPower(over.Price, under.Price)
				if !powerOK {
					continue
				}
				balance := math.Abs(probOver - 0.5)
				lineVal := *over.Line
				keyOver := makeSharpLineKey(
					SharpKey{MarketType: k.marketType, Team: k.team, PlayerName: k.playerName, Side: "OVER"},
					&lineVal,
				)
				keyUnder := makeSharpLineKey(
					SharpKey{MarketType: k.marketType, Team: k.team, PlayerName: k.playerName, Side: "UNDER"},
					&lineVal,
				)
				if prev, exists := bestBalance[keyOver]; !exists || balance < prev {
					bestBalance[keyOver] = balance
					lineO := lineVal
					lineU := lineVal
					out[keyOver] = pairedSide{line: &lineO, fairProb: probOver, powerFairProb: powerOver, vigPct: vig}
					out[keyUnder] = pairedSide{
						line:          &lineU,
						fairProb:      probUnder,
						powerFairProb: powerUnder,
						vigPct:        vig,
					}
				}
			}
		}
	}
}

func selectTieredQuote(candidates []bookCandidate) (SharpQuote, bool) {
	var tier1, tier2, tier3 []bookCandidate
	for _, c := range candidates {
		switch c.tier {
		case sharpTier1:
			tier1 = append(tier1, c)
		case sharpTier2:
			tier2 = append(tier2, c)
		case sharpTier3:
			tier3 = append(tier3, c)
		}
	}

	if len(tier1) > 0 {
		return aggregateSharpTier(tier1, sharpTier1), true
	}
	if len(tier2) > 0 {
		return aggregateSharpTier(tier2, sharpTier2), true
	}
	return aggregateTier3Consensus(tier3)
}

func selectLineTieredQuote(candidates []bookCandidate) (SharpQuote, bool) {
	var tier1, tier2, tier3 []bookCandidate
	for _, c := range candidates {
		switch c.tier {
		case sharpTier1:
			tier1 = append(tier1, c)
		case sharpTier2:
			tier2 = append(tier2, c)
		case sharpTier3:
			tier3 = append(tier3, c)
		}
	}

	if len(tier1) > 0 {
		return aggregateSharpTier(tier1, sharpTier1), true
	}
	if len(tier2) > 0 {
		return aggregateSharpTier(tier2, sharpTier2), true
	}
	if len(tier3) >= minTier3BookCount {
		return aggregateSharpTier(tier3, sharpTier3), true
	}
	if len(tier3) > 0 {
		return aggregateTier4TwoWay(tier3), true
	}
	return SharpQuote{}, false
}

func aggregateTier4TwoWay(group []bookCandidate) SharpQuote {
	sq := aggregateSharpTier(group, sharpTier4)
	sq.Source = formatTwoWayLabel(group)
	return sq
}

func formatTwoWayLabel(group []bookCandidate) string {
	seen := make(map[string]struct{}, len(group))
	books := make([]string, 0, len(group))
	for _, c := range group {
		if _, ok := seen[c.book]; ok {
			continue
		}
		seen[c.book] = struct{}{}
		books = append(books, c.book)
	}
	slices.Sort(books)
	names := make([]string, len(books))
	for i, b := range books {
		names[i] = shortBookLabel(b)
	}
	return strings.Join(names, " + ") + " no-vig"
}

func shortBookLabel(book string) string {
	switch book {
	case "draftkings":
		return "DK"
	case "fanduel":
		return "FD"
	case "betmgm":
		return "BetMGM"
	case "caesars":
		return "Caesars"
	case "espnbet":
		return "ESPN BET"
	case "fanatics":
		return "Fanatics"
	default:
		return book
	}
}

func aggregateSharpTier(group []bookCandidate, tier int) SharpQuote {
	probs := make([]float64, 0, len(group))
	powerProbs := make([]float64, 0, len(group))
	vigs := make([]float64, 0, len(group))
	lines := make([]float64, 0, len(group))
	bestSource := group[0]
	for _, c := range group {
		probs = append(probs, c.fairProb)
		powerProbs = append(powerProbs, c.powerFairProb)
		vigs = append(vigs, c.vigPct)
		if c.line != nil {
			lines = append(lines, *c.line)
		}
		if c.priority < bestSource.priority || (c.priority == bestSource.priority && c.book < bestSource.book) {
			bestSource = c
		}
	}

	fairProb := medianFloat64(probs)
	var linePtr *float64
	if len(lines) > 0 {
		med := medianFloat64(lines)
		linePtr = &med
	}

	return SharpQuote{
		Line:          linePtr,
		FairProb:      fairProb,
		PowerFairProb: medianFloat64(powerProbs),
		VigPct:        medianFloat64(vigs),
		FairAmerican:  parlay.DecimalToAmerican(1 / fairProb),
		Source:        bestSource.label,
		Tier:          tier,
		BookCount:     len(group),
	}
}

func aggregateTier3Consensus(group []bookCandidate) (SharpQuote, bool) {
	if len(group) < minTier3BookCount {
		return SharpQuote{}, false
	}

	// Group by exact line (scaled by 1e6) so consensus only averages books
	// quoting the same line.
	type lineBucket struct {
		hasLine bool
		scaled  int64
	}
	buckets := make(map[lineBucket][]bookCandidate)
	for _, c := range group {
		var b lineBucket
		if c.line != nil {
			b = lineBucket{hasLine: true, scaled: int64(math.Round(*c.line * 1e6))}
		}
		buckets[b] = append(buckets[b], c)
	}

	var bestBucket lineBucket
	var bestList []bookCandidate
	for b, list := range buckets {
		if len(list) < minTier3BookCount {
			continue
		}
		if len(list) > len(bestList) || (len(list) == len(bestList) && cmp.Compare(b.scaled, bestBucket.scaled) < 0) {
			bestBucket = b
			bestList = list
		}
	}
	if len(bestList) < minTier3BookCount {
		return SharpQuote{}, false
	}

	probs := make([]float64, 0, len(bestList))
	powerProbs := make([]float64, 0, len(bestList))
	vigs := make([]float64, 0, len(bestList))
	for _, c := range bestList {
		probs = append(probs, c.fairProb)
		powerProbs = append(powerProbs, c.powerFairProb)
		vigs = append(vigs, c.vigPct)
	}
	fairProb := medianFloat64(probs)

	var linePtr *float64
	if bestList[0].line != nil {
		lineVal := *bestList[0].line
		linePtr = &lineVal
	}

	return SharpQuote{
		Line:          linePtr,
		FairProb:      fairProb,
		PowerFairProb: medianFloat64(powerProbs),
		VigPct:        medianFloat64(vigs),
		FairAmerican:  parlay.DecimalToAmerican(1 / fairProb),
		Source:        consensusBookLabel,
		Tier:          sharpTier3,
		BookCount:     len(bestList),
	}, true
}

func medianFloat64(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// SharpMarketProb returns the de-vigged sharp benchmark probability for leg
// within game when a matching sharp quote exists at leg's line, preferring
// PowerFairProb and falling back to FairProb.
func SharpMarketProb(game Game, leg Leg) (float64, bool) {
	if len(game.Sharp) == 0 {
		return 0, false
	}
	sq, ok := game.Sharp[sharpKeyForLeg(leg)]
	if !ok {
		return 0, false
	}
	linesMatch := (leg.Line == nil && sq.Line == nil) ||
		(leg.Line != nil && sq.Line != nil && math.Abs(*leg.Line-*sq.Line) <= lineMatchEpsilon)
	if !linesMatch {
		return 0, false
	}
	if sq.PowerFairProb > 0 && sq.PowerFairProb < 1 {
		return sq.PowerFairProb, true
	}
	if sq.FairProb > 0 && sq.FairProb < 1 {
		return sq.FairProb, true
	}
	return 0, false
}
