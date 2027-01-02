---
id: glossary
title: Glossary
type: glossary
summary: The words this project uses, and the words to avoid.
tags: [glossary]
---

# Glossary

## Push subscription

One browser's Web Push endpoint and encryption keys, stored per device rather than per account. A person may have
several, and turning notifications off, signing out, or a `404` or `410` from the push service removes one.

_Avoid:_ push token

## Alert type

One category of push notification a person can choose to receive, such as new slips, kickoff reminders, or friends'
picks. Every message except Send test carries one type, the Notifications card on `/me` sets which types reach all of a
person's devices, and a type turned off drops every send of that kind.

_Avoid:_ notification category, push type

## Slip start

The earliest kickoff among a slip's eligible games, fixed even after it passes. A kickoff reminder is keyed to it, so a
moved kickoff or a later kickoff wave cannot send a second reminder. A slip's next deadline is different: it rolls
forward to the next kickoff still ahead.

_Avoid:_ first game, deadline

## Results check

One timed wake-up that syncs scores and grades pending legs for games sharing a kickoff time. `reminders.Sync` schedules
the first check 3 hours 15 minutes after a kickoff; while legs remain pending, `reminders.Service` queues up to seven
more 15-minute checks. A check with no pending legs stops before any ESPN call.

_Avoid:_ score poll, live timer

## Hit chance

The chance a leg lands, shown as a whole-percent pill tinted by how often it hits: 65% or better, 45% to 65%, 25% to
45%, and below 25%. It uses the fair reference when one exists and the leg's own implied chance otherwise. The tint and
the one-line summary describe the shape of the bet and never judge the pick, so a long shot gets a cooler tint, not a
worse grade. On a slip the pill also says how much of the ticket's payout the leg carries.

_Avoid:_ win probability, odds of winning

## Price tag

A single-leg tag (`Good Price`, `Fair Price`, or `Rip Off`) for what a leg's price is worth against the market. It reads
measured rows only: heavy chalk, measured two-way hold above 5%, key-number hooks, and price against the median book.
Estimated hold is a note and never moves the tag. `Good Price` needs a positive measured row and a score of 88 or
higher, `Rip Off` needs a material measured negative or two negatives, and everything else is `Fair Price`. Win
probability is not part of the score. Only `Good Price` and `Rip Off` wear a pill badge on a leg; `Fair Price` keeps its
tag for ranking, filters, replay, reports, the grouped board, and tables, while its verdict and facts sit in the leg's
Hit chance receipt under a plain "Price" heading. A leg with no price or an `OTHER` market gets no tag and no Price
heading.

_Avoid:_ edge score, value grade

## Signal

One of three Signals screen tabs: `+EV` (price at least 0.5% over a real fair reference), `Good Price` (a Price tag
earned by a positive measured row and clearing the measured bar with no material measured problem), and
`Promising Picks` (at least two of four qualifying stats cues — usage with at least a 10% and minimum absolute gap,
defense EPA matchup, vacated usage, or red-zone role — or a cold-L5 Bounce-back with favorable usage or defense, not on
a 4/5 or 5/5 hot streak, and not Rip Off; Last 5, game environment, NGS separation, and Revenge game appear as context
chips without widening the gate). A signal is a hint, not a prediction; every pick stays allowed.

_Avoid:_ lock, guaranteed pick, sure thing

## Pick conviction

The optional pre-kickoff reasoning a leg owner saves: a confidence estimate anchored to Vegas's Hit chance, up to three
reason tags, one biggest-risk tag, and a short take. Saving an estimate keeps Vegas's chance from that moment for the
Record Book calibration charts, gently nudges personal bankroll sizing, and stays hidden from opponents until Versus
picks reveal.

_Avoid:_ confidence score, pick rating

## Construction linter

The Red, Yellow, Note, and Green checks that look at how a slip's legs fit together. Red flags a real conflict, such as
a favorite spread beside a game total Under. Yellow notes a crowded, book-restricted, or pre-kickoff injury or weather
heads-up. Note is a plain count with no warning, such as two or three legs in one game on a multi-game slate. Green
marks legs that move together, such as a passing over beside a same-team receiving over. Findings name their legs and
never block a pick; the Book's cut receipt carries the note that books pay less on same-game combos.

_Avoid:_ slip checker, conflict engine

## Book's cut

The share of a fair payout the sportsbook keeps across a whole ticket, shown as dollars per `$100`. Each leg's cut uses
its measured hold or a typical hold when no two-way price exists, and the ticket cut multiplies the legs. Same-game
combos and guessed holds can make the real cut higher, so it is always an estimate.

_Avoid:_ vig stack, hold penalty

## Callout

The one problem worth raising on a slip, picked in order: a Red construction finding, then a Rip Off leg, then a long
build that pays little. A clean slip has no callout and no praise.

_Avoid:_ warning banner, verdict

## Sweat pacing

The shape of a slip's afternoon: its kickoffs grouped into Eastern-time windows from Thursday night through Monday
night, a line counting the legs in each window, and a note for a long wait or an all-in-1-PM build. Pacing never moves a
Price tag, the book's cut, or the callout.

_Avoid:_ sweat score, kickoff score

## Fair reference

The de-vigged market probability behind a leg's hit chance, resolved in order from Tier 1 or 2 sharp books, multi-book
consensus, same-book two-way quotes, or a one-way hold estimate for anytime touchdowns. When no reference exists, the
hit chance falls back to the price's implied chance. No source caps a Price tag.

## Action tier

One of three visual weights for action controls: `primary` (`.ui-btn--primary`, filled accent, at most one visible per
screen for the forward action), `secondary` (`.ui-btn--secondary`, outlined, for every other action and repeated row
action), and `quiet` (`.ui-btn--ghost` or bare text link, for ways out and dismissals). `.ui-btn--danger` is a semantic
tier excluded from primary counts; selected states keep their own fills via `aria-current`, `aria-pressed`,
`aria-checked`, `peer-checked:`, `has-[:checked]:`, or `is-active`.

_Avoid:_ accent button, CTA tier

_Avoid:_ model fair value, true probability

## Process vs. Outcome

A post-game 2x2 classification that pairs whether a settled slip was checked before kickoff and whether its Callout
fired with its `Won` or `Lost` result, so a slip that lost without a flagged problem reads as variance instead of a bad
pick: a checked slip with nothing flagged yields `Clean Hit` or `Tough Beat`, and one that fired a callout yields
`Total Bailout` or `Book Donation`. The check and callout come from replaying the slip's pre-kickoff games and odds
through the same review the slip showed before kickoff. Pushed, voided, pending, and unchecked entries are left
unclassified.

## Pick-Em

A weekly straight-up game picking mode scoped to a group, separate from shared parlay slips. Each member picks one
winner per NFL game before kickoff using cached lines and weather. Picks lock at kickoff, reveal groupmates' choices
afterward, and auto-grade from final scores with no sportsbook wagers or payout math.

_Avoid:_ confidence pool, pick'em slip

## Slip mode

How a slip is played and shown. SQLite stores `Co-Op` (one shared parlay ticket built together) or `Versus` (each member
submits a private ticket to race against each other and The House). `Single-Player` is never stored; it appears
automatically whenever a `Co-Op` slip belongs to a one-person group or has one member.

_Avoid:_ game type, group mode

## Draft slip

An uncommitted Single-Player parlay (`status = 'DRAFT'`) created lazily per person in any group so they can pick up to
20 legs across a week's upcoming games before naming and saving it. Drafts are private to their creator and stay out of
reminders, Live, Record Book, recent slips, and share links until committed as a `LOCKED` slip.

_Avoid:_ scratch slip, local draft

## Versus slip

A head-to-head slip where each member builds a private ticket of the same length under optional Hit chance rules.
Opponent picks stay hidden until first kickoff, when complete valid entries lock and reveal together and incomplete
members sit out as DNS. Leaderboards place The House between cashers and busted entries, breaking busted ties by hit
odds.

_Avoid:_ solo duel, versus mode, tournament slip

## Worst beat

One lost slip or Versus ticket that got away, linked from the member's Record Book. Co-Op slips that peaked at 50% or
more live Hit chance come first, highest peak first; then slips with no usable live history that missed by exactly one
leg, most legs first. Versus uses the one-leg rule on the member's own ticket.

_Avoid:_ bad beat, heartbreaker

## Closest call

One decided Record Book leg whose final number finished closest to its line, measured as the gap divided by that
market's typical spread so yardage props and receptions compare. Pushes, touchdown scorer bets, free-text bets, missing
games or lines, incomplete archived summaries, and legs whose saved result disagrees with the grading rules stay out.

_Avoid:_ near miss, heartbreaker

## Sweat Autopsy

A deterministic post-game breakdown of a settled Co-Op or Single-Player slip showing its peak live Hit chance (or lowest
survival dip), largest single probability swing with its play note when snapshots exist, and the deciding leg
(`Sole killer`, `Clutch leg`, or `Legs missed`). When no live snapshots were recorded, it degrades to the deciding leg
and a short headline.

_Avoid:_ post-mortem, AI recap

## Weekly Club Recap

A phone-first, on-demand summary of one settled week across a group's Co-Op slips, Versus matches, and Pick-Em picks,
paired with deterministic superlatives (`Weekly MVP`, `Cardiologist's Nightmare`, `Brutal Beat`,
`Terrorist of the Week`, and `House Slayer`). Computed from SQLite with no personal dollar wagers or extra scheduled
jobs.

_Avoid:_ Monday newsletter, AI recap

## Bankroll

One signed-in person's private ledger and spending plan across every group: manual deposits, withdrawals, and balance
adjustments reconcile with tracked settled and in-play club wagers to give available balance, suggested stake size, and
soft limit heads-ups. No page or share link ever shows another person's bankroll, and public share links show none at
all.

_Avoid:_ bank account, wallet, shared pot

## Horizon pacing

A bankroll sizing mode that spreads available balance across the current week, ET calendar month, or remaining NFL
season and the person's chosen bets per week, suggesting a per-bet stake such as `$10/bet · $20/wk to last 10 wks`.

_Avoid:_ budget mode, schedule sizing

## Boost goal

A stateless set of DraftKings or FanDuel profit-boost rules (book, boost %, `SGP`/`SGP+` shape, minimum legs, odds
floors, and optional required game) carried in pick-board query params. It surfaces live rule chips, boosted payout
previews, qualifying combos, and **My wager** prefill without blocking any pick.

_Avoid:_ promo wallet, boost mode, bonus token

## Positive expected value (+EV)

A bet whose payout beats the chance a real market fair reference says it hits (`FairProb * DecimalOdds - 1 >= 0.5%`).
Only sharp, consensus, or same-book two-way references qualify; one-way estimates never earn a `+EV` badge.

_Avoid:_ free money, guaranteed winner, lock

## Vig (hold)

The sportsbook's built-in fee on a market, measured by how far the implied chances of both sides add up past 100%. Lower
vig means more of the price goes to the bettor instead of the house.

_Avoid:_ juice tax, book fee

## Fair odds

The American odds that match a leg's de-vigged fair reference probability, showing what the bet would pay with the
sportsbook's vig removed.

_Avoid:_ true odds, model line

## SGP tax

The extra payout trim sportsbooks charge on correlated same-game parlay legs compared with multiplying their solo odds.
Even when legs move together, the offered ticket price rarely pays the full unadjusted math.

_Avoid:_ combo fee, correlation penalty

## Quick Pick

One named starting parlay card (`Clean Lines`, `Price Shopper`, `Game-Script Stack`, `All-Day Sweat`, or
`Honest Longshot`) built deterministically from cached dual-book odds for an empty slip, pick slate, game detail, or
Build target. Each card shows its book's cut, combined Hit chance, odds, and legs; **+ Add** adds the legs to the
viewer's open slots in a single batch.

_Avoid:_ starter base, auto parlay, preset ticket, template slip
