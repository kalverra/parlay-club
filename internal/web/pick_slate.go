package web

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/signals"
)

// PickSlateView is the game list: kickoff-window chips and one card per
// upcoming game.
type PickSlateView struct {
	SlipID      int64
	StateFields []PickHiddenField
	RefreshURL  string
	CanRefresh  bool
	Detail      bool
	Boost       PickBoostBarView
	WeekShelf   *FeaturedShelfView
	Signals     []PickChip
	WindowLabel string
	Cards       []PickGameCardView
	Windows     []PickChip
	Started     int
	Empty       bool
	NoGames     bool
	NoLines     bool
	AllStarted  bool
}

// PickGameCardView is one game on the slate, with its lines at a glance. A game
// with lines but no prop rows offers to load them.
type PickGameCardView struct {
	SlipID          int64
	ID              string
	Matchup         string
	Venue           string
	Weather         string
	Away            string
	Home            string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	Spread          string
	SpreadTeam      string
	SpreadSplit     *SplitLineParts
	Total           string
	TotalSplit      *SplitLineParts
	Props           int
	HasProps        bool
	Unloaded        bool
	Href            string
	PushURL         string
	Signals         []PickChip
	Active          bool
}

func buildPickSlate(
	slip db.Slip,
	model board.Slate,
	rows []board.Row,
	homeBook string,
	state pickState,
) PickSlateView {
	state.GameID = model.ResolvedGameID
	slate := PickSlateView{
		SlipID:      slip.ID,
		StateFields: state.HiddenFields(),
		RefreshURL:  slateHref(slip.ID),
		Windows:     windowChips(slip.ID, model.WindowCounts, state),
		Started:     model.Started,
		NoGames:     model.NoGames,
		AllStarted:  model.AllStarted,
		NoLines:     model.NoLines,
		Empty:       model.Empty,
		CanRefresh:  slip.Status.IsEditable() && !model.NoGames && !model.AllStarted,
		Detail:      model.ResolvedGameID != "",
	}
	if slip.Status.IsEditable() && len(rows) > 0 && !model.NoGames && !model.NoLines && !model.AllStarted {
		slate.Signals = signalChips(slip.ID, model.SignalCounts, model.StoryCounts, state)
	}
	if state.Window != "" {
		slate.WindowLabel = state.Window.Label()
	}
	splitsByGame := gameCardSplitLines(model.Cards, rows, homeBook)
	for _, card := range model.Cards {
		view := pickGameCardView(slip.ID, card, state)
		if split, ok := splitsByGame[card.ID]; ok {
			// A card's lines row has room for one badge at 412px, so the
			// spread badge wins when both lines split.
			if split.spread != nil {
				view.SpreadSplit = split.spread
			} else {
				view.TotalSplit = split.total
			}
		}
		slate.Cards = append(slate.Cards, view)
	}
	return slate
}

type gameCardSplit struct {
	spread *SplitLineParts
	total  *SplitLineParts
}

func gameCardSplitLines(cards []board.GameCard, rows []board.Row, homeBook string) map[string]gameCardSplit {
	cardByID := make(map[string]board.GameCard, len(cards))
	for _, card := range cards {
		cardByID[card.ID] = card
	}
	out := make(map[string]gameCardSplit, len(cards))
	for _, row := range rows {
		if !row.LinesDiffer {
			continue
		}
		card, ok := cardByID[row.GameID]
		if !ok {
			continue
		}
		split := out[row.GameID]
		switch row.Market {
		case "SPREAD":
			if split.spread != nil {
				continue
			}
			wantTeam := favoredSpreadTeam(card)
			if wantTeam != "" && row.Team != wantTeam {
				continue
			}
			if badge := cardSplitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook); badge != nil {
				split.spread = badge
			}
		case "TOTAL":
			if split.total != nil {
				continue
			}
			if row.Side != "" && row.Side != "OVER" {
				continue
			}
			if badge := cardSplitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook); badge != nil {
				split.total = badge
			}
		}
		out[row.GameID] = split
	}
	return out
}

func favoredSpreadTeam(card board.GameCard) string {
	spread := card.Lines.Spread
	if spread == nil {
		return ""
	}
	if spread.HomeLine != "" && strings.HasPrefix(spread.HomeLine, "-") {
		return card.Home
	}
	if spread.AwayLine != "" {
		return card.Away
	}
	if spread.HomeLine != "" {
		return card.Home
	}
	return ""
}

// pickGameCardView maps one slate card to the template's fields.
func pickGameCardView(slipID int64, card board.GameCard, state pickState) PickGameCardView {
	open := state.OpenGame(card.ID)
	return PickGameCardView{
		SlipID:          slipID,
		ID:              card.ID,
		Matchup:         card.Matchup,
		Venue:           card.Venue,
		Weather:         gameWeatherSummary(card),
		Away:            card.Away,
		Home:            card.Home,
		AwayLogo:        card.AwayLogo,
		HomeLogo:        card.HomeLogo,
		KickoffISO:      kickoffISO(card.Kickoff),
		KickoffFallback: kickoffFallback(card.Kickoff),
		Spread:          spreadSummary(card),
		SpreadTeam:      favoredSpreadTeam(card),
		Total:           totalSummary(card),
		Props:           card.Props,
		HasProps:        card.HasProps,
		Unloaded:        card.Unloaded,
		Href:            open.ResultsURL(slipID),
		PushURL:         open.PageURL(slipID),
		Signals:         gameSignalChips(slipID, card, state),
		Active:          state.GameID == card.ID,
	}
}

// gameSignalChips links one card's non-zero signal counts to the Signals
// screen with that game already selected. A zero count shows nothing, and Good
// Price never appears on a card because it is a price call.
func gameSignalChips(slipID int64, card board.GameCard, state pickState) []PickChip {
	chips := make([]PickChip, 0, 2)
	for _, signal := range board.SignalFilters {
		var count int
		switch signal {
		case board.SignalEV:
			count = card.EVCount
		case board.SignalStats:
			count = card.StatsCount
		default:
			continue
		}
		if count == 0 {
			continue
		}
		target := signalsState{pick: state, Signal: signal}.WithGame(card.ID).PageURL(slipID)
		chips = append(chips, PickChip{
			Value:   string(signal),
			Label:   signal.Label(),
			Href:    target,
			PushURL: target,
			Count:   count,
		})
	}
	return chips
}

// gameWeatherSummary formats a compact dome/weather badge with an emoji.
func gameWeatherSummary(card board.GameCard) string {
	if card.Indoor {
		return "🏟️ Dome"
	}
	var emoji string
	switch {
	case card.PrecipIN != nil && *card.PrecipIN > 0:
		if card.TempF != nil && *card.TempF <= 32 {
			emoji = "❄️"
		} else {
			emoji = "🌧️"
		}
	case (card.WindMPH != nil && *card.WindMPH >= 15) || (card.WindGustMPH != nil && *card.WindGustMPH >= 25):
		emoji = "💨"
	case card.TempF != nil && *card.TempF <= 32:
		emoji = "🥶"
	case card.TempF != nil:
		emoji = "☀️"
	}
	var parts []string
	if card.TempF != nil {
		parts = append(parts, fmt.Sprintf("%.0f°F", *card.TempF))
	}
	if card.WindMPH != nil && *card.WindMPH >= 5 {
		parts = append(parts, fmt.Sprintf("%.0f mph", *card.WindMPH))
	}
	metrics := strings.Join(parts, " · ")
	if emoji != "" && metrics != "" {
		return emoji + " " + metrics
	}
	if emoji != "" {
		return emoji
	}
	return metrics
}

// spreadSummary prints the favored side of the spread (or the available side
// when only one is stored) as a line with no price.
func spreadSummary(card board.GameCard) string {
	spread := card.Lines.Spread
	if spread == nil {
		return ""
	}
	if spread.HomeLine != "" && strings.HasPrefix(spread.HomeLine, "-") {
		return card.Home + " " + spread.HomeLine
	}
	if spread.AwayLine != "" {
		return card.Away + " " + spread.AwayLine
	}
	if spread.HomeLine != "" {
		return card.Home + " " + spread.HomeLine
	}
	return ""
}

// totalSummary prints the over/under total line without redundant -110 juice.
func totalSummary(card board.GameCard) string {
	total := card.Lines.Total
	if total == nil {
		return ""
	}
	if total.Line != "" {
		return "O/U " + total.Line
	}
	return "O/U"
}

// kickoffISO is the UTC value a time element carries.
func kickoffISO(kickoff time.Time) string {
	if kickoff.IsZero() {
		return ""
	}
	return kickoff.UTC().Format(timeRFC3339)
}

// eastern is the zone the server's no-JavaScript fallback reads in.
var eastern = loadEastern()

func loadEastern() *time.Location {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.UTC
	}
	return location
}

// kickoffFallback is the neutral ET time the server renders before app.js
// replaces it with the reader's local zone.
func kickoffFallback(kickoff time.Time) string {
	if kickoff.IsZero() {
		return ""
	}
	return kickoff.In(eastern).Format("Mon 3:04 PM") + " ET"
}

// signalChips builds plain links to the Signals screen from non-zero signal
// and Promising Picks story counts, carrying the board's kept state without
// its open game. Zero-count signals are omitted.
func signalChips(
	slipID int64,
	counts map[board.SignalFilter]int,
	storyCounts map[signals.StoryKind]int,
	state pickState,
) []PickChip {
	chips := make([]PickChip, 0, len(signals.StoryOrder)+2)
	if n := counts[board.SignalStats]; n > 0 {
		next := signalsState{pick: state, Signal: board.SignalStats}.normalized()
		target := next.PageURL(slipID)
		chips = append(chips, PickChip{
			Value:   string(board.SignalStats),
			Label:   board.SignalStats.Label(),
			Href:    target,
			PushURL: target,
			Count:   n,
			Active:  true,
		})
		for _, kind := range signals.StoryOrder {
			sn := storyCounts[kind]
			if sn == 0 {
				continue
			}
			storyState := signalsState{pick: state, Signal: board.SignalStats, Story: kind}.normalized()
			storyURL := storyState.PageURL(slipID)
			chips = append(chips, PickChip{
				Value:   "story:" + string(kind),
				Label:   signals.StoryLabel(kind),
				Href:    storyURL,
				PushURL: storyURL,
				Count:   sn,
			})
		}
	}
	if n := counts[board.SignalEV]; n > 0 {
		next := signalsState{pick: state, Signal: board.SignalEV}.normalized()
		target := next.PageURL(slipID)
		chips = append(chips, PickChip{
			Value:   string(board.SignalEV),
			Label:   board.SignalEV.Label(),
			Href:    target,
			PushURL: target,
			Count:   n,
		})
	}
	return chips
}

// windowChips builds the kickoff-window filter links.
func windowChips(slipID int64, counts map[board.Window]int, state pickState) []PickChip {
	anyTime := state.With(fieldWindow, "")
	chips := []PickChip{{
		Value:   "",
		Label:   "Any time",
		Href:    anyTime.ResultsURL(slipID),
		PushURL: anyTime.PageURL(slipID),
		Active:  state.Window == "",
	}}
	for _, window := range board.Windows {
		if counts[window] == 0 && state.Window != window {
			continue
		}
		next := state.With(fieldWindow, string(window))
		chips = append(chips, PickChip{
			Value:   string(window),
			Label:   window.Label(),
			Href:    next.ResultsURL(slipID),
			PushURL: next.PageURL(slipID),
			Count:   counts[window],
			Active:  state.Window == window,
		})
	}
	return chips
}

// slateHref is the slate's own refresh URL. The element includes the search
// form's current values, so a tab or sort swap reaches the slate too.
func slateHref(slipID int64) string {
	return fmt.Sprintf("/slips/%d/pick/slate", slipID)
}

// weekTeams lists the teams playing in a week.
func weekTeams(games []db.Game) []string {
	seen := make(map[string]bool, len(games)*2)
	teams := make([]string, 0, len(games)*2)
	for _, game := range games {
		for _, team := range []string{game.AwayTeam, game.HomeTeam} {
			if team == "" || seen[team] {
				continue
			}
			seen[team] = true
			teams = append(teams, team)
		}
	}
	return teams
}

// intFromString reads an integer, defaulting to zero.

func boardRowPlayerIDs(gameID string, rows []board.Row) []string {
	seen := make(map[string]struct{})
	var ids []string
	for _, row := range rows {
		if row.GameID != gameID || row.PlayerID == "" {
			continue
		}
		if _, ok := seen[row.PlayerID]; ok {
			continue
		}
		seen[row.PlayerID] = struct{}{}
		ids = append(ids, row.PlayerID)
	}
	return ids
}

// boardSignalsFromPreloaded builds board.BoardSignals from already-loaded
// roster, team EPA, and player usage maps without querying SQLite.
func boardSignalsFromPreloaded(
	legs []db.Leg,
	rosters []db.RosterPlayer,
	teamEPA map[string]*analyzer.TeamDefenseProfile,
	playerUsage map[string]*analyzer.PlayerUsage,
) board.BoardSignals {
	slipLegs := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		slipLegs = append(slipLegs, analyzer.LegFromDB(leg, ""))
	}
	positionByID := make(map[string]string, len(rosters))
	for _, player := range rosters {
		if player.Position != "" {
			positionByID[player.AthleteID] = db.NormalizePosition(player.Position)
		}
	}
	for i := range slipLegs {
		if slipLegs[i].Position == "" && slipLegs[i].PlayerID != "" {
			slipLegs[i].Position = positionByID[slipLegs[i].PlayerID]
		}
	}
	signals := board.BoardSignals{
		TeamEPA:  teamEPA,
		SlipLegs: slipLegs,
	}
	if len(playerUsage) > 0 {
		signals.PlayerUsage = playerUsage
	}
	return signals
}

// boardSignalsForGame loads optional nflverse team EPA, player usage, game
// injuries, and open-slip legs for one game's pick board. Missing or stale
// nflverse data fails soft with nil maps.
func (h *pickHandlers) boardSignalsForGame(
	ctx context.Context,
	weekID int64,
	game db.Game,
	legs []db.Leg,
	playerIDs []string,
) board.BoardSignals {
	var rosters []db.RosterPlayer
	if loaded, err := h.deps.Store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam}); err == nil {
		rosters = loaded
	}
	teamEPA, playerUsage := analyzer.LoadGameSignals(ctx, h.deps.Store, h.deps.now(), weekID, playerIDs)
	return boardSignalsFromPreloaded(legs, rosters, teamEPA, playerUsage)
}

func (h *pickHandlers) loadBoardSignalsForRows(
	ctx context.Context,
	now time.Time,
	weekID int64,
	games []db.Game,
	rows []board.Row,
) (map[string]analyzer.Game, map[string]analyzer.PlayerStats) {
	playerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.PlayerID != "" {
			playerIDs = append(playerIDs, row.PlayerID)
		}
	}
	return analyzer.LoadBoardSignals(ctx, h.deps.Store, now, weekID, games, playerIDs)
}

func gameGradeBadgeClass(tag string) string {
	return priceTagClass(analyzer.PriceTag(tag))
}

// pickStarterShelfView builds a Quick Picks shelf for the pick board's
// empty-slate and single-game surfaces. It reuses the deterministic starter
// engine with the viewer's open-slot cap, Co-Op/Versus rules, and any active
// Boost goal, and wires each card's batch-add form to refresh #pick-body so
// the dock and tray pick up the added legs immediately.
func (h *pickHandlers) pickStarterShelfView(
	slip db.Slip,
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
	sameGameOnly bool,
	lockedGameID string,
	maxBases int,
) *StarterShelfView {
	if len(games) == 0 || len(rows) == 0 || len(boardGames) == 0 || remainingSlots < 2 {
		return nil
	}
	opts := starterOptionsForSlip(slip, remainingSlots, analyzerLegsForSlip(legs, nil), boost)
	opts.MaxBases = maxBases
	opts.SameGameOnly = sameGameOnly
	opts.LockedGameID = lockedGameID
	bases := h.deps.Board.LoadStarterBases(board.StarterRequest{
		WeekID:   slip.WeekID,
		HomeBook: homeBook,
		Now:      now,
		Rows:     rows,
		Games:    boardGames,
		Options:  opts,
	})
	if len(bases) == 0 {
		return nil
	}
	shelf := starterShelfView(bases, slip, games, homeBook, remainingSlots, boost)
	shelf.BoardURL = ""
	shelf.PostURL = fmt.Sprintf("/slips/%d/legs/batch", slip.ID)
	shelf.From = "board"
	shelf.ReturnURL = pickFromURL(slip.ID, lockedGameID)
	shelf.Include = "#pick-state"
	shelf.HxTarget = "#pick-body"
	shelf.HxSwap = "outerHTML"
	shelf.ActionLabel = "Add"
	return shelf
}

// pickGameStarterHighlightsForID looks up gameID in the slip's loaded games
// and builds its single-game Quick Picks shelf.
func (h *pickHandlers) pickGameStarterHighlightsForID(
	slip db.Slip,
	games []db.Game,
	gameID string,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
) (HighlightsView, bool) {
	for _, game := range games {
		if game.ID != gameID {
			continue
		}
		view := h.pickGameStarterHighlights(
			slip,
			game,
			rows,
			boardGames,
			legs,
			homeBook,
			now,
			remainingSlots,
			boost,
		)
		if view.Starter == nil {
			return HighlightsView{}, false
		}
		return view, true
	}
	return HighlightsView{}, false
}

// pickGameStarterHighlights scopes Quick Picks to one open game on the pick
// detail so same-game styles surface without importing another game's legs.
func (h *pickHandlers) pickGameStarterHighlights(
	slip db.Slip,
	game db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	legs []db.Leg,
	homeBook string,
	now time.Time,
	remainingSlots int,
	boost board.BoostGoal,
) HighlightsView {
	gameRows := starterRowsForGame(rows, game.ID)
	shelf := h.pickStarterShelfView(
		slip,
		[]db.Game{game},
		gameRows,
		boardGames,
		legs,
		homeBook,
		now,
		remainingSlots,
		boost,
		true,
		game.ID,
		2,
	)
	return HighlightsView{
		SlipID:    slip.ID,
		FromBoard: true,
		GameID:    game.ID,
		Starter:   shelf,
	}
}

func starterRowsForGame(rows []board.Row, gameID string) []board.Row {
	out := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if row.GameID == gameID {
			out = append(out, row)
		}
	}
	return out
}

func gameHighlightsView(
	slip db.Slip,
	game db.Game,
	gameID string,
	rows []board.Row,
	remainingSlots int,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	slipLegs []analyzer.Leg,
	riskMode board.RiskMode,
	boost board.BoostGoal,
) HighlightsView {
	if !slip.Status.IsEditable() || remainingSlots <= 0 || len(rows) == 0 || len(boardGames) == 0 {
		return HighlightsView{}
	}
	fullSlate := boostNeedsFullSlate(boost) && boost.NormalizedType() != board.BoostSGP
	var candidateRows []board.Row
	for _, row := range rows {
		if row.IsAlt {
			continue
		}
		if fullSlate || row.GameID == gameID {
			candidateRows = append(candidateRows, row)
		}
	}
	if len(candidateRows) == 0 {
		return HighlightsView{}
	}
	sameGameOnly := true
	targetLegs := 0
	if boostNeedsFullSlate(boost) {
		sameGameOnly = boost.NormalizedType() == board.BoostSGP
		targetLegs = boostSuggestionTargetLegs(boost)
	}
	minHitPct, maxHitPct, _, _ := versusRuleBounds(slip)
	set := board.Suggestions(candidateRows, boardGames, boardStats, board.SuggestionOptions{
		TargetLegs:    targetLegs,
		MaxLegs:       3,
		MaxParlays:    1,
		SameGameOnly:  sameGameOnly,
		ExcludePicked: true,
		RiskMode:      riskMode,
		SlipLegs:      slipLegs,
		MinHitPct:     minHitPct,
		MaxHitPct:     maxHitPct,
		Boost:         boostGoalPtr(boost),
	})
	view := highlightsView(
		set,
		remainingSlots,
		homeBook,
		slip.ID,
		pickFromURL(slip.ID, gameID),
		len(slipLegs) > 0,
		riskMode,
		targetLegs,
		gameID,
		boost,
		[]db.Game{game},
	)
	view.SlipID = slip.ID
	view.FromBoard = true
	return view
}
