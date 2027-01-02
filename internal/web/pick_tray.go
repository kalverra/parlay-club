package web

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// PickDockView is the viewer's own picks: the fixed dock's count and combined
// price, and the tray sheet's legs, warnings, and one next step.
type PickDockView struct {
	SlipID                int64
	OOB                   bool
	IsDraft               bool
	DefaultSlipName       string
	DraftName             string
	DraftError            string
	Picked                int
	Limit                 int
	Signature             string
	PreviewStake          float64
	PreviewStakeLabel     string
	BoostGoal             board.BoostGoal
	BoostPctInput         string
	BoostSummary          string
	BoostPreview          string
	BoostStatus           board.BoostStatus
	VersusTicket          VersusTicketChanceView
	Bankroll              TrayBankrollView
	Breakdown             SlipCompoundingView
	Ticket                TicketView
	Legs                  []TrayLegView
	CrewLegs              []TrayLegView
	Review                SlipReviewView
	HasConstructionReview bool // adds the #construction-review anchor target
	ActionLabel           string
	ActionHref            string
}

// SlimLegCountLabel returns the leg count the slim dock prints beside the
// combined ticket chance and payout. Shared Co-Op tickets show the full
// ticket count so it matches the odds beside it.
func (d PickDockView) SlimLegCountLabel() string {
	total := len(d.Ticket.Legs)
	if total == 0 {
		total = d.Picked
	}
	unit := "legs"
	if total == 1 {
		unit = "leg"
	}
	if d.Ticket.Shared && total != d.Picked {
		return fmt.Sprintf("%d %s (%d yours)", total, unit, d.Picked)
	}
	return fmt.Sprintf("%d %s", total, unit)
}

// TrayBankrollView carries the private bankroll suggestion chip and soft limit
// note on the pick tray. It stays zero-valued when the player has not set up a
// bankroll or the slip has no priced legs.
type TrayBankrollView struct {
	Configured      bool
	SuggestedLabel  string
	SuggestedAmount string
	SuggestedUse    string
	SuggestedActive bool
	SuggestionNote  string
	LimitActive     bool
	LimitPeriod     string
	LimitKind       string
	LimitAmount     float64
	LimitUsed       float64
	LimitNote       string
}

// TrayLegView is one of the viewer's legs in the tray.
type TrayLegView struct {
	ID        int64
	Selection string
	// Visual is the leg's identity picture.
	Visual             LegVisual
	RowName            string
	RowLine            string
	RowNoWrap          bool
	TileTop            string
	TileLine           string
	OwnerName          string
	Mine               bool
	SideBadge          string
	SideClass          string
	Odds               string
	PriceChance        PriceChanceView
	Review             LegReviewView
	FairProb           float64
	LintSymbol         LintSymbolView
	SwapPreview        *SwapChancePreviewView
	Locked             bool
	SplitLine          *SplitLineParts
	Movement           *LineMovementView
	Refresh            *LegRefreshView
	Reasoning          LegReasoningView
	ResearchURL        string
	ResearchPreviewURL string
}

// pickDockData loads the dock and tray for a request.
func (h *pickHandlers) pickDockData(ctx context.Context, slip db.Slip) (PickDockView, error) {
	return h.pickDockDataWithBoost(ctx, slip, board.BoostGoal{})
}

func (h *pickHandlers) pickDockDataWithBoost(
	ctx context.Context,
	slip db.Slip,
	boost board.BoostGoal,
) (PickDockView, error) {
	user, homeBook, q := h.pickViewer(ctx, board.Query{})
	now := q.Now
	dbStart := time.Now()
	view, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return PickDockView{}, err
	}

	var (
		boardRows  []board.Row
		boardGames map[string]analyzer.Game
		boardStats map[string]analyzer.PlayerStats
	)
	if slip.Status.IsEditable() && (len(view.Mine) > 0 || len(view.Visible) > 0) && h.deps.Board != nil {
		boardStart := time.Now()
		loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
			WeekID:      slip.WeekID,
			AllGames:    view.WeekGames,
			Games:       view.Games,
			HomeBook:    homeBook,
			Mine:        view.Mine,
			Now:         now,
			WithSignals: true,
		})
		AddBoardTiming(ctx, time.Since(boardStart))
		if err != nil {
			return PickDockView{}, err
		}
		boardRows = loaded.Rows
		boardGames = loaded.Games
		boardStats = loaded.Stats
	}
	dock, err := h.dockFromWithSignals(ctx, view, boardRows, boardGames, boardStats, homeBook, now)
	if err != nil {
		return PickDockView{}, err
	}
	attachDockBoost(&dock, boost, view.Mine, boardRows)
	return dock, nil
}

// dockFrom shapes the viewer's legs, their analyzer warnings, and the combined
// price the dock shows.
func (h *pickHandlers) dockFrom(
	ctx context.Context,
	view slips.View,
	boardRows []board.Row,
	homeBook string,
	now time.Time,
) (PickDockView, error) {
	return h.dockFromWithSignals(ctx, view, boardRows, nil, nil, homeBook, now)
}

func (h *pickHandlers) dockFromWithSignals(
	ctx context.Context,
	view slips.View,
	boardRows []board.Row,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	now time.Time,
) (PickDockView, error) {
	slip := view.Slip
	dbStart := time.Now()
	names := memberStateNames(view.Members)
	user, _ := h.user(ctx)
	viewerID := user.ID

	past, err := h.deps.Store.WeekPast(ctx, slip.WeekID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return PickDockView{}, err
	}
	lockedGames := make(map[string]bool, len(view.Games))
	for _, game := range view.Games {
		if !past && !now.Before(game.Kickoff) {
			lockedGames[game.ID] = true
		}
	}

	rowByLegID := make(map[int64]board.Row, len(view.Mine))
	for _, row := range boardRows {
		if row.Picked != 0 {
			rowByLegID[row.Picked] = row
		}
	}

	isDraft := slip.Status == db.SlipDraft
	dock := PickDockView{
		SlipID:       slip.ID,
		IsDraft:      isDraft,
		Picked:       len(view.Mine),
		Limit:        pickLegLimit(slip),
		Signature:    dockSignature(view.Mine),
		VersusTicket: buildVersusTicketChance(slip, view.Mine),
	}
	if isDraft && h.deps.Store != nil {
		defaultName, nameErr := slips.NextDefaultSlipName(ctx, h.deps.Store, slip.GroupID, slip.WeekID)
		if nameErr != nil {
			return PickDockView{}, nameErr
		}
		dock.DefaultSlipName = defaultName
		dock.DraftName = defaultName
	}
	trayLegs, combinedLegs := buildTrayLegs(
		slip, view.Mine, lockedGames, rowByLegID, homeBook, isDraft, view.Games, now, viewerID,
	)
	dock.Legs = trayLegs
	stakeStart := time.Now()
	previewStake, err := viewerPreviewStake(ctx, h.deps.Store, viewerID)
	AddDBTiming(ctx, time.Since(stakeStart))
	if err != nil {
		return PickDockView{}, err
	}
	combined := parlay.CombinedOdds(combinedLegs)
	dock.PreviewStake = previewStake
	dock.PreviewStakeLabel = parlay.FormatDollars(previewStake)

	// On Co-Op slips, review every member's legs because the ticket is shared.
	// On unrevealed Versus slips, the view holds only the viewer's legs so
	// opponent picks never leak through analyzer findings.
	visibleLegs := view.Visible
	var reviewed analyzer.ReviewedSlip
	switch {
	case len(visibleLegs) == 0:
		reviewed = analyzer.ReviewedSlip{Review: analyzer.ReviewSlip(nil, nil)}
	case boardGames != nil && allLegGamesPresent(visibleLegs, boardGames):
		reviewed = analyzer.ReviewSlipFromLoaded(visibleLegs, names, boardGames, boardStats)
	default:
		sigStart := time.Now()
		reviewed = analyzer.ReviewSlipFromStore(ctx, h.deps.Store, now, slip.WeekID, view.Games, visibleLegs, names)
		AddDBTiming(ctx, time.Since(sigStart))
	}
	media, err := h.legMedia(ctx, visibleLegs, view.WeekGames)
	if err != nil {
		return PickDockView{}, err
	}
	visuals := legVisualsFor(visibleLegs, media)
	for _, trayLeg := range dock.Legs {
		visuals[trayLeg.ID] = trayLeg.Visual
	}
	boardStart := time.Now()
	review := reviewForOwner(
		slipReviewViewFor(
			reviewed, visibleLegs, view.Mine, names, visuals, pickFromURL(slip.ID, ""), slip.Mode.IsVersus(),
		),
		viewerID,
	)
	dock.Review = review
	dock.HasConstructionReview = len(review.Lints) > 0 || review.Callout.Has
	symbols := legSymbols(review)
	legHits := reviewLegHits(reviewed.Review.Legs)
	for i := range dock.Legs {
		legID := dock.Legs[i].ID
		dock.Legs[i].Review = review.Legs[legID]
		dock.Legs[i].PriceChance = dock.Legs[i].PriceChance.withHitChance(legHits[legID])
		dock.Legs[i].LintSymbol = symbols[legID]
	}

	// Bankroll suggestions stay scoped to the viewer's own legs; the tray
	// compounding ladder matches the ticket hero (full Co-Op ticket, viewer-only
	// on Versus even after reveal).
	ownBreakdown := reviewed.ForViewer(view.Mine).ChanceBreakdown()
	ticketReview := reviewed
	if slip.Mode.IsVersus() {
		ticketReview = reviewed.ForViewer(view.Mine)
	}
	breakdown := ticketReview.ChanceBreakdown()
	AddBoardTiming(ctx, time.Since(boardStart))
	dock.Breakdown = newSlipCompoundingView(breakdown)
	applyPlayerEstimateComparison(&dock.Breakdown, breakdown, ticketLegs(slip, view), viewerID)

	fairProbByID := make(map[int64]float64, len(breakdown.Steps))
	for _, step := range breakdown.Steps {
		fairProbByID[step.LegID] = step.LegProb
	}
	for i := range dock.Legs {
		dock.Legs[i].FairProb = fairProbByID[dock.Legs[i].ID]
	}
	dock.Ticket = buildTicketView(
		slip, view, reviewed, names, legHits, previewStake, viewerID,
	)
	dock.CrewLegs = buildCrewTrayLegs(slip, view, names, visuals, legHits, review, symbols, viewerID)
	conviction := convictionInputFromLegs(view.Mine, ownBreakdown.Steps, viewerID)
	if err := h.attachTrayBankroll(
		ctx, &dock, slip, viewerID, view.Mine, combined, ownBreakdown.FairCombinedProb, conviction, now,
	); err != nil {
		return PickDockView{}, err
	}

	dock.ActionHref = fmt.Sprintf("/slips/%d", slip.ID)
	switch view.Next.Step {
	case slips.StepFinalize:
		dock.ActionLabel = "Review & finalize"
	case slips.StepReady:
		dock.ActionLabel = "Ready up · Back to slip"
	case slips.StepWaiting:
		dock.ActionLabel = "Back to slip"
	default:
		dock.ActionLabel = "Done"
	}
	return dock, nil
}

func allLegGamesPresent(legs []db.Leg, games map[string]analyzer.Game) bool {
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		if _, ok := games[*leg.GameID]; !ok {
			return false
		}
	}
	return true
}

func gamesReferencedByLegs(games []db.Game, legs []db.Leg) []db.Game {
	if len(games) == 0 || len(legs) == 0 {
		return nil
	}
	want := make(map[string]struct{}, len(legs))
	for _, leg := range legs {
		if leg.GameID != nil && *leg.GameID != "" {
			want[*leg.GameID] = struct{}{}
		}
	}
	if len(want) == 0 {
		return nil
	}
	out := make([]db.Game, 0, len(want))
	for _, g := range games {
		if _, ok := want[g.ID]; ok {
			out = append(out, g)
		}
	}
	return out
}

// attachTrayBankroll fills the pick tray's suggested stake and soft limit note
// from the viewer's own legs only. It never alters or blocks a pick.
func (h *pickHandlers) attachTrayBankroll(
	ctx context.Context,
	dock *PickDockView,
	slip db.Slip,
	userID int64,
	legs []db.Leg,
	combined, fairProb float64,
	conviction bankroll.ConvictionInput,
	now time.Time,
) error {
	if h.deps.Store == nil || h.deps.Bankroll == nil || userID <= 0 || len(legs) == 0 || !(combined > 1) {
		return nil
	}
	service := h.deps.Bankroll
	summary, err := service.Summary(ctx, userID, now)
	if err != nil {
		return err
	}
	if !summary.Configured {
		return nil
	}
	suggestion := service.Suggest(summary, combined, fairProb, 0, conviction)
	limit := service.LimitState(summary, dock.PreviewStake, slip.ID)
	bank := TrayBankrollView{
		Configured:     true,
		SuggestedLabel: suggestion.Label,
		SuggestionNote: suggestion.Note,
		LimitActive:    limit.Active,
		LimitPeriod:    string(limit.Period),
		LimitKind:      string(limit.Kind),
		LimitAmount:    limit.Limit,
		LimitUsed:      limit.Used,
		LimitNote:      trayBankrollLimitNote(limit),
	}
	if suggestion.Amount > 0 {
		bank.SuggestedAmount = formatInputNumber(suggestion.Amount)
		bank.SuggestedUse = bankroll.FormatDollars(suggestion.Amount)
		bank.SuggestedActive = dock.PreviewStakeLabel == bank.SuggestedUse
	}
	dock.Bankroll = bank
	return nil
}

// trayBankrollLimitNote writes the pick tray's one-line soft limit note:
// remaining headroom when comfortable, or the near/over heads-up otherwise.
func trayBankrollLimitNote(state bankroll.LimitState) string {
	if !state.Active {
		return ""
	}
	switch state.Status {
	case bankroll.LimitStatusNear, bankroll.LimitStatusOver:
		return state.Headline
	default:
		remaining := math.Max(state.Limit-state.Projected, 0)
		return fmt.Sprintf(
			"%s left in your %s.",
			bankroll.FormatDollars(remaining),
			state.Name,
		)
	}
}

// buildTicketView fills the ticket numbers both surfaces show. Co-Op totals
// every visible leg; Versus stays on the viewer's own legs even after reveal.
func buildTicketView(
	slip db.Slip,
	view slips.View,
	reviewed analyzer.ReviewedSlip,
	names map[int64]string,
	legHits map[int64]analyzer.HitChance,
	previewStake float64,
	viewerID int64,
) TicketView {
	legSet := ticketLegs(slip, view)
	review := reviewed
	if slip.Mode.IsVersus() {
		review = reviewed.ForViewer(view.Mine)
	}
	breakdown := review.ChanceBreakdown()
	combined := parlay.CombinedOdds(combinedLegsFor(legSet))
	chance := ""
	if breakdown.FairCombinedProb > 0 {
		chance = analyzer.FormatBreakdownPct(breakdown.FairCombinedProb)
	}
	ticket := TicketView{
		Chance:     chance,
		Decimal:    combined,
		StakeLabel: parlay.FormatDollars(previewStake),
	}
	if combined > 1 {
		ticket.Price = formatOdds(parlay.DecimalToAmerican(combined))
	}
	if profit, _, ok := parlay.PayoutPreview(previewStake, combined); ok {
		ticket.Profit = parlay.FormatDollars(profit)
	}
	combinedHit := combineLegHitsForOdds(legSet, legHits)
	if ticket.Chance != "" && combinedHit.Percent != "" && !combinedHit.NoVig {
		ticket.ImpliedChance = ticket.Chance
	}
	var theirsLegs []db.Leg
	for _, leg := range legSet {
		hit := legHits[leg.ID]
		tileTop, tileLine := tileLabels(leg)
		ticket.Legs = append(ticket.Legs, TicketLegView{
			ID:        leg.ID,
			TileTop:   tileTop,
			TileLine:  tileLine,
			Percent:   hit.Percent,
			Band:      hit.Band,
			Implied:   hit.Percent != "" && !hit.NoVig,
			OwnerName: names[leg.UserID],
			Mine:      leg.UserID == viewerID,
		})
		if leg.UserID != viewerID {
			theirsLegs = append(theirsLegs, leg)
		}
	}
	ticket.Hidden = dockOverflowCount(len(ticket.Legs))
	ticket.Shared = len(theirsLegs) > 0
	if ticket.Shared && len(view.Mine) > 0 {
		theirsBreakdown := reviewed.ForViewer(theirsLegs).ChanceBreakdown()
		if theirsBreakdown.FairCombinedProb > 0 {
			ticket.TheirsChance = analyzer.FormatBreakdownPct(theirsBreakdown.FairCombinedProb)
		}
		theirsCombined := parlay.CombinedOdds(combinedLegsFor(theirsLegs))
		if theirsCombined > 1 {
			ticket.TheirsPrice = formatOdds(parlay.DecimalToAmerican(theirsCombined))
		}
		ticket.ShowEffect = ticket.TheirsChance != "" && ticket.Chance != ""
	}
	return ticket
}

func combinedLegsFor(legs []db.Leg) []parlay.Leg {
	out := make([]parlay.Leg, 0, len(legs))
	for _, leg := range legs {
		out = append(out, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Odds),
			Result:  leg.Result,
		})
	}
	return out
}

func dockSignature(legs []db.Leg) string {
	if len(legs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(legs))
	for _, leg := range legs {
		line := ""
		if leg.Line != nil {
			line = strconv.FormatFloat(*leg.Line, 'f', -1, 64)
		}
		parts = append(parts, fmt.Sprintf("%d:%s:%d", leg.ID, line, leg.Odds))
	}
	return strings.Join(parts, ",")
}

func buildTrayLegs(
	slip db.Slip,
	mine []db.Leg,
	lockedGames map[string]bool,
	rowByLegID map[int64]board.Row,
	homeBook string,
	isDraft bool,
	games []db.Game,
	now time.Time,
	viewerID int64,
) ([]TrayLegView, []parlay.Leg) {
	trayLegs := make([]TrayLegView, 0, len(mine))
	combinedLegs := make([]parlay.Leg, 0, len(mine))
	gameByID := make(map[string]db.Game, len(games))
	for _, game := range games {
		gameByID[game.ID] = game
	}
	for _, leg := range mine {
		locked := !isDraft && leg.GameID != nil && lockedGames[*leg.GameID]
		sideBadge, sideClass := legSideBadge(leg.Side)
		rowName, rowLine := legRowLabels(leg)
		tileTop, tileLine := tileLabels(leg)
		priceChance := newPriceChanceView(leg.Odds, analyzer.HitChance{})
		priceChance.HideChance = true
		priceChance.PriceClass = "ui-odds"
		priceChance.AriaLabel = priceChance.ariaLabel()
		var rowPtr *board.Row
		if row, ok := rowByLegID[leg.ID]; ok {
			rowCopy := row
			rowPtr = &rowCopy
		}
		game, hasGame := db.Game{}, false
		if leg.GameID != nil && *leg.GameID != "" {
			game, hasGame = gameByID[*leg.GameID]
		}
		trayLeg := TrayLegView{
			ID:          leg.ID,
			Selection:   leg.Selection,
			Visual:      trayLegVisual(leg, rowPtr, game, hasGame),
			RowName:     rowName,
			RowLine:     rowLine,
			RowNoWrap:   isTotalMarket(leg),
			TileTop:     tileTop,
			TileLine:    tileLine,
			Mine:        true,
			SideBadge:   sideBadge,
			SideClass:   sideClass,
			Odds:        formatOdds(leg.Odds),
			PriceChance: priceChance,
			Locked:      locked,
			Reasoning: buildLegReasoningView(
				leg,
				viewerID,
				"You",
				slip.Status != db.SlipGraded && legPreKickoff(leg, gameByID, now),
				true,
			),
		}
		if hasGame && leg.MarketType != "" && leg.MarketType != "OTHER" && now.Before(game.Kickoff) {
			sel := db.LegSelection(leg)
			from := pickFromURL(slip.ID, game.ID)
			trayLeg.ResearchURL = betResearchHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt)
			trayLeg.ResearchPreviewURL = betPreviewHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt)
		}
		if row, ok := rowByLegID[leg.ID]; ok {
			trayLeg.SplitLine = splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook)
			if trayLeg.SplitLine != nil {
				trayLeg.SplitLine.From = pickFromURL(slip.ID, row.GameID)
			}
			if row.Picked != 0 {
				if movement := unplacedMovementView(row); movement != nil {
					movement.From = pickFromURL(slip.ID, row.GameID)
					trayLeg.Movement = movement
					if !locked && slip.Status.IsEditable() {
						trayLeg.Refresh = refreshViewFromRow(row)
					}
				}
			}
		}
		trayLegs = append(trayLegs, trayLeg)
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Odds),
			Result:  leg.Result,
		})
	}
	return trayLegs, combinedLegs
}

func buildCrewTrayLegs(
	slip db.Slip,
	view slips.View,
	names map[int64]string,
	visuals map[int64]LegVisual,
	legHits map[int64]analyzer.HitChance,
	review SlipReviewView,
	symbols map[int64]LintSymbolView,
	viewerID int64,
) []TrayLegView {
	// Versus slips never show opponents' picks in the tray even after reveal.
	if slip.Mode.IsVersus() {
		return nil
	}
	var out []TrayLegView
	for _, leg := range view.Visible {
		if leg.UserID == viewerID {
			continue
		}
		sideBadge, sideClass := legSideBadge(leg.Side)
		rowName, rowLine := legRowLabels(leg)
		tileTop, tileLine := tileLabels(leg)
		priceChance := newPriceChanceView(leg.Odds, legHits[leg.ID])
		priceChance.HideChance = true
		priceChance.PriceClass = "ui-odds"
		priceChance.AriaLabel = priceChance.ariaLabel()
		out = append(out, TrayLegView{
			ID:          leg.ID,
			Selection:   leg.Selection,
			Visual:      visuals[leg.ID],
			RowName:     rowName,
			RowLine:     rowLine,
			RowNoWrap:   isTotalMarket(leg),
			TileTop:     tileTop,
			TileLine:    tileLine,
			OwnerName:   names[leg.UserID],
			Mine:        false,
			SideBadge:   sideBadge,
			SideClass:   sideClass,
			Odds:        formatOdds(leg.Odds),
			PriceChance: priceChance,
			Review:      review.Legs[leg.ID],
			LintSymbol:  symbols[leg.ID],
		})
	}
	return out
}

// viewerPreviewStake returns the viewer's most recently logged positive wager
// stake, falling back to parlay.DefaultPreviewStake when unavailable or for an
// unauthenticated viewer.
func viewerPreviewStake(ctx context.Context, store *db.Store, userID int64) (float64, error) {
	if store == nil || userID <= 0 {
		return parlay.DefaultPreviewStake, nil
	}
	latest, hasLatest, err := store.LatestWagerForUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	if hasLatest && latest.Stake > 0 {
		return latest.Stake, nil
	}
	return parlay.DefaultPreviewStake, nil
}

func buildSwapChancePreview(
	replaceLegID int64,
	allLegs []TrayLegView,
	beforeProb float64,
	beforePercent string,
	beforeBand int,
	candidateProb float64,
) *SwapChancePreviewView {
	if candidateProb <= 0 || candidateProb >= 1 || beforeProb <= 0 || beforePercent == "" {
		return nil
	}
	remainingProb := 1.0
	for _, leg := range allLegs {
		if leg.ID == replaceLegID {
			continue
		}
		if leg.FairProb > 0 && leg.FairProb < 1 {
			remainingProb *= leg.FairProb
		}
	}
	preview := analyzer.PreviewChanceStep(remainingProb, candidateProb)
	if preview.AfterPercent == "" {
		return nil
	}
	beforePct := roundClampedPct(beforeProb * 100)
	afterPct := roundClampedPct(preview.AfterProb * 100)
	return &SwapChancePreviewView{
		BeforePercent: beforePercent,
		AfterPercent:  preview.AfterPercent,
		BeforeBand:    beforeBand,
		AfterBand:     preview.AfterBand,
		BeforeProbPct: beforePct,
		AfterProbPct:  afterPct,
		DeltaLeftPct:  math.Min(beforePct, afterPct),
		DeltaWidthPct: math.Abs(afterPct - beforePct),
		Improves:      afterPct > beforePct,
	}
}
