package web

import (
	"cmp"
	"context"
	"encoding/json"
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
	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/tz"
)

// maxFormBytes caps a submitted slip form.
const maxFormBytes = 16 << 10

// ruleErrors are the refusals a person can fix, so they answer 422 with the
// service's short message. Anything else is a 500.
var ruleErrors = []error{
	slips.ErrNotMember,
	slips.ErrNotOwner,
	slips.ErrLegLimit,
	slips.ErrLegsPerMemberTooLow,
	slips.ErrKickoffLocked,
	slips.ErrGameOutsideScope,
	slips.ErrLegsNotReady,
	slips.ErrSlipNotOpen,
	slips.ErrNotLocked,
	slips.ErrMemberHasLegs,
	slips.ErrScopeDropsLegs,
	slips.ErrDeleteConfirmMismatch,
	slips.ErrSlipGraded,
	slips.ErrOwnVote,
	slips.ErrVotesClosed,
	slips.ErrVoteInvalid,
	slips.ErrConvictionInvalid,
	slips.ErrEstimateInvalid,
	slips.ErrEstimateUnavailable,
	slips.ErrReasonTagInvalid,
	slips.ErrReasonTagsTooMany,
	slips.ErrRiskTagInvalid,
	slips.ErrReasoningTakeTooLong,
	slips.ErrWagerStakeInvalid,
	slips.ErrWagerPriceMissing,
	slips.ErrWagerOddsInvalid,
	slips.ErrWagerBoostInvalid,
	slips.ErrWagerProtectionFeeInvalid,
	slips.ErrWagerBookTooLong,
	db.ErrSlipNameRequired,
	db.ErrSlipNameTaken,
	db.ErrScheduleNameRequired,
	db.ErrScheduleNameTaken,
	db.ErrSlateScopeInvalid,
	db.ErrLegsPerMemberRange,
	db.ErrSlipMembersRequired,
	db.ErrSlipGamesRequired,
	db.ErrGameNotFound,
	db.ErrLegResultInvalid,
	db.ErrSlipModeInvalid,
	db.ErrChanceRuleInvalid,
	db.ErrChanceBoundsInvalid,
	ErrVersusNeedsGroup,
	slips.ErrVersusLocked,
	slips.ErrVersusOnly,
	slips.ErrVersusNotReady,
	slips.ErrVersusNoVotes,
	slips.ErrVersusNoManualLock,
	slips.ErrVersusPricedPickRequired,
	slips.ErrChanceOutOfRange,
	slips.ErrTicketChanceOutOfRange,
	slips.ErrDraftNotCommitted,
	slips.ErrDraftEmpty,
	slips.ErrNotDraft,
}

// slipHandlers serves the Slip tab and the profile screen.
type slipHandlers struct {
	deps Dependencies
}

// Routes mounts every slip route. They sit inside RequireUser and the group
// scope, so the signed-in person and active group are already on the context.
func (h *slipHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /docs", h.docsHub)
	mux.HandleFunc("GET /docs/glossary", h.docsGlossary)
	mux.HandleFunc("GET /docs/terms.json", h.docsTermsJSON)
	mux.HandleFunc("GET /docs/grading", h.analyzerGuide)
	mux.HandleFunc("GET /docs/market-eval", h.marketEval)
	mux.HandleFunc("GET /docs/evals", h.legacyResultsRedirect)
	mux.HandleFunc("GET /analyzer/guide", h.analyzerGuide)
	mux.HandleFunc("GET /analyzer/results", h.legacyResultsRedirect)
	mux.HandleFunc("GET /record", h.recordBook)
	mux.HandleFunc("GET /record/parts/{part}", h.recordPart)
	mux.HandleFunc("GET /record/members/{id}", h.recordMember)
	mux.HandleFunc("GET /record/members/{id}/parts/{part}", h.recordMemberPart)
	mux.HandleFunc("GET /recap", h.weeklyRecap)
	mux.HandleFunc("GET /groups/{id}/week", h.groupWeek)
	mux.HandleFunc("GET /me", h.profile)
	mux.HandleFunc("POST /me", h.updateProfile)
	mux.HandleFunc("POST /users/{id}/active", h.toggleActive)

	mux.HandleFunc("GET /groups/{id}/schedules", h.listSchedules)
	mux.HandleFunc("POST /groups/{id}/schedules", h.createSchedule)
	mux.HandleFunc("POST /groups/{id}/schedules/{scheduleID}/active", h.setScheduleActive)
	mux.HandleFunc("PATCH /groups/{id}/schedules/{scheduleID}", h.updateSchedule)
	mux.HandleFunc("DELETE /groups/{id}/schedules/{scheduleID}", h.deleteSchedule)

	mux.HandleFunc("GET /slips/draft", h.startDraftSlip)
	mux.HandleFunc("POST /slips/draft/legs", h.addDraftLeg)
	mux.HandleFunc("POST /slips/draft/legs/batch", h.addDraftLegsBatch)
	mux.HandleFunc("GET /slips/new", h.newSlipForm)
	mux.HandleFunc("GET /slips/new/games", h.newSlipGames)
	mux.HandleFunc("POST /slips", h.createSlip)
	mux.HandleFunc("GET /slips/{id}", h.slipPage)
	mux.HandleFunc("POST /slips/{id}/commit", h.commitDraft)
	mux.HandleFunc("POST /slips/{id}/discard", h.discardDraft)
	mux.HandleFunc("GET /slips/{id}/manage", h.manageSlipPage)
	mux.HandleFunc("POST /slips/{id}/rename", h.renameSlip)
	mux.HandleFunc("POST /slips/{id}/settings", h.updateSlipSettings)
	mux.HandleFunc("POST /slips/{id}/delete", h.deleteSlip)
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
	mux.HandleFunc("GET /slips/{id}/panel", h.panel)
	mux.HandleFunc("GET /slips/{id}/pairs", h.pairs)
	mux.HandleFunc("GET /slips/{id}/highlights", h.highlights)
	mux.HandleFunc("GET /slips/{id}/share-card", h.shareCard)
	mux.HandleFunc("POST /slips/{id}/live/refresh", h.liveRefresh)
	mux.HandleFunc("GET /slips/{id}/export", h.export)
	mux.HandleFunc("GET /slips/{id}/wagers/me", h.getWager)
	mux.HandleFunc("PUT /slips/{id}/wagers/me", h.setWager)
	mux.HandleFunc("DELETE /slips/{id}/wagers/me", h.deleteWager)
	mux.HandleFunc("GET /slips/{id}/activity", h.activity)
	mux.HandleFunc("POST /slips/{id}/members", h.addMember)
	mux.HandleFunc("DELETE /slips/{id}/members/{userID}", h.removeMember)
	mux.HandleFunc("PATCH /slips/{id}", h.updateSlip)
	mux.HandleFunc("POST /slips/{id}/legs", h.addLeg)
	mux.HandleFunc("POST /slips/{id}/legs/batch", h.addLegsBatch)
	mux.HandleFunc("GET /legs/{id}/edit", h.editLegForm)
	mux.HandleFunc("GET /legs/{id}/reasoning", h.legReasoningForm)
	mux.HandleFunc("PUT /legs/{id}/reasoning", h.setLegReasoning)
	mux.HandleFunc("PUT /legs/{id}", h.updateLeg)
	mux.HandleFunc("PUT /legs/{id}/result", h.setLegResult)
	mux.HandleFunc("POST /legs/{id}/vote", h.voteLeg)
	mux.HandleFunc("DELETE /legs/{id}", h.deleteLeg)
	mux.HandleFunc("POST /slips/{id}/finalize", h.finalize)
	mux.HandleFunc("POST /slips/{id}/reopen", h.reopen)
	mux.HandleFunc("POST /slips/{id}/ready", h.setReady)
	mux.HandleFunc("POST /slips/{id}/placed", h.setPlaced)
	mux.HandleFunc("GET /slips/{id}/events", h.events)
}

// SlipPage is the full Slip tab. Slip is nil when the group has no slip yet,
// and Creating turns the page into the create form.
type SlipPage struct {
	Page
	From     string
	LiveURL  string
	LiveMode bool
	// NextKickoffISO is the earliest kickoff still ahead for a locked slip that
	// has not gone live. The page schedules one reconnect for it so the stream
	// enters its live window without a reload.
	NextKickoffISO string
	Slip           *SlipView
	Export         ExportView
	Creating       bool
	Create         SlipCreateView
	Next           NextView
	SlumpNudge     *SlumpNudgeView
	Highlights     HighlightsView
	HighlightsURL  string
	Siblings       []SiblingSlipView
}

// SlumpNudgeView holds the losing-streak heads-up rendered on open slips.
type SlumpNudgeView struct {
	Headline       string
	Detail         string
	Levers         []string
	ShowSafeButton bool
}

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

// SiblingSlipView is one choice in the sibling slip switcher.
type SiblingSlipView struct {
	ID      int64
	Name    string
	Current bool
	Summary string
}

// NextView is the hub's step banner and its one primary action.
type NextView struct {
	Step     slips.Step
	Title    string
	Detail   string
	Deadline *DeadlineView
	Action   *NextAction
	Nudges   []NextNudge
}

// NextNudge is the share-sheet button for one member the slip waits on. The
// message is built in app.js so its time reads in the sender's zone and its
// link is absolute; the server sends only the parts.
type NextNudge struct {
	Name     string
	SlipName string
	CloseISO string
	Path     string
}

// DeadlineView is the first kickoff still ahead in the slip's week.
type DeadlineView struct {
	Matchup string
	ISO     string
	Label   string
}

// NextAction is the button under the step banner. Href makes a link and
// PostURL makes an HTMX form. UserID fills the join form's hidden field.
type NextAction struct {
	Label   string
	Href    string
	PostURL string
	UserID  int64
}

// SlipAutopsyView is a Sweat Autopsy with the deciding leg's pre-game chance
// paired with its price.
type SlipAutopsyView struct {
	progress.SweatAutopsy
	DecidingPriceChance PriceChanceView
}

// SlipView is everything the slip panel draws.
type SlipView struct {
	ID                    int64
	WeekID                int64
	Name                  string
	ScopeBadge            string
	DisplayMode           string
	Mode                  ModePresentation
	IsVersus              bool
	IsVersusLobby         bool
	IsSinglePlayer        bool
	Revealed              bool
	RulesSummary          string
	RevealISO             string
	RevealLabel           string
	ViewerReady           bool
	ViewerCanReady        bool
	ViewerLegCount        int
	ViewerIsMember        bool
	ReadyCount            int
	Versus                *VersusBoardView
	Status                string
	Result                string
	ProcessOutcome        ProcessOutcomeView
	Autopsy               SlipAutopsyView
	LegsPerMember         int
	Open                  bool
	LiveMode              bool
	LiveUpdatedISO        string
	LiveUpdatedLabel      string
	ShareURL              string
	PlacedCount           int
	MemberCount           int
	LegCount              int
	PickedCount           int
	TotalPicks            int
	CanReopen             bool
	ReopenConfirm         string
	Members               []SlipMemberView
	LockedGames           []LockedGameGroup
	LiveGames             []LiveGameGroup
	Live                  SlipLiveView
	HasCombinedOdds       bool
	CombinedOdds          string
	CombinedDecimal       string
	CombinedPriceChance   PriceChanceView
	CombinedProfitPreview string
	ViewerHasWager        bool
	ViewerWagerSummary    string
	Activity              []ActivityView
	Review                SlipReviewView
	ShowPairs             bool
	Breakdown             SlipCompoundingView
	Siblings              []SiblingSlipView
}

// LockedGameGroup groups a pre-kickoff locked slip's legs by game in kickoff order.
type LockedGameGroup struct {
	GameID       string // "" for unlinked OTHER legs
	Matchup      string // e.g. "IND @ PHI" or "Other legs"
	AwayTeam     string
	HomeTeam     string
	AwayLogo     string
	HomeLogo     string
	KickoffISO   string // RFC3339 UTC for <time> formatting
	KickoffLabel string // e.g. "Sun 1:00 PM UTC"
	Legs         []LegView
}

// LiveGameGroup groups a Live-mode slip's legs under their game card, sorted
// by live urgency and kickoff time.
type LiveGameGroup struct {
	GameID          string // "" for unlinked OTHER legs
	Matchup         string // e.g. "BUF @ MIA" or "Other legs"
	AwayTeam        string
	HomeTeam        string
	AwayLogo        string
	HomeLogo        string
	ScoreLabel      string // e.g. "21 - 17" (empty when SCHEDULED)
	Status          string // "LIVE", "SCHEDULED", "FINAL", "UNLINKED"
	ClockLabel      string // "Q3 8:42", "Halftime", "Final", or ""
	Situation       string // e.g. "DAL · 2nd & 9 at HOU 44" (only when LIVE)
	KickoffISO      string // RFC3339 for <time> formatting
	KickoffLabel    string
	GameProgressPct int // 0..100
	Quarters        []GameQuarterView
	NotablePlays    []NotablePlayView // most recent first
	Legs            []LegView
}

// GameQuarterView represents one quarter (or OT) section of a game's progress bar.
type GameQuarterView struct {
	Label   string // "Q1", "Q2", "Q3", "Q4", "OT"
	FillPct int    // 0..100 fill width within this section
}

// NotablePlayImpactView describes how a notable play affects one parlay leg.
type NotablePlayImpactView struct {
	Selection  string
	Sentiment  string // "helps", "hurts", "neutral"
	Summary    string
	DotClass   string
	BadgeClass string
}

// NotablePlayView is one notable play for a live or final game card.
type NotablePlayView struct {
	ID                  string
	ClockLabel          string
	GamePct             int // 0..100 position along the 4-quarter timeline
	Text                string
	TeamAbbrev          string
	ScoringPlay         bool
	Turnover            bool
	Sentiment           string // "helps", "hurts", "mixed", "neutral"
	SentimentLabel      string
	SentimentBadgeClass string
	DotClass            string
	TextClass           string
	Impacts             []NotablePlayImpactView
}

// BarSegmentView is one segment of a segmented progress bar.
type BarSegmentView struct {
	FillPct  int
	BarClass string
	Tone     string
}

// SlipLiveView summarizes live or settled parlay progress for the slip panel.
type SlipLiveView struct {
	Show           bool
	State          string
	ProgressPct    int
	BarClass       string
	BadgeClass     string
	StatusLabel    string
	Summary        string
	LiveChance     string
	PreGameChance  string
	ProbDelta      string
	ProbTrend      string
	ScheduledCount int
	Segments       []BarSegmentView
	Chart          SlipChartView
}

// SlipChartView holds precomputed SVG coordinates and overlay options for the
// slip hit-chance chart.
type SlipChartView struct {
	Show              bool
	AutoMaxPct        int
	MidAutoY          float64
	MidAutoLabel      string
	PreGameAutoY      float64
	PreGameAutoLabelY float64
	PreGameFullY      float64
	PreGameFullLabelY float64
	PreGameLabel      string
	IsLive            bool
	SlipPathAuto      string
	SlipAreaAuto      string
	SlipEndAutoX      float64
	SlipEndAutoY      float64
	SlipPathFull      string
	SlipEndFullX      float64
	SlipEndFullY      float64
	WindowBreaks      []progress.ChartBreak
	StartLabel        string
	EndLabel          string
	StrokeClass       string
	Markers           []ChartMarkerView
	ScrubPointsJSON   string
	LegOverlays       []LegOverlayView
}

// ChartMarkerView holds precomputed SVG coordinates and styling for one
// settlement or major probability-swing marker on the slip hero chart.
type ChartMarkerView struct {
	X           float64
	AutoY       float64
	FullY       float64
	Tone        string
	StrokeClass string
	Kind        string
	Label       string
	DeltaLabel  string
}

// LegOverlayView holds one leg's 0-100% overlay curve and chip metadata.
type LegOverlayView struct {
	LegID           int64
	Label           string
	Tone            string
	StrokeClass     string
	CurrentChance   string
	PreGameFullY    float64
	PathFull        string
	EndFullX        float64
	EndFullY        float64
	ScrubPointsJSON string
}

// SlipMemberView is one member's section of the panel.
type SlipMemberView struct {
	User       User
	Placed     bool
	Ready      bool
	EntryValid bool
	IsCurrent  bool
	Legs       []LegView
	LegCount   int
}

// LegView is one leg row.
type LegView struct {
	ID                 int64
	Selection          string
	SideBadge          string
	SideClass          string
	Odds               string
	PriceChance        PriceChanceView
	Hit                analyzer.HitChance
	SplitLine          *SplitLineParts
	Review             LegReviewView
	Result             string
	GradedBy           string
	Owner              User
	OwnerName          string
	OwnerFirstName     string
	CanEdit            bool
	CanGrade           bool
	ResearchURL        string
	ResearchPreviewURL string
	LiveResearchURL    string
	AddURL             string
	PlayerHeadshot     string
	PlayerInitials     string
	PlayerJersey       string
	TeamLogo           string
	MatchupAwayLogo    string
	MatchupHomeLogo    string
	// Visual is the leg's identity picture, drawn the same way on every
	// surface that lists a leg.
	Visual     LegVisual
	LintSymbol LintSymbolView
	Votes      VoteView
	Live       *LegLiveView
	Movement   *LineMovementView
	Reasoning  LegReasoningView
}

// LegLiveView summarizes live or settled progress for one leg row.
type LegLiveView struct {
	State           string
	ProgressPct     int
	GameProgressPct int
	BarClass        string
	StatLabel       string
	PlayerStatLine  string
	ClockLabel      string
	LiveChance      string
	PreGameChance   string
	ProbDelta       string
	ProbTrend       string
	Tone            string
	Segments        []BarSegmentView
	Sparkline       LegSparklineView
}

// LegSparklineView holds precomputed 56x18 SVG geometry for one leg's inline
// hit-chance sparkline.
type LegSparklineView struct {
	Show        bool
	Path        string
	BaseY       float64
	EndX        float64
	EndY        float64
	Tone        string
	StrokeClass string
}

// VoteView is one leg's tally and the viewer's own vote. UpValue and DownValue
// are what the next tap sends: the matching value again clears the vote.
type VoteView struct {
	Up        int
	Down      int
	Mine      int
	CanVote   bool
	Has       bool
	UpValue   int
	DownValue int
}

// ActivityView is one activity line.
type ActivityView struct {
	Message string
	When    string
}

// SlipCreateView is the unified create-slip form (one-off or recurring).
// Solo says the group has only the viewer so far.
type SlipCreateView struct {
	Weeks            []WeekOption
	WeekID           int64
	HasExistingSlips bool
	Mode             string // "one_off" or "recurring"
	SlipMode         string // "coop" or "versus"
	ChanceRule       string // "none", "per_leg", or "ticket"
	ChanceMinPct     string
	ChanceMaxPct     string
	VersusPresets    []VersusPresetOption
	Name             string
	SlateScope       string
	SlateScopes      []SlateScopeOption
	Games            []CreateGameOption
	Shortcuts        []SlateShortcut
	SelectedGames    int
	LegsPerMember    int
	Members          []MemberOption
	Selected         []int64
	SelectedGameIDs  []string
	Solo             bool
	Error            string
}

// CreateGameOption is one upcoming game in the one-off slip game checklist.
type CreateGameOption struct {
	ID         string
	AwayTeam   string
	HomeTeam   string
	KickoffISO string
	Day        string
	Selected   bool
}

// SlateShortcut is a one-tap game selection chip derived from a week's upcoming games.
type SlateShortcut struct {
	Key   string
	Label string
}

// SlateScopeOption is one choice in the slip create form's slate scope picker.
type SlateScopeOption struct {
	Value    string
	Label    string
	Selected bool
}

// WeekOption is one week in the create form.
type WeekOption struct {
	ID    int64
	Label string
}

// MemberOption is one checklist entry in the create form.
type MemberOption struct {
	ID       int64
	Name     string
	Selected bool
}

// SGPHaircutView holds the SGP payout haircut receipt shown in My wager.
type SGPHaircutView struct {
	Has       bool
	Summary   string
	BoostNote string
	Tone      string // "warning" or "positive"
}

// WagerView is the signed-in user's logged bet form on a slip.
type WagerView struct {
	SlipID              int64
	HasWager            bool
	FromPlacedPrompt    bool
	Book                string
	Stake               string
	Odds                string
	PriceUnknown        bool
	IsLegacy            bool
	SameGame            bool
	StraightDecimal     float64
	StraightAmerican    int
	StraightPriceChance PriceChanceView
	StraightBook        string
	Boost               string
	ProtectionChecked   bool
	ProtectionFeePct    string
	ProtectionFee       string
	TotalCost           string
	Return              string
	Profit              string
	SGPHaircut          SGPHaircutView
	Bankroll            WagerBankrollView
}

// WagerBankrollView carries the private bankroll suggestion, soft heads-up
// copy, and live-preview data for one My wager form. Configured is false when
// the person has not set up a bankroll yet.
type WagerBankrollView struct {
	Configured       bool
	SuggestedLabel   string
	SuggestedAmount  string
	SuggestedUse     string
	SuggestionNote   string
	LimitHeadsUp     string
	BalanceHeadsUp   string
	ConvictionRated  int
	ConvictionVibes  int
	ConvictionTotal  int
	ConvictionPlayer float64

	Available       float64
	BalanceHeadroom float64
	BalanceApplies  bool
	SizingMode      string
	BaseUnitPct     float64
	BetsPerWeek     int
	PlacedThisWeek  int
	WeeksLeft       int
	FairProb        float64
	LimitApplies    bool
	LimitActive     bool
	LimitPeriod     string
	LimitKind       string
	LimitAmount     float64
	LimitUsed       float64
}

// LegFormView is the add or edit leg form.
type LegFormView struct {
	SlipID       int64
	LegID        int64
	Action       string
	Target       string
	Editing      bool
	Quick        bool
	Market       string
	Selection    string
	Team         string
	PlayerName   string
	Side         string
	Line         string
	Odds         string
	GameID       string
	GameOptional bool
	IsAlt        bool
	TDTier       string
	Games        []GameOption
	Players      []string
}

// GameOption is one choice in the leg form's game picker.
type GameOption struct {
	ID       string
	Label    string
	Selected bool
}

// LegAddedView is the confirmation a quick-add pill swaps in.
type LegAddedView struct {
	Selection string
}

// ProfilePage is the profile screen.
type ProfilePage struct {
	Page
	HomeBook     string
	Members      []ProfileMember
	Push         PushCard
	BankrollCard BankrollProfileCard
}

// PushCard is the notifications card on the profile screen. The browser fills
// in the per-device state; the server says whether push exists, which key to
// subscribe with, and the person's alert-type switches.
type PushCard struct {
	Enabled   bool
	PublicKey string
	Alerts    []NotificationSwitch
}

// NotificationSwitch is one alert type as the profile screen and its save
// route render it.
type NotificationSwitch struct {
	Kind    string
	Label   string
	Help    string
	Enabled bool
}

// newNotificationSwitch resolves an alert type's switch state.
func newNotificationSwitch(alert push.AlertType, enabled bool) NotificationSwitch {
	return NotificationSwitch{
		Kind:    string(alert.Kind),
		Label:   alert.Label,
		Help:    alert.Help,
		Enabled: enabled,
	}
}

// ProfileMember is one person in the profile's member list.
type ProfileMember struct {
	ID     int64
	Name   string
	Avatar User
	Active bool
	Self   bool
}

// newSlipForm shows the unified create-slip form for upcoming weeks.
func (h *slipHandlers) newSlipForm(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}

	page := h.page(r, "New slip")
	now := h.deps.now()
	upcoming, err := h.deps.Store.UpcomingWeeks(r.Context(), now)
	if err != nil {
		h.serverError(w, err)
		return
	}

	var week *db.Week
	if raw := r.URL.Query().Get("week"); raw != "" {
		id, valid := parseID(raw)
		if !valid {
			http.NotFound(w, r)
			return
		}
		for i := range upcoming {
			if upcoming[i].ID == id {
				week = &upcoming[i]
				break
			}
		}
	}
	if week == nil && len(upcoming) > 0 {
		week = &upcoming[0]
	}

	h.renderCreate(w, r, page, user, group, upcoming, week, nil)
}

// newSlipGames returns the HTMX partial for the upcoming game checklist and
// slate shortcuts when the user switches the selected week.
func (h *slipHandlers) newSlipGames(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requireActor(w, r); !ok {
		return
	}
	raw := r.URL.Query().Get("week_id")
	if raw == "" {
		raw = r.URL.Query().Get("week")
	}
	weekID, valid := parseID(raw)
	if !valid {
		http.NotFound(w, r)
		return
	}

	now := h.deps.now()
	upcoming, err := h.deps.Store.UpcomingWeeks(r.Context(), now)
	if err != nil {
		h.serverError(w, err)
		return
	}
	found := false
	for _, wk := range upcoming {
		if wk.ID == weekID {
			found = true
			break
		}
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	allGames, err := h.deps.Store.GamesForWeek(r.Context(), weekID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	games, shortcuts, selectedCount := buildCreateGames(allGames, now, nil)
	h.renderPartial(w, "slip-create-games", SlipCreateView{
		WeekID:        weekID,
		Games:         games,
		Shortcuts:     shortcuts,
		SelectedGames: selectedCount,
	})
}

// createSlip writes either a one-off custom slip or a recurring group schedule.
func (h *slipHandlers) createSlip(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(r.PostForm.Get("season")) != "" || strings.TrimSpace(r.PostForm.Get("week")) != "" {
		h.renderCreateError(w, r, user, group, "Past weeks cannot be added.")
		return
	}

	legsPerMember := slips.DefaultLegsPerMember
	if raw := strings.TrimSpace(r.PostForm.Get("legs_per_member")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			h.renderCreateError(w, r, user, group, "Legs per member must be a number.")
			return
		}
		legsPerMember = parsed
	}

	mode := strings.TrimSpace(r.PostForm.Get("mode"))
	if mode == "" {
		mode = "one_off"
	}
	if mode != "one_off" && mode != "recurring" {
		h.renderCreateError(w, r, user, group, "Pick one-off or recurring.")
		return
	}

	slipMode, err := parseSlipMode(r.PostForm.Get("slip_mode"))
	if err != nil {
		h.renderCreateError(w, r, user, group, err.Error())
		return
	}
	var rules db.VersusRules
	if slipMode.IsVersus() {
		groupMembers, err := h.deps.Store.Members(r.Context(), group.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if len(groupMembers) <= 1 {
			h.renderCreateError(w, r, user, group, ErrVersusNeedsGroup.Error())
			return
		}
		rules, err = parseVersusFormRules(
			r.PostForm.Get("chance_rule"),
			r.PostForm.Get("chance_min_pct"),
			r.PostForm.Get("chance_max_pct"),
		)
		if err != nil {
			h.renderCreateError(w, r, user, group, err.Error())
			return
		}
	}

	now := h.deps.now()
	upcoming, err := h.deps.Store.UpcomingWeeks(r.Context(), now)
	if err != nil {
		h.serverError(w, err)
		return
	}

	if mode == "recurring" {
		h.createRecurringFromForm(w, r, user, group, upcoming, legsPerMember, slipMode, rules, now)
		return
	}

	weekID, valid := parseID(r.PostForm.Get("week_id"))
	if !valid || !containsWeekID(upcoming, weekID) {
		h.renderCreateError(w, r, user, group, "Pick an upcoming week.")
		return
	}

	memberIDs, err := h.filterGroupMembers(r.Context(), group.ID, r.PostForm["member_id"])
	if err != nil {
		h.serverError(w, err)
		return
	}

	allGames, err := h.deps.Store.GamesForWeek(r.Context(), weekID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	upcomingByID := make(map[string]struct{}, len(allGames))
	for _, g := range allGames {
		if now.Before(g.Kickoff) {
			upcomingByID[g.ID] = struct{}{}
		}
	}
	gameIDs := make([]string, 0, len(r.PostForm["game_id"]))
	for _, raw := range r.PostForm["game_id"] {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := upcomingByID[id]; !ok {
			h.renderCreateError(w, r, user, group, "Pick upcoming games from the selected week.")
			return
		}
		gameIDs = append(gameIDs, id)
	}

	created, err := h.deps.Store.CreateSlipWithOptions(
		r.Context(),
		group.ID,
		weekID,
		nil,
		r.PostForm.Get("name"),
		db.SlateScopeCustom,
		legsPerMember,
		memberIDs,
		db.SlipCreateOptions{
			Mode:    slipMode,
			Rules:   rules,
			GameIDs: gameIDs,
		},
	)
	if err != nil {
		if message, ok := fixableMessage(err); ok {
			h.renderCreateError(w, r, user, group, message)
			return
		}
		h.serverError(w, err)
		return
	}

	h.notifySlipsOpened(r.Context(), user.ID, []db.Slip{created})
	h.syncReminders(r.Context())
	h.redirect(w, r, fmt.Sprintf("/slips/%d", created.ID))
}

func (h *slipHandlers) createRecurringFromForm(
	w http.ResponseWriter,
	r *http.Request,
	user db.User,
	group db.Group,
	upcoming []db.Week,
	legsPerMember int,
	slipMode db.SlipMode,
	rules db.VersusRules,
	now time.Time,
) {
	scope := strings.TrimSpace(r.PostForm.Get("slate_scope"))
	if scope == "" {
		scope = strings.TrimSpace(r.PostForm.Get("scope"))
	}
	if scope == "" {
		scope = string(db.SlateScopeSundayMain)
	}

	sched, err := h.deps.Store.CreateGroupSlipScheduleWithOptions(
		r.Context(),
		group.ID,
		r.PostForm.Get("name"),
		db.SlateScope(scope),
		legsPerMember,
		slipMode,
		rules,
	)
	if err != nil {
		if message, ok := fixableMessage(err); ok {
			h.renderCreateError(w, r, user, group, message)
			return
		}
		h.serverError(w, err)
		return
	}

	if len(upcoming) > 0 {
		weekSlips, openedSlips, err := slips.EnsureWeekSlips(
			r.Context(), h.deps.Store, group.ID, upcoming[0].ID, now,
		)
		if err != nil {
			h.serverError(w, err)
			return
		}
		h.notifySlipsOpened(r.Context(), user.ID, openedSlips)
		for _, s := range weekSlips {
			if s.ScheduleID != nil && *s.ScheduleID == sched.ID {
				h.syncReminders(r.Context())
				h.redirect(w, r, fmt.Sprintf("/slips/%d", s.ID))
				return
			}
		}
	}

	h.syncReminders(r.Context())
	h.redirect(w, r, fmt.Sprintf("/groups/%d/week", group.ID))
}

// notifySlipsOpened tells members about slips this request just created.
func (h *slipHandlers) notifySlipsOpened(ctx context.Context, actorID int64, opened []db.Slip) {
	if h.deps.Slips == nil || len(opened) == 0 {
		return
	}
	h.deps.Slips.NotifySlipsOpened(ctx, actorID, opened)
}

// syncReminders schedules a task for a slip this request just created. A
// failure is logged and dropped: the next refresh pass retries it, and the
// person's page load must not wait on a scheduler error.
func (h *slipHandlers) syncReminders(ctx context.Context) {
	if h.deps.Reminders == nil {
		return
	}
	if err := h.deps.Reminders.SyncNow(ctx); err != nil {
		h.deps.Logger.Warn().Err(err).Msg("reminders: sync after slip create")
	}
}

func (h *slipHandlers) filterGroupMembers(ctx context.Context, groupID int64, rawIDs []string) ([]int64, error) {
	memberIDs := make([]int64, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id, valid := parseID(raw)
		if !valid {
			continue
		}
		member, err := h.deps.Store.IsMember(ctx, groupID, id)
		if err != nil {
			return nil, err
		}
		if member {
			memberIDs = append(memberIDs, id)
		}
	}
	return memberIDs, nil
}

func containsWeekID(weeks []db.Week, weekID int64) bool {
	for _, wk := range weeks {
		if wk.ID == weekID {
			return true
		}
	}
	return false
}

// startDraftSlip lazily finds or creates the viewer's private draft slip for an
// upcoming week in any group and redirects straight to its pick board.
func (h *slipHandlers) startDraftSlip(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if h.deps.Store == nil {
		h.redirect(w, r, "/slips/new")
		return
	}
	upcoming, err := h.deps.Store.UpcomingWeeks(r.Context(), h.deps.now())
	if err != nil {
		h.serverError(w, err)
		return
	}
	var week *db.Week
	if raw := r.URL.Query().Get("week"); raw != "" {
		id, valid := parseID(raw)
		if !valid {
			http.NotFound(w, r)
			return
		}
		for i := range upcoming {
			if upcoming[i].ID == id {
				week = &upcoming[i]
				break
			}
		}
	}
	if week == nil && len(upcoming) > 0 {
		week = &upcoming[0]
	}
	if week == nil {
		h.redirect(w, r, "/slips/new")
		return
	}
	draft, err := h.deps.Store.FindOrCreateDraftSlip(r.Context(), group.ID, week.ID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	target := fmt.Sprintf("/slips/%d/pick", draft.ID)
	if r.URL.Query().Get("boost_open") == "1" {
		target += "?boost_open=1"
	}
	h.redirect(w, r, target)
}

// addDraftLeg lazily creates or reuses the viewer's private draft slip for the
// posted game's week and adds the posted leg.
func (h *slipHandlers) addDraftLeg(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	if err := readForm(w, r); err != nil {
		h.writeFormError(w, "Bad form")
		return
	}
	gameID := strings.TrimSpace(r.PostForm.Get("game_id"))
	if gameID == "" {
		h.writeFormError(w, "Pick a game.")
		return
	}
	game, err := h.deps.Store.GameByID(r.Context(), gameID)
	if errors.Is(err, db.ErrGameNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	leg, valid := h.legFromForm(w, r, 0)
	if !valid {
		return
	}
	_, existed, err := h.deps.Store.DraftSlipForWeek(r.Context(), group.ID, game.WeekID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	draft, err := h.deps.Store.FindOrCreateDraftSlip(r.Context(), group.ID, game.WeekID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	leg.SlipID = draft.ID
	if _, err := h.deps.Slips.AddLeg(r.Context(), user.ID, leg); err != nil {
		h.respondError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	target := fmt.Sprintf("/slips/%d/pick", draft.ID)
	if r.PostForm.Get("open") != "1" && existed {
		if ret := safeReturnPath(r.PostForm.Get("return")); ret != "" {
			target = ret
		}
	}
	h.redirect(w, r, target)
}

// addDraftLegsBatch lazily creates or reuses the viewer's private draft slip
// for the posted legs' week and adds the batch. From the Build screen it
// answers with an out-of-band workbench refresh so the player can tweak the
// loaded draft immediately.
func (h *slipHandlers) addDraftLegsBatch(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	legs, valid := h.legsFromBatchForm(w, r, 0)
	if !valid {
		return
	}
	weekID, valid := h.draftBatchWeekID(w, r, legs)
	if !valid {
		return
	}
	_, existed, err := h.deps.Store.DraftSlipForWeek(r.Context(), group.ID, weekID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	draft, err := h.deps.Store.FindOrCreateDraftSlip(r.Context(), group.ID, weekID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if _, err := h.deps.Slips.AddLegs(r.Context(), user.ID, draft.ID, legs); err != nil {
		h.respondError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	target := fmt.Sprintf("/slips/%d/pick", draft.ID)
	if r.PostForm.Get("from") == "build" {
		target = fmt.Sprintf("/build?slip_id=%d", draft.ID)
	}
	if r.PostForm.Get("open") != "1" && existed {
		if ret := safeReturnPath(r.PostForm.Get("return")); ret != "" {
			target = ret
		}
	}
	h.redirect(w, r, target)
}

// draftBatchWeekID resolves the single week a batch of draft legs belongs to.
func (h *slipHandlers) draftBatchWeekID(
	w http.ResponseWriter,
	r *http.Request,
	legs []db.Leg,
) (int64, bool) {
	var weekID int64
	for i := range legs {
		gameID := db.StringValue(legs[i].GameID)
		if gameID == "" {
			h.writeFormError(w, "Pick a game.")
			return 0, false
		}
		game, err := h.deps.Store.GameByID(r.Context(), gameID)
		if errors.Is(err, db.ErrGameNotFound) {
			http.NotFound(w, r)
			return 0, false
		}
		if err != nil {
			h.serverError(w, err)
			return 0, false
		}
		if weekID == 0 {
			weekID = game.WeekID
			continue
		}
		if game.WeekID != weekID {
			h.writeFormError(w, "Legs must be from the same week.")
			return 0, false
		}
	}
	if weekID == 0 {
		h.writeFormError(w, "Pick a game.")
		return 0, false
	}
	return weekID, true
}

// commitDraft promotes a DRAFT slip to a LOCKED Single-Player slip. It always
// locks so a cached page cannot save an open slip.
// Validation errors re-render #pick-tray inline with HTTP 422.
func (h *slipHandlers) commitDraft(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		h.writeFormError(w, "Bad form")
		return
	}
	name := r.FormValue("name")
	committed, err := h.deps.Slips.CommitDraft(r.Context(), user.ID, slip.ID, name, true)
	if err != nil {
		if msg, fixable := draftCommitErrorMessage(err); fixable {
			dock, dockErr := h.pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
			if dockErr != nil {
				h.serverError(w, dockErr)
				return
			}
			dock.DraftName = name
			dock.DraftError = msg
			h.renderPartialStatus(r.Context(), w, http.StatusUnprocessableEntity, "pick-tray", dock)
			return
		}
		h.respondError(w, err)
		return
	}
	h.syncReminders(r.Context())
	if h.deps.Refresh != nil {
		h.deps.Refresh.KickSlipExportEnrich(r.Context(), committed.ID)
	}
	h.redirect(w, r, fmt.Sprintf("/slips/%d", committed.ID))
}

func draftCommitErrorMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, slips.ErrKickoffLocked):
		// Preserve the detailed matchup suffix attached by CommitDraft.
		msg := err.Error()
		if _, after, ok := strings.Cut(msg, "commit draft slip "); ok {
			if _, detail, ok2 := strings.Cut(after, ": "); ok2 {
				return detail, true
			}
		}
		return msg, true
	case errors.Is(err, slips.ErrDraftEmpty):
		return slips.ErrDraftEmpty.Error(), true
	case errors.Is(err, slips.ErrNotDraft):
		return slips.ErrNotDraft.Error(), true
	case errors.Is(err, db.ErrSlipNameTaken):
		return db.ErrSlipNameTaken.Error(), true
	case errors.Is(err, db.ErrSlipNameRequired):
		return db.ErrSlipNameRequired.Error(), true
	default:
		return "", false
	}
}

// discardDraft deletes the viewer's draft slip and redirects to the group week page.
func (h *slipHandlers) discardDraft(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.DiscardDraft(r.Context(), user.ID, slip.ID); err != nil {
		h.respondError(w, err)
		return
	}
	h.redirect(w, r, groupWeekHref(slip.GroupID))
}

// slipPage shows one slip in full. Draft slips redirect to their pick board.
func (h *slipHandlers) slipPage(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if slip.Status == db.SlipDraft {
		http.Redirect(w, r, fmt.Sprintf("/slips/%d/pick", slip.ID), http.StatusSeeOther)
		return
	}
	page := h.pageForGroup(r, slip.Name, slip.GroupID)
	page.Back = backLink(groupWeekHref(slip.GroupID))
	page.Search = searchContextForRequest(r, slip.ID, false)
	h.renderSlip(w, r, page, slip)
}

// panel returns the slip panel partial for HTMX refreshes.
func (h *slipHandlers) panel(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	h.renderPanel(w, r, slip)
}

// highlights returns the lazy-loaded Good Price / Best fits strip for an open
// slip during the viewer's pick step. Keeping it off the panel render path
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
				SlipID:       slip.ID,
				RiskMode:     string(riskMode),
				TargetLegs:   targetLegs,
				BoostActive:  boost.Active(),
				BoostSummary: formatBoostGoalSummary(boost),
				BoostQuery:   boostQuerySuffix(boost),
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
	singleLegOnly := len(loaded.Mine) == 0 && remainingSlots == 1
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
	boardGames, boardStats := h.loadBoardSignalsForRows(ctx, now, slip.WeekID, loaded.Games, signalRows)
	AddDBTiming(ctx, time.Since(sigStart))
	boardStart := time.Now()
	if len(loaded.Mine) == 0 && remainingSlots >= 2 && !legacyEmptyQuery && !boostNeedsFullSlate(boost) {
		if view, ok := h.pickGameStarterHighlightsForID(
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

// liveRefresh triggers a cooldown-guarded manual live ESPN refresh for a slip
// and returns the updated #slip-panel partial.
func (h *slipHandlers) liveRefresh(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if h.deps.Refresh != nil {
		if err := h.deps.Refresh.ForceLiveRefresh(r.Context(), slip.ID, slip.WeekID); err != nil {
			h.deps.Logger.Warn().
				Err(err).
				Int64("slip_id", slip.ID).
				Int64("week_id", slip.WeekID).
				Msg("force live refresh")
		}
		var err error
		slip, err = h.deps.Store.SlipByID(r.Context(), slip.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
	}
	h.renderPanel(w, r, slip)
}

// getWager renders the signed-in user's "My wager" form partial for the
// wager modal. Passing ?prompt=1 switches the header to the post-placed prompt.
// Optional ?book= and ?boost= query parameters prefill new (unsaved) wagers.
func (h *slipHandlers) getWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	prefillBook := (board.BoostGoal{Book: r.URL.Query().Get("book")}).NormalizedBook()
	var prefillBoost float64
	if rawBoost := strings.TrimSpace(r.URL.Query().Get("boost")); rawBoost != "" {
		if parsed, err := strconv.ParseFloat(rawBoost, 64); err == nil &&
			!math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed > 0 {
			if parsed > maxBoostPct {
				parsed = maxBoostPct
			}
			prefillBoost = parsed
		}
	}
	view, err := h.wagerViewWithPrefill(r.Context(), slip, user.ID, prefillBook, prefillBoost)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if r.URL.Query().Get("prompt") == "1" {
		view.FromPlacedPrompt = true
	}
	h.renderPartial(w, "slip-wager", view)
}

// setWager saves the signed-in user's personal wager on the slip and renders
// the updated "My wager" partial.
func (h *slipHandlers) setWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	stake, err := strconv.ParseFloat(strings.TrimSpace(r.PostForm.Get("stake")), 64)
	if err != nil {
		h.writeFormError(w, "Stake needs to be a number.")
		return
	}
	priceUnknown := r.PostForm.Get("price_unknown") == "1" || r.PostForm.Get("price_unknown") == "on"
	odds := 0
	if !priceUnknown {
		rawOdds := strings.TrimSpace(r.PostForm.Get("odds"))
		if rawOdds == "" {
			h.respondError(w, slips.ErrWagerPriceMissing)
			return
		}
		odds, err = strconv.Atoi(rawOdds)
		if err != nil {
			h.writeFormError(w, "Odds need to be a whole number.")
			return
		}
	}
	boost := 0.0
	if rawBoost := strings.TrimSpace(r.PostForm.Get("boost")); rawBoost != "" {
		boost, err = strconv.ParseFloat(rawBoost, 64)
		if err != nil {
			h.writeFormError(w, "Boost needs to be a number.")
			return
		}
	}
	protectionFee := 0.0
	if rawFee := strings.TrimSpace(r.PostForm.Get("protection_fee")); rawFee != "" {
		protectionFee, err = strconv.ParseFloat(rawFee, 64)
		if err != nil {
			h.writeFormError(w, "Protection fee needs to be a number.")
			return
		}
	}

	book := r.PostForm.Get("book")
	var straightDec float64
	var straightKey string
	loaded, loadErr := slips.LoadView(r.Context(), h.deps.Store, slip, user.ID, h.deps.now())
	if loadErr != nil {
		h.serverError(w, loadErr)
		return
	}
	legs := loaded.Visible
	if slip.Mode.IsVersus() {
		legs = loaded.Mine
	}
	straight, stErr := h.straightTicket(r.Context(), slip.WeekID, legs, book)
	if stErr != nil {
		h.serverError(w, stErr)
		return
	}
	if straight.FullyQuoted {
		straightDec = straight.Decimal
		straightKey = straight.Key
	}

	_, err = h.deps.Slips.SetWager(r.Context(), user.ID, slip.ID, slips.WagerInput{
		Book:             book,
		Stake:            stake,
		Odds:             odds,
		PriceUnknown:     priceUnknown,
		BoostPct:         boost,
		ProtectionFeePct: protectionFee,
		StraightDecimal:  straightDec,
		StraightKey:      straightKey,
	})
	if err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.wagerView(r.Context(), slip, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", `{"slip-updated":true,"wager-saved":true}`)
	h.renderPartial(w, "slip-wager", view)
}

// deleteWager clears the signed-in user's personal wager on the slip and
// renders the reset "My wager" partial.
func (h *slipHandlers) deleteWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.DeleteWager(r.Context(), user.ID, slip.ID); err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.wagerView(r.Context(), slip, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", `{"slip-updated":true,"wager-saved":true}`)
	h.renderPartial(w, "slip-wager", view)
}

// activity returns the activity feed partial.
func (h *slipHandlers) activity(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	entries, err := h.deps.Store.ActivityForSlip(r.Context(), slip.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if slip.Mode.IsVersus() {
		view, err := slips.LoadView(r.Context(), h.deps.Store, slip, user.ID, h.deps.now())
		if err != nil {
			h.serverError(w, err)
			return
		}
		if !view.Revealed {
			entries = filterVersusActivity(entries, view.Members, user.ID)
		}
	}
	page := SlipPage{
		Slip: &SlipView{
			ID:       slip.ID,
			Activity: activityViews(entries),
		},
	}
	h.renderPartial(w, "slip-activity", page)
}

// shareCard returns the share-card preview partial for HTMX refreshes.
func (h *slipHandlers) shareCard(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	page, err := h.shareCardData(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartialCtx(r.Context(), w, "slip-share-card", page)
}

// addMember puts another group member on the slip.
func (h *slipHandlers) addMember(w http.ResponseWriter, r *http.Request) {
	slip, user, group, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	userID, valid := parseID(r.PostForm.Get("user_id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	member, err := h.deps.Store.IsMember(r.Context(), group.ID, userID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}

	if err := h.deps.Slips.AddMember(r.Context(), user.ID, slip.ID, userID); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// removeMember takes a member off the slip.
func (h *slipHandlers) removeMember(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	userID, valid := parseID(r.PathValue("userID"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	if err := h.deps.Slips.RemoveMember(r.Context(), user.ID, slip.ID, userID); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// updateSlip changes the name or legs per member.
func (h *slipHandlers) updateSlip(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	legsPerMember, valid := parseID(r.PostForm.Get("legs_per_member"))
	if !valid {
		h.writeFormError(w, "Legs per member must be a number.")
		return
	}
	name := r.PostForm.Get("name")
	if name == "" {
		name = slip.Name
	}
	updated, err := h.deps.Slips.UpdateSlip(r.Context(), user.ID, slip.ID, name, int(legsPerMember))
	if err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, updated)
}

// editLegForm shows the leg form filled from an existing leg.
func (h *slipHandlers) editLegForm(w http.ResponseWriter, r *http.Request) {
	leg, _, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	form, err := h.withGames(r.Context(), legFormView(leg), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartial(w, "leg-form", form)
}

// withGames fills the leg form's game picker. Games that already kicked off
// stay off a current week's list; a past week lists them all so history can be
// entered. The game stays optional on a past week, on an edit that had none, or
// when the week has no game to pick.
func (h *slipHandlers) withGames(
	ctx context.Context,
	form LegFormView,
	slip db.Slip,
) (LegFormView, error) {
	now := h.deps.now()
	past, err := h.deps.Store.WeekPast(ctx, slip.WeekID, now)
	if err != nil {
		return LegFormView{}, err
	}
	games, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return LegFormView{}, err
	}
	games = slips.FilterGamesForSlip(games, slip)

	selected := false
	for _, game := range games {
		if !past && !now.Before(game.Kickoff) {
			continue
		}
		option := GameOption{
			ID:    game.ID,
			Label: gameOptionLabel(game),
		}
		if game.ID == form.GameID {
			option.Selected = true
			selected = true
		}
		form.Games = append(form.Games, option)
	}
	form.GameOptional = past || len(form.Games) == 0 ||
		(form.Editing && form.GameID == "")
	if !selected && form.GameID != "" {
		form.Games = append(
			[]GameOption{{Label: "Pick a game", Selected: true}},
			form.Games...,
		)
		form.GameOptional = false
	}
	if h.deps.Store != nil {
		players, err := h.deps.Store.WeekPlayerNames(ctx, slip.WeekID)
		if err != nil {
			return LegFormView{}, err
		}
		form.Players = players
	}
	return form, nil
}

// gameOptionLabel is one game's line in the leg form's picker.
func gameOptionLabel(game db.Game) string {
	kickoff := game.Kickoff.UTC()
	return fmt.Sprintf(
		"%s @ %s · %s",
		game.AwayTeam,
		game.HomeTeam,
		kickoff.Format("Mon 3:04 PM")+" UTC",
	)
}

// addLeg adds one leg for the signed-in member.
func (h *slipHandlers) addLeg(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	leg, valid := h.legFromForm(w, r, slip.ID)
	if !valid {
		return
	}

	created, err := h.deps.Slips.AddLeg(r.Context(), user.ID, leg)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.PostForm.Get("from") {
	case "board":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pickPairRow(r.Context(), slip, created, true))
		return
	case "market":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pickMarketPairRow(r.Context(), slip, created, true))
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(created.GameID))
		return
	case "pick":
		data, err := h.pickPageData(r.Context(), slip, parsePickState(r, slip, h.deps.now()))
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
		h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
		return
	case "signals":
		h.renderSignalsAddedLeg(w, r, slip, created)
		return
	case "search":
		w.Header().Set(
			"Hx-Trigger",
			`{"search-leg-added": true, "tray-updated": true, "slip-updated": true, "board-updated": true}`,
		)
		w.WriteHeader(http.StatusOK)
		return
	case "research":
		w.Header().Set("Hx-Trigger", "slip-updated")
		target := safeReturnPath(r.PostForm.Get("return"))
		if target == "" {
			target = "/build"
		}
		h.redirect(w, r, target)
		return
	}
	// Tell the browser the bottom sheet can close now that the leg landed.
	w.Header().Set("Hx-Trigger", "leg-saved")
	if r.PostForm.Get("quick") != "" {
		h.renderPartial(w, "leg-added", LegAddedView{Selection: created.Selection})
		return
	}
	h.renderPanel(w, r, slip)
}

// addLegsBatch atomically adds a combo of legs from indexed form fields
// (legs[0][...], legs[1][...], ...), skipping selections already on the
// viewer's slip and refusing when remaining capacity is insufficient.
func (h *slipHandlers) addLegsBatch(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	legs, valid := h.legsFromBatchForm(w, r, slip.ID)
	if !valid {
		return
	}

	if _, err := h.deps.Slips.AddLegs(r.Context(), user.ID, slip.ID, legs); err != nil {
		h.respondError(w, err)
		return
	}

	switch r.PostForm.Get("from") {
	case "board", "pick":
		data, err := h.pickPageData(r.Context(), slip, parsePickState(r, slip, h.deps.now()))
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
		h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
		return
	case "dock":
		dock, err := h.pickDockData(r.Context(), slip)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated, slip-updated")
		h.renderPartial(w, "pick-dock", dock)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	h.renderPanel(w, r, slip)
}

// updateLeg saves the pick fields of an existing leg.
func (h *slipHandlers) updateLeg(w http.ResponseWriter, r *http.Request) {
	existing, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	leg, valid := h.legFromForm(w, r, existing.SlipID)
	if !valid {
		return
	}
	leg.ID = existing.ID

	updated, err := h.deps.Slips.UpdateLeg(r.Context(), user.ID, leg)
	if err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), existing.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.PostForm.Get("from") {
	case "board", "market":
		trigger := "tray-updated"
		if !sameBoardLine(existing, updated) {
			// The swapped-out line is still on screen. Refresh the board so it
			// does not keep a delete button for a leg that moved away.
			trigger = "tray-updated, board-updated"
		}
		w.Header().Set("Hx-Trigger", trigger)
		if r.PostForm.Get("from") == "market" {
			h.renderPartial(w, "pick-line-group", h.pickMarketPairRow(r.Context(), slip, updated, true))
		} else {
			h.renderPartial(w, "pick-line-group", h.pickPairRow(r.Context(), slip, updated, true))
		}
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(updated.GameID))
		return
	case "tray":
		dock, err := h.pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated")
		h.renderPartial(w, "pick-tray", dock)
		return
	}
	w.Header().Set("Hx-Trigger", "leg-saved")
	h.renderPanel(w, r, slip)
}

// setLegResult grades one leg by hand. Any slip member can set any leg's
// result, and the refreshed panel shows the recomputed slip.
func (h *slipHandlers) setLegResult(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	result := parlay.Result(strings.ToUpper(strings.TrimSpace(r.PostForm.Get("result"))))
	slip, err := h.deps.Slips.SetLegResult(r.Context(), user.ID, leg.ID, result)
	if err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// voteLeg records the signed-in member's vote on someone else's leg. Up, down,
// and clear refresh the panel so the tally updates without a reload.
func (h *slipHandlers) voteLeg(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	value, err := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("value")))
	if err != nil || (value != -1 && value != 0 && value != 1) {
		h.writeFormError(w, slips.ErrVoteInvalid.Error())
		return
	}
	if err := h.deps.Slips.Vote(r.Context(), user.ID, leg.ID, value); err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// deleteLeg removes one leg.
func (h *slipHandlers) deleteLeg(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.DeleteLeg(r.Context(), user.ID, leg.ID); err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.URL.Query().Get("from") {
	case "tray":
		dock, err := h.pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated")
		h.renderPartial(w, "pick-tray", dock)
		return
	case "board":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pickPairRow(r.Context(), slip, leg, false))
		return
	case "market":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pickMarketPairRow(r.Context(), slip, leg, false))
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(leg.GameID))
		return
	}
	h.renderPanel(w, r, slip)
}

// renderPickDetailSwap refreshes #pick-detail after a pick-board mutation in
// grouped/grade mode without touching the slate or triggering external refreshes.
func (h *slipHandlers) renderPickDetailSwap(
	w http.ResponseWriter,
	r *http.Request,
	slip db.Slip,
	fallbackGameID string,
) {
	state := parsePickState(r, slip, h.deps.now())
	if state.GameID == "" {
		state.GameID = fallbackGameID
	}
	detail, ok, err := h.pickDetailData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
	if !ok {
		h.renderPartialCtx(r.Context(), w, "pick-detail-empty", nil)
		return
	}
	detail.OOB = true
	h.renderPartialCtx(r.Context(), w, "pick-detail", detail)
}

// finalize moves an OPEN slip to LOCKED once every member has all legs.
func (h *slipHandlers) finalize(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	wasOpen := slip.Status == db.SlipOpen
	if err := h.deps.Slips.Finalize(r.Context(), user.ID, slip.ID); err != nil {
		h.respondError(w, err)
		return
	}
	updated, err := h.deps.Store.SlipByID(r.Context(), slip.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if h.deps.Refresh != nil && wasOpen && updated.Status == db.SlipLocked {
		h.deps.Refresh.KickSlipExportEnrich(r.Context(), updated.ID)
	}
	// Refresh sibling partials (#slip-activity, #slip-share-card) when
	// #slip-panel swaps to the unified locked card, even without an SSE stream.
	w.Header().Set("Hx-Trigger", "slip-updated")
	h.renderPanel(w, r, updated)
}

// reopen moves a LOCKED slip back to OPEN so members can edit picks.
func (h *slipHandlers) reopen(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.Reopen(r.Context(), user.ID, slip.ID); err != nil {
		h.respondError(w, err)
		return
	}
	updated, err := h.deps.Store.SlipByID(r.Context(), slip.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if r.FormValue("redirect") == "manage" {
		h.redirect(w, r, fmt.Sprintf("/slips/%d/manage", slip.ID))
		return
	}
	// Refresh sibling partials (#slip-activity, #slip-share-card) when
	// #slip-panel returns to OPEN, without waiting on SSE.
	w.Header().Set("Hx-Trigger", "slip-updated")
	h.renderPanel(w, r, updated)
}

// setReady toggles whether the signed-in member is ready on an unrevealed
// Versus slip.
func (h *slipHandlers) setReady(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	readyVal := strings.TrimSpace(r.FormValue("ready"))
	ready := readyVal == "1" || strings.EqualFold(readyVal, "true")
	if err := h.deps.Slips.SetReady(r.Context(), user.ID, slip.ID, ready); err != nil {
		h.respondError(w, err)
		return
	}
	updated, err := h.deps.Store.SlipByID(r.Context(), slip.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	h.renderPanel(w, r, updated)
}

// setPlaced toggles whether the signed-in member has placed the finalized slip.
func (h *slipHandlers) setPlaced(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	placedVal := strings.TrimSpace(r.FormValue("placed"))
	placed := placedVal == "1" || strings.EqualFold(placedVal, "true")
	if err := h.deps.Slips.SetPlaced(r.Context(), user.ID, slip.ID, placed); err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.exportView(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	trigger := "slip-updated"
	if placed {
		_, hasWager, err := h.deps.Store.WagerForUser(r.Context(), slip.ID, user.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if !hasWager {
			b, err := json.Marshal(map[string]any{
				"slip-updated": true,
				"wager-prompt": map[string]any{"slipId": slip.ID},
			})
			if err != nil {
				h.serverError(w, err)
				return
			}
			trigger = string(b)
		}
	}
	w.Header().Set("Hx-Trigger", trigger)
	h.renderPartial(w, "slip-export", view)
}

// events serves the slip's SSE stream.
func (h *slipHandlers) events(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if slip.Status == db.SlipGraded {
		header := w.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "event: bye\ndata: {}\n\n")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		return
	}
	if h.deps.Stream == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	// Only an open slip's pick board asks for the pre-game odds tick: its lines
	// can still change, and the board already holds this stream open. Locked
	// slips and the slip page never spend Parlay API credits this way.
	opts := live.ServeSlipOptions{
		PreGameOdds: slip.Status.IsEditable() && r.URL.Query().Get("mode") == "pick",
	}
	h.deps.Stream.ServeSlipWithOptions(w, r, slip.ID, slip.WeekID, opts)
}

// profile shows the signed-in person's home book and group members.
func (h *slipHandlers) profile(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	members, err := h.deps.Store.GroupMembers(r.Context(), group.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	page := h.pageWithTab(r, "Profile", "")
	page.Back = backLink("/")
	memberViews := make([]ProfileMember, 0, len(members))
	for _, member := range members {
		memberViews = append(memberViews, ProfileMember{
			ID:     member.ID,
			Name:   member.Name,
			Avatar: NewUser(member),
			Active: member.Active,
			Self:   member.ID == user.ID,
		})
	}

	homeBook := ""
	if user.HomeBook != nil {
		homeBook = normalizeSelectableHomeBook(*user.HomeBook)
	}
	bankrollCard := BankrollProfileCard{}
	if h.deps.Bankroll != nil {
		summary, err := h.deps.Bankroll.Summary(r.Context(), user.ID, h.deps.now())
		if err != nil {
			h.serverError(w, err)
			return
		}
		bankrollCard = newBankrollProfileCard(summary)
	}
	card := PushCard{}
	if h.deps.Push.Enabled() {
		card.Enabled = true
		card.PublicKey = h.deps.Push.PublicKey()
		prefs, err := h.deps.Store.NotificationPrefs(r.Context(), user.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		for _, alert := range push.AlertTypes {
			card.Alerts = append(card.Alerts, newNotificationSwitch(alert, alert.Enabled(prefs)))
		}
	}
	h.renderPage(w, "profile", ProfilePage{
		Page:         page,
		HomeBook:     homeBook,
		Members:      memberViews,
		Push:         card,
		BankrollCard: bankrollCard,
	})
}

// updateProfile saves the home book.
func (h *slipHandlers) updateProfile(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	homeBook, valid := validateHomeBook(r.PostForm.Get("home_book"))
	if !valid {
		h.writeFormError(w, "Choose DraftKings, FanDuel, or No preference.")
		return
	}
	var book *string
	if homeBook != "" {
		book = &homeBook
	}
	if _, err := h.deps.Store.SetUserHomeBook(r.Context(), user.ID, book); err != nil {
		h.serverError(w, err)
		return
	}
	h.redirect(w, r, "/me")
}

// validateHomeBook accepts "", "draftkings", or "fanduel" (case-insensitive).
func validateHomeBook(raw string) (string, bool) {
	key := db.NormalizeBook(raw)
	switch key {
	case "", "draftkings", "fanduel":
		return key, true
	default:
		return "", false
	}
}

// normalizeSelectableHomeBook maps legacy unknown keys to "" so the Profile
// selector falls back to "No preference" on display.
func normalizeSelectableHomeBook(raw string) string {
	key, ok := validateHomeBook(raw)
	if !ok {
		return ""
	}
	return key
}

// toggleActive turns a group member on or off. An empty value toggles.
func (h *slipHandlers) toggleActive(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	targetID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	member, err := h.deps.Store.IsMember(r.Context(), group.ID, targetID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	target, err := h.deps.Store.UserByID(r.Context(), targetID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	active, valid := parseActive(r.PostForm.Get("active"), target.Active)
	if !valid {
		h.writeFormError(w, "Active must be on or off.")
		return
	}
	if target.ID == user.ID && !active {
		h.writeFormError(w, "You can't turn yourself off.")
		return
	}
	if _, err := h.deps.Store.SetUserActive(r.Context(), target.ID, active); err != nil {
		h.serverError(w, err)
		return
	}
	h.redirect(w, r, "/me")
}

// renderSlip writes the full Slip tab for slip.
func (h *slipHandlers) renderSlip(
	w http.ResponseWriter,
	r *http.Request,
	page Page,
	slip db.Slip,
) {
	dbStart := time.Now()
	if week, err := h.deps.Store.WeekByID(r.Context(), slip.WeekID); err == nil {
		page.WeekLabel = weekLabel(week)
	}
	AddDBTiming(r.Context(), time.Since(dbStart))
	data, err := h.slipView(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	export, err := h.exportView(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	data.Page = page
	data.Export = export
	h.renderPageCtx(r.Context(), w, "slip", data)
}

// siblingSlips returns the sibling slips for the switcher when a group has multiple
// slips in the week. If 1 or 0 slips exist, it returns nil.
func (h *slipHandlers) siblingSlips(
	ctx context.Context,
	current slips.View,
	viewerID int64,
	now time.Time,
) ([]SiblingSlipView, error) {
	slip := current.Slip
	groupSlips, err := h.deps.Store.SlipsForWeek(ctx, slip.GroupID, slip.WeekID)
	if err != nil {
		return nil, err
	}
	if len(groupSlips) <= 1 {
		return nil, nil
	}

	others := make([]db.Slip, 0, len(groupSlips)-1)
	for _, other := range groupSlips {
		if other.ID != slip.ID {
			others = append(others, other)
		}
	}
	viewsByID := map[int64]slips.View{slip.ID: current}
	if len(others) > 0 {
		otherViews, err := slips.LoadViews(
			ctx,
			h.deps.Store,
			others,
			viewerID,
			now,
			map[int64][]db.Game{slip.WeekID: current.WeekGames},
		)
		if err != nil {
			return nil, err
		}
		for _, view := range otherViews {
			viewsByID[view.Slip.ID] = view
		}
	}

	views := make([]SiblingSlipView, 0, len(groupSlips))
	for _, other := range groupSlips {
		view := viewsByID[other.ID]
		views = append(views, SiblingSlipView{
			ID:      other.ID,
			Name:    other.Name,
			Current: other.ID == slip.ID,
			Summary: siblingSummary(other, view.Members, view.LegCount, viewerID),
		})
	}
	return views, nil
}

// siblingSummary formats a short status for a slip in the sibling switcher
// (e.g., "Locked", "1/2 Picks", "Won").
func siblingSummary(
	slip db.Slip,
	members []slips.MemberState,
	legCount int,
	viewerID int64,
) string {
	if slip.Status == db.SlipGraded {
		switch slip.Result {
		case parlay.Won:
			return "Won"
		case parlay.Lost:
			return "Lost"
		case parlay.Push, parlay.Void:
			return "Push"
		default:
			return "Graded"
		}
	}
	if slip.Status == db.SlipLocked {
		return "Locked"
	}

	var viewerMember *slips.MemberState
	for i := range members {
		if members[i].User.ID == viewerID {
			viewerMember = &members[i]
		}
	}
	if viewerMember != nil {
		return fmt.Sprintf("%d/%d Picks", viewerMember.LegCount, slip.LegsPerMember)
	}

	totalNeeded := slips.TargetLegs(len(members), slip.LegsPerMember, legCount)
	return fmt.Sprintf("%d/%d Picks", legCount, totalNeeded)
}

// renderPanel writes the slip panel partial for slip.
func (h *slipHandlers) renderPanel(w http.ResponseWriter, r *http.Request, slip db.Slip) {
	page, err := h.slipPageData(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if (slip.Status == db.SlipLocked || slip.Mode.IsVersus()) && !page.LiveMode {
		export, err := h.exportView(r.Context(), slip)
		if err != nil {
			h.serverError(w, err)
			return
		}
		page.Export = export
	}
	h.renderPartialCtx(r.Context(), w, "slip-panel", page)
}

// defaultSlateScopeOptions returns the available slate scopes for creating a slip.
func defaultSlateScopeOptions(selected string) []SlateScopeOption {
	if selected == "" {
		selected = string(db.SlateScopeSundayMain)
	}
	scopes := []db.SlateScope{
		db.SlateScopeSundayMain,
		db.SlateScopeThursday,
		db.SlateScopeWeekend,
		db.SlateScopeFullWeek,
	}
	options := make([]SlateScopeOption, len(scopes))
	for i, scope := range scopes {
		options[i] = SlateScopeOption{
			Value:    string(scope),
			Label:    scope.Label(),
			Selected: selected == string(scope),
		}
	}
	return options
}

// renderCreate shows the create form, filling defaults from the previous slip.
func (h *slipHandlers) renderCreate(
	w http.ResponseWriter,
	r *http.Request,
	page Page,
	user db.User,
	group db.Group,
	upcoming []db.Week,
	week *db.Week,
	form *SlipCreateView,
) {
	var selectedGames map[string]bool
	if form != nil {
		selectedGames = make(map[string]bool, len(form.SelectedGameIDs))
		for _, id := range form.SelectedGameIDs {
			selectedGames[id] = true
		}
	}
	create, err := h.createView(r.Context(), user, group, upcoming, week, selectedGames)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if week != nil {
		page.WeekLabel = weekLabel(*week)
	}
	page.Back = backLink(groupWeekHref(group.ID))
	if form != nil {
		if form.Mode != "" {
			create.Mode = form.Mode
		}
		if form.SlipMode != "" {
			create.SlipMode = form.SlipMode
		}
		if form.ChanceRule != "" {
			create.ChanceRule = form.ChanceRule
		}
		create.ChanceMinPct = form.ChanceMinPct
		create.ChanceMaxPct = form.ChanceMaxPct
		create.WeekID = form.WeekID
		create.Name = form.Name
		if form.SlateScope != "" {
			create.SlateScope = form.SlateScope
		}
		create.LegsPerMember = form.LegsPerMember
		create.Error = form.Error
		if form.Selected != nil {
			chosen := make(map[int64]bool, len(form.Selected))
			for _, id := range form.Selected {
				chosen[id] = true
			}
			for i := range create.Members {
				create.Members[i].Selected = chosen[create.Members[i].ID]
			}
		}
	} else {
		if r.URL.Query().Get("mode") == "recurring" {
			create.Mode = "recurring"
		}
		if r.URL.Query().Get("slip_mode") == "versus" && !create.Solo {
			create.SlipMode = string(db.SlipModeVersus)
		}
		reqScope := r.URL.Query().Get("slate_scope")
		if reqScope == "" {
			reqScope = r.URL.Query().Get("scope")
		}
		if db.SlateScope(reqScope).ValidForSchedule() {
			create.SlateScope = reqScope
		}
	}
	if create.Solo {
		create.SlipMode = string(db.SlipModeCoOp)
		create.ChanceRule = string(db.ChanceRuleNone)
		create.ChanceMinPct = ""
		create.ChanceMaxPct = ""
	}
	var currentRules db.VersusRules
	if parsed, err := parseVersusFormRules(create.ChanceRule, create.ChanceMinPct, create.ChanceMaxPct); err == nil {
		currentRules = parsed
	} else {
		currentRules.ChanceRule = db.ChanceRule(create.ChanceRule)
	}
	create.VersusPresets = versusPresetOptions(currentRules)
	create.SlateScopes = defaultSlateScopeOptions(create.SlateScope)
	if form != nil && form.Error != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		html, err := h.deps.Renderer.Render("slip", SlipPage{Page: page, Creating: true, Create: create})
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write(html)
		return
	}
	h.renderPage(w, "slip", SlipPage{Page: page, Creating: true, Create: create})
}

// createView builds the create form's upcoming weeks, games, defaults, and member checklist.
func (h *slipHandlers) createView(
	ctx context.Context,
	user db.User,
	group db.Group,
	weeks []db.Week,
	week *db.Week,
	selectedGames map[string]bool,
) (SlipCreateView, error) {
	options := make([]WeekOption, 0, len(weeks))
	for _, known := range weeks {
		options = append(options, WeekOption{ID: known.ID, Label: weekOptionLabel(known)})
	}

	members, err := h.deps.Store.Members(ctx, group.ID)
	if err != nil {
		return SlipCreateView{}, err
	}
	memberOptions := make([]MemberOption, 0, len(members))
	for _, member := range members {
		memberOptions = append(memberOptions, MemberOption{
			ID:       member.ID,
			Name:     member.Name,
			Selected: member.ID == user.ID,
		})
	}

	view := SlipCreateView{
		Weeks:         options,
		Mode:          "one_off",
		SlipMode:      string(db.SlipModeCoOp),
		ChanceRule:    string(db.ChanceRuleNone),
		SlateScope:    string(db.SlateScopeSundayMain),
		LegsPerMember: slips.DefaultLegsPerMember,
		Members:       memberOptions,
		Solo:          len(memberOptions) == 1,
	}
	if week == nil {
		return view, nil
	}

	view.WeekID = week.ID
	view.Name = weekLabel(*week)
	defaults, err := slips.CreateDefaults(ctx, h.deps.Store, group.ID, week.ID)
	if err != nil {
		return SlipCreateView{}, err
	}
	view.LegsPerMember = defaults.LegsPerMember
	if len(defaults.MemberIDs) > 0 {
		selected := make(map[int64]bool, len(defaults.MemberIDs))
		for _, id := range defaults.MemberIDs {
			selected[id] = true
		}
		for i := range view.Members {
			view.Members[i].Selected = selected[view.Members[i].ID]
		}
	}
	existing, err := h.deps.Store.SlipsForWeek(ctx, group.ID, week.ID)
	if err != nil {
		return SlipCreateView{}, err
	}
	view.HasExistingSlips = len(existing) > 0
	view.Name = nextSlipName(existing, view.Name)

	allGames, err := h.deps.Store.GamesForWeek(ctx, week.ID)
	if err != nil {
		return SlipCreateView{}, err
	}
	view.Games, view.Shortcuts, view.SelectedGames = buildCreateGames(allGames, h.deps.now(), selectedGames)
	return view, nil
}

// buildCreateGames filters to upcoming games, computes weekday shortcuts in
// Eastern time, and pre-selects Sunday games (or all games when none are Sunday).
func buildCreateGames(
	allGames []db.Game,
	now time.Time,
	explicit map[string]bool,
) ([]CreateGameOption, []SlateShortcut, int) {
	upcoming := make([]db.Game, 0, len(allGames))
	hasDay := make(map[string]bool)
	for _, g := range allGames {
		if !now.Before(g.Kickoff) {
			continue
		}
		upcoming = append(upcoming, g)
		day := strings.ToLower(g.Kickoff.In(tz.Eastern).Weekday().String())
		hasDay[day] = true
	}

	options := make([]CreateGameOption, 0, len(upcoming))
	selectedCount := 0
	for _, g := range upcoming {
		day := strings.ToLower(g.Kickoff.In(tz.Eastern).Weekday().String())
		var sel bool
		switch {
		case explicit != nil:
			sel = explicit[g.ID]
		case hasDay["sunday"]:
			sel = day == "sunday"
		default:
			sel = true
		}
		if sel {
			selectedCount++
		}
		options = append(options, CreateGameOption{
			ID:         g.ID,
			AwayTeam:   g.AwayTeam,
			HomeTeam:   g.HomeTeam,
			KickoffISO: g.Kickoff.UTC().Format(time.RFC3339),
			Day:        day,
			Selected:   sel,
		})
	}

	dayOrder := []struct {
		key   string
		label string
	}{
		{"sunday", "All Sunday"},
		{"thursday", "All Thursday"},
		{"monday", "All Monday"},
		{"saturday", "All Saturday"},
		{"friday", "All Friday"},
	}
	shortcuts := make([]SlateShortcut, 0, len(dayOrder)+2)
	for _, d := range dayOrder {
		if hasDay[d.key] {
			shortcuts = append(shortcuts, SlateShortcut{Key: d.key, Label: d.label})
		}
	}
	if len(options) > 0 {
		shortcuts = append(shortcuts,
			SlateShortcut{Key: "all", Label: "All games"},
			SlateShortcut{Key: "clear", Label: "Clear"},
		)
	}
	return options, shortcuts, selectedCount
}

// nextSlipName appends " #2", " #3" until the name is free in the week.
func nextSlipName(groupSlips []db.Slip, base string) string {
	used := make(map[string]bool, len(groupSlips))
	for _, slip := range groupSlips {
		used[slip.Name] = true
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s #%d", base, n)
		if !used[candidate] {
			return candidate
		}
	}
}

// renderCreateError answers 422 with the error message for HTMX, or re-renders
// the form with 422 for standard requests.
func (h *slipHandlers) renderCreateError(
	w http.ResponseWriter,
	r *http.Request,
	user db.User,
	group db.Group,
	message string,
) {
	if isHTMX(r) {
		h.writeFormError(w, message)
		return
	}
	page := h.page(r, "New slip")
	upcoming, err := h.deps.Store.UpcomingWeeks(r.Context(), h.deps.now())
	if err != nil {
		h.serverError(w, err)
		return
	}
	var week *db.Week
	if id, ok := parseID(r.PostForm.Get("week_id")); ok {
		for i := range upcoming {
			if upcoming[i].ID == id {
				week = &upcoming[i]
				break
			}
		}
	}
	mode := r.PostForm.Get("mode")
	if mode != "recurring" {
		mode = "one_off"
	}
	form := &SlipCreateView{
		Mode:            mode,
		SlipMode:        strings.TrimSpace(r.PostForm.Get("slip_mode")),
		ChanceRule:      strings.TrimSpace(r.PostForm.Get("chance_rule")),
		ChanceMinPct:    strings.TrimSpace(r.PostForm.Get("chance_min_pct")),
		ChanceMaxPct:    strings.TrimSpace(r.PostForm.Get("chance_max_pct")),
		WeekID:          weekIDFromForm(r),
		Name:            r.PostForm.Get("name"),
		SlateScope:      r.PostForm.Get("slate_scope"),
		LegsPerMember:   slips.DefaultLegsPerMember,
		SelectedGameIDs: r.PostForm["game_id"],
		Error:           message,
	}
	if form.SlateScope == "" {
		form.SlateScope = r.PostForm.Get("scope")
	}
	if raw := r.PostForm.Get("legs_per_member"); raw != "" {
		if legs, err := strconv.Atoi(raw); err == nil {
			form.LegsPerMember = legs
		}
	}
	for _, raw := range r.PostForm["member_id"] {
		if id, ok := parseID(raw); ok {
			form.Selected = append(form.Selected, id)
		}
	}
	h.renderCreate(w, r, page, user, group, upcoming, week, form)
}

// slipView loads and shapes one slip for the panel.
func (h *slipHandlers) slipView(
	ctx context.Context,
	slip db.Slip,
) (SlipPage, error) {
	return h.slipPageData(ctx, slip)
}

type slipPageOptions struct {
	includeExtras bool
	hidePlacement bool
	from          string
}

func slipPageFrom(slipID int64, from string) string {
	if from != "" {
		return from
	}
	return fmt.Sprintf("/slips/%d", slipID)
}

// slipPageData loads the slip's members, legs, and activity.
func (h *slipHandlers) slipPageData(ctx context.Context, slip db.Slip) (SlipPage, error) {
	return h.buildSlipPage(ctx, slip, slipPageOptions{includeExtras: true})
}

// shareCardData loads only the slip data rendered by the slip-share-card partial,
// skipping activity, votes, sibling slips, and share-token creation.
func (h *slipHandlers) shareCardData(ctx context.Context, slip db.Slip) (SlipPage, error) {
	page, err := h.buildSlipPage(ctx, slip, slipPageOptions{
		includeExtras: false,
		hidePlacement: true,
	})
	if err != nil {
		return SlipPage{}, err
	}
	stripSlipReasoning(page.Slip)
	return page, nil
}

type slipPageExtras struct {
	activity           []ActivityView
	siblings           []SiblingSlipView
	shareURL           string
	nextKickoffISO     string
	viewerHasWager     bool
	viewerWagerSummary string
}

func (h *slipHandlers) loadSlipPageExtras(
	ctx context.Context,
	include bool,
	loaded slips.View,
	entries []db.Activity,
	viewerID int64,
	now time.Time,
) (slipPageExtras, error) {
	if !include {
		return slipPageExtras{}, nil
	}
	slip := loaded.Slip
	filteredEntries := entries
	if slip.Mode.IsVersus() && !loaded.Revealed {
		filteredEntries = filterVersusActivity(entries, loaded.Members, viewerID)
	}
	extraStart := time.Now()
	siblings, err := h.siblingSlips(ctx, loaded, viewerID, now)
	if err != nil {
		return slipPageExtras{}, err
	}
	shareToken, err := h.deps.Store.EnsureSlipShareToken(ctx, slip.ID)
	if err != nil {
		return slipPageExtras{}, err
	}
	shareURL := ""
	if shareToken != "" {
		shareURL = "/s/" + shareToken
	}
	viewerHasWager, viewerWagerSummary, err := h.viewerWagerSummary(ctx, slip.ID, viewerID)
	if err != nil {
		return slipPageExtras{}, err
	}
	AddDBTiming(ctx, time.Since(extraStart))
	return slipPageExtras{
		activity:           activityViews(filteredEntries),
		siblings:           siblings,
		shareURL:           shareURL,
		nextKickoffISO:     lockedNextKickoff(slip, loaded.Games, now, loaded.LiveMode),
		viewerHasWager:     viewerHasWager,
		viewerWagerSummary: viewerWagerSummary,
	}, nil
}

type slipSnapshotArtifacts struct {
	chart      progress.SlipChart
	sparklines map[int64]progress.LegSparkline
	autopsy    progress.SweatAutopsy
}

func (h *slipHandlers) loadSlipChartsAndAutopsy(
	ctx context.Context,
	slip db.Slip,
	legs []db.Leg,
	names map[int64]string,
	eval progress.SlipEvaluation,
	showCharts bool,
) (slipSnapshotArtifacts, error) {
	wantAutopsy := slip.Status == db.SlipGraded && !slip.Mode.IsVersus() &&
		(slip.Result == parlay.Won || slip.Result == parlay.Lost) && len(legs) > 0
	if !showCharts && !wantAutopsy {
		return slipSnapshotArtifacts{}, nil
	}
	snapStart := time.Now()
	snapshots, err := h.deps.Store.LiveProbSnapshotsForSlip(ctx, slip.ID)
	if err != nil {
		return slipSnapshotArtifacts{}, err
	}
	AddDBTiming(ctx, time.Since(snapStart))

	var out slipSnapshotArtifacts
	if showCharts {
		charts := progress.BuildSlipChartsFromSnapshots(legs, eval, snapshots)
		out.chart = charts.Chart
		out.sparklines = charts.Sparklines
	}
	if wantAutopsy {
		out.autopsy = progress.BuildSweatAutopsy(slip, legs, names, snapshots)
	}
	return out, nil
}

func (h *slipHandlers) loadSlipEntriesAndVotes(
	ctx context.Context,
	slip db.Slip,
	include bool,
) ([]db.Activity, []db.LegVote, error) {
	if !include {
		return nil, nil, nil
	}
	entries, err := h.deps.Store.ActivityForSlip(ctx, slip.ID)
	if err != nil {
		return nil, nil, err
	}
	votes, err := h.deps.Store.VotesForSlip(ctx, slip.ID)
	if err != nil {
		return nil, nil, err
	}
	return entries, votes, nil
}

func (h *slipHandlers) slipWeekOdds(ctx context.Context, weekID int64, legs []db.Leg) ([]db.Odds, error) {
	if len(legs) == 0 {
		return nil, nil
	}
	oddsStart := time.Now()
	weekOdds, err := h.deps.Store.OddsForWeek(ctx, weekID)
	AddDBTiming(ctx, time.Since(oddsStart))
	if err != nil {
		return nil, err
	}
	return weekOdds, nil
}

// slipLegMovements builds the shared line-movement view for each visible leg.
// Open slips also load first-seen opening quotes so the detail disclosure can
// name where the line opened.
func (h *slipHandlers) slipLegMovements(
	ctx context.Context,
	slip db.Slip,
	legs []db.Leg,
	weekOdds []db.Odds,
	snapshots map[int64]db.LegPlacementSnapshot,
	homeBook, from string,
) (map[int64]*LineMovementView, error) {
	if len(legs) == 0 {
		return nil, nil
	}
	if slip.Status != db.SlipOpen && slip.Status != db.SlipLocked {
		return nil, nil
	}
	var opening []db.Odds
	includeOpening := slip.Status == db.SlipOpen
	if includeOpening && h.deps.Store != nil && slip.WeekID > 0 {
		loaded, err := h.deps.Store.FirstSeenOddsForWeek(ctx, slip.WeekID)
		if err != nil {
			return nil, err
		}
		opening = loaded
	}
	movements := buildLegMovementViews(
		legs, weekOdds, opening, snapshots, homeBook, includeOpening,
	)
	for _, movement := range movements {
		movement.From = from
	}
	return movements, nil
}

func (h *slipHandlers) slipLegHits(
	ctx context.Context,
	slip db.Slip,
	legs []db.Leg,
	reports []analyzer.LegReport,
) map[int64]analyzer.HitChance {
	if slip.Status == db.SlipGraded {
		return settledLegHits(
			legs,
			cachedLegSummaries(ctx, h.deps.Store, h.deps.ReplayCache, slip),
		)
	}
	return reviewLegHits(reports)
}

func slipCombinedPriceChance(
	american int,
	hasOdds bool,
	legs []db.Leg,
	hits map[int64]analyzer.HitChance,
	liveMode, settled, liveShow bool,
) PriceChanceView {
	view := newPriceChanceView(american, analyzer.HitChance{})
	if !hasOdds {
		return view
	}
	chance := analyzer.HitChance{}
	if !liveMode && (!settled || !liveShow) {
		chance = combineLegHitsForOdds(legs, hits)
		if chance.Percent == "" {
			chance = analyzer.HitChanceFromPrice(american)
		}
	}
	view = newPriceChanceView(american, chance).withPriceSuffix("combined")
	view.Class = "font-semibold text-surface-ink"
	if settled {
		view = view.withPreGame()
	}
	return view
}

// showsSlipPairs reports whether the open or pre-kickoff locked layout should
// carry the lazy same-game pair readout slot.
func showsSlipPairs(
	slip db.Slip,
	open, liveMode, isVersusLobby, revealed bool,
	versusBoard *VersusBoardView,
) bool {
	if liveMode || isVersusLobby {
		return false
	}
	if !open && slip.Status != db.SlipLocked {
		return false
	}
	if slip.Mode.IsVersus() && revealed && versusBoard != nil {
		return false
	}
	return true
}

func (h *slipHandlers) buildSlipPage(ctx context.Context, slip db.Slip, opts slipPageOptions) (SlipPage, error) {
	user, hasUser := h.user(ctx)
	now := h.deps.now()
	dbStart := time.Now()
	loaded, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	if err != nil {
		return SlipPage{}, err
	}
	groupMembers, err := h.deps.Store.Members(ctx, slip.GroupID)
	if err != nil {
		return SlipPage{}, err
	}
	members := slipMemberRows(loaded.Members)
	displayMode, rulesSummary := slipModePresentation(slip, len(groupMembers), len(members))
	allWeekGames := loaded.WeekGames
	games := loaded.Games

	entries, votes, err := h.loadSlipEntriesAndVotes(ctx, slip, opts.includeExtras)
	if err != nil {
		return SlipPage{}, err
	}

	names, owners, viewerIsMember := slipMemberIndex(members, user.ID, hasUser)
	AddDBTiming(ctx, time.Since(dbStart))

	open := slip.Status == db.SlipOpen
	revealed := loaded.Revealed
	isVersusLobby := slip.Mode.IsVersus() && open && !revealed
	viewerID := user.ID
	visibleLegs := loaded.Visible
	next := loaded.Next
	liveMode := loaded.LiveMode
	from := slipPageFrom(slip.ID, opts.from)

	sigStart := time.Now()
	reviewed := analyzer.ReviewSlipFromStore(ctx, h.deps.Store, now, slip.WeekID, games, visibleLegs, names)
	AddDBTiming(ctx, time.Since(sigStart))
	mediaStart := time.Now()
	media, err := h.legMedia(ctx, visibleLegs, allWeekGames)
	if err != nil {
		return SlipPage{}, err
	}
	AddDBTiming(ctx, time.Since(mediaStart))
	visuals := legVisualsFor(visibleLegs, media)
	review := slipReviewViewFor(
		reviewed, visibleLegs, loaded.Mine, names, visuals, from, slip.Mode.IsVersus(),
	)
	homeBook := ""
	if hasUser && user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	var splitLines map[int64]*SplitLineParts
	if open && len(visibleLegs) > 0 {
		splitLines, err = h.slipSplitLinesForLegs(
			ctx,
			slip.WeekID,
			allWeekGames,
			games,
			visibleLegs,
			viewerID,
			homeBook,
			now,
		)
		if err != nil {
			return SlipPage{}, err
		}
		for _, split := range splitLines {
			split.From = from
		}
	}
	var votesByLeg map[int64]VoteView
	if opts.includeExtras && !slip.Mode.IsVersus() {
		votesByLeg = voteViews(votes, viewerID)
	}
	weekOdds, err := h.slipWeekOdds(ctx, slip.WeekID, visibleLegs)
	if err != nil {
		return SlipPage{}, err
	}
	snapshots := loaded.PlacementSnapshots
	if opts.hidePlacement {
		snapshots = nil
	}
	movements, err := h.slipLegMovements(
		ctx, slip, visibleLegs, weekOdds, snapshots, homeBook, from,
	)
	if err != nil {
		return SlipPage{}, err
	}
	slipEval := progress.NewWeek(allWeekGames, weekOdds).Evaluate(visibleLegs)
	legProgs, slipProg := slipEval.Legs, slipEval.Slip
	snapArtifacts, err := h.loadSlipChartsAndAutopsy(
		ctx,
		slip,
		visibleLegs,
		names,
		slipEval,
		!isVersusLobby && (slipProg.Show || liveMode),
	)
	if err != nil {
		return SlipPage{}, err
	}
	slipChart, legSparklines, autopsy := snapArtifacts.chart, snapArtifacts.sparklines, snapArtifacts.autopsy
	settled := slip.Status == db.SlipGraded
	legHits := h.slipLegHits(ctx, slip, visibleLegs, reviewed.Review.Legs)
	autopsyView := SlipAutopsyView{SweatAutopsy: autopsy}
	if autopsy.DecidingPrice != 0 {
		autopsyView.DecidingPriceChance = newPriceChanceView(
			autopsy.DecidingPrice,
			legHits[autopsy.DecidingLegID],
		).withPreGame()
	}
	legsByUser := legViews(
		slip.ID,
		visibleLegs,
		names,
		owners,
		review.Legs,
		legHits,
		settled,
		media,
		open,
		liveMode,
		hasUser,
		viewerIsMember,
		viewerID,
		votesByLeg,
		legProgs,
		legSparklines,
		splitLines,
		movements,
		now,
		slip.Status,
	)
	attachLegSymbols(legsByUser, review)

	placedCount, reopenConfirm, memberViews := buildSlipMemberViews(members, legsByUser, hasUser, viewerID)
	viewerReady, viewerCanReady, viewerLegCount := applyVersusMemberState(loaded.Members, memberViews)
	readyCount := countReadyMembers(memberViews)
	revealISO, revealLabel := slipRevealTime(slip, allWeekGames)

	boardGroups, err := h.loadSlipBoardGroups(
		ctx,
		slip,
		members,
		memberViews,
		visibleLegs,
		allWeekGames,
		media,
		legsByUser,
		legProgs,
		viewerID,
		hasUser,
		revealed,
		liveMode,
	)
	if err != nil {
		return SlipPage{}, err
	}
	lockedGames := boardGroups.lockedGames
	liveGames := boardGroups.liveGames
	liveUpdatedISO := boardGroups.liveUpdatedISO
	liveUpdatedLabel := boardGroups.liveUpdatedLabel
	versusBoard := boardGroups.versusBoard
	showPairs := showsSlipPairs(slip, open, liveMode, isVersusLobby, revealed, versusBoard)

	extras, err := h.loadSlipPageExtras(
		ctx,
		opts.includeExtras,
		loaded,
		entries,
		viewerID,
		now,
	)
	if err != nil {
		return SlipPage{}, err
	}
	activity := extras.activity
	siblings := extras.siblings
	shareURL := extras.shareURL
	nextKickoffISO := extras.nextKickoffISO
	viewerHasWager := extras.viewerHasWager
	viewerWagerSummary := extras.viewerWagerSummary

	procStart := time.Now()
	processOutcome := h.slipProcessOutcome(ctx, slip)
	AddDBTiming(ctx, time.Since(procStart))

	combinedAmerican, combinedOdds, combinedDecimal, combinedRawDecimal, hasCombinedOdds := slipCombinedOdds(
		visibleLegs,
	)
	combinedProfitPreview, err := h.slipProfitPreview(
		ctx, viewerID, hasCombinedOdds, liveMode, slip.Status, combinedRawDecimal,
	)
	if err != nil {
		return SlipPage{}, err
	}
	breakdown := buildSlipCompounding(
		slip.Status, liveMode, reviewed.Legs, reviewed.Review, memberViews, lockedGames, visibleLegs, viewerID,
	)

	liveView := slipLiveView(slipProg, liveMode)
	liveView.Chart = slipChartView(slipProg, slipChart)
	combinedPriceChance := slipCombinedPriceChance(
		combinedAmerican,
		hasCombinedOdds,
		visibleLegs,
		legHits,
		liveMode,
		settled,
		liveView.Show,
	)

	view := &SlipView{
		ID:                    slip.ID,
		WeekID:                slip.WeekID,
		Name:                  slip.Name,
		ScopeBadge:            scopeBadge(slip),
		DisplayMode:           string(displayMode),
		Mode:                  modePresentation(displayMode),
		IsVersus:              displayMode == slips.DisplayModeVersus,
		IsVersusLobby:         isVersusLobby,
		IsSinglePlayer:        displayMode == slips.DisplayModeSinglePlayer,
		Revealed:              revealed,
		RulesSummary:          rulesSummary,
		RevealISO:             revealISO,
		RevealLabel:           revealLabel,
		ViewerReady:           viewerReady,
		ViewerCanReady:        viewerCanReady,
		ViewerLegCount:        viewerLegCount,
		ViewerIsMember:        viewerIsMember,
		ReadyCount:            readyCount,
		Versus:                versusBoard,
		Status:                string(slip.Status),
		Result:                string(slip.Result),
		ProcessOutcome:        processOutcome,
		Autopsy:               autopsyView,
		LegsPerMember:         slip.LegsPerMember,
		Open:                  open,
		LiveMode:              liveMode,
		LiveUpdatedISO:        liveUpdatedISO,
		LiveUpdatedLabel:      liveUpdatedLabel,
		ShareURL:              shareURL,
		PlacedCount:           placedCount,
		MemberCount:           len(members),
		LegCount:              len(visibleLegs),
		PickedCount:           len(visibleLegs),
		TotalPicks:            len(members) * slip.LegsPerMember,
		CanReopen:             slip.Status == db.SlipLocked && !slip.Mode.IsVersus(),
		ReopenConfirm:         reopenConfirm,
		Members:               memberViews,
		LockedGames:           lockedGames,
		LiveGames:             liveGames,
		Live:                  liveView,
		HasCombinedOdds:       hasCombinedOdds,
		CombinedOdds:          combinedOdds,
		CombinedDecimal:       combinedDecimal,
		CombinedPriceChance:   combinedPriceChance,
		CombinedProfitPreview: combinedProfitPreview,
		ViewerHasWager:        viewerHasWager,
		ViewerWagerSummary:    viewerWagerSummary,
		Activity:              activity,
		Review:                review,
		ShowPairs:             showPairs,
		Breakdown:             breakdown,
		Siblings:              siblings,
	}

	if !opts.includeExtras {
		return SlipPage{
			From:     from,
			LiveMode: liveMode,
			Slip:     view,
		}, nil
	}

	var highlightsURL string
	if open && next.Step == slips.StepPick && len(games) > 0 {
		highlightsURL = fmt.Sprintf("/slips/%d/highlights", slip.ID)
	}
	nudgeStart := time.Now()
	slumpNudge := h.loadSlumpNudge(ctx, slip, loaded.LegCount, highlightsURL != "")
	AddDBTiming(ctx, time.Since(nudgeStart))
	return SlipPage{
		Page:           h.page(nil, slip.Name),
		From:           from,
		LiveURL:        slipLiveURL(slip),
		LiveMode:       liveMode,
		NextKickoffISO: nextKickoffISO,
		Slip:           view,
		Next:           nextView(next, slip, viewerID, games),
		SlumpNudge:     slumpNudge,
		HighlightsURL:  highlightsURL,
		Siblings:       siblings,
	}, nil
}

func (h *slipHandlers) loadSlumpNudge(
	ctx context.Context,
	slip db.Slip,
	openSlipLegs int,
	hasHighlights bool,
) *SlumpNudgeView {
	if slip.Status != db.SlipOpen {
		return nil
	}
	recSvc := h.recordService()
	if recSvc == nil {
		return nil
	}
	nudge, err := recSvc.SlumpNudge(ctx, slip.GroupID, slip.WeekID, openSlipLegs)
	if err != nil || nudge == nil {
		return nil
	}
	return &SlumpNudgeView{
		Headline:       nudge.Headline,
		Detail:         nudge.Detail,
		Levers:         nudge.Levers,
		ShowSafeButton: nudge.SuggestSafe && hasHighlights,
	}
}

func activityViews(entries []db.Activity) []ActivityView {
	activity := make([]ActivityView, 0, len(entries))
	for _, entry := range entries {
		activity = append(activity, ActivityView{
			Message: entry.Message,
			When:    entry.CreatedAt.Format(time.RFC3339),
		})
	}
	return activity
}

// slipMemberRows unwraps the member rows from MemberState for helpers that do
// not need the per-member counts.
func slipMemberRows(states []slips.MemberState) []db.SlipMember {
	members := make([]db.SlipMember, len(states))
	for i := range states {
		members[i] = states[i].SlipMember
	}
	return members
}

// slipMemberIndex maps each member to their display name and view model, and
// reports whether the viewer is one of them.
func slipMemberIndex(members []db.SlipMember, viewerID int64, hasViewer bool) (map[int64]string, map[int64]User, bool) {
	names := make(map[int64]string, len(members))
	owners := make(map[int64]User, len(members))
	viewerIsMember := false
	for _, person := range members {
		names[person.User.ID] = person.User.Name
		owners[person.User.ID] = NewUser(person.User)
		if hasViewer && person.User.ID == viewerID {
			viewerIsMember = true
		}
	}
	return names, owners, viewerIsMember
}

// slipLiveGames groups the slip's legs by live game and stamps when the live
// data last refreshed.
func (h *slipHandlers) slipLiveGames(
	ctx context.Context,
	legs []db.Leg,
	weekGames []db.Game,
	media legMediaIndex,
	legsByUser map[int64][]LegView,
	legProgs map[int64]progress.LegProgress,
) ([]LiveGameGroup, string, string, error) {
	legViewByID := flattenLegViews(legsByUser, len(legs))
	liveGames := buildLiveGames(legs, weekGames, media, legViewByID, legProgs)
	liveStart := time.Now()
	updatedISO, updatedLabel, err := h.liveUpdatedStamp(ctx, legs)
	if err != nil {
		return nil, "", "", err
	}
	AddDBTiming(ctx, time.Since(liveStart))
	return liveGames, updatedISO, updatedLabel, nil
}

// weekOddsByGame loads odds for wantGame from the per-week cache when weekID is
// positive, falling back to per-game queries only when weekID is unset.
func (h *slipHandlers) weekOddsByGame(
	ctx context.Context,
	weekID int64,
	wantGame map[string]bool,
) (map[string][]db.Odds, error) {
	byGame := make(map[string][]db.Odds, len(wantGame))
	if len(wantGame) == 0 {
		return byGame, nil
	}
	if weekID <= 0 {
		for gid := range wantGame {
			rows, err := h.deps.Store.OddsForGame(ctx, gid)
			if err != nil {
				return nil, err
			}
			byGame[gid] = rows
		}
		return byGame, nil
	}
	weekOdds, err := h.deps.Store.OddsForWeek(ctx, weekID)
	if err != nil {
		return nil, err
	}
	for _, row := range weekOdds {
		if wantGame[row.GameID] {
			byGame[row.GameID] = append(byGame[row.GameID], row)
		}
	}
	return byGame, nil
}

// slipSplitLinesForLegs computes split-line badges from the shared week board
// cache, scoped to the games referenced by legs.
func (h *slipHandlers) slipSplitLinesForLegs(
	ctx context.Context,
	weekID int64,
	allWeekGames []db.Game,
	games []db.Game,
	legs []db.Leg,
	viewerID int64,
	homeBook string,
	now time.Time,
) (map[int64]*SplitLineParts, error) {
	if len(games) == 0 || len(legs) == 0 {
		return nil, nil
	}
	wantGame := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if gid := db.StringValue(leg.GameID); gid != "" {
			wantGame[gid] = true
		}
	}
	if len(wantGame) == 0 {
		return nil, nil
	}
	legGames := make([]db.Game, 0, len(wantGame))
	for _, g := range games {
		if wantGame[g.ID] {
			legGames = append(legGames, g)
		}
	}
	if len(legGames) == 0 {
		return nil, nil
	}
	boardStart := time.Now()
	wb, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:   weekID,
		AllGames: allWeekGames,
		Games:    legGames,
		HomeBook: homeBook,
		Mine:     legsForUser(legs, viewerID),
		Now:      now,
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	if err != nil {
		return nil, err
	}
	return slipLegSplitLines(wb.Rows, legs, homeBook), nil
}

func (h *slipHandlers) slipBoardRows(
	ctx context.Context,
	picks slips.Picks,
	homeBook string,
	now time.Time,
) ([]board.Row, error) {
	slip := picks.Slip
	if !slip.Status.IsEditable() || len(picks.Games) == 0 {
		return nil, nil
	}
	boardStart := time.Now()
	wb, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:   slip.WeekID,
		AllGames: picks.WeekGames,
		Games:    picks.Games,
		HomeBook: homeBook,
		Mine:     picks.Mine,
		Now:      now,
	})
	AddBoardTiming(ctx, time.Since(boardStart))
	if err != nil {
		return nil, err
	}
	return wb.Rows, nil
}

func buildSlipMemberViews(
	members []db.SlipMember,
	legsByUser map[int64][]LegView,
	hasUser bool,
	viewerID int64,
) (int, string, []SlipMemberView) {
	placedCount := 0
	placedNames := make([]string, 0, len(members))
	memberViews := make([]SlipMemberView, 0, len(members))
	for _, member := range members {
		placed := member.PlacedAt != nil
		if placed {
			placedCount++
			placedNames = append(placedNames, member.User.Name)
		}
		own := legsByUser[member.User.ID]
		isCurrent := hasUser && member.User.ID == viewerID
		memberViews = append(memberViews, SlipMemberView{
			User:      NewUser(member.User),
			Placed:    placed,
			IsCurrent: isCurrent,
			Legs:      own,
			LegCount:  len(own),
		})
	}
	var reopenConfirm string
	if placedCount == 1 {
		reopenConfirm = fmt.Sprintf(
			"1 member already placed this slip (%s). Reopen to edit anyway?",
			placedNames[0],
		)
	} else if placedCount > 1 {
		reopenConfirm = fmt.Sprintf(
			"%d members already placed this slip (%s). Reopen to edit anyway?",
			placedCount,
			slips.NameList(placedNames),
		)
	}
	return placedCount, reopenConfirm, memberViews
}

func slipLegSplitLines(rows []board.Row, legs []db.Leg, homeBook string) map[int64]*SplitLineParts {
	splitLines := make(map[int64]*SplitLineParts, len(legs))
	for _, row := range rows {
		if !row.LinesDiffer {
			continue
		}
		badge := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook)
		if badge == nil {
			continue
		}
		for _, leg := range legs {
			if row.MatchesLeg(leg) {
				splitLines[leg.ID] = badge
			}
		}
	}
	return splitLines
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
	boardGames, boardStats := h.loadBoardSignalsForRows(ctx, now, slip.WeekID, games, rows)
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
	boardGames, _ := h.loadBoardSignalsForRows(ctx, now, slip.WeekID, games, rows)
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

// lockedNextKickoff returns the kickoff a pre-live locked slip should wake for.
// A live slip already has its stream on the live window, and every other status
// leaves the plain page-level stream in charge.
func lockedNextKickoff(slip db.Slip, games []db.Game, now time.Time, liveMode bool) string {
	if slip.Status != db.SlipLocked || liveMode {
		return ""
	}
	return nextScheduledKickoff(games, now)
}

// nextScheduledKickoff returns the earliest kickoff still ahead for the slip's
// games, or empty when none is left.
func nextScheduledKickoff(games []db.Game, now time.Time) string {
	var next time.Time
	for _, game := range games {
		if game.Status != db.GameScheduled || !game.Kickoff.After(now) {
			continue
		}
		if next.IsZero() || game.Kickoff.Before(next) {
			next = game.Kickoff
		}
	}
	if next.IsZero() {
		return ""
	}
	return next.UTC().Format(time.RFC3339)
}

// slipLiveURL returns the SSE endpoint for non-graded slips and empty once
// a slip is settled so clients do not hold open streams on finished weeks.
func slipLiveURL(slip db.Slip) string {
	if slip.Status == db.SlipGraded {
		return ""
	}
	return fmt.Sprintf("/slips/%d/events", slip.ID)
}

// pickLiveURL is the pick board's SSE endpoint. An open or draft slip adds mode=pick so
// the server runs the pre-game odds tick only where lines can still change.
func pickLiveURL(slip db.Slip) string {
	liveURL := slipLiveURL(slip)
	if liveURL == "" || !slip.Status.IsEditable() {
		return liveURL
	}
	return liveURL + "?mode=pick"
}

// voteViews folds the stored votes into one tally per leg and the viewer's own
// vote. The caller fills CanVote, Has, and the next-tap values per leg.
func voteViews(votes []db.LegVote, viewerID int64) map[int64]VoteView {
	views := make(map[int64]VoteView, len(votes))
	for _, vote := range votes {
		view := views[vote.LegID]
		if vote.Value > 0 {
			view.Up++
		} else if vote.Value < 0 {
			view.Down++
		}
		if viewerID != 0 && vote.UserID == viewerID {
			view.Mine = vote.Value
		}
		views[vote.LegID] = view
	}
	return views
}

// legMediaIndex holds preloaded player portraits, team logos, and week games
// for rendering LegView badges without per-leg queries.
type legMediaIndex struct {
	players    map[string]db.RosterPlayer
	teamLogos  map[string]string
	teamColors map[string]string
	games      map[string]db.Game
}

func (h *slipHandlers) legMedia(ctx context.Context, legs []db.Leg, weekGames []db.Game) (legMediaIndex, error) {
	idx := legMediaIndex{
		teamLogos:  make(map[string]string, len(weekGames)*2),
		teamColors: make(map[string]string, len(weekGames)*2),
		games:      make(map[string]db.Game, len(weekGames)),
	}
	for _, g := range weekGames {
		idx.games[g.ID] = g
		if logo := db.StringValue(g.AwayLogo); logo != "" {
			idx.teamLogos[g.AwayTeam] = logo
		}
		if logo := db.StringValue(g.HomeLogo); logo != "" {
			idx.teamLogos[g.HomeTeam] = logo
		}
		if color := db.StringValue(g.AwayColor); color != "" {
			idx.teamColors[g.AwayTeam] = color
		}
		if color := db.StringValue(g.HomeColor); color != "" {
			idx.teamColors[g.HomeTeam] = color
		}
	}

	seenPlayers := make(map[string]struct{})
	var playerIDs []string
	for _, leg := range legs {
		if leg.PlayerID == nil || *leg.PlayerID == "" {
			continue
		}
		if _, ok := seenPlayers[*leg.PlayerID]; ok {
			continue
		}
		seenPlayers[*leg.PlayerID] = struct{}{}
		playerIDs = append(playerIDs, *leg.PlayerID)
	}
	if len(playerIDs) > 0 {
		players, err := h.deps.Store.RosterPlayersByIDs(ctx, playerIDs)
		if err != nil {
			return legMediaIndex{}, err
		}
		idx.players = players
	}

	needsGlobalLogos := false
	for _, leg := range legs {
		if team := db.StringValue(leg.Team); team != "" && idx.teamLogos[team] == "" {
			needsGlobalLogos = true
			break
		}
		if leg.PlayerID != nil && *leg.PlayerID != "" {
			if p, ok := idx.players[*leg.PlayerID]; ok && p.Team != "" && idx.teamLogos[p.Team] == "" {
				needsGlobalLogos = true
				break
			}
		}
	}
	if needsGlobalLogos {
		globalLogos, err := h.deps.Store.TeamLogos(ctx)
		if err != nil {
			return legMediaIndex{}, err
		}
		for team, logo := range globalLogos {
			if idx.teamLogos[team] == "" {
				idx.teamLogos[team] = logo
			}
		}
	}
	if len(idx.teamColors) == 0 {
		globalColors, err := h.deps.Store.TeamColors(ctx)
		if err != nil {
			return legMediaIndex{}, err
		}
		idx.teamColors = globalColors
	}
	return idx, nil
}

// attachLegSymbols stamps each leg row with the symbol of its loudest finding.
func attachLegSymbols(legsByUser map[int64][]LegView, review SlipReviewView) {
	symbols := legSymbols(review)
	for userID, userLegs := range legsByUser {
		for i := range userLegs {
			userLegs[i].LintSymbol = symbols[userLegs[i].ID]
		}
		legsByUser[userID] = userLegs
	}
}

// legViews groups a slip's legs by owner for the panel, with each leg's vote
// tally and the viewer's part in it.
func legViews(
	slipID int64,
	legs []db.Leg,
	names map[int64]string,
	owners map[int64]User,
	legReviews map[int64]LegReviewView,
	hits map[int64]analyzer.HitChance,
	settled bool,
	media legMediaIndex,
	open, liveMode, hasUser, viewerIsMember bool,
	viewerID int64,
	votes map[int64]VoteView,
	legProgs map[int64]progress.LegProgress,
	legSparklines map[int64]progress.LegSparkline,
	splitLines map[int64]*SplitLineParts,
	movements map[int64]*LineMovementView,
	now time.Time,
	slipStatus db.SlipStatus,
) map[int64][]LegView {
	byUser := make(map[int64][]LegView, len(names))
	for _, leg := range legs {
		canEdit := open && hasUser && leg.UserID == viewerID
		canVote := open && hasUser && viewerIsMember && leg.UserID != viewerID
		canReason := hasUser &&
			leg.UserID == viewerID &&
			slipStatus != db.SlipGraded &&
			legPreKickoff(leg, media.games, now)
		sideBadge, sideClass := legSideBadge(leg.Side)
		addURL := ""
		if hasUser && !canEdit && leg.MarketType != "" && leg.MarketType != "OTHER" && leg.GameID != nil &&
			*leg.GameID != "" {
			if game, ok := media.games[*leg.GameID]; ok && now.Before(game.Kickoff) {
				addURL = betAddSheetHref(
					db.LegSelection(leg),
					researchLineText(leg.Line),
					leg.Odds,
					fmt.Sprintf("/slips/%d", slipID),
					leg.IsAlt,
				)
			}
		}
		lv := legLiveView(legProgs[leg.ID], liveMode)
		if lv != nil {
			if spark, ok := legSparklines[leg.ID]; ok {
				lv.Sparkline = legSparklineView(spark)
			}
		}
		hit := hits[leg.ID]
		priceChance := newPriceChanceView(leg.Odds, hit)
		preGame := settled || legGameFinished(leg, media)
		if preGame {
			priceChance = priceChance.withPreGame()
		}
		if legLivePairShowing(lv) {
			priceChance = newPriceChanceView(leg.Odds, analyzer.HitChance{})
		}
		view := LegView{
			ID:                 leg.ID,
			Selection:          leg.Selection,
			SideBadge:          sideBadge,
			SideClass:          sideClass,
			Odds:               formatOdds(leg.Odds),
			PriceChance:        priceChance,
			Hit:                hit,
			SplitLine:          splitLines[leg.ID],
			Review:             legReviews[leg.ID],
			Result:             string(leg.Result),
			GradedBy:           legGradedBy(leg.GradedBy),
			Owner:              owners[leg.UserID],
			OwnerName:          names[leg.UserID],
			OwnerFirstName:     firstName(names[leg.UserID]),
			CanEdit:            canEdit,
			CanGrade:           viewerIsMember,
			ResearchURL:        legResearchURL(leg, media, slipID, now),
			ResearchPreviewURL: legResearchPreviewURL(leg, media, slipID, now),
			LiveResearchURL:    legLiveResearchURL(leg),
			AddURL:             addURL,
			Votes:              legVoteView(votes, leg, canVote),
			Live:               lv,
			Movement:           movements[leg.ID],
			Reasoning: buildLegReasoningView(
				leg,
				viewerID,
				firstName(names[leg.UserID]),
				canReason,
				false,
			),
		}
		applyLegMedia(&view, leg, media)
		byUser[leg.UserID] = append(byUser[leg.UserID], view)
	}
	return byUser
}

func applyLegMedia(view *LegView, leg db.Leg, media legMediaIndex) {
	game, hasGame := db.Game{}, false
	if leg.GameID != nil && *leg.GameID != "" {
		game, hasGame = media.games[*leg.GameID]
		hasGame = hasGame && game.ID != ""
	}
	gameCard := board.GameCard{}
	if hasGame {
		gameCard = gameVisualCard(game)
	}
	if leg.PlayerID != nil && *leg.PlayerID != "" {
		player, ok := media.players[*leg.PlayerID]
		name := db.StringValue(leg.PlayerName)
		if name == "" && ok {
			name = player.FullName
		}
		team := db.StringValue(leg.Team)
		if team == "" && ok {
			team = player.Team
		}
		view.PlayerInitials = Initials(name)
		if ok {
			view.PlayerHeadshot = player.HeadshotURL
			view.PlayerJersey = player.Jersey
		}
		if view.PlayerHeadshot == "" && team != "" {
			view.TeamLogo = media.teamLogos[team]
		}
		view.Visual = PlayerLegVisual(name, view.PlayerHeadshot, view.PlayerJersey, team, gameCard)
		view.Visual.TeamLogo = media.teamLogos[team]
		if media.teamColors[team] != "" {
			view.Visual.TeamColor = media.teamColors[team]
			view.Visual.TeamInk = inkOnColor(view.Visual.TeamColor)
		}
		// A player with no portrait falls back to the team logo, not initials.
		if view.PlayerHeadshot == "" && view.Visual.TeamLogo != "" {
			view.Visual.Initials = ""
		}
		return
	}
	if leg.Team != nil && *leg.Team != "" {
		view.TeamLogo = media.teamLogos[*leg.Team]
		view.Visual = TeamLegVisual(*leg.Team, gameCard)
		view.Visual.TeamLogo = media.teamLogos[*leg.Team]
		if media.teamColors[*leg.Team] != "" {
			view.Visual.TeamColor = media.teamColors[*leg.Team]
			view.Visual.TeamInk = inkOnColor(view.Visual.TeamColor)
		}
		return
	}
	if hasGame {
		view.MatchupAwayLogo = db.StringValue(game.AwayLogo)
		view.MatchupHomeLogo = db.StringValue(game.HomeLogo)
		view.Visual = MatchupLegVisual(gameCard)
	}
}

func legHasBetResearch(leg db.Leg, media legMediaIndex, now time.Time) bool {
	if leg.MarketType == "" || leg.MarketType == "OTHER" || leg.GameID == nil || *leg.GameID == "" {
		return false
	}
	game, ok := media.games[*leg.GameID]
	return ok && now.Before(game.Kickoff)
}

// legResearchPreviewURL builds the inline preview URL for an upcoming non-OTHER
// leg so slip rows can expand line drivers in place before linking to /build/bet.
func legResearchPreviewURL(leg db.Leg, media legMediaIndex, slipID int64, now time.Time) string {
	if !legHasBetResearch(leg, media, now) {
		return ""
	}
	return betPreviewHrefWithLine(db.LegSelection(leg), fmt.Sprintf("/slips/%d", slipID), slipID, leg.Line, leg.IsAlt)
}

// legLiveResearchURL builds the live-safe inline preview URL for any non-OTHER
// leg linked to a player or game.
func legLiveResearchURL(leg db.Leg) string {
	if leg.MarketType == "" || leg.MarketType == "OTHER" {
		return ""
	}
	hasPlayer := leg.PlayerID != nil && *leg.PlayerID != ""
	hasGame := leg.GameID != nil && *leg.GameID != ""
	if !hasPlayer && !hasGame {
		return ""
	}
	return fmt.Sprintf("/build/legs/%d/preview", leg.ID)
}

// legResearchURL links an active non-OTHER leg to /build/bet and falls back
// to the player or game research sheet once kicked off or for OTHER legs.
func legResearchURL(leg db.Leg, media legMediaIndex, slipID int64, now time.Time) string {
	if legHasBetResearch(leg, media, now) {
		if href := betResearchHrefWithLine(
			db.LegSelection(leg),
			fmt.Sprintf("/slips/%d", slipID),
			slipID,
			leg.Line,
			leg.IsAlt,
		); href != "" {
			return href
		}
	}
	if leg.PlayerID != nil && *leg.PlayerID != "" {
		u := url.Values{}
		u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
		if leg.MarketType != "" {
			u.Set("market", leg.MarketType)
		}
		if leg.Line != nil {
			u.Set("line", fmt.Sprintf("%g", *leg.Line))
		}
		return "/build/players/" + url.PathEscape(*leg.PlayerID) + "?" + u.Encode()
	}
	if leg.GameID != nil && *leg.GameID != "" {
		u := url.Values{}
		u.Set("leg_id", strconv.FormatInt(leg.ID, 10))
		return "/build/games/" + url.PathEscape(*leg.GameID) + "?" + u.Encode()
	}
	return ""
}

// legVoteView returns one leg's tally, decides whether the viewer can vote on
// it, and sets what the next tap sends. Tapping the highlighted vote clears it.
func legVoteView(votes map[int64]VoteView, leg db.Leg, canVote bool) VoteView {
	view := votes[leg.ID]
	view.CanVote = canVote
	view.Has = canVote || view.Up+view.Down > 0
	view.UpValue = 1
	if view.Mine == 1 {
		view.UpValue = 0
	}
	view.DownValue = -1
	if view.Mine == -1 {
		view.DownValue = 0
	}
	return view
}

// nextView turns the pure step into the hub banner's copy and one action.
func nextView(next slips.Next, slip db.Slip, viewerID int64, games []db.Game) NextView {
	view := NextView{
		Step:  next.Step,
		Title: next.Label(),
	}
	switch next.Step {
	case slips.StepPick:
		view.Detail = "Fill your part of the slip."
		view.Action = &NextAction{
			Label: "Pick your legs",
			Href:  fmt.Sprintf("/slips/%d/pick", slip.ID),
		}
	case slips.StepFinalize:
		view.Detail = "Everyone's picks are in. Anyone can finalize the slip."
		view.Action = &NextAction{
			Label:   "Finalize slip",
			PostURL: fmt.Sprintf("/slips/%d/finalize", slip.ID),
		}
	case slips.StepReady:
		view.Detail = "Your picks are in and stay hidden until kickoff."
	case slips.StepWaiting:
		view.Detail = "Your picks are in — still editable until someone finalizes."
		for _, name := range next.WaitingOn {
			nudge := NextNudge{
				Name:     name,
				SlipName: slip.Name,
				Path:     fmt.Sprintf("/slips/%d", slip.ID),
			}
			if next.Deadline != nil {
				nudge.CloseISO = next.Deadline.UTC().Format(time.RFC3339)
			}
			view.Nudges = append(view.Nudges, nudge)
		}
	case slips.StepExport:
		view.Detail = "Slip is finalized. Place your bet and mark it placed."
	case slips.StepDone:
		view.Detail = "This slip is graded."
	case slips.StepClosed:
		if len(next.WaitingOn) > 0 {
			view.Detail = slips.NameList(next.WaitingOn) +
				" never finished picking, so this slip can't be finalized this week."
		} else {
			view.Detail = "Every game this week has kicked off."
		}
	case slips.StepJoin:
		view.Detail = "You're in this group, but not on this slip yet."
		view.Action = &NextAction{
			Label:   "Join this slip",
			PostURL: fmt.Sprintf("/slips/%d/members", slip.ID),
			UserID:  viewerID,
		}
	}
	switch next.Step {
	case slips.StepPick, slips.StepFinalize, slips.StepReady, slips.StepWaiting, slips.StepJoin:
		if next.Deadline != nil {
			view.Deadline = newDeadlineView(games, *next.Deadline)
		}
	}
	return view
}

// newDeadlineView names the game whose kickoff closes the picks.
func newDeadlineView(games []db.Game, at time.Time) *DeadlineView {
	matchup := ""
	for _, game := range games {
		if game.Kickoff.Equal(at) {
			matchup = game.AwayTeam + " @ " + game.HomeTeam
			break
		}
	}
	return &DeadlineView{
		Matchup: matchup,
		ISO:     at.UTC().Format(time.RFC3339),
		Label:   at.UTC().Format("Mon 3:04 PM") + " UTC",
	}
}

// slipProfitPreview formats the viewer's payout preview for non-live,
// non-graded slips with combined odds.
func (h *slipHandlers) slipProfitPreview(
	ctx context.Context,
	viewerID int64,
	hasCombinedOdds, liveMode bool,
	status db.SlipStatus,
	combinedRawDecimal float64,
) (string, error) {
	if !hasCombinedOdds || liveMode || status == db.SlipGraded {
		return "", nil
	}
	previewStake, err := viewerPreviewStake(ctx, h.deps.Store, viewerID)
	if err != nil {
		return "", err
	}
	return parlay.FormatProfitPreview(previewStake, combinedRawDecimal), nil
}

// slipCombinedOdds computes the combined American odds, formatted decimal
// multiplier, and raw decimal multiplier over priced counting (non-void,
// non-push) legs.
func slipCombinedOdds(
	legs []db.Leg,
) (american int, odds, decimal string, rawDecimal float64, ok bool) {
	combinedLegs := make([]parlay.Leg, 0, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		dec := parlay.AmericanToDecimal(leg.Odds)
		if dec <= 1 {
			continue
		}
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: dec,
			Result:  leg.Result,
		})
	}
	if len(combinedLegs) == 0 {
		return 0, "", "", 0, false
	}
	combined := parlay.CombinedOdds(combinedLegs)
	american = parlay.DecimalToAmerican(combined)
	if combined <= 1 || american == 0 {
		return 0, "", "", 0, false
	}
	return american,
		formatOdds(american),
		fmt.Sprintf("%.2fx", combined),
		combined,
		true
}

// legLivePairShowing reports whether the leg's live Before/Now pair is drawn.
// A scheduled or unavailable leg has no live pair yet.
func legLivePairShowing(live *LegLiveView) bool {
	if live == nil {
		return false
	}
	switch progress.State(live.State) {
	case progress.StateScheduled, progress.StateUnavailable:
		return false
	default:
		return true
	}
}

// legGameFinished reports whether the leg's game is final even if the leg is
// still waiting on a manual grade.
func legGameFinished(leg db.Leg, media legMediaIndex) bool {
	if leg.GameID == nil || *leg.GameID == "" {
		return false
	}
	game, ok := media.games[*leg.GameID]
	return ok && game.Status == db.GameFinal
}

// wagerView builds the "My wager" form for userID on slip, pre-filling any
// saved wager or defaulting odds to the slip's current combined odds. When the
// player has a configured bankroll it also attaches the suggested stake, soft
// limit/balance heads-ups, and the data the browser uses for live previews.
func (h *slipHandlers) wagerView(ctx context.Context, slip db.Slip, userID int64) (WagerView, error) {
	return h.wagerViewWithPrefill(ctx, slip, userID, "", 0)
}

func (h *slipHandlers) wagerViewWithPrefill(
	ctx context.Context,
	slip db.Slip,
	userID int64,
	prefillBook string,
	prefillBoost float64,
) (WagerView, error) {
	now := h.deps.now()
	loaded, err := slips.LoadView(ctx, h.deps.Store, slip, userID, now)
	if err != nil {
		return WagerView{}, err
	}
	legs := loaded.Visible
	if slip.Mode.IsVersus() {
		legs = loaded.Mine
	}
	wager, found, err := h.deps.Store.WagerForUser(ctx, slip.ID, userID)
	if err != nil {
		return WagerView{}, err
	}

	var (
		view         WagerView
		odds         int
		boost        float64
		stake        float64
		feePct       float64
		straight     straightTicketResult
		hasSameGame  = hasSameGameCountingLegs(legs)
		straightBook string
	)
	if found {
		book := ""
		if wager.Book != nil {
			book = *wager.Book
		}
		straight, err = h.straightTicket(ctx, slip.WeekID, legs, book)
		if err != nil {
			return WagerView{}, err
		}
		if db.NormalizeBook(book) != "" {
			straightBook = book
		}
		priceUnknown := wager.PriceSource == db.WagerPriceUnknown
		isLegacy := wager.PriceSource == db.WagerPriceLegacy
		decimal := parlay.AmericanToDecimal(wager.Odds)
		total := parlay.Payout(wager.Stake, decimal, wager.BoostPct)
		netProfit := parlay.NetProfit(wager.Stake, decimal, wager.BoostPct, wager.ProtectionFeePct)
		totalCost := parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
		fee := parlay.ProtectionFee(wager.Stake, wager.ProtectionFeePct)
		oddsStr := strconv.Itoa(wager.Odds)
		returnStr := money(total)
		profitStr := money(netProfit)
		if priceUnknown {
			oddsStr = ""
			returnStr = "–"
			profitStr = "–"
		}
		var haircut SGPHaircutView
		if wager.PriceSource == db.WagerPriceBook &&
			wager.StraightDecimal != nil && *wager.StraightDecimal > 1 &&
			wager.StraightKey != "" && wager.StraightKey == straight.Key &&
			hasSameGame {
			haircut = newSGPHaircutView(book, wager.Odds, decimal, *wager.StraightDecimal, wager.BoostPct)
		}
		odds = wager.Odds
		if priceUnknown {
			odds = parlay.DecimalToAmerican(straight.Decimal)
		}
		boost = wager.BoostPct
		stake = wager.Stake
		feePct = wager.ProtectionFeePct
		straightAmerican := parlay.DecimalToAmerican(straight.Decimal)
		view = WagerView{
			SlipID:              slip.ID,
			HasWager:            true,
			Book:                book,
			Stake:               formatFloat(wager.Stake),
			Odds:                oddsStr,
			PriceUnknown:        priceUnknown,
			IsLegacy:            isLegacy,
			SameGame:            hasSameGame,
			StraightDecimal:     straight.Decimal,
			StraightAmerican:    straightAmerican,
			StraightPriceChance: newPriceChanceView(straightAmerican, analyzer.HitChanceFromPrice(straightAmerican)),
			StraightBook:        straightBook,
			Boost:               formatFloat(wager.BoostPct),
			ProtectionChecked:   wager.ProtectionFeePct > 0,
			ProtectionFeePct:    formatFloat(wager.ProtectionFeePct),
			ProtectionFee:       money(fee),
			TotalCost:           money(totalCost),
			Return:              returnStr,
			Profit:              profitStr,
			SGPHaircut:          haircut,
		}
	} else {
		user, err := h.deps.Store.UserByID(ctx, userID)
		if err != nil {
			return WagerView{}, err
		}
		latest, hasLatest, err := h.deps.Store.LatestWagerForUser(ctx, userID)
		if err != nil {
			return WagerView{}, err
		}
		book := prefillWagerBook(user, latest, hasLatest)
		if prefillBook != "" {
			book = prefillBook
		}
		stakeStr := ""
		if hasLatest && latest.Stake > 0 {
			stakeStr = formatFloat(latest.Stake)
			stake = latest.Stake
		}

		straight, err = h.straightTicket(ctx, slip.WeekID, legs, book)
		if err != nil {
			return WagerView{}, err
		}
		if db.NormalizeBook(book) != "" {
			straightBook = book
		}
		straightAmerican := parlay.DecimalToAmerican(straight.Decimal)
		odds = straightAmerican
		boostStr := "0"
		if prefillBoost > 0 {
			boost = prefillBoost
			boostStr = formatFloat(prefillBoost)
		}
		view = WagerView{
			SlipID:              slip.ID,
			Book:                book,
			Stake:               stakeStr,
			Odds:                "",
			SameGame:            hasSameGame,
			StraightDecimal:     straight.Decimal,
			StraightAmerican:    straightAmerican,
			StraightPriceChance: newPriceChanceView(straightAmerican, analyzer.HitChanceFromPrice(straightAmerican)),
			StraightBook:        straightBook,
			Boost:               boostStr,
		}
	}

	if err := h.attachWagerBankroll(
		ctx, &view, slip, userID, wager, found, legs, loaded.Games, loaded.Members,
		odds, boost, stake, feePct, now,
	); err != nil {
		return WagerView{}, err
	}
	return view, nil
}

// attachWagerBankroll fills the bet-time bankroll suggestion and soft
// heads-ups for one My wager form. It never rejects or alters a wager.
func (h *slipHandlers) attachWagerBankroll(
	ctx context.Context,
	view *WagerView,
	slip db.Slip,
	userID int64,
	saved db.Wager,
	hasSaved bool,
	legs []db.Leg,
	games []db.Game,
	members []slips.MemberState,
	odds int,
	boostPct, stake, feePct float64,
	now time.Time,
) error {
	if h.deps.Store == nil || h.deps.Bankroll == nil {
		return nil
	}
	service := h.deps.Bankroll
	summary, err := service.Summary(ctx, userID, now)
	if err != nil {
		return err
	}
	if !summary.Configured {
		view.Bankroll = WagerBankrollView{Configured: false}
		return nil
	}

	fairProb := 0.0
	var breakdown analyzer.ChanceBreakdown
	if len(legs) > 0 {
		reviewed := analyzer.ReviewSlipFromStore(
			ctx, h.deps.Store, now, slip.WeekID, games, legs, memberStateNames(members),
		)
		breakdown = reviewed.ChanceBreakdown()
		fairProb = breakdown.FairCombinedProb
	}
	conviction := convictionInputFromLegs(legs, breakdown.Steps, userID)
	suggestion := service.Suggest(
		summary,
		parlay.AmericanToDecimal(odds),
		fairProb,
		boostPct,
		conviction,
	)
	candidateOutlay := 0.0
	if stake > 0 {
		candidateOutlay = parlay.TotalOutlay(stake, feePct)
	}

	settings := summary.Settings
	trackedSaved := hasSaved && bankroll.IsTracked(db.BankrollWager{Wager: saved}, settings.TrackedSince)
	balanceApplies := slip.Status != db.SlipGraded && (!hasSaved || trackedSaved)
	limitApplies := !hasSaved || trackedSaved
	if hasSaved && limitApplies && settings.LimitPeriod.Valid() &&
		settings.LimitPeriod != db.LimitPeriodNone {
		start, end := bankroll.LimitWindow(settings.LimitPeriod, now, summary.Weeks)
		limitApplies = !saved.CreatedAt.Before(start) && saved.CreatedAt.Before(end)
	}
	if slip.Status == db.SlipGraded && settings.LimitKind == db.LimitKindLoss {
		limitApplies = false
	}

	limit := bankroll.LimitState{Status: bankroll.LimitStatusOK}
	if limitApplies {
		limit = service.LimitState(summary, candidateOutlay, slip.ID)
	}
	headroom := 0.0
	balanceHeadsUp := ""
	if balanceApplies {
		headroom = wagerBalanceHeadroom(summary, slip)
		balanceHeadsUp = wagerBalanceHeadsUp(headroom, candidateOutlay)
	}

	bank := WagerBankrollView{
		Configured:       true,
		SuggestedLabel:   suggestion.Label,
		SuggestionNote:   suggestion.Note,
		Available:        summary.Balance.Available,
		BalanceHeadroom:  headroom,
		BalanceApplies:   balanceApplies,
		SizingMode:       string(settings.SizingMode),
		BaseUnitPct:      settings.BaseUnitPct,
		BetsPerWeek:      settings.BetsPerWeek,
		FairProb:         fairProb,
		ConvictionRated:  conviction.RatedCount,
		ConvictionVibes:  conviction.VibesCount,
		ConvictionTotal:  conviction.TotalCount,
		ConvictionPlayer: conviction.PlayerCombinedProb,
		LimitApplies:     limitApplies,
		LimitActive:      limit.Active,
		LimitPeriod:      string(settings.LimitPeriod),
		LimitKind:        string(settings.LimitKind),
		LimitUsed:        limit.Used,
		LimitHeadsUp:     limit.Headline,
		BalanceHeadsUp:   balanceHeadsUp,
	}
	if suggestion.Amount > 0 {
		bank.SuggestedAmount = formatInputNumber(suggestion.Amount)
		bank.SuggestedUse = bankroll.FormatDollars(suggestion.Amount)
	}
	if settings.SizingMode == db.SizingModeHorizon {
		bank.PlacedThisWeek = bankroll.PlacedThisWeek(summary.Wagers, settings.TrackedSince, now)
		bank.WeeksLeft = bankroll.HorizonWeeksLeft(settings.HorizonPeriod, now, summary.Weeks)
	}
	if limit.Active {
		bank.LimitAmount = limit.Limit
	}
	view.Bankroll = bank
	return nil
}

// wagerBalanceHeadroom returns the available balance a candidate wager should
// be measured against. An existing open or locked wager on this slip is already
// held in play, so its outlay is added back while previewing that slip.
func wagerBalanceHeadroom(summary bankroll.Summary, slip db.Slip) float64 {
	headroom := summary.Balance.Available
	if slip.Status == db.SlipGraded {
		return headroom
	}
	for _, wager := range summary.Wagers {
		if wager.SlipID != slip.ID || wager.Status == db.SlipGraded {
			continue
		}
		if !bankroll.IsTracked(wager, summary.Settings.TrackedSince) {
			continue
		}
		headroom += parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
	}
	return headroom
}

// wagerBalanceHeadsUp writes a friendly, non-blocking warning when a candidate
// wager outlay runs past the player's available balance.
func wagerBalanceHeadsUp(available, candidateOutlay float64) string {
	if !(candidateOutlay > 0) || math.IsNaN(available) || math.IsInf(available, 0) {
		return ""
	}
	if candidateOutlay <= available+0.005 {
		return ""
	}
	return fmt.Sprintf(
		"Heads up: that's %s over your %s available balance.",
		bankroll.FormatDollars(candidateOutlay-available),
		bankroll.FormatDollars(available),
	)
}

// prefillWagerBook picks the display book name from the viewer's HomeBook,
// falling back to their most recently logged wager's book.
func prefillWagerBook(user db.User, latest db.Wager, hasLatest bool) string {
	if user.HomeBook != nil {
		if label := wagerBookLabel(*user.HomeBook); label != "" {
			return label
		}
	}
	if hasLatest && latest.Book != nil {
		if label := wagerBookLabel(*latest.Book); label != "" {
			return label
		}
		return strings.TrimSpace(*latest.Book)
	}
	return ""
}

func wagerBookLabel(raw string) string {
	switch db.NormalizeBook(raw) {
	case "draftkings":
		return "DraftKings"
	case "fanduel":
		return "FanDuel"
	default:
		return ""
	}
}

type straightTicketResult struct {
	Decimal     float64
	FullyQuoted bool
	Key         string
}

// straightTicket returns the straight combined decimal odds of legs, whether
// the wager's book quoted every counting leg at that leg's exact line, and a
// deterministic key identifying the book and every leg (including voided legs)
// with its line.
func (h *slipHandlers) straightTicket(
	ctx context.Context,
	weekID int64,
	legs []db.Leg,
	book string,
) (straightTicketResult, error) {
	bookKey := db.NormalizeBook(book)
	var byGame map[string][]db.Odds
	if bookKey != "" {
		wantGame := make(map[string]bool, len(legs))
		for _, leg := range legs {
			if leg.GameID != nil {
				wantGame[*leg.GameID] = true
			}
		}
		var err error
		byGame, err = h.weekOddsByGame(ctx, weekID, wantGame)
		if err != nil {
			return straightTicketResult{}, err
		}
	}

	sorted := slices.Clone(legs)
	slices.SortFunc(sorted, func(a, b db.Leg) int {
		return cmp.Compare(a.ID, b.ID)
	})
	var keyBuilder strings.Builder
	keyBuilder.WriteString(bookKey)
	for _, leg := range sorted {
		keyBuilder.WriteByte('|')
		keyBuilder.WriteString(strconv.FormatInt(leg.ID, 10))
		keyBuilder.WriteByte(':')
		if leg.Line != nil {
			keyBuilder.WriteString(strconv.FormatFloat(*leg.Line, 'f', -1, 64))
		}
	}

	combinedLegs := make([]parlay.Leg, 0, len(legs))
	counting := 0
	fullyQuoted := bookKey != ""
	for _, leg := range legs {
		price := leg.Odds
		exactMatch := false
		if bookKey != "" && leg.GameID != nil {
			if row, ok := db.MatchBookOdds(leg, byGame[*leg.GameID], bookKey); ok {
				price = row.Price
				exactMatch = db.SameLine(leg.Line, row.Line)
			}
		}
		if leg.Result.Counts() {
			counting++
			if !exactMatch {
				fullyQuoted = false
			}
		}
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(price),
			Result:  leg.Result,
		})
	}
	if counting == 0 {
		fullyQuoted = false
	}
	key := ""
	if bookKey != "" {
		key = keyBuilder.String()
	}
	return straightTicketResult{
		Decimal:     parlay.CombinedOdds(combinedLegs),
		FullyQuoted: fullyQuoted,
		Key:         key,
	}, nil
}

func hasSameGameCountingLegs(legs []db.Leg) bool {
	seen := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() || leg.GameID == nil {
			continue
		}
		gameID := strings.TrimSpace(*leg.GameID)
		if gameID == "" {
			continue
		}
		if seen[gameID] {
			return true
		}
		seen[gameID] = true
	}
	return false
}

func newSGPHaircutView(book string, enteredAm int, enteredDec, straightDec, boostPct float64) SGPHaircutView {
	hc := parlay.EvaluateSGPHaircut(enteredDec, straightDec, boostPct)
	if !hc.Show {
		return SGPHaircutView{}
	}
	pct := int(math.Round(hc.CutPct))
	enteredStr := analyzer.FormatOddsWithImplied(enteredAm)
	straightStr := analyzer.FormatOddsWithImplied(parlay.DecimalToAmerican(straightDec))
	trimmedBook := strings.TrimSpace(book)
	summary := fmt.Sprintf("Trimmed this SGP by %d%% vs. straight math (%s vs. %s).", pct, enteredStr, straightStr)
	if trimmedBook != "" {
		summary = fmt.Sprintf(
			"%s trimmed this SGP by %d%% vs. straight math (%s vs. %s).",
			trimmedBook,
			pct,
			enteredStr,
			straightStr,
		)
	}
	view := SGPHaircutView{
		Has:     true,
		Summary: summary,
		Tone:    "warning",
	}
	if boostPct > 0 {
		boostStr := formatFloat(boostPct)
		boostedStr := analyzer.FormatOddsWithImplied(hc.BoostedAmerican)
		if hc.BoostCovered {
			view.BoostNote = fmt.Sprintf("Your %s%% boost covered the cut (%s effective).", boostStr, boostedStr)
			view.Tone = "positive"
		} else {
			view.BoostNote = fmt.Sprintf(
				"Even with your %s%% boost, it trails straight math (%s vs. %s).",
				boostStr,
				boostedStr,
				straightStr,
			)
		}
	}
	return view
}

// legFormView maps a stored leg to the edit form.
func legFormView(leg db.Leg) LegFormView {
	view := LegFormView{
		SlipID:    leg.SlipID,
		LegID:     leg.ID,
		Action:    fmt.Sprintf("/legs/%d", leg.ID),
		Target:    "#slip-panel",
		Editing:   true,
		Market:    leg.MarketType,
		Selection: leg.Selection,
		Odds:      strconv.Itoa(leg.Odds),
		IsAlt:     leg.IsAlt,
	}
	if leg.MarketType == "ANYTIME_TD" {
		switch db.TDTarget(leg.Line) {
		case 2:
			view.TDTier = "1.5"
		case 3:
			view.TDTier = "2.5"
		default:
			view.TDTier = "1"
		}
	}
	if leg.Team != nil {
		view.Team = *leg.Team
	}
	if leg.PlayerName != nil {
		view.PlayerName = *leg.PlayerName
	}
	if leg.Side != nil {
		view.Side = *leg.Side
	}
	if leg.GameID != nil {
		view.GameID = *leg.GameID
	}
	if leg.Line != nil {
		view.Line = formatFloat(*leg.Line)
	}
	return view
}

// legFromForm reads the leg form or writes a 422 and returns false.
func (h *slipHandlers) legFromForm(w http.ResponseWriter, r *http.Request, slipID int64) (db.Leg, bool) {
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return db.Leg{}, false
	}
	return h.legFromValues(r.Context(), w, slipID, r.PostForm.Get)
}

// legsFromBatchForm reads indexed legs[i][field] form entries or writes a 422
// and returns false.
func (h *slipHandlers) legsFromBatchForm(
	w http.ResponseWriter,
	r *http.Request,
	slipID int64,
) ([]db.Leg, bool) {
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return nil, false
	}
	indices := parseBatchLegIndices(r.PostForm)
	if len(indices) == 0 {
		h.writeFormError(w, "Add a selection.")
		return nil, false
	}
	legs := make([]db.Leg, 0, len(indices))
	for _, idx := range indices {
		prefix := fmt.Sprintf("legs[%d][", idx)
		leg, ok := h.legFromValues(r.Context(), w, slipID, func(field string) string {
			return r.PostForm.Get(prefix + field + "]")
		})
		if !ok {
			return nil, false
		}
		legs = append(legs, leg)
	}
	return legs, true
}

func parseBatchLegIndices(values url.Values) []int {
	seen := make(map[int]struct{})
	for key := range values {
		if !strings.HasPrefix(key, "legs[") {
			continue
		}
		rest := key[len("legs["):]
		closeIdx := strings.IndexByte(rest, ']')
		if closeIdx <= 0 {
			continue
		}
		fieldPart := rest[closeIdx+1:]
		if !strings.HasPrefix(fieldPart, "[") || !strings.HasSuffix(fieldPart, "]") {
			continue
		}
		idx, err := strconv.Atoi(rest[:closeIdx])
		if err != nil || idx < 0 {
			continue
		}
		seen[idx] = struct{}{}
	}
	indices := make([]int, 0, len(seen))
	for idx := range seen {
		indices = append(indices, idx)
	}
	slices.Sort(indices)
	return indices
}

func (h *slipHandlers) legFromValues(
	ctx context.Context,
	w http.ResponseWriter,
	slipID int64,
	get func(string) string,
) (db.Leg, bool) {
	market := strings.ToUpper(strings.TrimSpace(get("market_type")))
	if market == "" {
		market = "OTHER"
	}
	odds := 0
	if raw := strings.TrimSpace(get("odds")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			h.writeFormError(w, "Odds need to be a number.")
			return db.Leg{}, false
		}
		odds = parsed
	}
	line, ok := optionalFloat(w, get("line"))
	if !ok {
		return db.Leg{}, false
	}
	isAlt := parseBoolFormValue(get("is_alt"))
	if market == "ANYTIME_TD" {
		switch strings.TrimSpace(get("td_tier")) {
		case "1":
			line = nil
			isAlt = false
		case "1.5":
			v := 1.5
			line = &v
			isAlt = true
		case "2.5":
			v := 2.5
			line = &v
			isAlt = true
		}
	}

	selection := strings.TrimSpace(get("selection"))
	if selection == "" {
		selection = db.BuildLegSelection(
			market,
			get("team"),
			get("player_name"),
			get("side"),
			line,
		)
	}
	if selection == "" {
		h.writeFormError(w, "Add a selection.")
		return db.Leg{}, false
	}

	leg := db.Leg{
		SlipID:     slipID,
		MarketType: market,
		Selection:  selection,
		Odds:       odds,
		Team:       db.OptionalString(get("team")),
		PlayerName: db.OptionalString(get("player_name")),
		PlayerID:   db.OptionalString(get("player_id")),
		Side:       db.OptionalString(strings.ToUpper(strings.TrimSpace(get("side")))),
		Line:       line,
		IsAlt:      isAlt,
		GameID:     db.OptionalString(get("game_id")),
	}
	if market == "ANYTIME_TD" && leg.Side == nil {
		side := "YES"
		leg.Side = &side
	}

	hasPlayer := leg.PlayerName != nil && *leg.PlayerName != ""
	hasGame := leg.GameID != nil && *leg.GameID != ""
	if (isPlayerMarket(market) || hasPlayer) && hasGame && hasPlayer && h.deps.Store != nil {
		if game, err := h.deps.Store.GameByID(ctx, *leg.GameID); err == nil {
			athleteID, team, err := h.deps.Store.ResolvePlayerMatch(
				ctx,
				*leg.PlayerName,
				game.HomeTeam,
				game.AwayTeam,
			)
			if err == nil {
				if athleteID != "" && (leg.PlayerID == nil || *leg.PlayerID == "") {
					leg.PlayerID = &athleteID
				}
				if team != "" && (leg.Team == nil || *leg.Team == "") {
					leg.Team = &team
				}
			}
		}
	}
	return leg, true
}

// isPlayerMarket reports whether a market type targets an athlete rather than a game or team.
func isPlayerMarket(market string) bool {
	return db.IsPlayerMarket(market)
}

// loadSlip parses the path id, then resolves the slip's group. A slip in
// another of the viewer's groups makes that group active; a slip outside every
// group they belong to answers 404, the same as a missing slip.
func (h *slipHandlers) loadSlip(
	w http.ResponseWriter,
	r *http.Request,
	rawID string,
) (db.Slip, db.User, db.Group, bool) {
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	id, valid := parseID(rawID)
	if !valid {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}

	dbStart := time.Now()
	slip, err := h.deps.Store.SlipByID(r.Context(), id)
	if errors.Is(err, db.ErrSlipNotFound) {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	if err != nil {
		h.serverError(w, err)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	if slip.GroupID != group.ID {
		member, err := h.deps.Store.IsMember(r.Context(), slip.GroupID, user.ID)
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		if !member {
			http.NotFound(w, r)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		group, err = h.deps.Store.GroupByID(r.Context(), slip.GroupID)
		if errors.Is(err, db.ErrGroupNotFound) {
			http.NotFound(w, r)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		h.setGroup(w, slip.GroupID)
	}
	if slip.Mode.IsVersus() && slip.Status == db.SlipOpen && h.deps.Slips != nil {
		if err := h.deps.Slips.AutoLockVersusIfDue(r.Context(), slip.ID); err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		refreshed, err := h.deps.Store.SlipByID(r.Context(), slip.ID)
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		slip = refreshed
	}
	AddDBTiming(r.Context(), time.Since(dbStart))
	return slip, user, group, true
}

// loadLeg guards the leg's slip and visibility for the active group, then runs
// loadSlip so a leg in another of the viewer's groups switches to that group.
func (h *slipHandlers) loadLeg(w http.ResponseWriter, r *http.Request, rawID string) (db.Leg, db.User, bool) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return db.Leg{}, db.User{}, false
	}
	leg, ok, err := resolveVisibleLeg(r.Context(), h.deps, user, group, rawID, h.deps.now())
	if err != nil {
		h.serverError(w, err)
		return db.Leg{}, db.User{}, false
	}
	if !ok {
		http.NotFound(w, r)
		return db.Leg{}, db.User{}, false
	}
	_, user, _, ok = h.loadSlip(w, r, strconv.FormatInt(leg.SlipID, 10))
	if !ok {
		return db.Leg{}, db.User{}, false
	}
	return leg, user, true
}

// resolveVisibleLeg loads a leg by raw ID for a viewer-facing read outside the
// /legs routes. It applies the same group check as loadSlip and slips.LegVisible
// at now. A malformed, missing, other-group, or hidden leg returns ok=false.
func resolveVisibleLeg(
	ctx context.Context,
	deps Dependencies,
	user db.User,
	group db.Group,
	rawID string,
	now time.Time,
) (db.Leg, bool, error) {
	if deps.Store == nil {
		return db.Leg{}, false, nil
	}
	id, valid := parseID(rawID)
	if !valid {
		return db.Leg{}, false, nil
	}
	leg, err := deps.Store.LegByID(ctx, id)
	if errors.Is(err, db.ErrLegNotFound) {
		return db.Leg{}, false, nil
	}
	if err != nil {
		return db.Leg{}, false, err
	}
	slip, err := deps.Store.SlipByID(ctx, leg.SlipID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return db.Leg{}, false, nil
	}
	if err != nil {
		return db.Leg{}, false, err
	}
	if slip.GroupID != group.ID {
		member, err := deps.Store.IsMember(ctx, slip.GroupID, user.ID)
		if err != nil {
			return db.Leg{}, false, err
		}
		if !member {
			return db.Leg{}, false, nil
		}
	}
	canSee, err := slips.LegVisible(ctx, deps.Store, slip, leg, user.ID, now)
	if err != nil {
		return db.Leg{}, false, err
	}
	if !canSee {
		return db.Leg{}, false, nil
	}
	return leg, true, nil
}

// requireActor returns the signed-in person and active group.
func (h *slipHandlers) requireActor(w http.ResponseWriter, r *http.Request) (db.User, db.Group, bool) {
	if h.deps.Store == nil || h.deps.Slips == nil {
		http.NotFound(w, r)
		return db.User{}, db.Group{}, false
	}
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return db.User{}, db.Group{}, false
	}
	group, ok := h.group(r.Context())
	if !ok {
		http.NotFound(w, r)
		return db.User{}, db.Group{}, false
	}
	return user, group, true
}

// user returns the signed-in person.
func (h *slipHandlers) user(ctx context.Context) (db.User, bool) {
	if h.deps.UserFrom == nil {
		return db.User{}, false
	}
	return h.deps.UserFrom(ctx)
}

// group returns the active group.
func (h *slipHandlers) group(ctx context.Context) (db.Group, bool) {
	if h.deps.GroupFrom == nil {
		return db.Group{}, false
	}
	return h.deps.GroupFrom(ctx)
}

// page builds the shell's data for a This week screen.
func (h *slipHandlers) page(r *http.Request, title string) Page {
	return h.pageWithTab(r, title, TabWeek)
}

// pageWithTab builds the shell's data for a page with an explicit tab. An empty
// tab leaves the bottom bar off.
func (h *slipHandlers) pageWithTab(r *http.Request, title string, tab Tab) Page {
	return h.deps.buildPage(r, title, tab)
}

// pageForGroup marks groupID as the active group in the top bar. Opening a
// slip or week from another of the viewer's groups switches the group, so the
// shell must show the one the page acts in.
func (h *slipHandlers) pageForGroup(r *http.Request, title string, groupID int64) Page {
	page := h.page(r, title)
	for i := range page.Groups {
		page.Groups[i].Current = page.Groups[i].ID == groupID
	}
	return page
}

// renderPage writes a full page.
func (h *slipHandlers) renderPage(w http.ResponseWriter, name string, data any) {
	h.renderPageCtx(context.Background(), w, name, data)
}

// renderPageCtx writes a full page and records render phase timing on ctx.
func (h *slipHandlers) renderPageCtx(ctx context.Context, w http.ResponseWriter, name string, data any) {
	start := time.Now()
	html, err := h.deps.Renderer.Render(name, data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("page", name).Msg("render page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(html)
}

// renderPartial writes one HTMX fragment.
func (h *slipHandlers) renderPartial(w http.ResponseWriter, name string, data any) {
	h.renderPartialCtx(context.Background(), w, name, data)
}

// renderPartialCtx writes one HTMX fragment and records render phase timing on ctx.
func (h *slipHandlers) renderPartialCtx(ctx context.Context, w http.ResponseWriter, name string, data any) {
	h.renderPartialStatus(ctx, w, http.StatusOK, name, data)
}

// renderPartialStatus writes one HTMX fragment with an explicit HTTP status
// code and records render phase timing on ctx.
func (h *slipHandlers) renderPartialStatus(
	ctx context.Context,
	w http.ResponseWriter,
	status int,
	name string,
	data any,
) {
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
	w.WriteHeader(status)
	_, _ = w.Write(html)
}

// respondError maps a service refusal to 422 and a missing row to 404.
func (h *slipHandlers) respondError(w http.ResponseWriter, err error) {
	if message, ok := fixableMessage(err); ok {
		http.Error(w, message, http.StatusUnprocessableEntity)
		return
	}
	switch {
	case errors.Is(err, db.ErrSlipNotFound),
		errors.Is(err, db.ErrLegNotFound),
		errors.Is(err, db.ErrSlipMemberNotFound),
		errors.Is(err, db.ErrUserNotFound),
		errors.Is(err, db.ErrScheduleNotFound):
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		h.serverError(w, err)
	}
}

// fixableMessage returns the short message a 422 shows.
func fixableMessage(err error) (string, bool) {
	for _, target := range ruleErrors {
		if errors.Is(err, target) {
			return target.Error(), true
		}
	}
	return "", false
}

// serverError logs err and answers 500.
func (h *slipHandlers) serverError(w http.ResponseWriter, err error) {
	h.deps.Logger.Error().Err(err).Msg("slip request")
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// writeFormError answers 422 with a message.
func (h *slipHandlers) writeFormError(w http.ResponseWriter, message string) {
	http.Error(w, message, http.StatusUnprocessableEntity)
}

// redirect sends the browser to target, or HTMX if the request came from it.
func (h *slipHandlers) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if strings.EqualFold(r.Header.Get("Hx-Request"), "true") {
		w.Header().Set("Hx-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}
	//nolint:gosec // target is an internal app path built by our handlers.
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// readForm parses a small submitted form.
func readForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	return r.ParseForm()
}

// parseID reads a positive integer.
func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// optionalFloat parses a blank-able line.
func optionalFloat(w http.ResponseWriter, raw string) (*float64, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, true
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		http.Error(w, "Line needs to be a number.", http.StatusUnprocessableEntity)
		return nil, false
	}
	return &parsed, true
}

func parseBoolFormValue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// parseActive reads a toggle form value. An empty value flips current.
func parseActive(raw string, current bool) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return !current, true
	case "1", "true", "on", "yes":
		return true, true
	case "0", "false", "off", "no":
		return false, true
	default:
		return false, false
	}
}

// weekIDFromForm reads the create form's week.
func weekIDFromForm(r *http.Request) int64 {
	id, _ := parseID(r.PostForm.Get("week_id"))
	return id
}

// weekLabel is the display name and default slip name for a week.
func weekLabel(week db.Week) string {
	return fmt.Sprintf("Week %d", week.WeekNum)
}

// weekOptionLabel tells weeks from different seasons apart in the create form.
func weekOptionLabel(week db.Week) string {
	if week.SeasonType == 3 {
		return fmt.Sprintf("%d Postseason %s", week.Season, weekLabel(week))
	}
	return fmt.Sprintf("%d %s", week.Season, weekLabel(week))
}

// titleSide capitalizes a side for display.
func titleSide(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "OVER":
		return "Over"
	case "UNDER":
		return "Under"
	case "YES":
		return "Yes"
	default:
		return ""
	}
}

// legSideBadge returns the O/U badge text and semantic CSS class for a leg side.
func legSideBadge(side *string) (badge, class string) {
	if side == nil {
		return "", ""
	}
	switch strings.ToUpper(strings.TrimSpace(*side)) {
	case "OVER":
		return "OVER", "badge-over"
	case "UNDER":
		return "UNDER", "badge-under"
	default:
		return "", ""
	}
}

// signedLine formats a spread line with its sign.
func signedLine(line float64) string {
	if line > 0 {
		return "+" + formatFloat(line)
	}
	return formatFloat(line)
}

// formatFloat prints a float without a trailing zero tail.
func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// formatWagerSummary formats a personal wager as a compact trigger label such
// as "$10 @ +118 (46% implied)".
func formatWagerSummary(wager db.Wager) string {
	stake := formatFloat(wager.Stake)
	if wager.Stake != math.Trunc(wager.Stake) {
		stake = fmt.Sprintf("%.2f", wager.Stake)
	}
	if wager.PriceSource == db.WagerPriceUnknown || wager.Odds == 0 {
		return fmt.Sprintf("$%s, price unknown", stake)
	}
	return fmt.Sprintf("$%s @ %s", stake, analyzer.FormatOddsWithImplied(wager.Odds))
}

func (h *slipHandlers) viewerWagerSummary(ctx context.Context, slipID, viewerID int64) (bool, string, error) {
	if h.deps.Store == nil || viewerID <= 0 {
		return false, "", nil
	}
	wager, found, err := h.deps.Store.WagerForUser(ctx, slipID, viewerID)
	if err != nil || !found {
		return false, "", err
	}
	return true, formatWagerSummary(wager), nil
}

func (h *slipHandlers) slipProcessOutcome(ctx context.Context, slip db.Slip) ProcessOutcomeView {
	recSvc := h.recordService()
	if recSvc == nil {
		return ProcessOutcomeView{}
	}
	outcome, err := recSvc.SlipProcessOutcome(ctx, slip)
	if err != nil {
		return ProcessOutcomeView{}
	}
	return newProcessOutcomeView(outcome)
}

// formatOdds prints an American price with a plus sign when positive.
func formatOdds(odds int) string {
	if odds > 0 {
		return fmt.Sprintf("+%d", odds)
	}
	return strconv.Itoa(odds)
}

// money prints a dollar amount with two decimals.
func money(value float64) string {
	return fmt.Sprintf("$%.2f", value)
}

// legGradedBy formats a leg's grader attribution for display, turning the
// internal "auto" marker into "Auto".
func legGradedBy(gradedBy *string) string {
	name := db.StringValue(gradedBy)
	if name == slips.AutoGraderName {
		return "Auto"
	}
	return name
}

// resultLabel formats a leg's result chip text, showing "Needs grading" for
// NEEDS_GRADING and appending the grader attribution when present.
func resultLabel(result, gradedBy string) string {
	if result == string(parlay.NeedsGrading) {
		return "Needs grading"
	}
	if gradedBy != "" {
		return result + " · " + gradedBy
	}
	return result
}

// resultClass colors a leg's result chip using semantic theme badge classes.
func resultClass(result string) string {
	switch result {
	case "WON":
		return "badge-won"
	case "LOST":
		return "badge-lost"
	case "NEEDS_GRADING":
		return "badge-push"
	case "PUSH", "VOID":
		return "badge-void"
	default:
		return "badge-pending"
	}
}

func slipLiveView(sp progress.SlipProgress, liveMode bool) SlipLiveView {
	if !sp.Show && !liveMode {
		return SlipLiveView{}
	}
	return SlipLiveView{
		Show:           true,
		State:          string(sp.State),
		ProgressPct:    roundPct(sp.ProgressPct),
		BarClass:       progressBarClass(sp.Tone),
		BadgeClass:     slipLiveBadgeClass(sp.State, sp.Tone),
		StatusLabel:    slipLiveStatusLabel(sp.State),
		Summary:        sp.Summary,
		LiveChance:     formatLiveChance(sp.State, sp.LiveProb),
		PreGameChance:  parlay.FormatChance(sp.PreGameProb),
		ProbDelta:      formatProbDelta(sp.ProbDelta, sp.ProbTrend),
		ProbTrend:      sp.ProbTrend,
		ScheduledCount: sp.ScheduledCount,
		Segments:       barSegmentViews(sp.Segments),
	}
}

func legLiveView(lp progress.LegProgress, liveMode bool) *LegLiveView {
	if !liveMode && !lp.HasLive {
		return nil
	}
	statLabel := lp.StatLabel
	if statLabel == "" {
		statLabel = legLiveStateLabel(lp.State)
	}
	return &LegLiveView{
		State:           string(lp.State),
		ProgressPct:     roundPct(lp.ProgressPct),
		GameProgressPct: roundPct(lp.GameProgressPct),
		BarClass:        progressBarClass(lp.Tone),
		StatLabel:       statLabel,
		PlayerStatLine:  lp.PlayerStatLine,
		ClockLabel:      lp.ClockLabel,
		LiveChance:      formatLiveChance(lp.State, lp.LiveProb),
		PreGameChance:   parlay.FormatChance(lp.PreGameProb),
		ProbDelta:       formatProbDelta(lp.ProbDelta, lp.ProbTrend),
		ProbTrend:       lp.ProbTrend,
		Tone:            lp.Tone,
		Segments:        barSegmentViews(lp.Segments),
	}
}

func slipChartView(sp progress.SlipProgress, chart progress.SlipChart) SlipChartView {
	if !chart.Show {
		return SlipChartView{}
	}
	overlays := make([]LegOverlayView, len(chart.LegOverlays))
	for i, ov := range chart.LegOverlays {
		overlays[i] = LegOverlayView{
			LegID:           ov.LegID,
			Label:           ov.Label,
			Tone:            ov.Tone,
			StrokeClass:     progressStrokeClass(ov.Tone),
			CurrentChance:   parlay.FormatChance(ov.CurrentProb),
			PreGameFullY:    ov.PreGameFullY,
			PathFull:        ov.PathFull,
			EndFullX:        ov.EndFullX,
			EndFullY:        ov.EndFullY,
			ScrubPointsJSON: marshalScrubPoints(ov.ScrubPoints),
		}
	}
	markers := make([]ChartMarkerView, len(chart.Markers))
	for i, m := range chart.Markers {
		markers[i] = ChartMarkerView{
			X:           m.X,
			AutoY:       m.AutoY,
			FullY:       m.FullY,
			Tone:        m.Tone,
			StrokeClass: progressStrokeClass(m.Tone),
			Kind:        m.Kind,
			Label:       m.Label,
			DeltaLabel:  m.DeltaLabel,
		}
	}
	return SlipChartView{
		Show:              true,
		AutoMaxPct:        chart.AutoMaxPct,
		MidAutoY:          chart.MidAutoY,
		MidAutoLabel:      chart.MidAutoLabel,
		PreGameAutoY:      chart.PreGameAutoY,
		PreGameAutoLabelY: preGameLabelY(chart.PreGameAutoY),
		PreGameFullY:      chart.PreGameFullY,
		PreGameFullLabelY: preGameLabelY(chart.PreGameFullY),
		PreGameLabel:      chart.PreGameLabel,
		IsLive:            chart.IsLive,
		SlipPathAuto:      chart.SlipPathAuto,
		SlipAreaAuto:      chart.SlipAreaAuto,
		SlipEndAutoX:      chart.SlipEndAutoX,
		SlipEndAutoY:      chart.SlipEndAutoY,
		SlipPathFull:      chart.SlipPathFull,
		SlipEndFullX:      chart.SlipEndFullX,
		SlipEndFullY:      chart.SlipEndFullY,
		WindowBreaks:      chart.WindowBreaks,
		StartLabel:        chart.StartLabel,
		EndLabel:          chart.EndLabel,
		StrokeClass:       progressStrokeClass(sp.Tone),
		Markers:           markers,
		ScrubPointsJSON:   marshalScrubPoints(chart.ScrubPoints),
		LegOverlays:       overlays,
	}
}

func preGameLabelY(y float64) float64 {
	if y < 18 {
		return y + 9
	}
	return y - 3
}

func marshalScrubPoints(points []progress.ChartScrubPoint) string {
	if len(points) == 0 {
		return ""
	}
	b, err := json.Marshal(points)
	if err != nil {
		return ""
	}
	return string(b)
}

func legSparklineView(spark progress.LegSparkline) LegSparklineView {
	if !spark.Show {
		return LegSparklineView{}
	}
	return LegSparklineView{
		Show:        true,
		Path:        spark.Path,
		BaseY:       spark.BaseY,
		EndX:        spark.EndX,
		EndY:        spark.EndY,
		Tone:        spark.Tone,
		StrokeClass: progressStrokeClass(spark.Tone),
	}
}

func progressStrokeClass(tone string) string {
	switch tone {
	case "won", "on_track":
		return "text-positive-ink"
	case "trailing", "lost":
		return "text-danger-ink"
	default:
		return "text-surface-ink-muted"
	}
}

func barSegmentViews(segs []progress.BarSegment) []BarSegmentView {
	if len(segs) == 0 {
		return nil
	}
	out := make([]BarSegmentView, len(segs))
	for i, seg := range segs {
		out[i] = BarSegmentView{
			FillPct:  roundPct(seg.FillPct),
			BarClass: progressBarClass(seg.Tone),
			Tone:     seg.Tone,
		}
	}
	return out
}

func formatProbDelta(delta float64, trend string) string {
	if trend == "" || trend == "flat" || math.IsNaN(delta) || math.IsInf(delta, 0) {
		return ""
	}
	pct := math.Round(delta * 100)
	if pct == 0 {
		return ""
	}
	if pct > 0 {
		return fmt.Sprintf("+%.0f%%", pct)
	}
	return fmt.Sprintf("%.0f%%", pct)
}

// espnScoreboardSource matches refresh.ScoreboardSource without importing
// internal/refresh (which would create a test import cycle via internal/sandbox).
const espnScoreboardSource = "espn:scoreboard"

func (h *slipHandlers) liveUpdatedStamp(ctx context.Context, legs []db.Leg) (iso, label string, err error) {
	keys := make([]string, 0, 1+len(legs))
	seen := make(map[string]bool, 1+len(legs))
	addKey := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	addKey(espnScoreboardSource)
	for _, leg := range legs {
		if leg.GameID != nil && *leg.GameID != "" {
			addKey(db.ArchiveSummaryKey(*leg.GameID))
		}
	}
	var latest time.Time
	for _, key := range keys {
		state, syncErr := h.deps.Store.SyncState(ctx, key)
		if errors.Is(syncErr, db.ErrSyncStateNotFound) {
			continue
		}
		if syncErr != nil {
			return "", "", syncErr
		}
		if state.FetchedAt.After(latest) {
			latest = state.FetchedAt
		}
	}
	if latest.IsZero() {
		return "", "", nil
	}
	u := latest.UTC()
	return u.Format(time.RFC3339), u.Format("3:04 PM") + " UTC", nil
}

func flattenLegViews(legsByUser map[int64][]LegView, n int) map[int64]LegView {
	out := make(map[int64]LegView, n)
	for _, userLegs := range legsByUser {
		for _, lv := range userLegs {
			out[lv.ID] = lv
		}
	}
	return out
}

func buildSlipCompounding(
	status db.SlipStatus,
	liveMode bool,
	analyzerLegs []analyzer.Leg,
	rawReview analyzer.SlipReview,
	memberViews []SlipMemberView,
	lockedGames []LockedGameGroup,
	legs []db.Leg,
	viewerID int64,
) SlipCompoundingView {
	if liveMode || (status != db.SlipOpen && status != db.SlipLocked) {
		return SlipCompoundingView{}
	}
	orderedLegs := orderedAnalyzerLegsForSlip(analyzerLegs, status, memberViews, lockedGames)
	breakdown := analyzer.BuildChanceBreakdown(orderedLegs, rawReview)
	view := newSlipCompoundingView(breakdown)
	applyPlayerEstimateComparison(&view, breakdown, legs, viewerID)
	return view
}

func orderedAnalyzerLegsForSlip(
	analyzerLegs []analyzer.Leg,
	status db.SlipStatus,
	members []SlipMemberView,
	lockedGames []LockedGameGroup,
) []analyzer.Leg {
	if len(analyzerLegs) == 0 {
		return nil
	}
	byID := make(map[int64]analyzer.Leg, len(analyzerLegs))
	for _, leg := range analyzerLegs {
		byID[leg.ID] = leg
	}
	ordered := make([]analyzer.Leg, 0, len(analyzerLegs))
	appendID := func(id int64) {
		if leg, ok := byID[id]; ok {
			ordered = append(ordered, leg)
			delete(byID, id)
		}
	}
	if status == db.SlipLocked {
		for _, group := range lockedGames {
			for _, lv := range group.Legs {
				appendID(lv.ID)
			}
		}
	} else {
		for _, member := range members {
			for _, lv := range member.Legs {
				appendID(lv.ID)
			}
		}
	}
	for _, leg := range analyzerLegs {
		appendID(leg.ID)
	}
	return ordered
}

func firstName(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return strings.TrimSpace(name)
	}
	return fields[0]
}

func lockedLegMarketOrder(marketType string) int {
	switch strings.ToUpper(strings.TrimSpace(marketType)) {
	case "SPREAD", "TOTAL", "MONEYLINE", "ML", "TEAM_TOTAL":
		return 0
	default:
		return 1
	}
}

func buildLockedGames(
	legs []db.Leg,
	games []db.Game,
	media legMediaIndex,
	legViewByID map[int64]LegView,
) []LockedGameGroup {
	gameByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gameByID[g.ID] = g
	}
	rawLegByID := make(map[int64]db.Leg, len(legs))
	legsByGame := make(map[string][]LegView)
	for _, leg := range legs {
		rawLegByID[leg.ID] = leg
		lv, ok := legViewByID[leg.ID]
		if !ok {
			continue
		}
		gid := ""
		if leg.GameID != nil {
			gid = *leg.GameID
		}
		if gid != "" {
			if _, found := gameByID[gid]; !found {
				gid = ""
			}
		}
		legsByGame[gid] = append(legsByGame[gid], lv)
	}

	groups := make([]LockedGameGroup, 0, len(legsByGame))
	for gid, groupLegs := range legsByGame {
		slices.SortFunc(groupLegs, func(a, b LegView) int {
			if c := cmp.Compare(
				lockedLegMarketOrder(rawLegByID[a.ID].MarketType),
				lockedLegMarketOrder(rawLegByID[b.ID].MarketType),
			); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		if gid == "" {
			groups = append(groups, LockedGameGroup{
				Matchup: "Other legs",
				Legs:    groupLegs,
			})
			continue
		}
		g := gameByID[gid]
		var kickoffISO, kickoffLabel string
		if !g.Kickoff.IsZero() {
			kickoffISO = g.Kickoff.UTC().Format(time.RFC3339)
			kickoffLabel = g.Kickoff.UTC().Format("Mon 3:04 PM") + " UTC"
		}
		groups = append(groups, LockedGameGroup{
			GameID:       g.ID,
			Matchup:      g.AwayTeam + " @ " + g.HomeTeam,
			AwayTeam:     g.AwayTeam,
			HomeTeam:     g.HomeTeam,
			AwayLogo:     media.teamLogos[g.AwayTeam],
			HomeLogo:     media.teamLogos[g.HomeTeam],
			KickoffISO:   kickoffISO,
			KickoffLabel: kickoffLabel,
			Legs:         groupLegs,
		})
	}

	slices.SortFunc(groups, func(a, b LockedGameGroup) int {
		if (a.GameID == "") != (b.GameID == "") {
			if a.GameID == "" {
				return 1
			}
			return -1
		}
		if a.GameID != "" && b.GameID != "" {
			if c := gameByID[a.GameID].Kickoff.Compare(gameByID[b.GameID].Kickoff); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.GameID, b.GameID)
	})
	return groups
}

func buildLiveGames(
	legs []db.Leg,
	games []db.Game,
	media legMediaIndex,
	legViewByID map[int64]LegView,
	legProgs map[int64]progress.LegProgress,
) []LiveGameGroup {
	grouped := progress.GroupLiveGames(legs, games, legProgs)
	groups := make([]LiveGameGroup, 0, len(grouped))
	for _, grp := range grouped {
		groupLegs := make([]LegView, 0, len(grp.LegIDs))
		for _, id := range grp.LegIDs {
			if lv, ok := legViewByID[id]; ok {
				groupLegs = append(groupLegs, lv)
			}
		}
		if len(groupLegs) == 0 {
			continue
		}
		if grp.Status == "UNLINKED" || grp.Game == nil {
			groups = append(groups, LiveGameGroup{
				Matchup: "Other legs",
				Status:  "UNLINKED",
				Legs:    groupLegs,
			})
			continue
		}
		g := *grp.Game
		scoreLabel := ""
		if g.Status != db.GameScheduled && g.AwayScore != nil && g.HomeScore != nil {
			scoreLabel = fmt.Sprintf("%d - %d", *g.AwayScore, *g.HomeScore)
		}
		var kickoffISO, kickoffLabel string
		if !g.Kickoff.IsZero() {
			kickoffISO = g.Kickoff.UTC().Format(time.RFC3339)
			kickoffLabel = g.Kickoff.UTC().Format("Mon 3:04 PM") + " UTC"
		}
		var situation string
		if g.Status == db.GameLive && g.Situation != nil {
			situation = *g.Situation
		}
		quarters := make([]GameQuarterView, len(grp.Quarters))
		for i, q := range grp.Quarters {
			quarters[i] = GameQuarterView{
				Label:   q.Label,
				FillPct: q.FillPct,
			}
		}
		groups = append(groups, LiveGameGroup{
			GameID:          grp.GameID,
			Matchup:         g.AwayTeam + " @ " + g.HomeTeam,
			AwayTeam:        g.AwayTeam,
			HomeTeam:        g.HomeTeam,
			AwayLogo:        media.teamLogos[g.AwayTeam],
			HomeLogo:        media.teamLogos[g.HomeTeam],
			ScoreLabel:      scoreLabel,
			Status:          grp.Status,
			ClockLabel:      grp.ClockLabel,
			Situation:       situation,
			KickoffISO:      kickoffISO,
			KickoffLabel:    kickoffLabel,
			GameProgressPct: grp.GameProgressPct,
			Quarters:        quarters,
			NotablePlays:    notablePlayViews(grp.NotablePlays),
			Legs:            groupLegs,
		})
	}
	return groups
}

func notablePlayViews(plays []progress.NotablePlay) []NotablePlayView {
	if len(plays) == 0 {
		return nil
	}
	out := make([]NotablePlayView, len(plays))
	for i, p := range plays {
		sentiment, label, dotClass, textClass, badgeClass := playSentimentStyle(p.Sentiment)
		impacts := make([]NotablePlayImpactView, len(p.Impacts))
		for j, imp := range p.Impacts {
			impSentiment, _, impDotClass, _, impBadgeClass := playSentimentStyle(imp.Sentiment)
			impacts[j] = NotablePlayImpactView{
				Selection:  imp.Selection,
				Sentiment:  impSentiment,
				Summary:    imp.Summary,
				DotClass:   impDotClass,
				BadgeClass: impBadgeClass,
			}
		}
		out[i] = NotablePlayView{
			ID:                  p.ID,
			ClockLabel:          p.ClockLabel,
			GamePct:             roundPct(p.GamePct),
			Text:                p.Text,
			TeamAbbrev:          p.TeamAbbrev,
			ScoringPlay:         p.ScoringPlay,
			Turnover:            p.Turnover,
			Sentiment:           sentiment,
			SentimentLabel:      label,
			SentimentBadgeClass: badgeClass,
			DotClass:            dotClass,
			TextClass:           textClass,
			Impacts:             impacts,
		}
	}
	return out
}

func playSentimentStyle(s progress.PlaySentiment) (sentiment, label, dotClass, textClass, badgeClass string) {
	switch s {
	case progress.SentimentHelps:
		return string(
			s,
		), "Helps parlay", "bg-positive", "font-medium text-positive-ink", "bg-positive-soft text-positive-ink"
	case progress.SentimentHurts:
		return string(s), "Hurts parlay", "bg-danger", "font-medium text-danger-ink", "bg-danger-soft text-danger-ink"
	case progress.SentimentMixed:
		return string(
			s,
		), "Mixed impact", "bg-warning", "font-medium text-warning-ink", "bg-warning-soft text-warning-ink"
	default:
		return string(
			progress.SentimentNeutral,
		), "Notable play", "bg-surface-ink-muted", "text-surface-2-ink-muted", "bg-surface-2 text-surface-2-ink-muted"
	}
}

func roundPct(pct float64) int {
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		return 0
	}
	return min(max(int(math.Round(pct)), 0), 100)
}

func formatLiveChance(state progress.State, prob float64) string {
	switch state {
	case progress.StateCashed:
		return "100%"
	case progress.StateBusted:
		return "0%"
	case progress.StatePush, progress.StateVoid:
		return ""
	default:
		return parlay.FormatChance(prob)
	}
}

func progressBarClass(tone string) string {
	switch tone {
	case "won", "on_track":
		return "bg-positive"
	case "trailing":
		return "bg-warning"
	case "lost":
		return "bg-danger"
	default:
		return "bg-line-strong"
	}
}

func slipLiveBadgeClass(state progress.State, tone string) string {
	switch state {
	case progress.StateCashed:
		return "border-positive bg-positive-soft text-positive-ink"
	case progress.StateBusted:
		return "border-danger bg-danger-soft text-danger-ink"
	case progress.StateLive:
		if tone == "trailing" {
			return "border-warning bg-warning-soft text-warning-ink"
		}
		return "border-positive bg-positive-soft text-positive-ink"
	default:
		return "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	}
}

func slipLiveStatusLabel(state progress.State) string {
	switch state {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StateLive:
		return "Live"
	case progress.StatePush:
		return "Push"
	default:
		return "Scheduled"
	}
}

func legLiveStateLabel(state progress.State) string {
	switch state {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StatePush:
		return "Push"
	case progress.StateVoid:
		return "Void"
	case progress.StateScheduled:
		return "Upcoming"
	case progress.StateUnavailable:
		return "Stats unavailable"
	default:
		return ""
	}
}
