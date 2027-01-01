package web

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

// ErrVersusNeedsGroup is returned when a solo group attempts to create or
// switch a slip or schedule to Versus mode.
var ErrVersusNeedsGroup = errors.New("versus slips need at least two members in the group")

// VersusPresetOption is one clickable rule preset chip on the slip create form.
type VersusPresetOption struct {
	ID          string
	Name        string
	Description string
	ChanceRule  string
	MinPct      string
	MaxPct      string
	Active      bool
}

func slipModePresentation(slip db.Slip, groupMemberCount, slipMemberCount int) (mode slips.DisplayMode, rules string) {
	mode = slips.EffectiveDisplayMode(slip, groupMemberCount, slipMemberCount)
	if slip.Mode.IsVersus() {
		rules = slips.VersusRuleSummary(slip.Rules)
	}
	return mode, rules
}

// ModePresentation is the arcade-facing copy and codes for one display mode.
type ModePresentation struct {
	Key       string // "single_player", "coop", "versus"
	Code      string // "1P", "CO-OP", "VS"
	LogCode   string // "1P", "CO", "VS"
	Label     string // "Single-Player", "Co-Op", "Versus"
	AriaLabel string // "Single-Player mode", "Co-Op mode", "Versus mode"
}

func modePresentation(mode slips.DisplayMode) ModePresentation {
	switch mode {
	case slips.DisplayModeSinglePlayer:
		return ModePresentation{
			Key:       string(slips.DisplayModeSinglePlayer),
			Code:      "1P",
			LogCode:   "1P",
			Label:     "Single-Player",
			AriaLabel: "Single-Player mode",
		}
	case slips.DisplayModeVersus:
		return ModePresentation{
			Key:       string(slips.DisplayModeVersus),
			Code:      "VS",
			LogCode:   "VS",
			Label:     "Versus",
			AriaLabel: "Versus mode",
		}
	default:
		return ModePresentation{
			Key:       string(slips.DisplayModeCoOp),
			Code:      "CO-OP",
			LogCode:   "CO",
			Label:     "Co-Op",
			AriaLabel: "Co-Op mode",
		}
	}
}

func versusPresetOptions(rules db.VersusRules) []VersusPresetOption {
	presets := slips.VersusPresets()
	out := make([]VersusPresetOption, 0, len(presets))
	rule := rules.ChanceRule
	if rule == "" {
		rule = db.ChanceRuleNone
	}
	for _, p := range presets {
		active := p.Rules.ChanceRule == rule &&
			intPtrEqual(p.Rules.MinPct, rules.MinPct) &&
			intPtrEqual(p.Rules.MaxPct, rules.MaxPct)
		out = append(out, VersusPresetOption{
			ID:          p.ID,
			Name:        p.Name,
			Description: p.Description,
			ChanceRule:  string(p.Rules.ChanceRule),
			MinPct:      formatIntPctPtr(p.Rules.MinPct),
			MaxPct:      formatIntPctPtr(p.Rules.MaxPct),
			Active:      active,
		})
	}
	return out
}

func intPtrEqual(a, b *int) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func formatIntPctPtr(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func parseSlipMode(raw string) (db.SlipMode, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return db.SlipModeCoOp, nil
	}
	mode := db.SlipMode(trimmed)
	if !mode.Valid() {
		return "", db.ErrSlipModeInvalid
	}
	return mode, nil
}

func parseOptionalPctPtr(raw string) (*int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil {
		return nil, db.ErrChanceBoundsInvalid
	}
	return &val, nil
}

func parseVersusFormRules(rawRule, rawMin, rawMax string) (db.VersusRules, error) {
	rule := db.ChanceRule(strings.ToLower(strings.TrimSpace(rawRule)))
	if rule == "" {
		rule = db.ChanceRuleNone
	}
	if !rule.Valid() {
		return db.VersusRules{}, db.ErrChanceRuleInvalid
	}
	if rule == db.ChanceRuleNone {
		return db.VersusRules{ChanceRule: db.ChanceRuleNone}, nil
	}
	minPct, err := parseOptionalPctPtr(rawMin)
	if err != nil {
		return db.VersusRules{}, err
	}
	maxPct, err := parseOptionalPctPtr(rawMax)
	if err != nil {
		return db.VersusRules{}, err
	}
	rules := db.VersusRules{
		ChanceRule: rule,
		MinPct:     minPct,
		MaxPct:     maxPct,
	}
	if err := rules.Validate(); err != nil {
		return db.VersusRules{}, err
	}
	return rules, nil
}

// filterVersusActivity hides opponent leg mutation entries (add/edit/change/delete)
// on an unrevealed Versus slip while keeping system entries, the viewer's own
// entries, and opponent joins, removals, and Ready updates.
func filterVersusActivity(entries []db.Activity, members []slips.MemberState, viewerID int64) []db.Activity {
	if len(entries) == 0 {
		return entries
	}
	memberNames := make(map[int64]string, len(members))
	knownNames := make(map[string]bool, len(members))
	for _, member := range members {
		name := strings.TrimSpace(member.User.Name)
		memberNames[member.User.ID] = name
		if name != "" {
			knownNames[name] = true
		}
	}

	out := make([]db.Activity, 0, len(entries))
	for _, entry := range entries {
		if entry.UserID == nil || *entry.UserID == viewerID {
			out = append(out, entry)
			continue
		}
		actorName := memberNames[*entry.UserID]
		if isPublicVersusActivity(entry.Message, actorName, knownNames) {
			out = append(out, entry)
		}
	}
	return out
}

func isPublicVersusActivity(msg, actorName string, knownNames map[string]bool) bool {
	if strings.HasSuffix(msg, " is ready") ||
		strings.HasSuffix(msg, " is still picking") ||
		strings.HasSuffix(msg, " joined") ||
		strings.HasSuffix(msg, " joined the slip") {
		return true
	}
	if actorName == "" {
		return false
	}
	for _, verb := range []string{" added ", " removed "} {
		prefix := actorName + verb
		if target, ok := strings.CutPrefix(msg, prefix); ok && knownNames[strings.TrimSpace(target)] {
			return true
		}
	}
	return false
}

func memberStateNames(members []slips.MemberState) map[int64]string {
	names := make(map[int64]string, len(members))
	for _, member := range members {
		names[member.User.ID] = member.User.Name
	}
	return names
}

func applyVersusMemberState(
	members []slips.MemberState,
	memberViews []SlipMemberView,
) (viewerReady, viewerCanReady bool, viewerLegCount int) {
	for i := range memberViews {
		member := members[i]
		memberViews[i].LegCount = member.LegCount
		memberViews[i].Ready = member.ReadyAt != nil
		memberViews[i].EntryValid = member.EntryValid
		if memberViews[i].IsCurrent {
			viewerReady = memberViews[i].Ready
			viewerCanReady = memberViews[i].EntryValid
			viewerLegCount = member.LegCount
		}
	}
	return viewerReady, viewerCanReady, viewerLegCount
}

func slipRevealTime(slip db.Slip, games []db.Game) (iso, label string) {
	if !slip.Mode.IsVersus() {
		return "", ""
	}
	revealAt, ok := slips.RevealTime(slip, games)
	if !ok {
		return "", ""
	}
	return revealAt.UTC().Format(time.RFC3339), revealAt.UTC().Format("Mon 3:04 PM") + " UTC"
}

// VersusBoardView holds the post-reveal House-anchored leaderboard,
// expandable per-player ticket cards, and unranked DNS members.
type VersusBoardView struct {
	Rows       []VersusStandingView
	DNS        []SlipMemberView
	AllSettled bool
	HouseWon   bool
	HasCashers bool
	Headline   string
}

// VersusStandingView is one row on a Versus leaderboard (either an entered
// player or the permanent synthetic The House row).
type VersusStandingView struct {
	Rank                int
	RankLabel           string
	IsHouse             bool
	IsCurrent           bool
	UserID              int64
	User                User
	Name                string
	Status              string
	StatusLabel         string
	StatusClass         string
	RowClass            string
	CombinedOdds        string
	CombinedDecimal     string
	CombinedPriceChance PriceChanceView
	HitOdds             string
	HitPriceChance      PriceChanceView
	LegsHit             int
	LegsTotal           int
	LiveHitProb         float64
	LiveChance          string
	HasLegs             bool
	DefaultOpen         bool
	Legs                []LegView
	LiveGames           []LiveGameGroup
	LockedGames         []LockedGameGroup
}

func countReadyMembers(memberViews []SlipMemberView) int {
	n := 0
	for _, m := range memberViews {
		if m.Ready {
			n++
		}
	}
	return n
}

func buildVersusBoardView(
	standings slips.VersusStandings,
	members []db.SlipMember,
	memberViews []SlipMemberView,
	viewerID int64,
	hasUser bool,
	liveMode bool,
	settled bool,
	liveGamesByUser map[int64][]LiveGameGroup,
	lockedGamesByUser map[int64][]LockedGameGroup,
) *VersusBoardView {
	mvByID := make(map[int64]SlipMemberView, len(members))
	for i, member := range members {
		if i < len(memberViews) {
			mvByID[member.User.ID] = memberViews[i]
		}
	}

	var hasCashers bool
	rankCounts := make(map[int]int, len(standings.Rows))
	for _, row := range standings.Rows {
		if row.Status == slips.VersusStatusWon {
			hasCashers = true
		}
		if !row.IsHouse && row.Rank > 0 {
			rankCounts[row.Rank]++
		}
	}

	rows := make([]VersusStandingView, 0, len(standings.Rows))
	openedAny := false
	for _, row := range standings.Rows {
		sv := VersusStandingView{
			Rank:      row.Rank,
			IsHouse:   row.IsHouse,
			Name:      row.Name,
			Status:    string(row.Status),
			LegsHit:   row.LegsHit,
			LegsTotal: row.LegsTotal,
		}
		if row.IsHouse {
			sv.RankLabel, sv.StatusLabel, sv.StatusClass, sv.RowClass = versusHousePresentation(
				row.Rank,
				standings.AllSettled,
				standings.HouseWon,
				hasCashers,
			)
			rows = append(rows, sv)
			continue
		}

		mv := mvByID[row.User.ID]
		sv.UserID = row.User.ID
		sv.User = mv.User
		sv.IsCurrent = hasUser && row.User.ID == viewerID
		sv.Legs = mv.Legs
		sv.HasLegs = len(mv.Legs) > 0
		sv.LiveGames = liveGamesByUser[row.User.ID]
		sv.LockedGames = lockedGamesByUser[row.User.ID]
		// A live chance, when present, is the only chance a live Versus row
		// shows. Rows without one keep showing the pre-game leg chances.
		showPreGameChance := !liveMode || row.LiveHitProb <= 0
		if row.CombinedDecimal > 1.0001 {
			sv.CombinedDecimal = fmt.Sprintf("%.2fx", row.CombinedDecimal)
			american := parlay.DecimalToAmerican(row.CombinedDecimal)
			sv.CombinedOdds = formatOdds(american)
			combinedChance := analyzer.HitChance{}
			if showPreGameChance {
				combinedChance = combineLegViewHits(mv.Legs, false)
				if combinedChance.Percent == "" {
					combinedChance = analyzer.HitChanceFromPrice(american)
				}
			}
			sv.CombinedPriceChance = newPriceChanceView(american, combinedChance)
		}
		if row.Status == slips.VersusStatusLost && row.LegsHit > 0 && row.HitDecimal > 1.0001 {
			american := parlay.DecimalToAmerican(row.HitDecimal)
			sv.HitOdds = formatOdds(american)
			hitChance := analyzer.HitChance{}
			if showPreGameChance {
				hitChance = combineLegViewHits(mv.Legs, true)
				if hitChance.Percent == "" {
					hitChance = analyzer.HitChanceFromPrice(american)
				}
			}
			sv.HitPriceChance = newPriceChanceView(american, hitChance).withPricePrefix("Hit")
		}
		if settled || (liveMode && row.LiveHitProb <= 0) {
			sv.CombinedPriceChance = sv.CombinedPriceChance.withPreGame()
			sv.HitPriceChance = sv.HitPriceChance.withPreGame()
		}
		sv.LiveHitProb = row.LiveHitProb
		if row.LiveHitProb > 0 {
			sv.LiveChance = fmt.Sprintf("%.0f%%", row.LiveHitProb*100)
		}
		tied := rankCounts[row.Rank] > 1
		sv.RankLabel, sv.StatusLabel, sv.StatusClass, sv.RowClass = versusPlayerPresentation(row, sv.LiveChance, tied)
		if hasUser {
			sv.DefaultOpen = sv.IsCurrent
		} else if !openedAny && sv.HasLegs {
			sv.DefaultOpen = true
			openedAny = true
		}
		rows = append(rows, sv)
	}

	dns := make([]SlipMemberView, 0, len(standings.DNS))
	for _, member := range standings.DNS {
		if mv, ok := mvByID[member.User.ID]; ok {
			dns = append(dns, mv)
		}
	}

	return &VersusBoardView{
		Rows:       rows,
		DNS:        dns,
		AllSettled: standings.AllSettled,
		HouseWon:   standings.HouseWon,
		HasCashers: hasCashers,
		Headline:   versusHeadline(standings, hasCashers, liveMode),
	}
}

func versusHousePresentation(
	rank int,
	allSettled, houseWon, hasCashers bool,
) (rankLabel, statusLabel, statusClass, rowClass string) {
	if allSettled || hasCashers {
		rankLabel = strconv.Itoa(rank)
	} else {
		rankLabel = "—"
	}
	rowClass = "border-warning/50 bg-warning-soft/40"
	statusClass = "border-warning bg-warning-soft text-warning-ink"
	switch {
	case houseWon:
		statusLabel = "Wins the round"
		rowClass = "border-danger/50 bg-danger-soft/40"
		statusClass = "badge-lost"
	case allSettled && hasCashers:
		statusLabel = "Beaten"
	default:
		statusLabel = "Target to beat"
	}
	return rankLabel, statusLabel, statusClass, rowClass
}

func versusPlayerPresentation(
	row slips.VersusStandingRow,
	liveChance string,
	tied bool,
) (rankLabel, statusLabel, statusClass, rowClass string) {
	switch row.Status {
	case slips.VersusStatusWon:
		rankLabel = formatVersusRank(row.Rank, tied)
		statusLabel = "Cashed"
		statusClass = "border-positive bg-positive-soft text-positive-ink"
		rowClass = "border-positive/40 bg-positive-soft/20"
	case slips.VersusStatusAlive:
		rankLabel = "Alive"
		if liveChance != "" {
			statusLabel = "Alive · " + liveChance
		} else {
			statusLabel = "Alive"
		}
		statusClass = "border-accent bg-accent-soft text-surface-ink"
		rowClass = "border-line bg-surface"
	case slips.VersusStatusPush:
		rankLabel = formatVersusRank(row.Rank, tied)
		statusLabel = "Push"
		statusClass = "badge-push"
		rowClass = "border-line bg-surface"
	default:
		rankLabel = formatVersusRank(row.Rank, tied)
		statusLabel = fmt.Sprintf("Busted · %d/%d legs", row.LegsHit, row.LegsTotal)
		statusClass = "badge-lost"
		rowClass = "border-line bg-surface-2/50"
	}
	return rankLabel, statusLabel, statusClass, rowClass
}

func formatVersusRank(rank int, tied bool) string {
	if rank <= 0 {
		return "—"
	}
	if tied {
		return fmt.Sprintf("T%d", rank)
	}
	return strconv.Itoa(rank)
}

func versusHeadline(standings slips.VersusStandings, hasCashers, liveMode bool) string {
	entered := len(standings.Rows) - 1 // exclude The House
	if entered <= 0 {
		return "No valid entries"
	}
	if standings.HouseWon {
		return "The House takes 1st"
	}
	if standings.AllSettled && hasCashers {
		cashers := 0
		for _, r := range standings.Rows {
			if r.Status == slips.VersusStatusWon {
				cashers++
			}
		}
		if cashers == 1 {
			return "1 player beat The House"
		}
		return fmt.Sprintf("%d players beat The House", cashers)
	}
	if standings.AllSettled {
		return "Round settled"
	}
	if liveMode {
		return "Live standings"
	}
	return "Locked standings"
}

type slipBoardGroups struct {
	lockedGames      []LockedGameGroup
	liveGames        []LiveGameGroup
	liveUpdatedISO   string
	liveUpdatedLabel string
	versusBoard      *VersusBoardView
}

func (h *slipHandlers) loadSlipBoardGroups(
	ctx context.Context,
	slip db.Slip,
	members []db.SlipMember,
	memberViews []SlipMemberView,
	visibleLegs []db.Leg,
	allWeekGames []db.Game,
	media legMediaIndex,
	legsByUser map[int64][]LegView,
	legProgs map[int64]progress.LegProgress,
	viewerID int64,
	hasUser, revealed, liveMode bool,
) (slipBoardGroups, error) {
	var out slipBoardGroups
	var err error
	switch {
	case slip.Mode.IsVersus() && revealed:
		out.versusBoard, out.liveUpdatedISO, out.liveUpdatedLabel, err = h.buildVersusBoard(
			ctx,
			slip,
			members,
			memberViews,
			visibleLegs,
			allWeekGames,
			media,
			legsByUser,
			legProgs,
			viewerID,
			hasUser,
			liveMode,
		)
	case liveMode:
		out.liveGames, out.liveUpdatedISO, out.liveUpdatedLabel, err = h.slipLiveGames(
			ctx,
			visibleLegs,
			allWeekGames,
			media,
			legsByUser,
			legProgs,
		)
	case slip.Status == db.SlipLocked:
		out.lockedGames = buildLockedGames(
			visibleLegs,
			allWeekGames,
			media,
			flattenLegViews(legsByUser, len(visibleLegs)),
		)
	}
	return out, err
}

func (h *slipHandlers) buildVersusBoard(
	ctx context.Context,
	slip db.Slip,
	members []db.SlipMember,
	memberViews []SlipMemberView,
	legs []db.Leg,
	allWeekGames []db.Game,
	media legMediaIndex,
	legsByUser map[int64][]LegView,
	legProgs map[int64]progress.LegProgress,
	viewerID int64,
	hasUser bool,
	liveMode bool,
) (boardView *VersusBoardView, updatedISO, updatedLabel string, err error) {
	legsByMember := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		legsByMember[leg.UserID] = append(legsByMember[leg.UserID], leg)
	}

	liveEvalByUser := make(map[int64]float64, len(members))
	for _, member := range members {
		mLegs := legsByMember[member.User.ID]
		if !slips.IsVersusEntryValid(slip, mLegs) {
			continue
		}
		mProgs := make([]progress.LegProgress, 0, len(mLegs))
		for _, leg := range mLegs {
			if lp, ok := legProgs[leg.ID]; ok {
				mProgs = append(mProgs, lp)
			}
		}
		if len(mProgs) > 0 {
			liveEvalByUser[member.User.ID] = progress.EvaluateSlip(mProgs).LiveProb
		}
	}

	standings := slips.RankVersus(slip, members, legs, liveEvalByUser)

	var (
		liveGamesByUser   map[int64][]LiveGameGroup
		lockedGamesByUser map[int64][]LockedGameGroup
	)
	if liveMode {
		liveGamesByUser = make(map[int64][]LiveGameGroup, len(members))
		for _, row := range standings.Rows {
			if row.IsHouse {
				continue
			}
			mLegs := legsByMember[row.User.ID]
			if len(mLegs) == 0 {
				continue
			}
			mLegsByUser := map[int64][]LegView{row.User.ID: legsByUser[row.User.ID]}
			legViewByID := flattenLegViews(mLegsByUser, len(mLegs))
			liveGamesByUser[row.User.ID] = buildLiveGames(mLegs, allWeekGames, media, legViewByID, legProgs)
		}
		liveStart := time.Now()
		var err error
		updatedISO, updatedLabel, err = h.liveUpdatedStamp(ctx, legs)
		if err != nil {
			return nil, "", "", err
		}
		AddDBTiming(ctx, time.Since(liveStart))
	} else if slip.Status == db.SlipLocked || slip.Status == db.SlipOpen {
		lockedGamesByUser = make(map[int64][]LockedGameGroup, len(members))
		for _, row := range standings.Rows {
			if row.IsHouse {
				continue
			}
			mLegs := legsByMember[row.User.ID]
			if len(mLegs) == 0 {
				continue
			}
			mLegsByUser := map[int64][]LegView{row.User.ID: legsByUser[row.User.ID]}
			lockedGamesByUser[row.User.ID] = buildLockedGames(
				mLegs,
				allWeekGames,
				media,
				flattenLegViews(mLegsByUser, len(mLegs)),
			)
		}
	}

	boardView = buildVersusBoardView(
		standings,
		members,
		memberViews,
		viewerID,
		hasUser,
		liveMode,
		slip.Status == db.SlipGraded,
		liveGamesByUser,
		lockedGamesByUser,
	)
	return boardView, updatedISO, updatedLabel, nil
}
