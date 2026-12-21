package progress

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

func TestGroupLiveGamesOrderingAndUnlinked(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	games := []db.Game{
		{
			ID: "g-final", AwayTeam: "NYJ", HomeTeam: "NE",
			Kickoff: base.Add(-4 * time.Hour), Status: db.GameFinal,
			AwayScore: new(14), HomeScore: new(24),
		},
		{
			ID: "g-sched-late", AwayTeam: "SF", HomeTeam: "SEA",
			Kickoff: base.Add(3 * time.Hour), Status: db.GameScheduled,
		},
		{
			ID: "g-live-late", AwayTeam: "KC", HomeTeam: "BUF",
			Kickoff: base.Add(-30 * time.Minute), Status: db.GameLive,
			AwayScore: new(17), HomeScore: new(21), Period: new(3), Clock: new("8:42"),
		},
		{
			ID: "g-live-early", AwayTeam: "BAL", HomeTeam: "CIN",
			Kickoff: base.Add(-90 * time.Minute), Status: db.GameLive,
			AwayScore: new(28), HomeScore: new(24), Period: new(4), Clock: new("2:10"),
		},
		{
			ID: "g-sched-early", AwayTeam: "DAL", HomeTeam: "PHI",
			Kickoff: base.Add(1 * time.Hour), Status: db.GameScheduled,
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new("g-final")},
		{ID: 2, GameID: new("g-sched-late")},
		{ID: 3, GameID: new("g-live-late")},
		{ID: 4, GameID: new("g-live-late")},
		{ID: 5, GameID: new("g-live-early")},
		{ID: 6, GameID: new("g-sched-early")},
		{ID: 7, GameID: nil},
		{ID: 8, GameID: new("unknown-game")},
		{ID: 10, GameID: new("g-live-late")},
		{ID: 11, GameID: new("g-live-late")},
		{ID: 12, GameID: new("g-live-late")},
		{ID: 13, GameID: new("g-live-late")},
		{ID: 14, GameID: new("g-live-late")},
		{ID: 15, GameID: new("g-live-late")},
		{ID: 16, GameID: new("g-live-late")},
	}

	legProgs := map[int64]LegProgress{
		1:  {State: StateCashed},
		2:  {State: StateScheduled},
		3:  {State: StateBusted},
		4:  {State: StateLive},
		5:  {State: StateLive},
		6:  {State: StateScheduled},
		7:  {State: StateScheduled},
		8:  {State: StateScheduled},
		10: {State: StatePush},
		11: {State: StateVoid},
		12: {State: StateUnavailable},
		13: {State: StateCashed},
		14: {State: StateScheduled},
		// 15 omitted -> defaults to scheduled order (1), sorted after 14 by LegID
		16: {State: "UNKNOWN"},
	}

	groups := GroupLiveGames(legs, games, legProgs)
	require.Len(t, groups, 6)

	assert.Equal(t, "g-live-early", groups[0].GameID)
	assert.Equal(t, "LIVE", groups[0].Status)
	assert.Equal(t, "Q4 2:10", groups[0].ClockLabel)
	assert.NotNil(t, groups[0].Game)

	assert.Equal(t, "g-live-late", groups[1].GameID)
	assert.Equal(t, "Q3 8:42", groups[1].ClockLabel)
	// LIVE (4) -> SCHEDULED (14, missing 15) -> UNAVAILABLE (12) -> CASHED (13) -> BUSTED (3) -> PUSH/VOID (10, 11) -> other (16)
	assert.Equal(t, []int64{4, 14, 15, 12, 13, 3, 10, 11, 16}, groups[1].LegIDs)

	assert.Equal(t, "g-sched-early", groups[2].GameID)
	assert.Equal(t, 0, groups[2].GameProgressPct)
	assert.Empty(t, groups[2].ClockLabel)

	assert.Equal(t, "g-sched-late", groups[3].GameID)

	assert.Equal(t, "g-final", groups[4].GameID)
	assert.Equal(t, 100, groups[4].GameProgressPct)
	assert.Equal(t, "Final", groups[4].ClockLabel)

	assert.Empty(t, groups[5].GameID)
	assert.Nil(t, groups[5].Game)
	assert.Equal(t, "UNLINKED", groups[5].Status)
	assert.Equal(t, []int64{7, 8}, groups[5].LegIDs)
}

func TestGroupLiveGamesQuartersAndNotablePlays(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "p1",
				Period:     1,
				Clock:      "10:00",
				Text:       "(10:00) J.Allen pass short right to K.Coleman to BUF 40 for 14 yards.",
				Type:       "Pass Reception",
				TeamAbbrev: "BUF",
				Yards:      14,
			},
			{
				ID:          "p2",
				Period:      3,
				Clock:       "8:42",
				Text:        "(8:42) K.Coleman 22 yd pass from J.Allen, Touchdown.",
				Type:        "Passing Touchdown",
				TeamAbbrev:  "BUF",
				Yards:       22,
				ScoringPlay: true,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	games := []db.Game{
		{
			ID: "g-live", AwayTeam: "KC", HomeTeam: "BUF",
			Kickoff: base, Status: db.GameLive,
			AwayScore: new(17), HomeScore: new(21), Period: new(3), Clock: new("8:42"),
			BoxScoreJSON: new(string(boxJSON)),
		},
		{
			ID: "g-ot-live", AwayTeam: "SF", HomeTeam: "SEA",
			Kickoff: base.Add(-2 * time.Hour), Status: db.GameLive,
			AwayScore: new(24), HomeScore: new(24), Period: new(5), Clock: new("5:00"),
		},
		{
			ID: "g-ot-final", AwayTeam: "BAL", HomeTeam: "CIN",
			Kickoff: base.Add(-4 * time.Hour), Status: db.GameFinal,
			AwayScore: new(30), HomeScore: new(27), Period: new(5), Clock: new("0:00"),
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new("g-live"), MarketType: "REC_YDS", PlayerName: new("Keon Coleman"), Team: new("BUF")},
		{ID: 2, GameID: new("g-ot-live"), MarketType: "ML", Team: new("SF")},
		{ID: 3, GameID: new("g-ot-final"), MarketType: "ML", Team: new("BAL")},
	}
	legProgs := map[int64]LegProgress{
		1: {State: StateLive},
		2: {State: StateLive},
		3: {State: StateCashed},
	}

	groups := GroupLiveGames(legs, games, legProgs)
	require.Len(t, groups, 3)

	// g-ot-live sorts before g-live (earlier kickoff), g-ot-final is last.
	assert.Equal(t, "g-ot-live", groups[0].GameID)
	require.Len(t, groups[0].Quarters, 5)
	assert.Equal(t, "OT", groups[0].Quarters[4].Label)
	assert.Equal(t, 100, groups[0].Quarters[3].FillPct)
	assert.Equal(t, 50, groups[0].Quarters[4].FillPct)

	assert.Equal(t, "g-live", groups[1].GameID)
	assert.Equal(t, []QuarterProgress{
		{Label: "Q1", FillPct: 100},
		{Label: "Q2", FillPct: 100},
		{Label: "Q3", FillPct: 42},
		{Label: "Q4", FillPct: 0},
	}, groups[1].Quarters)
	require.Len(t, groups[1].NotablePlays, 2)
	// Most recent play first.
	assert.Equal(t, "p2", groups[1].NotablePlays[0].ID)
	assert.Equal(t, "Q3 8:42", groups[1].NotablePlays[0].ClockLabel)
	assert.True(t, groups[1].NotablePlays[0].ScoringPlay)
	assert.Equal(t, SentimentHelps, groups[1].NotablePlays[0].Sentiment)
	require.Len(t, groups[1].NotablePlays[0].Impacts, 1)
	assert.Equal(t, SentimentHelps, groups[1].NotablePlays[0].Impacts[0].Sentiment)
	assert.Equal(t, "p1", groups[1].NotablePlays[1].ID)

	assert.Equal(t, "g-ot-final", groups[2].GameID)
	require.Len(t, groups[2].Quarters, 5)
	assert.Equal(t, QuarterProgress{Label: "OT", FillPct: 100}, groups[2].Quarters[4])
}

func TestNotablePlaysForGameSentimentAndFailSoft(t *testing.T) {
	t.Parallel()

	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:          "p-mixed",
				Period:      1,
				Clock:       "10:00",
				Text:        "J.Allen 15 yd pass TD",
				TeamAbbrev:  "BUF",
				Yards:       15,
				ScoringPlay: true,
			},
			{
				ID:          "p-hurts",
				Period:      2,
				Clock:       "08:00",
				Text:        "T.Tagovailoa 12 yd pass TD",
				TeamAbbrev:  "MIA",
				Yards:       12,
				ScoringPlay: true,
			},
			{
				ID:         "p-helps",
				Period:     3,
				Clock:      "05:00",
				Text:       "T.Tagovailoa pass intercepted by M.Milano",
				TeamAbbrev: "MIA",
				Turnover:   true,
			},
			{
				ID:         "p-neutral",
				Period:     4,
				Clock:      "02:00",
				Text:       "BUF timeout / spike for 0 yds",
				TeamAbbrev: "",
				Yards:      0,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	legs := []db.Leg{
		{ID: 1, GameID: new("g1"), MarketType: "SPREAD", Team: new("BUF"), Selection: "BUF -3.5"},
		{ID: 2, GameID: new("g1"), MarketType: "TOTAL", Side: new("UNDER"), Selection: "Under 48.5"},
	}

	g := db.Game{
		ID:           "g1",
		AwayTeam:     "MIA",
		HomeTeam:     "BUF",
		Status:       db.GameLive,
		BoxScoreJSON: new(string(boxJSON)),
	}
	got := NotablePlaysForGame(g, legs)
	require.Len(t, got, 3)

	// Most recent first: p-helps (Q3), p-hurts (Q2), p-mixed (Q1).
	assert.Equal(t, "p-helps", got[0].ID)
	assert.Equal(t, SentimentHelps, got[0].Sentiment)
	require.Len(t, got[0].Impacts, 2)

	assert.Equal(t, "p-hurts", got[1].ID)
	assert.Equal(t, SentimentHurts, got[1].Sentiment)

	assert.Equal(t, "p-mixed", got[2].ID)
	assert.Equal(t, SentimentMixed, got[2].Sentiment)

	// Fail soft on malformed JSON, empty box score, scheduled status, and empty legs.
	badBox := g
	badBox.BoxScoreJSON = new("{not valid json")
	assert.Nil(t, NotablePlaysForGame(badBox, legs))
	assert.Empty(t, GroupLiveGames(legs, []db.Game{badBox}, nil)[0].NotablePlays)

	emptyBox := g
	emptyBox.BoxScoreJSON = new("")
	assert.Nil(t, NotablePlaysForGame(emptyBox, legs))

	sched := g
	sched.Status = db.GameScheduled
	assert.Nil(t, NotablePlaysForGame(sched, legs))

	assert.Nil(t, NotablePlaysForGame(g, nil))
}
