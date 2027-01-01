package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/parlay"
)

type historyGameSpec struct {
	id          string
	oddsEventID string
	awayTeam    string
	homeTeam    string
	awayName    string
	homeName    string
	awayESPNID  string
	homeESPNID  string
	awayScore   int
	homeScore   int
	indoor      bool
	// Pre-kickoff Pinnacle lines archived for this game.
	homeML     int
	awayML     int
	homeSpread float64
	spreadOdds int
	totalLine  float64
	totalOdds  int
}

type historyVoteSpec struct {
	voter PersonaID
	value int
}

type historyLegSpec struct {
	persona    PersonaID
	gameID     string
	marketType string
	selection  string
	team       *string
	side       *string
	line       *float64
	odds       int
	result     parlay.Result
	votes      []historyVoteSpec
}

type historyWagerSpec struct {
	persona          PersonaID
	book             string
	stake            float64
	boostPct         float64
	protectionFeePct float64
}

type historyWeekSpec struct {
	weekNum  int
	slipName string
	kickoff  time.Time
	result   parlay.Result
	games    []historyGameSpec
	legs     []historyLegSpec
	wagers   []historyWagerSpec
}

var historyRosterFixtures = []struct {
	fixtureName string
	espnTeamID  string
}{
	{fixtureName: "espn-featured-home-roster", espnTeamID: FeaturedHomeESPNID},
	{fixtureName: "espn-featured-away-roster", espnTeamID: FeaturedAwayESPNID},
	{fixtureName: "espn-roster-kc", espnTeamID: "12"},
	{fixtureName: "espn-roster-nyj", espnTeamID: "20"},
	{fixtureName: "espn-roster-lar", espnTeamID: "14"},
	{fixtureName: "espn-roster-wsh", espnTeamID: "28"},
	{fixtureName: "espn-roster-gb", espnTeamID: "9"},
	{fixtureName: "espn-roster-ne", espnTeamID: "17"},
	{fixtureName: "espn-roster-tb", espnTeamID: "27"},
	{fixtureName: "espn-roster-chi", espnTeamID: "3"},
}

// SeedHistory populates 4 prior completed weeks (weeks 5-8) with final games,
// pre-kickoff archived odds and rosters, settled slips covering all four
// Process vs. Outcome quadrants, a sole-loser Parlay Terrorist loss, 6+
// decided legs per shared persona, leg_votes, and personal wagers, plus the
// active week's pre-kickoff archive snapshot at MorningTime().
func SeedHistory(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	registry *Registry,
) error {
	if store == nil {
		return errors.New("seed history: no store")
	}
	if seed.Week.ID == 0 || seed.SharedGroup.ID == 0 {
		return errors.New("seed history: incomplete seed")
	}

	users := make(map[PersonaID]db.User, len(seed.People))
	sharedIDs := make([]int64, 0, len(SharedPersonas()))
	for _, person := range seed.People {
		users[person.Persona.ID] = person.User
		if person.Persona.Shared {
			sharedIDs = append(sharedIDs, person.User.ID)
		}
	}
	for _, p := range SharedPersonas() {
		if _, ok := users[p.ID]; !ok {
			return fmt.Errorf("seed history: missing shared persona %s", p.ID)
		}
	}

	for _, wk := range historyWeekSpecs() {
		if err := seedHistoryWeek(ctx, store, seed, users, sharedIDs, registry, wk); err != nil {
			return fmt.Errorf("seed history week %d: %w", wk.weekNum, err)
		}
	}

	if err := archiveActiveWeekSnapshot(ctx, store, registry, MorningTime()); err != nil {
		return fmt.Errorf("seed history active snapshot: %w", err)
	}
	return nil
}

func seedHistoryWeek(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	users map[PersonaID]db.User,
	sharedIDs []int64,
	registry *Registry,
	wk historyWeekSpec,
) error {
	week, err := store.UpsertWeek(ctx, seed.Week.Season, seed.Week.SeasonType, wk.weekNum)
	if err != nil {
		return fmt.Errorf("upsert week: %w", err)
	}

	for _, g := range wk.games {
		if _, err := store.UpsertGame(ctx, db.Game{
			ID:          g.id,
			WeekID:      week.ID,
			AwayTeam:    g.awayTeam,
			HomeTeam:    g.homeTeam,
			AwayName:    g.awayName,
			HomeName:    g.homeName,
			AwayESPNID:  g.awayESPNID,
			HomeESPNID:  g.homeESPNID,
			AwayScore:   new(g.awayScore),
			HomeScore:   new(g.homeScore),
			Kickoff:     wk.kickoff,
			Status:      db.GameFinal,
			Indoor:      g.indoor,
			OddsEventID: new(g.oddsEventID),
		}); err != nil {
			return fmt.Errorf("upsert game %s: %w", g.id, err)
		}
	}

	preKickoff := wk.kickoff.Add(-2 * time.Hour)
	linesBody, err := buildHistoryOddsJSON(wk.kickoff, wk.games)
	if err != nil {
		return fmt.Errorf("build odds json: %w", err)
	}
	if err := store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    http.MethodGet,
		URL:       odds.DefaultBaseURL + "/odds",
		Status:    http.StatusOK,
		FetchedAt: preKickoff,
		Body:      linesBody,
	}); err != nil {
		return fmt.Errorf("save odds archive: %w", err)
	}

	if err := archiveRostersAt(ctx, store, registry, preKickoff); err != nil {
		return err
	}

	slip, err := store.CreateSlip(
		ctx,
		seed.SharedGroup.ID,
		week.ID,
		nil,
		wk.slipName,
		db.SlateScopeSundayMain,
		legsPerMember,
		sharedIDs,
	)
	if err != nil {
		return fmt.Errorf("create slip: %w", err)
	}

	voteAt := wk.kickoff.Add(-30 * time.Minute)
	parlayLegs := make([]parlay.Leg, 0, len(wk.legs))
	for _, spec := range wk.legs {
		owner := users[spec.persona]
		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     owner.ID,
			GameID:     new(spec.gameID),
			MarketType: spec.marketType,
			Selection:  spec.selection,
			Team:       spec.team,
			Side:       spec.side,
			Line:       spec.line,
			Odds:       spec.odds,
		})
		if err != nil {
			return fmt.Errorf("create leg %q: %w", spec.selection, err)
		}
		if err := store.SetLegResult(ctx, leg.ID, spec.result, owner.Name); err != nil {
			return fmt.Errorf("grade leg %q: %w", spec.selection, err)
		}
		for _, v := range spec.votes {
			voter := users[v.voter]
			if err := store.SetLegVote(ctx, leg.ID, voter.ID, v.value, voteAt); err != nil {
				return fmt.Errorf("vote leg %q: %w", spec.selection, err)
			}
		}
		parlayLegs = append(parlayLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(spec.odds),
			Result:  spec.result,
		})
	}

	if err := store.SetSlipGrade(ctx, slip.ID, wk.result, db.SlipGraded); err != nil {
		return fmt.Errorf("grade slip: %w", err)
	}

	combinedOdds := parlay.DecimalToAmerican(parlay.CombinedOdds(parlayLegs))
	for _, w := range wk.wagers {
		bettor := users[w.persona]
		if _, err := store.UpsertWager(ctx, db.Wager{
			SlipID:           slip.ID,
			UserID:           bettor.ID,
			Book:             new(w.book),
			Stake:            w.stake,
			Odds:             combinedOdds,
			BoostPct:         w.boostPct,
			ProtectionFeePct: w.protectionFeePct,
			PriceSource:      db.WagerPriceBook,
			CreatedAt:        wk.kickoff,
			UpdatedAt:        wk.kickoff,
		}); err != nil {
			return fmt.Errorf("upsert wager for %s: %w", w.persona, err)
		}
	}
	return nil
}

func archiveActiveWeekSnapshot(
	ctx context.Context,
	store *db.Store,
	registry *Registry,
	fetchedAt time.Time,
) error {
	if registry == nil {
		return nil
	}
	linesBody, ok := registry.Body("parlay-week-9-lines")
	if !ok {
		return errors.New("missing parlay-week-9-lines fixture in registry")
	}
	if err := store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    http.MethodGet,
		URL:       odds.DefaultBaseURL + "/odds",
		Status:    http.StatusOK,
		FetchedAt: fetchedAt,
		Body:      linesBody,
	}); err != nil {
		return fmt.Errorf("save active week odds archive: %w", err)
	}
	return archiveRostersAt(ctx, store, registry, fetchedAt)
}

func archiveRostersAt(
	ctx context.Context,
	store *db.Store,
	registry *Registry,
	fetchedAt time.Time,
) error {
	if registry == nil {
		return nil
	}
	for _, rf := range historyRosterFixtures {
		body, ok := registry.Body(rf.fixtureName)
		if !ok {
			continue
		}
		if err := store.SaveAPIResponse(ctx, archive.Record{
			Source:    "espn",
			Key:       db.ArchiveRosterKey(rf.espnTeamID),
			Method:    http.MethodGet,
			URL:       espn.DefaultBaseURL + "/teams/" + rf.espnTeamID + "/roster",
			Status:    http.StatusOK,
			FetchedAt: fetchedAt,
			Body:      body,
		}); err != nil {
			return fmt.Errorf("save roster archive %s: %w", rf.espnTeamID, err)
		}
	}
	return nil
}

func buildHistoryOddsJSON(kickoff time.Time, games []historyGameSpec) ([]byte, error) {
	type outcomeJSON struct {
		Name  string   `json:"name"`
		Price int      `json:"price"`
		Point *float64 `json:"point,omitempty"`
	}
	type marketJSON struct {
		Key      string        `json:"key"`
		Outcomes []outcomeJSON `json:"outcomes"`
	}
	type bookmakerJSON struct {
		Key     string       `json:"key"`
		Markets []marketJSON `json:"markets"`
	}
	type eventJSON struct {
		ID           string          `json:"id"`
		CommenceTime string          `json:"commence_time"`
		HomeTeam     string          `json:"home_team"`
		AwayTeam     string          `json:"away_team"`
		Bookmakers   []bookmakerJSON `json:"bookmakers"`
	}

	events := make([]eventJSON, 0, len(games))
	commence := kickoff.UTC().Format(time.RFC3339)
	for _, g := range games {
		awaySpread := -g.homeSpread
		events = append(events, eventJSON{
			ID:           g.oddsEventID,
			CommenceTime: commence,
			HomeTeam:     g.homeName,
			AwayTeam:     g.awayName,
			Bookmakers: []bookmakerJSON{
				{
					Key: "pinnacle",
					Markets: []marketJSON{
						{
							Key: "h2h",
							Outcomes: []outcomeJSON{
								{Name: g.homeName, Price: g.homeML},
								{Name: g.awayName, Price: g.awayML},
							},
						},
						{
							Key: "spreads",
							Outcomes: []outcomeJSON{
								{Name: g.homeName, Price: g.spreadOdds, Point: new(g.homeSpread)},
								{Name: g.awayName, Price: g.spreadOdds, Point: new(awaySpread)},
							},
						},
						{
							Key: "totals",
							Outcomes: []outcomeJSON{
								{Name: "Over", Price: g.totalOdds, Point: new(g.totalLine)},
								{Name: "Under", Price: g.totalOdds, Point: new(g.totalLine)},
							},
						},
					},
				},
			},
		})
	}
	return json.Marshal(events)
}

func historyGamesForWeek(weekNum int) []historyGameSpec {
	prefix := fmt.Sprintf("sandbox-w%d", weekNum)
	return []historyGameSpec{
		{
			id:          prefix + "-g1",
			oddsEventID: prefix + "-ev1",
			awayTeam:    "NYJ",
			homeTeam:    "KC",
			awayName:    "New York Jets",
			homeName:    "Kansas City Chiefs",
			awayESPNID:  "20",
			homeESPNID:  "12",
			awayScore:   17,
			homeScore:   27,
			homeML:      125,
			awayML:      -145,
			homeSpread:  -2.5,
			spreadOdds:  -110,
			totalLine:   45.5,
			totalOdds:   -110,
		},
		{
			id:          prefix + "-g2",
			oddsEventID: prefix + "-ev2",
			awayTeam:    "WSH",
			homeTeam:    "LAR",
			awayName:    "Washington Commanders",
			homeName:    "Los Angeles Rams",
			awayESPNID:  "28",
			homeESPNID:  "14",
			awayScore:   20,
			homeScore:   28,
			indoor:      true,
			homeML:      -110,
			awayML:      -110,
			homeSpread:  -2.5,
			spreadOdds:  -110,
			totalLine:   48.5,
			totalOdds:   -110,
		},
		{
			id:          prefix + "-g3",
			oddsEventID: prefix + "-ev3",
			awayTeam:    "NE",
			homeTeam:    "GB",
			awayName:    "New England Patriots",
			homeName:    "Green Bay Packers",
			awayESPNID:  "17",
			homeESPNID:  "9",
			awayScore:   16,
			homeScore:   24,
			homeML:      125,
			awayML:      -145,
			homeSpread:  -3.5,
			spreadOdds:  -110,
			totalLine:   44.5,
			totalOdds:   -110,
		},
	}
}

func historyWeekSpecs() []historyWeekSpec {
	w5Games := historyGamesForWeek(5)
	w6Games := historyGamesForWeek(6)
	// Week 6 uses heavy-favorite Pinnacle lines so -450 / -175 legs grade as Rip Off.
	for i := range w6Games {
		w6Games[i].homeML = -350
		w6Games[i].awayML = 280
	}
	w7Games := historyGamesForWeek(7)
	w8Games := historyGamesForWeek(8)
	for i := range w8Games {
		w8Games[i].homeML = -350
		w8Games[i].awayML = 280
	}
	w8Games[0].homeML = 125
	w8Games[0].awayML = -145

	return []historyWeekSpec{
		{
			// Week 5: Clean Hit (checked, nothing flagged, Won) — 2-win streak start.
			weekNum:  5,
			slipName: "Week 5 Sandbox",
			kickoff:  time.Date(2026, time.October, 11, 17, 0, 0, 0, time.UTC),
			result:   parlay.Won,
			games:    w5Games,
			legs: []historyLegSpec{
				{
					persona: PersonaAda, gameID: "sandbox-w5-g1",
					marketType: "ML", selection: "KC ML", team: new("KC"), side: new("TEAM"),
					odds: 130, result: parlay.Won,
					votes: []historyVoteSpec{
						{voter: PersonaBen, value: -1},
						{voter: PersonaCleo, value: -1},
					},
				},
				{
					persona: PersonaAda, gameID: "sandbox-w5-g2",
					marketType: "SPREAD", selection: "LAR -2.5", team: new("LAR"), side: new("TEAM"),
					line: new(-2.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w5-g2",
					marketType: "TOTAL", selection: "Over 48.5", side: new("OVER"),
					line: new(48.5), odds: -110, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w5-g1",
					marketType: "TOTAL", selection: "Over 45.5", side: new("OVER"),
					line: new(45.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w5-g3",
					marketType: "SPREAD", selection: "GB -3.5", team: new("GB"), side: new("TEAM"),
					line: new(-3.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w5-g3",
					marketType: "TOTAL", selection: "Under 44.5", side: new("UNDER"),
					line: new(44.5), odds: -108, result: parlay.Won,
				},
			},
			wagers: []historyWagerSpec{
				{persona: PersonaAda, book: "FanDuel", stake: 25, boostPct: 25},
				{persona: PersonaBen, book: "DraftKings", stake: 20},
				{persona: PersonaCleo, book: "BetMGM", stake: 15},
			},
		},
		{
			// Week 6: Total Bailout (callout fired, Won) — 2-week win streak.
			weekNum:  6,
			slipName: "Week 6 Sandbox",
			kickoff:  time.Date(2026, time.October, 18, 17, 0, 0, 0, time.UTC),
			result:   parlay.Won,
			games:    w6Games,
			legs: []historyLegSpec{
				{
					persona: PersonaAda, gameID: "sandbox-w6-g1",
					marketType: "ML", selection: "KC ML", team: new("KC"), side: new("TEAM"),
					odds: -450, result: parlay.Won,
				},
				{
					persona: PersonaAda, gameID: "sandbox-w6-g2",
					marketType: "SPREAD", selection: "LAR -2.5", team: new("LAR"), side: new("TEAM"),
					line: new(-2.5), odds: -175, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w6-g2",
					marketType: "ML", selection: "LAR ML", team: new("LAR"), side: new("TEAM"),
					odds: -450, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w6-g1",
					marketType: "TOTAL", selection: "Over 45.5", side: new("OVER"),
					line: new(45.5), odds: -450, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w6-g3",
					marketType: "ML", selection: "GB ML", team: new("GB"), side: new("TEAM"),
					odds: -450, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w6-g3",
					marketType: "TOTAL", selection: "Under 44.5", side: new("UNDER"),
					line: new(44.5), odds: -175, result: parlay.Won,
				},
			},
			wagers: []historyWagerSpec{
				{persona: PersonaAda, book: "FanDuel", stake: 20},
				{persona: PersonaBen, book: "DraftKings", stake: 30},
				{persona: PersonaCleo, book: "BetMGM", stake: 20},
			},
		},
		{
			// Week 7: Tough Beat (checked, nothing flagged, Lost) — Cleo is the sole loser (Parlay Terrorist).
			weekNum:  7,
			slipName: "Week 7 Sandbox",
			kickoff:  time.Date(2026, time.October, 25, 17, 0, 0, 0, time.UTC),
			result:   parlay.Lost,
			games:    w7Games,
			legs: []historyLegSpec{
				{
					persona: PersonaAda, gameID: "sandbox-w7-g3",
					marketType: "ML", selection: "GB ML", team: new("GB"), side: new("TEAM"),
					odds: 130, result: parlay.Won,
					votes: []historyVoteSpec{
						{voter: PersonaBen, value: -1},
						{voter: PersonaCleo, value: -1},
					},
				},
				{
					persona: PersonaAda, gameID: "sandbox-w7-g1",
					marketType: "SPREAD", selection: "KC -2.5", team: new("KC"), side: new("TEAM"),
					line: new(-2.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w7-g2",
					marketType: "ML", selection: "LAR ML", team: new("LAR"), side: new("TEAM"),
					odds: -110, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w7-g1",
					marketType: "TOTAL", selection: "Under 45.5", side: new("UNDER"),
					line: new(45.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w7-g3",
					marketType: "TOTAL", selection: "Over 44.5", side: new("OVER"),
					line: new(44.5), odds: -108, result: parlay.Won,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w7-g2",
					marketType: "TOTAL", selection: "Over 48.5", side: new("OVER"),
					line: new(48.5), odds: -108, result: parlay.Lost,
					votes: []historyVoteSpec{
						{voter: PersonaAda, value: 1},
						{voter: PersonaBen, value: 1},
					},
				},
			},
			wagers: []historyWagerSpec{
				{persona: PersonaAda, book: "FanDuel", stake: 25, protectionFeePct: 10},
				{persona: PersonaBen, book: "DraftKings", stake: 25},
				{persona: PersonaCleo, book: "BetMGM", stake: 25},
			},
		},
		{
			// Week 8: Book Donation (callout fired, Lost) — 2-week loss streak.
			weekNum:  8,
			slipName: "Week 8 Sandbox",
			kickoff:  time.Date(2026, time.November, 1, 17, 0, 0, 0, time.UTC),
			result:   parlay.Lost,
			games:    w8Games,
			legs: []historyLegSpec{
				{
					persona: PersonaAda, gameID: "sandbox-w8-g1",
					marketType: "ML", selection: "KC ML", team: new("KC"), side: new("TEAM"),
					odds: 130, result: parlay.Won,
					votes: []historyVoteSpec{
						{voter: PersonaBen, value: -1},
						{voter: PersonaCleo, value: -1},
					},
				},
				{
					persona: PersonaAda, gameID: "sandbox-w8-g1",
					marketType: "SPREAD", selection: "NYJ +2.5", team: new("NYJ"), side: new("TEAM"),
					line: new(2.5), odds: -175, result: parlay.Lost,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w8-g2",
					marketType: "ML", selection: "LAR ML", team: new("LAR"), side: new("TEAM"),
					odds: -450, result: parlay.Won,
				},
				{
					persona: PersonaBen, gameID: "sandbox-w8-g3",
					marketType: "SPREAD", selection: "GB -3.5", team: new("GB"), side: new("TEAM"),
					line: new(-3.5), odds: -175, result: parlay.Lost,
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w8-g1",
					marketType: "TOTAL", selection: "Over 45.5", side: new("OVER"),
					line: new(45.5), odds: -175, result: parlay.Lost,
					votes: []historyVoteSpec{
						{voter: PersonaAda, value: 1},
						{voter: PersonaBen, value: 1},
					},
				},
				{
					persona: PersonaCleo, gameID: "sandbox-w8-g3",
					marketType: "TOTAL", selection: "Under 44.5", side: new("UNDER"),
					line: new(44.5), odds: -175, result: parlay.Lost,
					votes: []historyVoteSpec{
						{voter: PersonaAda, value: 1},
						{voter: PersonaBen, value: 1},
					},
				},
			},
			wagers: []historyWagerSpec{
				{persona: PersonaAda, book: "FanDuel", stake: 20},
				{persona: PersonaBen, book: "DraftKings", stake: 20},
				{persona: PersonaCleo, book: "BetMGM", stake: 30},
			},
		},
	}
}
