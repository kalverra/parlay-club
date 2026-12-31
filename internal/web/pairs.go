package web

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/slips"
)

// SlipPairsView is the lazy-loaded readout that shows how same-game pairs on
// one ticket moved together in past games.
type SlipPairsView struct {
	From      string
	Top       []PairReadoutRow
	Rest      []PairReadoutRow
	EmptyLine string
	RestLabel string
	Note      string
	HasLinked bool
}

// PairReadoutRow is one pair's sentence, with its leg names and its sample and
// heading when the pair shows a clear link.
type PairReadoutRow struct {
	State     string
	Direction string // "up", "down", or ""
	Legs      string
	Heading   string
	Body      string
	Sample    string
}

// pairs serves GET /slips/{id}/pairs as a lazy fragment after the slip page.
// It answers an empty body when there is nothing measured to show, which lets
// hx-swap="outerHTML" remove the slot.
func (h *slipHandlers) pairs(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if slip.Status != db.SlipOpen && slip.Status != db.SlipLocked {
		h.emptyPairs(w)
		return
	}
	now := h.deps.now()
	loaded, err := slips.LoadView(r.Context(), h.deps.Store, slip, user.ID, now)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if loaded.LiveMode {
		h.emptyPairs(w)
		return
	}
	legs := loaded.Visible
	if slip.Mode.IsVersus() {
		legs = loaded.Mine
	}
	if !hasSameGameCountingLegs(legs) {
		h.emptyPairs(w)
		return
	}

	snap, ok, err := h.deps.EvalCache.Get(r.Context())
	if err != nil {
		h.deps.Logger.Warn().Err(err).Int64("slip_id", slip.ID).Msg("slip pairs report cache get failed")
		h.emptyPairs(w)
		return
	}
	if !ok || snap == nil || len(snap.Report.PairDiscovery.Estimates) == 0 {
		h.emptyPairs(w)
		return
	}

	names := make(map[int64]string, len(loaded.Members))
	for _, member := range loaded.Members {
		names[member.User.ID] = member.User.Name
	}
	counting := make([]db.Leg, 0, len(legs))
	labels := make(map[int64]string, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		counting = append(counting, leg)
		labels[leg.ID] = pairLegLabel(leg)
	}

	reviewed := analyzer.ReviewSlipFromStore(
		r.Context(), h.deps.Store, now, slip.WeekID, loaded.Games, counting, names,
	)
	chances := make(map[int64]float64, len(reviewed.Review.Legs))
	for _, report := range reviewed.Review.Legs {
		chances[report.LegID] = report.Hit.Prob
	}
	reviewedByID := make(map[int64]analyzer.Leg, len(reviewed.Legs))
	for _, leg := range reviewed.Legs {
		reviewedByID[leg.ID] = leg
	}
	pairLegs := make([]eval.PairLeg, 0, len(counting))
	for _, leg := range counting {
		analyzerLeg, exists := reviewedByID[leg.ID]
		if !exists {
			analyzerLeg = analyzer.LegFromDB(leg, names[leg.UserID])
		}
		pairLegs = append(pairLegs, eval.PairLeg{
			Leg:    analyzerLeg,
			Chance: chances[leg.ID],
			Alt:    leg.IsAlt,
		})
	}

	reads := eval.ReadPairs(pairLegs, loaded.Games, snap.Report.PairDiscovery.Estimates)
	if len(reads) == 0 {
		h.emptyPairs(w)
		return
	}
	h.renderPartialCtx(
		r.Context(),
		w,
		"slip-pairs",
		buildSlipPairsView(reads, labels, slipPageFrom(slip.ID, "")),
	)
}

func (h *slipHandlers) emptyPairs(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
}

// buildSlipPairsView turns raw pair reads into the card's copy, strongest
// linked pairs first, with the rest behind one details toggle.
func buildSlipPairsView(
	reads []eval.PairRead,
	labels map[int64]string,
	from string,
) SlipPairsView {
	view := SlipPairsView{From: from}
	if len(reads) == 0 {
		return view
	}

	linked := make([]int, 0, len(reads))
	allNotMeasured := true
	for i, read := range reads {
		if read.State == eval.PairLinked {
			linked = append(linked, i)
		}
		if read.State != eval.PairNotMeasured {
			allNotMeasured = false
		}
	}

	topIdx := linked
	if len(linked) > 3 {
		topIdx = append([]int(nil), linked[:3]...)
		hasUp, hasDown := false, false
		for _, idx := range topIdx {
			if pairReadDirection(reads[idx]) == "up" {
				hasUp = true
			} else {
				hasDown = true
			}
		}
		if !hasUp || !hasDown {
			want := "up"
			if hasUp {
				want = "down"
			}
			for _, idx := range linked[3:] {
				if pairReadDirection(reads[idx]) == want {
					topIdx[2] = idx
					break
				}
			}
		}
	}

	topSet := make(map[int]bool, len(topIdx))
	for _, idx := range topIdx {
		topSet[idx] = true
		view.Top = append(view.Top, pairReadoutRow(reads[idx], labels))
	}
	for i, read := range reads {
		if topSet[i] {
			continue
		}
		view.Rest = append(view.Rest, pairReadoutRow(read, labels))
	}
	if len(view.Rest) > 0 {
		if len(reads) == 1 {
			view.RestLabel = fmt.Sprintf("All %d pair", len(reads))
		} else {
			view.RestLabel = fmt.Sprintf("All %d pairs", len(reads))
		}
	}
	view.HasLinked = len(linked) > 0
	if !view.HasLinked {
		if allNotMeasured {
			view.EmptyLine = "We haven't seen enough pairs like these to say."
		} else {
			view.EmptyLine = "No strong links between these legs in past games."
		}
	}

	note := "These are averages from past games, not this pair's own chance. " +
		"Your ticket's chance and price still just multiply the legs."
	hasUpPair, hasDownPair := false, false
	for _, idx := range linked {
		if pairReadDirection(reads[idx]) == "up" {
			hasUpPair = true
		} else {
			hasDownPair = true
		}
	}
	if hasUpPair {
		note += " Books usually pay less when legs move together."
	}
	if hasDownPair {
		note += " Legs that pull apart make a ticket a longer shot than its chance says."
	}
	view.Note = note
	return view
}

func pairReadoutRow(read eval.PairRead, labels map[int64]string) PairReadoutRow {
	labelA := pairLabelFor(labels, read.A)
	labelB := pairLabelFor(labels, read.B)
	legs := labelA + " + " + labelB
	switch read.State {
	case eval.PairLinked:
		direction := pairReadDirection(read)
		heading := "Move together."
		if direction == "down" {
			heading = "Pull apart."
		}
		return PairReadoutRow{
			State:     string(read.State),
			Direction: direction,
			Legs:      legs,
			Heading:   heading,
			Body: fmt.Sprintf(
				"Pairs like this landed together %s of the time. Multiplying says %d%%.",
				pairJointPhrase(read),
				wholePct(read.ExpectedPct),
			),
			Sample: fmt.Sprintf(
				"From %s pairs in %s past games.",
				formatPairCount(read.Pairs),
				formatPairCount(read.Games),
			),
		}
	case eval.PairNoLink:
		return PairReadoutRow{
			State: string(read.State),
			Legs:  legs,
			Body:  fmt.Sprintf("No clear link in past games: %s.", legs),
		}
	default:
		return PairReadoutRow{
			State: string(read.State),
			Legs:  legs,
			Body:  fmt.Sprintf("Not enough past games like this to say: %s.", legs),
		}
	}
}

func pairReadDirection(read eval.PairRead) string {
	if read.ObservedPct >= read.ExpectedPct {
		return "up"
	}
	return "down"
}

func pairJointPhrase(read eval.PairRead) string {
	halfWidth := (read.HighPct - read.LowPct) / 2
	if halfWidth <= 3 {
		return fmt.Sprintf("about %d%%", wholePct(read.ObservedPct))
	}
	return fmt.Sprintf("%d%% to %d%%", wholePct(read.LowPct), wholePct(read.HighPct))
}

func wholePct(value float64) int {
	return int(math.Round(value))
}

func pairLabelFor(labels map[int64]string, legID int64) string {
	if label := strings.TrimSpace(labels[legID]); label != "" {
		return label
	}
	return fmt.Sprintf("Leg %d", legID)
}

func pairLegLabel(leg db.Leg) string {
	if selection := strings.TrimSpace(leg.Selection); selection != "" {
		return selection
	}
	return db.BuildLegSelection(
		leg.MarketType,
		db.StringValue(leg.Team),
		db.StringValue(leg.PlayerName),
		db.StringValue(leg.Side),
		leg.Line,
	)
}

func formatPairCount(n int) string {
	raw := strconv.Itoa(n)
	if n < 1000 {
		return raw
	}
	var out strings.Builder
	for i, r := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(r)
	}
	return out.String()
}
