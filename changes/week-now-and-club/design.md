# Design: Week: now first, club second

## Key decisions

<!-- Filled in by the planner: no person answered these questions. Confirm them before implementing. -->

**Approach.** Restructure `web/templates/week.html` into two tiers and stop rendering the two reference lists. Now keeps
the group header, the draft card, the spotlight ticket cards (whose live block is the live strip), and the Pick-Em
summary. Club becomes one compact card: the three-metric group record, the latest recap link, the member count as the
only link to `/groups`, and exactly one Record Book link. Recurring schedules move to `/groups`, rendered for the active
group inside its card. Recent slips leave the page: graded slips already sit in the Record Book's `Every slip` history
(`record-history-coop`), and ungraded `OPEN` and `LOCKED` slips stay listed on the Live tab, because
`db.Store.ActiveSlipsForUser` returns every open or locked slip regardless of kickoff.

**Touches.** `web/templates/week.html`; `internal/web/home.go` (`GroupOverviewPage`, `groupOverviewInput`,
`buildGroupOverviewPage`, `loadGroupWeekOverviews`, `groupWeek`); `internal/groups/groups.go` and
`internal/groups/handlers.go`; `web/templates/groups.html`; a shared `group-schedules` partial in
`web/templates/partials.html`; `scripts/phone-allow.json`; `docs/concepts/groups.md`. Tests in
`internal/web/home_test.go`, `internal/web/home_overview_test.go`, `internal/web/record_test.go`,
`internal/web/record_period_test.go`, and `internal/groups/handlers_test.go`.

**Must not change.** The spotlight ticket card markup, including the two class strings
`internal/web/template_components_test.go` pins in `week.html`; the pick-step card's behaviour (one `Pick 2 more`, no
`ui-ticket-stub-stub`); the landing group list in `web/templates/partials.html` and the `/` handler; the slip page;
every Record Book page; the tab model; how schedules work, are created, toggled, edited, or deleted; the schedule write
routes; and the `data-track` names on the schedule controls.

**Done when.** Shared, solo, and outsider weeks read as Now then Club; the page has one `/record?season=` link plus the
recap link; a person reaches schedules from `/groups` with toggle, picks-per-person, delete, and add still working;
every link the page carries today still resolves; the page renders fewer sections; the first item still starts inside
the phone budget; the phone audit stays green with updated allowance selectors; and screenshots at 360, 412, and 448
look right.

## Context

The week page is one template and one view model in `internal/web/home.go`. `groupWeek` loads the active week, the
group's recent slips, the graded slips for the record season, the group's schedules, its members, the latest recap, and
the viewer's draft, then `buildGroupOverviewPage` shapes them. Nothing about the page is shared with another route:
`loadGroupWeekOverviews` and `buildGroupOverviewPage` are called only from `groupWeek`.

Three constraints shape the work:

- The record snapshot link is pinned. `internal/web/record_period_test.go` asserts the week page carries
  `href="/record?season=2026"`, so the club strip keeps that exact link.
- Copy is pinned by tests. `internal/web/home_test.go` asserts `Group record`, `Recent slips`, `Recurring schedules`
  (twice), `Members`, `No finished slips yet.`, `href="/slips/new?mode=recurring"`, and `href="/groups"`.
  `internal/web/record_test.go` asserts the week body carries `data-match-log="recent"`, mode emblems, and outcome
  stamps. Those assertions move with the material they describe.
- Audit allowances are selector-keyed. `scripts/phone-allow.json` holds three `week-shared`, two `week-solo`, and two
  `week-outsider` entries, one of them `#content > section > section:nth-of-type(2) > …`, and four `groups` entries
  (`#invite-1`, `#invite-2`, and two position-dependent ones). Removing or adding sections shifts those selectors, and a
  stale allowance fails the audit.

### Before

```mermaid
flowchart TD
  WK["GET /groups/{id}/week<br/>groupWeek"] --> LOAD["loadGroupWeekOverviews<br/>week slips, recent slips, views"]
  WK --> EXTRA["graded slips, schedules,<br/>members, latest recap, draft"]
  LOAD --> BUILD["buildGroupOverviewPage"]
  EXTRA --> BUILD
  BUILD --> PAGE["GroupOverviewPage"]
  PAGE --> T1["week.html: header + draft card"]
  PAGE --> T2["spotlight ticket cards<br/>live block when live"]
  PAGE --> T3["Pick-Em summary"]
  PAGE --> T4["Group record card<br/>recap link + /record?season="]
  PAGE --> T5["Recent slips (data-match-log=recent)"]
  PAGE --> T6["Recurring schedules<br/>toggle, picks per person, delete, add"]
  PAGE --> T7["Members strip + Invite friends"]
```

## Approach

### After

```mermaid
flowchart TD
  WK["GET /groups/{id}/week<br/>groupWeek"] --> NOW["Now tier"]
  WK --> CLUB["Club tier"]
  NOW --> N1["header + draft card"]
  NOW --> N2["spotlight ticket cards<br/>existing live block is the live strip"]
  NOW --> N3["Pick-Em summary when open"]
  CLUB --> C1["Group record (season): W-L, Streak, Graded"]
  CLUB --> C2["latest recap link (data-recap-link)"]
  CLUB --> C3["one link: /record?season={season}"]
  CLUB --> C4["member count, the only link to /groups"]
  GRADED["graded slips"] --> RB["Record Book Every slip<br/>record-history-coop, unchanged"]
  UNGRADED["open and locked slips"] --> LIVE["Live tab<br/>ActiveSlipsForUser, unchanged"]
  SCHED["group schedules"] --> GP["GET /groups<br/>active group card"]
  GP --> S1["group-schedules partial<br/>toggle, picks per person, delete, add"]
```

**Now tier.** No new markup and no new headings. The header, the draft card, the spotlight cards, and the Pick-Em card
render exactly as they do today, including the quiet-state `No active slip right now` card. The live strip the proposal
names is the spotlight's existing `data-spotlight-live-progress` block, so the page gains no data and no card.

**Club tier.** One `ui-card ui-card-pad` section that keeps the `Group record ({{.Record.Season}})` heading and the
three-metric grid, so `GroupRecordSnapshot` and its tests are untouched. Its header row carries the recap link
(`data-recap-link`) and one `Record Book →` link to `/record?season={{.Record.Season}}`. Under the grid it carries one
line whose only link is `{{.MemberCount}} members · invite & schedules` to `/groups`, which is where invites already
live and where schedules now live. The Members strip and its `Invite friends →` link go away; the action survives one
tap away.

**Where recent slips go.** No new list and no Record Book change. The Record Book's lazy `Every slip` section
(`GET /record/parts/history`, partial `record-history-coop`) already lists graded slips newest first with mode emblems
and outcome stamps, and its season picker reaches other seasons. Slips that are neither spotlighted nor graded (a locked
slip whose games finished, or a stale open slip from an old week) keep a home on the Live tab, which lists every open or
locked slip. `db.Store.RecentSlipsForGroup` and the store's draft-exclusion tests stay; the week page simply stops
calling it.

**Where recurring schedules go.** `/groups` is rendered by `internal/groups`, which already imports
`webui "github.com/kalverra/parlay-club/internal/web"` for `Page`, `NewUser`, and `RecordBookHref`. The schedule routes
(`/groups/{id}/schedules`, `…/active`, `PATCH`, `DELETE`) stay in `internal/web` and keep their membership checks; only
the rendering moves.

```mermaid
sequenceDiagram
  participant B as browser
  participant G as groups.Handlers (GET /groups)
  participant S as db.Store
  participant W as webui (internal/web)
  B->>G: GET /groups
  G->>S: ForUser, Members(active group), GroupSlipSchedules(active group)
  G->>W: NewScheduleViews(schedules, memberCount)
  W-->>G: []ScheduleView (mode, scope badge, rules, picks, active)
  G-->>B: groups.html with group-schedules on the active card
  B->>W: POST /groups/{id}/schedules/{sid}/active (unchanged route)
```

Three seams carry that move:

- `internal/web` exports `NewScheduleViews(schedules []db.GroupSlipSchedule, groupMemberCount int) []ScheduleView`, the
  current `buildScheduleViews` promoted, so mode presentation stays defined once next to `modePresentation`.
  `ScheduleView` is already exported.
- `internal/groups.InviteStore` gains
  `GroupSlipSchedules(ctx context.Context, groupID int64) ([]db.GroupSlipSchedule, error)`. `*db.Store` already
  implements it, so the existing `var _ InviteStore = (*db.Store)(nil)` assertion keeps the seam honest.
- `web/templates/partials.html` gains a `group-schedules` partial holding the section markup moved out of `week.html`.
  Every page parse already includes `partials.html`, so `groups.html` can call it and so can `mode-emblem`.

The block renders only inside the card whose `Current` is true, matching how Week, Record Book, and Live already follow
the active group. A person with several groups switches group to manage another group's schedules, exactly as they
switch today to see another group's week. The block keeps `+ Add recurring slip` (`/slips/new?mode=recurring`, which
uses the active group) and, for a solo group, the plain `/slips/new` link; `GET /slips/new` defaults to the first
upcoming week, so no week has to be loaded on `/groups`. For a group with no schedules the block reads
`No recurring schedules configured.`

**View model changes in `internal/web/home.go`.** `GroupOverviewPage` drops `RecentSlips []RecentSlipCard` and
`Schedules []ScheduleView`, and replaces `Members []User` with `MemberCount int`. `groupOverviewInput` drops
`RecentSlips`, `RecentSlipViews`, and `Schedules`. `buildGroupOverviewPage` drops the recent-slip loop, the
spotlight-exclusion set it needed only for that loop, and the member view slice; spotlight selection, ordering, live
progress, and the Pick-Em card stay byte-for-byte the same. `loadGroupWeekOverviews` stops calling `RecentSlipsForGroup`
and stops adding recent slips to the `slips.LoadViews` batch, so the page loads fewer rows. `groupWeek` stops loading
schedules. The recent-slip helpers that lose their only caller (`recentSlipResult`, `recentResultClass`,
`versusReasonTone`, `RecentSlipCard`, `recentSlipsLimit`, and the `record.BuildVersusSlipEntry` call) go with them, and
the `record` import goes if nothing else in the file uses it.

**Rejected alternatives.** Moving schedules into a new web-owned page would add a signed-in GET route, an engagement
screen-table entry, and a second places to look; the proposal names the groups page. Rendering each group's schedules on
its own `/groups` card would break the active-group model every other screen uses and would make the audited `groups`
scenario much taller. Adding a `Now` or `Club` heading would spend vertical space the first-item budget does not have.

## Verification

Run `go build ./... && go vet ./... && go test ./...` plus `mise run phone-audit` (27 scenarios × 3 viewports × the two
default themes) after each phase.

**Week page, all three scenarios** (`--scenario week-shared`, `week-solo`, `week-outsider`, at `360 × 800`, `412 × 915`,
and `448 × 997`):

- The page renders the header, the spotlight (or the quiet-state card), the Pick-Em card when it has games, and exactly
  one club strip. `Now` content precedes the club strip.
- No `Recent slips`, `Recurring schedules`, `data-match-log="recent"`, or members strip on the page.
- Exactly one `href="/record?season=` link, the recap link only when a recap exists (`internal/web/recap_test.go` keeps
  asserting `data-recap-link` is absent for a group with no settled weeks), and one link to `/groups`.
- The pick-step card still shows `Pick 2 more` exactly once and carries no `ui-ticket-stub-stub`.
- No horizontal overflow at 360 and no new `squeezed`, `clipped`, or `low-contrast` finding.
- The first primary item starts within about `120px` of the top, and the page is shorter than before (fewer sections, no
  avatars row).

**Empty states.** A group with no qualifying slip still shows `No active slip right now` with its `+ Build a slip` and
`+ Start a slip` actions and its `Next up: Week N.` line. A group with no finished slips shows `0-0`, `–`, and `0` in
the club strip, no recap link, and its Record Book link resolves to the Record Book's own `No graded slips yet` card. A
group with no schedule shows `No recurring schedules configured.` on `/groups`. The outsider week (a person whose only
group is their own solo group) reads the same two tiers.

**Nothing lost.** Every link the week page carried still resolves: `/slips/{id}/pick`, `/slips/{id}`, `/slips/draft`,
`/slips/new`, `/pickem?week=`, `/recap`, `/record?season=`, and `/groups`. Graded slips stay reachable in the Record
Book `Every slip` list (`GET /record?season=…` and `GET /record/parts/history`), and a locked or open slip that is not
spotlighted stays reachable from `/live`. The landing group list (`GET /`, full page and HTMX refresh) is unchanged: it
still shows both groups, `Pick 2 more`, `No slip yet`, `data-refresh-on-visible`, and no `data-live-url`, and a person
with one group still redirects to that group's week.

**Schedules on `/groups`.** The active group's card lists its schedules with the same names, mode emblems, scope badges,
rules, `Active`/`Inactive` toggle, `Picks per person` select, and delete confirm as before; toggling, changing picks per
person, and deleting still answer through the existing routes with the same `data-track` names (`toggle-schedule`,
`save-schedule`, `delete-schedule`). `+ Add recurring slip` and, for a solo group, the plain `/slips/new` link are
present. A non-member still gets 404 from the write routes. The `groups` audit scenario stays green, including its
`#invite-1` and `#invite-2` allowances.

**Guards.** `internal/web/chance_badge_guard_test.go`'s `week` case still passes (the draft card's price-chance pair is
untouched). `internal/web/template_components_test.go` still finds both pinned class strings in `week.html`.
`internal/web/engagement_test.go` needs no new entry in either phase: no route is added, and `/groups` is already the
`Group settings` screen.

## Risks

- **Audit allowances go stale.** Dropping two sections renumbers `#content > section > …` selectors, and adding a block
  inside a group card can shift the `groups` entries; a stale allowance fails the audit loudly. Mitigation: each phase
  re-runs the audit and rewrites only the affected entries with their reasons.
- **A pinned copy assertion fails after the move.** `Recent slips`, `Recurring schedules`, `Members`,
  `No finished slips yet.`, and `data-match-log="recent"` disappear from the week page. Mitigation: update those
  assertions to the new surface in the same task and keep a negative assertion (`NotContains`) so the sections cannot
  creep back.
- **Dead code left behind.** The recent-slip helpers and the `record` import lose their callers; leftover unexported
  functions fail the `unused` linter and an unused import fails the build. Mitigation: delete them in the task that
  drops the view model fields, then run build, vet, and lint.
- **Schedules become harder to find.** A person who manages schedules from the week page now needs `/groups`.
  Mitigation: the club strip's single `/groups` link says `members · invite & schedules`, and the schedules block keeps
  its heading and its `+ Add recurring slip` action.
- **A schedule form posts for the wrong group.** The block renders from the active group but posts to web routes that
  re-check membership. Mitigation: the routes stay unchanged and keep answering 404 for a non-member; the `/groups` test
  asserts the forms carry the active group's id.
- **Reachability of an ungraded slip.** Dropping the recent list removes the only in-app row for a locked slip whose
  games are final but not yet graded. Mitigation: the Live tab lists it (verified by reading `ActiveSlipsForUser`), and
  the design keeps the store method and its tests in place.

## TODO

### Phase 1: Now and Club on the week page

Complexity: medium (one template, one view model, and one loader in a single package, plus four test files that pin the
removed copy and a dead-code cleanup the compiler and linter will catch).

Risk: medium (removing two sections renumbers the week audit allowance selectors and a stale allowance fails the audit;
several assertions pin copy that moves, while the spotlight markup and the pinned class strings must survive unchanged).

- [ ] Restructure `web/templates/week.html` so the header, draft card, spotlight cards, and Pick-Em summary form the Now
      tier and one `Club` card follows them: keep the `Group record ({{.Record.Season}})` heading and the three-metric
      grid, keep the `data-recap-link` link, replace `Full record book →` with the single `Record Book →` link to
      `/record?season={{.Record.Season}}`, add one `{{.MemberCount}} members · invite & schedules` link to `/groups`,
      and delete the Recent slips and Members sections. Keep the spotlight card, the quiet-state card, and the two class
      strings `template_components_test.go` pins. Update `internal/web/home_test.go` and `internal/web/record_test.go`
      to assert the two tiers, one `/record?season=` link, one `/groups` link, and one `Pick 2 more`, and to assert
      `Recent slips`, `Recurring schedules`, `Members` heading, `No finished slips yet.`, and `data-match-log="recent"`
      are absent; keep `internal/web/record_period_test.go`'s `/record?season=2026` assertion true.
- [ ] Trim the week view model and loads in `internal/web/home.go`: drop `RecentSlips`, `Schedules`, and `Members` from
      `GroupOverviewPage` and add `MemberCount`; drop `RecentSlips`, `RecentSlipViews`, and `Schedules` from
      `groupOverviewInput`; delete the recent-slip loop, the spotlight-exclusion map, the member view slice, and the
      helpers and types that lose their only caller (`RecentSlipCard`, `recentSlipResult`, `recentResultClass`,
      `versusReasonTone`, `recentSlipsLimit`); stop calling `RecentSlipsForGroup` and stop batching recent slips into
      `slips.LoadViews` in `loadGroupWeekOverviews`, keeping spotlight selection, ordering, and live progress identical.
      Update `internal/web/home_overview_test.go` to the new fields and add a case proving an ungraded non-spotlight
      slip is still listed by `db.Store.ActiveSlipsForUser` so the Live tab keeps its home.
- [ ] Re-run `mise run phone-audit` for the `week-shared`, `week-solo`, and `week-outsider` scenarios, rewrite the
      changed `scripts/phone-allow.json` selectors with their reasons, review the three viewports' screenshots, and
      update the `/groups/{id}/week` paragraph in `docs/concepts/groups.md` to describe the two tiers and the one Record
      Book link.

### Phase 2: Recurring schedules move to the groups page

Complexity: medium (a new cross-package seam: an exported view builder in `internal/web`, a store method on
`internal/groups.InviteStore`, and a shared template partial consumed by `groups.html`).

Risk: medium (the audited `groups` scenario gains markup inside a card whose allowances are position-dependent, and a
mistake would leave a schedule control posting for the wrong group or missing from the page).

- [ ] Export `NewScheduleViews` from `internal/web` (promote `buildScheduleViews` next to `modePresentation`), add
      `GroupSlipSchedules` to `internal/groups.InviteStore`, and render the active group's schedules inside its
      `/groups` card through a new `group-schedules` partial in `web/templates/partials.html` that carries the section
      moved out of `week.html` with the same heading, mode emblems, scope badges, rules, `Active`/`Inactive` toggle,
      `Picks per person` select, delete confirm, `+ Add recurring slip` link, solo `/slips/new` link, and
      `No recurring schedules configured.` empty state, keeping the `data-track` names and the existing
      `/groups/{id}/schedules…` routes. Extend `internal/groups/handlers_test.go` to cover the rendered block, the empty
      state, the solo link, and the active-group id on the forms.
- [ ] Remove the Recurring schedules section from `web/templates/week.html`, drop `Schedules` from `GroupOverviewPage`
      and `groupOverviewInput`, and stop loading schedules in `groupWeek`. Update `internal/web/home_test.go` and
      `internal/web/home_overview_test.go` so they assert the week page has no schedule markup and the `/groups` page
      carries it, and update the `/groups` and `/groups/{id}/week` paragraphs in `docs/concepts/groups.md`.
- [ ] Re-run `mise run phone-audit` for `groups`, `week-shared`, `week-solo`, and `week-outsider`, rewrite the changed
      `scripts/phone-allow.json` entries with their reasons, and review the three viewports' screenshots of `/groups`.
