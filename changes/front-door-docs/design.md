# Design: Finish the README and architecture doc

## Key decisions

**Approach:** Write a short README that starts the app and links onward, and redraw the four template diagrams from the
code. Ruled out: deleting the template sections, which leaves no picture of the whole system.

**Touches:** `README.md` (new), `ARCHITECTURE.md`, and leftover template text in `GLOSSARY.md`. No code, no glossary
terms, and no sections that are already true.

**Done when:** Someone with a fresh clone and mise reaches a working sandbox using only the README, and every box in the
architecture doc names something that exists.

## Context

- `AGENTS.md` sets the README's shape: what it is, why it matters, a bare quickstart, then links.
- The docs lint requires four sections in `ARCHITECTURE.md`, each with a diagram: Overview, Code map, Invariants, and
  Cross-cutting concerns. The config also sets limits on prose lines and words.
- The template parts are the Overview, Code map, and Invariants diagrams, the first Cross-cutting diagram, and the HTML
  comments. The four named subsections under Cross-cutting concerns are real.
- `GLOSSARY.md` has a leftover comment and a sample "Run" term in a code block. "Run" is not a term here.
- A fresh clone needs `mise trust` before any task runs. Without it, mise stops with an error.
- `mise.toml` reads a `.env` file that is not in the repo. Check that a clone without one still starts, and say so in
  the README if not.

## Approach

### README outline

1. One paragraph: a private, phone-first app where friends build NFL parlays together. It tracks bets and takes no
   money.
2. What makes it different: funny, never blocking; plain rules, no AI; made to run on free tiers.
3. Quickstart: install mise, `mise trust`, `mise run sandbox`, open the page, and sign in. It needs no keys.
4. Links: local development, architecture, glossary, slips and analyzer concepts, deploy, and how changes work here.

It repeats nothing those pages already explain.

### Diagram drafts

Overview:

```mermaid
flowchart LR
  P["phone browser"] -->|"pages, HTMX"| W["web handlers"]
  W --> S["slip rules"] --> DB[("SQLite")]
  W --> B["board and analyzer"] --> DB
  W -.->|"page load starts"| R["refresh"] -->|"scores, odds, weather"| X["ESPN, odds, Open-Meteo"]
  R --> DB
  S -->|"live signals"| P
  S --> N["push"] --> P
```

Code map, by group:

```mermaid
flowchart TD
  CMD["cmd/server"] --> WEB["web, auth, groups"]
  CMD --> BG["refresh, reminders, live"]
  WEB --> READ["board, research, record"]
  WEB --> RULES["slips, pickem, push"]
  BG --> RULES
  READ --> CORE["analyzer, progress, grader"]
  BG --> SYNC["oddsync, ingest"]
  RULES --> CORE
  CORE --> BASE["parlay, market"]
  READ --> DB["db"]
  RULES --> DB
  SYNC --> DB
```

Check both against `go list` imports before keeping them. The map shows groups, so it need not list every package.

Invariants, as one diagram plus short bullets:

- One instance runs at a time; shared state lives in SQLite or the live hub.
- A pick is never blocked by the analyzer.
- Request paths and grading use plain rules, with no model calls.
- Paid odds calls go through the cache and stop at the credit floors.
- Hidden Versus picks stay hidden until the slip's first kickoff.
- The app never places a bet or holds money.

Cross-cutting: replace the config layers sample with the real one, environment variables checked at startup, or drop it
if the first real subsection already gives the section its diagram.

## Verification

- Clone to a new folder, follow only the README, and reach a signed-in sandbox page.
- For each architecture box, name the package or outside service in the handoff. For each arrow, name one import or
  call.
- `good-vibes docs lint` reports nothing new, and every README link resolves.
- Search the three files for `<!--`, "TUI", and "command line": no matches.
- A person reads the invariants and agrees each one is a real rule.

## Risks

- **A diagram that is wrong but tidy** is worse than none. The box and arrow check guards against it.
- **Drift.** Keep the map at group level, so a renamed package does not break it.
- **Overlap.** `slip-viewer-view` and `results-check-ownership` also edit the architecture doc, in different sections.

## TODO

### Phase 1: Write the front door

Complexity: low (describes what exists)

Risk: low (docs only, easy to undo)

- [ ] Write `README.md` and prove its quickstart on a fresh clone.
- [ ] Replace the template diagrams in the Overview, Code map, Invariants, and Cross-cutting concerns sections of
      `ARCHITECTURE.md`, and remove its template comments. Remove the leftover comment and sample "Run" term from
      `GLOSSARY.md`.
