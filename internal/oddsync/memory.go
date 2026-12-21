package oddsync

import (
	"context"
	"slices"
	"sync"

	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// ScopedLineRequest records one LinesForMarkets call.
type ScopedLineRequest struct {
	Markets    []string
	Bookmakers []string
}

// ScopedPropRequest records one EventPropsForMarkets call.
type ScopedPropRequest struct {
	EventID    string
	Markets    []string
	Bookmakers []string
}

// MemoryProvider is a thread-safe in-memory Provider for tests. It returns
// configured fixtures (or invokes optional per-method hooks when set) and
// records every call. Read Calls, ScopedLineReqs, and ScopedPropReqs after
// concurrent work completes.
type MemoryProvider struct {
	mu sync.Mutex

	EventsData        []odds.Event
	LinesData         []odds.Line
	PropsByEvent      map[string][]odds.Prop
	EventPropsByEvent map[string][]odds.Prop
	Credits           odds.Credits

	EventsErr               error
	LinesErr                error
	LinesForMarketsErr      error
	PropsErr                error
	EventPropsErr           error
	EventPropsForMarketsErr error

	OnEvents               func(ctx context.Context) ([]odds.Event, odds.Credits, error)
	OnLines                func(ctx context.Context) ([]odds.Line, odds.Credits, error)
	OnLinesForMarkets      func(ctx context.Context, markets, bookmakers []string) ([]odds.Line, odds.Credits, error)
	OnProps                func(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	OnEventProps           func(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	OnEventPropsForMarkets func(ctx context.Context, eventID string, markets, bookmakers []string) ([]odds.Prop, odds.Credits, error)

	Calls          []string
	ScopedLineReqs []ScopedLineRequest
	ScopedPropReqs []ScopedPropRequest
}

// Events records the call and returns OnEvents or the configured fixture.
func (m *MemoryProvider) Events(ctx context.Context) ([]odds.Event, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "Events")
	hook := m.OnEvents
	events := slices.Clone(m.EventsData)
	credits := m.Credits
	err := m.EventsErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx)
	}
	return events, credits, err
}

// Lines records the call and returns OnLines or the configured fixture.
func (m *MemoryProvider) Lines(ctx context.Context) ([]odds.Line, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "Lines")
	hook := m.OnLines
	lines := slices.Clone(m.LinesData)
	credits := m.Credits
	err := m.LinesErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx)
	}
	return lines, credits, err
}

// LinesForMarkets records the call and request arguments, then returns
// OnLinesForMarkets or the configured LinesData fixture.
func (m *MemoryProvider) LinesForMarkets(
	ctx context.Context,
	markets, bookmakers []string,
) ([]odds.Line, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "LinesForMarkets")
	m.ScopedLineReqs = append(m.ScopedLineReqs, ScopedLineRequest{
		Markets:    slices.Clone(markets),
		Bookmakers: slices.Clone(bookmakers),
	})
	hook := m.OnLinesForMarkets
	lines := slices.Clone(m.LinesData)
	credits := m.Credits
	err := m.LinesForMarketsErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx, markets, bookmakers)
	}
	return lines, credits, err
}

// Props records the call and returns OnProps or PropsByEvent[eventID].
func (m *MemoryProvider) Props(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "Props")
	hook := m.OnProps
	props := slices.Clone(m.PropsByEvent[eventID])
	credits := m.Credits
	err := m.PropsErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx, eventID)
	}
	return props, credits, err
}

// EventProps records the call and returns OnEventProps or
// EventPropsByEvent[eventID].
func (m *MemoryProvider) EventProps(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "EventProps")
	hook := m.OnEventProps
	props := slices.Clone(m.EventPropsByEvent[eventID])
	credits := m.Credits
	err := m.EventPropsErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx, eventID)
	}
	return props, credits, err
}

// EventPropsForMarkets records the call and request arguments, then returns
// OnEventPropsForMarkets or EventPropsByEvent[eventID].
func (m *MemoryProvider) EventPropsForMarkets(
	ctx context.Context,
	eventID string,
	markets, bookmakers []string,
) ([]odds.Prop, odds.Credits, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, "EventPropsForMarkets")
	m.ScopedPropReqs = append(m.ScopedPropReqs, ScopedPropRequest{
		EventID:    eventID,
		Markets:    slices.Clone(markets),
		Bookmakers: slices.Clone(bookmakers),
	})
	hook := m.OnEventPropsForMarkets
	props := slices.Clone(m.EventPropsByEvent[eventID])
	credits := m.Credits
	err := m.EventPropsForMarketsErr
	m.mu.Unlock()

	if hook != nil {
		return hook(ctx, eventID, markets, bookmakers)
	}
	return props, credits, err
}
