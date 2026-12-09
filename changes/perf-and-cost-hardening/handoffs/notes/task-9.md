# Task 9

## Done

- Switched the default `REGION` from `us-east4` to `us-east1` in `deploy/setup.sh` (usage help and variable default).
- Updated `docs/guides/gcp-setup.md` and `docs/runbooks/deploy.md` to reference `us-east1` instead of `us-east4`.
- Verified `good-vibes verify actionlint` passes on `.github/` and `docs/guides/gcp-setup.md` / `docs/runbooks/deploy.md` have no `good-vibes docs lint` issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

chore(deploy): default region to us-east1

Move the default GCP deployment region from us-east4 to us-east1 so new setups and runbooks align with the lower-cost single-region deployment target.
