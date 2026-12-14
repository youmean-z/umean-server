-- Published articles are snapshots. Category belongs to the book.
-- posts had no writers yet; rebuild it with book_id.

DROP TABLE IF EXISTS posts;

CREATE TABLE posts (
  note_id      INTEGER PRIMARY KEY NOT NULL,
  book_id      INTEGER NOT NULL,
  title        TEXT NOT NULL,
  content      TEXT NOT NULL,
  excerpt      TEXT,
  status       TEXT NOT NULL DEFAULT 'published',
  published_at TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_posts_published_at ON posts(published_at);
CREATE INDEX IF NOT EXISTS idx_posts_book_id ON posts(book_id);

CREATE TABLE IF NOT EXISTS published_books (
  book_id     INTEGER PRIMARY KEY NOT NULL,
  category_id INTEGER NOT NULL,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_published_books_category ON published_books(category_id);

-- note_id is the published article. Sync assets.note_id stays the original owner.
CREATE TABLE IF NOT EXISTS published_assets (
  note_id     INTEGER NOT NULL,
  storage_key TEXT NOT NULL,
  mime        TEXT NOT NULL,
  size        INTEGER NOT NULL,
  sha256      TEXT NOT NULL,
  created_at  TEXT NOT NULL,
  PRIMARY KEY (note_id, storage_key)
);

CREATE INDEX IF NOT EXISTS idx_published_assets_key ON published_assets(storage_key);
