package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func bankrollTestNow() time.Time {
	return time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
}

func TestBankrollScreenFlowsAndHeaderBadge(t *testing.T) {
	t.Parallel()

	f := newSlipFixtureAt(t, 1, bankrollTestNow)
	ctx := t.Context()

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/bankroll", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	for _, want := range []string{
		`<h1 class="text-lg font-semibold leading-tight sm:text-xl">Bankroll</h1>`,
		`id="bankroll-content"`,
		`id="header-bankroll-link"`,
		`href="/bankroll"`,
		`Set your starting balance to track spending and get stake suggestions.`,
		`hx-post="/bankroll/entries"`,
		`hx-post="/bankroll/balance"`,
		`hx-put="/bankroll/settings"`,
		`data-kelly-sample`,
		`data-horizon-preview`,
		`data-limit-bar`,
		`data-bankroll-ledger`,
		`data-back`,
	} {
		assert.Contains(t, body, want)
	}
	assert.NotContains(t, body, `id="bug-report-trigger"`)
	assert.NotContains(t, body, `aria-label="Main"`, "bankroll has no bottom nav")

	rec = postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, `{"bankroll-updated":true}`, rec.Header().Get("Hx-Trigger"))
	body = rec.Body.String()
	assert.Contains(t, body, "$200")
	assert.Contains(t, body, "Opening balance")

	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/bankroll/badge", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `id="header-bankroll-link"`)
	assert.Contains(t, rec.Body.String(), `aria-label="Bankroll: $200"`)
	assert.Contains(t, rec.Body.String(), `>$200</a>`)
	assert.NotContains(t, rec.Body.String(), `<html`)

	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/docs", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `aria-label="Bankroll: $200"`)

	rec = postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"withdrawal"},
		"amount": {"25"},
		"note":   {"Cash out"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body = rec.Body.String()
	assert.Contains(t, body, "-$25")
	assert.Contains(t, body, "$175")

	rec = postForm(t, f.handler, "/bankroll/balance", url.Values{
		"amount": {"250"},
		"note":   {"Set to 250"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, `{"bankroll-updated":true}`, rec.Header().Get("Hx-Trigger"))
	body = rec.Body.String()
	assert.Contains(t, body, "$250")
	assert.Contains(t, body, "Set to 250")

	entries, err := f.store.BankrollEntriesForUser(ctx, f.user.ID)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	var depositID, withdrawalID int64
	var adjustment db.BankrollEntry
	for _, entry := range entries {
		switch entry.Kind {
		case db.BankrollEntryDeposit:
			depositID = entry.ID
		case db.BankrollEntryWithdrawal:
			withdrawalID = entry.ID
		case db.BankrollEntryAdjustment:
			adjustment = entry
		}
	}
	require.NotZero(t, depositID)
	require.NotZero(t, withdrawalID)
	assert.InDelta(t, 75.0, adjustment.Amount, 0.001)

	rec = putForm(t, f.handler, fmt.Sprintf("/bankroll/entries/%d", depositID), url.Values{
		"kind":   {"deposit"},
		"amount": {"300"},
		"note":   {"Updated deposit"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body = rec.Body.String()
	assert.Contains(t, body, "Updated deposit")
	assert.Contains(t, body, "$350")

	stored, err := f.store.BankrollEntryByID(ctx, f.user.ID, depositID)
	require.NoError(t, err)
	assert.InDelta(t, 300.0, stored.Amount, 0.001)

	rec = sendForm(t, f.handler, http.MethodDelete, fmt.Sprintf("/bankroll/entries/%d", withdrawalID), url.Values{})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, `{"bankroll-updated":true}`, rec.Header().Get("Hx-Trigger"))
	body = rec.Body.String()
	assert.NotContains(t, body, "Cash out")
	assert.Contains(t, body, "$375")

	rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"kelly"},
		"base_unit_pct":  {"10"},
		"horizon_period": {"month"},
		"bets_per_week":  {"3"},
		"limit_period":   {"week"},
		"limit_kind":     {"spend"},
		"limit_amount":   {"100"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, `{"bankroll-updated":true}`, rec.Header().Get("Hx-Trigger"))
	assert.Contains(t, rec.Body.String(), "of $100 weekly spend limit")

	settings, found, err := f.store.BankrollSettingsForUser(ctx, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, db.SizingModeKelly, settings.SizingMode)
	assert.InDelta(t, 10.0, settings.BaseUnitPct, 0.001)
	assert.Equal(t, db.HorizonPeriodMonth, settings.HorizonPeriod)
	assert.Equal(t, 3, settings.BetsPerWeek)
	assert.Equal(t, db.LimitPeriodWeek, settings.LimitPeriod)
	assert.Equal(t, db.LimitKindSpend, settings.LimitKind)
	require.NotNil(t, settings.LimitAmount)
	assert.InDelta(t, 100.0, *settings.LimitAmount, 0.001)

	rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"horizon"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"season"},
		"bets_per_week":  {"2"},
		"limit_period":   {"month"},
		"limit_kind":     {"loss"},
		"limit_amount":   {"50"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body = rec.Body.String()
	assert.Contains(t, body, "/bet ·")
	assert.Contains(t, body, "of $50 monthly loss limit")

	settings, found, err = f.store.BankrollSettingsForUser(ctx, f.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, db.SizingModeHorizon, settings.SizingMode)
	assert.Equal(t, db.HorizonPeriodSeason, settings.HorizonPeriod)
	assert.Equal(t, db.LimitPeriodMonth, settings.LimitPeriod)
	assert.Equal(t, db.LimitKindLoss, settings.LimitKind)
	require.NotNil(t, settings.LimitAmount)
	assert.InDelta(t, 50.0, *settings.LimitAmount, 0.001)

	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/me", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body = rec.Body.String()
	assert.Contains(t, body, `data-profile-bankroll-card`)
	assert.Contains(t, body, `href="/bankroll"`)
	assert.Contains(t, body, "$375")
}

func TestBankrollCrossUserIsolation(t *testing.T) {
	t.Parallel()

	f := newSlipFixtureAt(t, 1, bankrollTestNow)
	ctx := t.Context()

	rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Ada only"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	adaEntries, err := f.store.BankrollEntriesForUser(ctx, f.user.ID)
	require.NoError(t, err)
	require.Len(t, adaEntries, 1)
	adaEntryID := adaEntries[0].ID

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)
	f.as(bob)

	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/bankroll", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, "Set your starting balance to track spending and get stake suggestions.")
	assert.NotContains(t, body, "$200")
	assert.NotContains(t, body, "Ada only")

	rec = postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"90"},
		"note":   {"Bob only"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "$90")
	assert.Contains(t, rec.Body.String(), "Bob only")
	assert.NotContains(t, rec.Body.String(), "Ada only")

	rec = putForm(t, f.handler, fmt.Sprintf("/bankroll/entries/%d", adaEntryID), url.Values{
		"kind":   {"deposit"},
		"amount": {"999"},
		"note":   {"Hijacked"},
	})
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	rec = sendForm(
		t,
		f.handler,
		http.MethodDelete,
		fmt.Sprintf("/bankroll/entries/%d", adaEntryID),
		url.Values{},
	)
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	adaEntry, err := f.store.BankrollEntryByID(ctx, f.user.ID, adaEntryID)
	require.NoError(t, err)
	assert.InDelta(t, 200.0, adaEntry.Amount, 0.001)
	assert.Equal(t, "Ada only", adaEntry.Note)

	rec = postForm(t, f.handler, "/bankroll/balance", url.Values{"amount": {"1"}})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/bankroll/badge", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `aria-label="Bankroll: $1"`)

	f.as(f.user)
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/bankroll", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `aria-label="Bankroll: $200"`)
	assert.Contains(t, rec.Body.String(), "$200")
	assert.NotContains(t, rec.Body.String(), "Bob only")
}

func TestBankrollValidationRejectsBadInput(t *testing.T) {
	t.Parallel()

	f := newSlipFixtureAt(t, 1, bankrollTestNow)

	for _, test := range []struct {
		name string
		form url.Values
		want string
	}{
		{
			name: "bad deposit amount",
			form: url.Values{"kind": {"deposit"}, "amount": {"abc"}},
			want: "Amount needs to be a number.",
		},
		{
			name: "negative deposit",
			form: url.Values{"kind": {"deposit"}, "amount": {"-5"}},
			want: "Deposit needs an amount above $0.",
		},
		{
			name: "zero withdrawal",
			form: url.Values{"kind": {"withdrawal"}, "amount": {"0"}},
			want: "Withdrawal needs an amount above $0.",
		},
		{
			name: "unknown kind",
			form: url.Values{"kind": {"bonus"}, "amount": {"5"}},
			want: "Choose deposit, withdrawal, or adjustment.",
		},
		{
			name: "note too long",
			form: url.Values{"kind": {"deposit"}, "amount": {"5"}, "note": {strings.Repeat("a", 121)}},
			want: "Note is too long",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			rec := postForm(t, f.handler, "/bankroll/entries", test.form)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), test.want)
		})
	}

	rec := postForm(t, f.handler, "/bankroll/balance", url.Values{"amount": {"abc"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "Balance needs to be a number.")

	validSettings := url.Values{
		"sizing_mode":    {"kelly"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
		"limit_kind":     {"spend"},
	}
	for _, test := range []struct {
		name   string
		change map[string]string
		want   string
	}{
		{name: "bad sizing mode", change: map[string]string{"sizing_mode": "martingale"}, want: "Choose Kelly-inspired or Horizon pacing."},
		{name: "bad base unit", change: map[string]string{"base_unit_pct": "30"}, want: "Base unit needs to be between 1% and 25%."},
		{name: "bad horizon", change: map[string]string{"horizon_period": "year"}, want: "Choose Week, Month, or Season"},
		{name: "bad bets per week", change: map[string]string{"bets_per_week": "21"}, want: "Bets per week needs to be between 1 and 20."},
		{name: "bad limit kind", change: map[string]string{"limit_kind": "profit"}, want: "Choose a spend or loss limit."},
		{name: "missing limit amount", change: map[string]string{"limit_period": "week", "limit_amount": ""}, want: "Add a limit amount"},
		{name: "negative limit amount", change: map[string]string{"limit_period": "week", "limit_amount": "-10"}, want: "Limit amount needs to be more than $0."},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			form := url.Values{}
			for key, values := range validSettings {
				form[key] = append([]string(nil), values...)
			}
			for key, value := range test.change {
				form.Set(key, value)
			}
			rec := putForm(t, f.handler, "/bankroll/settings", form)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), test.want)
		})
	}
}

func TestBankrollInvalidSavesPersistNothing(t *testing.T) {
	t.Parallel()

	f := newSlipFixtureAt(t, 1, bankrollTestNow)
	ctx := t.Context()

	rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"5"},
		"note":   {strings.Repeat("a", 121)},
	})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	rec = putForm(t, f.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"kelly"},
		"base_unit_pct":  {"30"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
	})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	_, found, err := f.store.BankrollSettingsForUser(ctx, f.user.ID)
	require.NoError(t, err)
	assert.False(t, found, "invalid saves never create settings")
	entries, err := f.store.BankrollEntriesForUser(ctx, f.user.ID)
	require.NoError(t, err)
	assert.Empty(t, entries, "invalid saves never create entries")
}

func TestBankrollStaysPrivateFromOtherUsersAndSharedSurfaces(t *testing.T) {
	t.Parallel()

	f := newSlipFixtureAt(t, 1, bankrollTestNow)
	ctx := t.Context()

	rec := postForm(t, f.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"87.65"},
		"note":   {"Ada private ledger"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)
	f.as(bob)

	for _, path := range []string{
		fmt.Sprintf("/groups/%d/week", f.group.ID),
		"/record",
		"/recap",
	} {
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", path, rec.Body.String())
		body := rec.Body.String()
		assert.NotContains(t, body, "87.65", path)
		assert.NotContains(t, body, "Ada private ledger", path)
		assert.NotContains(t, body, "data-bankroll-overview", path)
	}

	token, err := f.store.EnsureSlipShareToken(ctx, f.slip.ID)
	require.NoError(t, err)
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	shareHandler := webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    f.store,
		Now:      bankrollTestNow,
		UserFrom: func(context.Context) (db.User, bool) {
			return f.user, true
		},
	})
	shareMux := http.NewServeMux()
	shareMux.Handle("GET /s/{token}", shareHandler)
	rec = httptest.NewRecorder()
	shareMux.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "87.65")
	assert.NotContains(t, body, "Ada private ledger")
	assert.NotContains(t, body, `id="header-bankroll-link"`)
	assert.NotContains(t, body, `/bankroll`)
	assert.NotContains(t, body, `data-html2canvas-src`)
}
