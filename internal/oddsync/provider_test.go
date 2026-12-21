package oddsync

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

func TestConstantsAndSourceKeys(t *testing.T) {
	t.Parallel()
	if LinesFloor != 50 || PropsFloor != 150 || EnrichFloor != 40 || FallbackFloor != 25 {
		t.Fatalf("unexpected credit floors: lines=%d props=%d enrich=%d fallback=%d",
			LinesFloor, PropsFloor, EnrichFloor, FallbackFloor)
	}
	if !slices.Equal(EnrichBookmakers, []string{"draftkings", "fanduel"}) {
		t.Fatalf("unexpected EnrichBookmakers: %v", EnrichBookmakers)
	}
	if OddsLinesSource != db.ArchiveOddsLinesKey {
		t.Fatalf("OddsLinesSource = %q, want %q", OddsLinesSource, db.ArchiveOddsLinesKey)
	}
	if TheOddsAPISource != "odds:theoddsapi" {
		t.Fatalf("TheOddsAPISource = %q, want %q", TheOddsAPISource, "odds:theoddsapi")
	}
	if OddsLinesEnrichSource != "odds:lines:enrich" {
		t.Fatalf("OddsLinesEnrichSource = %q, want %q", OddsLinesEnrichSource, "odds:lines:enrich")
	}
	if got := OddsPropsSource("401"); got != db.ArchiveOddsPropsKey("401") {
		t.Fatalf("OddsPropsSource = %q, want %q", got, db.ArchiveOddsPropsKey("401"))
	}
	if got := OddsPropsEnrichSource("401"); got != "odds:props:enrich:401" {
		t.Fatalf("OddsPropsEnrichSource = %q, want %q", got, "odds:props:enrich:401")
	}
	if got := OddsLinesMarketEnrichSource("spreads"); got != "odds:lines:enrich:spreads" {
		t.Fatalf("OddsLinesMarketEnrichSource = %q, want %q", got, "odds:lines:enrich:spreads")
	}
	if got := OddsPropsMarketEnrichSource("401", "player_pass_yds"); got != "odds:props:enrich:401:player_pass_yds" {
		t.Fatalf("OddsPropsMarketEnrichSource = %q, want %q", got, "odds:props:enrich:401:player_pass_yds")
	}
}

func TestMemoryProviderFixturesAndRecording(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mem := &MemoryProvider{
		EventsData: []odds.Event{{ID: "evt-1", HomeTeam: "PHI", AwayTeam: "DAL"}},
		LinesData:  []odds.Line{{EventID: "evt-1", Book: "fanduel", MarketType: odds.MarketML}},
		PropsByEvent: map[string][]odds.Prop{
			"evt-1": {{Book: "draftkings", MarketType: odds.MarketTeamTotal, Team: "PHI Eagles"}},
		},
		EventPropsByEvent: map[string][]odds.Prop{
			"toa-1": {{Book: "fanduel", MarketType: odds.MarketTeamTotal, Team: "DAL Cowboys"}},
		},
		Credits: odds.Credits{Remaining: 250},
	}

	t.Run("fixtures and slice cloning", func(t *testing.T) {
		t.Parallel()
		events, credits, err := mem.Events(ctx)
		if err != nil || credits.Remaining != 250 || len(events) != 1 || events[0].ID != "evt-1" {
			t.Fatalf("Events = (%v, %+v, %v)", events, credits, err)
		}
		events[0].ID = "mutated"
		if mem.EventsData[0].ID != "evt-1" {
			t.Fatalf("mutating returned Events slice mutated fixture: %q", mem.EventsData[0].ID)
		}

		lines, credits, err := mem.Lines(ctx)
		if err != nil || credits.Remaining != 250 || len(lines) != 1 || lines[0].Book != "fanduel" {
			t.Fatalf("Lines = (%v, %+v, %v)", lines, credits, err)
		}

		props, credits, err := mem.Props(ctx, "evt-1")
		if err != nil || credits.Remaining != 250 || len(props) != 1 || props[0].Team != "PHI Eagles" {
			t.Fatalf("Props = (%v, %+v, %v)", props, credits, err)
		}

		eventProps, credits, err := mem.EventProps(ctx, "toa-1")
		if err != nil || credits.Remaining != 250 || len(eventProps) != 1 || eventProps[0].Team != "DAL Cowboys" {
			t.Fatalf("EventProps = (%v, %+v, %v)", eventProps, credits, err)
		}
	})
}

func TestMemoryProviderScopedRequestRecording(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scopedMem := &MemoryProvider{
		LinesData: []odds.Line{{EventID: "evt-1", Book: "fanduel", MarketType: odds.MarketML}},
		EventPropsByEvent: map[string][]odds.Prop{
			"toa-1": {{Book: "fanduel", MarketType: odds.MarketTeamTotal, Team: "DAL Cowboys"}},
		},
		Credits: odds.Credits{Remaining: 250},
	}
	markets := []string{"spreads"}
	books := []string{"draftkings"}
	scopedLines, credits, err := scopedMem.LinesForMarkets(ctx, markets, books)
	if err != nil || credits.Remaining != 250 || len(scopedLines) != 1 {
		t.Fatalf("LinesForMarkets = (%v, %+v, %v)", scopedLines, credits, err)
	}
	markets[0] = "mutated"

	propMarkets := []string{"player_pass_yds"}
	propBooks := []string{"fanduel"}
	scopedProps, credits, err := scopedMem.EventPropsForMarkets(ctx, "toa-1", propMarkets, propBooks)
	if err != nil || credits.Remaining != 250 || len(scopedProps) != 1 {
		t.Fatalf("EventPropsForMarkets = (%v, %+v, %v)", scopedProps, credits, err)
	}
	propMarkets[0] = "mutated"

	wantCalls := []string{"LinesForMarkets", "EventPropsForMarkets"}
	if !slices.Equal(scopedMem.Calls, wantCalls) {
		t.Fatalf("Calls = %v, want %v", scopedMem.Calls, wantCalls)
	}
	if len(scopedMem.ScopedLineReqs) != 1 ||
		!slices.Equal(scopedMem.ScopedLineReqs[0].Markets, []string{"spreads"}) ||
		!slices.Equal(scopedMem.ScopedLineReqs[0].Bookmakers, []string{"draftkings"}) {
		t.Fatalf("unexpected ScopedLineReqs: %+v", scopedMem.ScopedLineReqs)
	}
	if len(scopedMem.ScopedPropReqs) != 1 ||
		scopedMem.ScopedPropReqs[0].EventID != "toa-1" ||
		!slices.Equal(scopedMem.ScopedPropReqs[0].Markets, []string{"player_pass_yds"}) ||
		!slices.Equal(scopedMem.ScopedPropReqs[0].Bookmakers, []string{"fanduel"}) {
		t.Fatalf("unexpected ScopedPropReqs: %+v", scopedMem.ScopedPropReqs)
	}
}

func TestMemoryProviderErrorsAndHooks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	wantErr := errors.New("boom")

	mem := &MemoryProvider{
		EventsErr:               wantErr,
		LinesErr:                wantErr,
		LinesForMarketsErr:      wantErr,
		PropsErr:                wantErr,
		EventPropsErr:           wantErr,
		EventPropsForMarketsErr: wantErr,
	}

	if _, _, err := mem.Events(ctx); !errors.Is(err, wantErr) {
		t.Fatalf("Events err = %v, want %v", err, wantErr)
	}
	if _, _, err := mem.Lines(ctx); !errors.Is(err, wantErr) {
		t.Fatalf("Lines err = %v, want %v", err, wantErr)
	}
	if _, _, err := mem.LinesForMarkets(ctx, nil, nil); !errors.Is(err, wantErr) {
		t.Fatalf("LinesForMarkets err = %v, want %v", err, wantErr)
	}
	if _, _, err := mem.Props(ctx, "e"); !errors.Is(err, wantErr) {
		t.Fatalf("Props err = %v, want %v", err, wantErr)
	}
	if _, _, err := mem.EventProps(ctx, "e"); !errors.Is(err, wantErr) {
		t.Fatalf("EventProps err = %v, want %v", err, wantErr)
	}
	if _, _, err := mem.EventPropsForMarkets(ctx, "e", nil, nil); !errors.Is(err, wantErr) {
		t.Fatalf("EventPropsForMarkets err = %v, want %v", err, wantErr)
	}

	mem.OnEvents = func(context.Context) ([]odds.Event, odds.Credits, error) {
		return []odds.Event{{ID: "hook-evt"}}, odds.Credits{Remaining: 99}, nil
	}
	mem.OnLines = func(context.Context) ([]odds.Line, odds.Credits, error) {
		return []odds.Line{{EventID: "hook-evt"}}, odds.Credits{Remaining: 98}, nil
	}
	mem.OnLinesForMarkets = func(_ context.Context, markets, _ []string) ([]odds.Line, odds.Credits, error) {
		return []odds.Line{{EventID: markets[0]}}, odds.Credits{Remaining: 97}, nil
	}
	mem.OnProps = func(_ context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
		return []odds.Prop{{Team: eventID}}, odds.Credits{Remaining: 96}, nil
	}
	mem.OnEventProps = func(_ context.Context, eventID string) ([]odds.Prop, odds.Credits, error) {
		return []odds.Prop{{Team: eventID}}, odds.Credits{Remaining: 95}, nil
	}
	mem.OnEventPropsForMarkets = func(_ context.Context, eventID string, _, _ []string) ([]odds.Prop, odds.Credits, error) {
		return []odds.Prop{{Team: eventID}}, odds.Credits{Remaining: 94}, nil
	}

	if evs, c, err := mem.Events(ctx); err != nil || c.Remaining != 99 || evs[0].ID != "hook-evt" {
		t.Fatalf("OnEvents = (%v, %+v, %v)", evs, c, err)
	}
	if ls, c, err := mem.Lines(ctx); err != nil || c.Remaining != 98 || ls[0].EventID != "hook-evt" {
		t.Fatalf("OnLines = (%v, %+v, %v)", ls, c, err)
	}
	if ls, c, err := mem.LinesForMarkets(ctx, []string{"h2h"}, nil); err != nil || c.Remaining != 97 ||
		ls[0].EventID != "h2h" {
		t.Fatalf("OnLinesForMarkets = (%v, %+v, %v)", ls, c, err)
	}
	if ps, c, err := mem.Props(ctx, "p1"); err != nil || c.Remaining != 96 || ps[0].Team != "p1" {
		t.Fatalf("OnProps = (%v, %+v, %v)", ps, c, err)
	}
	if ps, c, err := mem.EventProps(ctx, "ep1"); err != nil || c.Remaining != 95 || ps[0].Team != "ep1" {
		t.Fatalf("OnEventProps = (%v, %+v, %v)", ps, c, err)
	}
	if ps, c, err := mem.EventPropsForMarkets(ctx, "epm1", nil, nil); err != nil || c.Remaining != 94 ||
		ps[0].Team != "epm1" {
		t.Fatalf("OnEventPropsForMarkets = (%v, %+v, %v)", ps, c, err)
	}
}

func TestMemoryProviderConcurrentHooksDoNotDeadlock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})

	mem := &MemoryProvider{
		OnEvents: func(context.Context) ([]odds.Event, odds.Credits, error) {
			close(started)
			<-release
			return nil, odds.Credits{Remaining: 100}, nil
		},
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _, _ = mem.Events(ctx)
	}()
	go func() {
		defer wg.Done()
		<-started
		// Calling another method while Events hook blocks must not deadlock.
		_, _, _ = mem.Lines(ctx)
		close(release)
	}()
	wg.Wait()

	if len(mem.Calls) != 2 {
		t.Fatalf("Calls = %v, want 2 recorded calls", mem.Calls)
	}
}
