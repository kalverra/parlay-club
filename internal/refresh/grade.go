package refresh

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/slips"
)

// gradeFlightKey returns the single-flight key for grading scope. A nil
// kickoff is the global grade pass; a non-nil kickoff covers only that time.
func gradeFlightKey(kickoff *time.Time) string {
	if kickoff == nil {
		return GradeSource
	}
	return fmt.Sprintf("%s:%d", GradeSource, kickoff.UTC().Unix())
}

func (s *Service) pendingLegsOnFinalGames(
	ctx context.Context,
	kickoff *time.Time,
) ([]db.PendingFinalLeg, error) {
	if kickoff == nil {
		return s.store.PendingLegsOnFinalGames(ctx)
	}
	return s.store.PendingLegsOnFinalGamesForKickoff(ctx, *kickoff)
}

func (s *Service) pendingPickEmOnFinalGames(
	ctx context.Context,
	kickoff *time.Time,
) ([]db.PendingFinalPickEm, error) {
	if kickoff == nil {
		return s.store.PendingPickEmOnFinalGames(ctx)
	}
	return s.store.PendingPickEmOnFinalGamesForKickoff(ctx, *kickoff)
}

// gradeSource auto-grades any PENDING legs and Pick-Em picks on FINAL games.
// A non-nil kickoff narrows the pass to games kicking off at that time.
func (s *Service) gradeSource(now time.Time, kickoff *time.Time) source {
	return source{
		key:       GradeSource,
		flightKey: gradeFlightKey(kickoff),
		due: func(ctx context.Context, _ db.SyncState) (bool, error) {
			pending, err := s.pendingLegsOnFinalGames(ctx, kickoff)
			if err != nil {
				return false, err
			}
			if len(pending) > 0 {
				return true, nil
			}
			pickEmPending, err := s.pendingPickEmOnFinalGames(ctx, kickoff)
			if err != nil {
				return false, err
			}
			return len(pickEmPending) > 0, nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncGrade(ctx, now, kickoff)
		},
	}
}

// syncGrade grades pending legs and pending Pick-Em picks on final games,
// fetching ESPN box scores only for games that have at least one pending
// player-prop leg. A non-nil kickoff narrows the pass to that kickoff.
func (s *Service) syncGrade(ctx context.Context, now time.Time, kickoff *time.Time) (bool, error) {
	pendingLegs, err := s.pendingLegsOnFinalGames(ctx, kickoff)
	if err != nil {
		return false, err
	}
	legsChanged, legsErr := s.syncGradeLegs(ctx, pendingLegs, now)
	pickEmChanged, pickEmErr := s.syncGradePickEm(ctx, kickoff)
	changed := legsChanged || pickEmChanged
	if changed {
		if err := s.store.RecordSync(ctx, GradeSource, now, nil); err != nil {
			return true, errors.Join(legsErr, pickEmErr, err)
		}
	}
	return changed, errors.Join(legsErr, pickEmErr)
}

func (s *Service) syncGradePickEm(ctx context.Context, kickoff *time.Time) (bool, error) {
	pending, err := s.pendingPickEmOnFinalGames(ctx, kickoff)
	if err != nil {
		return false, err
	}
	return s.gradePickEm(ctx, pending)
}

func (s *Service) gradePickEm(ctx context.Context, pending []db.PendingFinalPickEm) (bool, error) {
	if len(pending) == 0 {
		return false, nil
	}

	var updates []db.PickEmGradeUpdate
	for _, item := range pending {
		game := db.Game{
			ID:        item.Pick.GameID,
			HomeTeam:  item.HomeTeam,
			AwayTeam:  item.AwayTeam,
			HomeScore: item.HomeScore,
			AwayScore: item.AwayScore,
			Status:    db.GameFinal,
		}
		result := pickem.GradePick(item.Pick.PickedTeam, game)
		if result != parlay.Pending {
			updates = append(updates, db.PickEmGradeUpdate{
				ID:     item.Pick.ID,
				Result: result,
			})
		}
	}
	if len(updates) == 0 {
		return false, nil
	}

	graded, err := s.store.GradePickEmPicks(ctx, updates)
	if err != nil {
		return false, err
	}
	return graded > 0, nil
}

func (s *Service) syncGradeLegs(
	ctx context.Context,
	pending []db.PendingFinalLeg,
	now time.Time,
) (bool, error) {
	if s.slips == nil || len(pending) == 0 {
		return false, nil
	}

	byGame := make(map[string][]db.PendingFinalLeg)
	var gameOrder []string
	for _, item := range pending {
		if _, seen := byGame[item.GameID]; !seen {
			gameOrder = append(gameOrder, item.GameID)
		}
		byGame[item.GameID] = append(byGame[item.GameID], item)
	}

	var grades []slips.AutoGrade
	gradedSlipSeen := make(map[int64]bool)
	var gradedSlipIDs []int64
	for _, gameID := range gameOrder {
		items := byGame[gameID]
		var box *espn.BoxScore
		if hasPlayerProp(items) {
			if s.boxScore == nil {
				continue
			}
			boxKey := SummarySource(gameID)
			if s.paused(boxKey, now) {
				continue
			}
			val, err, _ := s.flight.Do("box:"+boxKey, func() (any, error) {
				return s.boxScore.BoxScore(archive.WithKey(ctx, boxKey), gameID)
			})
			if err != nil {
				if !s.stopping() {
					s.logger.Error().Err(err).Str("game_id", gameID).Msg("grade boxscore failed")
					s.backOff(boxKey, now)
				}
				continue
			}
			s.clearBackoff(boxKey)
			fetched := val.(espn.BoxScore)
			box = &fetched
		}

		first := items[0]
		gameScore := grader.GameScore{
			HomeTeam:  first.HomeTeam,
			AwayTeam:  first.AwayTeam,
			HomeScore: first.HomeScore,
			AwayScore: first.AwayScore,
			Final:     true,
		}
		for _, item := range items {
			legInput := grader.LegInput{
				Market:     item.Leg.MarketType,
				Team:       derefString(item.Leg.Team),
				PlayerID:   derefString(item.Leg.PlayerID),
				PlayerName: derefString(item.Leg.PlayerName),
				Side:       derefString(item.Leg.Side),
				Line:       item.Leg.Line,
			}
			result := grader.GradeLeg(legInput, gameScore, box)
			if result != parlay.Pending {
				grades = append(grades, slips.AutoGrade{
					LegID:  item.Leg.ID,
					Result: result,
				})
				if !gradedSlipSeen[item.Leg.SlipID] {
					gradedSlipSeen[item.Leg.SlipID] = true
					gradedSlipIDs = append(gradedSlipIDs, item.Leg.SlipID)
				}
			}
		}
	}

	if len(grades) == 0 {
		return false, nil
	}
	for _, slipID := range gradedSlipIDs {
		if err := s.slips.AutoLockVersusIfDue(ctx, slipID); err != nil {
			s.logger.Warn().Err(err).Int64("slip_id", slipID).Msg("auto-lock versus slip before grade")
		}
	}
	if err := s.slips.AutoGradeLegs(ctx, grades); err != nil {
		return false, err
	}
	s.recordLiveSnapshotsForSlips(ctx, gradedSlipIDs, now, false)
	return true, nil
}

func hasPlayerProp(items []db.PendingFinalLeg) bool {
	for _, item := range items {
		if db.IsPlayerMarket(item.Leg.MarketType) {
			return true
		}
	}
	return false
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
