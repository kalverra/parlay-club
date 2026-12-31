---
slug: always-add-a-visible-leg
status: implementing
created: "2026-12-31"
summary: Any leg a person can see can be added, and when no slip can take it the app starts that person's own private draft instead of dead-ending.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-31T18:01:24Z"
area: board-and-research
amends: [glossary]
complexity: medium
risk: medium
---

# Always add a leg you can see

## Context

A leg can be a dead end today. The bet research page draws its `Add to slip` block only when it can find an open club
slip that still owes that person legs. Anything else and it renders no add control and no reason at all.

- **Draft slips are invisible.** A person playing alone builds in a draft slip, and the page's slip lookup never returns
  drafts.
- **Slips past the pick step are skipped.** Full slip, waiting on friends, ready to finalize, a complete Versus entry.
- **Out-of-slate games are skipped.** A custom slip that does not list this game cannot take it.

The shared `Add to slip` chooser on other screens is closer, but it still stops. It offers `+ Start a draft` only in a
solo group. In a shared club with nothing open it says "No open slips in your pick step have room for this game" and
links to `+ New slip`. So in a shared group there is no way to keep a leg you are looking at, short of naming and
creating a slip first.

The fallback already exists and is almost right. A draft is one private ticket per person per group per week, up to 20
legs, hidden from the group, reminders, Live, the Record Book, and share links until the person saves it. Only its
solo-group gate stands in the way.

Who hits this: solo builders on a draft, which is the reported case (a Week 16 Promising Picks row opened research and
there was no way to add the pick); anyone whose club slip is full or waiting; and anyone in a shared group with no open
slip. One rule never beats kickoff, and that stays true here: a leg whose game has started still cannot be added.

## Goals and non-goals

**Why now:** Research is where a person decides, and the dead end sits exactly there. The app already knows how to keep
a leg in a private draft; it just refuses in half the cases.

**Goals:**

- Any leg a person can see, whose game has not kicked off, has an add.
- The current slip comes first whenever it can take the leg, and other eligible open slips stay available.
- When no slip can take the leg, one tap starts or reuses that person's own draft and adds the leg there. This works in
  a shared group as well as a solo one.
- A draft stays private. Nothing about it reaches the group, reminders, Live, the Record Book, or a share link until the
  person saves it.
- When even a draft cannot take the leg, the screen says why in one plain line.
- Every surface that shows legs follows one rule and one wording, so a new slip kind or rule cannot make them disagree.

**Non-goals:**

- Kickoff, lock, and Versus rules, the 20-leg draft cap, or grading.
- Suggesting a bet, a size, or a slip. The fallback appears only after a person taps add on a leg they opened.
- Changing how a saved slip is created, named, or shared.
- Changing price, chance, or analyzer copy.

**Philosophy check:** this lowers the friction on keeping a pick someone already chose to look at. It still never
suggests a leg, a stake, or a slip, and it places no bet. Every price keeps its chance beside it as a percent, and the
one new sentence in the remaining dead end is plain. The tension is honest: an easier add is a small nudge toward more
legs. It is held in check by keeping every warning as it is, leaving the draft cap and the privacy of a draft alone, and
never prompting for a second leg.

## Decision

Every leg a person can see can be added, and when no slip can take it the app starts that person's own private draft
instead of dead-ending.

### Before

```mermaid
flowchart LR
  ROW["Board or Promising Picks row"] -->|"+ Add"| SLIP["Current slip<br/>works from the row"]
  ROW -->|"research link"| BET["Bet research page"]
  BET --> LOOKUP["An open club slip that still owes legs?"]
  LOOKUP -->|"found"| ADD["Add to slip"]
  LOOKUP -->|"draft, full, out of slate"| SILENT["Nothing at all:<br/>no add, no reason"]
  SHEET["Add to slip chooser"] -->|"solo group"| DRAFT["Start a draft"]
  SHEET -->|"shared group, nothing open"| STOP["A reason and a New slip link"]
```

### After

```mermaid
flowchart LR
  LEG["Any leg a person can see<br/>game not kicked off"] --> TAP["+ Add"]
  TAP --> ACTIVE["Current slip,<br/>when it can take the leg"]
  TAP --> OTHERS["Other eligible open slips"]
  TAP --> NEW["NEW: no slip can take it,<br/>so start or reuse their own draft"]
  NEW --> MINE["Private draft:<br/>hidden from the group until saved"]
  LEG -->|"game kicked off"| WHY["One line saying why"]
  RULE["One shared rule and wording"] --> ACTIVE
  RULE --> OTHERS
  RULE --> NEW
```

A private draft as the universal fallback beats the obvious alternatives:

- **Only fix the bet research page.** Rejected: the chooser, player lines, and rows on a full slip keep the same dead
  end, and "a leg I can see" should not depend on which screen it is on.
- **Keep drafts solo-only and offer `+ New slip` in shared groups.** Rejected: it asks a person to name and scope a slip
  when all they wanted was to keep the leg in front of them.
- **Always start a fresh draft, never the current slip.** Rejected: a person with a club slip should still add to it.
  The draft is the fallback, not the default.
- **Hide legs that cannot be added.** Rejected: it hides research and prices to avoid writing one sentence.

`complexity: medium` because one rule has to reach every surface that shows legs, and the fallback lifts the solo-only
gate on drafts, so a worker must hold which reads keep a draft private from its group. Nothing new is stored.

`risk: medium` because the change adds leg writes from more places, and drafts will now exist inside shared groups. A
mistake shows up as an add that lands on the wrong slip, a draft that leaks into a group's lists, or a refused tap. The
offer and the add route are covered by server-rendered tests, so the privacy boundary gets most of the review attention.

The glossary defines a draft slip as one "created lazily in a solo group," so that entry changes with this change.
