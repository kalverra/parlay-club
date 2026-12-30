package web_test

import (
	"html"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestPriceChancePartialFormatsFairAndImpliedChances(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	tests := []struct {
		name     string
		view     webui.PriceChanceView
		contains []string
		not      []string
	}{
		{
			name: "fair chance before price",
			view: webui.PriceChanceView{
				Price:     "+145",
				Chance:    "39%",
				AriaLabel: "39% chance at +145",
			},
			contains: []string{"39%", "+145", "39% chance at +145"},
			not:      []string{"implied"},
		},
		{
			name: "implied label when the chance came from a raw price",
			view: webui.PriceChanceView{
				Price:     "+145",
				Chance:    "41%",
				Implied:   true,
				AriaLabel: "41% implied at +145",
			},
			contains: []string{"41% implied", "+145", "41% implied at +145"},
		},
		{
			name: "compact pair keeps the percent and drops the words",
			view: webui.PriceChanceView{
				Price:     "+145",
				Chance:    "41%",
				Implied:   true,
				Compact:   true,
				AriaLabel: "41% implied at +145",
			},
			contains: []string{"41%", "+145", "41% implied at +145"},
			not:      []string{"41% implied<", ">implied"},
		},
		{
			name: "unpriced leg shows a dash alone",
			view: webui.PriceChanceView{
				Price:     "—",
				AriaLabel: "—",
			},
			contains: []string{"—"},
			not:      []string{"implied"},
		},
		{
			name: "OTHER or chance-less leg shows price alone",
			view: webui.PriceChanceView{
				Price:     "-110",
				AriaLabel: "-110",
			},
			contains: []string{"-110"},
			not:      []string{"implied"},
		},
		{
			name: "hidden chance keeps only the price",
			view: webui.PriceChanceView{
				Price:      "-110",
				Chance:     "52%",
				Implied:    true,
				HideChance: true,
				AriaLabel:  "-110",
			},
			contains: []string{"-110"},
			not:      []string{"52%", "implied"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := renderer.RenderPartial("price-chance", tc.view)
			require.NoError(t, err)
			body := html.UnescapeString(string(out))
			assert.Contains(t, body, `data-price-chance`)
			for _, want := range tc.contains {
				assert.Contains(t, body, want)
			}
			for _, ban := range tc.not {
				assert.NotContains(t, body, ban)
			}
			if tc.view.Chance != "" && !tc.view.HideChance && tc.view.Price != "" {
				assert.Less(t, strings.Index(body, tc.view.Chance), strings.Index(body, tc.view.Price),
					"the chance comes before the price")
			}
		})
	}
}
