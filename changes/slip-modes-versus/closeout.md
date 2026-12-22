# Close-out

## Overview

### Before

```mermaid
flowchart TD
  Create["New slip or schedule"] --> Shared["Shared slip only"]
  Shared --> Open["All legs visible on one group ticket"]
  Open --> Live["Single-ticket Live view"]
  Live --> RB["Record Book: Parlays | Pick-Em"]
```

### After

```mermaid
flowchart TD
  Create["New slip or schedule"] -->|"Solo group or 1 member"| Solo["Single-Player framing (auto)"]
  Create -->|"Co-Op (default)"| Coop["Co-Op slip: one shared ticket"]
  Create -->|"Versus"| Lobby["Versus lobby: hidden opponent picks and Hit chance rules"]
  Lobby -->|"First kickoff: auto-lock"| Reveal["Simultaneous reveal: House-anchored leaderboard and expandable tickets"]
  Reveal --> Podium["Final standings: Cashers, The House, then busted by legs hit"]
  Coop --> RB["Record Book: Co-Op | Versus | Pick-Em"]
  Solo --> RB
  Podium --> RB
```

## Consequences

- **Easier:** Running weekly or one-off head-to-head parlay matches inside an existing friend group without splitting into solo groups or comparing screenshots, reusing the pick board, analyzer, personal sportsbook export, wager logging, and live tracking.
- **Easier:** Solo play feels native with no extra configuration because 1-person groups and 1-member Co-Op slips automatically wear Single-Player framing and drop multi-member waiting chrome.
- **Easier:** Keeping matches fair and fun even when nobody cashes: pick-time Hit chance bounds (`pick_hit_pct`) protect legal picks from pre-kickoff line drift, and keeping **The House** permanently on the board turns busted rounds into a race for the top spot behind it.
- **Harder:** Every new slip read surface (templates, pick board signals and highlights, activity feed, export, public share, push notifications, and live snapshots) must enforce the pre-reveal privacy boundary or risk leaking hidden picks before kickoff.
- **Harder:** Record Book and replay queries now split on `mode = 'coop'` vs. `mode = 'versus'`; any new aggregate query that omits the mode filter will contaminate Co-Op or Versus stats.
- **Harder:** Shared slip services, grading, `NextStep`, and line-move sync now carry two lifecycles (shared ticket vs. independent per-member entries, early-bust grading vs. wait-for-all-entered-legs grading, and slip-wide vs. per-member placement).
- **Revisit:** Defaulting the pick board's `"Hide ineligible"` filter (`?eligible=1`) to off on server render rather than on at phone width.
- **Revisit:** Showing the `Versus` tab in `/record` for 1-person groups that have no Versus history.
- **Revisit:** Automated browser coverage for the multi-player phone UI flows (preset chips, Ready toggle, and expandable post-reveal tickets), which today rely on Go unit and handler tests.

## Alternatives considered

- **Per-group mode instead of per-slip mode.** Rejected because friends in one club want to play both their weekly Co-Op parlay and a Versus match without splitting members or duplicating groups.
- **Staggered per-game reveals instead of one reveal at slate kickoff.** Rejected because revealing legs game by game lets players peek at early picks and copy or hedge late-window legs; one reveal at first kickoff creates a clean "cards on the table" moment.
- **Showing The House only when everyone busts.** Rejected because placing The House permanently between cashers and busted entries makes every leaderboard immediately legible—beating The House always means you cashed, while busted players still compete behind it.
- **A separate top-level system outside slips (like Pick-Em).** Rejected because it would duplicate recurring schedules, slate scopes, the pick board, highlights, live progress, sportsbook export, and wager tracking.
- **An explicit Single-Player mode option for multi-person groups.** Rejected because Single-Player has no distinct rules; deriving it automatically for 1-person groups and 1-member Co-Op slips avoids a third persisted mode.
- **Blocking picks on analyzer Price tags, Parlay grades, or linter warnings.** Rejected to preserve the funny, advisory analyzer; only creator-configured Versus match rules gate entry validity.
- **Re-evaluating Hit chance rules against live odds at kickoff.** Rejected because pre-kickoff line movement would silently invalidate picks a player already made; storing `pick_hit_pct` at pick time keeps legal picks valid.

## Implementation notes

- **Create-slip form field name:** Because `/slips/new` already uses `mode` for `one_off` vs. `recurring`, `POST /slips` reads `slip_mode` (`coop` or `versus`) so existing `/slips/new?mode=recurring` links keep working. Schedule endpoints accept `mode` directly.
- **`"Hide ineligible"` defaults off on server render:** The design suggested enabling it by default on phones, but the pick board leaves `?eligible=1` off initially so zero-JS visitors see muted `Outside rules` options and can opt in via the toggle chip.
- **Single-Player member-count header:** Hiding `· N members` on slip headers checks `MemberCount > 1` rather than `not IsSinglePlayer` so multi-member slips always display their count while real 1-member slips stay uncluttered.
- **Post-reveal export guard for DNS and non-members:** Exporting a revealed Versus slip still requires a valid complete entry for the viewer, preventing DNS members and non-members from getting an unlocked export card. Live revealed slips render `#slip-export` only once inside the secondary live area.
- **Lazy kickoff auto-lock:** Auto-lock runs idempotently on slip load, live refresh, and auto-grade instead of on a new scheduled job. Because SQLite can still hold `OPEN` right after kickoff until one of those paths runs, every visibility and mutation guard checks the reveal clock directly rather than trusting `status` alone.
- **Zero-entry Versus slips remain `OPEN`:** When nobody completes a valid ticket before first kickoff, auto-lock leaves the slip `OPEN` and `NextStep` reports `closed` rather than locking or grading an empty match.
- **Unpriced manual picks under Hit chance rules:** When a Versus slip sets a `per_leg` or `ticket` rule, unpriced `OTHER` picks (`odds == 0`) are rejected so players cannot bypass the bound.
- **Live snapshots and line sync:** Live snapshots skip unrevealed Versus slips and omit the shared slip-level probability series post-reveal (recording per-leg snapshots only). Line-move sync checks `placed_at` per member on Versus slips and preserves each leg's stored `pick_hit_pct`.
- **Encrypted push payloads:** Because Web Push payloads are encrypted in transit, tests assert the Versus graded notification copy directly on the message builder.

## Follow-ups

- **Phone default or persistence for `"Hide ineligible"`:** Decide whether mobile pick-board visits on `per_leg` Versus slips should default `?eligible=1` on (or remember the user's toggle) while keeping muted `Outside rules` options one tap away.
- **Browser tests for Versus phone flows:** Add automated phone-width browser tests covering the `/slips/new` Versus preset picker, pre-reveal lobby Ready toggle, kickoff reveal transition, and expandable post-reveal player tickets.
- **Hide empty `Versus` Record Book tab for solo groups:** Omit the `Versus` tab on `/record` when a 1-person group has no historical Versus slips so solo players do not see an empty competitive tab.
