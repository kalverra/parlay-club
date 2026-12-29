package eval

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/replay"
)

// gameCoverage holds one final game's contribution to DataCoverage.
type gameCoverage struct {
	GamesWithPreKickoffOdds int            `json:"games_with_pre_kickoff_odds"`
	GamesWithBoxscore       int            `json:"games_with_boxscore"`
	RawOddsRows             int            `json:"raw_odds_rows"`
	CanonicalLegs           int            `json:"canonical_legs"`
	SettledLegs             int            `json:"settled_legs"`
	WonLegs                 int            `json:"won_legs"`
	LostLegs                int            `json:"lost_legs"`
	PushLegs                int            `json:"push_legs"`
	VoidLegs                int            `json:"void_legs"`
	PendingLegs             int            `json:"pending_legs"`
	NeedsGradingLegs        int            `json:"needs_grading_legs"`
	SettledByMarket         map[string]int `json:"settled_by_market,omitempty"`
}

func (c *DataCoverage) addGame(gc gameCoverage) {
	c.GamesWithPreKickoffOdds += gc.GamesWithPreKickoffOdds
	c.GamesWithBoxscore += gc.GamesWithBoxscore
	c.RawOddsRows += gc.RawOddsRows
	c.CanonicalLegs += gc.CanonicalLegs
	c.SettledLegs += gc.SettledLegs
	c.WonLegs += gc.WonLegs
	c.LostLegs += gc.LostLegs
	c.PushLegs += gc.PushLegs
	c.VoidLegs += gc.VoidLegs
	c.PendingLegs += gc.PendingLegs
	c.NeedsGradingLegs += gc.NeedsGradingLegs
	for market, count := range gc.SettledByMarket {
		c.SettledByMarket[market] += count
	}
}

// cachedAnalyzerGame serializes the subset of analyzer.Game fields needed
// during slate aggregation. Sharp, SharpByLine, and Quotes are dropped once
// evaluateFinalGame has graded each leg and stored HoldPct.
type cachedAnalyzerGame struct {
	analyzer.Game
}

func encodeAnalyzerGame(g analyzer.Game) cachedAnalyzerGame {
	g.Sharp = nil
	g.SharpByLine = nil
	g.Quotes = nil
	return cachedAnalyzerGame{Game: g}
}

func (c cachedAnalyzerGame) toAnalyzerGame() analyzer.Game {
	g := c.Game
	g.Sharp = nil
	g.SharpByLine = nil
	g.Quotes = nil
	return g
}

type cachedGamePayload struct {
	Coverage    gameCoverage       `json:"coverage"`
	HasEvalGame bool               `json:"has_eval_game"`
	Game        cachedAnalyzerGame `json:"game"`
	Season      int                `json:"season,omitempty"`
	WeekNum     int                `json:"week_num,omitempty"`
	Legs        []EvaluatedLeg     `json:"legs,omitempty"`
}

func encodeCachedGamePayload(p cachedGamePayload) ([]byte, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal cached game payload: %w", err)
	}
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, fmt.Errorf("create gzip writer: %w", err)
	}
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return nil, fmt.Errorf("gzip write cached game payload: %w", err)
	}
	if err := gw.Close(); err != nil {
		return nil, fmt.Errorf("gzip close cached game payload: %w", err)
	}
	return buf.Bytes(), nil
}

func decodeCachedGamePayload(data []byte) (cachedGamePayload, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return cachedGamePayload{}, fmt.Errorf("open gzip cached game payload: %w", err)
	}
	defer func() { _ = gr.Close() }()

	raw, err := io.ReadAll(gr)
	if err != nil {
		return cachedGamePayload{}, fmt.Errorf("read gzip cached game payload: %w", err)
	}
	var p cachedGamePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return cachedGamePayload{}, fmt.Errorf("unmarshal cached game payload: %w", err)
	}
	return p, nil
}

func formatScorePtr(p *int) string {
	if p == nil {
		return "nil"
	}
	return strconv.Itoa(*p)
}

func evalGameFingerprint(version string, g db.Game, summaryID int64, aliasFingerprint string) string {
	return fmt.Sprintf(
		"v=%s|s=%s-%s|t=%s:%s|k=%d|sum=%d|a=%s",
		version,
		formatScorePtr(g.HomeScore), formatScorePtr(g.AwayScore),
		g.HomeTeam, g.AwayTeam,
		g.Kickoff.UTC().Unix(),
		summaryID,
		aliasFingerprint,
	)
}

type gameCacheStats struct {
	hits   int
	misses int
}

// LoadMarketSlateCached behaves like LoadMarketSlate but caches each evaluated
// FINAL game (including zero-odds and zero-leg final games) in eval_game_cache
// keyed on SnapshotVersion and a per-game input fingerprint. Cache hits skip
// archive replay and GamePace sleeps; misses persist immediately so an
// interrupted cold rebuild resumes without repeating completed games.
func LoadMarketSlateCached(ctx context.Context, store *db.Store, filter Filter) (MarketSlate, error) {
	return loadMarketSlateCached(ctx, store, filter, SnapshotVersion, nil)
}

func loadMarketSlateCached(
	ctx context.Context,
	store *db.Store,
	filter Filter,
	version string,
	stats *gameCacheStats,
) (MarketSlate, error) {
	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return MarketSlate{}, fmt.Errorf("load weeks: %w", err)
	}
	weeks := replay.FilterWeeks(allWeeks, replay.ReplayFilter{
		Season:   filter.Season,
		FromWeek: filter.FromWeek,
		ToWeek:   filter.ToWeek,
	})

	inputs, err := store.EvalGameInputs(ctx)
	if err != nil {
		return MarketSlate{}, fmt.Errorf("load eval game inputs: %w", err)
	}
	entries, err := store.EvalGameCacheEntries(ctx)
	if err != nil {
		return MarketSlate{}, fmt.Errorf("load eval game cache entries: %w", err)
	}

	slate := MarketSlate{
		Coverage: DataCoverage{
			SettledByMarket: make(map[string]int),
		},
	}

	for _, week := range weeks {
		if err := ctx.Err(); err != nil {
			return MarketSlate{}, err
		}
		weekGames, gamesErr := store.GamesForWeek(ctx, week.ID)
		if gamesErr != nil {
			return MarketSlate{}, fmt.Errorf("load week %d games: %w", week.ID, gamesErr)
		}
		slate.Coverage.TotalGames += len(weekGames)

		matchGames := replay.BuildMatchGames(weekGames)
		archiveCache := replay.NewArchiveCache()

		for _, g := range weekGames {
			if err := ctx.Err(); err != nil {
				return MarketSlate{}, err
			}
			if g.Status != db.GameFinal {
				continue
			}
			slate.Coverage.FinalGames++

			fp := evalGameFingerprint(version, g, inputs.SummaryIDByGame[g.ID], inputs.AliasFingerprint)
			if row, ok := entries[g.ID]; ok && row.Version == version && row.Fingerprint == fp {
				payload, decErr := decodeCachedGamePayload(row.PayloadGzip)
				if decErr == nil {
					if stats != nil {
						stats.hits++
					}
					slate.Coverage.addGame(payload.Coverage)
					if payload.HasEvalGame {
						slate.Games = append(slate.Games, EvaluatedGame{
							Game:    payload.Game.toAnalyzerGame(),
							Season:  payload.Season,
							WeekNum: payload.WeekNum,
							Legs:    payload.Legs,
						})
					}
					continue
				}
				slog.Warn("eval game cache corrupt row; replaying",
					"game_id", g.ID,
					"err", decErr,
				)
			}

			if stats != nil {
				stats.misses++
			}
			cov, evalGame := evaluateFinalGame(ctx, store, week, g, matchGames, archiveCache)
			payload := cachedGamePayload{
				Coverage: cov,
			}
			if evalGame != nil {
				payload.HasEvalGame = true
				payload.Game = encodeAnalyzerGame(evalGame.Game)
				payload.Season = evalGame.Season
				payload.WeekNum = evalGame.WeekNum
				payload.Legs = evalGame.Legs
			}

			if encoded, encErr := encodeCachedGamePayload(payload); encErr != nil {
				slog.Warn("eval game cache encode failed", "game_id", g.ID, "err", encErr)
			} else if upsertErr := store.UpsertEvalGameCache(ctx, db.EvalGameCacheRow{
				GameID:      g.ID,
				Version:     version,
				Fingerprint: fp,
				PayloadGzip: encoded,
				UpdatedAt:   time.Now().UTC(),
			}); upsertErr != nil {
				if err := ctx.Err(); err != nil {
					return MarketSlate{}, err
				}
				slog.Warn("eval game cache upsert failed", "game_id", g.ID, "err", upsertErr)
			}

			slate.Coverage.addGame(cov)
			if evalGame != nil {
				slate.Games = append(slate.Games, *evalGame)
			}

			if err := sleepGamePace(ctx, filter.GamePace); err != nil {
				return MarketSlate{}, err
			}
		}
	}

	assignSlateLegIDs(slate.Games)
	return slate, nil
}
