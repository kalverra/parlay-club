# Design: Let reminders own the whole results check

## Key decisions

**Approach:** Move the attempt runner from the server's startup package into `reminders.Service`, and hand it score
syncing as a one-method dependency. Fold the two scheduler interfaces into one. Ruled out: moving the chain into
`refresh`, which would have to learn about queues and task names.

**Touches:** `internal/reminders`, the wiring and endpoint in `cmd/server`, and their tests. Timing, retry count, task
names, the endpoint's replies, reminders, and grading stay the same.

**Done when:** One test in `internal/reminders` follows a kickoff from scheduling through retries to grading, and
another from scheduling to giving up, with no HTTP.

## Context

- `reminders` holds the delays, `ResultsMaxAttempts`, task names, and first enqueue. `cmd/server/results.go` holds the
  loop: check pending, sync, recheck, enqueue next, give up.
- Both schedulers, Cloud Tasks and `LocalTimers`, already implement `Scheduler` and `ResultsScheduler`. The split forces
  a type assertion in `Sync` and two in `configureReminderScheduler`.
- `LocalTimers` gets its results callback later through `SetResultsFire`.
- `refresh` does not import `reminders`, and `refresh.Service.SyncResults` already has the needed shape. `main` builds
  the refresher before the reminder service.
- The endpoint checks in this order: no token is 404, wrong token is 401, sandbox or no runner is 503, bad input is 400.
  `docs/reference/routes.md` and the runbook promise the reply's JSON fields.

## Approach

### Before

```mermaid
flowchart LR
  R["reminders.Service<br/>first enqueue"] --> Q["scheduler"]
  Q --> H["results endpoint"]
  H --> RUN["runner in cmd/server"]
  RUN --> RF["refresh.SyncResults"]
  RUN -->|"next attempt"| Q
```

### After

```mermaid
flowchart LR
  R["reminders.Service<br/>first enqueue, RunResults"] --> Q["scheduler"]
  Q --> H["results endpoint<br/>token and parsing"]
  H --> R
  R --> RF["ResultsSyncer: refresh"]
```

```go
type ResultsSyncer interface {
    SyncResults(ctx context.Context, kickoff time.Time) error
}

func (s *Service) RunResults(ctx context.Context, kickoff time.Time, attempt int) (ResultsReport, error)
func (s *Service) ResultsEnabled() bool // push on, a scheduler, and a syncer
```

- `Deps` gains `Results ResultsSyncer`. `Scheduler` absorbs `EnqueueResults`.
- `validateResultsTask` returns `ErrBadResultsTask`. Both schedulers and `RunResults` use it, and the endpoint maps it
  to 400. That leaves one attempt limit check.
- `NewLocalTimers` takes the service's two fire methods together, so `SetResultsFire` goes away.
- `ResultsReport` keeps the same JSON names.

```mermaid
stateDiagram-v2
  [*] --> Scheduled: Sync enqueues attempt 1
  Scheduled --> Done: nothing pending, no ESPN call
  Scheduled --> Synced: legs pending, SyncResults ran or failed
  Synced --> Done: nothing pending
  Synced --> Scheduled: still pending, attempt + 1
  Synced --> GaveUp: attempt 8
  Done --> [*]
  GaveUp --> [*]
```

A failed sync still rechecks and retries. A database or enqueue error returns an error, so the queue tries again. An
already-exists reply counts as success.

`cmd/server` keeps the 75-second limit, because it matches the request. The server passes the scheduler and syncer when
it builds the service, and the endpoint checks `ResultsEnabled`.

## Verification

- With a fake scheduler and syncer: schedule, two live attempts, then graded; and schedule through attempt 8, giving up
  with one warning.
- Move the existing attempt tests over without their HTTP setup: skip when nothing is pending, retry after a sync
  failure, a sync that uses its whole time limit, and each enqueue result.
- The endpoint tests keep their status codes and exact JSON.
- The wiring test gains production cases: a valid queue gives a durable scheduler with results on; a bad queue path
  gives neither and still boots.
- In a dev server with push on, one local results timer fires. Run the usual tests and lint.

## Risks

- **Silent stop.** Bad wiring would leave slips ungraded until someone opens the app. The production wiring test covers
  it. After the deploy, check for `results: scheduled` and one 200 from `/internal/results` on the next game day.
- **Tasks already queued** during the deploy still call the same URL with the same parameters, so they keep working.

## TODO

### Phase 1: Move the chain

Complexity: medium (retries, deduplication, and two schedulers share one contract)

Risk: medium (Cloud Tasks is faked in tests, and a mistake delays grading without losing data)

- [x] Merge the scheduler interfaces and add `RunResults` with the attempt tests and the two whole-chain tests. Point
      the endpoint and local timers at it, delete the runner in `cmd/server`, and update the results check flow in
      `ARCHITECTURE.md` and `docs/concepts/notifications.md`.
- [x] Reduce `configureReminderScheduler` to choosing a scheduler, and add the production wiring cases.

## Reviews

- [x] Final review: claude@claude-sonnet-5-6
