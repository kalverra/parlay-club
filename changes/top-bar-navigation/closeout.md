# Close-out

## Overview

The top bar now knows where you are going. Picking a group redirects to a screen owned by that group, and every inner
screen gets one back arrow that returns to the last screen you were on or falls back to the screen's parent.

### Before

```mermaid
flowchart LR
  PICK["Group menu pick on a<br/>group-owned screen"] --> REFRESH["HX-Refresh: reload same URL"]
  REFRESH --> RESET["Screen sets its own group active again"]
  RESET --> STUCK["Stuck in the old group"]
  BACKLINKS["Scattered page-level back links"] --> FIXED["A fixed screen per template"]
  SLIP["Slip page"] --> NONE["No back control at all"]
```

### After

```mermaid
flowchart LR
  PICK["Group menu pick<br/>(HX-Current-URL path)"] --> LAND["Allowlisted landing table<br/>record / pickem / group week"]
  LAND --> PICKED["Lands in the picked group,<br/>which stays active"]
  ARROW["Back arrow in the header"] --> TRAIL{"Previous screen<br/>in pc_trail?"}
  TRAIL -->|yes| PREV["Last screen, with its filters"]
  TRAIL -->|no| PARENT["Server parent link<br/>(e.g. the slip's group week)"]
```

## Consequences

- Easier: switching groups from a slip or week page lands in the picked group instead of bouncing back to the old one.
- Easier: one consistent back arrow on every inner screen, including slip pages opened from alerts or pushes.
- Easier: back restores the pick board or Research with the filters last used, and falls back to the natural parent when
  no trail exists.
- Easier: a new signed-in full-page route cannot ship without a parent, because the route table test fails.
- Harder: `app.js` now owns a small trail state machine (`pc_trail`) that must stay in sync with header markup and
  `data-trail-skip` markers.
- Harder: every new inner route must be added to the route table and `nonPageGETRoutes` in
  `cmd/server/navigation_test.go`.
- Revisit: the by-hand phone checks at 360 px across themes and in the installed iPhone and Android apps are still
  open.
- Revisit: the trail can point at a slip another person deleted, which shows a 404 until the next main screen resets
  the trail.
- Revisit: `docs/reference/routes.md` now carries the parent table and trail contract, so future route changes update
  that reference too.

## Alternatives considered

- **Hamburger menu.** Rejected: the six main screens already sit in the bottom bar, so a hamburger adds a tap and would
  not fix the group-switch bounce.
- **`history.back()` only.** Rejected: it does nothing when an alert opens a screen cold, and pick-board filters push
  history entries, so Back would undo filters one at a time.
- **Fixed parents only.** Rejected: it always works but sends someone who came from Live back to the wrong screen.
- **Echoing `HX-Current-URL` in the redirect.** Rejected: replaying an arbitrary header risks open redirects and keeps
  group-owned screens bouncing. The handler builds targets only from an allowlist of known paths and parameters.
- **Keeping page-level back links alongside the header arrow.** Rejected: each template grew its own wording and
  place; one header control is simpler and testable. In-screen links like "← Games" stay because they move within a
  screen.

## Implementation notes

- The plan put `data-trail-skip` only on the new slip form, which missed the no-upcoming-games empty state. It moved to
  the page's outer `<section>` so both states skip the trail.
- Bet pages share `/research/bet`, so keying the trail by path alone collapsed every bet into one entry. The key is now
  path plus query.
- Following a server parent link from an inner screen made the parent record the child as its previous entry, so
  parent and child could bounce. A back click now drops the current entry from the trail before navigating, without
  touching browser history. One `RecordBookHref` builder now owns the Record Book modes for both the member page and
  the group switch.
- The pagehide refresh does not fire on every phone, so back still lands on the right screen but may carry older
  filters. Bad or missing session storage leaves the server parent link in place.
- A new signed-in full-page GET route must be listed in `cmd/server/navigation_test.go`, or the route completeness
  check fails.
- The base branch's `ui-site-header` class and the new `data-app-header` marker both stay on the layout header. The
  header also renders when only `Page.Back` is set, which keeps page tests without a user seeing the arrow.
- The by-hand checks at 360 px in all three themes and in the installed apps still need a person.

## Follow-ups

- Run the by-hand phone checks from the design: 360 px in all three themes with a long group name and the sandbox
  button showing, and the installed iPhone and Android app flows (Live → slip → back, Record Book → member → slip →
  back → back, filtered pick board → player → back, create a slip → back, cold and warm alert opens).
- Decide whether a back arrow that hits a deleted slip should redirect to the slip's group week page instead of showing
  the 404.
