---
slug: week-now-and-club
status: implemented
created: "2026-12-31"
summary: The week page leads with what the viewer can act on now and closes with a compact club strip, moving recent slips and recurring schedules behind their own pages.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: slips
complexity: medium
risk: low
---

# Week: now first, club second

## Context

The week page is one stack of six sections: the active slip spotlight, Pick-Em, Group record, Recent slips, Recurring
schedules, and Members. At `412 × 915` the reference review shows the spotlight, Pick-Em, Group record, and four recent
slips, with recurring schedules starting at the fold and Members below it.

Most of that is reference material. Recent slips repeats the Record Book, and the page links to the Record Book three
times (the record card, the latest recap link, and the full record book link). Recurring schedules is a settings list
that rarely changes. A friend opening the app on Sunday wants the first section: the slip, whether it is locked, and the
one button that moves it forward.

## Goals and non-goals

**Why now:** the page is the app's home and the only screen every member sees every day. Its shape decides how long it
takes to answer "what do I do next", and the fix is a rearrangement, not new features.

**Goals:**

- The week page has two parts. Now: the active slip with its next action, the live strip when a slip is live, and
  Pick-Em when it is open. Club: a compact strip with the group's record, the latest recap, the member count, and one
  link to the Record Book.
- Recent slips and recurring schedules leave the page for the Record Book and the groups page, which already own that
  material. Nothing is deleted and every link that exists today still resolves.
- Solo, shared, and outsider weeks all read the same way, including the empty states for a group with no slip, no
  finished slips, and no schedule.
- The first item still starts within the phone budget, and the page gets shorter, not longer.

**Non-goals:**

- No change to the spotlight ticket card, the slip page, or the Record Book pages.
- No change to how recurring schedules work or are created.
- No new data on the page, no new cards, and no removal of any action.
- No change to the tab model. Record Book stays reachable from the club strip.

**Philosophy check:** this puts the slip, its chance, and the next step first and pushes the record-keeping down the
page. It adds nothing that invites a bet and removes nothing that warns about one.

## Decision

Restructure the week page into Now and Club, and move the two reference lists to the pages that already own them.

### Before

```mermaid
flowchart LR
  WEEK["Week page"] --> S1["Active slip spotlight"]
  WEEK --> S2["Pick-Em"]
  WEEK --> S3["Group record<br/>3 links to Record Book"]
  WEEK --> S4["Recent slips (4 rows)"]
  WEEK --> S5["Recurring schedules"]
  WEEK --> S6["Members"]
```

### After

```mermaid
flowchart LR
  WEEK["Week page"] --> NOW["Now: active slip and next action,<br/>live strip, Pick-Em when open"]
  WEEK --> CLUB["NEW: Club strip: record, latest recap,<br/>member count, one Record Book link"]
  S4["Recent slips"] --> RECORD["Record Book<br/>already owns this"]
  S5["Recurring schedules"] --> GROUPS["Groups page<br/>already owns this"]
  CLUB --> RECORD
```

Two tiers beat the obvious alternatives:

- **Reorder only.** Rejected: the page stays as long, and the reference lists still sit between the slip and the
  members.
- **Collapse the reference sections behind disclosures.** Rejected: it hides material in a way that costs a tap for the
  few people who want it and still leaves six headings on the page.
- **Add tabs inside Week.** Rejected: a second navigation model inside a page that already sits under a tab.

`complexity: medium` because the change touches the week view model and template together, several existing tests pin
the sections by their copy, and the empty states for solo, shared, and outsider groups each have to keep working.

`risk: low` because the change is one page, everything moved stays reachable, and the landing tests, the week tests, and
the phone audit all fail loudly on a missing section or a broken link.
