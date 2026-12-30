package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/tz"
)

// ThemeCookie stores the browser's selected UI theme ID.
const ThemeCookie = "pc_theme"

// HolidayOffCookie stores the key of the holiday a browser switched off.
const HolidayOffCookie = "pc_holiday_off"

// ThemeID identifies one of the allowlisted site themes.
type ThemeID string

// The permanent site themes and the holiday themes.
const (
	ThemePaperTurf    ThemeID = "paper-turf"
	ThemeRedZone      ThemeID = "redzone"
	ThemeAlmanac      ThemeID = "almanac"
	ThemeThanksgiving ThemeID = "thanksgiving"
	ThemeChristmas    ThemeID = "christmas"
)

// Theme describes a selectable site style and its document-level metadata.
type Theme struct {
	ID          ThemeID
	Label       string
	ShortLabel  string
	ColorScheme string
	ThemeColor  string
}

var defaultTheme = Theme{
	ID:          ThemePaperTurf,
	Label:       "Paper & Turf",
	ShortLabel:  "Paper",
	ColorScheme: "dark",
	ThemeColor:  "#0f1e16",
}

var allowedThemes = map[ThemeID]Theme{
	ThemePaperTurf: defaultTheme,
	ThemeRedZone: {
		ID:          ThemeRedZone,
		Label:       "RedZone",
		ShortLabel:  "RedZone",
		ColorScheme: "dark",
		ThemeColor:  "#090a0c",
	},
	ThemeAlmanac: {
		ID:          ThemeAlmanac,
		Label:       "90s Almanac",
		ShortLabel:  "Almanac",
		ColorScheme: "light",
		ThemeColor:  "#fff8e7",
	},
	ThemeThanksgiving: {
		ID:          ThemeThanksgiving,
		Label:       "Thanksgiving",
		ShortLabel:  "Thanksgiving",
		ColorScheme: "dark",
		ThemeColor:  "#2a150c",
	},
	ThemeChristmas: {
		ID:          ThemeChristmas,
		Label:       "Christmas",
		ShortLabel:  "Christmas",
		ColorScheme: "dark",
		ThemeColor:  "#7f1d1d",
	},
}

// permanentThemes are the themes a browser may save in pc_theme. Holiday
// themes are shown only while their date window is on.
var permanentThemes = map[ThemeID]bool{
	ThemePaperTurf: true,
	ThemeRedZone:   true,
	ThemeAlmanac:   true,
}

// Holiday is a date-bounded theme window. Key names the holiday and its year,
// such as "christmas-2026", so a new season starts fresh.
type Holiday struct {
	Key   string
	Theme ThemeID
}

// HolidayOn returns the holiday active at now, in Eastern time, or false when
// no holiday window is open.
func HolidayOn(now time.Time) (Holiday, bool) {
	local := now.In(tz.Eastern)
	year := local.Year()

	christmasStart := time.Date(year, time.December, 15, 0, 0, 0, 0, tz.Eastern)
	christmasEnd := time.Date(year, time.December, 27, 0, 0, 0, 0, tz.Eastern)
	if !local.Before(christmasStart) && local.Before(christmasEnd) {
		return Holiday{
			Key:   fmt.Sprintf("christmas-%d", year),
			Theme: ThemeChristmas,
		}, true
	}

	thanksgivingStart, thanksgivingEnd := thanksgivingWindow(year)
	if !local.Before(thanksgivingStart) && local.Before(thanksgivingEnd) {
		return Holiday{
			Key:   fmt.Sprintf("thanksgiving-%d", year),
			Theme: ThemeThanksgiving,
		}, true
	}

	return Holiday{}, false
}

// thanksgivingWindow returns the Monday 00:00 of the week with November's
// fourth Thursday and the Tuesday 00:00 of the next week, both in Eastern
// time, so the whole football week is covered.
func thanksgivingWindow(year int) (time.Time, time.Time) {
	novFirst := time.Date(year, time.November, 1, 0, 0, 0, 0, tz.Eastern)
	daysToThursday := (int(time.Thursday) - int(novFirst.Weekday()) + 7) % 7
	fourthThursday := novFirst.AddDate(0, 0, daysToThursday+21)
	start := fourthThursday.AddDate(0, 0, -3)
	end := start.AddDate(0, 0, 8)
	return start, end
}

// ThemeChoice is the theme lookup result for a request: the theme to render,
// the browser's saved permanent pick, and the holiday in its window if any.
// The zero value means Paper & Turf.
type ThemeChoice struct {
	Active  ThemeID
	Saved   ThemeID
	Holiday *Holiday
}

// ThemeOption is one selectable theme entry on the profile screen.
type ThemeOption struct {
	ID         ThemeID
	Label      string
	ThemeColor string
	HolidayKey string
	Active     bool
}

// Theme returns the allowlisted Theme to render, defaulting to Paper & Turf.
func (c ThemeChoice) Theme() Theme {
	return themeOrDefault(c.Active)
}

// Options returns the permanent themes plus the active holiday when its window
// is open, in display order.
func (c ThemeChoice) Options() []ThemeOption {
	activeID := c.Theme().ID
	order := []ThemeID{ThemePaperTurf, ThemeRedZone, ThemeAlmanac}
	options := make([]ThemeOption, 0, len(order)+1)
	for _, id := range order {
		t := allowedThemes[id]
		options = append(options, ThemeOption{
			ID:         t.ID,
			Label:      t.Label,
			ThemeColor: t.ThemeColor,
			Active:     activeID == t.ID,
		})
	}
	if c.Holiday != nil {
		if t, ok := allowedThemes[c.Holiday.Theme]; ok {
			options = append(options, ThemeOption{
				ID:         t.ID,
				Label:      t.Label,
				ThemeColor: t.ThemeColor,
				HolidayKey: c.Holiday.Key,
				Active:     activeID == t.ID,
			})
		}
	}
	return options
}

// themeOrDefault returns the allowlisted theme for id, falling back to
// ThemePaperTurf for empty or unrecognized IDs.
func themeOrDefault(id ThemeID) Theme {
	if t, ok := allowedThemes[id]; ok {
		return t
	}
	return defaultTheme
}

type holidayContextKey struct{}

// WithHoliday puts the holiday active at now() on every request, so any page
// builder reading ThemeFromRequest sees it. Without this middleware no
// holiday is active.
func WithHoliday(now func() time.Time) func(http.Handler) http.Handler {
	return WithHolidayPreview(now, "")
}

// WithHolidayPreview is WithHoliday with an optional forced holiday name, such
// as "christmas", that applies whatever the date. An empty or unknown preview
// falls back to the calendar window.
func WithHolidayPreview(now func() time.Time, preview string) func(http.Handler) http.Handler {
	if now == nil {
		now = time.Now
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			current := now()
			holiday, ok := previewHoliday(current, preview)
			if !ok {
				holiday, ok = HolidayOn(current)
			}
			if ok {
				r = r.WithContext(context.WithValue(r.Context(), holidayContextKey{}, holiday))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// previewHoliday returns the holiday theme named by a preview, keyed by the
// current Eastern year. Unknown or permanent theme names are ignored so the
// preview can never turn a saved pick into a holiday.
func previewHoliday(now time.Time, preview string) (Holiday, bool) {
	name := strings.TrimSpace(preview)
	if name == "" {
		return Holiday{}, false
	}
	id := ThemeID(name)
	if _, ok := allowedThemes[id]; !ok || permanentThemes[id] {
		return Holiday{}, false
	}
	return Holiday{
		Key:   fmt.Sprintf("%s-%d", name, now.In(tz.Eastern).Year()),
		Theme: id,
	}, true
}

// ThemeFromRequest returns the theme choice for r. A holiday on the request
// wins unless pc_holiday_off names its key; otherwise the permanent pc_theme
// pick applies, falling back to Paper & Turf.
func ThemeFromRequest(r *http.Request) ThemeChoice {
	saved := defaultTheme.ID
	if id, ok := cookieThemeID(r); ok {
		saved = id
	}
	choice := ThemeChoice{Active: saved, Saved: saved}

	holiday, ok := holidayFromRequest(r)
	if !ok {
		return choice
	}
	choice.Holiday = &holiday
	if holidayDismissed(r, holiday.Key) {
		return choice
	}
	choice.Active = holiday.Theme
	return choice
}

// holidayFromRequest reads the holiday WithHoliday put on the request.
func holidayFromRequest(r *http.Request) (Holiday, bool) {
	if r == nil {
		return Holiday{}, false
	}
	holiday, ok := r.Context().Value(holidayContextKey{}).(Holiday)
	return holiday, ok
}

// holidayDismissed reports whether pc_holiday_off names this holiday key.
func holidayDismissed(r *http.Request, key string) bool {
	if r == nil || key == "" {
		return false
	}
	cookie, err := r.Cookie(HolidayOffCookie)
	if err != nil {
		return false
	}
	return strings.TrimSpace(cookie.Value) == key
}

// cookieThemeID reports the allowlisted permanent theme ID stored in the
// pc_theme cookie. Invalid, empty, or holiday values are ignored.
func cookieThemeID(r *http.Request) (ThemeID, bool) {
	if r == nil {
		return "", false
	}
	cookie, err := r.Cookie(ThemeCookie)
	if err != nil {
		return "", false
	}
	id := ThemeID(strings.TrimSpace(cookie.Value))
	if !permanentThemes[id] {
		return "", false
	}
	return id, true
}
