package web

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

// LockedGameGroup groups a pre-kickoff locked slip's legs by game in kickoff order.
type LockedGameGroup struct {
	GameID       string // "" for unlinked OTHER legs
	Matchup      string // e.g. "IND @ PHI" or "Other legs"
	AwayTeam     string
	HomeTeam     string
	AwayLogo     string
	HomeLogo     string
	KickoffISO   string // RFC3339 UTC for <time> formatting
	KickoffLabel string // e.g. "Sun 1:00 PM UTC"
	Legs         []LegView
}

// LiveGameGroup groups a Live-mode slip's legs under their game card, sorted
// by live urgency and kickoff time.
type LiveGameGroup struct {
	GameID          string // "" for unlinked OTHER legs
	Matchup         string // e.g. "BUF @ MIA" or "Other legs"
	AwayTeam        string
	HomeTeam        string
	AwayLogo        string
	HomeLogo        string
	ScoreLabel      string // e.g. "21 - 17" (empty when SCHEDULED)
	Status          string // "LIVE", "SCHEDULED", "FINAL", "UNLINKED"
	ClockLabel      string // "Q3 8:42", "Halftime", "Final", or ""
	Situation       string // e.g. "DAL · 2nd & 9 at HOU 44" (only when LIVE)
	KickoffISO      string // RFC3339 for <time> formatting
	KickoffLabel    string
	GameProgressPct int // 0..100
	Quarters        []GameQuarterView
	NotablePlays    []NotablePlayView // most recent first
	Legs            []LegView
}

// GameQuarterView represents one quarter (or OT) section of a game's progress bar.
type GameQuarterView struct {
	Label   string // "Q1", "Q2", "Q3", "Q4", "OT"
	FillPct int    // 0..100 fill width within this section
}

// NotablePlayImpactView describes how a notable play affects one parlay leg.
type NotablePlayImpactView struct {
	Selection  string
	Sentiment  string // "helps", "hurts", "neutral"
	Summary    string
	DotClass   string
	BadgeClass string
}

// NotablePlayView is one notable play for a live or final game card.
type NotablePlayView struct {
	ID                  string
	ClockLabel          string
	GamePct             int // 0..100 position along the 4-quarter timeline
	Text                string
	TeamAbbrev          string
	ScoringPlay         bool
	Turnover            bool
	Sentiment           string // "helps", "hurts", "mixed", "neutral"
	SentimentLabel      string
	SentimentBadgeClass string
	DotClass            string
	TextClass           string
	Impacts             []NotablePlayImpactView
}

// BarSegmentView is one segment of a segmented progress bar.
type BarSegmentView struct {
	FillPct  int
	BarClass string
	Tone     string
}

// SlipLiveView summarizes live or settled parlay progress for the slip panel.
type SlipLiveView struct {
	Show           bool
	State          string
	ProgressPct    int
	BarClass       string
	BadgeClass     string
	StatusLabel    string
	Summary        string
	LiveChance     string
	PreGameChance  string
	ProbDelta      string
	ProbTrend      string
	ScheduledCount int
	Segments       []BarSegmentView
	Chart          SlipChartView
}

// SlipChartView holds precomputed SVG coordinates and overlay options for the
// slip hit-chance chart.
type SlipChartView struct {
	Show              bool
	AutoMaxPct        int
	MidAutoY          float64
	MidAutoLabel      string
	PreGameAutoY      float64
	PreGameAutoLabelY float64
	PreGameFullY      float64
	PreGameFullLabelY float64
	PreGameLabel      string
	IsLive            bool
	SlipPathAuto      string
	SlipAreaAuto      string
	SlipEndAutoX      float64
	SlipEndAutoY      float64
	SlipPathFull      string
	SlipEndFullX      float64
	SlipEndFullY      float64
	WindowBreaks      []progress.ChartBreak
	StartLabel        string
	EndLabel          string
	StrokeClass       string
	Markers           []ChartMarkerView
	ScrubPointsJSON   string
	LegOverlays       []LegOverlayView
}

// ChartMarkerView holds precomputed SVG coordinates and styling for one
// settlement or major probability-swing marker on the slip hero chart.
type ChartMarkerView struct {
	X           float64
	AutoY       float64
	FullY       float64
	Tone        string
	StrokeClass string
	Kind        string
	Label       string
	DeltaLabel  string
}

// LegOverlayView holds one leg's 0-100% overlay curve and chip metadata.
type LegOverlayView struct {
	LegID           int64
	Label           string
	ShortLabel      string
	Tone            string
	StrokeClass     string
	CurrentChance   string
	PreGameFullY    float64
	PathFull        string
	EndFullX        float64
	EndFullY        float64
	ScrubPointsJSON string
}

// LegLiveView summarizes live or settled progress for one leg row.
type LegLiveView struct {
	State           string
	ProgressPct     int
	GameProgressPct int
	BarClass        string
	StatLabel       string
	PlayerStatLine  string
	ClockLabel      string
	LiveChance      string
	PreGameChance   string
	ProbDelta       string
	ProbTrend       string
	Tone            string
	Segments        []BarSegmentView
	Sparkline       LegSparklineView
}

// LegSparklineView holds precomputed 56x18 SVG geometry for one leg's inline
// hit-chance sparkline.
type LegSparklineView struct {
	Show        bool
	Path        string
	BaseY       float64
	EndX        float64
	EndY        float64
	Tone        string
	StrokeClass string
}

// slipLiveGames groups the slip's legs by live game and stamps when the live
// data last refreshed.
func (h *slipHandlers) slipLiveGames(
	ctx context.Context,
	legs []db.Leg,
	weekGames []db.Game,
	media legMediaIndex,
	legsByUser map[int64][]LegView,
	legProgs map[int64]progress.LegProgress,
) ([]LiveGameGroup, string, string, error) {
	legViewByID := flattenLegViews(legsByUser, len(legs))
	liveGames := buildLiveGames(legs, weekGames, media, legViewByID, legProgs)
	liveStart := time.Now()
	updatedISO, updatedLabel, err := h.liveUpdatedStamp(ctx, legs)
	if err != nil {
		return nil, "", "", err
	}
	AddDBTiming(ctx, time.Since(liveStart))
	return liveGames, updatedISO, updatedLabel, nil
}

// lockedNextKickoff returns the kickoff a pre-live locked slip should wake for.
// A live slip already has its stream on the live window, and every other status
// leaves the plain page-level stream in charge.
func lockedNextKickoff(slip db.Slip, games []db.Game, now time.Time, liveMode bool) string {
	if slip.Status != db.SlipLocked || liveMode {
		return ""
	}
	return nextScheduledKickoff(games, now)
}

// nextScheduledKickoff returns the earliest kickoff still ahead for the slip's
// games, or empty when none is left.
func nextScheduledKickoff(games []db.Game, now time.Time) string {
	var next time.Time
	for _, game := range games {
		if game.Status != db.GameScheduled || !game.Kickoff.After(now) {
			continue
		}
		if next.IsZero() || game.Kickoff.Before(next) {
			next = game.Kickoff
		}
	}
	if next.IsZero() {
		return ""
	}
	return next.UTC().Format(time.RFC3339)
}

// slipLiveURL returns the SSE endpoint for non-graded slips and empty once
// a slip is settled so clients do not hold open streams on finished weeks.
func slipLiveURL(slip db.Slip) string {
	if slip.Status == db.SlipGraded {
		return ""
	}
	return fmt.Sprintf("/slips/%d/events", slip.ID)
}

// pickLiveURL is the pick board's SSE endpoint. An open or draft slip adds mode=pick so
// the server runs the pre-game odds tick only where lines can still change.
func pickLiveURL(slip db.Slip) string {
	liveURL := slipLiveURL(slip)
	if liveURL == "" || !slip.Status.IsEditable() {
		return liveURL
	}
	return liveURL + "?mode=pick"
}

func slipLiveView(sp progress.SlipProgress, liveMode bool) SlipLiveView {
	if !sp.Show && !liveMode {
		return SlipLiveView{}
	}
	return SlipLiveView{
		Show:           true,
		State:          string(sp.State),
		ProgressPct:    roundPct(sp.ProgressPct),
		BarClass:       progressBarClass(sp.Tone),
		BadgeClass:     slipLiveBadgeClass(sp.State, sp.Tone),
		StatusLabel:    slipLiveStatusLabel(sp.State),
		Summary:        sp.Summary,
		LiveChance:     formatLiveChance(sp.State, sp.LiveProb),
		PreGameChance:  parlay.FormatChance(sp.PreGameProb),
		ProbDelta:      formatProbDelta(sp.ProbDelta, sp.ProbTrend),
		ProbTrend:      sp.ProbTrend,
		ScheduledCount: sp.ScheduledCount,
		Segments:       barSegmentViews(sp.Segments),
	}
}

func legLiveView(lp progress.LegProgress, liveMode bool) *LegLiveView {
	if !liveMode && !lp.HasLive {
		return nil
	}
	statLabel := lp.StatLabel
	if statLabel == "" {
		statLabel = legLiveStateLabel(lp.State)
	}
	return &LegLiveView{
		State:           string(lp.State),
		ProgressPct:     roundPct(lp.ProgressPct),
		GameProgressPct: roundPct(lp.GameProgressPct),
		BarClass:        progressBarClass(lp.Tone),
		StatLabel:       statLabel,
		PlayerStatLine:  lp.PlayerStatLine,
		ClockLabel:      lp.ClockLabel,
		LiveChance:      formatLiveChance(lp.State, lp.LiveProb),
		PreGameChance:   parlay.FormatChance(lp.PreGameProb),
		ProbDelta:       formatProbDelta(lp.ProbDelta, lp.ProbTrend),
		ProbTrend:       lp.ProbTrend,
		Tone:            lp.Tone,
		Segments:        barSegmentViews(lp.Segments),
	}
}

// applyLegOverlayFallback aligns a "Live · stats pending" leg row's Now chance
// and delta pill with its chart overlay's latest snapshot probability so leg
// rows never contradict the chart chips while box-score stats lag.
func applyLegOverlayFallback(
	legsByUser map[int64][]LegView,
	legProgs map[int64]progress.LegProgress,
	overlays []progress.LegOverlay,
) {
	if len(overlays) == 0 || len(legsByUser) == 0 {
		return
	}
	overlayByID := make(map[int64]progress.LegOverlay, len(overlays))
	for _, ov := range overlays {
		if ov.CurrentProb > 0 && ov.CurrentProb < 1 {
			overlayByID[ov.LegID] = ov
		}
	}
	if len(overlayByID) == 0 {
		return
	}
	for userID, userLegs := range legsByUser {
		for i := range userLegs {
			lv := userLegs[i].Live
			if lv == nil {
				continue
			}
			lp, ok := legProgs[userLegs[i].ID]
			if !ok || lp.State != progress.StateLive || lp.StatLabel != "Live · stats pending" {
				continue
			}
			ov, ok := overlayByID[userLegs[i].ID]
			if !ok {
				continue
			}
			lv.LiveChance = parlay.FormatChance(ov.CurrentProb)
			delta := ov.CurrentProb - lp.PreGameProb
			trend := "flat"
			if delta >= 0.005 {
				trend = "up"
			} else if delta <= -0.005 {
				trend = "down"
			}
			lv.ProbDelta = formatProbDelta(delta, trend)
			lv.ProbTrend = trend
		}
		legsByUser[userID] = userLegs
	}
}

// applySlipOverlayFallback recomputes an active slip's combined LiveProb,
// ProbDelta, and ProbTrend as the product of its counting legs' current
// probabilities whenever at least one counting "Live · stats pending" leg uses
// a chart-overlay snapshot fallback. Settled slips are left untouched.
func applySlipOverlayFallback(
	slipProg *progress.SlipProgress,
	legProgs map[int64]progress.LegProgress,
	overlays []progress.LegOverlay,
) bool {
	if slipProg == nil || len(overlays) == 0 || len(legProgs) == 0 {
		return false
	}
	switch slipProg.State {
	case progress.StateCashed, progress.StateBusted, progress.StatePush, progress.StateVoid:
		return false
	}
	overlayByID := make(map[int64]float64, len(overlays))
	for _, ov := range overlays {
		if ov.CurrentProb > 0 && ov.CurrentProb < 1 {
			overlayByID[ov.LegID] = ov.CurrentProb
		}
	}
	if len(overlayByID) == 0 {
		return false
	}
	usedFallback := false
	product := 1.0
	hasCounting := false
	for legID, lp := range legProgs {
		if !lp.Counts {
			continue
		}
		hasCounting = true
		var prob float64
		switch lp.State {
		case progress.StateCashed:
			prob = 1.0
		case progress.StateBusted:
			prob = 0.0
		case progress.StateLive:
			if lp.StatLabel == "Live · stats pending" {
				if ovProb, ok := overlayByID[legID]; ok {
					prob = ovProb
					usedFallback = true
					break
				}
			}
			prob = lp.LiveProb
		default:
			prob = lp.LiveProb
		}
		product *= prob
	}
	if !usedFallback || !hasCounting {
		return false
	}
	slipProg.LiveProb = product
	delta := product - slipProg.PreGameProb
	trend := "flat"
	if delta > 0.005 {
		trend = "up"
	} else if delta < -0.005 {
		trend = "down"
	}
	slipProg.ProbDelta = delta
	slipProg.ProbTrend = trend
	return true
}

// shortChartLegLabel compacts a leg label for chart filter chips so multiple
// legs fit on one phone-width row without mid-word truncation.
func shortChartLegLabel(label string, leg db.Leg) string {
	trimmed := strings.TrimSpace(label)
	if player := strings.TrimSpace(db.StringValue(leg.PlayerName)); player != "" {
		return playerShortName(player)
	}
	market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if market == "TOTAL" {
		return compactTotalChartLabel(trimmed)
	}
	if market == "ML" || market == "SPREAD" || market == "TEAM_TOTAL" {
		return trimmed
	}
	// Fallback when leg metadata isn't populated: infer player prop or total from text.
	for _, sep := range []string{" Over ", " Under ", " OVER ", " UNDER ", " Anytime TD", " 2+ TD", " 3+ TD"} {
		if before, _, ok := strings.Cut(trimmed, sep); ok {
			before = strings.TrimSpace(before)
			if before == "" || strings.Contains(before, "@") {
				return compactTotalChartLabel(trimmed)
			}
			if fields := strings.Fields(before); len(fields) >= 2 {
				return playerShortName(before)
			}
		}
	}
	if strings.HasPrefix(trimmed, "Over ") || strings.HasPrefix(trimmed, "Under ") {
		return compactTotalChartLabel(trimmed)
	}
	return trimmed
}

func compactTotalChartLabel(label string) string {
	s := strings.ReplaceAll(label, " @ ", "@")
	s = strings.Replace(s, " Over ", " O", 1)
	s = strings.Replace(s, " OVER ", " O", 1)
	s = strings.Replace(s, " Under ", " U", 1)
	s = strings.Replace(s, " UNDER ", " U", 1)
	if after, ok := strings.CutPrefix(s, "Over "); ok {
		s = "O" + strings.TrimSpace(after)
	} else if after, ok := strings.CutPrefix(s, "OVER "); ok {
		s = "O" + strings.TrimSpace(after)
	} else if after, ok := strings.CutPrefix(s, "Under "); ok {
		s = "U" + strings.TrimSpace(after)
	} else if after, ok := strings.CutPrefix(s, "UNDER "); ok {
		s = "U" + strings.TrimSpace(after)
	}
	return strings.TrimSpace(s)
}

func playerShortName(full string) string {
	fields := strings.Fields(strings.TrimSpace(full))
	for len(fields) > 1 {
		last := strings.TrimRight(fields[len(fields)-1], ".")
		switch strings.ToUpper(last) {
		case "JR", "SR", "II", "III", "IV", "V":
			fields = fields[:len(fields)-1]
			continue
		}
		break
	}
	if len(fields) == 0 {
		return strings.TrimSpace(full)
	}
	if len(fields) >= 2 {
		prev := strings.TrimRight(fields[len(fields)-2], ".")
		if strings.EqualFold(prev, "St") {
			return fields[len(fields)-2] + " " + fields[len(fields)-1]
		}
	}
	return fields[len(fields)-1]
}

func slipChartView(sp progress.SlipProgress, chart progress.SlipChart, legs []db.Leg) SlipChartView {
	if !chart.Show {
		return SlipChartView{}
	}
	legByID := make(map[int64]db.Leg, len(legs))
	for _, leg := range legs {
		legByID[leg.ID] = leg
	}
	overlays := make([]LegOverlayView, len(chart.LegOverlays))
	for i, ov := range chart.LegOverlays {
		overlays[i] = LegOverlayView{
			LegID:           ov.LegID,
			Label:           ov.Label,
			ShortLabel:      shortChartLegLabel(ov.Label, legByID[ov.LegID]),
			Tone:            ov.Tone,
			StrokeClass:     progressStrokeClass(ov.Tone),
			CurrentChance:   parlay.FormatChance(ov.CurrentProb),
			PreGameFullY:    ov.PreGameFullY,
			PathFull:        ov.PathFull,
			EndFullX:        ov.EndFullX,
			EndFullY:        ov.EndFullY,
			ScrubPointsJSON: marshalScrubPoints(ov.ScrubPoints),
		}
	}
	markers := make([]ChartMarkerView, len(chart.Markers))
	for i, m := range chart.Markers {
		markers[i] = ChartMarkerView{
			X:           m.X,
			AutoY:       m.AutoY,
			FullY:       m.FullY,
			Tone:        m.Tone,
			StrokeClass: progressStrokeClass(m.Tone),
			Kind:        m.Kind,
			Label:       m.Label,
			DeltaLabel:  m.DeltaLabel,
		}
	}
	return SlipChartView{
		Show:              true,
		AutoMaxPct:        chart.AutoMaxPct,
		MidAutoY:          chart.MidAutoY,
		MidAutoLabel:      chart.MidAutoLabel,
		PreGameAutoY:      chart.PreGameAutoY,
		PreGameAutoLabelY: preGameLabelY(chart.PreGameAutoY),
		PreGameFullY:      chart.PreGameFullY,
		PreGameFullLabelY: preGameLabelY(chart.PreGameFullY),
		PreGameLabel:      chart.PreGameLabel,
		IsLive:            chart.IsLive,
		SlipPathAuto:      chart.SlipPathAuto,
		SlipAreaAuto:      chart.SlipAreaAuto,
		SlipEndAutoX:      chart.SlipEndAutoX,
		SlipEndAutoY:      chart.SlipEndAutoY,
		SlipPathFull:      chart.SlipPathFull,
		SlipEndFullX:      chart.SlipEndFullX,
		SlipEndFullY:      chart.SlipEndFullY,
		WindowBreaks:      chart.WindowBreaks,
		StartLabel:        chart.StartLabel,
		EndLabel:          chart.EndLabel,
		StrokeClass:       progressStrokeClass(sp.Tone),
		Markers:           markers,
		ScrubPointsJSON:   marshalScrubPoints(chart.ScrubPoints),
		LegOverlays:       overlays,
	}
}

func preGameLabelY(y float64) float64 {
	if y < 18 {
		return y + 9
	}
	return y - 3
}

func marshalScrubPoints(points []progress.ChartScrubPoint) string {
	if len(points) == 0 {
		return ""
	}
	b, err := json.Marshal(points)
	if err != nil {
		return ""
	}
	return string(b)
}

func legSparklineView(spark progress.LegSparkline) LegSparklineView {
	if !spark.Show {
		return LegSparklineView{}
	}
	return LegSparklineView{
		Show:        true,
		Path:        spark.Path,
		BaseY:       spark.BaseY,
		EndX:        spark.EndX,
		EndY:        spark.EndY,
		Tone:        spark.Tone,
		StrokeClass: progressStrokeClass(spark.Tone),
	}
}

func progressStrokeClass(tone string) string {
	switch tone {
	case "won", "on_track":
		return "text-positive-ink"
	case "trailing", "lost":
		return "text-danger-ink"
	default:
		return "text-surface-ink-muted"
	}
}

func barSegmentViews(segs []progress.BarSegment) []BarSegmentView {
	if len(segs) == 0 {
		return nil
	}
	out := make([]BarSegmentView, len(segs))
	for i, seg := range segs {
		out[i] = BarSegmentView{
			FillPct:  roundPct(seg.FillPct),
			BarClass: progressBarClass(seg.Tone),
			Tone:     seg.Tone,
		}
	}
	return out
}

func formatProbDelta(delta float64, trend string) string {
	if trend == "" || trend == "flat" || math.IsNaN(delta) || math.IsInf(delta, 0) {
		return ""
	}
	pct := math.Round(delta * 100)
	if pct == 0 {
		return ""
	}
	if pct > 0 {
		return fmt.Sprintf("+%.0f%%", pct)
	}
	return fmt.Sprintf("%.0f%%", pct)
}

// espnScoreboardSource matches refresh.ScoreboardSource without importing
// internal/refresh (which would create a test import cycle via internal/sandbox).
const espnScoreboardSource = "espn:scoreboard"

func (h *slipHandlers) liveUpdatedStamp(ctx context.Context, legs []db.Leg) (iso, label string, err error) {
	keys := make([]string, 0, 1+len(legs))
	seen := make(map[string]bool, 1+len(legs))
	addKey := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	addKey(espnScoreboardSource)
	for _, leg := range legs {
		if leg.GameID != nil && *leg.GameID != "" {
			addKey(db.ArchiveSummaryKey(*leg.GameID))
		}
	}
	var latest time.Time
	for _, key := range keys {
		state, syncErr := h.deps.Store.SyncState(ctx, key)
		if errors.Is(syncErr, db.ErrSyncStateNotFound) {
			continue
		}
		if syncErr != nil {
			return "", "", syncErr
		}
		if state.FetchedAt.After(latest) {
			latest = state.FetchedAt
		}
	}
	if latest.IsZero() {
		return "", "", nil
	}
	u := latest.UTC()
	return u.Format(time.RFC3339), u.Format("3:04 PM") + " UTC", nil
}

func lockedLegMarketOrder(marketType string) int {
	switch strings.ToUpper(strings.TrimSpace(marketType)) {
	case "SPREAD", "TOTAL", "MONEYLINE", "ML", "TEAM_TOTAL":
		return 0
	default:
		return 1
	}
}

func buildLockedGames(
	legs []db.Leg,
	games []db.Game,
	media legMediaIndex,
	legViewByID map[int64]LegView,
) []LockedGameGroup {
	gameByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gameByID[g.ID] = g
	}
	rawLegByID := make(map[int64]db.Leg, len(legs))
	legsByGame := make(map[string][]LegView)
	for _, leg := range legs {
		rawLegByID[leg.ID] = leg
		lv, ok := legViewByID[leg.ID]
		if !ok {
			continue
		}
		gid := ""
		if leg.GameID != nil {
			gid = *leg.GameID
		}
		if gid != "" {
			if _, found := gameByID[gid]; !found {
				gid = ""
			}
		}
		legsByGame[gid] = append(legsByGame[gid], lv)
	}

	groups := make([]LockedGameGroup, 0, len(legsByGame))
	for gid, groupLegs := range legsByGame {
		slices.SortFunc(groupLegs, func(a, b LegView) int {
			if c := cmp.Compare(
				lockedLegMarketOrder(rawLegByID[a.ID].MarketType),
				lockedLegMarketOrder(rawLegByID[b.ID].MarketType),
			); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		if gid == "" {
			groups = append(groups, LockedGameGroup{
				Matchup: "Other legs",
				Legs:    groupLegs,
			})
			continue
		}
		g := gameByID[gid]
		var kickoffISO, kickoffLabel string
		if !g.Kickoff.IsZero() {
			kickoffISO = g.Kickoff.UTC().Format(time.RFC3339)
			kickoffLabel = g.Kickoff.UTC().Format("Mon 3:04 PM") + " UTC"
		}
		groups = append(groups, LockedGameGroup{
			GameID:       g.ID,
			Matchup:      g.AwayTeam + " @ " + g.HomeTeam,
			AwayTeam:     g.AwayTeam,
			HomeTeam:     g.HomeTeam,
			AwayLogo:     media.teamLogos[g.AwayTeam],
			HomeLogo:     media.teamLogos[g.HomeTeam],
			KickoffISO:   kickoffISO,
			KickoffLabel: kickoffLabel,
			Legs:         groupLegs,
		})
	}

	slices.SortFunc(groups, func(a, b LockedGameGroup) int {
		if (a.GameID == "") != (b.GameID == "") {
			if a.GameID == "" {
				return 1
			}
			return -1
		}
		if a.GameID != "" && b.GameID != "" {
			if c := gameByID[a.GameID].Kickoff.Compare(gameByID[b.GameID].Kickoff); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.GameID, b.GameID)
	})
	return groups
}

func buildLiveGames(
	legs []db.Leg,
	games []db.Game,
	media legMediaIndex,
	legViewByID map[int64]LegView,
	legProgs map[int64]progress.LegProgress,
) []LiveGameGroup {
	grouped := progress.GroupLiveGames(legs, games, legProgs)
	groups := make([]LiveGameGroup, 0, len(grouped))
	for _, grp := range grouped {
		groupLegs := make([]LegView, 0, len(grp.LegIDs))
		for _, id := range grp.LegIDs {
			if lv, ok := legViewByID[id]; ok {
				groupLegs = append(groupLegs, lv)
			}
		}
		if len(groupLegs) == 0 {
			continue
		}
		if grp.Status == "UNLINKED" || grp.Game == nil {
			groups = append(groups, LiveGameGroup{
				Matchup: "Other legs",
				Status:  "UNLINKED",
				Legs:    groupLegs,
			})
			continue
		}
		g := *grp.Game
		scoreLabel := ""
		if g.Status != db.GameScheduled && g.AwayScore != nil && g.HomeScore != nil {
			scoreLabel = fmt.Sprintf("%d - %d", *g.AwayScore, *g.HomeScore)
		}
		var kickoffISO, kickoffLabel string
		if !g.Kickoff.IsZero() {
			kickoffISO = g.Kickoff.UTC().Format(time.RFC3339)
			kickoffLabel = g.Kickoff.UTC().Format("Mon 3:04 PM") + " UTC"
		}
		var situation string
		if g.Status == db.GameLive && g.Situation != nil {
			situation = *g.Situation
		}
		quarters := make([]GameQuarterView, len(grp.Quarters))
		for i, q := range grp.Quarters {
			quarters[i] = GameQuarterView{
				Label:   q.Label,
				FillPct: q.FillPct,
			}
		}
		groups = append(groups, LiveGameGroup{
			GameID:          grp.GameID,
			Matchup:         g.AwayTeam + " @ " + g.HomeTeam,
			AwayTeam:        g.AwayTeam,
			HomeTeam:        g.HomeTeam,
			AwayLogo:        media.teamLogos[g.AwayTeam],
			HomeLogo:        media.teamLogos[g.HomeTeam],
			ScoreLabel:      scoreLabel,
			Status:          grp.Status,
			ClockLabel:      grp.ClockLabel,
			Situation:       situation,
			KickoffISO:      kickoffISO,
			KickoffLabel:    kickoffLabel,
			GameProgressPct: grp.GameProgressPct,
			Quarters:        quarters,
			NotablePlays:    notablePlayViews(grp.NotablePlays),
			Legs:            groupLegs,
		})
	}
	return groups
}

func notablePlayViews(plays []progress.NotablePlay) []NotablePlayView {
	if len(plays) == 0 {
		return nil
	}
	out := make([]NotablePlayView, len(plays))
	for i, p := range plays {
		sentiment, label, dotClass, textClass, badgeClass := playSentimentStyle(p.Sentiment)
		impacts := make([]NotablePlayImpactView, len(p.Impacts))
		for j, imp := range p.Impacts {
			impSentiment, _, impDotClass, _, impBadgeClass := playSentimentStyle(imp.Sentiment)
			impacts[j] = NotablePlayImpactView{
				Selection:  imp.Selection,
				Sentiment:  impSentiment,
				Summary:    imp.Summary,
				DotClass:   impDotClass,
				BadgeClass: impBadgeClass,
			}
		}
		out[i] = NotablePlayView{
			ID:                  p.ID,
			ClockLabel:          p.ClockLabel,
			GamePct:             roundPct(p.GamePct),
			Text:                p.Text,
			TeamAbbrev:          p.TeamAbbrev,
			ScoringPlay:         p.ScoringPlay,
			Turnover:            p.Turnover,
			Sentiment:           sentiment,
			SentimentLabel:      label,
			SentimentBadgeClass: badgeClass,
			DotClass:            dotClass,
			TextClass:           textClass,
			Impacts:             impacts,
		}
	}
	return out
}

func playSentimentStyle(s progress.PlaySentiment) (sentiment, label, dotClass, textClass, badgeClass string) {
	switch s {
	case progress.SentimentHelps:
		return string(
			s,
		), "Helps parlay", "bg-positive", "font-medium text-positive-ink", "bg-positive-soft text-positive-ink"
	case progress.SentimentHurts:
		return string(s), "Hurts parlay", "bg-danger", "font-medium text-danger-ink", "bg-danger-soft text-danger-ink"
	case progress.SentimentMixed:
		return string(
			s,
		), "Mixed impact", "bg-warning", "font-medium text-warning-ink", "bg-warning-soft text-warning-ink"
	default:
		return string(
			progress.SentimentNeutral,
		), "Notable play", "bg-surface-ink-muted", "text-surface-2-ink-muted", "bg-surface-2 text-surface-2-ink-muted"
	}
}

func roundPct(pct float64) int {
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		return 0
	}
	return min(max(int(math.Round(pct)), 0), 100)
}

func formatLiveChance(state progress.State, prob float64) string {
	switch state {
	case progress.StateCashed:
		return "100%"
	case progress.StateBusted:
		return "0%"
	case progress.StatePush, progress.StateVoid:
		return ""
	default:
		return parlay.FormatChance(prob)
	}
}

func progressBarClass(tone string) string {
	switch tone {
	case "won", "on_track":
		return "bg-positive"
	case "trailing":
		return "bg-warning"
	case "lost":
		return "bg-danger"
	default:
		return "bg-line-strong"
	}
}

func slipLiveBadgeClass(state progress.State, tone string) string {
	switch state {
	case progress.StateCashed:
		return "border-positive bg-positive-soft text-positive-ink"
	case progress.StateBusted:
		return "border-danger bg-danger-soft text-danger-ink"
	case progress.StateLive:
		if tone == "trailing" {
			return "border-warning bg-warning-soft text-warning-ink"
		}
		return "border-positive bg-positive-soft text-positive-ink"
	default:
		return "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	}
}

func slipLiveStatusLabel(state progress.State) string {
	switch state {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StateLive:
		return "Live"
	case progress.StatePush:
		return "Push"
	default:
		return "Scheduled"
	}
}

func legLiveStateLabel(state progress.State) string {
	switch state {
	case progress.StateCashed:
		return "Cashed"
	case progress.StateBusted:
		return "Busted"
	case progress.StatePush:
		return "Push"
	case progress.StateVoid:
		return "Void"
	case progress.StateScheduled:
		return "Upcoming"
	case progress.StateUnavailable:
		return "Stats unavailable"
	default:
		return ""
	}
}
