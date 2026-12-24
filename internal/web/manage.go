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

// SlipManagePage is the full Manage slip screen (/slips/{id}/manage).
type SlipManagePage struct {
	Page
	Slip                SlipManageView
	Impact              slips.SlipImpact
	Name                string
	LegsPerMember       int
	SlateScope          string
	SlateScopes         []SlateScopeOption
	Members             []ManageMemberOption
	Games               []ManageGameOption
	SelectedGames       int
	Shortcuts           []SlateShortcut
	EditTierHigh        bool
	ShowOtherLegsNote   bool
	IsLocked            bool
	IsGraded            bool
	ReopenConfirm       string
	AckRecurring        bool
	RenameSuccess       string
	RenameError         string
	SettingsSuccess     string
	SettingsError       string
	DeleteTierHigh      bool
	DeleteSummary       string
	DeleteConfirmPrompt string
	DeleteBlastRadius   []string
	ConfirmName         string
	DeleteError         string
}

// SlipManageView carries the slip summary shown on the Manage slip screen.
type SlipManageView struct {
	ID             int64
	GroupID        int64
	Name           string
	Status         string
	ScopeLabel     string
	ModeBadge      string
	ModeClass      string
	Mode           ModePresentation
	IsVersus       bool
	IsSinglePlayer bool
	RulesSummary   string
	LegsPerMember  int
	MemberCount    int
	TotalLegCount  int
	IsRecurring    bool
}

// ManageMemberOption is one group member checkbox on the Manage slip screen.
type ManageMemberOption struct {
	ID       int64
	Name     string
	Selected bool
	LegCount int
	Locked   bool
}

// ManageGameOption is one game checkbox in the custom-scope checklist on the
// Manage slip screen.
type ManageGameOption struct {
	ID         string
	AwayTeam   string
	HomeTeam   string
	KickoffISO string
	Day        string
	Selected   bool
	HasLegs    bool
}

type manageFormState struct {
	RenameSuccess      string
	RenameError        string
	SettingsSuccess    string
	SettingsError      string
	OverrideName       *string
	OverrideLegs       *int
	OverrideMemberIDs  []int64
	HasOverrideMembers bool
	OverrideSlateScope string
	OverrideGameIDs    []string
	HasOverrideGames   bool
	AckRecurring       bool
	ConfirmName        string
	DeleteError        string
}

// manageSlipPage renders the Manage slip screen for a group member.
func (h *slipHandlers) manageSlipPage(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	data, err := h.buildManageSlipPage(r, slip, user.ID, manageFormState{})
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPageCtx(r.Context(), w, "slip-manage", data)
}

// renameSlip updates a slip's name regardless of status.
func (h *slipHandlers) renameSlip(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	rawName := r.PostForm.Get("name")
	updated, err := h.deps.Slips.RenameSlip(r.Context(), user.ID, slip.ID, rawName)
	if err != nil {
		if message, ok := fixableMessage(err); ok {
			if isHTMX(r) {
				h.writeFormError(w, message)
				return
			}
			data, buildErr := h.buildManageSlipPage(r, slip, user.ID, manageFormState{
				RenameError:  message,
				OverrideName: &rawName,
			})
			if buildErr != nil {
				h.serverError(w, buildErr)
				return
			}
			h.renderManagePageWithStatus(w, r, http.StatusUnprocessableEntity, data)
			return
		}
		h.serverError(w, err)
		return
	}

	data, err := h.buildManageSlipPage(r, updated, user.ID, manageFormState{
		RenameSuccess: "Slip name saved.",
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPageCtx(r.Context(), w, "slip-manage", data)
}

// updateSlipSettings applies structural edits to an OPEN slip and syncs
// kickoff reminders when the eligible game scope changes.
func (h *slipHandlers) updateSlipSettings(w http.ResponseWriter, r *http.Request) {
	slip, user, group, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	memberIDs, err := h.filterGroupMembers(r.Context(), group.ID, r.PostForm["member_id"])
	if err != nil {
		h.serverError(w, err)
		return
	}

	scope := strings.TrimSpace(r.PostForm.Get("slate_scope"))
	if scope == "" {
		scope = string(slip.SlateScope)
	}
	gameIDs := make([]string, 0, len(r.PostForm["game_id"]))
	for _, raw := range r.PostForm["game_id"] {
		if id := strings.TrimSpace(raw); id != "" {
			gameIDs = append(gameIDs, id)
		}
	}
	ackRecurring := r.PostForm.Get("ack_recurring") != ""

	formErrState := func(msg string, legsVal *int) manageFormState {
		return manageFormState{
			SettingsError:      msg,
			OverrideLegs:       legsVal,
			OverrideMemberIDs:  memberIDs,
			HasOverrideMembers: true,
			OverrideSlateScope: scope,
			OverrideGameIDs:    gameIDs,
			HasOverrideGames:   true,
			AckRecurring:       ackRecurring,
		}
	}

	legsPerMember := slip.LegsPerMember
	if raw := strings.TrimSpace(r.PostForm.Get("legs_per_member")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			h.renderSettingsError(w, r, slip, user.ID, formErrState("Legs per member must be a number.", nil))
			return
		}
		legsPerMember = parsed
	}

	impact, err := h.evaluateSlipManageImpact(r.Context(), slip, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if impact.CanEditSettings && impact.EditTier == slips.TierHigh && !ackRecurring {
		h.renderSettingsError(
			w, r, slip, user.ID,
			formErrState("Confirm that you want to edit this week's recurring group slip.", &legsPerMember),
		)
		return
	}

	name := strings.TrimSpace(r.PostForm.Get("name"))
	if name == "" {
		name = slip.Name
	}

	updated, err := h.deps.Slips.UpdateSlipSettings(r.Context(), user.ID, slip.ID, slips.UpdateSettingsInput{
		Name:          name,
		LegsPerMember: legsPerMember,
		MemberIDs:     memberIDs,
		SlateScope:    db.SlateScope(scope),
		GameIDs:       gameIDs,
	})
	if err != nil {
		if message, ok := fixableMessage(err); ok {
			h.renderSettingsError(w, r, slip, user.ID, formErrState(message, &legsPerMember))
			return
		}
		h.serverError(w, err)
		return
	}

	scopeChanged := updated.SlateScope != slip.SlateScope ||
		(updated.SlateScope == db.SlateScopeCustom && !sameStringSet(updated.GameIDs, slip.GameIDs))
	if scopeChanged {
		h.syncReminders(r.Context())
	}

	data, err := h.buildManageSlipPage(r, updated, user.ID, manageFormState{
		SettingsSuccess: "Slip settings saved.",
		AckRecurring:    ackRecurring,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPageCtx(r.Context(), w, "slip-manage", data)
}

// deleteSlip hard-deletes a slip after server-side risk-tier verification and
// redirects to the group's week overview.
func (h *slipHandlers) deleteSlip(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	confirmName := r.PostForm.Get("confirm_name")
	err := h.deps.Slips.DeleteSlip(r.Context(), user.ID, slip.ID, slips.DeleteSlipInput{
		ConfirmName: confirmName,
	})
	if err != nil {
		if message, ok := fixableMessage(err); ok {
			if isHTMX(r) {
				h.writeFormError(w, message)
				return
			}
			data, buildErr := h.buildManageSlipPage(r, slip, user.ID, manageFormState{
				ConfirmName: confirmName,
				DeleteError: message,
			})
			if buildErr != nil {
				h.serverError(w, buildErr)
				return
			}
			h.renderManagePageWithStatus(w, r, http.StatusUnprocessableEntity, data)
			return
		}
		h.serverError(w, err)
		return
	}

	target := fmt.Sprintf("/groups/%d/week", slip.GroupID)
	if isHTMX(r) {
		w.Header().Set("Hx-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *slipHandlers) renderSettingsError(
	w http.ResponseWriter,
	r *http.Request,
	slip db.Slip,
	viewerID int64,
	state manageFormState,
) {
	if isHTMX(r) {
		h.writeFormError(w, state.SettingsError)
		return
	}
	data, err := h.buildManageSlipPage(r, slip, viewerID, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderManagePageWithStatus(w, r, http.StatusUnprocessableEntity, data)
}

func (h *slipHandlers) renderManagePageWithStatus(
	w http.ResponseWriter,
	_ *http.Request,
	status int,
	data SlipManagePage,
) {
	html, err := h.deps.Renderer.Render("slip-manage", data)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(html)
}

func (h *slipHandlers) evaluateSlipManageImpact(
	ctx context.Context,
	slip db.Slip,
	viewerID int64,
) (slips.SlipImpact, error) {
	members, err := h.deps.Store.SlipMembers(ctx, slip.ID)
	if err != nil {
		return slips.SlipImpact{}, err
	}
	legs, err := h.deps.Store.LegsForSlip(ctx, slip.ID)
	if err != nil {
		return slips.SlipImpact{}, err
	}
	wagers, err := h.deps.Store.WagersForSlip(ctx, slip.ID)
	if err != nil {
		return slips.SlipImpact{}, err
	}
	games, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return slips.SlipImpact{}, err
	}
	groupMembers, err := h.deps.Store.Members(ctx, slip.GroupID)
	if err != nil {
		return slips.SlipImpact{}, err
	}
	return slips.EvaluateManageImpact(
		slip,
		members,
		legs,
		wagers,
		games,
		len(groupMembers),
		viewerID,
		h.deps.now(),
	), nil
}

func (h *slipHandlers) buildManageSlipPage(
	r *http.Request,
	slip db.Slip,
	viewerID int64,
	state manageFormState,
) (SlipManagePage, error) {
	ctx := r.Context()
	members, err := h.deps.Store.SlipMembers(ctx, slip.ID)
	if err != nil {
		return SlipManagePage{}, err
	}
	legs, err := h.deps.Store.LegsForSlip(ctx, slip.ID)
	if err != nil {
		return SlipManagePage{}, err
	}
	wagers, err := h.deps.Store.WagersForSlip(ctx, slip.ID)
	if err != nil {
		return SlipManagePage{}, err
	}
	games, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return SlipManagePage{}, err
	}
	groupMembers, err := h.deps.Store.Members(ctx, slip.GroupID)
	if err != nil {
		return SlipManagePage{}, err
	}

	now := h.deps.now()
	impact := slips.EvaluateManageImpact(slip, members, legs, wagers, games, len(groupMembers), viewerID, now)

	legCounts := make(map[int64]int, len(members))
	legsByGame := make(map[string]bool, len(legs))
	for _, leg := range legs {
		legCounts[leg.UserID]++
		if leg.GameID != nil && *leg.GameID != "" {
			legsByGame[*leg.GameID] = true
		}
	}

	selectedMembers := make(map[int64]bool, len(members))
	if state.HasOverrideMembers {
		for _, id := range state.OverrideMemberIDs {
			selectedMembers[id] = true
		}
	} else {
		for _, m := range members {
			selectedMembers[m.User.ID] = true
		}
	}

	memberOptions := make([]ManageMemberOption, 0, len(groupMembers))
	for _, gm := range groupMembers {
		count := legCounts[gm.ID]
		locked := count > 0
		memberOptions = append(memberOptions, ManageMemberOption{
			ID:       gm.ID,
			Name:     gm.Name,
			Selected: locked || selectedMembers[gm.ID],
			LegCount: count,
			Locked:   locked,
		})
	}

	slateScope := string(slip.SlateScope)
	if state.OverrideSlateScope != "" {
		slateScope = state.OverrideSlateScope
	}

	selectedGames := make(map[string]bool)
	switch {
	case state.HasOverrideGames:
		for _, id := range state.OverrideGameIDs {
			selectedGames[id] = true
		}
	case slip.SlateScope == db.SlateScopeCustom:
		for _, id := range slip.GameIDs {
			selectedGames[id] = true
		}
	default:
		for _, g := range slips.FilterGamesForSlip(games, slip) {
			selectedGames[g.ID] = true
		}
	}

	gameOptions, shortcuts, selectedCount := buildManageGames(games, now, selectedGames, legsByGame)

	name := slip.Name
	if state.OverrideName != nil {
		name = *state.OverrideName
	}
	legsPerMember := slip.LegsPerMember
	if state.OverrideLegs != nil {
		legsPerMember = *state.OverrideLegs
	}

	placedNames := make([]string, 0, len(members))
	for _, m := range members {
		if m.PlacedAt != nil {
			placedNames = append(placedNames, m.User.Name)
		}
	}
	var reopenConfirm string
	if len(placedNames) == 1 {
		reopenConfirm = fmt.Sprintf(
			"1 member already placed this slip (%s). Reopen to edit anyway?",
			placedNames[0],
		)
	} else if len(placedNames) > 1 {
		reopenConfirm = fmt.Sprintf(
			"%d members already placed this slip (%s). Reopen to edit anyway?",
			len(placedNames),
			slips.NameList(placedNames),
		)
	}

	page := h.pageForGroup(r, "Manage "+slip.Name, slip.GroupID)
	displayMode := slips.EffectiveDisplayMode(slip, len(groupMembers), len(members))
	var rulesSummary string
	if slip.Mode.IsVersus() {
		rulesSummary = slips.VersusRuleSummary(slip.Rules)
	}

	return SlipManagePage{
		Page: page,
		Slip: SlipManageView{
			ID:             slip.ID,
			GroupID:        slip.GroupID,
			Name:           slip.Name,
			Status:         string(slip.Status),
			ScopeLabel:     slip.SlateScope.Label(),
			ModeBadge:      displayMode.Label(),
			ModeClass:      modeBadgeClass(displayMode),
			Mode:           modePresentation(displayMode),
			IsVersus:       displayMode == slips.DisplayModeVersus,
			IsSinglePlayer: displayMode == slips.DisplayModeSinglePlayer,
			RulesSummary:   rulesSummary,
			LegsPerMember:  slip.LegsPerMember,
			MemberCount:    len(members),
			TotalLegCount:  len(legs),
			IsRecurring:    impact.IsRecurring,
		},
		Impact:              impact,
		Name:                name,
		LegsPerMember:       legsPerMember,
		SlateScope:          slateScope,
		SlateScopes:         allSlateScopeOptions(slateScope),
		Members:             memberOptions,
		Games:               gameOptions,
		SelectedGames:       selectedCount,
		Shortcuts:           shortcuts,
		EditTierHigh:        impact.EditTier == slips.TierHigh,
		ShowOtherLegsNote:   impact.EditTier == slips.TierLow && impact.OtherMembersLegCount > 0,
		IsLocked:            slip.Status == db.SlipLocked,
		IsGraded:            slip.Status == db.SlipGraded,
		ReopenConfirm:       reopenConfirm,
		AckRecurring:        state.AckRecurring,
		RenameSuccess:       state.RenameSuccess,
		RenameError:         state.RenameError,
		SettingsSuccess:     state.SettingsSuccess,
		SettingsError:       state.SettingsError,
		DeleteTierHigh:      impact.DeleteTier == slips.TierHigh,
		DeleteSummary:       deleteSummary(slip, impact),
		DeleteConfirmPrompt: fmt.Sprintf("Delete %s? This cannot be undone.", slip.Name),
		DeleteBlastRadius:   buildDeleteBlastRadius(slip, impact),
		ConfirmName:         state.ConfirmName,
		DeleteError:         state.DeleteError,
	}, nil
}

func deleteSummary(slip db.Slip, impact slips.SlipImpact) string {
	statusLabel := string(slip.Status)
	if impact.IsClosed {
		statusLabel = "Closed"
	}
	return fmt.Sprintf(
		"%s slip · %d %s",
		statusLabel,
		impact.TotalLegCount,
		pluralWord(impact.TotalLegCount, "leg", "legs"),
	)
}

func buildDeleteBlastRadius(slip db.Slip, impact slips.SlipImpact) []string {
	var bullets []string
	switch {
	case impact.IsLive:
		bullets = append(bullets, "Live slip: games are already in progress or finished.")
	case slip.Status == db.SlipGraded:
		bullets = append(bullets, "Settled slip: removes this slip from group history.")
	case slip.Status == db.SlipLocked:
		bullets = append(bullets, "Locked slip: picking has been finalized.")
	default:
		bullets = append(bullets, "Open slip: still active for this week.")
	}

	bullets = append(bullets, fmt.Sprintf(
		"%d %s across %d %s will be permanently deleted.",
		impact.TotalLegCount,
		pluralWord(impact.TotalLegCount, "leg", "legs"),
		impact.MemberCount,
		pluralWord(impact.MemberCount, "member", "members"),
	))

	if impact.OtherMembersLegCount > 0 {
		bullets = append(bullets, fmt.Sprintf(
			"Includes %d %s added by other members.",
			impact.OtherMembersLegCount,
			pluralWord(impact.OtherMembersLegCount, "leg", "legs"),
		))
	}

	if impact.PlacedCount > 0 {
		bullets = append(bullets, fmt.Sprintf(
			"%d %s already marked this slip placed.",
			impact.PlacedCount,
			pluralWord(impact.PlacedCount, "member has", "members have"),
		))
	}

	if impact.WagerCount > 0 {
		bullets = append(bullets, fmt.Sprintf(
			"%d logged %s will be removed from Record Book P/L.",
			impact.WagerCount,
			pluralWord(impact.WagerCount, "wager", "wagers"),
		))
	} else if slip.Status == db.SlipGraded {
		bullets = append(bullets, "Record Book stats and results for this slip will be removed.")
	}

	bullets = append(bullets, "Any shared /s/... link for this slip will stop working.")

	if impact.IsRecurring {
		bullets = append(bullets, "Skips this week's recurring slip; future weeks will still generate.")
	}

	return bullets
}

func pluralWord(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

func allSlateScopeOptions(selected string) []SlateScopeOption {
	if selected == "" {
		selected = string(db.SlateScopeSundayMain)
	}
	scopes := []db.SlateScope{
		db.SlateScopeThursday,
		db.SlateScopeSundayMain,
		db.SlateScopeWeekend,
		db.SlateScopeFullWeek,
		db.SlateScopeCustom,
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

func buildManageGames(
	allGames []db.Game,
	now time.Time,
	selected map[string]bool,
	legsByGame map[string]bool,
) ([]ManageGameOption, []SlateShortcut, int) {
	included := make([]db.Game, 0, len(allGames))
	hasDay := make(map[string]bool)
	for _, g := range allGames {
		if !now.Before(g.Kickoff) && !legsByGame[g.ID] && !selected[g.ID] {
			continue
		}
		included = append(included, g)
		day := strings.ToLower(g.Kickoff.In(tz.Eastern).Weekday().String())
		hasDay[day] = true
	}

	options := make([]ManageGameOption, 0, len(included))
	selectedCount := 0
	for _, g := range included {
		day := strings.ToLower(g.Kickoff.In(tz.Eastern).Weekday().String())
		hasLegs := legsByGame[g.ID]
		sel := hasLegs || selected[g.ID]
		if sel {
			selectedCount++
		}
		options = append(options, ManageGameOption{
			ID:         g.ID,
			AwayTeam:   g.AwayTeam,
			HomeTeam:   g.HomeTeam,
			KickoffISO: g.Kickoff.UTC().Format(time.RFC3339),
			Day:        day,
			Selected:   sel,
			HasLegs:    hasLegs,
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

func sameStringSet(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	setA := make(map[string]struct{}, len(a))
	for _, s := range a {
		setA[s] = struct{}{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, s := range b {
		setB[s] = struct{}{}
	}
	if len(setA) != len(setB) {
		return false
	}
	for s := range setA {
		if _, ok := setB[s]; !ok {
			return false
		}
	}
	return true
}
