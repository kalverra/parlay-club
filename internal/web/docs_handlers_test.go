package web_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

var (
	renderedID     = regexp.MustCompile(`\sid="([^"]+)"`)
	renderedAnchor = regexp.MustCompile(`href="#([^"]+)"`)
	renderedHref   = regexp.MustCompile(`href="([^"]+)"`)
)

// renderedIDs returns every element id on a rendered page.
func renderedIDs(body string) map[string]struct{} {
	ids := make(map[string]struct{})
	for _, match := range renderedID.FindAllStringSubmatch(body, -1) {
		ids[match[1]] = struct{}{}
	}
	return ids
}

// assertUniqueIDs fails when the page draws the same id twice, which would make
// every deep link ambiguous.
func assertUniqueIDs(t *testing.T, body string) {
	t.Helper()

	counts := make(map[string]int)
	for _, match := range renderedID.FindAllStringSubmatch(body, -1) {
		counts[match[1]]++
	}
	for id, count := range counts {
		assert.Equalf(t, 1, count, "id %q appears %d times", id, count)
	}
}

// assertAnchorsResolve checks every in-page #link against the page's ids.
func assertAnchorsResolve(t *testing.T, body string) {
	t.Helper()

	ids := renderedIDs(body)
	for _, match := range renderedAnchor.FindAllStringSubmatch(body, -1) {
		_, ok := ids[match[1]]
		assert.Truef(t, ok, "anchor #%s has no matching id", match[1])
	}
}

// TestDocsHubLinksTargetExistingAnchors walks every link the hub renders and
// checks that each one stays inside the docs pages and lands on an anchor that
// page draws. The hub's quick jumps, section links, and FAQ links are static
// strings in docsHubView(), so a typo or a renamed anchor would otherwise send
// a person to the top of a page.
func TestDocsHubLinksTargetExistingAnchors(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	fetch := func(path string) string {
		t.Helper()

		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(recorder, request)
		require.Equalf(t, http.StatusOK, recorder.Code, "GET %s", path)
		return recorder.Body.String()
	}

	pages := map[string]string{}
	ids := map[string]map[string]struct{}{}
	for _, path := range []string{"/docs", "/docs/glossary", "/docs/grading"} {
		pages[path] = fetch(path)
		ids[path] = renderedIDs(pages[path])
	}

	checked := 0
	for _, match := range renderedHref.FindAllStringSubmatch(pages["/docs"], -1) {
		href := html.UnescapeString(match[1])
		target, err := url.Parse(href)
		require.NoErrorf(t, err, "parse hub link %q", href)

		path := target.Path
		if path == "" {
			path = "/docs"
		}
		if _, inDocs := pages[path]; !inDocs || target.Fragment == "" {
			continue
		}
		_, ok := ids[path][target.Fragment]
		assert.Truef(t, ok, "hub link %q points at a missing anchor in %s", href, path)
		checked++
	}
	assert.NotZero(t, checked, "the hub should deep-link into the docs pages")
}

// TestGradingGuideRendersEveryCatalogRow keeps the guide and the engine on the
// same table. Every section, Value row, Parlay row, and lint code the analyzer
// can emit must draw its anchor and copy on /docs/grading.
func TestGradingGuideRendersEveryCatalogRow(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/docs/grading?from=/slips/42", nil)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	text := html.UnescapeString(body)

	assert.Contains(t, text, "<title>Grading & Analyzer Guide · Sunday Parlay Club</title>")
	assert.Contains(t, text, "Grading & Rules")
	assert.Regexp(t, `href="/docs/grading[^"]*"[^>]*aria-current="page"`, body)
	assert.Contains(t, body, `href="/slips/42"`, "the guide keeps a safe back link")

	ids := renderedIDs(body)
	for _, entry := range analyzer.Catalog() {
		assert.Containsf(t, ids, entry.Anchor, "catalog entry %q has no #%s anchor", entry.Code, entry.Anchor)
		assert.Containsf(t, text, entry.Label, "catalog entry %q is missing its label", entry.Code)
		assert.Containsf(t, text, entry.Rule, "catalog entry %q is missing its rule", entry.Code)
		if entry.Points != "" {
			assert.Containsf(t, text, entry.Points, "catalog entry %q is missing its points", entry.Code)
		}
	}

	for _, anchor := range []string{
		"#hit-chance",
		"#value-grade",
		"#parlay-grade",
		"#sweat-pacing",
		"#lint-rules",
	} {
		assert.Containsf(t, body, `href="`+anchor+`"`, "the guide nav should link to %s", anchor)
	}

	assert.NotContains(t, body, `id="suggestions"`, "the guide should drop #suggestions")
	assert.NotContains(t, text, "Pick-Board Badges")

	// The old rubric and warning anchors are gone, and no retired copy remains.
	for _, retired := range []string{
		`id="build-grades"`,
		`id="pillars"`,
		`id="leg-grades"`,
		`id="slip-grade"`,
		`id="rules"`,
		`id="rule-`,
	} {
		assert.NotContainsf(t, body, retired, "the guide still renders retired anchor %s", retired)
	}
	for _, retired := range []string{
		"Active engine",
		"Build Grades",
		"Grade breakdown",
		"Price efficiency",
		"Model lean",
		"Reach",
	} {
		assert.NotContainsf(t, text, retired, "the guide still renders retired copy %q", retired)
	}

	assertUniqueIDs(t, body)
	assertAnchorsResolve(t, body)
}

// TestAnalyzerGuideRouteStillServesTheCatalog keeps the older /analyzer/guide
// bookmark on the same catalog-driven page.
func TestAnalyzerGuideRouteStillServesTheCatalog(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/analyzer/guide", nil)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	ids := renderedIDs(recorder.Body.String())
	for _, anchor := range []string{"hit-chance", "value-grade", "parlay-grade", "sweat-pacing"} {
		assert.Containsf(t, ids, anchor, "/analyzer/guide should keep the #%s anchor", anchor)
	}
}

func TestDocsHubRendersSystemsFAQAndCurrentTab(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs", nil)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "text/html; charset=utf-8", recorder.Header().Get("Content-Type"))
	body := recorder.Body.String()

	assert.Contains(t, body, "<title>Docs · Sunday Parlay Club</title>")
	assert.NotRegexp(t, `<a\s+href="/docs"\s+class="flex flex-col`, body)

	for _, id := range []string{
		"sys-grading",
		"sys-odds",
		"sys-live",
		"sys-autograde",
		"sys-sources",
		"sys-export",
	} {
		assert.Containsf(t, body, `id="`+id+`"`, "the hub keeps the %s anchor", id)
	}

	assert.Contains(t, body, "How systems work")
	assert.Contains(t, body, "Common questions")
	assert.Contains(t, body, "Why is every pick still allowed?")
	assert.Contains(t, body, `href="/docs/glossary"`)
	assert.Contains(t, body, `href="/docs/glossary#term-implied-prob"`)
	assert.Contains(t, body, `aria-current="page"`+">"+"Overview</a")

	assertUniqueIDs(t, body)
	assertAnchorsResolve(t, body)
}

func TestDocsGlossaryRendersEveryAnchorAndFilters(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/glossary", nil)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()

	assert.Contains(t, body, "<title>Glossary · Sunday Parlay Club</title>")
	assert.NotRegexp(t, `<a\s+href="/docs"\s+class="flex flex-col`, body)
	assert.Contains(t, body, `aria-current="page"`+">"+"Glossary</a")
	assert.Contains(t, body, "34 terms.")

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
		"yac",
		"explosive-plays",
		"separation",
		"time-to-throw",
		"tight-window-pct",
		"stacked-box",
		"ryoe",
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
		assert.Containsf(t, body, `id="term-`+slug+`"`, "glossary keeps the #term-%s anchor", slug)
	}

	assertUniqueIDs(t, body)
	assertAnchorsResolve(t, body)

	filtered := httptest.NewRecorder()
	filterRequest := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/glossary?q=EPA", nil)
	handler.ServeHTTP(filtered, filterRequest)

	require.Equal(t, http.StatusOK, filtered.Code)
	filteredBody := filtered.Body.String()
	assert.Contains(t, filteredBody, `id="term-epa"`)
	assert.Contains(t, filteredBody, "3 of 34 terms match")
	assert.Contains(t, filteredBody, `value="EPA"`)
	assert.Contains(t, filteredBody, `href="/docs/glossary"`)
	assertUniqueIDs(t, filteredBody)

	empty := httptest.NewRecorder()
	emptyRequest := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/glossary?q=touchdown+dance", nil)
	handler.ServeHTTP(empty, emptyRequest)

	require.Equal(t, http.StatusOK, empty.Code)
	emptyBody := empty.Body.String()
	assert.Contains(t, emptyBody, "0 of 34 terms match")
	assert.Contains(t, emptyBody, `data-glossary-empty`)
	assert.NotContains(t, emptyBody, `data-glossary-list`)
}

func TestDocsPagesForwardSafeBackLink(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/docs/glossary?from=/slips/42", nil)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assertBackLink(t, body, "/slips/42")
	assert.Contains(t, body, `href="/docs?from=%2Fslips%2F42"`)
	assert.Contains(t, body, `href="/docs/glossary?from=%2Fslips%2F42"`)
	assert.Contains(t, body, `href="/docs/grading?from=%2Fslips%2F42"`)
	assert.Contains(t, body, `<input type="hidden" name="from" value="/slips/42">`)

	for _, raw := range []string{"https://evil.example/phish", "//evil.example/phish", `/\evil.example`} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			unsafe := httptest.NewRecorder()
			unsafeRequest := httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, "/docs?from="+raw, nil)
			handler.ServeHTTP(unsafe, unsafeRequest)

			require.Equal(t, http.StatusOK, unsafe.Code)
			unsafeBody := unsafe.Body.String()
			assert.NotContains(t, unsafeBody, "evil.example")
			assertBackLink(t, unsafeBody, "/")
			assertUniqueIDs(t, unsafeBody)
		})
	}
}

func TestDocsGlossaryQueryIsEscaped(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/docs/glossary?q="+url.QueryEscape(`"><script>alert(1)</script>`),
		nil,
	)
	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, "<script>alert(1)</script>")
	assert.Contains(t, body, "&lt;script&gt;")
	assert.Contains(t, body, "0 of 34 terms match")
}

// TestRetiredEvalResultsRedirectToGrading keeps old bookmarks working. Both
// URLs the Grading Results screen answered now land on the grading guide.
func TestRetiredEvalResultsRedirectToGrading(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	for _, path := range []string{"/docs/evals", "/analyzer/results"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			handler.ServeHTTP(recorder, request)

			assert.Equal(t, http.StatusMovedPermanently, recorder.Code)
			assert.Equal(t, "/docs/grading", recorder.Header().Get("Location"))
		})
	}
}

// TestRetiredEvalResultsRedirectKeepsSafeBackLink forwards a safe back link
// and drops unsafe ones, matching the rest of the docs routes.
func TestRetiredEvalResultsRedirectKeepsSafeBackLink(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	tests := []struct {
		path     string
		location string
	}{
		{"/docs/evals?from=/slips/7", "/docs/grading?from=%2Fslips%2F7"},
		{"/analyzer/results?source=market&season=2026", "/docs/grading"},
		{"/docs/evals?from=https://evil.example/phish", "/docs/grading"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, nil)
			handler.ServeHTTP(recorder, request)

			assert.Equal(t, http.StatusMovedPermanently, recorder.Code)
			assert.Equal(t, test.location, recorder.Header().Get("Location"))
		})
	}
}
