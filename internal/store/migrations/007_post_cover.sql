-- First image in a published article, used as the list thumbnail.

ALTER TABLE posts ADD COLUMN cover TEXT NOT NULL DEFAULT '';
