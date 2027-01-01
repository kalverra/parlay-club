package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/tz"
)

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
