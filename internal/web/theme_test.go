package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestThemeFromRequest(t *testing.T) {
	t.Parallel()

	assert.Equal(t, webui.ThemePaperTurf, webui.ThemeFromRequest(nil).Theme().ID)

	tests := []struct {
		name        string
		cookieValue string
		hasCookie   bool
		wantID      webui.ThemeID
		wantLabel   string
		wantScheme  string
		wantColor   string
	}{
		{
			name:       "no cookie defaults to paper-turf",
			hasCookie:  false,
			wantID:     webui.ThemePaperTurf,
			wantLabel:  "Paper & Turf",
			wantScheme: "dark",
			wantColor:  "#0f1e16",
		},
		{
			name:        "paper-turf cookie",
			hasCookie:   true,
			cookieValue: "paper-turf",
			wantID:      webui.ThemePaperTurf,
			wantLabel:   "Paper & Turf",
			wantScheme:  "dark",
			wantColor:   "#0f1e16",
		},
		{
			name:        "redzone cookie",
			hasCookie:   true,
			cookieValue: "redzone",
			wantID:      webui.ThemeRedZone,
			wantLabel:   "RedZone",
			wantScheme:  "dark",
			wantColor:   "#090a0c",
		},
		{
			name:        "almanac cookie",
			hasCookie:   true,
			cookieValue: "almanac",
			wantID:      webui.ThemeAlmanac,
			wantLabel:   "90s Almanac",
			wantScheme:  "light",
			wantColor:   "#fff8e7",
		},
		{
			name:        "empty cookie falls back to default",
			hasCookie:   true,
			cookieValue: "",
			wantID:      webui.ThemePaperTurf,
			wantLabel:   "Paper & Turf",
			wantScheme:  "dark",
			wantColor:   "#0f1e16",
		},
		{
			name:        "invalid cookie falls back to default",
			hasCookie:   true,
			cookieValue: "evil",
			wantID:      webui.ThemePaperTurf,
			wantLabel:   "Paper & Turf",
			wantScheme:  "dark",
			wantColor:   "#0f1e16",
		},
		{
			name:        "christmas cookie is not a permanent pick",
			hasCookie:   true,
			cookieValue: "christmas",
			wantID:      webui.ThemePaperTurf,
			wantLabel:   "Paper & Turf",
			wantScheme:  "dark",
			wantColor:   "#0f1e16",
		},
		{
			name:        "uppercase cookie is rejected",
			hasCookie:   true,
			cookieValue: "REDZONE",
			wantID:      webui.ThemePaperTurf,
			wantLabel:   "Paper & Turf",
			wantScheme:  "dark",
			wantColor:   "#0f1e16",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if test.hasCookie {
				req.AddCookie(&http.Cookie{
					Name:     webui.ThemeCookie,
					Value:    test.cookieValue,
					Secure:   true,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}

			got := webui.ThemeFromRequest(req)
			theme := got.Theme()
			assert.Equal(t, test.wantID, got.Active)
			assert.Equal(t, test.wantID, got.Saved)
			assert.Nil(t, got.Holiday)
			assert.Equal(t, test.wantID, theme.ID)
			assert.Equal(t, test.wantLabel, theme.Label)
			assert.Equal(t, test.wantScheme, theme.ColorScheme)
			assert.Equal(t, test.wantColor, theme.ThemeColor)
		})
	}
}

func TestHolidayOnChristmas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		now       time.Time
		wantOn    bool
		wantKey   string
		wantTheme webui.ThemeID
	}{
		{
			name:   "minute before start",
			now:    time.Date(2026, time.December, 15, 4, 59, 0, 0, time.UTC),
			wantOn: false,
		},
		{
			name:      "start moment",
			now:       time.Date(2026, time.December, 15, 5, 0, 0, 0, time.UTC),
			wantOn:    true,
			wantKey:   "christmas-2026",
			wantTheme: webui.ThemeChristmas,
		},
		{
			name:      "minute after start",
			now:       time.Date(2026, time.December, 15, 5, 1, 0, 0, time.UTC),
			wantOn:    true,
			wantKey:   "christmas-2026",
			wantTheme: webui.ThemeChristmas,
		},
		{
			name:      "minute before end",
			now:       time.Date(2026, time.December, 27, 4, 59, 0, 0, time.UTC),
			wantOn:    true,
			wantKey:   "christmas-2026",
			wantTheme: webui.ThemeChristmas,
		},
		{
			name:   "end moment",
			now:    time.Date(2026, time.December, 27, 5, 0, 0, 0, time.UTC),
			wantOn: false,
		},
		{
			name:   "minute after end",
			now:    time.Date(2026, time.December, 27, 5, 1, 0, 0, time.UTC),
			wantOn: false,
		},
		{
			name:      "server clock already on the next UTC day inside the window",
			now:       time.Date(2026, time.December, 27, 2, 0, 0, 0, time.UTC),
			wantOn:    true,
			wantKey:   "christmas-2026",
			wantTheme: webui.ThemeChristmas,
		},
		{
			name:   "server clock already on the next UTC day before the window",
			now:    time.Date(2026, time.December, 15, 2, 0, 0, 0, time.UTC),
			wantOn: false,
		},
		{
			name:      "previous year",
			now:       time.Date(2025, time.December, 20, 17, 0, 0, 0, time.UTC),
			wantOn:    true,
			wantKey:   "christmas-2025",
			wantTheme: webui.ThemeChristmas,
		},
		{
			name:   "outside the window",
			now:    time.Date(2026, time.July, 4, 17, 0, 0, 0, time.UTC),
			wantOn: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := webui.HolidayOn(test.now)
			require.Equal(t, test.wantOn, ok)
			assert.Equal(t, test.wantKey, got.Key)
			assert.Equal(t, test.wantTheme, got.Theme)
		})
	}
}

func TestHolidayOnThanksgiving(t *testing.T) {
	t.Parallel()

	// 2024's November 1 is a Friday, 2029's is a Thursday, and 2026's is a Sunday.
	years := []struct {
		name  string
		start time.Time
		end   time.Time
		key   string
	}{
		{
			name:  "2024_november_1_friday",
			start: time.Date(2024, time.November, 25, 5, 0, 0, 0, time.UTC),
			end:   time.Date(2024, time.December, 3, 5, 0, 0, 0, time.UTC),
			key:   "thanksgiving-2024",
		},
		{
			name:  "2026_november_1_sunday",
			start: time.Date(2026, time.November, 23, 5, 0, 0, 0, time.UTC),
			end:   time.Date(2026, time.December, 1, 5, 0, 0, 0, time.UTC),
			key:   "thanksgiving-2026",
		},
		{
			name:  "2029_november_1_thursday",
			start: time.Date(2029, time.November, 19, 5, 0, 0, 0, time.UTC),
			end:   time.Date(2029, time.November, 27, 5, 0, 0, 0, time.UTC),
			key:   "thanksgiving-2029",
		},
	}

	for _, year := range years {
		t.Run(year.name, func(t *testing.T) {
			t.Parallel()

			tests := []struct {
				name   string
				now    time.Time
				wantOn bool
			}{
				{name: "minute before start", now: year.start.Add(-time.Minute), wantOn: false},
				{name: "start moment", now: year.start, wantOn: true},
				{name: "minute after start", now: year.start.Add(time.Minute), wantOn: true},
				{name: "minute before end", now: year.end.Add(-time.Minute), wantOn: true},
				{name: "end moment", now: year.end, wantOn: false},
				{name: "minute after end", now: year.end.Add(time.Minute), wantOn: false},
			}

			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					t.Parallel()

					got, ok := webui.HolidayOn(test.now)
					require.Equal(t, test.wantOn, ok)
					if test.wantOn {
						assert.Equal(t, year.key, got.Key)
						assert.Equal(t, webui.ThemeThanksgiving, got.Theme)
					} else {
						assert.Empty(t, got.Key)
						assert.Empty(t, got.Theme)
					}
				})
			}
		})
	}

	tests := []struct {
		name   string
		now    time.Time
		wantOn bool
	}{
		{
			name:   "server clock already on the next UTC day inside the window",
			now:    time.Date(2026, time.December, 1, 2, 0, 0, 0, time.UTC),
			wantOn: true,
		},
		{
			name:   "server clock already on the next UTC day before the window",
			now:    time.Date(2026, time.November, 23, 2, 0, 0, 0, time.UTC),
			wantOn: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := webui.HolidayOn(test.now)
			require.Equal(t, test.wantOn, ok)
			if test.wantOn {
				assert.Equal(t, "thanksgiving-2026", got.Key)
				assert.Equal(t, webui.ThemeThanksgiving, got.Theme)
			}
		})
	}
}

func TestThemeLookupWithHoliday(t *testing.T) {
	t.Parallel()

	christmas := time.Date(2026, time.December, 20, 17, 0, 0, 0, time.UTC)
	summer := time.Date(2026, time.July, 4, 17, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		now         time.Time
		withHoliday bool
		cookies     map[string]string
		wantActive  webui.ThemeID
		wantSaved   webui.ThemeID
		wantHoliday string
	}{
		{
			name:        "no cookies shows christmas",
			now:         christmas,
			withHoliday: true,
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemePaperTurf,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "saved paper-turf is replaced by christmas",
			now:         christmas,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "paper-turf"},
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemePaperTurf,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "saved redzone is replaced by christmas",
			now:         christmas,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "redzone"},
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemeRedZone,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "saved almanac is replaced by christmas",
			now:         christmas,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "almanac"},
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemeAlmanac,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "switched off falls back to default",
			now:         christmas,
			withHoliday: true,
			cookies:     map[string]string{webui.HolidayOffCookie: "christmas-2026"},
			wantActive:  webui.ThemePaperTurf,
			wantSaved:   webui.ThemePaperTurf,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "switched off falls back to saved pick",
			now:         christmas,
			withHoliday: true,
			cookies: map[string]string{
				webui.ThemeCookie:      "redzone",
				webui.HolidayOffCookie: "christmas-2026",
			},
			wantActive:  webui.ThemeRedZone,
			wantSaved:   webui.ThemeRedZone,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "switched off last year does not hide this year",
			now:         christmas,
			withHoliday: true,
			cookies: map[string]string{
				webui.ThemeCookie:      "redzone",
				webui.HolidayOffCookie: "christmas-2025",
			},
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemeRedZone,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "forged holiday theme in pc_theme cannot be saved",
			now:         christmas,
			withHoliday: true,
			cookies: map[string]string{
				webui.ThemeCookie:      "christmas",
				webui.HolidayOffCookie: "christmas-2026",
			},
			wantActive:  webui.ThemePaperTurf,
			wantSaved:   webui.ThemePaperTurf,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "forged holiday theme still shows the holiday in window",
			now:         christmas,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "christmas"},
			wantActive:  webui.ThemeChristmas,
			wantSaved:   webui.ThemePaperTurf,
			wantHoliday: "christmas-2026",
		},
		{
			name:        "no middleware ignores the holiday window",
			now:         christmas,
			withHoliday: false,
			cookies:     map[string]string{webui.ThemeCookie: "redzone"},
			wantActive:  webui.ThemeRedZone,
			wantSaved:   webui.ThemeRedZone,
		},
		{
			name:        "no middleware rejects a forged holiday cookie",
			now:         christmas,
			withHoliday: false,
			cookies:     map[string]string{webui.ThemeCookie: "christmas"},
			wantActive:  webui.ThemePaperTurf,
			wantSaved:   webui.ThemePaperTurf,
		},
		{
			name:        "outside the window uses the saved pick",
			now:         summer,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "almanac"},
			wantActive:  webui.ThemeAlmanac,
			wantSaved:   webui.ThemeAlmanac,
		},
		{
			name:        "outside the window rejects a forged holiday cookie",
			now:         summer,
			withHoliday: true,
			cookies:     map[string]string{webui.ThemeCookie: "christmas"},
			wantActive:  webui.ThemePaperTurf,
			wantSaved:   webui.ThemePaperTurf,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var got webui.ThemeChoice
			var handler http.Handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = webui.ThemeFromRequest(r)
			})
			if test.withHoliday {
				handler = webui.WithHoliday(func() time.Time { return test.now })(handler)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			for name, value := range test.cookies {
				req.AddCookie(&http.Cookie{
					Name:     name,
					Value:    value,
					Secure:   true,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}
			handler.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, test.wantActive, got.Active)
			assert.Equal(t, test.wantSaved, got.Saved)
			if test.wantHoliday == "" {
				assert.Nil(t, got.Holiday)
			} else {
				require.NotNil(t, got.Holiday)
				assert.Equal(t, test.wantHoliday, got.Holiday.Key)
				assert.Equal(t, webui.ThemeChristmas, got.Holiday.Theme)
			}
		})
	}
}

func TestHolidayPreviewOverridesTheDate(t *testing.T) {
	t.Parallel()

	summer := time.Date(2026, time.July, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name             string
		preview          string
		wantTheme        webui.ThemeID
		wantHoliday      string
		wantHolidayTheme webui.ThemeID
	}{
		{
			name:             "christmas forces the holiday in summer",
			preview:          "christmas",
			wantTheme:        webui.ThemeChristmas,
			wantHoliday:      "christmas-2026",
			wantHolidayTheme: webui.ThemeChristmas,
		},
		{
			name:             "thanksgiving forces the holiday in summer",
			preview:          "thanksgiving",
			wantTheme:        webui.ThemeThanksgiving,
			wantHoliday:      "thanksgiving-2026",
			wantHolidayTheme: webui.ThemeThanksgiving,
		},
		{
			name:      "empty preview uses the calendar",
			preview:   "",
			wantTheme: webui.ThemeRedZone,
		},
		{
			name:      "unknown preview falls back to the calendar",
			preview:   "halloween",
			wantTheme: webui.ThemeRedZone,
		},
		{
			name:      "permanent theme name is ignored as a preview",
			preview:   "redzone",
			wantTheme: webui.ThemeRedZone,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var got webui.ThemeChoice
			handler := webui.WithHolidayPreview(
				func() time.Time { return summer },
				test.preview,
			)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = webui.ThemeFromRequest(r)
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{
				Name:     webui.ThemeCookie,
				Value:    string(webui.ThemeRedZone),
				Secure:   true,
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			})
			handler.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, test.wantTheme, got.Active)
			assert.Equal(t, webui.ThemeRedZone, got.Saved)
			if test.wantHoliday == "" {
				assert.Nil(t, got.Holiday)
			} else {
				require.NotNil(t, got.Holiday)
				assert.Equal(t, test.wantHoliday, got.Holiday.Key)
				assert.Equal(t, test.wantHolidayTheme, got.Holiday.Theme)
			}
		})
	}
}

func TestPageActiveTheme(t *testing.T) {
	t.Parallel()

	assert.Equal(t, webui.ThemePaperTurf, (webui.Page{}).ActiveTheme().ID)
	assert.Equal(t, webui.ThemeRedZone, (webui.Page{
		Theme: webui.ThemeChoice{Active: webui.ThemeRedZone},
	}).ActiveTheme().ID)
	assert.Equal(t, webui.ThemeAlmanac, (webui.Page{
		Theme: webui.ThemeChoice{Active: webui.ThemeAlmanac},
	}).ActiveTheme().ID)
	assert.Equal(t, webui.ThemeThanksgiving, (webui.Page{
		Theme: webui.ThemeChoice{Active: webui.ThemeThanksgiving},
	}).ActiveTheme().ID)
	assert.Equal(t, webui.ThemeChristmas, (webui.Page{
		Theme: webui.ThemeChoice{Active: webui.ThemeChristmas},
	}).ActiveTheme().ID)
	assert.Equal(t, webui.ThemePaperTurf, (webui.Page{
		Theme: webui.ThemeChoice{Active: webui.ThemeID("unknown")},
	}).ActiveTheme().ID)
}
