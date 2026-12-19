package progress

import (
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// PlaySentiment classifies whether a notable play helps, hurts, has mixed
// impact on, or is neutral for the parlay legs on that game.
type PlaySentiment string

// PlaySentiment values for notable plays and per-leg impacts.
const (
	SentimentHelps   PlaySentiment = "helps"
	SentimentHurts   PlaySentiment = "hurts"
	SentimentMixed   PlaySentiment = "mixed"
	SentimentNeutral PlaySentiment = "neutral"
)

// PlayLegImpact describes how a single play affects one matched parlay leg.
type PlayLegImpact struct {
	LegID     int64
	Selection string        // e.g. "BUF -3.5" or "Josh Allen Over 245.5 Pass Yds"
	Sentiment PlaySentiment // helps, hurts, or neutral
	Summary   string        // e.g. "Helps BUF -3.5", "+18 yds · Josh Allen Over 245.5 Pass Yds"
}

// NotablePlay represents a play from BoxScore.Plays that matched one or more
// parlay legs in the game, positioned on the 4-quarter timeline.
type NotablePlay struct {
	ID          string
	Period      int
	Clock       string
	ClockLabel  string
	GamePct     float64 // 0..100 position on the 4-quarter timeline
	Text        string
	Type        string
	TeamAbbrev  string
	Yards       int
	ScoringPlay bool
	Turnover    bool
	Sentiment   PlaySentiment
	Impacts     []PlayLegImpact
}

type legPlayMatcher struct {
	legID      int64
	selection  string
	market     string
	side       string
	isTeamGame bool
	team       string
	patterns   []string
}

// NotablePlaysForLegs returns the subset of box.Plays that match at least one
// leg in legs, preserving play order and computing each play's GamePct on the
// 4-quarter timeline along with per-leg impacts and net parlay sentiment.
func NotablePlaysForLegs(box *espn.BoxScore, legs []db.Leg) []NotablePlay {
	if box == nil || len(box.Plays) == 0 || len(legs) == 0 {
		return nil
	}

	matchers := buildLegPlayMatchers(box, legs)
	if len(matchers) == 0 {
		return nil
	}

	var out []NotablePlay
	for _, p := range box.Plays {
		impacts := matchPlayImpacts(matchers, p)
		if len(impacts) == 0 {
			continue
		}
		period := p.Period
		clock := p.Clock
		gamePct := clamp((1.0-RemainingFraction(db.GameLive, &period, &clock))*100, 0, 100)
		out = append(out, NotablePlay{
			ID:          p.ID,
			Period:      p.Period,
			Clock:       p.Clock,
			ClockLabel:  ClockLabel(db.GameLive, &period, &clock),
			GamePct:     gamePct,
			Text:        p.Text,
			Type:        p.Type,
			TeamAbbrev:  p.TeamAbbrev,
			Yards:       p.Yards,
			ScoringPlay: p.ScoringPlay,
			Turnover:    p.Turnover,
			Sentiment:   aggregateSentiment(impacts),
			Impacts:     impacts,
		})
	}
	return out
}

func buildLegPlayMatchers(box *espn.BoxScore, legs []db.Leg) []legPlayMatcher {
	matchers := make([]legPlayMatcher, 0, len(legs))
	for _, leg := range legs {
		market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
		selection := strings.TrimSpace(leg.Selection)
		side := normalizePlaySide(market, derefString(leg.Side))
		switch market {
		case "SPREAD", "ML", "TOTAL", "TEAM_TOTAL":
			team := resolveLegTeam(leg)
			matchers = append(matchers, legPlayMatcher{
				legID:      leg.ID,
				selection:  selection,
				market:     market,
				side:       side,
				team:       team,
				isTeamGame: true,
			})
		default:
			if !db.IsPlayerMarket(market) {
				continue
			}
			m, ok := buildPlayerPlayMatcher(market, side, selection, leg, box)
			if ok {
				matchers = append(matchers, m)
			}
		}
	}
	return matchers
}

func normalizePlaySide(market, rawSide string) string {
	side := strings.ToUpper(strings.TrimSpace(rawSide))
	switch side {
	case "OVER", "UNDER":
		return side
	case "YES":
		if market == "ANYTIME_TD" {
			return "OVER"
		}
	case "NO":
		if market == "ANYTIME_TD" {
			return "UNDER"
		}
	case "":
		if market == "ANYTIME_TD" || db.IsPlayerMarket(market) {
			return "OVER"
		}
	}
	return ""
}

func resolveLegTeam(leg db.Leg) string {
	if team := strings.ToUpper(strings.TrimSpace(derefString(leg.Team))); team != "" {
		return team
	}
	fields := strings.Fields(strings.TrimSpace(leg.Selection))
	if len(fields) == 0 {
		return ""
	}
	first := strings.ToUpper(fields[0])
	if len(first) < 2 || len(first) > 3 {
		return ""
	}
	for i := range len(first) {
		if first[i] < 'A' || first[i] > 'Z' {
			return ""
		}
	}
	switch first {
	case "ML", "TT", "NO", "YES", "TD":
		return ""
	}
	return first
}

func buildPlayerPlayMatcher(market, side, selection string, leg db.Leg, box *espn.BoxScore) (legPlayMatcher, bool) {
	playerID := strings.TrimSpace(derefString(leg.PlayerID))
	rawName := derefString(leg.PlayerName)
	normName := db.NormalizePlayerName(rawName)

	team := strings.TrimSpace(derefString(leg.Team))
	if team == "" {
		_, team = db.StripPlayerTag(rawName)
	}

	if box != nil && len(box.Players) > 0 && (playerID != "" || normName != "") {
		if player, found := grader.FindPlayer(box.Players, playerID, normName, team); found {
			if normName == "" {
				normName = db.NormalizePlayerName(player.DisplayName)
			}
			if team == "" {
				team = strings.TrimSpace(player.TeamAbbrev)
			}
		}
	}

	patterns := playerNamePatterns(normName)
	if len(patterns) == 0 {
		return legPlayMatcher{}, false
	}

	return legPlayMatcher{
		legID:     leg.ID,
		selection: selection,
		market:    market,
		side:      side,
		team:      strings.ToUpper(team),
		patterns:  patterns,
	}, true
}

func matchPlayImpacts(matchers []legPlayMatcher, p espn.Play) []PlayLegImpact {
	lowerType := strings.ToLower(strings.TrimSpace(p.Type))
	var fullCompact string
	var compactLoaded bool
	var impacts []PlayLegImpact

	for _, m := range matchers {
		if m.isTeamGame {
			if !p.ScoringPlay && !p.Turnover {
				continue
			}
			if m.market == "TEAM_TOTAL" && m.team != "" && p.TeamAbbrev != "" &&
				!strings.EqualFold(m.team, p.TeamAbbrev) {
				continue
			}
			impacts = append(impacts, evaluateTeamGameImpact(m, p))
			continue
		}

		if !isDefensiveMarket(m.market) && m.team != "" && p.TeamAbbrev != "" &&
			!strings.EqualFold(m.team, p.TeamAbbrev) {
			continue
		}
		if !playMatchesPlayerMarket(m.market, lowerType, p) {
			continue
		}

		if !compactLoaded {
			fullCompact = compactPlayText(p.Text)
			compactLoaded = true
		}
		targetText := scopedPlayText(m.market, lowerType, p.Text, fullCompact)
		matched := false
		for _, pat := range m.patterns {
			if containsBounded(targetText, pat) {
				matched = true
				break
			}
		}
		if matched {
			impacts = append(impacts, evaluatePlayerImpact(m, lowerType, p))
		}
	}
	return impacts
}

func evaluateTeamGameImpact(m legPlayMatcher, p espn.Play) PlayLegImpact {
	label := legImpactLabel(m)
	impact := PlayLegImpact{
		LegID:     m.legID,
		Selection: m.selection,
		Sentiment: SentimentNeutral,
		Summary:   "Notable play · " + label,
	}

	switch m.market {
	case "SPREAD", "ML":
		if m.team == "" || p.TeamAbbrev == "" {
			return impact
		}
		backedTeam := strings.EqualFold(p.TeamAbbrev, m.team)
		if p.ScoringPlay {
			if backedTeam {
				impact.Sentiment = SentimentHelps
				impact.Summary = "Scoring play helps " + label
			} else {
				impact.Sentiment = SentimentHurts
				impact.Summary = "Opponent score hurts " + label
			}
			return impact
		}
		if p.Turnover {
			if backedTeam {
				impact.Sentiment = SentimentHurts
				impact.Summary = "Turnover hurts " + label
			} else {
				impact.Sentiment = SentimentHelps
				impact.Summary = "Opponent turnover helps " + label
			}
			return impact
		}

	case "TOTAL", "TEAM_TOTAL":
		if m.side != "OVER" && m.side != "UNDER" {
			return impact
		}
		if m.market == "TEAM_TOTAL" && (m.team == "" || p.TeamAbbrev == "") {
			return impact
		}
		isOver := m.side == "OVER"
		if p.ScoringPlay {
			if isOver {
				impact.Sentiment = SentimentHelps
				impact.Summary = "Scoring play helps " + label
			} else {
				impact.Sentiment = SentimentHurts
				impact.Summary = "Scoring play hurts " + label
			}
			return impact
		}
		if p.Turnover {
			if isOver {
				impact.Sentiment = SentimentHurts
				impact.Summary = "Turnover hurts " + label
			} else {
				impact.Sentiment = SentimentHelps
				impact.Summary = "Turnover helps " + label
			}
			return impact
		}
	}

	return impact
}

func evaluatePlayerImpact(m legPlayMatcher, lowerType string, p espn.Play) PlayLegImpact {
	label := legImpactLabel(m)
	impact := PlayLegImpact{
		LegID:     m.legID,
		Selection: m.selection,
		Sentiment: SentimentNeutral,
		Summary:   "Notable play · " + label,
	}

	if m.side != "OVER" && m.side != "UNDER" {
		return impact
	}
	isOver := m.side == "OVER"

	switch m.market {
	case "PASS_INT":
		if p.Turnover {
			impact.Sentiment = sideSentiment(isOver, true)
			if isOver {
				impact.Summary = "Interception helps " + label
			} else {
				impact.Summary = "Interception hurts " + label
			}
		}
		return impact
	case "SACKS":
		if isSackPlay(lowerType) {
			impact.Sentiment = sideSentiment(isOver, true)
			if isOver {
				impact.Summary = "Sack helps " + label
			} else {
				impact.Summary = "Sack hurts " + label
			}
		}
		return impact
	}

	if p.Turnover {
		if isOver {
			impact.Sentiment = SentimentHurts
			impact.Summary = "Turnover hurts " + label
		} else {
			impact.Sentiment = SentimentHelps
			impact.Summary = "Turnover helps " + label
		}
		return impact
	}

	switch m.market {
	case "PASS_YDS", "RUSH_YDS", "REC_YDS", "RUSH_REC_YDS":
		if p.Yards > 0 {
			impact.Sentiment = sideSentiment(isOver, true)
			impact.Summary = fmt.Sprintf("+%d yds · %s", p.Yards, label)
			return impact
		}
		if p.Yards < 0 {
			impact.Sentiment = sideSentiment(isOver, false)
			impact.Summary = fmt.Sprintf("%d yds · %s", p.Yards, label)
			return impact
		}
		if p.ScoringPlay {
			impact.Sentiment = sideSentiment(isOver, true)
			impact.Summary = scoringSummary(isOver, label)
			return impact
		}
		return impact

	case "RECEPTIONS":
		if isReceptionPlay(lowerType) || p.ScoringPlay || p.Yards > 0 {
			impact.Sentiment = sideSentiment(isOver, true)
			impact.Summary = "+1 rec · " + label
			return impact
		}
		if p.Yards < 0 {
			impact.Sentiment = sideSentiment(isOver, false)
			impact.Summary = fmt.Sprintf("%d yds · %s", p.Yards, label)
			return impact
		}
		return impact

	case "PASS_TDS", "ANYTIME_TD", "KICKER_PTS", "FG_MADE", "XP_MADE", "RUSH_TDS", "REC_TDS":
		if p.ScoringPlay {
			impact.Sentiment = sideSentiment(isOver, true)
			impact.Summary = scoringSummary(isOver, label)
		}
		return impact

	default:
		if p.Yards > 0 || p.ScoringPlay {
			impact.Sentiment = sideSentiment(isOver, true)
			if p.Yards > 0 {
				impact.Summary = fmt.Sprintf("+%d yds · %s", p.Yards, label)
			} else {
				impact.Summary = scoringSummary(isOver, label)
			}
			return impact
		}
		if p.Yards < 0 {
			impact.Sentiment = sideSentiment(isOver, false)
			impact.Summary = fmt.Sprintf("%d yds · %s", p.Yards, label)
			return impact
		}
		return impact
	}
}

func sideSentiment(isOver, positivePlay bool) PlaySentiment {
	if isOver == positivePlay {
		return SentimentHelps
	}
	return SentimentHurts
}

func scoringSummary(isOver bool, label string) string {
	if isOver {
		return "Scoring play helps " + label
	}
	return "Scoring play hurts " + label
}

func legImpactLabel(m legPlayMatcher) string {
	if m.selection != "" {
		return m.selection
	}
	if m.team != "" {
		return m.team + " " + m.market
	}
	return m.market
}

func aggregateSentiment(impacts []PlayLegImpact) PlaySentiment {
	var hasHelps, hasHurts bool
	for _, imp := range impacts {
		switch imp.Sentiment {
		case SentimentHelps:
			hasHelps = true
		case SentimentHurts:
			hasHurts = true
		}
	}
	switch {
	case hasHelps && hasHurts:
		return SentimentMixed
	case hasHelps:
		return SentimentHelps
	case hasHurts:
		return SentimentHurts
	default:
		return SentimentNeutral
	}
}

func playMatchesPlayerMarket(market, lowerType string, p espn.Play) bool {
	if isPenaltyPlay(lowerType) {
		return false
	}
	notableGainOrScore := p.Yards >= 10 || p.Yards < 0 || p.ScoringPlay

	switch market {
	case "KICKER_PTS", "FG_MADE", "XP_MADE":
		return p.ScoringPlay || p.Turnover
	case "PASS_INT":
		return p.Turnover && (lowerType == "" || strings.Contains(lowerType, "interception") || isPassPlay(lowerType))
	case "SACKS":
		return isSackPlay(lowerType)
	case "PASS_TDS":
		return (p.ScoringPlay && (lowerType == "" || isPassPlay(lowerType))) || p.Turnover
	case "ANYTIME_TD":
		return (p.ScoringPlay && !strings.Contains(lowerType, "field goal")) || p.Turnover
	case "PASS_YDS", "RUSH_YDS", "RUSH_ATT", "REC_YDS", "RECEPTIONS", "RUSH_REC_YDS":
		return playMatchesStatMarket(market, lowerType, p, notableGainOrScore)
	default:
		return !isKickOrPuntPlay(lowerType) && (notableGainOrScore || p.Turnover)
	}
}

func playMatchesStatMarket(market, lowerType string, p espn.Play, notableGainOrScore bool) bool {
	if isKickOrPuntPlay(lowerType) || isSackPlay(lowerType) {
		return false
	}
	if market != "RUSH_REC_YDS" && isExcludedPlayType(market, lowerType) {
		return false
	}
	if p.Turnover {
		return true
	}
	if lowerType == "" {
		return playMatchesEmptyType(market, p, notableGainOrScore)
	}
	switch market {
	case "PASS_YDS":
		return isPassPlay(lowerType) && notableGainOrScore
	case "RUSH_YDS", "RUSH_ATT":
		return isRushPlay(lowerType) && notableGainOrScore
	case "REC_YDS":
		return isReceptionPlay(lowerType) && notableGainOrScore
	case "RECEPTIONS":
		return isReceptionPlay(lowerType)
	case "RUSH_REC_YDS":
		return (isRushPlay(lowerType) || isReceptionPlay(lowerType)) && notableGainOrScore
	default:
		return false
	}
}

func isExcludedPlayType(market, lowerType string) bool {
	switch market {
	case "PASS_YDS", "REC_YDS", "RECEPTIONS":
		return isRushPlay(lowerType)
	case "RUSH_YDS", "RUSH_ATT":
		return isPassPlay(lowerType)
	default:
		return false
	}
}

func playMatchesEmptyType(market string, p espn.Play, notableGainOrScore bool) bool {
	switch market {
	case "RUSH_YDS", "RUSH_ATT":
		return !hasPassPhrase(p.Text) && notableGainOrScore
	case "REC_YDS":
		return hasPassPhrase(p.Text) && notableGainOrScore
	case "RECEPTIONS":
		return hasPassPhrase(p.Text) && (p.Yards != 0 || p.ScoringPlay)
	default:
		return notableGainOrScore
	}
}

func isDefensiveMarket(market string) bool {
	switch market {
	case "SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS":
		return true
	default:
		return false
	}
}

func isPenaltyPlay(lowerType string) bool {
	return lowerType == "penalty"
}

func isKickOrPuntPlay(lowerType string) bool {
	return strings.Contains(lowerType, "kickoff") ||
		strings.Contains(lowerType, "punt") ||
		strings.Contains(lowerType, "field goal")
}

func isSackPlay(lowerType string) bool {
	return lowerType == "sack" || strings.HasPrefix(lowerType, "sack ")
}

func isRushPlay(lowerType string) bool {
	return lowerType == "rush" || strings.Contains(lowerType, "rushing")
}

func isPassPlay(lowerType string) bool {
	return strings.Contains(lowerType, "pass")
}

func hasPassPhrase(text string) bool {
	return strings.Contains(strings.ToLower(text), " pass ")
}

func isReceptionPlay(lowerType string) bool {
	return strings.Contains(lowerType, "reception") ||
		strings.Contains(lowerType, "passing touchdown")
}

// scopedPlayText narrows passing plays to the passer or receiver clause when
// ESPN's standard " pass ... to " or " pass from " phrasing is present,
// preventing a QB's Passing Touchdown from matching an ANYTIME_TD leg on the
// QB, a receiver from matching PASS_YDS, or a passer from matching
// RUSH_YDS / REC_YDS / RUSH_REC_YDS.
func scopedPlayText(market, lowerType, rawText, fullCompact string) string {
	lower := strings.ToLower(rawText)
	passIdx := strings.Index(lower, " pass ")
	if passIdx < 0 {
		return fullCompact
	}

	isPassFrom := strings.HasPrefix(lower[passIdx:], " pass from ")

	switch market {
	case "PASS_YDS", "PASS_TDS", "PASS_INT":
		if isPassFrom {
			return compactPlayText(rawText[passIdx+len(" pass from "):])
		}
		return compactPlayText(rawText[:passIdx])
	case "REC_YDS", "RECEPTIONS", "RUSH_REC_YDS", "ANYTIME_TD":
		if isPassPlay(lowerType) || lowerType == "" {
			if isPassFrom {
				return compactPlayText(rawText[:passIdx])
			}
			if toIdx := strings.Index(lower[passIdx:], " to "); toIdx >= 0 {
				return compactPlayText(rawText[passIdx+toIdx+len(" to "):])
			}
			return ""
		}
		return fullCompact
	case "RUSH_YDS", "RUSH_ATT":
		if isPassPlay(lowerType) || lowerType == "" {
			return ""
		}
		return fullCompact
	default:
		return fullCompact
	}
}

func playerNamePatterns(normName string) []string {
	fields := strings.Fields(normName)
	if len(fields) == 0 {
		return nil
	}
	if len(fields) == 1 {
		return []string{fields[0]}
	}

	first := fields[0]
	firstInitial := first[:1]
	last := fields[len(fields)-1]

	seen := make(map[string]bool, 6)
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}

	add(normName)
	add(firstInitial + last)
	add(firstInitial + " " + last)
	if len(fields) > 2 {
		rest := strings.Join(fields[1:], " ")
		add(firstInitial + rest)
		add(firstInitial + " " + rest)
		add(firstInitial + strings.ReplaceAll(rest, " ", ""))
	}
	if len(first) > 1 {
		add(first + last)
	}
	return out
}

func compactPlayText(text string) string {
	lower := strings.ToLower(text)
	var b strings.Builder
	b.Grow(len(lower))
	lastSpace := true
	for _, r := range lower {
		switch r {
		case '.', '\'', '-', ',':
			// drop punctuation to align with db.NormalizePlayerName
		case ' ', '\t', '\n', '\r':
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		default:
			b.WriteRune(r)
			lastSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

func containsBounded(haystack, needle string) bool {
	if needle == "" || len(needle) > len(haystack) {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(haystack[offset:], needle)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(needle)
		leftOK := start == 0 || !isAlphaNum(haystack[start-1])
		rightOK := end == len(haystack) || !isAlphaNum(haystack[end])
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
}

func isAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}
