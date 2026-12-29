package web

import (
	"fmt"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// PriceChanceView is one price with its hit chance beside it. It holds only
// formatted text; the chance comes from analyzer.HitChance.
type PriceChanceView struct {
	Price       string
	Chance      string
	Implied     bool
	HideChance  bool
	AriaLabel   string
	LiveKey     string
	Class       string
	PriceClass  string
	ChanceClass string
}

// newPriceChanceView builds the shared price-and-chance pair from an American
// price and an analyzer HitChance. An unpriced or chance-less leg shows the
// price alone.
func newPriceChanceView(odds int, hit analyzer.HitChance) PriceChanceView {
	view := PriceChanceView{Price: "—"}
	if odds != 0 {
		view.Price = formatOdds(odds)
		if hit.Percent != "" {
			view.Chance = hit.Percent
			view.Implied = !hit.NoVig
		}
	}
	view.AriaLabel = priceChanceAriaLabel(view.Price, view.Chance, view.Implied, view.HideChance)
	return view
}

// withHitChance adds the chance to a price-chance pair that was built before
// the leg review resolved. It keeps the price and presentation fields intact.
func (v PriceChanceView) withHitChance(hit analyzer.HitChance) PriceChanceView {
	v.Chance = ""
	v.Implied = false
	if v.Price != "" && v.Price != "—" && hit.Percent != "" {
		v.Chance = hit.Percent
		v.Implied = !hit.NoVig
	}
	v.AriaLabel = priceChanceAriaLabel(v.Price, v.Chance, v.Implied, v.HideChance)
	return v
}

func priceChanceAriaLabel(price, chance string, implied, hideChance bool) string {
	if price == "" {
		price = "—"
	}
	if chance == "" || hideChance {
		return price
	}
	if implied {
		return fmt.Sprintf("%s implied at %s", chance, price)
	}
	return fmt.Sprintf("%s chance at %s", chance, price)
}
