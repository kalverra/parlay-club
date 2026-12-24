package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestRecordClosestPartsLoadSeparatelyFromMainPages(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	gameID := "g-web-closest"
	homeScore, awayScore := 24, 17
	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: kickoff, Status: db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	boxJSON := `{
		"header": {"competitions": [{"status": {"type": {"completed": true}}}]},
		"boxscore": {"players": [{
			"team": {"abbreviation": "BUF"},
			"statistics": [{
				"name": "passing",
				"keys": ["completions/passingAttempts", "passingYards", "passingTouchdowns", "interceptions"],
				"athletes": [{
					"athlete": {"id": "1", "displayName": "Josh Allen"},
					"stats": ["20/30", "253", "2", "1"]
				}]
			}]
		}]}
	}`
	require.NoError(t, f.store.SaveAPIResponse(ctx, archive.Record{
		Source: "espn", Key: db.ArchiveSummaryKey(gameID),
		Method: "GET", URL: "https://example.test/summary",
		Status: 200, FetchedAt: kickoff.Add(3 * time.Hour), Body: []byte(boxJSON),
	}))

	slip := seedWebGradedSlip(t, f, week.ID, "Closest Slip", parlay.Won, []db.Leg{
		{
			UserID: f.user.ID, GameID: &gameID, MarketType: "PASS_YDS",
			PlayerID: new("1"), PlayerName: new("Josh Allen"), Side: new("OVER"),
			Line: new(250.5), Odds: -110,
			Selection: "Josh Allen Over 250.5 Pass Yds", Result: parlay.Won,
		},
	})

	groupMain := httptest.NewRecorder()
	f.handler.ServeHTTP(
		groupMain,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, groupMain.Code)
	groupMainBody := html.UnescapeString(groupMain.Body.String())
	assert.Contains(t, groupMainBody, `hx-get="/record/parts/closest?season=2025"`)
	assert.NotContains(t, groupMainBody, `data-record-group-closest-result`)

	groupPart := getRecordPart(t, f, "/record/parts/closest?season=2025")
	require.Equal(t, http.StatusOK, groupPart.Code)
	groupBody := html.UnescapeString(groupPart.Body.String())
	assert.NotContains(t, groupBody, "<html")
	assert.Contains(t, groupBody, `data-record-group-closest`)
	assert.Contains(t, groupBody, `data-record-group-closest-result`)
	assert.Contains(t, groupBody, "Closest call")
	assert.Contains(t, groupBody, "Ada")
	assert.Contains(t, groupBody, "Josh Allen Over 250.5 Pass Yds")
	assert.Contains(t, groupBody, fmt.Sprintf(`href="/slips/%d"`, slip.ID))
	assert.NotContains(t, groupBody, `hx-get="/record/parts/closest`)

	memberMain := httptest.NewRecorder()
	f.handler.ServeHTTP(
		memberMain,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/record/members/%d?season=2025", f.user.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, memberMain.Code)
	memberMainBody := html.UnescapeString(memberMain.Body.String())
	assert.Contains(
		t,
		memberMainBody,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/closest?season=2025"`, f.user.ID),
	)

	memberPart := getRecordPart(
		t,
		f,
		fmt.Sprintf("/record/members/%d/parts/closest?season=2025", f.user.ID),
	)
	require.Equal(t, http.StatusOK, memberPart.Code)
	memberBody := html.UnescapeString(memberPart.Body.String())
	assert.NotContains(t, memberBody, "<html")
	assert.Contains(t, memberBody, `data-record-highlight="closest-calls"`)
	assert.Contains(t, memberBody, "Closest calls")
	assert.Contains(t, memberBody, "Josh Allen Over 250.5 Pass Yds")
	assert.Contains(t, memberBody, fmt.Sprintf(`href="/slips/%d"`, slip.ID))
	assert.NotContains(t, memberBody, `hx-get="/record/members/`)
}
