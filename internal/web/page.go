// Package web renders the app's pages.
package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"unicode"

	"github.com/kalverra/parlay-club/internal/bankroll"
)

// SandboxChrome holds the compact header trigger state rendered only when
// SUNDAY_SANDBOX=1. A nil pointer omits all sandbox markup.
type SandboxChrome struct {
	StageLabel  string
	PersonaName string
}

// BankrollChrome is the compact top-bar bankroll link state. BalanceLabel is
// the visible pill text: the available balance once configured, or "Bankroll"
// before setup.
type BankrollChrome struct {
	Configured   bool
	BalanceLabel string
}

// Tab identifies a bottom-bar destination.
type Tab string

// NavTab is one entry in the bottom bar.
type NavTab struct {
	Tab   Tab
	Label string
	Href  string
	// Icon names the inline SVG glyph drawn above the label.
	Icon    string
	Current bool
}

// GroupOption is one choice in the top bar's group switcher.
type GroupOption struct {
	ID      int64
	Name    string
	Current bool
}

// User is the person shown in the top bar.
type User struct {
	Name        string
	Initials    string
	AvatarClass string
	PictureURL  string
}

// BackLink points the header's back arrow at the parent screen. A nil Back
// leaves the home button in the header.
type BackLink struct {
	Href string
}

// SearchContext tells the signed-in header search where the viewer is so
// result links and direct-add actions stay in the current slip or build
// context.
type SearchContext struct {
	// SlipID is non-zero when the viewer is acting on one slip: slip hub, pick
	// board, slip player lines, or Build.
	SlipID int64
	// BuildMode keeps game jumps on /build?slip_id=...&game=....
	BuildMode bool
	// ReturnPath is the safe same-site path used for ?return= and ?from= links.
	ReturnPath string
	// BoostQuery carries the active pick-board boost params, such as
	// "bb=1&bp=2", without a leading separator.
	BoostQuery string
}

// Page is everything the layout needs from a page.
type Page struct {
	Title     string
	Tab       Tab
	WeekLabel string
	Groups    []GroupOption
	User      *User
	// Back replaces the header's home button with a back arrow to the parent
	// screen. Nil keeps the home button for main screens.
	Back *BackLink
	// Wide widens the header and main column for a two-pane screen. Pages
	// without it keep the one-column max-w-3xl layout.
	Wide bool
	// Theme is the theme lookup for the request; its zero value shows
	// Paper & Turf.
	Theme ThemeChoice
	// PushPublicKey is the VAPID public key when Web Push is enabled and a user
	// is signed in, used by the layout's opt-in prompt.
	PushPublicKey string
	// Sandbox holds the header drawer trigger state when SUNDAY_SANDBOX=1.
	// Outside sandbox mode it is nil and no sandbox markup renders.
	Sandbox *SandboxChrome
	// Bankroll holds the top-bar balance pill for signed-in pages. Public
	// share pages and signed-out pages leave it nil so no private balance
	// renders there.
	Bankroll *BankrollChrome
	// Search holds the signed-in header search context. Public share pages and
	// signed-out pages leave it nil so no search trigger or overlay renders.
	Search *SearchContext
}

// buildPage builds the shell's data for a page. Every full-page handler uses
// this seam so signed-in chrome agrees across screens, including the bankroll
// balance pill. Public share pages bypass it and keep User and Bankroll nil.
func (d Dependencies) buildPage(r *http.Request, title string, tab Tab) Page {
	page := Page{Title: title, Tab: tab, Theme: ThemeFromRequest(r)}
	if r == nil {
		return page
	}
	if d.UserFrom != nil {
		if user, ok := d.UserFrom(r.Context()); ok {
			view := NewUser(user)
			page.User = &view
			page.Search = &SearchContext{}
			if r.URL != nil {
				page.Search.ReturnPath = safeReturnPath(r.URL.Path)
			}
			if d.Push != nil && d.Push.Enabled() {
				page.PushPublicKey = d.Push.PublicKey()
			}
			if d.Store != nil {
				page.Bankroll = d.bankrollChrome(r.Context(), user.ID)
			}
		}
	}
	if d.GroupsFrom != nil {
		page.Groups = d.GroupsFrom(r.Context())
	}
	if d.SandboxChrome != nil {
		page.Sandbox = d.SandboxChrome(r.Context())
	}
	return page
}

// bankrollChrome loads the lightweight header balance state for one signed-in
// player. Store errors fall back to the generic label so the header keeps
// working without blocking the page.
func (d Dependencies) bankrollChrome(ctx context.Context, userID int64) *BankrollChrome {
	if d.Bankroll == nil {
		return &BankrollChrome{BalanceLabel: "Bankroll"}
	}
	summary, err := d.Bankroll.Summary(ctx, userID, d.now())
	if err != nil || !summary.Configured {
		return &BankrollChrome{BalanceLabel: "Bankroll"}
	}
	available := summary.Balance.Available
	if math.Abs(available) < 0.005 {
		available = 0
	}
	label := bankroll.FormatDollars(available)
	if math.Abs(available) >= 100 {
		label = bankroll.FormatDollars(math.Round(available))
	}
	return &BankrollChrome{Configured: true, BalanceLabel: label}
}

// backLink builds a parent link for the header back arrow.
func backLink(href string) *BackLink {
	return &BackLink{Href: href}
}

// backOrDefault keeps a safe same-site return path, falling back to parent
// when the query value is missing or unsafe.
func backOrDefault(raw, parent string) *BackLink {
	if safe := safeReturnPath(raw); safe != "" {
		return backLink(safe)
	}
	return backLink(parent)
}

// groupWeekHref points at a group's week overview.
func groupWeekHref(groupID int64) string {
	return fmt.Sprintf("/groups/%d/week", groupID)
}

// ActiveTheme returns the allowlisted Theme for the page, defaulting to
// ThemePaperTurf when the choice is empty or unrecognized.
func (p Page) ActiveTheme() Theme {
	return p.Theme.Theme()
}

// CurrentGroup returns the name of the active group, or "" when the page has
// no group choices. The layout shows it in the top bar's group switcher.
func (p Page) CurrentGroup() string {
	for _, group := range p.Groups {
		if group.Current {
			return group.Name
		}
	}
	return ""
}

// The bottom-bar destinations.
const (
	TabGroups   Tab = "groups"
	TabWeek     Tab = "week"
	TabLive     Tab = "live"
	TabPickEm   Tab = "pickem"
	TabResearch Tab = "research"
	TabRecord   Tab = "record"
	TabDocs     Tab = "docs"
)

// maxNavTabs caps the bottom bar so one-word icon tabs stay legible on a
// phone. Tests guard navTabs against growing past this limit.
const maxNavTabs = 5

// navTabs is the bottom bar in display order. The Week link is filled in per
// page because it names the active group.
var navTabs = []NavTab{
	{Tab: TabWeek, Label: "Week", Href: "/", Icon: "calendar"},
	{Tab: TabLive, Label: "Live", Href: "/live", Icon: "signal"},
	{Tab: TabResearch, Label: "Build", Href: "/build", Icon: "build"},
}

// Tabs returns the bottom bar with the page's own tab marked current.
func (p Page) Tabs() []NavTab {
	tabs := make([]NavTab, len(navTabs))
	for i, tab := range navTabs {
		tab.Current = tab.Tab == p.Tab
		if tab.Tab == TabWeek {
			tab.Href = p.weekHref()
		}
		tabs[i] = tab
	}
	return tabs
}

// weekHref points Week at the active group, falling back to the group list
// when the page has no group choices.
func (p Page) weekHref() string {
	for _, group := range p.Groups {
		if group.Current {
			return fmt.Sprintf("/groups/%d/week", group.ID)
		}
	}
	return "/"
}

// Label returns the tab's display name.
func (t Tab) Label() string {
	for _, tab := range navTabs {
		if tab.Tab == t {
			return tab.Label
		}
	}
	return string(t)
}

// Initials returns up to two uppercase letters from a name for its avatar.
func Initials(name string) string {
	initials := make([]rune, 0, 2)
	for word := range strings.FieldsSeq(name) {
		initials = append(initials, unicode.ToUpper([]rune(word)[0]))
		if len(initials) == 2 {
			break
		}
	}
	return string(initials)
}
