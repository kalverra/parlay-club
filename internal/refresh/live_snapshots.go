package refresh

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

type snapshotWeekData struct {
	games []db.Game
	eval  *progress.Week
}

func (s *Service) loadSnapshotWeek(ctx context.Context, weekID int64) (snapshotWeekData, error) {
	games, err := s.store.GamesForWeek(ctx, weekID)
	if err != nil {
		return snapshotWeekData{}, err
	}
	odds, err := s.store.OddsForWeek(ctx, weekID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("week_id", weekID).Msg("load odds for live prob snapshots")
		odds = nil
	}
	return snapshotWeekData{
		games: games,
		eval:  progress.NewWeek(games, odds),
	}, nil
}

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

	weekData, err := s.loadSnapshotWeek(ctx, weekID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("week_id", weekID).Msg("list games for live prob snapshots")
		return
	}

	for _, swl := range slipsWithLegs {
		s.recordSlipSnapshots(ctx, swl.Slip, swl.Legs, weekData, now, true)
	}
}

// recordLiveSnapshotsForSlips captures deduplicated hit-chance snapshots for
// the given slip IDs, caching week games and odds across slips in the same
// week. When requireLive is true, slips with no currently live legs are skipped.
func (s *Service) recordLiveSnapshotsForSlips(ctx context.Context, slipIDs []int64, now time.Time, requireLive bool) {
	if len(slipIDs) == 0 {
		return
	}

	weeks := make(map[int64]snapshotWeekData)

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

		weekData, ok := weeks[slip.WeekID]
		if !ok {
			weekData, err = s.loadSnapshotWeek(ctx, slip.WeekID)
			if err != nil {
				s.logger.Warn().Err(err).Int64("week_id", slip.WeekID).Msg("load games for live prob snapshots")
				continue
			}
			weeks[slip.WeekID] = weekData
		}

		s.recordSlipSnapshots(ctx, slip, legs, weekData, now, requireLive)
	}
}

func (s *Service) recordSlipSnapshots(
	ctx context.Context,
	slip db.Slip,
	legs []db.Leg,
	weekData snapshotWeekData,
	now time.Time,
	requireLive bool,
) {
	if len(legs) == 0 {
		return
	}
	if slip.Mode.IsVersus() && !slips.IsVersusRevealed(slip, weekData.games, now) {
		return
	}

	ev := weekData.eval.Evaluate(legs)
	if !ev.Slip.Show {
		return
	}
	if requireLive && ev.Slip.LiveCount == 0 {
		return
	}

	var prevBySeries map[int64]seriesSnapshotHistory
	if prevSnaps, err := s.store.LiveProbSnapshotsForSlip(ctx, slip.ID); err != nil {
		s.logger.Warn().Err(err).Int64("slip_id", slip.ID).Msg("load prior live prob snapshots")
	} else {
		prevBySeries = latestSnapshotBySeries(prevSnaps)
	}

	samples := buildLiveProbSamplesFromEval(
		legs, ev, weekData.eval, prevBySeries, !slip.Mode.IsVersus(),
	)
	if len(samples) == 0 {
		return
	}
	if err := s.store.RecordLiveProbSnapshots(ctx, slip.ID, now, samples); err != nil {
		s.logger.Warn().Err(err).Int64("slip_id", slip.ID).Msg("record live prob snapshots")
	}
}

type seriesSnapshotHistory struct {
	latest        db.LiveProbSnapshot
	hasLatest     bool
	lastNote      string
	lastNoteClock string
	hasLastNote   bool
}

func latestSnapshotBySeries(snaps []db.LiveProbSnapshot) map[int64]seriesSnapshotHistory {
	if len(snaps) == 0 {
		return nil
	}
	latest := make(map[int64]seriesSnapshotHistory)
	for _, snap := range snaps {
		var key int64
		if snap.LegID != nil {
			key = *snap.LegID
		}
		entry := latest[key]
		entry.latest = snap
		entry.hasLatest = true
		if snap.EventNote != "" {
			entry.lastNote = snap.EventNote
			entry.lastNoteClock = snap.ClockLabel
			entry.hasLastNote = true
		}
		latest[key] = entry
	}
	return latest
}

const maxEventNoteLen = 48

type legSnapshotNoteCandidate struct {
	leg          db.Leg
	lp           progress.LegProgress
	note         string
	delta        float64
	newlySettled bool
}

func buildLiveProbSamplesFromEval(
	legs []db.Leg,
	ev progress.SlipEvaluation,
	week *progress.Week,
	prevBySeries map[int64]seriesSnapshotHistory,
	includeSlipSeries bool,
) []db.LiveProbSeriesSample {
	sp := ev.Slip
	earliestLiveKickoff := ev.EarliestLiveKickoff
	capHint := len(legs)
	if includeSlipSeries {
		capHint++
	}
	samples := make([]db.LiveProbSeriesSample, 0, capHint)
	if includeSlipSeries {
		samples = append(samples, db.LiveProbSeriesSample{
			LegID:       nil,
			PreGameProb: sp.PreGameProb,
			AnchorAt:    earliestLiveKickoff,
			Prob:        sp.LiveProb,
			State:       normalizeSnapshotState(sp.State),
			ClockLabel:  "",
		})
	}

	candidates := make([]legSnapshotNoteCandidate, 0, len(legs))
	for _, leg := range legs {
		lp := ev.Legs[leg.ID]
		if !lp.Counts && lp.State != progress.StatePush && lp.State != progress.StateVoid {
			continue
		}
		if lp.State == progress.StateScheduled {
			continue
		}
		var anchorAt time.Time
		var box *espn.BoxScore
		if leg.GameID != nil && *leg.GameID != "" {
			g, b := week.Game(*leg.GameID)
			if g != nil && !g.Kickoff.IsZero() {
				anchorAt = g.Kickoff
			}
			box = b
		}
		if anchorAt.IsZero() {
			anchorAt = earliestLiveKickoff
		}

		prev := prevBySeries[leg.ID]
		prevProb := lp.PreGameProb
		if prev.hasLatest {
			prevProb = prev.latest.Prob()
		}
		delta := lp.LiveProb - prevProb
		stateStr := normalizeSnapshotState(lp.State)
		newlySettled := isTerminalState(lp.State) && (!prev.hasLatest || prev.latest.State != stateStr)
		note := legEventNote(leg, lp, box, prev, delta)

		if lp.Counts {
			candidates = append(candidates, legSnapshotNoteCandidate{
				leg:          leg,
				lp:           lp,
				note:         note,
				delta:        delta,
				newlySettled: newlySettled,
			})
		}

		legID := leg.ID
		samples = append(samples, db.LiveProbSeriesSample{
			LegID:       &legID,
			PreGameProb: lp.PreGameProb,
			AnchorAt:    anchorAt,
			Prob:        lp.LiveProb,
			State:       stateStr,
			ClockLabel:  lp.ClockLabel,
			EventNote:   note,
		})
	}

	if includeSlipSeries {
		samples[0].EventNote = slipEventNote(sp, candidates)
	}
	return samples
}

func isTerminalState(st progress.State) bool {
	switch st {
	case progress.StateCashed, progress.StateBusted, progress.StatePush, progress.StateVoid:
		return true
	default:
		return false
	}
}

func legEventNote(
	leg db.Leg,
	lp progress.LegProgress,
	box *espn.BoxScore,
	prev seriesSnapshotHistory,
	delta float64,
) string {
	switch lp.State {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StatePush:
		return "Pushed"
	case progress.StateVoid:
		return "Void"
	}

	if plays := progress.NotablePlaysForLegs(box, []db.Leg{leg}); len(plays) > 0 {
		latest := plays[len(plays)-1]
		note := formatNotablePlayNote(leg, latest)
		if note != "" {
			truncated := truncateEventNote(note, maxEventNoteLen)
			isStaleRepeat := prev.hasLastNote && truncated == prev.lastNote &&
				(latest.ClockLabel == "" || latest.ClockLabel == prev.lastNoteClock)
			if !isStaleRepeat {
				return truncated
			}
		}
	}

	if math.Abs(delta) >= 0.03 && strings.TrimSpace(lp.StatLabel) != "" {
		return truncateEventNote(lp.StatLabel, maxEventNoteLen)
	}
	return ""
}

func slipEventNote(sp progress.SlipProgress, candidates []legSnapshotNoteCandidate) string {
	bestIdx := -1
	for i, c := range candidates {
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		best := candidates[bestIdx]
		if c.newlySettled != best.newlySettled {
			if c.newlySettled {
				bestIdx = i
			}
			continue
		}
		if c.newlySettled && best.newlySettled {
			if c.lp.State == progress.StateBusted && best.lp.State != progress.StateBusted {
				bestIdx = i
				continue
			}
		}
		cAbs := math.Abs(c.delta)
		bAbs := math.Abs(best.delta)
		if cAbs > bAbs {
			bestIdx = i
		} else if cAbs == bAbs && c.note != "" && best.note == "" {
			bestIdx = i
		}
	}

	if bestIdx >= 0 {
		best := candidates[bestIdx]
		legLabel := shortLegLabel(best.leg)
		if best.newlySettled && best.note != "" {
			if legLabel != "" {
				return truncateEventNote(legLabel+" "+strings.ToLower(best.note), maxEventNoteLen)
			}
			return truncateEventNote(best.note, maxEventNoteLen)
		}
		if best.note != "" {
			market := strings.ToUpper(strings.TrimSpace(best.leg.MarketType))
			if db.IsPlayerMarket(market) && best.leg.PlayerName != nil &&
				strings.TrimSpace(*best.leg.PlayerName) != "" {
				return truncateEventNote(shortPlayerName(*best.leg.PlayerName)+" "+best.note, maxEventNoteLen)
			}
			if legLabel != "" && !strings.Contains(best.note, legLabel) {
				return truncateEventNote(best.note+" · "+legLabel, maxEventNoteLen)
			}
			return truncateEventNote(best.note, maxEventNoteLen)
		}
	}

	switch sp.State {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StatePush:
		return "Pushed"
	case progress.StateVoid:
		return "Void"
	default:
		return ""
	}
}

func formatNotablePlayNote(leg db.Leg, play progress.NotablePlay) string {
	var impact progress.PlayLegImpact
	if len(play.Impacts) > 0 {
		impact = play.Impacts[0]
	}
	lowerType := strings.ToLower(play.Type)
	lowerText := strings.ToLower(play.Text)
	team := strings.TrimSpace(play.TeamAbbrev)
	legLabel := shortLegLabel(leg)

	if play.Turnover {
		kind := "Turnover"
		switch {
		case strings.Contains(lowerType, "interception") || strings.Contains(lowerText, "intercept"):
			kind = "INT"
		case strings.Contains(lowerType, "fumble") || strings.Contains(lowerText, "fumble"):
			kind = "Fumble"
		}
		if impact.Sentiment == progress.SentimentHurts && legLabel != "" {
			return fmt.Sprintf("%s · hurts %s", kind, legLabel)
		}
		if impact.Sentiment == progress.SentimentHelps && legLabel != "" {
			return fmt.Sprintf("%s · helps %s", kind, legLabel)
		}
		if team != "" {
			return team + " " + kind
		}
		return kind
	}

	if play.ScoringPlay {
		kind := "Score"
		switch {
		case strings.Contains(lowerType, "touchdown") || strings.Contains(lowerText, "touchdown"):
			kind = "TD"
		case strings.Contains(lowerType, "field goal") || strings.Contains(lowerText, "field goal"):
			kind = "FG"
		case strings.Contains(lowerType, "safety") || strings.Contains(lowerText, "safety"):
			kind = "Safety"
		}
		if team != "" {
			return team + " " + kind
		}
		return kind
	}

	market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if market == "RECEPTIONS" {
		if play.Yards > 0 {
			return fmt.Sprintf("+1 rec, +%d yds", play.Yards)
		}
		return "+1 rec"
	}
	if db.IsPlayerMarket(market) {
		if play.Yards > 0 {
			return fmt.Sprintf("+%d yds", play.Yards)
		}
		if play.Yards < 0 {
			return fmt.Sprintf("%d yds", play.Yards)
		}
	}
	if play.Yards >= 15 && team != "" {
		return fmt.Sprintf("%s +%d yds", team, play.Yards)
	}
	return ""
}

func shortLegLabel(leg db.Leg) string {
	sel := strings.TrimSpace(leg.Selection)
	if sel != "" {
		return truncateEventNote(sel, 20)
	}
	if leg.Team != nil {
		return strings.TrimSpace(*leg.Team)
	}
	return ""
}

func shortPlayerName(full string) string {
	fields := strings.Fields(full)
	if len(fields) == 0 {
		return ""
	}
	if len(fields) >= 3 {
		last := strings.TrimSuffix(strings.ToUpper(fields[len(fields)-1]), ".")
		switch last {
		case "JR", "SR", "II", "III", "IV", "V":
			return fields[len(fields)-2]
		}
	}
	return fields[len(fields)-1]
}

func truncateEventNote(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen == 1 {
		return "…"
	}
	return strings.TrimSpace(string(runes[:maxLen-1])) + "…"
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
