package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/groups"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestHolidayThemeShownOnEveryPage(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Holiday Slip",
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)
	shareToken, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	renderer, err := sharedServerRenderer()
	require.NoError(t, err)

	now := time.Date(2026, time.December, 20, 17, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	authCookies := auth.NewCookies(sandboxTestSessionKey, false)
	handlers := auth.NewHandlers(zerolog.Nop(), store, authCookies, renderer, nil, true)
	groupHandlers := groups.NewHandlers(
		zerolog.Nop(),
		store,
		auth.UserFrom,
		authCookies,
		renderer,
		"",
	)
	scope := groups.Scope(zerolog.Nop(), store, auth.UserFrom, authCookies)
	hub := &live.Hub{}
	shell := webui.NewWithDeps(webui.Dependencies{
		Logger:      zerolog.Nop(),
		Renderer:    renderer,
		UserFrom:    auth.UserFrom,
		GroupsFrom:  groups.Options,
		GroupFrom:   groups.From,
		SetGroup:    authCookies.SetGroup,
		Store:       store,
		Slips:       slips.New(store, hub, clock),
		ReplayCache: replay.NewCache(),
		Now:         clock,
	})
	shareHandler := webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    store,
	})
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		shareHandler,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		handlers,
		groupHandlers,
		scope,
		nil,
		nil,
		nil,
	)
	handler := webui.WithHoliday(clock)(mux)

	signed := httptest.NewRecorder()
	authCookies.SetSession(signed, user.ID)
	authCookies.SetGroup(signed, group.ID)
	sessionCookies := signed.Result().Cookies()

	tests := []struct {
		name   string
		path   string
		signed bool
	}{
		{name: "sign in", path: "/login"},
		{name: "shared slip", path: "/s/" + shareToken},
		{name: "groups", path: "/groups", signed: true},
		{name: "slip", path: fmt.Sprintf("/slips/%d", slip.ID), signed: true},
		{name: "research", path: "/research", signed: true},
		{name: "pick-em", path: "/pickem", signed: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(ctx, http.MethodGet, test.path, nil)
			if test.signed {
				for _, cookie := range sessionCookies {
					req.AddCookie(cookie)
				}
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, "GET %s", test.path)
			body := rec.Body.String()
			assert.Contains(t, body, `data-theme="christmas"`, "GET %s", test.path)
			assert.Contains(t, body, `<meta name="theme-color" content="#7f1d1d">`, "GET %s", test.path)
		})
	}
}
