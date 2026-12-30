package eval

import (
	"context"
	"math/rand/v2"
	"runtime"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	ticketSampleMinLegs              = 2
	ticketSampleMaxLegs              = 6
	ticketSamplePerGame              = 40
	ticketSameGameMaxAttempts        = ticketSamplePerGame * 20
	ticketCrossGameAttemptMultiplier = 10
	ticketMinWins                    = 10
)

const (
	ticketLeanOver   = "over"
	ticketLeanUnder  = "under"
	ticketLeanMixed  = "mixed"
	ticketScopeSame  = "same"
	ticketScopeCross = "cross"
)

var ticketLeanOrder = []string{ticketLeanOver, ticketLeanUnder, ticketLeanMixed}

var ticketSizeGroups = []struct {
	label string
	sizes []int
}{
	{label: "2-3", sizes: []int{2, 3}},
	{label: "4-6", sizes: []int{4, 5, 6}},
}

var ticketChanceBucketDefs = []struct {
	label string
	minP  float64
	maxP  float64
}{
	{label: "0–5%", minP: 0, maxP: 0.05},
	{label: "5–10%", minP: 0.05, maxP: 0.10},
	{label: "10–20%", minP: 0.10, maxP: 0.20},
	{label: "20–30%", minP: 0.20, maxP: 0.30},
	{label: "30%+", minP: 0.30, maxP: 1.0},
}

type ticketGapAccum struct {
	total  sums
	byGame map[string]sums
}

func newTicketGapAccum() ticketGapAccum {
	return ticketGapAccum{byGame: make(map[string]sums)}
}

func (a *ticketGapAccum) add(gameIDs []string, won bool, predicted float64) {
	obs := sums{1, 0, predicted}
	if won {
		obs[1] = 1
	}
	for k := range a.total {
		a.total[k] += obs[k]
	}
	for _, gid := range gameIDs {
		gameSums := a.byGame[gid]
		for k := range gameSums {
			gameSums[k] += obs[k]
		}
		a.byGame[gid] = gameSums
	}
}

func ticketGapStat(s sums) (float64, bool) {
	if s[0] <= 0 {
		return 0, false
	}
	n := s[0]
	return s[1]/n - s[2]/n, true
}

func ticketExcessStat(s sums) (float64, bool) {
	if s[0] <= 0 || s[3] <= 0 {
		return 0, false
	}
	sameGap := s[1]/s[0] - s[2]/s[0]
	crossGap := s[4]/s[3] - s[5]/s[3]
	return sameGap - crossGap, true
}

func (a *ticketGapAccum) finish() TicketGap {
	g := TicketGap{
		Tickets: int(a.total[0]),
		Games:   len(a.byGame),
		Won:     int(a.total[1]),
	}
	if a.total[0] <= 0 {
		return g
	}
	n := a.total[0]
	actual := a.total[1] / n
	expected := a.total[2] / n
	g.ExpectedPct = expected * 100
	g.ActualPct = actual * 100
	g.GapPct = (actual - expected) * 100
	if len(a.byGame) < DefaultMinPairGames || g.Won < ticketMinWins {
		return g
	}
	se, _, ok := clusteredError(a.total, a.byGame, ticketGapStat)
	if !ok {
		return g
	}
	g.Enough = true
	g.LowPct = g.GapPct - z95*se*100
	g.HighPct = g.GapPct + z95*se*100
	return g
}

type ticketRowAccum struct {
	lean  string
	size  string
	same  ticketGapAccum
	cross ticketGapAccum
}

type ticketBucketKey struct {
	lean  string
	scope string
	idx   int
}

func ticketSizeLabel(size int) string {
	if size <= 3 {
		return "2-3"
	}
	return "4-6"
}

func legLean(leg analyzer.Leg) string {
	side := strings.ToUpper(strings.TrimSpace(leg.Side))
	switch side {
	case "OVER", "YES":
		return ticketLeanOver
	case "UNDER":
		return ticketLeanUnder
	default:
		return ticketLeanMixed
	}
}

func ticketLeanOf(legs []indexedLeg) string {
	allOver := true
	allUnder := true
	for _, leg := range legs {
		switch legLean(leg.leg.Leg) {
		case ticketLeanOver:
			allUnder = false
		case ticketLeanUnder:
			allOver = false
		default:
			allOver = false
			allUnder = false
		}
	}
	switch {
	case allOver:
		return ticketLeanOver
	case allUnder:
		return ticketLeanUnder
	default:
		return ticketLeanMixed
	}
}

func canBeMixedLegs(legs []indexedLeg, size int) bool {
	if len(legs) < size {
		return false
	}
	hasOver, hasUnder, hasMixed := false, false, false
	for _, leg := range legs {
		switch legLean(leg.leg.Leg) {
		case ticketLeanOver:
			hasOver = true
		case ticketLeanUnder:
			hasUnder = true
		default:
			hasMixed = true
		}
	}
	return hasMixed || (hasOver && hasUnder)
}

func ticketChanceBucketIndex(p float64) int {
	switch {
	case p < 0.05:
		return 0
	case p < 0.10:
		return 1
	case p < 0.20:
		return 2
	case p < 0.30:
		return 3
	default:
		return 4
	}
}

func ticketCalibrationLegs(legs []EvaluatedLeg) []EvaluatedLeg {
	primary := primaryMarketLegs(legs, nil)
	out := make([]EvaluatedLeg, 0, len(primary))
	for _, leg := range primary {
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		p := leg.Report.Hit.Prob
		if !(p > 0 && p < 1) {
			continue
		}
		out = append(out, leg)
	}
	return out
}

func ticketPairKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

func bookRefusesPairs(legs []indexedLeg, gameMap map[string]analyzer.Game) map[[2]int]bool {
	out := make(map[[2]int]bool)
	for i := range legs {
		for j := i + 1; j < len(legs); j++ {
			findings := analyzer.Lint(
				[]analyzer.Leg{legs[i].leg.Leg, legs[j].leg.Leg},
				gameMap,
			)
			if hasLintCode(findings, "book_refuses") {
				out[ticketPairKey(legs[i].idx, legs[j].idx)] = true
			}
		}
	}
	return out
}

func validSameGameTicket(picked []indexedLeg, refuses map[[2]int]bool) bool {
	for i := range picked {
		for j := i + 1; j < len(picked); j++ {
			if picked[i].idx == picked[j].idx {
				return false
			}
			if sameGameOpposingLegs(picked[i].leg, picked[j].leg) {
				return false
			}
			if refuses[ticketPairKey(picked[i].idx, picked[j].idx)] {
				return false
			}
		}
	}
	return true
}

func sampleSameGameTickets(
	rng *rand.Rand,
	legs []indexedLeg,
	size int,
	lean string,
	refuses map[[2]int]bool,
) [][]EvaluatedLeg {
	if len(legs) < size {
		return nil
	}
	pool := make([]indexedLeg, 0, len(legs))
	switch lean {
	case ticketLeanOver, ticketLeanUnder:
		for _, leg := range legs {
			if legLean(leg.leg.Leg) == lean {
				pool = append(pool, leg)
			}
		}
	case ticketLeanMixed:
		if !canBeMixedLegs(legs, size) {
			return nil
		}
		pool = append(pool, legs...)
	}
	if len(pool) < size {
		return nil
	}

	seen := make(map[slipKey]bool, ticketSamplePerGame)
	slips := make([][]EvaluatedLeg, 0, ticketSamplePerGame)
	perm := make([]int, len(pool))
	picked := make([]indexedLeg, size)
	for attempt := 0; attempt < ticketSameGameMaxAttempts && len(slips) < ticketSamplePerGame; attempt++ {
		for i := range pool {
			perm[i] = i
		}
		for i := range size {
			j := i + rng.IntN(len(pool)-i)
			perm[i], perm[j] = perm[j], perm[i]
			picked[i] = pool[perm[i]]
		}
		if lean == ticketLeanMixed && ticketLeanOf(picked) != lean {
			continue
		}
		if !validSameGameTicket(picked, refuses) {
			continue
		}
		key := makeSlipKey(picked)
		if seen[key] {
			continue
		}
		seen[key] = true
		slip := make([]EvaluatedLeg, size)
		for i, leg := range picked {
			slip[i] = leg.leg
		}
		slips = append(slips, slip)
	}
	return slips
}

func sampleCrossGameTickets(
	rng *rand.Rand,
	week weekSlate,
	indexedByGame map[string][]indexedLeg,
	size int,
	lean string,
	budget int,
) [][]EvaluatedLeg {
	if budget <= 0 || len(week.games) < size {
		return nil
	}

	games := make([][]indexedLeg, 0, len(week.games))
	allLegs := make([]indexedLeg, 0)
	for _, g := range week.games {
		legs := indexedByGame[g.Game.ID]
		if len(legs) == 0 {
			continue
		}
		pool := make([]indexedLeg, 0, len(legs))
		switch lean {
		case ticketLeanOver, ticketLeanUnder:
			for _, leg := range legs {
				if legLean(leg.leg.Leg) == lean {
					pool = append(pool, leg)
				}
			}
		case ticketLeanMixed:
			pool = append(pool, legs...)
		}
		if len(pool) == 0 {
			continue
		}
		games = append(games, pool)
		if lean == ticketLeanMixed {
			allLegs = append(allLegs, pool...)
		}
	}
	if len(games) < size {
		return nil
	}
	if lean == ticketLeanMixed && !canBeMixedLegs(allLegs, size) {
		return nil
	}

	seen := make(map[slipKey]bool, budget)
	slips := make([][]EvaluatedLeg, 0, budget)
	gamePerm := make([]int, len(games))
	picked := make([]indexedLeg, size)
	maxAttempts := budget * ticketCrossGameAttemptMultiplier
	for attempt := 0; attempt < maxAttempts && len(slips) < budget; attempt++ {
		for i := range games {
			gamePerm[i] = i
		}
		for i := range size {
			j := i + rng.IntN(len(games)-i)
			gamePerm[i], gamePerm[j] = gamePerm[j], gamePerm[i]
			pool := games[gamePerm[i]]
			picked[i] = pool[rng.IntN(len(pool))]
		}
		if lean == ticketLeanMixed && ticketLeanOf(picked) != lean {
			continue
		}
		key := makeSlipKey(picked)
		if seen[key] {
			continue
		}
		seen[key] = true
		slip := make([]EvaluatedLeg, size)
		for i, leg := range picked {
			slip[i] = leg.leg
		}
		slips = append(slips, slip)
	}
	return slips
}

func ticketPredicted(slip []EvaluatedLeg) float64 {
	p := 1.0
	for _, leg := range slip {
		p *= leg.Report.Hit.Prob
	}
	return p
}

func ticketWon(slip []EvaluatedLeg) bool {
	for _, leg := range slip {
		if leg.Result != parlay.Won {
			return false
		}
	}
	return true
}

type ticketCalibrationState struct {
	rowAccums    []*ticketRowAccum
	rowIndex     map[[2]string]int
	bucketAccums map[ticketBucketKey]*ticketGapAccum
	weeksCovered map[weekKey]bool
}

func newTicketCalibrationState() *ticketCalibrationState {
	state := &ticketCalibrationState{
		rowAccums:    make([]*ticketRowAccum, 0, len(ticketLeanOrder)*len(ticketSizeGroups)),
		rowIndex:     make(map[[2]string]int, len(ticketLeanOrder)*len(ticketSizeGroups)),
		bucketAccums: make(map[ticketBucketKey]*ticketGapAccum, len(ticketLeanOrder)*2*len(ticketChanceBucketDefs)),
		weeksCovered: make(map[weekKey]bool),
	}
	for _, lean := range ticketLeanOrder {
		for _, group := range ticketSizeGroups {
			state.rowIndex[[2]string{lean, group.label}] = len(state.rowAccums)
			state.rowAccums = append(state.rowAccums, &ticketRowAccum{
				lean:  lean,
				size:  group.label,
				same:  newTicketGapAccum(),
				cross: newTicketGapAccum(),
			})
		}
	}
	for _, lean := range ticketLeanOrder {
		for _, scope := range []string{ticketScopeSame, ticketScopeCross} {
			for idx := range ticketChanceBucketDefs {
				acc := newTicketGapAccum()
				state.bucketAccums[ticketBucketKey{lean: lean, scope: scope, idx: idx}] = &acc
			}
		}
	}
	return state
}

func (s *ticketCalibrationState) record(
	week weekKey,
	size int,
	lean, scope string,
	gameIDs []string,
	slip []EvaluatedLeg,
) {
	predicted := ticketPredicted(slip)
	won := ticketWon(slip)
	row := s.rowAccums[s.rowIndex[[2]string{lean, ticketSizeLabel(size)}]]
	if scope == ticketScopeSame {
		row.same.add(gameIDs, won, predicted)
	} else {
		row.cross.add(gameIDs, won, predicted)
	}
	bucket := s.bucketAccums[ticketBucketKey{
		lean:  lean,
		scope: scope,
		idx:   ticketChanceBucketIndex(predicted),
	}]
	bucket.add(gameIDs, won, predicted)
	s.weeksCovered[week] = true
}

func ticketWeekIndexedLegs(week weekSlate) map[string][]indexedLeg {
	indexedByGame := make(map[string][]indexedLeg, len(week.games))
	nextIdx := 0
	for _, g := range week.games {
		legs := ticketCalibrationLegs(g.Legs)
		if len(legs) == 0 {
			continue
		}
		indexed := make([]indexedLeg, len(legs))
		for i, leg := range legs {
			indexed[i] = indexedLeg{idx: nextIdx, leg: leg}
			nextIdx++
		}
		indexedByGame[g.Game.ID] = indexed
	}
	return indexedByGame
}

func sampleSameGameTicketsForGame(
	ctx context.Context,
	rng *rand.Rand,
	week weekKey,
	g EvaluatedGame,
	legs []indexedLeg,
	state *ticketCalibrationState,
) error {
	gameMap := map[string]analyzer.Game{g.Game.ID: g.Game}
	refuses := bookRefusesPairs(legs, gameMap)
	for size := ticketSampleMinLegs; size <= ticketSampleMaxLegs; size++ {
		if len(legs) < size {
			continue
		}
		for _, lean := range ticketLeanOrder {
			if err := ctx.Err(); err != nil {
				return err
			}
			for _, slip := range sampleSameGameTickets(rng, legs, size, lean, refuses) {
				state.record(week, size, lean, ticketScopeSame, []string{g.Game.ID}, slip)
			}
		}
	}
	return nil
}

func sampleCrossGameTicketsForWeek(
	ctx context.Context,
	rng *rand.Rand,
	week weekSlate,
	indexedByGame map[string][]indexedLeg,
	state *ticketCalibrationState,
) error {
	budget := ticketSamplePerGame * len(week.games)
	for size := ticketSampleMinLegs; size <= ticketSampleMaxLegs; size++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, lean := range ticketLeanOrder {
			for _, slip := range sampleCrossGameTickets(rng, week, indexedByGame, size, lean, budget) {
				gameIDs := make([]string, 0, len(slip))
				for _, leg := range slip {
					gameIDs = append(gameIDs, leg.GameID)
				}
				state.record(week.key, size, lean, ticketScopeCross, gameIDs, slip)
			}
		}
	}
	return nil
}

func sampleTicketCalibrationWeek(
	ctx context.Context,
	week weekSlate,
	state *ticketCalibrationState,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	//nolint:gosec // Deterministic seeded PRNG required for reproducible synthetic ticket sampling.
	rng := rand.New(rand.NewPCG(
		uint64(max(week.key.season, 0))^0x9e3779b97f4a7c15,
		uint64(max(week.key.weekNum, 0))^0xbf58476d1ce4e5b9,
	))
	indexedByGame := ticketWeekIndexedLegs(week)
	for _, g := range week.games {
		if err := ctx.Err(); err != nil {
			return err
		}
		legs := indexedByGame[g.Game.ID]
		if len(legs) == 0 {
			continue
		}
		if err := sampleSameGameTicketsForGame(ctx, rng, week.key, g, legs, state); err != nil {
			return err
		}
	}
	if err := sampleCrossGameTicketsForWeek(ctx, rng, week, indexedByGame, state); err != nil {
		return err
	}
	runtime.Gosched()
	return nil
}

func finishTicketRow(acc *ticketRowAccum) TicketCalibrationRow {
	same := acc.same.finish()
	cross := acc.cross.finish()
	row := TicketCalibrationRow{
		Lean:  acc.lean,
		Size:  acc.size,
		Same:  same,
		Cross: cross,
	}
	if same.Tickets > 0 || cross.Tickets > 0 {
		row.ExcessPct = same.GapPct - cross.GapPct
	}
	if !same.Enough || !cross.Enough {
		return row
	}
	total := sums{
		acc.same.total[0], acc.same.total[1], acc.same.total[2],
		acc.cross.total[0], acc.cross.total[1], acc.cross.total[2],
	}
	byGame := make(map[string]sums, len(acc.same.byGame)+len(acc.cross.byGame))
	for gid, s := range acc.same.byGame {
		byGame[gid] = sums{s[0], s[1], s[2], 0, 0, 0}
	}
	for gid, s := range acc.cross.byGame {
		cur := byGame[gid]
		cur[3], cur[4], cur[5] = s[0], s[1], s[2]
		byGame[gid] = cur
	}
	se, _, ok := clusteredError(total, byGame, ticketExcessStat)
	if !ok {
		return row
	}
	row.Enough = true
	row.ExcessLow = row.ExcessPct - z95*se*100
	row.ExcessHigh = row.ExcessPct + z95*se*100
	return row
}

func finishTicketBuckets(accums map[ticketBucketKey]*ticketGapAccum) []TicketChanceBucket {
	buckets := make(
		[]TicketChanceBucket,
		0,
		len(ticketLeanOrder)*2*len(ticketChanceBucketDefs),
	)
	for _, lean := range ticketLeanOrder {
		for _, scope := range []string{ticketScopeSame, ticketScopeCross} {
			for idx, def := range ticketChanceBucketDefs {
				acc := accums[ticketBucketKey{lean: lean, scope: scope, idx: idx}]
				buckets = append(buckets, TicketChanceBucket{
					Lean:   lean,
					Scope:  scope,
					Label:  def.label,
					MinPct: def.minP * 100,
					MaxPct: def.maxP * 100,
					Gap:    acc.finish(),
				})
			}
		}
	}
	return buckets
}

// buildTicketCalibrationCtx samples 2-6 leg same-game and cross-game practice
// tickets per week, compares predicted to actual hit rates by lean and size,
// and subtracts the cross-game gap to isolate what sharing a game explains.
func buildTicketCalibrationCtx(ctx context.Context, slate MarketSlate) (TicketCalibration, error) {
	state := newTicketCalibrationState()
	for _, week := range groupWeeks(slate) {
		if err := sampleTicketCalibrationWeek(ctx, week, state); err != nil {
			return TicketCalibration{}, err
		}
	}
	rows := make([]TicketCalibrationRow, 0, len(state.rowAccums))
	for _, acc := range state.rowAccums {
		rows = append(rows, finishTicketRow(acc))
	}
	return TicketCalibration{
		WeeksEvaluated: len(state.weeksCovered),
		Rows:           rows,
		Buckets:        finishTicketBuckets(state.bucketAccums),
	}, nil
}
