package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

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
			dock, dockErr := h.pick().
				pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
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
