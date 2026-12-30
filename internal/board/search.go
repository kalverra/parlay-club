package board

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

const (
	defaultMaxPlayers = 8
	defaultMaxGames   = 3

	defaultSearchPlayers = 6
	defaultSearchGames   = 4
	defaultSearchLines   = 8
	defaultMaxQuickGames = 5
)

// SuggestInput configures one player-and-game autofill query against cached
// week data.
type SuggestInput struct {
	Query      string
	Games      []db.Game
	Rows       []Row
	Roster     []db.RosterPlayer
	Aliases    map[string][]string
	Now        time.Time
	MaxPlayers int
	MaxGames   int
}

// SuggestResult holds ranked player and game suggestions for an autofill menu.
type SuggestResult struct {
	Players []PlayerSuggestion
	Games   []GameSuggestion
}

// PlayerSuggestion is one ranked roster player candidate for the autofill menu.
type PlayerSuggestion struct {
	PlayerID     string
	Name         string
	Position     string
	Team         string
	TeamLogo     string
	HeadshotURL  string
	Initials     string
	GameID       string
	Matchup      string
	Kickoff      time.Time
	LineCount    int
	GameHasProps bool
}

// GameSuggestion is one upcoming game candidate for the autofill menu.
type GameSuggestion struct {
	GameID    string
	Matchup   string
	AwayLogo  string
	HomeLogo  string
	Kickoff   time.Time
	PropCount int
}

// SearchInput configures one unified header-search query against cached week
// data.
type SearchInput struct {
	Query         string
	Games         []db.Game
	Rows          []Row
	Roster        []db.RosterPlayer
	Aliases       map[string][]string
	Odds          []db.Odds
	Now           time.Time
	MaxPlayers    int
	MaxGames      int
	MaxLines      int
	MaxQuickGames int
}

// SearchResult holds grouped, ranked header-search results.
type SearchResult struct {
	Query   string
	Players []PlayerSuggestion
	Games   []GameSuggestion
	Lines   []LineSuggestion
}

// LineSuggestion is one ranked primary board selection paired with its
// analyzer Hit chance.
type LineSuggestion struct {
	Row       Row
	Matchup   string
	AwayLogo  string
	HomeLogo  string
	HitChance analyzer.HitChance
}

type rowSearchMatch struct {
	ownSubject bool
	market     bool
	line       bool
}

type lineCandidate struct {
	suggestion LineSuggestion
	tier       int
	ownSubject bool
	kickoff    time.Time
	selection  string
	gameID     string
	side       string
}

type searchToken struct {
	raw    string
	norm   string
	signed bool
}

type matchQuality int

const (
	matchNone matchQuality = iota
	matchFullPrefix
	matchWordPrefix
	matchAliasPrefix
	matchSubstring
)

type playerCandidate struct {
	suggestion  PlayerSuggestion
	tier        int
	quality     matchQuality
	posPriority int
}

// Suggest returns ranked offensive-first player suggestions and matching
// upcoming games for an autofill query against cached week data.
func Suggest(input SuggestInput) SuggestResult {
	needle := normalize(input.Query)
	if needle == "" {
		return SuggestResult{}
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	maxPlayers := input.MaxPlayers
	if maxPlayers <= 0 {
		maxPlayers = defaultMaxPlayers
	}
	maxGames := input.MaxGames
	if maxGames <= 0 {
		maxGames = defaultMaxGames
	}

	upcomingGames := make([]db.Game, 0, len(input.Games))
	gamesByID := make(map[string]db.Game, len(input.Games))
	gameByTeam := make(map[string]db.Game, len(input.Games)*2)
	for _, game := range input.Games {
		if game.Kickoff.Before(now) || game.Status == db.GameFinal {
			continue
		}
		upcomingGames = append(upcomingGames, game)
		gamesByID[game.ID] = game
		if game.AwayTeam != "" {
			gameByTeam[strings.ToUpper(game.AwayTeam)] = game
		}
		if game.HomeTeam != "" {
			gameByTeam[strings.ToUpper(game.HomeTeam)] = game
		}
	}

	gamePropCount := make(map[string]int, len(upcomingGames))
	playerLinesByID := make(map[string]map[string]struct{})
	playerLinesByNameTeam := make(map[string]map[string]struct{})
	for _, row := range input.Rows {
		if _, ok := gamesByID[row.GameID]; !ok {
			continue
		}
		if row.Category == CategoryLines {
			continue
		}
		gamePropCount[row.GameID]++
		lk := lineKey(row)
		if row.PlayerID != "" {
			addLineKey(playerLinesByID, row.PlayerID, lk)
		} else if row.PlayerName != "" {
			nameTeam := normalize(row.PlayerName) + "|" + strings.ToUpper(row.Team)
			addLineKey(playerLinesByNameTeam, nameTeam, lk)
		}
	}

	candidates := make([]playerCandidate, 0, len(input.Roster))
	for _, player := range input.Roster {
		game, ok := gameByTeam[strings.ToUpper(player.Team)]
		if !ok {
			continue
		}
		quality := matchPlayerQuery(player, input.Aliases[player.AthleteID], needle)
		if quality == matchNone {
			continue
		}

		lineCount := countPlayerLines(player, playerLinesByID, playerLinesByNameTeam)
		gameHasProps := gamePropCount[game.ID] > 0
		candidates = append(candidates, playerCandidate{
			suggestion: PlayerSuggestion{
				PlayerID:     player.AthleteID,
				Name:         player.FullName,
				Position:     strings.ToUpper(strings.TrimSpace(player.Position)),
				Team:         player.Team,
				TeamLogo:     teamLogoForGame(game, player.Team),
				HeadshotURL:  player.HeadshotURL,
				Initials:     playerInitials(player.FullName),
				GameID:       game.ID,
				Matchup:      game.AwayTeam + " @ " + game.HomeTeam,
				Kickoff:      game.Kickoff,
				LineCount:    lineCount,
				GameHasProps: gameHasProps,
			},
			tier:        playerSuggestTier(player.Position, lineCount, gameHasProps),
			quality:     quality,
			posPriority: offensivePositionPriority(player.Position),
		})
	}

	slices.SortStableFunc(candidates, comparePlayerCandidates)
	if len(candidates) > maxPlayers {
		candidates = candidates[:maxPlayers]
	}

	players := make([]PlayerSuggestion, len(candidates))
	for i, c := range candidates {
		players[i] = c.suggestion
	}

	games := make([]GameSuggestion, 0, len(upcomingGames))
	for _, game := range upcomingGames {
		if !gameMatchesSuggestQuery(game, needle) {
			continue
		}
		games = append(games, GameSuggestion{
			GameID:    game.ID,
			Matchup:   game.AwayTeam + " @ " + game.HomeTeam,
			AwayLogo:  db.StringValue(game.AwayLogo),
			HomeLogo:  db.StringValue(game.HomeLogo),
			Kickoff:   game.Kickoff,
			PropCount: gamePropCount[game.ID],
		})
	}

	slices.SortStableFunc(games, compareGameSuggestions)
	if len(games) > maxGames {
		games = games[:maxGames]
	}

	return SuggestResult{
		Players: players,
		Games:   games,
	}
}

// Search returns grouped Games, Players, and Lines from cached week data. An
// empty query returns up to MaxQuickGames upcoming games ordered by kickoff so
// opening search offers immediate one-tap game jumps. Typed queries return
// offensive-first player and game matches plus primary board lines whose Hit
// chances come from the analyzer's fair-probability resolver.
func Search(input SearchInput) SearchResult {
	query := strings.TrimSpace(input.Query)
	needle := normalize(query)
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	upcomingGames, gamesByID := searchUpcomingGames(input.Games, now)

	if needle == "" {
		maxQuickGames := defaultMaxQuickGames
		if input.MaxQuickGames > 0 {
			maxQuickGames = input.MaxQuickGames
		}
		return SearchResult{
			Query: query,
			Games: quickGameSuggestions(upcomingGames, input.Rows, maxQuickGames),
		}
	}

	maxPlayers := defaultSearchPlayers
	if input.MaxPlayers > 0 {
		maxPlayers = input.MaxPlayers
	}
	maxGames := defaultSearchGames
	if input.MaxGames > 0 {
		maxGames = input.MaxGames
	}
	maxLines := defaultSearchLines
	if input.MaxLines > 0 {
		maxLines = input.MaxLines
	}

	base := Suggest(SuggestInput{
		Query:      query,
		Games:      upcomingGames,
		Rows:       input.Rows,
		Roster:     input.Roster,
		Aliases:    input.Aliases,
		Now:        now,
		MaxPlayers: maxPlayers,
		MaxGames:   maxGames,
	})
	return SearchResult{
		Query:   query,
		Players: base.Players,
		Games:   base.Games,
		Lines:   searchLines(parseSearchTokens(query), now, gamesByID, input, maxLines),
	}
}

func searchUpcomingGames(games []db.Game, now time.Time) ([]db.Game, map[string]db.Game) {
	upcoming := make([]db.Game, 0, len(games))
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		if game.Kickoff.Before(now) || game.Status == db.GameFinal {
			continue
		}
		upcoming = append(upcoming, game)
		byID[game.ID] = game
	}
	return upcoming, byID
}

func quickGameSuggestions(games []db.Game, rows []Row, maxGames int) []GameSuggestion {
	propCounts := make(map[string]int, len(games))
	for _, row := range rows {
		if row.Category == CategoryLines {
			continue
		}
		propCounts[row.GameID]++
	}
	out := make([]GameSuggestion, 0, len(games))
	for _, game := range games {
		out = append(out, GameSuggestion{
			GameID:    game.ID,
			Matchup:   game.AwayTeam + " @ " + game.HomeTeam,
			AwayLogo:  db.StringValue(game.AwayLogo),
			HomeLogo:  db.StringValue(game.HomeLogo),
			Kickoff:   game.Kickoff,
			PropCount: propCounts[game.ID],
		})
	}
	slices.SortStableFunc(out, compareGameSuggestions)
	if len(out) > maxGames {
		out = out[:maxGames]
	}
	return out
}

func searchLines(
	tokens []searchToken,
	now time.Time,
	gamesByID map[string]db.Game,
	input SearchInput,
	maxLines int,
) []LineSuggestion {
	if len(tokens) == 0 || maxLines <= 0 || len(input.Rows) == 0 {
		return nil
	}
	positions := searchRosterPositions(input.Roster)
	resolver := analyzer.NewFairProbResolver(input.Odds)
	candidates := make([]lineCandidate, 0, maxLines*2)
	gameContexts := make(map[string][]string)
	marketFields := make(map[string][]string)
	for _, row := range input.Rows {
		if row.IsAlt || row.Market == "" || row.Market == "OTHER" {
			continue
		}
		game, ok := gamesByID[row.GameID]
		if !ok {
			continue
		}
		if !row.Kickoff.IsZero() && row.Kickoff.Before(now) {
			continue
		}
		context, ok := gameContexts[row.GameID]
		if !ok {
			context = searchGameContextFields(game)
			gameContexts[row.GameID] = context
		}
		marketKey := row.Market + "\x00" + row.Side
		market, ok := marketFields[marketKey]
		if !ok {
			market = searchMarketFields(row)
			marketFields[marketKey] = market
		}
		match, ok := matchSearchRow(row, game, input.Aliases, tokens, context, market)
		if !ok {
			continue
		}
		position := searchRowPosition(row, positions)
		hit := searchRowHitChance(row, resolver)
		// web.rowOutsideVersusRules reads Report.Hit through board.RowHitPct, so
		// the returned copy must carry the resolved Hit chance.
		row.Report.Hit = hit
		kickoff := row.Kickoff
		if kickoff.IsZero() {
			kickoff = game.Kickoff
		}
		candidates = append(candidates, lineCandidate{
			suggestion: LineSuggestion{
				Row:       row,
				Matchup:   game.AwayTeam + " @ " + game.HomeTeam,
				AwayLogo:  db.StringValue(game.AwayLogo),
				HomeLogo:  db.StringValue(game.HomeLogo),
				HitChance: hit,
			},
			tier:       lineSearchTier(row, match, position),
			ownSubject: match.ownSubject,
			kickoff:    kickoff,
			selection:  row.Text,
			gameID:     row.GameID,
			side:       row.Side,
		})
	}
	slices.SortStableFunc(candidates, compareLineCandidates)
	if len(candidates) > maxLines {
		candidates = candidates[:maxLines]
	}
	lines := make([]LineSuggestion, len(candidates))
	for i, candidate := range candidates {
		lines[i] = candidate.suggestion
	}
	return lines
}

func parseSearchTokens(query string) []searchToken {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	tokens := make([]searchToken, 0, len(fields))
	for _, raw := range fields {
		norm := normalize(raw)
		if norm == "" {
			continue
		}
		tokens = append(tokens, searchToken{
			raw:    raw,
			norm:   norm,
			signed: isSignedNumericToken(raw),
		})
	}
	return tokens
}

func isSignedNumericToken(raw string) bool {
	if len(raw) < 2 || (raw[0] != '+' && raw[0] != '-') {
		return false
	}
	return unicode.IsDigit(rune(raw[1]))
}

func searchRosterPositions(roster []db.RosterPlayer) map[string]string {
	if len(roster) == 0 {
		return nil
	}
	index := make(map[string]string, len(roster)*2)
	for _, player := range roster {
		position := strings.ToUpper(strings.TrimSpace(player.Position))
		if position == "" {
			continue
		}
		if player.AthleteID != "" {
			index["id:"+player.AthleteID] = position
		}
		if name := normalize(player.FullName); name != "" {
			index["name:"+name+"|"+strings.ToUpper(player.Team)] = position
		}
	}
	return index
}

func searchRowPosition(row Row, positions map[string]string) string {
	if position := strings.ToUpper(strings.TrimSpace(row.Position)); position != "" {
		return position
	}
	if len(positions) > 0 {
		if row.PlayerID != "" {
			if position := positions["id:"+row.PlayerID]; position != "" {
				return position
			}
		}
		if name := normalize(row.PlayerName); name != "" {
			if position := positions["name:"+name+"|"+strings.ToUpper(row.Team)]; position != "" {
				return position
			}
		}
	}
	switch row.Category {
	case CategoryPassing:
		return "QB"
	case CategoryRushing:
		return "RB"
	case CategoryReceiving, CategoryTDs:
		return "WR"
	case CategoryKicking:
		return "K"
	default:
		return ""
	}
}

func searchGameContextFields(game db.Game) []string {
	return normalizeSearchFields(
		game.AwayTeam,
		game.HomeTeam,
		game.AwayName,
		game.HomeName,
		game.AwayTeam+" @ "+game.HomeTeam,
		game.AwayName+" at "+game.HomeName,
	)
}

func matchSearchRow(
	row Row,
	game db.Game,
	aliases map[string][]string,
	tokens []searchToken,
	context []string,
	marketFields []string,
) (rowSearchMatch, bool) {
	own := searchOwnSubjectFields(row, game, aliases)
	lineRaw := searchLineRawFields(row)
	lineFields := normalizeSearchFields(lineRaw...)
	selectionNorm := normalize(row.Text)
	selectionRaw := strings.ToLower(strings.TrimSpace(row.Text))
	var matched rowSearchMatch
	for _, token := range tokens {
		if token.signed {
			if !containsSearchToken(lineRaw, token.raw) && !strings.Contains(selectionRaw, token.raw) {
				return rowSearchMatch{}, false
			}
			matched.line = true
			continue
		}
		tokenOwn := containsSearchToken(own, token.norm)
		tokenContext := containsSearchToken(context, token.norm)
		tokenMarket := containsSearchToken(marketFields, token.norm)
		tokenLine := containsSearchToken(lineFields, token.norm)
		tokenSelection := selectionNorm != "" && strings.Contains(selectionNorm, token.norm)
		if !tokenOwn && !tokenContext && !tokenMarket && !tokenLine && !tokenSelection {
			return rowSearchMatch{}, false
		}
		matched.ownSubject = matched.ownSubject || tokenOwn
		matched.market = matched.market || tokenMarket
		matched.line = matched.line || tokenLine
	}
	return matched, true
}

func searchOwnSubjectFields(row Row, game db.Game, aliases map[string][]string) []string {
	raw := []string{row.PlayerName, row.Team}
	if row.Team != "" {
		if strings.EqualFold(row.Team, game.AwayTeam) {
			raw = append(raw, game.AwayName)
		}
		if strings.EqualFold(row.Team, game.HomeTeam) {
			raw = append(raw, game.HomeName)
		}
	}
	if row.PlayerID != "" {
		raw = append(raw, aliases[row.PlayerID]...)
	}
	return normalizeSearchFields(raw...)
}

func searchMarketFields(row Row) []string {
	raw := []string{
		row.Market,
		db.MarketLabel(row.Market),
		market.SectionHeading(row.Market),
		row.Side,
	}
	raw = append(raw, searchMarketAliases(row.Market)...)
	return normalizeSearchFields(raw...)
}

func searchMarketAliases(marketType string) []string {
	switch strings.ToUpper(strings.TrimSpace(marketType)) {
	case "SPREAD":
		return []string{"spread", "line"}
	case "ML", "MONEYLINE":
		return []string{"ml", "moneyline", "money line"}
	case "TOTAL":
		return []string{"total", "over under", "o/u"}
	case "TEAM_TOTAL":
		return []string{"team total", "total"}
	default:
		return nil
	}
}

func searchLineRawFields(row Row) []string {
	if row.Line == nil {
		return nil
	}
	line := *row.Line
	return []string{strings.ToLower(formatLine(line)), strings.ToLower(signedSpread(line))}
}

func normalizeSearchFields(fields ...string) []string {
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if normalized := normalize(field); normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

func containsSearchToken(fields []string, token string) bool {
	for _, field := range fields {
		if strings.Contains(field, token) {
			return true
		}
	}
	return false
}

func lineSearchTier(row Row, match rowSearchMatch, position string) int {
	if match.ownSubject && (match.market || match.line) {
		return 0
	}
	switch strings.ToUpper(strings.TrimSpace(row.Market)) {
	case "SPREAD", "TOTAL", "ML", "MONEYLINE":
		return 1
	}
	if isOffensiveSkillPosition(position) {
		return 2
	}
	return 3
}

func compareLineCandidates(a, b lineCandidate) int {
	if a.tier != b.tier {
		return a.tier - b.tier
	}
	if a.ownSubject != b.ownSubject {
		if a.ownSubject {
			return -1
		}
		return 1
	}
	if !a.kickoff.Equal(b.kickoff) {
		if a.kickoff.Before(b.kickoff) {
			return -1
		}
		return 1
	}
	if a.selection != b.selection {
		return strings.Compare(a.selection, b.selection)
	}
	if a.gameID != b.gameID {
		return strings.Compare(a.gameID, b.gameID)
	}
	return strings.Compare(a.side, b.side)
}

func searchRowHitChance(row Row, resolver *analyzer.FairProbResolver) analyzer.HitChance {
	if row.Report.Hit.Percent != "" {
		return row.Report.Hit
	}
	if row.Odds == 0 || row.GameID == "" || row.Market == "" || row.Market == "OTHER" {
		return analyzer.HitChance{}
	}
	return resolver.HitChance(searchLegFromRow(row))
}

func searchLegFromRow(row Row) db.Leg {
	return db.Leg{
		GameID:     db.OptionalString(row.GameID),
		MarketType: strings.ToUpper(strings.TrimSpace(row.Market)),
		Team:       db.OptionalString(row.Team),
		PlayerName: db.OptionalString(row.PlayerName),
		PlayerID:   db.OptionalString(row.PlayerID),
		Side:       db.OptionalString(strings.ToUpper(strings.TrimSpace(row.Side))),
		Line:       row.Line,
		IsAlt:      row.IsAlt,
		Odds:       row.Odds,
	}
}

func addLineKey(index map[string]map[string]struct{}, ownerKey, lk string) {
	keys := index[ownerKey]
	if keys == nil {
		keys = make(map[string]struct{})
		index[ownerKey] = keys
	}
	keys[lk] = struct{}{}
}

func countPlayerLines(
	player db.RosterPlayer,
	byID map[string]map[string]struct{},
	byNameTeam map[string]map[string]struct{},
) int {
	if keys := byID[player.AthleteID]; len(keys) > 0 {
		return len(keys)
	}
	nameTeam := normalize(player.FullName) + "|" + strings.ToUpper(player.Team)
	return len(byNameTeam[nameTeam])
}

func matchPlayerQuery(player db.RosterPlayer, aliases []string, needle string) matchQuality {
	normName := normalize(player.FullName)
	if normName != "" {
		if strings.HasPrefix(normName, needle) {
			return matchFullPrefix
		}
		if hasWordPrefix(normName, needle) {
			return matchWordPrefix
		}
	}

	best := matchNone
	for _, alias := range aliases {
		normAlias := normalize(alias)
		if normAlias == "" {
			continue
		}
		if strings.HasPrefix(normAlias, needle) || hasWordPrefix(normAlias, needle) {
			return matchAliasPrefix
		}
		if strings.Contains(normAlias, needle) {
			best = matchSubstring
		}
	}

	if normName != "" && strings.Contains(normName, needle) {
		return matchSubstring
	}
	return best
}

func hasWordPrefix(norm, needle string) bool {
	for word := range strings.FieldsSeq(norm) {
		if strings.HasPrefix(word, needle) {
			return true
		}
	}
	return false
}

func playerSuggestTier(position string, lineCount int, gameHasProps bool) int {
	if !isOffensiveSkillPosition(position) {
		return 4
	}
	if lineCount > 0 {
		return 1
	}
	if !gameHasProps {
		return 2
	}
	return 3
}

func isOffensiveSkillPosition(position string) bool {
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "QB", "RB", "WR", "TE", "K":
		return true
	default:
		return false
	}
}

func offensivePositionPriority(position string) int {
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "QB":
		return 0
	case "RB":
		return 1
	case "WR":
		return 2
	case "TE":
		return 3
	case "K":
		return 4
	default:
		return 5
	}
}

func comparePlayerCandidates(a, b playerCandidate) int {
	if a.tier != b.tier {
		return a.tier - b.tier
	}
	if a.quality != b.quality {
		return int(a.quality) - int(b.quality)
	}
	if a.suggestion.LineCount != b.suggestion.LineCount {
		return b.suggestion.LineCount - a.suggestion.LineCount
	}
	if a.posPriority != b.posPriority {
		return a.posPriority - b.posPriority
	}
	if a.suggestion.Name != b.suggestion.Name {
		return strings.Compare(a.suggestion.Name, b.suggestion.Name)
	}
	return strings.Compare(a.suggestion.PlayerID, b.suggestion.PlayerID)
}

func compareGameSuggestions(a, b GameSuggestion) int {
	if !a.Kickoff.Equal(b.Kickoff) {
		if a.Kickoff.Before(b.Kickoff) {
			return -1
		}
		return 1
	}
	if a.Matchup != b.Matchup {
		return strings.Compare(a.Matchup, b.Matchup)
	}
	return strings.Compare(a.GameID, b.GameID)
}

func gameMatchesSuggestQuery(game db.Game, needle string) bool {
	for _, part := range []string{
		game.AwayTeam,
		game.HomeTeam,
		game.AwayName,
		game.HomeName,
		game.AwayTeam + " @ " + game.HomeTeam,
		game.AwayName + " at " + game.HomeName,
		db.StringValue(game.VenueName),
		db.StringValue(game.VenueID),
	} {
		if part != "" && strings.Contains(normalize(part), needle) {
			return true
		}
	}
	return false
}

func teamLogoForGame(game db.Game, team string) string {
	if strings.EqualFold(team, game.AwayTeam) {
		return db.StringValue(game.AwayLogo)
	}
	if strings.EqualFold(team, game.HomeTeam) {
		return db.StringValue(game.HomeLogo)
	}
	return ""
}

func playerInitials(name string) string {
	initials := make([]rune, 0, 2)
	for word := range strings.FieldsSeq(name) {
		runes := []rune(word)
		if len(runes) == 0 {
			continue
		}
		initials = append(initials, unicode.ToUpper(runes[0]))
		if len(initials) == 2 {
			break
		}
	}
	return string(initials)
}
