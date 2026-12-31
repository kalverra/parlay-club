# Contributing

Read [PHILOSOPHY.md](PHILOSOPHY.md) first. It says who the app is for and what every change has to hold up to.

## Set up

Install [mise](https://mise.jdx.dev) and [lefthook](https://lefthook.dev), then run everything from the repo root. mise
installs the pinned Go, Node 24, linters, and CSS tools for you.

```sh
mise trust
mise run setup    # install the git hooks and Node dev dependencies
mise run sandbox  # start the app on a saved NFL Sunday
```

**Start with the sandbox.** It replays saved data, so it needs no API keys and spends no odds credits. To sign in,
choose "Sign in without Google (dev)" and enter any email. The sandbox controls let you jump between game-day stages and
switch between people.

## Everyday commands

| Command | What it does |
| --- | --- |
| `mise run sandbox` | Run offline against a saved Sunday, with hot reload |
| `mise run dev` | Run the normal app, with hot reload |
| `go generate ./...` | Rebuild the CSS and client bundle |
| `go test -short ./...` | Run the fast tests |
| `golangci-lint run ./...` | Lint the Go code |
| `mise run phone-audit` | Audit the phone screens across viewports and themes |
| `mise run phone-review -- ...` | Capture one phone screen's PNG and measurements |
| `mise run tooling-typecheck` | Type-check the TypeScript scripts |
| `mise run tooling-lint` | Lint the TypeScript scripts |
| `mise run tooling-test` | Run the TypeScript unit tests with Node |
| `mise run client-typecheck` | Type-check the browser client TypeScript |
| `mise run client-lint` | Lint the browser client TypeScript |
| `mise run client-test` | Run the browser client unit tests with Node |
| `mise run client-format` | Check the browser client TypeScript formatting |
| `mise run client-build` | Bundle the browser client into `web/static/app.js` |
| `mise run client-behavior` | Run the browser client behavior suite in headless Chrome |
| `mise run bench` | Run the benchmarks |

`mise run tooling-format` and `mise run client-format` check TypeScript formatting, while `mise run tooling-install` and
`mise run client-install` refresh the exact dev dependencies from `package-lock.json`. The
[local development guide](docs/guides/local-dev.md) covers the rest: sandbox controls, Google sign-in, the database, and
profiling.

## Client and gates

The page script is TypeScript under `web/client/`, bundled by esbuild into the committed `web/static/app.js`. Do not
edit `app.js` by hand. Run `mise run client-build` after a client edit, or `go generate ./...` to rebuild the CSS,
icons, and client together. Unit tests run directly under Node 24's type stripping; `mise run client-behavior` and
`mise run phone-audit` drive headless Chrome locally.

Hooks and CI catch drift. On commit, hooks run Prettier, ESLint, and `client-build` on staged client files and re-stage
the results, beside the Go generators and linters. On push, they run `go test -short ./...`, the tooling typecheck and
unit tests, and the client typecheck, lint, and unit tests. CI's `client` job runs typecheck, lint, format check, unit
tests, and the build, and fails if the committed `web/static/app.js` differs from the rebuilt file; its `lint` job
installs Node and runs `npm ci` before `go generate ./...`. `mise run setup` installs the npm dependencies those hooks
and tasks need.

## Before you change something

- **Check it on a phone first.** Build every screen at phone width, then widen it.
- **Protect the odds credits.** The free tiers are small. Go through the cache and respect the credit floors.
- **Keep it to one server.** SQLite and live updates both assume a single running instance.
- **Keep it plain.** The app runs on fixed rules, with no AI calls.

[AGENTS.md](AGENTS.md) has the full rules, for people and coding agents alike.

## How changes work

Big changes go through `good-vibes`: propose, accept, design, implement, close. Each one lives in `changes/` until it
ships, then becomes a decision record in [docs/decisions](docs/decisions/llms.txt). A person accepts every proposal. The
steps are in [AGENTS.md](AGENTS.md#good-vibes).

## Running it for real

| Task | Guide |
| --- | --- |
| First Google Cloud setup | [GCP setup](docs/guides/gcp-setup.md) |
| Deploy, check, and roll back | [Deploy](docs/runbooks/deploy.md) |
| Google sign-in | [Google OAuth setup](docs/runbooks/google-oauth-setup.md) |
| Push notifications | [Push setup](docs/runbooks/push-setup.md) |
| Recover the database | [Database recovery](docs/runbooks/database-recovery.md) |
| Settings | [Configuration](docs/reference/config.md) |
| Where the data comes from | [Data sources](docs/reference/data-sources.md) |
