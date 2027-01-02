package web

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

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
	Pitch                 string
	CanEditPitch          bool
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
	applyLegOverlayFallback(legsByUser, legProgs, slipChart.LegOverlays)
	applySlipOverlayFallback(&slipProg, legProgs, slipChart.LegOverlays)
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
	liveView.Chart = slipChartView(slipProg, slipChart, visibleLegs)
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
		Pitch:                 slip.Pitch,
		CanEditPitch:          canEditSlipPitch(viewerIsMember, slip.Status),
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
		if next.Placed {
			view.Detail = "You marked this slip placed. Waiting for kickoff."
		} else {
			view.Detail = "Slip is finalized. Place your bet and mark it placed."
		}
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
