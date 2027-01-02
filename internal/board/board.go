// Package board turns stored odds into the searchable rows the pick screen
// shows. It reads nothing itself, so its rules stay easy to test.
package board

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/signals"
	"github.com/kalverra/parlay-club/internal/tz"
)

// Category groups a row for the category chips.
type Category string

// The categories the pick board filters by.
const (
	CategoryLines      Category = "lines"
	CategoryTeamTotals Category = "team_totals"
	CategoryPassing    Category = "passing"
	CategoryRushing    Category = "rushing"
	CategoryReceiving  Category = "receiving"
	CategoryTDs        Category = "tds"
	CategoryKicking    Category = "kicking"
	CategoryDefense    Category = "defense"
)

// Categories lists the category chips in display order.
var Categories = []Category{
	CategoryLines,
	CategoryTeamTotals,
	CategoryPassing,
	CategoryRushing,
	CategoryReceiving,
	CategoryTDs,
	CategoryKicking,
	CategoryDefense,
}

// Label is the chip text.
func (c Category) Label() string {
	switch c {
	case CategoryLines:
		return "Lines"
	case CategoryTeamTotals:
		return "Team totals"
	case CategoryPassing:
		return "Passing"
	case CategoryRushing:
		return "Rushing"
	case CategoryReceiving:
		return "Receiving"
	case CategoryTDs:
		return "TDs"
	case CategoryKicking:
		return "Kicking"
	case CategoryDefense:
		return "Defense"
	default:
		return string(c)
	}
}

// Window groups a row by kickoff time for the window chips.
type Window string

// The kickoff windows the pick board filters by, in Eastern time.
const (
	WindowThursday      Window = "thursday"
	WindowSundayMorning Window = "sun_morning"
	WindowSundayEarly   Window = "sun_early"
	WindowSundayLate    Window = "sun_late"
	WindowSundayNight   Window = "sun_night"
	WindowMonday        Window = "monday"
)

// Windows lists the window chips in display order.
var Windows = []Window{
	WindowThursday,
	WindowSundayMorning,
	WindowSundayEarly,
	WindowSundayLate,
	WindowSundayNight,
	WindowMonday,
}

// Label is the chip text.
func (w Window) Label() string {
	switch w {
	case WindowThursday:
		return "Thursday"
	case WindowSundayMorning:
		return "Sun morning"
	case WindowSundayEarly:
		return "Sun early"
	case WindowSundayLate:
		return "Sun late"
	case WindowSundayNight:
		return "Sun night"
	case WindowMonday:
		return "Monday"
	default:
		return string(w)
	}
}

// GroupBy controls how Detail groups a game's selections.
type GroupBy string

// The ways the open game detail can group its selections.
const (
	GroupByCategory GroupBy = "category"
	GroupByPlayer   GroupBy = "player"
	GroupByGrade    GroupBy = "grade"
)

// DetailGroupBys lists the open game's grouping modes in display order.
var DetailGroupBys = []GroupBy{GroupByCategory, GroupByPlayer, GroupByGrade}

// Label is the chip text.
func (g GroupBy) Label() string {
	switch g {
	case GroupByCategory:
		return "Market"
	case GroupByPlayer:
		return "Player"
	case GroupByGrade:
		return "Price"
	default:
		return string(g)
	}
}

// Sort orders the results.
type Sort string

// The ways the pick board can order its rows.
const (
	SortPopular Sort = "popular"
	SortGrade   Sort = "grade"
	SortHit     Sort = "hit"
	SortPlayer  Sort = "player"
	SortOdds    Sort = "odds"
	SortLine    Sort = "line"
	SortMatchup Sort = "matchup"
)

// DetailSorts lists the open game's sort chips in display order.
var DetailSorts = []Sort{SortPopular, SortGrade, SortHit, SortPlayer}

// Label is the chip text.
func (s Sort) Label() string {
	switch s {
	case SortPopular:
		return "Popular"
	case SortGrade:
		return "Best price"
	case SortHit:
		return "Hit %"
	case SortPlayer:
		return "A–Z"
	case SortOdds:
		return "Odds"
	case SortLine:
		return "Line"
	case SortMatchup:
		return "Matchup"
	default:
		return string(s)
	}
}

// BookQuote is one sportsbook's line and American price for a selection.
type BookQuote struct {
	Book    string
	Line    *float64
	Odds    int
	OppOdds int // opposing side's American odds from the same book and line, when two-way
}

// BuildOptions controls how Build filters and prices sportsbook quotes.
type BuildOptions struct {
	// DualBook requires both draftkings and fanduel quotes for a selection to
	// appear and never averages differing lines into a median.
	DualBook bool
	// IncludeAlts includes exact-line DraftKings ∩ FanDuel alternate rungs
	// and 2+/3+ TDs alongside primary rows (DualBook must be true).
	IncludeAlts bool
}

// Row is one selection a person can add to their slip. The fields after Text
// are what the add-leg form posts.
type Row struct {
	GameID      string
	Market      string
	Team        string
	PlayerName  string
	PlayerID    string
	Position    string
	HeadshotURL string
	Jersey      string
	Side        string
	Line        *float64
	Odds        int
	DK          *BookQuote
	FD          *BookQuote
	LinesDiffer bool
	IsAlt       bool
	Category    Category
	Window      Window
	Kickoff     time.Time
	Text        string
	// OpeningLine and OpeningPrice are the first pre-kickoff snapshot for the
	// row's primary book, attached by Loader from odds_history. OpeningPrice is
	// zero when no opening snapshot exists.
	OpeningLine    *float64
	OpeningPrice   int
	Picked         int64
	PickedLine     *float64
	PickedOdds     int
	Drifted        bool
	BoardDriftNote string
	TrayDriftNote  string
	ComboWarning   string
	Report         analyzer.LegReport
	HasEV          bool
	HasStatsEdge   bool
	PromisingStory signals.StoryKind
}

// GameCard is one game on the slate: the matchup, its kickoff, the game lines
// at a glance, and how many props it carries.
type GameCard struct {
	ID          string
	Matchup     string
	Venue       string
	Indoor      bool
	TempF       *float64
	WindMPH     *float64
	WindGustMPH *float64
	PrecipIN    *float64
	Away        string
	Home        string
	AwayLogo    string
	HomeLogo    string
	AwayColor   string
	HomeColor   string
	Kickoff     time.Time
	Lines       GameLines
	Props       int
	HasProps    bool
	Unloaded    bool
	EVCount     int
	StatsCount  int
	StoryCounts map[signals.StoryKind]int
}

// Slate is the pick board's game-card view for one week's games, along with
// the resolved open game, kickoff-window counts, signal counts, and
// empty-state flags.
type Slate struct {
	Cards          []GameCard
	OpenGame       *GameCard
	ResolvedGameID string
	WindowCounts   map[Window]int
	SignalCounts   map[SignalFilter]int
	StoryCounts    map[signals.StoryKind]int
	Started        int
	NoGames        bool
	AllStarted     bool
	NoLines        bool
	Empty          bool
}

// GameLines is a game's spread, total, and moneyline summaries. A market the
// board never stored stays nil.
type GameLines struct {
	Spread    *LineSummary
	Total     *LineSummary
	Moneyline *LineSummary
}

// LineSummary is one game-line market printed as text. A spread uses the away
// and home fields, a total uses Line plus OverOdds and UnderOdds, and a
// moneyline uses only the two odds.
type LineSummary struct {
	AwayLine  string
	AwayOdds  string
	HomeLine  string
	HomeOdds  string
	Line      string
	OverOdds  string
	UnderOdds string
}

// Tab is one category tab in the open game's tab bar. Team totals fold into
// Lines, so there is no tab of their own.
type Tab struct {
	Category Category
	Label    string
	Count    int
	Active   bool
}

// LineGroup is one line and the sides a person can pick from it. Options holds
// one row when a side is unpriced and two when both sides are stored. Alts
// holds exact-line alternate rungs and 2+/3+ TDs tucked under the primary line.
type LineGroup struct {
	Market      string
	Team        string
	Player      string
	PlayerID    string
	Position    string
	HeadshotURL string
	Jersey      string
	Label       string
	Line        *float64
	Options     []Row
	Alts        []LineGroup
	PickedAlt   *Row
}

// PlayerGroup is one player's card in a prop tab: who they are and the lines
// they carry across markets. Receiving yards and receptions share a card.
type PlayerGroup struct {
	Name        string
	PlayerID    string
	Position    string
	HeadshotURL string
	Jersey      string
	Team        string
	Lines       []LineGroup
}

// DetailSection is one labeled section in GameDetail.
type DetailSection struct {
	Key     string
	Market  string
	Label   string
	Badge   string
	Count   int
	Lines   []LineGroup
	Players []PlayerGroup
	Options []Row
}

// GameDetail is the open game's header, its tabs, its grouped sections, and the
// legacy active-tab rows.
type GameDetail struct {
	Game     GameCard
	GroupBy  GroupBy
	Category Category
	Team     string
	Sort     Sort
	Tabs     []Tab
	Sections []DetailSection
	Lines    []LineGroup
	Players  []PlayerGroup
}

// SignalFilter narrows the board to rows matching a deterministic signal.
type SignalFilter string

// The deterministic signals named by the Signals screen tabs and the board's chips.
const (
	SignalNone  SignalFilter = ""
	SignalEV    SignalFilter = "ev"
	SignalStats SignalFilter = "promising"
)

// SignalFilters lists the signal filter chips in display order.
var SignalFilters = []SignalFilter{SignalStats, SignalEV}

// ParseSignalFilter normalizes a raw signal filter string, falling back to
// SignalNone when empty or unrecognized.
func ParseSignalFilter(raw string) SignalFilter {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(SignalEV):
		return SignalEV
	case string(SignalStats):
		return SignalStats
	default:
		return SignalNone
	}
}

// Label is the chip text.
func (f SignalFilter) Label() string {
	switch f {
	case SignalEV:
		return "+EV"
	case SignalStats:
		return "Promising Picks"
	default:
		return ""
	}
}

// MatchesSignal reports whether row satisfies filter.
func (r Row) MatchesSignal(filter SignalFilter) bool {
	switch filter {
	case SignalEV:
		return r.HasEV
	case SignalStats:
		return r.HasStatsEdge
	default:
		return true
	}
}

// BoardSignals holds optional nflverse and open-slip context used to
// check combo warnings, rank rows by matchup strength, and compute popularity.
type BoardSignals struct { //nolint:revive // Name specified in design.
	TeamEPA     map[string]*analyzer.TeamDefenseProfile
	PlayerUsage map[string]*analyzer.PlayerUsage
	SlipLegs    []analyzer.Leg
}

// Query is one search, filter, and sort request.
type Query struct {
	Q        string
	GroupBy  GroupBy
	Category Category
	Team     string
	Window   Window
	Sort     Sort
	GameID   string
	// Now is the app clock. A zero time uses time.Now.
	Now     time.Time
	Signals BoardSignals
}

// eastern is the zone the kickoff windows use.
var eastern = tz.Eastern

// IsPropRow reports whether an odds row belongs to the prop sync group.
func IsPropRow(row db.Odds) bool {
	return db.IsPropRow(row)
}

// isPlayerMarket reports whether a market type targets an athlete rather than
// a game or team.
func isPlayerMarket(market string) bool {
	return db.IsPlayerMarket(market)
}

// Build turns one week's games and odds into rows. Games that kicked off
// before now are left out. mine marks the viewer's legs so a picked selection
// shows the leg to remove. The roster fills in player IDs for prop rows.
func Build(
	games []db.Game,
	odds []db.Odds,
	roster []db.RosterPlayer,
	homeBook string,
	mine []db.Leg,
	now time.Time,
) []Row {
	return BuildWithOptions(games, odds, roster, homeBook, mine, now, BuildOptions{})
}

// BuildDualBook turns one week's games and odds into rows, keeping only
// selections quoted by both DraftKings and FanDuel without averaging differing
// lines into a median.
func BuildDualBook(
	games []db.Game,
	odds []db.Odds,
	roster []db.RosterPlayer,
	homeBook string,
	mine []db.Leg,
	now time.Time,
) []Row {
	return BuildWithOptions(games, odds, roster, homeBook, mine, now, BuildOptions{DualBook: true})
}

// BuildDualBookWithAlts turns one week's games and odds into primary rows plus
// exact-line DraftKings ∩ FanDuel alternate rungs and 2+/3+ TDs.
func BuildDualBookWithAlts(
	games []db.Game,
	odds []db.Odds,
	roster []db.RosterPlayer,
	homeBook string,
	mine []db.Leg,
	now time.Time,
) []Row {
	return BuildWithOptions(games, odds, roster, homeBook, mine, now, BuildOptions{DualBook: true, IncludeAlts: true})
}

// BuildWithOptions turns one week's games and odds into rows according to opts.
func BuildWithOptions(
	games []db.Game,
	odds []db.Odds,
	roster []db.RosterPlayer,
	homeBook string,
	mine []db.Leg,
	now time.Time,
	opts BuildOptions,
) []Row {
	byGame := upcomingGamesByID(games, now)
	index := newRosterIndex(roster)
	includeAlts := opts.DualBook && opts.IncludeAlts

	groups := make(map[string]*oddsGroup)
	order := make([]string, 0, len(odds))
	var altGroups map[string]*oddsGroup
	var altOrder []string
	if includeAlts {
		altGroups = make(map[string]*oddsGroup)
	}

	for _, row := range odds {
		if _, ok := byGame[row.GameID]; !ok {
			continue
		}
		isPlayer := isPlayerMarket(row.MarketType) || row.PlayerName != ""
		var key, playerID, position, headshotURL, jersey string
		if isPlayer {
			playerID, position, headshotURL, jersey = matchPlayer(&index, row.PlayerName, row.Team)
			key = strings.Join(
				[]string{row.GameID, row.MarketType, canonicalPlayerKey(playerID, row.PlayerName, row.Team), row.Side},
				"\x00",
			)
		} else {
			key = strings.Join(
				[]string{row.GameID, row.MarketType, row.Team, row.PlayerName, row.Side},
				"\x00",
			)
		}
		if !row.IsAlt {
			addOddsGroup(groups, &order, key, key, row, playerID, position, headshotURL, jersey)
		}
		if includeAlts && isPlayer && row.MarketType != "TEAM_TOTAL" {
			altKey := key + "\x00" + db.FormatLineKey(row.Line)
			addOddsGroup(altGroups, &altOrder, altKey, key, row, playerID, position, headshotURL, jersey)
		}
	}

	rows := make([]Row, 0, len(groups))
	primaryByBaseKey := make(map[string]Row, len(groups))
	for _, key := range order {
		group := groups[key]
		game := byGame[group.gameID]
		dkRow := homeBookRow(group.rows, "draftkings")
		fdRow := homeBookRow(group.rows, "fanduel")
		if opts.DualBook && (dkRow == nil || fdRow == nil) {
			continue
		}

		var line *float64
		var price int
		var primary *db.Odds
		if opts.DualBook {
			line, price, primary = dualBookPrice(dkRow, fdRow, homeBook)
		} else {
			line, price = selectionPrice(group.rows, homeBook)
			primary = homeBookRow(group.rows, homeBook)
		}

		built := buildBoardRow(
			game, group.market, group.team, group.player, group.side,
			group.playerID, group.position, group.headshotURL, group.jersey,
			dkRow, fdRow, primary, line, price, false,
		)
		rows = append(rows, built)
		if includeAlts {
			primaryByBaseKey[group.baseKey] = built
		}
	}

	if includeAlts {
		rows = append(rows, buildAltRows(byGame, altGroups, altOrder, primaryByBaseKey, homeBook)...)
	}

	populateBookQuoteOppOdds(rows)
	OverlayMine(rows, mine)

	sortRows(rows)
	return rows
}

// populateBookQuoteOppOdds pairs opposite sides of each two-way market (OVER vs
// UNDER, or opposing teams on SPREAD/MONEYLINE) so each book's quote carries
// its own opposing odds for per-book no-vig hit chance calculation.
func populateBookQuoteOppOdds(rows []Row) {
	type pairKey struct {
		gameID  string
		market  string
		entity  string
		isAlt   bool
		lineKey string
	}
	byKey := make(map[pairKey][]int, len(rows))
	for i := range rows {
		r := &rows[i]
		if r.DK == nil && r.FD == nil {
			continue
		}
		var entity string
		switch r.Market {
		case "SPREAD", "MONEYLINE":
			entity = ""
		case "TOTAL":
			entity = ""
		case "TEAM_TOTAL":
			entity = r.Team
		default:
			if r.Side != "OVER" && r.Side != "UNDER" {
				continue
			}
			entity = canonicalPlayerKey(r.PlayerID, r.PlayerName, r.Team)
		}
		lk := ""
		if r.IsAlt {
			lk = db.FormatLineKey(r.Line)
		}
		k := pairKey{
			gameID:  r.GameID,
			market:  r.Market,
			entity:  entity,
			isAlt:   r.IsAlt,
			lineKey: lk,
		}
		byKey[k] = append(byKey[k], i)
	}
	for _, idxs := range byKey {
		if len(idxs) < 2 {
			continue
		}
		for a := range idxs {
			for b := a + 1; b < len(idxs); b++ {
				ra := &rows[idxs[a]]
				rb := &rows[idxs[b]]
				if !oppositeSides(ra, rb) {
					continue
				}
				pairBookQuotes(ra.Market, ra.DK, rb.DK)
				pairBookQuotes(ra.Market, ra.FD, rb.FD)
			}
		}
	}
}

func oppositeSides(a, b *Row) bool {
	if a.Market == "SPREAD" || a.Market == "MONEYLINE" {
		return a.Team != "" && b.Team != "" && a.Team != b.Team
	}
	return (a.Side == "OVER" && b.Side == "UNDER") || (a.Side == "UNDER" && b.Side == "OVER")
}

func pairBookQuotes(market string, a, b *BookQuote) {
	if a == nil || b == nil {
		return
	}
	switch market {
	case "SPREAD":
		if a.Line == nil || b.Line == nil || math.Abs(*a.Line+*b.Line) >= 1e-9 {
			return
		}
	case "MONEYLINE":
		// No line to match.
	default:
		if !db.SameLine(a.Line, b.Line) {
			return
		}
	}
	a.OppOdds = b.Odds
	b.OppOdds = a.Odds
}

type oddsGroup struct {
	gameID, market, team, player, side string
	playerID, position, headshotURL    string
	jersey                             string
	baseKey                            string
	rows                               []db.Odds
}

func upcomingGamesByID(games []db.Game, now time.Time) map[string]db.Game {
	byGame := make(map[string]db.Game, len(games))
	for _, game := range games {
		if !now.IsZero() && !now.Before(game.Kickoff) {
			continue
		}
		byGame[game.ID] = game
	}
	return byGame
}

func addOddsGroup(
	m map[string]*oddsGroup,
	ord *[]string,
	key, baseKey string,
	row db.Odds,
	playerID, position, headshotURL, jersey string,
) {
	found, ok := m[key]
	if !ok {
		found = &oddsGroup{
			gameID:      row.GameID,
			market:      row.MarketType,
			team:        row.Team,
			player:      row.PlayerName,
			side:        row.Side,
			playerID:    playerID,
			position:    position,
			headshotURL: headshotURL,
			jersey:      jersey,
			baseKey:     baseKey,
		}
		m[key] = found
		*ord = append(*ord, key)
	} else {
		if found.team == "" && row.Team != "" {
			found.team = row.Team
		}
		if found.player == "" && row.PlayerName != "" {
			found.player = row.PlayerName
		}
	}
	found.rows = append(found.rows, row)
}

func buildAltRows(
	byGame map[string]db.Game,
	altGroups map[string]*oddsGroup,
	altOrder []string,
	primaryByBaseKey map[string]Row,
	homeBook string,
) []Row {
	rows := make([]Row, 0, len(altOrder))
	for _, key := range altOrder {
		group := altGroups[key]
		dkRow := homeBookRow(group.rows, "draftkings")
		fdRow := homeBookRow(group.rows, "fanduel")
		if dkRow == nil || fdRow == nil {
			continue
		}
		if !dkRow.IsAlt && !fdRow.IsAlt {
			continue
		}
		line, price, primary := dualBookPrice(dkRow, fdRow, homeBook)
		if prim, ok := primaryByBaseKey[group.baseKey]; ok && !prim.LinesDiffer && db.SameLine(line, prim.Line) {
			continue
		}
		game := byGame[group.gameID]
		rows = append(rows, buildBoardRow(
			game, group.market, group.team, group.player, group.side,
			group.playerID, group.position, group.headshotURL, group.jersey,
			dkRow, fdRow, primary, line, price, true,
		))
	}
	return rows
}

func buildBoardRow(
	game db.Game,
	market, team, player, side, playerID, position, headshotURL, jersey string,
	dkRow, fdRow, primary *db.Odds,
	line *float64,
	price int,
	isAlt bool,
) Row {
	if primary != nil {
		if primary.PlayerName != "" {
			player = primary.PlayerName
		}
		if primary.Team != "" {
			team = primary.Team
		}
	}
	return Row{
		GameID:      game.ID,
		Market:      market,
		Team:        team,
		PlayerName:  player,
		PlayerID:    playerID,
		Position:    position,
		HeadshotURL: headshotURL,
		Jersey:      jersey,
		Side:        side,
		Line:        line,
		Odds:        price,
		DK:          bookQuote("draftkings", dkRow),
		FD:          bookQuote("fanduel", fdRow),
		LinesDiffer: dkRow != nil && fdRow != nil && !db.SameLine(dkRow.Line, fdRow.Line),
		IsAlt:       isAlt,
		Category:    categoryFor(market),
		Window:      windowFor(game.Kickoff),
		Kickoff:     game.Kickoff,
		Text:        db.FormatSelection(market, team, player, side, line),
	}
}

// OverlayMine marks rows matching any leg in mine with pick and drift metadata.
func OverlayMine(rows []Row, mine []db.Leg) {
	for _, leg := range mine {
		for i := range rows {
			if rows[i].Picked != 0 {
				continue
			}
			if rows[i].MatchesLeg(leg) {
				rows[i].Picked = leg.ID
				if leg.Line != nil {
					line := *leg.Line
					rows[i].PickedLine = &line
				}
				rows[i].PickedOdds = leg.Odds
				if legDrifted(leg, rows[i]) {
					rows[i].Drifted = true
					rows[i].BoardDriftNote = boardDriftNote(leg, rows[i])
					rows[i].TrayDriftNote = trayDriftNote(leg, rows[i])
				}
				break
			}
		}
	}
}

// legDrifted reports whether a saved leg's line or odds differ from the current
// board row.
func legDrifted(leg db.Leg, row Row) bool {
	if leg.MarketType == "OTHER" {
		return false
	}
	return !db.SameLine(leg.Line, row.Line) || leg.Odds != row.Odds
}

// boardDriftNote formats a concise drift notice for a picked board option.
func boardDriftNote(leg db.Leg, row Row) string {
	if !db.SameLine(leg.Line, row.Line) {
		slipLine := formatDriftLine(leg.MarketType, leg.Line)
		boardLine := formatDriftLine(leg.MarketType, row.Line)
		if slipLine != "" && boardLine != "" {
			return "Slip " + slipLine + " · now " + boardLine
		}
		return "Line moved"
	}
	if leg.Odds != row.Odds {
		return "Slip " + analyzer.FormatOddsWithImplied(leg.Odds) + " · now " + analyzer.FormatOddsWithImplied(row.Odds)
	}
	return ""
}

// trayDriftNote formats a concise drift notice for a leg in the pick tray.
func trayDriftNote(leg db.Leg, row Row) string {
	if !db.SameLine(leg.Line, row.Line) {
		boardLine := formatDriftLine(leg.MarketType, row.Line)
		if boardLine != "" {
			return "Now " + boardLine + " (" + driftPriceInParens(row.Odds) + ")"
		}
		return "Line moved"
	}
	if leg.Odds != row.Odds {
		return "Now " + analyzer.FormatOddsWithImplied(row.Odds)
	}
	return ""
}

// driftPriceInParens prints the price inside a parenthesized drift line with
// its implied chance beside it.
func driftPriceInParens(odds int) string {
	price := formatOdds(odds)
	if chance := analyzer.HitChanceFromPrice(odds); chance.Percent != "" {
		return price + ", " + chance.Percent + " implied"
	}
	return price
}

func formatDriftLine(marketType string, line *float64) string {
	if line == nil {
		return ""
	}
	if marketType == "SPREAD" {
		return signedSpread(*line)
	}
	return formatLine(*line)
}

func formatOdds(odds int) string {
	if odds > 0 {
		return "+" + strconv.Itoa(odds)
	}
	return strconv.Itoa(odds)
}

// MatchesLeg reports whether the row's selection matches the leg's pick.
// Primary legs match only primary rows (ignoring moved lines for drift
// tracking); alternate legs (leg.IsAlt) match only alternate rows at the
// exact same line.
func (r Row) MatchesLeg(leg db.Leg) bool {
	if r.IsAlt != leg.IsAlt {
		return false
	}
	if !db.SameSelection(db.SelectionKey{
		GameID:     r.GameID,
		MarketType: r.Market,
		Team:       r.Team,
		PlayerName: r.PlayerName,
		PlayerID:   r.PlayerID,
		Side:       r.Side,
	}, db.LegSelection(leg)) {
		return false
	}
	if leg.IsAlt {
		return db.SameLine(r.Line, leg.Line)
	}
	return true
}

// categoryFor maps an odds market to a chip category.
func categoryFor(m string) Category {
	return Category(market.CategoryOf(m))
}

// windowFor maps a kickoff to its Eastern-time window chip. Thursday and Monday
// cover the whole day, so a late game that lands on the next day in UTC still
// reads by its local Eastern day here.
func windowFor(kickoff time.Time) Window {
	easternTime := kickoff.In(eastern)
	switch easternTime.Weekday() {
	case time.Thursday:
		return WindowThursday
	case time.Monday:
		return WindowMonday
	}
	switch hour := easternTime.Hour(); {
	case hour < 12:
		return WindowSundayMorning
	case hour < 16:
		return WindowSundayEarly
	case hour < 19:
		return WindowSundayLate
	default:
		return WindowSundayNight
	}
}

// dualBookPrice picks one book's line and price without averaging differing
// lines. It prefers the viewer's homeBook when it is draftkings or fanduel,
// defaulting to fanduel otherwise.
func dualBookPrice(dkRow, fdRow *db.Odds, homeBook string) (*float64, int, *db.Odds) {
	primary := fdRow
	if strings.EqualFold(strings.TrimSpace(homeBook), "draftkings") {
		primary = dkRow
	}
	return cloneLine(primary.Line), primary.Price, primary
}

func bookQuote(book string, row *db.Odds) *BookQuote {
	if row == nil {
		return nil
	}
	return &BookQuote{
		Book: book,
		Line: cloneLine(row.Line),
		Odds: row.Price,
	}
}

func cloneLine(line *float64) *float64 {
	if line == nil {
		return nil
	}
	v := *line
	return &v
}

// selectionPrice picks one line and price for a selection, using the viewer's
// home book when it prices it and the median across every book otherwise.
func selectionPrice(rows []db.Odds, homeBook string) (*float64, int) {
	if len(rows) == 0 {
		return nil, 0
	}
	line := medianLine(rows)
	price := parlay.DecimalToAmerican(medianDecimal(rows))
	if home := homeBookRow(rows, homeBook); home != nil {
		price = home.Price
		if home.Line != nil {
			line = home.Line
		}
	}
	return line, price
}

// homeBookRow returns the viewer's book for a selection, or nil.
func homeBookRow(rows []db.Odds, homeBook string) *db.Odds {
	homeBook = strings.TrimSpace(homeBook)
	if homeBook == "" {
		return nil
	}
	for i := range rows {
		if strings.EqualFold(strings.TrimSpace(rows[i].Book), homeBook) {
			return &rows[i]
		}
	}
	return nil
}

// medianDecimal returns the median decimal price across the rows.
func medianDecimal(rows []db.Odds) float64 {
	prices := make([]float64, 0, len(rows))
	for _, row := range rows {
		prices = append(prices, parlay.AmericanToDecimal(row.Price))
	}
	return parlay.ReferencePrice(prices, 0)
}

// medianLine returns the median line across the rows that carry one.
func medianLine(rows []db.Odds) *float64 {
	lines := make([]float64, 0, len(rows))
	for _, row := range rows {
		if row.Line != nil {
			lines = append(lines, *row.Line)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	median := analyzer.Median(lines)
	return &median
}

type rosterEntry struct {
	player   db.RosterPlayer
	normFull string
	normAlt  string
}

type rosterIndex struct {
	byTeamAndName map[string]db.RosterPlayer // team + "\x00" + norm
	byName        map[string]db.RosterPlayer // first match when team == "" or fallback
	byGameTeam    map[string][]rosterEntry   // team -> normalized entries for search
}

func newRosterIndex(roster []db.RosterPlayer) rosterIndex {
	if len(roster) == 0 {
		return rosterIndex{}
	}
	idx := rosterIndex{
		byTeamAndName: make(map[string]db.RosterPlayer, len(roster)),
		byName:        make(map[string]db.RosterPlayer, len(roster)),
		byGameTeam:    make(map[string][]rosterEntry),
	}
	for _, player := range roster {
		normFull := normalize(player.FullName)
		normAlt := ""
		if player.NormName != "" {
			normAlt = normalize(player.NormName)
		}
		idx.byGameTeam[player.Team] = append(idx.byGameTeam[player.Team], rosterEntry{
			player:   player,
			normFull: normFull,
			normAlt:  normAlt,
		})
		idx.addLookup(player, normFull)
		if normAlt != "" && normAlt != normFull {
			idx.addLookup(player, normAlt)
		}
	}
	return idx
}

func (idx *rosterIndex) addLookup(player db.RosterPlayer, norm string) {
	if norm == "" {
		return
	}
	if player.Team != "" {
		key := player.Team + "\x00" + norm
		if _, exists := idx.byTeamAndName[key]; !exists {
			idx.byTeamAndName[key] = player
		}
	}
	if _, exists := idx.byName[norm]; !exists {
		idx.byName[norm] = player
	}
}

// matchPlayer finds the roster athlete for a prop row's player name and team,
// returning its ID, position, headshot URL, and jersey number. A name on the
// row's own team wins over the same name on another team.
func matchPlayer(index *rosterIndex, name, team string) (string, string, string, string) {
	if name == "" || index == nil {
		return "", "", "", ""
	}
	want := normalize(name)
	if want == "" {
		return "", "", "", ""
	}
	if team == "" {
		_, team = db.StripPlayerTag(name)
	}
	if team != "" {
		if player, ok := index.byTeamAndName[team+"\x00"+want]; ok {
			return player.AthleteID, player.Position, player.HeadshotURL, player.Jersey
		}
	}
	if player, ok := index.byName[want]; ok {
		return player.AthleteID, player.Position, player.HeadshotURL, player.Jersey
	}
	return "", "", "", ""
}

// StartedCount counts the games that had kicked off by now, so the slate can
// name how many it hides.
func StartedCount(games []db.Game, now time.Time) int {
	if now.IsZero() {
		now = time.Now()
	}
	count := 0
	for _, game := range games {
		if !now.Before(game.Kickoff) {
			count++
		}
	}
	return count
}

// Slates shapes one week's built rows into the game cards the slate shows.
// It keeps games that have not kicked off, filters by the query's kickoff
// window and search text, and orders the cards by kickoff.
func Slates(games []db.Game, rows []Row, roster []db.RosterPlayer, q Query) []GameCard {
	now := q.Now
	if now.IsZero() {
		now = time.Now()
	}
	needle := normalize(q.Q)
	var index *rosterIndex
	if needle != "" {
		built := newRosterIndex(roster)
		index = &built
	}

	byGame := make(map[string][]Row, len(games))
	for _, row := range rows {
		byGame[row.GameID] = append(byGame[row.GameID], row)
	}

	cards := make([]GameCard, 0, len(games))
	for _, game := range games {
		if !now.Before(game.Kickoff) {
			continue
		}
		if q.Window != "" && windowFor(game.Kickoff) != q.Window {
			continue
		}
		if !gameMatchesQuery(game, index, needle) {
			continue
		}
		gameRows := byGame[game.ID]
		cards = append(cards, cardFor(game, gameRows))
	}

	sort.SliceStable(cards, func(i, j int) bool {
		if !cards[i].Kickoff.Equal(cards[j].Kickoff) {
			return cards[i].Kickoff.Before(cards[j].Kickoff)
		}
		if cards[i].Matchup != cards[j].Matchup {
			return cards[i].Matchup < cards[j].Matchup
		}
		return cards[i].ID < cards[j].ID
	})
	return cards
}

// cardFor shapes one game and its built rows into a slate card.
func cardFor(game db.Game, rows []Row) GameCard {
	signalCounts := countSignals(rows)
	storyCounts := countStories(rows)
	card := GameCard{
		ID:          game.ID,
		Matchup:     game.AwayTeam + " @ " + game.HomeTeam,
		Venue:       db.StringValue(game.VenueName),
		Indoor:      game.Indoor,
		TempF:       game.TempF,
		WindMPH:     game.WindMPH,
		WindGustMPH: game.WindGustMPH,
		PrecipIN:    game.PrecipIN,
		Away:        game.AwayTeam,
		Home:        game.HomeTeam,
		AwayLogo:    db.StringValue(game.AwayLogo),
		HomeLogo:    db.StringValue(game.HomeLogo),
		AwayColor:   db.StringValue(game.AwayColor),
		HomeColor:   db.StringValue(game.HomeColor),
		Kickoff:     game.Kickoff,
		Lines:       gameLines(game, rows),
		Props:       propCount(rows),
		EVCount:     signalCounts[SignalEV],
		StatsCount:  signalCounts[SignalStats],
		StoryCounts: storyCounts,
	}
	card.HasProps = card.Props > 0
	card.Unloaded = !card.HasProps && len(rows) > 0
	return card
}

func countStories(rows []Row) map[signals.StoryKind]int {
	counts := make(map[signals.StoryKind]int)
	for _, row := range rows {
		if row.Picked != 0 || !row.HasStatsEdge || row.PromisingStory == "" {
			continue
		}
		counts[row.PromisingStory]++
	}
	return counts
}

// BuildSlate assembles the slate cards, resolved open game, kickoff-window
// counts, signal counts, and empty-state flags for one week's games and built
// rows.
func BuildSlate(games []db.Game, rows []Row, roster []db.RosterPlayer, q Query) Slate {
	now := q.Now
	if now.IsZero() {
		now = time.Now()
	}
	started := StartedCount(games, now)

	// The detail exists even when the current search matches only one of the
	// open game's rows, so resolve the open game from a slate without q.Q.
	openCards := Slates(games, rows, roster, Query{Window: q.Window, Now: now})
	cards := openCards
	if q.Q != "" {
		cards = Slates(games, rows, roster, Query{Q: q.Q, Window: q.Window, Now: now})
	}

	// Signal counts cover the visible search/window list so the chips can show
	// what is available.
	slateCounts := make(map[SignalFilter]int, len(SignalFilters))
	slateStories := make(map[signals.StoryKind]int)
	for _, card := range cards {
		slateCounts[SignalEV] += card.EVCount
		slateCounts[SignalStats] += card.StatsCount
		for kind, n := range card.StoryCounts {
			slateStories[kind] += n
		}
	}

	var openGame *GameCard
	resolvedGameID := ""
	if q.GameID != "" {
		for i := range openCards {
			if openCards[i].ID == q.GameID {
				card := openCards[i]
				openGame = &card
				resolvedGameID = card.ID
				break
			}
		}
	}

	windowCounts := make(map[Window]int)
	for _, row := range rows {
		windowCounts[row.Window]++
	}

	noGames := len(games) == 0
	allStarted := len(games) > 0 && started == len(games)
	noLines := !noGames && !allStarted && len(rows) == 0
	empty := len(cards) == 0 && !noGames && !noLines && !allStarted

	return Slate{
		Cards:          cards,
		OpenGame:       openGame,
		ResolvedGameID: resolvedGameID,
		WindowCounts:   windowCounts,
		SignalCounts:   slateCounts,
		StoryCounts:    slateStories,
		Started:        started,
		NoGames:        noGames,
		AllStarted:     allStarted,
		NoLines:        noLines,
		Empty:          empty,
	}
}

// ScoreRows returns a copy of rows with Row.Report, HasEV, and game-only
// HasStatsEdge flags populated for every non-OTHER row whose game is present.
func ScoreRows(rows []Row, games map[string]analyzer.Game) []Row {
	return ScoreRowsWithStats(rows, games, nil)
}

// ScoreRowsWithStats returns a copy of rows with Row.Report populated and row
// signal flags tagged from cached game and player stats. Missing stats fail
// soft, so no extra database work is performed when callers pass nil.
func ScoreRowsWithStats(
	rows []Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
) []Row {
	out := make([]Row, len(rows))
	copy(out, rows)
	if len(out) == 0 || len(games) == 0 {
		return out
	}
	for i := range out {
		if out[i].GameID == "" || out[i].Market == "OTHER" {
			continue
		}
		game, ok := games[out[i].GameID]
		if !ok {
			continue
		}
		out[i].Report = analyzer.GradeLeg(RowToAnalyzerLeg(out[i]), game, true)
		out[i].HasEV = out[i].Report.EV.Positive
		ev := signals.EvaluatePromising(
			rowLegInput(out[i]),
			game,
			signals.LookupPlayerStats(out[i].PlayerID, out[i].PlayerName, stats),
			rowIsRipOff(out[i]),
		)
		out[i].HasStatsEdge = ev.Promising
		if ev.Promising {
			out[i].PromisingStory = ev.Story.Kind
		}
	}
	return out
}

// Detail shapes one game's built rows into the header, tabs, grouped sections,
// and active-tab rows the open game shows. Empty GroupBy defaults to
// GroupByCategory across all non-empty categories, with optional Category
// narrowing.
func Detail(game db.Game, rows []Row, q Query) GameDetail {
	gameRows := rowsForGame(rows, game.ID)
	needle := normalize(q.Q)
	team := detailTeam(game, q.Team)
	visible := make([]Row, 0, len(gameRows))
	for _, row := range gameRows {
		if needle != "" && !rowMatches(row, game, needle) {
			continue
		}
		if team != "" && !strings.EqualFold(row.Team, team) {
			continue
		}
		visible = append(visible, row)
	}
	visible = ApplySignals(game, visible, q.Signals)

	counts := tabCounts(visible)
	category := tabCategory(q.Category, counts)
	narrowCat, narrowed := narrowCategory(q.Category)
	mode := detailSort(q.Sort)
	groupBy := detailGroupBy(q.GroupBy)
	if groupBy == GroupByGrade && mode == SortGrade {
		mode = SortPopular
	}
	breadth := playerMarketBreadth(gameRows)
	detail := GameDetail{
		Game:     cardFor(game, gameRows),
		GroupBy:  groupBy,
		Category: category,
		Team:     team,
		Sort:     mode,
	}
	for _, known := range tabCategories {
		if counts[known] == 0 && known != category && (!narrowed || known != narrowCat) {
			continue
		}
		detail.Tabs = append(detail.Tabs, Tab{
			Category: known,
			Label:    known.Label(),
			Count:    counts[known],
			Active:   known == category,
		})
	}

	tabRows := filterRowsByCategory(visible, category)
	if category == CategoryLines {
		detail.Lines = lineGroups(game, tabRows, mode, q.Signals, breadth)
	} else {
		detail.Players = playerGroups(game, tabRows, mode, q.Signals, breadth)
	}

	sectionRows := visible
	if narrowCat, ok := narrowCategory(q.Category); ok {
		sectionRows = filterRowsByCategory(visible, narrowCat)
	}
	switch groupBy {
	case GroupByCategory:
		detail.Sections = categorySections(game, sectionRows, mode, q.Signals, breadth)
	case GroupByPlayer:
		detail.Sections = playerSections(game, sectionRows, mode, q.Signals, breadth)
	case GroupByGrade:
		detail.Sections = gradeSections(game, sectionRows, mode, q.Signals, breadth)
	}
	return detail
}

func detailTeam(game db.Game, requested string) string {
	trimmed := strings.TrimSpace(requested)
	if trimmed == "" {
		return ""
	}
	if strings.EqualFold(trimmed, game.AwayTeam) {
		return game.AwayTeam
	}
	if strings.EqualFold(trimmed, game.HomeTeam) {
		return game.HomeTeam
	}
	return ""
}

func detailGroupBy(mode GroupBy) GroupBy {
	switch mode {
	case GroupByCategory, GroupByPlayer, GroupByGrade:
		return mode
	default:
		return GroupByCategory
	}
}

func narrowCategory(requested Category) (Category, bool) {
	switch requested {
	case CategoryLines,
		CategoryTeamTotals,
		CategoryPassing,
		CategoryRushing,
		CategoryReceiving,
		CategoryTDs,
		CategoryKicking,
		CategoryDefense:
		return foldCategory(requested), true
	default:
		return "", false
	}
}

func filterRowsByCategory(rows []Row, category Category) []Row {
	out := make([]Row, 0, len(rows))
	for _, row := range rows {
		if foldCategory(row.Category) == category {
			out = append(out, row)
		}
	}
	return out
}

func categorySections(
	game db.Game,
	rows []Row,
	mode Sort,
	signals BoardSignals,
	breadth map[string]int,
) []DetailSection {
	byCategory := make(map[Category][]Row, len(tabCategories))
	for _, row := range rows {
		cat := foldCategory(row.Category)
		byCategory[cat] = append(byCategory[cat], row)
	}
	var sections []DetailSection
	for _, cat := range tabCategories {
		catRows := byCategory[cat]
		if len(catRows) == 0 {
			continue
		}
		if cat == CategoryLines {
			sections = append(sections, DetailSection{
				Key:   string(cat),
				Label: "Game lines",
				Count: len(catRows),
				Lines: lineGroups(game, catRows, mode, signals, breadth),
			})
			continue
		}
		byMarket := make(map[string][]Row)
		markets := make([]string, 0, 4)
		for _, row := range catRows {
			if _, ok := byMarket[row.Market]; !ok {
				markets = append(markets, row.Market)
			}
			byMarket[row.Market] = append(byMarket[row.Market], row)
		}
		sort.SliceStable(markets, func(i, j int) bool {
			if marketRank(markets[i]) != marketRank(markets[j]) {
				return marketRank(markets[i]) < marketRank(markets[j])
			}
			return markets[i] < markets[j]
		})
		for _, market := range markets {
			mRows := byMarket[market]
			lines := lineGroups(game, mRows, mode, signals, breadth)
			sections = append(sections, DetailSection{
				Key:    strings.ToLower(market),
				Market: market,
				Label:  marketSectionHeading(market),
				Count:  len(lines),
				Lines:  lines,
			})
		}
	}
	return sections
}

func marketSectionHeading(m string) string {
	if h := market.SectionHeading(m); h != "" {
		return h
	}
	if label := db.MarketLabel(m); label != "" {
		return label
	}
	return m
}

func playerSections(game db.Game, rows []Row, mode Sort, signals BoardSignals, breadth map[string]int) []DetailSection {
	var playerRows, gameLineRows []Row
	for _, row := range rows {
		if isPlayerMarket(row.Market) || row.PlayerName != "" {
			playerRows = append(playerRows, row)
		} else {
			gameLineRows = append(gameLineRows, row)
		}
	}
	var sections []DetailSection
	if len(playerRows) > 0 {
		sections = append(sections, DetailSection{
			Key:     "players",
			Label:   "Players",
			Count:   len(playerRows),
			Players: playerGroups(game, playerRows, mode, signals, breadth),
		})
	}
	if len(gameLineRows) > 0 {
		sections = append(sections, DetailSection{
			Key:   "lines",
			Label: "Game lines",
			Count: len(gameLineRows),
			Lines: lineGroups(game, gameLineRows, mode, signals, breadth),
		})
	}
	return sections
}

func gradeSections(game db.Game, rows []Row, mode Sort, signals BoardSignals, breadth map[string]int) []DetailSection {
	tagOrder := analyzer.PriceTags()
	buckets := make(map[analyzer.PriceTag][]Row, len(tagOrder)+1)
	for _, row := range rows {
		tag := row.Report.Value.Tag
		switch tag {
		case analyzer.PriceTagGood, analyzer.PriceTagFair, analyzer.PriceTagRipOff:
			buckets[tag] = append(buckets[tag], row)
		default:
			buckets[""] = append(buckets[""], row)
		}
	}
	var sections []DetailSection
	for _, tag := range tagOrder {
		bucketRows := buckets[tag]
		if len(bucketRows) == 0 {
			continue
		}
		sortGradeRows(game, bucketRows, mode, signals, breadth)
		sections = append(sections, DetailSection{
			Key:     "price_" + tag.Slug(),
			Label:   string(tag),
			Badge:   string(tag),
			Count:   len(bucketRows),
			Options: bucketRows,
		})
	}
	if ungraded := buckets[""]; len(ungraded) > 0 {
		sortGradeRows(game, ungraded, mode, signals, breadth)
		sections = append(sections, DetailSection{
			Key:     "ungraded",
			Label:   "Ungraded",
			Count:   len(ungraded),
			Options: ungraded,
		})
	}
	return sections
}

func sortGradeRows(game db.Game, rows []Row, mode Sort, signals BoardSignals, breadth map[string]int) {
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i], rows[j]
		if left.Report.Value.Score != right.Report.Value.Score {
			return left.Report.Value.Score > right.Report.Value.Score
		}
		switch mode {
		case SortPopular:
			leftPop := rowPopularityScore(left, signals, breadth)
			rightPop := rowPopularityScore(right, signals, breadth)
			if leftPop != rightPop {
				return leftPop > rightPop
			}
		case SortHit:
			if a, b := rowHitProb(left), rowHitProb(right); a != b {
				return a > b
			}
		case SortOdds:
			if a, b := rowDecimalPrice(left), rowDecimalPrice(right); a != b {
				return a < b
			}
		case SortLine:
			if a, b := rowLineValue(left), rowLineValue(right); a != b {
				return a > b
			}
		case SortMatchup:
			if a, b := rowSignalScore(game, left, signals), rowSignalScore(game, right, signals); a != b {
				return a > b
			}
		case SortPlayer:
			if left.PlayerName != right.PlayerName {
				if left.PlayerName == "" {
					return false
				}
				if right.PlayerName == "" {
					return true
				}
				return left.PlayerName < right.PlayerName
			}
		}
		if categoryOrder(left.Category) != categoryOrder(right.Category) {
			return categoryOrder(left.Category) < categoryOrder(right.Category)
		}
		return left.Text < right.Text
	})
}

func rowDecimalPrice(row Row) float64 {
	if row.Odds == 0 {
		return math.Inf(1)
	}
	return parlay.AmericanToDecimal(row.Odds)
}

func rowLineValue(row Row) float64 {
	if row.Line == nil {
		return math.Inf(-1)
	}
	return *row.Line
}

// tabCategories lists the open game's tabs in display order.
var tabCategories = []Category{
	CategoryLines,
	CategoryPassing,
	CategoryRushing,
	CategoryReceiving,
	CategoryTDs,
	CategoryKicking,
	CategoryDefense,
}

// foldCategory maps a row's category to the tab that shows it. Team totals fold
// into Lines, and an unknown category reads as Lines.
func foldCategory(category Category) Category {
	switch category {
	case CategoryTeamTotals:
		return CategoryLines
	case CategoryPassing, CategoryRushing, CategoryReceiving, CategoryTDs, CategoryKicking, CategoryDefense:
		return category
	default:
		return CategoryLines
	}
}

// tabCounts counts the visible paired lines in each tab, folding team totals
// into Lines so pill counts match the sum of their market cards.
func tabCounts(rows []Row) map[Category]int {
	counts := make(map[Category]int, len(tabCategories))
	seen := make(map[Category]map[string]struct{}, len(tabCategories))
	for _, row := range rows {
		cat := foldCategory(row.Category)
		if seen[cat] == nil {
			seen[cat] = make(map[string]struct{})
		}
		key := lineKey(row)
		if _, ok := seen[cat][key]; ok {
			continue
		}
		seen[cat][key] = struct{}{}
		counts[cat]++
	}
	return counts
}

// tabCategory picks the tab to show. A requested tab with rows wins; otherwise
// the detail falls back to Lines, then to the first tab with rows.
func tabCategory(requested Category, counts map[Category]int) Category {
	wanted := foldCategory(requested)
	if counts[wanted] > 0 {
		return wanted
	}
	if counts[CategoryLines] > 0 {
		return CategoryLines
	}
	for _, category := range tabCategories {
		if counts[category] > 0 {
			return category
		}
	}
	return CategoryLines
}

// detailSort resolves the open game's sort. Anything unknown reads as popular.
func detailSort(mode Sort) Sort {
	switch mode {
	case SortPopular, SortGrade, SortHit, SortPlayer, SortOdds, SortLine, SortMatchup:
		return mode
	default:
		return SortPopular
	}
}

// rowsForGame returns one game's built rows.
func rowsForGame(rows []Row, gameID string) []Row {
	gameRows := make([]Row, 0, len(rows))
	for _, row := range rows {
		if row.GameID == gameID {
			gameRows = append(gameRows, row)
		}
	}
	return gameRows
}

// Pair folds one game's built rows into one group per line. Spreads,
// moneylines, and game totals key on market alone, team totals key on market
// and team, and player props key on market and canonical player, so Over and
// Under stay on one row even across differing book lines. Each group's options
// come back in a fixed order: away before home for a spread or moneyline, Over
// before Under for a total or prop, and the single Yes of an anytime touchdown.
// A line with only one stored side keeps one option.
func Pair(game db.Game, rows []Row) []LineGroup {
	groups := make([]LineGroup, 0, len(rows))
	index := make(map[string]int, len(rows))
	var altRows []Row
	for _, row := range rows {
		if row.IsAlt {
			altRows = append(altRows, row)
			continue
		}
		key := lineKey(row)
		if at, ok := index[key]; ok {
			groups[at].Options = append(groups[at].Options, row)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, newLineGroup(row))
	}
	for i := range groups {
		sortOptions(game, groups[i].Options)
	}
	if len(altRows) > 0 {
		attachAltGroups(game, &groups, index, altRows)
	}
	return groups
}

func attachAltGroups(game db.Game, groups *[]LineGroup, parentIndex map[string]int, altRows []Row) {
	type altEntry struct {
		parentKey string
		group     LineGroup
	}
	altGroups := make([]altEntry, 0, len(altRows))
	altIndex := make(map[string]int, len(altRows))
	for _, row := range altRows {
		pKey := lineKey(row)
		aKey := pKey + "|" + db.FormatLineKey(row.Line)
		if at, ok := altIndex[aKey]; ok {
			altGroups[at].group.Options = append(altGroups[at].group.Options, row)
			continue
		}
		altIndex[aKey] = len(altGroups)
		altGroups = append(altGroups, altEntry{
			parentKey: pKey,
			group:     newLineGroup(row),
		})
	}

	altsByParent := make(map[string][]LineGroup)
	parentOrder := make([]string, 0, len(altGroups))
	firstAltByParent := make(map[string]Row)
	for i := range altGroups {
		entry := &altGroups[i]
		sortOptions(game, entry.group.Options)
		if _, ok := altsByParent[entry.parentKey]; !ok {
			parentOrder = append(parentOrder, entry.parentKey)
			firstAltByParent[entry.parentKey] = entry.group.Options[0]
		}
		altsByParent[entry.parentKey] = append(altsByParent[entry.parentKey], entry.group)
	}

	for _, pKey := range parentOrder {
		alts := altsByParent[pKey]
		sort.SliceStable(alts, func(i, j int) bool {
			if a, b := lineValue(alts[i].Line), lineValue(alts[j].Line); a != b {
				return a < b
			}
			return lineGroupLess(alts[i], alts[j])
		})
		at, ok := parentIndex[pKey]
		if !ok {
			parent := newLineGroup(firstAltByParent[pKey])
			parent.Line = nil
			parent.Options = nil
			at = len(*groups)
			parentIndex[pKey] = at
			*groups = append(*groups, parent)
		}
		(*groups)[at].Alts = alts
		for i := range alts {
			for j := range alts[i].Options {
				if alts[i].Options[j].Picked != 0 {
					picked := alts[i].Options[j]
					(*groups)[at].PickedAlt = &picked
					break
				}
			}
			if (*groups)[at].PickedAlt != nil {
				break
			}
		}
	}
}

// HoldsLeg reports whether the line group carries the leg's selection. A picked
// option matches by ID; a just-deleted or unpicked leg matches by its fields.
func (g LineGroup) HoldsLeg(leg db.Leg) bool {
	for _, option := range g.Options {
		if (leg.ID != 0 && option.Picked == leg.ID) || option.MatchesLeg(leg) {
			return true
		}
	}
	for _, alt := range g.Alts {
		if alt.HoldsLeg(leg) {
			return true
		}
	}
	return false
}

// LineGroupForLeg applies signals to game's rows, pairs them into line groups,
// and returns the group holding leg, if any.
func LineGroupForLeg(game db.Game, rows []Row, leg db.Leg, signals BoardSignals) (LineGroup, bool) {
	gameRows := ApplySignals(game, rowsForGame(rows, game.ID), signals)
	for _, group := range Pair(game, gameRows) {
		if group.HoldsLeg(leg) {
			return group, true
		}
	}
	return LineGroup{}, false
}

// lineGroups pairs rows into one group per line and then orders the groups for
// the detail's sort.
func lineGroups(game db.Game, rows []Row, mode Sort, signals BoardSignals, breadth map[string]int) []LineGroup {
	groups := Pair(game, rows)
	sortLineGroups(game, groups, mode, signals, breadth)
	return groups
}

// lineKey names the line a row sits on.
func lineKey(row Row) string {
	if isPlayerMarket(row.Market) || row.PlayerName != "" {
		return row.Market + "|" + canonicalPlayerKey(row.PlayerID, row.PlayerName, row.Team)
	}
	return LineKey(row.Market, row.Team, row.PlayerName, row.Line)
}

// LineKey names the line a selection sits on. A spread, moneyline, or total
// puts both sides on one line, a team total keys on its market and team, and a
// player prop keys on its market and canonical player.
func LineKey(market, team, player string, line *float64) string {
	switch market {
	case "SPREAD", "ML", "TOTAL":
		return market
	case "TEAM_TOTAL":
		return market + "|" + team
	default:
		if isPlayerMarket(market) || player != "" {
			return market + "|" + canonicalPlayerKey("", player, team)
		}
		return strings.Join([]string{market, team, player, lineText(line)}, "|")
	}
}

// newLineGroup starts a group from its first row. A game-wide line carries no
// team of its own.
func newLineGroup(row Row) LineGroup {
	group := LineGroup{
		Market:      row.Market,
		Player:      row.PlayerName,
		PlayerID:    row.PlayerID,
		Position:    row.Position,
		HeadshotURL: row.HeadshotURL,
		Jersey:      row.Jersey,
		Label:       marketHeading(row.Market),
		Line:        row.Line,
		Options:     []Row{row},
	}
	switch row.Market {
	case "SPREAD", "ML", "TOTAL":
		// The teams and the number already live on the options.
	default:
		group.Team = row.Team
	}
	return group
}

// marketHeading is the label a line group shows above its sides.
func marketHeading(market string) string {
	switch market {
	case "SPREAD":
		return "Spread"
	case "ML":
		return "Moneyline"
	case "TOTAL":
		return "Total"
	case "TEAM_TOTAL":
		return "Team total"
	default:
		return db.MarketLabel(market)
	}
}

// sortOptions orders one line's sides: away then home for a spread or
// moneyline, Over then Under for a total or a prop, and the single Yes for an
// anytime touchdown. The remaining fields break a tie the same way every time.
func sortOptions(game db.Game, options []Row) {
	sort.SliceStable(options, func(i, j int) bool {
		left, right := options[i], options[j]
		if optionRank(game, left) != optionRank(game, right) {
			return optionRank(game, left) < optionRank(game, right)
		}
		if left.Side != right.Side {
			return left.Side < right.Side
		}
		if left.Team != right.Team {
			return left.Team < right.Team
		}
		if a, b := lineValue(left.Line), lineValue(right.Line); a != b {
			return a < b
		}
		return left.Text < right.Text
	})
}

// optionRank is a side's position on its line.
func optionRank(game db.Game, row Row) int {
	switch row.Market {
	case "SPREAD", "ML":
		switch row.Team {
		case game.AwayTeam:
			return 0
		case game.HomeTeam:
			return 1
		default:
			return 2
		}
	default:
		switch row.Side {
		case "OVER", "YES":
			return 0
		case "UNDER":
			return 1
		default:
			return 2
		}
	}
}

// lineText prints an optional line for a grouping key.
func lineText(line *float64) string {
	if line == nil {
		return ""
	}
	return formatLine(*line)
}

// sortLineGroups orders line groups by the detail's sort, falling back to the
// market order for ties.
func sortLineGroups(game db.Game, groups []LineGroup, mode Sort, signals BoardSignals, breadth map[string]int) {
	sort.SliceStable(groups, func(i, j int) bool {
		left, right := groups[i], groups[j]
		switch mode {
		case SortPopular:
			leftPop := groupPopularityScore(left, signals, breadth)
			rightPop := groupPopularityScore(right, signals, breadth)
			if leftPop != rightPop {
				return leftPop > rightPop
			}
			if a, b := groupGradeScore(left), groupGradeScore(right); a != b {
				return a > b
			}
		case SortGrade:
			if a, b := groupGradeScore(left), groupGradeScore(right); a != b {
				return a > b
			}
		case SortHit:
			if a, b := groupHitProb(left), groupHitProb(right); a != b {
				return a > b
			}
			if a, b := groupGradeScore(left), groupGradeScore(right); a != b {
				return a > b
			}
		case SortOdds:
			if a, b := shortestPrice(left), shortestPrice(right); a != b {
				return a < b
			}
		case SortLine:
			if a, b := highestLine(left), highestLine(right); a != b {
				return a > b
			}
		case SortPlayer:
			if left.Player != right.Player {
				if left.Player == "" {
					return false
				}
				if right.Player == "" {
					return true
				}
				return left.Player < right.Player
			}
		case SortMatchup:
			if a, b := groupSignalScore(game, left, signals), groupSignalScore(game, right, signals); a != b {
				return a > b
			}
			if a, b := groupGradeScore(left), groupGradeScore(right); a != b {
				return a > b
			}
		}
		return lineGroupLess(left, right)
	})
}

func groupGradeScore(group LineGroup) int {
	best := -1
	for _, option := range group.Options {
		if option.Report.Value.Tag == "" {
			continue
		}
		if option.Report.Value.Score > best {
			best = option.Report.Value.Score
		}
	}
	return best
}

// lineGroupLess is the natural order: the game lines first, then props by
// category and stat, then by team and number.
func lineGroupLess(left, right LineGroup) bool {
	if marketRank(left.Market) != marketRank(right.Market) {
		return marketRank(left.Market) < marketRank(right.Market)
	}
	if categoryOrder(categoryFor(left.Market)) != categoryOrder(categoryFor(right.Market)) {
		return categoryOrder(categoryFor(left.Market)) < categoryOrder(categoryFor(right.Market))
	}
	if left.Label != right.Label {
		return left.Label < right.Label
	}
	if left.Team != right.Team {
		return left.Team < right.Team
	}
	if a, b := lineValue(left.Line), lineValue(right.Line); a != b {
		return a < b
	}
	if left.Player != right.Player {
		return left.Player < right.Player
	}
	return left.PlayerID < right.PlayerID
}

// marketRank is a market's canonical display order: game lines first, then
// player props in a fixed stat order inside each category.
func marketRank(m string) int {
	return market.DisplayRank(m)
}

func rowHitProb(row Row) float64 {
	if row.Report.Hit.Prob > 0 && row.Report.Hit.Prob < 1 {
		return row.Report.Hit.Prob
	}
	return -1
}

func groupHitProb(group LineGroup) float64 {
	best := -1.0
	for _, option := range group.Options {
		if p := rowHitProb(option); p > best {
			best = p
		}
	}
	return best
}

func playerHitProb(player PlayerGroup) float64 {
	best := -1.0
	for _, line := range player.Lines {
		if p := groupHitProb(line); p > best {
			best = p
		}
	}
	return best
}

// shortestPrice is a line's best price as decimal odds, preferring a priced
// side. A line with no price sorts last.
func shortestPrice(group LineGroup) float64 {
	best := math.Inf(1)
	for _, option := range group.Options {
		if option.Odds == 0 {
			continue
		}
		if decimal := parlay.AmericanToDecimal(option.Odds); decimal < best {
			best = decimal
		}
	}
	return best
}

// highestLine is a line's largest number, with a missing line sorting last.
func highestLine(group LineGroup) float64 {
	highest := math.Inf(-1)
	for _, option := range group.Options {
		if option.Line != nil && *option.Line > highest {
			highest = *option.Line
		}
	}
	return highest
}

// lineValue is an optional line as a number, with a missing line sorting first.
func lineValue(line *float64) float64 {
	if line == nil {
		return math.Inf(-1)
	}
	return *line
}

// playerGroups folds prop rows into one card per player, clustering a player's
// markets under their name.
func playerGroups(game db.Game, rows []Row, mode Sort, signals BoardSignals, breadth map[string]int) []PlayerGroup {
	order := make([]string, 0, len(rows))
	byPlayer := make(map[string][]Row, len(rows))
	for _, row := range rows {
		key := playerKey(row)
		if _, ok := byPlayer[key]; !ok {
			order = append(order, key)
		}
		byPlayer[key] = append(byPlayer[key], row)
	}

	players := make([]PlayerGroup, 0, len(order))
	for _, key := range order {
		playerRows := byPlayer[key]
		first := playerRows[0]
		lines := Pair(game, playerRows)
		sort.SliceStable(lines, func(i, j int) bool {
			return lineGroupLess(lines[i], lines[j])
		})
		players = append(players, PlayerGroup{
			Name:        first.PlayerName,
			PlayerID:    first.PlayerID,
			Position:    first.Position,
			HeadshotURL: first.HeadshotURL,
			Jersey:      first.Jersey,
			Team:        first.Team,
			Lines:       lines,
		})
	}
	sortPlayers(game, players, mode, signals, breadth)
	return players
}

// playerKey identifies one player's card. A roster ID wins; otherwise the name
// and team keep two players with the same name apart.
func playerKey(row Row) string {
	return canonicalPlayerKey(row.PlayerID, row.PlayerName, row.Team)
}

// canonicalPlayerKey identifies one player across raw name spellings. A roster
// ID wins; otherwise the normalized name and team keep two players with the
// same name apart.
func canonicalPlayerKey(playerID, playerName, team string) string {
	if playerID != "" {
		return "id:" + playerID
	}
	return "name:" + normalize(playerName) + "|" + team
}

// sortPlayers orders player cards for the sort, falling back to the player's
// name.
func sortPlayers(game db.Game, players []PlayerGroup, mode Sort, signals BoardSignals, breadth map[string]int) {
	sort.SliceStable(players, func(i, j int) bool {
		left, right := players[i], players[j]
		switch mode {
		case SortPopular:
			leftPop := playerPopularityScore(left, signals, breadth)
			rightPop := playerPopularityScore(right, signals, breadth)
			if leftPop != rightPop {
				return leftPop > rightPop
			}
			if a, b := playerGradeScore(left), playerGradeScore(right); a != b {
				return a > b
			}
		case SortGrade:
			if a, b := playerGradeScore(left), playerGradeScore(right); a != b {
				return a > b
			}
		case SortHit:
			if a, b := playerHitProb(left), playerHitProb(right); a != b {
				return a > b
			}
			if a, b := playerGradeScore(left), playerGradeScore(right); a != b {
				return a > b
			}
		case SortOdds:
			if a, b := playerPrice(left), playerPrice(right); a != b {
				return a < b
			}
		case SortLine:
			if a, b := playerLine(left), playerLine(right); a != b {
				return a > b
			}
		case SortMatchup:
			if a, b := playerSignalScore(game, left, signals), playerSignalScore(game, right, signals); a != b {
				return a > b
			}
			if a, b := playerGradeScore(left), playerGradeScore(right); a != b {
				return a > b
			}
		}
		return playerLess(left, right)
	})
}

func playerMarketBreadth(rows []Row) map[string]int {
	markets := make(map[string]map[string]struct{}, len(rows))
	for _, row := range rows {
		if !isPlayerMarket(row.Market) && row.PlayerName == "" {
			continue
		}
		key := playerKey(row)
		set := markets[key]
		if set == nil {
			set = make(map[string]struct{})
			markets[key] = set
		}
		set[row.Market] = struct{}{}
	}
	counts := make(map[string]int, len(markets))
	for key, set := range markets {
		counts[key] = len(set)
	}
	return counts
}

func gameLinePopularityTier(market string) (int, bool) {
	switch market {
	case "SPREAD":
		return 400, true
	case "TOTAL":
		return 300, true
	case "ML":
		return 200, true
	case "TEAM_TOTAL":
		return 100, true
	default:
		return 0, false
	}
}

func playerUsagePopularityScore(playerID string, signals BoardSignals) int {
	if playerID == "" || len(signals.PlayerUsage) == 0 {
		return 0
	}
	usage := signals.PlayerUsage[playerID]
	if usage == nil {
		return 0
	}
	snap := clamp01(usage.EffectiveSnapAvg())
	targets := clamp01(usage.EffectiveTargetShare() / 0.30)
	wopr := clamp01(usage.RecentWOPR() / 0.75)
	carries := clamp01(usage.AverageCarries() / 20.0)
	return int(math.Round(snap*20 + targets*15 + wopr*15 + carries*10))
}

func marketBreadthScore(key string, breadth map[string]int) int {
	return min(breadth[key]*5, 25)
}

func lineProminenceScore(m string, line *float64, bestImplied float64) int {
	if m == market.AnytimeTD || line == nil {
		if bestImplied <= 0 {
			return 0
		}
		return int(math.Round(clamp01(bestImplied) * 15))
	}
	scale := market.ProminenceScale(m)
	if scale <= 0 {
		scale = 100.0
	}
	return int(math.Round(clamp01(*line/scale) * 15))
}

func groupBestImpliedProb(group LineGroup) float64 {
	best := 0.0
	for _, option := range group.Options {
		if option.Odds == 0 {
			continue
		}
		if prob := parlay.ImpliedProb(option.Odds); prob > best {
			best = prob
		}
	}
	return best
}

func groupPopularityScore(group LineGroup, signals BoardSignals, breadth map[string]int) int {
	if tier, ok := gameLinePopularityTier(group.Market); ok {
		return tier
	}
	key := canonicalPlayerKey(group.PlayerID, group.Player, group.Team)
	return playerUsagePopularityScore(group.PlayerID, signals) +
		marketBreadthScore(key, breadth) +
		lineProminenceScore(group.Market, group.Line, groupBestImpliedProb(group))
}

func playerPopularityScore(player PlayerGroup, signals BoardSignals, breadth map[string]int) int {
	key := canonicalPlayerKey(player.PlayerID, player.Name, player.Team)
	bestProminence := 0
	for _, line := range player.Lines {
		if p := lineProminenceScore(line.Market, line.Line, groupBestImpliedProb(line)); p > bestProminence {
			bestProminence = p
		}
	}
	return playerUsagePopularityScore(player.PlayerID, signals) +
		marketBreadthScore(key, breadth) +
		bestProminence
}

func rowPopularityScore(row Row, signals BoardSignals, breadth map[string]int) int {
	if tier, ok := gameLinePopularityTier(row.Market); ok {
		return tier
	}
	key := playerKey(row)
	implied := 0.0
	if row.Odds != 0 {
		implied = parlay.ImpliedProb(row.Odds)
	}
	return playerUsagePopularityScore(row.PlayerID, signals) +
		marketBreadthScore(key, breadth) +
		lineProminenceScore(row.Market, row.Line, implied)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func playerGradeScore(player PlayerGroup) int {
	best := -1
	for _, line := range player.Lines {
		if score := groupGradeScore(line); score > best {
			best = score
		}
	}
	return best
}

// playerLess orders players by name, with an unnamed card last.
func playerLess(left, right PlayerGroup) bool {
	if left.Name != right.Name {
		if left.Name == "" {
			return false
		}
		if right.Name == "" {
			return true
		}
		return left.Name < right.Name
	}
	if left.Team != right.Team {
		return left.Team < right.Team
	}
	return left.PlayerID < right.PlayerID
}

// playerPrice is a player's best price across their lines.
func playerPrice(player PlayerGroup) float64 {
	best := math.Inf(1)
	for _, line := range player.Lines {
		if price := shortestPrice(line); price < best {
			best = price
		}
	}
	return best
}

// playerLine is a player's largest line across their markets.
func playerLine(player PlayerGroup) float64 {
	highest := math.Inf(-1)
	for _, line := range player.Lines {
		if guess := highestLine(line); guess > highest {
			highest = guess
		}
	}
	return highest
}

// gameLines folds one game's built rows into its spread, total, and moneyline
// summaries. A market with no stored row stays nil.
func gameLines(game db.Game, rows []Row) GameLines {
	var lines GameLines
	for _, row := range rows {
		switch row.Market {
		case "SPREAD":
			switch row.Team {
			case game.AwayTeam:
				if lines.Spread == nil {
					lines.Spread = &LineSummary{}
				}
				lines.Spread.AwayLine = spreadLine(row.Line)
				lines.Spread.AwayOdds = priceText(row.Odds)
			case game.HomeTeam:
				if lines.Spread == nil {
					lines.Spread = &LineSummary{}
				}
				lines.Spread.HomeLine = spreadLine(row.Line)
				lines.Spread.HomeOdds = priceText(row.Odds)
			}
		case "ML":
			switch row.Team {
			case game.AwayTeam:
				if lines.Moneyline == nil {
					lines.Moneyline = &LineSummary{}
				}
				lines.Moneyline.AwayOdds = priceText(row.Odds)
			case game.HomeTeam:
				if lines.Moneyline == nil {
					lines.Moneyline = &LineSummary{}
				}
				lines.Moneyline.HomeOdds = priceText(row.Odds)
			}
		case "TOTAL":
			if lines.Total == nil {
				lines.Total = &LineSummary{}
			}
			if row.Line != nil {
				lines.Total.Line = formatLine(*row.Line)
			}
			switch row.Side {
			case "OVER":
				lines.Total.OverOdds = priceText(row.Odds)
			case "UNDER":
				lines.Total.UnderOdds = priceText(row.Odds)
			}
		}
	}
	return lines
}

// propCount counts a game's prop rows, the same rows the props sync owns.
func propCount(rows []Row) int {
	count := 0
	for _, row := range rows {
		if row.Category != CategoryLines {
			count++
		}
	}
	return count
}

// spreadLine prints a spread with its sign, or nothing when the line is
// missing.
func spreadLine(line *float64) string {
	if line == nil {
		return ""
	}
	return signedSpread(*line)
}

// priceText prints an American price with a plus sign when positive. A zero
// price reads as a missing one.
func priceText(odds int) string {
	if odds == 0 {
		return ""
	}
	if odds > 0 {
		return "+" + strconv.Itoa(odds)
	}
	return strconv.Itoa(odds)
}

// rowMatches reports whether needle appears in a row's text, teams, player, or
// matchup. needle is already normalized.
func rowMatches(row Row, game db.Game, needle string) bool {
	haystack := []string{
		row.Text,
		row.Team,
		row.PlayerName,
		game.AwayTeam,
		game.HomeTeam,
		game.AwayName,
		game.HomeName,
		game.AwayTeam + " @ " + game.HomeTeam,
		game.AwayName + " at " + game.HomeName,
	}
	for _, part := range haystack {
		if part != "" && strings.Contains(normalize(part), needle) {
			return true
		}
	}
	return false
}

// gameMatchesQuery reports whether an empty query, a team, a venue, or a
// roster player makes a game worth showing.
func gameMatchesQuery(game db.Game, index *rosterIndex, needle string) bool {
	if needle == "" {
		return true
	}
	for _, part := range []string{
		game.AwayTeam, game.HomeTeam, game.AwayName, game.HomeName,
		db.StringValue(game.VenueName), db.StringValue(game.VenueID),
		game.AwayTeam + " @ " + game.HomeTeam,
		game.AwayName + " at " + game.HomeName,
	} {
		if part != "" && strings.Contains(normalize(part), needle) {
			return true
		}
	}
	if index == nil {
		return false
	}
	for _, team := range [2]string{game.AwayTeam, game.HomeTeam} {
		for _, entry := range index.byGameTeam[team] {
			if entry.normFull == "" {
				continue
			}
			if strings.Contains(entry.normFull, needle) || strings.Contains(needle, entry.normFull) {
				return true
			}
		}
	}
	return false
}

// sortRows orders rows by kickoff, then by the stable tiebreaks a list needs.
func sortRows(rows []Row) {
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i], rows[j]
		if !left.Kickoff.Equal(right.Kickoff) {
			return left.Kickoff.Before(right.Kickoff)
		}
		if left.GameID != right.GameID {
			return left.GameID < right.GameID
		}
		if categoryOrder(left.Category) != categoryOrder(right.Category) {
			return categoryOrder(left.Category) < categoryOrder(right.Category)
		}
		return left.Text < right.Text
	})
}

// categoryOrder is a category's position in the chip list.
func categoryOrder(category Category) int {
	for i, known := range Categories {
		if known == category {
			return i
		}
	}
	return len(Categories)
}

// normalize delegates to db.NormalizePlayerName so board matching and ingest
// share one canonical normalizer.
func normalize(value string) string {
	return db.NormalizePlayerName(value)
}

// signedSpread prints a spread with a plus on a positive number.
func signedSpread(line float64) string {
	if line > 0 {
		return "+" + formatLine(line)
	}
	return formatLine(line)
}

// formatLine prints a line without a trailing zero.
func formatLine(line float64) string {
	return strconv.FormatFloat(line, 'g', -1, 64)
}
