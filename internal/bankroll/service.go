package bankroll

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// DefaultBalanceEditNote is the ledger note recorded for a direct balance set
// when the player leaves the note blank.
const DefaultBalanceEditNote = "Balance edit"

// Service loads and reconciles one user's private bankroll from SQLite.
type Service struct {
	store *db.Store
}

// New returns a Service backed by store.
func New(store *db.Store) *Service {
	return &Service{store: store}
}

// Summary is one user's loaded bankroll state at a moment in time.
type Summary struct {
	UserID     int64
	Now        time.Time
	Configured bool
	Settings   db.BankrollSettings
	Balance    Balance
	Entries    []db.BankrollEntry
	Wagers     []db.BankrollWager
	Weeks      []db.Week
}

// Summary loads the user's private settings, ledger entries, and tracked wagers
// and reconciles their balance as of now. An unconfigured user returns
// Configured=false with zero balances.
func (s *Service) Summary(ctx context.Context, userID int64, now time.Time) (Summary, error) {
	now = now.UTC()
	summary := Summary{UserID: userID, Now: now, Entries: []db.BankrollEntry{}}

	settings, found, err := s.store.BankrollSettingsForUser(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	if !found {
		return summary, nil
	}
	summary.Configured = true
	summary.Settings = settings

	entries, err := s.store.BankrollEntriesForUser(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	summary.Entries = entries

	wagers, err := s.store.UserWagersForBankroll(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	summary.Wagers = wagers

	if settings.HorizonPeriod == db.HorizonPeriodSeason || settings.LimitPeriod == db.LimitPeriodSeason {
		weeks, err := s.store.Weeks(ctx)
		if err != nil {
			return Summary{}, err
		}
		summary.Weeks = weeks
	}

	summary.Balance = ComputeBalance(wagers, entries, settings.TrackedSince)
	return summary, nil
}

// SetBalance records a single signed adjustment that moves the user's available
// balance to target, keeping the ledger auditable. A change smaller than half a
// cent records nothing.
func (s *Service) SetBalance(
	ctx context.Context,
	userID int64,
	target float64,
	note string,
	now time.Time,
) (db.BankrollEntry, bool, error) {
	if math.IsNaN(target) || math.IsInf(target, 0) {
		return db.BankrollEntry{}, false, fmt.Errorf(
			"set bankroll balance: %w: target %v",
			db.ErrBankrollEntryInvalid,
			target,
		)
	}
	summary, err := s.Summary(ctx, userID, now)
	if err != nil {
		return db.BankrollEntry{}, false, err
	}
	delta := math.Round((target-summary.Balance.Available)*100) / 100
	if math.Abs(delta) < balanceEpsilon {
		return db.BankrollEntry{}, false, nil
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = DefaultBalanceEditNote
	}
	entry, err := s.store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    userID,
		Kind:      db.BankrollEntryAdjustment,
		Amount:    delta,
		Note:      note,
		CreatedAt: now,
	})
	if err != nil {
		return db.BankrollEntry{}, false, err
	}
	return entry, true, nil
}

// Suggest returns the user's deterministic suggested stake from their saved
// sizing mode and current balance. fairProb is the analyzer hit chance when
// available; non-positive or invalid values fall back to implied probability.
func (s *Service) Suggest(summary Summary, decimalOdds, fairProb, boostPct float64) Suggestion {
	if !summary.Configured {
		return Suggestion{}
	}
	settings := summary.Settings
	if settings.SizingMode == db.SizingModeHorizon {
		start, end := WeekWindow(summary.Now)
		placed := 0
		for _, wager := range summary.Wagers {
			if !IsTracked(wager, settings.TrackedSince) {
				continue
			}
			if !wager.CreatedAt.Before(start) && wager.CreatedAt.Before(end) {
				placed++
			}
		}
		return SuggestHorizon(HorizonInput{
			Available:          summary.Balance.Available,
			Period:             settings.HorizonPeriod,
			BetsPerWeek:        settings.BetsPerWeek,
			BetsPlacedThisWeek: placed,
			Now:                summary.Now,
			Weeks:              summary.Weeks,
		})
	}
	return SuggestKelly(KellyInput{
		Available:   summary.Balance.Available,
		BaseUnitPct: settings.BaseUnitPct,
		FairProb:    fairProb,
		DecimalOdds: decimalOdds,
		BoostPct:    boostPct,
	})
}

// LimitState evaluates the user's soft limit against usage in the current
// window plus candidateOutlay, optionally excluding one slip when previewing an
// edit to that slip's wager. It never blocks a wager.
func (s *Service) LimitState(summary Summary, candidateOutlay float64, excludeSlipID int64) LimitState {
	if !summary.Configured {
		return LimitState{Status: LimitStatusOK}
	}
	settings := summary.Settings
	if !settings.LimitPeriod.Valid() || settings.LimitPeriod == db.LimitPeriodNone ||
		settings.LimitAmount == nil {
		return LimitState{
			Period: settings.LimitPeriod,
			Kind:   settings.LimitKind,
			Status: LimitStatusOK,
		}
	}
	start, end := LimitWindow(settings.LimitPeriod, summary.Now, summary.Weeks)
	usage := ComputeLimitUsage(
		summary.Wagers,
		settings.LimitKind,
		start,
		end,
		settings.TrackedSince,
		excludeSlipID,
	)
	return EvaluateLimit(settings, usage, candidateOutlay)
}
