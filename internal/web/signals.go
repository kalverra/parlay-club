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
	Windows         []PickChip
	Sorts           []PickChip
	FiltersActive   bool
	FiltersSummary  string
	Note            SignalsNoteView
	Rows            []SignalRowView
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

// SignalsNoteView is the one-line term tip and caveat above the leg list.
type SignalsNoteView struct {
	Tip    TermTipView
	Caveat string
}

// SignalRowView is one matching leg: its research link, price and Hit chance,
// matchup, reason line, and add control.
type SignalRowView struct {
	SlipID int64
	// Visual is the leg's identity picture.
	Visual            LegVisual
	GameID            string
	Market            string
	Team              string
	PlayerName        string
	PlayerID          string
	Side              string
	Line              string
	Odds              int
	IsAlt             bool
	Text              string
	Matchup           string
	Reason            string
	ResearchURL       string
	AddSheetURL       string
	PriceChance       PriceChanceView
	From              string
	CanAdd            bool
	Added             bool
	OutsideRules      bool
	OutsideRulesLabel string
}

// signalsState wraps a pickState for the board state the Signals screen keeps
// (window, risk, Build, and Boost goal), clears its game and detail fields,
// and owns the Signals screen's own query parameters.
type signalsState struct {
	pick   pickState
	Signal board.SignalFilter
	Market board.Category
	GameID string
	Sort   board.SignalSort
	Limit  int
}

func parseSignalsState(r *http.Request, slip db.Slip, now time.Time) signalsState {
	base := signalsBoardPickState(parsePickState(r, slip, now))
	return signalsState{
		pick:   base,
		Signal: signalsSignal(signalsParam(r, "sig")),
		Market: signalsMarket(signalsParam(r, "mk")),
		GameID: strings.TrimSpace(signalsParam(r, "gm")),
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
	return base
}

func signalsSignal(raw string) board.SignalFilter {
	switch signal := board.ParseSignalFilter(raw); signal {
	case board.SignalEV, board.SignalGoodPrice, board.SignalStats:
		return signal
	default:
		return board.SignalEV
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
	s.Sort = board.ParseSignalSort(string(s.Sort))
	s.Limit = normalizeSignalsLimit(s.Limit)
	s.pick = signalsBoardPickState(s.pick)
	return s
}

func (s signalsState) WithSignal(signal board.SignalFilter) signalsState {
	s.Signal = signalsSignal(string(signal))
	s.Market = ""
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
	s.Market = ""
	s.GameID = ""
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
	if s.Market != "" {
		values.Set("mk", string(s.Market))
	}
	if s.GameID != "" {
		values.Set("gm", s.GameID)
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
		PickHiddenField{Name: "mk", Value: string(s.Market)},
		PickHiddenField{Name: "gm", Value: s.GameID},
		PickHiddenField{Name: "by", Value: string(s.Sort)},
		PickHiddenField{Name: "n", Value: strconv.Itoa(s.Limit)},
	)
	return fields
}

// signalsPage renders the full Signals screen, or sends a locked or graded
// slip back to its pick board where it has no scored rows.
func (h *slipHandlers) signalsPage(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) signalsList(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) renderSignalsAddedLeg(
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
	view := signalRowView(
		state,
		slip,
		row,
		reason,
		matchups,
		signalsGamesByID(loaded.picks.Games),
		state.PageURL(slip.ID),
		remainingSlots,
	)
	view.Added = true
	h.renderPartialCtx(r.Context(), w, "signal-row", view)
}

func signalPickedRow(rows []board.Row, legID int64) (board.Row, bool) {
	for _, row := range rows {
		if row.Picked == legID {
			return row, true
		}
	}
	return board.Row{}, false
}

func (h *slipHandlers) signalsPageData(
	ctx context.Context,
	slip db.Slip,
	state signalsState,
) (SignalsPage, error) {
	body, err := h.signalsBody(ctx, slip, state)
	if err != nil {
		return SignalsPage{}, err
	}
	dock, err := h.pickDockDataWithBoost(ctx, slip, state.pick.Boost)
	if err != nil {
		return SignalsPage{}, err
	}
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

func (h *slipHandlers) loadSignals(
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
		Window:   state.pick.Window,
		Category: state.Market,
		GameID:   state.GameID,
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

func (h *slipHandlers) signalsBody(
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

	body := SignalsBodyView{
		State:       state,
		StateFields: state.HiddenFields(),
		RefreshURL:  signalsRefreshURL(slip.ID),
		Tabs:        signalsTabs(state, slip.ID, list),
		Markets:     signalsMarketChips(state, slip.ID, list),
		Games:       signalsGameChips(state, slip.ID, gameLabels),
		Windows:     signalsWindowChips(state, slip.ID),
		Sorts:       signalsSortChips(state, slip.ID),
		Note:        signalNoteView(state.Signal, pageURL, remainingSlots == 0),
		Rows: signalsRows(
			state, slip, list, matchups, signalsGamesByID(loaded.picks.Games), pageURL, remainingSlots,
		),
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
	tabs := make([]PickChip, 0, len(board.SignalFilters))
	for _, signal := range board.SignalFilters {
		next := state.WithSignal(signal)
		tabs = append(
			tabs,
			signalsChip(next, slipID, string(signal), signal.Label(), list.Counts[signal], state.Signal == signal),
		)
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

func signalsWindowChips(state signalsState, slipID int64) []PickChip {
	chips := []PickChip{
		signalsChip(state.WithWindow(""), slipID, "", "Any time", 0, state.pick.Window == ""),
	}
	for _, window := range board.Windows {
		chips = append(chips, signalsChip(
			state.WithWindow(window), slipID, string(window), window.Label(), 0, state.pick.Window == window,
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

func signalsRows(
	state signalsState,
	slip db.Slip,
	list board.SignalList,
	matchups map[string]string,
	games map[string]db.Game,
	pageURL string,
	remainingSlots int,
) []SignalRowView {
	rows := make([]SignalRowView, 0, len(list.Legs))
	for _, leg := range list.Legs {
		rows = append(
			rows,
			signalRowView(state, slip, leg.Row, leg.Reason, matchups, games, pageURL, remainingSlots),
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
		SlipID:       slip.ID,
		Visual:       signalRowVisual(row, games),
		GameID:       row.GameID,
		Market:       row.Market,
		Team:         row.Team,
		PlayerName:   row.PlayerName,
		PlayerID:     row.PlayerID,
		Side:         row.Side,
		Line:         line,
		Odds:         row.Odds,
		IsAlt:        row.IsAlt,
		Text:         row.Text,
		Matchup:      matchup,
		Reason:       signalReasonLine(state.Signal, row, reason),
		ResearchURL:  betResearchHrefWithLine(selection, pageURL, slip.ID, row.Line, row.IsAlt),
		AddSheetURL:  betAddSheetHref(selection, line, row.Odds, pageURL, row.IsAlt),
		PriceChance:  newPriceChanceView(row.Odds, hit),
		From:         pageURL,
		CanAdd:       remainingSlots > 0 && !outside,
		OutsideRules: outside,
	}
	if outside {
		view.OutsideRulesLabel = "Outside rules"
	}
	return view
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
	return state.Market != "" || state.GameID != "" || state.pick.Window != ""
}

func signalNoteView(signal board.SignalFilter, from string, slipFull bool) SignalsNoteView {
	slug, label, caveat := signalNoteCopy(signal)
	if slipFull {
		caveat += " Your slip is full."
	}
	return SignalsNoteView{Tip: termTip(slug, label, from), Caveat: caveat}
}

func signalNoteCopy(signal board.SignalFilter) (slug, label, caveat string) {
	switch signal {
	case board.SignalGoodPrice:
		return "good-price", signal.Label(), "Worth a closer look. Good prices still lose often."
	case board.SignalStats:
		return "promising-picks", signal.Label(), "Small samples lie. These are hints."
	default:
		return "ev", signal.Label(), "Worth a closer look. +EV still loses often."
	}
}

func signalReasonLine(signal board.SignalFilter, row board.Row, reason board.SignalReason) string {
	switch signal {
	case board.SignalGoodPrice:
		return goodPriceReason(reason)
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

func goodPriceReason(reason board.SignalReason) string {
	read := reason.Market
	var line string
	switch {
	case !read.Compared:
		line = noMarketReadReason(read.Books)
	case read.PointsBetter >= 0.5-1e-9:
		line = fmt.Sprintf(
			"%s points better than the median of %d books",
			formatSignalNumber(read.PointsBetter),
			read.Books,
		) + holdReasonSuffix(read.HoldPct)
	case read.PointsBetter <= -0.5+1e-9:
		line = fmt.Sprintf(
			"%s points worse than the median of %d books",
			formatSignalNumber(-read.PointsBetter),
			read.Books,
		) + worsePriceHoldSuffix(read.HoldPct)
	default:
		line = fmt.Sprintf("Matches the median of %d books", read.Books) + holdReasonSuffix(read.HoldPct)
	}
	if reason.KeyNumber {
		line += " · good side of a key number"
	}
	return line
}

func holdReasonSuffix(hold float64) string {
	if hold <= 0 {
		return ""
	}
	return fmt.Sprintf(" · %.1f%% hold", hold)
}

func worsePriceHoldSuffix(hold float64) string {
	switch {
	case hold <= 0:
		return ""
	case hold <= 5+1e-9:
		return ", low hold"
	default:
		return fmt.Sprintf(" · %.1f%% hold", hold)
	}
}

func noMarketReadReason(books int) string {
	switch {
	case books <= 0:
		return "No book priced it, so no market read"
	case books == 1:
		return "Only 1 book priced it, so no market read"
	default:
		return fmt.Sprintf("Only %d books priced it, so no market read", books)
	}
}

func promisingReason(row board.Row, reason board.SignalReason) string {
	lines := make([]string, 0, len(reason.Cues))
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
	default:
		return ""
	}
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
