package web

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

// bankrollHandlers serves the private bankroll screen and its HTMX mutations.
type bankrollHandlers struct {
	deps Dependencies
}

// Routes mounts the signed-in bankroll routes. Every read and write is scoped
// to the signed-in user's own rows.
func (h *bankrollHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /bankroll", h.page)
	mux.HandleFunc("GET /bankroll/badge", h.badge)
	mux.HandleFunc("POST /bankroll/entries", h.createEntry)
	mux.HandleFunc("PUT /bankroll/entries/{id}", h.updateEntry)
	mux.HandleFunc("DELETE /bankroll/entries/{id}", h.deleteEntry)
	mux.HandleFunc("POST /bankroll/balance", h.setBalance)
	mux.HandleFunc("PUT /bankroll/settings", h.saveSettings)
}

// BankrollPage is the full private bankroll screen.
type BankrollPage struct {
	Page
	View BankrollView
}

// BankrollView is the #bankroll-content partial: reconciled balance, quick
// deposit/withdraw/balance forms, sizing and soft-limit controls, and ledger
// history.
type BankrollView struct {
	Configured      bool
	Available       string
	AvailableValue  float64
	InPlay          string
	Total           string
	SettledPL       string
	Entries         []BankrollEntryView
	Settings        BankrollSettingsView
	KellySamples    []BankrollKellySample
	Horizon         BankrollHorizonPreview
	Limit           BankrollLimitPreview
	PlacedThisWeek  int
	WeeksLeftMonth  int
	WeeksLeftSeason int
	LimitUsed       BankrollLimitUsageView
}

// BankrollSettingsView is the settings form's current values.
type BankrollSettingsView struct {
	SizingMode    string
	BaseUnitPct   string
	HorizonPeriod string
	BetsPerWeek   int
	LimitPeriod   string
	LimitKind     string
	LimitAmount   string
}

// BankrollKellySample is one row of the live Kelly-inspired sample ladder.
type BankrollKellySample struct {
	Label     string
	Odds      int
	Suggested string
}

// BankrollHorizonPreview is the horizon pacing headline and budgets.
type BankrollHorizonPreview struct {
	Label        string
	PerBet       string
	WeeklyBudget string
	WeeksLeft    int
}

// BankrollLimitPreview is the soft limit progress bar and copy.
type BankrollLimitPreview struct {
	Active   bool
	Status   string
	Period   string
	Kind     string
	Summary  string
	Headline string
	Used     string
	Limit    string
	Percent  float64
	WidthPct float64
	BarClass string
}

// BankrollLimitUsageView carries window usage for the live settings preview:
// one numeric value for each period and kind.
type BankrollLimitUsageView struct {
	WeekSpend   float64
	WeekLoss    float64
	MonthSpend  float64
	MonthLoss   float64
	SeasonSpend float64
	SeasonLoss  float64
}

// BankrollEntryView is one editable ledger row.
type BankrollEntryView struct {
	ID           int64
	Kind         string
	KindLabel    string
	Amount       string
	AmountInput  string
	Note         string
	CreatedLabel string
}

// BankrollProfileCard is the compact bankroll summary card on /me.
type BankrollProfileCard struct {
	Configured bool
	Available  string
	InPlay     string
	Total      string
}

// page serves GET /bankroll as a full phone-first page.
func (h *bankrollHandlers) page(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	view, err := h.loadView(r.Context(), user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	page := h.deps.buildPage(r, "Bankroll", "")
	page.Back = backLink("/")
	h.renderPage(w, "bankroll", BankrollPage{Page: page, View: view})
}

// badge serves GET /bankroll/badge: the header balance pill as a partial
// refreshed on wager-saved and bankroll-updated.
func (h *bankrollHandlers) badge(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	chrome := h.deps.bankrollChrome(r.Context(), user.ID)
	h.renderPartial(w, http.StatusOK, "header-bankroll-link", chrome)
}

// createEntry adds one manual deposit or withdrawal to the user's ledger.
func (h *bankrollHandlers) createEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	kind := db.BankrollEntryKind(strings.TrimSpace(r.PostForm.Get("kind")))
	amount, ok := parseEntryAmount(w, kind, r.PostForm.Get("amount"))
	if !ok {
		return
	}
	if _, err := h.deps.Store.CreateBankrollEntry(r.Context(), db.BankrollEntry{
		UserID:    user.ID,
		Kind:      kind,
		Amount:    amount,
		Note:      r.PostForm.Get("note"),
		CreatedAt: h.deps.now(),
	}); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderContent(r.Context(), w, user.ID)
}

// updateEntry edits an owned entry's kind, amount, and note.
func (h *bankrollHandlers) updateEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	entryID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	kind := db.BankrollEntryKind(strings.TrimSpace(r.PostForm.Get("kind")))
	amount, ok := parseEntryAmount(w, kind, r.PostForm.Get("amount"))
	if !ok {
		return
	}
	if _, err := h.deps.Store.UpdateBankrollEntry(r.Context(), db.BankrollEntry{
		ID:     entryID,
		UserID: user.ID,
		Kind:   kind,
		Amount: amount,
		Note:   r.PostForm.Get("note"),
	}); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderContent(r.Context(), w, user.ID)
}

// deleteEntry removes one owned ledger entry.
func (h *bankrollHandlers) deleteEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	entryID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	if err := h.deps.Store.DeleteBankrollEntry(r.Context(), user.ID, entryID); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderContent(r.Context(), w, user.ID)
}

// setBalance records a single adjustment that moves the user's available
// balance to the requested target.
func (h *bankrollHandlers) setBalance(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	target, valid := parseBankrollMoney(r.PostForm.Get("amount"))
	if !valid {
		h.writeFormError(w, "Balance needs to be a number.")
		return
	}
	if _, _, err := h.deps.Bankroll.SetBalance(
		r.Context(),
		user.ID,
		target,
		r.PostForm.Get("note"),
		h.deps.now(),
	); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderContent(r.Context(), w, user.ID)
}

// saveSettings saves the user's sizing mode and optional soft limit.
func (h *bankrollHandlers) saveSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	settings, ok := parseBankrollSettings(w, r, user.ID, h.deps.now())
	if !ok {
		return
	}
	if _, err := h.deps.Store.UpsertBankrollSettings(r.Context(), settings); err != nil {
		h.respondError(w, err)
		return
	}
	h.renderContent(r.Context(), w, user.ID)
}

// loadView loads one user's private summary and builds the bankroll view.
func (h *bankrollHandlers) loadView(ctx context.Context, userID int64) (BankrollView, error) {
	summary, err := h.deps.Bankroll.Summary(ctx, userID, h.deps.now())
	if err != nil {
		return BankrollView{}, err
	}
	if len(summary.Weeks) == 0 && h.deps.Store != nil {
		weeks, err := h.deps.Store.Weeks(ctx)
		if err != nil {
			return BankrollView{}, err
		}
		summary.Weeks = weeks
	}
	return buildBankrollView(summary), nil
}

// renderContent writes the refreshed #bankroll-content partial and signals
// the header pill to refresh too.
func (h *bankrollHandlers) renderContent(ctx context.Context, w http.ResponseWriter, userID int64) {
	view, err := h.loadView(ctx, userID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", `{"bankroll-updated":true}`)
	h.renderPartial(w, http.StatusOK, "bankroll-content", view)
}

// requireUser returns the signed-in person or redirects to sign-in. Bankroll
// needs only a user: it spans every group the person belongs to.
func (h *bankrollHandlers) requireUser(w http.ResponseWriter, r *http.Request) (db.User, bool) {
	if h.deps.Store == nil || h.deps.Bankroll == nil || h.deps.Renderer == nil {
		http.NotFound(w, r)
		return db.User{}, false
	}
	if h.deps.UserFrom == nil {
		h.redirect(w, r, "/login")
		return db.User{}, false
	}
	user, ok := h.deps.UserFrom(r.Context())
	if !ok {
		h.redirect(w, r, "/login")
		return db.User{}, false
	}
	return user, true
}

// redirect sends the browser to target, or HTMX to an HX-Redirect.
func (h *bankrollHandlers) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if strings.EqualFold(r.Header.Get("Hx-Request"), "true") {
		w.Header().Set("Hx-Redirect", target)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// renderPage writes a full page.
func (h *bankrollHandlers) renderPage(w http.ResponseWriter, name string, data any) {
	html, err := h.deps.Renderer.Render(name, data)
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("page", name).Msg("render page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(html)
}

// renderPartial writes one HTMX fragment.
func (h *bankrollHandlers) renderPartial(w http.ResponseWriter, status int, name string, data any) {
	html, err := h.deps.Renderer.RenderPartial(name, data)
	if err != nil {
		h.deps.Logger.Error().Err(err).Str("partial", name).Msg("render partial")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(html)
}

// respondError maps bankroll refusals to 422 and missing or foreign rows to 404.
func (h *bankrollHandlers) respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrBankrollEntryNotFound):
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
	case errors.Is(err, db.ErrBankrollEntryNoteTooLong):
		h.writeFormError(w, "Note is too long (max 120 characters).")
	case errors.Is(err, db.ErrBankrollEntryInvalid):
		h.writeFormError(w, "Check the amount and entry type.")
	case errors.Is(err, db.ErrBankrollSettingsInvalid):
		h.writeFormError(w, "Check the sizing and limit settings.")
	default:
		h.serverError(w, err)
	}
}

// serverError logs err and answers 500.
func (h *bankrollHandlers) serverError(w http.ResponseWriter, err error) {
	h.deps.Logger.Error().Err(err).Msg("bankroll request")
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// writeFormError answers 422 with a short message.
func (h *bankrollHandlers) writeFormError(w http.ResponseWriter, message string) {
	http.Error(w, message, http.StatusUnprocessableEntity)
}

// buildBankrollView shapes one summary for the /bankroll template.
func buildBankrollView(summary bankroll.Summary) BankrollView {
	settings := effectiveBankrollSettings(summary)
	view := BankrollView{
		Configured:     summary.Configured,
		Available:      bankroll.FormatDollars(summary.Balance.Available),
		AvailableValue: roundMoney(summary.Balance.Available),
		InPlay:         bankroll.FormatDollars(summary.Balance.InPlay),
		Total:          bankroll.FormatDollars(summary.Balance.TotalBalance),
		SettledPL:      bankroll.FormatDollars(summary.Balance.SettledWagerPL),
		Settings: BankrollSettingsView{
			SizingMode:    string(settings.SizingMode),
			BaseUnitPct:   formatInputNumber(settings.BaseUnitPct),
			HorizonPeriod: string(settings.HorizonPeriod),
			BetsPerWeek:   settings.BetsPerWeek,
			LimitPeriod:   string(settings.LimitPeriod),
			LimitKind:     string(settings.LimitKind),
			LimitAmount:   formatLimitInput(settings.LimitAmount),
		},
	}

	view.Entries = make([]BankrollEntryView, 0, len(summary.Entries))
	for _, entry := range summary.Entries {
		view.Entries = append(view.Entries, BankrollEntryView{
			ID:           entry.ID,
			Kind:         string(entry.Kind),
			KindLabel:    bankrollEntryKindLabel(entry.Kind),
			Amount:       formatSignedDollars(entry.Amount),
			AmountInput:  formatEntryAmountInput(entry.Kind, entry.Amount),
			Note:         entry.Note,
			CreatedLabel: entry.CreatedAt.In(tz.Eastern).Format("Jan 2, 2006"),
		})
	}

	for _, odds := range []int{200, 500, 1200} {
		suggestion := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   summary.Balance.Available,
			BaseUnitPct: settings.BaseUnitPct,
			DecimalOdds: parlay.AmericanToDecimal(odds),
		})
		view.KellySamples = append(view.KellySamples, BankrollKellySample{
			Label:     fmt.Sprintf("+%d", odds),
			Odds:      odds,
			Suggested: suggestion.Label,
		})
	}

	view.PlacedThisWeek = countPlacedThisWeek(summary.Wagers, settings.TrackedSince, summary.Now)
	view.WeeksLeftMonth = bankroll.HorizonWeeksLeft(db.HorizonPeriodMonth, summary.Now, summary.Weeks)
	view.WeeksLeftSeason = bankroll.HorizonWeeksLeft(db.HorizonPeriodSeason, summary.Now, summary.Weeks)
	horizon := bankroll.SuggestHorizon(bankroll.HorizonInput{
		Available:          summary.Balance.Available,
		Period:             settings.HorizonPeriod,
		BetsPerWeek:        settings.BetsPerWeek,
		BetsPlacedThisWeek: view.PlacedThisWeek,
		Now:                summary.Now,
		Weeks:              summary.Weeks,
	})
	view.Horizon = BankrollHorizonPreview{
		Label:        horizon.Label,
		PerBet:       bankroll.FormatDollars(horizon.Amount),
		WeeklyBudget: bankroll.FormatDollars(horizon.WeeklyBudget),
		WeeksLeft:    horizon.WeeksLeft,
	}

	view.LimitUsed = bankrollLimitUsage(summary.Wagers, settings, summary.Now, summary.Weeks)
	usage := limitUsageFor(settings, view.LimitUsed)
	limit := bankroll.EvaluateLimit(settings, usage, 0)
	view.Limit = bankrollLimitPreview(limit)
	return view
}

// bankrollLimitUsage computes usage for all period and kind combinations so
// the settings form can redraw its progress bar without a server round trip.
func bankrollLimitUsage(
	wagers []db.BankrollWager,
	settings db.BankrollSettings,
	now time.Time,
	weeks []db.Week,
) BankrollLimitUsageView {
	usage := func(period db.LimitPeriod, kind db.LimitKind) float64 {
		start, end := bankroll.LimitWindow(period, now, weeks)
		return bankroll.ComputeLimitUsage(wagers, kind, start, end, settings.TrackedSince, 0)
	}
	return BankrollLimitUsageView{
		WeekSpend:   usage(db.LimitPeriodWeek, db.LimitKindSpend),
		WeekLoss:    usage(db.LimitPeriodWeek, db.LimitKindLoss),
		MonthSpend:  usage(db.LimitPeriodMonth, db.LimitKindSpend),
		MonthLoss:   usage(db.LimitPeriodMonth, db.LimitKindLoss),
		SeasonSpend: usage(db.LimitPeriodSeason, db.LimitKindSpend),
		SeasonLoss:  usage(db.LimitPeriodSeason, db.LimitKindLoss),
	}
}

func limitUsageFor(settings db.BankrollSettings, usage BankrollLimitUsageView) float64 {
	switch settings.LimitPeriod {
	case db.LimitPeriodWeek:
		if settings.LimitKind == db.LimitKindLoss {
			return usage.WeekLoss
		}
		return usage.WeekSpend
	case db.LimitPeriodMonth:
		if settings.LimitKind == db.LimitKindLoss {
			return usage.MonthLoss
		}
		return usage.MonthSpend
	case db.LimitPeriodSeason:
		if settings.LimitKind == db.LimitKindLoss {
			return usage.SeasonLoss
		}
		return usage.SeasonSpend
	default:
		return 0
	}
}

func bankrollLimitPreview(state bankroll.LimitState) BankrollLimitPreview {
	preview := BankrollLimitPreview{
		Active:   state.Active,
		Status:   string(state.Status),
		Period:   string(state.Period),
		Kind:     string(state.Kind),
		Summary:  state.Summary,
		Headline: state.Headline,
		Percent:  state.Percent,
		WidthPct: math.Max(0, math.Min(state.Percent, 100)),
		BarClass: "bg-positive",
	}
	if state.Active {
		preview.Used = bankroll.FormatDollars(state.Used)
		preview.Limit = bankroll.FormatDollars(state.Limit)
		switch state.Status {
		case bankroll.LimitStatusNear:
			preview.BarClass = "bg-warning"
		case bankroll.LimitStatusOver:
			preview.BarClass = "bg-danger"
		}
	}
	return preview
}

func countPlacedThisWeek(wagers []db.BankrollWager, trackedSince, now time.Time) int {
	start, end := bankroll.WeekWindow(now)
	placed := 0
	for _, wager := range wagers {
		if !bankroll.IsTracked(wager, trackedSince) {
			continue
		}
		if !wager.CreatedAt.Before(start) && wager.CreatedAt.Before(end) {
			placed++
		}
	}
	return placed
}

func effectiveBankrollSettings(summary bankroll.Summary) db.BankrollSettings {
	if summary.Configured {
		return summary.Settings
	}
	return db.BankrollSettings{
		UserID:        summary.UserID,
		SizingMode:    db.DefaultSizingMode,
		BaseUnitPct:   db.DefaultBaseUnitPct,
		HorizonPeriod: db.DefaultHorizonPeriod,
		BetsPerWeek:   db.DefaultBetsPerWeek,
		LimitPeriod:   db.DefaultLimitPeriod,
		LimitKind:     db.DefaultLimitKind,
	}
}

func newBankrollProfileCard(summary bankroll.Summary) BankrollProfileCard {
	if !summary.Configured {
		return BankrollProfileCard{}
	}
	return BankrollProfileCard{
		Configured: true,
		Available:  bankroll.FormatDollars(summary.Balance.Available),
		InPlay:     bankroll.FormatDollars(summary.Balance.InPlay),
		Total:      bankroll.FormatDollars(summary.Balance.TotalBalance),
	}
}

func parseBankrollSettings(
	w http.ResponseWriter,
	r *http.Request,
	userID int64,
	now time.Time,
) (db.BankrollSettings, bool) {
	form := r.PostForm
	settings := db.BankrollSettings{UserID: userID, UpdatedAt: now}

	sizing := db.SizingMode(strings.TrimSpace(form.Get("sizing_mode")))
	if sizing == "" {
		sizing = db.DefaultSizingMode
	}
	if !sizing.Valid() {
		writeBankrollFormError(w, "Choose Kelly-inspired or Horizon pacing.")
		return db.BankrollSettings{}, false
	}
	settings.SizingMode = sizing

	if raw := strings.TrimSpace(form.Get("base_unit_pct")); raw != "" {
		value, ok := parseFiniteFloat(strings.TrimSuffix(raw, "%"))
		if !ok {
			writeBankrollFormError(w, "Base unit needs to be a number.")
			return db.BankrollSettings{}, false
		}
		if value < 1 || value > 25 {
			writeBankrollFormError(w, "Base unit needs to be between 1% and 25%.")
			return db.BankrollSettings{}, false
		}
		settings.BaseUnitPct = value
	}

	horizon := db.HorizonPeriod(strings.TrimSpace(form.Get("horizon_period")))
	if horizon == "" {
		horizon = db.DefaultHorizonPeriod
	}
	if !horizon.Valid() {
		writeBankrollFormError(w, "Choose Week, Month, or Season for the horizon.")
		return db.BankrollSettings{}, false
	}
	settings.HorizonPeriod = horizon

	if raw := strings.TrimSpace(form.Get("bets_per_week")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			writeBankrollFormError(w, "Bets per week needs to be a whole number.")
			return db.BankrollSettings{}, false
		}
		if value < 1 || value > 20 {
			writeBankrollFormError(w, "Bets per week needs to be between 1 and 20.")
			return db.BankrollSettings{}, false
		}
		settings.BetsPerWeek = value
	}

	limitPeriod := db.LimitPeriod(strings.TrimSpace(form.Get("limit_period")))
	if limitPeriod == "" {
		limitPeriod = db.DefaultLimitPeriod
	}
	if !limitPeriod.Valid() {
		writeBankrollFormError(w, "Choose Off, Week, Month, or Season for the limit.")
		return db.BankrollSettings{}, false
	}
	settings.LimitPeriod = limitPeriod

	limitKind := db.LimitKind(strings.TrimSpace(form.Get("limit_kind")))
	if limitKind == "" {
		limitKind = db.DefaultLimitKind
	}
	if !limitKind.Valid() {
		writeBankrollFormError(w, "Choose a spend or loss limit.")
		return db.BankrollSettings{}, false
	}
	settings.LimitKind = limitKind

	if limitPeriod != db.LimitPeriodNone {
		raw := strings.TrimSpace(form.Get("limit_amount"))
		if raw == "" {
			writeBankrollFormError(w, "Add a limit amount or turn the limit off.")
			return db.BankrollSettings{}, false
		}
		amount, ok := parseBankrollMoney(raw)
		if !ok {
			writeBankrollFormError(w, "Limit amount needs to be a number.")
			return db.BankrollSettings{}, false
		}
		if amount <= 0 {
			writeBankrollFormError(w, "Limit amount needs to be more than $0.")
			return db.BankrollSettings{}, false
		}
		settings.LimitAmount = &amount
	}
	return settings, true
}

func parseEntryAmount(w http.ResponseWriter, kind db.BankrollEntryKind, raw string) (float64, bool) {
	if !kind.Valid() {
		writeBankrollFormError(w, "Choose deposit, withdrawal, or adjustment.")
		return 0, false
	}
	amount, ok := parseBankrollMoney(raw)
	if !ok {
		writeBankrollFormError(w, "Amount needs to be a number.")
		return 0, false
	}
	switch kind {
	case db.BankrollEntryDeposit:
		if amount <= 0 {
			writeBankrollFormError(w, "Deposit needs an amount above $0.")
			return 0, false
		}
	case db.BankrollEntryWithdrawal:
		if amount == 0 {
			writeBankrollFormError(w, "Withdrawal needs an amount above $0.")
			return 0, false
		}
		amount = -math.Abs(amount)
	case db.BankrollEntryAdjustment:
		if amount == 0 {
			writeBankrollFormError(w, "Adjustment needs an amount other than $0.")
			return 0, false
		}
	}
	return amount, true
}

func writeBankrollFormError(w http.ResponseWriter, message string) {
	http.Error(w, message, http.StatusUnprocessableEntity)
}

func parseBankrollMoney(raw string) (float64, bool) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.NewReplacer("$", "", ",", "", " ", "").Replace(cleaned)
	return parseFiniteFloat(cleaned)
}

func parseFiniteFloat(raw string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

func roundMoney(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return math.Round(value*100) / 100
}

func formatInputNumber(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return ""
	}
	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64)
}

func formatLimitInput(amount *float64) string {
	if amount == nil {
		return ""
	}
	return formatInputNumber(*amount)
}

func formatSignedDollars(amount float64) string {
	if amount > 0 {
		return "+" + bankroll.FormatDollars(amount)
	}
	return bankroll.FormatDollars(amount)
}

func formatEntryAmountInput(kind db.BankrollEntryKind, amount float64) string {
	if kind == db.BankrollEntryWithdrawal {
		return formatInputNumber(-amount)
	}
	return formatInputNumber(amount)
}

func bankrollEntryKindLabel(kind db.BankrollEntryKind) string {
	switch kind {
	case db.BankrollEntryDeposit:
		return "Deposit"
	case db.BankrollEntryWithdrawal:
		return "Withdrawal"
	case db.BankrollEntryAdjustment:
		return "Adjustment"
	default:
		return string(kind)
	}
}
