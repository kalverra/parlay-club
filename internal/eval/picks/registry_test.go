package picks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval/picks"
)

type stubMapper struct{}

func (stubMapper) Map(_ picks.Pick, _ picks.GameSlate) (picks.MappedLeg, bool) {
	return picks.MappedLeg{Market: picks.MarketPassYds, Side: picks.SideOver, ProxyUsed: true}, true
}

func TestRegistry_DefaultsAndCustom(t *testing.T) {
	t.Parallel()
	reg := picks.DefaultRegistry()

	for _, format := range []string{
		picks.FormatPrizePicks,
		picks.FormatStraight,
		picks.FormatStartOfWeek,
		picks.FormatParlay,
	} {
		m, ok := reg.PayoutModel(format)
		require.True(t, ok, "expected payout model for %s", format)
		require.NotNil(t, m)
	}

	_, ok := reg.PayoutModel("unknown")
	assert.False(t, ok)

	reg.RegisterProxyMapper("Sit_Of_Week", stubMapper{})
	mapper, ok := reg.ProxyMapper("sit_of_week")
	require.True(t, ok)
	leg, mapped := mapper.Map(picks.Pick{}, picks.GameSlate{})
	assert.True(t, mapped)
	assert.True(t, leg.ProxyUsed)
}
