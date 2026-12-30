package web

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

const (
	minAutoFinishLegs     = 2
	maxAutoFinishLegs     = 6
	defaultAutoFinishLegs = 3
)

// BestFitsView is the rendered Best Fits panel inside the Build shell: the
// Auto-Finish Slip strip, filter chips, and visual proof cards.
type BestFitsView struct {
	Filter         string
	FilterChips    []ResearchChip
	HasPositiveEV  bool
	RiskMode       string
	RiskChips      []ResearchChip
	TargetLegs     int
	TargetChips    []ResearchChip
	HideAutoFinish bool
	AutoFinish     *BuildAutoFinishView
	Cards          []BestFitCardView
	TotalCount     int
	EVCount        int
	StatsCount     int
	GameLinesCount int
	PropsCount     int
	HasMore        bool
	MoreHref       string
	MorePushURL    string
	RemainingCount int
	SlipID         int64
	CanAdd         bool
	AddPostURL     string
	NoGames        bool
	NoLines        bool
	AllStarted     bool
	NoPropsHint    bool
	ExploreHref    string
	ExplorePushURL string
	ReturnURL      string
}

// BuildAutoFinishView is the one-tap Auto-Finish Slip suggestion strip backed
// by board.OptimizeParlays.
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

// BuildAutoFinishLegView is one newly suggested leg inside Auto-Finish.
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

// BestFitCardView is one visual proof card in the Best Fits list.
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

// BestFitOppView renders actual vs. FFOpportunity expected micro-bars.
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

func parseBuildTargetLegs(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < minAutoFinishLegs || n > maxAutoFinishLegs {
		return 0
	}
	return n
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

func slipVisibleAnalyzerLegs(activeSlip *slips.View) []analyzer.Leg {
	if activeSlip == nil || len(activeSlip.Visible) == 0 {
		return nil
	}
	legs := make([]analyzer.Leg, 0, len(activeSlip.Visible))
	for _, leg := range activeSlip.Visible {
		legs = append(legs, analyzer.Leg{
			ID:         leg.ID,
			GameID:     db.StringValue(leg.GameID),
			Market:     leg.MarketType,
			Team:       db.StringValue(leg.Team),
			PlayerName: db.StringValue(leg.PlayerName),
			PlayerID:   db.StringValue(leg.PlayerID),
			Side:       db.StringValue(leg.Side),
			Line:       leg.Line,
			Odds:       leg.Odds,
		})
	}
	return legs
}

func buildBestFitsView(
	q researchQuery,
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	activeSlip *slips.View,
	now time.Time,
	noGames, noLines, allStarted, starterActive bool,
) *BestFitsView {
	filter := research.ParseBestFitsFilter(string(q.FitFilter))
	riskMode := board.ParseRiskMode(string(q.RiskMode))
	slipLegs := slipVisibleAnalyzerLegs(activeSlip)
	targetLegs := q.TargetLegs
	if targetLegs < minAutoFinishLegs || targetLegs > maxAutoFinishLegs {
		targetLegs = defaultTargetLegsForSlip(len(slipLegs))
	}
	limit := q.Limit
	if limit <= 0 {
		limit = research.DefaultBestFitsLimit
	}

	canAdd := false
	addPostURL := ""
	slipID := q.SlipID
	if activeSlip != nil && activeSlip.Slip.Status.IsEditable() {
		slipID = activeSlip.Slip.ID
		if activeSlip.Next.Step == slips.StepPick {
			canAdd = true
			addPostURL = fmt.Sprintf("/slips/%d/legs", activeSlip.Slip.ID)
		}
	}

	current := q
	current.View = BuildViewFits
	current.SlipID = slipID
	current.FitFilter = filter
	current.RiskMode = riskMode
	returnURL := researchPushURL(current)

	exploreQuery := current
	exploreQuery.View = BuildViewExplore
	exploreQuery.Limit = 0

	res := research.BuildBestFits(research.BestFitsInput{
		Rows:     rows,
		Games:    boardGames,
		Stats:    boardStats,
		SlipLegs: slipLegs,
		Filter:   filter,
		Limit:    limit,
		Now:      now,
	})

	gamesByID := make(map[string]db.Game, len(games))
	hasProps := false
	for _, g := range games {
		gamesByID[g.ID] = g
	}
	for _, row := range rows {
		if row.Category != board.CategoryLines {
			hasProps = true
			break
		}
	}

	cards := make([]BestFitCardView, 0, len(res.Cards))
	for _, c := range res.Cards {
		cards = append(cards, mapBestFitCard(c, gamesByID, returnURL, slipID, canAdd, addPostURL))
	}

	var targetChips []ResearchChip
	var autoFinish *BuildAutoFinishView
	if !starterActive {
		targetChips = buildAutoFinishTargetChips(current, targetLegs, len(slipLegs))
		autoFinish = buildAutoFinishView(
			rows, boardGames, gamesByID, slipLegs, activeSlip, riskMode, targetLegs, returnURL, slipID,
		)
	}
	view := &BestFitsView{
		Filter:         string(filter),
		FilterChips:    buildBestFitsFilterChips(current, res),
		HasPositiveEV:  res.HasPositiveEV,
		RiskMode:       string(riskMode),
		RiskChips:      buildAutoFinishRiskChips(current),
		TargetLegs:     targetLegs,
		TargetChips:    targetChips,
		HideAutoFinish: starterActive,
		AutoFinish:     autoFinish,
		Cards:          cards,
		TotalCount:     res.TotalCount,
		EVCount:        res.EVCount,
		StatsCount:     res.StatsCount,
		GameLinesCount: res.GameLinesCount,
		PropsCount:     res.PropsCount,
		HasMore:        res.HasMore,
		RemainingCount: res.RemainingCount,
		SlipID:         slipID,
		CanAdd:         canAdd,
		AddPostURL:     addPostURL,
		NoGames:        noGames,
		NoLines:        noLines,
		AllStarted:     allStarted,
		NoPropsHint:    len(rows) > 0 && !hasProps,
		ExploreHref:    researchExploreURL(exploreQuery),
		ExplorePushURL: researchPushURL(exploreQuery),
		ReturnURL:      returnURL,
	}
	// In research.go, queryFromExplore reads view.BestFits.TargetLegs; preserve
	// the user's explicit value only (0 means default).
	view.TargetLegs = q.TargetLegs
	if res.HasMore {
		next := current
		next.Limit = limit + research.DefaultBestFitsLimit
		view.MoreHref = researchExploreURL(next)
		view.MorePushURL = researchPushURL(next)
	}
	return view
}

// buildExploreStarterShelf builds Quick Picks for the Build screen when the
// active target slip is empty or a solo viewer has no slip yet. Constraints
// come from the target slip's scope, Co-Op open slots, Versus rules, and the
// viewer-visible legs (never opponent picks before reveal).
func (h *researchHandlers) buildExploreStarterShelf(
	ctx context.Context,
	week db.Week,
	activeSlip *slips.View,
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	homeBook string,
	now time.Time,
) *StarterShelfView {
	if h.deps.Board == nil {
		return nil
	}
	if activeSlip != nil {
		slip := activeSlip.Slip
		if !slip.Status.IsEditable() || len(activeSlip.Mine) > 0 || activeSlip.Next.Step != slips.StepPick {
			return nil
		}
		remaining := pickLegLimit(slip) - len(activeSlip.Mine)
		if remaining < 2 {
			return nil
		}
		scopedGames := activeSlip.Games
		if len(scopedGames) == 0 {
			scopedGames = games
		}
		scopedRows, scopedBoardGames := scopeStarterBoard(scopedGames, rows, boardGames)
		if len(scopedRows) == 0 || len(scopedBoardGames) == 0 {
			return nil
		}
		opts := starterOptionsForSlip(
			slip,
			remaining,
			analyzerLegsForSlip(activeSlip.Visible, nil),
			board.BoostGoal{},
		)
		bases := h.deps.Board.LoadStarterBases(board.StarterRequest{
			WeekID:   slip.WeekID,
			HomeBook: homeBook,
			Now:      now,
			Rows:     scopedRows,
			Games:    scopedBoardGames,
			Options:  opts,
		})
		if len(bases) == 0 {
			return nil
		}
		shelf := starterShelfView(bases, slip, scopedGames, homeBook, remaining, board.BoostGoal{})
		shelf.PostURL = fmt.Sprintf("/slips/%d/legs/batch", slip.ID)
		shelf.BoardURL = fmt.Sprintf("/slips/%d/pick", slip.ID)
		shelf.ActionLabel = "Add"
		if slip.Status == db.SlipDraft {
			shelf.PostURL = "/slips/draft/legs/batch"
		}
		shelf.From = "build"
		shelf.HxTarget = "#build-workbench"
		shelf.HxSwap = "none"
		return shelf
	}

	if h.deps.Store == nil || h.deps.GroupFrom == nil {
		return nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil
	}
	members, err := h.deps.Store.GroupMembers(ctx, group.ID)
	if err != nil || len(members) != 1 {
		return nil
	}
	if len(games) == 0 || len(rows) == 0 || len(boardGames) == 0 {
		return nil
	}
	bases := h.deps.Board.LoadStarterBases(board.StarterRequest{
		WeekID:   week.ID,
		HomeBook: homeBook,
		Now:      now,
		Rows:     rows,
		Games:    boardGames,
		Options: board.StarterBaseOptions{
			MaxBases:      4,
			MaxLegs:       slips.MaxDraftLegs,
			ExcludePicked: true,
		},
	})
	if len(bases) == 0 {
		return nil
	}
	shelf := starterShelfView(
		bases,
		db.Slip{WeekID: week.ID},
		games,
		homeBook,
		slips.MaxDraftLegs,
		board.BoostGoal{},
	)
	shelf.PostURL = "/slips/draft/legs/batch"
	shelf.BoardURL = ""
	shelf.ActionLabel = "Add"
	shelf.From = "build"
	shelf.HxTarget = "#build-workbench"
	shelf.HxSwap = "none"
	return shelf
}

// scopeStarterBoard narrows board rows and analyzed games to the target slip's
// game scope.
func scopeStarterBoard(
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
) ([]board.Row, map[string]analyzer.Game) {
	if len(games) == 0 {
		return nil, nil
	}
	allowed := make(map[string]bool, len(games))
	for _, game := range games {
		allowed[game.ID] = true
	}
	scopedRows := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if allowed[row.GameID] {
			scopedRows = append(scopedRows, row)
		}
	}
	scopedGames := make(map[string]analyzer.Game, len(games))
	for id, game := range boardGames {
		if allowed[id] {
			scopedGames[id] = game
		}
	}
	return scopedRows, scopedGames
}

func buildBestFitsFilterChips(q researchQuery, res research.BestFitsResult) []ResearchChip {
	specs := []struct {
		filter research.BestFitsFilter
		label  string
		count  int
	}{
		{filter: research.BestFitsFilterAll, label: "All", count: res.TotalCount},
		{filter: research.BestFitsFilterEV, label: "+EV Only", count: res.EVCount},
		{filter: research.BestFitsFilterStats, label: "Stats Edge", count: res.StatsCount},
		{filter: research.BestFitsFilterLines, label: "Game Lines", count: res.GameLinesCount},
		{filter: research.BestFitsFilterProps, label: "Props", count: res.PropsCount},
	}
	chips := make([]ResearchChip, 0, len(specs))
	for _, s := range specs {
		next := q
		next.FitFilter = s.filter
		next.Limit = 0
		chips = append(chips, researchChip(next, s.label, s.count, res.Filter == s.filter))
	}
	return chips
}

func buildAutoFinishRiskChips(q researchQuery) []ResearchChip {
	specs := []struct {
		mode  board.RiskMode
		label string
	}{
		{mode: board.RiskSafe, label: "Safe"},
		{mode: board.RiskBalanced, label: "Balanced"},
		{mode: board.RiskLongshot, label: "Longshot"},
	}
	chips := make([]ResearchChip, 0, len(specs))
	for _, s := range specs {
		next := q
		next.RiskMode = s.mode
		next.Limit = 0
		chips = append(chips, researchChip(next, s.label, 0, q.RiskMode == s.mode))
	}
	return chips
}

func buildAutoFinishTargetChips(q researchQuery, activeLegs, slipLegCount int) []ResearchChip {
	chips := make([]ResearchChip, 0, maxAutoFinishLegs-minAutoFinishLegs+1)
	for n := minAutoFinishLegs; n <= maxAutoFinishLegs; n++ {
		if slipLegCount >= n {
			continue
		}
		next := q
		next.TargetLegs = n
		next.Limit = 0
		chips = append(chips, researchChip(next, strconv.Itoa(n), 0, activeLegs == n))
	}
	return chips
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

// fitContextLine names the game a leg belongs to in the reader's terms: "at
// CAR" for an away team, "vs MIA" for a home team, and the whole matchup for a
// player prop.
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
