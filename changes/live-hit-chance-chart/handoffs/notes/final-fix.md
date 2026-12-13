## Commit

fix(snapshots): omit unstarted legs until kickoff

Late-window legs were previously anchored as SCHEDULED at the earliest active leg's timestamp, which compressed their sparklines and overlay curves into a long pre-kickoff flatline. Skipping scheduled legs during live capture and sandbox seeding ensures each leg is anchored at its own kickoff once active, and updates the schema, sandbox, and data-refresh docs to match.
