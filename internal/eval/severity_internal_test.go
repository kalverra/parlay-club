package eval

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestLintSeverityNamesIncludeNote(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "note", lintSeverityLabel(analyzer.LintNote))
	assert.Equal(t, 3, severityRank("note"))
	assert.Equal(t, "red", lintSeverityLabel(analyzer.LintRed))
	assert.Equal(t, "yellow", lintSeverityLabel(analyzer.LintYellow))
	assert.Equal(t, "green", lintSeverityLabel(analyzer.LintGreen))
}
