package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

// baseHandlers holds shared dependencies and HTTP/rendering/lookup helpers
// embedded by domain handler structs.
type baseHandlers struct {
	deps Dependencies
}

// recordService returns the configured record service, or constructs one on
// demand when tests pass a Store without a prebuilt Record service.
func (h *baseHandlers) recordService() *record.Service {
	if h.deps.Record != nil {
		return h.deps.Record
	}
	if h.deps.Store == nil {
		return nil
	}
	return record.New(h.deps.Store, h.deps.ReplayCache, h.deps.Logger)
}

func (h *baseHandlers) latestRecapLink(ctx context.Context, groupID int64) (*RecapLinkView, error) {
	if h.deps.Store == nil {
		return nil, nil
	}
	settled, err := h.deps.Store.SettledWeeksForGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if len(settled) == 0 {
		return nil, nil
	}
	latest := settled[0]
	return &RecapLinkView{
		Label: weekLabel(latest) + " Recap",
		Href:  fmt.Sprintf("/recap?week=%d", latest.ID),
	}, nil
}

func (h *baseHandlers) slipMemberCounts(
	ctx context.Context,
	slipIDs []int64,
) (map[int64]int, error) {
	counts := make(map[int64]int, len(slipIDs))
	for _, slipID := range slipIDs {
		dbStart := time.Now()
		members, err := h.deps.Store.SlipMembers(ctx, slipID)
		if err != nil {
			return nil, err
		}
		AddDBTiming(ctx, time.Since(dbStart))
		counts[slipID] = len(members)
	}
	return counts, nil
}

// setGroup makes groupID the browser's active group. A nil seam leaves the
// shell's small constructor without a cookie.
func (h *baseHandlers) setGroup(w http.ResponseWriter, groupID int64) {
	if h.deps.SetGroup != nil {
		h.deps.SetGroup(w, groupID)
	}
}

// maxFormBytes caps a submitted slip form.
const maxFormBytes = 16 << 10

// ruleErrors are the refusals a person can fix, so they answer 422 with the
// service's short message. Anything else is a 500.
var ruleErrors = []error{
	slips.ErrNotMember,
	slips.ErrNotOwner,
	slips.ErrLegLimit,
	slips.ErrLegsPerMemberTooLow,
	slips.ErrKickoffLocked,
	slips.ErrGameOutsideScope,
	slips.ErrLegsNotReady,
	slips.ErrSlipNotOpen,
	slips.ErrNotLocked,
	slips.ErrMemberHasLegs,
	slips.ErrScopeDropsLegs,
	slips.ErrDeleteConfirmMismatch,
	slips.ErrSlipGraded,
	slips.ErrOwnVote,
	slips.ErrVotesClosed,
	slips.ErrVoteInvalid,
	slips.ErrConvictionInvalid,
	slips.ErrEstimateInvalid,
	slips.ErrEstimateUnavailable,
	slips.ErrReasonTagInvalid,
	slips.ErrReasonTagsTooMany,
	slips.ErrRiskTagInvalid,
	slips.ErrReasoningTakeTooLong,
	slips.ErrWagerStakeInvalid,
	slips.ErrWagerPriceMissing,
	slips.ErrWagerOddsInvalid,
	slips.ErrWagerBoostInvalid,
	slips.ErrWagerProtectionFeeInvalid,
	slips.ErrWagerBookTooLong,
	db.ErrSlipNameRequired,
	db.ErrSlipNameTaken,
	db.ErrScheduleNameRequired,
	db.ErrScheduleNameTaken,
	db.ErrSlateScopeInvalid,
	db.ErrLegsPerMemberRange,
	db.ErrSlipMembersRequired,
	db.ErrSlipGamesRequired,
	db.ErrGameNotFound,
	db.ErrLegResultInvalid,
	db.ErrSlipModeInvalid,
	db.ErrChanceRuleInvalid,
	db.ErrChanceBoundsInvalid,
	ErrVersusNeedsGroup,
	slips.ErrVersusLocked,
	slips.ErrVersusOnly,
	slips.ErrVersusNotReady,
	slips.ErrVersusNoVotes,
	slips.ErrVersusNoManualLock,
	slips.ErrVersusPricedPickRequired,
	slips.ErrChanceOutOfRange,
	slips.ErrTicketChanceOutOfRange,
	slips.ErrDraftNotCommitted,
	slips.ErrDraftEmpty,
	slips.ErrNotDraft,
}

// notifySlipsOpened tells members about slips this request just created.
func (h *baseHandlers) notifySlipsOpened(ctx context.Context, actorID int64, opened []db.Slip) {
	if h.deps.Slips == nil || len(opened) == 0 {
		return
	}
	h.deps.Slips.NotifySlipsOpened(ctx, actorID, opened)
}

// syncReminders schedules a task for a slip this request just created. A
// failure is logged and dropped: the next refresh pass retries it, and the
// person's page load must not wait on a scheduler error.
func (h *baseHandlers) syncReminders(ctx context.Context) {
	if h.deps.Reminders == nil {
		return
	}
	if err := h.deps.Reminders.SyncNow(ctx); err != nil {
		h.deps.Logger.Warn().Err(err).Msg("reminders: sync after slip create")
	}
}

// legMediaIndex holds preloaded player portraits, team logos, and week games
// for rendering LegView badges without per-leg queries.
type legMediaIndex struct {
	players    map[string]db.RosterPlayer
	teamLogos  map[string]string
	teamColors map[string]string
	games      map[string]db.Game
}

func (h *baseHandlers) legMedia(ctx context.Context, legs []db.Leg, weekGames []db.Game) (legMediaIndex, error) {
	idx := legMediaIndex{
		teamLogos:  make(map[string]string, len(weekGames)*2),
		teamColors: make(map[string]string, len(weekGames)*2),
		games:      make(map[string]db.Game, len(weekGames)),
	}
	for _, g := range weekGames {
		idx.games[g.ID] = g
		if logo := db.StringValue(g.AwayLogo); logo != "" {
			idx.teamLogos[g.AwayTeam] = logo
		}
		if logo := db.StringValue(g.HomeLogo); logo != "" {
			idx.teamLogos[g.HomeTeam] = logo
		}
		if color := db.StringValue(g.AwayColor); color != "" {
			idx.teamColors[g.AwayTeam] = color
		}
		if color := db.StringValue(g.HomeColor); color != "" {
			idx.teamColors[g.HomeTeam] = color
		}
	}

	seenPlayers := make(map[string]struct{})
	var playerIDs []string
	for _, leg := range legs {
		if leg.PlayerID == nil || *leg.PlayerID == "" {
			continue
		}
		if _, ok := seenPlayers[*leg.PlayerID]; ok {
			continue
		}
		seenPlayers[*leg.PlayerID] = struct{}{}
		playerIDs = append(playerIDs, *leg.PlayerID)
	}
	if len(playerIDs) > 0 {
		players, err := h.deps.Store.RosterPlayersByIDs(ctx, playerIDs)
		if err != nil {
			return legMediaIndex{}, err
		}
		idx.players = players
	}

	needsGlobalLogos := false
	for _, leg := range legs {
		if team := db.StringValue(leg.Team); team != "" && idx.teamLogos[team] == "" {
			needsGlobalLogos = true
			break
		}
		if leg.PlayerID != nil && *leg.PlayerID != "" {
			if p, ok := idx.players[*leg.PlayerID]; ok && p.Team != "" && idx.teamLogos[p.Team] == "" {
				needsGlobalLogos = true
				break
			}
		}
	}
	if needsGlobalLogos {
		globalLogos, err := h.deps.Store.TeamLogos(ctx)
		if err != nil {
			return legMediaIndex{}, err
		}
		for team, logo := range globalLogos {
			if idx.teamLogos[team] == "" {
				idx.teamLogos[team] = logo
			}
		}
	}
	if len(idx.teamColors) == 0 {
		globalColors, err := h.deps.Store.TeamColors(ctx)
		if err != nil {
			return legMediaIndex{}, err
		}
		idx.teamColors = globalColors
	}
	return idx, nil
}

// loadSlip parses the path id, then resolves the slip's group. A slip in
// another of the viewer's groups makes that group active; a slip outside every
// group they belong to answers 404, the same as a missing slip.
func (h *baseHandlers) loadSlip(
	w http.ResponseWriter,
	r *http.Request,
	rawID string,
) (db.Slip, db.User, db.Group, bool) {
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	id, valid := parseID(rawID)
	if !valid {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}

	dbStart := time.Now()
	slip, err := h.deps.Store.SlipByID(r.Context(), id)
	if errors.Is(err, db.ErrSlipNotFound) {
		http.NotFound(w, r)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	if err != nil {
		h.serverError(w, err)
		return db.Slip{}, db.User{}, db.Group{}, false
	}
	if slip.GroupID != group.ID {
		member, err := h.deps.Store.IsMember(r.Context(), slip.GroupID, user.ID)
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		if !member {
			http.NotFound(w, r)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		group, err = h.deps.Store.GroupByID(r.Context(), slip.GroupID)
		if errors.Is(err, db.ErrGroupNotFound) {
			http.NotFound(w, r)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		h.setGroup(w, slip.GroupID)
	}
	if slip.Mode.IsVersus() && slip.Status == db.SlipOpen && h.deps.Slips != nil {
		if err := h.deps.Slips.AutoLockVersusIfDue(r.Context(), slip.ID); err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		refreshed, err := h.deps.Store.SlipByID(r.Context(), slip.ID)
		if err != nil {
			h.serverError(w, err)
			return db.Slip{}, db.User{}, db.Group{}, false
		}
		slip = refreshed
	}
	AddDBTiming(r.Context(), time.Since(dbStart))
	return slip, user, group, true
}

// loadLeg guards the leg's slip and visibility for the active group, then runs
// loadSlip so a leg in another of the viewer's groups switches to that group.
func (h *baseHandlers) loadLeg(w http.ResponseWriter, r *http.Request, rawID string) (db.Leg, db.User, bool) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return db.Leg{}, db.User{}, false
	}
	leg, ok, err := resolveVisibleLeg(r.Context(), h.deps, user, group, rawID, h.deps.now())
	if err != nil {
		h.serverError(w, err)
		return db.Leg{}, db.User{}, false
	}
	if !ok {
		http.NotFound(w, r)
		return db.Leg{}, db.User{}, false
	}
	_, user, _, ok = h.loadSlip(w, r, strconv.FormatInt(leg.SlipID, 10))
	if !ok {
		return db.Leg{}, db.User{}, false
	}
	return leg, user, true
}

// resolveVisibleLeg loads a leg by raw ID for a viewer-facing read outside the
// /legs routes. It applies the same group check as loadSlip and slips.LegVisible
// at now. A malformed, missing, other-group, or hidden leg returns ok=false.
func resolveVisibleLeg(
	ctx context.Context,
	deps Dependencies,
	user db.User,
	group db.Group,
	rawID string,
	now time.Time,
) (db.Leg, bool, error) {
	if deps.Store == nil {
		return db.Leg{}, false, nil
	}
	id, valid := parseID(rawID)
	if !valid {
		return db.Leg{}, false, nil
	}
	leg, err := deps.Store.LegByID(ctx, id)
	if errors.Is(err, db.ErrLegNotFound) {
		return db.Leg{}, false, nil
	}
	if err != nil {
		return db.Leg{}, false, err
	}
	slip, err := deps.Store.SlipByID(ctx, leg.SlipID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return db.Leg{}, false, nil
	}
	if err != nil {
		return db.Leg{}, false, err
	}
	if slip.GroupID != group.ID {
		member, err := deps.Store.IsMember(ctx, slip.GroupID, user.ID)
		if err != nil {
			return db.Leg{}, false, err
		}
		if !member {
			return db.Leg{}, false, nil
		}
	}
	canSee, err := slips.LegVisible(ctx, deps.Store, slip, leg, user.ID, now)
	if err != nil {
		return db.Leg{}, false, err
	}
	if !canSee {
		return db.Leg{}, false, nil
	}
	return leg, true, nil
}

// requireActor returns the signed-in person and active group.
func (h *baseHandlers) requireActor(w http.ResponseWriter, r *http.Request) (db.User, db.Group, bool) {
	if h.deps.Store == nil || h.deps.Slips == nil {
		http.NotFound(w, r)
		return db.User{}, db.Group{}, false
	}
	user, ok := h.user(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return db.User{}, db.Group{}, false
	}
	group, ok := h.group(r.Context())
	if !ok {
		http.NotFound(w, r)
		return db.User{}, db.Group{}, false
	}
	return user, group, true
}

// user returns the signed-in person.
func (h *baseHandlers) user(ctx context.Context) (db.User, bool) {
	if h.deps.UserFrom == nil {
		return db.User{}, false
	}
	return h.deps.UserFrom(ctx)
}

// group returns the active group.
func (h *baseHandlers) group(ctx context.Context) (db.Group, bool) {
	if h.deps.GroupFrom == nil {
		return db.Group{}, false
	}
	return h.deps.GroupFrom(ctx)
}

// page builds the shell's data for a This week screen.
func (h *baseHandlers) page(r *http.Request, title string) Page {
	return h.pageWithTab(r, title, TabWeek)
}

// pageWithTab builds the shell's data for a page with an explicit tab. An empty
// tab leaves the bottom bar off.
func (h *baseHandlers) pageWithTab(r *http.Request, title string, tab Tab) Page {
	return h.deps.buildPage(r, title, tab)
}

// pageForGroup marks groupID as the active group in the top bar. Opening a
// slip or week from another of the viewer's groups switches the group, so the
// shell must show the one the page acts in.
func (h *baseHandlers) pageForGroup(r *http.Request, title string, groupID int64) Page {
	page := h.page(r, title)
	for i := range page.Groups {
		page.Groups[i].Current = page.Groups[i].ID == groupID
	}
	return page
}

// renderPage writes a full page.
func (h *baseHandlers) renderPage(w http.ResponseWriter, name string, data any) {
	h.renderPageCtx(context.Background(), w, name, data)
}

// renderPageCtx writes a full page and records render phase timing on ctx.
func (h *baseHandlers) renderPageCtx(ctx context.Context, w http.ResponseWriter, name string, data any) {
	start := time.Now()
	html, err := h.deps.Renderer.Render(name, data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("page", name).Msg("render page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(html)
}

// renderPartial writes one HTMX fragment.
func (h *baseHandlers) renderPartial(w http.ResponseWriter, name string, data any) {
	h.renderPartialCtx(context.Background(), w, name, data)
}

// renderPartialCtx writes one HTMX fragment and records render phase timing on ctx.
func (h *baseHandlers) renderPartialCtx(ctx context.Context, w http.ResponseWriter, name string, data any) {
	h.renderPartialStatus(ctx, w, http.StatusOK, name, data)
}

// renderPartialStatus writes one HTMX fragment with an explicit HTTP status
// code and records render phase timing on ctx.
func (h *baseHandlers) renderPartialStatus(
	ctx context.Context,
	w http.ResponseWriter,
	status int,
	name string,
	data any,
) {
	start := time.Now()
	html, err := h.deps.Renderer.RenderPartial(name, data)
	AddRenderTiming(ctx, time.Since(start))
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("partial", name).Msg("render partial")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(html)
}

// respondError maps a service refusal to 422 and a missing row to 404.
func (h *baseHandlers) respondError(w http.ResponseWriter, err error) {
	if message, ok := fixableMessage(err); ok {
		http.Error(w, message, http.StatusUnprocessableEntity)
		return
	}
	switch {
	case errors.Is(err, db.ErrSlipNotFound),
		errors.Is(err, db.ErrLegNotFound),
		errors.Is(err, db.ErrSlipMemberNotFound),
		errors.Is(err, db.ErrUserNotFound),
		errors.Is(err, db.ErrScheduleNotFound):
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	default:
		h.serverError(w, err)
	}
}

// fixableMessage returns the short message a 422 shows.
func fixableMessage(err error) (string, bool) {
	for _, target := range ruleErrors {
		if errors.Is(err, target) {
			return target.Error(), true
		}
	}
	return "", false
}

// serverError logs err and answers 500.
func (h *baseHandlers) serverError(w http.ResponseWriter, err error) {
	h.deps.Logger.Error().Err(err).Msg("slip request")
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// writeFormError answers 422 with a message.
func (h *baseHandlers) writeFormError(w http.ResponseWriter, message string) {
	http.Error(w, message, http.StatusUnprocessableEntity)
}

// redirect sends the browser to target, or HTMX if the request came from it.
func (h *baseHandlers) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if strings.EqualFold(r.Header.Get("Hx-Request"), "true") {
		w.Header().Set("Hx-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}
	//nolint:gosec // target is an internal app path built by our handlers.
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// readForm parses a small submitted form.
func readForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	return r.ParseForm()
}

// parseID reads a positive integer.
func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// optionalFloat parses a blank-able line.
func optionalFloat(w http.ResponseWriter, raw string) (*float64, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, true
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		http.Error(w, "Line needs to be a number.", http.StatusUnprocessableEntity)
		return nil, false
	}
	return &parsed, true
}

func parseBoolFormValue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// parseActive reads a toggle form value. An empty value flips current.
func parseActive(raw string, current bool) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return !current, true
	case "1", "true", "on", "yes":
		return true, true
	case "0", "false", "off", "no":
		return false, true
	default:
		return false, false
	}
}

// weekIDFromForm reads the create form's week.
func weekIDFromForm(r *http.Request) int64 {
	id, _ := parseID(r.PostForm.Get("week_id"))
	return id
}

// weekLabel is the display name and default slip name for a week.
func weekLabel(week db.Week) string {
	return fmt.Sprintf("Week %d", week.WeekNum)
}

// weekOptionLabel tells weeks from different seasons apart in the create form.
func weekOptionLabel(week db.Week) string {
	if week.SeasonType == 3 {
		return fmt.Sprintf("%d Postseason %s", week.Season, weekLabel(week))
	}
	return fmt.Sprintf("%d %s", week.Season, weekLabel(week))
}
