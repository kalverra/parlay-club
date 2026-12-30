package research

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/signals"
)

const (
	scriptWindSustainedMPH  = 18.0
	scriptWindGustMPH       = 25.0
	scriptHeavyPrecipIn     = 0.25
	scriptCalmWindMPH       = 15.0
	scriptCalmGustMPH       = 22.0
	scriptCalmPrecipIn      = 0.15
	scriptShootoutTotal     = 48.5
	scriptClockDrainSpread  = -6.5
	scriptMinTargetShare    = 0.15
	scriptMinCarryShare     = 0.25
	scriptMinAvgCarries     = 8.0
	scriptMinSnapPct        = 0.50
	scriptMinTargetsPerGame = 4.5
	maxScriptStackPool      = 12
	scriptAlignBonus        = 8
	sgpTaxDisclaimer        = "Books price correlated same-game legs lower than straight parlay math (the SGP tax)."
)

// GameScriptKind identifies a game's primary deterministic script label.
type GameScriptKind string

// Supported Game Script classifications.
const (
	ScriptShootout     GameScriptKind = "shootout"
	ScriptWindUnder    GameScriptKind = "wind_under"
	ScriptClockDrain   GameScriptKind = "clock_drain"
	ScriptVacatedUsage GameScriptKind = "vacated_usage"
	ScriptMatchupSpot  GameScriptKind = "matchup_spot"
)

// Label returns the display label for a GameScriptKind.
func (k GameScriptKind) Label() string {
	switch k {
	case ScriptShootout:
		return "Shootout"
	case ScriptWindUnder:
		return "Wind Under"
	case ScriptClockDrain:
		return "Clock Drain"
	case ScriptVacatedUsage:
		return "Vacated Usage"
	default:
		return "Matchup Spot"
	}
}

// GameScriptsInput holds cached games, board rows, player stats, and the
// active slip legs for ClassifyGameScripts.
type GameScriptsInput struct {
	Games    map[string]analyzer.Game
	Rows     []board.Row
	Stats    map[string]analyzer.PlayerStats
	SlipLegs []analyzer.Leg
	Now      time.Time
}

// VacatedPlayer records an injured WR/RB/TE contributing to a Vacated Usage
// script.
type VacatedPlayer struct {
	Name     string
	Team     string
	Position string
	Status   string
}

// GameScriptStack holds an optional Green-lint correlated same-game pair for a
// script card. It is always presented separately from TopLeg with an explicit
// SGP-tax disclaimer.
type GameScriptStack struct {
	Legs         [2]BestFitCard
	Title        string
	Detail       string
	Disclaimer   string
	CombinedOdds int
}

// GameScriptCard is one game environment card with its primary script badge,
// one conflict-free TopLeg, and an optional collapsed SGPPair.
type GameScriptCard struct {
	Game           analyzer.Game
	Script         GameScriptKind
	Label          string
	Summary        string
	Factors        []string
	HasTotal       bool
	TotalLine      float64
	FavoriteTeam   string
	FavoriteSpread float64
	OutPlayers     []VacatedPlayer
	TopLeg         *BestFitCard
	SGPPair        *GameScriptStack
}

type gameAnchors struct {
	hasTotal       bool
	totalLine      float64
	hasSpread      bool
	favoriteTeam   string
	favoriteSpread float64 // negative number (e.g. -7.5)
}

// ClassifyGameScripts deterministically assigns each upcoming game a primary
// script (Shootout, Wind Under, Clock Drain, Vacated Usage, or Matchup Spot),
// picks one conflict-free top single leg per game, and attaches an optional
// Green-lint same-game pair when present.
func ClassifyGameScripts(input GameScriptsInput) []GameScriptCard {
	if len(input.Games) == 0 {
		return nil
	}

	rowsByGame := groupRowsByGame(input.Rows)
	baseGameIDs, baseWindows := buildSlipContext(input.SlipLegs, input.Games)
	baseReview := analyzer.ReviewSlip(input.SlipLegs, input.Games)
	baseRed := countBestFitRedLints(baseReview.Lints)

	gameIDs := sortedUpcomingGameIDs(input.Games, input.Now)
	cards := make([]GameScriptCard, 0, len(gameIDs))
	for _, gameID := range gameIDs {
		game := input.Games[gameID]
		gameRows := rowsByGame[gameID]
		anchors := extractGameAnchors(gameRows)
		outPlayers := findVacatedPlayers(game, input.Stats)

		card := classifySingleGame(game, anchors, outPlayers)
		candidates := rankGameScriptCandidates(
			card,
			game,
			gameRows,
			input,
			baseGameIDs,
			baseWindows,
			baseReview,
			baseRed,
		)
		if len(candidates) > 0 {
			top := candidates[0]
			card.TopLeg = &top
			card.SGPPair = findBestGreenStack(card, candidates, input, baseRed)
		}
		cards = append(cards, card)
	}
	return cards
}

func groupRowsByGame(rows []board.Row) map[string][]board.Row {
	grouped := make(map[string][]board.Row)
	for _, row := range rows {
		if row.GameID == "" || row.Market == "" || row.Market == "OTHER" || row.Odds == 0 {
			continue
		}
		grouped[row.GameID] = append(grouped[row.GameID], row)
	}
	return grouped
}

func sortedUpcomingGameIDs(games map[string]analyzer.Game, now time.Time) []string {
	ids := make([]string, 0, len(games))
	for id, game := range games {
		if game.Started {
			continue
		}
		if !now.IsZero() && !game.Kickoff.IsZero() && !now.Before(game.Kickoff) {
			continue
		}
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		ga, gb := games[a], games[b]
		if !ga.Kickoff.Equal(gb.Kickoff) {
			if ga.Kickoff.IsZero() {
				return 1
			}
			if gb.Kickoff.IsZero() {
				return -1
			}
			if ga.Kickoff.Before(gb.Kickoff) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})
	return ids
}

func extractGameAnchors(rows []board.Row) gameAnchors {
	var a gameAnchors
	for _, row := range rows {
		if row.Line == nil {
			continue
		}
		switch row.Market {
		case market.Total:
			if !a.hasTotal {
				a.hasTotal = true
				a.totalLine = *row.Line
			}
		case market.Spread:
			if *row.Line < 0 && (!a.hasSpread || *row.Line < a.favoriteSpread) {
				a.hasSpread = true
				a.favoriteTeam = row.Team
				a.favoriteSpread = *row.Line
			}
		}
	}
	return a
}

func classifySingleGame(
	game analyzer.Game,
	anchors gameAnchors,
	outPlayers []VacatedPlayer,
) GameScriptCard {
	card := GameScriptCard{
		Game:           game,
		HasTotal:       anchors.hasTotal,
		TotalLine:      anchors.totalLine,
		FavoriteTeam:   anchors.favoriteTeam,
		FavoriteSpread: anchors.favoriteSpread,
		OutPlayers:     outPlayers,
	}

	// 1. Severe outdoor weather always takes precedence so high totals in heavy
	// wind are never mislabeled as Shootouts.
	if reason, factors, ok := detectWindUnder(game); ok {
		card.Script = ScriptWindUnder
		card.Label = card.Script.Label()
		card.Summary = reason
		card.Factors = factors
		return card
	}

	// 2. High total or top-10 pass offense vs. bottom-12 pass defense in calm
	// or indoor conditions.
	if reason, factors, ok := detectShootout(game, anchors); ok {
		card.Script = ScriptShootout
		card.Label = card.Script.Label()
		card.Summary = reason
		card.Factors = factors
		return card
	}

	// 3. Heavy favorite with positive rush EPA advantage.
	if reason, factors, ok := detectClockDrain(game, anchors); ok {
		card.Script = ScriptClockDrain
		card.Label = card.Script.Label()
		card.Summary = reason
		card.Factors = factors
		return card
	}

	// 4. Key WR/RB/TE listed Out or IR with notable prior share (or unranked
	// when no player stats are loaded yet).
	if len(outPlayers) > 0 {
		card.Script = ScriptVacatedUsage
		card.Label = card.Script.Label()
		first := outPlayers[0]
		names := make([]string, 0, len(outPlayers))
		for _, p := range outPlayers {
			names = append(names, fmt.Sprintf("%s (%s %s)", p.Name, p.Team, p.Position))
		}
		card.Summary = first.Name + " ruled out — teammates should see extra work."
		card.Factors = append([]string{"Out/IR: " + strings.Join(names, ", ")}, card.Factors...)
		return card
	}

	// 5. Fallback for remaining games.
	card.Script = ScriptMatchupSpot
	card.Label = card.Script.Label()
	card.Summary, card.Factors = buildMatchupSpotCopy(game, anchors)
	return card
}

func detectWindUnder(game analyzer.Game) (string, []string, bool) {
	if game.Indoor || game.Weather == nil {
		return "", nil, false
	}
	w := game.Weather
	var factors []string
	if w.WindMPH >= scriptWindSustainedMPH {
		factors = append(factors, fmt.Sprintf("%.0f mph wind", w.WindMPH))
	}
	if w.GustMPH >= scriptWindGustMPH {
		factors = append(factors, fmt.Sprintf("%.0f mph gusts", w.GustMPH))
	}
	if w.PrecipIn >= scriptHeavyPrecipIn {
		factors = append(factors, fmt.Sprintf("%.2f in precip", w.PrecipIn))
	}
	if len(factors) == 0 {
		return "", nil, false
	}
	return fmt.Sprintf(
		"Tough outdoor conditions (%s) squeeze downfield passing.",
		strings.Join(factors, ", "),
	), factors, true
}

func isCalmForShootout(game analyzer.Game) bool {
	if game.Indoor || game.Weather == nil {
		return true
	}
	w := game.Weather
	return w.WindMPH < scriptCalmWindMPH &&
		w.GustMPH < scriptCalmGustMPH &&
		w.PrecipIn < scriptCalmPrecipIn
}

func detectShootout(game analyzer.Game, anchors gameAnchors) (string, []string, bool) {
	if anchors.hasTotal && anchors.totalLine >= scriptShootoutTotal {
		factors := []string{fmt.Sprintf("Total %.1f", anchors.totalLine)}
		if game.Indoor {
			factors = append(factors, "Indoors")
		}
		return fmt.Sprintf(
			"High total (%.1f) points to a back-and-forth scoring script.",
			anchors.totalLine,
		), factors, true
	}
	if !isCalmForShootout(game) {
		return "", nil, false
	}
	if off, def, ok := passMismatch(game.Home, game.HomeEPA, game.Away, game.AwayEPA); ok {
		return off + " against " + def + ".", []string{off, def}, true
	}
	if off, def, ok := passMismatch(game.Away, game.AwayEPA, game.Home, game.HomeEPA); ok {
		return off + " against " + def + ".", []string{off, def}, true
	}
	return "", nil, false
}

func passMismatch(
	offTeam string,
	offEPA *analyzer.TeamDefenseProfile,
	defTeam string,
	defEPA *analyzer.TeamDefenseProfile,
) (string, string, bool) {
	if offEPA == nil || defEPA == nil {
		return "", "", false
	}
	if offEPA.OffPassEPARank >= 1 && offEPA.OffPassEPARank <= 10 &&
		defEPA.DefPassEPAAllowedRank >= 21 && defEPA.DefPassEPAAllowedRank <= 32 {
		return fmt.Sprintf("%s #%d pass off", offTeam, offEPA.OffPassEPARank),
			fmt.Sprintf("%s #%d pass D", defTeam, defEPA.DefPassEPAAllowedRank),
			true
	}
	return "", "", false
}

func detectClockDrain(game analyzer.Game, anchors gameAnchors) (string, []string, bool) {
	if !anchors.hasSpread || anchors.favoriteSpread > scriptClockDrainSpread || anchors.favoriteTeam == "" {
		return "", nil, false
	}
	favEPA := game.TeamEPA(anchors.favoriteTeam)
	if favEPA == nil {
		return "", nil, false
	}
	oppEPA := game.OpponentEPA(anchors.favoriteTeam)
	hasRushEdge := favEPA.OffRushEPA > 0 ||
		(favEPA.OffRushEPARank >= 1 && favEPA.OffRushEPARank <= 12) ||
		(oppEPA != nil && oppEPA.DefRushEPAAllowedRank >= 21 && oppEPA.DefRushEPAAllowedRank <= 32) ||
		(oppEPA != nil && oppEPA.DefRushEPAAllowed > 0)
	if !hasRushEdge {
		return "", nil, false
	}
	factors := []string{fmt.Sprintf("%s %.1f", anchors.favoriteTeam, anchors.favoriteSpread)}
	if favEPA.OffRushEPARank >= 1 {
		factors = append(factors, fmt.Sprintf("%s #%d rush off", anchors.favoriteTeam, favEPA.OffRushEPARank))
	} else if favEPA.OffRushEPA > 0 {
		factors = append(factors, fmt.Sprintf("%s +%.2f rush EPA", anchors.favoriteTeam, favEPA.OffRushEPA))
	}
	if oppEPA != nil && oppEPA.DefRushEPAAllowedRank >= 21 {
		factors = append(factors, fmt.Sprintf("#%d rush D allowed", oppEPA.DefRushEPAAllowedRank))
	}
	return fmt.Sprintf(
		"%s is favored by %.1f with a rushing edge to burn clock late.",
		anchors.favoriteTeam,
		math.Abs(anchors.favoriteSpread),
	), factors, true
}

func findVacatedPlayers(
	game analyzer.Game,
	allStats map[string]analyzer.PlayerStats,
) []VacatedPlayer {
	teams := []string{game.Away, game.Home}
	var out []VacatedPlayer
	for _, team := range teams {
		if team == "" {
			continue
		}
		for _, inj := range game.Injuries[team] {
			if !signals.IsOutInjuryStatus(inj.Status) {
				continue
			}
			pos := db.NormalizePosition(inj.Position)
			if pos != "WR" && pos != "RB" && pos != "TE" {
				continue
			}
			if !isNotableVacatedUsage(inj, allStats) {
				continue
			}
			name := strings.TrimSpace(inj.FullName)
			if name == "" {
				continue
			}
			out = append(out, VacatedPlayer{
				Name:     name,
				Team:     team,
				Position: pos,
				Status:   strings.TrimSpace(inj.Status),
			})
			if len(out) == 3 {
				return out
			}
		}
	}
	return out
}

func isNotableVacatedUsage(
	inj analyzer.Injury,
	allStats map[string]analyzer.PlayerStats,
) bool {
	stats, found := lookupInjuryStats(inj, allStats)
	if !found {
		return true
	}
	if stats.Usage != nil {
		if stats.Usage.EffectiveTargetShare() >= scriptMinTargetShare ||
			stats.Usage.AverageCarries() >= scriptMinAvgCarries ||
			stats.Usage.EffectiveSnapAvg() >= scriptMinSnapPct {
			return true
		}
	}
	if stats.EWMA != nil && stats.EWMA.GamesPlayed > 0 {
		if stats.EWMA.TargetShare >= scriptMinTargetShare ||
			stats.EWMA.CarryShare >= scriptMinCarryShare ||
			stats.EWMA.Targets >= scriptMinTargetsPerGame ||
			stats.EWMA.Carries >= scriptMinAvgCarries ||
			stats.EWMA.OffensePct >= scriptMinSnapPct {
			return true
		}
	}
	return stats.Usage == nil && (stats.EWMA == nil || stats.EWMA.GamesPlayed == 0)
}

func lookupInjuryStats(
	inj analyzer.Injury,
	allStats map[string]analyzer.PlayerStats,
) (analyzer.PlayerStats, bool) {
	if len(allStats) == 0 {
		return analyzer.PlayerStats{}, false
	}
	if inj.AthleteID != "" {
		if s, ok := allStats[inj.AthleteID]; ok {
			return s, true
		}
	}
	if inj.FullName != "" {
		if s, ok := allStats[db.NormalizePlayerName(inj.FullName)]; ok {
			return s, true
		}
	}
	return analyzer.PlayerStats{}, false
}

func buildMatchupSpotCopy(game analyzer.Game, anchors gameAnchors) (string, []string) {
	var factors []string
	if anchors.hasTotal {
		factors = append(factors, fmt.Sprintf("Total %.1f", anchors.totalLine))
	}
	if anchors.hasSpread && anchors.favoriteTeam != "" {
		factors = append(factors, fmt.Sprintf("%s %.1f", anchors.favoriteTeam, anchors.favoriteSpread))
	}
	if game.Indoor {
		factors = append(factors, "Indoors")
	}
	if len(factors) == 0 {
		return "Balanced matchup — look for the cleanest price or stat edge.", nil
	}
	return "Balanced matchup — lead with the cleanest price or stat edge.", factors
}

func rankGameScriptCandidates(
	card GameScriptCard,
	game analyzer.Game,
	rows []board.Row,
	input GameScriptsInput,
	baseGameIDs map[string]bool,
	baseWindows map[string]bool,
	baseReview analyzer.SlipReview,
	baseRed int,
) []BestFitCard {
	if len(rows) == 0 {
		return nil
	}
	hasSlip := len(input.SlipLegs) > 0
	type scoredCandidate struct {
		card    BestFitCard
		leg     analyzer.Leg
		kickoff time.Time
	}

	scored := make([]scoredCandidate, 0, len(rows))
	for _, row := range rows {
		if isBestFitRowKickedOff(row, game, input.Now) || matchesAnySlipLeg(row, input.SlipLegs) {
			continue
		}
		leg := board.RowToAnalyzerLeg(row)
		leg.ID = -1
		report := analyzer.GradeLeg(leg, game, true)
		quote, hasQuote := analyzer.MarketQuoteForLeg(game, leg)
		stats := signals.LookupPlayerStats(row.PlayerID, row.PlayerName, input.Stats)

		price := buildPriceSpectrum(row.Odds, report, quote, hasQuote)
		l5 := buildL5Proof(row, stats)
		opp := buildOpportunityProof(row, stats)
		def := buildDefenseProof(row, game)
		vacated := buildVacatedUsageProof(row, game, stats)
		hasStats := (l5 != nil && l5.Favorable) ||
			(opp != nil && opp.Favorable) ||
			(def != nil && def.Tone == "positive") ||
			vacated != nil

		score := computeBestFitScore(report, price, l5, opp, def, vacated)
		if fitsGameScript(card, row, stats) {
			score += scriptAlignBonus
		}

		sameGame := hasSlip && baseGameIDs[row.GameID]
		crossGame := hasSlip && !sameGame
		kickoff := row.Kickoff
		if kickoff.IsZero() {
			kickoff = game.Kickoff
		}

		scored = append(scored, scoredCandidate{
			card: BestFitCard{
				Row:           row,
				Report:        report,
				IsGameLine:    !db.IsPlayerMarket(row.Market),
				HasStatsProof: hasStats,
				CrossGame:     crossGame,
				SameGame:      sameGame,
				Score:         score,
				Price:         price,
				L5:            l5,
				Opportunity:   opp,
				Defense:       def,
				Vacated:       vacated,
			},
			leg:     leg,
			kickoff: kickoff,
		})
	}

	slices.SortStableFunc(scored, func(a, b scoredCandidate) int {
		if a.card.Price.PositiveEV != b.card.Price.PositiveEV {
			if a.card.Price.PositiveEV {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.card.Score, a.card.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(b.card.Report.Value.Score, a.card.Report.Value.Score); c != 0 {
			return c
		}
		if a.card.Price.HasHold != b.card.Price.HasHold {
			if a.card.Price.HasHold {
				return -1
			}
			return 1
		}
		if a.card.Price.HasHold && b.card.Price.HasHold {
			if c := cmp.Compare(a.card.Price.HoldPct, b.card.Price.HoldPct); c != 0 {
				return c
			}
		}
		return compareBestFitRows(a.card.Row, b.card.Row)
	})

	nextBuf := make([]analyzer.Leg, len(input.SlipLegs)+1)
	copy(nextBuf, input.SlipLegs)
	poolCap := min(len(scored), maxScriptStackPool)
	candidates := make([]BestFitCard, 0, poolCap)
	for _, item := range scored {
		nextBuf[len(input.SlipLegs)] = item.leg
		after := analyzer.ReviewSlip(nextBuf, input.Games)
		if countBestFitRedLints(after.Lints) > baseRed {
			continue
		}
		item.card.Impact = buildFitImpact(
			baseReview,
			after,
			len(input.SlipLegs),
			item.card.CrossGame,
			item.card.SameGame,
			item.kickoff,
			baseWindows,
		)
		candidates = append(candidates, item.card)
		if len(candidates) >= maxScriptStackPool {
			break
		}
	}
	return candidates
}

func fitsGameScript(card GameScriptCard, row board.Row, stats analyzer.PlayerStats) bool {
	side := strings.ToUpper(strings.TrimSpace(row.Side))
	mkt := strings.ToUpper(strings.TrimSpace(row.Market))

	switch card.Script {
	case ScriptWindUnder:
		return side == "UNDER" && isPassingOrTotalMarket(mkt)
	case ScriptShootout:
		return mkt == market.AnytimeTD || (side == "OVER" && isShootoutMarket(mkt))
	case ScriptClockDrain:
		return fitsClockDrain(card.FavoriteTeam, row.Team, mkt, side)
	case ScriptVacatedUsage:
		return fitsVacatedUsage(card.OutPlayers, row, stats, mkt, side)
	default:
		return false
	}
}

func isPassingOrTotalMarket(mkt string) bool {
	switch mkt {
	case market.Total, market.PassYds, market.PassTDs, market.RecYds:
		return true
	default:
		return false
	}
}

func isShootoutMarket(mkt string) bool {
	return isPassingOrTotalMarket(mkt) || mkt == market.Receptions
}

func fitsClockDrain(favTeam, rowTeam, mkt, side string) bool {
	if rowTeam == favTeam {
		if mkt == market.Spread || mkt == market.ML {
			return true
		}
		if side != "UNDER" {
			switch mkt {
			case market.RushYds, market.RushAtt, market.RushTDs, market.AnytimeTD:
				return true
			}
		}
	}
	return mkt == market.Total && side == "UNDER"
}

func fitsVacatedUsage(
	outPlayers []VacatedPlayer,
	row board.Row,
	stats analyzer.PlayerStats,
	mkt, side string,
) bool {
	if side == "UNDER" || !db.IsPlayerMarket(mkt) {
		return false
	}
	pos := db.NormalizePosition(row.Position)
	if pos == "" {
		pos = db.NormalizePosition(stats.Position)
	}
	for _, out := range outPlayers {
		if out.Team == row.Team && out.Position == pos {
			return true
		}
	}
	return false
}

func findBestGreenStack(
	card GameScriptCard,
	candidates []BestFitCard,
	input GameScriptsInput,
	baseRed int,
) *GameScriptStack {
	poolSize := min(len(candidates), maxScriptStackPool)
	if poolSize < 2 {
		return nil
	}
	pool := candidates[:poolSize]
	nextBuf := make([]analyzer.Leg, len(input.SlipLegs)+2)
	copy(nextBuf, input.SlipLegs)

	const idA, idB int64 = -1, -2
	var best *GameScriptStack
	bestScore := math.MinInt

	for i := range poolSize {
		rowA := pool[i].Row
		keyA := db.SelectionKey{
			GameID: rowA.GameID, MarketType: rowA.Market, Team: rowA.Team,
			PlayerName: rowA.PlayerName, PlayerID: rowA.PlayerID, Side: rowA.Side,
		}
		legA := board.RowToAnalyzerLeg(rowA)
		legA.ID = idA
		nextBuf[len(input.SlipLegs)] = legA

		for j := i + 1; j < poolSize; j++ {
			rowB := pool[j].Row
			keyB := db.SelectionKey{
				GameID: rowB.GameID, MarketType: rowB.Market, Team: rowB.Team,
				PlayerName: rowB.PlayerName, PlayerID: rowB.PlayerID, Side: rowB.Side,
			}
			if db.SameSelection(keyA, keyB) {
				continue
			}
			legB := board.RowToAnalyzerLeg(rowB)
			legB.ID = idB
			nextBuf[len(input.SlipLegs)+1] = legB

			lints := analyzer.Lint(nextBuf, input.Games)
			if countBestFitRedLints(lints) > baseRed {
				continue
			}
			green, ok := findGreenPairFinding(lints, idA, idB)
			if !ok {
				continue
			}

			pairScore := pool[i].Score + pool[j].Score
			if card.TopLeg != nil && i == 0 {
				pairScore += 2
			}
			if pairScore > bestScore {
				bestScore = pairScore
				dec := parlay.AmericanToDecimal(rowA.Odds) * parlay.AmericanToDecimal(rowB.Odds)
				best = &GameScriptStack{
					Legs:         [2]BestFitCard{pool[i], pool[j]},
					Title:        green.Title,
					Detail:       green.Detail,
					Disclaimer:   sgpTaxDisclaimer,
					CombinedOdds: parlay.DecimalToAmerican(dec),
				}
			}
		}
	}
	return best
}

func findGreenPairFinding(lints []analyzer.LintFinding, idA, idB int64) (analyzer.LintFinding, bool) {
	for _, f := range lints {
		if f.Severity != analyzer.LintGreen || !f.SameGame {
			continue
		}
		if slices.Contains(f.LegIDs, idA) && slices.Contains(f.LegIDs, idB) {
			return f, true
		}
	}
	return analyzer.LintFinding{}, false
}
