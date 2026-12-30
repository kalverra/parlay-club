---
id: config
title: Configuration
type: reference
summary: Environment variables the server reads, including dev defaults, odds and Web Push keys, pre-fill and reminder tokens, Cloud Tasks queues, the sandbox and clone switches, the local eval report file, and the values it rejects in prod.
tags: [config, environment, startup, google, oauth, odds, parlay-api, the-odds-api, prefill, reminders, cloud-tasks, sandbox, offline, holiday, theme, preview, eval, report, github, bug-reports, vapid, push, web-push]
---

# Configuration

## Summary

All configuration comes from environment variables. `internal/config` parses them once at startup, and `cmd/server`
exits with status 1 when any value is invalid.

## Variables

| Variable               | Dev default              | Notes                                                                         |
| ---------------------- | ------------------------ | ----------------------------------------------------------------------------- |
| `APP_ENV`              | `dev`                    | `dev` or `prod`. Any other value is an error.                                 |
| `PORT`                 | `8080`                   | Must be 1–65535. Cloud Run sets it.                                           |
| `DB_PATH`              | `parlay.db` in `data`    | The directory is created if missing and is gitignored. Relative paths resolve from the working directory. |
| `SESSION_KEY`          | fixed dev string         | Required in prod, at least 32 bytes. Signs both cookies.                       |
| `GOOGLE_CLIENT_ID`     | empty                    | The OAuth Web client ID. Empty in dev means the dev sign-in form. Required in prod. |
| `GOOGLE_CLIENT_SECRET` | empty                    | The OAuth Web client secret. Required in prod.                                |
| `BASE_URL`             | `http://localhost:{PORT}` | Absolute public base URL without a trailing slash. Must be an `http` or `https` URL with a host. The redirect URI is `BASE_URL + /auth/google/callback`. Required in prod. |
| `ODDS_API_KEY`         | empty                    | Parlay API key. Empty disables odds calls.                                    |
| `THE_ODDS_API_KEY`     | empty                    | The Odds API key for enrichment and fallback lines. Empty disables that provider. |
| `GITHUB_TOKEN`         | empty                    | GitHub token for issues from reports sent to `POST /bug-reports` (no current screen calls it). Optional; empty saves reports to SQLite only. |
| `GITHUB_REPO`          | `kalverra/parlay-club`   | Target `owner/repo` for issues from `POST /bug-reports`. Defaults to `kalverra/parlay-club` in dev and prod. |
| `PREFILL_TOKEN`        | empty                    | Bearer token for `POST /internal/prefill`. Optional in dev and prod; empty disables the endpoint (`404`). |
| `REMINDER_TOKEN`       | empty                    | Bearer token for `POST /internal/reminders` and `POST /internal/results`. A secret: the deploy workflow mounts it from Secret Manager. Optional in dev and prod; empty disables both endpoints (`404`) and scheduling. |
| `REMINDER_QUEUE`       | empty                    | Full Cloud Tasks queue path, `projects/{project}/locations/{region}/queues/{queue}`. Prod needs it with `REMINDER_TOKEN` to schedule reminders and results checks. Optional in dev. |
| `REFRESH_TOKEN`        | empty                    | Bearer token for `POST /internal/refresh`. A secret: the deploy workflow mounts it from Secret Manager. Optional in dev and prod; empty disables the endpoint (`404`) and keeps refreshes in-process. |
| `REFRESH_QUEUE`        | `REMINDER_QUEUE`         | Full Cloud Tasks queue path for on-demand background refreshes. Falls back to `REMINDER_QUEUE` when unset or blank. Optional in dev and prod. |
| `VAPID_PUBLIC_KEY`     | empty                    | Web Push public key, base64url. Push is on only when both VAPID keys are set. Generate a pair with `go run ./cmd/vapidkeys`. Optional in dev and prod. |
| `VAPID_PRIVATE_KEY`    | empty                    | The matching private key. A secret: the deploy workflow mounts it from Secret Manager. Optional in dev and prod. |
| `LOG_LEVEL`            | `debug`                  | A zerolog level: `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`, `disabled`. `prod` defaults to `info`. |
| `SUNDAY_SANDBOX`       | empty                    | `1` runs the offline Sunday sandbox. It fixes the database to `sunday-sandbox.db` in `data` and ignores `DB_PATH`. Rejected in prod. |
| `PROD_CLONE_DB`        | empty                    | Path to one prod clone stage database. Setting it serves that database offline with a frozen clock and no ingest clients. It cannot be combined with `SUNDAY_SANDBOX`. Rejected in prod. See [Prod clone](prod-clone.md). |
| `PROD_CLONE_NOW`       | empty                    | Overrides the stage clock the clone database carries. An RFC 3339 time. Optional in a clone run. |
| `HOLIDAY_PREVIEW`      | empty                    | `thanksgiving` or `christmas` forces that holiday theme on whatever the date. Works in dev and the sandbox. Rejected in prod. |
| `EVAL_REPORT_FILE`     | empty                    | Optional path to a `SnapshotPayload` JSON file written by `cmd/eval --format snapshot`. Dev and clone runs serve it for `/docs/market-eval`; rejected in prod. Sandbox ignores it and computes in memory. |
| `LITESTREAM_BUCKET`    | unset                    | The entrypoint restores and replicates `gs://$LITESTREAM_BUCKET/parlay.db`. The app also reads it to locate `eval/market-eval-<SnapshotVersion>/` for precomputed eval reports. |
| `LITESTREAM_REPLICA_URL` | unset                  | Overrides the entrypoint's default replica URL. The app also derives the eval report bucket from it (falling back to `LITESTREAM_BUCKET`). Point it at a fresh prefix after a recovery; see [Database recovery](../runbooks/database-recovery.md). |
| `ALLOW_GCS_LEASE`      | unset                    | Set to `1` to allow `gs://` writer lease acquisition when `APP_ENV` is not `prod`; otherwise `cmd/server` refuses `gs://` leases outside `prod`. Use only for intentional manual recovery. |
| `K_REVISION`           | unset                    | Set by Cloud Run to the active revision name. `cmd/server` uses it as the prefix for GCS writer lease holder IDs, falling back to the hostname when unset. |

Dev falls back to `http://localhost:{PORT}` for `BASE_URL` and a fixed `SESSION_KEY`. It never invents Google values. In
prod, a missing `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `BASE_URL`, or `SESSION_KEY` fails startup instead of
falling back.

`SUNDAY_SANDBOX=1` is a development switch, not a deployment mode. It always uses `sunday-sandbox.db` in `data`, skips
history import and Google provider construction, and forces the dev sign-in form. Every ingest client reads the saved
week 9 responses in `internal/sandbox` through a fail-closed replay transport, so `ODDS_API_KEY` and `THE_ODDS_API_KEY`
are unused and no credits are spent. `mise run sandbox` sets the variable for the normal hot-reload loop; see
[Local development](../guides/local-dev.md).

`PROD_CLONE_DB` is a development switch too. It names a database one of `mise run clone`'s stages wrote, and the server
then runs with no refresher at all: no ingest clients, no page-load kick, no push, and no GitHub issue creation. The
clock is the stage clock the database carries, so kickoff locks and pickers agree with the data. `PROD_CLONE_NOW`
overrides that clock. A missing clone file fails startup instead of creating an empty one. See
[Prod clone](prod-clone.md).

`HOLIDAY_PREVIEW` is trimmed of surrounding whitespace and is a development switch for checking a holiday theme out of
season. `thanksgiving` or `christmas` forces that holiday on every page whatever the date, keyed with the current
Eastern year like the real window. It works in dev and with `SUNDAY_SANDBOX=1`. Production rejects any value so an
out-of-season theme cannot reach users; the normal holiday windows still apply there. See [Routes](routes.md#themes) for
the dates.

`EVAL_REPORT_FILE` is trimmed of surrounding whitespace and lets a dev or prod clone server serve `/docs/market-eval`
from a local snapshot file produced by `go run ./cmd/eval --format snapshot --out data/market-eval.json`. Production
rejects any value and reads versioned report objects from the GCS bucket derived from `LITESTREAM_REPLICA_URL` (then
`LITESTREAM_BUCKET`). Sandbox mode ignores the file and computes its report in memory from the seeded history. See
[Docs hub](../concepts/docs-hub.md).

`BASE_URL` is trimmed of trailing slashes and must be an `http` or `https` URL with a host, in both dev and prod. A bare
hostname, a missing host, or another scheme such as `ftp://` fails startup. `http` stays allowed so local dev and
loopback smoke tests work without TLS. It must match the scheme, host, and port registered on the Google client, or
sign-in stops at `redirect_uri_mismatch`. The app builds the redirect URI by appending `/auth/google/callback`.

`ODDS_API_KEY` is the Parlay API key and `THE_ODDS_API_KEY` is the key for The Odds API. Both are optional; an empty key
disables that provider. Parlay API is the primary game-line feed. The Odds API enriches its rows with missing deep links
(including preferred US `42.*` FanDuel links) and missing quotes, and serves the whole week when Parlay API is
unconfigured, fails, or falls below its credit floor. `internal/ingest/odds` defaults the primary base URL to
`https://parlay-api.com/v1/sports/americanfootball_nfl` and the fallback base URL to
`https://api.the-odds-api.com/v4/sports/americanfootball_nfl`; tests point `NewClient` at a fake server instead.

`GITHUB_TOKEN` and `GITHUB_REPO` configure GitHub issue creation for reports sent to `POST /bug-reports`, which no
screen calls now. Both are trimmed of surrounding whitespace and are optional in both dev and prod. When `GITHUB_TOKEN`
is empty, reports still save to SQLite without creating a GitHub issue. `GITHUB_REPO` defaults to
`kalverra/parlay-club`.

`PREFILL_TOKEN` is trimmed of surrounding whitespace and is optional in both dev and prod. When empty,
`POST /internal/prefill` returns `404` fail-closed. When set, callers must send `Authorization: Bearer <PREFILL_TOKEN>`,
verified with constant-time comparison (`subtle.ConstantTimeCompare`).

`REMINDER_TOKEN` and `REMINDER_QUEUE` drive kickoff reminders and timed results checks, both trimmed of surrounding
whitespace. `REMINDER_TOKEN` is the bearer value the queue sends to `POST /internal/reminders` and
`POST /internal/results`; when it is empty both endpoints answer `404` and nothing is scheduled. Production also needs
`REMINDER_QUEUE`, the full queue path, so the app can enqueue up to four staged Cloud Tasks checkpoint tasks per open
slip plus one first results check per distinct kickoff of an open or locked slip's eligible games and its retries. With
both set, a bad queue path or `BASE_URL` logs one error at boot and leaves reminders off; the server still starts. A dev
server schedules with in-process timers from `REMINDER_TOKEN` alone. Reminders and results checks also stay off while
push is off, because there is no sender. [Push setup](../runbooks/push-setup.md) creates the queue, stores the token as
a secret, and sets the `REMINDER_QUEUE` repository variable.

`REFRESH_TOKEN` and `REFRESH_QUEUE` (both trimmed of surrounding whitespace) enable on-demand Cloud Tasks background
refreshes in production so syncs run at unthrottled CPU inside `POST /internal/refresh` rather than after a page
response closes. When `REFRESH_TOKEN` is empty, `POST /internal/refresh` returns `404` and page loads fall back to
in-process `Kick()`. When `REFRESH_QUEUE` is unset or blank, it falls back to `REMINDER_QUEUE`. Dev and sandbox modes
always use in-process `Kick()`.

`VAPID_PUBLIC_KEY` and `VAPID_PRIVATE_KEY` are the Web Push key pair, trimmed of surrounding whitespace. Push is on only
when both are set. With either missing, `/me` hides the notifications card and the three push routes answer `404`; a
half pair is accepted rather than rejected because push is optional. The pair is not validated at startup, so a
malformed key fails when a browser subscribes or a send runs, not when the server boots. `go run ./cmd/vapidkeys` prints
a fresh pair, and [Push setup](../runbooks/push-setup.md) covers storing the keys in Secret Manager and enabling the
service. The deploy workflow mounts `VAPID_PUBLIC_KEY` and `VAPID_PRIVATE_KEY` from `vapid-public-key` and
`vapid-private-key` when both have an `ENABLED` version. Push uses `BASE_URL` as the VAPID subject, so prod needs its
public `https` URL. Local dev works without TLS because browsers treat `localhost` as a secure context.

Sign-up is open, so there is no email list to configure. Group membership is what decides who sees which slips; see
[Groups](../concepts/groups.md).

## Rejected values

The server prints every problem it finds, one per line, and exits 1. It does not start with a partial config.

| Condition                                | Message                                                       |
| ---------------------------------------- | ------------------------------------------------------------- |
| `APP_ENV` is not `dev` or `prod`         | `APP_ENV must be "dev" or "prod", got "..."`                    |
| `PORT` is not a number from 1 to 65535    | `PORT must be a number from 1 to 65535, got "..."`             |
| `SESSION_KEY` is under 32 bytes in prod  | `SESSION_KEY must be at least 32 bytes in prod`                |
| `GOOGLE_CLIENT_ID` is empty in prod      | `GOOGLE_CLIENT_ID is required in prod`                         |
| `GOOGLE_CLIENT_SECRET` is empty in prod  | `GOOGLE_CLIENT_SECRET is required in prod`                     |
| `BASE_URL` is empty in prod              | `BASE_URL is required in prod`                                 |
| `BASE_URL` has no `http`/`https` scheme or host | `BASE_URL must be an http or https URL with a host, got "..."` |
| `SUNDAY_SANDBOX` is true in prod         | `SUNDAY_SANDBOX is not allowed in prod`                        |
| `PROD_CLONE_DB` is set in prod           | `PROD_CLONE_DB is not allowed in prod`                         |
| `PROD_CLONE_DB` is set with `SUNDAY_SANDBOX` | `PROD_CLONE_DB cannot be combined with SUNDAY_SANDBOX`     |
| `PROD_CLONE_NOW` is not an RFC 3339 time | `PROD_CLONE_NOW must be an RFC 3339 time, got "..."`           |
| `SUNDAY_SANDBOX` is not a boolean        | `SUNDAY_SANDBOX must be a boolean, got "..."`                  |
| `HOLIDAY_PREVIEW` is set in prod         | `HOLIDAY_PREVIEW is not allowed in prod`                       |
| `HOLIDAY_PREVIEW` is not a known holiday | `HOLIDAY_PREVIEW must be "thanksgiving" or "christmas", got "..."` |
| `EVAL_REPORT_FILE` is set in prod        | `EVAL_REPORT_FILE is not allowed in prod`                      |
| `LOG_LEVEL` is not a known level         | `LOG_LEVEL is not a known level, got "..."`                    |

Dev accepts a short `SESSION_KEY` and no Google values, so a fresh checkout starts without secrets.
