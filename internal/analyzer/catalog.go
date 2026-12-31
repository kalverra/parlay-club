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
	Code     string   // stable code the engine emits
	Kind     string   // CatalogSection, CatalogValue, CatalogParlay, or CatalogLint
	Severity string   // "Red", "Yellow", "Green", or "Note" for lint rows; "" otherwise
	LintKind LintKind // finding kind for lint rows; "" otherwise
	Short    string   // short finding label for lint rows; "" otherwise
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
		Code:   "ticket_cost",
		Kind:   CatalogSection,
		Label:  "Book's cut and callouts",
		Rule:   "The cut is the share of a fair payout the book keeps across the ticket, shown in dollars per $100. At most one callout names the first Red finding, else the worst Rip Off leg, else a long build that pays little.",
		Anchor: "ticket-cost",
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
		Code:   "book_cut",
		Kind:   CatalogParlay,
		Label:  "Book's cut",
		Rule:   "Each priced leg's cut is 1 minus its fair chance times its decimal price. The ticket cut is 1 minus the product of (1 - leg cut), floored at zero.",
		Anchor: "ticket-cost",
	},
	{
		Code:   "cut_guess",
		Kind:   CatalogParlay,
		Label:  "Typical hold",
		Rule:   "A leg with no two-way price uses a typical hold for its market, and the receipt says how many legs guessed.",
		Anchor: "ticket-cost",
	},
	{
		Code:   "cut_skip",
		Kind:   CatalogParlay,
		Label:  "Unpriced legs",
		Rule:   "A priced leg with no hold estimate is left out of the cut and counted in a note.",
		Anchor: "ticket-cost",
	},
	{
		Code:   "cut_same_game",
		Kind:   CatalogParlay,
		Label:  "Same-game legs",
		Rule:   "Two or more legs in one game add a note that books pay less on same-game combos, so the real cut is probably higher.",
		Anchor: "ticket-cost",
	},
	{
		Code:   CalloutConflict,
		Kind:   CatalogParlay,
		Label:  "Conflict callout",
		Rule:   "A Red construction finding comes first; the first one in slip order becomes the callout.",
		Anchor: "ticket-cost",
	},
	{
		Code:   CalloutRipOff,
		Kind:   CatalogParlay,
		Label:  "Overpriced leg callout",
		Rule:   "With no Red finding, the lowest-scoring Rip Off leg becomes the callout and says how many others are overpriced.",
		Anchor: "ticket-cost",
	},
	{
		Code:   CalloutBloat,
		Kind:   CatalogParlay,
		Label:  "Long build, thin pay callout",
		Rule:   "With no Red finding or Rip Off leg, 4 or more legs whose per-leg multiplier is under 1.55 fire the callout.",
		Anchor: "ticket-cost",
	},
}

var lintCatalog = []CatalogEntry{
	{
		Code:     lintFavSpreadUnder,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Blowout vs. quiet game",
		Label:    "Favorite and the under",
		Rule:     "Favorite spread at -6.5 or shorter plus the game total Under.",
		Anchor:   "lint-fav_spread_under",
	},
	{
		Code:     lintPassVsRush,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintApart,
		Short:    "Share the ball",
		Label:    "Pass and run on one team",
		Rule:     "A passing yards Over plus a different same-team player's rushing Over.",
		Anchor:   "lint-pass_vs_rush",
	},
	{
		Code:     lintDogSpreadFavML,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Needs a narrow win",
		Label:    "Dog points and the favorite's moneyline",
		Rule:     "An underdog spread at +3.5 or shorter plus the opponent's moneyline.",
		Anchor:   "lint-dog_spread_fav_ml",
	},
	{
		Code:     lintDogSpreadFavMLMiddle,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintApart,
		Short:    "Room in the middle",
		Label:    "Threading the middle",
		Rule:     "An underdog spread above +3.5 plus the opponent's moneyline.",
		Anchor:   "lint-dog_spread_fav_ml_middle",
	},
	{
		Code:     lintTrailingRB,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Trailing cuts runs",
		Label:    "Trailing back",
		Rule:     "An underdog at +4.5 or longer, or a +175 or longer moneyline, plus a same-team rushing Over.",
		Anchor:   "lint-trailing_rb",
	},
	{
		Code:     lintTotalContradiction,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Under fights the overs",
		Label:    "Under and the overs",
		Rule:     "A game total Under plus two or more same-game legs that need points.",
		Anchor:   "lint-total_contradiction",
	},
	{
		Code:     lintTotalOverContradiction,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Over fights the unders",
		Label:    "Over and the unders",
		Rule:     "A game total Over plus two or more same-game passing, receiving, or team-total Unders.",
		Anchor:   "lint-total_over_contradiction",
	},
	{
		Code:     lintBlowoutPassing,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintApart,
		Short:    "Blowout cuts passing",
		Label:    "Blowout and passing volume",
		Rule:     "A spread at -9.5 or shorter plus a same-team passing or receiving yards Over.",
		Anchor:   "lint-blowout_passing",
	},
	{
		Code:     lintBookRefuses,
		Kind:     CatalogLint,
		Severity: "Red",
		LintKind: LintBook,
		Short:    "Books won't take it",
		Label:    "Books refuse this combo",
		Rule:     "Combinations DraftKings and FanDuel reject.",
		Anchor:   "lint-book_refuses",
	},
	{
		Code:     lintOneGamePile,
		Kind:     CatalogLint,
		Severity: "Note",
		LintKind: LintCrowded,
		Short:    "3 in one game",
		Label:    "Heavy on one game",
		Rule:     "Three or more legs in one game on a multi-game slate (reads \"Everything in one game\" when every leg is in that game).",
		Anchor:   "lint-one_game_pile",
	},
	{
		Code:     lintSameGameParlay,
		Kind:     CatalogLint,
		Severity: "Note",
		LintKind: LintCrowded,
		Short:    "2 in one game",
		Label:    "Same-game parlay tax",
		Rule:     "Two legs in one game on a multi-game slate (hands off to Heavy on one game at three or more legs).",
		Anchor:   "lint-same_game_parlay",
	},
	{
		Code:     lintTDCluster,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintCrowded,
		Short:    "Same end zone",
		Label:    "Touchdown cluster",
		Rule:     "Two or more anytime touchdown bets on one team.",
		Anchor:   "lint-td_cluster",
	},
	{
		Code:     lintReceiverCluster,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintCrowded,
		Short:    "Share the targets",
		Label:    "Same passing game",
		Rule:     "Two or more distinct same-team receivers' Overs with no quarterback passing Over on the slip.",
		Anchor:   "lint-receiver_cluster",
	},
	{
		Code:     lintInjuredPlayer,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintReport,
		Short:    "Injury status",
		Label:    "Injury check",
		Rule:     "A scheduled-game player leg whose player is listed Out, IR, or Doubtful.",
		Anchor:   "lint-injured_player",
	},
	{
		Code:     lintWeatherOver,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintReport,
		Short:    "Weather risk",
		Label:    "Weather heads-up",
		Rule:     "Severe outdoor wind (18+ mph), gusts (28+ mph), rain (0.15+ in), or freezing precipitation beside passing, receiving, kicking, or total Overs.",
		Anchor:   "lint-weather_over",
	},
	{
		Code:     lintBookMayRefuse,
		Kind:     CatalogLint,
		Severity: "Yellow",
		LintKind: LintBook,
		Short:    "Books may block it",
		Label:    "Books may block this combo",
		Rule:     "Combinations the books often restrict.",
		Anchor:   "lint-book_may_refuse",
	},
	{
		Code:     lintPassCatchStack,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "Rise together",
		Label:    "Pass-catch stack",
		Rule:     "A passing Over plus a same-team receiving Over.",
		Anchor:   "lint-pass_catch_stack",
	},
	{
		Code:     lintQuietGameStack,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "Both want a quiet day",
		Label:    "Quiet-game stack",
		Rule:     "A passing Under plus a same-team receiving Under, folding in the game total Under when present.",
		Anchor:   "lint-quiet_game_stack",
	},
	{
		Code:     lintFavRBTD,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "A lead helps the TD",
		Label:    "Favorite and his back",
		Rule:     "A favorite spread at -2.5 or shorter, or a -140 or shorter moneyline, plus a same-team runner's anytime touchdown.",
		Anchor:   "lint-fav_rb_td",
	},
	{
		Code:     lintDogPassingStack,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "Chasing helps both",
		Label:    "Underdog air attack",
		Rule:     "An underdog spread at +6.5 or longer plus a same-team passing or receiving yards Over.",
		Anchor:   "lint-dog_passing_stack",
	},
	{
		Code:     lintShootoutStack,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "All need a shootout",
		Label:    "Shootout stack",
		Rule:     "A passing Over, a same-team receiving Over, and the game total Over.",
		Anchor:   "lint-shootout_stack",
	},
	{
		Code:     lintClockDrainStack,
		Kind:     CatalogLint,
		Severity: "Green",
		LintKind: LintTogether,
		Short:    "Same game script",
		Label:    "Clock-drain stack",
		Rule:     "A favorite spread or moneyline, a same-team rushing Over, and the opponent's team total Under.",
		Anchor:   "lint-clock_drain_stack",
	},
}
