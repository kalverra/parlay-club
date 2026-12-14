## Commit

docs(config): Add ALLOW_GCS_LEASE and K_REVISION

Final review flagged that the configuration reference omitted the two lease environment variables now read by the server. Documenting them keeps the reference complete for operators overriding the non-prod GCS lease guard or inspecting revision-prefixed holder IDs.
