package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/groups"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// TestGroupSwitchFromGroup1LandsInGroup2AndStaysThere follows the browser flow
// the group switcher uses: post the switch, load where HX-Redirect points, and
// check the active group cookie still names the picked group. Reloading the
// old group's slip or week page would switch the cookie back, which is the bug
// this replaces.
func TestGroupSwitchFromGroup1LandsInGroup2AndStaysThere(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()
	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	renderer, err := sharedServerRenderer()
	require.NoError(t, err)

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	first, err := store.Create(ctx, user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	second, err := store.Create(ctx, user.ID, "Lake House")
	require.NoError(t, err)

	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx, first.ID, week.ID, nil, "Week 9", db.SlateScopeSundayMain, 2, []int64{user.ID})
	require.NoError(t, err)

	authHandlers := auth.NewHandlers(zerolog.Nop(), store, cookies, renderer, nil, true)
	scope := groups.Scope(zerolog.Nop(), store, auth.UserFrom, cookies)
	groupHandlers := groups.NewHandlers(zerolog.Nop(), store, auth.UserFrom, cookies, renderer, "")
	shell := webui.NewWithDeps(webui.Dependencies{
		Logger:     zerolog.Nop(),
		Renderer:   renderer,
		UserFrom:   auth.UserFrom,
		GroupsFrom: groups.Options,
		GroupFrom:  groups.From,
		SetGroup:   cookies.SetGroup,
		Store:      store,
		Slips:      slips.New(store, &live.Hub{}, nil),
	})
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		authHandlers,
		groupHandlers,
		scope,
		nil,
		nil,
		nil,
	)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	require.NoError(t, err)

	tests := []struct {
		name        string
		currentPath string
	}{
		{name: "from a slip in group 1", currentPath: fmt.Sprintf("/slips/%d", slip.ID)},
		{name: "from group 1's week page", currentPath: fmt.Sprintf("/groups/%d/week", first.ID)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			client := &http.Client{
				Jar: jar,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return http.ErrUseLastResponse
				},
			}

			// Start every case with Ada on group 1.
			seed := httptest.NewRecorder()
			cookies.SetSession(seed, user.ID)
			cookies.SetGroup(seed, first.ID)
			jar.SetCookies(base, seed.Result().Cookies())

			form := url.Values{"group_id": {strconv.FormatInt(second.ID, 10)}}.Encode()
			post, err := http.NewRequestWithContext(
				ctx, http.MethodPost, server.URL+"/groups/switch", strings.NewReader(form))
			require.NoError(t, err)
			post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			post.Header.Set("Hx-Request", "true")
			post.Header.Set("Hx-Current-Url", server.URL+test.currentPath)

			response, err := client.Do(post)
			require.NoError(t, err)
			_, _ = io.Copy(io.Discard, response.Body)
			require.NoError(t, response.Body.Close())

			require.Equal(t, http.StatusOK, response.StatusCode)
			wantLanding := fmt.Sprintf("/groups/%d/week", second.ID)
			assert.Equal(t, wantLanding, response.Header.Get("Hx-Redirect"))
			assert.Empty(t, response.Header.Get("Hx-Refresh"))

			load, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+wantLanding, nil)
			require.NoError(t, err)
			loaded, err := client.Do(load)
			require.NoError(t, err)
			body, err := io.ReadAll(loaded.Body)
			require.NoError(t, err)
			require.NoError(t, loaded.Body.Close())

			require.Equal(t, http.StatusOK, loaded.StatusCode, string(body))
			assert.Contains(t, string(body), second.Name, "the loaded page shows the picked group")

			activeRequest := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
			for _, c := range jar.Cookies(base) {
				activeRequest.AddCookie(c)
			}
			groupID, ok := cookies.GroupID(activeRequest)
			require.True(t, ok, "the browser still carries a pc_group cookie")
			assert.Equal(t, second.ID, groupID, "loading the landing page keeps group 2 active")
		})
	}
}
