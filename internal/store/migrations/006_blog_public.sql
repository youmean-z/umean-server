-- Public lists sort by updated_at. Book sidebar order is stored on the publish row.

CREATE INDEX IF NOT EXISTS idx_posts_updated_at ON posts(updated_at);

ALTER TABLE published_books ADD COLUMN article_order TEXT NOT NULL DEFAULT '[]';
