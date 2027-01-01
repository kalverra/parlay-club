package web

import (
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ProtectionAdviceView formats parlay.ProtectionAdvice for locked-slip export
// and payout calculator templates.
type ProtectionAdviceView struct {
	Show     bool
	Verdict  string
	Headline string
	Summary  string
	DotClass string
}

func protectionAdviceView(advice parlay.ProtectionAdvice) ProtectionAdviceView {
	if advice.EligibleCount == 0 || advice.Verdict == parlay.ProtectionNone {
		return ProtectionAdviceView{}
	}

	var dotClass string
	switch advice.Verdict {
	case parlay.ProtectionTake:
		dotClass = "bg-positive"
	case parlay.ProtectionBorderline:
		dotClass = "bg-warning"
	default:
		dotClass = "bg-surface-ink-muted"
	}

	return ProtectionAdviceView{
		Show:     true,
		Verdict:  string(advice.Verdict),
		Headline: advice.Headline,
		Summary:  advice.Summary,
		DotClass: dotClass,
	}
}

func protectionLegs(legs []db.Leg) []parlay.ProtectionLeg {
	out := make([]parlay.ProtectionLeg, 0, len(legs))
	for _, leg := range legs {
		out = append(out, parlay.ProtectionLeg{
			Eligible: isProtectionEligibleLeg(leg),
			Position: inferLegPosition(leg.MarketType),
			Result:   leg.Result,
		})
	}
	return out
}

func isProtectionEligibleLeg(leg db.Leg) bool {
	side := ""
	if leg.Side != nil {
		side = *leg.Side
	}
	return market.IsProtectionEligible(leg.MarketType, side)
}

func inferLegPosition(marketType string) string {
	return market.InferredPosition(marketType)
}
