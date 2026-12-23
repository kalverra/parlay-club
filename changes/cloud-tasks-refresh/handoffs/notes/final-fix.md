## Commit

fix(refresh): Respect cancellation and sync deploy docs

A timed-out or shutdown-cancelled RunKick still triggered the eval snapshot and returned 200 OK instead of the context error, so Cloud Run could run extra work after cancellation. The CI deploy workflow also dropped the REFRESH_QUEUE variable instead of validating and forwarding it, and several docs still listed the old 5000 ms busy_timeout or omitted the optional refresh-token secret.
