package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

// LivePage is the view model for GET /live and GET /live/panel.
type LivePage struct {
	Page
	LiveURL        string
	NextKickoffISO string
	AnyLive        bool
	HasStream      bool
	AliveCount     int
	BustedCount    int
	CashedCount    int
	LiveSlips      []LiveSlipCard
	Board          []LiveBoardCard
	BoardQuiet     LiveBoardQuiet
	Upcoming       []UpcomingSlipCard
}

// LiveBoardCard is one game on the board: the game state any slip's group
// carries, the viewer's legs on it across slips, and the last play that moved one.
type LiveBoardCard struct {
	Game       LiveGameGroup // header, quarters, and merged notable plays
	Legs       []LiveBoardLeg
	SlipGroups []LiveBoardSlipGroup
	LastPlay   NotablePlayView
	HasPlay    bool
}

// LiveBoardSlipGroup groups a board card's legs under one slip when a game
// carries legs from multiple slips.
type LiveBoardSlipGroup struct {
	SlipID          int64
	SlipName        string
	GroupName       string
	State           string // "alive", "upcoming", "busted", "cashed", "settled"
	IsActive        bool   // alive or upcoming
	StatusPillLabel string
	StatusPillClass string
	SummaryLine     string
	DefaultOpen     bool
	Legs            []LiveBoardLeg
}

// LiveBoardLeg is one leg on a board card, tagged with the slip it belongs to.
type LiveBoardLeg struct {
	Leg            LegView
	SlipID         int64
	SlipName       string
	GroupName      string
	IsVersus       bool
	IsSinglePlayer bool
	IsActive       bool // the slip is still alive or upcoming
}

// LiveBoardQuiet is what the board shows when no game is live.
type LiveBoardQuiet struct {
	NextKickoffISO   string
	NextKickoffLabel string
	PendingLegs      int
	SlipCount        int
}

// LiveSlipCard is one active live slip card on /live across any joined group.
type LiveSlipCard struct {
	ID               int64
	Name             string
	GroupID          int64
	GroupName        string
	WeekLabel        string
	Mode             ModePresentation
	IsVersus         bool
	IsSinglePlayer   bool
	RulesSummary     string
	Status           string
	Result           string
	State            string // "alive", "upcoming", "busted", "cashed", "settled"
	DefaultOpen      bool
	SummaryLine      string
	StatusPillLabel  string
	StatusPillClass  string
	LiveUpdatedISO   string
	LiveUpdatedLabel string
	Money            SlipCardMoney
	Live             SlipLiveView
	LiveGames        []LiveGameGroup
	Versus           *VersusBoardView
	ViewerLiveGames  []LiveGameGroup
	ViewerHasEntry   bool
}

// UpcomingSlipCard is one locked or pre-reveal Versus slip waiting for kickoff.
// Pre-reveal Versus cards never carry opponent leg data.
type UpcomingSlipCard struct {
	ID           int64
	Name         string
	GroupID      int64
	GroupName    string
	WeekLabel    string
	Mode         ModePresentation
	IsVersus     bool
	PreReveal    bool
	Placed       bool
	RulesSummary string
	LegCount     int
	ReadyCount   int
	MemberCount  int
	Money        SlipCardMoney
	KickoffISO   string
	KickoffLabel string
}

type liveHandlers struct {
	deps Dependencies
}

func (h *liveHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /live", h.page)
	mux.HandleFunc("GET /live/panel", h.panel)
	mux.HandleFunc("GET /live/events", h.events)
}

func (h *liveHandlers) page(w http.ResponseWriter, r *http.Request) {
	sh := &slipHandlers{baseHandlers{deps: h.deps}}
	data, ok := h.loadOrError(w, r)
	if !ok {
		return
	}
	sh.renderPageCtx(r.Context(), w, "live", data)
}

func (h *liveHandlers) panel(w http.ResponseWriter, r *http.Request) {
	sh := &slipHandlers{baseHandlers{deps: h.deps}}
	data, ok := h.loadOrError(w, r)
	if !ok {
		return
	}
	sh.renderPartialCtx(r.Context(), w, "live-panel", data)
}

func (h *liveHandlers) loadOrError(w http.ResponseWriter, r *http.Request) (LivePage, bool) {
	sh := &slipHandlers{baseHandlers{deps: h.deps}}
	if h.deps.Store == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return LivePage{}, false
	}
	user, ok := sh.user(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return LivePage{}, false
	}
	data, err := h.buildLivePage(r.Context(), r, user)
	if err != nil {
		sh.serverError(w, err)
		return LivePage{}, false
	}
	return data, true
}

func (h *liveHandlers) events(w http.ResponseWriter, r *http.Request) {
	sh := &slipHandlers{baseHandlers{deps: h.deps}}
	if h.deps.Stream == nil || h.deps.Store == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	user, ok := sh.user(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	rows, err := h.deps.Store.ActiveSlipsForUser(r.Context(), user.ID)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	slipIDs, weekIDs := collectSlipAndWeekIDs(rows)
	h.deps.Stream.ServeMany(w, r, slipIDs, weekIDs, live.ServeManyOptions{
		ContinuousLive: true,
	})
}

func collectSlipAndWeekIDs(rows []db.UserSlipRow) (slipIDs, weekIDs []int64) {
	if len(rows) == 0 {
		return nil, nil
	}
	slipIDs = make([]int64, 0, len(rows))
	seenSlips := make(map[int64]bool, len(rows))
	weekIDs = make([]int64, 0, len(rows))
	seenWeeks := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if !seenSlips[row.Slip.ID] {
			seenSlips[row.Slip.ID] = true
			slipIDs = append(slipIDs, row.Slip.ID)
		}
		if row.Slip.WeekID > 0 && !seenWeeks[row.Slip.WeekID] {
			seenWeeks[row.Slip.WeekID] = true
			weekIDs = append(weekIDs, row.Slip.WeekID)
		}
	}
	return slipIDs, weekIDs
}

type liveSlipPrep struct {
	row         db.UserSlipRow
	view        slips.View
	weekLbl     string
	displayMode slips.DisplayMode
	rules       string
}

func (h *liveHandlers) buildLivePage(ctx context.Context, r *http.Request, user db.User) (LivePage, error) {
	sh := &slipHandlers{baseHandlers{deps: h.deps}}
	page := sh.pageWithTab(r, "Live", TabLive)
	out := LivePage{Page: page}

	dbStart := time.Now()
	rows, err := h.deps.Store.ActiveSlipsForUser(ctx, user.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}
	if len(rows) == 0 {
		return out, nil
	}

	slipIDs, weekIDs := collectSlipAndWeekIDs(rows)
	dbStart = time.Now()
	allWeekGames, err := h.deps.Store.GamesForWeeks(ctx, weekIDs)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}
	gamesByWeek := make(map[int64][]db.Game, len(weekIDs))
	for _, g := range allWeekGames {
		gamesByWeek[g.WeekID] = append(gamesByWeek[g.WeekID], g)
	}
	weekLabels := make(map[int64]string, len(weekIDs))
	for _, wid := range weekIDs {
		dbStart = time.Now()
		w, err := h.deps.Store.WeekByID(ctx, wid)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return LivePage{}, err
		}
		weekLabels[wid] = weekLabel(w)
	}
	dbStart = time.Now()
	snapshotsBySlip, err := h.deps.Store.LiveProbSnapshotsForSlips(ctx, slipIDs)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}
	dbStart = time.Now()
	wagersBySlip, err := h.deps.Store.WagersForSlips(ctx, slipIDs)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}

	now := h.deps.now()
	slipList := make([]db.Slip, len(rows))
	for i := range rows {
		slipList[i] = rows[i].Slip
	}
	dbStart = time.Now()
	views, err := slips.LoadViews(ctx, h.deps.Store, slipList, user.ID, now, gamesByWeek)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}

	preps := make([]liveSlipPrep, 0, len(rows))
	allVisibleLegs := make([]db.Leg, 0)
	for i, row := range rows {
		slip := row.Slip
		view := views[i]
		displayMode, rules := slipModePresentation(slip, row.GroupMemberCount, len(view.Members))
		if view.Revealed && view.LiveMode {
			allVisibleLegs = append(allVisibleLegs, view.Visible...)
		}
		preps = append(preps, liveSlipPrep{
			row:         row,
			view:        view,
			weekLbl:     weekLabels[slip.WeekID],
			displayMode: displayMode,
			rules:       rules,
		})
	}

	mediaStart := time.Now()
	media, err := sh.legMedia(ctx, allVisibleLegs, allWeekGames)
	AddDBTiming(ctx, time.Since(mediaStart))
	if err != nil {
		return LivePage{}, err
	}

	fairByWeek, resolversByWeek, err := h.progressByWeek(ctx, preps)
	if err != nil {
		return LivePage{}, err
	}

	hasLiveBySlip := make(map[int64]bool)
	liveProbBySlip := make(map[int64]float64)
	var earliestKickoff time.Time
	for _, prep := range preps {
		slip := prep.row.Slip
		if prep.view.LiveMode && prep.view.Revealed {
			card, liveProb, err := h.buildLiveSlipCard(
				ctx,
				sh,
				prep,
				user.ID,
				media,
				snapshotsBySlip[slip.ID],
				fairByWeek[slip.WeekID],
				resolversByWeek[slip.WeekID],
				viewerWagerForSlip(wagersBySlip, slip.ID, user.ID),
				now,
			)
			if err != nil {
				return LivePage{}, err
			}
			hasLive := slipHasLiveGame(prep.view.Visible, prep.view.WeekGames)
			hasLiveBySlip[card.ID] = hasLive
			liveProbBySlip[card.ID] = liveProb
			classifyLiveSlipCard(&card, hasLive)
			tallyLiveSlipState(&out, card.State)
			out.LiveSlips = append(out.LiveSlips, card)
			continue
		}
		if slip.Status == db.SlipGraded {
			continue
		}
		if slip.Mode.IsVersus() && !prep.view.Revealed {
			card, kickoff := buildUpcomingVersusCard(prep, now)
			out.Upcoming = append(out.Upcoming, card)
			earliestKickoff = earlierFutureKickoff(earliestKickoff, kickoff, now)
			continue
		}
		if slip.Status == db.SlipLocked {
			card, kickoff := buildUpcomingLockedCard(
				prep,
				resolversByWeek[slip.WeekID],
				viewerWagerForSlip(wagersBySlip, slip.ID, user.ID),
				now,
			)
			out.Upcoming = append(out.Upcoming, card)
			earliestKickoff = earlierFutureKickoff(earliestKickoff, kickoff, now)
		}
	}

	sortLiveSlips(out.LiveSlips, hasLiveBySlip, liveProbBySlip)
	out.Board = buildLiveBoard(out.LiveSlips)
	out.BoardQuiet = buildLiveBoardQuiet(out.Board, out.Upcoming, preps, earliestKickoff, now)

	out.AnyLive = len(out.LiveSlips) > 0
	out.HasStream = out.AnyLive || len(out.Upcoming) > 0
	if out.HasStream {
		out.LiveURL = "/live/events"
	}
	if !out.AnyLive && !earliestKickoff.IsZero() {
		out.NextKickoffISO = earliestKickoff.UTC().Format(time.RFC3339)
	}
	return out, nil
}

// progressByWeek builds a progress.Week per active live week so Live anchors
// Hit chance to the same fair reference as the slip page and group overview.
func (h *liveHandlers) progressByWeek(
	ctx context.Context,
	preps []liveSlipPrep,
) (map[int64]*progress.Week, map[int64]*analyzer.FairProbResolver, error) {
	weeks := make(map[int64]*progress.Week)
	resolvers := make(map[int64]*analyzer.FairProbResolver)
	for _, prep := range preps {
		weekID := prep.row.Slip.WeekID
		if (!prep.view.LiveMode && prep.row.Slip.Status != db.SlipLocked) || !prep.view.Revealed ||
			weeks[weekID] != nil {
			continue
		}
		dbStart := time.Now()
		odds, err := h.deps.Store.OddsForWeek(ctx, weekID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, nil, err
		}
		weeks[weekID] = progress.NewWeek(prep.view.WeekGames, odds)
		resolvers[weekID] = analyzer.NewFairProbResolver(odds)
	}
	return weeks, resolvers, nil
}

func (h *liveHandlers) buildLiveSlipCard(
	ctx context.Context,
	sh *slipHandlers,
	prep liveSlipPrep,
	viewerID int64,
	media legMediaIndex,
	snapshots []db.LiveProbSnapshot,
	weekEval *progress.Week,
	resolver *analyzer.FairProbResolver,
	viewerWager *db.Wager,
	now time.Time,
) (LiveSlipCard, float64, error) {
	slip := prep.row.Slip
	members := slipMemberRows(prep.view.Members)
	visibleLegs := prep.view.Visible
	weekGames := prep.view.WeekGames
	names, owners, viewerIsMember := slipMemberIndex(members, viewerID, true)
	slipEval := weekEval.Evaluate(visibleLegs)
	settled := slip.Status == db.SlipGraded
	legHits := resolverLegHits(visibleLegs, resolver)
	if settled {
		legHits = settledLegHits(
			visibleLegs,
			cachedLegSummaries(ctx, h.deps.Store, h.deps.ReplayCache, slip),
		)
	}

	card := LiveSlipCard{
		ID:             slip.ID,
		Name:           slip.Name,
		GroupID:        slip.GroupID,
		GroupName:      prep.row.GroupName,
		WeekLabel:      prep.weekLbl,
		Mode:           modePresentation(prep.displayMode),
		IsVersus:       slip.Mode.IsVersus(),
		IsSinglePlayer: prep.displayMode == slips.DisplayModeSinglePlayer,
		RulesSummary:   prep.rules,
		Status:         string(slip.Status),
		Result:         string(slip.Result),
	}

	if slip.Mode.IsVersus() {
		legsByUser := legViews(
			slip.ID,
			visibleLegs,
			names,
			owners,
			nil,
			legHits,
			settled,
			media,
			false,
			true,
			true,
			viewerIsMember,
			viewerID,
			nil,
			slipEval.Legs,
			nil,
			nil,
			nil,
			now,
			slip.Status,
		)
		memberViews := make([]SlipMemberView, len(prep.view.Members))
		for i, person := range prep.view.Members {
			memberViews[i] = SlipMemberView{
				User:      owners[person.User.ID],
				IsCurrent: person.User.ID == viewerID,
				Legs:      legsByUser[person.User.ID],
			}
		}
		applyVersusMemberState(prep.view.Members, memberViews)
		board, updatedISO, updatedLabel, err := sh.buildVersusBoard(
			ctx,
			slip,
			members,
			memberViews,
			visibleLegs,
			weekGames,
			media,
			legsByUser,
			slipEval.Legs,
			viewerID,
			true,
			true,
		)
		if err != nil {
			return LiveSlipCard{}, 0, err
		}
		card.Versus = board
		card.LiveUpdatedISO = updatedISO
		card.LiveUpdatedLabel = updatedLabel
		var viewerProb float64
		if board != nil {
			for _, row := range board.Rows {
				if row.IsCurrent && !row.IsHouse {
					card.ViewerHasEntry = true
					card.ViewerLiveGames = row.LiveGames
					viewerProb = row.LiveHitProb
					break
				}
			}
		}
		return card, viewerProb, nil
	}

	charts := progress.BuildSlipChartsFromSnapshots(visibleLegs, slipEval, snapshots)
	applySlipOverlayFallback(&slipEval.Slip, slipEval.Legs, charts.Chart.LegOverlays)
	liveView := slipLiveView(slipEval.Slip, true)
	liveView.Chart = slipChartView(slipEval.Slip, charts.Chart, visibleLegs)
	legsByUser := legViews(
		slip.ID,
		visibleLegs,
		names,
		owners,
		nil,
		legHits,
		settled,
		media,
		false,
		true,
		true,
		viewerIsMember,
		viewerID,
		nil,
		slipEval.Legs,
		charts.Sparklines,
		nil,
		nil,
		now,
		slip.Status,
	)
	applyLegOverlayFallback(legsByUser, slipEval.Legs, charts.Chart.LegOverlays)
	liveGames, updatedISO, updatedLabel, err := sh.slipLiveGames(
		ctx,
		visibleLegs,
		weekGames,
		media,
		legsByUser,
		slipEval.Legs,
	)
	if err != nil {
		return LiveSlipCard{}, 0, err
	}
	card.Money = buildSlipCardMoney(visibleLegs, resolver, viewerWager)
	if liveView.LiveChance != "" && card.Money.PriceChance.Price != "" {
		card.Money.PriceChance.Chance = liveView.LiveChance
		card.Money.PriceChance.Implied = false
		card.Money.PriceChance.AriaLabel = card.Money.PriceChance.ariaLabel()
	}
	card.Live = liveView
	card.LiveGames = liveGames
	card.LiveUpdatedISO = updatedISO
	card.LiveUpdatedLabel = updatedLabel
	return card, slipEval.Slip.LiveProb, nil
}

func buildUpcomingVersusCard(prep liveSlipPrep, now time.Time) (UpcomingSlipCard, time.Time) {
	slip := prep.row.Slip
	readyCount := 0
	for _, m := range prep.view.Members {
		if m.ReadyAt != nil {
			readyCount++
		}
	}
	revealAt, ok := slips.RevealTime(slip, prep.view.WeekGames)
	var kickoffISO, kickoffLabel string
	if ok {
		kickoffISO = revealAt.UTC().Format(time.RFC3339)
		kickoffLabel = revealAt.UTC().Format("Mon 3:04 PM") + " UTC"
	} else {
		revealAt = nextKickoffTime(prep.view.Games, now)
		if !revealAt.IsZero() {
			kickoffISO = revealAt.UTC().Format(time.RFC3339)
			kickoffLabel = revealAt.UTC().Format("Mon 3:04 PM") + " UTC"
		}
	}
	return UpcomingSlipCard{
		ID:           slip.ID,
		Name:         slip.Name,
		GroupID:      slip.GroupID,
		GroupName:    prep.row.GroupName,
		WeekLabel:    prep.weekLbl,
		Mode:         modePresentation(prep.displayMode),
		IsVersus:     true,
		PreReveal:    true,
		RulesSummary: prep.rules,
		MemberCount:  len(prep.view.Members),
		ReadyCount:   readyCount,
		KickoffISO:   kickoffISO,
		KickoffLabel: kickoffLabel,
	}, revealAt
}

func buildUpcomingLockedCard(
	prep liveSlipPrep,
	resolver *analyzer.FairProbResolver,
	viewerWager *db.Wager,
	now time.Time,
) (UpcomingSlipCard, time.Time) {
	slip := prep.row.Slip
	kickoff := earliestLegKickoff(prep.view.Visible, prep.view.WeekGames, now)
	var kickoffISO, kickoffLabel string
	if !kickoff.IsZero() {
		kickoffISO = kickoff.UTC().Format(time.RFC3339)
		kickoffLabel = kickoff.UTC().Format("Mon 3:04 PM")
	}
	return UpcomingSlipCard{
		ID:           slip.ID,
		Name:         slip.Name,
		GroupID:      slip.GroupID,
		GroupName:    prep.row.GroupName,
		WeekLabel:    prep.weekLbl,
		Mode:         modePresentation(prep.displayMode),
		IsVersus:     false,
		PreReveal:    false,
		Placed:       prep.view.Next.Placed,
		LegCount:     prep.view.LegCount,
		Money:        buildSlipCardMoney(prep.view.Visible, resolver, viewerWager),
		KickoffISO:   kickoffISO,
		KickoffLabel: kickoffLabel,
	}, kickoff
}

func slipHasLiveGame(legs []db.Leg, games []db.Game) bool {
	if len(legs) == 0 || len(games) == 0 {
		return false
	}
	byID := make(map[string]db.Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		if g, ok := byID[*leg.GameID]; ok && g.Status == db.GameLive {
			return true
		}
	}
	return false
}

func earliestLegKickoff(legs []db.Leg, games []db.Game, now time.Time) time.Time {
	byID := make(map[string]db.Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	var best time.Time
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		g, ok := byID[*leg.GameID]
		if !ok || g.Status != db.GameScheduled || !g.Kickoff.After(now) {
			continue
		}
		if best.IsZero() || g.Kickoff.Before(best) {
			best = g.Kickoff
		}
	}
	if !best.IsZero() {
		return best
	}
	return nextKickoffTime(games, now)
}

func nextKickoffTime(games []db.Game, now time.Time) time.Time {
	var best time.Time
	for _, g := range games {
		if g.Status != db.GameScheduled || !g.Kickoff.After(now) {
			continue
		}
		if best.IsZero() || g.Kickoff.Before(best) {
			best = g.Kickoff
		}
	}
	return best
}

func earlierFutureKickoff(best, candidate, now time.Time) time.Time {
	if candidate.IsZero() || !candidate.After(now) {
		return best
	}
	if best.IsZero() || candidate.Before(best) {
		return candidate
	}
	return best
}

// LiveCountLabel returns a short summary label for the header.
func (p LivePage) LiveCountLabel() string {
	n := len(p.LiveSlips)
	if n == 1 {
		return "1 live slip"
	}
	return fmt.Sprintf("%d live slips", n)
}

// LiveSummaryStrip returns compact alive, busted, and cashed counts for /live.
func (p LivePage) LiveSummaryStrip() string {
	parts := make([]string, 0, 3)
	if p.AliveCount > 0 || (p.BustedCount == 0 && p.CashedCount == 0) {
		parts = append(parts, fmt.Sprintf("%d alive", p.AliveCount))
	}
	if p.BustedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d busted", p.BustedCount))
	}
	if p.CashedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d cashed", p.CashedCount))
	}
	return strings.Join(parts, " · ")
}

func liveStateRank(state string) int {
	switch state {
	case "alive":
		return 0
	case "upcoming":
		return 1
	case "cashed":
		return 2
	case "busted":
		return 3
	default:
		return 4
	}
}

func countLiveLegResults(games []LiveGameGroup) (won, lost, pushVoid, total int, anyFinalOrLive bool) {
	for _, g := range games {
		if g.Status == string(db.GameLive) || g.Status == string(db.GameFinal) {
			anyFinalOrLive = true
		}
		for _, leg := range g.Legs {
			total++
			switch parlay.Result(leg.Result) {
			case parlay.Won:
				won++
			case parlay.Lost:
				lost++
			case parlay.Push, parlay.Void:
				pushVoid++
			}
		}
	}
	return won, lost, pushVoid, total, anyFinalOrLive
}

func formatLiveSummaryLine(won, lost, pushVoid, total int) string {
	if total == 0 {
		return ""
	}
	if lost > 0 {
		if lost == 1 {
			return fmt.Sprintf("%d/%d hit · 1 leg lost", won, total)
		}
		return fmt.Sprintf("%d/%d hit · %d legs lost", won, total, lost)
	}
	if pushVoid > 0 && won+pushVoid == total {
		return fmt.Sprintf("%d/%d hit · %d push", won, total, pushVoid)
	}
	return fmt.Sprintf("%d/%d hit", won, total)
}

const (
	livePillBustedClass  = "border-danger bg-danger-soft text-danger-ink"
	livePillCashedClass  = "border-positive bg-positive-soft text-positive-ink"
	livePillSettledClass = "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	livePillAliveClass   = "border-positive bg-positive-soft text-positive-ink"
)

func tallyLiveSlipState(out *LivePage, state string) {
	switch state {
	case "alive", "upcoming":
		out.AliveCount++
	case "busted":
		out.BustedCount++
	case "cashed":
		out.CashedCount++
	}
}

func sortLiveSlips(cards []LiveSlipCard, hasLiveBySlip map[int64]bool, liveProbBySlip map[int64]float64) {
	slices.SortStableFunc(cards, func(a, b LiveSlipCard) int {
		ra, rb := liveStateRank(a.State), liveStateRank(b.State)
		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		aLive, bLive := hasLiveBySlip[a.ID], hasLiveBySlip[b.ID]
		if aLive != bLive {
			if aLive {
				return -1
			}
			return 1
		}
		if a.State == "alive" {
			ap, bp := liveProbBySlip[a.ID], liveProbBySlip[b.ID]
			if ap != bp {
				if ap > bp {
					return -1
				}
				return 1
			}
		}
		return 0
	})
}

func classifyLiveSlipCard(card *LiveSlipCard, hasLiveGame bool) {
	if card.IsVersus {
		classifyVersusLiveSlipCard(card, hasLiveGame)
		return
	}
	classifyParlayLiveSlipCard(card, hasLiveGame)
}

func findViewerVersusRow(board *VersusBoardView) *VersusStandingView {
	if board == nil {
		return nil
	}
	for i := range board.Rows {
		r := &board.Rows[i]
		if r.IsCurrent && !r.IsHouse {
			return r
		}
	}
	return nil
}

func classifyVersusLiveSlipCard(card *LiveSlipCard, hasLiveGame bool) {
	viewerRow := findViewerVersusRow(card.Versus)
	won, lost, pushVoid, total, anyStarted := countLiveLegResults(card.ViewerLiveGames)
	if viewerRow != nil {
		card.SummaryLine = formatLiveSummaryLine(viewerRow.LegsHit, lost, pushVoid, viewerRow.LegsTotal)
	} else if card.Versus != nil {
		card.SummaryLine = card.Versus.Headline
	}

	allSettled := card.Versus != nil && card.Versus.AllSettled
	viewerBusted := viewerRow != nil && (lost > 0 || viewerRow.Status == string(slips.VersusStatusLost))
	viewerCashed := viewerRow != nil && viewerRow.Status == string(slips.VersusStatusWon)
	switch {
	case card.Result == string(parlay.Lost) || viewerBusted:
		card.State, card.StatusPillLabel, card.StatusPillClass = "busted", "BUSTED", livePillBustedClass
	case card.Result == string(parlay.Won) || viewerCashed:
		card.State, card.StatusPillLabel, card.StatusPillClass = "cashed", "CASHED", livePillCashedClass
	case allSettled:
		card.State, card.StatusPillLabel, card.StatusPillClass = "settled", "SETTLED", livePillSettledClass
	case hasLiveGame || anyStarted || won > 0 || total > 0:
		card.State = "alive"
		card.StatusPillLabel = liveStatusLabelWithChance(viewerRowChance(viewerRow))
		card.StatusPillClass = livePillAliveClass
	default:
		card.State, card.StatusPillLabel, card.StatusPillClass = "upcoming", "Upcoming", livePillSettledClass
	}
	card.DefaultOpen = card.State == "alive" || card.State == "upcoming"
}

func viewerRowChance(row *VersusStandingView) string {
	if row == nil {
		return ""
	}
	return row.LiveChance
}

func liveStatusLabelWithChance(chance string) string {
	if chance != "" {
		return "Live " + chance
	}
	return "Live"
}

func liveBoardStatusRank(status string) int {
	switch status {
	case string(db.GameLive):
		return 0
	case string(db.GameScheduled):
		return 1
	case string(db.GameFinal):
		return 2
	default:
		return 3
	}
}

func buildLiveBoard(cards []LiveSlipCard) []LiveBoardCard {
	if len(cards) == 0 {
		return nil
	}
	type mergedEntry struct {
		card       LiveBoardCard
		slipIdx    map[int64]int
		playsByID  map[string]int
		impactSeen map[string]map[string]bool
	}
	byGame := make(map[string]*mergedEntry)
	order := make([]string, 0)

	for _, slipCard := range cards {
		groups := slipCard.LiveGames
		if slipCard.IsVersus {
			groups = slipCard.ViewerLiveGames
		}
		isActive := slipCard.State == "alive" || slipCard.State == "upcoming"
		for _, g := range groups {
			if g.Status == "UNLINKED" || g.GameID == "" {
				continue
			}
			entry, ok := byGame[g.GameID]
			if !ok {
				header := g
				header.Legs = nil
				header.NotablePlays = nil
				entry = &mergedEntry{
					card:       LiveBoardCard{Game: header},
					slipIdx:    make(map[int64]int),
					playsByID:  make(map[string]int),
					impactSeen: make(map[string]map[string]bool),
				}
				byGame[g.GameID] = entry
				order = append(order, g.GameID)
			}
			for _, leg := range g.Legs {
				boardLeg := LiveBoardLeg{
					Leg:            leg,
					SlipID:         slipCard.ID,
					SlipName:       slipCard.Name,
					GroupName:      slipCard.GroupName,
					IsVersus:       slipCard.IsVersus,
					IsSinglePlayer: slipCard.IsSinglePlayer,
					IsActive:       isActive,
				}
				entry.card.Legs = append(entry.card.Legs, boardLeg)
				entry.card.SlipGroups = appendLiveBoardSlipLeg(
					entry.card.SlipGroups,
					entry.slipIdx,
					slipCard,
					isActive,
					boardLeg,
				)
			}
			for _, p := range g.NotablePlays {
				if p.ID == "" {
					continue
				}
				idx, exists := entry.playsByID[p.ID]
				if !exists {
					cp := p
					cp.Impacts = make([]NotablePlayImpactView, 0, len(p.Impacts))
					seen := make(map[string]bool, len(p.Impacts))
					for _, imp := range p.Impacts {
						key := imp.Selection + "|" + imp.Summary
						if seen[key] {
							continue
						}
						seen[key] = true
						cp.Impacts = append(cp.Impacts, imp)
					}
					entry.playsByID[p.ID] = len(entry.card.Game.NotablePlays)
					entry.impactSeen[p.ID] = seen
					entry.card.Game.NotablePlays = append(entry.card.Game.NotablePlays, cp)
					continue
				}
				seen := entry.impactSeen[p.ID]
				existing := &entry.card.Game.NotablePlays[idx]
				for _, imp := range p.Impacts {
					key := imp.Selection + "|" + imp.Summary
					if seen[key] {
						continue
					}
					seen[key] = true
					existing.Impacts = append(existing.Impacts, imp)
				}
			}
		}
	}

	if len(order) == 0 {
		return nil
	}
	board := make([]LiveBoardCard, 0, len(order))
	for _, gid := range order {
		entry := byGame[gid]
		slices.SortStableFunc(entry.card.Game.NotablePlays, func(a, b NotablePlayView) int {
			if a.GamePct != b.GamePct {
				if a.GamePct > b.GamePct {
					return -1
				}
				return 1
			}
			return strings.Compare(a.ID, b.ID)
		})
		for _, p := range entry.card.Game.NotablePlays {
			if len(p.Impacts) > 0 {
				entry.card.LastPlay = p
				entry.card.HasPlay = true
				break
			}
		}
		markDefaultOpenBoardSlip(entry.card.SlipGroups)
		board = append(board, entry.card)
	}

	slices.SortStableFunc(board, func(a, b LiveBoardCard) int {
		ra, rb := liveBoardStatusRank(a.Game.Status), liveBoardStatusRank(b.Game.Status)
		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		if a.Game.Status == string(db.GameScheduled) && a.Game.KickoffISO != b.Game.KickoffISO {
			return strings.Compare(a.Game.KickoffISO, b.Game.KickoffISO)
		}
		return strings.Compare(a.Game.GameID, b.Game.GameID)
	})
	return board
}

func appendLiveBoardSlipLeg(
	groups []LiveBoardSlipGroup,
	slipIdx map[int64]int,
	slipCard LiveSlipCard,
	isActive bool,
	boardLeg LiveBoardLeg,
) []LiveBoardSlipGroup {
	idx, exists := slipIdx[slipCard.ID]
	if !exists {
		idx = len(groups)
		slipIdx[slipCard.ID] = idx
		groups = append(groups, LiveBoardSlipGroup{
			SlipID:          slipCard.ID,
			SlipName:        slipCard.Name,
			GroupName:       slipCard.GroupName,
			State:           slipCard.State,
			IsActive:        isActive,
			StatusPillLabel: slipCard.StatusPillLabel,
			StatusPillClass: slipCard.StatusPillClass,
			SummaryLine:     slipCard.SummaryLine,
		})
	}
	groups[idx].Legs = append(groups[idx].Legs, boardLeg)
	return groups
}

func markDefaultOpenBoardSlip(groups []LiveBoardSlipGroup) {
	if len(groups) <= 1 {
		return
	}
	openIdx := 0
	for i, sg := range groups {
		if sg.IsActive {
			openIdx = i
			break
		}
	}
	groups[openIdx].DefaultOpen = true
}

func buildLiveBoardQuiet(
	board []LiveBoardCard,
	upcoming []UpcomingSlipCard,
	preps []liveSlipPrep,
	upcomingKickoff time.Time,
	now time.Time,
) LiveBoardQuiet {
	if len(board) == 0 && len(upcoming) == 0 {
		return LiveBoardQuiet{}
	}
	for _, card := range board {
		if card.Game.Status == string(db.GameLive) {
			return LiveBoardQuiet{}
		}
	}

	pendingLegs := 0
	slipsWithPending := make(map[int64]bool)
	for _, card := range board {
		for _, leg := range card.Legs {
			if leg.Leg.Result == string(parlay.Pending) {
				pendingLegs++
				slipsWithPending[leg.SlipID] = true
			}
		}
	}
	for _, u := range upcoming {
		if !u.PreReveal {
			pendingLegs += u.LegCount
		}
		slipsWithPending[u.ID] = true
	}

	best := upcomingKickoff
	for _, prep := range preps {
		if !prep.view.LiveMode || !prep.view.Revealed {
			continue
		}
		kickoff := earliestLegKickoff(prep.view.Visible, prep.view.WeekGames, now)
		best = earlierFutureKickoff(best, kickoff, now)
	}

	var kickoffISO, kickoffLabel string
	if !best.IsZero() {
		kickoffISO = best.UTC().Format(time.RFC3339)
		kickoffLabel = best.UTC().Format("Mon 3:04 PM") + " UTC"
	}
	return LiveBoardQuiet{
		NextKickoffISO:   kickoffISO,
		NextKickoffLabel: kickoffLabel,
		PendingLegs:      pendingLegs,
		SlipCount:        len(slipsWithPending),
	}
}

func classifyParlayLiveSlipCard(card *LiveSlipCard, hasLiveGame bool) {
	won, lost, pushVoid, total, anyStarted := countLiveLegResults(card.LiveGames)
	card.SummaryLine = formatLiveSummaryLine(won, lost, pushVoid, total)

	isSettledPushOrVoid := card.Result == string(parlay.Push) || card.Result == string(parlay.Void) ||
		card.Live.State == string(progress.StatePush) || card.Live.State == string(progress.StateVoid)
	switch {
	case card.Result == string(parlay.Lost) || card.Live.State == string(progress.StateBusted):
		card.State, card.StatusPillLabel, card.StatusPillClass = "busted", "BUSTED", livePillBustedClass
	case card.Result == string(parlay.Won) || card.Live.State == string(progress.StateCashed):
		card.State, card.StatusPillLabel, card.StatusPillClass = "cashed", "CASHED", livePillCashedClass
	case isSettledPushOrVoid:
		card.State, card.StatusPillLabel, card.StatusPillClass = "settled", "SETTLED", livePillSettledClass
	case hasLiveGame || card.Live.State == string(progress.StateLive) || anyStarted || won > 0:
		card.State = "alive"
		card.StatusPillLabel = liveStatusLabelWithChance(card.Live.LiveChance)
		if card.Live.BadgeClass != "" {
			card.StatusPillClass = card.Live.BadgeClass
		} else {
			card.StatusPillClass = livePillAliveClass
		}
	default:
		card.State, card.StatusPillLabel, card.StatusPillClass = "upcoming", "Upcoming", livePillSettledClass
	}
	card.DefaultOpen = card.State == "alive" || card.State == "upcoming"
}
