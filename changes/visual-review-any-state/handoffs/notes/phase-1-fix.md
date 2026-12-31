# Phase 1 fix: Address review findings for the TypeScript tooling phase

## Done

- Raised the harness's runtime Node guard to match the Node 24 pin and the converted `.ts` entry points, and updated its
  error message.
- Changed the lefthook Prettier and ESLint jobs to run the installed `node_modules/.bin` binaries through `mise exec`,
  so a missing install fails loudly instead of letting `npx` fetch another version.
- Made `Action` a discriminated union of `wait`, `click`, and `scroll`, added `parseAction` with unit tests, and
  switched `act` on `action.kind` with an exhaustive `never` default.
- Added a `MeasurementBlock` union for `Route.blocks`, `MeasureOptions.blocks`, `blocksFor`, and `measureExpression`,
  and dropped the untyped cast in `validate`.
- Removed the stray shebangs from both test files.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Keep new action kinds in the `Action` union and `parseAction`, and new measurement blocks in `MeasurementBlock`.
- The harness test now covers `parseAction`; extend it alongside any new action or block support.

## Commit

fix(scripts): tighten TypeScript tooling boundaries

The converted phone scripts still accepted loose action and block types, the Node guard allowed Node 22 even though the
scripts require Node 24 to strip types, and the hooks could run unpinned npx tools. Tightening those seams makes the
new toolchain fail loudly instead of silently running the wrong runtime or dependency version.
