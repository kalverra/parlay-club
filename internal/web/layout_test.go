package web_test

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

func TestLayoutRendersBottomTabs(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "record", webui.Page{
		Title:  "Record Book",
		Tab:    webui.TabRecord,
		Groups: []webui.GroupOption{{ID: 7, Name: "Sunday Parlay Club", Current: true}},
	})

	nav := regexp.MustCompile(`(?s)<nav\s+[^>]*aria-label="Main".*?</nav>`).FindString(out)
	require.NotEmpty(t, nav, "the page renders the bottom tab bar")

	for _, label := range []string{"Week", "Live", "Build"} {
		assert.Contains(t, nav, ">"+label+"</a")
	}
	for _, label := range []string{"Groups", "This week", "Pick-Em", "Record", "Docs"} {
		assert.NotContains(t, nav, ">"+label+"</a")
	}

	assert.Contains(t, nav, `href="/groups/7/week"`, "Week names the active group")
	assert.Contains(t, nav, `href="/live"`, "the Live tab links to /live")
	assert.Contains(t, nav, `href="/build"`, "the Build tab links to /build")
	assert.Equal(t, 3, strings.Count(nav, "<svg"), "every tab carries an icon")

	assert.Contains(t, nav, "grid-flow-col auto-cols-fr", "the bar shares width across however many tabs exist")
	assert.NotContains(
		t,
		nav,
		"max-w-3xl grid-cols-3",
		"the bottom bar no longer hardcodes three columns",
	)
	assert.NotContains(t, nav, `aria-current="page"`, "Record is outside the bar so nothing is falsely current")
}

func TestLayoutMarksTheCurrentBottomTab(t *testing.T) {
	t.Parallel()

	groups := []webui.GroupOption{{ID: 7, Name: "Sunday Parlay Club", Current: true}}
	tests := []struct {
		name   string
		tab    webui.Tab
		groups []webui.GroupOption
		want   string
	}{
		{"week", webui.TabWeek, groups, "/groups/7/week"},
		{"live", webui.TabLive, nil, "/live"},
		{"research", webui.TabResearch, nil, "/build"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			out := renderPage(t, "slip", webui.Page{
				Title:  "Slip",
				Tab:    test.tab,
				Groups: test.groups,
			})

			assert.Equal(t, 1, strings.Count(out, `aria-current="page"`))
			current := regexp.MustCompile(`(?s)<a\s+href="([^"]+)"[^>]*aria-current="page"`)
			match := current.FindStringSubmatch(out)
			require.Len(t, match, 2)
			assert.Equal(t, test.want, match[1])
		})
	}
}

func TestLayoutLeavesNoTabCurrentOutsideTheBar(t *testing.T) {
	t.Parallel()

	for _, tab := range []webui.Tab{webui.TabGroups, webui.TabPickEm, webui.TabRecord, webui.TabDocs} {
		out := renderPage(t, "record", webui.Page{
			Title:  "Record Book",
			Tab:    tab,
			Groups: []webui.GroupOption{{ID: 7, Name: "Sunday Parlay Club", Current: true}},
		})
		nav := regexp.MustCompile(`(?s)<nav\s+[^>]*aria-label="Main".*?</nav>`).FindString(out)
		require.NotEmpty(t, nav, "tab %q keeps the bottom bar", tab)
		assert.NotContains(t, nav, `aria-current="page"`, "tab %q is not in the bar", tab)
	}
}

func TestLayoutStacksThePickDockAboveTheTabBar(t *testing.T) {
	t.Parallel()

	page := webui.Page{
		Title: "Record Book",
		Tab:   webui.TabRecord,
	}
	out := renderPage(t, "record", page)

	nav := regexp.MustCompile(`(?s)<nav\s+[^>]*aria-label="Main".*?</nav>`).FindString(out)
	require.NotEmpty(t, nav, "the page renders the bottom tab bar")
	assert.Contains(t, nav, "ui-tab-bar", "the bottom bar shares the tab-bar height contract")
	assert.Contains(t, nav, "pb-[env(safe-area-inset-bottom)]", "the bottom bar still clears the home indicator")

	tabClasses := make([]string, 0, len(page.Tabs()))
	for _, tab := range regexp.MustCompile(`(?s)<a\s+href="[^"]+"\s+class="([^"]+)"`).FindAllStringSubmatch(nav, -1) {
		if strings.Contains(tab[1], "text-center") {
			tabClasses = append(tabClasses, tab[1])
		}
	}
	require.Len(t, tabClasses, len(page.Tabs()), "every rendered tab link is checked")
	for _, class := range tabClasses {
		assert.Contains(t, class, "min-h-11", "tab links meet the 44px tap floor")
		assert.Contains(t, class, "justify-center", "tab links stay vertically centered")
	}

	raw, err := fs.ReadFile(assets.Templates, "templates/partials.html")
	require.NoError(t, err)
	dockTag := regexp.MustCompile(`(?s)<div\s+id="pick-dock"[^>]*>`).FindString(string(raw))
	require.NotEmpty(t, dockTag, "the pick dock partial renders")
	assert.Contains(
		t,
		dockTag,
		`class="ui-pick-dock fixed inset-x-0 z-20`,
		"the pick dock carries the stacking hook",
	)
	assert.NotContains(
		t,
		dockTag,
		"bottom-0",
		"the component rule owns the dock's bottom offset so the tab bar pushes it up",
	)
}

func TestLayoutHeaderLinksMeetTouchTargetFloor(t *testing.T) {
	t.Parallel()

	home := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})
	homeTag := regexp.MustCompile(`(?s)<a\s+href="/"[^>]*aria-label="Home"[^>]*>`).FindString(home)
	require.NotEmpty(t, homeTag)
	assert.Contains(t, homeTag, "h-11 w-11", "the Home link gets a 44px square hit area")

	back := renderPage(t, "slip", webui.Page{
		Title: "Manage slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Back:  &webui.BackLink{Href: "/slips/7"},
	})
	backTag := regexp.MustCompile(`(?s)<a\s+href="/slips/7"[^>]*aria-label="Back"[^>]*>`).FindString(back)
	require.NotEmpty(t, backTag)
	assert.Contains(t, backTag, "h-11 w-11", "the Back link gets a 44px square hit area")
}

func TestLayoutMarksTheResearchTab(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{Title: "Build", Tab: webui.TabResearch, Wide: true})

	assert.Contains(t, out, `href="/build"`)
	assert.Contains(t, out, "max-w-6xl")
	assert.Equal(t, 1, strings.Count(out, `aria-current="page"`))

	current := regexp.MustCompile(`<a\s+href="([^"]+)"[^>]*aria-current="page"`)
	match := current.FindStringSubmatch(out)
	require.Len(t, match, 2)
	assert.Equal(t, "/build", match[1])
}

func TestLayoutWidensForATwoPanePage(t *testing.T) {
	t.Parallel()

	narrow := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	assert.Contains(t, narrow, "max-w-3xl")
	assert.NotContains(t, narrow, "max-w-6xl")

	wide := renderPage(t, "slip", webui.Page{Title: "Pick", Wide: true})
	assert.Contains(t, wide, "max-w-6xl")
	assert.NotContains(t, wide, "max-w-3xl")
	assert.Contains(t, wide, "lg:h-[calc(100dvh-3.5rem)]", "the wide page owns the viewport")
	assert.Contains(t, wide, "lg:pb-4", "a wide page without tabs keeps the standard bottom gutter")
	assert.NotContains(t, wide, "8.5rem", "pick pages reserve the measured dock height instead of a fixed value")

	wideWithTabs := renderPage(t, "slip", webui.Page{Title: "Build", Tab: webui.TabResearch, Wide: true})
	assert.Contains(t, wideWithTabs, "lg:pb-[calc(var(--tab-bar-h)+1rem)]",
		"wide pages with the fixed tab bar leave room for it")
}

func TestLayoutLinksAssets(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})

	assert.Contains(t, out, "/static/app.css?v=")
	assert.Contains(t, out, "/static/app.js?v=")

	urls := regexp.MustCompile(`/static/[^"]+`).FindAllString(out, -1)
	require.NotEmpty(t, urls)

	for _, url := range urls {
		name, query, found := strings.Cut(strings.TrimPrefix(url, "/static/"), "?")
		assert.True(t, found, "asset URL %s has no cache-busting query", url)
		assert.NotEmpty(t, query)

		// The template names the vendored file, so check it was really vendored.
		_, err := fs.Stat(assets.Static, "static/"+name)
		require.NoError(t, err, "template links missing asset %s", url)
	}
}

func TestLayoutShipsTheInstallShell(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title:     "Slip",
		Tab:       webui.TabWeek,
		WeekLabel: "Week 9",
	})
	assert.Contains(t, out, `<link rel="manifest" href="/manifest.webmanifest">`)
	assert.Regexp(t, `<link rel="apple-touch-icon" sizes="180x180" href="/static/icon-180\.png\?v=[0-9a-f]{10}">`, out)
	assert.Contains(t, out, `<meta name="apple-mobile-web-app-capable" content="yes">`)
	assert.Contains(t, out, `<meta name="apple-mobile-web-app-title" content="Parlay Club">`)
	assert.Contains(t, out, `<meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">`)

	assert.Contains(t, out, "pt-[env(safe-area-inset-top)]", "the header clears the notch")
	assert.Contains(t, out, "pb-[env(safe-area-inset-bottom)]", "the bottom bar clears the home indicator")
	// Content has to clear both fixed bars, not just one.
	clearance := "pb-[calc(8.5rem+env(safe-area-inset-bottom))]"
	assert.Contains(t, out, clearance, "content clears the dock stacked on the bar")
}

func TestLayoutUsesPhoneCompactShell(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title:     "Slip",
		Tab:       webui.TabWeek,
		WeekLabel: "Week 9",
		User:      &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})

	assert.Contains(t, out, "h-12 w-full", "the phone header trims to 48px")
	assert.Contains(t, out, "sm:h-14", "the header restores its desktop height")
	assert.Contains(t, out, "px-2.5 pt-2.5 sm:px-4 sm:pt-4", "main uses phone-compact gutters")
	assert.Contains(t, out, "min-h-11", "header controls keep the 44px tap floor")
	assert.Contains(t, out, "pb-[calc(8.5rem+env(safe-area-inset-bottom))]",
		"content still clears the dock stacked on the tab bar")
}

// The dock and the tab bar are both fixed to the bottom, so one shared token
// must own the height between them.
func TestLayoutTabBarAndDockShareOneHeightToken(t *testing.T) {
	t.Parallel()

	sheet, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	// The minified sheet is one long line, so match quietly instead of letting
	// a failed assert try to print it.
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`--tab-bar-h:`),
		regexp.MustCompile(`\.ui-tab-bar\{[^}]*height:calc\(var\(--tab-bar-h\)`),
		regexp.MustCompile(`\.ui-pick-dock\{[^}]*margin-bottom:0`),
		regexp.MustCompile(`body:has\(\.ui-tab-bar\) \.ui-pick-dock\{[^}]*bottom:calc\(var\(--tab-bar-h\)`),
		regexp.MustCompile(`\.ui-pick-page>\.ui-pick-dock\{[^}]*position:static`),
	} {
		assert.True(t, want.Match(sheet), "app.css is missing %s", want)
	}

	out := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	assert.Contains(t, out, "ui-tab-bar", "the tab bar takes its height from the shared token")
}

func TestLayoutTopBar(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title:     "Slip",
		Tab:       webui.TabWeek,
		WeekLabel: "Week 9",
		User:      &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})

	assert.Contains(t, out, `href="/"`)
	assert.Contains(t, out, "ui-site-header")
	assert.Contains(t, out, `aria-label="Home"`)
	assert.Contains(t, out, `data-app-header`)
	assert.NotContains(t, out, "data-back")
	assert.NotContains(t, out, `data-theme-cycle`)
	assert.NotContains(t, out, `data-theme-label`)
	assert.Contains(t, out, ">Week 9</span>")
	assert.NotContains(t, out, `id="slip-switcher"`)
	assert.Contains(t, out, `href="/me"`)
	assert.Contains(t, out, `title="Adam Hamrick"`)
	assert.Contains(t, out, ">AH</span")
	assert.Contains(t, out, "bg-sky-500")
}

func TestLayoutUniversalSearchChrome(t *testing.T) {
	t.Parallel()

	anon := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	for _, id := range []string{
		"universal-search-trigger",
		"universal-search-dialog",
		"universal-search-q",
		"universal-search-results",
	} {
		assert.NotContains(t, anon, `id="`+id+`"`)
	}
	assert.NotContains(t, anon, `data-track="open-search"`)
	assert.NotContains(t, anon, `data-track="close-search"`)

	plainSignedIn := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})
	assert.Contains(t, plainSignedIn, `id="universal-search-trigger"`)
	assert.Contains(t, plainSignedIn, `id="universal-search-dialog"`)
	assert.Contains(t, plainSignedIn, `hx-get="/search/results"`)

	authed := renderPage(t, "slip", webui.Page{
		Title:     "Slip",
		Tab:       webui.TabWeek,
		WeekLabel: "Week 9",
		User:      &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Bankroll:  &webui.BankrollChrome{Configured: true, BalanceLabel: "$142"},
		Search: &webui.SearchContext{
			SlipID:     7,
			BuildMode:  true,
			ReturnPath: "/build?slip_id=7",
			BoostQuery: "bb=1&bp=2",
		},
	})
	assert.Contains(t, authed, `id="universal-search-trigger"`)
	assert.Contains(t, authed, `data-track="open-search"`)
	assert.Contains(t, authed, `aria-label="Search games, players, and lines"`)
	assert.Contains(t, authed, `aria-controls="universal-search-dialog"`)
	assert.Contains(t, authed, "h-11 w-11")
	assert.Contains(t, authed, "md:w-56")
	assert.Contains(t, authed, ">Search…</span>")
	assert.Contains(t, authed, "⌘K")

	triggerIdx := strings.Index(authed, `id="universal-search-trigger"`)
	bankrollIdx := strings.Index(authed, `id="header-bankroll-link"`)
	avatarIdx := strings.Index(authed, `href="/me"`)
	require.Greater(t, triggerIdx, -1)
	require.Greater(t, bankrollIdx, -1)
	require.Greater(t, avatarIdx, -1)
	assert.Less(t, triggerIdx, bankrollIdx, "the search trigger sits before the balance pill")
	assert.Less(t, bankrollIdx, avatarIdx, "the balance pill sits immediately before the avatar")

	assert.Contains(t, authed, `id="universal-search-dialog"`)
	assert.Contains(t, authed, `class="leg-sheet leg-sheet--top"`)
	assert.Contains(t, authed, `id="universal-search-q"`)
	assert.Contains(t, authed, `type="search"`)
	assert.Contains(t, authed, "autofocus")
	assert.Contains(t, authed, `data-track="close-search"`)
	assert.Contains(t, authed, "data-close-search-dialog")
	assert.Contains(t, authed, "data-search-results-url=")
	assert.Contains(t, authed, `hx-trigger="input changed delay:150ms, search, search-open from:body"`)
	assert.Contains(t, authed, `hx-sync="this:replace"`)
	assert.Contains(t, authed, `id="universal-search-results"`)
	for _, want := range []string{
		"from=%2Fbuild%3Fslip_id%3D7",
		"slip_id=7",
		"build=1",
		"bb=1",
		"bp=2",
	} {
		assert.Contains(t, authed, want)
	}
}

func TestLayoutHeaderUniversalSearchFitsPhoneWidth(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title:     "Slip",
		Tab:       webui.TabWeek,
		WeekLabel: "Week 9",
		User:      &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Groups: []webui.GroupOption{
			{ID: 1, Name: "Sunday Parlay Club", Current: true},
			{ID: 2, Name: "Travel Pool"},
		},
	})

	assert.Contains(t, out, "gap-1.5 px-2.5 sm:h-14 sm:gap-2 sm:px-3")
	assert.NotContains(t, out, `<span class="flex-1"></span>`)
	assert.Contains(t, out, `class="ml-auto flex shrink-0 items-center gap-1.5 sm:gap-2"`)

	weekTag := regexp.MustCompile(`<span[^>]*>Week 9</span>`).FindString(out)
	require.NotEmpty(t, weekTag)
	assert.Contains(t, weekTag, "hidden")
	assert.Contains(t, weekTag, "sm:inline-block", "the week label yields phone header room")
	assert.Contains(t, out, "max-w-36", "the group switcher stays bounded on phones")
}

func TestLayoutBackArrowReplacesHome(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title: "Manage slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Back:  &webui.BackLink{Href: "/slips/7"},
	})

	assertBackLink(t, out, "/slips/7")
	assert.Contains(t, out, `data-app-header`)
	assert.Contains(t, out, `aria-label="Back"`)
	assert.Contains(t, out, `title="Back"`)
	assert.NotContains(t, out, `aria-label="Home"`)
}

func TestAvatarShowsPicture(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User: &webui.User{
			Name:        "Adam Hamrick",
			Initials:    "AH",
			AvatarClass: "bg-sky-500",
			PictureURL:  "https://example.com/ada.png",
		},
	})

	assert.Contains(t, out, `src="https://example.com/ada.png"`)
	assert.Contains(t, out, `referrerpolicy="no-referrer"`)
	assert.NotContains(t, out, ">AH</span")
}

func TestAvatarFallsBackToInitials(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})

	assert.Contains(t, out, ">AH</span")
	assert.Contains(t, out, "bg-sky-500")
	assert.NotContains(t, out, "<img")
}

func TestLayoutGroupSwitcher(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Groups: []webui.GroupOption{
			{ID: 1, Name: "Just me"},
			{ID: 2, Name: "Sunday Parlay Club", Current: true},
		},
	})

	assert.Contains(t, out, `data-group-switcher`)
	assert.Contains(t, out, ">Sunday Parlay Club</span>")
	assert.Contains(t, out, "Your groups")
	assert.Contains(t, out, `hx-post="/groups/switch"`)
	assert.Contains(t, out, `name="group_id" value="1"`)
	assert.Contains(t, out, `name="group_id" value="2"`)
	assert.Contains(t, out, `href="/groups"`)
}

func TestLayoutShowsGroupSwitcherForOneGroup(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{
		Title:  "Slip",
		Tab:    webui.TabWeek,
		User:   &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Groups: []webui.GroupOption{{ID: 1, Name: "Just me", Current: true}},
	})

	assert.Contains(t, out, `data-group-switcher`)
	assert.Contains(t, out, ">Just me</span>")
	assert.Contains(t, out, "Your groups")
	assert.Contains(t, out, `href="/groups/1/week"`, "the lone group links to its week page")
	assert.Contains(t, out, ">Active</span", "the lone group is marked active")
	assert.Contains(t, out, `href="/groups"`, "a lone group can still reach group management")
	assert.Contains(t, out, "Manage groups")
	assert.NotContains(t, out, `hx-post="/groups/switch"`, "a lone group has nothing to switch to")
	assert.Contains(t, out, "max-w-36", "the switcher stays bounded on phones")
}

func TestLayoutWithoutUser(t *testing.T) {
	t.Parallel()

	out := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})

	assert.NotContains(t, out, `href="/me"`)
}

func TestPlaceholderPages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		file    string
		tab     webui.Tab
		heading string
		message string
		h1HTML  string
	}{
		{
			"slip",
			"slip",
			webui.TabWeek,
			"Slip",
			"Slip contents show up here once the season starts.",
			`<h1 class="font-display text-lg font-semibold leading-tight sm:text-xl">Slip</h1>`,
		},
		{
			"record",
			"record",
			webui.TabRecord,
			"Record Book",
			"Join or create a group to see its Record Book.",
			`<h1 class="font-display text-lg font-semibold leading-tight sm:text-xl">Record Book</h1>`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			out := renderPage(t, test.file, webui.Page{Title: test.heading, Tab: test.tab})

			assert.Contains(t, out, "<title>"+test.heading+" · Sunday Parlay Club</title>")
			assert.Contains(t, out, test.h1HTML)
			assert.Contains(t, out, test.message)
		})
	}
}

func TestLayoutHeaderBankrollAndShareCapture(t *testing.T) {
	t.Parallel()

	anon := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	assert.NotContains(t, anon, `id="header-bankroll-link"`)
	assert.NotContains(t, anon, `id="bug-report-trigger"`)
	assert.NotContains(t, anon, `id="bug-report-dialog"`)
	assert.NotContains(t, anon, "html2canvas")

	authed := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Bankroll: &webui.BankrollChrome{
			Configured:   true,
			BalanceLabel: "$142",
		},
	})
	assert.NotContains(t, authed, `id="bug-report-trigger"`)
	assert.NotContains(t, authed, `id="bug-report-dialog"`)
	assert.NotContains(t, authed, `<dialog id="bug-report-dialog"`)
	assert.Contains(t, authed, `id="header-bankroll-link"`)
	assert.Contains(t, authed, `href="/bankroll"`)
	assert.Contains(t, authed, `hx-get="/bankroll/badge"`)
	assert.Contains(t, authed, `hx-trigger="wager-saved from:body, bankroll-updated from:body"`)
	assert.Contains(t, authed, `hx-swap="outerHTML"`)
	assert.Contains(t, authed, `aria-label="Bankroll: $142"`)
	assert.Contains(t, authed, `>$142</a>`)
	assert.Contains(t, authed, `data-html2canvas-src="/static/html2canvas-pro.min.js`)

	bodyTag := regexp.MustCompile(`<body[^>]*>`).FindString(authed)
	require.NotEmpty(t, bodyTag)
	assert.Contains(t, bodyTag, `data-html2canvas-src="/static/html2canvas-pro.min.js`)

	bankrollIdx := strings.Index(authed, `id="header-bankroll-link"`)
	avatarIdx := strings.Index(authed, `href="/me"`)
	require.Greater(t, bankrollIdx, -1)
	require.Greater(t, avatarIdx, -1)
	assert.Less(t, bankrollIdx, avatarIdx, "the balance pill sits immediately before the avatar")

	unconfigured := renderPage(t, "slip", webui.Page{
		Title:    "Slip",
		Tab:      webui.TabWeek,
		User:     &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		Bankroll: &webui.BankrollChrome{BalanceLabel: "Bankroll"},
	})
	assert.Contains(t, unconfigured, `id="header-bankroll-link"`)
	assert.Contains(t, unconfigured, `aria-label="Bankroll"`)
	assert.Contains(t, unconfigured, `>Bankroll</a>`)
}

func TestHeaderBankrollLinkReflectsStore(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    store,
		Bankroll: bankroll.New(store),
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
	})
	get := func() string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/docs",
			nil,
		))
		require.Equal(t, http.StatusOK, recorder.Code)
		return recorder.Body.String()
	}

	before := get()
	assert.Contains(t, before, `id="header-bankroll-link"`)
	assert.Contains(t, before, `aria-label="Bankroll"`)
	assert.Contains(t, before, `>Bankroll</a>`)

	_, err = store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID: user.ID,
		Kind:   db.BankrollEntryDeposit,
		Amount: 200,
	})
	require.NoError(t, err)

	after := get()
	assert.Contains(t, after, `aria-label="Bankroll: $200"`)
	assert.Contains(t, after, `>$200</a>`)
}

func TestLayoutPushPromptBanner(t *testing.T) {
	t.Parallel()

	anon := renderPage(t, "slip", webui.Page{
		Title:         "Slip",
		Tab:           webui.TabWeek,
		PushPublicKey: "BTestPublicKey",
	})
	assert.NotContains(t, anon, "data-push-prompt")

	noKey := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})
	assert.NotContains(t, noKey, "data-push-prompt")

	authed := renderPage(t, "slip", webui.Page{
		Title:         "Slip",
		Tab:           webui.TabWeek,
		User:          &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
		PushPublicKey: "BTestPublicKey",
	})
	assert.Contains(t, authed, "data-push-prompt")
	assert.Contains(t, authed, `data-public-key="BTestPublicKey"`)
	assert.Contains(t, authed, "data-push-prompt-on")
	assert.Contains(t, authed, "data-push-prompt-ios")
	assert.Contains(t, authed, "data-push-prompt-dismiss")

	promptIdx := strings.Index(authed, "data-push-prompt")
	mainIdx := strings.Index(authed, "<main")
	require.Greater(t, promptIdx, -1)
	require.Greater(t, mainIdx, -1)
	assert.Less(t, promptIdx, mainIdx, "push prompt should render above <main>")
}

func TestLayoutMatchesAppJSBodyHTML2CanvasSource(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `document.body?.getAttribute("data-html2canvas-src")`)
	assert.NotContains(t, script, `getElementById("bug-report-trigger")`)
	assert.NotContains(t, script, `getElementById("bug-report-dialog")`)

	authed := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Adam Hamrick", Initials: "AH", AvatarClass: "bg-sky-500"},
	})
	assert.Contains(t, authed, `data-html2canvas-src="/static/html2canvas-pro.min.js`)
}

func TestLayoutSandboxDrawerTriggerAndDialog(t *testing.T) {
	t.Parallel()

	anon := renderPage(t, "slip", webui.Page{Title: "Slip", Tab: webui.TabWeek})
	nonSandbox := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Ada", Initials: "AD", AvatarClass: "bg-sky-500"},
	})
	for _, out := range []string{anon, nonSandbox} {
		assert.NotContains(t, out, `id="sandbox-drawer-trigger"`)
		assert.NotContains(t, out, `id="sandbox-drawer-dialog"`)
		assert.NotContains(t, out, `id="sandbox-drawer-body"`)
		assert.NotContains(t, out, `/dev/sandbox/drawer`)
		assert.NotContains(t, out, `data-close-sandbox-drawer`)
	}

	sandboxed := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Ada", Initials: "AD", AvatarClass: "bg-sky-500"},
		Sandbox: &webui.SandboxChrome{
			StageLabel:  "Before",
			PersonaName: "Ada",
		},
	})
	assert.Contains(t, sandboxed, `id="sandbox-drawer-trigger"`)
	assert.Contains(t, sandboxed, `hx-get="/dev/sandbox/drawer"`)
	assert.Contains(t, sandboxed, `hx-target="#sandbox-drawer-body"`)
	assert.Contains(t, sandboxed, `Before · Ada`)
	assert.Contains(t, sandboxed, `<dialog id="sandbox-drawer-dialog" class="leg-sheet"`)
	assert.Contains(t, sandboxed, `id="sandbox-drawer-body"`)
	assert.Contains(t, sandboxed, `data-close-sandbox-drawer`)
}

func TestLayoutMatchesAppJSSandboxDrawerIDs(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)

	matches := regexp.MustCompile(`getElementById\("(sandbox-drawer-[^"]+)"\)`).
		FindAllStringSubmatch(string(source), -1)
	require.NotEmpty(t, matches)

	sandboxed := renderPage(t, "slip", webui.Page{
		Title: "Slip",
		Tab:   webui.TabWeek,
		User:  &webui.User{Name: "Ada", Initials: "AD", AvatarClass: "bg-sky-500"},
		Sandbox: &webui.SandboxChrome{
			StageLabel:  "Before",
			PersonaName: "Ada",
		},
	})

	for _, match := range matches {
		id := match[1]
		assert.Contains(
			t,
			sandboxed,
			`id="`+id+`"`,
			"app.js references #%s which is missing from rendered layout/dialog",
			id,
		)
	}
	assert.Contains(t, string(source), "data-close-sandbox-drawer")
}

func TestLayoutThemeSSR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		theme      webui.ThemeID
		wantID     string
		wantScheme string
		wantColor  string
	}{
		{
			name:       "default theme",
			wantID:     "paper-turf",
			wantScheme: "dark",
			wantColor:  "#0f1e16",
		},
		{
			name:       "redzone theme",
			theme:      webui.ThemeRedZone,
			wantID:     "redzone",
			wantScheme: "dark",
			wantColor:  "#090a0c",
		},
		{
			name:       "almanac theme",
			theme:      webui.ThemeAlmanac,
			wantID:     "almanac",
			wantScheme: "light",
			wantColor:  "#fff8e7",
		},
		{
			name:       "thanksgiving theme",
			theme:      webui.ThemeThanksgiving,
			wantID:     "thanksgiving",
			wantScheme: "dark",
			wantColor:  "#2a150c",
		},
		{
			name:       "christmas theme",
			theme:      webui.ThemeChristmas,
			wantID:     "christmas",
			wantScheme: "dark",
			wantColor:  "#7f1d1d",
		},
		{
			name:       "invalid theme falls back to paper-turf",
			theme:      webui.ThemeID("evil"),
			wantID:     "paper-turf",
			wantScheme: "dark",
			wantColor:  "#0f1e16",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			out := renderPage(t, "slip", webui.Page{
				Title: "Slip",
				Tab:   webui.TabWeek,
				Theme: webui.ThemeChoice{Active: test.theme, Saved: webui.ThemePaperTurf},
			})

			assert.Contains(t, out, `data-theme="`+test.wantID+`"`)
			assert.Contains(t, out, `<meta name="color-scheme" content="`+test.wantScheme+`">`)
			assert.Contains(t, out, `<meta name="theme-color" content="`+test.wantColor+`">`)
		})
	}
}

func TestProfileThemePickerCarriesHolidayState(t *testing.T) {
	t.Parallel()

	plain := renderPage(t, "profile", webui.Page{
		Title:     "Profile",
		WeekLabel: "Week 9",
		Theme:     webui.ThemeChoice{Active: webui.ThemeRedZone, Saved: webui.ThemeRedZone},
	})
	assert.Contains(t, plain, `data-theme-picker`)
	assert.Contains(t, plain, `data-theme-saved="redzone"`)
	assert.Contains(t, plain, `data-theme-option="paper-turf"`)
	assert.Contains(t, plain, `data-theme-option="redzone"`)
	assert.Contains(t, plain, `data-theme-option="almanac"`)
	assert.NotContains(t, plain, `data-holiday-key`)
	assert.NotContains(t, plain, `data-holiday-theme`)
	assert.NotContains(t, plain, `data-holiday-option`)

	holiday := renderPage(t, "profile", webui.Page{
		Title:     "Profile",
		WeekLabel: "Week 9",
		Theme: webui.ThemeChoice{
			Active:  webui.ThemeChristmas,
			Saved:   webui.ThemeRedZone,
			Holiday: &webui.Holiday{Key: "christmas-2026", Theme: webui.ThemeChristmas},
		},
	})
	assert.Contains(t, holiday, `data-theme-saved="redzone"`)
	assert.Contains(t, holiday, `data-holiday-key="christmas-2026"`)
	assert.Contains(t, holiday, `data-holiday-theme="christmas"`)
	assert.Contains(t, holiday, `data-holiday-option="christmas-2026"`)
}

// renderPage parses the layout and one page file the way the server does, then
// returns the HTML.
func renderPage(t *testing.T, page string, data webui.Page) string {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	var value any = data
	switch page {
	case "home":
		value = webui.HomePage{Page: data}
	case "slip":
		value = webui.SlipPage{Page: data}
	case "record":
		value = webui.RecordPage{Page: data}
	case "profile":
		value = webui.ProfilePage{Page: data}
	}

	html, err := renderer.Render(page, value)
	require.NoError(t, err)

	return string(html)
}
