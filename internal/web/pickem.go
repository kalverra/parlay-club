package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
)

// pickEmHandlers serves the weekly straight-up Pick-Em slate and one-tap pick
// mutations. It reads cached games and odds only and never kicks metered syncs.
type pickEmHandlers struct {
	deps Dependencies
}

// Routes mounts the Pick-Em page and HTMX pick mutation endpoints.
func (h *pickEmHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /pickem", h.index)
	mux.HandleFunc("PUT /pickem/picks", h.putPick)
	mux.HandleFunc("DELETE /pickem/picks/{gameID}", h.deletePick)
	mux.HandleFunc("POST /pickem/to-slip", h.toSlip)
}

const (
	pickEmToSlipMinLegs = 1
	pickEmToSlipMaxLegs = 5
	pickEmDefaultMLOdds = -110
)

// PickEmPage is the view model for GET /pickem.
type PickEmPage struct {
	Page
	HasGroup  bool
	GroupName string
	HasWeek   bool
	WeekID    int64
	Weeks     []PickEmWeekOption
	Progress  PickEmProgressView
	ToSlip    PickEmToSlipView
	Cards     []PickEmCardView
}

// PickEmToSlipView backs the opt-in "Build parlay slip" button and dialog.
type PickEmToSlipView struct {
	WeekID int64
	Picks  []PickEmToSlipOption
	OOB    bool
}

// PickEmToSlipOption is one upcoming unlocked Pick-Em pick selectable for a slip.
type PickEmToSlipOption struct {
	GameID      string
	AwayTeam    string
	HomeTeam    string
	PickedTeam  string
	PriceChance PriceChanceView
	Checked     bool
}

// PickEmWeekOption is one week chip in the Pick-Em week switcher.
type PickEmWeekOption struct {
	ID      int64
	Label   string
	Current bool
}

// PickEmProgressView summarizes how many games the viewer has picked this week.
type PickEmProgressView struct {
	WeekID         int64
	PickedCount    int
	TotalGames     int
	RemainingCount int
	Percent        int
	Summary        string
	OOB            bool
}

// PickEmCardView is one game matchup card on the Pick-Em slate.
type PickEmCardView struct {
	GameID          string
	WeekID          int64
	AwayTeam        string
	HomeTeam        string
	AwayLogo        string
	HomeLogo        string
	AwayScore       *int
	HomeScore       *int
	HasScore        bool
	Status          string
	StatusLabel     string
	KickoffISO      string
	KickoffLabel    string
	Weather         string
	SpreadText      string
	TotalText       string
	AwayML          PriceChanceView
	HomeML          PriceChanceView
	HasAwayML       bool
	HasHomeML       bool
	HasLines        bool
	Locked          bool
	SelectedTeam    string
	SelectedAway    bool
	SelectedHome    bool
	Result          string
	ResultClass     string
	TotalPicked     int
	PickedCountText string
	ShowGroupPicks  bool
	AwayPickers     []string
	HomePickers     []string
	Progress        *PickEmProgressView
	ToSlip          *PickEmToSlipView
}

type pickEmGameLines struct {
	spreadText string
	totalText  string
	awayML     PriceChanceView
	homeML     PriceChanceView
	hasAwayML  bool
	hasHomeML  bool
	hasLines   bool
}

func (h *pickEmHandlers) index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := h.pageWithTab(r, "Pick-Em", TabWeek)
	data := PickEmPage{Page: page}

	if h.deps.Store == nil {
		h.renderPickEmPage(ctx, w, data)
		return
	}

	user, ok := h.user(ctx)
	if !ok {
		http.Error(w, "Sign in to view Pick-Em.", http.StatusUnauthorized)
		return
	}

	group, ok := h.group(ctx)
	if !ok {
		h.renderPickEmPage(ctx, w, data)
		return
	}

	dbStart := time.Now()
	members, err := h.deps.Store.GroupMembers(ctx, group.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !isUserInMembers(members, user.ID) {
		http.Error(w, "You aren't a member of that group.", http.StatusForbidden)
		return
	}

	data.HasGroup = true
	data.GroupName = group.Name
	data.Back = backLink(groupWeekHref(group.ID))

	now := h.deps.now()
	week, found, err := h.resolveWeek(ctx, r.URL.Query().Get("week"), now)
	if err != nil {
		if errors.Is(err, db.ErrWeekNotFound) {
			http.NotFound(w, r)
			return
		}
		h.serverError(w, err)
		return
	}
	if !found {
		h.renderPickEmPage(ctx, w, data)
		return
	}

	data.HasWeek = true
	data.WeekID = week.ID
	data.WeekLabel = weekLabel(week)

	dbStart = time.Now()
	allWeeks, err := h.deps.Store.Weeks(ctx)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	data.Weeks = buildPickEmWeekOptions(allWeeks, week.ID)

	dbStart = time.Now()
	games, err := h.deps.Store.GamesForWeek(ctx, week.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	sortPickEmGames(games)

	dbStart = time.Now()
	odds, err := h.deps.Store.OddsForWeek(ctx, week.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	dbStart = time.Now()
	picks, err := h.deps.Store.PickEmPicksForGroupWeek(ctx, group.ID, week.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	homeBook := userHomeBook(user)
	linesByGame := buildPickEmLines(games, odds, homeBook)
	memberNames := buildMemberNames(members)
	picksByGame := groupPickEmPicksByGame(picks)

	data.Cards = make([]PickEmCardView, 0, len(games))
	for _, game := range games {
		card := buildPickEmCard(game, linesByGame[game.ID], picksByGame[game.ID], memberNames, user.ID, now)
		data.Cards = append(data.Cards, card)
	}
	data.Progress = buildPickEmProgress(week.ID, len(games), countUserPickEmPicks(picks, user.ID), false)
	data.ToSlip = buildPickEmToSlipView(week.ID, games, picks, odds, user.ID, homeBook, now, false)

	h.renderPickEmPage(ctx, w, data)
}

func (h *pickEmHandlers) putPick(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		http.Error(w, "Pick-Em isn't available.", http.StatusServiceUnavailable)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Couldn't read that pick.", http.StatusBadRequest)
		return
	}

	user, group, members, ok := h.requirePickEmActor(w, r)
	if !ok {
		return
	}

	gameID := strings.TrimSpace(r.FormValue("game_id"))
	team := strings.ToUpper(strings.TrimSpace(r.FormValue("team")))
	if gameID == "" || team == "" {
		http.Error(w, "Pick a game and a team.", http.StatusUnprocessableEntity)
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

	away := strings.ToUpper(strings.TrimSpace(game.AwayTeam))
	home := strings.ToUpper(strings.TrimSpace(game.HomeTeam))
	if team != away && team != home {
		http.Error(w, "That team isn't playing in this game.", http.StatusUnprocessableEntity)
		return
	}

	now := h.deps.now()
	if !pickem.CanEdit(game, now) {
		http.Error(w, pickem.ErrPickLocked.Error(), http.StatusConflict)
		return
	}

	canonicalTeam := game.HomeTeam
	if team == away {
		canonicalTeam = game.AwayTeam
	}
	if _, err := h.deps.Store.UpsertPickEmPick(
		r.Context(),
		group.ID,
		game.WeekID,
		game.ID,
		user.ID,
		canonicalTeam,
		now,
	); err != nil {
		h.serverError(w, err)
		return
	}

	h.respondAfterMutation(w, r, group.ID, game, user, members, now)
}

func (h *pickEmHandlers) deletePick(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		http.Error(w, "Pick-Em isn't available.", http.StatusServiceUnavailable)
		return
	}

	user, group, members, ok := h.requirePickEmActor(w, r)
	if !ok {
		return
	}

	gameID := strings.TrimSpace(r.PathValue("gameID"))
	if gameID == "" {
		http.NotFound(w, r)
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

	now := h.deps.now()
	if !pickem.CanEdit(game, now) {
		http.Error(w, pickem.ErrPickLocked.Error(), http.StatusConflict)
		return
	}

	if _, err := h.deps.Store.DeletePickEmPick(r.Context(), group.ID, game.ID, user.ID); err != nil {
		h.serverError(w, err)
		return
	}

	h.respondAfterMutation(w, r, group.ID, game, user, members, now)
}

func (h *pickEmHandlers) toSlip(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil || h.deps.Slips == nil {
		http.Error(w, "Pick-Em isn't available.", http.StatusServiceUnavailable)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Couldn't read that request.", http.StatusBadRequest)
		return
	}

	user, group, _, ok := h.requirePickEmActor(w, r)
	if !ok {
		return
	}

	weekID, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("week_id")), 10, 64)
	if err != nil || weekID <= 0 {
		http.Error(w, "Pick a valid week.", http.StatusUnprocessableEntity)
		return
	}
	week, err := h.deps.Store.WeekByID(r.Context(), weekID)
	if errors.Is(err, db.ErrWeekNotFound) {
		http.Error(w, "That week wasn't found.", http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	rawGameIDs := r.PostForm["game_id"]
	if len(rawGameIDs) == 0 {
		rawGameIDs = r.PostForm["game_id[]"]
	}
	selectedIDs := dedupeTrimmedIDs(rawGameIDs)
	if len(selectedIDs) < pickEmToSlipMinLegs || len(selectedIDs) > pickEmToSlipMaxLegs {
		http.Error(
			w,
			fmt.Sprintf("Pick between %d and %d upcoming games.", pickEmToSlipMinLegs, pickEmToSlipMaxLegs),
			http.StatusUnprocessableEntity,
		)
		return
	}

	games, err := h.deps.Store.GamesForWeek(r.Context(), week.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	gameByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gameByID[g.ID] = g
	}

	picks, err := h.deps.Store.PickEmPicksForGroupWeek(r.Context(), group.ID, week.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	myPickByGame := make(map[string]db.PickEmPick)
	for _, p := range picks {
		if p.UserID == user.ID {
			myPickByGame[p.GameID] = p
		}
	}

	now := h.deps.now()
	chosenPicks := make([]db.PickEmPick, 0, len(selectedIDs))
	for _, gameID := range selectedIDs {
		game, exists := gameByID[gameID]
		if !exists {
			http.Error(w, "Every selected game must be on this week's slate.", http.StatusUnprocessableEntity)
			return
		}
		if !pickem.CanEdit(game, now) {
			http.Error(w, "One of those games has already kicked off.", http.StatusUnprocessableEntity)
			return
		}
		pick, hasPick := myPickByGame[gameID]
		if !hasPick {
			http.Error(w, "Make a Pick-Em pick for every selected game first.", http.StatusUnprocessableEntity)
			return
		}
		chosenPicks = append(chosenPicks, pick)
	}

	odds, err := h.deps.Store.OddsForWeek(r.Context(), week.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	homeBook := userHomeBook(user)

	existingSlips, err := h.deps.Store.SlipsForWeek(r.Context(), group.ID, week.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	slipName := nextSlipName(existingSlips, weekLabel(week)+" Pick-Em")

	created, err := h.deps.Store.CreateSlipWithGames(
		r.Context(),
		group.ID,
		week.ID,
		nil,
		slipName,
		db.SlateScopeCustom,
		len(selectedIDs),
		[]int64{user.ID},
		selectedIDs,
	)
	if err != nil {
		h.serverError(w, err)
		return
	}

	legs := make([]db.Leg, 0, len(chosenPicks))
	for _, pick := range chosenPicks {
		gameID := pick.GameID
		team := pick.PickedTeam
		side := "TEAM"
		price := pickEmMLPrice(gameID, team, homeBook, odds)
		legs = append(legs, db.Leg{
			SlipID:     created.ID,
			UserID:     user.ID,
			GameID:     &gameID,
			MarketType: "ML",
			Selection:  team + " ML",
			Team:       &team,
			Side:       &side,
			Odds:       price,
			Result:     parlay.Pending,
		})
	}
	if _, err := h.deps.Slips.AddLegs(r.Context(), user.ID, created.ID, legs); err != nil {
		h.serverError(w, err)
		return
	}
	h.deps.Slips.NotifySlipsOpened(r.Context(), user.ID, []db.Slip{created})

	if h.deps.Reminders != nil {
		if err := h.deps.Reminders.SyncNow(r.Context()); err != nil {
			h.deps.Logger.Warn().Err(err).Msg("reminders: sync after pick-em slip create")
		}
	}

	target := fmt.Sprintf("/slips/%d", created.ID)
	if isHTMX(r) {
		w.Header().Set("Hx-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}

	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *pickEmHandlers) requirePickEmActor(
	w http.ResponseWriter,
	r *http.Request,
) (db.User, db.Group, []db.User, bool) {
	user, ok := h.user(r.Context())
	if !ok {
		http.Error(w, "Sign in to make Pick-Em picks.", http.StatusUnauthorized)
		return db.User{}, db.Group{}, nil, false
	}
	group, ok := h.group(r.Context())
	if !ok {
		http.Error(w, "Join or select a group first.", http.StatusForbidden)
		return db.User{}, db.Group{}, nil, false
	}
	members, err := h.deps.Store.GroupMembers(r.Context(), group.ID)
	if err != nil {
		h.serverError(w, err)
		return db.User{}, db.Group{}, nil, false
	}
	if !isUserInMembers(members, user.ID) {
		http.Error(w, "You aren't a member of that group.", http.StatusForbidden)
		return db.User{}, db.Group{}, nil, false
	}
	return user, group, members, true
}

func (h *pickEmHandlers) respondAfterMutation(
	w http.ResponseWriter,
	r *http.Request,
	groupID int64,
	game db.Game,
	user db.User,
	members []db.User,
	now time.Time,
) {
	if !isHTMX(r) {
		http.Redirect(w, r, fmt.Sprintf("/pickem?week=%d", game.WeekID), http.StatusSeeOther)
		return
	}

	games, err := h.deps.Store.GamesForWeek(r.Context(), game.WeekID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	odds, err := h.deps.Store.OddsForWeek(r.Context(), game.WeekID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	picks, err := h.deps.Store.PickEmPicksForGroupWeek(r.Context(), groupID, game.WeekID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	sortPickEmGames(games)
	homeBook := userHomeBook(user)
	linesByGame := buildPickEmLines(games, odds, homeBook)
	picksByGame := groupPickEmPicksByGame(picks)
	card := buildPickEmCard(game, linesByGame[game.ID], picksByGame[game.ID], buildMemberNames(members), user.ID, now)
	progress := buildPickEmProgress(game.WeekID, len(games), countUserPickEmPicks(picks, user.ID), true)
	toSlip := buildPickEmToSlipView(game.WeekID, games, picks, odds, user.ID, homeBook, now, true)
	card.Progress = &progress
	card.ToSlip = &toSlip

	h.renderPartialCtx(r.Context(), w, "pickem-card-swap", card)
}

func (h *pickEmHandlers) resolveWeek(ctx context.Context, rawWeek string, now time.Time) (db.Week, bool, error) {
	rawWeek = strings.TrimSpace(rawWeek)
	if rawWeek != "" {
		weekID, err := strconv.ParseInt(rawWeek, 10, 64)
		if err != nil || weekID <= 0 {
			return db.Week{}, false, db.ErrWeekNotFound
		}
		dbStart := time.Now()
		week, err := h.deps.Store.WeekByID(ctx, weekID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return db.Week{}, false, err
		}
		return week, true, nil
	}

	dbStart := time.Now()
	upcoming, err := h.deps.Store.UpcomingWeeks(ctx, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return db.Week{}, false, err
	}
	if len(upcoming) > 0 {
		return upcoming[0], true, nil
	}

	dbStart = time.Now()
	latest, err := h.deps.Store.LatestWeek(ctx)
	AddDBTiming(ctx, time.Since(dbStart))
	if errors.Is(err, db.ErrWeekNotFound) {
		return db.Week{}, false, nil
	}
	if err != nil {
		return db.Week{}, false, err
	}
	return latest, true, nil
}

func buildPickEmWeekOptions(weeks []db.Week, activeID int64) []PickEmWeekOption {
	// Store.Weeks returns newest first; show ascending so the week switcher reads chronologically.
	ordered := slices.Clone(weeks)
	slices.Reverse(ordered)
	out := make([]PickEmWeekOption, 0, len(ordered))
	for _, w := range ordered {
		out = append(out, PickEmWeekOption{
			ID:      w.ID,
			Label:   weekLabel(w),
			Current: w.ID == activeID,
		})
	}
	return out
}

func sortPickEmGames(games []db.Game) {
	sort.SliceStable(games, func(i, j int) bool {
		if !games[i].Kickoff.Equal(games[j].Kickoff) {
			return games[i].Kickoff.Before(games[j].Kickoff)
		}
		if games[i].AwayTeam != games[j].AwayTeam {
			return games[i].AwayTeam < games[j].AwayTeam
		}
		return games[i].ID < games[j].ID
	})
}

func buildPickEmLines(games []db.Game, odds []db.Odds, homeBook string) map[string]pickEmGameLines {
	out := make(map[string]pickEmGameLines, len(games))
	if len(games) == 0 || len(odds) == 0 {
		return out
	}

	// Zero time includes live and final games so cached lines stay visible after kickoff.
	rows := board.BuildDualBook(games, odds, nil, homeBook, nil, time.Time{})
	if len(rows) == 0 {
		return out
	}

	byGame := make(map[string]db.Game, len(games))
	for _, g := range games {
		byGame[g.ID] = g
	}

	type rawLine struct {
		awaySpread string
		homeSpread string
		total      string
		awayML     PriceChanceView
		homeML     PriceChanceView
		hasAwayML  bool
		hasHomeML  bool
	}
	resolver := analyzer.NewFairProbResolver(odds)
	rawByGame := make(map[string]*rawLine, len(games))
	for _, row := range rows {
		game, ok := byGame[row.GameID]
		if !ok {
			continue
		}
		raw, ok := rawByGame[row.GameID]
		if !ok {
			raw = &rawLine{}
			rawByGame[row.GameID] = raw
		}
		switch row.Market {
		case "SPREAD":
			if row.Line == nil {
				continue
			}
			text := formatSignedSpread(*row.Line)
			switch row.Team {
			case game.AwayTeam:
				raw.awaySpread = text
			case game.HomeTeam:
				raw.homeSpread = text
			}
		case "TOTAL":
			if row.Line == nil {
				continue
			}
			raw.total = strconv.FormatFloat(*row.Line, 'f', -1, 64)
		case "ML":
			if row.Odds == 0 {
				continue
			}
			priceChance := newPriceChanceView(
				row.Odds,
				pickEmHitChance(resolver, game.ID, row.Team, row.Odds),
			)
			priceChance.Class = "text-xs text-surface-ink-muted"
			switch row.Team {
			case game.AwayTeam:
				raw.awayML = priceChance
				raw.hasAwayML = true
			case game.HomeTeam:
				raw.homeML = priceChance
				raw.hasHomeML = true
			}
		}
	}

	for gameID, raw := range rawByGame {
		game := byGame[gameID]
		var lines pickEmGameLines
		switch {
		case raw.homeSpread != "":
			lines.spreadText = game.HomeTeam + " " + raw.homeSpread
		case raw.awaySpread != "":
			lines.spreadText = game.AwayTeam + " " + raw.awaySpread
		}
		if raw.total != "" {
			lines.totalText = "O/U " + raw.total
		}
		lines.awayML = raw.awayML
		lines.homeML = raw.homeML
		lines.hasAwayML = raw.hasAwayML
		lines.hasHomeML = raw.hasHomeML
		lines.hasLines = lines.spreadText != "" || lines.totalText != "" || lines.hasAwayML || lines.hasHomeML
		out[gameID] = lines
	}
	return out
}

func buildPickEmToSlipView(
	weekID int64,
	games []db.Game,
	picks []db.PickEmPick,
	odds []db.Odds,
	viewerID int64,
	homeBook string,
	now time.Time,
	oob bool,
) PickEmToSlipView {
	myPickByGame := make(map[string]db.PickEmPick)
	for _, p := range picks {
		if p.UserID == viewerID {
			myPickByGame[p.GameID] = p
		}
	}

	resolver := analyzer.NewFairProbResolver(odds)
	options := make([]PickEmToSlipOption, 0, len(myPickByGame))
	for _, game := range games {
		pick, ok := myPickByGame[game.ID]
		if !ok || !pickem.CanEdit(game, now) {
			continue
		}
		price := pickEmMLPrice(game.ID, pick.PickedTeam, homeBook, odds)
		chance := pickEmHitChance(resolver, game.ID, pick.PickedTeam, price)
		priceChance := newPriceChanceView(price, chance)
		priceChance.Class = "text-xs text-surface-ink-muted"
		options = append(options, PickEmToSlipOption{
			GameID:      game.ID,
			AwayTeam:    game.AwayTeam,
			HomeTeam:    game.HomeTeam,
			PickedTeam:  pick.PickedTeam,
			PriceChance: priceChance,
			Checked:     len(options) < pickEmToSlipMaxLegs,
		})
	}
	return PickEmToSlipView{
		WeekID: weekID,
		Picks:  options,
		OOB:    oob,
	}
}

func pickEmHitChance(
	resolver *analyzer.FairProbResolver,
	gameID, team string,
	odds int,
) analyzer.HitChance {
	side := "TEAM"
	return resolver.HitChance(db.Leg{
		GameID:     &gameID,
		MarketType: "ML",
		Team:       &team,
		Side:       &side,
		Odds:       odds,
	})
}

func pickEmMLPrice(gameID, team, homeBook string, odds []db.Odds) int {
	var fanDuelPrice, draftKingsPrice, anyPrice int
	for _, row := range odds {
		if row.GameID != gameID || row.MarketType != "ML" || row.Price == 0 {
			continue
		}
		if !strings.EqualFold(row.Team, team) {
			continue
		}
		if homeBook != "" && strings.EqualFold(row.Book, homeBook) {
			return row.Price
		}
		switch {
		case strings.EqualFold(row.Book, "fanduel") && fanDuelPrice == 0:
			fanDuelPrice = row.Price
		case strings.EqualFold(row.Book, "draftkings") && draftKingsPrice == 0:
			draftKingsPrice = row.Price
		case anyPrice == 0:
			anyPrice = row.Price
		}
	}
	switch {
	case fanDuelPrice != 0:
		return fanDuelPrice
	case draftKingsPrice != 0:
		return draftKingsPrice
	case anyPrice != 0:
		return anyPrice
	default:
		return pickEmDefaultMLOdds
	}
}

func dedupeTrimmedIDs(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func formatSignedSpread(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if v > 0 {
		return "+" + s
	}
	return s
}

func buildPickEmCard(
	game db.Game,
	lines pickEmGameLines,
	gamePicks []db.PickEmPick,
	memberNames map[int64]string,
	viewerID int64,
	now time.Time,
) PickEmCardView {
	locked := !pickem.CanEdit(game, now)
	card := PickEmCardView{
		GameID:       game.ID,
		WeekID:       game.WeekID,
		AwayTeam:     game.AwayTeam,
		HomeTeam:     game.HomeTeam,
		AwayLogo:     db.StringValue(game.AwayLogo),
		HomeLogo:     db.StringValue(game.HomeLogo),
		AwayScore:    game.AwayScore,
		HomeScore:    game.HomeScore,
		HasScore:     game.AwayScore != nil && game.HomeScore != nil,
		Status:       string(game.Status),
		KickoffISO:   kickoffISO(game.Kickoff),
		KickoffLabel: kickoffFallback(game.Kickoff),
		Weather: gameWeatherSummary(board.GameCard{
			Indoor:      game.Indoor,
			TempF:       game.TempF,
			WindMPH:     game.WindMPH,
			WindGustMPH: game.WindGustMPH,
			PrecipIN:    game.PrecipIN,
		}),
		SpreadText:     lines.spreadText,
		TotalText:      lines.totalText,
		AwayML:         lines.awayML,
		HomeML:         lines.homeML,
		HasAwayML:      lines.hasAwayML,
		HasHomeML:      lines.hasHomeML,
		HasLines:       lines.hasLines,
		Locked:         locked,
		TotalPicked:    len(gamePicks),
		ShowGroupPicks: locked,
	}

	switch game.Status {
	case db.GameLive:
		card.StatusLabel = "Live"
	case db.GameFinal:
		card.StatusLabel = "Final"
	case db.GameScheduled:
		if locked {
			card.StatusLabel = "Locked"
		}
	}

	if card.TotalPicked == 1 {
		card.PickedCountText = "1 picked"
	} else {
		card.PickedCountText = fmt.Sprintf("%d picked", card.TotalPicked)
	}

	var awayPickers, homePickers []string
	for _, p := range gamePicks {
		if p.UserID == viewerID {
			card.SelectedTeam = p.PickedTeam
			card.SelectedAway = p.PickedTeam == game.AwayTeam
			card.SelectedHome = p.PickedTeam == game.HomeTeam
			if p.Result != "" && p.Result != parlay.Pending {
				card.Result = string(p.Result)
				card.ResultClass = resultClass(string(p.Result))
			}
		}
		if locked {
			name := memberNames[p.UserID]
			if name == "" {
				continue
			}
			switch p.PickedTeam {
			case game.AwayTeam:
				awayPickers = append(awayPickers, name)
			case game.HomeTeam:
				homePickers = append(homePickers, name)
			}
		}
	}

	if locked {
		slices.Sort(awayPickers)
		slices.Sort(homePickers)
		card.AwayPickers = awayPickers
		card.HomePickers = homePickers
	}
	return card
}

func buildPickEmProgress(weekID int64, totalGames, pickedCount int, oob bool) PickEmProgressView {
	remaining := max(totalGames-pickedCount, 0)
	pct := 0
	if totalGames > 0 {
		pct = min((pickedCount*100)/totalGames, 100)
	}
	var summary string
	switch {
	case totalGames == 0:
		summary = "No games yet"
	case pickedCount >= totalGames:
		summary = fmt.Sprintf("All %d picked", totalGames)
	default:
		summary = fmt.Sprintf("%d of %d picked", pickedCount, totalGames)
	}
	return PickEmProgressView{
		WeekID:         weekID,
		PickedCount:    pickedCount,
		TotalGames:     totalGames,
		RemainingCount: remaining,
		Percent:        pct,
		Summary:        summary,
		OOB:            oob,
	}
}

func groupPickEmPicksByGame(picks []db.PickEmPick) map[string][]db.PickEmPick {
	out := make(map[string][]db.PickEmPick)
	for _, p := range picks {
		out[p.GameID] = append(out[p.GameID], p)
	}
	return out
}

func countUserPickEmPicks(picks []db.PickEmPick, userID int64) int {
	n := 0
	for _, p := range picks {
		if p.UserID == userID {
			n++
		}
	}
	return n
}

func buildMemberNames(members []db.User) map[int64]string {
	out := make(map[int64]string, len(members))
	for _, m := range members {
		out[m.ID] = m.Name
	}
	return out
}

func isUserInMembers(members []db.User, userID int64) bool {
	for _, m := range members {
		if m.ID == userID {
			return true
		}
	}
	return false
}

func userHomeBook(user db.User) string {
	if user.HomeBook == nil {
		return ""
	}
	return *user.HomeBook
}

func (h *pickEmHandlers) user(ctx context.Context) (db.User, bool) {
	if h.deps.UserFrom == nil {
		return db.User{}, false
	}
	return h.deps.UserFrom(ctx)
}

func (h *pickEmHandlers) group(ctx context.Context) (db.Group, bool) {
	if h.deps.GroupFrom == nil {
		return db.Group{}, false
	}
	return h.deps.GroupFrom(ctx)
}

func (h *pickEmHandlers) pageWithTab(r *http.Request, title string, tab Tab) Page {
	return h.deps.buildPage(r, title, tab)
}

func (h *pickEmHandlers) renderPickEmPage(ctx context.Context, w http.ResponseWriter, data PickEmPage) {
	renderStart := time.Now()
	body, err := h.deps.Renderer.Render("pickem", data)
	AddRenderTiming(ctx, time.Since(renderStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (h *pickEmHandlers) renderPartialCtx(ctx context.Context, w http.ResponseWriter, name string, data any) {
	renderStart := time.Now()
	body, err := h.deps.Renderer.RenderPartial(name, data)
	AddRenderTiming(ctx, time.Since(renderStart))
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (h *pickEmHandlers) serverError(w http.ResponseWriter, err error) {
	h.deps.Logger.Error().Err(err).Msg("pick-em request failed")
	http.Error(w, "Something went wrong.", http.StatusInternalServerError)
}
