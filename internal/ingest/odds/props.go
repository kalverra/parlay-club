package odds

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Prop market types this client maps into odds rows. The strings match the
// app's market names.
const (
	MarketPassYds        = "PASS_YDS"
	MarketPassTds        = "PASS_TDS"
	MarketPassComp       = "PASS_COMP"
	MarketPassAtt        = "PASS_ATT"
	MarketPassInt        = "PASS_INT"
	MarketPassRushYds    = "PASS_RUSH_YDS"
	MarketRushYds        = "RUSH_YDS"
	MarketRushAtt        = "RUSH_ATT"
	MarketLongestRush    = "LONGEST_RUSH"
	MarketRushTds        = "RUSH_TDS"
	MarketRushRecYds     = "RUSH_REC_YDS"
	MarketRecYds         = "REC_YDS"
	MarketReceptions     = "RECEPTIONS"
	MarketTargets        = "TARGETS"
	MarketLongestRec     = "LONGEST_REC"
	MarketRecTds         = "REC_TDS"
	MarketAnytimeTD      = "ANYTIME_TD"
	MarketKickerPts      = "KICKER_PTS"
	MarketFGMade         = "FG_MADE"
	MarketXPMade         = "XP_MADE"
	MarketSacks          = "SACKS"
	MarketSoloTackles    = "SOLO_TACKLES"
	MarketTacklesAssists = "TACKLES_ASSISTS"
	MarketTeamTotal      = "TEAM_TOTAL"
)

// SideYES is the only side an anytime touchdown prop carries. It has no line.
const SideYES = "YES"

// propsPath is the bulk prop endpoint under the base URL.
const propsPath = "/props"

// eventPropsMarkets is the 10-market filter sent to The Odds API's per-event
// fallback endpoint (billed per market returned).
const eventPropsMarkets = "team_totals," +
	"player_pass_yds," +
	"player_pass_tds," +
	"player_rush_yds," +
	"player_rush_attempts," +
	"player_reception_yds," +
	"player_receptions," +
	"player_anytime_td," +
	"player_kicking_points," +
	"player_rush_reception_yds"

// propsMarkets is the canonical market filter sent to Parlay API's /props
// (billed at one flat credit cost regardless of market count). Parlay API may
// still return rows tagged with book-specific alias keys, which parseProps
// maps back.
const propsMarkets = eventPropsMarkets + ",player_touchdowns_scored," +
	"player_pass_completions,player_passing_completions," +
	"player_pass_attempts,player_passing_attempts," +
	"player_pass_interceptions,player_interceptions_thrown,player_interceptions," +
	"player_int,player_ints_thrown,player_passing_interceptions," +
	"player_pass_rush_yds,player_pass_plus_rush_yds,player_passing_rushing_yards," +
	"player_passing_and_rushing_yards,player_passing_+_rushing_yards,player_pass___rush_yards," +
	"player_longest_rush," +
	"player_rush_tds," +
	"player_receiving_targets,player_rec_targets,player_targets," +
	"player_longest_reception,player_longest_rec," +
	"player_reception_tds,player_rec_tds," +
	"player_field_goals,player_field_goals_made,player_fg_made,player_field_goal_made," +
	"player_extra_points_made,player_extra_point_made,player_xp_made," +
	"player_sacks," +
	"player_solo_tackles,player_tackles," +
	"player_tackles_assists,player_tackles_+_assists,player_tackles_plus_ast," +
	"player_tackles__assists,player_tackles_and_assists"

// propMarketAliases maps every canonical and Parlay API alias market key to
// this client's market name.
var propMarketAliases = map[string]string{
	"player_pass_yds":                               MarketPassYds,
	"player_passing_yards":                          MarketPassYds,
	"player_pass_yards":                             MarketPassYds,
	"player_pass_tds":                               MarketPassTds,
	"player_passing_tds":                            MarketPassTds,
	"player_passing_touchdowns":                     MarketPassTds,
	"player_pass_completions":                       MarketPassComp,
	"player_passing_completions":                    MarketPassComp,
	"exchange_passing_completions":                  MarketPassComp,
	"player_pass_completions_alternate":             MarketPassComp,
	"player_passing_completions_milestones":         MarketPassComp,
	"player_pass_attempts":                          MarketPassAtt,
	"player_passing_attempts":                       MarketPassAtt,
	"exchange_passing_attempts":                     MarketPassAtt,
	"player_passing_attempts_milestones":            MarketPassAtt,
	"player_pass_interceptions":                     MarketPassInt,
	"player_interceptions_thrown":                   MarketPassInt,
	"player_interceptions":                          MarketPassInt,
	"player_int":                                    MarketPassInt,
	"player_ints_thrown":                            MarketPassInt,
	"player_passing_interceptions":                  MarketPassInt,
	"exchange_interceptions_thrown":                 MarketPassInt,
	"player_interceptions_thrown_milestones":        MarketPassInt,
	"player_pass_rush_yds":                          MarketPassRushYds,
	"player_pass_plus_rush_yds":                     MarketPassRushYds,
	"player_passing_rushing_yards":                  MarketPassRushYds,
	"player_passing_and_rushing_yards":              MarketPassRushYds,
	"player_passing_+_rushing_yards":                MarketPassRushYds,
	"player_pass___rush_yards":                      MarketPassRushYds,
	"exchange_passing_and_rushing_yards":            MarketPassRushYds,
	"player_passing_+_rushing_yards_milestones":     MarketPassRushYds,
	"player_rush_yds":                               MarketRushYds,
	"player_rushing_yards":                          MarketRushYds,
	"player_rush_yards":                             MarketRushYds,
	"player_rush_attempts":                          MarketRushAtt,
	"player_rushing_attempts":                       MarketRushAtt,
	"player_longest_rush":                           MarketLongestRush,
	"player_rush_longest":                           MarketLongestRush,
	"exchange_longest_rush":                         MarketLongestRush,
	"player_longest_rush_milestones":                MarketLongestRush,
	"player_rush_tds":                               MarketRushTds,
	"player_rush_reception_yds":                     MarketRushRecYds,
	"player_rushing_+_receiving_yards":              MarketRushRecYds,
	"player_rushing_receiving_yards":                MarketRushRecYds,
	"player_rush_rec_yds":                           MarketRushRecYds,
	"player_rush__rec_yards":                        MarketRushRecYds,
	"player_rush_plus_rec_yds":                      MarketRushRecYds,
	"player_rushing_and_receiving_yards":            MarketRushRecYds,
	"player_rush___rec_yards":                       MarketRushRecYds,
	"exchange_rushing_and_receiving_yards":          MarketRushRecYds,
	"player_rushing_and_receiving_yards_milestones": MarketRushRecYds,
	"player_rush_rec_yds_alternate":                 MarketRushRecYds,
	"player_reception_yds":                          MarketRecYds,
	"player_rec_yds":                                MarketRecYds,
	"player_receiving_yds":                          MarketRecYds,
	"player_receiving_yards":                        MarketRecYds,
	"player_receptions":                             MarketReceptions,
	"player_receiving_targets":                      MarketTargets,
	"player_rec_targets":                            MarketTargets,
	"player_targets":                                MarketTargets,
	"player_longest_reception":                      MarketLongestRec,
	"player_longest_rec":                            MarketLongestRec,
	"player_reception_longest":                      MarketLongestRec,
	"exchange_longest_reception":                    MarketLongestRec,
	"player_longest_reception_milestones":           MarketLongestRec,
	"player_reception_tds":                          MarketRecTds,
	"player_rec_tds":                                MarketRecTds,
	"player_anytime_td":                             MarketAnytimeTD,
	"player_anytime_touchdown_scorer":               MarketAnytimeTD,
	"anytime_td":                                    MarketAnytimeTD,
	"anytime_touchdown_scorer":                      MarketAnytimeTD,
	"player_touchdowns_scored":                      MarketAnytimeTD,
	"player_tds_over":                               MarketAnytimeTD,
	"player_2_tds":                                  MarketAnytimeTD,
	"player_2plus_tds":                              MarketAnytimeTD,
	"player_2_or_more_tds":                          MarketAnytimeTD,
	"player_2_touchdowns":                           MarketAnytimeTD,
	"player_two_touchdowns":                         MarketAnytimeTD,
	"player_3_tds":                                  MarketAnytimeTD,
	"player_3plus_tds":                              MarketAnytimeTD,
	"player_3_or_more_tds":                          MarketAnytimeTD,
	"player_3_touchdowns":                           MarketAnytimeTD,
	"player_three_touchdowns":                       MarketAnytimeTD,
	"player_kicking_points":                         MarketKickerPts,
	"player_field_goals":                            MarketFGMade,
	"player_field_goals_made":                       MarketFGMade,
	"player_fg_made":                                MarketFGMade,
	"player_field_goal_made":                        MarketFGMade,
	"player_total_field_goals_made":                 MarketFGMade,
	"exchange_field_goals_made":                     MarketFGMade,
	"player_field_goals_made_milestones":            MarketFGMade,
	"player_extra_points_made":                      MarketXPMade,
	"player_extra_point_made":                       MarketXPMade,
	"player_xp_made":                                MarketXPMade,
	"player_pats":                                   MarketXPMade,
	"player_extra_points_made_milestones":           MarketXPMade,
	"player_sacks":                                  MarketSacks,
	"player_sacks_milestones":                       MarketSacks,
	"player_solo_tackles":                           MarketSoloTackles,
	"player_tackles":                                MarketSoloTackles,
	"prophetx_player_total_tackles":                 MarketSoloTackles,
	"player_tackles_milestones":                     MarketSoloTackles,
	"player_tackles_assists":                        MarketTacklesAssists,
	"player_tackles_+_assists":                      MarketTacklesAssists,
	"player_tackles_plus_ast":                       MarketTacklesAssists,
	"player_tackles__assists":                       MarketTacklesAssists,
	"player_tackles_and_assists":                    MarketTacklesAssists,
	"prophetx_player_total_tackles_assists":         MarketTacklesAssists,
	"exchange_tackles_assists":                      MarketTacklesAssists,
	"player_tackles_+_assists_milestones":           MarketTacklesAssists,
	"team_totals":                                   MarketTeamTotal,
}

// Prop is one prop selection from one book, shaped like the odds table. Team is
// set for TEAM_TOTAL and PlayerName for player props. Line is nil for a primary
// anytime touchdown (1+ TD), or 1.5/2.5 for 2+/3+ TDs. IsAlt is true for
// alternate player prop lines and 2+/3+ TD thresholds. Side is OVER, UNDER, or
// YES. Link and Sid are the book's deep link and selection ID for this side,
// and are empty when the book supplied none. EventSid is the book's own ID for
// the event, used by books whose combined link needs an event page.
type Prop struct {
	EventID    string
	Book       string
	MarketType string
	Team       string
	PlayerName string
	Side       string
	Line       *float64
	Price      int
	Link       string
	Sid        string
	EventSid   string
	IsAlt      bool
}

// Props fetches the full-game prop board for one event and maps it into one row
// per priced selection. Parlay API bills one flat cost per call whatever the
// number of markets and books, so the request asks for every prop market at
// once with the largest page the endpoint allows, following x-next-offset when
// x-result-has-more is true (up to maxPropsPages).
func (c *Client) Props(ctx context.Context, eventID string) ([]Prop, Credits, error) {
	if strings.TrimSpace(eventID) == "" {
		return nil, Credits{}, errors.New("props: event ID is empty")
	}

	const maxPropsPages = 5
	var (
		allRaw  []propResponse
		credits Credits
		offset  int
	)

	for page := range maxPropsPages {
		query := url.Values{}
		query.Set("eventId", eventID)
		query.Set("markets", propsMarkets)
		query.Set("oddsFormat", "american")
		query.Set("includeLinks", "true")
		query.Set("includeSids", "true")
		query.Set("limit", "10000")
		if page > 0 {
			query.Set("offset", strconv.Itoa(offset))
		}

		var raw []propResponse
		pageCredits, headers, err := c.getWithHeaders(ctx, propsPath, query, &raw)
		if err != nil {
			return nil, Credits{}, fmt.Errorf("props: %w", err)
		}
		credits = pageCredits
		allRaw = append(allRaw, raw...)

		nextOffset, hasMore := nextPropsOffset(headers, offset)
		if !hasMore {
			break
		}
		offset = nextOffset
	}

	return parseProps(eventID, allRaw), credits, nil
}

// nextPropsOffset checks Parlay API's pagination headers and returns the next
// offset when another page is available and strictly advances past current.
func nextPropsOffset(headers http.Header, current int) (int, bool) {
	if !strings.EqualFold(strings.TrimSpace(headers.Get("X-Result-Has-More")), "true") {
		return 0, false
	}
	raw := strings.TrimSpace(headers.Get("X-Next-Offset"))
	if raw == "" {
		return 0, false
	}
	next, err := strconv.Atoi(raw)
	if err != nil || next <= current {
		return 0, false
	}
	return next, true
}

// apiMarketKeys maps each app market type to its canonical Odds API market key.
// TARGETS is omitted because The Odds API does not offer a player_targets market.
var apiMarketKeys = map[string]string{
	MarketML:             marketH2H,
	MarketSpread:         marketSpreads,
	MarketTotal:          marketTotals,
	MarketTeamTotal:      "team_totals",
	MarketPassYds:        "player_pass_yds",
	MarketPassTds:        "player_pass_tds",
	MarketPassComp:       "player_pass_completions",
	MarketPassAtt:        "player_pass_attempts",
	MarketPassInt:        "player_pass_interceptions",
	MarketPassRushYds:    "player_pass_rush_yds",
	MarketRushYds:        "player_rush_yds",
	MarketRushAtt:        "player_rush_attempts",
	MarketLongestRush:    "player_rush_longest",
	MarketRushTds:        "player_rush_tds",
	MarketRushRecYds:     "player_rush_reception_yds",
	MarketRecYds:         "player_reception_yds",
	MarketReceptions:     "player_receptions",
	MarketLongestRec:     "player_reception_longest",
	MarketRecTds:         "player_reception_tds",
	MarketAnytimeTD:      "player_anytime_td",
	MarketKickerPts:      "player_kicking_points",
	MarketFGMade:         "player_field_goals",
	MarketXPMade:         "player_pats",
	MarketSacks:          "player_sacks",
	MarketSoloTackles:    "player_solo_tackles",
	MarketTacklesAssists: "player_tackles_assists",
}

// APIMarketKey translates an app market type (e.g. "SPREAD", "PASS_YDS") to
// its Odds API market key (e.g. "spreads", "player_pass_yds").
func APIMarketKey(marketType string) (string, bool) {
	key, ok := apiMarketKeys[strings.TrimSpace(marketType)]
	return key, ok
}

// EventProps fetches one event's prop board from The Odds API's per-event odds
// endpoint and maps it into one row per priced selection. The endpoint bills one
// credit per market returned, so the request asks only for the prop markets.
func (c *Client) EventProps(ctx context.Context, eventID string) ([]Prop, Credits, error) {
	return c.EventPropsForMarkets(ctx, eventID, strings.Split(eventPropsMarkets, ","), nil)
}

// EventPropsForMarkets fetches the requested prop markets for one event from
// The Odds API's per-event odds endpoint, scoped to bookmakers (falling back to
// regions=us when bookmakers is empty), and maps them into one row per priced
// selection.
func (c *Client) EventPropsForMarkets(
	ctx context.Context,
	eventID string,
	markets []string,
	bookmakers []string,
) ([]Prop, Credits, error) {
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return nil, Credits{}, errors.New("event props: event ID is empty")
	}

	query, ok := buildOddsQuery(markets, bookmakers)
	if !ok {
		return nil, Credits{}, errors.New("event props: markets is empty")
	}

	var raw eventResponse
	path := eventsPath + "/" + url.PathEscape(eventID) + oddsPath
	credits, err := c.get(ctx, path, query, &raw)
	if err != nil {
		return nil, Credits{}, fmt.Errorf("event props: %w", err)
	}

	return parseEventProps(eventID, raw), credits, nil
}

// parseEventProps maps a per-event odds object's prop markets into rows. Books
// and markets this client does not read are skipped, as are outcomes with no
// subject, no price, or no point on a market that needs one.
func parseEventProps(eventID string, event eventResponse) []Prop {
	var props []Prop
	for _, book := range event.Bookmakers {
		bookKey := strings.TrimSpace(book.Key)
		if bookKey == "" {
			continue
		}
		for _, market := range book.Markets {
			marketType, ok := propMarketAliases[market.Key]
			if !ok {
				continue
			}
			for _, outcome := range market.Outcomes {
				prop, ok := mapPropOutcome(eventID, bookKey, book.Sid, marketType, outcome)
				if !ok {
					continue
				}
				props = append(props, prop)
			}
		}
	}
	return props
}

// mapPropOutcome turns one per-event outcome into a prop row, or reports false
// when it should be skipped. Anytime touchdown outcomes name their side in Name
// and carry no point; every other prop prices Over and Under.
func mapPropOutcome(
	eventID, book, eventSid, marketType string,
	outcome outcomeResponse,
) (Prop, bool) {
	subject := strings.TrimSpace(outcome.Description)
	if subject == "" || outcome.Price == nil {
		return Prop{}, false
	}

	prop := Prop{
		EventID:    eventID,
		Book:       book,
		MarketType: marketType,
		Price:      *outcome.Price,
		Link:       outcome.Link,
		Sid:        outcome.Sid,
		EventSid:   eventSid,
	}

	if marketType == MarketAnytimeTD {
		if outcome.Name != "Yes" {
			return Prop{}, false
		}
		prop.PlayerName = subject
		prop.Side = SideYES
		return prop, true
	}

	if outcome.Point == nil {
		return Prop{}, false
	}
	side, err := totalSide(outcome.Name)
	if err != nil {
		return Prop{}, false
	}
	prop.Line = outcome.Point
	prop.Side = side
	if marketType == MarketTeamTotal {
		prop.Team = subject
	} else {
		prop.PlayerName = subject
	}
	return prop, true
}

// PreferredFanDuelMarketPrefix is the US FanDuel jurisdiction prefix for
// addToBetslip marketId values.
const PreferredFanDuelMarketPrefix = "42"

// FanDuelMarketPrefix extracts the numeric jurisdiction prefix before '.' from
// a FanDuel addToBetslip link's marketId query parameter (e.g. "42" from
// "...?marketId=42.578189645&...").
func FanDuelMarketPrefix(link string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return "", false
	}
	marketID := strings.TrimSpace(parsed.Query().Get("marketId"))
	prefix, rest, ok := strings.Cut(marketID, ".")
	if !ok || prefix == "" || rest == "" {
		return "", false
	}
	for _, r := range prefix {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return prefix, true
}

// HasPreferredFanDuelPrefix reports whether link carries the preferred US
// FanDuel marketId jurisdiction prefix (42.*).
func HasPreferredFanDuelPrefix(link string) bool {
	prefix, ok := FanDuelMarketPrefix(link)
	return ok && prefix == PreferredFanDuelMarketPrefix
}

// PreferFanDuelLink reports whether candidateLink should replace currentLink
// for a FanDuel selection because candidateLink carries the preferred US
// jurisdiction prefix (42.*) and currentLink does not.
func PreferFanDuelLink(book, currentLink, candidateLink string) bool {
	if book != "fanduel" || candidateLink == "" {
		return false
	}
	return HasPreferredFanDuelPrefix(candidateLink) && !HasPreferredFanDuelPrefix(currentLink)
}

// MergeProps combines a primary prop board with a secondary one. Rows are keyed
// by book, market, subject, and side, so one book's row gains another's deep
// link, selection ID, and event ID without duplicating the selection. A row that
// gains a link (including replacing a non-42 FanDuel marketId prefix with a
// preferred 42.* link) also adopts the linked line and price when they differ,
// keeping the stored line consistent with the deep link. Selections present
// only in secondary are appended.
func MergeProps(primary, secondary []Prop) []Prop {
	if len(primary) == 0 {
		return dropAltPropsMatchingPrimary(append([]Prop(nil), secondary...))
	}

	eventSids := make(map[string]string)
	for _, sec := range secondary {
		if sec.EventSid != "" {
			eventSids[sec.Book] = sec.EventSid
		}
	}

	merged := make([]Prop, 0, len(primary)+len(secondary))
	index := make(map[propKey]int, len(primary)+len(secondary))
	for _, prim := range primary {
		if prim.EventSid == "" {
			prim.EventSid = eventSids[prim.Book]
		}
		key := propKeyOf(prim)
		if i, ok := index[key]; ok {
			if betterSingleSideProp(prim, merged[i]) {
				merged[i] = prim
			}
			continue
		}
		index[key] = len(merged)
		merged = append(merged, prim)
	}

	for _, sec := range secondary {
		key := propKeyOf(sec)
		i, ok := index[key]
		if !ok {
			index[key] = len(merged)
			merged = append(merged, sec)
			continue
		}

		prim := merged[i]
		switch {
		case (prim.Link == "" && sec.Link != "") || PreferFanDuelLink(prim.Book, prim.Link, sec.Link):
			prim.Link = sec.Link
			prim.Sid = sec.Sid
			if sec.EventSid != "" {
				prim.EventSid = sec.EventSid
			}
			if !samePropLine(prim.Line, sec.Line) {
				prim.Line = sec.Line
				prim.Price = sec.Price
			}
		case prim.Link != "":
			if prim.Sid == "" && samePropLine(prim.Line, sec.Line) {
				prim.Sid = sec.Sid
			}
			if prim.EventSid == "" {
				prim.EventSid = sec.EventSid
			}
		}
		merged[i] = prim
	}
	return dropAltPropsMatchingPrimary(merged)
}

// propKey identifies one selection across providers. Primary rows (!IsAlt)
// exclude the line so a book's Over at one number can adopt another provider's
// linked number instead of leaving an unlinked duplicate. Alternate rows (IsAlt)
// include the exact lineKey so distinct rungs never collide or merge with
// primary enrichment rows.
type propKey struct {
	book       string
	marketType string
	team       string
	playerName string
	side       string
	isAlt      bool
	lineKey    string
}

// propKeyOf builds the merge key for a row. Player names are normalized so
// cross-provider enrichment matches punctuation and generational-suffix
// variants.
func propKeyOf(prop Prop) propKey {
	lineKey := ""
	if prop.IsAlt {
		lineKey = formatPropLineKey(prop.Line)
	}
	return propKey{
		book:       prop.Book,
		marketType: prop.MarketType,
		team:       prop.Team,
		playerName: normalizePropSubject(prop.PlayerName),
		side:       prop.Side,
		isAlt:      prop.IsAlt,
		lineKey:    lineKey,
	}
}

func propExactLineKey(prop Prop) propKey {
	return propKey{
		book:       prop.Book,
		marketType: prop.MarketType,
		team:       prop.Team,
		playerName: normalizePropSubject(prop.PlayerName),
		side:       prop.Side,
		lineKey:    formatPropLineKey(prop.Line),
	}
}

// dropAltPropsMatchingPrimary removes any IsAlt prop whose exact line matches
// a primary (!IsAlt) prop in props so a moved primary line never collides with
// a stale alt rung on the same line_key.
func dropAltPropsMatchingPrimary(props []Prop) []Prop {
	primaryLines := make(map[propKey]struct{})
	for _, prop := range props {
		if !prop.IsAlt {
			primaryLines[propExactLineKey(prop)] = struct{}{}
		}
	}
	if len(primaryLines) == 0 {
		return props
	}
	out := make([]Prop, 0, len(props))
	for _, prop := range props {
		if prop.IsAlt {
			if _, dup := primaryLines[propExactLineKey(prop)]; dup {
				continue
			}
		}
		out = append(out, prop)
	}
	return out
}

func formatPropLineKey(line *float64) string {
	if line == nil {
		return ""
	}
	if *line == 0 {
		return "0"
	}
	return strconv.FormatFloat(*line, 'f', -1, 64)
}

// samePropLine reports whether two optional lines match exactly. Two nil lines
// match, which is what an anytime touchdown carries.
func samePropLine(left, right *float64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// ParsePropsJSON decodes raw Parlay API (/props array) or Odds API
// (/events/{id}/odds object) JSON into one row per priced selection.
func ParsePropsJSON(raw []byte) ([]Prop, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var event eventResponse
		if err := json.Unmarshal(trimmed, &event); err != nil {
			return nil, fmt.Errorf("parse event props json: %w", err)
		}
		return parseEventProps(event.ID, event), nil
	}

	var parsed []propResponse
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return nil, fmt.Errorf("parse props json: %w", err)
	}
	return parseProps("", parsed), nil
}

// parseProps maps a /props response into rows. Rows for another event, rows
// outside the full game, rows with an unknown market, DFS gimmick
// projections (goblin, demon, discount, promo) or non-standard DFS rows, 4+ TD
// thresholds, and rows with no subject or book are skipped. For TEAM_TOTAL, only
// the most balanced primary line is kept. For numeric player props, the most
// balanced primary line gets IsAlt=false and every other distinct line gets
// IsAlt=true. For ANYTIME_TD, 0.5/nil maps to Line=nil (IsAlt=false) and 1.5/2.5
// map to Line=1.5/2.5 (IsAlt=true), deduplicated per book, player, and line.
func parseProps(eventID string, raw []propResponse) []Prop {
	type outputSlot struct {
		isDirect bool
		prop     Prop
		groupIdx int
	}
	type anytimeTDKey struct {
		book      string
		subject   string
		hasLine   bool
		lineValue float64
	}

	var slots []outputSlot
	var groups [][]propQuote
	groupIndex := make(map[propGroupKey]int)
	tdIndex := make(map[anytimeTDKey]int)

	for _, item := range raw {
		if eventID != "" && item.EventID != "" && item.EventID != eventID {
			continue
		}
		rowEventID := eventID
		if rowEventID == "" {
			rowEventID = item.EventID
		}
		if item.Period != "" && item.Period != "FULL" {
			continue
		}

		subject := strings.TrimSpace(item.Player)
		if subject == "" {
			subject = strings.TrimSpace(item.PlayerName)
		}
		book := strings.TrimSpace(item.Bookmaker)
		if subject == "" || book == "" {
			continue
		}
		if !isAllowedPropType(book, item.OddsType, item.ProjectionType) {
			continue
		}

		marketKey := strings.ToLower(strings.TrimSpace(item.MarketKey))
		marketType, ok := propMarketAliases[marketKey]
		if !ok {
			continue
		}

		if marketType == MarketAnytimeTD {
			if item.OverPrice == nil {
				continue
			}
			tdLine, isAlt, validTD := anytimeTDLine(marketKey, item.Line)
			if !validTD {
				continue
			}
			prop := Prop{
				EventID:    rowEventID,
				Book:       book,
				MarketType: marketType,
				PlayerName: subject,
				Side:       SideYES,
				Line:       tdLine,
				Price:      *item.OverPrice,
				Link:       item.OverLink,
				Sid:        item.OverSid,
				IsAlt:      isAlt,
			}
			tdKey := anytimeTDKey{
				book:    book,
				subject: normalizePropSubject(subject),
			}
			if tdLine != nil {
				tdKey.hasLine = true
				tdKey.lineValue = *tdLine
			}
			if slotIdx, exists := tdIndex[tdKey]; exists {
				if betterSingleSideProp(prop, slots[slotIdx].prop) {
					slots[slotIdx].prop = prop
				}
				continue
			}
			tdIndex[tdKey] = len(slots)
			slots = append(slots, outputSlot{
				isDirect: true,
				prop:     prop,
			})
			continue
		}

		if item.Line == nil || (item.OverPrice == nil && item.UnderPrice == nil) {
			continue
		}

		key := propGroupKey{
			book:       book,
			marketType: marketType,
			subject:    normalizePropSubject(subject),
		}
		idx, exists := groupIndex[key]
		if !exists {
			idx = len(groups)
			groupIndex[key] = idx
			groups = append(groups, nil)
			slots = append(slots, outputSlot{groupIdx: idx})
		}

		quote := propQuote{
			eventID:    rowEventID,
			book:       book,
			marketType: marketType,
			subject:    subject,
			line:       *item.Line,
			isAltTag:   isAltPropTag(item.OddsType, item.ProjectionType) || isAltMarketKey(marketKey),
			overPrice:  item.OverPrice,
			underPrice: item.UnderPrice,
			overLink:   item.OverLink,
			underLink:  item.UnderLink,
			overSid:    item.OverSid,
			underSid:   item.UnderSid,
		}
		groups[idx] = addPropQuote(groups[idx], quote)
	}

	var props []Prop
	for _, slot := range slots {
		if slot.isDirect {
			props = append(props, slot.prop)
			continue
		}
		quotes := groups[slot.groupIdx]
		primaryIdx := pickPrimaryPropQuote(quotes)
		props = append(props, expandPropQuote(quotes[primaryIdx], false)...)
		if quotes[primaryIdx].marketType == MarketTeamTotal {
			continue
		}
		for i, q := range quotes {
			if i == primaryIdx {
				continue
			}
			props = append(props, expandPropQuote(q, true)...)
		}
	}
	return props
}

// fixedTDThreshold maps fixed multi-TD alias keys to their ANYTIME_TD line.
var fixedTDThreshold = map[string]float64{
	"player_2_tds":            1.5,
	"player_2plus_tds":        1.5,
	"player_2_or_more_tds":    1.5,
	"player_2_touchdowns":     1.5,
	"player_two_touchdowns":   1.5,
	"player_3_tds":            2.5,
	"player_3plus_tds":        2.5,
	"player_3_or_more_tds":    2.5,
	"player_3_touchdowns":     2.5,
	"player_three_touchdowns": 2.5,
}

// anytimeTDLine normalizes an ANYTIME_TD or multi-TD row's line and IsAlt flag.
// Primary 1+ TDs (nil or 0.5) map to Line=nil, IsAlt=false; 1.5 and 2.5 map to
// 2+ and 3+ TDs with IsAlt=true; 4+ TDs and other thresholds are rejected.
func anytimeTDLine(marketKey string, rawLine *float64) (*float64, bool, bool) {
	if threshold, fixed := fixedTDThreshold[marketKey]; fixed {
		return new(threshold), true, true
	}
	if rawLine == nil || *rawLine == 0.5 {
		return nil, false, true
	}
	if *rawLine == 1.5 || *rawLine == 2.5 {
		return new(*rawLine), true, true
	}
	return nil, false, false
}

// propGroupKey groups quotes for the same book, market, and normalized subject
// so primary and alternate lines are partitioned per player and market.
type propGroupKey struct {
	book       string
	marketType string
	subject    string
}

// propQuote holds one candidate line (with optional over and under sides) for
// a book, market, and subject.
type propQuote struct {
	eventID    string
	book       string
	marketType string
	subject    string
	line       float64
	isAltTag   bool
	overPrice  *int
	underPrice *int
	overLink   string
	underLink  string
	overSid    string
	underSid   string
}

// dfsBooks lists DFS pick'em platforms whose non-standard projections (and
// flat-payout alt ladders) must stay excluded.
var dfsBooks = map[string]bool{
	"prizepicks": true,
	"pick6":      true,
	"underdog":   true,
	"sleeper":    true,
	"betr":       true,
}

// isAllowedPropType accepts unlabeled or "standard" quotes on all books, and
// "alt"/"alternate"/"milestone" quotes on traditional sportsbooks. DFS gimmick
// projections (goblin, demon, discount, promo) and non-standard DFS rows are
// rejected.
func isAllowedPropType(book, oddsType, projectionType string) bool {
	isDFS := dfsBooks[strings.ToLower(strings.TrimSpace(book))]
	for _, tag := range []string{oddsType, projectionType} {
		switch strings.ToLower(strings.TrimSpace(tag)) {
		case "", "standard":
		case "alt", "alternate", "milestone":
			if isDFS {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// isAltPropTag reports whether a quote is explicitly tagged as an alternate or
// milestone projection.
func isAltPropTag(oddsType, projectionType string) bool {
	for _, tag := range []string{oddsType, projectionType} {
		switch strings.ToLower(strings.TrimSpace(tag)) {
		case "alt", "alternate", "milestone":
			return true
		}
	}
	return false
}

// isAltMarketKey reports whether a market key carries an alternate or
// milestone suffix used by traditional sportsbooks for alternate ladders.
func isAltMarketKey(marketKey string) bool {
	return strings.HasSuffix(marketKey, "_alternate") || strings.HasSuffix(marketKey, "_milestones")
}

// addPropQuote appends a quote to a group or merges it into an existing quote
// at the same line so separate over/under items combine into one two-sided quote.
func addPropQuote(quotes []propQuote, incoming propQuote) []propQuote {
	for i := range quotes {
		if quotes[i].line != incoming.line {
			continue
		}
		if !incoming.isAltTag {
			quotes[i].isAltTag = false
		}
		if quotes[i].overPrice == nil && incoming.overPrice != nil {
			quotes[i].overPrice = incoming.overPrice
			quotes[i].overLink = incoming.overLink
			quotes[i].overSid = incoming.overSid
		}
		if quotes[i].underPrice == nil && incoming.underPrice != nil {
			quotes[i].underPrice = incoming.underPrice
			quotes[i].underLink = incoming.underLink
			quotes[i].underSid = incoming.underSid
		}
		return quotes
	}
	return append(quotes, incoming)
}

// pickPrimaryPropQuote returns the index of the single most balanced primary
// line from a book's quotes for one subject and market.
func pickPrimaryPropQuote(quotes []propQuote) int {
	bestIdx := 0
	for i := 1; i < len(quotes); i++ {
		if betterPropQuote(quotes[i], quotes[bestIdx]) {
			bestIdx = i
		}
	}
	return bestIdx
}

// betterPropQuote reports whether a is a better primary-line candidate than b:
// untagged/standard quotes beat alt-tagged quotes; two-sided quotes beat
// one-sided quotes; two-sided quotes minimize implied probability skew
// (breaking ties toward -110, then smallest price spread); one-sided quotes
// pick the price closest to -110.
func betterPropQuote(a, b propQuote) bool {
	if a.isAltTag != b.isAltTag {
		return !a.isAltTag
	}
	aTwoSided := a.overPrice != nil && a.underPrice != nil
	bTwoSided := b.overPrice != nil && b.underPrice != nil
	if aTwoSided != bTwoSided {
		return aTwoSided
	}

	if aTwoSided {
		aDiff := math.Abs(impliedProb(*a.overPrice) - impliedProb(*a.underPrice))
		bDiff := math.Abs(impliedProb(*b.overPrice) - impliedProb(*b.underPrice))
		if math.Abs(aDiff-bDiff) > 1e-9 {
			return aDiff < bDiff
		}
		aVigDist := absInt(*a.overPrice+110) + absInt(*a.underPrice+110)
		bVigDist := absInt(*b.overPrice+110) + absInt(*b.underPrice+110)
		if aVigDist != bVigDist {
			return aVigDist < bVigDist
		}
		return absInt(*a.overPrice-*a.underPrice) < absInt(*b.overPrice-*b.underPrice)
	}

	return absInt(oneSidedPrice(a)+110) < absInt(oneSidedPrice(b)+110)
}

// oneSidedPrice returns the price of a one-sided propQuote.
func oneSidedPrice(q propQuote) int {
	if q.overPrice != nil {
		return *q.overPrice
	}
	if q.underPrice != nil {
		return *q.underPrice
	}
	return 0
}

// expandPropQuote turns a propQuote into its OVER and/or UNDER Prop rows.
func expandPropQuote(q propQuote, isAlt bool) []Prop {
	line := q.line
	base := Prop{
		EventID:    q.eventID,
		Book:       q.book,
		MarketType: q.marketType,
		Line:       &line,
		IsAlt:      isAlt,
	}
	if q.marketType == MarketTeamTotal {
		base.Team = q.subject
	} else {
		base.PlayerName = q.subject
	}

	var out []Prop
	if q.overPrice != nil {
		over := base
		over.Side = SideOver
		over.Price = *q.overPrice
		over.Link = q.overLink
		over.Sid = q.overSid
		out = append(out, over)
	}
	if q.underPrice != nil {
		under := base
		under.Side = SideUnder
		under.Price = *q.underPrice
		under.Link = q.underLink
		under.Sid = q.underSid
		out = append(out, under)
	}
	return out
}

// betterSingleSideProp breaks ties when MergeProps sees duplicate rows for the
// same (book, market, subject, side): linked rows win, preferred FanDuel 42.*
// links beat non-42 links, then prices closest to -110.
func betterSingleSideProp(a, b Prop) bool {
	if (a.Link != "") != (b.Link != "") {
		return a.Link != ""
	}
	if PreferFanDuelLink(a.Book, b.Link, a.Link) {
		return true
	}
	if PreferFanDuelLink(b.Book, a.Link, b.Link) {
		return false
	}
	return absInt(a.Price+110) < absInt(b.Price+110)
}

// impliedProb converts American odds into raw implied probability in [0, 1].
func impliedProb(american int) float64 {
	if american < 0 {
		return float64(-american) / float64(-american+100)
	}
	if american > 0 {
		return 100.0 / float64(american+100)
	}
	return 0
}

// absInt returns |x|.
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// normalizePropSubject normalizes a player or team name for grouping and merging
// prop quotes (lowercased, punctuation stripped, whitespace collapsed, trailing
// generational suffixes dropped).
func normalizePropSubject(subject string) string {
	lower := strings.ToLower(subject)
	var b strings.Builder
	b.Grow(len(lower))
	for _, r := range lower {
		switch r {
		case '.', '\'', '-', ',':
		default:
			b.WriteRune(r)
		}
	}
	fields := strings.Fields(b.String())
	if len(fields) == 0 {
		return ""
	}
	switch fields[len(fields)-1] {
	case "jr", "sr", "ii", "iii", "iv", "v":
		if len(fields) > 1 {
			fields = fields[:len(fields)-1]
		}
	}
	return strings.Join(fields, " ")
}

// propResponse is one flat prop quote from Parlay API's /props array.
type propResponse struct {
	EventID        string   `json:"event_id"`
	Bookmaker      string   `json:"bookmaker"`
	Player         string   `json:"player"`
	PlayerName     string   `json:"player_name"`
	MarketKey      string   `json:"market_key"`
	Period         string   `json:"period"`
	OddsType       string   `json:"odds_type"`
	ProjectionType string   `json:"projection_type"`
	Line           *float64 `json:"line"`
	OverPrice      *int     `json:"over_price"`
	UnderPrice     *int     `json:"under_price"`
	OverLink       string   `json:"over_link"`
	UnderLink      string   `json:"under_link"`
	OverSid        string   `json:"over_sid"`
	UnderSid       string   `json:"under_sid"`
}
