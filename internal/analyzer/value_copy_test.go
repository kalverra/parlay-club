package analyzer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// bannedValuePhrases are the lecture words grading copy must never use. The
// tone is a sharp friend, not an explainer who tells the group how to bet.
var bannedValuePhrases = []string{
	"+ev", "expected value", "edge", "bankroll", "bet fewer", "fewer legs",
	"bet less", "win probability", "odds of winning", "chance to win",
}

func assertValueCopy(t *testing.T, label, text string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, phrase := range bannedValuePhrases {
		assert.NotContains(t, lower, phrase, "%s must not lecture: %q", label, text)
	}
}

func TestValueCopyNeverLectures(t *testing.T) {
	t.Parallel()

	for band, summary := range hitSummaries {
		assert.NotEmpty(t, summary, "band %d", band)
		assertValueCopy(t, "hit summary", summary)
	}
	for key, verdict := range valueVerdicts {
		assert.NotEmpty(t, verdict, "%+v", key)
		assertValueCopy(t, "verdict", verdict)
	}
	for _, tag := range PriceTags() {
		verdict := valueVerdictFallbacks[tag]
		assert.NotEmpty(t, verdict, "tag %q", tag)
		assertValueCopy(t, "fallback verdict", verdict)
	}

	fixtures := []struct {
		name string
		leg  Leg
		game Game
	}{
		{
			name: "everything at once",
			leg:  Leg{Market: marketSpread, Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -500},
			game: Game{Quotes: map[SharpLineKey]MarketQuote{
				makeSharpLineKey(sharpKeyForLeg(Leg{Market: marketSpread, Team: "BUF", Side: "TEAM"}), new(-3.5)): {
					MedianImplied: 0.8033, HoldPct: 0.15, BookCount: 4,
				},
			}},
		},
		{
			name: "good key with a measured hold",
			leg:  Leg{Market: marketSpread, Team: "BUF", Side: "TEAM", Line: new(-2.5), Odds: -110},
			game: Game{Quotes: map[SharpLineKey]MarketQuote{
				makeSharpLineKey(sharpKeyForLeg(Leg{Market: marketSpread, Team: "BUF", Side: "TEAM"}), new(-2.5)): {
					MedianImplied: parlay.ImpliedProb(-110), HoldPct: 0.12, BookCount: 4,
				},
			}},
		},
		{
			name: "estimated hold and a thin price",
			leg: Leg{
				Market:     marketPassYds,
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(265.5),
				Odds:       300,
			},
			game: Game{},
		},
		{
			name: "best price",
			leg: Leg{
				Market:     marketPassYds,
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(265.5),
				Odds:       -110,
			},
			game: Game{Quotes: map[SharpLineKey]MarketQuote{
				makeSharpLineKey(sharpKeyForLeg(Leg{
					Market: marketPassYds, Team: "BUF", PlayerName: "Josh Allen", Side: "OVER",
				}), new(265.5)): {
					MedianImplied: parlay.ImpliedProb(-110) + 0.03, HoldPct: 0.045, BookCount: 5,
				},
			}},
		},
	}

	for _, fixture := range fixtures {
		value := gradeValue(fixture.leg, fixture.game)
		assert.NotEmpty(t, value.Verdict, fixture.name)
		assertValueCopy(t, fixture.name+" verdict", value.Verdict)
		for _, row := range value.Rows {
			assert.NotEmpty(t, row.Label, fixture.name)
			assert.NotEmpty(t, row.Detail, fixture.name)
			assertValueCopy(t, fixture.name+" "+row.Code+" label", row.Label)
			assertValueCopy(t, fixture.name+" "+row.Code+" detail", row.Detail)
		}
	}
}
