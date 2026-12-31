package analyzer

import (
	"testing"
	"time"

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

func parlayRow(t *testing.T, grade ParlayGrade, code string) Explanation {
	t.Helper()
	for _, row := range grade.Rows {
		if row.Code == code {
			return row
		}
	}
	require.FailNow(t, "missing parlay row", "code %s in %+v", code, grade.Rows)
	return Explanation{}
}

func assertParlaySum(t *testing.T, grade ParlayGrade) {
	t.Helper()
	sum := 0
	for _, row := range grade.Rows {
		sum += row.Impact
	}
	assert.Equal(t, grade.Score, sum, "parlay sum invariant")
}

func TestParlayRedFindingCostsEight(t *testing.T) {
	t.Parallel()

	legs := make([]Leg, 4)
	for i := range legs {
		legs[i] = Leg{ID: int64(i + 1), Market: marketML, Odds: -110}
	}
	reports := flatReports(90, 90, 90, 90)

	base := gradeParlay(legs, reports, nil, nil)
	require.Equal(t, 90, base.Score)

	withRed := gradeParlay(legs, reports, []LintFinding{
		{Code: lintFavSpreadUnder, Severity: LintRed, LegIDs: []int64{1, 2}},
	}, nil)
	assert.Equal(t, base.Score-8, withRed.Score)

	conflicts := parlayRow(t, withRed, explanationConflicts)
	assert.Equal(t, -8, conflicts.Impact)
	assert.Equal(t, "construction-review", conflicts.Anchor)
	assertParlaySum(t, withRed)
}

func TestParlayBloatAndFloor(t *testing.T) {
	t.Parallel()

	legs := make([]Leg, 7)
	for i := range legs {
		legs[i] = Leg{ID: int64(i + 1), Market: marketML, Odds: -476}
	}
	reports := flatReports(90, 90, 90, 90, 90, 90, 90)

	grade := gradeParlay(legs, reports, nil, nil)
	bloat := parlayRow(t, grade, explanationBloat)
	assert.Equal(t, -12, bloat.Impact)
	assert.Contains(t, bloat.Detail, "7 legs")
	assertParlaySum(t, grade)

	taxed := gradeParlay(legs, flatReports(10, 10, 10, 10, 10, 10, 10), []LintFinding{
		{Code: lintFavSpreadUnder, Severity: LintRed},
		{Code: lintPassVsRush, Severity: LintRed},
		{Code: lintDogSpreadFavML, Severity: LintRed},
	}, nil)
	assert.Zero(t, taxed.Score)
	floor := parlayRow(t, taxed, explanationFloor)
	assert.Positive(t, floor.Impact)
	assertParlaySum(t, taxed)
}

func TestParlayWithoutGradedLegsHasNoLetter(t *testing.T) {
	t.Parallel()

	grade := gradeParlay(
		[]Leg{{ID: 1, Market: marketML, Odds: -110}, {ID: 2, Market: marketML, Odds: 120}},
		[]LegReport{{LegID: 1}, {LegID: 2}},
		nil,
		nil,
	)
	assert.Empty(t, grade.Letter)
	assert.Empty(t, grade.Rows)
	assert.Zero(t, grade.Score)
	assert.Equal(t, 2, grade.Ungraded)
}

func TestParlayCopyNeverLectures(t *testing.T) {
	t.Parallel()

	for key, verdict := range parlayVerdicts {
		assert.NotEmpty(t, verdict, "%+v", key)
		assertValueCopy(t, "parlay verdict", verdict)
	}
	for letter, verdict := range parlayVerdictFallbacks {
		assert.NotEmpty(t, verdict, letter)
		assertValueCopy(t, "parlay fallback", verdict)
	}

	legs := make([]Leg, 7)
	for i := range legs {
		legs[i] = Leg{ID: int64(i + 1), Market: marketAnytimeTD, Odds: -476}
	}
	grade := gradeParlay(legs, flatReports(10, 10, 10, 10, 10, 10, 10), []LintFinding{
		{Code: lintFavSpreadUnder, Severity: LintRed},
		{Code: lintPassVsRush, Severity: LintRed},
		{Code: lintDogSpreadFavML, Severity: LintRed},
	}, nil)
	require.NotEmpty(t, grade.Rows)
	assertValueCopy(t, "parlay verdict", grade.Verdict)
	for _, row := range grade.Rows {
		assert.NotEmpty(t, row.Label, row.Code)
		assert.NotEmpty(t, row.Detail, row.Code)
		assertValueCopy(t, row.Code+" label", row.Label)
		assertValueCopy(t, row.Code+" detail", row.Detail)
	}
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
		explanationLegAverage, explanationBloat, explanationVigStack,
		explanationConflicts, explanationNoPrice, explanationFloor,
	} {
		assert.Equal(t, CatalogParlay, byCode[code].Kind, code)
	}

	legs, games := lintCopyFixture()
	for _, finding := range Lint(legs, games) {
		entry, ok := byCode[finding.Code]
		require.True(t, ok, "lint code %s missing from catalog", finding.Code)
		assert.Equal(t, CatalogLint, entry.Kind, finding.Code)
		assert.Equal(t, "lint-"+finding.Code, entry.Anchor, finding.Code)
	}
}
