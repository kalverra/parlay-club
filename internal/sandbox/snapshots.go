package sandbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

type legSnapshotStep struct {
	prob       float64
	state      string
	clockLabel string
	eventNote  string
}

type stageSnapshotTick struct {
	at         time.Time
	clockLabel string
	eventNote  string
	legs       map[LegID]legSnapshotStep
}

// SeedStageSnapshots populates realistic, multi-point live hit-chance
// snapshots for the seeded Sunday slip at stage. Morning has no live games and
// clears any prior snapshots without writing new ones.
func SeedStageSnapshots(ctx context.Context, store *db.Store, seed Seed, stage Stage) error {
	if store == nil {
		return errors.New("seed stage snapshots: no store")
	}
	if seed.Slip.ID == 0 {
		return errors.New("seed stage snapshots: no seeded slip")
	}
	if err := store.DeleteLiveProbSnapshotsForSlip(ctx, seed.Slip.ID); err != nil {
		return fmt.Errorf("seed stage snapshots: %w", err)
	}

	ticks := stageSnapshotTicks(stage)
	if len(ticks) == 0 {
		return nil
	}

	defs := LegDefinitions()
	preGameByLeg := make(map[LegID]float64, len(defs))
	slipPreGame := 1.0
	for _, def := range defs {
		p := parlay.ImpliedProb(def.Odds)
		preGameByLeg[def.ID] = p
		slipPreGame *= p
	}

	slipAnchorAt := time.Date(2026, time.November, 8, 14, 30, 0, 0, time.UTC)

	for _, tick := range ticks {
		samples := make([]db.LiveProbSeriesSample, 0, len(defs)+1)
		slipProb := 1.0
		allCashed := true
		anyBusted := false

		for _, def := range defs {
			legID, ok := seed.Legs[def.ID]
			if !ok {
				continue
			}
			step, ok := tick.legs[def.ID]
			if !ok {
				slipProb *= preGameByLeg[def.ID]
				allCashed = false
				continue
			}
			slipProb *= step.prob
			if step.state != "CASHED" {
				allCashed = false
			}
			if step.state == "BUSTED" {
				anyBusted = true
			}
			id := legID
			samples = append(samples, db.LiveProbSeriesSample{
				LegID:       &id,
				PreGameProb: preGameByLeg[def.ID],
				AnchorAt:    legWindowAnchor(def.ID),
				Prob:        step.prob,
				State:       step.state,
				ClockLabel:  step.clockLabel,
				EventNote:   step.eventNote,
			})
		}

		slipState := "LIVE"
		switch {
		case anyBusted:
			slipState = "BUSTED"
			slipProb = 0
		case allCashed:
			slipState = "CASHED"
			slipProb = 1
		}

		allSamples := make([]db.LiveProbSeriesSample, 0, len(samples)+1)
		allSamples = append(allSamples, db.LiveProbSeriesSample{
			LegID:       nil,
			PreGameProb: slipPreGame,
			AnchorAt:    slipAnchorAt,
			Prob:        slipProb,
			State:       slipState,
			ClockLabel:  tick.clockLabel,
			EventNote:   tick.eventNote,
		})
		allSamples = append(allSamples, samples...)

		if err := store.RecordLiveProbSnapshots(ctx, seed.Slip.ID, tick.at, allSamples); err != nil {
			return fmt.Errorf("seed stage snapshots (%s at %s): %w", stage, tick.at.Format(time.RFC3339), err)
		}
	}

	return nil
}

func legWindowAnchor(id LegID) time.Time {
	switch id {
	case LegAdaBengalsML, LegCleoFeaturedUnder:
		return time.Date(2026, time.November, 8, 14, 30, 0, 0, time.UTC)
	case LegAdaChiefsSpread, LegBenPackersML, LegCleoPackersOver:
		return time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)
	case LegBenRamsSpread:
		return time.Date(2026, time.November, 8, 21, 25, 0, 0, time.UTC)
	default:
		return time.Date(2026, time.November, 8, 14, 30, 0, 0, time.UTC)
	}
}

func stageSnapshotTicks(stage Stage) []stageSnapshotTick {
	switch stage {
	case Morning:
		return nil
	case EarlyLoss:
		return earlyLossSnapshotTicks()
	case AllClear, SundayComplete:
		return allClearSnapshotTicks()
	default:
		return nil
	}
}

func earlyLossSnapshotTicks() []stageSnapshotTick {
	return []stageSnapshotTick{
		{
			at:         time.Date(2026, time.November, 8, 14, 45, 0, 0, time.UTC),
			clockLabel: "Q1 6:12",
			eventNote:  "CIN TD · CIN ML",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 0.69, state: "LIVE", clockLabel: "Q1 6:12", eventNote: "CIN TD"},
				LegCleoFeaturedUnder: {prob: 0.58, state: "LIVE", clockLabel: "Q1 6:12"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 15, 5, 0, 0, time.UTC),
			clockLabel: "Q2 8:40",
			eventNote:  "Opp TD · CIN ML",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 0.48, state: "LIVE", clockLabel: "Q2 8:40", eventNote: "Opp TD"},
				LegCleoFeaturedUnder: {prob: 0.51, state: "LIVE", clockLabel: "Q2 8:40", eventNote: "Pace rising"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 15, 20, 0, 0, time.UTC),
			clockLabel: "Halftime",
			eventNote:  "INT · hurts CIN ML",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML: {
					prob:       0.34,
					state:      "LIVE",
					clockLabel: "Halftime",
					eventNote:  "INT · hurts CIN ML",
				},
				LegCleoFeaturedUnder: {prob: 0.62, state: "LIVE", clockLabel: "Halftime", eventNote: "Defensive 2Q"},
			},
		},
		{
			at:         EarlyLossTime(),
			clockLabel: "Q3 4:15",
			eventNote:  "CIN ML busted",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 0.00, state: "BUSTED", clockLabel: "Final", eventNote: "Busted"},
				LegCleoFeaturedUnder: {prob: 0.66, state: "LIVE", clockLabel: "Q3 4:15"},
			},
		},
	}
}

func allClearSnapshotTicks() []stageSnapshotTick {
	return []stageSnapshotTick{
		{
			at:         time.Date(2026, time.November, 8, 14, 55, 0, 0, time.UTC),
			clockLabel: "Q1 4:20",
			eventNote:  "CIN TD · CIN ML",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 0.70, state: "LIVE", clockLabel: "Q1 4:20", eventNote: "CIN TD"},
				LegCleoFeaturedUnder: {prob: 0.57, state: "LIVE", clockLabel: "Q1 4:20"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 17, 30, 0, 0, time.UTC),
			clockLabel: "Final",
			eventNote:  "CIN ML cashed",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 18, 15, 0, 0, time.UTC),
			clockLabel: "Q1 10:20",
			eventNote:  "KC TD · KC -9.5",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegAdaChiefsSpread:   {prob: 0.61, state: "LIVE", clockLabel: "Q1 10:20", eventNote: "KC TD"},
				LegBenPackersML:      {prob: 0.49, state: "LIVE", clockLabel: "Q1 9:10"},
				LegCleoPackersOver:   {prob: 0.58, state: "LIVE", clockLabel: "Q1 9:10", eventNote: "Early TD"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 19, 45, 0, 0, time.UTC),
			clockLabel: "Q3 5:10",
			eventNote:  "GB TD · GB ML",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegAdaChiefsSpread:   {prob: 0.74, state: "LIVE", clockLabel: "Q3 5:10", eventNote: "KC FG"},
				LegBenPackersML:      {prob: 0.68, state: "LIVE", clockLabel: "Q3 4:40", eventNote: "GB TD"},
				LegCleoPackersOver:   {prob: 0.72, state: "LIVE", clockLabel: "Q3 4:40", eventNote: "GB TD"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 21, 15, 0, 0, time.UTC),
			clockLabel: "Final",
			eventNote:  "KC -9.5 cashed",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegAdaChiefsSpread:   {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
				LegBenPackersML:      {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
				LegCleoPackersOver:   {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
			},
		},
		{
			at:         time.Date(2026, time.November, 8, 22, 0, 0, 0, time.UTC),
			clockLabel: "Q2 6:30",
			eventNote:  "LAR TD · LAR -4.5",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegAdaChiefsSpread:   {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegBenPackersML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoPackersOver:   {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegBenRamsSpread:     {prob: 0.67, state: "LIVE", clockLabel: "Q2 6:30", eventNote: "LAR TD"},
			},
		},
		{
			at:         AllClearTime(),
			clockLabel: "Final",
			eventNote:  "LAR -4.5 cashed",
			legs: map[LegID]legSnapshotStep{
				LegAdaBengalsML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoFeaturedUnder: {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegAdaChiefsSpread:   {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegBenPackersML:      {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegCleoPackersOver:   {prob: 1.00, state: "CASHED", clockLabel: "Final"},
				LegBenRamsSpread:     {prob: 1.00, state: "CASHED", clockLabel: "Final", eventNote: "Cashed"},
			},
		},
	}
}
