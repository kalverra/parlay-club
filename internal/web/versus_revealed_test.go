package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func (f *versusLobbyFixture) shareHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: f.renderer,
		Store:    f.store,
		UserFrom: func(context.Context) (db.User, bool) {
			return db.User{ID: 999, Name: "Leaked Viewer"}, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: 999, Name: "Private Group", Current: true}}
		},
		ReplayCache: replay.NewCache(),
		Now:         func() time.Time { return f.now },
	}))
	return mux
}

func (f *versusLobbyFixture) createThreePlayerVersusSlip(
	t *testing.T,
) (db.Slip, db.User, db.Leg, db.Leg, db.Leg, db.Leg) {
	t.Helper()
	ctx := t.Context()

	cal, err := f.store.CreateUserWithIdentity(ctx, "Cal", "cal@example.com", "google-cal", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, cal.ID, f.group.InviteToken)
	require.NoError(t, err)

	minPct := 35
	maxPct := 65
	slip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		f.week.ID,
		nil,
		"Week 9 Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID, f.ben.ID, cal.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     &minPct,
				MaxPct:     &maxPct,
			},
		},
	)
	require.NoError(t, err)

	// Ada: 2 legs, both valid.
	adaLeg1, err := f.svc.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     &f.game1.ID,
		MarketType: "MONEYLINE",
		Selection:  "Ada Secret BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)
	adaLeg2, err := f.svc.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     &f.game2.ID,
		MarketType: "MONEYLINE",
		Selection:  "Ada Secret SF ML",
		Team:       new("SF"),
		Odds:       120,
	})
	require.NoError(t, err)
	require.NoError(t, f.svc.SetReady(ctx, f.ada.ID, slip.ID, true))

	// Ben: 2 legs, both valid.
	benLeg1, err := f.svc.AddLeg(ctx, f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     &f.game1.ID,
		MarketType: "MONEYLINE",
		Selection:  "Ben Secret KC ML",
		Team:       new("KC"),
		Odds:       110,
	})
	require.NoError(t, err)
	benLeg2, err := f.svc.AddLeg(ctx, f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     &f.game2.ID,
		MarketType: "MONEYLINE",
		Selection:  "Ben Secret DAL ML",
		Team:       new("DAL"),
		Odds:       135,
	})
	require.NoError(t, err)

	// Cal: only 1 leg -> DNS after kickoff.
	_, err = f.svc.AddLeg(ctx, cal.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     cal.ID,
		GameID:     &f.game1.ID,
		MarketType: "SPREAD",
		Selection:  "Cal Incomplete Leg",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)

	return slip, cal, adaLeg1, adaLeg2, benLeg1, benLeg2
}

func TestVersusRevealedLiveAndSettledHub(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, cal, adaLeg1, adaLeg2, benLeg1, benLeg2 := f.createThreePlayerVersusSlip(t)

	// Advance clock past first kickoff and mark game1 FINAL, game2 LIVE.
	f.now = f.game1.Kickoff.Add(90 * time.Minute)
	f.game1.Status = db.GameFinal
	home1, away1 := 24, 17
	f.game1.HomeScore, f.game1.AwayScore = &home1, &away1
	_, err := f.store.UpsertGame(ctx, f.game1)
	require.NoError(t, err)

	f.game2.Status = db.GameLive
	home2, away2 := 14, 10
	quarter, clock := 3, "8:12"
	f.game2.HomeScore, f.game2.AwayScore = &home2, &away2
	f.game2.Period, f.game2.Clock = &quarter, &clock
	_, err = f.store.UpsertGame(ctx, f.game2)
	require.NoError(t, err)

	// Ada won leg 1 (still alive on leg 2). Ben lost leg 1 (busted, 0/2).
	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg1.ID, parlay.Won)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg1.ID, parlay.Lost)
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil)
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `data-versus-revealed`)
	assert.Contains(t, body, `data-versus-leaderboard`)
	assert.Contains(t, body, `data-versus-house="true"`)
	assert.Contains(t, body, `The House`)
	assert.Contains(t, body, `Live standings`)
	assert.Contains(t, body, `Alive`)
	assert.Contains(t, body, `Busted · 0/2 legs`)
	assert.Contains(t, body, `Ada Secret BUF ML`)
	assert.Contains(t, body, `Ben Secret KC ML`)
	assert.Contains(t, body, `data-versus-ticket="`+strconv.FormatInt(f.ada.ID, 10)+`"`)
	assert.Contains(t, body, `data-versus-ticket="`+strconv.FormatInt(f.ben.ID, 10)+`"`)
	assert.Contains(t, body, `data-live-game="2026-wk9-sf-dal"`)
	assert.Contains(t, body, `data-versus-dns`)
	assert.Contains(t, body, cal.Name)
	assert.Contains(t, body, `1/2 picks`)

	// Viewer's own ticket defaults open while opponent ticket starts collapsed.
	adaOpen := fmt.Sprintf("data-versus-ticket=\"%d\"\n          open", f.ada.ID)
	assert.Contains(t, body, adaOpen)
	assert.NotContains(t, body, fmt.Sprintf("data-versus-ticket=\"%d\"\n          open", f.ben.ID))

	// Live revealed Versus slip must render #slip-export once (no duplicate inside slip-panel).
	assert.Equal(t, 1, strings.Count(body, `id="slip-export"`))
	assert.Equal(t, 1, strings.Count(body, `id="slip-export-text"`))
	assert.NotContains(t, body, `My export &amp; wager`)

	// Now settle remaining legs: Ada cashes (1st), The House is 2nd, Ben busted with 1/2 legs (3rd).
	f.game2.Status = db.GameFinal
	_, err = f.store.UpsertGame(ctx, f.game2)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg2.ID, parlay.Won)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg2.ID, parlay.Won)
	require.NoError(t, err)

	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil)
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	settled := rec.Body.String()
	assert.Contains(t, settled, `1 player beat The House`)
	assert.Contains(t, settled, `Cashed`)
	assert.Contains(t, settled, `Beaten`)
	assert.Contains(t, settled, `Busted · 1/2 legs`)
	assert.Contains(t, settled, `Hit &#43;135`)

	// Verify ordering: Ada before The House before Ben in the leaderboard.
	adaIdx := strings.Index(settled, `data-versus-status="won"`)
	houseIdx := strings.Index(settled, `data-versus-house="true"`)
	benIdx := strings.Index(settled, `data-versus-status="lost"`)
	require.True(t, adaIdx > 0 && houseIdx > adaIdx && benIdx > houseIdx, "expected Ada -> House -> Ben order")

	// Settled Versus slip panel refresh keeps "My export & wager".
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d/panel", slip.ID), nil)
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `My export &amp; wager`)
	assert.Contains(t, rec.Body.String(), `id="slip-export"`)
}

func TestVersusSettledHouseWins(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, _, adaLeg1, adaLeg2, benLeg1, benLeg2 := f.createThreePlayerVersusSlip(t)

	f.now = f.game1.Kickoff.Add(4 * time.Hour)
	f.game1.Status = db.GameFinal
	f.game2.Status = db.GameFinal
	_, err := f.store.UpsertGame(ctx, f.game1)
	require.NoError(t, err)
	_, err = f.store.UpsertGame(ctx, f.game2)
	require.NoError(t, err)

	// Both players bust -> The House takes 1st.
	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg1.ID, parlay.Lost)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg2.ID, parlay.Won)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg1.ID, parlay.Lost)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg2.ID, parlay.Lost)
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil)
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `The House takes 1st`)
	assert.Contains(t, body, `Wins the round`)
	houseIdx := strings.Index(body, `data-versus-house="true"`)
	lostIdx := strings.Index(body, `data-versus-status="lost"`)
	require.True(t, houseIdx > 0 && lostIdx > houseIdx, "expected House before busted players")
}

func TestVersusSharePreAndPostReveal(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, cal, adaLeg1, _, benLeg1, _ := f.createThreePlayerVersusSlip(t)
	token, err := f.store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	shareHandler := f.shareHandler()

	// Pre-reveal share must redact all legs and picks and member names.
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil)
	shareHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	preBody := rec.Body.String()
	assertPublicShareIsolation(t, preBody)
	assert.Contains(t, preBody, `data-versus-share-lobby`)
	assert.Contains(t, preBody, `Week 9 Duel`)
	assert.Contains(t, preBody, `1 of 3 ready`)
	assert.Contains(t, preBody, `3 players`)
	assert.NotContains(t, preBody, `Ada Secret BUF ML`)
	assert.NotContains(t, preBody, `Ben Secret KC ML`)
	assert.NotContains(t, preBody, `Cal Incomplete Leg`)
	assert.NotContains(t, preBody, `data-share-leg=`)

	// Post-reveal share reveals leaderboard, The House, entered tickets, and DNS.
	f.now = f.game1.Kickoff.Add(30 * time.Minute)
	f.game1.Status = db.GameLive
	home1, away1 := 14, 7
	q1, c1 := 2, "6:00"
	f.game1.HomeScore, f.game1.AwayScore = &home1, &away1
	f.game1.Period, f.game1.Clock = &q1, &c1
	_, err = f.store.UpsertGame(ctx, f.game1)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ada.ID, adaLeg1.ID, parlay.Pending)
	require.NoError(t, err)
	_, err = f.svc.SetLegResult(ctx, f.ben.ID, benLeg1.ID, parlay.Lost)
	require.NoError(t, err)

	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil)
	shareHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	postBody := rec.Body.String()
	assertPublicShareIsolation(t, postBody)
	assert.Contains(t, postBody, `data-versus-share-revealed`)
	assert.Contains(t, postBody, `data-versus-leaderboard`)
	assert.Contains(t, postBody, `data-versus-house="true"`)
	assert.Contains(t, postBody, `Ada Secret BUF ML`)
	assert.Contains(t, postBody, `Ben Secret KC ML`)
	assert.Contains(t, postBody, `data-versus-dns`)
	assert.Contains(t, postBody, cal.Name)
}

func TestVersusDNSExportLockedPostReveal(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	ctx := t.Context()
	slip, cal, _, _, _, _ := f.createThreePlayerVersusSlip(t)

	// Advance clock past first kickoff so the slip auto-locks and reveals.
	f.now = f.game1.Kickoff.Add(30 * time.Minute)
	f.game1.Status = db.GameLive
	_, err := f.store.UpsertGame(ctx, f.game1)
	require.NoError(t, err)
	require.NoError(t, f.svc.AutoLockVersusIfDue(ctx, slip.ID))

	// Cal only picked 1 of 2 legs (DNS): export must stay locked post-reveal.
	calHandler := f.handlerAs(cal)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d/export", slip.ID), nil)
	calHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	calExport := rec.Body.String()
	assert.NotContains(t, calExport, `id="slip-export-text"`)
	assert.NotContains(t, calExport, `data-copy-target="#slip-export-text"`)

	// Ada completed both legs: export stays unlocked post-reveal.
	adaHandler := f.handlerAs(f.ada)
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d/export", slip.ID), nil)
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	adaExport := rec.Body.String()
	assert.Contains(t, adaExport, `id="slip-export-text"`)
	assert.Contains(t, adaExport, `Ada Secret BUF ML`)
}
