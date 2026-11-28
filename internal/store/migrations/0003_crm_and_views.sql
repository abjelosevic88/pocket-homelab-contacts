-- Personal CRM (keep-in-touch cadences & 1-line interaction logs) and saved smart lists.
-- Strictly per person: every row belongs to one user_id.

CREATE TABLE contact_crm (
  user_id           INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  contact_id        INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
  cadence_days      INTEGER NOT NULL DEFAULT 0, -- 0 = off; e.g. 7, 14, 30, 60, 90, 180, 365
  last_contacted_at TEXT NOT NULL DEFAULT '',
  snoozed_until     TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (user_id, contact_id)
);
CREATE INDEX contact_crm_cadence ON contact_crm(user_id) WHERE cadence_days > 0;

CREATE TABLE contact_interactions (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  contact_id  INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
  kind        TEXT NOT NULL DEFAULT 'call', -- call | message | meeting | email | note
  note        TEXT NOT NULL DEFAULT '',
  happened_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX contact_interactions_lookup ON contact_interactions(user_id, contact_id, happened_at DESC);

CREATE TABLE saved_views (
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  icon       TEXT NOT NULL DEFAULT 'sliders',
  filters    TEXT NOT NULL DEFAULT '{}', -- JSON filter object
  sort_order REAL NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX saved_views_user ON saved_views(user_id, sort_order, id);
