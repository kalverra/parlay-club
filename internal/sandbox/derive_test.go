package sandbox_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/sandbox"
)

func TestDeriveScoreboardSundayCompleteIsByteIdentical(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
  "leagues": [{"id": "28", "abbreviation": "NFL"}],
  "season": {"type": 2, "year": 2026},
  "week": {"number": 12},
  "provider": {"name": "espn"},
  "events": [
    {
      "id": "401000001",
      "date": "2026-11-20T01:15Z",
      "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
      "competitions": [{
        "venue": {"id": "10", "fullName": "M&T Bank Stadium", "indoor": false},
        "competitors": [
          {"homeAway": "home", "winner": true, "score": "24", "team": {"id": "33", "abbreviation": "BAL", "displayName": "Baltimore Ravens", "logo": "https://example.com/bal.png"}, "linescores": [{"value": 7.0, "displayValue": "7", "period": 1}, {"value": 7.0, "displayValue": "7", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]},
          {"homeAway": "away", "winner": false, "score": "17", "team": {"id": "30", "abbreviation": "JAX", "displayName": "Jacksonville Jaguars", "logo": "https://example.com/jax.png"}, "linescores": [{"value": 0.0, "displayValue": "0", "period": 1}, {"value": 10.0, "displayValue": "10", "period": 2}, {"value": 0.0, "displayValue": "0", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]}
        ]
      }]
    }
  ]
}`)

	derived, err := sandbox.DeriveScoreboard(raw, sandbox.SundayComplete, time.Time{})
	require.NoError(t, err)
	assert.True(t, bytes.Equal(raw, derived), "sunday-complete output must be byte-identical to captured final JSON")

	// Mutating the returned slice must not affect future calls or the source bytes.
	derived[0] = 'X'
	assert.Equal(t, byte('{'), raw[0])
}

func TestDeriveScoreboardStagesAndLinescoreLiveScores(t *testing.T) {
	t.Parallel()

	finalJSON := sampleFinalScoreboardJSON()

	morningClock := time.Date(2026, time.November, 22, 13, 0, 0, 0, time.UTC)
	earlyLossClock := time.Date(2026, time.November, 22, 20, 0, 0, 0, time.UTC)
	allClearClock := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)

	t.Run("morning resets all events to scheduled and preserves metadata", func(t *testing.T) {
		t.Parallel()

		derived, err := sandbox.DeriveScoreboard(finalJSON, sandbox.Morning, morningClock)
		require.NoError(t, err)

		// Determinism check.
		derivedAgain, err := sandbox.DeriveScoreboard(finalJSON, sandbox.Morning, morningClock)
		require.NoError(t, err)
		assert.Equal(t, derived, derivedAgain)

		board := parseDerivedThroughESPN(t, derived)
		assert.Equal(t, espn.Season{Year: 2026, Type: 2}, board.Season)
		assert.Equal(t, espn.Week{Number: 12}, board.Week)
		require.Len(t, board.Games, 4)

		for _, game := range board.Games {
			assert.Equal(t, espn.Scheduled, game.Status, game.ID)
			assert.Nil(t, game.Period, game.ID)
			assert.Nil(t, game.Clock, game.ID)
			assert.Nil(t, game.Home.Score, game.ID)
			assert.Nil(t, game.Away.Score, game.ID)
		}

		// Verify raw JSON clears linescores and winner, zeroes scores, and keeps provider/broadcasts.
		var rawDoc map[string]any
		require.NoError(t, json.Unmarshal(derived, &rawDoc))
		assert.NotNil(t, rawDoc["provider"])
		assert.NotNil(t, rawDoc["leagues"])

		events := rawDoc["events"].([]any)
		firstComp := events[0].(map[string]any)["competitions"].([]any)[0].(map[string]any)
		assert.NotNil(t, firstComp["broadcasts"])
		for _, rawComp := range firstComp["competitors"].([]any) {
			comp := rawComp.(map[string]any)
			assert.Equal(t, "0", comp["score"])
			assert.NotContains(t, comp, "linescores")
			assert.NotContains(t, comp, "winner")
		}
	})

	t.Run("early-loss derives Q3 live score from linescores", func(t *testing.T) {
		t.Parallel()

		derived, err := sandbox.DeriveScoreboard(finalJSON, sandbox.EarlyLoss, earlyLossClock)
		require.NoError(t, err)

		board := parseDerivedThroughESPN(t, derived)
		require.Len(t, board.Games, 4)

		// Event 0: Thursday night -> remains Final with full final score (24-17).
		thu := byID(board.Games, "401000001")
		assert.Equal(t, espn.Final, thu.Status)
		require.NotNil(t, thu.Home.Score)
		require.NotNil(t, thu.Away.Score)
		assert.Equal(t, 24, *thu.Home.Score)
		assert.Equal(t, 17, *thu.Away.Score)

		// Event 1: Sunday 18:00Z early window -> Live at Q3.
		// Final score was Home 28 (7+7+3+11), Away 20 (3+10+7+0).
		// Through Q3: Home = 7+7+3 = 17, Away = 3+10+7 = 20.
		early := byID(board.Games, "401000002")
		assert.Equal(t, espn.Live, early.Status)
		require.NotNil(t, early.Period)
		assert.Equal(t, 3, *early.Period)
		require.NotNil(t, early.Clock)
		assert.Equal(t, "4:12", *early.Clock)
		require.NotNil(t, early.Home.Score)
		require.NotNil(t, early.Away.Score)
		assert.Equal(t, 17, *early.Home.Score)
		assert.Equal(t, 20, *early.Away.Score)

		// Verify Q4 linescore was stripped and winner flag cleared on the live game.
		var rawDoc map[string]any
		require.NoError(t, json.Unmarshal(derived, &rawDoc))
		earlyRaw := rawDoc["events"].([]any)[1].(map[string]any)
		earlyComps := earlyRaw["competitions"].([]any)[0].(map[string]any)["competitors"].([]any)
		for _, rawC := range earlyComps {
			c := rawC.(map[string]any)
			assert.NotContains(t, c, "winner")
			assert.Len(t, c["linescores"].([]any), 3)
		}

		// Event 2 & 3: Sunday late + Monday night -> Scheduled.
		assert.Equal(t, espn.Scheduled, byID(board.Games, "401000003").Status)
		assert.Equal(t, espn.Scheduled, byID(board.Games, "401000004").Status)
	})

	t.Run("all-clear keeps Thursday and Sunday final and resets Monday to scheduled", func(t *testing.T) {
		t.Parallel()

		derived, err := sandbox.DeriveScoreboard(finalJSON, sandbox.AllClear, allClearClock)
		require.NoError(t, err)

		board := parseDerivedThroughESPN(t, derived)
		require.Len(t, board.Games, 4)

		assert.Equal(t, espn.Final, byID(board.Games, "401000001").Status)
		early := byID(board.Games, "401000002")
		assert.Equal(t, espn.Final, early.Status)
		assert.Equal(t, 28, *early.Home.Score)
		assert.Equal(t, 20, *early.Away.Score)

		snf := byID(board.Games, "401000003")
		assert.Equal(t, espn.Final, snf.Status)
		assert.Equal(t, 31, *snf.Home.Score)
		assert.Equal(t, 27, *snf.Away.Score)

		mnf := byID(board.Games, "401000004")
		assert.Equal(t, espn.Scheduled, mnf.Status)
		assert.Nil(t, mnf.Home.Score)
		assert.Nil(t, mnf.Away.Score)
	})
}

func TestDeriveScoreboardRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 22, 18, 0, 0, 0, time.UTC)
	valid := sampleFinalScoreboardJSON()

	_, err := sandbox.DeriveScoreboard(valid, sandbox.Stage("bogus"), now)
	require.Error(t, err)

	_, err = sandbox.DeriveScoreboard(nil, sandbox.Morning, now)
	require.Error(t, err)

	_, err = sandbox.DeriveScoreboard([]byte("not json"), sandbox.Morning, now)
	require.Error(t, err)

	_, err = sandbox.DeriveScoreboard(valid, sandbox.EarlyLoss, time.Time{})
	require.Error(t, err)

	_, err = sandbox.DeriveScoreboard(valid, sandbox.AllClear, time.Time{})
	require.Error(t, err)
}

func parseDerivedThroughESPN(t *testing.T, payload []byte) espn.Scoreboard {
	t.Helper()

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Request:    req,
			}, nil
		}),
	}

	board, err := espn.NewClient("", client).Scoreboard(t.Context(), espn.ScoreboardParams{})
	require.NoError(t, err)
	return board
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func sampleFinalScoreboardJSON() []byte {
	return []byte(strings.TrimSpace(`{
  "leagues": [{"id": "28", "abbreviation": "NFL"}],
  "season": {"type": 2, "year": 2026},
  "week": {"number": 12},
  "provider": {"name": "espn"},
  "events": [
    {
      "id": "401000001",
      "date": "2026-11-20T01:15Z",
      "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
      "competitions": [{
        "broadcasts": [{"names": ["Prime Video"]}],
        "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
        "venue": {"id": "10", "fullName": "M&T Bank Stadium", "indoor": false},
        "competitors": [
          {"homeAway": "home", "winner": true, "score": "24", "team": {"id": "33", "abbreviation": "BAL", "displayName": "Baltimore Ravens", "logo": "https://example.com/bal.png"}, "linescores": [{"value": 7.0, "displayValue": "7", "period": 1}, {"value": 7.0, "displayValue": "7", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]},
          {"homeAway": "away", "winner": false, "score": "17", "team": {"id": "30", "abbreviation": "JAX", "displayName": "Jacksonville Jaguars", "logo": "https://example.com/jax.png"}, "linescores": [{"value": 0.0, "displayValue": "0", "period": 1}, {"value": 10.0, "displayValue": "10", "period": 2}, {"value": 0.0, "displayValue": "0", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]}
        ]
      }]
    },
    {
      "id": "401000002",
      "date": "2026-11-22T18:00Z",
      "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
      "competitions": [{
        "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
        "venue": {"id": "11", "fullName": "Mercedes-Benz Stadium", "indoor": true},
        "competitors": [
          {"homeAway": "home", "winner": true, "score": "28", "team": {"id": "1", "abbreviation": "ATL", "displayName": "Atlanta Falcons", "logo": "https://example.com/atl.png"}, "linescores": [{"value": 7.0, "displayValue": "7", "period": 1}, {"value": 7.0, "displayValue": "7", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 11.0, "displayValue": "11", "period": 4}]},
          {"homeAway": "away", "winner": false, "score": "20", "team": {"id": "4", "abbreviation": "CIN", "displayName": "Cincinnati Bengals", "logo": "https://example.com/cin.png"}, "linescores": [{"value": 3.0, "displayValue": "3", "period": 1}, {"value": 10.0, "displayValue": "10", "period": 2}, {"value": 7.0, "displayValue": "7", "period": 3}, {"value": 0.0, "displayValue": "0", "period": 4}]}
        ]
      }]
    },
    {
      "id": "401000003",
      "date": "2026-11-23T01:20Z",
      "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
      "competitions": [{
        "venue": {"id": "12", "fullName": "Soldier Field", "indoor": false},
        "competitors": [
          {"homeAway": "home", "winner": true, "score": "31", "team": {"id": "3", "abbreviation": "CHI", "displayName": "Chicago Bears", "logo": "https://example.com/chi.png"}, "linescores": [{"value": 7.0, "displayValue": "7", "period": 1}, {"value": 10.0, "displayValue": "10", "period": 2}, {"value": 7.0, "displayValue": "7", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]},
          {"homeAway": "away", "winner": false, "score": "27", "team": {"id": "27", "abbreviation": "TB", "displayName": "Tampa Bay Buccaneers", "logo": "https://example.com/tb.png"}, "linescores": [{"value": 10.0, "displayValue": "10", "period": 1}, {"value": 7.0, "displayValue": "7", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]}
        ]
      }]
    },
    {
      "id": "401000004",
      "date": "2026-11-24T01:15Z",
      "status": {"clock": 0.0, "displayClock": "0:00", "period": 4, "type": {"id": "3", "name": "STATUS_FINAL", "state": "post", "completed": true, "description": "Final", "detail": "Final", "shortDetail": "Final"}},
      "competitions": [{
        "venue": {"id": "13", "fullName": "U.S. Bank Stadium", "indoor": true},
        "competitors": [
          {"homeAway": "home", "winner": false, "score": "20", "team": {"id": "16", "abbreviation": "MIN", "displayName": "Minnesota Vikings", "logo": "https://example.com/min.png"}, "linescores": [{"value": 3.0, "displayValue": "3", "period": 1}, {"value": 7.0, "displayValue": "7", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]},
          {"homeAway": "away", "winner": true, "score": "30", "team": {"id": "2", "abbreviation": "BUF", "displayName": "Buffalo Bills", "logo": "https://example.com/buf.png"}, "linescores": [{"value": 10.0, "displayValue": "10", "period": 1}, {"value": 10.0, "displayValue": "10", "period": 2}, {"value": 3.0, "displayValue": "3", "period": 3}, {"value": 7.0, "displayValue": "7", "period": 4}]}
        ]
      }]
    }
  ]
}`))
}
