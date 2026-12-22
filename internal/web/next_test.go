package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// hubNow is the injected clock the hub tests run on: Sunday at noon UTC.
var hubNow = time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)

// hubFixture builds a slip fixture on the fixed hub clock.
func hubFixture(t *testing.T, legsPerMember int) *slipFixture {
	t.Helper()

	return newSlipFixtureAt(t, legsPerMember, func() time.Time { return hubNow })
}

// hubBody serves the hub and returns its body.
func hubBody(t *testing.T, fixture *slipFixture, slipID int64) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", slipID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)
	return recorder.Body.String()
}

// addStepLeg writes one leg straight through the store. The step function
// only counts legs, so the market does not matter.
func addStepLeg(t *testing.T, fixture *slipFixture, userID int64) db.Leg {
	t.Helper()

	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     userID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	return leg
}

// addSam puts a second person in the group and on the slip.
func addSam(t *testing.T, fixture *slipFixture) db.User {
	t.Helper()

	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), sam.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))
	return sam
}

func TestHubBannerPicksAndShowsTheDeadline(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	kickoff := hubNow.Add(90 * time.Minute)
	addGame(t, fixture, kickoff)

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.Contains(t, body, "Pick 2 more")
	assert.Contains(t, body, "Pick your legs")
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d/pick"`, fixture.slip.ID))
	assert.Contains(t, body, "Picks close for MIA @ BUF at")
	assert.Contains(t, body, fmt.Sprintf(`datetime="%s"`, kickoff.Format(time.RFC3339)))
}

func TestHubBannerAsksToFinalize(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	addStepLeg(t, fixture, fixture.user.ID)
	addStepLeg(t, fixture, fixture.user.ID)

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.Contains(t, body, "Ready to finalize")
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/finalize"`, fixture.slip.ID))
	assert.Contains(t, body, "Finalize slip")
}

func TestHubBannerWaitsOnTheRest(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	addSam(t, fixture)
	addStepLeg(t, fixture, fixture.user.ID)
	addStepLeg(t, fixture, fixture.user.ID)

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.Contains(t, body, "Waiting on Sam")
	assert.NotContains(t, body, fmt.Sprintf(`hx-post="/slips/%d/finalize"`, fixture.slip.ID),
		"a waiting viewer has no finalize action")
}

func TestHubBannerOmittedOnceLockedPreKickoff(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	sam := addSam(t, fixture)
	addStepLeg(t, fixture, fixture.user.ID)
	addStepLeg(t, fixture, fixture.user.ID)
	addStepLeg(t, fixture, sam.ID)
	addStepLeg(t, fixture, sam.ID)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.NotContains(t, body, "Ready to place")
	assert.NotContains(t, body, "ui-next-card")
	assert.Contains(t, body, `id="slip-export"`)
}

func TestHubBannerShowsTheGrade(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 1)
	addStepLeg(t, fixture, fixture.user.ID)
	require.NoError(t, fixture.store.SetSlipGrade(
		t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.NotContains(t, body, "ui-next-card", "graded slips drop the Next banner")
	assert.NotContains(t, body, "This slip is graded.")
	assert.NotContains(t, body, "Placed 0 of 1", "graded slips drop stale pre-game placement metadata")
	assert.Contains(t, body, "WON")
	assert.NotContains(t, body, fmt.Sprintf(`href="/slips/%d/pick"`, fixture.slip.ID),
		"a graded slip has no pick action")
}

func TestHubBannerClosesWhenEveryGameStarted(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	addGame(t, fixture, hubNow.Add(-2*time.Hour))

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.Contains(t, body, "Picks are closed")
	assert.Contains(t, body, "Every game this week has kicked off.")
	assert.NotContains(t, body, fmt.Sprintf(`href="/slips/%d/pick"`, fixture.slip.ID))
}

func TestHubBannerLetsAGroupMemberJoin(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	sam := addSam(t, fixture)
	other, err := fixture.store.CreateSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, nil, "Sam's slip", db.SlateScopeSundayMain, 2, []int64{sam.ID})
	require.NoError(t, err)

	body := hubBody(t, fixture, other.ID)
	assert.Contains(t, body, "Join this slip")
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/members"`, other.ID))
	assert.Contains(t, body, fmt.Sprintf(`name="user_id" value="%d"`, fixture.user.ID))

	joined := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/members", other.ID), url.Values{
		"user_id": {strconv.FormatInt(fixture.user.ID, 10)},
	})
	require.Equal(t, http.StatusOK, joined.Code, joined.Body.String())
	assert.Contains(t, joined.Body.String(), "Pick 2 more", "joining moves the viewer on to picking")
}

func TestHubBannerHidesTheDeadlineOnceFinalized(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 1)
	addGame(t, fixture, hubNow.Add(90*time.Minute))
	addStepLeg(t, fixture, fixture.user.ID)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	body := hubBody(t, fixture, fixture.slip.ID)

	assert.NotContains(t, body, "Ready to place")
	assert.NotContains(t, body, "Picks close for")
}

// TestHubEmbedsTheExportFooterOnceEveryoneLocks checks that a pre-kickoff
// locked slip renders #slip-export inside the unified #slip-panel card with its
// prices note and no Next banner.
func TestHubEmbedsTheExportFooterOnceEveryoneLocks(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	exportRows(t, fixture.store, game.ID)
	addExportLeg(t, fixture, url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"selection":   {"BUF ML"},
		"odds":        {"-110"},
	})
	lockSlip(t, fixture)

	body := html.UnescapeString(hubBody(t, fixture, fixture.slip.ID))

	assert.NotContains(t, body, "Ready to place")
	assert.Contains(t, body, "1 leg")
	assert.NotContains(t, body, "1 member")
	assert.Contains(t, body, "Prices may have moved since")
	assert.Contains(t, body, exportFetched.Format("3:04 PM")+" UTC")
	assert.NotContains(t, body, "Links as of")
	assert.Less(t,
		strings.Index(body, `id="slip-panel"`),
		strings.Index(body, `id="slip-export"`),
		"the export footer sits inside the unified slip panel")
}

// TestHubNudgesThePeopleStillPicking checks the waiting step's share-sheet
// button carries the slip, the deadline, and the slip's path for the browser to
// build the message.
func TestHubNudgesThePeopleStillPicking(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 1)
	kickoff := hubNow.Add(90 * time.Minute)
	addGame(t, fixture, kickoff)
	addSam(t, fixture)
	addStepLeg(t, fixture, fixture.user.ID)

	body := html.UnescapeString(hubBody(t, fixture, fixture.slip.ID))

	assert.Contains(t, body, "Waiting on Sam")
	assert.Contains(t, body, "Nudge Sam")
	assert.Contains(t, body, `data-nudge-slip="Week 9"`)
	assert.Contains(t, body, fmt.Sprintf(`data-nudge-path="/slips/%d"`, fixture.slip.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-nudge-close="%s"`, kickoff.Format(time.RFC3339)))
}

// TestHubSaysClosedWhenAMemberNeverFinished checks the empty state at the end
// of a week: someone short of legs cannot catch up, so the banner says the
// picks are closed instead of waiting on a pick that cannot arrive.
func TestHubSaysClosedWhenAMemberNeverFinished(t *testing.T) {
	t.Parallel()

	fixture := hubFixture(t, 1)
	addGame(t, fixture, hubNow.Add(-2*time.Hour))
	addSam(t, fixture)
	addStepLeg(t, fixture, fixture.user.ID)

	body := html.UnescapeString(hubBody(t, fixture, fixture.slip.ID))

	assert.Contains(t, body, "Picks are closed")
	assert.Contains(t, body, "Sam never finished picking, so this slip can't be finalized this week.")
	assert.NotContains(t, body, "Nudge Sam", "a pick that can never arrive is not a nudge")
	assert.NotContains(t, body, fmt.Sprintf(`href="/slips/%d/pick"`, fixture.slip.ID))
}
