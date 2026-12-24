package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// TestMainPagesRecordPhaseTimings proves the Record Book, member, Recap,
// Live, Pick'em, and Research handlers report real database and render time.
func TestMainPagesRecordPhaseTimings(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	ctx := t.Context()

	graded, err := fixture.store.CreateSlip(
		ctx,
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Graded",
		db.SlateScopeFullWeek,
		1,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	leg, err := fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     graded.ID,
		UserID:     fixture.user.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetLegResult(ctx, leg.ID, parlay.Won, fixture.user.Name))
	require.NoError(t, fixture.store.SetSlipGrade(ctx, graded.ID, parlay.Won, db.SlipGraded))

	routes := []struct {
		label string
		path  string
	}{
		{"record book", "/record"},
		{"member", fmt.Sprintf("/record/members/%d", fixture.user.ID)},
		{"recap", "/recap"},
		{"live", "/live"},
		{"pickem", "/pickem"},
		{"research", "/research"},
	}

	for _, route := range routes {
		t.Run(route.label, func(t *testing.T) {
			t.Parallel()

			reqCtx, timings := webui.WithPhaseTimings(ctx)
			req := httptest.NewRequestWithContext(reqCtx, http.MethodGet, route.path, nil)
			rec := httptest.NewRecorder()
			start := time.Now()
			fixture.handler.ServeHTTP(rec, req)
			elapsed := time.Since(start)

			require.Equal(t, http.StatusOK, rec.Code, "%s: %s", route.label, rec.Body.String())
			assert.Greater(t, timings.DB(), time.Duration(0), "%s should record db_ms > 0", route.label)
			assert.Greater(t, timings.Render(), time.Duration(0), "%s should record render_ms > 0", route.label)
			assert.LessOrEqual(t, timings.DB(), elapsed, "%s db_ms should not exceed total request time", route.label)
			assert.LessOrEqual(
				t,
				timings.Render(),
				elapsed,
				"%s render_ms should not exceed total request time",
				route.label,
			)
		})
	}
}
