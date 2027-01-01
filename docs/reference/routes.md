---
id: routes
title: Routes
type: reference
summary: Every HTTP route the server serves, the middleware in front of them, and the status codes, HTMX headers, and SSE frames handlers return.
tags: [routes, http, handlers, middleware, htmx, sse, props, prefill, research, schedules, wagers, record, analyzer, guide, docs, glossary, themes, manifest, service-worker, pwa, telemetry, engagement, screen-time]
budget:
  max_lines: 960
  reason: Single reference table covering every HTTP route (including the Signals screen rows, Quick Picks batch-add route rows, featured shelf paragraphs, and chance-badge explainer behavior), bankroll endpoints, Record Book fragment part, HTMX partial, three-tab bottom bar, universal group switcher, per-group Record Book redirect, header navigation parent table and trail contract, theme token, and the client timing and engagement beacon contracts in one place; splitting it would scatter the middleware and status-code rules readers need together.
---

# Routes

## Summary

One `http.ServeMux` holds every route, using Go 1.22 method patterns. Handlers stay thin: they parse the request, call
`internal/slips` or the database store, and render a page or partial. Routes still to be built are listed in the
[architecture plan](../../plan/architecture.md).

## Middleware

All routes except `/healthz`, `/readyz`, `/static/`, `/manifest.webmanifest`, `/sw.js`, `/robots.txt`,
`/screenshots/{token}.jpg`, `/s/{token}`, `/login`, `POST /logout`, the Google sign-in routes, the dev sign-in routes,
`POST /internal/prefill`, `POST /internal/reminders`, `POST /internal/results`, and `POST /internal/refresh` need a
signed-in user. Those public/internal routes are registered outside session checks (the internal posts also sit on an
outer mux outside `CSRF` and use bearer auth instead). `withGzip` wraps `newMux` to compress eligible responses at or
above 1 KB (`gzip.BestSpeed`) when `Accept-Encoding` includes `gzip`, bypassing SSE streams, `/static/`, already-encoded
responses, and bodyless statuses. Everything else runs through three wrappers, outermost first. See
[Access](../concepts/access.md) for cookies and sign-in.

| Middleware    | Rejects                                                        | Response                          |
| ------------- | -------------------------------------------------------------- | --------------------------------- |
| `CSRF`        | A non-GET request without `HX-Request: true`, outside the exempt writes | 403                               |
| `RequireUser` | A missing, tampered, expired, inactive, or unknown session      | `/login`, or `HX-Redirect` for HTMX |
| `Scope`       | Nothing for a valid session; a user with no group gets a 500    | —                                 |

`CSRF` exempts `POST /logout`, `POST /dev/login`, `POST /client-timing`, and `POST /engagement`;
[Access](../concepts/access.md) says why.

`Scope` picks the active group and puts it on the request context. Handlers read it instead of taking a group id in the
path. A group or slip outside the person's membership answers 404, the same as a missing one. A slip or week in another
of their groups makes that group active instead.

## Public routes

| Method + path                       | Purpose                                                                 | Notes |
| ----------------------------------- | ----------------------------------------------------------------------- | ----- |
| `GET /healthz`                      | Startup and liveness probe                                              | Pings SQLite with a two-second timeout. 200 `ok` when it answers, 503 `unavailable` when it does not; the SQLite error goes to the log. |
| `GET /static/{path...}`             | Embedded CSS, JS, icons, and other assets                               | One-year cache. A missing or escaping path is 404. |
| `GET /manifest.webmanifest`         | Web app manifest for home-screen install                                | `application/manifest+json`, `no-cache`. Icon URLs carry the static content hash, and the list includes 192, 512, and a maskable 512. |
| `GET /sw.js`                        | Service worker for install and Web Push                                 | `text/javascript`, `no-cache`, `nosniff`. Has `install`, `activate` (`clients.claim`), `push` (`renotify: Boolean(tag)`), `pushsubscriptionchange` (resyncs to `/push/subscription`), and `notificationclick` listeners and no `fetch` handler, so it never intercepts a page load. |
| `GET /robots.txt`                   | Disallow crawlers across all routes                                     | `text/plain; charset=utf-8`, `public, max-age=86400`, body `User-agent: *\nDisallow: /\n`. |
| `GET /screenshots/{token}.jpg`      | Capability URL for a bug report screenshot                              | Registered as `GET /screenshots/{file}` and checks the `.jpg` suffix. One-year immutable cache with `nosniff`; unknown token, missing image, or non-`.jpg` suffix is 404. |
| `GET /s/{token}`                    | Public read-only shared slip page (Pre-live, Live, or Settled)          | Served by `web.NewShareHandler` outside `RequireUser`, `Scope`, and `kickOnPage` (zero paid odds calls). Looks up `slips.share_token` (404 when empty or unknown); sends `Cache-Control: no-store`. Omits nav chrome, SSE `LiveURL`, export, wagers, activity, siblings, nudges, and all edit/vote/reopen forms. Redacts pre-reveal Versus slips to a lobby card (rules, reveal time, readiness counts, zero picks) and renders the full House leaderboard post-reveal. |
| `GET /login`                        | Sign-in page                                                            | Shows the Google button, plus a dev link when Google is off. |
| `POST /logout`                      | Clear the session and active-group cookies                              | 303 to `/login`. |
| `GET /auth/google/start`            | Start the Google round trip                                             | Registered only when a Google client is configured. Redirects to Google. |
| `GET /auth/google/callback`         | Finish Google sign-in                                                   | Bad `state`, code exchange, or identity answers 400 with the sign-in page. |
| `GET /dev/login`, `POST /dev/login` | Local sign-in form and submit                                           | Registered only when `APP_ENV=dev` and `GOOGLE_CLIENT_ID` is empty. |
| `POST /internal/prefill`            | Run the per-game-day pre-fill sweep synchronously                       | Warms lines and Parlay-only props for today's upcoming non-`FINAL` games in ET (or all upcoming week games on a non-game day) and records `prefill:gameday`. Outside cookie/CSRF middleware; requires `Authorization: Bearer <PREFILL_TOKEN>` (constant-time compare). Returns 404 when `PREFILL_TOKEN` is empty, 401 on missing/invalid token, 503 in sandbox mode, 200 JSON `PrefillReport` on success, or 500 JSON on failure. |
| `POST /internal/reminders`          | Fire one slip's kickoff reminder checkpoint                             | Reads `?slip=`, `?start=` (unix), and `?lead=` (minutes: `15`, `5`, `2`, or `1`), then rechecks the slip, its start, the checkpoint's fire window, and each member's next step from SQLite. Outside cookie/CSRF middleware; requires `Authorization: Bearer <REMINDER_TOKEN>` (constant-time compare). Returns 404 when the token is empty, 401 on missing/invalid token, 200 `{"skipped":"stale"}` when `lead` is omitted (pre-deploy task), 400 on a bad `slip`, `start`, or `lead`, 200 JSON `reminders.Report` for a send or a skip, or 500 JSON on a store error so Cloud Tasks retries. |
| `POST /internal/results`            | Run one timed results check attempt for a kickoff                       | Reads `?kickoff=` (unix) and `?attempt=` (`1`–`8`). Outside cookie/CSRF middleware; reuses `Authorization: Bearer <REMINDER_TOKEN>`. Returns 404 when the token is empty, 401 on missing/invalid token, 503 in sandbox mode or when checks are disabled (push off, no scheduler, or no results syncer), 400 on bad values, 200 JSON `ResultsReport` (`attempt`, `pending`, optional `next_attempt` or `gave_up`) after grading or stopping, or 500 JSON on a database or enqueue error, so Cloud Tasks retries. |
| `POST /internal/refresh`            | Run one background refresh pass synchronously                           | Executes `refresh.Service.RunKick` under a 3-minute timeout linked to server shutdown. Outside cookie/CSRF middleware; requires `Authorization: Bearer <REFRESH_TOKEN>` (constant-time compare). Returns 404 when `REFRESH_TOKEN` is empty, 401 on missing/invalid token, 503 in sandbox mode, 200 `{"status":"ok"}` on completion (individual source failures stay fail-soft), or 500 JSON on a fatal store error or cancellation. |

`GET /healthz` is what Cloud Run's startup and liveness probes call. It pings SQLite with a two-second timeout derived
from the request, so a probe never waits on a busy database. A healthy handle answers 200 with the body `ok`; a closed
or unreachable one answers 503 with `unavailable`, and the SQLite error goes to the log instead of the response. The
route stays outside auth, so a revision whose database failed can still be replaced.

### Sandbox-only routes

These routes are mounted only when `SUNDAY_SANDBOX=1`. They sit inside the normal `RequireUser`, group scope, and HTMX
CSRF checks, so they are not public.

| Method + path               | Purpose                                                               | Response |
| --------------------------- | --------------------------------------------------------------------- | -------- |
| `GET /dev/sandbox`          | Controls page: stage, scenario time, persona, group, invite           | Full page. Shows stage, persona, reminders, and reset controls. |
| `GET /dev/sandbox/info`     | Machine-readable sandbox state for the phone review command           | JSON (`Cache-Control: no-store`) with `mode`, `stage`, `clock`, `personas` (including each persona's resolved group scopes and ids), `build` stamp from `runtime/debug.ReadBuildInfo`, `fixtures`, `scenarios` (the resolved review catalog), and `active` (signed-in persona, group id, and group name). Answers 500 with the reason when a scenario target or persona group cannot resolve. |
| `GET /dev/sandbox/drawer`   | In-app control drawer partial for the header dialog                   | `sandbox-drawer` partial (`Cache-Control: no-store`) with before/during/after stage buttons, persona switcher, outsider invite link, phone view toggle, reminders, reset, and `/dev/sandbox` link. |
| `GET /dev/sandbox/phone`    | Phone view: the app inside a 412 × 915 iframe (also mounted in prod clones) | Bare shell page (`Cache-Control: no-store`) with the phone frame, 360 × 800 / 393 × 852 / 448 × 997 / 430 × 932 presets, Fit/1:1 scale, Web view exit, and `?to=` restricted to same-site paths (default `/`). |
| `POST /dev/sandbox/stage`   | Rebuild morning and apply one scripted stage                          | `stage` is `morning`, `early-loss`, `all-clear`, or `sunday-complete`. 200 with `HX-Refresh` and new `pc_session`/`pc_group` cookies. Unknown stage is 422 and changes nothing. |
| `POST /dev/sandbox/persona` | Sign the browser in as a seeded persona                               | `persona` names one of `ada`, `ben`, `cleo`, or `dex`. 200 with `HX-Refresh` and new `pc_session`/`pc_group` cookies. Unknown persona is 422 and changes nothing. |
| `POST /dev/sandbox/reset`   | Rebuild the fixed week 9 morning, people, and slip                    | 200 with `HX-Refresh`, and reissued session and group cookies for the same persona |
| `POST /dev/sandbox/reminders` | Send kickoff reminders for the active sandbox slip                  | 200 with `HX-Refresh`. |

When `SUNDAY_SANDBOX=1` and a user is signed in, `web.Page.Sandbox` (`web.SandboxChrome`) renders the header trigger
(`#sandbox-drawer-trigger`) and `<dialog id="sandbox-drawer-dialog">`. Opening the trigger fetches
`GET /dev/sandbox/drawer` into `#sandbox-drawer-body` so stage and persona switches reload the current page in place via
`HX-Refresh`; its Phone view control opens `GET /dev/sandbox/phone?to={current path}` and reads Web view in the frame.
Outside sandbox mode, `Page.Sandbox` is `nil` and all `/dev/sandbox*` routes are omitted (returning 404).

Every stage rebuilds the Sunday morning baseline, then sets its clock and replay snapshot, runs the real refresh, locks
the shared slip, and calls the normal slip service for that stage's scripted manual grades. It never infers a result
from a score. The stage publishes the normal week and slip signals after its writes commit; the acting browser reloads
from `HX-Refresh`, and other connected clients refetch after the SSE signals. `POST /dev/sandbox/reset` is the same
operation as the `morning` stage.

The persona switch calls the normal sign-in code and then sets the real cookies; the request context is never given a
user the middleware did not load. Ada, Ben, and Cleo land in the shared group; Dex lands in their own group until they
accept the shared invite. A forged group cookie still falls back to a real membership, so the outsider gets the usual
404 for shared slips.

## Authenticated routes

### Shell and tabs

| Method + path             | Purpose                                                                                          |
| ------------------------- | ------------------------------------------------------------------------------------------------ |
| `GET /{$}`                | Landing page: one card per group; a person with one group is sent to that group's week            |
| `GET /groups/{id}/week`   | Make the group active, ensure scheduled slips exist, and render the per-group overview landing page |
| `GET /live`               | Cross-group Live today board: compact active-slip strip plus one merged card per game across joined groups |
| `GET /live/panel`         | `#live-panel` partial (strip, quiet state, and `live-board`) refreshed on `slip-updated` and `board-updated` |
| `GET /live/events`        | Single continuous SSE stream (`ServeMany`) across all active/upcoming slips and weeks for the user |
| `GET /pickem`             | Pick-Em under Week: weekly straight-up winner picks from cached game lines and weather            |
| `GET /games`              | 303 to the active group's week; the pick board owns the week                                     |
| `GET /build`              | Build tab: unified game-first pick board with target-slip switcher, featured shelf, and Tier 2 sheets |
| `GET /search/results`     | Signed-in header search results partial (`universal-search-results`): optional `q`, `slip_id`, `build=1`, `from`, and boost params; empty `q` lists upcoming games, typed `q` groups Games, Players (offensive-first with aliases), and analyzer-priced Lines whose actions add to the active editable slip or open `#bet-add-dialog`; cached SQLite + board loader only, zero paid API calls |
| `GET /record`             | Record Book for the active group, all time or one season (optional `?season=`; back arrow to Week) |
| `GET /recap`              | Weekly Club Recap for the active group's newest or selected settled week (`?week=`)              |
| `GET /docs`               | Docs hub: quick jumps, "How systems work" explainers, and common questions                       |
| `GET /docs/glossary`      | Searchable glossary of betting and app terms (optional `?q=`)                                    |
| `GET /docs/grading`       | Catalog-driven Grading & Rules inside Docs; same page as `/analyzer/guide`                       |
| `GET /docs/market-eval`   | Full-slate archived NFL market calibration, Price tag, cut bands, ticket calibration, and linter eval charts |
| `GET /docs/evals`         | 301 to `/docs/grading`; retired Grading Results path                                              |
| `GET /analyzer/guide`     | Catalog-driven grading guide: Hit chance, Price tag, book's cut and callouts, pacing, and the linter |
| `GET /analyzer/results`   | 301 to `/docs/grading`; retired Grading Results path                                              |

The bottom bar has three icon-plus-label destinations (capped at five): Week (`/groups/{active}/week`), Live (`/live`),
and Build (`/build`). Pick-Em (`/pickem`) and Record Book (`/record`) open with a back arrow to Week; the top-bar
switcher shows for one or more groups and links to Manage groups (`/groups`). Build hosts the same game-first pick shell
as the pick board with a compact target-slip switcher; the hub links to the pick board, and pick rows link to Research.

### Header navigation

The layout marks the app header `data-app-header` and draws it only when there is a user, group, week label, or back
arrow. Its left control is the home button on main screens (`/`, `/groups/{id}/week`, `/live`, `/build`) and
`/join/{token}`, and a back arrow (`data-back`) when `Page.Back` sets a parent, including `/pickem` and `/record`. The
arrow is a plain link to that parent, so it works without JavaScript. Signed-in pages also render
`#universal-search-trigger` before the bankroll pill (44px search icon on phones, compact bar with `⌘K` at `md+`); it
opens top-anchored `#universal-search-dialog` through the shared modal guard. `Cmd+K` or `Ctrl+K`, or `/`, opens it when
no other dialog is open; arrow keys move through `[data-search-option]` results, `Enter` activates one, `Escape` closes
and restores focus, and a direct add fires `search-leg-added` to close the overlay and refresh the board.

| Screen | Parent |
| ------ | ------ |
| `/slips/{id}`, `/slips/new` | The group's week page |
| `/slips/{id}/manage`, `/slips/{id}/pick` | The slip |
| `/slips/{id}/pick/players/{id}` | The pick board, with its filters |
| `/slips/{id}/pick/signals` | The pick board, or `/build` on a Build visit |
| `/players/{id}` | Safe `?return=` path, or `/build` |
| `/build/bet` | Safe `?from=` path, or `/build` |
| `/pickem`, `/record` | The active group's week page |
| `/record/members/{id}` | `/record` with the same mode and season |
| `/recap` | `/record` |
| `/docs` | Safe `?from=` path, or `/` |
| `/docs/*` pages | Safe `?from=` path, or `/docs` |
| `/me`, `/bankroll`, `/groups`, `/dev/sandbox` | `/` |

`web/static/app.js` keeps `pc_trail` in `sessionStorage` as a list of `{path, url}` entries, oldest first, one per
screen and capped at 20. A screen's `path` is its pathname, except `/build/bet`, which uses pathname plus search so two
bets stay separate; screens that change filters in place stay keyed by pathname. A main screen resets the trail to
itself. An inner screen already in the trail drops everything after it; otherwise it is appended. The back arrow then
points at the entry before the current screen when there is one, keeping the server's parent link otherwise. On a plain
click of `[data-back]`, the current screen's entry and anything after it are removed before navigation, so following the
server parent does not make the parent record the child as its previous screen and bounce between them. `/slips/new`
carries `data-trail-skip` and is never saved, so Back from a created slip skips the form. The current screen's URL
refreshes on `htmx:pushedIntoHistory` and `pagehide`, so returning to the pick board or Research restores the last
filters. Pages without `data-app-header`, such as sign-in and shared slips, clear the trail. A stored URL is used only
when it starts with a single `/`; malformed or blocked storage leaves the server parent link in place. Browser and
Android back still work, landing on a screen in the trail or starting a new entry.

`GET /{$}` lists solo groups first, then multiplayer groups, each oldest first (see
[Groups](../concepts/groups.md#screens)), and carries `data-refresh-on-visible`, so the browser refetches the list when
the tab becomes visible instead of holding a stream. A person in one group gets a 303 to `/groups/{id}/week`.

`GET /groups/{id}/week` answers 404 for a group the person does not belong to, sets `pc_group`, and calls
`slips.EnsureWeekSlips` when an upcoming week exists to auto-generate slips for active recurring schedules. It always
renders the per-group overview landing page (`week.html`): a hero with conditional spotlight cards for active or
upcoming slips (ordered by urgency and deadline) or a quiet-state CTA to `/slips/new`, followed by the compact Pick-Em
summary card (when the active week has games, linking to `/pickem?week={id}`), the group record snapshot (to
`/record?season={season}`), recent slips, recurring schedules, and members strip. It uses the same group-switch seam as
a slip link from another group.

The slip handler file also serves `/me`, `/record`, and the slip and leg routes below. The pick board, Research, and
Record Book are described below.

### Groups

| Method + path                                     | Purpose                                                                        | Response |
| ------------------------------------------------- | ------------------------------------------------------------------------------ | -------- |
| `GET /groups`                                     | Manage groups: create form, invite links, Week and Record Book links, and leave buttons | Full page |
| `POST /groups`                                    | Create a group from `name` and make it active                                   | 303 to `/groups` |
| `POST /groups/switch`                             | Make the group in `group_id` active and land on its screen                      | `HX-Redirect` to `/groups/{id}/week`, `/record`, `/pickem`, or `/build` |
| `GET /groups/{id}/record`                         | Make the group in `id` active and send the person to its Record Book            | 404 for non-members; sets `pc_group` and 303 to `/record` |
| `POST /groups/{id}/reset-invite`                  | Mint a new invite token and kill the old one                                    | `HX-Refresh` |
| `POST /groups/{id}/leave`                         | Leave the group, keeping the person's legs                                      | 303 to `/groups` |
| `GET /join/{token}`                               | Join page naming the group and its active members                               | Full page; unknown token 404 |
| `POST /join/{token}`                              | Join the group idempotently and make it active                                  | 303 to `/` |
| `GET /groups/{id}/schedules`                      | List recurring slip schedules for the group                                    | JSON array of schedules |
| `POST /groups/{id}/schedules`                     | Add a recurring slip schedule from `name`, `slate_scope`, `legs_per_member`, optional `mode` (`coop`/`versus`), and Versus rule fields (`chance_rule`, `chance_min_pct`, `chance_max_pct`) | `HX-Refresh`, 201 JSON, or 303 to `/groups/{id}/week` |
| `POST /groups/{id}/schedules/{scheduleID}/active` | Set or toggle schedule active status (`active` on/off)                          | `HX-Refresh`, 200 JSON, or 303 to `/groups/{id}/week` |
| `PATCH /groups/{id}/schedules/{scheduleID}`       | Update `name`, `slate_scope`, `legs_per_member`, optional `mode`, and Versus rule fields (`chance_rule`, `chance_min_pct`, `chance_max_pct`) | `HX-Refresh`, 200 JSON, or 303 to `/groups/{id}/week` |
| `DELETE /groups/{id}/schedules/{scheduleID}`      | Delete a recurring slip schedule                                               | `HX-Refresh`, 204 No Content, or 303 to `/groups/{id}/week` |

A signed-out visitor is sent to `/login` with the invite path kept in `pc_oauth`, so sign-in returns them to the join
page. Only a `/join/` path is accepted as a return target.

`POST /groups/{id}/reset-invite` and `POST /groups/{id}/leave` answer 404 when the caller is not in that group, so a
stranger cannot learn which groups exist.

The group switch reads `HX-Current-URL` and uses only its path and two known query parameters, never echoing the URL.
From `/record` or `/record/members/{id}` it redirects to `/record`, keeping a known `mode` (`versus` or `pickem`;
`parlays` is the default) and a positive numeric `season`. From `/pickem` it redirects to `/pickem` without the old
`week`. Any other screen, a missing header, or a bad header value lands on `/groups/{id}/week`.

Slip schedule routes manage recurring parlays for a group. They accept both HTML form submissions (returning
`HX-Refresh: true` for HTMX or 303 redirects) and JSON payloads (returning JSON entities). Handlers verify caller
membership in the target schedule's group; an unknown schedule or a request from a non-member answers 404 to avoid
leaking group existence. Input validation errors (blank name, duplicate name within the group, invalid slate scope, or
legs outside 1–5) answer 422.

### Slips

Slip routes require membership in the slip's group. A slip in another of the person's groups makes that group active; a
slip outside every group is 404.

| Method + path                              | Purpose                                                         | Request and response |
| ------------------------------------------ | --------------------------------------------------------------- | -------------------- |
| `GET /slips/draft`                         | Lazily find or create the viewer's `DRAFT` slip for a week in any group | Optional `?week=` and `?boost_open=1`; 303 to `/slips/{draftID}/pick` (forwarding `?boost_open=1` when set; `/slips/new` when there is no upcoming week). |
| `POST /slips/draft/legs`                   | Add a leg to the viewer's draft (creating it if needed)         | Accepts leg form fields, optional `return`, and `open=1`; `HX-Redirect` or 303 to `/slips/{draftID}/pick` (or `return` when adding to an existing draft). |
| `POST /slips/draft/legs/batch`             | Atomically add a batch of legs to the viewer's draft (creating or reusing it) | Indexed `legs[0][...]` fields, optional `from`, `return`, `open=1`, and `oob`; every leg must share one upcoming week (422/404 otherwise), lazily creates or reuses the `(group_id, week_id, user_id)` Draft, skips duplicate selections, and enforces the 20-leg draft cap. `HX-Redirect` or 303 to `/slips/{draftID}/pick`, `/build?slip_id={draftID}` for `from=build`, or `return` when reusing an existing draft without `open=1`. |
| `GET /slips/new`                           | Unified one-off / recurring create-slip page                    | Lists `UpcomingWeeks`; optional `?week=`, `?mode=recurring`, and `?slate_scope=` (or `?scope=`). Full page, carries `data-trail-skip`. |
| `GET /slips/new/games`                     | `#slip-create-games` partial for an upcoming week               | Query `?week_id=` (or `?week=`); 404 when not an upcoming week. |
| `POST /slips`                              | Create a one-off `custom` slip (`mode=one_off` with upcoming `week_id` and `game_id`s) or a recurring schedule (`mode=recurring` with repeating `slate_scope`); accepts `slip_mode` (`coop`/`versus`) and Versus rule fields (`chance_rule`, `chance_min_pct`, `chance_max_pct`) | 303 to `/slips/{id}` (or `/groups/{id}/week` for recurring with no upcoming match); 422 on validation errors. |
| `GET /slips/{id}`                          | Full slip page (runs `AutoLockVersusIfDue` on due Versus slips) | Full page, with inline combined odds (or Versus lobby / House leaderboard). `DRAFT` slips 303 to `/slips/{id}/pick`. |
| `POST /slips/{id}/commit`                  | Promote a `DRAFT` slip to a `LOCKED` Single-Player slip (`name`; always locks) | `HX-Redirect` or 303 to `/slips/{id}`; 422 re-renders `#pick-tray` inline on empty draft, kicked-off leg, or duplicate name. |
| `POST /slips/{id}/discard`                 | Delete the viewer's `DRAFT` slip and its legs                   | `HX-Redirect` or 303 to `/groups/{groupID}/week`. |
| `GET /slips/{id}/manage`                   | Manage slip page (rename, settings, and risk-tiered delete)     | Full page (`slip-manage`); 404 for non-members. |
| `POST /slips/{id}/rename`                  | Rename a slip at any status (`name`)                            | Updated Manage slip page; 422 on blank or duplicate name. |
| `POST /slips/{id}/settings`                | Update `legs_per_member`, `member_id`, `slate_scope`, and `game_id` on an `OPEN` slip (`ack_recurring=1` on active recurring group slips) | Updated Manage slip page (calls `reminders.Sync` when scope changes); 422 on validation or rule errors. |
| `POST /slips/{id}/delete`                  | Hard-delete a slip (`confirm_name` required for `TierHigh`)     | `HX-Redirect` or 303 to `/groups/{groupID}/week`; 422 on confirmation mismatch. |
| `GET /slips/{id}/pick`                     | Focused pick board: the featured shelf (Quick Picks or Finish/Best fits), game slate, open game's picks, and the dock | Full page; no bottom bar. |
| `GET /slips/{id}/pick/results`             | `#pick-body` for a window, filter, or game change                | Optional `?group=`, `?cat=`, `?win=`, `?sort=`, and `?game=` (legacy `?q=` is ignored and dropped); `#pick-body` partial. |
| `GET /slips/{id}/pick/detail`              | `#pick-detail` for a group, category, or sort change             | Optional `?group=`, `?cat=`, `?sort=`, `?win=`, and `?game=` (legacy `?q=` is ignored); `#pick-detail` partial, or the "Pick a game" placeholder without an open game. |
| `GET /slips/{id}/pick/signals`             | Dedicated Signals screen for an editable slip: tabs with counts, market/game/window filters, sort, reasons, "Show more", and the shared dock and tray sheet; rows add directly or open `GET /bets/add-sheet` when full or outside Versus rules | Full page (screen name `Signals`); optional `?sig=`, `?mk=`, `?gm=`, `?win=`, `?by=`, `?n=`, `risk`, `build=1`, and boost params. Locked or graded slips redirect to `/slips/{id}/pick` (`HX-Redirect` for HTMX). |
| `GET /slips/{id}/pick/signals/list`        | `#signals-body` for a tab, filter, sort, or "Show more" change   | Same query params; `#signals-body` partial with `HX-Push-Url` set to the page URL. |
| `GET /slips/{id}/pick/shelf`               | Safe / Balanced / Longshot featured-shelf swap                    | Optional `pickState` query (`?risk=`, `?game=`, `?win=`, `?build=1`, and the rest); `featured-shelf` partial, plus an out-of-band `#pick-state` block when rendered by the shelf route. |
| `POST /slips/{id}/pick/refresh`            | Force a pick-time odds refresh on an `OPEN` slip                 | Optional `game`, `group`, `cat`, `win`, `sort`; `#pick-body` partial (2m cooldown). Returns 422 when the slip is not `OPEN`. |
| `GET /slips/{id}/pick/swap`                | Swap sheet for one unpicked row                                 | Row fields in the query; swap partial. |
| `GET /slips/{id}/pick/dock`                | The fixed dock's count, combined price, and ticket signature    | Dock partial (full/slim faces on phones). Refreshes on `tray-updated` and `slip-updated`. |
| `GET /slips/{id}/tray`                     | The viewer's picks, warnings, and one action, loaded into the dock's sheet | Tray partial. Refreshes on `tray-updated` and `slip-updated`. |
| `GET /slips/{id}/panel`                    | Members, legs, odds, finalize/placed state, and banner          | Panel partial. Refreshes on `slip-updated`. |
| `GET /slips/{id}/pairs`                    | Lazy same-game pair readout into the slip panel slot            | `slip-pairs` partial built from `eval.ReportCache.Get` and `eval.ReadPairs`; empty 200 body when the slip is not `OPEN`/`LOCKED`, is live, lacks two counting legs in one game, the report is missing/empty/errored, or no pairs remain. Versus reads only the viewer's own legs. |
| `GET /slips/{id}/highlights`               | Lazy-loaded Quick Picks / Good Price / Best fits strip for an editable (`OPEN` or `DRAFT`) slip on the hub | On the hub, an empty slip with no viewer legs, 2+ open slots, and no explicit `risk`/`legs` query (even with an active **Boost goal**) returns `starter-bases-shelf` (up to 4; Co-Op open-slot cap, Versus per-leg/ticket bounds, and Boost rules applied); `&game=` returns a single-game shelf (up to 2 same-game bases) on an empty slip when at least one base qualifies and no full-slate Boost goal is active. A 1-slot empty slip, a game detail with no qualifying quick pick, explicit `risk`/`legs` query (without an active Boost), or full-slate Boost on game detail keeps the legacy strip. Optional `?risk=` (`safe`, `balanced`, `longshot`; defaults to `balanced`), `&legs=` (`2`–`6` on the slip hub to invoke `board.OptimizeParlays`; unset/`Auto` uses `SelectHighlights`), `&game=` (game-scoped `#pick-detail` strip), and boost goal params (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`); `highlights-strip` partial (`outerHTML` swap preserves `?risk=`, `&legs=`, and boost params on `board-updated`, empty body when non-editable/full, empty `#slip-highlights` wrapper when unseeded or `balanced` Auto has no matches without a boost, empty-mode note when a non-default mode, target leg count, or active **Boost goal** has no matches). |
| `GET /slips/{id}/share-card`               | Share-card preview inside `#slip-share-dialog`                  | `#slip-share-card` partial (`slip-share-view`). Refreshes on `slip-updated`. |
| `POST /slips/{id}/live/refresh`            | Force a live ESPN refresh for a slip                            | `#slip-panel` partial (10s per-slip cooldown); zero paid odds calls. |
| `GET /slips/{id}/export`                   | Export card for a `LOCKED` slip or a viewer's complete pre-kickoff Versus entry | Export partial scoped to the viewer on Versus slips (with injury-protection callout when eligible props are present). Embedded inside `#slip-panel` on pre-kickoff `LOCKED` slips (`Inline: true`, no `slip-updated` trigger) and Versus lobbies; refreshes on `slip-updated` in Live's secondary drawer. |
| `GET /slips/{id}/activity`                 | Activity feed (filters out opponent leg mutations on pre-reveal Versus slips) | Activity partial. Refreshes on `slip-updated`. |
| `POST /slips/{id}/members`                 | Add a group member from `user_id`                               | Panel partial. |
| `DELETE /slips/{id}/members/{userID}`      | Remove a member                                                 | Panel partial. |
| `PATCH /slips/{id}`                        | Change `name` or `legs_per_member`                              | Panel partial. |
| `POST /slips/{id}/legs`                    | Add the signed-in member's leg                                  | Panel partial, `leg-added` for quick add, refreshed pair row for `from=board` (`Hx-Trigger: tray-updated`), OOB `#pick-detail` for `from=detail` (`Hx-Trigger: tray-updated, slip-updated`), `#pick-body` for `from=pick` (`Hx-Trigger: tray-updated, slip-updated`), refreshed row marked Added or `#signals-body` for `from=signals` (`Hx-Trigger: tray-updated, slip-updated`), or `HX-Redirect` to `return` (default `/build`) for `from=research` (`Hx-Trigger: slip-updated`). |
| `POST /slips/{id}/legs/batch`              | Atomically add a combo of legs for the signed-in member         | Panel partial (`Hx-Trigger: slip-updated`), `#pick-body` for `from=board` or `from=pick`, or `pick-dock` for `from=dock` (`Hx-Trigger: tray-updated, board-updated, slip-updated`). |
| `GET /legs/{id}/edit`                      | Edit form filled from the leg with player autocomplete          | Leg form partial. |
| `PUT /legs/{id}`                           | Save the leg's pick fields                                      | Panel partial with `Hx-Trigger: leg-saved`, refreshed pair row with `Hx-Trigger: tray-updated` for `from=board` (plus `board-updated` when moving lines), or OOB `#pick-detail` with `Hx-Trigger: tray-updated, slip-updated` for `from=detail`. |
| `GET /legs/{id}/reasoning`                 | Owner-only conviction, estimate, tags, risk, and take sheet      | `leg-reasoning` partial; optional `?from=tray` targets the tray; 404 for non-owners and hidden pre-reveal Versus legs. |
| `PUT /legs/{id}/reasoning`                 | Save or clear the owner's reasoning (`action=clear` clears)      | Empty 200 with `Hx-Trigger: slip-updated, tray-updated`; 422 on validation errors, a graded slip, or a kicked-off leg; 404 for non-owners and hidden pre-reveal Versus legs. |
| `PUT /legs/{id}/result`                    | Grade the leg from an upper-case `result`                       | Panel partial. Any member may grade any leg; an unknown result is 422. |
| `POST /legs/{id}/vote`                     | Vote on someone else's leg with `value` 1, -1, or 0 to clear   | Panel partial. Only slip members vote, not on their own pick; a closed or Versus slip is 422. |
| `DELETE /legs/{id}`                        | Delete the leg                                                  | Panel partial; `?from=board` answers refreshed pair row, `?from=detail` answers OOB `#pick-detail` (`Hx-Trigger: tray-updated, slip-updated`), `?from=tray` answers the tray. |
| `POST /slips/{id}/finalize`                | Finalize an `OPEN` Co-Op slip into `LOCKED` once all legs are in | Panel partial with `Hx-Trigger: slip-updated`; triggers `KickSlipExportEnrich` on `OPEN` -> `LOCKED`. 422 on Versus slips (`ErrVersusNoManualLock`). |
| `POST /slips/{id}/reopen`                  | Reopen a `LOCKED` Co-Op slip back to `OPEN` for pick edits      | Panel partial with `Hx-Trigger: slip-updated`, or redirect to `/slips/{id}/manage` when `redirect=manage` is submitted. 422 on Versus slips (`ErrVersusNoManualLock`). |
| `POST /slips/{id}/ready`                   | Toggle the signed-in member's `ready_at` on an unrevealed Versus slip (`ready=1|0`) | Panel partial with `Hx-Trigger: slip-updated`; 422 on non-Versus slips, incomplete/invalid entries, or after kickoff reveal. |
| `POST /slips/{id}/placed`                  | Toggle the signed-in member's placed state (`placed=1|0`)       | Export partial with `Hx-Trigger: slip-updated` (plus `wager-prompt` when marking placed without a saved wager). Allowed pre-kickoff on Versus once the viewer's own entry is complete and valid. |
| `GET /slips/{id}/wagers/me`                | Render the signed-in member's personal wager form               | `slip-wager` partial for `#wager-dialog`; `?prompt=1` shows post-placed prompt copy; optional `?book=` and `?boost=` prefill unsaved wagers without overwriting saved ones. |
| `PUT /slips/{id}/wagers/me`                | Save or update the signed-in group member's personal wager      | `slip-wager` partial with `Hx-Trigger: {"slip-updated": true, "wager-saved": true}`; auto-marks placed when non-`OPEN`; invalid inputs answer 422. |
| `DELETE /slips/{id}/wagers/me`             | Clear the signed-in group member's personal wager               | Reset `slip-wager` partial with `Hx-Trigger: {"slip-updated": true, "wager-saved": true}`. |
| `GET /slips/{id}/events`                   | Live updates for the slip and its week; optional `?mode=pick` on an `OPEN` pick board | `text/event-stream`; see below. |

The leg form takes `market_type`, `selection`, `team`, `player_name`, `player_id`, `side`, `line`, `is_alt`, `odds`, and
`game_id`. Under `ANYTIME_TD`, a `td_tier` select (`1`, `1.5`, `2.5`) sets `line` and `is_alt`; any `ANYTIME_TD` line of
1.5 or more is stored as `is_alt`. The binding rules for alt legs are in [Slips](../concepts/slips.md). The form
provides a `<datalist>` of player names (`WeekPlayerNames`) populated from the week's rosters and props boards. When a
player market leg is saved, the handler automatically resolves `player_id` (ESPN athlete ID) and `team` via
`ResolvePlayerMatch`. The game picker lists the week's games that have not kicked off; a past week lists them all and
allows no game. When `selection` is blank, the handler builds the display text from the market fields. Each leg row on
the slip panel carries an `OVER`/`UNDER` badge on O/U legs, a "Research &rarr;" link (`/build/bet` for upcoming
non-`OTHER` legs, falling back to `/build` for kicked-off or `OTHER` legs), and `+ Add` on `OPEN` slips to open
`GET /bets/add-sheet` (pre-kickoff `LOCKED` leg rows omit `+ Add`). An unreadable number is 422 with "Odds need to be a
number.", "Line needs to be a number.", or a similar short message.

`?quick=1` turns the form into a quick add: the target becomes the game card's `#quick-add-{gameID}` element, and a
successful `POST` answers with the `leg-added` partial instead of the slip panel.

`POST /slips/{id}/legs/batch` accepts indexed leg fields (`legs[0][game_id]`, `legs[0][market_type]`, `legs[0][team]`,
`legs[0][player_name]`, `legs[0][player_id]`, `legs[0][side]`, `legs[0][line]`, `legs[0][odds]`, and optional
`legs[0][selection]`). It validates that the slip is `OPEN`, skips any selection already on the viewer's slip
(`db.SameSelection`), checks remaining `legs_per_member` capacity, inserts all new legs in one SQLite transaction
(`slips.Service.AddLegs`), writes activity entries, and publishes `slip:{id}`. Unreadable fields, empty batches, locked
slips, or insufficient capacity answer 422.

`POST /legs/{id}/vote` records an up vote (`1`), a down vote (`-1`), or a clear (`0`) on another member's leg. Voting
again with the same value changes nothing, and a change publishes `slip:{id}` without writing an activity entry, so the
actor's panel response and the other browsers' refresh both show the new tally. See [Slips](../concepts/slips.md#votes).

`GET /slips/{id}/wagers/me` renders `slip-wager` inside `#wager-dialog` (`?prompt=1` switches the header to
`"✓ Marked as placed"` / `"Log your wager for the Record Book?"`; optional `?book=` and `?boost=` prefill unsaved wagers
from an active **Boost goal** without overwriting saved wagers). `PUT /slips/{id}/wagers/me` saves or updates the
signed-in member's personal wager (`stake`, `odds`, optional `price_unknown`, `boost`, `protection_fee`, and `book`),
renders `slip-wager` (with a `Protected (+3%)` pill, **Total cost**, **To return**, and **Profit** when
`protection_fee > 0`, or `–` for return/profit when `price_unknown` is set), and emits
`Hx-Trigger: {"slip-updated": true, "wager-saved": true}` so `#wager-dialog` closes and the placed/wager summary
refreshes live. When no wager is saved, `wagerView` prefills `book` from `User.HomeBook` (or `LatestWagerForUser.Book`),
`stake` from `LatestWagerForUser.Stake`, and `boost` to `0` (with `0%`, `25%`, `30%`, `50%` boost chips and `FanDuel`,
`DraftKings` book chips), while leaving `odds` empty (labeled **Price before boost**) with a reference line showing
straight combined odds and implied percent. Saving on a non-`OPEN` slip marks `placed_at` if unset;
`DELETE /slips/{id}/wagers/me` clears the wager (leaving `placed_at` untouched), emits `slip-updated` + `wager-saved`,
and resets the form. Invalid numbers, non-positive stakes, blank odds without `price_unknown`, odds in `-99..99`,
negative boosts, fees outside `0..100`, or books over 40 chars answer 422. See
[Slips](../concepts/slips.md#wagers).

`GET /slips/{id}/events` serves one connection for one slip. If the slip is already `GRADED`, it answers immediately
with `event: bye` and returns without subscribing. Otherwise it subscribes to `slip:{id}` and `week:{weekID}`, sends
`slip-updated` and `board-updated` signals, pings every 25 seconds, and ends with `bye` at its deadline. When
`LiveWindow` is true (and not in sandbox mode), `WithLiveTick` triggers `KickLive` on connect and every 25 seconds while
the stream stays open, stopping on disconnect, `bye` deadline, or `Shutdown`. An `OPEN` pick board requests
`?mode=pick`, and only that combination enables the pre-game odds tick (`KickPickLines` every 60 seconds in production,
omitted in sandbox). Every stream opens with a `live-state` frame, and the slip page marks a `LOCKED` slip before
kickoff with `data-next-kickoff` so the client reconnects at its next game. See
[Live updates](../concepts/live-updates.md#client-webstaticappjs) for the client's connection states, resume control,
and change flash.

`POST /slips/{id}/live/refresh` loads the slip (404 if missing or outside the active group), runs
`ForceLiveRefresh(ctx, slip.ID, slip.WeekID)` (spending zero paid odds credits, subject to a 10-second per-slip
cooldown), and re-renders the `#slip-panel` partial.

`GET /slips/{id}/export` renders the export card on a `LOCKED` slip: the `Placed N of M` bar with member status pills
and a 1-tap `I placed it` / `Placed ✓` toggle (`POST /slips/{id}/placed`), a one-tap combined DraftKings or FanDuel link
when the book can take several picks, per-leg taps otherwise, the manual list, and the copy text. It reads stored odds
only and never fetches or writes. Open and graded slips omit `#slip-export`; pre-kickoff `LOCKED` slips embed it inline
inside `#slip-panel` without `hx-trigger="slip-updated from:body"`, and only Live's secondary drawer renders a
standalone `slip-updated` wrapper. The `finalize`, `reopen`, `placed`, and `wagers/me` responses carry
`Hx-Trigger: slip-updated` so the actor sees changes without waiting on SSE. See [Export](../concepts/export.md).

When a week has multiple slips, `GET /slips/{id}` and `GET /slips/{id}/panel` render a horizontal sibling slip switcher
bar (`[data-sibling-switcher]`) above the unified card on open and pre-kickoff `LOCKED` slips, and in the header on live
and graded slips, with links to each sibling slip and their status summaries (`(Locked)`, `(1/2 Picks)`, `(Won)`).

`GET /slips/{id}` also ensures a `share_token` via `EnsureSlipShareToken` and renders the header **Share** button,
`#slip-share-dialog`, and `#slip-share-card` (`slip-share-view`) for link sharing and client-side PNG capture via
`loadHtml2Canvas()`. `#slip-share-card` refreshes via `GET /slips/{id}/share-card` on `slip-updated`.

### Pick board

| Method + path                   | Purpose                                                                  | Response |
| ------------------------------- | ------------------------------------------------------------------------ | -------- |
| `GET /slips/{id}/pick`          | Focused pick board: the game slate, the open game's picks, and the dock   | Full page, no bottom bar |
| `GET /slips/{id}/pick/results`  | `#pick-body` for a search, window, or game change                         | `#pick-body` partial |
| `GET /slips/{id}/pick/slate`    | `#pick-slate` for a live board update                                     | Slate partial |
| `GET /slips/{id}/pick/detail`   | `#pick-detail` for a group, category, or sort change                      | `#pick-detail` partial, or the "Pick a game" placeholder |
| `GET /slips/{id}/pick/signals`  | Dedicated Signals screen for one editable slip                            | Full page (screen name `Signals`); no live stream |
| `GET /slips/{id}/pick/signals/list` | `#signals-body` for a tab, filter, sort, or "Show more" change         | `#signals-body` partial with `HX-Push-Url` set to the page URL |
| `GET /slips/{id}/pick/shelf`    | Safe / Balanced / Longshot featured-shelf swap                            | Optional `pickState` query (`?risk=`, `?game=`, `?win=`, `?build=1`, and the rest); `featured-shelf` partial, plus an out-of-band `#pick-state` block |
| `GET /slips/{id}/pick/players/{playerID}` | Slip-scoped player lines page                              | Full page, no bottom bar |
| `GET /slips/{id}/pick/players/{playerID}/body` | `#player-lines-body` partial for live/swap refreshes          | `#player-lines-body` partial |
| `POST /slips/{id}/pick/refresh` | Manual pick-time odds refresh on an `OPEN` slip with upcoming games      | `#pick-body` partial (2m cooldown); 422 when not `OPEN`  |
| `GET /slips/{id}/pick/swap`     | Swap sheet for one unpicked row                                          | Swap partial |
| `GET /slips/{id}/pick/dock`     | The fixed dock's count, combined price, and ticket signature            | Dock partial |
| `GET /slips/{id}/tray`          | The viewer's picks and warnings, loaded into the dock's sheet             | Tray partial |
| `GET /games`                    | 303 to the active group's week                                           | Redirect |
| `GET /games/{id}/props`         | Load one game's props on demand, or render its prop partial               | 200 inline `"Loading props…"` fragment (no sync `Hx-Trigger`; SSE `board-updated` on completion) when `?slip=`, otherwise cached props partial + loading notice |

`GET /slips/{id}/pick` is the hub's pick action. It filters the week's games for the slip via
`slips.FilterGamesForSlip`, so games outside the slip's scope or `slip_games` are omitted from the slate, window chips,
and detail drilldowns. It reads the filtered games, one `OddsForWeek` read, the week's rosters, and the viewer's legs,
then hands them to `internal/board`. The Week `featured-shelf` renders at the top of the slate (phone) and in the empty
detail pane (desktop): Quick Picks on an empty slip with 2+ open slots, or Finish my slip plus Best fits for this slip
once legs exist. Quick Pick `+ Add` posts to `POST /slips/{id}/legs/batch` with `from=pick`; single Best Fit `+ Add`
posts to `POST /slips/{id}/legs` with `from=pick`; both swap `#pick-body` and fire `tray-updated` and `slip-updated`.
Category and Player modes build rows with `board.BuildDualBookWithAlts`, which adds a tucked alt drawer per player
(exact-line DK ∩ FD rungs and 2+/3+ TDs; rungs post `is_alt=1`, and `GET /slips/{id}/pick/swap` reads `is_alt` too).
Grade mode stays on `board.BuildDualBook`. See [Slips](../concepts/slips.md) for the binding rules.
`board.BuildDualBook` filters to selections quoted by both DraftKings and FanDuel, folds one row per selection using the
viewer's home book (`draftkings` or `fanduel`, or FanDuel when unset) with no median line averaging, and drops games
that have kicked off. `board.Slates` turns the same rows into one card per upcoming game for the slate,
`board.StartedCount` counts the games that already kicked off for the empty state, and `board.Detail` shapes the open
game's header, tabs, and the active tab's lines or player cards. A card is marked unloaded when its game has lines but
no prop rows. The handler sets `Page.Wide`, so the header and main use `max-w-6xl`, and sets `data-live-url` for `OPEN`
and `LOCKED` slips so the page opens one stream, omitting it for `GRADED` slips.

The board's query contract:

| Parameter | Screen        | Meaning |
| --------- | ------------- | ------- |
| `game`    | slate, detail | The open game. Absent shows the slate. An unknown game, a kicked-off game, or a game the window hides is dropped. |
| `group`   | detail        | Grouping mode: `category` (default), `player`, or `grade`. Empty or unknown values resolve to `category`. |
| `cat`     | detail        | Optional category filter: empty/`All` (default, shows all non-empty sections), `lines`, `passing`, `rushing`, `receiving`, `tds`, `kicking`, or `defense`. `team_totals` folds into `lines`. |
| `win`     | slate         | Kickoff window: `thursday`, `sun_morning`, `sun_early`, `sun_late`, `sun_night`, or `monday`, in Eastern time. Unknown values fall back to any time. |
| `sort`    | detail        | `popular` (default, visibility tier for game lines and usage/breadth/prominence for props), `grade` (highest score first), `player`, `odds` (shortest price first), `line` (highest line first), or `matchup` (softest opposing defense EPA rank first). Unknown values resolve to `popular`. |
| `risk`    | shelf         | Finish my slip style: `safe`, `balanced`, or `longshot`. The shelf swap route preserves it in query state. |
| `eligible` | detail        | On Versus slips with `per_leg` Hit chance rules, `eligible=1` hides out-of-range options (off by default so ineligible rows render muted). |
| `bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg` | slate, detail, dock, tray, highlights | Active **Boost goal** params: book (`draftkings`/`fanduel`), boost percent, type (`any`/`sgp`/`sgp_plus`), min legs, min combined American odds, min per-leg American odds floor, and required game ID. Empty defaults are omitted from URLs. |
| `boost_open` | pick          | `boost_open=1` on `GET /slips/{id}/pick` opens the Boost Goal bar expanded on initial load. |
| `boost_sync` | results       | One-shot `boost_sync=1` on `GET /slips/{id}/pick/results` swaps `#pick-boost-bar` and `#pick-dock` out-of-band and is stripped from `HX-Push-Url`. |

A retired `sig` param on the pick board, Build, their partials, or the shelf is ignored and dropped from URLs. The
board's signal chips (`+EV`, `Good Price`, `Promising Picks`) show unpicked counts and are plain links to the Signals
screen.

The Signals screen keeps `win`, `risk`, `build=1`, and the boost params from the pick board and reads its own
parameters; a `build=1` visit back-links to `/build` and marks Build active. Signal chips carry that kept board state
without the open game.

| Parameter | Meaning |
| --------- | ------- |
| `sig`     | Signal tab: `ev` (missing or unknown opens it), `good_price`, or `promising`. Changing tabs keeps the window and game, drops the market, and resets `n`. |
| `mk`      | Market bucket: a `board.Category` (`lines`, `passing`, `rushing`, `receiving`, `tds`, `kicking`, `defense`); `team_totals` folds into `lines`. Empty or unknown means all. |
| `gm`      | Game ID filter. A game not in the signal and window's scope means all. |
| `by`      | Sort: `strength` (default, left out of URLs), `chance` (highest Hit chance first), or `kickoff` (soonest first). |
| `n`       | Legs to show: rounded up to a multiple of 25, from 25 (default, left out of URLs) to 1,000. Tab, filter, and sort changes reset it. |

The slate shows one card per upcoming game, ordered by kickoff, with the matchup and kickoff, venue and weather, the
spread and total as lines with no prices (and one lines-only DK/FD badge when the books differ, the spread's when both
split), and the prop count as text. Beside the card link sits a sibling footer of non-zero `+EV` and `Promising Picks`
counts, each its own plain link to the Signals screen with `sig` and `gm` set that keeps the board's window, risk,
build, and boost state; a zero count renders nothing and `Good Price` never appears on a card. No card shows a
moneyline, a price in parentheses, a price-chance pair, a Price tag count, or a top-props line. A game with no stored
odds still gets a card, with no lines and no props. The open game is highlighted.

Window chips are Thursday, Sun morning (before noon Eastern), Sun early (before 4), Sun late (before 7), Sun night, and
Monday. A chip shows how many rows it covers and appears only when it has rows. A card is a link with a plain `href` to
`/slips/{id}/pick?game=` and an `hx-get` to the results URL; both swap `#pick-body` and push the full page URL. The
results response also carries `HX-Push-Url` with the full page URL built from the resolved query. `#pick-slate`
re-fetches itself from `GET /slips/{id}/pick/slate` on `board-updated`, so the cards follow a prop sync without touching
the open detail.

Inside the open game, the detail has a pinned header with the back link, matchup, kickoff, venue, a Research link, and a
horizontal category chip bar (`All` plus non-empty categories). Below—when the slip is editable, the viewer has open
slots, and `cat` is empty (`All`)—sits the single-game `featured-shelf`: **Best fits in this game** (up to 4
conflict-free legs) plus at most one **Same-game stack** card carrying the SGP-tax note. Each Best Fit has a tag, fit
reason, price-chance pair, `+ Add` (`from=pick`), and `Why?` preview loading `GET /build/bet/preview`. Free chance
badges open the shared explainer card unless an acting control owns the tap. Omitted on narrowed category tabs. The
`Group by` switcher (`Category` default, `Player`, `Grade`) and sort chips (`Popular`, `Grade`, `Player`, `Odds`,
`Line`, `Matchup`) follow. Category, `Group by`, and sort chips swap `#pick-detail` and push the full page URL, leaving
the slate and its scroll alone. `#pick-detail` re-fetches itself on `board-updated`, and a `#pick-detail` swap
out-of-band syncs the standalone hidden `#pick-state` block in the slate. Pick forms and refresh buttons use
`hx-include="#pick-state"`; legacy `?q=` is ignored and dropped from URLs. The "All games" back link drops `game`,
`group`, `cat`, `tf`, and `sort`, keeps `win` and `eligible`, and swaps `#pick-body`.

`GET /slips/{id}/pick/detail` answers with `#pick-detail`: the open game's header, category chips, `Group by` and sort
chips, and collapsible `<details data-section=... data-keep-open=...>` sections (`Lines` or `Players` in
`Category`/`Player` modes, or `Good Price`, `Fair Price`, `Rip Off`, and `Ungraded` in `Grade` mode; the top two start
open, or all when narrowed to a category). Paired `OVER`/`UNDER` buttons each carry the priced book's line (`O 245.5`,
`U 245.5`) above the chance pill and price, and the name column marks the other book with its logo and line when the
books differ. `board.ScoreRows` scores every gradable row from cached SQLite signals (even at `remainingSlots == 0`) so
option rows render sibling Price tag `<details>` popovers and a `Research ▾` `<details>` disclosure
(`bet-research-control`, outside the pick `<form>`) that lazy-loads `GET /build/bet/preview` on first tap
(`open:basis-full` on phone, falling back to `Research ->` when `ResearchPreviewURL` is empty). Without an open game the
route renders the "Pick a game" placeholder, not the slate.

In `Category` and `Player` modes, options use `from=board` (`POST /slips/{id}/legs` with `quick=1&from=board`,
`DELETE /legs/{id}?from=board`, `PUT /legs/{id}` with `from=board`) and swap `closest .pick-line-group` with the
refreshed pair row (including pre-pick grade pills via `pickPairRow`) plus `Hx-Trigger: tray-updated`. In `Grade` mode,
options use `from=detail` (carrying `#pick-state`) and return an out-of-band `#pick-detail` swap with
`Hx-Trigger: tray-updated, slip-updated`.

At the limit, an unpicked option opens `GET /slips/{id}/pick/swap`, which lists unlocked legs; choosing one sends
`PUT /legs/{old}` with `from=board` (targeting `pick-line-...`) or `from=detail` in `Grade` mode (targeting
`#pick-detail`). A switch across lines in `from=board` adds `board-updated` to `Hx-Trigger`.

`GET /slips/{id}/tray` renders the viewer's slip sheet: the same chance and profit the dock stub shows, with the price
small beside them and the $5/$10/$25/$50 stake chips that rewrite both surfaces in place, the analyzer warnings that
name one of their legs, a **How chance adds up** disclosure wrapping the **Hit chance by legs** staircase card, the
viewer's legs with remove buttons (`DELETE /legs/{id}?from=tray`), progress, any active **Boost goal** rule checklist
and boosted payout preview, and one action back to the hub. It loads into the dock's sheet, reads `#pick-state` via
`hx-include`, and refreshes on `tray-updated` and `slip-updated`. Tray Sync-line, Remove, and Draft-commit forms also
include `#pick-state`. `GET /slips/{id}/pick/dock` renders the fixed dock with a `data-dock-sig` signature of the
viewer's own legs: a grabber toggle (`hx-disinherit="*"`) and the bar holding both the full face (the viewer's leg tiles
capped at six with a `+N` overflow, combined price, Hit chance, profit preview, **Boost goal** rules, and Versus target
line) and the slim one-line face (picked count, Hit chance, payout preview, and "Open picks"). Below `lg`, the browser
collapses the dock to slim when the signature matches what the viewer last saw (via opening the tray, tapping the
grabber, or eight quiet seconds); unchanged stream refreshes keep a slim dock slim. It reads `#pick-state` and refreshes
on the same two signals. Removing a leg from the tray fires both `tray-updated` and `board-updated`, so the dock and the
board follow.

A game with stored lines but no prop rows offers "Load them" on its slate card and in its open detail. The button calls
`GET /games/{id}/props?slip=` with `hx-swap="outerHTML"` and `hx-disabled-elt="this"`, which kicks off `KickGameProps`
in the background (singleflight-deduplicated) and immediately answers 200 with an inline "Loading props…" status
fragment (no synchronous `Hx-Trigger`). When the background sync finishes, `publishWeek` emits `board-updated` over SSE
so `#pick-slate` and `#pick-detail` refresh in place with the new props. When the slip is `OPEN` and upcoming games
remain in its slate scope, `GET /slips/{id}/pick` runs `SyncPickLines` (or `SyncPickGame` when an upcoming game is
open), and `GET /slips/{id}/pick/results` and `GET /slips/{id}/pick/detail` run `SyncPickGame` when an upcoming game is
selected (`game != ""`). Because `sync_state` stays fresh for 15 minutes (lines) and 30 minutes (props) on game days (2
hours otherwise), subsequent filtering, sorting, and `board-updated` reloads read SQLite only.
`GET /slips/{id}/pick/slate` and locked or graded slips never trigger odds syncs. On `OPEN` slips with upcoming games,
`pick-slate` and `pick-detail` also show a "Refresh odds" button that posts `POST /slips/{id}/pick/refresh`, enforces
group scope and `OPEN` status (422 if locked), runs `ForcePickRefresh` with a 2-minute cooldown, and returns
`#pick-body`. A week with no stored games says the slate has not synced. A week with games but no odds says the lines
have not synced once, above cards that carry no lines. Once every game has kicked off, the slate says picks are closed.

`GET /games` uses the old Games link as a 303 to `/groups/{active}/week`, where the week route renders the group's
overview landing page. Without an active group it redirects to `/`.

### Game props

`GET /games/{id}/props` without `?slip=` renders the standalone prop partial for one game from cached SQLite immediately
while kicking off `KickGameProps` (`odds:props:{game}`) in the background. When no props are cached yet it shows an
inline "Loading props…" notice alongside the empty state. When cached rows exist it renders team totals and player prop
quick-add pills grouped by player for passing, rushing, receiving, anytime TD, kicker, and defense props, alongside
links to game research and each player's research view. Each pill posts to `POST /slips/{id}/legs` with `quick=1` and
the game, market, team, player, side, line, and price prefilled, swapping the "Added {selection}" partial into that
card. The pills appear only when the newest slip in the week is `OPEN`. With no slip, the card links to `/slips/new`;
with a locked slip, it says picks cannot be added. "Custom leg" opens the same leg form with `game_id` set and
`quick=1`.

### Pick-Em

Pick-Em routes require membership in the active group resolved by `Scope`. They read cached `games` and `odds` from
SQLite only and never kick metered odds syncs. `GET /pickem` highlights Week in the bottom bar and backs to Week. See
[Pick-Em](../concepts/pick-em.md).

| Method + path                   | Purpose                                                                      | Response |
| ------------------------------- | ---------------------------------------------------------------------------- | -------- |
| `GET /pickem`                   | Render the weekly straight-up picking slate (optional `?week=`)              | Full page |
| `PUT /pickem/picks`             | Pick or switch a game winner (`game_id`, `team`)                             | Updated card partial + OOB `#pickem-progress` and `#pickem-to-slip` for HTMX, or 303 to `/pickem?week=`; 409 when locked, 422 on invalid team |
| `DELETE /pickem/picks/{gameID}` | Clear the viewer's pick for an unlocked game                                 | Updated card partial + OOB `#pickem-progress` and `#pickem-to-slip` for HTMX, or 303 to `/pickem?week=`; 409 when locked |
| `POST /pickem/to-slip`          | Create an `OPEN` custom slip with `ML` legs from 1–5 upcoming Pick-Em picks (`week_id`, `game_id`) | `HX-Redirect` or 303 to `/slips/{id}`; 422 on invalid count, unpicked game, or kicked-off game |

### Research

| Method + path                     | Purpose                                                                    | Response |
| --------------------------------- | -------------------------------------------------------------------------- | -------- |
| `GET /build`                   | Build tab: unified game-first pick board with target-slip switcher (`?slip_id=`, `?draft=1`) | Full page (`Page.Wide = true`, `TabResearch` active); cached SQLite only |
| `GET /build/bet/preview`       | Visual-first inline preview: thesis, mini player chart or team recent-form bars (EPA fallback), injury pills, filtered drivers, and FD vs. DK snapshot | `research-bet-preview` partial from cached SQLite tables; omits the tapped row's own price; empty note if missing/kicked off |
| `GET /build/legs/{id}/preview` | Live-safe inline leg preview: cached L5 chart or team EPA/weather/injuries | `research-leg-preview` partial from cached SQLite tables; 404 if missing, wrong group, or hidden pre-reveal Versus leg |
| `GET /build/bet`               | Per-bet research: cached prices, grade, collapsed drivers, market visuals, and ordered add targets | Full page; optional `?window=l5\|l10\|season` and `?slip_id=`; one form per eligible open slip or the viewer's own draft (`/slips/draft/legs` with `return` back to the page), or a reason line when none fit; 404 for a selection not on the cached slate or kicked off |
| `GET /bets/add-sheet`             | Ordered add-target chooser sheet for a bet selection (eligible open slips, then the viewer's own draft in any group) | `bet-add-sheet` partial into `#bet-add-dialog-body`; lists slip targets plus `+ Start a draft` / `+ Add to draft (N picks)`, or the reason sentence with a `+ New slip` link; 404 if missing game or `OTHER` |
| `GET /build/games/{id}`        | Game research: filtered injuries and prop player match list                | `research-game` partial for HTMX; full page with back link for plain visits |
| `GET /build/players/{espnID}`  | Player research: game log chart, correlated trends, Shape & Usage, opponent chart | `research-player` partial for HTMX; full page with back link for plain visits; optional `?window=l5\|l10\|season`; `?embedded=1` drops the duplicate header on HTMX swaps only |
| `GET /players/{playerID}`         | Standalone player lines page for the latest week                           | Full page (`TabResearch`); 404 if missing or off-slate |
| `POST /players/{playerID}/props`  | Load the player's game props on demand (`SyncGameProps`)                   | `#player-lines-body` partial; accepts optional `slip_id` |
| `POST /build/games/{id}/props` | Load one game's props from an explicit tap                                 | Game research partial after syncing that game's props |
| `POST /build/matches`          | Save manual player match from `odds_name`, `team`, and `athlete_id`        | Refreshed game research partial for HTMX; 303 to `/build` otherwise |

`GET /build` renders the unified game-first pick shell (`web/templates/pick.html` / `#pick-body`) with
`Page.Wide = true`, `TabResearch` active, no back arrow, and the week label. It resolves the target editable slip via
`slips.LoadView` / `slips.LoadViews`: requested `?slip_id=`, the first editable open club slip in the week, or the
viewer's Draft slip created lazily via `FindOrCreateDraftSlip` (`?draft=1` forces a Draft). A compact target-slip
switcher (`#build-slip-select` plus `+ New draft`) sits in the header, and `pickState` carries a hidden `build=1` flag
on HTMX partial requests so shelf adds, boost controls, and `Hx-Push-Url` stay on `/build?slip_id=...`; full-page URLs
drop the internal `build` flag. Full-page GETs read cached SQLite rows only and never kick `KickPickLines` /
`KickPickGame` or another paid sync. The same `pickState` query contract (`game`, `group`, `cat`, `win`, `sort`,
`eligible`, `risk`, and boost params) round-trips through `/build`; `boost_open=1` expands the Boost bar.

The old 3-tab Slip Builder (`For your slip` | `By game` | `Search all`), `GET /build/view`, `GET /build/workbench`,
`/build/suggest`, `#build-workbench`, and the old full-page research template are retired. The pick board's chips,
signal links to the Signals screen, and featured shelf handle browsing, quick adds, and navigation on both `/build` and
`/slips/{id}/pick`, while the header search overlay covers games, players, and lines; the Tier 2 bet page keeps
`GET /build/bet/preview`.

`GET /build/bet/preview` is Tier 1 of the consolidated two-tier Research flow. It reads cached SQLite tables only (zero
paid API calls) via `resolveBetContext` and `buildBetLineStory`, rendering the `research-bet-preview` partial as a
visual-first preview: the one-sentence *"Why this line is here"* thesis; a compact mini player L5 bar chart whose O/U
line is drawn on the same scale as the bars (or a 1-line L5 median fallback), or for team lines a mini recent-form bar
chart of the relevant margin/total mode with colored ATS/O-U line pills (falling back to 4-row head-to-head EPA matchup
bars when no form history exists); up to two compact injury pills; compact driver tiles; a home-book-first FD vs. DK
price snapshot plus fair no-vig estimate; `+ Add`; and `"Full breakdown & charts ->"` linking to `/build/bet`. It never
repeats the tapped row's own price badge. Driver tiles drop Last-5 median when the mini player chart replaces it, Team
offense when form or EPA bars render, and Injury report when injury pills show. Missing or kicked-off selections return
an inline empty message.

`GET /build/bet` is Tier 2. It matches the query's selection via `db.SameSelection`, ignoring `odds`. Without `line`
(and `/build/bet/preview` works the same way), it matches primary rows only. With an optional `line`, it matches that
exact rung across primary and alt rows (`board.BuildDualBookWithAlts` plus `db.SameLine`) and narrows the price snapshot
and "Compare all N books" to that line. It returns HTTP `404` with a `"Bet not found"` state when the game is unknown,
kicked off, or absent from the board. An optional `window` (`l5`, `l10`, or `season`, default `l5`) sets the player
chart window and is carried by the chart's toggle links. It renders: one unified top card combining selection, side
badge, market, grade, price beside the hit-chance pill, a 2-column FD vs. DK snapshot (`homeBook` first) with the de-vig
fair reference (`term-tip`), and an add block from `slips.LoadAddTargets` (the requested `?slip_id=` first when
eligible, then other open slips in the pick step, then the viewer's own draft; one form per target posting to
`/slips/{id}/legs` or `/slips/draft/legs` with `return` set to this page, or the reason line when nothing fits), and an
inline collapsed all-books disclosure (`data-all-books`, `"Book prices (N)"`); then either the embedded player research
panel or the team hero. Player research embeds `research-player` with `Embedded` set (no duplicate header or matchup
strip, one compact injury/GP/spread/weather line on the chart card), game log chart first with `L5`/`L10`/`Season`
toggle, per-bar own-line ticks, tap/hover bar highlights that mark the matching column in the context and
correlated-stat rows below, correlated trend rows with SVG overlay toggles (Def Snap %, Air Yards, YAC, and 20+ Yd
Plays/Runs), and a condensed Shape & Usage summary inside the chart card (an L5 range bullet, a `"Beat own line X/N"`
pill when historical lines exist, the expected-vs-actual callout when the L5 gap clears 10%, and market-scoped NGS and
box-stat tiles with sparklines: separation, time to throw, tight-window %, stacked box %, RYOE, aDOT, YAC over expected,
Exp INTs, air yards, YAC, 20+ yards, and defensive snaps) with one-tap `?` tips, then the opponent-defense chart. Team
research leads with head-to-head EPA matchup bars with a `Matchup | Overall` switch (plus the overall EPA spectrum), a
Pace & Pass Rush block below the EPA chart with plays/gm, pass rate, sacks allowed, sacks plus QB hits, and league
ranks, recent L5 scoring-margin / game-total bars with a `Margin | Total` switch defaulting to margin for spread/ML and
total for team totals, and cached ATS/O-U pills. Team totals plot and label the focus team's own score in a "Team
totals" panel and drop the cached combined closing-total pill, while game totals keep combined game points and O/U
pills; tapping or hovering a margin/total bar highlights its game label and colored ATS/O-U line pill below; EPA matchup
bars are static. A compact conditions and key injuries card follows; book prices stay collapsed at the bottom in a
visual table with FanDuel/DraftKings logos, line, price, and chance. The Hit chance receipt keeps its source label,
payout share, and payout multiple and adds a "What hit chance means" lead drill link plus a "See how accurate these
chances are" calibration link; book price chance badges open the shared explainer card.

`GET /bets/add-sheet` reads `game_id`, `market` (or `market_type`), `side`, `team`, `player_id`, `player_name`, `line`,
`is_alt` (forced on for 2+/3+ TD lines), `odds`, `selection`, and `return` (`safeReturnPath`, default `/build`),
returning 404 if `game_id`, `market`, or the game is missing or `market=OTHER`. It renders `bet-add-sheet` into
`#bet-add-dialog-body` from `slips.LoadAddTargets`: eligible `OPEN` slips in `StepPick` (`POST /slips/{id}/legs` with
`quick=1&from=research`) followed by the viewer's own draft in any group (`+ Start a draft` when it does not exist yet,
or `+ Add to draft (N picks)`, posting to `/slips/draft/legs`). When no target fits it renders the reason sentence
(kicked off, full draft, or no open slip with room) and a `+ New slip` link to `/slips/new?week={weekID}`.

`GET /build/games/{id}` reads cached injuries and rosters and renders injuries filtered to key positions (`QB`, `RB`,
`WR`, `TE`, `LT`, `OT`, `C`, `CB`, `S`), plus sportsbook prop names against their matched athlete. HTMX requests get the
`research-game` fragment; plain visits get the same sheet inside the layout with a back link to `/build` (or `?from=`).
The manual match fix form posts to `/build/matches`, which swaps `#research-game` for HTMX. `POST /build/matches` saves
a manual match from `odds_name`, `team`, and `athlete_id`, removes conflicting non-manual matches, backfills `player_id`
and `team` on matching odds and legs, returns the refreshed game research partial for HTMX, and redirects to `/build`
otherwise. `POST /build/games/{id}/props` runs `SyncGameProps` for that one game with the usual credit floors and
answers with the refreshed `research-game` partial.

`GET /build/players/{espnID}` answers with the `research-player` fragment for HTMX and a full page with a back link for
plain visits. Plain visits always render the self-contained sheet with its header and matchup strip; `?embedded=1` is
honored only on HTMX requests, so a middle-click or JS-off visit to an embedded swap link does not lose the player name,
team, injury, or matchup. Embedded mode drops the duplicate header and matchup strip and shows one compact
injury/GP/spread/O-U/weather line on the game-log chart card instead. The page renders the cached game log chart first
with its embedded condensed Shape & Usage summary (a `"Beat own line X/N"` pill when historical lines exist, an L5 range
bullet marking min–max, median, season mean, and today's line, the expected-vs-actual callout when the L5 gap clears
10%, and advanced/sparkline usage tiles with one-tap `?` tips), then the opponent-defense chart. The chart window toggle
(`?window=l5|l10|season`, default `l5`) and market tabs round-trip `embedded=1` when embedded. The player and
opposing-defense charts share a dotted O/U line when available, with per-bar `Def #N` and `vs POS #N` badges, per-bar
historical own-line ticks and `vs <line>` labels resolved from cached `odds` and `historical_lines` rows when present
(omitted when missing, with no external API calls), plus game weather footers. Below the bars, market-mapped correlated
stat rows (for example `Snap %`, `Def Snap %`, `Targets`, `Target Share`, `Air Yards`, `YAC`, `20+ Yd Plays/Runs`,
`Carries`, `Pass Att`, `CPOE`, `Total EPA`) align per-game values with recent-3 vs. season averages and a trend arrow;
each row with overlay data is a toggle button (`research-overlay-toggle`) that draws its SVG polyline overlay over the
Game Log bars, and tapping/hovering a bar highlights that game's column in the rows below. Dense windows (L10/Season)
shrink their bar gaps, drop the redundant OVER/UNDER captions for long seasons, and shorten week-line and weather labels
to fit wide screens without scrolling; phones keep the wider bars and scroll horizontally, opening on the latest game.
If `market` is omitted it resolves from `?leg_id=` or stored odds; market tabs use each market's own stored O/U line
unless `?line=` is set and preserve the active window.

### Player lines

`GET /players/{playerID}` and `GET /slips/{id}/pick/players/{playerID}` share `web/templates/player.html` and the
`#player-lines-body` partial (`player-lines-body`), grouping one canonical ESPN athlete's upcoming dual-book player
props by market category (`Passing`, `Rushing`, `Receiving`, `TDs`, `Kicking`, `Defense`) via `board.BuildPlayerLines`.
When the game has started, lacks loaded props, or has no props for that player, `#player-lines-body` renders the
matching empty or **Load props** state. Both GET routes read cached SQLite tables only (zero paid API calls) and return
404 when the player is missing from the scoped rosters or has no game in the scoped slate.

- `GET /slips/{id}/pick/players/{playerID}` enforces group and slip membership, scopes games via
  `slips.FilterGamesForSlip`, renders without the bottom bar, attaches `pick-dock`, `#pick-swap`, `#pick-tray-sheet`,
  and `LiveURL` (for `OPEN`/`LOCKED` slips), and renders each paired line with `pick-line-group` (`from=board`). An
  optional `?return=` (`safeReturnPath`) overrides the default parent link `/slips/{id}/pick?game={gameID}`.
- `GET /slips/{id}/pick/players/{playerID}/body` returns `#player-lines-body` with the same group/slip/game scope;
  `#player-lines-body` polls this endpoint on `board-updated from:body` in slip context.
- `GET /players/{playerID}` renders inside the Build tab for the latest week, using `player-line-group` cards with Price
  tag popovers, lazy `Research ▾` disclosures (`GET /build/bet/preview`), `Research ->` links, and `+ Add` triggers
  targeting `GET /bets/add-sheet`. An optional `?return=` (`safeReturnPath`) overrides the default parent link `/build`.
- `POST /players/{playerID}/props` is an HTMX-only (CSRF-guarded) on-demand prop load. It accepts an optional `slip_id`
  (query or form field); when set, it verifies group/slip membership and scopes games via `slips.FilterGamesForSlip`.
  When the player's game has not kicked off and `Refresher` is configured, it calls `SyncGameProps` for that game and
  returns the refreshed `#player-lines-body` partial (returning the current partial without syncing if the game has
  started or `Refresher` is nil).

### Record Book

| Method + path                                      | Purpose                                                                 | Response |
| -------------------------------------------------- | ----------------------------------------------------------------------- | -------- |
| `GET /record?season=&mode=`                        | Record Book for the active group, all time or one season (`parlays` default, `versus`, or `pickem`) | Full page; invalid or non-positive `season` is 400. |
| `GET /record/members/{id}?season=&mode=`           | Member Co-Op, Versus, or Pick-Em history for the period                  | Full page; invalid `id` or `season` is 400, out-of-group user is 404. |
| `GET /record/parts/{part}?season=&mode=&offset=`   | Group HTML fragment for `graded`, `closest`, `report`, or `history`     | HTMX fragment; invalid `season`/`offset` is 400, unknown part is 404, plain visit 303 to `/record` with mode and season. |
| `GET /record/members/{id}/parts/{part}?season=&mode=&offset=` | Member HTML fragment for `graded`, `closest`, or `history`      | HTMX fragment; invalid `id`/`season`/`offset` is 400, `report` or unknown part is 404, out-of-group user is 404, plain visit 303 to the full member page with mode and season. |
| `GET /recap?week=`                                 | Weekly Club Recap across Co-Op, Versus, and Pick-Em for one settled week | Full page; invalid/non-positive `week` is 400, another group's or unsettled `week` is 404. |

`GET /record` and `GET /record/members/{id}` accept `?mode=versus` for graded Versus match standings and history
(`record.Service.LoadVersusSeason` / `record.BuildVersus`) or `?mode=pickem` for graded Pick-Em standings and pick
history (`record.Service.LoadPickEmSeason`), defaulting to Co-Op parlays (`parlays`). Omitting `?season=` shows all
time; a positive year selects one season, and a non-positive or unreadable `?season=` answers `400 Bad Request`. Every
link, form, chart point, and part route keeps the active mode and period, and all-time week labels carry the year.
`GET /record` keeps `TabRecord` (no bottom tab current) and backs to Week, or `pc_trail` returns to `/groups`. See
[Pick-Em](../concepts/pick-em.md) and [Record Book](../concepts/record-book.md).

Both part routes require `HX-Request: true`; a plain visit answers 303 to the matching full page with the same mode and
season. `history` pages 25 rows at a time, and `?offset=` skips the rows already shown. Offset 0 returns the whole
section; a later offset returns rows to append plus an out-of-band replacement for the **Show more** link.
[Record Book](../concepts/record-book.md) covers what each page and part shows, reads, and caches.

`GET /recap?week=` requires authentication and an active group, calls `record.Service.LoadWeeklyRecap`, and renders
`web/templates/recap.html` with zero metered syncs and no personal dollar wagers. Without `?week=`, it defaults to the
newest settled week for the active group (or an empty state if none exist). Passing an invalid or non-positive `week`
answers `400 Bad Request`; requesting a week that is not settled for the active group answers `404 Not Found`.

### Analyzer guide

`GET /analyzer/guide` renders the Grading & Analyzer Guide behind `RequireUser` and `Scope`, with an optional `?from=`
back-arrow override; `GET /docs/grading` serves the same page as an alias inside Docs. The page renders
`web/templates/analyzer_guide.html` from `analyzer.Catalog()`, the same table the engine scores with: the reads at
`#hit-chance`, `#value-grade`, `#ticket-cost`, and `#sweat-pacing`, every Value and cut/callout row with its points, and
every construction-lint code at `#lint-<code>`. `#parlay-grade` remains as an empty alias target beside `#ticket-cost`.
A code without a catalog entry stays off the page, so the guide cannot drift from the live points.

An optional `?from=` query parameter points the header back arrow at that path when it passes `safeReturnPath`, which
accepts only a relative path: one leading `/`, no `//`, no backslash or control character, and no `scheme:` before the
first path slash. Absolute URLs are rejected. See [Analyzer](../concepts/analyzer.md) and
[Analyzer rules](analyzer-rules.md).

### Retired analyzer results

`GET /analyzer/results` and `GET /docs/evals` answer `301 Moved Permanently` to `/docs/grading`, forwarding only a safe
`?from=` path; other queries drop. See [Docs hub](../concepts/docs-hub.md) and [Analyzer](../concepts/analyzer.md).

### Docs hub and glossary

| Method + path        | Purpose                                                                         | Response |
| -------------------- | ------------------------------------------------------------------------------- | -------- |
| `GET /docs`             | Docs hub: quick jumps, six "How systems work" explainers, and common questions | Full page; optional `?from=` back-arrow override. |
| `GET /docs/glossary`    | Searchable glossary of betting and app terms                                    | Full page; optional `?q=` search and `?from=` back-arrow override. |
| `GET /docs/terms.json`  | Pre-annotated static term registry for the drill-in explainer card              | `application/json`; `public, max-age=3600`; zero database reads. |
| `GET /docs/market-eval` | Full-slate archived NFL market calibration, Price tag, cut bands, ticket calibration, and linter charts | Full page from `eval.ReportCache.Get` (zero archive scans); optional `?from=` back-arrow override. |

The three page routes render behind `RequireUser` and `Scope`, set `page.Tab = TabDocs`, and share the `docs-nav`
switcher (`Overview`, `Glossary`, `Grading & Rules`), forwarding a safe `?from=`. `GET /docs/market-eval` renders
`market_eval.html` (charts/tables or unavailable) and links from Record Book, Profile, and Grading & Rules via `?from=`.

`GET /docs` builds its content from static Go structs in `internal/web/docs.go` and reads no database; stable anchors
`#sys-grading`, `#sys-odds`, `#sys-live`, `#sys-autograde`, `#sys-sources`, and `#sys-export` stay fixed for deep links.
`GET /docs/glossary` filters the static `[]GlossaryEntry` slice in memory by name, category, summary, or example and
renders each at `#term-<slug>`. `GET /docs/terms.json` serves the same entries pre-encoded with drill-in links,
`public, max-age=3600`, and no database reads. See [Docs hub](../concepts/docs-hub.md).

### Bankroll

Bankroll routes read and write only the signed-in person's private rows across all groups and never reject a wager.
Foreign entry IDs answer 404. See [Bankroll](../concepts/bankroll.md).

| Method + path                  | Purpose                                                           | Response |
| ------------------------------ | ----------------------------------------------------------------- | -------- |
| `GET /bankroll`                | Private bankroll screen with overview, quick actions, settings, and ledger | Full page, back arrow to `/`, no bottom bar |
| `GET /bankroll/badge`          | Compact header balance pill partial                               | `header-bankroll-link` partial; refreshes on `wager-saved` and `bankroll-updated` |
| `POST /bankroll/entries`       | Add `deposit`, `withdrawal`, or `adjustment` (`kind`, `amount`, optional `note`) | `#bankroll-content` partial + `Hx-Trigger: {"bankroll-updated":true}`; 422 on invalid input |
| `PUT /bankroll/entries/{id}`   | Edit an owned entry (`kind`, `amount`, optional `note`)           | `#bankroll-content` partial + `bankroll-updated`; 404 for another user, 422 on invalid input |
| `DELETE /bankroll/entries/{id}`| Delete an owned entry                                             | `#bankroll-content` partial + `bankroll-updated`; 404 for another user |
| `POST /bankroll/balance`       | Set available balance to `amount` as one signed adjustment       | `#bankroll-content` partial + `bankroll-updated`; 422 on unreadable input |
| `PUT /bankroll/settings`       | Save sizing mode, base unit, horizon, and optional soft limit     | `#bankroll-content` partial + `bankroll-updated`; 422 on invalid values |

### Profile

| Method + path                  | Purpose                                                   | Response |
| ------------------------------ | --------------------------------------------------------- | -------- |
| `GET /me`                      | Profile: home book, Bankroll summary card, the group member list, and the notifications card with per-device state and alert-type switches | Full page |
| `POST /me`                     | Save `home_book` (`draftkings`, `fanduel`, or blank for No preference); 422 on other values | 303 to `/me` |
| `PUT /me/notifications/{kind}` | Save one alert type's `enabled` switch for the signed-in person | 200 saved `notification-switch` partial; 400 for an unknown kind or bad value; 404 when VAPID is off |
| `POST /users/{id}/active`      | Turn a group member on or off from `active`                | 303 to `/me` |
| `POST /push/subscription`      | Store or reassign this device's Web Push subscription (`endpoint`, `keys.p256dh`, `keys.auth`) | 204; 400 for bad JSON or a refused endpoint; 404 when VAPID is off |
| `DELETE /push/subscription`    | Remove this device's endpoint when it belongs to the caller (`endpoint`) | 204; 404 when VAPID is off |
| `POST /push/test`              | Send the test notification to the caller's own devices     | 204, even with no stored device; 404 when VAPID is off |

`POST /users/{id}/active` answers 422 for "You can't turn yourself off." and for a value that is not on or off. A user
outside the active group is 404.

`PUT /me/notifications/{kind}` accepts `new_slip`, `reminder`, `ready`, `my_result`, `friend_pick`, or `friend_leg` and
stores only choices that differ from the type's default. The three push routes and the alert-type save route require
`HX-Request: true` like every other write, and an expired HTMX session gets `HX-Redirect: /login`. The endpoint must be
`https` on a known browser push host, and each person keeps at most 10; an 11th replaces the oldest. See
[Notifications](../concepts/notifications.md) and [Push setup](../runbooks/push-setup.md).

### Bug reports

| Method + path      | Purpose                                                                      | Response |
| ------------------ | ---------------------------------------------------------------------------- | -------- |
| `POST /bug-reports` | Save a bug report (`description`, optional `page_url`, `screen_size`, `user_agent`, and base64 `screenshot` data URL) and optionally file a GitHub issue | 200 `bug-report-success` partial, or 400 `bug-report-error` partial on validation failure. |

`POST /bug-reports` caps bodies at 2 MiB, accepts `image/jpeg`, `image/png`, or `image/webp` `data:` URLs for
`screenshot`, and saves to SQLite before GitHub issue creation, so the user gets 200 even when GitHub is unconfigured or
unreachable. No screen posts to it now: the header Report a bug button and dialog were removed.

### Client timing beacon

| Method + path        | Purpose                                              | Response |
| -------------------- | ---------------------------------------------------- | -------- |
| `POST /client-timing` | Record one real-device tap as a structured log sample | 204 with no body; 400 for a rejected sample; `/login` (or `HX-Redirect`) when signed out |

`web/static/app.js` sends one small JSON beacon per measured interaction: an HTMX swap-paint tap or a full-page
navigation tap. The body is capped at 4 KiB, must be `application/json`, and is decoded strictly. Unknown fields,
trailing documents, another schema version, and values outside the shape below are all refused. A valid sample answers
204 and writes exactly one `client timing` log line; a refused sample logs nothing, so a malformed beacon cannot pollute
the metric or the weekly digest.

| Field            | Meaning |
| ---------------- | ------- |
| `v`              | Schema version. Only `1` is accepted. |
| `kind`           | `htmx` for a swap-paint tap, or `navigation` for a full-page tap. |
| `route`          | A canonical label from the fixed allowlist shared with `app.js`, such as `/slips/{id}/pick/results` or `/groups/{id}/week`. A raw path, a real ID, and an unknown label are refused. |
| `basis`          | The milestone `duration_ms` names: `swap-paint`, `fcp`, or `dcl`. `htmx` accepts only `swap-paint`; `navigation` accepts `fcp` or `dcl`. |
| `duration_ms`    | Required. The tap-to-paint measurement. |
| `request_ms`, `response_start_ms`, `response_download_ms`, `dom_content_loaded_ms`, `load_ms`, `fcp_ms` | Optional phases. Each must be finite, nonnegative, and at most 120000. An absent phase is omitted from the log. |

The route allowlist lives in `web/static/app.js`, `clientTimingRoutes` in `internal/web/client_timing.go`, and
`CLIENT_TIMING_ROUTES` in `scripts/weekly-stats.py` (including `/record/parts/{part}` and
`/record/members/{id}/parts/{part}`). Change all three together; the drift tests fail otherwise.

The handler reads no database and changes no application state. Its log line carries the kind, canonical route, basis,
and the supplied numbers, never the user, a raw URL, a query string, or element text. The beacon's own HTTP request is a
noise route, so its request log stays at Debug while the sample itself is Info.
[Deploy](../runbooks/deploy.md#client-tap-lookup) covers production lookup of those samples.

### Signed-in engagement beacon

| Method + path     | Purpose                                              | Response |
| ----------------- | ---------------------------------------------------- | -------- |
| `POST /engagement` | Record active screen time and named button taps     | 204 with no body; 400 for a rejected beacon; `/login` (or `HX-Redirect`) when signed out |

`web/static/app.js` counts active time on the current screen while the page is visible and in use. The clock stops after
3 minutes without a pointer, touch, scroll, or key event, so time before the cutoff counts and watching Live without
touching it stops counting after that. The browser sends and resets its totals on idle, hidden, page close, an in-place
screen change, and every 5 active minutes. The body is capped at 4 KiB, must be `application/json`, and is decoded
strictly; unknown fields, trailing documents, another schema version, and values outside the shape below are refused. A
valid sample answers 204; a refused sample answers 400 and logs nothing.

| Field       | Meaning |
| ----------- | ------- |
| `v`         | Schema version. Only `1` is accepted. |
| `path`      | The browser's raw pathname, such as `/slips/42/pick`. The server resolves it against the same screen table as page views, logs only the short screen name, and refuses a path that is not a full-page screen. A query string, a partial-only route, and an unknown path are refused. |
| `active_ms` | Required. Active milliseconds since the last send, finite, nonnegative, and at most 600000 (10 minutes). |
| `taps`      | Optional object mapping `data-track` names to counts. At most 40 distinct names, each counted 1 to 200 times. Every name must be in the fixed Go allowlist; lowercase words and hyphens only. |

The handler adds the account from the session. Each line carries `user_id` and the short `person` label, and the screen
name. Active time over zero writes one `screen time` line with `active_s`; each tap name writes one `button tap` line
with `action` and `count`. The lines never carry an email, full last name, or raw path. The beacon reads no store and
changes no state, and its own HTTP request is a noise route that logs at Debug. The exemption is exactly
`POST /engagement`, because `sendBeacon` cannot set the `HX-Request` header.

## Themes

### `pc_theme` cookie

Every full-page handler calls `web.ThemeFromRequest(r)` and sets `Page.Theme` before rendering
`web/templates/layout.html`. The `pc_theme` cookie is an unsigned UI preference validated against an allowlist in
`internal/web/theme.go`; it accepts only the permanent themes. Missing or unrecognized values fall back to `paper-turf`:

| Theme | Label | `color-scheme` | `theme-color` | Notes |
| ----- | ----- | -------------- | ------------- | ----- |
| `paper-turf` | Paper & Turf | `dark` | `#0f1e16` | Default. Deep stadium felt chrome with cream ticket cards. |
| `redzone` | RedZone | `dark` | `#090a0c` | Obsidian broadcast dark with turf green and gold accents. |
| `almanac` | 90s Almanac | `light` | `#fff8e7` | Warm cream sports almanac with crisp white cards and ink borders. |
| `thanksgiving` | Thanksgiving | `dark` | `#2a150c` | Holiday only, Monday 00:00 of Thanksgiving week to Tuesday 00:00 the next week Eastern, key `thanksgiving-YYYY`; never saved. |
| `christmas` | Christmas | `dark` | `#7f1d1d` | Holiday only, December 15 00:00 to December 27 00:00 Eastern, key `christmas-YYYY`; never saved. |

`WithHoliday` puts the active holiday on the request; a holiday theme shows unless `pc_holiday_off` names its key,
otherwise the saved pick applies. `ThemeFromRequest` returns the active theme, saved pick, and holiday window.
`layout.html` renders `data-theme="{{.ActiveTheme.ID}}"` with both meta tags, so SSR pages paint without flicker.

`pc_holiday_off` holds the holiday key a browser switched off for 30 days, with the same path and security flags as
`pc_theme`; a new year or holiday has a new key. The header `[data-theme-cycle]` button carries the saved pick and any
holiday key and theme ID in data attributes. Tapping cycles Paper & Turf, RedZone, 90s Almanac, the active holiday, then
around, updating `data-theme` and the meta tags in place with no server round-trip; permanent picks write `pc_theme`
with `Path=/; Max-Age=31536000; SameSite=Lax` (plus `; Secure` over HTTPS). The first tap away from a holiday shows the
saved pick, writes `pc_holiday_off`, and leaves `pc_theme` alone; cycling back to the holiday clears `pc_holiday_off`.

### Semantic theme tokens

`web/tailwind/tokens.css` (imported by the `web/tailwind/input.css` entry file) defines Tailwind v4 `@theme` color and
font tokens backed by `[data-theme="..."]` CSS custom properties, compiled into `web/static/app.css` via
`go generate ./...`:

- **Page and chrome (`bg-page`, `text-page-ink`, `text-page-muted`, `bg-chrome`, `text-chrome-ink`, `text-chrome-muted`,
  `border-chrome-border`):** used on `<body>`, the sticky header, bottom nav, and text directly on the page background.
- **Card and surface (`bg-surface`, `bg-surface-2`, `text-surface-ink*`, `text-surface-2-ink*`, `border-line`,
  `border-line-strong`):** used in cards, dialogs, tables, and inputs; each ink names its background so dark chrome
  pairs safely with light cards.
- **Accent and status (`accent`, `accent-text`, `positive`, `warning`, `danger`, each with `-soft` and `-ink`
  variants):** used for actions, focus rings, callouts, and status pills.
- **Mode (`--mode-solo*`, `--mode-coop*`, `--mode-versus*`):** arcade accents, soft fills, and inks for Single-Player,
  Co-Op, and Versus emblems, rails, banners, and mode tiles across every theme.
- **Component and Go-emitted classes:** `.ui-card`, `.ui-slip-card`, `.ui-next-card`, `.ui-odds`, `.ui-stamp`,
  `.ui-heads-up`, `.ui-ticket-stub*`, `.ui-mode-*`, `.badge-*`, `.grade-*`, `.sev-*`, `.bar-*`, and `.trend-*`.
- **Type floor (`text-2xs`):** `--text-2xs` sets the 11px minimum (`0.6875rem`). Lines, prices, Hit chance, and SVG
  chart labels use `text-xs` (12px); templates and view code never use arbitrary sizes under 11px.

Templates under `web/templates/` and view-model helpers in `internal/web/` use these semantic classes rather than raw
`slate-*` or `sky-*` palette utilities (except per-user `db.AvatarColor` swatches).

### Self-hosted fonts

No page loads fonts from Google. Six Latin `.woff2` files (about 82 KB total) and their three OFL license files live
directly in `web/static/` with versioned filenames for the one-year immutable static cache:

- `barlow-condensed-v13-latin-600.woff2`, `barlow-condensed-v13-latin-700.woff2` (`barlow-condensed-OFL.txt`)
- `ibm-plex-mono-v23-latin-400.woff2`, `ibm-plex-mono-v23-latin-500.woff2`, `ibm-plex-mono-v23-latin-600.woff2`
  (`ibm-plex-mono-OFL.txt`)
- `space-grotesk-v22-latin-500-700.woff2` (`space-grotesk-OFL.txt`)

`web/tailwind/fonts.css` declares all six `@font-face` rules with `font-display: swap` pointing at `/static/...`.

## Responses

### Status codes

| Code | When |
| ---- | ---- |
| 200  | Pages, partials, and successful HTMX writes. Redirects and refreshes send 200 with an `HX-*` header. |
| 201  | A created resource for JSON requests, such as adding a recurring schedule. |
| 204  | A successful write with no content returned, such as deleting a schedule, recording a client timing sample, or recording an engagement beacon. |
| 303  | A plain form redirect or landing redirect, such as create slip, save profile, logout, joining a group, the one-group landing, or a plain group switch. |
| 400  | A malformed form body, a bug report validation error, a refused client timing or engagement beacon, an unknown alert kind or bad value on a notification switch, a bad `slip` or `start` on the reminder post, or a failed Google round trip. |
| 401  | Missing or invalid bearer token on `POST /internal/prefill` or `POST /internal/reminders`. |
| 403  | A non-GET request without `HX-Request: true`, outside the exempt writes. |
| 404  | A missing slip, leg, member, or group; a resource in another group; an unknown invite token; a selection not on the cached slate at `/build/bet`; or either internal post when its token is empty. |
| 409  | A locked Pick-Em pick mutation (`PUT /pickem/picks` or `DELETE /pickem/picks/{gameID}`) after kickoff or once the game leaves `SCHEDULED`. |
| 422  | A fixable rule refusal or form error. The body is the short message shown in the form. |
| 500  | An unexpected store or render failure, a signed-in user with no group, a failed `RunPrefill` pass, or a failed reminder fire. |
| 503  | `POST /internal/prefill` in sandbox mode, or `/healthz` when SQLite is unreachable. |

Rule violations from `internal/slips` (`ErrLegLimit`, `ErrKickoffLocked`, `ErrGameOutsideScope`, `ErrSlipNotOpen`,
`ErrLegsNotReady`, and the rest) and schedule rules (`ErrScheduleNameRequired`, `ErrScheduleNameTaken`, invalid scope,
or invalid leg count) answer 422 with a short descriptive message. The form shows it and keeps every pick allowed.

### HTMX headers

| Header        | Meaning |
| ------------- | ------- |
| `HX-Redirect` | Navigate the browser to a new page without swapping an empty body. |
| `HX-Refresh`  | Reload the current page, used after an invite reset or leave. |
| `HX-Push-Url` | Write a full page URL into the address bar after a partial swap, used by the pick board, Build screen, and shelf swaps. |
| `HX-Trigger`  | Fire a client event. `leg-saved` closes the leg form's bottom sheet. `tray-updated` refreshes the pick dock and tray, and `board-updated` refreshes `#pick-slate` and the open game's `#pick-detail`. |

Writes that change the slip return the refreshed panel, so the page reflects the new state without a reload. Partials
listen with `hx-trigger="slip-updated from:body"` for live updates.

### Failed taps

HTMX requests time out after 30 seconds (`htmx-config` in `layout.html`). When a user-triggered GET or any write fails,
`web/static/app.js` ignores requests cancelled as the page closes (`pagehide`), ignores background refreshes, and skips
controls inside `[data-own-error]` (the Record Book lazy sections). Otherwise it shows one message in the form's
`[data-form-error]` slot or a theme-colored `role="alert"` toast (inside the topmost open `<dialog>` so sheets never
cover it; a new message replaces the old one):

| Failure | Message |
| ------- | ------- |
| 409 or 422 | The server's short reason (in `[data-form-error]` when present, else a toast) |
| Other HTTP error status | `That didn't go through. Try again.` |
| Connection error (`htmx:sendError`) | `No connection. Check your signal and try again.` |
| Timeout (`htmx:timeout`, 30s) | `That took too long. Check your picks before trying again.` |

### Server-sent events

The stream answers with `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`, and
`X-Accel-Buffering: no`, and flushes every frame.

| Frame                    | Meaning |
| ------------------------ | ------- |
| `event: live-state`      | First frame on every stream (and again when `/live/events` winds down from live to idle), carrying `{"live":<bool>,"deadlineSec":<int>}`. Continuous live streams send `deadlineSec: 0` until all tracked weeks leave their live window. |
| `event: slip-updated`    | The slip changed; refetch the panel and activity. |
| `event: board-updated`   | The week's games or odds changed; refetch the board. |
| `event: bye`             | The slip is `GRADED`, `/live/events` has no active slips or weeks, or the stream hit its deadline; close without retrying, and reopen on user interaction, window focus, or tab visibility. |
| `: ping`                 | A comment every 25 seconds to keep proxies from closing the connection. |

Every event but `live-state` carries `data: {}`. Events are signals only, never slip data, so the page fetches its own
view.

## Related

- [Slips](../concepts/slips.md): members, legs, and the editing and locking rules behind the 422s.
- [Live updates](../concepts/live-updates.md): the hub, stream deadlines, and the `EventSource` client.
- [Access](../concepts/access.md): sign-in, cookies, and the middleware.
- [Groups](../concepts/groups.md): invites, the active group, and what it scopes.
