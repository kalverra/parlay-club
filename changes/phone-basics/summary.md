---
slug: phone-basics
run: 20261229-014107-phone-basics
outcome: done
generated: 2026-12-29T02:00:34Z
---

# Run summary: phone-basics

## Outcome

- Status: done
- Branch: phone-basics
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 7
- Duration: 17m34s
- Cost: $—
- Fresh input tokens: 1423027
- Cache read tokens: 14517523
- Cache write tokens: 0
- Output tokens: 113902

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 9004005 | $— |
| gemini-4-neon-medium | 7050447 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m31s | 60% |
| Gate checks | 1m23s | 8% |
| Review | 3m16s | 19% |
| Other | 2m24s | 14% |

## Phases

### Phase 1: Say when a tap fails

Tasks:

- [x] Handle every failed tap in the shared handler, with the timeout, the toast inside sheets, theme colors, and the opt-out. Describe the messages in `docs/reference/routes.md` under Responses.
- [x] Let a failed disclosure load again on the next tap.

Phase totals: 2 checkpoints, 3m36s, $—, 2835183 input / 29944 output / 2619252 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Handle every failed tap in the shared handler, with the timeout, the toast inside…

- Moved the user-trigger allowlist out of client timing into shared `userRequestTriggers`, `isUserGetRequest`, and `isUserTapOrWrite` helpers in `web/static/app.js`.
- Added a shared `handleFailedTap` handler for `htmx:responseError`, `htmx:sendError`, and `htmx:timeout` that skips `pagehide`-closing requests, background refreshes, and `[data-own-error]` subtrees, shows 409/422 messages in `[data-form-error]` or a toast, and maps other failures, connection errors, and timeouts to the planned copy.
- Set `<meta name="htmx-config" content='{"timeout":30000}'>` in `web/templates/layout.html` and added `data-own-error` to `#bug-report-form` (`web/templates/partials.html`) and Record Book lazy sections (`web/templates/record_parts.html`).
- Updated `showToast` to replace any existing `#app-toast`, append inside the topmost open `dialog[open]` (falling back to `document.body`), use `role="alert"`, and use `border-danger bg-danger-soft text-danger-ink`.
- Updated `internal/web/static_test.go` for the shared helper and new failed-tap/toast contract, and documented the messages under `### Failed taps` in `docs/reference/routes.md`.

### Task 2: Let a failed disclosure load again on the next tap.

- Replaced `hx-trigger="click once"` with `hx-trigger="click"` and `data-load-once` on all six non-Record-Book disclosures in `web/templates/partials.html` (leaving `web/templates/record_parts.html` unchanged since it has its own retry UI and `data-own-error`).
- Added `loadOnceTarget`, `htmx:beforeRequest`, `htmx:afterRequest`, and `resetFailedDisclosure` listeners in `web/static/app.js` so `data-load-once` disclosures retry on the next tap until a request succeeds, close back up on failure (clearing stuck loading states), and stop sending requests after success.
- Updated the two `hx-trigger="click once"` assertions in `internal/web/research_test.go` to check `hx-trigger="click"` and `data-load-once`, and asserted `hx-trigger="click once"` is absent.
- Added `TestAppJSRetriesFailedLoadOnceDisclosures` in `internal/web/static_test.go` covering the JS handler, all six disclosures in `partials.html`, and the untouched Record Book disclosure.

### Phase 2: Serve the fonts

Tasks:

- [x] Add the font files, licenses, and font rules, remove the Google links, and test both the page and the total size. Update the Themes section in `docs/reference/routes.md`.

Phase totals: 1 checkpoints, 1m7s, $—, 701920 input / 10403 output / 618955 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the font files, licenses, and font rules, remove the Google links, and test both…

- Added the six Latin `.woff2` font files (82,232 bytes total) with versioned filenames directly in `web/static/`: Barlow Condensed 600 and 700 (`v13`), IBM Plex Mono 400, 500, and 600 (`v23`), and Space Grotesk 500–700 (`v22`).
- Added the three OFL license files beside the fonts (`barlow-condensed-OFL.txt`, `ibm-plex-mono-OFL.txt`, `space-grotesk-OFL.txt`).
- Declared all six `@font-face` rules with `font-display: swap` and the Latin `unicode-range` in `web/tailwind/input.css`, regenerated `web/static/app.css` via `good-vibes verify generate`, and removed the three Google Fonts `<link>` tags from `web/templates/layout.html`.
- Added `TestStaticHostsFontsUnder100KB` and `TestTemplatesDoNotReferenceGoogleFonts` in `internal/web/static_test.go`.
- Documented the self-hosted font files and licenses under Themes in `docs/reference/routes.md`.

### Phase 3: Lighten Research

Tasks:

- [x] Strip indentation when templates load, and fix tests that matched it.
- [x] Show 20 cards at a time and list only players with lines, with the 150 KB test. Update the explorer parameters in `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 3m26s, $—, 2205331 input / 18399 output / 2028262 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Strip indentation when templates load, and fix tests that matched it.

- Added `parseFiles` and `stripTemplateIndent` in `internal/web/render.go` and switched both `RenderPartial` and `Renderer.parse` to use them.
- `parseFiles` names each parsed template with `path.Base(file)` to match `template.ParseFS` error reporting.
- `stripTemplateIndent` replaces a newline followed by spaces or tabs with the newline alone, preserving line numbers, inline spacing, and interpolated data.
- Added `TestRendererStripsIndentationPreservingLinesAndData` and `TestRendererKeepsTemplateErrorLineNumbers` in `internal/web/render_test.go`.
- Updated the three existing tests that matched stripped leading spaces in `internal/web/versus_revealed_test.go`, `internal/web/slips_test.go`, and `internal/web/pick_test.go`.

### Task 5: Show 20 cards at a time and list only players with lines, with the 150 KB test. Update…

- Lowered `board.DefaultExploreLimit` from `50` to `20` in `internal/board/explorer.go` so Research loads 20 cards at a time and "Show more" advances by 20 while keeping the default limit out of pushed URLs.
- Updated `buildExplore` and `researchPlayerOptions` in `internal/web/research.go` to resolve legacy `?player=` names against the full roster, build the board with the full roster, and then filter the player `<select>` to players with a line this week plus the selected player.
- Added `TestResearchExploreLimitPlayersAndSizeCap` in `internal/web/research_test.go` covering the 20-card default, `Show more` pagination, explicit `?limit=`, omitted default `limit` in `HX-Push-Url`, roster-only player filtering with selected/`?player=` preservation, and the 150 KB HTML cap across 800 rostered players and 60 dual-book props.
- Updated `TestResearchPage` in `internal/web/research_test.go` to expect a roster-only player without lines to be omitted from the initial `/research` page.
- Updated the `limit` parameter row in `docs/reference/routes.md` from 50 to 20.

### Phase 4: Raise the text floor

Tasks:

- [x] Add `text-2xs`, convert every small size, fix the chart labels and bottom tabs, add the floor test, and note the floor beside the theme tokens in `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 8m56s, $—, 10043332 input / 52031 output / 9132909 cache read / 0 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `text-2xs`, convert every small size, fix the chart labels and bottom tabs, add the…

- Added `--text-2xs: 0.6875rem` (11px, `0.9375rem` line-height) to `@theme` in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Converted all 420 `text-[8px]`, `text-[9px]`, `text-[10px]`, and `text-[11px]` classes across 19 templates in `web/templates/` (394 to `text-2xs`, and 26 lines, prices, Hit chance, and SVG chart `<text>` elements to `text-xs`), and updated the bottom nav in `web/templates/layout.html` to `text-2xs`.
- Updated SVG chart labels in `record_parts.html`, `record_group.html`, and `market_eval.html` to `text-xs` (12 SVG units) and shortened colliding labels (`Bailout`, `Donation`, `Low`/`B/C 73`/`High`, `Implied % (Longshots ↔ Chalk)`, `Expected hit %`).
- Shortened the bottom bar label for `TabRecord` in `internal/web/page.go` from `Record Book` to `Record` (keeping the `Record Book` page title) and updated `page_test.go`, `layout_test.go`, and `home_test.go`.
- Added `TestMinimumTextSizeFloor` in `internal/web/static_test.go` and documented the 11px floor and `Record` tab label in `docs/reference/routes.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
