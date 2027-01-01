package slips

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/db"
)

// Errors returned when a wager fails validation.
var (
	// ErrWagerStakeInvalid is returned when a wager's stake is not positive or finite.
	ErrWagerStakeInvalid = errors.New("stake must be greater than $0")
	// ErrWagerPriceMissing is returned when a wager omits odds without marking price unknown.
	ErrWagerPriceMissing = errors.New("type the price your book showed, or tick I don't know the price")
	// ErrWagerOddsInvalid is returned when American odds are between -99 and 99 (non-zero).
	ErrWagerOddsInvalid = errors.New("odds must be -100 or lower, or +100 or higher")
	// ErrWagerBoostInvalid is returned when a boost percentage is negative or non-finite.
	ErrWagerBoostInvalid = errors.New("boost can't be negative")
	// ErrWagerProtectionFeeInvalid is returned when a protection fee percentage is outside [0, 100] or non-finite.
	ErrWagerProtectionFeeInvalid = errors.New("protection fee must be between 0% and 100%")
	// ErrWagerBookTooLong is returned when the sportsbook name exceeds 40 characters.
	ErrWagerBookTooLong = errors.New("book name must be 40 characters or fewer")
)

const maxWagerBookRunes = 40

// WagerInput is one member's submitted wager on a slip.
type WagerInput struct {
	Book             string
	Stake            float64
	Odds             int
	PriceUnknown     bool
	BoostPct         float64
	ProtectionFeePct float64
	StraightDecimal  float64
	StraightKey      string
}

// SetWager validates and saves actorID's personal wager on slipID. Any member
// of the slip's group can log their bet on the slip.
func (s *Service) SetWager(ctx context.Context, actorID, slipID int64, input WagerInput) (db.Wager, error) {
	wager, err := validateWager(slipID, actorID, input)
	if err != nil {
		return db.Wager{}, fmt.Errorf("set wager for user %d on slip %d: %w", actorID, slipID, err)
	}

	now := s.now()
	wager.CreatedAt = now
	wager.UpdatedAt = now
	var saved db.Wager
	err = s.store.Tx(ctx, func(tx *db.Store) error {
		slip, err := requireSlipGroupMember(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		existing, found, err := tx.WagerForUser(ctx, slipID, actorID)
		if err != nil {
			return err
		}
		switch {
		case input.PriceUnknown:
			wager.Odds = 0
			wager.PriceSource = db.WagerPriceUnknown
		case found && existing.PriceSource == db.WagerPriceLegacy && existing.Odds == input.Odds:
			wager.PriceSource = db.WagerPriceLegacy
		default:
			wager.PriceSource = db.WagerPriceBook
		}
		switch {
		case found && existing.StraightDecimal != nil &&
			existing.StraightKey != "" && existing.StraightKey == input.StraightKey:
			wager.StraightDecimal = existing.StraightDecimal
			wager.StraightKey = existing.StraightKey
		case input.StraightDecimal > 1 && !math.IsInf(input.StraightDecimal, 0) && input.StraightKey != "":
			dec := input.StraightDecimal
			wager.StraightDecimal = &dec
			wager.StraightKey = input.StraightKey
		default:
			wager.StraightDecimal = nil
			wager.StraightKey = ""
		}
		saved, err = tx.UpsertWager(ctx, wager)
		if err != nil {
			return err
		}
		if slip.Status != db.SlipOpen {
			members, err := tx.SlipMembers(ctx, slipID)
			if err != nil {
				return err
			}
			var placedAt *time.Time
			for _, member := range members {
				if member.User.ID == actorID {
					placedAt = member.PlacedAt
					break
				}
			}
			if placedAt == nil {
				if err := tx.SetSlipMemberPlaced(ctx, slipID, actorID, &now); err != nil {
					return err
				}
				if err := capturePlacementSnapshots(ctx, tx, slip, actorID, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return db.Wager{}, fmt.Errorf("set wager for user %d on slip %d: %w", actorID, slipID, err)
	}
	s.notify(slipID)
	return saved, nil
}

// DeleteWager removes actorID's personal wager on slipID.
func (s *Service) DeleteWager(ctx context.Context, actorID, slipID int64) error {
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		if _, err := requireSlipGroupMember(ctx, tx, slipID, actorID); err != nil {
			return err
		}
		return tx.DeleteWager(ctx, slipID, actorID)
	})
	if err != nil {
		return fmt.Errorf("delete wager for user %d on slip %d: %w", actorID, slipID, err)
	}
	s.notify(slipID)
	return nil
}

func validateWager(slipID, userID int64, input WagerInput) (db.Wager, error) {
	if math.IsNaN(input.Stake) || math.IsInf(input.Stake, 0) || input.Stake <= 0 {
		return db.Wager{}, ErrWagerStakeInvalid
	}
	if !input.PriceUnknown {
		if input.Odds == 0 {
			return db.Wager{}, ErrWagerPriceMissing
		}
		if input.Odds > -100 && input.Odds < 100 {
			return db.Wager{}, ErrWagerOddsInvalid
		}
	}
	if math.IsNaN(input.BoostPct) || math.IsInf(input.BoostPct, 0) || input.BoostPct < 0 {
		return db.Wager{}, ErrWagerBoostInvalid
	}
	if math.IsNaN(input.ProtectionFeePct) || math.IsInf(input.ProtectionFeePct, 0) ||
		input.ProtectionFeePct < 0 || input.ProtectionFeePct > 100 {
		return db.Wager{}, ErrWagerProtectionFeeInvalid
	}
	book := strings.TrimSpace(input.Book)
	if utf8.RuneCountInString(book) > maxWagerBookRunes {
		return db.Wager{}, ErrWagerBookTooLong
	}
	var bookPtr *string
	if book != "" {
		bookPtr = &book
	}
	odds := input.Odds
	if input.PriceUnknown {
		odds = 0
	}
	return db.Wager{
		SlipID:           slipID,
		UserID:           userID,
		Book:             bookPtr,
		Stake:            input.Stake,
		Odds:             odds,
		BoostPct:         input.BoostPct,
		ProtectionFeePct: input.ProtectionFeePct,
	}, nil
}

func requireSlipGroupMember(ctx context.Context, tx *db.Store, slipID, actorID int64) (db.Slip, error) {
	slip, err := tx.SlipByID(ctx, slipID)
	if err != nil {
		return db.Slip{}, err
	}
	member, err := tx.IsMember(ctx, slip.GroupID, actorID)
	if err != nil {
		return db.Slip{}, err
	}
	if !member {
		return db.Slip{}, ErrNotMember
	}
	return slip, nil
}
