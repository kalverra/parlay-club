package analyzer

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// MarketQuote is what the price actually looks like across the books that
// carry a selection: the median price people can get, the typical two-way hold
// at that line, and how many books priced it.
type MarketQuote struct {
	MedianImplied float64 // median raw implied probability across traditional books (0..1)
	HoldPct       float64 // median two-way overround as a decimal fraction; 0 when no book quoted both sides
	BookCount     int     // number of traditional books that priced the side
}

// BuildMarketQuotes computes per-game market quotes keyed like SharpLineKey.
// It is the sibling of BuildSharpLineBenchmarks: same grouped rows, but it
// keeps the price people can get instead of the de-vigged fair probability.
// DFS apps and exchanges are excluded, as they are from Tier 3 consensus.
func BuildMarketQuotes(rows []db.Odds) map[string]map[SharpLineKey]MarketQuote {
	byGameBook := groupOddsByGameBook(rows)
	if len(byGameBook) == 0 {
		return nil
	}

	implied := make(map[string]map[SharpLineKey][]float64)
	holds := make(map[string]map[SharpLineKey][]float64)

	for gb, bookRows := range byGameBook {
		if excludedTier3Books[gb.book] {
			continue
		}

		seen := make(map[SharpLineKey]bool, len(bookRows))
		for _, row := range bookRows {
			key, ok := marketQuoteKey(row)
			if !ok || seen[key] {
				continue
			}
			p := parlay.ImpliedProb(row.Price)
			if !(p > 0 && p < 1) {
				continue
			}
			seen[key] = true
			gameMap := implied[gb.gameID]
			if gameMap == nil {
				gameMap = make(map[SharpLineKey][]float64)
				implied[gb.gameID] = gameMap
			}
			gameMap[key] = append(gameMap[key], p)
		}

		for key, side := range pairBookRowsAllLines(bookRows) {
			if side.vigPct <= 0 {
				continue
			}
			gameMap := holds[gb.gameID]
			if gameMap == nil {
				gameMap = make(map[SharpLineKey][]float64)
				holds[gb.gameID] = gameMap
			}
			gameMap[key] = append(gameMap[key], side.vigPct)
		}
	}

	out := make(map[string]map[SharpLineKey]MarketQuote, len(implied))
	for gameID, byKey := range implied {
		gameOut := make(map[SharpLineKey]MarketQuote, len(byKey))
		for key, probs := range byKey {
			quote := MarketQuote{
				MedianImplied: medianFloat64(probs),
				BookCount:     len(probs),
			}
			if gameHolds := holds[gameID]; gameHolds != nil {
				if vigs := gameHolds[key]; len(vigs) > 0 {
					quote.HoldPct = medianFloat64(vigs)
				}
			}
			gameOut[key] = quote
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

// marketQuoteKey maps one odds row to the same selection key the sharp
// benchmarks use. Game lines and player props share the helper so a leg can
// look up its own quote with makeSharpLineKey(sharpKeyForLeg(leg), leg.Line).
func marketQuoteKey(row db.Odds) (SharpLineKey, bool) {
	market := normalizeSharpMarket(row.MarketType)
	side := strings.ToUpper(strings.TrimSpace(row.Side))
	team := strings.ToUpper(strings.TrimSpace(row.Team))

	var player string
	switch {
	case market == marketML && side == "TEAM":
		if row.Line != nil || team == "" {
			return SharpLineKey{}, false
		}
	case market == marketSpread && side == "TEAM":
		if row.Line == nil || team == "" {
			return SharpLineKey{}, false
		}
	case side == sideOver || side == sideUnder:
		if row.Line == nil {
			return SharpLineKey{}, false
		}
		if market == marketTotal {
			team = ""
		}
		if db.IsPlayerMarket(market) || strings.TrimSpace(row.PlayerName) != "" {
			player = db.NormalizePlayerName(row.PlayerName)
			if player == "" {
				return SharpLineKey{}, false
			}
		}
	default:
		return SharpLineKey{}, false
	}

	return makeSharpLineKey(SharpKey{
		MarketType: market,
		Team:       team,
		PlayerName: player,
		Side:       side,
	}, row.Line), true
}

// MarketQuoteForLeg returns the cached market quote for a leg's exact selection
// and line, or false when no matching quote exists.
func MarketQuoteForLeg(game Game, leg Leg) (MarketQuote, bool) {
	return marketQuoteForLeg(game, leg)
}

// marketQuoteForLeg returns the quote for a leg's exact selection and line.
func marketQuoteForLeg(game Game, leg Leg) (MarketQuote, bool) {
	if len(game.Quotes) == 0 {
		return MarketQuote{}, false
	}
	key := makeSharpLineKey(sharpKeyForLeg(leg), leg.Line)
	quote, ok := game.Quotes[key]
	return quote, ok
}
