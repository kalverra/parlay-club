package modelv2_test

import (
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
