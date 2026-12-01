---
slug: leg-value-tags
status: implementing
created: "2026-12-01"
summary: Replace single-leg A–F Value grades with three data-calibrated price tags (Good Price, Fair Price, Rip Off) while keeping the underlying score and A–F Parlay grades intact.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-01T18:29:54Z"
area: analyzer
amends:
    - architecture
    - glossary
complexity: medium
risk: low
---

# Replace single-leg Value letters with price tags

## Context

Single-leg Value ratings currently map a deterministic market-price score (starting at 90) onto a five-letter `A`–`F`
scale (`A` 85–100, `B` 73–84, `C` 60–72, `D` 48–59, `F` < 48). In practice, five letters do not fit how real sportsbook
prices distribute.

Across Weeks 10–12 of production data (43 NFL games, 47,729 odds rows, 3,438 dual-book board legs on DraftKings, and 18
graded user slip legs), 99.4% of the board piles into just two letters:

| Letter | Score band | DraftKings board (n = 3,438) | Real user legs (n = 18) | What lands here |
| --- | --- | --- | --- | --- |
| `A` | 85–100 | 2,237 (65.1%) | 12 (66.7%) | Almost every spread, total, and standard two-way prop (scores 86–90) |
| `B` | 73–84 | 1,179 (34.3%) | 6 (33.3%) | Anytime TDs (1,102 at score 76 from 12% hold) plus short-priced props and mild chalk (80–84) |
| `C` | 60–72 | 10 (0.3%) | 0 (0.0%) | Heavy chalk (`-319` to `-543`) and chalk-taxed Anytime TDs (`-260` to `-295`) |
| `D` | 48–59 | 11 (0.3%) | 0 (0.0%) | Extreme chalk (`-650` to `-1460`) |
| `F` | < 48 | 1 (0.0%) | 0 (0.0%) | Extreme chalk (`-1040`) plus short price |

This creates three problems:

- **Grade inflation kills signal.** Calling 65% of the board an `A` blurs genuinely low-vig or market-beating lines
  (`≥ 88`) together with ordinary 7%-hold props (`85–87`), and lets two-thirds of the slate qualify for "Cleanest
  builds" highlights.
- **Dead filter buckets.** On the research explorer, `C`, `D`, and `F` chips sit at zero or single digits while `A` and
  `B` hold almost everything.
- **Letter confusion.** Both single legs and whole slips use `A`–`F`, so a leg's price check looks like a school report
  card or a pick recommendation instead of a plain read on whether the price is good, fair, or a rip-off.

Today's shape:

```mermaid
flowchart LR
  Odds["Cached multi-book odds"] --> Score["Single-leg Value score (base 90)"]
  Score --> Letters["5-tier A–F Value grade<br/>65% A · 34% B · 0.6% C–F"]
  Score --> Parlay["A–F Parlay grade"]
  Letters --> Pills["Leg pills (slip, tray, board, research)"]
  Letters --> Highlights["Highlights (all A legs)"]
  Letters --> Explorer["Explorer (5 letter chips)"]
```

## Goals and non-goals

**Goals:**

- Replace single-leg `A`–`F` Value letters with three plain-English price tags calibrated to recent production data:
  **Good Price**, **Fair Price**, and **Rip Off**.
- Split the board into a balanced, actionable distribution (~22–29% Good Price, ~36% Fair Price, ~35–42% Rip Off) so
  good values stand out and rip-offs are easy to skip.
- Make **Rip Off** catch real book taxes people actually encounter — heavy chalk (`-251`+), props priced worse than the
  market median, bad hooks with drag, and high-vig 12%-hold Anytime TDs — while still keeping every pick allowed.
- Keep the pill short and readable at 375 px phone width beside the hit-chance percent, opening the same explanation
  receipt.
- Keep **Parlay grade** as `A`–`F` so whole-slip build quality and Record Book Process vs. Outcome stay clear and
  distinct from single-leg price checks.

**Non-goals:**

- Changing the underlying single-leg Value score formula, point weights, or explanation rows.
- Changing `ParlayGrade` scoring, its `A`–`F` bands, or Record Book Process vs. Outcome classifications.
- Changing Hit chance, Sweat pacing, or the Construction linter.
- Adding new odds sources, bookmakers, or API calls.

## Decision

Replace single-leg `A`–`F` Value letters with three price tags mapped from the existing deterministic Value score:
**Good Price** (`≥ 88`), **Fair Price** (`85–87`), and **Rip Off** (`≤ 84`), while keeping the numeric score as the
input to the `A`–`F` Parlay grade.

### Before

```mermaid
flowchart LR
  Score["Value score (base 90)"] --> Letter["A / B / C / D / F<br/>(≥85 / 73 / 60 / 48 / <48)"]
  Letter --> LegUI["Leg pills & receipts"]
  Letter --> Hi["Highlights: A legs (65%)"]
  Letter --> Exp["Explorer: 5 letter chips"]
  Score --> Parlay["Parlay grade (A–F)"]
```

### After

```mermaid
flowchart LR
  Score["Value score (base 90)"] --> Tag["Price tag (NEW)<br/>Good Price ≥88 · Fair Price 85–87 · Rip Off ≤84"]
  Tag --> LegUI["Leg pills & receipts (tag + verdict)"]
  Tag --> Hi["Highlights: Good Price legs (~22–29%)"]
  Tag --> Exp["Explorer: 3 price-tag chips"]
  Score --> Parlay["Parlay grade (A–F, unchanged)"]
```

### Data-backed cutpoints

On Weeks 10–12 production slates (3,438 dual-book legs) and real user picks (18 graded legs), `≥ 88` / `85–87` / `≤ 84`
splits the board into three roughly even, meaningful tiers:

| Price tag | Score band | DraftKings (n = 3,438) | FanDuel (n = 3,438) | Real user legs (n = 18) | What it captures |
| --- | --- | --- | --- | --- | --- |
| **Good Price** | `≥ 88` | 990 (28.8%) | 756 (22.0%) | 7 (38.9%) | Low-hold game lines (≤ 6% hold), sharper yardage props, good-side key numbers, or props beating the market median |
| **Fair Price** | `85–87` | 1,247 (36.3%) | 1,247 (36.3%) | 5 (27.8%) | Ordinary ~7%-hold two-way props priced at the market median with no chalk tax or bad hook |
| **Rip Off** | `≤ 84` | 1,201 (34.9%) | 1,435 (41.7%) | 6 (33.3%) | Heavy chalk (`-251`+), props priced worse than the market median, high-hold markets (8%+), and 12%-hold Anytime TDs |

Excluding Anytime TDs (which sit at 12% baseline hold), standard two-way markets split 42.5% **Good Price**, 53.5%
**Fair Price**, and 4.1% **Rip Off** on DraftKings — so **Rip Off** fires on genuine price leaks across both main
markets and high-vig TD props.

### Why this beats the alternatives

- **Wider Fair Price bands (`76–89`)** pile 92.9% of the board into **Fair Price** and leave **Rip Off** at 0.7% (0 of
  18 real user legs), which fails to call out overpriced props, `-255` chalk, or 12%-vig Anytime TDs.
- **Two tags (`Fair Price` / `Rip Off`)** drop the positive signal needed to separate the sharpest ~22–29% of lines from
  ordinary 7%-hold props in highlights and explorer filters.
- **Re-scaling the underlying score to force a bell curve across `A`–`F`** adds artificial spread where sportsbook
  pricing is naturally clustered, and still keeps school-grade confusion between leg prices and the slip-level Parlay
  grade.

### Ratings and doc amendments

- **Complexity (`medium`):** Coordinates a vocabulary and bucketing change across analyzer scoring, verdict copy,
  catalog docs, board highlights, explorer filters, and phone-width web pills while keeping the numeric score contract
  intact for Parlay grades.
- **Risk (`low`):** Blast radius is limited to single-leg presentation and board filtering with no persistence or API
  changes, and deterministic unit tests cover scoring, verdicts, catalog consistency, highlights, explorer filters, and
  template copy.
- **Amends `architecture`:** Updates the Grading and review diagram and prose so single-leg outputs describe price tags
  rather than three letter grades.
- **Amends `glossary`:** Redefines the single-leg Value term from an `A`–`F` letter grade to the three-tag price rating
  and updates the Parlay grade cross-reference.
