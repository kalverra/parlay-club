package slips

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// AddTargetKind says whether an add target is a shared slip or the viewer's
// private draft.
type AddTargetKind string

// The places a leg can be added from a chooser or research page.
const (
	AddTargetSlip  AddTargetKind = "slip"
	AddTargetDraft AddTargetKind = "draft"
)

// AddTargetsReason says why a read found no place to add a leg.
type AddTargetsReason string

// The reasons an add-target read can come back empty.
const (
	AddTargetsReasonNone      AddTargetsReason = ""
	AddTargetsReasonKickedOff AddTargetsReason = "kicked_off"
	AddTargetsReasonDraftFull AddTargetsReason = "draft_full"
)

// AddTarget is one ordered place the viewer can add a leg.
type AddTarget struct {
	Kind    AddTargetKind
	SlipID  int64  // 0 for a draft that does not exist yet
	Name    string // slip name; empty for a draft that does not exist yet
	Summary string // "2/4 picked", or "3 picks"
	PostURL string // "/slips/{id}/legs" or "/slips/draft/legs"
}

// AddTargets is the ordered set of add targets for one leg plus the reason
// when there are none.
type AddTargets struct {
	Targets []AddTarget
	Reason  AddTargetsReason
}

// AddTargetsLeg carries the candidate leg's Hit chance when available so a
// per-leg Versus slip that would reject it is not offered as a target.
type AddTargetsLeg struct {
	HitPct    int
	HasHitPct bool
}

// AddTargetsRequest names the viewer, group, game, and optional slip to
// consider when answering where a leg can go.
type AddTargetsRequest struct {
	ViewerID, GroupID int64
	Game              db.Game
	RequestedSlipID   int64
	Now               time.Time
	Leg               *AddTargetsLeg
}

// AddTargetsStore is the slice of storage LoadAddTargets reads. *db.Store
// implements it.
type AddTargetsStore interface {
	ViewStore
	SlipByID(ctx context.Context, id int64) (db.Slip, error)
	IsMember(ctx context.Context, groupID, userID int64) (bool, error)
	SlipsForWeek(ctx context.Context, groupID, weekID int64) ([]db.Slip, error)
	DraftSlipForWeek(ctx context.Context, groupID, weekID, userID int64) (db.Slip, bool, error)
}

var _ AddTargetsStore = (*db.Store)(nil)

// LoadAddTargets returns the ordered targets for adding a leg to the viewer's
// slips: the requested slip first when eligible, then the group's other open
// slips in the pick step, then the viewer's own draft. It only reads; it never
// creates a draft.
func LoadAddTargets(
	ctx context.Context,
	store AddTargetsStore,
	req AddTargetsRequest,
) (AddTargets, error) {
	if !req.Now.Before(req.Game.Kickoff) {
		return AddTargets{Reason: AddTargetsReasonKickedOff}, nil
	}

	var out AddTargets
	seen := make(map[int64]bool)

	if req.RequestedSlipID > 0 {
		slip, err := store.SlipByID(ctx, req.RequestedSlipID)
		if err != nil && !errors.Is(err, db.ErrSlipNotFound) {
			return AddTargets{}, fmt.Errorf("load requested slip %d: %w", req.RequestedSlipID, err)
		}
		if err == nil {
			eligible, view, err := requestedSlipEligible(ctx, store, req, slip)
			if err != nil {
				return AddTargets{}, err
			}
			if eligible && slip.Status != db.SlipDraft {
				out.Targets = append(out.Targets, slipAddTarget(view))
				seen[slip.ID] = true
			}
		}
	}

	weekSlips, err := store.SlipsForWeek(ctx, req.GroupID, req.Game.WeekID)
	if err != nil {
		return AddTargets{}, fmt.Errorf("list slips for group %d week %d: %w", req.GroupID, req.Game.WeekID, err)
	}
	candidates := make([]db.Slip, 0, len(weekSlips))
	for _, slip := range weekSlips {
		if slip.Status != db.SlipOpen || seen[slip.ID] {
			continue
		}
		if !addTargetAllowsLeg(slip, req.Leg) {
			continue
		}
		if len(FilterGamesForSlip([]db.Game{req.Game}, slip)) == 0 {
			continue
		}
		candidates = append(candidates, slip)
	}
	if len(candidates) > 0 {
		weekGames, err := store.GamesForWeek(ctx, req.Game.WeekID)
		if err != nil {
			return AddTargets{}, fmt.Errorf("load games for week %d: %w", req.Game.WeekID, err)
		}
		loaded, err := LoadViews(
			ctx,
			store,
			candidates,
			req.ViewerID,
			req.Now,
			map[int64][]db.Game{req.Game.WeekID: weekGames},
		)
		if err != nil {
			return AddTargets{}, err
		}
		for _, view := range loaded {
			// A Versus slip closes at its first kickoff, which may be another game.
			if view.Next.Step != StepPick {
				continue
			}
			out.Targets = append(out.Targets, slipAddTarget(view))
		}
	}

	draftFull := false
	if req.ViewerID > 0 && req.GroupID > 0 {
		draft, found, err := store.DraftSlipForWeek(ctx, req.GroupID, req.Game.WeekID, req.ViewerID)
		if err != nil {
			return AddTargets{}, fmt.Errorf("load draft slip for viewer %d: %w", req.ViewerID, err)
		}
		if found {
			picks, err := LoadPicks(ctx, store, draft, req.ViewerID, req.Now, GamesNever)
			if err != nil {
				return AddTargets{}, err
			}
			if len(picks.Mine) < MaxDraftLegs {
				out.Targets = append(out.Targets, AddTarget{
					Kind:    AddTargetDraft,
					SlipID:  draft.ID,
					Name:    draft.Name,
					Summary: draftPickSummary(len(picks.Mine)),
					PostURL: "/slips/draft/legs",
				})
			} else {
				draftFull = true
			}
		} else {
			out.Targets = append(out.Targets, AddTarget{
				Kind:    AddTargetDraft,
				SlipID:  0,
				Name:    "",
				Summary: "",
				PostURL: "/slips/draft/legs",
			})
		}
	}

	if len(out.Targets) == 0 && draftFull {
		out.Reason = AddTargetsReasonDraftFull
	}
	return out, nil
}

func requestedSlipEligible(
	ctx context.Context,
	store AddTargetsStore,
	req AddTargetsRequest,
	slip db.Slip,
) (bool, View, error) {
	if slip.GroupID != req.GroupID || slip.WeekID != req.Game.WeekID {
		return false, View{}, nil
	}
	member, err := store.IsMember(ctx, slip.GroupID, req.ViewerID)
	if err != nil {
		return false, View{}, fmt.Errorf("check group membership for slip %d: %w", slip.ID, err)
	}
	if !member {
		return false, View{}, nil
	}
	switch slip.Status {
	case db.SlipOpen:
	case db.SlipDraft:
		if slip.Name != db.DraftSlipName(req.ViewerID) {
			return false, View{}, nil
		}
	default:
		return false, View{}, nil
	}
	if !addTargetAllowsLeg(slip, req.Leg) {
		return false, View{}, nil
	}
	if len(FilterGamesForSlip([]db.Game{req.Game}, slip)) == 0 {
		return false, View{}, nil
	}
	view, err := LoadView(ctx, store, slip, req.ViewerID, req.Now)
	if err != nil {
		return false, View{}, err
	}
	if view.Next.Step != StepPick {
		return false, View{}, nil
	}
	return true, view, nil
}

func slipAddTarget(view View) AddTarget {
	return AddTarget{
		Kind:    AddTargetSlip,
		SlipID:  view.Slip.ID,
		Name:    view.Slip.Name,
		Summary: fmt.Sprintf("%d/%d picked", len(view.Mine), view.Slip.LegsPerMember),
		PostURL: fmt.Sprintf("/slips/%d/legs", view.Slip.ID),
	}
}

// addTargetAllowsLeg keeps per-leg Versus slips whose bounds reject the
// candidate leg out of the offered targets. Slips with no per-leg bounds, and
// callers that pass no leg, are unaffected.
func addTargetAllowsLeg(slip db.Slip, leg *AddTargetsLeg) bool {
	if leg == nil || !slip.Mode.IsVersus() || slip.Rules.ChanceRule != db.ChanceRulePerLeg {
		return true
	}
	if !leg.HasHitPct {
		return false
	}
	return PctInBounds(leg.HitPct, slip.Rules)
}

func draftPickSummary(n int) string {
	if n == 1 {
		return "1 pick"
	}
	return fmt.Sprintf("%d picks", n)
}
