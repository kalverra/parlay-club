package picks_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval/picks"
)

func TestParseCSV_ValidMultiSource(t *testing.T) {
	t.Parallel()
	raw := `# External picks fixture

# Comments and blank lines should be skipped

notes,posted_at,slip_type,slip_id,modifier,odds,line,side,market,position,season_type,team,player,week,season,format,picker,source
"start call",2026-09-10,,,standard,,,,,,2,BUF,Josh Allen,1,2026,start_of_week,Andy,ffballers
,2026-09-10T16:00:00Z,power_3,pp-1,,,255.5,MORE,PASS_YDS,QB,2,BUF,Josh Allen,1,2026,prizepicks,Mike,action_network
,,power_3,pp-1,goblin,,225.5,LESS,REC_YDS,WR,,MIN,Justin Jefferson,1,2026,prizepicks,Mike,action_network
,,straight,,,-110,-3.5,TEAM,SPREAD,,,KC,,2,2026,straight,Jason,club
,,parlay,sl-2,,145,,TEAM,ML,,3,KC,,19,2026,parlay,Jason,club
,,,,promo,,0.5,YES,ANYTIME_TD,RB,,SF,Christian McCaffrey,2,2026,prizepicks,Andy,ffballers
`

	got, err := picks.ParseCSV(strings.NewReader(raw))
	require.NoError(t, err)
	require.Len(t, got, 6)

	assert.Equal(t, 6, got[0].Row)
	assert.Equal(t, "ffballers", got[0].Source)
	assert.Equal(t, "Andy", got[0].Picker)
	assert.Equal(t, picks.FormatStartOfWeek, got[0].Format)
	assert.Equal(t, picks.SeasonTypeRegular, got[0].SeasonType)
	assert.Equal(t, picks.ModifierStandard, got[0].Modifier)
	assert.Equal(t, "Josh Allen", got[0].Player)
	assert.Equal(t, "BUF", got[0].Team)
	assert.Nil(t, got[0].Line)
	assert.Equal(t, "start call", got[0].Notes)
	assert.Equal(t, "2026-09-10", got[0].PostedAt.Format("2006-01-02"))

	// MORE -> OVER
	assert.Equal(t, picks.SideOver, got[1].Side)
	require.NotNil(t, got[1].Line)
	assert.InDelta(t, 255.5, *got[1].Line, 1e-9)
	assert.Equal(t, "power_3", got[1].SlipType)
	assert.Equal(t, "pp-1", got[1].SlipID)
	assert.False(t, got[1].PostedAt.IsZero())

	// LESS -> UNDER, goblin modifier
	assert.Equal(t, picks.SideUnder, got[2].Side)
	assert.Equal(t, picks.ModifierGoblin, got[2].Modifier)
	assert.True(t, got[2].Modifier.IsExcludedDFS())

	// Team spread
	assert.Equal(t, picks.MarketSpread, got[3].Market)
	assert.Equal(t, "KC", got[3].Team)
	require.NotNil(t, got[3].Line)
	assert.InDelta(t, -3.5, *got[3].Line, 1e-9)
	assert.Equal(t, -110, got[3].Odds)

	// Moneyline without line, postseason
	assert.Equal(t, picks.MarketMoneyline, got[4].Market)
	assert.Equal(t, picks.SeasonTypePostseason, got[4].SeasonType)
	assert.Nil(t, got[4].Line)
	assert.Equal(t, 145, got[4].Odds)

	// Promo modifier
	assert.Equal(t, picks.ModifierPromo, got[5].Modifier)
	assert.True(t, got[5].Modifier.IsExcludedDFS())
}

func TestParseCSV_AnytimeTDWithoutLine(t *testing.T) {
	t.Parallel()
	raw := "source,picker,format,season,week,player,market,side\n" +
		"club,Adam,straight,2026,1,Derrick Henry,ANYTIME_TD,YES\n"

	got, err := picks.ParseCSV(strings.NewReader(raw))
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Nil(t, got[0].Line)
	assert.Equal(t, picks.MarketAnytimeTD, got[0].Market)
	assert.Equal(t, picks.SideYes, got[0].Side)
}

func TestParseCSV_NewMarketsAndDefensivePositions(t *testing.T) {
	t.Parallel()
	rows := []string{
		"source,picker,format,season,week,player,team,position,market,side,line",
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_COMP,OVER,22.5",
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_ATT,OVER,34.5",
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_INT,UNDER,0.5",
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_RUSH_YDS,OVER,285.5",
		"club,Adam,straight,2025,1,James Cook,BUF,RB,LONGEST_RUSH,OVER,15.5",
		"club,Adam,straight,2025,1,James Cook,BUF,RB,RUSH_TDS,OVER,0.5",
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,TARGETS,OVER,6.5",
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,LONGEST_REC,OVER,21.5",
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,REC_TDS,OVER,0.5",
		"club,Adam,straight,2025,1,Tyler Bass,BUF,K,FG_MADE,OVER,1.5",
		"club,Adam,straight,2025,1,Tyler Bass,BUF,K,XP_MADE,OVER,2.5",
		"club,Adam,straight,2025,1,Greg Rousseau,BUF,DE,SACKS,OVER,0.5",
		"club,Adam,straight,2025,1,Terrel Bernard,BUF,LB,SOLO_TACKLES,OVER,4.5",
		"club,Adam,straight,2025,1,Damar Hamlin,BUF,S,TACKLES_ASSISTS,OVER,7.5",
	}

	got, err := picks.ParseCSV(strings.NewReader(strings.Join(rows, "\n") + "\n"))
	require.NoError(t, err)
	require.Len(t, got, 14)

	defPositions := []string{"DE", "DT", "DL", "EDGE", "LB", "ILB", "OLB", "CB", "S", "FS", "SS", "DB", "NT"}
	var posLines []string
	posLines = append(posLines, "source,picker,format,season,week,player,team,position,market,side,line")
	for _, pos := range defPositions {
		posLines = append(posLines, "club,Adam,straight,2025,1,Def Player,BUF,"+pos+",SOLO_TACKLES,OVER,3.5")
	}
	parsedPos, err := picks.ParseCSV(strings.NewReader(strings.Join(posLines, "\n") + "\n"))
	require.NoError(t, err)
	require.Len(t, parsedPos, len(defPositions))
}

func TestParseCSV_ErrorsWithLineNumbers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		csv     string
		wantErr string
	}{
		{
			name:    "empty csv",
			csv:     "",
			wantErr: "missing header row",
		},
		{
			name:    "unknown column",
			csv:     "source,picker,format,season,week,bogus\nclub,A,straight,2026,1,x\n",
			wantErr: "line 1: unknown column \"bogus\"",
		},
		{
			name:    "duplicate column",
			csv:     "source,picker,format,season,week,source\nclub,A,straight,2026,1,x\n",
			wantErr: "line 1: duplicate column \"source\"",
		},
		{
			name:    "missing required column",
			csv:     "source,picker,format,season\nclub,A,straight,2026\n",
			wantErr: "line 1: missing required column \"week\"",
		},
		{
			name: "invalid season after comment",
			csv: "# comment\n" +
				"source,picker,format,season,week,player\n" +
				"club,A,start_of_week,2026,1,Josh Allen\n" +
				"club,A,start_of_week,1980,1,Josh Allen\n",
			wantErr: "line 4: invalid season \"1980\"",
		},
		{
			name:    "invalid week",
			csv:     "source,picker,format,season,week,player\nclub,A,start_of_week,2026,23,Josh Allen\n",
			wantErr: "line 2: invalid week \"23\"",
		},
		{
			name:    "invalid season_type",
			csv:     "source,picker,format,season,week,season_type,player\nclub,A,start_of_week,2026,1,4,Josh Allen\n",
			wantErr: "line 2: invalid season_type \"4\"",
		},
		{
			name:    "invalid position",
			csv:     "source,picker,format,season,week,position,player\nclub,A,start_of_week,2026,1,FB,Josh Allen\n",
			wantErr: "line 2: invalid position \"FB\"",
		},
		{
			name:    "invalid market",
			csv:     "source,picker,format,season,week,market,side,line,player\nclub,A,straight,2026,1,FAKE_MKT,OVER,10.5,Josh Allen\n",
			wantErr: "line 2: invalid market \"FAKE_MKT\"",
		},
		{
			name:    "invalid side",
			csv:     "source,picker,format,season,week,market,side,line,player\nclub,A,straight,2026,1,PASS_YDS,SIDEWAYS,250.5,Josh Allen\n",
			wantErr: "line 2: invalid side \"SIDEWAYS\"",
		},
		{
			name:    "invalid modifier",
			csv:     "source,picker,format,season,week,modifier,player\nclub,A,start_of_week,2026,1,booster,Josh Allen\n",
			wantErr: "line 2: invalid modifier \"booster\"",
		},
		{
			name:    "invalid line",
			csv:     "source,picker,format,season,week,market,side,line,player\nclub,A,straight,2026,1,PASS_YDS,OVER,abc,Josh Allen\n",
			wantErr: "line 2: invalid line \"abc\"",
		},
		{
			name:    "invalid odds",
			csv:     "source,picker,format,season,week,odds,player\nclub,A,start_of_week,2026,1,0,Josh Allen\n",
			wantErr: "line 2: invalid odds \"0\"",
		},
		{
			name:    "invalid posted_at",
			csv:     "source,picker,format,season,week,posted_at,player\nclub,A,start_of_week,2026,1,09/10/2026,Josh Allen\n",
			wantErr: "line 2: invalid posted_at",
		},
		{
			name:    "missing player for start_of_week",
			csv:     "source,picker,format,season,week,player\nclub,A,start_of_week,2026,1,\n",
			wantErr: "line 2: player is required for format \"start_of_week\"",
		},
		{
			name:    "missing team for spread",
			csv:     "source,picker,format,season,week,market,side,line\nclub,A,straight,2026,1,SPREAD,TEAM,-3.5\n",
			wantErr: "line 2: team is required for market \"SPREAD\"",
		},
		{
			name:    "missing line for pass_yds",
			csv:     "source,picker,format,season,week,market,side,player\nclub,A,straight,2026,1,PASS_YDS,OVER,Josh Allen\n",
			wantErr: "line 2: line is required for market \"PASS_YDS\"",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := picks.ParseCSV(strings.NewReader(tc.csv))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
