package analyzer

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	valueBaseScore        = 90
	valueHoldFreePct      = 5.0
	valueHoldCap          = -25
	valueMinBooks         = 3
	valuePointSlack       = 1e-6
	valueFactsMax         = 3
	valueGoodMinScore     = 88
	valueRipOffHoldPoints = 3
)

// Explanation is one scoring row. Receipts render these as-is.
type Explanation struct {
	Code   string // stable: explanationChalkTax, explanationHoldDrag, explanationKeyGood, explanationPriceBest, ...
	Label  string // "Heavy chalk tax"
	Impact int    // signed points; 0 for an informational row
	Detail string // "Adds 1.25× and still sinks the ticket about 1 time in 4."
	Anchor string // optional in-page target, e.g. "construction-review"
}

// HitChance is the chance a leg lands, with the tint band and payout share the
// leg row shows. Band only picks a tint and a summary line; it is never shown.
type HitChance struct {
	Prob        float64 // 0..1
	NoVig       bool    // true when Prob comes from the fair reference
	Percent     string  // whole percent, "<1%", or ">99%"
	Band        int     // 1..4 tint
	Summary     string
	PayoutMult  float64 // decimal odds
	PayoutShare float64 // share of a ticket's multiplier; 0 off a slip
}

// SourceLabel names where the chance came from. It is empty when the leg has
// no chance to show.
func (h HitChance) SourceLabel() string {
	switch {
	case h.NoVig:
		return "Fair no-vig chance"
	case h.Percent != "":
		return "Implied from the price"
	default:
		return ""
	}
}

// PayoutShareLine explains a leg's part of the ticket multiplier. It is empty
// off a slip or when the leg has no price.
func (h HitChance) PayoutShareLine() string {
	if h.PayoutShare <= 0 {
		return ""
	}
	return fmt.Sprintf("Carries %d%% of the ticket's payout.", int(math.Round(h.PayoutShare*100)))
}

// PayoutMultLine names the leg's decimal payout.
func (h HitChance) PayoutMultLine() string {
	if h.PayoutMult <= 1 {
		return ""
	}
	return fmt.Sprintf("Pays %.2f×.", h.PayoutMult)
}

// PriceTag is the single-leg value band shown on leg pills and pick boards.
type PriceTag string

// Single-leg price tags in display order from best to worst price.
const (
	PriceTagGood   PriceTag = "Good Price"
	PriceTagFair   PriceTag = "Fair Price"
	PriceTagRipOff PriceTag = "Rip Off"
)

// PriceTags returns the single-leg price tags in display order.
func PriceTags() []PriceTag {
	return []PriceTag{PriceTagGood, PriceTagFair, PriceTagRipOff}
}

// Slug returns the URL and attribute slug for t, or "" when t is empty or unknown.
func (t PriceTag) Slug() string {
	switch t {
	case PriceTagGood:
		return "good"
	case PriceTagFair:
		return "fair"
	case PriceTagRipOff:
		return "rip_off"
	default:
		return ""
	}
}

// ParsePriceTag parses a PriceTag from its slug or display label, case-insensitively.
func ParsePriceTag(raw string) (PriceTag, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "good", "good price":
		return PriceTagGood, true
	case "fair", "fair price":
		return PriceTagFair, true
	case "rip_off", "rip off":
		return PriceTagRipOff, true
	default:
		return "", false
	}
}

// ValueGrade is what a leg's price is worth against the market.
type ValueGrade struct {
	Tag     PriceTag // "" when the leg has no price or no known market
	Score   int
	Verdict string
	Rows    []Explanation
}

// LegReport is everything the leg surfaces render.
type LegReport struct {
	LegID int64
	Hit   HitChance
	Value ValueGrade
	EV    ExpectedValue
	Cut   LegCut
}

// Facts returns up to three rows: the rows that moved the score, largest impact
// first, then the informational rows in their original order.
func (v ValueGrade) Facts() []Explanation {
	moving := make([]Explanation, 0, len(v.Rows))
	info := make([]Explanation, 0, len(v.Rows))
	for _, row := range v.Rows {
		if row.Impact == 0 {
			info = append(info, row)
		} else {
			moving = append(moving, row)
		}
	}
	if len(moving) == 0 && len(info) == 0 {
		return nil
	}
	slices.SortStableFunc(moving, func(left, right Explanation) int {
		return absValueImpact(right.Impact) - absValueImpact(left.Impact)
	})
	rows := make([]Explanation, 0, len(moving)+len(info))
	rows = append(rows, moving...)
	rows = append(rows, info...)
	if len(rows) > valueFactsMax {
		rows = rows[:valueFactsMax]
	}
	return rows
}

// GradeLeg builds the hit chance, value grade, and expected value for one leg.
// A leg without a price, a known market, or an OTHER market gets no value grade.
func GradeLeg(leg Leg, game Game, hasGame bool) LegReport {
	var fair FairRef
	if hasGame {
		fair = ResolveFairRef(leg, game)
	}
	report := LegReport{
		LegID: leg.ID,
		Hit:   hitChanceFromRef(leg, fair),
		EV:    ComputeEV(leg, fair),
	}
	if !hasGame || leg.Odds == 0 || normalizeSharpMarket(leg.Market) == marketOther {
		return report
	}
	report.Value = gradeValue(leg, game)
	return report
}

func hitChanceFor(leg Leg, game Game, hasGame bool) HitChance {
	var fair FairRef
	if hasGame {
		fair = ResolveFairRef(leg, game)
	}
	return hitChanceFromRef(leg, fair)
}

func hitChanceFromRef(leg Leg, fair FairRef) HitChance {
	if fair.Prob > 0 && fair.Prob < 1 {
		return hitChanceFromProb(fair.Prob, true, leg.Odds)
	}
	prob := 0.0
	if leg.Odds != 0 {
		prob = parlay.ImpliedProb(leg.Odds)
	}
	return hitChanceFromProb(prob, false, leg.Odds)
}

func hitChanceFromProb(prob float64, noVig bool, odds int) HitChance {
	chance := HitChance{}
	if odds != 0 {
		chance.PayoutMult = parlay.AmericanToDecimal(odds)
	}
	if isValidUnitProb(prob) {
		chance.Prob = prob
		chance.NoVig = noVig
		chance.Percent = formatHitPercent(prob)
		chance.Band = hitBand(prob)
		chance.Summary = hitSummaries[chance.Band]
	}
	return chance
}

// HitChanceFromReplay rebuilds a chance saved by the Record Book replay.
func HitChanceFromReplay(prob float64, noVig bool, odds int) HitChance {
	return hitChanceFromProb(prob, noVig, odds)
}

// HitChanceFromPrice returns the break-even implied chance for a raw American
// price with no fair reference. An invalid price has no chance.
func HitChanceFromPrice(odds int) HitChance {
	return hitChanceFromRef(Leg{Odds: odds}, FairRef{})
}

// HitChanceFromTwoWay de-vigs a two-way book market (odds vs oppOdds) using the
// power method and returns a no-vig HitChance. When oppOdds is missing or
// de-vigging fails, it falls back to HitChanceFromPrice(odds).
func HitChanceFromTwoWay(odds, oppOdds int) HitChance {
	if odds != 0 && oppOdds != 0 {
		if p, _, _, ok := parlay.DevigTwoWayPower(odds, oppOdds); ok {
			return hitChanceFromProb(p, true, odds)
		}
	}
	return HitChanceFromPrice(odds)
}

// FormatOddsWithImplied prints an American price with its break-even implied
// chance for prose copy, such as "+145 (41% implied)". An invalid price
// returns an empty string.
func FormatOddsWithImplied(odds int) string {
	if odds == 0 {
		return ""
	}
	price := fmt.Sprintf("%+d", odds)
	if chance := HitChanceFromPrice(odds); chance.Percent != "" {
		return price + " (" + chance.Percent + " implied)"
	}
	return price
}

// CombineHitChances multiplies leg chances. NoVig is true only when every
// leg's is. An invalid leg chance means there is no combined chance to show.
func CombineHitChances(chances []HitChance) HitChance {
	if len(chances) == 0 {
		return HitChance{}
	}
	prob := 1.0
	noVig := true
	for _, chance := range chances {
		if !isValidUnitProb(chance.Prob) {
			return HitChance{}
		}
		prob *= chance.Prob
		noVig = noVig && chance.NoVig
	}
	return hitChanceFromProb(prob, noVig, 0)
}

func hitBand(prob float64) int {
	switch {
	case prob >= 0.65:
		return 1
	case prob >= 0.45:
		return 2
	case prob >= 0.25:
		return 3
	default:
		return 4
	}
}

// hitSummaries is one line per tint band. None of them judges the pick.
var hitSummaries = map[int]string{
	1: "Usually hits. Pays like it.",
	2: "About a coin flip. The payout carries the upside.",
	3: "A real swing. This is where the fun is.",
	4: "Long shot. Small stake, big dream.",
}

func formatHitPercent(prob float64) string {
	pct := prob * 100
	switch {
	case pct < 0.5:
		return "<1%"
	case pct > 99:
		return ">99%"
	default:
		return fmt.Sprintf("%d%%", int(math.Round(pct)))
	}
}

func gradeValue(leg Leg, game Game) ValueGrade {
	rows := make([]Explanation, 0, 5)
	if row, ok := chalkTaxRow(leg.Odds); ok {
		rows = append(rows, row)
	}
	if row, ok := holdDragRow(leg, game); ok {
		rows = append(rows, row)
	}
	if row, ok := keyNumberRow(leg); ok {
		rows = append(rows, row)
	}
	rows = append(rows, priceVsMarketRows(leg, game)...)

	score := valueBaseScore
	for _, row := range rows {
		score += row.Impact
	}
	tag := valuePriceTag(score, rows)
	value := ValueGrade{
		Tag:   tag,
		Score: score,
		Rows:  rows,
	}
	value.Verdict = valueVerdict(value.Tag, rows)
	return value
}

func chalkTaxRow(odds int) (Explanation, bool) {
	impact := 0
	switch {
	case odds <= -601:
		impact = -40
	case odds <= -401:
		impact = -25
	case odds <= -301:
		impact = -15
	case odds <= -251:
		impact = -8
	default:
		return Explanation{}, false
	}
	decimal := parlay.AmericanToDecimal(odds)
	return Explanation{
		Code:   explanationChalkTax,
		Label:  "Heavy chalk tax",
		Impact: impact,
		Detail: fmt.Sprintf("Pays %.2f×. That is a lot of price for a small return.", decimal),
	}, true
}

func holdDragRow(leg Leg, game Game) (Explanation, bool) {
	hold := 0.0
	estimated := false
	if quote, ok := marketQuoteForLeg(game, leg); ok && quote.HoldPct > 0 {
		hold = quote.HoldPct
	} else if baseline := baselineHold(leg.Market); baseline > 0 {
		hold = baseline
		estimated = true
	}
	if hold <= valueHoldFreePct/100 {
		return Explanation{}, false
	}
	points := int(math.Round((hold - valueHoldFreePct/100) * 100))
	if points < 1 {
		return Explanation{}, false
	}
	code := explanationHoldDrag
	impact := max(-2*points, valueHoldCap)
	detail := fmt.Sprintf("This market holds %.1f%%, above the 5%% line.", hold*100)
	if estimated {
		code = explanationHoldDragEst
		impact = 0
		detail = fmt.Sprintf(
			"Typical hold here is about %.1f%% (est.), above the 5%% line. That is a guess and does not move the tag.",
			hold*100,
		)
	}
	return Explanation{
		Code:   code,
		Label:  "Hold drag",
		Impact: impact,
		Detail: detail,
	}, true
}

func baselineHold(market string) float64 {
	switch normalizeSharpMarket(market) {
	case marketSpread, marketTotal, marketML:
		return 0.045
	case marketTeamTotal:
		return 0.07
	case marketPassYds, marketPassComp, marketPassAtt, marketPassRushYds,
		marketRushYds, marketRushRecYds, marketRushAtt, marketLongestRush,
		marketRecYds, marketReceptions, marketTargets, marketLongestRec:
		return 0.08
	case marketPassTDs, marketPassInt, marketRushTDs, marketRecTDs,
		marketKickerPts, marketFGMade, marketXPMade,
		marketSacks, marketSoloTackles, marketTacklesAssists:
		return 0.09
	case marketAnytimeTD:
		return 0.12
	default:
		return 0
	}
}

func keyNumberRow(leg Leg) (Explanation, bool) {
	if normalizeSharpMarket(leg.Market) != marketSpread || leg.Line == nil {
		return Explanation{}, false
	}
	line := *leg.Line
	switch {
	case keyLineMatches(line, -2.5), keyLineMatches(line, -6.5),
		keyLineMatches(line, 3.5), keyLineMatches(line, 7.5):
		return Explanation{
			Code:   explanationKeyGood,
			Label:  "Key number",
			Impact: 3,
			Detail: fmt.Sprintf("At %+g, the number sits on the good side of the key.", line),
		}, true
	case keyLineMatches(line, -3.5), keyLineMatches(line, -7.5),
		keyLineMatches(line, 2.5), keyLineMatches(line, 6.5):
		return Explanation{
			Code:   explanationKeyBad,
			Label:  "Bad hook",
			Impact: -4,
			Detail: fmt.Sprintf("At %+g, the hook crosses the key the wrong way.", line),
		}, true
	default:
		return Explanation{}, false
	}
}

func keyLineMatches(line, want float64) bool {
	return math.Abs(line-want) <= lineMatchEpsilon
}

// MarketRead is how a leg's price compares with the books that priced it.
type MarketRead struct {
	Books        int     // books that priced this exact side and line
	Compared     bool    // false under valueMinBooks: no market read
	PointsBetter float64 // implied-chance points under the median; negative is worse
	HoldPct      float64 // percentage points; 0 when unknown, never the baseline estimate
}

// ReadMarket returns how a leg's price compares with the books that priced it.
// It is the single comparison behind the Price vs. market row.
func ReadMarket(leg Leg, game Game) MarketRead {
	quote, found := marketQuoteForLeg(game, leg)
	if !found {
		return MarketRead{}
	}
	read := MarketRead{Books: quote.BookCount}
	if quote.HoldPct > 0 {
		read.HoldPct = quote.HoldPct * 100
	}
	if quote.BookCount < valueMinBooks {
		return read
	}
	legProb := parlay.ImpliedProb(leg.Odds)
	if !(legProb > 0 && legProb < 1) {
		return read
	}
	read.Compared = true
	read.PointsBetter = (quote.MedianImplied - legProb) * 100
	return read
}

func priceVsMarketRows(leg Leg, game Game) []Explanation {
	read := ReadMarket(leg, game)
	if !read.Compared {
		if read.Books < valueMinBooks {
			return []Explanation{priceThinRow(read.Books)}
		}
		return nil
	}
	diff := read.PointsBetter
	switch {
	case diff >= 2-valuePointSlack:
		return []Explanation{{
			Code:   explanationPriceBest,
			Label:  "Price vs. market",
			Impact: 4,
			Detail: fmt.Sprintf("You are %s points better than the median book. Median of %d books.",
				formatValuePoints(diff), read.Books),
		}}
	case diff >= 1-valuePointSlack:
		return []Explanation{{
			Code:   explanationPriceGood,
			Label:  "Price vs. market",
			Impact: 2,
			Detail: fmt.Sprintf("You are %s points better than the median book. Median of %d books.",
				formatValuePoints(diff), read.Books),
		}}
	case diff <= -2+valuePointSlack:
		return []Explanation{{
			Code:   explanationPricePoor,
			Label:  "Price vs. market",
			Impact: -5,
			Detail: fmt.Sprintf("You are %s points over the median book. Median of %d books.",
				formatValuePoints(-diff), read.Books),
		}}
	case diff <= -1+valuePointSlack:
		return []Explanation{{
			Code:   explanationPriceShort,
			Label:  "Price vs. market",
			Impact: -2,
			Detail: fmt.Sprintf("You are %s points over the median book. Median of %d books.",
				formatValuePoints(-diff), read.Books),
		}}
	default:
		return nil
	}
}

func priceThinRow(books int) Explanation {
	detail := "No book has a two-way price on this one yet."
	if books > 0 {
		noun := "books"
		if books == 1 {
			noun = "book"
		}
		detail = fmt.Sprintf("Only %d %s priced this one, so there is no market read.", books, noun)
	}
	return Explanation{
		Code:   explanationPriceThin,
		Label:  "Price vs. market",
		Impact: 0,
		Detail: detail,
	}
}

func formatValuePoints(points float64) string {
	if math.Abs(points-math.Round(points)) < 0.05 {
		return fmt.Sprintf("%.0f", points)
	}
	return fmt.Sprintf("%.1f", points)
}

func valuePriceTag(score int, rows []Explanation) PriceTag {
	positive, negatives, material := false, 0, false
	for _, row := range rows {
		switch row.Code {
		case explanationPriceBest, explanationPriceGood, explanationKeyGood:
			positive = true
		case explanationChalkTax, explanationPricePoor:
			material, negatives = true, negatives+1
		case explanationKeyBad, explanationPriceShort:
			negatives++
		case explanationHoldDrag:
			negatives++
			if holdPoints(row) >= valueRipOffHoldPoints {
				material = true
			}
		}
	}
	switch {
	case material || negatives >= 2:
		return PriceTagRipOff
	case positive && score >= valueGoodMinScore:
		return PriceTagGood
	default:
		return PriceTagFair
	}
}

// holdPoints reads the measured hold row's points over the free line from its
// impact so the materiality threshold and the row's scoring cannot disagree.
func holdPoints(row Explanation) int {
	if row.Impact >= 0 {
		return 0
	}
	return -row.Impact / 2
}

type valueVerdictKey struct {
	tag  PriceTag
	code string
}

var valueVerdicts = map[valueVerdictKey]string{
	{PriceTagGood, explanationKeyGood}:      "Right side of the key. Love the number.",
	{PriceTagGood, explanationPriceBest}:    "Best price on the board. Easy yes.",
	{PriceTagGood, explanationPriceGood}:    "You beat the median. Nice little win.",
	{PriceTagFair, explanationKeyGood}:      "Good number. The rest is fair.",
	{PriceTagFair, explanationPriceBest}:    "You beat the median. Solid price.",
	{PriceTagFair, explanationPriceGood}:    "Slightly ahead of the market. Take it.",
	{PriceTagFair, explanationKeyBad}:       "The hook is the only wart.",
	{PriceTagFair, explanationHoldDrag}:     "The book takes a bite. Still playable.",
	{PriceTagFair, explanationPriceShort}:   "Slightly over the market, still a fair price.",
	{PriceTagFair, explanationPricePoor}:    "You paid over the market, though the rest is fine.",
	{PriceTagRipOff, explanationChalkTax}:   "Expensive insurance. Pays almost nothing and can still sink you.",
	{PriceTagRipOff, explanationHoldDrag}:   "The book takes a big cut here. You are paying for the privilege.",
	{PriceTagRipOff, explanationPriceShort}: "You paid over the market. That is a tax you chose.",
	{PriceTagRipOff, explanationPricePoor}:  "Worst price around, and the market knows it.",
	{PriceTagRipOff, explanationKeyBad}:     "Bad hook on top of a bad price.",
}

const valueFairUnmeasuredVerdict = "No market read yet. Nothing was measured against this price."

var valueVerdictFallbacks = map[PriceTag]string{
	PriceTagGood:   "Priced right. Nothing to fix.",
	PriceTagFair:   "Fair price. Nothing measured wrong.",
	PriceTagRipOff: "The price is the problem. Fix it or move on.",
}

func valueVerdict(tag PriceTag, rows []Explanation) string {
	code := ""
	best := 0
	priceThin := false
	for _, row := range rows {
		if row.Code == explanationPriceThin {
			priceThin = true
		}
		magnitude := absValueImpact(row.Impact)
		if magnitude > best {
			best = magnitude
			code = row.Code
		}
	}
	if verdict, ok := valueVerdicts[valueVerdictKey{tag: tag, code: code}]; ok {
		return verdict
	}
	if tag == PriceTagFair && best == 0 && priceThin {
		return valueFairUnmeasuredVerdict
	}
	return valueVerdictFallbacks[tag]
}

func absValueImpact(impact int) int {
	if impact < 0 {
		return -impact
	}
	return impact
}
