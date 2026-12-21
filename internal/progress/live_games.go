package progress

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// QuarterProgress holds one quarter (or OT) label and 0..100 fill percentage.
type QuarterProgress struct {
	Label   string
	FillPct int
}

// LiveGameGroup holds one game's live progress summary, sorted leg IDs,
// quarter fills, and most-recent-first notable plays. Unlinked legs share a
// group with GameID == "", Game == nil, and Status == "UNLINKED".
type LiveGameGroup struct {
	GameID          string
	Game            *db.Game
	Status          string
	ClockLabel      string
	GameProgressPct int
	Quarters        []QuarterProgress
	NotablePlays    []NotablePlay // most recent first
	LegIDs          []int64
}

// NotablePlaysForGame decodes a live or final game's BoxScoreJSON (failing
// soft) and returns matching notable plays in most-recent-first order.
func NotablePlaysForGame(game db.Game, legs []db.Leg) []NotablePlay {
	if (game.Status != db.GameLive && game.Status != db.GameFinal) ||
		game.BoxScoreJSON == nil || *game.BoxScoreJSON == "" || len(legs) == 0 {
		return nil
	}
	var box espn.BoxScore
	if err := json.Unmarshal([]byte(*game.BoxScoreJSON), &box); err != nil {
		return nil
	}
	return notablePlaysFromBox(&box, legs)
}

// GroupLiveGames groups legs by game (plus an UNLINKED bucket for nil or
// unknown GameIDs), sorts legs within each group by live state then LegID,
// computes quarter fills and most-recent-first notable plays, and sorts groups
// by status (LIVE, SCHEDULED, FINAL, UNLINKED), kickoff time, and GameID.
func GroupLiveGames(
	legs []db.Leg,
	games []db.Game,
	legProgs map[int64]LegProgress,
) []LiveGameGroup {
	gameByID, boxByGame := indexGamesAndBoxes(games)

	legsByGame := make(map[string][]db.Leg)
	for _, leg := range legs {
		gid := ""
		if leg.GameID != nil {
			gid = *leg.GameID
		}
		if gid != "" {
			if _, found := gameByID[gid]; !found {
				gid = ""
			}
		}
		legsByGame[gid] = append(legsByGame[gid], leg)
	}

	groups := make([]LiveGameGroup, 0, len(legsByGame))
	for gid, groupLegs := range legsByGame {
		slices.SortFunc(groupLegs, func(a, b db.Leg) int {
			la, okA := legProgs[a.ID]
			lb, okB := legProgs[b.ID]
			if c := cmp.Compare(legStateSortOrder(la, okA), legStateSortOrder(lb, okB)); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		legIDs := make([]int64, len(groupLegs))
		for i, leg := range groupLegs {
			legIDs[i] = leg.ID
		}
		if gid == "" {
			groups = append(groups, LiveGameGroup{
				Status: "UNLINKED",
				LegIDs: legIDs,
			})
			continue
		}
		g := gameByID[gid]
		remFrac := RemainingFraction(g.Status, g.Period, g.Clock)
		groups = append(groups, LiveGameGroup{
			GameID:          g.ID,
			Game:            g,
			Status:          string(g.Status),
			ClockLabel:      ClockLabel(g.Status, g.Period, g.Clock),
			GameProgressPct: roundPct((1.0 - remFrac) * 100),
			Quarters:        computeQuarters(*g, remFrac),
			NotablePlays:    notablePlaysFromBox(boxByGame[gid], groupLegs),
			LegIDs:          legIDs,
		})
	}

	slices.SortFunc(groups, func(a, b LiveGameGroup) int {
		if c := cmp.Compare(liveGameStatusOrder(a.Status), liveGameStatusOrder(b.Status)); c != 0 {
			return c
		}
		if a.Game != nil && b.Game != nil {
			if c := a.Game.Kickoff.Compare(b.Game.Kickoff); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.GameID, b.GameID)
	})
	return groups
}

func notablePlaysFromBox(box *espn.BoxScore, legs []db.Leg) []NotablePlay {
	plays := NotablePlaysForLegs(box, legs)
	if len(plays) == 0 {
		return nil
	}
	slices.Reverse(plays)
	return plays
}

func computeQuarters(g db.Game, remFrac float64) []QuarterProgress {
	inOT := g.Period != nil && *g.Period >= 5 && (g.Status == db.GameLive || g.Status == db.GameFinal)
	if inOT {
		otFill := 100
		if g.Status == db.GameLive {
			otFill = roundPct((1.0 - remFrac/maxOTRemFrac) * 100)
		}
		return []QuarterProgress{
			{Label: "Q1", FillPct: 100},
			{Label: "Q2", FillPct: 100},
			{Label: "Q3", FillPct: 100},
			{Label: "Q4", FillPct: 100},
			{Label: "OT", FillPct: otFill},
		}
	}
	elapsedPct := (1.0 - remFrac) * 100
	quarters := make([]QuarterProgress, 4)
	for i := range quarters {
		quarters[i] = QuarterProgress{
			Label:   fmt.Sprintf("Q%d", i+1),
			FillPct: roundPct((elapsedPct - float64(i)*25.0) / 25.0 * 100.0),
		}
	}
	return quarters
}

func liveGameStatusOrder(status string) int {
	switch status {
	case string(db.GameLive):
		return 0
	case string(db.GameScheduled):
		return 1
	case string(db.GameFinal):
		return 2
	default:
		return 3
	}
}

func legStateSortOrder(lp LegProgress, ok bool) int {
	if !ok {
		return 1
	}
	switch lp.State {
	case StateLive:
		return 0
	case StateScheduled:
		return 1
	case StateUnavailable:
		return 2
	case StateCashed:
		return 3
	case StateBusted:
		return 4
	case StatePush, StateVoid:
		return 5
	default:
		return 6
	}
}

func roundPct(pct float64) int {
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		return 0
	}
	return min(max(int(math.Round(pct)), 0), 100)
}
