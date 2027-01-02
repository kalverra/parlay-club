package web

import (
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

// LineMovementView is the one shared movement display model. Every before and
// after price is paired with its Hit chance through PriceChanceView so the
// template never prints a raw price.
type LineMovementView struct {
	Perspective        string
	Direction          string
	NumericDir         string
	Moved              bool
	LineChanged        bool
	PriceOnly          bool
	Pill               string
	PillClass          string
	FromLabel          string
	ToLabel            string
	FromText           string
	ToText             string
	Caption            string
	BookNote           string
	FromPriceChance    PriceChanceView
	ToPriceChance      PriceChanceView
	HasOpening         bool
	OpeningLabel       string
	OpeningText        string
	OpeningPriceChance PriceChanceView
	From               string
}

// buildLegMovementViews builds one movement view per leg from the saved leg or
// the viewer's placement snapshot to the current stored market. snapshots is
// nil for signed-out viewers, so public share pages always judge movement from
// the saved leg instead of revealing per-member placement data.
func buildLegMovementViews(
	legs []db.Leg,
	weekOdds []db.Odds,
	openingOdds []db.Odds,
	snapshots map[int64]db.LegPlacementSnapshot,
	homeBook string,
	includeOpening bool,
) map[int64]*LineMovementView {
	if len(legs) == 0 {
		return nil
	}
	oddsByGame := make(map[string][]db.Odds)
	for _, row := range weekOdds {
		oddsByGame[row.GameID] = append(oddsByGame[row.GameID], row)
	}
	openingByGame := make(map[string][]db.Odds)
	for _, row := range openingOdds {
		openingByGame[row.GameID] = append(openingByGame[row.GameID], row)
	}
	resolver := analyzer.NewFairProbResolver(weekOdds)
	out := make(map[int64]*LineMovementView)
	for _, leg := range legs {
		gameID := db.StringValue(leg.GameID)
		if gameID == "" || leg.Odds == 0 {
			continue
		}
		rows := oddsByGame[gameID]

		snapshot, hasSnapshot := snapshots[leg.ID]
		if hasSnapshot && snapshot.Price == 0 {
			hasSnapshot = false
		}
		perspective := analyzer.MovePerspectiveUnplaced
		from := legStoredQuotePoint(leg, resolver)
		if hasSnapshot {
			perspective = analyzer.MovePerspectivePlaced
			from = placementQuotePoint(snapshot)
		}
		if from.Hit.Percent == "" {
			from.Hit = analyzer.HitChanceFromPrice(from.Price)
		}
		books := legMovementBooks(homeBook, snapshot.Book)
		placedBook := ""
		if hasSnapshot {
			placedBook = db.NormalizeBook(snapshot.Book)
		}
		movement, ok := movedLegMovement(leg, rows, books, placedBook, resolver, perspective, from)
		if !ok {
			continue
		}
		team := db.StringValue(leg.Team)
		player := db.StringValue(leg.PlayerName)
		side := db.StringValue(leg.Side)
		view := newLineMovementView(movement, leg.MarketType, team, player, side)
		view.BookNote = movementBookNote(leg, rows, from)
		if includeOpening {
			if opening, found := currentLegQuotePoint(
				leg, openingByGame[gameID], books, resolver,
			); found {
				openingChance := newPriceChanceView(opening.Price, opening.Hit)
				openingChance.PriceClass = "ui-odds"
				view.HasOpening = true
				view.OpeningLabel = "First seen"
				view.OpeningText = movementQuoteText(
					leg.MarketType, team, player, side, opening.Line,
				)
				view.OpeningPriceChance = openingChance
			}
		}
		out[leg.ID] = view
	}
	return out
}

func cloneMovementLine(line *float64) *float64 {
	if line == nil {
		return nil
	}
	cloned := *line
	return &cloned
}

func legStoredQuotePoint(leg db.Leg, resolver *analyzer.FairProbResolver) analyzer.QuotePoint {
	// The stored baseline must be a quote that was quoted together. After an
	// auto-sync original_line holds the old number while odds was rewritten to
	// the market price for the new line, so pairing it with odds would invent a
	// quote nobody ever offered.
	hit := resolver.HitChance(leg)
	if hit.Percent == "" {
		hit = analyzer.HitChanceFromPrice(leg.Odds)
	}
	return analyzer.QuotePoint{Line: cloneMovementLine(leg.Line), Price: leg.Odds, Hit: hit}
}

func placementQuotePoint(snapshot db.LegPlacementSnapshot) analyzer.QuotePoint {
	hit := analyzer.HitChance{}
	if snapshot.HitPct != nil {
		pct := *snapshot.HitPct
		// Snapshots store only the rounded percentage, without its source, and
		// capture falls back to the raw implied chance when the leg had no fair
		// quote. Default to implied so the UI never claims a de-vigged chance.
		hit = analyzer.HitChance{
			Prob:    float64(pct) / 100,
			Percent: fmt.Sprintf("%d%%", pct),
		}
	}
	return analyzer.QuotePoint{Line: cloneMovementLine(snapshot.Line), Price: snapshot.Price, Hit: hit}
}

func legMovementBooks(homeBook, snapshotBook string) []string {
	books := make([]string, 0, 4)
	seen := make(map[string]bool, 4)
	add := func(book string) {
		book = db.NormalizeBook(book)
		if book == "" || seen[book] {
			return
		}
		seen[book] = true
		books = append(books, book)
	}
	add(snapshotBook)
	add(homeBook)
	add("fanduel")
	add("draftkings")
	return books
}

func legBookQuotePoint(
	leg db.Leg,
	odds []db.Odds,
	book string,
	resolver *analyzer.FairProbResolver,
) (analyzer.QuotePoint, bool) {
	row, ok := db.MatchBookOdds(leg, odds, book)
	if !ok || row.Price == 0 {
		return analyzer.QuotePoint{}, false
	}
	quoteLeg := leg
	quoteLeg.Line = row.Line
	quoteLeg.Odds = row.Price
	hit := resolver.HitChance(quoteLeg)
	if hit.Percent == "" {
		hit = analyzer.HitChanceFromPrice(row.Price)
	}
	return analyzer.QuotePoint{
		Line:  cloneMovementLine(row.Line),
		Price: row.Price,
		Hit:   hit,
	}, true
}

// movedLegMovement evaluates the baseline against each candidate book quote
// and returns the first movement that clears the threshold, so a book that
// still quotes the baseline never hides a move on the other book. For placed
// legs with a recorded placement book, it compares against that book alone when
// a live quote exists so split-book pricing never reads as line movement. When
// no book quote exists it falls back to the stored leg quote.
func movedLegMovement(
	leg db.Leg,
	odds []db.Odds,
	books []string,
	placedBook string,
	resolver *analyzer.FairProbResolver,
	perspective analyzer.MovePerspective,
	from analyzer.QuotePoint,
) (analyzer.LineMovement, bool) {
	side := db.StringValue(leg.Side)
	if perspective == analyzer.MovePerspectivePlaced && placedBook != "" {
		if to, ok := legBookQuotePoint(leg, odds, placedBook, resolver); ok {
			if to.Hit.Percent == "" {
				to.Hit = analyzer.HitChanceFromPrice(to.Price)
			}
			movement := analyzer.EvaluateMovement(
				leg.MarketType, side, leg.IsAlt, perspective, from, to,
			)
			if isVisibleMovement(movement) {
				return movement, true
			}
			return analyzer.LineMovement{}, false
		}
	}
	quotes := make([]analyzer.QuotePoint, 0, len(books)+1)
	for _, book := range books {
		quote, ok := legBookQuotePoint(leg, odds, book, resolver)
		if ok {
			quotes = append(quotes, quote)
		}
	}
	if len(quotes) == 0 {
		quotes = append(quotes, legStoredQuotePoint(leg, resolver))
	}
	for _, to := range quotes {
		if to.Hit.Percent == "" {
			to.Hit = analyzer.HitChanceFromPrice(to.Price)
		}
		movement := analyzer.EvaluateMovement(
			leg.MarketType, side, leg.IsAlt, perspective, from, to,
		)
		if isVisibleMovement(movement) {
			return movement, true
		}
	}
	return analyzer.LineMovement{}, false
}

// isVisibleMovement suppresses price-only moves whose displayed Hit chance did
// not change (for example, vig trimming on a soft book while consensus Hit%
// stays flat), preventing nonsensical "50% -> 50%" pills.
func isVisibleMovement(movement analyzer.LineMovement) bool {
	if !movement.Moved {
		return false
	}
	if movement.PriceOnly &&
		movement.From.Hit.Percent != "" &&
		movement.From.Hit.Percent == movement.To.Hit.Percent {
		return false
	}
	return true
}

func currentLegQuotePoint(
	leg db.Leg,
	odds []db.Odds,
	books []string,
	resolver *analyzer.FairProbResolver,
) (analyzer.QuotePoint, bool) {
	if len(odds) == 0 {
		return analyzer.QuotePoint{}, false
	}
	for _, book := range books {
		if quote, ok := legBookQuotePoint(leg, odds, book, resolver); ok {
			return quote, true
		}
	}
	return analyzer.QuotePoint{}, false
}

// movementBookNote attributes a line move to the books that quoted it, keeping
// the split-book labels the slip used to show beside the old numeric drift.
func movementBookNote(leg db.Leg, odds []db.Odds, from analyzer.QuotePoint) string {
	if from.Line == nil {
		return ""
	}
	type bookMove struct {
		code     string
		arrow    string
		lineText string
		line     float64
	}
	movements := make([]bookMove, 0, 2)
	for _, spec := range []struct{ book, code string }{
		{"fanduel", "FD"},
		{"draftkings", "DK"},
	} {
		row, ok := db.MatchBookOdds(leg, odds, spec.book)
		if !ok || row.Price == 0 || row.Line == nil {
			continue
		}
		if db.SameLine(row.Line, from.Line) {
			continue
		}
		comparison := analyzer.CompareQuote(
			leg.MarketType, db.StringValue(leg.Side), leg.IsAlt,
			from,
			analyzer.QuotePoint{Line: row.Line, Price: row.Price, Hit: from.Hit},
		)
		if !comparison.LineChanged {
			continue
		}
		lineText := formatExportLine(leg.MarketType, row.Line)
		if lineText == "" {
			continue
		}
		arrow := "↓"
		if *row.Line > *from.Line {
			arrow = "↑"
		}
		movements = append(movements, bookMove{
			code:     spec.code,
			arrow:    arrow,
			lineText: lineText,
			line:     *row.Line,
		})
	}
	switch len(movements) {
	case 0:
		return ""
	case 1:
		m := movements[0]
		return fmt.Sprintf("%s %s %s", m.code, m.arrow, m.lineText)
	default:
		first, second := movements[0], movements[1]
		if db.SameLine(&first.line, &second.line) {
			return fmt.Sprintf(
				"%s & %s %s %s",
				first.code, second.code, first.arrow, first.lineText,
			)
		}
		return fmt.Sprintf(
			"%s %s %s · %s %s %s",
			first.code, first.arrow, first.lineText,
			second.code, second.arrow, second.lineText,
		)
	}
}

// marketMovementView builds a neutral Opened -> Now movement for an unpicked
// primary board row, or nil when the row did not move meaningfully.
func marketMovementView(row board.Row) *LineMovementView {
	if row.IsAlt || row.OpeningPrice == 0 || row.Odds == 0 {
		return nil
	}
	from := analyzer.QuotePointFromPrice(row.OpeningLine, row.OpeningPrice)
	to := analyzer.QuotePointFromPrice(row.Line, row.Odds)
	return evaluateMovementView(
		row.Market, row.Team, row.PlayerName, row.Side, row.IsAlt,
		analyzer.MovePerspectiveMarket, from, to,
	)
}

// unplacedMovementView builds a Better/Worse to buy now movement for a picked
// board row or tray leg from the saved quote to the current board quote.
func unplacedMovementView(row board.Row) *LineMovementView {
	if row.Picked == 0 || row.PickedOdds == 0 || row.Odds == 0 {
		return nil
	}
	from := analyzer.QuotePointFromPrice(row.PickedLine, row.PickedOdds)
	to := analyzer.QuotePointFromPrice(row.Line, row.Odds)
	return evaluateMovementView(
		row.Market, row.Team, row.PlayerName, row.Side, row.IsAlt,
		analyzer.MovePerspectiveUnplaced, from, to,
	)
}

func evaluateMovementView(
	market, team, player, side string,
	isAlt bool,
	perspective analyzer.MovePerspective,
	from, to analyzer.QuotePoint,
) *LineMovementView {
	if from.Price == 0 || to.Price == 0 {
		return nil
	}
	if from.Hit.Percent == "" {
		from.Hit = analyzer.HitChanceFromPrice(from.Price)
	}
	if to.Hit.Percent == "" {
		to.Hit = analyzer.HitChanceFromPrice(to.Price)
	}
	movement := analyzer.EvaluateMovement(market, side, isAlt, perspective, from, to)
	if !isVisibleMovement(movement) {
		return nil
	}
	return newLineMovementView(movement, market, team, player, side)
}

func newLineMovementView(
	movement analyzer.LineMovement,
	market, team, player, side string,
) *LineMovementView {
	fromChance := newPriceChanceView(movement.From.Price, movement.From.Hit)
	fromChance.PriceClass = "ui-odds"
	toChance := newPriceChanceView(movement.To.Price, movement.To.Hit)
	toChance.PriceClass = "ui-odds"

	fromText := movementQuoteText(market, team, player, side, movement.From.Line)
	toText := movementQuoteText(market, team, player, side, movement.To.Line)
	view := &LineMovementView{
		Perspective:     string(movement.Perspective),
		Direction:       string(movement.Direction),
		NumericDir:      movement.NumericDir,
		Moved:           movement.Moved,
		LineChanged:     movement.LineChanged,
		PriceOnly:       movement.PriceOnly,
		PillClass:       movementPillClass(movement.Perspective, movement.Direction),
		FromLabel:       movementFromLabel(movement.Perspective),
		ToLabel:         "Now",
		FromText:        fromText,
		ToText:          toText,
		Caption:         movementCaption(movement, market, side, fromText, toText),
		FromPriceChance: fromChance,
		ToPriceChance:   toChance,
	}
	view.Pill = movementPillText(movement, market, view.FromText, view.ToText)
	return view
}

func movementFromLabel(perspective analyzer.MovePerspective) string {
	switch perspective {
	case analyzer.MovePerspectivePlaced:
		return "Placed"
	case analyzer.MovePerspectiveUnplaced:
		return "Saved"
	default:
		return "First seen"
	}
}

func movementPillClass(perspective analyzer.MovePerspective, direction analyzer.MoveDirection) string {
	switch direction {
	case analyzer.MoveFavorable:
		return "border-positive bg-positive-soft text-positive-ink"
	case analyzer.MoveUnfavorable:
		if perspective == analyzer.MovePerspectivePlaced {
			return "border-danger bg-danger-soft text-danger-ink"
		}
		return "border-warning bg-warning-soft text-warning-ink"
	default:
		return "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	}
}

func movementPillText(
	movement analyzer.LineMovement,
	market, fromText, toText string,
) string {
	fromLine := movementLineText(market, movement.From.Line)
	toLine := movementLineText(market, movement.To.Line)
	switch movement.Perspective {
	case analyzer.MovePerspectiveUnplaced, analyzer.MovePerspectivePlaced:
		prefix := "Worse now"
		if movement.Direction == analyzer.MoveFavorable {
			prefix = "Better now"
		}
		if movement.Perspective == analyzer.MovePerspectivePlaced {
			prefix = "Against you"
			if movement.Direction == analyzer.MoveFavorable {
				prefix = "In your favor"
			}
			if movement.LineChanged && toLine != "" {
				return prefix + " · now " + toLine
			}
			toChance := movement.To.Hit.Percent
			if toChance != "" {
				return prefix + " · now " + toChance
			}
			return prefix
		}
		suffix := toLine
		if suffix == "" {
			suffix = movement.To.Hit.Percent
		}
		if suffix == "" {
			suffix = toText
		}
		if suffix == "" {
			return prefix
		}
		return prefix + " · " + suffix
	default:
		if movement.LineChanged {
			if fromLine != "" && toLine != "" {
				return "Opened " + fromLine + " → " + toLine
			}
			if fromText != "" || toText != "" {
				return "Opened " + fromText + " → " + toText
			}
		}
		fromChance := movement.From.Hit.Percent
		toChance := movement.To.Hit.Percent
		if fromChance != "" && toChance != "" {
			return "Opened " + fromChance + " → " + toChance
		}
		return "Opened → Now"
	}
}

func movementCaption(movement analyzer.LineMovement, market, side, fromText, toText string) string {
	switch movement.Perspective {
	case analyzer.MovePerspectiveUnplaced:
		switch {
		case movement.Direction == analyzer.MoveFavorable && movement.LineChanged:
			return "The line is better to buy now; sync to update your slip."
		case movement.Direction == analyzer.MoveFavorable:
			return "The price is better to buy now; sync to update your slip."
		case movement.LineChanged:
			return "The line moved against buying now; sync to update your slip."
		default:
			return "The price got worse to buy now; sync to update your slip."
		}
	case analyzer.MovePerspectivePlaced:
		if movement.LineChanged {
			upperSide := strings.ToUpper(strings.TrimSpace(side))
			toLine := movementLineText(market, movement.To.Line)
			if (upperSide == "OVER" || upperSide == "UNDER") && fromText != "" && toLine != "" {
				movedDir := "down"
				expects := "expects lower"
				if movement.NumericDir == "up" {
					movedDir = "up"
					expects = "expects higher"
				}
				effect := "hurts"
				if movement.Direction == analyzer.MoveFavorable {
					effect = "helps"
				}
				return fmt.Sprintf(
					"You locked %s. Market moved %s to %s (%s), which %s your %s.",
					fromText, movedDir, toLine, expects, effect, titleSide(upperSide),
				)
			}
			if strings.EqualFold(strings.TrimSpace(market), "SPREAD") && fromText != "" && toText != "" {
				if movement.Direction == analyzer.MoveFavorable {
					return fmt.Sprintf(
						"You locked %s. Market moved to %s, so you got the better number.",
						fromText, toText,
					)
				}
				return fmt.Sprintf(
					"You locked %s. Market moved to %s, so your number got worse.",
					fromText, toText,
				)
			}
			if movement.Direction == analyzer.MoveFavorable {
				return "The market moved after you placed, so your number is in a better spot."
			}
			return "The market moved against your number after you placed."
		}
		if movement.Direction == analyzer.MoveFavorable {
			return "Market odds shortened after you placed, so your ticket is in a better spot."
		}
		return "Market odds lengthened after you placed, moving against your ticket."
	default:
		if movement.LineChanged {
			return "The line has moved since it first opened."
		}
		return "The price has moved since it first opened."
	}
}

func movementLineText(market string, line *float64) string {
	if line == nil {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(market), "SPREAD") ||
		strings.EqualFold(strings.TrimSpace(market), "MONEYLINE") {
		return signedLine(*line)
	}
	return formatFloat(*line)
}

func movementQuoteText(market, team, player, side string, line *float64) string {
	lineText := movementLineText(market, line)
	sideText := titleSide(side)
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "SPREAD":
		if team != "" && lineText != "" {
			return team + " " + lineText
		}
		if lineText != "" {
			return lineText
		}
		return team
	case "TOTAL":
		if sideText != "" && lineText != "" {
			return sideText + " " + lineText
		}
		if lineText != "" {
			return lineText
		}
		return sideText
	case "TEAM_TOTAL":
		parts := make([]string, 0, 3)
		if team != "" {
			parts = append(parts, team)
		}
		if sideText != "" {
			parts = append(parts, sideText)
		}
		if lineText != "" {
			parts = append(parts, lineText)
		}
		return strings.Join(parts, " ")
	case "ML", "MONEYLINE":
		if team != "" {
			return team + " ML"
		}
		return "Moneyline"
	case "ANYTIME_TD":
		if player != "" {
			return player
		}
		if team != "" {
			return team
		}
		return "Anytime TD"
	default:
		if sideText != "" && lineText != "" {
			return sideText + " " + lineText
		}
		if lineText != "" {
			return lineText
		}
		if team != "" {
			return team
		}
		if player != "" {
			return player
		}
		return sideText
	}
}
