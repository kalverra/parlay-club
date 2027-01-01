package web_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/web"
)

type themePair struct {
	name string
	bg   string
	fg   string
	base string
}

type rgbaColor struct {
	r, g, b, a float64
}

func TestDeclaredThemePairsMeetAA(t *testing.T) {
	t.Parallel()

	pairsRaw, err := os.ReadFile("tailwind/pairs.css")
	require.NoError(t, err)
	pairs := parseThemePairs(t, string(pairsRaw))
	require.NotEmpty(t, pairs)

	themesRaw, err := os.ReadFile("tailwind/themes.css")
	require.NoError(t, err)
	themesCSS := string(themesRaw)

	compiledRaw, err := fs.ReadFile(web.Static, "static/app.css")
	require.NoError(t, err)
	compiledCSS := string(compiledRaw)

	referencedTokens := make(map[string]struct{})
	for _, p := range pairs {
		referencedTokens[p.bg] = struct{}{}
		referencedTokens[p.fg] = struct{}{}
		if p.base != "" {
			referencedTokens[p.base] = struct{}{}
		}
	}

	for _, theme := range testThemeIDs {
		t.Run("theme_"+theme, func(t *testing.T) {
			t.Parallel()

			tokens := themeTokens(t, themesCSS, theme)
			for token := range referencedTokens {
				_, ok := tokens[token]
				assert.True(t, ok, "theme %s missing token %s referenced by pairs.css", theme, token)
			}

			for _, p := range pairs {
				bgRaw, ok := tokens[p.bg]
				require.True(t, ok, "theme %s missing %s for %s", theme, p.bg, p.name)
				fgRaw, ok := tokens[p.fg]
				require.True(t, ok, "theme %s missing %s for %s", theme, p.fg, p.name)

				bg := parseCSSColor(t, bgRaw)
				fg := parseCSSColor(t, fgRaw)

				if bg.a < 0.999 {
					require.NotEmpty(
						t,
						p.base,
						"theme %s %s has translucent bg %s (%s) without declared base",
						theme,
						p.name,
						p.bg,
						bgRaw,
					)
					baseRaw, ok := tokens[p.base]
					require.True(t, ok, "theme %s missing base %s for %s", theme, p.base, p.name)
					base := parseCSSColor(t, baseRaw)
					require.GreaterOrEqual(
						t,
						base.a,
						0.999,
						"theme %s base %s (%s) for %s must be opaque",
						theme,
						p.base,
						baseRaw,
						p.name,
					)
					bg = compositeRGBA(bg, base)
				}
				if fg.a < 0.999 {
					fg = compositeRGBA(fg, bg)
				}

				ratio := contrastRatio(
					[3]float64{fg.r / 255, fg.g / 255, fg.b / 255},
					[3]float64{bg.r / 255, bg.g / 255, bg.b / 255},
				)
				assert.GreaterOrEqual(
					t,
					ratio,
					4.5,
					"theme %s %s: %s (%s) on %s (%s) [base=%s] contrast is %.2f:1, want >= 4.50:1",
					theme,
					p.name,
					p.fg,
					fgRaw,
					p.bg,
					bgRaw,
					p.base,
					ratio,
				)
			}

			// Verify compiled app.css carries the theme's tokens.
			for token := range referencedTokens {
				assert.Contains(t, compiledCSS, token+":", "compiled app.css missing token %s", token)
			}
		})
	}
}

func parseThemePairs(t *testing.T, css string) []themePair {
	t.Helper()

	stripped := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	declPattern := regexp.MustCompile(`(--pair-[a-z0-9-]+)\s*:\s*([^;]+);`)
	varPattern := regexp.MustCompile(`var\((--[a-z0-9-]+)\)`)

	matches := declPattern.FindAllStringSubmatch(stripped, -1)
	pairs := make([]themePair, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		vars := varPattern.FindAllStringSubmatch(m[2], -1)
		require.True(
			t,
			len(vars) == 2 || len(vars) == 3,
			"pair %s must declare 2 or 3 var(--token) entries, got %q",
			name,
			m[2],
		)
		p := themePair{
			name: name,
			bg:   vars[0][1],
			fg:   vars[1][1],
		}
		if len(vars) == 3 {
			p.base = vars[2][1]
		}
		pairs = append(pairs, p)
	}
	return pairs
}

func parseCSSColor(t *testing.T, raw string) rgbaColor {
	t.Helper()

	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "#") {
		hex := value[1:]
		switch len(hex) {
		case 3:
			r, err := strconv.ParseUint(hex[0:1]+hex[0:1], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			g, err := strconv.ParseUint(hex[1:2]+hex[1:2], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			b, err := strconv.ParseUint(hex[2:3]+hex[2:3], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			return rgbaColor{r: float64(r), g: float64(g), b: float64(b), a: 1}
		case 6:
			r, err := strconv.ParseUint(hex[0:2], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			g, err := strconv.ParseUint(hex[2:4], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			b, err := strconv.ParseUint(hex[4:6], 16, 8)
			require.NoError(t, err, "invalid hex color %q", raw)
			return rgbaColor{r: float64(r), g: float64(g), b: float64(b), a: 1}
		default:
			require.FailNow(t, fmt.Sprintf("unsupported hex color %q", raw))
		}
	}

	rgbPattern := regexp.MustCompile(
		`^rgba?\(\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)(?:\s*[/,]\s*([0-9.]+%?))?\s*\)$`,
	)
	m := rgbPattern.FindStringSubmatch(value)
	require.Len(t, m, 5, "unsupported CSS color %q", raw)

	r, err := strconv.ParseFloat(m[1], 64)
	require.NoError(t, err)
	g, err := strconv.ParseFloat(m[2], 64)
	require.NoError(t, err)
	b, err := strconv.ParseFloat(m[3], 64)
	require.NoError(t, err)
	a := 1.0
	if m[4] != "" {
		if rawPct, ok := strings.CutSuffix(m[4], "%"); ok {
			pct, err := strconv.ParseFloat(rawPct, 64)
			require.NoError(t, err)
			a = pct / 100
		} else {
			a, err = strconv.ParseFloat(m[4], 64)
			require.NoError(t, err)
		}
	}
	return rgbaColor{r: r, g: g, b: b, a: a}
}

func compositeRGBA(top, bottom rgbaColor) rgbaColor {
	alpha := top.a + bottom.a*(1-top.a)
	if alpha <= 0 {
		return rgbaColor{}
	}
	return rgbaColor{
		r: (top.r*top.a + bottom.r*bottom.a*(1-top.a)) / alpha,
		g: (top.g*top.a + bottom.g*bottom.a*(1-top.a)) / alpha,
		b: (top.b*top.a + bottom.b*bottom.a*(1-top.a)) / alpha,
		a: alpha,
	}
}

func TestNoRetiredBackgroundlessInkClasses(t *testing.T) {
	t.Parallel()

	retired := regexp.MustCompile(`\b(?:text|fill|bg|border|ring|stroke|decoration)-ink(?:-(?:muted|subtle))?\b`)
	standaloneAccent := regexp.MustCompile(`\btext-accent\b(?:[^-]|$)`)

	var paths []string
	for _, pattern := range []string{"templates/*.html", "../internal/web/*.go"} {
		matches, err := filepath.Glob(pattern)
		require.NoError(t, err)
		paths = append(paths, matches...)
	}
	require.NotEmpty(t, paths)

	for _, p := range paths {
		raw, err := os.ReadFile(p) //nolint:gosec // test reads repo-local files from fixed globs
		require.NoError(t, err)
		content := string(raw)
		assert.False(
			t,
			retired.MatchString(content),
			"%s still uses retired background-less ink class (%q)",
			p,
			retired.FindString(content),
		)
		assert.False(
			t,
			standaloneAccent.MatchString(content),
			"%s still uses standalone text-accent instead of text-accent-text or text-accent-ink",
			p,
		)
	}
}
