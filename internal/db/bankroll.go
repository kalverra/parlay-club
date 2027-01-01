package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Errors a bankroll caller can act on.
var (
	// ErrBankrollEntryNotFound is returned when an entry lookup or mutation
	// matches no row owned by the given user.
	ErrBankrollEntryNotFound = errors.New("bankroll entry not found")
	// ErrBankrollEntryInvalid is returned when an entry kind or amount is not valid.
	ErrBankrollEntryInvalid = errors.New("invalid bankroll entry")
	// ErrBankrollEntryNoteTooLong is returned when a note exceeds MaxBankrollNoteRunes.
	ErrBankrollEntryNoteTooLong = errors.New("bankroll note is too long")
	// ErrBankrollSettingsInvalid is returned when a settings value is out of range.
	ErrBankrollSettingsInvalid = errors.New("invalid bankroll settings")
)

// SizingMode picks how suggested stakes are scaled.
type SizingMode string

// The stake-sizing modes a bankroll can use.
const (
	SizingModeKelly   SizingMode = "kelly"
	SizingModeHorizon SizingMode = "horizon"
)

// Valid reports whether the mode is SizingModeKelly or SizingModeHorizon.
func (m SizingMode) Valid() bool {
	return m == SizingModeKelly || m == SizingModeHorizon
}

// HorizonPeriod is the window horizon pacing spreads the bankroll across.
type HorizonPeriod string

// The horizon pacing periods.
const (
	HorizonPeriodWeek   HorizonPeriod = "week"
	HorizonPeriodMonth  HorizonPeriod = "month"
	HorizonPeriodSeason HorizonPeriod = "season"
)

// Valid reports whether the period is a known horizon period.
func (p HorizonPeriod) Valid() bool {
	return p == HorizonPeriodWeek || p == HorizonPeriodMonth || p == HorizonPeriodSeason
}

// LimitPeriod is the window a soft spend or loss limit covers.
type LimitPeriod string

// The soft-limit periods.
const (
	LimitPeriodNone   LimitPeriod = "none"
	LimitPeriodWeek   LimitPeriod = "week"
	LimitPeriodMonth  LimitPeriod = "month"
	LimitPeriodSeason LimitPeriod = "season"
)

// Valid reports whether the period is a known limit period.
func (p LimitPeriod) Valid() bool {
	return p == LimitPeriodNone || p == LimitPeriodWeek || p == LimitPeriodMonth || p == LimitPeriodSeason
}

// LimitKind selects whether a soft limit tracks money spent or money lost.
type LimitKind string

// The soft-limit kinds.
const (
	LimitKindSpend LimitKind = "spend"
	LimitKindLoss  LimitKind = "loss"
)

// Valid reports whether the kind is LimitKindSpend or LimitKindLoss.
func (k LimitKind) Valid() bool {
	return k == LimitKindSpend || k == LimitKindLoss
}

// BankrollEntryKind is the type of one manual bankroll ledger row.
type BankrollEntryKind string

// The manual bankroll entry kinds.
const (
	BankrollEntryDeposit    BankrollEntryKind = "deposit"
	BankrollEntryWithdrawal BankrollEntryKind = "withdrawal"
	BankrollEntryAdjustment BankrollEntryKind = "adjustment"
)

// Valid reports whether the kind is deposit, withdrawal, or adjustment.
func (k BankrollEntryKind) Valid() bool {
	return k == BankrollEntryDeposit || k == BankrollEntryWithdrawal || k == BankrollEntryAdjustment
}

// Bankroll defaults and bounds.
const (
	DefaultSizingMode    = SizingModeKelly
	DefaultBaseUnitPct   = 5.0
	DefaultHorizonPeriod = HorizonPeriodWeek
	DefaultBetsPerWeek   = 2
	DefaultLimitPeriod   = LimitPeriodNone
	DefaultLimitKind     = LimitKindSpend
	MaxBankrollNoteRunes = 120
)

// BankrollSettings is one user's private bankroll configuration.
type BankrollSettings struct {
	UserID        int64
	SizingMode    SizingMode
	BaseUnitPct   float64
	HorizonPeriod HorizonPeriod
	BetsPerWeek   int
	LimitPeriod   LimitPeriod
	LimitKind     LimitKind
	LimitAmount   *float64
	TrackedSince  time.Time
	UpdatedAt     time.Time
}

// BankrollEntry is one manual deposit, withdrawal, or balance adjustment.
type BankrollEntry struct {
	ID        int64
	UserID    int64
	Kind      BankrollEntryKind
	Amount    float64
	Note      string
	CreatedAt time.Time
}

// BankrollWager is one user's wager across any group, with the slip state
// needed to reconcile it into the bankroll. OwnLegs holds the user's own legs
// on Versus slips and stays nil for Co-Op slips.
type BankrollWager struct {
	Wager
	Mode    SlipMode
	Status  SlipStatus
	Result  parlay.Result
	Season  int
	OwnLegs []Leg
}

const bankrollSettingsColumns = `
	user_id, sizing_mode, base_unit_pct, horizon_period, bets_per_week,
	limit_period, limit_kind, limit_amount, tracked_since, updated_at`

const bankrollEntryColumns = `
	id, user_id, kind, amount, note, created_at`

// BankrollSettingsForUser returns the user's bankroll settings and whether a
// row exists. A user with no row is unconfigured.
func (s *Store) BankrollSettingsForUser(ctx context.Context, userID int64) (BankrollSettings, bool, error) {
	row := s.readConn().QueryRowContext(ctx, `
		SELECT `+bankrollSettingsColumns+`
		FROM bankroll_settings
		WHERE user_id = ?`, userID)
	settings, err := scanBankrollSettings(row)
	if errors.Is(err, sql.ErrNoRows) {
		return BankrollSettings{}, false, nil
	}
	if err != nil {
		return BankrollSettings{}, false, fmt.Errorf("get bankroll settings for user %d: %w", userID, err)
	}
	return settings, true, nil
}

// UpsertBankrollSettings saves the user's configuration. A first save creates
// the row with TrackedSince set to settings.TrackedSince when provided, or now
// otherwise. Later saves preserve the original TrackedSince.
func (s *Store) UpsertBankrollSettings(ctx context.Context, settings BankrollSettings) (BankrollSettings, error) {
	normalized, err := normalizeBankrollSettings(settings)
	if err != nil {
		return BankrollSettings{}, fmt.Errorf("save bankroll settings for user %d: %w", settings.UserID, err)
	}
	now := settings.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC().Truncate(time.Second)
	trackedSince := normalized.TrackedSince
	if trackedSince.IsZero() {
		trackedSince = now
	}
	trackedSince = trackedSince.UTC().Truncate(time.Second)

	_, err = s.conn().ExecContext(ctx, `
		INSERT INTO bankroll_settings (
			user_id, sizing_mode, base_unit_pct, horizon_period, bets_per_week,
			limit_period, limit_kind, limit_amount, tracked_since, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET
			sizing_mode = excluded.sizing_mode,
			base_unit_pct = excluded.base_unit_pct,
			horizon_period = excluded.horizon_period,
			bets_per_week = excluded.bets_per_week,
			limit_period = excluded.limit_period,
			limit_kind = excluded.limit_kind,
			limit_amount = excluded.limit_amount,
			updated_at = excluded.updated_at`,
		normalized.UserID,
		string(normalized.SizingMode),
		normalized.BaseUnitPct,
		string(normalized.HorizonPeriod),
		normalized.BetsPerWeek,
		string(normalized.LimitPeriod),
		string(normalized.LimitKind),
		nullableFloat(normalized.LimitAmount),
		formatTimestamp(trackedSince),
		formatTimestamp(now),
	)
	if err != nil {
		return BankrollSettings{}, fmt.Errorf("save bankroll settings for user %d: %w", normalized.UserID, err)
	}
	stored, _, err := s.BankrollSettingsForUser(ctx, normalized.UserID)
	if err != nil {
		return BankrollSettings{}, err
	}
	return stored, nil
}

// BankrollEntriesForUser returns the user's manual ledger entries newest first.
func (s *Store) BankrollEntriesForUser(ctx context.Context, userID int64) ([]BankrollEntry, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT `+bankrollEntryColumns+`
		FROM bankroll_entries
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list bankroll entries for user %d: %w", userID, err)
	}
	defer func() { _ = rows.Close() }()

	entries := make([]BankrollEntry, 0)
	for rows.Next() {
		entry, err := scanBankrollEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("list bankroll entries for user %d: %w", userID, err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list bankroll entries for user %d: %w", userID, err)
	}
	return entries, nil
}

// BankrollEntryByID returns one entry owned by userID. A missing or foreign row
// wraps ErrBankrollEntryNotFound.
func (s *Store) BankrollEntryByID(ctx context.Context, userID, entryID int64) (BankrollEntry, error) {
	row := s.readConn().QueryRowContext(ctx, `
		SELECT `+bankrollEntryColumns+`
		FROM bankroll_entries
		WHERE id = ? AND user_id = ?`, entryID, userID)
	entry, err := scanBankrollEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return BankrollEntry{}, fmt.Errorf("bankroll entry %d: %w", entryID, ErrBankrollEntryNotFound)
	}
	if err != nil {
		return BankrollEntry{}, fmt.Errorf("get bankroll entry %d: %w", entryID, err)
	}
	return entry, nil
}

// CreateBankrollEntry adds one manual ledger entry. On the user's first entry
// it also creates bankroll_settings with TrackedSince at that entry's time, so
// only wagers logged from then on reconcile into the balance.
func (s *Store) CreateBankrollEntry(ctx context.Context, entry BankrollEntry) (BankrollEntry, error) {
	normalized, err := normalizeBankrollEntry(entry)
	if err != nil {
		return BankrollEntry{}, fmt.Errorf("create bankroll entry for user %d: %w", entry.UserID, err)
	}
	createdAt := normalized.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	createdAt = createdAt.UTC().Truncate(time.Second)
	stamp := formatTimestamp(createdAt)

	err = s.TxNamed(ctx, "create_bankroll_entry", func(tx *Store) error {
		if _, err := tx.conn().ExecContext(ctx, `
			INSERT INTO bankroll_settings (user_id, tracked_since, updated_at)
			VALUES (?, ?, ?)
			ON CONFLICT (user_id) DO NOTHING`,
			normalized.UserID, stamp, stamp); err != nil {
			return fmt.Errorf("ensure bankroll settings for user %d: %w", normalized.UserID, err)
		}
		result, err := tx.conn().ExecContext(ctx, `
			INSERT INTO bankroll_entries (user_id, kind, amount, note, created_at)
			VALUES (?, ?, ?, ?, ?)`,
			normalized.UserID, string(normalized.Kind), normalized.Amount, normalized.Note, stamp)
		if err != nil {
			return fmt.Errorf("insert bankroll entry for user %d: %w", normalized.UserID, err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert bankroll entry for user %d: %w", normalized.UserID, err)
		}
		normalized.ID = id
		normalized.CreatedAt = createdAt
		return nil
	})
	if err != nil {
		return BankrollEntry{}, err
	}
	return normalized, nil
}

// UpdateBankrollEntry edits the kind, amount, and note of an entry owned by
// entry.UserID. The creation time stays fixed. A foreign or missing row wraps
// ErrBankrollEntryNotFound.
func (s *Store) UpdateBankrollEntry(ctx context.Context, entry BankrollEntry) (BankrollEntry, error) {
	normalized, err := normalizeBankrollEntry(entry)
	if err != nil {
		return BankrollEntry{}, fmt.Errorf("update bankroll entry %d: %w", entry.ID, err)
	}
	if normalized.ID <= 0 {
		return BankrollEntry{}, fmt.Errorf("update bankroll entry: %w", ErrBankrollEntryNotFound)
	}
	exec, err := s.conn().ExecContext(ctx, `
		UPDATE bankroll_entries
		SET kind = ?, amount = ?, note = ?
		WHERE id = ? AND user_id = ?`,
		string(normalized.Kind), normalized.Amount, normalized.Note, normalized.ID, normalized.UserID)
	if err != nil {
		return BankrollEntry{}, fmt.Errorf("update bankroll entry %d: %w", normalized.ID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return BankrollEntry{}, fmt.Errorf("update bankroll entry %d: %w", normalized.ID, err)
	}
	if affected == 0 {
		return BankrollEntry{}, fmt.Errorf("update bankroll entry %d: %w", normalized.ID, ErrBankrollEntryNotFound)
	}
	return s.BankrollEntryByID(ctx, normalized.UserID, normalized.ID)
}

// DeleteBankrollEntry removes an entry owned by userID. A foreign or missing
// row wraps ErrBankrollEntryNotFound.
func (s *Store) DeleteBankrollEntry(ctx context.Context, userID, entryID int64) error {
	exec, err := s.conn().ExecContext(ctx,
		"DELETE FROM bankroll_entries WHERE id = ? AND user_id = ?", entryID, userID)
	if err != nil {
		return fmt.Errorf("delete bankroll entry %d: %w", entryID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete bankroll entry %d: %w", entryID, err)
	}
	if affected == 0 {
		return fmt.Errorf("delete bankroll entry %d: %w", entryID, ErrBankrollEntryNotFound)
	}
	return nil
}

// UserWagersForBankroll returns every non-draft wager userID logged across all
// groups, with slip mode, status, result, season, and the user's own legs on
// Versus slips. Rows are ordered by slip ID.
func (s *Store) UserWagersForBankroll(ctx context.Context, userID int64) ([]BankrollWager, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT `+prefixColumns(wagerColumns, "w")+`,
			s.mode, s.status, s.result, wk.season
		FROM wagers w
		JOIN slips s ON s.id = w.slip_id
		JOIN weeks wk ON wk.id = s.week_id
		WHERE w.user_id = ? AND s.status != ?
		ORDER BY w.slip_id, w.user_id`, userID, string(SlipDraft))
	if err != nil {
		return nil, fmt.Errorf("list bankroll wagers for user %d: %w", userID, err)
	}
	defer func() { _ = rows.Close() }()

	wagers := make([]BankrollWager, 0)
	for rows.Next() {
		wager, err := scanBankrollWager(rows)
		if err != nil {
			return nil, fmt.Errorf("list bankroll wagers for user %d: %w", userID, err)
		}
		wagers = append(wagers, wager)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list bankroll wagers for user %d: %w", userID, err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list bankroll wagers for user %d: %w", userID, err)
	}

	versusIDs := make([]int64, 0)
	for _, wager := range wagers {
		if wager.Mode.IsVersus() {
			versusIDs = append(versusIDs, wager.SlipID)
		}
	}
	if len(versusIDs) == 0 {
		return wagers, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(versusIDs)), ",")
	args := make([]any, 0, len(versusIDs)+2)
	args = append(args, userID, string(SlipModeVersus))
	for _, id := range versusIDs {
		args = append(args, id)
	}
	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	legQuery := `
		SELECT ` + prefixedLegColumns("l") + `
		FROM legs l
		JOIN slips s ON s.id = l.slip_id
		WHERE l.user_id = ? AND s.mode = ? AND l.slip_id IN (` + placeholders + `)
		ORDER BY l.slip_id, l.id`
	legRows, err := s.readConn().QueryContext(ctx, legQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("list versus legs for bankroll user %d: %w", userID, err)
	}
	defer func() { _ = legRows.Close() }()

	ownLegs := make(map[int64][]Leg, len(versusIDs))
	for legRows.Next() {
		leg, err := scanLeg(legRows)
		if err != nil {
			return nil, fmt.Errorf("list versus legs for bankroll user %d: %w", userID, err)
		}
		ownLegs[leg.SlipID] = append(ownLegs[leg.SlipID], leg)
	}
	if err := legRows.Err(); err != nil {
		return nil, fmt.Errorf("list versus legs for bankroll user %d: %w", userID, err)
	}

	for i := range wagers {
		if wagers[i].Mode.IsVersus() {
			wagers[i].OwnLegs = ownLegs[wagers[i].SlipID]
		}
	}
	return wagers, nil
}

func normalizeBankrollSettings(settings BankrollSettings) (BankrollSettings, error) {
	if settings.SizingMode == "" {
		settings.SizingMode = DefaultSizingMode
	}
	if !settings.SizingMode.Valid() {
		return BankrollSettings{}, fmt.Errorf("%w: sizing mode %q", ErrBankrollSettingsInvalid, settings.SizingMode)
	}
	if settings.BaseUnitPct == 0 {
		settings.BaseUnitPct = DefaultBaseUnitPct
	}
	if math.IsNaN(settings.BaseUnitPct) || math.IsInf(settings.BaseUnitPct, 0) ||
		settings.BaseUnitPct < 1 || settings.BaseUnitPct > 25 {
		return BankrollSettings{}, fmt.Errorf("%w: base unit pct %v", ErrBankrollSettingsInvalid, settings.BaseUnitPct)
	}
	if settings.HorizonPeriod == "" {
		settings.HorizonPeriod = DefaultHorizonPeriod
	}
	if !settings.HorizonPeriod.Valid() {
		return BankrollSettings{}, fmt.Errorf(
			"%w: horizon period %q",
			ErrBankrollSettingsInvalid,
			settings.HorizonPeriod,
		)
	}
	if settings.BetsPerWeek == 0 {
		settings.BetsPerWeek = DefaultBetsPerWeek
	}
	if settings.BetsPerWeek < 1 || settings.BetsPerWeek > 20 {
		return BankrollSettings{}, fmt.Errorf("%w: bets per week %d", ErrBankrollSettingsInvalid, settings.BetsPerWeek)
	}
	if settings.LimitPeriod == "" {
		settings.LimitPeriod = DefaultLimitPeriod
	}
	if !settings.LimitPeriod.Valid() {
		return BankrollSettings{}, fmt.Errorf("%w: limit period %q", ErrBankrollSettingsInvalid, settings.LimitPeriod)
	}
	if settings.LimitKind == "" {
		settings.LimitKind = DefaultLimitKind
	}
	if !settings.LimitKind.Valid() {
		return BankrollSettings{}, fmt.Errorf("%w: limit kind %q", ErrBankrollSettingsInvalid, settings.LimitKind)
	}
	if settings.LimitPeriod == LimitPeriodNone {
		settings.LimitAmount = nil
	} else if settings.LimitAmount == nil || math.IsNaN(*settings.LimitAmount) ||
		math.IsInf(*settings.LimitAmount, 0) || *settings.LimitAmount <= 0 {
		return BankrollSettings{}, fmt.Errorf("%w: limit amount %v", ErrBankrollSettingsInvalid, settings.LimitAmount)
	}
	return settings, nil
}

func normalizeBankrollEntry(entry BankrollEntry) (BankrollEntry, error) {
	if !entry.Kind.Valid() {
		return BankrollEntry{}, fmt.Errorf("%w: kind %q", ErrBankrollEntryInvalid, entry.Kind)
	}
	if math.IsNaN(entry.Amount) || math.IsInf(entry.Amount, 0) {
		return BankrollEntry{}, fmt.Errorf("%w: amount %v", ErrBankrollEntryInvalid, entry.Amount)
	}
	switch entry.Kind {
	case BankrollEntryDeposit:
		if entry.Amount <= 0 {
			return BankrollEntry{}, fmt.Errorf("%w: deposit must be positive", ErrBankrollEntryInvalid)
		}
	case BankrollEntryWithdrawal:
		if entry.Amount >= 0 {
			return BankrollEntry{}, fmt.Errorf("%w: withdrawal must be negative", ErrBankrollEntryInvalid)
		}
	case BankrollEntryAdjustment:
		if entry.Amount == 0 {
			return BankrollEntry{}, fmt.Errorf("%w: adjustment must be non-zero", ErrBankrollEntryInvalid)
		}
	}
	entry.Note = strings.TrimSpace(entry.Note)
	if utf8.RuneCountInString(entry.Note) > MaxBankrollNoteRunes {
		return BankrollEntry{}, fmt.Errorf("%w: max %d characters", ErrBankrollEntryNoteTooLong, MaxBankrollNoteRunes)
	}
	return entry, nil
}

func scanBankrollSettings(row rowScanner) (BankrollSettings, error) {
	var (
		settings  BankrollSettings
		sizing    string
		horizon   string
		limitKind string
		limitPer  string
		limitAmt  sql.NullFloat64
		tracked   string
		updatedAt string
	)
	if err := row.Scan(
		&settings.UserID,
		&sizing,
		&settings.BaseUnitPct,
		&horizon,
		&settings.BetsPerWeek,
		&limitPer,
		&limitKind,
		&limitAmt,
		&tracked,
		&updatedAt,
	); err != nil {
		return BankrollSettings{}, err
	}
	var err error
	if settings.TrackedSince, err = scanTimestamp(tracked); err != nil {
		return BankrollSettings{}, err
	}
	if settings.UpdatedAt, err = scanTimestamp(updatedAt); err != nil {
		return BankrollSettings{}, err
	}
	settings.SizingMode = SizingMode(sizing)
	settings.HorizonPeriod = HorizonPeriod(horizon)
	settings.LimitPeriod = LimitPeriod(limitPer)
	settings.LimitKind = LimitKind(limitKind)
	settings.LimitAmount = nullableFloatPtr(limitAmt)
	return settings, nil
}

func scanBankrollEntry(row rowScanner) (BankrollEntry, error) {
	var (
		entry     BankrollEntry
		kind      string
		createdAt string
	)
	if err := row.Scan(
		&entry.ID,
		&entry.UserID,
		&kind,
		&entry.Amount,
		&entry.Note,
		&createdAt,
	); err != nil {
		return BankrollEntry{}, err
	}
	parsed, err := scanTimestamp(createdAt)
	if err != nil {
		return BankrollEntry{}, err
	}
	entry.Kind = BankrollEntryKind(kind)
	entry.CreatedAt = parsed
	return entry, nil
}

func scanBankrollWager(row rowScanner) (BankrollWager, error) {
	var (
		wager       BankrollWager
		book        sql.NullString
		priceSource string
		straightDec sql.NullFloat64
		createdAt   string
		updatedAt   string
		mode        string
		status      string
		result      string
	)
	if err := row.Scan(
		&wager.SlipID,
		&wager.UserID,
		&book,
		&wager.Stake,
		&wager.Odds,
		&wager.BoostPct,
		&wager.ProtectionFeePct,
		&priceSource,
		&straightDec,
		&wager.StraightKey,
		&createdAt,
		&updatedAt,
		&mode,
		&status,
		&result,
		&wager.Season,
	); err != nil {
		return BankrollWager{}, err
	}
	var err error
	if wager.CreatedAt, err = scanOptionalTimestamp(createdAt); err != nil {
		return BankrollWager{}, err
	}
	if wager.UpdatedAt, err = scanOptionalTimestamp(updatedAt); err != nil {
		return BankrollWager{}, err
	}
	wager.Book = nullableStringPtr(book)
	wager.PriceSource = WagerPriceSource(priceSource)
	if straightDec.Valid {
		v := straightDec.Float64
		wager.StraightDecimal = &v
	}
	wager.Mode = SlipMode(mode)
	wager.Status = SlipStatus(status)
	wager.Result = parlay.Result(result)
	return wager, nil
}
