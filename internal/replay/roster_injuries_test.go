package replay_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestLoadArchivedGameRosterPreservesInjuryStatus(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := newTestStore(t)

	kickoff := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	fetched := kickoff.Add(-2 * time.Hour)

	rosterJSON := `{
		"athletes": [{
			"position": "offense",
			"items": [
				{
					"id": "wr1",
					"fullName": "Star WR",
					"position": {"abbreviation": "WR"},
					"injuries": [{"status": "Out", "date": "2026-10-31T19:00Z"}]
				},
				{
					"id": "wr2",
					"fullName": "Next WR",
					"position": {"abbreviation": "WR"}
				}
			]
		}]
	}`

	mustArchiveResponse(t, store, "espn", db.ArchiveRosterKey("2"), fetched, []byte(rosterJSON))

	game := db.Game{
		ID:         "g1",
		HomeTeam:   "BUF",
		HomeESPNID: "2",
		AwayTeam:   "MIA",
		AwayESPNID: "15",
		Kickoff:    kickoff,
	}

	_, players := replay.LoadArchivedGameRoster(ctx, store, game)
	require.Len(t, players, 2)

	byID := make(map[string]db.RosterPlayer, len(players))
	for _, p := range players {
		byID[p.AthleteID] = p
	}
	assert.Equal(t, "Out", byID["wr1"].InjuryStatus)
	assert.Equal(t, "2026-10-31T19:00Z", byID["wr1"].InjuryDate)
	assert.Empty(t, byID["wr2"].InjuryStatus)
}
