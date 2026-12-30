---
slug: term-explainers
status: proposed
created: 2026-12-30
summary: One central registry powers general and in-context term explainers, including nested terms inside popups and automatic underlining on betting screens.
complexity: medium
risk: medium
area: ui-and-notifications
---

# Nested term explainers and central glossary registry

## Context

Every betting, risk, and stats word on screen is supposed to be one tap from plain English, per our product philosophy.
Today the glossary holds one flat summary and example per term, and each template has to opt in by hand to show a dotted
underline.

That breaks down in three ways for casual friends reading the app on their phones:

1. **Explainers use unexplained jargon.** Tapping "Fair" opens a card that mentions "vig" and "de-vigged" with no way to
   tap those words for help.
2. **One definition has to fit every screen.** A term like "Fair" means something slightly different in a quick row
   preview (edge vs. the best price) than on a full breakdown page (how fair odds are built).
3. **Terms slip through unlinked.** Because underlining is manual, words like "Vig", "EV", or "De-vig" appear as plain
   text whenever a new view or message forgets to wrap them.

## Goals and non-goals

### Why now

The research dropdown and pick-board surfaces are adding more concise metrics (like `Fair -2.0%`), and tapping them
immediately reveals chained jargon that slows down someone who hates math.

### Goals

- Maintain one central list of unusual betting, risk, and stats terms where each entry holds a general plain-language
  definition, an example, and optional short in-context notes keyed to the screen or place it appears.
- Allow tapping a term inside an open explainer popup to explain that inner term without losing your place or looping
  forever.
- Automatically underline and link known unusual terms (such as "Vig", "EV", "De-vig", "Fair odds") wherever eligible
  explanatory copy and research/UI text render them, while keeping markup, links, buttons, and headings safe.
- Keep popups readable, viewport-clamped, and impossible to clip inside overflow-hidden cards on phone widths.
- Preserve plain-language honesty: every explainer helps friends understand risk and market math without hinting that
  the app can beat Vegas.

### Non-goals

- Changing how odds, de-vig fair chances, grades, or analyzer warnings are calculated.
- Using an LLM or runtime network call to define terms; all copy stays deterministic and authored in the repo.
- Rewriting non-explainer user data (slip names, friend names, chat/bug-report text) or sportsbook export strings.
- Committing upfront to drill-in vs. stacked popovers; that choice will be tried and settled during
  design/implementation.

## Decision

Build a single central term registry and a shared, nested-capable explainer popup flow so every screen pulls definitions
and context from one place, and unusual terms render as tappable underlines by default instead of by manual template
opt-in.

### Before

```mermaid
flowchart LR
  COPY["Screen copy & research text"] -->|"manual opt-in only"| TIP["Flat term-tip popup"]
  TIP -->|"reads"| GLOSS["Single flat glossary<br/>(summary + example)"]
  TIP -->|"mentions 'vig', 'de-vig'"| DEAD["Plain text (dead end)"]
```

### After

```mermaid
flowchart LR
  COPY["Screen copy & explainer text"] -->|"deterministic term pass"| TIP["Shared nested explainer popup"]
  TIP -->|"reads"| REG["Central term registry<br/>(general + in-context notes)"]
  TIP -->|"taps inner term"| INNER["Inner term explanation<br/>(drill-in or stacked, no cycles)"]
  INNER -->|"reads"| REG
```

### Why this beats the alternatives

- **Keeping manual opt-in templates:** Fails silently every time new copy is added, which is how "vig" inside "Fair
  odds" ended up unclickable.
- **Linking every term to the full glossary page:** Pulls a friend off their slip on a phone and breaks the flow of
  reading a pick; one-tap popups keep context intact while still offering a link to the full glossary.
- **Two separate term lists (one for docs, one for popups):** Guarantees drift between what the FAQ says and what inline
  popups say.

### Open UX question

Two ways to show nested explainers remain open for design and hands-on testing:

- **Drill-in card:** One popup card updates in place with a small "Back to Fair odds" link (cleanest on a 360px phone,
  never stacks over the whole screen).
- **Stacked popovers:** Opening an inner term layers a second card on top or below (keeps both visible on wider screens,
  harder to fit on phones).

### Complexity and risk

- **Complexity (`medium`):** Coordinating a central registry, safe deterministic term annotation across HTML/text
  boundaries, and cycle-safe nested popup state spans rendering and browser interaction seams without needing new
  storage or external APIs.
- **Risk (`medium`):** Over-eager annotation or nested popover interaction bugs can distort visible copy or trap focus
  on mobile, and template unit tests only partially catch viewport layout regressions.
