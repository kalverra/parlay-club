---
slug: share-page-front-door
status: designed
created: "2026-12-31"
summary: The signed-out share page gains a short neutral line explaining what Sunday Parlay Club is and a sign-in link that returns to the shared slip.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: slips
complexity: low
risk: low
---

# Share page as the front door

## Context

A shared slip link is the only way someone outside the group sees the app. The page shows the slip well: its name and
status, the combined price and payout, each member with their legs and Hit chance, the findings, and a footer. It shows
nothing else. The reference screenshot at `412 × 915` ends with `Sunday Parlay Club` in muted text.

So a friend who receives a link reads a ticket with no context. Nothing says what this is, who these people are to each
other, or that they could be part of it. There is no way in. The only next step is closing the tab, and the footer text
is not a link.

## Goals and non-goals

**Why now:** it is a small change on the app's only public page, and it is the one screen where a new person decides
whether to care.

**Goals:**

- A signed-out viewer sees one short plain line saying what Sunday Parlay Club is, placed with the slip rather than
  replacing it.
- A sign-in link sits with it. Signing in returns the person to the same shared slip, not to the home page.
- A signed-in viewer sees the same band with different copy: a way into the group the slip belongs to, if they are a
  member, and the plain line otherwise.
- The slip stays the page's content, and the page still loads with no session, no cookies, and no client script.
- The line holds to the tone rules: funny or plain, never a nudge to bet, and no promise about winning.

**Non-goals:**

- No landing page, marketing section, or feature tour.
- No change to what a share token exposes. The page shows what it shows today and nothing more.
- No new sign-in method. Google stays the only one.
- No prompt to place a bet, and no change to any price, chance, or warning on the page.

**Philosophy check:** the page keeps showing the chance beside every price and keeps every warning, and it adds a way in
without asking anyone to bet. It answers "what is this" in plain words, which is what the app does everywhere else.

## Decision

Add a front-door band to the share page: one plain line and one link, above the slip, that varies by whether the viewer
is signed in.

### Before

```mermaid
flowchart LR
  LINK["Friend opens a shared slip link"] --> SLIP["Slip: members, legs, chance, findings"]
  SLIP --> FOOT["Footer text: 'Sunday Parlay Club'<br/>not a link"]
  FOOT --> END["No next step"]
```

### After

```mermaid
flowchart LR
  LINK["Friend opens a shared slip link"]
  BAND["NEW: one plain line about the app<br/>plus a sign-in link that returns here"]
  LINK --> BAND
  BAND --> SLIP["Slip: unchanged"]
  BAND -->|signed in| GROUP["Open the group the slip belongs to"]
```

A band beats the obvious alternatives:

- **Leave the page as it is.** Rejected: the only public page in the app leaves a new person with no context and no way
  in.
- **Build a landing page and link to it.** Rejected: it sends a friend away from the slip they were sent, and it is a
  much larger change for the same sentence.
- **Open a dialog on load.** Rejected: it covers the slip, which is the reason the page was opened.

`complexity: low` because it is one template section, one copy string per viewer state, and an existing sign-in route
that already supports a return path.

`risk: low` because nothing about the slip, its data, or its privacy changes, the page is covered by existing tests, and
a mistake is a wrong sentence or a link that lands on the wrong page.
