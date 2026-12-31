## Done

- A fresh run no longer wraps a failing `GET /dev/sandbox/info` as "not a sandbox server"; only `--reuse` does, and a fresh run throws the plain status and body error.
- Added `GET /dev/sandbox/info` to the sandbox-only route table in `docs/reference/routes.md`.
- Made the `docs/guides/local-dev.md` examples runnable today with `--route /build` and no research-only clip, and noted that named fixtures arrive with the research showcase and `--fixture` prints `available: none (use --route)` until then.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The local-dev examples should gain the `research-crowded` fixture example once the research showcase ships.

## Commit

fix(phone): correct review errors and docs

A fresh sandbox review misreported a refused info call as the wrong server type, and the route reference and guide examples did not match what ships today. The error wrapping is now scoped to reuse and the docs describe the live behavior.
