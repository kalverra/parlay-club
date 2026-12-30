# Design: Central term registry and drill-in explainers

## Key decisions

- **Approach:** Extend the existing in-app `glossaryEntries` registry in `internal/web/docs.go` (splitting term helpers
  into `internal/web/terms.go`) with optional named `Contexts` notes and a curated `AutoLink` allowlist. Run a
  deterministic, first-occurrence-per-block Go text annotator on plain prose strings (never full HTML) in two modes:
  inline `<details data-term-tip>` for screen prose and `<a data-term-drill>` links inside explainer bodies. Serve the
  pre-annotated static registry from `GET /docs/terms.json` so `web/static/app.js` lazily loads it once on drill-in and
  swaps the open card's body in place with a back stack, cycle guard, and tap-outside dismissal. Ruled out: stacked
  popovers (breaks 360px phone layout), client-side regex scanning (duplicates matcher logic and risks touching
  interactive DOM nodes), and embedding nested `<details>` HTML per trigger (bloats HTML payloads past the 150 KB
  `/build` budget).
- **Touches:** `internal/web/docs.go`, new `internal/web/terms.go`, `internal/web/render.go`, `internal/web/slips.go`,
  `internal/web/engagement.go`, `web/templates/partials.html`, `web/templates/docs.html`, `web/tailwind/input.css` (plus
  generated `web/static/app.css`), `web/static/app.js`, `docs/reference/routes.md`, `docs/concepts/docs-hub.md`, and web
  tests. Must not change: odds/de-vig/grading math, SQLite schema, `GLOSSARY.md`, sportsbook export copy, or user-input
  rendering (slip names, friend names, bug reports).
- **Done when:** Tapping `Fair` beside `Fair -2.0%` opens one card leading with the in-context note above the general
  definition; tapping `vig` inside that card swaps the card in place with a `← Fair odds` back link and disables
  already-visited terms to block cycles; tapping outside, `Escape`, or `×` closes the card and resets its history;
  curated jargon auto-links once per block in research/analyzer/docs prose while everyday words (`pace`, `hold`, `fair`,
  `line`, `push`) stay unlinked unless opted in; and `go test -short ./...`, `golangci-lint`, and `good-vibes check`
  pass.

## Context

Today `internal/web/docs.go` holds the static `glossaryEntries` slice and `glossaryBySlug` map, which back both
`GET /docs/glossary` (`web/templates/docs.html`) and the `termTip(slug, label, from)` template function exposed by
`internal/web/render.go`. Templates opt in by hand with `{{template "term-tip" (termTip "fair-odds" "Fair" "/build")}}`.

Key existing seams and invariants:

- **Template partial:** `web/templates/partials.html` defines `term-tip` as a `<details data-term-tip="{{.Slug}}">`
  containing `<summary>` and `<span data-term-tip-body>`. Unknown slugs degrade to `<span>{{.Label}}</span>`.
- **Client positioning:** `web/static/app.js` listens to `toggle` in capture phase to close sibling open
  `details[data-term-tip]` elements and clamp `[data-term-tip-body]` (`position: fixed`) to the viewport. It closes on
  `Escape` or opening another tip, but has no tap-outside or scroll-off dismissal.
- **Engagement guards:** `internal/web/engagement_test.go` enforces that every registered GET route appears in either
  the named screen table or `nonScreenRoutes`, and `TestTemplatesMarkEveryButtonAndSavingControl` enforces that every
  template `<button>` carries a `data-track` name present in `engagementTapNames` (and no unused allowlist names).
- **Copy guard:** `internal/web/copy_guard_test.go` rejects "x in y" phrasing across templates and `glossaryEntries`.
  `PHILOSOPHY.md` requires percent hit chances beside example prices.
- **Payload budget:** `/build` and `/research` stay under 150 KB of rendered HTML, so per-trigger markup must remain
  compact.

## Approach

### Before

```mermaid
flowchart LR
  TMPL["Templates<br/>(manual termTip calls)"] --> TIP["partials.html: term-tip<br/>(&lt;details data-term-tip&gt;)"]
  TIP -->|"reads flat entry"| REG["internal/web/docs.go<br/>(glossaryEntries)"]
  TIP -->|"plain text mentions 'vig'"| DEAD["Unclickable text"]
  JS["web/static/app.js<br/>(clamp + Esc only)"] --> TIP
```

### After

```mermaid
flowchart LR
  PROSE["Prose fields<br/>(thesis, notes, docs)"] -->|"annotateTerms (inline mode)"| TIP
  TIP["partials.html: term-tip<br/>(header + context note + body)"]
  BADGE["Compact badges<br/>(termTipContext)"] --> TIP
  TIP -->|"reads entry + Contexts"| REG["internal/web/terms.go + docs.go<br/>(glossaryEntries + AutoLink)"]
  TIP -->|"annotateTerms (drill mode)"| DRILL["&lt;a data-term-drill&gt;<br/>(no-JS fallback to /docs/glossary)"]
  API["GET /docs/terms.json<br/>(static pre-annotated JSON)"] -->|"reads"| REG
  JS["web/static/app.js<br/>(lazy fetch, drill stack,<br/>cycle guard, tap-outside)"] -->|"fetches once"| API
  JS -->|"swaps card in place"| TIP
```

### Registry and annotator (`internal/web/docs.go`, `internal/web/terms.go`)

Extend `GlossaryEntry` with two optional fields:

```go
type GlossaryEntry struct {
    Slug     string
    Term     string
    Category string
    Summary  string
    Example  string
    Contexts map[string]string // optional named in-context lead notes
    AutoLink []string          // optional curated unambiguous phrases for auto-linking
}
```

Extend `TermTipView` with:

- `ContextNote template.HTML` — annotated lead note when a matching context key is supplied (empty otherwise).
- `SummaryHTML template.HTML` — `Summary` passed through drill-link annotation excluding `Slug`.
- `ExampleHTML template.HTML` — `Example` passed through drill-link annotation excluding `Slug`.

Keep plain `Summary` and `Example` fields intact so existing callers and `/docs/glossary` search continue working. Add
two template functions in `internal/web/render.go`:

- `termTipContext(slug, contextKey, label, from string) TermTipView` — wraps `termTip` and populates `ContextNote` when
  `contextKey` exists on the entry (degrading cleanly to the general view if the key is unknown).
- `annotateTerms(text, from string, excludeSlugs ...string) template.HTML` — compiles one longest-first matcher from all
  non-empty `AutoLink` lists across `glossaryEntries`. Boundaries use non-alphanumeric lookarounds (not `\b` alone) so
  tokens like `+EV`, `YAC+`, and `de-vigged` match cleanly without matching inside words. Each call tracks `seen` slugs
  to link only the **first occurrence per text block**, skips `excludeSlugs`, HTML-escapes all raw text before emitting
  markup, and emits either inline `<details data-term-tip>` or `<a href="..." data-term-drill="...">`.

Everyday English words (`pace`, `hold`, `fair`, `line`, `push`, `chalk`, `separation`, `correlation`) leave `AutoLink`
empty so they never false-positive in prose; they remain available via explicit `termTip` / `termTipContext` calls.

### Static JSON endpoint (`GET /docs/terms.json`)

Register `GET /docs/terms.json` alongside `/docs/glossary` in `internal/web/slips.go` and add `/docs/terms.json` to
`nonScreenRoutes` in `internal/web/engagement_test.go`. The handler writes a pre-encoded static JSON map keyed by slug
(`term`, `summaryHtml`, `exampleHtml`, `contexts`, `href`), with `Cache-Control: public, max-age=3600` and zero database
reads. Normal page loads pay zero extra bytes; the browser fetches the payload at most once per page when a user drills
into an inner term.

### Drill-in card UX and client state (`partials.html`, `input.css`, `app.js`)

```mermaid
stateDiagram-v2
  [*] --> Closed
  Closed --> OpenRoot: tap summary trigger
  OpenRoot --> Drilled: tap [data-term-drill]
  Drilled --> Drilled: tap unvisited [data-term-drill]
  Drilled --> OpenRoot: tap [data-term-tip-back] (depth == 1)
  Drilled --> Drilled: tap [data-term-tip-back] (depth > 1)
  OpenRoot --> Closed: tap outside / Esc / close btn / scroll off
  Drilled --> Closed: tap outside / Esc / close btn / scroll off
  note right of Closed
    Closing resets the card back to its
    root HTML snapshot and clears visited stack.
  end note
```

- **Markup:** Inside `<span data-term-tip-body>`, render a compact header row with a hidden-by-default back button
  (`[data-term-tip-back]`, `data-track="term-back"`), the term title, and a close button (`[data-term-tip-close]`,
  `data-track="term-close"`). Render `ContextNote` in a subtle lead callout above `SummaryHTML`, followed by
  `ExampleHTML` and the `Full glossary →` link.
- **No-JS fallback:** Inner terms render as `<a href="/docs/glossary?from=...#term-<slug>" data-term-drill="<slug>">`,
  so without JavaScript (or if `/docs/terms.json` fails) tapping navigates to the glossary anchor.
- **Cycle prevention:** When `app.js` swaps the body for a drilled slug, it maintains `stack = [{slug, title, html}]` on
  the `<details>` element, updates `[data-term-tip-back]` to `← <parent title>`, and unwraps any `[data-term-drill]`
  anchor whose slug is already in `stack` into plain `<span>` text. Re-clamp the card after every swap so taller or
  shorter inner entries stay inside the 360px viewport (`max-height: calc(100dvh - 1rem); overflow-y: auto`).
- **Dismissal:** Close open `details[data-term-tip][open]` on:
  1. Pointer tap/click outside the open `<details>` and its `[data-term-tip-body]`.
  2. Clicking `[data-term-tip-close]`.
  3. Pressing `Escape`.
  4. Scrolling the trigger completely outside the viewport (`rect.bottom < 0 || rect.top > window.innerHeight`). On
     close, restore the root body snapshot and clear the stack so reopening starts fresh.

## Verification

- Run `go generate ./... && golangci-lint run ./... && go test -short ./...` and `good-vibes check term-explainers`.
- **Unit tests (`internal/web/docs_test.go`):** Verify `annotateTerms` boundary handling (`+EV`, `de-vigged`,
  `fair odds`, `SGP tax`, `xYds`, `WOPR`), first-occurrence-per-block dedup, self-link exclusion, HTML escaping of
  `<script>` input, and zero matches on everyday words (`pace`, `hold`, `fair`, `line`, `push`). Verify `termTipContext`
  populates `ContextNote` for known keys and degrades cleanly for unknown keys.
- **Handler tests (`internal/web/docs_handlers_test.go`, `internal/web/engagement_test.go`):** Verify
  `GET /docs/terms.json` returns 200, `application/json`, cache header, valid entries with drill-links and no
  self-links, and passes engagement route/button guards.
- **Template & JS contract tests (`internal/web/static_test.go`, `internal/web/research_test.go`,
  `internal/web/copy_guard_test.go`):** Verify `Fair` in `research-preview-pricing` renders the in-context note, prose
  surfaces link curated jargon without nested `<details>`, glossary copy passes `TestTemplatesContainNoOneInCopy`, and
  `app.js` contains drill-in, back-stack, cycle-unwrap, tap-outside, and scroll-off dismissal hooks.
- **Manual phone check (360px viewport in dev/sandbox):** Open `Fair` beside `Fair -2.0%`, confirm context note leads,
  tap `vig` to drill in, confirm `← Fair odds` returns cleanly and `fair-odds` is not re-linkable inside the visited
  trail, and confirm tap-outside, `×`, `Escape`, and scrolling past the trigger all close cleanly with no clipping.

## Risks

- **False-positive auto-linking in prose:** Mitigated by keeping `AutoLink` strictly opt-in for unambiguous betting and
  stats terms and linking only the first hit per text block; caught by unit tests on everyday words.
- **Nested `<details>` or broken HTML:** Mitigated by running `annotateTerms` only on plain text fields (never raw HTML)
  and using `<a data-term-drill>` inside explainer bodies; caught by template render tests asserting no nested
  `<details>`.
- **Mobile viewport clipping or sticky popups:** Mitigated by viewport `max-height` scrolling, re-clamping after every
  drill-in swap, tap-outside dismissal, and scroll-off auto-close; verified with a manual 360px pass since Go tests do
  not run a live browser layout engine.
- **Unused `data-track` allowlist failure:** Mitigated by registering only the exact `data-track` names rendered in
  `web/templates/partials.html` (`term-back`, `term-close`), verified immediately by
  `TestTemplatesMarkEveryButtonAndSavingControl`.

## TODO

### Phase 1: Central term registry, context notes, and annotator

Complexity: medium (coordinates registry extensions, boundary-safe longest-first text matching with dual
inline/drill-link output, plain-English copy audit, and static JSON endpoint)

Risk: low (pure Go logic and a read-only static JSON route with full unit, handler, and guard test coverage)

- [ ] Extend `GlossaryEntry` and `TermTipView` in `internal/web/docs.go` and add `internal/web/terms.go` for optional
      named `Contexts` notes, the curated `AutoLink` allowlist of unambiguous terms, `termTipContext`, and deterministic
      `annotateTerms` (inline and drill-link modes, first-occurrence-per-block dedup, self-link exclusion, HTML
      escaping); audit existing `glossaryEntries` copy for plain English and percent-chance consistency, expose
      `termTipContext` and `annotateTerms` in `internal/web/render.go`, and add unit tests in
      `internal/web/docs_test.go`.
- [ ] Add `GET /docs/terms.json` in `internal/web/slips.go` and `internal/web/docs.go` serving the static pre-annotated
  term registry with cache headers and zero DB reads, add `/docs/terms.json` to `nonScreenRoutes` in
  `internal/web/engagement_test.go`, document the route in `docs/reference/routes.md`, and add handler tests in
  `internal/web/docs_handlers_test.go`.

### Phase 2: Drill-in explainer card and phone-friendly dismissal

Complexity: medium (coordinates server-rendered `term-tip` markup, Tailwind/CSS viewport clamping, engagement button
tracking, and client-side drill-in history, cycle guard, and dismissal state)

Risk: medium (touch ergonomics, focus movement, scroll-off dismissal, and 360px viewport clamping are only partially
covered by Go template and static JS tests)

- [ ] Update the `term-tip` partial in `web/templates/partials.html` and styles in `web/tailwind/input.css`
      (regenerating `web/static/app.css`) to render the compact header (`[data-term-tip-back]` and
      `[data-term-tip-close]` with registered `data-track` names in `internal/web/engagement.go`), lead-in `ContextNote`
      above `SummaryHTML`, annotated `[data-term-drill]` links, and scrollable viewport-clamped sizing; update
      `internal/web/docs_test.go`.
- [ ] Implement drill-in navigation and dismissal in `web/static/app.js`: lazy-fetch and cache `/docs/terms.json`,
      intercept `[data-term-drill]` clicks to swap the card body in place with a back stack and visited-slug cycle
      guard, re-clamp on swap, close on tap-outside, close button, `Escape`, or scroll-off, and reset to root content on
      close; add contract assertions in `internal/web/static_test.go`.

### Phase 3: Roll out in-context explainers and curated auto-linking

Complexity: low (applies established `termTipContext` and `annotateTerms` helpers to targeted template prose slots with
clear render assertions)

Risk: medium (applying auto-linking to live research, analyzer, and docs prose could create unexpected underlines or
nested markup if applied outside plain-text slots)

- [ ] Wire `termTipContext` onto compact badges where in-context meaning differs (starting with `Fair` in
      `research-preview-pricing` and `SGP tax` notes in `web/templates/partials.html`), and apply `annotateTerms` to
      safe plain-text prose surfaces in `web/templates/partials.html` and `web/templates/docs.html` (research preview
      thesis, analyzer explanation lines, `/docs` overview/FAQ, and `/docs/glossary` definitions), updating
      `docs/concepts/docs-hub.md` and adding render/handler tests in `internal/web/research_test.go` and
      `internal/web/docs_handlers_test.go` confirming linked jargon, no nested `<details>`, and untouched everyday
      words.
