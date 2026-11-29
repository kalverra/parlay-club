package modelv2_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/modelv2"
)

func TestLoadEmbeddedGates_DefaultHasNoPassedGates(t *testing.T) {
	t.Parallel()

	bundle, err := modelv2.LoadEmbedded()
	require.NoError(t, err)
	require.NotEmpty(t, bundle.SHA256)
	require.NotNil(t, bundle.Gates)
	assert.True(t, bundle.Gates.MatchesArtifact(bundle.SHA256))

	for _, market := range bundle.SortedPropMarkets() {
		_, passed := bundle.Gates.MarketPassed(market)
		assert.False(t, passed, "default embedded gates must ship with no passed prop gates (%s)", market)
	}
	for _, nfeloMarket := range []string{"nfelo:SPREAD", "nfelo:ML"} {
		_, passed := bundle.Gates.MarketPassed(nfeloMarket)
		assert.False(t, passed, "default embedded gates must ship with no passed nfelo gates (%s)", nfeloMarket)
	}
}

func TestLoadGateFileFromFS_NoGateMatchingAndMismatched(t *testing.T) {
	t.Parallel()

	const wantSHA = "abc123def456"

	t.Run("missing gate file returns nil", func(t *testing.T) {
		t.Parallel()
		got := modelv2.LoadGateFileFromFS(fstest.MapFS{}, modelv2.DefaultGatesPath, wantSHA)
		assert.Nil(t, got)
	})

	t.Run("malformed gate file returns nil", func(t *testing.T) {
		t.Parallel()
		fsys := fstest.MapFS{
			modelv2.DefaultGatesPath: {Data: []byte(`{not valid json`)},
		}
		got := modelv2.LoadGateFileFromFS(fsys, modelv2.DefaultGatesPath, wantSHA)
		assert.Nil(t, got)
	})

	t.Run("mismatched artifact hash returns nil", func(t *testing.T) {
		t.Parallel()
		fsys := fstest.MapFS{
			modelv2.DefaultGatesPath: {Data: []byte(`{
				"artifact_sha256": "wronghash",
				"generated_at": "2026-11-28T00:00:00Z",
				"markets": {
					"REC_YDS": {"passed": true, "provenance": {"data_source": "archive", "samples": 300}}
				}
			}`)},
		}
		got := modelv2.LoadGateFileFromFS(fsys, modelv2.DefaultGatesPath, wantSHA)
		assert.Nil(t, got)
	})

	t.Run("matching artifact hash loads passed gates", func(t *testing.T) {
		t.Parallel()
		fsys := fstest.MapFS{
			modelv2.DefaultGatesPath: {Data: []byte(`{
				"artifact_sha256": "abc123def456",
				"generated_at": "2026-11-28T00:00:00Z",
				"markets": {
					"REC_YDS": {
						"passed": true,
						"provenance": {
							"data_source": "archive",
							"samples": 412,
							"seasons": [2026],
							"weeks": ["2026-REG-10", "2026-REG-14"]
						},
						"log_loss_skill": 0.012,
						"brier_skill": 0.009,
						"flat_roi": 0.031
					},
					"PASS_YDS": {
						"passed": false
					}
				}
			}`)},
		}
		got := modelv2.LoadGateFileFromFS(fsys, modelv2.DefaultGatesPath, wantSHA)
		require.NotNil(t, got)
		assert.True(t, got.MatchesArtifact(wantSHA))

		mg, passed := got.MarketPassed("REC_YDS")
		assert.True(t, passed)
		assert.Equal(t, 412, mg.Provenance.Samples)
		assert.Equal(t, "archive", mg.Provenance.DataSource)

		_, passYdsPassed := got.MarketPassed("PASS_YDS")
		assert.False(t, passYdsPassed)
	})
}

func TestEmbeddedGates_ProvenanceRules(t *testing.T) {
	t.Parallel()

	bundle, err := modelv2.LoadEmbedded()
	require.NoError(t, err)
	require.NotEmpty(t, bundle.SHA256)

	// Absent gates.json is valid (explain-only); when present, it must parse as
	// valid JSON, match the embedded artifact SHA-256, and pass provenance.
	raw, err := os.ReadFile(filepath.Join("artifacts", "gates.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	require.NoError(t, err)

	var gf modelv2.GateFile
	require.NoError(t, json.Unmarshal(raw, &gf))
	require.NoError(t, modelv2.ValidateGateProvenance(&gf, bundle.SHA256))
}

func TestValidateGateProvenance(t *testing.T) {
	t.Parallel()

	const sha = "deadbeef"
	validGate := func() modelv2.MarketGate {
		return modelv2.MarketGate{
			Passed:       true,
			LogLossSkill: 0.015,
			BrierSkill:   0.011,
			FlatROI:      0.028,
			Provenance: modelv2.Provenance{
				DataSource: "archive",
				Samples:    320,
				Seasons:    []int{2026},
				CalWeeks:   []string{"2026-REG-8", "2026-REG-9"},
				Weeks:      []string{"2026-REG-10", "2026-REG-11"},
				Books:      []string{"draftkings", "fanduel"},
			},
		}
	}

	t.Run("valid passed gate passes provenance check", func(t *testing.T) {
		t.Parallel()
		gf := &modelv2.GateFile{
			ArtifactSHA256: sha,
			Markets: map[string]modelv2.MarketGate{
				"REC_YDS":  validGate(),
				"PASS_YDS": {Passed: false},
			},
		}
		require.NoError(t, modelv2.ValidateGateProvenance(gf, sha))
	})

	cases := []struct {
		name   string
		mutate func(*modelv2.MarketGate)
	}{
		{
			name:   "non-archive data source rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.Provenance.DataSource = "synthetic" },
		},
		{
			name:   "samples below 250 rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.Provenance.Samples = 249 },
		},
		{
			name:   "non-positive log-loss skill rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.LogLossSkill = 0 },
		},
		{
			name:   "non-positive flat ROI rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.FlatROI = -0.005 },
		},
		{
			name:   "empty eval weeks rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.Provenance.Weeks = nil },
		},
		{
			name:   "eval weeks overlapping cal_weeks rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.Provenance.Weeks = []string{"2026-REG-9", "2026-REG-10"} },
		},
		{
			name:   "eval weeks before cal_weeks rejected",
			mutate: func(mg *modelv2.MarketGate) { mg.Provenance.Weeks = []string{"2026-REG-7"} },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mg := validGate()
			tc.mutate(&mg)
			gf := &modelv2.GateFile{
				ArtifactSHA256: sha,
				Markets:        map[string]modelv2.MarketGate{"REC_YDS": mg},
			}
			assert.Error(t, modelv2.ValidateGateProvenance(gf, sha))
		})
	}
}

func TestEmbeddedArtifact_ProvenanceRules(t *testing.T) {
	t.Parallel()

	bundle, err := modelv2.LoadEmbedded()
	require.NoError(t, err)

	hasSufficientMarket := false
	for market, pm := range bundle.PropModels {
		if pm.RealLineStatus == "sufficient" {
			hasSufficientMarket = true
			require.NotNil(t, pm.Provenance, "sufficient market %s missing provenance", market)
			assert.Equal(t, "archive", pm.Provenance.DataSource)
			assert.GreaterOrEqual(t, pm.Provenance.Samples, modelv2.MinGateSamples)
			assert.NotEmpty(t, pm.Provenance.CalWeeks)
			assert.NotEmpty(t, pm.Provenance.Weeks)
			require.NoError(
				t,
				modelv2.ValidateEvalWeeksAfterCalWeeks(market, pm.Provenance.Weeks, pm.Provenance.CalWeeks),
			)
		}
	}

	if bundle.Validation.MarketLogLoss > 0 || bundle.Validation.MarketBrierScore > 0 {
		assert.True(
			t,
			hasSufficientMarket,
			"market comparison metrics require at least one sufficient market with archive provenance",
		)
		assert.NotEmpty(t, bundle.Validation.SufficientMarkets)
	}
	if bundle.Validation.SGPStatus == "sufficient" {
		assert.GreaterOrEqual(t, bundle.Validation.SGPCount, 100)
	}
}
