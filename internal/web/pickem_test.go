package web_test

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type spyOddsRefresher struct {
	calls []string
}

func (s *spyOddsRefresher) SyncGameProps(_ context.Context, gameID string) error {
	s.calls = append(s.calls, "SyncGameProps:"+gameID)
	return nil
}

func (s *spyOddsRefresher) KickGameProps(_ context.Context, gameID string) {
	s.calls = append(s.calls, "KickGameProps:"+gameID)
}

func (s *spyOddsRefresher) KickPickLines(_ context.Context, weekID int64) {
	s.calls = append(s.calls, "KickPickLines:"+strconv.FormatInt(weekID, 10))
}

func (s *spyOddsRefresher) KickPickGame(_ context.Context, weekID int64, gameID string) {
	s.calls = append(s.calls, "KickPickGame:"+strconv.FormatInt(weekID, 10)+":"+gameID)
}

func (s *spyOddsRefresher) KickSlipExportEnrich(_ context.Context, slipID int64) {
	s.calls = append(s.calls, "KickSlipExportEnrich:"+strconv.FormatInt(slipID, 10))
}

func (s *spyOddsRefresher) ForcePickRefresh(_ context.Context, weekID int64, gameID string) error {
	s.calls = append(s.calls, "ForcePickRefresh:"+strconv.FormatInt(weekID, 10)+":"+gameID)
	return nil
}

func (s *spyOddsRefresher) ForceLiveRefresh(_ context.Context, slipID, weekID int64) error {
	s.calls = append(s.calls, "ForceLiveRefresh:"+strconv.FormatInt(slipID, 10)+":"+strconv.FormatInt(weekID, 10))
	return nil
}

func pickEmHandler(
	t *testing.T,
	store *db.Store,
	user db.User,
	group *db.Group,
	now time.Time,
	refresher webui.Refresher,
) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	deps := webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		Store:   store,
		Slips:   slips.New(store, hub, nil),
		Stream:  live.NewStream(hub, func(int64) bool { return false }),
		Refresh: refresher,
		Now:     func() time.Time { return now },
	}
	if group != nil {
		g := *group
		deps.GroupsFrom = func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: g.ID, Name: g.Name, Current: true}}
		}
		deps.GroupFrom = func(context.Context) (db.Group, bool) {
			return g, true
		}
	}
	return webui.NewWithDeps(deps)
}

func TestPickEmGetRendersCachedLinesWeatherAndPrivacy(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "sub-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	openGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-open",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    now.Add(2 * time.Hour),
		Status:     db.GameScheduled,
		Indoor:     false,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	_, err = fixture.store.SetGameWeather(t.Context(), openGame.ID, 44.0, 12.0, 18.0, 0.0, now)
	require.NoError(t, err)

	lockedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-locked",
		WeekID:     fixture.week.ID,
		HomeTeam:   "DET",
		AwayTeam:   "GB",
		HomeName:   "Detroit Lions",
		AwayName:   "Green Bay Packers",
		HomeESPNID: "8",
		AwayESPNID: "9",
		Kickoff:    now.Add(-30 * time.Minute),
		Status:     db.GameFinal,
		HomeScore:  new(27),
		AwayScore:  new(20),
		Indoor:     true,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	addGameOdds(t, fixture.store, openGame.ID)

	// Groupmate picks both games; viewer picks only the locked game.
	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, openGame.ID, bob.ID, "MIA", now,
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, lockedGame.ID, bob.ID, "GB", now,
	)
	require.NoError(t, err)
	p, err := fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, lockedGame.ID, fixture.user.ID, "DET", now,
	)
	require.NoError(t, err)
	_, err = fixture.store.GradePickEmPicks(t.Context(), []db.PickEmGradeUpdate{
		{ID: p.ID, Result: parlay.Won},
	})
	require.NoError(t, err)

	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, spy)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `>Week</a`, "the slim bottom bar still renders on Pick-Em")
	groupWeek := "/groups/" + strconv.FormatInt(fixture.group.ID, 10) + "/week"
	assertBackLink(t, body, groupWeek)
	current := regexp.MustCompile(`(?s)<a\s+href="([^"]+)"[^>]*aria-current="page"`)
	match := current.FindStringSubmatch(body)
	require.Len(t, match, 2, "Pick-Em highlights the Week tab")
	assert.Equal(t, groupWeek, match[1])
	assert.Contains(t, body, "1 of 2 picked")

	// Cached game lines and weather badges render.
	assert.Contains(t, body, "BUF -3.5")
	assert.Contains(t, body, "O/U 48.5")
	assert.Contains(t, body, "-145")
	assert.Contains(t, body, "125")
	assert.Contains(t, body, "data-pickem-lines")
	assert.Contains(t, body, "44°F · 12 mph")
	assert.Contains(t, body, "Dome")

	// Cards render in kickoff order: locked game kicked off earlier than open game.
	lockedIdx := strings.Index(body, `id="pickem-card-g-locked"`)
	openIdx := strings.Index(body, `id="pickem-card-g-open"`)
	require.Greater(t, lockedIdx, -1)
	require.Greater(t, openIdx, lockedIdx)
	lockedCard := body[lockedIdx:openIdx]
	openCard := body[openIdx:]

	assert.Contains(t, openCard, "1 picked")
	assert.NotContains(t, openCard, bob.Name)
	assert.NotContains(t, openCard, "data-pickem-reveal")

	// Locked card reveals group picks and final score/result.
	assert.Contains(t, lockedCard, "data-pickem-reveal")
	assert.Contains(t, lockedCard, bob.Name)
	assert.Contains(t, lockedCard, fixture.user.Name)
	assert.Contains(t, lockedCard, "Final")
	assert.Contains(t, lockedCard, "WON")

	assert.Empty(t, spy.calls, "GET /pickem must not invoke any refresher odds methods")
}

func TestPickEmPutAndDeleteHTMXAndRedirect(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	game := addGame(t, fixture, now.Add(3*time.Hour))

	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, spy)

	// 1. PUT via HTMX creates the pick and returns card + OOB progress.
	form := url.Values{"game_id": {game.ID}, "team": {"MIA"}}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		"/pickem/picks",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `id="pickem-card-`+game.ID+`"`)
	assert.Contains(t, body, `hx-swap-oob="outerHTML"`)
	assert.Contains(t, body, "All 1 picked")
	assert.Contains(t, body, `aria-pressed="true"`)

	picks, err := fixture.store.PickEmPicksForGroupWeek(t.Context(), fixture.group.ID, fixture.week.ID)
	require.NoError(t, err)
	require.Len(t, picks, 1)
	assert.Equal(t, "MIA", picks[0].PickedTeam)

	// 2. PUT again switches the pick to BUF.
	form = url.Values{"game_id": {game.ID}, "team": {"buf"}}
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/pickem/picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	picks, err = fixture.store.PickEmPicksForGroupWeek(t.Context(), fixture.group.ID, fixture.week.ID)
	require.NoError(t, err)
	require.Len(t, picks, 1)
	assert.Equal(t, "BUF", picks[0].PickedTeam)

	// 3. DELETE via HTMX clears the pick.
	req = httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/pickem/picks/"+game.ID, nil)
	req.Header.Set("Hx-Request", "true")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "0 of 1 picked")
	picks, err = fixture.store.PickEmPicksForGroupWeek(t.Context(), fixture.group.ID, fixture.week.ID)
	require.NoError(t, err)
	assert.Empty(t, picks)

	// 4. Non-HTMX PUT redirects with 303.
	form = url.Values{"game_id": {game.ID}, "team": {"BUF"}}
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/pickem/picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/pickem?week="+strconv.FormatInt(fixture.week.ID, 10), rec.Header().Get("Location"))

	// 5. Non-HTMX DELETE redirects with 303.
	req = httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/pickem/picks/"+game.ID, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/pickem?week="+strconv.FormatInt(fixture.week.ID, 10), rec.Header().Get("Location"))

	assert.Empty(t, spy.calls, "Pick-Em mutations must not invoke any refresher odds methods")
}

func TestPickEmRejectsLockedGamesAndInvalidTeams(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	game := addGame(t, fixture, now) // kickoff == now -> locked

	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, nil)

	// PUT at kickoff returns 409 Conflict.
	form := url.Values{"game_id": {game.ID}, "team": {"BUF"}}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		"/pickem/picks",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// DELETE at kickoff returns 409 Conflict.
	req = httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/pickem/picks/"+game.ID, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// Wrong team returns 422.
	futureGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-future",
		WeekID:     fixture.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "DEN",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Denver Broncos",
		HomeESPNID: "12",
		AwayESPNID: "7",
		Kickoff:    now.Add(2 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	form = url.Values{"game_id": {futureGame.ID}, "team": {"BUF"}}
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/pickem/picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestPickEmEnforcesGroupMembership(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	game := addGame(t, fixture, now.Add(2*time.Hour))

	outsider, err := fixture.store.CreateUserWithIdentity(
		t.Context(),
		"Outsider",
		"outsider@example.com",
		"sub-outsider",
		"",
	)
	require.NoError(t, err)

	handler := pickEmHandler(t, fixture.store, outsider, &fixture.group, now, nil)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	form := url.Values{"game_id": {game.ID}, "team": {"BUF"}}
	req = httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/pickem/picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	req = httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/pickem/picks/"+game.ID, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestPickEmHandlesNoGroupAndUnknownWeek(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	noGroupHandler := pickEmHandler(t, fixture.store, fixture.user, nil, now, nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec := httptest.NewRecorder()
	noGroupHandler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Join or create a group to play Pick-Em.")

	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, nil)
	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `href="/record?mode=pickem"`)

	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem?week=999999", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestPickEmToSlipCreatesCustomSlipWithMLLegsAndDuplicateName(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	pricedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-priced",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    now.Add(2 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, pricedGame.ID)

	unpricedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-unpriced",
		WeekID:     fixture.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "DEN",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Denver Broncos",
		HomeESPNID: "12",
		AwayESPNID: "7",
		Kickoff:    now.Add(3 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, pricedGame.ID, fixture.user.ID, "BUF", now,
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, unpricedGame.ID, fixture.user.ID, "DEN", now,
	)
	require.NoError(t, err)

	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, spy)

	// GET /pickem renders the Build parlay slip button and dialog with both picks.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Build parlay slip")
	assert.Contains(t, rec.Body.String(), `id="pickem-to-slip-dialog"`)
	assert.Contains(t, rec.Body.String(), "BUF ML")
	assert.Contains(t, rec.Body.String(), "DEN ML")
	assert.Contains(t, rec.Body.String(), "-110")

	// First submission creates "Week N Pick-Em" and redirects 303.
	form := url.Values{
		"week_id": {strconv.FormatInt(fixture.week.ID, 10)},
		"game_id": {pricedGame.ID, unpricedGame.ID},
	}
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/pickem/to-slip",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusSeeOther, rec.Code)
	loc1 := rec.Header().Get("Location")
	require.True(t, strings.HasPrefix(loc1, "/slips/"), "unexpected redirect: %s", loc1)
	slip1ID, err := strconv.ParseInt(strings.TrimPrefix(loc1, "/slips/"), 10, 64)
	require.NoError(t, err)

	slip1, err := fixture.store.SlipByID(t.Context(), slip1ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, slip1.Status)
	assert.Equal(t, db.SlateScopeCustom, slip1.SlateScope)
	assert.Equal(t, 2, slip1.LegsPerMember)
	assert.Equal(t, "Week 9 Pick-Em", slip1.Name)
	assert.ElementsMatch(t, []string{pricedGame.ID, unpricedGame.ID}, slip1.GameIDs)

	legs, err := fixture.store.LegsForSlip(t.Context(), slip1.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
	byGame := make(map[string]db.Leg, len(legs))
	for _, leg := range legs {
		require.NotNil(t, leg.GameID)
		byGame[*leg.GameID] = leg
	}
	assert.Equal(t, "ML", byGame[pricedGame.ID].MarketType)
	assert.Equal(t, "BUF ML", byGame[pricedGame.ID].Selection)
	assert.Equal(t, -145, byGame[pricedGame.ID].Odds)
	assert.Equal(t, "ML", byGame[unpricedGame.ID].MarketType)
	assert.Equal(t, "DEN ML", byGame[unpricedGame.ID].Selection)
	assert.Equal(t, -110, byGame[unpricedGame.ID].Odds)

	// Second HTMX submission creates "Week 9 Pick-Em #2" and sets HX-Redirect.
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/pickem/to-slip",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	loc2 := rec.Header().Get("Hx-Redirect")
	require.True(t, strings.HasPrefix(loc2, "/slips/"), "unexpected HX-Redirect: %s", loc2)
	slip2ID, err := strconv.ParseInt(strings.TrimPrefix(loc2, "/slips/"), 10, 64)
	require.NoError(t, err)
	slip2, err := fixture.store.SlipByID(t.Context(), slip2ID)
	require.NoError(t, err)
	assert.Equal(t, "Week 9 Pick-Em #2", slip2.Name)

	assert.Empty(t, spy.calls, "POST /pickem/to-slip must not invoke any refresher odds methods")
}

func TestPickEmToSlipSheetShowsChancesFromCachedOdds(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	pricedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-priced",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    now.Add(2 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, pricedGame.ID)

	unpricedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-unpriced",
		WeekID:     fixture.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "DEN",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Denver Broncos",
		HomeESPNID: "12",
		AwayESPNID: "7",
		Kickoff:    now.Add(3 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, pricedGame.ID, fixture.user.ID, "BUF", now,
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, unpricedGame.ID, fixture.user.ID, "DEN", now,
	)
	require.NoError(t, err)

	spy := &spyOddsRefresher{}
	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, spy)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `aria-label="58% chance at -145"`)
	assert.Contains(t, body, `aria-label="42% chance at +125"`)
	sheetStart := strings.Index(body, `id="pickem-to-slip-dialog"`)
	require.Greater(t, sheetStart, -1)
	sheetEnd := strings.Index(body[sheetStart:], `</dialog>`)
	require.Greater(t, sheetEnd, -1)
	sheet := body[sheetStart : sheetStart+sheetEnd]
	assert.Equal(t, 2, strings.Count(sheet, `data-price-chance`))
	assert.Equal(t, 4, strings.Count(body, `data-price-chance`))
	assert.Contains(t, sheet, `aria-label="58% chance at -145"`)
	assert.Contains(t, sheet, `aria-label="52% implied at -110"`)
	assert.Contains(t, sheet, "52% implied")
	assert.NotContains(t, sheet, "58% implied")

	// A pick mutation refreshes the sheet out of band using the same cached odds.
	form := url.Values{"game_id": {pricedGame.ID}, "team": {"MIA"}}
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPut, "/pickem/picks", strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	mutated := html.UnescapeString(rec.Body.String())
	assert.Contains(t, mutated, `id="pickem-to-slip"`)
	assert.Contains(t, mutated, `data-price-chance`)
	assert.Contains(t, mutated, `chance at +125`)
	assert.NotContains(t, mutated, `implied at +125`)
	assert.Empty(t, spy.calls, "Pick-Em chance display must not invoke any refresher odds methods")
}

func TestPickEmToSlipRejectsInvalidCountsAndLockedGames(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	var futureIDs []string
	for i := range 6 {
		id := "g-fut-" + strconv.Itoa(i)
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         id,
			WeekID:     fixture.week.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "MIA",
			HomeName:   "Buffalo Bills",
			AwayName:   "Miami Dolphins",
			HomeESPNID: "2",
			AwayESPNID: "15",
			Kickoff:    now.Add(time.Duration(i+1) * time.Hour),
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertPickEmPick(
			t.Context(), fixture.group.ID, fixture.week.ID, id, fixture.user.ID, "BUF", now,
		)
		require.NoError(t, err)
		futureIDs = append(futureIDs, id)
	}

	lockedGame := addGame(t, fixture, now) // kicked off
	_, err := fixture.store.UpsertPickEmPick(
		t.Context(), fixture.group.ID, fixture.week.ID, lockedGame.ID, fixture.user.ID, "BUF", now,
	)
	require.NoError(t, err)

	unpickedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-unpicked",
		WeekID:     fixture.week.ID,
		HomeTeam:   "DET",
		AwayTeam:   "GB",
		HomeName:   "Detroit Lions",
		AwayName:   "Green Bay Packers",
		HomeESPNID: "8",
		AwayESPNID: "9",
		Kickoff:    now.Add(4 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	beforeSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.group.ID, fixture.week.ID)
	require.NoError(t, err)

	handler := pickEmHandler(t, fixture.store, fixture.user, &fixture.group, now, nil)
	weekStr := strconv.FormatInt(fixture.week.ID, 10)

	cases := []struct {
		name    string
		gameIDs []string
	}{
		{name: "zero games", gameIDs: nil},
		{name: "six games", gameIDs: futureIDs},
		{name: "kicked-off game", gameIDs: []string{lockedGame.ID}},
		{name: "game without pick", gameIDs: []string{unpickedGame.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			form := url.Values{"week_id": {weekStr}}
			for _, id := range tc.gameIDs {
				form.Add("game_id", id)
			}
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/pickem/to-slip",
				strings.NewReader(form.Encode()),
			)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)

			afterSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.group.ID, fixture.week.ID)
			require.NoError(t, err)
			assert.Len(t, afterSlips, len(beforeSlips), "rejected to-slip requests must create no slips")
		})
	}
}
