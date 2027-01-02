package web_test

import (
	"context"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/oddsync"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/tz"
	webui "github.com/kalverra/parlay-club/internal/web"
)

var htmlTagRE = regexp.MustCompile(`<[^>]*>`)

// visibleText strips tags and collapses whitespace so assertions check what a
// person actually sees rather than title attributes or hidden markup.
func visibleText(raw string) string {
	text := htmlTagRE.ReplaceAllString(html.UnescapeString(raw), " ")
	return strings.Join(strings.Fields(text), " ")
}

// addSecondGame writes another week game with its own teams.
func addSecondGame(t *testing.T, fixture *slipFixture) db.Game {
	t.Helper()

	return addSecondGameAt(
		t,
		fixture,
		"401772099",
		"CIN",
		"CLE",
		"Cincinnati Bengals",
		"Cleveland Browns",
		gameKickoff().Add(24*time.Hour),
	)
}

// addSecondGameAt writes another week game at a chosen kickoff.
func addSecondGameAt(
	t *testing.T,
	fixture *slipFixture,
	id, away, home, awayName, homeName string,
	kickoff time.Time,
) db.Game {
	t.Helper()

	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         id,
		WeekID:     fixture.week.ID,
		HomeTeam:   home,
		AwayTeam:   away,
		HomeName:   homeName,
		AwayName:   awayName,
		HomeESPNID: "4",
		AwayESPNID: "5",
		Kickoff:    kickoff,
		Status:     db.GameScheduled,
		VenueID:    new("1"),
		VenueName:  new("A stadium"),
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)
	return game
}

// addPropOdds writes one prop row for both DraftKings and FanDuel.
func addPropOdds(t *testing.T, store *db.Store, gameID, market, player string, line float64, price int) {
	t.Helper()

	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: market,
			Team:       "BUF",
			PlayerName: player,
			Side:       "OVER",
			Line:       new(line),
			Price:      price,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: market,
			Team:       "BUF",
			PlayerName: player,
			Side:       "OVER",
			Line:       new(line),
			Price:      price,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)
}

// addSpreadOdds gives a game one line so its card can offer to load props.
func addSpreadOdds(t *testing.T, store *db.Store, gameID, team string) {
	t.Helper()

	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       team,
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       team,
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)
}

// addGoodPriceSpreadOdds adds a spread whose FanDuel price beats the median
// across four books, giving the row a positive measured price row.
func addGoodPriceSpreadOdds(t *testing.T, store *db.Store, gameID, team string) {
	t.Helper()

	addSpreadOdds(t, store, gameID, team)
	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     gameID,
			Book:       "betmgm",
			MarketType: "SPREAD",
			Team:       team,
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -125,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       team,
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -130,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)
}

// seedSignalBoard builds two games where every signal filter has one match:
// Fanduel's BUF moneyline is +EV and a Good Price against Pinnacle, Khalil
// Shakir has a favorable receiving-yards trend, and CIN/CLE has no signals.
func seedSignalBoard(t *testing.T, fixture *slipFixture) (db.Game, db.Game) {
	t.Helper()

	now := time.Now().UTC()
	game := addGame(t, fixture, gameKickoff())
	injuries := `[{"team":{"abbreviation":"BUF"},"injuries":[{"athlete":{"id":"wr-out","displayName":"Other Receiver","position":{"abbreviation":"WR"}},"status":"Out","details":{"type":"Hamstring"}}]}]`
	game.InjuriesJSON = &injuries
	_, upsertErr := fixture.store.UpsertGame(t.Context(), game)
	require.NoError(t, upsertErr)
	other := addSecondGameAt(
		t, fixture, "401772099", "CIN", "CLE", "Cincinnati Bengals", "Cleveland Browns",
		game.Kickoff,
	)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "wr-shakir", FullName: "Khalil Shakir", Team: "BUF", Position: "WR", UpdatedAt: now},
		{
			AthleteID: "wr-out", FullName: "Other Receiver", Team: "BUF", Position: "WR",
			InjuryStatus: "Out", InjuryDate: now.Format(time.RFC3339), UpdatedAt: now,
		},
		{AthleteID: "qb-allen", FullName: "Josh Allen", Team: "BUF", Position: "QB", UpdatedAt: now},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "wr-shakir",
		GamesPlayed: 4,
		StatsJSON:   `{"REC_YDS":[70,65,60,55]}`,
		UpdatedAt:   now,
	}))
	require.NoError(t, fixture.store.RecordSync(t.Context(), analyzer.NFLverseSource(fixture.week.Season), now, nil))
	_, usageErr := fixture.store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			ESPNID:       "wr-shakir",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      1,
			Team:         "BUF",
			Position:     "WR",
			OffenseSnaps: 50,
			OffensePct:   0.80,
			TargetShare:  0.20,
			RecYds:       48,
			ExpRecYds:    64,
			UpdatedAt:    now,
		},
		{
			ESPNID:       "wr-shakir",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      2,
			Team:         "BUF",
			Position:     "WR",
			OffenseSnaps: 50,
			OffensePct:   0.80,
			TargetShare:  0.20,
			RecYds:       48,
			ExpRecYds:    64,
			UpdatedAt:    now,
		},
		{
			ESPNID:       "wr-shakir",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      3,
			Team:         "BUF",
			Position:     "WR",
			OffenseSnaps: 50,
			OffensePct:   0.80,
			TargetShare:  0.20,
			RecYds:       48,
			ExpRecYds:    64,
			UpdatedAt:    now,
		},
		{
			ESPNID:       "wr-out",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      1,
			Team:         "BUF",
			PlayerName:   "Other Receiver",
			Position:     "WR",
			OffenseSnaps: 52,
			OffensePct:   0.82,
			TargetShare:  0.22,
			UpdatedAt:    now,
		},
		{
			ESPNID:       "wr-out",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      2,
			Team:         "BUF",
			PlayerName:   "Other Receiver",
			Position:     "WR",
			OffenseSnaps: 52,
			OffensePct:   0.82,
			TargetShare:  0.22,
			UpdatedAt:    now,
		},
		{
			ESPNID:       "wr-out",
			Season:       fixture.week.Season,
			SeasonType:   fixture.week.SeasonType,
			WeekNum:      3,
			Team:         "BUF",
			PlayerName:   "Other Receiver",
			Position:     "WR",
			OffenseSnaps: 52,
			OffensePct:   0.82,
			TargetShare:  0.22,
			UpdatedAt:    now,
		},
	})
	require.NoError(t, usageErr)

	row := func(gameID, book, market, team, player, side string, line *float64, price int) db.Odds {
		return db.Odds{
			GameID:     gameID,
			Book:       book,
			MarketType: market,
			Team:       team,
			PlayerName: player,
			Side:       side,
			Line:       line,
			Price:      price,
			FetchedAt:  now,
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		row(game.ID, "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		row(game.ID, "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
		row(game.ID, "fanduel", "ML", "BUF", "", "TEAM", nil, 120),
		row(game.ID, "fanduel", "ML", "MIA", "", "TEAM", nil, -140),
		row(game.ID, "pinnacle", "ML", "BUF", "", "TEAM", nil, -160),
		row(game.ID, "pinnacle", "ML", "MIA", "", "TEAM", nil, 140),
		row(game.ID, "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), -110),
		row(game.ID, "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "UNDER", new(50.5), -110),
		row(game.ID, "fanduel", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), -110),
		row(game.ID, "fanduel", "REC_YDS", "BUF", "Khalil Shakir", "UNDER", new(50.5), -110),
		row(game.ID, "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		row(game.ID, "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		row(game.ID, "betmgm", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -135),
		row(game.ID, "pinnacle", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -140),
		row(game.ID, "betmgm", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), -135),
		row(game.ID, "pinnacle", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), -140),
		row(other.ID, "draftkings", "SPREAD", "CIN", "", "TEAM", new(3.0), -110),
		row(other.ID, "draftkings", "SPREAD", "CLE", "", "TEAM", new(-3.0), -110),
		row(other.ID, "betmgm", "SPREAD", "CIN", "", "TEAM", new(3.0), -110),
		row(other.ID, "betmgm", "SPREAD", "CLE", "", "TEAM", new(-3.0), -110),
		row(other.ID, "fanduel", "SPREAD", "CIN", "", "TEAM", new(3.0), -120),
		row(other.ID, "fanduel", "SPREAD", "CLE", "", "TEAM", new(-3.0), -130),
	})
	require.NoError(t, err)
	return game, other
}

// cardAnchorContaining returns the slate card's game anchor that holds marker.
func cardAnchorContaining(t *testing.T, body, marker string) string {
	t.Helper()

	needle := `class="ui-card-pad block"`
	searchFrom := 0
	for {
		rel := strings.Index(body[searchFrom:], needle)
		if rel == -1 {
			break
		}
		idx := searchFrom + rel
		start := strings.LastIndex(body[:idx], "<a")
		endRel := strings.Index(body[idx:], "</a>")
		require.GreaterOrEqual(t, start, 0, "card anchor around %s is not closed", marker)
		require.GreaterOrEqual(t, endRel, 0, "card anchor around %s is not closed", marker)
		end := idx + endRel + len("</a>")
		anchor := body[start:end]
		if strings.Contains(anchor, marker) {
			return anchor
		}
		searchFrom = end
	}
	require.FailNow(t, "no card anchor holds "+marker)
	return ""
}

// cardRegionContaining returns the markup of the card that holds marker,
// including the signal footer that sits beside the game anchor.
func cardRegionContaining(t *testing.T, body, marker string) string {
	t.Helper()

	anchor := cardAnchorContaining(t, body, marker)
	anchorStart := strings.Index(body, anchor)
	require.NotEqual(t, -1, anchorStart)
	start := strings.LastIndex(body[:anchorStart], `<div class="ui-card transition`)
	require.NotEqual(t, -1, start, "no card container around %s", marker)
	next := strings.Index(body[anchorStart+len(anchor):], `<div class="ui-card transition`)
	if next == -1 {
		return body[start:]
	}
	return body[start : anchorStart+len(anchor)+next]
}

// anchorContaining returns the full <a> element that holds marker.
func anchorContaining(t *testing.T, body, marker string) string {
	t.Helper()

	idx := strings.Index(body, marker)
	require.NotEqual(t, -1, idx, "missing %s", marker)
	start := strings.LastIndex(body[:idx], "<a")
	require.GreaterOrEqual(t, start, 0, "marker %s is not inside an anchor", marker)
	endRel := strings.Index(body[idx:], "</a")
	require.GreaterOrEqual(t, endRel, 0, "anchor for %s is not closed", marker)
	tail := body[idx+endRel:]
	closeRel := strings.Index(tail, ">")
	require.GreaterOrEqual(t, closeRel, 0, "closing tag for %s is malformed", marker)
	return body[start : idx+endRel+closeRel+1]
}

func pickBoard(t *testing.T, fixture *slipFixture, query string) *httptest.ResponseRecorder {
	t.Helper()

	target := fmt.Sprintf("/slips/%d/pick", fixture.slip.ID)
	if query != "" {
		target += "?" + query
	}
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return recorder
}

func pickDock(t *testing.T, fixture *slipFixture) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	return recorder
}

func TestPickDockShowsTheWholeTicketPriceOnCoOp(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())

	partner, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Grace", "grace@example.com", "google-grace", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, partner.ID))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "MIA ML",
		Team:       new("MIA"),
		Odds:       130,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     partner.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3",
		Team:       new("BUF"),
		Odds:       -110,
	})

	recorder := pickDock(t, fixture)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Equal(t, 3, strings.Count(body, `data-dock-tile="`), "the dock tiles the whole visible ticket")
	assert.Contains(t, body, `class="ui-dock-tile-top">BUF`, "tiles carry the short top label")
	assert.Contains(t, body, `class="ui-dock-tile-line">ML`, "tiles carry the short line label")
	assert.Contains(t, body, `class="ui-dock-stub"`, "the combined price and profit sit in the stub")
	assert.Contains(
		t,
		body,
		`aria-label="3 legs on the ticket, 12% implied chance, $10 profits $73.83, Theirs 52% · -110 → with yours 12% · +738. Open picks"`,
		"the dock's accessible name carries the leg count, chance, profit, and without-yours line",
	)
	assert.Contains(t, body, "+738", "the combined American price multiplies the whole ticket")
	assert.Contains(t, body, "12% implied", "the dock shows inline implied chance")
	assert.Contains(t, body, "$10 profits $73.83", "the dock shows the default $10 payout preview")
	assert.Contains(t, body, "Theirs 52% · -110 → with yours 12% · +738",
		"the bar compares the ticket without yours to the whole ticket")
	assert.Contains(t, body, `data-track="open-tray"`, "the dock keeps the way into the tray")

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	trayBody := html.UnescapeString(tray.Body.String())
	assert.Contains(t, trayBody, "Theirs 52% · -110 → with yours 12% · +738",
		"the sheet repeats the without-yours line")
	assert.Contains(t, visibleText(trayBody), "$10 profits $73.83",
		"the sheet hero repeats the whole-ticket profit")
}

func TestPickCoOpDockMarksTeammateTilesAndSheetScopesLadder(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	first := addGame(t, fixture, gameKickoff())
	second := addSecondGame(t, fixture)
	third := addSecondGameAt(
		t, fixture, "401772098", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos",
		gameKickoff().Add(48*time.Hour),
	)

	partner, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Grace", "grace@example.com", "google-grace", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, partner.ID))

	ownFirst := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(first.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	ownSecond := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(second.ID),
		MarketType: "ML",
		Selection:  "CIN ML",
		Team:       new("CIN"),
		Odds:       -110,
	})
	theirs := addStoredLeg(t, fixture, db.Leg{
		UserID:     partner.ID,
		GameID:     new(third.ID),
		MarketType: "ML",
		Selection:  "KC ML",
		Team:       new("KC"),
		Odds:       -110,
	})

	recorder := pickDock(t, fixture)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	dock := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, dock, fmt.Sprintf(`class="ui-dock-tile" data-dock-tile="%d"`, ownFirst.ID))
	assert.Contains(t, dock, fmt.Sprintf(`class="ui-dock-tile" data-dock-tile="%d"`, ownSecond.ID))
	assert.Contains(t, dock,
		fmt.Sprintf(`class="ui-dock-tile ui-dock-tile--theirs" data-dock-tile="%d"`, theirs.ID),
		"a teammate's tile carries a distinct border")
	assert.Equal(t, 1, strings.Count(dock, `data-dock-tile-owner`),
		"only the teammate's tile names its owner")
	assert.Contains(t, dock, `data-dock-tile-owner>Grace</span>`)
	assert.Contains(t, dock, "Theirs 52% · -110 → with yours 14% · +596",
		"the bar compares the whole ticket with the viewer's own legs")
	assert.Contains(t, dock, `class="ui-dock-slim-count">3 legs (2 yours)</span>`,
		"the slim dock reports total ticket legs alongside the viewer's count")

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	trayBody := html.UnescapeString(tray.Body.String())

	assert.NotContains(t, trayBody, `data-tray-ladder-scope`,
		"the ladder matches the full Co-Op ticket so it needs no viewer-only scope note")
	assert.NotContains(t, trayBody, "your own legs",
		"the Co-Op tray does not claim the ladder is scoped to only the viewer's legs")
	assert.Regexp(t, `data-tray-ladder-summary>[^<]*52%[^<]*→[^<]*27%[^<]*→[^<]*14%`, trayBody,
		"the ladder sums the whole Co-Op ticket to match the hero chance")
	assert.Contains(t, trayBody, `data-tray-progress>2 of 3 yours · 3 total</p>`,
		"the Co-Op tray progress shows both the viewer's count and total ticket legs")
	assert.Equal(t, 2, strings.Count(trayBody, "data-leg-row"),
		"the sheet lists only the viewer's own legs as rows")
	assert.Contains(t, trayBody, `data-tray-crew-picks`,
		"the Co-Op tray includes a collapsible crew picks section")
	assert.Contains(t, trayBody, "Crew picks (1)")
	assert.Contains(t, trayBody, `data-crew-leg-row`)
	assert.Contains(t, trayBody, "Grace")
	assert.Contains(t, trayBody, "KC")
}

func TestPickCoOpWithoutOwnLegsHidesEffectLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())

	partner, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Grace", "grace@example.com", "google-grace", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, partner.ID))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     partner.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})

	recorder := pickDock(t, fixture)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	dock := html.UnescapeString(recorder.Body.String())
	assert.Contains(t, dock, `class="ui-dock-tile ui-dock-tile--theirs"`,
		"the teammate's leg still tiles the bar")
	assert.NotContains(t, dock, `data-dock-effect`,
		"the without-yours line stays hidden when the viewer has no legs")

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	trayBody := html.UnescapeString(tray.Body.String())
	assert.NotContains(t, trayBody, `data-tray-effect`,
		"the sheet hides the without-yours line when the viewer has no legs")
	assert.Contains(t, trayBody, `data-tray-progress>0 of 3 yours · 1 total</p>`,
		"the Co-Op tray progress reports zero yours alongside the teammate's leg")
}

func TestPickBoardShowsChipsSortsAndDock(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	recorder := pickBoard(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, fmt.Sprintf(`data-live-url="/slips/%d/events?mode=pick"`, fixture.slip.ID))
	assert.Equal(t, 1, strings.Count(body, "data-live-url"), "the board holds one stream open")
	assert.NotContains(t, body, "data-live-status", "steady-state auto-updating pill stays hidden on the pick board")
	assert.Contains(t, body, "data-live-resume", "a paused stream offers a way back")
	assert.Contains(t, body, "Paused · Resume")
	assert.NotContains(t, body, `aria-current="page"`, "the pick board has no tab bar")

	assert.NotContains(t, body, `id="pick-q"`, "the inline slate search is retired")
	assert.NotContains(t, body, `id="pick-detail-q"`, "the mobile in-game filter is retired")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/results"`, fixture.slip.ID))
	assert.Contains(t, body, "All")
	assert.Contains(t, body, "Lines")
	assert.Contains(t, body, "Passing")
	assert.NotContains(t, body, ">Any time<")
	assert.Contains(t, body, "Group by")
	assert.Contains(t, body, "Market")
	assert.Contains(t, body, "Popular", "the open game's sort chips start at popular")
	assert.Less(
		t,
		strings.Index(body, "sort=popular\""),
		strings.Index(body, "sort=grade\""),
		"Popular is first and Grade is second",
	)
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, fmt.Sprintf(
		`hx-get="/slips/%d/pick/detail?cat=passing&game=%s&sort=popular"`, fixture.slip.ID, game.ID))
	assert.Contains(t, body, `name="from" value="board"`)
	assert.Contains(t, body, `hx-target="closest .pick-line-group"`)
	assert.Contains(t, body, fmt.Sprintf(`data-live-key="pick:%s:`, game.ID), "odds and lines carry stable keys")
	assert.Contains(t, body, `:price"`, "the odds cell has a stable key")
	assert.Contains(t, body, `:line"`, "the line cell has a stable key")
	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `id="pick-detail"`)
	assert.Contains(t, body, `data-group="category"`, "an open game defaults to Category grouping")
	assert.Contains(t, body, `data-category=""`, "an open game starts on All categories")
	assert.Contains(t, body, `data-sort="popular"`)
	assert.Contains(t, body, `hx-trigger="board-updated from:body"`, "a fresh prop sync refreshes the board")
	assert.Contains(t, body, `hx-sync="this:drop"`, "board-updated refreshes drop duplicate in-flight requests")
	assert.Contains(t, body, `hx-disinherit="hx-include hx-sync"`, "pick-slate does not pass hx-sync to child controls")
	assert.Contains(t, body, `hx-disinherit="hx-sync"`, "pick-detail does not pass hx-sync to child controls")
	assert.NotContains(t, body, `data-search-combobox`, "the pick-board combobox controller is retired")

	assert.Contains(t, body, `id="pick-dock"`, "the dock replaces the aside tray")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/dock"`, fixture.slip.ID))
	assert.Contains(t, body, `hx-trigger="tray-updated from:body, slip-updated from:body"`,
		"a new leg or a fresh slip refreshes the dock")
	assert.Contains(t, body, `class="ui-dock-empty"`)
	assert.Contains(t, body, "No picks yet")
	assert.NotContains(t, body, `class="ui-dock-tiles"`, "an empty slip shows no tile grid")
	assert.NotContains(t, body, `class="ui-dock-stub"`, "an empty slip shows no ticket stub")
	assert.NotContains(t, body, "0 of 2", "the bar no longer prints the old count text")
	assert.Contains(t, body, `hx-target="#pick-tray-body"`, "the dock opens the tray sheet")
	assert.Contains(t, body, `id="pick-tray-sheet"`)
	assert.Contains(t, body, fmt.Sprintf(`tabindex="-1" data-modal-focus>%s</h2>`, fixture.slip.Name),
		"the slip sheet focuses its heading instead of a text field that opens the phone keyboard")
	assert.Contains(t, body, `data-close-dock`)
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/tray"`, fixture.slip.ID))
	assert.NotContains(t, body, "<aside", "the tray no longer sits beside the body")
	assert.NotContains(t, body, ">Done<", "the one action lives in the tray sheet, not on the page")
	assert.NotContains(t, body, "1.00x", "an empty slip shows no combined price")
}

func TestPickSignalChipsLinkToSignalsScreen(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, other := seedSignalBoard(t, fixture)

	// A retired sig param is ignored: the board shows every game and carries
	// no signal in #pick-state.
	rec := pickBoard(t, fixture, "sig=ev")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	naturalBody := html.UnescapeString(body)

	assert.Contains(t, body, "game="+game.ID)
	assert.Contains(t, body, "game="+other.ID, "sig no longer filters games off the slate")
	assert.NotContains(t, body, `name="sig"`, "the board drops the retired signal param")

	evChip := anchorContaining(t, naturalBody, `data-signal-chip="ev"`)
	assert.Equal(t, "+EV 1", visibleText(evChip))
	assert.Contains(t, evChip, fmt.Sprintf(`href="/slips/%d/pick/signals?sig=ev"`, fixture.slip.ID))
	assert.NotContains(t, evChip, "hx-get", "signal chips are plain links to the Signals screen")
	assert.NotContains(t, evChip, `aria-current="true"`)

	assert.NotContains(t, naturalBody, `data-signal-chip="good_price"`, "Good Price is retired from signals")

	statsChip := anchorContaining(t, naturalBody, `data-signal-chip="promising"`)
	assert.Contains(t, visibleText(statsChip), "Promising Picks 1")
	assert.Contains(t, statsChip, "sig=promising")

	// Chip links carry the board's kept state without its open game.
	stateBoard := html.UnescapeString(pickBoard(
		t,
		fixture,
		fmt.Sprintf("win=%s&risk=longshot&game=%s", signalsTestWindow(game.Kickoff), game.ID),
	).Body.String())
	stateChip := anchorContaining(t, stateBoard, `data-signal-chip="promising"`)
	assert.Contains(t, stateChip, "sig=promising")
	assert.Contains(t, stateChip, "win="+signalsTestWindow(game.Kickoff))
	assert.Contains(t, stateChip, "risk=longshot")
	assert.NotContains(t, stateChip, "game=", "the Signals link drops the open game")
	assert.NotContains(t, stateChip, "gm=")

	// An open game ignores sig and renders every line with no clearable chip.
	evDetail := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&sig=ev").Body.String())
	assert.NotContains(t, evDetail, `data-signal=`)
	assert.NotContains(t, evDetail, `data-active-signal`)
	assert.NotContains(t, evDetail, `name="sig"`)
	assert.Contains(t, evDetail, "BUF ML", "the +EV favorite stays visible")
	assert.Contains(t, evDetail, "MIA ML", "the non-EV side stays visible")
	assert.Contains(t, evDetail, "Khalil Shakir", "props without +EV stay visible")

	// Slate and detail partials ignore sig and keep no signal in state.
	slateRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(slateRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/slate?sig=promising", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, slateRec.Code, slateRec.Body.String())
	slateBody := slateRec.Body.String()
	assert.NotContains(t, slateBody, `name="sig"`)
	assert.Contains(t, slateBody, "game="+game.ID)
	assert.Contains(t, slateBody, "game="+other.ID)

	resultsRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(resultsRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?q=shakir&sig=promising", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, resultsRec.Code, resultsRec.Body.String())
	assert.NotContains(t, resultsRec.Header().Get("Hx-Push-Url"), "sig=")
	assert.Contains(t, resultsRec.Body.String(), "game="+other.ID, "sig no longer filters results")

	tabRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tabRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=lines&sig=promising", fixture.slip.ID, game.ID), nil,
	))
	require.Equal(t, http.StatusOK, tabRec.Code, tabRec.Body.String())
	assert.NotContains(t, tabRec.Body.String(), `name="sig"`)
	assert.NotContains(t, tabRec.Body.String(), `data-active-signal`)
	assert.Contains(t, tabRec.Body.String(), "BUF ML")
	assert.Contains(t, tabRec.Body.String(), "MIA ML")

	// Legacy ?q= and sig are ignored so old bookmarks never trap a person in a
	// filtered board.
	legacySearch := html.UnescapeString(pickBoard(t, fixture, "q=zzz&sig=ev").Body.String())
	assert.Contains(t, legacySearch, "game="+game.ID)
	assert.Contains(t, legacySearch, "game="+other.ID)
	assert.NotContains(t, legacySearch, "Nothing matches that search")
}

func TestPickSignalChipCountsMatchSignalsTabs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)

	assertCountsMatch := func(query string) {
		t.Helper()
		pick := html.UnescapeString(pickBoard(t, fixture, query).Body.String())
		win := url.Values{}
		if query != "" {
			parsed, err := url.ParseQuery(query)
			require.NoError(t, err)
			if parsed.Get("win") != "" {
				win.Set("win", parsed.Get("win"))
			}
		}
		for _, signal := range []string{"ev", "promising"} {
			chipMarker := `data-signal-chip="` + signal + `"`
			if !strings.Contains(pick, chipMarker) {
				// Zero-count signals are hidden on both the pick board and Signals tabs.
				params := url.Values{"sig": {signal}, "n": {"1000"}}
				maps.Copy(params, win)
				signalsBody := html.UnescapeString(signalsGet(
					t, fixture.handler, fixture.slip.ID, "", params.Encode(),
				).Body.String())
				assert.NotContains(t, signalsBody, `data-signal-tab="`+signal+`"`)
				assert.Equal(t, 0, strings.Count(signalsBody, "data-signal-row"))
				continue
			}
			chipText := visibleText(anchorContaining(t, pick, chipMarker))
			chipCount := chipText[strings.LastIndex(chipText, " ")+1:]
			params := url.Values{"sig": {signal}, "n": {"1000"}}
			maps.Copy(params, win)
			signalsBody := html.UnescapeString(signalsGet(
				t, fixture.handler, fixture.slip.ID, "", params.Encode(),
			).Body.String())
			tabText := visibleText(anchorContaining(t, signalsBody, `data-signal-tab="`+signal+`"`))
			tabCount := tabText[strings.LastIndex(tabText, " ")+1:]
			assert.Equal(t, chipCount, tabCount, "board chip count equals Signals tab for %s %q", signal, query)
			rows := strings.Count(signalsBody, "data-signal-row")
			assert.Equal(t, tabCount, strconv.Itoa(rows),
				"large n reaches every leg the chip counts for %s %q", signal, query)
		}
	}

	assertCountsMatch("")
	assertCountsMatch("win=" + signalsTestWindow(game.Kickoff))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       120,
	})
	assertCountsMatch("")
}

func TestPickSignalParamsMakeNoExtraSyncCalls(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	now := gameKickoff().Add(-2 * time.Hour)
	game, _ := seedSignalBoard(t, fixture)
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	get := func(path string) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}

	// Slate and results reads with a retired sig param stay strictly read-only.
	get(fmt.Sprintf("/slips/%d/pick/slate?sig=ev", fixture.slip.ID))
	get(fmt.Sprintf("/slips/%d/pick/results?sig=good_price", fixture.slip.ID))
	assert.Equal(t, 0, refresher.totalCalls())

	// A full board visit keeps its normal pick-lines freshness kick; partial
	// reads afterwards add no paid sync calls.
	get(fmt.Sprintf("/slips/%d/pick?sig=promising", fixture.slip.ID))
	require.Len(t, refresher.linesCalls, 1)
	get(fmt.Sprintf("/slips/%d/pick/results?sig=ev", fixture.slip.ID))
	get(fmt.Sprintf("/slips/%d/pick/slate?sig=promising", fixture.slip.ID))
	assert.Len(t, refresher.linesCalls, 1)
	assert.Empty(t, refresher.gameCalls)

	// Opening a game keeps only the existing per-game kick.
	get(fmt.Sprintf("/slips/%d/pick/detail?game=%s&sig=ev", fixture.slip.ID, game.ID))
	assert.Len(t, refresher.linesCalls, 1)
	assert.Equal(t, []pickSyncCall{{weekID: fixture.slip.WeekID, gameID: game.ID}}, refresher.gameCalls)
}

func TestPickSignalChipsHiddenOnLockedSlip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	rec := pickBoard(t, fixture, "sig=ev&game="+game.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.NotContains(t, body, "data-signal-chip", "a locked board has no scored signal rows")
	assert.NotContains(t, body, "data-signal-filters")
	assert.NotContains(t, body, "data-active-signal", "a stale sig query does not filter a locked game")
	assert.NotContains(t, body, "No games match +EV")
	assert.Contains(t, body, "BUF ML", "a locked game still shows every line")
}

func TestPickBoardWiresHTMXIndicators(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	recorder := pickBoard(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	// Every /pick/results control (excluding #pick-slate's own board-updated trigger)
	// carries hx-indicator="#pick-body".
	resultsPrefix := fmt.Sprintf(`hx-get="/slips/%d/pick/results`, fixture.slip.ID)
	resultsParts := strings.Split(body, resultsPrefix)
	require.Greater(t, len(resultsParts), 1, "expected /pick/results controls on the pick board")
	for _, after := range resultsParts[1:] {
		snippet := after[:min(len(after), 180)]
		if strings.Contains(snippet, `hx-trigger="board-updated from:body"`) {
			continue
		}
		assert.Contains(
			t,
			snippet,
			`hx-indicator="#pick-body"`,
			"every /pick/results control should wire hx-indicator=#pick-body",
		)
	}

	// Every /pick/detail control (excluding #pick-detail's own board-updated trigger)
	// carries hx-indicator="#pick-detail".
	detailPrefix := fmt.Sprintf(`hx-get="/slips/%d/pick/detail`, fixture.slip.ID)
	detailParts := strings.Split(body, detailPrefix)
	require.Greater(t, len(detailParts), 1, "expected /pick/detail controls on the pick board")
	for _, after := range detailParts[1:] {
		snippet := after[:min(len(after), 180)]
		if strings.Contains(snippet, `hx-trigger="board-updated from:body"`) {
			continue
		}
		assert.Contains(
			t,
			snippet,
			`hx-indicator="#pick-detail"`,
			"every /pick/detail control should wire hx-indicator=#pick-detail",
		)
	}

	// Every hx-target="#pick-detail" control on the board also carries hx-indicator="#pick-detail".
	assert.Equal(
		t,
		strings.Count(body, `hx-target="#pick-detail"`),
		strings.Count(body, `hx-indicator="#pick-detail"`),
		"every #pick-detail target should wire hx-indicator=#pick-detail",
	)

	// The retired inline search box and its autocomplete target stay off the board.
	assert.NotContains(t, body, `id="pick-q"`)
	assert.NotContains(t, body, `id="pick-suggestions"`)
	assert.NotContains(t, body, `/pick/suggest`)
}

func TestPickBoardOmitsLiveStreamWhenGraded(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())

	open := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, open.Code, open.Body.String())
	assert.Contains(
		t,
		open.Body.String(),
		fmt.Sprintf(`data-live-url="/slips/%d/events?mode=pick"`, fixture.slip.ID),
		"the open board asks for the pre-game odds tick",
	)

	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	locked := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, locked.Code, locked.Body.String())
	assert.Contains(t, locked.Body.String(), fmt.Sprintf(`data-live-url="/slips/%d/events"`, fixture.slip.ID))
	assert.NotContains(t, locked.Body.String(), "mode=pick", "a locked board spends no odds credits")

	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))
	graded := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, graded.Code, graded.Body.String())
	assert.NotContains(t, graded.Body.String(), "data-live-url")
	assert.NotContains(t, graded.Body.String(), "data-live-status", "a graded board has no stream to report")
}

func TestPickBoardLinksGameCardsWithHTMXAndHrefFallback(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	body := html.UnescapeString(pickBoard(t, fixture, "").Body.String())
	fullURL := fmt.Sprintf("/slips/%d/pick?game=%s", fixture.slip.ID, game.ID)
	resultsURL := fmt.Sprintf("/slips/%d/pick/results?game=%s", fixture.slip.ID, game.ID)

	assert.Contains(t, body, `href="`+fullURL+`"`, "the card works without JavaScript")
	assert.Contains(t, body, `hx-get="`+resultsURL+`"`)
	assert.Contains(t, body, `hx-target="#pick-body"`)
	assert.Contains(t, body, `hx-push-url="`+fullURL+`"`)
	assert.Contains(t, body, "1 prop")
	assert.Contains(t, body, "data-keep-scroll")
	card := cardAnchorContaining(t, body, "MIA @ BUF")
	assert.Contains(t, visibleText(card), "BUF DK -3 FD -3.5")
	assert.Contains(t, body, "O/U 48.5")
	assert.NotContains(t, card, "Moneyline")
	assert.Contains(t, body, " ET</time>", "the server renders an ET fallback before app.js localizes it")
}

func TestPickBoardFallsBackToTheSlateForAnUnknownGame(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	body := html.UnescapeString(pickBoard(t, fixture, "game=missing").Body.String())
	assert.Contains(t, body, "MIA @ BUF", "the slate still lists the week")
	assert.NotContains(t, body, `id="pick-detail"`, "an unknown game opens no detail")
}

func TestPickBackLinkKeepsTheWindowAndDropsLegacySearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	now := time.Now().In(loc)
	kickoff := time.Date(now.Year(), now.Month(), now.Day(), 13, 0, 0, 0, loc)
	for kickoff.Weekday() != time.Sunday || !kickoff.After(now) {
		kickoff = kickoff.Add(24 * time.Hour)
	}
	game := addSecondGameAt(t, fixture, "401772099", "CIN", "CLE", "Cincinnati Bengals", "Cleveland Browns", kickoff)
	addGameOdds(t, fixture.store, game.ID)

	target := fmt.Sprintf(
		"/slips/%d/pick?game=%s&cat=passing&q=Buffalo&win=sun_early",
		fixture.slip.ID,
		game.ID,
	)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d/pick?win=sun_early"`, fixture.slip.ID))
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/results?win=sun_early"`, fixture.slip.ID))
	assert.NotContains(t, body, "q=Buffalo", "legacy ?q= is dropped from board links")
}

func TestPickBoardSaysWhenTheWeekHasNoGames(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "No games are stored for this week yet.",
		"an empty slate is its own screen")
	assert.NotContains(t, body, "Nothing matches that search")
	assert.NotContains(t, body, "Load them")
}

func TestPickBoardSaysWhenTheWeekHasNoLines(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())

	recorder := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "No lines for this week yet.",
		"a week with games but no odds says what is missing")
	assert.NotContains(t, body, "Nothing matches that search")
	assert.NotContains(t, body, "aren’t loaded yet",
		"one week-level message replaces a Load them prompt per game")
	assert.NotContains(t, body, "Load them")
}

func TestPickBoardSaysWhenWindowFilterLeavesNoGames(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, loc) // Wednesday noon ET
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	game := addSecondGameAt(
		t, fixture, "401873042", "MIA", "DET", "Miami Dolphins", "Detroit Lions",
		time.Date(2026, 11, 8, 13, 0, 0, 0, loc),
	)
	addGameOdds(t, fixture.store, game.ID)

	body := html.UnescapeString(pickBoard(t, fixture, "win=monday").Body.String())
	assert.Contains(t, body, "No games in the Monday window right now. Tap Any time to clear the window filter.")
	assert.NotContains(t, body, "Nothing matches that search")
	assert.NotContains(
		t,
		body,
		fmt.Sprintf(`hx-get="/slips/%d/pick/results?game=%s"`, fixture.slip.ID, game.ID),
		"no game cards remain",
	)
}

func TestPickBoardSaysWhenEveryGameStarted(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, time.Now().UTC().Add(-3*time.Hour))

	recorder := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "Every game this week has kicked off. Picks are closed.")
	assert.NotContains(t, body, "Nothing matches that search")
	assert.NotContains(t, body, "already kicked off and is hidden",
		"the all-started screen does not also list each hidden game")
}

func TestPickResultsFilterAndSortIgnoreLegacySearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Ja'Marr Chase", 72.5, -115)

	target := fmt.Sprintf(
		"/slips/%d/pick/results?game=%s&q=Chase&cat=passing&sort=hit",
		fixture.slip.ID,
		game.ID,
	)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "Josh Allen", "legacy ?q= no longer filters rows")
	assert.Contains(t, body, "Over 245.5")
	assert.NotContains(t, body, "Ja'Marr Chase", "category filtering still applies")
	assert.NotContains(t, body, `value="Chase"`)
	assert.Contains(t, body, `value="passing"`)
	assert.Contains(t, body, `value="hit"`)
}

func TestPickBoardKeepsEachGamesProps(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	first := addGame(t, fixture, gameKickoff())
	second := addSecondGame(t, fixture)
	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: first.ID, Book: "draftkings", MarketType: "PASS_YDS",
			Team: "BUF", PlayerName: "Josh Allen", Side: "OVER",
			Line: new(245.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: first.ID, Book: "fanduel", MarketType: "PASS_YDS",
			Team: "BUF", PlayerName: "Josh Allen", Side: "OVER",
			Line: new(245.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: second.ID, Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(255.5), Price: -110, FetchedAt: fetched.Add(time.Hour),
		},
		{
			GameID: second.ID, Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(255.5), Price: -110, FetchedAt: fetched.Add(time.Hour),
		},
	})
	require.NoError(t, err)

	firstBody := html.UnescapeString(pickBoard(t, fixture, "game="+first.ID+"&cat=passing").Body.String())
	assert.Contains(t, firstBody, "Josh Allen",
		"a newer prop sync for one game leaves another game's props on the board")
	assert.Contains(t, firstBody, "Over 245.5")
	assert.NotContains(t, firstBody, "Joe Burrow")

	secondBody := html.UnescapeString(pickBoard(t, fixture, "game="+second.ID+"&cat=passing").Body.String())
	assert.Contains(t, secondBody, "Joe Burrow")
	assert.Contains(t, secondBody, "Over 255.5")
	assert.NotContains(t, secondBody, "Josh Allen")
	assert.NotContains(t, firstBody, "aren’t loaded yet")
	assert.NotContains(t, secondBody, "aren’t loaded yet")
}

func TestPickResultsNamesAPropGameThatIsNotLoaded(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	other := addSecondGame(t, fixture)
	addSpreadOdds(t, fixture.store, other.ID, "CIN")
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{{
		AthleteID: "99",
		Team:      "CIN",
		FullName:  "Ja'Marr Chase",
		UpdatedAt: time.Now().UTC(),
	}}))

	target := fmt.Sprintf("/slips/%d/pick/results?q=Chase", fixture.slip.ID)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "CIN @ CLE")
	assert.Contains(t, body, "Props not loaded",
		"the prompt sits on the game that matches the roster")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/games/%s/props?slip=%d"`, other.ID, fixture.slip.ID))
	assert.Contains(t, body, "+ Load props")
}

func TestPickBoardNeverSyncsPropsOnItsOwn(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	other := addSecondGame(t, fixture)
	addSpreadOdds(t, fixture.store, other.ID, "CIN")
	refresher := &stubRefresher{}
	handler := gamesHandlerWithRefresher(t, fixture, fixture.user, refresher)

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/pick", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/results?q=Allen", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/results?cat=passing", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/results?win=sun_early", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/results?sort=odds", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID),
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=passing", fixture.slip.ID, game.ID),
		fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, recorder.Code, path)
	}
	assert.Empty(t, refresher.propsSynced,
		"opening, searching, filtering, sorting, and the tray spend no prop credits")
	assert.Empty(t, refresher.propsKicked,
		"opening, searching, filtering, sorting, and the tray kick no prop syncs")

	loadURL := fmt.Sprintf("/games/%s/props?slip=%d", game.ID, fixture.slip.ID)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, loadURL, nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, refresher.propsSynced, "Load them must not block on SyncGameProps")
	assert.Equal(t, []string{game.ID}, refresher.propsKicked,
		"Load them kicks off that one game's props asynchronously")
	assert.Empty(t, recorder.Header().Get("Hx-Trigger"),
		"board-updated fires over SSE after background sync, not synchronously")
	assert.Contains(t, recorder.Body.String(), "Loading props&hellip;")
}

func TestPickLoadPropsPromptSitsOnTheCardAndTheDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID) // lines only, no props yet
	loadHref := fmt.Sprintf(`hx-get="/games/%s/props?slip=%d"`, game.ID, fixture.slip.ID)

	slate := html.UnescapeString(pickBoard(t, fixture, "").Body.String())
	assert.Contains(t, slate, "Props not loaded",
		"the prompt lives on the game card")
	assert.Contains(t, slate, loadHref)
	assert.Contains(t, slate, "+ Load props")
	assert.Contains(t, slate, `hx-swap="outerHTML"`)
	assert.Contains(t, slate, `hx-disabled-elt="this"`)

	detail := html.UnescapeString(pickBoard(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, detail, "Props for this game aren’t loaded yet.",
		"the open detail offers the same prompt")
	assert.Equal(t, 1, strings.Count(detail, "+ Load props"),
		"the slate card carries a compact prop prompt")
	assert.Equal(t, 1, strings.Count(detail, "Load them"),
		"the open detail carries one Load them button")
	assert.Equal(t, 2, strings.Count(detail, loadHref))
	slateParts := strings.Split(slate, loadHref)
	require.Len(t, slateParts, 2)
	slateSnippet := slateParts[1][:min(len(slateParts[1]), 80)]
	assert.Contains(t, slateSnippet, `hx-swap="outerHTML"`)
	assert.Contains(t, slateSnippet, `hx-disabled-elt="this"`)
	parts := strings.Split(detail, loadHref)
	require.Len(t, parts, 3)
	for _, after := range parts[1:] {
		snippet := after[:min(len(after), 80)]
		assert.Contains(t, snippet, `hx-swap="outerHTML"`)
		assert.Contains(t, snippet, `hx-disabled-elt="this"`)
	}
}

func TestPickGameWithNoLinesShowsTheWeekStateInsteadOfAPropPrompt(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())

	body := html.UnescapeString(pickBoard(t, fixture, "").Body.String())
	assert.Contains(t, body, "No lines for this week yet.")
	assert.NotContains(t, body, "Load them", "a game with no lines cannot load props")
}

func TestPickRowTogglesAddAndRemove(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	form := url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-150"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())
	assert.Contains(t, body, "BUF ML")
	assert.Contains(t, body, `aria-pressed="true"`)
	assert.Contains(t, body, "✓")
	assert.Contains(t, body, "hx-delete=\"/legs/")
	assert.Equal(t, "tray-updated", recorder.Header().Get("Hx-Trigger"))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	trayBody := html.UnescapeString(tray.Body.String())
	assert.Contains(t, trayBody, "1 of 2")
	assert.Contains(t, trayBody, "data-leg-row")
	assert.Contains(t, visibleText(trayBody), "BUF ML")
	assert.Contains(t, trayBody, "Remove")

	remove := httptest.NewRecorder()
	fixture.handler.ServeHTTP(remove, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=board", legs[0].ID),
		nil,
	))
	require.Equal(t, http.StatusOK, remove.Code, remove.Body.String())
	removedBody := html.UnescapeString(remove.Body.String())
	assert.Contains(t, removedBody, "BUF ML")
	assert.Contains(t, removedBody, `hx-post="/slips/`)
	assert.NotContains(t, removedBody, "hx-delete=")
	assert.Equal(t, "tray-updated", remove.Header().Get("Hx-Trigger"))
}

func TestPickPairRowAddsOneSideAndUpdatesTheOther(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	form := url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"SPREAD"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"line":        {"-3"},
		"odds":        {"-110"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	assert.Contains(t, body, `class="pick-line-group"`, "the whole pair row comes back")
	assert.Contains(t, body, "ui-ticket-ou-grid", "both sides of the line sit in one divided row")
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, "MIA +3", "the opposite side comes back too")
	assert.Contains(t, body, fmt.Sprintf(`hx-delete="/legs/%d?from=board"`, legs[0].ID))
	assert.Contains(t, body, fmt.Sprintf(`hx-put="/legs/%d"`, legs[0].ID),
		"the opposite side updates the picked leg instead of adding another")
	assert.Contains(t, body, `title="Switch to MIA`)
	assert.Contains(t, body, `hx-target="closest .pick-line-group"`)
	assert.Equal(t, "tray-updated", recorder.Header().Get("Hx-Trigger"))
}

func TestPickPairRowSwitchesSidesThroughPUT(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})

	form := url.Values{
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"SPREAD"},
		"team":        {"MIA"},
		"side":        {"TEAM"},
		"line":        {"3"},
		"odds":        {"-110"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", leg.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, `class="pick-line-group"`)
	assert.Contains(t, body, "MIA +3")
	assert.Contains(t, body, `aria-pressed="true"`, "the switched-to side is picked now")
	assert.Contains(t, body, "BUF -3", "the old side stays on the row")
	assert.Contains(t, body, fmt.Sprintf(`hx-put="/legs/%d"`, leg.ID))
	assert.Equal(t, "tray-updated", recorder.Header().Get("Hx-Trigger"))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1, "switching sides updates the leg instead of adding one")
	assert.Equal(t, "MIA +3", legs[0].Selection)
}

func TestPickPairRowRefreshesTheBoardWhenTheLegMovesLines(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})

	form := url.Values{
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"SPREAD"},
		"team":        {"MIA"},
		"side":        {"TEAM"},
		"line":        {"3"},
		"odds":        {"-110"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", leg.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	assert.Equal(t, "tray-updated, board-updated", recorder.Header().Get("Hx-Trigger"),
		"a leg that leaves its line needs the old row refreshed too")
	body := html.UnescapeString(recorder.Body.String())
	assert.Contains(t, body, "MIA +3")
	assert.Contains(t, body, `aria-pressed="true"`)
}

func TestPickPairRowClearsThePickOnDelete(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})

	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=board", leg.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, `class="pick-line-group"`)
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, "MIA +3", "the pair row survives the delete")
	assert.Equal(t, 2, strings.Count(body, `hx-post="/slips/`), "both sides are open again")
	assert.NotContains(t, body, "hx-delete=")
	assert.NotContains(t, body, "hx-put=")
	assert.Equal(t, "tray-updated", recorder.Header().Get("Hx-Trigger"))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, legs)
}

func TestPickBoardSwapsAtTheLimit(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	first := url.Values{
		"quick":       {"1"},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-150"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(first.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	fixture.handler.ServeHTTP(httptest.NewRecorder(), request)

	board := html.UnescapeString(pickBoard(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, board, `title="Swap into slip"`)
	assert.Contains(t, board, "/pick/swap?")

	swapSheet := url.Values{
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"MIA"},
		"side":        {"TEAM"},
		"odds":        {"130"},
		"text":        {"MIA ML"},
	}
	sheet := httptest.NewRecorder()
	fixture.handler.ServeHTTP(sheet, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/swap?%s", fixture.slip.ID, swapSheet.Encode()),
		nil,
	))
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	assert.Contains(t, sheetBody, "Swap which pick?")
	assert.Contains(t, sheetBody, "Swap out BUF ML")
	assert.Contains(t, sheetBody, `hx-put="/legs/`)
	assert.Contains(t, sheetBody, `hx-target="#pick-line-`,
		"the swap switches that line's row instead of the whole board")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	swap := url.Values{
		"from":        {"board"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"MIA"},
		"side":        {"TEAM"},
		"odds":        {"130"},
	}
	request = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[0].ID),
		strings.NewReader(swap.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Equal(t, "tray-updated", recorder.Header().Get("Hx-Trigger"))
	results := html.UnescapeString(recorder.Body.String())
	assert.Contains(t, results, "MIA ML", "the swapped-in pick's row comes back")
	assert.Contains(t, results, `aria-pressed="true"`, "the swapped-in row is now a picked row")
	assert.Contains(t, results, `id="pick-line-`, "the swap answers with the refreshed pair row")

	stored, err := fixture.store.LegByID(t.Context(), legs[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "MIA ML", stored.Selection)

	activity, err := fixture.store.ActivityForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	messages := make([]string, 0, len(activity))
	for _, entry := range activity {
		messages = append(messages, entry.Message)
	}
	assert.Contains(t, messages, "Ada changed BUF ML to MIA ML",
		"a swap writes one changed entry")

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	trayBody := html.UnescapeString(tray.Body.String())
	assert.Contains(t, trayBody, "1 of 1", "the tray keeps the progress after a swap")
	assert.Contains(t, visibleText(trayBody), "MIA ML", "the tray shows the swapped-in pick")
	assert.Contains(t, trayBody, "Review & finalize", "the tray offers the next step at the limit")
}

func TestPickSwapRefusesALegWhoseGameKickedOff(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	upcoming := addGame(t, fixture, gameKickoff())
	past := addSecondGameAt(t, fixture, "401772098", "CIN", "CLE",
		"Cincinnati Bengals", "Cleveland Browns", gameKickoff().Add(-72*time.Hour))
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(past.ID),
		MarketType: "ML",
		Selection:  "CLE ML",
		Team:       new("CLE"),
		Side:       new("TEAM"),
		Odds:       120,
	})

	// The sheet leaves a kicked-off pick out of the choices.
	sheet := httptest.NewRecorder()
	fixture.handler.ServeHTTP(sheet, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf(
			"/slips/%d/pick/swap?game_id=%s&market_type=ML&team=BUF&side=TEAM&odds=-150&text=BUF+ML",
			fixture.slip.ID,
			upcoming.ID,
		),
		nil,
	))
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	assert.NotContains(t, sheetBody, "Swap out CLE ML", "a kicked-off pick cannot be swapped out")
	assert.Contains(t, sheetBody, "Every one of your picks has kicked off.")

	form := url.Values{
		"from":        {"board"},
		"game_id":     {upcoming.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-150"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", leg.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "that game already kicked off")

	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, "CLE ML", stored.Selection, "a refused swap leaves the pick alone")
}

func TestPickSwapRefusesALockedInMember(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})

	finalize := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), nil)
	finalize.Header.Set("Hx-Request", "true")
	finalizeRecorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(finalizeRecorder, finalize)
	require.Equal(t, http.StatusOK, finalizeRecorder.Code, finalizeRecorder.Body.String())

	form := url.Values{
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"MIA"},
		"side":        {"TEAM"},
		"odds":        {"130"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", leg.ID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "the slip is locked")

	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, "BUF ML", stored.Selection, "a finalized slip cannot swap")
}

func TestPickTrayRemoveRefreshesTheDock(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})

	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=tray", leg.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.Equal(t, "tray-updated, board-updated", recorder.Header().Get("Hx-Trigger"),
		"removing a pick in the sheet refreshes the dock and the board")
	body := html.UnescapeString(recorder.Body.String())
	assert.Contains(t, body, "0 of 2")
	assert.Contains(t, body, "No picks yet.")
	assert.NotContains(t, body, "data-leg-row", "an empty sheet renders no leg disclosures")
}

func TestPickTrayShowsOnlyConstructionFindingsOnYourLegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	// The favorite spread plus Sam's passing and receiving overs trip the
	// blowout rule, which names both owners.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -10.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-10.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Dawson Knox Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerID:   new("4430756"),
		PlayerName: new("Dawson Knox"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Odds:       -110,
	})

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	body := html.UnescapeString(tray.Body.String())

	assert.Contains(t, body, `data-callout="callout_conflict"`,
		"a construction finding that names the viewer's leg becomes the callout")
	assert.Contains(t, body, `data-callout-detail`)
	assert.Contains(t, body, "Blowout cuts passing")
	assert.Contains(t, body, "A blowout makes teams run the clock, which cuts passing volume.")
	assert.NotContains(t, body, `data-lint="blowout_passing"`,
		"the Red callout is dropped from the construction tags")
	assert.NotContains(t, body, `data-leg-note="lint"`,
		"a finding on only a friend's picks stays out of the viewer's leg notes")
	assert.NotContains(t, body, `data-lint="pass_catch_stack"`,
		"a finding on only a friend's picks stays out")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, body, `data-tray-lint-badges`, "leg findings no longer render as badge links")
	assert.Contains(t, body, "1 of 2")
}

func TestPickTrayMatchesTheViewerByIDNotName(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	// Two members share a display name. Names come from Google and can repeat.
	owner, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Chris", "chris-owner@example.com", "google-chris-owner", "")
	require.NoError(t, err)
	viewer, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Chris", "chris-viewer@example.com", "google-chris-viewer", "")
	require.NoError(t, err)
	for _, chris := range []db.User{owner, viewer} {
		_, err = fixture.store.JoinByToken(t.Context(), chris.ID, fixture.group.InviteToken)
		require.NoError(t, err)
		require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, chris.ID))
	}

	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "4430756",
		GamesPlayed: 5,
		StatsJSON:   `{"REC_YDS":[41.0,41.0,41.0,41.0,126.0]}`,
		UpdatedAt:   time.Now().UTC(),
	}))
	addStoredLeg(t, fixture, db.Leg{
		UserID:     owner.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	ownerRec := addStoredLeg(t, fixture, db.Leg{
		UserID:     owner.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Dawson Knox Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerID:   new("4430756"),
		PlayerName: new("Dawson Knox"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     viewer.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})

	getTray := func() string {
		t.Helper()
		tray := httptest.NewRecorder()
		fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
		return html.UnescapeString(tray.Body.String())
	}

	fixture.as(viewer)
	body := getTray()
	assert.NotContains(t, body, `data-lint="pass_catch_stack"`,
		"the other Chris's finding does not belong in this viewer's tray")
	assert.NotContains(t, body, fmt.Sprintf(`hx-delete="/legs/%d?from=tray"`, ownerRec.ID),
		"the other Chris's leg row does not belong in this viewer's tray")
	assert.NotContains(t, body, "Dawson Knox's",
		"the other Chris's finding text does not belong in this viewer's tray")

	fixture.as(owner)
	assert.Contains(t, getTray(), `data-lint="pass_catch_stack"`,
		"the owner still sees the finding on their own legs")
}

// TestPickTrayRendersReviewAndRefreshesOnTrayUpdates checks that the tray shows
// the same leg receipts, ladder disclosure, and heads-up notes as the slip
// panel, and that a board add, which fires tray-updated, rebuilds that review.
func TestPickTrayRendersReviewAndRefreshesOnTrayUpdates(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	addBoardLeg := func(market, player string, line float64) *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{
			"quick":       {"1"},
			"from":        {"board"},
			"game_id":     {game.ID},
			"market_type": {market},
			"team":        {"BUF"},
			"player_name": {player},
			"side":        {"OVER"},
			"line":        {strconv.FormatFloat(line, 'f', -1, 64)},
			"odds":        {"-110"},
		}
		return postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
	}
	getTray := func() string {
		t.Helper()
		tray := httptest.NewRecorder()
		fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
		return html.UnescapeString(tray.Body.String())
	}

	first := addBoardLeg("PASS_YDS", "Josh Allen", 245.5)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.Equal(t, "tray-updated", first.Header().Get("Hx-Trigger"))

	tray := getTray()
	assert.Contains(t, tray, `hx-trigger="tray-updated from:body, slip-updated from:body"`,
		"the tray listens to both refresh events")
	assert.Contains(t, tray, "data-leg-row", "each leg is a disclosure row")
	assert.NotContains(t, tray, "data-leg-review", "tray leg detail does not duplicate summary pills")
	assert.Contains(t, tray, `hx-get="/build/bet/preview?`, "tray leg detail carries the research dropdown toggle")
	assert.Contains(t, tray, `data-bet-preview-body`)
	assert.Contains(t, tray, `data-slip-review-tags`)
	assert.Contains(t, tray, `open:basis-full`)
	assert.Contains(t, tray, `data-book-cut="`)
	assert.Contains(t, tray, "data-book-cut-receipt")
	assert.Contains(t, tray, "data-pacing-line")
	assert.Contains(t, tray, `data-tray-ladder`)
	assert.Contains(t, visibleText(tray), "How chance adds up")
	assert.NotContains(t, tray, ">Your picks<", "the sheet opens on the numbers, not a reply header")
	assert.Contains(t, tray, `data-tray-progress`)
	assert.Greater(t, strings.Index(tray, `data-tray-progress`), strings.Index(tray, `ui-ticket-rows`),
		"progress sits below the legs")
	assert.NotContains(t, tray, "data-lint=", "one leg has no construction finding")
	assert.NotContains(t, tray, "data-rule=")

	second := addBoardLeg("RUSH_YDS", "James Cook", 65.5)
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	assert.Equal(t, "tray-updated", second.Header().Get("Hx-Trigger"))

	tray = getTray()
	assert.Contains(t, tray, "Josh Allen Over 245.5 Pass Yds")
	assert.Contains(t, tray, "James Cook Over 65.5 Rush Yds")
	assert.Contains(t, tray, `data-lint="pass_vs_rush"`,
		"the tray-updated refresh recomputes the review against both legs")
	assert.Contains(t, tray, `data-leg-link="pass_vs_rush"`)
	assert.Contains(t, tray, "Share the ball")
	assert.Contains(t, tray, "Both need a busy offense, but they share the same touches.")
	assert.NotContains(t, tray, `data-slip-note=`)
	assert.NotContains(t, tray, `data-leg-note=`)
	assert.NotContains(t, tray, `<article`, "tray findings render as rows")
	assert.Contains(t, tray, "2 of 3")
}

// TestPickTrayRefreshesOnSlipUpdates checks that a slip-level change, such as a
// friend adding a pick from research, rebuilds the tray review on the
// slip-updated event.
func TestPickTrayRefreshesOnSlipUpdates(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})

	form := url.Values{
		"quick":       {"1"},
		"from":        {"research"},
		"return":      {fmt.Sprintf("/slips/%d", fixture.slip.ID)},
		"game_id":     {game.ID},
		"market_type": {"RUSH_YDS"},
		"team":        {"BUF"},
		"player_name": {"James Cook"},
		"side":        {"OVER"},
		"line":        {"65.5"},
		"odds":        {"-110"},
	}
	added := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
	require.Equal(t, http.StatusOK, added.Code, added.Body.String())
	assert.Equal(t, "slip-updated", added.Header().Get("Hx-Trigger"),
		"a research add refreshes every slip surface, not only the tray")
	assert.Equal(t, fmt.Sprintf("/slips/%d", fixture.slip.ID), added.Header().Get("Hx-Redirect"))

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	body := html.UnescapeString(tray.Body.String())
	assert.Contains(t, body, "James Cook Over 65.5 Rush Yds",
		"a slip-updated refresh shows the new leg")
	assert.Contains(t, body, `ui-badge--pill chance-`)
	assert.Contains(t, body, `hx-get="/build/bet/preview?`)
	assert.Contains(t, body, `data-lint="pass_vs_rush"`,
		"the slip-updated refresh recomputes the review")
	assert.Contains(t, body, `data-leg-link="pass_vs_rush"`,
		"an updated finding lands in the sheet's rows")
	assert.NotContains(t, body, `data-slip-note=`)
	assert.Contains(t, body, `data-book-cut="`)
}

func TestPickOneGameViewPairsBothSides(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	target := fmt.Sprintf("/slips/%d/pick?game=%s", fixture.slip.ID, game.ID)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "MIA @ BUF")
	assert.Contains(t, body, "BUF -3")
	assert.Contains(t, body, "MIA +3")
	assert.Contains(t, body, "ui-ticket-ou-grid", "both sides of a line sit in one divided row")
	assert.Contains(t, body, "Games")
	assert.Contains(t, body, "hidden lg:block", "a phone drilldown hides the slate")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/results"`, fixture.slip.ID))
	assert.Contains(t, body, `hx-target="#pick-body"`)
	assert.Contains(
		t,
		body,
		fmt.Sprintf(`hx-get="/slips/%d/pick/detail?cat=lines&game=%s&sort=popular"`, fixture.slip.ID, game.ID),
		"the detail's tab and sort links ask for the detail alone",
	)
}

// pickDetail fetches the detail partial for one game.
func pickDetail(t *testing.T, fixture *slipFixture, query string) *httptest.ResponseRecorder {
	t.Helper()

	target := fmt.Sprintf("/slips/%d/pick/detail", fixture.slip.ID)
	if query != "" {
		target += "?" + query
	}
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return recorder
}

// addTeamTotal writes one side of a team total for both DraftKings and FanDuel.
func addTeamTotal(t *testing.T, store *db.Store, gameID, team, side string, line float64) {
	t.Helper()

	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "TEAM_TOTAL",
			Team:       team,
			Side:       side,
			Line:       new(line),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "TEAM_TOTAL",
			Team:       team,
			Side:       side,
			Line:       new(line),
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)
}

func TestPickDetailReturnsOnlyTheOpenGamesDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	addPropOdds(t, fixture.store, game.ID, "PASS_TDS", "Josh Allen", 1.5, 120)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Ja'Marr Chase", 72.5, -115)

	recorder := pickDetail(t, fixture, "game="+game.ID+"&cat=passing")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.NotContains(t, body, `id="pick-body"`, "a tab change leaves the slate alone")
	assert.NotContains(t, body, `placeholder="Search a team or player"`)
	assert.Contains(t, body, `id="pick-detail"`)
	assert.Contains(t, body, `data-category="passing"`)
	assert.Contains(t, body, `data-sort="popular"`)
	assert.Contains(t, body, `hx-target="#pick-detail"`)
	assert.Contains(t, body, "overflow-x-auto", "the tab bar scrolls sideways on a phone")

	lines := strings.Index(body, ">Lines")
	passing := strings.Index(body, ">Passing")
	receiving := strings.Index(body, ">Receiving")
	require.GreaterOrEqual(t, lines, 0)
	require.GreaterOrEqual(t, passing, 0)
	require.GreaterOrEqual(t, receiving, 0)
	assert.Less(t, lines, passing, "the tabs keep the board order")
	assert.Less(t, passing, receiving)

	assert.Contains(t, body, "Passing Yards O/U")
	assert.Contains(t, body, "Passing TDs O/U")
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "Over 1.5")
	assert.Contains(t, body, "Over 245.5")
	assert.NotContains(t, body, "Ja'Marr Chase", "a passing tab leaves receiving rows out")

	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
	assert.Contains(t, body, `hx-target="closest .pick-line-group"`, "add and remove keep working inside each row")
}

func TestPickDetailLinesTabShowsGameLinesThenTeamTotals(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addTeamTotal(t, fixture.store, game.ID, "BUF", "OVER", 24.5)
	addTeamTotal(t, fixture.store, game.ID, "BUF", "UNDER", 24.5)
	addTeamTotal(t, fixture.store, game.ID, "MIA", "OVER", 20.5)
	addTeamTotal(t, fixture.store, game.ID, "MIA", "UNDER", 20.5)

	recorder := pickDetail(t, fixture, "game="+game.ID+"&cat=lines")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, `data-category="lines"`, "team totals fold into Lines")
	spread := strings.Index(body, ">Spread</span>")
	moneyline := strings.Index(body, ">Moneyline</span>")
	total := strings.Index(body, ">Total</span>")
	buffalo := strings.Index(body, ">BUF team total</span>")
	miami := strings.Index(body, ">MIA team total</span>")
	require.GreaterOrEqual(t, spread, 0, "the Lines tab names its spread")
	require.GreaterOrEqual(t, moneyline, 0, "the Lines tab names its moneyline")
	require.GreaterOrEqual(t, total, 0, "the Lines tab names its total")
	require.GreaterOrEqual(t, buffalo, 0, "the team total keeps its team")
	require.GreaterOrEqual(t, miami, 0, "the team total keeps its team")
	assert.Less(t, spread, total, "the game lines come first")
	assert.Less(t, total, moneyline)
	assert.Less(t, moneyline, buffalo, "team totals come after the game lines")
	assert.Less(t, moneyline, miami, "team totals come after the game lines")
	assert.Contains(t, body, "24.5")
	assert.Contains(t, body, "20.5")
	assert.Contains(t, body, "ui-ticket-ou-grid", "both sides of a line sit in one divided row")
}

func TestPickDetailPopularSortUsesCachedUsageAndShowsPopularThenGradeFirst(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := gameKickoff().Add(-time.Hour)
	game := addGame(t, fixture, gameKickoff())
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "wr-alpha", FullName: "Alpha Reserve", Team: "BUF", Position: "WR", UpdatedAt: now},
		{AthleteID: "wr-star", FullName: "Zed Star", Team: "BUF", Position: "WR", UpdatedAt: now},
	}))
	var playerWeeks []db.NFLversePlayerWeek
	for wk := 1; wk <= 3; wk++ {
		playerWeeks = append(playerWeeks,
			db.NFLversePlayerWeek{
				Season:      2026,
				SeasonType:  2,
				WeekNum:     wk,
				ESPNID:      "wr-star",
				Team:        "BUF",
				OffensePct:  0.92,
				TargetShare: 0.28,
				WOPR:        0.70,
				UpdatedAt:   now,
			},
			db.NFLversePlayerWeek{
				Season:      2026,
				SeasonType:  2,
				WeekNum:     wk,
				ESPNID:      "wr-alpha",
				Team:        "BUF",
				OffensePct:  0.25,
				TargetShare: 0.05,
				WOPR:        0.10,
				UpdatedAt:   now,
			},
		)
	}
	_, err := fixture.store.UpsertNFLversePlayerWeeks(t.Context(), playerWeeks)
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))

	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Alpha Reserve", 25.5, -110)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Zed Star", 74.5, -110)
	addPropOdds(t, fixture.store, game.ID, "RECEPTIONS", "Zed Star", 5.5, -115)
	addPropOdds(t, fixture.store, game.ID, "ANYTIME_TD", "Zed Star", 0, 120)

	recorder := pickDetail(t, fixture, "game="+game.ID+"&cat=receiving")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, `data-sort="popular"`)
	popularIdx := strings.Index(body, "sort=popular\"")
	gradeIdx := strings.Index(body, "sort=grade\"")
	playerIdx := strings.Index(body, "sort=player\"")
	require.GreaterOrEqual(t, popularIdx, 0)
	require.GreaterOrEqual(t, gradeIdx, 0)
	require.GreaterOrEqual(t, playerIdx, 0)
	assert.Less(t, popularIdx, gradeIdx, "Popular sort chip comes first and Grade second")
	assert.Less(t, gradeIdx, playerIdx)

	starIdx := strings.Index(body, "Zed Star")
	alphaIdx := strings.Index(body, "Alpha Reserve")
	require.GreaterOrEqual(t, starIdx, 0)
	require.GreaterOrEqual(t, alphaIdx, 0)
	assert.Less(t, starIdx, alphaIdx, "high-usage multi-market star sorts ahead of reserve")
}

func TestPickDetailFiltersCollapseIntoASummaryBar(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	detailFilters := func(t *testing.T, body string) string {
		t.Helper()
		marker := strings.Index(body, `data-detail-filters`)
		require.NotEqual(t, -1, marker, "the detail renders the filter disclosure")
		start := strings.LastIndex(body[:marker], "<details")
		require.NotEqual(t, -1, start, "the filter disclosure opens")
		end := strings.Index(body[marker:], "</details>")
		require.NotEqual(t, -1, end, "the filter disclosure closes")
		return body[start : marker+end]
	}

	defaultBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID).Body.String())
	defaultFilters := detailFilters(t, defaultBody)
	defaultOpen := defaultFilters[:strings.Index(defaultFilters, ">")+1]
	assert.Contains(t, defaultFilters, `data-keep-open="detail-filters"`)
	assert.NotContains(t, defaultOpen, `data-filters-active`, "default filters are not highlighted")
	assert.Contains(t, defaultFilters, `aria-label="Team"`)
	assert.Contains(t, defaultFilters, `aria-label="Group by"`)
	assert.Contains(t, defaultFilters, `aria-label="Sort"`)
	assert.Contains(t, defaultFilters, `aria-label="Price color key"`)
	assert.Contains(t, defaultFilters, `data-detail-filters-summary`)
	assert.Contains(t, defaultFilters, "Market · Popular", "the summary names the default grouping and sort")

	activeBody := html.UnescapeString(
		pickDetail(t, fixture, "game="+game.ID+"&tf=BUF&group=player&sort=hit").Body.String(),
	)
	activeFilters := detailFilters(t, activeBody)
	activeOpen := activeFilters[:strings.Index(activeFilters, ">")+1]
	assert.Contains(t, activeOpen, `data-filters-active`, "a non-default filter highlights the bar")
	assert.Contains(t, activeFilters, "BUF · Player · Hit", "the summary names every active secondary filter")
	assert.Contains(t, activeFilters, fmt.Sprintf(`hx-get="/slips/%d/pick/detail?`, fixture.slip.ID))
	assert.Contains(t, activeFilters, "group=player")
	assert.Contains(t, activeFilters, "sort=hit")
	assert.Contains(t, activeFilters, "hx-push-url=")

	lockSlip(t, fixture)
	lockedBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&sort=hit").Body.String())
	lockedFilters := detailFilters(t, lockedBody)
	lockedOpen := lockedFilters[:strings.Index(lockedFilters, ">")+1]
	assert.Contains(t, lockedOpen, `data-filters-active`, "an applied sort still highlights the bar")
	assert.Contains(
		t,
		lockedFilters,
		"Market · Hit %",
		"the summary names an applied sort even when its chip is hidden",
	)
}

func TestPickDetailKeepsTheOpenTabAndSortInEveryLink(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	recorder := pickDetail(t, fixture, "game="+game.ID+"&cat=passing&sort=hit")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	body := html.UnescapeString(recorder.Body.String())

	base := fmt.Sprintf(`/slips/%d/pick`, fixture.slip.ID)
	assert.Contains(t, body, base+fmt.Sprintf("?cat=passing&game=%s&sort=hit", game.ID),
		"the active tab link keeps the sort")
	assert.Contains(t, body, base+fmt.Sprintf("?cat=lines&game=%s&sort=hit", game.ID),
		"another tab keeps the sort")
	assert.Contains(t, body, base+fmt.Sprintf("?cat=passing&game=%s&sort=grade", game.ID),
		"a sort chip keeps the tab")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/detail?cat=passing&game=%s&sort=grade"`,
		fixture.slip.ID, game.ID))
}

func TestPickDetailKeepsTheTabThroughALiveRefreshAndFilterSwap(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Ja'Marr Chase", 72.5, -115)

	query := "game=" + game.ID + "&cat=passing&sort=hit"
	boardBody := html.UnescapeString(pickBoard(t, fixture, query).Body.String())
	assert.Contains(t, boardBody, `data-category="passing"`)
	assert.Contains(t, boardBody, `data-sort="hit"`)
	assert.Contains(t, boardBody, `<div id="pick-state" class="hidden">`,
		"the slate carries hidden state in #pick-state")
	assert.Contains(t, boardBody, `<input type="hidden" name="cat" value="passing">`,
		"the hidden state keeps the open tab")
	assert.Contains(t, boardBody, `<input type="hidden" name="sort" value="hit">`,
		"the hidden state keeps the open sort")
	assert.Contains(
		t,
		boardBody,
		fmt.Sprintf(`hx-get="/slips/%d/pick/detail?cat=passing&game=%s&sort=hit"`, fixture.slip.ID, game.ID),
		"the detail refreshes itself from the resolved tab and sort",
	)
	assert.Contains(t, boardBody, `hx-include="#pick-state"`,
		"the slate refresh sends the current filters")

	detailBody := html.UnescapeString(pickDetail(t, fixture, query).Body.String())
	assert.Contains(t, detailBody, `<div id="pick-state" class="hidden" hx-swap-oob="true">`,
		"a tab or sort swap syncs #pick-state out of band")
	assert.Contains(t, detailBody, `<input type="hidden" name="cat" value="passing">`,
		"a tab swap syncs hidden state out of band")
	assert.Contains(t, detailBody, `<input type="hidden" name="sort" value="hit">`,
		"a sort swap syncs hidden state out of band")

	slate := httptest.NewRecorder()
	fixture.handler.ServeHTTP(slate, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/slate?%s", fixture.slip.ID, query), nil))
	require.Equal(t, http.StatusOK, slate.Code, slate.Body.String())
	slateBody := html.UnescapeString(slate.Body.String())
	assert.NotContains(t, slateBody, `id="pick-detail"`, "a slate refresh leaves the detail alone")
	assert.Contains(t, slateBody, `<input type="hidden" name="cat" value="passing">`,
		"a slate refresh keeps the open tab")
	assert.Contains(t, slateBody, `<input type="hidden" name="sort" value="hit">`,
		"a slate refresh keeps the open sort")

	filtered := httptest.NewRecorder()
	fixture.handler.ServeHTTP(filtered, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?%s&q=Allen", fixture.slip.ID, query), nil))
	require.Equal(t, http.StatusOK, filtered.Code, filtered.Body.String())
	filteredBody := html.UnescapeString(filtered.Body.String())
	assert.Contains(t, filteredBody, `data-category="passing"`, "a filter swap keeps the open tab")
	assert.Contains(t, filteredBody, `data-sort="hit"`, "a filter swap keeps the open sort")
	assert.Contains(t, filteredBody, `<input type="hidden" name="cat" value="passing">`)
}

func TestPickLegacySearchIsIgnoredAndDroppedFromPushURL(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	target := fmt.Sprintf(
		"/slips/%d/pick/results?q=Allen&game=%s&cat=passing&sort=hit",
		fixture.slip.ID,
		game.ID,
	)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	assert.Equal(
		t,
		fmt.Sprintf("/slips/%d/pick?cat=passing&game=%s&sort=hit", fixture.slip.ID, game.ID),
		recorder.Header().Get("Hx-Push-Url"),
		"a legacy ?q= is dropped from the full page URL",
	)
}

func TestPickControlsMeetTheTouchTarget(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	body := html.UnescapeString(pickBoard(t, fixture, "game="+game.ID+"&cat=passing").Body.String())

	assert.Contains(
		t,
		body,
		"ui-chip ui-chip--compact",
		"the board chips use the compact hit-area primitive",
	)
	assert.Contains(t, body, `class="ui-dock-bar"`,
		"the whole dock bar is one button")
}

func TestPickDetailSortsByOddsAndLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Keon Coleman", 41.5, 150)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Zay Flowers", 55.5, -200)
	addPropOdds(t, fixture.store, game.ID, "REC_YDS", "Khalil Shakir", 72.5, 120)

	order := func(sort string) []int {
		t.Helper()

		body := html.UnescapeString(pickDetail(t, fixture,
			"game="+game.ID+"&cat=receiving&sort="+sort).Body.String())
		indexes := []int{
			strings.Index(body, "Keon Coleman"),
			strings.Index(body, "Zay Flowers"),
			strings.Index(body, "Khalil Shakir"),
		}
		for _, at := range indexes {
			require.GreaterOrEqual(t, at, 0, "every player card is on the tab")
		}
		return indexes
	}

	player := order("player")
	assert.Less(t, player[0], player[2], "player sort orders alphabetically by name")
	assert.Less(t, player[2], player[1])

	popular := order("")
	assert.Less(t, popular[2], popular[1], "popular sort ranks higher primary line first when usage is absent")
	assert.Less(t, popular[1], popular[0])

	hit := order("hit")
	assert.Less(t, hit[1], hit[2], "the highest hit chance comes first")
	assert.Less(t, hit[2], hit[0])
}

func TestPickDetailIgnoresLegacySearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	bills := addGame(t, fixture, gameKickoff())
	addPropOdds(t, fixture.store, bills.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	bengals := addSecondGame(t, fixture)
	addPropOdds(t, fixture.store, bengals.ID, "PASS_YDS", "Joe Burrow", 255.5, -110)

	body := html.UnescapeString(pickDetail(t, fixture, "game="+bills.ID+"&q=burrow").Body.String())
	assert.Contains(t, body, "Josh Allen", "legacy ?q= no longer filters the open game's rows")
	assert.NotContains(t, body, "Joe Burrow", "another game's rows stay out of the detail")
	assert.NotContains(t, body, "Nothing matches that search.")
}

func TestPickDetailFallsBackFromTeamTotalsAndUnknownTabs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addTeamTotal(t, fixture.store, game.ID, "BUF", "OVER", 24.5)

	for _, tc := range []struct {
		query string
		cat   string
	}{
		{"game=" + game.ID + "&cat=team_totals", "lines"},
		{"game=" + game.ID + "&cat=bogus", ""},
	} {
		recorder := pickDetail(t, fixture, tc.query)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		body := html.UnescapeString(recorder.Body.String())

		assert.Contains(t, body, fmt.Sprintf(`data-category="%s"`, tc.cat), tc.query)
		assert.Contains(t, body, "BUF team total", tc.query)
	}
}

func TestPickDetailShowsRemoveOnAPickedLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})

	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, body, `aria-pressed="true"`)
	assert.Contains(t, body, fmt.Sprintf(`hx-delete="/legs/%d?from=board"`, leg.ID))
}

func TestPickDetailSaysWhenTheGameHasNoLines(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, body, "No lines for this game yet.")
	assert.NotContains(t, body, "Nothing matches that search.")
}

func TestPickDetailIgnoresLegacySearchInsteadOfEmptying(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&q=zzz").Body.String())
	assert.Contains(t, body, "Josh Allen")
	assert.NotContains(t, body, "Nothing matches that search.")
}

func TestPickDetailFallsBackToAPlaceholderWithoutAnOpenGame(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	body := html.UnescapeString(pickDetail(t, fixture, "game=missing").Body.String())
	assert.Contains(t, body, `id="pick-detail"`)
	assert.Contains(t, body, "Pick a game to see its lines and props.")
	assert.NotContains(t, body, "data-category=", "no game means no tab bar")
}

func TestGamesRedirectsToTheActiveGroupWeek(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/games", nil))

	require.Equal(t, http.StatusSeeOther, recorder.Code)
	assert.Equal(t, fmt.Sprintf("/groups/%d/week", fixture.group.ID), recorder.Header().Get("Location"))
}

func TestPickBoardFiltersSlateBySlipSlateScope(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	now := time.Date(2026, 11, 4, 12, 0, 0, 0, loc) // Wednesday noon ET
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	// Insert Thursday, Sunday, and Monday games.
	thuGame := addSecondGameAt(
		t, fixture, "401873037", "BAL", "JAX", "Baltimore Ravens", "Jacksonville Jaguars",
		time.Date(2026, 11, 5, 20, 15, 0, 0, loc),
	)
	sunGame := addSecondGameAt(
		t, fixture, "401873042", "MIA", "DET", "Miami Dolphins", "Detroit Lions",
		time.Date(2026, 11, 8, 13, 0, 0, 0, loc),
	)
	monGame := addSecondGameAt(
		t, fixture, "401873051", "MIN", "BUF", "Minnesota Vikings", "Buffalo Bills",
		time.Date(2026, 11, 9, 20, 15, 0, 0, loc),
	)

	addGameOdds(t, fixture.store, thuGame.ID)
	addGameOdds(t, fixture.store, sunGame.ID)
	addGameOdds(t, fixture.store, monGame.ID)

	thuSlip, err := fixture.store.CreateSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, nil, "Thursday Slip",
		db.SlateScopeThursday, 2, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	sunSlip, err := fixture.store.CreateSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, nil, "Sunday Slip",
		db.SlateScopeSundayMain, 2, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	// 1. Thursday slip pick board includes only the Thursday game.
	recThu := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recThu, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", thuSlip.ID), nil,
	))
	require.Equal(t, http.StatusOK, recThu.Code)
	bodyThu := recThu.Body.String()
	assert.Contains(t, bodyThu, "BAL @ JAX")
	assert.NotContains(t, bodyThu, "MIA @ DET")
	assert.NotContains(t, bodyThu, "MIN @ BUF")

	// Attempting to open out-of-scope Sunday game falls back without opening it.
	recThuDetail := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recThuDetail, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick?game=%s", thuSlip.ID, sunGame.ID), nil,
	))
	require.Equal(t, http.StatusOK, recThuDetail.Code)
	bodyThuDetail := recThuDetail.Body.String()
	assert.NotContains(t, bodyThuDetail, "MIA @ DET")

	// Partial slate endpoint also respects slate scope.
	recThuSlate := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recThuSlate, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/slate", thuSlip.ID), nil,
	))
	require.Equal(t, http.StatusOK, recThuSlate.Code)
	bodyThuSlate := recThuSlate.Body.String()
	assert.Contains(t, bodyThuSlate, "BAL @ JAX")
	assert.NotContains(t, bodyThuSlate, "MIA @ DET")

	// 2. Sunday Main slip pick board includes Sunday and Monday games, but excludes Thursday.
	recSun := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSun, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", sunSlip.ID), nil,
	))
	require.Equal(t, http.StatusOK, recSun.Code)
	bodySun := recSun.Body.String()
	assert.NotContains(t, bodySun, "BAL @ JAX")
	assert.Contains(t, bodySun, "MIA @ DET")
	assert.Contains(t, bodySun, "MIN @ BUF")

	// 3. Full Week slip (fixture.slip) includes all games.
	recFull := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recFull, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, recFull.Code)
	bodyFull := recFull.Body.String()
	assert.Contains(t, bodyFull, "BAL @ JAX")
	assert.Contains(t, bodyFull, "MIA @ DET")
	assert.Contains(t, bodyFull, "MIN @ BUF")
}

func TestPickBoardRendersLogosAndPortraits(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixtureAt(t, 3, func() time.Time {
		return gameKickoff().Add(-24 * time.Hour)
	})
	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772001",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		HomeLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"),
		AwayLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"),
		Kickoff:    gameKickoff(),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	addSpreadOdds(t, fixture.store, "401772001", "BUF")
	addPropOdds(t, fixture.store, "401772001", "PASS_YDS", "Josh Allen", 255.5, -110)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     "401772001",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "MIA",
			PlayerName: "Tua Tagovailoa",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC),
		},
		{
			GameID:     "401772001",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "MIA",
			PlayerName: "Tua Tagovailoa",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:   "3918298",
			Team:        "BUF",
			ESPNTeamID:  "2",
			FullName:    "Josh Allen",
			Position:    "QB",
			HeadshotURL: "https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png",
			UpdatedAt:   time.Now().UTC(),
		},
		{
			AthleteID:   "4241479",
			Team:        "MIA",
			ESPNTeamID:  "15",
			FullName:    "Tua Tagovailoa",
			Position:    "QB",
			HeadshotURL: "",
			UpdatedAt:   time.Now().UTC(),
		},
	}))

	// 1. pick-slate renders matchup logos.
	slateRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(slateRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, slateRec.Code)
	slateBody := slateRec.Body.String()
	assert.Contains(t, slateBody, `src="https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"`)
	assert.Contains(t, slateBody, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)

	// 2. pick-detail header renders matchup logos and PickPlayerView renders
	//    player portrait + team logo, or initials fallback when headshot is empty.
	detailRec := pickBoard(t, fixture, "game=401772001&cat=passing")
	require.Equal(t, http.StatusOK, detailRec.Code)
	detailBody := detailRec.Body.String()
	assert.Contains(t, detailBody, `src="https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"`)
	assert.Contains(t, detailBody, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)
	assert.Contains(t, detailBody, `src="https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png"`)
	assert.Contains(t, detailBody, `data-fallback-badge`)
	assert.Contains(t, detailBody, `>JA</span>`)
	assert.Contains(t, detailBody, `>TT</span>`)
}

type pickSyncCall struct {
	weekID int64
	gameID string
}

type pickTestRefresher struct {
	linesCalls []int64
	gameCalls  []pickSyncCall
	forceCalls []pickSyncCall
}

func (r *pickTestRefresher) SyncGameProps(_ context.Context, _ string) error {
	return nil
}

func (r *pickTestRefresher) KickGameProps(_ context.Context, _ string) {}

func (r *pickTestRefresher) KickPickLines(_ context.Context, weekID int64) {
	r.linesCalls = append(r.linesCalls, weekID)
}

func (r *pickTestRefresher) KickPickGame(_ context.Context, weekID int64, gameID string) {
	r.gameCalls = append(r.gameCalls, pickSyncCall{weekID: weekID, gameID: gameID})
}

func (r *pickTestRefresher) KickSlipExportEnrich(_ context.Context, _ int64) {}

func (r *pickTestRefresher) ForcePickRefresh(_ context.Context, weekID int64, gameID string) error {
	r.forceCalls = append(r.forceCalls, pickSyncCall{weekID: weekID, gameID: gameID})
	return nil
}

func (r *pickTestRefresher) ForceLiveRefresh(_ context.Context, _, _ int64) error {
	return nil
}

func (r *pickTestRefresher) totalCalls() int {
	return len(r.linesCalls) + len(r.gameCalls) + len(r.forceCalls)
}

func pickHandlerWithGroupRefresher(
	t *testing.T,
	fixture *slipFixture,
	user db.User,
	group db.Group,
	refresher webui.Refresher,
	now func() time.Time,
) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:   fixture.store,
		Slips:   slips.New(fixture.store, hub, nil),
		Stream:  live.NewStream(hub, func(int64) bool { return false }),
		Refresh: refresher,
		Now:     now,
	})
}

func pickHandlerWithRefresher(
	t *testing.T,
	fixture *slipFixture,
	user db.User,
	refresher webui.Refresher,
	now func() time.Time,
) http.Handler {
	t.Helper()
	return pickHandlerWithGroupRefresher(t, fixture, user, fixture.group, refresher, now)
}

func TestPickBoardAndPartialsSyncRules(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	upcoming := addGame(t, fixture, gameKickoff())
	started := addSecondGameAt(
		t, fixture, "401772099", "CIN", "CLE", "Cincinnati Bengals", "Cleveland Browns",
		gameKickoff().Add(-2*time.Hour),
	)
	now := gameKickoff().Add(-1 * time.Hour)
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	refreshAction := fmt.Sprintf(`hx-post="/slips/%d/pick/refresh"`, fixture.slip.ID)

	// 1. Open slip, pickBoard with no game selected: calls SyncPickLines and renders Refresh button.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []int64{fixture.slip.WeekID}, refresher.linesCalls)
	assert.Empty(t, refresher.gameCalls)
	assert.NotContains(t, rec.Body.String(), refreshAction, "pick slate omits the manual Refresh odds button")

	// 2. pickBoard with upcoming game selected: calls SyncPickGame and renders Refresh button in detail only.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick?game=%s", fixture.slip.ID, upcoming.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []pickSyncCall{{weekID: fixture.slip.WeekID, gameID: upcoming.ID}}, refresher.gameCalls)
	assert.Equal(t, 1, strings.Count(rec.Body.String(), refreshAction))

	// 3. pickResults without game selected: 0 extra sync calls.
	before := refresher.totalCalls()
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/results?q=allen", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, before, refresher.totalCalls())

	// 4. pickResults with upcoming game selected: calls SyncPickGame.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?game=%s&q=allen", fixture.slip.ID, upcoming.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, refresher.gameCalls, 2)

	// 5. pickResults with kicked-off game selected: 0 extra sync calls.
	before = refresher.totalCalls()
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/results?game=%s", fixture.slip.ID, started.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, before, refresher.totalCalls())

	// 6. pickDetail with upcoming game selected: calls SyncPickGame.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, upcoming.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, refresher.gameCalls, 3)
	assert.Contains(t, rec.Body.String(), refreshAction)

	// 7. pickSlate is strictly read-only.
	before = refresher.totalCalls()
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, before, refresher.totalCalls())

	// 8. Locked slip: 0 sync calls across pickBoard, pickResults, pickDetail, and no Refresh button.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	before = refresher.totalCalls()
	for _, target := range []string{
		fmt.Sprintf("/slips/%d/pick", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/pick/results?game=%s", fixture.slip.ID, upcoming.ID),
		fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, upcoming.ID),
	} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), refreshAction)
	}
	assert.Equal(t, before, refresher.totalCalls())

	// 9. Open slip with all games kicked off: 0 sync calls and no Refresh button.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipOpen))
	now = gameKickoff().Add(time.Minute)
	before = refresher.totalCalls()
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, before, refresher.totalCalls())
	assert.NotContains(t, rec.Body.String(), refreshAction)
}

func TestPickRefreshHandlerAndGuards(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	upcoming := addGame(t, fixture, gameKickoff())
	now := gameKickoff().Add(-1 * time.Hour)
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	// 1. Open slip with no game selected: ForcePickRefresh(weekID, "") and returns #pick-body.
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID), nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []pickSyncCall{{weekID: fixture.slip.WeekID, gameID: ""}}, refresher.forceCalls)
	assert.Contains(t, rec.Body.String(), `id="pick-body"`)

	// 2. Open slip with game form param: ForcePickRefresh(weekID, gameID).
	form := url.Values{"game": {upcoming.ID}}
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []pickSyncCall{
		{weekID: fixture.slip.WeekID, gameID: ""},
		{weekID: fixture.slip.WeekID, gameID: upcoming.ID},
	}, refresher.forceCalls)
	assert.Contains(t, rec.Body.String(), `id="pick-detail"`)

	// 3. Non-member of the slip's group gets 404 and triggers 0 refreshes.
	outsider, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Outsider", "outsider@example.com", "sub-outsider", "",
	)
	require.NoError(t, err)
	otherGroup := db.Group{ID: fixture.group.ID + 1, Name: "Other Group"}
	outsiderHandler := pickHandlerWithGroupRefresher(
		t, fixture, outsider, otherGroup, refresher, func() time.Time { return now },
	)
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID), nil,
	)
	outsiderHandler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Len(t, refresher.forceCalls, 2)

	// 4. Locked slip returns 422 and triggers 0 refreshes.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID), nil,
	)
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Len(t, refresher.forceCalls, 2)

	// 5. Open slip with all games kicked off: 0 ForcePickRefresh calls.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipOpen))
	now = gameKickoff().Add(time.Minute)
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID), nil,
	)
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, refresher.forceCalls, 2)
}

func TestPickRefreshCooldownAndRepeatedSearchWithService(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	var clockMu sync.Mutex
	clockNow := gameKickoff().Add(-1 * time.Hour)
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clockNow
	}

	event := odds.Event{
		ID:           "evt-pick-1",
		HomeTeam:     game.HomeName,
		AwayTeam:     game.AwayName,
		CommenceTime: game.Kickoff,
	}
	lines := []odds.Line{
		{
			EventID:    event.ID,
			Book:       "draftkings",
			MarketType: odds.MarketSpread,
			Side:       odds.SideTeam,
			Team:       game.AwayName,
			Line:       new(-2.5),
			Price:      -110,
		},
		{
			EventID:    event.ID,
			Book:       "fanduel",
			MarketType: odds.MarketSpread,
			Side:       odds.SideTeam,
			Team:       game.AwayName,
			Line:       new(-2.5),
			Price:      -110,
		},
	}
	props := []odds.Prop{
		{
			EventID:    event.ID,
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(265.5),
			Price:      -115,
		},
		{
			EventID:    event.ID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(265.5),
			Price:      -115,
		},
	}
	var lineCalls, propCalls atomic.Int32
	svc := refresh.New(refresh.Deps{
		Store: fixture.store,
		PrimaryOdds: &oddsync.MemoryProvider{
			EventsData: []odds.Event{event},
			Credits:    odds.Credits{Remaining: 800},
			OnLines: func(context.Context) ([]odds.Line, odds.Credits, error) {
				lineCalls.Add(1)
				return lines, odds.Credits{Remaining: 397}, nil
			},
			OnProps: func(context.Context, string) ([]odds.Prop, odds.Credits, error) {
				propCalls.Add(1)
				return props, odds.Credits{Remaining: 797}, nil
			},
		},
		Now:    now,
		Logger: zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, svc.Shutdown(context.Background()))
	})
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, svc, now)

	// 1. Opening pickDetail/pickResults for a game triggers an async refresh once.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Eventually(t, func() bool {
		return lineCalls.Load() == 1 && propCalls.Load() == 1
	}, 2*time.Second, 5*time.Millisecond)

	// 2. Repeated search queries on that game spend 0 extra API calls.
	for _, q := range []string{"j", "jo", "jos", "josh"} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?game=%s&q=%s", fixture.slip.ID, game.ID, q),
			nil,
		))
		require.Equal(t, http.StatusOK, rec.Code)
	}
	require.NoError(t, svc.Shutdown(t.Context()))
	assert.Equal(t, int32(1), lineCalls.Load())
	assert.Equal(t, int32(1), propCalls.Load())

	// 3. Immediate POST /pick/refresh within 2m cooldown is blocked (0 extra calls).
	form := url.Values{"game": {game.ID}}
	rec = httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int32(1), lineCalls.Load())
	assert.Equal(t, int32(1), propCalls.Load())

	// 4. After 2m cooldown expires, POST /pick/refresh refreshes both lines and props.
	clockMu.Lock()
	clockNow = clockNow.Add(2 * time.Minute)
	clockMu.Unlock()
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/slips/%d/pick/refresh", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int32(2), lineCalls.Load())
	assert.Equal(t, int32(2), propCalls.Load())
}

func TestPickBoardWiresSignalsBadgesSortAndHTMXSwaps(t *testing.T) {
	t.Parallel()

	seedBoardSignals := func(t *testing.T, fixture *slipFixture, syncedAt time.Time) db.Game {
		t.Helper()
		injuries := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Out",
					"athlete": {"id": "999", "fullName": "Curtis Samuel", "position": {"abbreviation": "WR"}},
					"details": {"type": "Foot"}
				}
			]
		}
	]`
		game := addGame(t, fixture, gameKickoff())
		game.InjuriesJSON = &injuries
		_, err := fixture.store.UpsertGame(t.Context(), game)
		require.NoError(t, err)

		require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
			{AthleteID: "wr-smash", FullName: "Khalil Shakir", Team: "BUF", Position: "WR", UpdatedAt: syncedAt},
			{AthleteID: "wr-plain", FullName: "Keon Coleman", Team: "BUF", Position: "WR", UpdatedAt: syncedAt},
		}))

		// Seed 32 teams so MIA (the away opponent in addGame) sits in the bottom 6 pass defenses (rank >= 27).
		teams := []string{
			"BUF", "BAL", "SF", "DET", "PHI", "MIN", "GB", "HOU",
			"CIN", "LAC", "DEN", "PIT", "TB", "ATL", "LAR", "SEA",
			"WAS", "ARI", "CHI", "IND", "DAL", "KC", "NYJ", "CLE",
			"NO", "LV", "TEN", "NYG", "NE", "CAR", "JAX", "MIA",
		}
		teamWeeks := make([]db.NFLverseTeamWeek, 0, len(teams))
		for i, abbr := range teams {
			teamWeeks = append(teamWeeks, db.NFLverseTeamWeek{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              abbr,
				OffPassEPA:        0.10,
				DefPassEPAAllowed: float64(i) * 0.02, // KC is highest (rank 32)
				DefRushEPAAllowed: 0.0,
				PlaysPerGame:      62,
				PassRate:          0.56,
				UpdatedAt:         syncedAt,
			})
		}
		_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), teamWeeks)
		require.NoError(t, err)
		require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", syncedAt, nil))

		var playerWeeks []db.NFLversePlayerWeek
		for wk := 1; wk <= 3; wk++ {
			playerWeeks = append(playerWeeks, db.NFLversePlayerWeek{
				Season:        2026,
				SeasonType:    2,
				WeekNum:       wk,
				ESPNID:        "wr-smash",
				Team:          "BUF",
				OffensePct:    0.85,
				TargetShare:   0.26,
				AirYardsShare: 0.32,
				WOPR:          0.62,
				Targets:       9,
				UpdatedAt:     syncedAt,
			})
		}
		_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), playerWeeks)
		require.NoError(t, err)

		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Khalil Shakir", Side: "OVER", Line: new(62.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Khalil Shakir", Side: "OVER", Line: new(62.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Khalil Shakir", Side: "UNDER", Line: new(62.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Khalil Shakir", Side: "UNDER", Line: new(62.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Keon Coleman", Side: "OVER", Line: new(44.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Keon Coleman", Side: "OVER", Line: new(44.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Keon Coleman", Side: "UNDER", Line: new(44.5), Price: -110, FetchedAt: syncedAt,
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
				PlayerName: "Keon Coleman", Side: "UNDER", Line: new(44.5), Price: -110, FetchedAt: syncedAt,
			},
		})
		require.NoError(t, err)
		return game
	}

	t.Run("fresh signals render badges, Matchup sort, mobile wrap, and HTMX line swap", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 4)
		now := gameKickoff().Add(-2 * time.Hour)
		game := seedBoardSignals(t, fixture, now)
		handler := pickHandlerWithRefresher(
			t, fixture, fixture.user, &pickTestRefresher{}, func() time.Time { return now },
		)

		// Add Josh Allen PASS_YDS OVER so Khalil Shakir also qualifies for Fits slip.
		_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("qb-allen"),
			Side:       new("OVER"),
			Line:       new(255.5),
			Odds:       -110,
			Selection:  "Josh Allen Over 255.5 pass yds",
		})
		require.NoError(t, err)

		// 1. HTMX detail request with sort=matchup renders badges & Matchup chip.
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=receiving&sort=hit", fixture.slip.ID, game.ID),
			nil,
		)
		req.Header.Set("Hx-Request", "true")
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, `id="pick-detail"`)
		assert.Contains(t, body, `data-sort="hit"`)
		assert.Contains(t, body, `Hit %`)
		assert.NotContains(t, body, `Smash matchup`)
		assert.NotContains(t, body, `Fits slip`)
		// Mobile-width layout guard: compact market table grid for paired O/U options.
		assert.Contains(t, body, `ui-market-ou-grid`)

		// 2. HTMX POST /slips/{id}/legs from board returns pick-line-group without suggestion badges.
		form := url.Values{
			"quick":       {"1"},
			"from":        {"board"},
			"game_id":     {game.ID},
			"market_type": {"REC_YDS"},
			"team":        {"BUF"},
			"player_name": {"Khalil Shakir"},
			"player_id":   {"wr-smash"},
			"side":        {"OVER"},
			"line":        {"62.5"},
			"odds":        {"-110"},
		}
		postRec := httptest.NewRecorder()
		postReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
			strings.NewReader(form.Encode()),
		)
		postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		postReq.Header.Set("Hx-Request", "true")
		handler.ServeHTTP(postRec, postReq)
		require.Equal(t, http.StatusOK, postRec.Code)

		swapBody := html.UnescapeString(postRec.Body.String())
		assert.Contains(t, swapBody, `class="pick-line-group"`)
		assert.Contains(t, swapBody, `aria-pressed="true"`)
		assert.NotContains(t, swapBody, `Smash matchup`)
	})

	t.Run("stale nflverse fails soft without nflverse badges", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 4)
		stale := time.Now().UTC().Add(-8 * 24 * time.Hour)
		game := seedBoardSignals(t, fixture, stale)

		rec := pickDetail(t, fixture, fmt.Sprintf("game=%s&cat=receiving&sort=matchup", game.ID))
		require.Equal(t, http.StatusOK, rec.Code)

		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, "Khalil Shakir")
		assert.NotContains(t, body, "Smash matchup")
		assert.NotContains(t, body, "Role bump")
	})

	t.Run("friend leg on open slip triggers Fits slip", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 4)
		now := gameKickoff().Add(-2 * time.Hour)
		game := seedBoardSignals(t, fixture, now)
		handler := pickHandlerWithRefresher(
			t, fixture, fixture.user, &pickTestRefresher{}, func() time.Time { return now },
		)

		friend, err := fixture.store.CreateUserWithIdentity(
			t.Context(), "Friend", "friend@example.com", "google-friend", "",
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     friend.ID,
			GameID:     new(game.ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			PlayerID:   new("qb-allen"),
			Side:       new("OVER"),
			Line:       new(255.5),
			Odds:       -110,
			Selection:  "Josh Allen Over 255.5 pass yds",
		})
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=receiving&sort=matchup", fixture.slip.ID, game.ID),
			nil,
		)
		req.Header.Set("Hx-Request", "true")
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		body := html.UnescapeString(rec.Body.String())
		assert.NotContains(t, body, `Fits slip`)
	})
}

func TestPickSlateSkipsDockAndDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
		Selection:  "Josh Allen Over 245.5 pass yds",
	})
	require.NoError(t, err)

	reqOpen := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/slate?game=%s&cat=passing&sort=hit", fixture.slip.ID, game.ID),
		nil,
	)
	recOpen := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recOpen, reqOpen)
	require.Equal(t, http.StatusOK, recOpen.Code, recOpen.Body.String())

	openBody := html.UnescapeString(recOpen.Body.String())
	assert.Contains(t, openBody, `id="pick-slate"`)
	assert.Contains(t, openBody, `hidden lg:block`)
	assert.Contains(t, openBody, `<input type="hidden" name="cat" value="passing">`)
	assert.Contains(t, openBody, `<input type="hidden" name="sort" value="hit">`)
	assert.Contains(t, openBody, "MIA @ BUF")
	assert.NotContains(t, openBody, `id="pick-detail"`)
	assert.NotContains(t, openBody, `id="pick-dock"`)

	reqClosed := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID),
		nil,
	)
	recClosed := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recClosed, reqClosed)
	require.Equal(t, http.StatusOK, recClosed.Code, recClosed.Body.String())

	closedBody := html.UnescapeString(recClosed.Body.String())
	assert.Contains(t, closedBody, `id="pick-slate"`)
	assert.NotContains(t, closedBody, `hidden lg:block`)
	assert.Contains(t, closedBody, "MIA @ BUF")
}

func TestPickDetailScopesToOpenGameAndFiltersScope(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game1.ID)
	addPropOdds(t, fixture.store, game1.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	game2, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "game-kc-cin",
		WeekID:   fixture.week.ID,
		HomeTeam: "KC",
		AwayTeam: "CIN",
		Kickoff:  gameKickoff().Add(3 * time.Hour),
		Status:   "SCHEDULED",
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, game2.ID)
	addPropOdds(t, fixture.store, game2.ID, "PASS_YDS", "Patrick Mahomes", 275.5, -110)

	rec := pickDetail(t, fixture, "game="+game1.ID+"&cat=passing")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Josh Allen")
	assert.NotContains(t, body, "Patrick Mahomes")

	// A kicked-off game falls back to the empty detail placeholder.
	started, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "game-started",
		WeekID:   fixture.week.ID,
		HomeTeam: "DET",
		AwayTeam: "GB",
		Kickoff:  time.Now().UTC().Add(-1 * time.Hour),
		Status:   "SCHEDULED",
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, started.ID)

	recStarted := pickDetail(t, fixture, "game="+started.ID)
	require.Equal(t, http.StatusOK, recStarted.Code, recStarted.Body.String())
	assert.Contains(t, html.UnescapeString(recStarted.Body.String()), "Pick a game to see its lines and props.")

	// A game from another week also falls back to the empty detail placeholder.
	otherWeek, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 11)
	require.NoError(t, err)
	otherGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "game-other-week",
		WeekID:   otherWeek.ID,
		HomeTeam: "DAL",
		AwayTeam: "PHI",
		Kickoff:  gameKickoff(),
		Status:   "SCHEDULED",
	})
	require.NoError(t, err)

	recOther := pickDetail(t, fixture, "game="+otherGame.ID)
	require.Equal(t, http.StatusOK, recOther.Code, recOther.Body.String())
	assert.Contains(t, html.UnescapeString(recOther.Body.String()), "Pick a game to see its lines and props.")
}

func TestPickPageDataIgnoresLegacySearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game1.ID)
	addPropOdds(t, fixture.store, game1.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	game2, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "game-kc-cin",
		WeekID:   fixture.week.ID,
		HomeTeam: "KC",
		AwayTeam: "CIN",
		Kickoff:  gameKickoff().Add(3 * time.Hour),
		Status:   "SCHEDULED",
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, game2.ID)
	addPropOdds(t, fixture.store, game2.ID, "PASS_YDS", "Patrick Mahomes", 275.5, -110)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{{
		Team:     "KC",
		FullName: "Patrick Mahomes",
		NormName: "patrick mahomes",
		Position: "QB",
	}}))

	// Both games appear on the slate and game1 detail stays open without a search.
	recEmpty := pickBoard(t, fixture, "game="+game1.ID+"&cat=passing")
	require.Equal(t, http.StatusOK, recEmpty.Code, recEmpty.Body.String())
	emptyBody := html.UnescapeString(recEmpty.Body.String())
	assert.Contains(t, emptyBody, "MIA @ BUF")
	assert.Contains(t, emptyBody, "CIN @ KC")
	assert.Contains(t, emptyBody, "Josh Allen")

	// Legacy ?q= no longer filters the slate or the open game's rows.
	reqSearch := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?game=%s&q=Patrick+Mahomes", fixture.slip.ID, game1.ID),
		nil,
	)
	recSearch := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSearch, reqSearch)
	require.Equal(t, http.StatusOK, recSearch.Code, recSearch.Body.String())
	searchBody := html.UnescapeString(recSearch.Body.String())
	slateHTML, detailHTML, foundDetail := strings.Cut(searchBody, `id="pick-detail"`)
	require.True(t, foundDetail)
	assert.Contains(t, slateHTML, "CIN @ KC")
	assert.Contains(t, slateHTML, "MIA @ BUF")
	assert.Contains(t, detailHTML, "Josh Allen")
	assert.NotContains(t, detailHTML, "Nothing matches that search.")
}

func TestPickBoardAndDetailReturnCachedRowsWhileAsyncRefreshPublishes(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	clockNow := gameKickoff().Add(-1 * time.Hour)
	now := func() time.Time { return clockNow }

	// Seed cached spread and prop rows before the stale refresh runs.
	require.NoError(t, fixture.store.Tx(t.Context(), func(tx *db.Store) error {
		_, err := tx.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       new(-3.5),
				Price:      -110,
				FetchedAt:  clockNow.Add(-2 * time.Hour),
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       new(-3.5),
				Price:      -110,
				FetchedAt:  clockNow.Add(-2 * time.Hour),
			},
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(265.5),
				Price:      -115,
				FetchedAt:  clockNow.Add(-2 * time.Hour),
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(265.5),
				Price:      -115,
				FetchedAt:  clockNow.Add(-2 * time.Hour),
			},
		})
		return err
	}))

	event := odds.Event{
		ID:           "evt-async-1",
		HomeTeam:     game.HomeName,
		AwayTeam:     game.AwayName,
		CommenceTime: game.Kickoff,
	}
	lines := []odds.Line{
		{
			EventID:    event.ID,
			Book:       "draftkings",
			MarketType: odds.MarketSpread,
			Side:       odds.SideTeam,
			Team:       game.HomeName,
			Line:       new(-4.5),
			Price:      -110,
		},
		{
			EventID:    event.ID,
			Book:       "fanduel",
			MarketType: odds.MarketSpread,
			Side:       odds.SideTeam,
			Team:       game.HomeName,
			Line:       new(-4.5),
			Price:      -110,
		},
	}
	props := []odds.Prop{
		{
			EventID:    event.ID,
			Book:       "draftkings",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(275.5),
			Price:      -115,
		},
		{
			EventID:    event.ID,
			Book:       "fanduel",
			MarketType: odds.MarketPassYds,
			PlayerName: "Josh Allen",
			Side:       odds.SideOver,
			Line:       new(275.5),
			Price:      -115,
		},
	}
	linesStarted := make(chan struct{})
	linesRelease := make(chan struct{})
	propsStarted := make(chan struct{})
	propsRelease := make(chan struct{})
	var linesOnce, propsOnce sync.Once

	hub := &live.Hub{}
	slipCh, unsubSlip := hub.Subscribe(fmt.Sprintf("slip:%d", fixture.slip.ID))
	defer unsubSlip()
	weekCh, unsubWeek := hub.Subscribe(fmt.Sprintf("week:%d", fixture.slip.WeekID))
	defer unsubWeek()

	svc := refresh.New(refresh.Deps{
		Store: fixture.store,
		PrimaryOdds: &oddsync.MemoryProvider{
			EventsData: []odds.Event{event},
			Credits:    odds.Credits{Remaining: 800},
			OnLines: func(ctx context.Context) ([]odds.Line, odds.Credits, error) {
				linesOnce.Do(func() { close(linesStarted) })
				select {
				case <-linesRelease:
				case <-ctx.Done():
					return nil, odds.Credits{}, ctx.Err()
				}
				return lines, odds.Credits{Remaining: 397}, nil
			},
			OnProps: func(ctx context.Context, _ string) ([]odds.Prop, odds.Credits, error) {
				propsOnce.Do(func() { close(propsStarted) })
				select {
				case <-propsRelease:
				case <-ctx.Done():
					return nil, odds.Credits{}, ctx.Err()
				}
				return props, odds.Credits{Remaining: 797}, nil
			},
		},
		Publisher: hub,
		Now:       now,
		Logger:    zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, svc.Shutdown(context.Background()))
	})

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return fixture.user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: fixture.group.ID, Name: fixture.group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return fixture.group, true
		},
		Store:   fixture.store,
		Slips:   slips.New(fixture.store, hub, nil),
		Stream:  live.NewStream(hub, func(int64) bool { return false }),
		Refresh: svc,
		Now:     now,
	})

	// 1. pickBoard returns cached rows immediately while lines fetch is blocked.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "-3.5")

	<-linesStarted
	close(linesRelease)

	select {
	case <-slipCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slip board-updated signal after async lines refresh")
	}
	select {
	case <-weekCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for week board-updated signal after async lines refresh")
	}

	// 2. pickDetail returns cached props immediately while props fetch is blocked.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=passing", fixture.slip.ID, game.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "265.5")

	<-propsStarted
	close(propsRelease)

	select {
	case <-slipCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slip board-updated signal after async props refresh")
	}
	select {
	case <-weekCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for week board-updated signal after async props refresh")
	}

	// 3. Subsequent pickDetail sees the updated prop line persisted by the async refresh.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=passing", fixture.slip.ID, game.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "275.5")
}

func TestPickBoardCollapsesPlayerPropRowsAndSwapsAcrossLines(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	fetchedAt := gameKickoff().Add(-2 * time.Hour)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID: "mia-ollie",
			Team:      "MIA",
			FullName:  "Ollie Gordon II",
			NormName:  "ollie gordon",
			Position:  "RB",
		},
	}))
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "OVER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "UNDER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "hardrockbet", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II (MIA)", Side: "OVER", Line: new(73.5), Price: -115, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "hardrockbet", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II (MIA)", Side: "UNDER", Line: new(73.5), Price: -105, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "OVER", Line: new(75.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "UNDER", Line: new(75.5), Price: -110, FetchedAt: fetchedAt,
		},
	})
	require.NoError(t, err)

	detail := httptest.NewRecorder()
	fixture.handler.ServeHTTP(detail, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=rushing", fixture.slip.ID, game.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	body := html.UnescapeString(detail.Body.String())
	assert.Equal(t, 1, strings.Count(body, `class="pick-line-group"`),
		"all books and name spellings collapse into one pick-line-group row")
	assert.Contains(t, body, "Rushing Yards O/U")
	assert.Contains(t, body, "72.5")
	assert.Contains(t, body, ">O 72.5</span>", "the Over button carries the priced line")
	assert.Contains(t, body, ">U 72.5</span>", "the Under button carries the priced line")
	assert.Contains(t, body, `data-split-line-book="draftkings"`, "the name column names the other book's line")

	// Pick Over 72.5, then switch to Under 75.5 on the same player prop:
	// sameBoardLine treats them as the same line so HTMX refreshes only that row.
	createForm := url.Values{
		"quick":       {"1"},
		"game_id":     {game.ID},
		"market_type": {"RUSH_YDS"},
		"team":        {"MIA"},
		"player_name": {"Ollie Gordon"},
		"player_id":   {"mia-ollie"},
		"side":        {"OVER"},
		"line":        {"72.5"},
		"odds":        {"-110"},
	}
	createReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(createForm.Encode()),
	)
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createReq.Header.Set("Hx-Request", "true")
	createRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusOK, createRec.Code, createRec.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	swapForm := url.Values{
		"from":        {"board"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"RUSH_YDS"},
		"team":        {"MIA"},
		"player_name": {"Ollie Gordon II (MIA)"},
		"player_id":   {"mia-ollie"},
		"side":        {"UNDER"},
		"line":        {"75.5"},
		"odds":        {"-110"},
	}
	swapReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[0].ID),
		strings.NewReader(swapForm.Encode()),
	)
	swapReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	swapReq.Header.Set("Hx-Request", "true")
	swapRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(swapRec, swapReq)
	require.Equal(t, http.StatusOK, swapRec.Code, swapRec.Body.String())
	assert.Equal(t, "tray-updated", swapRec.Header().Get("Hx-Trigger"),
		"sameBoardLine should refresh only the prop's pair row, not trigger board-updated")
	swapBody := html.UnescapeString(swapRec.Body.String())
	assert.Contains(t, swapBody, `id="pick-line-`)
	assert.Contains(t, swapBody, "72.5")
	assert.Contains(t, swapBody, `title="Switch to Over 72.5"`)
	assert.Contains(t, swapBody, `aria-pressed="true"`)
	assert.Contains(t, swapBody, `hx-delete="/legs/`)
}

func newProdScalePickFixture(b *testing.B) (*slipFixture, string) {
	b.Helper()

	database, err := db.Open(filepath.Join(b.TempDir(), "parlay.db"))
	require.NoError(b, err)
	require.NoError(b, db.Migrate(b.Context(), database))

	store := db.NewStore(database)
	b.Cleanup(func() {
		_ = store.Close()
		_ = database.Close()
	})

	user, err := store.CreateUserWithIdentity(b.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(b, err)
	group, err := store.Create(b.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(b, err)
	week, err := store.UpsertWeek(b.Context(), 2026, 2, 9)
	require.NoError(b, err)
	slip, err := store.CreateSlip(
		b.Context(),
		group.ID,
		week.ID,
		nil,
		"Week 9",
		db.SlateScopeFullWeek,
		2,
		[]int64{user.ID},
	)
	require.NoError(b, err)

	kickoff := gameKickoff()
	const (
		numGames       = 14
		playersPerTeam = 75
		totalOdds      = 15500
	)

	teams := make([]string, numGames*2)
	for i := range teams {
		teams[i] = fmt.Sprintf("T%02d", i)
	}

	positions := []string{"QB", "RB", "WR", "TE", "K"}
	roster := make([]db.RosterPlayer, 0, len(teams)*playersPerTeam)
	for tIdx, team := range teams {
		for p := range playersPerTeam {
			id := strconv.Itoa(tIdx*100 + p + 1)
			fullName := fmt.Sprintf("Player %s %02d Jr.", team, p)
			roster = append(roster, db.RosterPlayer{
				AthleteID:   id,
				Team:        team,
				FullName:    fullName,
				NormName:    db.NormalizePlayerName(fullName),
				Position:    positions[p%len(positions)],
				HeadshotURL: "https://a.espncdn.com/" + id + ".png",
				UpdatedAt:   kickoff,
			})
		}
	}
	require.NoError(b, store.UpsertRosterPlayers(b.Context(), roster))

	fetchedAt := kickoff.Add(-2 * time.Hour)
	books := []string{"draftkings", "fanduel"}
	markets := []string{"PASS_YDS", "RUSH_YDS", "REC_YDS", "RECEPTIONS", "ANYTIME_TD", "PASS_TDS"}
	perGame := totalOdds / numGames
	remainder := totalOdds % numGames

	var firstGameID string
	for i := range numGames {
		away := teams[i*2]
		home := teams[i*2+1]
		game, err := store.UpsertGame(b.Context(), db.Game{
			ID:         fmt.Sprintf("40167%04d", i),
			WeekID:     week.ID,
			HomeTeam:   home,
			AwayTeam:   away,
			HomeName:   "Home " + home,
			AwayName:   "Away " + away,
			HomeESPNID: strconv.Itoa(i*2 + 2),
			AwayESPNID: strconv.Itoa(i*2 + 1),
			Kickoff:    kickoff.Add(time.Duration(i%3) * 3 * time.Hour),
			Status:     db.GameScheduled,
			VenueID:    new("1"),
			VenueName:  new("A stadium"),
			UpdatedAt:  kickoff,
		})
		require.NoError(b, err)
		if i == 0 {
			firstGameID = game.ID
		}

		want := perGame
		if i < remainder {
			want++
		}
		gameOdds := make([]db.Odds, 0, want)
		for _, book := range books {
			gameOdds = append(gameOdds,
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "ML", Team: away,
					Side: "TEAM", Price: 120, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "ML", Team: home,
					Side: "TEAM", Price: -140, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "SPREAD", Team: away,
					Side: "TEAM", Line: new(2.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "SPREAD", Team: home,
					Side: "TEAM", Line: new(-2.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "TOTAL", Team: "",
					Side: "OVER", Line: new(45.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "TOTAL", Team: "",
					Side: "UNDER", Line: new(45.5), Price: -110, FetchedAt: fetchedAt,
				},
			)
		}
	fillGameOdds:
		for p := range playersPerTeam {
			team := away
			if p%2 == 1 {
				team = home
			}
			player := fmt.Sprintf("Player %s %02d Jr.", team, p)
			for _, market := range markets {
				for _, book := range books {
					if market == "ANYTIME_TD" {
						gameOdds = append(gameOdds, db.Odds{
							GameID: game.ID, Book: book, MarketType: market, Team: team,
							PlayerName: player, Side: "YES", Price: 150, FetchedAt: fetchedAt,
						})
					} else {
						line := new(45.5)
						gameOdds = append(gameOdds,
							db.Odds{
								GameID: game.ID, Book: book, MarketType: market, Team: team,
								PlayerName: player, Side: "OVER", Line: line, Price: -110, FetchedAt: fetchedAt,
							},
							db.Odds{
								GameID: game.ID, Book: book, MarketType: market, Team: team,
								PlayerName: player, Side: "UNDER", Line: line, Price: -110, FetchedAt: fetchedAt,
							},
						)
					}
					if len(gameOdds) >= want {
						gameOdds = gameOdds[:want]
						break fillGameOdds
					}
				}
			}
		}
		_, err = store.UpsertOdds(b.Context(), gameOdds)
		require.NoError(b, err)
	}

	hub := &live.Hub{}
	handler := newProdScaleHandler(b, store, hub, user, group, []webui.GroupOption{
		{ID: group.ID, Name: group.Name, Current: true},
	}, kickoff)

	return &slipFixture{
		handler: handler,
		store:   store,
		hub:     hub,
		user:    user,
		group:   group,
		week:    week,
		slip:    slip,
	}, firstGameID
}

// newProdScaleHandler builds the full app handler over a prod-scale store with
// group as the active group and groups as the user's switcher list.
func newProdScaleHandler(
	b *testing.B,
	store *db.Store,
	hub *live.Hub,
	user db.User,
	group db.Group,
	groups []webui.GroupOption,
	kickoff time.Time,
) http.Handler {
	b.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(b, err)

	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return groups
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:  store,
		Slips:  slips.New(store, hub, nil),
		Stream: live.NewStream(hub, func(int64) bool { return false }),
		Now:    func() time.Time { return kickoff.Add(-24 * time.Hour) },
	})
}

// newProdScaleGroupFixture extends the prod-scale pick fixture so the group
// routes do real work: a second group keeps "/" on the group list instead of
// the single-group redirect, one current-slip leg makes the group overview load
// weekly odds, and five graded slips in earlier weeks exercise the recent-slip
// and group-record queries without adding current-week spotlights.
func newProdScaleGroupFixture(b *testing.B) (*slipFixture, string) {
	b.Helper()

	fixture, gameID := newProdScalePickFixture(b)
	ctx := b.Context()

	other, err := fixture.store.Create(ctx, fixture.user.ID, "Lake House")
	require.NoError(b, err)

	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(gameID),
		MarketType: "SPREAD",
		Selection:  "T00 +2.5",
		Team:       new("T00"),
		Side:       new("TEAM"),
		Line:       new(2.5),
		Odds:       -110,
	})
	require.NoError(b, err)

	for i := range 5 {
		prior, err := fixture.store.UpsertWeek(ctx, 2026, 2, 8-i)
		require.NoError(b, err)
		slip, err := fixture.store.CreateSlip(
			ctx,
			fixture.group.ID,
			prior.ID,
			nil,
			fmt.Sprintf("Week %d", 8-i),
			db.SlateScopeFullWeek,
			2,
			[]int64{fixture.user.ID},
		)
		require.NoError(b, err)
		for j, result := range []parlay.Result{parlay.Won, parlay.Won, parlay.Lost} {
			leg, err := fixture.store.CreateLeg(ctx, db.Leg{
				SlipID:     slip.ID,
				UserID:     fixture.user.ID,
				MarketType: "SPREAD",
				Selection:  fmt.Sprintf("T%02d -1.5", j),
				Team:       new(fmt.Sprintf("T%02d", j)),
				Side:       new("TEAM"),
				Line:       new(-1.5),
				Odds:       -110,
			})
			require.NoError(b, err)
			require.NoError(b, fixture.store.SetLegResult(ctx, leg.ID, result, "manual"))
		}
		slipResult := parlay.Lost
		if i%2 == 0 {
			slipResult = parlay.Won
		}
		require.NoError(b, fixture.store.SetSlipGrade(ctx, slip.ID, slipResult, db.SlipGraded))
	}

	groups := []webui.GroupOption{
		{ID: fixture.group.ID, Name: fixture.group.Name, Current: true},
		{ID: other.ID, Name: other.Name},
	}
	fixture.handler = newProdScaleHandler(
		b, fixture.store, fixture.hub, fixture.user, fixture.group, groups, gameKickoff(),
	)
	return fixture, gameID
}

func benchmarkPickRequest(b *testing.B, fixture *slipFixture, target string) {
	b.Helper()

	b.ReportAllocs()
	for b.Loop() {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(b.Context(), http.MethodGet, target, nil)
		fixture.handler.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK {
			b.Fatalf("GET %s: status %d: %s", target, recorder.Code, recorder.Body.String())
		}
	}
}

func BenchmarkPickBoard(b *testing.B) {
	fixture, _ := newProdScalePickFixture(b)
	benchmarkPickRequest(b, fixture, fmt.Sprintf("/slips/%d/pick", fixture.slip.ID))
}

func BenchmarkPickDetail(b *testing.B) {
	fixture, gameID := newProdScalePickFixture(b)
	benchmarkPickRequest(b, fixture, fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, gameID))
}

func BenchmarkPickSlate(b *testing.B) {
	fixture, _ := newProdScalePickFixture(b)
	benchmarkPickRequest(b, fixture, fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID))
}

func BenchmarkPickResultsGameTap(b *testing.B) {
	fixture, gameID := newProdScalePickFixture(b)
	benchmarkPickRequest(b, fixture, fmt.Sprintf("/slips/%d/pick/results?game=%s", fixture.slip.ID, gameID))
}

func BenchmarkHome(b *testing.B) {
	fixture, _ := newProdScaleGroupFixture(b)
	benchmarkPickRequest(b, fixture, "/")
}

func BenchmarkGroupWeek(b *testing.B) {
	fixture, _ := newProdScaleGroupFixture(b)
	benchmarkPickRequest(b, fixture, fmt.Sprintf("/groups/%d/week", fixture.group.ID))
}

func TestPickBoardDeleteAndSwapStayBoundWhenLineMoves(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := gameKickoff()
	game := addGame(t, fixture, kickoff)
	fetchedAt := kickoff.Add(-2 * time.Hour)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "OVER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "OVER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "UNDER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon", Side: "UNDER", Line: new(72.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "OVER", Line: new(47.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
			Side: "OVER", Line: new(47.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetchedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
			Side: "UNDER", Line: new(47.5), Price: -110, FetchedAt: fetchedAt,
		},
	})
	require.NoError(t, err)

	// Pick Ollie Gordon OVER 72.5 and Game TOTAL OVER 47.5.
	for _, form := range []url.Values{
		{
			"quick": {"1"}, "game_id": {game.ID}, "market_type": {"RUSH_YDS"},
			"team": {"MIA"}, "player_name": {"Ollie Gordon"}, "side": {"OVER"},
			"line": {"72.5"}, "odds": {"-110"},
		},
		{
			"quick": {"1"}, "game_id": {game.ID}, "market_type": {"TOTAL"},
			"side": {"OVER"}, "line": {"47.5"}, "odds": {"-110"},
		},
	} {
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Hx-Request", "true")
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
	propLeg := legs[0]
	totalLeg := legs[1]

	// Move both lines and rename Ollie Gordon -> Ollie Gordon II.
	movedAt := kickoff.Add(-time.Hour)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "OVER", Line: new(73.5), Price: -115, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "OVER", Line: new(73.5), Price: -115, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "UNDER", Line: new(73.5), Price: -105, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS", Team: "MIA",
			PlayerName: "Ollie Gordon II", Side: "UNDER", Line: new(73.5), Price: -105, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "OVER", Line: new(48.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
			Side: "OVER", Line: new(48.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "UNDER", Line: new(48.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL",
			Side: "UNDER", Line: new(48.5), Price: -110, FetchedAt: movedAt,
		},
	})
	require.NoError(t, err)

	// Deleting the prop leg from the board still locates its LineGroup via board.LineGroupForLeg.
	delReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodDelete, fmt.Sprintf("/legs/%d?from=board", propLeg.ID), nil,
	)
	delReq.Header.Set("Hx-Request", "true")
	delRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code, delRec.Body.String())
	delBody := html.UnescapeString(delRec.Body.String())
	assert.Contains(t, delBody, `class="pick-line-group"`)
	assert.Contains(t, delBody, "73.5")
	assert.Contains(t, delBody, `hx-post="/slips/`)

	// Switching TOTAL OVER 47.5 to TOTAL UNDER 48.5 refreshes only the row (sameBoardLine).
	swapForm := url.Values{
		"from":        {"board"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"UNDER"},
		"line":        {"48.5"},
		"odds":        {"-110"},
	}
	swapReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPut, fmt.Sprintf("/legs/%d", totalLeg.ID), strings.NewReader(swapForm.Encode()),
	)
	swapReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	swapReq.Header.Set("Hx-Request", "true")
	swapRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(swapRec, swapReq)
	require.Equal(t, http.StatusOK, swapRec.Code, swapRec.Body.String())
	assert.Equal(t, "tray-updated", swapRec.Header().Get("Hx-Trigger"))
	swapBody := html.UnescapeString(swapRec.Body.String())
	assert.Contains(t, swapBody, "48.5")
	assert.Contains(t, swapBody, `aria-pressed="true"`)
}

func TestPickBoardAndTrayShowDriftAndSyncLine(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	sam, err := fixture.store.CreateUserWithIdentity(t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	fixture.as(sam)
	voteForm := url.Values{"value": {"1"}}
	voteReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, fmt.Sprintf("/legs/%d/vote", leg.ID), strings.NewReader(voteForm.Encode()),
	)
	voteReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	voteRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(voteRec, voteReq)
	require.Equal(t, http.StatusOK, voteRec.Code, voteRec.Body.String())
	fixture.as(fixture.user)

	// Market moves from 245.5 (-110) to 252.5 (-115).
	movedAt := game.Kickoff.Add(-time.Hour)
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(252.5), Price: -115, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(252.5), Price: -115, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(252.5), Price: -105, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(252.5), Price: -105, FetchedAt: movedAt,
		},
	})
	require.NoError(t, err)

	// Board detail shows the shared movement badge with both Hit chances and
	// the one-tap Sync line form.
	detailBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=passing").Body.String())
	assert.Contains(t, detailBody, `data-line-movement="unfavorable"`)
	assert.Contains(t, detailBody, `data-movement-perspective="unplaced"`)
	assert.Contains(t, detailBody, "Worse now · 252.5")
	assert.Contains(t, detailBody, "Saved:")
	assert.Contains(t, detailBody, "Over 245.5")
	assert.Contains(t, detailBody, "Now:")
	assert.Contains(t, detailBody, "Over 252.5")
	assert.Contains(t, detailBody, "52% implied")
	assert.Contains(t, detailBody, "53% implied")
	assert.Contains(t, detailBody, fmt.Sprintf(`hx-put="/legs/%d"`, leg.ID))
	assert.Contains(t, detailBody, "Sync line")

	// Tray also shows the shared movement badge and one-tap Sync line form.
	trayReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil,
	)
	trayRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(trayRec, trayReq)
	require.Equal(t, http.StatusOK, trayRec.Code)
	trayBody := html.UnescapeString(trayRec.Body.String())
	traySummary, trayDetail := legRowParts(t, trayBody, leg.ID)
	assert.NotContains(t, traySummary, "Sync line", "the row summary never holds the Sync line action")
	assert.Contains(t, trayDetail, `data-line-movement="unfavorable"`)
	assert.Contains(t, trayDetail, `data-movement-perspective="unplaced"`)
	assert.Contains(t, trayDetail, "Worse now · 252.5")
	assert.Contains(t, trayDetail, "52% implied")
	assert.Contains(t, trayDetail, "53% implied")
	assert.Contains(t, trayDetail, "Sync line")

	// Tapping Sync line from the board updates the leg and clears the drift notice.
	syncForm := url.Values{
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"252.5"},
		"odds":        {"-115"},
	}
	syncReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPut, fmt.Sprintf("/legs/%d", leg.ID), strings.NewReader(syncForm.Encode()),
	)
	syncReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	syncReq.Header.Set("Hx-Request", "true")
	syncRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(syncRec, syncReq)
	require.Equal(t, http.StatusOK, syncRec.Code, syncRec.Body.String())
	assert.Equal(t, "tray-updated", syncRec.Header().Get("Hx-Trigger"))
	syncBody := html.UnescapeString(syncRec.Body.String())
	assert.Contains(t, syncBody, "252.5")
	assert.Contains(t, syncBody, `aria-pressed="true"`)
	assert.NotContains(t, syncBody, "Sync line")
	assert.NotContains(t, syncBody, `data-movement-perspective="unplaced"`)

	// Stored leg updated and Sam's vote is preserved.
	updatedLeg, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, updatedLeg.Line)
	assert.InDelta(t, 252.5, *updatedLeg.Line, 0.001)
	assert.Equal(t, -115, updatedLeg.Odds)
	assert.Equal(t, "Josh Allen Over 252.5 Pass Yds", updatedLeg.Selection)

	votes, err := fixture.store.VotesForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, votes, 1, "syncing a moved line preserves votes")
	assert.Equal(t, 1, votes[0].Value)
}

func TestPickBoardHidesNeutralMovementAndResearchShowsIt(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	movedAt := game.Kickoff.Add(-time.Hour)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL", Side: "OVER",
			Line: new(49.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL", Side: "OVER",
			Line: new(49.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL", Side: "UNDER",
			Line: new(49.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "TOTAL", Side: "UNDER",
			Line: new(49.5), Price: -110, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -180, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -175, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "MIA",
			Side: "TEAM", Price: 155, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA",
			Side: "TEAM", Price: 150, FetchedAt: movedAt,
		},
	})
	require.NoError(t, err)

	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=lines").Body.String())
	// Board rows stay clean: no neutral Opened -> Now movement pills on headers or unpicked options.
	assert.NotContains(t, body, `data-movement-perspective="market"`)
	assert.NotContains(t, body, "Opened 48.5 → 49.5")
	assert.NotContains(t, body, "Opened 59% → 64%")

	// Inline research preview drawer shows the neutral movement for the bet.
	previewURL := "/build/bet/preview?game_id=" + game.ID + "&market=TOTAL&side=OVER&line=49.5"
	previewRec := httptest.NewRecorder()
	previewReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, previewURL, nil)
	fixture.handler.ServeHTTP(previewRec, previewReq)
	require.Equal(t, http.StatusOK, previewRec.Code, previewRec.Body.String())
	previewBody := html.UnescapeString(previewRec.Body.String())
	assert.Contains(t, previewBody, `data-line-movement="neutral"`)
	assert.Contains(t, previewBody, `data-movement-perspective="market"`)
	assert.Contains(t, previewBody, "Opened 48.5 → 49.5")
	assert.Contains(t, previewBody, "First seen:")

	// Full research bet page shows the neutral movement with prices paired to Hit chances.
	researchURL := "/build/bet?game_id=" + game.ID + "&market=ML&team=BUF&side=TEAM"
	researchRec := httptest.NewRecorder()
	researchReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, researchURL, nil)
	fixture.handler.ServeHTTP(researchRec, researchReq)
	require.Equal(t, http.StatusOK, researchRec.Code, researchRec.Body.String())
	researchBody := html.UnescapeString(researchRec.Body.String())
	assert.Contains(t, researchBody, `data-line-movement="neutral"`)
	assert.Contains(t, researchBody, `data-movement-perspective="market"`)
	assert.Contains(t, researchBody, "Opened 59% → 64%")
	assert.Contains(t, researchBody, "59% implied")
	assert.Contains(t, researchBody, "64% implied")
}

func TestPickTraySyncLineRefreshesTrayAndBoard(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})

	movedAt := game.Kickoff.Add(-time.Hour)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(252.5), Price: -115, FetchedAt: movedAt,
		},
	})
	require.NoError(t, err)

	syncForm := url.Values{
		"from":        {"tray"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"252.5"},
		"odds":        {"-115"},
	}
	syncReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodPut, fmt.Sprintf("/legs/%d", leg.ID), strings.NewReader(syncForm.Encode()),
	)
	syncReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	syncReq.Header.Set("Hx-Request", "true")
	syncRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(syncRec, syncReq)
	require.Equal(t, http.StatusOK, syncRec.Code, syncRec.Body.String())
	assert.Equal(t, "tray-updated, board-updated", syncRec.Header().Get("Hx-Trigger"))
	syncBody := html.UnescapeString(syncRec.Body.String())
	assert.Contains(t, visibleText(syncBody), "Josh Allen Over 252.5 Pass Yds")
	assert.Contains(t, syncBody, "-115")
	assert.NotContains(t, syncBody, "Sync line")
}

func TestPickBoardRoleBumpFromRosterInjury(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	now := gameKickoff().Add(-2 * time.Hour)
	injuries := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Out",
					"athlete": {"id": "999", "fullName": "Curtis Samuel", "position": {"abbreviation": "WR"}},
					"details": {"type": "Foot"}
				}
			]
		}
	]`
	game := addGame(t, fixture, gameKickoff())
	game.InjuriesJSON = &injuries
	_, err := fixture.store.UpsertGame(t.Context(), game)
	require.NoError(t, err)

	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "te-knox", FullName: "Dawson Knox", Team: "BUF", Position: "TE", UpdatedAt: now},
		{
			AthleteID: "te-kincaid", FullName: "Dalton Kincaid", Team: "BUF", Position: "TE",
			InjuryStatus: "Out", InjuryDate: "2026-11-20T17:00Z", UpdatedAt: now,
		},
	}))

	_, err = fixture.store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 1, Team: "BUF", OffPassEPA: 0.10, UpdatedAt: now},
		{Season: 2026, SeasonType: 2, WeekNum: 1, Team: "MIA", OffPassEPA: 0.05, UpdatedAt: now},
	})
	require.NoError(t, err)
	_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 1, ESPNID: "te-knox", Team: "BUF", OffensePct: 0.40, UpdatedAt: now},
		{Season: 2026, SeasonType: 2, WeekNum: 2, ESPNID: "te-knox", Team: "BUF", OffensePct: 0.40, UpdatedAt: now},
		{Season: 2026, SeasonType: 2, WeekNum: 3, ESPNID: "te-knox", Team: "BUF", OffensePct: 0.80, UpdatedAt: now},
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))

	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Dawson Knox", Side: "OVER", Line: new(21.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Dawson Knox", Side: "OVER", Line: new(21.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Dawson Knox", Side: "UNDER", Line: new(21.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Dawson Knox", Side: "UNDER", Line: new(21.5), Price: -110, FetchedAt: now,
		},
	})
	require.NoError(t, err)

	handler := pickHandlerWithRefresher(
		t, fixture, fixture.user, &pickTestRefresher{}, func() time.Time { return now },
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=receiving", fixture.slip.ID, game.ID),
		nil,
	)
	req.Header.Set("Hx-Request", "true")
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Dawson Knox")
	assert.NotContains(t, body, "Role bump")
}

func TestPickBoardShowsGameShelfAndNoCardPriceHooks(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	game2 := addSecondGame(t, fixture)
	seedAGradeBoardForHubTest(t, fixture, game1)
	addGameOdds(t, fixture.store, game1.ID)
	addGameOdds(t, fixture.store, game2.ID)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// The open detail keeps the Game shelf instead of the retired highlight
	// strips, and no slate card carries the removed price-tag hooks.
	boardResp := get(fmt.Sprintf("/slips/%d/pick?game=%s", fixture.slip.ID, game1.ID))
	require.Equal(t, http.StatusOK, boardResp.Code)
	boardBody := boardResp.Body.String()
	assert.NotContains(t, boardBody, "data-game-grade-distribution")
	assert.NotContains(t, boardBody, "data-game-good-price-count")
	assert.NotContains(t, boardBody, "data-game-top-players")
	assert.Contains(t, boardBody, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, boardBody, `data-featured-card="best-fit"`)
	assert.NotContains(t, boardBody, "Cleanest builds in this game")
	assert.NotContains(t, boardBody, "data-highlight-parlay")
	assert.NotContains(t, boardBody, "data-quick-picks")

	// The slate partial carries the Week shelf and none of the removed hooks.
	slateResp := get(fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID))
	require.Equal(t, http.StatusOK, slateResp.Code)
	slateBody := slateResp.Body.String()
	assert.NotContains(t, slateBody, "data-game-grade-distribution")
	assert.NotContains(t, slateBody, "data-game-good-price-count")
	assert.NotContains(t, slateBody, "data-game-top-players")
	assert.Contains(t, slateBody, `data-featured-shelf="quick_picks"`)

	// Detail partial for game1 mounts the Game shelf at the top of #pick-detail.
	detail1 := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game1.ID))
	require.Equal(t, http.StatusOK, detail1.Code)
	assert.Contains(t, detail1.Body.String(), `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, detail1.Body.String(), "Best fits in this game")
	assert.NotContains(t, detail1.Body.String(), "data-highlights-wrap")

	detail2 := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game2.ID))
	require.Equal(t, http.StatusOK, detail2.Code)
	assert.NotContains(t, detail2.Body.String(), "Cleanest builds in this game")
	assert.NotContains(t, detail2.Body.String(), "data-highlight-leg")
	assert.NotContains(t, detail2.Body.String(), "data-highlights-wrap")

	// Single-leg one-tap "+ Add" with from=pick returns #pick-body and leaves 1 slot open,
	// disabling the 2-leg bulk button with "Needs 2 open slots".
	addOne := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"from":        {"pick"},
		"game":        {game1.ID},
		"game_id":     {game1.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"p-allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-105"},
	})
	require.Equal(t, http.StatusOK, addOne.Code, addOne.Body.String())
	assert.Contains(t, addOne.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, addOne.Body.String(), `id="pick-body"`)
	// The Game shelf returns after + Add without the retired highlight strip.
	assert.Contains(t, addOne.Body.String(), `data-featured-shelf="game_best_fits"`)
	assert.NotContains(t, addOne.Body.String(), "data-highlight-leg")

	// Batch add on a fresh 2-slot slip fills both slots and hides the strip.
	fixture2 := newSlipFixture(t, 2)
	game1b := addGame(t, fixture2, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture2, game1b)

	batchResp := postForm(t, fixture2.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture2.slip.ID), url.Values{
		"from":                 {"pick"},
		"game":                 {game1b.ID},
		"legs[0][game_id]":     {game1b.ID},
		"legs[0][market_type]": {"PASS_YDS"},
		"legs[0][team]":        {"BUF"},
		"legs[0][player_name]": {"Josh Allen"},
		"legs[0][player_id]":   {"josh-allen"},
		"legs[0][side]":        {"OVER"},
		"legs[0][line]":        {"265.5"},
		"legs[0][odds]":        {"-115"},
		"legs[1][game_id]":     {game1b.ID},
		"legs[1][market_type]": {"RUSH_YDS"},
		"legs[1][team]":        {"BUF"},
		"legs[1][player_name]": {"James Cook"},
		"legs[1][player_id]":   {"james-cook"},
		"legs[1][side]":        {"OVER"},
		"legs[1][line]":        {"65.5"},
		"legs[1][odds]":        {"-115"},
	})
	require.Equal(t, http.StatusOK, batchResp.Code, batchResp.Body.String())
	assert.Contains(t, batchResp.Body.String(), `id="pick-body"`)
	assert.NotContains(t, batchResp.Body.String(), "Cleanest builds in this game")
}

func TestPickDetailHighlightsUseOpenSlipLegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	game2 := addSecondGameAt(
		t, fixture, "401772098", "MIA", "BUF", "Miami Dolphins", "Buffalo Bills", gameKickoff().Add(24*time.Hour),
	)
	seedAGradeBoardForHubTest(t, fixture, game1)
	seedAGradeBoardForHubTest(t, fixture, game2)

	addOne := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"from":        {"pick"},
		"game":        {game1.ID},
		"game_id":     {game1.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"p-allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-105"},
	})
	require.Equal(t, http.StatusOK, addOne.Code, addOne.Body.String())

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// Game detail keeps the Game shelf filtered to each open game instead of
	// the retired highlight strip.
	detail2 := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game2.ID))
	require.Equal(t, http.StatusOK, detail2.Code)
	assert.Contains(t, detail2.Body.String(), `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, detail2.Body.String(), "Best fits in this game")
	assert.NotContains(t, detail2.Body.String(), "data-highlight-leg")
	assert.NotContains(t, detail2.Body.String(), "Cleanest builds in this game")

	// Game1 drops the leg already on the slip; James Cook Over stays as a fit
	// because pass_vs_rush is Yellow, not Red.
	detail1 := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game1.ID))
	require.Equal(t, http.StatusOK, detail1.Code)
	assert.Contains(t, detail1.Body.String(), `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, detail1.Body.String(), `data-featured-card="best-fit"`)
	assert.Contains(t, detail1.Body.String(), "James Cook Over 65.5 Rush Yds")
	assert.NotContains(t, detail1.Body.String(), "Josh Allen Over 245.5 Pass Yds")
}

func TestPickBoardTrayAndDockRenderImpliedChances(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	updated, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	fixture.as(updated)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// Empty dock omits combined implied chance.
	emptyDock := get(fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID))
	require.Equal(t, http.StatusOK, emptyDock.Code)
	assert.Contains(t, emptyDock.Body.String(), "No picks yet")
	assert.NotContains(t, emptyDock.Body.String(), "Implied chance from combined odds")

	// Unpicked detail omits per-leg implied chances and "tap to add" copy on ticket cells.
	detailBefore := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, detailBefore.Code)
	detailBeforeBody := detailBefore.Body.String()
	assert.Contains(t, detailBeforeBody, `data-leg-review`)
	assert.Contains(t, detailBeforeBody, `data-chance-pill="`)
	assert.Contains(t, detailBeforeBody, `data-featured-shelf="game_best_fits"`)
	assert.NotContains(t, detailBeforeBody, "tap to add")
	linesIdx := strings.Index(detailBeforeBody, `class="pick-line-group"`)
	require.Greater(t, linesIdx, -1)
	assert.Contains(t, detailBeforeBody[linesIdx:], `data-split-line`)
	assert.NotContains(t, detailBeforeBody[linesIdx:], "% implied", "two-way split lines show de-vigged % without vig")

	// Adding one side of a pair row renders picked state on it and switch on the other.
	addML := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-150"},
	})
	require.Equal(t, http.StatusOK, addML.Code, addML.Body.String())
	pairBody := addML.Body.String()
	assert.Contains(t, pairBody, `aria-pressed="true"`)
	assert.Contains(t, pairBody, `title="Switch to MIA ML"`)
	assert.NotContains(t, pairBody, "implied")

	// Add a second leg (-110 -> 52%) to reach the 2-leg limit.
	addTotal := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, addTotal.Code, addTotal.Body.String())

	// At the limit, unpicked options show swap button without per-leg implied text.
	detailAtLimit := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, detailAtLimit.Code)
	atLimitBody := detailAtLimit.Body.String()
	assert.Contains(t, atLimitBody, `title="Swap into slip"`)
	atLimitLinesIdx := strings.Index(atLimitBody, `class="pick-line-group"`)
	require.Greater(t, atLimitLinesIdx, -1)
	assert.Contains(t, atLimitBody[atLimitLinesIdx:], `data-split-line`)
	assert.NotContains(t, atLimitBody[atLimitLinesIdx:], "% implied")

	// Tray leg rows render the summary chance badge without duplicating review pills in the detail.
	trayResp := get(fmt.Sprintf("/slips/%d/tray", fixture.slip.ID))
	require.Equal(t, http.StatusOK, trayResp.Code)
	trayBody := html.UnescapeString(trayResp.Body.String())
	assert.Contains(t, trayBody, "ui-ticket-rows")
	assert.Contains(t, trayBody, "ui-ticket-row")
	assert.Contains(t, trayBody, "data-leg-row")
	assert.Contains(t, trayBody, `ui-badge--pill chance-`)
	assert.Contains(t, trayBody, "58%")
	assert.Contains(t, trayBody, "50%")
	trayRowsIdx := strings.Index(trayBody, `class="ui-ticket-rows"`)
	require.Greater(t, trayRowsIdx, -1)
	assert.NotContains(
		t,
		trayBody[trayRowsIdx:],
		"% implied",
		"the tray split line shows de-vigged per-book chances without vig",
	)

	// Dock renders the combined fair chance from both legs: (-150 * -110 = 3.18x, 29% fair).
	dockResp := get(fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID))
	require.Equal(t, http.StatusOK, dockResp.Code)
	dockBody := dockResp.Body.String()
	assert.Contains(t, dockBody, "2 legs picked")
	assert.Contains(t, dockBody, "29%")
	assert.Contains(t, dockBody, "$10 profits $21.82")
}

func TestPickBoardGameCardsCondenseLinesWeatherAndProps(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	outdoor := addGame(t, fixture, gameKickoff())
	_, err := fixture.store.SetGameWeather(t.Context(), outdoor.ID, 42, 18, 28, 0, time.Now())
	require.NoError(t, err)
	addGameOdds(t, fixture.store, outdoor.ID)
	seedAGradeBoardForHubTest(t, fixture, outdoor)

	indoor, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "401772099",
		WeekID:   fixture.week.ID,
		HomeTeam: "NO",
		AwayTeam: "CLE",
		HomeName: "New Orleans Saints",
		AwayName: "Cleveland Browns",
		Kickoff:  gameKickoff().Add(time.Hour),
		Status:   db.GameScheduled,
		Indoor:   true,
	})
	require.NoError(t, err)
	addGameOdds(t, fixture.store, indoor.ID)
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fixture.as(fdUser)

	body := html.UnescapeString(pickBoard(t, fixture, "").Body.String())
	card := cardAnchorContaining(t, body, "MIA @ BUF")
	region := cardRegionContaining(t, body, "MIA @ BUF")

	// The card leads with lines, kickoff, and weather only: no stadium name,
	// moneyline, prices in parentheses, or price-chance markup.
	assert.Contains(t, visibleText(card), "BUF FD -3.5 DK -3")
	assert.NotContains(
		t,
		visibleText(card),
		"BUF -3.5 FD -3.5",
		"avoid duplicating the favored spread next to the split badge",
	)
	assert.NotContains(t, card, "MIA +3.5")
	assert.Contains(t, card, "O/U 48.5")
	assert.Contains(t, visibleText(card), outdoor.Kickoff.In(tz.Eastern).Format("Mon"))
	assert.NotContains(t, card, "Highmark Stadium", "slate cards omit the stadium name to stay clean and focused")
	assert.Contains(t, card, "💨 42°F · 18 mph")
	assert.Contains(t, region, "4 props")
	assert.NotContains(t, card, "Moneyline")
	assert.NotContains(t, card, "+125 / -145")
	assert.NotContains(t, card, "-145")
	assert.NotContains(t, card, "+125")
	assert.NotRegexp(t, `\([+-]?\d+\)`, visibleText(card),
		"the card shows lines as numbers with no price in parentheses")
	assert.NotContains(t, card, "data-price-chance")
	assert.NotContains(t, card, "data-game-grade-distribution")
	assert.NotContains(t, card, "data-game-good-price-count")
	assert.NotContains(t, card, "data-game-top-players")

	// The indoor game keeps its dome badge and has no grade or top-props rows.
	indoorCard := cardAnchorContaining(t, body, "CLE @ NO")
	assert.Contains(t, indoorCard, "🏟️ Dome")
	assert.NotContains(t, indoorCard, "data-game-grade-distribution")
	assert.NotContains(t, indoorCard, "Top props:")
}

func TestPickGameCardsShowSignalCountsAndLinkToTheGameSignals(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, other := seedSignalBoard(t, fixture)
	window := signalsTestWindow(game.Kickoff)
	query := fmt.Sprintf("win=%s&risk=longshot&bp=25&game=%s", window, other.ID)

	body := html.UnescapeString(pickBoard(t, fixture, query).Body.String())
	gameCard := cardRegionContaining(t, body, "MIA @ BUF")
	otherCard := cardRegionContaining(t, body, "CIN @ CLE")

	evChip := anchorContaining(t, gameCard, `data-game-signal-chip="ev"`)
	assert.Equal(t, "+EV 1", visibleText(evChip))
	assert.Contains(t, evChip, fmt.Sprintf(`href="/slips/%d/pick/signals?`, fixture.slip.ID))
	assert.Contains(t, evChip, "sig=ev")
	assert.Contains(t, evChip, "gm="+game.ID, "the chip opens Signals with this card's game selected")
	assert.Contains(t, evChip, "win="+window, "the chip keeps the board's active window")
	assert.Contains(t, evChip, "risk=longshot", "the chip keeps the board's risk mode")
	assert.Contains(t, evChip, "bp=25", "the chip keeps the board's boost state")
	assert.Contains(t, evChip, `aria-label="1 +EV in MIA @ BUF, see why"`)
	assert.NotContains(t, evChip, "hx-get", "card signal chips are plain links to the Signals screen")

	statsChip := anchorContaining(t, gameCard, `data-game-signal-chip="promising"`)
	assert.Equal(t, "Promising Picks 1", visibleText(statsChip))
	assert.Contains(t, statsChip, "sig=promising")
	assert.Contains(t, statsChip, "gm="+game.ID)
	assert.Contains(t, statsChip, "win="+window)
	assert.Contains(t, statsChip, "bp=25")
	assert.NotContains(t, statsChip, "hx-get")

	// Good Price is a price call, so a non-zero count never renders on a card.
	assert.NotContains(t, body, `data-game-signal-chip="good_price"`)
	assert.NotContains(t, gameCard, `data-game-signal-chip="good_price"`)

	// A game with no signal rows renders no signal footer.
	assert.NotContains(t, otherCard, "data-game-signals")
	assert.NotContains(t, otherCard, "data-game-signal-chip")

	// Each card count matches the Signals list total for that game and signal.
	for _, signal := range []string{"ev", "promising"} {
		chip := anchorContaining(t, gameCard, `data-game-signal-chip="`+signal+`"`)
		chipText := visibleText(chip)
		chipCount := chipText[strings.LastIndex(chipText, " ")+1:]
		params := url.Values{
			"sig": {signal},
			"gm":  {game.ID},
			"win": {window},
			"n":   {"1000"},
		}
		listBody := html.UnescapeString(signalsGet(
			t, fixture.handler, fixture.slip.ID, "/list", params.Encode(),
		).Body.String())
		assert.Equal(t, chipCount, strconv.Itoa(strings.Count(listBody, "data-signal-row")),
			"card count equals the Signals list total for %s", signal)
	}

	// A signal chip never nests inside the game card anchor.
	gameAnchor := cardAnchorContaining(t, body, "MIA @ BUF")
	assert.Equal(t, 1, strings.Count(gameAnchor, "<a"),
		"the game card anchor holds no nested links")

	// Picking the only +EV row drops that chip while Promising Picks stays.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       120,
	})
	pickedBody := html.UnescapeString(pickBoard(t, fixture, query).Body.String())
	pickedCard := cardRegionContaining(t, pickedBody, "MIA @ BUF")
	assert.NotContains(t, pickedCard, `data-game-signal-chip="ev"`, "a zero count renders nothing")
	assert.Contains(t, pickedCard, `data-game-signal-chip="promising"`, "the remaining non-zero count stays")
}

func TestPickBoardRendersSplitLinesWithHomeBookFirst(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.0),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(48.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(48.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(68.5),
			Price:      -111,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(66.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "UNDER",
			Line:       new(68.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "UNDER",
			Line:       new(66.5),
			Price:      -111,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	fixture.as(dkUser)

	// Add the split-line prop to the slip so tray and slip panel also render it.
	addResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"REC_YDS"},
		"team":        {"BUF"},
		"player_name": {"Khalil Shakir"},
		"player_id":   {"4685402"},
		"side":        {"OVER"},
		"line":        {"68.5"},
		"odds":        {"-111"},
	})
	require.Equal(t, http.StatusOK, addResp.Code, addResp.Body.String())

	get := func(path string) string {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		return html.UnescapeString(rec.Body.String())
	}

	// DraftKings viewer sees DK first on slate, detail, tray, and slip panel.
	// The slate card keeps the books-disagree badge as bare lines with no prices.
	slateDK := get(fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID))
	cardDK := cardAnchorContaining(t, slateDK, "MIA @ BUF")
	assert.Contains(t, visibleText(cardDK), "BUF DK -3.5 FD -3")
	assert.NotContains(
		t,
		visibleText(cardDK),
		"BUF -3.5 DK -3.5",
		"avoid duplicating the favored spread next to the split badge",
	)
	assert.Contains(t, cardDK, `title="DK -3.5 · FD -3"`)
	assert.Equal(t, 2, strings.Count(cardDK, "data-split-line-book="),
		"both lines can split, but the card shows only the spread badge")
	assert.NotContains(t, cardDK, `title="DK 48.5 · FD 47.5"`)
	assert.Contains(t, cardDK, "data-split-line-book=\"draftkings\"")
	assert.Contains(t, cardDK, "data-split-line-book=\"fanduel\"")
	assert.Contains(t, cardDK, "/static/logo-draftkings.png?v=", "the split line names each book with its logo")
	assert.Contains(t, cardDK, "/static/logo-fanduel.png?v=")
	assert.NotContains(t, cardDK, "data-price-chance")
	assert.NotContains(t, visibleText(cardDK), "50%")
	assert.NotContains(t, visibleText(cardDK), "-110")
	assert.NotContains(t, visibleText(cardDK), "-115")

	// The buttons carry the priced book's line; the name column names only the other book.
	detailDK := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=receiving", fixture.slip.ID, game.ID))
	assert.Contains(t, visibleText(detailDK), "FD 66.5 O 68.5")
	assert.Contains(t, detailDK, `data-price-chance`)
	assert.Contains(t, detailDK, `data-split-line-book="fanduel"`)
	assert.NotContains(t, detailDK, `data-split-line-book="draftkings"`, "the name column names only the other book")
	assert.Contains(t, detailDK, `data-book-logo="fanduel"`, "the name column marks the other book with its logo")
	assert.NotContains(t, detailDK, `data-book-logo="draftkings"`, "the priced book needs no logo on the row")
	assert.NotContains(t, detailDK, "implied")
	assert.Contains(t, detailDK, `data-chance-pill="2"`)
	assert.Contains(t, detailDK, "ui-badge ui-badge--pill chance-2")
	assert.Contains(t, detailDK, "ui-odds")

	trayDK := get(fmt.Sprintf("/slips/%d/tray", fixture.slip.ID))
	assert.Contains(t, visibleText(trayDK), "DK 68.5 50% -111 FD 66.5 50% -115")
	assert.Contains(t, trayDK, "ui-badge ui-badge--pill chance-2")
	assert.Contains(t, trayDK, "ui-odds")

	panelDK := get(fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	assert.Contains(t, visibleText(panelDK), "DK 68.5 50% -111 FD 66.5 50% -115")

	// FanDuel viewer sees FD first on all surfaces.
	fdUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("fanduel"))
	require.NoError(t, err)
	fixture.as(fdUser)

	slateFD := get(fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID))
	cardFD := cardAnchorContaining(t, slateFD, "MIA @ BUF")
	assert.Contains(t, visibleText(cardFD), "BUF FD -3 DK -3.5")
	assert.NotContains(
		t,
		visibleText(cardFD),
		"BUF -3 FD -3",
		"avoid duplicating the favored spread next to the split badge",
	)
	assert.Contains(t, cardFD, `title="FD -3 · DK -3.5"`)
	assert.Equal(t, 2, strings.Count(cardFD, "data-split-line-book="))
	assert.NotContains(t, cardFD, "data-price-chance")
	assert.NotContains(t, visibleText(cardFD), "51%")

	detailFD := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=receiving", fixture.slip.ID, game.ID))
	assert.Contains(t, visibleText(detailFD), "DK 68.5 O 66.5")
	assert.Contains(t, detailFD, `data-split-line-book="draftkings"`)
	assert.NotContains(t, detailFD, `data-split-line-book="fanduel"`, "the name column names only the other book")

	trayFD := get(fmt.Sprintf("/slips/%d/tray", fixture.slip.ID))
	assert.Contains(t, visibleText(trayFD), "FD 66.5 50% -115 DK 68.5 50% -111")

	panelFD := get(fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	assert.Contains(t, visibleText(panelFD), "FD 66.5 50% -115 DK 68.5 50% -111")
}

func TestPickBoardRendersInlineComboWarningWithoutBlocking(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())
	fetched := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -165,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -165,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	// Put BUF ML on the open slip so BUF -3.0 conflicts with it on the board.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -165,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=lines", fixture.slip.ID, game.ID),
		nil,
	)
	req.Header.Set("Hx-Request", "true")
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.NotContains(t, body, `data-combo-warning`, "build page omits inline combo warnings")
	assert.NotContains(t, body, "usually won't combine BUF -3 with BUF ML")

	// The conflicting BUF -3.0 option remains an enabled, clickable add button.
	_, spreadSection, ok := strings.Cut(body, `id="pick-line-401772001-SPREAD"`)
	require.True(t, ok)
	spreadSection, _, _ = strings.Cut(spreadSection, `id="pick-line-401772001-ML"`)
	assert.Contains(t, spreadSection, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
	assert.NotContains(t, spreadSection, "disabled")
}

func TestPickDetailGroupByAndSortGradePreserveQueryAndZeroExtraRefresh(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	game := addGame(t, fixture, now.Add(4*time.Hour))
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	detailURL := fmt.Sprintf("/slips/%d/pick/detail?game=%s&group=player&sort=grade", fixture.slip.ID, game.ID)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, detailURL, nil)
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	detailBody := html.UnescapeString(rec.Body.String())
	assert.Contains(
		t,
		detailBody,
		fmt.Sprintf(
			`hx-get="/slips/%d/pick/detail?cat=passing&game=%s&group=player&sort=grade"`,
			fixture.slip.ID,
			game.ID,
		),
	)
	assert.Contains(t, detailBody, `<div id="pick-state" class="hidden" hx-swap-oob="true">`)
	assert.Contains(t, detailBody, `<input type="hidden" name="sort" value="grade">`)
	assert.Empty(t, refresher.linesCalls, "detail view should not trigger line refresh")
	assert.Empty(t, refresher.forceCalls, "detail view should not force refresh")
	assert.Len(t, refresher.gameCalls, 1, "detail view kicks only the open upcoming game once")

	resultsURL := fmt.Sprintf("/slips/%d/pick/results?game=%s&group=grade&sort=hit", fixture.slip.ID, game.ID)
	resReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, resultsURL, nil)
	resReq.Header.Set("Hx-Request", "true")
	resRec := httptest.NewRecorder()
	handler.ServeHTTP(resRec, resReq)
	require.Equal(t, http.StatusOK, resRec.Code, resRec.Body.String())
	assert.Equal(
		t,
		fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&sort=hit", fixture.slip.ID, game.ID),
		resRec.Header().Get("Hx-Push-Url"),
	)
	assert.Empty(t, refresher.linesCalls, "results switch should not trigger line refresh")
	assert.Empty(t, refresher.forceCalls, "results switch should not force refresh")

	bogusURL := fmt.Sprintf("/slips/%d/pick/detail?game=%s&group=bogus&sort=bogus", fixture.slip.ID, game.ID)
	bogusReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, bogusURL, nil)
	bogusReq.Header.Set("Hx-Request", "true")
	bogusRec := httptest.NewRecorder()
	handler.ServeHTTP(bogusRec, bogusReq)
	require.Equal(t, http.StatusOK, bogusRec.Code, bogusRec.Body.String())
	bogusBody := html.UnescapeString(bogusRec.Body.String())
	assert.NotContains(t, bogusBody, "group=bogus")
	assert.NotContains(t, bogusBody, "sort=bogus")
}

func TestPickDetailAtLimitPreservesGroupByInSwapURL(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -130,
	})

	detailURL := fmt.Sprintf("/slips/%d/pick/detail?game=%s&group=grade&sort=hit", fixture.slip.ID, game.ID)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, detailURL, nil)
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, fmt.Sprintf("/slips/%d/pick/swap?", fixture.slip.ID))
	assert.Contains(t, body, "group=grade")
	assert.Contains(t, body, "sort=hit")
}

func TestPickFromDetailAddUpdateDeleteSwapsAndZeroExtraRefresh(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	game := addGame(t, fixture, now.Add(4*time.Hour))
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	addForm := url.Values{
		"from":        {"detail"},
		"group":       {"grade"},
		"sort":        {"grade"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-110"},
	}
	addReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(addForm.Encode()),
	)
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addReq.Header.Set("Hx-Request", "true")
	addRec := httptest.NewRecorder()
	handler.ServeHTTP(addRec, addReq)
	require.Equal(t, http.StatusOK, addRec.Code, addRec.Body.String())
	assert.Equal(t, "tray-updated, slip-updated", addRec.Header().Get("Hx-Trigger"))
	addBody := html.UnescapeString(addRec.Body.String())
	assert.Contains(t, addBody, `id="pick-detail"`)
	assert.Contains(t, addBody, `group=grade`)
	assert.Contains(t, addBody, `<div id="pick-state" class="hidden" hx-swap-oob="true">`)
	assert.Contains(t, addBody, `<input type="hidden" name="sort" value="popular">`)
	assert.Zero(t, refresher.totalCalls(), "from=detail add must not trigger external refresh")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	putForm := url.Values{
		"from":        {"detail"},
		"group":       {"grade"},
		"sort":        {"grade"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"UNDER"},
		"line":        {"245.5"},
		"odds":        {"-110"},
	}
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[0].ID),
		strings.NewReader(putForm.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putReq.Header.Set("Hx-Request", "true")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())
	assert.Equal(t, "tray-updated, slip-updated", putRec.Header().Get("Hx-Trigger"))
	putBody := html.UnescapeString(putRec.Body.String())
	assert.Contains(t, putBody, `id="pick-detail"`)
	assert.Contains(t, putBody, `group=grade`)
	assert.Zero(t, refresher.totalCalls(), "from=detail update must not trigger external refresh")

	delURL := fmt.Sprintf("/legs/%d?from=detail&group=grade&sort=grade&game=%s", legs[0].ID, game.ID)
	delReq := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, delURL, nil)
	delReq.Header.Set("Hx-Request", "true")
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code, delRec.Body.String())
	assert.Equal(t, "tray-updated, slip-updated", delRec.Header().Get("Hx-Trigger"))
	delBody := html.UnescapeString(delRec.Body.String())
	assert.Contains(t, delBody, `id="pick-detail"`)
	assert.Contains(t, delBody, `group=grade`)
	assert.Zero(t, refresher.totalCalls(), "from=detail delete must not trigger external refresh")

	// Also verify from=board (pickPairRow) scores without triggering external refresh.
	boardForm := url.Values{
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-110"},
	}
	boardReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(boardForm.Encode()),
	)
	boardReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	boardReq.Header.Set("Hx-Request", "true")
	boardRec := httptest.NewRecorder()
	handler.ServeHTTP(boardRec, boardReq)
	require.Equal(t, http.StatusOK, boardRec.Code, boardRec.Body.String())
	assert.Contains(t, boardRec.Body.String(), `class="pick-line-group"`)
	assert.Zero(t, refresher.totalCalls(), "from=board pickPairRow must not trigger external refresh")
}

func TestPickDetailRendersGroupBySwitcherAllChipsSectionsAndSiblingGradePopovers(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	addPropOdds(t, fixture.store, game.ID, "RUSH_YDS", "Josh Allen", 35.5, -115)

	assertNoReceiptInFormOrButton := func(t *testing.T, body string) {
		t.Helper()
		for _, chunk := range strings.Split(body, "<form")[1:] {
			formBody, _, _ := strings.Cut(chunk, "</form>")
			assert.NotContains(t, formBody, "<details", "interactive receipts must not nest inside <form>")
			assert.NotContains(t, formBody, "data-chance-receipt", "interactive receipts must not nest inside <form>")
			assert.NotContains(t, formBody, "data-value-receipt", "interactive receipts must not nest inside <form>")
		}
		for _, chunk := range strings.Split(body, "<button")[1:] {
			btnBody, _, _ := strings.Cut(chunk, "</button>")
			assert.NotContains(t, btnBody, "<details", "interactive receipts must not nest inside <button>")
			assert.NotContains(t, btnBody, "data-chance-receipt", "interactive receipts must not nest inside <button>")
			assert.NotContains(t, btnBody, "data-value-receipt", "interactive receipts must not nest inside <button>")
		}
	}

	// Default: Group by Category, All categories active.
	catRec := pickDetail(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, catRec.Code, catRec.Body.String())
	catBody := html.UnescapeString(catRec.Body.String())

	assert.Contains(t, catBody, `data-group="category"`)
	assert.Contains(t, catBody, `data-category=""`)
	assert.Contains(t, catBody, `aria-label="Group by"`)
	assert.Contains(t, catBody, `>All<span`)
	assert.Contains(t, catBody, `data-section="lines"`)
	assert.Contains(t, catBody, `data-section="pass_yds"`)
	assert.Contains(t, catBody, `data-section="rush_yds"`)
	assert.Contains(t, catBody, `data-leg-review`)
	assert.Contains(t, catBody, `data-chance-pill="`)
	assert.Contains(t, catBody, `data-featured-shelf="game_best_fits"`)
	assert.NotContains(t, catBody, `data-leg-grade`)
	assert.NotContains(t, catBody, `data-market-reality`)
	assertNoReceiptInFormOrButton(t, catBody)

	// Group by Player: merges Josh Allen's passing and rushing props onto one card.
	playerRec := pickDetail(t, fixture, "game="+game.ID+"&group=player")
	require.Equal(t, http.StatusOK, playerRec.Code, playerRec.Body.String())
	playerBody := html.UnescapeString(playerRec.Body.String())

	assert.Contains(t, playerBody, `data-group="player"`)
	assert.Contains(t, playerBody, `data-section="players"`)
	assert.Contains(t, playerBody, `data-section="lines"`)
	assert.Equal(t, 1, strings.Count(playerBody, ">Josh Allen</span>"))
	assert.Contains(t, playerBody, "Pass Yds")
	assert.Contains(t, playerBody, "Rush Yds")
	assert.Contains(t, playerBody, `<div id="pick-state" class="hidden" hx-swap-oob="true">`)
	assert.Contains(t, playerBody, `<input type="hidden" name="group" value="player">`)

	// Group by Grade: single-side cards with from=detail and full-width popover anchor.
	gradeRec := pickDetail(t, fixture, "game="+game.ID+"&group=grade")
	require.Equal(t, http.StatusOK, gradeRec.Code, gradeRec.Body.String())
	gradeBody := html.UnescapeString(gradeRec.Body.String())

	assert.Contains(t, gradeBody, `data-group="grade"`)
	assert.Contains(t, gradeBody, `class="pick-grade-row ui-ticket-row"`)
	assert.Contains(t, gradeBody, `name="from" value="detail"`)
	assert.Contains(t, gradeBody, `hx-target="#pick-detail"`)
	assert.Contains(t, gradeBody, `hx-include="#pick-state"`)
	assert.Contains(t, gradeBody, `<div id="pick-state" class="hidden" hx-swap-oob="true">`)
	assert.Contains(t, gradeBody, `<input type="hidden" name="group" value="grade">`)
	assertNoReceiptInFormOrButton(t, gradeBody)
}

func TestPickSwapInGroupByGradeTargetsPickDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -130,
	})

	swapPath := fmt.Sprintf(
		"/slips/%d/pick/swap?game=%s&group=grade&sort=grade&game_id=%s&market=SPREAD&team=BUF&side=TEAM&line=-3&odds=-110&text=BUF+-3",
		fixture.slip.ID,
		game.ID,
		game.ID,
	)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, swapPath, nil)
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `hx-target="#pick-detail"`)
	assert.Contains(t, body, `name="from" value="detail"`)
	assert.Contains(t, body, `name="group" value="grade"`)
}

func TestPickDetailShowsEmptyStateAndActiveChipForEmptyNarrowedCategory(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=rushing&q=spread").Body.String())
	assert.Contains(t, body, "No lines in this game match Rushing.")
	assert.Contains(t, body, "Tap All to see every market.")
	assert.NotContains(t, body, "No lines for this game yet.")
	assert.Contains(t, body, `data-category="rushing"`)
	assert.Contains(t, body, `aria-current="true"`)
}

func TestPickDetailSectionsCollapseByDefaultAndIgnoreLegacySearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)
	addPropOdds(t, fixture.store, game.ID, "RUSH_YDS", "James Cook", 64.5, -110)

	sectionTag := func(t *testing.T, body, key string) string {
		t.Helper()
		marker := `data-section="` + key + `"`
		idx := strings.Index(body, marker)
		require.NotEqual(t, -1, idx, "missing section %s", key)
		start := strings.LastIndex(body[:idx], "<details")
		require.NotEqual(t, -1, start, "section %s must be a <details> element", key)
		end := strings.Index(body[idx:], ">")
		require.NotEqual(t, -1, end)
		return body[start : idx+end+1]
	}

	// Top 2 sections start open, remaining sections start collapsed.
	defaultBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, defaultBody, fmt.Sprintf(`data-game="%s"`, game.ID))
	for _, key := range []string{"lines", "pass_yds"} {
		tag := sectionTag(t, defaultBody, key)
		assert.Contains(t, tag, fmt.Sprintf(`data-keep-open="%s"`, key))
		assert.Contains(t, tag, "\nopen\n", "top section %s should start open by default", key)
	}
	rushTag := sectionTag(t, defaultBody, "rush_yds")
	assert.Contains(t, rushTag, `data-keep-open="rush_yds"`)
	assert.NotContains(t, rushTag, "\nopen\n", "sections beyond the top 2 should start collapsed")
	assert.Contains(t, defaultBody, "<summary")

	// A legacy ?q= no longer opens or filters sections.
	legacyBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&q=cook").Body.String())
	legacyRushTag := sectionTag(t, legacyBody, "rush_yds")
	assert.Contains(t, legacyRushTag, `data-keep-open="rush_yds"`)
	assert.NotContains(t, legacyRushTag, "\nopen\n", "legacy search no longer auto-opens sections")
	assert.Contains(t, legacyBody, "Josh Allen")
}

func TestPickBoardOULineInButtonsWithOtherBookNote(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(242.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -112,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(242.5),
			Price:      -108,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// 1. Unpicked state: O/U buttons carry the priced book's line, and the name column names only the other book.
	unpicked := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=passing").Body.String())
	assert.Contains(t, unpicked, "Passing Yards O/U")
	assert.Equal(t, 1, strings.Count(visibleText(unpicked), "DK 245.5"),
		"the other book's line is named once in the name column, not duplicated in both buttons")
	assert.Contains(t, unpicked, `data-split-line-book="draftkings"`)
	assert.NotContains(t, unpicked, `data-split-line-book="fanduel"`, "the priced book's line lives in the buttons")
	assert.Contains(t, unpicked, `data-book-logo="draftkings"`, "the name column marks the other book with its logo")
	assert.NotContains(t, unpicked, `data-book-logo="fanduel"`, "the priced book needs no logo on the row")
	assert.Contains(t, unpicked, `data-price-chance`)
	assert.Contains(t, unpicked, ">O 242.5</span>", "the Over button carries the priced line")
	assert.Contains(t, unpicked, ">U 242.5</span>", "the Under button carries the priced line")
	assert.Contains(t, unpicked, `hx-post="/slips/`)
	assert.Contains(t, unpicked, `hx-target="#pick-detail"`)
	assert.NotContains(t, unpicked, "tap to add")
	assert.NotContains(t, unpicked, "implied")
	assert.Contains(t, unpicked, "ui-badge ui-badge--pill chance-2")
	assert.Contains(t, unpicked, "ui-odds")
	// Inline review spans live inside the button without interactive <details> receipts.
	ouIdx := strings.Index(unpicked, `class="pick-line-group"`)
	require.Greater(t, ouIdx, -1)
	ouBlock := unpicked[ouIdx:]
	formClose := strings.Index(ouBlock, "</form>")
	require.Positive(t, formClose)
	assert.Contains(t, ouBlock[:formClose], "data-leg-review")
	assert.NotContains(t, ouBlock[:formClose], "<details", "interactive receipts must not nest inside <form>")

	// 2. Pick OVER from the board: returns pick-line-group with remove (OVER) and switch (UNDER) + at-limit N/A.
	addRec := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"quick":       {"1"},
		"from":        {"board"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"josh-allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, addRec.Code, addRec.Body.String())
	pickedRow := html.UnescapeString(addRec.Body.String())
	assert.Contains(t, pickedRow, `class="pick-line-group"`)
	assert.Contains(t, pickedRow, `hx-delete="/legs/`)
	assert.Contains(t, pickedRow, `aria-pressed="true"`)
	assert.Contains(t, pickedRow, "✓")
	assert.Contains(t, pickedRow, `hx-put="/legs/`)
	assert.Contains(t, pickedRow, `title="Switch to Under 242.5"`)
	assert.Contains(t, pickedRow, `hx-target="closest .pick-line-group"`)
	assert.NotContains(t, pickedRow, "tap to remove")
	assert.NotContains(t, pickedRow, "tap to switch")

	// 3. At-limit (limit=1) on another O/U market renders swap button without "swap in" copy.
	addGameOdds(t, fixture.store, game.ID)
	atLimitBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=lines").Body.String())
	assert.Contains(t, atLimitBody, `hx-target="#pick-swap-body"`)
	assert.Contains(t, atLimitBody, `title="Swap into slip"`)
	assert.Contains(t, atLimitBody, `>Total</span>`)
}

func TestPickTrayRendersSideBadgesForOULegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	game := addGame(t, fixture, gameKickoff())

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Under 47.5",
		Side:       new("UNDER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -7.5",
		Team:       new("BUF"),
		Line:       new(-7.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ANYTIME_TD",
		Selection:  "James Cook Anytime TD",
		Team:       new("BUF"),
		PlayerName: new("James Cook"),
		Side:       new("YES"),
		Odds:       +120,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "OTHER",
		Selection:  "Bills win both halves",
		Odds:       +200,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `badge-over`)
	assert.Contains(t, body, `data-side-badge="OVER"`)
	assert.Contains(t, body, "▲")
	assert.Contains(t, body, `badge-under`)
	assert.Contains(t, body, `data-side-badge="UNDER"`)
	assert.Contains(t, body, "▼")
	assert.Equal(t, 2, strings.Count(body, "data-side-badge="))
}

func TestPickBoardOmitsInlineSearchAndKeepsStandalonePickState(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	_ = addGame(t, fixture, gameKickoff())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.NotContains(t, body, `data-search-combobox`)
	assert.NotContains(t, body, `id="pick-q"`)
	assert.NotContains(t, body, `id="pick-suggestions"`)
	assert.NotContains(t, body, `/pick/suggest`)
	assert.NotContains(t, body, `id="pick-detail-q"`)
	assert.NotContains(t, body, `role="combobox"`)
	assert.NotContains(t, body, `role="listbox"`)
	assert.NotContains(t, body, `hx-preserve`)
	assert.Contains(t, body, `<div id="pick-state" class="hidden">`,
		"the slate keeps hidden state as a standalone element")
	assert.Contains(t, body, `hx-include="#pick-state"`)
}

func TestPickTicketCardsForNonOULinesAnytimeTDAndGrade(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	fetched := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID: "cook-1",
			Team:      "BUF",
			FullName:  "James Cook",
			Position:  "RB",
			UpdatedAt: fetched,
		},
	}))
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Price:      150,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Price:      150,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	// 1. Non-O/U game lines (Spread, Moneyline) use 3-col .ui-ticket-ou-grid with tinted cells and no implied text.
	linesBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=lines").Body.String())
	assert.Contains(t, linesBody, `class="ui-ticket-card"`)
	assert.Contains(t, linesBody, `class="ui-ticket-ou-grid"`)
	assert.Contains(t, linesBody, `>Spread</span>`)
	assert.Contains(t, linesBody, `>Moneyline</span>`)
	assert.Contains(t, linesBody, `data-ticket-research-toggle`)
	assert.Contains(t, linesBody, `data-bet-preview-drawer`)
	assert.NotContains(t, linesBody, "tap to add")
	linesIdx := strings.Index(linesBody, `class="pick-line-group"`)
	require.Greater(t, linesIdx, -1)
	assert.Contains(t, linesBody[linesIdx:], `data-split-line`)
	assert.NotContains(t, linesBody[linesIdx:], "52% implied")
	assert.NotContains(t, linesBody[linesIdx:], `data-value-receipt`)

	// 2. Single-option Anytime TD rows use .ui-market-single-grid inside the Anytime TD market card.
	tdsBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=tds").Body.String())
	assert.Contains(t, tdsBody, `ui-market-single-grid`)
	assert.Contains(t, tdsBody, "Anytime TD")
	assert.Contains(t, tdsBody, "Yes")
	assert.Contains(t, tdsBody, "+150")
	assert.Contains(t, tdsBody, `data-ticket-research-toggle`)
	assert.NotContains(t, tdsBody, "tap to add")
	tdsIdx := strings.Index(tdsBody, `class="pick-line-group"`)
	require.Greater(t, tdsIdx, -1)
	assert.NotContains(t, tdsBody[tdsIdx:], `data-value-receipt`)

	// 3. Group by Grade renders pick-option rows inside .ui-ticket-card > .ui-ticket-rows with flush cells.
	gradeBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=grade").Body.String())
	assert.Contains(t, gradeBody, `class="pick-grade-row ui-ticket-row"`)
	assert.Contains(t, gradeBody, `ui-ticket-cell--flush`)
	assert.Contains(t, gradeBody, `data-ticket-research-toggle`)
	gradeIdx := strings.Index(gradeBody, `class="pick-grade-row ui-ticket-row"`)
	require.Greater(t, gradeIdx, -1)
	assert.Contains(t, gradeBody[gradeIdx:], `data-split-line`)
	assert.NotContains(t, gradeBody[gradeIdx:], "52% implied")
	assert.NotContains(t, gradeBody[gradeIdx:], `data-value-receipt`)
}

func TestHighlightsStripTicketCardAndParlayLayout(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	leg1 := webui.LegHighlightView{
		GameID:      "g1",
		Market:      "PASS_YDS",
		Team:        "BUF",
		PlayerName:  "Josh Allen",
		PlayerID:    "3918298",
		Side:        "OVER",
		Line:        "265.5",
		Odds:        -110,
		Price:       "-110",
		PriceChance: webui.PriceChanceView{Price: "-110", AriaLabel: "-110"},
		Text:        "Josh Allen Over 265.5 Pass Yds",
		SplitLine: &webui.SplitLineParts{
			Raw: "Split book line",
			Items: []webui.SplitLineItem{{
				Book:        "draftkings",
				Code:        "DK",
				Line:        "68.5",
				PriceChance: webui.PriceChanceView{Price: "-111"},
			}},
		},
		ResearchPreviewURL: "/build/bet/preview?game_id=g1",
		Review: webui.LegReviewView{
			Hit:   webui.HitChanceView{Has: true, Percent: "62%", Band: 3},
			Value: webui.ValuePillView{Has: true, Badge: true, Tag: "Good Price", Slug: "good", Score: 88},
		},
	}
	leg2 := webui.LegHighlightView{
		GameID:      "g1",
		Market:      "RUSH_YDS",
		Team:        "BUF",
		PlayerName:  "James Cook",
		PlayerID:    "4429795",
		Side:        "UNDER",
		Line:        "65.5",
		Odds:        -105,
		Price:       "-105",
		PriceChance: webui.PriceChanceView{Price: "-105", AriaLabel: "-105"},
		Text:        "James Cook Under 65.5 Rush Yds",
	}

	rendered, err := renderer.RenderPartial("highlights-strip", webui.HighlightsView{
		Has:       true,
		SlipID:    7,
		FromBoard: true,
		Legs:      []webui.LegHighlightView{leg1},
		Parlays: []webui.ParlayHighlightView{
			{
				Label:        "2-leg AFC East stack",
				Cut:          webui.BookCutView{Has: true, Dollars: 14, Short: "Cut ~$14"},
				Reason:       "Book keeps about $14 of every $100",
				CombinedOdds: "+260",
				CombinedPriceChance: webui.PriceChanceView{
					Price:     "+260",
					Chance:    "28%",
					Implied:   true,
					Suffix:    "combined",
					AriaLabel: "28% implied at +260 combined",
				},
				ProfitPreview: "$10 profits $26",
				LegCount:      2,
				CanAddAll:     true,
				Legs:          []webui.LegHighlightView{leg1, leg2},
			},
		},
	})
	require.NoError(t, err)
	out := string(rendered)

	assert.Contains(t, out, `data-highlight-leg`)
	assert.Contains(t, out, `data-highlight-parlay`)
	assert.Contains(t, out, `ui-ticket-row`)
	assert.Contains(t, out, `28% implied`)
	assert.Contains(t, out, `data-highlight-profit-preview`)
	assert.Contains(t, out, `$10 profits $26`)
	assert.Contains(t, out, `Split book line`)
	assert.Contains(t, out, `Add all 2`)
	assert.Contains(t, out, "data-book-cut-short")
	assert.Contains(t, out, "Cut ~$14")
	assert.Contains(t, out, "Book keeps about $14 of every $100")
	assert.NotContains(t, out, "data-parlay-grade")
	assert.NotContains(t, out, "data-book-cut-receipt")

	// Per-leg rows inside ul.ui-ticket-rows omit per-leg implied chance.
	parlayLegsIdx := strings.Index(out, `data-highlight-parlay`)
	require.Greater(t, parlayLegsIdx, -1)
	parlayULIdx := strings.Index(out[parlayLegsIdx:], `<ul class="ui-ticket-rows">`)
	require.Greater(t, parlayULIdx, -1)
	assert.NotContains(t, out[parlayLegsIdx+parlayULIdx:], "implied")
}

func TestPickRowPhoneLayoutWrapsIdentityLabelsSplitLinesAndKeepsChanceBesidePrice(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	split := &webui.SplitLineParts{
		Raw: "DK 232.5 · FD 234.5",
		Items: []webui.SplitLineItem{
			{Book: "draftkings", Code: "DK", Line: "232.5"},
			{Book: "fanduel", Code: "FD", Line: "234.5"},
		},
		Alternate: &webui.SplitLineItem{Book: "fanduel", Code: "FD", Line: "234.5"},
	}
	rendered, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:         "phone-row",
		MarketRow:  true,
		IsOU:       true,
		PlayerName: `Marquise "Hollywood" Brown`,
		Initials:   "MB",
		Position:   "WR",
		Team:       "BUF",
		Visual:     webui.LegVisual{Show: true, Initials: "MB", Team: "BUF"},
		SplitLine:  split,
		Options: []webui.PickRowView{
			{
				Side: "OVER",
				Line: "232.5",
				Text: "Over 232.5",
				PriceChance: webui.PriceChanceView{
					Price: "-110",
				},
				Review: webui.LegReviewView{
					Hit: webui.HitChanceView{
						Has:     true,
						Percent: "52%",
						Implied: true,
						Band:    2,
					},
				},
			},
			{
				Side:        "UNDER",
				Line:        "234.5",
				Text:        "Under 234.5",
				PriceChance: webui.PriceChanceView{Price: "-110"},
				Review: webui.LegReviewView{
					Hit: webui.HitChanceView{
						Has:     true,
						Percent: "48%",
						Implied: true,
						Band:    3,
					},
				},
			},
		},
	})
	require.NoError(t, err)
	out := string(rendered)

	assert.NotContains(t, out, `class="relative hidden shrink-0 sm:block"`,
		"the portrait stays visible on phones")
	assert.Contains(t, out, `data-leg-visual`, "the row carries its identity picture")
	assert.Contains(
		t,
		out,
		`class="ui-identity-wrap max-w-full text-xs font-semibold leading-tight text-surface-ink sm:text-sm">Marquise`,
		"long player names wrap instead of clipping with an ellipsis",
	)
	assert.Contains(t, out, `<span>WR</span>`)
	assert.Contains(t, out, `<span>BUF</span>`, "a team with no stored logo still reads as text")
	assert.NotContains(t, out, "truncate", "pick rows do not clip primary identities")
	assert.Contains(t, out, `data-split-line`)
	assert.Contains(t, out, `data-split-line-book="fanduel"`)
	assert.NotContains(t, out, `data-split-line-book="draftkings"`, "the name column names only the other book")
	assert.Contains(t, out, `data-book-logo="fanduel"`, "the name column marks the other book with its logo")
	assert.NotContains(t, out, `data-book-logo="draftkings"`, "the priced book needs no logo on the row")
	assert.Contains(t, visibleText(out), "WR · BUF")
	assert.Contains(t, visibleText(out), "FD 234.5")
	assert.Contains(t, out, `class="ui-market-ou-grid"`)
	assert.Contains(t, out, `data-chance-pill="2"`)
	assert.Contains(t, out, `data-price-chance`)
	assert.Contains(t, out, `>O 232.5</span>`)
	assert.Contains(t, out, `>U 234.5</span>`)
	assert.Contains(t, out, `>52%</span>`, "the compact pill shows the percent beside the price")
	assert.Contains(t, out, `aria-label="52% implied"`, "raw-price chances stay labeled implied for assistive tech")
	assert.Contains(t, out, `title="Chance to hit 52% implied"`)
	assert.NotContains(t, out, `>52% implied</span>`, "the visible pill stays compact inside the 96px cell")

	shared, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:         "shared-row",
		MarketRow:  true,
		IsOU:       true,
		PlayerName: "Josh Allen",
		Initials:   "JA",
		Position:   "QB",
		Team:       "BUF",
		SharedLine: "232.5",
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "232.5", Text: "Over 232.5", PriceChance: webui.PriceChanceView{Price: "-110"}},
			{Side: "UNDER", Line: "232.5", Text: "Under 232.5", PriceChance: webui.PriceChanceView{Price: "-110"}},
		},
	})
	require.NoError(t, err)
	sharedOut := string(shared)
	assert.Contains(t, sharedOut, `>O 232.5</span>`, "the Over button carries the shared line")
	assert.Contains(t, sharedOut, `>U 232.5</span>`, "the Under button carries the shared line")
	assert.Equal(
		t,
		2,
		strings.Count(visibleText(sharedOut), "232.5"),
		"a shared line prints once per button, not in the name column",
	)
	assert.NotContains(t, sharedOut, `data-split-line`, "a shared line is not a split line")
}

func TestPickBoardLockedAndGradedRowsKeepCompactCellGrammar(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addPropOdds(t, fixture.store, game.ID, "PASS_YDS", "Josh Allen", 245.5, -110)

	assertCompact := func(label string) {
		t.Helper()
		body := html.UnescapeString(pickBoard(t, fixture, "game="+game.ID+"&cat=passing").Body.String())
		linesIdx := strings.Index(body, `class="pick-line-group"`)
		require.Greater(t, linesIdx, -1, "%s board renders pick rows", label)
		rows := body[linesIdx:]
		assert.Contains(t, rows, `data-leg-visual`, "%s rows carry the identity picture", label)
		assert.Contains(t, rows, `ui-identity-wrap`, "%s rows wrap player names", label)
		assert.Contains(t, rows, `data-chance-pill="`, "%s rows keep Hit chance pills", label)
		assert.Contains(t, rows, `data-price-chance`, "%s rows keep prices beside the chance", label)
	}

	assertCompact("open")
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	assertCompact("locked")
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))
	assertCompact("graded")
}

func TestSplitLineRowsNameOnlyTheOtherBookAndKeepLineInButtons(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	other := webui.SplitLineItem{
		Book:        "fanduel",
		Code:        "FD",
		Line:        "66.5",
		PriceChance: webui.PriceChanceView{Price: "-115", Chance: "51%"},
	}
	parts := &webui.SplitLineParts{
		Raw: "DK 68.5 · 50% chance at -110 · FD 66.5 · 51% chance at -115",
		Items: []webui.SplitLineItem{
			{
				Book:        "draftkings",
				Code:        "DK",
				Line:        "68.5",
				PriceChance: webui.PriceChanceView{Price: "-110", Chance: "50%"},
			},
			other,
		},
		Alternate: &other,
	}
	rendered, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID:         "split-group",
		IsOU:       true,
		SharedLine: "68.5",
		Label:      "Receiving Yards",
		Options: []webui.PickRowView{
			{Side: "OVER", Line: "68.5", Text: "Over 68.5", SplitLine: parts},
			{Side: "UNDER", Line: "68.5", Text: "Under 68.5"},
		},
	})
	require.NoError(t, err)
	out := string(rendered)
	assert.Contains(t, out, `data-split-line-book="fanduel"`)
	assert.NotContains(
		t,
		out,
		`data-split-line-book="draftkings"`,
		"the priced book's line lives in the buttons, not the name column",
	)
	assert.Contains(t, out, `data-book-logo="fanduel"`, "the name column marks the other book with its logo")
	assert.NotContains(t, out, `data-book-logo="draftkings"`, "the priced book needs no logo on the row")
	assert.Contains(t, out, `data-price-chance`)
	assert.NotContains(t, out, "ui-badge ui-badge--pill", "compact split-line row omits bulky chance pills")
	assert.NotContains(t, out, "implied")
	assert.Contains(t, visibleText(out), "FD 66.5")
	assert.NotContains(t, visibleText(out), "DK 68.5 · FD 66.5", "the name column no longer repeats both books")
	assert.Contains(t, out, ">O 68.5</span>", "the Over button carries the priced line")
	assert.Contains(t, out, ">U 68.5</span>", "the Under button carries the priced line")
	assert.Contains(
		t,
		out,
		`title="DK 68.5 · 50% chance at -110 · FD 66.5 · 51% chance at -115"`,
		"the note still explains both books on hover",
	)
}

func TestPickGameHighlightsRiskModeEndpoint(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	rec := httptest.NewRecorder()
	path := fmt.Sprintf("/slips/%d/highlights?risk=safe&game=%s", fixture.slip.ID, url.QueryEscape(game.ID))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := rec.Body.String()
	assert.Contains(t, body, `id="game-highlights"`)
	assert.Contains(t, body, `data-highlights-wrap`)
	assert.Contains(t, body, `data-risk-active="safe"`)
	assert.Contains(t, body, "Cleanest builds in this game")
	assert.Contains(
		t,
		body,
		fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=longshot&amp;game=%s"`, fixture.slip.ID, game.ID),
	)
	assert.Contains(t, body, `hx-target="closest [data-highlights-wrap]"`)
	assert.Contains(t, body, `hx-target="#pick-body"`)
	assert.NotContains(t, body, "Full board")
}

func TestPickBoardGameDetailDefaultsToStarterBases(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	rec := httptest.NewRecorder()
	path := fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, url.QueryEscape(game.ID))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := rec.Body.String()
	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, body, "Best fits in this game")
	assert.NotContains(t, body, `data-risk-active`)
}

func TestPickTrayRendersLadderDisclosureAndHeadsUpLegNotes(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())

	// 0-leg tray omits the quadrant and per-leg bars.
	emptyTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(emptyTray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, emptyTray.Code, emptyTray.Body.String())
	assert.NotContains(t, emptyTray.Body.String(), `data-slip-compounding`)
	assert.NotContains(t, emptyTray.Body.String(), `data-chance-waterfall`)
	assert.NotContains(t, emptyTray.Body.String(), `data-leg-chance-bars`)
	assert.NotContains(t, emptyTray.Body.String(), `data-quadrant-index`)

	// Add three legs in the same game that trigger both a Red contradiction
	// (blowout_passing) and a Green stack (pass_catch_stack).
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -10.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-10.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Dawson Knox Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerID:   new("4430756"),
		PlayerName: new("Dawson Knox"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Odds:       240,
	})

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	body := html.UnescapeString(tray.Body.String())

	assert.NotContains(t, body, `data-chance-waterfall`)
	assert.NotContains(t, body, `data-slip-quadrant`)
	assert.NotContains(t, body, `viewBox="0 0 320 148"`)
	assert.NotContains(t, body, `data-quadrant-dot`)
	assert.NotContains(t, body, `data-quadrant-index`)
	assert.NotContains(t, body, `data-leg-chance-bars`)
	assert.Contains(t, body, `data-slip-compounding`)
	assert.Contains(t, body, `data-compounding-staircase`)
	assert.Contains(t, body, `data-compounding-current`)
	assert.Contains(t, body, `data-compounding-takeaway`)
	assert.Contains(t, body, `data-tray-ladder`)
	assert.Contains(t, visibleText(body), "How chance adds up")
	assert.NotContains(t, body, `data-tray-ladder-scope`,
		"a solo slip's ladder needs no shared-ticket scope note")
	assert.Contains(t, body, `data-tray-progress>3 of 4</p>`,
		"a solo slip keeps the plain picked-of-limit progress label")
	assert.Contains(t, body, `data-tray-ladder-summary`)
	assert.Regexp(t, `data-tray-ladder-summary>[^<]*%[^<]*→[^<]*%`, body,
		"the ladder disclosure sums up its percents")
	reviewStart := strings.Index(body, `data-tray-ladder`)
	require.NotEqual(t, -1, reviewStart)
	ladderEnd := strings.Index(body[reviewStart:], `</details>`)
	require.NotEqual(t, -1, ladderEnd)
	assert.Contains(t, body[reviewStart:reviewStart+ladderEnd], `data-slip-compounding`,
		"the existing staircase card stays inside the disclosure")
	assert.NotContains(t, body, `1 in `)
	assert.Contains(t, body, `data-callout="callout_conflict"`)
	assert.Contains(t, body, `data-callout-detail`)
	assert.NotContains(t, body, `data-lint="blowout_passing"`,
		"the Red callout is dropped from the finding rows")
	assert.Contains(t, body, `data-leg-link="pass_catch_stack"`)
	assert.Contains(t, body, `data-lint="pass_catch_stack"`)
	assert.Contains(t, body, `data-lint-severity="green"`)
	assert.Contains(t, body, "Rise together")
	assert.Contains(t, body, "Blowout and passing volume")
	assert.NotContains(t, body, `data-slip-note=`)
	assert.NotContains(t, body, `data-sgp-straight-math-note`)
	assert.NotContains(t, body, `data-leg-note=`)
	assert.Contains(t, body, `data-leg-symbol`)
}

func TestPickSwapRendersDashedBeforeAfterChancePreview(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	path := fmt.Sprintf(
		"/slips/%d/pick/swap?game_id=%s&market=TOTAL&side=OVER&line=47.5&odds=240&text=Over+47.5",
		fixture.slip.ID,
		url.QueryEscape(game.ID),
	)
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-swap-chance-preview`)
	assert.Contains(t, body, "Before ")
	assert.Contains(t, body, "After ")
	assert.Contains(t, body, `data-swap-delta-dashed`)

	// Improving swap: replacing a leg with a heavier favorite (-400, 80%) raises
	// combined hit chance; the solid bar must stop at Before (DeltaLeftPct) so the
	// dashed gain segment renders over the empty track.
	improveRec := httptest.NewRecorder()
	improvePath := fmt.Sprintf(
		"/slips/%d/pick/swap?game_id=%s&market=TOTAL&side=OVER&line=47.5&odds=-400&text=Over+47.5",
		fixture.slip.ID,
		url.QueryEscape(game.ID),
	)
	fixture.handler.ServeHTTP(improveRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, improvePath, nil))
	require.Equal(t, http.StatusOK, improveRec.Code, improveRec.Body.String())
	improveBody := html.UnescapeString(improveRec.Body.String())

	assert.Contains(t, improveBody, "Before 31% → After 48%")
	assert.Contains(t, improveBody, `style="width: 31.4%; background-color: var(--chance-2-border);"`)
	assert.Contains(t, improveBody, `style="left: 31.4%; width: 16.6%; border-color: var(--chance-2-border);"`)
	assert.Contains(t, improveBody, `data-swap-delta-dashed`)
}

func TestPickSwapCandidateUsesFairChance(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	rows := []db.Odds{
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -160, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "MIA",
			Side: "TEAM", Price: 140, FetchedAt: fetched,
		},
	}
	_, err := fixture.store.UpsertOdds(t.Context(), rows)
	require.NoError(t, err)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -200,
	})

	candidate := analyzer.NewFairProbResolver(rows).HitChance(db.Leg{
		GameID: new(game.ID), MarketType: "ML", Team: new("BUF"),
		Side: new("TEAM"), Odds: -200,
	})
	require.True(t, candidate.NoVig)
	require.NotEqual(t, "67%", candidate.Percent, "test needs fair and implied to differ")

	rec := httptest.NewRecorder()
	path := fmt.Sprintf(
		"/slips/%d/pick/swap?game_id=%s&market=ML&team=BUF&side=TEAM&odds=-200&text=BUF+ML",
		fixture.slip.ID,
		url.QueryEscape(game.ID),
	)
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	matches := regexp.MustCompile(`Before ([0-9]+%) → After ([0-9]+%)`).FindAllStringSubmatch(body, -1)
	require.Len(t, matches, 1, body)
	assert.Equal(t, candidate.Percent, matches[0][1])
	assert.Equal(t, candidate.Percent, matches[0][2],
		"swapping a leg for the identical bet leaves the combined chance unchanged")
}

var dockActingTagRE = regexp.MustCompile(`(?i)<\s*(button|a|label|input|summary)\b`)

func dockInner(t *testing.T, out string) string {
	t.Helper()
	start := strings.Index(out, `id="pick-dock"`)
	require.Greater(t, start, -1, "the pick dock renders")
	openStart := strings.LastIndex(out[:start], "<")
	require.GreaterOrEqual(t, openStart, 0)
	openEndRel := strings.Index(out[start:], ">")
	require.GreaterOrEqual(t, openEndRel, 0)
	openEnd := start + openEndRel + 1
	closeStart := strings.LastIndex(out, "</div>")
	require.Greater(t, closeStart, openEnd, "the dock closes with its root div")
	return out[openEnd:closeStart]
}

func TestPickDockHasTwoActingControls(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	legs := make([]webui.TrayLegView, 8)
	ticketLegs := make([]webui.TicketLegView, 8)
	for i := range legs {
		legs[i] = webui.TrayLegView{
			ID:        int64(i + 1),
			Selection: "BUF ML",
			TileTop:   "BUF",
			TileLine:  "ML",
			Review: webui.LegReviewView{
				Hit: webui.HitChanceView{Has: true, Percent: "52%", Band: 2},
			},
		}
		ticketLegs[i] = webui.TicketLegView{
			ID:       int64(i + 1),
			TileTop:  "BUF",
			TileLine: "ML",
			Percent:  "52%",
			Band:     2,
		}
	}

	cases := []struct {
		name string
		view webui.PickDockView
	}{
		{
			name: "tiles and stub",
			view: webui.PickDockView{
				SlipID:            1,
				Picked:            len(legs),
				Limit:             20,
				Signature:         "1::100",
				Legs:              legs,
				PreviewStakeLabel: "$10",
				Ticket: webui.TicketView{
					Legs:       ticketLegs,
					Hidden:     3,
					Chance:     "12%",
					Price:      "+120",
					Decimal:    2.2,
					StakeLabel: "$10",
					Profit:     "$10",
				},
			},
		},
		{
			name: "boost and versus",
			view: webui.PickDockView{
				SlipID:            1,
				Picked:            len(legs),
				Limit:             20,
				Signature:         "1::100",
				Legs:              legs,
				PreviewStakeLabel: "$10",
				Ticket: webui.TicketView{
					Legs:       ticketLegs,
					Hidden:     3,
					Chance:     "12%",
					Price:      "+120",
					Decimal:    2.2,
					StakeLabel: "$10",
					Profit:     "$10",
				},
				BoostGoal:     board.BoostGoal{Book: "draftkings"},
				BoostPctInput: "25",
				BoostStatus: board.BoostStatus{
					Active: true,
					Rules: []board.BoostRule{
						{Key: "legs", Label: "2/3 legs", Passed: true},
					},
				},
				BoostPreview: "w/ +25%",
				VersusTicket: webui.VersusTicketChanceView{
					Show:  true,
					Label: "Target 15–35%",
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered, err := renderer.RenderPartial("pick-dock", tc.view)
			require.NoError(t, err)
			out := string(rendered)
			assert.Contains(t, out, `data-dock-state="full"`)
			assert.Contains(t, out, `data-dock-sig="1::100"`)
			inner := dockInner(t, out)
			matches := dockActingTagRE.FindAllStringSubmatch(inner, -1)
			require.Len(t, matches, 2, "only the grabber toggle and tray bar may act inside #pick-dock: %s", inner)
			assert.Equal(t, "button", strings.ToLower(matches[0][1]))
			assert.Equal(t, "button", strings.ToLower(matches[1][1]))
			assert.Contains(t, inner, `class="ui-dock-grabber"`)
			assert.Contains(t, inner, `data-dock-toggle`)
			assert.Contains(t, inner, `ui-dock-toggle-chevron`)
			assert.NotContains(t, inner, `ui-dock-grabber-pill`)
			assert.Contains(t, inner, `aria-expanded="true"`)
			assert.Contains(t, inner, `data-track="dock-toggle"`)
			assert.Contains(t, inner, `hx-disinherit="*"`)
			assert.Contains(t, inner, `class="ui-dock-bar"`)
			assert.Contains(t, inner, `data-track="open-tray"`)
			assert.Contains(t, inner, `hx-get="/slips/1/tray"`)
			assert.Contains(t, inner, `class="ui-dock-slim"`)
			assert.Contains(t, inner, `ui-dock-open-pill`)
			assert.Contains(t, inner, `Open picks`)
			assert.Equal(t, 5, strings.Count(inner, `data-dock-tile="`),
				"eight legs keep five tiles and hand the last cell to the overflow tile")
			assert.Contains(t, inner, `data-dock-overflow="+3"`)
			assert.Contains(t, inner, `class="ui-dock-stub"`)
			stubStart := strings.Index(inner, `class="ui-dock-stub"`)
			require.NotEqual(t, -1, stubStart)
			stubOpenStart := strings.LastIndex(inner[:stubStart], "<span")
			require.GreaterOrEqual(t, stubOpenStart, 0)
			depth := 0
			stubEnd := -1
			for i := stubOpenStart; i < len(inner); {
				nextOpen := strings.Index(inner[i:], "<span")
				nextClose := strings.Index(inner[i:], "</span>")
				if nextClose == -1 {
					break
				}
				if nextOpen != -1 && nextOpen < nextClose {
					depth++
					i += nextOpen + len("<span")
					continue
				}
				depth--
				i += nextClose + len("</span>")
				if depth == 0 {
					stubEnd = i
					break
				}
			}
			require.Greater(t, stubEnd, stubOpenStart, "ui-dock-stub span closes cleanly")
			stubHTML := inner[stubOpenStart:stubEnd]
			assert.Contains(t, stubHTML, `class="ui-dock-open"`,
				"the open cue folds into the right stub column instead of taking its own row")
			assert.Contains(t, stubHTML, `class="ui-dock-open-pill"`)
			assert.Contains(t, inner, `data-payout`)
			assert.Contains(t, inner, `data-payout-profit`)
			assert.Contains(t, inner, `data-payout-label`)
		})
	}
}

func TestPickDockSignatureChangesOnAddRemoveAndSwap(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())

	getDock := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.String()
	}
	dockSig := func(body string) string {
		match := regexp.MustCompile(`data-dock-sig="([^"]*)"`).FindStringSubmatch(body)
		require.Len(t, match, 2, "expected data-dock-sig on #pick-dock")
		return match[1]
	}

	// Empty slip renders full default with empty signature.
	emptyBody := getDock()
	assert.Contains(t, emptyBody, `data-dock-state="full"`)
	assert.Empty(t, dockSig(emptyBody))

	// Add a leg.
	leg1 := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})
	addedBody := getDock()
	addedSig := dockSig(addedBody)
	assert.NotEmpty(t, addedSig)
	assert.Contains(t, addedBody, `data-dock-picked="1"`)

	// Repeat read without changing legs keeps the signature identical.
	assert.Equal(t, addedSig, dockSig(getDock()))

	// Updating line/odds (e.g., line sync) changes the signature.
	_, err := fixture.store.UpdateLeg(t.Context(), db.Leg{
		ID:         leg1.ID,
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -4.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-4.5),
		Odds:       -105,
	})
	require.NoError(t, err)
	syncedSig := dockSig(getDock())
	assert.NotEqual(t, addedSig, syncedSig)

	// Swapping to a new leg changes the signature (new ID) while count stays 1.
	require.NoError(t, fixture.store.DeleteLeg(t.Context(), leg1.ID))
	leg2 := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})
	swappedBody := getDock()
	swappedSig := dockSig(swappedBody)
	assert.NotEqual(t, syncedSig, swappedSig)
	assert.Contains(t, swappedBody, `data-dock-picked="1"`)

	// Remove the leg; signature returns to empty and picked count drops to 0.
	require.NoError(t, fixture.store.DeleteLeg(t.Context(), leg2.ID))
	removedBody := getDock()
	assert.Empty(t, dockSig(removedBody))
	assert.Contains(t, removedBody, `data-dock-picked="0"`)
}

func TestPickDockRendersFactorDotsBesideChance(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())

	// 0-leg dock omits the gauge and factor dots.
	emptyDock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(emptyDock, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, emptyDock.Code, emptyDock.Body.String())
	assert.NotContains(t, emptyDock.Body.String(), `data-dock-chance-gauge`)
	assert.NotContains(t, emptyDock.Body.String(), `data-dock-factor-dots`)
	assert.NotContains(t, emptyDock.Body.String(), `data-dock-dot`)

	// Add three legs in the same game that trigger a Red conflict and a Green stack.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -10.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-10.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Dawson Knox Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerID:   new("4430756"),
		PlayerName: new("Dawson Knox"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Odds:       240,
	})

	dock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(dock, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, dock.Code, dock.Body.String())
	body := html.UnescapeString(dock.Body.String())

	assert.NotContains(t, body, `data-dock-chance-gauge`)
	assert.NotContains(t, body, `data-dock-chance-bar`)
	assert.NotContains(t, body, `data-dock-factor-dots`)
	assert.Contains(t, body, `data-dock-dot="conflict"`)
	assert.Contains(t, body, `data-dock-dot="stack"`)

	// Also verify the vig drag factor dot renders when HasVigDrag is active.
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	vigDock, err := renderer.RenderPartial("pick-dock", webui.PickDockView{
		SlipID: 1,
		Picked: 2,
		Limit:  4,
		Legs: []webui.TrayLegView{
			{ID: 1, TileTop: "BUF", TileLine: "ML"},
		},
		Ticket: webui.TicketView{
			Legs:   []webui.TicketLegView{{TileTop: "BUF", TileLine: "ML", Percent: "28%", Band: 3, Mine: true}},
			Chance: "28%",
			Price:  "+250",
		},
		Breakdown: webui.SlipCompoundingView{
			Show:       true,
			Band:       2,
			FairPct:    28.5,
			HasVigDrag: true,
			RedCount:   1,
			GreenCount: 1,
		},
	})
	require.NoError(t, err)
	vigBody := string(vigDock)
	assert.Contains(t, vigBody, `>28%</span>`)
	assert.Contains(t, vigBody, `data-dock-dot="vig"`)
	assert.Contains(t, vigBody, `data-dock-dot="conflict"`)
	assert.Contains(t, vigBody, `data-dock-dot="stack"`)
}

func TestPickBoardCellsRenderSubtleBottomChanceMeter(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	pricedOut, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID: "priced-group",
		Options: []webui.PickRowView{
			{
				SlipID: 1,
				GameID: "g1",
				Market: "SPREAD",
				Team:   "BUF",
				Side:   "TEAM",
				Text:   "BUF -3.5",
				Price:  "-110",
				Odds:   -110,
				Review: webui.LegReviewView{
					Hit: webui.HitChanceView{
						Has:     true,
						Percent: "52%",
						Band:    2,
						ProbPct: 52.4,
					},
				},
			},
		},
	})
	require.NoError(t, err)
	pricedBody := string(pricedOut)
	assert.Contains(t, pricedBody, `data-cell-chance-meter`)
	assert.Contains(t, pricedBody, `width: 52.4%`)
	assert.Contains(t, pricedBody, `var(--chance-2-border)`)

	unpricedOut, err := renderer.RenderPartial("pick-line-group", webui.PickLineGroupView{
		ID: "unpriced-group",
		Options: []webui.PickRowView{
			{
				SlipID: 1,
				GameID: "g1",
				Market: "SPREAD",
				Team:   "KC",
				Side:   "TEAM",
				Text:   "KC +3.5",
				Price:  "—",
			},
		},
	})
	require.NoError(t, err)
	assert.NotContains(t, string(unpricedOut), `data-cell-chance-meter`)
}

func TestPickBoardTuckedAltDrawerAndPickedAltBar(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		// Primary PASS_YDS (245.5)
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -112,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -108,
			FetchedAt:  now,
		},
		// Exact-line DK ∩ FD alt PASS_YDS (199.5)
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -245,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -240,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(199.5),
			Price:      185,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(199.5),
			Price:      180,
			IsAlt:      true,
			FetchedAt:  now,
		},
		// FD-only alt PASS_YDS (224.5) must be excluded
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(224.5),
			Price:      -160,
			IsAlt:      true,
			FetchedAt:  now,
		},
		// Primary ANYTIME_TD + 2+ TDs (1.5) DK ∩ FD
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Price:      -120,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Line:       new(1.5),
			Price:      320,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "YES",
			Line:       new(1.5),
			Price:      340,
			IsAlt:      true,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// 1. Category view: tucked alt drawer on PASS_YDS and 2+ / 3+ TDs on ANYTIME_TD; FD-only 224.5 excluded.
	catPass := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=category&cat=passing").Body.String())
	assert.Contains(t, catPass, `data-alt-drawer`)
	assert.Contains(t, catPass, "Alt lines (1)")
	assert.Contains(t, catPass, "O 199.5")
	assert.Contains(t, catPass, `name="is_alt" value="1"`)
	assert.NotContains(t, catPass, "224.5")

	catTD := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=category&cat=tds").Body.String())
	assert.Contains(t, catTD, `data-alt-drawer`)
	assert.Contains(t, catTD, "2+ / 3+ TDs")
	assert.Contains(t, catTD, "2+ TDs")
	assert.Contains(t, catTD, "+340")

	// 2. Player view: also includes tucked alt drawers.
	playerPass := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=player&cat=passing").Body.String())
	assert.Contains(t, playerPass, `data-alt-drawer`)
	assert.Contains(t, playerPass, "Alt lines (1)")

	// 3. Grade view: remains primary-only.
	gradeBody := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=grade").Body.String())
	assert.NotContains(t, gradeBody, `data-alt-drawer`)
	assert.NotContains(t, gradeBody, "199.5")
	assert.NotContains(t, gradeBody, "2+ TDs")

	// 4. Picked alt leg: renders always-visible picked-alt bar, PUT swap on other rungs, and clean DELETE partial refresh.
	altLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(199.5),
		IsAlt:      true,
		Odds:       -240,
		Selection:  "Josh Allen Over 199.5 Pass Yds",
	})
	require.NoError(t, err)

	pickedCat := html.UnescapeString(
		pickDetail(t, fixture, "game="+game.ID+"&group=category&cat=passing").Body.String(),
	)
	assert.Contains(t, pickedCat, `data-picked-alt-bar`)
	assert.Contains(t, pickedCat, "Over 199.5")
	assert.Contains(t, pickedCat, "-240")
	assert.Contains(t, pickedCat, fmt.Sprintf(`hx-delete="/legs/%d?from=market"`, altLeg.ID))
	assert.Contains(t, pickedCat, fmt.Sprintf(`hx-put="/legs/%d"`, altLeg.ID))

	// Single-row HTMX DELETE from market view returns pick-line-group without picked-alt bar, keeping drawer.
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, nil, func() time.Time { return now })
	delReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=market", altLeg.ID),
		nil,
	)
	delReq.Header.Set("Hx-Request", "true")
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code)
	delBody := html.UnescapeString(delRec.Body.String())
	assert.Contains(t, delBody, `class="pick-line-group"`)
	assert.NotContains(t, delBody, `data-picked-alt-bar`)
	assert.Contains(t, delBody, `data-alt-drawer`)
	assert.Contains(t, delBody, "Alt lines (1)")
}

func TestPickSwapPreservesIsAltAtLegLimit(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -150,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -145,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -245,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(199.5),
			Price:      -240,
			IsAlt:      true,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// Fill the 1-leg slip so adding an alt line uses /pick/swap.
	existingLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -145,
		Selection:  "BUF ML",
	})
	require.NoError(t, err)

	catPass := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&group=category&cat=passing").Body.String())
	assert.Contains(t, catPass, `title="Swap into slip"`)
	assert.Contains(t, catPass, "is_alt=1")

	swapSheet := url.Values{
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market":      {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"199.5"},
		"odds":        {"-240"},
		"text":        {"Josh Allen Over 199.5 Pass Yds"},
		"is_alt":      {"1"},
	}
	sheet := httptest.NewRecorder()
	fixture.handler.ServeHTTP(sheet, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/swap?%s", fixture.slip.ID, swapSheet.Encode()),
		nil,
	))
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	assert.Contains(t, sheetBody, `name="is_alt" value="1"`)

	swap := url.Values{
		"from":        {"board"},
		"game":        {game.ID},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"199.5"},
		"odds":        {"-240"},
		"is_alt":      {"1"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", existingLeg.ID),
		strings.NewReader(swap.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.True(t, legs[0].IsAlt)
	require.NotNil(t, legs[0].Line)
	assert.InDelta(t, 199.5, *legs[0].Line, 0.001)
}

func TestPickDockAndTrayRenderPayoutPreview(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	gameA := addGame(t, fixture, gameKickoff())
	gameB, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "game-kc-den",
		WeekID:   fixture.week.ID,
		HomeTeam: "KC",
		AwayTeam: "DEN",
		Kickoff:  gameKickoff().Add(3 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	// Empty slip: omit payout preview in both dock and tray.
	emptyDock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(emptyDock, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, emptyDock.Code, emptyDock.Body.String())
	assert.NotContains(t, emptyDock.Body.String(), `data-dock-payout`)
	assert.NotContains(t, emptyDock.Body.String(), `data-dock-odds`)
	assert.NotContains(t, emptyDock.Body.String(), `class="ui-dock-tiles"`)
	assert.NotContains(t, emptyDock.Body.String(), `class="ui-dock-stub"`)

	emptyTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(emptyTray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, emptyTray.Code, emptyTray.Body.String())
	assert.NotContains(t, emptyTray.Body.String(), `data-payout`)
	assert.NotContains(t, emptyTray.Body.String(), `data-track="preview-stake"`)

	// Two legs on different games: +100 (2.0) * -110 (~1.9091) => +282 (~3.8182x, 26% implied).
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(gameA.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       100,
	})
	legB := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(gameB.ID),
		MarketType: "SPREAD",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Selection:  "KC -3.5",
		Line:       new(-3.5),
		Odds:       -110,
	})

	dock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(dock, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, dock.Code, dock.Body.String())
	dockBody := html.UnescapeString(dock.Body.String())
	assert.Contains(t, dockBody, `data-dock-tile`)
	assert.Contains(t, dockBody, `class="ui-dock-tile-top">BUF`)
	assert.Contains(t, dockBody, `class="ui-dock-stub"`)
	assert.Contains(t, dockBody, `+282`)
	assert.Contains(t, dockBody, `26% implied`)
	assert.Contains(t, visibleText(dockBody), `$10 profits $28.18`)
	assert.Contains(t, dockBody, `data-payout`)
	assert.Contains(t, dockBody, `data-payout-label`)
	assert.Contains(t, dockBody, `data-payout-profit`)

	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	trayBody := html.UnescapeString(tray.Body.String())
	assert.Contains(t, trayBody, `data-payout`)
	assert.NotContains(t, trayBody, `data-tray-payout`)
	assert.NotContains(t, trayBody, `data-payout-preview`)
	assert.Contains(t, trayBody, `data-payout-label`)
	assert.Contains(t, trayBody, `data-payout-profit`)
	assert.Contains(t, trayBody, `data-decimal-odds="3.818182"`)
	assert.Contains(t, visibleText(trayBody), `$10 profits $28.18`)
	assert.NotContains(t, trayBody, `$38.18 back`)
	assert.NotContains(t, trayBody, `3.82x`)
	assert.NotContains(t, trayBody, ">Your picks<", "the tray drops the reply header")
	assert.NotContains(t, trayBody, `ui-ticket-header`)
	assert.Less(t, strings.Index(trayBody, `data-payout`), strings.Index(trayBody, `ui-ticket-rows`),
		"the sheet opens with the two numbers and stake chips")
	assert.Contains(t, trayBody, `data-tray-progress`)
	assert.Greater(t, strings.Index(trayBody, `data-tray-progress`), strings.Index(trayBody, `ui-ticket-rows`),
		"progress sits below the legs")
	assert.Contains(t, trayBody, `26% implied`)
	assert.Contains(t, trayBody, `data-payout-stake="5"`)
	assert.Contains(t, trayBody, `data-payout-stake="10"`)
	assert.Contains(t, trayBody, `data-payout-stake="25"`)
	assert.Contains(t, trayBody, `data-payout-stake="50"`)
	assert.Contains(t, trayBody, `data-track="preview-stake"`)
	assert.NotContains(t, trayBody, `data-sgp-straight-math-note`)

	// Same-game legs carry the point once in the cut receipt's notes.
	require.NoError(t, fixture.store.DeleteLeg(t.Context(), legB.ID))
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(gameA.ID),
		MarketType: "TOTAL",
		Team:       new("BUF"),
		Side:       new("OVER"),
		Selection:  "Over 47.5",
		Line:       new(47.5),
		Odds:       -110,
	})
	sgpTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(sgpTray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, sgpTray.Code, sgpTray.Body.String())
	sgpBody := html.UnescapeString(sgpTray.Body.String())
	assert.NotContains(t, sgpBody, `data-sgp-straight-math-note`)
	assert.Contains(t, sgpBody, `data-book-cut-notes`)
	assert.Contains(t, sgpBody, "Books pay less on same-game combos, so the real cut is probably higher.")

	// Prior saved wager stake overrides the default $10 preview stake.
	priorSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Prior Week",
		db.SlateScopeSundayMain,
		2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertWager(t.Context(), db.Wager{
		SlipID: priorSlip.ID,
		UserID: fixture.user.ID,
		Stake:  25,
		Odds:   200,
	})
	require.NoError(t, err)

	wagerDock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(wagerDock, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, wagerDock.Code, wagerDock.Body.String())
	assert.Contains(t, visibleText(html.UnescapeString(wagerDock.Body.String())), `$25 profits $70.45`)

	wagerTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(wagerTray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, wagerTray.Code, wagerTray.Body.String())
	wagerTrayBody := html.UnescapeString(wagerTray.Body.String())
	assert.Contains(t, visibleText(wagerTrayBody), `$25 profits $70.45`)
	assert.NotContains(t, wagerTrayBody, `$95.45 back`)
	assert.Regexp(t, `data-payout-stake="25"\s+data-track="preview-stake"\s+aria-pressed="true"`, wagerTrayBody)

	// Unpriced leg omits payout preview and data-decimal-odds.
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	unpricedTray, err := renderer.RenderPartial("pick-tray", webui.PickDockView{
		SlipID: fixture.slip.ID,
		Picked: 1,
		Limit:  4,
		Legs: []webui.TrayLegView{
			{ID: 99, Selection: "Unpriced leg", Odds: "0"},
		},
	})
	require.NoError(t, err)
	assert.NotContains(t, string(unpricedTray), `data-payout-label`)
	assert.NotContains(t, string(unpricedTray), `data-decimal-odds`)
}

func TestPickTrayBankrollSuggestionChip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       264,
	})

	getTray := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	before := getTray()
	assert.NotContains(t, before, `data-tray-bankroll`)
	assert.NotContains(t, before, `Suggested:`)

	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	kelly := getTray()
	assert.Contains(t, kelly, `data-tray-bankroll`)
	assert.Contains(t, kelly, `data-payout-stake="6"`)
	assert.Contains(t, kelly, `data-track="preview-stake"`)
	assert.Contains(t, kelly, `Suggested: $6`)
	assert.Contains(t, kelly, `title="Suggested: $6 · 0.6u"`)
	assert.Contains(t, kelly, `data-limit-active="false"`)
	assert.NotContains(t, kelly, `left in your`)
	assert.NotContains(t, kelly, `Heads up:`)

	rec = putForm(t, fixture.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"horizon"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
		"limit_kind":     {"spend"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	horizon := getTray()
	assert.Contains(t, horizon, `data-payout-stake="100"`)
	assert.Contains(t, horizon, `Suggested: $100`)
	assert.Contains(t, horizon, `title="Suggested: $100/bet · $200/wk to last 1 wk"`)
}

func TestPickTrayBankrollLimitHeadroomAndHeadsUp(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       -110,
	})
	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	saveLimit := func(amount string) {
		rec := putForm(t, fixture.handler, "/bankroll/settings", url.Values{
			"sizing_mode":    {"kelly"},
			"base_unit_pct":  {"5"},
			"horizon_period": {"week"},
			"bets_per_week":  {"2"},
			"limit_period":   {"week"},
			"limit_kind":     {"spend"},
			"limit_amount":   {amount},
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}
	saveLimit("100")

	// A prior slip's wager counts toward this week's spend limit while the
	// tray's own preview stake is the candidate on the current slip.
	priorSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Prior Week",
		db.SlateScopeSundayMain,
		2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertWager(t.Context(), db.Wager{
		SlipID: priorSlip.ID,
		UserID: fixture.user.ID,
		Stake:  10,
		Odds:   100,
	})
	require.NoError(t, err)

	getTray := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	headroom := getTray()
	assert.Contains(t, headroom, `data-tray-bankroll`)
	assert.Contains(t, headroom, `data-limit-active="true"`)
	assert.Contains(t, headroom, `data-limit-period="week"`)
	assert.Contains(t, headroom, `data-limit-kind="spend"`)
	assert.Contains(t, headroom, `data-limit-amount="100.00"`)
	assert.Contains(t, headroom, `data-limit-used="10.00"`)
	assert.Contains(t, headroom, `$80 left in your weekly spend limit.`)

	saveLimit("25")
	near := getTray()
	assert.Contains(t, near, `Heads up: that's 80% of your weekly spend limit ($20 of $25).`)

	saveLimit("15")
	over := getTray()
	assert.Contains(t, over, `Heads up: that's $5 past your weekly spend limit ($20 of $15).`)
}

func TestPickTrayBankrollSuggestionUsesOnlyViewerLegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	partner, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Grace", "grace@example.com", "google-grace", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, partner.ID))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     partner.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Over 47.5",
		Odds:       500,
	})

	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `Suggested: $10`)
	assert.Contains(t, body, `data-payout-stake="10"`)
	assert.NotContains(t, body, `Suggested: $3`)
}

func TestPickDetailCategorySwitchSkipsHighlightsAndReusesCache(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// All overview (empty cat) builds the Game shelf and populates the game cache.
	allRec := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, allRec.Code, allRec.Body.String())
	assert.Contains(t, allRec.Body.String(), `data-featured-shelf="game_best_fits"`)
	hits, misses := fixture.board.GameCacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)

	// Narrowed category taps reuse the cached board/signals and skip the shelf.
	for _, cat := range []string{"passing", "rushing", "receiving"} {
		rec := get(fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=%s", fixture.slip.ID, game.ID, cat))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.NotContains(
			t,
			rec.Body.String(),
			`data-featured-shelf="game_best_fits"`,
			"cat=%s should skip the shelf",
			cat,
		)
	}
	hits, misses = fixture.board.GameCacheStats()
	assert.Equal(t, uint64(3), hits)
	assert.Equal(t, uint64(1), misses)

	// The dedicated /highlights endpoint continues to render starter highlights.
	hlRec := get(fmt.Sprintf("/slips/%d/highlights?game=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, hlRec.Code, hlRec.Body.String())
	assert.Contains(t, hlRec.Body.String(), "data-quick-picks")
}

func BenchmarkPickDetailCategorySwitch(b *testing.B) {
	ctx := b.Context()
	sqlDB, err := db.Open(filepath.Join(b.TempDir(), "bench.db"))
	require.NoError(b, err)
	b.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(b, db.Migrate(ctx, sqlDB))
	store := db.NewStore(sqlDB)
	renderer, err := sharedTestRenderer()
	require.NoError(b, err)

	now := func() time.Time { return gameKickoff().Add(-24 * time.Hour) }
	user, err := store.CreateUserWithIdentity(ctx, "Bench User", "bench@example.com", "google-bench", "")
	require.NoError(b, err)
	group, err := store.Create(ctx, user.ID, "Bench Group")
	require.NoError(b, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(b, err)
	slip, err := store.CreateSlip(
		ctx, group.ID, week.ID, nil, "Bench Slip", db.SlateScopeFullWeek, 2, []int64{user.ID},
	)
	require.NoError(b, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "401772001",
		WeekID:   week.ID,
		AwayTeam: "BAL",
		HomeTeam: "BUF",
		AwayName: "Baltimore Ravens",
		HomeName: "Buffalo Bills",
		Kickoff:  gameKickoff(),
		Status:   db.GameScheduled,
	})
	require.NoError(b, err)

	fetchedAt := now()
	rows := make([]db.Odds, 0, 20)
	for i := range 5 {
		player := fmt.Sprintf("Player %d", i)
		line := 45.5 + float64(i)*10
		rows = append(rows,
			db.Odds{
				GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS",
				PlayerName: player, Side: "OVER",
				Line: new(line), Price: -105, FetchedAt: fetchedAt,
			},
			db.Odds{
				GameID: game.ID, Book: "fanduel", MarketType: "PASS_YDS",
				PlayerName: player, Side: "OVER",
				Line: new(line), Price: -115, FetchedAt: fetchedAt,
			},
			db.Odds{
				GameID: game.ID, Book: "draftkings", MarketType: "RUSH_YDS",
				PlayerName: player, Side: "OVER",
				Line: new(line), Price: -105, FetchedAt: fetchedAt,
			},
			db.Odds{
				GameID: game.ID, Book: "fanduel", MarketType: "RUSH_YDS",
				PlayerName: player, Side: "OVER",
				Line: new(line), Price: -115, FetchedAt: fetchedAt,
			},
		)
	}
	_, err = store.UpsertOdds(ctx, rows)
	require.NoError(b, err)

	boardLoader := board.NewLoader(store)
	hub := &live.Hub{}
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:       store,
		Board:       boardLoader,
		Slips:       slips.New(store, hub, now),
		Stream:      live.NewStream(hub, func(int64) bool { return false }),
		ReplayCache: replay.NewCache(),
		Now:         now,
	})

	cats := []string{"passing", "rushing"}
	warm := httptest.NewRecorder()
	handler.ServeHTTP(warm, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=passing", slip.ID, game.ID), nil,
	))
	require.Equal(b, http.StatusOK, warm.Code)

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			ctx, http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/detail?game=%s&cat=%s", slip.ID, game.ID, cats[i%len(cats)]),
			nil,
		)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("unexpected status %d", rec.Code)
		}
	}
}

func TestPickDetailHighlightsAndFiltersPromisingPicks(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)

	// Unfiltered detail highlights Promising Picks and shows the filter chip with count.
	body := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID).Body.String())
	assert.Contains(t, body, `data-promising-pick`)
	chip := anchorContaining(t, body, `data-promising-filter`)
	assert.Contains(t, chip, "pr=1")
	assert.Contains(t, chip, `aria-pressed="false"`)
	assert.Contains(t, visibleText(chip), "Promising")
	assert.Contains(t, visibleText(chip), "1")

	// Filtering with pr=1 keeps only Promising Picks legs.
	filtered := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&pr=1").Body.String())
	activeChip := anchorContaining(t, filtered, `data-promising-filter`)
	assert.Contains(t, activeChip, `aria-pressed="true"`)
	assert.NotContains(t, activeChip, "pr=1", "tapping active filter clears it")
	assert.Contains(t, filtered, "Khalil Shakir", "the promising prop stays visible")
	assert.NotContains(t, filtered, "BUF ML", "non-promising game lines are filtered out")
	assert.NotContains(t, filtered, "MIA ML", "non-promising game lines are filtered out")
	assert.NotContains(t, filtered, `name="sig"`, "retired sig param stays gone")

	// Combining pr=1 with a market tab that has none shows a clear empty state.
	empty := html.UnescapeString(pickDetail(t, fixture, "game="+game.ID+"&cat=lines&pr=1").Body.String())
	assert.Contains(t, empty, `data-promising-empty`)
	assert.Contains(t, empty, "Clear filter")
}
