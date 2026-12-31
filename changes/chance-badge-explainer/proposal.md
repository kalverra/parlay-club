---
slug: chance-badge-explainer
status: implementing
created: "2026-12-30"
summary: Tapping a Hit chance percent badge that is not part of an action opens one shared plain-language explainer that links to the market-wide calibration page.
area: ui-and-notifications
complexity: medium
risk: medium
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
