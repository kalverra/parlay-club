package web

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// PickDetailView is the open game's pinned header, its tab bar, and the rows
// of the active tab. The Lines tab holds the game lines and the team totals; a
// prop tab holds one card per player with that player's lines.
type PickDetailView struct {
	SlipID                int64
	GameID                string
	Matchup               string
	Away                  string
	Home                  string
	AwayLogo              string
	HomeLogo              string
	Venue                 string
	KickoffISO            string
	KickoffFallback       string
	GroupBy               string
	Category              string
	TeamFilter            string
	Sort                  string
	CategoryLabel         string
	RefreshURL            string
	CanRefresh            bool
	OOB                   bool
	State                 pickState
	StateFields           []PickHiddenField
	BackHref              string
	BackPushURL           string
	Groups                []PickChip
	Teams                 []PickChip
	Tabs                  []PickChip
	Sorts                 []PickChip
	FiltersSummary        string
	FiltersActive         bool
	FlatSection           bool
	Unloaded              bool
	IsVersus              bool
	LegsPerMember         int
	RulesSummary          string
	ChanceRule            string
	HideIneligible        bool
	HideIneligibleHref    string
	HideIneligiblePushURL string
	PromisingCount        int
	PromisingOnly         bool
	PromisingHref         string
	PromisingPushURL      string
	Shelf                 *FeaturedShelfView
	Sections              []PickDetailSectionView
	Empty                 bool
}

// PickDetailSectionView is one grouped section in the open game's detail.
type PickDetailSectionView struct {
	Key           string
	Label         string
	Badge         string
	BadgeClass    string
	Count         int
	IsMarketTable bool
	IsOU          bool
	OpenByDefault bool
	Lines         []PickLineGroupView
	Players       []PickPlayerView
	Options       []PickRowView
}

// PickAltGroupView is one alternate line rung (or 2+/3+ TD tier) tucked under
// a player's primary line group.
type PickAltGroupView struct {
	Label      string
	IsOU       bool
	SharedLine string
	Options    []PickRowView
}

// PickLineGroupView is one line and the sides a person can pick from it.
type PickLineGroupView struct {
	ID          string
	Label       string
	IsOU        bool
	MarketRow   bool
	PlayerName  string
	Initials    string
	HeadshotURL string
	Jersey      string
	Position    string
	Team        string
	TeamLogo    string
	// Visual is the row's identity picture: a player's portrait in a ring of
	// their team color with the jersey number on a prop row, and the team's or
	// matchup's logo beside the label of a game-line row.
	Visual         LegVisual
	SharedLine     string
	SplitLine      *SplitLineParts
	AltToggleLabel string
	Options        []PickRowView
	Alts           []PickAltGroupView
	PickedAlt      *PickRowView
}

// PickPlayerView is one player's card in a prop tab. A player's markets share
// the card, so Receiving Yards and Receptions sit together.
type PickPlayerView struct {
	Name        string
	Initials    string
	HeadshotURL string
	Jersey      string
	Position    string
	Team        string
	TeamLogo    string
	Visual      LegVisual
	Lines       []PickLineGroupView
}

func (h *pickHandlers) buildPickDetail(
	ctx context.Context,
	slip db.Slip,
	game db.Game,
	card board.GameCard,
	rows []board.Row,
	legs []db.Leg,
	mine []db.Leg,
	state pickState,
	now time.Time,
	atLimit bool,
	remainingSlots int,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	preloadedSignals *board.BoardSignals,
) PickDetailView {
	var signals board.BoardSignals
	if preloadedSignals != nil {
		signals = *preloadedSignals
	} else {
		dbStart := time.Now()
		signals = h.boardSignalsForGame(ctx, slip.WeekID, game, legs, boardRowPlayerIDs(game.ID, rows))
		AddDBTiming(ctx, time.Since(dbStart))
	}

	boardStart := time.Now()
	detailRows := rows
	if state.Eligible && pickEligibleAllowed(slip) && slip.Status.IsEditable() {
		detailRows = filterIneligibleRows(rows, slip)
	}
	promisingCount := 0
	if slip.Status.IsEditable() {
		for _, row := range detailRows {
			if row.Picked == 0 && row.HasStatsEdge {
				promisingCount++
			}
		}
	}
	promisingOnly := state.Promising && slip.Status.IsEditable()
	if promisingOnly {
		filtered := make([]board.Row, 0, promisingCount)
		for _, row := range detailRows {
			if row.HasStatsEdge {
				filtered = append(filtered, row)
			}
		}
		detailRows = filtered
	}
	detailState := state
	detailState.Promising = promisingOnly
	model := board.Detail(game, detailRows, board.Query{
		GroupBy:  detailState.GroupBy,
		Category: detailState.Category,
		Team:     detailState.Team,
		Sort:     detailState.Sort,
		Now:      now,
		Signals:  signals,
	})
	detail := pickDetailView(
		slip.ID,
		model,
		detailState,
		atLimit,
		card.Unloaded,
		slip.Status.IsEditable(),
		homeBook,
	)
	detail.CanRefresh = slip.Status.IsEditable()
	detail.PromisingCount = promisingCount
	detail.PromisingOnly = promisingOnly
	if slip.Status.IsEditable() && (promisingCount > 0 || promisingOnly) {
		toggle := detailState
		toggle.GameID = game.ID
		if promisingOnly {
			toggle.Promising = false
		} else {
			toggle.Promising = true
		}
		detail.PromisingHref = toggle.DetailURL(slip.ID)
		detail.PromisingPushURL = toggle.PageURL(slip.ID)
	}
	applyVersusDetailMeta(&detail, slip, rows, detailState)
	if detailState.Category == "" && !promisingOnly {
		detail.Shelf = h.pickDetailFeaturedShelf(
			slip,
			game,
			rows,
			legs,
			mine,
			boardGames,
			boardStats,
			homeBook,
			now,
			remainingSlots,
			detailState,
		)
	}
	AddBoardTiming(ctx, time.Since(boardStart))
	return detail
}

// pickDetailFeaturedShelf mounts the Game shelf at the top of #pick-detail.
func (h *pickHandlers) pickDetailFeaturedShelf(
	slip db.Slip,
	game db.Game,
	rows []board.Row,
	legs, mine []db.Leg,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	homeBook string,
	now time.Time,
	remainingSlots int,
	state pickState,
) *FeaturedShelfView {
	if !slip.Status.IsEditable() || remainingSlots <= 0 {
		return nil
	}
	shelfState := state
	shelfState.GameID = game.ID
	return buildFeaturedGameShelf(featuredShelfInput{
		Slip: slip,
		View: &slips.View{
			Slip:    slip,
			Mine:    mine,
			Visible: legs,
		},
		Games:          []db.Game{game},
		Rows:           rows,
		BoardGames:     boardGames,
		BoardStats:     boardStats,
		HomeBook:       homeBook,
		Now:            now,
		RemainingSlots: remainingSlots,
		RiskMode:       state.riskMode(),
		Boost:          state.Boost,
		GameID:         game.ID,
		State:          shelfState,
	}, h.featuredStarterLoader())
}

// pickDetailView maps one game's detail model to the template's fields. The
// links keep the resolved tab and sort, so changing one keeps the other.
func pickDetailView(
	slipID int64,
	model board.GameDetail,
	state pickState,
	atLimit bool,
	unloaded bool,
	canRefresh bool,
	homeBook string,
) PickDetailView {
	activeCategory := state.Category
	if activeCategory == board.CategoryTeamTotals {
		activeCategory = board.CategoryLines
	}

	linkState := state
	linkState.GameID = model.Game.ID
	linkState.Category = activeCategory
	linkState.Team = model.Team
	linkState.Sort = model.Sort

	backState := state.Back()
	view := PickDetailView{
		SlipID:          slipID,
		GameID:          model.Game.ID,
		Matchup:         model.Game.Matchup,
		Away:            model.Game.Away,
		Home:            model.Game.Home,
		AwayLogo:        model.Game.AwayLogo,
		HomeLogo:        model.Game.HomeLogo,
		Venue:           model.Game.Venue,
		KickoffISO:      kickoffISO(model.Game.Kickoff),
		KickoffFallback: kickoffFallback(model.Game.Kickoff),
		GroupBy:         string(model.GroupBy),
		Category:        string(activeCategory),
		TeamFilter:      model.Team,
		Sort:            string(model.Sort),
		State:           linkState,
		StateFields:     linkState.HiddenFields(),
		RefreshURL:      linkState.DetailURL(slipID),
		BackHref:        backState.ResultsURL(slipID),
		BackPushURL:     backState.PageURL(slipID),
		FlatSection:     model.GroupBy == board.GroupByCategory && activeCategory != "" && len(model.Sections) == 1,
		Unloaded:        unloaded,
	}
	if activeCategory != "" {
		view.CategoryLabel = activeCategory.Label()
	}
	for _, option := range board.DetailGroupBys {
		view.Groups = append(view.Groups, detailChip(
			slipID, linkState, fieldGroup, string(option), option.Label(), 0, option == model.GroupBy))
	}
	if model.Game.Away != "" && model.Game.Home != "" {
		view.Teams = []PickChip{
			detailChip(slipID, linkState, fieldTeam, "", "All", 0, model.Team == ""),
			detailChip(
				slipID,
				linkState,
				fieldTeam,
				model.Game.Away,
				model.Game.Away,
				0,
				model.Team == model.Game.Away,
			),
			detailChip(
				slipID,
				linkState,
				fieldTeam,
				model.Game.Home,
				model.Game.Home,
				0,
				model.Team == model.Game.Home,
			),
		}
	}
	totalCount := 0
	for _, tab := range model.Tabs {
		totalCount += tab.Count
	}
	view.Tabs = append(view.Tabs, detailChip(
		slipID, linkState, fieldCat, "", "All", totalCount, activeCategory == ""))
	for _, tab := range model.Tabs {
		view.Tabs = append(view.Tabs, detailChip(
			slipID, linkState, fieldCat, string(tab.Category), tab.Label, tab.Count, tab.Category == activeCategory))
	}
	for _, option := range board.DetailSorts {
		if model.GroupBy == board.GroupByGrade && option == board.SortGrade {
			continue
		}
		if !canRefresh && option == board.SortHit {
			continue
		}
		view.Sorts = append(view.Sorts, detailChip(
			slipID, linkState, fieldSort, string(option), option.Label(), 0, option == model.Sort))
	}
	view.FiltersSummary, view.FiltersActive = detailFilterSummary(view, model)

	var pickedByLine map[string]int64
	var pickedCountByLine map[string]int
	if model.GroupBy == board.GroupByGrade {
		pickedByLine = make(map[string]int64)
		pickedCountByLine = make(map[string]int)
		for _, sec := range model.Sections {
			for _, row := range sec.Options {
				if row.Picked != 0 {
					key := row.PlayerID + "|" + board.LineKey(row.Market, row.Team, row.PlayerName, row.Line)
					pickedByLine[key] = row.Picked
					pickedCountByLine[key]++
				}
			}
		}
	}
	for i, sec := range model.Sections {
		isMarketTable := sec.Market != ""
		secView := PickDetailSectionView{
			Key:           sec.Key,
			Label:         sec.Label,
			Badge:         sec.Badge,
			Count:         sec.Count,
			IsMarketTable: isMarketTable,
			IsOU:          isMarketTable && sec.Market != "ANYTIME_TD",
			OpenByDefault: activeCategory != "" || i < 2,
		}
		if sec.Badge != "" {
			secView.BadgeClass = gameGradeBadgeClass(sec.Badge)
		}
		for _, group := range sec.Lines {
			lineView := pickLineGroupView(
				slipID, group, atLimit, linkState, isMarketTable, canRefresh, homeBook,
			)
			if isMarketTable {
				attachMarketRowMeta(&lineView, group, model.Game)
			}
			attachLineGroupVisuals(&lineView, group, model.Game)
			secView.Lines = append(secView.Lines, lineView)
		}
		for _, player := range sec.Players {
			secView.Players = append(
				secView.Players,
				pickPlayerView(slipID, player, model.Game, atLimit, linkState, canRefresh, homeBook),
			)
		}
		for _, row := range sec.Options {
			option := pickRowView(slipID, row, atLimit, linkState, canRefresh, homeBook)
			option.FromDetail = model.GroupBy == board.GroupByGrade
			attachOptionVisual(&option, model.Game)
			if option.PickID == 0 && model.GroupBy == board.GroupByGrade {
				key := row.PlayerID + "|" + board.LineKey(row.Market, row.Team, row.PlayerName, row.Line)
				if pickedCountByLine[key] == 1 {
					option.UpdateID = pickedByLine[key]
				}
			}
			secView.Options = append(secView.Options, option)
		}
		view.Sections = append(view.Sections, secView)
	}

	view.Empty = len(view.Sections) == 0
	return view
}

// detailFilterSummary names the active secondary filters in one compact line
// and reports whether any differ from the defaults (all teams, Market grouping,
// Popular sort). Both the parts and the highlight flag come from the applied
// query state so they cannot disagree when a chip list omits an option.
func detailFilterSummary(view PickDetailView, model board.GameDetail) (string, bool) {
	parts := make([]string, 0, 3)
	if model.Team != "" {
		parts = append(parts, chipLabelFor(view.Teams, model.Team, model.Team))
	}
	parts = append(
		parts,
		chipLabelFor(view.Groups, string(model.GroupBy), model.GroupBy.Label()),
		chipLabelFor(view.Sorts, string(model.Sort), model.Sort.Label()),
	)
	active := model.Team != "" ||
		model.GroupBy != board.GroupByCategory ||
		model.Sort != board.SortPopular
	return strings.Join(parts, " · "), active
}

// chipLabelFor finds a chip's label by value, falling back when the chip list
// omits that option.
func chipLabelFor(chips []PickChip, value, fallback string) string {
	for _, chip := range chips {
		if chip.Value == value {
			return chip.Label
		}
	}
	return fallback
}

func attachMarketRowMeta(view *PickLineGroupView, group board.LineGroup, game board.GameCard) {
	view.MarketRow = true
	view.PlayerName = group.Player
	view.Initials = Initials(group.Player)
	view.HeadshotURL = group.HeadshotURL
	view.Jersey = group.Jersey
	view.Position = group.Position
	view.Team = group.Team
	view.TeamLogo = teamLogoForGame(group.Team, game)
	view.Visual = PlayerLegVisual(group.Player, group.HeadshotURL, group.Jersey, group.Team, game)
	for i := range view.Options {
		view.Options[i].FromMarket = true
	}
	if view.PickedAlt != nil {
		view.PickedAlt.FromMarket = true
	}
	for i := range view.Alts {
		for j := range view.Alts[i].Options {
			view.Alts[i].Options[j].FromMarket = true
		}
	}
}

func pickPlayerView(
	slipID int64,
	player board.PlayerGroup,
	game board.GameCard,
	atLimit bool,
	linkState pickState,
	canRefresh bool,
	homeBook string,
) PickPlayerView {
	card := PickPlayerView{
		Name:        player.Name,
		Initials:    Initials(player.Name),
		HeadshotURL: player.HeadshotURL,
		Jersey:      player.Jersey,
		Position:    player.Position,
		Team:        player.Team,
		TeamLogo:    teamLogoForGame(player.Team, game),
		Visual: PlayerLegVisual(
			player.Name, player.HeadshotURL, player.Jersey, player.Team, game,
		),
	}
	for _, group := range player.Lines {
		card.Lines = append(
			card.Lines,
			pickLineGroupView(slipID, group, atLimit, linkState, true, canRefresh, homeBook),
		)
	}
	return card
}

// teamLogoForGame resolves a player's team logo from the game's away/home team.
func teamLogoForGame(team string, game board.GameCard) string {
	switch {
	case team == "":
		return ""
	case strings.EqualFold(team, game.Away):
		return game.AwayLogo
	case strings.EqualFold(team, game.Home):
		return game.HomeLogo
	default:
		return ""
	}
}

// detailChip builds one tab or sort link for the open game's detail.
func detailChip(
	slipID int64,
	state pickState,
	field pickField,
	value, label string,
	count int,
	active bool,
) PickChip {
	next := state.With(field, value)
	return PickChip{
		Value:   value,
		Label:   label,
		Href:    next.DetailURL(slipID),
		PushURL: next.PageURL(slipID),
		Count:   count,
		Active:  active,
	}
}

// countPickedGroupLegs returns the ID of the last picked leg in the group,
// primary or alt, and how many legs are picked.
func countPickedGroupLegs(group board.LineGroup) (int64, int) {
	var pickedID int64
	picked := 0
	for _, row := range group.Options {
		if row.Picked != 0 {
			pickedID = row.Picked
			picked++
		}
	}
	for _, altGroup := range group.Alts {
		for _, row := range altGroup.Options {
			if row.Picked != 0 {
				pickedID = row.Picked
				picked++
			}
		}
	}
	return pickedID, picked
}

// pickAltGroupViews maps a group's tucked alt rungs to the template. When the
// slip holds exactly one leg in the group, unpicked rungs swap that leg.
func pickAltGroupViews(
	slipID int64,
	alts []board.LineGroup,
	atLimit bool,
	state pickState,
	prop bool,
	canRefresh bool,
	homeBook string,
	pickedID int64,
	picked int,
) []PickAltGroupView {
	out := make([]PickAltGroupView, 0, len(alts))
	for _, altGroup := range alts {
		altView := PickAltGroupView{Label: lineGroupLabel(altGroup)}
		for _, row := range altGroup.Options {
			option := pickRowView(slipID, row, atLimit, state, canRefresh, homeBook)
			if option.PickID == 0 && picked == 1 {
				option.UpdateID = pickedID
			}
			if prop || row.IsAlt {
				option.Text = propOptionText(row)
			}
			altView.Options = append(altView.Options, option)
		}
		if len(altView.Options) == 2 {
			altView.IsOU, altView.SharedLine = overUnderPair(
				altView.Options[0].Side, altView.Options[0].Line,
				altView.Options[1].Side, altView.Options[1].Line,
			)
		}
		out = append(out, altView)
	}
	return out
}

// pickLineGroupView maps one line's sides to the template. A prop line shows a
// short option such as "Over 245.5" because the player card already says whose
// line it is. When one side is picked, the other side's button updates that leg
// through PUT instead of adding a second one.
func pickLineGroupView(
	slipID int64,
	group board.LineGroup,
	atLimit bool,
	state pickState,
	prop bool,
	canRefresh bool,
	homeBook string,
) PickLineGroupView {
	view := PickLineGroupView{Label: lineGroupLabel(group), ID: lineGroupID(group)}
	pickedID, picked := countPickedGroupLegs(group)
	for _, row := range group.Options {
		option := pickRowView(slipID, row, atLimit, state, canRefresh, homeBook)
		if option.PickID == 0 && picked == 1 {
			option.UpdateID = pickedID
		}
		if prop {
			option.Text = propOptionText(row)
		}
		view.Options = append(view.Options, option)
	}
	if len(view.Options) == 2 {
		view.IsOU, view.SharedLine = overUnderPair(
			view.Options[0].Side, view.Options[0].Line,
			view.Options[1].Side, view.Options[1].Line,
		)
	}
	if view.IsOU {
		for _, opt := range view.Options {
			if opt.PickID != 0 && opt.SplitLine != nil {
				view.SplitLine = opt.SplitLine
				break
			}
		}
		if view.SplitLine == nil {
			for _, opt := range view.Options {
				if opt.SplitLine != nil {
					view.SplitLine = opt.SplitLine
					break
				}
			}
		}
	}
	view.Alts = pickAltGroupViews(
		slipID, group.Alts, atLimit, state, prop, canRefresh, homeBook, pickedID, picked,
	)
	view.AltToggleLabel = altToggleLabel(group.Market, len(view.Alts))
	if group.PickedAlt != nil {
		pickedAlt := pickRowView(slipID, *group.PickedAlt, atLimit, state, canRefresh, homeBook)
		pickedAlt.Text = propOptionText(*group.PickedAlt)
		view.PickedAlt = &pickedAlt
	}
	return view
}

// lineGroupLabel names a line above its sides. A team total reads with its team
// so the Lines tab does not show two anonymous totals.
func lineGroupLabel(group board.LineGroup) string {
	if group.Market == "TEAM_TOTAL" && group.Team != "" {
		return group.Team + " team total"
	}
	return group.Label
}

// propOptionText is a prop side's short label inside a player card.
func propOptionText(row board.Row) string {
	if row.Market == "ANYTIME_TD" || row.Side == "YES" {
		if tier := db.MultiTDLabel(row.Line); tier != "" {
			return tier
		}
		return "Yes"
	}
	text := titleSide(row.Side)
	if row.Line != nil {
		text += " " + formatFloat(*row.Line)
	}
	return text
}

// pickLineID is the DOM id of one line's pair row. The swap sheet targets it so
// an update swaps that row and nothing else.
func pickLineID(gameID, market, team, player string, line *float64) string {
	key := gameID + "|" + board.LineKey(market, team, player, line)
	slug := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '-'
		}
	}, key)
	return "pick-line-" + slug
}

// lineGroupID is the DOM id of a line group. A player who only has alt rungs
// has no primary options, so the id falls back to the first alt's game.
func lineGroupID(group board.LineGroup) string {
	var gameID string
	switch {
	case len(group.Options) > 0:
		gameID = group.Options[0].GameID
	case len(group.Alts) > 0 && len(group.Alts[0].Options) > 0:
		gameID = group.Alts[0].Options[0].GameID
	default:
		return ""
	}
	return pickLineID(gameID, group.Market, group.Team, group.Player, group.Line)
}

// altToggleLabel is the text on the alt drawer's disclosure toggle.
func altToggleLabel(market string, n int) string {
	if n == 0 {
		return ""
	}
	if market == "ANYTIME_TD" {
		return "2+ / 3+ TDs"
	}
	return fmt.Sprintf("Alt lines (%d)", n)
}

// overUnderPair reports whether two sides are an Over/Under pair, and the line
// they share when both sides read the same one.
func overUnderPair(overSide, overLine, underSide, underLine string) (bool, string) {
	if overSide != "OVER" || underSide != "UNDER" {
		return false, ""
	}
	if overLine != "" && overLine == underLine {
		return true, overLine
	}
	return true, ""
}

// pickRowView maps a built row to the template's fields.
func pickRowView(
	slipID int64,
	row board.Row,
	atLimit bool,
	state pickState,
	canRefresh bool,
	homeBook string,
) PickRowView {
	sel := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	from := pickFromURL(slipID, row.GameID)
	priceChance := newPriceChanceView(row.Odds, row.Report.Hit)
	priceChance.HideChance = true
	priceChance.AriaLabel = priceChance.ariaLabel()
	priceChance.LiveKey = pickRowKeyParts(row.GameID, row.Market, row.Team, row.PlayerName, row.Side) + ":price"
	priceChance.PriceClass = "ui-odds shrink-0"
	splitLine := splitLineBadge(row.Market, row.DK, row.FD, row.LinesDiffer, homeBook)
	if splitLine != nil {
		splitLine.From = from
	}
	view := PickRowView{
		SlipID:             slipID,
		GameID:             row.GameID,
		Market:             row.Market,
		Team:               row.Team,
		PlayerName:         row.PlayerName,
		PlayerID:           row.PlayerID,
		Side:               row.Side,
		Odds:               row.Odds,
		Price:              formatOdds(row.Odds),
		PriceChance:        priceChance,
		Text:               row.Text,
		PickID:             row.Picked,
		AtLimit:            atLimit,
		ResearchURL:        betResearchHrefWithLine(sel, from, slipID, row.Line, row.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, from, slipID, row.Line, row.IsAlt),
		ComboWarning:       row.ComboWarning,
		SplitLine:          splitLine,
		IsAlt:              row.IsAlt,
		HasStatsEdge:       row.HasStatsEdge,
		Review:             legReviewView(row.Report, from),
	}
	view.CellText = cellText(row)
	if row.Line != nil {
		view.Line = formatFloat(*row.Line)
	}
	if row.Picked != 0 {
		if movement := unplacedMovementView(row); movement != nil {
			movement.From = from
			view.Movement = movement
			view.CanRefresh = canRefresh
		}
	}
	if atLimit && row.Picked == 0 {
		view.SwapURL = state.SwapURL(slipID, view)
	}
	returnState := state
	if returnState.GameID == "" {
		returnState.GameID = row.GameID
	}
	view.AddSheetURL = betAddSheetHref(
		sel,
		researchLineText(row.Line),
		row.Odds,
		returnState.PageURL(slipID),
		row.IsAlt,
	)
	return view
}

// cardSplitLineBadge builds the slate card's lines-only DK vs. FD note ordered
// with the viewer's home book first. The card shows no prices or chances, so
// each item carries only its book and line and Raw names just those.
func cardSplitLineBadge(market string, dk, fd *board.BookQuote, linesDiffer bool, homeBook string) *SplitLineParts {
	if !linesDiffer || dk == nil || fd == nil {
		return nil
	}
	items := []SplitLineItem{
		cardSplitLineItem("draftkings", "DK", market, dk),
		cardSplitLineItem("fanduel", "FD", market, fd),
	}
	if db.NormalizeBook(homeBook) == "fanduel" {
		items[0], items[1] = items[1], items[0]
	}
	parts := &SplitLineParts{Items: items}
	rawItems := make([]string, 0, len(items))
	for _, item := range items {
		text := item.Code
		if item.Line != "" {
			text += " " + item.Line
		}
		rawItems = append(rawItems, text)
	}
	parts.Raw = strings.Join(rawItems, " · ")
	return parts
}

func cardSplitLineItem(book, code, market string, quote *board.BookQuote) SplitLineItem {
	return SplitLineItem{
		Book: book,
		Code: code,
		Line: splitLineText(market, quote),
	}
}

// splitLineBadge builds an explicit DK vs. FD split-line note ordered with
// the viewer's homeBook first whenever both books quote different lines. Each
// book's price carries its de-vigged two-way hit chance when both sides exist.
// The row's own buttons show the primary book's line and price, so the parts
// also name the other book as the alternate a pick row can show on its own.
func splitLineBadge(market string, dk, fd *board.BookQuote, linesDiffer bool, homeBook string) *SplitLineParts {
	if !linesDiffer || dk == nil || fd == nil {
		return nil
	}
	items := []SplitLineItem{
		splitLineItem("draftkings", "DK", market, dk),
		splitLineItem("fanduel", "FD", market, fd),
	}
	if db.NormalizeBook(homeBook) == "fanduel" {
		items[0], items[1] = items[1], items[0]
	}
	parts := &SplitLineParts{Items: items}
	rawItems := make([]string, 0, len(items))
	for _, item := range items {
		text := item.Code
		if item.Line != "" {
			text += " " + item.Line
		}
		if item.PriceChance.AriaLabel != "" {
			text += " · " + item.PriceChance.AriaLabel
		}
		rawItems = append(rawItems, text)
	}
	parts.Raw = strings.Join(rawItems, " · ")
	// board.dualBookPrice prices the row from DraftKings only for a DraftKings
	// home book, and from FanDuel otherwise.
	primary := "fanduel"
	if db.NormalizeBook(homeBook) == "draftkings" {
		primary = "draftkings"
	}
	for _, item := range items {
		if item.Book != primary {
			alternate := item
			parts.Alternate = &alternate
		}
	}
	return parts
}

func splitLineItem(book, code, market string, quote *board.BookQuote) SplitLineItem {
	lineText := splitLineText(market, quote)
	hit := analyzer.HitChanceFromTwoWay(quote.Odds, quote.OppOdds)
	// A split-line comparison is dense, so the pair drops the words beside the
	// chance. The aria label still reads the whole thing.
	priceChance := newPriceChanceView(quote.Odds, hit).compact()
	rowPriceChance := priceChance.withoutChance()
	rowPriceChance.PriceClass = "ui-odds shrink-0"
	return SplitLineItem{
		Book:           book,
		Code:           code,
		Line:           lineText,
		PriceChance:    priceChance,
		RowPriceChance: rowPriceChance,
		Review:         LegReviewView{Hit: hitChanceView(hit)},
	}
}

func splitLineText(market string, quote *board.BookQuote) string {
	lineText := ""
	if quote.Line != nil {
		lineText = formatFloat(*quote.Line)
		if market == "SPREAD" && *quote.Line > 0 {
			lineText = "+" + lineText
		}
	}
	return lineText
}

// timeRFC3339 is the layout every time element uses.
const timeRFC3339 = time.RFC3339

// pickRowFromLeg shapes one option from a stored leg. It is the fallback for a
// line the board can no longer rebuild, such as a custom pick with no odds.
func pickRowFromLeg(slip db.Slip, leg db.Leg) PickRowView {
	sel := db.LegSelection(leg)
	from := pickFromURL(slip.ID, db.StringValue(leg.GameID))
	rawChance := analyzer.HitChanceFromPrice(leg.Odds)
	priceChance := newPriceChanceView(leg.Odds, rawChance)
	priceChance.LiveKey = pickRowKeyParts(
		db.StringValue(leg.GameID),
		leg.MarketType,
		db.StringValue(leg.Team),
		db.StringValue(leg.PlayerName),
		db.StringValue(leg.Side),
	) + ":price"
	priceChance.PriceClass = "ui-odds shrink-0"
	view := PickRowView{
		SlipID:             slip.ID,
		GameID:             db.StringValue(leg.GameID),
		Market:             leg.MarketType,
		Team:               db.StringValue(leg.Team),
		PlayerName:         db.StringValue(leg.PlayerName),
		PlayerID:           db.StringValue(leg.PlayerID),
		Side:               db.StringValue(leg.Side),
		Odds:               leg.Odds,
		Price:              formatOdds(leg.Odds),
		PriceChance:        priceChance,
		Text:               leg.Selection,
		PickID:             leg.ID,
		ResearchURL:        betResearchHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt),
		ResearchPreviewURL: betPreviewHrefWithLine(sel, from, slip.ID, leg.Line, leg.IsAlt),
		IsAlt:              leg.IsAlt,
	}
	if leg.Line != nil {
		view.Line = formatFloat(*leg.Line)
	}
	return view
}

func pickFromURL(slipID int64, gameID string) string {
	if gameID == "" {
		return fmt.Sprintf("/slips/%d/pick", slipID)
	}
	return fmt.Sprintf("/slips/%d/pick?game=%s", slipID, url.QueryEscape(gameID))
}

// pickPairRow rebuilds one line's row after a pick from the board, so both
// sides come back with their current picked state. picked says whether the leg
// is still on the slip; a deleted leg has no option left in the rebuilt board.
func (h *pickHandlers) pickPairRow(
	ctx context.Context,
	slip db.Slip,
	leg db.Leg,
	picked bool,
) PickLineGroupView {
	fallback := func() PickLineGroupView {
		row := pickRowFromLeg(slip, leg)
		if !picked {
			row.PickID = 0
		}
		return PickLineGroupView{
			ID: pickLineID(
				db.StringValue(leg.GameID),
				leg.MarketType,
				db.StringValue(leg.Team),
				db.StringValue(leg.PlayerName),
				leg.Line,
			),
			Options: []PickRowView{row},
		}
	}
	gameID := db.StringValue(leg.GameID)
	if gameID == "" {
		return fallback()
	}
	user, homeBook, q := h.pickViewer(ctx, board.Query{})
	now := q.Now
	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, user.ID, now, slips.GamesForReveal)
	if err != nil {
		return fallback()
	}
	loaded, err := h.deps.Board.LoadGame(ctx, board.GameRequest{
		GameID:      gameID,
		HomeBook:    homeBook,
		Mine:        picks.Mine,
		Now:         now,
		IncludeAlts: true,
		WithSignals: slip.Status.IsEditable(),
	})
	if err != nil {
		return fallback()
	}
	var playerIDs []string
	if leg.PlayerID != nil && *leg.PlayerID != "" {
		playerIDs = []string{*leg.PlayerID}
	}
	signals := h.boardSignalsForGame(ctx, slip.WeekID, loaded.Game, picks.Visible, playerIDs)
	if group, ok := board.LineGroupForLeg(loaded.Game, loaded.Rows, leg, signals); ok {
		groupView := pickLineGroupView(
			slip.ID,
			group,
			len(picks.Mine) >= pickLegLimit(slip),
			pickState{},
			isPlayerMarket(group.Market),
			slip.Status.IsEditable(),
			homeBook,
		)
		applyVersusLineGroupRules(&groupView, group, slip)
		return groupView
	}
	return fallback()
}

func (h *pickHandlers) pickMarketPairRow(ctx context.Context, slip db.Slip, leg db.Leg, picked bool) PickLineGroupView {
	view := h.pickPairRow(ctx, slip, leg, picked)
	gameID := db.StringValue(leg.GameID)
	if gameID != "" {
		if game, err := h.deps.Store.GameByID(ctx, gameID); err == nil {
			team := db.StringValue(leg.Team)
			playerName := db.StringValue(leg.PlayerName)
			var headshot, position, jersey string
			if roster, err := h.deps.Store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam}); err == nil {
				for _, rp := range roster {
					if (leg.PlayerID != nil && *leg.PlayerID != "" && rp.AthleteID == *leg.PlayerID) ||
						(strings.EqualFold(rp.FullName, playerName) && strings.EqualFold(rp.Team, team)) {
						headshot = rp.HeadshotURL
						position = rp.Position
						jersey = rp.Jersey
						break
					}
				}
			}
			gameCard := gameVisualCard(game)
			view.MarketRow = true
			view.PlayerName = playerName
			view.Initials = Initials(playerName)
			view.HeadshotURL = headshot
			view.Jersey = jersey
			view.Position = position
			view.Team = team
			view.TeamLogo = teamLogoForGame(team, gameCard)
			view.Visual = PlayerLegVisual(playerName, headshot, jersey, team, gameCard)
			for i := range view.Options {
				attachOptionVisual(&view.Options[i], gameCard)
			}
			for i := range view.Options {
				view.Options[i].FromMarket = true
			}
			if view.PickedAlt != nil {
				view.PickedAlt.FromMarket = true
			}
			for i := range view.Alts {
				for j := range view.Alts[i].Options {
					view.Alts[i].Options[j].FromMarket = true
				}
			}
		}
	}
	return view
}

// refreshViewFromRow builds the form payload to sync a drifted leg to row.
func refreshViewFromRow(row board.Row) *LegRefreshView {
	line := ""
	if row.Line != nil {
		line = formatFloat(*row.Line)
	}
	return &LegRefreshView{
		GameID:     row.GameID,
		Market:     row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
		Line:       line,
		Odds:       row.Odds,
	}
}

// sameBoardLine reports whether two legs sit on the same board line group, so a
// switch needs only that row refreshed. A leg that moves to another market,
// player, or game leaves a stale row behind, and the board needs a full refresh.
func sameBoardLine(left, right db.Leg) bool {
	return db.SameLineGroup(db.LegSelection(left), db.LegSelection(right))
}

// legsForUser returns one person's legs.
func legsForUser(legs []db.Leg, userID int64) []db.Leg {
	mine := make([]db.Leg, 0)
	for _, leg := range legs {
		if leg.UserID == userID {
			mine = append(mine, leg)
		}
	}
	return mine
}

func intFromString(raw string) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return value
}

// floatPointer parses a decimal, or returns nil when it is blank or invalid.
func floatPointer(raw string) *float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return nil
	}
	return &value
}

func versusRuleBounds(slip db.Slip) (minPct, maxPct, ticketMinPct, ticketMaxPct int) {
	if !slip.Mode.IsVersus() {
		return 0, 0, 0, 0
	}
	minPct = optionalPct(slip.Rules.MinPct)
	maxPct = optionalPct(slip.Rules.MaxPct)
	switch slip.Rules.ChanceRule {
	case db.ChanceRulePerLeg:
		return minPct, maxPct, 0, 0
	case db.ChanceRuleTicket:
		return 0, 0, minPct, maxPct
	default:
		return 0, 0, 0, 0
	}
}

func optionalPct(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func rowOutsideVersusRules(row board.Row, slip db.Slip) bool {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRulePerLeg {
		return false
	}
	if row.Picked != 0 {
		return false
	}
	pct, ok := board.RowHitPct(row)
	if !ok {
		return true
	}
	return !slips.PctInBounds(pct, slip.Rules)
}

func filterIneligibleRows(rows []board.Row, slip db.Slip) []board.Row {
	out := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if rowOutsideVersusRules(row, slip) {
			continue
		}
		out = append(out, row)
	}
	return out
}

func applyVersusDetailMeta(
	detail *PickDetailView,
	slip db.Slip,
	rows []board.Row,
	state pickState,
) {
	if !slip.Mode.IsVersus() {
		return
	}
	detail.IsVersus = true
	detail.LegsPerMember = slip.LegsPerMember
	detail.RulesSummary = slips.VersusRuleSummary(slip.Rules)
	detail.ChanceRule = string(slip.Rules.ChanceRule)
	if slip.Rules.ChanceRule != db.ChanceRulePerLeg || !slip.Status.IsEditable() {
		return
	}
	detail.HideIneligible = state.Eligible
	toggled := state.With(fieldEligible, "")
	if !state.Eligible {
		toggled = state.With(fieldEligible, "1")
	}
	detail.HideIneligibleHref = toggled.DetailURL(slip.ID)
	detail.HideIneligiblePushURL = toggled.PageURL(slip.ID)

	if state.Eligible {
		return
	}
	outsideByKey := make(map[string]bool, len(rows))
	for _, row := range rows {
		if rowOutsideVersusRules(row, slip) {
			outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
		}
	}
	for si := range detail.Sections {
		sec := &detail.Sections[si]
		for li := range sec.Lines {
			markVersusLineGroup(&sec.Lines[li], outsideByKey)
		}
		for pi := range sec.Players {
			for li := range sec.Players[pi].Lines {
				markVersusLineGroup(&sec.Players[pi].Lines[li], outsideByKey)
			}
		}
		for oi := range sec.Options {
			markVersusRowView(&sec.Options[oi], outsideByKey)
		}
	}
}

func applyVersusLineGroupRules(groupView *PickLineGroupView, group board.LineGroup, slip db.Slip) {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRulePerLeg || !slip.Status.IsEditable() {
		return
	}
	outsideByKey := make(map[string]bool)
	for _, row := range group.Options {
		if rowOutsideVersusRules(row, slip) {
			outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
		}
	}
	for _, alt := range group.Alts {
		for _, row := range alt.Options {
			if rowOutsideVersusRules(row, slip) {
				outsideByKey[versusRowKey(row.GameID, row.Market, row.Team, row.PlayerName, row.Side, row.Line)] = true
			}
		}
	}
	markVersusLineGroup(groupView, outsideByKey)
}

func markVersusLineGroup(group *PickLineGroupView, outsideByKey map[string]bool) {
	for i := range group.Options {
		markVersusRowView(&group.Options[i], outsideByKey)
	}
	for ai := range group.Alts {
		for oi := range group.Alts[ai].Options {
			markVersusRowView(&group.Alts[ai].Options[oi], outsideByKey)
		}
	}
}

func markVersusRowView(opt *PickRowView, outsideByKey map[string]bool) {
	if opt.PickID != 0 {
		return
	}
	key := opt.GameID + "|" + opt.Market + "|" + opt.Team + "|" + opt.PlayerName + "|" + opt.Side + "|" + opt.Line
	if outsideByKey[key] {
		opt.OutsideRules = true
		opt.OutsideRulesLabel = "Outside rules"
	}
}

func versusRowKey(gameID, market, team, playerName, side string, line *float64) string {
	lineStr := ""
	if line != nil {
		lineStr = formatFloat(*line)
	}
	return gameID + "|" + market + "|" + team + "|" + playerName + "|" + side + "|" + lineStr
}

func buildVersusTicketChance(slip db.Slip, mine []db.Leg) VersusTicketChanceView {
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRuleTicket {
		return VersusTicketChanceView{}
	}
	summary := slips.VersusRuleSummary(slip.Rules)
	targetRange := strings.TrimSuffix(summary, " ticket")
	pct, hasCurrent := slips.TicketHitPct(mine)
	inBounds := hasCurrent && slips.PctInBounds(pct, slip.Rules)
	label := "Target " + targetRange
	if hasCurrent {
		if inBounds {
			label = fmt.Sprintf("Ticket: %d%% · Target %s ✓", pct, targetRange)
		} else {
			label = fmt.Sprintf("Ticket: %d%% · Target %s", pct, targetRange)
		}
	}
	return VersusTicketChanceView{
		Show:         true,
		CurrentPct:   pct,
		HasCurrent:   hasCurrent,
		RulesSummary: summary,
		InBounds:     inBounds,
		Complete:     len(mine) == slip.LegsPerMember,
		Label:        label,
	}
}
