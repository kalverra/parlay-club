package slips

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/db"
)

// Conviction tier codes stored in legs.conviction_tier.
const (
	ConvictionUnset  = ""
	ConvictionVibes  = "vibes"
	ConvictionLess   = "less"
	ConvictionSame   = "same"
	ConvictionSlight = "slight"
	ConvictionStrong = "strong"
	ConvictionCustom = "custom"
)

// Reason tag codes stored comma-separated in legs.reason_tags.
const (
	ReasonMatchup   = "matchup"
	ReasonVolume    = "volume"
	ReasonInjury    = "injury"
	ReasonWeather   = "weather"
	ReasonScript    = "script"
	ReasonLineValue = "line_value"
	ReasonVibes     = "vibes"
)

// Risk tag codes stored in legs.risk_tag.
const (
	RiskBlowout    = "blowout"
	RiskScript     = "script"
	RiskDefense    = "defense"
	RiskInjurySnap = "injury_snap"
	RiskTDVariance = "td_variance"
)

// Reasoning limits enforced by validation and the schema.
const (
	MaxReasonTags         = 3
	MaxReasoningTakeRunes = 140
)

// Reasoning validation errors a handler can map to a 422.
var (
	// ErrSlipGraded is returned when reasoning is edited on a GRADED slip.
	ErrSlipGraded = errors.New("this slip is already graded")
	// ErrLegKickoffLocked is returned once a leg's game has kicked off.
	// It aliases ErrKickoffLocked so callers can match either name.
	ErrLegKickoffLocked = ErrKickoffLocked
	// ErrConvictionInvalid is returned for a tier outside the allowlist.
	ErrConvictionInvalid = errors.New("pick a confidence from the list")
	// ErrEstimateInvalid is returned when a custom chance is missing or outside 1..99.
	ErrEstimateInvalid = errors.New("your chance must be between 1% and 99%")
	// ErrEstimateUnavailable is returned when the leg has no Vegas chance to anchor an estimate.
	ErrEstimateUnavailable = errors.New("this pick has no Vegas chance to rate against")
	// ErrReasonTagInvalid is returned for a reason tag outside the allowlist.
	ErrReasonTagInvalid = errors.New("that reason isn't valid")
	// ErrReasonTagsTooMany is returned when more than three reasons are chosen.
	ErrReasonTagsTooMany = errors.New("pick up to three reasons")
	// ErrRiskTagInvalid is returned for a risk tag outside the allowlist.
	ErrRiskTagInvalid = errors.New("that risk isn't valid")
	// ErrReasoningTakeTooLong is returned when a normalized take exceeds 140 runes.
	ErrReasoningTakeTooLong = errors.New("keep your take to 140 characters")
)

var reasonTagOrder = []string{
	ReasonMatchup,
	ReasonVolume,
	ReasonInjury,
	ReasonWeather,
	ReasonScript,
	ReasonLineValue,
}

var allReasonTagOrder = []string{
	ReasonMatchup,
	ReasonVolume,
	ReasonInjury,
	ReasonWeather,
	ReasonScript,
	ReasonLineValue,
	ReasonVibes,
}

var riskTagOrder = []string{
	RiskBlowout,
	RiskScript,
	RiskDefense,
	RiskInjurySnap,
	RiskTDVariance,
}

// ReasonTagCodes returns the canonical order of reason tag codes for pickers.
func ReasonTagCodes() []string {
	return append([]string(nil), reasonTagOrder...)
}

// RiskTagCodes returns the canonical order of risk tag codes for pickers.
func RiskTagCodes() []string {
	return append([]string(nil), riskTagOrder...)
}

// ReasoningInput is the owner-submitted reasoning for one leg. EstHitPct is
// only consulted for custom estimates; tier chips are anchored on the server's
// current Vegas chance.
type ReasoningInput struct {
	ConvictionTier string
	EstHitPct      *int
	ReasonTags     []string
	RiskTag        string
	Take           string
}

// ConvictionTierLabel returns the display label for a conviction tier code.
func ConvictionTierLabel(tier string) string {
	switch tier {
	case ConvictionVibes:
		return "Vibes"
	case ConvictionLess:
		return "Less likely"
	case ConvictionSame:
		return "Same as Vegas"
	case ConvictionSlight:
		return "Slight lean"
	case ConvictionStrong:
		return "Strong lean"
	case ConvictionCustom:
		return "Custom %"
	default:
		return ""
	}
}

// ReasonTagLabel returns the display label for a reason tag code.
func ReasonTagLabel(code string) string {
	switch code {
	case ReasonMatchup:
		return "Matchup"
	case ReasonVolume:
		return "Volume"
	case ReasonInjury:
		return "Injury"
	case ReasonWeather:
		return "Weather"
	case ReasonScript:
		return "Game script"
	case ReasonLineValue:
		return "Line feels off"
	case ReasonVibes:
		return "Vibes"
	default:
		return ""
	}
}

// RiskTagLabel returns the display label for a risk tag code.
func RiskTagLabel(code string) string {
	switch code {
	case RiskBlowout:
		return "Blowout"
	case RiskScript:
		return "Wrong script"
	case RiskDefense:
		return "Tough defense"
	case RiskInjurySnap:
		return "Snap / injury"
	case RiskTDVariance:
		return "TD luck"
	default:
		return ""
	}
}

// SetLegReasoning replaces a leg owner's conviction, estimate, tags, risk, and
// take. It accepts DRAFT, OPEN, and pre-kickoff LOCKED slips, freezes once the
// slip is GRADED or the leg's game kicks off, and never touches votes,
// placed_at, or the activity feed. Saving an estimate also stores the server's
// current Vegas chance for the leg.
func (s *Service) SetLegReasoning(
	ctx context.Context,
	actorID, legID int64,
	input ReasoningInput,
) (db.Leg, error) {
	now := s.now()
	var (
		updated db.Leg
		slipID  int64
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		existing, err := tx.LegByID(ctx, legID)
		if err != nil {
			return err
		}
		slipID = existing.SlipID
		slip, _, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if existing.UserID != actorID {
			return ErrNotOwner
		}
		if slip.Status == db.SlipGraded {
			return ErrSlipGraded
		}
		if err := checkReasoningKickoff(ctx, tx, slip, existing, now); err != nil {
			return err
		}

		reasoning, err := normalizeReasoningInput(input)
		if err != nil {
			return err
		}
		if reasoningNeedsVegas(reasoning.ConvictionTier) {
			vegas, ok, err := resolveVegasHitPct(ctx, tx, existing)
			if err != nil {
				return err
			}
			if !ok {
				return ErrEstimateUnavailable
			}
			est, err := estimateFromTier(reasoning.ConvictionTier, input.EstHitPct, vegas)
			if err != nil {
				return err
			}
			reasoning.EstHitPct = &est
			reasoning.VegasHitPct = &vegas
		}
		updated, err = tx.UpdateLegReasoning(ctx, existing.ID, reasoning)
		return err
	})
	if err != nil {
		return db.Leg{}, fmt.Errorf("set reasoning on leg %d: %w", legID, err)
	}
	s.notify(slipID)
	return updated, nil
}

// SetSlipPitch replaces a slip's optional one-line pitch. Any slip member may
// set or clear it on DRAFT, OPEN, or LOCKED slips; GRADED slips refuse edits.
func (s *Service) SetSlipPitch(ctx context.Context, actorID, slipID int64, rawPitch string) (db.Slip, error) {
	pitch := strings.Join(strings.Fields(rawPitch), " ")
	if utf8.RuneCountInString(pitch) > MaxReasoningTakeRunes {
		return db.Slip{}, ErrReasoningTakeTooLong
	}
	var updated db.Slip
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, _, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipGraded {
			return ErrSlipGraded
		}
		updated, err = tx.UpdateSlipPitch(ctx, slipID, pitch)
		return err
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("set pitch on slip %d: %w", slipID, err)
	}
	s.notify(slipID)
	return updated, nil
}

func checkReasoningKickoff(
	ctx context.Context,
	tx *db.Store,
	slip db.Slip,
	leg db.Leg,
	now time.Time,
) error {
	if err := checkKickoff(ctx, tx, slip, leg.GameID, now); err != nil {
		if errors.Is(err, ErrKickoffLocked) {
			return ErrLegKickoffLocked
		}
		return err
	}
	if leg.GameID == nil {
		return nil
	}
	// checkKickoff lets past-week slips enter history; reasoning still freezes
	// at the leg's own kickoff.
	kickoff, err := tx.GameKickoff(ctx, *leg.GameID)
	if err != nil {
		return err
	}
	if !now.Before(kickoff) {
		return ErrLegKickoffLocked
	}
	return nil
}

func normalizeReasoningInput(input ReasoningInput) (db.LegReasoning, error) {
	tier := strings.ToLower(strings.TrimSpace(input.ConvictionTier))
	if !validConvictionTier(tier) {
		return db.LegReasoning{}, ErrConvictionInvalid
	}
	tags, err := normalizeReasonTags(input.ReasonTags)
	if err != nil {
		return db.LegReasoning{}, err
	}
	risk := strings.ToLower(strings.TrimSpace(input.RiskTag))
	if risk != "" && !validRiskTag(risk) {
		return db.LegReasoning{}, ErrRiskTagInvalid
	}
	take := strings.Join(strings.Fields(input.Take), " ")
	if utf8.RuneCountInString(take) > MaxReasoningTakeRunes {
		return db.LegReasoning{}, ErrReasoningTakeTooLong
	}
	return db.LegReasoning{
		ConvictionTier: tier,
		ReasonTags:     strings.Join(tags, ","),
		RiskTag:        risk,
		Take:           take,
	}, nil
}

func normalizeReasonTags(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		for part := range strings.SplitSeq(item, ",") {
			code := strings.ToLower(strings.TrimSpace(part))
			if code == "" {
				continue
			}
			if !validReasonTag(code) {
				return nil, ErrReasonTagInvalid
			}
			seen[code] = true
		}
	}
	tags := make([]string, 0, len(seen))
	for _, code := range allReasonTagOrder {
		if seen[code] {
			tags = append(tags, code)
		}
	}
	if len(tags) > MaxReasonTags {
		return nil, ErrReasonTagsTooMany
	}
	return tags, nil
}

func validConvictionTier(tier string) bool {
	switch tier {
	case ConvictionUnset,
		ConvictionVibes,
		ConvictionLess,
		ConvictionSame,
		ConvictionSlight,
		ConvictionStrong,
		ConvictionCustom:
		return true
	default:
		return false
	}
}

func validReasonTag(code string) bool {
	return ReasonTagLabel(code) != ""
}

func validRiskTag(code string) bool {
	return RiskTagLabel(code) != ""
}

func reasoningNeedsVegas(tier string) bool {
	switch tier {
	case ConvictionLess, ConvictionSame, ConvictionSlight, ConvictionStrong, ConvictionCustom:
		return true
	default:
		return false
	}
}

func resolveVegasHitPct(ctx context.Context, tx *db.Store, leg db.Leg) (int, bool, error) {
	resolver, err := loadVersusFairProbResolver(ctx, tx, []db.Leg{leg})
	if err != nil {
		return 0, false, err
	}
	pct, ok := ResolvePickHitPct(leg, resolver)
	return pct, ok, nil
}

func estimateFromTier(tier string, custom *int, vegas int) (int, error) {
	switch tier {
	case ConvictionLess:
		return clampPct(vegas - 5), nil
	case ConvictionSame:
		return clampPct(vegas), nil
	case ConvictionSlight:
		return clampPct(vegas + 5), nil
	case ConvictionStrong:
		return clampPct(vegas + 10), nil
	case ConvictionCustom:
		if custom == nil || *custom < 1 || *custom > 99 {
			return 0, ErrEstimateInvalid
		}
		return *custom, nil
	default:
		return 0, ErrConvictionInvalid
	}
}
