package oddsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

func seedTestGame(t *testing.T, store *db.Store, kickoff time.Time, eventID *string) db.Game {
	t.Helper()
	ctx := context.Background()
	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	if err != nil {
		t.Fatalf("UpsertWeek: %v", err)
	}
	game, err := store.UpsertGame(ctx, db.Game{
		ID:          "401772001",
		WeekID:      week.ID,
		HomeTeam:    "PHI",
		AwayTeam:    "DAL",
		HomeName:    "Philadelphia Eagles",
		AwayName:    "Dallas Cowboys",
		HomeESPNID:  "21",
		AwayESPNID:  "6",
		Kickoff:     kickoff,
		Status:      db.GameScheduled,
		OddsEventID: eventID,
		UpdatedAt:   kickoff.Add(-48 * time.Hour),
	})
	if err != nil {
		t.Fatalf("UpsertGame: %v", err)
	}
	if eventID != nil {
		if _, err := store.SetGameOddsEvent(ctx, game.ID, *eventID); err != nil {
			t.Fatalf("SetGameOddsEvent: %v", err)
		}
		game, err = store.GameByID(ctx, game.ID)
		if err != nil {
			t.Fatalf("GameByID: %v", err)
		}
	}
	return game
}

func testEvent(id string, kickoff time.Time) odds.Event {
	return odds.Event{
		ID:           id,
		HomeTeam:     "Philadelphia Eagles",
		AwayTeam:     "Dallas Cowboys",
		CommenceTime: kickoff,
	}
}

func testLine(eventID, book, link, sid string, line float64, price int) odds.Line {
	return odds.Line{
		EventID:    eventID,
		Book:       book,
		MarketType: odds.MarketSpread,
		Team:       "Philadelphia Eagles",
		Side:       "Philadelphia Eagles",
		Line:       &line,
		Price:      price,
		Link:       link,
		Sid:        sid,
	}
}

func assertArchiveKey(ctx context.Context, t *testing.T) {
	t.Helper()
	got, ok := archive.KeyFrom(ctx)
	if !ok || got != TheOddsAPISource {
		t.Errorf("archive key = (%q, %v), want (%q, true)", got, ok, TheOddsAPISource)
	}
}

func TestCoordinatorCapabilities(t *testing.T) {
	t.Parallel()
	var nilCoord *Coordinator
	if nilCoord.HasLinesProvider() || nilCoord.HasPropsProvider() || nilCoord.HasFallback() {
		t.Fatal("nil coordinator reported providers")
	}

	prim := &MemoryProvider{}
	fall := &MemoryProvider{}

	cEmpty := New(Config{})
	if cEmpty.HasLinesProvider() || cEmpty.HasPropsProvider() || cEmpty.HasFallback() {
		t.Fatal("empty coordinator reported providers")
	}

	cPrim := New(Config{Primary: prim})
	if !cPrim.HasLinesProvider() || !cPrim.HasPropsProvider() || cPrim.HasFallback() {
		t.Fatal("primary-only coordinator capabilities mismatch")
	}

	cFall := New(Config{Fallback: fall})
	if !cFall.HasLinesProvider() || !cFall.HasPropsProvider() || !cFall.HasFallback() {
		t.Fatal("fallback-only coordinator capabilities mismatch")
	}
}

func TestSyncWeekLinesPrimarySuccessSkipsFallback(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	game := seedTestGame(t, store, kickoff, nil)

	prim := &MemoryProvider{
		EventsData: []odds.Event{testEvent("parlay-evt", kickoff)},
		LinesData: []odds.Line{
			testLine("parlay-evt", "fanduel", "https://fd/42.1", "s1", -3.5, -110),
		},
		Credits: odds.Credits{Remaining: LinesFloor},
	}
	fall := &MemoryProvider{
		EventsData: []odds.Event{testEvent("toa-evt", kickoff)},
		Credits:    odds.Credits{Remaining: 200},
	}
	coord := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})

	changed, err := coord.SyncWeekLines(ctx, []db.Game{game}, now)
	if err != nil {
		t.Fatalf("SyncWeekLines: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	if !slices.Equal(prim.Calls, []string{"Events", "Lines"}) {
		t.Fatalf("primary calls = %v, want [Events Lines]", prim.Calls)
	}
	if len(fall.Calls) != 0 {
		t.Fatalf("fallback calls = %v, want none", fall.Calls)
	}

	state, err := store.SyncState(ctx, OddsLinesSource)
	if err != nil {
		t.Fatalf("SyncState(lines): %v", err)
	}
	if state.OddsCreditsRemaining == nil || *state.OddsCreditsRemaining != LinesFloor {
		t.Fatalf("credits = %v, want %d", state.OddsCreditsRemaining, LinesFloor)
	}
	if _, err := store.SyncState(ctx, OddsLinesEnrichSource); !errors.Is(err, db.ErrSyncStateNotFound) {
		t.Fatalf("expected no %s entry, got %v", OddsLinesEnrichSource, err)
	}

	storedGame, err := store.GameByID(ctx, game.ID)
	if err != nil {
		t.Fatalf("GameByID: %v", err)
	}
	if storedGame.OddsEventID == nil || *storedGame.OddsEventID != "parlay-evt" {
		t.Fatalf("OddsEventID = %v, want parlay-evt", storedGame.OddsEventID)
	}
}

func TestSyncWeekLinesFloorAndFallbackTriggers(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name            string
		setupPrimary    func(kickoff time.Time) *MemoryProvider
		fallbackCredits int
		wantPrimCalls   []string
		wantFallCalls   []string
		wantEnrichState bool
		wantErr         error
	}{
		{
			name: "primary below LinesFloor falls back",
			setupPrimary: func(kickoff time.Time) *MemoryProvider {
				return &MemoryProvider{
					EventsData: []odds.Event{testEvent("parlay-evt", kickoff)},
					Credits:    odds.Credits{Remaining: LinesFloor - 1},
				}
			},
			fallbackCredits: FallbackFloor,
			wantPrimCalls:   []string{"Events"},
			wantFallCalls:   []string{"Events", "Lines"},
			wantEnrichState: true,
		},
		{
			name: "primary ErrNoAPIKey treated as disabled and falls back",
			setupPrimary: func(time.Time) *MemoryProvider {
				return &MemoryProvider{EventsErr: odds.ErrNoAPIKey}
			},
			fallbackCredits: FallbackFloor,
			wantPrimCalls:   []string{"Events"},
			wantFallCalls:   []string{"Events", "Lines"},
			wantEnrichState: true,
		},
		{
			name: "primary error falls back",
			setupPrimary: func(time.Time) *MemoryProvider {
				return &MemoryProvider{EventsErr: errors.New("boom")}
			},
			fallbackCredits: FallbackFloor,
			wantPrimCalls:   []string{"Events"},
			wantFallCalls:   []string{"Events", "Lines"},
			wantEnrichState: true,
		},
		{
			name: "primary zero rows falls back",
			setupPrimary: func(kickoff time.Time) *MemoryProvider {
				return &MemoryProvider{
					EventsData: []odds.Event{testEvent("parlay-evt", kickoff)},
					Credits:    odds.Credits{Remaining: 200},
				}
			},
			fallbackCredits: FallbackFloor,
			wantPrimCalls:   []string{"Events", "Lines"},
			wantFallCalls:   []string{"Events", "Lines"},
			wantEnrichState: true,
		},
		{
			name: "fallback below FallbackFloor skips Lines",
			setupPrimary: func(kickoff time.Time) *MemoryProvider {
				return &MemoryProvider{
					EventsData: []odds.Event{testEvent("parlay-evt", kickoff)},
					Credits:    odds.Credits{Remaining: LinesFloor - 1},
				}
			},
			fallbackCredits: FallbackFloor - 1,
			wantPrimCalls:   []string{"Events"},
			wantFallCalls:   []string{"Events"},
			wantEnrichState: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, _ := dbtest.OpenStore(t)
			ctx := context.Background()
			now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
			kickoff := now.Add(6 * time.Hour)
			game := seedTestGame(t, store, kickoff, nil)

			prim := tc.setupPrimary(kickoff)
			var fallCtxKeys []string
			fall := &MemoryProvider{
				OnEvents: func(ctx context.Context) ([]odds.Event, odds.Credits, error) {
					key, _ := archive.KeyFrom(ctx)
					fallCtxKeys = append(fallCtxKeys, key)
					return []odds.Event{testEvent("toa-evt", kickoff)}, odds.Credits{Remaining: tc.fallbackCredits}, nil
				},
				OnLines: func(ctx context.Context) ([]odds.Line, odds.Credits, error) {
					key, _ := archive.KeyFrom(ctx)
					fallCtxKeys = append(fallCtxKeys, key)
					return []odds.Line{
						testLine("toa-evt", "draftkings", "https://dk/1", "dk-s1", -3.0, -110),
					}, odds.Credits{Remaining: tc.fallbackCredits - 1}, nil
				},
			}
			coord := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})

			_, err := coord.SyncWeekLines(ctx, []db.Game{game}, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if !slices.Equal(prim.Calls, tc.wantPrimCalls) {
				t.Fatalf("primary calls = %v, want %v", prim.Calls, tc.wantPrimCalls)
			}
			if !slices.Equal(fall.Calls, tc.wantFallCalls) {
				t.Fatalf("fallback calls = %v, want %v", fall.Calls, tc.wantFallCalls)
			}
			for _, key := range fallCtxKeys {
				if key != TheOddsAPISource {
					t.Errorf("fallback archive key = %q, want %q", key, TheOddsAPISource)
				}
			}

			_, enrichErr := store.SyncState(ctx, OddsLinesEnrichSource)
			hasEnrich := enrichErr == nil
			if hasEnrich != tc.wantEnrichState {
				t.Fatalf(
					"OddsLinesEnrichSource present = %v (err=%v), want %v",
					hasEnrich,
					enrichErr,
					tc.wantEnrichState,
				)
			}

			toaState, err := store.SyncState(ctx, TheOddsAPISource)
			if err != nil {
				t.Fatalf("SyncState(%s): %v", TheOddsAPISource, err)
			}
			if toaState.OddsCreditsRemaining == nil {
				t.Fatalf("expected %s credits recorded", TheOddsAPISource)
			}
		})
	}
}

func TestSyncWeekLinesPreservesOddsEventIDAndErrors(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	existingEventID := "parlay-existing"
	game := seedTestGame(t, store, kickoff, &existingEventID)

	prim := &MemoryProvider{EventsErr: errors.New("primary down")}
	fall := &MemoryProvider{
		EventsData: []odds.Event{testEvent("toa-evt", kickoff)},
		LinesData:  []odds.Line{testLine("toa-evt", "draftkings", "https://dk/1", "s1", -3.0, -110)},
		Credits:    odds.Credits{Remaining: FallbackFloor},
	}
	coord := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})

	if _, err := coord.SyncWeekLines(ctx, []db.Game{game}, now); err != nil {
		t.Fatalf("SyncWeekLines: %v", err)
	}
	storedGame, err := store.GameByID(ctx, game.ID)
	if err != nil {
		t.Fatalf("GameByID: %v", err)
	}
	if storedGame.OddsEventID == nil || *storedGame.OddsEventID != existingEventID {
		t.Fatalf("OddsEventID = %v, want preserved %q", storedGame.OddsEventID, existingEventID)
	}

	// Both disabled returns ErrNoAPIKey.
	disabledCoord := New(Config{
		Store:    store,
		Primary:  &MemoryProvider{EventsErr: odds.ErrNoAPIKey},
		Fallback: &MemoryProvider{EventsErr: odds.ErrNoAPIKey},
		Logger:   zerolog.Nop(),
	})
	if _, err := disabledCoord.SyncWeekLines(ctx, []db.Game{game}, now); !errors.Is(err, odds.ErrNoAPIKey) {
		t.Fatalf("disabled err = %v, want ErrNoAPIKey", err)
	}

	// Both failing returns joined error.
	errA, errB := errors.New("err-a"), errors.New("err-b")
	failingCoord := New(Config{
		Store:    store,
		Primary:  &MemoryProvider{EventsErr: errA},
		Fallback: &MemoryProvider{EventsErr: errB},
		Logger:   zerolog.Nop(),
	})
	if _, err := failingCoord.SyncWeekLines(ctx, []db.Game{game}, now); !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("failing err = %v, want joined errA and errB", err)
	}

	// Started games are skipped without calling providers.
	primIdle := &MemoryProvider{}
	startedCoord := New(Config{Store: store, Primary: primIdle, Logger: zerolog.Nop()})
	changed, err := startedCoord.SyncWeekLines(ctx, []db.Game{game}, kickoff)
	if err != nil || changed || len(primIdle.Calls) != 0 {
		t.Fatalf("started game = (changed=%v, err=%v, calls=%v)", changed, err, primIdle.Calls)
	}
}

func TestSyncGamePropsReusesCachedEventIDAndEnforcesFloors(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	eventID := "parlay-evt"
	game := seedTestGame(t, store, kickoff, &eventID)

	credits := PropsFloor
	if err := store.RecordSync(ctx, OddsLinesSource, now.Add(-time.Hour), &credits); err != nil {
		t.Fatalf("RecordSync: %v", err)
	}

	prim := &MemoryProvider{
		PropsByEvent: map[string][]odds.Prop{
			eventID: {
				{Book: "draftkings", MarketType: odds.MarketTeamTotal, Team: "PHI Eagles", Side: "over", Price: -110},
			},
		},
		Credits: odds.Credits{Remaining: PropsFloor - 5},
	}
	fall := &MemoryProvider{}
	coord := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})

	changed, err := coord.SyncGameProps(ctx, game, now)
	if err != nil {
		t.Fatalf("SyncGameProps: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	if !slices.Equal(prim.Calls, []string{"Props"}) {
		t.Fatalf("primary calls = %v, want [Props] (reusing cached event ID & credits)", prim.Calls)
	}
	if len(fall.Calls) != 0 {
		t.Fatalf("fallback calls = %v, want none", fall.Calls)
	}
	if _, err := store.SyncState(ctx, OddsPropsSource(game.ID)); err != nil {
		t.Fatalf("expected %s recorded: %v", OddsPropsSource(game.ID), err)
	}
	if _, err := store.SyncState(ctx, OddsPropsEnrichSource(game.ID)); !errors.Is(err, db.ErrSyncStateNotFound) {
		t.Fatalf("expected no %s recorded: %v", OddsPropsEnrichSource(game.ID), err)
	}

	// Below PropsFloor triggers fallback with TheOddsAPISource archive key.
	lowCredits := PropsFloor - 1
	if err := store.RecordSync(ctx, OddsLinesSource, now, &lowCredits); err != nil {
		t.Fatalf("RecordSync low: %v", err)
	}
	primLow := &MemoryProvider{}
	fallOK := &MemoryProvider{
		OnEvents: func(ctx context.Context) ([]odds.Event, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			return []odds.Event{testEvent("toa-evt", kickoff)}, odds.Credits{Remaining: FallbackFloor}, nil
		},
		OnEventProps: func(ctx context.Context, _ string) ([]odds.Prop, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			return []odds.Prop{
				{Book: "fanduel", MarketType: odds.MarketTeamTotal, Team: "DAL Cowboys", Side: "over", Price: -105},
			}, odds.Credits{Remaining: FallbackFloor - 1}, nil
		},
	}
	coordLow := New(Config{Store: store, Primary: primLow, Fallback: fallOK, Logger: zerolog.Nop()})
	changed, err = coordLow.SyncGameProps(ctx, game, now)
	if err != nil {
		t.Fatalf("SyncGameProps fallback: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true from fallback")
	}
	if len(primLow.Calls) != 0 {
		t.Fatalf("expected no primary calls below PropsFloor, got %v", primLow.Calls)
	}
	if !slices.Equal(fallOK.Calls, []string{"Events", "EventProps"}) {
		t.Fatalf("fallback calls = %v, want [Events EventProps]", fallOK.Calls)
	}
	if _, err := store.SyncState(ctx, OddsPropsEnrichSource(game.ID)); err != nil {
		t.Fatalf("expected %s recorded after fallback: %v", OddsPropsEnrichSource(game.ID), err)
	}

	// Started game is a no-op.
	primIdle := &MemoryProvider{}
	coordStarted := New(Config{Store: store, Primary: primIdle, Logger: zerolog.Nop()})
	if changed, err := coordStarted.SyncGameProps(
		ctx,
		game,
		kickoff,
	); err != nil || changed ||
		len(primIdle.Calls) != 0 {
		t.Fatalf("started game = (changed=%v, err=%v, calls=%v)", changed, err, primIdle.Calls)
	}
}

func TestPrefillGamePropsIsParlayOnly(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 10, 0, 0, 0, time.UTC)
	kickoff := now.Add(10 * time.Hour)
	eventID := "parlay-evt"
	game := seedTestGame(t, store, kickoff, &eventID)

	// Below PropsFloor: never calls fallback.
	lowCredits := PropsFloor - 1
	if err := store.RecordSync(ctx, OddsLinesSource, now.Add(-time.Hour), &lowCredits); err != nil {
		t.Fatalf("RecordSync: %v", err)
	}
	fall := &MemoryProvider{}
	coord := New(Config{Store: store, Primary: &MemoryProvider{}, Fallback: fall, Logger: zerolog.Nop()})
	bought, changed, err := coord.PrefillGameProps(ctx, game, now)
	if err != nil || bought || changed {
		t.Fatalf("below floor prefill = (bought=%v, changed=%v, err=%v)", bought, changed, err)
	}
	if len(fall.Calls) != 0 {
		t.Fatalf("fallback called during prefill: %v", fall.Calls)
	}

	// Above PropsFloor: buys Parlay props, never calls fallback.
	okCredits := PropsFloor
	if err := store.RecordSync(ctx, OddsLinesSource, now.Add(-time.Minute), &okCredits); err != nil {
		t.Fatalf("RecordSync: %v", err)
	}
	prim := &MemoryProvider{
		PropsByEvent: map[string][]odds.Prop{
			eventID: {
				{Book: "draftkings", MarketType: odds.MarketTeamTotal, Team: "PHI Eagles", Side: "over", Price: -110},
			},
		},
		Credits: odds.Credits{Remaining: PropsFloor - 2},
	}
	coordOK := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})
	bought, changed, err = coordOK.PrefillGameProps(ctx, game, now)
	if err != nil || !bought || !changed {
		t.Fatalf("prefill = (bought=%v, changed=%v, err=%v)", bought, changed, err)
	}
	if len(fall.Calls) != 0 {
		t.Fatalf("fallback called during prefill: %v", fall.Calls)
	}
	if _, err := store.SyncState(ctx, OddsPropsEnrichSource(game.ID)); !errors.Is(err, db.ErrSyncStateNotFound) {
		t.Fatalf("expected no %s entry after prefill, got %v", OddsPropsEnrichSource(game.ID), err)
	}
}

func TestPrefillGamePropsSkipsStartedGame(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	kickoff := time.Date(2025, 9, 4, 20, 0, 0, 0, time.UTC)
	eventID := "parlay-evt"
	game := seedTestGame(t, store, kickoff, &eventID)

	prim := &MemoryProvider{}
	fall := &MemoryProvider{}
	coord := New(Config{Store: store, Primary: prim, Fallback: fall, Logger: zerolog.Nop()})

	for _, now := range []time.Time{kickoff, kickoff.Add(time.Minute)} {
		bought, changed, err := coord.PrefillGameProps(ctx, game, now)
		if err != nil || bought || changed {
			t.Fatalf("started game at %v = (bought=%v, changed=%v, err=%v)", now, bought, changed, err)
		}
	}
	if len(prim.Calls) != 0 || len(fall.Calls) != 0 {
		t.Fatalf("expected zero provider calls for started game, got primary=%v fallback=%v", prim.Calls, fall.Calls)
	}
}

func TestCoordinatorWritersChunkLargeBatches(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 11, 0, 0, 0, time.UTC)
	game := seedTestGame(t, store, now.Add(6*time.Hour), nil)
	coord := New(Config{Store: store, Logger: zerolog.Nop()})

	makeRows := func(prefix string, n int) []db.Odds {
		rows := make([]db.Odds, n)
		for i := range n {
			line := float64(i) + 0.5
			rows[i] = db.Odds{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: odds.MarketPassYds,
				PlayerName: fmt.Sprintf("%s-%d", prefix, i),
				Side:       odds.SideOver,
				Line:       &line,
				Price:      -110,
				FetchedAt:  now,
			}
		}
		return rows
	}

	// 550 rows split across 3 upsert_odds transactions (250 + 250 + 50),
	// each bumping store.OddsVersion() once.
	before := store.OddsVersion()
	remaining := 400
	changed, err := coord.writeOdds(ctx, nil, makeRows("lines", 550), &remaining, now, false)
	if err != nil {
		t.Fatalf("writeOdds: %v", err)
	}
	if !changed {
		t.Fatal("expected writeOdds changed=true")
	}
	if got := store.OddsVersion() - before; got != 3 {
		t.Fatalf("writeOdds OddsVersion delta = %d, want 3 (must chunk outside an outer tx)", got)
	}
	synced, err := store.SyncState(ctx, OddsLinesSource)
	if err != nil {
		t.Fatalf("SyncState(%s): %v", OddsLinesSource, err)
	}
	if !synced.FetchedAt.Equal(now) {
		t.Fatalf("SyncState(%s).FetchedAt = %v, want %v", OddsLinesSource, synced.FetchedAt, now)
	}

	before = store.OddsVersion()
	changed, err = coord.writeOddsProps(ctx, game, makeRows("props", 550), now, false)
	if err != nil {
		t.Fatalf("writeOddsProps: %v", err)
	}
	if !changed {
		t.Fatal("expected writeOddsProps changed=true")
	}
	if got := store.OddsVersion() - before; got != 3 {
		t.Fatalf("writeOddsProps OddsVersion delta = %d, want 3 (must chunk outside an outer tx)", got)
	}
	synced, err = store.SyncState(ctx, OddsPropsSource(game.ID))
	if err != nil {
		t.Fatalf("SyncState(%s): %v", OddsPropsSource(game.ID), err)
	}
	if !synced.FetchedAt.Equal(now) {
		t.Fatalf("SyncState(%s).FetchedAt = %v, want %v", OddsPropsSource(game.ID), synced.FetchedAt, now)
	}
}

func TestFetchEnrichMatchesEnforcesEnrichFloor(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	game := seedTestGame(t, store, kickoff, nil)

	// Below EnrichFloor pauses enrichment and persists balance.
	fallLow := &MemoryProvider{
		OnEvents: func(ctx context.Context) ([]odds.Event, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			return []odds.Event{testEvent("toa-evt", kickoff)}, odds.Credits{Remaining: EnrichFloor - 1}, nil
		},
	}
	coordLow := New(Config{Store: store, Fallback: fallLow, Logger: zerolog.Nop()})
	matches, ok, err := coordLow.FetchEnrichMatches(ctx, []db.Game{game}, now)
	if err != nil || ok || matches != nil {
		t.Fatalf("below EnrichFloor = (%v, %v, %v)", matches, ok, err)
	}
	state, err := store.SyncState(ctx, TheOddsAPISource)
	if err != nil || state.OddsCreditsRemaining == nil || *state.OddsCreditsRemaining != EnrichFloor-1 {
		t.Fatalf("SyncState(%s) = (%+v, %v)", TheOddsAPISource, state, err)
	}

	// At EnrichFloor returns matched event IDs.
	fallOK := &MemoryProvider{
		OnEvents: func(ctx context.Context) ([]odds.Event, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			return []odds.Event{testEvent("toa-evt", kickoff)}, odds.Credits{Remaining: EnrichFloor}, nil
		},
	}
	coordOK := New(Config{Store: store, Fallback: fallOK, Logger: zerolog.Nop()})
	matches, ok, err = coordOK.FetchEnrichMatches(ctx, []db.Game{game}, now)
	if err != nil || !ok || matches[game.ID] != "toa-evt" {
		t.Fatalf("at EnrichFloor = (%v, %v, %v)", matches, ok, err)
	}

	// ErrNoAPIKey returns (nil, false, nil).
	coordNoKey := New(Config{
		Store:    store,
		Fallback: &MemoryProvider{EventsErr: odds.ErrNoAPIKey},
		Logger:   zerolog.Nop(),
	})
	matches, ok, err = coordNoKey.FetchEnrichMatches(ctx, []db.Game{game}, now)
	if err != nil || ok || matches != nil {
		t.Fatalf("ErrNoAPIKey = (%v, %v, %v)", matches, ok, err)
	}
}

func TestEnrichWeekLinesAndGamePropsScopedKeys(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	existingEventID := "parlay-evt"
	game := seedTestGame(t, store, kickoff, &existingEventID)

	spread := -3.5
	fd42Link := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.123&selectionId=999"
	fdOtherLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=99.123&selectionId=999"
	sid := "s-existing"
	if _, err := store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: odds.MarketSpread,
		Team:       "PHI",
		Side:       "Philadelphia Eagles",
		Line:       &spread,
		Price:      -110,
		Link:       &fd42Link,
		Sid:        &sid,
		FetchedAt:  now.Add(-time.Hour),
	}}); err != nil {
		t.Fatalf("seed line odds: %v", err)
	}

	fall := &MemoryProvider{
		OnLinesForMarkets: func(ctx context.Context, markets, books []string) ([]odds.Line, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			if !slices.Equal(markets, []string{"spreads"}) || !slices.Equal(books, EnrichBookmakers) {
				t.Errorf("unexpected line args: markets=%v books=%v", markets, books)
			}
			return []odds.Line{
				testLine("toa-evt", "fanduel", fdOtherLink, "s-new", -3.5, -108),
			}, odds.Credits{Remaining: 80}, nil
		},
		OnEventPropsForMarkets: func(
			ctx context.Context,
			eventID string,
			markets, books []string,
		) ([]odds.Prop, odds.Credits, error) {
			assertArchiveKey(ctx, t)
			if eventID != "toa-evt" || !slices.Equal(markets, []string{"team_totals"}) ||
				!slices.Equal(books, EnrichBookmakers) {
				t.Errorf("unexpected prop args: event=%q markets=%v books=%v", eventID, markets, books)
			}
			return []odds.Prop{
				{Book: "draftkings", MarketType: odds.MarketTeamTotal, Team: "PHI Eagles", Side: "over", Price: -112},
			}, odds.Credits{Remaining: 79}, nil
		},
	}
	coord := New(Config{Store: store, Fallback: fall, Logger: zerolog.Nop()})

	if _, err := coord.EnrichWeekLines(
		ctx, game.WeekID, []db.Game{game}, map[string]string{game.ID: "toa-evt"}, []string{"spreads"}, now,
	); err != nil {
		t.Fatalf("EnrichWeekLines: %v", err)
	}

	// Preferred FanDuel 42.* link must survive when line is unchanged.
	rows, err := store.OddsForGame(ctx, game.ID)
	if err != nil {
		t.Fatalf("OddsForGame: %v", err)
	}
	if len(rows) != 1 || rows[0].Link == nil || *rows[0].Link != fd42Link {
		t.Fatalf("expected 42.* FanDuel link preserved, got %+v", rows)
	}
	if _, err := store.SyncState(ctx, OddsLinesMarketEnrichSource("spreads")); err != nil {
		t.Fatalf("expected %s recorded: %v", OddsLinesMarketEnrichSource("spreads"), err)
	}
	if _, err := store.SyncState(ctx, OddsLinesSource); !errors.Is(err, db.ErrSyncStateNotFound) {
		t.Fatalf("EnrichWeekLines must not write %s, got %v", OddsLinesSource, err)
	}
	storedGame, err := store.GameByID(ctx, game.ID)
	if err != nil || storedGame.OddsEventID == nil || *storedGame.OddsEventID != existingEventID {
		t.Fatalf(
			"EnrichWeekLines must preserve OddsEventID %q, got %+v (err=%v)",
			existingEventID,
			storedGame.OddsEventID,
			err,
		)
	}

	// EnrichGameProps writes per-market key without bumping OddsPropsSource.
	changed, err := coord.EnrichGameProps(ctx, game, "toa-evt", []string{"team_totals"}, now)
	if err != nil || !changed {
		t.Fatalf("EnrichGameProps = (changed=%v, err=%v)", changed, err)
	}
	if _, err := store.SyncState(ctx, OddsPropsMarketEnrichSource(game.ID, "team_totals")); err != nil {
		t.Fatalf("expected %s recorded: %v", OddsPropsMarketEnrichSource(game.ID, "team_totals"), err)
	}
	if _, err := store.SyncState(ctx, OddsPropsSource(game.ID)); !errors.Is(err, db.ErrSyncStateNotFound) {
		t.Fatalf("EnrichGameProps must not bump %s, got %v", OddsPropsSource(game.ID), err)
	}
}

func TestFullSyncPrunesSupersededOddsAndEnrichDoesNot(t *testing.T) {
	t.Parallel()
	store, database := dbtest.OpenStore(t)
	ctx := context.Background()
	now := time.Date(2025, 9, 4, 18, 0, 0, 0, time.UTC)
	kickoff := now.Add(6 * time.Hour)
	eventID := "parlay-evt"
	game := seedTestGame(t, store, kickoff, &eventID)

	oldTime := now.Add(-time.Hour)
	oldSpread := -3.0
	oldPassLine := 240.5
	oldRecLine := 60.5
	if _, err := store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: odds.MarketSpread,
			Team:       "PHI",
			Side:       "TEAM",
			Line:       &oldSpread,
			Price:      -110,
			FetchedAt:  oldTime,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Jalen Hurts",
			Side:       "OVER",
			Line:       &oldPassLine,
			Price:      -110,
			FetchedAt:  oldTime,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			PlayerName: "A.J. Brown",
			Side:       "OVER",
			Line:       &oldRecLine,
			Price:      -110,
			FetchedAt:  oldTime,
		},
	}); err != nil {
		t.Fatalf("seed stale odds: %v", err)
	}

	// EnrichGameProps updates only one prop market and merges existing props,
	// so sibling markets must survive.
	enrichTime := now.Add(-10 * time.Minute)
	fall := &MemoryProvider{
		OnEventPropsForMarkets: func(
			context.Context, string, []string, []string,
		) ([]odds.Prop, odds.Credits, error) {
			return []odds.Prop{
				{Book: "draftkings", MarketType: odds.MarketTeamTotal, Team: "PHI Eagles", Side: "over", Price: -112},
			}, odds.Credits{Remaining: 80}, nil
		},
	}
	coordEnrich := New(Config{Store: store, Fallback: fall, Logger: zerolog.Nop()})
	if _, err := coordEnrich.EnrichGameProps(ctx, game, "toa-evt", []string{"team_totals"}, enrichTime); err != nil {
		t.Fatalf("EnrichGameProps: %v", err)
	}

	var propCount int
	if err := database.QueryRowContext(
		ctx, `SELECT count(*) FROM odds WHERE game_id = ? AND market_type IN ('PASS_YDS', 'REC_YDS', 'TEAM_TOTAL')`,
		game.ID,
	).Scan(&propCount); err != nil {
		t.Fatalf("count enriched props: %v", err)
	}
	if propCount != 3 {
		t.Fatalf("EnrichGameProps must keep sibling prop markets, got %d rows", propCount)
	}

	// Full SyncWeekLines prunes the stale -3.0 spread while leaving props intact.
	primary := &MemoryProvider{
		OnEvents: func(context.Context) ([]odds.Event, odds.Credits, error) {
			return []odds.Event{testEvent(eventID, kickoff)}, odds.Credits{Remaining: PropsFloor + 10}, nil
		},
		OnLines: func(context.Context) ([]odds.Line, odds.Credits, error) {
			return []odds.Line{
				testLine(eventID, "draftkings", "", "", -4.5, -110),
			}, odds.Credits{Remaining: PropsFloor + 9}, nil
		},
		OnProps: func(context.Context, string) ([]odds.Prop, odds.Credits, error) {
			return []odds.Prop{
				{
					Book:       "draftkings",
					MarketType: "PASS_YDS",
					PlayerName: "Jalen Hurts",
					Side:       "OVER",
					Line:       new(255.5),
					Price:      -115,
				},
			}, odds.Credits{Remaining: PropsFloor + 5}, nil
		},
	}
	coord := New(Config{Store: store, Primary: primary, Logger: zerolog.Nop()})
	if _, err := coord.SyncWeekLines(ctx, []db.Game{game}, now); err != nil {
		t.Fatalf("SyncWeekLines: %v", err)
	}

	var spreadCount int
	if err := database.QueryRowContext(
		ctx, `SELECT count(*) FROM odds WHERE game_id = ? AND market_type = 'SPREAD'`, game.ID,
	).Scan(&spreadCount); err != nil {
		t.Fatalf("count spreads: %v", err)
	}
	if spreadCount != 1 {
		t.Fatalf("expected SyncWeekLines to prune stale spread, got %d rows", spreadCount)
	}
	if err := database.QueryRowContext(
		ctx, `SELECT count(*) FROM odds WHERE game_id = ? AND market_type IN ('PASS_YDS', 'REC_YDS', 'TEAM_TOTAL')`,
		game.ID,
	).Scan(&propCount); err != nil {
		t.Fatalf("count props after line sync: %v", err)
	}
	if propCount != 3 {
		t.Fatalf("SyncWeekLines must not prune props, got %d rows", propCount)
	}

	// Full SyncGameProps prunes superseded prop rows while leaving spreads intact.
	propSyncTime := now.Add(time.Minute)
	if _, err := coord.SyncGameProps(ctx, game, propSyncTime); err != nil {
		t.Fatalf("SyncGameProps: %v", err)
	}
	if err := database.QueryRowContext(
		ctx, `SELECT count(*) FROM odds WHERE game_id = ? AND market_type IN ('PASS_YDS', 'REC_YDS', 'TEAM_TOTAL')`,
		game.ID,
	).Scan(&propCount); err != nil {
		t.Fatalf("count props after prop sync: %v", err)
	}
	if propCount != 1 {
		t.Fatalf("expected SyncGameProps to prune superseded props, got %d rows", propCount)
	}
	if err := database.QueryRowContext(
		ctx, `SELECT count(*) FROM odds WHERE game_id = ? AND market_type = 'SPREAD'`, game.ID,
	).Scan(&spreadCount); err != nil {
		t.Fatalf("count spreads after prop sync: %v", err)
	}
	if spreadCount != 1 {
		t.Fatalf("SyncGameProps must not prune game lines, got %d rows", spreadCount)
	}
}
