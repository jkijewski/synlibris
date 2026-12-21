-- Covers kept only as a cache (Google Books, Discogs: LKP-130) and the
-- bad-ISBN repair of imports (IMP-080)
ALTER TABLE catalog_item ADD COLUMN cover_image_url TEXT;   -- cached cover: the image to refresh it from
ALTER TABLE catalog_item ADD COLUMN cover_expires_at TEXT;  -- cached cover: refresh or delete after this
CREATE INDEX catalog_item_cover_expires ON catalog_item(cover_expires_at) WHERE cover_expires_at IS NOT NULL;
ALTER TABLE import_item ADD COLUMN repair TEXT;             -- JSON: bad-ISBN repair outcome for the report
-- Google Books / Discogs covers stored before 0.1.0-19 were kept for good:
-- mark them due now with no image link, so the first refresh deletes them
-- and "Fetch missing covers" can get them again as a cache.
UPDATE catalog_item SET cover_image_url='', cover_expires_at='2000-01-01T00:00:00Z'
  WHERE cover_source IN ('googlebooks','discogs') AND cover_path IS NOT NULL AND cover_image_url IS NULL;
