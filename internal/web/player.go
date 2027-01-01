package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

type playerHandlers struct {
	deps Dependencies
}

func (h *playerHandlers) researchService() *research.Service {
	if h.deps.Research != nil {
		return h.deps.Research
	}
	return research.New(h.deps.Store, h.deps.Now, h.deps.Logger).WithBoard(h.deps.Board)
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
	SplitLine      *SplitLineParts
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
	PriceChance        PriceChanceView
	SplitLine          *SplitLineParts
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
		h.pick().serverError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	page := h.pick().pageWithTab(r, body.Name, TabResearch)
	page.WeekLabel = weekLabel(week)
	page.Back = backOrDefault(r.URL.Query().Get("return"), "/build")
	page.Search = searchContextForRequest(r, 0, false)
	h.pick().renderPageCtx(r.Context(), w, "player", PlayerPage{
		Page: page,
		Body: body,
	})
}

func (h *playerHandlers) slipPlayer(w http.ResponseWriter, r *http.Request) {
	sh := h.pick()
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

	slipName := slip.Name
	if slip.Status == db.SlipDraft {
		slipName = "Build a slip"
	}
	page := sh.pageForGroup(r, body.Name, slip.GroupID)
	page.Tab = ""
	page.Back = backLink(backHref)
	page.Search = searchContextForRequest(r, slip.ID, false)
	sh.renderPageCtx(r.Context(), w, "player", PlayerPage{
		Page:     page,
		SlipID:   slip.ID,
		SlipName: slipName,
		LiveURL:  pickLiveURL(slip),
		Body:     body,
		Dock:     &dock,
	})
}

func (h *playerHandlers) slipPlayerBody(w http.ResponseWriter, r *http.Request) {
	sh := h.pick()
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
		sh := h.pick()
		slip, user, _, ok := sh.loadSlip(w, r, slipIDRaw)
		if !ok {
			return
		}
		probe, err := h.researchService().ProbePlayerGame(r.Context(), slip.WeekID, &slip, playerID)
		if err != nil {
			sh.serverError(w, err)
			return
		}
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
	probe, err := h.researchService().ProbePlayerGame(r.Context(), week.ID, nil, playerID)
	if err != nil {
		h.pick().serverError(w, err)
		return
	}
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
		h.pick().serverError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.pick().renderPartialCtx(r.Context(), w, "player-lines-body", body)
}

func (h *playerHandlers) loadStandaloneBody(
	ctx context.Context,
	weekID int64,
	playerID string,
) (PlayerLinesBodyView, bool, error) {
	homeBook := h.viewerHomeBook(ctx)
	report, err := h.researchService().LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:    weekID,
		PlayerID:  playerID,
		HomeBook:  homeBook,
		ScoreRows: true,
	})
	if err != nil {
		return PlayerLinesBodyView{}, false, err
	}
	if report.NotFound {
		return PlayerLinesBodyView{}, false, nil
	}

	return buildPlayerLinesBodyView(0, report.Model, false, false, homeBook), true, nil
}

func (h *playerHandlers) loadSlipPlayer(
	ctx context.Context,
	slip db.Slip,
	user db.User,
	playerID string,
	includeDock bool,
) (PlayerLinesBodyView, PickDockView, bool, error) {
	sh := h.pick()
	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	now := h.deps.now()
	var (
		view  slips.View
		picks slips.Picks
		err   error
	)
	if includeDock {
		view, err = slips.LoadView(ctx, h.deps.Store, slip, user.ID, now)
		picks = view.Picks
	} else {
		picks, err = slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesAlways)
	}
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}
	report, err := h.researchService().LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:    slip.WeekID,
		PlayerID:  playerID,
		HomeBook:  homeBook,
		Picks:     &picks,
		ScoreRows: slip.Status.IsEditable(),
	})
	if err != nil {
		return PlayerLinesBodyView{}, PickDockView{}, false, err
	}
	if report.NotFound {
		return PlayerLinesBodyView{}, PickDockView{}, false, nil
	}

	atLimit := max(pickLegLimit(slip)-len(picks.Mine), 0) == 0
	body := buildPlayerLinesBodyView(slip.ID, report.Model, atLimit, slip.Status.IsEditable(), homeBook)
	var dock PickDockView
	if includeDock {
		dock, err = sh.dockFrom(ctx, view, report.Rows, homeBook, now)
		if err != nil {
			return PlayerLinesBodyView{}, PickDockView{}, false, err
		}
	}
	return body, dock, true, nil
}

func (h *playerHandlers) viewerHomeBook(ctx context.Context) string {
	user, ok := h.pick().user(ctx)
	if !ok || user.HomeBook == nil {
		return ""
	}
	return *user.HomeBook
}

func (h *playerHandlers) pick() *pickHandlers {
	return &pickHandlers{baseHandlers{deps: h.deps}}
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
			gameCard := board.GameCard{}
			if model.HasGame {
				gameCard = gameVisualCard(model.Game)
			}
			for _, group := range sec.Lines {
				lineView := pickLineGroupView(slipID, group, atLimit, pickState{}, true, canRefresh, homeBook)
				attachLineGroupVisuals(&lineView, group, gameCard)
				secView.PickLines = append(secView.PickLines, lineView)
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
		ID:    lineGroupID(group),
	}
	for _, row := range group.Options {
		view.Options = append(view.Options, playerResearchOptionView(row, returnURL, homeBook))
	}
	if len(view.Options) == 2 {
		view.IsOU, view.SharedLine = overUnderPair(
			view.Options[0].Side, view.Options[0].Line,
			view.Options[1].Side, view.Options[1].Line,
		)
	}
	if view.IsOU {
		for _, opt := range view.Options {
			if opt.SplitLine != nil {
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
		if len(altView.Options) == 2 {
			altView.IsOU, altView.SharedLine = overUnderPair(
				altView.Options[0].Side, altView.Options[0].Line,
				altView.Options[1].Side, altView.Options[1].Line,
			)
		}
		view.Alts = append(view.Alts, altView)
	}
	view.AltToggleLabel = altToggleLabel(group.Market, len(view.Alts))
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
	priceChance := newPriceChanceView(row.Odds, row.Report.Hit)
	priceChance.Class = "shrink-0"
	priceChance.PriceClass = "ui-odds text-xs font-semibold text-surface-ink"
	splitLine := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook)
	if splitLine != nil {
		splitLine.From = returnURL
	}
	return PlayerResearchOptionView{
		Side:               row.Side,
		Label:              propOptionSideLabel(row),
		Line:               lineText,
		Price:              formatOdds(row.Odds),
		PriceChance:        priceChance,
		SplitLine:          splitLine,
		AddHref:            betAddSheetHref(sel, lineText, row.Odds, returnURL, row.IsAlt),
		ResearchURL:        betResearchHrefWithLine(sel, returnURL, 0, row.Line, row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, returnURL, 0, row.Line, row.IsAlt),
		Review:             legReviewView(row.Report, returnURL),
		ComboWarning:       row.ComboWarning,
	}
}

func propOptionSideLabel(row board.Row) string {
	if row.Market == "ANYTIME_TD" || row.Side == "YES" {
		if tier := db.MultiTDLabel(row.Line); tier != "" {
			return tier
		}
		return "Yes"
	}
	return titleSide(row.Side)
}
