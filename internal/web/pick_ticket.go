package web

// TicketView is the combined ticket both the dock's stub and the sheet's hero
// read, so the two surfaces cannot show different chances or payouts.
type TicketView struct {
	Legs   []TicketLegView
	Hidden int
	// Chance is the ticket's Hit chance, "<1%" never "0%". ImpliedChance is set
	// only when that chance fell back to raw prices because no leg had a fair
	// reference.
	Chance        string
	ImpliedChance string
	Price         string
	Decimal       float64
	StakeLabel    string
	Profit        string
	Shared        bool
	TheirsChance  string
	TheirsPrice   string
	ShowEffect    bool
}

// TicketLegView is one leg tile's derived labels and Hit chance.
type TicketLegView struct {
	TileTop   string
	TileLine  string
	Percent   string
	Band      int
	Implied   bool
	OwnerName string
	Mine      bool
}

// PriceChance returns the ticket's chance and price in the shared partial's
// shape. The chance is marked implied only when the ticket fell back to raw
// prices because no leg had a fair reference.
func (t TicketView) PriceChance() PriceChanceView {
	view := PriceChanceView{
		Price:   t.Price,
		Chance:  t.Chance,
		Implied: t.ImpliedChance != "",
	}
	view.AriaLabel = view.ariaLabel()
	return view
}

// HeroPriceChance styles the same pair for the sheet's large hero number:
// the chance stays prominent while the price sits small beside it.
func (t TicketView) HeroPriceChance() PriceChanceView {
	view := t.PriceChance()
	view.ChanceClass = "text-2xl font-bold text-ink"
	view.PriceClass = "text-xs font-normal text-ink-muted"
	return view
}
