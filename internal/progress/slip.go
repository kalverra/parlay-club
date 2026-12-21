package progress

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// SlipEvaluation holds per-leg and aggregate live progress for a slip.
type SlipEvaluation struct {
	Legs map[int64]LegProgress
	Slip SlipProgress
}

// EvaluateSlipFromGames indexes games, decodes BoxScoreJSON once per live or
// final game (failing soft on invalid JSON), evaluates each leg with optional
// FairProb overrides, and aggregates slip-level progress.
func EvaluateSlipFromGames(
	legs []db.Leg,
	games []db.Game,
	fairProbs map[int64]float64,
) SlipEvaluation {
	gameByID, boxByGame := indexGamesAndBoxes(games)

	legProgs := make(map[int64]LegProgress, len(legs))
	allProgs := make([]LegProgress, 0, len(legs))
	for _, leg := range legs {
		var game *db.Game
		var box *espn.BoxScore
		if leg.GameID != nil && *leg.GameID != "" {
			game = gameByID[*leg.GameID]
			box = boxByGame[*leg.GameID]
		}
		lp := EvaluateLegWithOptions(leg, game, box, EvalOptions{
			FairProb: fairProbs[leg.ID],
		})
		legProgs[leg.ID] = lp
		allProgs = append(allProgs, lp)
	}
	return SlipEvaluation{
		Legs: legProgs,
		Slip: EvaluateSlip(allProgs),
	}
}

// indexGamesAndBoxes builds lookup maps by game ID and decodes BoxScoreJSON
// once per live or final game, failing soft on malformed JSON.
func indexGamesAndBoxes(games []db.Game) (map[string]*db.Game, map[string]*espn.BoxScore) {
	gameByID := make(map[string]*db.Game, len(games))
	boxByGame := make(map[string]*espn.BoxScore)
	for i := range games {
		g := &games[i]
		gameByID[g.ID] = g
		if (g.Status == db.GameLive || g.Status == db.GameFinal) && g.BoxScoreJSON != nil && *g.BoxScoreJSON != "" {
			var box espn.BoxScore
			if err := json.Unmarshal([]byte(*g.BoxScoreJSON), &box); err == nil {
				boxByGame[g.ID] = &box
			}
		}
	}
	return gameByID, boxByGame
}

// EvaluateSlip aggregates individual leg evaluations into a combined parlay
// progress summary. Pushed and voided legs (Counts == false) are excluded from
// probabilities, counts, and bar progress.
func EvaluateSlip(legs []LegProgress) SlipProgress {
	if len(legs) == 0 {
		return SlipProgress{
			State:     StateScheduled,
			Tone:      toneNeutral,
			ProbTrend: trendFlat,
		}
	}

	out := SlipProgress{
		PreGameProb: 1.0,
		LiveProb:    1.0,
	}

	var sumPct float64
	for _, leg := range legs {
		if leg.HasLive {
			out.Show = true
		}
		if !leg.Counts {
			continue
		}

		out.TotalCount++
		out.PreGameProb *= leg.PreGameProb

		switch leg.State {
		case StateBusted:
			out.LostCount++
			out.LiveProb = 0
			out.Segments = append(out.Segments, BarSegment{FillPct: 100, Tone: toneLost})
		case StateCashed:
			out.HitCount++
			sumPct += 100
			out.Segments = append(out.Segments, BarSegment{FillPct: 100, Tone: toneWon})
		case StateLive:
			out.LiveCount++
			out.LiveProb *= leg.LiveProb
			fill := clamp(leg.ProgressPct, 0, 100)
			sumPct += fill
			tone := leg.Tone
			if tone == "" {
				tone = toneNeutral
			}
			out.Segments = append(out.Segments, BarSegment{FillPct: fill, Tone: tone})
		default:
			out.ScheduledCount++
			out.LiveProb *= leg.LiveProb
			out.Segments = append(out.Segments, BarSegment{FillPct: 0, Tone: toneNeutral})
		}
	}

	if out.TotalCount == 0 {
		out.State = StatePush
		out.Tone = toneNeutral
		out.Summary = "Push"
		out.ProbTrend = trendFlat
		return out
	}

	out.ProgressPct = sumPct / float64(out.TotalCount)

	switch {
	case out.LostCount > 0:
		out.State = StateBusted
		out.Tone = toneLost
		out.LiveProb = 0
		out.Summary = fmt.Sprintf("%d/%d hit · %d lost", out.HitCount, out.TotalCount, out.LostCount)
	case out.HitCount == out.TotalCount:
		out.State = StateCashed
		out.Tone = toneWon
		out.LiveProb = 1.0
		out.ProgressPct = 100
		out.Summary = fmt.Sprintf("%d/%d hit", out.HitCount, out.TotalCount)
	case out.Show:
		out.State = StateLive
		if out.LiveProb >= out.PreGameProb {
			out.Tone = toneOnTrack
		} else {
			out.Tone = toneTrailing
		}
		out.Summary = formatLiveSummary(out.HitCount, out.TotalCount, out.LiveCount, out.ScheduledCount)
	default:
		out.State = StateScheduled
		out.Tone = toneNeutral
		out.Summary = fmt.Sprintf("%d/%d hit", out.HitCount, out.TotalCount)
	}

	out.ProbDelta, out.ProbTrend = probDeltaAndTrend(out.PreGameProb, out.LiveProb, true)
	return out
}

func formatLiveSummary(hit, total, live, scheduled int) string {
	parts := []string{fmt.Sprintf("%d/%d hit", hit, total)}
	if live > 0 {
		parts = append(parts, fmt.Sprintf("%d live", live))
	}
	if scheduled > 0 {
		parts = append(parts, fmt.Sprintf("%d upcoming", scheduled))
	}
	return strings.Join(parts, " · ")
}
