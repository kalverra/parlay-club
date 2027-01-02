package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	assets "github.com/kalverra/parlay-club/web"
)

func renderLegOutcomeMark(t *testing.T, data map[string]any) string {
	t.Helper()
	tmpl, err := parseFiles(assets.Templates, partialFileSet(partialsSharedFile)...)
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, tmpl.ExecuteTemplate(&out, "leg-outcome-mark", data))
	return strings.TrimSpace(out.String())
}

func TestSettledLegOutcomeMark(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		data     map[string]any
		wantAll  []string
		wantNone []string
		wantEq   string
		hasEq    bool
	}{
		{
			name:   "empty result renders nothing",
			data:   map[string]any{"Result": "", "GradedBy": "Auto"},
			hasEq:  true,
			wantEq: "",
		},
		{
			name:   "pending result renders nothing",
			data:   map[string]any{"Result": "PENDING", "GradedBy": ""},
			hasEq:  true,
			wantEq: "",
		},
		{
			name: "won auto omits visible grader label",
			data: map[string]any{"Result": "WON", "GradedBy": "Auto"},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--won"`,
				`data-leg-outcome="WON"`,
				`title="Won (Auto)"`,
				`class="ui-leg-outcome-icon"`,
				`<svg`,
				`<span class="sr-only">Won · Auto</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
				`&middot; Auto`,
				`ui-leg-outcome-tag`,
			},
		},
		{
			name: "won manual shows visible grader label",
			data: map[string]any{"Result": "WON", "GradedBy": "Adam"},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--won"`,
				`data-leg-outcome="WON"`,
				`title="Won (Adam)"`,
				`<span class="sr-only">Won · Adam</span>`,
				`ui-leg-outcome-by`,
				`&middot; Adam`,
			},
			wantNone: []string{`ui-leg-outcome-tag`},
		},
		{
			name: "won manual compact hides visible grader label",
			data: map[string]any{"Result": "WON", "GradedBy": "Adam", "Compact": true},
			wantAll: []string{
				`data-leg-outcome="WON"`,
				`title="Won (Adam)"`,
				`<span class="sr-only">Won · Adam</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
				`&middot; Adam`,
			},
		},
		{
			name: "won without GradedBy key renders safely",
			data: map[string]any{"Result": "WON"},
			wantAll: []string{
				`data-leg-outcome="WON"`,
				`title="Won"`,
				`<span class="sr-only">Won</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
			},
		},
		{
			name: "lost auto omits visible grader label",
			data: map[string]any{"Result": "LOST", "GradedBy": "Auto"},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--lost"`,
				`data-leg-outcome="LOST"`,
				`title="Lost (Auto)"`,
				`<span class="sr-only">Lost · Auto</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
				`&middot; Auto`,
				`ui-leg-outcome-tag`,
			},
		},
		{
			name: "lost manual shows visible grader label",
			data: map[string]any{"Result": "LOST", "GradedBy": "Sam", "Compact": false},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--lost"`,
				`data-leg-outcome="LOST"`,
				`title="Lost (Sam)"`,
				`<span class="sr-only">Lost · Sam</span>`,
				`ui-leg-outcome-by`,
				`&middot; Sam`,
			},
		},
		{
			name: "push shows tag and hides auto grader visibly",
			data: map[string]any{"Result": "PUSH", "GradedBy": "Auto"},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--push"`,
				`data-leg-outcome="PUSH"`,
				`<span class="ui-leg-outcome-tag text-warning-ink">Push</span>`,
				`<span class="sr-only"> · Auto</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
				`&middot; Auto`,
			},
		},
		{
			name: "void shows tag and manual grader when not compact",
			data: map[string]any{"Result": "VOID", "GradedBy": "Adam"},
			wantAll: []string{
				`class="ui-leg-outcome ui-leg-outcome--void"`,
				`data-leg-outcome="VOID"`,
				`<span class="ui-leg-outcome-tag text-surface-ink-muted">Void</span>`,
				`ui-leg-outcome-by`,
				`&middot; Adam`,
			},
		},
		{
			name: "void compact hides manual grader visibly",
			data: map[string]any{"Result": "VOID", "GradedBy": "Adam", "Compact": true},
			wantAll: []string{
				`data-leg-outcome="VOID"`,
				`<span class="ui-leg-outcome-tag text-surface-ink-muted">Void</span>`,
				`<span class="sr-only"> · Adam</span>`,
			},
			wantNone: []string{
				`ui-leg-outcome-by`,
				`&middot; Adam`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := renderLegOutcomeMark(t, tc.data)
			if tc.hasEq {
				assert.Equal(t, tc.wantEq, out)
				return
			}
			for _, want := range tc.wantAll {
				assert.Contains(t, out, want)
			}
			for _, forbid := range tc.wantNone {
				assert.NotContains(t, out, forbid)
			}
		})
	}
}

func TestHighlightsViewHideLegCountBar(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	tests := []struct {
		name           string
		remainingSlots int
		wantHidden     bool
	}{
		{name: "single remaining slot hides bar", remainingSlots: 1, wantHidden: true},
		{name: "two remaining slots shows bar", remainingSlots: 2, wantHidden: false},
		{name: "zero remaining slots (empty fallback) shows bar", remainingSlots: 0, wantHidden: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			set := board.HighlightSet{
				Legs: []board.LegHighlight{
					{
						Row: board.Row{
							GameID: "g1",
							Market: "ML",
							Team:   "BUF",
							Side:   "TEAM",
							Odds:   -110,
							Text:   "BUF ML",
						},
					},
				},
			}
			view := highlightsView(
				set,
				tc.remainingSlots,
				"draftkings",
				7,
				"/slips/7",
				true,
				board.RiskBalanced,
				0,
				"",
				board.BoostGoal{},
				nil,
			)
			assert.Equal(t, tc.wantHidden, view.HideLegCountBar)
			out, err := renderer.RenderPartial("highlights-strip", view)
			require.NoError(t, err)
			if tc.wantHidden {
				assert.NotContains(t, string(out), `data-legs-toggle`)
			} else {
				assert.Contains(t, string(out), `data-legs-toggle`)
			}
		})
	}
}
