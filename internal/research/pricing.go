package research

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// BetPricing compares cached sportsbook quotes for one selection and carries
// two-way de-vigged fair probability when a book prices both sides.
type BetPricing struct {
	HasPrices     bool
	HomeBook      string
	HomeLine      *float64
	HomeOdds      int
	ConsensusLine *float64
	ConsensusOdds int
	BestBook      string
	BestLine      *float64
	BestOdds      int
	HasDevig      bool
	DevigFairProb float64
	DevigEdge     string
	DevigNote     string
	SnapshotBooks []BookQuote
	BookCount     int
	Books         []BookQuote
}

// BookQuote is one sportsbook's cached line and American price for a bet.
type BookQuote struct {
	Book string
	Line *float64
	Odds int
	Home bool
	Best bool
}

// betBookPrice is one book's chosen cached price for the bet.
type betBookPrice struct {
	book string
	key  string
	odds int
	line *float64
}

// BuildPricing compares cached books for one bet and removes the vig when a
// book prices both sides.
func BuildPricing(odds []db.Odds, row board.Row, game db.Game, homeBook string) BetPricing {
	prices := betBookPrices(odds, betRowSelection(row), row.Line)
	if len(prices) == 0 {
		return BetPricing{}
	}

	pool := prices
	sameLine := make([]betBookPrice, 0, len(prices))
	for _, price := range prices {
		if db.SameLine(price.line, row.Line) {
			sameLine = append(sameLine, price)
		}
	}
	if len(sameLine) > 0 {
		pool = sameLine
	}

	pricing := BetPricing{
		HasPrices:     true,
		Books:         make([]BookQuote, 0, len(prices)),
		HomeBook:      strings.TrimSpace(homeBook),
		ConsensusLine: betMedianLine(pool),
		ConsensusOdds: betMedianPrice(pool),
	}

	best := pool[0]
	for _, price := range pool[1:] {
		if parlay.AmericanToDecimal(price.odds) > parlay.AmericanToDecimal(best.odds) {
			best = price
		}
	}
	pricing.BestBook = best.book
	pricing.BestLine = cloneFloatPtr(best.line)
	pricing.BestOdds = best.odds

	homeKey := db.NormalizeBook(pricing.HomeBook)
	bestKey := best.key
	for _, price := range prices {
		quote := BookQuote{
			Book: price.book,
			Line: cloneFloatPtr(price.line),
			Odds: price.odds,
			Home: homeKey != "" && price.key == homeKey,
			Best: price.key == bestKey,
		}
		pricing.Books = append(pricing.Books, quote)
		if quote.Home {
			pricing.HomeBook = price.book
			pricing.HomeLine = cloneFloatPtr(price.line)
			pricing.HomeOdds = price.odds
		}
	}
	slices.SortStableFunc(pricing.Books, func(left, right BookQuote) int {
		if left.Home != right.Home {
			if left.Home {
				return -1
			}
			return 1
		}
		if left.Best != right.Best {
			if left.Best {
				return -1
			}
			return 1
		}
		return strings.Compare(left.Book, right.Book)
	})

	pricing.BookCount = len(pricing.Books)
	pricing.SnapshotBooks = extractSnapshotBooks(pricing.Books, homeKey)
	pricing.DevigEdge, pricing.DevigNote, pricing.DevigFairProb, pricing.HasDevig = betDevigEdge(
		odds, row, game, best.odds,
	)
	return pricing
}

// extractSnapshotBooks returns the explicit FanDuel and DraftKings quotes
// ordered with homeKey first when it is one of them.
func extractSnapshotBooks(books []BookQuote, homeKey string) []BookQuote {
	var fd, dk *BookQuote
	for i := range books {
		switch db.NormalizeBook(books[i].Book) {
		case "fanduel":
			fd = &books[i]
		case "draftkings":
			dk = &books[i]
		}
	}
	out := make([]BookQuote, 0, 2)
	if homeKey == "draftkings" {
		if dk != nil {
			out = append(out, *dk)
		}
		if fd != nil {
			out = append(out, *fd)
		}
		return out
	}
	if fd != nil {
		out = append(out, *fd)
	}
	if dk != nil {
		out = append(out, *dk)
	}
	return out
}

// betBookPrices groups one selection's cached odds by book, choosing the book's
// line closest to want when it prices more than one.
func betBookPrices(odds []db.Odds, selection db.SelectionKey, want *float64) []betBookPrice {
	byBook := make(map[string][]db.Odds)
	display := make(map[string]string)
	for _, o := range odds {
		if !db.SameSelection(selection, db.OddsSelection(o)) {
			continue
		}
		key := db.NormalizeBook(o.Book)
		if key == "" {
			continue
		}
		if _, ok := display[key]; !ok {
			display[key] = o.Book
		}
		byBook[key] = append(byBook[key], o)
	}
	prices := make([]betBookPrice, 0, len(byBook))
	for key, rows := range byBook {
		chosen := closestBetLine(rows, want)
		prices = append(prices, betBookPrice{
			book: display[key],
			key:  key,
			odds: chosen.Price,
			line: chosen.Line,
		})
	}
	slices.SortFunc(prices, func(left, right betBookPrice) int {
		return strings.Compare(left.key, right.key)
	})
	return prices
}

// closestBetLine picks the book's row on want's line, or the nearest line.
func closestBetLine(rows []db.Odds, want *float64) db.Odds {
	chosen := rows[0]
	bestDelta := math.Inf(1)
	for _, o := range rows {
		if want != nil && o.Line != nil && *o.Line == *want {
			return o
		}
		if want == nil {
			if o.Line == nil {
				return o
			}
			continue
		}
		if o.Line == nil {
			continue
		}
		delta := math.Abs(*o.Line - *want)
		if delta < bestDelta {
			bestDelta = delta
			chosen = o
		}
	}
	return chosen
}

// betMedianPrice is the median American price across the books.
func betMedianPrice(prices []betBookPrice) int {
	decimals := make([]float64, 0, len(prices))
	for _, price := range prices {
		if price.odds == 0 {
			continue
		}
		decimals = append(decimals, parlay.AmericanToDecimal(price.odds))
	}
	if len(decimals) == 0 {
		return 0
	}
	return parlay.DecimalToAmerican(parlay.ReferencePrice(decimals, 0))
}

// betMedianLine is the median cached line across the books.
func betMedianLine(prices []betBookPrice) *float64 {
	lines := make([]float64, 0, len(prices))
	for _, price := range prices {
		if price.line != nil {
			lines = append(lines, *price.line)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	median := medianFloat64(lines)
	return &median
}

func medianFloat64(vals []float64) float64 {
	cp := slices.Clone(vals)
	slices.Sort(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}

// betDevigEdge removes the vig from books that price both sides and reports the
// edge between fair probability and the best price's implied probability.
func betDevigEdge(odds []db.Odds, row board.Row, game db.Game, bestPrice int) (string, string, float64, bool) {
	opposite, ok := betOppositeSelection(row, game)
	if !ok || bestPrice == 0 {
		return "", "", 0, false
	}
	selection := betRowSelection(row)
	type twoWay struct {
		sel      *db.Odds
		opposite *db.Odds
	}
	byBook := make(map[string]*twoWay)
	for i := range odds {
		o := &odds[i]
		key := db.NormalizeBook(o.Book)
		if key == "" || !betSameMarketLine(*o, row) {
			continue
		}
		entry, exists := byBook[key]
		if !exists {
			entry = &twoWay{}
			byBook[key] = entry
		}
		if entry.sel == nil && db.SameSelection(selection, db.OddsSelection(*o)) {
			entry.sel = o
		}
		if entry.opposite == nil && db.SameSelection(opposite, db.OddsSelection(*o)) {
			entry.opposite = o
		}
	}

	var fairProbs []float64
	for _, entry := range byBook {
		if entry.sel == nil || entry.opposite == nil {
			continue
		}
		probability, _, ok := parlay.DevigTwoWay(entry.sel.Price, entry.opposite.Price)
		if ok {
			fairProbs = append(fairProbs, probability)
		}
	}
	if len(fairProbs) == 0 {
		return "", "", 0, false
	}
	var sum float64
	for _, p := range fairProbs {
		sum += p
	}
	fair := sum / float64(len(fairProbs))
	implied := parlay.ImpliedProb(bestPrice)
	edge := fair - implied
	note := fmt.Sprintf("De-vig fair %s at the best price", parlay.FormatChance(fair))
	if math.Abs(edge) < 0.001 {
		return "Even", note, fair, true
	}
	return fmt.Sprintf("%+.1f%%", edge*100), note, fair, true
}

// betSameMarketLine reports whether a two-way book row sits on the bet's line.
// Spreads and moneylines have no shared number, so they always match.
func betSameMarketLine(o db.Odds, row board.Row) bool {
	switch row.Market {
	case market.Spread, market.ML:
		return true
	default:
		return db.SameLine(o.Line, row.Line)
	}
}

// betOppositeSelection names the other side of the bet's two-way market.
func betOppositeSelection(row board.Row, game db.Game) (db.SelectionKey, bool) {
	side := oppositeBetSide(row.Side)
	if side == "" {
		return db.SelectionKey{}, false
	}
	key := betRowSelection(row)
	key.Side = side
	switch row.Market {
	case market.Spread, market.ML:
		switch row.Team {
		case game.HomeTeam:
			key.Team = game.AwayTeam
		case game.AwayTeam:
			key.Team = game.HomeTeam
		default:
			return db.SelectionKey{}, false
		}
		key.PlayerID = ""
		key.PlayerName = ""
	case market.Total:
		key.Team = ""
	case market.TeamTotal:
		key.PlayerID = ""
		key.PlayerName = ""
	case market.AnytimeTD:
		return db.SelectionKey{}, false
	default:
		if !db.IsPlayerMarket(row.Market) {
			return db.SelectionKey{}, false
		}
	}
	return key, true
}

// oppositeBetSide flips a two-way side.
func oppositeBetSide(side string) string {
	switch side {
	case "OVER":
		return "UNDER"
	case "UNDER":
		return "OVER"
	case "TEAM":
		return "TEAM"
	default:
		return ""
	}
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func formatOdds(odds int) string {
	if odds > 0 {
		return fmt.Sprintf("+%d", odds)
	}
	return strconv.Itoa(odds)
}
