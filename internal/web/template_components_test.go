package web_test

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

func TestTemplatesMeetTouchFloorAndSeparateDestructiveActions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		file     string
		contains []string
	}{
		{
			file: "partials.html",
			contains: []string{
				"ui-help-bubble",
				"ui-switch",
				"ui-pick-dock",
				`class="ui-badge shrink-0 uppercase tracking-wide"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
				`class="ui-btn ui-btn--danger ui-btn--sm"`,
				`class="inline-flex min-h-11`,
			},
		},
		{
			file:     "profile.html",
			contains: []string{"ui-switch"},
		},
		{
			file:     "layout.html",
			contains: []string{"ui-tab-bar", "h-11 w-11", "min-h-11"},
		},
		{
			file:     "groups.html",
			contains: []string{`class="flex flex-wrap items-center justify-between gap-2 sm:gap-3"`},
		},
		{
			file: "week.html",
			contains: []string{
				`class="flex min-w-0 flex-wrap items-center justify-end gap-2"`,
				`class="flex flex-wrap items-center justify-between gap-3 pt-1"`,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			t.Parallel()

			raw, err := fs.ReadFile(assets.Templates, "templates/"+test.file)
			require.NoError(t, err)
			source := string(raw)

			for _, want := range test.contains {
				assert.Contains(t, source, want)
			}
		})
	}
}

// TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives pins the shared
// phone-first density tokens and primitives in the compiled stylesheet while
// keeping semantic color rules and the utilities layer ahead of them.
func TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	for _, want := range []string{
		"--page-gutter-x:.625rem",
		"--page-gutter-t:.625rem",
		"--card-pad-x:.625rem",
		"--card-pad-y:.5rem",
		"--stack-gap:.625rem",
		"@media (min-width:640px){:root{--page-gutter-x:1rem;--page-gutter-t:1rem;--card-pad-x:1rem;--card-pad-y:.875rem;--stack-gap:1rem}}",
		".ui-card-pad{padding:var(--card-pad-y) var(--card-pad-x)}",
		".ui-row-list{",
		".ui-row-item{",
		".ui-row-list>.ui-row-item+.ui-row-item,.ui-row-item+.ui-row-item{border-top:1px solid var(--line)}",
		".ui-identity-wrap{",
		".ui-chip--compact{",
		`.ui-chip--compact:after{content:"";position:absolute;inset:-.5rem 0}`,
		`.ui-segmented>button:after,.ui-segmented>a:after,.ui-segmented>.ui-segmented-item:after{content:"";position:absolute;inset:-.5rem 0}`,
		`.ui-help-bubble:after{content:"";position:absolute;inset:-.875rem}`,
		`.ui-switch:after{content:"";position:absolute;inset:-.625rem -.375rem}`,
		".ui-strip:has(.ui-chip--compact){",
		".ui-strip:has(.ui-chip--compact){margin-block:-.5rem;padding-block:.5rem}",
	} {
		assert.Contains(t, style, want)
	}

	chip := strings.Index(style, ".ui-chip{")
	compactChip := strings.Index(style, ".ui-chip--compact{")
	require.NotEqual(t, -1, chip, "the base chip rule exists")
	require.NotEqual(t, -1, compactChip, "the compact chip rule exists")
	assert.Less(t, chip, compactChip, "the compact modifier overrides the base chip")

	rowList := strings.Index(style, ".ui-row-list{")
	require.NotEqual(t, -1, rowList)
	for _, semantic := range []string{
		".ui-badge{",
		".badge-won{",
		".chance-1{",
		".grade-a{",
		".price-good{",
	} {
		index := strings.Index(style, semantic)
		require.NotEqual(t, -1, index, "semantic rule %s exists", semantic)
		if semantic == ".ui-badge{" {
			assert.Less(t, index, strings.Index(style, ".chance-1{"),
				"ui-badge stays ahead of semantic chance colors")
			continue
		}
		assert.Less(t, rowList, index, "density primitives stay ahead of %s", semantic)
	}

	assert.Less(t, strings.Index(style, "@layer components{"), strings.Index(style, "@layer utilities{"),
		"component rules keep their layer order")
}

// TestTemplatesUseSharedPhoneGutters pins the compact shell spacing on the
// layout header and main container so screens share one phone gutter budget.
func TestTemplatesUseSharedPhoneGutters(t *testing.T) {
	t.Parallel()

	raw, err := fs.ReadFile(assets.Templates, "templates/layout.html")
	require.NoError(t, err)
	source := string(raw)

	for _, want := range []string{
		`<header data-app-header class="ui-site-header sticky top-0`,
		`class="mx-auto flex h-12 w-full`,
		"sm:h-14",
		`id="content"`,
		`px-2.5 pt-2.5 sm:px-4 sm:pt-4`,
	} {
		assert.Contains(t, source, want)
	}
}

// TestTemplatesUseCompactHitAreaPrimitives checks that templates adopt the
// compact chip, segmented control, and strip primitives whose expanded touch
// hit areas are pinned in the stylesheet guard above.
func TestTemplatesUseCompactHitAreaPrimitives(t *testing.T) {
	t.Parallel()

	checks := []struct {
		file string
		want []string
	}{
		{
			file: "templates/pickem.html",
			want: []string{"ui-strip", "ui-chip--compact"},
		},
		{
			file: "templates/slip.html",
			want: []string{"ui-segmented"},
		},
		{
			file: "templates/record.html",
			want: []string{"ui-segmented"},
		},
	}

	for _, check := range checks {
		raw, err := fs.ReadFile(assets.Templates, check.file)
		require.NoError(t, err)
		source := string(raw)
		for _, want := range check.want {
			assert.Contains(t, source, want, "%s uses %s", check.file, want)
		}
	}
}

// templateSourceSection returns the source between one template define header
// and the next one, so guards can inspect a single partial.
func templateSourceSection(t *testing.T, source, start, end string) string {
	t.Helper()

	from := strings.Index(source, start)
	require.NotEqual(t, -1, from, "missing template section %s", start)
	to := strings.Index(source[from+len(start):], end)
	require.NotEqual(t, -1, to, "missing template boundary %s", end)
	return source[from : from+len(start)+to]
}

// TestPickBoardPrimaryIdentitiesWrapInsteadOfTruncating pins wrap-not-truncate
// on the pick board and labeled DK/FD split lines on phone rows.
func TestPickBoardPrimaryIdentitiesWrapInsteadOfTruncating(t *testing.T) {
	t.Parallel()

	rawPartials, err := fs.ReadFile(assets.Templates, "templates/partials.html")
	require.NoError(t, err)
	partials := string(rawPartials)

	lineGroup := templateSourceSection(t, partials, `{{define "pick-line-group"}}`, `{{define "pick-ou-cell-body"}}`)
	assert.Contains(t, lineGroup, "ui-identity-wrap")
	assert.Contains(t, lineGroup, `{{template "split-line-other-book" $splitLine}}`)
	assert.NotContains(t, lineGroup, "truncate", "primary pick-board identities must wrap, not clip")

	detail := templateSourceSection(t, partials, `{{define "pick-detail"}}`, `{{define "pick-line-group"}}`)
	assert.NotContains(t, detail, `class="min-w-0 truncate text-xs font-semibold sm:text-sm"`,
		"player card identities in pick detail must wrap instead of truncating")
	assert.Equal(t, 2, strings.Count(detail, `class="ui-identity-wrap min-w-0 text-xs font-semibold sm:text-sm"`),
		"player card identities use the wrapped identity primitive")

	rawMedia, err := fs.ReadFile(assets.Templates, "templates/media.html")
	require.NoError(t, err)
	media := string(rawMedia)
	inlineStart := strings.Index(media, `{{- define "split-line-other-book" -}}`)
	require.NotEqual(t, -1, inlineStart, "missing split-line-other-book partial")
	inline := media[inlineStart:]
	assert.Contains(t, inline, "data-split-line")
	assert.Contains(t, inline, "data-split-line-book")
	assert.Contains(t, inline, "{{.Code}}")
	assert.Contains(t, inline, "with .Alternate", "the note names only the book the row does not price")
	assert.Contains(t, inline, `{{- template "book-logo-sm" .Book -}}`, "the note marks the other book with its logo")
	assert.Contains(t, inline, `class="sr-only"`, "the note still names the book for assistive tech")
}

// TestStaticCSSDefinesPhonePickRowGeometry pins the compact phone row grid and
// two-line pick cell geometry that keeps rows within their height budget.
func TestStaticCSSDefinesPhonePickRowGeometry(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, "grid-template-columns:minmax(0,1fr) 6rem 6rem")
	assert.Contains(t, style, "grid-template-columns:minmax(0,1fr) 6rem;")
	assert.Contains(t, style, "grid-template-columns:minmax(0,1fr) 6.5rem 6.5rem")
	assert.Contains(t, style, "padding-inline:.125rem")

	cellStart := strings.Index(style, ".ui-ticket-cell,.ui-market-btn{")
	require.NotEqual(t, -1, cellStart)
	cellEnd := strings.Index(style[cellStart:], "}")
	require.NotEqual(t, -1, cellEnd)
	cellRule := style[cellStart : cellStart+cellEnd]
	assert.Contains(t, cellRule, "min-height:2.75rem", "pick cells keep the 44px touch floor")
	assert.Contains(t, cellRule, "padding:.25rem", "pick cells tighten their padding for two-line rows")
}

// TestTemplatesUseSharedStatusBadgesAndButtons keeps Draft/status badges and
// primary, secondary, and destructive controls on the shared component classes.
func TestTemplatesUseSharedStatusBadgesAndButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		file    string
		wants   []string
		notWant []string
	}{
		{
			file: "pick.html",
			wants: []string{
				`class="ui-btn ui-btn--secondary ui-btn--sm hidden shrink-0"`,
			},
			notWant: []string{
				`inline-flex shrink-0 items-center rounded-full border border-line-strong`,
				`hidden shrink-0 rounded-full border border-accent`,
			},
		},
		{
			file: "week.html",
			wants: []string{
				`class="ui-badge uppercase tracking-wide"`,
				`class="ui-badge shrink-0"`,
				`class="ui-badge ui-badge--pill shrink-0 {{.Live.BadgeClass}}"`,
				`class="ui-btn ui-btn--secondary shrink-0"`,
				`class="ui-btn ui-btn--danger ui-btn--sm shrink-0"`,
				`class="ui-btn ui-btn--primary ui-btn--sm"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
			},
			notWant: []string{
				`rounded-lg bg-accent`,
				`shrink-0 text-xs font-medium text-surface-ink-muted hover:text-danger-ink`,
				`rounded-md border border-line bg-surface-2 px-2 py-0.5 text-xs`,
			},
		},
		{
			file: "groups.html",
			wants: []string{
				`class="ui-badge ui-badge--pill shrink-0 border-accent bg-accent text-accent-ink"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm"`,
				`class="ui-btn ui-btn--danger ui-btn--sm"`,
				`class="ui-btn ui-btn--primary shrink-0"`,
			},
			notWant: []string{
				`shrink-0 rounded-lg bg-accent`,
				`rounded-md border border-danger bg-danger-soft`,
			},
		},
		{
			file: "bankroll.html",
			wants: []string{
				`class="ui-badge shrink-0"`,
				`class="ui-chip ui-chip--compact px-2.5 font-mono tabular-nums"`,
				`class="ui-btn ui-btn--primary w-full"`,
				`class="ui-btn ui-btn--secondary w-full"`,
				`class="ui-btn ui-btn--danger ui-btn--sm w-full"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm w-full"`,
			},
			notWant: []string{
				`w-full rounded-lg bg-accent`,
				`w-full rounded-lg border border-danger px-2`,
				`rounded-full border border-line-strong bg-surface-2 px-2.5 py-0.5 font-mono`,
			},
		},
		{
			file: "profile.html",
			wants: []string{
				`class="ui-badge ui-badge--pill shrink-0"`,
				`class="ui-btn ui-btn--primary w-full"`,
				`class="ui-btn ui-btn--secondary disabled:opacity-60"`,
				`class="ui-btn ui-btn--secondary w-full"`,
			},
			notWant: []string{
				`w-full rounded-lg bg-accent`,
				`rounded-lg bg-accent px-3 py-2`,
			},
		},
		{
			file: "pickem.html",
			wants: []string{
				`class="ui-chip ui-chip--compact shrink-0{{if .Current}} is-active{{end}}"`,
				`class="ui-badge uppercase tracking-wide"`,
				`class="ui-badge uppercase tracking-wide {{.ResultClass}}"`,
				`class="ui-btn ui-btn--primary ui-btn--sm"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
			},
			notWant: []string{
				`rounded-lg bg-accent`,
				`rounded-full border px-3 py-1 text-xs`,
			},
		},
		{
			file: "layout.html",
			wants: []string{
				`class="ui-badge ui-badge--pill shrink-0 border-accent bg-accent text-accent-ink"`,
				`class="ui-btn ui-btn--ghost ui-btn--sm w-full justify-between text-left"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm mt-3 w-full"`,
				`class="ui-btn ui-btn--primary ui-btn--sm disabled:opacity-60"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm disabled:opacity-60"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm"`,
			},
			notWant: []string{
				`rounded-lg bg-accent`,
				`rounded-lg border border-line-strong px-3 py-2`,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			t.Parallel()

			raw, err := fs.ReadFile(assets.Templates, "templates/"+test.file)
			require.NoError(t, err)
			source := string(raw)

			for _, want := range test.wants {
				assert.Contains(t, source, want)
			}
			for _, notWant := range test.notWant {
				assert.NotContains(t, source, notWant)
			}
		})
	}
}

func TestTemplatesDoNotPaintUnmarkedAccentActions(t *testing.T) {
	t.Parallel()

	entries, err := fs.ReadDir(assets.Templates, "templates")
	require.NoError(t, err)

	tagRe := regexp.MustCompile(`(?s)<(button|a|summary|[a-z0-9-]+)\b([^>]*)>`)
	classRe := regexp.MustCompile(`class="([^"]*)"`)
	tmplActionRe := regexp.MustCompile(`\{\{[^}]*\}\}`)
	roleButtonRe := regexp.MustCompile(`\brole="button"`)

	selectionMarkers := []string{
		"aria-current",
		"aria-pressed",
		"aria-checked",
		"peer-checked:",
		"has-[:checked]:",
		"is-active",
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			continue
		}
		name := entry.Name()
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			raw, err := fs.ReadFile(assets.Templates, "templates/"+name)
			require.NoError(t, err)
			source := string(raw)

			matches := tagRe.FindAllStringSubmatch(source, -1)
			for _, match := range matches {
				tagName := strings.ToLower(match[1])
				attrs := match[2]
				isAction := tagName == "button" || tagName == "a" || tagName == "summary" ||
					roleButtonRe.MatchString(attrs)
				if !isAction {
					continue
				}

				classMatch := classRe.FindStringSubmatch(attrs)
				if classMatch == nil {
					continue
				}
				cleanedClass := tmplActionRe.ReplaceAllString(classMatch[1], " ")
				tokens := strings.Fields(cleanedClass)

				hasBgAccent := false
				hasPrimaryTier := false
				for _, tok := range tokens {
					if tok == "bg-accent" {
						hasBgAccent = true
					}
					if tok == "ui-btn--primary" {
						hasPrimaryTier = true
					}
				}
				if !hasBgAccent || hasPrimaryTier {
					continue
				}

				hasSelectionMarker := false
				for _, marker := range selectionMarkers {
					if strings.Contains(attrs, marker) {
						hasSelectionMarker = true
						break
					}
				}
				if !hasSelectionMarker {
					assert.Failf(
						t,
						"unmarked accent action",
						"%s: <%s> paints bg-accent without ui-btn--primary or a selection marker: %s",
						name,
						tagName,
						strings.TrimSpace(match[0]),
					)
				}
			}
		})
	}
}

func TestSharedControlsCSSUsesTokensForTiers(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../web/tailwind/components/shared-controls.css")
	require.NoError(t, err)
	css := string(raw)

	for _, want := range []string{
		"primary",
		"secondary",
		"quiet",
		"danger",
		"var(--accent)",
		"var(--accent-ink)",
		"var(--surface)",
		"var(--surface-ink)",
		"var(--line-strong)",
	} {
		assert.Contains(t, css, want)
	}
	assert.NotRegexp(t, `#[0-9a-fA-F]{3,8}\b`, css)
}

// TestStaticCSSDefinesTypeScaleRoles pins the three named type roles in the
// compiled stylesheet: declarations, minimum 12px size, no color property,
// template usage, and component layer order ahead of semantic color rules.
func TestStaticCSSDefinesTypeScaleRoles(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	roles := []struct {
		selector string
		wants    []string
	}{
		{
			selector: ".ui-page-title",
			wants: []string{
				"font-family:var(--font-head)",
				"font-size:1.125rem",
				"font-weight:600",
				"line-height:1.25",
			},
		},
		{
			selector: ".ui-section-label",
			wants: []string{
				"font-family:var(--font-code)",
				"font-size:.75rem",
				"font-weight:700",
				"line-height:1rem",
				"letter-spacing:.025em",
				"text-transform:uppercase",
			},
		},
		{
			selector: ".ui-card-title",
			wants: []string{
				"font-size:.875rem",
				"font-weight:600",
				"line-height:1.25rem",
			},
		},
	}

	roleIdx := make(map[string]int, len(roles))
	for _, role := range roles {
		pattern := regexp.MustCompile(regexp.QuoteMeta(role.selector) + `\{([^}]*)\}`)
		match := pattern.FindStringSubmatchIndex(style)
		require.NotNil(t, match, "missing compiled rule for %s", role.selector)
		roleIdx[role.selector] = match[0]
		body := style[match[2]:match[3]]
		for _, want := range role.wants {
			assert.Contains(t, body, want, "%s missing %s", role.selector, want)
		}
		assert.NotRegexp(t, `(?:^|;)\s*color\s*:`, body, "%s must not set color", role.selector)
	}

	// Ensure every role font-size in the compiled stylesheet is at least 0.75rem (12px).
	sizeRe := regexp.MustCompile(`font-size\s*:\s*([0-9]*\.?[0-9]+)rem`)
	for _, role := range roles {
		pattern := regexp.MustCompile(regexp.QuoteMeta(role.selector) + `\{([^}]*)\}`)
		match := pattern.FindStringSubmatch(style)
		require.Len(t, match, 2)
		sizeMatch := sizeRe.FindStringSubmatch(match[1])
		require.Len(t, sizeMatch, 2, "%s missing rem font-size", role.selector)
		size := parseRem(t, sizeMatch[1])
		assert.GreaterOrEqual(t, size, 0.75, "%s font-size %.3frem below 0.75rem floor", role.selector, size)
	}

	// Desktop bump for page title.
	assert.Contains(t, style, ".ui-page-title{font-size:1.25rem}")

	// Roles sit in @layer components ahead of semantic color rules.
	componentsIdx := strings.Index(style, "@layer components{")
	utilitiesIdx := strings.Index(style, "@layer utilities{")
	semanticIdx := strings.Index(style, ".chance-1{")
	require.NotEqual(t, -1, componentsIdx)
	require.NotEqual(t, -1, utilitiesIdx)
	require.NotEqual(t, -1, semanticIdx)
	for sel, idx := range roleIdx {
		assert.Greater(t, idx, componentsIdx, "%s must be inside @layer components", sel)
		assert.Less(t, idx, semanticIdx, "%s must stay ahead of semantic color rules", sel)
		assert.Less(t, idx, utilitiesIdx, "%s must stay ahead of @layer utilities", sel)
	}

	// Every role is used in at least one template.
	entries, err := fs.ReadDir(assets.Templates, "templates")
	require.NoError(t, err)
	var allTemplates strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			continue
		}
		raw, err := fs.ReadFile(assets.Templates, "templates/"+entry.Name())
		require.NoError(t, err)
		allTemplates.Write(raw)
		allTemplates.WriteByte('\n')
	}
	tplSource := allTemplates.String()
	for _, class := range []string{"ui-page-title", "ui-section-label", "ui-card-title"} {
		assert.Contains(t, tplSource, class, "template layer must use %s", class)
	}
}

func parseRem(t *testing.T, s string) float64 {
	t.Helper()
	var val float64
	if strings.HasPrefix(s, ".") {
		s = "0" + s
	}
	n := 0
	for i := range len(s) {
		if s[i] == '.' {
			break
		}
		n = n*10 + int(s[i]-'0')
	}
	val = float64(n)
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		frac := 0.0
		div := 10.0
		for i := dot + 1; i < len(s); i++ {
			frac += float64(s[i]-'0') / div
			div *= 10
		}
		val += frac
	}
	return val
}

// TestTemplatesHeadingsUseTypeScaleRoles ensures every <h1>–<h4> opening tag
// carries exactly one type-scale role unless it is sr-only, and that every
// ui-section-label class list declares an explicit text-* color utility.
func TestTemplatesHeadingsUseTypeScaleRoles(t *testing.T) {
	t.Parallel()

	entries, err := fs.ReadDir(assets.Templates, "templates")
	require.NoError(t, err)

	headingRe := regexp.MustCompile(`(?s)<h[1-4]\b([^>]*)>`)
	classRe := regexp.MustCompile(`class="([^"]*)"`)
	roles := []string{"ui-page-title", "ui-section-label", "ui-card-title"}
	nonColorText := map[string]bool{
		"text-2xs": true, "text-xs": true, "text-sm": true, "text-base": true,
		"text-lg": true, "text-xl": true, "text-2xl": true, "text-3xl": true,
		"text-left": true, "text-center": true, "text-right": true, "text-justify": true,
		"text-wrap": true, "text-nowrap": true, "text-balance": true, "text-pretty": true,
		"text-ellipsis": true, "text-clip": true,
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".html") {
			continue
		}
		name := entry.Name()
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			raw, err := fs.ReadFile(assets.Templates, "templates/"+name)
			require.NoError(t, err)
			source := string(raw)

			for _, match := range headingRe.FindAllStringSubmatch(source, -1) {
				attrs := match[1]
				classMatch := classRe.FindStringSubmatch(attrs)
				if classMatch == nil {
					assert.Failf(t, "heading missing class", "%s: %s", name, strings.TrimSpace(match[0]))
					continue
				}
				tokens := strings.Fields(classMatch[1])
				isSrOnly := false
				roleCount := 0
				for _, tok := range tokens {
					if tok == "sr-only" {
						isSrOnly = true
					}
					for _, role := range roles {
						if tok == role {
							roleCount++
						}
					}
				}
				if isSrOnly {
					assert.Equal(
						t,
						0,
						roleCount,
						"%s: sr-only heading should not carry a visual role: %s",
						name,
						match[0],
					)
					continue
				}
				assert.Equal(
					t,
					1,
					roleCount,
					"%s: heading must carry exactly one type role: %s",
					name,
					strings.TrimSpace(match[0]),
				)
			}

			for _, cm := range classRe.FindAllStringSubmatch(source, -1) {
				tokens := strings.Fields(cm[1])
				hasSectionLabel := false
				hasTextColor := false
				for _, tok := range tokens {
					if tok == "ui-section-label" {
						hasSectionLabel = true
					}
					if strings.HasPrefix(tok, "text-") && !nonColorText[tok] {
						hasTextColor = true
					}
				}
				if hasSectionLabel {
					assert.True(
						t,
						hasTextColor,
						"%s: ui-section-label requires an explicit text-* color utility: class=%q",
						name,
						cm[1],
					)
				}
			}
		})
	}
}
