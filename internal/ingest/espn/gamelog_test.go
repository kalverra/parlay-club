package espn_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

func TestGameLogFromJoshAllenFixture(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "gamelog.json"))
	require.NoError(t, err)

	requestedPath := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		assert.Equal(t, "parlay-club", r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(server.Close)

	client := espn.NewClient(server.URL, server.Client())
	log, err := client.GameLog(t.Context(), "3918298")
	require.NoError(t, err)

	assert.Equal(t, "/athletes/3918298/gamelog", requestedPath)
	assert.Equal(t, "3918298", log.AthleteID)
	assert.Equal(t, 7, log.GamesPlayed)

	// Most recent game first
	assert.Equal(t, []float64{289, 255, 210, 253, 204, 248, 334}, log.Markets["PASS_YDS"])
	assert.Equal(t, []float64{2, 2, 1, 1, 0, 3, 2}, log.Markets["PASS_TDS"])
	assert.Equal(t, []float64{30, 1, 121, 4, 22, 69, 23}, log.Markets["RUSH_YDS"])
	assert.Equal(t, []float64{7, 5, 10, 5, 8, 14, 6}, log.Markets["RUSH_ATT"])
	assert.Equal(t, []float64{1, 0, 1, 1, 2, 2, 2}, log.Markets["ANYTIME_TD"])

	// Allen has no receiving-yard column, so RUSH_REC_YDS matches RUSH_YDS.
	assert.Equal(t, []float64{30, 1, 121, 4, 22, 69, 23}, log.Markets["RUSH_REC_YDS"])

	assert.NotContains(t, log.Markets, "REC_YDS")
	assert.NotContains(t, log.Markets, "RECEPTIONS")
	assert.NotContains(t, log.Markets, "KICKER_PTS")

	assert.Equal(t, []espn.GameLogEntry{
		{EventID: "401873026", Week: 8, Opponent: "BAL", AtVs: "vs", Result: "W", Score: "36-10"},
		{EventID: "401873005", Week: 6, Opponent: "LV", AtVs: "@", Result: "W", Score: "33-30"},
		{EventID: "401872994", Week: 5, Opponent: "LAR", AtVs: "@", Result: "W", Score: "37-34 OT"},
		{EventID: "401872971", Week: 4, Opponent: "NE", AtVs: "vs", Result: "L", Score: "29-26"},
		{EventID: "401872953", Week: 3, Opponent: "LAC", AtVs: "vs", Result: "W", Score: "24-16"},
		{EventID: "401872932", Week: 2, Opponent: "DET", AtVs: "vs", Result: "W", Score: "41-31"},
		{EventID: "401872660", Week: 1, Opponent: "HOU", AtVs: "@", Result: "W", Score: "36-31"},
	}, log.Entries)
}

func TestGameLogFromTylerBassFixture(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "gamelog_kicker.json"))
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(server.Close)

	client := espn.NewClient(server.URL, server.Client())
	log, err := client.GameLog(t.Context(), "3917232")
	require.NoError(t, err)

	assert.Equal(t, "3917232", log.AthleteID)
	assert.Equal(t, 7, log.GamesPlayed)

	// KICKER_PTS: FG made * 3 + XP made
	// Week 9: 3 FG, 3 XP -> 12
	// Week 8: 4 FG, 3 XP -> 15
	// Week 7: 3 FG, 2 XP -> 11
	// Week 6: 2 FG, 2 XP -> 8
	// Week 5: 1 FG, 3 XP -> 6
	// Week 4: 0 FG, 5 XP -> 5
	// Week 1: 3 FG, 3 XP -> 12
	assert.Equal(t, []float64{12, 15, 11, 8, 6, 5, 12}, log.Markets["KICKER_PTS"])
	assert.NotContains(t, log.Markets, "PASS_YDS")
	assert.NotContains(t, log.Markets, "RUSH_YDS")
	assert.NotContains(t, log.Markets, "RUSH_REC_YDS")
	assert.NotContains(t, log.Markets, "ANYTIME_TD")
}

func TestGameLogReceiverAndReturner(t *testing.T) {
	t.Parallel()

	fixture := `{
		"names": [
			"receptions",
			"receivingYards",
			"receivingTouchdowns",
			"rushingAttempts",
			"rushingYards",
			"rushingTouchdowns",
			"returnTouchdowns"
		],
		"labels": ["REC", "YDS", "TD", "CAR", "YDS", "TD", "TD"],
		"categories": [
			{"name": "receiving", "displayName": "Receiving", "count": 3},
			{"name": "rushing", "displayName": "Rushing", "count": 3},
			{"name": "returns", "displayName": "Returns", "count": 1}
		],
		"seasonTypes": [
			{
				"displayName": "2026 Preseason",
				"categories": [
					{
						"displayName": "Preseason Stats",
						"splitType": "1",
						"events": [
							{"eventId": "999", "stats": ["10", "150", "2", "0", "0", "0", "0"]}
						]
					}
				]
			},
			{
				"displayName": "2026 Postseason",
				"categories": [
					{
						"displayName": "Postseason Stats",
						"splitType": "3",
						"events": [
							{"eventId": "200", "stats": ["8", "110", "1", "2", "15", "0", "1"]}
						]
					}
				]
			},
			{
				"displayName": "2026 Regular Season",
				"categories": [
					{
						"displayName": "Regular Season Stats",
						"splitType": "2",
						"events": [
							{"eventId": "100", "stats": ["6", "75", "1", "1", "5", "1", "0"]}
						]
					}
				]
			}
		]
	}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixture))
	}))
	t.Cleanup(server.Close)

	client := espn.NewClient(server.URL, server.Client())
	log, err := client.GameLog(t.Context(), "4444")
	require.NoError(t, err)

	// Preseason game 999 must be skipped. Postseason (200) followed by regular season (100).
	assert.Equal(t, 2, log.GamesPlayed)

	assert.Equal(t, []float64{8, 6}, log.Markets["RECEPTIONS"])
	assert.Equal(t, []float64{110, 75}, log.Markets["REC_YDS"])
	assert.Equal(t, []float64{2, 1}, log.Markets["RUSH_ATT"])
	assert.Equal(t, []float64{15, 5}, log.Markets["RUSH_YDS"])

	// RUSH_REC_YDS = rushYds + recYds
	// Game 200: 15 rush + 110 rec = 125
	// Game 100: 5 rush + 75 rec = 80
	assert.Equal(t, []float64{125, 80}, log.Markets["RUSH_REC_YDS"])

	// ANYTIME_TD = rushTDs + recTDs + retTDs
	// Game 200: 0 rush + 1 rec + 1 ret = 2
	// Game 100: 1 rush + 1 rec + 0 ret = 2
	assert.Equal(t, []float64{2, 2}, log.Markets["ANYTIME_TD"])
	assert.Equal(t, []espn.GameLogEntry{
		{EventID: "200"},
		{EventID: "100"},
	}, log.Entries)
}

func TestGameLogRushRecYds(t *testing.T) {
	t.Parallel()

	t.Run("sums rushing and receiving yards including negatives and zeros", func(t *testing.T) {
		t.Parallel()

		fixture := `{
			"names": ["rushingYards", "receivingYards"],
			"labels": ["YDS", "YDS"],
			"categories": [
				{"name": "rushing", "displayName": "Rushing", "count": 1},
				{"name": "receiving", "displayName": "Receiving", "count": 1}
			],
			"seasonTypes": [
				{
					"displayName": "2026 Regular Season",
					"categories": [
						{
							"displayName": "Regular Season Stats",
							"splitType": "2",
							"events": [
								{"eventId": "1", "stats": ["-5", "40"]},
								{"eventId": "2", "stats": ["12", ""]},
								{"eventId": "3", "stats": ["0", "0"]},
								{"eventId": "4", "stats": ["", "8"]}
							]
						}
					]
				}
			]
		}`

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fixture))
		}))
		t.Cleanup(server.Close)

		client := espn.NewClient(server.URL, server.Client())
		log, err := client.GameLog(t.Context(), "5555")
		require.NoError(t, err)

		assert.Equal(t, []float64{35, 12, 0, 8}, log.Markets["RUSH_REC_YDS"])
	})

	t.Run("uses the only yardage column present", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name    string
			fixture string
			want    []float64
		}{
			{
				name: "receiving only",
				fixture: `{
					"names": ["receivingYards"],
					"labels": ["YDS"],
					"categories": [{"name": "receiving", "displayName": "Receiving", "count": 1}],
					"seasonTypes": [{"displayName": "2026 Regular Season", "categories": [{
						"displayName": "Regular Season Stats", "splitType": "2",
						"events": [{"eventId": "1", "stats": ["44"]}, {"eventId": "2", "stats": ["-3"]}]
					}]}]
				}`,
				want: []float64{44, -3},
			},
			{
				name: "rushing only",
				fixture: `{
					"names": ["rushingYards"],
					"labels": ["YDS"],
					"categories": [{"name": "rushing", "displayName": "Rushing", "count": 1}],
					"seasonTypes": [{"displayName": "2026 Regular Season", "categories": [{
						"displayName": "Regular Season Stats", "splitType": "2",
						"events": [{"eventId": "1", "stats": ["61"]}, {"eventId": "2", "stats": ["0"]}]
					}]}]
				}`,
				want: []float64{61, 0},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(tc.fixture))
				}))
				t.Cleanup(server.Close)

				client := espn.NewClient(server.URL, server.Client())
				log, err := client.GameLog(t.Context(), "6666")
				require.NoError(t, err)

				assert.Equal(t, tc.want, log.Markets["RUSH_REC_YDS"])
			})
		}
	})
}

func TestGameLogEntriesFromFixtures(t *testing.T) {
	t.Parallel()

	wantBengalsEntries := []espn.GameLogEntry{
		{EventID: "401873038", Week: 9, Opponent: "ATL", AtVs: "vs", Result: "W", Score: "34-17"},
		{EventID: "401873031", Week: 8, Opponent: "TEN", AtVs: "vs", Result: "W", Score: "43-36 OT"},
		{EventID: "401873012", Week: 7, Opponent: "BAL", AtVs: "@", Result: "W", Score: "35-13"},
		{EventID: "401872982", Week: 5, Opponent: "MIA", AtVs: "@", Result: "W", Score: "31-24"},
		{EventID: "401872969", Week: 4, Opponent: "JAX", AtVs: "vs", Result: "L", Score: "22-17"},
		{EventID: "401872950", Week: 3, Opponent: "PIT", AtVs: "@", Result: "L", Score: "30-27"},
		{EventID: "401872934", Week: 2, Opponent: "HOU", AtVs: "@", Result: "W", Score: "20-6"},
		{EventID: "401872925", Week: 1, Opponent: "TB", AtVs: "vs", Result: "W", Score: "33-27"},
	}

	cases := []struct {
		name      string
		fixture   string
		athleteID string
		market    string
	}{
		{name: "chase", fixture: "gamelog_chase.json", athleteID: "4362628", market: "REC_YDS"},
		{name: "burrow", fixture: "gamelog_burrow.json", athleteID: "3915511", market: "PASS_YDS"},
		{name: "mcpherson", fixture: "gamelog_mcpherson.json", athleteID: "4360234", market: "KICKER_PTS"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			raw, err := os.ReadFile(filepath.Join("testdata", tc.fixture))
			require.NoError(t, err)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(raw)
			}))
			t.Cleanup(server.Close)

			client := espn.NewClient(server.URL, server.Client())
			log, err := client.GameLog(t.Context(), tc.athleteID)
			require.NoError(t, err)

			assert.Equal(t, len(wantBengalsEntries), log.GamesPlayed)
			assert.Len(t, log.Markets[tc.market], len(wantBengalsEntries))
			assert.Equal(t, wantBengalsEntries, log.Entries)
		})
	}
}

func TestGameLogExpandedMarketsFromFixtures(t *testing.T) {
	t.Parallel()

	load := func(t *testing.T, fixture, athleteID string) espn.GameLog {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", fixture)) //nolint:gosec // test fixture under testdata
		require.NoError(t, err)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		}))
		t.Cleanup(server.Close)
		log, err := espn.NewClient(server.URL, server.Client()).GameLog(t.Context(), athleteID)
		require.NoError(t, err)
		return log
	}

	t.Run("burrow passing and rush combo", func(t *testing.T) {
		t.Parallel()
		log := load(t, "gamelog_burrow.json", "3915511")
		assert.Equal(t, []float64{24, 38, 22, 23, 39, 28, 20, 25}, log.Markets["PASS_COMP"])
		assert.Equal(t, []float64{29, 48, 30, 32, 54, 37, 31, 35}, log.Markets["PASS_ATT"])
		assert.Equal(t, []float64{0, 3, 0, 0, 2, 0, 0, 1}, log.Markets["PASS_INT"])
		assert.Equal(t, []float64{278, 472, 304, 200, 434, 295, 206, 274}, log.Markets["PASS_RUSH_YDS"])
		assert.Equal(t, []float64{7, 9, 9, 11, 3, 8, -1, 12}, log.Markets["LONGEST_RUSH"])
		assert.Equal(t, []float64{1, 1, 0, 0, 1, 0, 0, 0}, log.Markets["RUSH_TDS"])
	})

	t.Run("chase receiving and rushing", func(t *testing.T) {
		t.Parallel()
		log := load(t, "gamelog_chase.json", "4362628")
		assert.Equal(t, []float64{12, 16, 7, 10, 3, 12, 9, 4}, log.Markets["TARGETS"])
		assert.Equal(t, []float64{47, 30, 30, 45, 17, 21, 32, 16}, log.Markets["LONGEST_REC"])
		assert.Equal(t, []float64{1, 1, 1, 1, 0, 1, 2, 0}, log.Markets["REC_TDS"])
		assert.Equal(t, []float64{0, 0, 0, 0, 0, 0, 0, 0}, log.Markets["LONGEST_RUSH"])
		assert.Equal(t, []float64{0, 0, 0, 0, 0, 0, 0, 0}, log.Markets["RUSH_TDS"])
		assert.NotContains(t, log.Markets, "PASS_RUSH_YDS")
	})

	t.Run("hall rushing and receiving", func(t *testing.T) {
		t.Parallel()
		log := load(t, "gamelog_hall.json", "4427366")
		assert.Equal(t, []float64{9, 26, 9, 16, 12, 14, 13}, log.Markets["LONGEST_RUSH"])
		assert.Equal(t, []float64{0, 0, 0, 0, 0, 0, 1}, log.Markets["RUSH_TDS"])
		assert.Equal(t, []float64{2, 3, 4, 4, 3, 5, 2}, log.Markets["TARGETS"])
		assert.Equal(t, []float64{0, 7, 24, 14, 12, 43, 8}, log.Markets["LONGEST_REC"])
		assert.Equal(t, []float64{0, 1, 0, 0, 0, 0, 0}, log.Markets["REC_TDS"])
		assert.NotContains(t, log.Markets, "PASS_RUSH_YDS")
	})

	t.Run("kicker fg and xp made", func(t *testing.T) {
		t.Parallel()
		log := load(t, "gamelog_kicker.json", "3917232")
		assert.Equal(t, []float64{3, 4, 3, 2, 1, 0, 3}, log.Markets["FG_MADE"])
		assert.Equal(t, []float64{3, 3, 2, 2, 3, 5, 3}, log.Markets["XP_MADE"])
		assert.NotContains(t, log.Markets, "PASS_INT")
	})
}

func TestGameLogIgnoresDefensiveInterceptions(t *testing.T) {
	t.Parallel()

	fixture := `{
		"names": ["interceptions", "interceptionYards"],
		"labels": ["INT", "YDS"],
		"categories": [{"name": "interceptions", "displayName": "Interceptions", "count": 2}],
		"seasonTypes": [{
			"displayName": "2026 Regular Season",
			"categories": [{
				"displayName": "Regular Season Stats",
				"splitType": "2",
				"events": [{"eventId": "1", "stats": ["2", "45"]}]
			}]
		}]
	}`

	markets, err := espn.ParseGameLogJSON([]byte(fixture))
	require.NoError(t, err)
	assert.NotContains(t, markets, "PASS_INT")
}
