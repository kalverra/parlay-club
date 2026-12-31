package record

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Limits and minimums for the Record Book member profile and tallies.
const (
	profileBestBetsLimit    = 3
	profileWorstBetsLimit   = 3
	profileWorstBeatsLimit  = 3
	profileClosestLimit     = 3
	profileTallyLimit       = 3
	profileLuckLimit        = 2
	profileTallyMinLegs     = 3
	profileWorstBeatPeakPct = 50
	pickEmBestWorstLimit    = 2
)

// ProfileGame is the slim game data BuildProfile needs: teams, kickoff, and
// final score. It never carries a box score.
type ProfileGame struct {
	HomeTeam  string
	AwayTeam  string
	HomeLogo  string
	AwayLogo  string
	HomeColor string
	AwayColor string
	Kickoff   time.Time
	Status    db.GameStatus
	HomeScore *int
	AwayScore *int
}

// ProfileLeg is one leg fed to BuildProfile along with its slip, week, odds,
// result, and slim game.
type ProfileLeg struct {
	LegID         int64
	UserID        int64
	SlipID        int64
	SlipName      string
	SlipCreatedAt time.Time
	Week          db.Week
	GameID        string
	MarketType    string
	Selection     string
	Team          string
	PlayerID      string
	PlayerName    string
	Side          string
	Line          *float64
	Odds          int
	Hit           analyzer.HitChance
	Result        parlay.Result
	Game          *ProfileGame
	// Closeness is the gap between the final number and the line divided by
	// the market's typical spread. Nil when unavailable or skipped.
	Closeness *float64
	// Final is the settled number and its gap against the line. Nil when the
	// leg has no usable final score or box score.
	Final *LegFinal
}

// ProfileSlipBeat is one lost slip's facts used to pick worst beats. LivePeakPct
// is nil when the slip has no usable whole-slip live history; when non-nil it
// is the highest live Hit chance percent from the Sweat Autopsy rules.
type ProfileSlipBeat struct {
	SlipID        int64
	SlipName      string
	SlipCreatedAt time.Time
	Week          db.Week
	LegCount      int
	LostLegCount  int
	LivePeakPct   *int
	DecidingLegID int64
	// DecidingUserID owns the deciding leg; zero when no single leg decided it.
	DecidingUserID int64
	DecidingLeg    string
	// Deciding is the deciding leg itself, so a card can show the bet, its
	// odds, and its final numbers. Zero when no single leg decided it.
	Deciding ProfileLeg
	Odds     int
	Hit      analyzer.HitChance
}

// WorstBeat is one lost slip or Versus ticket that got away.
type WorstBeat struct {
	SlipID        int64
	SlipName      string
	SlipCreatedAt time.Time
	Week          db.Week
	PeakPct       *int
	LegCount      int
	LostLegCount  int
	DecidingLegID int64
	// DecidingUserID owns the deciding leg; zero when no single leg decided it.
	DecidingUserID int64
	DecidingLeg    string
	// Deciding is the deciding leg itself, so a card can show the bet, its
	// odds, and its final numbers. Zero when no single leg decided it.
	Deciding ProfileLeg
	Odds     int
	Hit      analyzer.HitChance
}

// TeamTally summarizes one team across a member's decided legs. Backed and
// Against track both sides of the backing table, while Legs/Wins/Losses/UnitsPL
// cover the any-side good-luck and bad-luck view.
type TeamTally struct {
	Team           string
	Backed         int
	BackedWins     int
	BackedLosses   int
	BackedUnitsPL  float64
	Against        int
	AgainstWins    int
	AgainstLosses  int
	AgainstUnitsPL float64
	Legs           int
	Wins           int
	Losses         int
	UnitsPL        float64
}

// PlayerTally summarizes one player across a member's decided legs.
type PlayerTally struct {
	PlayerID       string
	PlayerName     string
	Backed         int
	BackedWins     int
	BackedLosses   int
	BackedUnitsPL  float64
	Against        int
	AgainstWins    int
	AgainstLosses  int
	AgainstUnitsPL float64
	Legs           int
	Wins           int
	Losses         int
	UnitsPL        float64
}

// Profile holds the pure member highlights and tallies for one period.
type Profile struct {
	BestBets         []ProfileLeg
	WorstBets        []ProfileLeg
	WorstBeats       []WorstBeat
	ClosestCalls     []ProfileLeg
	RideOrDieTeams   []TeamTally
	RideOrDiePlayers []PlayerTally
	CantStandTeams   []TeamTally
	CantStandPlayers []PlayerTally
	GoodLuckTeams    []TeamTally
	BadLuckTeams     []TeamTally
	GoodLuckPlayers  []PlayerTally
	BadLuckPlayers   []PlayerTally
	TeamTallies      []TeamTally
	PlayerTallies    []PlayerTally
	Patterns         []ProfilePattern
	Standouts        []ProfileStandout
}

// HasContent reports whether the profile has any highlight, tally, pattern, or
// standout to show.
func (p Profile) HasContent() bool {
	return len(p.BestBets) > 0 ||
		len(p.WorstBets) > 0 ||
		len(p.WorstBeats) > 0 ||
		len(p.ClosestCalls) > 0 ||
		len(p.RideOrDieTeams) > 0 ||
		len(p.RideOrDiePlayers) > 0 ||
		len(p.CantStandTeams) > 0 ||
		len(p.CantStandPlayers) > 0 ||
		len(p.GoodLuckTeams) > 0 ||
		len(p.BadLuckTeams) > 0 ||
		len(p.GoodLuckPlayers) > 0 ||
		len(p.BadLuckPlayers) > 0 ||
		len(p.Patterns) > 0 ||
		len(p.Standouts) > 0
}

// ProfileInput is the pure input BuildProfile aggregates.
type ProfileInput struct {
	Legs  []ProfileLeg
	Beats []ProfileSlipBeat
}

// BuildProfile computes a member's highlights and tallies from decided legs.
// It is pure: no database, clock, or HTTP access. Only WON and LOST legs count,
// and every list uses newest first, then leg ID, as its tie order.
func BuildProfile(input ProfileInput) Profile {
	legs := decidedProfileLegs(input.Legs)
	sortProfileLegsNewestFirst(legs)

	set := buildTallySet(legs)
	patterns := buildProfilePatterns(legs)
	return Profile{
		BestBets:         bestBets(legs),
		WorstBets:        worstBets(legs),
		WorstBeats:       buildWorstBeats(input.Beats),
		ClosestCalls:     closestCalls(legs),
		RideOrDieTeams:   backedTeamHighlights(set.teams),
		RideOrDiePlayers: backedPlayerHighlights(set.players),
		CantStandTeams:   againstTeamHighlights(set.teams),
		CantStandPlayers: againstPlayerHighlights(set.players),
		GoodLuckTeams:    luckTeamHighlights(set.teams, true),
		BadLuckTeams:     luckTeamHighlights(set.teams, false),
		GoodLuckPlayers:  luckPlayerHighlights(set.players, true),
		BadLuckPlayers:   luckPlayerHighlights(set.players, false),
		TeamTallies:      allTeamTallies(set.teams),
		PlayerTallies:    allPlayerTallies(set.players),
		Patterns:         patterns,
		Standouts:        buildProfileStandouts(patterns),
	}
}

// PickEmTeamPick is one decided Pick-Em pick fed to the shared team tallies.
type PickEmTeamPick struct {
	PickID     int64
	UserID     int64
	Week       db.Week
	Game       *ProfileGame
	PickedTeam string
	Result     parlay.Result
}

// PickEmTeamHighlights holds a group's or member's Pick-Em team tallies. Only
// teams picked most, teams picked against most, and best and worst teams show;
// the other profile highlights do not appear in Pick-Em.
type PickEmTeamHighlights struct {
	PickedMost        []TeamTally
	PickedAgainstMost []TeamTally
	BestTeams         []TeamTally
	WorstTeams        []TeamTally
	Teams             []TeamTally
}

// HasContent reports whether any Pick-Em team highlight exists.
func (h PickEmTeamHighlights) HasContent() bool {
	return len(h.PickedMost) > 0 ||
		len(h.PickedAgainstMost) > 0 ||
		len(h.BestTeams) > 0 ||
		len(h.WorstTeams) > 0
}

// BuildPickEmTeamHighlights computes Pick-Em team highlights with the same team
// tally code the Co-Op and Versus profiles use.
func BuildPickEmTeamHighlights(picks []PickEmTeamPick) PickEmTeamHighlights {
	legs := make([]ProfileLeg, 0, len(picks))
	for _, pick := range picks {
		if pick.Result != parlay.Won && pick.Result != parlay.Lost {
			continue
		}
		team := strings.TrimSpace(pick.PickedTeam)
		if team == "" {
			continue
		}
		legs = append(legs, ProfileLeg{
			LegID:      pick.PickID,
			UserID:     pick.UserID,
			Week:       pick.Week,
			MarketType: market.ML,
			Team:       team,
			Side:       "TEAM",
			Result:     pick.Result,
			Game:       pick.Game,
		})
	}
	sortProfileLegsNewestFirst(legs)
	set := buildTallySet(legs)
	return PickEmTeamHighlights{
		PickedMost:        backedTeamHighlights(set.teams),
		PickedAgainstMost: againstTeamHighlights(set.teams),
		BestTeams:         pickEmBestWorstTeams(set.teams, false),
		WorstTeams:        pickEmBestWorstTeams(set.teams, true),
		Teams:             allTeamTallies(set.teams),
	}
}

type tallyOrder struct {
	Season     int
	SeasonType int
	WeekNum    int
	CreatedAt  time.Time
	SlipID     int64
	LegID      int64
}

func orderOfLeg(leg ProfileLeg) tallyOrder {
	return tallyOrder{
		Season:     leg.Week.Season,
		SeasonType: leg.Week.SeasonType,
		WeekNum:    leg.Week.WeekNum,
		CreatedAt:  leg.SlipCreatedAt,
		SlipID:     leg.SlipID,
		LegID:      leg.LegID,
	}
}

func orderOfBeat(beat ProfileSlipBeat) tallyOrder {
	return tallyOrder{
		Season:     beat.Week.Season,
		SeasonType: beat.Week.SeasonType,
		WeekNum:    beat.Week.WeekNum,
		CreatedAt:  beat.SlipCreatedAt,
		SlipID:     beat.SlipID,
		LegID:      beat.DecidingLegID,
	}
}

// compareOrderNewest returns a negative value when a is newer than b, breaking
// ties by lower leg ID first.
func compareOrderNewest(a, b tallyOrder) int {
	if c := cmp.Compare(b.Season, a.Season); c != 0 {
		return c
	}
	if c := cmp.Compare(b.SeasonType, a.SeasonType); c != 0 {
		return c
	}
	if c := cmp.Compare(b.WeekNum, a.WeekNum); c != 0 {
		return c
	}
	if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
		return c
	}
	if c := cmp.Compare(b.SlipID, a.SlipID); c != 0 {
		return c
	}
	return cmp.Compare(a.LegID, b.LegID)
}

func decidedProfileLegs(in []ProfileLeg) []ProfileLeg {
	out := make([]ProfileLeg, 0, len(in))
	for _, leg := range in {
		if leg.Result == parlay.Won || leg.Result == parlay.Lost {
			out = append(out, leg)
		}
	}
	return out
}

func sortProfileLegsNewestFirst(legs []ProfileLeg) {
	slices.SortStableFunc(legs, func(a, b ProfileLeg) int {
		return compareOrderNewest(orderOfLeg(a), orderOfLeg(b))
	})
}

func bestBets(legs []ProfileLeg) []ProfileLeg {
	candidates := make([]ProfileLeg, 0, len(legs))
	for _, leg := range legs {
		if leg.Result == parlay.Won {
			candidates = append(candidates, leg)
		}
	}
	slices.SortStableFunc(candidates, func(a, b ProfileLeg) int {
		if c := cmp.Compare(
			parlay.AmericanToDecimal(b.Odds),
			parlay.AmericanToDecimal(a.Odds),
		); c != 0 {
			return c
		}
		return compareOrderNewest(orderOfLeg(a), orderOfLeg(b))
	})
	return candidates[:min(len(candidates), profileBestBetsLimit)]
}

func worstBets(legs []ProfileLeg) []ProfileLeg {
	candidates := make([]ProfileLeg, 0, len(legs))
	for _, leg := range legs {
		if leg.Result == parlay.Lost && leg.Odds < 0 {
			candidates = append(candidates, leg)
		}
	}
	slices.SortStableFunc(candidates, func(a, b ProfileLeg) int {
		if c := cmp.Compare(a.Odds, b.Odds); c != 0 {
			return c
		}
		return compareOrderNewest(orderOfLeg(a), orderOfLeg(b))
	})
	return candidates[:min(len(candidates), profileWorstBetsLimit)]
}

func closestCalls(legs []ProfileLeg) []ProfileLeg {
	candidates := make([]ProfileLeg, 0, len(legs))
	for _, leg := range legs {
		if leg.Closeness == nil {
			continue
		}
		candidates = append(candidates, leg)
	}
	slices.SortStableFunc(candidates, func(a, b ProfileLeg) int {
		if c := cmp.Compare(*a.Closeness, *b.Closeness); c != 0 {
			return c
		}
		return compareOrderNewest(orderOfLeg(a), orderOfLeg(b))
	})
	return candidates[:min(len(candidates), profileClosestLimit)]
}

// BestClosestCall returns the single closest leg across all member profiles,
// ordered by smallest score, then newest first, leg ID, and user ID.
func BestClosestCall(profiles map[int64]Profile) (ProfileLeg, bool) {
	var best ProfileLeg
	found := false
	for _, profile := range profiles {
		for _, leg := range profile.ClosestCalls {
			if leg.Closeness == nil {
				continue
			}
			if !found || compareClosestLegs(leg, best) < 0 {
				best = leg
				found = true
			}
		}
	}
	return best, found
}

func compareClosestLegs(a, b ProfileLeg) int {
	if c := cmp.Compare(*a.Closeness, *b.Closeness); c != 0 {
		return c
	}
	if c := compareOrderNewest(orderOfLeg(a), orderOfLeg(b)); c != 0 {
		return c
	}
	return cmp.Compare(a.UserID, b.UserID)
}

// BestBestBet returns the single longest-odds winning leg across all member
// profiles, ordered by longest odds, then newest first, leg ID, and user ID.
func BestBestBet(profiles map[int64]Profile) (ProfileLeg, bool) {
	var (
		best       ProfileLeg
		bestUserID int64
		found      bool
	)
	for userID, profile := range profiles {
		for _, leg := range profile.BestBets {
			if !found || compareBestBetLegs(leg, userID, best, bestUserID) < 0 {
				best = leg
				bestUserID = userID
				found = true
			}
		}
	}
	return best, found
}

func compareBestBetLegs(a ProfileLeg, aUserID int64, b ProfileLeg, bUserID int64) int {
	if c := cmp.Compare(
		parlay.AmericanToDecimal(b.Odds),
		parlay.AmericanToDecimal(a.Odds),
	); c != 0 {
		return c
	}
	if c := compareOrderNewest(orderOfLeg(a), orderOfLeg(b)); c != 0 {
		return c
	}
	if c := cmp.Compare(aUserID, bUserID); c != 0 {
		return c
	}
	return cmp.Compare(a.LegID, b.LegID)
}

// WorstWorstBeat returns the single worst beat across all member profiles and
// the user whose profile supplied it. Peaked beats of 50%+ come first by highest
// peak, then one-leg misses by most legs; ties go newest first, then leg ID and
// user ID.
func WorstWorstBeat(profiles map[int64]Profile) (WorstBeat, int64, bool) {
	var (
		best       WorstBeat
		bestUserID int64
		found      bool
	)
	for userID, profile := range profiles {
		for _, beat := range profile.WorstBeats {
			if beat.SlipID <= 0 {
				continue
			}
			if !found || compareWorstBeats(beat, userID, best, bestUserID) < 0 {
				best = beat
				bestUserID = userID
				found = true
			}
		}
	}
	return best, bestUserID, found
}

func compareWorstBeats(a WorstBeat, aUserID int64, b WorstBeat, bUserID int64) int {
	aPeaked := a.PeakPct != nil
	bPeaked := b.PeakPct != nil
	if aPeaked != bPeaked {
		if aPeaked {
			return -1
		}
		return 1
	}
	if aPeaked {
		if c := cmp.Compare(*b.PeakPct, *a.PeakPct); c != 0 {
			return c
		}
	} else if c := cmp.Compare(b.LegCount, a.LegCount); c != 0 {
		return c
	}
	if c := compareOrderNewest(orderOfWorstBeat(a), orderOfWorstBeat(b)); c != 0 {
		return c
	}
	if c := cmp.Compare(aUserID, bUserID); c != 0 {
		return c
	}
	return cmp.Compare(a.SlipID, b.SlipID)
}

func orderOfWorstBeat(beat WorstBeat) tallyOrder {
	return tallyOrder{
		Season:     beat.Week.Season,
		SeasonType: beat.Week.SeasonType,
		WeekNum:    beat.Week.WeekNum,
		CreatedAt:  beat.SlipCreatedAt,
		SlipID:     beat.SlipID,
		LegID:      beat.DecidingLegID,
	}
}

func buildWorstBeats(candidates []ProfileSlipBeat) []WorstBeat {
	var peaked, oneLeg []ProfileSlipBeat
	for _, candidate := range candidates {
		if candidate.SlipID <= 0 {
			continue
		}
		if candidate.LivePeakPct != nil {
			if *candidate.LivePeakPct >= profileWorstBeatPeakPct {
				peaked = append(peaked, candidate)
			}
			// Usable live history below the bar does not fall back to the
			// one-leg rule.
			continue
		}
		if candidate.LostLegCount == 1 {
			oneLeg = append(oneLeg, candidate)
		}
	}

	slices.SortStableFunc(peaked, func(a, b ProfileSlipBeat) int {
		if c := cmp.Compare(*b.LivePeakPct, *a.LivePeakPct); c != 0 {
			return c
		}
		return compareOrderNewest(orderOfBeat(a), orderOfBeat(b))
	})
	slices.SortStableFunc(oneLeg, func(a, b ProfileSlipBeat) int {
		if c := cmp.Compare(b.LegCount, a.LegCount); c != 0 {
			return c
		}
		return compareOrderNewest(orderOfBeat(a), orderOfBeat(b))
	})

	ordered := make([]ProfileSlipBeat, 0, len(peaked)+len(oneLeg))
	ordered = append(ordered, peaked...)
	ordered = append(ordered, oneLeg...)
	if len(ordered) > profileWorstBeatsLimit {
		ordered = ordered[:profileWorstBeatsLimit]
	}
	out := make([]WorstBeat, 0, len(ordered))
	for _, candidate := range ordered {
		var peak *int
		if candidate.LivePeakPct != nil {
			value := *candidate.LivePeakPct
			peak = &value
		}
		out = append(out, WorstBeat{
			SlipID:         candidate.SlipID,
			SlipName:       candidate.SlipName,
			SlipCreatedAt:  candidate.SlipCreatedAt,
			Week:           candidate.Week,
			PeakPct:        peak,
			LegCount:       candidate.LegCount,
			LostLegCount:   candidate.LostLegCount,
			DecidingLegID:  candidate.DecidingLegID,
			DecidingUserID: candidate.DecidingUserID,
			DecidingLeg:    candidate.DecidingLeg,
			Deciding:       candidate.Deciding,
			Odds:           candidate.Odds,
			Hit:            candidate.Hit,
		})
	}
	return out
}

type teamAccum struct {
	tally         TeamTally
	backedNewest  tallyOrder
	hasBacked     bool
	againstNewest tallyOrder
	hasAgainst    bool
	luckNewest    tallyOrder
	hasLuck       bool
}

type playerAccum struct {
	key           string
	tally         PlayerTally
	backedNewest  tallyOrder
	hasBacked     bool
	againstNewest tallyOrder
	hasAgainst    bool
	luckNewest    tallyOrder
	hasLuck       bool
}

type tallySet struct {
	teams    map[string]*teamAccum
	players  map[string]*playerAccum
	nameToID map[string]string
}

func buildTallySet(legs []ProfileLeg) *tallySet {
	set := &tallySet{
		teams:    make(map[string]*teamAccum),
		players:  make(map[string]*playerAccum),
		nameToID: buildPlayerIDByName(legs),
	}
	for _, leg := range legs {
		set.addLeg(leg)
	}
	return set
}

func buildPlayerIDByName(legs []ProfileLeg) map[string]string {
	out := make(map[string]string)
	for _, leg := range legs {
		id := strings.TrimSpace(leg.PlayerID)
		if id == "" {
			continue
		}
		name, _ := db.StripPlayerTag(strings.TrimSpace(leg.PlayerName))
		norm := db.NormalizePlayerName(strings.TrimSpace(name))
		if norm == "" {
			continue
		}
		if _, ok := out[norm]; !ok {
			out[norm] = id
		}
	}
	return out
}

func (s *tallySet) ensureTeam(team string) *teamAccum {
	acc, ok := s.teams[team]
	if !ok {
		acc = &teamAccum{tally: TeamTally{Team: team}}
		s.teams[team] = acc
	}
	return acc
}

func (s *tallySet) ensurePlayer(key, id, name string) *playerAccum {
	acc, ok := s.players[key]
	if !ok {
		acc = &playerAccum{
			key:   key,
			tally: PlayerTally{PlayerID: id, PlayerName: name},
		}
		s.players[key] = acc
		return acc
	}
	if acc.tally.PlayerID == "" && id != "" {
		acc.tally.PlayerID = id
	}
	if acc.tally.PlayerName == "" && name != "" {
		acc.tally.PlayerName = name
	}
	return acc
}

func (s *tallySet) addLeg(leg ProfileLeg) {
	order := orderOfLeg(leg)
	won := leg.Result == parlay.Won
	units := legUnits(leg)

	teamBacked, teamAgainst, teamLuck := teamSides(leg)
	if teamBacked != "" {
		acc := s.ensureTeam(teamBacked)
		if !acc.hasBacked {
			acc.hasBacked = true
			acc.backedNewest = order
		}
		acc.tally.Backed++
		acc.tally.BackedUnitsPL += units
		if won {
			acc.tally.BackedWins++
		} else {
			acc.tally.BackedLosses++
		}
	}
	if teamAgainst != "" {
		acc := s.ensureTeam(teamAgainst)
		if !acc.hasAgainst {
			acc.hasAgainst = true
			acc.againstNewest = order
		}
		acc.tally.Against++
		acc.tally.AgainstUnitsPL += units
		if won {
			acc.tally.AgainstWins++
		} else {
			acc.tally.AgainstLosses++
		}
	}
	if teamLuck != "" {
		acc := s.ensureTeam(teamLuck)
		if !acc.hasLuck {
			acc.hasLuck = true
			acc.luckNewest = order
		}
		acc.tally.Legs++
		acc.tally.UnitsPL += units
		if won {
			acc.tally.Wins++
		} else {
			acc.tally.Losses++
		}
	}

	key, playerID, playerName, playerSide := s.playerInfo(leg)
	if key != "" && playerSide != "" {
		acc := s.ensurePlayer(key, playerID, playerName)
		if playerSide == "backed" {
			if !acc.hasBacked {
				acc.hasBacked = true
				acc.backedNewest = order
			}
			acc.tally.Backed++
			acc.tally.BackedUnitsPL += units
			if won {
				acc.tally.BackedWins++
			} else {
				acc.tally.BackedLosses++
			}
		} else {
			if !acc.hasAgainst {
				acc.hasAgainst = true
				acc.againstNewest = order
			}
			acc.tally.Against++
			acc.tally.AgainstUnitsPL += units
			if won {
				acc.tally.AgainstWins++
			} else {
				acc.tally.AgainstLosses++
			}
		}
		if !acc.hasLuck {
			acc.hasLuck = true
			acc.luckNewest = order
		}
		acc.tally.Legs++
		acc.tally.UnitsPL += units
		if won {
			acc.tally.Wins++
		} else {
			acc.tally.Losses++
		}
	}
}

func legUnits(leg ProfileLeg) float64 {
	decimal := parlay.AmericanToDecimal(leg.Odds)
	if decimal <= 1 {
		return 0
	}
	return parlay.Units(leg.Result, decimal)
}

func normalizeTeam(team string) string {
	return strings.ToUpper(strings.TrimSpace(team))
}

// teamSides maps a leg to the team it backs, the team it bets against, and the
// team attributed for any-side good/bad luck. Spreads and moneylines count for
// the leg's own team only in good/bad luck.
func teamSides(leg ProfileLeg) (backed, against, luck string) {
	team := normalizeTeam(leg.Team)
	if team == "" {
		return "", "", ""
	}
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	switch marketType {
	case market.Spread, market.ML:
		backed = team
		luck = team
		if opponent, ok := opponentTeam(team, leg.Game); ok {
			against = opponent
		}
	case market.TeamTotal:
		side := strings.ToUpper(strings.TrimSpace(leg.Side))
		switch side {
		case "OVER":
			backed = team
		case "UNDER":
			against = team
		}
		luck = team
	case market.Total:
		return "", "", ""
	default:
		return "", "", ""
	}
	return backed, against, luck
}

func opponentTeam(team string, game *ProfileGame) (string, bool) {
	if game == nil {
		return "", false
	}
	home := normalizeTeam(game.HomeTeam)
	away := normalizeTeam(game.AwayTeam)
	switch team {
	case home:
		if away == "" {
			return "", false
		}
		return away, true
	case away:
		if home == "" {
			return "", false
		}
		return home, true
	default:
		return "", false
	}
}

func (s *tallySet) playerInfo(leg ProfileLeg) (key, id, name, side string) {
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if !market.IsPlayer(marketType) {
		return "", "", "", ""
	}
	rawName := strings.TrimSpace(leg.PlayerName)
	cleanName, _ := db.StripPlayerTag(rawName)
	cleanName = strings.TrimSpace(cleanName)
	norm := db.NormalizePlayerName(cleanName)
	id = strings.TrimSpace(leg.PlayerID)
	if id == "" && norm != "" {
		id = s.nameToID[norm]
	}
	switch {
	case id != "":
		key = "id:" + id
	case norm != "":
		key = "name:" + norm
	default:
		return "", "", "", ""
	}
	name = cleanName
	if name == "" {
		name = id
	}

	rawSide := strings.ToUpper(strings.TrimSpace(leg.Side))
	if marketType == market.AnytimeTD && rawSide == "" {
		rawSide = "YES"
	}
	switch rawSide {
	case "OVER", "YES":
		side = "backed"
	case "UNDER", "NO":
		side = "against"
	default:
		return key, id, name, ""
	}
	return key, id, name, side
}

func backedTeamHighlights(teams map[string]*teamAccum) []TeamTally {
	candidates := make([]*teamAccum, 0, len(teams))
	for _, acc := range teams {
		if acc.tally.Backed >= profileTallyMinLegs {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *teamAccum) int {
		if c := cmp.Compare(b.tally.Backed, a.tally.Backed); c != 0 {
			return c
		}
		if c := compareOrderNewest(a.backedNewest, b.backedNewest); c != 0 {
			return c
		}
		return strings.Compare(a.tally.Team, b.tally.Team)
	})
	return teamTallies(candidates, profileTallyLimit)
}

func againstTeamHighlights(teams map[string]*teamAccum) []TeamTally {
	candidates := make([]*teamAccum, 0, len(teams))
	for _, acc := range teams {
		if acc.tally.Against >= profileTallyMinLegs {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *teamAccum) int {
		if c := cmp.Compare(b.tally.Against, a.tally.Against); c != 0 {
			return c
		}
		if c := compareOrderNewest(a.againstNewest, b.againstNewest); c != 0 {
			return c
		}
		return strings.Compare(a.tally.Team, b.tally.Team)
	})
	return teamTallies(candidates, profileTallyLimit)
}

func luckTeamHighlights(teams map[string]*teamAccum, best bool) []TeamTally {
	candidates := make([]*teamAccum, 0, len(teams))
	for _, acc := range teams {
		pl := acc.tally.UnitsPL
		if acc.tally.Legs >= profileTallyMinLegs && ((best && pl > 0) || (!best && pl < 0)) {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *teamAccum) int {
		if c := cmp.Compare(b.tally.UnitsPL, a.tally.UnitsPL); c != 0 {
			if best {
				return c
			}
			return -c
		}
		if c := compareOrderNewest(a.luckNewest, b.luckNewest); c != 0 {
			return c
		}
		return strings.Compare(a.tally.Team, b.tally.Team)
	})
	return teamTallies(candidates, profileLuckLimit)
}

func backedPlayerHighlights(players map[string]*playerAccum) []PlayerTally {
	candidates := make([]*playerAccum, 0, len(players))
	for _, acc := range players {
		if acc.tally.Backed >= profileTallyMinLegs {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *playerAccum) int {
		if c := cmp.Compare(b.tally.Backed, a.tally.Backed); c != 0 {
			return c
		}
		if c := compareOrderNewest(a.backedNewest, b.backedNewest); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	return playerTallies(candidates, profileTallyLimit)
}

func againstPlayerHighlights(players map[string]*playerAccum) []PlayerTally {
	candidates := make([]*playerAccum, 0, len(players))
	for _, acc := range players {
		if acc.tally.Against >= profileTallyMinLegs {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *playerAccum) int {
		if c := cmp.Compare(b.tally.Against, a.tally.Against); c != 0 {
			return c
		}
		if c := compareOrderNewest(a.againstNewest, b.againstNewest); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	return playerTallies(candidates, profileTallyLimit)
}

func luckPlayerHighlights(players map[string]*playerAccum, best bool) []PlayerTally {
	candidates := make([]*playerAccum, 0, len(players))
	for _, acc := range players {
		pl := acc.tally.UnitsPL
		if acc.tally.Legs >= profileTallyMinLegs && ((best && pl > 0) || (!best && pl < 0)) {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *playerAccum) int {
		if c := cmp.Compare(b.tally.UnitsPL, a.tally.UnitsPL); c != 0 {
			if best {
				return c
			}
			return -c
		}
		if c := compareOrderNewest(a.luckNewest, b.luckNewest); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	return playerTallies(candidates, profileLuckLimit)
}

func pickEmBestWorstTeams(teams map[string]*teamAccum, worst bool) []TeamTally {
	candidates := make([]*teamAccum, 0, len(teams))
	for _, acc := range teams {
		wins, losses := acc.tally.BackedWins, acc.tally.BackedLosses
		if acc.tally.Backed >= profileTallyMinLegs && ((!worst && wins > losses) || (worst && losses > wins)) {
			candidates = append(candidates, acc)
		}
	}
	slices.SortStableFunc(candidates, func(a, b *teamAccum) int {
		// Compare win rates by cross-multiplication.
		left := a.tally.BackedWins * b.tally.Backed
		right := b.tally.BackedWins * a.tally.Backed
		if left != right {
			if worst {
				return cmp.Compare(left, right)
			}
			return cmp.Compare(right, left)
		}
		if c := compareOrderNewest(a.backedNewest, b.backedNewest); c != 0 {
			return c
		}
		return strings.Compare(a.tally.Team, b.tally.Team)
	})
	return teamTallies(candidates, pickEmBestWorstLimit)
}

func allTeamTallies(teams map[string]*teamAccum) []TeamTally {
	list := make([]*teamAccum, 0, len(teams))
	for _, acc := range teams {
		list = append(list, acc)
	}
	slices.SortFunc(list, func(a, b *teamAccum) int {
		return strings.Compare(a.tally.Team, b.tally.Team)
	})
	return teamTallies(list, len(list))
}

func allPlayerTallies(players map[string]*playerAccum) []PlayerTally {
	list := make([]*playerAccum, 0, len(players))
	for _, acc := range players {
		list = append(list, acc)
	}
	slices.SortFunc(list, func(a, b *playerAccum) int {
		return strings.Compare(a.key, b.key)
	})
	return playerTallies(list, len(list))
}

func teamTallies(list []*teamAccum, limit int) []TeamTally {
	if limit < 0 {
		limit = 0
	}
	limit = min(limit, len(list))
	out := make([]TeamTally, 0, limit)
	for _, acc := range list[:limit] {
		out = append(out, acc.tally)
	}
	return out
}

func playerTallies(list []*playerAccum, limit int) []PlayerTally {
	if limit < 0 {
		limit = 0
	}
	limit = min(limit, len(list))
	out := make([]PlayerTally, 0, limit)
	for _, acc := range list[:limit] {
		out = append(out, acc.tally)
	}
	return out
}
