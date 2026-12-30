package record

import (
	"context"
	"strings"

	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
)

// boxReader hands out one game's archived box score, or nil when box scores
// are off for this pass.
type boxReader struct {
	ctx        context.Context
	service    *Service
	byGame     map[string]*espn.BoxScore
	missing    map[string]bool
	allowBoxes bool
}

func (b *boxReader) box(gameID string) *espn.BoxScore {
	if !b.allowBoxes || gameID == "" {
		return nil
	}
	if cached, ok := b.byGame[gameID]; ok {
		return cached
	}
	if b.missing[gameID] {
		return nil
	}
	loaded, found := b.service.archivedBox(b.ctx, gameID)
	if !found {
		b.missing[gameID] = true
		return nil
	}
	b.byGame[gameID] = loaded
	return loaded
}

func (b *boxReader) fill(leg *ProfileLeg) error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	if leg.LegID == 0 || leg.Final != nil {
		return nil
	}
	var box *espn.BoxScore
	if market.IsPlayer(strings.ToUpper(strings.TrimSpace(leg.MarketType))) {
		box = b.box(leg.GameID)
	}
	if final, ok := LegFinalFor(*leg, box); ok {
		value := final
		leg.Final = &value
	}
	return nil
}

// enrichProfileFinals fills the settled number and gap on the legs Record Book
// highlight cards show. With withBoxScores false, player props are skipped and
// only the final score is read, so a page that shows no prop numbers spends no
// archived box score reads.
func (s *Service) enrichProfileFinals(
	ctx context.Context,
	profiles map[int64]Profile,
	withBoxScores bool,
) error {
	reader := &boxReader{
		ctx:        ctx,
		service:    s,
		byGame:     make(map[string]*espn.BoxScore),
		missing:    make(map[string]bool),
		allowBoxes: withBoxScores,
	}
	return s.fillProfileFinals(reader, profiles)
}

// enrichGroupHighlightFinals fills the final score on every highlight leg and
// then the box score behind the group's best bet and worst beat, the two prop
// legs the main Record Book page renders. It reads at most two archived box
// scores.
func (s *Service) enrichGroupHighlightFinals(ctx context.Context, profiles map[int64]Profile) error {
	if err := s.enrichProfileFinals(ctx, profiles, false); err != nil {
		return err
	}

	wanted := make(map[int64]bool, 2)
	if best, ok := BestBestBet(profiles); ok {
		wanted[best.LegID] = true
	}
	if beat, _, ok := WorstWorstBeat(profiles); ok && beat.Deciding.LegID > 0 {
		wanted[beat.Deciding.LegID] = true
	}
	if len(wanted) == 0 {
		return nil
	}

	reader := &boxReader{
		ctx:        ctx,
		service:    s,
		byGame:     make(map[string]*espn.BoxScore),
		missing:    make(map[string]bool),
		allowBoxes: true,
	}
	for userID, profile := range profiles {
		if err := fillWantedFinals(reader, profile, wanted); err != nil {
			return err
		}
		profiles[userID] = profile
	}
	return nil
}

func fillWantedFinals(reader *boxReader, profile Profile, wanted map[int64]bool) error {
	for _, legs := range [][]ProfileLeg{profile.BestBets, profile.WorstBets, profile.ClosestCalls} {
		for i := range legs {
			if wanted[legs[i].LegID] {
				legs[i].Final = nil
				if err := reader.fill(&legs[i]); err != nil {
					return err
				}
			}
		}
	}
	for i := range profile.WorstBeats {
		if wanted[profile.WorstBeats[i].Deciding.LegID] {
			profile.WorstBeats[i].Deciding.Final = nil
			if err := reader.fill(&profile.WorstBeats[i].Deciding); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) fillProfileFinals(reader *boxReader, profiles map[int64]Profile) error {
	for userID, profile := range profiles {
		for i := range profile.BestBets {
			if err := reader.fill(&profile.BestBets[i]); err != nil {
				return err
			}
		}
		for i := range profile.WorstBets {
			if err := reader.fill(&profile.WorstBets[i]); err != nil {
				return err
			}
		}
		for i := range profile.ClosestCalls {
			if err := reader.fill(&profile.ClosestCalls[i]); err != nil {
				return err
			}
		}
		for i := range profile.WorstBeats {
			if err := reader.fill(&profile.WorstBeats[i].Deciding); err != nil {
				return err
			}
		}
		profiles[userID] = profile
	}
	return nil
}
