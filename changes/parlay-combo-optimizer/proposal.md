---
slug: parlay-combo-optimizer
status: implementing
created: "2026-12-10"
summary: Add a deterministic plain-Go combinatorial optimizer that builds or completes target-size parlays from cached board signals to balance Hit chance, low ticket hold, and Construction linter fit.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-10T18:48:29Z"
area: analyzer
complexity: medium
risk: low
---

# Deterministic multi-leg parlay combo optimizer

## Context

Today, the highlights strip builds 2- and 3-leg combos greedily from top `Good Price` legs, dropping sets with Red
findings and ranking what remains by **Parlay grade**. Once a slip already has legs, **Best fits for this slip** only
scores single-leg additions, leaving multi-leg combos disconnected from the open slip.

That leaves a gap for friend groups that want a specific ticket size—such as a 4-, 5-, or 6-leg group parlay where every
member gets a pick—or want to fill the remaining open slots on an existing ticket without manually checking dozens of
combinations. Picking legs one by one often compounds vig across high-hold props, clusters legs into one game, or misses
cleaner cross-game and Green-stack combinations that give the group a meaningfully better shot at finally hitting a
ticket.

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Greedy["Greedy 2–3 Leg Combos (ignores open slip)"]
  OpenSlip["Open Slip Legs"] --> Single["Single-Leg Best Fits Only"]
  Goal["Target 4–6 Leg Group Ticket"] -. "no joint combo search" .-> Members["Manual Trial and Error"]
```

## Goals and non-goals

**Why now:** All the ingredients—de-vigged **Hit chance**, **Price tag** scores, market hold, **Parlay grade**,
**Construction linter** rules, and **Safe / Balanced / Longshot** risk modes—already live in deterministic plain Go over
cached SQLite odds. Combining them in a bounded combinatorial search lets groups explore the cleanest multi-leg
constructions for any target leg count without adding an LLM or spending odds credits.

**Goals:**

- Add a pure, deterministic combinatorial solver that takes cached board signals, an optional set of existing open-slip
  legs, a target leg count (2 to 6 legs), and a risk posture (**Safe**, **Balanced**, or **Longshot**), and returns a
  small set of distinct, well-constructed multi-leg parlay suggestions.
- Optimize combinations jointly over existing analyzer metrics rather than greedy per-leg sorting:
  - Keep **Price tag** quality (`Good Price`, falling back to `Fair Price` only when scarce, never heavy-chalk `Rip Off`
    traps).
  - Exclude any combination that introduces a Red **Construction linter** conflict, penalize Yellow crowding, and reward
    clean cross-game diversification or Green stacks where appropriate.
  - Trade off combined **Hit chance**, total ticket hold (vig stack), and payout according to the chosen risk posture
    (for example, **Safe** maximizes combined **Hit chance** and minimizes vig stack for the requested leg count).
- Enforce a strict bounded candidate pool and latency budget so full-slate optimization stays fast on a single Cloud Run
  instance with zero external API calls.
- Expose the optimizer cleanly in a phone-first UI surface (so members can pick a target leg count and add suggested
  legs to an open slip) and make the solver directly callable by the offline eval runner for backtesting.

**Non-goals:**

- Adding generative LLM calls, machine-learning models, or predictive overlays that try to beat closing sportsbook
  lines.
- Changing how **Hit chance**, **Price tag**, **Parlay grade**, or **Construction linter** rules are scored.
- Auto-adding legs to a slip without a member's tap, or blocking any manual pick.
- Modeling exact sportsbook same-game parlay payout discounts (continue surfacing the linter's existing same-game note).

## Decision

### Before

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Highlights["Highlights Selector (2–3 leg greedy combos)"]
  OpenSlip["Open Slip Legs"] --> SingleFit["Single-Leg Fit Check"]
  Highlights --> Strip["Highlights Strip"]
  SingleFit --> Strip
```

### After

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Prefilter["Bounded Candidate Prefilter [new]"]
  OpenSlip["Open Slip Legs"] --> Solver["Deterministic Combo Optimizer [new]"]
  Target["Target Leg Count (2–6) + Risk Mode [new]"] --> Solver
  Prefilter --> Solver
  Analyzer["ReviewSlip & Construction Linter"] --> Solver
  Solver --> Strip["Multi-Leg Builder UI [new]"]
  Solver --> Eval["Offline Eval Backtesting [new]"]
```

Build a pure, bounded combinatorial parlay optimizer in plain Go that prefilters cached board legs by **Price tag** and
risk posture, searches multi-leg combinations against `ReviewSlip` and the **Construction linter** (including any legs
already on an open slip), and ranks distinct ticket builds by risk-weighted **Hit chance**, low ticket hold, and
construction cleanliness.

Using a deterministic combinatorial solver over cached market math beats calling an LLM because it is instant, free,
reproducible, calibrated to de-vigged market probabilities, and directly backtestable in the offline eval suite.
Prefiltering to a bounded pool before searching combinations beats exhaustive brute force over the whole slate because
it keeps worst-case latency well within Cloud Run request budgets while still exploring cross-game and stacked builds
that greedy single-leg ranking misses.

`complexity: medium` fits because the change coordinates bounded candidate prefiltering, multi-leg search scoring
against `ReviewSlip` and the **Construction linter**, and a phone-first builder UI while maintaining strict request
latency and deterministic tie-breaking. `risk: low` fits because it is a pure read-only computation over cached SQLite
signals with no schema changes, no external calls, and no grading mutations, and is verifiable through deterministic
unit, invariant, and latency-budget tests.
