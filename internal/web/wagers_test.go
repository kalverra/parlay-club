package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestSlipPageRendersMyWagerDefaults(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	_, err := f.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.user.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       150,
	})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", f.slip.ID), nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	pageBody := rec.Body.String()
	assert.NotContains(t, pageBody, `id="slip-wager"`)
	assert.Contains(t, pageBody, `<dialog id="wager-dialog"`)

	wagerReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		nil,
	)
	wagerRec := httptest.NewRecorder()
	f.handler.ServeHTTP(wagerRec, wagerReq)

	require.Equal(t, http.StatusOK, wagerRec.Code)
	body := wagerRec.Body.String()
	assert.Contains(t, body, `id="slip-wager"`)
	assert.Contains(t, body, "My wager")
	assert.Contains(t, body, `hx-put="/slips/`)
	assert.Contains(t, body, `Price before boost`)
	assert.Contains(t, body, `data-wager-reference`)
	assert.Contains(t, body, `40% implied`)
	assert.Contains(t, body, `&#43;150`)
	assert.Contains(t, body, `name="price_unknown"`)
	assert.Contains(t, body, `data-book-preset="FanDuel"`)
	assert.Contains(t, body, `data-book-preset="DraftKings"`)
	assert.Contains(t, body, `data-boost-preset="0"`)
	assert.Contains(t, body, `data-boost-preset="25"`)
	assert.Contains(t, body, `data-boost-preset="30"`)
	assert.Contains(t, body, `data-boost-preset="50"`)
	assert.Contains(t, body, `data-close-wager-dialog`)
	assert.Contains(t, body, "Close")
	assert.NotContains(t, body, fmt.Sprintf(`hx-delete="/slips/%d/wagers/me"`, f.slip.ID))

	// Saving untouched (blank odds, unknown unchecked) returns 422 and writes no row.
	blankForm := url.Values{"stake": {"10"}, "odds": {""}, "boost": {"0"}}
	blankReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(blankForm.Encode()),
	)
	blankReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	blankRec := httptest.NewRecorder()
	f.handler.ServeHTTP(blankRec, blankReq)
	require.Equal(t, http.StatusUnprocessableEntity, blankRec.Code)
	_, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	assert.False(t, found)

	promptReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/wagers/me?prompt=1", f.slip.ID),
		nil,
	)
	promptRec := httptest.NewRecorder()
	f.handler.ServeHTTP(promptRec, promptReq)

	require.Equal(t, http.StatusOK, promptRec.Code)
	promptBody := promptRec.Body.String()
	assert.Contains(t, promptBody, "Marked as placed")
	assert.Contains(t, promptBody, "Log your wager for the Record Book?")
	assert.Contains(t, promptBody, "Skip")
}

func TestPutAndDeleteMyWager(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	form := url.Values{
		"stake": {"25"},
		"odds":  {"350"},
		"boost": {"25"},
		"book":  {"DraftKings"},
	}
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(form.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	f.handler.ServeHTTP(putRec, putReq)

	require.Equal(t, http.StatusOK, putRec.Code)
	assert.JSONEq(t, `{"slip-updated":true,"wager-saved":true}`, putRec.Header().Get("Hx-Trigger"))
	putBody := putRec.Body.String()
	assert.Contains(t, putBody, "Saved")
	assert.Contains(t, putBody, "DraftKings")
	assert.Contains(t, putBody, fmt.Sprintf(`hx-delete="/slips/%d/wagers/me"`, f.slip.ID))

	wager, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.InDelta(t, float64(25), wager.Stake, 0.001)
	assert.Equal(t, 350, wager.Odds)
	assert.InDelta(t, float64(25), wager.BoostPct, 0.001)
	require.NotNil(t, wager.Book)
	assert.Equal(t, "DraftKings", *wager.Book)

	// Upsert idempotently updates the existing wager.
	form.Set("stake", "40")
	form.Set("book", "FanDuel")
	putReq2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(form.Encode()),
	)
	putReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec2 := httptest.NewRecorder()
	f.handler.ServeHTTP(putRec2, putReq2)
	require.Equal(t, http.StatusOK, putRec2.Code)

	wager, found, err = f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.InDelta(t, float64(40), wager.Stake, 0.001)
	require.NotNil(t, wager.Book)
	assert.Equal(t, "FanDuel", *wager.Book)

	// Delete clears the saved wager.
	delReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		nil,
	)
	delRec := httptest.NewRecorder()
	f.handler.ServeHTTP(delRec, delReq)

	require.Equal(t, http.StatusOK, delRec.Code)
	assert.JSONEq(t, `{"slip-updated":true,"wager-saved":true}`, delRec.Header().Get("Hx-Trigger"))
	delBody := delRec.Body.String()
	assert.NotContains(t, delBody, ">Saved<")
	assert.NotContains(t, delBody, fmt.Sprintf(`hx-delete="/slips/%d/wagers/me"`, f.slip.ID))

	_, found, err = f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestMyWagerValidationAndGroupIsolation(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	invalidCases := []struct {
		name string
		form url.Values
	}{
		{name: "bad stake text", form: url.Values{"stake": {"abc"}, "odds": {"200"}}},
		{name: "zero stake", form: url.Values{"stake": {"0"}, "odds": {"200"}}},
		{name: "bad odds text", form: url.Values{"stake": {"10"}, "odds": {"abc"}}},
		{name: "odds in dead zone", form: url.Values{"stake": {"10"}, "odds": {"50"}}},
		{name: "negative boost", form: url.Values{"stake": {"10"}, "odds": {"200"}, "boost": {"-5"}}},
		{
			name: "bad protection fee text",
			form: url.Values{"stake": {"10"}, "odds": {"200"}, "protection_fee": {"abc"}},
		},
		{name: "negative protection fee", form: url.Values{"stake": {"10"}, "odds": {"200"}, "protection_fee": {"-1"}}},
		{
			name: "protection fee over 100",
			form: url.Values{"stake": {"10"}, "odds": {"200"}, "protection_fee": {"101"}},
		},
		{name: "book too long", form: url.Values{"stake": {"10"}, "odds": {"200"}, "book": {strings.Repeat("b", 41)}}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPut,
				fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
				strings.NewReader(tc.form.Encode()),
			)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		})
	}

	// Outsider outside the slip's group is rejected.
	outsider, err := f.store.CreateUserWithIdentity(t.Context(), "Outsider", "", "", "")
	require.NoError(t, err)
	f.as(outsider)

	validForm := url.Values{"stake": {"10"}, "odds": {"200"}}
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(validForm.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	f.handler.ServeHTTP(putRec, putReq)
	assert.Equal(t, http.StatusUnprocessableEntity, putRec.Code)

	delReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		nil,
	)
	delRec := httptest.NewRecorder()
	f.handler.ServeHTTP(delRec, delReq)
	assert.Equal(t, http.StatusUnprocessableEntity, delRec.Code)
}

func TestMyWagerWithProtectionFee(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	form := url.Values{
		"stake":          {"10"},
		"odds":           {"400"},
		"boost":          {"0"},
		"book":           {"FanDuel"},
		"protection_fee": {"3"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Protected (+3%)")
	assert.Contains(t, body, `name="protection_fee"`)
	assert.Contains(t, body, "checked")
	assert.Contains(t, body, "Total cost")
	assert.Contains(t, body, "$10.30")
	assert.Contains(t, body, "$0.30 fee")
	assert.Contains(t, body, "$50.00")
	assert.Contains(t, body, "Net profit")
	assert.Contains(t, body, "$39.70")

	wager, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.InDelta(t, 3.0, wager.ProtectionFeePct, 0.001)
}

func TestMyWagerZeroTypingPrefillAndPlacedRefresh(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	game := addGame(t, f, gameKickoff())
	now := time.Now().UTC()

	// Seed a prior slip with a logged wager so LatestWagerForUser returns Stake=25, Book=DraftKings.
	priorSlip, err := f.store.CreateSlip(
		t.Context(),
		f.group.ID,
		f.week.ID,
		nil,
		"Prior Week",
		db.SlateScopeSundayMain,
		1,
		[]int64{f.user.ID},
	)
	require.NoError(t, err)
	_, err = f.store.UpsertWager(t.Context(), db.Wager{
		SlipID:   priorSlip.ID,
		UserID:   f.user.ID,
		Book:     new("DraftKings"),
		Stake:    25,
		Odds:     200,
		BoostPct: 25,
	})
	require.NoError(t, err)

	// Current slip has one quoted prop leg and one unquoted ML leg.
	_, err = f.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -125, // 1.80 decimal
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110, // 1.90909 decimal
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	_, err = f.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       150, // 2.50 decimal (unquoted on both books -> falls back to leg price)
	})
	require.NoError(t, err)

	// 1. User.HomeBook="fanduel" overrides LatestWagerForUser.Book="DraftKings":
	//    FanDuel combined odds = 1.80 * 2.50 = 4.50 -> +350; Stake=25; Boost=0.
	_, err = f.store.SetUserHomeBook(t.Context(), f.user.ID, new("fanduel"))
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		nil,
	)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `name="book"`+"\n")
	assert.Contains(t, body, `value="FanDuel"`)
	assert.Contains(t, body, `value="25"`)
	assert.Contains(t, body, `data-wager-reference`)
	assert.Contains(t, body, `&#43;350`)
	assert.Contains(t, body, `from FanDuel`)
	assert.Contains(t, body, `Books usually pay less when legs share a game.`)
	assert.NotContains(t, body, `value="350"`)
	assert.Contains(t, body, `value="0"`)

	// 2. Clearing HomeBook falls back to LatestWagerForUser.Book ("DraftKings"):
	//    DraftKings reference = 1.90909 * 2.50 = 4.7727 -> +377, odds input stays empty.
	_, err = f.store.SetUserHomeBook(t.Context(), f.user.ID, nil)
	require.NoError(t, err)

	req2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		nil,
	)
	rec2 := httptest.NewRecorder()
	f.handler.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	body2 := rec2.Body.String()
	assert.Contains(t, body2, `value="DraftKings"`)
	assert.Contains(t, body2, `value="25"`)
	assert.Contains(t, body2, `&#43;377`)
	assert.Contains(t, body2, `from DraftKings`)
	assert.NotContains(t, body2, `value="377"`)

	// 3. On a finalized (LOCKED) slip, saving the wager emits Hx-Trigger with
	//    slip-updated and wager-saved, and auto-marks the member as Placed.
	finalizeReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/finalize", f.slip.ID),
		nil,
	)
	finalizeRec := httptest.NewRecorder()
	f.handler.ServeHTTP(finalizeRec, finalizeReq)
	require.Equal(t, http.StatusOK, finalizeRec.Code)

	form := url.Values{
		"stake": {"25"},
		"odds":  {"377"},
		"boost": {"30"},
		"book":  {"DraftKings"},
	}
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(form.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	f.handler.ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code)
	assert.JSONEq(t, `{"slip-updated":true,"wager-saved":true}`, putRec.Header().Get("Hx-Trigger"))

	members, err := f.store.SlipMembers(t.Context(), f.slip.ID)
	require.NoError(t, err)
	require.Len(t, members, 1)
	assert.NotNil(t, members[0].PlacedAt)
}

func TestWagerTriggerOnLockedLiveAndGradedSlips(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	started := time.Now().UTC().Add(-15 * time.Minute)
	game := addGame(t, f, started)
	_, err := f.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       118,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipLocked))
	placedRec := postForm(t, f.handler, fmt.Sprintf("/slips/%d/placed", f.slip.ID), url.Values{
		"placed": {"1"},
	})
	require.Equal(t, http.StatusOK, placedRec.Code)

	// 1. Live mode renders Log wager inside the secondary drawer's export card.
	liveRec := httptest.NewRecorder()
	f.handler.ServeHTTP(liveRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", f.slip.ID), nil))
	require.Equal(t, http.StatusOK, liveRec.Code)
	liveBody := html.UnescapeString(liveRec.Body.String())
	assert.Contains(t, liveBody, `data-live-secondary`)
	assert.Contains(t, liveBody, `data-wager-trigger`)
	assert.Contains(t, liveBody, "Log wager")

	// 2. Saving a wager replaces Log wager with "$10 @ +118 ✎" on export and live page.
	form := url.Values{
		"stake": {"10"},
		"odds":  {"118"},
		"boost": {"0"},
		"book":  {"FanDuel"},
	}
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
		strings.NewReader(form.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	f.handler.ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code)

	exportRec := httptest.NewRecorder()
	f.handler.ServeHTTP(exportRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/export", f.slip.ID), nil))
	require.Equal(t, http.StatusOK, exportRec.Code)
	exportBody := html.UnescapeString(exportRec.Body.String())
	assert.Contains(t, exportBody, "$10 @ +118 (46% implied) ✎")
	assert.NotContains(t, exportBody, "Log wager")

	// 3. Graded mode renders "$10 @ +118 ✎" in the panel header, and reverts to
	//    Log wager after DELETE /slips/{id}/wagers/me.
	require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipGraded))
	gradedRec := httptest.NewRecorder()
	f.handler.ServeHTTP(gradedRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", f.slip.ID), nil))
	require.Equal(t, http.StatusOK, gradedRec.Code)
	gradedBody := html.UnescapeString(gradedRec.Body.String())
	assert.Contains(t, gradedBody, "$10 @ +118 (46% implied) ✎")
	assert.NotContains(t, gradedBody, "Log wager")

	delRec := httptest.NewRecorder()
	f.handler.ServeHTTP(delRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodDelete, fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID), nil))
	require.Equal(t, http.StatusOK, delRec.Code)

	gradedAfterDelRec := httptest.NewRecorder()
	f.handler.ServeHTTP(gradedAfterDelRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", f.slip.ID), nil))
	require.Equal(t, http.StatusOK, gradedAfterDelRec.Code)
	gradedAfterDelBody := html.UnescapeString(gradedAfterDelRec.Body.String())
	assert.Contains(t, gradedAfterDelBody, "Log wager")
	assert.NotContains(t, gradedAfterDelBody, "$10 @ +118 ✎")
}

func TestSlipWagerBankrollSuggestionAndSetupLink(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	_, err := f.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.user.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	getWager := func() string {
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
			nil,
		)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	body := getWager()
	assert.Contains(t, body, `data-wager-bankroll-setup`)
	assert.Contains(t, body, `href="/bankroll"`)
	assert.Contains(t, body, "Set up your bankroll for stake suggestions")
	assert.NotContains(t, body, `data-wager-suggestion`)

	rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body = getWager()
	assert.Contains(t, body, `data-wager-bankroll`)
	assert.Contains(t, body, `data-available="200.00"`)
	assert.Contains(t, body, `Suggested: $10 · 1.0u`)
	assert.Contains(t, body, `data-stake-preset="10"`)
	assert.Contains(t, body, `data-track="bankroll-use-suggested"`)
	assert.Contains(t, body, `Use $10`)
	assert.NotContains(t, body, `data-wager-bankroll-setup`)

	rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"horizon"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
		"limit_kind":     {"spend"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body = getWager()
	assert.Contains(t, body, `data-sizing-mode="horizon"`)
	assert.Contains(t, body, `Suggested: $100/bet · $200/wk to last 1 wk`)
	assert.Contains(t, body, `data-stake-preset="100"`)
	assert.Contains(t, body, `Use $100`)
}

func TestSlipWagerSoftLimitAndBalanceHeadsUpNeverBlocks(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"50"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"kelly"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"week"},
		"limit_kind":     {"spend"},
		"limit_amount":   {"20"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	save := func(stake string) *httptest.ResponseRecorder {
		form := url.Values{
			"stake": {stake},
			"odds":  {"200"},
			"boost": {"0"},
			"book":  {"FanDuel"},
		}
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPut,
			fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}

	// 80% of the weekly spend limit reads as a friendly near-limit heads-up.
	rec = save("16")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Heads up: that's 80% of your weekly spend limit ($16 of $20).")

	// A wager past the limit still saves and still emits wager-saved.
	rec = save("30")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"slip-updated":true,"wager-saved":true}`, rec.Header().Get("Hx-Trigger"))
	body = html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Saved")
	assert.Contains(t, body, "Heads up: that's $10 past your weekly spend limit ($30 of $20).")
	assert.NotContains(t, body, "available balance")

	wager, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.InDelta(t, float64(30), wager.Stake, 0.001)

	badge := httptest.NewRecorder()
	f.handler.ServeHTTP(
		badge,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bankroll/badge", nil),
	)
	require.Equal(t, http.StatusOK, badge.Code, badge.Body.String())
	assert.Contains(t, badge.Body.String(), `aria-label="Bankroll: $20"`)

	// A wager past the available balance still saves, warns softly, and moves
	// the header badge into the negative.
	rec = save("60")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"slip-updated":true,"wager-saved":true}`, rec.Header().Get("Hx-Trigger"))
	body = html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Heads up: that's $40 past your weekly spend limit ($60 of $20).")
	assert.Contains(t, body, "Heads up: that's $10 over your $50 available balance.")

	wager, found, err = f.store.WagerForUser(t.Context(), f.slip.ID, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.InDelta(t, float64(60), wager.Stake, 0.001)

	badge = httptest.NewRecorder()
	f.handler.ServeHTTP(
		badge,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bankroll/badge", nil),
	)
	require.Equal(t, http.StatusOK, badge.Code, badge.Body.String())
	assert.Contains(t, badge.Body.String(), `aria-label="Bankroll: -$10"`)
}

func TestSlipWagerHeadsUpsSuppressWhenEditCannotAffectBalanceOrWindow(t *testing.T) {
	t.Parallel()

	getWager := func(t *testing.T, f *slipFixture) string {
		t.Helper()
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	t.Run("graded slip does not measure settled loss as new headroom", func(t *testing.T) {
		t.Parallel()

		now := bankrollTestNow()
		f := newSlipFixtureAt(t, 2, func() time.Time { return now })
		rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
			"kind":   {"deposit"},
			"amount": {"100"},
			"note":   {"Opening balance"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		rec = putForm(t, f.handler, fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID), url.Values{
			"stake": {"80"},
			"odds":  {"200"},
			"boost": {"0"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		require.NoError(t, f.store.SetSlipGrade(
			t.Context(), f.slip.ID, parlay.Lost, db.SlipGraded))

		body := getWager(t, f)
		assert.Contains(t, body, "Saved")
		assert.NotContains(t, body, "over your $20 available balance")
		assert.NotContains(t, body, `data-balance-headroom`)
	})

	t.Run("graded won wager does not look like an unsettled loss", func(t *testing.T) {
		t.Parallel()

		now := bankrollTestNow()
		f := newSlipFixtureAt(t, 2, func() time.Time { return now })
		rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
			"kind":   {"deposit"},
			"amount": {"100"},
			"note":   {"Opening balance"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
			"sizing_mode":    {"kelly"},
			"base_unit_pct":  {"5"},
			"horizon_period": {"week"},
			"bets_per_week":  {"2"},
			"limit_period":   {"week"},
			"limit_kind":     {"loss"},
			"limit_amount":   {"20"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		rec = putForm(t, f.handler, fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID), url.Values{
			"stake": {"25"},
			"odds":  {"200"},
			"boost": {"0"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		require.NoError(t, f.store.SetSlipGrade(
			t.Context(), f.slip.ID, parlay.Won, db.SlipGraded))

		body := getWager(t, f)
		assert.Contains(t, body, "Saved")
		assert.NotContains(t, body, "past your weekly loss limit")
		assert.NotContains(t, body, "of your weekly loss limit")
		assert.NotContains(t, body, `data-limit-active`)
		assert.NotContains(t, body, `data-limit-used`)
	})

	t.Run("earlier-window wager does not warn against today's limit", func(t *testing.T) {
		t.Parallel()

		now := bankrollTestNow()
		f := newSlipFixtureAt(t, 2, func() time.Time { return now })
		_, err := f.store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
			UserID:    f.user.ID,
			Kind:      db.BankrollEntryDeposit,
			Amount:    100,
			CreatedAt: now.AddDate(0, 0, -14),
		})
		require.NoError(t, err)
		rec := putForm(t, f.handler, "/bankroll/settings", url.Values{
			"sizing_mode":    {"kelly"},
			"base_unit_pct":  {"5"},
			"horizon_period": {"week"},
			"bets_per_week":  {"2"},
			"limit_period":   {"week"},
			"limit_kind":     {"spend"},
			"limit_amount":   {"20"},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		_, err = f.store.UpsertWager(t.Context(), db.Wager{
			SlipID:    f.slip.ID,
			UserID:    f.user.ID,
			Stake:     30,
			Odds:      200,
			CreatedAt: now.AddDate(0, 0, -7),
			UpdatedAt: now.AddDate(0, 0, -7),
		})
		require.NoError(t, err)

		body := getWager(t, f)
		assert.Contains(t, body, "Saved")
		assert.NotContains(t, body, "past your weekly spend limit")
		assert.NotContains(t, body, "of your weekly spend limit")
		assert.NotContains(t, body, `data-limit-active`)
		assert.NotContains(t, body, `data-limit-used`)
	})
}

func TestMyWagerSGPHaircutReceipt(t *testing.T) {
	t.Parallel()

	t.Run("same-game cut without boost, trailing boost, and covering boost", func(t *testing.T) {
		t.Parallel()

		f := newSlipFixture(t, 2)
		game := addGame(t, f, gameKickoff())
		// Straight combined decimal: 2.00 * 2.75 = 5.50 (+450).
		_, err := f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Team:       new("BUF"),
			Selection:  "BUF ML",
			Odds:       100,
		})
		require.NoError(t, err)
		_, err = f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(47.5),
			Selection:  "Over 47.5",
			Odds:       175,
		})
		require.NoError(t, err)

		// Seed exact-line FanDuel quotes so straightTicket captures a trustworthy baseline.
		seedFDOdds := func(target *slipFixture, targetGameID string, mlPrice, totalPrice int, totalLine float64) {
			_, err := target.store.UpsertOdds(t.Context(), []db.Odds{
				{
					GameID:     targetGameID,
					Book:       "fanduel",
					MarketType: "ML",
					Team:       "BUF",
					Price:      mlPrice,
					FetchedAt:  time.Now().UTC(),
				},
				{
					GameID:     targetGameID,
					Book:       "fanduel",
					MarketType: "TOTAL",
					Side:       "OVER",
					Line:       new(totalLine),
					Price:      totalPrice,
					FetchedAt:  time.Now().UTC(),
				},
			})
			require.NoError(t, err)
		}
		seedFDOdds(f, game.ID, 100, 175, 47.5)

		put := func(odds, boost, book string) string {
			form := url.Values{
				"stake": {"20"},
				"odds":  {odds},
				"boost": {boost},
				"book":  {book},
			}
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPut,
				fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
				strings.NewReader(form.Encode()),
			)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			return html.UnescapeString(rec.Body.String())
		}
		getWager := func() string {
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
				nil,
			)
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			return html.UnescapeString(rec.Body.String())
		}

		// +300 (4.0) vs +450 (5.5) => 27.3% cut (rounds to 27%).
		body := put("300", "0", "FanDuel")
		assert.Contains(t, body, `data-sgp-haircut`)
		assert.Contains(
			t,
			body,
			"FanDuel trimmed this SGP by 27% vs. straight math (+300 (25% implied) vs. +450 (18% implied)).",
		)
		assert.NotContains(t, body, "boost covered")
		assert.NotContains(t, body, "trails straight math")

		// Moving FanDuel quotes does not drift the captured receipt.
		seedFDOdds(f, game.ID, -150, -110, 47.5)
		afterMove := getWager()
		assert.Contains(
			t,
			afterMove,
			"FanDuel trimmed this SGP by 27% vs. straight math (+300 (25% implied) vs. +450 (18% implied)).",
		)

		// Empty book has no baseline and omits the receipt.
		noBookBody := put("300", "0", "")
		assert.NotContains(t, noBookBody, `data-sgp-haircut`)

		// Restore quotes for boost checks.
		seedFDOdds(f, game.ID, 100, 175, 47.5)

		// 25% boost on +300 => +375 effective (trails +450).
		trailBody := put("300", "25", "FanDuel")
		assert.Contains(t, trailBody, `data-sgp-haircut`)
		assert.Contains(
			t,
			trailBody,
			"Even with your 25% boost, it trails straight math (+375 (21% implied) vs. +450 (18% implied)).",
		)

		// 50% boost on +300 => +450 effective (covers +450).
		coverBody := put("300", "50", "FanDuel")
		assert.Contains(t, coverBody, `data-sgp-haircut`)
		assert.Contains(t, coverBody, "Your 50% boost covered the cut (+450 (18% implied) effective).")

		// Within 2% of straight math omits the callout (+445 vs +450 => 0.9% cut).
		smallCutBody := put("445", "0", "FanDuel")
		assert.NotContains(t, smallCutBody, `data-sgp-haircut`)
	})

	t.Run("alt line quote mismatch omits baseline and receipt", func(t *testing.T) {
		t.Parallel()

		f := newSlipFixture(t, 2)
		game := addGame(t, f, gameKickoff())
		_, err := f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Team:       new("BUF"),
			Selection:  "BUF ML",
			Odds:       100,
		})
		require.NoError(t, err)
		_, err = f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(47.5),
			Selection:  "Over 47.5",
			Odds:       175,
		})
		require.NoError(t, err)
		_, err = f.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "ML",
				Team:       "BUF",
				Price:      100,
				FetchedAt:  time.Now().UTC(),
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(48.5), // different line than leg (47.5)
				Price:      175,
				FetchedAt:  time.Now().UTC(),
			},
		})
		require.NoError(t, err)
		form := url.Values{
			"stake": {"20"},
			"odds":  {"300"},
			"boost": {"0"},
			"book":  {"FanDuel"},
		}
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPut,
			fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `data-sgp-haircut`)
	})

	t.Run("cross-game slip and voided duplicate leg omit callout", func(t *testing.T) {
		t.Parallel()

		f := newSlipFixture(t, 2)
		gameA := addGame(t, f, gameKickoff())
		gameB, err := f.store.UpsertGame(t.Context(), db.Game{
			ID:         "401772002",
			WeekID:     f.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "CIN",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Cincinnati Bengals",
			HomeESPNID: "12",
			AwayESPNID: "4",
			Kickoff:    gameKickoff().Add(3 * time.Hour),
			Status:     db.GameScheduled,
		})
		require.NoError(t, err)

		_, err = f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &gameA.ID,
			MarketType: "ML",
			Team:       new("BUF"),
			Selection:  "BUF ML",
			Odds:       100,
		})
		require.NoError(t, err)
		legB, err := f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &gameB.ID,
			MarketType: "ML",
			Team:       new("KC"),
			Selection:  "KC ML",
			Odds:       175,
		})
		require.NoError(t, err)

		form := url.Values{
			"stake": {"20"},
			"odds":  {"300"},
			"boost": {"0"},
			"book":  {"FanDuel"},
		}
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPut,
			fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `data-sgp-haircut`)

		// Add a second leg in gameA, then void it and legB: only 1 counting leg remains in gameA.
		voidLeg, err := f.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     f.slip.ID,
			UserID:     f.user.ID,
			GameID:     &gameA.ID,
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(44.5),
			Selection:  "Over 44.5",
			Odds:       150,
		})
		require.NoError(t, err)
		require.NoError(t, f.store.SetLegResult(t.Context(), voidLeg.ID, parlay.Void, "test"))
		require.NoError(t, f.store.SetLegResult(t.Context(), legB.ID, parlay.Void, "test"))

		getReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/wagers/me", f.slip.ID),
			nil,
		)
		getRec := httptest.NewRecorder()
		f.handler.ServeHTTP(getRec, getReq)
		require.Equal(t, http.StatusOK, getRec.Code)
		assert.NotContains(t, getRec.Body.String(), `data-sgp-haircut`)
	})
}
