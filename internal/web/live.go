package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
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
	LiveSlips      []LiveSlipCard
	Upcoming       []UpcomingSlipCard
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
	LiveUpdatedISO   string
	LiveUpdatedLabel string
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
	RulesSummary string
	LegCount     int
	ReadyCount   int
	MemberCount  int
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
	sh := &slipHandlers{deps: h.deps}
	data, ok := h.loadOrError(w, r)
	if !ok {
		return
	}
	sh.renderPageCtx(r.Context(), w, "live", data)
}

func (h *liveHandlers) panel(w http.ResponseWriter, r *http.Request) {
	sh := &slipHandlers{deps: h.deps}
	data, ok := h.loadOrError(w, r)
	if !ok {
		return
	}
	sh.renderPartialCtx(r.Context(), w, "live-panel", data)
}

func (h *liveHandlers) loadOrError(w http.ResponseWriter, r *http.Request) (LivePage, bool) {
	sh := &slipHandlers{deps: h.deps}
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
	sh := &slipHandlers{deps: h.deps}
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
	members     []db.SlipMember
	legs        []db.Leg
	visibleLegs []db.Leg
	weekGames   []db.Game
	slipGames   []db.Game
	weekLbl     string
	displayMode slips.DisplayMode
	rules       string
	revealed    bool
	liveMode    bool
}

func (h *liveHandlers) buildLivePage(ctx context.Context, r *http.Request, user db.User) (LivePage, error) {
	sh := &slipHandlers{deps: h.deps}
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
	legsBySlip, err := h.deps.Store.LegsForSlips(ctx, slipIDs)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return LivePage{}, err
	}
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

	now := h.deps.now()
	preps := make([]liveSlipPrep, 0, len(rows))
	allVisibleLegs := make([]db.Leg, 0)
	for _, row := range rows {
		slip := row.Slip
		dbStart = time.Now()
		members, err := h.deps.Store.SlipMembers(ctx, slip.ID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return LivePage{}, err
		}
		legs := legsBySlip[slip.ID]
		weekGames := gamesByWeek[slip.WeekID]
		slipGames := slips.FilterGamesForSlip(weekGames, slip)
		displayMode, rules := slipModePresentation(slip, row.GroupMemberCount, len(members))
		revealed := !slip.Mode.IsVersus() || slips.IsVersusRevealed(slip, weekGames, now)
		next := slips.NextStep(slip, members, legs, slipGames, user.ID, now)
		liveMode := slips.LiveMode(slip, members, legs, slipGames, weekGames, next, true, now)

		var visibleLegs []db.Leg
		if revealed && liveMode {
			visibleLegs = legs
			allVisibleLegs = append(allVisibleLegs, visibleLegs...)
		}

		preps = append(preps, liveSlipPrep{
			row:         row,
			members:     members,
			legs:        legs,
			visibleLegs: visibleLegs,
			weekGames:   weekGames,
			slipGames:   slipGames,
			weekLbl:     weekLabels[slip.WeekID],
			displayMode: displayMode,
			rules:       rules,
			revealed:    revealed,
			liveMode:    liveMode,
		})
	}

	mediaStart := time.Now()
	media, err := sh.legMedia(ctx, allVisibleLegs, allWeekGames)
	AddDBTiming(ctx, time.Since(mediaStart))
	if err != nil {
		return LivePage{}, err
	}

	fairByWeek, err := h.fairResolversByWeek(ctx, preps)
	if err != nil {
		return LivePage{}, err
	}

	hasLiveBySlip := make(map[int64]bool)
	var earliestKickoff time.Time
	for _, prep := range preps {
		slip := prep.row.Slip
		if prep.liveMode && prep.revealed {
			card, err := h.buildLiveSlipCard(
				ctx, sh, prep, user.ID, media, snapshotsBySlip[slip.ID], fairByWeek[slip.WeekID], now,
			)
			if err != nil {
				return LivePage{}, err
			}
			hasLiveBySlip[card.ID] = slipHasLiveGame(prep.visibleLegs, prep.weekGames)
			out.LiveSlips = append(out.LiveSlips, card)
			continue
		}
		if slip.Status == db.SlipGraded {
			continue
		}
		if slip.Mode.IsVersus() && !prep.revealed {
			card, kickoff := buildUpcomingVersusCard(prep, now)
			out.Upcoming = append(out.Upcoming, card)
			earliestKickoff = earlierFutureKickoff(earliestKickoff, kickoff, now)
			continue
		}
		if slip.Status == db.SlipLocked {
			card, kickoff := buildUpcomingLockedCard(prep, now)
			out.Upcoming = append(out.Upcoming, card)
			earliestKickoff = earlierFutureKickoff(earliestKickoff, kickoff, now)
		}
	}

	slices.SortStableFunc(out.LiveSlips, func(a, b LiveSlipCard) int {
		aLive, bLive := hasLiveBySlip[a.ID], hasLiveBySlip[b.ID]
		if aLive == bLive {
			return 0
		}
		if aLive {
			return -1
		}
		return 1
	})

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

// fairResolversByWeek indexes each week's odds for the slips that render a live
// card, so Live anchors Hit chance to the same fair reference as the slip page.
func (h *liveHandlers) fairResolversByWeek(
	ctx context.Context,
	preps []liveSlipPrep,
) (map[int64]*analyzer.FairProbResolver, error) {
	resolvers := make(map[int64]*analyzer.FairProbResolver)
	for _, prep := range preps {
		weekID := prep.row.Slip.WeekID
		if !prep.liveMode || !prep.revealed || resolvers[weekID] != nil {
			continue
		}
		dbStart := time.Now()
		odds, err := h.deps.Store.OddsForWeek(ctx, weekID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
		resolvers[weekID] = analyzer.NewFairProbResolver(odds)
	}
	return resolvers, nil
}

func (h *liveHandlers) buildLiveSlipCard(
	ctx context.Context,
	sh *slipHandlers,
	prep liveSlipPrep,
	viewerID int64,
	media legMediaIndex,
	snapshots []db.LiveProbSnapshot,
	fair *analyzer.FairProbResolver,
	now time.Time,
) (LiveSlipCard, error) {
	slip := prep.row.Slip
	names, owners, viewerIsMember := slipMemberIndex(prep.members, viewerID, true)
	slipEval := progress.EvaluateSlipFromGames(prep.visibleLegs, prep.weekGames, fair.ForLegs(prep.visibleLegs))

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
			prep.visibleLegs,
			names,
			owners,
			nil,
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
			now,
		)
		memberViews := make([]SlipMemberView, len(prep.members))
		for i, person := range prep.members {
			memberViews[i] = SlipMemberView{
				User:      owners[person.User.ID],
				IsCurrent: person.User.ID == viewerID,
				Legs:      legsByUser[person.User.ID],
			}
		}
		applyVersusMemberState(slipMemberStates(prep.members, prep.visibleLegs, slip), memberViews)
		board, updatedISO, updatedLabel, err := sh.buildVersusBoard(
			ctx,
			slip,
			prep.members,
			memberViews,
			prep.visibleLegs,
			prep.weekGames,
			media,
			legsByUser,
			slipEval.Legs,
			viewerID,
			true,
			true,
		)
		if err != nil {
			return LiveSlipCard{}, err
		}
		card.Versus = board
		card.LiveUpdatedISO = updatedISO
		card.LiveUpdatedLabel = updatedLabel
		if board != nil {
			for _, row := range board.Rows {
				if row.IsCurrent && !row.IsHouse {
					card.ViewerHasEntry = true
					card.ViewerLiveGames = row.LiveGames
					break
				}
			}
		}
		return card, nil
	}

	charts := progress.BuildSlipChartsFromSnapshots(prep.visibleLegs, slipEval, snapshots)
	liveView := slipLiveView(slipEval.Slip, true)
	liveView.Chart = slipChartView(slipEval.Slip, charts.Chart)
	legsByUser := legViews(
		slip.ID,
		prep.visibleLegs,
		names,
		owners,
		nil,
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
		now,
	)
	liveGames, updatedISO, updatedLabel, err := sh.slipLiveGames(
		ctx,
		prep.visibleLegs,
		prep.weekGames,
		media,
		legsByUser,
		slipEval.Legs,
	)
	if err != nil {
		return LiveSlipCard{}, err
	}
	card.Live = liveView
	card.LiveGames = liveGames
	card.LiveUpdatedISO = updatedISO
	card.LiveUpdatedLabel = updatedLabel
	return card, nil
}

func buildUpcomingVersusCard(prep liveSlipPrep, now time.Time) (UpcomingSlipCard, time.Time) {
	slip := prep.row.Slip
	readyCount := 0
	for _, m := range prep.members {
		if m.ReadyAt != nil {
			readyCount++
		}
	}
	revealAt, ok := slips.RevealTime(slip, prep.weekGames)
	var kickoffISO, kickoffLabel string
	if ok {
		kickoffISO = revealAt.UTC().Format(time.RFC3339)
		kickoffLabel = revealAt.UTC().Format("Mon 3:04 PM") + " UTC"
	} else {
		revealAt = nextKickoffTime(prep.slipGames, now)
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
		MemberCount:  len(prep.members),
		ReadyCount:   readyCount,
		KickoffISO:   kickoffISO,
		KickoffLabel: kickoffLabel,
	}, revealAt
}

func buildUpcomingLockedCard(prep liveSlipPrep, now time.Time) (UpcomingSlipCard, time.Time) {
	slip := prep.row.Slip
	kickoff := earliestLegKickoff(prep.legs, prep.weekGames, now)
	var kickoffISO, kickoffLabel string
	if !kickoff.IsZero() {
		kickoffISO = kickoff.UTC().Format(time.RFC3339)
		kickoffLabel = kickoff.UTC().Format("Mon 3:04 PM") + " UTC"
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
		LegCount:     len(prep.legs),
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
