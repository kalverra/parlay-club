---
slug: price-tag-badge-explainer
status: designed
created: "2026-12-30"
summary: Tapping a Good Price, Fair Price, or Rip Off badge that is not part of an action opens one shared plain-language explainer with further reading.
depends_on:
    - chance-badge-explainer
area: ui-and-notifications
complexity: medium
risk: medium
---

# Explain price tag badges

## Context

A leg with a price and a known market gets a Price tag badge: `Good Price`, `Fair Price`, or `Rip Off`. Those badges now
appear across the tray, slip rows, research cards, featured shelves, highlights, and Quick Picks, right beside the price
and the Hit chance badge. They tell someone whether the price is good or bad, but the words alone do not say what the
tag is comparing, why a heavy favorite can be a Rip Off, or what score sits behind it.

Some badges open a detailed receipt with the score, verdict, and scoring rows. Pickable tiles, slip leg rows, and other
compact spots show the badge without that explanation, and a tap there does what the control around it does, which is
right. So the tag says nothing where it sits on an action, and a person who wants to know what `Rip Off` means still has
to hunt the Grading & Rules page.

## Goals and non-goals

**Why now:** Price tags are meant to be sharp-friend heads-ups, not grades that need a manual. The grading guide already
explains them, so the missing piece is one predictable tap answer wherever a badge appears.

**Goals:**

- Tap any `Good Price`, `Fair Price`, or `Rip Off` badge that is not inside a control that acts to open a compact
  explainer anchored to it. This covers badges that sit on their own in research, highlights, featured shelves, Quick
  Picks, slip headers, and any future surface that shows a Price tag where the tap is free.
- The popup gives a short plain-language read of that tag: what it compares, whether the price is good, fair, or costing
  too much, and why the tag applies when one of the scoring rows explains it. It stays short enough to read in five
  seconds on a phone and never reads like a lecture or a promise of winning.
- Each popup includes further reading linked to the Price tag section of Grading & Rules, carrying a return path to the
  screen the person came from. Where the badge already has a detailed receipt, its score, verdict, and scoring rows stay
  reachable. Where the badge sits inside a control that acts, that receipt moves into the detail the action opens, so
  nothing people can see today disappears.
- An action wins the tap. A badge inside a pick cell, a slip leg row, a form, or the builder bar keeps its tag visible
  and never opens a popup, and the tap does what the control does: add, swap, or remove a leg, open the leg's detail,
  submit the form, or open the slip sheet. The explanation for those badges sits one step after the action, inside the
  leg's detail, beside a link to further reading.
- One shared popup and behavior covers every Price tag badge, so new badges get the same answer by default. Popups stay
  touch-friendly at 360px phone width, clamp inside the viewport, close on tap-outside, `Escape`, another badge, or a
  visible close control, and only one stays open at a time.
- Keep the badge visible at all times and leave Hit chance badges, Parlay grades, linter findings, and other pills
  unchanged by this change.

**Non-goals:**

- Changing how Price tags are scored, cutoffs, verdict text, or which legs receive a tag.
- Adding explainers for other grading pills such as Hit chance (covered by its own change), Parlay grades, or
  construction findings.
- Redesigning Grading & Rules, the glossary, or the market-wide eval page.
- Hiding the tag behind a tap, changing the tag text, or blocking a pick because of its tag.
- Changing Price tag rows in charts, tables, or filter controls that are not badges.
- Taking a tap away from an action. No badge, pill, or term inside an acting control opens anything of its own.

**Philosophy check:** this makes the price read clearer and more honest without nudging anyone to bet more. It adds no
price, stake, or suggestion, and it keeps the tag itself always visible. It supports “every term is one tap from plain
English” and “warn, never block,” and it answers “what does Rip Off mean?” without a lecture. Where an explanation and
an action share a tap, the action wins, so nobody adds or removes a leg by accident while reading.

## Decision

Attach one shared explainer popup to `Good Price`, `Fair Price`, and `Rip Off` badges that are not inside a control that
acts. Tapping such a badge opens a compact card with a short meaning for that tag and a further-reading link to Grading
& Rules. A badge inside an acting control stays plain: it shows its tag, the tap passes through to the control, and the
explanation lives in the detail that action opens.

### Before

```mermaid
flowchart LR
  BADGE["Good Price / Fair Price / Rip Off badge"] --> SOME["Some screens:<br/>receipt with score and rows"]
    BADGE --> OTHERS["Pick tiles and leg rows:<br/>tap does the action<br/>(the right outcome)"]
  SOME --> HELP["Help bubble to Grading & Rules"]
  OTHERS --> NONE["No explanation"]
```

### After

```mermaid
flowchart LR
    BADGE["Price tag badge on its own"] --> POP["NEW: one shared explainer popup<br/>short meaning for this tag"]
  POP --> DOCS["Further reading:<br/>Grading & Rules price tag section"]
  POP --> DETAIL["Existing score, verdict,<br/>and scoring rows kept"]
  ACT["Acting control<br/>pick cell, leg row, bar, form"] --> ACTION["Add, swap, remove,<br/>open leg, submit, open slip"]
  INSIDE["Badge inside it"] -. "shows its tag; tap passes through" .-> ACTION
  ACTION --> AFTER["Detail the action opens<br/>carries the explanation (new)"]
```

Reusing one popup beats the obvious alternatives:

- **Keep the existing receipt and help bubble only.** Rejected: the badges on pickable tiles and compact spots would
  stay dead, and people would still need to learn which screens respond to a tap.
- **Put the full scoring rules in every popup.** Rejected: a long scoring table is not a five-second phone read. A short
  meaning plus a link to further reading handles both the quick question and the deeper one.
- **Build a custom popup per screen.** Rejected: copy and behavior drift as new badges appear, and every surface has to
  rediscover nested-tap and form-submit fixes.

`complexity: medium` because one shared component has to fit Price tag badges in many existing contexts, recognize the
controls that act and leave their badges alone, work beside forms and inside refreshed cards, keep the richer
score-and-rows receipt, and carry a return path to further reading.

`risk: medium` because the change touches every surface with a Price tag badge, and phone tap and form behavior are only
partly covered by markup tests. A mistake shows up as a tap that opens a popup instead of adding a leg or opening a
leg's detail, a form that submits when it should not, a clipped popup, or scoring rows nobody can reach, never as a
wrong tag, lost data, or a blocked pick.

It shares one rule with the slip builder redesign and the chance badge explainer: where an action and an explanation
share a tap, the action wins. Either change can land first.
