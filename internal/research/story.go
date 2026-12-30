package research

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	sigpkg "github.com/kalverra/parlay-club/internal/signals"
)

// DriverTone classifies a story driver's semantic emphasis.
type DriverTone string

// Supported driver tones.
const (
	DriverToneNeutral  DriverTone = ""
	DriverTonePositive DriverTone = "positive"
	DriverToneWarning  DriverTone = "warning"
)

// BetStory is the deterministic explanation of why a bet's line sits where it
// does, shared by the inline preview and the detailed bet research page.
type BetStory struct {
	Thesis  string
	Drivers []Driver
}

// DriverKey identifies a story driver's kind independently of its display
// label, so callers can filter drivers without matching display text.
type DriverKey string

// Supported driver keys.
const (
	DriverKeyLastFiveMedian DriverKey = "last_five_median"
	DriverKeyRoleUsage      DriverKey = "role_usage"
	DriverKeySignalVsNoise  DriverKey = "signal_vs_noise"
	DriverKeyTeamOffense    DriverKey = "team_offense"
	DriverKeyInjuryReport   DriverKey = "injury_report"
	DriverKeyWeather        DriverKey = "weather"
	DriverKeyMatchupRank    DriverKey = "matchup_rank"
)

// Driver is one plain fact about the number behind a bet: the forecast, the
// player's injury status, the last-5 median against the line, or the opponent's
// matchup rank. These are facts, not scores.
type Driver struct {
	Key    DriverKey
	Label  string
	Value  string
	Detail string
	Tone   DriverTone
}

// PassIntExpectation summarizes actual interceptions against expected
// interceptions across weeks that carry an expected value.
type PassIntExpectation struct {
	Actual   int
	Expected float64
	Weeks    int
}

// buildPassIntExpectation aggregates actual and expected interceptions for a
// player's loaded weeks. Fewer than three qualifying weeks returns nil so the
// story leaves out noisy small samples.
func buildPassIntExpectation(weeks []db.NFLversePlayerWeek) *PassIntExpectation {
	var (
		actual   int
		expected float64
		count    int
	)
	for _, w := range weeks {
		if w.ExpPassInts <= 0 {
			continue
		}
		actual += w.PassInts
		expected += w.ExpPassInts
		count++
	}
	if count < 3 {
		return nil
	}
	return &PassIntExpectation{Actual: actual, Expected: expected, Weeks: count}
}

// PropBar holds the L5 median vs. comparison line geometry for player props.
type PropBar struct {
	Median    float64
	Line      float64
	HitRate   string
	LinePct   int
	MedianPct int
	Favorable bool
}

// BuildLineStory collects the deterministic "Why this line is here" thesis and
// up to six neutral drivers behind the bet's number from cached SQLite context.
// It never scores anything.
func BuildLineStory(
	game db.Game,
	bet board.Row,
	player *PlayerReport,
	team *TeamBetContext,
	analyzed analyzer.Game,
	signals analyzer.PlayerStats,
) BetStory {
	drivers := make([]Driver, 0, 6)
	if db.IsPlayerMarket(bet.Market) || player != nil {
		if row, ok := lineContextMedian(player); ok {
			drivers = append(drivers, row)
		}
		if row, ok := lineContextRoleAndUsage(bet, player, analyzed, signals); ok {
			drivers = append(drivers, row)
		}
		if row, ok := lineContextSignalVsNoise(bet, signals); ok {
			drivers = append(drivers, row)
		}
		if row, ok := lineContextPassIntExpected(bet, player); ok {
			drivers = append(drivers, row)
		}
		if player != nil {
			drivers = append(drivers, lineContextInjury(player))
		}
	} else {
		if row, ok := lineContextGameOffense(bet, team); ok {
			drivers = append(drivers, row)
		}
		if row, ok := lineContextGameInjuries(team); ok {
			drivers = append(drivers, row)
		}
	}
	if row, ok := lineContextMatchup(player, team, bet, analyzed); ok {
		drivers = append(drivers, row)
	}
	if row, ok := lineContextWeather(game); ok {
		drivers = append(drivers, row)
	}
	if len(drivers) > 5 {
		filtered := make([]Driver, 0, len(drivers))
		for _, d := range drivers {
			if d.Label == "Injury report" && d.Value == "No designation" {
				continue
			}
			filtered = append(filtered, d)
		}
		drivers = filtered
	}
	if len(drivers) > 6 {
		drivers = drivers[:6]
	}
	return BetStory{
		Thesis:  buildBetThesis(game, bet, player, team, analyzed, signals),
		Drivers: drivers,
	}
}

// BuildPropBar computes the visual L5 median vs. comparison line bar geometry
// for player props when both values are present.
func BuildPropBar(bet board.Row, player *PlayerReport) *PropBar {
	if player == nil || player.L5Median == nil || player.ComparisonLine == nil {
		return nil
	}
	median := *player.L5Median
	line := *player.ComparisonLine
	minVal := min(median, line)
	maxVal := max(median, line)
	span := maxVal - minVal
	pad := max(span*0.8, 2.0)
	lo := minVal - pad
	if minVal >= 0 && lo < 0 {
		lo = 0
	}
	hi := maxVal + pad
	scale := hi - lo
	if scale <= 0 {
		scale = 1
	}
	toPct := func(v float64) int {
		pct := int(math.Round(((v - lo) / scale) * 100))
		if pct < 10 {
			return 10
		}
		if pct > 90 {
			return 90
		}
		return pct
	}
	favorable := median > line
	if strings.EqualFold(bet.Side, "UNDER") {
		favorable = median < line
	}
	var hitRate string
	if player.L5Total > 0 {
		hitRate = fmt.Sprintf("%d/%d", player.L5Hits, player.L5Total)
	}
	return &PropBar{
		Median:    median,
		Line:      line,
		HitRate:   hitRate,
		LinePct:   toPct(line),
		MedianPct: toPct(median),
		Favorable: favorable,
	}
}

func lineContextSignalVsNoise(bet board.Row, signals analyzer.PlayerStats) (Driver, bool) {
	ewma := signals.EWMA
	if ewma == nil || ewma.GamesPlayed < 3 {
		return Driver{}, false
	}

	var actual, exp float64
	var unit string
	var isTD, includeCPOE bool

	switch strings.ToUpper(strings.TrimSpace(bet.Market)) {
	case market.PassYds:
		actual, exp, unit, includeCPOE = ewma.PassYds, ewma.ExpPassYds, "yds/g", true
	case market.RushYds:
		actual, exp, unit = ewma.RushYds, ewma.ExpRushYds, "rush yds/g"
	case market.RecYds:
		actual, exp, unit = ewma.RecYds, ewma.ExpRecYds, "rec yds/g"
	case market.RushRecYds:
		actual, exp, unit = ewma.RushYds+ewma.RecYds, ewma.ExpRushYds+ewma.ExpRecYds, "yds/g"
	case market.Receptions:
		actual, exp, unit = ewma.Receptions, ewma.ExpReceptions, "rec/g"
	case market.PassTDs:
		actual, exp, unit, isTD, includeCPOE = ewma.PassTDs, ewma.ExpPassTDs, "TD/g", true, true
	case market.RushTDs:
		actual, exp, unit, isTD = ewma.RushTDs, ewma.ExpRushTDs, "TD/g", true
	case market.RecTDs:
		actual, exp, unit, isTD = ewma.RecTDs, ewma.ExpRecTDs, "TD/g", true
	case market.AnytimeTD:
		actual, exp, unit, isTD = ewma.RushTDs+ewma.RecTDs, ewma.ExpRushTDs+ewma.ExpRecTDs, "TD/g", true
	default:
		return Driver{}, false
	}

	if exp <= 0 {
		return Driver{}, false
	}

	var value, detail string
	if isTD {
		value = fmt.Sprintf("%.1f vs %.1f exp %s", actual, exp, unit)
		diff := actual - exp
		switch {
		case diff >= 0.35:
			detail = "Scoring above expected TD rate—short-term touchdown variance ran hot."
		case diff <= -0.35:
			detail = "Scoring below expected TD rate—red-zone volume sits ahead of box scores."
		default:
			detail = "Tracking expected TD opportunity closely."
		}
	} else {
		if unit == "rec/g" {
			value = fmt.Sprintf("%.1f vs %.1f exp %s", actual, exp, unit)
		} else {
			value = fmt.Sprintf("%.0f vs %.0f exp %s", actual, exp, unit)
		}
		relDiff := (actual - exp) / exp
		switch {
		case relDiff >= 0.15:
			detail = "Running above expected opportunity—recent box scores ran hot."
		case relDiff <= -0.15:
			detail = "Trailing expected opportunity—volume sits ahead of recent box scores."
		default:
			detail = "Tracking expected opportunity closely."
		}
	}

	if includeCPOE && ewma.CPOE != 0 {
		value += fmt.Sprintf(" · %+.1f%% CPOE", ewma.CPOE)
	}

	return Driver{
		Key:    DriverKeySignalVsNoise,
		Label:  "Signal vs. noise",
		Value:  value,
		Detail: detail,
		Tone:   DriverToneNeutral,
	}, true
}

func lineContextPassIntExpected(bet board.Row, player *PlayerReport) (Driver, bool) {
	if player == nil || player.PassIntExpectation == nil ||
		strings.ToUpper(strings.TrimSpace(bet.Market)) != market.PassInt {
		return Driver{}, false
	}
	ctx := player.PassIntExpectation
	if ctx.Weeks < 3 || ctx.Expected <= 0 {
		return Driver{}, false
	}
	actualPerGame := float64(ctx.Actual) / float64(ctx.Weeks)
	expectedPerGame := ctx.Expected / float64(ctx.Weeks)
	diff := actualPerGame - expectedPerGame
	var detail string
	switch {
	case diff >= 0.35:
		detail = "Interceptions ran above expected—turnover variance can swing either way."
	case diff <= -0.35:
		detail = "Interceptions ran below expected—turnover variance can swing either way."
	default:
		detail = "Tracking expected interception opportunity closely."
	}
	return Driver{
		Key:    DriverKeySignalVsNoise,
		Label:  "Signal vs. noise",
		Value:  fmt.Sprintf("%.1f vs %.1f exp INTs/g", actualPerGame, expectedPerGame),
		Detail: detail,
		Tone:   DriverToneNeutral,
	}, true
}

func lineContextRoleAndUsage(
	bet board.Row,
	player *PlayerReport,
	analyzed analyzer.Game,
	signals analyzer.PlayerStats,
) (Driver, bool) {
	pos := db.NormalizePosition(bet.Position)
	if pos == "" && player != nil {
		pos = db.NormalizePosition(player.Position)
	}
	if pos == "" {
		pos = db.NormalizePosition(signals.Position)
	}
	teamCode := bet.Team
	if teamCode == "" && player != nil {
		teamCode = player.Team
	}

	usageParts := usageSummaryParts(pos, player, signals)
	outTeammates := sigpkg.OutSamePosTeammates(analyzed, teamCode, pos, bet.PlayerID, bet.PlayerName)

	if len(usageParts) == 0 && len(outTeammates) == 0 {
		return Driver{}, false
	}

	var value, detail string
	switch {
	case len(usageParts) > 0 && len(outTeammates) > 0:
		value = strings.Join(usageParts, " · ")
		detail = fmt.Sprintf("%s (%s) out.", strings.Join(outTeammates, ", "), pos)
	case len(outTeammates) > 0:
		value = strings.Join(outTeammates, ", ") + " out"
		detail = fmt.Sprintf("Same-position %s teammate listed Out.", pos)
	default:
		value = strings.Join(usageParts, " · ")
		detail = "Recent usage across the last three games."
	}
	return Driver{
		Key:    DriverKeyRoleUsage,
		Label:  "Role & usage",
		Value:  value,
		Detail: detail,
	}, true
}

func usageSummaryParts(pos string, player *PlayerReport, signals analyzer.PlayerStats) []string {
	var parts []string
	if signals.Usage != nil {
		snap := signals.Usage.EffectiveSnapAvg()
		ts := signals.Usage.EffectiveTargetShare()
		carries := signals.Usage.AverageCarries()
		if snap > 0 {
			parts = append(parts, fmt.Sprintf("%.0f%% snaps", snap*100))
		}
		switch pos {
		case "WR", "TE":
			if ts > 0 {
				parts = append(parts, fmt.Sprintf("%.1f%% target share", ts*100))
			}
		case "RB":
			if carries > 0 {
				parts = append(parts, fmt.Sprintf("%.1f carries/g", carries))
			} else if ts > 0 {
				parts = append(parts, fmt.Sprintf("%.1f%% target share", ts*100))
			}
		case "QB":
			if carries > 0 {
				parts = append(parts, fmt.Sprintf("%.1f carries/g", carries))
			}
		default:
			if ts > 0 {
				parts = append(parts, fmt.Sprintf("%.1f%% target share", ts*100))
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	if player != nil {
		for _, tile := range player.UsageTiles {
			if strings.HasPrefix(tile.Label, "Opp ") || tile.Value == "" || tile.Value == "--" {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s %s", tile.Value, tile.Label))
			if len(parts) == 2 {
				break
			}
		}
	}
	return parts
}

func lineContextGameOffense(bet board.Row, team *TeamBetContext) (Driver, bool) {
	if team == nil {
		return Driver{}, false
	}
	if bet.Team != "" {
		for _, side := range team.Teams {
			if side.Team != bet.Team || !side.HasEPA {
				continue
			}
			return Driver{
				Key:    DriverKeyTeamOffense,
				Label:  "Team offense",
				Value:  fmt.Sprintf("Pass %s · Rush %s", side.OffPass, side.OffRush),
				Detail: side.Team + " offensive EPA ranks.",
				Tone:   offenseTone(side.OffPass, side.OffRush),
			}, true
		}
		return Driver{}, false
	}
	if len(team.Teams) == 2 && team.Teams[0].HasEPA && team.Teams[1].HasEPA {
		away, home := team.Teams[0], team.Teams[1]
		return Driver{
			Key:   DriverKeyTeamOffense,
			Label: "Team offense",
			Value: fmt.Sprintf(
				"%s %s/%s · %s %s/%s",
				away.Team,
				away.OffPass,
				away.OffRush,
				home.Team,
				home.OffPass,
				home.OffRush,
			),
			Detail: "Pass / rush offensive EPA ranks.",
		}, true
	}
	return Driver{}, false
}

func lineContextGameInjuries(team *TeamBetContext) (Driver, bool) {
	if team == nil || len(team.Injuries) == 0 {
		return Driver{}, false
	}
	var notes []string
	for _, group := range team.Injuries {
		for _, inj := range group.Injuries {
			if inj.FullName == "" || inj.Status == "" {
				continue
			}
			var label string
			if group.Abbreviation != "" {
				label = fmt.Sprintf("%s (%s %s)", inj.FullName, group.Abbreviation, inj.Status)
			} else {
				label = fmt.Sprintf("%s (%s)", inj.FullName, inj.Status)
			}
			notes = append(notes, label)
			if len(notes) == 2 {
				break
			}
		}
		if len(notes) == 2 {
			break
		}
	}
	if len(notes) == 0 {
		return Driver{}, false
	}
	return Driver{
		Key:    DriverKeyInjuryReport,
		Label:  "Injury report",
		Value:  strings.Join(notes, " · "),
		Detail: "Key designations on the latest report.",
		Tone:   DriverToneWarning,
	}, true
}

func offenseTone(passRank, rushRank string) DriverTone {
	for _, r := range []string{passRank, rushRank} {
		if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(r), "#")); err == nil && n > 0 && n <= 10 {
			return DriverTonePositive
		}
	}
	return DriverToneNeutral
}

func buildBetThesis(
	game db.Game,
	bet board.Row,
	player *PlayerReport,
	team *TeamBetContext,
	analyzed analyzer.Game,
	signals analyzer.PlayerStats,
) string {
	if db.IsPlayerMarket(bet.Market) || player != nil {
		return buildPlayerBetThesis(game, bet, player, analyzed, signals)
	}
	return buildGameBetThesis(game, bet, team, analyzed)
}

func buildPlayerBetThesis(
	game db.Game,
	bet board.Row,
	player *PlayerReport,
	analyzed analyzer.Game,
	signals analyzer.PlayerStats,
) string {
	pos := db.NormalizePosition(bet.Position)
	if pos == "" && player != nil {
		pos = db.NormalizePosition(player.Position)
	}
	teamCode := bet.Team
	if teamCode == "" && player != nil {
		teamCode = player.Team
	}
	outTeammates := sigpkg.OutSamePosTeammates(analyzed, teamCode, pos, bet.PlayerID, bet.PlayerName)

	var formClause string
	if player != nil && player.L5Median != nil {
		formClause = fmt.Sprintf("a %s L5 median", formatNumber(*player.L5Median))
	}

	var defClause string
	if split, rank, ok := analyzer.MatchupDefenseRank(bet.Market, analyzed.OpponentEPA(bet.Team)); ok && rank > 0 {
		defClause = fmt.Sprintf("a #%d %s defense", rank, split)
	} else if player != nil && player.OppOverallRank > 0 {
		defClause = fmt.Sprintf("a #%d defense", player.OppOverallRank)
	} else if player != nil && player.OppPosRank > 0 {
		defClause = fmt.Sprintf("a #%d defense vs %s", player.OppPosRank, pos)
	}

	var roleClause string
	if len(outTeammates) > 0 {
		roleClause = fmt.Sprintf("with %s out", outTeammates[0])
	} else if parts := usageSummaryParts(pos, player, signals); len(parts) > 0 {
		roleClause = "on " + parts[0]
	}

	var weatherClause string
	if !game.Indoor && ((game.WindMPH != nil && *game.WindMPH >= 12) || (game.PrecipIN != nil && *game.PrecipIN > 0)) {
		if text := betWeatherText(game); text != "" {
			weatherClause = "in " + text
		}
	}

	var sentence string
	switch {
	case formClause != "" && defClause != "":
		sentence = fmt.Sprintf("Line sits near %s against %s", formClause, defClause)
	case formClause != "":
		sentence = "Line sits near " + formClause
	case defClause != "":
		sentence = "Line reflects " + defClause
	case roleClause != "":
		trimmed := strings.TrimPrefix(roleClause, "with ")
		trimmed = strings.TrimPrefix(trimmed, "on ")
		sentence = "Line reflects " + trimmed
		roleClause = ""
	case weatherClause != "":
		sentence = "Line accounts for " + strings.TrimPrefix(weatherClause, "in ")
		weatherClause = ""
	default:
		return "Line reflects cached market consensus across available sportsbooks."
	}

	if roleClause != "" {
		sentence += " " + roleClause
	} else if weatherClause != "" {
		sentence += " " + weatherClause
	}
	return sentence + "."
}

func buildGameBetThesis(
	game db.Game,
	bet board.Row,
	team *TeamBetContext,
	analyzed analyzer.Game,
) string {
	var parts []string
	if team != nil && bet.Team != "" {
		var oppTeam string
		var oppDef string
		var ownOff string
		for _, side := range team.Teams {
			if !side.HasEPA {
				continue
			}
			if side.Team == bet.Team {
				ownOff = fmt.Sprintf("%s (%s pass / %s rush off)", side.Team, side.OffPass, side.OffRush)
			} else if side.Team != "" {
				oppTeam = side.Team
				oppDef = side.DefOverall
			}
		}
		if ownOff != "" && oppDef != "" && oppDef != "—" {
			parts = append(parts, fmt.Sprintf("Line pairs %s against %s %s defense", ownOff, oppTeam, oppDef))
		} else if oppDef != "" && oppDef != "—" {
			parts = append(parts, fmt.Sprintf("Line matches %s against %s %s defense", bet.Team, oppTeam, oppDef))
		}
	} else if team != nil && len(team.Teams) == 2 && team.Teams[0].HasEPA && team.Teams[1].HasEPA {
		away, home := team.Teams[0], team.Teams[1]
		parts = append(parts, fmt.Sprintf("Total pairs %s/%s defenses (%s %s, %s %s)",
			away.Team, home.Team, away.Team, away.DefOverall, home.Team, home.DefOverall))
	}

	if len(parts) == 0 {
		if _, rank, ok := analyzer.MatchupDefenseRank(bet.Market, analyzed.OpponentEPA(bet.Team)); ok && rank > 0 {
			parts = append(parts, fmt.Sprintf("Line reflects a #%d opponent defense", rank))
		}
	}
	if len(parts) == 0 {
		if text := betWeatherText(game); text != "" && !game.Indoor {
			return fmt.Sprintf("Line accounts for %s at kickoff.", text)
		}
		return "Line reflects cached market consensus across available sportsbooks."
	}

	if !game.Indoor && ((game.WindMPH != nil && *game.WindMPH >= 12) || (game.PrecipIN != nil && *game.PrecipIN > 0)) {
		if text := betWeatherText(game); text != "" {
			parts = append(parts, "in "+text)
		}
	}
	return strings.Join(parts, " ") + "."
}

func lineContextWeather(game db.Game) (Driver, bool) {
	if game.Indoor {
		return Driver{
			Key:    DriverKeyWeather,
			Label:  "Weather",
			Value:  "Indoor",
			Detail: "No wind or rain in the forecast.",
		}, true
	}
	text := betWeatherText(game)
	if text == "" {
		return Driver{}, false
	}
	return Driver{
		Key:    DriverKeyWeather,
		Label:  "Weather",
		Value:  text,
		Detail: "Forecast at kickoff.",
	}, true
}

func lineContextInjury(player *PlayerReport) Driver {
	status := strings.TrimSpace(player.InjuryStatus)
	if status == "" {
		return Driver{
			Key:    DriverKeyInjuryReport,
			Label:  "Injury report",
			Value:  "No designation",
			Detail: "No injury status on the latest report.",
		}
	}
	return Driver{
		Key:    DriverKeyInjuryReport,
		Label:  "Injury report",
		Value:  status,
		Detail: fmt.Sprintf("Latest status for %s.", player.Name),
		Tone:   DriverToneWarning,
	}
}

func lineContextMedian(player *PlayerReport) (Driver, bool) {
	if player == nil || player.L5Median == nil {
		return Driver{}, false
	}
	median := formatNumber(*player.L5Median)
	marketName := strings.TrimSpace(player.ActiveMarketName)
	if player.ComparisonLine != nil {
		lineStr := formatNumber(*player.ComparisonLine)
		detail := "Line " + lineStr
		if player.L5Total > 0 {
			detail += fmt.Sprintf(" · %d/%d over in L5", player.L5Hits, player.L5Total)
		}
		if marketName != "" {
			detail += " · " + marketName
		}
		return Driver{
			Key:    DriverKeyLastFiveMedian,
			Label:  "Last-5 median",
			Value:  fmt.Sprintf("%s vs. %s", median, lineStr),
			Detail: detail,
		}, true
	}
	detail := "Median across the last five games."
	if marketName != "" {
		detail = marketName + " median across the last five games."
	}
	return Driver{
		Key:    DriverKeyLastFiveMedian,
		Label:  "Last-5 median",
		Value:  median,
		Detail: detail,
	}, true
}

func lineContextMatchup(
	player *PlayerReport,
	team *TeamBetContext,
	bet board.Row,
	analyzed analyzer.Game,
) (Driver, bool) {
	if player != nil {
		var label string
		normPos := db.NormalizePosition(player.Position)
		if player.OppPosRank > 0 && normPos != "" {
			label = fmt.Sprintf("vs %s #%d", normPos, player.OppPosRank)
		} else if player.OppOverallRank > 0 {
			label = fmt.Sprintf("Def #%d", player.OppOverallRank)
		}
		if label != "" {
			detail := "Opponent's defense by EPA allowed."
			if player.Matchup != nil && player.Matchup.Opponent != "" {
				detail = player.Matchup.Opponent + " defense by EPA allowed."
			}
			return Driver{
				Key:    DriverKeyMatchupRank,
				Label:  "Matchup rank",
				Value:  label,
				Detail: detail,
			}, true
		}
	}
	if split, rank, ok := analyzer.MatchupDefenseRank(bet.Market, analyzed.OpponentEPA(bet.Team)); ok {
		return Driver{
			Key:    DriverKeyMatchupRank,
			Label:  "Matchup rank",
			Value:  fmt.Sprintf("#%d vs %s", rank, split),
			Detail: "Opponent's defense by EPA allowed.",
		}, true
	}
	return lineContextTeamMatchup(team)
}

func lineContextTeamMatchup(team *TeamBetContext) (Driver, bool) {
	if team == nil {
		return Driver{}, false
	}
	for _, side := range team.Teams {
		if side.Team == "" || side.Team == team.BetTeam {
			continue
		}
		if !side.HasEPA || side.DefOverall == "" || side.DefOverall == "—" {
			continue
		}
		return Driver{
			Key:    DriverKeyMatchupRank,
			Label:  "Matchup rank",
			Value:  fmt.Sprintf("%s defense %s", side.Team, side.DefOverall),
			Detail: "Overall defensive rank by EPA allowed.",
		}, true
	}
	return Driver{}, false
}
