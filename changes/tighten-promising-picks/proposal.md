---
slug: tighten-promising-picks
status: implemented
created: "2027-01-01"
summary: Tighten Promising Picks by requiring a meaningful usage gap, excluding hot-streak lines the market already shades, and fixing eval single-book noise.
amends:
    - glossary
area: board-and-research
complexity: medium
risk: medium
---

# Tighten Promising Picks

## Context

Today `Promising Picks` flags any unpicked prop that is not tagged `Rip Off` and has at least two favorable stats cues
(last five, usage, defense EPA matchup, or teammate out). That bar is loose enough to flood the tab: across 60 final
games in the 2026 production backup (`data/prod-clone/eval-2027-01-01.db`), it surfaced
**31.1 main-line props per game** (`n = 1,869`).

Worse, the current rule shows **no measurable edge** on consensus main lines (`>= 2` books across core prop markets,
`n = 5,218`):

| Gate (consensus main lines, 60 games) | Legs | Per game | Hit rate | Edge vs market | Side-adj residual | 90% CI | ROI |
| --- | --- | --- | --- | --- | --- | --- | --- |
| **Current** (`>= 2` cues, not Rip Off) | 1,869 | 31.1 | 50.7% | +0.2% | +0.1% | [-2.1%, +2.4%] | -5.7% |

Two problems in the data explain why the existing eval report looked better than reality:

1. **Single-book outlier lines distort the eval.** 60.5% of current-gate legs in the eval (`5,877 / 9,707`) sit on
   single-book lines, including implausible alt/outlier rows (e.g. `PASS_YDS` lines of `23.5–59.5` from a single book).
   Also, the `vacated` (teammate out) cue never fires in eval (`n = 0, games = 0`) because eval does not hydrate
   archived injury lists.
2. **Two of the four cues fire on noise or shade:**
   - **Hot `L5` streaks underperform on consensus main lines.** On 5-game windows, `4–5 / 5` hits show a **-3.4%**
     side-adjusted residual (`CI90 [-6.8%, +0.2%]`; `5/5` alone is **-4.7%**), while `0–1 / 5` shows **+3.4%**
     (`CI90 [-0.1%, +7.0%]`). Books already price recent hot streaks into the line.
   - **Any `expected > actual` counts as a usage cue**, even a 1–3% rounding-level gap. Requiring at least a **10%**
     relative gap lifts the standalone usage cue from **+1.3%** (`n = 2,324`) to **+2.0%** (`n = 1,351`, `10–40%` is
     **+2.2%**).

```mermaid
flowchart LR
  TODAY["Current eval + board"] --> SINGLE["60.5% single-book outliers<br/>distort eval tiers"]
  TODAY --> NOISE["Usage fires on 1-3% gaps<br/>L5 rewards 4/5 & 5/5 hot streaks"]
  TODAY --> VAC["vacated cue: n=0 in eval<br/>(no archived injuries)"]
  NOISE --> PROM["Promising Picks: 31.1/game<br/>+0.1% adj, -5.7% ROI"]
```

**Sample honesty note:** 60 games from weeks 10–17 of one season (2026) is small. Every combined gate's 90%
game-clustered confidence interval still crosses zero. This change reduces false positives and improves precision
against the data we have; it does **not** prove a profitable edge over sportsbooks.

## Goals and non-goals

**Why now:** We have a real prod clone with 60 graded player-prop games and can replace guesswork thresholds with a
cleaner, higher-precision rule before adding more seasons.

**Goals:**

- Cut `Promising Picks` volume sharply (target ~40%+ fewer picks per game on consensus main lines) while raising
  precision (hit rate, edge vs market chance, side-adjusted residual, and ROI on the 2026 sample).
- Require a **material usage gap** (`>= 10%` relative difference between expected and actual EWMA output) before the
  usage cue counts as favorable.
- **Veto hot-streak lines** (`5`-game window with `>= 4` hits) from `Promising Picks`, since the market already shades
  them and they underperform on consensus main lines.
- Share the `Promising Picks` gate predicate between the live board and the offline eval so the two cannot drift apart.
- Fix the eval's `PromisingSummary` denominator to count consensus lines (`>= 2` books) so single-book outliers stop
  polluting future cue tuning.
- Update plain-English docs and the glossary entry for `Promising Picks` so users see an honest description of the
  tightened rule and why hot streaks are excluded.

**Non-goals:**

- Claiming `Promising Picks` beats Vegas or produces positive ROI.
- Dropping or adding entirely new cue families (e.g. weather, line movement, game script, PrizePicks divergence) on a
  60-game sample where overfitting risk is high.
- Blocking any pick or hiding the `L5` trend chart on research cards; the veto only removes the `Promising Picks` label.
- Hydrating archived injuries into the offline eval in this change (tracked separately if needed; `vacated` stays
  explicitly marked as unmeasured in eval until then).
- Changing `+EV` or `Good Price` rules, or redesigning the Signals screen layout.

**Philosophy check:** This improves **understanding** and **honesty** — fewer, sharper hints instead of 31 noisy picks
per game. It never nudges someone to bet more, never claims to beat Vegas (ROI stays negative at `-3.2%`), keeps every
pick allowed, keeps Hit chance shown as a percent beside every price, and explains the new rule in plain English.

## Decision

Tighten `Promising Picks` with two deterministic, low-parameter filters (**Option C**): require a `>= 10%` relative gap
for the usage cue, and veto legs with a hot `L5` streak (`4/5` or `5/5` hits). Move the shared gate check into the
shared signals layer so the live board and eval always agree, and restrict the eval's `PromisingSummary` to consensus
lines (`>= 2` books).

### Before

```mermaid
flowchart LR
  ROW["Prop row / eval leg"] --> CUES["4 cues: L5, Usage (any gap),<br/>Defense, Teammate out"]
  CUES --> GATE["2+ cues AND not Rip Off<br/>(duplicated in board & eval)"]
  GATE --> LIST["Promising Picks<br/>31.1/game, +0.1% adj, -5.7% ROI"]
  EVAL["Eval summary"] -. "includes single-book outliers" .-> LIST
```

### After

```mermaid
flowchart LR
  ROW["Prop row / eval leg"] --> CUES["4 cues: L5, Usage (>=10% gap),<br/>Defense, Teammate out"]
  CUES --> GATE["NEW shared gate:<br/>2+ cues, not Rip Off,<br/>AND not hot L5 (>=4/5)"]
  GATE --> LIST["Promising Picks<br/>17.8/game (-43%), +1.5% adj, -3.2% ROI"]
  EVAL["Eval summary"] -. "consensus lines only (>=2 books)" .-> LIST
```

Comparison on the 60-game consensus main-line sample:

| Candidate | Legs | Per game | Hit | Edge | Side-adj | 90% CI | ROI | ≤w14 | ≥w15 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **A: Current** (`>=2`, `!RipOff`) | 1,869 | 31.1 | 50.7% | +0.2% | +0.1% | [-2.1, +2.4] | -5.7% | +2.0% / 794 | -1.3% / 1,075 |
| B: A + hot-streak veto (`!(L5>=4/5)`) | 1,460 | 24.3 | 51.3% | +1.2% | +1.1% | [-1.2, +3.4] | -3.9% | +2.3% / 609 | +0.2% / 851 |
| **C: B + usage gap `>= 10%`** | **1,067** | **17.8** | **51.7%** | **+1.6%** | **+1.5%** | **[-1.2, +4.1]** | **-3.2%** | **+3.8% / 451** | **-0.2% / 616** |
| D: C + defense-warning veto | 951 | 15.8 | 51.5% | +1.4% | +1.3% | [-1.5, +4.5] | -3.4% | +2.9% / 408 | +0.2% / 543 |

Why **Option C** beats the obvious alternatives:

- **Option A (keep current):** Rejected — surfaces 31.1 picks/game with `+0.1%` side-adjusted edge, indistinguishable
  from random consensus main lines.
- **Option B (hot-streak veto only):** Rejected — leaves tiny 1–3% expected-vs-actual usage noise firing as a full cue.
- **Option D (add defense-warning veto):** Rejected — trims another 2 picks/game but slightly lowers hit rate, edge,
  side-adjusted residual, and ROI relative to C.
- **New cues or weighted regression score:** Rejected — 60 games is too small to fit extra weights without overfitting.

**Ratings:**

- **`complexity: medium`** because the change coordinates shared signal predicates across `signals`, `board`, `eval`,
  and plain-English docs, and adds a consensus-book count constraint inside the eval loader without changing the live
  board's own data model.
- **`risk: medium`** because existing board, signals, and eval tests assert current cue counts and `IsPromising`
  behavior, and a quiet mismatch between the board gate and eval gate would skew future calibration reports. Every rule
  is deterministic and unit-testable, with zero schema or user-data risk.

**High-level doc amendment:** Amends `glossary` (`Signal` entry) because the definition of `Promising Picks` changes
from "two or more favorable stats cues, not Rip Off" to also requiring a material usage gap and excluding hot-streak
`L5` lines.
