## Done

- Production logs now write Cloud Logging's `severity` field beside zerolog's `level`.
- Severity mapping: trace and debug to DEBUG, info to INFO, warn to WARNING, error to ERROR, fatal and panic to CRITICAL.
- Dev console output is unchanged and carries no `severity` field.
- Tests cover every level in production and confirm unchanged dev output.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Existing log queries still read `jsonPayload.level`, and that field stays. Log-based metric filters for app errors can use `severity` after this change deploys.

## Commit

feat(server): add Cloud Logging severity to prod logs

Cloud Logging reads `severity`, not zerolog's `level`, so app errors arrived with no severity. Prod events now carry both, and dev console output is unchanged.
