## Done

- Updated the Enforcement section of `docs/concepts/phone-ui.md` to describe the 25-scenario catalog from `GET /dev/sandbox/info`, stage/persona/group grouping, state switching, validation, and `--stage`/`--scenarios`/`--all-themes`.
- Documented the `layout` block and the pure `squeezed`, `clipped`, and `low-contrast` rules with their thresholds, exclusions, unmeasured-image handling, and deduped contrast pairs.
- Explained finding context, per-rule counts, `scripts/phone-allow.json` entries with reasons, printed used allowances, stale allowance failures, the 90-entry baseline, and the `phone-review` sibling command including `--full-page`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `docs/concepts/phone-ui.md` now matches the shipped audit, rules module, allowance file, and review command. `good-vibes docs lint` reports no new warnings for the file.

## Commit

docs(phone): describe catalog, layout rules, allowances

The enforcement section still described regex route discovery and only the older geometry checks. It now documents the scenario catalog walk, the pure layout rules and their exclusions, and the named allowance baseline reviewers must maintain.
