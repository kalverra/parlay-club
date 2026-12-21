package refresh

import (
	"context"

	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

type testLinesStub interface {
	Events(ctx context.Context) ([]odds.Event, odds.Credits, error)
	Lines(ctx context.Context) ([]odds.Line, odds.Credits, error)
}

type testPropsStub interface {
	Events(ctx context.Context) ([]odds.Event, odds.Credits, error)
	Props(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
}

type testFallbackPropsStub interface {
	Events(ctx context.Context) ([]odds.Event, odds.Credits, error)
	EventProps(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
}

type testMarketLinesStub interface {
	LinesForMarkets(ctx context.Context, markets, bookmakers []string) ([]odds.Line, odds.Credits, error)
}

type testMarketPropsStub interface {
	EventPropsForMarkets(
		ctx context.Context,
		eventID string,
		markets []string,
		bookmakers []string,
	) ([]odds.Prop, odds.Credits, error)
}

// testOddsAdapter adapts legacy split test stubs to oddsync.Provider until
// Task 5 migrates them to oddsync.MemoryProvider.
type testOddsAdapter struct {
	lines         testLinesStub
	props         testPropsStub
	fallbackProps testFallbackPropsStub
}

func adaptPrimary(lines testLinesStub, props testPropsStub) oddsync.Provider {
	if lines == nil && props == nil {
		return nil
	}
	return &testOddsAdapter{lines: lines, props: props}
}

func adaptFallback(lines testLinesStub, props testFallbackPropsStub) oddsync.Provider {
	if lines == nil && props == nil {
		return nil
	}
	return &testOddsAdapter{lines: lines, fallbackProps: props}
}

func (a *testOddsAdapter) Events(ctx context.Context) ([]odds.Event, odds.Credits, error) {
	if a.lines != nil {
		return a.lines.Events(ctx)
	}
	if a.props != nil {
		return a.props.Events(ctx)
	}
	if a.fallbackProps != nil {
		return a.fallbackProps.Events(ctx)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}

func (a *testOddsAdapter) Lines(ctx context.Context) ([]odds.Line, odds.Credits, error) {
	if a.lines != nil {
		return a.lines.Lines(ctx)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}

func (a *testOddsAdapter) LinesForMarkets(
	ctx context.Context,
	markets, bookmakers []string,
) ([]odds.Line, odds.Credits, error) {
	if a.lines != nil {
		if scoped, ok := a.lines.(testMarketLinesStub); ok {
			return scoped.LinesForMarkets(ctx, markets, bookmakers)
		}
		return a.lines.Lines(ctx)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}

func (a *testOddsAdapter) Props(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	if a.props != nil {
		return a.props.Props(ctx, eventID)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}

func (a *testOddsAdapter) EventProps(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
	if a.fallbackProps != nil {
		return a.fallbackProps.EventProps(ctx, eventID)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}

func (a *testOddsAdapter) EventPropsForMarkets(
	ctx context.Context,
	eventID string,
	markets []string,
	bookmakers []string,
) ([]odds.Prop, odds.Credits, error) {
	if a.fallbackProps != nil {
		if scoped, ok := a.fallbackProps.(testMarketPropsStub); ok {
			return scoped.EventPropsForMarkets(ctx, eventID, markets, bookmakers)
		}
		return a.fallbackProps.EventProps(ctx, eventID)
	}
	return nil, odds.Credits{}, odds.ErrNoAPIKey
}
