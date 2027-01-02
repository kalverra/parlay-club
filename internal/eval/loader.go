package eval

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/signals"
)

// LoadMarketSlate reconstructs a leak-free pre-kickoff market slate from
// archived api_responses/api_bodies (fetched_at < kickoff), deduplicates
// multi-book quotes to one canonical median-price line per selection, and
// grades each canonical leg against final scores and archived ESPN boxscores.
func LoadMarketSlate(ctx context.Context, store *db.Store, filter Filter) (MarketSlate, error) {
	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return MarketSlate{}, fmt.Errorf("load weeks: %w", err)
	}
	weeks := replay.FilterWeeks(allWeeks, replay.ReplayFilter{
		Season:   filter.Season,
		FromWeek: filter.FromWeek,
		ToWeek:   filter.ToWeek,
	})

	slate := MarketSlate{
		Coverage: DataCoverage{
			SettledByMarket: make(map[string]int),
		},
	}

	seasonTeamWeeks := make(map[int][]db.NFLverseTeamWeek)
	seasonPlayerWeeks := make(map[int][]db.NFLversePlayerWeek)

	for _, week := range weeks {
		if err := ctx.Err(); err != nil {
			return MarketSlate{}, err
		}
		if _, ok := seasonTeamWeeks[week.Season]; !ok {
			tw, err := store.NFLverseTeamWeeksForSeason(ctx, week.Season, 2)
			if err == nil {
				seasonTeamWeeks[week.Season] = tw
			} else {
				seasonTeamWeeks[week.Season] = nil
			}
		}
		if _, ok := seasonPlayerWeeks[week.Season]; !ok {
			pw, err := store.NFLversePlayerWeeksForSeason(ctx, week.Season, 2)
			if err == nil {
				seasonPlayerWeeks[week.Season] = pw
			} else {
				seasonPlayerWeeks[week.Season] = nil
			}
		}
		weekTeamEPA := buildPriorTeamEPA(seasonTeamWeeks[week.Season], week.WeekNum)
		weekPlayerStats := buildPriorPlayerStats(seasonPlayerWeeks[week.Season], week.WeekNum)

		weekGames, gamesErr := store.GamesForWeek(ctx, week.ID)
		if gamesErr != nil {
			return MarketSlate{}, fmt.Errorf("load week %d games: %w", week.ID, gamesErr)
		}
		slate.Coverage.TotalGames += len(weekGames)

		matchGames := replay.BuildMatchGames(weekGames)
		archiveCache := replay.NewArchiveCache()

		for _, g := range weekGames {
			if err := ctx.Err(); err != nil {
				return MarketSlate{}, err
			}
			if g.Status != db.GameFinal {
				continue
			}
			slate.Coverage.FinalGames++

			cov, evalGame := evaluateFinalGame(
				ctx,
				store,
				week,
				g,
				matchGames,
				archiveCache,
				weekTeamEPA,
				weekPlayerStats,
				seasonPlayerWeeks[week.Season],
			)
			slate.Coverage.addGame(cov)
			if evalGame != nil {
				slate.Games = append(slate.Games, *evalGame)
			}

			if err := sleepGamePace(ctx, filter.GamePace); err != nil {
				return MarketSlate{}, err
			}
		}
	}

	assignSlateLegIDs(slate.Games)
	return slate, nil
}

// evaluateFinalGame reconstructs pre-kickoff odds, builds canonical legs, and
// grades one final game against its final score and archived ESPN boxscore.
func evaluateFinalGame(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	g db.Game,
	matchGames []odds.MatchGame,
	archiveCache *replay.ArchiveCache,
	teamEPA map[string]*analyzer.TeamDefenseProfile,
	playerStats map[string]analyzer.PlayerStats,
	seasonPlayerWeeks []db.NFLversePlayerWeek,
) (gameCoverage, *EvaluatedGame) {
	cov := gameCoverage{
		SettledByMarket: make(map[string]int),
	}

	_, rosterPlayers := replay.LoadArchivedGameRoster(ctx, store, g)
	preKickoffOdds := replay.LoadPreKickoffGameOdds(
		ctx,
		store,
		g,
		matchGames,
		rosterPlayers,
		archiveCache,
	)
	cov.RawOddsRows = len(preKickoffOdds)
	if len(preKickoffOdds) > 0 {
		cov.GamesWithPreKickoffOdds = 1
	}

	box := replay.LoadArchivedBoxScore(ctx, store, g.ID)
	if box != nil && box.HasStats {
		cov.GamesWithBoxscore = 1
	}

	if len(preKickoffOdds) == 0 {
		return cov, nil
	}

	converted := replay.BuildBasePreKickoffGame(g)
	replay.AttachPreKickoffOddsSignals(&converted, g, preKickoffOdds)
	if len(teamEPA) > 0 {
		converted.HomeEPA = teamEPA[g.HomeTeam]
		converted.AwayEPA = teamEPA[g.AwayTeam]
	}
	if len(rosterPlayers) > 0 {
		// Reconstruct leak-free pre-kickoff injuries strictly from archived
		// pre-kickoff rosters (never g.InjuriesJSON, which may be post-game).
		preKickoffMeta := db.Game{HomeTeam: g.HomeTeam, AwayTeam: g.AwayTeam}
		converted.Injuries = analyzer.ToAnalyzerInjuries(analyzer.MergeGameInjuries(preKickoffMeta, rosterPlayers))
		if len(seasonPlayerWeeks) > 0 {
			analyzer.EnrichGameInjuriesAndVacated(&converted, seasonPlayerWeeks, week.WeekNum)
		}
	}

	score := grader.GameScore{
		HomeTeam:  g.HomeTeam,
		AwayTeam:  g.AwayTeam,
		HomeScore: g.HomeScore,
		AwayScore: g.AwayScore,
		Final:     g.Status == db.GameFinal,
	}

	var localLegID int64 = 1
	canonical := buildCanonicalLegs(g, preKickoffOdds, rosterPlayers, &localLegID)
	cov.CanonicalLegs = len(canonical)

	evalGame := EvaluatedGame{
		Game:    converted,
		Season:  week.Season,
		WeekNum: week.WeekNum,
	}

	for _, cl := range canonical {
		leg := cl.leg
		res := grader.GradeLeg(grader.LegInput{
			Market:     leg.Market,
			Team:       leg.Team,
			PlayerID:   leg.PlayerID,
			PlayerName: leg.PlayerName,
			Side:       leg.Side,
			Line:       leg.Line,
		}, score, box)

		switch res {
		case parlay.Won:
			cov.WonLegs++
		case parlay.Lost:
			cov.LostLegs++
		case parlay.Push:
			cov.PushLegs++
			continue
		case parlay.Void:
			cov.VoidLegs++
			continue
		case parlay.Pending:
			cov.PendingLegs++
			continue
		case parlay.NeedsGrading:
			cov.NeedsGradingLegs++
			continue
		default:
			continue
		}

		cov.SettledLegs++
		cov.SettledByMarket[leg.Market]++

		report := analyzer.GradeLeg(leg, converted, true)
		var stats analyzer.PlayerStats
		if leg.PlayerID != "" {
			stats = playerStats[leg.PlayerID]
		}
		ripOff := report.Value.Tag == analyzer.PriceTagRipOff
		ev := signals.EvaluatePromising(legToSignalInput(leg), converted, stats, ripOff)
		cues := cueKindsToStrings(ev.Cues)
		evalGame.Legs = append(evalGame.Legs, EvaluatedLeg{
			GameID:      g.ID,
			Season:      week.Season,
			WeekNum:     week.WeekNum,
			Leg:         leg,
			Report:      report,
			Result:      res,
			DecimalOdds: parlay.AmericanToDecimal(leg.Odds),
			HoldPct:     lookupQuoteHold(converted, leg),
			Family:      MarketFamilyFor(leg.Market),
			BookCount:   cl.bookCount,
			StatsCues:   cues,
			CueCount:    len(cues),
			StoryKind:   string(ev.Story.Kind),
			IsPromising: ev.Promising,
		})
	}

	if len(evalGame.Legs) == 0 {
		return cov, nil
	}
	// Sharp and quote maps are only needed while grading legs and looking up
	// per-leg hold above; drop them so RAM does not retain them across the full
	// season slate.
	evalGame.Game.Sharp = nil
	evalGame.Game.SharpByLine = nil
	evalGame.Game.Quotes = nil
	return cov, &evalGame
}

// assignSlateLegIDs assigns dense, globally unique Leg.ID and Report.LegID
// values (1..N) across assembled games so cached and uncached slates match.
func assignSlateLegIDs(games []EvaluatedGame) {
	var nextID int64 = 1
	for gi := range games {
		for li := range games[gi].Legs {
			games[gi].Legs[li].Leg.ID = nextID
			games[gi].Legs[li].Report.LegID = nextID
			nextID++
		}
	}
}

func sleepGamePace(ctx context.Context, pace time.Duration) error {
	if pace <= 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(pace)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type canonicalKey struct {
	market     string
	team       string
	playerKey  string
	side       string
	hasLine    bool
	lineScaled int64
}

type canonicalGroup struct {
	key        canonicalKey
	playerName string
	playerID   string
	position   string
	line       *float64
	byBook     map[string]float64
	allProbs   []float64
}

type rosterLookupEntry struct {
	athleteID string
	position  string
	team      string
}

type playerIdentity struct {
	team      string
	athleteID string
	position  string
}

// canonicalRow returns the implied probability and normalized market for a row
// that can become a canonical leg. Rows without a valid price or market are
// skipped before both player resolution and grouping.
func canonicalRow(row db.Odds) (prob float64, market string, ok bool) {
	prob = parlay.ImpliedProb(row.Price)
	if !(prob > 0 && prob < 1) {
		return 0, "", false
	}
	market = strings.ToUpper(strings.TrimSpace(row.MarketType))
	if market == "" {
		return 0, "", false
	}
	return prob, market, true
}

// resolvePlayers returns one identity per row, parallel to rows by index, built
// per normalized player name for the game before rows are grouped. The
// archived roster wins; a name missing a team on every row takes the single
// home or away team seen on the game's own rows. When both teams appear for one
// name, two players share it, so each row keeps its own team, roster athlete
// ID, and position, while blank-team rows of that name stay blank.
func resolvePlayers(
	game db.Game,
	rows []db.Odds,
	rosterPlayers []db.RosterPlayer,
) []playerIdentity {
	identities := make([]playerIdentity, len(rows))
	rosterIdx := indexRosterPlayers(rosterPlayers)
	homeTeam := strings.ToUpper(strings.TrimSpace(game.HomeTeam))
	awayTeam := strings.ToUpper(strings.TrimSpace(game.AwayTeam))
	validTeam := func(team string) bool {
		return team != "" && (team == homeTeam || team == awayTeam)
	}

	teamsByName := make(map[string]map[string]struct{})
	for _, row := range rows {
		_, market, ok := canonicalRow(row)
		if !ok || market == "TOTAL" {
			continue
		}
		normName := db.NormalizePlayerName(strings.TrimSpace(row.PlayerName))
		if normName == "" {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if !validTeam(team) {
			continue
		}
		teams := teamsByName[normName]
		if teams == nil {
			teams = make(map[string]struct{})
			teamsByName[normName] = teams
		}
		teams[team] = struct{}{}
	}

	type nameResolution struct {
		identity playerIdentity
		shared   bool
	}
	resolvedNames := make(map[string]nameResolution, len(teamsByName))
	for i, row := range rows {
		market := strings.ToUpper(strings.TrimSpace(row.MarketType))
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		if market == "TOTAL" {
			team = ""
		}
		normName := db.NormalizePlayerName(strings.TrimSpace(row.PlayerName))
		if normName == "" {
			identities[i] = playerIdentity{team: team}
			continue
		}

		res, ok := resolvedNames[normName]
		if !ok {
			teams := teamsByName[normName]
			res.shared = len(teams) > 1
			if !res.shared {
				representativeTeam := ""
				for seen := range teams {
					representativeTeam = seen
				}
				if entry, found := lookupRosterPlayer(rosterIdx, normName, representativeTeam); found {
					res.identity.athleteID = entry.athleteID
					res.identity.position = entry.position
					if validTeam(entry.team) {
						res.identity.team = entry.team
					}
				}
				if res.identity.team == "" && representativeTeam != "" {
					res.identity.team = representativeTeam
				}
			}
			resolvedNames[normName] = res
		}

		if !res.shared {
			identity := res.identity
			if team != "" {
				identity.team = team
			}
			identities[i] = identity
			continue
		}

		identity := playerIdentity{team: team}
		if team != "" {
			if entry, found := rosterIdx[normName+"|"+team]; found {
				identity.athleteID = entry.athleteID
				identity.position = entry.position
			}
		}
		identities[i] = identity
	}
	return identities
}

type canonicalLeg struct {
	leg       analyzer.Leg
	bookCount int
}

func buildCanonicalLegs(
	game db.Game,
	rows []db.Odds,
	rosterPlayers []db.RosterPlayer,
	nextLegID *int64,
) []canonicalLeg {
	identities := resolvePlayers(game, rows, rosterPlayers)
	groups := make(map[canonicalKey]*canonicalGroup, len(rows))

	for i, row := range rows {
		prob, market, ok := canonicalRow(row)
		if !ok {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(row.Team))
		side := strings.ToUpper(strings.TrimSpace(row.Side))
		if market == "ANYTIME_TD" && side == "" {
			side = "YES"
		}

		playerName := strings.TrimSpace(row.PlayerName)
		normPlayer := db.NormalizePlayerName(playerName)
		var playerID, position string
		if normPlayer != "" {
			identity := identities[i]
			team = identity.team
			playerID = identity.athleteID
			position = identity.position
		}
		if market == "TOTAL" {
			team = ""
		}

		playerKey := normPlayer
		if playerID != "" {
			playerKey = playerID
		}

		key := canonicalKey{
			market:    market,
			team:      team,
			playerKey: playerKey,
			side:      side,
		}
		if row.Line != nil {
			key.hasLine = true
			key.lineScaled = int64(math.Round(*row.Line * 1e6))
		}

		grp, exists := groups[key]
		if !exists {
			var lineCopy *float64
			if row.Line != nil {
				v := *row.Line
				lineCopy = &v
			}
			grp = &canonicalGroup{
				key:        key,
				playerName: playerName,
				playerID:   playerID,
				position:   position,
				line:       lineCopy,
				byBook:     make(map[string]float64),
			}
			groups[key] = grp
		} else {
			if grp.playerID == "" && playerID != "" {
				grp.playerID = playerID
			}
			if grp.position == "" && position != "" {
				grp.position = position
			}
		}

		book := strings.ToLower(strings.TrimSpace(row.Book))
		if book != "" {
			if _, seen := grp.byBook[book]; !seen {
				grp.byBook[book] = prob
			}
		} else {
			grp.allProbs = append(grp.allProbs, prob)
		}
	}

	keys := make([]canonicalKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, compareCanonicalKeys)

	legs := make([]canonicalLeg, 0, len(keys))
	for _, k := range keys {
		grp := groups[k]
		probs := make([]float64, 0, len(grp.byBook)+len(grp.allProbs))
		for _, p := range grp.byBook {
			probs = append(probs, p)
		}
		probs = append(probs, grp.allProbs...)
		if len(probs) == 0 {
			continue
		}
		medianProb := medianFloat64(probs)
		if !(medianProb > 0 && medianProb < 1) {
			continue
		}
		american := parlay.DecimalToAmerican(1.0 / medianProb)
		if american == 0 {
			continue
		}

		id := *nextLegID
		*nextLegID++

		legs = append(legs, canonicalLeg{
			leg: analyzer.Leg{
				ID:         id,
				GameID:     game.ID,
				Market:     k.market,
				Team:       k.team,
				PlayerID:   grp.playerID,
				PlayerName: grp.playerName,
				Position:   grp.position,
				Side:       k.side,
				Line:       grp.line,
				Odds:       american,
			},
			bookCount: len(grp.byBook),
		})
	}
	return legs
}

func compareCanonicalKeys(a, b canonicalKey) int {
	if c := cmp.Compare(a.market, b.market); c != 0 {
		return c
	}
	if c := cmp.Compare(a.team, b.team); c != 0 {
		return c
	}
	if c := cmp.Compare(a.playerKey, b.playerKey); c != 0 {
		return c
	}
	if c := cmp.Compare(a.side, b.side); c != 0 {
		return c
	}
	if a.hasLine != b.hasLine {
		if !a.hasLine {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.lineScaled, b.lineScaled)
}

func indexRosterPlayers(players []db.RosterPlayer) map[string]rosterLookupEntry {
	idx := make(map[string]rosterLookupEntry, len(players)*2)
	for _, p := range players {
		norm := p.NormName
		if norm == "" {
			norm = db.NormalizePlayerName(p.FullName)
		}
		if norm == "" || p.AthleteID == "" {
			continue
		}
		team := strings.ToUpper(strings.TrimSpace(p.Team))
		entry := rosterLookupEntry{
			athleteID: p.AthleteID,
			position:  p.Position,
			team:      team,
		}
		if team != "" {
			idx[norm+"|"+team] = entry
		}
		if _, exists := idx[norm]; !exists {
			idx[norm] = entry
		}
	}
	return idx
}

func lookupRosterPlayer(idx map[string]rosterLookupEntry, normName, team string) (rosterLookupEntry, bool) {
	if team != "" {
		if entry, ok := idx[normName+"|"+team]; ok {
			return entry, true
		}
	}
	entry, ok := idx[normName]
	return entry, ok
}

func lookupQuoteHold(game analyzer.Game, leg analyzer.Leg) float64 {
	if len(game.Quotes) == 0 {
		return 0
	}
	key := analyzer.SharpLineKey{
		MarketType: strings.ToUpper(strings.TrimSpace(leg.Market)),
		Team:       strings.ToUpper(strings.TrimSpace(leg.Team)),
		PlayerName: db.NormalizePlayerName(leg.PlayerName),
		Side:       strings.ToUpper(strings.TrimSpace(leg.Side)),
	}
	if key.MarketType == "TOTAL" {
		key.Team = ""
	}
	if leg.Line != nil {
		key.HasLine = true
		key.LineScaled = int64(math.Round(*leg.Line * 1e6))
	}
	if q, ok := game.Quotes[key]; ok {
		return q.HoldPct
	}
	if key.Team != "" {
		key.Team = ""
		if q, ok := game.Quotes[key]; ok {
			return q.HoldPct
		}
	}
	return 0
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := slices.Clone(vals)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2.0
}
