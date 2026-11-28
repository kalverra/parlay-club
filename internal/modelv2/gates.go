package modelv2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

// DefaultGatesPath is the embedded real-line gate manifest paired with the
// default artifact bundle.
const DefaultGatesPath = "artifacts/gates.json"

// GateFile records per-market real-line validation gates bound to a specific
// ArtifactBundle SHA-256 digest. Missing, malformed, or hash-mismatched gate
// files leave every market in explain-only mode.
type GateFile struct {
	ArtifactSHA256 string                `json:"artifact_sha256"`
	GeneratedAt    string                `json:"generated_at"`
	Markets        map[string]MarketGate `json:"markets"`
}

// MarketGate records whether one market (e.g. "REC_YDS" or "nfelo:SPREAD")
// passed the offline real-line alpha gate and may shift leg grades.
type MarketGate struct {
	Passed       bool       `json:"passed"`
	Provenance   Provenance `json:"provenance"`
	LogLossSkill float64    `json:"log_loss_skill"`
	BrierSkill   float64    `json:"brier_skill"`
	FlatROI      float64    `json:"flat_roi"`
}

// Provenance records the archived real-line dataset and calibration window
// backing a gate or artifact validation metric.
type Provenance struct {
	DataSource string   `json:"data_source"`
	Samples    int      `json:"samples"`
	Seasons    []int    `json:"seasons,omitempty"`
	Weeks      []string `json:"weeks,omitempty"`
	Books      []string `json:"books,omitempty"`
	CalWeeks   []string `json:"cal_weeks,omitempty"`
}

// ParseGateFile unmarshals a GateFile JSON payload.
func ParseGateFile(data []byte) (*GateFile, error) {
	if len(data) == 0 {
		return nil, errors.New("empty gate file payload")
	}
	var gf GateFile
	if err := json.Unmarshal(data, &gf); err != nil {
		return nil, fmt.Errorf("decode gate file JSON: %w", err)
	}
	return &gf, nil
}

// LoadEmbeddedGates loads the embedded DefaultGatesPath and returns it only if
// it parses and matches artifactSHA256. Missing, malformed, or mismatched gate
// files return nil (explain-only).
func LoadEmbeddedGates(artifactSHA256 string) *GateFile {
	return LoadGateFileFromFS(embeddedArtifacts, DefaultGatesPath, artifactSHA256)
}

// LoadGateFileFromFS loads name from fsys and returns it only if it parses and
// matches artifactSHA256. Missing, malformed, or mismatched files return nil.
func LoadGateFileFromFS(fsys fs.FS, name, artifactSHA256 string) *GateFile {
	if fsys == nil || name == "" || artifactSHA256 == "" {
		return nil
	}
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil
	}
	gf, err := ParseGateFile(raw)
	if err != nil || !gf.MatchesArtifact(artifactSHA256) {
		return nil
	}
	return gf
}

// MatchesArtifact reports whether gf is non-nil and bound to artifactSHA256.
func (g *GateFile) MatchesArtifact(artifactSHA256 string) bool {
	return g != nil && artifactSHA256 != "" && g.ArtifactSHA256 == artifactSHA256
}

// MarketPassed returns the MarketGate for market and true when g is non-nil and
// the market's Passed flag is true.
func (g *GateFile) MarketPassed(market string) (MarketGate, bool) {
	if g == nil || len(g.Markets) == 0 {
		return MarketGate{}, false
	}
	mg, ok := g.Markets[market]
	if !ok || !mg.Passed {
		return MarketGate{}, false
	}
	return mg, true
}
