package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestPickStateRoundTrip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	slip := db.Slip{
		Mode:  db.SlipModeVersus,
		Rules: db.VersusRules{ChanceRule: db.ChanceRulePerLeg},
	}
	want := pickState{
		Q:        "allen",
		GroupBy:  board.GroupByGrade,
		Category: board.CategoryLines,
		Team:     "BUF",
		Window:   board.WindowSundayEarly,
		Sort:     board.SortHit,
		GameID:   "2026-wk9-buf-kc",
		Now:      now,
		Eligible: true,
	}

	// URL -> state round trip.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, want.PageURL(42), nil)
	gotURL := parsePickState(req, slip, now)
	assert.Equal(t, want, gotURL)

	// Hidden fields -> posted form -> state round trip (q stays outside HiddenFields).
	form := url.Values{}
	for _, field := range want.HiddenFields() {
		assert.NotEqual(t, "q", field.Name, "q must stay outside #pick-state")
		form.Set(field.Name, field.Value)
	}
	postReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/42/legs",
		strings.NewReader(form.Encode()),
	)
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, postReq.ParseForm())
	gotPost := parsePickState(postReq, slip, now)
	wantNoQ := want
	wantNoQ.Q = ""
	assert.Equal(t, wantNoQ, gotPost)

	// Named changes.
	assert.Empty(t, want.OpenGame("other-game").Team)
	assert.Equal(t, "BUF", want.OpenGame(want.GameID).Team)

	back := want.Back()
	assert.Equal(t, "allen", back.Q)
	assert.Equal(t, board.WindowSundayEarly, back.Window)
	assert.True(t, back.Eligible)
	assert.Empty(t, back.GameID)
	assert.Empty(t, back.GroupBy)
	assert.Empty(t, back.Category)
	assert.Empty(t, back.Team)
	assert.Empty(t, back.Sort)

	slate := want.ForSlate()
	assert.Empty(t, slate.Team)
	assert.False(t, slate.Eligible)
	assert.Equal(t, want.GameID, slate.GameID)

	// Non-eligible slip clears eligible on parse.
	coop := db.Slip{Mode: db.SlipModeCoOp}
	assert.False(t, parsePickState(req, coop, now).Eligible)
}
