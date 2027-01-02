package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestSlipRedesignAccordionAndDePilledHeader(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		lockSlip bool
		wantEdit bool
	}{
		{
			name:     "open slip uses collapsible leg drawer and keeps hit chance visible",
			lockSlip: false,
			wantEdit: true,
		},
		{
			name:     "locked slip uses collapsible leg drawer and keeps hit chance visible",
			lockSlip: true,
			wantEdit: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newSlipFixture(t, 2)
			game, err := f.store.UpsertGame(t.Context(), db.Game{
				ID:        "g-redesign-1",
				WeekID:    f.week.ID,
				HomeTeam:  "KC",
				AwayTeam:  "BUF",
				Kickoff:   time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second),
				Status:    db.GameScheduled,
				UpdatedAt: time.Now().UTC(),
			})
			require.NoError(t, err)

			leg1, err := f.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     f.slip.ID,
				UserID:     f.user.ID,
				GameID:     &game.ID,
				MarketType: "SPREAD",
				Selection:  "KC -3.5",
				Line:       new(-3.5),
				Odds:       -115,
			})
			require.NoError(t, err)
			_, err = f.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     f.slip.ID,
				UserID:     f.user.ID,
				GameID:     &game.ID,
				MarketType: "REC",
				Selection:  "Rachaad White Under 0.5 Receptions",
				PlayerName: new("Rachaad White"),
				Side:       new("UNDER"),
				Line:       new(0.5),
				Odds:       152,
			})
			require.NoError(t, err)

			if tc.lockSlip {
				lockReq := httptest.NewRequestWithContext(
					t.Context(),
					http.MethodPost,
					fmt.Sprintf("/slips/%d/finalize", f.slip.ID),
					nil,
				)
				lockRec := httptest.NewRecorder()
				f.handler.ServeHTTP(lockRec, lockReq)
				require.Equal(t, http.StatusOK, lockRec.Code)
			}

			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d", f.slip.ID),
				nil,
			)
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)

			body := rec.Body.String()
			assert.Contains(t, body, fmt.Sprintf(`id="slip-leg-%d"`, leg1.ID))
			assert.Contains(t, body, `data-leg-accordion`)
			assert.Contains(t, body, `data-leg-summary-chance`)
			assert.Contains(t, body, `data-leg-drawer`)
			assert.Contains(t, body, `data-book-cut=`)
			assert.Contains(t, body, `data-pacing`)
			assert.NotContains(
				t,
				body,
				`rounded-full border border-line-strong bg-surface-2 px-2 py-0.5 text-xs font-medium text-surface-2-ink`,
				"book cut and pacing should not render as heavy bordered pills",
			)

			// Expanded drawer should not duplicate the raw price or bare hit-chance pill
			// already shown in the summary.
			drawerIdx := strings.Index(body, `data-leg-drawer`)
			require.NotEqual(t, -1, drawerIdx)
			drawerEnd := strings.Index(body[drawerIdx:], `</details>`)
			require.NotEqual(t, -1, drawerEnd)
			drawerHTML := body[drawerIdx : drawerIdx+drawerEnd]
			assert.NotContains(t, drawerHTML, `data-price-chance`, "drawer should not repeat the summary price")
			assert.NotContains(
				t,
				drawerHTML,
				`ui-badge ui-badge--pill chance-`,
				"drawer should not repeat a bare chance pill",
			)
			assert.Contains(
				t,
				drawerHTML,
				`Odds breakdown`,
				"drawer should expose chance receipt without repeating % pill",
			)
			assert.Contains(
				t,
				body,
				`data-compounding-compact`,
				"compounding staircase should use compact horizontal column layout",
			)

			if tc.wantEdit {
				assert.Contains(t, body, `data-track="edit-leg"`)
				assert.Contains(t, body, `data-track="delete-leg"`)
			}
		})
	}
}
