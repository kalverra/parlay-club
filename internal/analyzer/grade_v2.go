package analyzer

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/modelv2"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Canonical v2 pillar keys, labels, and tone classifications.
const (
	PillarPriceVig  = "price_vig"
	PillarScriptFit = "script_fit"
	PillarHitChance = "hit_chance"

	PillarLabelPriceVig  = "Price efficiency"
	PillarLabelScriptFit = "Script Fit"
	PillarLabelHitChance = "Hit Chance"

	ToneGood    = "good"
	ToneNeutral = "neutral"
	ToneWarn    = "warn"
	ToneBad     = "bad"
)

const (
	ruleScriptFit = "script_fit"
	rulePriceVig  = "price_vig"

	v2StackFeatureCap = 64

	// v2CoherentStackCredit is the single script credit for a stack whose legs
	// move together. The copula joint already prices the correlation, so this
	// rewards the build without paying for it twice.
	v2CoherentStackCredit = 3

	// v2HeavySGPCorrTaxPct is the estimated same-game cut at which the ticket
	// earns the Heavy SGP Tax pill. Two neutral same-game legs sit just below it.
	v2HeavySGPCorrTaxPct = 15.0

	// v2DefaultSGPHoldPerLeg is the assumed per-leg book cut on same-game legs.
	v2DefaultSGPHoldPerLeg = 0.07

	v2SpreadStdDev    = 13.45
	v2GameTotalStdDev = 13.80
	v2TeamTotalStdDev = 9.80

	v2NeutralScore    = 75
	v2CapWarnMax      = 84
	v2CapDangerMax    = 72
	v2SevereVigFloor  = 45
	v2LongshotProbMax = 0.25
	v2AssumedVig      = 0.045

	v2MinClampedProb       = 0.01
	v2MaxClampedProb       = 0.99
	v2FallbackProb         = 0.50
	v2DefaultAnytimeTDHold = 0.12
	v2DefaultMaxLeanShift  = 0.04
	v2DefaultNfeloWeight   = 0.70

	leanSourceV2Prop    = "v2 prop model"
	leanSourceNfelo     = "nfelo"
	gateNoteExplainOnly = "Explain-only until it beats real lines"
)

// PriceScoreAnchor maps an edge to a 0-100 Price efficiency score.
type PriceScoreAnchor struct {
	EV    float64
	Score float64
}

// V2Config holds tunable thresholds and band cutoffs for EngineV2.
type V2Config struct {
	Name string

	AnytimeTDTypicalHold float64
	MaxLeanShift         float64
	SpreadMarginStdDev   float64
	GameTotalStdDev      float64
	TeamTotalStdDev      float64

	PriceCurveAnchors []PriceScoreAnchor
	SGPHoldPerLeg     float64

	// PayoutDoublingMin and PayoutDoublingMax clamp D, the number of times a
	// payout doubles. They bound how much a short or long price moves the
	// Price efficiency score.
	PayoutDoublingMin float64
	PayoutDoublingMax float64

	// ReachPointsPerHalving is the points lost per halving below ReachFreeProb.
	// ReachFreeProb is the chance at or above which reach costs nothing, and
	// ReachFloor bounds the component so one long ticket cannot sink the scale.
	ReachPointsPerHalving float64
	ReachFreeProb         float64
	ReachFloor            int

	BandA int
	BandB int
	BandC int
	BandD int
}

// V2Engine implements GradingEngine using calibrated v2 distributional prop
// models, Power-devigged market anchors, QMC Gaussian copula correlation, and
// pluggable ContextOverlay checks.
type V2Engine struct {
	cfg      V2Config
	bundle   *modelv2.ArtifactBundle
	overlays []ContextOverlay
}

type v2LegEval struct {
	grade           LegGrade
	leg             Leg
	game            Game
	role            RoleArchetype
	pred            *modelv2.LegPrediction
	findings        []OverlayFinding
	sharp           SharpQuote
	hasSharp        bool
	linesMatch      bool
	lineEdge        float64
	hasLineEdge     bool
	hasScriptSig    bool
	pricePillar     PillarScore
	scriptPillar    PillarScore
	hitChancePillar PillarScore
}

// DefaultV2Config holds the default production tuning for EngineV2.
var DefaultV2Config = V2Config{
	Name: "v2",

	AnytimeTDTypicalHold: v2DefaultAnytimeTDHold,
	MaxLeanShift:         v2DefaultMaxLeanShift,
	SpreadMarginStdDev:   v2SpreadStdDev,
	GameTotalStdDev:      v2GameTotalStdDev,
	TeamTotalStdDev:      v2TeamTotalStdDev,

	PriceCurveAnchors: []PriceScoreAnchor{
		{EV: 0.02, Score: 92},
		{EV: 0.00, Score: 86},
		{EV: -0.045, Score: 77},
		{EV: -0.09, Score: 67},
		{EV: -0.15, Score: 55},
		{EV: -0.25, Score: 42},
	},
	SGPHoldPerLeg: v2DefaultSGPHoldPerLeg,

	PayoutDoublingMin: v2DefaultDoublingMin,
	PayoutDoublingMax: v2DefaultDoublingMax,

	ReachPointsPerHalving: v2ReachPointsPerHalving,
	ReachFreeProb:         v2ReachFreeProb,
	ReachFloor:            v2ReachFloor,

	BandA: RubricV1.BandA,
	BandB: RubricV1.BandB,
	BandC: RubricV1.BandC,
	BandD: RubricV1.BandD,
}

// NewEngineV2 returns a V2Engine configured with cfg and optional custom
// ContextOverlay functions (defaulting to DefaultContextOverlays when empty),
// loading the embedded model artifact lazily on first evaluation.
func NewEngineV2(cfg V2Config, overlays ...ContextOverlay) *V2Engine {
	return &V2Engine{
		cfg:      cfg,
		overlays: slices.Clone(overlays),
	}
}

// NewEngineV2WithBundle returns a V2Engine bound to an explicit ArtifactBundle,
// useful for deterministic unit tests and ablation runs.
func NewEngineV2WithBundle(cfg V2Config, bundle *modelv2.ArtifactBundle, overlays ...ContextOverlay) *V2Engine {
	return &V2Engine{
		cfg:      cfg,
		bundle:   bundle,
		overlays: slices.Clone(overlays),
	}
}

// Name returns the engine identifier (default "v2").
func (e *V2Engine) Name() string {
	if e != nil && e.cfg.Name != "" {
		return e.cfg.Name
	}
	return DefaultV2Config.Name
}

// ScoreLeg computes the deterministic four-pillar v2 grade, calibrated
// probability, and backwards-compatible factors for a single leg.
func (e *V2Engine) ScoreLeg(leg Leg, games map[string]Game, stats map[string]PlayerStats) LegGrade {
	bundle := e.resolveBundle()
	return e.scoreLegInternal(leg, games, stats, bundle).grade
}

// EvaluateSlip runs v1-compatible slip warnings alongside the four-pillar v2
// per-leg and copula-adjusted slip grade in a single pass.
func (e *V2Engine) EvaluateSlip(legs []Leg, games map[string]Game, stats map[string]PlayerStats) SlipEvaluation {
	warnings := AnalyzeSlip(legs, games, stats)
	bundle := e.resolveBundle()

	legGrades := make([]LegGrade, len(legs))
	evals := make([]v2LegEval, len(legs))
	gradedIdxs := make([]int, 0, len(legs))
	thinIdxs := make([]int, 0, len(legs))
	anyThin := false

	for i, leg := range legs {
		ev := e.scoreLegInternal(leg, games, stats, bundle)
		evals[i] = ev
		legGrades[i] = ev.grade
		if ev.grade.ThinData {
			anyThin = true
			thinIdxs = append(thinIdxs, i)
		}
		if ev.grade.Letter != "" {
			gradedIdxs = append(gradedIdxs, i)
		}
	}

	if anyThin {
		// Thin legs stay out of the fit ticket, but the gradable legs still
		// grade against each other so the group can see which picks fit.
		if len(gradedIdxs) >= 2 {
			est := estimateSlipGroups(legs, evals, gradedIdxs, games, bundle, e.cfg.SGPHoldPerLeg)
			e.attachLegFits(legs, evals, gradedIdxs, legGrades, warnings, est, games, bundle, thinIdxs)
		}
		return SlipEvaluation{
			Warnings: warnings,
			Grade: SlipGrade{
				LegGrades:  legGrades,
				ThinData:   true,
				ThinReason: "Not enough data to grade the whole ticket",
			},
		}
	}

	if len(gradedIdxs) == 0 {
		return SlipEvaluation{
			Warnings: warnings,
			Grade:    SlipGrade{LegGrades: legGrades},
		}
	}

	if len(gradedIdxs) == 1 {
		only := evals[gradedIdxs[0]]
		singleGrade := buildSingleLegSlipGrade(only, legGrades, warnings)
		return SlipEvaluation{
			Warnings: warnings,
			Grade:    singleGrade,
		}
	}

	est := estimateSlipGroups(legs, evals, gradedIdxs, games, bundle, e.cfg.SGPHoldPerLeg)
	e.attachLegFits(legs, evals, gradedIdxs, legGrades, warnings, est, games, bundle, nil)
	slipGrade := e.buildMultiLegSlipGrade(legs, evals, gradedIdxs, legGrades, warnings, est)
	attachFitTicketContext(slipGrade)
	return SlipEvaluation{
		Warnings: warnings,
		Grade:    slipGrade,
	}
}

func (e *V2Engine) resolveBundle() *modelv2.ArtifactBundle {
	if e != nil && e.bundle != nil {
		return e.bundle
	}
	bundle, err := modelv2.LoadEmbedded()
	if err != nil {
		return nil
	}
	return bundle
}

func (e *V2Engine) scoreLegInternal(
	leg Leg,
	games map[string]Game,
	stats map[string]PlayerStats,
	bundle *modelv2.ArtifactBundle,
) v2LegEval {
	if leg.Market == marketOther || leg.GameID == "" {
		return v2LegEval{grade: LegGrade{LegID: leg.ID}, leg: leg}
	}
	game, ok := games[leg.GameID]
	if !ok {
		return v2LegEval{grade: LegGrade{LegID: leg.ID}, leg: leg}
	}

	ps, hasPS := stats[leg.PlayerID]
	role := resolveLegRole(leg, ps, hasPS)
	fairRef, sharp, hasSharp, linesMatch, lineEdge, hasLineEdge := resolveFairRef(leg, game, e.cfg)
	vegasImpliedProb := parlay.ImpliedProb(leg.Odds)
	if fairRef.Source == FairSourceNone {
		thinReason := thinReasonForLeg(leg)
		return v2LegEval{
			leg:  leg,
			game: game,
			role: role,
			grade: LegGrade{
				LegID:            leg.ID,
				FairRef:          fairRef,
				ThinData:         true,
				ThinReason:       thinReason,
				VegasImpliedProb: vegasImpliedProb,
				Diagnostics:      buildThinLegDiagnostics(thinReason, vegasImpliedProb),
			},
		}
	}

	var (
		pred         *modelv2.LegPrediction
		pm           modelv2.DistModelArtifact
		hasPropModel bool
		findings     []OverlayFinding
	)
	market := normalizeSharpMarket(leg.Market)

	if bundle != nil {
		if pm, hasPropModel = bundle.PropModel(market); hasPropModel {
			p, f, okPred := e.predictPropLeg(
				bundle,
				pm,
				leg,
				game,
				stats,
				ps,
				hasPS,
				role,
				fairRef.Prob,
				hasSharp && linesMatch,
			)
			if okPred {
				pred = &p
				findings = f
			}
		}
	}
	if pred == nil {
		findings = EvaluateOverlays(leg, game, stats, nil, e.overlays...)
	}

	uncertain := HasHeightenedUncertainty(findings)
	calibratedProb, lean := resolveLegLeanAndProb(leg, game, market, fairRef, bundle, pm, pred, findings, e.cfg)
	marketProb := 0.0
	if hasSharp {
		marketProb = fairRef.Prob
	}

	pricePillar, price := scoreLegPriceVigPillar(
		leg,
		calibratedProb,
		sharp,
		hasSharp,
		lineEdge,
		hasLineEdge,
		e.cfg,
	)
	scriptPillar, hasScriptSig := scoreLegScriptFitPillar(leg, game)
	hitChancePillar := scoreHitChancePillar(calibratedProb)
	ctxFactors, hasUnpricedDanger, hasUnpricedWarn := extractUnpricedFactors(findings)

	reach := reachPointsFor(calibratedProb, e.cfg)
	subtotal := price.Points + reach
	score := subtotal
	capNote := ""
	switch {
	case hasUnpricedDanger:
		score = min(score, v2CapDangerMax)
		capNote = "an unpriced market warning outranks the price."
	case price.Points < v2SevereVigFloor:
		score = min(score, v2CapDangerMax)
		capNote = "the price stays steep even after scaling."
	case hasUnpricedWarn:
		score = min(score, v2CapWarnMax)
		capNote = "an unpriced heads-up sits on the pick."
	case fairRef.Source == FairSourceOneWayEst:
		score = min(score, v2CapWarnMax)
		capNote = "the price leans on a typical book cut."
	}
	score = clampInt(score, 0, 100)
	breakdown := buildLegBreakdown(
		price,
		0,
		"",
		reach,
		reachLine(reach, calibratedProb, false),
		score,
		subtotal,
		capNote,
		e.cfg,
	)
	factors := buildLegGradeFactors(
		leg,
		calibratedProb,
		sharp,
		hasSharp,
		linesMatch,
		lineEdge,
		hasLineEdge,
		pricePillar,
		scriptPillar,
		hasScriptSig,
		ctxFactors,
		score,
	)

	fairNoVigProb := marketProb
	rawModelProb := resolveRawModelProb(leg, game, pred, e.cfg)

	ev := v2LegEval{
		leg:             leg,
		game:            game,
		role:            role,
		pred:            pred,
		findings:        findings,
		sharp:           sharp,
		hasSharp:        hasSharp,
		linesMatch:      linesMatch,
		lineEdge:        lineEdge,
		hasLineEdge:     hasLineEdge,
		hasScriptSig:    hasScriptSig,
		pricePillar:     pricePillar,
		scriptPillar:    scriptPillar,
		hitChancePillar: hitChancePillar,
		grade: LegGrade{
			LegID:            leg.ID,
			Letter:           letterForScore(score, e.cfg),
			Score:            score,
			Breakdown:        breakdown,
			Factors:          factors,
			Pillars:          []PillarScore{pricePillar, scriptPillar, hitChancePillar},
			CalibratedProb:   calibratedProb,
			MarketProb:       marketProb,
			RawModelProb:     rawModelProb,
			VegasImpliedProb: vegasImpliedProb,
			FairNoVigProb:    fairNoVigProb,
			FairRef:          fairRef,
			Lean:             lean,
			Uncertain:        uncertain,
		},
	}
	ev.grade.Diagnostics = buildLegDiagnostics(ev, rawModelProb, vegasImpliedProb, fairNoVigProb, e.cfg)
	return ev
}

func (e *V2Engine) predictPropLeg(
	bundle *modelv2.ArtifactBundle,
	pm modelv2.DistModelArtifact,
	leg Leg,
	game Game,
	stats map[string]PlayerStats,
	ps PlayerStats,
	hasPS bool,
	role RoleArchetype,
	exactMarketProb float64,
	linesMatch bool,
) (modelv2.LegPrediction, []OverlayFinding, bool) {
	if _, err := propPredictionLine(leg); err != nil {
		return modelv2.LegPrediction{}, nil, false
	}

	var rawStack [v2StackFeatureCap]float64
	var shrunkStack [v2StackFeatureCap]float64
	var rawBuf, shrunkBuf []float64
	n := len(pm.FeatureNames)
	if n <= v2StackFeatureCap {
		rawBuf = rawStack[:n]
		shrunkBuf = shrunkStack[:n]
	} else {
		rawBuf = make([]float64, n)
		shrunkBuf = make([]float64, n)
	}

	gamesPlayed := populateFeatureSlice(rawBuf, pm.FeatureNames, leg, game, ps, hasPS, role)
	if !propInputsAdequate(hasPS, gamesPlayed, rawBuf) {
		return modelv2.LegPrediction{}, nil, false
	}
	var shrunk []float64
	if prior, hasPrior := bundle.LookupPrior(pm.Market, string(role), ps.Position); hasPrior {
		shrunk = modelv2.ShrinkFeatureSlice(shrunkBuf, rawBuf, pm.FeatureNames, gamesPlayed, prior)
	} else {
		shrunk = rawBuf
	}

	marketInput := 0.0
	if linesMatch {
		marketInput = exactMarketProb
	}

	predLeg := leg
	if predLeg.Market == marketAnytimeTD && strings.TrimSpace(predLeg.Side) == "" {
		predLeg.Side = sideYes
	}

	pred, findings, err := PredictLegWithOverlays(
		pm,
		shrunk,
		predLeg,
		game,
		stats,
		marketInput,
		e.overlays...,
	)
	if err != nil {
		return modelv2.LegPrediction{}, nil, false
	}
	return pred, findings, true
}

func resolveLegRole(leg Leg, ps PlayerStats, hasPS bool) RoleArchetype {
	if hasPS && ps.Role != RoleUnknown {
		return ps.Role
	}
	if hasPS {
		switch db.NormalizePosition(ps.Position) {
		case "QB":
			return RoleQB
		case "WR":
			return RoleWR2
		case "RB":
			return RoleRB2
		case "TE":
			return RoleTE1
		}
	}
	switch normalizeSharpMarket(leg.Market) {
	case marketPassYds, marketPassTDs:
		return RoleQB
	case marketRushYds, marketRushRecYds, marketRushAtt:
		return RoleRB2
	case marketRecYds, marketReceptions:
		return RoleWR2
	default:
		return RoleUnknown
	}
}

func populateFeatureSlice(
	dst []float64,
	names []string,
	leg Leg,
	game Game,
	ps PlayerStats,
	hasPS bool,
	role RoleArchetype,
) int {
	gamesPlayed := 0
	var ewma *PlayerEWMAUsage
	if hasPS && ps.EWMA != nil {
		ewma = ps.EWMA
		gamesPlayed = ewma.GamesPlayed
	} else if hasPS {
		if g := ps.Games[leg.Market]; len(g) > 0 {
			gamesPlayed = len(g)
		}
		if ps.Usage != nil && len(ps.Usage.Weeks) > gamesPlayed {
			gamesPlayed = len(ps.Usage.Weeks)
		}
	}

	teamSpread, hasSpread := resolveTeamSpread(leg, game)
	gameTotal, hasTotal := resolveGameTotal(game)
	teamImplied, oppImplied, hasImplied := resolveImpliedTotals(leg, game, teamSpread, hasSpread, gameTotal, hasTotal)
	teamEPA := game.TeamEPA(leg.Team)
	oppEPA := game.OpponentEPA(leg.Team)
	roleDef := game.OpponentRoleDefense(leg.Team, role)

	for i, name := range names {
		dst[i] = evalFeatureValue(
			name,
			leg,
			game,
			ps,
			hasPS,
			ewma,
			gamesPlayed,
			role,
			roleDef,
			teamEPA,
			oppEPA,
			teamSpread,
			hasSpread,
			gameTotal,
			hasTotal,
			teamImplied,
			oppImplied,
			hasImplied,
		)
	}
	return gamesPlayed
}

func evalFeatureValue(
	name string,
	leg Leg,
	game Game,
	ps PlayerStats,
	hasPS bool,
	ewma *PlayerEWMAUsage,
	gamesPlayed int,
	role RoleArchetype,
	roleDef *RoleDefenseProfile,
	teamEPA, oppEPA *TeamDefenseProfile,
	teamSpread float64,
	hasSpread bool,
	gameTotal float64,
	hasTotal bool,
	teamImplied, oppImplied float64,
	hasImplied bool,
) float64 {
	if v, ok := evalScriptLineFeature(
		name,
		leg,
		gamesPlayed,
		teamSpread,
		hasSpread,
		gameTotal,
		hasTotal,
		teamImplied,
		oppImplied,
		hasImplied,
	); ok {
		return v
	}
	if v, ok := evalDefenseFeature(name, role, roleDef, teamEPA, oppEPA); ok {
		return v
	}
	if v, ok := evalWeatherFeature(name, game); ok {
		return v
	}
	return evalEWMAFeature(name, leg.Market, ps, hasPS, ewma)
}

func evalScriptLineFeature(
	name string,
	leg Leg,
	gamesPlayed int,
	teamSpread float64,
	hasSpread bool,
	gameTotal float64,
	hasTotal bool,
	teamImplied, oppImplied float64,
	hasImplied bool,
) (float64, bool) {
	switch name {
	case modelv2.FeatGamesPlayed:
		return float64(gamesPlayed), true
	case modelv2.FeatTeamSpread:
		if hasSpread {
			return teamSpread, true
		}
		return math.NaN(), true
	case modelv2.FeatAbsSpread:
		if hasSpread {
			return math.Abs(teamSpread), true
		}
		return math.NaN(), true
	case modelv2.FeatGameTotal:
		if hasTotal {
			return gameTotal, true
		}
		return math.NaN(), true
	case modelv2.FeatTeamImpliedTotal:
		if hasImplied {
			return teamImplied, true
		}
		return math.NaN(), true
	case modelv2.FeatOppImpliedTotal:
		if hasImplied {
			return oppImplied, true
		}
		return math.NaN(), true
	case modelv2.FeatLine:
		if leg.Line != nil {
			return *leg.Line, true
		}
		return math.NaN(), true
	default:
		return 0, false
	}
}

func evalDefenseFeature(
	name string,
	role RoleArchetype,
	roleDef *RoleDefenseProfile,
	teamEPA, oppEPA *TeamDefenseProfile,
) (float64, bool) {
	switch name {
	case modelv2.FeatOppRoleYdsAllowed:
		if roleDef != nil && roleDef.Games > 0 {
			return rolePrimaryYdsAllowed(role, roleDef), true
		}
		return math.NaN(), true
	case modelv2.FeatOppRoleReceptionsAllowed:
		if roleDef != nil && roleDef.Games > 0 {
			return roleDef.ReceptionsAllowed, true
		}
		return math.NaN(), true
	case modelv2.FeatOppRoleTDsAllowed:
		if roleDef != nil && roleDef.Games > 0 {
			return rolePrimaryTDsAllowed(role, roleDef), true
		}
		return math.NaN(), true
	case modelv2.FeatOppRoleEPAAllowed:
		if roleDef != nil && roleDef.Games > 0 {
			return roleDef.TotalEPAAllowed, true
		}
		return math.NaN(), true
	case modelv2.FeatOppDefPassEPAAllowed:
		if isTeamDefensePopulated(oppEPA) {
			return oppEPA.DefPassEPAAllowed, true
		}
		return math.NaN(), true
	case modelv2.FeatOppDefRushEPAAllowed:
		if isTeamDefensePopulated(oppEPA) {
			return oppEPA.DefRushEPAAllowed, true
		}
		return math.NaN(), true
	case modelv2.FeatTeamPlaysPerGame:
		if teamEPA != nil && teamEPA.PlaysPerGame > 0 {
			return teamEPA.PlaysPerGame, true
		}
		return math.NaN(), true
	case modelv2.FeatTeamPassRate:
		if teamEPA != nil && teamEPA.PlaysPerGame > 0 {
			return teamEPA.PassRate, true
		}
		return math.NaN(), true
	default:
		return 0, false
	}
}

func evalWeatherFeature(name string, game Game) (float64, bool) {
	switch name {
	case modelv2.FeatIsIndoor:
		if game.Indoor {
			return 1.0, true
		}
		return 0.0, true
	case modelv2.FeatWindMPH:
		if game.Indoor {
			return 0.0, true
		}
		if game.Weather != nil {
			return game.Weather.WindMPH, true
		}
		return math.NaN(), true
	case modelv2.FeatPrecipIn:
		if game.Indoor {
			return 0.0, true
		}
		if game.Weather != nil {
			return game.Weather.PrecipIn, true
		}
		return math.NaN(), true
	case modelv2.FeatTempF:
		if game.Indoor {
			return 70.0, true
		}
		if game.Weather != nil && game.Weather.TempF != 0 {
			return game.Weather.TempF, true
		}
		return math.NaN(), true
	default:
		return 0, false
	}
}

func evalEWMAFeature(
	name, market string,
	ps PlayerStats,
	hasPS bool,
	ewma *PlayerEWMAUsage,
) float64 {
	if ewma != nil {
		if v, ok := evalEWMAUsageField(name, ewma); ok {
			return v
		}
		if v, ok := evalEWMAProdField(name, ewma); ok {
			return v
		}
	}
	if !hasPS {
		return math.NaN()
	}
	return evalFallbackEWMAFeature(name, market, ps)
}

func evalEWMAUsageField(name string, ewma *PlayerEWMAUsage) (float64, bool) {
	switch name {
	case modelv2.FeatEWMAOffensePct:
		return ewma.OffensePct, true
	case modelv2.FeatEWMATargetShare:
		return ewma.TargetShare, true
	case modelv2.FeatEWMAAirYardsShare:
		return ewma.AirYardsShare, true
	case modelv2.FeatEWMAWOPR:
		return ewma.WOPR, true
	case modelv2.FeatEWMACarryShare:
		return ewma.CarryShare, true
	case modelv2.FeatEWMAPassAtt:
		return ewma.PassAtt, true
	case modelv2.FeatEWMACarries:
		return ewma.Carries, true
	case modelv2.FeatEWMATargets:
		return ewma.Targets, true
	case modelv2.FeatEWMAReceptions:
		return ewma.Receptions, true
	case modelv2.FeatEWMARZOpps:
		return ewma.RZOpps, true
	case modelv2.FeatEWMATotalEPA:
		return ewma.TotalEPA, true
	case modelv2.FeatEWMACPOE:
		return ewma.CPOE, true
	default:
		return 0, false
	}
}

func evalEWMAProdField(name string, ewma *PlayerEWMAUsage) (float64, bool) {
	switch name {
	case modelv2.FeatEWMAPassYds:
		return ewma.PassYds, true
	case modelv2.FeatEWMARushYds:
		return ewma.RushYds, true
	case modelv2.FeatEWMARecYds:
		return ewma.RecYds, true
	case modelv2.FeatEWMAPassTDs:
		return ewma.PassTDs, true
	case modelv2.FeatEWMARushTDs:
		return ewma.RushTDs, true
	case modelv2.FeatEWMARecTDs:
		return ewma.RecTDs, true
	case modelv2.FeatEWMAExpPassYds:
		return ewma.ExpPassYds, true
	case modelv2.FeatEWMAExpRushYds:
		return ewma.ExpRushYds, true
	case modelv2.FeatEWMAExpRecYds:
		return ewma.ExpRecYds, true
	case modelv2.FeatEWMAExpReceptions:
		return ewma.ExpReceptions, true
	case modelv2.FeatEWMAExpPassTDs:
		return ewma.ExpPassTDs, true
	case modelv2.FeatEWMAExpRushTDs:
		return ewma.ExpRushTDs, true
	case modelv2.FeatEWMAExpRecTDs:
		return ewma.ExpRecTDs, true
	default:
		return 0, false
	}
}

func evalFallbackEWMAFeature(name, market string, ps PlayerStats) float64 {
	if ps.Usage != nil {
		switch name {
		case modelv2.FeatEWMAOffensePct:
			if v := ps.Usage.EffectiveSnapAvg(); v > 0 {
				return v
			}
		case modelv2.FeatEWMATargetShare:
			if v := ps.Usage.EffectiveTargetShare(); v > 0 {
				return v
			}
		case modelv2.FeatEWMAWOPR:
			if v := ps.Usage.RecentWOPR(); v > 0 {
				return v
			}
		case modelv2.FeatEWMACarries:
			if v := ps.Usage.AverageCarries(); v > 0 {
				return v
			}
		}
	}

	if gameVals := ps.Games[market]; len(gameVals) > 0 {
		switch {
		case name == modelv2.FeatEWMAPassYds && market == marketPassYds,
			name == modelv2.FeatEWMARushYds && market == marketRushYds,
			name == modelv2.FeatEWMARecYds && market == marketRecYds,
			name == modelv2.FeatEWMAReceptions && market == marketReceptions,
			name == modelv2.FeatEWMAPassTDs && market == marketPassTDs,
			name == modelv2.FeatEWMACarries && market == marketRushAtt:
			return ComputeEWMA(gameVals, EWMAHalfLifeWeeks)
		}
	}

	return math.NaN()
}

func rolePrimaryTDsAllowed(role RoleArchetype, prof *RoleDefenseProfile) float64 {
	if prof == nil {
		return 0
	}
	switch role {
	case RoleQB:
		return prof.PassTDsAllowed
	case RoleRB1, RoleRB2:
		return prof.RushTDsAllowed + prof.RecTDsAllowed
	case RoleWR1, RoleWR2, RoleTE1:
		return prof.RecTDsAllowed
	default:
		return 0
	}
}

func isTeamDefensePopulated(prof *TeamDefenseProfile) bool {
	if prof == nil {
		return false
	}
	return prof.PlaysPerGame > 0 || prof.DefPassEPAAllowed != 0 || prof.DefRushEPAAllowed != 0
}

func resolveTeamSpread(leg Leg, game Game) (float64, bool) {
	if game.MarketScript.HasSpread {
		switch {
		case strings.EqualFold(leg.Team, game.Home):
			return game.MarketScript.HomeSpread, true
		case strings.EqualFold(leg.Team, game.Away):
			return -game.MarketScript.HomeSpread, true
		}
	}
	return game.ModelSpread(leg.Team)
}

func resolveGameTotal(game Game) (float64, bool) {
	if game.MarketScript.HasTotal && game.MarketScript.GameTotal > 0 {
		return game.MarketScript.GameTotal, true
	}
	return 0, false
}

func resolveImpliedTotals(
	leg Leg,
	game Game,
	teamSpread float64,
	hasSpread bool,
	gameTotal float64,
	hasTotal bool,
) (teamImplied, oppImplied float64, ok bool) {
	if !hasSpread || !hasTotal {
		return 0, 0, false
	}
	if game.MarketScript.HasSpread && game.MarketScript.HasTotal {
		switch {
		case strings.EqualFold(leg.Team, game.Home):
			return game.MarketScript.HomeImpliedTotal, game.MarketScript.AwayImpliedTotal, true
		case strings.EqualFold(leg.Team, game.Away):
			return game.MarketScript.AwayImpliedTotal, game.MarketScript.HomeImpliedTotal, true
		}
	}
	return (gameTotal - teamSpread) / 2, (gameTotal + teamSpread) / 2, true
}

// ResolveFairRef resolves the market-grounded fair probability reference for one
// leg against its pre-kickoff game benchmarks using DefaultV2Config.
func ResolveFairRef(leg Leg, game Game) FairRef {
	ref, _, _, _, _, _ := resolveFairRef(leg, game, DefaultV2Config)
	return ref
}

func resolveFairRef(
	leg Leg,
	game Game,
	cfg V2Config,
) (ref FairRef, sharp SharpQuote, hasSharp, linesMatch bool, lineEdge float64, hasLineEdge bool) {
	key := sharpKeyForLeg(leg)
	lineKey := makeSharpLineKey(key, leg.Line)
	market := normalizeSharpMarket(leg.Market)

	// 1. Tier 1/2 sharp (exact line first, then game-line shift).
	if ref, sharp, linesMatch, lineEdge, hasLineEdge, ok := resolveSharpTier12Ref(
		leg, game, key, lineKey, market, cfg,
	); ok {
		return ref, sharp, true, linesMatch, lineEdge, hasLineEdge
	}

	// 2. Tier 3 consensus at the leg's line.
	if ref, sharp, ok := resolveExactTierRef(leg, game, key, lineKey, sharpTier3, FairSourceConsensus); ok {
		return ref, sharp, true, true, 0, false
	}

	// 3. Tier 4 same-book two-way de-vig at the leg's line.
	if ref, sharp, ok := resolveExactTierRef(leg, game, key, lineKey, sharpTier4, FairSourceTwoWay); ok {
		return ref, sharp, true, true, 0, false
	}

	// 4. One-sided estimate for ANYTIME_TD from typical hold.
	if ref, ok := resolveAnytimeTDEstRef(leg, market, cfg); ok {
		return ref, SharpQuote{}, false, false, 0, false
	}

	return FairRef{Source: FairSourceNone}, SharpQuote{}, false, false, 0, false
}

func resolveSharpTier12Ref(
	leg Leg,
	game Game,
	key SharpKey,
	lineKey SharpLineKey,
	market string,
	cfg V2Config,
) (ref FairRef, sharp SharpQuote, linesMatch bool, lineEdge float64, hasLineEdge, ok bool) {
	if sq, found := game.SharpByLine[lineKey]; found && (sq.Tier == sharpTier1 || sq.Tier == sharpTier2) {
		if p := pickQuoteProb(sq); p > 0 {
			return FairRef{
				Prob:   p,
				Source: FairSourceSharp,
				Label:  sharpSourceLabel(sq),
				Line:   sq.Line,
			}, sq, true, 0, false, true
		}
	}
	sq, found := game.Sharp[key]
	if !found || (sq.Tier != sharpTier1 && sq.Tier != sharpTier2) {
		return FairRef{}, SharpQuote{}, false, 0, false, false
	}
	p := pickQuoteProb(sq)
	if p <= 0 {
		return FairRef{}, SharpQuote{}, false, 0, false, false
	}
	if linesExactMatch(leg.Line, sq.Line) {
		return FairRef{
			Prob:   p,
			Source: FairSourceSharp,
			Label:  sharpSourceLabel(sq),
			Line:   sq.Line,
		}, sq, true, 0, false, true
	}
	if !db.IsPlayerMarket(market) && leg.Line != nil && sq.Line != nil {
		edge := computeSharpLineEdge(market, leg.Side, *leg.Line, *sq.Line)
		if adj := adjustGameLineProb(market, p, edge, cfg); adj > 0 && adj < 1 {
			return FairRef{
				Prob:     adj,
				Source:   FairSourceSharp,
				Label:    sharpSourceLabel(sq),
				Line:     sq.Line,
				Adjusted: true,
			}, sq, false, edge, true, true
		}
	}
	return FairRef{}, SharpQuote{}, false, 0, false, false
}

func resolveExactTierRef(
	leg Leg,
	game Game,
	key SharpKey,
	lineKey SharpLineKey,
	tier int,
	source FairSource,
) (FairRef, SharpQuote, bool) {
	if sq, ok := game.SharpByLine[lineKey]; ok && sq.Tier == tier {
		if p := pickQuoteProb(sq); p > 0 {
			label := sq.Source
			if source == FairSourceConsensus {
				label = sharpSourceLabel(sq)
			}
			return FairRef{Prob: p, Source: source, Label: label, Line: sq.Line}, sq, true
		}
	}
	if sq, ok := game.Sharp[key]; ok && sq.Tier == tier && linesExactMatch(leg.Line, sq.Line) {
		if p := pickQuoteProb(sq); p > 0 {
			label := sq.Source
			if source == FairSourceConsensus {
				label = sharpSourceLabel(sq)
			}
			return FairRef{Prob: p, Source: source, Label: label, Line: sq.Line}, sq, true
		}
	}
	return FairRef{}, SharpQuote{}, false
}

func resolveAnytimeTDEstRef(leg Leg, market string, cfg V2Config) (FairRef, bool) {
	if market != marketAnytimeTD || leg.Odds == 0 {
		return FairRef{}, false
	}
	raw := parlay.ImpliedProb(leg.Odds)
	if raw <= 0 || raw >= 1 {
		return FairRef{}, false
	}
	hold := cfg.AnytimeTDTypicalHold
	if hold <= 0 {
		hold = v2DefaultAnytimeTDHold
	}
	p := clampProb(raw/(1+hold), v2MinClampedProb, v2MaxClampedProb)
	return FairRef{
		Prob:   p,
		Source: FairSourceOneWayEst,
		Label:  "typical ATD book cut",
		Line:   leg.Line,
	}, true
}

func pickQuoteProb(sq SharpQuote) float64 {
	p := sq.PowerFairProb
	if !(p > 0 && p < 1) {
		p = sq.FairProb
	}
	if !(p > 0 && p < 1) {
		return 0
	}
	return clampProb(p, v2MinClampedProb, v2MaxClampedProb)
}

func linesExactMatch(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a != nil && b != nil {
		return math.Abs(*a-*b) <= lineMatchEpsilon
	}
	return false
}

func thinReasonForLeg(leg Leg) string {
	if leg.Line != nil {
		return fmt.Sprintf("No two-sided price at %g", *leg.Line)
	}
	return "No two-sided price available"
}

func computeSharpLineEdge(market, side string, legLine, sharpLine float64) float64 {
	switch {
	case market == marketSpread:
		return legLine - sharpLine
	case strings.EqualFold(strings.TrimSpace(side), sideOver):
		return sharpLine - legLine
	case strings.EqualFold(strings.TrimSpace(side), sideUnder):
		return legLine - sharpLine
	default:
		return 0
	}
}

func adjustGameLineProb(market string, sharpProb, lineEdge float64, cfg V2Config) float64 {
	var stdDev float64
	switch market {
	case marketSpread:
		stdDev = cfg.SpreadMarginStdDev
	case marketTotal:
		stdDev = cfg.GameTotalStdDev
	case marketTeamTotal:
		stdDev = cfg.TeamTotalStdDev
	default:
		return 0
	}
	if stdDev <= 0 {
		return 0
	}
	z := modelv2.NormInv(clampProb(sharpProb, v2MinClampedProb, v2MaxClampedProb))
	return clampProb(modelv2.NormCDF(z+lineEdge/stdDev), v2MinClampedProb, v2MaxClampedProb)
}

func propInputsAdequate(hasPS bool, gamesPlayed int, rawFeatures []float64) bool {
	if !hasPS || gamesPlayed < 1 || len(rawFeatures) == 0 {
		return false
	}
	nonNaN := 0
	for _, v := range rawFeatures {
		if !math.IsNaN(v) {
			nonNaN++
		}
	}
	return nonNaN*4 >= len(rawFeatures)*3
}

func resolveLegLeanAndProb(
	leg Leg,
	game Game,
	market string,
	fairRef FairRef,
	bundle *modelv2.ArtifactBundle,
	pm modelv2.DistModelArtifact,
	pred *modelv2.LegPrediction,
	findings []OverlayFinding,
	cfg V2Config,
) (float64, *ModelLean) {
	calibratedProb := fairRef.Prob
	sideLabel, oppLabel := leanSideLabels(leg, game)
	if pred != nil {
		mg, passed := lookupMarketGate(bundle, market)
		lean := &ModelLean{
			Market:       market,
			Side:         sideLabel,
			OppositeSide: oppLabel,
			ModelProb:    clampProb(pred.ModelProb, v2MinClampedProb, v2MaxClampedProb),
			FairProb:     fairRef.Prob,
			Source:       leanSourceV2Prop,
			CountsToward: passed,
			GateNote:     formatGateNote(mg, passed),
		}
		if passed {
			candidate := pred.CalibratedProb
			if pred.MarketProb <= 0 {
				wEff := min(1.0, max(0.0, pm.MarketBlendWeight+UncertaintyBoost(findings)))
				candidate = wEff*fairRef.Prob + (1.0-wEff)*pred.CalibratedProb
			}
			calibratedProb = applyMaxLeanShift(fairRef.Prob, candidate, cfg.MaxLeanShift)
		}
		return calibratedProb, lean
	}

	if market == marketSpread || market == marketML {
		if nfeloProb := resolveNfeloLeanProb(leg, game, cfg); nfeloProb > 0 && nfeloProb < 1 {
			gateKey := "nfelo:" + market
			mg, passed := lookupMarketGate(bundle, gateKey)
			lean := &ModelLean{
				Market:       gateKey,
				Side:         sideLabel,
				OppositeSide: oppLabel,
				ModelProb:    nfeloProb,
				FairProb:     fairRef.Prob,
				Source:       leanSourceNfelo,
				CountsToward: passed,
				GateNote:     formatGateNote(mg, passed),
			}
			if passed {
				wEff := min(1.0, max(0.0, v2DefaultNfeloWeight+UncertaintyBoost(findings)))
				candidate := wEff*fairRef.Prob + (1.0-wEff)*nfeloProb
				calibratedProb = applyMaxLeanShift(fairRef.Prob, candidate, cfg.MaxLeanShift)
			}
			return calibratedProb, lean
		}
	}

	return calibratedProb, nil
}

func leanSideLabels(leg Leg, game Game) (string, string) {
	switch strings.ToUpper(strings.TrimSpace(leg.Side)) {
	case "OVER":
		return "Over", "Under"
	case "UNDER":
		return "Under", "Over"
	case "YES":
		return "Yes", "No"
	case "TEAM":
		team := strings.TrimSpace(leg.Team)
		opp := ""
		if team != "" {
			switch {
			case strings.EqualFold(team, game.Home):
				opp = strings.TrimSpace(game.Away)
			case strings.EqualFold(team, game.Away):
				opp = strings.TrimSpace(game.Home)
			}
		}
		return team, opp
	default:
		return "", ""
	}
}

func resolveNfeloLeanProb(leg Leg, game Game, cfg V2Config) float64 {
	market := normalizeSharpMarket(leg.Market)
	switch market {
	case marketML:
		if p, ok := game.ModelWinProb(leg.Team); ok && p > 0 && p < 1 {
			return clampProb(p, v2MinClampedProb, v2MaxClampedProb)
		}
	case marketSpread:
		if leg.Line != nil && cfg.SpreadMarginStdDev > 0 {
			if modelSpread, ok := game.ModelSpread(leg.Team); ok {
				cushion := *leg.Line - modelSpread
				return clampProb(modelv2.NormCDF(cushion/cfg.SpreadMarginStdDev), v2MinClampedProb, v2MaxClampedProb)
			}
		}
	}
	return 0
}

func lookupMarketGate(bundle *modelv2.ArtifactBundle, market string) (modelv2.MarketGate, bool) {
	if bundle == nil || bundle.Gates == nil || !bundle.Gates.MatchesArtifact(bundle.SHA256) {
		return modelv2.MarketGate{}, false
	}
	return bundle.Gates.MarketPassed(market)
}

func applyMaxLeanShift(fairProb, candidate, maxShift float64) float64 {
	if maxShift <= 0 {
		return fairProb
	}
	shift := min(maxShift, max(-maxShift, candidate-fairProb))
	return clampProb(fairProb+shift, v2MinClampedProb, v2MaxClampedProb)
}

func formatGateNote(mg modelv2.MarketGate, passed bool) string {
	if !passed {
		return gateNoteExplainOnly
	}
	if mg.Provenance.Samples > 0 {
		if weeks := formatGateWeeks(mg.Provenance.Weeks); weeks != "" {
			return fmt.Sprintf("Passed real-line check on %d legs (%s)", mg.Provenance.Samples, weeks)
		}
		return fmt.Sprintf("Passed real-line check on %d legs", mg.Provenance.Samples)
	}
	return "Passed real-line check"
}

func formatGateWeeks(weeks []string) string {
	if len(weeks) == 0 {
		return ""
	}
	first := extractWeekNumber(weeks[0])
	last := extractWeekNumber(weeks[len(weeks)-1])
	if first != "" && last != "" {
		if first == last {
			return "Wk " + first
		}
		return "Wk " + first + "–" + last
	}
	if len(weeks) == 1 {
		return weeks[0]
	}
	return weeks[0] + "–" + weeks[len(weeks)-1]
}

func extractWeekNumber(week string) string {
	idx := strings.LastIndex(week, "-")
	if idx < 0 || idx+1 >= len(week) {
		return ""
	}
	return week[idx+1:]
}

func resolveRawModelProb(leg Leg, game Game, pred *modelv2.LegPrediction, cfg V2Config) float64 {
	if pred != nil && pred.ModelProb > 0 && pred.ModelProb < 1 {
		return clampProb(pred.ModelProb, v2MinClampedProb, v2MaxClampedProb)
	}
	if p := resolveGameLineModelProb(leg, game, cfg); p > 0 && p < 1 {
		return clampProb(p, v2MinClampedProb, v2MaxClampedProb)
	}
	return 0
}

func resolveGameLineModelProb(leg Leg, game Game, cfg V2Config) float64 {
	market := normalizeSharpMarket(leg.Market)
	switch market {
	case marketML:
		if p, ok := game.ModelWinProb(leg.Team); ok && p > 0 && p < 1 {
			return p
		}
	case marketSpread:
		if leg.Line != nil {
			if modelSpread, ok := game.ModelSpread(leg.Team); ok {
				cushion := *leg.Line - modelSpread
				return clampProb(modelv2.NormCDF(cushion/cfg.SpreadMarginStdDev), v2MinClampedProb, v2MaxClampedProb)
			}
		}
	case marketTotal:
		if leg.Line != nil && game.MarketScript.HasTotal && game.MarketScript.GameTotal > 0 {
			diff := game.MarketScript.GameTotal - *leg.Line
			if isNegativeSide(leg.Side) {
				diff = -diff
			}
			return clampProb(modelv2.NormCDF(diff/cfg.GameTotalStdDev), v2MinClampedProb, v2MaxClampedProb)
		}
	case marketTeamTotal:
		if leg.Line != nil && game.MarketScript.HasSpread && game.MarketScript.HasTotal {
			teamImp, _, ok := resolveImpliedTotals(
				leg,
				game,
				game.MarketScript.HomeSpread,
				true,
				game.MarketScript.GameTotal,
				true,
			)
			if ok {
				diff := teamImp - *leg.Line
				if isNegativeSide(leg.Side) {
					diff = -diff
				}
				return clampProb(modelv2.NormCDF(diff/cfg.TeamTotalStdDev), v2MinClampedProb, v2MaxClampedProb)
			}
		}
	}
	return 0
}

func scoreLegPriceVigPillar(
	leg Leg,
	fairProb float64,
	sharp SharpQuote,
	hasSharp bool,
	lineEdge float64,
	hasLineEdge bool,
	cfg V2Config,
) (PillarScore, priceEval) {
	if leg.Odds == 0 {
		price := priceEval{Points: v2NeutralScore}
		return PillarScore{
			Key:     PillarPriceVig,
			Label:   PillarLabelPriceVig,
			Score:   v2NeutralScore,
			Tone:    ToneNeutral,
			Summary: "No retail odds listed to compare against fair value.",
			Reasons: []string{"No retail odds listed to check price against."},
		}, price
	}

	price := evalLegPrice(leg, fairProb, cfg)
	ev := price.EV
	score := price.Points

	fairAmerican := parlay.DecimalToAmerican(1 / clampProb(fairProb, v2MinClampedProb, v2MaxClampedProb))
	reasons := make([]string, 0, 3)

	switch {
	case ev >= 0.025:
		reasons = append(reasons, fmt.Sprintf(
			"Getting %s vs. fair price near %s.",
			americanOddsText(leg.Odds),
			americanOddsText(fairAmerican),
		))
	case ev >= -0.02:
		reasons = append(reasons, fmt.Sprintf(
			"Fairly priced at %s near fair value (%s).",
			americanOddsText(leg.Odds),
			americanOddsText(fairAmerican),
		))
	case ev >= -0.055:
		if leg.Odds == -110 {
			reasons = append(reasons, "Standard -110 vig near fair market price.")
		} else {
			reasons = append(reasons, fmt.Sprintf(
				"Paying %s vs. fair price near %s.",
				americanOddsText(leg.Odds),
				americanOddsText(fairAmerican),
			))
		}
	default:
		reasons = append(reasons, fmt.Sprintf(
			"Paying %s vs. fair price near %s — steep juice.",
			americanOddsText(leg.Odds),
			americanOddsText(fairAmerican),
		))
	}

	if hasSharp && hasLineEdge && sharp.Line != nil && leg.Line != nil {
		market := normalizeSharpMarket(leg.Market)
		threshold := sharpLineThreshold(market)
		source := sharpSourceLabel(sharp)
		sharpLine := sharpLineDisplay(market, sharp.Line)
		if lineEdge >= threshold-lineMatchEpsilon {
			reasons = append(reasons, fmt.Sprintf("Getting %s while %s sits at %s.", selection(leg), source, sharpLine))
		} else if lineEdge <= -threshold+lineMatchEpsilon {
			reasons = append(reasons, fmt.Sprintf(
				"%s sits at %s, giving up %s.",
				source,
				sharpLine,
				sharpDiffText(market, math.Abs(lineEdge)),
			))
		}
	}

	if isChalkLeg(leg) {
		reasons = append(reasons, fmt.Sprintf(
			"%s pays %.2f×",
			americanOddsText(leg.Odds),
			parlay.AmericanToDecimal(leg.Odds),
		))
	}

	if len(reasons) > 3 {
		reasons = reasons[:3]
	}

	return PillarScore{
		Key:     PillarPriceVig,
		Label:   PillarLabelPriceVig,
		Score:   score,
		Tone:    toneForScore(score),
		Summary: reasons[0],
		Reasons: reasons,
	}, price
}

func evToPriceScore(ev float64, cfg V2Config) int {
	anchors := cfg.PriceCurveAnchors
	if len(anchors) == 0 {
		anchors = DefaultV2Config.PriceCurveAnchors
	}
	if ev >= anchors[0].EV {
		return clampInt(int(math.Round(anchors[0].Score)), 0, 100)
	}
	for i := 1; i < len(anchors); i++ {
		hi := anchors[i-1]
		lo := anchors[i]
		if ev >= lo.EV {
			span := hi.EV - lo.EV
			if span <= 0 {
				return clampInt(int(math.Round(lo.Score)), 0, 100)
			}
			t := (ev - lo.EV) / span
			score := lo.Score + t*(hi.Score-lo.Score)
			return clampInt(int(math.Round(score)), 0, 100)
		}
	}
	last := anchors[len(anchors)-1]
	return clampInt(int(math.Round(last.Score)), 0, 100)
}

func scoreLegScriptFitPillar(leg Leg, game Game) (PillarScore, bool) {
	market := normalizeSharpMarket(leg.Market)
	teamSpread, hasSpread := resolveTeamSpread(leg, game)
	gameTotal, hasTotal := resolveGameTotal(game)

	isOver := strings.EqualFold(strings.TrimSpace(leg.Side), sideOver) ||
		strings.EqualFold(strings.TrimSpace(leg.Side), sideYes)
	isUnder := isNegativeSide(leg.Side)

	delta := 0
	var reason string
	hasSignal := false

	switch {
	case market == marketRushYds || market == marketRushRecYds || market == marketRushAtt:
		delta, reason, hasSignal = evalRushScriptFit(leg.Team, isOver, isUnder, teamSpread, hasSpread)
	case isPassOrRecMarket(market):
		delta, reason, hasSignal = evalPassScriptFit(isOver, isUnder, teamSpread, hasSpread, gameTotal, hasTotal)
	}

	score := clampInt(v2NeutralScore+delta, 0, 100)
	if !hasSignal {
		reason = "Neutral single-leg game script."
	}
	return PillarScore{
		Key:     PillarScriptFit,
		Label:   PillarLabelScriptFit,
		Score:   score,
		Tone:    toneForScore(score),
		Summary: reason,
		Reasons: []string{reason},
	}, hasSignal
}

func isPassOrRecMarket(market string) bool {
	switch market {
	case marketPassYds, marketPassTDs, marketRecYds, marketReceptions:
		return true
	default:
		return false
	}
}

func evalRushScriptFit(
	team string,
	isOver, isUnder bool,
	teamSpread float64,
	hasSpread bool,
) (delta int, reason string, ok bool) {
	if !hasSpread {
		return 0, "", false
	}
	if isOver {
		switch {
		case teamSpread <= -7.0:
			return 12, fmt.Sprintf("%s favored by %s fits a run-heavy closing script.", team, number(-teamSpread)), true
		case teamSpread <= -3.5:
			return 6, fmt.Sprintf("Favored game script (%s) supports rushing volume.", number(teamSpread)), true
		case teamSpread >= 7.0:
			return -18, fmt.Sprintf(
				"Big underdog (+%s) faces trailing script risk for rushing volume.",
				number(teamSpread),
			), true
		case teamSpread >= 4.5:
			return -12, fmt.Sprintf(
				"Underdog (+%s) risks falling behind and abandoning the run.",
				number(teamSpread),
			), true
		}
		return 0, "", false
	}
	if isUnder {
		switch {
		case teamSpread >= 4.5:
			return 8, fmt.Sprintf(
				"Underdog (+%s) script leans away from heavy rushing volume.",
				number(teamSpread),
			), true
		case teamSpread <= -7.0:
			return -10, fmt.Sprintf(
				"Heavy favorite (%s) script can feed late clock-killing carries.",
				number(teamSpread),
			), true
		}
	}
	return 0, "", false
}

func evalPassScriptFit(
	isOver, isUnder bool,
	teamSpread float64,
	hasSpread bool,
	gameTotal float64,
	hasTotal bool,
) (delta int, reason string, ok bool) {
	if isOver {
		switch {
		case hasSpread && teamSpread <= -10.0:
			return -8, fmt.Sprintf(
				"Double-digit favorite (%s) risk: late clock-drain can cap passing volume.",
				number(teamSpread),
			), true
		case hasTotal && gameTotal >= 48.0:
			return 8, fmt.Sprintf("High %s game total points to shootout passing volume.", number(gameTotal)), true
		case hasTotal && gameTotal <= 39.5:
			return -8, fmt.Sprintf("Low %s game total points to fewer passing drives.", number(gameTotal)), true
		}
		return 0, "", false
	}
	if isUnder && hasTotal {
		switch {
		case gameTotal <= 39.5:
			return 7, fmt.Sprintf("Low %s game total supports a quieter passing script.", number(gameTotal)), true
		case gameTotal >= 48.0:
			return -8, fmt.Sprintf(
				"High %s game total brings extra shootout pass volume risk.",
				number(gameTotal),
			), true
		}
	}
	return 0, "", false
}

func scoreHitChancePillar(prob float64) PillarScore {
	pct := clampInt(int(math.Round(prob*100)), 0, 100)
	summary := fmt.Sprintf("~%d%% fair hit chance.", pct)
	return PillarScore{
		Key:     PillarHitChance,
		Label:   PillarLabelHitChance,
		Score:   pct,
		Tone:    ToneNeutral,
		Summary: summary,
		Reasons: []string{summary},
	}
}

func extractUnpricedFactors(findings []OverlayFinding) (factors []GradeFactor, hasDanger, hasWarn bool) {
	if len(findings) == 0 {
		return nil, false, false
	}

	sorted := slices.Clone(findings)
	slices.SortStableFunc(sorted, func(a, b OverlayFinding) int {
		if c := cmp.Compare(b.Severity, a.Severity); c != 0 {
			return c
		}
		absA := a.ScoreDelta
		if absA < 0 {
			absA = -absA
		}
		absB := b.ScoreDelta
		if absB < 0 {
			absB = -absB
		}
		return cmp.Compare(absB, absA)
	})

	factors = make([]GradeFactor, 0, len(sorted))
	for _, f := range sorted {
		if f.Kind != FindingKindUnpriced {
			continue
		}
		if f.Severity >= Danger {
			hasDanger = true
		} else if f.Severity == Warn {
			hasWarn = true
		}
		if f.ScoreDelta != 0 {
			factors = append(factors, GradeFactor{
				Rule:   f.Rule,
				Label:  f.Label,
				Delta:  f.ScoreDelta,
				Detail: f.Detail,
			})
		}
	}
	return factors, hasDanger, hasWarn
}

func buildLegGradeFactors(
	leg Leg,
	calibratedProb float64,
	sharp SharpQuote,
	hasSharp, linesMatch bool,
	lineEdge float64,
	hasLineEdge bool,
	pricePillar, scriptPillar PillarScore,
	hasScriptSig bool,
	ctxFactors []GradeFactor,
	finalScore int,
) []GradeFactor {
	factors := make([]GradeFactor, 0, len(ctxFactors)+4)

	if hasSharp && hasLineEdge && sharp.Line != nil && leg.Line != nil {
		market := normalizeSharpMarket(leg.Market)
		threshold := sharpLineThreshold(market)
		source := sharpSourceLabel(sharp)
		sharpLine := sharpLineDisplay(market, sharp.Line)
		if lineEdge >= threshold-lineMatchEpsilon {
			factors = append(factors, GradeFactor{
				Rule:   ruleSharpLineEdge,
				Label:  "Sharp line edge",
				Delta:  sharpTierDelta(sharp.Tier, RubricV1.SharpLineEdge, RubricV1.SharpLineEdgeConsensus),
				Detail: fmt.Sprintf("Getting %s while %s sits at %s.", selection(leg), source, sharpLine),
			})
		} else if lineEdge <= -threshold+lineMatchEpsilon {
			factors = append(factors, GradeFactor{
				Rule:  ruleSharpLineFade,
				Label: "Sharp line fade",
				Delta: sharpTierDelta(sharp.Tier, RubricV1.SharpLineFade, RubricV1.SharpLineFadeConsensus),
				Detail: fmt.Sprintf(
					"%s sits at %s, giving up %s.",
					source,
					sharpLine,
					sharpDiffText(market, math.Abs(lineEdge)),
				),
			})
		}
	} else if leg.Odds != 0 {
		ev := parlay.FairEV(calibratedProb, leg.Odds)
		if ev >= sharpPriceEdgeThreshold-lineMatchEpsilon {
			delta := clampInt(int(math.Round(ev*150)), 4, 12)
			factors = append(factors, GradeFactor{
				Rule:   ruleSharpPriceEdge,
				Label:  priceFactorLabel(hasSharp && linesMatch),
				Delta:  delta,
				Detail: pricePillar.Summary,
			})
		} else if ev <= sharpPriceFadeThreshold+lineMatchEpsilon {
			delta := -clampInt(int(math.Round((-ev)*100)), 4, 15)
			factors = append(factors, GradeFactor{
				Rule:   ruleSharpPriceFade,
				Label:  "Steep price vs. fair value",
				Delta:  delta,
				Detail: pricePillar.Summary,
			})
		}
	}

	if hasScriptSig && scriptPillar.Score != v2NeutralScore {
		factors = append(factors, GradeFactor{
			Rule:   ruleScriptFit,
			Label:  "Game script fit",
			Delta:  scriptPillar.Score - v2NeutralScore,
			Detail: scriptPillar.Summary,
		})
	}

	factors = append(factors, ctxFactors...)

	// Ensure top-band legs always surface at least one positive GradeFactor for
	// highlight callers like board.legHighlightReason.
	if finalScore >= RubricV1.BandA && !hasPositiveFactor(factors) {
		factors = append(factors, GradeFactor{
			Rule:   rulePriceVig,
			Label:  "Strong overall value",
			Delta:  max(2, pricePillar.Score-v2NeutralScore),
			Detail: pricePillar.Summary,
		})
	}

	return factors
}

func priceFactorLabel(hasSharp bool) string {
	if hasSharp {
		return "Sharp price edge"
	}
	return "Strong price edge"
}

func hasPositiveFactor(factors []GradeFactor) bool {
	for _, f := range factors {
		if f.Delta > 0 {
			return true
		}
	}
	return false
}

// slipGameGroup is one game's graded legs and the payout a book is assumed to
// offer for that group.
type slipGameGroup struct {
	legIdxs    []int   // indices into the graded leg slice
	productDec float64 // product of the legs' decimal odds
	fairJoint  float64 // copula fair joint for the group
	groupDec   float64 // estimated book payout for the group
	hasOdds    bool
}

// slipJointEstimate carries the full-ticket copula estimate plus the per-game
// groups used for honest same-game pricing.
type slipJointEstimate struct {
	joint    modelv2.JointParlayEstimate
	hasJoint bool
	groups   []slipGameGroup
}

// estTicketDec returns the product of the per-game estimated payouts.
func (s slipJointEstimate) estTicketDec() (float64, bool) {
	if len(s.groups) == 0 {
		return 0, false
	}
	dec := 1.0
	for _, g := range s.groups {
		if !g.hasOdds || g.groupDec <= 1 {
			return 0, false
		}
		dec *= g.groupDec
	}
	return dec, true
}

// estGroupDec is the payout we assume a book offers for k legs from one game.
// It pays the shorter of the independent product and the correlated fair price
// less an assumed book cut, so a correlated stack never looks like a bargain.
func estGroupDec(product, fairJoint float64, k int, holdPerLeg float64) float64 {
	if k <= 1 || product <= 1 || fairJoint <= 0 {
		return product
	}
	if holdPerLeg <= 0 || holdPerLeg >= 1 {
		holdPerLeg = v2DefaultSGPHoldPerLeg
	}
	hold := 1 - math.Pow(1-holdPerLeg, float64(k))
	correlatedDec := (1 - hold) / fairJoint
	if correlatedDec < 1 {
		correlatedDec = 1
	}
	return math.Min(product, correlatedDec)
}

// estimateSlipGroups groups graded legs by game, prices each group, and
// multiplies the group joints into the full-ticket estimate.
func estimateSlipGroups(
	legs []Leg,
	evals []v2LegEval,
	gradedIdxs []int,
	games map[string]Game,
	bundle *modelv2.ArtifactBundle,
	holdPerLeg float64,
) slipJointEstimate {
	if len(gradedIdxs) < 2 {
		return slipJointEstimate{}
	}

	order := make([]string, 0, len(gradedIdxs))
	byGame := make(map[string][]int, len(gradedIdxs))
	for _, idx := range gradedIdxs {
		gid := legs[idx].GameID
		if _, seen := byGame[gid]; !seen {
			order = append(order, gid)
		}
		byGame[gid] = append(byGame[gid], idx)
	}

	groups := make([]slipGameGroup, 0, len(order))
	jointProb := 1.0
	indepProb := 1.0
	hasJoint := false
	var pairs []modelv2.PairCorrelation

	for _, gid := range order {
		groupIdxs := byGame[gid]
		group := slipGameGroup{legIdxs: groupIdxs, productDec: 1, hasOdds: true}
		groupIndep := 1.0
		for _, idx := range groupIdxs {
			p := clampProb(evals[idx].grade.CalibratedProb, v2MinClampedProb, v2MaxClampedProb)
			groupIndep *= p
			indepProb *= p
			dec := parlay.AmericanToDecimal(legs[idx].Odds)
			if dec <= 1 {
				group.hasOdds = false
			} else {
				group.productDec *= dec
			}
		}
		group.fairJoint = groupIndep
		if len(groupIdxs) > 1 {
			if est, ok := estimateGameGroupJoint(legs, evals, groupIdxs, games, bundle); ok {
				group.fairJoint = est.JointProb
				hasJoint = true
				pairs = append(pairs, remapGroupPairs(est.PairCorrelations, groupIdxs, gradedIdxs)...)
			}
		}
		jointProb *= group.fairJoint
		group.groupDec = estGroupDec(group.productDec, group.fairJoint, len(groupIdxs), holdPerLeg)
		groups = append(groups, group)
	}

	jointProb = clampProb(jointProb, 0, 1)
	corrMult := 1.0
	if indepProb > 0 {
		corrMult = jointProb / indepProb
	} else if jointProb == 0 {
		corrMult = 1.0
	}
	slices.SortFunc(pairs, comparePairsByAbsCorrelation)

	return slipJointEstimate{
		joint: modelv2.JointParlayEstimate{
			JointProb:        jointProb,
			IndependentProb:  indepProb,
			CorrMultiplier:   corrMult,
			PairCorrelations: pairs,
		},
		hasJoint: hasJoint,
		groups:   groups,
	}
}

// estimateGameGroupJoint runs the copula over one game's graded legs.
func estimateGameGroupJoint(
	legs []Leg,
	evals []v2LegEval,
	groupIdxs []int,
	games map[string]Game,
	bundle *modelv2.ArtifactBundle,
) (modelv2.JointParlayEstimate, bool) {
	if bundle == nil || len(groupIdxs) < 2 {
		return modelv2.JointParlayEstimate{}, false
	}

	copulaLegs := make([]modelv2.CopulaLeg, 0, len(groupIdxs))
	gameCtx := make(map[string]modelv2.CopulaGameContext, 1)
	for _, idx := range groupIdxs {
		ev := evals[idx]
		leg := legs[idx]
		game := games[leg.GameID]

		ctx, seen := gameCtx[leg.GameID]
		if !seen {
			ctx = copulaGameContext(game)
			gameCtx[leg.GameID] = ctx
		}

		copulaLegs = append(copulaLegs, modelv2.CopulaLeg{
			LegID:      leg.ID,
			GameID:     leg.GameID,
			Team:       leg.Team,
			PlayerID:   leg.PlayerID,
			PlayerName: leg.PlayerName,
			Role:       string(ev.role),
			Market:     normalizeSharpMarket(leg.Market),
			Side:       leg.Side,
			Prob:       ev.grade.CalibratedProb,
			HomeSpread: ctx.HomeSpread,
			GameTotal:  ctx.GameTotal,
		})
	}

	est, err := bundle.Copula.EstimateJoint(copulaLegs, gameCtx)
	if err != nil {
		return modelv2.JointParlayEstimate{}, false
	}
	return est, true
}

func copulaGameContext(game Game) modelv2.CopulaGameContext {
	homeSpread := game.MarketScript.HomeSpread
	hasSpread := game.MarketScript.HasSpread
	if !hasSpread && game.Nfelo != nil {
		homeSpread = game.Nfelo.HomeSpread
		hasSpread = true
	}
	return modelv2.CopulaGameContext{
		HomeTeam:   game.Home,
		AwayTeam:   game.Away,
		HomeSpread: homeSpread,
		GameTotal:  game.MarketScript.GameTotal,
		HasSpread:  hasSpread,
		HasTotal:   game.MarketScript.HasTotal,
	}
}

// remapGroupPairs rewrites group-local pair indices into graded-slice indices
// so callers can keep resolving legs with resolveGradedLeg.
func remapGroupPairs(pairs []modelv2.PairCorrelation, groupIdxs, gradedIdxs []int) []modelv2.PairCorrelation {
	if len(pairs) == 0 {
		return nil
	}
	gpos := make(map[int]int, len(gradedIdxs))
	for i, idx := range gradedIdxs {
		gpos[idx] = i
	}
	out := make([]modelv2.PairCorrelation, 0, len(pairs))
	for _, p := range pairs {
		if p.LegAIndex < 0 || p.LegAIndex >= len(groupIdxs) ||
			p.LegBIndex < 0 || p.LegBIndex >= len(groupIdxs) {
			continue
		}
		p.LegAIndex = gpos[groupIdxs[p.LegAIndex]]
		p.LegBIndex = gpos[groupIdxs[p.LegBIndex]]
		out = append(out, p)
	}
	return out
}

func comparePairsByAbsCorrelation(a, b modelv2.PairCorrelation) int {
	absA := math.Abs(a.Correlation)
	absB := math.Abs(b.Correlation)
	if absA != absB {
		return cmp.Compare(absB, absA)
	}
	if a.Correlation != b.Correlation {
		return cmp.Compare(b.Correlation, a.Correlation)
	}
	if a.LegAIndex != b.LegAIndex {
		return cmp.Compare(a.LegAIndex, b.LegAIndex)
	}
	return cmp.Compare(a.LegBIndex, b.LegBIndex)
}

func buildSingleLegSlipGrade(
	only v2LegEval,
	legGrades []LegGrade,
	warnings []Warning,
) SlipGrade {
	pillars := []PillarScore{
		only.pricePillar,
		only.scriptPillar,
		only.hitChancePillar,
	}
	factors := slices.Clone(only.grade.Factors)
	summary := singleLegSlipSummary(only, warnings)
	ticketHoldPct := 0.0
	estTicketDec := 0.0
	if only.leg.Odds != 0 && only.grade.FairRef.Prob > 0 {
		if dec := parlay.AmericanToDecimal(only.leg.Odds); dec > 1 {
			estTicketDec = dec
			ticketHoldPct = math.Round(max(0, 1.0-only.grade.FairRef.Prob*dec)*1000) / 10
		}
	}
	return SlipGrade{
		Letter:           only.grade.Letter,
		Score:            only.grade.Score,
		Breakdown:        slices.Clone(only.grade.Breakdown),
		Summary:          summary,
		Factors:          factors,
		LegGrades:        legGrades,
		Pillars:          pillars,
		CalibratedProb:   only.grade.CalibratedProb,
		Reach:            ReachFor(only.grade.CalibratedProb),
		MarketProb:       only.grade.MarketProb,
		RawModelProb:     only.grade.RawModelProb,
		VegasImpliedProb: only.grade.VegasImpliedProb,
		FairNoVigProb:    only.grade.FairNoVigProb,
		CorrMultiplier:   1.0,
		TicketHoldPct:    ticketHoldPct,
		EstTicketDec:     estTicketDec,
		Diagnostics:      buildSingleLegSlipDiagnostics(only),
		Uncertain:        only.grade.Uncertain,
	}
}

func singleLegSlipSummary(only v2LegEval, warnings []Warning) string {
	if only.grade.Uncertain {
		return selection(only.leg) + " carries heightened injury or context uncertainty."
	}
	if len(warnings) > 0 {
		return fmt.Sprintf("1-leg ticket with %d heads-up note.", len(warnings))
	}
	if only.grade.Letter == "A" {
		return "Clean 1-leg play: " + only.pricePillar.Summary
	}
	return fmt.Sprintf("Clean 1-leg ticket on %s.", selection(only.leg))
}

type multiLegProbSummary struct {
	jointProb        float64
	corrMult         float64
	corrTaxPct       float64
	fairJointProb    float64
	slipMarketProb   float64
	slipRawModelProb float64
	vegasImpliedProb float64
	combinedDec      float64
	estTicketDec     float64
	hasAllOdds       bool
	hasTicketDec     bool
	anyUncertain     bool
	anyOneWayEst     bool
}

func aggregateMultiLegProbs(
	evals []v2LegEval,
	gradedIdxs []int,
	est slipJointEstimate,
) multiLegProbSummary {
	indepProb := 1.0
	fairIndepProb := 1.0
	marketIndepProb := 1.0
	hasAllMarket := true
	rawModelIndepProb := 1.0
	hasAllRawModel := true
	combinedDec := 1.0
	hasAllOdds := true
	anyUncertain := false
	anyOneWayEst := false

	for _, idx := range gradedIdxs {
		ev := evals[idx]
		indepProb *= clampProb(ev.grade.CalibratedProb, v2MinClampedProb, v2MaxClampedProb)
		fairIndepProb *= clampProb(ev.grade.FairRef.Prob, v2MinClampedProb, v2MaxClampedProb)
		if ev.grade.FairRef.Source == FairSourceOneWayEst {
			anyOneWayEst = true
		}
		if ev.grade.MarketProb > 0 && ev.grade.MarketProb < 1 {
			marketIndepProb *= ev.grade.MarketProb
		} else {
			hasAllMarket = false
		}
		if ev.grade.RawModelProb > 0 && ev.grade.RawModelProb < 1 {
			rawModelIndepProb *= ev.grade.RawModelProb
		} else {
			hasAllRawModel = false
		}
		if d := parlay.AmericanToDecimal(ev.leg.Odds); d > 1 {
			combinedDec *= d
		} else {
			hasAllOdds = false
		}
		if ev.grade.Uncertain {
			anyUncertain = true
		}
	}

	jointProb := indepProb
	corrMult := 1.0
	if est.hasJoint || len(est.groups) > 0 {
		jointProb = est.joint.JointProb
		corrMult = est.joint.CorrMultiplier
	}
	slipMarketProb := 0.0
	if hasAllMarket {
		slipMarketProb = marketIndepProb
	}
	slipRawModelProb := 0.0
	if hasAllRawModel {
		slipRawModelProb = rawModelIndepProb
	}

	estTicketDec, hasTicketDec := est.estTicketDec()
	if !hasAllOdds {
		estTicketDec, hasTicketDec = 0, false
	}
	vegasImpliedProb := 0.0
	corrTaxPct := 0.0
	if hasTicketDec && estTicketDec > 1 {
		vegasImpliedProb = 1.0 / estTicketDec
		if combinedDec > 1 {
			corrTaxPct = math.Round((1.0-estTicketDec/combinedDec)*1000) / 10
		}
	}

	return multiLegProbSummary{
		jointProb:        jointProb,
		corrMult:         corrMult,
		corrTaxPct:       corrTaxPct,
		fairJointProb:    fairIndepProb * corrMult,
		slipMarketProb:   slipMarketProb,
		slipRawModelProb: slipRawModelProb,
		vegasImpliedProb: vegasImpliedProb,
		combinedDec:      combinedDec,
		estTicketDec:     estTicketDec,
		hasAllOdds:       hasAllOdds,
		hasTicketDec:     hasTicketDec,
		anyUncertain:     anyUncertain,
		anyOneWayEst:     anyOneWayEst,
	}
}

func (e *V2Engine) buildMultiLegSlipGrade(
	legs []Leg,
	evals []v2LegEval,
	gradedIdxs []int,
	legGrades []LegGrade,
	warnings []Warning,
	est slipJointEstimate,
) SlipGrade {
	probs := aggregateMultiLegProbs(evals, gradedIdxs, est)

	doublings := slipPriceDoublings(evals, gradedIdxs, probs.estTicketDec, probs.combinedDec, e.cfg)
	pricePillar, price := e.scoreSlipPriceVigPillar(
		probs.jointProb,
		probs.estTicketDec,
		probs.hasTicketDec,
		doublings,
	)
	scriptPillar, hasDangerConflict, hasWarnConflict := scoreSlipScriptFitPillar(
		legs,
		evals,
		gradedIdxs,
		warnings,
		est.joint,
		est.hasJoint,
		probs.corrMult,
	)
	hitChancePillar := scoreHitChancePillar(probs.jointProb)

	scriptPoints := 0
	if !hasDangerConflict && !hasWarnConflict {
		hasStack := hasRuleWarning(warnings, ruleStackShootout) || hasRuleWarning(warnings, ruleStackClockDrain)
		if probs.corrMult >= 1.05 || hasStack {
			scriptPoints = v2CoherentStackCredit
		}
	}
	reach := reachPointsFor(probs.jointProb, e.cfg)
	subtotal := price.Points + scriptPoints + reach
	score := subtotal

	anyUnpricedDanger, anyUnpricedWarn := slipUnpricedCaps(evals, gradedIdxs)
	capNote := ""
	switch {
	case hasDangerConflict:
		score = min(score, v2CapDangerMax)
		capNote = "two legs fight on this ticket."
	case probs.corrMult < 0.85:
		score = min(score, v2CapDangerMax)
		capNote = "the legs drag on each other."
	case price.Points < v2SevereVigFloor:
		score = min(score, v2CapDangerMax)
		capNote = "the ticket pays steep juice even after scaling."
	case anyUnpricedDanger:
		score = min(score, v2CapDangerMax)
		capNote = "one leg has an unpriced danger."
	case hasWarnConflict:
		score = min(score, v2CapWarnMax)
		capNote = "the script has a heads-up."
	case anyUnpricedWarn:
		score = min(score, v2CapWarnMax)
		capNote = "one leg has an unpriced heads-up."
	case probs.anyOneWayEst:
		score = min(score, v2CapWarnMax)
		capNote = "one leg leans on a typical book cut."
	}
	score = clampInt(score, 0, 100)

	breakdown := buildSlipBreakdown(
		price,
		scriptPoints,
		slipScriptLine(warnings, probs.corrMult),
		reach,
		reachLine(reach, probs.jointProb, true),
		score,
		subtotal,
		capNote,
		e.cfg,
	)

	letter := letterForScore(score, e.cfg)
	factors := e.buildSlipGradeFactors(
		probs.corrMult,
		warnings,
		pricePillar,
		scriptPillar,
	)
	summary := buildSlipSummary(
		len(gradedIdxs),
		letter,
		pricePillar,
		scriptPillar,
		probs.anyUncertain,
		probs.corrMult,
		probs.corrTaxPct,
	)

	diag := e.buildMultiLegSlipDiagnostics(
		legs,
		evals,
		gradedIdxs,
		warnings,
		est.joint,
		est.hasJoint,
		score,
		letter,
		breakdown,
		probs.jointProb,
		probs.corrMult,
		probs.vegasImpliedProb,
		probs.slipMarketProb,
		probs.slipRawModelProb,
		probs.combinedDec,
		probs.corrTaxPct,
		probs.hasAllOdds,
		hasDangerConflict,
		hasWarnConflict,
		pricePillar,
		scriptPillar,
	)

	ticketHoldPct := 0.0
	if probs.hasTicketDec && probs.jointProb > 0 {
		ticketHoldPct = math.Round(max(0, 1.0-probs.jointProb*probs.estTicketDec)*1000) / 10
	}

	return SlipGrade{
		Letter:           letter,
		Score:            score,
		Breakdown:        breakdown,
		Summary:          summary,
		Factors:          factors,
		LegGrades:        legGrades,
		Pillars:          []PillarScore{pricePillar, scriptPillar, hitChancePillar},
		CalibratedProb:   probs.jointProb,
		Reach:            ReachFor(probs.jointProb),
		MarketProb:       probs.slipMarketProb,
		RawModelProb:     probs.slipRawModelProb,
		VegasImpliedProb: probs.vegasImpliedProb,
		FairNoVigProb:    probs.slipMarketProb,
		CorrMultiplier:   probs.corrMult,
		CorrTaxPct:       probs.corrTaxPct,
		TicketHoldPct:    ticketHoldPct,
		EstTicketDec:     probs.estTicketDec,
		Diagnostics:      diag,
		Uncertain:        probs.anyUncertain,
	}
}

func (e *V2Engine) scoreSlipPriceVigPillar(
	jointProb, ticketDec float64,
	hasTicketDec bool,
	doublings float64,
) (PillarScore, priceEval) {
	if !hasTicketDec || ticketDec <= 1 {
		return PillarScore{
			Key:     PillarPriceVig,
			Label:   PillarLabelPriceVig,
			Score:   v2NeutralScore,
			Tone:    ToneNeutral,
			Summary: "Missing retail odds on one or more legs.",
			Reasons: []string{"Missing retail odds on one or more legs."},
		}, priceEval{Points: v2NeutralScore}
	}

	price := evalTicketPrice(jointProb, ticketDec, doublings, e.cfg)
	perDoublingEV := scaleToOneDoubling(price.EV, doublings)
	score := price.Points

	reasons := make([]string, 0, 3)
	combinedAmerican := parlay.DecimalToAmerican(ticketDec)
	fairCombinedAmerican := parlay.DecimalToAmerican(1.0 / clampProb(jointProb, 1e-6, 0.999))

	switch {
	case perDoublingEV >= 0.02:
		reasons = append(reasons, fmt.Sprintf(
			"Combined payout %s beats fair ticket odds near %s.",
			americanOddsText(combinedAmerican),
			americanOddsText(fairCombinedAmerican),
		))
	case perDoublingEV >= -0.055:
		reasons = append(reasons, fmt.Sprintf(
			"Combined payout %s sits close to fair ticket odds near %s.",
			americanOddsText(combinedAmerican),
			americanOddsText(fairCombinedAmerican),
		))
	default:
		reasons = append(reasons, fmt.Sprintf(
			"Paying %s vs. fair ticket odds near %s — steep combined juice.",
			americanOddsText(combinedAmerican),
			americanOddsText(fairCombinedAmerican),
		))
	}

	score = clampInt(score, 0, 100)
	return PillarScore{
		Key:     PillarPriceVig,
		Label:   PillarLabelPriceVig,
		Score:   score,
		Tone:    toneForScore(score),
		Summary: reasons[0],
		Reasons: reasons,
	}, price
}

func scoreSlipScriptFitPillar(
	legs []Leg,
	evals []v2LegEval,
	gradedIdxs []int,
	warnings []Warning,
	jointEst modelv2.JointParlayEstimate,
	hasJoint bool,
	corrMult float64,
) (pillar PillarScore, hasDangerConflict, hasWarnConflict bool) {
	score := corrMultToScriptScore(corrMult)

	hasStack := false
	for _, w := range warnings {
		switch w.Rule {
		case ruleTrailingRB, ruleTotalContradiction:
			hasDangerConflict = true
		case ruleBlowoutPassing:
			hasWarnConflict = true
		case ruleStackShootout, ruleStackClockDrain:
			hasStack = true
		}
	}

	switch {
	case hasDangerConflict:
		score = min(score, 44)
	case hasWarnConflict:
		score = min(score, 62)
	case hasStack && corrMult >= 1.0:
		score = max(score, 86)
	}

	reasons := make([]string, 0, 2)
	if hasJoint && len(jointEst.PairCorrelations) > 0 {
		top := jointEst.PairCorrelations[0]
		legA, okA := resolveGradedLeg(legs, gradedIdxs, top.LegAIndex)
		legB, okB := resolveGradedLeg(legs, gradedIdxs, top.LegBIndex)
		switch {
		case okA && okB && top.Correlation >= 0.15:
			reasons = append(reasons, fmt.Sprintf(
				"%s and %s rise together in the same game script.",
				shortLegLabel(legA),
				shortLegLabel(legB),
			))
		case okA && okB && top.Correlation <= -0.15:
			reasons = append(reasons, fmt.Sprintf(
				"%s and %s pull in opposite directions.",
				shortLegLabel(legA),
				shortLegLabel(legB),
			))
		default:
			reasons = append(reasons, "Same-game legs sit near neutral correlation.")
		}
	} else {
		reasons = append(reasons, "Legs span separate games, so they settle independently.")
	}

	for _, w := range warnings {
		if w.Rule == ruleTrailingRB || w.Rule == ruleTotalContradiction ||
			w.Rule == ruleBlowoutPassing || w.Rule == ruleStackShootout || w.Rule == ruleStackClockDrain {
			if len(reasons) < 2 {
				reasons = append(reasons, w.Message)
			}
			break
		}
	}

	// If cross-game legs carry single-leg script notes, surface the strongest non-neutral note.
	if len(reasons) == 1 && (!hasJoint || len(jointEst.PairCorrelations) == 0) {
		for _, idx := range gradedIdxs {
			if evals[idx].hasScriptSig {
				reasons = append(reasons, evals[idx].scriptPillar.Summary)
				break
			}
		}
	}

	score = clampInt(score, 0, 100)
	return PillarScore{
		Key:     PillarScriptFit,
		Label:   PillarLabelScriptFit,
		Score:   score,
		Tone:    toneForScore(score),
		Summary: reasons[0],
		Reasons: reasons,
	}, hasDangerConflict, hasWarnConflict
}

func corrMultToScriptScore(m float64) int {
	switch {
	case m >= 1.10:
		extra := int(math.Round((m - 1.10) * 40))
		return clampInt(90+extra, 90, 98)
	case m >= 1.05:
		return clampInt(82+int(math.Round((m-1.05)/0.05*7)), 82, 89)
	case m >= 0.95:
		return v2NeutralScore
	case m >= 0.85:
		return clampInt(45+int(math.Round((m-0.85)/0.10*17)), 45, 62)
	default:
		return clampInt(44-int(math.Round((0.85-m)*145)), 15, 44)
	}
}

func slipUnpricedCaps(evals []v2LegEval, gradedIdxs []int) (danger, warn bool) {
	for _, idx := range gradedIdxs {
		for _, f := range evals[idx].findings {
			if f.Kind != FindingKindUnpriced {
				continue
			}
			if f.Severity >= Danger {
				danger = true
			} else if f.Severity == Warn {
				warn = true
			}
		}
	}
	return danger, warn
}

func hasRuleWarning(warnings []Warning, rule string) bool {
	for _, w := range warnings {
		if w.Rule == rule {
			return true
		}
	}
	return false
}

func (e *V2Engine) buildSlipGradeFactors(
	corrMult float64,
	warnings []Warning,
	pricePillar, scriptPillar PillarScore,
) []GradeFactor {
	factors := make([]GradeFactor, 0, len(warnings)+4)

	for _, w := range warnings {
		switch w.Rule {
		case ruleStackShootout, ruleStackClockDrain:
			factors = append(factors, GradeFactor{
				Rule:   w.Rule,
				Label:  "Coherent stack",
				Delta:  v2CoherentStackCredit,
				Detail: w.Message,
			})
		case ruleBlowoutPassing:
			factors = append(factors, GradeFactor{
				Rule:   w.Rule,
				Label:  "Script conflict",
				Delta:  RubricV1.WarnConflict,
				Detail: w.Message,
			})
		case ruleTrailingRB, ruleTotalContradiction:
			factors = append(factors, GradeFactor{
				Rule:   w.Rule,
				Label:  "Danger conflict",
				Delta:  RubricV1.DangerConflict,
				Detail: w.Message,
			})
		}
	}

	if !hasRuleFactor(factors, ruleStackShootout) && !hasRuleFactor(factors, ruleStackClockDrain) &&
		!hasRuleFactor(factors, ruleBlowoutPassing) && !hasRuleFactor(factors, ruleTrailingRB) &&
		!hasRuleFactor(factors, ruleTotalContradiction) {
		if corrMult >= 1.05 {
			factors = append(factors, GradeFactor{
				Rule:   ruleScriptFit,
				Label:  "Positive correlation",
				Delta:  v2CoherentStackCredit,
				Detail: scriptPillar.Summary,
			})
		} else if corrMult < 0.95 {
			factors = append(factors, GradeFactor{
				Rule:   ruleScriptFit,
				Label:  "Correlation drag",
				Delta:  min(-4, scriptPillar.Score-v2NeutralScore),
				Detail: scriptPillar.Summary,
			})
		}
	}

	switch {
	case pricePillar.Score >= 85:
		factors = append(factors, GradeFactor{
			Rule:   rulePriceVig,
			Label:  "Sharp ticket price",
			Delta:  pricePillar.Score - v2NeutralScore,
			Detail: pricePillar.Summary,
		})
	case pricePillar.Score < 60:
		factors = append(factors, GradeFactor{
			Rule:   rulePriceVig,
			Label:  "Steep ticket juice",
			Delta:  pricePillar.Score - v2NeutralScore,
			Detail: pricePillar.Summary,
		})
	}

	return factors
}

func hasRuleFactor(factors []GradeFactor, rule string) bool {
	for _, f := range factors {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func buildSlipSummary(
	gradedCount int,
	letter string,
	pricePillar, scriptPillar PillarScore,
	uncertain bool,
	corrMult, corrTaxPct float64,
) string {
	switch {
	case corrTaxPct >= v2HeavySGPCorrTaxPct && corrMult >= 1.05:
		return "Coherent script stack; the book's same-game price already trims the payout."
	case uncertain:
		return "One or more legs carry heightened injury or context uncertainty."
	case corrMult < 0.85:
		return scriptPillar.Summary
	case corrMult >= 1.08 && pricePillar.Score >= 80:
		return fmt.Sprintf("Strong %d-leg correlated ticket: %s", gradedCount, scriptPillar.Summary)
	case pricePillar.Score < 55:
		return pricePillar.Summary
	case letter == "A":
		return fmt.Sprintf("Sharp %d-leg ticket with strong price and clean script fit", gradedCount)
	default:
		return fmt.Sprintf("Balanced %d-leg ticket (%s)", gradedCount, scriptPillar.Summary)
	}
}

func resolveGradedLeg(legs []Leg, gradedIdxs []int, copulaIdx int) (Leg, bool) {
	if copulaIdx < 0 || copulaIdx >= len(gradedIdxs) {
		return Leg{}, false
	}
	legIdx := gradedIdxs[copulaIdx]
	if legIdx < 0 || legIdx >= len(legs) {
		return Leg{}, false
	}
	return legs[legIdx], true
}

func shortLegLabel(leg Leg) string {
	if leg.PlayerName != "" {
		return leg.PlayerName + " " + marketLabel(leg.Market)
	}
	return selection(leg)
}

func toneForScore(score int) string {
	switch {
	case score >= 80:
		return ToneGood
	case score >= 68:
		return ToneNeutral
	case score >= 56:
		return ToneWarn
	default:
		return ToneBad
	}
}

func letterForScore(score int, cfg V2Config) string {
	switch {
	case score >= cfg.BandA:
		return "A"
	case score >= cfg.BandB:
		return "B"
	case score >= cfg.BandC:
		return "C"
	case score >= cfg.BandD:
		return "D"
	default:
		return "F"
	}
}

// ScoreLetter returns the A-F letter for a 0..100 score on the default grading
// bands. A component shares the grade's band scale, so the eval report buckets
// Price efficiency by letter with this without re-deriving the thresholds.
func ScoreLetter(score int) string {
	return letterForScore(score, DefaultV2Config)
}

func clampProb(p, lo, hi float64) float64 {
	if math.IsNaN(p) || p < lo {
		return lo
	}
	if p > hi {
		return hi
	}
	return p
}
