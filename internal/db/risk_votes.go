package db

import (
	"context"
	"fmt"
	"time"
)

// SlipRiskVote is one member's risk-tolerance vote on a slip.
type SlipRiskVote struct {
	SlipID    int64
	UserID    int64
	RiskMode  string
	UpdatedAt time.Time
}

// SetSlipRiskVote writes one member's risk-tolerance vote on a slip, replacing
// an earlier one. The table checks that mode is safe, balanced, or longshot.
func (s *Store) SetSlipRiskVote(ctx context.Context, slipID, userID int64, mode string) error {
	_, err := s.conn().ExecContext(ctx, `
		INSERT INTO slip_risk_votes (slip_id, user_id, risk_mode, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (slip_id, user_id) DO UPDATE SET
			risk_mode = excluded.risk_mode,
			updated_at = excluded.updated_at`,
		slipID, userID, mode, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("risk vote slip %d by user %d: %w", slipID, userID, err)
	}
	return nil
}

// ClearSlipRiskVote removes one member's risk-tolerance vote on a slip.
// Clearing a vote that is not there changes nothing.
func (s *Store) ClearSlipRiskVote(ctx context.Context, slipID, userID int64) error {
	_, err := s.conn().ExecContext(ctx,
		"DELETE FROM slip_risk_votes WHERE slip_id = ? AND user_id = ?", slipID, userID)
	if err != nil {
		return fmt.Errorf("clear risk vote on slip %d by user %d: %w", slipID, userID, err)
	}
	return nil
}

// DeleteUserRiskVotesForSlip removes one member's risk-tolerance vote on a slip.
// Removing a member calls it in the same transaction so their vote leaves with
// them and rejoining does not bring the old vote back.
func (s *Store) DeleteUserRiskVotesForSlip(ctx context.Context, slipID, userID int64) error {
	return s.ClearSlipRiskVote(ctx, slipID, userID)
}

// RiskVotesForSlip returns every risk-tolerance vote on a slip, ordered by voter.
func (s *Store) RiskVotesForSlip(ctx context.Context, slipID int64) ([]SlipRiskVote, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT slip_id, user_id, risk_mode, updated_at
		FROM slip_risk_votes
		WHERE slip_id = ?
		ORDER BY user_id`, slipID)
	if err != nil {
		return nil, fmt.Errorf("list risk votes on slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	votes := make([]SlipRiskVote, 0)
	for rows.Next() {
		var (
			vote      SlipRiskVote
			updatedAt string
		)
		if err := rows.Scan(&vote.SlipID, &vote.UserID, &vote.RiskMode, &updatedAt); err != nil {
			return nil, fmt.Errorf("list risk votes on slip %d: %w", slipID, err)
		}
		vote.UpdatedAt, err = scanTimestamp(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("list risk votes on slip %d: %w", slipID, err)
		}
		votes = append(votes, vote)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list risk votes on slip %d: %w", slipID, err)
	}
	return votes, nil
}
