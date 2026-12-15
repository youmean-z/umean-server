-- Public book title is a snapshot, updated when the book syncs or an article is published.

ALTER TABLE published_books ADD COLUMN title TEXT NOT NULL DEFAULT '';
