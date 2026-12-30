package web_test

import (
	"io/fs"
	"math"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/web"
)

// testThemeIDs is the CSS theme catalog every token test covers.
var testThemeIDs = []string{"paper-turf", "redzone", "almanac", "thanksgiving", "christmas"}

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

	themes := testThemeIDs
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

	themes := testThemeIDs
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
		"ui-market-btn",
		"ui-market-btn--good",
		"ui-market-btn--fair",
		"ui-market-btn--ripoff",
		"ui-market-btn--picked",
	}

	for _, class := range classes {
		assert.Contains(t, inputCSS, "."+class, "input.css missing .%s", class)
		assert.Contains(t, compiledCSS, "."+class, "app.css missing .%s", class)
	}

	bodies := cssRuleBodies(inputCSS)
	for _, shared := range []struct {
		name      string
		selectors []string
	}{
		{name: "surface", selectors: []string{".ui-ticket-cell", ".ui-market-btn"}},
		{name: "good", selectors: []string{".ui-ticket-cell--good", ".ui-market-btn--good"}},
		{name: "fair", selectors: []string{".ui-ticket-cell--fair", ".ui-market-btn--fair"}},
		{name: "ripoff", selectors: []string{".ui-ticket-cell--ripoff", ".ui-market-btn--ripoff"}},
		{name: "picked", selectors: []string{".ui-ticket-cell--picked", ".ui-market-btn--picked"}},
		{
			name:      "picked hover",
			selectors: []string{".ui-ticket-cell--picked:hover:not(:disabled)", ".ui-market-btn--picked:hover:not(:disabled)"},
		},
	} {
		body := sharedCSSRule(t, bodies, shared.selectors...)
		if shared.name == "surface" {
			assert.Regexp(
				t,
				`min-height\s*:\s*2\.75rem\s*;`,
				body,
				"pick cells and market buttons keep the 44px floor",
			)
		}
	}

	assert.Contains(t, compiledCSS, "[data-theme=redzone] .ui-ticket-card")
	assert.Contains(t, compiledCSS, "[data-theme=almanac] .ui-ticket-card")
	assert.Contains(t, compiledCSS, "--grade-clean-soft")
	assert.Contains(t, compiledCSS, "--danger-soft")
	assert.Contains(t, compiledCSS, "--positive-soft")
}

func TestSharedComponentClassesCompiled(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	classes := []string{
		"ui-btn",
		"ui-btn--primary",
		"ui-btn--secondary",
		"ui-btn--ghost",
		"ui-btn--danger",
		"ui-btn--sm",
		"ui-badge",
		"ui-badge--pill",
		"ui-chip",
		"ui-segmented",
		"ui-disclosure-chevron",
		"ui-disclosure-body",
		"ui-strip",
		"ui-confirm-pulse",
	}

	for _, class := range classes {
		assert.Contains(t, inputCSS, "."+class, "input.css missing .%s", class)
		assert.Contains(t, compiledCSS, "."+class, "app.css missing .%s", class)
	}

	for _, want := range []string{
		".ui-btn:focus-visible",
		".ui-chip:focus-visible",
		".ui-segmented > :focus-visible",
	} {
		assert.Contains(t, inputCSS, want)
	}

	// Exact property values live in the input.css assertions above. The compiled
	// checks only pin selectors and token names so minifier serialization or
	// declaration order can change without breaking the contract.
	compiledCompact := compactCSS(compiledCSS)
	for _, want := range []string{
		".ui-btn:focus-visible",
		".ui-chip:focus-visible",
		".ui-segmented>:focus-visible",
		"details[open]>summary .ui-disclosure-chevron",
		".ui-strip[data-strip-scrollable]",
		".ui-disclosure-body",
		"@keyframes ui-disclosure-open",
		"@keyframes ui-confirm-pulse",
	} {
		assert.Contains(t, compiledCompact, compactCSS(want))
	}

	for _, want := range []string{
		"outline: 2px solid var(--accent);",
		"outline-offset: 2px;",
		"min-height: 2.75rem;",
		"border-radius: 9999px;",
		"details[open] > summary .ui-disclosure-chevron",
		"transform: rotate(180deg);",
		"overscroll-behavior-x: contain;",
		"scroll-snap-type: x proximity;",
		"scroll-snap-align: start;",
		"mask-image: linear-gradient(",
	} {
		assert.Contains(t, inputCSS, want)
	}

	// The primitives inherit tokens instead of hardcoding theme colors.
	for _, check := range []struct {
		selector string
		tokens   []string
	}{
		{selector: ".ui-btn--primary", tokens: []string{"--accent", "--accent-ink"}},
		{selector: ".ui-btn--secondary", tokens: []string{"--surface", "--line-strong", "--ink"}},
		{selector: ".ui-btn--danger", tokens: []string{"--danger", "--danger-soft", "--danger-ink"}},
		{selector: ".ui-badge", tokens: []string{"--surface-2", "--line-strong", "--ink-muted"}},
		{selector: ".ui-chip", tokens: []string{"--surface", "--line-strong", "--ink"}},
		{selector: ".ui-segmented", tokens: []string{"--surface-2", "--line"}},
	} {
		rule := compiledRuleBody(t, compiledCSS, check.selector)
		for _, token := range check.tokens {
			assert.Contains(t, rule, token, "%s should use %s", check.selector, token)
		}
	}

	for _, selector := range []string{
		".ui-chip[aria-pressed=true]",
		".ui-chip.is-active",
		".ui-chip[aria-current=true]",
	} {
		assert.Contains(t, compiledCompact, selector)
	}
	assert.Contains(t, compiledCompact, "--accent-ink")

	// Theme overrides preserve Almanac's ink borders and RedZone's tight radius.
	for _, want := range []string{
		"[data-theme=almanac].ui-btn:not(.ui-btn--ghost)",
		"[data-theme=almanac].ui-badge",
		"[data-theme=redzone].ui-btn",
	} {
		assert.Contains(t, compiledCompact, want)
	}

	reducedMotion := compactCSS(reducedMotionCSS(t, compiledCSS))
	for _, want := range []string{
		".ui-confirm-pulse",
		".ui-disclosure-body",
		".ui-disclosure-chevron",
		".ui-btn",
		".ui-chip",
		".ui-segmented>button",
		".ui-btn:active:not(:disabled)",
		".ui-chip:active:not(:disabled)",
	} {
		assert.Contains(t, reducedMotion, want)
	}

	// Every theme supplies the tokens the shared primitives consume.
	requiredTokens := []string{
		"--surface", "--surface-2", "--line", "--line-strong",
		"--accent", "--accent-ink", "--danger", "--danger-soft", "--danger-ink",
		"--ink", "--ink-muted",
	}
	for _, theme := range testThemeIDs {
		tokens := themeTokens(t, inputCSS, theme)
		for _, token := range requiredTokens {
			assert.Contains(t, tokens, token, "theme %s missing token %s used by shared primitives", theme, token)
		}
	}
}

func TestTouchTargetFloorAndTabBarCompiled(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	for _, want := range []string{
		"--tab-bar-h: 3.25rem;",
		"--dock-reserve: 15rem;",
		".ui-tab-bar {",
		"min-height: var(--tab-bar-h);",
		`.ui-tab-bar [aria-current="page"]::before {`,
		"body:has(.ui-tab-bar) .ui-pick-dock {",
		"bottom: calc(var(--tab-bar-h) + env(safe-area-inset-bottom));",
		"padding-bottom: 0;",
		".ui-pick-dock {",
		"bottom: 0;",
		"#content:has(.ui-pick-dock) {",
		"padding-bottom: calc(var(--dock-reserve) + env(safe-area-inset-bottom));",
		".ui-dock-bar {",
		".ui-dock-tiles {",
		".ui-dock-tile {",
		".ui-dock-tile--theirs {",
		".ui-dock-tile-owner {",
		".ui-dock-stub {",
		".ui-help-bubble::after",
		"inset: -0.875rem;",
		".ui-switch::after",
		"inset: -0.625rem -0.375rem;",
	} {
		assert.Contains(t, inputCSS, want)
	}

	compiledCompact := compactCSS(compiledCSS)
	for _, want := range []string{
		":root{--tab-bar-h:3.25rem;--dock-reserve:15rem}",
		".ui-tab-bar{min-height:var(--tab-bar-h)}",
		".ui-tab-bar [aria-current=page]:before",
		"body:has(.ui-tab-bar) .ui-pick-dock{bottom:calc(var(--tab-bar-h) + env(safe-area-inset-bottom));padding-bottom:0}",
		"#content:has(.ui-pick-dock){padding-bottom:calc(var(--dock-reserve) + env(safe-area-inset-bottom))}",
		".ui-help-bubble,.ui-switch{position:relative}",
		`.ui-help-bubble:after{content:"";position:absolute;inset:-.875rem}`,
		`.ui-switch:after{content:"";position:absolute;inset:-.625rem -.375rem}`,
	} {
		assert.Contains(t, compiledCompact, compactCSS(want))
	}

	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-ticket-cell,.ui-market-btn"), "min-height:2.75rem")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-chip"), "min-height:2.75rem")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-btn"), "min-height:2.75rem")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-pick-dock"), "bottom:0")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-bar"), "min-height:2.75rem")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-bar"), "grid-template-areas")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-tiles"), "repeat(3,minmax(0,1fr))")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-tile"), "min-width:0")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-tile--theirs"), "border-style:dashed")
	assert.Contains(t, compiledRuleBody(t, compiledCSS, ".ui-dock-stub"), "grid-area:stub")
	assert.Contains(
		t,
		compiledRuleBody(t, compiledCSS, "body:has(.ui-tab-bar) .ui-pick-dock"),
		"padding-bottom:0",
	)
	assert.Contains(t, compiledCSS, "[data-theme=almanac] .ui-segmented")
}

func TestLegSheetMotionAndDisclosureTransitionsCompiled(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	for _, want := range []string{
		"overscroll-behavior: contain;",
		"transform: translateY(0.75rem);",
		"overlay 180ms allow-discrete",
		"@starting-style {",
		"dialog.leg-sheet[open]",
		"dialog.leg-sheet[open]::backdrop",
		"[aria-expanded=\"true\"] .ui-disclosure-chevron",
		"transition: transform 160ms ease;",
	} {
		assert.Contains(t, inputCSS, want)
	}

	sheetRule := compiledRuleBody(t, compiledCSS, "dialog.leg-sheet")
	assert.Contains(t, sheetRule, "overscroll-behavior:contain")
	assert.Contains(t, sheetRule, "opacity:0")
	assert.Contains(t, sheetRule, "translateY(.75rem)")
	assert.Contains(t, sheetRule, "allow-discrete")

	backdropRule := compiledRuleBody(t, compiledCSS, "dialog.leg-sheet::backdrop")
	assert.Contains(t, backdropRule, "opacity:0")
	assert.Contains(t, backdropRule, "allow-discrete")
	assert.Contains(t, backdropRule, "backdrop-filter:blur(2px)")

	compiledCompact := compactCSS(compiledCSS)
	for _, want := range []string{
		"dialog.leg-sheet[open]{opacity:1;transform:translateY(0)}",
		"dialog.leg-sheet[open]::backdrop{opacity:1}",
		"@starting-style{dialog.leg-sheet[open]{opacity:0;transform:translateY(.75rem)}}",
		"@starting-style{dialog.leg-sheet[open]::backdrop{opacity:0}}",
		"details[open]>summary .ui-disclosure-chevron,[aria-expanded=true] .ui-disclosure-chevron",
		".ui-strip{overscroll-behavior-x:contain;scroll-snap-type:x proximity",
	} {
		assert.Contains(t, compiledCompact, compactCSS(want))
	}

	reducedMotion := compactCSS(reducedMotionCSS(t, compiledCSS))
	for _, want := range []string{
		"dialog.leg-sheet",
		"dialog.leg-sheet::backdrop",
		"transition:none",
	} {
		assert.Contains(t, reducedMotion, want)
	}
}

func compactCSS(css string) string {
	return regexp.MustCompile(`\s+`).ReplaceAllString(css, "")
}

// cssRuleBodies maps each selector to the declaration bodies of the rules it
// appears in, normalizing whitespace and ignoring extra selectors in a group.
func cssRuleBodies(css string) map[string][]string {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	rulePattern := regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
	bodies := make(map[string][]string)
	for _, match := range rulePattern.FindAllStringSubmatch(css, -1) {
		body := match[2]
		for selector := range strings.SplitSeq(match[1], ",") {
			selector = strings.Join(strings.Fields(selector), " ")
			if selector == "" {
				continue
			}
			bodies[selector] = append(bodies[selector], body)
		}
	}
	return bodies
}

// sharedCSSRule returns the body of a rule that lists every selector, in any
// order or formatting and alongside other selectors.
func sharedCSSRule(t *testing.T, bodies map[string][]string, selectors ...string) string {
	t.Helper()

	for _, candidate := range bodies[selectors[0]] {
		shared := true
		for _, selector := range selectors[1:] {
			found := slices.Contains(bodies[selector], candidate)
			if !found {
				shared = false
				break
			}
		}
		if shared {
			return candidate
		}
	}
	require.Failf(t, "shared CSS rule missing", "no rule shares a body across %v", selectors)
	return ""
}

// reducedMotionCSS concatenates every prefers-reduced-motion block in css.
func reducedMotionCSS(t *testing.T, css string) string {
	t.Helper()

	var out strings.Builder
	marker := regexp.MustCompile(`@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{`)
	for _, loc := range marker.FindAllStringIndex(css, -1) {
		start := loc[1]
		depth := 1
		for i := start; i < len(css) && depth > 0; i++ {
			switch css[i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			if depth == 0 {
				out.WriteString(css[start:i])
				break
			}
		}
	}
	require.NotEmpty(t, out.String(), "compiled app.css missing prefers-reduced-motion block")
	return out.String()
}

func compiledRuleBody(t *testing.T, css, selector string) string {
	t.Helper()

	pattern := regexp.MustCompile(regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`)
	match := pattern.FindStringSubmatch(css)
	require.Len(t, match, 2, "missing compiled rule for %s", selector)
	return match[1]
}

func TestThemesDefineTheSameTokens(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	base := themeTokens(t, inputCSS, "paper-turf")
	require.NotEmpty(t, base)
	baseKeys := make([]string, 0, len(base))
	for key := range base {
		baseKeys = append(baseKeys, key)
	}

	for _, theme := range testThemeIDs {
		t.Run("theme_"+theme, func(t *testing.T) {
			t.Parallel()

			tokens := themeTokens(t, inputCSS, theme)
			keys := make([]string, 0, len(tokens))
			for key := range tokens {
				keys = append(keys, key)
			}
			assert.ElementsMatch(t, baseKeys, keys, "theme %s must define the same tokens as paper-turf", theme)
		})
	}
}

func TestHolidayThemeContrast(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	holidayThemes := []string{"thanksgiving", "christmas"}
	pairs := []struct {
		fg string
		bg string
	}{
		{fg: "--page-ink", bg: "--page"},
		{fg: "--page-muted", bg: "--page"},
		{fg: "--chrome-ink", bg: "--chrome-bg"},
		{fg: "--chrome-muted", bg: "--chrome-bg"},
		{fg: "--ink", bg: "--surface"},
		{fg: "--ink-muted", bg: "--surface"},
		{fg: "--ink-subtle", bg: "--surface"},
		{fg: "--ink", bg: "--surface-2"},
		{fg: "--ink-muted", bg: "--surface-2"},
		{fg: "--ink-subtle", bg: "--surface-2"},
		{fg: "--accent-ink", bg: "--accent"},
		{fg: "--accent", bg: "--surface"},
		{fg: "--positive-ink", bg: "--positive-soft"},
		{fg: "--warning-ink", bg: "--warning-soft"},
		{fg: "--danger-ink", bg: "--danger-soft"},
		{fg: "--grade-clean-ink", bg: "--grade-clean-soft"},
		{fg: "--grade-solid-ink", bg: "--grade-solid-soft"},
		{fg: "--mode-solo-ink", bg: "--mode-solo-soft"},
		{fg: "--mode-coop-ink", bg: "--mode-coop-soft"},
		{fg: "--mode-versus-ink", bg: "--mode-versus-soft"},
		{fg: "--chance-1-ink", bg: "--chance-1"},
		{fg: "--chance-2-ink", bg: "--chance-2"},
		{fg: "--chance-3-ink", bg: "--chance-3"},
		{fg: "--chance-4-ink", bg: "--chance-4"},
	}

	for _, theme := range holidayThemes {
		t.Run("theme_"+theme, func(t *testing.T) {
			t.Parallel()

			tokens := themeTokens(t, inputCSS, theme)
			for _, pair := range pairs {
				fgValue, ok := tokens[pair.fg]
				require.True(t, ok, "theme %s missing %s", theme, pair.fg)
				bgValue, ok := tokens[pair.bg]
				require.True(t, ok, "theme %s missing %s", theme, pair.bg)

				ratio := contrastRatio(parseHexColor(t, fgValue), parseHexColor(t, bgValue))
				assert.GreaterOrEqual(
					t,
					ratio,
					4.5,
					"theme %s %s on %s contrast is %.2f:1",
					theme,
					pair.fg,
					pair.bg,
					ratio,
				)
			}
		})
	}
}

func TestThanksgivingStitchedBorder(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	rulePattern := regexp.MustCompile(
		`(?s)\[data-theme="thanksgiving"\]\s*\.ui-site-header::after\s*\{([^}]*)\}`,
	)
	match := rulePattern.FindStringSubmatch(inputCSS)
	require.Len(t, match, 2, "missing Thanksgiving stitched border rule")
	rule := match[1]
	assert.Contains(t, rule, "pointer-events: none")
	assert.Contains(t, rule, "top: 100%")
	assert.Contains(t, rule, "content: \"\"")
	assert.NotContains(t, rule, "animation")

	assert.Contains(t, compiledCSS, "[data-theme=thanksgiving] .ui-site-header:after")
}

func TestChristmasStringLights(t *testing.T) {
	t.Parallel()

	inputRaw, err := os.ReadFile("tailwind/input.css")
	require.NoError(t, err)
	inputCSS := string(inputRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	rulePattern := regexp.MustCompile(
		`(?s)\[data-theme="christmas"\]\s*\.ui-site-header::after\s*\{([^}]*)\}`,
	)
	match := rulePattern.FindStringSubmatch(inputCSS)
	require.Len(t, match, 2, "missing Christmas string lights rule")
	rule := match[1]
	assert.Contains(t, rule, "pointer-events: none")
	assert.Contains(t, rule, "top: 100%")
	assert.Contains(t, rule, "content: \"\"")
	assert.NotContains(t, rule, "animation")

	assert.Contains(t, compiledCSS, "[data-theme=christmas] .ui-site-header:after")
}

func themeBlockCSS(t *testing.T, inputCSS, theme string) string {
	t.Helper()

	blockPattern := regexp.MustCompile(`(?s)\[data-theme="` + regexp.QuoteMeta(theme) + `"\]\s*\{([^}]*)\}`)
	match := blockPattern.FindStringSubmatch(inputCSS)
	require.Len(t, match, 2, "missing theme block for %s", theme)
	return match[1]
}

func themeTokens(t *testing.T, inputCSS, theme string) map[string]string {
	t.Helper()

	block := themeBlockCSS(t, inputCSS, theme)
	tokenPattern := regexp.MustCompile(`(--[a-z0-9-]+)\s*:\s*([^;]+);`)
	tokens := make(map[string]string)
	for _, match := range tokenPattern.FindAllStringSubmatch(block, -1) {
		tokens[match[1]] = strings.TrimSpace(match[2])
	}
	return tokens
}

func parseHexColor(t *testing.T, value string) [3]float64 {
	t.Helper()

	value = strings.TrimSpace(value)
	require.Len(t, value, 7, "expected #rrggbb color, got %q", value)
	require.Equal(t, byte('#'), value[0], "expected #rrggbb color, got %q", value)

	var rgb [3]float64
	for i := range 3 {
		channel, err := strconv.ParseUint(value[1+i*2:3+i*2], 16, 8)
		require.NoError(t, err)
		rgb[i] = float64(channel) / 255
	}
	return rgb
}

func contrastRatio(fg, bg [3]float64) float64 {
	foreground := relativeLuminance(fg)
	background := relativeLuminance(bg)
	if foreground < background {
		foreground, background = background, foreground
	}
	return (foreground + 0.05) / (background + 0.05)
}

func relativeLuminance(rgb [3]float64) float64 {
	linear := func(channel float64) float64 {
		if channel <= 0.04045 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(rgb[0]) + 0.7152*linear(rgb[1]) + 0.0722*linear(rgb[2])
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
