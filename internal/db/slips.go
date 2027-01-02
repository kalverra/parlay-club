package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

// eastern is the zone the kickoff windows and slates use.
var eastern = tz.Eastern

// Errors a caller can act on.
var (
	// ErrSlipNotFound is returned when a slip lookup matches no row.
	ErrSlipNotFound = errors.New("slip not found")
	// ErrSlipNameRequired is returned when CreateSlip or UpdateSlip gets a blank name.
	ErrSlipNameRequired = errors.New("slip name required")
	// ErrSlipNameTaken is returned when a slip with that name already exists in the group and week.
	ErrSlipNameTaken = errors.New("slip name already taken")
	// ErrSlateScopeInvalid is returned when a slate scope is not one the schema allows.
	ErrSlateScopeInvalid = errors.New("invalid slate scope")
	// ErrLegsPerMemberRange is returned when legs_per_member is outside 1-5.
	ErrLegsPerMemberRange = errors.New("legs per member must be between 1 and 5")
	// ErrSlipMembersRequired is returned when a new slip has no members.
	ErrSlipMembersRequired = errors.New("slip needs at least one member")
	// ErrSlipGamesRequired is returned when a custom slip has no eligible games.
	ErrSlipGamesRequired = errors.New("select at least one game")
	// ErrSlipMemberNotFound is returned when a person is not on the slip.
	ErrSlipMemberNotFound = errors.New("slip member not found")
	// ErrSlipStatusInvalid is returned when a status is not one the schema allows.
	ErrSlipStatusInvalid = errors.New("invalid slip status")
	// ErrSlipResultInvalid is returned when a result is not one a slip can carry.
	ErrSlipResultInvalid = errors.New("invalid slip result")
	// ErrSlipModeInvalid is returned when a slip mode is not one the schema allows.
	ErrSlipModeInvalid = errors.New("invalid slip mode")
	// ErrChanceRuleInvalid is returned when a Versus chance rule is not one the schema allows.
	ErrChanceRuleInvalid = errors.New("invalid chance rule")
	// ErrChanceBoundsInvalid is returned when Versus Hit chance bounds are missing, out of 1-99, or inverted.
	ErrChanceBoundsInvalid = errors.New("invalid hit chance bounds")
)

// SlipMode identifies whether a slip is a shared Co-Op ticket or a head-to-head Versus match.
type SlipMode string

// The slip modes a slip or recurring schedule can carry.
const (
	SlipModeCoOp   SlipMode = "coop"
	SlipModeVersus SlipMode = "versus"
)

// Valid reports whether the mode is SlipModeCoOp or SlipModeVersus.
func (m SlipMode) Valid() bool {
	return m == SlipModeCoOp || m == SlipModeVersus
}

// IsVersus reports whether the mode is SlipModeVersus.
func (m SlipMode) IsVersus() bool {
	return m == SlipModeVersus
}

// Label returns the human-readable name for the slip mode.
func (m SlipMode) Label() string {
	if m == SlipModeVersus {
		return "Versus"
	}
	return "Co-Op"
}

// ChanceRule controls how Versus Hit chance bounds are enforced at pick time.
type ChanceRule string

// The Hit chance rules a Versus slip or recurring schedule can carry.
const (
	ChanceRuleNone   ChanceRule = "none"
	ChanceRulePerLeg ChanceRule = "per_leg"
	ChanceRuleTicket ChanceRule = "ticket"
)

// Valid reports whether the rule is ChanceRuleNone, ChanceRulePerLeg, or ChanceRuleTicket.
func (r ChanceRule) Valid() bool {
	return r == ChanceRuleNone || r == ChanceRulePerLeg || r == ChanceRuleTicket
}

// VersusRules holds the creator-chosen Hit chance constraint for a Versus slip.
type VersusRules struct {
	ChanceRule ChanceRule
	MinPct     *int
	MaxPct     *int
}

// Validate checks that the chance rule is known and its bounds are valid
// (between 1 and 99, min <= max, and at least one bound when ChanceRule != none).
func (r VersusRules) Validate() error {
	rule := r.ChanceRule
	if rule == "" {
		rule = ChanceRuleNone
	}
	if !rule.Valid() {
		return ErrChanceRuleInvalid
	}
	if rule == ChanceRuleNone {
		return nil
	}
	if r.MinPct == nil && r.MaxPct == nil {
		return ErrChanceBoundsInvalid
	}
	if r.MinPct != nil && (*r.MinPct < 1 || *r.MinPct > 99) {
		return ErrChanceBoundsInvalid
	}
	if r.MaxPct != nil && (*r.MaxPct < 1 || *r.MaxPct > 99) {
		return ErrChanceBoundsInvalid
	}
	if r.MinPct != nil && r.MaxPct != nil && *r.MinPct > *r.MaxPct {
		return ErrChanceBoundsInvalid
	}
	return nil
}

// normalizeModeAndRules defaults empty mode/rule, validates both, and clears
// chance bounds when mode is Co-Op or chance_rule is none.
func normalizeModeAndRules(mode SlipMode, rules VersusRules) (SlipMode, VersusRules, error) {
	if mode == "" {
		mode = SlipModeCoOp
	}
	if !mode.Valid() {
		return "", VersusRules{}, ErrSlipModeInvalid
	}
	if mode != SlipModeVersus {
		return mode, VersusRules{ChanceRule: ChanceRuleNone}, nil
	}
	if rules.ChanceRule == "" {
		rules.ChanceRule = ChanceRuleNone
	}
	if err := rules.Validate(); err != nil {
		return "", VersusRules{}, err
	}
	if rules.ChanceRule == ChanceRuleNone {
		return mode, VersusRules{ChanceRule: ChanceRuleNone}, nil
	}
	var minPct, maxPct *int
	if rules.MinPct != nil {
		v := *rules.MinPct
		minPct = &v
	}
	if rules.MaxPct != nil {
		v := *rules.MaxPct
		maxPct = &v
	}
	return mode, VersusRules{ChanceRule: rules.ChanceRule, MinPct: minPct, MaxPct: maxPct}, nil
}

// SlateScope identifies which games in a week belong on a slip.
type SlateScope string

// The slate scopes a slip can carry.
const (
	SlateScopeThursday   SlateScope = "thursday"
	SlateScopeSundayMain SlateScope = "sunday_main"
	SlateScopeWeekend    SlateScope = "weekend"
	SlateScopeFullWeek   SlateScope = "full_week"
	SlateScopeCustom     SlateScope = "custom"
)

// Valid reports whether the slate scope is one of SlateScopeThursday,
// SlateScopeSundayMain, SlateScopeWeekend, SlateScopeFullWeek, or
// SlateScopeCustom.
func (s SlateScope) Valid() bool {
	switch s {
	case SlateScopeThursday, SlateScopeSundayMain, SlateScopeWeekend, SlateScopeFullWeek, SlateScopeCustom:
		return true
	default:
		return false
	}
}

// ValidForSchedule reports whether the slate scope can be used on a recurring
// group slip schedule (excludes SlateScopeCustom).
func (s SlateScope) ValidForSchedule() bool {
	switch s {
	case SlateScopeThursday, SlateScopeSundayMain, SlateScopeWeekend, SlateScopeFullWeek:
		return true
	default:
		return false
	}
}

// Label returns the human-readable description of the slate scope.
func (s SlateScope) Label() string {
	switch s {
	case SlateScopeThursday:
		return "Thursday Slate"
	case SlateScopeWeekend:
		return "Weekend Slate"
	case SlateScopeFullWeek:
		return "Full Week"
	case SlateScopeCustom:
		return "Custom"
	case SlateScopeSundayMain:
		return "Sunday Slate"
	default:
		return SlateScopeSundayMain.Label()
	}
}

// Matches reports whether kickoff falls within this slate scope in Eastern
// time. If the slate scope is unset or unknown, it defaults to Sunday Main.
func (s SlateScope) Matches(kickoff time.Time) bool {
	day := kickoff.In(eastern).Weekday()
	switch s {
	case SlateScopeThursday:
		return day == time.Thursday
	case SlateScopeWeekend:
		return day == time.Saturday || day == time.Sunday || day == time.Monday
	case SlateScopeFullWeek:
		return true
	case SlateScopeSundayMain:
		return day == time.Sunday || day == time.Monday
	default:
		return SlateScopeSundayMain.Matches(kickoff)
	}
}

// MaxCoOpLegsPerMember is the per-member leg cap for Co-Op and Versus slips.
const MaxCoOpLegsPerMember = 5

// MaxSlipLegsPerMember is the database cap for slips.legs_per_member, widened
// to 20 for Single-Player drafts.
const MaxSlipLegsPerMember = 20

// DraftSlipName returns the internal unique name reserved for a user's
// uncommitted Single-Player draft slip in a group and week.
func DraftSlipName(userID int64) string {
	return fmt.Sprintf("__draft__:%d", userID)
}

// SlipStatus is where a slip sits between draft building, open editing, and grading.
type SlipStatus string

// The statuses a slip can carry.
const (
	SlipDraft  SlipStatus = "DRAFT"
	SlipOpen   SlipStatus = "OPEN"
	SlipLocked SlipStatus = "LOCKED"
	SlipGraded SlipStatus = "GRADED"
)

// Valid reports whether the status is one of SlipDraft, SlipOpen, SlipLocked,
// or SlipGraded.
func (s SlipStatus) Valid() bool {
	switch s {
	case SlipDraft, SlipOpen, SlipLocked, SlipGraded:
		return true
	default:
		return false
	}
}

// IsEditable reports whether legs can be added, changed, or removed on a slip
// in this status.
func (s SlipStatus) IsEditable() bool {
	return s == SlipOpen || s == SlipDraft
}

// Slip is one shared parlay inside a group and a week.
type Slip struct {
	ID            int64
	GroupID       int64
	WeekID        int64
	ScheduleID    *int64
	Name          string
	Pitch         string
	SlateScope    SlateScope
	GameIDs       []string // populated when SlateScope == SlateScopeCustom
	LegsPerMember int
	Mode          SlipMode
	Rules         VersusRules
	Status        SlipStatus
	Result        parlay.Result
	CreatedAt     time.Time
}

// SlipCreateOptions holds optional mode, Versus rules, and custom game IDs for
// CreateSlipWithOptions.
type SlipCreateOptions struct {
	Mode    SlipMode
	Rules   VersusRules
	GameIDs []string
}

// SlipMember is one person on a slip, with the times they marked the bet
// placed or ready if they have.
type SlipMember struct {
	User     User
	PlacedAt *time.Time
	ReadyAt  *time.Time
}

// slipColumns is the column list every slip query scans, in scanSlip order.
const slipColumns = `
	id, group_id, week_id, schedule_id, name, pitch, slate_scope, legs_per_member,
	mode, chance_rule, chance_min_pct, chance_max_pct, status, result, created_at`

// CreateSlip adds a slip and its members in one transaction. The name is
// trimmed, and a blank one is refused. If slateScope is empty, it defaults to
// SlateScopeSundayMain. An invalid slateScope returns ErrSlateScopeInvalid.
// At least one member is required. Repeat member IDs are ignored.
func (s *Store) CreateSlip(
	ctx context.Context,
	groupID, weekID int64,
	scheduleID *int64,
	name string,
	slateScope SlateScope,
	legsPerMember int,
	memberIDs []int64,
) (Slip, error) {
	return s.CreateSlipWithGames(ctx, groupID, weekID, scheduleID, name, slateScope, legsPerMember, memberIDs, nil)
}

// CreateSlipWithGames adds a slip, its members, and (when slateScope is
// SlateScopeCustom) its eligible game IDs in one transaction. Custom slips
// require at least one valid game in weekID, with duplicate game IDs ignored.
func (s *Store) CreateSlipWithGames(
	ctx context.Context,
	groupID, weekID int64,
	scheduleID *int64,
	name string,
	slateScope SlateScope,
	legsPerMember int,
	memberIDs []int64,
	gameIDs []string,
) (Slip, error) {
	return s.CreateSlipWithOptions(
		ctx, groupID, weekID, scheduleID, name, slateScope, legsPerMember, memberIDs,
		SlipCreateOptions{GameIDs: gameIDs},
	)
}

// CreateSlipWithOptions adds a slip, its members, and optional mode, Versus
// rules, and custom game IDs in one transaction. An empty Mode defaults to
// SlipModeCoOp, and bounds are cleared for Co-Op or ChanceRuleNone.
func (s *Store) CreateSlipWithOptions(
	ctx context.Context,
	groupID, weekID int64,
	scheduleID *int64,
	name string,
	slateScope SlateScope,
	legsPerMember int,
	memberIDs []int64,
	opts SlipCreateOptions,
) (Slip, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Slip{}, ErrSlipNameRequired
	}
	if slateScope == "" {
		slateScope = SlateScopeSundayMain
	}
	if !slateScope.Valid() {
		return Slip{}, ErrSlateScopeInvalid
	}
	if legsPerMember < 1 || legsPerMember > MaxCoOpLegsPerMember {
		return Slip{}, ErrLegsPerMemberRange
	}
	if len(memberIDs) == 0 {
		return Slip{}, ErrSlipMembersRequired
	}
	mode, rules, err := normalizeModeAndRules(opts.Mode, opts.Rules)
	if err != nil {
		return Slip{}, err
	}

	var dedupedGames []string
	if slateScope == SlateScopeCustom {
		dedupedGames = dedupeGameIDs(opts.GameIDs)
		if len(dedupedGames) == 0 {
			return Slip{}, ErrSlipGamesRequired
		}
	}

	var slip Slip
	err = s.TxNamed(ctx, "create_slip", func(tx *Store) error {
		if slateScope == SlateScopeCustom {
			if err := tx.verifyGamesInWeek(ctx, weekID, dedupedGames); err != nil {
				return err
			}
		}

		result, err := tx.conn().ExecContext(ctx, `
			INSERT INTO slips (
				group_id, week_id, schedule_id, name, slate_scope, legs_per_member,
				mode, chance_rule, chance_min_pct, chance_max_pct
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			groupID, weekID, scheduleID, name, string(slateScope), legsPerMember,
			string(mode), string(rules.ChanceRule), nullableInt(rules.MinPct), nullableInt(rules.MaxPct),
		)
		if err != nil {
			if isConstraintUnique(err) {
				return fmt.Errorf("insert slip: %w", ErrSlipNameTaken)
			}
			return fmt.Errorf("insert slip: %w", err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert slip: %w", err)
		}
		for _, userID := range memberIDs {
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT INTO slip_members (slip_id, user_id) VALUES (?, ?)
				ON CONFLICT (slip_id, user_id) DO NOTHING`, id, userID); err != nil {
				return fmt.Errorf("add member %d to slip %d: %w", userID, id, err)
			}
		}
		for _, gameID := range dedupedGames {
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT INTO slip_games (slip_id, game_id) VALUES (?, ?)
				ON CONFLICT (slip_id, game_id) DO NOTHING`, id, gameID); err != nil {
				return fmt.Errorf("add game %q to slip %d: %w", gameID, id, err)
			}
		}

		slip, err = tx.SlipByID(ctx, id)
		return err
	})
	if err != nil {
		return Slip{}, fmt.Errorf("create slip %q: %w", name, err)
	}
	return slip, nil
}

// dedupeGameIDs trims, drops blanks, and deduplicates game IDs in order.
func dedupeGameIDs(gameIDs []string) []string {
	if len(gameIDs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(gameIDs))
	out := make([]string, 0, len(gameIDs))
	for _, raw := range gameIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// verifyGamesInWeek checks that every game ID exists in weekID.
func (s *Store) verifyGamesInWeek(ctx context.Context, weekID int64, gameIDs []string) error {
	rows, err := s.readConn().QueryContext(ctx, `SELECT id FROM games WHERE week_id = ?`, weekID)
	if err != nil {
		return fmt.Errorf("verify games in week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	valid := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("verify games in week %d: %w", weekID, err)
		}
		valid[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("verify games in week %d: %w", weekID, err)
	}

	for _, id := range gameIDs {
		if _, ok := valid[id]; !ok {
			return fmt.Errorf("game %q not in week %d: %w", id, weekID, ErrGameNotFound)
		}
	}
	return nil
}

// SlipByID returns the slip with the given ID. A missing row wraps
// ErrSlipNotFound.
func (s *Store) SlipByID(ctx context.Context, id int64) (Slip, error) {
	slip, err := scanSlip(s.readConn().QueryRowContext(ctx,
		"SELECT"+slipColumns+" FROM slips WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Slip{}, fmt.Errorf("slip %d: %w", id, ErrSlipNotFound)
	}
	if err != nil {
		return Slip{}, fmt.Errorf("slip %d: %w", id, err)
	}
	if err := s.hydrateSlipGameIDs(ctx, &slip); err != nil {
		return Slip{}, fmt.Errorf("slip %d: %w", id, err)
	}
	return slip, nil
}

// DraftSlipForWeek returns the user's uncommitted DRAFT slip for a group and
// week if one exists.
func (s *Store) DraftSlipForWeek(ctx context.Context, groupID, weekID, userID int64) (Slip, bool, error) {
	slip, err := scanSlip(s.readConn().QueryRowContext(ctx,
		"SELECT"+slipColumns+`
		FROM slips
		WHERE group_id = ? AND week_id = ? AND name = ? AND status = ?`,
		groupID, weekID, DraftSlipName(userID), string(SlipDraft)))
	if errors.Is(err, sql.ErrNoRows) {
		return Slip{}, false, nil
	}
	if err != nil {
		return Slip{}, false, fmt.Errorf("draft slip for group %d week %d user %d: %w", groupID, weekID, userID, err)
	}
	if err := s.hydrateSlipGameIDs(ctx, &slip); err != nil {
		return Slip{}, false, fmt.Errorf("draft slip for group %d week %d user %d: %w", groupID, weekID, userID, err)
	}
	return slip, true, nil
}

// FindOrCreateDraftSlip returns the user's existing DRAFT slip for a group and
// week, or creates a new full-week Co-Op DRAFT slip with userID as sole member.
func (s *Store) FindOrCreateDraftSlip(ctx context.Context, groupID, weekID, userID int64) (Slip, error) {
	var slip Slip
	name := DraftSlipName(userID)
	err := s.TxNamed(ctx, "find_or_create_draft_slip", func(tx *Store) error {
		existing, found, err := tx.DraftSlipForWeek(ctx, groupID, weekID, userID)
		if err != nil {
			return err
		}
		if found {
			slip = existing
			return nil
		}

		result, err := tx.conn().ExecContext(ctx, `
			INSERT INTO slips (
				group_id, week_id, name, slate_scope, legs_per_member,
				mode, chance_rule, status
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			groupID, weekID, name, string(SlateScopeFullWeek), 1,
			string(SlipModeCoOp), string(ChanceRuleNone), string(SlipDraft),
		)
		if err != nil {
			if isConstraintUnique(err) {
				return fmt.Errorf("insert draft slip: %w", ErrSlipNameTaken)
			}
			return fmt.Errorf("insert draft slip: %w", err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert draft slip: %w", err)
		}
		if _, err := tx.conn().ExecContext(ctx, `
			INSERT INTO slip_members (slip_id, user_id) VALUES (?, ?)
			ON CONFLICT (slip_id, user_id) DO NOTHING`, id, userID); err != nil {
			return fmt.Errorf("add member %d to draft slip %d: %w", userID, id, err)
		}

		slip, err = tx.SlipByID(ctx, id)
		return err
	})
	if err != nil {
		return Slip{}, fmt.Errorf("find or create draft slip: %w", err)
	}
	return slip, nil
}

// CommitDraftSlip atomically promotes a DRAFT slip to OPEN or LOCKED with its
// final name, inferred slate scope, custom game IDs, and leg count.
func (s *Store) CommitDraftSlip(
	ctx context.Context,
	slipID int64,
	name string,
	slateScope SlateScope,
	gameIDs []string,
	legsPerMember int,
	status SlipStatus,
) (Slip, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Slip{}, ErrSlipNameRequired
	}
	if !slateScope.Valid() {
		return Slip{}, ErrSlateScopeInvalid
	}
	if legsPerMember < 1 || legsPerMember > MaxSlipLegsPerMember {
		return Slip{}, fmt.Errorf(
			"legs per member must be between 1 and %d: %w",
			MaxSlipLegsPerMember,
			ErrLegsPerMemberRange,
		)
	}
	if status != SlipOpen && status != SlipLocked {
		return Slip{}, ErrSlipStatusInvalid
	}

	var dedupedGames []string
	if slateScope == SlateScopeCustom {
		dedupedGames = dedupeGameIDs(gameIDs)
		if len(dedupedGames) == 0 {
			return Slip{}, ErrSlipGamesRequired
		}
	}

	var updated Slip
	err := s.TxNamed(ctx, "commit_draft_slip", func(tx *Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}
		if slip.Status != SlipDraft {
			return fmt.Errorf("slip %d is not a draft: %w", slipID, ErrSlipStatusInvalid)
		}
		if slateScope == SlateScopeCustom {
			if err := tx.verifyGamesInWeek(ctx, slip.WeekID, dedupedGames); err != nil {
				return err
			}
		}

		res, err := tx.conn().ExecContext(ctx, `
			UPDATE slips
			SET name = ?, slate_scope = ?, legs_per_member = ?, status = ?
			WHERE id = ? AND status = ?`,
			name, string(slateScope), legsPerMember, string(status), slipID, string(SlipDraft),
		)
		if err != nil {
			if isConstraintUnique(err) {
				return fmt.Errorf("commit draft slip %d: %w", slipID, ErrSlipNameTaken)
			}
			return fmt.Errorf("commit draft slip %d: %w", slipID, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("commit draft slip %d: %w", slipID, err)
		}
		if affected == 0 {
			return fmt.Errorf("slip %d is not a draft: %w", slipID, ErrSlipStatusInvalid)
		}

		if _, err := tx.conn().ExecContext(ctx, `DELETE FROM slip_games WHERE slip_id = ?`, slipID); err != nil {
			return fmt.Errorf("clear games for draft slip %d: %w", slipID, err)
		}
		for _, gameID := range dedupedGames {
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT INTO slip_games (slip_id, game_id) VALUES (?, ?)
				ON CONFLICT (slip_id, game_id) DO NOTHING`, slipID, gameID); err != nil {
				return fmt.Errorf("add game %q to draft slip %d: %w", gameID, slipID, err)
			}
		}

		updated, err = tx.SlipByID(ctx, slipID)
		return err
	})
	if err != nil {
		return Slip{}, fmt.Errorf("commit draft slip %d: %w", slipID, err)
	}
	return updated, nil
}

// EnsureSlipShareToken returns the slip's stable share token, generating and
// persisting a 16-byte random hex token if none is set yet. Concurrent callers
// never overwrite an existing token. A missing slip wraps ErrSlipNotFound, and
// a DRAFT slip returns ErrSlipStatusInvalid.
func (s *Store) EnsureSlipShareToken(ctx context.Context, slipID int64) (string, error) {
	var (
		stored sql.NullString
		status string
	)
	err := s.readConn().QueryRowContext(ctx,
		"SELECT share_token, status FROM slips WHERE id = ?", slipID,
	).Scan(&stored, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("slip %d: %w", slipID, ErrSlipNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("ensure share token for slip %d: %w", slipID, err)
	}
	if SlipStatus(status) == SlipDraft {
		return "", fmt.Errorf("ensure share token for draft slip %d: %w", slipID, ErrSlipStatusInvalid)
	}
	if stored.Valid && stored.String != "" {
		return stored.String, nil
	}

	token, err := randomHexToken(16)
	if err != nil {
		return "", fmt.Errorf("ensure share token for slip %d: %w", slipID, err)
	}
	if _, err := s.conn().ExecContext(ctx,
		"UPDATE slips SET share_token = ? WHERE id = ? AND share_token IS NULL AND status != ?",
		token, slipID, string(SlipDraft),
	); err != nil {
		return "", fmt.Errorf("ensure share token for slip %d: %w", slipID, err)
	}

	err = s.conn().QueryRowContext(ctx,
		"SELECT share_token FROM slips WHERE id = ?", slipID,
	).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("slip %d: %w", slipID, ErrSlipNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("ensure share token for slip %d: %w", slipID, err)
	}
	return stored.String, nil
}

// SlipByShareToken returns the slip matching token. An empty or unknown token
// wraps ErrSlipNotFound. Draft slips are never returned.
func (s *Store) SlipByShareToken(ctx context.Context, token string) (Slip, error) {
	if token == "" {
		return Slip{}, fmt.Errorf("slip by share token: %w", ErrSlipNotFound)
	}
	slip, err := scanSlip(s.readConn().QueryRowContext(ctx,
		"SELECT"+slipColumns+" FROM slips WHERE share_token = ? AND status != ?", token, string(SlipDraft)))
	if errors.Is(err, sql.ErrNoRows) {
		return Slip{}, fmt.Errorf("slip by share token: %w", ErrSlipNotFound)
	}
	if err != nil {
		return Slip{}, fmt.Errorf("slip by share token: %w", err)
	}
	if err := s.hydrateSlipGameIDs(ctx, &slip); err != nil {
		return Slip{}, fmt.Errorf("slip by share token: %w", err)
	}
	return slip, nil
}

// SlipsForWeek returns a group's non-draft slips in one week, newest first.
func (s *Store) SlipsForWeek(ctx context.Context, groupID, weekID int64) ([]Slip, error) {
	rows, err := s.readConn().QueryContext(ctx,
		"SELECT"+slipColumns+`
		FROM slips
		WHERE group_id = ? AND week_id = ? AND status != ?
		ORDER BY created_at DESC, id DESC`, groupID, weekID, string(SlipDraft))
	if err != nil {
		return nil, fmt.Errorf("list slips for group %d in week %d: %w", groupID, weekID, err)
	}
	defer func() { _ = rows.Close() }()

	slips := make([]Slip, 0)
	for rows.Next() {
		slip, err := scanSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("list slips for group %d in week %d: %w", groupID, weekID, err)
		}
		slips = append(slips, slip)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list slips for group %d in week %d: %w", groupID, weekID, err)
	}
	if err := s.hydrateSlipsGameIDs(ctx, slips); err != nil {
		return nil, fmt.Errorf("list slips for group %d in week %d: %w", groupID, weekID, err)
	}
	return slips, nil
}

// SlipWithLegs pairs a slip with its legs in added order.
type SlipWithLegs struct {
	Slip Slip
	Legs []Leg
}

// SlipsWithLegsForWeek returns slips in one week along with their legs in
// added order, ordered oldest slip first (matching SlipIDsForWeek). A zero
// groupID matches all groups, and an empty status matches all statuses. An
// unknown non-empty status returns ErrSlipStatusInvalid.
func (s *Store) SlipsWithLegsForWeek(
	ctx context.Context,
	weekID, groupID int64,
	status SlipStatus,
) ([]SlipWithLegs, error) {
	if status != "" && !status.Valid() {
		return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, ErrSlipStatusInvalid)
	}

	clauses := []string{"week_id = ?"}
	args := []any{weekID}
	if groupID != 0 {
		clauses = append(clauses, "group_id = ?")
		args = append(args, groupID)
	}
	if status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, string(status))
	} else {
		clauses = append(clauses, "status != ?")
		args = append(args, string(SlipDraft))
	}

	// #nosec G202 -- clauses contains only static column predicates.
	query := "SELECT" + slipColumns + " FROM slips WHERE " + strings.Join(clauses, " AND ") + " ORDER BY id"
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	slips := make([]Slip, 0)
	slipIDs := make([]int64, 0)
	for rows.Next() {
		slip, err := scanSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, err)
		}
		slips = append(slips, slip)
		slipIDs = append(slipIDs, slip.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, err)
	}
	if len(slips) == 0 {
		return []SlipWithLegs{}, nil
	}
	if err := s.hydrateSlipsGameIDs(ctx, slips); err != nil {
		return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, err)
	}

	legsBySlip, err := s.LegsForSlips(ctx, slipIDs)
	if err != nil {
		return nil, fmt.Errorf("list slips with legs for week %d: %w", weekID, err)
	}

	out := make([]SlipWithLegs, len(slips))
	for i, slip := range slips {
		legs := legsBySlip[slip.ID]
		if legs == nil {
			legs = []Leg{}
		}
		out[i] = SlipWithLegs{
			Slip: slip,
			Legs: legs,
		}
	}
	return out, nil
}

// SlipIDsForWeek returns every non-draft slip ID in a week across all groups,
// oldest first. Refresh uses it to signal every affected slip after a board
// change.
func (s *Store) SlipIDsForWeek(ctx context.Context, weekID int64) ([]int64, error) {
	rows, err := s.readConn().QueryContext(ctx,
		"SELECT id FROM slips WHERE week_id = ? AND status != ? ORDER BY id", weekID, string(SlipDraft))
	if err != nil {
		return nil, fmt.Errorf("list slip ids for week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list slip ids for week %d: %w", weekID, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list slip ids for week %d: %w", weekID, err)
	}
	return ids, nil
}

// NewestSlipForWeek returns the most recently created non-draft slip in a
// group's week. A missing row wraps ErrSlipNotFound.
func (s *Store) NewestSlipForWeek(ctx context.Context, groupID, weekID int64) (Slip, error) {
	slip, err := scanSlip(s.readConn().QueryRowContext(ctx,
		"SELECT"+slipColumns+`
		FROM slips
		WHERE group_id = ? AND week_id = ? AND status != ?
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, groupID, weekID, string(SlipDraft)))
	if errors.Is(err, sql.ErrNoRows) {
		return Slip{}, fmt.Errorf("newest slip for group %d in week %d: %w", groupID, weekID, ErrSlipNotFound)
	}
	if err != nil {
		return Slip{}, fmt.Errorf("newest slip for group %d in week %d: %w", groupID, weekID, err)
	}
	if err := s.hydrateSlipGameIDs(ctx, &slip); err != nil {
		return Slip{}, fmt.Errorf("newest slip for group %d in week %d: %w", groupID, weekID, err)
	}
	return slip, nil
}

// RecentSlipRow pairs a slip with its week metadata for group overview listings.
type RecentSlipRow struct {
	Slip Slip
	Week Week
}

// RecentSlipsForGroup returns up to limit of a group's most recent slips paired
// with their week metadata, ordered by week_id DESC, id DESC.
func (s *Store) RecentSlipsForGroup(ctx context.Context, groupID int64, limit int) ([]RecentSlipRow, error) {
	if limit <= 0 {
		return []RecentSlipRow{}, nil
	}

	rows, err := s.readConn().QueryContext(ctx, `
		SELECT `+prefixedSlipColumns("s")+`,
			wk.id, wk.season, wk.season_type, wk.week_num
		FROM slips s
		JOIN weeks wk ON wk.id = s.week_id
		WHERE s.group_id = ? AND s.status != ?
		ORDER BY s.week_id DESC, s.id DESC
		LIMIT ?`, groupID, string(SlipDraft), limit)
	if err != nil {
		return nil, fmt.Errorf("list recent slips for group %d: %w", groupID, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RecentSlipRow, 0)
	slips := make([]Slip, 0)
	for rows.Next() {
		row, err := scanGradedSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("list recent slips for group %d: %w", groupID, err)
		}
		out = append(out, RecentSlipRow(row))
		slips = append(slips, row.Slip)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list recent slips for group %d: %w", groupID, err)
	}
	if err := s.hydrateSlipsGameIDs(ctx, slips); err != nil {
		return nil, fmt.Errorf("list recent slips for group %d: %w", groupID, err)
	}
	for i := range out {
		out[i].Slip = slips[i]
	}
	return out, nil
}

// UserSlipRow pairs a slip with its group name and member count for
// cross-group listings such as the unified Live page.
type UserSlipRow struct {
	Slip             Slip
	GroupName        string
	GroupMemberCount int
}

// ActiveSlipsForUser returns every active or live-eligible slip across all
// groups userID belongs to: OPEN and LOCKED slips, plus GRADED slips that still
// have at least one leg tied to a LIVE or SCHEDULED game. Results are ordered
// by week (season DESC, season_type DESC, week_num DESC), then newest slip
// first (created_at DESC, id DESC).
func (s *Store) ActiveSlipsForUser(ctx context.Context, userID int64) ([]UserSlipRow, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT `+prefixedSlipColumns("s")+`,
			g.name,
			(SELECT COUNT(*) FROM group_members gm2 WHERE gm2.group_id = g.id)
		FROM slips s
		JOIN group_members gm ON gm.group_id = s.group_id AND gm.user_id = ?
		JOIN groups g ON g.id = s.group_id
		JOIN weeks w ON w.id = s.week_id
		WHERE s.status IN (?, ?)
		   OR (
				s.status = ?
				AND EXISTS (
					SELECT 1
					FROM legs l
					JOIN games game ON game.id = l.game_id
					WHERE l.slip_id = s.id
					  AND game.status IN (?, ?)
				)
			)
		ORDER BY w.season DESC, w.season_type DESC, w.week_num DESC, s.created_at DESC, s.id DESC`,
		userID,
		string(SlipOpen), string(SlipLocked),
		string(SlipGraded),
		string(GameLive), string(GameScheduled),
	)
	if err != nil {
		return nil, fmt.Errorf("list active slips for user %d: %w", userID, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]UserSlipRow, 0)
	slips := make([]Slip, 0)
	for rows.Next() {
		row, err := scanUserSlipRow(rows)
		if err != nil {
			return nil, fmt.Errorf("list active slips for user %d: %w", userID, err)
		}
		out = append(out, row)
		slips = append(slips, row.Slip)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list active slips for user %d: %w", userID, err)
	}
	if err := s.hydrateSlipsGameIDs(ctx, slips); err != nil {
		return nil, fmt.Errorf("list active slips for user %d: %w", userID, err)
	}
	for i := range out {
		out[i].Slip = slips[i]
	}
	return out, nil
}

// scanUserSlipRow reads prefixedSlipColumns followed by group name and member count.
func scanUserSlipRow(row rowScanner) (UserSlipRow, error) {
	var (
		out        UserSlipRow
		scheduleID sql.NullInt64
		slateScope string
		mode       string
		chanceRule string
		minPct     sql.NullInt64
		maxPct     sql.NullInt64
		status     string
		result     string
		createdAt  string
	)
	if err := row.Scan(
		&out.Slip.ID,
		&out.Slip.GroupID,
		&out.Slip.WeekID,
		&scheduleID,
		&out.Slip.Name,
		&out.Slip.Pitch,
		&slateScope,
		&out.Slip.LegsPerMember,
		&mode,
		&chanceRule,
		&minPct,
		&maxPct,
		&status,
		&result,
		&createdAt,
		&out.GroupName,
		&out.GroupMemberCount,
	); err != nil {
		return UserSlipRow{}, err
	}

	if scheduleID.Valid {
		out.Slip.ScheduleID = &scheduleID.Int64
	}
	parsed, err := scanTimestamp(createdAt)
	if err != nil {
		return UserSlipRow{}, err
	}
	out.Slip.SlateScope = SlateScope(slateScope)
	out.Slip.Mode = SlipMode(mode)
	out.Slip.Rules = VersusRules{
		ChanceRule: ChanceRule(chanceRule),
		MinPct:     nullableIntPtr(minPct),
		MaxPct:     nullableIntPtr(maxPct),
	}
	out.Slip.Status = SlipStatus(status)
	out.Slip.Result = parlay.Result(result)
	out.Slip.CreatedAt = parsed
	return out, nil
}

// PreviousSlip returns the latest non-draft slip for a group in weekID or any
// earlier week. It is the slip a create form copies its defaults from, so a
// second slip in the same week copies that week's first slip. A group with no
// slip that old wraps ErrSlipNotFound.
func (s *Store) PreviousSlip(ctx context.Context, groupID, weekID int64) (Slip, error) {
	slip, err := scanSlip(s.readConn().QueryRowContext(ctx,
		"SELECT"+slipColumns+`
		FROM slips
		WHERE group_id = ? AND week_id <= ? AND status != ?
		ORDER BY week_id DESC, created_at DESC, id DESC
		LIMIT 1`, groupID, weekID, string(SlipDraft)))
	if errors.Is(err, sql.ErrNoRows) {
		return Slip{}, fmt.Errorf("previous slip for group %d before week %d: %w", groupID, weekID, ErrSlipNotFound)
	}
	if err != nil {
		return Slip{}, fmt.Errorf("previous slip for group %d before week %d: %w", groupID, weekID, err)
	}
	if err := s.hydrateSlipGameIDs(ctx, &slip); err != nil {
		return Slip{}, fmt.Errorf("previous slip for group %d before week %d: %w", groupID, weekID, err)
	}
	return slip, nil
}

// SlipMembers returns a slip's people and their placed/ready times, ordered by user ID.
func (s *Store) SlipMembers(ctx context.Context, slipID int64) ([]SlipMember, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT u.id, u.name, u.avatar_color, u.home_book, u.active, u.email, u.picture_url, m.placed_at, m.ready_at
		FROM users u
		JOIN slip_members m ON m.user_id = u.id
		WHERE m.slip_id = ?
		ORDER BY u.id`, slipID)
	if err != nil {
		return nil, fmt.Errorf("list members of slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	members := make([]SlipMember, 0)
	for rows.Next() {
		var (
			member   SlipMember
			color    string
			homeBook sql.NullString
			email    sql.NullString
			picture  sql.NullString
			placedAt sql.NullString
			readyAt  sql.NullString
		)
		if err := rows.Scan(
			&member.User.ID,
			&member.User.Name,
			&color,
			&homeBook,
			&member.User.Active,
			&email,
			&picture,
			&placedAt,
			&readyAt,
		); err != nil {
			return nil, fmt.Errorf("list members of slip %d: %w", slipID, err)
		}
		member.User.AvatarColor = AvatarColor(color)
		if homeBook.Valid {
			member.User.HomeBook = &homeBook.String
		}
		if email.Valid {
			member.User.Email = email.String
		}
		if picture.Valid {
			member.User.PictureURL = picture.String
		}
		if placedAt.Valid {
			placed, err := scanTimestamp(placedAt.String)
			if err != nil {
				return nil, fmt.Errorf("list members of slip %d: %w", slipID, err)
			}
			member.PlacedAt = &placed
		}
		if readyAt.Valid {
			ready, err := scanTimestamp(readyAt.String)
			if err != nil {
				return nil, fmt.Errorf("list members of slip %d: %w", slipID, err)
			}
			member.ReadyAt = &ready
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list members of slip %d: %w", slipID, err)
	}
	return members, nil
}

// SlipMemberIDs returns a slip's user IDs in order.
func (s *Store) SlipMemberIDs(ctx context.Context, slipID int64) ([]int64, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT user_id FROM slip_members WHERE slip_id = ? ORDER BY user_id`, slipID)
	if err != nil {
		return nil, fmt.Errorf("list member IDs of slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list member IDs of slip %d: %w", slipID, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list member IDs of slip %d: %w", slipID, err)
	}
	return ids, nil
}

// AddSlipMember puts a person on a slip. Adding someone already there changes
// nothing.
func (s *Store) AddSlipMember(ctx context.Context, slipID, userID int64) error {
	if _, err := s.conn().ExecContext(ctx, `
		INSERT INTO slip_members (slip_id, user_id) VALUES (?, ?)
		ON CONFLICT (slip_id, user_id) DO NOTHING`, slipID, userID); err != nil {
		return fmt.Errorf("add user %d to slip %d: %w", userID, slipID, err)
	}
	return nil
}

// RemoveSlipMember takes a person off a slip and leaves their legs alone. A
// person who is not on the slip wraps ErrSlipMemberNotFound.
func (s *Store) RemoveSlipMember(ctx context.Context, slipID, userID int64) error {
	result, err := s.conn().ExecContext(ctx,
		"DELETE FROM slip_members WHERE slip_id = ? AND user_id = ?", slipID, userID)
	if err != nil {
		return fmt.Errorf("remove user %d from slip %d: %w", userID, slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove user %d from slip %d: %w", userID, slipID, err)
	}
	if affected == 0 {
		return fmt.Errorf("remove user %d from slip %d: %w", userID, slipID, ErrSlipMemberNotFound)
	}
	return nil
}

// SetSlipMemberPlaced sets or clears one member's placed_at. A nil time clears
// it. A person who is not on the slip wraps ErrSlipMemberNotFound.
func (s *Store) SetSlipMemberPlaced(ctx context.Context, slipID, userID int64, at *time.Time) error {
	var value any
	if at != nil {
		value = at.UTC().Format(time.RFC3339)
	}

	result, err := s.conn().ExecContext(
		ctx,
		"UPDATE slip_members SET placed_at = ? WHERE slip_id = ? AND user_id = ?",
		value,
		slipID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("set placed for user %d on slip %d: %w", userID, slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("set placed for user %d on slip %d: %w", userID, slipID, err)
	}
	if affected == 0 {
		return fmt.Errorf("set placed for user %d on slip %d: %w", userID, slipID, ErrSlipMemberNotFound)
	}
	return nil
}

// SetSlipMemberReady sets or clears one member's ready_at. A nil time clears
// it. A person who is not on the slip wraps ErrSlipMemberNotFound.
func (s *Store) SetSlipMemberReady(ctx context.Context, slipID, userID int64, at *time.Time) error {
	var value any
	if at != nil {
		value = at.UTC().Format(time.RFC3339)
	}

	result, err := s.conn().ExecContext(
		ctx,
		"UPDATE slip_members SET ready_at = ? WHERE slip_id = ? AND user_id = ?",
		value,
		slipID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("set ready for user %d on slip %d: %w", userID, slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("set ready for user %d on slip %d: %w", userID, slipID, err)
	}
	if affected == 0 {
		return fmt.Errorf("set ready for user %d on slip %d: %w", userID, slipID, ErrSlipMemberNotFound)
	}
	return nil
}

// ClearSlipMemberPlaced clears placed_at for one member of slipID if it was
// non-NULL, returning true when a timestamp was cleared.
func (s *Store) ClearSlipMemberPlaced(ctx context.Context, slipID, userID int64) (bool, error) {
	result, err := s.conn().ExecContext(
		ctx,
		"UPDATE slip_members SET placed_at = NULL WHERE slip_id = ? AND user_id = ? AND placed_at IS NOT NULL",
		slipID,
		userID,
	)
	if err != nil {
		return false, fmt.Errorf("clear placed for user %d on slip %d: %w", userID, slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("clear placed for user %d on slip %d: %w", userID, slipID, err)
	}
	return affected > 0, nil
}

// ClearSlipPlaced clears placed_at for every member of slipID and returns the
// user IDs whose placed_at was non-NULL, ordered by user ID.
func (s *Store) ClearSlipPlaced(ctx context.Context, slipID int64) ([]int64, error) {
	var userIDs []int64
	err := s.TxNamed(ctx, "clear_slip_placed", func(tx *Store) error {
		rows, err := tx.conn().QueryContext(ctx, `
			SELECT user_id
			FROM slip_members
			WHERE slip_id = ? AND placed_at IS NOT NULL
			ORDER BY user_id`, slipID)
		if err != nil {
			return fmt.Errorf("list placed members of slip %d: %w", slipID, err)
		}

		userIDs = make([]int64, 0)
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return fmt.Errorf("list placed members of slip %d: %w", slipID, err)
			}
			userIDs = append(userIDs, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return fmt.Errorf("list placed members of slip %d: %w", slipID, err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("list placed members of slip %d: %w", slipID, err)
		}
		if len(userIDs) == 0 {
			return nil
		}
		if _, err := tx.conn().ExecContext(ctx,
			"UPDATE slip_members SET placed_at = NULL WHERE slip_id = ? AND placed_at IS NOT NULL",
			slipID); err != nil {
			return fmt.Errorf("clear placed for slip %d: %w", slipID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return userIDs, nil
}

// UpdateSlip changes a slip's name and legs per member. The name is trimmed and
// checked like CreateSlip. A missing slip wraps ErrSlipNotFound.
func (s *Store) UpdateSlip(ctx context.Context, slipID int64, name string, legsPerMember int) (Slip, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Slip{}, ErrSlipNameRequired
	}
	if legsPerMember < 1 || legsPerMember > MaxCoOpLegsPerMember {
		return Slip{}, ErrLegsPerMemberRange
	}

	result, err := s.conn().ExecContext(ctx, `
		UPDATE slips SET name = ?, legs_per_member = ?
		WHERE id = ?`, name, legsPerMember, slipID)
	if err != nil {
		if isConstraintUnique(err) {
			return Slip{}, fmt.Errorf("update slip %d: %w", slipID, ErrSlipNameTaken)
		}
		return Slip{}, fmt.Errorf("update slip %d: %w", slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Slip{}, fmt.Errorf("update slip %d: %w", slipID, err)
	}
	if affected == 0 {
		return Slip{}, fmt.Errorf("update slip %d: %w", slipID, ErrSlipNotFound)
	}
	return s.SlipByID(ctx, slipID)
}

// UpdateSlipName changes a slip's name after trimming whitespace. A blank name
// returns ErrSlipNameRequired, a duplicate name in the same group and week
// returns ErrSlipNameTaken, and a missing slip wraps ErrSlipNotFound.
func (s *Store) UpdateSlipName(ctx context.Context, slipID int64, name string) (Slip, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Slip{}, ErrSlipNameRequired
	}

	result, err := s.conn().ExecContext(ctx, `
		UPDATE slips SET name = ?
		WHERE id = ?`, name, slipID)
	if err != nil {
		if isConstraintUnique(err) {
			return Slip{}, fmt.Errorf("rename slip %d: %w", slipID, ErrSlipNameTaken)
		}
		return Slip{}, fmt.Errorf("rename slip %d: %w", slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Slip{}, fmt.Errorf("rename slip %d: %w", slipID, err)
	}
	if affected == 0 {
		return Slip{}, fmt.Errorf("rename slip %d: %w", slipID, ErrSlipNotFound)
	}
	return s.SlipByID(ctx, slipID)
}

// UpdateSlipPitch replaces a slip's optional one-line pitch. A missing slip
// wraps ErrSlipNotFound.
func (s *Store) UpdateSlipPitch(ctx context.Context, slipID int64, pitch string) (Slip, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE slips SET pitch = ?
		WHERE id = ?`, pitch, slipID)
	if err != nil {
		return Slip{}, fmt.Errorf("update slip pitch %d: %w", slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Slip{}, fmt.Errorf("update slip pitch %d: %w", slipID, err)
	}
	if affected == 0 {
		return Slip{}, fmt.Errorf("update slip pitch %d: %w", slipID, ErrSlipNotFound)
	}
	return s.SlipByID(ctx, slipID)
}

// UpdateSlipScope updates a slip's slate scope and, for SlateScopeCustom,
// replaces its eligible games in one transaction. Switching away from
// SlateScopeCustom clears any existing slip_games rows.
func (s *Store) UpdateSlipScope(
	ctx context.Context,
	slipID int64,
	slateScope SlateScope,
	gameIDs []string,
) (Slip, error) {
	if !slateScope.Valid() {
		return Slip{}, ErrSlateScopeInvalid
	}

	var dedupedGames []string
	if slateScope == SlateScopeCustom {
		dedupedGames = dedupeGameIDs(gameIDs)
		if len(dedupedGames) == 0 {
			return Slip{}, ErrSlipGamesRequired
		}
	}

	var updated Slip
	err := s.TxNamed(ctx, "update_slip_slate_scope", func(tx *Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}
		if slateScope == SlateScopeCustom {
			if err := tx.verifyGamesInWeek(ctx, slip.WeekID, dedupedGames); err != nil {
				return err
			}
		}

		if _, err := tx.conn().ExecContext(ctx, `
			UPDATE slips SET slate_scope = ?
			WHERE id = ?`, string(slateScope), slipID); err != nil {
			return fmt.Errorf("update slip %d scope: %w", slipID, err)
		}
		if _, err := tx.conn().ExecContext(ctx, `
			DELETE FROM slip_games WHERE slip_id = ?`, slipID); err != nil {
			return fmt.Errorf("clear games for slip %d: %w", slipID, err)
		}
		for _, gameID := range dedupedGames {
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT INTO slip_games (slip_id, game_id) VALUES (?, ?)
				ON CONFLICT (slip_id, game_id) DO NOTHING`, slipID, gameID); err != nil {
				return fmt.Errorf("add game %q to slip %d: %w", gameID, slipID, err)
			}
		}

		updated, err = tx.SlipByID(ctx, slipID)
		return err
	})
	if err != nil {
		return Slip{}, fmt.Errorf("update slip %d scope: %w", slipID, err)
	}
	return updated, nil
}

// DeleteSlip hard-deletes a slip and its cascaded child rows in one
// transaction. If the slip came from a recurring schedule, it records a week
// skip so EnsureWeekSlips does not recreate it for the same week. push_log has
// no foreign key and is cleared explicitly. A missing slip wraps
// ErrSlipNotFound.
func (s *Store) DeleteSlip(ctx context.Context, slipID int64) error {
	return s.TxNamed(ctx, "delete_slip", func(tx *Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}

		if slip.ScheduleID != nil {
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT INTO group_slip_schedule_skips (schedule_id, week_id)
				VALUES (?, ?)
				ON CONFLICT (schedule_id, week_id) DO NOTHING`,
				*slip.ScheduleID, slip.WeekID,
			); err != nil {
				return fmt.Errorf("record schedule skip for slip %d: %w", slipID, err)
			}
		}

		if _, err := tx.conn().ExecContext(ctx, `DELETE FROM push_log WHERE slip_id = ?`, slipID); err != nil {
			return fmt.Errorf("delete push_log for slip %d: %w", slipID, err)
		}
		if _, err := tx.conn().ExecContext(ctx, `DELETE FROM slips WHERE id = ?`, slipID); err != nil {
			return fmt.Errorf("delete slip %d: %w", slipID, err)
		}
		return nil
	})
}

// SetSlipStatus writes a slip's status. An unknown status returns
// ErrSlipStatusInvalid, and a missing slip wraps ErrSlipNotFound.
func (s *Store) SetSlipStatus(ctx context.Context, slipID int64, status SlipStatus) error {
	if !status.Valid() {
		return fmt.Errorf("set status on slip %d: %w", slipID, ErrSlipStatusInvalid)
	}

	result, err := s.conn().ExecContext(ctx,
		"UPDATE slips SET status = ? WHERE id = ?", string(status), slipID)
	if err != nil {
		return fmt.Errorf("set status on slip %d: %w", slipID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("set status on slip %d: %w", slipID, err)
	}
	if affected == 0 {
		return fmt.Errorf("set status on slip %d: %w", slipID, ErrSlipNotFound)
	}
	return nil
}

// SetSlipGrade writes a slip's result and status together. Grading always
// recomputes both from the legs, so they belong in one write. An unknown result
// or status is refused, and a missing slip wraps ErrSlipNotFound.
func (s *Store) SetSlipGrade(
	ctx context.Context,
	slipID int64,
	result parlay.Result,
	status SlipStatus,
) error {
	if !result.IsSlipResult() {
		return fmt.Errorf("set grade on slip %d: %w", slipID, ErrSlipResultInvalid)
	}
	if !status.Valid() {
		return fmt.Errorf("set grade on slip %d: %w", slipID, ErrSlipStatusInvalid)
	}

	exec, err := s.conn().ExecContext(ctx,
		"UPDATE slips SET result = ?, status = ? WHERE id = ?", string(result), string(status), slipID)
	if err != nil {
		return fmt.Errorf("set grade on slip %d: %w", slipID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return fmt.Errorf("set grade on slip %d: %w", slipID, err)
	}
	if affected == 0 {
		return fmt.Errorf("set grade on slip %d: %w", slipID, ErrSlipNotFound)
	}
	return nil
}

// scanSlip reads the columns slipColumns selects, in order.
func scanSlip(row rowScanner) (Slip, error) {
	var (
		slip       Slip
		scheduleID sql.NullInt64
		slateScope string
		mode       string
		chanceRule string
		minPct     sql.NullInt64
		maxPct     sql.NullInt64
		status     string
		result     string
		createdAt  string
	)
	if err := row.Scan(
		&slip.ID,
		&slip.GroupID,
		&slip.WeekID,
		&scheduleID,
		&slip.Name,
		&slip.Pitch,
		&slateScope,
		&slip.LegsPerMember,
		&mode,
		&chanceRule,
		&minPct,
		&maxPct,
		&status,
		&result,
		&createdAt,
	); err != nil {
		return Slip{}, err
	}

	if scheduleID.Valid {
		slip.ScheduleID = &scheduleID.Int64
	}

	parsed, err := scanTimestamp(createdAt)
	if err != nil {
		return Slip{}, err
	}
	slip.SlateScope = SlateScope(slateScope)
	slip.Mode = SlipMode(mode)
	slip.Rules = VersusRules{
		ChanceRule: ChanceRule(chanceRule),
		MinPct:     nullableIntPtr(minPct),
		MaxPct:     nullableIntPtr(maxPct),
	}
	slip.Status = SlipStatus(status)
	slip.Result = parlay.Result(result)
	slip.CreatedAt = parsed
	return slip, nil
}

// hydrateSlipGameIDs populates GameIDs when slip has SlateScopeCustom.
func (s *Store) hydrateSlipGameIDs(ctx context.Context, slip *Slip) error {
	if slip.SlateScope != SlateScopeCustom {
		return nil
	}
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT game_id FROM slip_games WHERE slip_id = ? ORDER BY game_id`, slip.ID)
	if err != nil {
		return fmt.Errorf("load slip games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("load slip games: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("load slip games: %w", err)
	}
	slip.GameIDs = ids
	return nil
}

// hydrateSlipsGameIDs batch-populates GameIDs for any SlateScopeCustom slips.
func (s *Store) hydrateSlipsGameIDs(ctx context.Context, slips []Slip) error {
	customIDs := make([]int64, 0)
	for _, slip := range slips {
		if slip.SlateScope == SlateScopeCustom {
			customIDs = append(customIDs, slip.ID)
		}
	}
	if len(customIDs) == 0 {
		return nil
	}

	placeholders := make([]string, len(customIDs))
	args := make([]any, len(customIDs))
	for i, id := range customIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	// #nosec G202 -- placeholders contains only static "?" tokens.
	query := `SELECT slip_id, game_id FROM slip_games WHERE slip_id IN (` +
		strings.Join(placeholders, ",") + `) ORDER BY slip_id, game_id`
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("batch load slip games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	bySlip := make(map[int64][]string, len(customIDs))
	for rows.Next() {
		var (
			slipID int64
			gameID string
		)
		if err := rows.Scan(&slipID, &gameID); err != nil {
			return fmt.Errorf("batch load slip games: %w", err)
		}
		bySlip[slipID] = append(bySlip[slipID], gameID)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("batch load slip games: %w", err)
	}

	for i := range slips {
		if slips[i].SlateScope == SlateScopeCustom {
			slips[i].GameIDs = bySlip[slips[i].ID]
		}
	}
	return nil
}

// scanTimestamp reads one of the RFC 3339 UTC strings the schema stores.
func scanTimestamp(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse timestamp %q: %w", value, err)
	}
	return parsed, nil
}

// scanOptionalTimestamp reads an RFC 3339 UTC string, treating an empty value
// as the zero time (used for rows that predate a timestamp column).
func scanOptionalTimestamp(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return scanTimestamp(value)
}
