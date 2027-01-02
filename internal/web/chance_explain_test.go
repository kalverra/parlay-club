package web

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

func TestChanceExplainKindTable(t *testing.T) {
	t.Parallel()

	want := map[string]chanceExplainKindDef{
		"leg":              {Slug: "hit-chance", Context: "leg", LinkHref: "/docs/market-eval"},
		"leg-implied":      {Slug: "hit-chance", Context: "leg-implied", LinkHref: "/docs/market-eval"},
		"live":             {Slug: "hit-chance", Context: "live", LinkHref: "/docs#sys-live"},
		"combined":         {Slug: "combined-chance", Context: "combined", LinkHref: "/docs/market-eval"},
		"combined-implied": {Slug: "combined-chance", Context: "combined-implied", LinkHref: "/docs/market-eval"},
		"historical":       {Slug: "hit-chance", LinkHref: "/docs/market-eval"},
	}
	assert.Len(t, chanceExplainKinds, len(want))
	for kind, expected := range want {
		got, ok := chanceExplainKinds[kind]
		require.Truef(t, ok, "missing chance explain kind %q", kind)
		assert.Equal(t, expected, got, "kind %q", kind)
		if kind == "live" {
			assert.Equal(t, "/docs#sys-live", got.LinkHref, "a live badge gets the live docs, not calibration")
		} else {
			assert.Equal(t, "/docs/market-eval", got.LinkHref, "kind %q", kind)
		}
	}
}

func TestChanceExplainTriggerRendersForEveryKindAndFallsBackPlain(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	for kind, def := range chanceExplainKinds {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			view := ChanceExplainView{
				Kind:       kind,
				Text:       "52% implied",
				Class:      "ui-badge ui-badge--pill chance-2",
				Title:      "Chance to hit 52% implied",
				From:       "/slips/7",
				ChancePill: 2,
				LegReview:  true,
			}
			raw, err := renderer.RenderPartial("chance-explain", view)
			require.NoError(t, err)
			body := string(raw)

			assert.Contains(t, body, `data-chance-explain`)
			assert.Contains(t, body, `data-term-drill="`+def.Slug+`"`)
			if def.Context != "" {
				assert.Contains(t, body, `data-term-drill-context="`+def.Context+`"`)
			} else {
				assert.NotContains(t, body, `data-term-drill-context`)
			}
			assert.Contains(t, body, `data-term-drill-link="See how accurate these chances are"`)
			assert.Contains(t, body, `data-term-drill-href="`+def.LinkHref+`"`)
			assert.Contains(t, body, `href="/docs/glossary?from=%2Fslips%2F7#term-`+def.Slug+`"`)
			assert.Contains(t, body, `class="ui-badge ui-badge--pill chance-2"`)
			assert.Contains(t, body, `title="Chance to hit 52% implied"`)
			assert.Contains(t, body, `data-chance-pill="2"`)
			assert.Contains(t, body, `data-leg-review`)
			assert.Contains(t, body, `>52% implied</a>`)
		})
	}

	t.Run("unknown kind stays a plain span", func(t *testing.T) {
		t.Parallel()

		raw, err := renderer.RenderPartial("chance-explain", ChanceExplainView{
			Kind:       "no-such-kind",
			Text:       "52%",
			Class:      "ui-badge ui-badge--pill chance-2",
			ChancePill: 2,
		})
		require.NoError(t, err)
		body := strings.TrimSpace(string(raw))
		assert.Equal(t, `<span class="ui-badge ui-badge--pill chance-2" data-chance-pill="2">52%</span>`, body)
		assert.NotContains(t, body, "data-chance-explain")
	})

	t.Run("empty chance stays a plain span", func(t *testing.T) {
		t.Parallel()

		raw, err := renderer.RenderPartial("chance-explain", ChanceExplainView{
			Kind:  "leg",
			Text:  "",
			Class: "ui-badge ui-badge--pill chance-2",
		})
		require.NoError(t, err)
		body := strings.TrimSpace(string(raw))
		assert.Equal(t, `<span class="ui-badge ui-badge--pill chance-2"></span>`, body)
		assert.NotContains(t, body, "data-chance-explain")
	})
}

func TestPriceChanceWrapsOnlyTheChanceSpanWhenMarkedFree(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	view := PriceChanceView{
		Price:       "-110",
		Chance:      "52%",
		AriaLabel:   "52% chance at -110",
		LiveKey:     "pick:game:price",
		ChanceClass: "chance-2",
	}
	plain, err := renderer.RenderPartial("price-chance", view)
	require.NoError(t, err)
	plainBody := string(plain)
	assert.NotContains(t, plainBody, "data-chance-explain")
	assert.Contains(t, plainBody, `data-price-chance`)
	assert.Contains(t, plainBody, `aria-label="52% chance at -110"`)
	assert.Contains(t, plainBody, `data-live-key="pick:game:price"`)
	assert.Contains(t, plainBody, `<span class="tabular-nums chance-2">52%</span>`)

	free := view.withChanceExplain("leg", "/slips/7")
	wrapped, err := renderer.RenderPartial("price-chance", free)
	require.NoError(t, err)
	wrappedBody := string(wrapped)
	assert.Contains(t, wrappedBody, `data-chance-explain`)
	assert.Contains(t, wrappedBody, `data-term-drill="hit-chance"`)
	assert.Contains(t, wrappedBody, `data-term-drill-context="leg"`)
	assert.Contains(t, wrappedBody, `data-term-drill-href="/docs/market-eval"`)
	assert.Contains(t, wrappedBody, `href="/docs/glossary?from=%2Fslips%2F7#term-hit-chance"`)
	assert.Contains(t, wrappedBody, `<a data-chance-explain`)
	assert.Contains(t, wrappedBody, `<span class="tabular-nums chance-2">52%</span></a>`)
	assert.Contains(t, wrappedBody, `aria-label="52% chance at -110"`)
	assert.Contains(t, wrappedBody, `data-live-key="pick:game:price"`)

	implied := view
	implied.Implied = true
	implied.ExplainKind = "leg"
	implied.ExplainFrom = "/slips/7"
	assert.Equal(t, "leg-implied", implied.ExplainView().Kind)
	assert.Equal(t, "52% implied", implied.ExplainView().Text)

	combined := view
	combined.Implied = true
	combined.ExplainKind = "combined"
	assert.Equal(t, "combined-implied", combined.ExplainView().Kind)

	preGame := view
	preGame.Qualifier = "pre-game"
	preGame.ExplainKind = "leg"
	assert.Equal(t, "historical", preGame.ExplainView().Kind)
}

func TestHitChancePillExplainCarriesPillChromeAndKind(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	review := LegReviewView{
		From: "/slips/7/pick?game=g1",
		Hit: HitChanceView{
			Has:     true,
			Percent: "52%",
			Band:    2,
		},
	}
	raw, err := renderer.RenderPartial("hit-chance-pill-explain", review)
	require.NoError(t, err)
	body := string(raw)
	assert.Contains(t, body, `class="ui-badge ui-badge--pill chance-2"`)
	assert.Contains(t, body, `data-chance-explain`)
	assert.Contains(t, body, `data-term-drill="hit-chance"`)
	assert.Contains(t, body, `data-term-drill-context="leg"`)
	assert.Contains(t, body, `data-term-drill-href="/docs/market-eval"`)
	assert.Contains(t, body, `href="/docs/glossary?from=%2Fslips%2F7%2Fpick%3Fgame%3Dg1#term-hit-chance"`)
	assert.Contains(t, body, `title="Chance to hit 52%"`)
	assert.Contains(t, body, `data-chance-pill="2"`)
	assert.Contains(t, body, `data-leg-review`)
	assert.Contains(t, body, `>52%</a>`)

	review.Hit.Implied = true
	implied, err := renderer.RenderPartial("hit-chance-pill-explain", review)
	require.NoError(t, err)
	assert.Contains(t, string(implied), `data-term-drill-context="leg-implied"`)
	assert.Contains(t, string(implied), `>52% implied</a>`)
}

func TestHitChanceReceiptAddsLeadAndCalibrationLinks(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	review := LegReviewView{
		From: "/slips/7",
		Hit: HitChanceView{
			Has:             true,
			Percent:         "52%",
			Band:            2,
			Summary:         "The fair odds and vig set the chance.",
			SourceLabel:     "Fair odds from two books",
			PayoutShareText: "This leg supplies 35% of the ticket's payout.",
			PayoutMultText:  "This leg pays 2.0x.",
		},
	}
	raw, err := renderer.RenderPartial("leg-review-pills", review)
	require.NoError(t, err)
	body := string(raw)

	assert.Contains(t, body, `data-chance-receipt`)
	assert.NotContains(t, body, `data-chance-explain`, "a receipt lead is a drill link, not a free badge trigger")
	assert.Contains(t, body, "Fair odds from two books")
	assert.Contains(t, body, `data-payout-share`)
	assert.Contains(t, body, "This leg supplies 35% of the ticket&#39;s payout.")
	assert.Contains(t, body, `data-payout-mult`)
	assert.Contains(t, body, "This leg pays 2.0x.")
	assert.Contains(t, body, `data-term-drill="hit-chance"`)
	assert.Contains(t, body, `data-term-drill-context="leg"`)
	assert.Contains(t, body, `data-term-drill-link="See how accurate these chances are"`)
	assert.Contains(t, body, `data-term-drill-href="/docs/market-eval"`)
	assert.Contains(t, body, `href="/docs/glossary?from=%2Fslips%2F7#term-hit-chance"`)
	assert.Contains(t, body, `>What hit chance means</a>`)
	assert.Contains(t, body, `href="/docs/market-eval?from=%2Fslips%2F7"`)
	assert.Contains(t, body, `>See how accurate these chances are</a>`)

	review.Hit.Implied = true
	impliedRaw, err := renderer.RenderPartial("leg-review-pills", review)
	require.NoError(t, err)
	impliedBody := string(impliedRaw)
	assert.Contains(t, impliedBody, `data-term-drill-context="leg-implied"`)
	assert.Contains(t, impliedBody, "52% implied")
	assert.Contains(t, impliedBody, `href="/docs/market-eval?from=%2Fslips%2F7"`)

	noFromRaw, err := renderer.RenderPartial("leg-review-pills", LegReviewView{
		Hit: HitChanceView{Has: true, Percent: "52%", Band: 2},
	})
	require.NoError(t, err)
	noFromBody := string(noFromRaw)
	assert.Contains(t, noFromBody, `data-chance-receipt`)
	assert.Contains(t, noFromBody, `href="/docs/glossary#term-hit-chance"`)
	assert.Contains(t, noFromBody, `href="/docs/market-eval"`)
	assert.Contains(t, noFromBody, `>See how accurate these chances are</a>`)
	assert.NotContains(t, noFromBody, "?from=")

	emptyRaw, err := renderer.RenderPartial("leg-review-pills", LegReviewView{
		Hit: HitChanceView{Has: true, Percent: "", Band: 2},
	})
	require.NoError(t, err)
	emptyBody := string(emptyRaw)
	assert.Contains(t, emptyBody, `data-chance-receipt`)
	assert.NotContains(t, emptyBody, `data-term-drill="hit-chance"`)
	assert.NotContains(t, emptyBody, "See how accurate these chances are")
}

func TestChanceExplainLinkHrefKeepsFragmentAfterReturnPath(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/docs/market-eval?from=%2Fslips%2F7", chanceExplainLinkHref("/docs/market-eval", "/slips/7"))
	assert.Equal(t, "/docs?from=%2Fslips%2F7#sys-live", chanceExplainLinkHref("/docs#sys-live", "/slips/7"))
	assert.Equal(t, "/docs/market-eval", chanceExplainLinkHref("/docs/market-eval", "https://evil.example/phish"))
	assert.Empty(t, chanceExplainLinkHref("", "/slips/7"))
}
