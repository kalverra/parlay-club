---
id: adr-term-explainers
title: Central term registry and drill-in explainers
type: decision
summary: One in-app term registry powers in-context, drill-in explainers and curated auto-linking of unambiguous betting and stats jargon.
area: ui-and-notifications
touched:
    - cmd/server
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - docs-hub
    - routes
closed: "2026-12-30"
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

## Overview

Terms now live in one registry that feeds both `/docs/glossary` and every in-app explainer. Plain-text prose runs
through a deterministic annotator that links a curated allowlist once per block, and every explainer card is one
drill-in card that swaps terms in place, guards cycles with a visited trail, and closes on tap-outside, `Escape`, close
button, or scroll-off.

### Before

```mermaid
flowchart LR
  COPY["Screen copy & research text"] -->|"manual termTip calls only"| TIP["Flat term-tip popup<br/>(no tap-outside close)"]
  TIP -->|"reads"| GLOSS["In-app glossary<br/>(one summary + example)"]
  TIP -->|"mentions 'vig', 'de-vig'"| DEAD["Plain text (dead end)"]
  BADGE["Compact badges"] -->|"same generic definition"| TIP
```

### After

```mermaid
flowchart LR
  PROSE["Plain prose<br/>(research, analyzer, docs)"] -->|"annotateTerms<br/>(first hit per block)"| TIP
  BADGE["Compact badges<br/>(termTipContext)"]
  BADGE -->|"general + named context note"| TIP
  TIP["Single shared term-tip card<br/>(header, back, close)"]
  TIP -->|"drill link (swaps in place)"| DRILL["Drill-in card<br/>(back stack, cycle guard)"]
  TIP -->|"reads"| REG["Term registry<br/>(glossaryEntries)"]
  DRILL -->|"lazy fetch once"| JSON["GET /docs/terms.json"]
  JSON -->|"reads"| REG
  DISC["Existing disclosures<br/>(receipts, thesis, FAQ)"] -->|"drill link opens floating card"| TIP
```

## Consequences

- Easier: Adding or sharpening a term happens once in `glossaryEntries`; the glossary page, badges, inline cards, and
  drill-in bodies all read the same entry.
- Easier: Layered terms (`vig`, `de-vig`, `+EV`, `SGP tax`, `EPA`, `xYds`, and friends) are reachable from prose without
  hand-wrapping every mention, and readers can follow them inside one card without losing their place.
- Easier: Card chrome, focus handling, and phone dismissal live in one shared markup path, so inside-disclosure drill
  links and inline prose cards behave alike.
- Easier: The static `/docs/terms.json` payload keeps term bodies off page loads and serves them with a long cache
  header and no database reads.
- Harder: Curated auto-linking is a new surface to keep calm. Every new `AutoLink` phrase risks false positives in
  prose, and nested `<details>` rules mean each new prose slot must choose inline cards or drill links based on whether
  it already sits inside a disclosure.
- Harder: Glossary links from `/docs/terms.json` are static, so the client has to rewrite return paths with the current
  screen path; any new screen rendering a drill link must thread its `From` path through.
- Revisit: Context notes currently apply only to explicitly opt-in badges and not to terms reached by drilling, because
  the client has no context key for a drilled slug.
- Revisit: Auto-linking inside FAQ `<details>` elements still needs a deliberate choice (drill link vs. inline card)
  whenever new copy matches a curated term.

## Alternatives considered

- **Stacked popovers for nested terms:** Rejected. Two layers of cards cover a 360px phone screen and hide the row the
  reader tapped, and close/focus behavior gets tangled. One card that swaps in place keeps the reader on the same screen
  and works the same with touch and keyboard.
- **Client-side regex scanning of rendered DOM:** Rejected. It duplicates the matcher in JavaScript, risks touching
  links, buttons, headings, and user text, and would drift from the Go annotator. Prose is annotated server-side on
  plain strings before escaping.
- **Inline nested `<details>` HTML per trigger:** Rejected. Embedding every related term's body at each trigger would
  bloat HTML past the `/build` 150 KB budget. The static `/docs/terms.json` registry is fetched lazily on the first
  drill-in instead.
- **Linking every glossary term across full pages:** Rejected. Ordinary words like `pace`, `hold`, `fair`, `line`, and
  `push` would false-positive and turn screens into a wall of underlines. Only a curated allowlist auto-links, first
  occurrence per block, and ambiguous words stay explicit opt-in.
- **Keeping manual opt-in everywhere:** Rejected. It fails silently whenever new copy adds jargon, which is how `vig`
  and `de-vigged` ended up unclickable inside the `Fair odds` card.
- **Per-screen custom definitions for every term:** Rejected. Copies drift as screens change. One general definition
  plus a few named context notes covers the badges that actually mean something narrower in place.
- **Linking every term straight to `/docs/glossary`:** Rejected as the primary path because it pulls a friend off their
  slip mid-pick. The card keeps them in place and still offers the full glossary link with a return path.

## Implementation notes

- The plan assumed inline auto-linked cards could mirror the `term-tip` partial in a Go builder. In practice keeping two
  renderers in step drifted as soon as header, context, and control markup changed. The shipped fix extracts one
  `term_tip.html` template used by both server-rendered cards and inline annotation, with a parity test guarding it.
- Inline cards must start in flow containers rather than `<p>` elements; putting `<details>` inside a paragraph produces
  malformed layout, and a rendered-page guard now fails if any card starts inside a paragraph. The `/docs` quick-jump
  link summaries stay plain because they sit inside `<a>` elements.
- Cards cannot nest inside existing disclosures. Analyzer receipts, hit summaries, parlay receipts, pacing notes, lint
  findings, the research preview thesis, and FAQ answers render inside `<details>`, so they use drill links rather than
  inline cards. Drill links inside those disclosures needed a click handler that opens a floating standalone card
  anchored to the link, with a glossary fallback.
- Floating standalone cards carry a hidden `<summary>` because browsers otherwise draw an implied "Details" marker, and
  closed floating cards are removed from the DOM so no orphan card lingers beside the anchored card.
- `/docs/terms.json` is static and cacheable, so its `href` values omit `?from=`. The client rewrites glossary and drill
  fallback hrefs with the current screen path while keeping the server's `safeReturnPath` validation. New views must
  thread their `From` path rather than hardcode `/build`.
- Drilled cards show no context note: the client has no context key for a term reached from a drill link, so `contexts`
  entries in the registry payload are used only by server-rendered explicit badges.
- Closing a card whose trigger scrolled off-screen calls `summary.focus({ preventScroll: true })` so the page does not
  yank back to the trigger; drilling and pressing Back also move focus deliberately, because the swap can remove the
  focused element. The long back label shrinks and ellipsizes before the term title truncates.
- Hit-chance `SourceLabel` stays plain deliberately: auto-linking `no-vig` there injected a term card whose body tripped
  the bet-page copy guard. The trade-off is that this one spot still relies on explicit omission rather than a general
  rule.
- Phone verification was a manual 360px pass over `/docs`, a slip research preview, and a pick research preview. Go
  tests guard markup and JavaScript contracts but do not run a browser layout engine, so touch and focus behavior still
  relies on that manual pass.

## Follow-ups

- Carry context keys into drill-in state so a drilled term reached from a badge (for example `sgp-tax` inside a context)
  can show the matching context note instead of only the general definition.
- Decide one rule for FAQ answers that match curated terms: either always use the drill-link annotator for FAQ prose, or
  add a render test that fails if an inline term card appears inside a FAQ `<details>`.
- Add a repeatable browser check (at 360px) for tap-outside dismissal, scroll-off close, focus restoration, and viewport
  clamping so phone interaction does not depend on a manual pass each time.
- Consider a lint or test asserting that every annotated prose surface passes a real `From` path instead of an empty
  string or hardcoded route, so return links cannot regress to the wrong screen.
