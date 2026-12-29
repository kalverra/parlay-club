package board

import "github.com/kalverra/parlay-club/internal/analyzer"

// SuggestionOptions configures Suggestions, unifying highlight selection and
// multi-leg parlay optimization behind a single options struct. When
// TargetLegs is 0, Suggestions runs SelectHighlights; when TargetLegs is
// positive, it runs OptimizeParlays.
type SuggestionOptions struct {
	TargetLegs    int // 0 => SelectHighlights; 2..6 => OptimizeParlays
	MaxLegs       int
	MaxParlays    int
	MaxPerPlayer  int
	MaxPerGame    int
	SameGameOnly  bool
	ExcludePicked bool
	RiskMode      RiskMode
	SlipLegs      []analyzer.Leg
	// MinHitPct and MaxHitPct optionally filter candidate rows by whole-percent
	// Hit chance (1..99 inclusive). Zero leaves that side unbounded.
	MinHitPct int
	MaxHitPct int
	// Boost optionally filters candidate rows and combos to satisfy a
	// sportsbook profit-boost token's rules.
	Boost *BoostGoal
}

// Suggestions dispatches between SelectHighlights (TargetLegs == 0) and
// OptimizeParlays (TargetLegs > 0), returning a unified HighlightSet.
func Suggestions(
	rows []Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
	opts SuggestionOptions,
) HighlightSet {
	if opts.TargetLegs > 0 {
		return HighlightSet{
			Parlays: OptimizeParlays(rows, games, OptimizeOptions{
				TargetLegs:    opts.TargetLegs,
				MaxParlays:    opts.MaxParlays,
				MaxPerPlayer:  opts.MaxPerPlayer,
				MaxPerGame:    opts.MaxPerGame,
				SameGameOnly:  opts.SameGameOnly,
				ExcludePicked: opts.ExcludePicked,
				RiskMode:      opts.RiskMode,
				SlipLegs:      opts.SlipLegs,
				MinHitPct:     opts.MinHitPct,
				MaxHitPct:     opts.MaxHitPct,
				Boost:         opts.Boost,
			}),
		}
	}

	return SelectHighlights(rows, games, stats, HighlightOptions{
		MaxLegs:       opts.MaxLegs,
		MaxParlays:    opts.MaxParlays,
		MaxPerPlayer:  opts.MaxPerPlayer,
		SameGameOnly:  opts.SameGameOnly,
		ExcludePicked: opts.ExcludePicked,
		RiskMode:      opts.RiskMode,
		SlipLegs:      opts.SlipLegs,
		MinHitPct:     opts.MinHitPct,
		MaxHitPct:     opts.MaxHitPct,
		Boost:         opts.Boost,
	})
}
