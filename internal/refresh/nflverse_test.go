package refresh

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/sandbox"
)

type fakeNFLverseClient struct {
	players       []nflverse.Player
	teamStats     []nflverse.TeamWeek
	playerStats   []nflverse.PlayerWeek
	snapCounts    []nflverse.SnapCount
	opportunities []nflverse.PlayerOpportunity
	ngsPassing    []nflverse.NGSPassing
	ngsRushing    []nflverse.NGSRushing
	ngsReceiving  []nflverse.NGSReceiving
	err           error
	oppErr        error
	ngsPassErr    error
	ngsRushErr    error
	ngsRecvErr    error
	calls         int
}

func (f *fakeNFLverseClient) Players(context.Context) ([]nflverse.Player, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.players, nil
}

func (f *fakeNFLverseClient) TeamStats(context.Context, int) ([]nflverse.TeamWeek, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.teamStats, nil
}

func (f *fakeNFLverseClient) PlayerStats(context.Context, int) ([]nflverse.PlayerWeek, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.playerStats, nil
}

func (f *fakeNFLverseClient) SnapCounts(context.Context, int) ([]nflverse.SnapCount, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.snapCounts, nil
}

func (f *fakeNFLverseClient) FFOpportunity(context.Context, int) ([]nflverse.PlayerOpportunity, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.oppErr != nil {
		return nil, f.oppErr
	}
	return f.opportunities, nil
}

func (f *fakeNFLverseClient) NextGenPassing(context.Context, int) ([]nflverse.NGSPassing, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.ngsPassErr != nil {
		return nil, f.ngsPassErr
	}
	return f.ngsPassing, nil
}

func (f *fakeNFLverseClient) NextGenRushing(context.Context, int) ([]nflverse.NGSRushing, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.ngsRushErr != nil {
		return nil, f.ngsRushErr
	}
	return f.ngsRushing, nil
}

func (f *fakeNFLverseClient) NextGenReceiving(context.Context, int) ([]nflverse.NGSReceiving, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.ngsRecvErr != nil {
		return nil, f.ngsRecvErr
	}
	return f.ngsReceiving, nil
}

func TestSyncNFLverseWritesTablesAndPublishesOnce(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, _ := weekTestStore(t, now)
	publisher := &recordingPublisher{}
	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{
				GSISID:      "00-0036900",
				PFRID:       "ChasJa00",
				ESPNID:      "4362628",
				DisplayName: "Ja'Marr Chase",
				LatestTeam:  "CIN",
				Position:    "WR",
			},
			{
				GSISID:      "00-0036442",
				PFRID:       "BurrJo01",
				ESPNID:      "3915511",
				DisplayName: "Joe Burrow",
				LatestTeam:  "CIN",
				Position:    "QB",
			},
			{
				GSISID:      "00-0036854",
				PFRID:       "McPhEv00",
				ESPNID:      "4360234",
				DisplayName: "Evan McPherson",
				LatestTeam:  "CIN",
				Position:    "K",
			},
		},
		teamStats: []nflverse.TeamWeek{
			{
				Season:        2026,
				SeasonType:    nflverse.SeasonTypeRegular,
				Week:          8,
				Team:          "CIN",
				Opponent:      "BAL",
				PassingEPA:    10.5,
				RushingEPA:    2.5,
				Attempts:      36,
				Carries:       24,
				OppPassingEPA: 6.2,
				OppRushingEPA: -1.4,
			},
			// Preseason row should be ignored.
			{
				Season:     2026,
				SeasonType: nflverse.SeasonTypePreseason,
				Week:       1,
				Team:       "CIN",
				Opponent:   "BAL",
			},
		},
		playerStats: []nflverse.PlayerWeek{
			{
				PlayerID:       "00-0036900",
				PlayerName:     "Ja'Marr Chase",
				Position:       "WR",
				Team:           "CIN",
				Opponent:       "BAL",
				Season:         2026,
				SeasonType:     nflverse.SeasonTypeRegular,
				Week:           8,
				TargetShare:    0.32,
				AirYardsShare:  0.44,
				WOPR:           0.79,
				PassingEPA:     0,
				RushingEPA:     0.5,
				ReceivingEPA:   7.5,
				Targets:        12,
				Carries:        1,
				Receptions:     9,
				ReceivingYards: 142,
				RushingYards:   7,
				ReceivingTDs:   2,
			},
			{
				PlayerID:   "00-0036854",
				PlayerName: "Evan McPherson",
				Position:   "K",
				Team:       "CIN",
				Opponent:   "BAL",
				Season:     2026,
				SeasonType: nflverse.SeasonTypeRegular,
				Week:       8,
				FGMade:     2,
				PATMade:    3,
			},
			// Unmatched GSIS ID fails soft.
			{
				PlayerID:   "00-9999999",
				Team:       "CIN",
				Season:     2026,
				SeasonType: nflverse.SeasonTypeRegular,
				Week:       8,
			},
		},
		snapCounts: []nflverse.SnapCount{
			{
				PFRPlayerID:  "ChasJa00",
				Player:       "Ja'Marr Chase",
				Team:         "CIN",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         8,
				OffenseSnaps: 58,
				OffensePct:   0.95,
			},
			// Snap-only row (0 targets/carries in player stats) still lands.
			{
				PFRPlayerID:  "BurrJo01",
				Player:       "Joe Burrow",
				Team:         "CIN",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         8,
				OffenseSnaps: 61,
				OffensePct:   1.0,
			},
			// Unmatched PFR ID fails soft.
			{
				PFRPlayerID:  "UnknPl00",
				Team:         "CIN",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         8,
				OffenseSnaps: 10,
				OffensePct:   0.15,
			},
		},
		opportunities: []nflverse.PlayerOpportunity{
			{
				PlayerID:      "00-0036900",
				PlayerName:    "Ja'Marr Chase",
				Position:      "WR",
				Team:          "CIN",
				Season:        2026,
				SeasonType:    nflverse.SeasonTypeRegular,
				Week:          8,
				ExpRushYds:    4.2,
				ExpRecYds:     112.5,
				ExpReceptions: 8.4,
				ExpRecTDs:     1.15,
			},
			{
				PlayerID:   "00-0036442",
				PlayerName: "Joe Burrow",
				Position:   "QB",
				Team:       "CIN",
				Season:     2026,
				SeasonType: nflverse.SeasonTypeRegular,
				Week:       8,
				ExpPassYds: 285.0,
				ExpPassTDs: 2.1,
			},
			// Unmatched GSIS ID fails soft.
			{
				PlayerID:   "00-9999999",
				Team:       "CIN",
				Season:     2026,
				SeasonType: nflverse.SeasonTypeRegular,
				Week:       8,
				ExpRecYds:  12.0,
			},
		},
	}

	service := New(Deps{
		Store:     store,
		NFLverse:  client,
		Publisher: publisher,
		Logger:    zerolog.Nop(),
	})

	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, []string{fmt.Sprintf("week:%d", week.ID)}, publisher.seen())

	idRow, ok, err := store.NFLversePlayerIDByESPN(t.Context(), "4362628")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "00-0036900", idRow.GSISID)
	assert.Equal(t, "ChasJa00", idRow.PFRID)

	teamRows, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, teamRows, 1)
	assert.Equal(t, db.NFLverseTeamWeek{
		Season:            2026,
		SeasonType:        nflverse.SeasonTypeRegular,
		WeekNum:           8,
		Team:              "CIN",
		OffPassEPA:        10.5,
		OffRushEPA:        2.5,
		DefPassEPAAllowed: 6.2,
		DefRushEPAAllowed: -1.4,
		PlaysPerGame:      60,
		PassRate:          0.6,
		UpdatedAt:         now,
	}, teamRows[0])

	playerRows, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 3)
	assert.Equal(t, db.NFLversePlayerWeek{
		ESPNID:       "3915511",
		Season:       2026,
		SeasonType:   nflverse.SeasonTypeRegular,
		WeekNum:      8,
		Team:         "CIN",
		PlayerName:   "Joe Burrow",
		Position:     "QB",
		OffenseSnaps: 61,
		OffensePct:   1.0,
		ExpPassYds:   285.0,
		ExpPassTDs:   2.1,
		UpdatedAt:    now,
	}, playerRows[0])
	assert.Equal(t, db.NFLversePlayerWeek{
		ESPNID:     "4360234",
		Season:     2026,
		SeasonType: nflverse.SeasonTypeRegular,
		WeekNum:    8,
		Team:       "CIN",
		Opponent:   "BAL",
		PlayerName: "Evan McPherson",
		Position:   "K",
		KickerPts:  9,
		UpdatedAt:  now,
	}, playerRows[1])
	assert.Equal(t, db.NFLversePlayerWeek{
		ESPNID:        "4362628",
		Season:        2026,
		SeasonType:    nflverse.SeasonTypeRegular,
		WeekNum:       8,
		Team:          "CIN",
		Opponent:      "BAL",
		PlayerName:    "Ja'Marr Chase",
		Position:      "WR",
		OffenseSnaps:  58,
		OffensePct:    0.95,
		TargetShare:   0.32,
		AirYardsShare: 0.44,
		WOPR:          0.79,
		Carries:       1,
		RushYds:       7,
		Targets:       12,
		Receptions:    9,
		RecYds:        142,
		RecTDs:        2,
		TotalEPA:      8.0,
		ExpRushYds:    4.2,
		ExpRecYds:     112.5,
		ExpReceptions: 8.4,
		ExpRecTDs:     1.15,
		CarryShare:    1.0 / 24.0,
		UpdatedAt:     now,
	}, playerRows[2])

	state, err := store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now, state.FetchedAt)

	// Rerun with the same data changes nothing and does not publish.
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(6*time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Len(t, publisher.seen(), 1)
}

func TestSyncNFLverseDropsRetiredPlayersAndPrunesStaleRows(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, _ := weekTestStore(t, now)

	// A previous sync left a retired player's crosswalk and alias behind.
	_, err := store.UpsertNFLversePlayerIDs(t.Context(), []db.NFLversePlayerID{{
		ESPNID: "14856", GSISID: "00-0028830", PFRID: "AaitIs00", UpdatedAt: now.Add(-30 * 24 * time.Hour),
	}})
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{ESPNID: "14856", NormName: "isaako aaitui", UpdatedAt: now.Add(-30 * 24 * time.Hour)},
	})
	require.NoError(t, err)

	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{
				GSISID: "00-0036900", PFRID: "ChasJa00", ESPNID: "4362628",
				DisplayName: "Ja'Marr Chase", LastName: "Chase", FirstName: "Ja'Marr",
				LatestTeam: "CIN", Position: "WR", LastSeason: 2026,
			},
			// A player who sat out the current season still belongs in the crosswalk.
			{
				GSISID: "00-0036442", PFRID: "BurrJo01", ESPNID: "3915511",
				DisplayName: "Joe Burrow", LatestTeam: "CIN", Position: "QB", LastSeason: 2025,
			},
			// Retired well before last season, so the sync drops the row.
			{
				GSISID: "00-0028830", PFRID: "AaitIs00", ESPNID: "14856",
				DisplayName: "Isaako Aaitui", LastName: "Aaitui", LatestTeam: "WSH",
				Position: "NT", LastSeason: 2014,
			},
		},
	}
	service := New(Deps{Store: store, NFLverse: client, Logger: zerolog.Nop()})

	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)

	_, ok, err := store.NFLversePlayerIDByESPN(t.Context(), "4362628")
	require.NoError(t, err)
	assert.True(t, ok)
	_, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "3915511")
	require.NoError(t, err)
	assert.True(t, ok, "a player one season back stays in the crosswalk")
	_, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "14856")
	require.NoError(t, err)
	assert.False(t, ok, "a retired player's crosswalk row is pruned")

	aliases, err := store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"14856", "4362628"})
	require.NoError(t, err)
	assert.Equal(t, []db.NFLversePlayerAlias{
		{ESPNID: "4362628", NormName: "jamarr chase", UpdatedAt: now},
	}, aliases)

	// The second pass has nothing left to prune.
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(6*time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)
}

func TestNFLverseStale(t *testing.T) {
	t.Parallel()

	// Friday 2026-11-06 14:00 EST (19:00 UTC) -> idle day (24h window).
	friday := time.Date(2026, time.November, 6, 19, 0, 0, 0, time.UTC)
	// Tuesday 2026-11-10 14:00 EST (19:00 UTC) -> active day (6h window).
	tuesday := time.Date(2026, time.November, 10, 19, 0, 0, 0, time.UTC)
	// Sunday 2026-11-08 13:00 UTC -> active day (6h window).
	sunday := time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)

	regWeek := db.Week{ID: 1, Season: 2026, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 9}
	postWeek := db.Week{ID: 2, Season: 2026, SeasonType: nflverse.SeasonTypePostseason, WeekNum: 1}
	preWeek := db.Week{ID: 3, Season: 2026, SeasonType: 1, WeekNum: 1}

	scheduled := []db.Game{{ID: "g1", Kickoff: sunday, Status: db.GameScheduled}}
	allDone := []db.Game{{ID: "g1", Kickoff: sunday, Status: db.GameFinal}}

	tests := []struct {
		name  string
		last  time.Time
		now   time.Time
		week  db.Week
		games []db.Game
		want  bool
	}{
		{
			name: "never synced in regular season",
			now:  friday, week: regWeek, games: scheduled, want: true,
		},
		{
			name: "never synced in postseason",
			now:  friday, week: postWeek, games: scheduled, want: true,
		},
		{
			name: "skips preseason",
			now:  friday, week: preWeek, games: scheduled, want: false,
		},
		{
			name: "idle day fresh under 24h",
			last: friday.Add(-nflverseIdleAge + time.Minute),
			now:  friday, week: regWeek, games: scheduled, want: false,
		},
		{
			name: "idle day stale at 24h",
			last: friday.Add(-nflverseIdleAge),
			now:  friday, week: regWeek, games: scheduled, want: true,
		},
		{
			name: "active Tuesday fresh under 6h",
			last: tuesday.Add(-nflverseActiveAge + time.Minute),
			now:  tuesday, week: regWeek, games: scheduled, want: false,
		},
		{
			name: "active Tuesday stale at 6h",
			last: tuesday.Add(-nflverseActiveAge),
			now:  tuesday, week: regWeek, games: scheduled, want: true,
		},
		{
			name: "all final and synced more than 12h after latest kickoff",
			last: sunday.Add(13 * time.Hour),
			now:  tuesday, week: regWeek, games: allDone, want: false,
		},
		{
			name: "all final and synced before 12h post-kickoff still refreshes",
			last: sunday.Add(2 * time.Hour),
			now:  tuesday, week: regWeek, games: allDone, want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, nflverseStale(tt.last, tt.now, tt.week, tt.games))
		})
	}
}

func TestNFLverseFailureKeepsRowsAndBacksOff(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, game := weekTestStore(t, now)

	seeded := db.NFLverseTeamWeek{
		Season:     2026,
		SeasonType: nflverse.SeasonTypeRegular,
		WeekNum:    8,
		Team:       "MIA",
		OffPassEPA: 4.5,
		UpdatedAt:  now.Add(-48 * time.Hour),
	}
	_, err := store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{seeded})
	require.NoError(t, err)
	require.NoError(t, store.RecordSync(t.Context(), NFLverseSource(2026), now.Add(-48*time.Hour), nil))

	clock := &fakeClock{now: now}
	client := &fakeNFLverseClient{err: errors.New("github unavailable")}
	service := New(Deps{
		Store: store, NFLverse: client, Now: clock.Now, Logger: zerolog.Nop(),
	})

	src := service.nflverseSource(week, []db.Game{game}, now)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()

	// Seeded row and old sync_state remain intact.
	rows, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.InDelta(t, 4.5, rows[0].OffPassEPA, 1e-9)

	state, err := store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now.Add(-48*time.Hour), state.FetchedAt)
	assert.Equal(t, 1, client.calls)

	// Immediate retry is suppressed by failure backoff.
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, 1, client.calls)

	// After backoff expires, it retries.
	clock.Advance(failureBackoff)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, 2, client.calls)
}

func TestNFLverseEndToEndWithSandboxFixtures(t *testing.T) {
	t.Parallel()

	registry, err := sandbox.Week9(os.DirFS("../.."))
	require.NoError(t, err)

	transport := sandbox.NewTransport(registry, sandbox.Morning)
	httpClient := &http.Client{Transport: transport}

	now := sandbox.MorningTime()
	store, week, _ := weekTestStore(t, now)
	service := New(Deps{
		Store:    store,
		NFLverse: nflverse.NewClient("", httpClient),
		Now:      func() time.Time { return now },
		Logger:   zerolog.Nop(),
	})

	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)

	teamRows, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	assert.NotEmpty(t, teamRows)

	playerRows, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	assert.NotEmpty(t, playerRows)

	state, err := store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now, state.FetchedAt)
}

func TestSyncNFLverseFFOpportunityFailsSoftAndKeepsCarryShareCPOE(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, _ := weekTestStore(t, now)
	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{GSISID: "00-0036442", PFRID: "BurrJo01", ESPNID: "3915511", DisplayName: "Joe Burrow", Position: "QB"},
			{GSISID: "00-0038389", PFRID: "AbanIs00", ESPNID: "4429202", DisplayName: "Chase Brown", Position: "RB"},
		},
		teamStats: []nflverse.TeamWeek{
			{Season: 2026, SeasonType: nflverse.SeasonTypeRegular, Week: 8, Team: "CIN", Attempts: 35, Carries: 25},
		},
		playerStats: []nflverse.PlayerWeek{
			{
				PlayerID:     "00-0036442",
				PlayerName:   "Joe Burrow",
				Position:     "QB",
				Team:         "CIN",
				Opponent:     "BAL",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         8,
				Attempts:     35,
				PassingYards: 310,
				PassingTDs:   3,
				PassingCPOE:  6.4,
				Carries:      3,
			},
			{
				PlayerID:     "00-0038389",
				PlayerName:   "Chase Brown",
				Position:     "RB",
				Team:         "CIN",
				Opponent:     "BAL",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         8,
				Carries:      15,
				RushingYards: 78,
			},
		},
		oppErr: errors.New("ffopportunity 404"),
	}

	service := New(Deps{
		Store:    store,
		NFLverse: client,
		Logger:   zerolog.Nop(),
	})

	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)

	playerRows, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 2)

	byID := map[string]db.NFLversePlayerWeek{}
	for _, r := range playerRows {
		byID[r.ESPNID] = r
	}
	assert.InDelta(t, 6.4, byID["3915511"].CPOE, 1e-9)
	assert.InDelta(t, 3.0/25.0, byID["3915511"].CarryShare, 1e-9)
	assert.Zero(t, byID["3915511"].ExpPassYds)
	assert.Zero(t, byID["3915511"].ExpPassInts)

	assert.InDelta(t, 15.0/25.0, byID["4429202"].CarryShare, 1e-9)
	assert.Zero(t, byID["4429202"].ExpRushYds)

	state, err := store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now, state.FetchedAt)

	// Once the feed recovers, expected-opportunity values persist.
	client.oppErr = nil
	client.opportunities = []nflverse.PlayerOpportunity{
		{
			PlayerID:    "00-0036442",
			PlayerName:  "Joe Burrow",
			Position:    "QB",
			Team:        "CIN",
			Season:      2026,
			SeasonType:  nflverse.SeasonTypeRegular,
			Week:        8,
			ExpPassYds:  285.5,
			ExpPassTDs:  2.1,
			ExpPassInts: 0.85,
		},
		{
			PlayerID:   "00-0038389",
			PlayerName: "Chase Brown",
			Position:   "RB",
			Team:       "CIN",
			Season:     2026,
			SeasonType: nflverse.SeasonTypeRegular,
			Week:       8,
			ExpRushYds: 72.5,
		},
	}
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, changed)

	playerRows, err = store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 2)
	byID = map[string]db.NFLversePlayerWeek{}
	for _, r := range playerRows {
		byID[r.ESPNID] = r
	}
	assert.InDelta(t, 285.5, byID["3915511"].ExpPassYds, 1e-9)
	assert.InDelta(t, 2.1, byID["3915511"].ExpPassTDs, 1e-9)
	assert.InDelta(t, 0.85, byID["3915511"].ExpPassInts, 1e-9)
	assert.InDelta(t, 72.5, byID["4429202"].ExpRushYds, 1e-9)

	// A later feed failure preserves the stored values instead of erasing them.
	client.oppErr = errors.New("ffopportunity 500")
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(2*time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)

	playerRows, err = store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 2)
	byID = map[string]db.NFLversePlayerWeek{}
	for _, r := range playerRows {
		byID[r.ESPNID] = r
	}
	assert.InDelta(t, 285.5, byID["3915511"].ExpPassYds, 1e-9)
	assert.InDelta(t, 2.1, byID["3915511"].ExpPassTDs, 1e-9)
	assert.InDelta(t, 0.85, byID["3915511"].ExpPassInts, 1e-9)
	assert.InDelta(t, 72.5, byID["4429202"].ExpRushYds, 1e-9)
	assert.InDelta(t, 6.4, byID["3915511"].CPOE, 1e-9)
	assert.InDelta(t, 3.0/25.0, byID["3915511"].CarryShare, 1e-9)

	state, err = store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now.Add(2*time.Hour), state.FetchedAt)
}

func TestSyncNFLverseWritesAdvancedStatsAndMergesNGS(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, _ := weekTestStore(t, now)
	ptr := func(v float64) *float64 { return &v }

	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{GSISID: "00-0036442", PFRID: "BurrJo01", ESPNID: "3915511", DisplayName: "Joe Burrow", Position: "QB"},
			{GSISID: "00-0036900", PFRID: "ChasJa00", ESPNID: "4362628", DisplayName: "Ja'Marr Chase", Position: "WR"},
			{GSISID: "00-0038389", PFRID: "BrowCh00", ESPNID: "4429202", DisplayName: "Chase Brown", Position: "RB"},
			{
				GSISID:      "00-0033068",
				PFRID:       "HendTr00",
				ESPNID:      "3116165",
				DisplayName: "Trey Hendrickson",
				Position:    "DE",
			},
		},
		teamStats: []nflverse.TeamWeek{{
			Season:        2026,
			SeasonType:    nflverse.SeasonTypeRegular,
			Week:          9,
			Team:          "CIN",
			Opponent:      "BAL",
			Attempts:      36,
			Carries:       24,
			SacksSuffered: 2,
			DefSacks:      3.5,
			DefQBHits:     8,
		}},
		playerStats: []nflverse.PlayerWeek{
			{
				PlayerID:             "00-0036442",
				PlayerName:           "Joe Burrow",
				Position:             "QB",
				Team:                 "CIN",
				Opponent:             "BAL",
				Season:               2026,
				SeasonType:           nflverse.SeasonTypeRegular,
				Week:                 9,
				Attempts:             36,
				PassingYards:         310,
				PassingAirYards:      245,
				PassingYAC:           130,
				PassingInterceptions: 1,
				SacksSuffered:        2,
				Passing20:            3,
			},
			{
				PlayerID:          "00-0036900",
				PlayerName:        "Ja'Marr Chase",
				Position:          "WR",
				Team:              "CIN",
				Opponent:          "BAL",
				Season:            2026,
				SeasonType:        nflverse.SeasonTypeRegular,
				Week:              9,
				ReceivingAirYards: 130,
				ReceivingYAC:      42,
				Receiving20:       2,
				Receiving40:       1,
			},
			{
				PlayerID:     "00-0038389",
				PlayerName:   "Chase Brown",
				Position:     "RB",
				Team:         "CIN",
				Opponent:     "BAL",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         9,
				Carries:      18,
				RushingYards: 84,
				Rushing20:    1,
			},
		},
		snapCounts: []nflverse.SnapCount{{
			PFRPlayerID:  "HendTr00",
			Player:       "Trey Hendrickson",
			Team:         "CIN",
			Season:       2026,
			SeasonType:   nflverse.SeasonTypeRegular,
			Week:         9,
			OffenseSnaps: 0,
			OffensePct:   0,
			DefenseSnaps: 42,
			DefensePct:   0.78,
		}},
		opportunities: []nflverse.PlayerOpportunity{{
			PlayerID:    "00-0036442",
			PlayerName:  "Joe Burrow",
			Position:    "QB",
			Team:        "CIN",
			Season:      2026,
			SeasonType:  nflverse.SeasonTypeRegular,
			Week:        9,
			ExpPassInts: 0.85,
		}},
		ngsPassing: []nflverse.NGSPassing{
			{
				PlayerID:            "00-0036442",
				Season:              2026,
				SeasonType:          nflverse.SeasonTypeRegular,
				Week:                9,
				AvgTimeToThrow:      ptr(2.65),
				Aggressiveness:      ptr(14.5),
				AvgIntendedAirYards: ptr(8.2),
			},
			// Unmatched and off-week rows fail soft.
			{
				PlayerID:       "00-9999999",
				Season:         2026,
				SeasonType:     nflverse.SeasonTypeRegular,
				Week:           9,
				AvgTimeToThrow: ptr(3.1),
			},
			{
				PlayerID:       "00-0036442",
				Season:         2026,
				SeasonType:     nflverse.SeasonTypeRegular,
				Week:           8,
				AvgTimeToThrow: ptr(2.4),
			},
		},
		ngsRushing: []nflverse.NGSRushing{{
			PlayerID:      "00-0038389",
			Season:        2026,
			SeasonType:    nflverse.SeasonTypeRegular,
			Week:          9,
			StackedBoxPct: ptr(23.5),
			RYOEPerAtt:    ptr(-0.4),
			Efficiency:    ptr(4.1),
		}},
		ngsReceiving: []nflverse.NGSReceiving{{
			PlayerID:      "00-0036900",
			Season:        2026,
			SeasonType:    nflverse.SeasonTypeRegular,
			Week:          9,
			AvgCushion:    ptr(5.4),
			AvgSeparation: ptr(3.1),
			YACAboveExp:   ptr(1.2),
		}},
	}

	service := New(Deps{Store: store, NFLverse: client, Logger: zerolog.Nop()})
	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)

	teamRows, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, teamRows, 1)
	assert.Equal(t, 2, teamRows[0].SacksSuffered)
	assert.InDelta(t, 3.5, teamRows[0].DefSacks, 1e-9)
	assert.Equal(t, 8, teamRows[0].DefQBHits)

	playerRows, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 4)
	byID := map[string]db.NFLversePlayerWeek{}
	for _, row := range playerRows {
		byID[row.ESPNID] = row
	}

	burrow := byID["3915511"]
	assert.Equal(t, 245, burrow.PassAirYards)
	assert.Equal(t, 130, burrow.PassYAC)
	assert.Equal(t, 1, burrow.PassInts)
	assert.Equal(t, 2, burrow.SacksSuffered)
	assert.Equal(t, 3, burrow.Pass20)
	assert.InDelta(t, 0.85, burrow.ExpPassInts, 1e-9)
	require.NotNil(t, burrow.NGSTimeToThrow)
	require.NotNil(t, burrow.NGSAggressiveness)
	require.NotNil(t, burrow.NGSIntendedAirYards)
	assert.InDelta(t, 2.65, *burrow.NGSTimeToThrow, 1e-9)
	assert.InDelta(t, 14.5, *burrow.NGSAggressiveness, 1e-9)
	assert.InDelta(t, 8.2, *burrow.NGSIntendedAirYards, 1e-9)

	chase := byID["4362628"]
	assert.Equal(t, 130, chase.RecAirYards)
	assert.Equal(t, 42, chase.RecYAC)
	assert.Equal(t, 2, chase.Rec20)
	assert.Equal(t, 1, chase.Rec40)
	require.NotNil(t, chase.NGSAvgSeparation)
	require.NotNil(t, chase.NGSAvgCushion)
	require.NotNil(t, chase.NGSYACAboveExp)
	assert.InDelta(t, 3.1, *chase.NGSAvgSeparation, 1e-9)
	assert.InDelta(t, 5.4, *chase.NGSAvgCushion, 1e-9)
	assert.InDelta(t, 1.2, *chase.NGSYACAboveExp, 1e-9)
	assert.Nil(t, chase.NGSTimeToThrow)

	brown := byID["4429202"]
	assert.Equal(t, 1, brown.Rush20)
	require.NotNil(t, brown.NGSStackedBoxPct)
	require.NotNil(t, brown.NGSRYOEPerAtt)
	require.NotNil(t, brown.NGSRushEfficiency)
	assert.InDelta(t, 23.5, *brown.NGSStackedBoxPct, 1e-9)
	assert.InDelta(t, -0.4, *brown.NGSRYOEPerAtt, 1e-9)
	assert.InDelta(t, 4.1, *brown.NGSRushEfficiency, 1e-9)

	defender := byID["3116165"]
	assert.Equal(t, 42, defender.DefenseSnaps)
	assert.InDelta(t, 0.78, defender.DefensePct, 1e-9)
	assert.Nil(t, defender.NGSStackedBoxPct)
}

func TestSyncNFLverseNGSFailsSoft(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store, week, _ := weekTestStore(t, now)
	ptr := func(v float64) *float64 { return &v }
	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{GSISID: "00-0036442", PFRID: "BurrJo01", ESPNID: "3915511", DisplayName: "Joe Burrow", Position: "QB"},
			{GSISID: "00-0036900", PFRID: "ChasJa00", ESPNID: "4362628", DisplayName: "Ja'Marr Chase", Position: "WR"},
			{GSISID: "00-0038389", PFRID: "BrowCh00", ESPNID: "4429202", DisplayName: "Chase Brown", Position: "RB"},
		},
		playerStats: []nflverse.PlayerWeek{
			{
				PlayerID:        "00-0036442",
				PlayerName:      "Joe Burrow",
				Position:        "QB",
				Team:            "CIN",
				Opponent:        "BAL",
				Season:          2026,
				SeasonType:      nflverse.SeasonTypeRegular,
				Week:            9,
				Attempts:        36,
				PassingYards:    310,
				PassingAirYards: 245,
			},
			{
				PlayerID:          "00-0036900",
				PlayerName:        "Ja'Marr Chase",
				Position:          "WR",
				Team:              "CIN",
				Opponent:          "BAL",
				Season:            2026,
				SeasonType:        nflverse.SeasonTypeRegular,
				Week:              9,
				Targets:           11,
				Receptions:        9,
				ReceivingYards:    142,
				ReceivingAirYards: 130,
			},
			{
				PlayerID:     "00-0038389",
				PlayerName:   "Chase Brown",
				Position:     "RB",
				Team:         "CIN",
				Opponent:     "BAL",
				Season:       2026,
				SeasonType:   nflverse.SeasonTypeRegular,
				Week:         9,
				Carries:      18,
				RushingYards: 84,
			},
		},
		ngsPassErr: errors.New("ngs passing 500"),
		ngsRushErr: errors.New("ngs rushing 404"),
		ngsRecvErr: errors.New("ngs receiving bad csv"),
	}

	service := New(Deps{Store: store, NFLverse: client, Logger: zerolog.Nop()})
	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)

	playerRows, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 3)
	byID := map[string]db.NFLversePlayerWeek{}
	for _, row := range playerRows {
		byID[row.ESPNID] = row
	}
	assert.Equal(t, 245, byID["3915511"].PassAirYards)
	assert.Nil(t, byID["3915511"].NGSTimeToThrow)
	assert.Nil(t, byID["4429202"].NGSStackedBoxPct)
	assert.Nil(t, byID["4362628"].NGSAvgSeparation)

	state, err := store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now, state.FetchedAt)

	// Once the feeds recover, NGS values persist.
	client.ngsPassErr = nil
	client.ngsRushErr = nil
	client.ngsRecvErr = nil
	client.ngsPassing = []nflverse.NGSPassing{{
		PlayerID:            "00-0036442",
		Season:              2026,
		SeasonType:          nflverse.SeasonTypeRegular,
		Week:                9,
		AvgTimeToThrow:      ptr(2.65),
		Aggressiveness:      ptr(14.5),
		AvgIntendedAirYards: ptr(8.2),
	}}
	client.ngsRushing = []nflverse.NGSRushing{{
		PlayerID:      "00-0038389",
		Season:        2026,
		SeasonType:    nflverse.SeasonTypeRegular,
		Week:          9,
		StackedBoxPct: ptr(23.5),
		RYOEPerAtt:    ptr(-0.4),
		Efficiency:    ptr(4.1),
	}}
	client.ngsReceiving = []nflverse.NGSReceiving{{
		PlayerID:      "00-0036900",
		Season:        2026,
		SeasonType:    nflverse.SeasonTypeRegular,
		Week:          9,
		AvgCushion:    ptr(5.4),
		AvgSeparation: ptr(3.1),
		YACAboveExp:   ptr(1.2),
	}}

	changed, err = service.syncNFLverse(t.Context(), week, now.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, changed)

	playerRows, err = store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 3)
	byID = map[string]db.NFLversePlayerWeek{}
	for _, row := range playerRows {
		byID[row.ESPNID] = row
	}
	require.NotNil(t, byID["3915511"].NGSTimeToThrow)
	assert.InDelta(t, 2.65, *byID["3915511"].NGSTimeToThrow, 1e-9)
	require.NotNil(t, byID["4429202"].NGSStackedBoxPct)
	assert.InDelta(t, 23.5, *byID["4429202"].NGSStackedBoxPct, 1e-9)
	require.NotNil(t, byID["4362628"].NGSAvgSeparation)
	assert.InDelta(t, 3.1, *byID["4362628"].NGSAvgSeparation, 1e-9)

	// A later feed failure preserves the stored NGS values instead of erasing them.
	client.ngsPassErr = errors.New("ngs passing 503")
	client.ngsRushErr = errors.New("ngs rushing timeout")
	client.ngsRecvErr = errors.New("ngs receiving 502")
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(2*time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)

	playerRows, err = store.NFLversePlayerWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	require.Len(t, playerRows, 3)
	byID = map[string]db.NFLversePlayerWeek{}
	for _, row := range playerRows {
		byID[row.ESPNID] = row
	}
	require.NotNil(t, byID["3915511"].NGSTimeToThrow)
	require.NotNil(t, byID["3915511"].NGSAggressiveness)
	require.NotNil(t, byID["3915511"].NGSIntendedAirYards)
	assert.InDelta(t, 2.65, *byID["3915511"].NGSTimeToThrow, 1e-9)
	assert.InDelta(t, 14.5, *byID["3915511"].NGSAggressiveness, 1e-9)
	assert.InDelta(t, 8.2, *byID["3915511"].NGSIntendedAirYards, 1e-9)
	require.NotNil(t, byID["4429202"].NGSStackedBoxPct)
	assert.InDelta(t, 23.5, *byID["4429202"].NGSStackedBoxPct, 1e-9)
	require.NotNil(t, byID["4362628"].NGSAvgSeparation)
	assert.InDelta(t, 3.1, *byID["4362628"].NGSAvgSeparation, 1e-9)

	state, err = store.SyncState(t.Context(), NFLverseSource(2026))
	require.NoError(t, err)
	assert.Equal(t, now.Add(2*time.Hour), state.FetchedAt)
}

func TestSyncNFLverseUpsertsAliasesAndReconcilesProps(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 13, 0, 0, 0, time.UTC)
	store := openTestStore(t)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 10)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), db.Game{
		ID:        "2026-w10-nyg-wsh",
		WeekID:    week.ID,
		HomeTeam:  "WSH",
		AwayTeam:  "NYG",
		Kickoff:   now.Add(2 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "4360635",
			Team:       "WSH",
			ESPNTeamID: "28",
			FullName:   "Chig Okonkwo",
			Position:   "TE",
			UpdatedAt:  now,
		},
	}))

	line := 32.5
	_, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Chigoziem Okonkwo",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	publisher := &recordingPublisher{}
	client := &fakeNFLverseClient{
		players: []nflverse.Player{
			{
				GSISID:          "00-0037272",
				PFRID:           "OkonCh00",
				ESPNID:          "4360635",
				DisplayName:     "Chig Okonkwo",
				FirstName:       "Chigoziem",
				CommonFirstName: "Chig",
				FootballName:    "Chigoziem",
				LastName:        "Okonkwo",
				LatestTeam:      "WSH",
				Position:        "TE",
			},
		},
	}

	service := New(Deps{
		Store:     store,
		NFLverse:  client,
		Publisher: publisher,
		Logger:    zerolog.Nop(),
	})

	changed, err := service.syncNFLverse(t.Context(), week, now)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, []string{fmt.Sprintf("week:%d", week.ID)}, publisher.seen())

	aliases, err := store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"4360635"})
	require.NoError(t, err)
	assert.Equal(t, []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: now},
		{ESPNID: "4360635", NormName: "chigoziem okonkwo", UpdatedAt: now},
	}, aliases)

	odds, err := store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, odds, 1)
	assert.Equal(t, "Chig Okonkwo", odds[0].PlayerName)
	assert.Equal(t, "WSH", odds[0].Team)

	matches, err := store.PlayerMatchesForTeams(t.Context(), []string{"WSH"})
	require.NoError(t, err)
	assert.Contains(t, matches, db.PlayerMatch{
		OddsName:      "chigoziem okonkwo",
		Team:          "WSH",
		ESPNAthleteID: "4360635",
		Manual:        false,
	})

	// Second sync with unchanged players skips backfill and reports no changes.
	changed, err = service.syncNFLverse(t.Context(), week, now.Add(6*time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Len(t, publisher.seen(), 1)
}
