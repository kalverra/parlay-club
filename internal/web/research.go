package web

import (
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
	mux.HandleFunc("GET /build", h.build)
	mux.HandleFunc("GET /build/bet", h.researchBet)
	mux.HandleFunc("GET /build/bet/preview", h.researchBetPreview)
	mux.HandleFunc("GET /build/legs/{id}/preview", h.researchLegPreview)
	mux.HandleFunc("GET /build/games/{id}", h.researchGame)
	mux.HandleFunc("POST /build/games/{id}/props", h.researchGameProps)
	mux.HandleFunc("GET /build/players/{espnID}", h.researchPlayer)
	mux.HandleFunc("POST /build/matches", h.saveMatch)
	mux.HandleFunc("GET /bets/add-sheet", h.betAddSheet)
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
	Movement        *LineMovementView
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
	Pricing         BetPricingView
	SlipContext     *BetSlipContextView
	Player          *PlayerResearchView
	TeamContext     *TeamBetContextView
	AddTargets      []BetAddTargetView
	AddReasonText   string
	AddTargetsError bool
	BackHref        string
	ReturnURL       string
	Missing         bool
	MissingMessage  string
}

// valueReasonTermSlug maps known analyzer value-factor labels (such as
// "Hold drag") to their glossary slug so templates can attach a 1-tap term-tip.
func valueReasonTermSlug(reason string) string {
	switch strings.TrimSpace(reason) {
	case "Hold drag":
		return "hold-drag"
	case "Heavy chalk tax":
		return "chalk"
	case "Key number", "Bad hook":
		return "key-numbers"
	default:
		return ""
	}
}

// ReasonTermSlug returns the glossary slug for this bet's headline price reason.
func (v BetResearchView) ReasonTermSlug() string {
	return valueReasonTermSlug(v.Reason)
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
	From             string
	Selection        string
	Matchup          string
	Thesis           string
	Movement         *LineMovementView
	PropBar          *BetPreviewPropBarView
	PlayerChartTitle string
	PlayerChart      *BarChartView
	OppDefenseTitle  string
	OppDefenseChart  *BarChartView
	UsageTiles       []UsageTileView
	FormChart        *TeamFormChartView
	EPAMatchups      []EPAMatchupRowView
	Pricing          BetPricingView
	DetailHref       string
	AddHref          string
	Missing          bool
	MissingMessage   string
}

// LegResearchPreviewView is the live-safe inline preview rendered inside a
// live leg's "Research ▾" disclosure.
type LegResearchPreviewView struct {
	LegID          int64
	Selection      string
	Player         *PlayerResearchView
	TeamContext    *TeamBetContextView
	InjuryPills    []PreviewInjuryView
	DetailHref     string
	Missing        bool
	MissingMessage string
}

// PreviewInjuryView is one key injury pill shown in an inline preview.
type PreviewInjuryView struct {
	Name   string
	Team   string
	Status string
}

// BetPreviewPropBarView renders the one-line L5 median vs. line fallback chip
// for player props when no bar chart is available.
type BetPreviewPropBarView struct {
	Median    string
	Line      string
	HitRate   string
	Favorable bool
}

// LineContextView is one plain fact about the number behind a bet: the
// forecast, the player's injury status, the last-5 median against the line, or
// the opponent's matchup rank. These are facts, not scores.
type LineContextView struct {
	Key    string
	Label  string
	Value  string
	Detail string
	Tone   string // "", "positive", or "warning"
}

// BetPricingView compares the cached books for one selection.
type BetPricingView struct {
	From            string
	HasPrices       bool
	BestBook        string
	BestPriceChance PriceChanceView
	DevigEdge       string
	DevigNote       string
	SnapshotBooks   []BetBookView
	BookCount       int
	Books           []BetBookView
}

// BetBookView is one book's cached line and price for the bet.
type BetBookView struct {
	Book        string
	BookKey     string
	Line        string
	PriceChance PriceChanceView
	Home        bool
	Best        bool
}

// BetSlipContextView surfaces how this bet relates to the viewer's target slip
// (already picked, Red conflict or Green stack with visible legs) and any
// active Boost goal's per-leg odds floor. All cues warn and never block.
type BetSlipContextView struct {
	SlipID          int64
	SlipName        string
	OnSlip          bool
	PickedLegID     int64
	Locked          bool
	FitKind         string // "conflict" | "stack" | ""
	FitLabel        string
	FitDetail       string
	BelowBoostFloor bool
	BoostFloorLabel string
}

// BetAddTargetView is one ordered add target on the chooser or research page:
// an open slip or the viewer's own draft.
type BetAddTargetView struct {
	SlipID  int64
	Name    string
	Summary string
	PostURL string
	Action  string
	Meta    string
	IsDraft bool
}

// BetAddSheetView is the #bet-add-dialog-body partial for choosing where to
// add a bet.
type BetAddSheetView struct {
	GameID     string
	MarketType string
	Team       string
	Side       string
	PlayerID   string
	PlayerName string
	Line       string
	Odds       string
	IsAlt      bool
	Selection  string
	Matchup    string
	ReturnURL  string
	WeekID     int64
	Targets    []BetAddTargetView
	Reason     slips.AddTargetsReason
	ReasonText string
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
	EPAMatchups       []EPAMatchupRowView
	StyleMatchup      *TeamStyleMatchupView
	FormChart         *TeamFormChartView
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

// EPAMatchupRowView pairs one offense against the defense it faces.
type EPAMatchupRowView struct {
	Key     string
	Label   string
	Phase   string
	Offense EPAMatchupSideView
	Defense EPAMatchupSideView
}

// EPAMatchupSideView is one side of an EPA matchup row.
type EPAMatchupSideView struct {
	Team       string
	Rank       int
	RankText   string
	BarPct     int
	Tier       string
	BadgeClass string
	HasEPA     bool
}

// TeamStyleMatchupView holds the away and home pace, pass-rate, and pass-rush
// versus protection rows for a game market.
type TeamStyleMatchupView struct {
	PaceRows     []TeamStyleRowView
	PassRushRows []TeamStyleRowView
}

// TeamStyleRowView pairs two teams' values and ranks on one style metric.
type TeamStyleRowView struct {
	Key      string
	Label    string
	TermSlug string
	Left     TeamStyleSideView
	Right    TeamStyleSideView
}

// TeamStyleSideView is one side of a team style row.
type TeamStyleSideView struct {
	Team     string
	Label    string
	Value    string
	Rank     int
	RankText string
	BarPct   int
	HasValue bool
}

// TeamFormChartView holds the recent-form margin and total bars for a team bet.
type TeamFormChartView struct {
	DefaultMode        string
	TotalHeading       string
	Team               string
	Opponent           string
	TargetLine         string
	HasTargetLine      bool
	TargetLineValue    string
	MarginBars         []TeamFormBarView
	TotalBars          []TeamFormBarView
	MarginSummary      string
	TotalSummary       string
	OpponentATSSummary string
}

// TeamFormBarView is one settled game's margin, total, and cached-line pills.
type TeamFormBarView struct {
	Index         int
	GameID        string
	Team          string
	Opponent      string
	Label         string
	OpponentLabel string
	TeamScore     int
	OppScore      int
	Margin        int
	MarginStr     string
	MarginPct     int
	MarginOutcome string
	MarginClass   string
	Total         int
	TotalStr      string
	TotalPct      int
	TotalOutcome  string
	TotalClass    string
	HasATS        bool
	ClosingSpread string
	ATSOutcome    string
	ATSLabel      string
	ATSClass      string
	HasOU         bool
	ClosingTotal  string
	OUOutcome     string
	OULabel       string
	OUClass       string
}

// GameResearchPage is the full-page wrapper around the standalone game
// research sheet for plain anchor visits.
type GameResearchPage struct {
	Page
	View *GameResearchView
}

// PlayerResearchPage is the full-page wrapper around the standalone player
// research sheet for plain anchor visits.
type PlayerResearchPage struct {
	Page
	View *PlayerResearchView
}

// GameResearchView is the game injuries and player matching sheet.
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
	AthleteID              string
	Name                   string
	Team                   string
	Position               string
	Jersey                 string
	HeadshotURL            string
	Initials               string
	TeamLogo               string
	InjuryStatus           string
	GamesPlayed            int
	Embedded               bool
	Window                 string
	WindowOptions          []WindowOptionView
	ActiveMarket           string
	ActiveMarketName       string
	ComparisonLine         *float64
	HasLine                bool
	LineStr                string
	L5Median               string
	SeasonMean             string
	L5HitRate              string
	SeasonHitRate          string
	SeasonHitPct           int
	HitDots                []HitDotView
	BeatOwnLineTotal       int
	BeatOwnLineRate        string
	RangeBullet            *RangeBulletView
	ExpectedVsActual       *ExpectedVsActualView
	CorrelatedStats        []CorrelatedStatView
	ChartScrollable        bool
	ChartDense             bool
	ChartHideResults       bool
	ChartMinWidthPx        int
	ChartCompactMinWidthPx int
	PlayerChart            BarChartView
	OppDefenseTitle        string
	OppOverallBadge        *DefRankBadge
	OppPosBadge            *DefRankBadge
	OppDefenseChart        *BarChartView
	Matchup                *MatchupContextView
	UsageTiles             []UsageTileView
	AvailableMarkets       []MarketOptionView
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
	Summary     string
	ActualPct   int
	ExpectedPct int
	Over        bool
}

// CorrelatedStatView is one market-mapped usage trend row aligned with the
// player chart columns.
type CorrelatedStatView struct {
	Key        string
	Label      string
	TermSlug   string
	Values     []CorrelatedValueView
	Overlay    *CorrelatedOverlayView
	RecentAvg  string
	SeasonAvg  string
	Delta      string
	Trend      string
	TrendArrow string
	TrendClass string
}

// CorrelatedOverlayView holds 0-100 SVG coordinates that plot one correlated
// stat over the game-log bar centers.
type CorrelatedOverlayView struct {
	Key    string
	Points string
	Dots   []CorrelatedOverlayDotView
}

// CorrelatedOverlayDotView is one plotted value on a correlated stat overlay.
type CorrelatedOverlayDotView struct {
	X       int
	Y       int
	Display string
}

// CorrelatedValueView is one aligned game value in a correlated stat row.
type CorrelatedValueView struct {
	Display  string
	HasValue bool
}

// BarChartView holds a shared Last-5 bar chart with an optional dotted O/U line.
type BarChartView struct {
	HasLine     bool
	LineStr     string
	LinePct     int
	HasOwnLines bool
	HasDefRanks bool
	HasWeather  bool
	Bars        []HitBarView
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
	Label           string
	Value           string
	TermSlug        string
	SparklinePoints string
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
	WeatherShort  string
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

// researchBet renders the full bet research page for one selection from
// cached SQLite data and never syncs.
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
			view.Player = mapPlayerResearchView(report, false)
			u := url.Values{}
			u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
			u.Set("market", leg.MarketType)
			if leg.Line != nil {
				u.Set("line", fmt.Sprintf("%g", *leg.Line))
			}
			view.DetailHref = "/build/players/" + url.PathEscape(*leg.PlayerID) + "?" + u.Encode()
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
			research.TeamContextOptions{IncludeFormChart: true},
		)
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil && tc != nil {
			view.TeamContext = mapTeamBetContextView(tc)
			view.InjuryPills = mapPreviewInjuryPills(tc)
			u := url.Values{}
			u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
			view.DetailHref = "/build/games/" + url.PathEscape(*leg.GameID) + "?" + u.Encode()
			return view
		}
	}

	view.Missing = true
	view.MissingMessage = "No research available yet."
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
		Selection:        selection,
		WantLine:         wantLine,
		HomeBook:         homeBook,
		IncludeFormChart: true,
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
		from = "/build"
	}
	var slipID int64
	if parsed, err := strconv.ParseInt(strings.TrimSpace(query.Get("slip_id")), 10, 64); err == nil && parsed > 0 {
		slipID = parsed
	}

	bet := report.Bet
	story := mapBetLineStory(report.Story)
	propBar := mapBetPreviewPropBarView(report.PropBar)
	playerChartTitle, playerChart := mapPreviewPlayerChart(report.Player)
	oppDefenseTitle, oppDefenseChart := mapPreviewOppDefenseChart(report.Player)
	var usageTiles []UsageTileView
	if oppDefenseChart == nil {
		usageTiles = mapPreviewUsageTiles(report.Player)
	}
	formChart := mapPreviewTeamFormChart(report.TeamContext)
	epaMatchups := mapPreviewEPAMatchups(report.TeamContext)
	sel := betRowSelection(bet)
	pricing := mapBetPricingView(report.Pricing)
	pricing.From = from
	movement := marketMovementView(bet)
	if movement != nil {
		movement.From = from
	}
	return BetPreviewView{
		From:             from,
		Selection:        bet.Text,
		Matchup:          report.Game.AwayTeam + " @ " + report.Game.HomeTeam,
		Thesis:           story.Thesis,
		Movement:         movement,
		PropBar:          propBar,
		PlayerChartTitle: playerChartTitle,
		PlayerChart:      playerChart,
		OppDefenseTitle:  oppDefenseTitle,
		OppDefenseChart:  oppDefenseChart,
		UsageTiles:       usageTiles,
		FormChart:        formChart,
		EPAMatchups:      epaMatchups,
		Pricing:          pricing,
		DetailHref:       betResearchHrefWithLine(sel, from, slipID, bet.Line, bet.IsAlt),
		AddHref:          betAddSheetHref(sel, researchLineText(bet.Line), bet.Odds, from, bet.IsAlt),
	}
}

// buildBetResearch loads and shapes one bet. A selection that is not on the
// cached slate comes back with Missing set.
func (h *researchHandlers) buildBetResearch(ctx context.Context, r *http.Request) BetResearchView {
	query := r.URL.Query()
	selection := selectionFromQuery(query)
	boostGoal, boostVals := researchBoostParams(query)
	returnURL := researchReturnURL(r.URL.RequestURI(), query, boostVals)
	view := BetResearchView{
		GameID:         selection.GameID,
		MarketType:     selection.MarketType,
		MarketLabel:    researchMarketLabel(selection.MarketType),
		Side:           selection.Side,
		Team:           selection.Team,
		PlayerID:       selection.PlayerID,
		PlayerName:     selection.PlayerName,
		BackHref:       safeReturnPath(query.Get("from")),
		ReturnURL:      returnURL,
		Missing:        true,
		MissingMessage: "We couldn't match that bet to this week's lines.",
	}
	if view.BackHref == "" {
		view.BackHref = "/build"
	}

	wantLine := lineFromQuery(query)
	homeBook := h.researchViewer(ctx)
	dbStart := time.Now()
	report := h.researchService().LoadBet(ctx, research.BetRequest{
		Selection:           selection,
		WantLine:            wantLine,
		Window:              strings.TrimSpace(query.Get("window")),
		HomeBook:            homeBook,
		IncludeFormChart:    true,
		IncludeStyleMatchup: true,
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
	if view.SplitLine != nil {
		view.SplitLine.From = view.ReturnURL
	}
	if movement := marketMovementView(bet); movement != nil {
		movement.From = view.ReturnURL
		view.Movement = movement
	}
	view.Review = legReviewView(report.Report, view.ReturnURL)
	view.Reason = board.ValueReason(report.Report.Value)
	switch bet.Team {
	case game.AwayTeam:
		view.TeamLogo = view.AwayLogo
	case game.HomeTeam:
		view.TeamLogo = view.HomeLogo
	}
	view.Pricing = mapBetPricingView(report.Pricing)
	view.Pricing.From = view.ReturnURL
	if report.Player != nil {
		view.Player = mapPlayerResearchView(report.Player, true)
	}
	view.TeamContext = mapTeamBetContextView(report.TeamContext)

	var requestedSlipID int64
	if parsed, err := strconv.ParseInt(strings.TrimSpace(query.Get("slip_id")), 10, 64); err == nil && parsed > 0 {
		requestedSlipID = parsed
	}
	now := h.deps.now()
	targetsRow := report.Bet
	targetsRow.Report.Hit = report.Report.Hit
	var loadedTargets []slips.AddTarget
	if h.deps.Store != nil && h.deps.UserFrom != nil && h.deps.GroupFrom != nil {
		if user, ok := h.deps.UserFrom(ctx); ok {
			if group, ok := h.deps.GroupFrom(ctx); ok {
				dbStart := time.Now()
				targets, err := slips.LoadAddTargets(ctx, h.deps.Store, slips.AddTargetsRequest{
					ViewerID:        user.ID,
					GroupID:         group.ID,
					Game:            game,
					RequestedSlipID: requestedSlipID,
					Now:             now,
					Leg:             addTargetsLegForRow(targetsRow),
				})
				AddDBTiming(ctx, time.Since(dbStart))
				if err != nil {
					h.deps.Logger.Error().Err(err).Str("game_id", game.ID).Msg("load add targets for bet research")
					view.AddTargetsError = true
				} else {
					loadedTargets = targets.Targets
					view.AddTargets = betAddTargetViews(targets.Targets)
					view.AddReasonText = betAddReasonText(targets.Reason)
				}
				view.SlipContext = h.buildBetSlipContext(
					ctx, user, group, game, bet, requestedSlipID, loadedTargets, boostGoal, now,
				)
				return view
			}
		}
	}
	view.SlipContext = buildBetBoostContext(nil, game, bet, boostGoal)
	return view
}

// researchCandidateLegID identifies the unpicked candidate leg when running the
// construction linter against existing visible slip legs.
const researchCandidateLegID int64 = -1

// researchBoostParams collects active boost goal params from the request query
// first, falling back to any boost params nested in return or from URLs when no
// boost book is present on the top-level query.
func researchBoostParams(query url.Values) (board.BoostGoal, url.Values) {
	merged := searchBoostValues(query)
	if merged.Get("bb") == "" {
		for _, key := range []string{"return", "from"} {
			nested := safeReturnPath(query.Get(key))
			if nested == "" {
				continue
			}
			parsed, err := url.Parse(nested)
			if err != nil {
				continue
			}
			nestedBoost := searchBoostValues(parsed.Query())
			if nestedBoost.Get("bb") == "" {
				continue
			}
			merged = nestedBoost
			break
		}
	}
	var state pickState
	for _, f := range pickFields {
		if !isBoostField(f.field) {
			continue
		}
		f.set(&state, merged.Get(f.param))
	}
	return state.Boost, merged
}

// researchReturnURL keeps boost query params on /build/bet return URLs so
// post-add redirects and downstream links preserve the active Boost goal.
func researchReturnURL(rawURI string, query, boostVals url.Values) string {
	if len(boostVals) == 0 {
		return rawURI
	}
	pairs := make([]string, 0, len(pickFields)*2)
	for _, f := range pickFields {
		if !isBoostField(f.field) {
			continue
		}
		if query.Get(f.param) != "" {
			continue
		}
		if val := boostVals.Get(f.param); val != "" {
			pairs = append(pairs, f.param, val)
		}
	}
	if len(pairs) == 0 {
		return rawURI
	}
	return appendOrderedQuery(rawURI, pairs...)
}

func (h *researchHandlers) buildBetSlipContext(
	ctx context.Context,
	user db.User,
	group db.Group,
	game db.Game,
	bet board.Row,
	requestedSlipID int64,
	targets []slips.AddTarget,
	boostGoal board.BoostGoal,
	now time.Time,
) *BetSlipContextView {
	var sc BetSlipContextView
	targetSlip, hasSlip := h.resolveBetContextSlip(ctx, user, group, requestedSlipID, targets)
	if hasSlip {
		dbStart := time.Now()
		slipView, err := slips.LoadView(ctx, h.deps.Store, targetSlip, user.ID, now)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.deps.Logger.Warn().Err(err).Int64("slip_id", targetSlip.ID).Msg("load slip context for bet research")
		} else {
			sc.SlipID = targetSlip.ID
			if targetSlip.Status == db.SlipDraft {
				sc.SlipName = "Draft"
			} else {
				sc.SlipName = targetSlip.Name
			}
			sc.Locked = (targetSlip.Status != db.SlipOpen && targetSlip.Status != db.SlipDraft) ||
				!now.Before(game.Kickoff) ||
				slipView.Next.Step != slips.StepPick

			candidateSel := betRowSelection(bet)
			for _, leg := range slipView.Mine {
				if db.SameSelection(candidateSel, db.LegSelection(leg)) {
					sc.OnSlip = true
					sc.PickedLegID = leg.ID
					break
				}
			}

			if !sc.OnSlip && targetSlip.WeekID == game.WeekID {
				existing := slipView.Visible
				if targetSlip.Mode.IsVersus() {
					existing = slipView.Mine
				}
				if len(existing) > 0 {
					h.fillBetFitContext(ctx, targetSlip, game, bet, user.ID, slipView.Games, existing, now, &sc)
				}
			}
		}
	}
	return buildBetBoostContext(&sc, game, bet, boostGoal)
}

func (h *researchHandlers) resolveBetContextSlip(
	ctx context.Context,
	user db.User,
	group db.Group,
	requestedSlipID int64,
	targets []slips.AddTarget,
) (db.Slip, bool) {
	if h.deps.Store == nil {
		return db.Slip{}, false
	}
	if requestedSlipID > 0 {
		dbStart := time.Now()
		slip, err := h.deps.Store.SlipByID(ctx, requestedSlipID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil && slip.GroupID == group.ID {
			if slip.Status != db.SlipDraft || slip.Name == db.DraftSlipName(user.ID) {
				dbStart = time.Now()
				member, mErr := h.deps.Store.IsMember(ctx, slip.GroupID, user.ID)
				AddDBTiming(ctx, time.Since(dbStart))
				if mErr == nil && member {
					return slip, true
				}
			}
		}
	}
	for _, target := range targets {
		if target.SlipID <= 0 {
			continue
		}
		dbStart := time.Now()
		slip, err := h.deps.Store.SlipByID(ctx, target.SlipID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err == nil {
			return slip, true
		}
	}
	return db.Slip{}, false
}

func (h *researchHandlers) fillBetFitContext(
	ctx context.Context,
	targetSlip db.Slip,
	game db.Game,
	bet board.Row,
	userID int64,
	slipGames []db.Game,
	existing []db.Leg,
	now time.Time,
	sc *BetSlipContextView,
) {
	games := slices.Clone(slipGames)
	hasGame := false
	for _, g := range games {
		if g.ID == game.ID {
			hasGame = true
			break
		}
	}
	if !hasGame {
		games = append(games, game)
	}
	gameID := game.ID
	candidate := db.Leg{
		ID:         researchCandidateLegID,
		SlipID:     targetSlip.ID,
		UserID:     userID,
		GameID:     &gameID,
		MarketType: bet.Market,
		Team:       db.OptionalString(bet.Team),
		PlayerName: db.OptionalString(bet.PlayerName),
		PlayerID:   db.OptionalString(bet.PlayerID),
		Side:       db.OptionalString(bet.Side),
		Line:       bet.Line,
		Odds:       bet.Odds,
		IsAlt:      bet.IsAlt,
		Selection:  bet.Text,
	}
	legs := make([]db.Leg, 0, len(existing)+1)
	legs = append(legs, existing...)
	legs = append(legs, candidate)

	dbStart := time.Now()
	reviewed := analyzer.ReviewSlipFromStore(ctx, h.deps.Store, now, targetSlip.WeekID, games, legs, nil)
	AddDBTiming(ctx, time.Since(dbStart))

	var bestStack *analyzer.LintFinding
	for i := range reviewed.Review.Lints {
		lint := &reviewed.Review.Lints[i]
		if !slices.Contains(lint.LegIDs, researchCandidateLegID) {
			continue
		}
		if lint.Severity == analyzer.LintRed {
			sc.FitKind = "conflict"
			sc.FitLabel = lint.Short
			if sc.FitLabel == "" {
				sc.FitLabel = lint.Title
			}
			sc.FitDetail = lint.Detail
			return
		}
		if lint.Severity == analyzer.LintGreen && bestStack == nil {
			bestStack = lint
		}
	}
	if bestStack != nil {
		sc.FitKind = "stack"
		sc.FitLabel = bestStack.Short
		if sc.FitLabel == "" {
			sc.FitLabel = bestStack.Title
		}
		sc.FitDetail = bestStack.Detail
	}
}

func buildBetBoostContext(
	sc *BetSlipContextView,
	game db.Game,
	bet board.Row,
	boostGoal board.BoostGoal,
) *BetSlipContextView {
	if sc == nil {
		sc = &BetSlipContextView{}
	}
	if boostGoal.Active() && boostGoal.MinLegOdd != 0 {
		var dkOdds, fdOdds int
		if bet.DK != nil {
			dkOdds = bet.DK.Odds
		}
		if bet.FD != nil {
			fdOdds = bet.FD.Odds
		}
		status := board.EvaluateBoostGoal(boostGoal, []board.BoostLeg{{
			GameID: game.ID,
			Label:  bet.Text,
			Odds:   bet.Odds,
			DKOdds: dkOdds,
			FDOdds: fdOdds,
		}})
		if !status.MinLegOddPassed {
			sc.BelowBoostFloor = true
			sc.BoostFloorLabel = fmt.Sprintf("Below %s boost leg floor", formatBoostAmericanInput(boostGoal.MinLegOdd))
		}
	}
	if !sc.OnSlip && sc.FitKind == "" && !sc.BelowBoostFloor {
		return nil
	}
	return sc
}

// renderBet writes the per-bet research page, answering 404 when the selection
// is not on the cached slate.
func (h *researchHandlers) renderBet(ctx context.Context, w http.ResponseWriter, page BetResearchPage) {
	if page.View.AddTargetsError {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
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
	bestImplied := analyzer.HitChanceFromPrice(p.BestOdds)
	view := BetPricingView{
		HasPrices:       true,
		BestBook:        p.BestBook,
		BestPriceChance: newPriceChanceView(p.BestOdds, bestImplied),
		DevigEdge:       p.DevigEdge,
		DevigNote:       p.DevigNote,
		BookCount:       p.BookCount,
		Books:           make([]BetBookView, 0, len(p.Books)),
		SnapshotBooks:   make([]BetBookView, 0, len(p.SnapshotBooks)),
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
		BookKey:     db.NormalizeBook(b.Book),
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
			Key:    string(d.Key),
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

const previewUsageTileMax = 3

func mapBetPreviewPropBarView(b *research.PropBar) *BetPreviewPropBarView {
	if b == nil {
		return nil
	}
	return &BetPreviewPropBarView{
		Median:    formatNumber(b.Median),
		Line:      formatNumber(b.Line),
		HitRate:   b.HitRate,
		Favorable: b.Favorable,
	}
}

// mapPreviewPlayerChart maps a player's L5 game-log bars for an inline
// preview, returning nil when there are no bars to draw.
func mapPreviewPlayerChart(p *research.PlayerReport) (string, *BarChartView) {
	if p == nil || len(p.PlayerChart.Bars) == 0 {
		return "", nil
	}
	chart := mapBarChartView(p.PlayerChart)
	title := "Last 5"
	if name := strings.TrimSpace(p.ActiveMarketName); name != "" {
		title = "Last 5 · " + name
	}
	return title, &chart
}

// mapPreviewOppDefenseChart maps the opposing defense's recent position-allowed
// bars as the second visual for player prop previews.
func mapPreviewOppDefenseChart(p *research.PlayerReport) (string, *BarChartView) {
	if p == nil || p.OppDefenseChart == nil || len(p.OppDefenseChart.Bars) == 0 {
		return "", nil
	}
	chart := mapBarChartView(*p.OppDefenseChart)
	title := strings.TrimSpace(p.OppDefenseTitle)
	if title == "" {
		title = "Opponent defense allowed"
	}
	return title, &chart
}

// mapPreviewUsageTiles maps up to 3 compact sparkline usage tiles when a player
// prop preview has no opposing-defense bar chart.
func mapPreviewUsageTiles(p *research.PlayerReport) []UsageTileView {
	if p == nil || len(p.UsageTiles) == 0 {
		return nil
	}
	limit := min(len(p.UsageTiles), previewUsageTileMax)
	tiles := make([]UsageTileView, 0, limit)
	for _, tile := range p.UsageTiles[:limit] {
		tiles = append(tiles, UsageTileView{
			Label:           tile.Label,
			Value:           tile.Value,
			SparklinePoints: sparklinePoints(tile.Sparkline),
		})
	}
	return tiles
}

// mapPreviewTeamFormChart maps the recent-form bars shown in an inline team
// preview.
func mapPreviewTeamFormChart(tc *research.TeamBetContext) *TeamFormChartView {
	if tc == nil || tc.FormChart == nil {
		return nil
	}
	return mapTeamFormChartView(tc.FormChart)
}

// mapPreviewEPAMatchups maps the head-to-head EPA pairs shown in an inline
// team preview.
func mapPreviewEPAMatchups(tc *research.TeamBetContext) []EPAMatchupRowView {
	if tc == nil {
		return nil
	}
	return mapEPAMatchupViews(tc.EPAMatchups)
}

// mapPreviewInjuryPills flattens a team bet's first two key injuries into
// compact pills, matching the injury-report tile it replaces in previews.
func mapPreviewInjuryPills(tc *research.TeamBetContext) []PreviewInjuryView {
	if tc == nil || len(tc.Injuries) == 0 {
		return nil
	}
	pills := make([]PreviewInjuryView, 0, 2)
	for _, group := range tc.Injuries {
		for _, inj := range group.Injuries {
			if inj.FullName == "" || inj.Status == "" {
				continue
			}
			pills = append(pills, PreviewInjuryView{
				Name:   inj.FullName,
				Team:   group.Abbreviation,
				Status: inj.Status,
			})
			if len(pills) == 2 {
				return pills
			}
		}
	}
	if len(pills) == 0 {
		return nil
	}
	return pills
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
		EPAMatchups:     mapEPAMatchupViews(tc.EPAMatchups),
		StyleMatchup:    mapTeamStyleMatchupView(tc.StyleMatchup),
		FormChart:       mapTeamFormChartView(tc.FormChart),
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

func mapEPAMatchupViews(rows []research.EPAMatchupRow) []EPAMatchupRowView {
	if len(rows) == 0 {
		return nil
	}
	out := make([]EPAMatchupRowView, 0, len(rows))
	for _, row := range rows {
		out = append(out, EPAMatchupRowView{
			Key:     row.Key,
			Label:   row.Label,
			Phase:   row.Phase,
			Offense: mapEPAMatchupSideView(row.Offense),
			Defense: mapEPAMatchupSideView(row.Defense),
		})
	}
	return out
}

func mapEPAMatchupSideView(side research.EPAMatchupSide) EPAMatchupSideView {
	rankText := side.RankLabel
	if rankText == "" {
		rankText = "—"
	}
	return EPAMatchupSideView{
		Team:       side.Team,
		Rank:       side.Rank,
		RankText:   rankText,
		BarPct:     side.BarPct,
		Tier:       string(side.Tier),
		BadgeClass: epaTierBadgeClass(side.Tier),
		HasEPA:     side.HasEPA,
	}
}

func epaTierBadgeClass(tier research.RankTier) string {
	switch tier {
	case research.RankTierTough:
		return "badge-lost"
	case research.RankTierSoft:
		return "badge-won"
	default:
		return "badge-void"
	}
}

func mapTeamStyleMatchupView(matchup *research.TeamStyleMatchup) *TeamStyleMatchupView {
	if matchup == nil {
		return nil
	}
	view := &TeamStyleMatchupView{
		PaceRows:     mapTeamStyleRows(matchup.PaceRows),
		PassRushRows: mapTeamStyleRows(matchup.PassRushRows),
	}
	if len(view.PaceRows) == 0 && len(view.PassRushRows) == 0 {
		return nil
	}
	return view
}

func mapTeamStyleRows(rows []research.TeamStyleRow) []TeamStyleRowView {
	if len(rows) == 0 {
		return nil
	}
	out := make([]TeamStyleRowView, 0, len(rows))
	for _, row := range rows {
		out = append(out, TeamStyleRowView{
			Key:      row.Key,
			Label:    row.Label,
			TermSlug: row.TermSlug,
			Left:     mapTeamStyleSideView(row.Left),
			Right:    mapTeamStyleSideView(row.Right),
		})
	}
	return out
}

func mapTeamStyleSideView(side research.TeamStyleSide) TeamStyleSideView {
	rankText := side.RankLabel
	if rankText == "" {
		rankText = "—"
	}
	return TeamStyleSideView{
		Team:     side.Team,
		Label:    side.Label,
		Value:    side.ValueLabel,
		Rank:     side.Rank,
		RankText: rankText,
		BarPct:   side.BarPct,
		HasValue: side.HasValue,
	}
}

func mapTeamFormChartView(chart *research.TeamFormChart) *TeamFormChartView {
	if chart == nil {
		return nil
	}
	view := &TeamFormChartView{
		DefaultMode:        chart.DefaultMode,
		TotalHeading:       chart.TotalHeading,
		Team:               chart.Team,
		Opponent:           chart.Opponent,
		TargetLine:         chart.TargetLine,
		HasTargetLine:      chart.HasTargetLine,
		MarginBars:         mapTeamFormBars(chart.MarginBars),
		TotalBars:          mapTeamFormBars(chart.TotalBars),
		MarginSummary:      chart.MarginSummary,
		TotalSummary:       chart.TotalSummary,
		OpponentATSSummary: chart.OpponentATSSummary,
	}
	if chart.TargetLineValue != nil {
		view.TargetLineValue = formatNumber(*chart.TargetLineValue)
	}
	return view
}

func mapTeamFormBars(bars []research.TeamFormBar) []TeamFormBarView {
	if len(bars) == 0 {
		return nil
	}
	out := make([]TeamFormBarView, 0, len(bars))
	for _, bar := range bars {
		marginClass := teamFormOutcomeClass(bar.MarginOutcome)
		totalClass := teamFormOutcomeClass(bar.TotalOutcome)
		atsClass := teamFormOutcomeClass(bar.ATSOutcome)
		ouClass := teamFormOutcomeClass(bar.OUOutcome)
		view := TeamFormBarView{
			Index:         bar.Index,
			GameID:        bar.GameID,
			Team:          bar.Team,
			Opponent:      bar.Opponent,
			Label:         bar.Label,
			OpponentLabel: bar.OpponentLabel,
			TeamScore:     bar.TeamScore,
			OppScore:      bar.OppScore,
			Margin:        bar.Margin,
			MarginStr:     formatSignedNumber(float64(bar.Margin)),
			MarginPct:     bar.MarginPct,
			MarginOutcome: string(bar.MarginOutcome),
			MarginClass:   marginClass,
			Total:         bar.Total,
			TotalStr:      formatNumber(float64(bar.Total)),
			TotalPct:      bar.TotalPct,
			TotalOutcome:  string(bar.TotalOutcome),
			TotalClass:    totalClass,
			HasATS:        bar.ClosingSpread != nil,
			ATSOutcome:    string(bar.ATSOutcome),
			ATSLabel:      bar.ATSLabel,
			ATSClass:      atsClass,
			HasOU:         bar.ClosingTotal != nil,
			OUOutcome:     string(bar.OUOutcome),
			OULabel:       bar.OULabel,
			OUClass:       ouClass,
		}
		if bar.ClosingSpread != nil {
			view.ClosingSpread = formatSignedNumber(*bar.ClosingSpread)
		}
		if bar.ClosingTotal != nil {
			view.ClosingTotal = formatNumber(*bar.ClosingTotal)
		}
		out = append(out, view)
	}
	return out
}

func teamFormOutcomeClass(outcome research.BarOutcome) string {
	switch outcome {
	case research.BarOutcomeOver:
		return "bar-hit"
	case research.BarOutcomeUnder:
		return "bar-miss"
	case research.BarOutcomePush:
		return "bar-push"
	default:
		return "bar-neutral"
	}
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
		returnURL = "/build"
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
	}
	if h.deps.UserFrom != nil && h.deps.GroupFrom != nil {
		if user, ok := h.deps.UserFrom(ctx); ok {
			if group, ok := h.deps.GroupFrom(ctx); ok {
				targetsLeg, err := h.addTargetsLegForQuery(
					ctx,
					game,
					market,
					side,
					team,
					playerID,
					playerName,
					lineVal,
					intFromString(oddsStr),
					isAlt,
				)
				if err != nil {
					h.deps.Logger.Error().Err(err).Str("game_id", gameID).Msg("load odds for bet add sheet targets")
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					return
				}
				dbStart := time.Now()
				targets, err := slips.LoadAddTargets(ctx, h.deps.Store, slips.AddTargetsRequest{
					ViewerID: user.ID,
					GroupID:  group.ID,
					Game:     game,
					Now:      now,
					Leg:      targetsLeg,
				})
				AddDBTiming(ctx, time.Since(dbStart))
				if err != nil {
					h.deps.Logger.Error().Err(err).Str("game_id", gameID).Msg("load add targets for bet add sheet")
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					return
				}
				view.Targets = betAddTargetViews(targets.Targets)
				view.Reason = targets.Reason
			}
		}
	}
	view.ReasonText = betAddReasonText(view.Reason)
	h.renderPartial(ctx, w, "bet-add-sheet", view)
}

// betAddTargetViews maps ordered add targets to their chooser and research
// page rows.
func betAddTargetViews(targets []slips.AddTarget) []BetAddTargetView {
	views := make([]BetAddTargetView, 0, len(targets))
	for _, target := range targets {
		view := BetAddTargetView{
			SlipID:  target.SlipID,
			Name:    target.Name,
			Summary: target.Summary,
			PostURL: target.PostURL,
			IsDraft: target.Kind == slips.AddTargetDraft,
		}
		if target.Kind == slips.AddTargetDraft {
			view.Meta = "Draft"
			if target.SlipID == 0 {
				view.Action = "Start a draft"
			} else {
				view.Action = fmt.Sprintf("Add to draft (%s)", target.Summary)
			}
		} else {
			view.Action = target.Name
			view.Meta = target.Summary
		}
		views = append(views, view)
	}
	return views
}

// addTargetsLegForRow carries a board row's Hit chance into the add-target
// reader so it can skip per-leg Versus slips whose rules reject the leg.
func addTargetsLegForRow(row board.Row) *slips.AddTargetsLeg {
	pct, ok := board.RowHitPct(row)
	return &slips.AddTargetsLeg{HitPct: pct, HasHitPct: ok}
}

// addTargetsLegForQuery resolves the chooser query's selection into the same
// Hit chance shape from cached odds.
func (h *researchHandlers) addTargetsLegForQuery(
	ctx context.Context,
	game db.Game,
	market, side, team, playerID, playerName string,
	line *float64,
	odds int,
	isAlt bool,
) (*slips.AddTargetsLeg, error) {
	dbStart := time.Now()
	oddsRows, err := h.deps.Store.OddsForGame(ctx, game.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	leg := db.Leg{
		GameID:     &game.ID,
		MarketType: market,
		Team:       db.OptionalString(team),
		PlayerName: db.OptionalString(playerName),
		PlayerID:   db.OptionalString(playerID),
		Side:       db.OptionalString(side),
		Line:       line,
		Odds:       odds,
		IsAlt:      isAlt,
	}
	pct, ok := slips.ResolvePickHitPct(leg, analyzer.NewFairProbResolver(oddsRows))
	return &slips.AddTargetsLeg{HitPct: pct, HasHitPct: ok}, nil
}

// betAddReasonText names why the chooser or research page has no target in
// plain language.
func betAddReasonText(reason slips.AddTargetsReason) string {
	switch reason {
	case slips.AddTargetsReasonKickedOff:
		return "This game has kicked off, so its lines are closed."
	case slips.AddTargetsReasonDraftFull:
		return fmt.Sprintf("Your draft already has %d picks.", slips.MaxDraftLegs)
	default:
		return "No open slips in your pick step have room for this game."
	}
}

// researchGameProps loads props for one targeted game on an explicit tap and
// returns the refreshed game research partial.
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

// researchGame serves the game research sheet: the fragment for HTMX swaps,
// or a full page with a back link for plain anchor visits.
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

	if r.Header.Get("Hx-Request") == "" {
		page := h.researchSheetPage(r, "Game research")
		h.renderResearchSheet(r.Context(), w, "research-game-page", GameResearchPage{Page: page, View: view})
		return
	}
	h.renderPartial(r.Context(), w, "research-game", view)
}

// researchPlayer serves the player research sheet: the fragment for HTMX
// swaps, or a full page with a back link for plain anchor visits.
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
	embedded := r.Header.Get("Hx-Request") != "" && parseBoolFormValue(r.URL.Query().Get("embedded"))

	view, err := h.loadPlayerResearch(r.Context(), espnID, legIDStr, market, lineStr, window, embedded)
	if errors.Is(err, db.ErrPlayerNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("athlete_id", espnID).Msg("load player research")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	if r.Header.Get("Hx-Request") == "" {
		page := h.researchSheetPage(r, "Player research")
		h.renderResearchSheet(r.Context(), w, "research-player-page", PlayerResearchPage{Page: page, View: view})
		return
	}
	h.renderPartial(r.Context(), w, "research-player", view)
}

// researchSheetPage builds the page shell for a standalone research sheet,
// keeping the Build tab active and pointing the back arrow at the return path
// or /build.
func (h *researchHandlers) researchSheetPage(r *http.Request, title string) Page {
	page := h.page(r)
	page.Title = title
	page.Back = backOrDefault(r.URL.Query().Get("from"), "/build")
	if h.deps.Store != nil {
		dbStart := time.Now()
		week, err := h.deps.Store.LatestWeek(r.Context())
		AddDBTiming(r.Context(), time.Since(dbStart))
		if err == nil {
			page.WeekLabel = weekLabel(week)
		}
	}
	return page
}

// renderResearchSheet writes one full research sheet page.
func (h *researchHandlers) renderResearchSheet(ctx context.Context, w http.ResponseWriter, name string, data any) {
	start := time.Now()
	html, err := h.deps.Renderer.Render(name, data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("page", name).Msg("render research sheet")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(html)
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
	return betSelectionHrefWithLine("/build/bet", sel, from, slipID, line, isAlt)
}

// betPreviewHrefWithLine builds the HTMX lazy-load URL for a bet's inline
// preview, attaching exact line when isAlt is true.
func betPreviewHrefWithLine(sel db.SelectionKey, from string, slipID int64, line *float64, isAlt bool) string {
	return betSelectionHrefWithLine("/build/bet/preview", sel, from, slipID, line, isAlt)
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

// saveMatch saves a manual player match fix and returns the refreshed game
// research partial for HTMX.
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

	http.Redirect(w, r, "/build", http.StatusSeeOther)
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
	embedded bool,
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
	return mapPlayerResearchView(report, embedded), nil
}

func mapPlayerResearchView(r *research.PlayerReport, embedded bool) *PlayerResearchView {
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
		Embedded:         embedded,
		Window:           research.NormalizeWindow(r.Window),
		WindowOptions:    buildPlayerWindowOptions(r, embedded),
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
	view.HitDots = buildHitDots(r.PlayerChart.Bars)
	view.BeatOwnLineTotal = r.OwnLineTotal
	if r.OwnLineTotal > 0 {
		view.BeatOwnLineRate = fmt.Sprintf("%d/%d", r.OwnLineHits, r.OwnLineTotal)
	}
	view.RangeBullet = buildRangeBullet(r)
	if eva := r.ExpectedVsActual; eva != nil {
		view.ExpectedVsActual = &ExpectedVsActualView{
			Summary:     eva.Summary,
			ActualPct:   max(0, min(100, eva.ActualPct)),
			ExpectedPct: max(0, min(100, eva.ExpectedPct)),
			Over:        eva.Delta > 0,
		}
	}
	view.CorrelatedStats = mapCorrelatedStatViews(r.CorrelatedStats)
	if n := len(r.PlayerChart.Bars); n > 5 {
		view.ChartScrollable = true
		view.ChartDense = true
		view.ChartHideResults = n > 10
		view.ChartMinWidthPx = 96 + n*72
		view.ChartCompactMinWidthPx = 84 + n*30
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
			tiles[i] = UsageTileView{
				Label:           t.Label,
				Value:           t.Value,
				TermSlug:        t.TermSlug,
				SparklinePoints: sparklinePoints(t.Sparkline),
			}
		}
		view.UsageTiles = tiles
	}

	if len(r.AvailableMarkets) > 0 {
		opts := make([]MarketOptionView, len(r.AvailableMarkets))
		for i, m := range r.AvailableMarkets {
			values := url.Values{}
			values.Set("market", m.Market)
			if embedded {
				values.Set("embedded", "1")
			}
			if r.Window != "" && r.Window != research.WindowL5 {
				values.Set("window", r.Window)
			}
			opts[i] = MarketOptionView{
				Market: m.Market,
				Label:  m.Label,
				Active: m.Active,
				Href: "/build/players/" + url.PathEscape(r.AthleteID) +
					"?" + values.Encode(),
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
			out.HasDefRanks = true
		}
		if b.PosDef != nil {
			bar.PosDef = mapDefRankBadge(b.PosDef)
			out.HasDefRanks = true
		}
		if b.Weather != "" {
			out.HasWeather = true
			bar.WeatherShort = compactChartWeather(b.Weather)
		}
		if b.Line != nil {
			bar.LineStr = "Line " + formatNumber(*b.Line)
			bar.LineValue = formatNumber(*b.Line)
			bar.LinePct = b.LinePct
			bar.HasOwnLine = true
			out.HasOwnLines = true
		}
		if b.BeatOwnLine != nil {
			bar.BeatOwnLine = *b.BeatOwnLine
		}
		out.Bars[i] = bar
	}
	return out
}

func compactChartWeather(weather string) string {
	if weather == "Indoor" {
		return "Dome"
	}
	if i := strings.Index(weather, " · "); i > 0 {
		return weather[:i]
	}
	return weather
}

// buildPlayerWindowOptions builds the L5/L10/Season toggle links while
// preserving the active market, comparison line, and embedded state.
func buildPlayerWindowOptions(r *research.PlayerReport, embedded bool) []WindowOptionView {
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
		if embedded {
			values.Set("embedded", "1")
		}
		if r.ComparisonLine != nil {
			values.Set("line", strconv.FormatFloat(*r.ComparisonLine, 'f', -1, 64))
		}
		href := "/build/players/" + url.PathEscape(r.AthleteID)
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
	minPct := pct(*r.L5Min)
	maxPct := pct(*r.L5Max)
	rb := &RangeBulletView{
		MinPct:     minPct,
		SpanPct:    max(1, maxPct-minPct),
		RangeLabel: fmt.Sprintf("%s–%s", formatNumber(*r.L5Min), formatNumber(*r.L5Max)),
	}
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
			TermSlug:   correlatedStatTermSlug(s.Key),
			Trend:      string(s.Trend),
			TrendArrow: "→",
			TrendClass: "trend-flat",
			RecentAvg:  s.RecentAvgDisplay,
			SeasonAvg:  s.SeasonAvgDisplay,
			Delta:      s.DeltaDisplay,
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
		row.Overlay = mapCorrelatedOverlayView(s)
		out = append(out, row)
	}
	return out
}

func correlatedStatTermSlug(key string) string {
	switch key {
	case "snap_pct":
		return "snap-share"
	case "target_share":
		return "target-share"
	case "carry_share":
		return "carry-share"
	case "cpoe":
		return "cpoe"
	case "total_epa":
		return "epa"
	case "rz_opps":
		return "rz-opps"
	case "air_yards":
		return "air-yards"
	case "yac":
		return "yac"
	case "explosive_plays":
		return "explosive-plays"
	case "def_snap_pct":
		return "def-snap-share"
	default:
		return ""
	}
}

const (
	sparklineWidth  = 48.0
	sparklineHeight = 16.0
)

// sparklinePoints normalizes a short numeric series into SVG polyline points
// for a 48x16 viewBox. Short or flat series return "" so no flat line draws.
func sparklinePoints(values []float64) string {
	if len(values) < 2 {
		return ""
	}
	minV, maxV := values[0], values[0]
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return ""
		}
		if i == 0 {
			continue
		}
		minV = min(minV, v)
		maxV = max(maxV, v)
	}
	if maxV <= minV {
		return ""
	}
	points := make([]string, len(values))
	for i, v := range values {
		x := float64(i) / float64(len(values)-1) * sparklineWidth
		y := (maxV - v) / (maxV - minV) * sparklineHeight
		points[i] = formatSVGCoord(x) + "," + formatSVGCoord(y)
	}
	return strings.Join(points, " ")
}

// mapCorrelatedOverlayView plots a correlated stat's present values at the
// centers of the game-log bars in a 0-100 X/Y space. Series with fewer than
// two values or no variation return nil.
func mapCorrelatedOverlayView(s research.CorrelatedStat) *CorrelatedOverlayView {
	n := len(s.Values)
	if n == 0 {
		return nil
	}
	var minV, maxV float64
	valid := 0
	for _, v := range s.Values {
		if v.Value == nil {
			continue
		}
		f := *v.Value
		if math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		if valid == 0 || f < minV {
			minV = f
		}
		if valid == 0 || f > maxV {
			maxV = f
		}
		valid++
	}
	if valid < 2 || maxV <= minV {
		return nil
	}
	overlay := &CorrelatedOverlayView{
		Key:  s.Key,
		Dots: make([]CorrelatedOverlayDotView, 0, valid),
	}
	points := make([]string, 0, valid)
	for i, v := range s.Values {
		if v.Value == nil {
			continue
		}
		f := *v.Value
		if math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		x := int(math.Round((float64(i) + 0.5) / float64(n) * 100))
		y := int(math.Round((maxV - f) / (maxV - minV) * 100))
		points = append(points, strconv.Itoa(x)+","+strconv.Itoa(y))
		overlay.Dots = append(overlay.Dots, CorrelatedOverlayDotView{
			X:       x,
			Y:       y,
			Display: v.Display,
		})
	}
	overlay.Points = strings.Join(points, " ")
	return overlay
}

func formatSVGCoord(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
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
	return h.deps.buildPage(r, "Build", TabResearch)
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
