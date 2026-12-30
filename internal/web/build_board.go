package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/kalverra/parlay-club/internal/slips"
)

// build serves GET /build. The legacy 3-tab Slip Builder stays reachable
// through /build/view and its old query parameters until it is retired; the
// bare Build entry point renders the unified game-first pick shell.
func (h *researchHandlers) build(w http.ResponseWriter, r *http.Request) {
	if isLegacyBuildQuery(r.URL.Query()) {
		h.research(w, r)
		return
	}
	h.buildPickBoard(w, r)
}

// isLegacyBuildQuery reports whether the request carries a parameter only the
// retired explorer used. pickState's sort and risk params are intentionally not
// listed so a reload of the unified Build screen always stays unified.
func isLegacyBuildQuery(q url.Values) bool {
	return slices.ContainsFunc([]string{
		"view", "game_id", "player_id", "player", "cat", "grade", "fit", "legs", "limit",
	}, q.Has)
}

// buildPickBoard resolves the viewer's target slip and renders the same
// game-first pick shell as GET /slips/{id}/pick, with Build as the active tab
// and a compact target-slip switcher in the header. It reads cached rows only
// and never kicks a paid odds sync.
func (h *researchHandlers) buildPickBoard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sh := &slipHandlers{deps: h.deps}
	page := sh.pageWithTab(r, "Build", TabResearch)
	page.Wide = true
	page.Back = nil
	now := h.deps.now()

	var (
		target  *slips.View
		options []BuildSlipOption
	)
	if h.deps.Store != nil {
		week, err := h.deps.Store.LatestWeek(ctx)
		if err == nil {
			page.WeekLabel = weekLabel(week)
			requestedSlipID := parsePositiveInt64(r.URL.Query().Get("slip_id"))
			forceNewDraft := parseBoolFormValue(r.URL.Query().Get("draft"))
			resolved, resolvedOptions, resolveErr := h.resolveBuildPickTarget(
				ctx,
				week.ID,
				requestedSlipID,
				forceNewDraft,
			)
			if resolveErr != nil {
				h.deps.Logger.Error().Err(resolveErr).Msg("resolve build target")
				sh.serverError(w, resolveErr)
				return
			}
			target = resolved
			options = resolvedOptions
		}
	}

	if target == nil {
		// No week on record (or the shell tests have no store): render the
		// unified empty state without creating a slip or touching providers.
		empty := PickPage{
			Page:      page,
			SlipName:  "Build a slip",
			FromBuild: true,
		}
		empty.Body.Slate.NoGames = true
		sh.renderPageCtx(ctx, w, "pick", empty)
		return
	}

	slip := target.Slip
	state := parsePickState(r, slip, now)
	state.Build = true
	data, err := sh.pickPageData(ctx, slip, state)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	if r.URL.Query().Get("boost_open") == "1" {
		data.Boost.Open = true
	}
	data.FromBuild = true
	data.SlipOptions = options
	data.Page = page
	sh.renderPageCtx(ctx, w, "pick", data)
}

// resolveBuildPickTarget chooses the viewer's target editable slip for /build
// using the same privacy-safe resolution as the workbench: a requested
// ?slip_id=, the first open club slip in the pick step, or the viewer's Draft
// slip (created lazily when needed or with ?draft=1). Every slip read goes
// through slips.LoadView / slips.LoadViews.
func (h *researchHandlers) resolveBuildPickTarget(
	ctx context.Context,
	weekID int64,
	requestedSlipID int64,
	forceNewDraft bool,
) (*slips.View, []BuildSlipOption, error) {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return nil, nil, nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return nil, nil, nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil, nil, nil
	}
	now := h.deps.now()

	editableViews, err := loadEditableOpenViews(ctx, h.deps.Store, group.ID, weekID, user.ID, now, nil)
	if err != nil {
		return nil, nil, err
	}
	draftView, err := loadDraftSlipView(ctx, h.deps.Store, group.ID, weekID, user.ID, now, forceNewDraft)
	if err != nil {
		return nil, nil, err
	}

	target := h.pickBuildTarget(
		ctx,
		group.ID,
		weekID,
		user.ID,
		now,
		editableViews,
		draftView,
		requestedSlipID,
		forceNewDraft,
	)
	if target == nil {
		draftView, err = loadDraftSlipView(ctx, h.deps.Store, group.ID, weekID, user.ID, now, true)
		if err != nil {
			return nil, nil, err
		}
		target = draftView
	}
	if target == nil {
		return nil, nil, nil
	}
	return target, buildSlipOptions(editableViews, draftView, *target), nil
}
