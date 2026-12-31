package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/signals"
)

// SignalSort orders a signal list. Strength is the default.
type SignalSort string

// The ways the Signals screen can order its legs.
const (
	SignalSortStrength SignalSort = "strength"
	SignalSortChance   SignalSort = "chance"
	SignalSortKickoff  SignalSort = "kickoff"
)

// ParseSignalSort normalizes a raw sort string, falling back to
// SignalSortStrength when empty or unrecognized.
func ParseSignalSort(raw string) SignalSort {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(SignalSortChance):
		return SignalSortChance
	case string(SignalSortKickoff):
		return SignalSortKickoff
	default:
		return SignalSortStrength
	}
}

// SignalReason explains why a leg matched the signal being listed.
type SignalReason struct {
	EV        analyzer.ExpectedValue // +EV
	Market    analyzer.MarketRead    // Good Price
	KeyNumber bool                   // Good Price: on the good side of a key number
	Cues      []StatsCue             // Promising Picks
}

// SignalLeg is one listed leg paired with the reason it matched.
type SignalLeg struct {
	Row    Row
	Reason SignalReason
}

// SignalQuery filters, orders, and limits a signal list.
type SignalQuery struct {
	Signal   SignalFilter
	Window   Window
	Category Category
	GameID   string
	Sort     SignalSort // zero value is strength; unknown reads as strength
	Limit    int        // at most this many legs; zero or less returns every match
}

// SignalList is one signal's scoped legs and the counts the screen's tabs and
// filters show.
type SignalList struct {
	Legs       []SignalLeg
	Total      int                  // matches after every filter
	Counts     map[SignalFilter]int // window only: equals the board's chips
	Categories map[Category]int     // this signal and window, before market and game filters
	Games      map[string]int       // same scope as Categories
}

type signalMatch struct {
	row          Row
	strength     float64
	pointsBetter float64
	hit          float64
	kickoff      time.Time
	identity     string
}

// BuildSignalList filters rows to one signal, window, category, and game,
// orders them by the requested sort, and attaches a typed reason to the legs
// that survive the limit. Picked rows never appear and never count.
func BuildSignalList(
	rows []Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
	q SignalQuery,
) SignalList {
	signal := normalizeListSignal(q.Signal)
	mode := q.Sort
	if mode != SignalSortChance && mode != SignalSortKickoff {
		mode = SignalSortStrength
	}

	windowRows := make([]Row, 0, len(rows))
	for _, row := range rows {
		if q.Window != "" && row.Window != q.Window {
			continue
		}
		windowRows = append(windowRows, row)
	}
	counts := countSignals(windowRows)

	categories := make(map[Category]int)
	gameCounts := make(map[string]int)
	matches := make([]signalMatch, 0)
	for _, row := range windowRows {
		if row.Picked != 0 || !row.MatchesSignal(signal) {
			continue
		}
		categories[foldCategory(row.Category)]++
		gameCounts[row.GameID]++
		matches = append(matches, newSignalMatch(row, signal, games, stats))
	}

	wantCategory, filterCategory := narrowCategory(q.Category)
	gameFilter := ""
	if q.GameID != "" && gameCounts[q.GameID] > 0 {
		gameFilter = q.GameID
	}
	filtered := matches[:0]
	for _, match := range matches {
		if filterCategory && foldCategory(match.row.Category) != wantCategory {
			continue
		}
		if gameFilter != "" && match.row.GameID != gameFilter {
			continue
		}
		filtered = append(filtered, match)
	}
	matches = filtered

	slices.SortStableFunc(matches, func(left, right signalMatch) int {
		return compareSignalMatches(left, right, mode)
	})

	total := len(matches)
	limit := q.Limit
	if limit <= 0 || limit > total {
		limit = total
	}
	legs := make([]SignalLeg, 0, limit)
	for _, match := range matches[:limit] {
		game := games[match.row.GameID]
		legs = append(legs, SignalLeg{
			Row:    match.row,
			Reason: buildSignalReason(signal, match.row, game, stats),
		})
	}
	return SignalList{
		Legs:       legs,
		Total:      total,
		Counts:     counts,
		Categories: categories,
		Games:      gameCounts,
	}
}

func normalizeListSignal(signal SignalFilter) SignalFilter {
	switch signal {
	case SignalEV, SignalGoodPrice, SignalStats:
		return signal
	default:
		return SignalEV
	}
}

func newSignalMatch(
	row Row,
	signal SignalFilter,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
) signalMatch {
	game := games[row.GameID]
	match := signalMatch{
		row:      row,
		hit:      row.Report.Hit.Prob,
		kickoff:  row.Kickoff,
		identity: signalSelectionIdentity(row),
	}
	if match.kickoff.IsZero() {
		match.kickoff = game.Kickoff
	}
	switch signal {
	case SignalGoodPrice:
		match.strength = float64(row.Report.Value.Score)
		match.pointsBetter = analyzer.ReadMarket(RowToAnalyzerLeg(row), game).PointsBetter
	case SignalStats:
		playerStats := signals.LookupPlayerStats(row.PlayerID, row.PlayerName, stats)
		match.strength = float64(len(RowStatsCues(row, game, playerStats)))
	default:
		match.strength = row.Report.EV.EVPct
	}
	return match
}

func compareSignalMatches(left, right signalMatch, mode SignalSort) int {
	switch mode {
	case SignalSortChance:
		if c := cmp.Compare(right.hit, left.hit); c != 0 {
			return c
		}
	case SignalSortKickoff:
		if c := left.kickoff.Compare(right.kickoff); c != 0 {
			return c
		}
	default:
		if c := cmp.Compare(right.strength, left.strength); c != 0 {
			return c
		}
		if c := cmp.Compare(right.pointsBetter, left.pointsBetter); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(right.hit, left.hit); c != 0 {
		return c
	}
	if c := left.kickoff.Compare(right.kickoff); c != 0 {
		return c
	}
	if c := strings.Compare(left.row.GameID, right.row.GameID); c != 0 {
		return c
	}
	return strings.Compare(left.identity, right.identity)
}

func signalSelectionIdentity(row Row) string {
	return strings.Join([]string{
		row.Market,
		row.Team,
		row.PlayerName,
		row.Side,
		db.FormatLineKey(row.Line),
	}, "\x00")
}

// SignalReasonFor explains why one row matched signal, using the same rules
// as BuildSignalList.
func SignalReasonFor(
	signal SignalFilter,
	row Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
) SignalReason {
	return buildSignalReason(normalizeListSignal(signal), row, games[row.GameID], stats)
}

func buildSignalReason(
	signal SignalFilter,
	row Row,
	game analyzer.Game,
	stats map[string]analyzer.PlayerStats,
) SignalReason {
	switch signal {
	case SignalGoodPrice:
		return SignalReason{
			Market:    analyzer.ReadMarket(RowToAnalyzerLeg(row), game),
			KeyNumber: isStarterKeyNumber(row),
		}
	case SignalStats:
		playerStats := signals.LookupPlayerStats(row.PlayerID, row.PlayerName, stats)
		return SignalReason{Cues: RowStatsCues(row, game, playerStats)}
	default:
		return SignalReason{EV: row.Report.EV}
	}
}
