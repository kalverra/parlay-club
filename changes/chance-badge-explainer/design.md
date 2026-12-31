# Design: Explain percent chance badges

## Key decisions

**Approach:** extend the term explainer card that already ships instead of building a popup. One new partial turns a Hit
chance badge into the existing standalone trigger, an `<a data-term-drill>` that opens the shared card anchored to the
badge, with two additions: the card can show the context note for the badge's kind, and it can carry one extra link.
Badges inside an acting control stay plain spans. Badges that already open a receipt keep the receipt and gain a
plain-language lead and the calibration link inside it. Ruled out: a new popup component, a `details` trigger for badges
(not valid inside a paragraph and a second disclosure inside existing ones), a client-only guard as the rule, and
per-screen copy.

**Touches:** `glossaryEntries`, `TermTipView`, and `term_tip.html`; a new explain-trigger partial and the Hit chance
call sites in `web/templates/partials.html`, `pickem.html`, `record_parts.html`, `recap.html`, `market_eval.html`,
`bankroll.html`, `week.html`, `media.html`, `research_bet.html`, `slip.html`, and `live.html`; the standalone card code
in `web/static/app.js`; a trigger style in `web/tailwind/input.css`; tests in `internal/web`. Must not change: analyzer
math and copy, what the existing receipts show, the existing registry entries, the `price-chance` pair's aria label and
`data-live-key` behavior, live chance updates, and the price tag explainer (its own change).

**Done when:**

- Tapping a Hit chance badge that sits outside any acting control opens the shared card with a plain meaning for that
  badge's kind, and a "See how accurate these chances are" link that returns to the screen the person came from.
- A badge inside a pick cell, a leg row, a form control, the builder bar, a link, or another disclosure does nothing on
  its own, and the tap does what the control does.
- A receipt keeps its source label, payout share, and payout multiple, and gains the lead link and the calibration link.
- One card is open at a time. It clamps inside a 360px viewport, and closes on tap outside, `Escape`, the close control,
  another badge, scroll-off, and an HTMX swap.
- With no script the badge's tap lands on the glossary entry, and with the registry fetch failing it lands there too.

## Context

The app already has one explainer card for terms, decided in the term explainer ADR. Inline cards are
`details[data-term-tip]` with a pre-rendered body that holds a title, an optional context note, a summary, an example, a
glossary link, back and close controls, and drill links. Bare `<a data-term-drill>` anchors anywhere else open a
standalone card: `openStandaloneTermTip` fetches `/docs/terms.json` once, builds the card with
`createStandaloneTermTip`, anchors it to the link, and shows it through a manual popover. `positionTermTipBody` measures
the anchor and clamps the card inside the viewport, flipping above when there is no room below. Delegated listeners
close cards on a tap outside, `Escape`, the close control, another trigger, and scroll-off. `rewriteTermHrefs` adds the
current screen as `?from=` to every `/docs/` link in a card. Three things the badges need are missing:
`termTipStateFromEntry` sets the context note to null for standalone cards, the card has no slot for a link beyond the
glossary, and nothing closes a card whose trigger an HTMX swap removes.

Hit chance reaches the page in four shapes. `price-chance` is a span holding the chance text beside the price, with an
aria label on the pair and an optional `data-live-key` on the price. `hit-chance-pill` is a tinted pill span, used
inline on pick cell bodies. `leg-review-pills` renders the chance as a `details` whose summary is the pill and whose
content is the receipt with source label, payout share, and payout multiple. Live screens use `leg-live-review-pills`,
which wraps only the Price tag pill.

Which shapes sit inside an acting control is a property of the call site, not the template. `rg 'price-chance'` and
`rg 'hit-chance-pill'` find roughly fifty sites. The ones inside an acting control are pick cells (a submit button in an
add, swap, or remove form), game-props quick-add buttons, game card links that carry price-tag counts, export links,
universal search result links, the Versus ticket summary, Pick-Em cards and the Pick-Em-to-slip label, the research
book-prices summary, and Record Book and recap rows that wrap a whole row in a link. Everything else is free: slip rows
and their receipts, research bet details, the market eval page, bankroll rows, week and recap lines that are not links,
the split-line comparison, and live chances that are not inside a card. One pre-existing exception sits on a best-fit
card, where a fit tag's term card is nested inside the card's control; this change does not touch it, and its guard
covers only the chance triggers it adds.

The glossary has 43 entries and none for Hit chance or a combined chance. `GlossaryEntry` already holds `Contexts`, a
map from a spot name to a lead note, and `/docs/terms.json` ships those notes, so the copy exists in one place for both
the server and the card.

## Approach

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    FREE["Free badge<br/>plain span"] -->|tap| NOTHING["Nothing, or the card's own link"]
    RECEIPT["Receipt badge<br/>details summary"] -->|tap| RCPT["Source, payout share,<br/>payout multiple"]
    INSIDE["Badge inside a<br/>button, link, or summary"] -->|tap| ACT["The control's action"]
    DRILL["Bare data-term-drill"] --> STD["Standalone card<br/>no context note, glossary link only"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    FREE2["Free badge"] -->|"anchor trigger (new)"| CARD["Shared card<br/>plain meaning<br/>calibration link (new)"]
    RECEIPT2["Receipt badge"] --> RCPT2["Existing receipt<br/>+ lead link + calibration link (new)"]
    INSIDE2["Badge inside an acting control"] -->|tap| ACT2["The control's action (unchanged)"]
    CARD --> GUARD["Client guard: acting ancestor<br/>means no card (new)"]
    GUARD -.->|"backstop only"| INSIDE2
    REG["Glossary registry<br/>hit-chance, combined chance<br/>context notes (new)"] --> CARD
    REG --> RCPT2
  end
```

### Registry copy

Two entries join `glossaryEntries`, with context notes for each kind of badge:

| Slug | Term | Context keys |
| --- | --- | --- |
| `hit-chance` | Hit chance | `leg`, `leg-implied`, `live` |
| `combined-chance` | Combined chance | `combined`, `combined-implied` |

`hit-chance` explains the fair chance behind a leg's price and that it falls back to the price's implied chance when no
fair reference exists. `combined-chance` explains that every leg has to land and that the ticket's chance is the product
of the legs'. The implied keys say the percent comes from the price alone. A historical badge uses the general entry.
`live` says the number follows the game as it plays. Every example shows a percent, no entry promises an edge, and
neither entry gets an `AutoLink` phrase, so the annotator leaves the words alone. The existing registry tests cover slug
uniqueness, the anchor, and the terms payload.

### The card gains two things

`TermTipView` gains `Links []TermTipLink` with a label and an href, and `term_tip.html` renders them above the glossary
link. The standalone path carries the same two pieces on the trigger:

```html
<a class="ui-badge ui-badge--pill chance-2" data-chance-explain
   data-term-drill="hit-chance" data-term-drill-context="leg"
   data-term-drill-link="See how accurate these chances are" data-term-drill-href="/docs/market-eval"
   href="/docs/glossary?from=%2Fslips%2F7#term-hit-chance">52%</a>
```

`openStandaloneTermTip` reads the context key and looks it up in the entry's `contexts` from `/docs/terms.json`, which
the payload already includes, and reads the link label and href from the anchor to add one link to the card.
`rewriteTermHrefs` already gives that link the return path, because it starts with `/docs/`. The link's href for each
kind:

| Kind | Link |
| --- | --- |
| pre-game leg, combined, historical | `/docs/market-eval` |
| live | `/docs#sys-live` |

The slot for the context note already exists in the standalone card's markup; only its content was hard-coded to null.

The standalone card closes on `htmx:beforeSwap`, so a tray, dock, or panel refresh cannot leave a card pointing at a
trigger that no longer exists.

### The rule: an action wins the tap

Two layers enforce it.

**Server (the rule).** Call sites decide. A free badge renders through the new explain trigger; a badge inside an acting
control keeps the plain `price-chance` or `hit-chance-pill` template it renders today. A page-render guard parses each
fixture page and fails when a trigger with `data-chance-explain` sits inside a `button`, an `a[href]`, a `summary`, a
`label`, a form control, or an existing `details[data-term-tip]`. The fit-tag card described in Context carries no
`data-chance-explain`, so the guard does not flag it.

**Client (the backstop).** When a trigger is clicked, the handler asks whether the anchor has an acting ancestor with
`parentElement.closest("button, a[href], summary, label, input, select, textarea, details[data-term-tip]")`. If it does,
the handler returns without preventing the default and without opening a card, so the control receives the tap. This
makes a future call site that forgets the rule harmless instead of a swallowed tap.

### Where triggers go

`price-chance` keeps its outer span, aria label, and price markup; the trigger wraps only the existing chance span, so
the chance keeps its `ChanceClass` and the price keeps `data-live-key`. `hit-chance-pill` free sites become the trigger.
Ticket-level chances use `combined-chance` with `combined` or `combined-implied` from the view's `Implied` flag, and the
calibration link. Receipts keep their disclosure and gain, inside `data-chance-receipt`, a lead drill link to the
matching entry and a plain link to the calibration page. The trays and slips where `leg-review-pills` renders are
unchanged in structure.

The builder redesign makes its bar and its sheet rows acting controls, so its pills and tile percents stay plain and its
row detail inherits the receipt with the lead and calibration links. Either change can land first.

## Verification

Unit and template tests:

- The new registry entries are present with every context key, unique slugs, non-empty summaries, and no `AutoLink`
  phrase; `/docs/terms.json` carries their contexts.
- `term_tip.html` renders an extra link when the view has one and stays byte-identical when it does not.
- The explain trigger renders the anchor, both data attributes, the kind's link, and a glossary `href` with the return
  path for every kind, and falls back to a plain span for an unknown slug or an empty chance.
- A kind table test asserts each kind maps to the link above, so a live badge never gets the calibration link.

Page-render guard, over fixtures for the pick board, the slip hub, build bet, research, Record Book, recap, market eval,
bankroll, week, Pick-Em, search, export, share, and live:

- No `data-chance-explain` anchor sits inside an acting control.
- Each free surface in the list has at least one trigger, so the guard cannot pass by removing them.
- Receipt fixtures still show source label, payout share, and payout multiple, plus the new lead and calibration links.

Static tests on `app.js`:

- The standalone path reads `data-term-drill-context` and the link attributes, and the rendered card carries both.
- The guard selector list is present and the guarded branch returns before any prevent-default.
- A `htmx:beforeSwap` listener closes standalone cards.

One line for the standard checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`.

Manual pass at 360px in two themes: open a free badge on the slip hub, a research page, Record Book, and the market eval
page and follow the calibration link back; tap a pick cell, a search result, a Pick-Em card, and the Versus ticket
summary and confirm each still acts with no card; open a receipt and follow the lead; open one card inside a scrollable
card near the viewport edge and confirm it clamps; close by outside tap, `Escape`, close control, scroll, another badge,
and a tray refresh; load with script disabled and confirm the badge goes to the glossary.

## Risks

- **A trigger steals or blocks a real tap.** The render guard is the rule and the client guard the backstop; a new
  surface covered by no fixture is the gap, so new fixture pages need the guard test too.
- **The chance span's accessible name changes.** The pair keeps its aria label, but the chance inside becomes a link
  with its own name. A screen-reader pass is manual; if it reads twice, the trigger takes its own `aria-label` and the
  outer span drops its chance text.
- **Layout shifts where the chance becomes an anchor.** An anchor inside a baseline-aligned flex row can change spacing;
  the trigger style sets no margin and inherits the pill classes, and the page-render tests compare markup rather than
  layout, so the manual pass covers it.
- **A card left behind by a swap.** Closing on `htmx:beforeSwap` handles the common refreshes; an SSE-triggered refetch
  goes through the same HTMX event.
- **Copy drift.** The lead notes live only in the registry; a test asserts each context key exists, and the card reads
  the same payload the glossary page renders.
- **Failing to read as "the app says you will win."** Copy says what the percent is, never what will happen, and the
  calibration link is the evidence, not a promise.

## TODO

### Phase 1: A card that knows its context and carries a link

Complexity: medium (touches the registry, the shared card template, and two standalone-card functions that several
surfaces already depend on)

Risk: low (additive slots on a card whose markup and behavior stay the same, covered by template and static tests)

- [x] Add the `hit-chance` and `combined-chance` registry entries with their context notes and no auto-link phrases,
      extend `TermTipView` with a links field, render it in `term_tip.html`, and cover both with registry and template
      tests.
- [x] Read `data-term-drill-context` and the link attributes in `openStandaloneTermTip`, fill the standalone card's
  context note and extra link, add link rewriting, and close standalone cards on `htmx:beforeSwap`.
- [x] Add the client guard for an acting ancestor ahead of any prevent-default, assert the script contract in
  `static_test.go`, and add the trigger's style to `input.css`.

### Phase 2: Free badges explain themselves

Complexity: medium (one new partial applied across many existing call sites, each with its own kind and return path)

Risk: medium (every number on every surface changes shape, and the guard test plus fixtures, not a browser, catch a
wrong placement)

- [x] Add the explain-trigger partial and the kind table, wrap the chance span at free `price-chance` and
  `hit-chance-pill` sites with the right kind, and leave every site inside an acting control untouched.
- [x] Add the lead drill link and the calibration link inside `data-chance-receipt`, keeping source label, payout share,
      and payout multiple.
- [x] Add the page-render guard over the fixture list with a per-surface presence assertion, and update the docs
  paragraphs in `docs/concepts/analyzer.md` and `docs/reference/routes.md` that describe what a chance badge does.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
