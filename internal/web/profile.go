package web

import (
	"net/http"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/push"
)

// profileHandlers serves the profile screen and member active toggles.
type profileHandlers struct {
	baseHandlers
}

func (h *profileHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /me", h.profile)
	mux.HandleFunc("POST /me", h.updateProfile)
	mux.HandleFunc("POST /users/{id}/active", h.toggleActive)
}

// ProfilePage is the profile screen.
type ProfilePage struct {
	Page
	HomeBook     string
	Members      []ProfileMember
	Push         PushCard
	BankrollCard BankrollProfileCard
}

// PushCard is the notifications card on the profile screen. The browser fills
// in the per-device state; the server says whether push exists, which key to
// subscribe with, and the person's alert-type switches.
type PushCard struct {
	Enabled   bool
	PublicKey string
	Alerts    []NotificationSwitch
}

// NotificationSwitch is one alert type as the profile screen and its save
// route render it.
type NotificationSwitch struct {
	Kind    string
	Label   string
	Help    string
	Enabled bool
}

// newNotificationSwitch resolves an alert type's switch state.
func newNotificationSwitch(alert push.AlertType, enabled bool) NotificationSwitch {
	return NotificationSwitch{
		Kind:    string(alert.Kind),
		Label:   alert.Label,
		Help:    alert.Help,
		Enabled: enabled,
	}
}

// ProfileMember is one person in the profile's member list.
type ProfileMember struct {
	ID     int64
	Name   string
	Avatar User
	Active bool
	Self   bool
}

// profile shows the signed-in person's home book and group members.
func (h *profileHandlers) profile(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	members, err := h.deps.Store.GroupMembers(r.Context(), group.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	page := h.pageWithTab(r, "Profile", "")
	page.Back = backLink("/")
	memberViews := make([]ProfileMember, 0, len(members))
	for _, member := range members {
		memberViews = append(memberViews, ProfileMember{
			ID:     member.ID,
			Name:   member.Name,
			Avatar: NewUser(member),
			Active: member.Active,
			Self:   member.ID == user.ID,
		})
	}

	homeBook := ""
	if user.HomeBook != nil {
		homeBook = normalizeSelectableHomeBook(*user.HomeBook)
	}
	bankrollCard := BankrollProfileCard{}
	if h.deps.Bankroll != nil {
		summary, err := h.deps.Bankroll.Summary(r.Context(), user.ID, h.deps.now())
		if err != nil {
			h.serverError(w, err)
			return
		}
		bankrollCard = newBankrollProfileCard(summary)
	}
	card := PushCard{}
	if h.deps.Push.Enabled() {
		card.Enabled = true
		card.PublicKey = h.deps.Push.PublicKey()
		prefs, err := h.deps.Store.NotificationPrefs(r.Context(), user.ID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		for _, alert := range push.AlertTypes {
			card.Alerts = append(card.Alerts, newNotificationSwitch(alert, alert.Enabled(prefs)))
		}
	}
	h.renderPage(w, "profile", ProfilePage{
		Page:         page,
		HomeBook:     homeBook,
		Members:      memberViews,
		Push:         card,
		BankrollCard: bankrollCard,
	})
}

// updateProfile saves the home book.
func (h *profileHandlers) updateProfile(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	homeBook, valid := validateHomeBook(r.PostForm.Get("home_book"))
	if !valid {
		h.writeFormError(w, "Choose DraftKings, FanDuel, or No preference.")
		return
	}
	var book *string
	if homeBook != "" {
		book = &homeBook
	}
	if _, err := h.deps.Store.SetUserHomeBook(r.Context(), user.ID, book); err != nil {
		h.serverError(w, err)
		return
	}
	h.redirect(w, r, "/me")
}

// validateHomeBook accepts "", "draftkings", or "fanduel" (case-insensitive).
func validateHomeBook(raw string) (string, bool) {
	key := db.NormalizeBook(raw)
	switch key {
	case "", "draftkings", "fanduel":
		return key, true
	default:
		return "", false
	}
}

// normalizeSelectableHomeBook maps legacy unknown keys to "" so the Profile
// selector falls back to "No preference" on display.
func normalizeSelectableHomeBook(raw string) string {
	key, ok := validateHomeBook(raw)
	if !ok {
		return ""
	}
	return key
}

// toggleActive turns a group member on or off. An empty value toggles.
func (h *profileHandlers) toggleActive(w http.ResponseWriter, r *http.Request) {
	user, group, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	targetID, valid := parseID(r.PathValue("id"))
	if !valid {
		http.NotFound(w, r)
		return
	}
	member, err := h.deps.Store.IsMember(r.Context(), group.ID, targetID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !member {
		http.NotFound(w, r)
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	target, err := h.deps.Store.UserByID(r.Context(), targetID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	active, valid := parseActive(r.PostForm.Get("active"), target.Active)
	if !valid {
		h.writeFormError(w, "Active must be on or off.")
		return
	}
	if target.ID == user.ID && !active {
		h.writeFormError(w, "You can't turn yourself off.")
		return
	}
	if _, err := h.deps.Store.SetUserActive(r.Context(), target.ID, active); err != nil {
		h.serverError(w, err)
		return
	}
	h.redirect(w, r, "/me")
}
