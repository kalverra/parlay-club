package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ErrReviewTarget reports that a phone review scenario could not be resolved
// against the sandbox's current seed and store.
var ErrReviewTarget = errors.New("sandbox review scenario target cannot be resolved")

// The two group scopes a review scenario can declare.
const (
	reviewGroupShared = "sunday-sandbox"
	reviewGroupMe     = "me"
)

// The group name auth.SignIn gives every person's solo group.
const reviewMeGroupName = "Me"

// ReviewScenario is one named phone-review state. The declaration names a
// persona, group, stage, and target; ResolveScenarios fills the concrete group
// and path from the seed and store, so no declaration carries a row ID.
type ReviewScenario struct {
	ID         string     `json:"id"`
	Stage      Stage      `json:"stage"`
	Persona    PersonaID  `json:"persona"`
	Group      string     `json:"group"`
	GroupID    int64      `json:"groupId"`
	GroupName  string     `json:"groupName"`
	Target     string     `json:"target"`
	Path       string     `json:"path"`
	Blocks     []string   `json:"blocks"`
	Actions    []string   `json:"actions"`
	Provenance Provenance `json:"provenance"`
	Note       string     `json:"note"`
}

// ReviewPersonaGroup is one group scope a seeded persona can act in, with the
// concrete group id and name resolved for the current stage. Default marks the
// scope the sandbox signs the persona into when no group is chosen.
type ReviewPersonaGroup struct {
	Scope     string `json:"scope"`
	GroupID   int64  `json:"groupId"`
	GroupName string `json:"groupName"`
	Default   bool   `json:"default"`
}

// ResolvePersonaGroups returns every group scope a persona belongs to for the
// current stage. Shared personas belong to the shared group and their own solo
// group; the outsider belongs only to their solo group.
func ResolvePersonaGroups(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	personaID PersonaID,
) ([]ReviewPersonaGroup, error) {
	persona, ok := PersonaByID(personaID)
	if !ok {
		return nil, fmt.Errorf("unknown persona %q", personaID)
	}
	scopes := []string{reviewGroupMe}
	if persona.Shared {
		scopes = []string{reviewGroupShared, reviewGroupMe}
	}
	groups := make([]ReviewPersonaGroup, 0, len(scopes))
	for _, scope := range scopes {
		group, err := resolveReviewGroup(ctx, store, seed, personaID, scope)
		if err != nil {
			return nil, fmt.Errorf("persona %s group %q: %w", personaID, scope, err)
		}
		groups = append(groups, ReviewPersonaGroup{
			Scope:     scope,
			GroupID:   group.ID,
			GroupName: group.Name,
			Default:   (persona.Shared && scope == reviewGroupShared) || (!persona.Shared && scope == reviewGroupMe),
		})
	}
	return groups, nil
}

// ReviewScenarios returns the first catalog of phone review states. The order
// groups the states by stage, then persona and group, so a caller that walks
// the list in order pays for each stage rebuild once. The declarations contain
// no row IDs; ResolveScenarios turns their targets into concrete paths.
func ReviewScenarios() []ReviewScenario {
	fixtures := ShowcaseFixtures()
	crowded := fixtures["research-crowded"]
	wide := fixtures["research-wide-markets"]

	scenarios := []ReviewScenario{
		reviewScenario("week-shared", Morning, PersonaAda, reviewGroupShared, "week", nil, Derived, ""),
		reviewScenario("week-solo", Morning, PersonaAda, reviewGroupMe, "week", nil, Derived, ""),
		reviewScenario("week-outsider", Morning, PersonaDex, reviewGroupMe, "week", nil, Derived, ""),
		reviewScenario("slip-open", Morning, PersonaAda, reviewGroupShared, "slip:current", nil, Derived, ""),
		reviewScenario("slip-draft-solo", Morning, PersonaAda, reviewGroupMe, "slip:draft", nil, Derived, ""),
		reviewScenario("pick-slate", Morning, PersonaAda, reviewGroupShared, "pick-slate", nil, Derived, ""),
		reviewScenario(
			"pick-detail",
			Morning,
			PersonaAda,
			reviewGroupShared,
			"pick-detail",
			[]string{"pickBoard"},
			Derived,
			"",
		),
		reviewScenario("signals", Morning, PersonaAda, reviewGroupShared, "signals", []string{"signals"}, Derived, ""),
		reviewScenario("pick-tray", Morning, PersonaAda, reviewGroupShared, "pick-slate", nil, Derived, ""),
		reviewScenario("groups", Morning, PersonaAda, reviewGroupShared, "groups", nil, Derived, ""),
		reviewScenario("profile", Morning, PersonaAda, reviewGroupShared, "profile", nil, Derived, ""),
		reviewScenario("bankroll", Morning, PersonaAda, reviewGroupShared, "bankroll", nil, Derived, ""),
		reviewScenario("pickem", Morning, PersonaAda, reviewGroupShared, "pickem", nil, Derived, ""),
		reviewScenario("build", Morning, PersonaAda, reviewGroupShared, "build", nil, Derived, ""),
		reviewScenario("grading-guide", Morning, PersonaAda, reviewGroupShared, "grading-guide", nil, Derived, ""),
		reviewScenario(
			"research-crowded", Morning, PersonaAda, reviewGroupShared, "research:crowded",
			[]string{"research"}, crowded.Provenance, crowded.Note,
		),
		reviewScenario(
			"research-wide-markets", Morning, PersonaAda, reviewGroupShared, "research:wide",
			[]string{"research"}, wide.Provenance, wide.Note,
		),
		reviewScenario(
			"slip-history-won",
			Morning,
			PersonaAda,
			reviewGroupShared,
			"slip:history-won",
			nil,
			Derived,
			"",
		),
		reviewScenario(
			"slip-history-lost",
			Morning,
			PersonaAda,
			reviewGroupShared,
			"slip:history-lost",
			nil,
			Derived,
			"",
		),
		reviewScenario("share-signed-out", Morning, "", "", "share", nil, Derived, ""),
		reviewScenario("login-signed-out", Morning, "", "", "login", nil, Derived, ""),
		reviewScenario("live", EarlyLoss, PersonaAda, reviewGroupShared, "live", nil, Derived, ""),
		reviewScenario("slip-midgame", EarlyLoss, PersonaAda, reviewGroupShared, "slip:current", nil, Derived, ""),
		reviewScenario("record", AllClear, PersonaAda, reviewGroupShared, "record", nil, Derived, ""),
		reviewScenario("recap", AllClear, PersonaAda, reviewGroupShared, "recap", nil, Derived, ""),
		reviewScenario("slip-settled-win", AllClear, PersonaAda, reviewGroupShared, "slip:current", nil, Derived, ""),
		reviewScenario("slip-final", SundayComplete, PersonaAda, reviewGroupShared, "slip:current", nil, Derived, ""),
	}

	// The tray is an HTMX partial that only makes sense inside the pick page, so
	// the scenario opens the slate and taps the dock. Reviewing the partial route
	// on its own shows an unstyled fragment instead of the sheet people see.
	for i := range scenarios {
		if scenarios[i].ID == "pick-tray" {
			scenarios[i].Actions = []string{"click:.ui-dock-bar", "wait:1000"}
		}
	}
	return scenarios
}

func reviewScenario(
	id string,
	stage Stage,
	persona PersonaID,
	group string,
	target string,
	blocks []string,
	provenance Provenance,
	note string,
) ReviewScenario {
	if blocks == nil {
		blocks = []string{}
	}
	blocks = append(append([]string{}, blocks...), "layout")
	return ReviewScenario{
		ID:         id,
		Stage:      stage,
		Persona:    persona,
		Group:      group,
		Target:     target,
		Blocks:     blocks,
		Actions:    []string{},
		Provenance: provenance,
		Note:       note,
	}
}

// ResolveScenarios fills the group and path of every declaration against the
// sandbox's current seed and store. The stage is the active sandbox stage whose
// data the paths resolve against; every declaration is returned so a caller can
// find a scenario's declared stage before switching to it. An unresolvable
// target returns an error naming the scenario and wrapping ErrReviewTarget.
func ResolveScenarios(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	stage Stage,
) ([]ReviewScenario, error) {
	if !stage.Valid() {
		return nil, fmt.Errorf("resolve review scenarios: unknown stage %q", stage)
	}
	if store == nil {
		return nil, errors.New("resolve review scenarios: no store")
	}

	declarations := ReviewScenarios()
	resolved := make([]ReviewScenario, 0, len(declarations))
	for _, declaration := range declarations {
		scenario := declaration
		if err := resolveReviewScenario(ctx, store, seed, &scenario); err != nil {
			return nil, fmt.Errorf(
				"review scenario %q (target %q, stage %s): %w: %w",
				scenario.ID, scenario.Target, stage, ErrReviewTarget, err,
			)
		}
		resolved = append(resolved, scenario)
	}
	return resolved, nil
}

func resolveReviewScenario(ctx context.Context, store *db.Store, seed Seed, scenario *ReviewScenario) error {
	var (
		group db.Group
		err   error
	)
	switch {
	case scenario.Persona == "" && scenario.Group != "":
		return fmt.Errorf("group %q requires a persona", scenario.Group)
	case scenario.Persona != "":
		group, err = resolveReviewGroup(ctx, store, seed, scenario.Persona, scenario.Group)
		if err != nil {
			return err
		}
		scenario.GroupID = group.ID
		scenario.GroupName = group.Name
	}

	scenario.Path, err = resolveReviewTarget(ctx, store, seed, group, scenario.Target)
	if err != nil {
		return err
	}
	return nil
}

func resolveReviewGroup(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	personaID PersonaID,
	scope string,
) (db.Group, error) {
	persona, ok := PersonaByID(personaID)
	if !ok {
		return db.Group{}, fmt.Errorf("unknown persona %q", personaID)
	}
	userID, err := reviewPersonaUserID(ctx, store, seed, persona)
	if err != nil {
		return db.Group{}, err
	}
	memberships, err := store.ForUser(ctx, userID)
	if err != nil {
		return db.Group{}, fmt.Errorf("persona %s groups: %w", personaID, err)
	}

	switch scope {
	case reviewGroupShared:
		if !persona.Shared {
			return db.Group{}, fmt.Errorf("persona %s is not in %q", personaID, SharedGroupName)
		}
		for _, group := range memberships {
			if group.Name == SharedGroupName {
				return group, nil
			}
		}
		return db.Group{}, fmt.Errorf("persona %s has no %q group", personaID, SharedGroupName)
	case reviewGroupMe:
		for _, group := range memberships {
			if group.Name == reviewMeGroupName {
				return group, nil
			}
		}
		return db.Group{}, fmt.Errorf("persona %s has no %q group", personaID, reviewMeGroupName)
	default:
		return db.Group{}, fmt.Errorf("unknown group scope %q", scope)
	}
}

func reviewPersonaUserID(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	persona Persona,
) (int64, error) {
	user, err := store.UserByEmail(ctx, persona.Email)
	if err == nil {
		return user.ID, nil
	}
	if seeded, ok := seed.Person(persona.ID); ok && seeded.User.ID != 0 {
		return seeded.User.ID, nil
	}
	return 0, fmt.Errorf("persona %s user: %w", persona.ID, err)
}

func resolveReviewTarget(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	group db.Group,
	target string,
) (string, error) {
	switch target {
	case "week":
		if group.ID == 0 {
			return "", errors.New("week target needs a group")
		}
		return fmt.Sprintf("/groups/%d/week", group.ID), nil
	case "slip:current":
		if group.ID == 0 {
			return "", errors.New("slip:current target needs a group")
		}
		slip, err := reviewCurrentSlip(ctx, store, seed, group.ID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("/slips/%d", slip.ID), nil
	case "slip:history-won":
		return reviewHistoryTarget(ctx, store, seed, group, parlay.Won)
	case "slip:history-lost":
		return reviewHistoryTarget(ctx, store, seed, group, parlay.Lost)
	case "slip:draft":
		return "/slips/draft", nil
	case "pick-slate":
		slip, err := reviewCurrentSlipForTarget(ctx, store, seed, group)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("/slips/%d/pick", slip.ID), nil
	case "pick-detail":
		slip, err := reviewCurrentSlipForTarget(ctx, store, seed, group)
		if err != nil {
			return "", err
		}
		if _, err := store.GameByID(ctx, FeaturedGameID); err != nil {
			return "", fmt.Errorf("pick detail game %s: %w", FeaturedGameID, err)
		}
		return fmt.Sprintf(
			"/slips/%d/pick?game=%s", slip.ID, url.QueryEscape(FeaturedGameID),
		), nil
	case "signals":
		slip, err := reviewCurrentSlipForTarget(ctx, store, seed, group)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("/slips/%d/pick/signals?sig=good_price", slip.ID), nil
	case "live", "record", "recap", "pickem", "bankroll", "groups", "build", "login":
		return "/" + target, nil
	case "profile":
		return "/me", nil
	case "grading-guide":
		return "/docs/grading", nil
	case "research:crowded":
		return reviewResearchFixture("research-crowded")
	case "research:wide", "research:wide-markets":
		return reviewResearchFixture("research-wide-markets")
	case "share":
		slip, err := reviewCurrentSlipForTarget(ctx, store, seed, group)
		if err != nil {
			return "", err
		}
		token, err := store.EnsureSlipShareToken(ctx, slip.ID)
		if err != nil {
			return "", fmt.Errorf("share token for slip %d: %w", slip.ID, err)
		}
		return "/s/" + token, nil
	default:
		return "", fmt.Errorf("unknown target %q", target)
	}
}

func reviewResearchFixture(name string) (string, error) {
	fixture, ok := ShowcaseFixtures()[name]
	if !ok || strings.TrimSpace(fixture.Path) == "" {
		return "", fmt.Errorf("research fixture %q is missing", name)
	}
	return fixture.Path, nil
}

func reviewHistoryTarget(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	group db.Group,
	result parlay.Result,
) (string, error) {
	groupID := group.ID
	if groupID == 0 {
		shared, err := reviewSharedGroup(ctx, store, seed)
		if err != nil {
			return "", err
		}
		groupID = shared.ID
	}
	slip, err := reviewHistorySlip(ctx, store, groupID, result)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("/slips/%d", slip.ID), nil
}

func reviewHistorySlip(
	ctx context.Context,
	store *db.Store,
	groupID int64,
	result parlay.Result,
) (db.Slip, error) {
	current, err := store.LatestWeek(ctx)
	if err != nil {
		return db.Slip{}, fmt.Errorf("current week for history slip: %w", err)
	}
	weeks, err := store.Weeks(ctx)
	if err != nil {
		return db.Slip{}, fmt.Errorf("weeks for history slip: %w", err)
	}
	for _, week := range weeks {
		if week.ID >= current.ID {
			continue
		}
		slips, err := store.SlipsForWeek(ctx, groupID, week.ID)
		if err != nil {
			return db.Slip{}, fmt.Errorf("history week %d slips: %w", week.WeekNum, err)
		}
		for _, slip := range slips {
			if slip.Status == db.SlipGraded && slip.Result == result {
				return slip, nil
			}
		}
	}
	return db.Slip{}, fmt.Errorf(
		"no graded %s slip in prior weeks for group %d", result, groupID,
	)
}

func reviewCurrentSlipForTarget(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	group db.Group,
) (db.Slip, error) {
	groupID := group.ID
	if groupID == 0 {
		shared, err := reviewSharedGroup(ctx, store, seed)
		if err != nil {
			return db.Slip{}, err
		}
		groupID = shared.ID
	}
	return reviewCurrentSlip(ctx, store, seed, groupID)
}

func reviewCurrentSlip(
	ctx context.Context,
	store *db.Store,
	seed Seed,
	groupID int64,
) (db.Slip, error) {
	week, err := reviewCurrentWeek(ctx, store, seed)
	if err != nil {
		return db.Slip{}, err
	}
	slip, err := store.NewestSlipForWeek(ctx, groupID, week.ID)
	if err != nil {
		return db.Slip{}, fmt.Errorf(
			"current slip for group %d in week %d: %w", groupID, week.WeekNum, err,
		)
	}
	return slip, nil
}

func reviewCurrentWeek(ctx context.Context, store *db.Store, seed Seed) (db.Week, error) {
	if seed.Week.ID != 0 {
		if week, err := store.WeekByID(ctx, seed.Week.ID); err == nil {
			return week, nil
		}
		return seed.Week, nil
	}
	week, err := store.LatestWeek(ctx)
	if err != nil {
		return db.Week{}, fmt.Errorf("current week: %w", err)
	}
	return week, nil
}

func reviewSharedGroup(ctx context.Context, store *db.Store, seed Seed) (db.Group, error) {
	if seed.SharedGroup.ID != 0 {
		if group, err := store.GroupByID(ctx, seed.SharedGroup.ID); err == nil &&
			group.Name == SharedGroupName {
			return group, nil
		}
	}
	group, err := store.GroupByName(ctx, SharedGroupName)
	if err != nil {
		return db.Group{}, fmt.Errorf("shared group %q: %w", SharedGroupName, err)
	}
	return group, nil
}
