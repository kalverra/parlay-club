# Close-out

## Overview

A signed-in user can now sweat every active Co-Op, Single-Player, and Versus slip across all their groups from one `/live` page backed by a single continuous SSE stream.

### Before

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Pick-Em · Research · Record Book"]
  Nav --> Group["Active group only"]
  Group --> Slip1["Co-Op / Single-Player slip<br/>(own SSE stream, 15m live cutoff)"]
  Group --> Slip2["Versus slip<br/>(own SSE stream, 15m live cutoff)"]
  Group -.->|"switch group"| Slip3["Other group's slip<br/>(own SSE stream, 15m live cutoff)"]
```

### After

```mermaid
flowchart TD
  Nav["Bottom nav<br/>Groups · This week · Live · Pick-Em · Research · Record Book"]
  Nav --> LivePage["/live + /live/panel<br/>ActiveSlipsForUser across joined groups"]
  LivePage --> MultiSSE["GET /live/events -> Stream.ServeMany<br/>continuous while live, 3m/15m idle wind-down"]
  MultiSSE --> Hub["In-memory Hub<br/>deduplicated slip:* and week:* topics"]
  LivePage --> CoopCards["Co-Op / Single-Player cards<br/>group badge + hero chart + live games"]
  LivePage --> VersusCards["Revealed Versus cards<br/>House leaderboard + viewer's live games"]
  LivePage --> Upcoming["Upcoming section<br/>locked slips + pre-reveal Versus countdowns"]
  CoopCards -->|"tap slip (switches pc_group)"| SlipHub["Full slip hub"]
  VersusCards -->|"tap slip (switches pc_group)"| SlipHub
```

## Consequences

- **Easier:** Checking every active slip across multiple clubs now takes one tap from the bottom bar instead of switching groups and opening slips one by one.
- **Easier:** Watching live games on `/live` no longer hits a 15-minute `bye` cutoff or forces manual refreshes mid-game; one SSE stream serves all tracked slips and weeks with deduplicated ESPN live ticks.
- **Easier:** Reusing `group_members` filtering inside `Store.ActiveSlipsForUser` keeps `/live`, `/live/panel`, and `/live/events` aligned on one authorization seam.
- **Harder:** A visible `/live` tab keeps the single Cloud Run instance warm for the full duration of live games, so stream wind-down when weeks leave their live window is now critical for cost control.
- **Harder:** The bottom navigation bar now holds six tabs, leaving tighter horizontal room at 375px phone width.
- **Harder:** Multiple live slips sharing an NFL game now share one DOM, so live-update flash keys must stay slip-scoped (`SlipID`-prefixed) to avoid collisions during in-place swaps.
- **Revisit:** Revisit the `/live` continuous-stream cost profile after a full Sunday slate to confirm idle wind-down behaves cleanly in production Cloud Run logs.

## Alternatives considered

- **Adding a "Live" filter inside each group's week overview:** Rejected because users would still have to switch groups to see all active slips and tap into each slip for live game progress.
- **Opening one `EventSource` per slip card:** Rejected because browsers cap concurrent HTTP/1.1 connections per origin and multiple streams multiply pings and live-tick work on the single Cloud Run instance.
- **Expanding every opponent's game cards on a live Versus slip:** Rejected because a multi-player Versus match would flood a phone screen and bury other live slips. Leading with the House-anchored leaderboard plus the viewer's own live games keeps the slate scannable while leaving full opponent tickets one tap away on the slip hub.
- **Folding Pick-Em into the Live page:** Rejected because Pick-Em tracks up to 16 straight-up games per group with a different reveal and scoring model that would crowd out parlay sweat.
- **Keeping the 15-minute live `bye` cutoff on `/live`:** Rejected because forcing a refresh or Resume tap every 15 minutes breaks a dedicated game-day screen. Closing hidden tabs and winding down once all tracked weeks leave their live window bounds idle billing instead.
- **Building Live-only card templates:** Rejected in favor of reusing the existing slip live hero, Hit chance chart, game progress bar, leg progress, and play timeline partials so `/live` stays in sync with the slip hub.

## Implementation notes

- The design prose referenced `w.week_number` on the `weeks` table; the actual column is `week_num`.
- The `live-panel` partial lives in `web/templates/partials.html` rather than `web/templates/live.html` because `Renderer.RenderPartial` parses only `avatar.html`, `media.html`, and the single mapped partial file, and `live-panel` reuses shared live partials there.
- Final review added the paused-state resume control (`data-live-resume`) to the `/live` header so users can reopen the stream after idle wind-down, and changed card ordering so slips with an active `LIVE` game always sort ahead of split-slate slips that only have `FINAL` and `SCHEDULED` games.
- When no `liveTick` callback is configured on `Stream.ServeMany`, continuous live-to-idle wind-down is rechecked on `ping` rather than on a `liveTick` interval.
- Multiple live slips sharing a game prefix `score:`, `clock:`, and `situation:` `data-live-key` attributes with `SlipID` in `live-game-header`.
- Multi-slip HTMX refreshes, chart overlay toggle persistence, and the six-tab bottom bar layout were verified in Go tests only; they have not been manually checked in a 375px phone viewport yet.

## Follow-ups

- Verify `/live` manually at a 375px phone viewport: check six-tab bottom navigation fit and wrapping, multi-slip card density with three or more active slips, Hit chance chart overlay toggles across HTMX swaps, and the paused-state Resume button after idle wind-down.
- Monitor Cloud Run uptime and SSE teardown on a live game day to confirm `/live/events` transitions from continuous live streaming to the 3-minute idle / 15-minute hard-cap `bye` wind-down once the last game ends.
