package modelv2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

// DefaultGatesPath is the embedded real-line gate manifest paired with the
// default artifact bundle.
const DefaultGatesPath = "artifacts/gates.json"

// MinGateSamples is the minimum real-line sample count required for a market
// gate to pass.
const MinGateSamples = 250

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

// ValidateGateProvenance verifies that gf matches artifactSHA256 and that every
// passed market satisfies the real-line provenance rules: archive data source,
// at least MinGateSamples (250) samples, positive log-loss skill and flat ROI,
// and evaluation weeks strictly after CalWeeks.
func ValidateGateProvenance(gf *GateFile, artifactSHA256 string) error {
	if gf == nil {
		return errors.New("gate file is nil")
	}
	if !gf.MatchesArtifact(artifactSHA256) {
		return fmt.Errorf("gate file artifact_sha256 %q does not match bundle %q", gf.ArtifactSHA256, artifactSHA256)
	}
	markets := make([]string, 0, len(gf.Markets))
	for m := range gf.Markets {
		markets = append(markets, m)
	}
	sort.Strings(markets)
	for _, market := range markets {
		if err := ValidateMarketGateProvenance(market, gf.Markets[market]); err != nil {
			return err
		}
	}
	return nil
}

// ValidateMarketGateProvenance checks the provenance rules for one MarketGate.
// Markets with Passed == false are always valid.
func ValidateMarketGateProvenance(market string, mg MarketGate) error {
	if !mg.Passed {
		return nil
	}
	if mg.Provenance.DataSource != "archive" {
		return fmt.Errorf("passed gate %s must use archive data_source, got %q", market, mg.Provenance.DataSource)
	}
	if mg.Provenance.Samples < MinGateSamples {
		return fmt.Errorf(
			"passed gate %s requires at least %d samples, got %d",
			market,
			MinGateSamples,
			mg.Provenance.Samples,
		)
	}
	if mg.LogLossSkill <= 0 {
		return fmt.Errorf("passed gate %s requires positive log_loss_skill, got %v", market, mg.LogLossSkill)
	}
	if mg.FlatROI <= 0 {
		return fmt.Errorf("passed gate %s requires positive flat_roi, got %v", market, mg.FlatROI)
	}
	if len(mg.Provenance.Weeks) == 0 {
		return fmt.Errorf("passed gate %s requires non-empty evaluation weeks", market)
	}
	return validateWeeksAfterCalWeeks(market, mg.Provenance.Weeks, mg.Provenance.CalWeeks)
}

// MarketCalWeeks returns the calibration weeks recorded for market on b,
// falling back to b.CalWeeks when the market has no per-market cal_weeks.
func (b *ArtifactBundle) MarketCalWeeks(market string) []string {
	if b == nil {
		return nil
	}
	if pm, ok := b.PropModels[market]; ok && pm.Provenance != nil && len(pm.Provenance.CalWeeks) > 0 {
		out := make([]string, len(pm.Provenance.CalWeeks))
		copy(out, pm.Provenance.CalWeeks)
		return out
	}
	if len(b.CalWeeks) == 0 {
		return nil
	}
	out := make([]string, len(b.CalWeeks))
	copy(out, b.CalWeeks)
	return out
}

// AllCalWeeks returns the sorted, deduplicated union of bundle-level CalWeeks
// and every prop model's Provenance.CalWeeks.
func (b *ArtifactBundle) AllCalWeeks() []string {
	if b == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(weeks []string) {
		for _, w := range weeks {
			w = strings.TrimSpace(w)
			if w != "" && !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	add(b.CalWeeks)
	for _, pm := range b.PropModels {
		if pm.Provenance != nil {
			add(pm.Provenance.CalWeeks)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		wi, erri := parseGateWeek(out[i])
		wj, errj := parseGateWeek(out[j])
		if erri == nil && errj == nil {
			return wj.after(wi)
		}
		return out[i] < out[j]
	})
	return out
}

// FormatGateWeek formats a season, week type, and week number into the
// canonical SEASON-PHASE-WEEK key used by gate provenance (e.g. "2026-REG-10").
func FormatGateWeek(season int, weekType string, weekNum int) string {
	phase := strings.ToUpper(strings.TrimSpace(weekType))
	if phase == "" {
		phase = "REG"
	}
	return fmt.Sprintf("%d-%s-%d", season, phase, weekNum)
}

// ValidateEvalWeeksAfterCalWeeks verifies that evalWeeks is non-empty and that
// every week in evalWeeks is strictly after the latest week in calWeeks.
func ValidateEvalWeeksAfterCalWeeks(market string, evalWeeks, calWeeks []string) error {
	if len(evalWeeks) == 0 {
		return errors.New("evaluation week range is empty")
	}
	return validateWeeksAfterCalWeeks(market, evalWeeks, calWeeks)
}

func validateWeeksAfterCalWeeks(market string, weeks, calWeeks []string) error {
	parsedEval := make([]gateWeek, 0, len(weeks))
	for _, raw := range weeks {
		w, err := parseGateWeek(raw)
		if err != nil {
			return fmt.Errorf("passed gate %s invalid eval week %q: %w", market, raw, err)
		}
		parsedEval = append(parsedEval, w)
	}
	if len(calWeeks) == 0 {
		return nil
	}
	var maxCal gateWeek
	for i, raw := range calWeeks {
		cw, err := parseGateWeek(raw)
		if err != nil {
			return fmt.Errorf("passed gate %s invalid cal_week %q: %w", market, raw, err)
		}
		if i == 0 || cw.after(maxCal) {
			maxCal = cw
		}
	}
	for _, ew := range parsedEval {
		if !ew.after(maxCal) {
			return fmt.Errorf(
				"passed gate %s eval week %s must be strictly after cal_weeks (max %s)",
				market,
				ew.raw,
				maxCal.raw,
			)
		}
	}
	return nil
}

type gateWeek struct {
	raw    string
	season int
	phase  int
	week   int
}

func (w gateWeek) after(other gateWeek) bool {
	if w.season != other.season {
		return w.season > other.season
	}
	if w.phase != other.phase {
		return w.phase > other.phase
	}
	return w.week > other.week
}

func parseGateWeek(raw string) (gateWeek, error) {
	parts := strings.Split(strings.TrimSpace(raw), "-")
	if len(parts) != 3 {
		return gateWeek{}, fmt.Errorf("expected SEASON-PHASE-WEEK, got %q", raw)
	}
	season, err := strconv.Atoi(parts[0])
	if err != nil || season <= 0 {
		return gateWeek{}, fmt.Errorf("invalid season in %q", raw)
	}
	var phase int
	switch strings.ToUpper(parts[1]) {
	case "PRE":
		phase = 0
	case "REG":
		phase = 1
	case "POST":
		phase = 2
	default:
		return gateWeek{}, fmt.Errorf("invalid season phase in %q", raw)
	}
	week, err := strconv.Atoi(parts[2])
	if err != nil || week <= 0 {
		return gateWeek{}, fmt.Errorf("invalid week number in %q", raw)
	}
	return gateWeek{raw: raw, season: season, phase: phase, week: week}, nil
}
