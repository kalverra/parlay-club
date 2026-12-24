package db

import (
	"context"
	"fmt"
	"strings"
)

// NotificationPrefs returns userID's stored alert-type overrides keyed by kind.
// Only choices that differ from the defaults are stored, so a missing kind uses
// its alert type's default.
func (s *Store) NotificationPrefs(ctx context.Context, userID int64) (map[string]bool, error) {
	prefs, err := s.NotificationPrefsForUsers(ctx, []int64{userID})
	if err != nil {
		return nil, err
	}
	if userPrefs := prefs[userID]; userPrefs != nil {
		return userPrefs, nil
	}
	return map[string]bool{}, nil
}

// NotificationPrefsForUsers returns the stored alert-type overrides for each
// user, keyed by user ID then kind. Users with no stored rows are absent.
func (s *Store) NotificationPrefsForUsers(
	ctx context.Context,
	userIDs []int64,
) (map[int64]map[string]bool, error) {
	prefs := make(map[int64]map[string]bool)
	if len(userIDs) == 0 {
		return prefs, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(userIDs)), ",")
	args := make([]any, 0, len(userIDs))
	for _, id := range userIDs {
		args = append(args, id)
	}
	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	query := `SELECT user_id, kind, enabled
		FROM notification_prefs
		WHERE user_id IN (` + placeholders + `)`
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list notification prefs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			userID  int64
			kind    string
			enabled bool
		)
		if err := rows.Scan(&userID, &kind, &enabled); err != nil {
			return nil, fmt.Errorf("scan notification pref: %w", err)
		}
		if prefs[userID] == nil {
			prefs[userID] = make(map[string]bool)
		}
		prefs[userID][kind] = enabled
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notification prefs: %w", err)
	}
	return prefs, nil
}

// SetNotificationPref saves one alert-type choice for a user. A choice that
// matches defaultOn is deleted instead of stored, so a later default change
// reaches everyone who never chose.
func (s *Store) SetNotificationPref(
	ctx context.Context,
	userID int64,
	kind string,
	enabled, defaultOn bool,
) error {
	if enabled == defaultOn {
		if _, err := s.conn().ExecContext(ctx, `
			DELETE FROM notification_prefs WHERE user_id = ? AND kind = ?`, userID, kind); err != nil {
			return fmt.Errorf("clear notification pref %s for user %d: %w", kind, userID, err)
		}
		return nil
	}
	if _, err := s.conn().ExecContext(ctx, `
		INSERT INTO notification_prefs (user_id, kind, enabled)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id, kind) DO UPDATE SET enabled = excluded.enabled`,
		userID, kind, enabled); err != nil {
		return fmt.Errorf("save notification pref %s for user %d: %w", kind, userID, err)
	}
	return nil
}
