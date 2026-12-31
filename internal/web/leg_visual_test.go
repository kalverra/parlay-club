package web_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
)

// TestPropRowShowsPortraitJerseyAndTeamLogoOnPhones checks the identity
// picture a player prop row carries now that it no longer hides below 640px.
func TestPropRowShowsPortraitJerseyAndTeamLogoOnPhones(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	rendered, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:          "prop-row",
		MarketRow:   true,
		IsOU:        true,
		PlayerName:  "Spencer Rattler",
		Initials:    "SR",
		HeadshotURL: "https://a.espncdn.com/i/headshots/nfl/players/full/1.png",
		Jersey:      "2",
		Position:    "QB",
		Team:        "NO",
		TeamLogo:    "https://a.espncdn.com/i/teamlogos/nfl/500/no.png",
		Visual: webui.LegVisual{
			Show:        true,
			HeadshotURL: "https://a.espncdn.com/i/headshots/nfl/players/full/1.png",
			Initials:    "SR",
			Jersey:      "2",
			Team:        "NO",
			TeamLogo:    "https://a.espncdn.com/i/teamlogos/nfl/500/no.png",
			TeamColor:   "#101820",
			TeamInk:     "#ffffff",
		},
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "232.5", Text: "Over 232.5"},
			{Side: "UNDER", Line: "232.5", Text: "Under 232.5"},
		},
	})
	require.NoError(t, err)
	out := string(rendered)

	assert.Contains(t, out, `data-leg-visual`, "the portrait cluster renders on phones")
	assert.NotContains(t, out, `hidden shrink-0 sm:block`, "the portrait no longer hides below 640px")
	assert.Contains(t, out, `src="https://a.espncdn.com/i/headshots/nfl/players/full/1.png"`)
	assert.Contains(t, out, `style="box-shadow: 0 0 0 2px #101820;"`, "the portrait ring wears the team color")
	assert.Contains(t, out, `data-player-jersey>2</span>`, "the jersey number sits on the portrait")
	assert.Contains(
		t,
		out,
		`style="background-color: #101820; color: #ffffff; box-shadow: 0 0 0 1px var(--surface);"`,
		"the jersey badge wears the team color with readable ink",
	)
	assert.Contains(t, out, `src="https://a.espncdn.com/i/teamlogos/nfl/500/no.png"`,
		"the team logo takes the abbreviation's place in the subline")
	assert.Contains(t, out, `<span class="sr-only">NO</span>`,
		"the team abbreviation stays for assistive tech")
}

// TestGameLineCellsCarryTheTeamLogo checks that a spread or moneyline cell
// shows the team logo and only the line, with the full text kept for assistive
// tech.
func TestGameLineCellsCarryTheTeamLogo(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	rendered, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:    "spread-row",
		Label: "Spread",
		Options: []webui.PickRowView{
			{
				GameID:   "g1",
				Market:   "SPREAD",
				Team:     "ARI",
				Side:     "TEAM",
				Text:     "ARI +7.5",
				CellText: "+7.5",
				TeamLogo: "https://a.espncdn.com/i/teamlogos/nfl/500/ari.png",
			},
			{
				GameID:   "g1",
				Market:   "SPREAD",
				Team:     "NO",
				Side:     "TEAM",
				Text:     "NO -7.5",
				CellText: "-7.5",
				TeamLogo: "https://a.espncdn.com/i/teamlogos/nfl/500/no.png",
			},
		},
	})
	require.NoError(t, err)
	out := string(rendered)

	assert.Contains(t, out, `src="https://a.espncdn.com/i/teamlogos/nfl/500/ari.png"`)
	assert.Contains(t, out, `src="https://a.espncdn.com/i/teamlogos/nfl/500/no.png"`)
	assert.Contains(t, out, `aria-hidden="true">&#43;7.5</span>`,
		"the cell shows the line without the team")
	assert.Contains(t, out, `<span class="sr-only">ARI &#43;7.5</span>`,
		"the cell keeps its full label for assistive tech")
	assert.NotContains(t, out, `aria-hidden="true">ARI`, "the visible cell text drops the team")
}

// TestTeamTotalAndTotalRowsCarryTheirLogoBesideTheLabel checks the label
// column of the two game-line rows whose cells have no team of their own.
func TestTeamTotalAndTotalRowsCarryTheirLogoBesideTheLabel(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	teamTotal, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:     "team-total-row",
		Label:  "ARI team total",
		IsOU:   true,
		Visual: webui.LegVisual{Show: true, Team: "ARI", TeamLogo: "https://a.espncdn.com/ari.png"},
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "17.5", Text: "Over 17.5"},
			{Side: "UNDER", Line: "17.5", Text: "Under 17.5"},
		},
	})
	require.NoError(t, err)
	assert.Contains(t, string(teamTotal), `src="https://a.espncdn.com/ari.png"`)

	total, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:    "total-row",
		Label: "Total",
		IsOU:  true,
		Visual: webui.LegVisual{
			Show:     true,
			AwayTeam: "ARI",
			HomeTeam: "NO",
			AwayLogo: "https://a.espncdn.com/ari.png",
			HomeLogo: "https://a.espncdn.com/no.png",
		},
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "44.5", Text: "Over 44.5"},
			{Side: "UNDER", Line: "44.5", Text: "Under 44.5"},
		},
	})
	require.NoError(t, err)
	out := string(total)
	assert.Contains(t, out, `src="https://a.espncdn.com/ari.png"`)
	assert.Contains(t, out, `src="https://a.espncdn.com/no.png"`)
}

// TestSignalRowCarriesTheLegVisual checks the Signals row leads with the same
// identity picture as the board.
func TestSignalRowCarriesTheLegVisual(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	rendered, err := renderer.RenderPartial("signal-row", webui.SignalRowView{
		SlipID: 7,
		GameID: "g1",
		Market: "PASS_YDS",
		Team:   "NO",
		Side:   "OVER",
		Text:   "Spencer Rattler Over 232.5 Passing Yards",
		Visual: webui.LegVisual{
			Show:        true,
			HeadshotURL: "https://a.espncdn.com/rattler.png",
			Initials:    "SR",
			Jersey:      "2",
			Team:        "NO",
			TeamColor:   "#101820",
			TeamInk:     "#ffffff",
		},
	})
	require.NoError(t, err)
	out := string(rendered)
	assert.Contains(t, out, `data-leg-visual`)
	assert.Contains(t, out, `src="https://a.espncdn.com/rattler.png"`)
	assert.Contains(t, out, `data-player-jersey>2</span>`)
}

// TestSplitLineNamesTheOtherBookInTextOnPhones checks that a 14px book logo
// never stands alone on a phone: the row reads the book code instead.
func TestSplitLineNamesTheOtherBookInTextOnPhones(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	rendered, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:         "split-row",
		MarketRow:  true,
		IsOU:       true,
		PlayerName: "Spencer Rattler",
		SplitLine: &webui.SplitLineParts{
			Raw: "DK 232.5 · FD 234.5",
			Items: []webui.SplitLineItem{
				{Book: "draftkings", Code: "DK", Line: "232.5"},
				{Book: "fanduel", Code: "FD", Line: "234.5"},
			},
			Alternate: &webui.SplitLineItem{Book: "fanduel", Code: "FD", Line: "234.5"},
		},
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "232.5", Text: "Over 232.5"},
			{Side: "UNDER", Line: "234.5", Text: "Under 234.5"},
		},
	})
	require.NoError(t, err)
	out := string(rendered)
	assert.Contains(t, out, `data-split-line-book-code>FD</span>`,
		"the phone row reads the book code as text")
	assert.Contains(t, out, `hidden sm:inline-flex`,
		"the small book logo only appears from 640px up")
}
