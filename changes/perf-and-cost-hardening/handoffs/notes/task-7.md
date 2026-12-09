# Task 7

## Done

- Added `redactURLError` and `redactAPIKey` in `internal/ingest/odds/client.go` and applied `redactURLError` to request-build and `httpClient.Do` errors in `Client.get` so `*url.Error.URL` replaces any `apiKey` query value with `REDACTED` while preserving wrapped sentinel errors.
- Added `TestClientRedactsAPIKeyFromTransportErrors` in `internal/ingest/odds/client_test.go` verifying that a canceled request preserves `context.Canceled` and does not expose `testAPIKey` in `err.Error()` or `url.Error.URL`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(odds): redact apiKey from transport errors

HTTP client transport errors wrap *url.Error with the full request URL, which would otherwise log the Odds API key when a request times out or is canceled. Redacting the apiKey query parameter before returning keeps secrets out of Cloud Logging while preserving the underlying error chain.
