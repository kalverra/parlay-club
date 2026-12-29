package progress

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const autopsyMajorSwingBps = 500 // 5.0 percentage points

// SweatAutopsy summarizes how a settled Co-Op or single-player slip played out:
// peak live hit chance (or lowest survival dip), biggest single probability
// swing, and the deciding leg.
type SweatAutopsy struct {
	Show          bool
	Result        parlay.Result // WON or LOST
	Headline      string        // deterministic sharp-friend summary
	HasSnapshots  bool
	PreGamePct    int
	ExtremeLabel  string // "Peak live chance" (LOST) or "Lowest survival dip" (WON)
	ExtremePct    int
	ExtremeClock  string
	HasSwing      bool
	SwingFromPct  int
	SwingToPct    int
	SwingDeltaPct int // signed, e.g. -54 or +41
	SwingClock    string
	SwingNote     string
	DecidingLabel string // "Sole killer", "Clutch leg", or "Legs missed"
	DecidingLeg   string
	DecidingOwner string
	// DecidingOdds is the legacy formatted price; DecidingPrice carries the
	// numeric odds so callers can pair it with a chance.
	DecidingOdds     string
	DecidingPrice    int
	DecidingLegID    int64
	SoleKillerUserID int64
}

// BuildSweatAutopsy extracts a post-game autopsy from a settled non-Versus
// slip, its legs, owner display names, and any persisted live probability
// snapshots. It returns Show: false for open, locked, pushed, Versus, or empty
// slips. When snapshots are missing or sparse it degrades cleanly to the
// deciding leg and a snapshot-free headline.
func BuildSweatAutopsy(
	slip db.Slip,
	legs []db.Leg,
	userNames map[int64]string,
	snapshots []db.LiveProbSnapshot,
) SweatAutopsy {
	if slip.Status != db.SlipGraded || slip.Mode.IsVersus() {
		return SweatAutopsy{}
	}
	if slip.Result != parlay.Won && slip.Result != parlay.Lost {
		return SweatAutopsy{}
	}
	if len(legs) == 0 {
		return SweatAutopsy{}
	}

	out := SweatAutopsy{
		Show:   true,
		Result: slip.Result,
	}

	slipSnaps := filterAndSortSlipSnapshots(snapshots)
	if hasUsableAutopsySnapshots(slipSnaps) {
		out.HasSnapshots = true
		out.PreGamePct = bpsToPct(slipSnaps[0].ProbBps)
		populateExtreme(&out, slipSnaps)
		populateSwing(&out, slipSnaps)
	}

	populateDecidingLeg(&out, legs, userNames)
	out.Headline = autopsyHeadline(out)
	return out
}

func filterAndSortSlipSnapshots(snapshots []db.LiveProbSnapshot) []db.LiveProbSnapshot {
	if len(snapshots) == 0 {
		return nil
	}
	out := make([]db.LiveProbSnapshot, 0, len(snapshots))
	for _, s := range snapshots {
		if s.LegID != nil {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].RecordedAt.Equal(out[j].RecordedAt) {
			return out[i].RecordedAt.Before(out[j].RecordedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func hasUsableAutopsySnapshots(snaps []db.LiveProbSnapshot) bool {
	if len(snaps) < 2 {
		return false
	}
	for _, s := range snaps {
		if s.State != string(StateScheduled) && !isTerminalSnapshotState(s.State) {
			return true
		}
	}
	return false
}

func isTerminalSnapshotState(state string) bool {
	switch State(state) {
	case StateCashed, StateBusted, StatePush, StateVoid:
		return true
	default:
		return false
	}
}

func populateExtreme(out *SweatAutopsy, snaps []db.LiveProbSnapshot) {
	// Only use non-SCHEDULED, non-terminal live snapshots for peak/trough so
	// unwatched slips never report pre-game odds or terminal 0%/100% points.
	var candidates []db.LiveProbSnapshot
	for _, s := range snaps {
		if s.State == string(StateScheduled) || isTerminalSnapshotState(s.State) {
			continue
		}
		candidates = append(candidates, s)
	}
	if len(candidates) == 0 {
		return
	}

	best := candidates[0]
	if out.Result == parlay.Lost {
		out.ExtremeLabel = "Peak live chance"
		for _, s := range candidates[1:] {
			if s.ProbBps > best.ProbBps {
				best = s
			}
		}
	} else {
		out.ExtremeLabel = "Lowest survival dip"
		for _, s := range candidates[1:] {
			if s.ProbBps < best.ProbBps {
				best = s
			}
		}
	}

	out.ExtremePct = bpsToPct(best.ProbBps)
	out.ExtremeClock = strings.TrimSpace(best.ClockLabel)
}

func populateSwing(out *SweatAutopsy, snaps []db.LiveProbSnapshot) {
	if len(snaps) < 2 {
		return
	}

	wantNegative := out.Result == parlay.Lost
	hasMajor := false
	majorIdx := -1
	majorDelta := 0

	hasAny := false
	anyIdx := -1
	anyDelta := 0

	for i := 1; i < len(snaps); i++ {
		delta := snaps[i].ProbBps - snaps[i-1].ProbBps
		if delta == 0 {
			continue
		}

		if wantNegative && delta <= -autopsyMajorSwingBps {
			if !hasMajor || delta < majorDelta {
				hasMajor = true
				majorIdx = i
				majorDelta = delta
			}
		} else if !wantNegative && delta >= autopsyMajorSwingBps {
			if !hasMajor || delta > majorDelta {
				hasMajor = true
				majorIdx = i
				majorDelta = delta
			}
		}

		if !hasAny || absInt(delta) > absInt(anyDelta) {
			hasAny = true
			anyIdx = i
			anyDelta = delta
		}
	}

	chosenIdx := -1
	if hasMajor {
		chosenIdx = majorIdx
	} else if hasAny {
		chosenIdx = anyIdx
	}
	if chosenIdx < 1 {
		return
	}

	prev := snaps[chosenIdx-1]
	curr := snaps[chosenIdx]
	fromPct := bpsToPct(prev.ProbBps)
	toPct := bpsToPct(curr.ProbBps)

	out.HasSwing = true
	out.SwingFromPct = fromPct
	out.SwingToPct = toPct
	out.SwingDeltaPct = toPct - fromPct
	out.SwingClock = strings.TrimSpace(curr.ClockLabel)
	out.SwingNote = strings.TrimSpace(curr.EventNote)
}

func populateDecidingLeg(out *SweatAutopsy, legs []db.Leg, userNames map[int64]string) {
	if out.Result == parlay.Lost {
		var lostLegs []db.Leg
		counting := 0
		for _, leg := range legs {
			if leg.Result.Counts() {
				counting++
			}
			if leg.Result == parlay.Lost {
				lostLegs = append(lostLegs, leg)
			}
		}
		switch len(lostLegs) {
		case 0:
			return
		case 1:
			sole := lostLegs[0]
			out.DecidingLabel = "Sole killer"
			out.DecidingLeg = sole.Selection
			out.DecidingOwner = lookupOwnerName(userNames, sole.UserID)
			out.DecidingOdds = formatAutopsyOdds(sole.Odds)
			out.DecidingPrice = sole.Odds
			out.DecidingLegID = sole.ID
			out.SoleKillerUserID = sole.UserID
		default:
			if counting < len(lostLegs) {
				counting = len(lostLegs)
			}
			out.DecidingLabel = "Legs missed"
			out.DecidingLeg = fmt.Sprintf("%d of %d legs missed", len(lostLegs), counting)
		}
		return
	}

	var best *db.Leg
	bestDec := -1.0
	for i := range legs {
		leg := &legs[i]
		if leg.Result != parlay.Won {
			continue
		}
		dec := parlay.AmericanToDecimal(leg.Odds)
		if best == nil || dec > bestDec || (dec == bestDec && leg.ID < best.ID) {
			best = leg
			bestDec = dec
		}
	}
	if best == nil {
		return
	}
	out.DecidingLabel = "Clutch leg"
	out.DecidingLeg = best.Selection
	out.DecidingOwner = lookupOwnerName(userNames, best.UserID)
	out.DecidingOdds = formatAutopsyOdds(best.Odds)
	out.DecidingPrice = best.Odds
	out.DecidingLegID = best.ID
}

func autopsyHeadline(a SweatAutopsy) string {
	if !a.HasSnapshots {
		if a.Result == parlay.Won {
			return "Clean cash."
		}
		if a.SoleKillerUserID != 0 {
			return "One leg short."
		}
		return "Too many legs missed this week."
	}

	if a.Result == parlay.Lost {
		switch {
		case a.ExtremePct >= 75 && a.SoleKillerUserID != 0:
			return fmt.Sprintf("Brutal beat. %d%% live chance, undone by one leg.", a.ExtremePct)
		case a.ExtremePct >= 75:
			return fmt.Sprintf("Heartbreaker. You were at %d%% before the floor gave out.", a.ExtremePct)
		case a.ExtremePct >= 50:
			return fmt.Sprintf("Had a real shot at %d%%, then it slid away.", a.ExtremePct)
		default:
			return fmt.Sprintf("Never really found its footing. Peaked at %d%%.", a.ExtremePct)
		}
	}

	switch {
	case a.ExtremePct <= 15:
		return fmt.Sprintf("Pure chaos. Survived %d%% live chance to cash.", a.ExtremePct)
	case a.ExtremePct <= 35:
		return fmt.Sprintf("Held your breath at %d%% and still cashed.", a.ExtremePct)
	default:
		return fmt.Sprintf("Low drama. Never dipped below %d%%.", a.ExtremePct)
	}
}

func lookupOwnerName(userNames map[int64]string, userID int64) string {
	if userNames == nil {
		return ""
	}
	return strings.TrimSpace(userNames[userID])
}

func formatAutopsyOdds(odds int) string {
	if odds == 0 {
		return ""
	}
	if odds > 0 {
		return fmt.Sprintf("+%d", odds)
	}
	return strconv.Itoa(odds)
}

func bpsToPct(bps int) int {
	if bps <= 0 {
		return 0
	}
	if bps >= 10000 {
		return 100
	}
	return int(math.Round(float64(bps) / 100.0))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
