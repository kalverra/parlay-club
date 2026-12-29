package web

import (
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

// GameScriptsView is the rendered Game Scripts panel inside the Build shell.
type GameScriptsView struct {
	Cards          []GameScriptCardView
	SlipID         int64
	CanAdd         bool
	AddPostURL     string
	NoGames        bool
	NoLines        bool
	AllStarted     bool
	ExploreHref    string
	ExplorePushURL string
	FitsHref       string
	FitsPushURL    string
	ReturnURL      string
}

// GameScriptCardView is one upcoming game's environment card with its primary
// deterministic script badge, one conflict-free Top Single Leg, and an
// optional collapsed SGP stack behind the SGP-tax disclaimer.
type GameScriptCardView struct {
	GameID          string
	Matchup         string
	AwayTeam        string
	HomeTeam        string
	AwayLogo        string
	HomeLogo        string
	KickoffISO      string
	KickoffFallback string
	Script          string
	Label           string
	BadgeClass      string
	Summary         string
	Factors         []string
	AnchorLine      string
	Weather         string
	Indoor          bool
	OutPlayers      []research.VacatedPlayer
	TopLeg          *BestFitCardView
	SGPPair         *GameScriptStackView
}

// GameScriptStackView holds an optional Green-lint correlated same-game pair
// rendered inside a collapsed SGP-tax disclosure.
type GameScriptStackView struct {
	Title               string
	Detail              string
	Disclaimer          string
	CombinedOdds        string
	CombinedPriceChance PriceChanceView
	Legs                [2]BestFitCardView
	CanAddPair          bool
	NeedsSlots          bool
	AddPostURL          string
}

func buildGameScriptsView(
	q researchQuery,
	games []db.Game,
	rows []board.Row,
	boardGames map[string]analyzer.Game,
	boardStats map[string]analyzer.PlayerStats,
	activeSlip *slips.View,
	now time.Time,
	noGames, noLines, allStarted bool,
) *GameScriptsView {
	slipLegs := slipVisibleAnalyzerLegs(activeSlip)

	canAdd := false
	addPostURL := ""
	batchPostURL := ""
	remainingSlots := 0
	slipID := q.SlipID
	if activeSlip != nil && activeSlip.Slip.Status.IsEditable() {
		slipID = activeSlip.Slip.ID
		if activeSlip.Next.Step == slips.StepPick {
			canAdd = true
			addPostURL = fmt.Sprintf("/slips/%d/legs", activeSlip.Slip.ID)
			batchPostURL = fmt.Sprintf("/slips/%d/legs/batch", activeSlip.Slip.ID)
			remainingSlots = pickLegLimit(activeSlip.Slip) - len(activeSlip.Mine)
		}
	}

	current := q
	current.View = BuildViewScripts
	current.SlipID = slipID
	current.Limit = 0
	returnURL := researchPushURL(current)

	exploreQuery := current
	exploreQuery.View = BuildViewExplore
	fitsQuery := current
	fitsQuery.View = BuildViewFits

	gamesByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gamesByID[g.ID] = g
	}

	scriptCards := research.ClassifyGameScripts(research.GameScriptsInput{
		Games:    boardGames,
		Rows:     rows,
		Stats:    boardStats,
		SlipLegs: slipLegs,
		Now:      now,
	})

	cards := make([]GameScriptCardView, 0, len(scriptCards))
	for _, sc := range scriptCards {
		cards = append(
			cards,
			mapGameScriptCard(sc, gamesByID, returnURL, slipID, canAdd, addPostURL, batchPostURL, remainingSlots),
		)
	}

	return &GameScriptsView{
		Cards:          cards,
		SlipID:         slipID,
		CanAdd:         canAdd,
		AddPostURL:     addPostURL,
		NoGames:        noGames,
		NoLines:        noLines,
		AllStarted:     allStarted,
		ExploreHref:    researchExploreURL(exploreQuery),
		ExplorePushURL: researchPushURL(exploreQuery),
		FitsHref:       researchExploreURL(fitsQuery),
		FitsPushURL:    researchPushURL(fitsQuery),
		ReturnURL:      returnURL,
	}
}

func mapGameScriptCard(
	sc research.GameScriptCard,
	gamesByID map[string]db.Game,
	returnURL string,
	slipID int64,
	canAdd bool,
	addPostURL, batchPostURL string,
	remainingSlots int,
) GameScriptCardView {
	g := gamesByID[sc.Game.ID]
	away := sc.Game.Away
	if away == "" {
		away = g.AwayTeam
	}
	home := sc.Game.Home
	if home == "" {
		home = g.HomeTeam
	}
	matchup := away + " @ " + home
	if away == "" || home == "" {
		matchup = sc.Game.ID
	}

	var anchors []string
	if sc.HasTotal {
		anchors = append(anchors, "O/U "+formatNumber(sc.TotalLine))
	}
	if sc.FavoriteTeam != "" && sc.FavoriteSpread < 0 {
		anchors = append(anchors, fmt.Sprintf("%s %s", sc.FavoriteTeam, formatNumber(sc.FavoriteSpread)))
	}

	weather := formatScriptWeather(sc.Game.Indoor, sc.Game.Weather)

	card := GameScriptCardView{
		GameID:          sc.Game.ID,
		Matchup:         matchup,
		AwayTeam:        away,
		HomeTeam:        home,
		AwayLogo:        db.StringValue(g.AwayLogo),
		HomeLogo:        db.StringValue(g.HomeLogo),
		KickoffISO:      kickoffISO(sc.Game.Kickoff),
		KickoffFallback: kickoffFallback(sc.Game.Kickoff),
		Script:          string(sc.Script),
		Label:           sc.Label,
		BadgeClass:      gameScriptBadgeClass(sc.Script),
		Summary:         sc.Summary,
		Factors:         sc.Factors,
		AnchorLine:      strings.Join(anchors, " · "),
		Weather:         weather,
		Indoor:          sc.Game.Indoor,
		OutPlayers:      sc.OutPlayers,
	}

	if sc.TopLeg != nil {
		top := mapBestFitCard(*sc.TopLeg, gamesByID, returnURL, slipID, canAdd, addPostURL)
		card.TopLeg = &top
	}

	if sc.SGPPair != nil {
		combined := ""
		if sc.SGPPair.CombinedOdds != 0 {
			combined = formatOdds(sc.SGPPair.CombinedOdds)
		}
		leg0 := mapBestFitCard(sc.SGPPair.Legs[0], gamesByID, returnURL, slipID, canAdd, addPostURL)
		leg1 := mapBestFitCard(sc.SGPPair.Legs[1], gamesByID, returnURL, slipID, canAdd, addPostURL)
		leg0.PriceChance.Class = "text-2xs font-semibold"
		leg1.PriceChance.Class = "text-2xs font-semibold"
		combinedChance := analyzer.CombineHitChances([]analyzer.HitChance{
			sc.SGPPair.Legs[0].Report.Hit,
			sc.SGPPair.Legs[1].Report.Hit,
		})
		combinedPriceChance := newPriceChanceView(sc.SGPPair.CombinedOdds, combinedChance)
		combinedPriceChance.Class = "text-2xs font-semibold"
		card.SGPPair = &GameScriptStackView{
			Title:               sc.SGPPair.Title,
			Detail:              sc.SGPPair.Detail,
			Disclaimer:          sc.SGPPair.Disclaimer,
			CombinedOdds:        combined,
			CombinedPriceChance: combinedPriceChance,
			Legs:                [2]BestFitCardView{leg0, leg1},
			CanAddPair:          canAdd && remainingSlots >= 2 && leg0.CanAdd && leg1.CanAdd,
			NeedsSlots:          canAdd && remainingSlots < 2,
			AddPostURL:          batchPostURL,
		}
	}

	return card
}

func gameScriptBadgeClass(kind research.GameScriptKind) string {
	switch kind {
	case research.ScriptShootout:
		return "border-grade-clean bg-grade-clean-soft text-grade-clean-ink"
	case research.ScriptWindUnder:
		return "border-warning bg-warning-soft text-warning-ink"
	case research.ScriptClockDrain:
		return "border-accent/50 bg-accent-soft text-ink"
	case research.ScriptVacatedUsage:
		return "border-warning/70 bg-warning-soft/60 text-warning-ink"
	default:
		return "border-line-strong bg-surface-2 text-ink-muted"
	}
}

func formatScriptWeather(indoor bool, w *analyzer.Weather) string {
	if indoor || w == nil {
		return ""
	}
	var parts []string
	if w.WindMPH >= 10 {
		parts = append(parts, fmt.Sprintf("%.0f mph wind", w.WindMPH))
	}
	if w.GustMPH >= 20 {
		parts = append(parts, fmt.Sprintf("%.0f mph gusts", w.GustMPH))
	}
	if w.PrecipIn >= 0.05 {
		parts = append(parts, fmt.Sprintf("%.2f in precip", w.PrecipIn))
	}
	return strings.Join(parts, " · ")
}
