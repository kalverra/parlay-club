package replay

import (
	"context"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// LatestArchivedBoxScoreResponse returns the newest 2xx archived ESPN summary
// metadata for gameID. It reads only the archive metadata table, never a body.
func LatestArchivedBoxScoreResponse(ctx context.Context, store *db.Store, gameID string) (db.APIResponse, bool) {
	resp, ok, err := store.LatestAPIResponse(ctx, db.ArchiveSummaryKey(gameID))
	if err != nil || !ok {
		return db.APIResponse{}, false
	}
	return resp, true
}

// ParseArchivedBoxScore reads and parses one archived ESPN summary body into an
// ESPN box score. It returns nil when the body is missing or unreadable.
func ParseArchivedBoxScore(ctx context.Context, store *db.Store, resp db.APIResponse) *espn.BoxScore {
	body, err := store.APIResponseBody(ctx, resp.BodySHA256)
	if err != nil {
		return nil
	}
	box, err := espn.ParseBoxScoreJSON(body)
	if err != nil {
		return nil
	}
	return &box
}

// LoadArchivedBoxScore reads and parses the newest archived ESPN summary for
// gameID. It returns nil when no usable summary exists.
func LoadArchivedBoxScore(ctx context.Context, store *db.Store, gameID string) *espn.BoxScore {
	resp, ok := LatestArchivedBoxScoreResponse(ctx, store, gameID)
	if !ok {
		return nil
	}
	return ParseArchivedBoxScore(ctx, store, resp)
}
