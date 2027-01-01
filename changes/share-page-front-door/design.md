# Design: Share page as the front door

## Key decisions

No person answered the scaffold's questions, so this section was filled in by the planner and needs a read before
implementation.

**Approach.** A server-rendered band in `web/templates/share.html`, above the slip, whose line and link come from a
small view built in `internal/web/share.go` from one new request-scoped seam: a viewer ID read from the session cookie
on a route that runs outside `RequireUser`. The band's sign-in link points at `/login?from=/s/{token}`, and
`internal/auth` learns one extra accepted return shape, `/s/` plus a 32-character hex token.

**Touches.** `web/templates/share.html`; `internal/web/share.go`, `internal/web/routes.go` (`Dependencies`), and the
`SlipPage` root type; `internal/web/share_test.go`; `internal/auth/handlers.go` plus `web/templates/login.html` and
`web/templates/dev-login.html`; `cmd/server/main.go` wiring; `docs/reference/routes.md` and `docs/concepts/access.md`,
both edited in place inside their line budgets. Nothing changes about what a share token exposes, the slip's own markup,
`/slips/{id}` access, the sign-in method, or the page's cache header.

**Done when.** A signed-out viewer reads one plain line and a sign-in link; signing in through Google or the dev form
lands back on the same `/s/{token}`. A signed-in member of the slip's group reads a line and a link into that group. A
signed-in viewer outside the group reads the plain line and no link, and still gets 404 from `/slips/{id}`. The page
renders with no session, no cookies, and no client script, the isolation assertions in `assertPublicShareIsolation`
still hold, and the signed-out scenario still screenshots cleanly at 360, 412, and 448.

## Context

`web.NewShareHandler` serves `GET /s/{token}` on the outer mux, outside `RequireUser`, `Scope`, and `kickOnPage`. It
copies `Dependencies` and sets `UserFrom`, `GroupsFrom`, `GroupFrom`, `SetGroup`, `Refresh`, `Reminders`, `Push`, and
`Stream` to nil, so a shared page renders with no viewer, no group, no metered refresh, and no live stream. It then
looks the slip up by `slips.share_token` (16 random bytes as 32 lowercase hex characters), builds the page with
`buildSlipPage`, replaces `data.Page` with just a title and theme, and trims activity, siblings, reopen, pairs, and pick
reasoning.

The page template is `web/templates/share.html`, whose data root is `SlipPage` (`internal/web/slips.go`), which embeds
`Page`. Because the handler overwrites `data.Page`, `Page.User`, `Page.Groups`, `Page.Bankroll`, and `Page.Search` stay
nil and the layout renders signed-out chrome. The band's state must travel in its own field and leave `Page` alone.

```mermaid
flowchart LR
  REQ["GET /s/{token}"] --> MUX["outer mux, no RequireUser"]
  MUX --> SHARE["NewShareHandler"]
  SHARE -->|"publicDeps: UserFrom, GroupsFrom, GroupFrom, SetGroup = nil"| BUILD["buildSlipPage"]
  BUILD --> PAGE["SlipPage with Page replaced by title + theme"]
  PAGE --> TPL["share.html -> slip-share-view -> footer text"]
```

Two facts about sign-in shape the design. First, `internal/auth`'s `safeReturn` accepts **only** a `/join/` path as a
post-sign-in destination, and `destination` falls back to `/` for anything else, so `/s/{token}` is dropped today.
Second, `deps.UserFrom` is `auth.UserFrom`, which reads the user that `RequireUser` put on the request context; the
share route never runs that middleware, so `UserFrom` reports no user there even for a signed-in browser. A viewer seam
has to read the session cookie itself. `internal/web` cannot import `internal/auth` (auth imports web), so the seam is a
function type on `Dependencies` that `cmd/server` fills with `cookies.SessionID`.

Copy rules come from `PHILOSOPHY.md`: plain or lightly funny, never a nudge to bet, never a promise about winning, and
no joke about losses or a gambling problem.

## Approach

### The viewer seam

Add one optional dependency and one small view type.

```go
// ViewerID names the signed-in user a request's session cookie carries,
// without requiring one. The server passes cookies.SessionID; the share page
// uses it to tell a signed-out viewer from a member. A nil function treats
// every viewer as signed out.
ViewerID func(*http.Request) (int64, bool)
```

```go
// FrontDoorView is the band above a shared slip. The zero value renders nothing.
type FrontDoorView struct {
	// State is "signed-out", "member", or "outsider".
	State     string
	Line      string
	LinkHref  string
	LinkLabel string
}
```

`NewShareHandler` keeps `deps.ViewerID` (it nulls only the context-based seams) and derives the band after the slip
loads:

1. `ViewerID` nil or no session: state `signed-out`.
2. Otherwise load the user row with `Store.UserByID`. A missing row, an inactive row, or an error: state `signed-out`,
  with the error logged. Fail closed.
3. Otherwise `Store.IsMember(ctx, slip.GroupID, user.ID)`. True: state `member` with `LinkHref` set to
   `/groups/{slip.GroupID}/week`. False: state `outsider`. A read error logs and falls back to `outsider`.

Those two reads are local SQLite reads on a route that already reads the slip, add no paid odds call, and run once per
request. `Page` is untouched, so no viewer name, avatar, group name, or balance reaches the page.

### The band and its copy

The band goes in `share.html`, inside the existing `data-share-page` section and before `slip-share-view`, so it stacks
above the slip and keeps the slip as the page's content. It is a paragraph with an optional link: no `<form>`, no
`hx-*`, no `data-track`, no script. The share card partial (`slip-share-card`) reuses `slip-share-view`, not
`share.html`, so the PNG capture and the signed-in share dialog are unchanged.

The band sits on the page canvas, not inside a card, so it uses the page ink tokens (`text-page-muted`,
`hover:text-page-ink`), which `TestPageCanvasViewsUsePageInkTokens` in `internal/web/contrast_test.go` enforces for
canvas text.

```html
{{if .FrontDoor.Line}}
  <p class="text-xs text-page-muted" data-share-front-door="{{.FrontDoor.State}}">
    {{.FrontDoor.Line}}
    {{if .FrontDoor.LinkHref}}
      <a href="{{.FrontDoor.LinkHref}}" class="underline decoration-line-strong underline-offset-2 hover:text-page-ink"
        >{{.FrontDoor.LinkLabel}}</a
      >
    {{end}}
  </p>
{{end}}
```

Draft copy, for a person to confirm or replace:

| State         | Line                                                                                                   | Link                                   |
| ------------- | ------------------------------------------------------------------------------------------------------ | -------------------------------------- |
| `signed-out`  | "Sunday Parlay Club is where friends build one parlay together and see the chance on every leg."        | "Sign in" to `/login?from=/s/{token}`  |
| `member`      | "This slip belongs to a group you're in."                                                               | "Open the group" to `/groups/{id}/week` |
| `outsider`    | the same plain line as `signed-out`                                                                     | none                                   |

The line says what the app is, keeps every price's chance on the page, promises nothing about winning, and asks for no
bet. The outsider state says nothing about membership, so a signed-in viewer learns no group name and no group exists or
not. The link is a quiet text link, not a filled button, so the slip keeps the page's weight.

### The return path

`/login` is the one entry that works with or without Google configured, so the band links there and carries the slip's
own path as `from`. `internal/auth` accepts that value only when it is `/s/` followed by exactly 32 lowercase hex
characters, which is what `EnsureSlipShareToken` mints. The `/join/` rule stays exactly as it is, so
`TestGoogleCallbackDropsANonJoinReturnPath` and `TestDevLoginDropsANonJoinReturnPath` (which posts `/games`) keep
passing. Every other shape, including `https://…`, `//host`, a backslash, a control character, a query string, and
`/s/../x`, is dropped and the browser lands on `/`.

`/login` renders the Google link and the dev link with `?from=` appended only when `from` is present, so the existing
assertions on `href="/auth/google/start"` and `href="/dev/login"` still hold. `googleStart` prefers a valid `from` over
the cookie's return path; `devLogin` prefers a valid hidden `from` field over the cookie, so the dev form survives its
own POST. `destination` keeps the `/join/` behavior and adds the `/s/` shape.

### The sign-in round trip

```mermaid
sequenceDiagram
  participant V as Browser
  participant S as GET /s/{token}
  participant L as GET /login
  participant G as GET /auth/google/start
  participant D as GET and POST /dev/login
  V->>S: open a shared link
  S-->>V: slip plus band, link to /login?from=/s/{token}
  V->>L: GET /login?from=/s/{token}
  L-->>V: Google link and dev link carry from
  V->>G: GET /auth/google/start?from=/s/{token}
  G-->>V: pc_oauth ReturnTo /s/{token}, 302 to Google
  V->>D: GET /dev/login?from=..., POST with hidden from
  D-->>V: 303 to /s/{token}
```

### Before

```mermaid
flowchart LR
  LINK["Friend opens /s/{token}"] --> SLIP["Slip: members, legs, Hit chance, findings"]
  SLIP --> FOOT["Footer text 'Sunday Parlay Club', not a link"]
  FOOT --> END["No next step; sign-in from anywhere lands on /"]
```

### After

```mermaid
flowchart LR
  LINK["Friend opens /s/{token}"] --> BAND["Band: one plain line plus a link"]
  BAND --> SLIP["Slip: unchanged"]
  BAND -->|"signed out"| LOGIN["/login?from=/s/{token}"]
  LOGIN --> BACK["Back on the same shared slip"]
  BAND -->|"signed in, member"| GROUP["/groups/{id}/week"]
  BAND -->|"signed in, outsider"| LINE["The plain line only"]
```

### Rejected options

- **Keep the sign-in link out of `internal/auth` and accept landing on `/`.** Rejected: the proposal's goal is a return
  to the shared slip.
- **Point the band at `/auth/google/start` directly.** Rejected: it disappears when Google is not configured, which is
  exactly the sandbox and dev case the review scenario uses.
- **Set the return cookie from the share handler.** Rejected: `internal/web` cannot import `internal/auth`, and a cookie
  write on a public capability URL buys nothing over a query value.
- **Render the viewer through `Page.User`.** Rejected: it would light up signed-in chrome (search, group switcher,
  balance pill, `html2canvas`) on the app's only public page and break `assertPublicShareIsolation`.
- **Link an outsider to the slip or the group.** Rejected: `/slips/{id}` and `/groups/{id}/week` answer 404 for a
  non-member, and a link that 404s is worse than no link.

## Verification

Standard gate, collapsed: `go generate ./...`, `go build ./...`, `golangci-lint run ./...`, `go test -short ./...` (plus
`go test -race ./...` on the final gate), `mise run tooling-typecheck`, and `good-vibes docs lint` at 0 errors.

Behavioral checks, all in Go against the real store and embedded templates:

- **Signed out:** `GET /s/{token}` with no `ViewerID` (and with `ViewerID` returning false) renders
  `data-share-front-door="signed-out"`, the plain line, and `/login?from=/s/{token}` URL-escaped; the response also
  carries the slip unchanged and passes `assertPublicShareIsolation`.
- **Member:** a second user who joined the slip's group renders `data-share-front-door="member"` with
  `href="/groups/{groupID}/week"` and no sign-in link.
- **Outsider:** a signed-in user in another group renders `data-share-front-door="outsider"` with the plain line, no
  link, and no group id or group name anywhere in the body; `GET /slips/{id}` for that user still answers 404.
- **Inactive or missing user row:** the band falls back to `signed-out` and the page still answers 200.
- **No session, no client script:** the band's markup contains no `<form`, no `hx-`, no `<script`, and no `data-track`;
  the existing isolation assertions cover the rest.
- **Return path, Google:** `GET /login?from=/s/{token}` renders links carrying `from`;
  `GET /auth/google/start?from=/s/{token}` writes a `pc_oauth` cookie whose `ReturnTo` is that path and the callback
  answers 303 to it.
- **Return path, dev:** `GET /dev/login?from=/s/{token}` renders a hidden `from` field, and `POST /dev/login` with it
  answers 303 to `/s/{token}`.
- **Rejected return shapes:** a table of `from` values (off-site URL, `//host`, backslash, CR/LF, query string,
  `/s/../x`, `/games`, `/join/abc123` unchanged, a 31-character and a 33-character token) lands on `/` or is dropped,
  and no test that asserts an off-site rejection changes behavior.

Review checks:

- `mise run phone-review --scenario share-signed-out --viewport compact|reference|large` and
  `mise run phone-audit --scenarios share-signed-out` stay green: no horizontal overflow at 360, no new `squeezed`,
  `clipped`, or `low-contrast` finding from the band, and no new entry needed in `scripts/phone-allow.json`.
- Screenshot review of the signed-out band at 360 × 800, 412 × 915, and 448 × 997: the line wraps to at most two lines,
  the link stays a 44px-tall tap target, and the slip's first card still starts near the top.
- Optional signed-in review: `mise run phone-review --route /s/{token} --persona ada --group sunday-sandbox` for the
  member band. No new scenario is added to `internal/sandbox/review.go`, so the catalog's 27 scenarios and the
  `docs/concepts/phone-ui.md` count stay true.

## Risks

- **An off-site or forged return target.** `safeReturn` is the app's only post-sign-in redirect allowlist, so a wrong
  accept is an open redirect on the front door. Mitigation: one exact shape (`/s/` plus 32 lowercase hex), a
  table-driven test of rejected shapes, and `destination` still falling back to `/`.
- **A leak through the band.** The page is the app's only capability URL that renders without auth. Mitigation: the band
  carries no viewer name, avatar, group name, bankroll, or search, `Page` stays as the handler builds it, and
  `assertPublicShareIsolation` plus a new assertion on group id and group name cover it.
- **Signer and return-cookie drift.** `pc_oauth` lives 10 minutes; a person who opens the link, leaves, and signs in
  later loses the return path and lands on `/`. That is a lost convenience, not a break.
- **A stale `from` in a bookmarked `/login?from=…`.** A stale or deleted token answers 404 from the share handler after
  sign-in, the same as opening the old link directly.
- **The band pushing the slip down.** A three-line band at 360 could push the slip's first card off the top of the
  screen. Mitigation: one short line at `text-xs`, screenshot review at all three widths, and the audit's layout rules.
- **Doc budgets.** `docs/reference/routes.md` sits at its 960-line budget and `docs/concepts/slips.md` at its own, so
  every doc edit is an in-place rewrite of an existing row or sentence; `good-vibes docs lint` must stay at 0 errors.
- **Overlap with in-flight changes.** `one-accent-per-screen` sweeps `web/templates/login.html` for accent-filled
  actions. Land this change first or rebase, and keep the band's link a quiet text link so the two do not fight.

## TODO

### Phase 1: Show the band with viewer-state copy

Complexity: medium (a new request-scoped seam on a handler that deliberately nulls its auth dependencies, plus a
membership rule that must fail closed and must not disturb the page's isolation).

Risk: medium (a mistake could put viewer or group data on the app's only public page; the share tests and the isolation
assertions catch the named leaks, but only for the states they exercise).

- [ ] Add `ViewerID func(*http.Request) (int64, bool)` to `web.Dependencies`, wire `cookies.SessionID` in
      `cmd/server/main.go`, and have `NewShareHandler` keep it while it still nulls the context-based seams; add
      `FrontDoorView` to `SlipPage` and derive signed-out, member, or outsider in `internal/web/share.go` from
      `Store.UserByID` (active row required) and `Store.IsMember`, falling back to signed-out or outsider on any error
      and logging it.
- [ ] Render the band in `web/templates/share.html` above `slip-share-view` with `data-share-front-door`, page ink
      tokens, one plain line, and an optional quiet link; add tests to `internal/web/share_test.go` for the three viewer
      states, the inactive-user fallback, and a stronger isolation assertion that no group id, group name, or viewer
      name appears; update the `GET /s/{token}` row in `docs/reference/routes.md` in place (no new row, the file is at
      its line budget) to name the band and its three states.

### Phase 2: Return to the shared slip after sign-in

Complexity: high (the sign-in return allowlist is a security boundary, and the accepted shape has to stay exact while
both the Google round trip and the dev form carry it).

Risk: high (a wrong accept in `safeReturn` is an open redirect on the sign-in path, and the tests only cover the shapes
the table names).

- [ ] Teach `internal/auth` one more return shape: a `from` query value on `GET /login` and `GET /auth/google/start` and
      a hidden `from` field on `GET` and `POST /dev/login`, accepted only when it is `/s/` plus exactly 32 lowercase hex
      characters, preferred over the cookie's return path and dropped (landing on `/`) for every other value including
      off-site URLs, `//host`, a backslash, a control character, a query string, and a wrong-length token; append
      `?from=` to the Google and dev links in `web/templates/login.html` and add the hidden field to
      `web/templates/dev-login.html` only when `from` is present, so the existing `href` assertions still hold.
- [ ] Point the band's signed-out link at `/login?from=/s/{token}` (URL-escaped) and add an end-to-end test that walks
      the share page, the login page, and the dev form back to the same shared slip, plus the Google round trip through
      a fake provider; keep a signed-in outsider's `/slips/{id}` at 404.
- [ ] Update `docs/concepts/access.md` in place where it says only a `/join/` path is accepted as a return target, and
      the `/login`, `/auth/google/start`, and `/dev/login` rows in `docs/reference/routes.md` in place, so both stay
      inside their line budgets and `good-vibes docs lint` stays at 0 errors.
