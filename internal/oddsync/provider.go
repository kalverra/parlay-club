// Package oddsync owns the unified odds provider port, credit floors,
// sync_state source keys, pure line/prop row mapping, and odds sync
// coordination shared by refresh and replay.
package oddsync

import (
	"context"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// Provider is the unified port covering every odds operation used by the
// coordinator. Both *odds.Client (production HTTP adapter) and *MemoryProvider
// (test adapter) implement it.
type Provider interface {
	Events(ctx context.Context) ([]odds.Event, odds.Credits, error)
	Lines(ctx context.Context) ([]odds.Line, odds.Credits, error)
	LinesForMarkets(ctx context.Context, markets, bookmakers []string) ([]odds.Line, odds.Credits, error)
	Props(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	EventProps(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	EventPropsForMarkets(
		ctx context.Context,
		eventID string,
		markets []string,
		bookmakers []string,
	) ([]odds.Prop, odds.Credits, error)
}

var (
	_ Provider = (*odds.Client)(nil)
	_ Provider = (*MemoryProvider)(nil)
)

// Credit floors. Providers check the fresh balance returned by the free event
// list before spending credits on lines or props.
const (
	// LinesFloor is the least remaining Parlay API balance that permits the
	// lines call.
	LinesFloor = 50
	// PropsFloor is the least remaining Parlay API balance that permits the
	// props call.
	PropsFloor = 150
	// EnrichFloor is the least remaining The Odds API balance that permits
	// lock-time enrichment while Parlay API supplied the week's lines or props.
	EnrichFloor = 40
	// FallbackFloor is the least remaining The Odds API balance that lets it
	// serve lines or props when Parlay API is unavailable.
	FallbackFloor = 25
)

// EnrichBookmakers scopes lock-time Odds API enrichment to the two books whose
// deep links are needed for slip export.
var EnrichBookmakers = []string{"draftkings", "fanduel"}

// Source keys written to sync_state and archive lookups.
const (
	// OddsLinesSource is the week's game lines.
	OddsLinesSource = db.ArchiveOddsLinesKey
	// TheOddsAPISource is The Odds API's event list, lines, and props. Its
	// "odds:" prefix makes the archive label its responses as odds.
	TheOddsAPISource = "odds:theoddsapi"
	// OddsLinesEnrichSource is the sync_state key for game-line link enrichment
	// from The Odds API.
	OddsLinesEnrichSource = "odds:lines:enrich"
	// oddsPropsEnrichSourcePrefix keys per-game prop link enrichment from The
	// Odds API.
	oddsPropsEnrichSourcePrefix = "odds:props:enrich:"
	// HistoricalLinesBackfillSource records the one-time lazy archive backfill
	// of historical closing lines.
	HistoricalLinesBackfillSource = "historical_lines:backfill"
)

// OddsPropsSource returns the sync_state key for one game's props.
func OddsPropsSource(gameID string) string {
	return db.ArchiveOddsPropsKey(gameID)
}

// OddsPropsEnrichSource returns the sync_state key for one game's prop link
// enrichment.
func OddsPropsEnrichSource(gameID string) string {
	return oddsPropsEnrichSourcePrefix + gameID
}

// OddsLinesMarketEnrichSource returns the sync_state key for one game-line
// market's lock-time link enrichment.
func OddsLinesMarketEnrichSource(market string) string {
	return OddsLinesEnrichSource + ":" + market
}

// OddsPropsMarketEnrichSource returns the sync_state key for one game's
// per-market lock-time prop link enrichment.
func OddsPropsMarketEnrichSource(gameID, market string) string {
	return OddsPropsEnrichSource(gameID) + ":" + market
}
