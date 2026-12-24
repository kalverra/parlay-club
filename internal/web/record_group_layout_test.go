package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func assertRecordPageOrder(t *testing.T, body string, markers ...string) {
	t.Helper()
	previous := -1
	for _, marker := range markers {
		index := strings.Index(body, marker)
		require.GreaterOrEqual(t, index, 0, "missing marker %q", marker)
		assert.Greater(t, index, previous, "marker %q should come after the previous section", marker)
		previous = index
	}
}

func TestGroupPageLayoutOrderCompactStandingsAndClosedSections(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	f.addQualifyingCoOpSlips(t)
	ctx := t.Context()

	// Give the 2025 Pick-Em slate enough picks for team highlights to render.
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)
	homeScore, awayScore := 24, 17
	for i := range 2 {
		gameID := fmt.Sprintf("pk-layout-%d", i)
		_, err = f.store.UpsertGame(ctx, db.Game{
			ID:        gameID,
			WeekID:    week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   time.Date(2025, 9, 14, 17+i, 0, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: &homeScore,
			AwayScore: &awayScore,
		})
		require.NoError(t, err)
		adaPick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, f.user.ID, "BUF", time.Now(),
		)
		require.NoError(t, pickErr)
		bobPick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, f.bob.ID, "KC", time.Now(),
		)
		require.NoError(t, pickErr)
		_, gradeErr := f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
			{ID: adaPick.ID, Result: parlay.Won},
			{ID: bobPick.ID, Result: parlay.Lost},
		})
		require.NoError(t, gradeErr)
	}

	cases := []struct {
		name         string
		path         string
		mode         string
		season       string
		modeLabel    string
		periodLabel  string
		historyPart  string
		historyKind  string
		hasReport    bool
		reportPart   string
		extraMarkers []string
	}{
		{
			name:        "coop-all-time",
			path:        "/record",
			modeLabel:   "Co-Op",
			periodLabel: "All time",
			historyPart: "/record/parts/history",
			historyKind: `data-record-history="coop"`,
			hasReport:   true,
			reportPart:  "/record/parts/report",
		},
		{
			name:        "coop-season",
			path:        "/record?season=2025",
			season:      "2025",
			modeLabel:   "Co-Op",
			periodLabel: "2025 season",
			historyPart: "/record/parts/history?season=2025",
			historyKind: `data-record-history="coop"`,
			hasReport:   true,
			reportPart:  "/record/parts/report?season=2025",
		},
		{
			name:        "versus-season",
			path:        "/record?mode=versus&season=2025",
			mode:        "versus",
			season:      "2025",
			modeLabel:   "Versus",
			periodLabel: "2025 season",
			historyPart: "/record/parts/history?mode=versus&season=2025",
			historyKind: `data-versus-slips`,
		},
		{
			name:        "pickem-season",
			path:        "/record?mode=pickem&season=2025",
			mode:        "pickem",
			season:      "2025",
			modeLabel:   "Pick-Em",
			periodLabel: "2025 season",
			historyPart: "/record/parts/history?mode=pickem&season=2025",
			historyKind: `data-pickem-weekly`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := f.get(t, tc.path)

			// Heading names the mode and period.
			assert.Contains(t, body, tc.modeLabel)
			assert.Contains(t, body, tc.periodLabel)

			markers := []string{
				`data-record-totals`,
				`data-record-standings`,
				`data-record-highlights`,
				`id="record-charts"`,
			}
			if tc.hasReport {
				markers = append(markers, `data-record-section="report"`)
			}
			markers = append(markers, `data-record-section="history"`)
			assertRecordPageOrder(t, body, markers...)

			// One compact standings row per member on phones, table from sm: up.
			assert.Contains(t, body, `data-record-standings-list`)
			assert.Contains(t, body, `data-record-standings-row`)
			assert.Contains(t, body, `class="ui-card divide-y divide-line overflow-hidden sm:hidden"`)
			assert.Contains(t, body, `class="hidden sm:block overflow-x-auto ui-card"`)

			// Report and history details start closed and load when opened.
			assert.NotContains(t, body, `<details class="ui-card" open`)
			assert.Contains(t, body, `data-record-lazy`)
			assert.Contains(t, body, `data-record-retry`)
			assert.Contains(t, body, "Try again")
			assert.Contains(t, body, `hx-get="`+tc.historyPart+`"`)
			if tc.hasReport {
				assert.Contains(t, body, `hx-get="`+tc.reportPart+`"`)
			} else {
				assert.NotContains(t, body, `data-record-section="report"`)
			}
			assert.NotContains(t, body, `data-match-log-row`)
			assert.NotContains(t, body, `data-versus-slips`)
			assert.NotContains(t, body, `data-pickem-weekly`)
			assert.NotContains(t, body, `data-transparency-section`)

			part := html.UnescapeString(
				getRecordPartFromHandler(t, f.handler, tc.historyPart).Body.String(),
			)
			assert.Contains(t, part, tc.historyKind)
		})
	}
}

func TestGroupHighlightCardsPickAcrossMembers(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	bestSlip := seedWebGradedSlip(t, f, week.ID, "Ada Bomb", parlay.Won, []db.Leg{
		{
			UserID: f.user.ID, MarketType: "ML", Team: new("BUF"),
			Odds: 300, Selection: "BUF ML", Result: parlay.Won,
		},
	})
	beatSlip := seedWebGradedSlip(t, f, week.ID, "Bob Heartbreak", parlay.Lost, []db.Leg{
		{
			UserID: f.user.ID, MarketType: "ML", Team: new("MIA"),
			Odds: -110, Selection: "MIA ML", Result: parlay.Lost,
		},
	})
	base := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, beatSlip.ID, base.Add(time.Hour),
		[]db.LiveProbSeriesSample{
			{PreGameProb: 0.45, AnchorAt: base, Prob: 0.9, State: "LIVE", ClockLabel: "Q4 2:00"},
		}))

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-record-highlight="best-bet"`)
	assert.Contains(t, body, `data-record-highlight="worst-beat"`)
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d"`, bestSlip.ID))
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d"`, beatSlip.ID))
	assert.Contains(t, body, "Ada Bomb")
	assert.Contains(t, body, "Bob Heartbreak")
	assert.Contains(t, body, "Peaked at 90% live")
	assert.Contains(t, body, "Ada")
}

func TestGroupWorstBeatNamesTheOwnerOfTheMissedLeg(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	bea, err := f.store.CreateUserWithIdentity(ctx, "Bea", "bea@example.com", "google-bea", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bea.ID, f.group.InviteToken)
	require.NoError(t, err)
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	seedWebGradedSlip(t, f, week.ID, "Near Miss", parlay.Lost, []db.Leg{
		{
			UserID: f.user.ID, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
		{
			UserID: bea.ID, MarketType: "ML", Team: new("MIA"),
			Odds: -110, Selection: "MIA ML", Result: parlay.Lost,
		},
	})

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	start := strings.Index(body, `data-record-worst-beat`)
	require.NotEqual(t, -1, start)
	card := body[start:]
	card, _, found := strings.Cut(card, "</a>")
	require.True(t, found)
	assert.Contains(t, card, "Bea ·")
	assert.NotContains(t, card, "Ada")
}
