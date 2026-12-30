package refresh

import (
	"context"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

// nflverseSource syncs the active season's nflverse player crosswalk, team
// efficiency, player usage, and snap counts.
func (s *Service) nflverseSource(week db.Week, games []db.Game, now time.Time) source {
	return source{
		key:     NFLverseSource(week.Season),
		lane:    laneBulk,
		timeout: bulkSyncTimeout,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return nflverseStale(state.FetchedAt, now, week, games), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncNFLverse(ctx, week, now)
		},
	}
}

// syncNFLverse fetches the nflverse CSVs for week.Season, joins player usage,
// snap counts, team carry share, fail-soft expected-opportunity, and fail-soft
// Next Gen Stats rows onto ESPN IDs, upserts the tables in one transaction, and
// records the sync. Any core fetch failure leaves stored rows and sync_state
// untouched so the caller backs off and retries; FFOpportunity and Next Gen
// Stats failures log a warning, continue, and keep their stored columns.
func (s *Service) syncNFLverse(ctx context.Context, week db.Week, now time.Time) (bool, error) {
	if s.nflverse == nil || week.Season <= 0 ||
		(week.SeasonType != nflverse.SeasonTypeRegular && week.SeasonType != nflverse.SeasonTypePostseason) {
		return false, nil
	}

	players, err := s.nflverse.Players(ctx)
	if err != nil {
		return false, fmt.Errorf("nflverse players: %w", err)
	}
	players = activeNFLversePlayers(players, week.Season)
	teamStats, err := s.nflverse.TeamStats(ctx, week.Season)
	if err != nil {
		return false, fmt.Errorf("nflverse team stats: %w", err)
	}
	playerStats, err := s.nflverse.PlayerStats(ctx, week.Season)
	if err != nil {
		return false, fmt.Errorf("nflverse player stats: %w", err)
	}
	snapCounts, err := s.nflverse.SnapCounts(ctx, week.Season)
	if err != nil {
		return false, fmt.Errorf("nflverse snap counts: %w", err)
	}
	feeds := s.fetchNFLverseOptionalFeeds(ctx, week.Season)

	playerIDRows, espnByGSIS, espnByPFR := buildNFLversePlayerIDs(players, now)
	aliasRows := buildNFLversePlayerAliases(players, now)
	teamRows := buildNFLverseTeamWeeks(teamStats, week.Season, now)
	playerWeekRows := buildNFLversePlayerWeeks(
		playerStats,
		snapCounts,
		teamStats,
		feeds.opportunities,
		feeds.ngsPassing,
		feeds.ngsRushing,
		feeds.ngsReceiving,
		espnByGSIS,
		espnByPFR,
		week.Season,
		now,
	)
	if err := s.preserveUnavailableNFLverseFeeds(ctx, week.Season, playerWeekRows, feeds); err != nil {
		return false, err
	}

	changed := false
	aliasChanged := false
	err = s.store.TxNamed(ctx, "sync_nflverse", func(tx *db.Store) error {
		idChanged, err := tx.UpsertNFLversePlayerIDs(ctx, playerIDRows)
		if err != nil {
			return err
		}
		aliasChanged, err = tx.UpsertNFLversePlayerAliases(ctx, aliasRows)
		if err != nil {
			return err
		}
		pruned, err := tx.PruneNFLversePlayers(ctx, activePlayerESPNIDs(players))
		if err != nil {
			return err
		}
		teamChanged, err := tx.UpsertNFLverseTeamWeeks(ctx, teamRows)
		if err != nil {
			return err
		}
		playerChanged, err := tx.UpsertNFLversePlayerWeeks(ctx, playerWeekRows)
		if err != nil {
			return err
		}
		changed = idChanged || aliasChanged || pruned || teamChanged || playerChanged
		return tx.RecordSync(ctx, NFLverseSource(week.Season), now, nil)
	})
	if err != nil {
		return changed, err
	}
	if aliasChanged {
		if err := s.store.BackfillCanonicalPlayers(ctx); err != nil {
			return changed, fmt.Errorf("backfill canonical players: %w", err)
		}
	}
	if changed {
		s.publishWeek(ctx, week.ID)
	}
	return changed, nil
}

// nflverseOptionalFeeds holds the fail-soft nflverse feeds for one season,
// along with which of them were unavailable so stored values can be kept.
type nflverseOptionalFeeds struct {
	opportunities            []nflverse.PlayerOpportunity
	ngsPassing               []nflverse.NGSPassing
	ngsRushing               []nflverse.NGSRushing
	ngsReceiving             []nflverse.NGSReceiving
	opportunitiesUnavailable bool
	ngsPassingUnavailable    bool
	ngsRushingUnavailable    bool
	ngsReceivingUnavailable  bool
}

// fetchNFLverseOptionalFeeds fetches FFOpportunity and the three Next Gen Stats
// feeds. Any failure logs a warning and leaves that feed unavailable rather
// than failing the sync.
func (s *Service) fetchNFLverseOptionalFeeds(ctx context.Context, season int) nflverseOptionalFeeds {
	var feeds nflverseOptionalFeeds
	var err error
	feeds.opportunities, err = s.nflverse.FFOpportunity(ctx, season)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int("season", season).
			Msg("nflverse ff_opportunity unavailable; continuing without expected opportunity")
		feeds.opportunities = nil
		feeds.opportunitiesUnavailable = true
	}
	feeds.ngsPassing, err = s.nflverse.NextGenPassing(ctx, season)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int("season", season).
			Msg("nflverse next gen passing unavailable; continuing without NGS passing")
		feeds.ngsPassing = nil
		feeds.ngsPassingUnavailable = true
	}
	feeds.ngsRushing, err = s.nflverse.NextGenRushing(ctx, season)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int("season", season).
			Msg("nflverse next gen rushing unavailable; continuing without NGS rushing")
		feeds.ngsRushing = nil
		feeds.ngsRushingUnavailable = true
	}
	feeds.ngsReceiving, err = s.nflverse.NextGenReceiving(ctx, season)
	if err != nil {
		s.logger.Warn().
			Err(err).
			Int("season", season).
			Msg("nflverse next gen receiving unavailable; continuing without NGS receiving")
		feeds.ngsReceiving = nil
		feeds.ngsReceivingUnavailable = true
	}
	return feeds
}

// preserveUnavailableNFLverseFeeds loads the season's stored player weeks and
// carries forward columns for any optional feed that failed this sync.
func (s *Service) preserveUnavailableNFLverseFeeds(
	ctx context.Context,
	season int,
	rows []db.NFLversePlayerWeek,
	feeds nflverseOptionalFeeds,
) error {
	if !feeds.anyUnavailable() {
		return nil
	}
	stored, err := s.store.NFLversePlayerWeeksForSeasonTypes(
		ctx,
		season,
		nflverse.SeasonTypeRegular,
		nflverse.SeasonTypePostseason,
	)
	if err != nil {
		return fmt.Errorf("nflverse stored player weeks: %w", err)
	}
	preserveUnavailableFeeds(rows, stored, feeds)
	return nil
}

func (f nflverseOptionalFeeds) anyUnavailable() bool {
	return f.opportunitiesUnavailable || f.ngsPassingUnavailable ||
		f.ngsRushingUnavailable || f.ngsReceivingUnavailable
}

// nflverseRetiredSeasonGap is how many seasons past the current one a player's
// last season may fall before the crosswalk drops the row.
const nflverseRetiredSeasonGap = 1

// activeNFLversePlayers drops players whose last_season is older than the
// current season minus one. A missing last_season (0) keeps the row, so
// synthetic fixtures and older CSV shapes stay valid.
func activeNFLversePlayers(players []nflverse.Player, season int) []nflverse.Player {
	if season <= 0 {
		return players
	}
	active := make([]nflverse.Player, 0, len(players))
	for _, p := range players {
		if p.LastSeason == 0 || p.LastSeason >= season-nflverseRetiredSeasonGap {
			active = append(active, p)
		}
	}
	return active
}

// activePlayerESPNIDs returns the distinct ESPN IDs in players, the keep set for
// pruning stale crosswalk and alias rows.
func activePlayerESPNIDs(players []nflverse.Player) []string {
	seen := make(map[string]struct{}, len(players))
	ids := make([]string, 0, len(players))
	for _, p := range players {
		if p.ESPNID == "" {
			continue
		}
		if _, ok := seen[p.ESPNID]; ok {
			continue
		}
		seen[p.ESPNID] = struct{}{}
		ids = append(ids, p.ESPNID)
	}
	return ids
}

func buildNFLversePlayerIDs(
	players []nflverse.Player,
	now time.Time,
) ([]db.NFLversePlayerID, map[string]string, map[string]string) {
	rows := make([]db.NFLversePlayerID, 0, len(players))
	byGSIS := make(map[string]string, len(players))
	byPFR := make(map[string]string, len(players))
	for _, p := range players {
		if p.ESPNID == "" || p.GSISID == "" {
			continue
		}
		rows = append(rows, db.NFLversePlayerID{
			ESPNID:    p.ESPNID,
			GSISID:    p.GSISID,
			PFRID:     p.PFRID,
			UpdatedAt: now,
		})
		byGSIS[p.GSISID] = p.ESPNID
		if p.PFRID != "" {
			byPFR[p.PFRID] = p.ESPNID
		}
	}
	return rows, byGSIS, byPFR
}

func buildNFLversePlayerAliases(players []nflverse.Player, now time.Time) []db.NFLversePlayerAlias {
	type aliasKey struct {
		espnID   string
		normName string
	}
	seen := make(map[aliasKey]struct{}, len(players)*2)
	rows := make([]db.NFLversePlayerAlias, 0, len(players)*2)

	add := func(espnID, raw string) {
		norm := db.NormalizePlayerName(raw)
		if norm == "" {
			return
		}
		key := aliasKey{espnID: espnID, normName: norm}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		rows = append(rows, db.NFLversePlayerAlias{
			ESPNID:    espnID,
			NormName:  norm,
			UpdatedAt: now,
		})
	}

	for _, p := range players {
		if p.ESPNID == "" {
			continue
		}
		add(p.ESPNID, p.DisplayName)
		if p.LastName == "" {
			continue
		}
		if p.FirstName != "" {
			add(p.ESPNID, p.FirstName+" "+p.LastName)
		}
		if p.CommonFirstName != "" {
			add(p.ESPNID, p.CommonFirstName+" "+p.LastName)
		}
		if p.FootballName != "" {
			add(p.ESPNID, p.FootballName+" "+p.LastName)
		}
	}
	return rows
}

func buildNFLverseTeamWeeks(
	stats []nflverse.TeamWeek,
	season int,
	now time.Time,
) []db.NFLverseTeamWeek {
	rows := make([]db.NFLverseTeamWeek, 0, len(stats))
	for _, tw := range stats {
		if tw.Season != season ||
			(tw.SeasonType != nflverse.SeasonTypeRegular && tw.SeasonType != nflverse.SeasonTypePostseason) {
			continue
		}
		plays := float64(tw.Attempts + tw.Carries)
		var passRate float64
		if plays > 0 {
			passRate = float64(tw.Attempts) / plays
		}
		rows = append(rows, db.NFLverseTeamWeek{
			Season:            tw.Season,
			SeasonType:        tw.SeasonType,
			WeekNum:           tw.Week,
			Team:              tw.Team,
			OffPassEPA:        tw.PassingEPA,
			OffRushEPA:        tw.RushingEPA,
			DefPassEPAAllowed: tw.OppPassingEPA,
			DefRushEPAAllowed: tw.OppRushingEPA,
			PlaysPerGame:      plays,
			PassRate:          passRate,
			SacksSuffered:     tw.SacksSuffered,
			DefSacks:          tw.DefSacks,
			DefQBHits:         tw.DefQBHits,
			UpdatedAt:         now,
		})
	}
	return rows
}

type nflversePlayerWeekKey struct {
	espnID     string
	season     int
	seasonType int
	week       int
}

type nflverseTeamWeekKey struct {
	season     int
	seasonType int
	week       int
	team       string
}

func buildNFLversePlayerWeeks(
	playerStats []nflverse.PlayerWeek,
	snapCounts []nflverse.SnapCount,
	teamStats []nflverse.TeamWeek,
	opportunities []nflverse.PlayerOpportunity,
	ngsPassing []nflverse.NGSPassing,
	ngsRushing []nflverse.NGSRushing,
	ngsReceiving []nflverse.NGSReceiving,
	espnByGSIS map[string]string,
	espnByPFR map[string]string,
	season int,
	now time.Time,
) []db.NFLversePlayerWeek {
	teamCarries := make(map[nflverseTeamWeekKey]int, len(teamStats))
	for _, tw := range teamStats {
		if tw.Season != season ||
			(tw.SeasonType != nflverse.SeasonTypeRegular && tw.SeasonType != nflverse.SeasonTypePostseason) {
			continue
		}
		teamCarries[nflverseTeamWeekKey{
			season:     tw.Season,
			seasonType: tw.SeasonType,
			week:       tw.Week,
			team:       tw.Team,
		}] = tw.Carries
	}

	byKey := make(map[nflversePlayerWeekKey]db.NFLversePlayerWeek, len(playerStats))
	order := make([]nflversePlayerWeekKey, 0, len(playerStats))

	for _, ps := range playerStats {
		if ps.Season != season ||
			(ps.SeasonType != nflverse.SeasonTypeRegular && ps.SeasonType != nflverse.SeasonTypePostseason) {
			continue
		}
		espnID, ok := espnByGSIS[ps.PlayerID]
		if !ok {
			continue
		}
		key := nflversePlayerWeekKey{
			espnID:     espnID,
			season:     ps.Season,
			seasonType: ps.SeasonType,
			week:       ps.Week,
		}
		if _, exists := byKey[key]; !exists {
			order = append(order, key)
		}
		var carryShare float64
		if tc := teamCarries[nflverseTeamWeekKey{
			season:     ps.Season,
			seasonType: ps.SeasonType,
			week:       ps.Week,
			team:       ps.Team,
		}]; tc > 0 && ps.Carries > 0 {
			carryShare = float64(ps.Carries) / float64(tc)
		}
		byKey[key] = db.NFLversePlayerWeek{
			ESPNID:        espnID,
			Season:        ps.Season,
			SeasonType:    ps.SeasonType,
			WeekNum:       ps.Week,
			Team:          ps.Team,
			Opponent:      ps.Opponent,
			PlayerName:    ps.PlayerName,
			Position:      ps.Position,
			TargetShare:   ps.TargetShare,
			AirYardsShare: ps.AirYardsShare,
			WOPR:          ps.WOPR,
			PassAtt:       ps.Attempts,
			PassYds:       ps.PassingYards,
			PassTDs:       ps.PassingTDs,
			Carries:       ps.Carries,
			RushYds:       ps.RushingYards,
			RushTDs:       ps.RushingTDs,
			Targets:       ps.Targets,
			Receptions:    ps.Receptions,
			RecYds:        ps.ReceivingYards,
			RecTDs:        ps.ReceivingTDs,
			KickerPts:     3*ps.FGMade + ps.PATMade,
			TotalEPA:      ps.PassingEPA + ps.RushingEPA + ps.ReceivingEPA,
			CarryShare:    carryShare,
			CPOE:          ps.PassingCPOE,
			PassAirYards:  ps.PassingAirYards,
			PassYAC:       ps.PassingYAC,
			PassInts:      ps.PassingInterceptions,
			SacksSuffered: ps.SacksSuffered,
			RecAirYards:   ps.ReceivingAirYards,
			RecYAC:        ps.ReceivingYAC,
			Pass20:        ps.Passing20,
			Rush20:        ps.Rushing20,
			Rec20:         ps.Receiving20,
			Rec40:         ps.Receiving40,
			UpdatedAt:     now,
		}
	}

	for _, sc := range snapCounts {
		if sc.Season != season ||
			(sc.SeasonType != nflverse.SeasonTypeRegular && sc.SeasonType != nflverse.SeasonTypePostseason) {
			continue
		}
		espnID, ok := espnByPFR[sc.PFRPlayerID]
		if !ok {
			continue
		}
		key := nflversePlayerWeekKey{
			espnID:     espnID,
			season:     sc.Season,
			seasonType: sc.SeasonType,
			week:       sc.Week,
		}
		row, exists := byKey[key]
		if !exists {
			order = append(order, key)
			row = db.NFLversePlayerWeek{
				ESPNID:     espnID,
				Season:     sc.Season,
				SeasonType: sc.SeasonType,
				WeekNum:    sc.Week,
				Team:       sc.Team,
				UpdatedAt:  now,
			}
		} else if row.Team == "" {
			row.Team = sc.Team
		}
		row.OffenseSnaps = sc.OffenseSnaps
		row.OffensePct = sc.OffensePct
		row.DefenseSnaps = sc.DefenseSnaps
		row.DefensePct = sc.DefensePct
		byKey[key] = row
	}

	for _, opp := range opportunities {
		if opp.Season != season ||
			(opp.SeasonType != nflverse.SeasonTypeRegular && opp.SeasonType != nflverse.SeasonTypePostseason) {
			continue
		}
		espnID, ok := espnByGSIS[opp.PlayerID]
		if !ok {
			continue
		}
		key := nflversePlayerWeekKey{
			espnID:     espnID,
			season:     opp.Season,
			seasonType: opp.SeasonType,
			week:       opp.Week,
		}
		row, exists := byKey[key]
		if !exists {
			order = append(order, key)
			row = db.NFLversePlayerWeek{
				ESPNID:     espnID,
				Season:     opp.Season,
				SeasonType: opp.SeasonType,
				WeekNum:    opp.Week,
				Team:       opp.Team,
				PlayerName: opp.PlayerName,
				Position:   opp.Position,
				UpdatedAt:  now,
			}
		} else {
			if row.Team == "" {
				row.Team = opp.Team
			}
			if row.PlayerName == "" {
				row.PlayerName = opp.PlayerName
			}
			if row.Position == "" {
				row.Position = opp.Position
			}
		}
		row.ExpPassYds = opp.ExpPassYds
		row.ExpRushYds = opp.ExpRushYds
		row.ExpRecYds = opp.ExpRecYds
		row.ExpReceptions = opp.ExpReceptions
		row.ExpPassTDs = opp.ExpPassTDs
		row.ExpRushTDs = opp.ExpRushTDs
		row.ExpRecTDs = opp.ExpRecTDs
		row.ExpPassInts = opp.ExpPassInts
		byKey[key] = row
	}

	mergeNGSPassing(byKey, ngsPassing, espnByGSIS, season)
	mergeNGSRushing(byKey, ngsRushing, espnByGSIS, season)
	mergeNGSReceiving(byKey, ngsReceiving, espnByGSIS, season)

	rows := make([]db.NFLversePlayerWeek, 0, len(order))
	for _, key := range order {
		rows = append(rows, byKey[key])
	}
	return rows
}

// preserveUnavailableFeeds copies stored values for any fail-soft feed that
// could not be fetched this sync, so a transient upstream error does not turn
// previously stored columns into zeroes or NULLs.
func preserveUnavailableFeeds(
	rows []db.NFLversePlayerWeek,
	stored []db.NFLversePlayerWeek,
	feeds nflverseOptionalFeeds,
) {
	if len(rows) == 0 || len(stored) == 0 {
		return
	}
	byKey := make(map[nflversePlayerWeekKey]db.NFLversePlayerWeek, len(stored))
	for _, row := range stored {
		byKey[nflversePlayerWeekKey{
			espnID:     row.ESPNID,
			season:     row.Season,
			seasonType: row.SeasonType,
			week:       row.WeekNum,
		}] = row
	}
	for i := range rows {
		row := &rows[i]
		prev, ok := byKey[nflversePlayerWeekKey{
			espnID:     row.ESPNID,
			season:     row.Season,
			seasonType: row.SeasonType,
			week:       row.WeekNum,
		}]
		if !ok {
			continue
		}
		if feeds.opportunitiesUnavailable {
			row.ExpPassYds = prev.ExpPassYds
			row.ExpRushYds = prev.ExpRushYds
			row.ExpRecYds = prev.ExpRecYds
			row.ExpReceptions = prev.ExpReceptions
			row.ExpPassTDs = prev.ExpPassTDs
			row.ExpRushTDs = prev.ExpRushTDs
			row.ExpRecTDs = prev.ExpRecTDs
			row.ExpPassInts = prev.ExpPassInts
		}
		if feeds.ngsPassingUnavailable {
			row.NGSTimeToThrow = prev.NGSTimeToThrow
			row.NGSAggressiveness = prev.NGSAggressiveness
			row.NGSIntendedAirYards = prev.NGSIntendedAirYards
		}
		if feeds.ngsRushingUnavailable {
			row.NGSStackedBoxPct = prev.NGSStackedBoxPct
			row.NGSRYOEPerAtt = prev.NGSRYOEPerAtt
			row.NGSRushEfficiency = prev.NGSRushEfficiency
		}
		if feeds.ngsReceivingUnavailable {
			row.NGSAvgCushion = prev.NGSAvgCushion
			row.NGSAvgSeparation = prev.NGSAvgSeparation
			row.NGSYACAboveExp = prev.NGSYACAboveExp
		}
	}
}

// ngsWeekKey resolves a Next Gen Stats row to the player-week key it decorates.
// Rows that are off-season, preseason, aggregates (week <= 0), or unmatched to
// a known GSIS player return ok=false.
func ngsWeekKey(
	gsisID string,
	season, seasonType, week int,
	espnByGSIS map[string]string,
	targetSeason int,
) (nflversePlayerWeekKey, bool) {
	if season != targetSeason ||
		(seasonType != nflverse.SeasonTypeRegular && seasonType != nflverse.SeasonTypePostseason) ||
		week <= 0 {
		return nflversePlayerWeekKey{}, false
	}
	espnID, ok := espnByGSIS[gsisID]
	if !ok {
		return nflversePlayerWeekKey{}, false
	}
	return nflversePlayerWeekKey{
		espnID:     espnID,
		season:     season,
		seasonType: seasonType,
		week:       week,
	}, true
}

func mergeNGSPassing(
	byKey map[nflversePlayerWeekKey]db.NFLversePlayerWeek,
	rows []nflverse.NGSPassing,
	espnByGSIS map[string]string,
	season int,
) {
	for _, p := range rows {
		key, ok := ngsWeekKey(p.PlayerID, p.Season, p.SeasonType, p.Week, espnByGSIS, season)
		if !ok {
			continue
		}
		row, exists := byKey[key]
		if !exists {
			continue
		}
		row.NGSTimeToThrow = p.AvgTimeToThrow
		row.NGSAggressiveness = p.Aggressiveness
		row.NGSIntendedAirYards = p.AvgIntendedAirYards
		byKey[key] = row
	}
}

func mergeNGSRushing(
	byKey map[nflversePlayerWeekKey]db.NFLversePlayerWeek,
	rows []nflverse.NGSRushing,
	espnByGSIS map[string]string,
	season int,
) {
	for _, r := range rows {
		key, ok := ngsWeekKey(r.PlayerID, r.Season, r.SeasonType, r.Week, espnByGSIS, season)
		if !ok {
			continue
		}
		row, exists := byKey[key]
		if !exists {
			continue
		}
		row.NGSStackedBoxPct = r.StackedBoxPct
		row.NGSRYOEPerAtt = r.RYOEPerAtt
		row.NGSRushEfficiency = r.Efficiency
		byKey[key] = row
	}
}

func mergeNGSReceiving(
	byKey map[nflversePlayerWeekKey]db.NFLversePlayerWeek,
	rows []nflverse.NGSReceiving,
	espnByGSIS map[string]string,
	season int,
) {
	for _, r := range rows {
		key, ok := ngsWeekKey(r.PlayerID, r.Season, r.SeasonType, r.Week, espnByGSIS, season)
		if !ok {
			continue
		}
		row, exists := byKey[key]
		if !exists {
			continue
		}
		row.NGSAvgCushion = r.AvgCushion
		row.NGSAvgSeparation = r.AvgSeparation
		row.NGSYACAboveExp = r.YACAboveExp
		byKey[key] = row
	}
}
