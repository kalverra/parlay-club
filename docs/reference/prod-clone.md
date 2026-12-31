---
id: prod-clone
title: Prod clone
type: reference
summary: How a verified production backup becomes frozen before, during, and after stage databases for one week, what stays real, what is derived, and how to serve a stage offline.
tags: [clone, sandbox, prod, backup, offline, replay, staging, clock]
---

# Prod clone

The prod clone is a second offline sandbox. Where the [Sunday sandbox](sandbox-replay.md) replays one hand-kept week of
saved provider responses, the clone starts from a real production backup and rewinds it. It answers "what did the app
look like before, during, and after a game?" with production's own people, groups, slips, picks, prices, and live
chances.

## Build the stages

```sh
mise run clone                       # newest nightly backup, week 2026216
./scripts/prod-clone.sh 2026-12-29   # a dated backup
```

The script downloads `gs://$LITESTREAM_BUCKET/backups/parlay-YYYY-MM-DD.db` into `data/prod-clone/`, runs a full
`PRAGMA integrity_check`, and refuses to continue unless it prints `ok`. It never writes to production and never calls a
provider. Then `cmd/prodclone` writes one database per stage:

```text
data/prod-clone/week-2026216/before.db
data/prod-clone/week-2026216/during.db
data/prod-clone/week-2026216/after.db
```

`data/` is gitignored, so none of it is committed.

`cmd/prodclone` flags:

| Flag      | Meaning                                                                     |
| --------- | --------------------------------------------------------------------------- |
| `-src`    | Path to the verified backup. Required.                                        |
| `-out`    | Directory that receives the three stage files. Required.                      |
| `-week`   | Week ID to rewind, such as `2026216`. Required.                               |
| `-before` | Stage clock for the before view. Derived from the week's kickoffs when empty. |
| `-during` | Stage clock for the during view. Derived when empty.                          |
| `-after`  | Stage clock for the after view. Derived when empty.                           |

The derived clocks come from the week's kickoffs. The main slate is the kickoff time the most games share, which is the
Sunday afternoon window. `before` is one hour before it, `during` is two and a half hours after it, and `after` is
twelve hours after the week's last kickoff.

## Serve a stage

```sh
mise run clone-serve STAGE=during WEEK=2026216
# or by hand:
PROD_CLONE_DB=data/prod-clone/week-2026216/during.db ./scripts/dev.sh
```

A clone run has no refresher at all: no ingest clients, no page-load kick, no push, and no GitHub issue creation, so it
cannot spend an API credit or reach a provider. The clock is the stage clock the database carries, so kickoff locks,
pickers, the analyzer, and the export card all agree with the data they show. `PROD_CLONE_NOW` overrides that clock. A
missing clone file fails startup instead of creating an empty one. See [Configuration](config.md).

The run is writable, so you can add picks, lock in, and grade. Re-running `mise run clone` resets every stage.

Sign in with the dev form using the synthetic address the tool prints, such as `clone-1@clone.test`. Each one maps to
the real person whose name it keeps. The header stage drawer also offers Phone view, which opens the current clone
screen inside the same 412 × 915 phone frame as the synthetic sandbox.

## What each stage does

Every stage is a copy of the backup with the migrations at head applied, then:

- **Credentials are scrubbed.** Google subjects, real email addresses, profile pictures, and Web Push endpoints and keys
  go away; a stable `clone-<id>@clone.test` address takes each email's place. Names, slip names, picks, activity,
  wagers, and bug reports stay.
- **A stage clock is recorded** in a clone-only `prod_clone_state` row the server reads at boot.

The `before` and `during` stages then rewind the copy:

- Rows production wrote after the stage clock are dropped: activity, votes, pick'em picks, prices, live snapshots, legs,
  slips, and any lock-in, placed, or ready marks.
- A later week that production had not synced yet is dropped, so the app's home page names the rewound week as the
  current one instead of an empty next week.
- The week's board is rebuilt from the provider responses production archived at or before the stage clock, so prices
  are the real ones at that moment.
- Games return to the state they were in. A settled game keeps production's final row, scores, and box score. A game
  that has not kicked off loses its scores and in-game detail. A game in play gets a live status, clock, and score.
- Legs go back to the result production showed then, and every slip's status and result is recomputed with the app's own
  rule: a lost leg settles a slip at once, and a slip with undecided legs stays open until its first kickoff has passed
  and every member has made their picks.

The `after` stage keeps production's settled state and only scrubs it.

## What is real and what is derived

| Thing                        | Source                                                                                 |
| ---------------------------- | -------------------------------------------------------------------------------------- |
| People, groups, slips, picks | Production rows, with credentials removed.                                              |
| Prices and prop boards       | The provider responses production archived at or before the stage clock.                |
| A live game's clock          | Production's recorded live-chance snapshots, when one was recorded in the last 15 minutes. |
| A live game's score          | The archived ESPN summary's scoring plays, summed up to that game clock.                 |
| A live leg's result          | The leg's recorded live state at or before the stage clock (cashed, busted, pushed).      |
| Final scores and box scores  | Production's final rows, untouched.                                                     |

Two things are derived rather than captured:

- **Clocks from a model.** Production never archived a live scoreboard, and a pick that has already cashed or busted
  stops recording its clock. A game in play with no recent snapshot gets a clock from elapsed time since kickoff: about
  35 real minutes a quarter, 15 for halftime. The build report counts how many games came from each source.
- **Scores at that clock.** A score is the last archived scoring play at or before the game clock, so a game with no
  archived summary shows 0-0 rather than failing.

## Limits

- Nightly backups run at 03:17 ET and the live replica keeps roughly twelve hours, so a past game's mid-game moment
  cannot be restored. It is rebuilt from the archives as above.
- Settled weeks carry no stored prices, so their boards in a rewound stage are empty for weeks other than the target.
- The `after` stage keeps production's later slate, so its home page names the next week as current. Reach the finished
  week through its recap, the Record Book, or a slip page.
- Archives stay in each stage file so the Record Book can replay grades, which makes a stage file about as large as the
  backup.
- Player game logs are whatever the backup holds; nothing about a player's research is fetched.
- The clone keeps real names and slip names by design. Do not share a stage file.

## Tests

`internal/prodclone/prodclone_test.go` covers clock parsing, the elapsed-time clock model, stage-clock derivation, the
slip grading rule, score-at-clock summation from an archived summary, and an end-to-end build of a synthetic backup into
three stages: game states, rewound legs and slips, the dropped later week, the board rebuilt from the responses captured
by the clock, scrubbed credentials, and an untouched source file.
