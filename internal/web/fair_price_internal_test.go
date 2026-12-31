package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestValuePillViewBadgeOnlyForGoodPriceAndRipOff(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		tag   analyzer.PriceTag
		has   bool
		badge bool
	}{
		{name: "good price", tag: analyzer.PriceTagGood, has: true, badge: true},
		{name: "rip off", tag: analyzer.PriceTagRipOff, has: true, badge: true},
		{name: "fair price", tag: analyzer.PriceTagFair, has: true, badge: false},
		{name: "ungraded", tag: "", has: false, badge: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			view := valuePillView(analyzer.ValueGrade{
				Tag:     tc.tag,
				Score:   90,
				Verdict: "The verdict.",
			}, "/slips/1")
			assert.Equal(t, tc.has, view.Has)
			assert.Equal(t, tc.badge, view.Badge)
		})
	}
	assert.True(t, priceTagBadge(analyzer.PriceTagGood))
	assert.True(t, priceTagBadge(analyzer.PriceTagRipOff))
	assert.False(t, priceTagBadge(analyzer.PriceTagFair))
}

func TestBuildMemberBetsGradeBadgeHidesFairPrice(t *testing.T) {
	t.Parallel()

	bet := func(grade analyzer.PriceTag) record.MemberBet {
		return record.MemberBet{
			Week: db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			Slip: db.Slip{ID: 1, Name: "Week 1", Status: db.SlipGraded, Result: parlay.Won},
			Leg: db.Leg{
				ID:         1,
				SlipID:     1,
				UserID:     1,
				MarketType: "ML",
				Selection:  "BUF ML",
				Odds:       -110,
				Result:     parlay.Won,
			},
			LegGrade: string(grade),
		}
	}
	bets := buildMemberBets([]record.MemberBet{
		bet(analyzer.PriceTagGood),
		bet(analyzer.PriceTagRipOff),
		bet(analyzer.PriceTagFair),
		bet(""),
	}, record.Period{Season: 2025})
	require.Len(t, bets, 4)
	assert.True(t, bets[0].GradeBadge)
	assert.Equal(t, "Good Price", bets[0].Grade)
	assert.True(t, bets[1].GradeBadge)
	assert.Equal(t, "Rip Off", bets[1].Grade)
	assert.False(t, bets[2].GradeBadge, "a Fair Price leg wears no badge in member history")
	assert.Equal(t, "Fair Price", bets[2].Grade, "the tag itself stays available to readers")
	assert.False(t, bets[3].GradeBadge)
}

func TestFeaturedFitTagNeverNamesFairPrice(t *testing.T) {
	t.Parallel()

	card := research.BestFitCard{Report: analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair}}}
	tag, _, _ := featuredFitTag(card)
	assert.NotEqual(t, "Fair Price", tag)

	card.Report.Value.Tag = analyzer.PriceTagGood
	tag, _, _ = featuredFitTag(card)
	assert.Equal(t, "Good Price", tag)
}
