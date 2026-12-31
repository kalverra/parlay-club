package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func getRecordPart(t *testing.T, f *slipFixture, path string) *httptest.ResponseRecorder {
	t.Helper()
	return getRecordPartFromHandler(t, f.handler, path)
}

func getRecordPartFromHandler(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

var tagLabelPattern = regexp.MustCompile(`data-tag-label="([^"]+)"`)

func tagLabels(body string) map[string]bool {
	labels := make(map[string]bool)
	for _, match := range tagLabelPattern.FindAllStringSubmatch(body, -1) {
		labels[match[1]] = true
	}
	return labels
}

// seedReplayTagSlip gives Ada five winning fair-price legs on one 2025 slip:
// Heater comes from results alone, while Film Room God needs replay grades.
func seedReplayTagSlip(t *testing.T, f *slipFixture) {
	t.Helper()
	ctx := t.Context()
	wk, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:       "g-parts-2025",
		WeekID:   wk.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  kickoff,
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)
	linesBody := `[
		{
			"id": "g-parts-2025",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "h2h",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110},
							{"name": "Miami Dolphins", "price": -110}
						]
					}]
				}
			]
		}
	]`
	require.NoError(t, f.store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(linesBody),
	}))

	slip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk.ID, nil, "Replay Tags", db.SlateScopeFullWeek, 5, []int64{f.user.ID},
	)
	require.NoError(t, err)
	for i := range 5 {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     f.user.ID,
			GameID:     new("g-parts-2025"),
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  fmt.Sprintf("BUF ML %d", i+1),
			Odds:       -110,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
}

func TestRecordBookColdCacheNeverReplaysAndGradedFillsTags(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	seedReplayTagSlip(t, f)
	adaID := f.user.ID

	// Cold main page: non-replay tags show, replay-dependent grades stay out,
	// and the cache remains untouched.
	cold := httptest.NewRecorder()
	f.handler.ServeHTTP(
		cold,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, cold.Code)
	coldBody := html.UnescapeString(cold.Body.String())
	assert.Contains(t, coldBody, `data-tag-label="Heater"`)
	assert.NotContains(t, coldBody, `data-tag-label="Film Room God"`)
	assert.NotContains(t, coldBody, "data-transparency-section")
	assert.Contains(t, coldBody, `hx-get="/record/parts/graded?season=2025"`)
	_, cached := f.replayCache.GetCached(f.group.ID, 2025)
	assert.False(t, cached, "GET /record must not replay grades")

	// The graded part runs replay and returns the standings with every tag,
	// and its response does not trigger another reload.
	graded := getRecordPart(t, f, "/record/parts/graded?season=2025")
	require.Equal(t, http.StatusOK, graded.Code)
	gradedBody := html.UnescapeString(graded.Body.String())
	assert.NotContains(t, gradedBody, "<html")
	assert.Contains(t, gradedBody, `data-tag-label="Film Room God"`)
	assert.NotContains(t, gradedBody, `hx-get="/record/parts/graded`)
	_, cached = f.replayCache.GetCached(f.group.ID, 2025)
	assert.True(t, cached, "graded part should warm the replay cache")

	warm := httptest.NewRecorder()
	f.handler.ServeHTTP(
		warm,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, warm.Code)
	warmBody := html.UnescapeString(warm.Body.String())
	assert.Equal(t, tagLabels(warmBody), tagLabels(gradedBody), "graded tags should match the warm page")

	// The member page follows the same cold-cache contract.
	f.replayCache.InvalidateAll()
	memberCold := httptest.NewRecorder()
	f.handler.ServeHTTP(
		memberCold,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/record/members/%d?season=2025", adaID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, memberCold.Code)
	memberColdBody := html.UnescapeString(memberCold.Body.String())
	assert.Contains(t, memberColdBody, `data-tag-label="Heater"`)
	assert.NotContains(t, memberColdBody, `data-tag-label="Film Room God"`)
	assert.Contains(
		t,
		memberColdBody,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/graded?season=2025"`, adaID),
	)
	_, cached = f.replayCache.GetCached(f.group.ID, 2025)
	assert.False(t, cached, "member main page must not replay grades")

	memberGraded := getRecordPart(
		t,
		f,
		fmt.Sprintf("/record/members/%d/parts/graded?season=2025", adaID),
	)
	require.Equal(t, http.StatusOK, memberGraded.Code)
	memberGradedBody := html.UnescapeString(memberGraded.Body.String())
	assert.Contains(t, memberGradedBody, `data-tag-label="Film Room God"`)
	assert.NotContains(t, memberGradedBody, `hx-get="/record/members/`)
}

func TestRecordPartReportLoadsReplayGrades(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	seedReplayTagSlip(t, f)

	rec := getRecordPart(t, f, "/record/parts/report?season=2025")
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.NotContains(t, body, "<html")
	assert.Contains(t, body, `data-transparency-section`)
	assert.Contains(t, body, "By book’s cut")
	assert.Contains(t, body, "under $10")
	assert.Contains(t, body, "By Price tag")
	assert.Contains(t, body, "Fair Price")
	assert.Contains(t, body, "5 legs (5-0)")
	_, cached := f.replayCache.GetCached(f.group.ID, 2025)
	assert.True(t, cached)
}

func TestRecordPartsPrivacyRoutingAndRedirects(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	outsider, err := f.store.CreateUserWithIdentity(
		ctx, "Outsider", "outsider-parts@example.com", "google-outsider-parts", "",
	)
	require.NoError(t, err)
	_, err = f.store.Create(ctx, outsider.ID, "Other Crew")
	require.NoError(t, err)

	// Valid parts render fragments for the active group and member in every mode.
	for _, mode := range []string{"", "versus", "pickem"} {
		query := "?season=2025"
		if mode != "" {
			query = "?mode=" + mode + "&season=2025"
		}
		for _, part := range []string{"graded", "closest", "report", "history"} {
			rec := getRecordPart(t, f, "/record/parts/"+part+query)
			assert.Equal(t, http.StatusOK, rec.Code, "group %s %s", mode, part)
			assert.NotContains(t, rec.Body.String(), "<html")
		}
		for _, part := range []string{"graded", "closest", "history"} {
			rec := getRecordPart(
				t,
				f,
				fmt.Sprintf("/record/members/%d/parts/%s%s", f.user.ID, part, query),
			)
			assert.Equal(t, http.StatusOK, rec.Code, "member %s %s", mode, part)
			assert.NotContains(t, rec.Body.String(), "<html")
		}
	}

	// Unknown parts and the member-only report part answer 404.
	for _, path := range []string{
		"/record/parts/bogus",

		"/record/parts/bogus?mode=versus",
		fmt.Sprintf("/record/members/%d/parts/report?season=2025", f.user.ID),
		fmt.Sprintf("/record/members/%d/parts/bogus", f.user.ID),
	} {
		rec := getRecordPart(t, f, path)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
	}

	// Every part answers 404 for a member outside the active group, in every mode.
	for _, mode := range []string{"", "versus", "pickem"} {
		query := ""
		if mode != "" {
			query = "?mode=" + mode
		}
		for _, part := range []string{"graded", "closest", "report", "history"} {
			rec := getRecordPart(
				t,
				f,
				fmt.Sprintf("/record/members/%d/parts/%s%s", outsider.ID, part, query),
			)
			assert.Equal(t, http.StatusNotFound, rec.Code, "outsider %s %s", mode, part)
		}
	}

	// Invalid ids, seasons, and offsets answer 400.
	badID := getRecordPart(t, f, "/record/members/abc/parts/graded")
	assert.Equal(t, http.StatusBadRequest, badID.Code)
	badSeason := getRecordPart(t, f, "/record/parts/graded?season=abc")
	assert.Equal(t, http.StatusBadRequest, badSeason.Code)
	badOffset := getRecordPart(t, f, "/record/parts/history?offset=-1")
	assert.Equal(t, http.StatusBadRequest, badOffset.Code)

	// A plain visit without HTMX redirects to the full page with mode and season.
	groupRedirect := httptest.NewRecorder()
	f.handler.ServeHTTP(
		groupRedirect,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/record/parts/graded?mode=versus&season=2025",
			nil,
		),
	)
	assert.Equal(t, http.StatusSeeOther, groupRedirect.Code)
	assert.Equal(t, "/record?mode=versus&season=2025", groupRedirect.Header().Get("Location"))

	memberRedirect := httptest.NewRecorder()
	f.handler.ServeHTTP(
		memberRedirect,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/record/members/%d/parts/history?season=2025", f.user.ID),
			nil,
		),
	)
	assert.Equal(t, http.StatusSeeOther, memberRedirect.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/record/members/%d?season=2025", f.user.ID),
		memberRedirect.Header().Get("Location"),
	)
}

func TestRecordHistoryPartShowsTwentyFiveRowsAndOffset(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	wk, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	for i := range 30 {
		slip, slipErr := f.store.CreateSlip(
			ctx, f.group.ID, wk.ID, nil, fmt.Sprintf("History %02d", i),
			db.SlateScopeFullWeek, 1, []int64{f.user.ID},
		)
		require.NoError(t, slipErr)
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: f.user.ID, MarketType: "ML",
			Selection: fmt.Sprintf("History pick %02d", i), Odds: -110,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, f.user.Name))
		require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
	}

	groupFirst := getRecordPart(t, f, "/record/parts/history?season=2025")
	require.Equal(t, http.StatusOK, groupFirst.Code)
	groupFirstBody := html.UnescapeString(groupFirst.Body.String())
	assert.Equal(t, 25, strings.Count(groupFirstBody, "data-match-log-row"))
	assert.Contains(t, groupFirstBody, "Show more")
	assert.Contains(t, groupFirstBody, "offset=25")
	assert.Contains(t, groupFirstBody, "season=2025")

	groupNext := getRecordPart(t, f, "/record/parts/history?offset=25&season=2025")
	require.Equal(t, http.StatusOK, groupNext.Code)
	groupNextBody := html.UnescapeString(groupNext.Body.String())
	assert.Equal(t, 5, strings.Count(groupNextBody, "data-match-log-row"))
	assert.NotContains(t, groupNextBody, "Show more")
	assert.Contains(t, groupNextBody, `hx-swap-oob="outerHTML"`)

	memberFirst := getRecordPart(
		t,
		f,
		fmt.Sprintf("/record/members/%d/parts/history?season=2025", f.user.ID),
	)
	require.Equal(t, http.StatusOK, memberFirst.Code)
	memberFirstBody := html.UnescapeString(memberFirst.Body.String())
	assert.Equal(t, 25, strings.Count(memberFirstBody, `href="/slips/`))
	assert.Contains(t, memberFirstBody, "Show more")
	assert.Contains(t, memberFirstBody, "offset=25")
	assert.Contains(
		t,
		memberFirstBody,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/history?offset=25&season=2025"`, f.user.ID),
	)

	memberNext := getRecordPart(
		t,
		f,
		fmt.Sprintf("/record/members/%d/parts/history?offset=25&season=2025", f.user.ID),
	)
	require.Equal(t, http.StatusOK, memberNext.Code)
	memberNextBody := html.UnescapeString(memberNext.Body.String())
	assert.Equal(t, 5, strings.Count(memberNextBody, `href="/slips/`))
	assert.NotContains(t, memberNextBody, "Show more")
}
