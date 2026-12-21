package odds_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// propsQuery is the /props query for one test event.
func propsQuery(eventID string) url.Values {
	query := apiKeyQuery()
	query.Set("eventId", eventID)
	query.Set("markets",
		"team_totals,player_pass_yds,player_pass_tds,player_rush_yds,"+
			"player_rush_attempts,player_rush_reception_yds,player_reception_yds,"+
			"player_receptions,player_anytime_td,player_kicking_points,"+
			"player_pass_attempts,player_passing_attempts,"+
			"player_pass_completions,player_passing_completions,"+
			"player_pass_interceptions,player_interceptions_thrown,player_interceptions,"+
			"player_int,player_ints_thrown,player_passing_interceptions,"+
			"player_pass_rush_yds,player_pass_plus_rush_yds,player_passing_rushing_yards,"+
			"player_passing_and_rushing_yards,player_passing_+_rushing_yards,player_pass___rush_yards,"+
			"player_rush_tds,"+
			"player_longest_rush,"+
			"player_reception_tds,player_rec_tds,"+
			"player_receiving_targets,player_rec_targets,player_targets,"+
			"player_longest_reception,player_longest_rec,"+
			"player_touchdowns_scored,"+
			"player_field_goals,player_field_goals_made,player_fg_made,player_field_goal_made,"+
			"player_extra_points_made,player_extra_point_made,player_xp_made,"+
			"player_sacks,"+
			"player_solo_tackles,player_tackles,"+
			"player_tackles_assists,player_tackles_+_assists,player_tackles_plus_ast,"+
			"player_tackles__assists,player_tackles_and_assists")
	query.Set("oddsFormat", "american")
	query.Set("includeLinks", "true")
	query.Set("includeSids", "true")
	query.Set("limit", "10000")
	return query
}

func TestPropsMapsAliasesAndExpandsEachSide(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/props", r.URL.Path)
		assert.Equal(t, propsQuery(eventID), r.URL.Query())
		assert.Equal(t, "parlay-club", r.Header.Get("User-Agent"))
		w.Header().Set("X-Requests-Remaining", "990")
		w.Header().Set("X-Requests-Used", "10")
		w.Header().Set("X-Requests-Last", "3")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"event_id":"evt-1","bookmaker":"fanduel","player":"Josh Allen",
				"market_key":"player_passing_yards","period":"FULL","line":275.5,
				"over_price":-115,"under_price":-105,
				"over_link":"https://fanduel.test/over","under_link":"https://fanduel.test/under",
				"over_sid":"over-1","under_sid":"under-1"
			},
			{
				"event_id":"evt-1","bookmaker":"fanduel","player":"Josh Allen",
				"market_key":"player_anytime_touchdown_scorer","period":"FULL","line":0.5,
				"over_price":150,"over_link":"https://fanduel.test/td","over_sid":"td-1"
			},
			{
				"event_id":"evt-1","bookmaker":"fanduel","player":"Buffalo Bills",
				"market_key":"team_totals","period":"FULL","line":24.5,
				"over_price":-110,"under_price":-110
			},
			{
				"event_id":"evt-1","bookmaker":"prizepicks","player_name":"Stefon Diggs",
				"market_key":"player_receiving_yds","period":"FULL","line":68.5,
				"over_price":-120
			}
		]`))
	}))
	t.Cleanup(server.Close)

	props, credits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	assert.Equal(t, odds.Credits{Remaining: 990, Used: 10, Last: 3}, credits)

	want := []odds.Prop{
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(275.5),
			Price:      -115,
			Link:       "https://fanduel.test/over",
			Sid:        "over-1",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideUnder,
			Line:       new(275.5),
			Price:      -105,
			Link:       "https://fanduel.test/under",
			Sid:        "under-1",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Josh Allen",
			Side:       odds.SideYES,
			Line:       nil,
			Price:      150,
			Link:       "https://fanduel.test/td",
			Sid:        "td-1",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketTeamTotal,
			Team:       "Buffalo Bills",
			Side:       odds.SideOver,
			Line:       new(24.5),
			Price:      -110,
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketTeamTotal,
			Team:       "Buffalo Bills",
			Side:       odds.SideUnder,
			Line:       new(24.5),
			Price:      -110,
		},
		{
			EventID:    eventID,
			Book:       "prizepicks",
			MarketType: odds.MarketRecYds,
			PlayerName: "Stefon Diggs",
			Side:       odds.SideOver,
			Line:       new(68.5),
			Price:      -120,
		},
	}
	assert.Equal(t, want, props)
}

func TestPropsNormalizesRushRecYdsAliases(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Requests-Remaining", "990")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-1","bookmaker":"fanduel","player":"Bijan Robinson",
			 "market_key":"player_rush_reception_yds","period":"FULL","line":99.5,
			 "over_price":-115,"under_price":-105},
			{"event_id":"evt-1","bookmaker":"draftkings","player":"Bijan Robinson",
			 "market_key":"player_rushing_+_receiving_yards","period":"FULL","line":99.5,
			 "over_price":-110,"under_price":-110},
			{"event_id":"evt-1","bookmaker":"prizepicks","player":"Jahmyr Gibbs",
			 "market_key":"player_rushing_receiving_yards","period":"FULL","line":89.5,
			 "over_price":-120},
			{"event_id":"evt-1","bookmaker":"underdog","player":"Saquon Barkley",
			 "market_key":"player_rush_rec_yds","period":"FULL","line":109.5,
			 "under_price":-110}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	require.Len(t, props, 6, "every rush + rec alias expands to its priced sides")
	for _, prop := range props {
		assert.Equal(t, odds.MarketRushRecYds, prop.MarketType, prop.Book)
	}

	fanduelOver := findProp(t, props, "fanduel", odds.MarketRushRecYds, "Bijan Robinson", odds.SideOver)
	assert.Equal(t, -115, fanduelOver.Price)
	draftKingsUnder := findProp(t, props, "draftkings", odds.MarketRushRecYds, "Bijan Robinson", odds.SideUnder)
	assert.Equal(t, new(99.5), draftKingsUnder.Line)

	merged := odds.MergeProps(props, props)
	assert.Equal(t, props, merged, "aliases collapse onto one market without duplicating rows")
}

func TestPropsMapsReceivingYardsAliases(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Requests-Remaining", "990")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-1","bookmaker":"fanduel","player":"Blake Corum",
			 "market_key":"player_rec_yds","period":"FULL","line":16.5,
			 "over_price":-113,"under_price":-113},
			{"event_id":"evt-1","bookmaker":"draftkings","player":"Blake Corum",
			 "market_key":"player_receiving_yards","period":"FULL","line":16.5,
			 "over_price":-110,"under_price":-110}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	require.Len(t, props, 4)
	for _, prop := range props {
		assert.Equal(t, odds.MarketRecYds, prop.MarketType, prop.Book)
	}
	fdOver := findProp(t, props, "fanduel", odds.MarketRecYds, "Blake Corum", odds.SideOver)
	assert.Equal(t, -113, fdOver.Price)
	assert.Equal(t, new(16.5), fdOver.Line)
}

func TestPropsSkipsOtherEventsOtherPeriodsAndUnpricedRows(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Requests-Remaining", "990")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-2","bookmaker":"fanduel","player":"Elsewhere",
			 "market_key":"player_pass_yds","period":"FULL","line":200,"over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"First Half",
			 "market_key":"player_pass_yds","period":"1H","line":150,"over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"Unknown Period",
			 "market_key":"player_pass_yds","period":"UNKNOWN","line":150,"over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"No Line",
			 "market_key":"player_pass_yds","period":"FULL","over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"No Price",
			 "market_key":"player_pass_yds","period":"FULL","line":200},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"No Over TD",
			 "market_key":"player_anytime_td","period":"FULL","under_price":-200},
			{"event_id":"evt-1","bookmaker":"","player":"No Book",
			 "market_key":"player_pass_yds","period":"FULL","line":200,"over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"  ",
			 "market_key":"player_pass_yds","period":"FULL","line":200,"over_price":-110},
			{"event_id":"evt-1","bookmaker":"fanduel","player":"Unknown Market",
			 "market_key":"player_fantasy_points","period":"FULL","line":18.5,"over_price":200}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	assert.Empty(t, props)
}

func TestPropsMapsTheSavedParlayAPIResponse(t *testing.T) {
	t.Parallel()

	const eventID = "dc56d980f527ffeef89940133b211b13"
	server := fixtureServer(t, "props_sample.json", "/props",
		odds.Credits{Remaining: 988, Used: 12, Last: 3}, propsQuery(eventID))

	props, credits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	assert.Equal(t, odds.Credits{Remaining: 988, Used: 12, Last: 3}, credits)
	require.Len(t, props, 16, "one row per priced side on the full-game board")

	want := []odds.Prop{
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideOver,
			Line:       new(268.5),
			Price:      -115,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189645&selectionId=20101",
			Sid:        "20101",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideUnder,
			Line:       new(268.5),
			Price:      -105,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189645&selectionId=20102",
			Sid:        "20102",
		},
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideOver,
			Line:       new(268.5),
			Price:      -110,
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassTds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideOver,
			Line:       new(1.5),
			Price:      120,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189646&selectionId=20201",
			Sid:        "20201",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketRecYds,
			PlayerName: "Ja'Marr Chase",
			Side:       odds.SideUnder,
			Line:       new(78.5),
			Price:      100,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189647&selectionId=20302",
			Sid:        "20302",
		},
		{
			EventID:    eventID,
			Book:       "betmgm",
			MarketType: odds.MarketRushAtt,
			PlayerName: "Joe Mixon",
			Side:       odds.SideOver,
			Line:       new(16.5),
			Price:      -110,
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Ja'Marr Chase",
			Side:       odds.SideYES,
			Line:       nil,
			Price:      145,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189648&selectionId=20401",
			Sid:        "20401",
		},
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketKickerPts,
			PlayerName: "Evan McPherson",
			Side:       odds.SideUnder,
			Line:       new(7.5),
			Price:      -115,
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketTeamTotal,
			Team:       "Cincinnati Bengals",
			Side:       odds.SideOver,
			Line:       new(23.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189649&selectionId=20501",
			Sid:        "20501",
		},
		{
			EventID:    eventID,
			Book:       "prizepicks",
			MarketType: odds.MarketRecYds,
			PlayerName: "Tee Higgins",
			Side:       odds.SideOver,
			Line:       new(55.5),
			Price:      -125,
		},
	}
	for _, expected := range want {
		assert.Contains(t, props, expected)
	}

	for _, prop := range props {
		assert.Equal(t, eventID, prop.EventID, "only the requested event's rows survive")
		if prop.MarketType == odds.MarketTeamTotal {
			assert.Empty(t, prop.PlayerName, "team totals carry Team, not PlayerName")
			assert.NotEmpty(t, prop.Team)
			continue
		}
		assert.Empty(t, prop.Team)
		assert.NotEmpty(t, prop.PlayerName)
	}
}

func TestPropsRequiresAnEventID(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("request sent without an event ID")
		http.Error(w, "unexpected", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	_, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), "  ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "event ID")
}

func TestPropsReportsAnHTTPFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	_, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), "evt-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), strconv.Itoa(http.StatusServiceUnavailable))
}

// eventPropsQuery is the per-event prop query for one test event.
func eventPropsQuery() url.Values {
	query := apiKeyQuery()
	query.Set("regions", "us")
	query.Set("markets",
		"team_totals,player_pass_yds,player_pass_tds,player_rush_yds,"+
			"player_rush_attempts,player_rush_reception_yds,player_reception_yds,"+
			"player_receptions,player_anytime_td,player_kicking_points")
	query.Set("oddsFormat", "american")
	query.Set("includeLinks", "true")
	query.Set("includeSids", "true")
	return query
}

func TestEventPropsMapsTheSavedOddsAPIResponse(t *testing.T) {
	t.Parallel()

	const eventID = "dc56d980f527ffeef89940133b211b13"
	credits := odds.Credits{Remaining: 489, Used: 11, Last: 1}
	server := fixtureServer(t, "odds_prop_links.json", "/events/"+eventID+"/odds",
		credits, eventPropsQuery())

	props, gotCredits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventProps(t.Context(), eventID)
	require.NoError(t, err)
	assert.Equal(t, credits, gotCredits)
	require.Len(t, props, 48, "one row per priced outcome in the saved response")

	want := []odds.Prop{
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideOver,
			Line:       new(278.5),
			Price:      -112,
			Link:       "https://sportsbook.draftkings.com/?outcomes=0QA385017402%232346593166_13L88808Q1466938236Q20",
			Sid:        "0QA385017402#2346593166_13L88808Q1466938236Q20",
			EventSid:   "34118128",
		},
		{
			EventID:    eventID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Joe Burrow",
			Side:       odds.SideUnder,
			Line:       new(276.5),
			Price:      -113,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.622015396&selectionId=20452293",
			Sid:        "20452293",
			EventSid:   "35603243",
		},
		{
			EventID:    eventID,
			Book:       "betonlineag",
			MarketType: odds.MarketPassYds,
			PlayerName: "Michael Penix Jr.",
			Side:       odds.SideOver,
			Line:       new(224.5),
			Price:      -111,
			EventSid:   "491166250",
		},
	}
	for _, expected := range want {
		assert.Contains(t, props, expected)
	}

	for _, prop := range props {
		assert.Equal(t, eventID, prop.EventID, "only the requested event's rows survive")
		assert.Equal(t, odds.MarketPassYds, prop.MarketType)
		assert.Empty(t, prop.Team, "player props carry PlayerName, not Team")
		assert.NotEmpty(t, prop.PlayerName)
		require.NotNil(t, prop.Line)
	}
}

func TestEventPropsNormalizesPropMarketsAndSkipsIncompleteRows(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/events/"+eventID+"/odds", r.URL.Path)
		assert.Equal(t, eventPropsQuery(), r.URL.Query())
		w.Header().Set("X-Requests-Remaining", "489")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"evt-1",
			"bookmakers":[
				{"key":"draftkings","sid":"34118128","markets":[
					{"key":"player_anytime_td","outcomes":[
						{"name":"Yes","description":" Josh Allen ","price":150,
						 "link":"https://draftkings.test/td","sid":"td-1"},
						{"name":"No","description":"Josh Allen","price":-200},
						{"name":"Yes","description":"No Price"},
						{"name":"Yes","description":"   ","price":200},
						{"name":"Yes","description":"No Point Needed","price":-110,"point":0.5}
					]},
					{"key":"team_totals","outcomes":[
						{"name":"Over","description":"Buffalo Bills","price":-110,"point":24.5},
						{"name":"Under","description":"Buffalo Bills","price":-110},
						{"name":"Push","description":"Buffalo Bills","price":-110,"point":24.5}
					]},
					{"key":"player_pass_yds","outcomes":[
						{"name":"Over","description":"Josh Allen","price":-115,"point":275.5,
						 "link":"https://draftkings.test/over","sid":"over-1"},
						{"name":"Under","description":"Josh Allen","point":275.5},
						{"name":"Over","description":"Josh Allen","price":-115},
						{"name":"Under","description":"","price":-105,"point":275.5}
					]},
					{"key":"player_fantasy_points","outcomes":[
						{"name":"Over","description":"Someone","price":200,"point":18.5}
					]}
				]},
				{"key":"","sid":"no-book","markets":[
					{"key":"player_pass_yds","outcomes":[
						{"name":"Over","description":"No Book","price":-110,"point":200}
					]}
				]}
			]
		}`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventProps(t.Context(), eventID)
	require.NoError(t, err)

	want := []odds.Prop{
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Josh Allen",
			Side:       odds.SideYES,
			Price:      150,
			Link:       "https://draftkings.test/td",
			Sid:        "td-1",
			EventSid:   "34118128",
		},
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "No Point Needed",
			Side:       odds.SideYES,
			Price:      -110,
			EventSid:   "34118128",
		},
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketTeamTotal,
			Team:       "Buffalo Bills",
			Side:       odds.SideOver,
			Line:       new(24.5),
			Price:      -110,
			EventSid:   "34118128",
		},
		{
			EventID:    eventID,
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(275.5),
			Price:      -115,
			Link:       "https://draftkings.test/over",
			Sid:        "over-1",
			EventSid:   "34118128",
		},
	}
	assert.Equal(t, want, props,
		"unpriced rows, missing points, empty subjects, unknown markets, and books without a key are skipped")
}

func TestEventPropsRequiresAnEventID(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("request sent without an event ID")
		http.Error(w, "unexpected", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	_, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventProps(t.Context(), "  ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "event ID")
}

func TestEventPropsReportsAnHTTPFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	_, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventProps(t.Context(), "evt-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), strconv.Itoa(http.StatusServiceUnavailable))
}

func TestMergePropsEnrichesTheSavedParlayAPIProps(t *testing.T) {
	t.Parallel()

	const eventID = "dc56d980f527ffeef89940133b211b13"
	propsServer := fixtureServer(t, "props_sample.json", "/props",
		odds.Credits{Remaining: 988, Used: 12, Last: 3}, propsQuery(eventID))
	eventServer := fixtureServer(t, "odds_prop_links.json", "/events/"+eventID+"/odds",
		odds.Credits{Remaining: 489, Used: 11, Last: 1}, eventPropsQuery())

	primary, _, err := odds.NewClient(propsServer.URL, testAPIKey, propsServer.Client()).
		Props(t.Context(), eventID)
	require.NoError(t, err)
	secondary, _, err := odds.NewClient(eventServer.URL, testAPIKey, eventServer.Client()).
		EventProps(t.Context(), eventID)
	require.NoError(t, err)

	merged := odds.MergeProps(primary, secondary)
	require.Greater(t, len(merged), len(primary), "selections only The Odds API priced are appended")

	draftKingsOver := findProp(t, merged, "draftkings", odds.MarketPassYds, "Joe Burrow", odds.SideOver)
	assert.Equal(t, new(278.5), draftKingsOver.Line,
		"a newly linked DraftKings row adopts the line its deep link opens")
	assert.Equal(t, -112, draftKingsOver.Price)
	assert.Equal(t, "https://sportsbook.draftkings.com/?outcomes=0QA385017402%232346593166_13L88808Q1466938236Q20",
		draftKingsOver.Link)
	assert.Equal(t, "0QA385017402#2346593166_13L88808Q1466938236Q20", draftKingsOver.Sid)
	assert.Equal(t, "34118128", draftKingsOver.EventSid)

	draftKingsUnder := findProp(t, merged, "draftkings", odds.MarketPassYds, "Joe Burrow", odds.SideUnder)
	assert.Equal(t, new(278.5), draftKingsUnder.Line)
	assert.Equal(t, "0QA385017402#2346593167_13L88808Q1920164065Q20", draftKingsUnder.Sid)

	fanDuelOver := findProp(t, merged, "fanduel", odds.MarketPassYds, "Joe Burrow", odds.SideOver)
	assert.Equal(t, new(268.5), fanDuelOver.Line, "a linked primary row keeps its own number and price")
	assert.Equal(t, -115, fanDuelOver.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189645&selectionId=20101",
		fanDuelOver.Link)
	assert.Equal(t, "20101", fanDuelOver.Sid)
	assert.Equal(t, "35603243", fanDuelOver.EventSid, "FanDuel's event ID is backfilled")

	draftKingsKicker := findProp(t, merged, "draftkings", odds.MarketKickerPts, "Evan McPherson", odds.SideUnder)
	assert.Empty(t, draftKingsKicker.Link)
	assert.Equal(t, "34118128", draftKingsKicker.EventSid,
		"a book's event ID reaches rows the other provider did not price")

	penix := findProp(t, merged, "draftkings", odds.MarketPassYds, "Michael Penix Jr.", odds.SideOver)
	assert.Equal(t, new(224.5), penix.Line)
	assert.Equal(t, -113, penix.Price)
	assert.NotEmpty(t, penix.Link)
	assert.NotEmpty(t, penix.Sid)
	assert.Equal(t, "34118128", penix.EventSid)

	assertProp := findProp(t, merged, "fanduel", odds.MarketAnytimeTD, "Ja'Marr Chase", odds.SideYES)
	assert.Nil(t, assertProp.Line)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189648&selectionId=20401",
		assertProp.Link)
	assert.Equal(t, "35603243", assertProp.EventSid)

	teeHiggins := findProp(t, merged, "prizepicks", odds.MarketRecYds, "Tee Higgins", odds.SideOver)
	assert.Equal(t, new(55.5), teeHiggins.Line, "primary rows with no secondary selection survive")
}

func TestMergePropsReturnsACopyOfAOneSidedBoard(t *testing.T) {
	t.Parallel()

	primary := []odds.Prop{{
		Book:       "fanduel",
		MarketType: odds.MarketPassYds,
		PlayerName: "Josh Allen",
		Side:       odds.SideOver,
	}}
	secondary := []odds.Prop{{
		Book:       "draftkings",
		MarketType: odds.MarketPassYds,
		PlayerName: "Josh Allen",
		Side:       odds.SideOver,
	}}

	onlyPrimary := odds.MergeProps(primary, nil)
	assert.Equal(t, primary, onlyPrimary)
	onlyPrimary[0].Book = "changed"
	assert.Equal(t, "fanduel", primary[0].Book, "the result does not alias the input")

	onlySecondary := odds.MergeProps(nil, secondary)
	assert.Equal(t, secondary, onlySecondary)
	onlySecondary[0].Book = "changed"
	assert.Equal(t, "draftkings", secondary[0].Book)
}

func TestMergePropsLinkRules(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		primary   odds.Prop
		secondary odds.Prop
		want      odds.Prop
		wantLen   int
	}{
		"same line keeps the primary price": {
			primary: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
			},
			secondary: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -125,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
			want: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
		},
		"different line adopts the secondary line and price": {
			primary: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(268.5), Price: -110,
			},
			secondary: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(278.5), Price: -112,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
			want: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(278.5), Price: -112,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
		},
		"linked primary keeps its link and backfills a matching sid": {
			primary: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
				Link: "https://fanduel.test/primary",
			},
			secondary: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -125,
				Link: "https://fanduel.test/secondary", Sid: "sec-1", EventSid: "35603243",
			},
			want: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
				Link: "https://fanduel.test/primary", Sid: "sec-1", EventSid: "35603243",
			},
		},
		"linked primary does not borrow a sid from another line": {
			primary: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
				Link: "https://fanduel.test/primary",
			},
			secondary: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(276.5), Price: -125,
				Link: "https://fanduel.test/secondary", Sid: "sec-1", EventSid: "35603243",
			},
			want: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
				Link: "https://fanduel.test/primary", EventSid: "35603243",
			},
		},
		"secondary-only selection is appended": {
			primary: odds.Prop{
				Book: "fanduel", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(275.5), Price: -110,
			},
			secondary: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(276.5), Price: -112,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
			want: odds.Prop{
				Book: "draftkings", MarketType: odds.MarketPassYds,
				PlayerName: "Josh Allen", Side: odds.SideOver,
				Line: new(276.5), Price: -112,
				Link: "https://draftkings.test/over", Sid: "over-1", EventSid: "34118128",
			},
			wantLen: 2,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			merged := odds.MergeProps([]odds.Prop{test.primary}, []odds.Prop{test.secondary})
			wantLen := test.wantLen
			if wantLen == 0 {
				wantLen = 1
			}
			require.Len(t, merged, wantLen)
			if wantLen == 1 {
				assert.Equal(t, test.want, merged[0])
				return
			}
			assert.Equal(t, test.primary, merged[0])
			assert.Equal(t, test.want, merged[1])
		})
	}
}

func TestPropsFiltersNonStandardDFSAndSelectsPrimaryLines(t *testing.T) {
	t.Parallel()

	const eventID = "401873059"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Requests-Remaining", "980")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"goblin","line":49.5,"over_price":100,"under_price":-100},
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"goblin","line":59.5,"over_price":100,"under_price":-100},
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"Standard","line":73.5,"over_price":100,"under_price":-100},
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"demon","line":99.5,"over_price":100,"under_price":-100},
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"demon","line":124.5,"over_price":100,"under_price":-100},
			{"event_id":"401873059","bookmaker":"prizepicks","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","odds_type":"demon","line":152.5,"over_price":100,"under_price":-100},

			{"event_id":"401873059","bookmaker":"underdog","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","projection_type":"goblin","line":54.5,"over_price":-110},
			{"event_id":"401873059","bookmaker":"underdog","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","projection_type":"standard","line":73.5,"over_price":-110,"under_price":-110},
			{"event_id":"401873059","bookmaker":"underdog","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","projection_type":"demon","line":109.5,"over_price":-110},

			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":59.5,"over_price":-260,"under_price":195},
			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":64.5,"over_price":-190,"under_price":145},
			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":69.5,"over_price":-140,"under_price":110},
			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":73.5,"over_price":-108,"under_price":-112},
			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":79.5,"over_price":140,"under_price":-175},
			{"event_id":"401873059","bookmaker":"novig","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":89.5,"over_price":240,"under_price":-320},

			{"event_id":"401873059","bookmaker":"bovada","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":55.5,"over_price":-300,"under_price":220},
			{"event_id":"401873059","bookmaker":"bovada","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":65.5,"over_price":-165,"under_price":125},
			{"event_id":"401873059","bookmaker":"bovada","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":75.5,"over_price":-115,"under_price":-115},
			{"event_id":"401873059","bookmaker":"bovada","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":85.5,"over_price":135,"under_price":-175},
			{"event_id":"401873059","bookmaker":"bovada","player":"Ollie Gordon","market_key":"player_rush_yds","period":"FULL","line":95.5,"over_price":250,"under_price":-350}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)
	// prizepicks (2) + underdog (2) + novig (1 primary + 5 alt pairs = 12) + bovada (1 primary + 4 alt pairs = 10) = 26.
	require.Len(t, props, 26, "standard DFS pairs plus primary and alt pairs for traditional books")

	ppOver := findProp(t, props, "prizepicks", odds.MarketRushYds, "Ollie Gordon", odds.SideOver)
	assert.Equal(t, new(73.5), ppOver.Line)
	assert.False(t, ppOver.IsAlt)
	ppUnder := findProp(t, props, "prizepicks", odds.MarketRushYds, "Ollie Gordon", odds.SideUnder)
	assert.Equal(t, new(73.5), ppUnder.Line)
	assert.False(t, ppUnder.IsAlt)

	udOver := findProp(t, props, "underdog", odds.MarketRushYds, "Ollie Gordon", odds.SideOver)
	assert.Equal(t, new(73.5), udOver.Line)
	assert.False(t, udOver.IsAlt)
	udUnder := findProp(t, props, "underdog", odds.MarketRushYds, "Ollie Gordon", odds.SideUnder)
	assert.Equal(t, new(73.5), udUnder.Line)
	assert.False(t, udUnder.IsAlt)

	novigOver := findPrimaryProp(t, props, "novig", odds.MarketRushYds, "Ollie Gordon", odds.SideOver)
	assert.Equal(t, new(73.5), novigOver.Line)
	assert.Equal(t, -108, novigOver.Price)
	assert.False(t, novigOver.IsAlt)
	novigUnder := findPrimaryProp(t, props, "novig", odds.MarketRushYds, "Ollie Gordon", odds.SideUnder)
	assert.Equal(t, new(73.5), novigUnder.Line)
	assert.Equal(t, -112, novigUnder.Price)
	assert.False(t, novigUnder.IsAlt)

	novigAlt := findPropAtLine(t, props, "novig", odds.MarketRushYds, "Ollie Gordon", odds.SideOver, 59.5)
	assert.Equal(t, -260, novigAlt.Price)
	assert.True(t, novigAlt.IsAlt)

	bovadaOver := findPrimaryProp(t, props, "bovada", odds.MarketRushYds, "Ollie Gordon", odds.SideOver)
	assert.Equal(t, new(75.5), bovadaOver.Line)
	assert.Equal(t, -115, bovadaOver.Price)
	assert.False(t, bovadaOver.IsAlt)
	bovadaUnder := findPrimaryProp(t, props, "bovada", odds.MarketRushYds, "Ollie Gordon", odds.SideUnder)
	assert.Equal(t, new(75.5), bovadaUnder.Line)
	assert.Equal(t, -115, bovadaUnder.Price)
	assert.False(t, bovadaUnder.IsAlt)

	bovadaAlt := findPropAtLine(t, props, "bovada", odds.MarketRushYds, "Ollie Gordon", odds.SideUnder, 95.5)
	assert.Equal(t, -350, bovadaAlt.Price)
	assert.True(t, bovadaAlt.IsAlt)
}

func TestPropsPrimaryLineSelectionEdgeCases(t *testing.T) {
	t.Parallel()

	const eventID = "evt-edge"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Requests-Remaining", "980")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-edge","bookmaker":"book-two-vs-one","player":"Player A","market_key":"player_rush_yds","period":"FULL","line":60.5,"over_price":-110},
			{"event_id":"evt-edge","bookmaker":"book-two-vs-one","player":"Player A","market_key":"player_rush_yds","period":"FULL","line":72.5,"over_price":-120,"under_price":-105},

			{"event_id":"evt-edge","bookmaker":"book-tiebreak","player":"Player B","market_key":"player_rush_yds","period":"FULL","line":70.5,"over_price":100,"under_price":100},
			{"event_id":"evt-edge","bookmaker":"book-tiebreak","player":"Player B","market_key":"player_rush_yds","period":"FULL","line":73.5,"over_price":-110,"under_price":-110},

			{"event_id":"evt-edge","bookmaker":"book-onesided","player":"Player C","market_key":"player_rush_yds","period":"FULL","line":50.5,"over_price":200},
			{"event_id":"evt-edge","bookmaker":"book-onesided","player":"Player C","market_key":"player_rush_yds","period":"FULL","line":68.5,"over_price":-115},

			{"event_id":"evt-edge","bookmaker":"book-split","player":"Player D","market_key":"player_rush_yds","period":"FULL","line":65.5,"over_price":-110},
			{"event_id":"evt-edge","bookmaker":"book-split","player":"Player D","market_key":"player_rush_yds","period":"FULL","line":74.5,"over_price":-115},
			{"event_id":"evt-edge","bookmaker":"book-split","player":"Player D","market_key":"player_rush_yds","period":"FULL","line":74.5,"under_price":-105},

			{"event_id":"evt-edge","bookmaker":"book-td","player":"Player E","market_key":"player_anytime_td","period":"FULL","odds_type":"demon","line":0.5,"over_price":500},
			{"event_id":"evt-edge","bookmaker":"book-td","player":"Player E","market_key":"player_anytime_td","period":"FULL","odds_type":"standard","line":0.5,"over_price":140}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)

	pA := findPrimaryProp(t, props, "book-two-vs-one", odds.MarketRushYds, "Player A", odds.SideOver)
	assert.Equal(t, new(72.5), pA.Line, "two-sided quote beats one-sided quote")
	assert.False(t, pA.IsAlt)
	pAAlt := findPropAtLine(t, props, "book-two-vs-one", odds.MarketRushYds, "Player A", odds.SideOver, 60.5)
	assert.True(t, pAAlt.IsAlt)

	pB := findPrimaryProp(t, props, "book-tiebreak", odds.MarketRushYds, "Player B", odds.SideOver)
	assert.Equal(t, new(73.5), pB.Line, "tie in implied-prob diff breaks toward -110")
	assert.False(t, pB.IsAlt)

	pC := findPrimaryProp(t, props, "book-onesided", odds.MarketRushYds, "Player C", odds.SideOver)
	assert.Equal(t, new(68.5), pC.Line, "one-sided quotes pick price closest to -110")
	assert.False(t, pC.IsAlt)

	pDOver := findPrimaryProp(t, props, "book-split", odds.MarketRushYds, "Player D", odds.SideOver)
	assert.Equal(t, new(74.5), pDOver.Line, "split over/under at same line combine into two-sided quote")
	assert.False(t, pDOver.IsAlt)
	pDUnder := findPrimaryProp(t, props, "book-split", odds.MarketRushYds, "Player D", odds.SideUnder)
	assert.Equal(t, new(74.5), pDUnder.Line)
	assert.False(t, pDUnder.IsAlt)

	pE := findProp(t, props, "book-td", odds.MarketAnytimeTD, "Player E", odds.SideYES)
	assert.Equal(t, 140, pE.Price, "non-standard anytime TD is dropped")
	assert.False(t, pE.IsAlt)
}

func TestMergePropsDeduplicatesPrimaryWhenSecondaryEmpty(t *testing.T) {
	t.Parallel()

	primary := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketRushYds,
			Team:       "MIA",
			PlayerName: "Ollie Gordon",
			Side:       odds.SideOver,
			Line:       new(73.5),
			Price:      -135,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketRushYds,
			Team:       "MIA",
			PlayerName: "Ollie Gordon",
			Side:       odds.SideOver,
			Line:       new(74.5),
			Price:      -112,
		},
	}

	merged := odds.MergeProps(primary, nil)
	require.Len(t, merged, 1)
	assert.Equal(t, new(74.5), merged[0].Line, "keeps primary collision closest to -110")
	assert.Equal(t, -112, merged[0].Price)
}

func TestMergePropsMatchesNormalizedPlayerNames(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		primaryName   string
		secondaryName string
		market        string
		side          string
	}{
		"generational suffix": {
			primaryName:   "Kenneth Walker III",
			secondaryName: "Kenneth Walker",
			market:        odds.MarketRushYds,
			side:          odds.SideOver,
		},
		"initials with periods": {
			primaryName:   "D.J. Moore",
			secondaryName: "DJ Moore",
			market:        odds.MarketRecYds,
			side:          odds.SideOver,
		},
		"apostrophe and case": {
			primaryName:   "Ja'Marr Chase",
			secondaryName: "jamarr chase",
			market:        odds.MarketAnytimeTD,
			side:          odds.SideYES,
		},
		"jr suffix with period": {
			primaryName:   "Michael Penix Jr.",
			secondaryName: "Michael Penix",
			market:        odds.MarketPassYds,
			side:          odds.SideUnder,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var line *float64
			var secLine *float64
			wantPrice := -110
			if test.side != odds.SideYES {
				line = new(65.5)
				secLine = new(68.5)
				wantPrice = -115
			}

			primary := []odds.Prop{{
				EventID:    "evt-1",
				Book:       "draftkings",
				MarketType: test.market,
				PlayerName: test.primaryName,
				Side:       test.side,
				Line:       line,
				Price:      -110,
			}}
			secondary := []odds.Prop{{
				EventID:    "evt-1",
				Book:       "draftkings",
				MarketType: test.market,
				PlayerName: test.secondaryName,
				Side:       test.side,
				Line:       secLine,
				Price:      -115,
				Link:       "https://draftkings.test/prop",
				Sid:        "sid-1",
				EventSid:   "evt-sid-1",
			}}

			merged := odds.MergeProps(primary, secondary)
			require.Len(t, merged, 1, "variant player names should merge instead of duplicating")
			assert.Equal(t, test.primaryName, merged[0].PlayerName)
			assert.Equal(t, "https://draftkings.test/prop", merged[0].Link)
			assert.Equal(t, "sid-1", merged[0].Sid)
			assert.Equal(t, "evt-sid-1", merged[0].EventSid)
			assert.Equal(t, secLine, merged[0].Line)
			assert.Equal(t, wantPrice, merged[0].Price)
		})
	}
}

func TestFanDuelMarketPrefixAndPreference(t *testing.T) {
	t.Parallel()

	prefixTests := map[string]struct {
		link       string
		wantPrefix string
		wantOK     bool
	}{
		"US 42 prefix": {
			link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958622&selectionId=101",
			wantPrefix: "42",
			wantOK:     true,
		},
		"non-42 734 prefix": {
			link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.199156488&selectionId=102",
			wantPrefix: "734",
			wantOK:     true,
		},
		"non-42 717 prefix": {
			link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=717.199156499&selectionId=103",
			wantPrefix: "717",
			wantOK:     true,
		},
		"missing dot": {
			link:   "https://sportsbook.fanduel.com/addToBetslip?marketId=42&selectionId=104",
			wantOK: false,
		},
		"non-numeric prefix": {
			link:   "https://sportsbook.fanduel.com/addToBetslip?marketId=us.12345&selectionId=105",
			wantOK: false,
		},
		"empty marketId suffix": {
			link:   "https://sportsbook.fanduel.com/addToBetslip?marketId=42.&selectionId=106",
			wantOK: false,
		},
		"no marketId param": {
			link:   "https://sportsbook.fanduel.com/buf",
			wantOK: false,
		},
	}

	for name, tc := range prefixTests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := odds.FanDuelMarketPrefix(tc.link)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantPrefix, got)
		})
	}

	fd42 := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958622&selectionId=101"
	fd734 := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.199156488&selectionId=102"
	fd717 := "https://sportsbook.fanduel.com/addToBetslip?marketId=717.199156499&selectionId=103"

	assert.True(t, odds.PreferFanDuelLink("fanduel", fd734, fd42))
	assert.True(t, odds.PreferFanDuelLink("fanduel", fd717, fd42))
	assert.False(t, odds.PreferFanDuelLink("fanduel", fd42, fd734))
	assert.False(t, odds.PreferFanDuelLink("fanduel", fd42, fd42))
	assert.False(t, odds.PreferFanDuelLink("fanduel", fd734, fd717))
	assert.False(t, odds.PreferFanDuelLink("draftkings", fd734, fd42))
}

func TestMergePropsPrefersFanDuel42OverNon42Week12(t *testing.T) {
	t.Parallel()

	// Week 12 mixed-prefix FanDuel payload: Parlay API returns 734.* / 717.*
	// marketIds while The Odds API carries 42.* marketIds.
	primary := []odds.Prop{
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketRushYds,
			PlayerName: "Jahmyr Gibbs",
			Side:       odds.SideOver,
			Line:       new(74.5),
			Price:      -114,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.199156488&selectionId=73401",
			Sid:        "73401",
		},
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketRecYds,
			PlayerName: "Amon-Ra St. Brown",
			Side:       odds.SideOver,
			Line:       new(81.5),
			Price:      -115,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=717.199156499&selectionId=71701",
			Sid:        "71701",
		},
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "David Montgomery",
			Side:       odds.SideYES,
			Price:      -125,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958600&selectionId=42000",
			Sid:        "42000",
		},
	}

	secondary := []odds.Prop{
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketRushYds,
			PlayerName: "Jahmyr Gibbs",
			Side:       odds.SideOver,
			Line:       new(74.5),
			Price:      -112,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958622&selectionId=42001",
			Sid:        "42001",
			EventSid:   "35609999",
		},
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketRecYds,
			PlayerName: "Amon-Ra St. Brown",
			Side:       odds.SideOver,
			Line:       new(82.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958633&selectionId=42002",
			Sid:        "42002",
			EventSid:   "35609999",
		},
		{
			EventID:    "evt-wk12",
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "David Montgomery",
			Side:       odds.SideYES,
			Price:      -130,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.199156511&selectionId=73409",
			Sid:        "73409",
			EventSid:   "35609999",
		},
	}

	merged := odds.MergeProps(primary, secondary)
	require.Len(t, merged, 3)

	gibbs := findProp(t, merged, "fanduel", odds.MarketRushYds, "Jahmyr Gibbs", odds.SideOver)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958622&selectionId=42001", gibbs.Link)
	assert.Equal(t, "42001", gibbs.Sid)
	assert.Equal(t, "35609999", gibbs.EventSid)
	assert.Equal(t, new(74.5), gibbs.Line)
	assert.Equal(t, -114, gibbs.Price)

	stBrown := findProp(t, merged, "fanduel", odds.MarketRecYds, "Amon-Ra St. Brown", odds.SideOver)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958633&selectionId=42002", stBrown.Link)
	assert.Equal(t, "42002", stBrown.Sid)
	assert.Equal(t, "35609999", stBrown.EventSid)
	assert.Equal(t, new(82.5), stBrown.Line, "adopts secondary line when replacing non-42 link on moved line")
	assert.Equal(t, -110, stBrown.Price)

	montgomery := findProp(t, merged, "fanduel", odds.MarketAnytimeTD, "David Montgomery", odds.SideYES)
	assert.Equal(
		t,
		"https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958600&selectionId=42000",
		montgomery.Link,
		"existing 42.* link is never replaced by a non-42 link",
	)
	assert.Equal(t, "42000", montgomery.Sid)
	assert.Equal(t, "35609999", montgomery.EventSid)
	assert.Equal(t, -125, montgomery.Price)

	// Duplicate primary rows for the same selection prefer 42.* over 734.*.
	deduped := odds.MergeProps([]odds.Prop{primary[0], secondary[0]}, nil)
	require.Len(t, deduped, 1)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.627958622&selectionId=42001",
		deduped[0].Link)
}

// findProp returns the one merged row matching a selection, failing the test
// when it is missing or duplicated.
func findProp(
	t *testing.T,
	props []odds.Prop,
	book, marketType, subject, side string,
) odds.Prop {
	t.Helper()

	var found []odds.Prop
	for _, prop := range props {
		if prop.Book != book || prop.MarketType != marketType || prop.Side != side {
			continue
		}
		if prop.PlayerName != subject && prop.Team != subject {
			continue
		}
		found = append(found, prop)
	}
	require.Len(t, found, 1, "%s %s %s %s", book, marketType, subject, side)
	return found[0]
}

func findPrimaryProp(
	t *testing.T,
	props []odds.Prop,
	book, marketType, subject, side string,
) odds.Prop {
	t.Helper()

	var found []odds.Prop
	for _, prop := range props {
		if prop.IsAlt || prop.Book != book || prop.MarketType != marketType || prop.Side != side {
			continue
		}
		if prop.PlayerName != subject && prop.Team != subject {
			continue
		}
		found = append(found, prop)
	}
	require.Len(t, found, 1, "primary %s %s %s %s", book, marketType, subject, side)
	return found[0]
}

func findPropAtLine(
	t *testing.T,
	props []odds.Prop,
	book, marketType, subject, side string,
	line float64,
) odds.Prop {
	t.Helper()

	var found []odds.Prop
	for _, prop := range props {
		if prop.Book != book || prop.MarketType != marketType || prop.Side != side {
			continue
		}
		if prop.PlayerName != subject && prop.Team != subject {
			continue
		}
		if prop.Line == nil || *prop.Line != line {
			continue
		}
		found = append(found, prop)
	}
	require.Len(t, found, 1, "%s %s %s %s @ %.1f", book, marketType, subject, side, line)
	return found[0]
}

func TestHasPreferredFanDuelPrefix(t *testing.T) {
	t.Parallel()

	assert.True(t, odds.HasPreferredFanDuelPrefix(
		"https://sportsbook.fanduel.com/addToBetslip?marketId=42.578189645&selectionId=50199",
	))
	assert.False(t, odds.HasPreferredFanDuelPrefix(
		"https://sportsbook.fanduel.com/addToBetslip?marketId=734.199156488&selectionId=7017917",
	))
	assert.False(t, odds.HasPreferredFanDuelPrefix(
		"https://sportsbook.fanduel.com/addToBetslip?marketId=717.881234567&selectionId=991122",
	))
	assert.False(t, odds.HasPreferredFanDuelPrefix(
		"https://sportsbook.fanduel.com/addToBetslip?marketId=578189648&selectionId=7017917",
	))
	assert.False(t, odds.HasPreferredFanDuelPrefix("https://%zz"))
}

func TestAPIMarketKey(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		odds.MarketML:             "h2h",
		odds.MarketSpread:         "spreads",
		odds.MarketTotal:          "totals",
		odds.MarketTeamTotal:      "team_totals",
		odds.MarketPassYds:        "player_pass_yds",
		odds.MarketPassTds:        "player_pass_tds",
		odds.MarketPassComp:       "player_pass_completions",
		odds.MarketPassAtt:        "player_pass_attempts",
		odds.MarketPassInt:        "player_pass_interceptions",
		odds.MarketPassRushYds:    "player_pass_rush_yds",
		odds.MarketRushYds:        "player_rush_yds",
		odds.MarketRushAtt:        "player_rush_attempts",
		odds.MarketLongestRush:    "player_rush_longest",
		odds.MarketRushTds:        "player_rush_tds",
		odds.MarketRushRecYds:     "player_rush_reception_yds",
		odds.MarketRecYds:         "player_reception_yds",
		odds.MarketReceptions:     "player_receptions",
		odds.MarketLongestRec:     "player_reception_longest",
		odds.MarketRecTds:         "player_reception_tds",
		odds.MarketAnytimeTD:      "player_anytime_td",
		odds.MarketKickerPts:      "player_kicking_points",
		odds.MarketFGMade:         "player_field_goals",
		odds.MarketXPMade:         "player_pats",
		odds.MarketSacks:          "player_sacks",
		odds.MarketSoloTackles:    "player_solo_tackles",
		odds.MarketTacklesAssists: "player_tackles_assists",
	}
	for marketType, want := range cases {
		got, ok := odds.APIMarketKey(marketType)
		assert.True(t, ok, "expected mapping for %s", marketType)
		assert.Equal(t, want, got)
	}

	for _, unknown := range []string{"", "  ", "UNKNOWN", "player_pass_yds"} {
		got, ok := odds.APIMarketKey(unknown)
		assert.False(t, ok, "unexpected mapping for %q", unknown)
		assert.Empty(t, got)
	}
}

func TestEventPropsForMarketsSendsScopedMarketsAndBookmakers(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	wantQuery := apiKeyQuery()
	wantQuery.Set("bookmakers", "draftkings,fanduel")
	wantQuery.Set("markets", "player_pass_yds")
	wantQuery.Set("oddsFormat", "american")
	wantQuery.Set("includeLinks", "true")
	wantQuery.Set("includeSids", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/events/"+eventID+"/odds", r.URL.Path)
		assert.Equal(t, wantQuery, r.URL.Query())
		assert.False(t, r.URL.Query().Has("regions"))
		w.Header().Set("X-Requests-Remaining", "495")
		w.Header().Set("X-Requests-Used", "5")
		w.Header().Set("X-Requests-Last", "1")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"evt-1",
			"bookmakers":[{
				"key":"draftkings",
				"sid":"34118128",
				"markets":[{
					"key":"player_pass_yds",
					"outcomes":[{
						"name":"Over","description":"Josh Allen","price":-115,"point":275.5,
						"link":"https://draftkings.test/over","sid":"over-1"
					}]
				}]
			}]
		}`))
	}))
	t.Cleanup(server.Close)

	props, credits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventPropsForMarkets(
			t.Context(),
			eventID,
			[]string{"player_pass_yds", "player_pass_yds"},
			[]string{"draftkings", "fanduel"},
		)
	require.NoError(t, err)
	assert.Equal(t, odds.Credits{Remaining: 495, Used: 5, Last: 1}, credits)
	assert.Equal(t, []odds.Prop{{
		EventID:    eventID,
		Book:       "draftkings",
		MarketType: odds.MarketPassYds,
		PlayerName: "Josh Allen",
		Side:       odds.SideOver,
		Line:       new(275.5),
		Price:      -115,
		Link:       "https://draftkings.test/over",
		Sid:        "over-1",
		EventSid:   "34118128",
	}}, props)
}

func TestEventPropsForMarketsFallsBackToRegionsWhenBookmakersEmpty(t *testing.T) {
	t.Parallel()

	const eventID = "evt-1"
	wantQuery := apiKeyQuery()
	wantQuery.Set("regions", "us")
	wantQuery.Set("markets", "player_anytime_td")
	wantQuery.Set("oddsFormat", "american")
	wantQuery.Set("includeLinks", "true")
	wantQuery.Set("includeSids", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/events/"+eventID+"/odds", r.URL.Path)
		assert.Equal(t, wantQuery, r.URL.Query())
		assert.False(t, r.URL.Query().Has("bookmakers"))
		w.Header().Set("X-Requests-Remaining", "494")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"evt-1","bookmakers":[]}`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventPropsForMarkets(t.Context(), eventID, []string{"player_anytime_td"}, nil)
	require.NoError(t, err)
	assert.Empty(t, props)
}

func TestEventPropsForMarketsValidatesEventIDAndMarkets(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("request sent with invalid arguments")
		http.Error(w, "unexpected", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	client := odds.NewClient(server.URL, testAPIKey, server.Client())

	_, _, err := client.EventPropsForMarkets(t.Context(), "  ", []string{"player_pass_yds"}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "event ID")

	for _, markets := range [][]string{nil, {}, {"  ", ""}} {
		_, _, err := client.EventPropsForMarkets(t.Context(), "evt-1", markets, []string{"draftkings"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "markets")
	}
}

func TestPropsFollowsPaginationHeaders(t *testing.T) {
	t.Parallel()

	var offsets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Requests-Used", "6")
		w.Header().Set("X-Requests-Last", "3")

		if offset == "" {
			w.Header().Set("X-Requests-Remaining", "900")
			w.Header().Set("X-Result-Has-More", "true")
			w.Header().Set("X-Next-Offset", "1")
			_, _ = w.Write([]byte(`[
				{"event_id":"evt-1","bookmaker":"draftkings","player":"Joe Burrow",
				 "market_key":"player_passing_yards","period":"FULL","line":265.5,
				 "over_price":-110,"over_link":"https://dk.test/over","over_sid":"dk-over"}
			]`))
			return
		}

		assert.Equal(t, "1", offset)
		w.Header().Set("X-Requests-Remaining", "897")
		w.Header().Set("X-Result-Has-More", "false")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-1","bookmaker":"draftkings","player":"Joe Burrow",
			 "market_key":"player_pass_yds","period":"FULL","line":265.5,
			 "under_price":-110,"under_link":"https://dk.test/under","under_sid":"dk-under"}
		]`))
	}))
	t.Cleanup(server.Close)

	props, credits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), "evt-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"", "1"}, offsets)
	assert.Equal(t, 897, credits.Remaining)
	require.Len(t, props, 2)

	over := findProp(t, props, "draftkings", odds.MarketPassYds, "Joe Burrow", odds.SideOver)
	assert.Equal(t, "dk-over", over.Sid)
	under := findProp(t, props, "draftkings", odds.MarketPassYds, "Joe Burrow", odds.SideUnder)
	assert.Equal(t, "dk-under", under.Sid)
}

func TestPropsStopsPaginationWhenOffsetDoesNotAdvance(t *testing.T) {
	t.Parallel()

	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Requests-Remaining", "900")
		w.Header().Set("X-Result-Has-More", "true")
		w.Header().Set("X-Next-Offset", "0")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), "evt-1")
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	assert.Empty(t, props)
}

func TestPropsKeepsTraditionalAltsAndMultiTDsAndDropsUnsupported(t *testing.T) {
	t.Parallel()

	const eventID = "evt-alt-td"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/props", r.URL.Path)
		assert.Equal(t, propsQuery(eventID), r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Requests-Remaining", "950")
		_, _ = w.Write([]byte(`[
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","odds_type":"alt","line":224.5,
			 "over_price":-350,"over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.100&selectionId=1","over_sid":"1"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","odds_type":"standard","line":275.5,
			 "over_price":-112,"under_price":-112,
			 "over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.101&selectionId=2","over_sid":"2",
			 "under_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.101&selectionId=3","under_sid":"3"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","odds_type":"milestone","line":299.5,
			 "over_price":165,"over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.102&selectionId=4","over_sid":"4"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","odds_type":"goblin","line":199.5,
			 "over_price":-500},
			{"event_id":"evt-alt-td","bookmaker":"prizepicks","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","odds_type":"alt","line":249.5,
			 "over_price":100,"under_price":-100},
			{"event_id":"evt-alt-td","bookmaker":"pick6","player":"Josh Allen",
			 "market_key":"player_pass_yds","period":"FULL","projection_type":"discount","line":210.5,
			 "over_price":-110},

			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_anytime_td","period":"FULL","line":0.5,
			 "over_price":-180},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_touchdowns_scored","period":"FULL","line":0.5,
			 "over_price":-175,"over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=10","over_sid":"10"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_touchdowns_scored","period":"FULL","line":1.5,
			 "over_price":280,"under_price":-380,"over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.201&selectionId=11","over_sid":"11"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_touchdowns_scored","period":"FULL","line":2.5,
			 "over_price":1100,"over_link":"https://sportsbook.fanduel.com/addToBetslip?marketId=42.202&selectionId=12","over_sid":"12"},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_touchdowns_scored","period":"FULL","line":3.5,
			 "over_price":3500},
			{"event_id":"evt-alt-td","bookmaker":"draftkings","player":"Derrick Henry",
			 "market_key":"player_2plus_tds","period":"FULL",
			 "over_price":270},
			{"event_id":"evt-alt-td","bookmaker":"draftkings","player":"Derrick Henry",
			 "market_key":"player_three_touchdowns","period":"FULL",
			 "over_price":1050},

			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_first_td","period":"FULL","over_price":450},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Derrick Henry",
			 "market_key":"player_anytime_td","period":"1H","line":0.5,"over_price":110},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Josh Allen",
			 "market_key":"player_pass_attempts","period":"FULL","line":32.5,"over_price":-110},

			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Buffalo Bills",
			 "market_key":"team_totals","period":"FULL","line":24.5,"over_price":-115,"under_price":-105},
			{"event_id":"evt-alt-td","bookmaker":"fanduel","player":"Buffalo Bills",
			 "market_key":"team_totals","period":"FULL","odds_type":"alt","line":27.5,"over_price":135}
		]`))
	}))
	t.Cleanup(server.Close)

	props, _, err := odds.NewClient(server.URL, testAPIKey, server.Client()).Props(t.Context(), eventID)
	require.NoError(t, err)

	// Passing yards: 1 primary (275.5 OVER+UNDER) + 2 alts (224.5 OVER, 299.5 OVER).
	// Goblin, prizepicks alt, pick6 discount are dropped.
	primaryPassOver := findPrimaryProp(t, props, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver)
	assert.Equal(t, new(275.5), primaryPassOver.Line)
	assert.False(t, primaryPassOver.IsAlt)

	altPassLow := findPropAtLine(t, props, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver, 224.5)
	assert.True(t, altPassLow.IsAlt)
	assert.Equal(t, -350, altPassLow.Price)

	altPassHigh := findPropAtLine(t, props, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver, 299.5)
	assert.True(t, altPassHigh.IsAlt)
	assert.Equal(t, 165, altPassHigh.Price)

	// Multi-TDs: FanDuel has 1+ (deduped to linked row), 2+, 3+ (3.5 dropped).
	// DraftKings has fixed-alias 2+ and 3+.
	var fdTDs []odds.Prop
	for _, p := range props {
		if p.Book == "fanduel" && p.MarketType == odds.MarketAnytimeTD && p.PlayerName == "Derrick Henry" {
			fdTDs = append(fdTDs, p)
		}
	}
	require.Len(t, fdTDs, 3, "1+ (deduped), 2+, 3+ TDs; 3.5/first_td/1H dropped")
	assert.Equal(t, odds.Prop{
		EventID:    eventID,
		Book:       "fanduel",
		MarketType: odds.MarketAnytimeTD,
		PlayerName: "Derrick Henry",
		Side:       odds.SideYES,
		Line:       nil,
		Price:      -175,
		Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=10",
		Sid:        "10",
		IsAlt:      false,
	}, fdTDs[0], "linked 1+ TD beats unlinked duplicate")
	assert.Equal(t, new(1.5), fdTDs[1].Line)
	assert.True(t, fdTDs[1].IsAlt)
	assert.Equal(t, 280, fdTDs[1].Price)
	assert.Equal(t, new(2.5), fdTDs[2].Line)
	assert.True(t, fdTDs[2].IsAlt)
	assert.Equal(t, 1100, fdTDs[2].Price)

	dk2TD := findPropAtLine(t, props, "draftkings", odds.MarketAnytimeTD, "Derrick Henry", odds.SideYES, 1.5)
	assert.True(t, dk2TD.IsAlt)
	assert.Equal(t, 270, dk2TD.Price)
	dk3TD := findPropAtLine(t, props, "draftkings", odds.MarketAnytimeTD, "Derrick Henry", odds.SideYES, 2.5)
	assert.True(t, dk3TD.IsAlt)
	assert.Equal(t, 1050, dk3TD.Price)

	// TEAM_TOTAL alts are dropped: only primary 24.5 OVER+UNDER survives.
	var teamTotals []odds.Prop
	for _, p := range props {
		if p.MarketType == odds.MarketTeamTotal {
			teamTotals = append(teamTotals, p)
			assert.False(t, p.IsAlt)
			assert.Equal(t, new(24.5), p.Line)
		}
	}
	assert.Len(t, teamTotals, 2)

	// Ensure no DFS books or unsupported markets leaked through.
	for _, p := range props {
		assert.NotEqual(t, "prizepicks", p.Book)
		assert.NotEqual(t, "pick6", p.Book)
	}
}

func TestMergePropsPreservesAltsAndMultiTDsDuringPrimaryEnrichment(t *testing.T) {
	t.Parallel()

	primary := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(244.5),
			Price:      -115,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=1",
			Sid:        "1",
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(199.5),
			Price:      -280,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2",
			Sid:        "2",
			IsAlt:      true,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(224.5),
			Price:      -165,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.102&selectionId=3",
			Sid:        "3",
			IsAlt:      true,
		},
		// Duplicate alt rung at 199.5 without link must lose to the linked 199.5 row.
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(199.5),
			Price:      -275,
			IsAlt:      true,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Derrick Henry",
			Side:       odds.SideYES,
			Price:      -160,
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Derrick Henry",
			Side:       odds.SideYES,
			Line:       new(1.5),
			Price:      280,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.201&selectionId=21",
			Sid:        "21",
			IsAlt:      true,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Derrick Henry",
			Side:       odds.SideYES,
			Line:       new(2.5),
			Price:      1100,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.202&selectionId=22",
			Sid:        "22",
			IsAlt:      true,
		},
	}

	secondary := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(245.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50",
			Sid:        "50",
			EventSid:   "35601111",
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketAnytimeTD,
			PlayerName: "Derrick Henry",
			Side:       odds.SideYES,
			Price:      -155,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.501&selectionId=51",
			Sid:        "51",
			EventSid:   "35601111",
			IsAlt:      false,
		},
	}

	merged := odds.MergeProps(primary, secondary)
	require.Len(t, merged, 6, "1 primary + 2 alt PASS_YDS + 1 primary + 2 multi-TD ANYTIME_TD")

	primPass := findPrimaryProp(t, merged, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver)
	assert.Equal(t, new(245.5), primPass.Line)
	assert.Equal(t, -110, primPass.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50", primPass.Link)
	assert.Equal(t, "35601111", primPass.EventSid)

	alt199 := findPropAtLine(t, merged, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver, 199.5)
	assert.True(t, alt199.IsAlt)
	assert.Equal(t, -280, alt199.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2", alt199.Link)

	alt224 := findPropAtLine(t, merged, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver, 224.5)
	assert.True(t, alt224.IsAlt)
	assert.Equal(t, -165, alt224.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=734.102&selectionId=3", alt224.Link)

	primTD := findPrimaryProp(t, merged, "fanduel", odds.MarketAnytimeTD, "Derrick Henry", odds.SideYES)
	assert.Nil(t, primTD.Line)
	assert.Equal(t, -160, primTD.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.501&selectionId=51", primTD.Link)

	td2 := findPropAtLine(t, merged, "fanduel", odds.MarketAnytimeTD, "Derrick Henry", odds.SideYES, 1.5)
	assert.True(t, td2.IsAlt)
	assert.Equal(t, 280, td2.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=734.201&selectionId=21", td2.Link)

	td3 := findPropAtLine(t, merged, "fanduel", odds.MarketAnytimeTD, "Derrick Henry", odds.SideYES, 2.5)
	assert.True(t, td3.IsAlt)
	assert.Equal(t, 1100, td3.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=734.202&selectionId=22", td3.Link)
}

func TestMergePropsDropsAltWhenPrimaryMovesOntoSameLine(t *testing.T) {
	t.Parallel()

	primary := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(244.5),
			Price:      -115,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=1",
			Sid:        "1",
			IsAlt:      false,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(249.5),
			Price:      125,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.103&selectionId=4",
			Sid:        "4",
			IsAlt:      true,
		},
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(199.5),
			Price:      -280,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=734.101&selectionId=2",
			Sid:        "2",
			IsAlt:      true,
		},
	}

	secondary := []odds.Prop{
		{
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(249.5),
			Price:      -110,
			Link:       "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50",
			Sid:        "50",
			IsAlt:      false,
		},
	}

	merged := odds.MergeProps(primary, secondary)
	require.Len(t, merged, 2, "colliding alt at 249.5 must be dropped while 199.5 alt stays")

	prim := findPrimaryProp(t, merged, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver)
	assert.Equal(t, new(249.5), prim.Line)
	assert.Equal(t, -110, prim.Price)
	assert.Equal(t, "https://sportsbook.fanduel.com/addToBetslip?marketId=42.500&selectionId=50", prim.Link)

	alt199 := findPropAtLine(t, merged, "fanduel", odds.MarketPassYds, "Josh Allen", odds.SideOver, 199.5)
	assert.True(t, alt199.IsAlt)
}

func TestPropsMapsExpandedMarketsAndAliases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key  string
		want string
	}{
		// PASS_COMP
		{"player_pass_completions", odds.MarketPassComp},
		{"player_passing_completions", odds.MarketPassComp},
		{"exchange_passing_completions", odds.MarketPassComp},
		{"player_pass_completions_alternate", odds.MarketPassComp},
		{"player_passing_completions_milestones", odds.MarketPassComp},
		// PASS_ATT
		{"player_pass_attempts", odds.MarketPassAtt},
		{"player_passing_attempts", odds.MarketPassAtt},
		{"exchange_passing_attempts", odds.MarketPassAtt},
		{"player_passing_attempts_milestones", odds.MarketPassAtt},
		// PASS_INT
		{"player_pass_interceptions", odds.MarketPassInt},
		{"player_interceptions_thrown", odds.MarketPassInt},
		{"player_interceptions", odds.MarketPassInt},
		{"player_int", odds.MarketPassInt},
		{"player_ints_thrown", odds.MarketPassInt},
		{"player_passing_interceptions", odds.MarketPassInt},
		{"exchange_interceptions_thrown", odds.MarketPassInt},
		{"player_interceptions_thrown_milestones", odds.MarketPassInt},
		// PASS_RUSH_YDS
		{"player_pass_rush_yds", odds.MarketPassRushYds},
		{"player_pass_plus_rush_yds", odds.MarketPassRushYds},
		{"player_passing_rushing_yards", odds.MarketPassRushYds},
		{"player_passing_and_rushing_yards", odds.MarketPassRushYds},
		{"player_passing_+_rushing_yards", odds.MarketPassRushYds},
		{"player_pass___rush_yards", odds.MarketPassRushYds},
		{"exchange_passing_and_rushing_yards", odds.MarketPassRushYds},
		{"player_passing_+_rushing_yards_milestones", odds.MarketPassRushYds},
		// LONGEST_RUSH
		{"player_longest_rush", odds.MarketLongestRush},
		{"exchange_longest_rush", odds.MarketLongestRush},
		{"player_longest_rush_milestones", odds.MarketLongestRush},
		// RUSH_TDS
		{"player_rush_tds", odds.MarketRushTds},
		// RUSH_REC_YDS (newly observed live aliases)
		{"player_rush__rec_yards", odds.MarketRushRecYds},
		{"player_rush_plus_rec_yds", odds.MarketRushRecYds},
		{"player_rushing_and_receiving_yards", odds.MarketRushRecYds},
		{"player_rush___rec_yards", odds.MarketRushRecYds},
		{"exchange_rushing_and_receiving_yards", odds.MarketRushRecYds},
		{"player_rushing_and_receiving_yards_milestones", odds.MarketRushRecYds},
		{"player_rush_rec_yds_alternate", odds.MarketRushRecYds},
		// TARGETS
		{"player_receiving_targets", odds.MarketTargets},
		{"player_rec_targets", odds.MarketTargets},
		{"player_targets", odds.MarketTargets},
		// LONGEST_REC
		{"player_longest_reception", odds.MarketLongestRec},
		{"player_longest_rec", odds.MarketLongestRec},
		{"exchange_longest_reception", odds.MarketLongestRec},
		{"player_longest_reception_milestones", odds.MarketLongestRec},
		// REC_TDS
		{"player_reception_tds", odds.MarketRecTds},
		{"player_rec_tds", odds.MarketRecTds},
		// FG_MADE
		{"player_field_goals", odds.MarketFGMade},
		{"player_field_goals_made", odds.MarketFGMade},
		{"player_fg_made", odds.MarketFGMade},
		{"player_field_goal_made", odds.MarketFGMade},
		{"player_total_field_goals_made", odds.MarketFGMade},
		{"exchange_field_goals_made", odds.MarketFGMade},
		{"player_field_goals_made_milestones", odds.MarketFGMade},
		// XP_MADE
		{"player_extra_points_made", odds.MarketXPMade},
		{"player_extra_point_made", odds.MarketXPMade},
		{"player_xp_made", odds.MarketXPMade},
		{"player_extra_points_made_milestones", odds.MarketXPMade},
		// SACKS
		{"player_sacks", odds.MarketSacks},
		{"player_sacks_milestones", odds.MarketSacks},
		// SOLO_TACKLES
		{"player_solo_tackles", odds.MarketSoloTackles},
		{"player_tackles", odds.MarketSoloTackles},
		{"prophetx_player_total_tackles", odds.MarketSoloTackles},
		{"player_tackles_milestones", odds.MarketSoloTackles},
		// TACKLES_ASSISTS
		{"player_tackles_assists", odds.MarketTacklesAssists},
		{"player_tackles_+_assists", odds.MarketTacklesAssists},
		{"player_tackles_plus_ast", odds.MarketTacklesAssists},
		{"player_tackles__assists", odds.MarketTacklesAssists},
		{"player_tackles_and_assists", odds.MarketTacklesAssists},
		{"prophetx_player_total_tackles_assists", odds.MarketTacklesAssists},
		{"exchange_tackles_assists", odds.MarketTacklesAssists},
		{"player_tackles_+_assists_milestones", odds.MarketTacklesAssists},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()
			raw := `[{"event_id":"evt-1","bookmaker":"draftkings","player":"Test Player",` +
				`"market_key":"` + tc.key + `","period":"FULL","line":1.5,"over_price":-110}]`
			props, err := odds.ParsePropsJSON([]byte(raw))
			require.NoError(t, err)
			require.Len(t, props, 1, "market_key %q should parse to one row", tc.key)
			assert.Equal(t, tc.want, props[0].MarketType)
			assert.False(t, props[0].IsAlt, "standalone line becomes primary")
		})
	}
}

func TestPropsTreatsAlternateAndMilestonesSuffixesAsAlt(t *testing.T) {
	t.Parallel()

	raw := `[
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Joe Burrow",
		 "market_key":"player_passing_completions_milestones","period":"FULL","line":20.5,
		 "over_price":-220,"under_price":170},
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Joe Burrow",
		 "market_key":"player_passing_completions","period":"FULL","line":24.5,
		 "over_price":-110,"under_price":-110},
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Joe Burrow",
		 "market_key":"player_pass_completions_alternate","period":"FULL","line":28.5,
		 "over_price":190,"under_price":-260},
		{"event_id":"evt-1","bookmaker":"prizepicks","player":"Joe Burrow",
		 "market_key":"player_pass_completions_alternate","period":"FULL","odds_type":"demon","line":29.5,
		 "over_price":220},
		{"event_id":"evt-1","bookmaker":"fanduel","player":"Ja'Marr Chase",
		 "market_key":"player_rushing_and_receiving_yards_milestones","period":"FULL","line":79.5,
		 "over_price":-180},
		{"event_id":"evt-1","bookmaker":"fanduel","player":"Ja'Marr Chase",
		 "market_key":"player_rush_reception_yds","period":"FULL","line":84.5,
		 "over_price":-115,"under_price":-105}
	]`

	props, err := odds.ParsePropsJSON([]byte(raw))
	require.NoError(t, err)
	require.Len(t, props, 9, "DFS demon row must be dropped while primary and alt/milestone rows survive")

	primComp := findPrimaryProp(t, props, "draftkings", odds.MarketPassComp, "Joe Burrow", odds.SideOver)
	assert.Equal(t, new(24.5), primComp.Line, "untagged main line beats milestone/alternate suffixes")
	assert.False(t, primComp.IsAlt)

	milestoneComp := findPropAtLine(t, props, "draftkings", odds.MarketPassComp, "Joe Burrow", odds.SideOver, 20.5)
	assert.True(t, milestoneComp.IsAlt)

	altComp := findPropAtLine(t, props, "draftkings", odds.MarketPassComp, "Joe Burrow", odds.SideOver, 28.5)
	assert.True(t, altComp.IsAlt)

	primRushRec := findPrimaryProp(t, props, "fanduel", odds.MarketRushRecYds, "Ja'Marr Chase", odds.SideOver)
	assert.Equal(t, new(84.5), primRushRec.Line)
	assert.False(t, primRushRec.IsAlt)

	milestoneRushRec := findPropAtLine(t, props, "fanduel", odds.MarketRushRecYds, "Ja'Marr Chase", odds.SideOver, 79.5)
	assert.True(t, milestoneRushRec.IsAlt)
}

func TestAPIMarketKeyExcludesUnsupportedTargets(t *testing.T) {
	t.Parallel()

	key, ok := odds.APIMarketKey(odds.MarketTargets)
	assert.False(t, ok, "The Odds API does not support player_targets")
	assert.Empty(t, key)
}

func TestEventPropsForMarketsParsesExpandedOddsAPIKeys(t *testing.T) {
	t.Parallel()

	const eventID = "evt-expanded"
	wantMarkets := []string{
		"player_rush_longest",
		"player_reception_longest",
		"player_pats",
	}
	wantQuery := apiKeyQuery()
	wantQuery.Set("bookmakers", "draftkings,fanduel")
	wantQuery.Set("markets", "player_rush_longest,player_reception_longest,player_pats")
	wantQuery.Set("oddsFormat", "american")
	wantQuery.Set("includeLinks", "true")
	wantQuery.Set("includeSids", "true")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/events/"+eventID+"/odds", r.URL.Path)
		assert.Equal(t, wantQuery, r.URL.Query())
		w.Header().Set("X-Requests-Remaining", "400")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"evt-expanded",
			"bookmakers":[{
				"key":"draftkings",
				"sid":"dk-ev",
				"markets":[
					{"key":"player_rush_longest","outcomes":[
						{"name":"Over","description":"Saquon Barkley","price":-110,"point":14.5,"link":"https://dk/rl","sid":"s1"}
					]},
					{"key":"player_reception_longest","outcomes":[
						{"name":"Over","description":"A.J. Brown","price":-115,"point":24.5,"link":"https://dk/recl","sid":"s2"}
					]},
					{"key":"player_pats","outcomes":[
						{"name":"Over","description":"Jake Elliott","price":-120,"point":2.5,"link":"https://dk/pat","sid":"s3"}
					]}
				]
			}]
		}`))
	}))
	t.Cleanup(server.Close)

	props, credits, err := odds.NewClient(server.URL, testAPIKey, server.Client()).
		EventPropsForMarkets(t.Context(), eventID, wantMarkets, []string{"draftkings", "fanduel"})
	require.NoError(t, err)
	assert.Equal(t, 400, credits.Remaining)
	require.Len(t, props, 3)

	assert.Equal(t, odds.MarketLongestRush, props[0].MarketType)
	assert.Equal(t, "https://dk/rl", props[0].Link)
	assert.Equal(t, odds.MarketLongestRec, props[1].MarketType)
	assert.Equal(t, "https://dk/recl", props[1].Link)
	assert.Equal(t, odds.MarketXPMade, props[2].MarketType)
	assert.Equal(t, "https://dk/pat", props[2].Link)
}
