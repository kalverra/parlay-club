# Design: Signed-in engagement

## Key decisions

**Approach:** The browser sends active time and named taps. The server adds the person from the session and writes
structured logs. Charts count distinct account numbers when read, so repeats cannot inflate them. Ruled out: a database
table (extra writes), an outside analytics service, and SQL charts over logs (support was not confirmed).

**Touches:** The browser script, templates, a new signed-in endpoint, the page-load tracker, monitoring definitions, the
weekly digest, and the docs hub. The tap latency beacon stays anonymous and unchanged.

**Done when:** One person using a phone and a laptop across several restarts counts as one user, and the dashboard shows
their time by screen and their taps by button.

## Context

- `trackDailyVisitor` in `cmd/server/main.go` keeps a map in memory, so each restart logs everyone again. It wraps only
  the web shell, so pages mounted by the groups package never count.
- `auth.RequireUser` puts `db.User` on the request context. The user has an ID, a full name, and an email.
- `POST /client-timing` is the pattern to copy: a small JSON body, strict decoding, a signed-in check, and an exact CSRF
  exemption, because `sendBeacon` cannot send the HTMX header. Its tests forbid identity in its log line. Keep that.
- Its route list is copied in three places. Do not add a fourth copy.
- `web/static/app.js` already stops live updates on `visibilitychange` and `pagehide`, and after 3 idle minutes.
- The repo has no JavaScript test runner. Go tests read `app.js` as text.
- Log-based metrics start empty. Logs last 30 days.

## Approach

### Before

```mermaid
flowchart LR
  SHELL["Web shell only"] --> MAP["seenDate map"] --> LINE["daily active user"] --> COUNT["Count of lines"]
```

### After

```mermaid
sequenceDiagram
  participant B as Browser
  participant S as Server
  participant L as Cloud Logging
  B->>S: Full-page GET
  S->>L: signed-in page view (user_id, person, screen)
  Note over B: Count time while visible and in use
  Note over B: Count taps on data-track elements
  B->>S: POST /engagement (path, active_ms, taps)
  S->>S: Map path to a screen name, drop the path
  S->>L: screen time (user_id, person, screen, active_s)
  S->>L: button tap (user_id, person, screen, action, count)
```

**Who.** `person` is the first name and last initial, such as `Adam H.`. A one-word name stays as it is, and a blank
name or one that contains `@` becomes `Member 12`. `user_id` is the account number. Charts count by `user_id` and show
`person`. The browser never sends either one.

**Page views.** A stateless middleware replaces `trackDailyVisitor`. It sits just inside `RequireUser`, so every
signed-in page counts, including the groups pages.

**Screens.** One Go table maps route patterns to short names, such as `/slips/{id}/pick` to `Pick board`. The server
resolves the sent path with the router and logs only the name. An unknown path answers 400 and logs nothing.

**Active time.**

```mermaid
stateDiagram-v2
  [*] --> Active: page visible
  Active --> Idle: 3 minutes with no touch, scroll, or key
  Idle --> Active: touch, scroll, or key
  Active --> Hidden: app hidden
  Idle --> Hidden: app hidden
  Hidden --> Active: app shown
  Hidden --> [*]: page closed
```

The clock runs only in Active. The browser sends and resets its totals on idle, hidden, page close, an in-place screen
change, and every 5 active minutes. One beacon may claim at most 10 minutes. Idle time before the 3-minute cutoff
counts, so watching Live without touching it is undercounted after that. The runbook says so.

**Taps.** Templates mark controls with `data-track="lock-slip"`. One click listener counts them. A Go table holds every
allowed name, and the server refuses any other. Names use lowercase words and hyphens and never include page data.

**Payload.** `{v, path, active_ms, taps}`, at most 4 KiB and 40 distinct taps, each counted at most 200 times.

**Metrics.**

| Metric | From | Labels |
| ------ | ---- | ------ |
| `parlay_user_activity` | page view and screen time lines | `user_id`, `person` |
| `parlay_page_views` | page view lines | `user_id`, `person`, `screen` |
| `parlay_screen_seconds` | screen time lines, a distribution of `active_s` | `user_id`, `person`, `screen` |
| `parlay_button_taps` | button tap lines, a distribution of `count` | `user_id`, `person`, `screen`, `action` |

The old `parlay_daily_active_users` and `parlay_full_page_visits` metrics go on the retired list.

**Unique users.** The dashboard query is `count(sum by (user_id) (sum_over_time(parlay_user_activity[1d])) > 0)`, plus
7-day and 30-day versions. Each point covers the trailing window, so the panel title says "last 24 hours". The weekly
digest reads the logs and prints exact counts per Eastern calendar day, week, and month. Both use `sum_over_time`,
because `increase` doubled counts on live data.

**Dashboard section "Who uses what?":** unique users, a table of active minutes by person, active minutes by screen,
page views by screen, top 15 buttons by taps, and the same buttons by number of people.

## Verification

- Run `go test ./...`, the Python digest tests, and the lint checks.
- Page view tests: two fresh servers and two devices give one distinct account. Signed-out, HTMX, and stream requests
  log nothing. A groups page logs one line.
- Endpoint tests: signed out, bad JSON, extra fields, unknown path, unknown tap name, too much time, and too many taps
  all log nothing. A valid body logs the exact expected keys, with no email, last name, or raw path.
- Label tests: two-word, one-word, blank, email-shaped, and non-Latin names.
- Coverage tests: every full-page signed-in route is a named screen or on a short excluded list. Every `<button>` and
  every element that saves data in the templates has a `data-track` name from the Go table.
- Digest tests: a session across Eastern midnight, a clock change day, and one account under two names.
- Browser check at phone width in the sandbox: switch apps, lock the phone, go idle, go back, and change screens in
  place. Compare logged time with a stopwatch, within 5 seconds.
- After deploy and `apply.sh`, compare the last 24 hours on the dashboard with distinct accounts in the raw logs.

## Risks

- **iPhones may drop the last beacon.** Sending on hidden and every 5 minutes caps the loss. Page views still count the
  person.
- **Personal data in logs.** Only the first name, last initial, and account number are written. Logs expire after 30
  days. Metric labels follow Google's own retention.
- **A rename splits a person's label.** Unique counts use the account number, so they stay right.
- **Too many metric series.** Screens and buttons come from fixed tables and the club is small. Revisit past 50 people.
- **Merge conflicts.** `arcade-mode-ticket-stubs` edits the same templates, so this change waits for it.

## TODO

### Phase 1: Count people correctly

Complexity: medium (moves tracking across the sign-in boundary and ties logs, metrics, and the digest together)

Risk: medium (touches the request path of every signed-in page, with good handler tests)

- [x] Replace `trackDailyVisitor` with the stateless signed-in page view log, the `person` label, and the screen name
      table, with the page view, label, and screen coverage tests.
- [ ] Add the activity and page view metrics, swap the visitor panel for unique users, retire the two old metrics, and
      print exact daily, weekly, and monthly users in the digest, with tests and an updated `docs/runbooks/deploy.md`.

### Phase 2: Screen time and taps

Complexity: medium (browser lifecycle, sign-in, and strict input checks must agree on one payload)

Risk: high (personal data and phone background behavior that automated tests do not exercise)

- [ ] Add `POST /engagement` and the browser's active-time tracking, with endpoint tests, the exact CSRF exemption, and
      its contract in `docs/reference/routes.md`.
- [ ] Mark every button and saving control with a `data-track` name, count taps, and enforce coverage with a template
      test.
- [ ] Add a docs hub question, "What does the app record about me?", that lists what is logged, who sees it, and for how
      long, and update `docs/concepts/access.md` to match.

### Phase 3: Show engagement

Complexity: low (follows the metric and panel patterns already in place)

Risk: medium (only the live project proves the queries)

- [ ] Add the screen time and tap metrics and the "Who uses what?" dashboard section, with definition tests and a
      runbook note on how to read the numbers.
