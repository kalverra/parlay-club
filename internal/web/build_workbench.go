package web

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// BuildSlipOption is one selectable editable slip in the workbench picker.
type BuildSlipOption struct {
	SlipID    int64
	Name      string
	IsDraft   bool
	PickCount int
	Limit     int
	Selected  bool
	Href      string
}

func loadEditableOpenViews(
	ctx context.Context,
	store *db.Store,
	groupID, weekID, userID int64,
	now time.Time,
	weekGames []db.Game,
) ([]slips.View, error) {
	dbStart := time.Now()
	weekSlips, err := store.SlipsForWeek(ctx, groupID, weekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	if weekGames == nil {
		dbStart = time.Now()
		weekGames, err = store.GamesForWeek(ctx, weekID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
	}

	openCandidates := make([]db.Slip, 0, len(weekSlips))
	for _, s := range weekSlips {
		if s.Status == db.SlipOpen {
			openCandidates = append(openCandidates, s)
		}
	}
	if len(openCandidates) == 0 {
		return nil, nil
	}

	dbStart = time.Now()
	loaded, err := slips.LoadViews(
		ctx,
		store,
		openCandidates,
		userID,
		now,
		map[int64][]db.Game{weekID: weekGames},
	)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	editable := make([]slips.View, 0, len(loaded))
	for _, v := range loaded {
		if v.Next.Step == slips.StepPick {
			editable = append(editable, v)
		}
	}
	return editable, nil
}

func loadDraftSlipView(
	ctx context.Context,
	store *db.Store,
	groupID, weekID, userID int64,
	now time.Time,
	create bool,
) (*slips.View, error) {
	var (
		draftSlip db.Slip
		err       error
	)
	dbStart := time.Now()
	if create {
		draftSlip, err = store.FindOrCreateDraftSlip(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
	} else {
		var found bool
		draftSlip, found, err = store.DraftSlipForWeek(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil || !found {
			return nil, err
		}
	}

	dbStart = time.Now()
	dv, err := slips.LoadView(ctx, store, draftSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	return &dv, nil
}

func (h *researchHandlers) pickBuildTarget(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
	editableViews []slips.View,
	draftView *slips.View,
	requestedSlipID int64,
	forceNewDraft bool,
) *slips.View {
	if forceNewDraft {
		return draftView
	}
	if requestedSlipID > 0 {
		for i := range editableViews {
			if editableViews[i].Slip.ID == requestedSlipID {
				return &editableViews[i]
			}
		}
		if draftView != nil && draftView.Slip.ID == requestedSlipID {
			return draftView
		}
		if rv := h.loadRequestedSlipView(ctx, groupID, weekID, userID, now, requestedSlipID); rv != nil {
			return rv
		}
	}
	if len(editableViews) > 0 {
		return &editableViews[0]
	}
	return draftView
}

func (h *researchHandlers) loadRequestedSlipView(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
	requestedSlipID int64,
) *slips.View {
	dbStart := time.Now()
	reqSlip, err := h.deps.Store.SlipByID(ctx, requestedSlipID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil || reqSlip.GroupID != groupID || reqSlip.WeekID != weekID || !reqSlip.Status.IsEditable() {
		return nil
	}
	if reqSlip.Status == db.SlipDraft && reqSlip.Name != db.DraftSlipName(userID) {
		return nil
	}
	dbStart = time.Now()
	rv, err := slips.LoadView(ctx, h.deps.Store, reqSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil || rv.Next.Step == slips.StepJoin {
		return nil
	}
	return &rv
}

func buildSlipOptions(editable []slips.View, draft *slips.View, active slips.View) []BuildSlipOption {
	activeID := active.Slip.ID
	capLen := len(editable) + 1
	if draft != nil {
		capLen++
	}
	options := make([]BuildSlipOption, 0, capLen)
	foundActive := false
	for _, v := range editable {
		selected := v.Slip.ID == activeID
		if selected {
			foundActive = true
		}
		options = append(options, BuildSlipOption{
			SlipID:    v.Slip.ID,
			Name:      v.Slip.Name,
			IsDraft:   false,
			PickCount: len(v.Mine),
			Limit:     pickLegLimit(v.Slip),
			Selected:  selected,
			Href:      buildSlipSwitchHref(v.Slip.ID),
		})
	}
	if draft != nil {
		selected := draft.Slip.ID == activeID
		if selected {
			foundActive = true
		}
		options = append(options, BuildSlipOption{
			SlipID:    draft.Slip.ID,
			Name:      "Draft slip",
			IsDraft:   true,
			PickCount: len(draft.Mine),
			Limit:     pickLegLimit(draft.Slip),
			Selected:  selected,
			Href:      buildSlipSwitchHref(draft.Slip.ID),
		})
	}
	if !foundActive && activeID > 0 {
		isDraft := active.Slip.Status == db.SlipDraft
		name := active.Slip.Name
		if isDraft {
			name = "Draft slip"
		}
		options = append(options, BuildSlipOption{
			SlipID:    activeID,
			Name:      name,
			IsDraft:   isDraft,
			PickCount: len(active.Mine),
			Limit:     pickLegLimit(active.Slip),
			Selected:  true,
			Href:      buildSlipSwitchHref(activeID),
		})
	}
	return options
}

func buildSlipSwitchHref(slipID int64) string {
	u := url.Values{}
	u.Set("slip_id", strconv.FormatInt(slipID, 10))
	return "/build?" + u.Encode()
}

func parsePositiveInt64(raw string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}
