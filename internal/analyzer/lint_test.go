package analyzer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// findLint returns the first finding with code, or fails.
func findLint(t *testing.T, findings []analyzer.LintFinding, code string) analyzer.LintFinding {
	t.Helper()
	for _, finding := range findings {
		if finding.Code == code {
			return finding
		}
	}
	require.Failf(t, "missing lint finding", "no %q in %v", code, lintCodes(findings))
	return analyzer.LintFinding{}
}

// hasLint reports whether code fired.
func hasLint(findings []analyzer.LintFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}

func lintCodes(findings []analyzer.LintFinding) []string {
	codes := make([]string, len(findings))
	for i, finding := range findings {
		codes[i] = finding.Code
	}
	return codes
}

func TestLintRedRules(t *testing.T) {
	t.Parallel()

	t.Run("favorite spread with the under", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-7.5), -110),
			leg(2, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(37.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "fav_spread_under")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.True(t, finding.SameGame)
		assert.NotEmpty(t, finding.Title)
		assert.NotEmpty(t, finding.Detail)
	})

	t.Run("dog spread up to +3.5 and the favorite moneyline", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(3.5), -110),
			leg(2, "Adam", "dal-phi", "ML", "PHI", "", "TEAM", nil, -180),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "dog_spread_fav_ml")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "dog_spread_fav_ml_middle"))
	})

	t.Run("trailing back", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(6.5), 110),
			leg(2, "Adam", "dal-phi", "RUSH_YDS", "DAL", "Saquon Barkley", "OVER", new(72.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "trailing_rb")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})

	t.Run("trailing back threshold boundaries", func(t *testing.T) {
		t.Parallel()
		rb := leg(2, "Adam", "dal-phi", "RUSH_YDS", "DAL", "Saquon Barkley", "OVER", new(72.5), -110)
		for _, odds := range []int{105, 165} {
			legs := []analyzer.Leg{leg(1, "Adam", "dal-phi", "ML", "DAL", "", "TEAM", nil, odds), rb}
			assert.False(t, hasLint(analyzer.Lint(legs, games()), "trailing_rb"), "ML +%d should stay quiet", odds)
		}
		for _, anchor := range []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "ML", "DAL", "", "TEAM", nil, 175),
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(4.5), -110),
		} {
			finding := findLint(t, analyzer.Lint([]analyzer.Leg{anchor, rb}, games()), "trailing_rb")
			assert.Equal(t, analyzer.LintRed, finding.Severity)
		}
	})

	t.Run("total under and the overs", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "total_contradiction")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
	})

	t.Run("total_contradiction folds overlapping fav_spread_under", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-7.5), -110),
			leg(2, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
			withPlayerID(leg(3, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(4, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
		}
		findings := analyzer.Lint(legs, games())
		finding := findLint(t, findings, "total_contradiction")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2, 3, 4}, finding.LegIDs)
		assert.True(t, finding.SameGame)
		assert.Equal(t, "Under fights the overs", finding.Short)
		assert.False(t, hasLint(findings, "fav_spread_under"))
	})

	t.Run("folded total_contradiction leaves standalone fav_spread_under in another game", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-7.5), -110),
			leg(2, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
			withPlayerID(leg(3, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(4, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
			leg(5, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(-7.5), -110),
			leg(6, "Adam", "dal-phi", "TOTAL", "", "", "UNDER", new(41.5), -110),
		}
		findings := analyzer.Lint(legs, games())
		total := findLint(t, findings, "total_contradiction")
		assert.Equal(t, []int64{1, 2, 3, 4}, total.LegIDs)
		fav := findLint(t, findings, "fav_spread_under")
		assert.Equal(t, []int64{5, 6}, fav.LegIDs)
	})

	t.Run("blowout and passing volume", func(t *testing.T) {
		t.Parallel()
		pass := leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110)
		for _, line := range []float64{-7.0, -8.5} {
			legs := []analyzer.Leg{leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(line), -110), pass}
			assert.False(
				t,
				hasLint(analyzer.Lint(legs, games()), "blowout_passing"),
				"spread %.1f should stay quiet",
				line,
			)
		}
		for _, line := range []float64{-9.5, -10.5} {
			legs := []analyzer.Leg{leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(line), -110), pass}
			finding := findLint(t, analyzer.Lint(legs, games()), "blowout_passing")
			assert.Equal(t, analyzer.LintRed, finding.Severity)
			assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		}
	})

	t.Run("books refuse a duplicate selection", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			leg(2, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "book_refuses")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})
}

func TestLintYellowRules(t *testing.T) {
	t.Parallel()

	t.Run("passing and rushing on one team", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(leg(2, "Adam", "buf-mia", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -110), "cook"),
		}
		review := analyzer.ReviewSlip(legs, games())
		finding := findLint(t, review.Lints, "pass_vs_rush")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "busy offense")
		assert.Equal(t, 90, review.Build.Score, "Yellow pass_vs_rush must not lower the build score")
	})

	t.Run("wide dog spread and the favorite moneyline", func(t *testing.T) {
		t.Parallel()
		for _, line := range []float64{4.0, 10.5} {
			legs := []analyzer.Leg{
				leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(line), -110),
				leg(2, "Adam", "dal-phi", "ML", "PHI", "", "TEAM", nil, -250),
			}
			review := analyzer.ReviewSlip(legs, games())
			finding := findLint(t, review.Lints, "dog_spread_fav_ml_middle")
			assert.Equal(t, analyzer.LintYellow, finding.Severity)
			assert.Equal(t, "Threading the middle", finding.Title)
			assert.Equal(t, []int64{1, 2}, finding.LegIDs)
			assert.False(t, hasLint(review.Lints, "dog_spread_fav_ml"))
			assert.Equal(t, 90, review.Build.Score, "Yellow middle must not lower the build score")
		}
	})

	t.Run("three legs in one game on a multi-game slate", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "OVER", new(55.5), -110),
				"achane",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "one_game_pile")
		assert.Equal(t, analyzer.LintNote, finding.Severity)
		assert.Equal(t, "Everything in one game", finding.Title)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
	})

	t.Run("three legs in one game with legs elsewhere", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "OVER", new(55.5), -110),
				"achane",
			),
			leg(4, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(3.0), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "one_game_pile")
		assert.Equal(t, analyzer.LintNote, finding.Severity)
		assert.Equal(t, "Heavy on one game", finding.Title)
		assert.Equal(t, "3 in one game", finding.Short)
		assert.Equal(t, analyzer.LintCrowded, finding.Kind)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "3 legs share one game")
	})

	t.Run("one-game slate skips one_game_pile", func(t *testing.T) {
		t.Parallel()
		oneGame := map[string]analyzer.Game{
			"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		}
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "OVER", new(55.5), -110),
				"achane",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, oneGame), "one_game_pile"))
		assert.False(t, hasLint(analyzer.Lint(legs, oneGame), "same_game_parlay"))
	})

	t.Run("two legs in one game on a multi-game slate", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Sam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		}
		review := analyzer.ReviewSlip(legs, games())
		finding := findLint(t, review.Lints, "same_game_parlay")
		assert.Equal(t, analyzer.LintNote, finding.Severity)
		assert.Equal(t, "Same-game parlay tax", finding.Title)
		assert.Equal(t, "2 in one game", finding.Short)
		assert.Equal(t, analyzer.LintCrowded, finding.Kind)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.True(t, finding.SameGame)
		assert.Contains(t, finding.Detail, "Two legs share one game")
		assert.NotContains(t, finding.Detail, "Adam")
		assert.NotContains(t, finding.Detail, "Sam")
		assert.NotContains(t, finding.Detail, "split across games", "a note states the fact without advice")
		assert.False(t, hasLint(review.Lints, "one_game_pile"))
		assert.Equal(t, 90, review.Build.Score, "Note same_game_parlay must not lower the build score")
	})

	t.Run("three legs in one game skips same_game_parlay", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "OVER", new(55.5), -110),
				"achane",
			),
		}
		findings := analyzer.Lint(legs, games())
		assert.True(t, hasLint(findings, "one_game_pile"))
		assert.False(t, hasLint(findings, "same_game_parlay"))
	})

	t.Run("one-game slate skips same_game_parlay", func(t *testing.T) {
		t.Parallel()
		oneGame := map[string]analyzer.Game{
			"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		}
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, oneGame), "same_game_parlay"))
	})

	t.Run("same_game_parlay is registered in Catalog", func(t *testing.T) {
		t.Parallel()
		var found bool
		for _, entry := range analyzer.Catalog() {
			if entry.Code == "same_game_parlay" {
				found = true
				assert.Equal(t, analyzer.CatalogLint, entry.Kind)
				assert.Equal(t, "Note", entry.Severity)
				assert.Equal(t, "lint-same_game_parlay", entry.Anchor)
			}
		}
		assert.True(t, found, "same_game_parlay must appear in Catalog()")
	})

	t.Run("touchdown cluster", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 120),
			leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "Keon Coleman", "YES", nil, 180),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "td_cluster")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})

	t.Run("books may block duplicate player milestones", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(265.5), -110), "allen"),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "book_may_refuse")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})
}

func TestLintGreenRules(t *testing.T) {
	t.Parallel()

	t.Run("pass and catch stack", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "pass_catch_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, analyzer.LintTogether, finding.Kind)
		assert.Equal(t, "Rise together", finding.Short)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.NotContains(t, finding.Detail, "move together")
		assert.NotContains(t, finding.Detail, "straight math")
	})

	t.Run("favorite and his back", func(t *testing.T) {
		t.Parallel()
		td := leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 130)
		td.Position = "RB"
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-6.5), -110),
			td,
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "fav_rb_td")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})

	t.Run("favorite and his back requires clear favorite", func(t *testing.T) {
		t.Parallel()
		td := leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 130)
		td.Position = "RB"
		for _, anchor := range []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ML", "BUF", "", "TEAM", nil, -110),
			leg(1, "Adam", "buf-mia", "ML", "BUF", "", "TEAM", nil, -135),
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-1.5), -110),
		} {
			assert.False(t, hasLint(analyzer.Lint([]analyzer.Leg{anchor, td}, games()), "fav_rb_td"),
				"near pick'em %s %d should stay quiet", anchor.Market, anchor.Odds)
		}
		for _, anchor := range []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ML", "BUF", "", "TEAM", nil, -140),
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-2.5), -110),
		} {
			finding := findLint(t, analyzer.Lint([]analyzer.Leg{anchor, td}, games()), "fav_rb_td")
			assert.Equal(t, analyzer.LintGreen, finding.Severity)
		}
	})

	t.Run("rushing prop marks a runner without a position", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-6.5), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -110), "cook"),
			withPlayerID(leg(3, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 130), "cook"),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "fav_rb_td")
		assert.Equal(t, []int64{1, 3}, finding.LegIDs)
	})

	t.Run("unknown position fails soft", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-6.5), -110),
			leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "Keon Coleman", "YES", nil, 180),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "fav_rb_td"))
	})

	t.Run("green findings carry no same-game sentence", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(275.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(64.5), -110),
				"coleman",
			),
			leg(3, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), -110),
			withPlayerID(leg(4, "Adam", "dal-phi", "PASS_YDS", "DAL", "Dak Prescott", "OVER", new(255.5), -110), "dak"),
			withPlayerID(
				leg(5, "Adam", "dal-phi", "REC_YDS", "DAL", "CeeDee Lamb", "OVER", new(84.5), -110),
				"lamb",
			),
		}
		findings := analyzer.Lint(legs, games())
		var bufGreen, dalGreen int
		for _, finding := range findings {
			if finding.Severity != analyzer.LintGreen {
				continue
			}
			lower := strings.ToLower(finding.Detail)
			assert.NotContains(t, lower, "same-game")
			assert.NotContains(t, lower, "move together")
			assert.NotContains(t, lower, "straight math")
			if finding.LegIDs[0] <= 3 {
				bufGreen++
			}
			if finding.LegIDs[0] >= 4 {
				dalGreen++
			}
		}
		assert.Equal(t, 2, bufGreen, "buf-mia should emit pass_catch_stack and shootout_stack: %v", lintCodes(findings))
		assert.Equal(t, 1, dalGreen, "dal-phi should emit pass_catch_stack: %v", lintCodes(findings))
	})

	t.Run("shootout stack", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(275.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(64.5), -110),
				"coleman",
			),
			leg(3, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "shootout_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
	})

	t.Run("clock drain stack", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-6.5), -110),
			leg(2, "Adam", "buf-mia", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -110),
			leg(3, "Adam", "buf-mia", "TEAM_TOTAL", "MIA", "", "UNDER", new(17.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "clock_drain_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
	})
}

func TestLintStaysQuietAcrossGamesAndTeams(t *testing.T) {
	t.Parallel()

	t.Run("passing and rushing on different teams", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "OVER", new(55.5), -110),
				"achane",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "pass_vs_rush"))
	})

	t.Run("trailing back in another game", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(6.5), 110),
			leg(2, "Adam", "buf-mia", "RUSH_YDS", "DAL", "Saquon Barkley", "OVER", new(72.5), -110),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "trailing_rb"))
	})

	t.Run("two legs in one game is not a pile", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "one_game_pile"))
		assert.True(t, hasLint(analyzer.Lint(legs, games()), "same_game_parlay"))
	})
}

func TestLintSortsAndDedupes(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		withPlayerID(leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110), "coleman"),
		leg(3, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
		leg(4, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
	}
	findings := analyzer.Lint(legs, games())
	require.NotEmpty(t, findings)

	last := analyzer.LintRed + 1
	for _, finding := range findings {
		assert.LessOrEqual(t, int(finding.Severity), int(last), "severities must not rise: %v", lintCodes(findings))
		last = finding.Severity
	}
	firstLeg := 0
	lastSeverity := analyzer.LintRed + 1
	for _, finding := range findings {
		if finding.Severity != lastSeverity {
			firstLeg = 0
			lastSeverity = finding.Severity
		}
		require.NotEmpty(t, finding.LegIDs)
		assert.GreaterOrEqual(t, int(finding.LegIDs[0]), firstLeg, "legs must order within a severity")
		firstLeg = int(finding.LegIDs[0])
	}
}

func TestLintNoteSortsAfterGreen(t *testing.T) {
	t.Parallel()

	assert.Equal(t, analyzer.LintGreen, analyzer.LintSeverity(0))
	assert.Equal(t, analyzer.LintNote, analyzer.LintSeverity(-1))

	legs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		withPlayerID(leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110), "coleman"),
	}
	findings := analyzer.Lint(legs, games())
	require.True(t, hasLint(findings, "pass_catch_stack"))
	require.True(t, hasLint(findings, "same_game_parlay"))
	last := findings[0]
	assert.Equal(t, analyzer.LintGreen, last.Severity)
	for _, finding := range findings[1:] {
		assert.LessOrEqual(
			t,
			int(finding.Severity),
			int(last.Severity),
			"notes sort after green: %v",
			lintCodes(findings),
		)
		last = finding
	}
	assert.Equal(t, analyzer.LintNote, last.Severity)
}

func TestLintDetailLeavesOwnersToTheLegLinks(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		leg(1, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(44.5), -110),
		withPlayerID(leg(2, "Sam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
		withPlayerID(leg(3, "Sam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110), "coleman"),
	}
	finding := findLint(t, analyzer.Lint(legs, games()), "total_contradiction")
	assert.NotContains(t, finding.Detail, "Adam")
	assert.NotContains(t, finding.Detail, "Sam")
	assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
}

func TestLintSkipsUnknownGames(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-7.5), -110),
		leg(2, "Adam", "missing-game", "TOTAL", "", "", "UNDER", new(37.5), -110),
	}
	assert.False(t, hasLint(analyzer.Lint(legs, games()), "fav_spread_under"))
}

func TestLintTotalOverContradiction(t *testing.T) {
	t.Parallel()

	t.Run("fires red on total over plus two passing or receiving unders", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(51.5), -110),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(245.5), -110),
				"allen",
			),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "UNDER", new(41.5), -110),
				"coleman",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "total_over_contradiction")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
		assert.Equal(t, "Over and the unders", finding.Title)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
	})

	t.Run("stays quiet on rushing unders", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(51.5), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "RUSH_YDS", "BUF", "James Cook", "UNDER", new(64.5), -110), "cook"),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RUSH_YDS", "MIA", "De'Von Achane", "UNDER", new(55.5), -110),
				"achane",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "total_over_contradiction"))
	})

	t.Run("skips when every qualifying leg is a team total caught by book_refuses", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), -110),
			leg(2, "Adam", "buf-mia", "TEAM_TOTAL", "BUF", "", "UNDER", new(24.5), -110),
			leg(3, "Adam", "buf-mia", "TEAM_TOTAL", "MIA", "", "UNDER", new(24.5), -110),
		}
		findings := analyzer.Lint(legs, games())
		assert.True(t, hasLint(findings, "book_refuses"))
		assert.False(t, hasLint(findings, "total_over_contradiction"))
	})

	t.Run("still fires when a non-team-total under joins a book_refuses pair", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), -110),
			leg(2, "Adam", "buf-mia", "TEAM_TOTAL", "BUF", "", "UNDER", new(24.5), -110),
			leg(3, "Adam", "buf-mia", "TEAM_TOTAL", "MIA", "", "UNDER", new(24.5), -110),
			withPlayerID(
				leg(4, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(245.5), -110),
				"allen",
			),
		}
		findings := analyzer.Lint(legs, games())
		assert.True(t, hasLint(findings, "book_refuses"))
		assert.True(t, hasLint(findings, "total_over_contradiction"))
	})
}

func TestLintReceiverCluster(t *testing.T) {
	t.Parallel()

	t.Run("fires yellow on two distinct same-team receivers without qb over", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(4.5), -110),
				"shakir",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "receiver_cluster")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, "Same passing game", finding.Title)
		assert.Equal(t, "Share the targets", finding.Short)
		assert.Equal(t, analyzer.LintCrowded, finding.Kind)
		assert.Contains(t, finding.Detail, "These receivers share one passing game")
		assert.NotContains(t, finding.Detail, "Keon")
	})

	t.Run("stays quiet on two props for the same receiver", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "RECEPTIONS", "BUF", "Keon Coleman", "OVER", new(3.5), -110),
				"coleman",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "receiver_cluster"))
	})

	t.Run("stays quiet when a same-team qb passing over is present", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
				"coleman",
			),
			withPlayerID(
				leg(3, "Adam", "buf-mia", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(4.5), -110),
				"shakir",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "receiver_cluster"))
	})
}

func TestLintQuietGameStack(t *testing.T) {
	t.Parallel()

	t.Run("two-leg quiet-game stack", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(245.5), -110),
				"allen",
			),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "UNDER", new(41.5), -110),
				"coleman",
			),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "quiet_game_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, "Quiet-game stack", finding.Title)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "If the passing game stalls, these unders all cash.")
	})

	t.Run("folds in total under when present", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(leg(1, "Adam", "buf-mia", "PASS_TDS", "BUF", "Josh Allen", "UNDER", new(1.5), -110), "allen"),
			withPlayerID(
				leg(2, "Adam", "buf-mia", "RECEPTIONS", "BUF", "Keon Coleman", "UNDER", new(3.5), -110),
				"coleman",
			),
			leg(3, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(42.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "quiet_game_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "these unders all cash")
	})

	t.Run("stays quiet when passing and receiving under are the same player", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(245.5), -110),
				"allen",
			),
			withPlayerID(leg(2, "Adam", "buf-mia", "REC_YDS", "BUF", "Josh Allen", "UNDER", new(0.5), -110), "allen"),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "quiet_game_stack"))
	})
}

func TestLintDogPassingStack(t *testing.T) {
	t.Parallel()

	t.Run("fires green at +6.5 or longer with same-team pass or rec yards over", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(6.5), -110),
			withPlayerID(leg(2, "Adam", "dal-phi", "PASS_YDS", "DAL", "Dak Prescott", "OVER", new(245.5), -110), "dak"),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "dog_passing_stack")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
		assert.Equal(t, "Underdog air attack", finding.Title)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
	})

	t.Run("stays quiet at +3.5", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "dal-phi", "SPREAD", "DAL", "", "TEAM", new(3.5), -110),
			withPlayerID(leg(2, "Adam", "dal-phi", "REC_YDS", "DAL", "CeeDee Lamb", "OVER", new(82.5), -110), "lamb"),
		}
		assert.False(t, hasLint(analyzer.Lint(legs, games()), "dog_passing_stack"))
	})
}

func TestLintInjuredPlayer(t *testing.T) {
	t.Parallel()

	gameWithInjuries := func(started bool) map[string]analyzer.Game {
		return map[string]analyzer.Game{
			"buf-mia": {
				ID:      "buf-mia",
				Home:    "MIA",
				Away:    "BUF",
				Started: started,
				Injuries: map[string][]analyzer.Injury{
					"BUF": {
						{AthleteID: "coleman", FullName: "Keon Coleman", Position: "WR", Status: "Out"},
						{AthleteID: "kincaid", FullName: "Dalton Kincaid", Position: "TE", Status: "Questionable"},
					},
					"MIA": {
						{AthleteID: "waddle", FullName: "Jaylen Waddle", Position: "WR", Status: "Doubtful"},
					},
				},
			},
		}
	}

	t.Run("groups multiple props on one injured player into one yellow banner", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(45.5), -110),
				"coleman",
			),
			withPlayerID(
				leg(2, "Sam", "buf-mia", "RECEPTIONS", "BUF", "Keon Coleman", "OVER", new(3.5), -110),
				"coleman",
			),
		}
		findings := analyzer.Lint(legs, gameWithInjuries(false))
		finding := findLint(t, findings, "injured_player")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, "Injury check", finding.Title)
		assert.Equal(t, "Out", finding.Short)
		assert.Equal(t, analyzer.LintReport, finding.Kind)
		assert.Equal(t, []int64{1, 2}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "Out")
		assert.NotContains(t, finding.Detail, "Keon")
	})

	t.Run("matches by name when athlete ID missing and skips team fallback", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "REC_YDS", "", "jaylen waddle", "OVER", new(62.5), -110),
		}
		finding := findLint(t, analyzer.Lint(legs, gameWithInjuries(false)), "injured_player")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Contains(t, finding.Detail, "Doubtful")
	})

	t.Run("stays quiet on questionable or started games", func(t *testing.T) {
		t.Parallel()
		questionable := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "REC_YDS", "BUF", "Dalton Kincaid", "OVER", new(38.5), -110),
				"kincaid",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(questionable, gameWithInjuries(false)), "injured_player"))

		out := []analyzer.Leg{
			withPlayerID(
				leg(1, "Adam", "buf-mia", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(45.5), -110),
				"coleman",
			),
		}
		assert.False(t, hasLint(analyzer.Lint(out, gameWithInjuries(true)), "injured_player"))
	})
}

func TestLintWeatherOver(t *testing.T) {
	t.Parallel()

	weatherGames := func(started, indoor bool, w *analyzer.Weather) map[string]analyzer.Game {
		return map[string]analyzer.Game{
			"buf-mia": {
				ID:      "buf-mia",
				Home:    "MIA",
				Away:    "BUF",
				Started: started,
				Indoor:  indoor,
				Weather: w,
			},
		}
	}

	t.Run("groups affected overs into one yellow banner per game", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(45.5), -110),
			withPlayerID(leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110), "allen"),
			leg(3, "Adam", "buf-mia", "KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5), -110),
			leg(4, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(45.5), -110),
		}
		g := weatherGames(false, false, &analyzer.Weather{WindMPH: 22, GustMPH: 31})
		finding := findLint(t, analyzer.Lint(legs, g), "weather_over")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
		assert.Equal(t, "Weather heads-up", finding.Title)
		assert.Equal(t, "Weather risk", finding.Short)
		assert.Equal(t, analyzer.LintReport, finding.Kind)
		assert.Equal(t, []int64{1, 2, 3}, finding.LegIDs)
		assert.Contains(t, finding.Detail, "22 mph wind, 31 mph gusts")
		assert.NotContains(t, finding.Detail, "Josh")
	})

	t.Run("fires on heavy rain and freezing precip", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(41.5), -110),
		}
		rain := findLint(
			t,
			analyzer.Lint(legs, weatherGames(false, false, &analyzer.Weather{PrecipIn: 0.20, TempF: 55})),
			"weather_over",
		)
		assert.Contains(t, rain.Detail, "heavy rain")

		snow := findLint(
			t,
			analyzer.Lint(legs, weatherGames(false, false, &analyzer.Weather{PrecipIn: 0.05, TempF: 28})),
			"weather_over",
		)
		assert.Contains(t, snow.Detail, "snow and 28°F")
	})

	t.Run("stays quiet on mild wind, indoor games, and started games", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "OVER", new(45.5), -110),
		}
		assert.False(
			t,
			hasLint(
				analyzer.Lint(legs, weatherGames(false, false, &analyzer.Weather{WindMPH: 14, GustMPH: 20})),
				"weather_over",
			),
		)
		assert.False(
			t,
			hasLint(analyzer.Lint(legs, weatherGames(false, true, &analyzer.Weather{WindMPH: 25})), "weather_over"),
		)
		assert.False(
			t,
			hasLint(analyzer.Lint(legs, weatherGames(true, false, &analyzer.Weather{WindMPH: 25})), "weather_over"),
		)
	})
}

func TestLintAltLinesAndMultiTDs(t *testing.T) {
	t.Parallel()

	t.Run("td_cluster fires on Anytime TD plus 2+ TDs for same team", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 120),
			leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "td_cluster")
		assert.Equal(t, analyzer.LintYellow, finding.Severity)
	})

	t.Run("fav_rb_td fires on favorite spread plus same-team runner 2+ TDs", func(t *testing.T) {
		t.Parallel()
		td := leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450)
		td.Position = "RB"
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
			td,
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "fav_rb_td")
		assert.Equal(t, analyzer.LintGreen, finding.Severity)
	})

	t.Run("total_contradiction counts 2+ TDs and alt overs as needing points", func(t *testing.T) {
		t.Parallel()
		legs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "TOTAL", "", "", "UNDER", new(43.5), -110),
			leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(199.5), -250),
			leg(3, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450),
		}
		finding := findLint(t, analyzer.Lint(legs, games()), "total_contradiction")
		assert.Equal(t, analyzer.LintRed, finding.Severity)
	})

	t.Run("book_refuses fires on duplicate alt rungs and duplicate 2+ TDs", func(t *testing.T) {
		t.Parallel()
		dupAlt := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(199.5), -250),
			leg(2, "Ben", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(199.5), -250),
		}
		assert.Equal(t, analyzer.LintRed, findLint(t, analyzer.Lint(dupAlt, games()), "book_refuses").Severity)

		dupMultiTD := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450),
			leg(2, "Ben", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450),
		}
		assert.Equal(t, analyzer.LintRed, findLint(t, analyzer.Lint(dupMultiTD, games()), "book_refuses").Severity)
	})

	t.Run("book_may_refuse fires on Anytime TD plus 2+ TDs and distinct alt rungs", func(t *testing.T) {
		t.Parallel()
		multiTD := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 120),
			leg(2, "Adam", "buf-mia", "ANYTIME_TD", "BUF", "James Cook", "YES", new(1.5), 450),
		}
		assert.Equal(t, analyzer.LintYellow, findLint(t, analyzer.Lint(multiTD, games()), "book_may_refuse").Severity)

		altRungs := []analyzer.Leg{
			leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
			leg(2, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(199.5), -250),
		}
		assert.Equal(t, analyzer.LintYellow, findLint(t, analyzer.Lint(altRungs, games()), "book_may_refuse").Severity)
	})
}
