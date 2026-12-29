package analyzer

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	fairRefAnytimeTDHold = 0.12
	fairRefMinProb       = 0.01
	fairRefMaxProb       = 0.99
)

// FairSource identifies where a leg's market-grounded fair probability came from.
type FairSource string

// Canonical FairRef.Source values in resolution priority order.
const (
	FairSourceSharp     FairSource = "sharp"
	FairSourceConsensus FairSource = "consensus"
	FairSourceTwoWay    FairSource = "two_way"
	FairSourceOneWayEst FairSource = "one_way_est"
	FairSourceNone      FairSource = ""
)

// FairRef holds the market-grounded fair probability for one leg.
type FairRef struct {
	Prob   float64    `json:"prob"`   // de-vigged probability for the leg's side at the leg's line
	Source FairSource `json:"source"` // "sharp", "consensus", "two_way", "one_way_est", "" (none)
	Label  string     `json:"label"`  // "Pinnacle", "DK + FD no-vig", "typical ATD book cut"
	Line   *float64   `json:"line,omitempty"`
}

// ResolveFairRef resolves the market-grounded fair probability reference for one
// leg against its pre-kickoff game benchmarks. Sharp and consensus quotes need
// the leg's exact line; primary ANYTIME_TD (Line == nil) falls back to a typical
// two-way hold because the feed quotes it one way.
func ResolveFairRef(leg Leg, game Game) FairRef {
	key := sharpKeyForLeg(leg)
	lineKey := makeSharpLineKey(key, leg.Line)
	market := normalizeSharpMarket(leg.Market)

	// 1. Tier 1/2 sharp at the leg's exact line.
	if ref, ok := resolveStrictTierRef(leg, game, key, lineKey, sharpTier1, FairSourceSharp); ok {
		return ref
	}
	if ref, ok := resolveStrictTierRef(leg, game, key, lineKey, sharpTier2, FairSourceSharp); ok {
		return ref
	}

	// 2. Tier 3 consensus at the leg's line.
	if ref, ok := resolveStrictTierRef(leg, game, key, lineKey, sharpTier3, FairSourceConsensus); ok {
		return ref
	}

	// 3. Tier 4 same-book two-way de-vig at the leg's line.
	if ref, ok := resolveStrictTierRef(leg, game, key, lineKey, sharpTier4, FairSourceTwoWay); ok {
		return ref
	}

	// 4. One-sided estimate for ANYTIME_TD from typical hold.
	if ref, ok := resolveAnytimeTDEstRef(leg, market); ok {
		return ref
	}

	return FairRef{Source: FairSourceNone}
}

func resolveStrictTierRef(
	leg Leg,
	game Game,
	key SharpKey,
	lineKey SharpLineKey,
	tier int,
	source FairSource,
) (FairRef, bool) {
	if sq, ok := game.SharpByLine[lineKey]; ok && sq.Tier == tier {
		if p := pickQuoteProb(sq); p > 0 {
			return FairRef{Prob: p, Source: source, Label: refLabel(sq, source), Line: sq.Line}, true
		}
	}
	if sq, ok := game.Sharp[key]; ok && sq.Tier == tier && linesExactMatch(leg.Line, sq.Line) {
		if p := pickQuoteProb(sq); p > 0 {
			return FairRef{Prob: p, Source: source, Label: refLabel(sq, source), Line: sq.Line}, true
		}
	}
	return FairRef{}, false
}

// refLabel names where a fair reference came from. Sharp and two-way quotes
// carry their own book label; consensus uses the consensus label.
func refLabel(sq SharpQuote, source FairSource) string {
	if source == FairSourceConsensus {
		return sharpSourceLabel(sq)
	}
	return sq.Source
}

func resolveAnytimeTDEstRef(leg Leg, market string) (FairRef, bool) {
	if market != marketAnytimeTD || leg.Line != nil || leg.Odds == 0 {
		return FairRef{}, false
	}
	raw := parlay.ImpliedProb(leg.Odds)
	if raw <= 0 || raw >= 1 {
		return FairRef{}, false
	}
	p := clampProb(raw/(1+fairRefAnytimeTDHold), fairRefMinProb, fairRefMaxProb)
	return FairRef{
		Prob:   p,
		Source: FairSourceOneWayEst,
		Label:  "typical ATD book cut",
		Line:   leg.Line,
	}, true
}

func pickQuoteProb(sq SharpQuote) float64 {
	p := sq.PowerFairProb
	if !(p > 0 && p < 1) {
		p = sq.FairProb
	}
	if !(p > 0 && p < 1) {
		return 0
	}
	return clampProb(p, fairRefMinProb, fairRefMaxProb)
}

func linesExactMatch(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a != nil && b != nil {
		return math.Abs(*a-*b) <= lineMatchEpsilon
	}
	return false
}

func clampProb(p, lo, hi float64) float64 {
	if math.IsNaN(p) || p < lo {
		return lo
	}
	if p > hi {
		return hi
	}
	return p
}

func sharpSourceLabel(sharp SharpQuote) string {
	if s := strings.TrimSpace(sharp.Source); s != "" {
		return s
	}
	if sharp.Tier == sharpTier3 {
		return consensusBookLabel
	}
	return "sharp market"
}

// sharpKeyForLeg maps a leg to the selection key the sharp benchmarks use.
func sharpKeyForLeg(leg Leg) SharpKey {
	market := normalizeSharpMarket(leg.Market)
	team := strings.ToUpper(strings.TrimSpace(leg.Team))
	if market == marketTotal {
		team = ""
	}
	side := strings.ToUpper(strings.TrimSpace(leg.Side))
	if (market == marketML || market == marketSpread) && side == "" {
		side = "TEAM"
	}
	var player string
	if db.IsPlayerMarket(market) || strings.TrimSpace(leg.PlayerName) != "" {
		player = db.NormalizePlayerName(leg.PlayerName)
	}
	return SharpKey{
		MarketType: market,
		Team:       team,
		PlayerName: player,
		Side:       side,
	}
}

func normalizeSharpMarket(market string) string {
	m := strings.ToUpper(strings.TrimSpace(market))
	if m == "MONEYLINE" {
		return marketML
	}
	return m
}

// HasSharpBenchmark reports whether game carries a pre-kickoff sharp quote
// matching leg. It is the replay's "this leg had a real market" check.
func HasSharpBenchmark(game Game, leg Leg) bool {
	if len(game.Sharp) == 0 {
		return false
	}
	_, ok := game.Sharp[sharpKeyForLeg(leg)]
	return ok
}

// FairProbResolver caches per-game sharp benchmark maps for a week's odds,
// building each game's benchmarks the first time a leg needs them. It belongs
// to one request or refresh pass and is not safe to share between goroutines.
type FairProbResolver struct {
	oddsByGame      map[string][]db.Odds
	built           map[string]bool
	sharpByGame     map[string]map[SharpKey]SharpQuote
	sharpLineByGame map[string]map[SharpLineKey]SharpQuote
}

// NewFairProbResolver groups odds by game ID so fair probabilities are built
// per game on first use instead of indexing the whole week up front.
func NewFairProbResolver(odds []db.Odds) *FairProbResolver {
	if len(odds) == 0 {
		return &FairProbResolver{}
	}
	byGame := make(map[string][]db.Odds)
	for i := range odds {
		gid := odds[i].GameID
		byGame[gid] = append(byGame[gid], odds[i])
	}
	return &FairProbResolver{
		oddsByGame:      byGame,
		built:           make(map[string]bool, len(byGame)),
		sharpByGame:     make(map[string]map[SharpKey]SharpQuote, len(byGame)),
		sharpLineByGame: make(map[string]map[SharpLineKey]SharpQuote, len(byGame)),
	}
}

func (r *FairProbResolver) ensureGame(gameID string) {
	if r == nil || r.built[gameID] || r.oddsByGame == nil {
		return
	}
	r.built[gameID] = true
	rows := r.oddsByGame[gameID]
	if len(rows) > 0 {
		r.sharpByGame[gameID] = BuildSharpBenchmarks(rows)[gameID]
		r.sharpLineByGame[gameID] = BuildSharpLineBenchmarks(rows)[gameID]
		delete(r.oddsByGame, gameID)
	}
}

// HitChance resolves one stored leg, with the same rules as ReviewSlip. It
// falls back to the raw price's implied chance when no benchmark matches.
func (r *FairProbResolver) HitChance(leg db.Leg) HitChance {
	var gameID string
	if leg.GameID != nil {
		gameID = *leg.GameID
	}
	hasGame := gameID != ""
	var game Game
	if hasGame {
		game = Game{ID: gameID}
		if r != nil {
			r.ensureGame(gameID)
			game.Sharp = r.sharpByGame[gameID]
			game.SharpByLine = r.sharpLineByGame[gameID]
		}
	}
	return hitChanceFor(LegFromDB(leg, ""), game, hasGame)
}

// ForLegs resolves each leg's pre-game HitChance.Prob using the cached sharp
// benchmarks, falling back to parlay.ImpliedProb(leg.Odds) when no benchmark
// matches.
func (r *FairProbResolver) ForLegs(legs []db.Leg) map[int64]float64 {
	if len(legs) == 0 {
		return nil
	}
	out := make(map[int64]float64, len(legs))
	for _, leg := range legs {
		chance := r.HitChance(leg)
		if chance.Prob > 0 && chance.Prob < 1 {
			out[leg.ID] = chance.Prob
		}
	}
	return out
}

// FairProbsForLegs resolves each leg's pre-game HitChance.Prob from cached
// odds using the same de-vigged FairRef rules as ReviewSlip. Legs without a
// sharp, consensus, or two-way benchmark fall back to parlay.ImpliedProb(leg.Odds).
func FairProbsForLegs(legs []db.Leg, odds []db.Odds) map[int64]float64 {
	if len(legs) == 0 {
		return nil
	}
	return NewFairProbResolver(odds).ForLegs(legs)
}
