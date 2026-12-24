package web

import (
	"io/fs"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

var jsThemeEntry = regexp.MustCompile(
	`\{\s*id:\s*"([^"]+)",\s*label:\s*"([^"]+)",\s*shortLabel:\s*"([^"]+)",\s*` +
		`colorScheme:\s*"([^"]+)",\s*themeColor:\s*"([^"]+)"\s*\}`,
)

func jsThemeEntries(t *testing.T, script, constName string) map[ThemeID]Theme {
	t.Helper()

	arrayPattern := regexp.MustCompile(`(?s)const ` + regexp.QuoteMeta(constName) + ` = \[(.*?)\];`)
	arrayMatch := arrayPattern.FindStringSubmatch(script)
	require.Len(t, arrayMatch, 2, "missing %s in app.js", constName)

	themes := make(map[ThemeID]Theme)
	for _, match := range jsThemeEntry.FindAllStringSubmatch(arrayMatch[1], -1) {
		id := ThemeID(match[1])
		themes[id] = Theme{
			ID:          id,
			Label:       match[2],
			ShortLabel:  match[3],
			ColorScheme: match[4],
			ThemeColor:  match[5],
		}
	}
	require.NotEmpty(t, themes, "no theme entries found in %s", constName)
	return themes
}

// TestThemeCatalogMatchesTheBrowser keeps the Go theme allowlist and the
// browser's cycling catalog from drifting on IDs, labels, or colors.
func TestThemeCatalogMatchesTheBrowser(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	browserPermanent := jsThemeEntries(t, script, "themeCatalog")
	browserHolidays := jsThemeEntries(t, script, "holidayThemeCatalog")

	wantPermanent := make(map[ThemeID]Theme, len(permanentThemes))
	wantHolidays := make(map[ThemeID]Theme)
	for id := range allowedThemes {
		if permanentThemes[id] {
			wantPermanent[id] = allowedThemes[id]
		} else {
			wantHolidays[id] = allowedThemes[id]
		}
	}

	assert.Equal(t, wantPermanent, browserPermanent, "app.js permanent theme catalog must match the server")
	assert.Equal(t, wantHolidays, browserHolidays, "app.js holiday theme catalog must match the server")
}
