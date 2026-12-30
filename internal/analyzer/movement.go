package analyzer

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	// movementLineThreshold is the smallest line change treated as real.
	// A half-point move survives football's usual .5 line increments; quarter
	// point drift does not.
	movementLineThreshold = 0.5
	// movementLineSameEpsilon treats lines within this distance as the same
	// line, so a price-only comparison can still happen when a provider sends
	// a slightly noisy float.
	movementLineSameEpsilon = 0.001
	// movementPriceThreshold is the smallest raw implied-probability change
	// treated as a price move. It scales across chalk and longshots and
	// ignores one or two cents of vig jitter.
	movementPriceThreshold = 0.015
	movementPriceEpsilon   = 1e-9
	movementDecimalEpsilon = 1e-12
)

// MovePerspective tells EvaluateMovement whose point of view to judge a quote
// change from.
type MovePerspective string

// Canonical MovePerspective values.
const (
	// MovePerspectiveMarket judges an unpicked row: neutral Opened -> Now.
	MovePerspectiveMarket MovePerspective = "market"
	// MovePerspectiveUnplaced judges whether buying now beats the saved quote.
	MovePerspectiveUnplaced MovePerspective = "unplaced"
	// MovePerspectivePlaced judges whether the market moved in favor of a
	// ticket the viewer already placed.
	MovePerspectivePlaced MovePerspective = "placed"
)

// MoveDirection is the perspective-aware judgment of a quote change.
type MoveDirection string

// Canonical MoveDirection values.
const (
	MoveFavorable   MoveDirection = "favorable"
	MoveUnfavorable MoveDirection = "unfavorable"
	MoveNeutral     MoveDirection = "neutral"
)

// QuotePoint is one side of a movement comparison: the line, American price,
// and Hit chance shown beside that price.
type QuotePoint struct {
	Line  *float64
	Price int
	Hit   HitChance
}

// QuotePointFromPrice builds a QuotePoint whose Hit chance comes from the raw
// price. Callers with a fair reference should overwrite Hit from
// FairProbResolver.HitChance or GradeLeg so the displayed chance is de-vigged.
func QuotePointFromPrice(line *float64, price int) QuotePoint {
	return QuotePoint{Line: line, Price: price, Hit: HitChanceFromPrice(price)}
}

// QuoteComparison is the market-only result of comparing two quotes, before a
// perspective decides whether the move helps or hurts someone.
type QuoteComparison struct {
	Moved       bool
	LineChanged bool
	PriceOnly   bool
	NumericDir  string // "up", "down", or ""
	BuyDelta    int    // +1 better to buy now, -1 worse to buy now, 0 flat
}

// LineMovement is the perspective-aware result the UI renders.
type LineMovement struct {
	Perspective MovePerspective
	Direction   MoveDirection
	NumericDir  string // "up", "down", or ""
	LineChanged bool
	PriceOnly   bool
	Moved       bool
	From        QuotePoint
	To          QuotePoint
}

// CompareQuote is the single market-aware comparison seam for line movement.
// It compares two quotes for the same selection and reports the numeric shift
// and whether To is better or worse for someone buying now. It is pure and
// deterministic.
//
// Alternate legs compare exact-line price only and ignore mismatched lines.
// Primary markets use a .5 line threshold, or a 1.5 percentage-point raw
// implied-probability threshold when the line is absent or unchanged.
func CompareQuote(market, side string, isAlt bool, from, to QuotePoint) QuoteComparison {
	market = normalizeSharpMarket(market)
	side = strings.ToUpper(strings.TrimSpace(side))
	if market == marketOther || from.Price == 0 || to.Price == 0 {
		return QuoteComparison{}
	}

	if sameMovementLine(from.Line, to.Line) {
		return compareMovementPrice(from.Price, to.Price)
	}
	if from.Line == nil || to.Line == nil || isAlt {
		return QuoteComparison{}
	}

	delta := *to.Line - *from.Line
	if math.Abs(delta) < movementLineThreshold-lineMatchEpsilon {
		return QuoteComparison{}
	}

	numericDir := "down"
	if delta > 0 {
		numericDir = "up"
	}
	return QuoteComparison{
		Moved:       true,
		LineChanged: true,
		NumericDir:  numericDir,
		BuyDelta:    movementLineBuyDelta(market, side, delta),
	}
}

// EvaluateMovement compares two quotes and maps the result for perspective:
// market rows stay neutral, unplaced rows say better or worse to buy now, and
// placed rows flip so a market that steamed past a locked ticket reads as
// favorable.
func EvaluateMovement(
	market, side string,
	isAlt bool,
	perspective MovePerspective,
	from, to QuotePoint,
) LineMovement {
	comparison := CompareQuote(market, side, isAlt, from, to)
	movement := LineMovement{
		Perspective: perspective,
		Direction:   MoveNeutral,
		NumericDir:  comparison.NumericDir,
		LineChanged: comparison.LineChanged,
		PriceOnly:   comparison.PriceOnly,
		Moved:       comparison.Moved,
		From:        from,
		To:          to,
	}
	if !comparison.Moved {
		return movement
	}

	switch perspective {
	case MovePerspectiveUnplaced:
		switch {
		case comparison.BuyDelta > 0:
			movement.Direction = MoveFavorable
		case comparison.BuyDelta < 0:
			movement.Direction = MoveUnfavorable
		}
	case MovePerspectivePlaced:
		switch {
		case comparison.BuyDelta < 0:
			movement.Direction = MoveFavorable
		case comparison.BuyDelta > 0:
			movement.Direction = MoveUnfavorable
		}
	default:
		movement.Direction = MoveNeutral
	}
	return movement
}

func sameMovementLine(left, right *float64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return math.Abs(*left-*right) <= movementLineSameEpsilon
}

func compareMovementPrice(fromPrice, toPrice int) QuoteComparison {
	fromImplied := parlay.ImpliedProb(fromPrice)
	toImplied := parlay.ImpliedProb(toPrice)
	if math.Abs(toImplied-fromImplied) < movementPriceThreshold-movementPriceEpsilon {
		return QuoteComparison{}
	}

	fromDecimal := parlay.AmericanToDecimal(fromPrice)
	toDecimal := parlay.AmericanToDecimal(toPrice)
	buyDelta := 0
	switch {
	case toDecimal > fromDecimal+movementDecimalEpsilon:
		buyDelta = 1
	case toDecimal < fromDecimal-movementDecimalEpsilon:
		buyDelta = -1
	default:
		return QuoteComparison{}
	}

	numericDir := "down"
	if toImplied > fromImplied {
		numericDir = "up"
	}
	return QuoteComparison{
		Moved:      true,
		PriceOnly:  true,
		NumericDir: numericDir,
		BuyDelta:   buyDelta,
	}
}

func movementLineBuyDelta(market, side string, delta float64) int {
	lineDir := 1
	if delta < 0 {
		lineDir = -1
	}
	if market == marketSpread {
		return lineDir
	}
	switch side {
	case sideOver, sideYes:
		return -lineDir
	case sideUnder, sideNo:
		return lineDir
	default:
		return 0
	}
}
