package picks

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

// startOfWeekProxyMarkets maps normalized player positions to ordered primary
// and fallback OVER prop markets.
var startOfWeekProxyMarkets = map[string][]string{
	"QB": {MarketPassYds, MarketPassTDs},
	"RB": {MarketRushRecYds, MarketRushYds},
	"WR": {MarketRecYds, MarketReceptions},
	"TE": {MarketRecYds, MarketReceptions},
	"K":  {MarketKickerPts},
}

// StartOfWeekProxyMapper maps a line-less start_of_week player pick onto the
// player's primary (IsAlt == false) pre-kickoff OVER prop from the archived
// GameSlate.
type StartOfWeekProxyMapper struct{}

// Map resolves pick onto the first matching primary OVER prop in slate for the
// pick's normalized player position. Returns ok=false when the player or a
// primary proxy market is absent from the slate.
func (StartOfWeekProxyMapper) Map(pick Pick, slate GameSlate) (MappedLeg, bool) {
	normPlayer := db.NormalizePlayerName(pick.Player)
	if normPlayer == "" {
		return MappedLeg{}, false
	}
	teamFilter := strings.ToUpper(strings.TrimSpace(pick.Team))

	var matching []SlateLeg
	pos := strings.ToUpper(strings.TrimSpace(pick.Position))
	for _, leg := range slate.Legs {
		if leg.IsAlt {
			continue
		}
		if db.NormalizePlayerName(leg.PlayerName) != normPlayer {
			continue
		}
		legTeam := strings.ToUpper(strings.TrimSpace(leg.Team))
		if teamFilter != "" && legTeam != "" && legTeam != teamFilter {
			continue
		}
		if pos == "" && leg.Position != "" {
			pos = strings.ToUpper(strings.TrimSpace(leg.Position))
		}
		matching = append(matching, leg)
	}
	if len(matching) == 0 || pos == "" {
		return MappedLeg{}, false
	}

	candidates, ok := startOfWeekProxyMarkets[pos]
	if !ok {
		return MappedLeg{}, false
	}

	for _, market := range candidates {
		for _, leg := range matching {
			if strings.ToUpper(strings.TrimSpace(leg.Market)) != market {
				continue
			}
			if strings.ToUpper(strings.TrimSpace(leg.Side)) != SideOver {
				continue
			}
			if leg.Line == nil {
				continue
			}
			lineCopy := *leg.Line
			return MappedLeg{
				PlayerID:   leg.PlayerID,
				PlayerName: leg.PlayerName,
				Team:       strings.ToUpper(strings.TrimSpace(leg.Team)),
				Position:   pos,
				Market:     market,
				Side:       SideOver,
				Line:       &lineCopy,
				Odds:       leg.Odds,
				FairProb:   leg.FairProb,
				ProxyUsed:  true,
			}, true
		}
	}

	return MappedLeg{}, false
}
