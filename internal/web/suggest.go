package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

type suggestHandlers struct {
	deps Dependencies
}

// Routes registers the Pick board and Research autofill suggestion endpoints.
func (h *suggestHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /slips/{id}/pick/suggest", h.pickSuggest)
	mux.HandleFunc("GET /research/suggest", h.researchSuggest)
}

// SearchSuggestionsView is the search-suggestions partial rendered inside the
// Pick board or Research autofill listbox.
type SearchSuggestionsView struct {
	Query   string
	Players []PlayerSuggestionView
	Games   []GameSuggestionView
}

// PlayerSuggestionView is one player row in the autofill menu.
type PlayerSuggestionView struct {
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

// GameSuggestionView is one game row in the autofill menu.
type GameSuggestionView struct {
	ID              string
	Href            string
	Matchup         string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	PropCount       int
}

func (h *suggestHandlers) pickSuggest(w http.ResponseWriter, r *http.Request) {
	sh := h.slip()
	slip, user, _, ok := sh.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	ctx := r.Context()
	allGames, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	games := slips.FilterGamesForSlip(allGames, slip)
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(games))
	if err != nil {
		sh.serverError(w, err)
		return
	}

	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	now := h.deps.now()
	loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:   slip.WeekID,
		AllGames: allGames,
		Games:    games,
		Roster:   roster,
		HomeBook: homeBook,
		Now:      now,
	})
	if err != nil {
		sh.serverError(w, err)
		return
	}
	aliases := h.loadAliasesByESPNID(ctx, roster)

	result := board.Suggest(board.SuggestInput{
		Query:   query,
		Games:   games,
		Rows:    loaded.Rows,
		Roster:  roster,
		Aliases: aliases,
		Now:     now,
	})

	slipPrefix := "/slips/" + strconv.FormatInt(slip.ID, 10)
	view := buildSearchSuggestionsView(
		query,
		result,
		"pick-suggest",
		func(playerID string) string {
			return slipPrefix + "/pick/players/" + url.PathEscape(playerID)
		},
		func(gameID string) string {
			return slipPrefix + "/pick?game=" + url.QueryEscape(gameID)
		},
	)
	sh.renderPartialCtx(ctx, w, "search-suggestions", view)
}

func (h *suggestHandlers) researchSuggest(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" || h.deps.Store == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	ctx := r.Context()
	sh := h.slip()
	week, err := h.deps.Store.LatestWeek(ctx)
	if err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	games, err := h.deps.Store.GamesForWeek(ctx, week.ID)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(games))
	if err != nil {
		sh.serverError(w, err)
		return
	}

	homeBook := ""
	if user, ok := sh.user(ctx); ok && user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	now := h.deps.now()
	loaded, err := h.deps.Board.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		AllGames: games,
		Games:    games,
		Roster:   roster,
		HomeBook: homeBook,
		Now:      now,
	})
	if err != nil {
		sh.serverError(w, err)
		return
	}
	aliases := h.loadAliasesByESPNID(ctx, roster)

	result := board.Suggest(board.SuggestInput{
		Query:   query,
		Games:   games,
		Rows:    loaded.Rows,
		Roster:  roster,
		Aliases: aliases,
		Now:     now,
	})

	view := buildSearchSuggestionsView(
		query,
		result,
		"research-suggest",
		func(playerID string) string {
			return "/players/" + url.PathEscape(playerID)
		},
		func(gameID string) string {
			return "/research?game_id=" + url.QueryEscape(gameID)
		},
	)
	sh.renderPartialCtx(ctx, w, "search-suggestions", view)
}

func (h *suggestHandlers) loadAliasesByESPNID(
	ctx context.Context,
	roster []db.RosterPlayer,
) map[string][]string {
	if len(roster) == 0 || h.deps.Store == nil {
		return nil
	}
	rows, err := h.deps.Store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(roster))
	if err != nil {
		h.deps.Logger.Warn().Err(err).Msg("load nflverse player aliases for suggest")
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

func (h *suggestHandlers) slip() *slipHandlers {
	return &slipHandlers{deps: h.deps}
}

func buildSearchSuggestionsView(
	query string,
	result board.SuggestResult,
	idPrefix string,
	playerHref func(playerID string) string,
	gameHref func(gameID string) string,
) SearchSuggestionsView {
	view := SearchSuggestionsView{
		Query:   query,
		Players: make([]PlayerSuggestionView, 0, len(result.Players)),
		Games:   make([]GameSuggestionView, 0, len(result.Games)),
	}
	for _, p := range result.Players {
		view.Players = append(view.Players, PlayerSuggestionView{
			ID:           idPrefix + "-player-" + p.PlayerID,
			Href:         playerHref(p.PlayerID),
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
	for _, g := range result.Games {
		view.Games = append(view.Games, GameSuggestionView{
			ID:              idPrefix + "-game-" + g.GameID,
			Href:            gameHref(g.GameID),
			Matchup:         g.Matchup,
			AwayLogo:        g.AwayLogo,
			HomeLogo:        g.HomeLogo,
			KickoffISO:      kickoffISO(g.Kickoff),
			KickoffFallback: kickoffFallback(g.Kickoff),
			PropCount:       g.PropCount,
		})
	}
	return view
}
