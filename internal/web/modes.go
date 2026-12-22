package web

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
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

func modeBadgeClass(mode slips.DisplayMode) string {
	switch mode {
	case slips.DisplayModeVersus:
		return "border-accent bg-accent-soft text-ink font-semibold"
	case slips.DisplayModeSinglePlayer:
		return "border-line bg-surface-2 text-ink-muted"
	default:
		return "border-line bg-surface-2 text-ink-muted"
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

func filterLegsByUser(legs []db.Leg, userID int64) []db.Leg {
	if userID <= 0 || len(legs) == 0 {
		return nil
	}
	out := make([]db.Leg, 0, len(legs))
	for _, leg := range legs {
		if leg.UserID == userID {
			out = append(out, leg)
		}
	}
	return out
}

// filterVersusActivity hides opponent leg mutation entries (add/edit/change/delete)
// on an unrevealed Versus slip while keeping system entries, the viewer's own
// entries, and opponent joins, removals, and Ready updates.
func filterVersusActivity(entries []db.Activity, members []db.SlipMember, viewerID int64) []db.Activity {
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

func applyVersusMemberState(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	memberViews []SlipMemberView,
) (viewerReady, viewerCanReady bool, viewerLegCount int) {
	rawLegsByUser := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		rawLegsByUser[leg.UserID] = append(rawLegsByUser[leg.UserID], leg)
	}
	for i := range memberViews {
		mLegs := rawLegsByUser[members[i].User.ID]
		memberViews[i].LegCount = len(mLegs)
		memberViews[i].Ready = members[i].ReadyAt != nil
		memberViews[i].EntryValid = slips.IsVersusEntryValid(slip, mLegs)
		if memberViews[i].IsCurrent {
			viewerReady = memberViews[i].Ready
			viewerCanReady = memberViews[i].EntryValid
			viewerLegCount = len(mLegs)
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
