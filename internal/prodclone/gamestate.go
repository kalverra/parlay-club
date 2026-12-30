package prodclone

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// gameLength is how long after kickoff a game counts as settled. Games rarely
// run past three and a half hours, and a rewound stage must not keep a game
// live that production already finished.
const gameLength = 225 * time.Minute

// gamePhase is where one game sits at the stage clock.
type gamePhase int

const (
	phaseScheduled gamePhase = iota
	phaseLive
	phaseFinal
	// phaseUnchanged covers a game outside the rewound week that is in play at
	// the stage clock. Its row and its legs keep production's state, because a
	// clone only rebuilds the week it was asked for.
	phaseUnchanged
)

// gameState is one game's row values at the stage clock.
type gameState struct {
	Phase gamePhase
	// Period and Clock are set only for a live game.
	Period *int
	Clock  *string
	// HomeScore and AwayScore are set only for a live game.
	HomeScore *int
	AwayScore *int
	// ClockSource is "prod" when production's own live-chance snapshots gave
	// the game clock, "model" when the elapsed-time model did, and empty
	// otherwise.
	ClockSource string
}

// scoringPlay is one scoring play from an archived ESPN game summary. The
// scores are cumulative after the play, so the last play at or before a game
// clock gives that clock's score.
type scoringPlay struct {
	Period struct {
		Number int `json:"number"`
	} `json:"period"`
	Clock struct {
		Value float64 `json:"value"`
	} `json:"clock"`
	AwayScore int `json:"awayScore"`
	HomeScore int `json:"homeScore"`
}

type summaryScoringPlays struct {
	ScoringPlays []scoringPlay `json:"scoringPlays"`
}

// deriveGameState places one game of the rewound week at the stage clock.
func deriveGameState(
	ctx context.Context,
	database *sql.DB,
	store *db.Store,
	game db.Game,
	now time.Time,
) (gameState, error) {
	if now.Before(game.Kickoff) {
		return gameState{Phase: phaseScheduled}, nil
	}
	if !now.Before(game.Kickoff.Add(gameLength)) {
		return gameState{Phase: phaseFinal}, nil
	}

	period, seconds, source, err := liveClock(ctx, database, game, now)
	if err != nil {
		return gameState{}, err
	}
	home, away, err := scoreAtClock(ctx, store, game.ID, period, seconds)
	if err != nil {
		return gameState{}, err
	}

	clock := formatClock(seconds)
	return gameState{
		Phase:       phaseLive,
		Period:      &period,
		Clock:       &clock,
		HomeScore:   &home,
		AwayScore:   &away,
		ClockSource: source,
	}, nil
}

// snapshotFreshness bounds how old a recorded live-chance snapshot may be and
// still speak for a game's clock. A leg that has already cashed or busted stops
// recording, so its last snapshot can sit a quarter or more behind the game.
const snapshotFreshness = 15 * time.Minute

// liveClock returns the period and seconds remaining for a game in play.
// Production's recorded live-chance snapshots carry the real game clock, so a
// recent one wins. A game nobody has a pick on, or one whose picks stopped
// recording, falls back to a clock model.
func liveClock(
	ctx context.Context,
	database *sql.DB,
	game db.Game,
	now time.Time,
) (period, seconds int, source string, err error) {
	var label string
	row := database.QueryRowContext(ctx, `
		SELECT s.clock_label
		FROM live_prob_snapshots s
		JOIN legs l ON l.id = s.leg_id
		WHERE l.game_id = ?
			AND s.recorded_at <= ?
			AND s.recorded_at >= ?
			AND s.clock_label LIKE 'Q%'
		ORDER BY s.recorded_at DESC, s.id DESC
		LIMIT 1`, game.ID, stamp(now), stamp(now.Add(-snapshotFreshness)))
	if err := row.Scan(&label); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, "", fmt.Errorf("read recorded game clock for %s: %w", game.ID, err)
	}
	if parsedPeriod, parsedSeconds, ok := parseClockLabel(label); ok {
		return parsedPeriod, parsedSeconds, "prod", nil
	}
	period, seconds = modelClock(now.Sub(game.Kickoff))
	return period, seconds, "model", nil
}

// parseClockLabel reads a recorded game clock such as "Q3 4:12".
func parseClockLabel(label string) (period, seconds int, ok bool) {
	fields := strings.Fields(strings.TrimSpace(label))
	if len(fields) != 2 || !strings.HasPrefix(fields[0], "Q") {
		return 0, 0, false
	}
	period, err := strconv.Atoi(strings.TrimPrefix(fields[0], "Q"))
	if err != nil || period < 1 {
		return 0, 0, false
	}
	minutes, secondsPart, found := strings.Cut(fields[1], ":")
	if !found {
		return 0, 0, false
	}
	m, err := strconv.Atoi(minutes)
	if err != nil || m < 0 {
		return 0, 0, false
	}
	s, err := strconv.Atoi(secondsPart)
	if err != nil || s < 0 || s > 59 {
		return 0, 0, false
	}
	if total := m*60 + s; total > 900 {
		return 0, 0, false
	}
	return period, m*60 + s, true
}

// modelClock maps real time since kickoff onto a game clock. It only runs for
// games production recorded no clock for, so it only has to be plausible: a
// quarter takes about 35 real minutes, halftime about 15.
func modelClock(elapsed time.Duration) (period, seconds int) {
	minutes := elapsed.Minutes()
	switch {
	case minutes < 35:
		return quarterClock(1, minutes, 0, 35)
	case minutes < 78:
		return quarterClock(2, minutes, 35, 78)
	case minutes < 95:
		return 3, 900
	case minutes < 130:
		return quarterClock(3, minutes, 95, 130)
	case minutes < 172:
		return quarterClock(4, minutes, 130, 172)
	default:
		return 4, 0
	}
}

func quarterClock(period int, minutes, start, end float64) (int, int) {
	progress := (minutes - start) / (end - start)
	remaining := int(math.Round(900 * (1 - progress)))
	return period, min(max(remaining, 0), 900)
}

// formatClock renders seconds remaining as mm:ss.
func formatClock(seconds int) string {
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// scoreAtClock sums the archived scoring plays that had happened by the given
// game clock. A game with no archived summary scores 0-0, which is what a
// scoreless game shows.
func scoreAtClock(
	ctx context.Context,
	store *db.Store,
	gameID string,
	period int,
	seconds int,
) (home, away int, err error) {
	plays, err := scoringPlays(ctx, store, gameID)
	if err != nil {
		return 0, 0, err
	}
	found := false
	newestPeriod, newestClock := 0, 0.0
	for _, play := range plays {
		if play.Period.Number > period {
			continue
		}
		if play.Period.Number == period && int(play.Clock.Value) < seconds {
			continue // scored after the stage clock
		}
		// The latest play in game time is the one in the highest period with
		// the least time left on the clock.
		if found && (play.Period.Number < newestPeriod ||
			(play.Period.Number == newestPeriod && play.Clock.Value > newestClock)) {
			continue
		}
		found = true
		newestPeriod, newestClock = play.Period.Number, play.Clock.Value
		home, away = play.HomeScore, play.AwayScore
	}
	return home, away, nil
}

// scoringPlays reads one game's archived ESPN summary.
func scoringPlays(ctx context.Context, store *db.Store, gameID string) ([]scoringPlay, error) {
	response, ok, err := store.LatestAPIResponse(ctx, db.ArchiveSummaryKey(gameID))
	if err != nil {
		return nil, fmt.Errorf("find archived summary for %s: %w", gameID, err)
	}
	if !ok {
		return nil, nil
	}
	body, err := store.APIResponseBody(ctx, response.BodySHA256)
	if err != nil {
		return nil, fmt.Errorf("read archived summary for %s: %w", gameID, err)
	}
	var parsed summaryScoringPlays
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse archived summary for %s: %w", gameID, err)
	}
	return parsed.ScoringPlays, nil
}

// legStatesByLeg reads the latest recorded live-chance state per leg at or
// before the stage clock. This is how a rewound stage knows a player's prop
// had already cashed or busted.
func legStatesByLeg(ctx context.Context, database *sql.DB, now time.Time) (map[int64]string, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT s.leg_id, s.state
		FROM live_prob_snapshots s
		JOIN (
			SELECT leg_id, MAX(recorded_at) AS newest
			FROM live_prob_snapshots
			WHERE leg_id IS NOT NULL AND recorded_at <= ?
			GROUP BY leg_id
		) latest ON latest.leg_id = s.leg_id AND latest.newest = s.recorded_at
		WHERE s.leg_id IS NOT NULL`, stamp(now))
	if err != nil {
		return nil, fmt.Errorf("read recorded leg states: %w", err)
	}
	defer func() { _ = rows.Close() }()

	states := make(map[int64]string)
	for rows.Next() {
		var legID int64
		var state string
		if err := rows.Scan(&legID, &state); err != nil {
			return nil, fmt.Errorf("scan recorded leg state: %w", err)
		}
		states[legID] = state
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read recorded leg states: %w", err)
	}
	return states, nil
}

// legResultFromSnapshot maps a recorded live state onto a leg result.
func legResultFromSnapshot(state string) (result string, decided bool) {
	switch state {
	case "CASHED":
		return "WON", true
	case "BUSTED":
		return "LOST", true
	case "PUSH":
		return "PUSH", true
	case "VOID":
		return "VOID", true
	default:
		return "PENDING", false
	}
}

// stamp formats a time the way the app's rows store it.
func stamp(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}
