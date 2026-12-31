package board_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
)

func snapshotRowKey(row board.Row) string {
	line := ""
	if row.Line != nil {
		line = fmt.Sprintf("%.1f", *row.Line)
	}
	return fmt.Sprintf("%s:%s:%s:%s:%s:%s:%d",
		row.GameID, row.Market, row.Team, row.PlayerID, row.Side, line, row.Odds)
}

func snapshotLegs(legs []board.LegHighlight) string {
	keys := make([]string, len(legs))
	for i, leg := range legs {
		keys[i] = snapshotRowKey(leg.Row)
	}
	return strings.Join(keys, ",")
}

func snapshotParlays(parlays []board.ParlayHighlight) string {
	parts := make([]string, len(parlays))
	for i, parlay := range parlays {
		parts[i] = snapshotLegs(parlay.Legs)
	}
	return strings.Join(parts, ";")
}

func snapshotStarterBases(bases []board.StarterBase) string {
	parts := make([]string, len(bases))
	for i, base := range bases {
		parts[i] = string(base.Style) + ":" + snapshotLegs(base.Legs)
	}
	return strings.Join(parts, ";")
}

func captureSuggestionSnapshot() string {
	var lines []string
	add := func(name, value string) {
		lines = append(lines, name+"="+value)
	}

	games, rows := highlightFixture()
	for _, mode := range []board.RiskMode{"", board.RiskBalanced, board.RiskSafe, board.RiskLongshot} {
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       4,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
			RiskMode:      mode,
		})
		add("highlights:"+string(mode), snapshotLegs(got.Legs)+"|"+snapshotParlays(got.Parlays))
	}

	fitGames, fitRows := fitFixture()
	slipLeg := analyzer.Leg{
		ID: 1, Owner: "Ada", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
		PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Odds: -110,
	}
	for _, mode := range []board.RiskMode{"", board.RiskBalanced, board.RiskSafe, board.RiskLongshot} {
		got := board.SelectHighlights(fitRows, fitGames, nil, board.HighlightOptions{
			MaxLegs:       3,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
			RiskMode:      mode,
			SlipLegs:      []analyzer.Leg{slipLeg},
		})
		add("fit:"+string(mode), snapshotLegs(got.Legs)+"|"+snapshotParlays(got.Parlays))
	}

	optRows, optGames := optimizerFixture()
	for _, mode := range []board.RiskMode{board.RiskSafe, board.RiskBalanced, board.RiskLongshot} {
		for target := 2; target <= 6; target++ {
			got := board.OptimizeParlays(optRows, optGames, board.OptimizeOptions{
				TargetLegs:    target,
				MaxParlays:    2,
				MaxPerPlayer:  1,
				MaxPerGame:    1,
				ExcludePicked: true,
				RiskMode:      mode,
			})
			add(fmt.Sprintf("optimizer:%s:%d", mode, target), snapshotParlays(got))
		}
		for target := 2; target <= 6; target++ {
			got := board.OptimizeParlays(optRows, optGames, board.OptimizeOptions{
				TargetLegs:    target,
				MaxParlays:    2,
				MaxPerPlayer:  1,
				MaxPerGame:    2,
				ExcludePicked: true,
				RiskMode:      mode,
			})
			add(fmt.Sprintf("optimizer-%d:%s:%d", 2, mode, target), snapshotParlays(got))
		}
	}

	baseRows, baseGames := starterFullSlateFixture()
	bases := board.BuildStarterBases(baseRows, baseGames, board.StarterBaseOptions{MaxBases: 5})
	add("starter:full", snapshotStarterBases(bases))

	loaderGames, loaderRows, _ := starterLoaderFixture()
	loaderBases := board.BuildStarterBases(loaderRows, loaderGames, board.StarterBaseOptions{MaxBases: 5})
	add("starter:loader", snapshotStarterBases(loaderBases))

	return strings.Join(lines, "\n")
}

const expectedSuggestionSnapshot = `highlights:=g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105,g1:REC_YDS:BUF:wr1:OVER:38.5:-115,g1:PASS_TDS:BUF:qb1:OVER:1.5:-120|g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105;g2:REC_YDS:KC:wr3:OVER:38.5:-105,g1:REC_YDS:BUF:wr1:OVER:38.5:-115
highlights:balanced=g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105,g1:REC_YDS:BUF:wr1:OVER:38.5:-115,g1:PASS_TDS:BUF:qb1:OVER:1.5:-120|g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105;g2:REC_YDS:KC:wr3:OVER:38.5:-105,g1:REC_YDS:BUF:wr1:OVER:38.5:-115
highlights:safe=g1:PASS_TDS:BUF:qb1:OVER:1.5:-120,g1:REC_YDS:BUF:wr1:OVER:38.5:-115,g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105|g1:RUSH_YDS:BUF:rb1:OVER:44.5:-105,g2:REC_YDS:KC:wr3:OVER:38.5:-105;g1:REC_YDS:BUF:wr1:OVER:38.5:-115,g2:REC_YDS:KC:wr3:OVER:38.5:-105
highlights:longshot=|
fit:=g2:SPREAD:KC::TEAM:-3.0:-110,g1:REC_YDS:BUF:shakir:OVER:68.5:-110|
fit:balanced=g2:SPREAD:KC::TEAM:-3.0:-110,g1:REC_YDS:BUF:shakir:OVER:68.5:-110|
fit:safe=g2:SPREAD:KC::TEAM:-3.0:-110,g1:REC_YDS:BUF:shakir:OVER:68.5:-110|
fit:longshot=|
optimizer:safe:2=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145
optimizer:safe:3=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145
optimizer:safe:4=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145,g5:RECEPTIONS:H5:p_safe_5:OVER:4.5:-145
optimizer:safe:5=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145
optimizer:safe:6=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145,g5:RECEPTIONS:H5:p_safe_5:OVER:4.5:-145
optimizer-2:safe:2=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145
optimizer-2:safe:3=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145
optimizer-2:safe:4=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145,g5:RECEPTIONS:H5:p_safe_5:OVER:4.5:-145
optimizer-2:safe:5=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145
optimizer-2:safe:6=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145,g4:RECEPTIONS:H4:p_safe_4:OVER:4.5:-145,g5:RECEPTIONS:H5:p_safe_5:OVER:4.5:-145
optimizer:balanced:2=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145
optimizer:balanced:3=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer:balanced:4=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:REC_YDS:A1:p_bal_1:OVER:55.5:-110,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer:balanced:5=g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:REC_YDS:A1:p_bal_1:OVER:55.5:-110,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer:balanced:6=g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:REC_YDS:A1:p_bal_1:OVER:55.5:-110,g2:REC_YDS:A2:p_bal_2:OVER:55.5:-110,g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer-2:balanced:2=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145;g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145
optimizer-2:balanced:3=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer-2:balanced:4=g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:REC_YDS:A0:p_bal_0:OVER:55.5:-110,g1:REC_YDS:A1:p_bal_1:OVER:55.5:-110,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer-2:balanced:5=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g0:RECEPTIONS:H0:p_safe_0:OVER:4.5:-145,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145
optimizer-2:balanced:6=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:REC_YDS:A1:p_bal_1:OVER:55.5:-110,g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g2:RECEPTIONS:H2:p_safe_2:OVER:4.5:-145,g3:RECEPTIONS:H3:p_safe_3:OVER:4.5:-145;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g2:REC_YDS:A2:p_bal_2:OVER:55.5:-110,g3:REC_YDS:A3:p_bal_3:OVER:55.5:-110,g4:REC_YDS:A4:p_bal_4:OVER:55.5:-110,g5:REC_YDS:A5:p_bal_5:OVER:55.5:-110,g1:RECEPTIONS:H1:p_safe_1:OVER:4.5:-145
optimizer:longshot:2=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220
optimizer:longshot:3=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220
optimizer:longshot:4=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220,g5:ANYTIME_TD:H5:p_long_5:OVER:0.5:220
optimizer:longshot:5=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220
optimizer:longshot:6=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220,g5:ANYTIME_TD:H5:p_long_5:OVER:0.5:220
optimizer-2:longshot:2=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220
optimizer-2:longshot:3=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220
optimizer-2:longshot:4=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220;g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220,g5:ANYTIME_TD:H5:p_long_5:OVER:0.5:220
optimizer-2:longshot:5=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220
optimizer-2:longshot:6=g0:ANYTIME_TD:H0:p_long_0:OVER:0.5:220,g1:ANYTIME_TD:H1:p_long_1:OVER:0.5:220,g2:ANYTIME_TD:H2:p_long_2:OVER:0.5:220,g3:ANYTIME_TD:H3:p_long_3:OVER:0.5:220,g4:ANYTIME_TD:H4:p_long_4:OVER:0.5:220,g5:ANYTIME_TD:H5:p_long_5:OVER:0.5:220
starter:full=clean_lines:g00:SPREAD:H00::TEAM:-2.5:-110,g01:SPREAD:H01::TEAM:-2.5:-110;price_shopper:g01:SPREAD:H01::TEAM:-2.5:-110,g00:PASS_TDS:H00:g00_p00:OVER:55.5:-110;game_script_stack:g00:PASS_TDS:H00:g00_p00:OVER:55.5:-110,g00:RECEPTIONS:H00:g00_p02:OVER:55.5:-110;honest_longshot:g00:ML:A00::TEAM::130,g01:ML:A01::TEAM::130,g02:ML:A02::TEAM::130
starter:loader=clean_lines:g1:SPREAD:BUF::TEAM:-2.5:-110,g2:TOTAL:::OVER:45.5:-110;all_day_sweat:g1:SPREAD:BUF::TEAM:-2.5:-110,g3:ML:PHI::TEAM::-150`

func TestSuggestionOutputSnapshot(t *testing.T) {
	t.Parallel()

	assert.Equal(t, expectedSuggestionSnapshot, captureSuggestionSnapshot())
}
