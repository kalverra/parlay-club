package web

import (
	"fmt"
	"strings"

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

// BestFitCardView is one researched candidate leg with its price-chance and stats proof.
type BestFitCardView struct {
	GameID          string
	Market          string
	MarketType      string
	Side            string
	Team            string
	Line            string
	Selection       string
	PlayerName      string
	PlayerID        string
	Position        string
	Matchup         string
	Context         string
	KickoffISO      string
	KickoffFallback string
	Odds            string
	OddsValue       int
	PriceChance     PriceChanceView
	IsAlt           bool
	Review          LegReviewView
	CrossGame       bool
	SameGame        bool
	BetHref         string
	AddHref         string
	AddPostURL      string
	CanAdd          bool
	ReturnURL       string
	Price           BestFitPriceView
	L5              *BestFitL5View
	Opportunity     *BestFitOppView
	Defense         *BestFitDefenseView
	Vacated         *research.VacatedUsageProof
	Impact          research.FitImpact
}

// BestFitPriceView renders the compact price spectrum bar and strict +EV flag.
type BestFitPriceView struct {
	HasSpectrum        bool
	OfferedOdds        string
	MedianOdds         string
	FairOdds           string
	OfferedPriceChance PriceChanceView
	MedianPriceChance  PriceChanceView
	FairPriceChance    PriceChanceView
	OfferedPct         int
	MedianPct          int
	FairPct            int
	HasHold            bool
	HoldText           string
	BookCount          int
	PositiveEV         bool
	EVText             string
	FairLabel          string
	LowVig             bool
	PriceLabel         string
}

// BestFitL5View renders the compact L5 mini-bar strip against a prop line.
type BestFitL5View struct {
	Bars      []research.L5Bar
	Median    string
	Line      string
	LinePct   int
	HitRate   string
	Favorable bool
}

// BestFitOppView renders actual vs. expected opportunity micro-bars.
type BestFitOppView struct {
	Label       string
	Unit        string
	Actual      string
	Expected    string
	Delta       string
	ActualPct   int
	ExpectedPct int
	CPOE        string
	WOPR        string
	Favorable   bool
	Summary     string
}

// BestFitDefenseView renders the opponent EPA rank micro-bar.
type BestFitDefenseView struct {
	Team   string
	Split  string
	Rank   int
	BarPct int
	Tone   string
	Label  string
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

func fitContextLine(g db.Game, team string) string {
	matchup := g.AwayTeam + " at " + g.HomeTeam
	if matchup == " at " {
		return ""
	}
	switch {
	case team != "" && strings.EqualFold(team, g.AwayTeam):
		return "at " + g.HomeTeam
	case team != "" && strings.EqualFold(team, g.HomeTeam):
		return "vs " + g.AwayTeam
	default:
		return matchup
	}
}

func mapBestFitCard(
	c research.BestFitCard,
	gamesByID map[string]db.Game,
	returnURL string,
	slipID int64,
	canAdd bool,
	addPostURL string,
) BestFitCardView {
	row := c.Row
	g := gamesByID[row.GameID]
	matchup := g.AwayTeam + " @ " + g.HomeTeam
	if matchup == " @ " {
		matchup = row.GameID
	}
	oddsText := "—"
	if row.Odds != 0 {
		oddsText = formatOdds(row.Odds)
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
	lineText := researchLineText(row.Line)

	card := BestFitCardView{
		GameID:          row.GameID,
		Market:          researchMarketLabel(row.Market),
		MarketType:      row.Market,
		Side:            row.Side,
		Team:            row.Team,
		Line:            lineText,
		Selection:       row.Text,
		PlayerName:      row.PlayerName,
		PlayerID:        row.PlayerID,
		Position:        row.Position,
		Matchup:         matchup,
		Context:         fitContextLine(g, row.Team),
		KickoffISO:      kickoffISO(row.Kickoff),
		KickoffFallback: kickoffFallback(row.Kickoff),
		Odds:            oddsText,
		OddsValue:       row.Odds,
		PriceChance:     priceChance,
		IsAlt:           row.IsAlt,
		Review:          legReviewView(c.Report),
		CrossGame:       c.CrossGame,
		SameGame:        c.SameGame,
		BetHref:         betResearchHrefWithLine(sel, returnURL, slipID, row.Line, row.IsAlt),
		AddHref:         betAddSheetHref(sel, lineText, row.Odds, returnURL, row.IsAlt),
		AddPostURL:      addPostURL,
		CanAdd:          canAdd && row.Market != "" && row.Market != "OTHER",
		ReturnURL:       returnURL,
		Price:           mapBestFitPrice(c.Price, c.Report.Hit),
		Vacated:         c.Vacated,
		Impact:          c.Impact,
	}
	if c.L5 != nil {
		card.L5 = &BestFitL5View{
			Bars:      c.L5.Bars,
			Median:    formatNumber(c.L5.Median),
			Line:      formatNumber(c.L5.Line),
			LinePct:   c.L5.LinePct,
			HitRate:   c.L5.HitRate,
			Favorable: c.L5.Favorable,
		}
	}
	if c.Opportunity != nil {
		opp := &BestFitOppView{
			Label:       c.Opportunity.Label,
			Unit:        c.Opportunity.Unit,
			Actual:      fmt.Sprintf("%.1f", c.Opportunity.Actual),
			Expected:    fmt.Sprintf("%.1f", c.Opportunity.Expected),
			Delta:       fmt.Sprintf("%+.1f", c.Opportunity.Delta),
			ActualPct:   c.Opportunity.ActualPct,
			ExpectedPct: c.Opportunity.ExpectedPct,
			Favorable:   c.Opportunity.Favorable,
			Summary:     c.Opportunity.Summary,
		}
		if c.Opportunity.CPOE != nil {
			opp.CPOE = fmt.Sprintf("%+.1f%%", *c.Opportunity.CPOE)
		}
		if c.Opportunity.WOPR != nil {
			opp.WOPR = fmt.Sprintf("%.2f", *c.Opportunity.WOPR)
		}
		card.Opportunity = opp
	}
	if c.Defense != nil {
		card.Defense = &BestFitDefenseView{
			Team:   c.Defense.Team,
			Split:  c.Defense.Split,
			Rank:   c.Defense.Rank,
			BarPct: c.Defense.BarPct,
			Tone:   c.Defense.Tone,
			Label:  c.Defense.Label,
		}
	}
	return card
}

func mapBestFitPrice(p research.PriceSpectrum, hit analyzer.HitChance) BestFitPriceView {
	v := BestFitPriceView{
		HasSpectrum: p.HasSpectrum,
		OfferedPct:  p.OfferedPct,
		MedianPct:   p.MedianPct,
		FairPct:     p.FairPct,
		HasHold:     p.HasHold,
		BookCount:   p.BookCount,
		PositiveEV:  p.PositiveEV,
		FairLabel:   p.FairLabel,
		LowVig:      p.LowVig,
		PriceLabel:  p.PriceLabel,
	}
	if p.OfferedOdds != 0 {
		v.OfferedOdds = formatOdds(p.OfferedOdds)
		v.OfferedPriceChance = newPriceChanceView(p.OfferedOdds, hit)
		v.OfferedPriceChance.PriceClass = "font-semibold text-ink"
		v.OfferedPriceChance.Class = "text-2xs"
	}
	if p.MedianOdds != 0 {
		v.MedianOdds = formatOdds(p.MedianOdds)
		v.MedianPriceChance = newPriceChanceView(p.MedianOdds, analyzer.HitChanceFromPrice(p.MedianOdds))
		v.MedianPriceChance.PriceClass = "font-semibold text-ink"
		v.MedianPriceChance.Class = "text-2xs"
	}
	if p.FairOdds != 0 {
		v.FairOdds = formatOdds(p.FairOdds)
		v.FairPriceChance = newPriceChanceView(p.FairOdds, analyzer.HitChanceFromPrice(p.FairOdds))
		v.FairPriceChance.PriceClass = "font-semibold text-ink"
		v.FairPriceChance.Class = "text-2xs"
	}
	if p.HasHold {
		v.HoldText = fmt.Sprintf("%.1f%%", p.HoldPct)
	}
	if p.PositiveEV {
		v.EVText = fmt.Sprintf("+%.1f%% EV", p.EVPct)
	}
	return v
}
