-- Per-slip group risk-tolerance votes. Clearing a vote deletes the row;
-- deleting a slip cascades.
CREATE TABLE slip_risk_votes (
    slip_id    INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    risk_mode  TEXT NOT NULL CHECK (risk_mode IN ('safe', 'balanced', 'longshot')),
    updated_at TEXT NOT NULL,
    PRIMARY KEY (slip_id, user_id)
);
