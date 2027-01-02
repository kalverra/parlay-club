package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

const (
	featuredShelfQuickPicks = "quick_picks"
	featuredShelfWeekFits   = "week_best_fits"
	featuredShelfGameFits   = "game_best_fits"
	featuredShelfSGPTaxNote = "Books trim correlated same-game payouts"
	featuredQuickPickLimit  = 4
	featuredWeekFitsLimit   = 6
	featuredGameFitsLimit   = 4
)

// FeaturedShelfView is one compact, horizontally scrollable featured carousel:
// Quick Picks on an empty slip, or Best fits for this slip / Best fits in this
// game once the viewer has legs.
type FeaturedShelfView struct {
	Kind        string
	From        string
	Title       string
	RiskChips   []FeaturedChoiceView
	QuickPicks  []FeaturedQuickPickView
	Finish      *FeaturedFinishView
	BestFits    []FeaturedFitCardView
	Stack       *FeaturedStackCardView
	EmptyNote   string
	ItemCount   int
	BatchURL    string
	AddLegURL   string
	Include     string
	HxTarget    string
	HxSwap      string
	OOBState    bool
	StateFields []PickHiddenField
}

// FeaturedChoiceView is one inline shelf toggle chip such as Safe/Balanced/Longshot.
type FeaturedChoiceView struct {
	Value  string
	Label  string
	Href   string
	Active bool
}

// FeaturedLegLineView is one compact leg row inside a card with its price-chance pair.
type FeaturedLegLineView struct {
	GameID     string
	Market     string
	Team       string
	PlayerName string
	PlayerID   string
	Side       string
	Line       string
	OddsValue  int
	IsAlt      bool
	Text       string
	Matchup    string
	TeamLogo   string
	// Visual is the leg's identity picture.
	Visual      LegVisual
	PriceChance PriceChanceView
}

// FeaturedQuickPickView is one named Quick Pick card with its book's cut,
// price-chance pair, profit preview, compact legs, and one + Add batch form.
type FeaturedQuickPickView struct {
	Style               string
	Name                string
	Tagline             string
	Cut                 BookCutView
	CombinedPriceChance PriceChanceView
	ProfitPreview       string
	SGPNote             string
	Legs                []FeaturedLegLineView
	LegCount            int
	CanAdd              bool
}

// FeaturedFinishView is the inline Finish my slip card: one compact style
// toggle, suggested missing legs, book's cut and price-chance, and one + Add.
type FeaturedFinishView struct {
	Label               string
	Cut                 BookCutView
	CombinedPriceChance PriceChanceView
	ProfitPreview       string
	Legs                []FeaturedLegLineView
	LegCount            int
	TotalLegs           int
	CanAdd              bool
	NeedsSlots          bool
}

// FeaturedFitCardView is one single-leg Best Fit card with a plain-language fit
// reason, Why? research link, and one + Add form.
type FeaturedFitCardView struct {
	GameID          string
	MarketType      string
	Team            string
	Side            string
	PlayerName      string
	PlayerID        string
	Line            string
	OddsValue       int
	IsAlt           bool
	Tag             string
	TagSlug         string
	TagClass        string
	Selection       string
	Matchup         string
	KickoffISO      string
	KickoffFallback string
	FitReason       string
	PriceChance     PriceChanceView
	Review          LegReviewView
	PreviewHref     string
	BetHref         string
	CanAdd          bool
}

// FeaturedStackCardView is at most one SGP-tax-labeled same-game stack card.
type FeaturedStackCardView struct {
	Name                string
	Tagline             string
	Cut                 BookCutView
	CombinedPriceChance PriceChanceView
	ProfitPreview       string
	SGPNote             string
	Legs                []FeaturedLegLineView
	LegCount            int
	CanAdd              bool
}

// featuredShelfInput carries the already-loaded cached week data one shelf needs.
type featuredShelfInput struct {
	Slip           db.Slip
	View           *slips.View
	Games          []db.Game
	Rows           []board.Row
	BoardGames     map[string]analyzer.Game
	BoardStats     map[string]analyzer.PlayerStats
	HomeBook       string
	Now            time.Time
	RemainingSlots int
	RiskMode       board.RiskMode
	Boost          board.BoostGoal
	GameID         string
	State          pickState
}

type featuredStarterLoader interface {
	LoadStarterBases(req board.StarterRequest) []board.StarterBase
}

// pickFeaturedShelf returns the featured shelf partial for a style toggle or
// an HTMX shelf refresh. It reads cached rows only and never kicks a paid sync.
func (h *pickHandlers) pickFeaturedShelf(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	shelf, err := h.featuredShelfData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if shelf != nil {
		shelf.OOBState = true
		shelf.StateFields = state.HiddenFields()
	}
	h.renderPartialCtx(r.Context(), w, "featured-shelf", shelf)
}

func (h *pickHandlers) featuredShelfData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (*FeaturedShelfView, error) {
	if !slip.Status.IsEditable() {
		return &FeaturedShelfView{}, nil
	}
	user, homeBook, q := h.pickViewer(ctx, state.Query)
	state.Query = q
	now := q.Now
	dbStart := time.Now()
	view, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	if err != nil {
		return nil, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(view.Games))
	if err != nil {
		return nil, err
	}
	AddDBTiming(ctx, time.Since(dbStart))

	boardStart := time.Now()
	loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:      slip.WeekID,
		AllGames:    view.WeekGames,
		Games:       view.Games,
		Roster:      roster,
		HomeBook:    homeBook,
		Mine:        view.Mine,
		Now:         now,
		WithSignals: true,
	})
	if err != nil {
		return nil, err
	}
	AddBoardTiming(ctx, time.Since(boardStart))

	remainingSlots := max(pickLegLimit(slip)-len(view.Mine), 0)
	input := featuredShelfInput{
		Slip:           slip,
		View:           &view,
		Games:          view.Games,
		Rows:           loaded.Rows,
		BoardGames:     loaded.Games,
		BoardStats:     loaded.Stats,
		HomeBook:       homeBook,
		Now:            now,
		RemainingSlots: remainingSlots,
		RiskMode:       state.riskMode(),
		Boost:          state.Boost,
		GameID:         state.GameID,
		State:          state,
	}
	loader := h.featuredStarterLoader()
	if state.GameID != "" {
		return buildFeaturedGameShelf(input, loader), nil
	}
	return buildFeaturedWeekShelf(input, loader), nil
}

// featuredStarterLoader exposes the board loader's cached Quick Picks builder
// to the featured shelf without requiring one in tests that skip the board.
func (h *pickHandlers) featuredStarterLoader() featuredStarterLoader {
	if h.deps.Board == nil {
		return nil
	}
	return h.deps.Board
}

func buildFeaturedWeekShelf(input featuredShelfInput, loader featuredStarterLoader) *FeaturedShelfView {
	if !input.Slip.Status.IsEditable() || input.RemainingSlots <= 0 {
		return nil
	}
	risk := input.RiskMode
	shelf := newFeaturedShelfView(input.Slip.ID, "", risk, input.State)
	shelf.From = pickShelfReturnURL(input, input.GameID)
	hasLegs := input.View != nil && len(input.View.Mine) > 0
	if !hasLegs && input.RemainingSlots >= 2 {
		opts := starterOptionsForSlip(input.Slip, input.RemainingSlots, featuredSlipLegs(input.View), input.Boost)
		opts.MaxBases = featuredQuickPickLimit
		bases := loadFeaturedStarterBases(loader, board.StarterRequest{
			WeekID:   input.Slip.WeekID,
			HomeBook: input.HomeBook,
			Now:      input.Now,
			Rows:     input.Rows,
			Games:    input.BoardGames,
			Options:  opts,
		})
		cards := featuredQuickPickViews(bases, input.Games, input.RemainingSlots)
		if len(cards) == 0 {
			if input.Boost.Active() {
				shelf.Kind = featuredShelfQuickPicks
				shelf.Title = "Quick Picks this week"
				shelf.EmptyNote = fmt.Sprintf(
					"No Quick Picks match %s right now — check Signals or pick legs below.",
					formatBoostGoalSummary(input.Boost),
				)
				return shelf
			}
			return nil
		}
		shelf.Kind = featuredShelfQuickPicks
		shelf.Title = "Quick Picks this week"
		shelf.QuickPicks = cards
		return shelf
	}

	shelf.Kind = featuredShelfWeekFits
	shelf.Title = "Best fits for this slip"
	if input.RemainingSlots >= 2 {
		shelf.Finish = featuredFinishCard(input, risk)
	}
	shelf.BestFits = featuredBestFits(input, featuredWeekFitsLimit, true)
	if shelf.Finish == nil && len(shelf.BestFits) == 0 {
		return nil
	}
	return shelf
}

func buildFeaturedGameShelf(input featuredShelfInput, loader featuredStarterLoader) *FeaturedShelfView {
	if !input.Slip.Status.IsEditable() || input.RemainingSlots <= 0 || input.GameID == "" {
		return nil
	}
	risk := input.RiskMode
	scoped := input
	scoped.Rows = starterRowsForGame(input.Rows, input.GameID)
	if len(scoped.Rows) == 0 {
		return nil
	}
	shelf := newFeaturedShelfView(input.Slip.ID, input.GameID, risk, input.State)
	shelf.From = pickShelfReturnURL(input, input.GameID)
	shelf.Kind = featuredShelfGameFits
	shelf.Title = "Best fits in this game"
	shelf.BestFits = featuredBestFits(scoped, featuredGameFitsLimit, false)
	if input.RemainingSlots >= 2 {
		shelf.Stack = featuredGameStackCard(scoped, loader)
	}
	if len(shelf.BestFits) == 0 && shelf.Stack == nil {
		return nil
	}
	shelf.ItemCount = len(shelf.BestFits)
	if shelf.Stack != nil {
		shelf.ItemCount++
	}
	return shelf
}

func newFeaturedShelfView(slipID int64, gameID string, risk board.RiskMode, state pickState) *FeaturedShelfView {
	return &FeaturedShelfView{
		RiskChips: featuredRiskChips(slipID, gameID, risk, state),
		BatchURL:  fmt.Sprintf("/slips/%d/legs/batch", slipID),
		AddLegURL: fmt.Sprintf("/slips/%d/legs", slipID),
		Include:   "#pick-state",
		HxTarget:  "#pick-body",
		HxSwap:    "outerHTML",
	}
}

func featuredRiskChips(slipID int64, gameID string, active board.RiskMode, state pickState) []FeaturedChoiceView {
	modes := []struct {
		mode  board.RiskMode
		label string
	}{
		{board.RiskSafe, "Safe"},
		{board.RiskBalanced, "Balanced"},
		{board.RiskLongshot, "Longshot"},
	}
	chips := make([]FeaturedChoiceView, 0, len(modes))
	for _, m := range modes {
		values := state.values()
		values.Set("risk", string(m.mode))
		if gameID != "" {
			values.Set("game", gameID)
		} else {
			values.Del("game")
		}
		chips = append(chips, FeaturedChoiceView{
			Value:  string(m.mode),
			Label:  m.label,
			Href:   fmt.Sprintf("/slips/%d/pick/shelf?%s", slipID, values.Encode()),
			Active: m.mode == active,
		})
	}
	return chips
}

func featuredSlipLegs(view *slips.View) []analyzer.Leg {
	if view == nil {
		return nil
	}
	return analyzerLegsForSlip(view.Visible, nil)
}

func loadFeaturedStarterBases(loader featuredStarterLoader, req board.StarterRequest) []board.StarterBase {
	if loader == nil {
		return board.BuildStarterBases(req.Rows, req.Games, req.Options)
	}
	return loader.LoadStarterBases(req)
}

func featuredQuickPickViews(
	bases []board.StarterBase,
	games []db.Game,
	remainingSlots int,
) []FeaturedQuickPickView {
	matchups := featuredMatchups(games)
	logos := featuredTeamLogos(games)
	views := make([]FeaturedQuickPickView, 0, len(bases))
	for _, base := range bases {
		legs := featuredLegsFromHighlights(base.Legs, matchups, logos, gameCardsByID(games))
		if len(legs) == 0 {
			continue
		}
		// Compute displayed combined odds, hit chance, profit preview, and SGP
		// warning strictly from the legs shown on the card so friends' existing
		// slip legs never inflate the card's numbers or trigger a bogus SGP note.
		parlayLegs := make([]parlay.Leg, 0, len(base.Legs))
		chances := make([]analyzer.HitChance, 0, len(base.Legs))
		seenGames := make(map[string]bool, len(base.Legs))
		sharesGame := false
		for _, leg := range base.Legs {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Row.Odds),
				Result:  parlay.Pending,
			})
			chances = append(chances, leg.Report.Hit)
			if leg.Row.GameID != "" {
				if seenGames[leg.Row.GameID] {
					sharesGame = true
				}
				seenGames[leg.Row.GameID] = true
			}
		}
		combinedDec := parlay.CombinedOdds(parlayLegs)
		combinedOdds := parlay.DecimalToAmerican(combinedDec)
		combinedChance := analyzer.CombineHitChances(chances)
		if combinedChance.Percent == "" {
			combinedChance = analyzer.HitChanceFromPrice(combinedOdds)
		}
		sgpNote := ""
		if sharesGame {
			sgpNote = featuredShelfSGPTaxNote
		}
		name := base.Name
		if name == "" {
			name = board.StarterBaseName(base.Style)
		}
		views = append(views, FeaturedQuickPickView{
			Style:               string(base.Style),
			Name:                name,
			Tagline:             base.Tagline,
			Cut:                 bookCutView(base.Cut),
			CombinedPriceChance: featuredPriceChanceWithPill(combinedOdds, combinedChance),
			ProfitPreview:       parlay.FormatProfitPreview(parlay.DefaultPreviewStake, combinedDec),
			SGPNote:             sgpNote,
			Legs:                legs,
			LegCount:            len(legs),
			CanAdd:              remainingSlots >= len(legs),
		})
	}
	return views
}

func featuredPriceChanceWithPill(odds int, hit analyzer.HitChance) PriceChanceView {
	pc := newPriceChanceView(odds, hit)
	if pc.Chance != "" && hit.Band > 0 {
		pc.ChanceClass = fmt.Sprintf("ui-badge ui-badge--pill chance-%d", hit.Band)
	}
	return pc
}

func parseFeaturedOdds(price string) int {
	trimmed := strings.TrimSpace(strings.ReplaceAll(price, "−", "-"))
	if trimmed == "" || trimmed == "—" {
		return 0
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0
	}
	return val
}

func featuredLegsFromHighlights(
	highlights []board.LegHighlight,
	matchups map[string]string,
	logos map[string]string,
	games map[string]board.GameCard,
) []FeaturedLegLineView {
	legs := make([]FeaturedLegLineView, 0, len(highlights))
	for _, leg := range highlights {
		line := ""
		if leg.Row.Line != nil {
			line = formatFloat(*leg.Row.Line)
		}
		matchup := matchups[leg.Row.GameID]
		if matchup == "" {
			matchup = leg.Row.GameID
		}
		legs = append(legs, FeaturedLegLineView{
			GameID:      leg.Row.GameID,
			Market:      leg.Row.Market,
			Team:        leg.Row.Team,
			PlayerName:  leg.Row.PlayerName,
			PlayerID:    leg.Row.PlayerID,
			Side:        leg.Row.Side,
			Line:        line,
			OddsValue:   leg.Row.Odds,
			IsAlt:       leg.Row.IsAlt,
			Text:        leg.Row.Text,
			Matchup:     matchup,
			TeamLogo:    logos[leg.Row.Team],
			Visual:      rowVisual(leg.Row, games[leg.Row.GameID]),
			PriceChance: featuredPriceChanceWithPill(leg.Row.Odds, leg.Report.Hit),
		})
	}
	return legs
}

func featuredTeamLogos(games []db.Game) map[string]string {
	logos := make(map[string]string, len(games)*2)
	for _, game := range games {
		if game.AwayTeam != "" && logos[game.AwayTeam] == "" {
			if url := db.StringValue(game.AwayLogo); url != "" {
				logos[game.AwayTeam] = url
			}
		}
		if game.HomeTeam != "" && logos[game.HomeTeam] == "" {
			if url := db.StringValue(game.HomeLogo); url != "" {
				logos[game.HomeTeam] = url
			}
		}
	}
	return logos
}

func featuredMatchups(games []db.Game) map[string]string {
	matchups := make(map[string]string, len(games))
	for _, game := range games {
		matchup := game.AwayTeam + " @ " + game.HomeTeam
		if matchup == " @ " {
			matchup = game.ID
		}
		matchups[game.ID] = matchup
	}
	return matchups
}

func featuredFinishCard(input featuredShelfInput, risk board.RiskMode) *FeaturedFinishView {
	slipLegs := featuredSlipLegs(input.View)
	if len(slipLegs) == 0 || len(input.Rows) == 0 || len(input.BoardGames) == 0 {
		return nil
	}
	gamesByID := make(map[string]db.Game, len(input.Games))
	for _, game := range input.Games {
		gamesByID[game.ID] = game
	}
	targetLegs := defaultTargetLegsForSlip(len(slipLegs))
	auto := buildAutoFinishView(
		input.Rows,
		input.BoardGames,
		gamesByID,
		slipLegs,
		input.Slip.Status.IsEditable(),
		input.RemainingSlots,
		risk,
		targetLegs,
	)
	if auto == nil || len(auto.Legs) == 0 {
		return nil
	}
	logos := featuredTeamLogos(input.Games)
	gameCards := gameCardsByID(input.Games)
	legs := make([]FeaturedLegLineView, 0, len(auto.Legs))
	for _, leg := range auto.Legs {
		legs = append(legs, FeaturedLegLineView{
			GameID:     leg.GameID,
			Market:     leg.Market,
			Team:       leg.Team,
			PlayerName: leg.PlayerName,
			PlayerID:   leg.PlayerID,
			Side:       leg.Side,
			Line:       leg.Line,
			OddsValue:  leg.OddsValue,
			IsAlt:      leg.IsAlt,
			Text:       leg.Selection,
			Matchup:    leg.Matchup,
			TeamLogo:   logos[leg.Team],
			Visual: featuredLegVisual(
				leg.PlayerName, "", "", leg.Team, gameCards[leg.GameID],
			),
			PriceChance: leg.PriceChance,
		})
	}
	combinedPriceChance := auto.CombinedPriceChance
	if odds := parseFeaturedOdds(combinedPriceChance.Price); odds != 0 {
		if combinedPriceChance.Chance != "" && combinedPriceChance.ChanceClass == "" {
			if band := analyzer.HitChanceFromPrice(odds).Band; band > 0 {
				combinedPriceChance.ChanceClass = fmt.Sprintf("ui-badge ui-badge--pill chance-%d", band)
			}
		}
	}
	profitPreview := ""
	if odds := parseFeaturedOdds(combinedPriceChance.Price); odds != 0 {
		profitPreview = parlay.FormatProfitPreview(parlay.DefaultPreviewStake, parlay.AmericanToDecimal(odds))
	}
	return &FeaturedFinishView{
		Label:               auto.Label,
		Cut:                 bookCutView(auto.Cut),
		CombinedPriceChance: combinedPriceChance,
		ProfitPreview:       profitPreview,
		Legs:                legs,
		LegCount:            auto.LegCount,
		TotalLegs:           auto.TotalLegs,
		CanAdd:              auto.CanAddAll,
		NeedsSlots:          auto.NeedsSlots,
	}
}

func featuredBestFits(input featuredShelfInput, limit int, crossGameOnly bool) []FeaturedFitCardView {
	if len(input.Rows) == 0 || len(input.BoardGames) == 0 || limit <= 0 {
		return nil
	}
	slipLegs := featuredSlipLegs(input.View)
	requestLimit := max(limit*2, limit)
	result := research.BuildBestFits(research.BestFitsInput{
		Rows:     input.Rows,
		Games:    input.BoardGames,
		Stats:    input.BoardStats,
		SlipLegs: slipLegs,
		Filter:   research.BestFitsFilterAll,
		Limit:    requestLimit,
		Now:      input.Now,
	})
	cards := result.Cards
	if crossGameOnly {
		cross := make([]research.BestFitCard, 0, len(cards))
		for _, card := range cards {
			if card.CrossGame {
				cross = append(cross, card)
			}
		}
		if len(cross) > 0 {
			cards = cross
		}
	}
	if len(cards) > limit {
		cards = cards[:limit]
	}
	return featuredFitCardViews(cards, input)
}

func featuredFitCardViews(cards []research.BestFitCard, input featuredShelfInput) []FeaturedFitCardView {
	gamesByID := make(map[string]db.Game, len(input.Games))
	for _, game := range input.Games {
		gamesByID[game.ID] = game
	}
	returnURL := pickShelfReturnURL(input, input.GameID)
	canAdd := input.Slip.Status.IsEditable() && input.RemainingSlots > 0
	views := make([]FeaturedFitCardView, 0, len(cards))
	for _, card := range cards {
		mapped := mapBestFitCard(card, gamesByID, returnURL, input.Slip.ID, canAdd)
		tag, slug, class := featuredFitTag(card)
		reason := card.Impact.Text
		if reason == "" {
			reason = board.ValueReason(card.Report.Value)
		}
		selection := betRowSelection(card.Row)
		previewHref := betPreviewHrefWithLine(selection, returnURL, input.Slip.ID, card.Row.Line, card.Row.IsAlt)
		views = append(views, FeaturedFitCardView{
			GameID:          mapped.GameID,
			MarketType:      mapped.MarketType,
			Team:            mapped.Team,
			Side:            mapped.Side,
			PlayerName:      mapped.PlayerName,
			PlayerID:        mapped.PlayerID,
			Line:            mapped.Line,
			OddsValue:       mapped.OddsValue,
			IsAlt:           mapped.IsAlt,
			Tag:             tag,
			TagSlug:         slug,
			TagClass:        class,
			Selection:       mapped.Selection,
			Matchup:         mapped.Matchup,
			KickoffISO:      mapped.KickoffISO,
			KickoffFallback: mapped.KickoffFallback,
			FitReason:       reason,
			PriceChance:     mapped.PriceChance,
			Review:          mapped.Review,
			PreviewHref:     previewHref,
			BetHref:         mapped.BetHref,
			CanAdd:          mapped.CanAdd,
		})
	}
	return views
}

func featuredFitTag(card research.BestFitCard) (string, string, string) {
	switch {
	case card.Price.PositiveEV:
		return "+EV", "ev", "border-grade-clean bg-grade-clean-soft text-grade-clean-ink"
	case card.Price.LowVig:
		return "Low vig", "vig", "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	case card.Report.Value.Tag == analyzer.PriceTagGood:
		return "Good Price", "good-price", "border-grade-clean bg-grade-clean-soft text-grade-clean-ink"
	case card.HasStatsProof:
		return "Promising Pick", "promising-picks", "border-accent bg-accent-soft text-surface-ink"
	default:
		return "", "", ""
	}
}

func featuredGameStackCard(input featuredShelfInput, loader featuredStarterLoader) *FeaturedStackCardView {
	if len(input.Rows) == 0 || len(input.BoardGames) == 0 || input.GameID == "" {
		return nil
	}
	opts := starterOptionsForSlip(input.Slip, input.RemainingSlots, featuredSlipLegs(input.View), input.Boost)
	opts.MaxBases = 2
	opts.SameGameOnly = true
	opts.LockedGameID = input.GameID
	bases := loadFeaturedStarterBases(loader, board.StarterRequest{
		WeekID:   input.Slip.WeekID,
		HomeBook: input.HomeBook,
		Now:      input.Now,
		Rows:     input.Rows,
		Games:    input.BoardGames,
		Options:  opts,
	})
	for _, base := range bases {
		if base.Style != board.StyleGameScriptStack {
			continue
		}
		matchups := featuredMatchups(input.Games)
		legs := featuredLegsFromHighlights(
			base.Legs, matchups, featuredTeamLogos(input.Games), gameCardsByID(input.Games),
		)
		if len(legs) < 2 {
			continue
		}
		parlayLegs := make([]parlay.Leg, 0, len(base.Legs))
		chances := make([]analyzer.HitChance, 0, len(base.Legs))
		for _, leg := range base.Legs {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Row.Odds),
				Result:  parlay.Pending,
			})
			chances = append(chances, leg.Report.Hit)
		}
		combinedDec := parlay.CombinedOdds(parlayLegs)
		combinedOdds := parlay.DecimalToAmerican(combinedDec)
		combinedChance := analyzer.CombineHitChances(chances)
		if combinedChance.Percent == "" {
			combinedChance = analyzer.HitChanceFromPrice(combinedOdds)
		}
		return &FeaturedStackCardView{
			Name:                base.Name,
			Tagline:             base.Tagline,
			Cut:                 bookCutView(base.Cut),
			CombinedPriceChance: featuredPriceChanceWithPill(combinedOdds, combinedChance),
			ProfitPreview:       parlay.FormatProfitPreview(parlay.DefaultPreviewStake, combinedDec),
			SGPNote:             featuredShelfSGPTaxNote,
			Legs:                legs,
			LegCount:            len(legs),
			CanAdd:              input.RemainingSlots >= len(legs),
		}
	}
	return nil
}

// pickShelfReturnURL is the full-page path a shelf research link returns to,
// preserving Build mode and the focused game.
func pickShelfReturnURL(input featuredShelfInput, gameID string) string {
	state := input.State
	state.GameID = gameID
	return state.PageURL(input.Slip.ID)
}
