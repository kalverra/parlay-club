// Package market is the single declarative catalog of canonical NFL markets,
// their display metadata, provider keys/aliases, live progress segment units,
// matchup defense splits, protection eligibility, and pure box-score stat
// extraction. It imports only the Go standard library and performs no I/O.
package market

import (
	"slices"
	"strings"
)

// Canonical market IDs matching stored SQLite and JSON values.
const (
	Spread         = "SPREAD"
	ML             = "ML"
	Total          = "TOTAL"
	TeamTotal      = "TEAM_TOTAL"
	Other          = "OTHER"
	PassYds        = "PASS_YDS"
	PassTDs        = "PASS_TDS"
	PassComp       = "PASS_COMP"
	PassAtt        = "PASS_ATT"
	PassInt        = "PASS_INT"
	PassRushYds    = "PASS_RUSH_YDS"
	RushYds        = "RUSH_YDS"
	RushAtt        = "RUSH_ATT"
	RushRecYds     = "RUSH_REC_YDS"
	LongestRush    = "LONGEST_RUSH"
	RushTDs        = "RUSH_TDS"
	RecYds         = "REC_YDS"
	Receptions     = "RECEPTIONS"
	Targets        = "TARGETS"
	LongestRec     = "LONGEST_REC"
	RecTDs         = "REC_TDS"
	AnytimeTD      = "ANYTIME_TD"
	KickerPts      = "KICKER_PTS"
	FGMade         = "FG_MADE"
	XPMade         = "XP_MADE"
	Sacks          = "SACKS"
	SoloTackles    = "SOLO_TACKLES"
	TacklesAssists = "TACKLES_ASSISTS"
)

// Kind classifies whether a market targets a game, a team, a player, or other.
type Kind string

// Supported market kinds.
const (
	KindGameLine   Kind = "game_line"
	KindTeamProp   Kind = "team_prop"
	KindPlayerProp Kind = "player_prop"
	KindOther      Kind = "other"
)

// Category groups a market for board category chips.
type Category string

// Supported board categories.
const (
	CategoryLines      Category = "lines"
	CategoryTeamTotals Category = "team_totals"
	CategoryPassing    Category = "passing"
	CategoryRushing    Category = "rushing"
	CategoryReceiving  Category = "receiving"
	CategoryTDs        Category = "tds"
	CategoryKicking    Category = "kicking"
	CategoryDefense    Category = "defense"
)

// EPASplit names the opposing defense EPA-allowed split used by the analyzer.
type EPASplit string

// Supported defense EPA-allowed splits.
const (
	EPASplitNone EPASplit = ""
	EPASplitPass EPASplit = "pass"
	EPASplitRush EPASplit = "rush"
)

// BoxStats is the pure numeric slice of a player's box score needed to grade
// any player prop market without importing internal/ingest/espn.
type BoxStats struct {
	PassingYards, PassingTDs, Completions, PassingAttempts, Interceptions int
	RushingYards, RushingAttempts, LongRushing, RushingTDs                int
	ReceivingYards, Receptions, Targets, LongReception, ReceivingTDs      int
	OtherTDs                                                              int
	TotalKickingPoints, FieldGoalsMade, ExtraPointsMade                   int
	Sacks                                                                 float64
	SoloTackles, TotalTackles                                             int
}

// Spec holds all shared metadata for one canonical market.
type Spec struct {
	ID                  string
	Kind                Kind
	Category            Category
	ShortLabel          string                 // e.g. "Pass Yds"; "" for game lines/OTHER
	SectionHeading      string                 // e.g. "Passing Yards O/U"
	DisplayRank         int                    // canonical order (0..62; OTHER -> 99)
	ProminenceScale     float64                // board popularity line scale (0 when implied-prob based)
	SegmentUnit         float64                // live progress bar unit (0 when non-segmented)
	HighLineThreshold   float64                // optional threshold (e.g. 250 for PASS_YDS/PASS_RUSH_YDS)
	HighLineSegmentUnit float64                // optional segment unit at/above HighLineThreshold (50)
	DefenseEPASplit     EPASplit               // "pass", "rush", or ""
	InferredPosition    string                 // "QB", "RB", "K", or ""
	ProtectionSide      string                 // "OVER", "YES", or "" (ineligible)
	OddsAPIKey          string                 // canonical Odds API key ("" when unsupported, e.g. TARGETS)
	OddsAPIFallback     bool                   // true only for the 10 per-event fallback markets
	ParlayRequestKeys   []string               // keys sent to Parlay API /props
	ParlayAliases       []string               // all canonical + book alias keys accepted on parse
	ExtractStat         func(BoxStats) float64 // non-nil for every KindPlayerProp
}

// catalog is the single authoritative list of all 27 canonical markets plus
// OTHER.
var catalog = []Spec{
	// Game lines
	{
		ID:          Spread,
		Kind:        KindGameLine,
		Category:    CategoryLines,
		DisplayRank: 0,
		OddsAPIKey:  "spreads",
	},
	{
		ID:          ML,
		Kind:        KindGameLine,
		Category:    CategoryLines,
		DisplayRank: 1,
		OddsAPIKey:  "h2h",
	},
	{
		ID:          Total,
		Kind:        KindGameLine,
		Category:    CategoryLines,
		DisplayRank: 2,
		OddsAPIKey:  "totals",
	},
	// Team prop
	{
		ID:                TeamTotal,
		Kind:              KindTeamProp,
		Category:          CategoryTeamTotals,
		DisplayRank:       3,
		OddsAPIKey:        "team_totals",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"team_totals"},
		ParlayAliases:     []string{"team_totals"},
	},
	// Passing props
	{
		ID:                  PassYds,
		Kind:                KindPlayerProp,
		Category:            CategoryPassing,
		ShortLabel:          "Pass Yds",
		SectionHeading:      "Passing Yards O/U",
		DisplayRank:         10,
		ProminenceScale:     300.0,
		SegmentUnit:         25,
		HighLineThreshold:   250,
		HighLineSegmentUnit: 50,
		DefenseEPASplit:     EPASplitPass,
		InferredPosition:    "QB",
		ProtectionSide:      "OVER",
		OddsAPIKey:          "player_pass_yds",
		OddsAPIFallback:     true,
		ParlayRequestKeys:   []string{"player_pass_yds"},
		ParlayAliases: []string{
			"player_pass_yds",
			"player_passing_yards",
			"player_pass_yards",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.PassingYards) },
	},
	{
		ID:                PassTDs,
		Kind:              KindPlayerProp,
		Category:          CategoryPassing,
		ShortLabel:        "Pass TDs",
		SectionHeading:    "Passing TDs O/U",
		DisplayRank:       11,
		ProminenceScale:   3.0,
		SegmentUnit:       1,
		DefenseEPASplit:   EPASplitPass,
		InferredPosition:  "QB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_pass_tds",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_pass_tds"},
		ParlayAliases: []string{
			"player_pass_tds",
			"player_passing_tds",
			"player_passing_touchdowns",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.PassingTDs) },
	},
	{
		ID:                PassAtt,
		Kind:              KindPlayerProp,
		Category:          CategoryPassing,
		ShortLabel:        "Pass Att",
		SectionHeading:    "Passing Attempts O/U",
		DisplayRank:       12,
		ProminenceScale:   40.0,
		SegmentUnit:       5,
		DefenseEPASplit:   EPASplitPass,
		InferredPosition:  "QB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_pass_attempts",
		ParlayRequestKeys: []string{"player_pass_attempts", "player_passing_attempts"},
		ParlayAliases: []string{
			"player_pass_attempts",
			"player_passing_attempts",
			"exchange_passing_attempts",
			"player_passing_attempts_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.PassingAttempts) },
	},
	{
		ID:                PassComp,
		Kind:              KindPlayerProp,
		Category:          CategoryPassing,
		ShortLabel:        "Pass Comp",
		SectionHeading:    "Pass Completions O/U",
		DisplayRank:       13,
		ProminenceScale:   28.0,
		SegmentUnit:       5,
		DefenseEPASplit:   EPASplitPass,
		InferredPosition:  "QB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_pass_completions",
		ParlayRequestKeys: []string{"player_pass_completions", "player_passing_completions"},
		ParlayAliases: []string{
			"player_pass_completions",
			"player_passing_completions",
			"exchange_passing_completions",
			"player_pass_completions_alternate",
			"player_passing_completions_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.Completions) },
	},
	{
		ID:               PassInt,
		Kind:             KindPlayerProp,
		Category:         CategoryPassing,
		ShortLabel:       "Pass INT",
		SectionHeading:   "Interceptions O/U",
		DisplayRank:      14,
		ProminenceScale:  2.0,
		SegmentUnit:      1,
		DefenseEPASplit:  EPASplitPass,
		InferredPosition: "QB",
		ProtectionSide:   "OVER",
		OddsAPIKey:       "player_pass_interceptions",
		ParlayRequestKeys: []string{
			"player_pass_interceptions",
			"player_interceptions_thrown",
			"player_interceptions",
			"player_int",
			"player_ints_thrown",
			"player_passing_interceptions",
		},
		ParlayAliases: []string{
			"player_pass_interceptions",
			"player_interceptions_thrown",
			"player_interceptions",
			"player_int",
			"player_ints_thrown",
			"player_passing_interceptions",
			"exchange_interceptions_thrown",
			"player_interceptions_thrown_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.Interceptions) },
	},
	{
		ID:                  PassRushYds,
		Kind:                KindPlayerProp,
		Category:            CategoryPassing,
		ShortLabel:          "Pass + Rush Yds",
		SectionHeading:      "Pass + Rush Yards O/U",
		DisplayRank:         15,
		ProminenceScale:     350.0,
		SegmentUnit:         25,
		HighLineThreshold:   250,
		HighLineSegmentUnit: 50,
		DefenseEPASplit:     EPASplitRush,
		InferredPosition:    "QB",
		ProtectionSide:      "OVER",
		OddsAPIKey:          "player_pass_rush_yds",
		ParlayRequestKeys: []string{
			"player_pass_rush_yds",
			"player_pass_plus_rush_yds",
			"player_passing_rushing_yards",
			"player_passing_and_rushing_yards",
			"player_passing_+_rushing_yards",
			"player_pass___rush_yards",
		},
		ParlayAliases: []string{
			"player_pass_rush_yds",
			"player_pass_plus_rush_yds",
			"player_passing_rushing_yards",
			"player_passing_and_rushing_yards",
			"player_passing_+_rushing_yards",
			"player_pass___rush_yards",
			"exchange_passing_and_rushing_yards",
			"player_passing_+_rushing_yards_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.PassingYards + s.RushingYards) },
	},
	// Rushing props
	{
		ID:                RushYds,
		Kind:              KindPlayerProp,
		Category:          CategoryRushing,
		ShortLabel:        "Rush Yds",
		SectionHeading:    "Rushing Yards O/U",
		DisplayRank:       20,
		ProminenceScale:   100.0,
		SegmentUnit:       10,
		DefenseEPASplit:   EPASplitRush,
		InferredPosition:  "RB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_rush_yds",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_rush_yds"},
		ParlayAliases: []string{
			"player_rush_yds",
			"player_rushing_yards",
			"player_rush_yards",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.RushingYards) },
	},
	{
		ID:                RushAtt,
		Kind:              KindPlayerProp,
		Category:          CategoryRushing,
		ShortLabel:        "Rush Att",
		SectionHeading:    "Rushing Attempts O/U",
		DisplayRank:       21,
		ProminenceScale:   22.0,
		SegmentUnit:       5,
		DefenseEPASplit:   EPASplitRush,
		InferredPosition:  "RB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_rush_attempts",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_rush_attempts"},
		ParlayAliases: []string{
			"player_rush_attempts",
			"player_rushing_attempts",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.RushingAttempts) },
	},
	{
		ID:                RushRecYds,
		Kind:              KindPlayerProp,
		Category:          CategoryRushing,
		ShortLabel:        "Rush + Rec Yds",
		SectionHeading:    "Rush + Rec Yards O/U",
		DisplayRank:       22,
		ProminenceScale:   120.0,
		SegmentUnit:       10,
		DefenseEPASplit:   EPASplitRush,
		InferredPosition:  "RB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_rush_reception_yds",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_rush_reception_yds"},
		ParlayAliases: []string{
			"player_rush_reception_yds",
			"player_rushing_+_receiving_yards",
			"player_rushing_receiving_yards",
			"player_rush_rec_yds",
			"player_rush__rec_yards",
			"player_rush_plus_rec_yds",
			"player_rushing_and_receiving_yards",
			"player_rush___rec_yards",
			"exchange_rushing_and_receiving_yards",
			"player_rushing_and_receiving_yards_milestones",
			"player_rush_rec_yds_alternate",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.RushingYards + s.ReceivingYards) },
	},
	{
		ID:                RushTDs,
		Kind:              KindPlayerProp,
		Category:          CategoryRushing,
		ShortLabel:        "Rush TDs",
		SectionHeading:    "Rushing TDs O/U",
		DisplayRank:       23,
		ProminenceScale:   3.0,
		SegmentUnit:       1,
		DefenseEPASplit:   EPASplitRush,
		InferredPosition:  "RB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_rush_tds",
		ParlayRequestKeys: []string{"player_rush_tds"},
		ParlayAliases:     []string{"player_rush_tds"},
		ExtractStat:       func(s BoxStats) float64 { return float64(s.RushingTDs) },
	},
	{
		ID:                LongestRush,
		Kind:              KindPlayerProp,
		Category:          CategoryRushing,
		ShortLabel:        "Longest Rush",
		SectionHeading:    "Longest Rush O/U",
		DisplayRank:       24,
		ProminenceScale:   30.0,
		SegmentUnit:       5,
		DefenseEPASplit:   EPASplitRush,
		InferredPosition:  "RB",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_rush_longest",
		ParlayRequestKeys: []string{"player_longest_rush"},
		ParlayAliases: []string{
			"player_longest_rush",
			"player_rush_longest",
			"exchange_longest_rush",
			"player_longest_rush_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.LongRushing) },
	},
	// Receiving props
	{
		ID:                RecYds,
		Kind:              KindPlayerProp,
		Category:          CategoryReceiving,
		ShortLabel:        "Rec Yds",
		SectionHeading:    "Receiving Yards O/U",
		DisplayRank:       30,
		ProminenceScale:   100.0,
		SegmentUnit:       10,
		DefenseEPASplit:   EPASplitPass,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_reception_yds",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_reception_yds"},
		ParlayAliases: []string{
			"player_reception_yds",
			"player_rec_yds",
			"player_receiving_yds",
			"player_receiving_yards",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.ReceivingYards) },
	},
	{
		ID:                Receptions,
		Kind:              KindPlayerProp,
		Category:          CategoryReceiving,
		ShortLabel:        "Receptions",
		SectionHeading:    "Receptions O/U",
		DisplayRank:       31,
		ProminenceScale:   8.0,
		SegmentUnit:       1,
		DefenseEPASplit:   EPASplitPass,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_receptions",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_receptions"},
		ParlayAliases:     []string{"player_receptions"},
		ExtractStat:       func(s BoxStats) float64 { return float64(s.Receptions) },
	},
	{
		ID:                RecTDs,
		Kind:              KindPlayerProp,
		Category:          CategoryReceiving,
		ShortLabel:        "Rec TDs",
		SectionHeading:    "Receiving TDs O/U",
		DisplayRank:       32,
		ProminenceScale:   3.0,
		SegmentUnit:       1,
		DefenseEPASplit:   EPASplitPass,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_reception_tds",
		ParlayRequestKeys: []string{"player_reception_tds", "player_rec_tds"},
		ParlayAliases:     []string{"player_reception_tds", "player_rec_tds"},
		ExtractStat:       func(s BoxStats) float64 { return float64(s.ReceivingTDs) },
	},
	{
		ID:                Targets,
		Kind:              KindPlayerProp,
		Category:          CategoryReceiving,
		ShortLabel:        "Targets",
		SectionHeading:    "Targets O/U",
		DisplayRank:       33,
		ProminenceScale:   10.0,
		SegmentUnit:       1,
		DefenseEPASplit:   EPASplitPass,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "", // The Odds API does not offer player_targets.
		ParlayRequestKeys: []string{"player_receiving_targets", "player_rec_targets", "player_targets"},
		ParlayAliases:     []string{"player_receiving_targets", "player_rec_targets", "player_targets"},
		ExtractStat:       func(s BoxStats) float64 { return float64(s.Targets) },
	},
	{
		ID:                LongestRec,
		Kind:              KindPlayerProp,
		Category:          CategoryReceiving,
		ShortLabel:        "Longest Rec",
		SectionHeading:    "Longest Reception O/U",
		DisplayRank:       34,
		ProminenceScale:   30.0,
		SegmentUnit:       5,
		DefenseEPASplit:   EPASplitPass,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_reception_longest",
		ParlayRequestKeys: []string{"player_longest_reception", "player_longest_rec"},
		ParlayAliases: []string{
			"player_longest_reception",
			"player_longest_rec",
			"player_reception_longest",
			"exchange_longest_reception",
			"player_longest_reception_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.LongReception) },
	},
	// Touchdown scorer prop
	{
		ID:                AnytimeTD,
		Kind:              KindPlayerProp,
		Category:          CategoryTDs,
		ShortLabel:        "Anytime TD",
		SectionHeading:    "Anytime TD",
		DisplayRank:       40,
		SegmentUnit:       1,
		ProtectionSide:    "YES",
		OddsAPIKey:        "player_anytime_td",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_anytime_td", "player_touchdowns_scored"},
		ParlayAliases: []string{
			"player_anytime_td",
			"player_anytime_touchdown_scorer",
			"anytime_td",
			"anytime_touchdown_scorer",
			"player_touchdowns_scored",
			"player_tds_over",
			"player_2_tds",
			"player_2plus_tds",
			"player_2_or_more_tds",
			"player_2_touchdowns",
			"player_two_touchdowns",
			"player_3_tds",
			"player_3plus_tds",
			"player_3_or_more_tds",
			"player_3_touchdowns",
			"player_three_touchdowns",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(AnytimeTDCount(s)) },
	},
	// Kicking props
	{
		ID:                KickerPts,
		Kind:              KindPlayerProp,
		Category:          CategoryKicking,
		ShortLabel:        "Kicking Pts",
		SectionHeading:    "Kicking Points O/U",
		DisplayRank:       50,
		ProminenceScale:   10.0,
		SegmentUnit:       3,
		InferredPosition:  "K",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_kicking_points",
		OddsAPIFallback:   true,
		ParlayRequestKeys: []string{"player_kicking_points"},
		ParlayAliases:     []string{"player_kicking_points"},
		ExtractStat: func(s BoxStats) float64 {
			pts := s.TotalKickingPoints
			if pts == 0 {
				pts = s.FieldGoalsMade*3 + s.ExtraPointsMade
			}
			return float64(pts)
		},
	},
	{
		ID:               FGMade,
		Kind:             KindPlayerProp,
		Category:         CategoryKicking,
		ShortLabel:       "FG Made",
		SectionHeading:   "Field Goals Made O/U",
		DisplayRank:      51,
		ProminenceScale:  10.0,
		SegmentUnit:      1,
		InferredPosition: "K",
		ProtectionSide:   "OVER",
		OddsAPIKey:       "player_field_goals",
		ParlayRequestKeys: []string{
			"player_field_goals",
			"player_field_goals_made",
			"player_fg_made",
			"player_field_goal_made",
		},
		ParlayAliases: []string{
			"player_field_goals",
			"player_field_goals_made",
			"player_fg_made",
			"player_field_goal_made",
			"player_total_field_goals_made",
			"exchange_field_goals_made",
			"player_field_goals_made_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.FieldGoalsMade) },
	},
	{
		ID:                XPMade,
		Kind:              KindPlayerProp,
		Category:          CategoryKicking,
		ShortLabel:        "XP Made",
		SectionHeading:    "Extra Points Made O/U",
		DisplayRank:       52,
		ProminenceScale:   5.0,
		SegmentUnit:       1,
		InferredPosition:  "K",
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_pats",
		ParlayRequestKeys: []string{"player_extra_points_made", "player_extra_point_made", "player_xp_made"},
		ParlayAliases: []string{
			"player_extra_points_made",
			"player_extra_point_made",
			"player_xp_made",
			"player_pats",
			"player_extra_points_made_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.ExtraPointsMade) },
	},
	// Defense props
	{
		ID:                Sacks,
		Kind:              KindPlayerProp,
		Category:          CategoryDefense,
		ShortLabel:        "Sacks",
		SectionHeading:    "Sacks O/U",
		DisplayRank:       60,
		ProminenceScale:   2.0,
		SegmentUnit:       1,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_sacks",
		ParlayRequestKeys: []string{"player_sacks"},
		ParlayAliases:     []string{"player_sacks", "player_sacks_milestones"},
		ExtractStat:       func(s BoxStats) float64 { return s.Sacks },
	},
	{
		ID:                SoloTackles,
		Kind:              KindPlayerProp,
		Category:          CategoryDefense,
		ShortLabel:        "Solo Tackles",
		SectionHeading:    "Solo Tackles O/U",
		DisplayRank:       61,
		ProminenceScale:   8.0,
		SegmentUnit:       1,
		ProtectionSide:    "OVER",
		OddsAPIKey:        "player_solo_tackles",
		ParlayRequestKeys: []string{"player_solo_tackles", "player_tackles"},
		ParlayAliases: []string{
			"player_solo_tackles",
			"player_tackles",
			"prophetx_player_total_tackles",
			"player_tackles_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.SoloTackles) },
	},
	{
		ID:              TacklesAssists,
		Kind:            KindPlayerProp,
		Category:        CategoryDefense,
		ShortLabel:      "Tackles + Ast",
		SectionHeading:  "Tackles + Assists O/U",
		DisplayRank:     62,
		ProminenceScale: 12.0,
		SegmentUnit:     1,
		ProtectionSide:  "OVER",
		OddsAPIKey:      "player_tackles_assists",
		ParlayRequestKeys: []string{
			"player_tackles_assists",
			"player_tackles_+_assists",
			"player_tackles_plus_ast",
			"player_tackles__assists",
			"player_tackles_and_assists",
		},
		ParlayAliases: []string{
			"player_tackles_assists",
			"player_tackles_+_assists",
			"player_tackles_plus_ast",
			"player_tackles__assists",
			"player_tackles_and_assists",
			"prophetx_player_total_tackles_assists",
			"exchange_tackles_assists",
			"player_tackles_+_assists_milestones",
		},
		ExtractStat: func(s BoxStats) float64 { return float64(s.TotalTackles) },
	},
	// Fallback
	{
		ID:          Other,
		Kind:        KindOther,
		Category:    CategoryLines,
		DisplayRank: 99,
	},
}

var (
	byID               map[string]Spec
	byAlias            map[string]string
	orderedSpecs       []Spec
	playerPropIDs      []string
	oddsAPIFallback    []string
	parlayRequestParam string
)

func init() {
	orderedSpecs = make([]Spec, len(catalog))
	copy(orderedSpecs, catalog)
	slices.SortStableFunc(orderedSpecs, func(a, b Spec) int {
		return a.DisplayRank - b.DisplayRank
	})

	byID = make(map[string]Spec, len(orderedSpecs))
	byAlias = make(map[string]string)

	var fallbackKeys []string
	var extraRequestKeys []string
	for _, spec := range orderedSpecs {
		byID[spec.ID] = spec
		if spec.Kind == KindPlayerProp {
			playerPropIDs = append(playerPropIDs, spec.ID)
		}
		if spec.OddsAPIFallback && spec.OddsAPIKey != "" {
			fallbackKeys = append(fallbackKeys, spec.OddsAPIKey)
		}
		for _, alias := range spec.ParlayAliases {
			byAlias[strings.ToLower(strings.TrimSpace(alias))] = spec.ID
		}
	}

	oddsAPIFallback = fallbackKeys
	seenReq := make(map[string]struct{}, len(fallbackKeys))
	requestKeys := make([]string, 0, len(fallbackKeys))
	for _, key := range fallbackKeys {
		if _, exists := seenReq[key]; !exists {
			seenReq[key] = struct{}{}
			requestKeys = append(requestKeys, key)
		}
	}
	for _, spec := range orderedSpecs {
		for _, key := range spec.ParlayRequestKeys {
			if _, exists := seenReq[key]; !exists {
				seenReq[key] = struct{}{}
				extraRequestKeys = append(extraRequestKeys, key)
			}
		}
	}
	requestKeys = append(requestKeys, extraRequestKeys...)
	parlayRequestParam = strings.Join(requestKeys, ",")
}

func normalizeID(id string) string {
	return strings.ToUpper(strings.TrimSpace(id))
}

// Lookup trims and uppercases id and returns its Spec.
func Lookup(id string) (Spec, bool) {
	spec, ok := byID[normalizeID(id)]
	return spec, ok
}

// All returns a copy of every registered Spec ordered by DisplayRank.
func All() []Spec {
	out := make([]Spec, len(orderedSpecs))
	copy(out, orderedSpecs)
	return out
}

// PlayerPropIDs returns a copy of all 23 canonical player prop IDs ordered by
// DisplayRank.
func PlayerPropIDs() []string {
	out := make([]string, len(playerPropIDs))
	copy(out, playerPropIDs)
	return out
}

// IsKnown reports whether id is a registered canonical market (including OTHER).
func IsKnown(id string) bool {
	_, ok := byID[normalizeID(id)]
	return ok
}

// IsPlayer reports whether id is a player prop market.
func IsPlayer(id string) bool {
	spec, ok := byID[normalizeID(id)]
	return ok && spec.Kind == KindPlayerProp
}

// IsProp reports whether id is a team prop or player prop market.
func IsProp(id string) bool {
	spec, ok := byID[normalizeID(id)]
	return ok && (spec.Kind == KindTeamProp || spec.Kind == KindPlayerProp)
}

// IsTeam reports whether id targets a team (SPREAD, ML, or TEAM_TOTAL).
func IsTeam(id string) bool {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return false
	}
	return spec.ID == Spread || spec.ID == ML || spec.ID == TeamTotal
}

// ShortLabel returns the short display label for a player prop market, or ""
// when the market has none.
func ShortLabel(id string) string {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return ""
	}
	return spec.ShortLabel
}

// SectionHeading returns the section heading for a market, or "" when unset.
func SectionHeading(id string) string {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return ""
	}
	return spec.SectionHeading
}

// CategoryOf returns the board category for a market, defaulting to
// CategoryLines for unknown markets.
func CategoryOf(id string) Category {
	spec, ok := byID[normalizeID(id)]
	if !ok || spec.Category == "" {
		return CategoryLines
	}
	return spec.Category
}

// DisplayRank returns the canonical sort rank for a market, or 99 for unknown
// markets.
func DisplayRank(id string) int {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return 99
	}
	return spec.DisplayRank
}

// ProminenceScale returns the board popularity line scale for a market, or 0
// when popularity uses implied probability instead.
func ProminenceScale(id string) float64 {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return 0
	}
	return spec.ProminenceScale
}

// ProgressSegmentUnit returns the live progress bar segment unit for a market
// and line.
func ProgressSegmentUnit(id string, line float64) (float64, bool) {
	spec, ok := byID[normalizeID(id)]
	if !ok || spec.SegmentUnit <= 0 {
		return 0, false
	}
	if spec.HighLineThreshold > 0 && spec.HighLineSegmentUnit > 0 && line >= spec.HighLineThreshold {
		return spec.HighLineSegmentUnit, true
	}
	return spec.SegmentUnit, true
}

// DefenseEPASplit returns the opposing defense EPA-allowed split ("pass",
// "rush", or "") for a market.
func DefenseEPASplit(id string) EPASplit {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return EPASplitNone
	}
	return spec.DefenseEPASplit
}

// InferredPosition returns the position inferred from a player prop market
// ("QB", "RB", "K", or "").
func InferredPosition(id string) string {
	spec, ok := byID[normalizeID(id)]
	if !ok {
		return ""
	}
	return spec.InferredPosition
}

// IsProtectionEligible reports whether a leg on id and side qualifies for
// injury protection. ANYTIME_TD accepts YES or an empty side.
func IsProtectionEligible(id, side string) bool {
	spec, ok := byID[normalizeID(id)]
	if !ok || spec.ProtectionSide == "" {
		return false
	}
	s := strings.ToUpper(strings.TrimSpace(side))
	if spec.ID == AnytimeTD {
		return s == "YES" || s == ""
	}
	return s == spec.ProtectionSide
}

// OddsAPIKey returns the canonical Odds API market key for id, or ("", false)
// when The Odds API does not support the market (such as TARGETS or OTHER).
func OddsAPIKey(id string) (string, bool) {
	spec, ok := byID[normalizeID(id)]
	if !ok || spec.OddsAPIKey == "" {
		return "", false
	}
	return spec.OddsAPIKey, true
}

// OddsAPIFallbackKeys returns a copy of the 10 market keys sent to The Odds
// API's per-event fallback endpoint.
func OddsAPIFallbackKeys() []string {
	out := make([]string, len(oddsAPIFallback))
	copy(out, oddsAPIFallback)
	return out
}

// ParlayPropsRequestParam returns the comma-separated market filter sent to
// Parlay API's /props endpoint.
func ParlayPropsRequestParam() string {
	return parlayRequestParam
}

// ResolvePropAlias maps a canonical or book-specific Parlay API / Odds API
// prop market key to its canonical app market ID.
func ResolvePropAlias(rawKey string) (string, bool) {
	id, ok := byAlias[strings.ToLower(strings.TrimSpace(rawKey))]
	return id, ok
}

// AnytimeTDCount returns total non-passing touchdowns scored. Passing TDs do
// not count toward anytime TD scorer props.
func AnytimeTDCount(stats BoxStats) int {
	return stats.RushingTDs + stats.ReceivingTDs + stats.OtherTDs
}

// PlayerStat extracts the box-score stat value for a player prop market.
func PlayerStat(id string, stats BoxStats) (float64, bool) {
	spec, ok := byID[normalizeID(id)]
	if !ok || spec.ExtractStat == nil {
		return 0, false
	}
	return spec.ExtractStat(stats), true
}
