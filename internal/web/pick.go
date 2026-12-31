package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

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

// PickSlateView is the game list: kickoff-window chips and one card per
// upcoming game.
type PickSlateView struct {
	SlipID             int64
	StateFields        []PickHiddenField
	RefreshURL         string
	CanRefresh         bool
	Detail             bool
	WeekShelf          *FeaturedShelfView
	Signals            []PickChip
	SignalLabel        string
	SignalExplain      string
	SignalCount        int
	SignalClearHref    string
	SignalClearPushURL string
	SignalLegs         []PickSignalLegView
	SignalLegsMore     int
	SignalAddURL       string
	WindowLabel        string
	Cards              []PickGameCardView
	Windows            []PickChip
	Started            int
	Empty              bool
	NoGames            bool
	NoLines            bool
	AllStarted         bool
}

// PickSignalLegView is one compact matching leg surfaced directly under the
// Signals bar when a signal filter is active.
type PickSignalLegView struct {
	GameID      string
	MarketType  string
	Team        string
	Side        string
	PlayerName  string
	PlayerID    string
	Line        string
	OddsValue   int
	IsAlt       bool
	Text        string
	Matchup     string
	TeamLogo    string
	PriceChance PriceChanceView
	CanAdd      bool
}

const signalLegsLimit = 8

// GameGradeBadge is one non-zero price-tag count pill on a game card.
type GameGradeBadge struct {
	Tag       string
	ShortTag  string
	Slug      string
	Count     int
	Class     string
	AriaLabel string
}

// PickGameCardView is one game on the slate, with its lines at a glance. A game
// with lines but no prop rows offers to load them.
type PickGameCardView struct {
	SlipID            int64
	ID                string
	Matchup           string
	Venue             string
	Weather           string
	Away              string
	Home              string
	AwayLogo          string
	HomeLogo          string
	KickoffISO        string
	KickoffFallback   string
	Spread            string
	SpreadSplit       *SplitLineParts
	Total             string
	TotalSplit        *SplitLineParts
	Moneyline         string
	Props             int
	HasProps          bool
	Unloaded          bool
	GradeBadges       []GameGradeBadge
	TopPlayersSummary string
	Href              string
	PushURL           string
	Active            bool
}

// PickDetailView is the open game's pinned header, its tab bar, and the rows
// of the active tab. The Lines tab holds the game lines and the team totals; a
// prop tab holds one card per player with that player's lines.
type PickDetailView struct {
	SlipID                int64
	GameID                string
	Matchup               string
	Away                  string
	Home                  string
	AwayLogo              string
	HomeLogo              string
	Venue                 string
	KickoffISO            string
	KickoffFallback       string
	GroupBy               string
	Category              string
	TeamFilter            string
	Sort                  string
	Signal                string
	SignalLabel           string
	CategoryLabel         string
	SignalClearHref       string
	SignalClearPushURL    string
	RefreshURL            string
	CanRefresh            bool
	OOB                   bool
	State                 pickState
	StateFields           []PickHiddenField
	BackHref              string
	BackPushURL           string
	Groups                []PickChip
	Teams                 []PickChip
	Tabs                  []PickChip
	Sorts                 []PickChip
	FiltersSummary        string
	FiltersActive         bool
	FlatSection           bool
	Unloaded              bool
	IsVersus              bool
	LegsPerMember         int
	RulesSummary          string
	ChanceRule            string
	HideIneligible        bool
	HideIneligibleHref    string
	HideIneligiblePushURL string
	Shelf                 *FeaturedShelfView
	Sections              []PickDetailSectionView
	Empty                 bool
}

// PickDetailSectionView is one grouped section in the open game's detail.
type PickDetailSectionView struct {
	Key           string
	Label         string
	Badge         string
	BadgeClass    string
	Count         int
	IsMarketTable bool
	IsOU          bool
	OpenByDefault bool
	Lines         []PickLineGroupView
	Players       []PickPlayerView
	Options       []PickRowView
}

// PickAltGroupView is one alternate line rung (or 2+/3+ TD tier) tucked under
// a player's primary line group.
type PickAltGroupView struct {
	Label      string
	IsOU       bool
	SharedLine string
	Options    []PickRowView
}

// PickLineGroupView is one line and the sides a person can pick from it.
type PickLineGroupView struct {
	ID             string
	Label          string
	IsOU           bool
	MarketRow      bool
	PlayerName     string
	Initials       string
	HeadshotURL    string
	Position       string
	Team           string
	TeamLogo       string
	SharedLine     string
	SplitLine      *SplitLineParts
	Movement       *LineMovementView
	AltToggleLabel string
	Options        []PickRowView
	Alts           []PickAltGroupView
	PickedAlt      *PickRowView
}

// PickPlayerView is one player's card in a prop tab. A player's markets share
// the card, so Receiving Yards and Receptions sit together.
type PickPlayerView struct {
	Name        string
	Initials    string
	HeadshotURL string
	Position    string
	Team        string
	TeamLogo    string
	Lines       []PickLineGroupView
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
	SlipID             int64
	GameID             string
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
	PickID             int64
	UpdateID           int64
	AtLimit            bool
	SwapURL            string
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
	PreviewStake          float64
	PreviewStakeLabel     string
	HasSameGameLegs       bool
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
	Review                SlipReviewView
	SlipNotes             []LintView
	HasConstructionReview bool // adds the #construction-review anchor target
	ActionLabel           string
	ActionHref            string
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
	ID          int64
	Selection   string
	RowName     string
	RowLine     string
	TileTop     string
	TileLine    string
	OwnerName   string
	Mine        bool
	SideBadge   string
	SideClass   string
	Odds        string
	PriceChance PriceChanceView
	Review      LegReviewView
	FairProb    float64
	LintBadges  []TrayLintBadgeView
	SwapPreview *SwapChancePreviewView
	Locked      bool
	SplitLine   *SplitLineParts
	Movement    *LineMovementView
	Refresh     *LegRefreshView
	Reasoning   LegReasoningView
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

// TrayLintBadgeView is a construction finding rendered as a heads-up line
// under a tray leg row.
type TrayLintBadgeView struct {
	Code        string
	SeverityKey string
	Label       string
	Title       string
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
func (h *slipHandlers) pickBoard(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) pickResults(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	state := parsePickState(r, slip, h.deps.now())
	if err := h.kickPickIfOpen(r.Context(), slip, state.Query, false); err != nil {
		h.serverError(w, err)
		return
	}
	data, err := h.pickPageData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	// A search or filter swap replaces the body, so the browser should carry the
	// full page URL rather than the partial URL the request used.
	w.Header().Set("Hx-Push-Url", data.Body.State.PageURL(slip.ID))
	h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
	if r.URL.Query().Get("boost_sync") == "1" && data.Boost.Show {
		data.Boost.OOB = true
		h.renderPartialCtx(r.Context(), w, "pick-boost-bar", data.Boost)
		data.Dock.OOB = true
		h.renderPartialCtx(r.Context(), w, "pick-dock", data.Dock)
	}
}

// pickSlate returns the slate alone, so a live board signal refreshes the game
// cards without touching the open game's tab or sort.
func (h *slipHandlers) pickSlate(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) pickDetail(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) pickRefresh(w http.ResponseWriter, r *http.Request) {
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
	data, err := h.pickPageData(r.Context(), slip, state)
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
func (h *slipHandlers) kickPickIfOpen(ctx context.Context, slip db.Slip, q board.Query, kickLines bool) error {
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
func (h *slipHandlers) syncPickScope(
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
func (h *slipHandlers) pickTray(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) pickDock(w http.ResponseWriter, r *http.Request) {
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
func (h *slipHandlers) pickSwap(w http.ResponseWriter, r *http.Request) {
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

	// Only unlocked legs can be swapped out. A kicked-off leg stays visible in
	// the tray, but it is not a choice here.
	legs := make([]TrayLegView, 0, len(dock.Legs))
	for _, leg := range dock.Legs {
		if !leg.Locked {
			leg.SwapPreview = buildSwapChancePreview(
				leg.ID,
				dock.Legs,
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
func (h *slipHandlers) swapCandidateHitChance(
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
// pickEditableState drops the signal filter on locked or graded slips, where
// rows are not scored with signal flags and no signal can match.
func pickEditableState(slip db.Slip, state pickState) pickState {
	if !slip.Status.IsEditable() {
		state.Signal = board.SignalNone
	}
	return state
}

func (h *slipHandlers) pickPageData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickPage, error) {
	state = pickEditableState(slip, state)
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

	dock, err := h.dockFrom(ctx, view, rows, homeBook, now)
	if err != nil {
		return PickPage{}, err
	}
	attachDockBoost(&dock, state.Boost, view.Mine, rows)

	slateStart := time.Now()
	slateModel := board.BuildSlate(view.Games, rows, roster, state.ForSlate().Query)
	var insights map[string]gameCardInsights
	if slip.Status.IsEditable() && len(rows) > 0 {
		insights = gameCardInsightsByGame(view.Games, rows, boardGames)
	}
	slate := buildPickSlate(slip, slateModel, rows, homeBook, state, insights)
	state.GameID = slateModel.ResolvedGameID

	remainingSlots := max(pickLegLimit(slip)-len(view.Mine), 0)
	atLimit := remainingSlots == 0
	if slateModel.OpenGame == nil {
		filteredRows := filterRowsBySignal(rows, state.Signal)
		slate.WeekShelf = buildFeaturedWeekShelf(featuredShelfInput{
			Slip:           slip,
			View:           &view,
			Games:          view.Games,
			Rows:           filteredRows,
			BoardGames:     boardGames,
			BoardStats:     boardStats,
			HomeBook:       homeBook,
			Now:            now,
			RemainingSlots: remainingSlots,
			RiskMode:       state.riskMode(),
			Boost:          state.Boost,
			State:          state,
		}, h.featuredStarterLoader())
		if state.Signal != board.SignalNone && slip.Status.IsEditable() {
			slate.SignalAddURL = fmt.Sprintf("/slips/%d/legs", slip.ID)
			slate.SignalLegs, slate.SignalLegsMore = buildPickSignalLegs(
				filteredRows, view.Games, remainingSlots > 0,
			)
		}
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
		detail := h.buildPickDetail(
			ctx, slip, game, *slateModel.OpenGame, rows, view.Visible, view.Mine, state, now,
			atLimit, remainingSlots, boardGames, boardStats, homeBook, nil,
		)
		body.Detail = &detail
		body.State = detail.State
		body.Slate.StateFields = detail.StateFields
	}
	body.Slate.Detail = body.Detail != nil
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
		Boost:         buildPickBoostBar(slip, body.State, view.Games, false, false),
		Body:          body,
		Dock:          dock,
	}, nil
}

// pickSlateData loads only the slate for pickSlate, skipping dockFrom and Detail.
func (h *slipHandlers) pickSlateData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickSlateView, error) {
	state = pickEditableState(slip, state)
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
	var insights map[string]gameCardInsights
	if slip.Status.IsEditable() && len(rows) > 0 {
		insights = gameCardInsightsByGame(picks.Games, rows, boardGames)
	}
	slateModel := board.BuildSlate(picks.Games, rows, roster, state.ForSlate().Query)
	slate := buildPickSlate(
		slip,
		slateModel,
		rows,
		homeBook,
		state,
		insights,
	)
	remainingSlots := max(pickLegLimit(slip)-len(picks.Mine), 0)
	if slateModel.ResolvedGameID == "" {
		shelfState := state
		shelfState.GameID = ""
		slate.WeekShelf = buildFeaturedWeekShelf(featuredShelfInput{
			Slip:           slip,
			View:           &slips.View{Picks: picks},
			Games:          picks.Games,
			Rows:           filterRowsBySignal(rows, state.Signal),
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
func (h *slipHandlers) pickDetailData(
	ctx context.Context,
	slip db.Slip,
	state pickState,
) (PickDetailView, bool, error) {
	if state.GameID == "" {
		return PickDetailView{}, false, nil
	}
	state = pickEditableState(slip, state)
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
		SignalGames: picks.Games,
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

func (h *slipHandlers) pickViewer(ctx context.Context, q board.Query) (db.User, string, board.Query) {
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

func buildPickSlate(
	slip db.Slip,
	model board.Slate,
	rows []board.Row,
	homeBook string,
	state pickState,
	insightsByGame map[string]gameCardInsights,
) PickSlateView {
	state.GameID = model.ResolvedGameID
	slate := PickSlateView{
		SlipID:      slip.ID,
		StateFields: state.HiddenFields(),
		RefreshURL:  slateHref(slip.ID),
		Windows:     windowChips(slip.ID, model.WindowCounts, state),
		Started:     model.Started,
		NoGames:     model.NoGames,
		AllStarted:  model.AllStarted,
		NoLines:     model.NoLines,
		Empty:       model.Empty,
		CanRefresh:  slip.Status.IsEditable() && !model.NoGames && !model.AllStarted,
		Detail:      model.ResolvedGameID != "",
	}
	if slip.Status.IsEditable() && len(rows) > 0 && !model.NoGames && !model.NoLines && !model.AllStarted {
		slate.Signals = signalChips(slip.ID, model.SignalCounts, state)
		if state.Signal != board.SignalNone {
			clearState := state.With(fieldSignal, "")
			slate.SignalLabel = state.Signal.Label()
			slate.SignalExplain = signalFilterExplainer(state.Signal)
			slate.SignalCount = model.SignalCounts[state.Signal]
			slate.SignalClearHref = clearState.ResultsURL(slip.ID)
			slate.SignalClearPushURL = clearState.PageURL(slip.ID)
		}
	}
	if state.Window != "" {
		slate.WindowLabel = state.Window.Label()
	}
	splitsByGame := gameCardSplitLines(model.Cards, rows, homeBook)
	for _, card := range model.Cards {
		view := pickGameCardView(slip.ID, card, state)
		if split, ok := splitsByGame[card.ID]; ok {
			view.SpreadSplit = split.spread
			view.TotalSplit = split.total
		}
		if info, ok := insightsByGame[card.ID]; ok {
			view.GradeBadges = info.Grades
			view.TopPlayersSummary = info.TopPlayersSummary
		}
		slate.Cards = append(slate.Cards, view)
	}
	return slate
}

type gameCardSplit struct {
	spread *SplitLineParts
	total  *SplitLineParts
}

func gameCardSplitLines(cards []board.GameCard, rows []board.Row, homeBook string) map[string]gameCardSplit {
	cardByID := make(map[string]board.GameCard, len(cards))
	for _, card := range cards {
		cardByID[card.ID] = card
	}
	out := make(map[string]gameCardSplit, len(cards))
	for _, row := range rows {
		if !row.LinesDiffer {
			continue
		}
		card, ok := cardByID[row.GameID]
		if !ok {
			continue
		}
		split := out[row.GameID]
		switch row.Market {
		case "SPREAD":
			if split.spread != nil {
				continue
			}
			wantTeam := favoredSpreadTeam(card)
			if wantTeam != "" && row.Team != wantTeam {
				continue
			}
			if badge := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook); badge != nil {
				badge.Prefix = row.Team
				badge.PlainChance = true
				split.spread = badge
			}
		case "TOTAL":
			if split.total != nil {
				continue
			}
			if row.Side != "" && row.Side != "OVER" {
				continue
			}
			if badge := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook); badge != nil {
				badge.Prefix = "O/U"
				badge.PlainChance = true
				split.total = badge
			}
		}
		out[row.GameID] = split
	}
	return out
}

func favoredSpreadTeam(card board.GameCard) string {
	spread := card.Lines.Spread
	if spread == nil {
		return ""
	}
	if spread.HomeLine != "" && strings.HasPrefix(spread.HomeLine, "-") {
		return card.Home
	}
	if spread.AwayLine != "" {
		return card.Away
	}
	if spread.HomeLine != "" {
		return card.Home
	}
	return ""
}

func (h *slipHandlers) buildPickDetail(
	ctx context.Context,
	slip db.Slip,
	game db.Game,
	card board.GameCard,
	rows []board.Row,
	legs []db.Leg,
	mine []db.Leg,
	state pickState,
	now time.Time,
	atLimit bool,
	remainingSlots int,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	preloadedSignals *board.BoardSignals,
) PickDetailView {
	var signals board.BoardSignals
	if preloadedSignals != nil {
		signals = *preloadedSignals
	} else {
		dbStart := time.Now()
		signals = h.boardSignalsForGame(ctx, slip.WeekID, game, legs, boardRowPlayerIDs(game.ID, rows))
		AddDBTiming(ctx, time.Since(dbStart))
	}

	boardStart := time.Now()
	detailRows := rows
	if state.Eligible && pickEligibleAllowed(slip) && slip.Status.IsEditable() {
		detailRows = filterIneligibleRows(rows, slip)
	}
	detailState := state
	if !slip.Status.IsEditable() {
		detailState.Signal = board.SignalNone
	}
	model := board.Detail(game, detailRows, board.Query{
		GroupBy:  detailState.GroupBy,
		Category: detailState.Category,
		Team:     detailState.Team,
		Signal:   detailState.Signal,
		Sort:     detailState.Sort,
		Now:      now,
		Signals:  signals,
	})
	detail := pickDetailView(
		slip.ID,
		model,
		detailState,
		atLimit,
		card.Unloaded,
		slip.Status.IsEditable(),
		homeBook,
	)
	detail.CanRefresh = slip.Status.IsEditable()
	applyVersusDetailMeta(&detail, slip, rows, detailState)
	if detailState.Category == "" {
		detail.Shelf = h.pickDetailFeaturedShelf(
			slip,
			game,
			rows,
			legs,
			mine,
			boardGames,
			boardStats,
			homeBook,
			now,
			remainingSlots,
			detailState,
		)
	}
	AddBoardTiming(ctx, time.Since(boardStart))
	return detail
}

// pickDetailFeaturedShelf mounts the Game shelf at the top of #pick-detail,
// narrowing its source rows to the active signal filter.
func (h *slipHandlers) pickDetailFeaturedShelf(
	slip db.Slip,
	game db.Game,
	rows []board.Row,
	legs, mine []db.Leg,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	now time.Time,
	remainingSlots int,
	state pickState,
) *FeaturedShelfView {
	if !slip.Status.IsEditable() || remainingSlots <= 0 {
		return nil
	}
	shelfState := state
	shelfState.GameID = game.ID
	return buildFeaturedGameShelf(featuredShelfInput{
		Slip: slip,
		View: &slips.View{
			Slip:    slip,
			Mine:    mine,
			Visible: legs,
		},
		Games:          []db.Game{game},
		Rows:           filterRowsBySignal(rows, state.Signal),
		BoardGames:     boardGames,
		BoardStats:     boardStats,
		HomeBook:       homeBook,
		Now:            now,
		RemainingSlots: remainingSlots,
		RiskMode:       state.riskMode(),
		Boost:          state.Boost,
		GameID:         game.ID,
		State:          shelfState,
	}, h.featuredStarterLoader())
}

// pickDetailView maps one game's detail model to the template's fields. The
// links keep the resolved tab and sort, so changing one keeps the other.
func pickDetailView(
	slipID int64,
	model board.GameDetail,
	state pickState,
	atLimit bool,
	unloaded bool,
	canRefresh bool,
	homeBook string,
) PickDetailView {
	activeCategory := state.Category
	if activeCategory == board.CategoryTeamTotals {
		activeCategory = board.CategoryLines
	}

	linkState := state
	linkState.GameID = model.Game.ID
	linkState.Category = activeCategory
	linkState.Team = model.Team
	linkState.Sort = model.Sort

	backState := state.Back()
	view := PickDetailView{
		SlipID:          slipID,
		GameID:          model.Game.ID,
		Matchup:         model.Game.Matchup,
		Away:            model.Game.Away,
		Home:            model.Game.Home,
		AwayLogo:        model.Game.AwayLogo,
		HomeLogo:        model.Game.HomeLogo,
		Venue:           model.Game.Venue,
		KickoffISO:      kickoffISO(model.Game.Kickoff),
		KickoffFallback: kickoffFallback(model.Game.Kickoff),
		GroupBy:         string(model.GroupBy),
		Category:        string(activeCategory),
		TeamFilter:      model.Team,
		Sort:            string(model.Sort),
		State:           linkState,
		StateFields:     linkState.HiddenFields(),
		RefreshURL:      linkState.DetailURL(slipID),
		BackHref:        backState.ResultsURL(slipID),
		BackPushURL:     backState.PageURL(slipID),
		FlatSection:     model.GroupBy == board.GroupByCategory && activeCategory != "" && len(model.Sections) == 1,
		Unloaded:        unloaded,
	}
	if activeCategory != "" {
		view.CategoryLabel = activeCategory.Label()
	}
	applyDetailSignal(&view, model.Signal, linkState, slipID)
	for _, option := range board.DetailGroupBys {
		view.Groups = append(view.Groups, detailChip(
			slipID, linkState, fieldGroup, string(option), option.Label(), 0, option == model.GroupBy))
	}
	if model.Game.Away != "" && model.Game.Home != "" {
		view.Teams = []PickChip{
			detailChip(slipID, linkState, fieldTeam, "", "All", 0, model.Team == ""),
			detailChip(
				slipID,
				linkState,
				fieldTeam,
				model.Game.Away,
				model.Game.Away,
				0,
				model.Team == model.Game.Away,
			),
			detailChip(
				slipID,
				linkState,
				fieldTeam,
				model.Game.Home,
				model.Game.Home,
				0,
				model.Team == model.Game.Home,
			),
		}
	}
	totalCount := 0
	for _, tab := range model.Tabs {
		totalCount += tab.Count
	}
	view.Tabs = append(view.Tabs, detailChip(
		slipID, linkState, fieldCat, "", "All", totalCount, activeCategory == ""))
	for _, tab := range model.Tabs {
		view.Tabs = append(view.Tabs, detailChip(
			slipID, linkState, fieldCat, string(tab.Category), tab.Label, tab.Count, tab.Category == activeCategory))
	}
	for _, option := range board.DetailSorts {
		if model.GroupBy == board.GroupByGrade && option == board.SortGrade {
			continue
		}
		if !canRefresh && option == board.SortHit {
			continue
		}
		view.Sorts = append(view.Sorts, detailChip(
			slipID, linkState, fieldSort, string(option), option.Label(), 0, option == model.Sort))
	}
	view.FiltersSummary, view.FiltersActive = detailFilterSummary(view, model)

	var pickedByLine map[string]int64
	var pickedCountByLine map[string]int
	if model.GroupBy == board.GroupByGrade {
		pickedByLine = make(map[string]int64)
		pickedCountByLine = make(map[string]int)
		for _, sec := range model.Sections {
			for _, row := range sec.Options {
				if row.Picked != 0 {
					key := row.PlayerID + "|" + board.LineKey(row.Market, row.Team, row.PlayerName, row.Line)
					pickedByLine[key] = row.Picked
					pickedCountByLine[key]++
				}
			}
		}
	}
	for i, sec := range model.Sections {
		isMarketTable := sec.Market != ""
		secView := PickDetailSectionView{
			Key:           sec.Key,
			Label:         sec.Label,
			Badge:         sec.Badge,
			Count:         sec.Count,
			IsMarketTable: isMarketTable,
			IsOU:          isMarketTable && sec.Market != "ANYTIME_TD",
			OpenByDefault: activeCategory != "" || i < 2,
		}
		if sec.Badge != "" {
			secView.BadgeClass = gameGradeBadgeClass(sec.Badge)
		}
		for _, group := range sec.Lines {
			lineView := pickLineGroupView(
				slipID, group, atLimit, linkState, isMarketTable, canRefresh, homeBook,
			)
			if isMarketTable {
				attachMarketRowMeta(&lineView, group, model.Game)
			}
			secView.Lines = append(secView.Lines, lineView)
		}
		for _, player := range sec.Players {
			secView.Players = append(
				secView.Players,
				pickPlayerView(slipID, player, model.Game, atLimit, linkState, canRefresh, homeBook),
			)
		}
		for _, row := range sec.Options {
			option := pickRowView(slipID, row, atLimit, linkState, canRefresh, homeBook)
			option.FromDetail = model.GroupBy == board.GroupByGrade
			if option.PickID == 0 && model.GroupBy == board.GroupByGrade {
				key := row.PlayerID + "|" + board.LineKey(row.Market, row.Team, row.PlayerName, row.Line)
				if pickedCountByLine[key] == 1 {
					option.UpdateID = pickedByLine[key]
				}
			}
			secView.Options = append(secView.Options, option)
		}
		view.Sections = append(view.Sections, secView)
	}

	view.Empty = len(view.Sections) == 0
	return view
}

// detailFilterSummary names the active secondary filters in one compact line
// and reports whether any differ from the defaults (all teams, Market grouping,
// Popular sort). Both the parts and the highlight flag come from the applied
// query state so they cannot disagree when a chip list omits an option.
func detailFilterSummary(view PickDetailView, model board.GameDetail) (string, bool) {
	parts := make([]string, 0, 3)
	if model.Team != "" {
		parts = append(parts, chipLabelFor(view.Teams, model.Team, model.Team))
	}
	parts = append(
		parts,
		chipLabelFor(view.Groups, string(model.GroupBy), model.GroupBy.Label()),
		chipLabelFor(view.Sorts, string(model.Sort), model.Sort.Label()),
	)
	active := model.Team != "" ||
		model.GroupBy != board.GroupByCategory ||
		model.Sort != board.SortPopular
	return strings.Join(parts, " · "), active
}

// chipLabelFor finds a chip's label by value, falling back when the chip list
// omits that option.
func chipLabelFor(chips []PickChip, value, fallback string) string {
	for _, chip := range chips {
		if chip.Value == value {
			return chip.Label
		}
	}
	return fallback
}

// applyDetailSignal fills the active signal chip and its clear links on an
// open game's detail view.
func applyDetailSignal(view *PickDetailView, signal board.SignalFilter, state pickState, slipID int64) {
	if signal == board.SignalNone {
		return
	}
	clearState := state.With(fieldSignal, "")
	view.Signal = string(signal)
	view.SignalLabel = signal.Label()
	view.SignalClearHref = clearState.ResultsURL(slipID)
	view.SignalClearPushURL = clearState.PageURL(slipID)
}

func attachMarketRowMeta(view *PickLineGroupView, group board.LineGroup, game board.GameCard) {
	view.MarketRow = true
	view.PlayerName = group.Player
	view.Initials = Initials(group.Player)
	view.HeadshotURL = group.HeadshotURL
	view.Position = group.Position
	view.Team = group.Team
	view.TeamLogo = teamLogoForGame(group.Team, game)
	for i := range view.Options {
		view.Options[i].FromMarket = true
	}
	if view.PickedAlt != nil {
		view.PickedAlt.FromMarket = true
	}
	for i := range view.Alts {
		for j := range view.Alts[i].Options {
			view.Alts[i].Options[j].FromMarket = true
		}
	}
}

func pickPlayerView(
	slipID int64,
	player board.PlayerGroup,
	game board.GameCard,
	atLimit bool,
	linkState pickState,
	canRefresh bool,
	homeBook string,
) PickPlayerView {
	card := PickPlayerView{
		Name:        player.Name,
		Initials:    Initials(player.Name),
		HeadshotURL: player.HeadshotURL,
		Position:    player.Position,
		Team:        player.Team,
		TeamLogo:    teamLogoForGame(player.Team, game),
	}
	for _, group := range player.Lines {
		card.Lines = append(
			card.Lines,
			pickLineGroupView(slipID, group, atLimit, linkState, true, canRefresh, homeBook),
		)
	}
	return card
}

// teamLogoForGame resolves a player's team logo from the game's away/home team.
func teamLogoForGame(team string, game board.GameCard) string {
	switch {
	case team == "":
		return ""
	case strings.EqualFold(team, game.Away):
		return game.AwayLogo
	case strings.EqualFold(team, game.Home):
		return game.HomeLogo
	default:
		return ""
	}
}

// detailChip builds one tab or sort link for the open game's detail.
func detailChip(
	slipID int64,
	state pickState,
	field pickField,
	value, label string,
	count int,
	active bool,
) PickChip {
	next := state.With(field, value)
	return PickChip{
		Value:   value,
		Label:   label,
		Href:    next.DetailURL(slipID),
		PushURL: next.PageURL(slipID),
		Count:   count,
		Active:  active,
	}
}

// countPickedGroupLegs returns the ID of the last picked leg in the group,
// primary or alt, and how many legs are picked.
func countPickedGroupLegs(group board.LineGroup) (int64, int) {
	var pickedID int64
	picked := 0
	for _, row := range group.Options {
		if row.Picked != 0 {
			pickedID = row.Picked
			picked++
		}
	}
	for _, altGroup := range group.Alts {
		for _, row := range altGroup.Options {
			if row.Picked != 0 {
				pickedID = row.Picked
				picked++
			}
		}
	}
	return pickedID, picked
}

// pickAltGroupViews maps a group's tucked alt rungs to the template. When the
// slip holds exactly one leg in the group, unpicked rungs swap that leg.
func pickAltGroupViews(
	slipID int64,
	alts []board.LineGroup,
	atLimit bool,
	state pickState,
	prop bool,
	canRefresh bool,
	homeBook string,
	pickedID int64,
	picked int,
) []PickAltGroupView {
	out := make([]PickAltGroupView, 0, len(alts))
	for _, altGroup := range alts {
		altView := PickAltGroupView{Label: lineGroupLabel(altGroup)}
		for _, row := range altGroup.Options {
			option := pickRowView(slipID, row, atLimit, state, canRefresh, homeBook)
			if option.PickID == 0 && picked == 1 {
				option.UpdateID = pickedID
			}
			if prop || row.IsAlt {
				option.Text = propOptionText(row)
			}
			altView.Options = append(altView.Options, option)
		}
		if len(altView.Options) == 2 {
			altView.IsOU, altView.SharedLine = overUnderPair(
				altView.Options[0].Side, altView.Options[0].Line,
				altView.Options[1].Side, altView.Options[1].Line,
			)
		}
		out = append(out, altView)
	}
	return out
}

// pickLineGroupView maps one line's sides to the template. A prop line shows a
// short option such as "Over 245.5" because the player card already says whose
// line it is. When one side is picked, the other side's button updates that leg
// through PUT instead of adding a second one.
func pickLineGroupView(
	slipID int64,
	group board.LineGroup,
	atLimit bool,
	state pickState,
	prop bool,
	canRefresh bool,
	homeBook string,
) PickLineGroupView {
	view := PickLineGroupView{Label: lineGroupLabel(group), ID: lineGroupID(group)}
	pickedID, picked := countPickedGroupLegs(group)
	for _, row := range group.Options {
		option := pickRowView(slipID, row, atLimit, state, canRefresh, homeBook)
		if option.PickID == 0 && picked == 1 {
			option.UpdateID = pickedID
		}
		if prop {
			option.Text = propOptionText(row)
		}
		view.Options = append(view.Options, option)
	}
	if len(view.Options) == 2 {
		view.IsOU, view.SharedLine = overUnderPair(
			view.Options[0].Side, view.Options[0].Line,
			view.Options[1].Side, view.Options[1].Line,
		)
	}
	if view.IsOU {
		if movement := marketLineHeaderMovement(group.Options); movement != nil {
			if len(group.Options) > 0 {
				movement.From = pickFromURL(slipID, group.Options[0].GameID)
			}
			view.Movement = movement
			for i := range view.Options {
				opt := &view.Options[i]
				if opt.Movement != nil &&
					opt.Movement.Perspective == string(analyzer.MovePerspectiveMarket) &&
					opt.Movement.LineChanged {
					opt.Movement = nil
				}
			}
		}
	}
	if view.IsOU {
		for _, opt := range view.Options {
			if opt.PickID != 0 && opt.SplitLine != nil {
				view.SplitLine = opt.SplitLine
				break
			}
		}
		if view.SplitLine == nil {
			for _, opt := range view.Options {
				if opt.SplitLine != nil {
					view.SplitLine = opt.SplitLine
					break
				}
			}
		}
	}
	view.Alts = pickAltGroupViews(
		slipID, group.Alts, atLimit, state, prop, canRefresh, homeBook, pickedID, picked,
	)
	view.AltToggleLabel = altToggleLabel(group.Market, len(view.Alts))
	if group.PickedAlt != nil {
		pickedAlt := pickRowView(slipID, *group.PickedAlt, atLimit, state, canRefresh, homeBook)
		pickedAlt.Text = propOptionText(*group.PickedAlt)
		view.PickedAlt = &pickedAlt
	}
	return view
}

// lineGroupLabel names a line above its sides. A team total reads with its team
// so the Lines tab does not show two anonymous totals.
func lineGroupLabel(group board.LineGroup) string {
	if group.Market == "TEAM_TOTAL" && group.Team != "" {
		return group.Team + " team total"
	}
	return group.Label
}

// propOptionText is a prop side's short label inside a player card.
func propOptionText(row board.Row) string {
	if row.Market == "ANYTIME_TD" || row.Side == "YES" {
		if tier := db.MultiTDLabel(row.Line); tier != "" {
			return tier
		}
		return "Yes"
	}
	text := titleSide(row.Side)
	if row.Line != nil {
		text += " " + formatFloat(*row.Line)
	}
	return text
}

// pickGameCardView maps one slate card to the template's fields.
func pickGameCardView(slipID int64, card board.GameCard, state pickState) PickGameCardView {
	open := state.OpenGame(card.ID)
	return PickGameCardView{
		SlipID:          slipID,
		ID:              card.ID,
		Matchup:         card.Matchup,
		Venue:           card.Venue,
		Weather:         gameWeatherSummary(card),
		Away:            card.Away,
		Home:            card.Home,
		AwayLogo:        card.AwayLogo,
		HomeLogo:        card.HomeLogo,
		KickoffISO:      kickoffISO(card.Kickoff),
		KickoffFallback: kickoffFallback(card.Kickoff),
		Spread:          spreadSummary(card),
		Total:           totalSummary(card),
		Moneyline:       moneylineSummary(card),
		Props:           card.Props,
		HasProps:        card.HasProps,
		Unloaded:        card.Unloaded,
		Href:            open.ResultsURL(slipID),
		PushURL:         open.PageURL(slipID),
		Active:          state.GameID == card.ID,
	}
}

// gameWeatherSummary formats a compact dome/weather badge with an emoji.
func gameWeatherSummary(card board.GameCard) string {
	if card.Indoor {
		return "🏟️ Dome"
	}
	var emoji string
	switch {
	case card.PrecipIN != nil && *card.PrecipIN > 0:
		if card.TempF != nil && *card.TempF <= 32 {
			emoji = "❄️"
		} else {
			emoji = "🌧️"
		}
	case (card.WindMPH != nil && *card.WindMPH >= 15) || (card.WindGustMPH != nil && *card.WindGustMPH >= 25):
		emoji = "💨"
	case card.TempF != nil && *card.TempF <= 32:
		emoji = "🥶"
	case card.TempF != nil:
		emoji = "☀️"
	}
	var parts []string
	if card.TempF != nil {
		parts = append(parts, fmt.Sprintf("%.0f°F", *card.TempF))
	}
	if card.WindMPH != nil && *card.WindMPH >= 5 {
		parts = append(parts, fmt.Sprintf("%.0f mph", *card.WindMPH))
	}
	metrics := strings.Join(parts, " · ")
	if emoji != "" && metrics != "" {
		return emoji + " " + metrics
	}
	if emoji != "" {
		return emoji
	}
	return metrics
}

// spreadSummary prints the favored side of the spread (or the available side
// when only one is stored), omitting standard -110 juice.
func spreadSummary(card board.GameCard) string {
	spread := card.Lines.Spread
	if spread == nil {
		return ""
	}
	if spread.HomeLine != "" && strings.HasPrefix(spread.HomeLine, "-") {
		return withNonStandardPrice(card.Home+" "+spread.HomeLine, spread.HomeOdds)
	}
	if spread.AwayLine != "" {
		return withNonStandardPrice(card.Away+" "+spread.AwayLine, spread.AwayOdds)
	}
	if spread.HomeLine != "" {
		return withNonStandardPrice(card.Home+" "+spread.HomeLine, spread.HomeOdds)
	}
	return ""
}

// totalSummary prints the over/under total line without redundant -110 juice.
func totalSummary(card board.GameCard) string {
	total := card.Lines.Total
	if total == nil {
		return ""
	}
	if total.Line != "" {
		return "O/U " + total.Line
	}
	return "O/U"
}

// moneylineSummary prints away / home moneyline odds concisely.
func moneylineSummary(card board.GameCard) string {
	moneyline := card.Lines.Moneyline
	if moneyline == nil {
		return ""
	}
	if moneyline.AwayOdds != "" && moneyline.HomeOdds != "" {
		return moneyline.AwayOdds + " / " + moneyline.HomeOdds
	}
	if moneyline.AwayOdds != "" {
		return card.Away + " " + moneyline.AwayOdds
	}
	if moneyline.HomeOdds != "" {
		return card.Home + " " + moneyline.HomeOdds
	}
	return ""
}

// withNonStandardPrice appends a price in parentheses when it differs from -110.
func withNonStandardPrice(label, price string) string {
	if price == "" || price == "-110" {
		return label
	}
	return label + " (" + price + ")"
}

// kickoffISO is the UTC value a time element carries.
func kickoffISO(kickoff time.Time) string {
	if kickoff.IsZero() {
		return ""
	}
	return kickoff.UTC().Format(timeRFC3339)
}

// eastern is the zone the server's no-JavaScript fallback reads in.
var eastern = loadEastern()

func loadEastern() *time.Location {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.UTC
	}
	return location
}

// kickoffFallback is the neutral ET time the server renders before app.js
// replaces it with the reader's local zone.
func kickoffFallback(kickoff time.Time) string {
	if kickoff.IsZero() {
		return ""
	}
	return kickoff.In(eastern).Format("Mon 3:04 PM") + " ET"
}

// pickDockData loads the dock and tray for a request.
func (h *slipHandlers) pickDockData(ctx context.Context, slip db.Slip) (PickDockView, error) {
	return h.pickDockDataWithBoost(ctx, slip, board.BoostGoal{})
}

func (h *slipHandlers) pickDockDataWithBoost(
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

	var boardRows []board.Row
	if slip.Status.IsEditable() && len(view.Mine) > 0 {
		boardStart := time.Now()
		loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
			WeekID:   slip.WeekID,
			AllGames: view.WeekGames,
			Games:    view.Games,
			HomeBook: homeBook,
			Mine:     view.Mine,
			Now:      now,
		})
		AddBoardTiming(ctx, time.Since(boardStart))
		if err != nil {
			return PickDockView{}, err
		}
		boardRows = loaded.Rows
	}
	dock, err := h.dockFrom(ctx, view, boardRows, homeBook, now)
	if err != nil {
		return PickDockView{}, err
	}
	attachDockBoost(&dock, boost, view.Mine, boardRows)
	return dock, nil
}

// dockFrom shapes the viewer's legs, their analyzer warnings, and the combined
// price the dock shows.
func (h *slipHandlers) dockFrom(
	ctx context.Context,
	view slips.View,
	boardRows []board.Row,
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
	trayLegs, combinedLegs, hasSameGame := buildTrayLegs(
		slip, view.Mine, lockedGames, rowByLegID, homeBook, isDraft, view.Games, now, viewerID,
	)
	dock.Legs = trayLegs
	dock.HasSameGameLegs = hasSameGame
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
	sigStart := time.Now()
	reviewed := analyzer.ReviewSlipFromStore(ctx, h.deps.Store, now, slip.WeekID, view.Games, visibleLegs, names)
	AddDBTiming(ctx, time.Since(sigStart))
	boardStart := time.Now()
	review := reviewForOwner(
		newSlipReviewView(reviewed.Review, visibleLegs, names, pickFromURL(slip.ID, "")),
		viewerID,
	)
	dock.Review = review
	dock.HasConstructionReview = len(review.Lints) > 0
	dock.SlipNotes = traySlipNotes(review.Lints)
	// Every construction finding renders as a heads-up note: red and green
	// findings under their leg rows and the rest in the slip-wide line, so the
	// tag strip keeps only the grade and pacing tags.
	dock.Review.Lints = nil
	legHits := reviewLegHits(reviewed.Review.Legs)
	for i := range dock.Legs {
		legID := dock.Legs[i].ID
		dock.Legs[i].Review = review.Legs[legID]
		dock.Legs[i].PriceChance = dock.Legs[i].PriceChance.withHitChance(legHits[legID])
		dock.Legs[i].LintBadges = trayLintBadgesForLeg(legID, review.Lints)
	}

	breakdown := reviewed.ForViewer(view.Mine).ChanceBreakdown()
	AddBoardTiming(ctx, time.Since(boardStart))
	dock.Breakdown = newSlipCompoundingView(breakdown)
	applyPlayerEstimateComparison(&dock.Breakdown, breakdown, view.Mine, viewerID)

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
	conviction := convictionInputFromLegs(view.Mine, breakdown.Steps, viewerID)
	if err := h.attachTrayBankroll(
		ctx, &dock, slip, viewerID, view.Mine, combined, breakdown.FairCombinedProb, conviction, now,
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

// attachTrayBankroll fills the pick tray's suggested stake and soft limit note
// from the viewer's own legs only. It never alters or blocks a pick.
func (h *slipHandlers) attachTrayBankroll(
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
) ([]TrayLegView, []parlay.Leg, bool) {
	trayLegs := make([]TrayLegView, 0, len(mine))
	combinedLegs := make([]parlay.Leg, 0, len(mine))
	gameLegCounts := make(map[string]int, len(mine))
	gameByID := make(map[string]db.Game, len(games))
	for _, game := range games {
		gameByID[game.ID] = game
	}
	for _, leg := range mine {
		locked := !isDraft && leg.GameID != nil && lockedGames[*leg.GameID]
		if leg.Result.Counts() && leg.GameID != nil && *leg.GameID != "" {
			gameLegCounts[*leg.GameID]++
		}
		sideBadge, sideClass := legSideBadge(leg.Side)
		rowName, rowLine := legRowLabels(leg)
		tileTop, tileLine := tileLabels(leg)
		priceChance := newPriceChanceView(leg.Odds, analyzer.HitChance{})
		priceChance.HideChance = true
		priceChance.PriceClass = "ui-odds"
		priceChance.AriaLabel = priceChance.ariaLabel()
		trayLeg := TrayLegView{
			ID:          leg.ID,
			Selection:   leg.Selection,
			RowName:     rowName,
			RowLine:     rowLine,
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
	hasSameGame := false
	for _, count := range gameLegCounts {
		if count >= 2 {
			hasSameGame = true
			break
		}
	}
	return trayLegs, combinedLegs, hasSameGame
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

// trayLintShownOnLeg reports whether a construction finding renders as a
// sentence under the legs it names. Red conflicts and green stacks do; yellow
// heads-ups describe the whole build and stay in the slip-wide line.
func trayLintShownOnLeg(lint LintView) bool {
	return lint.SeverityKey == "red" || lint.SeverityKey == "green"
}

// traySlipNotes returns the construction findings that render in the sheet's
// slip-wide heads-up line. Red and green findings already render under their
// leg rows, so the slip-wide line carries the remaining yellow heads-ups.
func traySlipNotes(lints []LintView) []LintView {
	var notes []LintView
	for _, lint := range lints {
		if trayLintShownOnLeg(lint) {
			continue
		}
		notes = append(notes, lint)
	}
	return notes
}

func trayLintBadgesForLeg(legID int64, lints []LintView) []TrayLintBadgeView {
	var badges []TrayLintBadgeView
	for _, lint := range lints {
		if !trayLintShownOnLeg(lint) {
			continue
		}
		for _, leg := range lint.Legs {
			if leg.LegID == legID {
				badges = append(badges, TrayLintBadgeView{
					Code:        lint.Code,
					SeverityKey: lint.SeverityKey,
					Label:       lint.Title,
					Title:       lint.Detail,
				})
				break
			}
		}
	}
	return badges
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

// signalChips builds the slate's signal filter links from the pre-filter counts.
// Tapping the active signal chip clears the filter.
func signalChips(slipID int64, counts map[board.SignalFilter]int, state pickState) []PickChip {
	chips := make([]PickChip, 0, len(board.SignalFilters))
	for _, signal := range board.SignalFilters {
		next := state.With(fieldSignal, string(signal))
		if state.Signal == signal {
			next = state.With(fieldSignal, "")
		}
		chips = append(chips, PickChip{
			Value:   string(signal),
			Label:   signal.Label(),
			Href:    next.ResultsURL(slipID),
			PushURL: next.PageURL(slipID),
			Count:   counts[signal],
			Active:  state.Signal == signal,
		})
	}
	return chips
}

// windowChips builds the kickoff-window filter links.
func windowChips(slipID int64, counts map[board.Window]int, state pickState) []PickChip {
	anyTime := state.With(fieldWindow, "")
	chips := []PickChip{{
		Value:   "",
		Label:   "Any time",
		Href:    anyTime.ResultsURL(slipID),
		PushURL: anyTime.PageURL(slipID),
		Active:  state.Window == "",
	}}
	for _, window := range board.Windows {
		if counts[window] == 0 && state.Window != window {
			continue
		}
		next := state.With(fieldWindow, string(window))
		chips = append(chips, PickChip{
			Value:   string(window),
			Label:   window.Label(),
			Href:    next.ResultsURL(slipID),
			PushURL: next.PageURL(slipID),
			Count:   counts[window],
			Active:  state.Window == window,
		})
	}
	return chips
}

// slateHref is the slate's own refresh URL. The element includes the search
// form's current values, so a tab or sort swap reaches the slate too.
func slateHref(slipID int64) string {
	return fmt.Sprintf("/slips/%d/pick/slate", slipID)
}

// pickLineID is the DOM id of one line's pair row. The swap sheet targets it so
// an update swaps that row and nothing else.
func pickLineID(gameID, market, team, player string, line *float64) string {
	key := gameID + "|" + board.LineKey(market, team, player, line)
	slug := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '-'
		}
	}, key)
	return "pick-line-" + slug
}

// lineGroupID is the DOM id of a line group. A player who only has alt rungs
// has no primary options, so the id falls back to the first alt's game.
func lineGroupID(group board.LineGroup) string {
	var gameID string
	switch {
	case len(group.Options) > 0:
		gameID = group.Options[0].GameID
	case len(group.Alts) > 0 && len(group.Alts[0].Options) > 0:
		gameID = group.Alts[0].Options[0].GameID
	default:
		return ""
	}
	return pickLineID(gameID, group.Market, group.Team, group.Player, group.Line)
}

// altToggleLabel is the text on the alt drawer's disclosure toggle.
func altToggleLabel(market string, n int) string {
	if n == 0 {
		return ""
	}
	if market == "ANYTIME_TD" {
		return "2+ / 3+ TDs"
	}
	return fmt.Sprintf("Alt lines (%d)", n)
}

// overUnderPair reports whether two sides are an Over/Under pair, and the line
// they share when both sides read the same one.
func overUnderPair(overSide, overLine, underSide, underLine string) (bool, string) {
	if overSide != "OVER" || underSide != "UNDER" {
		return false, ""
	}
	if overLine != "" && overLine == underLine {
		return true, overLine
	}
	return true, ""
}

// pickRowView maps a built row to the template's fields.
func pickRowView(
	slipID int64,
	row board.Row,
	atLimit bool,
	state pickState,
	canRefresh bool,
	homeBook string,
) PickRowView {
	sel := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	from := pickFromURL(slipID, row.GameID)
	priceChance := newPriceChanceView(row.Odds, row.Report.Hit)
	priceChance.HideChance = true
	priceChance.AriaLabel = priceChance.ariaLabel()
	priceChance.LiveKey = pickRowKeyParts(row.GameID, row.Market, row.Team, row.PlayerName, row.Side) + ":price"
	priceChance.PriceClass = "ui-odds shrink-0"
	splitLine := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook)
	if splitLine != nil {
		splitLine.From = from
	}
	view := PickRowView{
		SlipID:             slipID,
		GameID:             row.GameID,
		Market:             row.Market,
		Team:               row.Team,
		PlayerName:         row.PlayerName,
		PlayerID:           row.PlayerID,
		Side:               row.Side,
		Odds:               row.Odds,
		Price:              formatOdds(row.Odds),
		PriceChance:        priceChance,
		Text:               row.Text,
		PickID:             row.Picked,
		AtLimit:            atLimit,
		ResearchURL:        betResearchHrefWithLine(sel, from, slipID, row.Line, row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, from, slipID, row.Line, row.IsAlt),
		ComboWarning:       row.ComboWarning,
		SplitLine:          splitLine,
		IsAlt:              row.IsAlt,
		Review:             legReviewView(row.Report, from),
	}
	if row.Line != nil {
		view.Line = formatFloat(*row.Line)
	}
	if row.Picked != 0 {
		if movement := unplacedMovementView(row); movement != nil {
			movement.From = from
			view.Movement = movement
			view.CanRefresh = canRefresh
		}
	} else if movement := marketMovementView(row); movement != nil {
		movement.From = from
		view.Movement = movement
	}
	if atLimit && row.Picked == 0 {
		view.SwapURL = state.SwapURL(slipID, view)
	}
	return view
}

// splitLineBadge builds an explicit DK vs. FD split-line note ordered with
// the viewer's homeBook first whenever both books quote different lines. Each
// book's price carries its de-vigged two-way hit chance when both sides exist.
// The row's own buttons show the primary book's line and price, so the parts
// also name the other book as the alternate a pick row can show on its own.
func splitLineBadge(market string, dk, fd *board.BookQuote, linesDiffer bool, homeBook string) *SplitLineParts {
	if !linesDiffer || dk == nil || fd == nil {
		return nil
	}
	items := []SplitLineItem{
		splitLineItem("draftkings", "DK", market, dk),
		splitLineItem("fanduel", "FD", market, fd),
	}
	if db.NormalizeBook(homeBook) == "fanduel" {
		items[0], items[1] = items[1], items[0]
	}
	parts := &SplitLineParts{Items: items}
	rawItems := make([]string, 0, len(items))
	for _, item := range items {
		text := item.Code
		if item.Line != "" {
			text += " " + item.Line
		}
		if item.PriceChance.AriaLabel != "" {
			text += " · " + item.PriceChance.AriaLabel
		}
		rawItems = append(rawItems, text)
	}
	parts.Raw = strings.Join(rawItems, " · ")
	// board.dualBookPrice prices the row from DraftKings only for a DraftKings
	// home book, and from FanDuel otherwise.
	primary := "fanduel"
	if db.NormalizeBook(homeBook) == "draftkings" {
		primary = "draftkings"
	}
	for _, item := range items {
		if item.Book != primary {
			alternate := item
			parts.Alternate = &alternate
		}
	}
	return parts
}

func splitLineItem(book, code, market string, quote *board.BookQuote) SplitLineItem {
	lineText := ""
	if quote.Line != nil {
		lineText = formatFloat(*quote.Line)
		if market == "SPREAD" && *quote.Line > 0 {
			lineText = "+" + lineText
		}
	}
	hit := analyzer.HitChanceFromTwoWay(quote.Odds, quote.OppOdds)
	// A split-line comparison is dense, so the pair drops the words beside the
	// chance. The aria label still reads the whole thing.
	priceChance := newPriceChanceView(quote.Odds, hit).compact()
	rowPriceChance := priceChance.withoutChance()
	rowPriceChance.PriceClass = "ui-odds shrink-0"
	return SplitLineItem{
		Book:           book,
		Code:           code,
		Line:           lineText,
		PriceChance:    priceChance,
		RowPriceChance: rowPriceChance,
		Review:         LegReviewView{Hit: hitChanceView(hit)},
	}
}

// timeRFC3339 is the layout every time element uses.
const timeRFC3339 = time.RFC3339

// pickRowFromLeg shapes one option from a stored leg. It is the fallback for a
// line the board can no longer rebuild, such as a custom pick with no odds.
func pickRowFromLeg(slip db.Slip, leg db.Leg) PickRowView {
	sel := db.LegSelection(leg)
	from := pickFromURL(slip.ID, db.StringValue(leg.GameID))
	rawChance := analyzer.HitChanceFromPrice(leg.Odds)
	priceChance := newPriceChanceView(leg.Odds, rawChance)
	priceChance.LiveKey = pickRowKeyParts(
		db.StringValue(leg.GameID),
		leg.MarketType,
		db.StringValue(leg.Team),
		db.StringValue(leg.PlayerName),
		db.StringValue(leg.Side),
	) + ":price"
	priceChance.PriceClass = "ui-odds shrink-0"
	view := PickRowView{
		SlipID:             slip.ID,
		GameID:             db.StringValue(leg.GameID),
		Market:             leg.MarketType,
		Team:               db.StringValue(leg.Team),
		PlayerName:         db.StringValue(leg.PlayerName),
		PlayerID:           db.StringValue(leg.PlayerID),
		Side:               db.StringValue(leg.Side),
		Odds:               leg.Odds,
		Price:              formatOdds(leg.Odds),
		PriceChance:        priceChance,
		Text:               leg.Selection,
		PickID:             leg.ID,
		ResearchURL:        betResearchHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt),
		IsAlt:              leg.IsAlt,
	}
	if leg.Line != nil {
		view.Line = formatFloat(*leg.Line)
	}
	return view
}

func pickFromURL(slipID int64, gameID string) string {
	if gameID == "" {
		return fmt.Sprintf("/slips/%d/pick", slipID)
	}
	return fmt.Sprintf("/slips/%d/pick?game=%s", slipID, url.QueryEscape(gameID))
}

// pickPairRow rebuilds one line's row after a pick from the board, so both
// sides come back with their current picked state. picked says whether the leg
// is still on the slip; a deleted leg has no option left in the rebuilt board.
func (h *slipHandlers) pickPairRow(
	ctx context.Context,
	slip db.Slip,
	leg db.Leg,
	picked bool,
) PickLineGroupView {
	fallback := func() PickLineGroupView {
		row := pickRowFromLeg(slip, leg)
		if !picked {
			row.PickID = 0
		}
		return PickLineGroupView{
			ID: pickLineID(
				db.StringValue(leg.GameID),
				leg.MarketType,
				db.StringValue(leg.Team),
				db.StringValue(leg.PlayerName),
				leg.Line,
			),
			Options: []PickRowView{row},
		}
	}
	gameID := db.StringValue(leg.GameID)
	if gameID == "" {
		return fallback()
	}
	user, homeBook, q := h.pickViewer(ctx, board.Query{})
	now := q.Now
	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesForReveal)
	if err != nil {
		return fallback()
	}
	loaded, err := h.deps.Board.LoadGame(ctx, board.GameRequest{
		GameID:      gameID,
		HomeBook:    homeBook,
		Mine:        picks.Mine,
		Now:         now,
		IncludeAlts: true,
		WithSignals: slip.Status.IsEditable(),
	})
	if err != nil {
		return fallback()
	}
	var playerIDs []string
	if leg.PlayerID != nil && *leg.PlayerID != "" {
		playerIDs = []string{*leg.PlayerID}
	}
	signals := h.boardSignalsForGame(ctx, slip.WeekID, loaded.Game, picks.Visible, playerIDs)
	if group, ok := board.LineGroupForLeg(loaded.Game, loaded.Rows, leg, signals); ok {
		groupView := pickLineGroupView(
			slip.ID,
			group,
			len(picks.Mine) >= pickLegLimit(slip),
			pickState{},
			isPlayerMarket(group.Market),
			slip.Status.IsEditable(),
			homeBook,
		)
		applyVersusLineGroupRules(&groupView, group, slip)
		return groupView
	}
	return fallback()
}

func (h *slipHandlers) pickMarketPairRow(ctx context.Context, slip db.Slip, leg db.Leg, picked bool) PickLineGroupView {
	view := h.pickPairRow(ctx, slip, leg, picked)
	gameID := db.StringValue(leg.GameID)
	if gameID != "" {
		if game, err := h.deps.Store.GameByID(ctx, gameID); err == nil {
			team := db.StringValue(leg.Team)
			playerName := db.StringValue(leg.PlayerName)
			var headshot, position string
			if roster, err := h.deps.Store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam}); err == nil {
				for _, rp := range roster {
					if (leg.PlayerID != nil && *leg.PlayerID != "" && rp.AthleteID == *leg.PlayerID) ||
						(strings.EqualFold(rp.FullName, playerName) && strings.EqualFold(rp.Team, team)) {
						headshot = rp.HeadshotURL
						position = rp.Position
						break
					}
				}
			}
			view.MarketRow = true
			view.PlayerName = playerName
			view.Initials = Initials(playerName)
			view.HeadshotURL = headshot
			view.Position = position
			view.Team = team
			view.TeamLogo = teamLogoForGame(team, board.GameCard{
				Away:     game.AwayTeam,
				Home:     game.HomeTeam,
				AwayLogo: db.StringValue(game.AwayLogo),
				HomeLogo: db.StringValue(game.HomeLogo),
			})
			for i := range view.Options {
				view.Options[i].FromMarket = true
			}
			if view.PickedAlt != nil {
				view.PickedAlt.FromMarket = true
			}
			for i := range view.Alts {
				for j := range view.Alts[i].Options {
					view.Alts[i].Options[j].FromMarket = true
				}
			}
		}
	}
	return view
}

// refreshViewFromRow builds the form payload to sync a drifted leg to row.
func refreshViewFromRow(row board.Row) *LegRefreshView {
	line := ""
	if row.Line != nil {
		line = formatFloat(*row.Line)
	}
	return &LegRefreshView{
		GameID:     row.GameID,
		Market:     row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
		Line:       line,
		Odds:       row.Odds,
	}
}

// sameBoardLine reports whether two legs sit on the same board line group, so a
// switch needs only that row refreshed. A leg that moves to another market,
// player, or game leaves a stale row behind, and the board needs a full refresh.
func sameBoardLine(left, right db.Leg) bool {
	return db.SameLineGroup(db.LegSelection(left), db.LegSelection(right))
}

// legsForUser returns one person's legs.
func legsForUser(legs []db.Leg, userID int64) []db.Leg {
	mine := make([]db.Leg, 0)
	for _, leg := range legs {
		if leg.UserID == userID {
			mine = append(mine, leg)
		}
	}
	return mine
}

// weekTeams lists the teams playing in a week.
func weekTeams(games []db.Game) []string {
	seen := make(map[string]bool, len(games)*2)
	teams := make([]string, 0, len(games)*2)
	for _, game := range games {
		for _, team := range []string{game.AwayTeam, game.HomeTeam} {
			if team == "" || seen[team] {
				continue
			}
			seen[team] = true
			teams = append(teams, team)
		}
	}
	return teams
}

// intFromString reads an integer, defaulting to zero.
func intFromString(raw string) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return value
}

// floatPointer parses a decimal, or returns nil when it is blank or invalid.
func floatPointer(raw string) *float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return nil
	}
	return &value
}

func boardRowPlayerIDs(gameID string, rows []board.Row) []string {
	seen := make(map[string]struct{})
	var ids []string
	for _, row := range rows {
		if row.GameID != gameID || row.PlayerID == "" {
			continue
		}
		if _, ok := seen[row.PlayerID]; ok {
			continue
		}
		seen[row.PlayerID] = struct{}{}
		ids = append(ids, row.PlayerID)
	}
	return ids
}

// boardSignalsFromPreloaded builds board.BoardSignals from already-loaded
// roster, team EPA, and player usage maps without querying SQLite.
func boardSignalsFromPreloaded(
	legs []db.Leg,
	rosters []db.RosterPlayer,
	teamEPA map[string]*analyzer.TeamDefenseProfile,
	playerUsage map[string]*analyzer.PlayerUsage,
) board.BoardSignals {
	slipLegs := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		slipLegs = append(slipLegs, analyzer.LegFromDB(leg, ""))
	}
	positionByID := make(map[string]string, len(rosters))
	for _, player := range rosters {
		if player.Position != "" {
			positionByID[player.AthleteID] = db.NormalizePosition(player.Position)
		}
	}
	for i := range slipLegs {
		if slipLegs[i].Position == "" && slipLegs[i].PlayerID != "" {
			slipLegs[i].Position = positionByID[slipLegs[i].PlayerID]
		}
	}
	signals := board.BoardSignals{
		TeamEPA:  teamEPA,
		SlipLegs: slipLegs,
	}
	if len(playerUsage) > 0 {
		signals.PlayerUsage = playerUsage
	}
	return signals
}

// boardSignalsForGame loads optional nflverse team EPA, player usage, game
// injuries, and open-slip legs for one game's pick board. Missing or stale
// nflverse data fails soft with nil maps.
func (h *slipHandlers) boardSignalsForGame(
	ctx context.Context,
	weekID int64,
	game db.Game,
	legs []db.Leg,
	playerIDs []string,
) board.BoardSignals {
	var rosters []db.RosterPlayer
	if loaded, err := h.deps.Store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam}); err == nil {
		rosters = loaded
	}
	teamEPA, playerUsage := analyzer.LoadGameSignals(ctx, h.deps.Store, h.deps.now(), weekID, playerIDs)
	return boardSignalsFromPreloaded(legs, rosters, teamEPA, playerUsage)
}

func (h *slipHandlers) loadBoardSignalsForRows(
	ctx context.Context,
	now time.Time,
	weekID int64,
	games []db.Game,
	rows []board.Row,
) (map[string]analyzer.Game, map[string]analyzer.PlayerStats) {
	playerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.PlayerID != "" {
			playerIDs = append(playerIDs, row.PlayerID)
		}
	}
	return analyzer.LoadBoardSignals(ctx, h.deps.Store, now, weekID, games, playerIDs)
}

type gameCardInsights struct {
	Grades            []GameGradeBadge
	TopPlayersSummary string
}

func gameGradeBadgeClass(tag string) string {
	return priceTagClass(analyzer.PriceTag(tag))
}

func gameCardInsightsByGame(
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
) map[string]gameCardInsights {
	if len(games) == 0 || len(rows) == 0 || len(boardGames) == 0 {
		return nil
	}
	rowsByGame := make(map[string][]board.Row, len(games))
	for _, row := range rows {
		if row.GameID != "" {
			rowsByGame[row.GameID] = append(rowsByGame[row.GameID], row)
		}
	}
	priceTags := analyzer.PriceTags()
	insights := make(map[string]gameCardInsights, len(games))
	for _, game := range games {
		gameRows := rowsByGame[game.ID]
		if len(gameRows) == 0 {
			continue
		}
		tagCounts := make(map[analyzer.PriceTag]int, len(priceTags))
		playerScores := make(map[string]int)
		for _, row := range gameRows {
			if row.Picked != 0 || row.Market == "OTHER" {
				continue
			}
			value := row.Report.Value
			if value.Tag == "" {
				continue
			}
			tagCounts[value.Tag]++
			if row.Category != board.CategoryLines && row.PlayerName != "" {
				if prev, ok := playerScores[row.PlayerName]; !ok || value.Score > prev {
					playerScores[row.PlayerName] = value.Score
				}
			}
		}

		var badges []GameGradeBadge
		for _, tag := range priceTags {
			count := tagCounts[tag]
			if count == 0 {
				continue
			}
			badges = append(badges, GameGradeBadge{
				Tag:       string(tag),
				ShortTag:  strings.TrimSuffix(string(tag), " Price"),
				Slug:      tag.Slug(),
				Count:     count,
				Class:     priceTagClass(tag),
				AriaLabel: fmt.Sprintf("%d %s", count, tag),
			})
		}

		type playerRank struct {
			name  string
			score int
		}
		ranked := make([]playerRank, 0, len(playerScores))
		for name, score := range playerScores {
			ranked = append(ranked, playerRank{name: name, score: score})
		}
		slices.SortFunc(ranked, func(a, b playerRank) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(a.name, b.name)
		})
		const maxTopPlayers = 3
		if len(ranked) > maxTopPlayers {
			ranked = ranked[:maxTopPlayers]
		}
		topNames := make([]string, 0, len(ranked))
		for _, p := range ranked {
			topNames = append(topNames, abbreviatePlayerName(p.name))
		}

		if len(badges) > 0 || len(topNames) > 0 {
			insights[game.ID] = gameCardInsights{
				Grades:            badges,
				TopPlayersSummary: strings.Join(topNames, " · "),
			}
		}
	}
	return insights
}

func abbreviatePlayerName(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	r, _ := utf8.DecodeRuneInString(parts[0])
	return fmt.Sprintf("%c. %s", r, strings.Join(parts[1:], " "))
}

// pickStarterShelfView builds a Quick Picks shelf for the pick board's
// empty-slate and single-game surfaces. It reuses the deterministic starter
// engine with the viewer's open-slot cap, Co-Op/Versus rules, and any active
// Boost goal, and wires each card's batch-add form to refresh #pick-body so
// the dock and tray pick up the added legs immediately.
func (h *slipHandlers) pickStarterShelfView(
	slip db.Slip,
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
	sameGameOnly bool,
	lockedGameID string,
	maxBases int,
) *StarterShelfView {
	if len(games) == 0 || len(rows) == 0 || len(boardGames) == 0 || remainingSlots < 2 {
		return nil
	}
	opts := starterOptionsForSlip(slip, remainingSlots, analyzerLegsForSlip(legs, nil), boost)
	opts.MaxBases = maxBases
	opts.SameGameOnly = sameGameOnly
	opts.LockedGameID = lockedGameID
	bases := h.deps.Board.LoadStarterBases(board.StarterRequest{
		WeekID:   slip.WeekID,
		HomeBook: homeBook,
		Now:      now,
		Rows:     rows,
		Games:    boardGames,
		Options:  opts,
	})
	if len(bases) == 0 {
		return nil
	}
	shelf := starterShelfView(bases, slip, games, homeBook, remainingSlots, boost)
	shelf.BoardURL = ""
	shelf.PostURL = fmt.Sprintf("/slips/%d/legs/batch", slip.ID)
	shelf.From = "board"
	shelf.ReturnURL = pickFromURL(slip.ID, lockedGameID)
	shelf.Include = "#pick-state"
	shelf.HxTarget = "#pick-body"
	shelf.HxSwap = "outerHTML"
	shelf.ActionLabel = "Add"
	return shelf
}

// pickGameStarterHighlightsForID looks up gameID in the slip's loaded games
// and builds its single-game Quick Picks shelf.
func (h *slipHandlers) pickGameStarterHighlightsForID(
	slip db.Slip,
	games []db.Game,
	gameID string,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
) (HighlightsView, bool) {
	for _, game := range games {
		if game.ID != gameID {
			continue
		}
		view := h.pickGameStarterHighlights(
			slip,
			game,
			rows,
			boardGames,
			legs,
			homeBook,
			now,
			remainingSlots,
			boost,
		)
		if view.Starter == nil {
			return HighlightsView{}, false
		}
		return view, true
	}
	return HighlightsView{}, false
}

// pickGameStarterHighlights scopes Quick Picks to one open game on the pick
// detail so same-game styles surface without importing another game's legs.
func (h *slipHandlers) pickGameStarterHighlights(
	slip db.Slip,
	game db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
) HighlightsView {
	gameRows := starterRowsForGame(rows, game.ID)
	shelf := h.pickStarterShelfView(
		slip,
		[]db.Game{game},
		gameRows,
		boardGames,
		legs,
		homeBook,
		now,
		remainingSlots,
		boost,
		true,
		game.ID,
		2,
	)
	return HighlightsView{
		SlipID:    slip.ID,
		FromBoard: true,
		GameID:    game.ID,
		Starter:   shelf,
	}
}

func starterRowsForGame(rows []board.Row, gameID string) []board.Row {
	out := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if row.GameID == gameID {
			out = append(out, row)
		}
	}
	return out
}

func gameHighlightsView(
	slip db.Slip,
	gameID string,
	rows []board.Row,
	remainingSlots int,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	slipLegs []analyzer.Leg,
	riskMode board.RiskMode,
	boost board.BoostGoal,
) HighlightsView {
	if !slip.Status.IsEditable() || remainingSlots <= 0 || len(rows) == 0 || len(boardGames) == 0 {
		return HighlightsView{}
	}
	fullSlate := boostNeedsFullSlate(boost) && boost.NormalizedType() != board.BoostSGP
	var candidateRows []board.Row
	for _, row := range rows {
		if row.IsAlt {
			continue
		}
		if fullSlate || row.GameID == gameID {
			candidateRows = append(candidateRows, row)
		}
	}
	if len(candidateRows) == 0 {
		return HighlightsView{}
	}
	sameGameOnly := true
	targetLegs := 0
	if boostNeedsFullSlate(boost) {
		sameGameOnly = boost.NormalizedType() == board.BoostSGP
		targetLegs = boostSuggestionTargetLegs(boost)
	}
	minHitPct, maxHitPct, _, _ := versusRuleBounds(slip)
	set := board.Suggestions(candidateRows, boardGames, boardStats, board.SuggestionOptions{
		TargetLegs:    targetLegs,
		MaxLegs:       3,
		MaxParlays:    1,
		SameGameOnly:  sameGameOnly,
		ExcludePicked: true,
		RiskMode:      riskMode,
		SlipLegs:      slipLegs,
		MinHitPct:     minHitPct,
		MaxHitPct:     maxHitPct,
		Boost:         boostGoalPtr(boost),
	})
	view := highlightsView(
		set,
		remainingSlots,
		homeBook,
		slip.ID,
		pickFromURL(slip.ID, gameID),
		len(slipLegs) > 0,
		riskMode,
		targetLegs,
		gameID,
		boost,
	)
	view.SlipID = slip.ID
	view.FromBoard = true
	return view
}

func versusRuleBounds(slip db.Slip) (minPct, maxPct, ticketMinPct, ticketMaxPct int) {
	if !slip.Mode.IsVersus() {
		return 0, 0, 0, 0
	}
	minPct = optionalPct(slip.Rules.MinPct)
	maxPct = optionalPct(slip.Rules.MaxPct)
	switch slip.Rules.ChanceRule {
	case db.ChanceRulePerLeg:
		return minPct, maxPct, 0, 0
	case db.ChanceRuleTicket:
		return 0, 0, minPct, maxPct
	default:
		return 0, 0, 0, 0
	}
}

func optionalPct(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func rowOutsideVersusRules(row board.Row, slip db.Slip) bool {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRulePerLeg {
		return false
	}
	if row.Picked != 0 {
		return false
	}
	pct, ok := board.RowHitPct(row)
	if !ok {
		return true
	}
	return !slips.PctInBounds(pct, slip.Rules)
}

func filterIneligibleRows(rows []board.Row, slip db.Slip) []board.Row {
	out := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if rowOutsideVersusRules(row, slip) {
			continue
		}
		out = append(out, row)
	}
	return out
}

// filterRowsBySignal narrows a candidate row pool to rows matching signal, so
// derived highlights never bring back legs the active signal filter hides.
func filterRowsBySignal(rows []board.Row, signal board.SignalFilter) []board.Row {
	if signal == board.SignalNone {
		return rows
	}
	out := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if row.MatchesSignal(signal) {
			out = append(out, row)
		}
	}
	return out
}

func signalFilterExplainer(signal board.SignalFilter) string {
	switch signal {
	case board.SignalEV:
		return "Priced better than the sharp fair line (at least +0.5% expected value)."
	case board.SignalGoodPrice:
		return "Better price than the market median, with lower book hold."
	case board.SignalStats:
		return "Backed by 2+ stats cues (recent form, usage, defense EPA, or injuries) and not a Rip Off price."
	default:
		return ""
	}
}

func buildPickSignalLegs(rows []board.Row, games []db.Game, canAdd bool) ([]PickSignalLegView, int) {
	if len(rows) == 0 {
		return nil, 0
	}
	matchups := featuredMatchups(games)
	logos := featuredTeamLogos(games)
	total := len(rows)
	limit := min(total, signalLegsLimit)
	views := make([]PickSignalLegView, 0, limit)
	for _, row := range rows[:limit] {
		line := ""
		if row.Line != nil {
			line = formatFloat(*row.Line)
		}
		matchup := matchups[row.GameID]
		if matchup == "" {
			matchup = row.GameID
		}
		hit := row.Report.Hit
		if hit.Percent == "" {
			hit = analyzer.HitChanceFromPrice(row.Odds)
		}
		views = append(views, PickSignalLegView{
			GameID:      row.GameID,
			MarketType:  row.Market,
			Team:        row.Team,
			Side:        row.Side,
			PlayerName:  row.PlayerName,
			PlayerID:    row.PlayerID,
			Line:        line,
			OddsValue:   row.Odds,
			IsAlt:       row.IsAlt,
			Text:        row.Text,
			Matchup:     matchup,
			TeamLogo:    logos[row.Team],
			PriceChance: featuredPriceChanceWithPill(row.Odds, hit),
			CanAdd:      canAdd && row.Picked == 0,
		})
	}
	return views, max(total-len(views), 0)
}

func applyVersusDetailMeta(
	detail *PickDetailView,
	slip db.Slip,
	rows []board.Row,
	state pickState,
) {
	if !slip.Mode.IsVersus() {
		return
	}
	detail.IsVersus = true
	detail.LegsPerMember = slip.LegsPerMember
	detail.RulesSummary = slips.VersusRuleSummary(slip.Rules)
	detail.ChanceRule = string(slip.Rules.ChanceRule)
	if slip.Rules.ChanceRule != db.ChanceRulePerLeg || !slip.Status.IsEditable() {
		return
	}
	detail.HideIneligible = state.Eligible
	toggled := state.With(fieldEligible, "")
	if !state.Eligible {
		toggled = state.With(fieldEligible, "1")
	}
	detail.HideIneligibleHref = toggled.DetailURL(slip.ID)
	detail.HideIneligiblePushURL = toggled.PageURL(slip.ID)

	if state.Eligible {
		return
	}
	outsideByKey := make(map[string]bool, len(rows))
	for _, row := range rows {
		if rowOutsideVersusRules(row, slip) {
			outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
		}
	}
	for si := range detail.Sections {
		sec := &detail.Sections[si]
		for li := range sec.Lines {
			markVersusLineGroup(&sec.Lines[li], outsideByKey)
		}
		for pi := range sec.Players {
			for li := range sec.Players[pi].Lines {
				markVersusLineGroup(&sec.Players[pi].Lines[li], outsideByKey)
			}
		}
		for oi := range sec.Options {
			markVersusRowView(&sec.Options[oi], outsideByKey)
		}
	}
}

func applyVersusLineGroupRules(groupView *PickLineGroupView, group board.LineGroup, slip db.Slip) {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRulePerLeg || !slip.Status.IsEditable() {
		return
	}
	outsideByKey := make(map[string]bool)
	for _, row := range group.Options {
		if rowOutsideVersusRules(row, slip) {
			outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
		}
	}
	for _, alt := range group.Alts {
		for _, row := range alt.Options {
			if rowOutsideVersusRules(row, slip) {
				outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
			}
		}
	}
	markVersusLineGroup(groupView, outsideByKey)
}

func markVersusLineGroup(group *PickLineGroupView, outsideByKey map[string]bool) {
	for i := range group.Options {
		markVersusRowView(&group.Options[i], outsideByKey)
	}
	for ai := range group.Alts {
		for oi := range group.Alts[ai].Options {
			markVersusRowView(&group.Alts[ai].Options[oi], outsideByKey)
		}
	}
}

func markVersusRowView(opt *PickRowView, outsideByKey map[string]bool) {
	if opt.PickID != 0 {
		return
	}
	key := opt.GameID + "|" + opt.Market + "|" + opt.Team + "|" + opt.PlayerName + "|" + opt.Side + "|" + opt.Line
	if outsideByKey[key] {
		opt.OutsideRules = true
		opt.OutsideRulesLabel = "Outside rules"
	}
}

func versusRowKey(gameID, market, team, playerName, side string, line *float64) string {
	lineStr := ""
	if line != nil {
		lineStr = formatFloat(*line)
	}
	return gameID + "|" + market + "|" + team + "|" + playerName + "|" + side + "|" + lineStr
}

func buildVersusTicketChance(slip db.Slip, mine []db.Leg) VersusTicketChanceView {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRuleTicket {
		return VersusTicketChanceView{}
	}
	summary := slips.VersusRuleSummary(slip.Rules)
	targetRange := strings.TrimSuffix(summary, " ticket")
	pct, hasCurrent := slips.TicketHitPct(mine)
	inBounds := hasCurrent && slips.PctInBounds(pct, slip.Rules)
	label := "Target " + targetRange
	if hasCurrent {
		if inBounds {
			label = fmt.Sprintf("Ticket: %d%% · Target %s ✓", pct, targetRange)
		} else {
			label = fmt.Sprintf("Ticket: %d%% · Target %s", pct, targetRange)
		}
	}
	return VersusTicketChanceView{
		Show:         true,
		CurrentPct:   pct,
		HasCurrent:   hasCurrent,
		RulesSummary: summary,
		InBounds:     inBounds,
		Complete:     len(mine) == slip.LegsPerMember,
		Label:        label,
	}
}
