package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAllowedThemesHoldThePermanentAndHolidayCatalogs pins the server theme
// allowlist so drift against the browser's catalogs shows up as a plain diff.
func TestAllowedThemesHoldThePermanentAndHolidayCatalogs(t *testing.T) {
	t.Parallel()

	wantPermanent := map[ThemeID]Theme{
		ThemePaperTurf: {
			ID:          ThemePaperTurf,
			Label:       "Paper & Turf",
			ShortLabel:  "Paper",
			ColorScheme: "dark",
			ThemeColor:  "#0f1e16",
		},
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
	}
	wantHolidays := map[ThemeID]Theme{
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

	gotPermanent := make(map[ThemeID]Theme)
	gotHolidays := make(map[ThemeID]Theme)
	for id, theme := range allowedThemes {
		if permanentThemes[id] {
			gotPermanent[id] = theme
		} else {
			gotHolidays[id] = theme
		}
	}
	assert.Equal(t, wantPermanent, gotPermanent)
	assert.Equal(t, wantHolidays, gotHolidays)
}
