package research

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// BetPricing compares cached sportsbook quotes for one selection and carries
// the analyzer HitChance's edge over the best cached price when a real market
// fair reference exists.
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

// BuildPricing compares cached books for one bet and reports the edge between
// hit and the best cached price when a market fair reference exists.
func BuildPricing(
	odds []db.Odds,
	row board.Row,
	homeBook string,
	hit analyzer.HitChance,
	marketFair bool,
) BetPricing {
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
	if marketFair {
		pricing.applyEdge(hit, best.odds)
	}
	return pricing
}

// applyEdge reports the bet's fair HitChance over the best cached price's
// break-even implied chance.
func (p *BetPricing) applyEdge(hit analyzer.HitChance, bestPrice int) {
	if !(hit.Prob > 0 && hit.Prob < 1) {
		return
	}
	implied := analyzer.HitChanceFromPrice(bestPrice)
	if !(implied.Prob > 0 && implied.Prob < 1) {
		return
	}
	edge := hit.Prob - implied.Prob
	p.HasDevig = true
	p.DevigFairProb = hit.Prob
	p.DevigNote = fmt.Sprintf("De-vig fair %s at the best price", parlay.FormatChance(hit.Prob))
	if math.Abs(edge) < 0.001 {
		p.DevigEdge = "Even"
		return
	}
	p.DevigEdge = fmt.Sprintf("%+.1f%%", edge*100)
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
