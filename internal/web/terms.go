package web

import (
	"html"
	"html/template"
	"io/fs"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	assets "github.com/kalverra/parlay-club/web"
)

// termAnnotationMode selects how annotateTerms renders a matched term.
type termAnnotationMode int

const (
	// termAnnotationInline renders a self-contained <details data-term-tip>.
	// It is meant for plain screen prose, never inside another reveal card.
	termAnnotationInline termAnnotationMode = iota
	// termAnnotationDrill renders an <a data-term-drill> that swaps the open
	// explainer card in place, with a glossary link when JavaScript is off.
	termAnnotationDrill
)

// termAlias is one curated auto-link phrase mapped to its glossary slug.
type termAlias struct {
	phrase string
	slug   string
}

// termAliasMatcher is the compiled longest-first matcher built from every
// entry's AutoLink list. Lookups for a matched phrase are case-insensitive.
type termAliasMatcher struct {
	re     *regexp.Regexp
	byText map[string]string
}

var (
	termAliasMatcherOnce sync.Once
	termAliasMatcherCur  *termAliasMatcher
)

// termTip builds a TermTipView for the given glossary slug. If label is empty,
// the entry's Term is used. A safe internal return path in from is forwarded as
// ?from=<path> before the #term-<slug> fragment. Unknown slugs return a minimal
// view with no Href so callers degrade to plain text without panicking.
func termTip(slug, label, from string) TermTipView {
	entry, ok := glossaryBySlug[slug]
	if !ok {
		fallback := label
		if fallback == "" {
			fallback = slug
		}
		return TermTipView{Slug: slug, Label: fallback}
	}
	display := label
	if display == "" {
		display = entry.Term
	}
	return TermTipView{
		Slug:        entry.Slug,
		Label:       display,
		Term:        entry.Term,
		Summary:     entry.Summary,
		Example:     entry.Example,
		Href:        termHref(entry.Slug, from),
		SummaryHTML: annotateTermsDrill(entry.Summary, from, entry.Slug),
		ExampleHTML: annotateTermsDrill(entry.Example, from, entry.Slug),
	}
}

// termTipContext wraps termTip and adds the entry's named in-context lead note
// when contextKey is present on the entry. Unknown slugs and unknown context
// keys degrade cleanly to the general term tip.
func termTipContext(slug, contextKey, label, from string) TermTipView {
	view := termTip(slug, label, from)
	if contextKey == "" {
		return view
	}
	entry, ok := glossaryBySlug[slug]
	if !ok {
		return view
	}
	note, ok := entry.Contexts[contextKey]
	if !ok || strings.TrimSpace(note) == "" {
		return view
	}
	view.ContextNote = annotateTermsDrill(note, from, slug)
	return view
}

// termHref builds the glossary anchor for a term, forwarding a safe return path
// so a reader can get back to the screen they left.
func termHref(slug, from string) string {
	href := "/docs/glossary"
	if safe := safeReturnPath(from); safe != "" {
		href += "?from=" + url.QueryEscape(safe)
	}
	return href + "#term-" + slug
}

// annotateTerms links the first occurrence of each curated AutoLink phrase in
// plain text, emitting inline term-tip disclosures for screen prose. Each
// excludeSlugs entry is skipped so a term never links to itself. Raw text is
// HTML-escaped before markup is added.
func annotateTerms(text, from string, excludeSlugs ...string) template.HTML {
	return annotateTermsMode(text, from, termAnnotationInline, excludeSlugs...)
}

// annotateTermsDrill links the first occurrence of each curated AutoLink phrase
// in plain text, emitting drill-in anchors for use inside explainer bodies.
func annotateTermsDrill(text, from string, excludeSlugs ...string) template.HTML {
	return annotateTermsMode(text, from, termAnnotationDrill, excludeSlugs...)
}

// annotateTermsMode is the shared deterministic matcher. It scans left to
// right, links each slug at most once per text block, and leaves unmatched text
// exactly as escaped plain text.
func annotateTermsMode(text, from string, mode termAnnotationMode, excludeSlugs ...string) template.HTML {
	if text == "" {
		return ""
	}
	matcher := termMatcher()
	if matcher == nil || matcher.re == nil {
		return template.HTML(html.EscapeString(text))
	}

	excluded := make(map[string]struct{}, len(excludeSlugs))
	for _, slug := range excludeSlugs {
		excluded[slug] = struct{}{}
	}
	seen := make(map[string]struct{})

	var out strings.Builder
	out.Grow(len(text))
	cursor := 0
	pos := 0
	for pos < len(text) {
		loc := matcher.re.FindStringIndex(text[pos:])
		if loc == nil {
			break
		}
		start := pos + loc[0]
		end := pos + loc[1]
		matched := text[start:end]

		slug, ok := matcher.byText[strings.ToLower(matched)]
		if !ok || !termBoundaryOK(text, start, end) {
			pos = start + 1
			continue
		}
		if _, skip := excluded[slug]; skip {
			pos = end
			continue
		}
		if _, linked := seen[slug]; linked {
			pos = end
			continue
		}
		entry, ok := glossaryBySlug[slug]
		if !ok {
			pos = end
			continue
		}

		out.WriteString(html.EscapeString(text[cursor:start]))
		if mode == termAnnotationDrill {
			out.WriteString(renderTermDrillLink(entry, matched, from))
		} else {
			out.WriteString(renderTermTipDetails(termTip(slug, matched, from)))
		}
		seen[slug] = struct{}{}
		cursor = end
		pos = end
	}
	if cursor < len(text) {
		out.WriteString(html.EscapeString(text[cursor:]))
	}
	return template.HTML(out.String())
}

// termMatcher lazily builds the shared alias matcher once.
func termMatcher() *termAliasMatcher {
	termAliasMatcherOnce.Do(func() {
		termAliasMatcherCur = buildTermAliasMatcher()
	})
	return termAliasMatcherCur
}

// buildTermAliasMatcher compiles one alternation from every non-empty AutoLink
// phrase, longest phrase first so "+EV" wins over "EV" and "YAC+" wins over
// "YAC".
func buildTermAliasMatcher() *termAliasMatcher {
	aliases := make([]termAlias, 0)
	byText := make(map[string]string)
	for _, entry := range glossaryEntries {
		for _, raw := range entry.AutoLink {
			phrase := strings.TrimSpace(raw)
			if phrase == "" {
				continue
			}
			key := strings.ToLower(phrase)
			if _, duplicate := byText[key]; duplicate {
				continue
			}
			byText[key] = entry.Slug
			aliases = append(aliases, termAlias{phrase: phrase, slug: entry.Slug})
		}
	}
	if len(aliases) == 0 {
		return &termAliasMatcher{byText: byText}
	}
	sort.SliceStable(aliases, func(i, j int) bool {
		if len(aliases[i].phrase) != len(aliases[j].phrase) {
			return len(aliases[i].phrase) > len(aliases[j].phrase)
		}
		if aliases[i].slug != aliases[j].slug {
			return aliases[i].slug < aliases[j].slug
		}
		return aliases[i].phrase < aliases[j].phrase
	})
	parts := make([]string, len(aliases))
	for i, alias := range aliases {
		parts[i] = regexp.QuoteMeta(alias.phrase)
	}
	return &termAliasMatcher{
		re:     regexp.MustCompile("(?i)(?:" + strings.Join(parts, "|") + ")"),
		byText: byText,
	}
}

// termBoundaryOK checks that a match does not sit inside a word. Letters and
// digits count as word characters; punctuation such as "+" and "-" is a valid
// boundary.
func termBoundaryOK(text string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if termWordRune(r) {
			return false
		}
	}
	if end < len(text) {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if termWordRune(r) {
			return false
		}
	}
	return true
}

func termWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// renderTermDrillLink renders the drill-in anchor for one matched term.
func renderTermDrillLink(entry GlossaryEntry, label, from string) string {
	return `<a href="` + html.EscapeString(termHref(entry.Slug, from)) +
		`" data-term-drill="` + html.EscapeString(entry.Slug) + `">` +
		html.EscapeString(label) + `</a>`
}

// termTipCardTemplate parses the shared term-tip template from the embedded
// templates so server-side inline annotations and template call sites render
// the same markup.
var termTipCardTemplate = func() *template.Template {
	raw, err := fs.ReadFile(assets.Templates, termTipFile)
	if err != nil {
		panic("web: read term-tip template: " + err.Error())
	}
	tmpl, err := template.New("root").Parse(stripTemplateIndent(raw))
	if err != nil {
		panic("web: parse term-tip template: " + err.Error())
	}
	return tmpl
}()

// renderTermTipDetails renders an inline term tip through the shared term-tip
// template. Its summary and example use drill links so no nested disclosure
// appears inside the pop-up.
func renderTermTipDetails(view TermTipView) string {
	var out strings.Builder
	if err := termTipCardTemplate.ExecuteTemplate(&out, "term-tip", view); err != nil {
		panic("web: render term-tip template: " + err.Error())
	}
	return out.String()
}
