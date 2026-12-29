package analyzer

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/tz"
)

// PacingSlot is one kickoff window on a slip, in kickoff order.
type PacingSlot struct {
	Label   string // "TNF", "Intl", "Early", "Late", "SNF", "MNF", or a short weekday
	LegIDs  []int64
	Kickoff time.Time // earliest kickoff in the window
}

// SweatPacing is the shape of a slip's afternoon: the kickoff windows it spans,
// a one-line count, and a note about the long waits. It never moves a grade.
type SweatPacing struct {
	Slots []PacingSlot
	Line  string
	Note  string
}

// pacingGroup is the internal window accumulator.
type pacingGroup struct {
	label   string
	ids     []int64
	kickoff time.Time
}

// sweatPacing groups slip legs by the Eastern kickoff window they land in.
// Legs without a game or a kickoff are skipped.
func sweatPacing(legs []Leg, games map[string]Game) SweatPacing {
	var groups []pacingGroup
	index := make(map[string]int, len(legs))
	for _, leg := range legs {
		game, ok := games[leg.GameID]
		if !ok || game.Kickoff.IsZero() {
			continue
		}
		label := PacingLabel(game.Kickoff)
		i, found := index[label]
		if !found {
			index[label] = len(groups)
			groups = append(groups, pacingGroup{label: label, kickoff: game.Kickoff})
			i = len(groups) - 1
		}
		groups[i].ids = append(groups[i].ids, leg.ID)
		if game.Kickoff.Before(groups[i].kickoff) {
			groups[i].kickoff = game.Kickoff
		}
	}
	if len(groups) == 0 {
		return SweatPacing{}
	}

	slices.SortStableFunc(groups, func(left, right pacingGroup) int {
		if order := left.kickoff.Compare(right.kickoff); order != 0 {
			return order
		}
		return strings.Compare(left.label, right.label)
	})

	slots := make([]PacingSlot, 0, len(groups))
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		slots = append(slots, PacingSlot{
			Label:   group.label,
			LegIDs:  group.ids,
			Kickoff: group.kickoff,
		})
		parts = append(parts, fmt.Sprintf("%d %s", len(group.ids), group.label))
	}

	return SweatPacing{
		Slots: slots,
		Line:  strings.Join(parts, " · "),
		Note:  pacingNote(groups, hasEligibleWindowOutsideEarly(games)),
	}
}

// PacingLabel maps a kickoff to the window people recognize. It always reads
// the clock in Eastern time, so the fall DST change does not shift a window.
func PacingLabel(kickoff time.Time) string {
	eastern := kickoff.In(tz.Eastern)
	switch eastern.Weekday() {
	case time.Thursday:
		return "TNF"
	case time.Friday, time.Saturday:
		return "Sat"
	case time.Sunday:
		switch hour := eastern.Hour(); {
		case hour < 12:
			return "Intl"
		case hour < 16:
			return "Early"
		case hour < 19:
			return "Late"
		default:
			return "SNF"
		}
	case time.Monday:
		return "MNF"
	default:
		name := eastern.Weekday().String()
		return name[:3]
	}
}

// PacingPlainLabel turns a PacingLabel code into words a reader knows without
// a glossary, for surfaces that explain a slip in plain language.
func PacingPlainLabel(label string) string {
	switch label {
	case "":
		return ""
	case "TNF":
		return "a Thursday night game"
	case "Sat":
		return "a Saturday game"
	case "Intl", "Early":
		return "an early Sunday game"
	case "Late":
		return "a late Sunday game"
	case "SNF":
		return "a Sunday night game"
	case "MNF":
		return "a Monday night game"
	default:
		return "a " + label + " game"
	}
}

func hasEligibleWindowOutsideEarly(games map[string]Game) bool {
	for _, game := range games {
		if game.Kickoff.IsZero() {
			continue
		}
		if PacingLabel(game.Kickoff) != "Early" {
			return true
		}
	}
	return false
}

func pacingNote(groups []pacingGroup, hasNonEarlyEligible bool) string {
	sunday := 0
	outside := 0
	outsideLabels := make(map[string]int)
	for _, group := range groups {
		if isSundaySlot(group.label) {
			sunday += len(group.ids)
			continue
		}
		outside += len(group.ids)
		outsideLabels[group.label] += len(group.ids)
	}

	if (outside == 1 || outside == 2) && sunday >= 3 {
		return outsideNote(outside, outsideLabels)
	}
	if hasNonEarlyEligible && outside == 0 && len(groups) == 1 && groups[0].label == "Early" &&
		len(groups[0].ids) >= 3 {
		return "All eggs in the 1 PM basket. Done by 4:30."
	}
	return ""
}

func isSundaySlot(label string) bool {
	switch label {
	case "Intl", "Early", "Late", "SNF":
		return true
	default:
		return false
	}
}

func outsideNote(legs int, labels map[string]int) string {
	if legs == 1 {
		for label := range labels {
			return fmt.Sprintf("1 leg waits for %s. Long sweat.", dayPhrase(label))
		}
	}
	for label, count := range labels {
		if count == legs {
			return fmt.Sprintf("%d legs wait for %s. Long sweat.", legs, dayPhrase(label))
		}
	}
	return fmt.Sprintf("%d legs wait for other days. Long sweat.", legs)
}

func dayPhrase(label string) string {
	switch label {
	case "MNF":
		return "Monday night"
	case "TNF":
		return "Thursday night"
	case "Sat":
		return "the weekend"
	default:
		return label
	}
}
