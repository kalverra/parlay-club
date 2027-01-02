package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// PersonaID is the stable name of one seeded person. Stages and tests refer to
// people by these names instead of the numeric row IDs a reset creates.
type PersonaID string

// The seeded people. Ada, Ben, and Cleo share one group; Dex stays outside it
// so the normal invite and 404 rules can be exercised.
const (
	PersonaAda  PersonaID = "ada"
	PersonaBen  PersonaID = "ben"
	PersonaCleo PersonaID = "cleo"
	PersonaDex  PersonaID = "dex"
)

// LegID is the stable name of one seeded pick. Later stages grade these picks
// through the ordinary slip service, so a reset can rename the numeric ID
// without losing the script.
type LegID string

// The seeded picks, two per shared persona.
const (
	LegAdaBengalsML      LegID = "ada-bengals-ml"
	LegAdaChiefsSpread   LegID = "ada-chiefs-spread"
	LegBenPackersML      LegID = "ben-packers-ml"
	LegBenRamsSpread     LegID = "ben-rams-spread"
	LegCleoFeaturedUnder LegID = "cleo-featured-under"
	LegCleoPackersOver   LegID = "cleo-packers-over"
)

const (
	// SharedGroupName names the one group the shared personas belong to.
	SharedGroupName = "Sunday Sandbox"
	slipName        = "Week 9 Sandbox"
	legsPerMember   = 2
)

// Persona is one fixed sign-in identity. Emails end in .test so they can never
// look like a real address, and Shared says whether the person belongs to the
// shared sandbox group.
type Persona struct {
	ID     PersonaID
	Name   string
	Email  string
	Shared bool
}

// SeededPerson is a persona after a reset: the real user row and the group
// cookie the browser should carry for them.
type SeededPerson struct {
	Persona Persona
	User    db.User
	// GroupID is the shared group for shared personas and the outsider's own
	// group for Dex.
	GroupID int64
}

// Seed is everything a reset created, named by the symbolic IDs later stages
// use. It is returned by the controller and never persisted.
type Seed struct {
	Week          db.Week
	SharedGroup   db.Group
	OutsiderGroup db.Group
	Slip          db.Slip
	People        []SeededPerson
	Legs          map[LegID]int64
}

// Person returns the seeded person with the symbolic ID.
func (s Seed) Person(id PersonaID) (SeededPerson, bool) {
	for _, person := range s.People {
		if person.Persona.ID == id {
			return person, true
		}
	}
	return SeededPerson{}, false
}

// PersonByEmail returns the seeded person whose fixed email matches. Sign-in
// normalizes email case, so the comparison ignores it too.
func (s Seed) PersonByEmail(email string) (SeededPerson, bool) {
	for _, person := range s.People {
		if strings.EqualFold(person.User.Email, email) {
			return person, true
		}
	}
	return SeededPerson{}, false
}

// SharedPersonas returns the three people in the shared group in their fixed
// order.
func SharedPersonas() []Persona {
	return []Persona{
		{ID: PersonaAda, Name: "Ada", Email: "ada@sandbox.test", Shared: true},
		{ID: PersonaBen, Name: "Ben", Email: "ben@sandbox.test", Shared: true},
		{ID: PersonaCleo, Name: "Cleo", Email: "cleo@sandbox.test", Shared: true},
	}
}

// Outsider returns the person who stays out of the shared group.
func Outsider() Persona {
	return Persona{ID: PersonaDex, Name: "Dex", Email: "dex@sandbox.test"}
}

// Personas returns every seeded person, shared members first.
func Personas() []Persona {
	people := SharedPersonas()
	return append(people, Outsider())
}

// PersonaByID returns the persona with the symbolic ID used by the controls
// and the stage manifests.
func PersonaByID(id PersonaID) (Persona, bool) {
	for _, persona := range Personas() {
		if persona.ID == id {
			return persona, true
		}
	}
	return Persona{}, false
}

// PersonaGroup returns the group a persona should act in: the shared sandbox
// group for a shared member, or their own group for the outsider. It reads the
// live memberships, so it works after a restart that did not rebuild the seed.
func PersonaGroup(
	ctx context.Context,
	store *db.Store,
	persona Persona,
	userID int64,
) (db.Group, error) {
	memberships, err := store.ForUser(ctx, userID)
	if err != nil {
		return db.Group{}, fmt.Errorf("persona %s groups: %w", persona.ID, err)
	}
	if len(memberships) == 0 {
		return db.Group{}, fmt.Errorf("persona %s belongs to no group", persona.ID)
	}

	if persona.Shared {
		for _, group := range memberships {
			if group.Name == SharedGroupName {
				return group, nil
			}
		}
		return db.Group{}, fmt.Errorf("persona %s: no %q group", persona.ID, SharedGroupName)
	}

	// The outsider keeps their own group even after accepting an invite, so the
	// controls can always return them to the isolated view.
	for _, group := range memberships {
		if group.Name != SharedGroupName {
			return group, nil
		}
	}
	return memberships[0], nil
}

// LegDefinition is one scripted pick before it gets a numeric leg ID.
type LegDefinition struct {
	ID         LegID
	Persona    PersonaID
	GameID     string
	MarketType string
	Selection  string
	Team       *string
	Side       *string
	Line       *float64
	Odds       int
}

// LegDefinitions returns the picks every morning starts with. They use games
// from the week 9 fixture and prices already present in the line board, so the
// slip remains editable and every pick stays pending until a stage grades it.
func LegDefinitions() []LegDefinition {
	return []LegDefinition{
		{
			ID: LegAdaBengalsML, Persona: PersonaAda,
			GameID: FeaturedGameID, MarketType: "ML", Selection: "CIN ML",
			Team: new("CIN"), Side: new("TEAM"), Odds: -175,
		},
		{
			ID: LegAdaChiefsSpread, Persona: PersonaAda,
			GameID: "401873045", MarketType: "SPREAD", Selection: "KC -9.5",
			Team: new("KC"), Side: new("TEAM"), Line: new(-9.5), Odds: -112,
		},
		{
			ID: LegBenPackersML, Persona: PersonaBen,
			GameID: "401873049", MarketType: "ML", Selection: "GB ML",
			Team: new("GB"), Side: new("TEAM"), Odds: 142,
		},
		{
			ID: LegBenRamsSpread, Persona: PersonaBen,
			GameID: "401873043", MarketType: "SPREAD", Selection: "LAR -4.5",
			Team: new("LAR"), Side: new("TEAM"), Line: new(-4.5), Odds: -120,
		},
		{
			ID: LegCleoFeaturedUnder, Persona: PersonaCleo,
			GameID: FeaturedGameID, MarketType: "TOTAL", Selection: "Under 52.5",
			Side: new("UNDER"), Line: new(52.5), Odds: -112,
		},
		{
			ID: LegCleoPackersOver, Persona: PersonaCleo,
			GameID: "401873049", MarketType: "TOTAL", Selection: "Over 44.5",
			Side: new("OVER"), Line: new(44.5), Odds: -115,
		},
	}
}

// SeedScenario creates the sandbox's people, shared group, slip, and picks
// through the same services a person uses: auth.SignIn, the invite join, the
// slip store, and slips.Service.AddLeg. It must run after the morning ingest
// has produced the week and before the first app view.
func SeedScenario(
	ctx context.Context,
	store *db.Store,
	service *slips.Service,
	week db.Week,
) (Seed, error) {
	if store == nil {
		return Seed{}, errors.New("seed sandbox: no store")
	}
	if service == nil {
		return Seed{}, errors.New("seed sandbox: no slip service")
	}

	people := make([]SeededPerson, 0, len(Personas()))
	users := make(map[PersonaID]db.User, len(Personas()))

	var shared db.Group
	for i, persona := range SharedPersonas() {
		user, err := auth.SignIn(ctx, store, auth.Identity{
			Sub:   "dev:" + persona.Email,
			Email: persona.Email,
			Name:  persona.Name,
		})
		if err != nil {
			return Seed{}, fmt.Errorf("seed persona %s: %w", persona.ID, err)
		}
		users[persona.ID] = user

		if i == 0 {
			shared, err = store.Create(ctx, user.ID, SharedGroupName)
			if err != nil {
				return Seed{}, fmt.Errorf("seed shared group: %w", err)
			}
		} else if _, err := store.JoinByToken(ctx, user.ID, shared.InviteToken); err != nil {
			return Seed{}, fmt.Errorf("join persona %s to shared group: %w", persona.ID, err)
		}
		people = append(people, SeededPerson{Persona: persona, User: user, GroupID: shared.ID})
	}

	outsider := Outsider()
	outsiderUser, err := auth.SignIn(ctx, store, auth.Identity{
		Sub:   "dev:" + outsider.Email,
		Email: outsider.Email,
		Name:  outsider.Name,
	})
	if err != nil {
		return Seed{}, fmt.Errorf("seed persona %s: %w", outsider.ID, err)
	}
	users[outsider.ID] = outsiderUser
	outsiderGroup, err := onlyGroup(ctx, store, outsider, outsiderUser)
	if err != nil {
		return Seed{}, err
	}
	people = append(people, SeededPerson{
		Persona: outsider,
		User:    outsiderUser,
		GroupID: outsiderGroup.ID,
	})

	sharedIDs := make([]int64, 0, len(SharedPersonas()))
	for _, person := range people {
		if person.Persona.Shared {
			sharedIDs = append(sharedIDs, person.User.ID)
		}
	}
	var schedID *int64
	if scheds, err := store.GroupSlipSchedules(ctx, shared.ID); err == nil && len(scheds) > 0 {
		schedID = &scheds[0].ID
	}
	slip, err := store.CreateSlip(
		ctx,
		shared.ID,
		week.ID,
		schedID,
		slipName,
		db.SlateScopeSundayMain,
		legsPerMember,
		sharedIDs,
	)
	if err != nil {
		return Seed{}, fmt.Errorf("seed slip: %w", err)
	}

	legs := make(map[LegID]int64, len(LegDefinitions()))
	for _, definition := range LegDefinitions() {
		owner, ok := users[definition.Persona]
		if !ok {
			return Seed{}, fmt.Errorf("seed leg %s: unknown persona %s", definition.ID, definition.Persona)
		}
		created, err := service.AddLeg(ctx, owner.ID, db.Leg{
			SlipID:     slip.ID,
			GameID:     new(definition.GameID),
			MarketType: definition.MarketType,
			Selection:  definition.Selection,
			Team:       definition.Team,
			Side:       definition.Side,
			Line:       definition.Line,
			Odds:       definition.Odds,
		})
		if err != nil {
			return Seed{}, fmt.Errorf("seed leg %s: %w", definition.ID, err)
		}
		legs[definition.ID] = created.ID
	}

	if err := seedPromisingSignals(ctx, store, week); err != nil {
		return Seed{}, fmt.Errorf("seed promising signals: %w", err)
	}

	return Seed{
		Week:          week,
		SharedGroup:   shared,
		OutsiderGroup: outsiderGroup,
		Slip:          slip,
		People:        people,
		Legs:          legs,
	}, nil
}

// seedPromisingSignals ensures the synthetic Morning stage has deterministic
// Promising Picks across multiple story angles (Bounce-back, Next man up) on
// the featured game (CIN @ ATL) so phone-review and phone-audit inspect
// populated signal UI without adding props to uncaptured games.
func seedPromisingSignals(ctx context.Context, store *db.Store, week db.Week) error {
	game, err := store.GameByID(ctx, FeaturedGameID)
	if err != nil {
		return nil //nolint:nilerr // Stage without featured game skips cleanly.
	}
	now := time.Now().UTC()
	// Add a CIN WR Out injury so vacated usage qualifies alongside EWMA usage.
	injuries := `[{"team":{"abbreviation":"CIN"},"injuries":[{"athlete":{"id":"sb-cin-wr-out","displayName":"Trenton Irwin","position":{"abbreviation":"WR"}},"status":"Out","details":{"type":"Hamstring"}}]}]`
	game.InjuriesJSON = &injuries
	if _, err := store.UpsertGame(ctx, game); err != nil {
		return err
	}
	if err := store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "4239993", FullName: "Tee Higgins", Team: "CIN", Position: "WR", UpdatedAt: now},
		{AthleteID: "4368003", FullName: "Andrei Iosivas", Team: "CIN", Position: "WR", UpdatedAt: now},
		{
			AthleteID: "sb-cin-wr-out", FullName: "Trenton Irwin", Team: "CIN", Position: "WR",
			InjuryStatus: "Out", InjuryDate: now.Format(time.RFC3339), UpdatedAt: now,
		},
	}); err != nil {
		return err
	}
	if _, err := store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: FeaturedGameID, Book: "draftkings", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Tee Higgins", Side: "OVER", Line: new(55.5), Price: -115, FetchedAt: now,
		},
		{
			GameID: FeaturedGameID, Book: "fanduel", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Tee Higgins", Side: "OVER", Line: new(55.5), Price: -112, FetchedAt: now,
		},
		{
			GameID: FeaturedGameID, Book: "draftkings", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Tee Higgins", Side: "UNDER", Line: new(55.5), Price: -105, FetchedAt: now,
		},
		{
			GameID: FeaturedGameID, Book: "draftkings", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Andrei Iosivas", Side: "OVER", Line: new(38.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: FeaturedGameID, Book: "fanduel", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Andrei Iosivas", Side: "OVER", Line: new(38.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: FeaturedGameID, Book: "draftkings", MarketType: "REC_YDS", Team: "CIN",
			PlayerName: "Andrei Iosivas", Side: "UNDER", Line: new(38.5), Price: -110, FetchedAt: now,
		},
	}); err != nil {
		return err
	}
	// Cold L5 (1/5) + usage gap on Tee Higgins REC_YDS (55.5) => Bounce-back.
	if err := store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "4239993",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[75,42,38,35,30]}`,
		UpdatedAt:   now,
	}); err != nil {
		return err
	}
	// Usage gap for Higgins (Bounce-back) and Iosivas (+ vacated WR out => Next man up).
	// Use weeks 7-9 so EWMA reflects the gap over any earlier CSV rows.
	playerWeeks := make([]db.NFLversePlayerWeek, 0, 9)
	for wk := 7; wk <= 9; wk++ {
		playerWeeks = append(playerWeeks,
			db.NFLversePlayerWeek{
				ESPNID: "4239993", Season: week.Season, SeasonType: week.SeasonType, WeekNum: wk,
				Team: "CIN", Position: "WR", OffenseSnaps: 54, OffensePct: 0.85, TargetShare: 0.22,
				RecYds: 46, ExpRecYds: 72, UpdatedAt: now,
			},
			db.NFLversePlayerWeek{
				ESPNID: "4368003", Season: week.Season, SeasonType: week.SeasonType, WeekNum: wk,
				Team: "CIN", Position: "WR", OffenseSnaps: 42, OffensePct: 0.68, TargetShare: 0.16,
				RecYds: 36, ExpRecYds: 48, UpdatedAt: now,
			},
			db.NFLversePlayerWeek{
				ESPNID: "sb-cin-wr-out", Season: week.Season, SeasonType: week.SeasonType, WeekNum: wk,
				Team: "CIN", PlayerName: "Trenton Irwin", Position: "WR",
				OffenseSnaps: 48, OffensePct: 0.76, TargetShare: 0.20, UpdatedAt: now,
			},
		)
	}
	if _, err := store.UpsertNFLversePlayerWeeks(ctx, playerWeeks); err != nil {
		return err
	}
	return nil
}

// onlyGroup returns the single group auth.SignIn created for persona. A fresh
// sign-in always makes one; anything else means the seed is running against a
// database that was not cleared first.
func onlyGroup(
	ctx context.Context,
	store *db.Store,
	persona Persona,
	user db.User,
) (db.Group, error) {
	groups, err := store.ForUser(ctx, user.ID)
	if err != nil {
		return db.Group{}, fmt.Errorf("seed persona %s groups: %w", persona.ID, err)
	}
	if len(groups) != 1 {
		return db.Group{}, fmt.Errorf(
			"seed persona %s: sign-in made %d groups, want 1", persona.ID, len(groups))
	}
	return groups[0], nil
}
