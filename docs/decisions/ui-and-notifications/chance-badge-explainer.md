---
id: adr-chance-badge-explainer
title: Explain percent chance badges
type: decision
summary: Tapping a Hit chance percent badge that is not part of an action opens one shared plain-language explainer that links to the market-wide calibration page.
area: ui-and-notifications
touched:
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - analyzer
    - docs-hub
    - routes
closed: "2026-12-31"
---

# Explain percent chance badges

## Context

Percent chance badges are now everywhere in the app: on pick board cells, the pick tray, slip rows, the dock, research
cards, featured shelves, Live, the Record Book, and recap cards. They are the main way a person reads a bet before
placing it, but what a badge does when tapped changes from screen to screen.

Some slip, tray, and research badges open a receipt with a source label and payout share. Pick board badges sit inside
the add button, where a tap adds or switches the leg, which is the right outcome. Combined ticket chances, implied
chances beside prices, and Record Book or recap chances are plain text. Only the badges that are not part of an action
get to say anything when tapped, and none of them has a direct path to the market-wide eval page that shows how
de-vigged chances compare with real outcomes.

That leaves a casual friend asking three questions with no quick answer on the screen: “52% of what?”, “Is that with the
book’s cut taken out?”, and “How accurate are these?” On a phone, answering them means guessing which screen has the
right popup or leaving their slip for the Docs tab.

## Goals and non-goals

**Why now:** every price now shows its chance, and the app has a real calibration page to back those chances up. The
missing piece is one predictable answer when someone taps a percent badge.

**Goals:**

- Tap any Hit chance percent badge that is not inside a control that acts to open a compact explainer anchored to it.
  This covers combined ticket chances, implied chance percentages beside prices, historical chances in the Record Book
  and recap, live chance badges, and per-leg pills that sit on their own.
- The popup says in plain words what the percent means, tailored to the badge: a leg’s chance to hit, the product of the
  legs for a combined chance, or the price’s implied chance when no fair reference exists. It never uses more jargon
  than the badge already shows.
- Pre-game and historical chance popups link to the market-wide eval page, labeled plainly such as “See how accurate
  these chances are,” with a return path to the screen the person came from. Live chance popups link to the live
  explanation instead, since live chances are not pre-game de-vigged lines.
- Existing richer hit-chance receipts keep their source label, payout share, and payout multiple, and gain the same
  calibration link. Where a row becomes a tap target, its receipt moves into the row's detail instead of staying on the
  row's face, so no detail people can see today disappears.
- An action wins the tap. A badge inside a pick cell, a slip leg row, a form, or the builder bar keeps its percent
  visible and never opens a popup, and the tap does what the control does: add, swap, or remove a leg, open the leg's
  detail, submit the form, or open the slip sheet. The explanation for those badges sits one step after the action,
  inside the leg's detail, beside a link to the calibration page.
- Use one shared popup and behavior everywhere, so a new chance badge gets the same answer by default. Popups stay
  touch-friendly at 360px phone width, clamp inside the viewport, close on tap-outside, `Escape`, another badge, or a
  visible close control, and only one stays open at a time.
- Keep the percent visible at all times, always as a percent, and leave Price tag pills and other grading pills
  unchanged.

**Non-goals:**

- Changing how Hit chance, de-vigging, implied chance, combined chance, Price tags, Parlay grades, or the market-wide
  eval report are calculated.
- Adding popups to percentages that are not chances to hit, such as player usage shares, Pick-Em accuracy, win rates,
  bankroll percentages, or chart axes.
- Redesigning the grading guide, glossary, or market-wide eval page, or adding a new explanation page.
- Hiding any chance behind a tap, adding a second competing chance number, or making the popup required to read the
  percent.
- Changing live chance updates, the live Before/Now readout, or the live chart.
- Taking a tap away from an action. No badge, pill, or term inside an acting control opens anything of its own.

**Philosophy check:** this makes the chance better understood and more honest by putting the evidence one tap away. It
cannot push anyone to bet more because it adds no price, stake, suggestion, or new number. It supports “show it before
you say it” and “every term is one tap from plain English” while keeping the chance itself always visible. Where an
explanation and an action share a tap, the action wins, so nobody adds or removes a leg by accident while reading.

## Decision

Attach one shared explainer popup to percent chance badges that are not inside a control that acts. Tapping such a badge
opens a compact card that explains its percent in plain words and links to the market-wide eval page. A badge inside an
acting control stays plain: it shows its percent, the tap passes through to the control, and the explanation lives in
the detail that action opens.

### Before

```mermaid
flowchart LR
  BADGE["Percent chance badge"] --> SOME["Some screens:<br/>receipt with source and share"]
  BADGE --> MIXED["Pick tiles:<br/>tap adds or swaps the leg<br/>(the right outcome)"]
  BADGE --> PLAIN["Combined, history, recap:<br/>plain text, no popup"]
  SOME --> DOCS["Grading guide or glossary"]
  MIXED --> NONE["No explanation"]
  PLAIN --> NONE
  CAL["Market-wide eval<br/>de-vig calibration"] -. "Not reachable from a badge" .-> BADGE
```

### After

```mermaid
flowchart LR
  BADGE["Chance badge on its own"] --> POP["NEW: one shared explainer popup<br/>plain meaning for this badge"]
  POP --> EVAL["Market-wide eval<br/>de-vig calibration link"]
  POP --> LIVE["Live explanation<br/>(live badges)"]
  POP --> DETAIL["Existing source, payout share,<br/>and payout multiple kept"]
  ACT["Acting control<br/>pick cell, leg row, bar, form"] --> ACTION["Add, swap, remove,<br/>open leg, submit, open slip"]
  INSIDE["Badge inside it"] -. "shows its percent; tap passes through" .-> ACTION
  ACTION --> AFTER["Detail the action opens<br/>carries the explanation (new)"]
```

Reusing one popup beats three obvious alternatives:

- **Only add the calibration link to today’s receipts.** Rejected: pick board tiles, combined chances, and historical
  badges would stay dead ends, and people would still need to learn which screens respond to a tap.
- **Send every badge to the glossary.** Rejected: a flat definition does not explain a combined chance or an implied
  fallback, and it hides the calibration evidence the person is asking about.
- **Build a custom popup per screen.** Rejected: copy and behavior drift as new badges appear, and each new tile has to
  rediscover nested-tap, form-submit, and phone-clamp fixes.

`complexity: medium` because one shared component has to fit many existing badge contexts, recognize the controls that
act and leave their badges alone, work beside forms and inside HTMX-swapped cards, and carry separate copy for
single-leg, combined, implied, historical, and live chances with a link that keeps the return path.

`risk: medium` because the change touches nearly every screen with a chance badge, and phone tap and form behavior are
only partly covered by markup tests. A mistake shows up as a tap that opens a popup instead of adding a leg or opening a
leg's detail, a form that submits when it should not, a clipped popup, or the wrong explanation for a badge, never as a
wrong chance, lost data, or a blocked pick.

It shares one rule with the slip builder redesign: where an action and an explanation share a tap, the action wins.
Either change can land first.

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
