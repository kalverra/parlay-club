package web

import (
	"html"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

// TestGlossaryEntriesAreUniqueAndComplete keeps every #term-<slug> anchor
// addressable and every card readable.
func TestGlossaryEntriesAreUniqueAndComplete(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{}, len(glossaryEntries))
	for _, entry := range glossaryEntries {
		require.NotEmpty(t, entry.Slug, "%q has no slug", entry.Term)
		assert.NotContains(t, entry.Slug, " ", "%q slug must be anchor-safe", entry.Term)
		assert.Equal(t, strings.ToLower(entry.Slug), entry.Slug, "%q slug must be lowercase", entry.Term)

		_, duplicate := seen[entry.Slug]
		assert.False(t, duplicate, "duplicate glossary slug %q", entry.Slug)
		seen[entry.Slug] = struct{}{}

		assert.NotEmpty(t, entry.Term, "entry %q has no term", entry.Slug)
		assert.NotEmpty(t, entry.Category, "entry %q has no category", entry.Slug)
		assert.NotEmpty(t, entry.Summary, "entry %q has no summary", entry.Slug)
		assert.NotEmpty(t, entry.Example, "entry %q has no example", entry.Slug)
	}

	for _, slug := range []string{
		"implied-prob",
		"hit-chance",
		"combined-chance",
		"de-vig",
		"price-edge",
		"ev",
		"good-price",
		"promising-picks",
		"vig",
		"book-cut",
		"callout",
		"fair-odds",
		"xyds",
		"cpoe",
		"epa",
		"wopr",
		"target-share",
		"snap-share",
		"def-snap-share",
		"air-yards",
		"adot",
		"yac",
		"yac-over-expected",
		"explosive-plays",
		"separation",
		"time-to-throw",
		"tight-window-pct",
		"stacked-box",
		"ryoe",
		"expected-interceptions",
		"pace",
		"pass-rate",
		"pass-rush",
		"sgp-tax",
		"key-numbers",
		"line-drift",
		"chalk",
		"correlation",
		"push-void",
		"reference-odds",
		"slate-scope",
	} {
		assert.Contains(t, seen, slug, "the docs deep-link to #term-%s", slug)
	}
}

// TestChanceBadgeGlossaryEntries keeps the hit-chance and combined-chance cards
// complete with every context note their badges need.
func TestChanceBadgeGlossaryEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		slug string
		term string
		keys []string
	}{
		{slug: "hit-chance", term: "Hit chance", keys: []string{"leg", "leg-implied", "live"}},
		{
			slug: "combined-chance",
			term: "Combined chance",
			keys: []string{"combined", "combined-implied"},
		},
	}

	for _, test := range tests {
		t.Run(test.slug, func(t *testing.T) {
			t.Parallel()

			entry, ok := glossaryBySlug[test.slug]
			require.Truef(t, ok, "missing glossary entry %q", test.slug)
			assert.Equal(t, test.term, entry.Term)
			assert.NotEmpty(t, entry.Category)
			assert.NotEmpty(t, entry.Summary)
			assert.NotEmpty(t, entry.Example)
			assert.Contains(t, entry.Example, "%", "examples show a percent")
			assert.Empty(t, entry.AutoLink, "%s must not auto-link prose", test.slug)
			for _, key := range test.keys {
				assert.NotEmptyf(t, entry.Contexts[key], "%s has no context %q", test.slug, key)
			}
		})
	}
}

// TestDocsHubSectionsAreUniqueAndComplete keeps every #sys-<id> anchor stable.
func TestDocsHubSectionsAreUniqueAndComplete(t *testing.T) {
	t.Parallel()

	hub := docsHubView()
	seen := make(map[string]struct{}, len(hub.Sections))
	for _, section := range hub.Sections {
		require.NotEmpty(t, section.ID)
		assert.NotContains(t, section.ID, " ", "section id %q must be anchor-safe", section.ID)

		_, duplicate := seen[section.ID]
		assert.False(t, duplicate, "duplicate system section id %q", section.ID)
		seen[section.ID] = struct{}{}

		assert.NotEmpty(t, section.Title, "section %q has no title", section.ID)
		assert.NotEmpty(t, section.Summary, "section %q has no summary", section.ID)
		assert.NotEmpty(t, section.Points, "section %q has no points", section.ID)
	}

	for _, id := range []string{
		"grading",
		"odds",
		"live",
		"autograde",
		"sources",
		"export",
	} {
		assert.Contains(t, seen, id, "the docs deep-link to #sys-%s", id)
	}

	assert.NotEmpty(t, hub.QuickJumps)
	assert.NotEmpty(t, hub.FAQ)
	for _, item := range hub.FAQ {
		assert.NotEmpty(t, item.Question)
		assert.NotEmpty(t, item.Answer)
	}
}

// TestDocsHubAnchorsResolveInData walks the hub's own links and checks each
// bare fragment against the data that draws it: #sys-<id> to a section and
// #term-<slug> to a glossary entry. The rendered-page walk in
// docs_handlers_test.go covers cross-page grading and glossary targets.
func TestDocsHubAnchorsResolveInData(t *testing.T) {
	t.Parallel()

	hub := docsHubView()
	sections := make(map[string]struct{}, len(hub.Sections))
	for _, section := range hub.Sections {
		sections[section.ID] = struct{}{}
	}
	terms := make(map[string]struct{}, len(glossaryEntries))
	for _, entry := range glossaryEntries {
		terms[entry.Slug] = struct{}{}
	}

	links := make([]string, 0, len(hub.QuickJumps)*2+len(hub.Sections)*2+len(hub.FAQ))
	for _, jump := range hub.QuickJumps {
		links = append(links, jump.Href)
	}
	for _, section := range hub.Sections {
		for _, link := range section.Links {
			links = append(links, link.Href)
		}
	}
	for _, item := range hub.FAQ {
		if item.LinkHref != "" {
			links = append(links, item.LinkHref)
		}
	}

	for _, href := range links {
		fragment, ok := strings.CutPrefix(href, "#")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(fragment, "sys-"):
			_, ok := sections[strings.TrimPrefix(fragment, "sys-")]
			assert.Truef(t, ok, "hub link %q names no system section", href)
		case strings.HasPrefix(fragment, "term-"):
			_, ok := terms[strings.TrimPrefix(fragment, "term-")]
			assert.Truef(t, ok, "hub link %q names no glossary term", href)
		default:
			assert.Failf(t, "unknown hub anchor", "hub link %q uses #%s", href, fragment)
		}
	}
}

func TestDocsHubPrivacyFAQExplainsActivityLogs(t *testing.T) {
	t.Parallel()

	hub := docsHubView()
	var answer string
	for _, item := range hub.FAQ {
		if item.Question == "What does the app record about me?" {
			answer = item.Answer
		}
	}
	require.NotEmpty(t, answer, "the docs hub should answer what the app records")

	for _, part := range []string{
		"account number",
		"first name and last initial",
		"screen time",
		"button taps",
		"Google Cloud project",
		"no outside analytics service",
		"30 days",
	} {
		assert.Contains(t, answer, part)
	}
}

func TestFilterGlossary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		query     string
		wantSlugs []string
	}{
		{name: "empty query keeps every entry", query: ""},
		{name: "whitespace keeps every entry", query: "   "},
		{name: "term match", query: "epa", wantSlugs: []string{"promising-picks", "epa", "separation"}},
		{
			name:      "match ignores case",
			query:     "EPA",
			wantSlugs: []string{"promising-picks", "epa", "separation"},
		},
		{name: "trims the query", query: "  de-vig  ", wantSlugs: []string{"de-vig", "fair-odds"}},
		{
			name:  "matches a category",
			query: "usage & efficiency",
			wantSlugs: []string{
				"promising-picks",
				"xyds",
				"expected-interceptions",
				"cpoe",
				"epa",
				"wopr",
				"target-share",
				"snap-share",
				"carry-share",
				"rz-opps",
				"gp",
				"def-snap-share",
				"air-yards",
				"adot",
				"yac",
				"yac-over-expected",
				"explosive-plays",
				"separation",
				"time-to-throw",
				"tight-window-pct",
				"stacked-box",
				"ryoe",
				"pace",
				"pass-rate",
				"pass-rush",
			},
		},
		{name: "matches a summary word", query: "favorite", wantSlugs: []string{"chalk"}},
		{name: "no match", query: "touchdown dance", wantSlugs: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := filterGlossary(glossaryEntries, test.query)
			if test.query == "" || strings.TrimSpace(test.query) == "" {
				assert.Len(t, got, len(glossaryEntries))
				return
			}

			slugs := make([]string, 0, len(got))
			for _, entry := range got {
				slugs = append(slugs, entry.Slug)
			}
			assert.Equal(t, test.wantSlugs, slugs)
		})
	}
}

func TestTermTipHelper(t *testing.T) {
	t.Parallel()

	tip := termTip("ev", "+EV", "/build")
	assert.Equal(t, "ev", tip.Slug)
	assert.Equal(t, "+EV", tip.Label)
	assert.Equal(t, "Positive expected value (+EV)", tip.Term)
	assert.NotEmpty(t, tip.Summary)
	assert.NotEmpty(t, tip.Example)
	assert.Equal(t, "/docs/glossary?from=%2Fbuild#term-ev", tip.Href)

	defaultLabel := termTip("vig", "", "")
	assert.Equal(t, "Vig (hold)", defaultLabel.Label)
	assert.Equal(t, "/docs/glossary#term-vig", defaultLabel.Href)

	unsafeFrom := termTip("sgp-tax", "SGP Tax", "https://evil.example/phish")
	assert.Equal(t, "/docs/glossary#term-sgp-tax", unsafeFrom.Href)

	unknown := termTip("no-such-term", "Fallback", "/build")
	assert.Equal(t, "Fallback", unknown.Label)
	assert.Empty(t, unknown.Href)
	assert.Empty(t, unknown.Summary)

	unknownNoLabel := termTip("no-such-term", "", "")
	assert.Equal(t, "no-such-term", unknownNoLabel.Label)
	assert.Empty(t, unknownNoLabel.Href)

	for _, entry := range glossaryEntries {
		got := termTip(entry.Slug, "", "")
		assert.Equal(t, entry.Term, got.Term)
		assert.Equal(t, entry.Summary, got.Summary)
		assert.Equal(t, entry.Example, got.Example)
		assert.Equal(t, "/docs/glossary#term-"+entry.Slug, got.Href)
	}
}

func TestTermTipPartialRendersAndEscapes(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	for _, slug := range []string{
		"ev",
		"good-price",
		"promising-picks",
		"vig",
		"fair-odds",
		"implied-prob",
		"key-numbers",
		"sgp-tax",
		"xyds",
		"epa",
		"wopr",
		"cpoe",
	} {
		tip := termTip(slug, "", "/build")
		raw, err := renderer.RenderPartial("term-tip", tip)
		require.NoErrorf(t, err, "render term-tip for %q", slug)
		body := string(raw)

		assert.Contains(t, body, `data-term-tip="`+slug+`"`)
		assert.Contains(t, body, `data-term-tip-body popover="manual"`)
		assert.Contains(t, body, "data-term-tip-header")
		assert.Contains(t, body, "data-term-tip-title")
		assert.Contains(t, body, `data-term-tip-back data-track="term-back"`)
		assert.Contains(t, body, `data-term-tip-close data-track="term-close"`)
		assert.Contains(t, body, `aria-label="Close"`)
		assert.Contains(t, body, `href="/docs/glossary?from=%2Fbuild#term-`+slug+`"`)
		assert.Contains(t, body, "Full glossary")
		assert.NotContains(t, body, "data-term-tip-context")
		assert.Equal(t, 1, strings.Count(body, "<details"), "card bodies must not nest details")
		assert.Contains(t, html.UnescapeString(body), tip.Term)
	}

	fairRaw, err := renderer.RenderPartial("term-tip", termTip("fair-odds", "Fair", "/build"))
	require.NoError(t, err)
	fairBody := string(fairRaw)
	assert.Contains(t, fairBody, `data-term-drill="vig"`)
	assert.Contains(t, fairBody, `data-term-drill="de-vig"`)
	assert.NotContains(t, fairBody, `data-term-drill="fair-odds"`)

	unknownRaw, err := renderer.RenderPartial("term-tip", termTip("missing-slug", "Plain label", "/build"))
	require.NoError(t, err)
	unknownBody := string(unknownRaw)
	assert.Equal(t, "<span>Plain label</span>", strings.TrimSpace(unknownBody))
	assert.NotContains(t, unknownBody, "<details")
	assert.NotContains(t, unknownBody, "/docs/glossary")

	_, ok := templateFuncs()["termTip"]
	assert.True(t, ok, "templateFuncs must expose termTip")
}

// TestTermTipPartialRendersContextNoteAboveSummary keeps the in-context lead
// note first in the card body while related terms drill in without nesting.
func TestTermTipPartialRendersContextNoteAboveSummary(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	contextual := termTipContext("fair-odds", "research-preview-pricing", "Fair", "/build")
	require.NotEmpty(t, contextual.ContextNote)
	raw, err := renderer.RenderPartial("term-tip", contextual)
	require.NoError(t, err)
	body := string(raw)

	assert.Contains(t, body, `data-term-tip-context`)
	assert.Contains(t, body, string(contextual.ContextNote))
	assert.Contains(t, body, `data-term-drill="vig"`)
	assert.NotContains(t, body, `data-term-drill="fair-odds"`)
	assert.Equal(t, 1, strings.Count(body, "<details"), "card bodies must not nest details")

	contextAt := strings.Index(body, "data-term-tip-context")
	summaryAt := strings.Index(body, "data-term-tip-summary")
	require.NotEqual(t, -1, contextAt)
	require.NotEqual(t, -1, summaryAt)
	assert.Less(t, contextAt, summaryAt, "the in-context note leads the summary")

	generalRaw, err := renderer.RenderPartial("term-tip", termTip("fair-odds", "Fair", "/build"))
	require.NoError(t, err)
	assert.NotContains(t, string(generalRaw), "data-term-tip-context")
}

// TestTermTipPartialRendersExtraLinks keeps cards without extra links
// byte-identical and places extra links above the glossary link.
func TestTermTipPartialRendersExtraLinks(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	base := TermTipView{
		Slug:    "sample",
		Label:   "Sample",
		Term:    "Sample term",
		Summary: "Plain summary",
		Example: "Plain example",
		Href:    "/docs/glossary#term-sample",
	}
	expected := `<details data-term-tip="sample"><summary>Sample</summary><span data-term-tip-body popover="manual"><span data-term-tip-header><button type="button" data-term-tip-back data-track="term-back" aria-label="Back" hidden>&larr;</button><span data-term-tip-title>Sample term</span><button type="button" data-term-tip-close data-track="term-close" aria-label="Close">&times;</button></span><span data-term-tip-summary>Plain summary</span><span data-term-tip-example>Plain example</span><a href="/docs/glossary#term-sample">Full glossary &rarr;</a></span></details>`

	noLinks, err := renderer.RenderPartial("term-tip", base)
	require.NoError(t, err)
	assert.Equal(t, expected, strings.TrimSpace(string(noLinks)))

	withLinks := base
	withLinks.Links = []TermTipLink{
		{Label: "See how accurate these chances are", Href: "/docs/market-eval"},
	}
	raw, err := renderer.RenderPartial("term-tip", withLinks)
	require.NoError(t, err)
	body := strings.TrimSpace(string(raw))
	link := `<a href="/docs/market-eval">See how accurate these chances are</a>`
	assert.Contains(t, body, link)
	assert.Equal(
		t,
		strings.Replace(
			expected,
			`<a href="/docs/glossary#term-sample">`,
			link+`<a href="/docs/glossary#term-sample">`,
			1,
		),
		body,
	)
}

// TestInlineTermTipMatchesSharedPartial keeps server-side inline cards on the
// same template as every other term-tip call site.
func TestInlineTermTipMatchesSharedPartial(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	for _, tip := range []TermTipView{
		termTip("fair-odds", "Fair", "/build"),
		termTipContext("fair-odds", "research-preview-pricing", "", "/slips/7"),
		termTip("vig", "vig", "/research"),
		termTip("xyds", "xYds", "/docs"),
	} {
		raw, err := renderer.RenderPartial("term-tip", tip)
		require.NoError(t, err)
		assert.Equal(t, strings.TrimSpace(string(raw)), strings.TrimSpace(renderTermTipDetails(tip)))
	}
}

// TestAnnotateTermsInlineCardUsesSharedHeaderChrome keeps auto-linked prose
// tips in step with the term-tip partial's header, back, and close controls.
func TestAnnotateTermsInlineCardUsesSharedHeaderChrome(t *testing.T) {
	t.Parallel()

	inline := string(annotateTerms("The fair odds are even.", "/build"))
	assert.Contains(t, inline, `data-term-tip="fair-odds"`)
	assert.Contains(t, inline, "data-term-tip-header")
	assert.Contains(t, inline, `data-term-tip-back data-track="term-back"`)
	assert.Contains(t, inline, `data-term-tip-close data-track="term-close"`)
	assert.Contains(t, inline, "data-term-tip-summary")
	assert.Contains(t, inline, `data-term-drill="vig"`)
	assert.Equal(t, 1, strings.Count(inline, "<details"), "inline tips must not nest details")
}

// TestGlossaryAutoLinkAllowlist keeps everyday words out of prose matching and
// stops two entries from claiming the same phrase.
func TestGlossaryAutoLinkAllowlist(t *testing.T) {
	t.Parallel()

	for _, slug := range []string{"pace", "chalk", "separation", "correlation", "push-void"} {
		assert.Emptyf(t, glossaryBySlug[slug].AutoLink, "everyday term %q should stay opt-in", slug)
	}
	for _, phrase := range glossaryBySlug["vig"].AutoLink {
		assert.NotEqual(t, "hold", strings.ToLower(phrase), "everyday word \"hold\" must stay unlinked")
	}
	for _, phrase := range glossaryBySlug["fair-odds"].AutoLink {
		assert.NotEqual(t, "fair", strings.ToLower(phrase), "everyday word \"fair\" must stay unlinked")
	}

	seen := make(map[string]string)
	for _, entry := range glossaryEntries {
		for _, raw := range entry.AutoLink {
			key := strings.ToLower(strings.TrimSpace(raw))
			if key == "" {
				continue
			}
			if prev, duplicate := seen[key]; duplicate {
				assert.Equalf(t, prev, entry.Slug, "auto-link phrase %q appears in more than one entry", raw)
			}
			seen[key] = entry.Slug
		}
	}
}

func TestAnnotateTermsBoundariesAndModes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		slug  string
	}{
		{name: "plus EV", input: "A +EV play.", slug: "ev"},
		{name: "de-vigged", input: "A de-vigged price.", slug: "de-vig"},
		{name: "fair odds", input: "The fair odds are even.", slug: "fair-odds"},
		{name: "SGP tax", input: "The SGP tax trims the price.", slug: "sgp-tax"},
		{name: "xYds", input: "A 60 xYds day.", slug: "xyds"},
		{name: "WOPR", input: "A 0.72 WOPR is high.", slug: "wopr"},
		{name: "YAC+", input: "+1.2 YAC+ is good.", slug: "yac-over-expected"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			inline := string(annotateTerms(test.input, "/build"))
			assert.Contains(t, inline, `<details data-term-tip="`+test.slug+`">`)
			assert.Contains(t, inline, `href="/docs/glossary?from=%2Fbuild#term-`+test.slug+`"`)
			assert.Equal(t, 1, strings.Count(inline, `data-term-tip="`+test.slug+`"`))

			drill := string(annotateTermsDrill(test.input, "/build"))
			assert.Contains(t, drill, `data-term-drill="`+test.slug+`"`)
			assert.Contains(t, drill, `href="/docs/glossary?from=%2Fbuild#term-`+test.slug+`"`)
			assert.NotContains(t, drill, "<details")
		})
	}

	for _, input := range []string{"unfair odds", "vigorous", "de-viggedness"} {
		got := string(annotateTerms(input, "/build"))
		assert.Equalf(t, input, got, "boundary should block matches inside %q", input)
	}

	longest := string(annotateTerms("+1.2 YAC+ and de-vigged", "/build"))
	assert.Contains(t, longest, `data-term-tip="yac-over-expected"`)
	assert.NotContains(t, longest, `data-term-tip="yac"`)
	assert.Contains(t, longest, `data-term-tip="de-vig"`)
	assert.NotContains(t, longest, "<summary>de-vig</summary>")

	nested := string(annotateTerms("price edge", "/build"))
	assert.Equal(t, 1, strings.Count(nested, "<details"))
	assert.Contains(t, nested, `data-term-drill="reference-odds"`)
}

func TestAnnotateTermsLinksOncePerBlock(t *testing.T) {
	t.Parallel()

	got := string(annotateTerms("EPA and EPA again, plus WOPR and WOPR.", "/build"))
	assert.Equal(t, 1, strings.Count(got, `data-term-tip="epa"`))
	assert.Equal(t, 1, strings.Count(got, `data-term-tip="wopr"`))
	assert.Contains(t, got, "and EPA again")
	assert.Contains(t, got, "and WOPR.")

	drill := string(annotateTermsDrill("EPA and EPA again", "/build", "epa"))
	assert.NotContains(t, drill, `data-term-drill="epa"`)
	assert.Equal(t, "EPA and EPA again", drill)
}

func TestAnnotateTermsEscapesRawHTML(t *testing.T) {
	t.Parallel()

	input := `<script>alert("x")</script> +EV`
	inline := string(annotateTerms(input, "/build"))
	assert.NotContains(t, inline, "<script>")
	assert.Contains(t, inline, "&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;")
	assert.Contains(t, inline, `data-term-tip="ev"`)

	drill := string(annotateTermsDrill(input, "/build"))
	assert.NotContains(t, drill, "<script>")
	assert.Contains(t, drill, "&lt;script&gt;")
	assert.Contains(t, drill, `data-term-drill="ev"`)
}

func TestAnnotateTermsLeavesEverydayWordsAlone(t *testing.T) {
	t.Parallel()

	input := "pace hold fair line push"
	assert.Equal(t, input, string(annotateTerms(input, "/build")))
	assert.Equal(t, input, string(annotateTermsDrill(input, "/build")))
}

func TestTermTipAnnotatesSummaryAndExampleWithoutSelfLinks(t *testing.T) {
	t.Parallel()

	tip := termTip("fair-odds", "", "/build")
	assert.Contains(t, string(tip.SummaryHTML), `data-term-drill="vig"`)
	assert.Contains(t, string(tip.SummaryHTML), `data-term-drill="de-vig"`)
	assert.NotContains(t, string(tip.ExampleHTML), `data-term-drill="fair-odds"`)
	assert.Equal(t, "A -110 / -110 coin flip has fair odds of +100 (50%).", string(tip.ExampleHTML))
}

func TestTermTipContextLeadNote(t *testing.T) {
	t.Parallel()

	general := termTip("fair-odds", "Fair", "/build")
	contextual := termTipContext("fair-odds", "research-preview-pricing", "Fair", "/build")
	assert.Empty(t, general.ContextNote)
	assert.NotEmpty(t, contextual.ContextNote)
	assert.NotContains(t, string(contextual.ContextNote), `data-term-drill="fair-odds"`)
	assert.Equal(t, general.Summary, contextual.Summary)
	assert.Equal(t, general.SummaryHTML, contextual.SummaryHTML)
	assert.Equal(t, general.ExampleHTML, contextual.ExampleHTML)
	assert.Equal(t, general.Href, contextual.Href)

	unknownKey := termTipContext("fair-odds", "no-such-context", "Fair", "/build")
	assert.Empty(t, unknownKey.ContextNote)
	assert.Equal(t, general.SummaryHTML, unknownKey.SummaryHTML)

	unknownSlug := termTipContext("missing-slug", "research-preview-pricing", "Missing", "/build")
	assert.Empty(t, unknownSlug.ContextNote)
	assert.Empty(t, unknownSlug.Href)
	assert.Equal(t, "Missing", unknownSlug.Label)

	sgp := termTipContext("sgp-tax", "sgp-tax-note", "", "/build")
	assert.NotEmpty(t, sgp.ContextNote)
	assert.NotContains(t, string(sgp.ContextNote), `data-term-drill="sgp-tax"`)
}

func TestTemplateFuncsExposeTermHelpers(t *testing.T) {
	t.Parallel()

	funcs := templateFuncs()
	for _, name := range []string{"termTip", "termTipContext", "annotateTerms"} {
		_, ok := funcs[name]
		assert.Truef(t, ok, "templateFuncs must expose %s", name)
	}
}
