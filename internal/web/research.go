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

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

// researchHandlers serves the Research tab and partials.
type researchHandlers struct {
	deps Dependencies
}

func (h *researchHandlers) researchService() *research.Service {
	if h.deps.Research != nil {
		return h.deps.Research
	}
	return research.New(h.deps.Store, h.deps.Now, h.deps.Logger).WithBoard(h.deps.Board)
}

// Routes mounts the Research tab and endpoints.
func (h *researchHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /build", h.research)
	mux.HandleFunc("GET /build/workbench", h.buildWorkbench)
	mux.HandleFunc("GET /research", h.research)
	mux.HandleFunc("GET /research/bet", h.researchBet)
	mux.HandleFunc("GET /research/bet/preview", h.researchBetPreview)
	mux.HandleFunc("GET /research/legs/{id}/preview", h.researchLegPreview)
	mux.HandleFunc("GET /research/explore", h.researchExplore)
	mux.HandleFunc("GET /research/games/{id}", h.researchGame)
	mux.HandleFunc("POST /research/games/{id}/props", h.researchGameProps)
	mux.HandleFunc("GET /research/players/{espnID}", h.researchPlayer)
	mux.HandleFunc("POST /research/matches", h.saveMatch)
	mux.HandleFunc("GET /bets/add-sheet", h.betAddSheet)
}

// ResearchPage is the full Research tab: the explorer plus, for a targeted
// game or player, the deeper sheet.
type ResearchPage struct {
	Page
	Explore        ResearchExploreView
	Workbench      *BuildWorkbenchView
	GameResearch   *GameResearchView
	PlayerResearch *PlayerResearchView
}

// BuildView selects the active panel inside the Build shell.
type BuildView string

// Valid views inside the Build tab switcher.
const (
	BuildViewFits    BuildView = "fits"
	BuildViewScripts BuildView = "scripts"
	BuildViewExplore BuildView = "explore"
)

func normalizeBuildView(raw string) BuildView {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(BuildViewFits):
		return BuildViewFits
	case string(BuildViewScripts):
		return BuildViewScripts
	case string(BuildViewExplore):
		return BuildViewExplore
	default:
		return BuildViewFits
	}
}

// ResearchExploreView is the #research-explore partial: the Build view
// switcher, the targeted search form, the open-browse chip bars, and the
// candidate bet cards.
type ResearchExploreView struct {
	View            string
	SlipID          int64
	ViewTabs        []ResearchChip
	SelfExploreURL  string
	ExploreHref     string
	ExplorePushURL  string
	WeekLabel       string
	Search          string
	GameID          string
	PlayerID        string
	Category        string
	Grade           string
	Sort            string
	Limit           int
	Games           []ResearchGameOption
	Players         []ResearchPlayerOption
	CategoryChips   []ResearchChip
	GradeChips      []ResearchChip
	SortChips       []ResearchChip
	Cards           []ResearchCardView
	TotalMatched    int
	HasMore         bool
	MoreHref        string
	MorePushURL     string
	GameSheetHref   string
	PlayerSheetHref string
	BackHref        string
	PropsGameID     string
	PropsMatchup    string
	GameNoProps     bool
	NoGames         bool
	NoLines         bool
	AllStarted      bool
	Empty           bool

	// GameResearch and PlayerResearch are the resolved target's sheet. The
	// explorer partial renders them out of band when OOB is set so a search or
	// chip change replaces an already-open sheet instead of leaving it on the
	// old target.
	BestFits       *BestFitsView
	GameScripts    *GameScriptsView
	GameResearch   *GameResearchView
	PlayerResearch *PlayerResearchView
	OOB            bool
}

// ResearchChip is one filter or sort link in the explorer.
type ResearchChip struct {
	Label   string
	Count   int
	Active  bool
	Href    string
	PushURL string
}

// ResearchCardView is one candidate bet card. The identity fields after Market
// are what a per-bet research link needs, so the next phase can key on the same
// selection without re-reading the row.
type ResearchCardView struct {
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
	HeadshotURL     string
	Initials        string
	TeamLogo        string
	AwayLogo        string
	HomeLogo        string
	Matchup         string
	KickoffISO      string
	KickoffFallback string
	Odds            string
	OddsValue       int
	PriceChance     PriceChanceView
	Review          LegReviewView
	Reason          string
	SplitLine       *SplitLineParts
	IsAlt           bool
	BetHref         string
	PreviewHref     string
	AddHref         string
	AddPostURL      string
	AlreadyOnSlip   bool
	Impact          *SlipImpactView
	ReturnURL       string
}

// BetResearchPage is the full per-bet research page.
type BetResearchPage struct {
	Page
	View BetResearchView
}

// BetResearchView is one bet's summary, cached book prices, analyzer grade,
// and the research that fits its market. Missing says the selection could not
// be matched to a cached row, so the page renders a clean not-found state.
type BetResearchView struct {
	GameID          string
	MarketType      string
	MarketLabel     string
	Side            string
	SideBadge       string
	SideClass       string
	Team            string
	PlayerID        string
	PlayerName      string
	Position        string
	Selection       string
	SplitLine       *SplitLineParts
	Matchup         string
	HomeTeam        string
	AwayTeam        string
	HomeLogo        string
	AwayLogo        string
	HeadshotURL     string
	Initials        string
	TeamLogo        string
	KickoffISO      string
	KickoffFallback string
	Odds            int
	PriceChance     PriceChanceView
	LineInput       string
	IsAlt           bool
	Reason          string
	Review          LegReviewView
	Story           BetLineStory
	Pricing         BetPricingView
	Player          *PlayerResearchView
	TeamContext     *TeamBetContextView
	Related         []ResearchCardView
	AddSlips        []BetAddSlipView
	BackHref        string
	ReturnURL       string
	Missing         bool
	MissingMessage  string
}

// BetLineStory is the deterministic explanation of why a bet's line sits where
// it does, shared by the inline preview and the detailed bet research page.
type BetLineStory struct {
	Thesis  string
	Drivers []LineContextView
}

// BetPreviewView is the inline research-bet-preview partial rendered inside an
// explorer card's disclosure.
type BetPreviewView struct {
	Selection      string
	Matchup        string
	Thesis         string
	PriceChance    PriceChanceView
	PropBar        *BetPreviewPropBarView
	Drivers        []LineContextView
	TileDrivers    []LineContextView
	Pricing        BetPricingView
	DetailHref     string
	AddHref        string
	Missing        bool
	MissingMessage string
}

// LegResearchPreviewView is the live-safe inline preview rendered inside a
// live leg's "Research ▾" disclosure.
type LegResearchPreviewView struct {
	LegID          int64
	Selection      string
	Player         *PlayerResearchView
	TeamContext    *TeamBetContextView
	DetailHref     string
	Missing        bool
	MissingMessage string
}

// BetPreviewPropBarView renders a visual L5 median vs. line range bar for
// player props when both values are present.
type BetPreviewPropBarView struct {
	Median    string
	Line      string
	HitRate   string
	LinePct   int
	MedianPct int
	Favorable bool
}

// LineContextView is one plain fact about the number behind a bet: the
// forecast, the player's injury status, the last-5 median against the line, or
// the opponent's matchup rank. These are facts, not scores.
type LineContextView struct {
	Label  string
	Value  string
	Detail string
	Tone   string // "", "positive", or "warning"
}

// BetPricingView compares the cached books for one selection.
type BetPricingView struct {
	HasPrices            bool
	HomeBook             string
	HomeLine             string
	HomePriceChance      PriceChanceView
	ConsensusLine        string
	ConsensusPriceChance PriceChanceView
	BestBook             string
	BestLine             string
	BestPriceChance      PriceChanceView
	DevigEdge            string
	DevigNote            string
	SnapshotBooks        []BetBookView
	BookCount            int
	Books                []BetBookView
}

// BetBookView is one book's cached line and price for the bet.
type BetBookView struct {
	Book        string
	Line        string
	PriceChance PriceChanceView
	Home        bool
	Best        bool
}

// BetAddSlipView is one open slip the viewer can add this bet to.
type BetAddSlipView struct {
	SlipID   int64
	SlipName string
	PostURL  string
	Summary  string
}

// BetAddSheetView is the #bet-add-dialog-body partial for choosing an
// eligible open slip to add a bet to.
type BetAddSheetView struct {
	GameID         string
	MarketType     string
	Team           string
	Side           string
	PlayerID       string
	PlayerName     string
	Line           string
	Odds           string
	IsAlt          bool
	Selection      string
	Matchup        string
	ReturnURL      string
	WeekID         int64
	KickedOff      bool
	IsSolo         bool
	HasDraft       bool
	DraftPickCount int
	DraftAction    string
	AddSlips       []BetAddSlipView
}

// TeamBetContextView is the cached game context a game-market bet shows: the
// market line, both teams' EPA ranks, weather, and key injuries.
type TeamBetContextView struct {
	GameID            string
	Matchup           string
	Venue             string
	Weather           string
	Indoor            bool
	KickoffISO        string
	KickoffFallback   string
	BetTeam           string
	MarketLabel       string
	MarketValue       string
	MarketPriceChance PriceChanceView
	Teams             []TeamEPAContextView
	Injuries          []TeamInjuriesView
}

// TeamEPAContextView is one team's offensive and defensive EPA ranks.
type TeamEPAContextView struct {
	Team       string
	Name       string
	Logo       string
	HasEPA     bool
	OffPass    string
	OffRush    string
	DefPass    string
	DefRush    string
	DefOverall string
	Spectrum   []EPARankSpectrumView
}

// EPARankSpectrumView plots one EPA rank on the 1-32 soft-to-tough scale.
type EPARankSpectrumView struct {
	Key      string
	Label    string
	Rank     int
	RankText string
	Pct      int
	HasRank  bool
}

// researchQuery is one explorer request. View selects the Build tab panel;
// SlipID keeps the active target slip pinned across HTMX swaps; GameID and
// PlayerID target the slate; the rest are the open-browse chips.
type researchQuery struct {
	View       BuildView
	SlipID     int64
	FitFilter  research.BestFitsFilter
	RiskMode   board.RiskMode
	TargetLegs int
	Q          string
	GameID     string
	PlayerID   string
	Category   board.Category
	Grade      string
	Sort       board.ExploreSort
	Limit      int
}

// ResearchGameOption is one game in the selector.
type ResearchGameOption struct {
	ID       string
	Label    string
	Selected bool
}

// ResearchPlayerOption is one athlete in the player picker.
type ResearchPlayerOption struct {
	ID       string
	Name     string
	Team     string
	Position string
	Selected bool
}

// GameResearchView is the view for game injuries and player matching.
type GameResearchView struct {
	GameID        string
	GameTitle     string
	HomeTeam      string
	AwayTeam      string
	HomeLogo      string
	AwayLogo      string
	Injuries      []TeamInjuriesView
	Matches       []PropMatchView
	RosterOptions []RosterOptionView
	HasProps      bool
}

// TeamInjuriesView is one team's filtered injuries in a game.
type TeamInjuriesView struct {
	Team         string
	Abbreviation string
	LogoURL      string
	Injuries     []InjuryView
}

// InjuryView is one athlete's injury report.
type InjuryView struct {
	AthleteID   string
	FullName    string
	Position    string
	HeadshotURL string
	Initials    string
	Status      string
	Detail      string
}

// PropMatchView is one sportsbook prop player and their match state.
type PropMatchView struct {
	OddsName      string
	Team          string
	ESPNAthleteID string
	AthleteName   string
	Position      string
	HeadshotURL   string
	Initials      string
	Manual        bool
	Matched       bool
}

// RosterOptionView is one candidate athlete for manual matching.
type RosterOptionView struct {
	AthleteID string
	FullName  string
	Team      string
	Position  string
}

// PlayerResearchView is the view for athlete hit bars and market stats.
type PlayerResearchView struct {
	AthleteID        string
	Name             string
	Team             string
	Position         string
	Jersey           string
	HeadshotURL      string
	Initials         string
	TeamLogo         string
	InjuryStatus     string
	GamesPlayed      int
	Window           string
	WindowOptions    []WindowOptionView
	ActiveMarket     string
	ActiveMarketName string
	ComparisonLine   *float64
	HasLine          bool
	LineStr          string
	L5Median         string
	SeasonMean       string
	L5HitRate        string
	SeasonHitRate    string
	SeasonHitPct     int
	L5MinMax         string
	HitDots          []HitDotView
	BeatOwnLineHits  int
	BeatOwnLineTotal int
	BeatOwnLineRate  string
	RangeBullet      *RangeBulletView
	ExpectedVsActual *ExpectedVsActualView
	CorrelatedStats  []CorrelatedStatView
	ChartScrollable  bool
	ChartMinWidthPx  int
	PlayerChart      BarChartView
	OppDefenseTitle  string
	OppOverallBadge  *DefRankBadge
	OppPosBadge      *DefRankBadge
	OppDefenseChart  *BarChartView
	Matchup          *MatchupContextView
	UsageTiles       []UsageTileView
	AvailableMarkets []MarketOptionView
}

// WindowOptionView is one L5/L10/Season chart window link.
type WindowOptionView struct {
	Key    string
	Label  string
	Active bool
	Href   string
}

// HitDotView is one game result dot in the L5 hit-rate strip.
type HitDotView struct {
	Class string
	Label string
}

// RangeBulletView positions the L5 range, median, season mean, and target line
// on one shared horizontal scale.
type RangeBulletView struct {
	MinPct      int
	SpanPct     int
	MaxPct      int
	MedianPct   int
	HasSeason   bool
	SeasonPct   int
	HasLine     bool
	LinePct     int
	RangeLabel  string
	MedianLabel string
	SeasonLabel string
	LineLabel   string
}

// ExpectedVsActualView compares L5 actual production with expected production.
type ExpectedVsActualView struct {
	Label       string
	Summary     string
	ActualPct   int
	ExpectedPct int
	Delta       string
	Over        bool
}

// CorrelatedStatView is one market-mapped usage trend row aligned with the
// player chart columns.
type CorrelatedStatView struct {
	Key        string
	Label      string
	Values     []CorrelatedValueView
	RecentAvg  string
	SeasonAvg  string
	Delta      string
	Trend      string
	TrendArrow string
	TrendClass string
}

// CorrelatedValueView is one aligned game value in a correlated stat row.
type CorrelatedValueView struct {
	Display  string
	HasValue bool
}

// BarChartView holds a shared Last-5 bar chart with an optional dotted O/U line.
type BarChartView struct {
	HasLine bool
	LineStr string
	LinePct int
	Bars    []HitBarView
}

// DefRankBadge is a color-tinted defense rank pill (#1-#10 tough, #11-#22 neutral, #23-#32 soft).
type DefRankBadge struct {
	Rank       int
	Label      string
	BadgeClass string
}

// MatchupContextView holds this week's game context for the player's team.
type MatchupContextView struct {
	GameID        string
	Opponent      string
	OpponentLabel string
	OpponentLogo  string
	Spread        string
	GameTotal     string
	Weather       string
}

// UsageTileView is one position-tailored stat tile in the research card.
type UsageTileView struct {
	Label string
	Value string
}

// HitBarView is one game's bar in a last-5 chart.
type HitBarView struct {
	Index         int
	Label         string
	SubLabel      string
	Value         float64
	ValueStr      string
	HeightPct     int
	ResultClass   string
	ResultText    string
	OpponentLabel string
	OverallDef    *DefRankBadge
	PosDef        *DefRankBadge
	Weather       string
	LineStr       string
	LineValue     string
	LinePct       int
	HasOwnLine    bool
	BeatOwnLine   bool
}

// MarketOptionView is one selectable market for the athlete.
type MarketOptionView struct {
	Market string
	Label  string
	Active bool
	Href   string
}

// research renders the full research page or an HTMX sheet partial.
func (h *researchHandlers) research(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := parseResearchQuery(r)
	playerName := strings.TrimSpace(r.URL.Query().Get("player"))

	var (
		wb         *BuildWorkbenchView
		targetView *slips.View
	)
	if h.deps.Store != nil {
		if week, err := h.deps.Store.LatestWeek(ctx); err == nil {
			forceNewDraft := parseBoolFormValue(r.URL.Query().Get("draft"))
			resolvedWB, resolvedView, wbErr := h.resolveBuildWorkbenchWithView(
				ctx,
				week.ID,
				query.SlipID,
				forceNewDraft,
			)
			if wbErr != nil {
				h.deps.Logger.Error().Err(wbErr).Msg("resolve build workbench")
			} else {
				wb = resolvedWB
				targetView = resolvedView
			}
		}
	}
	if targetView != nil {
		query.SlipID = targetView.Slip.ID
	}

	explore := h.buildExploreWithSlip(ctx, query, playerName, targetView)

	page := ResearchPage{Page: h.page(r), Explore: explore, Workbench: wb}
	page.WeekLabel = explore.WeekLabel

	gameID := explore.GameID
	playerID := explore.PlayerID
	legIDStr := strings.TrimSpace(r.URL.Query().Get("leg_id"))
	market := strings.TrimSpace(r.URL.Query().Get("market"))
	lineStr := strings.TrimSpace(r.URL.Query().Get("line"))
	window := strings.TrimSpace(r.URL.Query().Get("window"))

	isHTMX := r.Header.Get("Hx-Request") != ""

	if playerID != "" {
		view, err := h.loadPlayerResearch(ctx, playerID, legIDStr, market, lineStr, window)
		if err == nil {
			if isHTMX && gameID == "" {
				h.renderPartial(ctx, w, "research-player", view)
				return
			}
			page.PlayerResearch = view
		}
	} else if gameID != "" {
		view, err := h.loadGameResearch(ctx, gameID)
		if err == nil {
			if isHTMX {
				h.renderPartial(ctx, w, "research-game", view)
				return
			}
			page.GameResearch = view
		}
	}

	h.render(ctx, w, page)
}

// researchExplore returns the explorer partial for HTMX searches, chip
// changes, and sorts, and pushes the matching full-page URL into the address
// bar so the view survives a refresh or a shared link.
func (h *researchHandlers) researchExplore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := parseResearchQuery(r)
	playerName := strings.TrimSpace(r.URL.Query().Get("player"))
	var targetView *slips.View
	if h.deps.Store != nil {
		if week, err := h.deps.Store.LatestWeek(ctx); err == nil {
			targetView = h.resolveBuildTargetView(ctx, week.ID, query.SlipID)
		}
	}
	if targetView != nil {
		query.SlipID = targetView.Slip.ID
	}
	explore := h.buildExploreWithSlip(ctx, query, playerName, targetView)
	explore = h.researchPanel(ctx, r, explore)
	explore.OOB = true
	w.Header().Set("Hx-Push-Url", researchPushURL(queryFromExplore(explore)))
	h.renderPartial(ctx, w, "research-explore", explore)
}

// researchPanel resolves the sheet for an explorer target so an HTMX search or
// chip change can replace an already-open #research-panel out of band. With no
// target it stays empty, so the previous sheet goes away instead of lingering
// under a list that now names something else.
func (h *researchHandlers) researchPanel(
	ctx context.Context,
	r *http.Request,
	view ResearchExploreView,
) ResearchExploreView {
	if h.deps.Store == nil {
		return view
	}
	market := strings.TrimSpace(r.URL.Query().Get("market"))
	lineStr := strings.TrimSpace(r.URL.Query().Get("line"))
	legIDStr := strings.TrimSpace(r.URL.Query().Get("leg_id"))
	window := strings.TrimSpace(r.URL.Query().Get("window"))
	switch {
	case view.PlayerID != "":
		if player, err := h.loadPlayerResearch(ctx, view.PlayerID, legIDStr, market, lineStr, window); err == nil {
			view.PlayerResearch = player
		}
	case view.GameID != "":
		if game, err := h.loadGameResearch(ctx, view.GameID); err == nil {
			view.GameResearch = game
		}
	}
	return view
}

// researchBet shows one bet's cached prices, analyzer grade, and the deeper
// research for its market. It reads only cached SQLite data and never syncs.
func (h *researchHandlers) researchBet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := h.page(r)
	page.Title = "Bet research"
	if h.deps.Store != nil {
		dbStart := time.Now()
		week, err := h.deps.Store.LatestWeek(ctx)
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil {
			page.WeekLabel = weekLabel(week)
		}
	}
	view := h.buildBetResearch(ctx, r)
	page.Back = backLink(view.BackHref)
	h.renderBet(ctx, w, BetResearchPage{Page: page, View: view})
}

// researchBetPreview renders the inline preview partial for one candidate bet
// from cached SQLite tables without triggering paid API syncs.
func (h *researchHandlers) researchBetPreview(w http.ResponseWriter, r *http.Request) {
	view := h.buildBetPreview(r.Context(), r)
	h.renderPartial(r.Context(), w, "research-bet-preview", view)
}

// researchLegPreview renders the live-safe inline research preview for one
// visible leg using cached SQLite player/game tables. It enforces group
// membership and slips.LegVisible before reading any player or game data.
func (h *researchHandlers) researchLegPreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		http.NotFound(w, r)
		return
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		http.NotFound(w, r)
		return
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		http.NotFound(w, r)
		return
	}
	leg, ok, err := resolveVisibleLeg(ctx, h.deps, user, group, r.PathValue("id"), h.deps.now())
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("leg_id", r.PathValue("id")).Msg("resolve visible leg for research preview")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	view := h.buildLegResearchPreview(ctx, leg, user)
	h.renderPartial(ctx, w, "research-leg-preview", view)
}

func (h *researchHandlers) buildLegResearchPreview(
	ctx context.Context,
	leg db.Leg,
	user db.User,
) LegResearchPreviewView {
	view := LegResearchPreviewView{
		LegID:     leg.ID,
		Selection: leg.Selection,
	}
	if leg.MarketType == "" || leg.MarketType == "OTHER" {
		view.Missing = true
		view.MissingMessage = "No research preview available for this leg."
		return view
	}

	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}

	if leg.PlayerID != nil && *leg.PlayerID != "" {
		dbStart := time.Now()
		report, err := h.researchService().LoadPlayer(ctx, research.PlayerRequest{
			AthleteID: *leg.PlayerID,
			LegMarket: leg.MarketType,
			LegLine:   leg.Line,
			HomeBook:  homeBook,
		})
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil && report != nil {
			view.Player = mapPlayerResearchView(report)
			u := url.Values{}
			u.Set("player_id", *leg.PlayerID)
			u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
			u.Set("market", leg.MarketType)
			if leg.Line != nil {
				u.Set("line", fmt.Sprintf("%g", *leg.Line))
			}
			view.DetailHref = "/research?" + u.Encode()
			return view
		}
	}

	if leg.GameID != nil && *leg.GameID != "" {
		dbStart := time.Now()
		tc, err := h.researchService().LoadTeamContext(
			ctx,
			*leg.GameID,
			leg.MarketType,
			db.StringValue(leg.Team),
			db.StringValue(leg.Side),
			leg.Line,
			leg.Odds,
		)
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil && tc != nil {
			view.TeamContext = mapTeamBetContextView(tc)
			u := url.Values{}
			u.Set("game_id", *leg.GameID)
			u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
			view.DetailHref = "/research?" + u.Encode()
			return view
		}
	}

	view.Missing = true
	view.MissingMessage = "No cached research available yet."
	return view
}

func selectionFromQuery(query url.Values) db.SelectionKey {
	return db.SelectionKey{
		GameID:     strings.TrimSpace(query.Get("game_id")),
		MarketType: strings.ToUpper(strings.TrimSpace(query.Get("market"))),
		Team:       strings.TrimSpace(query.Get("team")),
		PlayerName: strings.TrimSpace(query.Get("player_name")),
		PlayerID:   strings.TrimSpace(query.Get("player_id")),
		Side:       strings.ToUpper(strings.TrimSpace(query.Get("side"))),
	}
}

func lineFromQuery(query url.Values) *float64 {
	raw := strings.TrimSpace(query.Get("line"))
	if raw == "" {
		return nil
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func (h *researchHandlers) buildBetPreview(ctx context.Context, r *http.Request) BetPreviewView {
	query := r.URL.Query()
	selection := selectionFromQuery(query)
	wantLine := lineFromQuery(query)
	homeBook := h.researchViewer(ctx)
	dbStart := time.Now()
	report := h.researchService().LoadBet(ctx, research.BetRequest{
		Selection: selection,
		WantLine:  wantLine,
		HomeBook:  homeBook,
	})
	AddDBTiming(ctx, time.Since(dbStart))
	if report.Missing {
		return BetPreviewView{
			Missing:        true,
			MissingMessage: report.MissingMessage,
		}
	}

	from := safeReturnPath(query.Get("from"))
	if from == "" {
		from = "/research"
	}
	var slipID int64
	if parsed, err := strconv.ParseInt(strings.TrimSpace(query.Get("slip_id")), 10, 64); err == nil && parsed > 0 {
		slipID = parsed
	}

	bet := report.Bet
	story := mapBetLineStory(report.Story)
	propBar := mapBetPreviewPropBarView(report.PropBar)
	tileDrivers := story.Drivers
	if propBar != nil {
		filtered := make([]LineContextView, 0, len(story.Drivers))
		for _, d := range story.Drivers {
			if d.Label == "Last-5 median" {
				continue
			}
			filtered = append(filtered, d)
		}
		tileDrivers = filtered
	}
	sel := betRowSelection(bet)
	return BetPreviewView{
		Selection:   bet.Text,
		Matchup:     report.Game.AwayTeam + " @ " + report.Game.HomeTeam,
		Thesis:      story.Thesis,
		PriceChance: newPriceChanceView(bet.Odds, report.Report.Hit),
		PropBar:     propBar,
		Drivers:     story.Drivers,
		TileDrivers: tileDrivers,
		Pricing:     mapBetPricingView(report.Pricing),
		DetailHref:  betResearchHrefWithLine(sel, from, slipID, bet.Line, bet.IsAlt),
		AddHref:     betAddSheetHref(sel, researchLineText(bet.Line), bet.Odds, from, bet.IsAlt),
	}
}

// buildBetResearch loads and shapes one bet. A selection that is not on the
// cached slate comes back with Missing set.
func (h *researchHandlers) buildBetResearch(ctx context.Context, r *http.Request) BetResearchView {
	query := r.URL.Query()
	selection := selectionFromQuery(query)
	view := BetResearchView{
		GameID:         selection.GameID,
		MarketType:     selection.MarketType,
		MarketLabel:    researchMarketLabel(selection.MarketType),
		Side:           selection.Side,
		Team:           selection.Team,
		PlayerID:       selection.PlayerID,
		PlayerName:     selection.PlayerName,
		BackHref:       safeReturnPath(query.Get("from")),
		ReturnURL:      r.URL.RequestURI(),
		Missing:        true,
		MissingMessage: "We couldn't match that bet to this week's cached lines.",
	}
	if view.BackHref == "" {
		view.BackHref = "/research"
	}

	wantLine := lineFromQuery(query)
	homeBook := h.researchViewer(ctx)
	dbStart := time.Now()
	report := h.researchService().LoadBet(ctx, research.BetRequest{
		Selection: selection,
		WantLine:  wantLine,
		Window:    strings.TrimSpace(query.Get("window")),
		HomeBook:  homeBook,
	})
	AddDBTiming(ctx, time.Since(dbStart))
	if report.Missing {
		view.MissingMessage = report.MissingMessage
		return view
	}

	game := report.Game
	bet := report.Bet
	view.Missing = false
	view.MissingMessage = ""
	view.Selection = bet.Text
	view.MarketType = bet.Market
	view.MarketLabel = researchMarketLabel(bet.Market)
	view.Side = bet.Side
	view.SideBadge, view.SideClass = legSideBadge(&bet.Side)
	view.Team = bet.Team
	view.PlayerID = bet.PlayerID
	view.PlayerName = bet.PlayerName
	view.Position = bet.Position
	view.HeadshotURL = bet.HeadshotURL
	view.Initials = Initials(bet.PlayerName)
	view.Matchup = game.AwayTeam + " @ " + game.HomeTeam
	view.HomeTeam = game.HomeTeam
	view.AwayTeam = game.AwayTeam
	view.HomeLogo = db.StringValue(game.HomeLogo)
	view.AwayLogo = db.StringValue(game.AwayLogo)
	view.KickoffISO = kickoffISO(bet.Kickoff)
	view.KickoffFallback = kickoffFallback(bet.Kickoff)
	view.Odds = bet.Odds
	view.PriceChance = newPriceChanceView(bet.Odds, report.Report.Hit)
	view.LineInput = researchLineText(bet.Line)
	view.IsAlt = bet.IsAlt
	view.SplitLine = splitLineBadge(bet.Market, bet.DK, bet.FD, bet.LinesDiffer, homeBook)
	view.Review = legReviewView(report.Report)
	view.Reason = board.ValueReason(report.Report.Value)
	switch bet.Team {
	case game.AwayTeam:
		view.TeamLogo = view.AwayLogo
	case game.HomeTeam:
		view.TeamLogo = view.HomeLogo
	}
	view.Pricing = mapBetPricingView(report.Pricing)
	if report.Player != nil {
		view.Player = mapPlayerResearchView(report.Player)
	}
	view.TeamContext = mapTeamBetContextView(report.TeamContext)
	view.Story = mapBetLineStory(report.Story)

	rawSlipID := query.Get("slip_id")
	var slipID int64
	if parsed, err := strconv.ParseInt(strings.TrimSpace(rawSlipID), 10, 64); err == nil && parsed > 0 {
		slipID = parsed
	}
	view.AddSlips = preferBetSlip(h.betAddSlips(ctx, game), rawSlipID)
	activeAddURL := ""
	if slipID > 0 {
		for _, option := range view.AddSlips {
			if option.SlipID == slipID {
				activeAddURL = option.PostURL
				break
			}
		}
	}
	var analyzedGames map[string]analyzer.Game
	if report.HasGame {
		analyzedGames = map[string]analyzer.Game{game.ID: report.AnalyzedGame}
	}
	view.Related = relatedBetCards(
		game, report.Rows, analyzedGames,
		report.Stats, bet, view.BackHref, view.ReturnURL, homeBook, slipID, activeAddURL,
	)
	return view
}

// preferBetSlip narrows the offered slips to the one a link asked for, when
// that slip is still eligible.
func preferBetSlip(options []BetAddSlipView, raw string) []BetAddSlipView {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return options
	}
	for _, option := range options {
		if option.SlipID == id {
			return []BetAddSlipView{option}
		}
	}
	return options
}

// renderBet writes the per-bet research page, answering 404 when the selection
// is not on the cached slate.
func (h *researchHandlers) renderBet(ctx context.Context, w http.ResponseWriter, page BetResearchPage) {
	start := time.Now()
	html, err := h.deps.Renderer.Render("research-bet", page)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Msg("render bet research page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if page.View.Missing {
		w.WriteHeader(http.StatusNotFound)
	}
	_, _ = w.Write(html)
}

// betRowSelection is the selection identity of one cached board row.
func betRowSelection(row board.Row) db.SelectionKey {
	return db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
}

func mapBetPricingView(p research.BetPricing) BetPricingView {
	if !p.HasPrices {
		return BetPricingView{}
	}
	consensusImplied := analyzer.HitChanceFromPrice(p.ConsensusOdds)
	bestImplied := analyzer.HitChanceFromPrice(p.BestOdds)
	homeImplied := analyzer.HitChanceFromPrice(p.HomeOdds)
	view := BetPricingView{
		HasPrices:            true,
		HomeBook:             p.HomeBook,
		HomeLine:             researchLineText(p.HomeLine),
		HomePriceChance:      newPriceChanceView(p.HomeOdds, homeImplied),
		ConsensusLine:        researchLineText(p.ConsensusLine),
		ConsensusPriceChance: newPriceChanceView(p.ConsensusOdds, consensusImplied),
		BestBook:             p.BestBook,
		BestLine:             researchLineText(p.BestLine),
		BestPriceChance:      newPriceChanceView(p.BestOdds, bestImplied),
		DevigEdge:            p.DevigEdge,
		DevigNote:            p.DevigNote,
		BookCount:            p.BookCount,
		Books:                make([]BetBookView, 0, len(p.Books)),
		SnapshotBooks:        make([]BetBookView, 0, len(p.SnapshotBooks)),
	}
	for _, b := range p.Books {
		view.Books = append(view.Books, mapBetBookView(b))
	}
	for _, b := range p.SnapshotBooks {
		view.SnapshotBooks = append(view.SnapshotBooks, mapBetBookView(b))
	}
	return view
}

func mapBetBookView(b research.BookQuote) BetBookView {
	hit := analyzer.HitChanceFromPrice(b.Odds)
	return BetBookView{
		Book:        b.Book,
		Line:        researchLineText(b.Line),
		PriceChance: newPriceChanceView(b.Odds, hit),
		Home:        b.Home,
		Best:        b.Best,
	}
}

func mapBetLineStory(s research.BetStory) BetLineStory {
	drivers := make([]LineContextView, 0, len(s.Drivers))
	for _, d := range s.Drivers {
		drivers = append(drivers, LineContextView{
			Label:  d.Label,
			Value:  d.Value,
			Detail: d.Detail,
			Tone:   string(d.Tone),
		})
	}
	return BetLineStory{
		Thesis:  s.Thesis,
		Drivers: drivers,
	}
}

func mapBetPreviewPropBarView(b *research.PropBar) *BetPreviewPropBarView {
	if b == nil {
		return nil
	}
	return &BetPreviewPropBarView{
		Median:    formatNumber(b.Median),
		Line:      formatNumber(b.Line),
		HitRate:   b.HitRate,
		LinePct:   b.LinePct,
		MedianPct: b.MedianPct,
		Favorable: b.Favorable,
	}
}

func mapTeamBetContextView(tc *research.TeamBetContext) *TeamBetContextView {
	if tc == nil {
		return nil
	}
	teams := make([]TeamEPAContextView, 0, len(tc.Teams))
	for _, side := range tc.Teams {
		teams = append(teams, TeamEPAContextView{
			Team:       side.Team,
			Logo:       side.Logo,
			HasEPA:     side.HasEPA,
			OffPass:    side.OffPass,
			OffRush:    side.OffRush,
			DefPass:    side.DefPass,
			DefRush:    side.DefRush,
			DefOverall: side.DefOverall,
			Spectrum: []EPARankSpectrumView{
				epaRankSpectrum("off_pass", "Off pass", side.OffPassRank),
				epaRankSpectrum("off_rush", "Off rush", side.OffRushRank),
				epaRankSpectrum("def_pass", "Def pass", side.DefPassRank),
				epaRankSpectrum("def_rush", "Def rush", side.DefRushRank),
				epaRankSpectrum("def_overall", "Def overall", side.DefOverallRank),
			},
		})
	}
	view := &TeamBetContextView{
		GameID:          tc.GameID,
		Matchup:         tc.Matchup,
		Venue:           tc.Venue,
		Weather:         tc.Weather,
		Indoor:          tc.Indoor,
		KickoffISO:      kickoffISO(tc.Kickoff),
		KickoffFallback: kickoffFallback(tc.Kickoff),
		BetTeam:         tc.BetTeam,
		MarketLabel:     tc.MarketLabel,
		MarketValue:     tc.MarketValue,
		Teams:           teams,
		Injuries:        mapTeamInjuriesViews(tc.Injuries),
	}
	if tc.MarketOdds != 0 {
		view.MarketPriceChance = newPriceChanceView(
			tc.MarketOdds,
			analyzer.HitChanceFromPrice(tc.MarketOdds),
		)
	}
	return view
}

// epaRankSpectrum positions a 1-32 EPA rank on the soft-to-tough scale, with
// #32 (soft) at the green left edge and #1 (tough) at the rose right edge.
func epaRankSpectrum(key, label string, rank int) EPARankSpectrumView {
	row := EPARankSpectrumView{Key: key, Label: label, RankText: "—"}
	if rank <= 0 {
		return row
	}
	clamped := max(1, min(32, rank))
	row.HasRank = true
	row.Rank = clamped
	row.RankText = fmt.Sprintf("#%d", clamped)
	row.Pct = int(math.Round(float64(32-clamped) / 31 * 100))
	return row
}

func mapTeamInjuriesViews(src []research.TeamInjuries) []TeamInjuriesView {
	out := make([]TeamInjuriesView, 0, len(src))
	for _, ti := range src {
		injuries := make([]InjuryView, 0, len(ti.Injuries))
		for _, inj := range ti.Injuries {
			injuries = append(injuries, InjuryView{
				AthleteID:   inj.AthleteID,
				FullName:    inj.FullName,
				Position:    inj.Position,
				HeadshotURL: inj.HeadshotURL,
				Initials:    Initials(inj.FullName),
				Status:      inj.Status,
				Detail:      inj.Detail,
			})
		}
		out = append(out, TeamInjuriesView{
			Team:         ti.Team,
			Abbreviation: ti.Abbreviation,
			LogoURL:      ti.LogoURL,
			Injuries:     injuries,
		})
	}
	return out
}

// relatedBetCards lists the next-best cached bets in the same game, putting the
// same player's other markets first.
func relatedBetCards(
	game db.Game,
	rows []board.Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
	current board.Row,
	from, returnURL, homeBook string,
	slipID int64,
	activeAddURL string,
) []ResearchCardView {
	result := board.Explore(rows, games, stats, board.ExploreQuery{
		GameID: game.ID,
		Sort:   board.ExploreSortGrade,
		Limit:  len(rows),
	})
	related := make([]board.ScoredRow, 0, len(result.Rows))
	for _, scored := range result.Rows {
		// The other side of the same market is a hedge, not a related bet.
		if scored.Row.Market == current.Market {
			continue
		}
		related = append(related, scored)
	}
	slices.SortStableFunc(related, func(left, right board.ScoredRow) int {
		leftSame := current.PlayerID != "" && left.Row.PlayerID == current.PlayerID
		rightSame := current.PlayerID != "" && right.Row.PlayerID == current.PlayerID
		if leftSame != rightSame {
			if leftSame {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(right.Report.Value.Score, left.Report.Value.Score); c != 0 {
			return c
		}
		return cmp.Compare(left.Row.Text, right.Row.Text)
	})
	const maxRelated = 5
	if len(related) > maxRelated {
		related = related[:maxRelated]
	}
	cards := researchCards([]db.Game{game}, related, from, homeBook, slipID)
	if returnURL == "" {
		returnURL = from
	}
	for i := range cards {
		cards[i].ReturnURL = returnURL
		if activeAddURL != "" {
			cards[i].AddPostURL = activeAddURL
			cards[i].AddHref = ""
			continue
		}
		sel := db.SelectionKey{
			GameID:     cards[i].GameID,
			MarketType: cards[i].MarketType,
			Team:       cards[i].Team,
			PlayerName: cards[i].PlayerName,
			PlayerID:   cards[i].PlayerID,
			Side:       cards[i].Side,
		}
		cards[i].AddHref = betAddSheetHref(sel, cards[i].Line, cards[i].OddsValue, returnURL, false)
	}
	return cards
}

// betAddSheet renders the eligible-slip chooser dialog body for one bet.
func (h *researchHandlers) betAddSheet(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	gameID := strings.TrimSpace(query.Get("game_id"))
	market := strings.ToUpper(strings.TrimSpace(query.Get("market")))
	if market == "" {
		market = strings.ToUpper(strings.TrimSpace(query.Get("market_type")))
	}
	if h.deps.Store == nil || gameID == "" || market == "" || market == "OTHER" {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	dbStart := time.Now()
	game, err := h.deps.Store.GameByID(ctx, gameID)
	AddDBTiming(ctx, time.Since(dbStart))
	if errors.Is(err, db.ErrGameNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("game_id", gameID).Msg("load game for bet add sheet")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	side := strings.ToUpper(strings.TrimSpace(query.Get("side")))
	team := strings.TrimSpace(query.Get("team"))
	playerID := strings.TrimSpace(query.Get("player_id"))
	playerName := strings.TrimSpace(query.Get("player_name"))
	lineStr := strings.TrimSpace(query.Get("line"))
	oddsStr := strings.TrimSpace(query.Get("odds"))
	isAlt := parseBoolFormValue(query.Get("is_alt"))
	var lineVal *float64
	if lineStr != "" {
		if parsed, err := strconv.ParseFloat(lineStr, 64); err == nil {
			lineVal = &parsed
		}
	}
	isAlt = db.NormalizeLegAlt(db.Leg{MarketType: market, Line: lineVal, IsAlt: isAlt}).IsAlt
	selection := strings.TrimSpace(query.Get("selection"))
	if selection == "" {
		selection = db.BuildLegSelection(market, team, playerName, side, lineVal)
	}
	returnURL := safeReturnPath(query.Get("return"))
	if returnURL == "" {
		returnURL = "/research"
	}
	matchup := game.AwayTeam + " @ " + game.HomeTeam
	if matchup == " @ " {
		matchup = game.ID
	}
	now := h.deps.now()
	view := BetAddSheetView{
		GameID:     game.ID,
		MarketType: market,
		Team:       team,
		Side:       side,
		PlayerID:   playerID,
		PlayerName: playerName,
		Line:       lineStr,
		Odds:       oddsStr,
		IsAlt:      isAlt,
		Selection:  selection,
		Matchup:    matchup,
		ReturnURL:  returnURL,
		WeekID:     game.WeekID,
		KickedOff:  !now.Before(game.Kickoff),
		AddSlips:   h.betAddSlips(ctx, game),
	}
	if !view.KickedOff && h.deps.UserFrom != nil && h.deps.GroupFrom != nil {
		if user, ok := h.deps.UserFrom(ctx); ok {
			if group, ok := h.deps.GroupFrom(ctx); ok {
				members, err := h.deps.Store.GroupMembers(ctx, group.ID)
				if err == nil && len(members) == 1 {
					view.IsSolo = true
					view.DraftAction = "Start a draft"
					draft, found, err := h.deps.Store.DraftSlipForWeek(ctx, group.ID, game.WeekID, user.ID)
					if err == nil && found {
						view.HasDraft = true
						picks, err := slips.LoadPicks(ctx, h.deps.Store, draft, user.ID, now, slips.GamesNever)
						if err == nil {
							view.DraftPickCount = len(picks.Mine)
							if len(picks.Mine) == 1 {
								view.DraftAction = "Add to draft (1 pick)"
							} else if len(picks.Mine) > 1 {
								view.DraftAction = fmt.Sprintf("Add to draft (%d picks)", len(picks.Mine))
							}
						}
					}
				}
			}
		}
	}
	h.renderPartial(ctx, w, "bet-add-sheet", view)
}

// betAddSlips lists the viewer's open slips that are still in the pick step and
// include the bet's game.
func (h *researchHandlers) betAddSlips(ctx context.Context, game db.Game) []BetAddSlipView {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil
	}
	dbStart := time.Now()
	weekSlips, err := h.deps.Store.SlipsForWeek(ctx, group.ID, game.WeekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil
	}
	dbStart = time.Now()
	weekGames, err := h.deps.Store.GamesForWeek(ctx, game.WeekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil
	}
	now := h.deps.now()
	candidates := make([]db.Slip, 0, len(weekSlips))
	for _, slip := range weekSlips {
		if slip.Status != db.SlipOpen {
			continue
		}
		if len(slips.FilterGamesForSlip([]db.Game{game}, slip)) == 0 {
			continue
		}
		candidates = append(candidates, slip)
	}
	if len(candidates) == 0 {
		return nil
	}
	dbStart = time.Now()
	loaded, err := slips.LoadViews(
		ctx,
		h.deps.Store,
		candidates,
		user.ID,
		now,
		map[int64][]db.Game{game.WeekID: weekGames},
	)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil
	}
	views := make([]BetAddSlipView, 0, len(loaded))
	for _, view := range loaded {
		// A Versus slip closes at its first kickoff, which may be another game.
		if view.Next.Step != slips.StepPick {
			continue
		}
		views = append(views, BetAddSlipView{
			SlipID:   view.Slip.ID,
			SlipName: view.Slip.Name,
			PostURL:  fmt.Sprintf("/slips/%d/legs", view.Slip.ID),
			Summary:  fmt.Sprintf("%d/%d picked", len(view.Mine), view.Slip.LegsPerMember),
		})
	}
	return views
}

// researchGameProps loads props for one targeted game on an explicit tap, then
// returns the explorer so any props that landed show up in place.
func (h *researchHandlers) researchGameProps(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")
	if gameID == "" || h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	dbStart := time.Now()
	_, err := h.deps.Store.GameByID(r.Context(), gameID)
	AddDBTiming(r.Context(), time.Since(dbStart))
	if errors.Is(err, db.ErrGameNotFound) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		h.deps.Logger.Error().Err(err).Str("game_id", gameID).Msg("load game for props")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	if h.deps.Refresh != nil {
		if err := h.deps.Refresh.SyncGameProps(r.Context(), gameID); err != nil {
			h.deps.Logger.Warn().Err(err).Str("game_id", gameID).Msg("sync game props from research")
		}
	}

	query := parseResearchQuery(r)
	query.GameID = gameID
	explore := h.buildExplore(r.Context(), query, "")
	explore = h.researchPanel(r.Context(), r, explore)
	explore.OOB = true
	w.Header().Set("Hx-Push-Url", researchPushURL(queryFromExplore(explore)))
	h.renderPartial(r.Context(), w, "research-explore", explore)
}

// researchGame serves the game research partial.
func (h *researchHandlers) researchGame(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")
	if gameID == "" || h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	view, err := h.loadGameResearch(r.Context(), gameID)
	if errors.Is(err, db.ErrGameNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("game_id", gameID).Msg("load game research")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	h.renderPartial(r.Context(), w, "research-game", view)
}

// researchPlayer serves the player research partial.
func (h *researchHandlers) researchPlayer(w http.ResponseWriter, r *http.Request) {
	espnID := r.PathValue("espnID")
	if espnID == "" || h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	legIDStr := strings.TrimSpace(r.URL.Query().Get("leg_id"))
	market := strings.TrimSpace(r.URL.Query().Get("market"))
	lineStr := strings.TrimSpace(r.URL.Query().Get("line"))
	window := strings.TrimSpace(r.URL.Query().Get("window"))

	view, err := h.loadPlayerResearch(r.Context(), espnID, legIDStr, market, lineStr, window)
	if errors.Is(err, db.ErrPlayerNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("athlete_id", espnID).Msg("load player research")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	h.renderPartial(r.Context(), w, "research-player", view)
}

// parseResearchQuery reads the explorer's query from the URL or a submitted form.
func parseResearchQuery(r *http.Request) researchQuery {
	if r.Method == http.MethodPost && r.PostForm == nil {
		_ = r.ParseForm()
	}
	value := func(key string) string {
		if raw := r.URL.Query().Get(key); raw != "" {
			return raw
		}
		if r.PostForm != nil {
			return r.PostForm.Get(key)
		}
		return ""
	}
	q := researchQuery{
		View:       normalizeBuildView(value("view")),
		SlipID:     parsePositiveInt64(value("slip_id")),
		FitFilter:  research.ParseBestFitsFilter(value("fit")),
		RiskMode:   board.ParseRiskMode(value("risk")),
		TargetLegs: parseBuildTargetLegs(value("legs")),
		Q:          strings.TrimSpace(value("q")),
		GameID:     strings.TrimSpace(value("game_id")),
		PlayerID:   strings.TrimSpace(value("player_id")),
		Category:   board.Category(strings.TrimSpace(value("cat"))),
		Grade:      normalizeResearchGrade(value("grade")),
		Sort:       board.ExploreSort(strings.TrimSpace(value("sort"))),
		Limit:      intFromString(value("limit")),
	}
	if !slices.Contains(board.Categories, q.Category) {
		q.Category = ""
	}
	if !slices.Contains(board.ExploreSorts, q.Sort) {
		q.Sort = ""
	}
	if q.Limit < 0 {
		q.Limit = 0
	}
	return q
}

// normalizeResearchGrade folds a price-tag chip value to its slug. An unknown
// value reads as no price-tag filter.
func normalizeResearchGrade(value string) string {
	tag, ok := analyzer.ParsePriceTag(value)
	if !ok {
		return ""
	}
	return tag.Slug()
}

// researchPriceTags expands a price-tag chip slug to the PriceTag slice it keeps.
func researchPriceTags(value string) []analyzer.PriceTag {
	tag, ok := analyzer.ParsePriceTag(value)
	if !ok {
		return nil
	}
	return []analyzer.PriceTag{tag}
}

// researchURL builds one explorer URL. The path selects the partial or the full
// page; every filter that is set rides along.
func researchURL(path string, q researchQuery) string {
	values := url.Values{}
	if q.View != "" && q.View != BuildViewFits {
		values.Set("view", string(q.View))
	}
	if q.SlipID > 0 {
		values.Set("slip_id", strconv.FormatInt(q.SlipID, 10))
	}
	if q.FitFilter != "" && q.FitFilter != research.BestFitsFilterAll {
		values.Set("fit", string(q.FitFilter))
	}
	if q.RiskMode != "" && q.RiskMode != board.RiskBalanced {
		values.Set("risk", string(q.RiskMode))
	}
	if q.TargetLegs >= minAutoFinishLegs && q.TargetLegs <= maxAutoFinishLegs {
		values.Set("legs", strconv.Itoa(q.TargetLegs))
	}
	if q.Q != "" {
		values.Set("q", q.Q)
	}
	if q.GameID != "" {
		values.Set("game_id", q.GameID)
	}
	if q.PlayerID != "" {
		values.Set("player_id", q.PlayerID)
	}
	if q.Category != "" {
		values.Set("cat", string(q.Category))
	}
	if q.Grade != "" {
		values.Set("grade", q.Grade)
	}
	if q.Sort != "" {
		values.Set("sort", string(q.Sort))
	}
	if q.Limit > 0 {
		values.Set("limit", strconv.Itoa(q.Limit))
	}
	if encoded := values.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

// researchPushURL is the full page URL the explorer pushes into the address bar.
func researchPushURL(q researchQuery) string {
	return researchURL("/research", q)
}

// researchExploreURL is the HTMX partial URL for one query.
func researchExploreURL(q researchQuery) string {
	return researchURL("/research/explore", q)
}

// queryFromExplore returns the request a rendered explorer stands for, using
// the resolved game and player targets. The default page size stays out of the
// URL so shared links read cleanly.
func queryFromExplore(view ResearchExploreView) researchQuery {
	limit := view.Limit
	if limit <= board.DefaultExploreLimit {
		limit = 0
	}
	q := researchQuery{
		View:     normalizeBuildView(view.View),
		SlipID:   view.SlipID,
		Q:        view.Search,
		GameID:   view.GameID,
		PlayerID: view.PlayerID,
		Category: board.Category(view.Category),
		Grade:    view.Grade,
		Sort:     board.ExploreSort(view.Sort),
		Limit:    limit,
	}
	if view.BestFits != nil {
		q.FitFilter = research.ParseBestFitsFilter(view.BestFits.Filter)
		q.RiskMode = board.ParseRiskMode(view.BestFits.RiskMode)
		q.TargetLegs = view.BestFits.TargetLegs
	}
	return q
}

// buildExplore loads one week of cached games, odds, and roster, scores the
// slate, and shapes the explorer partial. It never syncs anything, so browsing,
// searching, filtering, and sorting make zero paid API calls.
func (h *researchHandlers) buildExplore(
	ctx context.Context,
	q researchQuery,
	playerName string,
) ResearchExploreView {
	return h.buildExploreWithSlip(ctx, q, playerName, nil)
}

func (h *researchHandlers) buildExploreWithSlip(
	ctx context.Context,
	q researchQuery,
	playerName string,
	activeSlip *slips.View,
) ResearchExploreView {
	view := ResearchExploreView{
		View:     string(normalizeBuildView(string(q.View))),
		SlipID:   q.SlipID,
		Search:   q.Q,
		GameID:   q.GameID,
		PlayerID: q.PlayerID,
		Category: string(q.Category),
		Grade:    q.Grade,
		Sort:     string(q.Sort),
		Limit:    q.Limit,
	}
	if view.Limit <= 0 {
		view.Limit = board.DefaultExploreLimit
	}
	result := board.Explore(nil, nil, nil, board.ExploreQuery{})

	if h.deps.Store == nil {
		finishResearchExplore(&view, result)
		return view
	}

	dbStart := time.Now()
	week, err := h.deps.Store.LatestWeek(ctx)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		view.NoGames = true
		finishResearchExplore(&view, result)
		return view
	}
	view.WeekLabel = weekLabel(week)

	dbStart = time.Now()
	games, err := h.deps.Store.GamesForWeek(ctx, week.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		view.NoGames = true
		finishResearchExplore(&view, result)
		return view
	}
	view.Games = researchGameOptions(games, view.GameID)
	view.NoGames = len(games) == 0

	teams := weekTeams(games)
	dbStart = time.Now()
	roster, _ := h.deps.Store.RosterForTeams(ctx, teams)
	AddDBTiming(ctx, time.Since(dbStart))

	if view.PlayerID == "" && playerName != "" {
		norm := db.NormalizePlayerName(playerName)
		for _, player := range roster {
			if db.NormalizePlayerName(player.FullName) == norm {
				view.PlayerID = player.AthleteID
				break
			}
		}
		if view.PlayerID == "" && view.Search == "" {
			view.Search = playerName
		}
	}

	now := h.deps.now()
	homeBook := h.researchViewer(ctx)
	boardStart := time.Now()
	loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		AllGames:    games,
		Games:       games,
		Roster:      roster,
		HomeBook:    homeBook,
		Now:         now,
		WithSignals: true,
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	if err != nil {
		view.Players = researchPlayerOptions(roster, nil, view.PlayerID)
		markResearchSelection(&view)
		view.NoLines = !view.NoGames
		finishResearchExplore(&view, result)
		return view
	}

	rows := loaded.Rows
	view.Players = researchPlayerOptions(roster, rows, view.PlayerID)
	markResearchSelection(&view)
	boardGames, boardStats := loaded.Games, loaded.Stats

	view.AllStarted = !view.NoGames && board.StartedCount(games, now) == len(games)
	view.NoLines = !view.NoGames && !view.AllStarted && len(rows) == 0

	if view.View == string(BuildViewExplore) {
		result = board.Explore(rows, boardGames, boardStats, board.ExploreQuery{
			Q:         view.Search,
			GameID:    view.GameID,
			PlayerID:  view.PlayerID,
			Category:  board.Category(view.Category),
			PriceTags: researchPriceTags(view.Grade),
			Sort:      board.ExploreSort(view.Sort),
			Limit:     q.Limit,
		})

		view.Cards = researchCards(games, result.Rows, researchPushURL(queryFromExplore(view)), homeBook, view.SlipID)
		attachCardSlipImpact(view.Cards, result.Rows, boardGames, activeSlip, now)
		view.TotalMatched = result.TotalMatched
		view.HasMore = result.HasMore
		view.Empty = len(result.Rows) == 0 && !view.NoGames && !view.NoLines && !view.AllStarted

		if result.HasMore {
			next := queryFromExplore(view)
			next.Limit = view.Limit + board.DefaultExploreLimit
			view.MoreHref = researchExploreURL(next)
			view.MorePushURL = researchPushURL(next)
		}
	}

	if view.View == string(BuildViewFits) {
		view.BestFits = buildBestFitsView(
			q,
			games,
			rows,
			boardGames,
			boardStats,
			activeSlip,
			now,
			view.NoGames,
			view.NoLines,
			view.AllStarted,
		)
	}

	if view.View == string(BuildViewScripts) {
		view.GameScripts = buildGameScriptsView(
			q,
			games,
			rows,
			boardGames,
			boardStats,
			activeSlip,
			now,
			view.NoGames,
			view.NoLines,
			view.AllStarted,
		)
	}

	finishResearchExploreTargets(&view, games, rows)
	finishResearchExplore(&view, result)
	return view
}

// researchGameOptions lists the week's games for the targeted picker.
func researchGameOptions(games []db.Game, selectedID string) []ResearchGameOption {
	options := make([]ResearchGameOption, 0, len(games))
	for _, game := range games {
		label := fmt.Sprintf("%s @ %s", game.AwayTeam, game.HomeTeam)
		if game.AwayTeam == "" || game.HomeTeam == "" {
			label = game.ID
		}
		options = append(options, ResearchGameOption{
			ID:       game.ID,
			Label:    label,
			Selected: game.ID == selectedID,
		})
	}
	return options
}

// researchPlayerOptions lists rostered athletes who have a line this week
// (plus the selected player) for the targeted picker, sorted by name.
func researchPlayerOptions(
	roster []db.RosterPlayer,
	rows []board.Row,
	selectedID string,
) []ResearchPlayerOption {
	withLines := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.PlayerID != "" {
			withLines[row.PlayerID] = struct{}{}
		}
	}
	options := make([]ResearchPlayerOption, 0, len(withLines)+1)
	for _, player := range roster {
		_, hasLine := withLines[player.AthleteID]
		if !hasLine && (selectedID == "" || player.AthleteID != selectedID) {
			continue
		}
		options = append(options, ResearchPlayerOption{
			ID:       player.AthleteID,
			Name:     player.FullName,
			Team:     player.Team,
			Position: player.Position,
		})
	}
	slices.SortFunc(options, func(a, b ResearchPlayerOption) int {
		return strings.Compare(a.Name, b.Name)
	})
	return options
}

// markResearchSelection marks the resolved game and player in the pickers.
func markResearchSelection(view *ResearchExploreView) {
	for i := range view.Games {
		view.Games[i].Selected = view.Games[i].ID == view.GameID
	}
	for i := range view.Players {
		view.Players[i].Selected = view.Players[i].ID == view.PlayerID
	}
}

// researchViewer returns the signed-in person's home book.
func (h *researchHandlers) researchViewer(ctx context.Context) string {
	if h.deps.UserFrom == nil {
		return ""
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok || user.HomeBook == nil {
		return ""
	}
	return *user.HomeBook
}

// researchCards maps one explorer page to the candidate cards. from is the
// explorer URL a card's per-bet page returns to.
func researchCards(games []db.Game, rows []board.ScoredRow, from, homeBook string, slipID int64) []ResearchCardView {
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}
	cards := make([]ResearchCardView, 0, len(rows))
	for _, scored := range rows {
		row := scored.Row
		game := byID[row.GameID]
		priceChance := newPriceChanceView(row.Odds, scored.Report.Hit)
		priceChance.Class = "shrink-0"
		priceChance.PriceClass = "ui-odds text-xs font-semibold text-ink"
		card := ResearchCardView{
			GameID:          row.GameID,
			Market:          researchMarketLabel(row.Market),
			MarketType:      row.Market,
			Side:            row.Side,
			Team:            row.Team,
			Line:            researchLineText(row.Line),
			Selection:       row.Text,
			PlayerName:      row.PlayerName,
			PlayerID:        row.PlayerID,
			Position:        row.Position,
			HeadshotURL:     row.HeadshotURL,
			Initials:        Initials(row.PlayerName),
			Matchup:         game.AwayTeam + " @ " + game.HomeTeam,
			KickoffISO:      kickoffISO(row.Kickoff),
			KickoffFallback: kickoffFallback(row.Kickoff),
			Odds:            formatOdds(row.Odds),
			OddsValue:       row.Odds,
			PriceChance:     priceChance,
			Review:          legReviewView(scored.Report),
			Reason:          scored.Reason,
			SplitLine:       splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook),
			IsAlt:           row.IsAlt,
			AwayLogo:        db.StringValue(game.AwayLogo),
			HomeLogo:        db.StringValue(game.HomeLogo),
		}
		sel := db.SelectionKey{
			GameID:     row.GameID,
			MarketType: row.Market,
			Team:       row.Team,
			PlayerName: row.PlayerName,
			PlayerID:   row.PlayerID,
			Side:       row.Side,
		}
		card.BetHref = betResearchHrefWithLine(sel, from, slipID, row.Line, row.IsAlt)
		card.PreviewHref = betPreviewHrefWithLine(sel, from, slipID, row.Line, row.IsAlt)
		card.AddHref = betAddSheetHref(sel, card.Line, row.Odds, from, row.IsAlt)
		if card.Matchup == " @ " {
			card.Matchup = game.ID
		}
		switch row.Team {
		case game.AwayTeam:
			card.TeamLogo = card.AwayLogo
		case game.HomeTeam:
			card.TeamLogo = card.HomeLogo
		}
		cards = append(cards, card)
	}
	return cards
}

// researchMarketLabel names a row's market on its card.
func researchMarketLabel(market string) string {
	switch market {
	case "SPREAD":
		return "Spread"
	case "ML":
		return "Moneyline"
	case "TOTAL":
		return "Total"
	case "TEAM_TOTAL":
		return "Team total"
	default:
		if label := db.MarketLabel(market); label != "" {
			return label
		}
		return market
	}
}

// researchLineText prints a row's line for a per-bet link.
func researchLineText(line *float64) string {
	if line == nil {
		return ""
	}
	return formatNumber(*line)
}

// betSelectionHrefWithLine builds a per-bet URL rooted at base from a
// SelectionKey. Primary links leave the line and price out so a shared link
// survives line drift. Alt and multi-TD links carry the exact line so they
// resolve their rung.
func betSelectionHrefWithLine(
	base string,
	sel db.SelectionKey,
	from string,
	slipID int64,
	line *float64,
	isAlt bool,
) string {
	if sel.GameID == "" || sel.MarketType == "" || sel.MarketType == "OTHER" {
		return ""
	}
	values := url.Values{}
	values.Set("game_id", sel.GameID)
	values.Set("market", sel.MarketType)
	if sel.Side != "" {
		values.Set("side", sel.Side)
	}
	if sel.Team != "" {
		values.Set("team", sel.Team)
	}
	if sel.PlayerID != "" {
		values.Set("player_id", sel.PlayerID)
	}
	if sel.PlayerName != "" {
		values.Set("player_name", sel.PlayerName)
	}
	if isAlt && line != nil {
		values.Set("line", researchLineText(line))
	}
	if from != "" {
		values.Set("from", from)
	}
	if slipID > 0 {
		values.Set("slip_id", strconv.FormatInt(slipID, 10))
	}
	return base + "?" + values.Encode()
}

// betResearchHrefWithLine builds a per-bet research link, attaching exact line
// when isAlt is true so alternate and multi-TD rows resolve their exact rung.
func betResearchHrefWithLine(sel db.SelectionKey, from string, slipID int64, line *float64, isAlt bool) string {
	return betSelectionHrefWithLine("/research/bet", sel, from, slipID, line, isAlt)
}

// betPreviewHrefWithLine builds the HTMX lazy-load URL for a bet's inline
// preview, attaching exact line when isAlt is true.
func betPreviewHrefWithLine(sel db.SelectionKey, from string, slipID int64, line *float64, isAlt bool) string {
	return betSelectionHrefWithLine("/research/bet/preview", sel, from, slipID, line, isAlt)
}

// betAddSheetHref builds the HTMX URL for the eligible-slip chooser dialog.
// Returns "" when the selection cannot be added to a slip.
func betAddSheetHref(sel db.SelectionKey, line string, odds int, returnURL string, isAlt bool) string {
	if sel.GameID == "" || sel.MarketType == "" || sel.MarketType == "OTHER" {
		return ""
	}
	values := url.Values{}
	values.Set("game_id", sel.GameID)
	values.Set("market", sel.MarketType)
	if sel.Side != "" {
		values.Set("side", sel.Side)
	}
	if sel.Team != "" {
		values.Set("team", sel.Team)
	}
	if sel.PlayerID != "" {
		values.Set("player_id", sel.PlayerID)
	}
	if sel.PlayerName != "" {
		values.Set("player_name", sel.PlayerName)
	}
	if line != "" {
		values.Set("line", line)
	}
	if odds != 0 {
		values.Set("odds", strconv.Itoa(odds))
	}
	if isAlt {
		values.Set("is_alt", "1")
	}
	if returnURL != "" {
		values.Set("return", returnURL)
	}
	return "/bets/add-sheet?" + values.Encode()
}

// finishResearchExploreTargets records the sheet links and the explicit props
// button a targeted game may need.
func finishResearchExploreTargets(
	view *ResearchExploreView,
	games []db.Game,
	rows []board.Row,
) {
	current := queryFromExplore(*view)
	current.Limit = 0
	if view.GameID != "" {
		view.GameSheetHref = researchPushURL(current)
	}
	if view.PlayerID != "" {
		view.PlayerSheetHref = researchPushURL(current)
	}
	back := current
	back.GameID = ""
	back.PlayerID = ""
	back.Limit = 0
	view.BackHref = researchPushURL(back)

	if view.GameID == "" {
		return
	}
	for _, game := range games {
		if game.ID == view.GameID {
			view.PropsMatchup = game.AwayTeam + " @ " + game.HomeTeam
			if view.PropsMatchup == " @ " {
				view.PropsMatchup = game.ID
			}
			break
		}
	}
	view.PropsGameID = view.GameID
	hasLines := false
	hasProps := false
	for _, row := range rows {
		if row.GameID != view.GameID {
			continue
		}
		hasLines = true
		if row.Category != board.CategoryLines {
			hasProps = true
			break
		}
	}
	view.GameNoProps = hasLines && !hasProps
}

// finishResearchExplore fills the view switcher, chip bars, and pagination
// links from one result and the resolved query.
func finishResearchExplore(view *ResearchExploreView, result board.ExploreResult) {
	current := queryFromExplore(*view)
	view.SelfExploreURL = researchExploreURL(current)
	current.Limit = 0
	view.ViewTabs = buildViewTabs(current)
	exploreQuery := current
	exploreQuery.View = BuildViewExplore
	view.ExploreHref = researchExploreURL(exploreQuery)
	view.ExplorePushURL = researchPushURL(exploreQuery)
	view.CategoryChips = researchCategoryChips(current, result)
	view.GradeChips = researchGradeChips(current, result)
	view.SortChips = researchSortChips(current)
}

func buildViewTabs(q researchQuery) []ResearchChip {
	active := normalizeBuildView(string(q.View))
	tabs := []struct {
		view  BuildView
		label string
	}{
		{view: BuildViewFits, label: "Best Fits"},
		{view: BuildViewScripts, label: "Game Scripts"},
		{view: BuildViewExplore, label: "Explore"},
	}
	chips := make([]ResearchChip, 0, len(tabs))
	for _, t := range tabs {
		next := q
		next.View = t.view
		next.Limit = 0
		chips = append(chips, researchChip(next, t.label, 0, active == t.view))
	}
	return chips
}

// researchCategoryChips builds the bet-type chips with their counts.
func researchCategoryChips(q researchQuery, result board.ExploreResult) []ResearchChip {
	chips := make([]ResearchChip, 0, len(board.Categories)+1)
	all := 0
	for _, count := range result.CategoryCounts {
		all += count
	}
	next := q
	next.Category = ""
	chips = append(chips, researchChip(next, "All", all, q.Category == ""))
	for _, category := range board.Categories {
		next := q
		next.Category = category
		chips = append(
			chips,
			researchChip(next, category.Label(), result.CategoryCounts[category], q.Category == category),
		)
	}
	return chips
}

// researchChip fills one chip's links from the query it asks for.
func researchChip(next researchQuery, label string, count int, active bool) ResearchChip {
	next.Limit = 0
	return ResearchChip{
		Label:   label,
		Count:   count,
		Active:  active,
		Href:    researchExploreURL(next),
		PushURL: researchPushURL(next),
	}
}

// researchGradeChips builds the price-tag chips with their counts.
func researchGradeChips(q researchQuery, result board.ExploreResult) []ResearchChip {
	all := 0
	for _, count := range result.PriceTagCounts {
		all += count
	}
	tags := analyzer.PriceTags()
	chips := make([]ResearchChip, 0, len(tags)+1)
	next := q
	next.Grade = ""
	chips = append(chips, researchChip(next, "All", all, q.Grade == ""))
	for _, tag := range tags {
		slug := tag.Slug()
		next := q
		next.Grade = slug
		chips = append(chips, researchChip(next, string(tag), result.PriceTagCounts[tag], q.Grade == slug))
	}
	return chips
}

// researchSortChips builds the sort links. An empty sort is the default grade
// sort, so Best grade stays current until another chip is picked.
func researchSortChips(q researchQuery) []ResearchChip {
	chips := make([]ResearchChip, 0, len(board.ExploreSorts))
	for _, sort := range board.ExploreSorts {
		next := q
		next.Sort = sort
		active := q.Sort == sort || (q.Sort == "" && sort == board.ExploreSortGrade)
		chips = append(chips, researchChip(next, sort.Label(), 0, active))
	}
	return chips
}

// saveMatch saves a manual player match fix.
func (h *researchHandlers) saveMatch(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	oddsName := strings.TrimSpace(r.PostForm.Get("odds_name"))
	if oddsName == "" {
		oddsName = strings.TrimSpace(r.PostForm.Get("player_name"))
	}
	team := strings.TrimSpace(r.PostForm.Get("team"))
	athleteID := strings.TrimSpace(r.PostForm.Get("athlete_id"))
	gameID := strings.TrimSpace(r.PostForm.Get("game_id"))

	if oddsName == "" || team == "" || athleteID == "" {
		http.Error(w, "missing required match fields", http.StatusBadRequest)
		return
	}

	if err := h.deps.Store.SaveManualPlayerMatch(r.Context(), oddsName, team, athleteID); err != nil {
		h.deps.Logger.Error().Err(err).Msg("save manual match")
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if r.Header.Get("Hx-Request") != "" && gameID != "" {
		view, err := h.loadGameResearch(r.Context(), gameID)
		if err == nil {
			h.renderPartial(r.Context(), w, "research-game", view)
			return
		}
	}

	if gameID != "" {
		http.Redirect(w, r, "/research?game_id="+url.QueryEscape(gameID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/research", http.StatusSeeOther)
}

// loadGameResearch builds the GameResearchView for one game from cached data.
func (h *researchHandlers) loadGameResearch(ctx context.Context, gameID string) (*GameResearchView, error) {
	dbStart := time.Now()
	report, err := h.researchService().LoadGame(ctx, gameID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	return gameResearchViewFromReport(report), nil
}

func gameResearchViewFromReport(report *research.GameReport) *GameResearchView {
	if report == nil {
		return nil
	}
	view := &GameResearchView{
		GameID:        report.Game.ID,
		GameTitle:     report.GameTitle,
		HomeTeam:      report.Game.HomeTeam,
		AwayTeam:      report.Game.AwayTeam,
		HomeLogo:      report.HomeLogo,
		AwayLogo:      report.AwayLogo,
		HasProps:      report.HasProps,
		RosterOptions: make([]RosterOptionView, 0, len(report.RosterOptions)),
		Injuries:      mapTeamInjuriesViews(report.Injuries),
		Matches:       make([]PropMatchView, 0, len(report.Matches)),
	}
	for _, opt := range report.RosterOptions {
		view.RosterOptions = append(view.RosterOptions, RosterOptionView{
			AthleteID: opt.AthleteID,
			FullName:  opt.FullName,
			Team:      opt.Team,
			Position:  opt.Position,
		})
	}
	for _, m := range report.Matches {
		initials := ""
		if m.Matched {
			initials = Initials(m.OddsName)
			if m.AthleteName != "" {
				initials = Initials(m.AthleteName)
			}
		}
		view.Matches = append(view.Matches, PropMatchView{
			OddsName:      m.OddsName,
			Team:          m.Team,
			ESPNAthleteID: m.ESPNAthleteID,
			AthleteName:   m.AthleteName,
			Position:      m.Position,
			HeadshotURL:   m.HeadshotURL,
			Initials:      initials,
			Manual:        m.Manual,
			Matched:       m.Matched,
		})
	}
	return view
}

// researchLegOverride resolves an optional leg_id query for the viewer. A hidden
// or other-group leg contributes no override.
func (h *researchHandlers) researchLegOverride(
	ctx context.Context,
	rawID string,
) (string, *float64, error) {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return "", nil, nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return "", nil, nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return "", nil, nil
	}
	leg, ok, err := resolveVisibleLeg(ctx, h.deps, user, group, rawID, h.deps.now())
	if err != nil || !ok {
		return "", nil, err
	}
	return leg.MarketType, leg.Line, nil
}

// loadPlayerResearch builds the PlayerResearchView for one athlete from cached
// data by delegating domain loading to research.Service and mapping URLs and
// presentation classes.
func (h *researchHandlers) loadPlayerResearch(
	ctx context.Context,
	athleteID, legIDStr, marketParam, lineParam, windowParam string,
) (*PlayerResearchView, error) {
	req := research.PlayerRequest{
		AthleteID: athleteID,
		Market:    marketParam,
		Window:    windowParam,
	}
	if legIDStr != "" {
		legMarket, legLine, err := h.researchLegOverride(ctx, legIDStr)
		if err != nil {
			return nil, err
		}
		req.LegMarket = legMarket
		req.LegLine = legLine
	}
	if lineParam != "" {
		if parsed, err := strconv.ParseFloat(lineParam, 64); err == nil {
			req.Line = &parsed
		}
	}
	if h.deps.UserFrom != nil {
		if u, ok := h.deps.UserFrom(ctx); ok && u.HomeBook != nil {
			req.HomeBook = *u.HomeBook
		}
	}

	dbStart := time.Now()
	report, err := h.researchService().LoadPlayer(ctx, req)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	return mapPlayerResearchView(report), nil
}

func mapPlayerResearchView(r *research.PlayerReport) *PlayerResearchView {
	view := &PlayerResearchView{
		AthleteID:        r.AthleteID,
		Name:             r.Name,
		Team:             r.Team,
		Position:         r.Position,
		Jersey:           r.Jersey,
		HeadshotURL:      r.HeadshotURL,
		Initials:         Initials(r.Name),
		TeamLogo:         r.TeamLogo,
		InjuryStatus:     r.InjuryStatus,
		GamesPlayed:      r.GamesPlayed,
		Window:           research.NormalizeWindow(r.Window),
		WindowOptions:    buildPlayerWindowOptions(r),
		ActiveMarket:     r.ActiveMarket,
		ActiveMarketName: r.ActiveMarketName,
		ComparisonLine:   r.ComparisonLine,
		PlayerChart:      mapBarChartView(r.PlayerChart),
		OppDefenseTitle:  r.OppDefenseTitle,
	}
	if r.ComparisonLine != nil {
		view.HasLine = true
		view.LineStr = formatNumber(*r.ComparisonLine)
	}
	if r.L5Median != nil {
		view.L5Median = formatNumber(*r.L5Median)
	}
	if r.SeasonMean != nil {
		view.SeasonMean = fmt.Sprintf("%.1f", *r.SeasonMean)
	}
	if r.L5Total > 0 {
		view.L5HitRate = fmt.Sprintf("%d/%d", r.L5Hits, r.L5Total)
	}
	if r.SeasonTotal > 0 {
		view.SeasonHitRate = fmt.Sprintf("%d/%d", r.SeasonHits, r.SeasonTotal)
		view.SeasonHitPct = max(0, min(100, int(math.Round(float64(r.SeasonHits)/float64(r.SeasonTotal)*100))))
	}
	if r.L5Min != nil && r.L5Max != nil {
		view.L5MinMax = fmt.Sprintf("%s–%s", formatNumber(*r.L5Min), formatNumber(*r.L5Max))
	}
	view.HitDots = buildHitDots(r.PlayerChart.Bars)
	view.BeatOwnLineHits = r.OwnLineHits
	view.BeatOwnLineTotal = r.OwnLineTotal
	if r.OwnLineTotal > 0 {
		view.BeatOwnLineRate = fmt.Sprintf("%d/%d", r.OwnLineHits, r.OwnLineTotal)
	}
	view.RangeBullet = buildRangeBullet(r)
	if eva := r.ExpectedVsActual; eva != nil {
		view.ExpectedVsActual = &ExpectedVsActualView{
			Label:       eva.Label,
			Summary:     eva.Summary,
			ActualPct:   max(0, min(100, eva.ActualPct)),
			ExpectedPct: max(0, min(100, eva.ExpectedPct)),
			Delta:       fmt.Sprintf("%+.1f", eva.Delta),
			Over:        eva.Delta > 0,
		}
	}
	view.CorrelatedStats = mapCorrelatedStatViews(r.CorrelatedStats)
	if n := len(r.PlayerChart.Bars); n > 5 {
		view.ChartScrollable = true
		view.ChartMinWidthPx = 56 + n*52
	}

	if r.OppOverallDef != nil {
		view.OppOverallBadge = mapDefRankBadge(r.OppOverallDef)
	}
	if r.OppPosDef != nil {
		view.OppPosBadge = mapDefRankBadge(r.OppPosDef)
	}
	if r.OppDefenseChart != nil {
		chart := mapBarChartView(*r.OppDefenseChart)
		view.OppDefenseChart = &chart
	}

	if r.Matchup != nil {
		mc := &MatchupContextView{
			GameID:        r.Matchup.GameID,
			Opponent:      r.Matchup.Opponent,
			OpponentLabel: r.Matchup.OpponentLabel,
			OpponentLogo:  r.Matchup.OpponentLogo,
			Weather:       r.Matchup.Weather,
		}
		if r.Matchup.Spread != nil {
			mc.Spread = formatSignedNumber(*r.Matchup.Spread)
		}
		if r.Matchup.GameTotal != nil {
			mc.GameTotal = formatNumber(*r.Matchup.GameTotal)
		}
		view.Matchup = mc
	}

	if len(r.UsageTiles) > 0 {
		tiles := make([]UsageTileView, len(r.UsageTiles))
		for i, t := range r.UsageTiles {
			tiles[i] = UsageTileView{Label: t.Label, Value: t.Value}
		}
		view.UsageTiles = tiles
	}

	if len(r.AvailableMarkets) > 0 {
		opts := make([]MarketOptionView, len(r.AvailableMarkets))
		for i, m := range r.AvailableMarkets {
			href := fmt.Sprintf(
				"/research/players/%s?market=%s",
				url.PathEscape(r.AthleteID),
				url.QueryEscape(m.Market),
			)
			if r.Window != "" && r.Window != research.WindowL5 {
				href += "&window=" + url.QueryEscape(r.Window)
			}
			opts[i] = MarketOptionView{
				Market: m.Market,
				Label:  m.Label,
				Active: m.Active,
				Href:   href,
			}
		}
		view.AvailableMarkets = opts
	}

	return view
}

func mapBarChartView(c research.BarChart) BarChartView {
	out := BarChartView{
		HasLine: c.HasLine,
		LinePct: c.LinePct,
		Bars:    make([]HitBarView, len(c.Bars)),
	}
	if c.Line != nil {
		out.LineStr = formatNumber(*c.Line)
	}
	for i, b := range c.Bars {
		resultClass, resultText := "bar-neutral", ""
		switch b.Outcome {
		case research.BarOutcomeOver:
			resultClass, resultText = "bar-hit", "OVER"
		case research.BarOutcomeUnder:
			resultClass, resultText = "bar-miss", "UNDER"
		case research.BarOutcomePush:
			resultClass, resultText = "bar-push", "PUSH"
		}
		bar := HitBarView{
			Index:         b.Index,
			Label:         b.Label,
			SubLabel:      b.SubLabel,
			Value:         b.Value,
			ValueStr:      formatNumber(b.Value),
			HeightPct:     b.HeightPct,
			ResultClass:   resultClass,
			ResultText:    resultText,
			OpponentLabel: b.OpponentLabel,
			Weather:       b.Weather,
		}
		if b.OverallDef != nil {
			bar.OverallDef = mapDefRankBadge(b.OverallDef)
		}
		if b.PosDef != nil {
			bar.PosDef = mapDefRankBadge(b.PosDef)
		}
		if b.Line != nil {
			bar.LineStr = "Line " + formatNumber(*b.Line)
			bar.LineValue = formatNumber(*b.Line)
			bar.LinePct = b.LinePct
			bar.HasOwnLine = true
		}
		if b.BeatOwnLine != nil {
			bar.BeatOwnLine = *b.BeatOwnLine
		}
		out.Bars[i] = bar
	}
	return out
}

// buildPlayerWindowOptions builds the L5/L10/Season toggle links while
// preserving the active market and comparison line.
func buildPlayerWindowOptions(r *research.PlayerReport) []WindowOptionView {
	if r == nil || r.AthleteID == "" {
		return nil
	}
	active := research.NormalizeWindow(r.Window)
	windows := []struct {
		key   string
		label string
	}{
		{key: research.WindowL5, label: "L5"},
		{key: research.WindowL10, label: "L10"},
		{key: research.WindowSeason, label: "Season"},
	}
	options := make([]WindowOptionView, 0, len(windows))
	for _, w := range windows {
		values := url.Values{}
		if r.ActiveMarket != "" {
			values.Set("market", r.ActiveMarket)
		}
		if w.key != research.WindowL5 {
			values.Set("window", w.key)
		}
		if r.ComparisonLine != nil {
			values.Set("line", strconv.FormatFloat(*r.ComparisonLine, 'f', -1, 64))
		}
		href := "/research/players/" + url.PathEscape(r.AthleteID)
		if encoded := values.Encode(); encoded != "" {
			href += "?" + encoded
		}
		options = append(options, WindowOptionView{
			Key:    w.key,
			Label:  w.label,
			Active: w.key == active,
			Href:   href,
		})
	}
	return options
}

// buildHitDots turns the latest five chart bars into colored result dots.
func buildHitDots(bars []research.HitBar) []HitDotView {
	if len(bars) == 0 {
		return nil
	}
	start := max(0, len(bars)-5)
	dots := make([]HitDotView, 0, len(bars)-start)
	for _, b := range bars[start:] {
		dot := HitDotView{Class: "bg-line-strong", Label: "No line"}
		switch b.Outcome {
		case research.BarOutcomeOver:
			dot = HitDotView{Class: "bg-positive", Label: "Over"}
		case research.BarOutcomeUnder:
			dot = HitDotView{Class: "bg-danger", Label: "Under"}
		case research.BarOutcomePush:
			dot = HitDotView{Class: "bg-warning", Label: "Push"}
		}
		dots = append(dots, dot)
	}
	return dots
}

// buildRangeBullet lays the L5 range, median, season mean, and today's line on
// one shared 0-100 scale.
func buildRangeBullet(r *research.PlayerReport) *RangeBulletView {
	if r == nil || r.L5Min == nil || r.L5Max == nil {
		return nil
	}
	values := []float64{*r.L5Min, *r.L5Max}
	if r.L5Median != nil {
		values = append(values, *r.L5Median)
	}
	if r.SeasonMean != nil {
		values = append(values, *r.SeasonMean)
	}
	if r.ComparisonLine != nil {
		values = append(values, *r.ComparisonLine)
	}
	lo, hi := slices.Min(values), slices.Max(values)
	if hi <= lo {
		hi = lo + 1
	}
	pct := func(v float64) int {
		return max(0, min(100, int(math.Round((v-lo)/(hi-lo)*100))))
	}
	rb := &RangeBulletView{
		MinPct:     pct(*r.L5Min),
		MaxPct:     pct(*r.L5Max),
		RangeLabel: fmt.Sprintf("%s–%s", formatNumber(*r.L5Min), formatNumber(*r.L5Max)),
	}
	rb.SpanPct = max(1, rb.MaxPct-rb.MinPct)
	if r.L5Median != nil {
		rb.MedianPct = pct(*r.L5Median)
		rb.MedianLabel = formatNumber(*r.L5Median)
	}
	if r.SeasonMean != nil {
		rb.HasSeason = true
		rb.SeasonPct = pct(*r.SeasonMean)
		rb.SeasonLabel = fmt.Sprintf("%.1f", *r.SeasonMean)
	}
	if r.ComparisonLine != nil {
		rb.HasLine = true
		rb.LinePct = pct(*r.ComparisonLine)
		rb.LineLabel = formatNumber(*r.ComparisonLine)
	}
	return rb
}

// mapCorrelatedStatViews maps correlated research stats to presentation rows.
func mapCorrelatedStatViews(stats []research.CorrelatedStat) []CorrelatedStatView {
	if len(stats) == 0 {
		return nil
	}
	out := make([]CorrelatedStatView, 0, len(stats))
	for _, s := range stats {
		row := CorrelatedStatView{
			Key:        s.Key,
			Label:      s.Label,
			Trend:      string(s.Trend),
			TrendArrow: "→",
			TrendClass: "trend-flat",
			RecentAvg:  fmt.Sprintf("%.1f", s.RecentAvg),
			SeasonAvg:  fmt.Sprintf("%.1f", s.SeasonAvg),
			Delta:      fmt.Sprintf("%+.1f", s.Delta),
		}
		switch s.Trend {
		case research.TrendUp:
			row.TrendArrow = "↑"
			row.TrendClass = "trend-up"
		case research.TrendDown:
			row.TrendArrow = "↓"
			row.TrendClass = "trend-down"
		}
		row.Values = make([]CorrelatedValueView, len(s.Values))
		for i, v := range s.Values {
			if v.Value != nil {
				row.Values[i] = CorrelatedValueView{Display: v.Display, HasValue: true}
			}
		}
		out = append(out, row)
	}
	return out
}

func mapDefRankBadge(d *research.DefRank) *DefRankBadge {
	if d == nil || d.Rank <= 0 {
		return nil
	}
	badgeClass := "badge-void"
	switch d.Tier {
	case research.RankTierTough:
		badgeClass = "badge-lost"
	case research.RankTierSoft:
		badgeClass = "badge-won"
	}
	return &DefRankBadge{
		Rank:       d.Rank,
		Label:      d.Label,
		BadgeClass: badgeClass,
	}
}

func formatSignedNumber(val float64) string {
	if val > 0 {
		return "+" + formatNumber(val)
	}
	return formatNumber(val)
}

func (h *researchHandlers) page(r *http.Request) Page {
	page := h.deps.buildPage(r, "Slip Builder", TabResearch)
	page.Wide = true
	return page
}

func (h *researchHandlers) render(ctx context.Context, w http.ResponseWriter, data any) {
	start := time.Now()
	html, err := h.deps.Renderer.Render("research", data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Msg("render research page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(html)
}

func (h *researchHandlers) renderPartial(ctx context.Context, w http.ResponseWriter, name string, data any) {
	start := time.Now()
	html, err := h.deps.Renderer.RenderPartial(name, data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("partial", name).Msg("render partial")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(html)
}

func formatNumber(val float64) string {
	if val == math.Trunc(val) {
		return fmt.Sprintf("%.0f", val)
	}
	return fmt.Sprintf("%.1f", val)
}
