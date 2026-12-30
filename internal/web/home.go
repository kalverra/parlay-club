package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

// HomePage is the group list a signed-in person lands on.
type HomePage struct {
	Page
	Cards      []HomeCard
	SoloCards  []HomeCard
	GroupCards []HomeCard
}

// HomeCard is one group on the landing list.
type HomeCard struct {
	ID               int64
	Name             string
	Summary          string
	MemberCount      int
	PlayerCountLabel string
	IsSolo           bool
	HasActiveSlip    bool
	Mode             ModePresentation
	RecordSummary    string
	Members          []User
}

// ScheduleView holds schedule data formatted for templates.
type ScheduleView struct {
	ID            int64
	Name          string
	SlateScope    db.SlateScope
	ScopeBadge    string
	Mode          ModePresentation
	IsVersus      bool
	RulesSummary  string
	LegsPerMember int
	IsActive      bool
}

const recentSlipsLimit = 5

// DraftSlipCard summarizes an uncommitted solo draft on the group week page.
type DraftSlipCard struct {
	ID            int64
	PickCount     int
	Summary       string
	PriceChance   PriceChanceView
	ProfitPreview string
	ContinueHref  string
	DiscardURL    string
}

// GroupOverviewPage is the per-group landing page showing active/upcoming
// spotlight slips, a group record snapshot, recent slips, recurring schedules,
// and members.
type GroupOverviewPage struct {
	Page
	Group          db.Group
	Week           *db.Week
	NextWeekLabel  string
	IsSolo         bool
	DraftHref      string
	BoostDraftHref string
	Draft          *DraftSlipCard
	Spotlight      []SpotlightSlipCard
	PickEm         PickEmOverviewCard
	Record         GroupRecordSnapshot
	LatestRecap    *RecapLinkView
	RecentSlips    []RecentSlipCard
	Schedules      []ScheduleView
	Members        []User
}

// PickEmOverviewCard is the compact weekly Pick-Em status card on the group
// overview page.
type PickEmOverviewCard struct {
	Show        bool
	WeekLabel   string
	PickedCount int
	TotalGames  int
	Summary     string
	ActionLabel string
	Href        string
}

// SpotlightSlipCard is an active or upcoming slip featured in the group
// overview hero.
type SpotlightSlipCard struct {
	ID             int64
	Name           string
	WeekLabel      string
	ScopeBadge     string
	Mode           ModePresentation
	IsVersus       bool
	IsSinglePlayer bool
	RulesSummary   string
	NextStep       string
	Step           slips.Step
	Deadline       *DeadlineView
	MemberCount    int
	PicksCount     int
	TotalPicks     int
	PlacedCount    int
	Progress       string
	Live           SlipLiveView
	ActionLabel    string
	ActionHref     string
}

// GroupRecordSnapshot is the compact 3-metric record summary on the group
// overview page.
type GroupRecordSnapshot struct {
	HasSlips   bool
	Season     int
	Record     string
	Wins       int
	Losses     int
	Pushes     int
	TotalSlips int
	Streak     string
}

// RecentSlipCard is one completed or closed slip in the group overview's
// recent slips list.
type RecentSlipCard struct {
	ID             int64
	Name           string
	WeekLabel      string
	ScopeBadge     string
	Mode           ModePresentation
	IsVersus       bool
	IsSinglePlayer bool
	ResultLabel    string
	ResultTone     string
	ResultClass    string
	Href           string
}

// isSpotlightSlip reports whether a slip in the current or upcoming week
// should appear in the group overview hero rather than the recent slips list.
func isSpotlightSlip(slip db.Slip, next slips.Next, games []db.Game, now time.Time) bool {
	if slip.Status == db.SlipGraded {
		return false
	}
	switch next.Step {
	case slips.StepPick, slips.StepFinalize, slips.StepJoin, slips.StepWaiting, slips.StepExport, slips.StepLive:
		return true
	}
	if slip.Status == db.SlipLocked {
		for _, g := range slips.FilterGamesForSlip(games, slip) {
			if g.Status == db.GameLive || now.Before(g.Kickoff) {
				return true
			}
		}
	}
	return false
}

type groupOverviewSlip struct {
	slips.View
	Week db.Week
}

type groupOverviewInput struct {
	Page            Page
	Group           db.Group
	ActiveWeek      *db.Week
	NextWeek        *db.Week
	WeekSlips       []groupOverviewSlip
	WeekGames       []db.Game
	WeekOdds        []db.Odds
	PickEmPicks     []db.PickEmPick
	RecentSlips     []db.RecentSlipRow
	RecentSlipViews map[int64]slips.View
	RecordSeason    int
	GradedSlips     []db.GradedSlip
	LatestRecap     *RecapLinkView
	Schedules       []db.GroupSlipSchedule
	GroupMembers    []db.User
	DraftSlip       *db.Slip
	DraftLegs       []db.Leg
	ViewerID        int64
	Now             time.Time
}

func buildGroupOverviewPage(in groupOverviewInput) GroupOverviewPage {
	type spotlightItem struct {
		card SpotlightSlipCard
		next slips.Next
	}

	weekEval := progress.NewWeek(in.WeekGames, in.WeekOdds)
	spotlightItems := make([]spotlightItem, 0, len(in.WeekSlips))
	spotlightIDs := make(map[int64]bool, len(in.WeekSlips))
	for _, ws := range in.WeekSlips {
		next := ws.Next
		if !isSpotlightSlip(ws.Slip, next, in.WeekGames, in.Now) {
			continue
		}
		var deadline *DeadlineView
		if next.Deadline != nil {
			deadline = newDeadlineView(in.WeekGames, *next.Deadline)
		}
		displayMode := slips.EffectiveDisplayMode(ws.Slip, len(in.GroupMembers), len(ws.Members))
		var rulesSummary string
		if ws.Slip.Mode.IsVersus() {
			rulesSummary = slips.VersusRuleSummary(ws.Slip.Rules)
		}
		placedCount, progressSummary := slipProgressSummary(
			displayMode, ws.Members, ws.LegCount, ws.Slip.LegsPerMember,
		)
		evalLegs := ws.Visible
		if ws.Slip.Mode.IsVersus() {
			evalLegs = legsForUser(ws.Visible, in.ViewerID)
		}
		slipEval := weekEval.Evaluate(evalLegs)
		actionLabel := "Open slip"
		actionHref := fmt.Sprintf("/slips/%d", ws.Slip.ID)
		switch next.Step {
		case slips.StepPick:
			actionLabel = next.Label()
			actionHref = fmt.Sprintf("/slips/%d/pick", ws.Slip.ID)
		case slips.StepLive:
			actionLabel = "Watch live"
		}

		spotlightIDs[ws.Slip.ID] = true
		spotlightItems = append(spotlightItems, spotlightItem{
			card: SpotlightSlipCard{
				ID:             ws.Slip.ID,
				Name:           ws.Slip.Name,
				WeekLabel:      weekLabel(ws.Week),
				ScopeBadge:     scopeBadge(ws.Slip),
				Mode:           modePresentation(displayMode),
				IsVersus:       displayMode == slips.DisplayModeVersus,
				IsSinglePlayer: displayMode == slips.DisplayModeSinglePlayer,
				RulesSummary:   rulesSummary,
				NextStep:       next.Label(),
				Step:           next.Step,
				Deadline:       deadline,
				MemberCount:    len(ws.Members),
				PicksCount:     ws.LegCount,
				TotalPicks:     len(ws.Members) * ws.Slip.LegsPerMember,
				PlacedCount:    placedCount,
				Progress:       progressSummary,
				Live:           slipLiveView(slipEval.Slip, false),
				ActionLabel:    actionLabel,
				ActionHref:     actionHref,
			},
			next: next,
		})
	}

	slices.SortStableFunc(spotlightItems, func(a, b spotlightItem) int {
		if betterStep(a.next, b.next) {
			return -1
		}
		if betterStep(b.next, a.next) {
			return 1
		}
		return 0
	})

	spotlight := make([]SpotlightSlipCard, len(spotlightItems))
	for i, item := range spotlightItems {
		spotlight[i] = item.card
	}

	recent := make([]RecentSlipCard, 0, min(recentSlipsLimit, len(in.RecentSlips)))
	for _, row := range in.RecentSlips {
		if spotlightIDs[row.Slip.ID] {
			continue
		}
		label, tone := recentSlipResult(row.Slip)
		resultClass := recentResultClass(tone)
		view, hasView := in.RecentSlipViews[row.Slip.ID]
		slipMemberCount := len(in.GroupMembers)
		if hasView {
			slipMemberCount = len(view.Members)
		}
		displayMode := slips.EffectiveDisplayMode(row.Slip, len(in.GroupMembers), slipMemberCount)
		if displayMode == slips.DisplayModeVersus && row.Slip.Status == db.SlipGraded {
			entry := record.BuildVersusSlipEntry(
				db.GradedSlip(row),
				view.Visible,
				in.GroupMembers,
			)
			label, resultClass = versusOutcomeStamp(entry)
			tone = versusReasonTone(entry)
		}
		recent = append(recent, RecentSlipCard{
			ID:             row.Slip.ID,
			Name:           row.Slip.Name,
			WeekLabel:      weekLabel(row.Week),
			ScopeBadge:     scopeBadge(row.Slip),
			Mode:           modePresentation(displayMode),
			IsVersus:       displayMode == slips.DisplayModeVersus,
			IsSinglePlayer: displayMode == slips.DisplayModeSinglePlayer,
			ResultLabel:    label,
			ResultTone:     tone,
			ResultClass:    resultClass,
			Href:           fmt.Sprintf("/slips/%d", row.Slip.ID),
		})
		if len(recent) >= recentSlipsLimit {
			break
		}
	}

	members := make([]User, 0, len(in.GroupMembers))
	for _, m := range in.GroupMembers {
		members = append(members, NewUser(m))
	}

	var nextWeekLabel string
	if in.NextWeek != nil {
		nextWeekLabel = weekLabel(*in.NextWeek)
	}
	isSolo := len(in.GroupMembers) == 1
	var draftHref string
	var boostDraftHref string
	if isSolo && in.NextWeek != nil {
		draftHref = fmt.Sprintf("/slips/draft?week=%d", in.NextWeek.ID)
		boostDraftHref = fmt.Sprintf("/slips/draft?week=%d&boost_open=1", in.NextWeek.ID)
	}

	return GroupOverviewPage{
		Page:           in.Page,
		Group:          in.Group,
		Week:           in.ActiveWeek,
		NextWeekLabel:  nextWeekLabel,
		IsSolo:         isSolo,
		DraftHref:      draftHref,
		BoostDraftHref: boostDraftHref,
		Draft:          buildDraftSlipCard(in.DraftSlip, in.DraftLegs, in.WeekOdds),
		Spotlight:      spotlight,
		PickEm:         buildPickEmOverviewCard(in.ActiveWeek, in.WeekGames, in.PickEmPicks, in.ViewerID),
		Record:         buildGroupRecordSnapshot(in.RecordSeason, in.GradedSlips),
		LatestRecap:    in.LatestRecap,
		RecentSlips:    recent,
		Schedules:      buildScheduleViews(in.Schedules, len(in.GroupMembers)),
		Members:        members,
	}
}

func buildDraftSlipCard(draft *db.Slip, legs []db.Leg, weekOdds []db.Odds) *DraftSlipCard {
	if draft == nil || len(legs) == 0 {
		return nil
	}
	pickWord := "picks"
	if len(legs) == 1 {
		pickWord = "pick"
	}
	parts := []string{fmt.Sprintf("%d %s", len(legs), pickWord)}
	combinedLegs := make([]parlay.Leg, 0, len(legs))
	for _, leg := range legs {
		if leg.Odds == 0 {
			continue
		}
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Odds),
			Result:  leg.Result,
		})
	}
	var priceChance PriceChanceView
	var profitPreview string
	if len(combinedLegs) > 0 {
		combined := parlay.CombinedOdds(combinedLegs)
		if combined > 1 {
			american := parlay.DecimalToAmerican(combined)
			chance := combineLegHitsForOdds(legs, resolverLegHits(legs, analyzer.NewFairProbResolver(weekOdds)))
			if chance.Percent == "" {
				chance = analyzer.HitChanceFromPrice(american)
			}
			priceChance = newPriceChanceView(american, chance)
			if profit, _, ok := parlay.PayoutPreview(parlay.DefaultPreviewStake, combined); ok {
				profitPreview = fmt.Sprintf("%s profits %s",
					parlay.FormatDollars(parlay.DefaultPreviewStake),
					parlay.FormatDollars(profit),
				)
			}
		}
	}
	return &DraftSlipCard{
		ID:            draft.ID,
		PickCount:     len(legs),
		Summary:       strings.Join(parts, " · "),
		PriceChance:   priceChance,
		ProfitPreview: profitPreview,
		ContinueHref:  fmt.Sprintf("/slips/%d/pick", draft.ID),
		DiscardURL:    fmt.Sprintf("/slips/%d/discard", draft.ID),
	}
}

func buildPickEmOverviewCard(
	activeWeek *db.Week,
	weekGames []db.Game,
	picks []db.PickEmPick,
	viewerID int64,
) PickEmOverviewCard {
	if activeWeek == nil || len(weekGames) == 0 {
		return PickEmOverviewCard{}
	}
	picked := 0
	for _, p := range picks {
		if p.UserID == viewerID {
			picked++
		}
	}
	total := len(weekGames)
	label := weekLabel(*activeWeek)
	summary := fmt.Sprintf("Make your %s picks", label)
	actionLabel := "Pick games"
	if picked > 0 {
		summary = fmt.Sprintf("%d of %d picked", picked, total)
		if picked >= total {
			actionLabel = "View picks"
		} else {
			actionLabel = "Finish picks"
		}
	}
	return PickEmOverviewCard{
		Show:        true,
		WeekLabel:   label,
		PickedCount: picked,
		TotalGames:  total,
		Summary:     summary,
		ActionLabel: actionLabel,
		Href:        fmt.Sprintf("/pickem?week=%d", activeWeek.ID),
	}
}

func buildGroupRecordSnapshot(season int, gradedSlips []db.GradedSlip) GroupRecordSnapshot {
	book := record.BuildFromGradedSlips(season, gradedSlips)
	rec := fmt.Sprintf("%d-%d", book.Wins, book.Losses)
	if book.Pushes > 0 {
		rec = fmt.Sprintf("%d-%d-%d", book.Wins, book.Losses, book.Pushes)
	}
	streak := "–"
	if book.CurrentWin > 0 {
		streak = fmt.Sprintf("W%d", book.CurrentWin)
	} else if book.CurrentLoss > 0 {
		streak = fmt.Sprintf("L%d", book.CurrentLoss)
	}
	return GroupRecordSnapshot{
		HasSlips:   book.TotalSlips > 0,
		Season:     season,
		Record:     rec,
		Wins:       book.Wins,
		Losses:     book.Losses,
		Pushes:     book.Pushes,
		TotalSlips: book.TotalSlips,
		Streak:     streak,
	}
}

func recentSlipResult(slip db.Slip) (label, tone string) {
	if slip.Status != db.SlipGraded {
		return "Closed", "closed"
	}
	switch slip.Result {
	case parlay.Won:
		return "Won", "won"
	case parlay.Lost:
		return "Lost", "lost"
	case parlay.Push, parlay.Void:
		return "Push", "push"
	default:
		return "Closed", "closed"
	}
}

func recentResultClass(tone string) string {
	switch tone {
	case "won":
		return "badge-won"
	case "lost":
		return "badge-lost"
	case "push":
		return "badge-push"
	default:
		return "badge-pending"
	}
}

func versusReasonTone(entry record.VersusSlipEntry) string {
	switch {
	case entry.WinnerIsHouse:
		return "lost"
	case entry.CasherCount > 0:
		return "won"
	case entry.EnteredCount > 0:
		return "push"
	default:
		return "lost"
	}
}

func slipProgressSummary(
	displayMode slips.DisplayMode,
	members []slips.MemberState,
	legCount int,
	legsPerMember int,
) (placedCount int, progress string) {
	for _, m := range members {
		if m.PlacedAt != nil {
			placedCount++
		}
	}
	if displayMode == slips.DisplayModeSinglePlayer {
		return placedCount, fmt.Sprintf("Solo · %d/%d picks", legCount, len(members)*legsPerMember)
	}
	memberLabel := fmt.Sprintf("%d members", len(members))
	if len(members) == 1 {
		memberLabel = "1 member"
	}
	return placedCount, fmt.Sprintf("%s · %d/%d picks", memberLabel, legCount, len(members)*legsPerMember)
}

func buildScheduleViews(schedules []db.GroupSlipSchedule, groupMemberCount int) []ScheduleView {
	views := make([]ScheduleView, 0, len(schedules))
	for _, s := range schedules {
		displayMode := slips.EffectiveDisplayMode(
			db.Slip{Mode: s.Mode, Rules: s.Rules},
			groupMemberCount,
			groupMemberCount,
		)
		var rulesSummary string
		if s.Mode.IsVersus() {
			rulesSummary = slips.VersusRuleSummary(s.Rules)
		}
		views = append(views, ScheduleView{
			ID:            s.ID,
			Name:          s.Name,
			SlateScope:    s.SlateScope,
			ScopeBadge:    s.SlateScope.Label(),
			Mode:          modePresentation(displayMode),
			IsVersus:      displayMode == slips.DisplayModeVersus,
			RulesSummary:  rulesSummary,
			LegsPerMember: s.LegsPerMember,
			IsActive:      s.IsActive,
		})
	}
	return views
}

// scopeBadge returns the display label for a slip's slate scope badge.
func scopeBadge(slip db.Slip) string {
	return slips.ScopeBadge(slip)
}

// home lists every group the person belongs to, oldest first. A person with one
// group skips the list and lands on that group's week. The list carries no live
// stream; app.js refetches it when the tab becomes visible.
func (h *slipHandlers) home(w http.ResponseWriter, r *http.Request) {
	page := h.pageWithTab(r, "Groups", TabGroups)
	if h.deps.Store == nil {
		h.renderHome(w, r, page, nil)
		return
	}

	user, ok := h.user(r.Context())
	if !ok {
		h.renderHome(w, r, page, nil)
		return
	}
	ctx := r.Context()
	dbStart := time.Now()
	groupList, err := h.deps.Store.ForUser(ctx, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))

	cards := make([]HomeCard, 0, len(groupList))
	now := h.deps.now()
	week, hasWeek, ok := h.latestWeek(w, r)
	if !ok {
		return
	}
	var games []db.Game
	if hasWeek && len(groupList) > 0 {
		dbStart := time.Now()
		var err error
		games, err = h.deps.Store.GamesForWeek(ctx, week.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		AddDBTiming(ctx, time.Since(dbStart))
	}
	var activeWeek *db.Week
	if hasWeek {
		activeWeek = &week
	}
	for _, group := range groupList {
		dbStart := time.Now()
		members, err := h.deps.Store.Members(ctx, group.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		AddDBTiming(ctx, time.Since(dbStart))

		memberViews := make([]User, 0, len(members))
		for _, member := range members {
			memberViews = append(memberViews, NewUser(member))
		}
		card := HomeCard{
			ID:               group.ID,
			Name:             group.Name,
			Summary:          "No slip yet",
			MemberCount:      len(members),
			PlayerCountLabel: fmt.Sprintf("%dP", len(members)),
			IsSolo:           len(members) <= 1,
			Members:          memberViews,
		}
		if hasWeek {
			dbStart := time.Now()
			groupSlips, err := h.deps.Store.SlipsForWeek(ctx, group.ID, week.ID)
			if err != nil {
				h.serverError(w, err)
				return
			}
			AddDBTiming(ctx, time.Since(dbStart))
			if len(groupSlips) > 0 {
				state, ok := h.groupWeekSummary(w, r, groupSlips, games, week.ID, user.ID, now)
				if !ok {
					return
				}
				card.Summary = state.Label
				card.HasActiveSlip = state.Active
				if state.HasSlip {
					card.Mode = modePresentation(slips.EffectiveDisplayMode(
						state.Slip, len(members), state.SlipMemberCount,
					))
				}
			}
		}
		if card.IsSolo {
			card.Mode = modePresentation(slips.DisplayModeSinglePlayer)
			season, ok := h.overviewRecordSeason(w, r, group.ID, activeWeek, now)
			if !ok {
				return
			}
			dbStart := time.Now()
			gradedSlips, err := h.deps.Store.GradedSlipsForGroupSeason(ctx, group.ID, season)
			if err != nil {
				h.serverError(w, err)
				return
			}
			AddDBTiming(ctx, time.Since(dbStart))
			card.RecordSummary = homeRecordSummary(season, gradedSlips)
		}
		cards = append(cards, card)
	}

	if len(cards) == 1 && !isHTMX(r) {
		h.redirect(w, r, fmt.Sprintf("/groups/%d/week", cards[0].ID))
		return
	}
	h.renderHome(w, r, page, cards)
}

// latestWeek returns the latest stored week, and whether there is one.
func (h *slipHandlers) latestWeek(w http.ResponseWriter, r *http.Request) (db.Week, bool, bool) {
	ctx := r.Context()
	dbStart := time.Now()
	week, err := h.deps.Store.LatestWeek(ctx)
	if err != nil && !errors.Is(err, db.ErrWeekNotFound) {
		h.serverError(w, err)
		return db.Week{}, false, false
	}
	AddDBTiming(ctx, time.Since(dbStart))
	if errors.Is(err, db.ErrWeekNotFound) {
		return db.Week{}, false, true
	}
	return week, true, true
}

// homeWeekState summarizes the slip that headlines a group's Home card.
type homeWeekState struct {
	Label           string
	Slip            db.Slip
	SlipMemberCount int
	HasSlip         bool
	Active          bool
}

// groupWeekSummary picks the highest-priority next-step summary across all of
// a group's slips in the week. It writes the error response and returns false
// when a query fails.
func (h *slipHandlers) groupWeekSummary(
	w http.ResponseWriter,
	r *http.Request,
	groupSlips []db.Slip,
	games []db.Game,
	weekID int64,
	viewerID int64,
	now time.Time,
) (homeWeekState, bool) {
	var best slips.Next
	var bestSlip db.Slip
	var bestMemberCount int
	hasBest := false
	ctx := r.Context()
	dbStart := time.Now()
	views, err := slips.LoadViews(
		ctx,
		h.deps.Store,
		groupSlips,
		viewerID,
		now,
		map[int64][]db.Game{weekID: games},
	)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return homeWeekState{}, false
	}
	for _, view := range views {
		next := view.Next
		if !hasBest || betterStep(next, best) {
			best = next
			bestSlip = view.Slip
			bestMemberCount = len(view.Members)
			hasBest = true
		}
	}
	if !hasBest {
		return homeWeekState{Label: "No slip yet"}, true
	}
	return homeWeekState{
		Label:           best.Label(),
		Slip:            bestSlip,
		SlipMemberCount: bestMemberCount,
		HasSlip:         true,
		Active:          best.Step != slips.StepDone,
	}, true
}

func homeRecordSummary(season int, gradedSlips []db.GradedSlip) string {
	snapshot := buildGroupRecordSnapshot(season, gradedSlips)
	if snapshot.Streak == "–" {
		return snapshot.Record
	}
	return fmt.Sprintf("%s (%s)", snapshot.Record, snapshot.Streak)
}

// betterStep reports whether candidate should headline a group card ahead of
// current: live slips beat actionable steps, which beat waiting/export, which
// beat closed, which beat done; ties break by earliest upcoming deadline, then
// existing slice order.
func betterStep(candidate, current slips.Next) bool {
	cp, curP := stepPriority(candidate.Step), stepPriority(current.Step)
	if cp != curP {
		return cp > curP
	}
	if candidate.Deadline == nil {
		return false
	}
	if current.Deadline == nil {
		return true
	}
	return candidate.Deadline.Before(*current.Deadline)
}

func stepPriority(step slips.Step) int {
	switch step {
	case slips.StepLive:
		return 5
	case slips.StepPick, slips.StepFinalize, slips.StepJoin:
		return 4
	case slips.StepWaiting, slips.StepExport:
		return 3
	case slips.StepClosed:
		return 2
	case slips.StepDone:
		return 1
	default:
		return 0
	}
}

type groupWeekOverviewData struct {
	weekGames   []db.Game
	weekOdds    []db.Odds
	pickEmPicks []db.PickEmPick
	weekSlips   []groupOverviewSlip
	recentSlips []db.RecentSlipRow
	viewsByID   map[int64]slips.View
}

// loadGroupWeekOverviews loads the active week's group slips and the group's
// recent slips. Only views for the active week's slips carry games, so their
// Next, Games, WeekGames, LiveMode, and Revealed fields are reliable. Recent
// slips from other weeks are loaded without their week's games; callers should
// read only their Members, and their Visible once graded.
func (h *slipHandlers) loadGroupWeekOverviews(
	ctx context.Context,
	group db.Group,
	user db.User,
	activeWeek *db.Week,
	now time.Time,
) (groupWeekOverviewData, error) {
	var out groupWeekOverviewData
	var activeWeekSlips []db.Slip
	if activeWeek != nil {
		dbStart := time.Now()
		groupSlips, openedSlips, err := slips.EnsureWeekSlips(
			ctx, h.deps.Store, group.ID, activeWeek.ID, now,
		)
		if err != nil {
			return groupWeekOverviewData{}, err
		}
		AddDBTiming(ctx, time.Since(dbStart))
		h.notifySlipsOpened(ctx, user.ID, openedSlips)
		dbStart = time.Now()
		out.weekGames, err = h.deps.Store.GamesForWeek(ctx, activeWeek.ID)
		if err != nil {
			return groupWeekOverviewData{}, err
		}
		AddDBTiming(ctx, time.Since(dbStart))
		activeWeekSlips = groupSlips
		if len(out.weekGames) > 0 {
			dbStart = time.Now()
			out.pickEmPicks, err = h.deps.Store.PickEmPicksForGroupWeek(ctx, group.ID, activeWeek.ID)
			if err != nil {
				return groupWeekOverviewData{}, err
			}
			AddDBTiming(ctx, time.Since(dbStart))
		}
	}

	dbStart := time.Now()
	recentSlips, err := h.deps.Store.RecentSlipsForGroup(ctx, group.ID, recentSlipsLimit+len(activeWeekSlips))
	if err != nil {
		return groupWeekOverviewData{}, err
	}
	AddDBTiming(ctx, time.Since(dbStart))
	out.recentSlips = recentSlips

	allSlips := make([]db.Slip, 0, len(activeWeekSlips)+len(recentSlips))
	allSlips = append(allSlips, activeWeekSlips...)
	seenSlipIDs := make(map[int64]bool, len(activeWeekSlips)+len(recentSlips))
	for _, slip := range activeWeekSlips {
		seenSlipIDs[slip.ID] = true
	}
	for _, row := range recentSlips {
		if seenSlipIDs[row.Slip.ID] {
			continue
		}
		seenSlipIDs[row.Slip.ID] = true
		allSlips = append(allSlips, row.Slip)
	}
	gamesByWeek := make(map[int64][]db.Game, 1)
	if activeWeek != nil {
		gamesByWeek[activeWeek.ID] = out.weekGames
	}
	dbStart = time.Now()
	views, err := slips.LoadViews(ctx, h.deps.Store, allSlips, user.ID, now, gamesByWeek)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return groupWeekOverviewData{}, err
	}
	viewsByID := make(map[int64]slips.View, len(views))
	for _, view := range views {
		viewsByID[view.Slip.ID] = view
	}
	out.viewsByID = viewsByID
	if activeWeek != nil {
		out.weekSlips = make([]groupOverviewSlip, 0, len(activeWeekSlips))
		hasLegs := false
		for _, slip := range activeWeekSlips {
			view := viewsByID[slip.ID]
			if view.LegCount > 0 {
				hasLegs = true
			}
			out.weekSlips = append(out.weekSlips, groupOverviewSlip{
				View: view,
				Week: *activeWeek,
			})
		}
		if hasLegs {
			dbStart := time.Now()
			out.weekOdds, err = h.deps.Store.OddsForWeek(ctx, activeWeek.ID)
			if err != nil {
				return groupWeekOverviewData{}, err
			}
			AddDBTiming(ctx, time.Since(dbStart))
		}
	}
	return out, nil
}

// groupWeek switches the active group and renders the group overview page.
func (h *slipHandlers) groupWeek(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	groupID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	member, err := h.deps.Store.IsMember(ctx, groupID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}
	group, err := h.deps.Store.GroupByID(ctx, groupID)
	if errors.Is(err, db.ErrGroupNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	h.setGroup(w, groupID)
	page := h.pageForGroup(r, "This week", groupID)
	now := h.deps.now()

	dbStart := time.Now()
	upcoming, err := h.deps.Store.UpcomingWeeks(ctx, now)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))

	var activeWeek *db.Week
	var nextWeek *db.Week
	if len(upcoming) > 0 {
		w0 := upcoming[0]
		activeWeek = &w0
		nextWeek = &w0
	} else {
		latest, hasLatest, ok := h.latestWeek(w, r)
		if !ok {
			return
		}
		if hasLatest {
			activeWeek = &latest
		}
	}

	if activeWeek != nil {
		page.WeekLabel = weekLabel(*activeWeek)
	}
	data, err := h.loadGroupWeekOverviews(ctx, group, user, activeWeek, now)
	if err != nil {
		h.serverError(w, err)
		return
	}

	recordSeason, ok := h.overviewRecordSeason(w, r, group.ID, activeWeek, now)
	if !ok {
		return
	}
	dbStart = time.Now()
	gradedSlips, err := h.deps.Store.GradedSlipsForGroupSeason(ctx, group.ID, recordSeason)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))

	dbStart = time.Now()
	schedules, err := h.deps.Store.GroupSlipSchedules(ctx, group.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))
	dbStart = time.Now()
	groupMembers, err := h.deps.Store.Members(ctx, group.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))

	dbStart = time.Now()
	latestRecap, err := h.latestRecapLink(ctx, group.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	AddDBTiming(ctx, time.Since(dbStart))

	var draftSlip *db.Slip
	var draftLegs []db.Leg
	if len(groupMembers) == 1 && nextWeek != nil {
		dbStart = time.Now()
		draft, found, err := h.deps.Store.DraftSlipForWeek(ctx, group.ID, nextWeek.ID, user.ID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.serverError(w, err)
			return
		}
		if found {
			dbStart = time.Now()
			picks, err := slips.LoadPicks(ctx, h.deps.Store, draft, user.ID, now, slips.GamesNever)
			AddDBTiming(ctx, time.Since(dbStart))
			if err != nil {
				h.serverError(w, err)
				return
			}
			draftSlip = &draft
			draftLegs = picks.Mine
		}
	}

	overview := buildGroupOverviewPage(groupOverviewInput{
		Page:            page,
		Group:           group,
		ActiveWeek:      activeWeek,
		NextWeek:        nextWeek,
		WeekSlips:       data.weekSlips,
		WeekGames:       data.weekGames,
		WeekOdds:        data.weekOdds,
		PickEmPicks:     data.pickEmPicks,
		RecentSlips:     data.recentSlips,
		RecentSlipViews: data.viewsByID,
		RecordSeason:    recordSeason,
		GradedSlips:     gradedSlips,
		LatestRecap:     latestRecap,
		Schedules:       schedules,
		GroupMembers:    groupMembers,
		DraftSlip:       draftSlip,
		DraftLegs:       draftLegs,
		ViewerID:        user.ID,
		Now:             now,
	})
	h.renderPageCtx(ctx, w, "week", overview)
}

func (h *slipHandlers) slipMemberCounts(
	ctx context.Context,
	slipIDs []int64,
) (map[int64]int, error) {
	counts := make(map[int64]int, len(slipIDs))
	for _, slipID := range slipIDs {
		dbStart := time.Now()
		members, err := h.deps.Store.SlipMembers(ctx, slipID)
		if err != nil {
			return nil, err
		}
		AddDBTiming(ctx, time.Since(dbStart))
		counts[slipID] = len(members)
	}
	return counts, nil
}

func (h *slipHandlers) overviewRecordSeason(
	w http.ResponseWriter,
	r *http.Request,
	groupID int64,
	activeWeek *db.Week,
	now time.Time,
) (int, bool) {
	ctx := r.Context()
	dbStart := time.Now()
	gradedSeasons, err := h.deps.Store.GradedSeasonsForGroup(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return 0, false
	}
	AddDBTiming(ctx, time.Since(dbStart))
	if len(gradedSeasons) > 0 {
		return gradedSeasons[0], true
	}
	dbStart = time.Now()
	allSeasons, err := h.deps.Store.SeasonsForGroup(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return 0, false
	}
	AddDBTiming(ctx, time.Since(dbStart))
	if len(allSeasons) > 0 {
		return allSeasons[0], true
	}
	if activeWeek != nil {
		return activeWeek.Season, true
	}
	return now.Year(), true
}

// renderHome writes the group list, or just its list element for an HTMX
// refresh.
func (h *slipHandlers) renderHome(w http.ResponseWriter, r *http.Request, page Page, cards []HomeCard) {
	view := buildHomePage(page, cards)
	if isHTMX(r) {
		h.renderPartialCtx(r.Context(), w, "group-list", view)
		return
	}
	h.renderPageCtx(r.Context(), w, "home", view)
}

func buildHomePage(page Page, cards []HomeCard) HomePage {
	view := HomePage{Page: page, Cards: cards}
	for _, card := range cards {
		if card.IsSolo {
			view.SoloCards = append(view.SoloCards, card)
		} else {
			view.GroupCards = append(view.GroupCards, card)
		}
	}
	return view
}

// setGroup makes groupID the browser's active group. A nil seam leaves the
// shell's small constructor without a cookie.
func (h *slipHandlers) setGroup(w http.ResponseWriter, groupID int64) {
	if h.deps.SetGroup != nil {
		h.deps.SetGroup(w, groupID)
	}
}

// isHTMX reports whether HTMX sent the request.
func isHTMX(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Hx-Request"), "true")
}
