package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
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
		dotClass = "bg-ink-muted"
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
	market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	side := ""
	if leg.Side != nil {
		side = strings.ToUpper(strings.TrimSpace(*leg.Side))
	}

	if market == "ANYTIME_TD" {
		return side == "YES" || side == ""
	}
	if db.IsPlayerMarket(market) {
		return side == "OVER"
	}
	return false
}

func inferLegPosition(marketType string) string {
	switch strings.ToUpper(strings.TrimSpace(marketType)) {
	case "PASS_YDS", "PASS_TDS", "PASS_ATT", "PASS_COMP", "PASS_INT", "PASS_RUSH_YDS":
		return "QB"
	case "RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "RUSH_TDS", "LONGEST_RUSH":
		return "RB"
	case "KICKER_PTS", "FG_MADE", "XP_MADE":
		return "K"
	default:
		return ""
	}
}
