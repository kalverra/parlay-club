package analyzer

import (
	"fmt"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// MinSlumpStreak is the minimum number of consecutive settled losses required
// before BuildSlumpNudge surfaces a slump heads-up on open slips.
const MinSlumpStreak = 3

// SlumpSlipInput summarizes one settled slip in chronological order for
// active losing-streak diagnostics.
type SlumpSlipInput struct {
	SlipID       int64
	Result       parlay.Result // WON, LOST, PUSH
	LegCount     int
	Checked      bool // false when replay unavailable
	Flagged      bool // true when the slip's callout fired
	RedConflicts int
	HasBloat     bool
	HighHoldLegs int // legs with hold >= 8%
}

// SlumpNudge holds the deterministic losing-streak read and non-blocking
// suggestions rendered on open slips.
type SlumpNudge struct {
	Streak      int      // active consecutive LOST count (>= MinSlumpStreak)
	Winless     bool     // true when season has 0 WON slips
	Headline    string   // sharp-friend headline
	Detail      string   // specific pattern read
	Levers      []string // 1-3 concrete, non-blocking suggestions
	SuggestSafe bool     // true when Safe highlights shortcut makes sense
}

// BuildSlumpNudge inspects chronologically ordered settled slips for an active
// losing streak of at least MinSlumpStreak and returns a sharp-friend slump
// heads-up, or nil when the group is not in a slump.
func BuildSlumpNudge(slips []SlumpSlipInput, openSlipLegs int) *SlumpNudge {
	var streakSlips []SlumpSlipInput
	totalWins := 0

	for _, s := range slips {
		switch s.Result {
		case parlay.Won:
			totalWins++
			streakSlips = streakSlips[:0]
		case parlay.Push:
			streakSlips = streakSlips[:0]
		case parlay.Lost:
			streakSlips = append(streakSlips, s)
		}
	}

	streak := len(streakSlips)
	if streak < MinSlumpStreak {
		return nil
	}

	winless := totalWins == 0
	stats := summarizeStreak(streakSlips)

	if stats.checkedCount == 0 {
		return buildReplayAbsentNudge(streak, winless, stats, openSlipLegs)
	}

	if stats.toughBeats > stats.bookDonations && stats.redCount == 0 {
		return buildToughBeatNudge(streak, winless)
	}

	return buildFixableSlumpNudge(streak, winless, stats, openSlipLegs)
}

type streakStats struct {
	checkedCount  int
	toughBeats    int
	bookDonations int
	avgLegs       float64
	redCount      int
	bloatCount    int
	highHoldCount int
}

func summarizeStreak(streakSlips []SlumpSlipInput) streakStats {
	var stats streakStats
	totalLegs := 0

	for _, s := range streakSlips {
		totalLegs += s.LegCount
		stats.redCount += s.RedConflicts
		if s.HasBloat {
			stats.bloatCount++
		}
		stats.highHoldCount += s.HighHoldLegs

		switch ClassifyProcessResult(s.Checked, s.Flagged, parlay.Lost).Key {
		case "tough_beat":
			stats.toughBeats++
			stats.checkedCount++
		case "book_donation":
			stats.bookDonations++
			stats.checkedCount++
		}
	}

	if len(streakSlips) > 0 {
		stats.avgLegs = float64(totalLegs) / float64(len(streakSlips))
	}
	return stats
}

func buildToughBeatNudge(streak int, winless bool) *SlumpNudge {
	headline := fmt.Sprintf("%d straight tough beats", streak)
	if winless {
		headline = fmt.Sprintf("0-%d on good tickets", streak)
	}
	return &SlumpNudge{
		Streak:   streak,
		Winless:  winless,
		Headline: headline,
		Detail:   "Nothing flagged on these. Every leg has to win, and that's hard.",
		Levers: []string{
			"Try Safe highlights on this slip for higher-hit legs.",
			"Trim 1–2 legs if the group just wants to see one cash.",
		},
		SuggestSafe: true,
	}
}

func buildFixableSlumpNudge(streak int, winless bool, stats streakStats, openSlipLegs int) *SlumpNudge {
	headline := fmt.Sprintf("%d straight losses — a few habits are biting", streak)
	if winless {
		headline = fmt.Sprintf("0-%d skid — time to clean up the build", streak)
	}

	var detail string
	var levers []string
	suggestSafe := false

	if stats.redCount > 0 {
		conflictWord := "conflicts"
		if stats.redCount == 1 {
			conflictWord = "conflict"
		}
		detail = fmt.Sprintf(
			"%d Red %s across the last %d slips — legs on the same ticket are fighting each other.",
			stats.redCount,
			conflictWord,
			streak,
		)
		levers = append(levers, "Check Construction Review below and drop one side of any Red conflict.")
	}

	if stats.avgLegs >= 5 || openSlipLegs >= 5 {
		if detail == "" {
			if stats.avgLegs >= 5 {
				detail = fmt.Sprintf(
					"Averaging %.1f legs on this skid — every extra leg multiplies the ways a ticket can miss.",
					stats.avgLegs,
				)
			} else {
				detail = fmt.Sprintf(
					"This open slip already has %d legs — every extra leg multiplies the ways a ticket can miss.",
					openSlipLegs,
				)
			}
		}
		levers = append(levers, "Test a 2–3 leg build or switch highlights to Safe mode.")
		suggestSafe = true
	}

	if stats.bloatCount > 0 || stats.highHoldCount >= streak {
		if detail == "" {
			detail = "Vig drag from bloated chalk or high-hold props is eating into the skid."
		}
		if len(levers) < 3 {
			levers = append(levers, "Swap high-hold props for low-hold game lines.")
		}
	}

	if len(levers) == 0 {
		detail = fmt.Sprintf(
			"%d of the last %d slips had a flagged problem before kickoff.",
			stats.bookDonations,
			streak,
		)
		levers = append(levers, "Switch highlights to Safe mode and stick to cleaner prices.")
		suggestSafe = true
	} else if stats.bookDonations > 0 {
		suggestSafe = true
	}

	if len(levers) > 3 {
		levers = levers[:3]
	}

	return &SlumpNudge{
		Streak:      streak,
		Winless:     winless,
		Headline:    headline,
		Detail:      detail,
		Levers:      levers,
		SuggestSafe: suggestSafe,
	}
}

func buildReplayAbsentNudge(streak int, winless bool, stats streakStats, openSlipLegs int) *SlumpNudge {
	headline := fmt.Sprintf("%d straight losses", streak)
	if winless {
		headline = fmt.Sprintf("0-%d skid so far", streak)
	}

	var detail string
	var levers []string

	switch {
	case stats.avgLegs >= 5:
		detail = fmt.Sprintf(
			"Averaging %.1f legs on this skid — every extra leg multiplies the ways a ticket can miss.",
			stats.avgLegs,
		)
		levers = []string{
			"Test a 2–3 leg build to keep the ticket tight.",
			"Try Safe highlights for higher-hit legs.",
		}
	case openSlipLegs >= 5:
		detail = fmt.Sprintf(
			"This open slip already has %d legs — every extra leg multiplies the ways a ticket can miss.",
			openSlipLegs,
		)
		levers = []string{
			"Test a 2–3 leg build to keep the ticket tight.",
			"Try Safe highlights for higher-hit legs.",
		}
	default:
		detail = fmt.Sprintf("The group has dropped %d straight — a lighter ticket can help break the ice.", streak)
		levers = []string{
			"Try Safe highlights for higher-hit legs.",
			"Keep the build to 2–3 legs until one lands.",
		}
	}

	return &SlumpNudge{
		Streak:      streak,
		Winless:     winless,
		Headline:    headline,
		Detail:      detail,
		Levers:      levers,
		SuggestSafe: true,
	}
}
