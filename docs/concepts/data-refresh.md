---
id: data-refresh
title: Data refresh
type: concept
summary: How page loads, per-game-day pre-fill, and on-demand views sync slate, weather, odds, props, rosters, injuries, and auto-grading with staleness windows, credit floors, and shutdown drain.
tags: [refresh, sync, lazy, prefill, staleness, singleflight, backoff, credits, odds, parlay-api, the-odds-api, enrichment, fallback, props, weather, slate, live-window, nflverse, archive, raw-responses, roster, gamelog, injuries, player-matching, grade, auto-grading, sandbox, clock, pick-board, shutdown, drain]
budget:
  max_lines: 400
  max_spans_per_100_lines: 120
  reason: Covers all refresh triggers (including Cloud Tasks dispatch), per-source staleness rules, auto-grading, odds credit floors, pruning guards, shutdown drain, and guardrails in one concept doc.
---

# Data refresh

## Overview

```mermaid
flowchart LR
  Public["/healthz, /readyz, /login, /static/*"] -->|"no RequireUser"| PublicHandlers["Never calls Kick()"]
  AppReq["App request"] --> RequireUser["auth.RequireUser"]
  RequireUser -->|"no/inactive session"| Login["Redirect /login"]
  RequireUser -->|"valid user"| Scope["groups.Scope"]
  Scope --> KickOnPage["kickOnPage(Kick)"]
  KickOnPage -->|"HTMX / SSE / non-GET"| App["App handlers only"]
  KickOnPage -->|"full-page GET"| Kick["refreshDispatcher (Cloud Tasks) or Kick()"]
  Kick -->|"POST /internal/refresh"| RunKick["RunKick() -> free sources / pre-fill"]
```

`internal/refresh` owns when outside data comes in. Free/unmetered sources (slate, weather, game summaries/injuries,
unique week-team rosters, nflverse team/player signals, auto-grading, and slip-leg game logs) refresh lazily on
authenticated full-page `GET`s via `Kick()`, which returns at once and does the work in the background. Metered odds
calls are reserved for the one-shot per-game-day pre-fill (`RunPrefill`, triggered automatically on the first
authenticated full-page visit at or after 6:00 AM `America/New_York` on any scheduled game day while upcoming games
remain on that date, or via the optional `POST /internal/prefill` fallback), synchronous `RunOnce` in sandbox bootstrap,
pick-time syncs on `OPEN` slips with upcoming games, and on-demand game prop views. Each source has its own staleness
window, its own single-flight, and its own failure backoff. Parlay API and The Odds API are the metered sources, so each
free event list runs before its balances gate the paid calls.

## What kicks a sync

`kickOnPage` wraps the app inside `auth.RequireUser` and `groups.Scope`, with CSRF outermost. It calls `Kick()` only for
an authenticated full-page `GET`:

- not an unauthenticated request (redirected to `/login` before reaching `kickOnPage`);
- not a non-GET request;
- not an HTMX partial (`HX-Request: true`);
- not an SSE stream (`Accept: text/event-stream`, or a path ending in `/events`).

Partials and streams skip it because the page load that mounted them already kicked, and an SSE reconnect must not spend
credits. Health (`/healthz`, `/readyz`), static files, and the sign-in screens (`/login`) sit outside `auth.RequireUser`
and never call `Kick()`.

`Kick()` returns immediately and normally runs **free/unmetered sources only** (omitting `odds:lines` and props). Its
work detaches from the request with `context.WithoutCancel`, so a finished response does not cancel a sync. Fast and
weather sources get a 30-second timeout, and `nflverse` gets a 90-second bulk timeout. Tests wait for the background
work through a `WaitGroup`; the server waits only at shutdown.

In production (outside sandbox mode), when `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) are
set, `kickOnPage` uses a `refreshDispatcher` instead of calling `Kick()` directly. It overlaps dispatch with
`next.ServeHTTP` and waits up to 2 seconds before returning so the Cloud Tasks request finishes while request CPU is
unthrottled. A 60-second in-memory cooldown and a `refresh-{unix/60}` task key (treating HTTP 409 as already queued)
collapse repeated page loads to at most one task per minute. Any non-409 enqueue error rolls back the cooldown and falls
back to in-process `Kick()`. Cloud Tasks calls `POST /internal/refresh`, which runs `RunKick(ctx)` synchronously under a
3-minute timeout linked to server shutdown. `RunKick` executes the same pass as `Kick()` (scoreboard, settled-week
pruning, `maybeRunGameDayPrefill` or `freeSourcesFor`, coalesced synchronous `eval:snapshot` refresh, and
`notifyAfterPass`), returning an error only on fatal store reads or cancellation so individual source failures stay
fail-soft and avoid Cloud Tasks retry storms. When a RunKick pass executes the nflverse season sync (including during
game-day pre-fill), it defers the eval snapshot to the next pass so both memory peaks do not overlap in one request.

On the first authenticated full-page `GET` that enters a game-day pre-fill window (`gameDayPrefillWindow`: at or after
6:00 AM `America/New_York` on a calendar date with at least one upcoming non-`FINAL` game), `Kick()` checks
`sync_state["prefill:gameday"]` (`GameDayPrefillSource`). When `prefill:gameday` has not yet been recorded for that
`America/New_York` calendar date (`gameDayPrefillStale`), `Kick()` deduplicates via `singleflight` (re-checking
`sync_state` inside the flight) and runs `RunPrefill` asynchronously with a 2-minute timeout:

- **Success or partial odds progress:** `RunPrefill` records `prefill:gameday` in `sync_state` (when not shutting down
  and either there are no errors or `LinesSynced || PropsSynced > 0`), so later visits on that same Eastern game date
  and Cloud Run cold starts skip re-running pre-fill and fall back to free sources only. On the next scheduled game date
  in the same week (such as Black Friday after Thanksgiving, or Sunday after a playoff Saturday), the new Eastern date
  makes `prefill:gameday` stale and triggers pre-fill again.
- **Zero-progress failure:** If `RunPrefill` fails without syncing lines or props, `prefill:gameday` is left unset,
  `prefill:gameday` enters a 5-minute in-memory backoff, and `Kick()` still runs `freeSourcesFor` so free data is not
  starved.

`RunOnce(ctx)` is the synchronous counterpart used by sandbox bootstrap and tests. It runs the scoreboard-first pass
followed by all free sources plus `odds:lines`, waits for every source it starts, and returns the failures joined.

`RunPrefill(ctx)` is the game-day pre-fill sweep, invoked automatically once per Eastern game date by `Kick()` or on
demand via the optional `POST /internal/prefill` endpoint (with a 2-minute timeout linked to server shutdown). It warms
the scoreboard, `odds:lines` (with a 15-minute idempotency window so retries do not double-spend), all free sources
through the three-lane scheduler, and Parlay-only bulk props (`odds:props:{gameID}`) scoped to today's upcoming
non-`FINAL` games in `America/New_York` (`upcomingGamesOnDate`, 4 workers, 15-minute idempotency, skipping started or
`FINAL` games and The Odds API fallback). Scoping automatic prop warming to the current game date avoids spending
credits on future game days during multi-day holiday and playoff weeks. When `RunPrefill` is invoked on a non-game day
with no upcoming games today (e.g., manually via `POST /internal/prefill`), it falls back to all upcoming non-`FINAL`
games in the week. When it completes without shutting down and succeeds or syncs odds
(`LinesSynced || PropsSynced > 0`), it records `prefill:gameday` in `sync_state` and returns a `PrefillReport` JSON
summary.

Pick-time views on `OPEN` slips trigger refreshes asynchronously, while explicit user actions run synchronously with a
10-second timeout; both share the same single-flight deduplication, staleness windows, and failure backoff as background
syncs:

- **Async pick-time lines and props (`OPEN` slips only):** Opening `GET /slips/{id}/pick` on an `OPEN` slip with
  upcoming games in its slate scope calls `KickPickLines(ctx, weekID)` (or `KickPickGame(ctx, weekID, gameID)` when an
  upcoming game is selected). `GET /slips/{id}/pick/results` and `GET /slips/{id}/pick/detail` call
  `KickPickGame(ctx, weekID, gameID)` only when the slip is `OPEN` and an upcoming game is selected. Both return
  immediately so the response renders from cached SQLite without waiting on upstream APIs. The background goroutine
  detaches request cancellation (`context.WithoutCancel`), cancels on server shutdown, is tracked in `s.wg`,
  deduplicates via `singleflight` inside `SyncPickLines` / `SyncPickGame` (10-second timeout), and publishes the week
  (`board-updated` on the pick board) when rows change. Once synced, `sync_state.fetched_at` is fresh, so repeated
  search keystrokes, tab/sort clicks, and `board-updated` SSE reloads short-circuit in SQLite with zero API calls. While
  an `OPEN` slip's pick-board stream (`?mode=pick`) is open, production calls `KickPickLines` every 60 seconds through
  the stream's pre-game odds tick; the same staleness window keeps ticks inside it free, and sandbox omits the tick.
  `GET /slips/{id}/pick/slate` and locked or graded slips stay strictly read-only.
- **Manual pick refresh:** Tapping "Refresh odds" (`POST /slips/{id}/pick/refresh`) on an `OPEN` slip with upcoming
  games calls `ForcePickRefresh(ctx, weekID, gameID)` synchronously, bypassing the normal staleness windows subject to a
  2-minute cooldown (`pickRefreshCooldown`).
- **Prop load and research:** Tapping "Load them" on the pick board (or requesting standalone `GET /games/{id}/props`)
  calls `KickGameProps(ctx, gameID)` off the request path, coalescing duplicate taps via `singleflight` and publishing
  `board-updated` over SSE for the game's week when `SyncGameProps` finishes. Tapping "Load props" on a targeted game in
  Research (`POST /research/games/{id}/props`) or "Load props" on a player lines page (`POST /players/{playerID}/props`)
  still calls `SyncGameProps(ctx, gameID)` synchronously. Research sheets, the explorer, `/research/bet`, player lines
  GET views, and autofill suggest endpoints read cached SQLite only and never sync.
- **Slip-lock export enrichment:** When `POST /slips/{id}/finalize` transitions a slip to `LOCKED`,
  `slipHandlers.finalize` calls `KickSlipExportEnrich(ctx, slipID)`. It runs in the background (`context.WithoutCancel`,
  tracked in `s.wg`, 30-second timeout) and inspects upcoming legs for missing DraftKings links or non-`42` FanDuel
  `marketId` prefixes, collecting only the missing markets (`collectMissingExportMarkets`). After one batched free
  `Events` call and `TheOddsAPIEnrichFloor` (40-credit) check (`oddsync.Coordinator.FetchEnrichMatches`), it runs
  market-scoped, `draftkings,fanduel`-only enrichment via `singleflight`: `odds:lines:enrich:{market}`
  (`EnrichWeekLines`) for game-line markets and `odds:props:enrich:{gameID}:{market}` (`EnrichGameProps`) per game for
  prop markets. When enrichment writes new links, `publishWeek` emits `slip-updated` over SSE so `#slip-export`
  refreshes. (`GET /slips/{id}/export` stays read-only.)
- **Viewer-driven fast live refresh:** While an active live SSE stream is open (inside the live window, disabled in
  sandbox mode), the stream's live tick calls `KickLive` on connect and every 25 seconds. `KickLive` detaches request
  cancellation, cancels on server shutdown, is tracked in the service `WaitGroup`, and runs `SyncLive` with a 10-second
  timeout. `SyncLive` runs **only** free ESPN sources with zero paid odds calls: `espn:scoreboard` at a 20-second fast
  staleness window, concurrent `espn:summary:{gameID}` (up to 4 workers) for live games on the slip at 20 seconds, and
  immediate auto-grading when any slip game is final with pending legs. Single-flight deduplication shares one fetch per
  20-second window across concurrent viewers, persists deduplicated `live_prob_snapshots` rows for slips with live legs
  (see [Database schema](../reference/schema.md)), and changed rows publish `slip:{id}` after commit. Tapping "Refresh"
  (`POST /slips/{id}/live/refresh`) calls `ForceLiveRefresh`, bypassing the 20-second window subject to a 10-second
  per-slip cooldown.

## One pass

1. Read the latest week and its games. Before the first slate sync there is no week, which is not an error.
2. Sync `espn:scoreboard` first, because it may add or change the week's games.
3. Read the week's games again. Inside `Kick()`, check `maybeRunGameDayPrefill`: on the first visit in a game-day
   pre-fill window (`06:00+ America/New_York` while at least one non-`FINAL` game on today's Eastern date has not yet
   kicked off) when `prefill:gameday` is stale, `Kick()` runs `RunPrefill()`. Otherwise `Kick()` runs `freeSourcesFor`
   only (`weather`, `espn:summary:{gameID}`, deduped week-team `espn:roster:{teamID}` for non-`FINAL` games,
   `nflverse:season:{year}`, `grade`, and `espn:gamelog:{athleteID}` for current-week slip legs). `RunOnce()` runs
   `freeSourcesFor` plus `odds:lines`.
4. `Kick()`, `RunPrefill()`, and `RunOnce()` route sources through `runScheduledSources` across three concurrent lanes:
   - **Fast (`laneFast`):** 4-worker pool (`fastSourceConcurrency`), 30s timeout, for ESPN summaries, rosters, gamelogs,
     `grade`, and `odds:lines` (`RunOnce`).
   - **Weather (`laneWeather`):** 1 serialized worker, 30s timeout, with skip-aware Open-Meteo pacing (250ms gap after
     an executed fetch when another weather source remains; 0ms if indoor, >48h out, or fresh; disabled in sandbox).
   - **Bulk (`laneBulk`):** 1 isolated worker for `nflverse:season:{year}`, 90s timeout (`bulkSyncTimeout`).
5. Prune settled prior weeks: for prior all-FINAL weeks, snapshot primary non-alt closing lines into the historical
   lines table, then delete `odds` rows and clear `games.injuries_json`, leaving `boxscore_json` and the current week
   intact. The one-time archive backfill fills settled games missing rows and records `historical_lines:backfill` in the
   sync state row.
6. Refresh the market-wide evaluation snapshot (`RefreshIfStale`, single 90s rebuild deadline covering replay and
   `EvaluateSlateWithContext` plus 10s save, shutdown-aware). It checks the watermark and recomputes only when a game
   turns final, `nflverse_player_aliases` changes, or a newer espn:summary archive row advances `MAX(id)`. Rebuilds use
   `LoadMarketSlateCached`, caching each final game's gzipped coverage, game metadata, and graded legs in
   `eval_game_cache` (dropping `Sharp`, `SharpByLine`, and `Quotes` once legs are graded and `HoldPct` is captured)
   keyed by SnapshotVersion plus scores, teams, kickoff, latest summary row id, and alias state; only misses replay and
   persist incrementally so interrupted cold rebuilds resume. `Kick()` runs it asynchronously (`s.wg`, cancelled on
   Shutdown) with a 5-minute failure backoff on `eval:snapshot` (cleared on success or `ClearBackoff()`); RunKick runs
   it inline unless the same pass executed the nflverse season sync, in which case it defers to the next pass;
   `RunOnce()` runs it inline.

Within a source, `singleflight` keyed by `sync_state` shares one fetch across concurrent loads and re-checks staleness
inside the flight so late joiners never double-fetch.

## Sandbox clock and replay

Refresh reads its clock from an injected `Clock` rather than `time.Now`. The server passes the wall clock normally and
the sandbox's scenario clock in sandbox mode. Slips and the web handlers read the same scenario clock, so staleness,
kickoff locks, the game picker, and the export card all agree on the fixed Sunday morning. Auth cookies and SSE timers
stay on real time.

Sandbox ingest clients use the replay transport in `internal/sandbox` instead of the archived ingest client. A request
that is not registered fails with the request and stage, with no network fallback. Replayed calls never enter
`api_responses`, so the sandbox does not fill the archive with fixture traffic. A restart restores the saved stage and
clock and does not rerun the morning. See [Sandbox replay](../reference/sandbox-replay.md).

## Archive

Each source labels its requests with `archive.WithKey(ctx, src.key)` in `refresh`, using the same string it writes to
`sync_state`. `ingestClient` wraps its transport with `archive.Transport`, which saves successful `odds:*`,
`espn:summary:*`, and `espn:roster:*` responses under that key before the client parses them (replacing older
`espn:summary:*` rows in place), while logging timing only and skipping bodies for `espn:scoreboard`, `espn:gamelog:*`,
and `weather:*`. On free clients, `retry.Transport` sits outside `archive.Transport`, so only the final 2xx response is
archived. See [Response archive](archive.md).

The save sits beside the sync, not inside its transaction. A failed archive write is logged and dropped, so it never
fails a sync or changes the parsed rows. Parlay API's free `/events` list and paid `/odds` call both use `odds:lines`.
The Odds API's calls use `odds:theoddsapi`, so its rows archive under that key with `source = "odds"`.

## Staleness rules

Each source records its last successful sync in `sync_state.fetched_at`. A source that has never run is always stale.

| Source key         | Data                                    | Stale after                                                                                                             | Skipped when                                                       |
| ------------------ | --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `espn:scoreboard`  | Latest week's slate, scores, and status | 20 s during viewer-driven live sync; 2 min while any game is live; 5 min on a scheduled game day; 15 min otherwise | Never |
| `weather:{gameID}` | Kickoff-window forecast for one game    | 15 min within 6 h of kickoff; 30 min otherwise                                                                          | Indoor, unknown venue, more than 48 h before kickoff, or kicked off |
| `odds:lines`       | The week's game lines                   | `RunOnce`: 45 min with 2+ upcoming non-`FINAL` games today in ET; 3 h with 1 upcoming non-`FINAL` game today; 12 h when tomorrow ET has games; 24 h otherwise. Pick-time (`SyncPickLines`/`SyncPickGame`): 15 min when today has upcoming non-`FINAL` games or within 2 h of an upcoming kickoff; 2 h otherwise. (15 min idempotency in `RunPrefill`; 2 min cooldown in `ForcePickRefresh`) | No games, or every game has kicked off |
| `odds:lines:enrich:{market}` (and `odds:lines:enrich` on full-slate fallback) | Lock-only The Odds API game-line link enrichment (`LinesForMarkets`, `draftkings,fanduel`) | Same pick-time window as `odds:lines` (15 min on game day / within 2 h of kickoff; 2 h otherwise), or whenever `max(per-market, coarse)` is older than `odds:lines` | Every game has kicked off, or The Odds API is unconfigured |
| `historical_lines:backfill` | One-time lazy archive backfill of historical closing lines for settled games | Never stale once recorded (marker persists per database) | Marker already recorded; games with existing rows are skipped |
| `odds:props:{gameID}` | Game prop odds                       | 30 min on the game's Eastern date or within 6 h of kickoff; 2 h otherwise (15 min idempotency in `RunPrefill`; 2 min cooldown in `ForcePickRefresh`) | Once game has kicked off               |
| `odds:props:enrich:{gameID}:{market}` (and `odds:props:enrich:{gameID}` on full-game fallback) | Lock-only per-game The Odds API prop link enrichment (`EventPropsForMarkets`, `draftkings,fanduel`) | 30 min on the game's Eastern date or within 6 h of kickoff; 2 h otherwise, or whenever `max(per-market, coarse)` is older than `odds:props:{gameID}` | Once game has kicked off, The Odds API is unconfigured, or `odds:props:{gameID}` has not synced yet |
| `espn:roster:{teamID}`| NFL team roster                      | 2 h on game days; 6 h otherwise                                                                                         | Never (skipped for `FINAL` games in `Kick()`/`RunPrefill()`/`RunOnce()`) |
| `espn:summary:{gameID}`| Game summary, key injuries, and live box score | 20 s during viewer-driven live sync (live slip games); 2 min while `LIVE` with active slip legs; 15 min on the game's Eastern date or within 4 h before kickoff; 1 h otherwise | Game status is `FINAL` |
| `espn:gamelog:{athleteID}`| Athlete season game log and stats | 1 h on game days; 4 h otherwise                                                                                         | Never                                                              |
| `nflverse:season:{year}` | Season player crosswalk, aliases, team EPA, player usage, and snap counts | 6 h on Tuesday, Wednesday, and game days; 24 h otherwise | Not a regular or postseason week, or all games are final and last sync ran > 12 h after latest kickoff |
| `grade`            | Auto-grade `PENDING` legs and Pick-Em picks on `FINAL` games | Every pass when `PENDING` legs or Pick-Em picks exist on `FINAL` games                                                  | No `PENDING` legs or Pick-Em picks on `FINAL` games                |
| `prefill:gameday`  | One-shot per-game-day morning pre-fill marker (`RunPrefill`) | Once per `America/New_York` calendar day (`gameDayPrefillStale`)                                     | Outside 06:00+ ET on a date with upcoming non-`FINAL` games (`gameDayPrefillWindow`), or already recorded for today's Eastern date |

Game days (`isGameDay`) are derived from stored kickoff dates in `America/New_York` (falling back to Thursday, Sunday,
and Monday only before the first scoreboard sync when no games are stored). The zone database is embedded in the binary,
so it resolves in the container without a separate tzdata package. The scoreboard's live flag comes from the stored
games: any game with status `LIVE` shortens the window to 2 minutes.

`odds:theoddsapi` is not a scheduled source. The Odds API calls ride inside `odds:lines` or `odds:props:{gameID}` on
fallback, or inside lock-time enrichment (`odds:lines:enrich:{market}`, `odds:props:enrich:{gameID}:{market}`), and
refresh records their balance under that key so the next pass can enforce the fallback and enrichment floors.

Weather is per game, not per week. A game inside its 48-hour window refreshes every 30 minutes (or every 15 minutes
within 6 hours of kickoff) until kickoff; an indoor game or one with no coordinates in the venue map never gets a
forecast. See [Data sources](../reference/data-sources.md) for the endpoint and the venue map.

`nflverse:season:{year}` is per season, covering both regular-season and postseason weeks. One pass fetches `Players`,
`TeamStats`, `PlayerStats`, and `SnapCounts` for `week.Season`, plus fail-soft `FFOpportunity` expected-opportunity
rows, filters `Players` to active or recent players (`LastSeason == 0 || LastSeason >= week.Season-1`), joins player
usage (by GSIS ID), snap counts (by PFR ID), team carry share (`carries / team_carries`), CPOE (`passing_cpoe`), and
expected opportunity onto ESPN `athlete_id`, upserts `nflverse_player_ids`, `nflverse_player_aliases`,
`nflverse_team_weeks`, and `nflverse_player_weeks`, and prunes retired players from `nflverse_player_ids` and
`nflverse_player_aliases` in one transaction. When new or updated aliases land (`aliasChanged`), refresh runs
`Store.BackfillCanonicalPlayers` after commit to reconcile previously unlinked cached odds and open slip legs. Unmatched
players are omitted, an `FFOpportunity` error logs a warning without aborting the sync, and any core fetch failure
leaves stored rows and `sync_state` untouched so the source enters the 5-minute backoff.

## Auto-grading

The `grade` source (`GradeSource = "grade"`) runs during each pass when a week exists:

1. **Zero wasted fetches:** `due` calls `PendingLegsOnFinalGames()` and `PendingPickEmOnFinalGames()`. Once every slip
   leg and Pick-Em pick on `FINAL` games has left `PENDING` (including `NEEDS_GRADING` or `VOID`), the queries return
   zero rows and the source is skipped.
2. **Game-only optimization:** `syncGrade` groups pending legs by `FINAL` game. If a game has only game/team/other legs
   (no `db.IsPlayerMarket` legs), it grades directly from the stored `games` scores without calling ESPN. Pending
   Pick-Em picks on `FINAL` games are also graded directly from stored `games` scores via `pickem.GradePick` and
   `GradePickEmPicks` with zero external API calls. See [Pick-Em](pick-em.md).
3. **Player props and backoff:** If a `FINAL` game has at least one pending player-prop leg, `syncGrade` fetches
   `BoxScore(ctx, gameID)` through `singleflight` keyed by `SummarySource(gameID)` (`espn:summary:{gameID}`), tagging
   the request with `archive.WithKey`. A failed `BoxScore` fetch records a 5-minute in-memory backoff under
   `SummarySource(gameID)` and skips that game without blocking other `FINAL` games.
4. **Safe writes:** Non-`PENDING` outcomes from `grader.GradeLeg` pass to `slips.Service.AutoGradeLegs`, which updates
   only rows matching `WHERE id = ? AND result = 'PENDING'` with `graded_by = "auto"`. Manual grades and prior
   `NEEDS_GRADING` marks are never overwritten on re-runs. Each slip with at least one updated leg recomputes its
   result/status, receives a system activity entry (`user_id = NULL`), records deduplicated `live_prob_snapshots` rows
   (see [Database schema](../reference/schema.md)), and publishes `slip:{id}`. See [Slips](slips.md#grading).

## Odds credits

Parlay API serves all browsing, pre-fill, and pick-time syncs; The Odds API runs only for lock-time link enrichment or
as fallback. The budgets are in [Data sources](../reference/data-sources.md). `oddsync.Coordinator` enforces them in
this order:

1. Call Parlay API's free `/events` list, match it to the week's games, and store its balance under `odds:lines`.
2. Below 50 Parlay API credits (`OddsLinesFloor`), skip its paid `/odds` call and log a warning. Cached rows keep
   serving. This is not a failure, so it does not trigger backoff.
3. When Parlay API succeeds with rows, `syncOdds` commits them with **zero** The Odds API calls. The Odds API runs in
   `syncOdds` only when Parlay API is unconfigured, failed, sat below 50 credits, or returned zero rows—provided The
   Odds API has at least 25 credits (`TheOddsAPIFallbackFloor`). Its balance is stored under `odds:theoddsapi`, and its
   event IDs fill `games.odds_event_id` only when the game has no stored ID.
4. On slip lock (`KickSlipExportEnrich`), The Odds API enriches missing DraftKings and `42.*` FanDuel links using one
   free `/events` check at or above 40 credits (`TheOddsAPIEnrichFloor`) followed by market-scoped `LinesForMarkets` /
   `EventPropsForMarkets` (`draftkings,fanduel` only), preserving stored links on unchanged lines across later
   Parlay-only refreshes; see [Data sources](../reference/data-sources.md#enrichment-and-fallback).

The paid responses carry every upcoming event, not just the synced week. Refresh writes lines only for matched
`SCHEDULED` games whose kickoff is still in the future (`oddsync.MapLines`) and drops started or unmatched games, so
`odds` never churns live lines for in-progress games or stores rows for games outside the local slate. Team names arrive
as provider display names and are converted to the game's ESPN abbreviation before the write.

A missing or unreadable remaining count is a sync failure, not a guessed balance. `odds.ErrNoAPIKey` means a provider is
disabled, not failed. If one provider fails while the other succeeds, refresh logs a warning and commits the surviving
rows, so `odds:lines` does not enter backoff. If every configured provider fails, the sync returns the joined error and
the source backs off with cached rows still served.

Props run on demand through `KickGameProps` / `SyncGameProps`, `KickPickLines` (`SyncPickLines`), `KickPickGame`
(`SyncPickGame`), and `ForcePickRefresh`, while `KickSlipExportEnrich` runs in the background when a slip locks with
unlinked prop legs, and bulk props for that game date's upcoming games warm during `RunPrefill`. Pick-time views on
`OPEN` slips, "Load them" prop triggers (`GET /games/{id}/props`), and slip-lock enrichment kick off refreshes
asynchronously off the request path, while explicit research/player prop buttons and "Refresh odds" run synchronously
with a short 10-second timeout. The board never loops over games on page load: each tap or game selection targets at
most that one game.

- `odds:props:{gameID}`: Stale after 30 minutes on the game's Eastern date or within 6 hours of kickoff, and 2 hours
  otherwise (15-minute idempotency window in `RunPrefill`; 2-minute manual cooldown in `ForcePickRefresh`), skipped once
  kickoff has passed. Before matching players, it syncs rosters (`espn:roster:{teamID}`) for both teams. It enforces the
  Parlay API 150-credit floor (`OddsPropsFloor`) and skips The Odds API whenever Parlay API succeeds with props, so
  opening or refreshing a game on the pick board spends zero Odds API credits. If Parlay API is unconfigured, errors,
  returns no props, or sits below 150 credits, it falls back to The Odds API `EventProps` when at least 25 credits
  remain (`TheOddsAPIFallbackFloor`). During `RunPrefill`, bulk props are Parlay-only and scoped to today's upcoming
  non-`FINAL` games in `America/New_York` (falling back to all upcoming week games only when invoked manually with no
  upcoming games today). Prop players are canonicalized via batch resolution against `player_matches`, `roster_players`,
  and `nflverse_player_aliases`.
- `odds:props:enrich:{gameID}:{market}` (`OddsPropsMarketEnrichSource`): Lock-only enrichment
  (`oddsync.Coordinator.EnrichGameProps`) triggered by `KickSlipExportEnrich` when a locked slip's upcoming prop leg
  lacks a DraftKings link or a `42.*` FanDuel link and
  `max(odds:props:enrich:{gameID}:{market}, odds:props:enrich:{gameID})` is missing, older than `odds:props:{gameID}`,
  or stale. After one batched `Events` check at or above `TheOddsAPIEnrichFloor` (40 credits), it calls
  `EventPropsForMarkets` for only that game's missing prop markets and `draftkings,fanduel`, merges against existing
  current prop rows at a unified `FetchedAt = now`, and records each fetched `odds:props:enrich:{gameID}:{market}` in
  one transaction without bumping `odds:props:{gameID}`.
- `espn:roster:{teamID}`: Stale after 2 hours on game days and 6 hours otherwise. Upserts team roster players into
  `roster_players` with normalized names. Promoted into `Kick()`, `RunPrefill()`, and `RunOnce()` (deduped per week team
  for non-`FINAL` games).
- `espn:summary:{gameID}`: Stale after 2 minutes while `LIVE` with active slip legs, 15 minutes on the game's Eastern
  date or within 4 hours before kickoff, and 1 hour otherwise; skipped when game status is `FINAL`. Stores raw
  `injuries_json` (and marshaled `boxscore_json` when `LIVE`) on `games` via `SetGameSummary`, publishing
  `week:{weekID}` and `slip:{id}` when either payload changes. Promoted into `Kick()`, `RunPrefill()`, and `RunOnce()`
  for non-`FINAL` games.
- `espn:gamelog:{athleteID}`: Stale after 1 hour on game days and 4 hours otherwise. Upserts `player_gamelogs` with
  market stats. In addition to on-demand research lookups, `Kick()`, `RunPrefill()`, and `RunOnce()` scan slip legs in
  the current week and sync stale game logs.

## Failure and backoff

Free ingest clients (`espn`, `weather`, `nflverse`) wrap their transports in `retry.Transport` (`internal/ingest/retry`)
with per-attempt timeouts (10s on `freeIngestClient`; 45s on `bulkClient` for `nflverse`). Eligible `GET` requests with
empty bodies retry up to 2 times (3 attempts) on `429`, `5xx`, or transient network/attempt-timeout errors, using
exponential backoff (250ms–3s) or `Retry-After` on `429`/`503` (capped at 3s). Retries abort at once if the parent
context cancels or the delay exceeds the remaining deadline. **Metered odds clients (Parlay API and The Odds API) use
the non-retrying `ingestClient` (10s timeout) and never retry automatically**, preventing duplicate credit spend.

If retries are exhausted (or skipped), a failed fetch or write logs the error, keeps the old rows, leaves `fetched_at`
unchanged, and pauses that source for 5 minutes. The pause lives in memory, keyed by source key, so one bad forecast
does not pause the slate or the lines. A successful run clears it. The server never records a failure in the database.

Most sources write their rows inside one transaction, so a failure part way through leaves no partial rows. Large odds
and prop writes (`UpsertOdds` in `writeOdds`, `writeOddsProps`, and `EnrichWeekLines` on the odds coordinator) run in
chunked 250-row batches so each batch releases `db.Store`'s single-writer gate between chunks and interactive writes
interleave; they record `fetched_at` in a short follow-up transaction only after every batch succeeds, so a mid-run
failure leaves `fetched_at` unchanged for the next attempt. A sync that succeeds with no row changes still records
`fetched_at`, so a repeated response is not fetched again until the next window.

## Shutdown

`Service.Shutdown(ctx)` stops new passes, cancels the sources in flight, and waits for them. The stop runs in this
order: end the SSE streams, drain HTTP handlers, drain refresh, then close the database. Sharing one 8 second budget
keeps the whole stop inside Cloud Run's 10 second kill window, and no sync can write through a closing database. See
[Persistence](persistence.md) and [Live updates](live-updates.md).

- `Kick()` and `RunKick()` return/fail at once once a stop has begun, so a page load or task during the drain starts no
  new pass. The stop check and the `WaitGroup` registration happen together, so no pass can slip in just after the wait
  begins.
- Every source's context cancels on the stop, so an in-flight fetch, retry backoff, or weather pace sleep ends at once
  instead of waiting out its timeout. That counts as a stop, not a failure: it logs no outage and leaves no failure
  backoff behind.
- The drain still runs when the HTTP drain expires, because a sync mid-write is the worst thing to leave open while the
  database closes.
- A source that ignores its context past the caller's deadline makes `Shutdown` return `context.DeadlineExceeded` and
  the process exits non-zero, so the stop is never held open past Cloud Run's kill window.
- Sandbox mode drains the same way. `sandboxRuntime.Shutdown` cancels the serialized page-load pass, waits for it, and
  then drains the refresher it owns. Stage and reset syncs run inside their HTTP handlers, so the HTTP drain covers
  them.

## Publishing changed weeks

After a transaction commits and only when it changed rows, refresh publishes live topics:

- `week:{weekID}` for the game board;
- `slip:{id}` for every slip in that week.

The scoreboard, summary, weather, odds, and nflverse syncs all use the same helper. Committed odds and prop upserts also
run `syncUnplacedLegLines` to sync unplaced pre-kickoff leg lines before publishing `slip:{id}` (see
[Selection identity](slips.md#selection-identity) for freeze rules). Publishing after commit means a listener never
refetches a write that might roll back. A no-op rerun publishes nothing. See [Live updates](live-updates.md) for the hub
and the client.

## Live window

`Service.LiveWindow(weekID)` is the rule behind the SSE stream's longer deadline. A week is live when any game is
`LIVE`, or any `SCHEDULED` game kicks off within the next 30 minutes. A `FINAL` game is never live, even when its
kickoff was recent, and a scheduled game whose kickoff has passed is not either.

The check reads the week's games with a 5 second timeout; a read error returns false, so the stream falls back to the
idle deadline. A locked slip's kickoff wake-up reconnects at the next kickoff, so the server picks this window and
starts its 25-second tick. LiveWindow drives the 15-minute deadline on single-slip streams and continuous streaming on
`/live/events` until every tracked week leaves its window; see [Live updates](live-updates.md).

## Guardrails

- Background refreshes run on authenticated full-page loads only, syncing free/unmetered sources outside the one-shot
  per-game-day morning pre-fill (`prefill:gameday`), via on-demand Cloud Tasks (`POST /internal/refresh`) in production
  when configured or in-process `Kick()` as fallback. Scheduled work is limited to the optional `POST /internal/prefill`
  fallback and per-slip reminder tasks on Cloud Tasks, up to four staged checkpoint tasks per open slip at 15, 5, 2, and
  1 minutes before its start; adding any other cron or scheduled job needs a plan change, because it spends free-tier
  credits and keeps the instance warm.
- Keep the work detached from the request and bounded by its own timeout.
- Put background writes in the service's `WaitGroup`, so the shutdown drain waits for them before the database closes.
- Check each provider's credit floor after its free event list and before its paid call. Never buy lines on a stale or
  missing balance.
- Publish once per committed change, never inside the transaction.
- Keep one single-flight per source. The server injects the wall clock, tests inject a fixed clock, and sandbox mode
  injects its scenario clock. Never read time.Now inside a staleness rule.
