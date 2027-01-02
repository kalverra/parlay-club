package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// LegFormView is the add or edit leg form.
type LegFormView struct {
	SlipID       int64
	LegID        int64
	Action       string
	Target       string
	Editing      bool
	Quick        bool
	Market       string
	Selection    string
	Team         string
	PlayerName   string
	Side         string
	Line         string
	Odds         string
	GameID       string
	GameOptional bool
	IsAlt        bool
	TDTier       string
	Games        []GameOption
	Players      []string
}

// GameOption is one choice in the leg form's game picker.
type GameOption struct {
	ID       string
	Label    string
	Selected bool
}

// LegAddedView is the confirmation a quick-add pill swaps in.
type LegAddedView struct {
	Selection string
}

// editLegForm shows the leg form filled from an existing leg.
func (h *slipHandlers) editLegForm(w http.ResponseWriter, r *http.Request) {
	leg, _, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	form, err := h.withGames(r.Context(), legFormView(leg), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartial(w, "leg-form", form)
}

// withGames fills the leg form's game picker. Games that already kicked off
// stay off a current week's list; a past week lists them all so history can be
// entered. The game stays optional on a past week, on an edit that had none, or
// when the week has no game to pick.
func (h *slipHandlers) withGames(
	ctx context.Context,
	form LegFormView,
	slip db.Slip,
) (LegFormView, error) {
	now := h.deps.now()
	past, err := h.deps.Store.WeekPast(ctx, slip.WeekID, now)
	if err != nil {
		return LegFormView{}, err
	}
	games, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return LegFormView{}, err
	}
	games = slips.FilterGamesForSlip(games, slip)

	selected := false
	for _, game := range games {
		if !past && !now.Before(game.Kickoff) {
			continue
		}
		option := GameOption{
			ID:    game.ID,
			Label: gameOptionLabel(game),
		}
		if game.ID == form.GameID {
			option.Selected = true
			selected = true
		}
		form.Games = append(form.Games, option)
	}
	form.GameOptional = past || len(form.Games) == 0 ||
		(form.Editing && form.GameID == "")
	if !selected && form.GameID != "" {
		form.Games = append(
			[]GameOption{{Label: "Pick a game", Selected: true}},
			form.Games...,
		)
		form.GameOptional = false
	}
	if h.deps.Store != nil {
		players, err := h.deps.Store.WeekPlayerNames(ctx, slip.WeekID)
		if err != nil {
			return LegFormView{}, err
		}
		form.Players = players
	}
	return form, nil
}

// gameOptionLabel is one game's line in the leg form's picker.
func gameOptionLabel(game db.Game) string {
	kickoff := game.Kickoff.UTC()
	return fmt.Sprintf(
		"%s @ %s · %s",
		game.AwayTeam,
		game.HomeTeam,
		kickoff.Format("Mon 3:04 PM")+" UTC",
	)
}

// addLeg adds one leg for the signed-in member.
func (h *slipHandlers) addLeg(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	leg, valid := h.legFromForm(w, r, slip.ID)
	if !valid {
		return
	}

	created, err := h.deps.Slips.AddLeg(r.Context(), user.ID, leg)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.PostForm.Get("from") {
	case "board":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pick().pickPairRow(r.Context(), slip, created, true))
		return
	case "market":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pick().pickMarketPairRow(r.Context(), slip, created, true))
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(created.GameID))
		return
	case "pick":
		data, err := h.pick().pickPageData(r.Context(), slip, parsePickState(r, slip, h.deps.now()))
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
		h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
		return
	case "signals":
		h.pick().renderSignalsAddedLeg(w, r, slip, created)
		return
	case "search":
		w.Header().Set(
			"Hx-Trigger",
			`{"search-leg-added": true, "tray-updated": true, "slip-updated": true, "board-updated": true}`,
		)
		w.WriteHeader(http.StatusOK)
		return
	case "research":
		w.Header().Set("Hx-Trigger", "slip-updated")
		target := safeReturnPath(r.PostForm.Get("return"))
		if target == "" {
			target = "/build"
		}
		h.redirect(w, r, target)
		return
	}
	// Tell the browser the bottom sheet can close now that the leg landed.
	w.Header().Set("Hx-Trigger", "leg-saved")
	if r.PostForm.Get("quick") != "" {
		h.renderPartial(w, "leg-added", LegAddedView{Selection: created.Selection})
		return
	}
	h.renderPanel(w, r, slip)
}

// addLegsBatch atomically adds a combo of legs from indexed form fields
// (legs[0][...], legs[1][...], ...), skipping selections already on the
// viewer's slip and refusing when remaining capacity is insufficient.
func (h *slipHandlers) addLegsBatch(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	legs, valid := h.legsFromBatchForm(w, r, slip.ID)
	if !valid {
		return
	}

	if _, err := h.deps.Slips.AddLegs(r.Context(), user.ID, slip.ID, legs); err != nil {
		h.respondError(w, err)
		return
	}

	switch r.PostForm.Get("from") {
	case "board", "pick":
		data, err := h.pick().pickPageData(r.Context(), slip, parsePickState(r, slip, h.deps.now()))
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
		h.renderPartialCtx(r.Context(), w, "pick-body", data.Body)
		return
	case "dock":
		dock, err := h.pick().pickDockData(r.Context(), slip)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated, slip-updated")
		h.renderPartial(w, "pick-dock", dock)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	h.renderPanel(w, r, slip)
}

// updateLeg saves the pick fields of an existing leg.
func (h *slipHandlers) updateLeg(w http.ResponseWriter, r *http.Request) {
	existing, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	leg, valid := h.legFromForm(w, r, existing.SlipID)
	if !valid {
		return
	}
	leg.ID = existing.ID

	updated, err := h.deps.Slips.UpdateLeg(r.Context(), user.ID, leg)
	if err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), existing.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.PostForm.Get("from") {
	case "board", "market":
		trigger := "tray-updated"
		if !sameBoardLine(existing, updated) {
			// The swapped-out line is still on screen. Refresh the board so it
			// does not keep a delete button for a leg that moved away.
			trigger = "tray-updated, board-updated"
		}
		w.Header().Set("Hx-Trigger", trigger)
		if r.PostForm.Get("from") == "market" {
			h.renderPartial(w, "pick-line-group", h.pick().pickMarketPairRow(r.Context(), slip, updated, true))
		} else {
			h.renderPartial(w, "pick-line-group", h.pick().pickPairRow(r.Context(), slip, updated, true))
		}
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(updated.GameID))
		return
	case "tray":
		dock, err := h.pick().pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated")
		h.renderPartial(w, "pick-tray", dock)
		return
	}
	w.Header().Set("Hx-Trigger", "leg-saved")
	h.renderPanel(w, r, slip)
}

// setLegResult grades one leg by hand. Any slip member can set any leg's
// result, and the refreshed panel shows the recomputed slip.
func (h *slipHandlers) setLegResult(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	result := parlay.Result(strings.ToUpper(strings.TrimSpace(r.PostForm.Get("result"))))
	slip, err := h.deps.Slips.SetLegResult(r.Context(), user.ID, leg.ID, result)
	if err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// voteLeg records the signed-in member's vote on someone else's leg. Up, down,
// and clear refresh the panel so the tally updates without a reload.
func (h *slipHandlers) voteLeg(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	value, err := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("value")))
	if err != nil || (value != -1 && value != 0 && value != 1) {
		h.writeFormError(w, slips.ErrVoteInvalid.Error())
		return
	}
	if err := h.deps.Slips.Vote(r.Context(), user.ID, leg.ID, value); err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	h.renderPanel(w, r, slip)
}

// deleteLeg removes one leg.
func (h *slipHandlers) deleteLeg(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.DeleteLeg(r.Context(), user.ID, leg.ID); err != nil {
		h.respondError(w, err)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	switch r.URL.Query().Get("from") {
	case "tray":
		dock, err := h.pick().pickDockDataWithBoost(r.Context(), slip, parsePickState(r, slip, h.deps.now()).Boost)
		if err != nil {
			h.serverError(w, err)
			return
		}
		w.Header().Set("Hx-Trigger", "tray-updated, board-updated")
		h.renderPartial(w, "pick-tray", dock)
		return
	case "board":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pick().pickPairRow(r.Context(), slip, leg, false))
		return
	case "market":
		w.Header().Set("Hx-Trigger", "tray-updated")
		h.renderPartial(w, "pick-line-group", h.pick().pickMarketPairRow(r.Context(), slip, leg, false))
		return
	case "detail":
		h.renderPickDetailSwap(w, r, slip, db.StringValue(leg.GameID))
		return
	case "signals":
		h.pick().renderSignalsRemovedLeg(w, r, slip, leg)
		return
	}
	h.renderPanel(w, r, slip)
}

// renderPickDetailSwap refreshes #pick-detail after a pick-board mutation in
// grouped/grade mode without touching the slate or triggering external refreshes.
func (h *slipHandlers) renderPickDetailSwap(
	w http.ResponseWriter,
	r *http.Request,
	slip db.Slip,
	fallbackGameID string,
) {
	state := parsePickState(r, slip, h.deps.now())
	if state.GameID == "" {
		state.GameID = fallbackGameID
	}
	detail, ok, err := h.pick().pickDetailData(r.Context(), slip, state)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "tray-updated, slip-updated")
	if !ok {
		h.renderPartialCtx(r.Context(), w, "pick-detail-empty", nil)
		return
	}
	detail.OOB = true
	h.renderPartialCtx(r.Context(), w, "pick-detail", detail)
}

// legFormView maps a stored leg to the edit form.
func legFormView(leg db.Leg) LegFormView {
	view := LegFormView{
		SlipID:    leg.SlipID,
		LegID:     leg.ID,
		Action:    fmt.Sprintf("/legs/%d", leg.ID),
		Target:    "#slip-panel",
		Editing:   true,
		Market:    leg.MarketType,
		Selection: leg.Selection,
		Odds:      strconv.Itoa(leg.Odds),
		IsAlt:     leg.IsAlt,
	}
	if leg.MarketType == "ANYTIME_TD" {
		switch db.TDTarget(leg.Line) {
		case 2:
			view.TDTier = "1.5"
		case 3:
			view.TDTier = "2.5"
		default:
			view.TDTier = "1"
		}
	}
	if leg.Team != nil {
		view.Team = *leg.Team
	}
	if leg.PlayerName != nil {
		view.PlayerName = *leg.PlayerName
	}
	if leg.Side != nil {
		view.Side = *leg.Side
	}
	if leg.GameID != nil {
		view.GameID = *leg.GameID
	}
	if leg.Line != nil {
		view.Line = formatFloat(*leg.Line)
	}
	return view
}

// legFromForm reads the leg form or writes a 422 and returns false.
func (h *slipHandlers) legFromForm(w http.ResponseWriter, r *http.Request, slipID int64) (db.Leg, bool) {
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return db.Leg{}, false
	}
	return h.legFromValues(r.Context(), w, slipID, r.PostForm.Get)
}

// legsFromBatchForm reads indexed legs[i][field] form entries or writes a 422
// and returns false.
func (h *slipHandlers) legsFromBatchForm(
	w http.ResponseWriter,
	r *http.Request,
	slipID int64,
) ([]db.Leg, bool) {
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return nil, false
	}
	indices := parseBatchLegIndices(r.PostForm)
	if len(indices) == 0 {
		h.writeFormError(w, "Add a selection.")
		return nil, false
	}
	legs := make([]db.Leg, 0, len(indices))
	for _, idx := range indices {
		prefix := fmt.Sprintf("legs[%d][", idx)
		leg, ok := h.legFromValues(r.Context(), w, slipID, func(field string) string {
			return r.PostForm.Get(prefix + field + "]")
		})
		if !ok {
			return nil, false
		}
		legs = append(legs, leg)
	}
	return legs, true
}

func parseBatchLegIndices(values url.Values) []int {
	seen := make(map[int]struct{})
	for key := range values {
		if !strings.HasPrefix(key, "legs[") {
			continue
		}
		rest := key[len("legs["):]
		closeIdx := strings.IndexByte(rest, ']')
		if closeIdx <= 0 {
			continue
		}
		fieldPart := rest[closeIdx+1:]
		if !strings.HasPrefix(fieldPart, "[") || !strings.HasSuffix(fieldPart, "]") {
			continue
		}
		idx, err := strconv.Atoi(rest[:closeIdx])
		if err != nil || idx < 0 {
			continue
		}
		seen[idx] = struct{}{}
	}
	indices := make([]int, 0, len(seen))
	for idx := range seen {
		indices = append(indices, idx)
	}
	slices.Sort(indices)
	return indices
}

func (h *slipHandlers) legFromValues(
	ctx context.Context,
	w http.ResponseWriter,
	slipID int64,
	get func(string) string,
) (db.Leg, bool) {
	market := strings.ToUpper(strings.TrimSpace(get("market_type")))
	if market == "" {
		market = "OTHER"
	}
	odds := 0
	if raw := strings.TrimSpace(get("odds")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			h.writeFormError(w, "Odds need to be a number.")
			return db.Leg{}, false
		}
		odds = parsed
	}
	line, ok := optionalFloat(w, get("line"))
	if !ok {
		return db.Leg{}, false
	}
	isAlt := parseBoolFormValue(get("is_alt"))
	if market == "ANYTIME_TD" {
		switch strings.TrimSpace(get("td_tier")) {
		case "1":
			line = nil
			isAlt = false
		case "1.5":
			v := 1.5
			line = &v
			isAlt = true
		case "2.5":
			v := 2.5
			line = &v
			isAlt = true
		}
	}

	selection := strings.TrimSpace(get("selection"))
	if selection == "" {
		selection = db.BuildLegSelection(
			market,
			get("team"),
			get("player_name"),
			get("side"),
			line,
		)
	}
	if selection == "" {
		h.writeFormError(w, "Add a selection.")
		return db.Leg{}, false
	}

	leg := db.Leg{
		SlipID:     slipID,
		MarketType: market,
		Selection:  selection,
		Odds:       odds,
		Team:       db.OptionalString(get("team")),
		PlayerName: db.OptionalString(get("player_name")),
		PlayerID:   db.OptionalString(get("player_id")),
		Side:       db.OptionalString(strings.ToUpper(strings.TrimSpace(get("side")))),
		Line:       line,
		IsAlt:      isAlt,
		GameID:     db.OptionalString(get("game_id")),
	}
	if market == "ANYTIME_TD" && leg.Side == nil {
		side := "YES"
		leg.Side = &side
	}

	hasPlayer := leg.PlayerName != nil && *leg.PlayerName != ""
	hasGame := leg.GameID != nil && *leg.GameID != ""
	if (isPlayerMarket(market) || hasPlayer) && hasGame && hasPlayer && h.deps.Store != nil {
		if game, err := h.deps.Store.GameByID(ctx, *leg.GameID); err == nil {
			athleteID, team, err := h.deps.Store.ResolvePlayerMatch(
				ctx,
				*leg.PlayerName,
				game.HomeTeam,
				game.AwayTeam,
			)
			if err == nil {
				if athleteID != "" && (leg.PlayerID == nil || *leg.PlayerID == "") {
					leg.PlayerID = &athleteID
				}
				if team != "" && (leg.Team == nil || *leg.Team == "") {
					leg.Team = &team
				}
			}
		}
	}
	return leg, true
}

// isPlayerMarket reports whether a market type targets an athlete rather than a game or team.
func isPlayerMarket(market string) bool {
	return db.IsPlayerMarket(market)
}
