# Close-out

## Overview

Free Hit chance badges now open the shared term explainer card with a plain meaning for their kind and a calibration
(or live-docs) link, while badges inside acting controls still give the tap to the control and receipts gain the same
two links.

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
    FREE2["Free badge"] -->|"anchor trigger with kind and link"| CARD["Shared term card<br/>plain meaning for kind<br/>calibration or live-docs link"]
    RECEIPT2["Receipt badge"] --> RCPT2["Existing receipt<br/>+ lead drill link<br/>+ calibration link"]
    INSIDE2["Badge inside an acting control"] -->|tap| ACT2["The control's action (unchanged)"]
    CARD --> GUARD["Client guard: acting ancestor<br/>prevents navigation, opens no card"]
    GUARD -.->|"backstop only"| INSIDE2
    REG["Glossary registry<br/>hit-chance, combined-chance<br/>context notes"] --> CARD
    REG --> RCPT2
    CARD -->|htmx:beforeSwap| SWAP["Floating card closes"]
  end
```

## Consequences

- **Easier:** Every free Hit chance badge answers "52% of what?" and "How accurate are these?" in one tap, with the
  same card, copy, and close behavior everywhere. Combined, implied, historical, and live chances all get a plain
  meaning and a path to the evidence instead of dead-ending.
- **Easier:** Copy lives once in the glossary registry (`hit-chance`, `combined-chance`, with `leg`, `leg-implied`,
  `live`, `combined`, and `combined-implied` context notes), so the card, the glossary page, and receipts read the same
  words.
- **Easier:** A served page guard and a client backstop keep the action-wins rule: the server decides which call sites
  get a trigger, and the client refuses to open a card when a trigger ends up inside a control.
- **Harder:** Chance badges are no longer uniform markup. Call sites choose a kind, and shared partials such as
  split-line badges need an opt-out when they render inside a link.
- **Harder:** Return paths now have to be threaded per surface. Public shares, live panels, and game props each pass
  their own `From`, and the pick board's starter shelf needed a return URL separate from its form marker.
- **Revisit:** The manual 360px two-theme and screen-reader pass is still the only check for clamping, layout shifts,
  and the chance link's accessible name; markup tests cover placement, not pixels or speech.
- **Revisit:** The pre-existing nested term card on the best-fit card (a fit tag inside the card's control) was left
  alone and is outside the chance-trigger guard.

## Alternatives considered

- **Build a new popup component.** Rejected: the app already had a shared term card with anchoring, viewport clamping,
  tap-outside/`Escape`/close handling, and return-path rewriting. Extending it with a context note and one extra link
  beat duplicating that behavior on every screen.
- **Use a `details` trigger for badges.** Rejected: `details` is not valid inside a paragraph and would nest a second
  disclosure inside existing receipt disclosures.
- **Make the client guard the rule.** Rejected: the server call site is the reliable rule; the client check is only a
  backstop so a future mistaken call site passes the tap through instead of swallowing it.
- **Write per-screen popup copy.** Rejected: copy and behavior drift as new badges appear. Context notes in the
  glossary registry keep one source for all surfaces.
- **Only add the calibration link to existing receipts.** Rejected: pick cells, combined chances, and historical
  badges would remain dead ends, and people would still have to learn which screens respond to a tap.
- **Send every badge to the glossary.** Rejected: a flat definition does not explain a combined chance or an implied
  fallback, and it hides the calibration evidence people are asking about.

## Implementation notes

- The design assumed `rewriteTermHrefs` would add the return path to any `/docs/` link, but the live target
  `/docs#sys-live` has pathname `/docs`, not `/docs/`. `termHrefWithFrom` now matches the exact `/docs` path too.
- The client backstop must call `preventDefault()` before returning. Without it, the trigger's own glossary link still
  navigated alongside the acting control.
- The shared split-line badge renders both in free comparison rows and inside the pick board's game card link, so it
  gained a `PlainChance` opt-out to stay plain inside the link.
- Return paths are not derivable from one place: authenticated slips use `/slips/{id}`, public shares and the Versus
  board use `/s/{token}`, live uses `/live`, and game props use the pick-board URL or `/build/games/{id}`. The pick
  board's starter shelf also needed `ReturnURL` separate from the batch-add form's `From` marker.
- The unlayered drill accent rule stripped the chance-band ink and weight from pill triggers. Scoping that accent to
  `:not([data-chance-explain])` keeps free badges looking like chance pills.
- Limits a maintainer will hit: price pairs with no visible chance (`withoutChance`, the hidden best-fit price pair,
  and live-progress rows that show price only) stay plain because there is nothing to tap; the two new glossary entries
  have no `AutoLink` phrases, so prose annotating "hit chance" or "combined chance" will not link on its own; and the
  page-render guard only covers the fixtures it lists, so a new surface with chance badges is unguarded until it joins
  the table. The glossary now has 45 entries.

## Follow-ups

- Do a manual 360px pass in both themes (slip hub, research, Record Book, market eval, pick cell, search result,
  Pick-Em card, Versus summary, receipt lead, viewport-edge clamp, all close paths, script-disabled glossary fallback)
  and a screen-reader check of the chance link inside a price-chance pair; give the trigger its own `aria-label` and
  drop the outer chance text if the value is read twice.
- Give live-progress rows a chance explain path if their price-only fallback should explain the live chance, or
  confirm that hiding the chance there is intended.
- Add fixtures to `internal/web/chance_badge_guard_test.go` whenever a new surface starts rendering chance badges, so
  the no-nesting and per-surface presence checks keep covering the app.
