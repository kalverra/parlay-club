---
slug: term-explainers
status: designed
created: "2026-12-30"
summary: One in-app term registry powers in-context, drill-in explainers and curated auto-linking of unambiguous betting and stats jargon.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T15:33:00Z"
area: ui-and-notifications
complexity: medium
risk: medium
---

# Central term registry and drill-in explainers

## Context

Every betting, risk, and stats word on screen should be one tap from plain English. Today the in-app glossary already
backs both `/docs/glossary` and inline popups, but each term has only one flat definition and every template has to wrap
terms by hand.

That breaks down in four ways for casual friends reading the app on their phones:

1. **Explainers hit dead-end jargon.** Tapping `Fair` opens a card that mentions `vig` and `de-vigged` as plain text,
   with no way to tap those words for help.
2. **One generic definition has to fit every spot.** Tapping `Fair` beside `Fair -2.0%` on a pick row gives a general
   definition of fair odds instead of answering what `-2.0%` means right there.
3. **Jargon slips through unlinked.** Because every inline explainer is manual opt-in, terms like `vig`, `+EV`, or
   `de-vig` render as plain text whenever new analyzer notes, research copy, or docs text forget to wrap them.
4. **Phone dismissal is awkward.** Open explainers close on `Escape` or by tapping another term, not by tapping outside
   the card, which leaves touch users hunting for the tiny trigger again.

## Goals and non-goals

### Why now

The pick board and research views now show compact market and usage metrics (`Fair -2.0%`, `SGP tax`, `xYds`, `WOPR`). A
friend who hates math should understand any of them in five seconds on a phone without leaving their slip.

This change improves **understanding** (and indirectly **safety** by making vig and market costs clear). It never nudges
anyone to bet more or hints at beating Vegas, and every advice or warning stays optional.

### Goals

- Keep one in-app term registry powering `/docs/glossary` and inline explainers, where each entry holds a plain-language
  summary, a concrete example (showing hit chances as percents alongside any example price), and optional named
  in-context notes for spots where a compact badge means something specific.
- When an in-context note applies, show that short "what this means here" line first, with the general definition right
  below it.
- Use a single **drill-in card** for nested terms: tapping an underlined term inside an open explainer swaps the card's
  content in place, shows a short back link (such as `← Fair odds`), prevents self-links and cycles via a visited trail,
  and closes cleanly on tap-outside, `Escape`, or a visible close control.
- Deterministically auto-link a curated allowlist of unambiguous terms (such as `vig`, `de-vig`, `+EV`, `fair odds`,
  `SGP tax`, `CPOE`, `EPA`, `WOPR`, `aDOT`, `RYOE`, `xYds`) inside explainer bodies, analyzer/research prose, and docs
  copy—linking only the **first occurrence per text block** so screens stay readable instead of turning into underlined
  clutter, and never touching links, buttons, headings, or user text.
- Tighten existing glossary copy during rollout so definitions use plain words first; nested links are a safety net for
  genuinely layered concepts, not an excuse for dense jargon.
- Keep popups touch-friendly, viewport-clamped, and unclipped inside overflow-hidden cards at 360px phone width and up.

### Non-goals

- Changing how odds, de-vig fair chances, price tags, parlay grades, or analyzer warnings are calculated.
- Using an LLM or runtime network calls to define terms; all copy stays deterministic and authored in the repo.
- Auto-linking everyday English words (`pace`, `hold`, `fair`, `line`, `push`, `chalk`) in free prose; ambiguous words
  stay explicit opt-in at the call site.
- Scanning arbitrary full HTML responses or rewriting user-entered text (slip names, friend names, bug reports) or
  sportsbook export strings.
- Supporting stacked multi-card popovers (ruled out in favor of one drill-in card that works cleanly on phones).
- Merging the developer-facing `GLOSSARY.md` into the in-app user glossary.

## Decision

Extend the in-app term registry with optional named context notes, add a curated first-occurrence auto-linker for
explainer and prose text, and upgrade the inline popup into a single drill-in card with a back trail and tap-outside
dismissal.

### Before

```mermaid
flowchart LR
  COPY["Screen copy & research text"] -->|"manual opt-in only"| TIP["Flat term-tip popup<br/>(no tap-outside close)"]
  TIP -->|"reads"| GLOSS["In-app glossary<br/>(one summary + example)"]
  TIP -->|"mentions 'vig', 'de-vig'"| DEAD["Plain text (dead end)"]
```

### After

```mermaid
flowchart LR
  COPY["Explainer bodies & prose"] -->|"curated allowlist<br/>(first hit per block)"| TIP
  TIP["Single drill-in explainer card<br/>(tap-outside / Esc / close)"]
  BADGE["Compact badges<br/>(explicit opt-in + context key)"] --> TIP
  TIP -->|"reads general + context note"| REG["In-app term registry"]
  TIP -->|"taps inner term"| DRILL["Swap card in place<br/>(back link, no cycles)"]
  DRILL -->|"reads"| REG
```

### Why this beats the alternatives

- **Stacked popovers for nested terms:** Two layered cards crowd a 360px phone screen, hide the pick row the friend
  tapped from, and create messy close/focus behavior. One drill-in card with a back link works the same on phones and
  desktops.
- **Blanket auto-linking every glossary word across full pages:** Ordinary football and app words (`pace`, `hold`,
  `fair`, `line`, `push`) would trigger false positives and turn short screens into a wall of dotted underlines. A
  curated allowlist of unambiguous jargon plus first-occurrence-per-block linking keeps pages calm.
- **Keeping manual opt-in everywhere:** Fails silently every time new copy is added, which is how `vig` and `de-vigged`
  inside `Fair odds` ended up unclickable.
- **Per-screen custom definitions for every term:** Creates a copy-maintenance swamp that drifts as screens change. One
  general definition plus a small set of named context notes covers the few compact badges that actually need them.
- **Linking every term straight to `/docs/glossary`:** Pulls a friend off their slip mid-pick on a phone; the popup
  keeps them in place while still linking to the full glossary if they want more.

### Complexity and risk

- **Complexity (`medium`):** Coordinating the registry's context notes, safe first-occurrence text annotation across
  rendering boundaries, and drill-in history/cycle state in browser interaction spans template and client seams without
  touching storage or external APIs.
- **Risk (`medium`):** Over-eager auto-linking or mobile focus, scroll, and tap-outside dismissal bugs can distort
  visible copy or feel sticky on touchscreens, and unit tests only partially cover phone viewport interaction.
