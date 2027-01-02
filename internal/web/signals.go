package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/signals"
	"github.com/kalverra/parlay-club/internal/slips"
)

const (
	signalsDefaultLimit = 25
	signalsLimitStep    = 25
	signalsMaxLimit     = 1000
)

// SignalsPage is the dedicated signal screen for one slip: its tabs, filters,
// sorted leg list, empty states, and the shared dock and tray sheet.
type SignalsPage struct {
	Page
	SlipID      int64
	SlipName    string
	IsDraft     bool
	FromBuild   bool
	StateFields []PickHiddenField
	Body        SignalsBodyView
	Dock        PickDockView
	// Boost stays hidden on this screen: its form swaps #pick-body, which this
	// page does not render. The goal still rides along in #pick-state.
	Boost PickBoostBarView
}

// SignalsBodyView is the #signals-body partial: tabs, filters, the note, rows,
// "Show more", and empty states.
type SignalsBodyView struct {
	State           signalsState
	StateFields     []PickHiddenField
	RefreshURL      string
	Tabs            []PickChip
	Markets         []PickChip
	Games           []PickChip
	Cues            []PickChip
	Windows         []PickChip
	Sorts           []PickChip
	FiltersActive   bool
	FiltersSummary  string
	Note            SignalsNoteView
	Rows            []SignalRowView
	Groups          []SignalRowGroup
	HasMore         bool
	ShowMoreHref    string
	ShowMorePushURL string
	ClearHref       string
	ClearPushURL    string
	NoLines         bool
	SignalEmpty     bool
	FilteredEmpty   bool
	EmptyLine       string
}

// SignalsNoteView is the one-line term tip, short caveat, and optional slip-full
// badge above the leg list.
type SignalsNoteView struct {
	Tip      TermTipView
	Caveat   string
	SlipFull bool
}

// SignalCueChip is one scannable cue pill behind a Promising Picks row.
type SignalCueChip struct {
	Kind       string
	Short      string
	Label      string
	Title      string
	Qualifying bool
}

// SignalRowGroup clusters Promising Picks rows by their lead story angle.
type SignalRowGroup struct {
	StoryKey string
	Label    string
	Count    int
	Rows     []SignalRowView
}

// SignalRowView is one matching leg: its research link, price and Hit chance,
// matchup, reason line, and add control.
type SignalRowView struct {
	SlipID int64
	PickID int64
	// Visual is the leg's identity picture.
	Visual             LegVisual
	GameID             string
	Market             string
	Team               string
	PlayerName         string
	PlayerID           string
	Side               string
	Line               string
	Odds               int
	IsAlt              bool
	Text               string
	Matchup            string
	Reason             string
	StoryKind          signals.StoryKind
	StoryLabel         string
	CueCount           int
	Cues               []SignalCueChip
	ResearchURL        string
	ResearchPreviewURL string
	AddSheetURL        string
	PriceChance        PriceChanceView
	From               string
	CanAdd             bool
	Added              bool
	OutsideRules       bool
	OutsideRulesLabel  string
	BelowBoostFloor    bool
	BoostFloorLabel    string
	BoostGameMatch     bool
	SlipFitKind        string
	SlipFitLabel       string
	SlipFitTitle       string
}

// signalsState wraps a pickState for the board state the Signals screen keeps
// (window, risk, Build, and Boost goal), clears its game and detail fields,
// and owns the Signals screen's own query parameters.
type signalsState struct {
	pick   pickState
	Signal board.SignalFilter
	Story  signals.StoryKind
	Market board.Category
	GameID string
	Cue    board.StatsCueKind
	Sort   board.SignalSort
	Limit  int
}

func parseSignalsState(r *http.Request, slip db.Slip, now time.Time) signalsState {
	base := signalsBoardPickState(parsePickState(r, slip, now))
	return signalsState{
		pick:   base,
		Signal: signalsSignal(signalsParam(r, "sig")),
		Story:  signals.ParseStoryKind(signalsParam(r, "story")),
		Market: signalsMarket(signalsParam(r, "mk")),
		GameID: strings.TrimSpace(signalsParam(r, "gm")),
		Cue:    board.ParseStatsCueKind(signalsParam(r, "cue")),
		Sort:   board.ParseSignalSort(signalsParam(r, "by")),
		Limit:  parseSignalsLimit(signalsParam(r, "n")),
	}.normalized()
}

func signalsParam(r *http.Request, key string) string {
	if raw := r.URL.Query().Get(key); raw != "" {
		return raw
	}
	if r.PostForm != nil {
		return r.PostForm.Get(key)
	}
	return ""
}

func signalsBoardPickState(base pickState) pickState {
	base.Q = ""
	base.GroupBy = ""
	base.Category = ""
	base.Team = ""
	base.Sort = ""
	base.GameID = ""
	base.Eligible = false
	base.Promising = false
	return base
}

func signalsSignal(raw string) board.SignalFilter {
	switch signal := board.ParseSignalFilter(raw); signal {
	case board.SignalEV, board.SignalStats:
		return signal
	default:
		return board.SignalStats
	}
}

func signalsMarket(raw string) board.Category {
	category := board.Category(strings.ToLower(strings.TrimSpace(raw)))
	if category == board.CategoryTeamTotals {
		return board.CategoryLines
	}
	if !knownCategory(category) {
		return ""
	}
	return category
}

func parseSignalsLimit(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return signalsDefaultLimit
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return signalsDefaultLimit
	}
	return normalizeSignalsLimit(n)
}

func normalizeSignalsLimit(n int) int {
	if n <= 0 {
		return signalsDefaultLimit
	}
	if n >= signalsMaxLimit {
		return signalsMaxLimit
	}
	return ((n + signalsLimitStep - 1) / signalsLimitStep) * signalsLimitStep
}

func (s signalsState) normalized() signalsState {
	s.Signal = signalsSignal(string(s.Signal))
	s.Market = signalsMarket(string(s.Market))
	if s.Signal == board.SignalStats {
		s.Story = signals.ParseStoryKind(string(s.Story))
		s.Cue = board.ParseStatsCueKind(string(s.Cue))
	} else {
		s.Story = ""
		s.Cue = ""
	}
	s.Sort = board.ParseSignalSort(string(s.Sort))
	s.Limit = normalizeSignalsLimit(s.Limit)
	s.pick = signalsBoardPickState(s.pick)
	return s
}

func (s signalsState) WithSignal(signal board.SignalFilter) signalsState {
	s.Signal = signalsSignal(string(signal))
	s.Story = ""
	s.Market = ""
	s.Cue = ""
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithStory(story signals.StoryKind) signalsState {
	s.Signal = board.SignalStats
	s.Story = signals.ParseStoryKind(string(story))
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithCue(cue board.StatsCueKind) signalsState {
	s.Cue = board.ParseStatsCueKind(string(cue))
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithMarket(category board.Category) signalsState {
	s.Market = signalsMarket(string(category))
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithGame(gameID string) signalsState {
	s.GameID = strings.TrimSpace(gameID)
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithWindow(window board.Window) signalsState {
	s.pick = s.pick.With(fieldWindow, string(window))
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithSort(sort board.SignalSort) signalsState {
	s.Sort = board.ParseSignalSort(string(sort))
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) WithMore() signalsState {
	s.Limit = normalizeSignalsLimit(s.Limit + signalsLimitStep)
	return s.normalized()
}

func (s signalsState) WithClearFilters() signalsState {
	s.Story = ""
	s.Market = ""
	s.GameID = ""
	s.Cue = ""
	s.pick = s.pick.With(fieldWindow, "")
	s.Sort = board.SignalSortStrength
	s.Limit = signalsDefaultLimit
	return s.normalized()
}

func (s signalsState) BackURL(slipID int64) string {
	return s.pick.PageURL(slipID)
}

func (s signalsState) PageURL(slipID int64) string {
	return s.encodeURL(fmt.Sprintf("/slips/%d/pick/signals", slipID))
}

func (s signalsState) ListURL(slipID int64) string {
	return s.encodeURL(fmt.Sprintf("/slips/%d/pick/signals/list", slipID))
}

func (s signalsState) encodeURL(base string) string {
	values := s.values()
	if encoded := values.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func (s signalsState) values() url.Values {
	s = s.normalized()
	values := url.Values{}
	for _, field := range pickFields {
		if !isSignalsBoardField(field.field) {
			continue
		}
		if value := field.get(s.pick); value != "" {
			values.Set(field.param, value)
		}
	}
	values.Set("sig", string(s.Signal))
	if s.Story != "" {
		values.Set("story", string(s.Story))
	}
	if s.Market != "" {
		values.Set("mk", string(s.Market))
	}
	if s.GameID != "" {
		values.Set("gm", s.GameID)
	}
	if s.Cue != "" {
		values.Set("cue", string(s.Cue))
	}
	if s.Sort != board.SignalSortStrength {
		values.Set("by", string(s.Sort))
	}
	if s.Limit > signalsDefaultLimit {
		values.Set("n", strconv.Itoa(s.Limit))
	}
	return values
}

func isSignalsBoardField(field pickField) bool {
	return field == fieldWindow || field == fieldRisk || field == fieldBuild || isBoostField(field)
}

func (s signalsState) HiddenFields() []PickHiddenField {
	s = s.normalized()
	fields := make([]PickHiddenField, 0, len(pickFields))
	for _, field := range pickFields {
		if !isSignalsBoardField(field.field) {
			continue
		}
		fields = append(fields, PickHiddenField{
			Name:  field.param,
			Value: field.get(s.pick),
		})
	}
	fields = append(fields,
		PickHiddenField{Name: "sig", Value: string(s.Signal)},
		PickHiddenField{Name: "story", Value: string(s.Story)},
		PickHiddenField{Name: "mk", Value: string(s.Market)},
		PickHiddenField{Name: "gm", Value: s.GameID},
		PickHiddenField{Name: "cue", Value: string(s.Cue)},
		PickHiddenField{Name: "by", Value: string(s.Sort)},
		PickHiddenField{Name: "n", Value: strconv.Itoa(s.Limit)},
	)
	return fields
}

// signalsPage renders the full Signals screen, or sends a locked or graded
// slip back to its pick board where it has no scored rows.
func (h *pickHandlers) signalsPage(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if !slip.Status.IsEditable() {
		h.redirect(w, r, signalsPickBoardURL(slip.ID))
		return
	}
	state := parseSignalsState(r, slip, h.deps.now())
	data, err := h.signalsPageData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	page := h.pageForGroup(r, "Signals", slip.GroupID)
	page.Tab = ""
	if state.pick.Build {
		page.Tab = TabResearch
	}
	page.Back = backLink(state.BackURL(slip.ID))
	page.Search = searchContextForRequest(r, slip.ID, state.pick.Build)
	data.Page = page
	h.renderPageCtx(r.Context(), w, "signals", data)
}

// signalsList renders the #signals-body partial for tab, filter, sort, and
// "Show more" swaps.
func (h *pickHandlers) signalsList(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if !slip.Status.IsEditable() {
		h.redirect(w, r, signalsPickBoardURL(slip.ID))
		return
	}
	state := parseSignalsState(r, slip, h.deps.now())
	body, err := h.signalsBody(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	// The body refetches itself after a tray change, which must not push a
	// history entry; only a tab, filter, sort, or "Show more" link does.
	if r.Header.Get("Hx-Trigger") != "signals-body" {
		w.Header().Set("Hx-Push-Url", body.State.PageURL(slip.ID))
	}
	h.renderPartialCtx(r.Context(), w, "signals-body", body)
}

func signalsPickBoardURL(slipID int64) string {
	return fmt.Sprintf("/slips/%d/pick", slipID)
}

// renderSignalsAddedLeg answers a from=signals add with just that row marked
// Added, so it stays put under a second tap. When the slip is now full, or the
// new leg is not a row on this board, it answers with the whole body instead.
func (h *pickHandlers) renderSignalsAddedLeg(
	w http.ResponseWriter,
	r *http.Request,
	slip db.Slip,
	created db.Leg,
) {
	state := parseSignalsState(r, slip, h.deps.now())
	state, loaded, err := h.loadSignals(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
	remainingSlots := max(pickLegLimit(slip)-len(loaded.picks.Mine), 0)
	row, found := signalPickedRow(loaded.rows, created.ID)
	if remainingSlots == 0 || !found {
		w.Header().Set("Hx-Retarget", "#signals-body")
		h.renderPartialCtx(r.Context(), w, "signals-body", buildSignalsBody(slip, state, loaded))
		return
	}
	matchups := featuredMatchups(loaded.picks.Games)
	reason := board.SignalReasonFor(state.Signal, row, loaded.games, loaded.stats)
	slipLegsByGame := signalsSlipLegsByGame(loaded.picks.Visible)
	view := signalRowView(
		state,
		slip,
		row,
		reason,
		matchups,
		signalsGamesByID(loaded.picks.Games),
		state.PageURL(slip.ID),
		remainingSlots,
		slipLegsByGame[row.GameID],
		loaded.games,
	)
	if signalsGrouped(state) {
		// Group header names the story once; clear row badge to avoid a duplicate pill.
		view.StoryLabel = ""
	}
	view.PickID = created.ID
	view.Added = true
	h.renderPartialCtx(r.Context(), w, "signal-row", view)
}

// renderSignalsRemovedLeg answers a from=signals delete with that row restored
// to its unpicked + Add state. When the leg no longer maps to a row on the
// current board, it retargets and refreshes #signals-body.
func (h *pickHandlers) renderSignalsRemovedLeg(
	w http.ResponseWriter,
	r *http.Request,
	slip db.Slip,
	removed db.Leg,
) {
	state := parseSignalsState(r, slip, h.deps.now())
	state, loaded, err := h.loadSignals(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
	row, found := signalRowForLeg(loaded.rows, removed)
	if !found {
		w.Header().Set("Hx-Retarget", "#signals-body")
		h.renderPartialCtx(r.Context(), w, "signals-body", buildSignalsBody(slip, state, loaded))
		return
	}
	remainingSlots := max(pickLegLimit(slip)-len(loaded.picks.Mine), 0)
	matchups := featuredMatchups(loaded.picks.Games)
	reason := board.SignalReasonFor(state.Signal, row, loaded.games, loaded.stats)
	slipLegsByGame := signalsSlipLegsByGame(loaded.picks.Visible)
	view := signalRowView(
		state,
		slip,
		row,
		reason,
		matchups,
		signalsGamesByID(loaded.picks.Games),
		state.PageURL(slip.ID),
		remainingSlots,
		slipLegsByGame[row.GameID],
		loaded.games,
	)
	if signalsGrouped(state) {
		view.StoryLabel = ""
	}
	view.Added = false
	view.PickID = 0
	h.renderPartialCtx(r.Context(), w, "signal-row", view)
}

func signalRowForLeg(rows []board.Row, leg db.Leg) (board.Row, bool) {
	key := db.SelectionKey{
		GameID:     db.StringValue(leg.GameID),
		MarketType: leg.MarketType,
		Team:       db.StringValue(leg.Team),
		PlayerName: db.StringValue(leg.PlayerName),
		PlayerID:   db.StringValue(leg.PlayerID),
		Side:       db.StringValue(leg.Side),
	}
	for _, row := range rows {
		rowKey := db.SelectionKey{
			GameID:     row.GameID,
			MarketType: row.Market,
			Team:       row.Team,
			PlayerName: row.PlayerName,
			PlayerID:   row.PlayerID,
			Side:       row.Side,
		}
		if !db.SameSelection(key, rowKey) || row.IsAlt != leg.IsAlt {
			continue
		}
		if (row.Line == nil) != (leg.Line == nil) {
			continue
		}
		if row.Line != nil && leg.Line != nil && math.Abs(*row.Line-*leg.Line) > 1e-6 {
			continue
		}
		return row, true
	}
	return board.Row{}, false
}

func signalPickedRow(rows []board.Row, legID int64) (board.Row, bool) {
	for _, row := range rows {
		if row.Picked == legID {
			return row, true
		}
	}
	return board.Row{}, false
}

func (h *pickHandlers) signalsPageData(
	ctx context.Context,
	slip db.Slip,
	state signalsState,
) (SignalsPage, error) {
	user, homeBook, q := h.pickViewer(ctx, state.pick.Query)
	state.pick.Query = q
	now := q.Now
	dbStart := time.Now()
	view, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	if err != nil {
		return SignalsPage{}, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(view.Games))
	if err != nil {
		return SignalsPage{}, err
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
		return SignalsPage{}, err
	}
	list := board.BuildSignalList(loaded.Rows, loaded.Games, loaded.Stats, board.SignalQuery{
		Signal:   state.Signal,
		Story:    state.Story,
		Window:   state.pick.Window,
		Category: state.Market,
		GameID:   state.GameID,
		Cue:      state.Cue,
		Sort:     state.Sort,
		Limit:    state.Limit,
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	if state.GameID != "" && list.Games[state.GameID] == 0 {
		state.GameID = ""
		state = state.normalized()
	}
	body := buildSignalsBody(slip, state, signalsLoaded{
		picks: view.Picks,
		rows:  loaded.Rows,
		games: loaded.Games,
		stats: loaded.Stats,
		list:  list,
	})
	dock, err := h.dockFromWithSignals(ctx, view, loaded.Rows, loaded.Games, loaded.Stats, homeBook, now)
	if err != nil {
		return SignalsPage{}, err
	}
	attachDockBoost(&dock, state.pick.Boost, view.Mine, loaded.Rows)
	isDraft := slip.Status == db.SlipDraft
	slipName := slip.Name
	if isDraft {
		slipName = "Build a slip"
	}
	return SignalsPage{
		SlipID:      slip.ID,
		SlipName:    slipName,
		IsDraft:     isDraft,
		FromBuild:   state.pick.Build,
		StateFields: state.pick.HiddenFields(),
		Body:        body,
		Dock:        dock,
	}, nil
}

type signalsLoaded struct {
	picks slips.Picks
	rows  []board.Row
	games map[string]analyzer.Game
	stats map[string]analyzer.PlayerStats
	list  board.SignalList
}

func (h *pickHandlers) loadSignals(
	ctx context.Context,
	slip db.Slip,
	state signalsState,
) (signalsState, signalsLoaded, error) {
	user, homeBook, q := h.pickViewer(ctx, state.pick.Query)
	state.pick.Query = q
	now := q.Now
	dbStart := time.Now()
	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesAlways)
	if err != nil {
		return state, signalsLoaded{}, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(picks.Games))
	if err != nil {
		return state, signalsLoaded{}, err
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
		return state, signalsLoaded{}, err
	}
	list := board.BuildSignalList(loaded.Rows, loaded.Games, loaded.Stats, board.SignalQuery{
		Signal:   state.Signal,
		Story:    state.Story,
		Window:   state.pick.Window,
		Category: state.Market,
		GameID:   state.GameID,
		Cue:      state.Cue,
		Sort:     state.Sort,
		Limit:    state.Limit,
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	if state.GameID != "" && list.Games[state.GameID] == 0 {
		state.GameID = ""
		state = state.normalized()
	}
	return state, signalsLoaded{
		picks: picks,
		rows:  loaded.Rows,
		games: loaded.Games,
		stats: loaded.Stats,
		list:  list,
	}, nil
}

func (h *pickHandlers) signalsBody(
	ctx context.Context,
	slip db.Slip,
	state signalsState,
) (SignalsBodyView, error) {
	state, loaded, err := h.loadSignals(ctx, slip, state)
	if err != nil {
		return SignalsBodyView{}, err
	}
	return buildSignalsBody(slip, state, loaded), nil
}

func buildSignalsBody(slip db.Slip, state signalsState, loaded signalsLoaded) SignalsBodyView {
	list := loaded.list
	remainingSlots := max(pickLegLimit(slip)-len(loaded.picks.Mine), 0)
	matchups := featuredMatchups(loaded.picks.Games)
	gameLabels := signalsGameLabels(loaded.picks.Games, list.Games, matchups)
	pageURL := state.PageURL(slip.ID)

	rows := signalsRows(
		state,
		slip,
		list,
		matchups,
		signalsGamesByID(loaded.picks.Games),
		pageURL,
		remainingSlots,
		signalsSlipLegsByGame(loaded.picks.Visible),
		loaded.games,
	)
	body := SignalsBodyView{
		State:       state,
		StateFields: state.HiddenFields(),
		RefreshURL:  signalsRefreshURL(slip.ID),
		Tabs:        signalsTabs(state, slip.ID, list),
		Markets:     signalsMarketChips(state, slip.ID, list),
		Games:       signalsGameChips(state, slip.ID, gameLabels),
		Cues:        signalsCueChips(state, slip.ID, list),
		Windows:     signalsWindowChips(state, slip.ID, list),
		Sorts:       signalsSortChips(state, slip.ID),
		Note:        signalNoteView(state.Signal, pageURL, remainingSlots == 0),
		Rows:        rows,
		Groups:      signalsRowGroups(state, rows),
	}
	body.FiltersSummary, body.FiltersActive = signalsFilterSummary(state, gameLabels)
	body.HasMore = list.Total > len(body.Rows) && state.Limit < signalsMaxLimit
	if body.HasMore {
		next := state.WithMore()
		body.ShowMoreHref = next.ListURL(slip.ID)
		body.ShowMorePushURL = next.PageURL(slip.ID)
	}
	cleared := state.WithClearFilters()
	body.ClearHref = cleared.ListURL(slip.ID)
	body.ClearPushURL = cleared.PageURL(slip.ID)
	hasUpcoming := board.StartedCount(loaded.picks.Games, state.pick.Now) < len(loaded.picks.Games)
	fillSignalsEmptyState(&body, state, len(loaded.rows), len(body.Rows), hasUpcoming)
	return body
}

func signalsRefreshURL(slipID int64) string {
	return fmt.Sprintf("/slips/%d/pick/signals/list", slipID)
}

func signalsTabs(state signalsState, slipID int64, list board.SignalList) []PickChip {
	promisingCount := list.Counts[board.SignalStats]
	evCount := list.Counts[board.SignalEV]
	tabs := make([]PickChip, 0, len(signals.StoryOrder)+2)
	if promisingCount > 0 {
		if state.Signal == board.SignalStats {
			allState := state.WithStory("")
			tabs = append(
				tabs,
				signalsChip(allState, slipID, string(board.SignalStats), "All", promisingCount, state.Story == ""),
			)
			for _, kind := range signals.StoryOrder {
				n := list.StoryCounts[kind]
				if n == 0 && state.Story != kind {
					continue
				}
				tabs = append(tabs, signalsChip(
					state.WithStory(kind),
					slipID,
					"story:"+string(kind),
					signals.StoryLabel(kind),
					n,
					state.Story == kind,
				))
			}
		} else {
			tabs = append(tabs, signalsChip(
				state.WithSignal(board.SignalStats),
				slipID,
				string(board.SignalStats),
				board.SignalStats.Label(),
				promisingCount,
				false,
			))
		}
	}
	if evCount > 0 {
		tabs = append(tabs, signalsChip(
			state.WithSignal(board.SignalEV),
			slipID,
			string(board.SignalEV),
			board.SignalEV.Label(),
			evCount,
			state.Signal == board.SignalEV,
		))
	}
	return tabs
}

func signalsMarketChips(state signalsState, slipID int64, list board.SignalList) []PickChip {
	chips := []PickChip{
		signalsChip(state.WithMarket(""), slipID, "", "All", 0, state.Market == ""),
	}
	for _, category := range board.Categories {
		if category == board.CategoryTeamTotals {
			continue
		}
		count := list.Categories[category]
		if count == 0 {
			continue
		}
		chips = append(chips, signalsChip(
			state.WithMarket(category), slipID, string(category), category.Label(), count, state.Market == category,
		))
	}
	return chips
}

type signalGameLabel struct {
	ID      string
	Label   string
	Kickoff time.Time
}

func signalsGameLabels(games []db.Game, counts map[string]int, matchups map[string]string) []signalGameLabel {
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}
	labels := make([]signalGameLabel, 0, len(counts))
	for gameID, count := range counts {
		if count == 0 {
			continue
		}
		label := matchups[gameID]
		if label == "" {
			label = gameID
		}
		labels = append(labels, signalGameLabel{
			ID:      gameID,
			Label:   label,
			Kickoff: byID[gameID].Kickoff,
		})
	}
	slices.SortFunc(labels, func(left, right signalGameLabel) int {
		if c := left.Kickoff.Compare(right.Kickoff); c != 0 {
			return c
		}
		return strings.Compare(left.ID, right.ID)
	})
	return labels
}

func signalsGameChips(state signalsState, slipID int64, labels []signalGameLabel) []PickChip {
	chips := []PickChip{
		signalsChip(state.WithGame(""), slipID, "", "All", 0, state.GameID == ""),
	}
	for _, label := range labels {
		chips = append(chips, signalsChip(
			state.WithGame(label.ID), slipID, label.ID, label.Label, 0, state.GameID == label.ID,
		))
	}
	return chips
}

var signalCueOptions = []struct {
	Kind  board.StatsCueKind
	Label string
}{
	{board.StatsCueLastFive, "Last 5"},
	{board.StatsCueUsage, "Usage"},
	{board.StatsCueDefense, "Defense"},
	{board.StatsCueVacated, "Teammate out"},
	{board.StatsCueGameEnv, "Game script"},
	{board.StatsCueRedZone, "Red zone"},
	{board.StatsCueSeparation, "Separation"},
	{board.StatsCueRevenge, "Revenge"},
}

func signalsCueChips(state signalsState, slipID int64, list board.SignalList) []PickChip {
	if state.Signal != board.SignalStats || len(list.CueCounts) == 0 {
		return nil
	}
	chips := []PickChip{
		signalsChip(state.WithCue(""), slipID, "", "All", 0, state.Cue == ""),
	}
	for _, option := range signalCueOptions {
		count := list.CueCounts[option.Kind]
		if count == 0 && state.Cue != option.Kind {
			continue
		}
		chips = append(chips, signalsChip(
			state.WithCue(option.Kind), slipID, string(option.Kind), option.Label, count, state.Cue == option.Kind,
		))
	}
	return chips
}

func signalsGrouped(state signalsState) bool {
	return state.Signal == board.SignalStats && state.Story == "" && state.Sort == board.SignalSortStrength
}

func signalsRowGroups(state signalsState, rows []SignalRowView) []SignalRowGroup {
	if !signalsGrouped(state) || len(rows) == 0 {
		return nil
	}
	buckets := make(map[signals.StoryKind][]SignalRowView, len(signals.StoryOrder)+1)
	labels := make(map[signals.StoryKind]string, len(signals.StoryOrder)+1)
	for _, row := range rows {
		kind := row.StoryKind
		if kind != "" && labels[kind] == "" && row.StoryLabel != "" {
			labels[kind] = row.StoryLabel
		}
		// Header names the story once; clear row badge so cue pills get full width.
		row.StoryLabel = ""
		buckets[kind] = append(buckets[kind], row)
	}
	groups := make([]SignalRowGroup, 0, len(buckets))
	for _, kind := range signals.StoryOrder {
		items := buckets[kind]
		if len(items) == 0 {
			continue
		}
		label := labels[kind]
		if label == "" {
			label = string(kind)
		}
		groups = append(groups, SignalRowGroup{
			StoryKey: string(kind),
			Label:    label,
			Count:    len(items),
			Rows:     items,
		})
		delete(buckets, kind)
	}
	var unknown []signals.StoryKind
	for kind, items := range buckets {
		if kind == "" || len(items) == 0 {
			continue
		}
		unknown = append(unknown, kind)
	}
	slices.Sort(unknown)
	for _, kind := range unknown {
		items := buckets[kind]
		label := labels[kind]
		if label == "" {
			label = string(kind)
		}
		groups = append(groups, SignalRowGroup{
			StoryKey: string(kind),
			Label:    label,
			Count:    len(items),
			Rows:     items,
		})
	}
	if rest := buckets[""]; len(rest) > 0 {
		groups = append(groups, SignalRowGroup{
			StoryKey: "more",
			Label:    "More picks",
			Count:    len(rest),
			Rows:     rest,
		})
	}
	return groups
}

func signalsWindowChips(state signalsState, slipID int64, list board.SignalList) []PickChip {
	populated := make([]board.Window, 0, len(board.Windows))
	for _, window := range board.Windows {
		if list.Windows[window] > 0 || state.pick.Window == window {
			populated = append(populated, window)
		}
	}
	if len(populated) <= 1 && state.pick.Window == "" {
		return nil
	}
	chips := make([]PickChip, 0, len(populated)+1)
	chips = append(chips, signalsChip(state.WithWindow(""), slipID, "", "Any time", 0, state.pick.Window == ""))
	for _, window := range populated {
		chips = append(chips, signalsChip(
			state.WithWindow(window),
			slipID,
			string(window),
			window.Label(),
			list.Windows[window],
			state.pick.Window == window,
		))
	}
	return chips
}

var signalSortOptions = []struct {
	Sort  board.SignalSort
	Label string
}{
	{board.SignalSortStrength, "Strength"},
	{board.SignalSortChance, "Hit chance"},
	{board.SignalSortKickoff, "Kickoff"},
}

func signalsSortChips(state signalsState, slipID int64) []PickChip {
	chips := make([]PickChip, 0, len(signalSortOptions))
	for _, option := range signalSortOptions {
		chips = append(chips, signalsChip(
			state.WithSort(option.Sort), slipID, string(option.Sort), option.Label, 0, state.Sort == option.Sort,
		))
	}
	return chips
}

func signalsChip(
	next signalsState,
	slipID int64,
	value, label string,
	count int,
	active bool,
) PickChip {
	return PickChip{
		Value:   value,
		Label:   label,
		Href:    next.ListURL(slipID),
		PushURL: next.PageURL(slipID),
		Count:   count,
		Active:  active,
	}
}

func signalsFilterSummary(state signalsState, gameLabels []signalGameLabel) (string, bool) {
	parts := make([]string, 0, 4)
	if state.Market != "" {
		parts = append(parts, state.Market.Label())
	}
	if state.GameID != "" {
		label := state.GameID
		for _, game := range gameLabels {
			if game.ID == state.GameID {
				label = game.Label
				break
			}
		}
		parts = append(parts, label)
	}
	if state.Cue != "" {
		parts = append(parts, signalCueLabel(state.Cue))
	}
	if state.pick.Window != "" {
		parts = append(parts, state.pick.Window.Label())
	}
	if state.Sort != board.SignalSortStrength {
		parts = append(parts, signalSortLabel(state.Sort))
	}
	return strings.Join(parts, " · "), len(parts) > 0
}

func signalSortLabel(sort board.SignalSort) string {
	for _, option := range signalSortOptions {
		if option.Sort == sort {
			return option.Label
		}
	}
	return signalSortOptions[0].Label
}

func signalCueLabel(kind board.StatsCueKind) string {
	for _, option := range signalCueOptions {
		if option.Kind == kind {
			return option.Label
		}
	}
	return string(kind)
}

func signalsSlipLegsByGame(legs []db.Leg) map[string][]analyzer.Leg {
	if len(legs) == 0 {
		return nil
	}
	byGame := make(map[string][]analyzer.Leg, len(legs))
	for _, leg := range legs {
		gameID := db.StringValue(leg.GameID)
		if gameID == "" {
			continue
		}
		byGame[gameID] = append(byGame[gameID], analyzer.LegFromDB(leg, ""))
	}
	return byGame
}

func signalsRows(
	state signalsState,
	slip db.Slip,
	list board.SignalList,
	matchups map[string]string,
	games map[string]db.Game,
	pageURL string,
	remainingSlots int,
	slipLegsByGame map[string][]analyzer.Leg,
	analyzerGames map[string]analyzer.Game,
) []SignalRowView {
	rows := make([]SignalRowView, 0, len(list.Legs))
	for _, leg := range list.Legs {
		rows = append(
			rows,
			signalRowView(
				state,
				slip,
				leg.Row,
				leg.Reason,
				matchups,
				games,
				pageURL,
				remainingSlots,
				slipLegsByGame[leg.Row.GameID],
				analyzerGames,
			),
		)
	}
	return rows
}

func signalRowView(
	state signalsState,
	slip db.Slip,
	row board.Row,
	reason board.SignalReason,
	matchups map[string]string,
	games map[string]db.Game,
	pageURL string,
	remainingSlots int,
	slipLegs []analyzer.Leg,
	analyzerGames map[string]analyzer.Game,
) SignalRowView {
	hit := row.Report.Hit
	if hit.Percent == "" {
		hit = analyzer.HitChanceFromPrice(row.Odds)
	}
	line := ""
	if row.Line != nil {
		line = formatFloat(*row.Line)
	}
	selection := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	outside := rowOutsideVersusRules(row, slip)
	matchup := matchups[row.GameID]
	if matchup == "" {
		matchup = row.GameID
	}
	view := SignalRowView{
		SlipID:             slip.ID,
		PickID:             row.Picked,
		Visual:             signalRowVisual(row, games),
		GameID:             row.GameID,
		Market:             row.Market,
		Team:               row.Team,
		PlayerName:         row.PlayerName,
		PlayerID:           row.PlayerID,
		Side:               row.Side,
		Line:               line,
		Odds:               row.Odds,
		IsAlt:              row.IsAlt,
		Text:               row.Text,
		Matchup:            matchup,
		Reason:             signalReasonLine(state.Signal, row, reason),
		StoryKind:          reason.Story.Kind,
		StoryLabel:         reason.Story.Label,
		CueCount:           len(reason.Cues),
		Cues:               signalCueChipsForRow(state.Signal, row, reason),
		ResearchURL:        betResearchHrefWithLine(selection, pageURL, slip.ID, row.Line, row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(selection, pageURL, slip.ID, row.Line, row.IsAlt),
		AddSheetURL:        betAddSheetHref(selection, line, row.Odds, pageURL, row.IsAlt),
		PriceChance:        newPriceChanceView(row.Odds, hit),
		From:               pageURL,
		CanAdd:             remainingSlots > 0 && !outside,
		OutsideRules:       outside,
	}
	if outside {
		view.OutsideRulesLabel = "Outside rules"
	}
	applySignalBoostCues(&view, state.pick.Boost, row)
	view.SlipFitKind, view.SlipFitLabel, view.SlipFitTitle = signalRowSlipFit(row, slipLegs, analyzerGames)
	return view
}

func applySignalBoostCues(view *SignalRowView, goal board.BoostGoal, row board.Row) {
	if !goal.Active() {
		return
	}
	if reqGame := strings.TrimSpace(goal.RequiredGameID); reqGame != "" && reqGame == row.GameID {
		view.BoostGameMatch = true
	}
	if goal.MinLegOdd == 0 {
		return
	}
	floorDec := parlay.AmericanToDecimal(goal.MinLegOdd)
	if floorDec <= 1 {
		return
	}
	odds := board.RowToBoostLeg(row).BookOdds(goal.NormalizedBook())
	dec := parlay.AmericanToDecimal(odds)
	if dec <= 1 || dec+1e-9 < floorDec {
		view.BelowBoostFloor = true
		view.BoostFloorLabel = "Below " + formatBoostAmericanInput(goal.MinLegOdd)
	}
}

func signalRowSlipFit(
	row board.Row,
	sameGameLegs []analyzer.Leg,
	games map[string]analyzer.Game,
) (kind, label, title string) {
	if row.Picked != 0 {
		return "", "", ""
	}
	if msg := strings.TrimSpace(row.ComboWarning); msg != "" {
		return "conflict", "Conflicts", msg
	}
	if len(sameGameLegs) == 0 || row.GameID == "" {
		return "", "", ""
	}
	candidate := board.RowToAnalyzerLeg(row)
	candidate.ID = -1
	if w, ok := analyzer.CheckComboConflict(candidate, sameGameLegs); ok {
		return "conflict", "Conflicts", w.Message
	}
	if len(games) == 0 {
		return "", "", ""
	}
	combined := make([]analyzer.Leg, 0, len(sameGameLegs)+1)
	combined = append(combined, sameGameLegs...)
	combined = append(combined, candidate)
	var stackFinding *analyzer.LintFinding
	for _, f := range analyzer.Lint(combined, games) {
		if !slices.Contains(f.LegIDs, candidate.ID) {
			continue
		}
		if f.Severity == analyzer.LintRed {
			title := strings.TrimSpace(f.Detail)
			if title == "" {
				title = f.Short
			}
			return "conflict", "Conflicts", title
		}
		if f.Severity == analyzer.LintGreen && stackFinding == nil {
			copyFinding := f
			stackFinding = &copyFinding
		}
	}
	if stackFinding != nil {
		title := strings.TrimSpace(stackFinding.Detail)
		if title == "" {
			title = stackFinding.Short
		}
		return "stack", "Stacks", title
	}
	return "", "", ""
}

func fillSignalsEmptyState(body *SignalsBodyView, state signalsState, totalRows, shownRows int, hasUpcoming bool) {
	if totalRows == 0 && hasUpcoming {
		body.NoLines = true
		body.EmptyLine = "No lines yet. They load on the next sync, so check back in a minute."
		return
	}
	if shownRows > 0 {
		return
	}
	if signalsHasHidingFilters(state) {
		body.FilteredEmpty = true
		body.EmptyLine = "No legs under these filters."
		return
	}
	body.SignalEmpty = true
	body.EmptyLine = fmt.Sprintf("No %s legs right now. That's normal.", state.Signal.Label())
}

func signalsHasHidingFilters(state signalsState) bool {
	return state.Story != "" || state.Market != "" || state.GameID != "" || state.Cue != "" || state.pick.Window != ""
}

func signalNoteView(signal board.SignalFilter, from string, slipFull bool) SignalsNoteView {
	slug, label, caveat := signalNoteCopy(signal)
	tip := termTip(slug, label, from)
	if signal == board.SignalStats {
		tip.Links = append(tip.Links, TermTipLink{
			Label: "See eval results →",
			Href:  "/docs/market-eval#promising",
		})
	}
	return SignalsNoteView{Tip: tip, Caveat: caveat, SlipFull: slipFull}
}

func signalNoteCopy(signal board.SignalFilter) (slug, label, caveat string) {
	switch signal {
	case board.SignalEV:
		return "ev", signal.Label(), "Worth a look; still loses often."
	default:
		return "promising-picks", board.SignalStats.Label(), "Hints, not locks."
	}
}

func signalReasonLine(signal board.SignalFilter, row board.Row, reason board.SignalReason) string {
	switch signal {
	case board.SignalStats:
		return promisingReason(row, reason)
	default:
		return evReason(reason)
	}
}

func evReason(reason board.SignalReason) string {
	line := fmt.Sprintf("Pays %.1f%% over fair", reason.EV.EVPct)
	if label := strings.TrimSpace(reason.EV.FairLabel); label != "" {
		line += " · " + label
	}
	return line
}

func signalCueChipsForRow(signal board.SignalFilter, row board.Row, reason board.SignalReason) []SignalCueChip {
	if signal != board.SignalStats {
		return nil
	}
	return promisingCueChips(row, reason.Cues)
}

func promisingCueChips(row board.Row, cues []board.StatsCue) []SignalCueChip {
	chips := make([]SignalCueChip, 0, len(cues))
	for _, cue := range cues {
		chip, ok := statsCueChip(row, cue)
		if ok {
			chip.Qualifying = signals.IsQualifyingCue(cue.Kind)
			chips = append(chips, chip)
		}
	}
	return chips
}

func statsCueChip(row board.Row, cue board.StatsCue) (SignalCueChip, bool) {
	title := statsCueLine(row, cue)
	if title == "" {
		return SignalCueChip{}, false
	}
	switch cue.Kind {
	case board.StatsCueLastFive:
		label := ""
		if cue.L5.Total > 0 && cue.L5.Hits*2 > cue.L5.Total {
			label = fmt.Sprintf("%d/%d", cue.L5.Hits, cue.L5.Total)
		} else {
			label = "Med " + formatSignalNumber(cue.L5.Median)
		}
		return SignalCueChip{Kind: string(cue.Kind), Short: "L5", Label: label, Title: title}, true
	case board.StatsCueUsage:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "Usage",
			Label: fmt.Sprintf(
				"%s→%s",
				formatSignalNumber(cue.Opportunity.Actual),
				formatSignalNumber(cue.Opportunity.Expected),
			),
			Title: title,
		}, true
	case board.StatsCueDefense:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "Def",
			Label: fmt.Sprintf("#%d %s", cue.Defense.Rank, cue.Defense.Split),
			Title: title,
		}, true
	case board.StatsCueVacated:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "Out",
			Label: shortOutLabel(cue.Out),
			Title: title,
		}, true
	case board.StatsCueGameEnv:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "",
			Label: cue.Env.Label,
			Title: title,
		}, true
	case board.StatsCueRedZone:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "RZ",
			Label: fmt.Sprintf("%.1f/g", cue.RedZone.RZOpps),
			Title: title,
		}, true
	case board.StatsCueSeparation:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "Sep",
			Label: fmt.Sprintf("%.1fyd", cue.Separation.AvgYards),
			Title: title,
		}, true
	case board.StatsCueRevenge:
		return SignalCueChip{
			Kind:  string(cue.Kind),
			Short: "Revenge",
			Label: "vs " + cue.Revenge.Opponent,
			Title: title,
		}, true
	default:
		return SignalCueChip{}, false
	}
}

func promisingReason(row board.Row, reason board.SignalReason) string {
	lines := make([]string, 0, len(reason.Cues)+1)
	if reason.Story.Label != "" {
		lines = append(lines, reason.Story.Label)
	}
	for _, cue := range reason.Cues {
		if line := statsCueLine(row, cue); line != "" {
			lines = append(lines, line)
		}
	}
	switch len(lines) {
	case 0:
		return ""
	case 1:
		return lines[0]
	default:
		text := lines[0] + " · " + lines[1]
		if len(lines) > 2 {
			text += fmt.Sprintf(" · +%d more", len(lines)-2)
		}
		return text
	}
}

func statsCueLine(row board.Row, cue board.StatsCue) string {
	switch cue.Kind {
	case board.StatsCueLastFive:
		if cue.L5.Total > 0 && cue.L5.Hits*2 > cue.L5.Total {
			side := titleSide(row.Side)
			if side == "" {
				side = "Over"
			}
			return fmt.Sprintf("%s in %d of last %d", side, cue.L5.Hits, cue.L5.Total)
		}
		return fmt.Sprintf("Median %s over last %d", formatSignalNumber(cue.L5.Median), cue.L5.Total)
	case board.StatsCueUsage:
		return fmt.Sprintf(
			"Averages %s, usage says %s",
			formatSignalNumber(cue.Opportunity.Actual),
			formatSignalNumber(cue.Opportunity.Expected),
		)
	case board.StatsCueDefense:
		return fmt.Sprintf("%s #%d vs %s", cue.Defense.Opponent, cue.Defense.Rank, cue.Defense.Split)
	case board.StatsCueVacated:
		if len(cue.Out) == 0 {
			return ""
		}
		return strings.Join(cue.Out, ", ") + " out"
	case board.StatsCueGameEnv:
		return cue.Env.Line
	case board.StatsCueRedZone:
		return fmt.Sprintf("%.1f red-zone opps/g", cue.RedZone.RZOpps)
	case board.StatsCueSeparation:
		return fmt.Sprintf("%.1f yds avg separation", cue.Separation.AvgYards)
	case board.StatsCueRevenge:
		return "Revenge game vs former team " + cue.Revenge.Opponent
	default:
		return ""
	}
}

func shortOutLabel(names []string) string {
	if len(names) == 0 {
		return ""
	}
	parts := strings.Fields(names[0])
	short := names[0]
	if len(parts) >= 2 {
		first := []rune(parts[0])
		if len(first) > 0 {
			short = string(first[0]) + ". " + strings.Join(parts[1:], " ")
		}
	}
	if len(names) > 1 {
		return fmt.Sprintf("%s +%d", short, len(names)-1)
	}
	return short
}

func formatSignalNumber(value float64) string {
	if math.Abs(value-math.Round(value)) < 0.05 {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.1f", value)
}

// signalsGamesByID keys the week's games for the identity pictures on rows.
func signalsGamesByID(games []db.Game) map[string]db.Game {
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}
	return byID
}
