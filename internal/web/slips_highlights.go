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
	"github.com/kalverra/parlay-club/internal/slips"
)

// HighlightsView is the phone-first strip of A-grade single legs and parlay
// combos shown during the viewer's pick step.
type HighlightsView struct {
	Has               bool
	SlipID            int64
	FromBoard         bool
	BestFits          bool
	RiskMode          string
	TargetLegs        int
	GameID            string
	BoostActive       bool
	BoostSummary      string
	BoostQuery        string
	HighlightsBaseURL string
	RefreshURL        string
	RemainingSlots    int
	HideLegCountBar   bool
	Starter           *StarterShelfView
	Legs              []LegHighlightView
	Parlays           []ParlayHighlightView
}

// StarterShelfView is the shelf of named starter parlay bases above empty-slip
// entry points.
type StarterShelfView struct {
	SlipID      int64
	PostURL     string
	BoardURL    string
	ActionLabel string
	From        string
	ReturnURL   string
	Include     string
	HxTarget    string
	HxSwap      string
	Bases       []StarterBaseView
}

// StarterBaseView is one named starter parlay card with its combined review,
// payout preview, and the individual legs a tap will load.
type StarterBaseView struct {
	Style               string
	Name                string
	Tagline             string
	Cut                 BookCutView
	CombinedPriceChance PriceChanceView
	ProfitPreview       string
	BoostedPreview      string
	SGPNote             string
	PacingLine          string
	Legs                []LegHighlightView
	LegCount            int
	CanAdd              bool
}

// LegHighlightView is one cleanly built leg idea with its review pills, reason,
// and one-tap add-leg form fields.
type LegHighlightView struct {
	GameID string
	// Visual is the leg's identity picture.
	Visual             LegVisual
	Market             string
	Team               string
	PlayerName         string
	PlayerID           string
	Side               string
	Line               string
	Odds               int
	Price              string
	PriceChance        PriceChanceView
	Text               string
	Matchup            string
	Review             LegReviewView
	SplitLine          *SplitLineParts
	Reason             string
	ResearchURL        string
	ResearchPreviewURL string
}

// ParlayHighlightView is one cleanly built 2- or 3-leg combo idea.
type ParlayHighlightView struct {
	Legs                []LegHighlightView
	Cut                 BookCutView
	CombinedOdds        string
	CombinedPriceChance PriceChanceView
	ProfitPreview       string
	BoostedPreview      string
	Label               string
	Reason              string
	LegCount            int
	CanAddAll           bool
}

// keeps leg mutations (like DELETE /legs/{id}) from scanning the whole week's
// odds and board signals synchronously.
func (h *slipHandlers) highlights(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if !slip.Status.IsEditable() {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx := r.Context()
	now := h.deps.now()
	dbStart := time.Now()
	loaded, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	if len(loaded.Games) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	remainingSlots := loaded.Next.Need
	if loaded.Next.Draft {
		remainingSlots = max(pickLegLimit(slip)-len(loaded.Mine), 0)
	}
	if loaded.Next.Step != slips.StepPick || remainingSlots <= 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	boardRows, err := h.slipBoardRows(ctx, loaded.Picks, homeBook, now)
	if err != nil {
		h.serverError(w, err)
		return
	}
	rawRisk := strings.TrimSpace(r.URL.Query().Get("risk"))
	riskMode := board.RiskBalanced
	if rawRisk != "" {
		riskMode = board.ParseRiskMode(rawRisk)
	}
	targetLegs := parseTargetLegs(r.URL.Query().Get("legs"))
	gameID := strings.TrimSpace(r.URL.Query().Get("game"))
	boost := parsePickState(r, slip, now).Boost
	if len(boardRows) == 0 {
		if gameID == "" {
			h.renderPartialCtx(ctx, w, "highlights-strip", HighlightsView{
				SlipID:          slip.ID,
				RiskMode:        string(riskMode),
				TargetLegs:      targetLegs,
				BoostActive:     boost.Active(),
				BoostSummary:    formatBoostGoalSummary(boost),
				BoostQuery:      boostQuerySuffix(boost),
				RemainingSlots:  remainingSlots,
				HideLegCountBar: remainingSlots == 1,
			})
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	names := memberStateNames(loaded.Members)
	visibleLegs := loaded.Visible
	legacyEmptyQuery := (rawRisk != "" || targetLegs != 0) && !boost.Active()
	if gameID == "" && len(loaded.Mine) == 0 && remainingSlots >= 2 && !legacyEmptyQuery {
		view := h.slipStarterShelfView(
			ctx,
			slip,
			loaded.Games,
			boardRows,
			visibleLegs,
			names,
			homeBook,
			now,
			remainingSlots,
			boost,
		)
		h.renderPartialCtx(ctx, w, "highlights-strip", view)
		return
	}
	if gameID != "" {
		h.renderGameHighlights(
			ctx,
			w,
			slip,
			loaded,
			boardRows,
			gameID,
			remainingSlots,
			homeBook,
			now,
			visibleLegs,
			names,
			riskMode,
			boost,
			legacyEmptyQuery,
		)
		return
	}
	singleLegOnly := remainingSlots == 1 && targetLegs == 0
	view := h.slipHighlightsWithBoost(
		ctx,
		slip,
		loaded.Games,
		boardRows,
		visibleLegs,
		names,
		homeBook,
		now,
		remainingSlots,
		riskMode,
		targetLegs,
		boost,
		singleLegOnly,
	)
	h.renderPartialCtx(ctx, w, "highlights-strip", view)
}

// renderGameHighlights serves the #game-highlights strip for one open game,
// choosing single-game Quick Picks for an empty slip and legacy clean builds
// otherwise.
func (h *slipHandlers) renderGameHighlights(
	ctx context.Context,
	w http.ResponseWriter,
	slip db.Slip,
	loaded slips.View,
	boardRows []board.Row,
	gameID string,
	remainingSlots int,
	homeBook string,
	now time.Time,
	visibleLegs []db.Leg,
	names map[int64]string,
	riskMode board.RiskMode,
	boost board.BoostGoal,
	legacyEmptyQuery bool,
) {
	signalRows := boardRows
	if !boostNeedsFullSlate(boost) || boost.NormalizedType() == board.BoostSGP {
		gameRows := make([]board.Row, 0, len(boardRows))
		for _, row := range boardRows {
			if row.GameID == gameID {
				gameRows = append(gameRows, row)
			}
		}
		if len(gameRows) == 0 {
			w.WriteHeader(http.StatusOK)
			return
		}
		signalRows = gameRows
	}
	sigStart := time.Now()
	boardGames, boardStats := h.pick().loadBoardSignalsForRows(ctx, now, slip.WeekID, loaded.Games, signalRows)
	AddDBTiming(ctx, time.Since(sigStart))
	boardStart := time.Now()
	if len(loaded.Mine) == 0 && remainingSlots >= 2 && !legacyEmptyQuery && !boostNeedsFullSlate(boost) {
		if view, ok := h.pick().pickGameStarterHighlightsForID(
			slip,
			loaded.Games,
			gameID,
			boardRows,
			boardGames,
			visibleLegs,
			homeBook,
			now,
			remainingSlots,
			boost,
		); ok {
			AddBoardTiming(ctx, time.Since(boardStart))
			h.renderPartialCtx(ctx, w, "highlights-strip", view)
			return
		}
	}
	highlightGame := db.Game{}
	for _, candidate := range loaded.Games {
		if candidate.ID == gameID {
			highlightGame = candidate
			break
		}
	}
	view := gameHighlightsView(
		slip,
		highlightGame,
		gameID,
		signalRows,
		remainingSlots,
		boardGames,
		boardStats,
		homeBook,
		analyzerLegsForSlip(visibleLegs, names),
		riskMode,
		boost,
	)
	AddBoardTiming(ctx, time.Since(boardStart))
	h.renderPartialCtx(ctx, w, "highlights-strip", view)
}

func parseTargetLegs(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 2 || n > 6 {
		return 0
	}
	return n
}

func (h *slipHandlers) slipHighlightsWithBoost(
	ctx context.Context,
	slip db.Slip,
	games []db.Game,
	rows []board.Row,
	legs []db.Leg,
	names map[int64]string,
	homeBook string,
	now time.Time,
	remainingSlots int,
	riskMode board.RiskMode,
	targetLegs int,
	boost board.BoostGoal,
	singleLegOnly bool,
) HighlightsView {
	if len(games) == 0 || len(rows) == 0 || remainingSlots <= 0 {
		return HighlightsView{}
	}

	slipLegs := analyzerLegsForSlip(legs, names)
	sigStart := time.Now()
	boardGames, boardStats := h.pick().loadBoardSignalsForRows(ctx, now, slip.WeekID, games, rows)
	AddDBTiming(ctx, time.Since(sigStart))
	boardStart := time.Now()
	minHitPct, maxHitPct, _, _ := versusRuleBounds(slip)
	maxParlays := 0
	if singleLegOnly {
		targetLegs = 0
		maxParlays = -1
	}
	set := board.Suggestions(rows, boardGames, boardStats, board.SuggestionOptions{
		TargetLegs:    targetLegs,
		MaxParlays:    maxParlays,
		ExcludePicked: true,
		RiskMode:      riskMode,
		SlipLegs:      slipLegs,
		MinHitPct:     minHitPct,
		MaxHitPct:     maxHitPct,
		Boost:         boostGoalPtr(boost),
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	view := highlightsView(
		set,
		remainingSlots,
		homeBook,
		slip.ID,
		fmt.Sprintf("/slips/%d", slip.ID),
		len(slipLegs) > 0,
		riskMode,
		targetLegs,
		"",
		boost,
		games,
	)
	view.SlipID = slip.ID
	return view
}

// slipStarterShelfView builds the Quick Picks shelf for an empty-slip hub
// view by running the deterministic engine over the already-loaded board rows.
// It enforces Co-Op open-slot caps, Versus per-leg/ticket bounds, and active
// Boost goals through StarterBaseOptions.
func (h *slipHandlers) slipStarterShelfView(
	ctx context.Context,
	slip db.Slip,
	games []db.Game,
	rows []board.Row,
	legs []db.Leg,
	names map[int64]string,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
) HighlightsView {
	baseURL := fmt.Sprintf("/slips/%d/highlights", slip.ID)
	boostSummary := ""
	boostQuery := ""
	if boost.Active() {
		boostSummary = formatBoostGoalSummary(boost)
		boostQuery = boostQuerySuffix(boost)
	}
	refreshURL := baseURL
	if boostQuery != "" {
		refreshURL = baseURL + "?" + strings.TrimPrefix(boostQuery, "&")
	}
	if len(games) == 0 || len(rows) == 0 || remainingSlots <= 0 {
		return HighlightsView{
			SlipID:            slip.ID,
			BoostActive:       boost.Active(),
			BoostSummary:      boostSummary,
			BoostQuery:        boostQuery,
			HighlightsBaseURL: baseURL,
			RefreshURL:        refreshURL,
			RemainingSlots:    remainingSlots,
		}
	}

	slipLegs := analyzerLegsForSlip(legs, names)
	sigStart := time.Now()
	boardGames, _ := h.pick().loadBoardSignalsForRows(ctx, now, slip.WeekID, games, rows)
	AddDBTiming(ctx, time.Since(sigStart))

	opts := starterOptionsForSlip(slip, remainingSlots, slipLegs, boost)

	boardStart := time.Now()
	bases := h.deps.Board.LoadStarterBases(board.StarterRequest{
		WeekID:   slip.WeekID,
		HomeBook: homeBook,
		Now:      now,
		Rows:     rows,
		Games:    boardGames,
		Options:  opts,
	})
	AddBoardTiming(ctx, time.Since(boardStart))

	shelf := starterShelfView(bases, slip, games, homeBook, remainingSlots, boost)
	return HighlightsView{
		SlipID:            slip.ID,
		BoostActive:       boost.Active(),
		BoostSummary:      boostSummary,
		BoostQuery:        boostQuery,
		HighlightsBaseURL: baseURL,
		RefreshURL:        refreshURL,
		RemainingSlots:    remainingSlots,
		Starter:           shelf,
	}
}

// starterOptionsForSlip assembles the shared StarterBaseOptions constraints
// from a slip's mode, remaining slots, Versus rules, visible legs, and Boost
// goal. Surfaces add only their own MaxBases, SameGameOnly, or LockedGameID.
func starterOptionsForSlip(
	slip db.Slip,
	remainingSlots int,
	slipLegs []analyzer.Leg,
	boost board.BoostGoal,
) board.StarterBaseOptions {
	minHitPct, maxHitPct, ticketMinHitPct, ticketMaxHitPct := versusRuleBounds(slip)
	opts := board.StarterBaseOptions{
		MaxBases:        4,
		MaxLegs:         remainingSlots,
		ExcludePicked:   true,
		SlipLegs:        slipLegs,
		MinHitPct:       minHitPct,
		MaxHitPct:       maxHitPct,
		TicketMinHitPct: ticketMinHitPct,
		TicketMaxHitPct: ticketMaxHitPct,
		Boost:           boostGoalPtr(boost),
	}
	if slip.Mode.IsVersus() {
		opts.ExactLegs = remainingSlots
	}
	return opts
}

func starterShelfView(
	bases []board.StarterBase,
	slip db.Slip,
	games []db.Game,
	homeBook string,
	remainingSlots int,
	boost board.BoostGoal,
) *StarterShelfView {
	matchups := make(map[string]string, len(games))
	for _, game := range games {
		matchup := game.AwayTeam + " @ " + game.HomeTeam
		if strings.TrimSpace(matchup) == "@" {
			matchup = game.ID
		}
		matchups[game.ID] = matchup
	}
	from := fmt.Sprintf("/slips/%d", slip.ID)
	if slip.ID == 0 {
		from = "/build"
	}
	baseViews := make([]StarterBaseView, 0, len(bases))
	for _, base := range bases {
		legViews := make([]LegHighlightView, 0, len(base.Legs))
		for _, leg := range base.Legs {
			view := legHighlightView(leg, homeBook, slip.ID, from, gameCardsByID(games))
			view.Matchup = matchups[view.GameID]
			legViews = append(legViews, view)
		}
		combinedChance := base.CombinedChance
		if combinedChance.Percent == "" {
			combinedChance = analyzer.HitChanceFromPrice(base.CombinedOdds)
		}
		combinedDec := parlay.AmericanToDecimal(base.CombinedOdds)
		boostedPreview := ""
		if boost.Active() && boost.BoostPct > 0 && combinedDec > 1 {
			boostedReturn := parlay.Payout(parlay.DefaultPreviewStake, combinedDec, boost.BoostPct)
			boostedPreview = fmt.Sprintf(
				"%s \u2192 %s w/ +%s%%",
				parlay.FormatDollars(parlay.DefaultPreviewStake),
				parlay.FormatDollars(boostedReturn),
				formatBoostPctInput(boost.BoostPct),
			)
		}
		name := base.Name
		if name == "" {
			name = board.StarterBaseName(base.Style)
		}
		baseViews = append(baseViews, StarterBaseView{
			Style:               string(base.Style),
			Name:                name,
			Tagline:             base.Tagline,
			Cut:                 bookCutView(base.Cut),
			CombinedPriceChance: newPriceChanceView(base.CombinedOdds, combinedChance).withPriceSuffix("combined"),
			ProfitPreview:       parlay.FormatProfitPreview(parlay.DefaultPreviewStake, combinedDec),
			BoostedPreview:      boostedPreview,
			SGPNote:             base.SGPNote,
			PacingLine:          base.PacingLine,
			Legs:                legViews,
			LegCount:            len(legViews),
			CanAdd:              remainingSlots >= len(legViews),
		})
	}
	returnURL := "/build"
	if slip.ID > 0 {
		returnURL = fmt.Sprintf("/slips/%d/pick", slip.ID)
	}
	return &StarterShelfView{
		SlipID:      slip.ID,
		PostURL:     fmt.Sprintf("/slips/%d/legs/batch", slip.ID),
		BoardURL:    fmt.Sprintf("/slips/%d/pick", slip.ID),
		ActionLabel: "Add",
		ReturnURL:   returnURL,
		HxTarget:    "#slip-panel",
		HxSwap:      "outerHTML",
		Bases:       baseViews,
	}
}

// analyzerLegsForSlip converts stored legs into analyzer legs, naming owners
// when the caller has them.
func analyzerLegsForSlip(legs []db.Leg, names map[int64]string) []analyzer.Leg {
	out := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		out = append(out, analyzer.LegFromDB(leg, names[leg.UserID]))
	}
	return out
}

func highlightsView(
	set board.HighlightSet,
	remainingSlots int,
	homeBook string,
	slipID int64,
	from string,
	bestFits bool,
	riskMode board.RiskMode,
	targetLegs int,
	gameID string,
	boost board.BoostGoal,
	games []db.Game,
) HighlightsView {
	resolvedMode := board.ParseRiskMode(string(riskMode))
	baseURL := fmt.Sprintf("/slips/%d/highlights", slipID)
	boostActive := boost.Active()
	boostSummary := ""
	boostQuery := ""
	if boostActive {
		boostSummary = formatBoostGoalSummary(boost)
		boostQuery = boostQuerySuffix(boost)
	}
	if len(set.Legs) == 0 && len(set.Parlays) == 0 {
		if resolvedMode == board.RiskBalanced && targetLegs == 0 && !boostActive {
			return HighlightsView{}
		}
		return HighlightsView{
			SlipID:            slipID,
			FromBoard:         gameID != "",
			BestFits:          bestFits,
			RiskMode:          string(resolvedMode),
			TargetLegs:        targetLegs,
			GameID:            gameID,
			BoostActive:       boostActive,
			BoostSummary:      boostSummary,
			BoostQuery:        boostQuery,
			HighlightsBaseURL: baseURL,
			RemainingSlots:    remainingSlots,
			HideLegCountBar:   remainingSlots == 1,
		}
	}
	gameCards := gameCardsByID(games)
	legs := make([]LegHighlightView, 0, len(set.Legs))
	for _, leg := range set.Legs {
		legs = append(legs, legHighlightView(leg, homeBook, slipID, from, gameCards))
	}
	parlays := make([]ParlayHighlightView, 0, len(set.Parlays))
	for _, p := range set.Parlays {
		pLegs := make([]LegHighlightView, 0, len(p.Legs))
		for _, leg := range p.Legs {
			pLegs = append(pLegs, legHighlightView(leg, homeBook, slipID, from, gameCards))
		}
		combinedDec := parlay.AmericanToDecimal(p.CombinedOdds)
		boostedPreview := ""
		if boostActive && boost.BoostPct > 0 && combinedDec > 1 {
			boostedReturn := parlay.Payout(parlay.DefaultPreviewStake, combinedDec, boost.BoostPct)
			boostedPreview = fmt.Sprintf(
				"%s \u2192 %s w/ +%s%%",
				parlay.FormatDollars(parlay.DefaultPreviewStake),
				parlay.FormatDollars(boostedReturn),
				formatBoostPctInput(boost.BoostPct),
			)
		}
		chances := make([]analyzer.HitChance, 0, len(p.Legs))
		for _, leg := range p.Legs {
			chances = append(chances, leg.Report.Hit)
		}
		combinedChance := analyzer.CombineHitChances(chances)
		if combinedChance.Percent == "" {
			combinedChance = analyzer.HitChanceFromPrice(p.CombinedOdds)
		}
		parlays = append(parlays, ParlayHighlightView{
			Legs:                pLegs,
			Cut:                 bookCutView(p.Cut),
			CombinedOdds:        formatOdds(p.CombinedOdds),
			CombinedPriceChance: newPriceChanceView(p.CombinedOdds, combinedChance).withPriceSuffix("combined"),
			ProfitPreview:       parlay.FormatProfitPreview(parlay.DefaultPreviewStake, combinedDec),
			BoostedPreview:      boostedPreview,
			Label:               p.Label,
			Reason:              p.Reason,
			LegCount:            len(pLegs),
			CanAddAll:           remainingSlots >= len(pLegs),
		})
	}
	return HighlightsView{
		Has:               true,
		BestFits:          bestFits,
		RiskMode:          string(resolvedMode),
		TargetLegs:        targetLegs,
		GameID:            gameID,
		BoostActive:       boostActive,
		BoostSummary:      boostSummary,
		BoostQuery:        boostQuery,
		HighlightsBaseURL: baseURL,
		RemainingSlots:    remainingSlots,
		HideLegCountBar:   remainingSlots == 1,
		Legs:              legs,
		Parlays:           parlays,
	}
}

func legHighlightView(
	h board.LegHighlight,
	homeBook string,
	slipID int64,
	from string,
	games map[string]board.GameCard,
) LegHighlightView {
	line := ""
	if h.Row.Line != nil {
		line = formatFloat(*h.Row.Line)
	}
	sel := db.SelectionKey{
		GameID:     h.Row.GameID,
		MarketType: h.Row.Market,
		Team:       h.Row.Team,
		PlayerName: h.Row.PlayerName,
		PlayerID:   h.Row.PlayerID,
		Side:       h.Row.Side,
	}
	splitLine := splitLineBadge(h.Row.Market, h.Row.DK, h.Row.FD, h.Row.LinesDiffer, homeBook)
	if splitLine != nil {
		splitLine.From = from
	}
	view := LegHighlightView{
		GameID:             h.Row.GameID,
		Visual:             rowVisual(h.Row, games[h.Row.GameID]),
		Market:             h.Row.Market,
		Team:               h.Row.Team,
		PlayerName:         h.Row.PlayerName,
		PlayerID:           h.Row.PlayerID,
		Side:               h.Row.Side,
		Line:               line,
		Odds:               h.Row.Odds,
		Price:              formatOdds(h.Row.Odds),
		Text:               h.Row.Text,
		Review:             legReviewView(h.Report, from),
		SplitLine:          splitLine,
		Reason:             h.Reason,
		ResearchURL:        betResearchHrefWithLine(sel, from, slipID, h.Row.Line, h.Row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, from, slipID, h.Row.Line, h.Row.IsAlt),
	}
	view.PriceChance = newPriceChanceView(h.Row.Odds, h.Report.Hit)
	view.PriceChance.LiveKey = pickRowKey(view) + ":price"
	return view
}
