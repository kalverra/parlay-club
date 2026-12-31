# Task 8 notes

## Done

- Documented the `GET /dev/sandbox/info` review scenario catalog in `docs/reference/sandbox-replay.md`: response fields, `scenarios` and `active` shapes, target resolvers, all 25 declared scenarios, signed-out behavior, and resolution failures.
- Documented `phone-review` state selection in both docs: `--scenario`, `--stage`, `--persona`, and `--group`, how scenario blocks and actions apply, how stage/persona/group switches and `active` validation work, and `--reuse` accepting any stage while refusing non-sandbox or stale servers.
- Linked `docs/guides/local-dev.md` to the catalog reference, recorded that signed-out scenarios open with no cookies, and added the scenario catalog and info-route test coverage to the sandbox reference.
- `good-vibes docs lint` reports 0 errors and `rumdl check` passes on both docs.

## Deviations

None.

## Open issues

- `docs/reference/sandbox-replay.md` and `docs/guides/local-dev.md` do not yet document `--full-page` / `pageHeight` / `fullPage` (Phase 4), the layout rules and allowances (Phase 5), or the catalog-driven audit flags (Phase 6).

## Next-phase notes

- Phase 4 should add `--full-page` and the `pageHeight`/`fullPage` JSON and summary fields to `docs/guides/local-dev.md`.
- Phase 6 should update the enforcement section of `docs/concepts/phone-ui.md` for the scenario-driven audit, layout rules, and allowances as its task already requires.

## Commit

docs: document review scenarios and state flags

The sandbox now publishes a named review scenario catalog and state selection overrides, so the local guide and sandbox reference need to explain how to use them without reading the scripts or guessing paths.
