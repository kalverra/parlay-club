package board

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ExploreSort orders the research explorer's candidate bets.
type ExploreSort string

// ExploreQuery is one slate-wide research request. Q, GameID, and PlayerID
// narrow the slate to the bets someone already has in mind; Category,
// PriceTags, and Window are the open-browse chips.
type ExploreQuery struct {
	Q         string              // case/accent-insensitive search (player, team, matchup, market)
	GameID    string              // optional targeted game filter
	PlayerID  string              // optional targeted player filter
	Category  Category            // lines, team_totals, passing, rushing, receiving, tds, kicking
	PriceTags []analyzer.PriceTag // e.g. [PriceTagGood], [PriceTagGood, PriceTagFair]
	Window    Window              // kickoff window
	Sort      ExploreSort
	Limit     int // default 50 for fast phone rendering
}

// ScoredRow is one candidate bet with its leg report and a concise reason.
type ScoredRow struct {
	Row        Row
	Report     analyzer.LegReport
	Reason     string // concise top value factor
	ImpliedPct int
}

// ExploreResult is one explorer page plus the facet counts and paging state its
// chips need.
type ExploreResult struct {
	Rows           []ScoredRow
	TotalMatched   int
	CategoryCounts map[Category]int
	PriceTagCounts map[analyzer.PriceTag]int
	HasMore        bool
}

// The ways the research explorer can order its rows.
const (
	ExploreSortGrade   ExploreSort = "grade"   // highest analyzer score, then best price
	ExploreSortMatchup ExploreSort = "matchup" // softest opp def EPA
	ExploreSortOdds    ExploreSort = "odds"    // shortest American odds first
	ExploreSortLine    ExploreSort = "line"    // highest line first
	ExploreSortKickoff ExploreSort = "kickoff" // earliest kickoff first
	ExploreSortPlayer  ExploreSort = "player"  // alphabetical player/team
)

// ExploreSorts lists the explorer's sort chips in display order.
var ExploreSorts = []ExploreSort{
	ExploreSortGrade,
	ExploreSortMatchup,
	ExploreSortOdds,
	ExploreSortLine,
	ExploreSortKickoff,
	ExploreSortPlayer,
}

const (
	// DefaultExploreLimit is the phone-sized page the explorer shows before
	// "Show more" asks for a larger one.
	DefaultExploreLimit = 50

	defenseRankMax = 32
)

// Label is the chip text.
func (s ExploreSort) Label() string {
	switch s {
	case ExploreSortGrade:
		return "Best grade"
	case ExploreSortMatchup:
		return "Matchup"
	case ExploreSortOdds:
		return "Odds"
	case ExploreSortLine:
		return "Line"
	case ExploreSortKickoff:
		return "Kickoff"
	case ExploreSortPlayer:
		return "Player"
	default:
		return string(s)
	}
}

// Explore scores every cached row with the analyzer, applies the query's
// targeted and open-exploration filters, counts the facet chips, and returns
// one deterministic page. It reads nothing itself and never fetches odds, so
// slate-wide browsing stays free of paid API calls. Rows with the OTHER market
// are left out; games that already kicked off are filtered before this point by
// Build.
//
// Facet counts tally each chip as if only that chip's own filter were cleared,
// so the counts stay useful while someone toggles the others.
func Explore(
	rows []Row,
	games map[string]analyzer.Game,
	_ map[string]analyzer.PlayerStats,
	q ExploreQuery,
) ExploreResult {
	result := newExploreResult()
	filters := newExploreFilters(q)
	sortMode := q.Sort
	if !slices.Contains(ExploreSorts, sortMode) {
		sortMode = ExploreSortGrade
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultExploreLimit
	}

	candidates := make([]exploreCandidate, 0, len(rows))
	for _, row := range rows {
		cand, ok := filters.match(row, games)
		if ok {
			candidates = append(candidates, cand)
		}
	}

	tallyFacets(&result, candidates)
	matched := matchingRows(candidates)
	result.TotalMatched = len(matched)

	sortExploreRows(matched, games, sortMode)
	if len(matched) > limit {
		matched = matched[:limit]
		result.HasMore = true
	}
	result.Rows = matched
	return result
}

// exploreCandidate is one scored row the targeted filters kept, along with
// each facet's own verdict so the counts can drop just that facet's filter.
type exploreCandidate struct {
	scored     ScoredRow
	categoryOK bool
	priceTagOK bool
	windowOK   bool
}

// exploreFilters holds the query's normalized filter values.
type exploreFilters struct {
	gameID    string
	playerID  string
	category  Category
	window    Window
	priceTags map[analyzer.PriceTag]bool
	needle    string
}

// newExploreFilters normalizes a query so unknown chip values read as no
// filter and text search folds case and accents.
func newExploreFilters(q ExploreQuery) exploreFilters {
	return exploreFilters{
		gameID:    q.GameID,
		playerID:  q.PlayerID,
		category:  knownCategory(q.Category),
		window:    knownWindow(q.Window),
		priceTags: priceTagSet(q.PriceTags),
		needle:    normalize(q.Q),
	}
}

// match reports whether a row survives the targeted filters, scoring it and
// recording which facets it satisfies. OTHER markets never match.
func (f exploreFilters) match(
	row Row,
	games map[string]analyzer.Game,
) (exploreCandidate, bool) {
	if row.Market == "OTHER" {
		return exploreCandidate{}, false
	}
	if f.gameID != "" && row.GameID != f.gameID {
		return exploreCandidate{}, false
	}
	if f.playerID != "" && row.PlayerID != f.playerID {
		return exploreCandidate{}, false
	}
	game, hasGame := games[row.GameID]
	if f.needle != "" && !exploreRowMatches(row, game, hasGame, f.needle) {
		return exploreCandidate{}, false
	}

	report := analyzer.GradeLeg(RowToAnalyzerLeg(row), game, hasGame)
	return exploreCandidate{
		scored: ScoredRow{
			Row:        row,
			Report:     report,
			Reason:     ValueReason(report.Value),
			ImpliedPct: impliedPct(row.Odds),
		},
		categoryOK: f.category == "" || row.Category == f.category,
		priceTagOK: len(f.priceTags) == 0 || f.priceTags[report.Value.Tag],
		windowOK:   f.window == "" || row.Window == f.window,
	}, true
}

// newExploreResult starts an empty result with every facet chip present at
// zero so templates always have a count to print.
func newExploreResult() ExploreResult {
	tags := analyzer.PriceTags()
	result := ExploreResult{
		Rows:           []ScoredRow{},
		CategoryCounts: make(map[Category]int, len(Categories)),
		PriceTagCounts: make(map[analyzer.PriceTag]int, len(tags)),
	}
	for _, category := range Categories {
		result.CategoryCounts[category] = 0
	}
	for _, tag := range tags {
		result.PriceTagCounts[tag] = 0
	}
	return result
}

// tallyFacets counts each chip as if only that chip's own filter were cleared.
func tallyFacets(result *ExploreResult, candidates []exploreCandidate) {
	for _, cand := range candidates {
		if cand.priceTagOK && cand.windowOK {
			result.CategoryCounts[cand.scored.Row.Category]++
		}
		if cand.categoryOK && cand.windowOK {
			if tag := cand.scored.Report.Value.Tag; tag != "" {
				result.PriceTagCounts[tag]++
			}
		}
	}
}

// matchingRows keeps the candidates that pass every facet filter.
func matchingRows(candidates []exploreCandidate) []ScoredRow {
	matched := make([]ScoredRow, 0, len(candidates))
	for _, cand := range candidates {
		if !cand.categoryOK || !cand.priceTagOK || !cand.windowOK {
			continue
		}
		matched = append(matched, cand.scored)
	}
	return matched
}

// knownCategory returns the category when it is one of the chips, or "" for an
// empty or unknown value so a stale link never empties the list.
func knownCategory(category Category) Category {
	if slices.Contains(Categories, category) {
		return category
	}
	return ""
}

// knownWindow returns the window when it is one of the chips, or "" for an
// empty or unknown value.
func knownWindow(window Window) Window {
	if slices.Contains(Windows, window) {
		return window
	}
	return ""
}

// priceTagSet folds the requested price tags into a lookup set. Empty or
// unknown entries drop out, so an empty or all-invalid list means no filter.
func priceTagSet(tags []analyzer.PriceTag) map[analyzer.PriceTag]bool {
	set := make(map[analyzer.PriceTag]bool, len(tags))
	for _, raw := range tags {
		tag, ok := analyzer.ParsePriceTag(string(raw))
		if !ok {
			continue
		}
		set[tag] = true
	}
	return set
}

// exploreRowMatches reports whether needle appears in a row's text, team,
// player, market, or matchup. needle is already normalized.
func exploreRowMatches(row Row, game analyzer.Game, hasGame bool, needle string) bool {
	haystack := []string{
		row.Text,
		row.Team,
		row.PlayerName,
		row.Market,
		db.MarketLabel(row.Market),
	}
	if hasGame {
		haystack = append(haystack, game.Away, game.Home, game.Away+" @ "+game.Home)
	}
	for _, part := range haystack {
		if part != "" && strings.Contains(normalize(part), needle) {
			return true
		}
	}
	return false
}

// ValueReason names the value factor that moved the score the most, preferring
// the positive one when a positive and a negative tie. The explorer uses it so
// the top factor matches the value receipt.
func ValueReason(value analyzer.ValueGrade) string {
	best := analyzer.Explanation{}
	found := false
	for _, row := range value.Rows {
		if row.Impact == 0 {
			continue
		}
		if !found || absInt(row.Impact) > absInt(best.Impact) ||
			(absInt(row.Impact) == absInt(best.Impact) && row.Impact > best.Impact) {
			best = row
			found = true
		}
	}
	if !found {
		return "Balanced profile"
	}
	return best.Label
}

// impliedPct is a price's implied probability as a whole percentage.
func impliedPct(odds int) int {
	prob := parlay.ImpliedProb(odds)
	if prob <= 0 {
		return 0
	}
	return int(math.Round(prob * 100))
}

// absInt is the absolute value of v.
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// sortExploreRows orders one page of scored rows for the query's sort, falling
// back to a fixed tiebreak so the order never depends on input order.
func sortExploreRows(rows []ScoredRow, games map[string]analyzer.Game, mode ExploreSort) {
	slices.SortStableFunc(rows, func(left, right ScoredRow) int {
		switch mode {
		case ExploreSortGrade:
			if c := cmp.Compare(right.Report.Value.Score, left.Report.Value.Score); c != 0 {
				return c
			}
			if c := cmp.Compare(priceValue(right.Row.Odds), priceValue(left.Row.Odds)); c != 0 {
				return c
			}
		case ExploreSortMatchup:
			if c := cmp.Compare(
				matchupScore(right.Row, games[right.Row.GameID]),
				matchupScore(left.Row, games[left.Row.GameID]),
			); c != 0 {
				return c
			}
			if c := cmp.Compare(right.Report.Value.Score, left.Report.Value.Score); c != 0 {
				return c
			}
		case ExploreSortOdds:
			if c := cmp.Compare(priceValue(left.Row.Odds), priceValue(right.Row.Odds)); c != 0 {
				return c
			}
		case ExploreSortLine:
			if c := cmp.Compare(lineValue(right.Row.Line), lineValue(left.Row.Line)); c != 0 {
				return c
			}
		case ExploreSortKickoff:
			if c := left.Row.Kickoff.Compare(right.Row.Kickoff); c != 0 {
				return c
			}
		case ExploreSortPlayer:
			if c := compareExploreNames(left.Row, right.Row); c != 0 {
				return c
			}
		}
		return compareExploreTiebreak(left.Row, right.Row)
	})
}

// matchupScore ranks a row by how soft the opposing defense is for the row's
// stat, using the same shape as the pick board's matchup score.
func matchupScore(row Row, game analyzer.Game) int {
	if row.Team == "" {
		return 0
	}
	_, rank, ok := analyzer.MatchupDefenseRank(row.Market, game.OpponentEPA(row.Team))
	if !ok {
		return 0
	}
	switch row.Side {
	case "OVER":
		return rank
	case "UNDER":
		return defenseRankMax + 1 - rank
	default:
		return 0
	}
}

// priceValue is a price as decimal odds, with a missing price sorting last.
func priceValue(odds int) float64 {
	if odds == 0 {
		return math.Inf(1)
	}
	return parlay.AmericanToDecimal(odds)
}

// compareExploreNames orders the player sort by the player's name, falling back
// to the team for game lines and putting an unnamed row last.
func compareExploreNames(left, right Row) int {
	leftName, rightName := exploreName(left), exploreName(right)
	if leftName != rightName {
		if leftName == "" {
			return 1
		}
		if rightName == "" {
			return -1
		}
		return cmp.Compare(leftName, rightName)
	}
	return cmp.Compare(left.Team, right.Team)
}

// exploreName is the name a row sorts under: the player when it has one, the
// team otherwise.
func exploreName(row Row) string {
	if row.PlayerName != "" {
		return row.PlayerName
	}
	return row.Team
}

// compareExploreTiebreak is the fixed order every sort falls back to.
func compareExploreTiebreak(left, right Row) int {
	if c := cmp.Compare(left.GameID, right.GameID); c != 0 {
		return c
	}
	if c := cmp.Compare(left.Market, right.Market); c != 0 {
		return c
	}
	if c := cmp.Compare(left.PlayerName, right.PlayerName); c != 0 {
		return c
	}
	if c := cmp.Compare(left.Side, right.Side); c != 0 {
		return c
	}
	if c := cmp.Compare(left.Team, right.Team); c != 0 {
		return c
	}
	if c := cmp.Compare(lineValue(left.Line), lineValue(right.Line)); c != 0 {
		return c
	}
	return cmp.Compare(left.Odds, right.Odds)
}
