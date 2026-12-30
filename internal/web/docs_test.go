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
		"de-vig",
		"price-edge",
		"ev",
		"good-price",
		"stats-edge",
		"vig",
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
		{name: "term match", query: "epa", wantSlugs: []string{"stats-edge", "epa", "separation"}},
		{
			name:      "match ignores case",
			query:     "EPA",
			wantSlugs: []string{"stats-edge", "epa", "separation"},
		},
		{name: "trims the query", query: "  de-vig  ", wantSlugs: []string{"de-vig", "fair-odds"}},
		{
			name:  "matches a category",
			query: "usage & efficiency",
			wantSlugs: []string{
				"stats-edge", "xyds", "expected-interceptions", "cpoe", "epa", "wopr", "target-share",
				"snap-share", "def-snap-share", "air-yards", "adot", "yac", "yac-over-expected",
				"explosive-plays", "separation", "time-to-throw", "tight-window-pct", "stacked-box",
				"ryoe", "pace", "pass-rate", "pass-rush",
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
		"stats-edge",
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
		assert.Contains(t, body, "data-term-tip-body")
		assert.Contains(t, body, `href="/docs/glossary?from=%2Fbuild#term-`+slug+`"`)
		assert.Contains(t, body, "Full glossary")
		assert.Contains(t, html.UnescapeString(body), tip.Term)
	}

	unknownRaw, err := renderer.RenderPartial("term-tip", termTip("missing-slug", "Plain label", "/build"))
	require.NoError(t, err)
	unknownBody := string(unknownRaw)
	assert.Equal(t, "<span>Plain label</span>", strings.TrimSpace(unknownBody))
	assert.NotContains(t, unknownBody, "<details")
	assert.NotContains(t, unknownBody, "/docs/glossary")

	_, ok := templateFuncs()["termTip"]
	assert.True(t, ok, "templateFuncs must expose termTip")
}
