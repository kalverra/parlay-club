package web

import (
	"fmt"
	"net/url"
	"strings"
)

// chanceExplainLinkLabel is the one calibration link every chance badge card
// carries, so the wording stays consistent across surfaces.
const chanceExplainLinkLabel = "See how accurate these chances are"

// chanceReceiptLeadLabel names the lead drill link inside a Hit chance receipt.
const chanceReceiptLeadLabel = "What hit chance means"

// chanceExplainKindDef maps one badge kind to its glossary entry, context note,
// and evidence link. Kinds are named for the badge's situation rather than for
// a screen.
type chanceExplainKindDef struct {
	Slug     string
	Context  string
	LinkHref string
}

var chanceExplainKinds = map[string]chanceExplainKindDef{
	"leg": {
		Slug:     "hit-chance",
		Context:  "leg",
		LinkHref: "/docs/market-eval",
	},
	"leg-implied": {
		Slug:     "hit-chance",
		Context:  "leg-implied",
		LinkHref: "/docs/market-eval",
	},
	"live": {
		Slug:     "hit-chance",
		Context:  "live",
		LinkHref: "/docs#sys-live",
	},
	"combined": {
		Slug:     "combined-chance",
		Context:  "combined",
		LinkHref: "/docs/market-eval",
	},
	"combined-implied": {
		Slug:     "combined-chance",
		Context:  "combined-implied",
		LinkHref: "/docs/market-eval",
	},
	"historical": {
		Slug:     "hit-chance",
		LinkHref: "/docs/market-eval",
	},
}

// ChanceExplainView is the data for the explain-trigger partial. It holds the
// visible chance text and styling, the badge kind, and the screen to return to
// when a person follows the glossary link without script.
type ChanceExplainView struct {
	Kind       string
	Text       string
	Class      string
	InnerClass string
	WrapInner  bool
	Title      string
	From       string
	ChancePill int
	LegReview  bool
}

// ChanceExplainResolved is the anchor target for one ChanceExplainView. Show is
// false when the trigger should fall back to a plain span.
type ChanceExplainResolved struct {
	Show      bool
	Slug      string
	Context   string
	LinkLabel string
	LinkHref  string
	Href      string
}

// Resolved looks up the kind in the shared table. Unknown kinds and empty
// chances stay plain spans so a caller never renders a dead or empty trigger.
func (v ChanceExplainView) Resolved() ChanceExplainResolved {
	if strings.TrimSpace(v.Text) == "" {
		return ChanceExplainResolved{}
	}
	def, ok := chanceExplainKinds[v.Kind]
	if !ok || def.Slug == "" {
		return ChanceExplainResolved{}
	}
	return ChanceExplainResolved{
		Show:      true,
		Slug:      def.Slug,
		Context:   def.Context,
		LinkLabel: chanceExplainLinkLabel,
		LinkHref:  def.LinkHref,
		Href:      termHref(def.Slug, v.From),
	}
}

// explainHitChance turns a HitChanceView into a clickable pill trigger.
func explainHitChance(hit HitChanceView, from string) ChanceExplainView {
	if !hit.Has || strings.TrimSpace(hit.Percent) == "" {
		return ChanceExplainView{}
	}
	text := hit.Percent
	kind := "leg"
	if hit.Implied {
		text += " implied"
		kind = "leg-implied"
	}
	return ChanceExplainView{
		Kind:       kind,
		Text:       text,
		Class:      fmt.Sprintf("ui-badge ui-badge--pill chance-%d", hit.Band),
		Title:      "Chance to hit " + text,
		From:       from,
		ChancePill: hit.Band,
		LegReview:  true,
	}
}

// ChanceReceiptView is the lead drill link and calibration link inside a Hit
// chance receipt.
type ChanceReceiptView struct {
	Show        bool
	LeadLabel   string
	LeadHref    string
	Slug        string
	Context     string
	LinkLabel   string
	LinkHref    string
	FurtherHref string
}

// explainHitChanceReceipt resolves a receipt's two links through the same kind
// table the free badge triggers use.
func explainHitChanceReceipt(hit HitChanceView, from string) ChanceReceiptView {
	r := explainHitChance(hit, from).Resolved()
	if !r.Show {
		return ChanceReceiptView{}
	}
	return ChanceReceiptView{
		Show:        true,
		LeadLabel:   chanceReceiptLeadLabel,
		LeadHref:    r.Href,
		Slug:        r.Slug,
		Context:     r.Context,
		LinkLabel:   r.LinkLabel,
		LinkHref:    r.LinkHref,
		FurtherHref: chanceExplainLinkHref(r.LinkHref, from),
	}
}

// chanceExplainLinkHref forwards a safe return path onto a docs link, placing
// the query before any fragment so /docs#sys-live still lands on its section.
func chanceExplainLinkHref(href, from string) string {
	safe := safeReturnPath(from)
	if href == "" || safe == "" {
		return href
	}
	base, fragment, hasFragment := strings.Cut(href, "#")
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
	}
	base += separator + "from=" + url.QueryEscape(safe)
	if hasFragment {
		return base + "#" + fragment
	}
	return base
}

// ExplainView renders the chance side of a PriceChanceView, either as a plain
// span or wrapped in the shared explain trigger when a call site marked it
// free.
func (v PriceChanceView) ExplainView() ChanceExplainView {
	if v.Chance == "" || v.HideChance {
		return ChanceExplainView{}
	}
	text := v.Chance
	if v.Implied && !v.Compact {
		text += " implied"
	}
	if v.Qualifier != "" && !v.Compact {
		text += " " + v.Qualifier
	}
	innerClass := "tabular-nums"
	if v.ChanceClass != "" {
		innerClass += " " + v.ChanceClass
	}
	kind := v.ExplainKind
	if (kind == "leg" || kind == "live") && v.Qualifier == "pre-game" {
		kind = "historical"
	}
	if kind == "leg" && v.Implied {
		kind = "leg-implied"
	}
	if kind == "combined" && v.Implied {
		kind = "combined-implied"
	}
	return ChanceExplainView{
		Kind:       kind,
		Text:       text,
		InnerClass: innerClass,
		WrapInner:  true,
		From:       v.ExplainFrom,
	}
}
