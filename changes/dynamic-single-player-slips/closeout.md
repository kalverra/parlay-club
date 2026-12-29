# Close-out

## Overview

### Before

```mermaid
flowchart LR
  Entry["Solo week page / Research + Add"] --> Form["Create slip form (games, 1-5 legs, name)"]
  Form --> Hub["Empty slip hub"]
  Hub --> Board["Pick board (capped at N legs)"]
```

### After

```mermaid
flowchart LR
  Entry["Solo week page / Research + Add"] --> Draft["Implicit DRAFT slip (1 per user/group/week, full week, up to 20 legs)"]
  Draft --> Board["Pick board + live odds/payout + analyzer"]
  Board -->|"Save & lock / Save open"| Real["Committed Single-Player slip (LOCKED or OPEN, legs & games inferred)"]
  Board -->|"Clear draft / PruneSettledWeeks"| Gone["Draft deleted"]
```

## Consequences

- **Easier:** Solo members jump straight from the week page or Research `+ Add` onto the pick board with live odds,
  payout preview, and analyzer warnings, skipping upfront slip configuration.
- **Easier:** Server-side `DRAFT` persistence survives reloads and screen switches (with a `Resume draft` card on the
  solo week page) while staying invisible to reminders, Live, Record Book, share links, and push notifications.
- **Easier:** Single-Player slips built from a draft can hold up to 20 legs and commit directly to `OPEN` or `LOCKED`
  with inferred game scope and leg count in one tap from the tray.
- **Harder:** Every new or updated slip query in `internal/db` must exclude `status = 'DRAFT'` so uncommitted drafts do
  not leak into listings, live polling, season pickers, or share lookups.
- **Harder:** Future migrations that rebuild `slips` (or any parent table with cascading foreign keys) must opt into the
  single-connection `disableFK` runner so `PRAGMA foreign_keys = OFF` and `PRAGMA foreign_key_check` protect child rows.
- **Revisit:** The 5-leg cap in `Store.UpdateSlip` and Manage slip forms if solo users routinely reopen or edit 6–20 leg
  slips after committing them.

## Alternatives considered

- **Browser-only `localStorage` scratchpad:** Avoids schema changes and `DRAFT` filters across SQLite queries, but would
  duplicate the HTMX pick board, analyzer review, highlights, and player-lines endpoints outside the slip model, and
  drafts would not carry across devices.
- **Auto-creating a normal `OPEN` slip on first tap:** Reuses existing storage with no new status, but abandoned
  browsing sessions would pollute spotlight cards, sibling switchers, reminder tasks, activity logs, and Live polling.
- **In-transaction table rebuild (`DELETE FROM slips; DROP TABLE slips`):** Matches older migrations, but with
  `PRAGMA foreign_keys = ON` active in the transaction it would cascade-delete every child row (`legs`, `slip_members`,
  `wagers`, `activity`, `slip_games`, `leg_votes`, `live_prob_snapshots`, `push_log`). Rejected in favor of a
  pinned-connection `PRAGMA foreign_keys = OFF` migration verified with `PRAGMA foreign_key_check` before commit.

## Implementation notes

- **Extra `DRAFT` exclusions:** Beyond the queries listed in the design, `Store.seasons` (Record Book season picker when
  `gradedOnly` is false), `Store.SlipByShareToken`, and `Store.LiveGameIDsWithSlipLegs` also needed `DRAFT` exclusions
  to keep uncommitted legs out of season pickers, share lookups, and live polling.
- **Removing started games from a draft:** `Service.DeleteLeg` initially enforced `checkKickoff` on drafts, which
  trapped users after `CommitDraft` rejected a started game with `ErrKickoffLocked`. `DeleteLeg` now skips the kickoff
  check on `DRAFT` slips so started legs can be removed from the tray before committing the rest.
- **Reserved draft name protection:** `Service.RenameSlip` had to reject `DRAFT` slips with `ErrDraftNotCommitted` so
  the `__draft__:<userID>` lookup key cannot be overwritten before commit.
- **HTMX 422 swap for tray errors:** Re-rendering `#pick-tray` with HTTP 422 on commit validation errors required an
  explicit `htmx:beforeSwap` allowance in `web/static/app.js`; without it, HTMX drops 422 responses.
- **Post-commit 5-leg cap on Manage slip:** `CommitDraftSlip` allows `1..20` legs, but `Store.UpdateSlip` still enforces
  `MaxCoOpLegsPerMember` (5). Reopening or editing a committed 6–20 leg Single-Player slip through Manage slip fails the
  `1..5` check unless `legs_per_member` is lowered to 5 or fewer.
- **Single draft per week:** Drafts are keyed by `(group_id, week_id, __draft__:<userID>)`; multiple simultaneous drafts
  in the same week are not supported.

## Follow-ups

- Allow `Store.UpdateSlip`, `Service.UpdateSlip`, `Service.UpdateSlipSettings`, and the Manage slip UI to keep and edit
  `legs_per_member` up to `MaxSlipLegsPerMember` (20) for Single-Player slips while preserving the `1..5` cap for Co-Op
  and Versus slips.
