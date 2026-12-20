package web_test

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/web"
)

func TestStaticAssetsEmbedded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
	}{
		{name: "generated CSS", path: "static/app.css"},
		{name: "app script", path: "static/app.js"},
		{name: "html2canvas-pro script", path: "static/html2canvas-pro.min.js"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			content, err := fs.ReadFile(web.Static, test.path)
			require.NoError(t, err)
			assert.NotEmpty(t, content)
		})
	}
}

// TestVendoredHTMX keeps the vendored library named with its version, which is
// also how the templates reference it.
// TestChanceThemeTokensAndClasses keeps the four green-to-red chance spectrum
// tokens in every theme and out of the grade, danger, warning, and positive palettes.
func TestChanceThemeTokensAndClasses(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	themes := []string{"paper-turf", "redzone", "almanac"}
	tokens := []string{
		"--chance-1", "--chance-1-border", "--chance-1-ink",
		"--chance-2", "--chance-2-border", "--chance-2-ink",
		"--chance-3", "--chance-3-border", "--chance-3-ink",
		"--chance-4", "--chance-4-border", "--chance-4-ink",
	}

	for _, theme := range themes {
		t.Run("theme_"+theme, func(t *testing.T) {
			t.Parallel()

			blockPattern := regexp.MustCompile(`(?s)\[data-theme="` + regexp.QuoteMeta(theme) + `"\]\s*\{([^}]*)\}`)
			match := blockPattern.FindStringSubmatch(inputCSS)
			require.Len(t, match, 2, "missing theme block for %s", theme)
			block := match[1]

			for _, token := range tokens {
				valPattern := regexp.MustCompile(regexp.QuoteMeta(token) + `\s*:\s*([^;]+);`)
				valMatch := valPattern.FindStringSubmatch(block)
				require.Len(t, valMatch, 2, "missing %s in theme %s", token, theme)
				val := strings.TrimSpace(valMatch[1])
				assert.NotEmpty(t, val, "empty %s in theme %s", token, theme)
				for _, reserved := range []string{"--positive", "--danger", "--warning", "--grade-"} {
					assert.NotContains(t, val, reserved, "%s in theme %s must not reuse %s", token, theme, reserved)
				}
			}

			assert.Contains(t, compiledCSS, "--chance-1", "compiled app.css missing chance tokens for %s", theme)
		})
	}

	for _, class := range []string{"chance-1", "chance-2", "chance-3", "chance-4"} {
		assert.Contains(t, inputCSS, "."+class)
		assert.Contains(t, compiledCSS, "."+class)
	}
}

func TestVendoredHTMX(t *testing.T) {
	t.Parallel()

	name := regexp.MustCompile(`^htmx-2\.\d+\.\d+\.min\.js$`)

	matches, err := fs.Glob(web.Static, "static/htmx-*.min.js")
	require.NoError(t, err)
	require.Len(t, matches, 1)

	assert.Regexp(t, name, path.Base(matches[0]))

	content, err := fs.ReadFile(web.Static, matches[0])
	require.NoError(t, err)
	assert.NotEmpty(t, content)
}

func TestBuildGradeThemeTokensAndClasses(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	themes := []string{"paper-turf", "redzone", "almanac"}
	requiredTokens := []string{
		"--grade-clean",
		"--grade-clean-soft",
		"--grade-clean-ink",
		"--grade-solid",
		"--grade-solid-soft",
		"--grade-solid-ink",
	}

	for _, theme := range themes {
		t.Run("theme_"+theme, func(t *testing.T) {
			t.Parallel()

			blockPattern := regexp.MustCompile(`(?s)\[data-theme="` + regexp.QuoteMeta(theme) + `"\]\s*\{([^}]*)\}`)
			match := blockPattern.FindStringSubmatch(inputCSS)
			require.Len(t, match, 2, "missing theme block for %s", theme)
			block := match[1]

			for _, token := range requiredTokens {
				valPattern := regexp.MustCompile(regexp.QuoteMeta(token) + `\s*:\s*([^;]+);`)
				valMatch := valPattern.FindStringSubmatch(block)
				require.Len(t, valMatch, 2, "missing %s in theme %s", token, theme)
				val := strings.TrimSpace(valMatch[1])
				assert.NotEmpty(t, val, "empty %s in theme %s", token, theme)
				assert.NotContains(t, val, "--positive", "%s in theme %s must not reference --positive", token, theme)
			}

			compiledBlockPattern := regexp.MustCompile(
				`\[data-theme=` + regexp.QuoteMeta(theme) + `\][^{]*\{[^}]*--grade-clean:[^}]*--grade-solid:`,
			)
			assert.Regexp(
				t,
				compiledBlockPattern,
				compiledCSS,
				"compiled app.css missing grade tokens for %s",
				theme,
			)
		})
	}

	gradeRulePattern := regexp.MustCompile(
		`(?s)(\.(?:grade|price)-[a-z-]+(?:\s*,\s*\.(?:grade|price)-[a-z-]+)*)\s*\{([^}]*)\}`,
	)
	for _, source := range []struct {
		name string
		css  string
	}{
		{name: "input.css", css: inputCSS},
		{name: "app.css", css: compiledCSS},
	} {
		matches := gradeRulePattern.FindAllStringSubmatch(source.css, -1)
		require.NotEmpty(t, matches, "expected .grade-* and .price-* rules in %s", source.name)

		seen := make(map[string]string)
		for _, m := range matches {
			selector, body := m[1], m[2]
			assert.NotContains(t, body, "--positive", "%s rule %q must not reference --positive", source.name, selector)
			seen[selector] = body
		}

		for _, check := range []struct {
			selector string
			token    string
		}{
			{".grade-a", "--grade-clean"},
			{".grade-a", "--grade-clean-soft"},
			{".grade-a", "--grade-clean-ink"},
			{".grade-b", "--grade-solid"},
			{".grade-b", "--grade-solid-soft"},
			{".grade-b", "--grade-solid-ink"},
			{".price-good", "--grade-clean"},
			{".price-good", "--grade-clean-soft"},
			{".price-good", "--grade-clean-ink"},
			{".price-fair", "--grade-solid"},
			{".price-fair", "--grade-solid-soft"},
			{".price-fair", "--grade-solid-ink"},
			{".price-rip-off", "--danger"},
			{".price-rip-off", "--danger-soft"},
			{".price-rip-off", "--danger-ink"},
		} {
			assert.Contains(
				t,
				seen[check.selector],
				check.token,
				"%s %s should use %s",
				source.name,
				check.selector,
				check.token,
			)
		}
	}
}

func TestTicketCardClassesCompiled(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	classes := []string{
		"ui-ticket-card",
		"ui-ticket-header",
		"ui-ticket-rows",
		"ui-ticket-row",
		"ui-ticket-ou-grid",
		"ui-ticket-cell",
		"ui-ticket-cell--good",
		"ui-ticket-cell--fair",
		"ui-ticket-cell--ripoff",
		"ui-ticket-cell--picked",
	}

	for _, class := range classes {
		assert.Contains(t, inputCSS, "."+class, "input.css missing .%s", class)
		assert.Contains(t, compiledCSS, "."+class, "app.css missing .%s", class)
	}

	assert.Contains(t, compiledCSS, "[data-theme=redzone] .ui-ticket-card")
	assert.Contains(t, compiledCSS, "[data-theme=almanac] .ui-ticket-card")
	assert.Contains(t, compiledCSS, "--grade-clean-soft")
	assert.Contains(t, compiledCSS, "--danger-soft")
	assert.Contains(t, compiledCSS, "--positive-soft")
}

func TestLegDeleteBusyScopedToListItem(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	assert.Contains(t, inputCSS, "li.htmx-request .leg-delete-label")
	assert.Contains(t, inputCSS, "li.htmx-request .leg-delete-busy")
	assert.Contains(t, compiledCSS, "li.htmx-request .leg-delete-label")
	assert.Contains(t, compiledCSS, "li.htmx-request .leg-delete-busy")
	assert.NotContains(t, compiledCSS, ",.htmx-request .leg-delete-label")
	assert.NotContains(t, compiledCSS, "}.htmx-request .leg-delete-busy")
}
