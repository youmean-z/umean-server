-- Single-user schema scaffold. Business logic filled in later.

CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY NOT NULL,
  value TEXT NOT NULL
);

-- Admin password hash, session secrets extras, etc. live in meta.

CREATE TABLE IF NOT EXISTS api_keys (
  id           TEXT PRIMARY KEY NOT NULL,
  name         TEXT NOT NULL,
  key_prefix   TEXT NOT NULL,
  key_hash     TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  revoked_at   TEXT
);

CREATE TABLE IF NOT EXISTS devices (
  device_id   INTEGER PRIMARY KEY NOT NULL CHECK (device_id BETWEEN 0 AND 255),
  status      TEXT NOT NULL CHECK (status IN ('active', 'retired')),
  client_info TEXT,
  claimed_at  TEXT NOT NULL,
  retired_at  TEXT
);

CREATE TABLE IF NOT EXISTS notes (
  id          INTEGER PRIMARY KEY NOT NULL,
  kind        TEXT NOT NULL,
  parent_id   INTEGER,
  title       TEXT NOT NULL,
  content     TEXT NOT NULL,
  tags        TEXT NOT NULL DEFAULT '[]',
  cited_in    TEXT NOT NULL DEFAULT '[]',
  child_order TEXT NOT NULL DEFAULT '[]',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  version     INTEGER NOT NULL CHECK (version >= 1),
  deleted_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_notes_updated_at ON notes(updated_at);
CREATE INDEX IF NOT EXISTS idx_notes_parent_id ON notes(parent_id);
CREATE INDEX IF NOT EXISTS idx_notes_kind ON notes(kind);
CREATE INDEX IF NOT EXISTS idx_notes_deleted_at ON notes(deleted_at);

-- Append-only change log for incremental pull (cursor = seq).
-- UNIQUE(note_id, version) blocks duplicate push / retry doubles.
CREATE TABLE IF NOT EXISTS note_changes (
  seq        INTEGER PRIMARY KEY AUTOINCREMENT,
  note_id    INTEGER NOT NULL,
  version    INTEGER NOT NULL CHECK (version >= 1),
  device_id  INTEGER CHECK (device_id IS NULL OR device_id BETWEEN 0 AND 255),
  payload    TEXT NOT NULL,
  changed_at TEXT NOT NULL,
  UNIQUE (note_id, version)
);

-- note_id lookups use UNIQUE(note_id, version) leftmost prefix.
CREATE INDEX IF NOT EXISTS idx_note_changes_device_id ON note_changes(device_id);

CREATE TABLE IF NOT EXISTS assets (
  storage_key TEXT PRIMARY KEY NOT NULL,
  note_id     INTEGER NOT NULL,
  mime        TEXT NOT NULL,
  size        INTEGER NOT NULL,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  version     INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  deleted_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_assets_note_id ON assets(note_id);
CREATE INDEX IF NOT EXISTS idx_assets_deleted_at ON assets(deleted_at);

-- Append-only change log for incremental asset pull (cursor = seq).
CREATE TABLE IF NOT EXISTS asset_changes (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  storage_key  TEXT NOT NULL,
  version      INTEGER NOT NULL CHECK (version >= 1),
  payload      TEXT NOT NULL,
  changed_at   TEXT NOT NULL,
  UNIQUE (storage_key, version)
);

CREATE TABLE IF NOT EXISTS posts (
  note_id      INTEGER PRIMARY KEY NOT NULL,
  title        TEXT NOT NULL,
  content      TEXT NOT NULL,
  excerpt      TEXT,
  status       TEXT NOT NULL DEFAULT 'published',
  published_at TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_posts_published_at ON posts(published_at);
