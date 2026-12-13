package refresh

import (
	"context"
	"encoding/json"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/progress"
)

// recordLiveSnapshots captures deduplicated hit-chance snapshots for either a
// single slip (when slipID != 0) or all active/live slips in weekID. Errors are
// logged as warnings so snapshot capture never fails a live refresh pass.
func (s *Service) recordLiveSnapshots(ctx context.Context, slipID, weekID int64, now time.Time) {
	if slipID != 0 {
		s.recordLiveSnapshotsForSlips(ctx, []int64{slipID}, now, true)
		return
	}
	if weekID == 0 {
		return
	}

	slipsWithLegs, err := s.store.SlipsWithLegsForWeek(ctx, weekID, 0, "")
	if err != nil {
		s.logger.Warn().Err(err).Int64("week_id", weekID).Msg("list slips for live prob snapshots")
		return
	}
	if len(slipsWithLegs) == 0 {
		return
	}

	games, err := s.store.GamesForWeek(ctx, weekID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("week_id", weekID).Msg("list games for live prob snapshots")
		return
	}
	gameByID, boxByGame := indexGamesAndBoxes(games)

	for _, swl := range slipsWithLegs {
		if len(swl.Legs) == 0 {
			continue
		}
		s.recordSlipSnapshots(ctx, swl.Slip.ID, swl.Legs, gameByID, boxByGame, now, true)
	}
}

// recordLiveSnapshotsForSlips captures deduplicated hit-chance snapshots for
// the given slip IDs, caching week games across slips in the same week. When
// requireLive is true, slips with no currently live legs are skipped.
func (s *Service) recordLiveSnapshotsForSlips(ctx context.Context, slipIDs []int64, now time.Time, requireLive bool) {
	if len(slipIDs) == 0 {
		return
	}

	type weekIndex struct {
		games map[string]*db.Game
		boxes map[string]*espn.BoxScore
	}
	weeks := make(map[int64]weekIndex)

	for _, slipID := range slipIDs {
		slip, err := s.store.SlipByID(ctx, slipID)
		if err != nil {
			s.logger.Warn().Err(err).Int64("slip_id", slipID).Msg("load slip for live prob snapshots")
			continue
		}
		legs, err := s.store.LegsForSlip(ctx, slipID)
		if err != nil {
			s.logger.Warn().Err(err).Int64("slip_id", slipID).Msg("load legs for live prob snapshots")
			continue
		}
		if len(legs) == 0 {
			continue
		}

		idx, ok := weeks[slip.WeekID]
		if !ok {
			games, err := s.store.GamesForWeek(ctx, slip.WeekID)
			if err != nil {
				s.logger.Warn().Err(err).Int64("week_id", slip.WeekID).Msg("load games for live prob snapshots")
				continue
			}
			gameByID, boxByGame := indexGamesAndBoxes(games)
			idx = weekIndex{games: gameByID, boxes: boxByGame}
			weeks[slip.WeekID] = idx
		}

		s.recordSlipSnapshots(ctx, slipID, legs, idx.games, idx.boxes, now, requireLive)
	}
}

func (s *Service) recordSlipSnapshots(
	ctx context.Context,
	slipID int64,
	legs []db.Leg,
	gameByID map[string]*db.Game,
	boxByGame map[string]*espn.BoxScore,
	now time.Time,
	requireLive bool,
) {
	sp, samples := buildLiveProbSamples(legs, gameByID, boxByGame)
	if !sp.Show || len(samples) == 0 {
		return
	}
	if requireLive && sp.LiveCount == 0 {
		return
	}
	if err := s.store.RecordLiveProbSnapshots(ctx, slipID, now, samples); err != nil {
		s.logger.Warn().Err(err).Int64("slip_id", slipID).Msg("record live prob snapshots")
	}
}

func buildLiveProbSamples(
	legs []db.Leg,
	gameByID map[string]*db.Game,
	boxByGame map[string]*espn.BoxScore,
) (progress.SlipProgress, []db.LiveProbSeriesSample) {
	legProgs := make([]progress.LegProgress, len(legs))
	var earliestLiveKickoff time.Time

	for i, leg := range legs {
		var game *db.Game
		var box *espn.BoxScore
		if leg.GameID != nil && *leg.GameID != "" {
			game = gameByID[*leg.GameID]
			box = boxByGame[*leg.GameID]
		}
		lp := progress.EvaluateLeg(leg, game, box)
		legProgs[i] = lp
		if lp.HasLive && game != nil && !game.Kickoff.IsZero() {
			if earliestLiveKickoff.IsZero() || game.Kickoff.Before(earliestLiveKickoff) {
				earliestLiveKickoff = game.Kickoff
			}
		}
	}

	sp := progress.EvaluateSlip(legProgs)
	if !sp.Show {
		return sp, nil
	}

	samples := make([]db.LiveProbSeriesSample, 0, len(legs)+1)
	samples = append(samples, db.LiveProbSeriesSample{
		LegID:       nil,
		PreGameProb: sp.PreGameProb,
		AnchorAt:    earliestLiveKickoff,
		Prob:        sp.LiveProb,
		State:       normalizeSnapshotState(sp.State),
		ClockLabel:  "",
	})

	for i, leg := range legs {
		lp := legProgs[i]
		if !lp.Counts && lp.State != progress.StatePush && lp.State != progress.StateVoid {
			continue
		}
		if lp.State == progress.StateScheduled {
			continue
		}
		var anchorAt time.Time
		if leg.GameID != nil && *leg.GameID != "" {
			if g := gameByID[*leg.GameID]; g != nil && !g.Kickoff.IsZero() {
				anchorAt = g.Kickoff
			}
		}
		if anchorAt.IsZero() {
			anchorAt = earliestLiveKickoff
		}
		legID := leg.ID
		samples = append(samples, db.LiveProbSeriesSample{
			LegID:       &legID,
			PreGameProb: lp.PreGameProb,
			AnchorAt:    anchorAt,
			Prob:        lp.LiveProb,
			State:       normalizeSnapshotState(lp.State),
			ClockLabel:  lp.ClockLabel,
		})
	}

	return sp, samples
}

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

func normalizeSnapshotState(st progress.State) string {
	switch st {
	case progress.StateScheduled,
		progress.StateLive,
		progress.StateCashed,
		progress.StateBusted,
		progress.StatePush,
		progress.StateVoid:
		return string(st)
	default:
		return string(progress.StateScheduled)
	}
}
