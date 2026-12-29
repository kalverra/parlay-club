package record

import (
	"context"
	"maps"
	"slices"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/replay"
)

// Period selects all time or one NFL season for the Record Book.
type Period = db.Period

// Service loads group Record Book data from SQLite and replay.Cache.
type Service struct {
	store  *db.Store
	cache  *replay.Cache
	logger zerolog.Logger
	boxes  archivedBoxCache
}

// New constructs a Service backed by store and cache. When cache is nil,
// replay-grade lookups return empty grades without error.
func New(store *db.Store, cache *replay.Cache, logger zerolog.Logger) *Service {
	return &Service{
		store:  store,
		cache:  cache,
		logger: logger,
	}
}

// SeasonReport holds a group's loaded parlay Record Book, transparency
// summary, newest-first slip list, and pre-indexed member bet history.
type SeasonReport struct {
	Period       Period
	AllSeasons   []int
	Users        []db.User
	Book         Book
	Transparency TransparencySummary
	Slips        []SlipEntry // newest-first
	// GradesCold is true when the main page skipped replay grades because at
	// least one season in the period was not cached yet.
	GradesCold bool
	memberBets map[int64][]MemberBet
	profiles   map[int64]Profile
	usersByID  map[int64]db.User
}

// MemberBets returns the user's newest-first graded leg history for the season.
func (r SeasonReport) MemberBets(userID int64) []MemberBet {
	return r.memberBets[userID]
}

// Profile returns the member's pure highlight profile for the period.
func (r SeasonReport) Profile(userID int64) Profile {
	return r.profiles[userID]
}

// GroupClosestCall returns the single closest call across all group members.
func (r SeasonReport) GroupClosestCall() (ProfileLeg, bool) {
	return BestClosestCall(r.profiles)
}

// GroupBestBet returns the single best bet across all group members.
func (r SeasonReport) GroupBestBet() (ProfileLeg, bool) {
	return BestBestBet(r.profiles)
}

// GroupWorstBeat returns the single worst beat across all group members and
// the user whose profile supplied it.
func (r SeasonReport) GroupWorstBeat() (WorstBeat, int64, bool) {
	return WorstWorstBeat(r.profiles)
}

// HasGradedLegs reports whether the period has any legs on graded slips.
func (r SeasonReport) HasGradedLegs() bool {
	return len(r.memberBets) > 0
}

// UserByID looks up a user present in the season's Record Book.
func (r SeasonReport) UserByID(userID int64) (db.User, bool) {
	u, ok := r.usersByID[userID]
	return u, ok
}

// SlipEntry is one graded slip in a season report with its replay grade,
// score, unit P/L, and Process vs. Outcome classification.
type SlipEntry struct {
	Slip           db.Slip
	Week           db.Week
	ParlayGrade    string
	ParlayScore    int
	UnitsPL        float64
	ProcessOutcome analyzer.ProcessOutcome
}

// MemberBet is one graded leg in a member's season bet history with sole-killer,
// Process vs. Outcome, and replayed Hit chance fields precomputed.
type MemberBet struct {
	Week               db.Week
	Slip               db.Slip
	SlipGrade          string
	SlipProcessOutcome analyzer.ProcessOutcome
	Leg                db.Leg
	LegGrade           string
	Hit                analyzer.HitChance
	SoleKiller         bool
	NetVotes           int
}

// PickEmSeasonReport holds a group's loaded Pick-Em season Record Book.
type PickEmSeasonReport struct {
	Period           Period
	AllSeasons       []int
	Users            []db.User
	Record           pickem.Record
	TeamHighlights   PickEmTeamHighlights
	memberHighlights map[int64]PickEmTeamHighlights
	usersByID        map[int64]db.User
}

// UserByID looks up a user present in the Pick-Em season report.
func (r PickEmSeasonReport) UserByID(userID int64) (db.User, bool) {
	u, ok := r.usersByID[userID]
	return u, ok
}

// MemberTeamHighlights returns one Pick-Em member's team highlights.
func (r PickEmSeasonReport) MemberTeamHighlights(userID int64) PickEmTeamHighlights {
	return r.memberHighlights[userID]
}

// LoadSeason loads a group's parlay Record Book, transparency summary,
// newest-first slip list, and per-member bet history for period. It never
// replays archived odds: grades are used only when every season in period is
// already cached, and GradesCold reports when replay would still be needed.
func (s *Service) LoadSeason(ctx context.Context, groupID int64, period Period) (SeasonReport, error) {
	return s.loadSeason(ctx, groupID, period, false, false)
}

// LoadSeasonReplay is LoadSeason for follow-up Record Book parts: it replays
// any uncached season in period so every grade is present.
func (s *Service) LoadSeasonReplay(ctx context.Context, groupID int64, period Period) (SeasonReport, error) {
	return s.loadSeason(ctx, groupID, period, true, false)
}

// LoadSeasonClosest is LoadSeason for the closest-call follow-up part: it also
// reads archived box score margins, without replaying archived odds.
func (s *Service) LoadSeasonClosest(ctx context.Context, groupID int64, period Period) (SeasonReport, error) {
	return s.loadSeason(ctx, groupID, period, false, true)
}

func (s *Service) loadSeason(
	ctx context.Context,
	groupID int64,
	period Period,
	replayMissing bool,
	includeClosest bool,
) (SeasonReport, error) {
	allSeasons, err := s.store.SeasonsForGroup(ctx, groupID)
	if err != nil {
		return SeasonReport{}, err
	}

	slips, err := s.store.GradedSlipsForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return SeasonReport{}, err
	}
	legs, err := s.store.GradedLegsForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return SeasonReport{}, err
	}
	users, err := s.store.RecordUsersForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return SeasonReport{}, err
	}
	wagers, err := s.store.WagersForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return SeasonReport{}, err
	}
	votes, err := s.store.VotesForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return SeasonReport{}, err
	}

	grades, cold := s.loadGradesForPeriod(ctx, groupID, slips, replayMissing)
	recSlips, recLegs := toRecordSlipsAndLegs(slips, legs, grades.Legs, votes)
	book := buildRecordBook(period.Season, recSlips, recLegs, users, wagers)
	transparency := BuildTransparency(recSlips, recLegs, grades)

	slipEntries, memberBets := buildSeasonEntries(slips, legs, recLegs, grades, votes)
	profiles, err := s.buildCoOpProfiles(ctx, slips, legs, memberBets, includeClosest)
	if err != nil {
		return SeasonReport{}, err
	}
	return SeasonReport{
		Period:       period,
		AllSeasons:   allSeasons,
		Users:        users,
		Book:         book,
		Transparency: transparency,
		Slips:        slipEntries,
		GradesCold:   cold,
		memberBets:   memberBets,
		profiles:     profiles,
		usersByID:    indexUsers(users),
	}, nil
}

// LoadVersusSeason loads a group's Versus Record Book and per-member Versus
// match history for period.
func (s *Service) LoadVersusSeason(
	ctx context.Context,
	groupID int64,
	period Period,
) (VersusSeasonReport, error) {
	return s.loadVersusSeason(ctx, groupID, period, false)
}

// LoadVersusSeasonClosest is LoadVersusSeason for the closest-call follow-up
// part: it also reads archived box score margins.
func (s *Service) LoadVersusSeasonClosest(
	ctx context.Context,
	groupID int64,
	period Period,
) (VersusSeasonReport, error) {
	return s.loadVersusSeason(ctx, groupID, period, true)
}

func (s *Service) loadVersusSeason(
	ctx context.Context,
	groupID int64,
	period Period,
	includeClosest bool,
) (VersusSeasonReport, error) {
	allSeasons, err := s.store.VersusSeasonsForGroup(ctx, groupID)
	if err != nil {
		return VersusSeasonReport{}, err
	}

	slipsList, err := s.store.GradedVersusSlipsForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return VersusSeasonReport{}, err
	}
	legs, err := s.store.GradedVersusLegsForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return VersusSeasonReport{}, err
	}
	users, err := s.store.VersusRecordUsersForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return VersusSeasonReport{}, err
	}
	wagers, err := s.store.VersusWagersForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return VersusSeasonReport{}, err
	}

	grades, _ := s.loadGradesForPeriod(ctx, groupID, slipsList, false)
	book, memberMatches := BuildVersus(period.Season, slipsList, legs, users, wagers)
	attachVersusLegHits(memberMatches, grades)
	profiles, err := s.buildVersusProfiles(ctx, memberMatches, includeClosest)
	if err != nil {
		return VersusSeasonReport{}, err
	}
	return VersusSeasonReport{
		Period:        period,
		AllSeasons:    allSeasons,
		Users:         users,
		Book:          book,
		memberMatches: memberMatches,
		profiles:      profiles,
		usersByID:     indexUsers(users),
	}, nil
}

// LoadPickEmSeason loads a group's Pick-Em Record Book for period using a
// single batched user query.
func (s *Service) LoadPickEmSeason(
	ctx context.Context,
	groupID int64,
	period Period,
) (PickEmSeasonReport, error) {
	allSeasons, err := s.store.PickEmSeasonsForGroup(ctx, groupID)
	if err != nil {
		return PickEmSeasonReport{}, err
	}

	picks, err := s.store.PickEmPicksForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return PickEmSeasonReport{}, err
	}
	users, err := s.store.PickEmUsersForGroupPeriod(ctx, groupID, period)
	if err != nil {
		return PickEmSeasonReport{}, err
	}

	gameIDSet := make(map[string]struct{}, len(picks))
	gameIDs := make([]string, 0, len(picks))
	for _, item := range picks {
		if _, exists := gameIDSet[item.Pick.GameID]; !exists {
			gameIDSet[item.Pick.GameID] = struct{}{}
			gameIDs = append(gameIDs, item.Pick.GameID)
		}
	}

	var gamesMap map[string]db.Game
	if len(gameIDs) > 0 {
		var err error
		gamesMap, err = s.store.SlimGamesByIDs(ctx, gameIDs)
		if err != nil {
			return PickEmSeasonReport{}, err
		}
	}
	games := make([]db.Game, 0, len(gamesMap))
	for _, g := range gamesMap {
		games = append(games, g)
	}

	pickEmMembers := make([]pickem.Member, 0, len(users))
	for _, u := range users {
		pickEmMembers = append(pickEmMembers, pickem.Member{
			ID:          u.ID,
			Name:        u.Name,
			AvatarColor: string(u.AvatarColor),
		})
	}

	teamHighlights, memberHighlights := buildPickEmHighlights(picks, gamesMap)
	return PickEmSeasonReport{
		Period:           period,
		AllSeasons:       allSeasons,
		Users:            users,
		Record:           pickem.BuildRecord(period.Season, picks, games, pickEmMembers),
		TeamHighlights:   teamHighlights,
		memberHighlights: memberHighlights,
		usersByID:        indexUsers(users),
	}, nil
}

// LoadWeeklyRecap resolves the requested settled week (defaulting to the
// newest settled week for groupID) and computes a cross-mode Weekly Club Recap
// using batched SQLite reads and cached replay grades. It never triggers
// metered syncs.
func (s *Service) LoadWeeklyRecap(
	ctx context.Context,
	groupID int64,
	requestedWeekID int64,
) (WeeklyRecap, error) {
	settledWeeks, err := s.store.SettledWeeksForGroup(ctx, groupID)
	if err != nil {
		return WeeklyRecap{}, err
	}
	if len(settledWeeks) == 0 {
		return WeeklyRecap{SettledWeeks: settledWeeks}, nil
	}

	var target db.Week
	found := false
	if requestedWeekID > 0 {
		for _, wk := range settledWeeks {
			if wk.ID == requestedWeekID {
				target = wk
				found = true
				break
			}
		}
		if !found {
			return WeeklyRecap{SettledWeeks: settledWeeks}, nil
		}
	} else {
		target = settledWeeks[0]
	}

	slipsWithLegs, err := s.store.SlipsWithLegsForWeek(ctx, target.ID, groupID, db.SlipGraded)
	if err != nil {
		return WeeklyRecap{}, err
	}

	coopSlipIDs := make([]int64, 0, len(slipsWithLegs))
	for _, sw := range slipsWithLegs {
		if !sw.Slip.Mode.IsVersus() {
			coopSlipIDs = append(coopSlipIDs, sw.Slip.ID)
		}
	}

	snapshotsBySlip, err := s.store.LiveProbSnapshotsForSlips(ctx, coopSlipIDs)
	if err != nil {
		return WeeklyRecap{}, err
	}

	pickEmPicks, err := s.store.PickEmPicksForGroupWeek(ctx, groupID, target.ID)
	if err != nil {
		return WeeklyRecap{}, err
	}

	users, err := s.loadRecapUsers(ctx, groupID, target.Season)
	if err != nil {
		return WeeklyRecap{}, err
	}

	grades := s.loadGrades(ctx, groupID, target.Season)
	return BuildWeeklyRecap(target, settledWeeks, slipsWithLegs, snapshotsBySlip, pickEmPicks, users, grades), nil
}

func (s *Service) loadRecapUsers(ctx context.Context, groupID int64, season int) ([]db.User, error) {
	byID := make(map[int64]db.User)
	add := func(list []db.User) {
		for _, u := range list {
			byID[u.ID] = u
		}
	}

	coopUsers, err := s.store.RecordUsersForGroupSeason(ctx, groupID, season)
	if err != nil {
		return nil, err
	}
	add(coopUsers)

	versusUsers, err := s.store.VersusRecordUsersForGroupSeason(ctx, groupID, season)
	if err != nil {
		return nil, err
	}
	add(versusUsers)

	pickEmUsers, err := s.store.PickEmUsersForGroupSeason(ctx, groupID, season)
	if err != nil {
		return nil, err
	}
	add(pickEmUsers)

	users := make([]db.User, 0, len(byID))
	for _, u := range byID {
		users = append(users, u)
	}
	return users, nil
}

// SlumpNudge inspects a group's graded slips in the week's season and returns
// a sharp-friend slump heads-up when the trailing losing streak is at least
// analyzer.MinSlumpStreak.
func (s *Service) SlumpNudge(
	ctx context.Context,
	groupID int64,
	weekID int64,
	openSlipLegs int,
) (*analyzer.SlumpNudge, error) {
	week, err := s.store.WeekByID(ctx, weekID)
	if err != nil {
		return nil, err
	}
	gradedSlips, err := s.store.GradedSlipsForGroupSeason(ctx, groupID, week.Season)
	if err != nil {
		return nil, err
	}

	var streakIDs []int64
	for _, gs := range gradedSlips {
		switch gs.Slip.Result {
		case parlay.Won, parlay.Push:
			streakIDs = streakIDs[:0]
		case parlay.Lost:
			streakIDs = append(streakIDs, gs.Slip.ID)
		}
	}
	if len(streakIDs) < analyzer.MinSlumpStreak {
		return nil, nil
	}

	legsBySlip, err := s.store.LegsForSlips(ctx, streakIDs)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int64("group_id", groupID).
			Int("season", week.Season).
			Msg("record service: legs for slump nudge")
		legsBySlip = nil
	}
	grades := s.loadGrades(ctx, groupID, week.Season)

	inputs := make([]analyzer.SlumpSlipInput, 0, len(gradedSlips))
	for _, gs := range gradedSlips {
		input := analyzer.SlumpSlipInput{
			SlipID:   gs.Slip.ID,
			Result:   gs.Slip.Result,
			LegCount: len(legsBySlip[gs.Slip.ID]),
		}
		if summary, ok := grades.SlipSummaries[gs.Slip.ID]; ok {
			input.ParlayLetter = summary.ParlayLetter
			input.RedConflicts = len(summary.RedCodes)
			input.HasBloat = summary.HasBloat
			input.HighHoldLegs = summary.HighHoldLegs
		} else if letter := grades.Slips[gs.Slip.ID]; letter != "" {
			input.ParlayLetter = letter
		}
		inputs = append(inputs, input)
	}

	return analyzer.BuildSlumpNudge(inputs, openSlipLegs), nil
}

// SlipProcessOutcome returns the Process vs. Outcome classification for one
// graded slip. Non-graded slips, missing replay grades, or a nil cache return
// a zero ProcessOutcome without error.
func (s *Service) SlipProcessOutcome(ctx context.Context, slip db.Slip) (analyzer.ProcessOutcome, error) {
	if slip.Status != db.SlipGraded || s.cache == nil {
		return analyzer.ProcessOutcome{}, nil
	}
	week, err := s.store.WeekByID(ctx, slip.WeekID)
	if err != nil {
		return analyzer.ProcessOutcome{}, err
	}
	grades := s.loadGrades(ctx, slip.GroupID, week.Season)
	grade := grades.Slips[slip.ID]
	if grade == "" {
		return analyzer.ProcessOutcome{}, nil
	}
	return analyzer.ClassifyProcessResult(grade, slip.Result), nil
}

func (s *Service) loadGradesForPeriod(
	ctx context.Context,
	groupID int64,
	slips []db.GradedSlip,
	replayMissing bool,
) (replay.RecordGrades, bool) {
	if s.cache == nil || groupID <= 0 || len(slips) == 0 {
		return replay.RecordGrades{}, false
	}

	seen := make(map[int]struct{})
	seasons := make([]int, 0)
	for _, gs := range slips {
		if _, ok := seen[gs.Week.Season]; ok {
			continue
		}
		seen[gs.Week.Season] = struct{}{}
		seasons = append(seasons, gs.Week.Season)
	}
	slices.Sort(seasons)

	merged := replay.RecordGrades{
		Slips:         make(map[int64]string),
		Legs:          make(map[int64]string),
		SlipSummaries: make(map[int64]replay.SlipReviewSummary),
		LegSummaries:  make(map[int64]replay.LegReviewSummary),
	}
	for _, season := range seasons {
		if !replayMissing {
			grades, ok := s.cache.GetCached(groupID, season)
			if !ok {
				return replay.RecordGrades{}, true
			}
			mergeGrades(&merged, grades)
			continue
		}
		mergeGrades(&merged, s.loadGrades(ctx, groupID, season))
	}
	return merged, false
}

func mergeGrades(dst *replay.RecordGrades, src replay.RecordGrades) {
	if dst.Slips == nil {
		dst.Slips = make(map[int64]string)
	}
	if dst.Legs == nil {
		dst.Legs = make(map[int64]string)
	}
	if dst.SlipSummaries == nil {
		dst.SlipSummaries = make(map[int64]replay.SlipReviewSummary)
	}
	if dst.LegSummaries == nil {
		dst.LegSummaries = make(map[int64]replay.LegReviewSummary)
	}
	maps.Copy(dst.Slips, src.Slips)
	maps.Copy(dst.Legs, src.Legs)
	maps.Copy(dst.SlipSummaries, src.SlipSummaries)
	maps.Copy(dst.LegSummaries, src.LegSummaries)
}

func (s *Service) loadGrades(ctx context.Context, groupID int64, season int) replay.RecordGrades {
	if s.cache == nil || groupID <= 0 || season <= 0 {
		return replay.RecordGrades{}
	}
	grades, err := s.cache.GetOrCompute(ctx, s.store, groupID, season)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int64("group_id", groupID).
			Int("season", season).
			Msg("record book: replay grades")
		return replay.RecordGrades{}
	}
	return grades
}

// BuildFromGradedSlips builds a season Book containing only slip-level totals
// and streaks from graded slips.
func BuildFromGradedSlips(season int, slips []db.GradedSlip) Book {
	return Build(season, toRecordSlips(slips), nil, nil, nil)
}

func toRecordSlips(slips []db.GradedSlip) []Slip {
	recSlips := make([]Slip, 0, len(slips))
	for _, gs := range slips {
		recSlips = append(recSlips, Slip{
			ID:         gs.Slip.ID,
			Season:     gs.Week.Season,
			SeasonType: gs.Week.SeasonType,
			WeekNum:    gs.Week.WeekNum,
			CreatedAt:  gs.Slip.CreatedAt,
			Status:     string(gs.Slip.Status),
			Result:     gs.Slip.Result,
		})
	}
	return recSlips
}

func toRecordSlipsAndLegs(
	slips []db.GradedSlip,
	legs []db.Leg,
	legGrades map[int64]string,
	votes map[int64]int,
) ([]Slip, []Leg) {
	recSlips := toRecordSlips(slips)

	recLegs := make([]Leg, 0, len(legs))
	for _, leg := range legs {
		recLegs = append(recLegs, Leg{
			ID:       leg.ID,
			SlipID:   leg.SlipID,
			UserID:   leg.UserID,
			Odds:     leg.Odds,
			Result:   leg.Result,
			Grade:    legGrades[leg.ID],
			NetVotes: votes[leg.ID],
		})
	}

	return recSlips, recLegs
}

func buildRecordBook(
	season int,
	recSlips []Slip,
	recLegs []Leg,
	users []db.User,
	wagers []db.Wager,
) Book {
	recMembers := make([]Member, 0, len(users))
	for _, u := range users {
		recMembers = append(recMembers, Member{
			ID:          u.ID,
			Name:        u.Name,
			AvatarColor: string(u.AvatarColor),
		})
	}

	recWagers := make([]Wager, 0, len(wagers))
	for _, wager := range wagers {
		recWagers = append(recWagers, Wager{
			SlipID:           wager.SlipID,
			UserID:           wager.UserID,
			Stake:            wager.Stake,
			Odds:             wager.Odds,
			BoostPct:         wager.BoostPct,
			ProtectionFeePct: wager.ProtectionFeePct,
		})
	}

	return Build(season, recSlips, recLegs, recMembers, recWagers)
}

func buildSeasonEntries(
	slips []db.GradedSlip,
	dbLegs []db.Leg,
	recLegs []Leg,
	grades replay.RecordGrades,
	votes map[int64]int,
) ([]SlipEntry, map[int64][]MemberBet) {
	dbLegsBySlip := make(map[int64][]db.Leg, len(slips))
	for _, leg := range dbLegs {
		dbLegsBySlip[leg.SlipID] = append(dbLegsBySlip[leg.SlipID], leg)
	}
	recLegsBySlip := make(map[int64][]Leg, len(slips))
	for _, leg := range recLegs {
		recLegsBySlip[leg.SlipID] = append(recLegsBySlip[leg.SlipID], leg)
	}

	entries := make([]SlipEntry, 0, len(slips))
	memberBets := make(map[int64][]MemberBet)

	// GradedSlipsForGroupSeason returns oldest first; iterate in reverse for newest first.
	for _, gs := range slices.Backward(slips) {
		slipGrade := grades.Slips[gs.Slip.ID]
		parlayScore := grades.SlipSummaries[gs.Slip.ID].ParlayScore
		outcome := analyzer.ClassifyProcessResult(slipGrade, gs.Slip.Result)
		entries = append(entries, SlipEntry{
			Slip:           gs.Slip,
			Week:           gs.Week,
			ParlayGrade:    slipGrade,
			ParlayScore:    parlayScore,
			UnitsPL:        slipUnitsPL(gs.Slip.Result, recLegsBySlip[gs.Slip.ID]),
			ProcessOutcome: outcome,
		})

		killerID := soleKillerLegID(gs.Slip.Result, recLegsBySlip[gs.Slip.ID])
		for _, leg := range dbLegsBySlip[gs.Slip.ID] {
			memberBets[leg.UserID] = append(memberBets[leg.UserID], MemberBet{
				Week:               gs.Week,
				Slip:               gs.Slip,
				SlipGrade:          slipGrade,
				SlipProcessOutcome: outcome,
				Leg:                leg,
				LegGrade:           grades.Legs[leg.ID],
				Hit:                legHitChance(leg, grades),
				SoleKiller:         killerID != 0 && leg.ID == killerID,
				NetVotes:           votes[leg.ID],
			})
		}
	}

	return entries, memberBets
}

func indexUsers(users []db.User) map[int64]db.User {
	byID := make(map[int64]db.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	return byID
}
