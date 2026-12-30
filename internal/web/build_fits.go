package web

import (
	"fmt"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

const (
	maxAutoFinishLegs     = 6
	defaultAutoFinishLegs = 3
)

// BuildAutoFinishView is one optimizer-built Finish my slip suggestion for the featured shelf.
type BuildAutoFinishView struct {
	Label               string
	Grade               analyzer.ParlayGrade
	GradeLetter         string
	GradeClass          string
	CombinedOdds        string
	CombinedPriceChance PriceChanceView
	LegCount            int
	TotalLegs           int
	CanAddAll           bool
	NeedsSlots          bool
	SlipID              int64
	AddPostURL          string
	Legs                []BuildAutoFinishLegView
}

// BuildAutoFinishLegView is one suggested missing leg inside a Finish card.
type BuildAutoFinishLegView struct {
	GameID      string
	Market      string
	Team        string
	Side        string
	PlayerID    string
	PlayerName  string
	Line        string
	Odds        string
	OddsValue   int
	PriceChance PriceChanceView
	IsAlt       bool
	Selection   string
	Matchup     string
	BetHref     string
}

// BestFitCardView is one researched candidate leg mapped for the featured shelf.
type BestFitCardView struct {
	GameID          string
	MarketType      string
	Team            string
	Side            string
	PlayerName      string
	PlayerID        string
	Line            string
	OddsValue       int
	IsAlt           bool
	Selection       string
	Matchup         string
	KickoffISO      string
	KickoffFallback string
	PriceChance     PriceChanceView
	BetHref         string
	CanAdd          bool
}

func defaultTargetLegsForSlip(slipLegCount int) int {
	if slipLegCount <= 0 {
		return defaultAutoFinishLegs
	}
	target := max(slipLegCount+1, defaultAutoFinishLegs)
	if target > maxAutoFinishLegs {
		return maxAutoFinishLegs
	}
	return target
}

func buildAutoFinishView(
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	gamesByID map[string]db.Game,
	slipLegs []analyzer.Leg,
	activeSlip *slips.View,
	riskMode board.RiskMode,
	targetLegs int,
	returnURL string,
	slipID int64,
) *BuildAutoFinishView {
	if len(rows) == 0 || len(boardGames) == 0 || targetLegs <= len(slipLegs) {
		return nil
	}
	highlights := board.OptimizeParlays(rows, boardGames, board.OptimizeOptions{
		TargetLegs: targetLegs,
		MaxParlays: 1,
		RiskMode:   riskMode,
		SlipLegs:   slipLegs,
	})
	if len(highlights) == 0 || len(highlights[0].Legs) == 0 {
		return nil
	}
	hl := highlights[0]

	legs := make([]BuildAutoFinishLegView, 0, len(hl.Legs))
	for _, lh := range hl.Legs {
		row := lh.Row
		g := gamesByID[row.GameID]
		matchup := g.AwayTeam + " @ " + g.HomeTeam
		if matchup == " @ " {
			matchup = row.GameID
		}
		oddsText := "—"
		if row.Odds != 0 {
			oddsText = formatOdds(row.Odds)
		}
		priceChance := newPriceChanceView(row.Odds, lh.Report.Hit)
		priceChance.Class = "text-2xs font-semibold"
		sel := db.SelectionKey{
			GameID:     row.GameID,
			MarketType: row.Market,
			Team:       row.Team,
			PlayerName: row.PlayerName,
			PlayerID:   row.PlayerID,
			Side:       row.Side,
		}
		legs = append(legs, BuildAutoFinishLegView{
			GameID:      row.GameID,
			Market:      row.Market,
			Team:        row.Team,
			Side:        row.Side,
			PlayerID:    row.PlayerID,
			PlayerName:  row.PlayerName,
			Line:        researchLineText(row.Line),
			Odds:        oddsText,
			OddsValue:   row.Odds,
			PriceChance: priceChance,
			IsAlt:       row.IsAlt,
			Selection:   row.Text,
			Matchup:     matchup,
			BetHref:     betResearchHrefWithLine(sel, returnURL, slipID, row.Line, row.IsAlt),
		})
	}

	canAddAll := false
	needsSlots := false
	addPostURL := ""
	if activeSlip != nil && activeSlip.Slip.Status.IsEditable() && activeSlip.Next.Step == slips.StepPick {
		remaining := pickLegLimit(activeSlip.Slip) - len(activeSlip.Mine)
		if remaining >= len(legs) {
			canAddAll = true
			addPostURL = fmt.Sprintf("/slips/%d/legs/batch", activeSlip.Slip.ID)
		} else {
			needsSlots = true
		}
	}

	combinedText := ""
	if hl.CombinedOdds != 0 {
		combinedText = formatOdds(hl.CombinedOdds)
	}
	combinedChances := make([]analyzer.HitChance, 0, len(slipLegs)+len(hl.Legs))
	for _, leg := range slipLegs {
		if leg.Odds == 0 {
			continue
		}
		game, ok := boardGames[leg.GameID]
		combinedChances = append(
			combinedChances,
			analyzer.GradeLeg(leg, game, ok && leg.GameID != "").Hit,
		)
	}
	for _, lh := range hl.Legs {
		combinedChances = append(combinedChances, lh.Report.Hit)
	}
	combinedPriceChance := newPriceChanceView(hl.CombinedOdds, analyzer.CombineHitChances(combinedChances))
	combinedPriceChance.Class = "text-xs font-semibold"
	label := hl.Label
	if label == "" {
		label = fmt.Sprintf("%d-leg cross-game finish", targetLegs)
	}

	return &BuildAutoFinishView{
		Label:               label,
		Grade:               hl.Grade,
		GradeLetter:         hl.Grade.Letter,
		GradeClass:          gradeClass(hl.Grade.Letter),
		CombinedOdds:        combinedText,
		CombinedPriceChance: combinedPriceChance,
		LegCount:            len(legs),
		TotalLegs:           len(slipLegs) + len(legs),
		CanAddAll:           canAddAll,
		NeedsSlots:          needsSlots,
		SlipID:              slipID,
		AddPostURL:          addPostURL,
		Legs:                legs,
	}
}

func mapBestFitCard(
	c research.BestFitCard,
	gamesByID map[string]db.Game,
	returnURL string,
	slipID int64,
	canAdd bool,
) BestFitCardView {
	row := c.Row
	g := gamesByID[row.GameID]
	matchup := g.AwayTeam + " @ " + g.HomeTeam
	if matchup == " @ " {
		matchup = row.GameID
	}
	priceChance := newPriceChanceView(row.Odds, c.Report.Hit)
	priceChance.Class = "text-sm font-semibold"
	sel := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	return BestFitCardView{
		GameID:          row.GameID,
		MarketType:      row.Market,
		Side:            row.Side,
		Team:            row.Team,
		Line:            researchLineText(row.Line),
		Selection:       row.Text,
		PlayerName:      row.PlayerName,
		PlayerID:        row.PlayerID,
		Matchup:         matchup,
		KickoffISO:      kickoffISO(row.Kickoff),
		KickoffFallback: kickoffFallback(row.Kickoff),
		OddsValue:       row.Odds,
		PriceChance:     priceChance,
		IsAlt:           row.IsAlt,
		BetHref:         betResearchHrefWithLine(sel, returnURL, slipID, row.Line, row.IsAlt),
		CanAdd:          canAdd && row.Market != "" && row.Market != "OTHER",
	}
}
