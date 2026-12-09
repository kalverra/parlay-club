## Commit

fix(eval): fix mobile P/L color and sandbox cache

Phone-width Price tag and Parlay grade rows emitted `text-ink-muted` alongside `text-danger-ink`, causing negative Units P/L to render in muted gray instead of danger red. Sandbox bootstrap and reset also ran `RunOnce` before seeding historical `FINAL` games, leaving `eval_snapshots` empty until a later background kick; refreshing `evalCache` after `SeedHistory` ensures `/docs/market-eval` renders the seeded history immediately, and the analyzer and sandbox reference docs now match the implemented behavior.
