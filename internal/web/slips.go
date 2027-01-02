package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
)

// slipHandlers serves slips, drafts, legs, wagers, panels, live refresh, and
// slip lifecycle routes.
type slipHandlers struct {
	baseHandlers
}

func (h *slipHandlers) pick() *pickHandlers {
	return &pickHandlers{baseHandlers: h.baseHandlers}
}

// Routes mounts every slip route. They sit inside RequireUser and the group
// scope, so the signed-in person and active group are already on the context.
func (h *slipHandlers) Routes(mux *http.ServeMux) {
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
	mux.HandleFunc("PUT /slips/{id}/pitch", h.setSlipPitch)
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
