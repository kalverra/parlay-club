# Design: Top bar navigation

## Key decisions

**Approach:** The server gives every inner screen a parent link, drawn as a back arrow where the home button sits. A
small script keeps a per-tab trail of screens and points the arrow at the previous one. The group switch answers with a
place to go instead of a reload. Ruled out: `history.back()`, because pick board filters add history entries and Back
would undo filters one at a time.

**Touches:** The layout, the shared page data, each inner screen's handler, the group switch handler, and `app.js`. What
makes a group active, the bottom tabs, and all saved data stay the same.

**Done when:** On an installed phone app, picking a group from another group's slip lands on the picked group's week
page. Live, slip, back returns to Live. A slip opened from an alert with no earlier screen goes back to its group.

## Context

- `POST /groups/switch` (`internal/groups/handlers.go`) sets `pc_group` and answers `HX-Refresh: true`. The browser
  reloads the same URL. `groupWeek` (`internal/web/home.go`) and `loadSlip` (`internal/web/slips.go`) then call
  `setGroup` for the group in the path, which undoes the switch.
- `web/templates/layout.html` draws the header from `webui.Page`. Pages are built in `slipHandlers.pageWithTab`,
  `pickEmHandlers.pageWithTab`, `researchHandlers.page`, two literals in `internal/groups`, and one in
  `cmd/server/sandbox.go`. Player, docs, live, record, and recap screens go through `slipHandlers`.
- Links use full page loads, not `hx-boost`. Pages send `Cache-Control: no-store`, so going back always refetches.
- The pick board and Research change their URL in place with `hx-push-url` or the `HX-Push-Url` header.
- `safeReturnPath` (`internal/web/analyzer.go`) already guards the `from` and `return` parameters that docs, player, and
  bet pages use for their back links.
- Tapping an alert reuses an open app window through `client.navigate` in `web/sw.js`, or opens a new one.
- There is no JavaScript test runner. Go tests check markup, headers, and strings in `app.js`.

## Approach

### Before

```mermaid
sequenceDiagram
  participant B as Browser on group 1 slip
  participant S as Server
  B->>S: POST /groups/switch (group 2)
  S-->>B: pc_group=2, HX-Refresh
  B->>S: GET the same slip
  S-->>B: pc_group=1, group 1 slip
```

### After

```mermaid
sequenceDiagram
  participant B as Browser on group 1 slip
  participant S as Server
  B->>S: POST /groups/switch (group 2), HX-Current-URL
  S->>S: Choose where to land
  S-->>B: pc_group=2, HX-Redirect /groups/2/week
  B->>S: GET /groups/2/week
```

### Where a group pick lands

`switchGroup` parses `HX-Current-URL` and uses only its path and two known parameters. It never echoes the URL.

| Current path | Lands on |
| ------------ | -------- |
| `/record` or `/record/members/{id}` | `/record`, keeping a known `mode` and a numeric `season` |
| `/pickem` | `/pickem`, without the old `week` |
| Anything else, or a missing or bad header | `/groups/{id}/week` |

A member page goes to the group page because that member may not be in the new group. Picking the group that is already
active follows the same table. Non-members still get a 404.

With one group, the name in the header links to `/groups/{id}/week`. Group settings stay reachable from the members
strip on that page.

### Back arrow

`webui.Page` gains `Back *BackLink`, where `BackLink` has an `Href`. When it is set, the layout draws an arrow labeled
"Back" with a `data-back` attribute. When it is nil, the layout draws the home button as today. The arrow is a plain
link to the parent, so it works before the script loads.

| Screen | Parent |
| ------ | ------ |
| `/slips/{id}`, `/slips/new` | The group's week page |
| `/slips/{id}/manage`, `/slips/{id}/pick` | The slip |
| `/slips/{id}/pick/players/{id}` | The pick board, with its filters |
| `/players/{id}` | The safe `return` path, or `/research` |
| `/research/bet` | The safe `from` path, or `/research` |
| `/record/members/{id}` | `/record` with the same mode and season |
| `/recap` | `/record` |
| `/docs` | The safe `from` path, or `/` |
| `/docs/*` pages | The safe `from` path, or `/docs` |
| `/me`, `/groups`, `/dev/sandbox` | `/` |

Main screens have no parent and keep the home button: `/`, `/groups/{id}/week`, `/live`, `/pickem`, `/research`, and
`/record`. The join page also keeps it.

The page-level back links come out of the slip manage, pick, player, bet, member, recap, docs, guide, and market eval
templates. "← Games" on the pick board and "← All bets" in Research stay, because they move inside one screen.

### The trail

`app.js` keeps `pc_trail` in `sessionStorage`: a list of `{path, url}`, oldest first. Each screen appears once.

```mermaid
flowchart TD
  LOAD["Page loads"] --> MAIN{"Has a back arrow?"}
  MAIN -->|no| RESET["Trail = this screen"]
  MAIN -->|yes| SEEN{"Path already in the trail?"}
  SEEN -->|yes| CUT["Drop everything after it"]
  SEEN -->|no| ADD["Add it"]
  CUT --> PREV{"A screen before this one?"}
  ADD --> PREV
  PREV -->|yes| HREF["Point the arrow at it"]
  PREV -->|no| KEEP["Keep the server's parent link"]
```

- Main screens reset the trail, so it stays short. A cap of 20 guards against odd loops.
- A screen's saved URL updates on `htmx:pushedIntoHistory` and on `pagehide`, so Back restores the pick board or
  Research with the filters last used.
- `/slips/new` carries `data-trail-skip` and is never saved, so Back from a new slip does not reopen the form. Pages
  without the app header, such as sign-in and shared slips, clear the trail.
- A stored URL is used only if it starts with a single `/`. Bad or blocked storage leaves the parent link in place.
- Browser and Android back still work. They land on a screen that is in the trail, or start a new entry.

## Verification

- `go test ./...`, lint, and `good-vibes check` pass.
- Switch handler table test: each row above, a foreign host in the header, a bad `season`, an unknown `mode`, no header,
  and a non-member.
- A server-level test follows the switch from a slip and from a week page in group 1, then loads the result and checks
  that `pc_group` is still group 2. This is the reported bug.
- A route table test renders every full-page signed-in route and checks for exactly one of the home button or the back
  arrow, with the expected parent. A route missing from the table fails.
- `from` and `return` with an outside address fall back to the default parent.
- By hand at 360 px in all three themes, with a long group name and the sandbox button showing.
- By hand in the installed app on one iPhone and one Android phone:
  - Live, slip, back. Record Book, member, slip, back, back.
  - Pick board with filters, player page, back.
  - Create a slip, then back.
  - An alert with the app closed, and again with the app open.

## Risks

- **The trail points at a slip someone just deleted.** Back shows a 404. The deleter is sent to the week page, which
  resets the trail, so this needs another person to delete it at the wrong moment. The Groups tab still works from any
  other screen.
- **`pagehide` does not fire on some phone.** Back still goes to the right screen, with older filters.
- **A new screen ships without a parent.** The route table test fails.
- **Merge conflicts.** `deeper-record-book` rewrites the member page header, so it waits for this change.

## TODO

### Phase 1: Group menu goes where it says

Complexity: low (one handler and one link, following redirects the app already uses)

Risk: low (small change with server tests that reproduce the bug)

- [x] Make `POST /groups/switch` answer with the landing table above, and link a lone group's name to its week page.
      Cover the table, the reported bounce, and the single-group header in tests. Update `docs/concepts/groups.md` and
      `docs/reference/routes.md`.

### Phase 2: Back arrow

Complexity: medium (every inner screen needs the right parent, and the trail must agree with in-page URL changes)

Risk: medium (the bar is on every screen, and the trail script has no automated browser test)

- [x] Add `Page.Back` and the arrow, set a parent on every inner screen, and remove the page-level back links, with the
      route table test.
- [x] Add the trail to `app.js`, with `data-trail-skip` on the new slip form and Go checks on the markup it depends on.
      Document the arrow, the trail, and the parent rule in `docs/reference/routes.md`.

## Reviews

- [ ] Final review: claude@claude-sonnet-5-6
