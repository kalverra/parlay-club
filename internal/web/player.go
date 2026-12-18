package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

type playerHandlers struct {
	deps Dependencies
}

// Routes registers the standalone and slip-scoped player lines routes.
func (h *playerHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /players/{playerID}", h.standalonePlayer)
	mux.HandleFunc("POST /players/{playerID}/props", h.loadProps)
	mux.HandleFunc("GET /slips/{id}/pick/players/{playerID}", h.slipPlayer)
	mux.HandleFunc("GET /slips/{id}/pick/players/{playerID}/body", h.slipPlayerBody)
}

// PlayerPage renders one canonical player's lines in either standalone
// Research mode or slip-scoped Pick mode.
type PlayerPage struct {
	Page
	SlipID   int64
	SlipName string
	LiveURL  string
	BackHref string
	BackText string
	Body     PlayerLinesBodyView
	Dock     *PickDockView
}

// PlayerLinesBodyView is the #player-lines-body partial shared by both routes.
type PlayerLinesBodyView struct {
	SlipID          int64
	PlayerID        string
	Name            string
	Position        string
	Team            string
	TeamLogo        string
	HeadshotURL     string
	Initials        string
	GameID          string
	Matchup         string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	LineCount       int
	RefreshURL      string
	GameStarted     bool
	GameUnloaded    bool
	NoProps         bool
	Sections        []PlayerLineSectionView
}

// PlayerLineSectionView groups one offensive market category on the player page.
type PlayerLineSectionView struct {
	Key           string
	Label         string
	PickLines     []PickLineGroupView
	ResearchLines []PlayerResearchLineGroupView
}

// PlayerResearchAltGroupView is one alternate line rung (or 2+/3+ TD tier)
// tucked under a player's primary line group on the standalone player page.
type PlayerResearchAltGroupView struct {
	Label      string
	IsOU       bool
	SharedLine string
	Options    []PlayerResearchOptionView
}

// PlayerResearchLineGroupView is one paired line group on the standalone player page.
type PlayerResearchLineGroupView struct {
	ID             string
	Label          string
	IsOU           bool
	SharedLine     string
	SplitLine      string
	AltToggleLabel string
	Options        []PlayerResearchOptionView
	Alts           []PlayerResearchAltGroupView
}

// PlayerResearchOptionView is one pickable side on the standalone player page.
type PlayerResearchOptionView struct {
	Side               string
	Label              string
	Line               string
	Price              string
	ImpliedChance      string
	SplitLine          string
	AddHref            string
	ResearchURL        string
	ResearchPreviewURL string
	Review             LegReviewView
	ComboWarning       string
}

func (h *playerHandlers) standalonePlayer(w http.ResponseWriter, r *http.Request) {
	playerID := strings.TrimSpace(r.PathValue("playerID"))
	if playerID == "" || h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	week, err := h.deps.Store.LatestWeek(r.Context())
	if err != nil {
		http.NotFound(w, r)
		return
	}

	body, ok, err := h.loadStandaloneBody(r.Context(), week.ID, playerID)
	if err != nil {
		h.slip().serverError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	backHref := safeReturnPath(r.URL.Query().Get("return"))
	backText := "Back"
	if backHref == "" {
		backHref = "/research"
		backText = "Research"
	}

	page := h.slip().pageWithTab(r, body.Name, TabResearch)
	page.WeekLabel = weekLabel(week)
	h.slip().renderPageCtx(r.Context(), w, "player", PlayerPage{
		Page:     page,
		BackHref: backHref,
		BackText: backText,
		Body:     body,
	})
}

func (h *playerHandlers) slipPlayer(w http.ResponseWriter, r *http.Request) {
	sh := h.slip()
	slip, user, _, ok := sh.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	playerID := strings.TrimSpace(r.PathValue("playerID"))
	if playerID == "" {
		http.NotFound(w, r)
		return
	}

	body, dock, found, err := h.loadSlipPlayer(r.Context(), slip, user, playerID, true)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	backHref := safeReturnPath(r.URL.Query().Get("return"))
	if backHref == "" {
		backHref = "/slips/" + url.PathEscape(r.PathValue("id")) + "/pick"
		if body.GameID != "" {
			backHref += "?game=" + url.QueryEscape(body.GameID)
		}
	}

	page := sh.pageForGroup(r, body.Name, slip.GroupID)
	page.Tab = ""
	sh.renderPageCtx(r.Context(), w, "player", PlayerPage{
		Page:     page,
		SlipID:   slip.ID,
		SlipName: slip.Name,
		LiveURL:  pickLiveURL(slip),
		BackHref: backHref,
		BackText: "Pick board",
		Body:     body,
		Dock:     &dock,
	})
}

func (h *playerHandlers) slipPlayerBody(w http.ResponseWriter, r *http.Request) {
	sh := h.slip()
	slip, user, _, ok := sh.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	playerID := strings.TrimSpace(r.PathValue("playerID"))
	if playerID == "" {
		http.NotFound(w, r)
		return
	}

	body, _, found, err := h.loadSlipPlayer(r.Context(), slip, user, playerID, false)
	if err != nil {
		sh.serverError(w, err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	sh.renderPartialCtx(r.Context(), w, "player-lines-body", body)
}

func (h *playerHandlers) loadProps(w http.ResponseWriter, r *http.Request) {
	playerID := strings.TrimSpace(r.PathValue("playerID"))
	if playerID == "" || h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	slipIDRaw := strings.TrimSpace(r.FormValue("slip_id"))
	if slipIDRaw != "" {
		sh := h.slip()
		slip, user, _, ok := sh.loadSlip(w, r, slipIDRaw)
		if !ok {
			return
		}
		allGames, err := h.deps.Store.GamesForWeek(r.Context(), slip.WeekID)
		if err != nil {
			sh.serverError(w, err)
			return
		}
		games := slips.FilterGamesForSlip(allGames, slip)
		roster, err := h.deps.Store.RosterForTeams(r.Context(), weekTeams(games))
		if err != nil {
			sh.serverError(w, err)
			return
		}
		probe := board.BuildPlayerLines(board.PlayerLinesInput{
			PlayerID: playerID,
			Games:    games,
			Roster:   roster,
			Now:      h.deps.now(),
		})
		if probe.NotFound {
			http.NotFound(w, r)
			return
		}
		if !probe.GameStarted && h.deps.Refresh != nil {
			if err := h.deps.Refresh.SyncGameProps(r.Context(), probe.Game.ID); err != nil {
				h.deps.Logger.Warn().Err(err).Str("game_id", probe.Game.ID).Msg("sync player game props")
			}
		}
		body, _, found, err := h.loadSlipPlayer(r.Context(), slip, user, playerID, false)
		if err != nil {
			sh.serverError(w, err)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		sh.renderPartialCtx(r.Context(), w, "player-lines-body", body)
		return
	}

	week, err := h.deps.Store.LatestWeek(r.Context())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	games, err := h.deps.Store.GamesForWeek(r.Context(), week.ID)
	if err != nil {
		h.slip().serverError(w, err)
		return
	}
	roster, err := h.deps.Store.RosterForTeams(r.Context(), weekTeams(games))
	if err != nil {
		h.slip().serverError(w, err)
		return
	}
	probe := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: playerID,
		Games:    games,
		Roster:   roster,
		Now:      h.deps.now(),
	})
	if probe.NotFound {
		http.NotFound(w, r)
		return
	}
	if !probe.GameStarted && h.deps.Refresh != nil {
		if err := h.deps.Refresh.SyncGameProps(r.Context(), probe.Game.ID); err != nil {
			h.deps.Logger.Warn().Err(err).Str("game_id", probe.Game.ID).Msg("sync player game props")
		}
	}
	body, ok, err := h.loadStandaloneBody(r.Context(), week.ID, playerID)
	if err != nil {
		h.slip().serverError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.slip().renderPartialCtx(r.Context(), w, "player-lines-body", body)
}

func (h *playerHandlers) loadStandaloneBody(
	ctx context.Context,
	weekID int64,
	playerID string,
) (PlayerLinesBodyView, bool, error) {
	sh := h.slip()
	games, err := h.deps.Store.GamesForWeek(ctx, weekID)
	if err != nil {
		return PlayerLinesBodyView{}, false, err
	}
	odds, err := h.deps.Store.OddsForWeek(ctx, weekID)
	if err != nil {
		return PlayerLinesBodyView{}, false, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(games))
	if err != nil {
		return PlayerLinesBodyView{}, false, err
	}

	homeBook := h.viewerHomeBook(ctx)
	now := h.deps.now()
	rows := board.BuildDualBookWithAlts(games, odds, roster, homeBook, nil, now)
	if len(rows) > 0 {
		boardGames, _ := sh.loadBoardSignalsForRows(ctx, now, weekID, games, rows)
		rows = board.ScoreRows(rows, boardGames)
	}
	signals := h.boardSignalsForPlayer(ctx, weekID, playerID, roster, nil, now)

	model := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: playerID,
		Games:    games,
		Rows:     rows,
		Roster:   roster,
		Signals:  signals,
		Now:      now,
	})
	if model.NotFound {
		return PlayerLinesBodyView{}, false, nil
	}

	return buildPlayerLinesBodyView(0, model, false, false, homeBook), true, nil
}

func (h *playerHandlers) loadSlipPlayer(
	ctx context.Context,
	slip db.Slip,
	user db.User,
	playerID string,
	includeDock bool,
) (PlayerLinesBodyView, PickDockView, bool, error) {
	sh := h.slip()
	legs, err := h.deps.Store.LegsForSlip(ctx, slip.ID)
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}
	allGames, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}
	games := slips.FilterGamesForSlip(allGames, slip)
	odds, err := h.deps.Store.OddsForWeek(ctx, slip.WeekID)
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}
	roster, err := h.deps.Store.RosterForTeams(ctx, weekTeams(games))
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}

	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	mine := legsForUser(legs, user.ID)
	now := h.deps.now()
	rows := board.BuildDualBookWithAlts(games, odds, roster, homeBook, mine, now)
	if slip.Status == db.SlipOpen && len(rows) > 0 {
		boardGames, _ := sh.loadBoardSignalsForRows(ctx, now, slip.WeekID, games, rows)
		rows = board.ScoreRows(rows, boardGames)
	}
	signals := h.boardSignalsForPlayer(ctx, slip.WeekID, playerID, roster, legs, now)

	model := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: playerID,
		Games:    games,
		Rows:     rows,
		Roster:   roster,
		Signals:  signals,
		Now:      now,
	})
	if model.NotFound {
		return PlayerLinesBodyView{}, PickDockView{}, false, nil
	}

	atLimit := max(slip.LegsPerMember-len(mine), 0) == 0
	body := buildPlayerLinesBodyView(slip.ID, model, atLimit, slip.Status == db.SlipOpen, homeBook)
	var dock PickDockView
	if includeDock {
		dock, err = sh.dockFrom(ctx, slip, legs, allGames, mine, rows, homeBook)
		if err != nil {
			return PlayerLinesBodyView{}, PickDockView{}, false, err
		}
	}
	return body, dock, true, nil
}

func (h *playerHandlers) boardSignalsForPlayer(
	ctx context.Context,
	weekID int64,
	playerID string,
	roster []db.RosterPlayer,
	legs []db.Leg,
	now time.Time,
) board.BoardSignals {
	positionByID := make(map[string]string, len(roster))
	for _, player := range roster {
		if player.Position != "" {
			positionByID[player.AthleteID] = db.NormalizePosition(player.Position)
		}
	}
	slipLegs := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		aLeg := analyzer.LegFromDB(leg, "")
		if aLeg.Position == "" && aLeg.PlayerID != "" {
			aLeg.Position = positionByID[aLeg.PlayerID]
		}
		slipLegs = append(slipLegs, aLeg)
	}
	teamEPA, playerUsage := analyzer.LoadGameSignals(ctx, h.deps.Store, now, weekID, []string{playerID})
	signals := board.BoardSignals{
		TeamEPA:  teamEPA,
		SlipLegs: slipLegs,
	}
	if len(playerUsage) > 0 {
		signals.PlayerUsage = playerUsage
	}
	return signals
}

func (h *playerHandlers) viewerHomeBook(ctx context.Context) string {
	user, ok := h.slip().user(ctx)
	if !ok || user.HomeBook == nil {
		return ""
	}
	return *user.HomeBook
}

func (h *playerHandlers) slip() *slipHandlers {
	return &slipHandlers{deps: h.deps}
}

func buildPlayerLinesBodyView(
	slipID int64,
	model board.PlayerLinesView,
	atLimit bool,
	canRefresh bool,
	homeBook string,
) PlayerLinesBodyView {
	view := PlayerLinesBodyView{
		SlipID:          slipID,
		PlayerID:        model.PlayerID,
		Name:            model.Name,
		Position:        model.Position,
		Team:            model.Team,
		TeamLogo:        model.TeamLogo,
		HeadshotURL:     model.HeadshotURL,
		Initials:        model.Initials,
		GameID:          model.Game.ID,
		Matchup:         model.Matchup,
		AwayLogo:        model.AwayLogo,
		HomeLogo:        model.HomeLogo,
		KickoffISO:      kickoffISO(model.Kickoff),
		KickoffFallback: kickoffFallback(model.Kickoff),
		LineCount:       model.LineCount,
		GameStarted:     model.GameStarted,
		GameUnloaded:    model.GameUnloaded,
		NoProps:         model.NoProps,
	}
	if slipID != 0 {
		view.RefreshURL = "/slips/" + strconv.FormatInt(slipID, 10) +
			"/pick/players/" + url.PathEscape(model.PlayerID) + "/body"
	}

	returnURL := "/players/" + url.PathEscape(model.PlayerID)
	for _, sec := range model.Sections {
		secView := PlayerLineSectionView{
			Key:   string(sec.Category),
			Label: sec.Label,
		}
		if slipID != 0 {
			for _, group := range sec.Lines {
				secView.PickLines = append(
					secView.PickLines,
					pickLineGroupView(slipID, group, atLimit, board.Query{}, true, canRefresh, homeBook),
				)
			}
		} else {
			for _, group := range sec.Lines {
				secView.ResearchLines = append(
					secView.ResearchLines,
					playerResearchLineGroupView(group, returnURL, homeBook),
				)
			}
		}
		view.Sections = append(view.Sections, secView)
	}
	return view
}

func playerResearchLineGroupView(
	group board.LineGroup,
	returnURL string,
	homeBook string,
) PlayerResearchLineGroupView {
	view := PlayerResearchLineGroupView{
		Label: lineGroupLabel(group),
	}
	if len(group.Options) > 0 {
		view.ID = pickLineID(
			group.Options[0].GameID,
			group.Market,
			group.Team,
			group.Player,
			group.Line,
		)
	} else if len(group.Alts) > 0 && len(group.Alts[0].Options) > 0 {
		view.ID = pickLineID(
			group.Alts[0].Options[0].GameID,
			group.Market,
			group.Team,
			group.Player,
			group.Line,
		)
	}
	for _, row := range group.Options {
		view.Options = append(view.Options, playerResearchOptionView(row, returnURL, homeBook))
	}
	if len(view.Options) == 2 && view.Options[0].Side == "OVER" && view.Options[1].Side == "UNDER" {
		view.IsOU = true
		if view.Options[0].Line != "" && view.Options[0].Line == view.Options[1].Line {
			view.SharedLine = view.Options[0].Line
		}
		for _, opt := range view.Options {
			if opt.SplitLine != "" {
				view.SplitLine = opt.SplitLine
				break
			}
		}
	}
	for _, altGroup := range group.Alts {
		altView := PlayerResearchAltGroupView{Label: lineGroupLabel(altGroup)}
		for _, row := range altGroup.Options {
			altView.Options = append(altView.Options, playerResearchOptionView(row, returnURL, homeBook))
		}
		if len(altView.Options) == 2 && altView.Options[0].Side == "OVER" && altView.Options[1].Side == "UNDER" {
			altView.IsOU = true
			if altView.Options[0].Line != "" && altView.Options[0].Line == altView.Options[1].Line {
				altView.SharedLine = altView.Options[0].Line
			}
		}
		view.Alts = append(view.Alts, altView)
	}
	if len(view.Alts) > 0 {
		if group.Market == "ANYTIME_TD" {
			view.AltToggleLabel = "2+ / 3+ TDs"
		} else {
			view.AltToggleLabel = fmt.Sprintf("Alt lines (%d)", len(view.Alts))
		}
	}
	return view
}

func playerResearchOptionView(row board.Row, returnURL, homeBook string) PlayerResearchOptionView {
	sel := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	lineText := ""
	if row.Line != nil {
		lineText = formatFloat(*row.Line)
	}
	return PlayerResearchOptionView{
		Side:               row.Side,
		Label:              propOptionSideLabel(row),
		Line:               lineText,
		Price:              formatOdds(row.Odds),
		ImpliedChance:      parlay.FormatChance(parlay.ImpliedProb(row.Odds)),
		SplitLine:          splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook),
		AddHref:            betAddSheetHref(sel, lineText, row.Odds, returnURL, row.IsAlt),
		ResearchURL:        betResearchHrefWithLine(sel, returnURL, 0, row.Line, row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, returnURL, 0, row.Line, row.IsAlt),
		Review:             legReviewView(row.Report),
		ComboWarning:       row.ComboWarning,
	}
}

func propOptionSideLabel(row board.Row) string {
	if row.Market == "ANYTIME_TD" || row.Side == "YES" {
		if target := db.TDTarget(row.Line); target >= 2 {
			return strconv.Itoa(target) + "+ TDs"
		}
		return "Yes"
	}
	return titleSide(row.Side)
}
