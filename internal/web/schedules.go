package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// scheduleHandlers serves recurring group slip schedule routes.
type scheduleHandlers struct {
	baseHandlers
}

func (h *scheduleHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /groups/{id}/schedules", h.listSchedules)
	mux.HandleFunc("POST /groups/{id}/schedules", h.createSchedule)
	mux.HandleFunc("POST /groups/{id}/schedules/{scheduleID}/active", h.setScheduleActive)
	mux.HandleFunc("PATCH /groups/{id}/schedules/{scheduleID}", h.updateSchedule)
	mux.HandleFunc("DELETE /groups/{id}/schedules/{scheduleID}", h.deleteSchedule)
}

// scheduleForMember loads a schedule from r.PathValue("scheduleID"), verifies that
// r.PathValue("id") matches sched.GroupID, and verifies that the current user is a member of the group.
func (h *scheduleHandlers) scheduleForMember(w http.ResponseWriter, r *http.Request) (db.GroupSlipSchedule, bool) {
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return db.GroupSlipSchedule{}, false
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}

	groupID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}
	scheduleID, valid := parseID(r.PathValue("scheduleID"))
	if !valid {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}

	sched, err := h.deps.Store.GroupSlipScheduleByID(r.Context(), scheduleID)
	if errors.Is(err, db.ErrScheduleNotFound) {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}
	if err != nil {
		h.serverError(w, err)
		return db.GroupSlipSchedule{}, false
	}
	if sched.GroupID != groupID {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}

	member, err := h.deps.Store.IsMember(r.Context(), groupID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return db.GroupSlipSchedule{}, false
	}
	if !member {
		http.NotFound(w, r)
		return db.GroupSlipSchedule{}, false
	}

	return sched, true
}

type scheduleInput struct {
	Name          string
	SlateScope    db.SlateScope
	LegsPerMember int
	Mode          db.SlipMode
	HasMode       bool
	ChanceRule    db.ChanceRule
	HasChanceRule bool
	MinPct        *int
	HasMinPct     bool
	MaxPct        *int
	HasMaxPct     bool
}

func decodeScheduleInput(w http.ResponseWriter, r *http.Request) (scheduleInput, bool) {
	var input scheduleInput
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			Name          string  `json:"name"`
			SlateScope    string  `json:"slate_scope"`
			LegsPerMember int     `json:"legs_per_member"`
			Mode          *string `json:"mode"`
			ChanceRule    *string `json:"chance_rule"`
			ChanceMinPct  *int    `json:"chance_min_pct"`
			ChanceMaxPct  *int    `json:"chance_max_pct"`
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFormBytes))
		if err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return scheduleInput{}, false
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &payload); err != nil {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return scheduleInput{}, false
			}
			var rawKeys map[string]json.RawMessage
			_ = json.Unmarshal(raw, &rawKeys)
			if _, ok := rawKeys["chance_min_pct"]; ok {
				input.HasMinPct = true
				input.MinPct = payload.ChanceMinPct
			}
			if _, ok := rawKeys["chance_max_pct"]; ok {
				input.HasMaxPct = true
				input.MaxPct = payload.ChanceMaxPct
			}
		}
		input.Name = payload.Name
		input.SlateScope = db.SlateScope(payload.SlateScope)
		input.LegsPerMember = payload.LegsPerMember
		if payload.Mode != nil {
			mode, err := parseSlipMode(*payload.Mode)
			if err != nil {
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				return scheduleInput{}, false
			}
			input.Mode = mode
			input.HasMode = true
		}
		if payload.ChanceRule != nil {
			rule := db.ChanceRule(strings.ToLower(strings.TrimSpace(*payload.ChanceRule)))
			if rule == "" {
				rule = db.ChanceRuleNone
			}
			if !rule.Valid() {
				http.Error(w, db.ErrChanceRuleInvalid.Error(), http.StatusUnprocessableEntity)
				return scheduleInput{}, false
			}
			input.ChanceRule = rule
			input.HasChanceRule = true
		}
		return input, true
	}

	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return scheduleInput{}, false
	}
	input.Name = r.PostForm.Get("name")
	input.SlateScope = db.SlateScope(r.PostForm.Get("slate_scope"))
	if rawLegs := r.PostForm.Get("legs_per_member"); rawLegs != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(rawLegs))
		if err != nil {
			http.Error(w, "Legs per member must be a number.", http.StatusUnprocessableEntity)
			return scheduleInput{}, false
		}
		input.LegsPerMember = parsed
	}
	if r.PostForm.Has("mode") {
		mode, err := parseSlipMode(r.PostForm.Get("mode"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return scheduleInput{}, false
		}
		input.Mode = mode
		input.HasMode = true
	}
	if r.PostForm.Has("chance_rule") {
		rule := db.ChanceRule(strings.ToLower(strings.TrimSpace(r.PostForm.Get("chance_rule"))))
		if rule == "" {
			rule = db.ChanceRuleNone
		}
		if !rule.Valid() {
			http.Error(w, db.ErrChanceRuleInvalid.Error(), http.StatusUnprocessableEntity)
			return scheduleInput{}, false
		}
		input.ChanceRule = rule
		input.HasChanceRule = true
	}
	if r.PostForm.Has("chance_min_pct") {
		minPct, err := parseOptionalPctPtr(r.PostForm.Get("chance_min_pct"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return scheduleInput{}, false
		}
		input.MinPct = minPct
		input.HasMinPct = true
	}
	if r.PostForm.Has("chance_max_pct") {
		maxPct, err := parseOptionalPctPtr(r.PostForm.Get("chance_max_pct"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return scheduleInput{}, false
		}
		input.MaxPct = maxPct
		input.HasMaxPct = true
	}
	return input, true
}

// createSchedule adds a recurring slip schedule for a group.
func (h *scheduleHandlers) createSchedule(w http.ResponseWriter, r *http.Request) {
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	groupID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}

	member, err := h.deps.Store.IsMember(r.Context(), groupID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}

	input, ok := decodeScheduleInput(w, r)
	if !ok {
		return
	}
	if input.LegsPerMember == 0 {
		input.LegsPerMember = slips.DefaultLegsPerMember
	}

	mode := db.SlipModeCoOp
	if input.HasMode {
		mode = input.Mode
	}
	var rules db.VersusRules
	if mode.IsVersus() {
		groupMembers, err := h.deps.Store.Members(r.Context(), groupID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if len(groupMembers) <= 1 {
			h.respondError(w, ErrVersusNeedsGroup)
			return
		}
		rules = db.VersusRules{
			ChanceRule: input.ChanceRule,
			MinPct:     input.MinPct,
			MaxPct:     input.MaxPct,
		}
		if rules.ChanceRule == "" {
			rules.ChanceRule = db.ChanceRuleNone
		}
		if err := rules.Validate(); err != nil {
			h.respondError(w, err)
			return
		}
	}

	sched, err := h.deps.Store.CreateGroupSlipScheduleWithOptions(
		r.Context(),
		groupID,
		input.Name,
		input.SlateScope,
		input.LegsPerMember,
		mode,
		rules,
	)
	if err != nil {
		h.respondError(w, err)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(sched)
		return
	}
	if isHTMX(r) {
		w.Header().Set("Hx-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	h.redirect(w, r, fmt.Sprintf("/groups/%d/week", groupID))
}

// setScheduleActive turns a recurring schedule on or off.
func (h *scheduleHandlers) setScheduleActive(w http.ResponseWriter, r *http.Request) {
	sched, ok := h.scheduleForMember(w, r)
	if !ok {
		return
	}

	var (
		active      bool
		validActive bool
	)
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			Active *bool `json:"active"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFormBytes)).
			Decode(&payload); err != nil &&
			!errors.Is(err, io.EOF) {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
		if payload.Active != nil {
			active = *payload.Active
		} else {
			active = !sched.IsActive
		}
		validActive = true
	} else {
		if err := readForm(w, r); err != nil {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
			return
		}
		active, validActive = parseActive(r.PostForm.Get("active"), sched.IsActive)
	}

	if !validActive {
		h.writeFormError(w, "Active must be on or off.")
		return
	}

	updated, err := h.deps.Store.SetGroupSlipScheduleActive(r.Context(), sched.ID, active)
	if err != nil {
		h.respondError(w, err)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(updated)
		return
	}
	if isHTMX(r) {
		w.Header().Set("Hx-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	h.redirect(w, r, fmt.Sprintf("/groups/%d/week", sched.GroupID))
}

// listSchedules returns the recurring schedules for a group.
func (h *scheduleHandlers) listSchedules(w http.ResponseWriter, r *http.Request) {
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	groupID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}

	member, err := h.deps.Store.IsMember(r.Context(), groupID, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}

	schedules, err := h.deps.Store.GroupSlipSchedules(r.Context(), groupID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(schedules)
}

// updateSchedule changes a schedule's name, slate scope, or legs per member.
func (h *scheduleHandlers) updateSchedule(w http.ResponseWriter, r *http.Request) {
	sched, ok := h.scheduleForMember(w, r)
	if !ok {
		return
	}

	input, ok := decodeScheduleInput(w, r)
	if !ok {
		return
	}

	name := input.Name
	if name == "" {
		name = sched.Name
	}
	slateScope := input.SlateScope
	if slateScope == "" {
		slateScope = sched.SlateScope
	}
	legsPerMember := input.LegsPerMember
	if legsPerMember == 0 {
		legsPerMember = sched.LegsPerMember
	}

	mode := sched.Mode
	if input.HasMode {
		mode = input.Mode
	}
	rules := sched.Rules
	if input.HasChanceRule {
		rules.ChanceRule = input.ChanceRule
	}
	if input.HasMinPct {
		rules.MinPct = input.MinPct
	}
	if input.HasMaxPct {
		rules.MaxPct = input.MaxPct
	}
	if mode.IsVersus() {
		groupMembers, err := h.deps.Store.Members(r.Context(), sched.GroupID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if len(groupMembers) <= 1 {
			h.respondError(w, ErrVersusNeedsGroup)
			return
		}
		if rules.ChanceRule == "" {
			rules.ChanceRule = db.ChanceRuleNone
		}
		if err := rules.Validate(); err != nil {
			h.respondError(w, err)
			return
		}
	} else {
		rules = db.VersusRules{ChanceRule: db.ChanceRuleNone}
	}

	updated, err := h.deps.Store.UpdateGroupSlipScheduleWithOptions(
		r.Context(), sched.ID, name, slateScope, legsPerMember, mode, rules,
	)
	if err != nil {
		h.respondError(w, err)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(updated)
		return
	}
	if isHTMX(r) {
		w.Header().Set("Hx-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	h.redirect(w, r, fmt.Sprintf("/groups/%d/week", sched.GroupID))
}

// deleteSchedule removes a recurring slip schedule.
func (h *scheduleHandlers) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	sched, ok := h.scheduleForMember(w, r)
	if !ok {
		return
	}

	if err := h.deps.Store.DeleteGroupSlipSchedule(r.Context(), sched.ID); err != nil {
		h.respondError(w, err)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if isHTMX(r) {
		w.Header().Set("Hx-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	h.redirect(w, r, fmt.Sprintf("/groups/%d/week", sched.GroupID))
}
