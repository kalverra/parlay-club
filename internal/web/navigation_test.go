package web_test

import (
	"html"
	"io/fs"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

var backAnchorPattern = regexp.MustCompile(`(?s)<a\s+href="([^"]+)"\s+data-back\s`)

// assertBackLink checks that the layout draws exactly one back arrow and that
// it points at want.
func assertBackLink(t *testing.T, body, want string) {
	t.Helper()

	matches := backAnchorPattern.FindAllStringSubmatch(body, -1)
	require.Len(t, matches, 1, "the layout should draw exactly one back arrow")
	assert.Equal(t, want, html.UnescapeString(matches[0][1]))
}

// TestLayoutMarksTheAppHeaderForTheTrail checks the hook app.js uses to decide
// whether a page has the app header (and therefore participates in the trail).
func TestLayoutMarksTheAppHeaderForTheTrail(t *testing.T) {
	t.Parallel()

	withHeader := renderPage(t, "slip", webui.Page{
		Title: "Manage slip",
		Tab:   webui.TabWeek,
		Back:  &webui.BackLink{Href: "/slips/7"},
	})
	assert.Contains(t, withHeader, "data-app-header")

	withoutHeader := renderPage(t, "slip", webui.Page{Title: "Sign in"})
	assert.NotContains(t, withoutHeader, "data-app-header")
	assert.NotContains(t, withoutHeader, "data-back")
}

// TestAppJSReadsNavigationTrailMarkup checks that the trail script still reads
// the header, arrow, skip marker, and history hooks the templates emit.
func TestAppJSReadsNavigationTrailMarkup(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)

	for _, needle := range []string{
		`"pc_trail"`,
		`"[data-app-header]"`,
		`"[data-back]"`,
		`event.target.closest("[data-back]")`,
		`"[data-trail-skip]"`,
		`"htmx:pushedIntoHistory"`,
		`"pagehide"`,
	} {
		assert.Contains(t, string(source), needle)
	}
}
