---
id: glossary
title: Glossary
type: glossary
summary: The words this project uses, and the words to avoid.
tags: [glossary]
---

# Glossary

<!--
  One ## heading per term. The body is the definition, then an optional _Avoid:_ line. Add a term when you coin it;
  never reword or remove an existing term without a change that amends this doc. Terms must be unique ignoring case,
  and every term needs a definition.
-->

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree, from start to the final gate.

_Avoid:_ job, session
```

## Push subscription

One browser's Web Push endpoint and encryption keys, stored per device rather than per account. A person may have
several, and turning notifications off, signing out, or a `404` or `410` from the push service removes one.

_Avoid:_ push token

## Slip start

The earliest kickoff among a slip's eligible games, fixed even after it passes. A kickoff reminder is keyed to it, so a
moved kickoff or a later kickoff wave cannot send a second reminder. A slip's next deadline is different: it rolls
forward to the next kickoff still ahead.

_Avoid:_ first game, deadline

## Build grade

A pre-kickoff letter grade (`A` through `F` with `+`/`-` subdivisions and a two-word descriptor) that scores price
against the fair reference, script fit, and unpriced risk (no priced-in context). It measures structural quality, not
predictive edge over Vegas.

_Avoid:_ edge score, lock

## Fair reference

The de-vigged market probability (`FairRef`) used to score a leg or slip, resolved in order from Tier 1/2 sharp books,
Tier 3 consensus, Tier 4 same-book two-way quotes, or a one-way hold estimate for `ANYTIME_TD`. Legs with none receive
no letter grade.

_Avoid:_ model fair value, true probability

## Correlation tax

The payout shave a sportsbook takes on a same-game parlay relative to multiplying the legs' independent odds, expressed
as a percentage.

## Process vs. Outcome

A post-game 2x2 classification pairing price-based pre-kickoff process—a fair-priced build grade (`A`–`B`) versus a
steep-priced build grade (`C`–`F`)—with a settled `Won` or `Lost` result: `Clean Hit`, `Tough Beat`, `Total Bailout`, or
`Book Donation`. Pushed, voided, pending, and ungraded entries are left unclassified.

## Model lean

An independent probability (`ModelLean`) from `v2 prop model` (requiring player stats, `GamesPlayed >= 1`, and at
least 75% non-NaN features) or `nfelo` (`nfelo:SPREAD`, `nfelo:ML`) shown alongside the market's fair reference. By
default it is explain-only; it shifts a leg's grade probability (by at most `MaxLeanShift`, `0.04`) only when that
market's real-line gate passes.

_Avoid:_ edge, +EV

## Real-line gate

A per-market validation check in `internal/modelv2/artifacts/gates.json` bound to the embedded artifact's
`ArtifactSHA256`. A market passes only when offline replay on archived pre-kickoff lines (`data_source == "archive"`)
meets `Samples >= 250`, positive `LogLossSkill` and `FlatROI`, and evaluation weeks strictly after `CalWeeks`; missing,
malformed, or hash-mismatched gates leave every market explain-only.
