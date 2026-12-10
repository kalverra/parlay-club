## Commit

fix(slump): Wire replay bloat and hold signals

The open-slip slump banner previously left bloat and high-hold prop counts at zero, making the vig-drag diagnostic unreachable in production. Exposing those signals from replay, fixing the singular Red conflict copy, and aligning the analyzer docs completes the end-to-end slump heads-up.
