package odds_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// TestLiveEvents hits Parlay API's free event list and checks that the parser
// still recognizes the response. It skips unless LIVE_TESTS and ODDS_API_KEY
// are set, and it never spends credits on game lines.
func TestLiveEvents(t *testing.T) {
	if os.Getenv("LIVE_TESTS") == "" {
		t.Skip("set LIVE_TESTS=1 to run live API tests")
	}

	apiKey := os.Getenv("ODDS_API_KEY")
	if apiKey == "" {
		t.Skip("ODDS_API_KEY is not set")
	}
	t.Parallel()

	events, credits, err := odds.NewClient("", apiKey, nil).Events(t.Context())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, credits.Remaining, 0)

	for _, event := range events {
		assert.NotEmpty(t, event.ID)
		assert.False(t, event.CommenceTime.IsZero())
		assert.NotEmpty(t, event.HomeTeam)
		assert.NotEmpty(t, event.AwayTeam)
		assert.NotEqual(t, event.HomeTeam, event.AwayTeam)
	}
}
