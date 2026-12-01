---
id: docs-hub
title: Docs hub
type: concept
summary: How the Docs tab explains grading, odds, badges, live progress, autograding, sources, and export, and how every inline `?` help bubble reaches the matching section.
tags: [docs, glossary, faq, help-bubbles, grading, anchors, aliases, back-link]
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
  UI["Grade, warning, odds, and live bubbles"] -->|"?from=#anchor"| Grading
  UI -->|"?from=#term-slug"| Glossary
```

The overview and glossary render from static Go structs and read no database. The grading screen reads live rule and
rubric data from `internal/analyzer`.

- **Overview (`GET /docs`)**: quick jumps, seven plain-language "How systems work" sections with stable anchors
  (`#sys-grading`, `#sys-odds`, `#sys-badges`, `#sys-live`, `#sys-autograde`, `#sys-sources`, `#sys-export`), and
  common questions.
- **Glossary (`GET /docs/glossary`)**: a static term list at `#term-<slug>` covering odds, usage, and betting ideas.
  `?q=` filters the terms in memory by name, category, summary, or example.
- **Grading & Rules (`GET /docs/grading`)**: live Build Grade ground rules (separating Vegas Implied, Fair No-Vig Est.,
  and Model Context, with Why the line is here context framing and the four-bullet Model Card at `#build-grades`),
  v2 pillar rubric (`#pillars`), leg and slip band rules (`#leg-grades`, `#slip-grade`), pick-board badge definitions
  (`#suggestions`), uncertainty badge behavior, active engine badge, v1 rubric reference, and every warning rule
  (`#rules`, `#rule-<id>`), so the guide cannot drift from live thresholds.

Every path sets `page.Tab = TabDocs` and renders the switcher, so the Docs tab stays lit and an older `/analyzer/guide`
bookmark still lands on the grading guide with its section marked.

## Retired eval screens

`GET /docs/evals` and `GET /analyzer/results` were the Grading Results screens. Both now answer `301 Moved Permanently`
to `/docs/grading`. When the old URL carried a safe `?from=` path, the redirect forwards it as
`/docs/grading?from=...` so the guide keeps its back link; every other query parameter is dropped. No switcher entry
points at either path.

## Help bubbles

Each annotation uses progressive disclosure. On slip, tray, board, and research cards, the chance and Value pills open
their receipts in place (see [Analyzer](analyzer.md#surfaces)). The round `?` bubble beside an annotation then opens
the standing explanation in Docs. The bubble sits beside the annotation, never inside a `<summary>`, because a nested
link there double-fires on mobile Safari. Tapping outside an open receipt closes it, so only one stays open on a phone.

| Annotation | `?` bubble target |
| --- | --- |
| Slip grade breakdown | `/docs/grading#slip-grade` |
| Leg grade breakdown | `/docs/grading#leg-grades` |
| Warning card | `/docs/grading#rule-<id>` |
| Pick-board badges | `/docs/grading#suggestions` |
| `nfelo` model chip | `/docs/glossary#term-nfelo` |
| Implied chance | `/docs/glossary#term-implied-prob` |
| Reference odds | `/docs/glossary#term-reference-odds` |
| Live hit chance | `/docs#sys-live` |

Each bubble appends the current screen as `?from=`. The docs page renders a `← Back` link only when `safeReturnPath`
accepts that path, so a forwarded external URL is dropped, and the switcher forwards the same path across its three
sections.

## Related

- [Analyzer](analyzer.md): the rules, grades, and banner the Docs screens explain.
- [Slips](slips.md): the screens that carry the help bubbles.
- [Routes](../reference/routes.md): the docs and analyzer routes and their query parameters.
