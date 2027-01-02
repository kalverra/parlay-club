package web

import (
	"fmt"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// SlipCardMoney holds compact odds, hit chance, and payout summary for list
// cards on the Week and Live screens.
type SlipCardMoney struct {
	PriceChance PriceChanceView
	PayoutLabel string
	HasWager    bool
}

// buildSlipCardMoney summarizes combined odds, hit chance, and payout for a
// slip card. A logged viewer wager takes precedence over the legs' combined
// quote and the default preview stake.
func buildSlipCardMoney(
	legs []db.Leg,
	resolver *analyzer.FairProbResolver,
	viewerWager *db.Wager,
) SlipCardMoney {
	var american int
	var decimal float64
	var boostPct, feePct float64
	stake := parlay.DefaultPreviewStake
	hasWager := false

	if viewerWager != nil && viewerWager.Odds != 0 {
		american = viewerWager.Odds
		decimal = parlay.AmericanToDecimal(viewerWager.Odds)
		boostPct = viewerWager.BoostPct
		feePct = viewerWager.ProtectionFeePct
		if viewerWager.Stake > 0 {
			stake = viewerWager.Stake
			hasWager = true
		}
		if boostPct != 0 || feePct != 0 {
			eff := parlay.EffectiveOdds(decimal, boostPct, feePct)
			if eff > 1 {
				american = parlay.DecimalToAmerican(eff)
			}
		}
	} else {
		combinedLegs := make([]parlay.Leg, 0, len(legs))
		for _, leg := range legs {
			if leg.Odds == 0 {
				continue
			}
			combinedLegs = append(combinedLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  leg.Result,
			})
		}
		if len(combinedLegs) > 0 {
			decimal = parlay.CombinedOdds(combinedLegs)
			if decimal > 1 {
				american = parlay.DecimalToAmerican(decimal)
			}
		}
	}

	if american == 0 {
		return SlipCardMoney{}
	}

	var chance analyzer.HitChance
	if len(legs) > 0 && resolver != nil {
		chance = combineLegHitsForOdds(legs, resolverLegHits(legs, resolver))
	}
	if chance.Percent == "" {
		chance = analyzer.HitChanceFromPrice(american)
	}

	var payoutLabel string
	if decimal > 1 && stake > 0 {
		if hasWager {
			outlay := parlay.TotalOutlay(stake, feePct)
			profit := parlay.NetProfit(stake, decimal, boostPct, feePct)
			totalReturn := outlay + profit
			if totalReturn > 0 {
				payoutLabel = fmt.Sprintf("%s → %s",
					parlay.FormatDollars(outlay),
					parlay.FormatDollars(totalReturn),
				)
			}
		} else if _, totalReturn, ok := parlay.PayoutPreview(stake, decimal); ok {
			payoutLabel = fmt.Sprintf("%s → %s",
				parlay.FormatDollars(stake),
				parlay.FormatDollars(totalReturn),
			)
		}
	}

	return SlipCardMoney{
		PriceChance: newPriceChanceView(american, chance),
		PayoutLabel: payoutLabel,
		HasWager:    hasWager,
	}
}

func viewerWagerForSlip(wagersBySlip map[int64][]db.Wager, slipID, viewerID int64) *db.Wager {
	if len(wagersBySlip) == 0 || viewerID <= 0 {
		return nil
	}
	for i := range wagersBySlip[slipID] {
		w := &wagersBySlip[slipID][i]
		if w.UserID == viewerID {
			return w
		}
	}
	return nil
}
