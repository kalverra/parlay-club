## Commit

fix(refresh): preserve nflverse flag on prefill fallback and align docs

Keep RunKick from running eval snapshot rebuilds on the same pass after a failed game-day pre-fill already synced nflverse, preserving memory-peak isolation. Also align living docs for eval snapshot caching, schema migration 0044, and pick-detail highlight visibility with the implemented behavior.
