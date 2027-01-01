---
slug: contrast-safe-themes
status: implemented
created: "2026-12-31"
summary: Every text and background pair the app renders meets WCAG AA in all five themes, the contrast allowance list is retired, and the five-theme audit becomes the gate.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: ui-and-notifications
amends:
    - architecture
complexity: medium
risk: medium
---

# Contrast-safe theme palettes

## Context

Legibility comes first in visual design: a screen only works if the words can be read on a phone in a bright room on a
Sunday. The app's colors are tuned by eye, and the review harness that measures legibility now reports more contrast
misses than any other rule. A default audit run counts 369 low-contrast hits across the two gated themes, and a run
across all five themes counts 1,137. Ninety recorded allowances mask those hits, so the baseline reads green while
several shared tokens sit below the WCAG AA floor of 4.5:1 for body text.

Everyone hits this on every screen, because the misses are in the shared tokens:

- **Primary buttons and active chips** render white on the Paper & Turf orange at 3.19:1. That is the button under every
  call to action in the app, at 12–16px.
- **Tertiary text** (`ink-subtle`, used for chart axis labels, timestamps, and quiet notes) sits at 4.01–4.45:1 on Paper
  & Turf cards and 3.57–3.81:1 on RedZone cards.
- **Card ink on the page canvas** reaches 2.08:1 when a template pairs the two. That happened twice during one review
  session this week, on the Grading & Rules headings and the `+ New slip` link, and only the audit caught it.

Three of the five themes (RedZone, Thanksgiving, Christmas) are not part of the audit baseline at all. A full run leaves
294 unrecorded findings in those themes, so nobody knows how legible they are on a phone.

The allowance list is keyed by CSS selector, which makes it a brittle way to hold known debt. It went stale twice in a
single afternoon when the markup moved under it, and a stale entry fails the build even though nothing regressed. It
also cannot tell a known palette problem from a new mistake, because both look like "a selector on the list".

## Goals and non-goals

**Why now:** the phone review harness can now measure contrast and open any screen in any state, so the palette can be
held to a standard instead of a taste call. The gap is known and recorded: the review ADR already named a palette pass
as the owner of this debt. The longer it stays, the more allowances pile up and the harder the audit is to trust.

**Goals:**

- Every text and background pair the app renders meets WCAG AA (4.5:1 for body text, 3:1 for large text) in all five
  themes, including chart labels and other small text.
- Text and background are declared as named pairs in the theme token layer, so a template cannot pair card ink with the
  page canvas without failing a check. Today nothing stops that mistake.
- The contrast allowances are retired. The audit's allowance list holds no contrast entries, so any contrast miss fails.
- The five-theme audit run is the enforced baseline, not an optional extra.
- A palette change or a new theme fails fast without a browser: contrast is checked on the palette itself as part of the
  normal test run.
- Each theme keeps its identity. Paper & Turf stays warm ticket paper on felt, RedZone stays neutral broadcast dark,
  Almanac stays ink-on-cream with hard borders, and the holiday themes stay as they are in character.

**Non-goals:**

- No rebrand, new theme, type scale, density, or layout change. Only colors that fail, change.
- Text over images and gradients stays unmeasured, as it is today.
- Touch targets, clipping, and the two invite-input clip allowances are untouched.
- No algorithmically generated palettes. The themes were chosen by hand, and the point is to keep them.
- No change to analyzer math, Hit chance, Price tags, or any price shown.

**Philosophy check:** this makes the chance, the price, and the warnings easier to read, and adds no prompt to bet more.
A chance nobody can read is not shown, so it supports "always show the chance" and "every term is one tap from plain
English" wherever the tap leads. It moves no number and changes no advice.

## Decision

Make the theme palettes contrast-safe by contract. Text and background become named pairs in the token layer, all five
themes are retuned so every pair clears AA at its smallest real use, the selector-keyed contrast allowances are replaced
by a check on the palette pairs themselves, and the five-theme audit becomes the gate.

### Before

```mermaid
flowchart LR
  TOKENS["Theme tokens<br/>tuned by eye"] --> RENDER["Browser render"]
  RENDER --> AUDIT["Phone audit<br/>2 of 5 themes"]
  AUDIT --> HITS["369 low-contrast hits<br/>masked by 90 allowances"]
  AUDIT --> SKIP["RedZone, Thanksgiving, Christmas:<br/>not measured"]
  TEMPLATE["Template pairs any token<br/>with any background"] --> RENDER
```

### After

```mermaid
flowchart LR
  PAIRS["NEW: named text/background pairs<br/>in the token layer"]
  CHECK["NEW: palette-pair check<br/>in the normal test suite"]
  TOKENS["Five themes, retuned to AA"]
  TEMPLATE["Templates can only use declared pairs"]
  AUDIT["Phone audit, all 5 themes,<br/>no contrast allowances"]
  PAIRS --> CHECK
  CHECK -->|a miss fails| TOKENS
  PAIRS --> TEMPLATE
  TOKENS --> AUDIT
  TEMPLATE --> AUDIT
```

A contract on pairs beats the obvious alternatives:

- **Keep recording allowances per selector.** Rejected: it is how the debt grew to ninety entries, it breaks whenever
  markup moves, and it cannot separate known palette debt from a new mistake.
- **Lower the bar to 3:1 for interface text.** Rejected: 3:1 is WCAG's floor for large text, not for 12px prices and
  11px chart labels. The purpose of this change is legibility, so relaxing the measure defeats it.
- **Fix each component on its own** (darken a button here, outline a chip there). Rejected: it patches the visible miss
  and leaves the token able to fail again in the next component.
- **Generate palettes automatically to pass.** Rejected: it would flatten themes chosen by hand. Retuning against a
  contract keeps each theme's character while holding it to the standard.

`complexity: medium` because the work spans the token layer, the templates that consume it, and the review harness, and
it has to retune five palettes against one contract without letting any theme drift into another.

`risk: medium` because every screen's colors shift slightly and the automated coverage is partial: the audit measures
text on solid backgrounds in headless Chrome, so a mistake shows up as a theme that lost its character, or a pair that
passes the palette check and still reads poorly inside a real component. Nothing here touches stored data, picks,
prices, or money.

The architecture doc gains the palette-pair contract and the five-theme audit gate as a cross-cutting invariant, since
that is the one edit a reader needs to know this change made to how the system is held together.
