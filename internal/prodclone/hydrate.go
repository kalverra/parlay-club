package prodclone

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

// lineCapture is one archived game-line response, parsed once.
type lineCapture struct {
	response db.APIResponse
	events   []odds.Event
	lines    []odds.Line
}

// hydrateWeek rebuilds the week's pick board from the provider responses
// production archived at or before the stage clock. A game that had already
// kicked off by then gets the last board captured before its kickoff, which is
// what production kept showing.
func hydrateWeek(
	ctx context.Context,
	store *db.Store,
	games []db.Game,
	now time.Time,
	logger zerolog.Logger,
) (int, error) {
	captures := make(map[int64]*lineCapture)
	written := 0

	for _, game := range games {
		// The line mapper only writes prices for a game that has not kicked
		// off, so every game is mapped as scheduled. The row it came from keeps
		// the real stage state.
		board := game
		board.Status = db.GameScheduled

		cutoff := now
		if !cutoff.Before(board.Kickoff) {
			cutoff = board.Kickoff.Add(-time.Second)
		}

		rows, err := hydrateGameLines(ctx, store, board, cutoff, captures)
		if err != nil {
			return written, fmt.Errorf("game %s lines: %w", board.ID, err)
		}
		written += rows

		rows, err = hydrateGameProps(ctx, store, board, cutoff, logger)
		if err != nil {
			return written, fmt.Errorf("game %s props: %w", board.ID, err)
		}
		written += rows
	}
	return written, nil
}

// hydrateGameLines writes the newest archived board that still carries this
// game's event.
func hydrateGameLines(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	cutoff time.Time,
	captures map[int64]*lineCapture,
) (int, error) {
	responses, err := store.ListAPIResponses(ctx, db.APIResponseFilter{
		KeyPrefix: db.ArchiveOddsLinesKey,
		Until:     cutoff,
	})
	if err != nil {
		return 0, fmt.Errorf("list archived lines: %w", err)
	}
	sort.Slice(responses, func(i, j int) bool {
		if responses[i].FetchedAt.Equal(responses[j].FetchedAt) {
			return responses[i].ID > responses[j].ID
		}
		return responses[i].FetchedAt.After(responses[j].FetchedAt)
	})

	for _, response := range responses {
		if !isGameLinesURL(response.URL) {
			continue
		}
		capture, err := lineCaptureFor(ctx, store, response, captures)
		if err != nil {
			return 0, err
		}
		matches, _ := odds.MatchEvents(capture.events, oddsync.MatchGames([]db.Game{game}))
		eventID, ok := matches[game.ID]
		if !ok {
			continue // production had already dropped this event
		}

		rows, err := oddsync.MapLines(
			capture.lines,
			matches,
			map[string]db.Game{game.ID: game},
			response.FetchedAt,
		)
		if err != nil {
			return 0, fmt.Errorf("map lines for %s: %w", game.ID, err)
		}
		if _, err := store.SetGameOddsEvent(ctx, game.ID, eventID); err != nil {
			return 0, fmt.Errorf("record event for %s: %w", game.ID, err)
		}
		if _, err := store.UpsertOdds(ctx, rows); err != nil {
			return 0, fmt.Errorf("write lines for %s: %w", game.ID, err)
		}
		if _, err := store.PruneSupersededOdds(ctx, game.ID, false, response.FetchedAt); err != nil {
			return 0, fmt.Errorf("prune lines for %s: %w", game.ID, err)
		}
		if err := store.RecordSync(
			ctx,
			oddsync.OddsLinesSource,
			response.FetchedAt,
			response.CreditsRemaining,
		); err != nil {
			return 0, fmt.Errorf("record line sync: %w", err)
		}
		return len(rows), nil
	}
	return 0, nil
}

// isGameLinesURL reports whether an archived response is the flat week-wide
// lines board, rather than the event list or a per-event enrichment.
func isGameLinesURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	path := parsed.Path
	return strings.HasSuffix(path, "/odds") && !strings.Contains(path, "/events/")
}

// lineCaptureFor parses one archived board once and keeps it for the next game
// that needs the same capture.
func lineCaptureFor(
	ctx context.Context,
	store *db.Store,
	response db.APIResponse,
	captures map[int64]*lineCapture,
) (*lineCapture, error) {
	if capture, ok := captures[response.ID]; ok {
		return capture, nil
	}
	body, err := store.APIResponseBody(ctx, response.BodySHA256)
	if err != nil {
		return nil, fmt.Errorf("read archived lines %d: %w", response.ID, err)
	}
	events, lines, err := odds.ParseLinesSnapshotJSON(body)
	if err != nil {
		return nil, fmt.Errorf("parse archived lines %d: %w", response.ID, err)
	}
	capture := &lineCapture{response: response, events: events, lines: lines}
	captures[response.ID] = capture
	return capture, nil
}

// hydrateGameProps writes the newest archived prop board for one game.
func hydrateGameProps(
	ctx context.Context,
	store *db.Store,
	game db.Game,
	cutoff time.Time,
	logger zerolog.Logger,
) (int, error) {
	response, ok, err := store.LatestAPIResponseBefore(ctx, db.ArchiveOddsPropsKey(game.ID), cutoff)
	if err != nil {
		return 0, fmt.Errorf("find archived props: %w", err)
	}
	if !ok {
		return 0, nil
	}
	body, err := store.APIResponseBody(ctx, response.BodySHA256)
	if err != nil {
		return 0, fmt.Errorf("read archived props: %w", err)
	}
	props, err := odds.ParsePropsJSON(body)
	if err != nil {
		return 0, fmt.Errorf("parse archived props: %w", err)
	}
	if len(props) == 0 {
		return 0, nil
	}

	resolver, err := newPlayerResolver(ctx, store, game)
	if err != nil {
		return 0, err
	}
	rows := oddsync.MapProps(game, props, resolver, response.FetchedAt, func(subject string) {
		logger.Warn().
			Str("game_id", game.ID).
			Str("team", subject).
			Msg("prodclone: team total subject matches neither team")
	})
	if matches := resolver.NewMatches(); len(matches) > 0 {
		if err := store.UpsertPlayerMatches(ctx, matches); err != nil {
			return 0, fmt.Errorf("write player matches for %s: %w", game.ID, err)
		}
	}
	if _, err := store.UpsertOdds(ctx, rows); err != nil {
		return 0, fmt.Errorf("write props for %s: %w", game.ID, err)
	}
	if _, err := store.PruneSupersededOdds(ctx, game.ID, true, response.FetchedAt); err != nil {
		return 0, fmt.Errorf("prune props for %s: %w", game.ID, err)
	}
	if err := store.RecordSync(ctx, oddsync.OddsPropsSource(game.ID), response.FetchedAt, nil); err != nil {
		return 0, fmt.Errorf("record props sync for %s: %w", game.ID, err)
	}
	return len(rows), nil
}

// newPlayerResolver builds the same player matcher the board sync uses, so
// clone prop rows carry the canonical names and teams production would show.
func newPlayerResolver(ctx context.Context, store *db.Store, game db.Game) (*db.BatchPlayerResolver, error) {
	teams := []string{game.HomeTeam}
	if game.AwayTeam != "" && game.AwayTeam != game.HomeTeam {
		teams = append(teams, game.AwayTeam)
	}
	rosters, err := store.RosterForTeams(ctx, teams)
	if err != nil {
		return nil, fmt.Errorf("load rosters for %s: %w", game.ID, err)
	}
	matches, err := store.PlayerMatchesForTeams(ctx, teams)
	if err != nil {
		return nil, fmt.Errorf("load player matches for %s: %w", game.ID, err)
	}
	aliases, err := store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(rosters))
	if err != nil {
		return nil, fmt.Errorf("load player aliases for %s: %w", game.ID, err)
	}
	return db.NewBatchPlayerResolver(rosters, matches).WithAliases(aliases), nil
}
