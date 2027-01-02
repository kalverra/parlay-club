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
	EV    analyzer.ExpectedValue // +EV
	Cues  []StatsCue             // Promising Picks
	Story signals.Story          // Promising Picks lead story tag + score
}

// SignalLeg is one listed leg paired with the reason it matched.
type SignalLeg struct {
	Row    Row
	Reason SignalReason
}

// ParseStatsCueKind normalizes a raw cue filter string, returning empty when
// unrecognized.
func ParseStatsCueKind(raw string) StatsCueKind {
	switch StatsCueKind(strings.ToLower(strings.TrimSpace(raw))) {
	case StatsCueLastFive:
		return StatsCueLastFive
	case StatsCueUsage:
		return StatsCueUsage
	case StatsCueDefense:
		return StatsCueDefense
	case StatsCueVacated:
		return StatsCueVacated
	case StatsCueGameEnv:
		return StatsCueGameEnv
	case StatsCueRedZone:
		return StatsCueRedZone
	case StatsCueSeparation:
		return StatsCueSeparation
	case StatsCueRevenge:
		return StatsCueRevenge
	default:
		return ""
	}
}

// SignalQuery filters, orders, and limits a signal list.
type SignalQuery struct {
	Signal   SignalFilter
	Story    signals.StoryKind // Promising Picks only
	Window   Window
	Category Category
	GameID   string
	Cue      StatsCueKind // Promising Picks only
	Sort     SignalSort   // zero value is strength; unknown reads as strength
	Limit    int          // at most this many legs; zero or less returns every match
}

// SignalList is one signal's scoped legs and the counts the screen's tabs and
// filters show.
type SignalList struct {
	Legs        []SignalLeg
	Total       int                       // matches after every filter
	Counts      map[SignalFilter]int      // window only: equals the board's chips
	StoryCounts map[signals.StoryKind]int // Promising Picks only, window only
	Windows     map[Window]int            // this signal across all windows
	Categories  map[Category]int          // this signal and window, before market and game filters
	Games       map[string]int            // same scope as Categories
	CueCounts   map[StatsCueKind]int      // Promising Picks only, same scope as Categories
}

type signalMatch struct {
	row          Row
	strength     float64
	pointsBetter float64
	hit          float64
	kickoff      time.Time
	identity     string
	cues         []StatsCue
	story        signals.Story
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

	windowCounts := make(map[Window]int)
	windowRows := make([]Row, 0, len(rows))
	for _, row := range rows {
		if row.Picked == 0 && row.MatchesSignal(signal) && row.Window != "" {
			windowCounts[row.Window]++
		}
		if q.Window != "" && row.Window != q.Window {
			continue
		}
		windowRows = append(windowRows, row)
	}
	counts := countSignals(windowRows)

	categories := make(map[Category]int)
	gameCounts := make(map[string]int)
	cueCounts := make(map[StatsCueKind]int)
	storyCounts := make(map[signals.StoryKind]int)
	matches := make([]signalMatch, 0)
	for _, row := range windowRows {
		if row.Picked != 0 || !row.MatchesSignal(signal) {
			continue
		}
		categories[foldCategory(row.Category)]++
		gameCounts[row.GameID]++
		match := newSignalMatch(row, signal, games, stats)
		if signal == SignalStats {
			if match.story.Kind != "" {
				storyCounts[match.story.Kind]++
			}
			for _, cue := range match.cues {
				cueCounts[cue.Kind]++
			}
		}
		matches = append(matches, match)
	}

	matches = filterSignalMatches(matches, q, signal, gameCounts)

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
		var reason SignalReason
		if signal == SignalStats {
			reason = SignalReason{Cues: match.cues, Story: match.story}
		} else {
			game := games[match.row.GameID]
			reason = buildSignalReason(signal, match.row, game, stats)
		}
		legs = append(legs, SignalLeg{
			Row:    match.row,
			Reason: reason,
		})
	}
	return SignalList{
		Legs:        legs,
		Total:       total,
		Counts:      counts,
		StoryCounts: storyCounts,
		Windows:     windowCounts,
		Categories:  categories,
		Games:       gameCounts,
		CueCounts:   cueCounts,
	}
}

func filterSignalMatches(
	matches []signalMatch,
	q SignalQuery,
	signal SignalFilter,
	gameCounts map[string]int,
) []signalMatch {
	wantCategory, filterCategory := narrowCategory(q.Category)
	gameFilter := ""
	if q.GameID != "" && gameCounts[q.GameID] > 0 {
		gameFilter = q.GameID
	}
	cueFilter := ParseStatsCueKind(string(q.Cue))
	storyFilter := signals.ParseStoryKind(string(q.Story))
	if signal != SignalStats {
		cueFilter = ""
		storyFilter = ""
	}
	filtered := matches[:0]
	for _, match := range matches {
		if filterCategory && foldCategory(match.row.Category) != wantCategory {
			continue
		}
		if gameFilter != "" && match.row.GameID != gameFilter {
			continue
		}
		if storyFilter != "" && match.story.Kind != storyFilter {
			continue
		}
		if cueFilter != "" && !hasCueKind(match.cues, cueFilter) {
			continue
		}
		filtered = append(filtered, match)
	}
	return filtered
}

func hasCueKind(cues []StatsCue, kind StatsCueKind) bool {
	for _, cue := range cues {
		if cue.Kind == kind {
			return true
		}
	}
	return false
}

func normalizeListSignal(signal SignalFilter) SignalFilter {
	switch signal {
	case SignalEV, SignalStats:
		return signal
	default:
		return SignalStats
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
	case SignalStats:
		playerStats := signals.LookupPlayerStats(row.PlayerID, row.PlayerName, stats)
		ev := signals.EvaluatePromising(rowLegInput(row), game, playerStats, rowIsRipOff(row))
		match.cues = ev.Cues
		match.story = ev.Story
		if match.story.Kind == "" && row.PromisingStory != "" {
			match.story = signals.Story{
				Kind:  row.PromisingStory,
				Label: signals.StoryLabel(row.PromisingStory),
			}
		}
		match.strength = float64(match.story.Score)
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
	case SignalStats:
		playerStats := signals.LookupPlayerStats(row.PlayerID, row.PlayerName, stats)
		ev := signals.EvaluatePromising(rowLegInput(row), game, playerStats, rowIsRipOff(row))
		return SignalReason{Cues: ev.Cues, Story: ev.Story}
	default:
		return SignalReason{EV: row.Report.EV}
	}
}
