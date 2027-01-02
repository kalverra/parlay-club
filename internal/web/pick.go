package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// pickHandlers serves the focused pick board, slate, detail, dock, tray, swap,
// featured shelf, and signals routes.
type pickHandlers struct {
	baseHandlers
}

func (h *pickHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /slips/{id}/pick", h.pickBoard)
	mux.HandleFunc("GET /slips/{id}/pick/results", h.pickResults)
	mux.HandleFunc("GET /slips/{id}/pick/slate", h.pickSlate)
	mux.HandleFunc("GET /slips/{id}/pick/detail", h.pickDetail)
	mux.HandleFunc("GET /slips/{id}/pick/signals", h.signalsPage)
	mux.HandleFunc("GET /slips/{id}/pick/signals/list", h.signalsList)
	mux.HandleFunc("POST /slips/{id}/pick/refresh", h.pickRefresh)
	mux.HandleFunc("GET /slips/{id}/pick/swap", h.pickSwap)
	mux.HandleFunc("GET /slips/{id}/pick/dock", h.pickDock)
	mux.HandleFunc("GET /slips/{id}/pick/shelf", h.pickFeaturedShelf)
	mux.HandleFunc("GET /slips/{id}/tray", h.pickTray)
}

// PickPage is the focused pick board: the game slate, the open game's detail,
// and the dock with its tray sheet.
type PickPage struct {
	Page
	LiveURL       string
	SlipID        int64
	SlipName      string
	IsDraft       bool
	IsVersus      bool
	LegsPerMember int
	RulesSummary  string
	ChanceRule    string
	Boost         PickBoostBarView
	Body          PickBodyView
	Dock          PickDockView
	// FromBuild marks the unified /build entry point.
	FromBuild bool
}

// PickBodyView is the #pick-body partial: the slate and, when a game is open,
// its detail.
type PickBodyView struct {
	SlipID int64
	State  pickState
	Slate  PickSlateView
	Detail *PickDetailView
}

// PickChip is one filter or sort link.
type PickChip struct {
	Value   string
	Label   string
	Href    string
	PushURL string
	Count   int
	Active  bool
}

// PickRowView is one selection a person can add, remove, or swap.
type PickRowView struct {
	SlipID     int64
	GameID     string
	Market     string
	Team       string
	PlayerName string
	PlayerID   string
	Side       string
	Line       string
	Odds       int
	Price      string
	// TeamLogo and CellText carry a game-line cell's identity: the logo takes
	// the team's place and CellText is the label without the team.
	TeamLogo           string
	CellText           string
	PriceChance        PriceChanceView
	Text               string
	PickID             int64
	UpdateID           int64
	AtLimit            bool
	SwapURL            string
	AddSheetURL        string
	ResearchURL        string
	ResearchPreviewURL string
	ComboWarning       string
	SplitLine          *SplitLineParts
	Movement           *LineMovementView
	CanRefresh         bool
	FromDetail         bool
	FromMarket         bool
	IsAlt              bool
	OutsideRules       bool
	OutsideRulesLabel  string
	HasStatsEdge       bool
	Review             LegReviewView
}

// VersusTicketChanceView tracks a player's combined Hit chance against a
// Versus ticket-rule target band in the dock and tray.
type VersusTicketChanceView struct {
	Show         bool
	CurrentPct   int
	HasCurrent   bool
	RulesSummary string
	InBounds     bool
	Complete     bool
	Label        string
}

// LegRefreshView carries the current board fields needed to sync a drifted leg
// to the latest line and price with one tap.
type LegRefreshView struct {
	GameID     string
	Market     string
	Team       string
	PlayerName string
	PlayerID   string
	Side       string
	Line       string
	Odds       int
}

// SwapChancePreviewView is the before/after hit-chance preview when swapping
// out one leg in the pick-swap sheet.
type SwapChancePreviewView struct {
	BeforePercent string
	AfterPercent  string
	BeforeBand    int
	AfterBand     int
	BeforeProbPct float64
	AfterProbPct  float64
	DeltaLeftPct  float64
	DeltaWidthPct float64
	Improves      bool
}

// PickSwapView is the bottom sheet that swaps one leg for a new pick.
type PickSwapView struct {
	SlipID      int64
	Text        string
	Target      string
	From        string
	Fields      PickRowView
	Legs        []TrayLegView
	State       pickState
	StateFields []PickHiddenField
}

func pickLegLimit(slip db.Slip) int {
	if slip.Status == db.SlipDraft {
		return slips.MaxDraftLegs
	}
	return slip.LegsPerMember
}

// pickBoard shows the focused pick screen.
func (h *pickHandlers) pickBoard(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	state.Build = false
	if err := h.kickPickIfOpen(r.Context(), slip, state.Query, true); err != nil {
		h.serverError(w, err)
		return
	}
	data, err := h.pickPageData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if r.URL.Query().Get("boost_open") == "1" {
		data.Boost.Open = true
	}
	title := "Pick"
	back := backLink("/slips/" + strconv.FormatInt(slip.ID, 10))
	if slip.Status == db.SlipDraft {
		title = "Build a slip"
		back = backLink(groupWeekHref(slip.GroupID))
	}
	page := h.pageForGroup(r, title, slip.GroupID)
	page.Tab = ""
	page.Wide = true
	page.Back = back
	page.Search = searchContextForRequest(r, slip.ID, false)
	data.Page = page
	h.renderPageCtx(r.Context(), w, "pick", data)
}

// pickResults returns the #pick-body partial for HTMX filters, game switches,
// and sorts.
func (h *pickHandlers) pickResults(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	if err := h.kickPickIfOpen(r.Context(), slip, state.Query, false); err != nil {
		h.serverError(w, err)
		return
	}
	boostSync := r.URL.Query().Get("boost_sync") == "1"
	data, err := h.pickPageDataWithOptions(r.Context(), slip, state, boostSync)
	if err != nil {
		h.serverError(w, err)
		return
	}
	// A search or filter swap replaces the body, so the browser should carry the
	// full page URL rather than the partial URL the request used.
	w.Header().Set("Hx-Push-Url", data.Body.State.PageURL(slip.ID))
	h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
	if boostSync && data.Boost.Show {
		data.Boost.OOB = true
		data.Boost.Open = false
		h.renderPartialCtx(r.Context(), w, "pick-boost-bar", data.Boost)
		h.renderPartialCtx(r.Context(), w, "pick-tray-boost-trigger", data.Boost)
		h.renderPartialCtx(r.Context(), w, "pick-boost-dialog", data.Boost)
		data.Dock.OOB = true
		h.renderPartialCtx(r.Context(), w, "pick-dock", data.Dock)
	}
}

// pickSlate returns the slate alone, so a live board signal refreshes the game
// cards without touching the open game's tab or sort.
func (h *pickHandlers) pickSlate(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	slate, err := h.pickSlateData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartialCtx(r.Context(), w, "pick-slate", slate)
}

// pickDetail returns the #pick-detail partial for a tab or sort change. It
// leaves the slate alone, so its scroll and the open game stay put.
func (h *pickHandlers) pickDetail(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	if err := h.kickPickIfOpen(r.Context(), slip, state.Query, false); err != nil {
		h.serverError(w, err)
		return
	}
	detail, ok, err := h.pickDetailData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		h.renderPartialCtx(r.Context(), w, "pick-detail-empty", nil)
		return
	}
	// The tab and sort live in the detail's URL. Swap them out of band so the
	// next pick mutation keeps the tab.
	detail.OOB = true
	h.renderPartialCtx(r.Context(), w, "pick-detail", detail)
}

// pickRefresh triggers a manual pick-time odds refresh on an open slip and
// returns the updated #pick-body partial.
func (h *pickHandlers) pickRefresh(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if !slip.Status.IsEditable() {
		h.respondError(w, slips.ErrSlipNotOpen)
		return
	}
	if err := r.ParseForm(); err != nil {
		h.writeFormError(w, "Bad form")
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	if h.deps.Refresh != nil {
		hasUpcoming, gameUpcoming, err := h.syncPickScope(r.Context(), slip, state.GameID, state.Now)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if hasUpcoming {
			refreshGameID := ""
			if gameUpcoming {
				refreshGameID = state.GameID
			}
			if err := h.deps.Refresh.ForcePickRefresh(r.Context(), slip.WeekID, refreshGameID); err != nil {
				h.deps.Logger.Warn().
					Err(err).
					Int64("slip_id", slip.ID).
					Str("game_id", refreshGameID).
					Msg("force pick refresh")
			}
		}
	}
	data, err := h.pickPageDataWithOptions(r.Context(), slip, state, false)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
}

// kickPickIfOpen starts a background pick-time odds refresh when slip is OPEN
// and upcoming games remain in its scope, while the response renders from cached
// rows. When kickLines is false, it refreshes only when an upcoming game is
// selected.
func (h *pickHandlers) kickPickIfOpen(ctx context.Context, slip db.Slip, q board.Query, kickLines bool) error {
	if h.deps.Refresh == nil || !slip.Status.IsEditable() {
		return nil
	}
	if !kickLines && q.GameID == "" {
		return nil
	}
	hasUpcoming, gameUpcoming, err := h.syncPickScope(ctx, slip, q.GameID, q.Now)
	if err != nil {
		return err
	}
	if gameUpcoming {
		h.deps.Refresh.KickPickGame(ctx, slip.WeekID, q.GameID)
		return nil
	}
	if kickLines && hasUpcoming {
		h.deps.Refresh.KickPickLines(ctx, slip.WeekID)
	}
	return nil
}

// syncPickScope reports whether slip has any upcoming game in its slate scope
// and whether gameID itself is an upcoming game in that scope.
func (h *pickHandlers) syncPickScope(
	ctx context.Context,
	slip db.Slip,
	gameID string,
	now time.Time,
) (hasUpcoming, gameUpcoming bool, err error) {
	if !slip.Status.IsEditable() || h.deps.Store == nil {
		return false, false, nil
	}
	allGames, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return false, false, err
	}
	games := slips.FilterGamesForSlip(allGames, slip)
	for _, game := range games {
		if now.Before(game.Kickoff) {
			hasUpcoming = true
			if gameID != "" && game.ID == gameID {
				gameUpcoming = true
			}
		}
	}
	return hasUpcoming, gameUpcoming, nil
}

// pickTray returns the tray partial for the dock's sheet.
func (h *pickHandlers) pickTray(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	dock, err := h.pickDockDataWithBoost(r.Context(), slip, state.Boost)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartial(w, "pick-tray", dock)
}

// pickDock returns the fixed dock partial, so a leg change updates the count
// and the combined price without a page reload.
func (h *pickHandlers) pickDock(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	dock, err := h.pickDockDataWithBoost(r.Context(), slip, state.Boost)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartialCtx(r.Context(), w, "pick-dock", dock)
}

// pickSwap shows the swap sheet for one unpicked row.
func (h *pickHandlers) pickSwap(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	dock, err := h.pickDockData(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	q := r.URL.Query()
	fields := PickRowView{
		SlipID:     slip.ID,
		GameID:     q.Get("game_id"),
		Market:     q.Get("market"),
		Team:       q.Get("team"),
		PlayerName: q.Get("player_name"),
		PlayerID:   q.Get("player_id"),
		Side:       q.Get("side"),
		Line:       q.Get("line"),
		IsAlt:      parseBoolFormValue(q.Get("is_alt")),
		Odds:       intFromString(q.Get("odds")),
		Text:       q.Get("text"),
	}
	candidateChance, err := h.swapCandidateHitChance(r.Context(), fields)
	if err != nil {
		h.serverError(w, err)
		return
	}
	beforeProb := dock.Breakdown.FairCombinedProb
	beforePercent := dock.Breakdown.CombinedPercent
	beforeBand := dock.Breakdown.Band

	allSwapLegs := make([]TrayLegView, 0, len(dock.Legs)+len(dock.CrewLegs))
	allSwapLegs = append(allSwapLegs, dock.Legs...)
	allSwapLegs = append(allSwapLegs, dock.CrewLegs...)

	// Only unlocked legs can be swapped out. A kicked-off leg stays visible in
	// the tray, but it is not a choice here.
	legs := make([]TrayLegView, 0, len(dock.Legs))
	for _, leg := range dock.Legs {
		if !leg.Locked {
			leg.SwapPreview = buildSwapChancePreview(
				leg.ID,
				allSwapLegs,
				beforeProb,
				beforePercent,
				beforeBand,
				candidateChance.Prob,
			)
			legs = append(legs, leg)
		}
	}
	state := parsePickState(r, slip, h.deps.now())
	view := PickSwapView{
		SlipID:      slip.ID,
		Text:        q.Get("text"),
		Legs:        legs,
		State:       state,
		StateFields: state.HiddenFields(),
	}
	view.Fields = fields
	if state.GroupBy == board.GroupByGrade {
		view.From = "detail"
		view.Target = "#pick-detail"
	} else {
		view.From = "board"
		view.Target = "#" + pickLineID(
			view.Fields.GameID,
			view.Fields.Market,
			view.Fields.Team,
			view.Fields.PlayerName,
			floatPointer(view.Fields.Line),
		)
	}
	h.renderPartial(w, "pick-swap", view)
}

// swapCandidateHitChance resolves the candidate line against that game's
// cached odds, so its preview chance follows the same seam as a reviewed leg.
func (h *pickHandlers) swapCandidateHitChance(
	ctx context.Context,
	fields PickRowView,
) (analyzer.HitChance, error) {
	leg := db.Leg{
		GameID:     db.OptionalString(fields.GameID),
		MarketType: strings.ToUpper(strings.TrimSpace(fields.Market)),
		Team:       db.OptionalString(fields.Team),
		PlayerName: db.OptionalString(fields.PlayerName),
		PlayerID:   db.OptionalString(fields.PlayerID),
		Side:       db.OptionalString(strings.ToUpper(strings.TrimSpace(fields.Side))),
		Line:       floatPointer(fields.Line),
		IsAlt:      fields.IsAlt,
		Odds:       fields.Odds,
	}
	var resolver *analyzer.FairProbResolver
	if fields.GameID != "" && h.deps.Store != nil {
		odds, err := h.deps.Store.OddsForGame(ctx, fields.GameID)
		if err != nil {
			return analyzer.HitChance{}, err
		}
		resolver = analyzer.NewFairProbResolver(odds)
	}
	return resolver.HitChance(leg), nil
}

// pickPageData loads and shapes one board request.
func (h *pickHandlers) pickPageData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickPage, error) {
	return h.pickPageDataWithOptions(ctx, slip, state, true)
}

func (h *pickHandlers) pickPageDataWithOptions(
	ctx context.Context,
	slip db.Slip,
	state pickState,
	includeDock bool,
) (PickPage, error) {
	user, homeBook, q := h.pickViewer(ctx, state.Query)
	state.Query = q
	now := q.Now
	dbStart := time.Now()
	view, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	if err != nil {
		return PickPage{}, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(view.Games))
	if err != nil {
		return PickPage{}, err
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
		WithSignals: slip.Status.IsEditable(),
	})
	if err != nil {
		return PickPage{}, err
	}
	rows := loaded.Rows
	if !slip.Status.IsEditable() && len(rows) > 0 {
		odds, err := h.deps.Store.OddsForWeek(ctx, slip.WeekID)
		if err != nil {
			return PickPage{}, err
		}
		fillReadOnlyRowHitChances(rows, odds)
	}
	boardGames := loaded.Games
	boardStats := loaded.Stats
	AddBoardTiming(ctx, time.Since(boardStart))

	var dock PickDockView
	if includeDock {
		dock, err = h.dockFromWithSignals(ctx, view, rows, boardGames, boardStats, homeBook, now)
		if err != nil {
			return PickPage{}, err
		}
		attachDockBoost(&dock, state.Boost, view.Mine, rows)
	}

	slateStart := time.Now()
	slateModel := board.BuildSlate(view.Games, rows, roster, state.ForSlate().Query)
	slate := buildPickSlate(slip, slateModel, rows, homeBook, state)
	state.GameID = slateModel.ResolvedGameID

	remainingSlots := max(pickLegLimit(slip)-len(view.Mine), 0)
	atLimit := remainingSlots == 0
	if slateModel.OpenGame == nil {
		slate.WeekShelf = buildFeaturedWeekShelf(featuredShelfInput{
			Slip:           slip,
			View:           &view,
			Games:          view.Games,
			Rows:           rows,
			BoardGames:     boardGames,
			BoardStats:     boardStats,
			HomeBook:       homeBook,
			Now:            now,
			RemainingSlots: remainingSlots,
			RiskMode:       state.riskMode(),
			Boost:          state.Boost,
			State:          state,
		}, h.featuredStarterLoader())
	}
	AddBoardTiming(ctx, time.Since(slateStart))
	body := PickBodyView{
		SlipID: slip.ID,
		State:  state,
		Slate:  slate,
	}
	if slateModel.OpenGame != nil {
		gamesByID := make(map[string]db.Game, len(view.Games))
		for _, game := range view.Games {
			gamesByID[game.ID] = game
		}
		game := gamesByID[slateModel.OpenGame.ID]
		var preloadedSignals *board.BoardSignals
		if slip.Status.IsEditable() {
			sig := boardSignalsFromPreloaded(view.Visible, roster, loaded.TeamEPA, loaded.PlayerUsage)
			preloadedSignals = &sig
		}
		detail := h.buildPickDetail(
			ctx, slip, game, *slateModel.OpenGame, rows, view.Visible, view.Mine, state, now,
			atLimit, remainingSlots, boardGames, boardStats, homeBook, preloadedSignals,
		)
		body.Detail = &detail
		body.State = detail.State
		body.Slate.StateFields = detail.StateFields
	}
	body.Slate.Detail = body.Detail != nil
	boost := buildPickBoostBar(slip, body.State, view.Games, false, false)
	body.Slate.Boost = boost
	isDraft := slip.Status == db.SlipDraft
	slipName := slip.Name
	if isDraft {
		slipName = "Build a slip"
	}
	return PickPage{
		LiveURL:       pickLiveURL(slip),
		SlipID:        slip.ID,
		SlipName:      slipName,
		IsDraft:       isDraft,
		IsVersus:      slip.Mode.IsVersus() && !isDraft,
		LegsPerMember: pickLegLimit(slip),
		RulesSummary:  slips.VersusRuleSummary(slip.Rules),
		ChanceRule:    string(slip.Rules.ChanceRule),
		Boost:         boost,
		Body:          body,
		Dock:          dock,
	}, nil
}

// pickSlateData loads only the slate for pickSlate, skipping dockFrom and Detail.
func (h *pickHandlers) pickSlateData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickSlateView, error) {
	user, homeBook, q := h.pickViewer(ctx, state.Query)
	state.Query = q
	now := q.Now
	dbStart := time.Now()
	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesAlways)
	if err != nil {
		return PickSlateView{}, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(picks.Games))
	if err != nil {
		return PickSlateView{}, err
	}
	AddDBTiming(ctx, time.Since(dbStart))

	boardStart := time.Now()
	loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:      slip.WeekID,
		AllGames:    picks.WeekGames,
		Games:       picks.Games,
		Roster:      roster,
		HomeBook:    homeBook,
		Mine:        picks.Mine,
		Now:         now,
		WithSignals: slip.Status.IsEditable(),
	})
	if err != nil {
		return PickSlateView{}, err
	}
	rows := loaded.Rows
	boardGames := loaded.Games
	boardStats := loaded.Stats
	slateModel := board.BuildSlate(picks.Games, rows, roster, state.ForSlate().Query)
	slate := buildPickSlate(
		slip,
		slateModel,
		rows,
		homeBook,
		state,
	)
	boostState := state
	boostState.GameID = slateModel.ResolvedGameID
	slate.Boost = buildPickBoostBar(slip, boostState, picks.Games, false, false)
	remainingSlots := max(pickLegLimit(slip)-len(picks.Mine), 0)
	if slateModel.ResolvedGameID == "" {
		shelfState := state
		shelfState.GameID = ""
		slate.WeekShelf = buildFeaturedWeekShelf(featuredShelfInput{
			Slip:           slip,
			View:           &slips.View{Picks: picks},
			Games:          picks.Games,
			Rows:           rows,
			BoardGames:     boardGames,
			BoardStats:     boardStats,
			HomeBook:       homeBook,
			Now:            now,
			RemainingSlots: remainingSlots,
			RiskMode:       state.riskMode(),
			Boost:          state.Boost,
			State:          shelfState,
		}, h.featuredStarterLoader())
	}
	AddBoardTiming(ctx, time.Since(boardStart))
	return slate, nil
}

// pickDetailData loads only the open game's odds and roster for pickDetail.
func (h *pickHandlers) pickDetailData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickDetailView, bool, error) {
	if state.GameID == "" {
		return PickDetailView{}, false, nil
	}
	user, homeBook, q := h.pickViewer(ctx, state.Query)
	state.Query = q
	now := q.Now
	dbStart := time.Now()
	game, err := h.deps.Store.GameByID(ctx, state.GameID)
	if errors.Is(err, db.ErrGameNotFound) {
		return PickDetailView{}, false, nil
	}
	if err != nil {
		return PickDetailView{}, false, err
	}
	if game.WeekID != slip.WeekID || len(slips.FilterGamesForSlip([]db.Game{game}, slip)) == 0 {
		return PickDetailView{}, false, nil
	}

	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesWithLegs)
	if err != nil {
		return PickDetailView{}, false, err
	}
	AddDBTiming(ctx, time.Since(dbStart))

	boardStart := time.Now()
	loaded, err := h.deps.Board.LoadGame(ctx, board.GameRequest{
		Game:        &game,
		HomeBook:    homeBook,
		Mine:        picks.Mine,
		Now:         now,
		IncludeAlts: state.GroupBy != board.GroupByGrade,
		WithSignals: slip.Status.IsEditable(),
		SignalGames: gamesReferencedByLegs(picks.Games, picks.Visible),
		SlipLegs:    picks.Visible,
	})
	if err != nil {
		return PickDetailView{}, false, err
	}
	rows := loaded.Rows
	if !slip.Status.IsEditable() && len(rows) > 0 {
		fillReadOnlyRowHitChances(rows, loaded.Odds)
	}
	openCards := board.Slates([]db.Game{game}, rows, loaded.Roster, board.Query{Window: state.Window, Now: now})
	AddBoardTiming(ctx, time.Since(boardStart))
	if len(openCards) == 0 {
		return PickDetailView{}, false, nil
	}

	remainingSlots := max(pickLegLimit(slip)-len(picks.Mine), 0)
	atLimit := remainingSlots == 0
	signals := boardSignalsFromPreloaded(picks.Visible, loaded.Roster, loaded.TeamEPA, loaded.PlayerUsage)
	detail := h.buildPickDetail(
		ctx, slip, game, openCards[0], rows, picks.Visible, picks.Mine, state, now,
		atLimit, remainingSlots, loaded.Games, loaded.Stats, homeBook, &signals,
	)
	return detail, true, nil
}

// fillReadOnlyRowHitChances resolves the pre-game Hit chance for rows on a
// locked or graded board, where the board loader skips full signals to save
// work. It uses the same analyzer seam as ReviewSlip against cached week odds.
func fillReadOnlyRowHitChances(rows []board.Row, odds []db.Odds) {
	if len(rows) == 0 {
		return
	}
	resolver := analyzer.NewFairProbResolver(odds)
	for i := range rows {
		rows[i].Report.Hit = boardRowHitChance(rows[i], resolver)
	}
}

// boardRowHitChance reads a scored row's chance, resolving it from cached odds
// through the shared seam when the loader did not grade the row.
func boardRowHitChance(row board.Row, resolver *analyzer.FairProbResolver) analyzer.HitChance {
	if row.Report.Hit.Percent != "" {
		return row.Report.Hit
	}
	if row.Odds == 0 || row.GameID == "" || row.Market == "" || row.Market == "OTHER" {
		return analyzer.HitChance{}
	}
	return resolver.HitChance(dbLegFromBoardRow(row))
}

func dbLegFromBoardRow(row board.Row) db.Leg {
	return db.Leg{
		GameID:     db.OptionalString(row.GameID),
		MarketType: strings.ToUpper(strings.TrimSpace(row.Market)),
		Team:       db.OptionalString(row.Team),
		PlayerName: db.OptionalString(row.PlayerName),
		PlayerID:   db.OptionalString(row.PlayerID),
		Side:       db.OptionalString(strings.ToUpper(strings.TrimSpace(row.Side))),
		Line:       row.Line,
		IsAlt:      row.IsAlt,
		Odds:       row.Odds,
	}
}

func (h *pickHandlers) pickViewer(ctx context.Context, q board.Query) (db.User, string, board.Query) {
	user, _ := h.user(ctx)
	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	if q.Now.IsZero() {
		q.Now = h.deps.now()
	}
	return user, homeBook, q
}
