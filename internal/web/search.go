package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

type searchHandlers struct {
	deps Dependencies
}

// searchContextForRequest captures the current page's slip, build, return-path,
// and active boost query so the header search keeps result actions in context.
func searchContextForRequest(r *http.Request, slipID int64, buildMode bool) *SearchContext {
	context := &SearchContext{SlipID: slipID, BuildMode: buildMode}
	if r != nil && r.URL != nil {
		// Only the path is carried as a return path. Arbitrary query params can
		// hold unsafe values (for example a return URL) that must never echo
		// back into the page or search links.
		context.ReturnPath = safeReturnPath(r.URL.Path)
		context.BoostQuery = searchBoostValues(r.URL.Query()).Encode()
	}
	return context
}

// SearchResultsURL builds the cached universal-search endpoint URL carrying
// the page's slip, build, return-path, and boost context.
func (p Page) SearchResultsURL() string {
	values := url.Values{}
	if p.Search != nil {
		var boost url.Values
		if p.Search.BoostQuery != "" {
			if parsed, err := url.ParseQuery(p.Search.BoostQuery); err == nil {
				boost = parsed
				for key, vals := range boost {
					for _, value := range vals {
						values.Add(key, value)
					}
				}
			}
		}
		if p.Search.BuildMode && p.Search.SlipID > 0 {
			values.Set("from", searchDefaultReturnPath(p.Search.SlipID, true, boost))
		} else if p.Search.ReturnPath != "" {
			from := p.Search.ReturnPath
			if len(boost) > 0 {
				from = appendOrderedQuery(from, searchBoostPairs(boost)...)
			}
			values.Set("from", from)
		}
		if p.Search.SlipID > 0 {
			values.Set("slip_id", strconv.FormatInt(p.Search.SlipID, 10))
		}
		if p.Search.BuildMode {
			values.Set("build", "1")
		}
	}
	encoded := values.Encode()
	if encoded == "" {
		return "/search/results"
	}
	return "/search/results?" + encoded
}

// Routes registers the unified signed-in header-search endpoint.
func (h *searchHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /search/results", h.results)
}

// UniversalSearchResultsView is the universal-search results partial: an
// empty-query quick-browse list of upcoming games, or grouped Games, Players,
// and analyzer-priced Lines for a typed query.
type UniversalSearchResultsView struct {
	Query      string
	EmptyQuery bool
	HasResults bool
	Games      []UniversalSearchGameView
	Players    []UniversalSearchPlayerView
	Lines      []UniversalSearchLineView
}

// UniversalSearchGameView is one game row in the search overlay.
type UniversalSearchGameView struct {
	ID              string
	Href            string
	Matchup         string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	PropCount       int
}

// UniversalSearchPlayerView is one player row in the search overlay.
type UniversalSearchPlayerView struct {
	ID           string
	Href         string
	Name         string
	Position     string
	Team         string
	HeadshotURL  string
	Initials     string
	Matchup      string
	LineCount    int
	GameHasProps bool
}

// UniversalSearchLineView is one primary board selection row paired with its
// analyzer Hit chance and the context-appropriate add, swap, or picked action.
type UniversalSearchLineView struct {
	ID              string
	Href            string
	GameID          string
	Market          string
	Team            string
	PlayerName      string
	PlayerID        string
	Side            string
	Line            string
	Odds            int
	IsAlt           bool
	Text            string
	Matchup         string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	PriceChance     PriceChanceView

	// SlipID is set when the row can be added directly to the active slip.
	SlipID            int64
	Picked            bool
	DirectAdd         bool
	SwapPickBoard     bool
	SwapURL           string
	SwapHref          string
	AddSheetURL       string
	OutsideRules      bool
	OutsideRulesLabel string
}

func (h *searchHandlers) results(w http.ResponseWriter, r *http.Request) {
	sh := &slipHandlers{deps: h.deps}
	user, ok := sh.user(r.Context())
	if !ok {
		sh.redirect(w, r, "/login")
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	ctx := r.Context()
	now := h.deps.now()
	queryValues := r.URL.Query()
	query := strings.TrimSpace(queryValues.Get("q"))
	build := parseBoolFormValue(queryValues.Get("build"))
	boost := searchBoostValues(queryValues)
	from := safeReturnPath(queryValues.Get("from"))

	var (
		activeSlip *db.Slip
		slipView   slips.View
	)
	requestedSlipID := parsePositiveInt64(queryValues.Get("slip_id"))
	if requestedSlipID > 0 {
		slip, view, found, err := h.loadSearchSlip(ctx, user, requestedSlipID, now)
		if err != nil {
			sh.serverError(w, err)
			return
		}
		if found {
			activeSlip = slip
			slipView = view
		}
	}

	var (
		weekID   int64
		allGames []db.Game
		games    []db.Game
		mine     []db.Leg
	)
	if activeSlip != nil {
		weekID = activeSlip.WeekID
		allGames = slipView.WeekGames
		games = slipView.Games
		mine = slipView.Mine
	} else {
		week, err := h.deps.Store.LatestWeek(ctx)
		if err != nil && !errors.Is(err, db.ErrWeekNotFound) {
			sh.serverError(w, err)
			return
		}
		if err == nil {
			weekID = week.ID
			allGames, err = h.deps.Store.GamesForWeek(ctx, weekID)
			if err != nil {
				sh.serverError(w, err)
				return
			}
			games = allGames
		}
	}

	result := board.SearchResult{Query: query}
	if weekID > 0 {
		// Typed search spans the whole week even in slip context so out-of-slate
		// rows can fall back to their browse links. The empty-query quick-browse
		// list stays scoped to the active slip's slate.
		searchGames := games
		if activeSlip != nil && query != "" {
			searchGames = allGames
		}
		roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(allGames))
		if err != nil {
			sh.serverError(w, err)
			return
		}
		homeBook := ""
		if user.HomeBook != nil {
			homeBook = *user.HomeBook
		}
		loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
			WeekID:   weekID,
			AllGames: allGames,
			Games:    searchGames,
			Roster:   roster,
			HomeBook: homeBook,
			Mine:     mine,
			Now:      now,
		})
		if err != nil {
			sh.serverError(w, err)
			return
		}
		odds, err := h.deps.Store.OddsForWeek(ctx, weekID)
		if err != nil {
			sh.serverError(w, err)
			return
		}
		aliases := h.aliasesByESPNID(ctx, roster)
		result = board.Search(board.SearchInput{
			Query:   query,
			Games:   searchGames,
			Rows:    loaded.Rows,
			Roster:  roster,
			Aliases: aliases,
			Odds:    odds,
			Now:     now,
		})
	}

	view := h.buildResultsView(activeSlip, slipView, games, query, build, boost, from, result)
	sh.renderPartialCtx(ctx, w, "universal-search-results", view)
}

// loadSearchSlip resolves an optional slip_id to an active slip context only
// when the slip exists and the signed-in person belongs to its group. Missing
// or foreign slips fall back to browse mode without leaking slip existence.
func (h *searchHandlers) loadSearchSlip(
	ctx context.Context,
	user db.User,
	slipID int64,
	now time.Time,
) (*db.Slip, slips.View, bool, error) {
	slip, err := h.deps.Store.SlipByID(ctx, slipID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return nil, slips.View{}, false, nil
	}
	if err != nil {
		return nil, slips.View{}, false, err
	}
	member, err := h.deps.Store.IsMember(ctx, slip.GroupID, user.ID)
	if err != nil {
		return nil, slips.View{}, false, err
	}
	if !member {
		return nil, slips.View{}, false, nil
	}
	view, err := slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
	if err != nil {
		return nil, slips.View{}, false, err
	}
	return &slip, view, true, nil
}

// aliasesByESPNID loads nflverse player aliases for cached roster players. A
// lookup failure degrades to name-only matching without blocking search.
func (h *searchHandlers) aliasesByESPNID(
	ctx context.Context,
	roster []db.RosterPlayer,
) map[string][]string {
	if len(roster) == 0 || h.deps.Store == nil {
		return nil
	}
	rows, err := h.deps.Store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(roster))
	if err != nil {
		h.deps.Logger.Warn().Err(err).Msg("load nflverse player aliases for search")
		return nil
	}
	if len(rows) == 0 {
		return nil
	}
	aliases := make(map[string][]string, len(rows))
	for _, row := range rows {
		aliases[row.ESPNID] = append(aliases[row.ESPNID], row.NormName)
	}
	return aliases
}

func (h *searchHandlers) buildResultsView(
	activeSlip *db.Slip,
	slipView slips.View,
	games []db.Game,
	query string,
	build bool,
	boost url.Values,
	from string,
	result board.SearchResult,
) UniversalSearchResultsView {
	var slipID int64
	if activeSlip != nil {
		slipID = activeSlip.ID
	}
	inSlate := make(map[string]struct{}, len(games))
	for _, game := range games {
		inSlate[game.ID] = struct{}{}
	}
	returnPath := from
	if returnPath == "" {
		returnPath = searchDefaultReturnPath(slipID, build, boost)
	}
	onPickBoard := searchOnPickBoard(build, from, slipID)

	editable := activeSlip != nil && activeSlip.Status.IsEditable()
	atLimit := false
	viewNextPick := false
	if activeSlip != nil {
		atLimit = len(slipView.Mine) >= pickLegLimit(*activeSlip)
		viewNextPick = slipView.Next.Step == slips.StepPick
	}

	view := UniversalSearchResultsView{
		Query:      query,
		EmptyQuery: query == "",
		Games:      make([]UniversalSearchGameView, 0, len(result.Games)),
		Players:    make([]UniversalSearchPlayerView, 0, len(result.Players)),
		Lines:      make([]UniversalSearchLineView, 0, len(result.Lines)),
	}
	for i, g := range result.Games {
		view.Games = append(view.Games, UniversalSearchGameView{
			ID:              fmt.Sprintf("universal-search-game-%d", i),
			Href:            searchGameHref(g.GameID, slipID, build, inSlate, boost),
			Matchup:         g.Matchup,
			AwayLogo:        g.AwayLogo,
			HomeLogo:        g.HomeLogo,
			KickoffISO:      kickoffISO(g.Kickoff),
			KickoffFallback: kickoffFallback(g.Kickoff),
			PropCount:       g.PropCount,
		})
	}
	for i, p := range result.Players {
		view.Players = append(view.Players, UniversalSearchPlayerView{
			ID:           fmt.Sprintf("universal-search-player-%d", i),
			Href:         searchPlayerHref(p.PlayerID, p.GameID, slipID, inSlate, returnPath),
			Name:         p.Name,
			Position:     p.Position,
			Team:         p.Team,
			HeadshotURL:  p.HeadshotURL,
			Initials:     p.Initials,
			Matchup:      p.Matchup,
			LineCount:    p.LineCount,
			GameHasProps: p.GameHasProps,
		})
	}
	for i, line := range result.Lines {
		row := line.Row
		sel := db.SelectionKey{
			GameID:     row.GameID,
			MarketType: row.Market,
			Team:       row.Team,
			PlayerName: row.PlayerName,
			PlayerID:   row.PlayerID,
			Side:       row.Side,
		}
		researchSlipID := int64(0)
		if activeSlip != nil {
			researchSlipID = activeSlip.ID
		}
		lineView := UniversalSearchLineView{
			ID:              fmt.Sprintf("universal-search-line-%d", i),
			Href:            betResearchHrefWithLine(sel, returnPath, researchSlipID, row.Line, row.IsAlt),
			GameID:          row.GameID,
			Market:          row.Market,
			Team:            row.Team,
			PlayerName:      row.PlayerName,
			PlayerID:        row.PlayerID,
			Side:            row.Side,
			Odds:            row.Odds,
			IsAlt:           row.IsAlt,
			Text:            row.Text,
			Matchup:         line.Matchup,
			AwayLogo:        line.AwayLogo,
			HomeLogo:        line.HomeLogo,
			KickoffISO:      kickoffISO(row.Kickoff),
			KickoffFallback: kickoffFallback(row.Kickoff),
			PriceChance:     newPriceChanceView(row.Odds, line.HitChance),
		}
		if row.Line != nil {
			lineView.Line = formatFloat(*row.Line)
		}
		switch {
		case row.Picked != 0 && activeSlip != nil:
			lineView.Picked = true
		case editable && searchInSlate(inSlate, row.GameID):
			switch {
			case rowOutsideVersusRules(row, *activeSlip):
				lineView.OutsideRules = true
				lineView.OutsideRulesLabel = "Outside rules"
				lineView.AddSheetURL = betAddSheetHref(
					sel,
					researchLineText(row.Line),
					row.Odds,
					returnPath,
					row.IsAlt,
				)
			case atLimit:
				if onPickBoard {
					lineView.SwapPickBoard = true
					lineView.SwapURL = searchSwapURL(activeSlip.ID, row, build, boost)
				} else {
					pairs := []string{"game", row.GameID}
					pairs = append(pairs, searchBoostPairs(boost)...)
					lineView.SwapHref = appendOrderedQuery(
						fmt.Sprintf("/slips/%d/pick", activeSlip.ID),
						pairs...,
					)
				}
			case viewNextPick:
				lineView.DirectAdd = true
				lineView.SlipID = activeSlip.ID
			default:
				lineView.AddSheetURL = betAddSheetHref(
					sel,
					researchLineText(row.Line),
					row.Odds,
					returnPath,
					row.IsAlt,
				)
			}
		default:
			lineView.AddSheetURL = betAddSheetHref(
				sel,
				researchLineText(row.Line),
				row.Odds,
				returnPath,
				row.IsAlt,
			)
		}
		view.Lines = append(view.Lines, lineView)
	}
	view.HasResults = len(view.Games) > 0 || len(view.Players) > 0 || len(view.Lines) > 0
	return view
}

func searchInSlate(inSlate map[string]struct{}, gameID string) bool {
	_, ok := inSlate[gameID]
	return ok
}

func searchDefaultReturnPath(slipID int64, build bool, boost url.Values) string {
	if slipID > 0 {
		if build {
			pairs := []string{"slip_id", strconv.FormatInt(slipID, 10)}
			pairs = append(pairs, searchBoostPairs(boost)...)
			return appendOrderedQuery("/build", pairs...)
		}
		return appendOrderedQuery(
			fmt.Sprintf("/slips/%d/pick", slipID),
			searchBoostPairs(boost)...,
		)
	}
	return "/build"
}

func searchOnPickBoard(build bool, from string, slipID int64) bool {
	if build {
		return true
	}
	if from == "" {
		return false
	}
	parsed, err := url.Parse(from)
	if err != nil {
		return false
	}
	if parsed.Path == "/build" {
		return true
	}
	if slipID > 0 {
		prefix := fmt.Sprintf("/slips/%d/pick", slipID)
		return parsed.Path == prefix || strings.HasPrefix(parsed.Path, prefix+"/")
	}
	return false
}

func searchGameHref(
	gameID string,
	slipID int64,
	build bool,
	inSlate map[string]struct{},
	boost url.Values,
) string {
	if slipID > 0 && build {
		pairs := []string{"slip_id", strconv.FormatInt(slipID, 10), "game", gameID}
		pairs = append(pairs, searchBoostPairs(boost)...)
		return appendOrderedQuery("/build", pairs...)
	}
	if slipID > 0 && searchInSlate(inSlate, gameID) {
		pairs := []string{"game", gameID}
		pairs = append(pairs, searchBoostPairs(boost)...)
		return appendOrderedQuery(fmt.Sprintf("/slips/%d/pick", slipID), pairs...)
	}
	return appendOrderedQuery("/build", "game", gameID)
}

func searchPlayerHref(
	playerID string,
	gameID string,
	slipID int64,
	inSlate map[string]struct{},
	returnPath string,
) string {
	base := "/players/" + url.PathEscape(playerID)
	if slipID > 0 && searchInSlate(inSlate, gameID) {
		base = fmt.Sprintf("/slips/%d/pick/players/%s", slipID, url.PathEscape(playerID))
	}
	if returnPath != "" {
		return appendOrderedQuery(base, "return", returnPath)
	}
	return base
}

func searchSwapURL(slipID int64, row board.Row, build bool, boost url.Values) string {
	pairs := make([]string, 0, 36)
	if build {
		pairs = append(pairs, "build", "1")
	}
	pairs = append(pairs,
		"game_id", row.GameID,
		"market", row.Market,
		"team", row.Team,
		"player_name", row.PlayerName,
	)
	if row.PlayerID != "" {
		pairs = append(pairs, "player_id", row.PlayerID)
	}
	pairs = append(pairs, "side", row.Side)
	if row.Line != nil {
		pairs = append(pairs, "line", formatFloat(*row.Line))
	}
	pairs = append(pairs, "odds", strconv.Itoa(row.Odds), "text", row.Text)
	if row.IsAlt {
		pairs = append(pairs, "is_alt", "1")
	}
	pairs = append(pairs, searchBoostPairs(boost)...)
	return appendOrderedQuery(fmt.Sprintf("/slips/%d/pick/swap", slipID), pairs...)
}

func searchBoostValues(query url.Values) url.Values {
	values := url.Values{}
	var state pickState
	for _, f := range pickFields {
		if !isBoostField(f.field) {
			continue
		}
		f.set(&state, query.Get(f.param))
		if value := f.get(state); value != "" {
			values.Set(f.param, value)
		}
	}
	return values
}

func searchBoostPairs(boost url.Values) []string {
	if len(boost) == 0 {
		return nil
	}
	pairs := make([]string, 0, len(pickFields)*2)
	for _, f := range pickFields {
		if !isBoostField(f.field) {
			continue
		}
		if value := boost.Get(f.param); value != "" {
			pairs = append(pairs, f.param, value)
		}
	}
	return pairs
}

func appendOrderedQuery(base string, pairs ...string) string {
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
	}
	var builder strings.Builder
	builder.WriteString(base)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i], pairs[i+1]
		if key == "" || value == "" {
			continue
		}
		builder.WriteString(separator)
		separator = "&"
		builder.WriteString(url.QueryEscape(key))
		builder.WriteString("=")
		builder.WriteString(url.QueryEscape(value))
	}
	return builder.String()
}
