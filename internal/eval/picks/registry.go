package picks

import "strings"

// Registry maps format keys to ProxyMapper and PayoutModel implementations.
type Registry struct {
	mappers map[string]ProxyMapper
	payouts map[string]PayoutModel
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		mappers: make(map[string]ProxyMapper),
		payouts: make(map[string]PayoutModel),
	}
}

// DefaultRegistry returns a Registry populated with the built-in proxy mappers
// (start_of_week) and payout models (prizepicks, straight, parlay, and
// start_of_week).
func DefaultRegistry() *Registry {
	r := NewRegistry()
	r.RegisterProxyMapper(FormatStartOfWeek, StartOfWeekProxyMapper{})
	r.RegisterPayoutModel(FormatPrizePicks, PrizePicksPayout{})
	r.RegisterPayoutModel(FormatStraight, StraightPayout{})
	r.RegisterPayoutModel(FormatStartOfWeek, StraightPayout{})
	r.RegisterPayoutModel(FormatParlay, ParlayPayout{})
	return r
}

// RegisterProxyMapper registers a ProxyMapper under format (case-insensitive).
func (r *Registry) RegisterProxyMapper(format string, mapper ProxyMapper) {
	r.mappers[strings.ToLower(strings.TrimSpace(format))] = mapper
}

// ProxyMapper returns the ProxyMapper registered for format, if any.
func (r *Registry) ProxyMapper(format string) (ProxyMapper, bool) {
	m, ok := r.mappers[strings.ToLower(strings.TrimSpace(format))]
	return m, ok
}

// RegisterPayoutModel registers a PayoutModel under format (case-insensitive).
func (r *Registry) RegisterPayoutModel(format string, model PayoutModel) {
	r.payouts[strings.ToLower(strings.TrimSpace(format))] = model
}

// PayoutModel returns the PayoutModel registered for format, if any.
func (r *Registry) PayoutModel(format string) (PayoutModel, bool) {
	m, ok := r.payouts[strings.ToLower(strings.TrimSpace(format))]
	return m, ok
}
