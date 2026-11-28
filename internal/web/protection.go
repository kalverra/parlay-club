package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ProtectionAdviceView formats parlay.ProtectionAdvice for locked-slip export
// and payout calculator templates.
type ProtectionAdviceView struct {
	Show       bool
	Verdict    string
	Headline   string
	Summary    string
	BadgeClass string
}

func protectionAdviceView(advice parlay.ProtectionAdvice) ProtectionAdviceView {
	if advice.EligibleCount == 0 || advice.Verdict == parlay.ProtectionNone {
		return ProtectionAdviceView{}
	}

	var badgeClass string
	switch advice.Verdict {
	case parlay.ProtectionTake:
		badgeClass = "border-positive bg-positive-soft text-positive-ink"
	case parlay.ProtectionBorderline:
		badgeClass = "border-warning bg-warning-soft text-warning-ink"
	default:
		badgeClass = "border-line bg-surface-2 text-ink-muted"
	}

	return ProtectionAdviceView{
		Show:       true,
		Verdict:    string(advice.Verdict),
		Headline:   advice.Headline,
		Summary:    advice.Summary,
		BadgeClass: badgeClass,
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

	switch market {
	case "PASS_YDS", "PASS_TDS", "RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "REC_YDS", "RECEPTIONS", "KICKER_PTS":
		return side == "OVER"
	case "ANYTIME_TD":
		return side == "YES" || side == ""
	default:
		return false
	}
}

func inferLegPosition(marketType string) string {
	switch strings.ToUpper(strings.TrimSpace(marketType)) {
	case "PASS_YDS", "PASS_TDS":
		return "QB"
	case "RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS":
		return "RB"
	case "KICKER_PTS":
		return "K"
	default:
		return ""
	}
}
