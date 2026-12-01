package replay_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/replay"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestExportMarketLines_FixtureArchiveIgnoresPostKickoff(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	week2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	// Prior-week nflverse row for player ID resolution and grading fallback.
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season:     2025,
			SeasonType: nflverse.SeasonTypeRegular,
			WeekNum:    1,
			ESPNID:     "p-shakir",
			PlayerName: "Khalil Shakir",
			Team:       "BUF",
			Position:   "WR",
			RecYds:     62,
		},
		{
			Season:     2025,
			SeasonType: nflverse.SeasonTypeRegular,
			WeekNum:    2,
			ESPNID:     "p-shakir",
			PlayerName: "Khalil Shakir",
			Team:       "BUF",
			Position:   "WR",
			RecYds:     70, // > 55.5 -> OVER hit, UNDER miss
		},
	})
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC)
	// Final score: BUF 24 - MIA 21 (margin 3, total 45).
	// SPREAD -3.0 -> push; TOTAL 44.5 -> OVER hit, UNDER miss.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week2.ID,
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(24),
		AwayScore:   new(21),
		OddsEventID: new("evt-buf-mia"),
	})
	require.NoError(t, err)

	// Pre-kickoff lines snapshot (fetched 30m before kickoff) vs post-kickoff snapshot (must be ignored).
	preLines := []byte(`[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [{
				"key": "draftkings",
				"markets": [
					{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -3.0},
							{"name": "Miami Dolphins", "price": -110, "point": 3.0}
						]
					},
					{
						"key": "totals",
						"outcomes": [
							{"name": "Over", "price": -108, "point": 44.5},
							{"name": "Under", "price": -112, "point": 44.5}
						]
					}
				]
			}]
		}
	]`)
	postLines := []byte(`[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [{
				"key": "draftkings",
				"markets": [{
					"key": "spreads",
					"outcomes": [
						{"name": "Buffalo Bills", "price": -500, "point": -9.5},
						{"name": "Miami Dolphins", "price": 350, "point": 9.5}
					]
				}]
			}]
		}
	]`)
	preLinesAt := kickoff.Add(-30 * time.Minute)
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, preLinesAt, preLines)
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff, postLines)
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(15*time.Minute), postLines)

	// Pre-kickoff props snapshot:
	// - Khalil Shakir REC_YDS two-way at DK (55.5 Over -115 / Under -105) -> joined
	// - Unknown Player REC_YDS (no ESPN ID) -> dropped (missing_player_id)
	// - Post-kickoff props snapshot at 99.5 -> must be ignored.
	preProps := []byte(`{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "draftkings",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -115, "point": 55.5},
					{"name": "Under", "description": "Khalil Shakir", "price": -105, "point": 55.5},
					{"name": "Over", "description": "Unknown Ghost", "price": -110, "point": 25.5}
				]
			}]
		}]
	}`)
	postProps := []byte(`{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "draftkings",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -200, "point": 99.5},
					{"name": "Under", "description": "Khalil Shakir", "price": 150, "point": 99.5}
				]
			}]
		}]
	}`)
	prePropsAt := kickoff.Add(-20 * time.Minute)
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), prePropsAt, preProps)
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(10*time.Minute), postProps)

	var buf bytes.Buffer
	summary, err := replay.ExportMarketLines(ctx, store, replay.ReplayFilter{
		Season:   2025,
		FromWeek: week1.WeekNum,
		ToWeek:   week2.WeekNum,
		Mode:     replay.ModeMarket,
	}, &buf)
	require.NoError(t, err)

	// 2 spread + 2 total + 2 Shakir REC_YDS = 6 joined; 1 Unknown Ghost = 1 dropped.
	assert.Equal(t, 6, summary.Joined)
	assert.Equal(t, 1, summary.Dropped)
	assert.Equal(t, 1, summary.DropReasons["missing_player_id"])
	assert.Equal(t, 1, summary.Weeks)
	assert.Equal(t, 1, summary.Games)

	rawLines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, rawLines, 6)

	preLinesHash := sha256Hex(preLines)
	prePropsHash := sha256Hex(preProps)
	postLinesHash := sha256Hex(postLines)
	postPropsHash := sha256Hex(postProps)

	var rows []replay.ExportedLine
	for _, line := range rawLines {
		var row replay.ExportedLine
		require.NoError(t, json.Unmarshal([]byte(line), &row))
		assert.True(t, row.FetchedAt.Before(kickoff), "fetched_at %s must precede kickoff %s", row.FetchedAt, kickoff)
		assert.NotEqual(t, postLinesHash, row.ArchiveHash)
		assert.NotEqual(t, postPropsHash, row.ArchiveHash)
		rows = append(rows, row)
	}

	byKey := make(map[string]replay.ExportedLine, len(rows))
	for _, r := range rows {
		byKey[r.Market+":"+r.Team+":"+r.Side+":"+r.ESPNID] = r
	}

	bufSpread := byKey["SPREAD:BUF:TEAM:"]
	require.NotNil(t, bufSpread.Line)
	assert.InDelta(t, -3.0, *bufSpread.Line, 1e-9)
	assert.Equal(t, "draftkings", bufSpread.Book)
	assert.Equal(t, -110, bufSpread.Price)
	require.NotNil(t, bufSpread.OppositePrice)
	assert.Equal(t, -110, *bufSpread.OppositePrice)
	assert.Equal(t, "push", bufSpread.Result)
	assert.True(t, bufSpread.Push)
	assert.Equal(t, analyzer.FairSourceTwoWay, bufSpread.FairRef.Source)
	assert.InDelta(t, 0.5, bufSpread.FairRef.Prob, 1e-6)
	assert.Equal(t, db.ArchiveOddsLinesKey, bufSpread.ArchiveKey)
	assert.Equal(t, preLinesHash, bufSpread.ArchiveHash)
	assert.True(t, bufSpread.FetchedAt.Equal(preLinesAt))

	totalOver := byKey["TOTAL::OVER:"]
	assert.Equal(t, -108, totalOver.Price)
	require.NotNil(t, totalOver.OppositePrice)
	assert.Equal(t, -112, *totalOver.OppositePrice)
	assert.Equal(t, "hit", totalOver.Result)
	assert.False(t, totalOver.Push)

	shakirOver := byKey["REC_YDS:BUF:OVER:p-shakir"]
	require.NotNil(t, shakirOver.Line)
	assert.InDelta(t, 55.5, *shakirOver.Line, 1e-9)
	assert.Equal(t, -115, shakirOver.Price)
	require.NotNil(t, shakirOver.OppositePrice)
	assert.Equal(t, -105, *shakirOver.OppositePrice)
	assert.Equal(t, "hit", shakirOver.Result)
	assert.False(t, shakirOver.Push)
	assert.Equal(t, analyzer.FairSourceTwoWay, shakirOver.FairRef.Source)
	assert.Greater(t, shakirOver.FairRef.Prob, 0.5)
	assert.Equal(t, db.ArchiveOddsPropsKey("g1"), shakirOver.ArchiveKey)
	assert.Equal(t, prePropsHash, shakirOver.ArchiveHash)
	assert.True(t, shakirOver.FetchedAt.Equal(prePropsAt))

	shakirUnder := byKey["REC_YDS:BUF:UNDER:p-shakir"]
	assert.Equal(t, -105, shakirUnder.Price)
	require.NotNil(t, shakirUnder.OppositePrice)
	assert.Equal(t, -115, *shakirUnder.OppositePrice)
	assert.Equal(t, "miss", shakirUnder.Result)
	assert.False(t, shakirUnder.Push)
}
