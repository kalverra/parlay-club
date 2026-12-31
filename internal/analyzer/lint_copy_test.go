package analyzer

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lintCopyFixture is a kitchen-sink slip that trips every construction rule.
func lintCopyFixture() ([]Leg, map[string]Game) {
	teams := map[string]Game{
		"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
		"kc-lv":   {ID: "kc-lv", Home: "LV", Away: "KC"},
		"cin-bal": {
			ID:      "cin-bal",
			Home:    "BAL",
			Away:    "CIN",
			Weather: &Weather{WindMPH: 22, GustMPH: 31},
			Injuries: map[string][]Injury{
				"CIN": {{AthleteID: "chase", FullName: "Ja'Marr Chase", Position: "WR", Status: "Out"}},
			},
		},
	}
	spread := func(id int64, owner, game, team string, line float64) Leg {
		return Leg{
			ID:     id,
			Owner:  owner,
			GameID: game,
			Market: marketSpread,
			Team:   team,
			Side:   "TEAM",
			Line:   &line,
			Odds:   -110,
		}
	}
	player := func(id int64, owner, game, team, playerID, name, market string, line float64) Leg {
		return Leg{
			ID: id, Owner: owner, GameID: game, Market: market, Team: team,
			PlayerID: playerID, PlayerName: name, Side: sideOver, Line: &line, Odds: -110,
		}
	}
	legs := []Leg{
		spread(1, "Adam", "buf-mia", "BUF", -10.5),
		{ID: 2, Owner: "Adam", GameID: "buf-mia", Market: marketTotal, Side: sideUnder, Line: new(37.5), Odds: -110},
		player(3, "Adam", "buf-mia", "BUF", "allen", "Josh Allen", marketPassYds, 245.5),
		player(4, "Sam", "buf-mia", "BUF", "allen", "Josh Allen", marketPassYds, 265.5),
		player(5, "Adam", "buf-mia", "BUF", "cook", "James Cook", marketRushYds, 64.5),
		player(6, "Adam", "buf-mia", "BUF", "coleman", "Keon Coleman", marketRecYds, 41.5),
		{
			ID:         7,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketAnytimeTD,
			Team:       "BUF",
			PlayerID:   "cook",
			PlayerName: "James Cook",
			Position:   "RB",
			Side:       sideYes,
			Odds:       130,
		},
		{
			ID:         8,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketAnytimeTD,
			Team:       "BUF",
			PlayerID:   "coleman",
			PlayerName: "Keon Coleman",
			Side:       sideYes,
			Odds:       180,
		},
		{
			ID:     9,
			Owner:  "Adam",
			GameID: "buf-mia",
			Market: marketTeamTotal,
			Team:   "MIA",
			Side:   sideUnder,
			Line:   new(17.5),
			Odds:   -110,
		},
		{ID: 10, Owner: "Sam", GameID: "buf-mia", Market: marketTotal, Side: sideOver, Line: new(49.5), Odds: -110},
		spread(11, "Sam", "dal-phi", "DAL", 6.5),
		spread(14, "Sam", "dal-phi", "DAL", 3.5),
		{ID: 12, Owner: "Sam", GameID: "dal-phi", Market: marketML, Team: "PHI", Side: "TEAM", Odds: -250},
		player(13, "Sam", "dal-phi", "DAL", "barkley", "Saquon Barkley", marketRushYds, 72.5),
		spread(15, "Adam", "kc-lv", "KC", -7.5),
		{ID: 16, Owner: "Adam", GameID: "kc-lv", Market: marketTotal, Side: sideUnder, Line: new(41.5), Odds: -110},
		{ID: 17, Owner: "Adam", GameID: "cin-bal", Market: marketTotal, Side: sideOver, Line: new(51.5), Odds: -110},
		{
			ID:         18,
			Owner:      "Adam",
			GameID:     "cin-bal",
			Market:     marketPassYds,
			Team:       "BAL",
			PlayerID:   "lamar",
			PlayerName: "Lamar Jackson",
			Side:       sideUnder,
			Line:       new(235.5),
			Odds:       -110,
		},
		{
			ID:         19,
			Owner:      "Adam",
			GameID:     "cin-bal",
			Market:     marketRecYds,
			Team:       "BAL",
			PlayerID:   "flowers",
			PlayerName: "Zay Flowers",
			Side:       sideUnder,
			Line:       new(62.5),
			Odds:       -110,
		},
		player(20, "Sam", "cin-bal", "CIN", "chase", "Ja'Marr Chase", marketRecYds, 88.5),
		player(21, "Sam", "cin-bal", "CIN", "higgins", "Tee Higgins", marketReceptions, 5.5),
		spread(22, "Sam", "cin-bal", "CIN", 6.5),
		{ID: 23, Owner: "Sam", GameID: "cin-bal", Market: marketTotal, Side: sideUnder, Line: new(44.5), Odds: -110},
	}
	return legs, teams
}

// assertOneShortSentence checks that a finding detail is one sentence ending
// in a single period and at most 100 characters.
func assertOneShortSentence(t *testing.T, label, text string) {
	t.Helper()
	assert.NotEmpty(t, text, label)
	assert.LessOrEqual(t, utf8.RuneCountInString(text), 100, "%s detail is too long: %q", label, text)
	assert.True(t, strings.HasSuffix(text, "."), "%s detail should end with a period: %q", label, text)
	body := strings.TrimSuffix(text, ".")
	for _, mark := range []string{".", "!", "?"} {
		assert.NotContains(t, body, mark, "%s detail should be one sentence: %q", label, text)
	}
}

// assertDetailNamesNobodyOrNoLines keeps player names, owners, teams, and
// betting lines out of the one-sentence finding detail.
func assertDetailNamesNobodyOrNoLines(t *testing.T, label, detail string, legs []Leg) {
	t.Helper()
	for _, leg := range legs {
		if leg.PlayerName != "" {
			assert.NotContains(t, detail, leg.PlayerName, "%s detail names a player", label)
			fields := strings.Fields(leg.PlayerName)
			if last := fields[len(fields)-1]; len(last) >= 3 {
				assert.NotContains(t, detail, last, "%s detail names a player", label)
			}
		}
		if leg.Owner != "" {
			assert.NotContains(t, detail, leg.Owner, "%s detail names an owner", label)
		}
		if leg.Team != "" {
			assert.NotContains(t, detail, leg.Team, "%s detail names a team", label)
		}
		if leg.Line != nil {
			line := strconv.FormatFloat(*leg.Line, 'f', 1, 64)
			assert.NotContains(t, detail, line, "%s detail spells out a line", label)
		}
		assert.NotContains(t, detail, selection(leg), "%s detail names a selection", label)
	}
}

//go:fix inline
func TestLintCopyNeverLectures(t *testing.T) {
	t.Parallel()

	catalogByCode := make(map[string]CatalogEntry)
	for _, entry := range Catalog() {
		catalogByCode[entry.Code] = entry
	}
	// These rows carry a dynamic label built from the slip, so the catalog
	// holds only an example.
	dynamicShort := map[string]bool{
		lintOneGamePile:    true,
		lintSameGameParlay: true,
		lintInjuredPlayer:  true,
	}
	legs, teams := lintCopyFixture()
	findings := Lint(legs, teams)
	require.NotEmpty(t, findings)

	seen := make(map[string]bool, len(findings))
	for _, finding := range findings {
		seen[finding.Code] = true
		assertValueCopy(t, finding.Code+" title", finding.Title)
		assertValueCopy(t, finding.Code+" detail", finding.Detail)
		assert.NotEmpty(t, finding.Kind, finding.Code)
		assert.NotEmpty(t, finding.Short, finding.Code)
		assert.LessOrEqual(
			t,
			utf8.RuneCountInString(finding.Short),
			24,
			"%s short label is too long: %q",
			finding.Code,
			finding.Short,
		)
		assertOneShortSentence(t, finding.Code, finding.Detail)
		assertDetailNamesNobodyOrNoLines(t, finding.Code, finding.Detail, legs)
		entry, ok := catalogByCode[finding.Code]
		require.True(t, ok, "lint code %s missing from catalog", finding.Code)
		assert.Equal(t, entry.LintKind, finding.Kind, finding.Code)
		assert.NotEmpty(t, entry.Short, finding.Code)
		assert.LessOrEqual(
			t,
			utf8.RuneCountInString(entry.Short),
			24,
			"%s catalog short label is too long",
			finding.Code,
		)
		if !dynamicShort[finding.Code] {
			assert.Equal(t, entry.Short, finding.Short, finding.Code)
		}
		if finding.Severity == LintGreen {
			lower := strings.ToLower(finding.Detail)
			assert.NotContains(t, lower, "same-game", "%s Green detail keeps the same-game sentence", finding.Code)
			assert.NotContains(t, lower, "move together", "%s Green detail keeps the same-game sentence", finding.Code)
			assert.NotContains(t, lower, "straight math", "%s Green detail keeps the same-game sentence", finding.Code)
		}
	}
	for _, code := range []string{
		"fav_spread_under", "pass_vs_rush", "dog_spread_fav_ml", "dog_spread_fav_ml_middle",
		"trailing_rb", "total_contradiction", "total_over_contradiction", "blowout_passing", "book_refuses",
		"one_game_pile", "same_game_parlay", "td_cluster", "receiver_cluster", "injured_player", "weather_over", "book_may_refuse",
		"pass_catch_stack", "quiet_game_stack", "fav_rb_td", "dog_passing_stack", "shootout_stack", "clock_drain_stack",
	} {
		assert.True(t, seen[code], "fixture should trip %s", code)
	}
	assertValueCopy(t, "one_game_pile all-in title", "Everything in one game")
	assertValueCopy(t, "one_game_pile heavy title", "Heavy on one game")
}
