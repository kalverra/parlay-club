package analyzer

import (
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/tz"
)

func flatReports(scores ...int) []LegReport {
	reports := make([]LegReport, len(scores))
	for i, score := range scores {
		reports[i] = LegReport{
			LegID: int64(i + 1),
			Value: ValueGrade{
				Tag:   valuePriceTag(score, nil),
				Score: score,
			},
		}
	}
	return reports
}

func TestBuildScoreRedFindingCostsEight(t *testing.T) {
	t.Parallel()

	legs := make([]Leg, 4)
	for i := range legs {
		legs[i] = Leg{ID: int64(i + 1), Market: marketML, Odds: -110}
	}
	reports := flatReports(90, 90, 90, 90)

	base := buildTicketScore(legs, reports, nil, nil)
	require.True(t, base.Scored)
	assert.Equal(t, 90, base.Score)
	assert.False(t, base.Bloat)

	withRed := buildTicketScore(legs, reports, []LintFinding{
		{Code: lintFavSpreadUnder, Severity: LintRed, LegIDs: []int64{1, 2}},
	}, nil)
	assert.Equal(t, base.Score-8, withRed.Score)
}

func TestBuildScoreBloatAndFloor(t *testing.T) {
	t.Parallel()

	legs := make([]Leg, 7)
	for i := range legs {
		legs[i] = Leg{ID: int64(i + 1), Market: marketML, Odds: -476}
	}
	reports := flatReports(90, 90, 90, 90, 90, 90, 90)

	score := buildTicketScore(legs, reports, nil, nil)
	require.True(t, score.Scored)
	assert.True(t, score.Bloat)
	assert.Equal(t, 77, score.Score)

	taxed := buildTicketScore(legs, flatReports(10, 10, 10, 10, 10, 10, 10), []LintFinding{
		{Code: lintFavSpreadUnder, Severity: LintRed},
		{Code: lintPassVsRush, Severity: LintRed},
		{Code: lintDogSpreadFavML, Severity: LintRed},
	}, nil)
	assert.True(t, taxed.Scored)
	assert.True(t, taxed.Bloat)
	assert.Zero(t, taxed.Score)
}

func TestBuildScoreWithoutGradedLegsIsUnscored(t *testing.T) {
	t.Parallel()

	score := buildTicketScore(
		[]Leg{{ID: 1, Market: marketML, Odds: -110}, {ID: 2, Market: marketML, Odds: 120}},
		[]LegReport{{LegID: 1}, {LegID: 2}},
		nil,
		nil,
	)
	assert.False(t, score.Scored)
	assert.Zero(t, score.Score)
	assert.False(t, score.Bloat)
}

func TestPacingCopyNeverLectures(t *testing.T) {
	t.Parallel()

	monday := time.Date(2026, time.November, 9, 20, 15, 0, 0, tz.Eastern)
	sunday := time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern)
	notes := []string{
		pacingNote([]pacingGroup{
			{label: "Early", ids: []int64{1, 2, 3}, kickoff: sunday},
			{label: "MNF", ids: []int64{4}, kickoff: monday},
		}, true),
		pacingNote([]pacingGroup{{label: "Early", ids: []int64{1, 2, 3}, kickoff: sunday}}, true),
	}
	for _, note := range notes {
		assert.NotEmpty(t, note)
		assertValueCopy(t, "pacing note", note)
	}
}

func TestCatalogCoversEveryCode(t *testing.T) {
	t.Parallel()

	byCode := make(map[string]CatalogEntry)
	for _, entry := range Catalog() {
		require.NotEmpty(t, entry.Code, "catalog code")
		require.NotEmpty(t, entry.Label, entry.Code)
		require.NotEmpty(t, entry.Rule, entry.Code)
		require.NotEmpty(t, entry.Anchor, entry.Code)
		_, duplicate := byCode[entry.Code]
		assert.False(t, duplicate, "duplicate catalog code %s", entry.Code)
		byCode[entry.Code] = entry
		assertValueCopy(t, entry.Code+" label", entry.Label)
		assertValueCopy(t, entry.Code+" rule", entry.Rule)
		if entry.Kind == CatalogLint {
			assert.NotEmpty(t, entry.LintKind, entry.Code)
			assert.NotEmpty(t, entry.Short, entry.Code)
			assert.LessOrEqual(t, utf8.RuneCountInString(entry.Short), 24, entry.Code)
		}
	}

	for code := range valueVerdicts {
		assert.Contains(t, byCode, code.code, "value verdict code")
	}
	for _, code := range []string{
		explanationChalkTax, explanationHoldDrag, explanationHoldDragEst, explanationKeyGood,
		explanationKeyBad, explanationPriceBest, explanationPriceGood, explanationPriceShort,
		explanationPricePoor, explanationPriceThin,
	} {
		assert.Equal(t, CatalogValue, byCode[code].Kind, code)
	}
	assert.Equal(t, "0", byCode[explanationHoldDragEst].Points, "estimated hold never scores")
	assert.Contains(t, byCode[explanationHoldDrag].Rule, "Measured")
	assert.NotContains(t, byCode[explanationHoldDrag].Rule, "baseline")
	assert.NotContains(t, byCode["value_grade"].Rule, "85")
	assert.NotContains(t, byCode["value_grade"].Rule, "84")
	for _, code := range []string{
		"book_cut", "cut_guess", "cut_skip", "cut_same_game",
		CalloutConflict, CalloutRipOff, CalloutBloat,
	} {
		assert.Equal(t, CatalogParlay, byCode[code].Kind, code)
		assert.Equal(t, "ticket-cost", byCode[code].Anchor, code)
	}

	legs, games := lintCopyFixture()
	for _, finding := range Lint(legs, games) {
		entry, ok := byCode[finding.Code]
		require.True(t, ok, "lint code %s missing from catalog", finding.Code)
		assert.Equal(t, CatalogLint, entry.Kind, finding.Code)
		assert.Equal(t, entry.LintKind, finding.Kind, finding.Code)
		assert.Equal(t, "lint-"+finding.Code, entry.Anchor, finding.Code)
	}
}
