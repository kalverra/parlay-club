package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
)

// LineMovementView is the one shared movement display model. Every before and
// after price is paired with its Hit chance through PriceChanceView so the
// template never prints a raw price.
type LineMovementView struct {
	Perspective     string
	Direction       string
	NumericDir      string
	Moved           bool
	LineChanged     bool
	PriceOnly       bool
	Pill            string
	PillClass       string
	FromLabel       string
	ToLabel         string
	FromText        string
	ToText          string
	Caption         string
	FromPriceChance PriceChanceView
	ToPriceChance   PriceChanceView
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

// marketLineHeaderMovement builds the neutral line shift shown once on a
// paired Over/Under line header instead of duplicating it on both sides.
func marketLineHeaderMovement(options []board.Row) *LineMovementView {
	for _, row := range options {
		if row.IsAlt || row.OpeningPrice == 0 || row.Odds == 0 {
			continue
		}
		from := analyzer.QuotePointFromPrice(row.OpeningLine, row.OpeningPrice)
		to := analyzer.QuotePointFromPrice(row.Line, row.Odds)
		movement := analyzer.EvaluateMovement(
			row.Market, "", false, analyzer.MovePerspectiveMarket, from, to,
		)
		if !movement.Moved || !movement.LineChanged {
			continue
		}
		return newLineMovementView(movement, row.Market, "", "", "")
	}
	return nil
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
	if !movement.Moved {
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
		FromText:        movementQuoteText(market, team, player, side, movement.From.Line),
		ToText:          movementQuoteText(market, team, player, side, movement.To.Line),
		Caption:         movementCaption(movement),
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
		return "border-line-strong bg-surface-2 text-ink-muted"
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

func movementCaption(movement analyzer.LineMovement) string {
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
		if movement.Direction == analyzer.MoveFavorable {
			if movement.LineChanged {
				return "The market moved after you placed, so your number is in a better spot."
			}
			return "The market moved after you placed, leaving your price in a better spot."
		}
		if movement.LineChanged {
			return "The market moved past your ticket after you placed."
		}
		return "The price moved against your placed ticket."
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
