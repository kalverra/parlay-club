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
	assert.Regexp(t, `<a\s+href="/docs"\s+class="flex flex-col[^>]*aria-current="page"`, body)

	for _, id := range []string{
		"sys-grading",
		"sys-odds",
		"sys-badges",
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
	assert.Regexp(t, `<a\s+href="/docs"\s+class="flex flex-col[^>]*aria-current="page"`, body)
	assert.Contains(t, body, `aria-current="page"`+">"+"Glossary</a")
	assert.Contains(t, body, "15 terms.")

	for _, slug := range []string{
		"implied-prob",
		"de-vig",
		"price-edge",
		"epa",
		"wopr",
		"target-share",
		"snap-share",
		"nfelo",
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
	assert.NotContains(t, filteredBody, `id="term-nfelo"`)
	assert.Contains(t, filteredBody, "1 of 15 terms match")
	assert.Contains(t, filteredBody, `value="EPA"`)
	assert.Contains(t, filteredBody, `href="/docs/glossary"`)
	assertUniqueIDs(t, filteredBody)

	empty := httptest.NewRecorder()
	emptyRequest := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/glossary?q=touchdown+dance", nil)
	handler.ServeHTTP(empty, emptyRequest)

	require.Equal(t, http.StatusOK, empty.Code)
	emptyBody := empty.Body.String()
	assert.Contains(t, emptyBody, "0 of 15 terms match")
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
	assert.Contains(t, body, `href="/slips/42"`)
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
			assert.NotContains(t, unsafeBody, "&larr; Back")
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
	assert.Contains(t, body, "0 of 15 terms match")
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
