---
slug: chance-badge-explainer
run: 20261231-003749-chance-badge-explainer
outcome: done
generated: 2026-12-31T01:36:52Z
---

# Run summary: chance-badge-explainer

## Outcome

- Status: done
- Branch: chance-badge-explainer
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 9
- Duration: 56m10s
- Cost: $3.53
- Fresh input tokens: 3558893
- Cache read tokens: 84302806
- Cache write tokens: 0
- Output tokens: 437390

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 32924927 | $2.81 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 55374162 | $0.72 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 38m30s | 64% |
| Worker commands | 3m50s | 6% |
| Gate checks | 2m15s | 4% |
| Review | 15m13s | 25% |
| Overlap | 3m39s | 6% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race ./internal/web -run 'TestChance` | test | 1 | 27s |
| `good-vibes verify test` | other | 2 | 22s |
| `good-vibes verify lint` | other | 2 | 20s |
| `go test -short ./...` | test | 2 | 18s |
| `go test ./... -count=1` | test | 1 | 12s |

Duplicate work:

- `go test -short ./...`: 2 runs, 18s; the gate ran `test` 9 times, 1m18s.
## Phases

### Phase 1: A card that knows its context and carries a link

Tasks:

- [x] Add the `hit-chance` and `combined-chance` registry entries with their context notes and no auto-link phrases, extend `TermTipView` with a links field, render it in `term_tip.html`, and cover both with registry and template tests.
- [x] Read `data-term-drill-context` and the link attributes in `openStandaloneTermTip`, fill the standalone card's context note and extra link, add link rewriting, and close standalone cards on `htmx:beforeSwap`.
- [x] Add the client guard for an acting ancestor ahead of any prevent-default, assert the script contract in `static_test.go`, and add the trigger's style to `input.css`.

Phase totals: 3 checkpoints, 6m52s, $0.09, 3827369 input / 39751 output / 3431402 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Free badges explain themselves

Tasks:

- [x] Add the explain-trigger partial and the kind table, wrap the chance span at free `price-chance` and `hit-chance-pill` sites with the right kind, and leave every site inside an acting control untouched.
- [x] Add the lead drill link and the calibration link inside `data-chance-receipt`, keeping source label, payout share, and payout multiple.
- [x] Add the page-render guard over the fixture list with a per-surface presence assertion, and update the docs paragraphs in `docs/concepts/analyzer.md` and `docs/reference/routes.md` that describe what a chance badge does.

Phase totals: 6 checkpoints, 48m53s, $3.44, 83847440 input / 395118 output / 80709724 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, phase-2-review-2, phase-2-review-3, final Review fixes: 2 Integration checks: 0

#### Done

### Task 4: Add the explain-trigger partial and the kind table, wrap the chance span at free…

- Added the `chance-explain` explain-trigger partial and the six-kind table (`leg`, `leg-implied`, `live`, `combined`, `combined-implied`, `historical`) with glossary entry, context note, and calibration or live-docs link lookup.
- `price-chance` now wraps only the chance span in the trigger when a free call site marks its kind, keeping the outer span, aria label, `ChanceClass`, and price `data-live-key`; free `hit-chance-pill` sites use `hit-chance-pill-explain`.
- Wrapped free Hit chance call sites across the slip, pick, tray, featured shelf, highlights, Record Book, recap, market eval, bankroll, week, research, live, and share templates, while leaving badges inside acting controls untouched and receipts unchanged.
- Added `From` return paths for movement and split-line triggers, including a `PlainChance` opt-out for split-line badges rendered inside game card links.
- Added unit tests for the kind table, trigger markup and fallbacks, wrapped `price-chance`, and the pill explain trigger.

### Task 5: Add the lead drill link and the calibration link inside `data-chance-receipt`, keeping…

- `leg-review-pills` receipts now render, inside `data-chance-receipt`, a lead drill link ("What hit chance means") to the matching glossary entry with the kind's context note and calibration link, plus a plain "See how accurate these chances are" link to the calibration page. The source label, summary, payout share, and payout multiple stay intact.
- Added `explainHitChanceReceipt` and `chanceExplainLinkHref` in `internal/web/chance_explain.go` to build both links from the shared kind table and to place `?from=` before any fragment.
- Added template tests for fair and implied receipts, receipts with no return path, and empty chances, plus a unit test for return-path placement on a fragment link.

### Task 6: Add the page-render guard over the fixture list with a per-surface presence assertion…

- Added `TestChanceExplainBadgesNeverNestInsideActingControls` in `internal/web/chance_badge_guard_test.go`, rendering fixtures for the pick board, build, slip hub, build bet, research, Record Book, recap, market eval, bankroll, week, Pick-Em, search, export, share, and live.
- The guard parses rendered HTML and fails when a `data-chance-explain` anchor sits inside a button, `a[href]`, summary, label, form control, or existing `details[data-term-tip]`, while asserting each free surface still renders at least one trigger and receipt fixtures keep their source label, payout share, payout multiple, lead drill link, and calibration link.
- Added `TestChanceExplainBadgeGuardFlagsActingAncestors` to prove the scanner catches every forbidden ancestor and allows free badges and disclosure bodies.
- Updated `docs/concepts/analyzer.md` and `docs/reference/routes.md` to describe free badge term cards, acting-control fallback, and the receipt lead and calibration links.

### Phase review fix

- `[data-chance-explain]` now inherits color and font weight, so free pill triggers keep their chance-band ink instead of taking the unlayered drill-link accent color.
- `SlipPage.From` carries the return path for a slip render: `/slips/{id}` on the authenticated page and `/s/{token}` on the public share page, used by share-view chance triggers, autopsy links, leg review links, split-line links, and line-movement links.
- `versus-board` now receives `From` in its dict and uses it for all five free chance triggers, so revealed versus shares return public viewers to `/s/{token}` instead of the private slip.
- `live-panel` chance triggers return to `/live`, and `GamePropsView.From` uses `pickFromURL` when the props view carries a slip and `/build/games/{id}` otherwise.
- `docs/concepts/analyzer.md` now says "Every free chance badge explains itself."

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
