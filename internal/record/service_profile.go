package record

import (
	"context"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func profileGameFromDB(game db.Game) *ProfileGame {
	return &ProfileGame{
		HomeTeam:  game.HomeTeam,
		AwayTeam:  game.AwayTeam,
		HomeLogo:  db.StringValue(game.HomeLogo),
		AwayLogo:  db.StringValue(game.AwayLogo),
		HomeColor: db.StringValue(game.HomeColor),
		AwayColor: db.StringValue(game.AwayColor),
		Kickoff:   game.Kickoff,
		Status:    game.Status,
		HomeScore: game.HomeScore,
		AwayScore: game.AwayScore,
	}
}

func profileGamesByID(games map[string]db.Game) map[string]*ProfileGame {
	out := make(map[string]*ProfileGame, len(games))
	for id, game := range games {
		out[id] = profileGameFromDB(game)
	}
	return out
}

func profileGameForLeg(games map[string]*ProfileGame, gameID *string) *ProfileGame {
	if gameID == nil {
		return nil
	}
	return games[*gameID]
}

func profileLegFromDB(
	leg db.Leg,
	slip db.Slip,
	week db.Week,
	hit analyzer.HitChance,
	game *ProfileGame,
) ProfileLeg {
	return ProfileLeg{
		LegID:         leg.ID,
		UserID:        leg.UserID,
		SlipID:        slip.ID,
		SlipName:      slip.Name,
		SlipCreatedAt: slip.CreatedAt,
		Week:          week,
		GameID:        db.StringValue(leg.GameID),
		MarketType:    leg.MarketType,
		Selection:     leg.Selection,
		Team:          db.StringValue(leg.Team),
		PlayerID:      db.StringValue(leg.PlayerID),
		PlayerName:    db.StringValue(leg.PlayerName),
		Side:          db.StringValue(leg.Side),
		Line:          leg.Line,
		Odds:          leg.Odds,
		Hit:           hit,
		Result:        leg.Result,
		Game:          game,
	}
}

func (s *Service) buildCoOpProfiles(
	ctx context.Context,
	slipsIn []db.GradedSlip,
	legs []db.Leg,
	memberBets map[int64][]MemberBet,
	includeClosest bool,
) (map[int64]Profile, error) {
	profiles := make(map[int64]Profile, len(memberBets))
	if len(memberBets) == 0 {
		return profiles, nil
	}

	gameIDs := make([]string, 0)
	seenGame := make(map[string]struct{})
	legsBySlip := make(map[int64][]db.Leg)
	for _, leg := range legs {
		legsBySlip[leg.SlipID] = append(legsBySlip[leg.SlipID], leg)
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		if _, ok := seenGame[*leg.GameID]; ok {
			continue
		}
		seenGame[*leg.GameID] = struct{}{}
		gameIDs = append(gameIDs, *leg.GameID)
	}
	slimGames, err := s.store.SlimGamesByIDs(ctx, gameIDs)
	if err != nil {
		return nil, err
	}
	gameByID := profileGamesByID(slimGames)

	hitByLegID := make(map[int64]analyzer.HitChance, len(legs))
	for _, bets := range memberBets {
		for _, bet := range bets {
			hitByLegID[bet.Leg.ID] = bet.Hit
		}
	}

	lostSlipIDs := make([]int64, 0)
	beatsBySlip := make(map[int64]ProfileSlipBeat)
	for _, gs := range slipsIn {
		if gs.Slip.Result != parlay.Lost {
			continue
		}
		lostSlipIDs = append(lostSlipIDs, gs.Slip.ID)
		slipLegs := legsBySlip[gs.Slip.ID]
		lostCount := 0
		var deciding db.Leg
		for _, leg := range slipLegs {
			if leg.Result == parlay.Lost {
				lostCount++
				deciding = leg
			}
		}
		beat := ProfileSlipBeat{
			SlipID:        gs.Slip.ID,
			SlipName:      gs.Slip.Name,
			SlipCreatedAt: gs.Slip.CreatedAt,
			Week:          gs.Week,
			LegCount:      len(slipLegs),
			LostLegCount:  lostCount,
		}
		if lostCount == 1 {
			beat.DecidingLegID = deciding.ID
			beat.DecidingUserID = deciding.UserID
			beat.DecidingLeg = deciding.Selection
			beat.Odds = deciding.Odds
			beat.Hit = hitByLegID[deciding.ID]
			beat.Deciding = profileLegFromDB(
				deciding, gs.Slip, gs.Week, beat.Hit, profileGameForLeg(gameByID, deciding.GameID),
			)
		}
		beatsBySlip[gs.Slip.ID] = beat
	}

	peaks, err := s.store.LiveProbPeakPctForSlips(ctx, lostSlipIDs)
	if err != nil {
		return nil, err
	}
	for slipID, peak := range peaks {
		beat, ok := beatsBySlip[slipID]
		if !ok {
			continue
		}
		value := peak
		beat.LivePeakPct = &value
		beatsBySlip[slipID] = beat
	}

	legsByUser := make(map[int64][]ProfileLeg, len(memberBets))
	beatsByUser := make(map[int64][]ProfileSlipBeat, len(memberBets))
	legGroups := make([][]ProfileLeg, 0, len(memberBets))
	for userID, bets := range memberBets {
		profileLegs := make([]ProfileLeg, 0, len(bets))
		beats := make([]ProfileSlipBeat, 0)
		seenSlip := make(map[int64]struct{})
		for _, bet := range bets {
			leg := bet.Leg
			profileLegs = append(profileLegs, profileLegFromDB(
				leg, bet.Slip, bet.Week, bet.Hit, profileGameForLeg(gameByID, leg.GameID),
			))
			if _, ok := seenSlip[bet.Slip.ID]; ok {
				continue
			}
			seenSlip[bet.Slip.ID] = struct{}{}
			if beat, ok := beatsBySlip[bet.Slip.ID]; ok {
				beats = append(beats, beat)
			}
		}
		legsByUser[userID] = profileLegs
		beatsByUser[userID] = beats
		legGroups = append(legGroups, profileLegs)
	}
	if includeClosest {
		if err := s.enrichCloseness(ctx, legGroups); err != nil {
			return nil, err
		}
	}
	for userID, profileLegs := range legsByUser {
		profiles[userID] = BuildProfile(ProfileInput{Legs: profileLegs, Beats: beatsByUser[userID]})
	}
	if err := s.enrichHighlightFinals(ctx, profiles, includeClosest); err != nil {
		return nil, err
	}
	return profiles, nil
}

// enrichHighlightFinals fills each highlight leg's settled number. The
// closest-call part already reads archived box scores, so it fills every
// highlight leg; the main page fills the score-only numbers plus the box
// scores behind the group's own best bet and worst beat.
func (s *Service) enrichHighlightFinals(
	ctx context.Context,
	profiles map[int64]Profile,
	withBoxScores bool,
) error {
	if withBoxScores {
		return s.enrichProfileFinals(ctx, profiles, true)
	}
	return s.enrichGroupHighlightFinals(ctx, profiles)
}

func (s *Service) buildVersusProfiles(
	ctx context.Context,
	memberMatches map[int64][]VersusMemberMatch,
	includeClosest bool,
) (map[int64]Profile, error) {
	profiles := make(map[int64]Profile, len(memberMatches))
	if len(memberMatches) == 0 {
		return profiles, nil
	}

	gameIDs := make([]string, 0)
	seenGame := make(map[string]struct{})
	for _, matches := range memberMatches {
		for _, match := range matches {
			for _, leg := range match.Legs {
				if leg.GameID == nil || *leg.GameID == "" {
					continue
				}
				if _, ok := seenGame[*leg.GameID]; ok {
					continue
				}
				seenGame[*leg.GameID] = struct{}{}
				gameIDs = append(gameIDs, *leg.GameID)
			}
		}
	}
	slimGames, err := s.store.SlimGamesByIDs(ctx, gameIDs)
	if err != nil {
		return nil, err
	}
	gameByID := profileGamesByID(slimGames)

	legsByUser := make(map[int64][]ProfileLeg, len(memberMatches))
	beatsByUser := make(map[int64][]ProfileSlipBeat, len(memberMatches))
	legGroups := make([][]ProfileLeg, 0, len(memberMatches))
	for userID, matches := range memberMatches {
		profileLegs := make([]ProfileLeg, 0)
		beats := make([]ProfileSlipBeat, 0)
		for _, match := range matches {
			lostCount := 0
			var deciding db.Leg
			for _, leg := range match.Legs {
				profileLegs = append(profileLegs, profileLegFromDB(
					leg,
					match.Slip,
					match.Week,
					analyzer.HitChanceFromPrice(leg.Odds),
					profileGameForLeg(gameByID, leg.GameID),
				))
				if leg.Result == parlay.Lost {
					lostCount++
					deciding = leg
				}
			}
			if match.Status != slips.VersusStatusLost || lostCount != 1 {
				continue
			}
			beats = append(beats, ProfileSlipBeat{
				SlipID:         match.Slip.ID,
				SlipName:       match.Slip.Name,
				SlipCreatedAt:  match.Slip.CreatedAt,
				Week:           match.Week,
				LegCount:       len(match.Legs),
				LostLegCount:   1,
				DecidingLegID:  deciding.ID,
				DecidingUserID: deciding.UserID,
				DecidingLeg:    deciding.Selection,
				Deciding: profileLegFromDB(
					deciding,
					match.Slip,
					match.Week,
					analyzer.HitChanceFromPrice(deciding.Odds),
					profileGameForLeg(gameByID, deciding.GameID),
				),
				Odds: deciding.Odds,
				Hit:  analyzer.HitChanceFromPrice(deciding.Odds),
			})
		}
		legsByUser[userID] = profileLegs
		beatsByUser[userID] = beats
		legGroups = append(legGroups, profileLegs)
	}
	if includeClosest {
		if err := s.enrichCloseness(ctx, legGroups); err != nil {
			return nil, err
		}
	}
	for userID, profileLegs := range legsByUser {
		profiles[userID] = BuildProfile(ProfileInput{Legs: profileLegs, Beats: beatsByUser[userID]})
	}
	if err := s.enrichHighlightFinals(ctx, profiles, includeClosest); err != nil {
		return nil, err
	}
	return profiles, nil
}

func buildPickEmHighlights(
	picks []db.SeasonPickEmPick,
	games map[string]db.Game,
) (PickEmTeamHighlights, map[int64]PickEmTeamHighlights) {
	gameByID := profileGamesByID(games)
	all := make([]PickEmTeamPick, 0, len(picks))
	byUser := make(map[int64][]PickEmTeamPick)
	for _, item := range picks {
		p := PickEmTeamPick{
			PickID:     item.Pick.ID,
			UserID:     item.Pick.UserID,
			Week:       item.Week,
			PickedTeam: item.Pick.PickedTeam,
			Result:     item.Pick.Result,
		}
		if game, ok := gameByID[item.Pick.GameID]; ok {
			p.Game = game
		}
		all = append(all, p)
		byUser[item.Pick.UserID] = append(byUser[item.Pick.UserID], p)
	}
	group := BuildPickEmTeamHighlights(all)
	members := make(map[int64]PickEmTeamHighlights, len(byUser))
	for userID, userPicks := range byUser {
		members[userID] = BuildPickEmTeamHighlights(userPicks)
	}
	return group, members
}
