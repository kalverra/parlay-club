package web_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

type modeWebFixture struct {
	handler http.Handler
	store   *db.Store
	ada     db.User
	ben     db.User
	group   db.Group
	week    db.Week
	game    db.Game
	now     time.Time
}

func newModeWebFixture(t *testing.T, withSecondMember bool) *modeWebFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	ada, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(t.Context(), "Ben", "ben@example.com", "google-ben", "")
	require.NoError(t, err)

	group, err := store.Create(t.Context(), ada.ID, "Modes Club")
	require.NoError(t, err)
	if withSecondMember {
		_, err = store.JoinByToken(t.Context(), ben.ID, group.InviteToken)
		require.NoError(t, err)
	}

	now := time.Date(2026, 11, 5, 16, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game := db.Game{
		ID:       "2026-wk9-buf-kc",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	}
	_, err = store.UpsertGame(t.Context(), game)
	require.NoError(t, err)

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	svc := slips.New(store, hub, func() time.Time { return now })
	stream := live.NewStream(hub, func(int64) bool { return false })

	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) { return ada, true },
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) { return group, true },
		Store:     store,
		Slips:     svc,
		Stream:    stream,
		Now:       func() time.Time { return now },
	})

	return &modeWebFixture{
		handler: handler,
		store:   store,
		ada:     ada,
		ben:     ben,
		group:   group,
		week:    week,
		game:    game,
		now:     now,
	}
}

func TestNewSlipFormVersusVisibility(t *testing.T) {
	t.Parallel()

	t.Run("solo group hides Versus toggle and rules panel", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, false)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, `data-slip-play-mode-btn="versus"`)
		assert.NotContains(t, body, `data-slip-versus-panel`)
	})

	t.Run("multi-person group shows Versus toggle and rule presets", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new?slip_mode=versus", nil)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-slip-play-mode-btn="coop"`)
		assert.Contains(t, body, `data-slip-play-mode-btn="versus"`)
		assert.Contains(t, body, `data-slip-versus-panel`)
		assert.Contains(t, body, "Coin-Flip Duel")
		assert.Contains(t, body, "No Heavy Chalk")
		assert.Contains(t, body, "Longshot Shootout")
		assert.Contains(t, body, `name="chance_rule"`)
		assert.Contains(t, body, `name="chance_min_pct"`)
		assert.Contains(t, body, `name="chance_max_pct"`)
	})
}

func modeTileMarkup(t *testing.T, body, mode string) string {
	t.Helper()
	marker := `data-slip-play-mode-btn="` + mode + `"`
	start := strings.Index(body, marker)
	require.NotEqual(t, -1, start, "missing %s mode tile", mode)
	end := strings.Index(body[start:], "</button>")
	require.NotEqual(t, -1, end, "unterminated %s mode tile", mode)
	return body[start : start+end]
}

func versusPanelHidden(t *testing.T, body string) bool {
	t.Helper()
	marker := strings.Index(body, "data-slip-versus-panel")
	require.NotEqual(t, -1, marker)
	start := strings.LastIndex(body[:marker], "<fieldset")
	require.NotEqual(t, -1, start)
	return strings.Contains(body[start:marker], " hidden")
}

func TestNewSlipModeTiles(t *testing.T) {
	t.Parallel()

	t.Run("multi-person group renders arcade tiles with Co-Op selected", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		coop := modeTileMarkup(t, body, "coop")
		assert.Contains(t, coop, `class="ui-mode-tile"`)
		assert.Contains(t, coop, `data-mode-tile="coop"`)
		assert.Contains(t, coop, `aria-pressed="true"`)
		assert.Contains(t, coop, `>CO-OP</span>`)
		assert.Contains(t, coop, "Shared parlay. Win or bust together.")
		assert.Contains(t, coop, `&#9679;+&#9679;+&#9679; &#8594; 1`)
		assert.Contains(t, coop, `<span class="sr-only">Co-Op mode</span>`)
		assert.Contains(t, coop, `<svg`)

		versus := modeTileMarkup(t, body, "versus")
		assert.Contains(t, versus, `class="ui-mode-tile"`)
		assert.Contains(t, versus, `data-mode-tile="versus"`)
		assert.Contains(t, versus, `aria-pressed="false"`)
		assert.Contains(t, versus, `>VERSUS</span>`)
		assert.Contains(t, versus, "Every player vs each other &amp; The House.")
		assert.Contains(t, versus, `&#9679; vs &#9679;`)
		assert.Contains(t, versus, `<span class="sr-only">Versus mode</span>`)
		assert.Contains(t, versus, `<svg`)

		assert.True(t, versusPanelHidden(t, body), "Versus rules start collapsed")
	})

	t.Run("slip_mode=versus selects the Versus tile and reveals rules", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new?slip_mode=versus", nil)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Contains(t, modeTileMarkup(t, body, "coop"), `aria-pressed="false"`)
		assert.Contains(t, modeTileMarkup(t, body, "versus"), `aria-pressed="true"`)
		assert.False(t, versusPanelHidden(t, body), "Versus rules show when Versus is selected")
	})

	t.Run("solo group hides arcade mode tiles", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, false)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, "ui-mode-tile")
		assert.NotContains(t, body, `data-mode-tile`)
	})
}

func TestSlipPlayModeJSDrivesTilesWithAriaPressed(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	start := strings.Index(script, `const playModeBtn = target.closest("[data-slip-play-mode-btn]")`)
	require.NotEqual(t, -1, start)
	end := strings.Index(script[start:], `const presetBtn = target.closest("[data-versus-preset-btn]")`)
	require.NotEqual(t, -1, end)
	handler := script[start : start+end]

	assert.Contains(t, handler, "input.value = slipMode")
	assert.Contains(t, handler, `btn.setAttribute("aria-pressed", active ? "true" : "false")`)
	assert.Contains(t, handler, "versusPanel.hidden = slipMode !== \"versus\"")
	assert.NotContains(t, handler, "classList", "tile styling comes from CSS [aria-pressed], not JS toggles")
	assert.NotContains(t, handler, "bg-accent")
	assert.NotContains(t, handler, "text-accent-ink")
	assert.NotContains(t, handler, "text-ink-muted")
}

func TestCreateSlipVersusModesAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("creates one-off Versus slip with per_leg bounds", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		form := url.Values{
			"mode":            {"one_off"},
			"slip_mode":       {"versus"},
			"name":            {"Coin Flip Duel"},
			"week_id":         {strconv.FormatInt(f.week.ID, 10)},
			"legs_per_member": {"3"},
			"chance_rule":     {"per_leg"},
			"chance_min_pct":  {"40"},
			"chance_max_pct":  {"60"},
			"game_id":         {f.game.ID},
			"member_id":       {strconv.FormatInt(f.ada.ID, 10), strconv.FormatInt(f.ben.ID, 10)},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/slips", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusSeeOther, rec.Code)
		list, err := f.store.SlipsForWeek(t.Context(), f.group.ID, f.week.ID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, db.SlipModeVersus, list[0].Mode)
		assert.Equal(t, db.ChanceRulePerLeg, list[0].Rules.ChanceRule)
		require.NotNil(t, list[0].Rules.MinPct)
		require.NotNil(t, list[0].Rules.MaxPct)
		assert.Equal(t, 40, *list[0].Rules.MinPct)
		assert.Equal(t, 60, *list[0].Rules.MaxPct)
	})

	t.Run("creates recurring Versus schedule and copies rules to ensured slip", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		form := url.Values{
			"mode":            {"recurring"},
			"slip_mode":       {"versus"},
			"name":            {"Weekly Longshot"},
			"slate_scope":     {"sunday_main"},
			"legs_per_member": {"2"},
			"chance_rule":     {"ticket"},
			"chance_min_pct":  {"5"},
			"chance_max_pct":  {"20"},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/slips", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusSeeOther, rec.Code)
		scheds, err := f.store.GroupSlipSchedules(t.Context(), f.group.ID)
		require.NoError(t, err)
		var found *db.GroupSlipSchedule
		for i := range scheds {
			if scheds[i].Name == "Weekly Longshot" {
				found = &scheds[i]
			}
		}
		require.NotNil(t, found)
		assert.Equal(t, db.SlipModeVersus, found.Mode)
		assert.Equal(t, db.ChanceRuleTicket, found.Rules.ChanceRule)
		require.NotNil(t, found.Rules.MinPct)
		assert.Equal(t, 5, *found.Rules.MinPct)
		require.NotNil(t, found.Rules.MaxPct)
		assert.Equal(t, 20, *found.Rules.MaxPct)

		weekSlips, err := f.store.SlipsForWeek(t.Context(), f.group.ID, f.week.ID)
		require.NoError(t, err)
		var ensured *db.Slip
		for i := range weekSlips {
			if weekSlips[i].ScheduleID != nil && *weekSlips[i].ScheduleID == found.ID {
				ensured = &weekSlips[i]
			}
		}
		require.NotNil(t, ensured)
		assert.Equal(t, db.SlipModeVersus, ensured.Mode)
		assert.Equal(t, db.ChanceRuleTicket, ensured.Rules.ChanceRule)
	})

	t.Run("rejects Versus slip in solo group", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, false)
		form := url.Values{
			"mode":            {"one_off"},
			"slip_mode":       {"versus"},
			"name":            {"Solo Versus"},
			"week_id":         {strconv.FormatInt(f.week.ID, 10)},
			"legs_per_member": {"2"},
			"game_id":         {f.game.ID},
			"member_id":       {strconv.FormatInt(f.ada.ID, 10)},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/slips", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "two members")
	})

	t.Run("rejects inverted Versus chance bounds", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		form := url.Values{
			"mode":            {"one_off"},
			"slip_mode":       {"versus"},
			"name":            {"Bad Bounds"},
			"week_id":         {strconv.FormatInt(f.week.ID, 10)},
			"legs_per_member": {"2"},
			"chance_rule":     {"per_leg"},
			"chance_min_pct":  {"70"},
			"chance_max_pct":  {"30"},
			"game_id":         {f.game.ID},
			"member_id":       {strconv.FormatInt(f.ada.ID, 10), strconv.FormatInt(f.ben.ID, 10)},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/slips", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "invalid hit chance bounds")
	})
}

func TestScheduleVersusAPIAndPreserveOnPatch(t *testing.T) {
	t.Parallel()

	t.Run("solo group cannot create Versus schedule", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, false)
		payload := `{"name":"Solo V","slate_scope":"sunday_main","legs_per_member":2,"mode":"versus"}`
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/groups/%d/schedules", f.group.ID),
			strings.NewReader(payload),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("creates Versus schedule and preserves mode/rules on legs-only PATCH", func(t *testing.T) {
		t.Parallel()
		f := newModeWebFixture(t, true)
		payload := `{"name":"Sunday Duel","slate_scope":"sunday_main","legs_per_member":2,` +
			`"mode":"versus","chance_rule":"per_leg","chance_min_pct":40,"chance_max_pct":60}`
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/groups/%d/schedules", f.group.ID),
			strings.NewReader(payload),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code)
		var created db.GroupSlipSchedule
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		assert.Equal(t, db.SlipModeVersus, created.Mode)
		assert.Equal(t, db.ChanceRulePerLeg, created.Rules.ChanceRule)
		require.NotNil(t, created.Rules.MinPct)
		require.NotNil(t, created.Rules.MaxPct)
		assert.Equal(t, 40, *created.Rules.MinPct)
		assert.Equal(t, 60, *created.Rules.MaxPct)

		patchForm := url.Values{"legs_per_member": {"3"}}
		patchReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPatch,
			fmt.Sprintf("/groups/%d/schedules/%d", f.group.ID, created.ID),
			strings.NewReader(patchForm.Encode()),
		)
		patchReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		patchReq.Header.Set("Accept", "application/json")
		patchRec := httptest.NewRecorder()
		f.handler.ServeHTTP(patchRec, patchReq)

		require.Equal(t, http.StatusOK, patchRec.Code)
		var updated db.GroupSlipSchedule
		require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &updated))
		assert.Equal(t, 3, updated.LegsPerMember)
		assert.Equal(t, db.SlipModeVersus, updated.Mode)
		assert.Equal(t, db.ChanceRulePerLeg, updated.Rules.ChanceRule)
		require.NotNil(t, updated.Rules.MinPct)
		require.NotNil(t, updated.Rules.MaxPct)
		assert.Equal(t, 40, *updated.Rules.MinPct)
		assert.Equal(t, 60, *updated.Rules.MaxPct)
	})
}

func TestModePresentation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		mode slips.DisplayMode
		want webui.ModePresentation
	}{
		{
			name: "single-player",
			mode: slips.DisplayModeSinglePlayer,
			want: webui.ModePresentation{
				Key:       "single_player",
				Code:      "1P",
				LogCode:   "1P",
				Label:     "Single-Player",
				AriaLabel: "Single-Player mode",
			},
		},
		{
			name: "co-op",
			mode: slips.DisplayModeCoOp,
			want: webui.ModePresentation{
				Key:       "coop",
				Code:      "CO-OP",
				LogCode:   "CO",
				Label:     "Co-Op",
				AriaLabel: "Co-Op mode",
			},
		},
		{
			name: "versus",
			mode: slips.DisplayModeVersus,
			want: webui.ModePresentation{
				Key:       "versus",
				Code:      "VS",
				LogCode:   "VS",
				Label:     "Versus",
				AriaLabel: "Versus mode",
			},
		},
		{
			name: "unknown defaults to co-op",
			mode: slips.DisplayMode("bogus"),
			want: webui.ModePresentation{
				Key:       "coop",
				Code:      "CO-OP",
				LogCode:   "CO",
				Label:     "Co-Op",
				AriaLabel: "Co-Op mode",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, webui.ModePresentationForTest(tc.mode))
		})
	}
}

func TestModeEmblemPartial(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	cases := []struct {
		mode        slips.DisplayMode
		wantCode    string
		wantLabel   string
		wantAria    string
		wantDataKey string
	}{
		{
			mode:        slips.DisplayModeSinglePlayer,
			wantCode:    "1P",
			wantLabel:   "Single-Player",
			wantAria:    `aria-label="Single-Player mode"`,
			wantDataKey: `data-mode="single_player"`,
		},
		{
			mode:        slips.DisplayModeCoOp,
			wantCode:    "CO-OP",
			wantLabel:   "Co-Op",
			wantAria:    `aria-label="Co-Op mode"`,
			wantDataKey: `data-mode="coop"`,
		},
		{
			mode:        slips.DisplayModeVersus,
			wantCode:    "VS",
			wantLabel:   "Versus",
			wantAria:    `aria-label="Versus mode"`,
			wantDataKey: `data-mode="versus"`,
		},
	}

	for _, tc := range cases {
		t.Run(string(tc.mode), func(t *testing.T) {
			t.Parallel()
			out, err := renderer.RenderPartial("mode-emblem", webui.ModePresentationForTest(tc.mode))
			require.NoError(t, err)
			body := string(out)
			assert.Contains(t, body, `class="ui-mode-emblem"`)
			assert.Contains(t, body, `data-mode-badge`)
			assert.Contains(t, body, tc.wantDataKey)
			assert.Contains(t, body, tc.wantAria)
			assert.Contains(t, body, `>`+tc.wantCode+`</span>`)
			assert.Contains(t, body, `<span class="sr-only">`+tc.wantLabel+`</span>`)
		})
	}
}

func TestModeBadgesAcrossWeekSlipAndManage(t *testing.T) {
	t.Parallel()

	f := newModeWebFixture(t, true)
	soloSlip, err := f.store.CreateSlipWithOptions(
		t.Context(), f.group.ID, f.week.ID, nil, "Solo Flyer",
		db.SlateScopeSundayMain, 2, []int64{f.ada.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	coopSlip, err := f.store.CreateSlipWithOptions(
		t.Context(), f.group.ID, f.week.ID, nil, "Team Ticket",
		db.SlateScopeSundayMain, 2, []int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	minPct, maxPct := 40, 60
	versusSlip, err := f.store.CreateSlipWithOptions(
		t.Context(), f.group.ID, f.week.ID, nil, "Sunday Showdown",
		db.SlateScopeSundayMain, 2, []int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: &minPct, MaxPct: &maxPct},
		},
	)
	require.NoError(t, err)

	// Week overview renders all three automatic badges and Solo copy.
	weekReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/groups/%d/week", f.group.ID),
		nil,
	)
	weekRec := httptest.NewRecorder()
	f.handler.ServeHTTP(weekRec, weekReq)
	require.Equal(t, http.StatusOK, weekRec.Code)
	weekBody := weekRec.Body.String()
	assert.Contains(t, weekBody, "Single-Player")
	assert.Contains(t, weekBody, "Solo · 0/2 picks")
	assert.Contains(t, weekBody, "Co-Op")
	assert.Contains(t, weekBody, "Versus")
	assert.Contains(t, weekBody, "40–60% per leg")
	assert.Contains(t, weekBody, "ui-ticket-stub ui-mode-rail")
	assert.Contains(t, weekBody, `data-mode="single_player"`)
	assert.Contains(t, weekBody, `data-mode="coop"`)
	assert.Contains(t, weekBody, `data-mode="versus"`)
	assert.Contains(t, weekBody, `>1P</span>`)
	assert.Contains(t, weekBody, `>CO-OP</span>`)
	assert.Contains(t, weekBody, `>VS</span>`)

	cases := []struct {
		name      string
		slipID    int64
		wantBadge string
		wantKey   string
		wantCode  string
		wantExtra string
	}{
		{
			name:      "single-player",
			slipID:    soloSlip.ID,
			wantBadge: "Single-Player",
			wantKey:   "single_player",
			wantCode:  "1P",
		},
		{name: "coop", slipID: coopSlip.ID, wantBadge: "Co-Op", wantKey: "coop", wantCode: "CO-OP"},
		{
			name: "versus", slipID: versusSlip.ID, wantBadge: "Versus", wantKey: "versus",
			wantCode: "VS", wantExtra: "40–60% per leg",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			slipReq := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d", tc.slipID),
				nil,
			)
			slipRec := httptest.NewRecorder()
			f.handler.ServeHTTP(slipRec, slipReq)
			require.Equal(t, http.StatusOK, slipRec.Code)
			slipBody := slipRec.Body.String()
			assert.Contains(t, slipBody, tc.wantBadge)
			assert.Contains(t, slipBody, "ui-mode-rail")
			assert.Contains(t, slipBody, `data-mode="`+tc.wantKey+`"`)
			assert.Contains(t, slipBody, `>`+tc.wantCode+`</span>`)
			if tc.wantExtra != "" {
				assert.Contains(t, slipBody, tc.wantExtra)
			}

			mgrReq := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d/manage", tc.slipID),
				nil,
			)
			mgrRec := httptest.NewRecorder()
			f.handler.ServeHTTP(mgrRec, mgrReq)
			require.Equal(t, http.StatusOK, mgrRec.Code)
			mgrBody := mgrRec.Body.String()
			assert.Contains(t, mgrBody, tc.wantBadge)
			assert.Contains(t, mgrBody, "ui-mode-banner")
			assert.Contains(t, mgrBody, `data-mode="`+tc.wantKey+`"`)
			assert.Contains(t, mgrBody, `>`+tc.wantCode+`</span>`)
			if tc.wantExtra != "" {
				assert.Contains(t, mgrBody, tc.wantExtra)
			}
		})
	}
}
