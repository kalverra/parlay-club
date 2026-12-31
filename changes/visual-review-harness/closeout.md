# Close-out

## Overview

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>checking one phone screen"] -->|"click by hand"| FRAME["sandbox phone frame"]
  DEV -->|"new one-off script per review"| ADHOC["own sandbox start, sign-in,<br/>Chrome setup, PNG capture"]
  ADHOC --> WEEK9["week 9 sandbox data:<br/>one bar, dome game, no ranks"]
  WEEK9 --> PNG["PNG, eyeballed alone"]
  FRAME --> PNG
  AUDIT["phone audit<br/>14 fixed routes"] --> OWN["its own private copy of<br/>sandbox + Chrome plumbing"]
  OWN --> GATE["geometry gate"]
```

### After

```mermaid
flowchart LR
  DEV["person or agent"] -->|"one command"| REVIEW["phone-review<br/>screen, viewport, theme,<br/>actions, clip"]
  DEV -->|"click by hand"| FRAME["sandbox phone frame"]
  AUDIT["phone audit<br/>16 routes, same checks"] --> HARNESS["shared phone harness<br/>sandbox, sign-in, Chrome,<br/>measure, act, capture"]
  REVIEW --> HARNESS
  HARNESS --> INFO["GET /dev/sandbox/info<br/>stage, build stamp, fixture names"]
  HARNESS --> SANDBOX["offline sandbox"]
  SANDBOX --> SHOWCASE["seeded research showcase:<br/>five bars, weather, ranks,<br/>weekly lines, wide markets"]
  HARNESS --> OUT["PNG + JSON measurements"]
  OUT --> RESEARCH["research layout checks"]
```

## Consequences

- **Easier:** one command captures one screen at one size and theme and prints its layout numbers, so a phone review no longer starts with a fresh browser script.
- **Easier:** the audit and the review command read every layout number from one module, so a number in a review and a check in the gate cannot disagree.
- **Easier:** the research view's hardest state has a name. `research-crowded` and `research-wide-markets` resolve through `/dev/sandbox/info`, with provenance printed next to them.
- **Easier:** a dropped measurement block or a missing showcase fixture now fails the audit instead of passing quietly through an empty collection.
- **Harder:** the audit depends on the sandbox for its research routes. If `/dev/sandbox/info` stops listing the two fixtures, the audit throws rather than reporting a smaller sweep.
- **Harder:** the shared harness is now a second caller's contract. A change to its viewport list, thresholds, or page expression moves the audit and the review command together.
- **Harder:** a single-screen review reports only the common overflow and scroll fields today; the research measurements the audit checks are not in the review JSON.
- **Revisit:** `--reuse` works only against the Sunday sandbox, not a prod clone. The info route is mounted by the sandbox runtime alone.
- **Revisit:** the player chart's five-bar wrapper carries no `overflow-x-auto` container, so the chart scroll rule is encoded conditionally: overflow must be contained when it exists, rather than always.

## Alternatives considered

- **Improve only the in-app phone frame.** It still needs a person to click, cannot scroll, click, or clip on a script, and cannot feed geometry into an automatic check.
- **Add a browser-automation dependency for screenshots.** The audit already speaks the Chrome DevTools protocol with Node globals only. Extracting that plumbing keeps one code path and adds no dependency.
- **Add the screenshot command without richer sandbox data.** The week 9 research page shows one bar in a dome, so a picture of it cannot catch the five-bar crowding that started this work.
- **Seed the showcase without a harness.** Every review would still repeat server startup, sign-in, navigation, and capture by hand.
- **Add a route and clip flag to the audit, with no shared module.** The audit measures inside one page expression built for its own route flags, so a second caller needs its own viewport, theme, clip, and metrics path, and two copies drift.
- **Capture multi-week provider responses for the showcase.** The sandbox never requests prior-week props and no prior-week prop lines exist to capture. Derived rows cost nothing and say what they are.
- **Add a fifth sandbox stage.** The four stages are treated as a closed list by the stage list, the state store, the plan, and the scoreboard derivation, so a fifth one moves all four.

## Implementation notes

- The design said `--reuse` would work against clone servers. It does not: only the sandbox runtime mounts `GET /dev/sandbox/info`, so a prod-clone server is refused as "not a sandbox server".
- The design's verification step of removing the chart's `overflow-x-auto` container cannot fail on the five-bar fixture, because that wrapper is only applied above five bars. The audit therefore fails on a removed market-strip container or on forced chart overflow, not on the chart wrapper itself.
- The showcase seeds its own four weeks 5–8 games. The existing history helper repeats three matchups, so a player's past bars could never mix indoor and outdoor weather. The asserted `games` count moved from 27 to 31; every other asserted count holds.
- Both fixture athletes get nflverse weeks, not just one, so each named fixture renders its own correlated rows and usage tiles.
- The review JSON carries a top-level `freshness` field (`current`, `stale`, or `unverified`) that the design did not sketch, so the dirty-tree rule is readable by a machine as well as printed. `data` is null for `--route`, because only named fixtures carry provenance.
- `phone-review` asks the harness for no measurement blocks, so its JSON keeps only the common fields and stays stable. The research block is audit-only for now.
- The page expression stays a template string constant inside the harness. Its inner regexes depend on the current double escaping, so it must not be serialized into a function.

## Follow-ups

- Mount `GET /dev/sandbox/info` on the clone runtime, or state in the local-dev guide that `--reuse` accepts the Sunday sandbox only.
- Give `[data-player-chart-scroll]` an `overflow-x-auto` container in the production template, then make the audit's chart scroll-container check unconditional instead of conditional.
- Add a `--block <name>` flag to `phone-review` so a single-screen review returns the same measurement blocks the audit checks, research included.
- Run the phone audit somewhere other than a workstation, so a phone regression cannot land on a commit nobody audited locally; it needs headless Chrome and an offline sandbox build.
