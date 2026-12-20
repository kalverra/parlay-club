package progress

import (
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// FormatPlayerStatLine returns a compact, human-readable box score line for a
// player (e.g. "18/26, 214 pass yds, 2 TD · 4 rush, 28 rush yds"), omitting
// empty stat groups. Returns "" when all tracked stats are zero.
func FormatPlayerStatLine(p espn.PlayerBoxStats) string {
	pass := formatPassingLine(p.Passing)
	rush := formatRushingLine(p.Rushing)
	rec := formatReceivingLine(p.Receiving)

	yardGroups := 0
	if pass != "" {
		yardGroups++
	}
	if rush != "" {
		yardGroups++
	}
	if rec != "" {
		yardGroups++
	}
	labelYards := yardGroups > 1

	var groups []string
	if pass != "" {
		groups = append(groups, applyYardLabel(pass, "pass yds", labelYards))
	}
	if rush != "" {
		groups = append(groups, applyYardLabel(rush, "rush yds", labelYards))
	}
	if rec != "" {
		groups = append(groups, applyYardLabel(rec, "rec yds", labelYards))
	}
	if kick := formatKickingLine(p.Kicking); kick != "" {
		groups = append(groups, kick)
	}
	if def := formatDefenseLine(p.Defense); def != "" {
		groups = append(groups, def)
	}
	return strings.Join(groups, " · ")
}

func applyYardLabel(line, label string, qualify bool) string {
	if !qualify {
		return line
	}
	return strings.Replace(line, " yds", " "+label, 1)
}

func formatPassingLine(p espn.PassingStats) string {
	if p.Completions == 0 && p.PassingAttempts == 0 &&
		p.PassingYards == 0 && p.PassingTDs == 0 && p.Interceptions == 0 {
		return ""
	}
	var parts []string
	if p.Completions > 0 || p.PassingAttempts > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", p.Completions, p.PassingAttempts))
	}
	if p.PassingYards != 0 || len(parts) > 0 {
		parts = append(parts, fmt.Sprintf("%d yds", p.PassingYards))
	}
	if p.PassingTDs > 0 {
		parts = append(parts, fmt.Sprintf("%d TD", p.PassingTDs))
	}
	if p.Interceptions > 0 {
		parts = append(parts, fmt.Sprintf("%d INT", p.Interceptions))
	}
	return strings.Join(parts, ", ")
}

func formatRushingLine(r espn.RushingStats) string {
	if r.RushingAttempts == 0 && r.RushingYards == 0 && r.RushingTDs == 0 {
		return ""
	}
	var parts []string
	if r.RushingAttempts > 0 {
		parts = append(parts, fmt.Sprintf("%d rush", r.RushingAttempts))
	}
	if r.RushingYards != 0 || r.RushingAttempts > 0 {
		parts = append(parts, fmt.Sprintf("%d yds", r.RushingYards))
	}
	if r.RushingTDs > 0 {
		parts = append(parts, fmt.Sprintf("%d TD", r.RushingTDs))
	}
	return strings.Join(parts, ", ")
}

func formatReceivingLine(r espn.ReceivingStats) string {
	if r.Receptions == 0 && r.Targets == 0 && r.ReceivingYards == 0 && r.ReceivingTDs == 0 {
		return ""
	}
	var parts []string
	if r.Receptions > 0 || r.Targets > 0 {
		parts = append(parts, fmt.Sprintf("%d rec", r.Receptions))
	}
	if r.Targets > 0 {
		parts = append(parts, fmt.Sprintf("%d tgt", r.Targets))
	}
	if r.ReceivingYards != 0 || r.Receptions > 0 {
		parts = append(parts, fmt.Sprintf("%d yds", r.ReceivingYards))
	}
	if r.ReceivingTDs > 0 {
		parts = append(parts, fmt.Sprintf("%d TD", r.ReceivingTDs))
	}
	return strings.Join(parts, ", ")
}

func formatKickingLine(k espn.KickingStats) string {
	if k.FieldGoalsMade == 0 && k.ExtraPointsMade == 0 && k.TotalKickingPoints == 0 {
		return ""
	}
	var parts []string
	if k.FieldGoalsMade > 0 {
		parts = append(parts, fmt.Sprintf("%d FG", k.FieldGoalsMade))
	}
	if k.ExtraPointsMade > 0 {
		parts = append(parts, fmt.Sprintf("%d XP", k.ExtraPointsMade))
	}
	if k.TotalKickingPoints > 0 {
		parts = append(parts, fmt.Sprintf("%d pts", k.TotalKickingPoints))
	}
	return strings.Join(parts, ", ")
}

func formatDefenseLine(d espn.DefensiveStats) string {
	if d.TotalTackles == 0 && d.SoloTackles == 0 && d.Sacks == 0 {
		return ""
	}
	var parts []string
	if d.TotalTackles > 0 {
		tkl := fmt.Sprintf("%d tkl", d.TotalTackles)
		if d.SoloTackles > 0 && d.SoloTackles != d.TotalTackles {
			tkl = fmt.Sprintf("%d tkl (%d solo)", d.TotalTackles, d.SoloTackles)
		}
		parts = append(parts, tkl)
	} else if d.SoloTackles > 0 {
		parts = append(parts, fmt.Sprintf("%d solo", d.SoloTackles))
	}
	if d.Sacks > 0 {
		unit := "sacks"
		if d.Sacks == 1 {
			unit = "sack"
		}
		parts = append(parts, fmt.Sprintf("%s %s", formatFloat(d.Sacks), unit))
	}
	return strings.Join(parts, ", ")
}

func playerStatLineForLeg(leg db.Leg, box *espn.BoxScore) string {
	if box == nil || !box.HasStats {
		return ""
	}
	market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if !db.IsPlayerMarket(market) {
		return ""
	}
	playerID := strings.TrimSpace(derefString(leg.PlayerID))
	normName := db.NormalizePlayerName(derefString(leg.PlayerName))
	if playerID == "" && normName == "" {
		return ""
	}
	team := derefString(leg.Team)
	if strings.TrimSpace(team) == "" {
		_, team = db.StripPlayerTag(derefString(leg.PlayerName))
	}
	player, found := grader.FindPlayer(box.Players, playerID, normName, team)
	if !found {
		return ""
	}
	return FormatPlayerStatLine(player)
}
