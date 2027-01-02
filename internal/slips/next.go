package slips

import (
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Step is the one thing a viewer should do next on a slip. The hub banner and
// each group card read the same value, so they always agree.
type Step string

// The steps a slip can be in.
const (
	// StepJoin means the viewer belongs to the group but not to the slip.
	StepJoin Step = "join"
	// StepPick means the viewer still needs legs.
	StepPick Step = "pick"
	// StepClosed means the week's picks are over, either because the viewer
	// still needs legs or because someone else never finished theirs.
	StepClosed Step = "closed"
	// StepFinalize means every member has their legs and anyone can finalize the slip.
	StepFinalize Step = "finalize"
	// StepWaiting means the viewer has every leg and someone else does not.
	StepWaiting Step = "waiting"
	// StepReady means a Versus member has a complete valid entry before kickoff.
	StepReady Step = "ready"
	// StepExport means the slip is finalized and the picks can be placed.
	StepExport Step = "export"
	// StepLive means the slip is finalized and at least one leg's game has
	// started.
	StepLive Step = "live"
	// StepDone means the slip has been graded.
	StepDone Step = "done"
)

// Next is the viewer's next step on a slip.
type Next struct {
	Step      Step
	Need      int        // legs still to pick
	Draft     bool       // true when the slip is an uncommitted draft
	Placed    bool       // true when the viewer has marked the slip placed
	WaitingOn []string   // names who still owe legs, in member order
	Deadline  *time.Time // first kickoff after now; nil when none is left
	Result    parlay.Result
}

// NextStep decides what viewerID should do next on slip. It is pure: the
// handler passes the stored slip, members, legs, and week games plus the app
// clock, so kickoff, locking, and the deadline stay testable.
func NextStep(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	games []db.Game,
	viewerID int64,
	now time.Time,
) Next {
	games = FilterGamesForSlip(games, slip)

	next := Next{
		Result:   slip.Result,
		Deadline: firstKickoff(games, now),
	}

	member := findMember(members, viewerID)
	if member == nil {
		next.Step = StepJoin
		return next
	}

	if slip.Status == db.SlipDraft {
		next.Draft = true
		if noGamesLeft(games, now) {
			next.Step = StepClosed
		} else {
			next.Step = StepPick
		}
		return next
	}

	picked := 0
	for _, leg := range legs {
		if leg.UserID == viewerID {
			picked++
		}
	}
	if picked < slip.LegsPerMember {
		next.Need = slip.LegsPerMember - picked
	}

	if slip.Status == db.SlipGraded {
		next.Step = StepDone
		return next
	}

	if slip.Mode.IsVersus() {
		return nextVersusStep(slip, members, legs, games, viewerID, now, next)
	}

	if slip.Status == db.SlipLocked {
		next.Placed = member.PlacedAt != nil
		if legGamesStarted(legs, games, now) {
			next.Step = StepLive
		} else {
			next.Step = StepExport
		}
		return next
	}

	if picked < slip.LegsPerMember {
		if noGamesLeft(games, now) {
			next.Step = StepClosed
		} else {
			next.Step = StepPick
		}
		return next
	}

	if short := membersShort(members, legs, slip.LegsPerMember); len(short) > 0 {
		next.WaitingOn = short
		if noGamesLeft(games, now) {
			next.Step = StepClosed
		} else {
			next.Step = StepWaiting
		}
		return next
	}

	next.Step = StepFinalize
	return next
}

// Label is the short next-step summary the hub and group cards show.
func (n Next) Label() string {
	switch n.Step {
	case StepPick:
		if n.Draft {
			return "Build your slip"
		}
		if n.Need <= 0 {
			return "Adjust picks"
		}
		return fmt.Sprintf("Pick %d more", n.Need)
	case StepFinalize:
		return "Ready to finalize"
	case StepWaiting:
		return "Waiting on " + NameList(n.WaitingOn)
	case StepReady:
		return "Ready · Waiting for kickoff"
	case StepExport:
		if n.Placed {
			return "Placed"
		}
		return "Ready to place"
	case StepLive:
		return "Live"
	case StepDone:
		switch n.Result {
		case parlay.Won:
			return "Won"
		case parlay.Lost:
			return "Lost"
		case parlay.Push, parlay.Void:
			return "Push"
		default:
			return "Done"
		}
	case StepClosed:
		return "Picks are closed"
	case StepJoin:
		return "Join this slip"
	default:
		return ""
	}
}

// findMember returns the viewer's membership, or nil when they are not on the
// slip.
func findMember(members []db.SlipMember, viewerID int64) *db.SlipMember {
	for i := range members {
		if members[i].User.ID == viewerID {
			return &members[i]
		}
	}
	return nil
}

// legGamesStarted reports whether any leg on the slip references a game that is
// LIVE, FINAL, or at or past its kickoff time. Unlinked legs (nil/empty GameID
// or missing from games) are ignored.
func legGamesStarted(legs []db.Leg, games []db.Game, now time.Time) bool {
	if len(legs) == 0 || len(games) == 0 {
		return false
	}
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		game, ok := byID[*leg.GameID]
		if !ok {
			continue
		}
		if game.Status == db.GameLive || game.Status == db.GameFinal || !now.Before(game.Kickoff) {
			return true
		}
	}
	return false
}

// membersShort names the members with fewer legs than the slip requires, in
// member order.
func membersShort(members []db.SlipMember, legs []db.Leg, limit int) []string {
	counts := make(map[int64]int, len(members))
	for _, leg := range legs {
		counts[leg.UserID]++
	}
	names := make([]string, 0, len(members))
	for _, member := range members {
		if counts[member.User.ID] < limit {
			names = append(names, member.User.Name)
		}
	}
	return names
}

// nextVersusStep computes Next for a Versus slip after membership and graded
// checks. Versus members never block one another: complete valid entries wait
// in StepReady until FirstKickoff reveals and auto-locks everyone at once.
func nextVersusStep(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	games []db.Game,
	viewerID int64,
	now time.Time,
	next Next,
) Next {
	if IsVersusRevealed(slip, games, now) {
		if slip.Status == db.SlipLocked || hasValidVersusEntry(slip, members, legs) {
			next.Step = StepLive
		} else {
			next.Step = StepClosed
		}
		return next
	}

	if IsVersusEntryValid(slip, legsForUser(legs, viewerID)) {
		next.Step = StepReady
	} else {
		next.Step = StepPick
	}
	return next
}

func legsForUser(legs []db.Leg, userID int64) []db.Leg {
	var out []db.Leg
	for _, leg := range legs {
		if leg.UserID == userID {
			out = append(out, leg)
		}
	}
	return out
}

func hasValidVersusEntry(slip db.Slip, members []db.SlipMember, legs []db.Leg) bool {
	legsByUser := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
	}
	for _, member := range members {
		if IsVersusEntryValid(slip, legsByUser[member.User.ID]) {
			return true
		}
	}
	return false
}

// FilterGamesForSlip retains only games eligible for slip. Custom slips keep
// only games listed in slip.GameIDs; all other scopes delegate to
// FilterGamesByScope.
func FilterGamesForSlip(games []db.Game, slip db.Slip) []db.Game {
	if slip.SlateScope == db.SlateScopeCustom {
		if len(games) == 0 || len(slip.GameIDs) == 0 {
			return nil
		}
		allowed := make(map[string]struct{}, len(slip.GameIDs))
		for _, id := range slip.GameIDs {
			allowed[id] = struct{}{}
		}
		filtered := make([]db.Game, 0, len(slip.GameIDs))
		for _, game := range games {
			if _, ok := allowed[game.ID]; ok {
				filtered = append(filtered, game)
			}
		}
		return filtered
	}
	return FilterGamesByScope(games, slip.SlateScope)
}

// ScopeBadge returns the display label for a slip's slate scope badge.
// Custom slips render "1 Game" or "N Games".
func ScopeBadge(slip db.Slip) string {
	if slip.SlateScope == db.SlateScopeCustom {
		if len(slip.GameIDs) == 1 {
			return "1 Game"
		}
		return fmt.Sprintf("%d Games", len(slip.GameIDs))
	}
	return slip.SlateScope.Label()
}

// FilterGamesByScope retains only games that match the slip's slate scope.
func FilterGamesByScope(games []db.Game, scope db.SlateScope) []db.Game {
	if len(games) == 0 {
		return nil
	}
	filtered := make([]db.Game, 0, len(games))
	for _, game := range games {
		if scope.Matches(game.Kickoff) {
			filtered = append(filtered, game)
		}
	}
	return filtered
}

// FirstKickoff returns the earliest kickoff among the slip's scoped games,
// whether it has passed or not. This is the slip's fixed start: a reminder
// keyed to it fires once, while NextStep.Deadline rolls forward as games kick
// off. It reports false when no game belongs to the slip.
func FirstKickoff(slip db.Slip, games []db.Game) (time.Time, bool) {
	var first time.Time
	for _, game := range FilterGamesForSlip(games, slip) {
		if first.IsZero() || game.Kickoff.Before(first) {
			first = game.Kickoff
		}
	}
	return first, !first.IsZero()
}

// firstKickoff is the earliest game still ahead of now, or nil when the week
// has none left.
func firstKickoff(games []db.Game, now time.Time) *time.Time {
	var first *time.Time
	for _, game := range games {
		if !now.Before(game.Kickoff) {
			continue
		}
		when := game.Kickoff
		if first == nil || when.Before(*first) {
			first = &when
		}
	}
	return first
}

// noGamesLeft reports whether every stored game in the week has kicked off. An
// empty week is unknown rather than closed, so the pick action still leads
// somewhere.
func noGamesLeft(games []db.Game, now time.Time) bool {
	if len(games) == 0 {
		return false
	}
	for _, game := range games {
		if now.Before(game.Kickoff) {
			return false
		}
	}
	return true
}

// NameList joins names the way a sentence does: "Ben", "Ben and Sam", or
// "Ben, Sam, and Kim".
func NameList(names []string) string {
	switch len(names) {
	case 0:
		return "everyone"
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
	}
}
