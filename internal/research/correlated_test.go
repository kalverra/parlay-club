package research

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
)

func TestCorrelatedMetricDefsByMarket(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		market string
		keys   []string
		labels []string
	}{
		{
			name:   "WR receiving yards",
			market: market.RecYds,
			keys:   []string{"snap_pct", "targets", "target_share", "air_yards", "yac", "explosive_plays"},
			labels: []string{"Snap %", "Targets", "Target Share", "Air Yards", "YAC", "20+ Yd Plays"},
		},
		{
			name:   "TE receptions",
			market: market.Receptions,
			keys:   []string{"snap_pct", "targets", "target_share", "air_yards", "yac", "explosive_plays"},
			labels: []string{"Snap %", "Targets", "Target Share", "Air Yards", "YAC", "20+ Yd Plays"},
		},
		{
			name:   "WR targets",
			market: market.Targets,
			keys:   []string{"snap_pct", "targets", "target_share", "air_yards", "yac", "explosive_plays"},
			labels: []string{"Snap %", "Targets", "Target Share", "Air Yards", "YAC", "20+ Yd Plays"},
		},
		{
			name:   "RB rushing yards",
			market: market.RushYds,
			keys:   []string{"snap_pct", "carries", "carry_share", "explosive_plays"},
			labels: []string{"Snap %", "Carries", "Carry Share", "20+ Yd Runs"},
		},
		{
			name:   "RB rushing attempts",
			market: market.RushAtt,
			keys:   []string{"snap_pct", "carries", "carry_share", "explosive_plays"},
			labels: []string{"Snap %", "Carries", "Carry Share", "20+ Yd Runs"},
		},
		{
			name:   "RB rush plus receiving yards",
			market: market.RushRecYds,
			keys:   []string{"snap_pct", "carries", "targets", "explosive_plays"},
			labels: []string{"Snap %", "Carries", "Targets", "20+ Yd Runs"},
		},
		{
			name:   "QB passing yards",
			market: market.PassYds,
			keys:   []string{"pass_att", "cpoe", "total_epa", "air_yards"},
			labels: []string{"Pass Att", "CPOE", "Total EPA", "Air Yards"},
		},
		{
			name:   "QB pass plus rush yards",
			market: market.PassRushYds,
			keys:   []string{"pass_att", "cpoe", "total_epa", "air_yards"},
			labels: []string{"Pass Att", "CPOE", "Total EPA", "Air Yards"},
		},
		{
			name:   "defensive snaps overlay",
			market: market.Sacks,
			keys:   []string{"def_snap_pct"},
			labels: []string{"Def Snap %"},
		},
		{
			name:   "anytime touchdown",
			market: market.AnytimeTD,
			keys:   []string{"rz_opps", "snap_pct", "touches"},
			labels: []string{"RZ Opps", "Snap %", "Touches"},
		},
		{
			name:   "kicker has no correlated metrics",
			market: market.KickerPts,
			keys:   nil,
			labels: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			defs := correlatedMetricDefs(tt.market)
			require.Len(t, defs, len(tt.keys))
			for i, def := range defs {
				assert.Equal(t, tt.keys[i], def.Key)
				assert.Equal(t, tt.labels[i], def.Label)
			}
		})
	}
}

func TestCorrelatedMetricFormatters(t *testing.T) {
	t.Parallel()

	weeks := []db.NFLversePlayerWeek{{
		OffensePct:   0.85,
		Targets:      9,
		TargetShare:  0.30,
		Carries:      14,
		CarryShare:   0.60,
		PassAtt:      34,
		CPOE:         4.2,
		TotalEPA:     -1.5,
		RZOpps:       3,
		RecAirYards:  75,
		PassAirYards: 210,
		RecYAC:       42,
		Rec20:        2,
		Rush20:       1,
		DefensePct:   0.72,
	}}
	defs := map[string]correlatedMetricDef{}
	for _, def := range correlatedMetricDefs(market.AnytimeTD) {
		defs[def.Key] = def
	}
	assert.Equal(t, "3", defs[correlatedKeyRZOpps].Format(defs[correlatedKeyRZOpps].Extract(weeks[0])))
	assert.Equal(t, "85%", defs[correlatedKeySnapPct].Format(defs[correlatedKeySnapPct].Extract(weeks[0])))
	assert.Equal(t, "23", defs[correlatedKeyTouches].Format(defs[correlatedKeyTouches].Extract(weeks[0])))

	wrDefs := map[string]correlatedMetricDef{}
	for _, def := range correlatedMetricDefs(market.RecYds) {
		wrDefs[def.Key] = def
	}
	assert.Equal(t, "9", wrDefs[correlatedKeyTargets].Format(wrDefs[correlatedKeyTargets].Extract(weeks[0])))
	assert.Equal(t, "30%", wrDefs[correlatedKeyTargetShare].Format(wrDefs[correlatedKeyTargetShare].Extract(weeks[0])))
	assert.Equal(t, "75", wrDefs[correlatedKeyAirYards].Format(wrDefs[correlatedKeyAirYards].Extract(weeks[0])))
	assert.Equal(t, "42", wrDefs[correlatedKeyYAC].Format(wrDefs[correlatedKeyYAC].Extract(weeks[0])))
	assert.Equal(t, "2", wrDefs[correlatedKeyExplosive20].Format(wrDefs[correlatedKeyExplosive20].Extract(weeks[0])))

	defDefs := map[string]correlatedMetricDef{}
	for _, def := range correlatedMetricDefs(market.Sacks) {
		defDefs[def.Key] = def
	}
	assert.Equal(t, "72%", defDefs[correlatedKeyDefSnapPct].Format(defDefs[correlatedKeyDefSnapPct].Extract(weeks[0])))

	qbDefs := map[string]correlatedMetricDef{}
	for _, def := range correlatedMetricDefs(market.PassYds) {
		qbDefs[def.Key] = def
	}
	assert.Equal(t, "34", qbDefs[correlatedKeyPassAtt].Format(qbDefs[correlatedKeyPassAtt].Extract(weeks[0])))
	assert.Equal(t, "+4.2%", qbDefs[correlatedKeyCPOE].Format(qbDefs[correlatedKeyCPOE].Extract(weeks[0])))
	assert.Equal(t, "-1.5", qbDefs[correlatedKeyTotalEPA].Format(qbDefs[correlatedKeyTotalEPA].Extract(weeks[0])))
	assert.Equal(t, "210", qbDefs[correlatedKeyAirYards].Format(qbDefs[correlatedKeyAirYards].Extract(weeks[0])))
}

func TestBuildCorrelatedStatsAlignsToChartBars(t *testing.T) {
	t.Parallel()

	report := &PlayerReport{
		PlayerChart: BarChart{
			Bars: []HitBar{
				{Index: 1},
				{Index: 2},
				{Index: 3},
				{Index: 4},
				{Index: 5},
			},
		},
	}
	entries := []espn.GameLogEntry{
		{Week: 10, Opponent: "NYG"},
		{Week: 9, Opponent: "PHI"},
		{Week: 8, Opponent: "DAL"},
		{Week: 7, Opponent: "WAS"},
		{Week: 6, Opponent: "CAR"},
	}
	// Store returns weeks most recent first; week 7 is absent so bar 2 has no value.
	weeks := []db.NFLversePlayerWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 10, Opponent: "NYG", OffensePct: 0.95, Targets: 12, TargetShare: 0.40},
		{Season: 2026, SeasonType: 2, WeekNum: 9, Opponent: "PHI", OffensePct: 0.90, Targets: 10, TargetShare: 0.30},
		{Season: 2026, SeasonType: 2, WeekNum: 8, Opponent: "DAL", OffensePct: 0.60, Targets: 6, TargetShare: 0.20},
		{Season: 2026, SeasonType: 2, WeekNum: 6, Opponent: "CAR", OffensePct: 0.40, Targets: 2, TargetShare: 0.10},
	}

	buildCorrelatedStats(report, weeks, entries, market.RecYds)
	require.Len(t, report.CorrelatedStats, 6)

	snap := report.CorrelatedStats[0]
	assert.Equal(t, "snap_pct", snap.Key)
	assert.Equal(t, "Snap %", snap.Label)
	require.Len(t, snap.Values, 5)
	require.NotNil(t, snap.Values[0].Value)
	assert.InDelta(t, 0.40, *snap.Values[0].Value, 1e-9)
	assert.Equal(t, "40%", snap.Values[0].Display)
	assert.Nil(t, snap.Values[1].Value, "missing week omits cleanly")
	assert.Empty(t, snap.Values[1].Display)
	require.NotNil(t, snap.Values[2].Value)
	assert.InDelta(t, 0.60, *snap.Values[2].Value, 1e-9)
	require.NotNil(t, snap.Values[4].Value)
	assert.InDelta(t, 0.95, *snap.Values[4].Value, 1e-9)

	// Season avg over all four weeks; recent-3 avg over weeks 8-10.
	assert.InDelta(t, 0.7125, snap.SeasonAvg, 1e-9)
	assert.InDelta(t, 0.8166666667, snap.RecentAvg, 1e-9)
	assert.InDelta(t, 0.1041666667, snap.Delta, 1e-9)
	assert.Equal(t, "82%", snap.RecentAvgDisplay)
	assert.Equal(t, "71%", snap.SeasonAvgDisplay)
	assert.Equal(t, "+10%", snap.DeltaDisplay)
	assert.Equal(t, TrendUp, snap.Trend)

	targets := report.CorrelatedStats[1]
	assert.Equal(t, "targets", targets.Key)
	assert.Equal(t, "2", targets.Values[0].Display)
	assert.Nil(t, targets.Values[1].Value)
	assert.Equal(t, "12", targets.Values[4].Display)
	assert.Equal(t, TrendUp, targets.Trend)

	share := report.CorrelatedStats[2]
	assert.Equal(t, "target_share", share.Key)
	assert.Equal(t, "10%", share.Values[0].Display)
	assert.Equal(t, "30%", share.RecentAvgDisplay)
	assert.Equal(t, "25%", share.SeasonAvgDisplay)
	assert.Equal(t, "+5%", share.DeltaDisplay)
	assert.Equal(t, "40%", share.Values[4].Display)
	assert.Equal(t, TrendUp, share.Trend)
}

func TestCorrelatedTrendMatchesDisplayPrecision(t *testing.T) {
	t.Parallel()

	report := &PlayerReport{
		PlayerChart: BarChart{
			Bars: []HitBar{
				{Index: 1},
				{Index: 2},
				{Index: 3},
				{Index: 4},
			},
		},
	}
	entries := []espn.GameLogEntry{
		{Week: 4},
		{Week: 3},
		{Week: 2},
		{Week: 1},
	}
	// Recent-3 targets average 7.333 vs a 7.0 season average: a 0.333 delta
	// that clears the relative threshold but renders as "0".
	weeks := []db.NFLversePlayerWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 1, Targets: 6, OffensePct: 0.55, TargetShare: 0.18},
		{Season: 2026, SeasonType: 2, WeekNum: 2, Targets: 7, OffensePct: 0.60, TargetShare: 0.20},
		{Season: 2026, SeasonType: 2, WeekNum: 3, Targets: 7, OffensePct: 0.65, TargetShare: 0.22},
		{Season: 2026, SeasonType: 2, WeekNum: 4, Targets: 8, OffensePct: 0.70, TargetShare: 0.24},
	}

	buildCorrelatedStats(report, weeks, entries, market.RecYds)
	require.Len(t, report.CorrelatedStats, 6)

	targets := report.CorrelatedStats[1]
	assert.InDelta(t, 1.0/3.0, targets.Delta, 1e-6)
	assert.Equal(t, "0", targets.DeltaDisplay)
	assert.Equal(t, TrendFlat, targets.Trend, "a whole-number delta that renders 0 must not show a trend arrow")
}

func TestTrendForMetricDelta(t *testing.T) {
	t.Parallel()

	assert.Equal(t, TrendFlat, trendForMetricDelta(0.0045, 0.20, formatSignedPercent(0.0045)))
	assert.Equal(t, TrendUp, trendForMetricDelta(0.01, 0.20, formatSignedPercent(0.01)))
	assert.Equal(t, TrendFlat, trendForMetricDelta(-0.0001, 4.0, formatCPOE(-0.0001)))
	assert.Equal(t, TrendFlat, trendForMetricDelta(0.04, 1.0, formatSignedDecimal(0.04)))
	assert.Equal(t, TrendFlat, trendForMetricDelta(-0.3, 7.0, formatSignedWhole(-0.3)))
	assert.Equal(t, TrendDown, trendForMetricDelta(-0.6, 7.0, formatSignedWhole(-0.6)))
}

func TestTrendForDelta(t *testing.T) {
	t.Parallel()

	assert.Equal(t, TrendUp, trendForDelta(1.0, 8.0))
	assert.Equal(t, TrendDown, trendForDelta(-1.0, 8.0))
	assert.Equal(t, TrendFlat, trendForDelta(0.1, 8.0))
	assert.Equal(t, TrendFlat, trendForDelta(0.0005, 0))
	assert.Equal(t, TrendUp, trendForDelta(0.002, 0))
	assert.Equal(t, TrendFlat, trendForDelta(0, 0))
	assert.Equal(t, TrendDown, trendForDelta(-5.0, -10.0))
}

func TestBuildExpectedVsActual(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		market     string
		weeks      []db.NFLversePlayerWeek
		wantNil    bool
		wantLabel  string
		wantUnit   string
		wantActual float64
		wantExp    float64
		wantGapPct float64
		wantSumm   string
	}{
		{
			name:   "QB pass yards meaningful gap",
			market: market.PassYds,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 6, PassYds: 300, ExpPassYds: 200},
				{WeekNum: 7, PassYds: 300, ExpPassYds: 200},
				{WeekNum: 8, PassYds: 300, ExpPassYds: 200},
				{WeekNum: 9, PassYds: 300, ExpPassYds: 200},
				{WeekNum: 10, PassYds: 300, ExpPassYds: 200},
			},
			wantLabel:  "xYds",
			wantUnit:   "yds",
			wantActual: 300,
			wantExp:    200,
			wantGapPct: 50,
			wantSumm:   "Actual 300 vs 200 exp yds",
		},
		{
			name:   "small gap omitted",
			market: market.RecYds,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, RecYds: 105, ExpRecYds: 100},
			},
			wantNil: true,
		},
		{
			name:   "zero expected omitted",
			market: market.RecYds,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, RecYds: 105, ExpRecYds: 0},
			},
			wantNil: true,
		},
		{
			name:   "RB rush yards meaningful gap",
			market: market.RushYds,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 9, RushYds: 100, ExpRushYds: 60},
				{WeekNum: 10, RushYds: 80, ExpRushYds: 60},
			},
			wantLabel:  "xYds",
			wantUnit:   "yds",
			wantActual: 90,
			wantExp:    60,
			wantGapPct: 50,
			wantSumm:   "Actual 90 vs 60 exp yds",
		},
		{
			name:   "receptions meaningful gap",
			market: market.Receptions,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, Receptions: 6, ExpReceptions: 4},
			},
			wantLabel:  "xRec",
			wantUnit:   "rec",
			wantActual: 6,
			wantExp:    4,
			wantGapPct: 50,
			wantSumm:   "Actual 6.0 vs 4.0 exp rec",
		},
		{
			name:   "anytime touchdown sums rush and receiving",
			market: market.AnytimeTD,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, RushTDs: 1, RecTDs: 1, ExpRushTDs: 0.4, ExpRecTDs: 0.2},
			},
			wantLabel:  "xTD",
			wantUnit:   "TD",
			wantActual: 2,
			wantExp:    0.6,
			wantGapPct: 233.3333333333,
			wantSumm:   "Actual 2.0 vs 0.6 exp TD",
		},
		{
			name:   "pass plus rush yards sums both",
			market: market.PassRushYds,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, PassYds: 250, RushYds: 50, ExpPassYds: 200, ExpRushYds: 20},
			},
			wantLabel:  "xYds",
			wantUnit:   "yds",
			wantActual: 300,
			wantExp:    220,
			wantGapPct: 36.3636363636,
			wantSumm:   "Actual 300 vs 220 exp yds",
		},
		{
			name:   "no expected mapping omitted",
			market: market.Targets,
			weeks: []db.NFLversePlayerWeek{
				{WeekNum: 10, Targets: 10},
			},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := buildExpectedVsActual(tt.weeks, tt.market)
			if tt.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.wantLabel, got.Label)
			assert.Equal(t, tt.wantUnit, got.Unit)
			assert.InDelta(t, tt.wantActual, got.Actual, 1e-9)
			assert.InDelta(t, tt.wantExp, got.Expected, 1e-9)
			assert.InDelta(t, tt.wantActual-tt.wantExp, got.Delta, 1e-9)
			assert.InDelta(t, tt.wantGapPct, got.GapPct, 1e-6)
			assert.Equal(t, tt.wantSumm, got.Summary)
			assert.GreaterOrEqual(t, got.ActualPct, 8)
			assert.GreaterOrEqual(t, got.ExpectedPct, 8)
		})
	}
}

func TestLoadPlayerPopulatesCorrelatedStats(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)
	require.NotZero(t, week.ID)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "4362628",
			Team:      "CIN",
			FullName:  "Ja'Marr Chase",
			Position:  "WR",
			UpdatedAt: now,
		},
	}))
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "4362628",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[100,50,0,120,80.5]}`,
		GamesJSON:   `[{"week":10,"opponent":"PIT"},{"week":9,"opponent":"LV"},{"week":8,"opponent":"PHI"},{"week":7,"opponent":"CLE"},{"week":6,"opponent":"NYG"}]`,
		UpdatedAt:   now,
	}))
	recYds := []int{80, 50, 60, 90, 110}
	expRecYds := []float64{50, 40, 45, 60, 70}
	weeks := make([]db.NFLversePlayerWeek, 0, 5)
	opponents := []string{"NYG", "CLE", "PHI", "LV", "PIT"}
	for i := range 5 {
		weeks = append(weeks, db.NFLversePlayerWeek{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     6 + i,
			ESPNID:      "4362628",
			Team:        "CIN",
			Opponent:    opponents[i],
			PlayerName:  "Ja'Marr Chase",
			Position:    "WR",
			OffensePct:  0.80 + float64(i)*0.04,
			Targets:     6 + i,
			TargetShare: 0.20 + float64(i)*0.02,
			RecYds:      recYds[i],
			RecAirYards: 40 + i*5,
			RecYAC:      25 + i*2,
			Rec20:       1 + i%2,
			ExpRecYds:   expRecYds[i],
			UpdatedAt:   now,
		})
	}
	_, err = store.UpsertNFLversePlayerWeeks(ctx, weeks)
	require.NoError(t, err)

	svc := New(store, func() time.Time { return now }, zerolog.Nop())
	report, err := svc.LoadPlayer(ctx, PlayerRequest{
		AthleteID: "4362628",
		Market:    market.RecYds,
	})
	require.NoError(t, err)
	require.Len(t, report.PlayerChart.Bars, 5)
	require.Len(t, report.CorrelatedStats, 6)
	assert.Equal(t, []string{"Snap %", "Targets", "Target Share", "Air Yards", "YAC", "20+ Yd Plays"}, []string{
		report.CorrelatedStats[0].Label,
		report.CorrelatedStats[1].Label,
		report.CorrelatedStats[2].Label,
		report.CorrelatedStats[3].Label,
		report.CorrelatedStats[4].Label,
		report.CorrelatedStats[5].Label,
	})
	require.Len(t, report.CorrelatedStats[0].Values, 5)
	require.NotNil(t, report.CorrelatedStats[0].Values[0].Value)
	assert.InDelta(t, 0.80, *report.CorrelatedStats[0].Values[0].Value, 1e-9)
	assert.Equal(t, "80%", report.CorrelatedStats[0].Values[0].Display)
	assert.Equal(t, "6", report.CorrelatedStats[1].Values[0].Display)
	assert.Equal(t, "20%", report.CorrelatedStats[2].Values[0].Display)
	assert.Equal(t, "40", report.CorrelatedStats[3].Values[0].Display)
	assert.Equal(t, "25", report.CorrelatedStats[4].Values[0].Display)
	assert.Equal(t, "1", report.CorrelatedStats[5].Values[0].Display)
	require.NotNil(t, report.CorrelatedStats[0].Values[4].Value)
	assert.InDelta(t, 0.96, *report.CorrelatedStats[0].Values[4].Value, 1e-9)
	assert.Equal(t, TrendUp, report.CorrelatedStats[0].Trend)

	require.NotNil(t, report.ExpectedVsActual)
	assert.Equal(t, "xYds", report.ExpectedVsActual.Label)
	assert.InDelta(t, 78, report.ExpectedVsActual.Actual, 1e-9)
	assert.InDelta(t, 53, report.ExpectedVsActual.Expected, 1e-9)
	assert.Contains(t, report.ExpectedVsActual.Summary, "Actual 78 vs 53 exp yds")
}
