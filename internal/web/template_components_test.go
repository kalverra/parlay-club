package web_test

import (
	"io/fs"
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
		".ui-strip:has(.ui-chip--compact){",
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
				`class="ui-badge shrink-0 uppercase tracking-wide"`,
				`class="ui-badge ui-badge--pill shrink-0 border-positive bg-positive-soft tracking-wide text-positive-ink"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm hidden shrink-0"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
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
				`class="ui-btn ui-btn--primary shrink-0"`,
				`class="ui-btn ui-btn--secondary shrink-0"`,
				`class="ui-btn ui-btn--danger ui-btn--sm shrink-0"`,
				`class="ui-btn ui-btn--primary ui-btn--sm"`,
				`class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"`,
				`class="ui-btn ui-btn--danger ui-btn--sm"`,
			},
			notWant: []string{
				`rounded-lg bg-accent`,
				`shrink-0 text-xs font-medium text-ink-muted hover:text-danger-ink`,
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
				`class="ui-btn ui-btn--primary ui-btn--sm w-full"`,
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
				`class="ui-btn ui-btn--primary disabled:opacity-60"`,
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
