package progress

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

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
}

type legPlayMatcher struct {
	market     string
	isTeamGame bool
	team       string
	patterns   []string
}

// NotablePlaysForLegs returns the subset of box.Plays that match at least one
// leg in legs, preserving play order and computing each play's GamePct on the
// 4-quarter timeline.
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
		if !anyMatcherHits(matchers, p) {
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
		})
	}
	return out
}

func buildLegPlayMatchers(box *espn.BoxScore, legs []db.Leg) []legPlayMatcher {
	matchers := make([]legPlayMatcher, 0, len(legs))
	for _, leg := range legs {
		market := strings.ToUpper(strings.TrimSpace(leg.MarketType))
		switch market {
		case "SPREAD", "ML", "TOTAL", "TEAM_TOTAL":
			matchers = append(matchers, legPlayMatcher{
				market:     market,
				isTeamGame: true,
			})
		default:
			if !db.IsPlayerMarket(market) {
				continue
			}
			m, ok := buildPlayerPlayMatcher(market, leg, box)
			if ok {
				matchers = append(matchers, m)
			}
		}
	}
	return matchers
}

func buildPlayerPlayMatcher(market string, leg db.Leg, box *espn.BoxScore) (legPlayMatcher, bool) {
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
		market:   market,
		team:     team,
		patterns: patterns,
	}, true
}

func anyMatcherHits(matchers []legPlayMatcher, p espn.Play) bool {
	lowerType := strings.ToLower(strings.TrimSpace(p.Type))
	var fullCompact string
	var compactLoaded bool

	for _, m := range matchers {
		if m.isTeamGame {
			if p.ScoringPlay || p.Turnover {
				return true
			}
			continue
		}

		if m.team != "" && p.TeamAbbrev != "" && !strings.EqualFold(m.team, p.TeamAbbrev) {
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
		for _, pat := range m.patterns {
			if containsBounded(targetText, pat) {
				return true
			}
		}
	}
	return false
}

func playMatchesPlayerMarket(market, lowerType string, p espn.Play) bool {
	if isPenaltyPlay(lowerType) {
		return false
	}
	switch market {
	case "KICKER_PTS":
		return p.ScoringPlay
	case "PASS_TDS":
		return p.ScoringPlay && (lowerType == "" || strings.Contains(lowerType, "pass"))
	case "ANYTIME_TD":
		return p.ScoringPlay && !strings.Contains(lowerType, "field goal")
	case "RECEPTIONS":
		if isKickOrPuntPlay(lowerType) {
			return false
		}
		return isReceptionPlay(lowerType) || p.Yards >= 10 || p.ScoringPlay
	default:
		if isKickOrPuntPlay(lowerType) {
			return false
		}
		return p.Yards >= 10 || p.ScoringPlay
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

func isReceptionPlay(lowerType string) bool {
	return strings.Contains(lowerType, "reception") ||
		strings.Contains(lowerType, "passing touchdown")
}

// scopedPlayText narrows passing plays to the passer or receiver clause when
// ESPN's standard " pass ... to " phrasing is present, preventing a QB's
// Passing Touchdown from matching an ANYTIME_TD leg on the QB or a receiver
// from matching PASS_YDS.
func scopedPlayText(market, lowerType, rawText, fullCompact string) string {
	lower := strings.ToLower(rawText)
	passIdx := strings.Index(lower, " pass ")
	if passIdx < 0 {
		return fullCompact
	}

	switch market {
	case "PASS_YDS", "PASS_TDS":
		return compactPlayText(rawText[:passIdx])
	case "REC_YDS", "RECEPTIONS", "ANYTIME_TD":
		if strings.Contains(lowerType, "pass") || lowerType == "" {
			if toIdx := strings.Index(lower[passIdx:], " to "); toIdx >= 0 {
				return compactPlayText(rawText[passIdx+toIdx+len(" to "):])
			}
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
