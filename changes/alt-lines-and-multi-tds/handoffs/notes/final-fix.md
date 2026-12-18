## Commit

refactor(slips): Centralize multi-TD alt rule and tidy alt UI seams

One db helper now marks 2+/3+ TD legs as alt on every write path, so sync and export can't treat them as primary. The alt drawer views share label and ID helpers, the picked-alt bar reads from the board, and the routes and slips docs match the new behaviour.
