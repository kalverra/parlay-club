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
		GroupBy:  board.GroupByGrade,
		Category: board.CategoryLines,
		Team:     "BUF",
		Window:   board.WindowSundayEarly,
		RiskMode: board.RiskLongshot,
		Sort:     board.SortHit,
		GameID:   "2026-wk9-buf-kc",
		Now:      now,
		Eligible: true,
	}

	// URL -> state round trip.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, want.PageURL(42), nil)
	gotURL := parsePickState(req, slip, now)
	assert.Equal(t, want, gotURL)

	// Hidden fields -> posted form -> state round trip.
	form := url.Values{}
	for _, field := range want.HiddenFields() {
		assert.NotEqual(t, "q", field.Name, "retired search stays outside #pick-state")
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
	assert.Equal(t, want, gotPost)

	// A legacy ?q= parameter is ignored and left out of URLs.
	legacyReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/42/pick?q=allen", nil)
	legacy := parsePickState(legacyReq, slip, now)
	assert.Empty(t, legacy.Q, "legacy q must not filter the pick board")
	assert.NotContains(t, legacy.PageURL(42), "q=")

	// Named changes.
	assert.Empty(t, want.OpenGame("other-game").Team)
	assert.Equal(t, "BUF", want.OpenGame(want.GameID).Team)

	back := want.Back()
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

func TestPickStateIgnoresSignalParam(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	slip := db.Slip{Mode: db.SlipModeCoOp}

	for _, raw := range []string{"ev", "good_price", "promising", "bogus"} {
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/42/pick?sig="+raw+"&game=g1",
			nil,
		)
		state := parsePickState(req, slip, now)
		assert.Equal(t, "g1", state.GameID)
		assert.NotContains(t, state.PageURL(42), "sig=", "the board drops the retired signal param")
		for _, field := range state.HiddenFields() {
			assert.NotEqual(t, "sig", field.Name, "the board no longer carries sig in state")
		}
	}
}

func TestPickStateBoostRoundTripAndValidation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	slip := db.Slip{Mode: db.SlipModeCoOp}

	// Default state omits all boost params from PageURL.
	base := pickState{Now: now}
	assert.Equal(t, "/slips/42/pick", base.PageURL(42))

	want := pickState{
		Window:   board.WindowSundayEarly,
		GameID:   "2026-wk9-buf-kc",
		RiskMode: board.RiskBalanced,
		Now:      now,
		Boost: board.BoostGoal{
			Book:           "draftkings",
			BoostPct:       25,
			Type:           board.BoostSGPPlus,
			MinLegs:        3,
			MinCombinedOdd: 300,
			MinLegOdd:      -200,
			RequiredGameID: "2026-wk9-buf-kc",
		},
	}

	pageURL := want.PageURL(42)
	assert.Contains(t, pageURL, "bb=draftkings")
	assert.Contains(t, pageURL, "bp=25")
	assert.Contains(t, pageURL, "bt=sgp_plus")
	assert.Contains(t, pageURL, "bl=3")
	assert.Contains(t, pageURL, "bo=300")
	assert.Contains(t, pageURL, "blo=-200")
	assert.Contains(t, pageURL, "bg=2026-wk9-buf-kc")

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, pageURL, nil)
	assert.Equal(t, want, parsePickState(req, slip, now))

	// HiddenFields carries boost params; NonBoostHiddenFields excludes them.
	form := url.Values{}
	for _, field := range want.HiddenFields() {
		form.Set(field.Name, field.Value)
	}
	assert.Equal(t, "draftkings", form.Get("bb"))
	assert.Equal(t, "sgp_plus", form.Get("bt"))
	for _, field := range want.NonBoostHiddenFields() {
		assert.NotEqual(t, "q", field.Name)
		assert.NotEqual(t, "bb", field.Name)
		assert.NotEqual(t, "bp", field.Name)
		assert.NotEqual(t, "bt", field.Name)
		assert.NotEqual(t, "bl", field.Name)
		assert.NotEqual(t, "bo", field.Name)
		assert.NotEqual(t, "blo", field.Name)
		assert.NotEqual(t, "bg", field.Name)
	}

	// Back preserves Boost goal because it is slip-level.
	assert.Equal(t, want.Boost, want.Back().Boost)

	// Invalid values are dropped and out-of-range numbers are clamped.
	badReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/42/pick?bb=caesars&bp=999&bt=unknown&bl=50&bo=50&blo=-250000&bg=%20g1%20",
		nil,
	)
	gotBad := parsePickState(badReq, slip, now)
	assert.Empty(t, gotBad.Boost.Book)
	assert.InDelta(t, 500.0, gotBad.Boost.BoostPct, 1e-9)
	assert.Equal(t, board.BoostType(""), gotBad.Boost.Type)
	assert.Equal(t, 20, gotBad.Boost.MinLegs)
	assert.Equal(t, 0, gotBad.Boost.MinCombinedOdd)
	assert.Equal(t, -100000, gotBad.Boost.MinLegOdd)
	assert.Equal(t, "g1", gotBad.Boost.RequiredGameID)

	// WithBoost clears default type to empty so bt is omitted from URLs.
	anyBoost := want.WithBoost(board.BoostGoal{Book: "FanDuel", BoostPct: 30, Type: board.BoostAny})
	assert.Equal(t, "fanduel", anyBoost.Boost.Book)
	assert.Equal(t, board.BoostType(""), anyBoost.Boost.Type)
	assert.NotContains(t, anyBoost.PageURL(42), "bt=")
}
