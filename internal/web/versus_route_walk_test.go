package web_test

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

// TestVersusHiddenLegLeaksOnNoSlipOrLegRoute walks every registered GET route
// as the opponent on an unrevealed Versus slip. Then it reveals the slip and
// checks the same walk sees the leg on the slip page, so the secret checks can
// fail.
func TestVersusHiddenLegLeaksOnNoSlipOrLegRoute(t *testing.T) {
	t.Parallel()

	const (
		hiddenSelection = "Ada Secret Pick"
		hiddenPlayer    = "Zelda Secret"
		hiddenPlayerID  = "espn-secret-player"
		hiddenLine      = "987.5"
		publicPlayerID  = "espn-public-player"
	)

	f := newVersusLobbyFixture(t)
	require.NoError(t, f.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{{
		AthleteID: publicPlayerID,
		Team:      "BUF",
		FullName:  "Public Player",
		NormName:  db.NormalizePlayerName("Public Player"),
		Position:  "WR",
		UpdatedAt: f.now,
	}}))

	slip := f.createVersusSlip(t, 1)
	hidden, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "REC_YDS",
		Team:       new("BUF"),
		PlayerName: new(hiddenPlayer),
		PlayerID:   new(hiddenPlayerID),
		Side:       new("OVER"),
		Line:       new(987.5),
		Selection:  hiddenSelection,
		Odds:       -110,
	})
	require.NoError(t, err)

	opponent := f.handlerAs(f.ben)
	slipPattern := "/slips/{id}"
	seed := routeWalkSeed{
		slipID:      slip.ID,
		legID:       hidden.ID,
		gameID:      f.game1.ID,
		playerID:    publicPlayerID,
		groupID:     f.group.ID,
		userID:      f.ada.ID,
		inviteToken: f.group.InviteToken,
	}

	responses := walkGETRoutes(t, opponent, seed)
	for pattern, response := range responses {
		for _, secret := range []string{hiddenSelection, hiddenPlayer, hiddenPlayerID, hiddenLine} {
			assert.NotContains(
				t,
				response.body,
				secret,
				"hidden leg value %q leaked on GET %s (status %d)",
				secret,
				pattern,
				response.status,
			)
		}
	}
	require.Equal(t, http.StatusOK, responses[slipPattern].status)

	// Move the clock past the first kickoff so the Versus slip reveals.
	f.now = f.game1.Kickoff.Add(time.Minute)
	responses = walkGETRoutes(t, opponent, seed)
	require.Equal(t, http.StatusOK, responses[slipPattern].status)
	assert.Contains(
		t,
		responses[slipPattern].body,
		hiddenSelection,
		"revealed slip page shows the opponent leg, proving the walk can see leaks",
	)
}

type routeWalkSeed struct {
	slipID      int64
	legID       int64
	gameID      string
	playerID    string
	groupID     int64
	userID      int64
	inviteToken string
}

type routeWalkResponse struct {
	status int
	body   string
}

func walkGETRoutes(
	t *testing.T,
	handler http.Handler,
	seed routeWalkSeed,
) map[string]routeWalkResponse {
	t.Helper()

	routes := scanGETRoutes(t)
	responses := make(map[string]routeWalkResponse, len(routes))
	for pattern := range routes {
		path := fillGETRoute(t, pattern, seed)
		if strings.HasSuffix(pattern, "/events") {
			ctx, cancel := context.WithCancel(t.Context())
			recorder := &cancelOnFlushRecorder{
				ResponseRecorder: httptest.NewRecorder(),
				cancel:           cancel,
			}
			request := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			handler.ServeHTTP(recorder, request)
			cancel()
			responses[pattern] = routeWalkResponse{
				status: recorder.Code,
				body:   recorder.Body.String(),
			}
			continue
		}

		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		handler.ServeHTTP(recorder, request)
		responses[pattern] = routeWalkResponse{
			status: recorder.Code,
			body:   recorder.Body.String(),
		}
	}
	return responses
}

// cancelOnFlushRecorder stops an SSE handler on its first flush so the route
// walk can read the opening frame without waiting for the stream deadline.
type cancelOnFlushRecorder struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (r *cancelOnFlushRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.cancel()
}

func scanGETRoutes(t *testing.T) map[string]string {
	t.Helper()

	var files []string
	addDir := func(dir string) {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			files = append(files, filepath.Join(dir, name))
		}
	}
	addDir(".")
	addDir(filepath.Join("..", "groups"))
	addDir(filepath.Join("..", "..", "cmd", "server"))

	routes := make(map[string]string)
	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		require.NoError(t, err)

		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (selector.Sel.Name != "HandleFunc" && selector.Sel.Name != "Handle") {
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			raw, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			method, pattern, ok := strings.Cut(raw, " ")
			if !ok || method != http.MethodGet {
				return true
			}
			position := fset.Position(call.Pos())
			routes[pattern] = fmt.Sprintf("%s:%d", filepath.Base(position.Filename), position.Line)
			return true
		})
	}
	require.NotEmpty(t, routes)
	return routes
}

func fillGETRoute(t *testing.T, pattern string, seed routeWalkSeed) string {
	t.Helper()

	path := pattern
	if path == "/{$}" {
		path = "/"
	}
	switch {
	case strings.Contains(pattern, "/slips/"):
		path = strings.ReplaceAll(path, "/{id}", fmt.Sprintf("/%d", seed.slipID))
	case strings.HasPrefix(pattern, "/legs/"):
		path = strings.ReplaceAll(path, "/{id}", fmt.Sprintf("/%d", seed.legID))
	case strings.HasPrefix(pattern, "/groups/"):
		path = strings.ReplaceAll(path, "/{id}", fmt.Sprintf("/%d", seed.groupID))
	case strings.HasPrefix(pattern, "/games/"):
		path = strings.ReplaceAll(path, "/{id}", "/"+seed.gameID)
	case strings.HasPrefix(pattern, "/research/games/"):
		path = strings.ReplaceAll(path, "/{id}", "/"+seed.gameID)
	case strings.HasPrefix(pattern, "/record/members/"):
		path = strings.ReplaceAll(path, "/{id}", fmt.Sprintf("/%d", seed.userID))
	}
	path = strings.ReplaceAll(path, "/{playerID}", "/"+seed.playerID)
	path = strings.ReplaceAll(path, "/{espnID}", "/"+seed.playerID)
	path = strings.ReplaceAll(path, "/{part}", "/week")
	path = strings.ReplaceAll(path, "/{token}", "/"+seed.inviteToken)
	path = strings.ReplaceAll(path, "/{file}", "/screenshot.png")
	path = strings.ReplaceAll(path, "/{path...}", "/placeholder")
	require.NotContains(t, path, "{", "route %q has an unhandled placeholder", pattern)

	query := url.Values{}
	query.Set("leg_id", strconv.FormatInt(seed.legID, 10))
	query.Set("slip_id", strconv.FormatInt(seed.slipID, 10))
	query.Set("slip", strconv.FormatInt(seed.slipID, 10))
	query.Set("game_id", seed.gameID)
	return path + "?" + query.Encode()
}
