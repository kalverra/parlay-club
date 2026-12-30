---
slug: measure-ticket-chance
status: implementing
created: "2026-12-30"
summary: Measure predicted ticket hit chance against archived results, with cross-game tickets as the control, and keep a lift estimate for every same-game pair archetype we can score, so a corrected chance can be judged on evidence.
accepted_by:
    - adam
accepted_at: "2026-12-30T20:02:39Z"
area: evals
complexity: medium
risk: low
---

# Measure ticket hit chance against the archive

## Context

Today a ticket's hit chance is the product of its legs' chances, both before kickoff and live. For legs in one game that
product can be wrong. In the 2026-12-29 archive a same-player stack (receiving yards over plus that same player's
receptions over) landed together about 35% of the time, against 20% if the two were unrelated (about 1,270 pairs across
98 games). A quarterback's passing yards over plus his own receiver's yards over landed 29% against 23%.

The offline evaluator already settles sampled two-to-six-leg tickets over that archive (120 games, 103 of them final)
and already computes pair lifts. Five gaps stop it from answering whether the product is off on tickets:

- **No ticket calibration.** It records whether each sampled ticket won, never what chance we predicted for it, so
  nothing compares the product with what happened.
- **Nothing separates correlation from leg bias.** A ticket can miss because its legs move together or because each leg
  was a little off to begin with. This season Unders beat their predicted chance and Overs fell short. In a trial run,
  two-leg all-Under tickets beat the product by about 7 points in one game *and* across different games, so that gap is
  not correlation at all. Without a cross-game control we would "correct" the wrong thing.
- **The sample hides the effect.** Same-game tickets are drawn at random, so legs that help each other and legs that
  fight each other cancel out. Only 1,750 of the 8,750 sampled tickets are same-game, and 9 of the 700 with five or six
  legs won.
- **Duplicate legs.** In 41 of the 101 games with odds, many props are loaded twice: once with a team and once without.
  That counts about 2,400 of 61,749 settled legs twice and files real same-player and same-team pairs under a vague
  "same game" label.
- **A discovery filter, not an input.** The pair table keeps only archetypes whose interval clears zero: 325 of the
  roughly 2,760 with at least 30 pairs. A chance calculation needs an estimate for every pair it meets, or an honest
  "not measured". The interval also treats pairs as independent draws, which makes it too narrow for some archetypes and
  more than twice too wide for others.

Coverage bounds what any of this can say. The archive spans seven weeks. Settled game-line legs are thin (288 totals,
278 spreads, 120 moneylines against 20,491 receiving-yards legs), so most spread and total pairs cannot be scored yet.
"We cannot tell yet" is a likely and acceptable answer for longer tickets.

Why now: we are deciding whether to correct the ticket chance members see. That decision needs evidence, and this is the
only place we can get it at NFL scale. The group's own wagers (28 in the last five weeks) cannot calibrate anything.

## Goals and non-goals

**Goals:**

- One player's prop counts once per game, with its team filled in when the archive knows it.
- The eval report compares predicted chance with actual hit rate for sampled tickets, bucketed by chance, split by
  same-game and cross-game and by whether the legs all lean one way (all Over, all Under) or mix, with ticket, game, and
  win counts.
- Each same-game gap is shown beside the cross-game gap for the same kind of ticket. The difference is the part that
  sharing a game explains, and it carries its own interval.
- Every same-game pair archetype with enough pairs *and* enough games carries a lift estimate and an interval, shrunk
  toward independence. A pair whose teams we do not know is left out rather than mislabeled.
- Every interval treats the game, not the pair or ticket, as the unit of evidence.
- The Market-wide eval page shows the ticket calibration beside the existing leg calibration, in words a member can
  follow.
- A report in the old shape is never served as if it were the new one.

**Non-goals:**

- No change to the hit chance, Price tag, Parlay grade, or anything else a member sees on a slip. This measures; it does
  not ship.
- No correlation correction in the app, no pre-placement same-game price, no fitted book margin, and no live-chance
  change.
- No fix for the Over and Under leg bias. We report it and keep it out of the correlation number.
- No change to the synthetic Parlay grade sample beyond what removing duplicate legs does to it.
- No new scheduled jobs, provider calls, or credit spend. The evaluator stays offline and read-only.
- No external-picks or sportsbook-quote analysis here.

**What would settle it:** a later change to correct the ticket chance is worth proposing if the same-game excess clears
zero for two-to-three-leg or four-to-six-leg tickets. If it does not, we wait for more weeks.

**Philosophy check:** nothing on a slip changes, so nothing here can nudge a bet or read as an edge. The eval page gains
one section. An "all Under tickets beat the math" row could read as a tip, so the page must say it is seven weeks of one
season and describes our math, not a way to win.

## Decision

Measure sampled tickets' predicted chance against whether they hit, with cross-game tickets as the control, and keep a
shrunk lift with a by-game interval for every same-game pair archetype the archive can score.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    ARCHIVE[("Archived pre-kickoff slate")] --> LEGS["Leg calibration<br/>predicted vs actual"]
    ARCHIVE --> PAIRS["Pair lifts<br/>kept only when the interval clears zero"]
    ARCHIVE --> TICKETS["Sampled 2-6 leg tickets<br/>settled won or lost"]
    TICKETS --> GRADES["Parlay grade report"]
    LEGS --> PAGE["Market-wide eval page"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    ARCHIVE[("Archived pre-kickoff slate")] --> CLEAN["One leg per player prop<br/>team filled in when known (changed)"]
    CLEAN --> LEGS["Leg calibration<br/>predicted vs actual"]
    CLEAN --> PAIRS["Pair lifts for every scored archetype<br/>shrunk, with by-game intervals (changed)"]
    CLEAN --> SAME["Same-game tickets<br/>all Over, all Under, mixed (new)"]
    CLEAN --> CROSS["Cross-game tickets of the same kind<br/>the control (new)"]
    SAME --> TCAL["Ticket calibration<br/>predicted vs actual, and the same-game excess (new)"]
    CROSS --> TCAL
    CLEAN --> TICKETS["Parlay grade sample"] --> GRADES["Parlay grade report"]
    LEGS --> PAGE["Market-wide eval page (changed)"]
    TCAL --> PAGE
  end
```

This beats the obvious alternatives:

- **Correct the ticket chance first and measure later.** Rejected: we would ship a number we cannot show is better, and
  the SGP guardrails ADR lists pre-placement same-game math as a non-goal, so it deserves its own decision rather than a
  side effect.
- **Add the predicted chance to the tickets we already sample.** Rejected: it is the smallest change, but that sample
  mixes legs that help and legs that hurt, has too few same-game wins, and has no control, so it would answer "no
  problem" whether or not there is one.
- **Calibrate against book prices.** Rejected: a parlay price has no other side to de-vig against, so turning it into a
  chance needs a margin we do not know.
- **Calibrate on the group's own slips.** Rejected: 28 wagers over five weeks is not a sample.
- **Keep the clears-zero filter and treat everything else as independent.** Rejected: it hides exactly the pairs whose
  correction is small but real, and it makes an unmeasured pair look like a measured one.

`complexity: medium` because the change spans the archive loader, the evaluator, its CLI report, the cached snapshot
contract, and the eval page, and it introduces two statistical ideas (by-game intervals and shrinkage toward
independence) that have to be defined once and used the same way everywhere. `risk: low` because the evaluator is
offline and read-only: a mistake shows up as a wrong report number that fixtures with known answers should catch, never
as changed behavior or lost data. Two side effects are visible. Existing eval numbers move a little once duplicate legs
are gone, and the next deploy computes a fresh report before it rolls out.

This does not amend the SGP guardrails ADR. A later change that corrects the chance members see will.
