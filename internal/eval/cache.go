package eval

import "time"

const (
	// SnapshotVersion bumps whenever analyzer/eval semantics or the Report
	// JSON schema change, invalidating older persisted objects.
	SnapshotVersion = "v3"
)

// Snapshot holds one cached market-wide evaluation report and its provenance.
type Snapshot struct {
	Report     Report
	Version    string
	ComputedAt time.Time
}
