package analyzer

import (
	"fmt"
	"math"
	"slices"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// LegCut is the share of a fair payout the book keeps on one leg.
type LegCut struct {
	Known   bool    // the leg has a price and a fair chance, from its hold estimate or a fair reference
	Guessed bool    // no two-way price, so a typical hold stands in
	Share   float64 // 1 - fair*decimal; may be below zero
}

// LegCost is one leg's part of a ticket's cut, for the receipt's costliest list.
type LegCost struct {
	LegID int64
	Label string // selection as shown on the slip
	Share float64
}

// BookCut is what the book keeps across a ticket.
type BookCut struct {
	Has      bool
	Share    float64   // 0..1, floored at zero
	Dollars  int       // per $100
	Costly   []LegCost // up to three legs, costliest first
	Headline string    // "Book keeps about $17 of every $100"
	Short    string    // "Cut ~$17"
	Compare  string    // "A single -110 bet: about $5"
	Notes    []string  // guessed legs, skipped legs, same game
}

const (
	bookCutSameGameNote = "Books pay less on same-game combos, so the real cut is probably higher."
	bookCutCompare      = "A single -110 bet: about $5"
)

// legCut computes one leg's cut from the same hold estimate and fair chance
// the vig-stack math uses.
func legCut(leg Leg, report LegReport, games map[string]Game) LegCut {
	decimal := parlay.AmericanToDecimal(leg.Odds)
	if decimal <= 1 {
		return LegCut{}
	}
	hold, measured := legHold(leg, games)
	if hold <= 0 && !report.Hit.NoVig {
		return LegCut{}
	}
	fair := fairEstimate(leg, report, hold)
	if fair <= 0 || fair >= 1 {
		return LegCut{}
	}
	return LegCut{
		Known:   true,
		Guessed: !measured && hold > 0,
		Share:   1 - fair*decimal,
	}
}

// fillLegCuts copies each leg's cut onto its report so a viewer subset can be
// re-totaled without the games map.
func fillLegCuts(legs []Leg, reports []LegReport, games map[string]Game) {
	for i := range reports {
		if i >= len(legs) {
			return
		}
		reports[i].Cut = legCut(legs[i], reports[i], games)
	}
}

// buildBookCut totals the known leg cuts on a ticket. The parts live on the
// reports, so ForViewer can rebuild a smaller ticket's cut from what is left.
func buildBookCut(legs []Leg, reports []LegReport) BookCut {
	product := 1.0
	counted := 0
	guessed := 0
	skipped := 0
	costly := make([]LegCost, 0, len(legs))
	for i, leg := range legs {
		decimal := parlay.AmericanToDecimal(leg.Odds)
		if decimal <= 1 {
			continue
		}
		if i >= len(reports) || !reports[i].Cut.Known {
			skipped++
			continue
		}
		cut := reports[i].Cut
		product *= 1 - cut.Share
		counted++
		if cut.Guessed {
			guessed++
		}
		if cut.Share > 0 {
			costly = append(costly, LegCost{
				LegID: leg.ID,
				Label: selection(leg),
				Share: cut.Share,
			})
		}
	}
	if counted == 0 {
		return BookCut{}
	}
	raw := 1 - product
	share := max(raw, 0)
	if share > 1 {
		share = 1
	}
	dollars := cutDollars(share)

	out := BookCut{
		Has:      true,
		Share:    share,
		Dollars:  dollars,
		Headline: "Book keeps " + CutDollars(dollars) + " of every $100",
		Costly:   topLegCosts(costly),
		Compare:  bookCutCompare,
		Notes:    bookCutNotes(legs, guessed, skipped),
	}
	out.Short = CutShort(share)
	return out
}

// cutDollars rounds a floored book-cut share to whole dollars per $100. Every
// cut chip, band, and headline reads its dollars through here so a rounding
// change cannot split them.
func cutDollars(share float64) int {
	return int(math.Round(share * 100))
}

// CutShort renders a ticket's short cut chip from its floored share.
func CutShort(share float64) string {
	dollars := cutDollars(share)
	if dollars < 1 {
		return "Cut <$1"
	}
	return fmt.Sprintf("Cut ~$%d", dollars)
}

// CutDollars renders a ticket's cut in whole dollars per $100, keeping the
// sub-dollar floor in one place.
func CutDollars(dollars int) string {
	if dollars < 1 {
		return "less than $1"
	}
	return fmt.Sprintf("about $%d", dollars)
}

// CutBandLabels names the four book-cut bands per $100, cheapest first.
var CutBandLabels = []string{"under $10", "$10–19", "$20–29", "$30 and up"}

// CutBandIndex maps a floored book-cut share to its band in CutBandLabels.
func CutBandIndex(share float64) int {
	dollars := cutDollars(share)
	switch {
	case dollars < 10:
		return 0
	case dollars < 20:
		return 1
	case dollars < 30:
		return 2
	default:
		return 3
	}
}

// topLegCosts sorts the costliest legs first, keeping slip order on ties, and
// cuts the list to the receipt's three rows.
func topLegCosts(costs []LegCost) []LegCost {
	slices.SortStableFunc(costs, func(left, right LegCost) int {
		switch {
		case left.Share > right.Share:
			return -1
		case left.Share < right.Share:
			return 1
		default:
			return 0
		}
	})
	if len(costs) > 3 {
		costs = costs[:3]
	}
	return costs
}

func bookCutNotes(legs []Leg, guessed, skipped int) []string {
	notes := make([]string, 0, 3)
	if guessed == 1 {
		notes = append(notes, "1 leg uses a typical cut because no book showed both sides.")
	} else if guessed > 1 {
		notes = append(notes, fmt.Sprintf("%d legs use a typical cut because no book showed both sides.", guessed))
	}
	if skipped == 1 {
		notes = append(notes, "Not counting 1 leg we can't price.")
	} else if skipped > 1 {
		notes = append(notes, fmt.Sprintf("Not counting %d legs we can't price.", skipped))
	}
	if hasSameGame(legs) {
		notes = append(notes, bookCutSameGameNote)
	}
	return notes
}

func hasSameGame(legs []Leg) bool {
	seen := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if leg.GameID == "" {
			continue
		}
		if seen[leg.GameID] {
			return true
		}
		seen[leg.GameID] = true
	}
	return false
}
