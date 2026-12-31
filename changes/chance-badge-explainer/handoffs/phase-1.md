# Phase 1: Phase 1: A card that knows its context and carries a link

## Done

### Task 1: Add the `hit-chance` and `combined-chance` registry entries with their context notes…

- Added the `hit-chance` and `combined-chance` glossary entries with `leg`, `leg-implied`, `live`, `combined`, and `combined-implied` context notes, percent examples, and no `AutoLink` phrases.
- Added `TermTipLink` and `TermTipView.Links`, and rendered extra links in `term_tip.html` above the glossary link while leaving cards without links byte-identical.
- Added registry and template tests, plus `/docs/terms.json` context assertions and updated the glossary term counts from 43 to 45.

### Task 2: Read `data-term-drill-context` and the link attributes in `openStandaloneTermTip`, fill…

- `openStandaloneTermTip` reads `data-term-drill-context`, `data-term-drill-link`, and `data-term-drill-href`, builds the root card state with the matching entry context note and one extra link, and renders both in the floating card.
- `renderTermTipState` renders extra links as `[data-term-tip-link]` above the glossary link, removes them when a drill state has none, skips them when locating the glossary link, and rewrites their hrefs with the current screen.
- `termHrefWithFrom` now also matches `/docs` itself so `/docs#sys-live` gets the return path, not only `/docs/...` links.
- A new `htmx:beforeSwap` listener closes floating standalone cards before a swap can detach their trigger.
- Static tests cover the context and link attributes, extra-link rendering and rewriting, `/docs` return paths, and the `htmx:beforeSwap` close listener.

### Task 3: Add the client guard for an acting ancestor ahead of any prevent-default, assert the…

- The term explainer click handler now checks a standalone trigger's parent for an acting ancestor (`button, a[href], summary, label, input, select, textarea, details[data-term-tip]`) and returns before `preventDefault()` or opening a card when one matches.
- Added the `[data-chance-explain]` trigger style to `web/tailwind/input.css`, keeping pill colors and spacing with no margin, removing the anchor underline, and adding a focus ring; regenerated `web/static/app.css`.
- Added `TestAppJSGuardsStandaloneTermTipsInsideActingControls` to assert the guard selector list, that the guard returns before any prevent-default, and that the compiled CSS carries the trigger style.

## Deviations

### Task 1

- The design's context says the glossary has 43 entries; adding the two new entries makes 45, so the existing glossary count assertions in `docs_handlers_test.go` were updated to 45.

### Task 2

- The design said `rewriteTermHrefs` already gives the extra link a return path because it starts with `/docs/`, but the live link target `/docs#sys-live` has pathname `/docs`, not `/docs/`. `termHrefWithFrom` now accepts the exact `/docs` pathname as well as `/docs/` children.

## Open issues

None.

## Next-phase notes

### Task 1

- The standalone card path in Task 2 will need to build `TermTipLink` content from the trigger's data attributes; `term_tip.html` currently renders `Links` as plain anchors inside the card body.
- The new entries deliberately have no `AutoLink` phrases, so annotating prose will not pick up "hit chance" or "combined chance" on its own.

### Task 2

- Task 3's client guard is still open; this task only added the standalone path and swap close behavior.
- Task 4 triggers should supply raw `/docs/...` or `/docs#sys-live` hrefs in `data-term-drill-href` and matching keys in `data-term-drill-context` (`leg`, `leg-implied`, `live`, `combined`, `combined-implied`); the card adds the current screen's `?from=` during render.
- Drilling from a standalone badge card to another term clears the badge context note and extra link, and Back restores the root state with both.

### Task 3

- Task 4's explain trigger should carry `data-chance-explain` and the standard pill classes (`ui-badge ui-badge--pill chance-N`) so it picks up the shared style.
- The client guard runs only on the standalone path (no enclosing `details[data-term-tip]`), so inline card drill links still work as before.

## Files touched

- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/term_tip.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate reused, changed: web/static/app.css, mod 0s, lint 5s, test 7s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
