---
slug: one-accent-per-screen
status: implemented
created: "2026-12-31"
summary: Each screen carries at most one filled accent action, with everything else on a second or third tier, so the main thing to do on a screen is the one filled button.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: ui-and-notifications
amends:
    - architecture
complexity: medium
risk: medium
---

# One filled accent per screen

## Context

The filled accent color means "this is the main thing", and today it is used for a lot of things at once: primary
buttons, active chips, the active tab rail, selected radio choices, and stamped badges. So a screen can carry several
filled controls. The bankroll screen shows three: the selected Deposit choice, Add entry, and the selected sizing
option. The week header can show two buttons at once. Pick screens carry the dock's ticket stub beside active chips.

When everything is primary, nothing is. A friend on a phone has to read every filled control to work out which one moves
the task forward, and the choice controls (Deposit or Withdraw, which sizing rule) use the same weight as the commit
button they feed.

## Goals and non-goals

**Why now:** it is a rule that every later screen can follow, and it costs no layout. It also settles which tier a
control gets before new screens are built, instead of after.

**Goals:**

- Three tiers with names: primary (filled accent), secondary (outlined), quiet (text).
- At most one primary action control is visible on a screen at a time. The screen's main forward action is the primary
  one; choices that feed it, and every other action, are secondary or quiet.
- Selected states (the active tab rail, an active chip, a selected radio) remain filled or marked as they are, since
  they report state rather than offer an action. The rule counts actions.
- Every tier passes the contrast floor in every theme, and the tiers use tokens, not one-off classes.
- The phone audit gains a check that counts primary action controls per screen and fails on more than one, so the rule
  is enforced rather than remembered.

**Non-goals:**

- No removal of any action, control, or piece of information.
- No change to semantic colors: danger, warning, positive, and grade stamps keep their meanings.
- No change to the active tab rail or to what "selected" looks like, beyond the rule that selection is not an action.
- No change to touch targets, density, or row budgets.
- No change to any price, chance, or warning.

**Philosophy check:** making one action obvious per screen reduces the effort of every task without adding anything that
invites a bet. Nothing that warns about a bet is demoted.

## Decision

Define the three tiers as tokens, demote every non-main action to secondary or quiet, and add an audit check that fails
when a screen shows more than one primary action.

### Before

```mermaid
flowchart LR
  SCREEN["Screen"] --> A["Filled: Deposit choice"]
  SCREEN --> B["Filled: Add entry"]
  SCREEN --> C["Filled: sizing choice"]
  SCREEN --> D["Filled: another action"]
```

### After

```mermaid
flowchart LR
  SCREEN["Screen"] --> MAIN["Primary, filled: the one action<br/>that moves the task forward"]
  SCREEN --> CHOICE["Secondary, outlined: choices that feed it"]
  SCREEN --> OTHER["Quiet, text: everything else"]
  AUDIT["NEW: audit counts primary actions<br/>per screen and fails on more than one"] -.-> SCREEN
```

A countable rule beats the obvious alternatives:

- **A guideline in a doc.** Rejected: nothing checks it, and the next screen will drift the same way.
- **Darken the accent and keep using it everywhere.** Rejected: weight is the signal, and a darker orange still says
  "main thing" five times.
- **Remove the filled style from choices entirely.** Rejected: a selected choice has to look selected; the rule is about
  actions, and selection keeps its own styling.

`complexity: medium` because the tiers have to be defined once in the component layer and then applied across every
screen that has more than one filled action, and the audit check needs to recognize what counts as a primary action
control in markup that varies by screen.

`risk: medium` because it changes how every screen's controls look, and the audit's existing allowance entries are keyed
to selectors that will move when controls change tier. A mistake shows up as a main action that no longer looks main, or
an audit check that miscounts and fails a screen for the wrong reason.

The architecture doc's phone layout section records the tiers and the one-primary-action rule as a shared invariant, so
later screens inherit it.
