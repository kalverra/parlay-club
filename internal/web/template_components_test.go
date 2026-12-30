package web_test

import (
	"io/fs"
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
			contains: []string{`class="flex flex-wrap items-center justify-between gap-3"`},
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
				`class="ui-chip px-2.5 font-mono tabular-nums"`,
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
				`class="ui-chip shrink-0{{if .Current}} is-active{{end}}"`,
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
