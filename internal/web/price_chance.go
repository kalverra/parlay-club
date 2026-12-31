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
	Compact     bool
	Qualifier   string
	Prefix      string
	Suffix      string
	AriaLabel   string
	LiveKey     string
	Class       string
	PriceClass  string
	ChanceClass string
	// ExplainKind and ExplainFrom are set only by call sites where the badge is
	// free of any acting control. Empty kind keeps the chance as a plain span.
	ExplainKind string
	ExplainFrom string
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
	view.AriaLabel = view.ariaLabel()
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
	v.AriaLabel = v.ariaLabel()
	return v
}

// withPreGame labels a chance that describes a pre-game snapshot, such as a
// settled leg whose live pair is gone. A pair with no chance is unchanged.
func (v PriceChanceView) withPreGame() PriceChanceView {
	if v.Chance == "" {
		return v
	}
	v.Qualifier = "pre-game"
	v.AriaLabel = v.ariaLabel()
	return v
}

// withPricePrefix puts a short label on the price side, such as "Hit".
func (v PriceChanceView) withPricePrefix(prefix string) PriceChanceView {
	v.Prefix = prefix
	v.AriaLabel = v.ariaLabel()
	return v
}

// withPriceSuffix appends a short label to the price, such as "combined".
func (v PriceChanceView) withPriceSuffix(suffix string) PriceChanceView {
	v.Suffix = suffix
	v.AriaLabel = v.ariaLabel()
	return v
}

// withoutChance keeps only the price for rows that already show a chance pill.
func (v PriceChanceView) withoutChance() PriceChanceView {
	v.HideChance = true
	v.AriaLabel = v.ariaLabel()
	return v
}

// withChanceExplain marks a free price-chance pair as a trigger for the
// shared explainer card. The base kinds leg and combined pick their implied
// variant from the view's own flag.
func (v PriceChanceView) withChanceExplain(kind, from string) PriceChanceView {
	v.ExplainKind = kind
	v.ExplainFrom = from
	return v
}

// compact drops the words beside the chance for dense rows, such as a book's
// entry in a split-line comparison. It keeps the percent beside the price; the
// aria label still reads the whole thing.
func (v PriceChanceView) compact() PriceChanceView {
	v.Compact = true
	return v
}

func (v PriceChanceView) ariaLabel() string {
	if v.HideChance || v.Chance == "" {
		return priceChanceText(v.Price, v.Prefix, v.Suffix)
	}
	price := priceChanceText(v.Price, v.Prefix, v.Suffix)
	if v.Implied || v.Qualifier != "" {
		label := v.Chance
		if v.Implied {
			label += " implied"
		}
		if v.Qualifier != "" {
			label += " " + v.Qualifier
		}
		return fmt.Sprintf("%s at %s", label, price)
	}
	return fmt.Sprintf("%s chance at %s", v.Chance, price)
}

func priceChanceText(price, prefix, suffix string) string {
	if price == "" {
		price = "—"
	}
	if prefix != "" {
		price = prefix + " " + price
	}
	if suffix != "" {
		price = price + " " + suffix
	}
	return price
}
