package web_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
)

// Page-canvas chrome sits directly on bg-page, so it must use the page ink
// tokens rather than the surface ink tokens.
func TestPageCanvasViewsUsePageInkTokens(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	t.Run("pickem header and card wrapper", func(t *testing.T) {
		t.Parallel()
		raw, err := renderer.Render("pickem", webui.PickEmPage{
			Title:     "Pick-Em",
			HasGroup:  true,
			HasWeek:   true,
			GroupName: "Sunday Club",
			ToSlip: webui.PickEmToSlipView{
				WeekID: 1,
				Picks: []webui.PickEmToSlipOption{{
					GameID: "g1", AwayTeam: "MIA", HomeTeam: "BUF", PickedTeam: "BUF",
				}},
			},
		})
		require.NoError(t, err)
		body := string(raw)
		assert.Contains(t, body, `class="mt-0.5 text-sm text-page-muted"`)
		assert.Contains(t, body, `class="text-xs font-medium text-page-muted">Sunday Club</span>`)
		assert.Contains(t, body, `class="ui-card flex items-center justify-between gap-3 px-3 py-2.5"`)
	})

	t.Run("recap share card", func(t *testing.T) {
		t.Parallel()
		raw, err := renderer.Render("recap", webui.RecapPage{
			Title:     "Weekly Club Recap",
			HasGroup:  true,
			HasRecap:  true,
			GroupName: "Sunday Club",
			WeekLabel: "Week 9",
		})
		require.NoError(t, err)
		body := string(raw)
		assert.Contains(t, body, `id="recap-share-card" class="space-y-4 rounded-xl bg-page p-3 text-page-ink"`)
		assert.Contains(t, body, `class="font-display text-sm font-semibold text-page-ink"`)
		assert.Contains(t, body, `class="text-2xs font-medium text-page-muted">Sunday Parlay Club</p>`)
		assert.Contains(t, body, `class="hidden text-xs text-page-muted" data-share-feedback`)
	})

	t.Run("live panel", func(t *testing.T) {
		t.Parallel()
		raw, err := renderer.RenderPartial("live-panel", webui.LivePage{
			Title:   "Live",
			AnyLive: true,
			LiveSlips: []webui.LiveSlipCard{{
				ID:        1,
				Name:      "Sunday Co-Op",
				GroupName: "Sunday Club",
				Mode: webui.ModePresentation{
					Key:       "coop",
					Code:      "CO-OP",
					Label:     "Co-Op",
					AriaLabel: "Co-Op mode",
				},
			}},
			Upcoming: []webui.UpcomingSlipCard{{
				ID:        1,
				Name:      "Sunday Co-Op",
				GroupName: "Sunday Club",
				WeekLabel: "Week 9",
				Mode: webui.ModePresentation{
					Key:       "coop",
					Code:      "CO-OP",
					Label:     "Co-Op",
					AriaLabel: "Co-Op mode",
				},
			}},
		})
		require.NoError(t, err)
		body := string(raw)
		assert.Contains(t, body, `class="font-display text-xl font-bold text-page-ink sm:text-2xl">Live</h1>`)
		assert.Contains(t, body, `class="text-xs font-medium text-page-muted">1 live slip</span>`)
		assert.Contains(
			t,
			body,
			`class="mt-0.5 text-xs text-page-muted">Every active slip across your groups in one place.</p>`,
		)
		assert.Contains(t, body, `class="text-xs font-semibold uppercase tracking-wide text-page-muted">Upcoming</h2>`)
	})

	t.Run("research bet section headings", func(t *testing.T) {
		t.Parallel()
		raw, err := renderer.Render("research-bet", webui.BetResearchPage{
			Title: "Research",
			View: webui.BetResearchView{
				Selection: "BUF ML",
				Matchup:   "MIA @ BUF",
				Player:    &webui.PlayerResearchView{},
				Related:   []webui.ResearchCardView{{Selection: "KC ML"}},
			},
		})
		require.NoError(t, err)
		body := string(raw)
		assert.Contains(
			t,
			body,
			`class="px-1 text-xs font-semibold uppercase tracking-wide text-page-muted">Player research</h2>`,
		)
		assert.Contains(
			t,
			body,
			`class="px-1 text-xs font-semibold uppercase tracking-wide text-page-muted">More in this game</h2>`,
		)
	})
}

func TestPickSurfacesAdHocCardsUseUICard(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	empty, err := renderer.RenderPartial("pick-detail-empty", nil)
	require.NoError(t, err)
	assert.Contains(t, string(empty), `class="ui-card min-w-0 border-dashed p-4 text-sm text-ink-muted"`)

	boost, err := renderer.RenderPartial("pick-boost-bar", webui.PickBoostBarView{
		Show:    true,
		SlipID:  1,
		Summary: "Boost Goal",
	})
	require.NoError(t, err)
	boostBody := string(boost)
	assert.Contains(t, boostBody, `class="ui-card mt-2 space-y-3 p-3"`)
	assert.NotContains(t, boostBody, `class="ui-card mt-2 space-y-3 p-3 shadow-sm"`)
}
