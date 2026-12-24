-- notification_prefs stores each person's alert-type choices. A row exists only
-- when the choice differs from the alert type's default, so changing a default
-- later reaches everyone who never chose.
CREATE TABLE notification_prefs (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind    TEXT NOT NULL,
  enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  PRIMARY KEY (user_id, kind)
);
