---
id: docs-hub
title: Docs hub
type: concept
summary: How the Docs tab explains grading, odds, live progress, autograding, sources, and export, and how term explainers, context notes, auto-linking, and inline `?` help bubbles reach the matching section.
tags: [docs, glossary, faq, help-bubbles, grading, anchors, aliases, back-link, term-explainers, auto-linking]
---

# Docs hub

## Overview

The Docs tab is the standing explanation for every annotation, and one switcher spans its three screens:

```mermaid
flowchart LR
  Nav["Docs tab (/docs)"] --> Switch["Switcher: Overview | Glossary | Grading & Rules"]
  Switch --> Hub["/docs"]
  Switch --> Glossary["/docs/glossary"]
  Switch --> Grading["/docs/grading"]
  UI["Cut, lint, odds, and live bubbles"] -->|"?from=#anchor"| Grading
  UI -->|"?from=#term-slug"| Glossary
  Tip["Inline term-tip pop-ups (Build, pick board, Signals, and research pages)"] -->|"Full glossary →"| Glossary
```

The overview and glossary render from static Go structs and read no database. The grading screen renders
`analyzer.Catalog()`, the same table the engine scores with.

- **Overview (`GET /docs`)**: quick jumps, six plain-language "How systems work" sections with stable anchors
  (`#sys-grading`, `#sys-odds`, `#sys-live`, `#sys-autograde`, `#sys-sources`, `#sys-export`), and common questions.
- **Glossary (`GET /docs/glossary`)**: a static term list at `#term-<slug>` covering odds, usage, and betting ideas.
  `?q=` filters the terms in memory by name, category, summary, or example.
- **Grading & Rules (`GET /docs/grading`)**: the catalog-driven guide. It shows the reads at `#hit-chance`,
  `#value-grade`, `#ticket-cost`, and `#sweat-pacing`, every Value and cut/callout row with its rule and points, and
  every construction-lint code at `#lint-<code>`. `#parlay-grade` stays as an empty alias target beside it so old links
  land on the right section. Adding a scoring or lint code without a catalog entry leaves it off the page, so the guide
  cannot drift from live points.
- **Market-Wide Eval (`GET /docs/market-eval`)**: reads `eval.ReportCache.Get` with no archive scans on the request
  path. Production lazily loads versioned immutable JSON objects from
  `gs://$LITESTREAM_BUCKET/eval/market-eval-<SnapshotVersion>/` with an in-memory cache, a 15-minute revalidation TTL,
  and stale-on-error fallback. The nightly backup workflow publishes the objects off the box; the page's freshness line
  says when the report was computed. Sandbox computes the report in memory from its seeded history, and local dev or
  clone runs can point `EVAL_REPORT_FILE` at a snapshot written by `cmd/eval --format snapshot`. Renders inline SVG
  hit-chance calibration, practice-ticket same-game excess, Price tag ROI, and synthetic cut-band charts plus a ticket
  calibration table with a predicted-chance bucket disclosure, policy backtest, and linter lift tables, or an
  unavailable state when no report is published yet. The slip screen's same-game pair readout (`GET /slips/{id}/pairs`)
  is the other reader: it loads as a lazy fragment after the slip page and answers an empty body when the report is
  missing, errored, or has no pair estimates. Reached through contextual `?from=` links from Record Book, Profile, and
  Grading & Rules rather than a fourth switcher entry.

Every path sets `page.Tab = TabDocs` and renders the switcher, so the Docs tab stays lit and an older `/analyzer/guide`
bookmark still lands on the grading guide with its section marked.

## Retired eval screens

`GET /docs/evals` and `GET /analyzer/results` were the Grading Results screens. Both now answer `301 Moved Permanently`
to `/docs/grading`. When the old URL carried a safe `?from=` path, the redirect forwards it as `/docs/grading?from=...`
so the guide keeps `?from=` as its header back arrow's parent; every other query parameter is dropped. No switcher entry
points at either path.

## Help bubbles

Each annotation uses progressive disclosure. On slip, tray, board, and research cards, the chance and Value pills open
their receipts in place (see [Analyzer](analyzer.md#surfaces)). The round `?` bubble beside an annotation or receipt
heading then opens the standing explanation in Docs. The bubble sits beside the copy, never inside a `<summary>`,
because a nested link there double-fires on mobile Safari. Tapping outside an open receipt closes it, so only one stays
open on a phone.

| Annotation | `?` bubble target |
| --- | --- |
| Hit chance receipt | `/docs/grading#hit-chance` |
| Price tag receipt | `/docs/grading#value-grade` |
| Book's cut receipt | `/docs/grading#ticket-cost` |
| Callout | `/docs/grading#ticket-cost` |
| Sweat pacing line | `/docs/grading#sweat-pacing` |
| Construction finding | `/docs/grading#lint-<code>` |
| Live hit chance | `/docs#sys-live` |

Bubbles that know the current screen append it as `?from=`. A safe `?from=` becomes the header back arrow's parent (`/`
on the hub, `/docs` on the other docs pages); an unsafe or missing one leaves that default parent in place, and the
switcher forwards the same path across its three sections. See the
[header navigation parent table](../reference/routes.md#header-navigation).

## Inline term explainers

On the Build and pick board featured shelves, the Signals screen's note, and the research pages, non-obvious betting and
stat terms render through the shared `term-tip` template helper backed directly by `glossaryEntries` in
`internal/web/docs.go` and `internal/web/terms.go`, keeping pop-ups and the glossary page in sync with zero drift. Each
inline card is a compact details tap target with a header, a 1–2 sentence layman's summary, an example, optional extra
links rendered above a "Full glossary →" link carrying the safe return path and term anchor. Tapping related terms
inside a card swaps the card body in place, with a back stack and a visited-term guard so a reader can move around
without losing their place; tapping outside, `Escape`, the close button, or scrolling the trigger off screen closes the
card and resets it. Inner links use the drill annotator and fall back to `/docs/glossary#term-<slug>` when JavaScript is
off, while the pre-encoded `GET /docs/terms.json` registry supplies drill-in bodies once per page.

A bare `data-term-drill` anchor outside a disclosure — including a free Hit chance or combined chance badge — opens the
same card as a floating popover anchored to the trigger. It reads the badge kind's context note and extra link from the
trigger and the `terms` payload, so a free chance badge shows its plain meaning for its leg, leg-implied, live,
combined, or combined-implied kind plus "See how accurate these chances are" (or the live docs link), and closes on tap
outside, `Escape`, the close control, another trigger, scroll-off, or `htmx:beforeSwap`. A standalone trigger inside a
button, link, summary, label, form control, or existing `term-tip` disclosure leaves the tap to that control and opens
no card.

A context helper adds a named in-context lead note when the same term means something more specific on a screen. The
`Fair` badge in the research preview pricing chip, the SGP tax notes and same-game stack badge on featured shelves, the
slip pair card's `correlation` tip, and the chance badge kinds use their context notes ahead of the general definition.
Plain-text prose surfaces also run through the deterministic annotator, which links the first occurrence of each curated
allowlist phrase per block and escapes raw text before emitting markup. The `/docs` overview and `/docs/glossary`
definitions and examples (excluding self-links) get inline term cards, while prose that already sits inside a disclosure
— analyzer explanation lines and receipts, the research preview thesis, and FAQ answers — gets drill-in links so no card
nests inside another disclosure and each link carries the current screen's return path. Everyday words such as pace,
hold, fair, line, and push stay unlinked unless a template opts in with an explicit tip.

The featured shelves use five inline explainers: Positive expected value (+EV), Vig (hold) for low-vig tags, Good Price,
Promising Picks, and SGP tax. The Signals screen opens the matching `term-tip` for its active tab (`ev`, `good-price`,
or `promising-picks`) in the note above the rows. Research pages also open Fair odds inline on the bet page's Fair
reference, EPA on the team head-to-head matchup heading, and xYds on the Actual vs. expected card in the player panel,
which appears on both embedded and standalone player research. Player usage tiles and the team Pace & pass rush rows add
`term-tip` pop-ups for defensive snap share, air yards, aDOT, YAC, YAC over expected, explosive plays, separation, time
to throw, tight-window %, stacked box %, RYOE, expected interceptions, pace, pass rate, and pass rush. The remaining
glossary entries—implied probability, key numbers, WOPR, CPOE, and the rest—live on `/docs/glossary` under their
`#term-<slug>` anchors.

## Related

- [Analyzer](analyzer.md): the rules, cut, callouts, and banner the Docs screens explain.
- [Slips](slips.md): the screens that carry the help bubbles.
- [Routes](../reference/routes.md): the docs and analyzer routes and their query parameters.
