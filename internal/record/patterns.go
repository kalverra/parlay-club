package record

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	standoutMinDecided = 8
	standoutMinGapPct  = 12.0
	standoutLimit      = 2

	// NoStandoutSentence is the member-page line when no pattern clears the
	// standout bar.
	NoStandoutSentence = "Nothing weird yet. Suspicious."

	// StandoutDirectionBeat marks a standout row that beat its implied odds.
	StandoutDirectionBeat = "beat"
	// StandoutDirectionTrail marks a standout row that trailed its implied odds.
	StandoutDirectionTrail = "trail"
)

// PatternKind names the family a profile pattern row belongs to.
type PatternKind string

// Pattern families shown in the member patterns section.
const (
	PatternKindBetType   PatternKind = "bet_type"
	PatternKindFavorite  PatternKind = "favorite"
	PatternKindOverUnder PatternKind = "over_under"
	PatternKindKickoff   PatternKind = "kickoff"
	PatternKindRecent    PatternKind = "last_10"
)

const (
	patternGroupBetTypeKey   = "bet_type"
	patternGroupFavoriteKey  = "favorite"
	patternGroupOverUnderKey = "over_under"
	patternGroupKickoffKey   = "kickoff"
	patternGroupRecentKey    = "last_10"

	patternKeySpreads    = "bet_type:spreads"
	patternKeyMoneylines = "bet_type:moneylines"
	patternKeyTotals     = "bet_type:totals"
	patternKeyPassing    = "bet_type:passing"
	patternKeyRushing    = "bet_type:rushing"
	patternKeyReceiving  = "bet_type:receiving"
	patternKeyTDs        = "bet_type:tds"
	patternKeyKicking    = "bet_type:kicking"
	patternKeyDefense    = "bet_type:defense"

	patternKeyFavorites = "favorite:favorites"
	patternKeyUnderdogs = "favorite:underdogs"
	patternKeyOvers     = "over_under:overs"
	patternKeyUnders    = "over_under:unders"
	patternKeyLast10    = "last_10:last_10"
)

type patternDef struct {
	key      string
	groupKey string
	group    string
	kind     PatternKind
	label    string
}

var orderedPatternDefs = []patternDef{
	{
		key: patternKeySpreads, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Spreads",
	},
	{
		key: patternKeyMoneylines, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Moneylines",
	},
	{
		key: patternKeyTotals, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Totals",
	},
	{
		key: patternKeyPassing, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Passing props",
	},
	{
		key: patternKeyRushing, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Rushing props",
	},
	{
		key: patternKeyReceiving, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Receiving props",
	},
	{
		key: patternKeyTDs, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "TD props",
	},
	{
		key: patternKeyKicking, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Kicking props",
	},
	{
		key: patternKeyDefense, groupKey: patternGroupBetTypeKey, group: "Bet type",
		kind: PatternKindBetType, label: "Defense props",
	},
	{
		key: patternKeyFavorites, groupKey: patternGroupFavoriteKey, group: "Favorite or underdog",
		kind: PatternKindFavorite, label: "Favorites",
	},
	{
		key: patternKeyUnderdogs, groupKey: patternGroupFavoriteKey, group: "Favorite or underdog",
		kind: PatternKindFavorite, label: "Underdogs",
	},
	{
		key: patternKeyOvers, groupKey: patternGroupOverUnderKey, group: "Over or under",
		kind: PatternKindOverUnder, label: "Overs",
	},
	{
		key: patternKeyUnders, groupKey: patternGroupOverUnderKey, group: "Over or under",
		kind: PatternKindOverUnder, label: "Unders",
	},
}

var fixedPatternDefsByKey = func() map[string]patternDef {
	out := make(map[string]patternDef, len(orderedPatternDefs))
	for _, def := range orderedPatternDefs {
		out[def.key] = def
	}
	return out
}()

// ProfilePattern is one row in the member's patterns section: record, hit %,
// and flat-unit P/L for one slice of decided legs.
type ProfilePattern struct {
	Key         string
	GroupKey    string
	Group       string
	Kind        PatternKind
	Label       string
	Decided     int
	Wins        int
	Losses      int
	UnitsPL     float64
	HitPct      *float64
	ImpliedLift *float64
}

// ProfileStandout is one of up to two standout pattern rows with its fixed
// sharp-friend sentence.
type ProfileStandout struct {
	Key       string
	GroupKey  string
	Group     string
	Label     string
	Direction string
	Lift      float64
	Gap       float64
	Wins      int
	Losses    int
	Sentence  string
}

type patternAccum struct {
	def            patternDef
	decided        int
	wins           int
	losses         int
	impliedCount   int
	unitsPL        float64
	impliedProbSum float64
}

func (a *patternAccum) add(leg ProfileLeg) {
	a.decided++
	if leg.Result == parlay.Won {
		a.wins++
	} else {
		a.losses++
	}
	a.unitsPL += legUnits(leg)
	if prob := parlay.ImpliedProb(leg.Odds); prob > 0 {
		a.impliedProbSum += prob
		a.impliedCount++
	}
}

func (a *patternAccum) profilePattern() ProfilePattern {
	row := ProfilePattern{
		Key:      a.def.key,
		GroupKey: a.def.groupKey,
		Group:    a.def.group,
		Kind:     a.def.kind,
		Label:    a.def.label,
		Decided:  a.decided,
		Wins:     a.wins,
		Losses:   a.losses,
		UnitsPL:  a.unitsPL,
	}
	if a.decided >= MinDecidedLegs {
		hitPct := winRatePct(a.wins, a.decided)
		row.HitPct = &hitPct
		if a.impliedCount > 0 {
			meanImpliedPct := a.impliedProbSum / float64(a.impliedCount) * 100
			lift := hitPct - meanImpliedPct
			row.ImpliedLift = &lift
		}
	}
	return row
}

func buildProfilePatterns(legs []ProfileLeg) []ProfilePattern {
	accs := make(map[string]*patternAccum)
	add := func(def patternDef, leg ProfileLeg) {
		acc, ok := accs[def.key]
		if !ok {
			acc = &patternAccum{def: def}
			accs[def.key] = acc
		}
		acc.add(leg)
	}

	recentDef := patternDef{
		key: patternKeyLast10, groupKey: patternGroupRecentKey, group: "Recent form",
		kind: PatternKindRecent, label: "Last 10 decided legs",
	}
	var recent patternAccum
	recent.def = recentDef
	for i, leg := range legs {
		if def, ok := betTypePatternDef(leg); ok {
			add(def, leg)
		}
		if def, ok := favoritePatternDef(leg); ok {
			add(def, leg)
		}
		if def, ok := overUnderPatternDef(leg); ok {
			add(def, leg)
		}
		if def, ok := kickoffPatternDef(leg); ok {
			add(def, leg)
		}
		if i < 10 {
			recent.add(leg)
		}
	}

	rows := make([]ProfilePattern, 0, len(orderedPatternDefs)+len(accs))
	for _, def := range orderedPatternDefs {
		acc, ok := accs[def.key]
		if !ok {
			continue
		}
		rows = append(rows, acc.profilePattern())
	}

	kickoffAccs := make([]*patternAccum, 0)
	for _, acc := range accs {
		if acc.def.kind != PatternKindKickoff {
			continue
		}
		kickoffAccs = append(kickoffAccs, acc)
	}
	slices.SortStableFunc(kickoffAccs, func(a, b *patternAccum) int {
		pa := strings.TrimPrefix(a.def.key, "kickoff:")
		pb := strings.TrimPrefix(b.def.key, "kickoff:")
		if c := cmp.Compare(kickoffWindowRank(pa), kickoffWindowRank(pb)); c != 0 {
			return c
		}
		return strings.Compare(pa, pb)
	})
	for _, acc := range kickoffAccs {
		rows = append(rows, acc.profilePattern())
	}

	if recent.decided > 0 {
		rows = append(rows, recent.profilePattern())
	}
	return rows
}

func betTypePatternDef(leg ProfileLeg) (patternDef, bool) {
	spec, ok := market.Lookup(leg.MarketType)
	if !ok {
		return patternDef{}, false
	}
	var key string
	switch spec.ID {
	case market.Spread:
		key = patternKeySpreads
	case market.ML:
		key = patternKeyMoneylines
	case market.Total, market.TeamTotal:
		key = patternKeyTotals
	default:
		if spec.Kind != market.KindPlayerProp {
			return patternDef{}, false
		}
		switch spec.Category {
		case market.CategoryPassing:
			key = patternKeyPassing
		case market.CategoryRushing:
			key = patternKeyRushing
		case market.CategoryReceiving:
			key = patternKeyReceiving
		case market.CategoryTDs:
			key = patternKeyTDs
		case market.CategoryKicking:
			key = patternKeyKicking
		case market.CategoryDefense:
			key = patternKeyDefense
		default:
			return patternDef{}, false
		}
	}
	def, ok := fixedPatternDefsByKey[key]
	return def, ok
}

func favoritePatternDef(leg ProfileLeg) (patternDef, bool) {
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	switch marketType {
	case market.Spread:
		if leg.Line == nil || *leg.Line == 0 {
			return patternDef{}, false
		}
		if *leg.Line < 0 {
			return fixedPatternDefsByKey[patternKeyFavorites], true
		}
		return fixedPatternDefsByKey[patternKeyUnderdogs], true
	case market.ML:
		if leg.Odds == 0 {
			return patternDef{}, false
		}
		if leg.Odds < 0 {
			return fixedPatternDefsByKey[patternKeyFavorites], true
		}
		return fixedPatternDefsByKey[patternKeyUnderdogs], true
	default:
		return patternDef{}, false
	}
}

func overUnderPatternDef(leg ProfileLeg) (patternDef, bool) {
	switch strings.ToUpper(strings.TrimSpace(leg.Side)) {
	case "OVER", "YES":
		return fixedPatternDefsByKey[patternKeyOvers], true
	case "UNDER", "NO":
		return fixedPatternDefsByKey[patternKeyUnders], true
	default:
		return patternDef{}, false
	}
}

func kickoffPatternDef(leg ProfileLeg) (patternDef, bool) {
	if leg.Game == nil || leg.Game.Kickoff.IsZero() {
		return patternDef{}, false
	}
	pacing := analyzer.PacingLabel(leg.Game.Kickoff)
	if pacing == "" {
		return patternDef{}, false
	}
	return patternDef{
		key:      "kickoff:" + pacing,
		groupKey: patternGroupKickoffKey,
		group:    "Kickoff window",
		kind:     PatternKindKickoff,
		label:    kickoffDisplayLabel(pacing),
	}, true
}

func kickoffDisplayLabel(pacing string) string {
	switch pacing {
	case "TNF":
		return "Thursday night"
	case "Sat":
		return "Saturday"
	case "Intl":
		return "Intl"
	case "Early":
		return "Early"
	case "Late":
		return "Late"
	case "SNF":
		return "Sunday night"
	case "MNF":
		return "Monday night"
	default:
		return weekdayDisplayName(pacing)
	}
}

func kickoffWindowRank(pacing string) int {
	switch pacing {
	case "TNF":
		return 0
	case "Sat":
		return 1
	case "Intl":
		return 2
	case "Early":
		return 3
	case "Late":
		return 4
	case "SNF":
		return 5
	case "MNF":
		return 6
	default:
		return 7
	}
}

func weekdayDisplayName(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "mon":
		return "Monday"
	case "tue":
		return "Tuesday"
	case "wed":
		return "Wednesday"
	case "thu":
		return "Thursday"
	case "fri":
		return "Friday"
	case "sat":
		return "Saturday"
	case "sun":
		return "Sunday"
	default:
		return strings.TrimSpace(label)
	}
}

func buildProfileStandouts(patterns []ProfilePattern) []ProfileStandout {
	type candidate struct {
		row   ProfilePattern
		lift  float64
		order int
	}
	candidates := make([]candidate, 0, standoutLimit)
	for i, row := range patterns {
		if row.Kind == PatternKindRecent || row.Decided < standoutMinDecided || row.ImpliedLift == nil {
			continue
		}
		lift := *row.ImpliedLift
		if math.Abs(lift) < standoutMinGapPct {
			continue
		}
		candidates = append(candidates, candidate{row: row, lift: lift, order: i})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		if c := cmp.Compare(math.Abs(b.lift), math.Abs(a.lift)); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	if len(candidates) > standoutLimit {
		candidates = candidates[:standoutLimit]
	}

	out := make([]ProfileStandout, 0, len(candidates))
	for _, c := range candidates {
		direction := StandoutDirectionBeat
		if c.lift < 0 {
			direction = StandoutDirectionTrail
		}
		record := fmt.Sprintf("%d-%d", c.row.Wins, c.row.Losses)
		out = append(out, ProfileStandout{
			Key:       c.row.Key,
			GroupKey:  c.row.GroupKey,
			Group:     c.row.Group,
			Label:     c.row.Label,
			Direction: direction,
			Lift:      c.lift,
			Gap:       math.Abs(c.lift),
			Wins:      c.row.Wins,
			Losses:    c.row.Losses,
			Sentence:  patternStandoutSentence(c.row, direction, record),
		})
	}
	return out
}

func patternStandoutSentence(row ProfilePattern, direction, record string) string {
	positive := direction == StandoutDirectionBeat
	switch row.Kind {
	case PatternKindBetType:
		if positive {
			return fmt.Sprintf("%s are treating you well: %s.", row.Label, record)
		}
		return fmt.Sprintf("%s are not your friend: %s.", row.Label, record)
	case PatternKindFavorite:
		switch row.Key {
		case patternKeyUnderdogs:
			if positive {
				return fmt.Sprintf("Underdogs are treating you well: %s.", record)
			}
			return fmt.Sprintf("Underdogs are not your friend: %s.", record)
		default:
			if positive {
				return fmt.Sprintf("Favorites are treating you well: %s.", record)
			}
			return fmt.Sprintf("Favorites are burning you: %s.", record)
		}
	case PatternKindOverUnder:
		if row.Key == patternKeyOvers {
			if positive {
				return fmt.Sprintf("Overs are treating you well: %s.", record)
			}
			return fmt.Sprintf("Overs are not your friend: %s.", record)
		}
		if positive {
			return fmt.Sprintf("Unders are treating you well: %s.", record)
		}
		return fmt.Sprintf("Unders are not your friend: %s.", record)
	case PatternKindKickoff:
		pacing := strings.TrimPrefix(row.Key, "kickoff:")
		return kickoffStandoutSentence(pacing, positive, record)
	default:
		return ""
	}
}

func kickoffStandoutSentence(pacing string, positive bool, record string) string {
	beat, trail := kickoffSentenceTemplates(pacing)
	if positive {
		return fmt.Sprintf(beat, record)
	}
	return fmt.Sprintf(trail, record)
}

func kickoffSentenceTemplates(pacing string) (beat, trail string) {
	switch pacing {
	case "TNF":
		return "You own Thursday nights: %s.", "Thursday nights are not your friend: %s."
	case "Sat":
		return "You own Saturdays: %s.", "Saturdays are not your friend: %s."
	case "Intl":
		return "You own the international window: %s.", "The international window is not your friend: %s."
	case "Early":
		return "You own the early slate: %s.", "The early slate is not your friend: %s."
	case "Late":
		return "You own the late slate: %s.", "The late slate is not your friend: %s."
	case "SNF":
		return "You own Sunday nights: %s.", "Sunday nights are not your friend: %s."
	case "MNF":
		return "You own Monday nights: %s.", "Monday nights are not your friend: %s."
	default:
		day := weekdayDisplayName(pacing)
		plural := day + "s"
		return "You own " + plural + ": %s.", plural + " are not your friend: %s."
	}
}
