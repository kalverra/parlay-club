package slips

import (
	"context"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// ViewStore is the slice of storage the viewer-facing loads need. *db.Store
// implements it.
type ViewStore interface {
	GamesForWeek(ctx context.Context, weekID int64) ([]db.Game, error)
	GamesForWeeks(ctx context.Context, weekIDs []int64) ([]db.Game, error)
	LegsForSlip(ctx context.Context, slipID int64) ([]db.Leg, error)
	LegsForSlips(ctx context.Context, slipIDs []int64) (map[int64][]db.Leg, error)
	SlipMembers(ctx context.Context, slipID int64) ([]db.SlipMember, error)
	LegPlacementSnapshotsForSlipUser(
		ctx context.Context,
		slipID, userID int64,
	) (map[int64]db.LegPlacementSnapshot, error)
}

var _ ViewStore = (*db.Store)(nil)

// GameLoad says when LoadPicks should load a slip's week games.
type GameLoad int

// The ways a viewer load can decide whether to read week games.
const (
	// GamesNever skips week games. An open Versus slip then stays hidden.
	GamesNever GameLoad = iota
	// GamesForReveal loads week games only for an open Versus slip.
	GamesForReveal
	// GamesWithLegs loads week games for a Versus slip or an open slip with legs.
	GamesWithLegs
	// GamesAlways loads week games for every slip.
	GamesAlways
)

// Picks is what one viewer may see of a slip's legs at one moment.
type Picks struct {
	Slip             db.Slip
	WeekGames, Games []db.Game // Games is the slip's scope; both nil when not loaded
	Visible, Mine    []db.Leg
	LegCount         int // every member's legs, as a number only
	Revealed         bool
}

// MemberState is one member's public state: their membership row plus how many
// legs they have and whether their entry is valid. It never carries legs, so
// opponent picks stay inside this package.
type MemberState struct {
	db.SlipMember
	LegCount   int
	EntryValid bool
}

// View adds member state and the next step to Picks.
type View struct {
	Picks
	Members  []MemberState
	Next     Next
	LiveMode bool
	// PlacementSnapshots is viewerID's own placed quote per leg. It is nil
	// for a signed-out viewer, so public share pages never see placement data.
	PlacementSnapshots map[int64]db.LegPlacementSnapshot
}

// LegVisible reports whether viewerID may see leg on slip at now. A leg from
// another slip is never visible. On an open Versus slip, a non-owner sees no
// leg until the reveal time; a missing week game leaves the slip hidden.
func LegVisible(
	ctx context.Context,
	s ViewStore,
	slip db.Slip,
	leg db.Leg,
	viewerID int64,
	now time.Time,
) (bool, error) {
	if leg.SlipID != slip.ID {
		return false, nil
	}
	if !revealPending(slip) {
		return true, nil
	}
	if viewerID > 0 && leg.UserID == viewerID {
		return true, nil
	}
	games, err := s.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return false, fmt.Errorf("load week %d games for slip %d: %w", slip.WeekID, slip.ID, err)
	}
	return IsVersusRevealed(slip, games, now), nil
}

// LoadPicks loads slip's legs and, per g, its week games, then narrows both to
// what viewerID may see at now. Raw opponent legs never leave this package.
func LoadPicks(
	ctx context.Context,
	s ViewStore,
	slip db.Slip,
	viewerID int64,
	now time.Time,
	g GameLoad,
) (Picks, error) {
	picks, _, err := loadPicks(ctx, s, slip, viewerID, now, g)
	return picks, err
}

func loadPicks(
	ctx context.Context,
	s ViewStore,
	slip db.Slip,
	viewerID int64,
	now time.Time,
	g GameLoad,
) (Picks, []db.Leg, error) {
	legs, err := s.LegsForSlip(ctx, slip.ID)
	if err != nil {
		return Picks{}, nil, fmt.Errorf("load legs for slip %d: %w", slip.ID, err)
	}
	var weekGames []db.Game
	loaded := gamesRequested(g, slip, len(legs))
	if loaded {
		weekGames, err = s.GamesForWeek(ctx, slip.WeekID)
		if err != nil {
			return Picks{}, nil, fmt.Errorf("load week %d games for slip %d: %w", slip.WeekID, slip.ID, err)
		}
	}
	return buildPicks(slip, legs, weekGames, loaded, viewerID, now), legs, nil
}

func gamesRequested(g GameLoad, slip db.Slip, legCount int) bool {
	switch g {
	case GamesAlways:
		return true
	case GamesForReveal:
		return revealPending(slip)
	case GamesWithLegs:
		return slip.Mode.IsVersus() || (slip.Status == db.SlipOpen && legCount > 0)
	default:
		return false
	}
}

func buildPicks(
	slip db.Slip,
	legs []db.Leg,
	weekGames []db.Game,
	gamesLoaded bool,
	viewerID int64,
	now time.Time,
) Picks {
	picks := Picks{
		Slip:     slip,
		LegCount: len(legs),
		Mine:     legsForViewer(legs, viewerID),
	}
	if gamesLoaded {
		picks.WeekGames = weekGames
		picks.Games = FilterGamesForSlip(weekGames, slip)
	}
	picks.Revealed = IsVersusRevealed(slip, picks.WeekGames, now)
	picks.Visible = visibleLegsForViewer(slip, legs, picks.WeekGames, viewerID, now)
	return picks
}

func legsForViewer(legs []db.Leg, viewerID int64) []db.Leg {
	if viewerID <= 0 {
		return nil
	}
	return legsForUser(legs, viewerID)
}

// LoadView loads every game and member for one slip and returns what viewerID
// may see at now.
func LoadView(
	ctx context.Context,
	s ViewStore,
	slip db.Slip,
	viewerID int64,
	now time.Time,
) (View, error) {
	picks, legs, err := loadPicks(ctx, s, slip, viewerID, now, GamesAlways)
	if err != nil {
		return View{}, err
	}
	members, err := s.SlipMembers(ctx, slip.ID)
	if err != nil {
		return View{}, fmt.Errorf("load members for slip %d: %w", slip.ID, err)
	}
	snapshots, err := loadViewerPlacementSnapshots(ctx, s, slip.ID, viewerID)
	if err != nil {
		return View{}, err
	}
	view := buildView(slip, picks, legs, members, viewerID, now)
	view.PlacementSnapshots = snapshots
	return view, nil
}

// LoadViews loads the shared pieces for all slips in one pass and returns one
// viewer's View for each slip in order. games is keyed by week; a nil map
// loads the needed weeks' games.
func LoadViews(
	ctx context.Context,
	s ViewStore,
	all []db.Slip,
	viewerID int64,
	now time.Time,
	games map[int64][]db.Game,
) ([]View, error) {
	if len(all) == 0 {
		return []View{}, nil
	}
	slipIDs := make([]int64, len(all))
	for i, slip := range all {
		slipIDs[i] = slip.ID
	}
	legsBySlip, err := s.LegsForSlips(ctx, slipIDs)
	if err != nil {
		return nil, fmt.Errorf("load legs for %d slips: %w", len(all), err)
	}
	gamesByWeek := games
	if gamesByWeek == nil {
		weekIDs := make([]int64, len(all))
		for i, slip := range all {
			weekIDs[i] = slip.WeekID
		}
		weekGames, err := s.GamesForWeeks(ctx, weekIDs)
		if err != nil {
			return nil, fmt.Errorf("load games for %d slips: %w", len(all), err)
		}
		gamesByWeek = make(map[int64][]db.Game, len(weekIDs))
		for _, game := range weekGames {
			gamesByWeek[game.WeekID] = append(gamesByWeek[game.WeekID], game)
		}
	}
	views := make([]View, 0, len(all))
	for _, slip := range all {
		members, err := s.SlipMembers(ctx, slip.ID)
		if err != nil {
			return nil, fmt.Errorf("load members for slip %d: %w", slip.ID, err)
		}
		legs := legsBySlip[slip.ID]
		picks := buildPicks(slip, legs, gamesByWeek[slip.WeekID], true, viewerID, now)
		views = append(views, buildView(slip, picks, legs, members, viewerID, now))
	}
	return views, nil
}

func buildView(
	slip db.Slip,
	picks Picks,
	legs []db.Leg,
	members []db.SlipMember,
	viewerID int64,
	now time.Time,
) View {
	next := NextStep(slip, members, legs, picks.Games, viewerID, now)
	return View{
		Picks:    picks,
		Members:  buildMemberStates(slip, members, legs),
		Next:     next,
		LiveMode: LiveMode(slip, members, legs, picks.Games, picks.WeekGames, next, viewerID > 0, now),
	}
}

func buildMemberStates(slip db.Slip, members []db.SlipMember, legs []db.Leg) []MemberState {
	legsByUser := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
	}
	states := make([]MemberState, len(members))
	for i, member := range members {
		mLegs := legsByUser[member.User.ID]
		states[i] = MemberState{
			SlipMember: member,
			LegCount:   len(mLegs),
			EntryValid: IsVersusEntryValid(slip, mLegs),
		}
	}
	return states
}

// LiveMode reports whether slip should render in its live view at now. It
// checks the viewer's next step, an active game on a graded slip, and the
// signed-out locked case that reads the first member's step.
func LiveMode(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	games, allWeekGames []db.Game,
	next Next,
	hasUser bool,
	now time.Time,
) bool {
	if next.Step == StepLive {
		return true
	}
	if slip.Status == db.SlipGraded && hasActiveGames(legs, allWeekGames, now) {
		return true
	}
	if !hasUser && slip.Status == db.SlipLocked && len(members) > 0 {
		return NextStep(slip, members, legs, games, members[0].User.ID, now).Step == StepLive
	}
	return false
}

// hasActiveGames reports whether any leg's game is LIVE, or SCHEDULED while
// another leg's game has already started (LIVE, FINAL, or at/past kickoff).
func hasActiveGames(legs []db.Leg, games []db.Game, now time.Time) bool {
	if len(legs) == 0 || len(games) == 0 {
		return false
	}
	byID := make(map[string]db.Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	var hasScheduled, anyStarted bool
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		g, ok := byID[*leg.GameID]
		if !ok {
			continue
		}
		if g.Status == db.GameLive {
			return true
		}
		switch g.Status {
		case db.GameScheduled:
			hasScheduled = true
			if !now.Before(g.Kickoff) {
				anyStarted = true
			}
		case db.GameFinal:
			anyStarted = true
		}
	}
	return hasScheduled && anyStarted
}
