## Commit

fix(live): reset stream timers before invoking callbacks

`ServeSlipWithOptions` previously reset `liveTick`, `preGameTick`, and `ping` after running their side effects, creating a race where a fast observer (such as `fakeClock.Fire` in `TestStreamLiveTickFiresOnConnectAndIntervalUntilDeadline`) could advance the clock before the timer was re-armed. Resetting each timer before its callback/write ensures the next interval is armed before any caller observes the tick.
