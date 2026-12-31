package analyzer

// Kinds in Catalog. Sections head a guide page; the rest document a scored or
// lint code.
const (
	CatalogSection = "section"
	CatalogValue   = "value"
	CatalogParlay  = "parlay"
	CatalogLint    = "lint"
)

// Explanation codes. Receipts key off these strings, so they are stable.
const (
	explanationChalkTax    = "chalk_tax"
	explanationHoldDrag    = "hold_drag"
	explanationHoldDragEst = "hold_drag_est"
	explanationKeyGood     = "key_good_side"
	explanationKeyBad      = "key_bad_hook"
	explanationPriceBest   = "price_best"
	explanationPriceGood   = "price_good"
	explanationPriceShort  = "price_short"
	explanationPricePoor   = "price_poor"
	explanationPriceThin   = "price_thin"
	explanationLegAverage  = "leg_average"
	explanationBloat       = "bloat"
	explanationVigStack    = "vig_stack"
	explanationConflicts   = "conflicts"
	explanationNoPrice     = "no_price"
	explanationFloor       = "floor"
)

// Construction lint codes. Lint and Catalog read these, so a new rule cannot
// land in one and miss the other.
const (
	lintFavSpreadUnder         = "fav_spread_under"
	lintPassVsRush             = "pass_vs_rush"
	lintDogSpreadFavML         = "dog_spread_fav_ml"
	lintDogSpreadFavMLMiddle   = "dog_spread_fav_ml_middle"
	lintTrailingRB             = "trailing_rb"
	lintTotalContradiction     = "total_contradiction"
	lintTotalOverContradiction = "total_over_contradiction"
	lintBlowoutPassing         = "blowout_passing"
	lintBookRefuses            = "book_refuses"
	lintOneGamePile            = "one_game_pile"
	lintSameGameParlay         = "same_game_parlay"
	lintTDCluster              = "td_cluster"
	lintReceiverCluster        = "receiver_cluster"
	lintInjuredPlayer          = "injured_player"
	lintWeatherOver            = "weather_over"
	lintBookMayRefuse          = "book_may_refuse"
	lintPassCatchStack         = "pass_catch_stack"
	lintQuietGameStack         = "quiet_game_stack"
	lintFavRBTD                = "fav_rb_td"
	lintDogPassingStack        = "dog_passing_stack"
	lintShootoutStack          = "shootout_stack"
	lintClockDrainStack        = "clock_drain_stack"
)

// CatalogEntry is one row of the in-app grading guide. The guide renders from
// the same codes and points the engine scores with, so copy and math cannot
// drift apart.
type CatalogEntry struct {
	Code     string // stable code the engine emits
	Kind     string // CatalogSection, CatalogValue, CatalogParlay, or CatalogLint
	Severity string // "Red", "Yellow", or "Green" for lint rows; "" otherwise
	Label    string
	Rule     string
	Points   string // signed points or range; "" when the row does not score
	Anchor   string // in-page target without the leading "#"
}

// Catalog returns every guide section, explanation code, and lint code in a
// stable order.
func Catalog() []CatalogEntry {
	entries := make([]CatalogEntry, 0, 4+len(valueCatalog)+len(parlayCatalog)+len(lintCatalog))
	entries = append(entries, sectionCatalog...)
	entries = append(entries, valueCatalog...)
	entries = append(entries, parlayCatalog...)
	entries = append(entries, lintCatalog...)
	return entries
}

var sectionCatalog = []CatalogEntry{
	{
		Code:   "value_grade",
		Kind:   CatalogSection,
		Label:  "Price tag",
		Rule:   "Starts at 90 and sums measured rows only: heavy chalk, measured two-way hold, key numbers, and the gap to the median book. Good Price needs a positive measured row and a score of 88 or higher. Rip Off needs a material measured negative or two negatives. Everything else is Fair Price.",
		Anchor: "value-grade",
	},
	{
		Code:   "hit_chance",
		Kind:   CatalogSection,
		Label:  "Hit chance",
		Rule:   "Uses the fair reference when one exists and the price's implied chance otherwise, in four tint bands.",
		Anchor: "hit-chance",
	},
	{
		Code:   "parlay_grade",
		Kind:   CatalogSection,
		Label:  "Parlay grade",
		Rule:   "Starts from the average leg score and moves on bloat, ticket hold, and Red construction findings.",
		Anchor: "parlay-grade",
	},
	{
		Code:   "sweat_pacing",
		Kind:   CatalogSection,
		Label:  "Sweat pacing",
		Rule:   "Groups legs by Eastern kickoff window and calls out long waits and crowded windows.",
		Anchor: "sweat-pacing",
	},
}

var valueCatalog = []CatalogEntry{
	{
		Code:   explanationChalkTax,
		Kind:   CatalogValue,
		Label:  "Heavy chalk tax",
		Rule:   "American price heavier than -250.",
		Points: "-8 to -40",
		Anchor: "value-grade",
	},
	{
		Code:   explanationHoldDrag,
		Kind:   CatalogValue,
		Label:  "Hold drag",
		Rule:   "Measured two-way hold above 5%.",
		Points: "-2 per point, cap -25",
		Anchor: "value-grade",
	},
	{
		Code:   explanationHoldDragEst,
		Kind:   CatalogValue,
		Label:  "Hold drag",
		Rule:   "Estimated market baseline above 5%, used only when no two-way hold was measured. A guess; it never moves the score or tag.",
		Points: "0",
		Anchor: "value-grade",
	},
	{
		Code:   explanationKeyGood,
		Kind:   CatalogValue,
		Label:  "Key number",
		Rule:   "Spread at -2.5, -6.5, +3.5, or +7.5.",
		Points: "+3",
		Anchor: "value-grade",
	},
	{
		Code:   explanationKeyBad,
		Kind:   CatalogValue,
		Label:  "Bad hook",
		Rule:   "Spread at -3.5, -7.5, +2.5, or +6.5.",
		Points: "-4",
		Anchor: "value-grade",
	},
	{
		Code:   explanationPriceBest,
		Kind:   CatalogValue,
		Label:  "Price vs. market",
		Rule:   "Leg implied 2 or more points below the median, with at least 3 books.",
		Points: "+4",
		Anchor: "value-grade",
	},
	{
		Code:   explanationPriceGood,
		Kind:   CatalogValue,
		Label:  "Price vs. market",
		Rule:   "Leg implied 1 or more points below the median, with at least 3 books.",
		Points: "+2",
		Anchor: "value-grade",
	},
	{
		Code:   explanationPriceShort,
		Kind:   CatalogValue,
		Label:  "Price vs. market",
		Rule:   "Leg implied 1 or more points above the median, with at least 3 books.",
		Points: "-2",
		Anchor: "value-grade",
	},
	{
		Code:   explanationPricePoor,
		Kind:   CatalogValue,
		Label:  "Price vs. market",
		Rule:   "Leg implied 2 or more points above the median, with at least 3 books.",
		Points: "-5",
		Anchor: "value-grade",
	},
	{
		Code:   explanationPriceThin,
		Kind:   CatalogValue,
		Label:  "Price vs. market",
		Rule:   "Fewer than 3 books priced the leg.",
		Points: "0",
		Anchor: "value-grade",
	},
}

var parlayCatalog = []CatalogEntry{
	{
		Code:   explanationLegAverage,
		Kind:   CatalogParlay,
		Label:  "Leg average",
		Rule:   "Mean Value score of the graded legs.",
		Points: "carries the mean",
		Anchor: "parlay-grade",
	},
	{
		Code:   explanationBloat,
		Kind:   CatalogParlay,
		Label:  "Bloat",
		Rule:   "4 or more legs whose per-leg multiplier is under 1.55.",
		Points: "-3 per leg past 3, cap -15",
		Anchor: "parlay-grade",
	},
	{
		Code:   explanationVigStack,
		Kind:   CatalogParlay,
		Label:  "Vig stack",
		Rule:   "Ticket hold above 25%.",
		Points: "-1 per 2 points over, cap -10",
		Anchor: "parlay-grade",
	},
	{
		Code:   explanationConflicts,
		Kind:   CatalogParlay,
		Label:  "Construction conflicts",
		Rule:   "Each Red construction finding.",
		Points: "-8 each, cap -20",
		Anchor: "parlay-grade",
	},
	{
		Code:   explanationNoPrice,
		Kind:   CatalogParlay,
		Label:  "No price yet",
		Rule:   "A leg without a Value grade.",
		Points: "0",
		Anchor: "parlay-grade",
	},
	{
		Code:   explanationFloor,
		Kind:   CatalogParlay,
		Label:  "Floor",
		Rule:   "The total would land below zero.",
		Points: "lifts the total to 0",
		Anchor: "parlay-grade",
	},
}

var lintCatalog = []CatalogEntry{
	{
		Code:     lintFavSpreadUnder,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Favorite and the under",
		Rule:     "Favorite spread at -6.5 or shorter plus the game total Under.",
		Anchor:   "lint-fav_spread_under",
	},
	{
		Code:     lintPassVsRush,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Pass and run on one team",
		Rule:     "A passing yards Over plus a different same-team player's rushing Over.",
		Anchor:   "lint-pass_vs_rush",
	},
	{
		Code:     lintDogSpreadFavML,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Dog points and the favorite's moneyline",
		Rule:     "An underdog spread at +3.5 or shorter plus the opponent's moneyline.",
		Anchor:   "lint-dog_spread_fav_ml",
	},
	{
		Code:     lintDogSpreadFavMLMiddle,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Threading the middle",
		Rule:     "An underdog spread above +3.5 plus the opponent's moneyline.",
		Anchor:   "lint-dog_spread_fav_ml_middle",
	},
	{
		Code:     lintTrailingRB,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Trailing back",
		Rule:     "An underdog at +4.5 or longer, or a +175 or longer moneyline, plus a same-team rushing Over.",
		Anchor:   "lint-trailing_rb",
	},
	{
		Code:     lintTotalContradiction,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Under and the overs",
		Rule:     "A game total Under plus two or more same-game legs that need points.",
		Anchor:   "lint-total_contradiction",
	},
	{
		Code:     lintTotalOverContradiction,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Over and the unders",
		Rule:     "A game total Over plus two or more same-game passing, receiving, or team-total Unders.",
		Anchor:   "lint-total_over_contradiction",
	},
	{
		Code:     lintBlowoutPassing,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Blowout and passing volume",
		Rule:     "A spread at -9.5 or shorter plus a same-team passing or receiving yards Over.",
		Anchor:   "lint-blowout_passing",
	},
	{
		Code:     lintBookRefuses,
		Kind:     CatalogLint,
		Severity: "Red",
		Label:    "Books refuse this combo",
		Rule:     "Combinations DraftKings and FanDuel reject.",
		Anchor:   "lint-book_refuses",
	},
	{
		Code:     lintOneGamePile,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Heavy on one game",
		Rule:     "Three or more legs in one game on a multi-game slate (reads \"Everything in one game\" when every leg is in that game).",
		Anchor:   "lint-one_game_pile",
	},
	{
		Code:     lintSameGameParlay,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Same-game parlay tax",
		Rule:     "Two legs in one game on a multi-game slate (hands off to Heavy on one game at three or more legs).",
		Anchor:   "lint-same_game_parlay",
	},
	{
		Code:     lintTDCluster,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Touchdown cluster",
		Rule:     "Two or more anytime touchdown bets on one team.",
		Anchor:   "lint-td_cluster",
	},
	{
		Code:     lintReceiverCluster,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Same passing game",
		Rule:     "Two or more distinct same-team receivers' Overs with no quarterback passing Over on the slip.",
		Anchor:   "lint-receiver_cluster",
	},
	{
		Code:     lintInjuredPlayer,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Injury check",
		Rule:     "A scheduled-game player leg whose player is listed Out, IR, or Doubtful.",
		Anchor:   "lint-injured_player",
	},
	{
		Code:     lintWeatherOver,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Weather heads-up",
		Rule:     "Severe outdoor wind (18+ mph), gusts (28+ mph), rain (0.15+ in), or freezing precipitation beside passing, receiving, kicking, or total Overs.",
		Anchor:   "lint-weather_over",
	},
	{
		Code:     lintBookMayRefuse,
		Kind:     CatalogLint,
		Severity: "Yellow",
		Label:    "Books may block this combo",
		Rule:     "Combinations the books often restrict.",
		Anchor:   "lint-book_may_refuse",
	},
	{
		Code:     lintPassCatchStack,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Pass-catch stack",
		Rule:     "A passing Over plus a same-team receiving Over.",
		Anchor:   "lint-pass_catch_stack",
	},
	{
		Code:     lintQuietGameStack,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Quiet-game stack",
		Rule:     "A passing Under plus a same-team receiving Under, folding in the game total Under when present.",
		Anchor:   "lint-quiet_game_stack",
	},
	{
		Code:     lintFavRBTD,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Favorite and his back",
		Rule:     "A favorite spread at -2.5 or shorter, or a -140 or shorter moneyline, plus a same-team runner's anytime touchdown.",
		Anchor:   "lint-fav_rb_td",
	},
	{
		Code:     lintDogPassingStack,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Underdog air attack",
		Rule:     "An underdog spread at +6.5 or longer plus a same-team passing or receiving yards Over.",
		Anchor:   "lint-dog_passing_stack",
	},
	{
		Code:     lintShootoutStack,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Shootout stack",
		Rule:     "A passing Over, a same-team receiving Over, and the game total Over.",
		Anchor:   "lint-shootout_stack",
	},
	{
		Code:     lintClockDrainStack,
		Kind:     CatalogLint,
		Severity: "Green",
		Label:    "Clock-drain stack",
		Rule:     "A favorite spread or moneyline, a same-team rushing Over, and the opponent's team total Under.",
		Anchor:   "lint-clock_drain_stack",
	},
}
