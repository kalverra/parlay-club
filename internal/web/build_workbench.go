package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// BuildSlipOption is one selectable editable slip in the workbench picker.
type BuildSlipOption struct {
	SlipID    int64
	Name      string
	IsDraft   bool
	PickCount int
	Limit     int
	Selected  bool
	Href      string
}

// BuildWorkbenchLeg is one leg listed inside #build-workbench.
type BuildWorkbenchLeg struct {
	ID         int64
	Selection  string
	Odds       string
	OddsValue  int
	CanDelete  bool
	DeleteURL  string
	Review     LegReviewView
	LintBadges []TrayLintBadgeView
}

// BuildWorkbenchView is the persistent #build-workbench partial: a sticky
// bottom dock with slide-up sheet on phones and a right-hand column on desktop.
type BuildWorkbenchView struct {
	Active           bool
	SlipID           int64
	SlipName         string
	IsDraft          bool
	Picked           int
	Limit            int
	OpenHref         string
	NewDraftHref     string
	Combined         string
	CombinedAmerican string
	CombinedImplied  string
	Legs             []BuildWorkbenchLeg
	Options          []BuildSlipOption
	Review           SlipReviewView
	Breakdown        SlipCompoundingView
	OOB              bool
}

// buildWorkbench serves GET /build/workbench for live HTMX refreshes and
// slip switching.
func (h *researchHandlers) buildWorkbench(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	week, err := h.deps.Store.LatestWeek(ctx)
	if err != nil {
		h.renderPartial(ctx, w, "build-workbench", BuildWorkbenchView{})
		return
	}
	requestedSlipID := parsePositiveInt64(r.URL.Query().Get("slip_id"))
	forceNewDraft := parseBoolFormValue(r.URL.Query().Get("draft"))
	wb, err := h.resolveBuildWorkbench(ctx, week.ID, requestedSlipID, forceNewDraft)
	if err != nil {
		h.deps.Logger.Error().Err(err).Msg("load build workbench")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if wb == nil {
		h.renderPartial(ctx, w, "build-workbench", BuildWorkbenchView{})
		return
	}
	wb.OOB = parseBoolFormValue(r.URL.Query().Get("oob"))
	h.renderPartial(ctx, w, "build-workbench", *wb)
}

// resolveBuildWorkbench chooses the target editable slip for the signed-in
// viewer and builds its #build-workbench view. Every slip read goes through
// slips.LoadView / slips.LoadViews so Versus privacy stays enforced.
func (h *researchHandlers) resolveBuildWorkbench(
	ctx context.Context,
	weekID int64,
	requestedSlipID int64,
	forceNewDraft bool,
) (*BuildWorkbenchView, error) {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return nil, nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return nil, nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil, nil
	}
	now := h.deps.now()

	editableViews, err := h.loadEditableOpenViews(ctx, group.ID, weekID, user.ID, now)
	if err != nil {
		return nil, err
	}
	draftView, err := h.loadDraftSlipView(ctx, group.ID, weekID, user.ID, now, forceNewDraft)
	if err != nil {
		return nil, err
	}

	target := h.pickBuildTarget(ctx, group.ID, user.ID, now, editableViews, draftView, requestedSlipID, forceNewDraft)
	if target == nil {
		draftView, err = h.loadDraftSlipView(ctx, group.ID, weekID, user.ID, now, true)
		if err != nil {
			return nil, err
		}
		target = draftView
	}

	options := buildSlipOptions(editableViews, draftView, target.Slip.ID)
	wb := buildWorkbenchFromView(ctx, h.deps.Store, *target, user.ID, now, options)
	return &wb, nil
}

func (h *researchHandlers) loadEditableOpenViews(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
) ([]slips.View, error) {
	dbStart := time.Now()
	weekSlips, err := h.deps.Store.SlipsForWeek(ctx, groupID, weekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	dbStart = time.Now()
	weekGames, err := h.deps.Store.GamesForWeek(ctx, weekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}

	openCandidates := make([]db.Slip, 0, len(weekSlips))
	for _, s := range weekSlips {
		if s.Status == db.SlipOpen {
			openCandidates = append(openCandidates, s)
		}
	}
	if len(openCandidates) == 0 {
		return nil, nil
	}

	dbStart = time.Now()
	loaded, err := slips.LoadViews(
		ctx,
		h.deps.Store,
		openCandidates,
		userID,
		now,
		map[int64][]db.Game{weekID: weekGames},
	)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	editable := make([]slips.View, 0, len(loaded))
	for _, v := range loaded {
		if v.Next.Step == slips.StepPick {
			editable = append(editable, v)
		}
	}
	return editable, nil
}

func (h *researchHandlers) loadDraftSlipView(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
	create bool,
) (*slips.View, error) {
	var (
		draftSlip db.Slip
		err       error
	)
	dbStart := time.Now()
	if create {
		draftSlip, err = h.deps.Store.FindOrCreateDraftSlip(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
	} else {
		var found bool
		draftSlip, found, err = h.deps.Store.DraftSlipForWeek(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil || !found {
			return nil, err
		}
	}

	dbStart = time.Now()
	dv, err := slips.LoadView(ctx, h.deps.Store, draftSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	return &dv, nil
}

func (h *researchHandlers) pickBuildTarget(
	ctx context.Context,
	groupID, userID int64,
	now time.Time,
	editableViews []slips.View,
	draftView *slips.View,
	requestedSlipID int64,
	forceNewDraft bool,
) *slips.View {
	if forceNewDraft {
		return draftView
	}
	if requestedSlipID > 0 {
		for i := range editableViews {
			if editableViews[i].Slip.ID == requestedSlipID {
				return &editableViews[i]
			}
		}
		if draftView != nil && draftView.Slip.ID == requestedSlipID {
			return draftView
		}
		if rv := h.loadRequestedSlipView(ctx, groupID, userID, now, requestedSlipID); rv != nil {
			return rv
		}
	}
	if len(editableViews) > 0 {
		return &editableViews[0]
	}
	return draftView
}

func (h *researchHandlers) loadRequestedSlipView(
	ctx context.Context,
	groupID, userID int64,
	now time.Time,
	requestedSlipID int64,
) *slips.View {
	dbStart := time.Now()
	reqSlip, err := h.deps.Store.SlipByID(ctx, requestedSlipID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil || reqSlip.GroupID != groupID || !reqSlip.Status.IsEditable() {
		return nil
	}
	if reqSlip.Status == db.SlipDraft && reqSlip.Name != db.DraftSlipName(userID) {
		return nil
	}
	dbStart = time.Now()
	rv, err := slips.LoadView(ctx, h.deps.Store, reqSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil
	}
	return &rv
}

// buildWorkbenchForSlip loads #build-workbench for one specific slip after an
// add or remove mutation. It uses slips.LoadView so Versus privacy holds.
func buildWorkbenchForSlip(
	ctx context.Context,
	deps Dependencies,
	slip db.Slip,
	user db.User,
	group db.Group,
	oob bool,
) (BuildWorkbenchView, error) {
	now := deps.now()
	dbStart := time.Now()
	target, err := slips.LoadView(ctx, deps.Store, slip, user.ID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return BuildWorkbenchView{}, err
	}

	var editableViews []slips.View
	weekSlips, err := deps.Store.SlipsForWeek(ctx, group.ID, slip.WeekID)
	if err == nil {
		openCandidates := make([]db.Slip, 0, len(weekSlips))
		for _, s := range weekSlips {
			if s.Status == db.SlipOpen {
				openCandidates = append(openCandidates, s)
			}
		}
		if len(openCandidates) > 0 {
			loaded, loadErr := slips.LoadViews(
				ctx, deps.Store, openCandidates, user.ID, now,
				map[int64][]db.Game{slip.WeekID: target.WeekGames},
			)
			if loadErr == nil {
				for _, v := range loaded {
					if v.Next.Step == slips.StepPick {
						editableViews = append(editableViews, v)
					}
				}
			}
		}
	}

	var draftView *slips.View
	if slip.Status == db.SlipDraft {
		draftView = &target
	} else if d, found, dErr := deps.Store.DraftSlipForWeek(ctx, group.ID, slip.WeekID, user.ID); dErr == nil && found {
		if dv, lErr := slips.LoadView(ctx, deps.Store, d, user.ID, now); lErr == nil {
			draftView = &dv
		}
	}

	options := buildSlipOptions(editableViews, draftView, target.Slip.ID)
	wb := buildWorkbenchFromView(ctx, deps.Store, target, user.ID, now, options)
	wb.OOB = oob
	return wb, nil
}

func buildSlipOptions(editable []slips.View, draft *slips.View, activeID int64) []BuildSlipOption {
	capLen := len(editable)
	if draft != nil {
		capLen++
	}
	options := make([]BuildSlipOption, 0, capLen)
	for _, v := range editable {
		options = append(options, BuildSlipOption{
			SlipID:    v.Slip.ID,
			Name:      v.Slip.Name,
			IsDraft:   false,
			PickCount: len(v.Mine),
			Limit:     pickLegLimit(v.Slip),
			Selected:  v.Slip.ID == activeID,
			Href:      buildSlipSwitchHref(v.Slip.ID),
		})
	}
	if draft != nil {
		options = append(options, BuildSlipOption{
			SlipID:    draft.Slip.ID,
			Name:      "Draft slip",
			IsDraft:   true,
			PickCount: len(draft.Mine),
			Limit:     pickLegLimit(draft.Slip),
			Selected:  draft.Slip.ID == activeID,
			Href:      buildSlipSwitchHref(draft.Slip.ID),
		})
	}
	return options
}

func buildSlipSwitchHref(slipID int64) string {
	u := url.Values{}
	u.Set("slip_id", strconv.FormatInt(slipID, 10))
	return "/build?" + u.Encode()
}

func buildWorkbenchFromView(
	ctx context.Context,
	store *db.Store,
	view slips.View,
	viewerID int64,
	now time.Time,
	options []BuildSlipOption,
) BuildWorkbenchView {
	slip := view.Slip
	isDraft := slip.Status == db.SlipDraft
	slipName := slip.Name
	if isDraft {
		slipName = "Draft slip"
	}

	past, _ := store.WeekPast(ctx, slip.WeekID, now)
	lockedGames := make(map[string]bool, len(view.Games))
	for _, game := range view.Games {
		if !past && !now.Before(game.Kickoff) {
			lockedGames[game.ID] = true
		}
	}

	names := memberStateNames(view.Members)
	visibleLegs := view.Visible
	sigStart := time.Now()
	reviewed := analyzer.ReviewSlipFromStore(ctx, store, now, slip.WeekID, view.Games, visibleLegs, names)
	AddDBTiming(ctx, time.Since(sigStart))

	review := reviewForOwner(
		newSlipReviewView(reviewed.Review, visibleLegs, names),
		viewerID,
	)
	breakdown := newSlipCompoundingView(reviewed.ForViewer(view.Mine).ChanceBreakdown())

	legs := make([]BuildWorkbenchLeg, 0, len(view.Mine))
	combinedLegs := make([]parlay.Leg, 0, len(view.Mine))
	for _, leg := range view.Mine {
		if leg.Odds != 0 {
			combinedLegs = append(combinedLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  leg.Result,
			})
		}
		gameLocked := leg.GameID != nil && lockedGames[*leg.GameID]
		oddsStr := "—"
		if leg.Odds != 0 {
			oddsStr = formatOdds(leg.Odds)
		}
		legs = append(legs, BuildWorkbenchLeg{
			ID:         leg.ID,
			Selection:  leg.Selection,
			Odds:       oddsStr,
			OddsValue:  leg.Odds,
			CanDelete:  slip.Status.IsEditable() && !gameLocked,
			DeleteURL:  fmt.Sprintf("/legs/%d?from=build", leg.ID),
			Review:     review.Legs[leg.ID],
			LintBadges: trayLintBadgesForLeg(leg.ID, review.Lints),
		})
	}

	wb := BuildWorkbenchView{
		Active:       true,
		SlipID:       slip.ID,
		SlipName:     slipName,
		IsDraft:      isDraft,
		Picked:       len(view.Mine),
		Limit:        pickLegLimit(slip),
		OpenHref:     fmt.Sprintf("/slips/%d", slip.ID),
		NewDraftHref: "/build?draft=1",
		Legs:         legs,
		Options:      options,
		Review:       review,
		Breakdown:    breakdown,
	}
	if isDraft {
		wb.OpenHref = fmt.Sprintf("/slips/%d/pick", slip.ID)
	}
	if len(combinedLegs) > 0 {
		combined := parlay.CombinedOdds(combinedLegs)
		wb.Combined = fmt.Sprintf("%.2fx", combined)
		wb.CombinedAmerican = formatOdds(parlay.DecimalToAmerican(combined))
		wb.CombinedImplied = parlay.FormatChance(parlay.DecimalImpliedProb(combined))
	}
	return wb
}

func parsePositiveInt64(raw string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}
