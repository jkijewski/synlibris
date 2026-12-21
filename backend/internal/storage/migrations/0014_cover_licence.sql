-- Where each cover came from and under what terms, stored with the cover
-- (LKP-150): the image address it was downloaded from,
-- when, and the licence class and note of its source at that moment, as a
-- record of what applied when the cover was taken. The Details page still
-- shows the source's current note (one table); the stored
-- one only when the source is no longer known. Covers stored before this
-- get their fetched date from the field sources; their licence columns stay
-- empty until they are fetched again.
ALTER TABLE catalog_item ADD COLUMN cover_origin_url TEXT;     -- image URL the cover was downloaded from ('' for own photos)
ALTER TABLE catalog_item ADD COLUMN cover_fetched_at TEXT;
ALTER TABLE catalog_item ADD COLUMN cover_licence_class TEXT;  -- own, private, cached, cached-no-share, open, unknown
ALTER TABLE catalog_item ADD COLUMN cover_licence_note TEXT;   -- the licence note shown on the Details page
UPDATE catalog_item SET cover_fetched_at = (SELECT fetched_at FROM catalog_field_source f WHERE f.item_id = catalog_item.id AND f.field = 'cover')
  WHERE cover_path IS NOT NULL;
ALTER TABLE wish_entry ADD COLUMN cover_origin_url TEXT;
ALTER TABLE wish_entry ADD COLUMN cover_fetched_at TEXT;
ALTER TABLE wish_entry ADD COLUMN cover_licence_class TEXT;
ALTER TABLE wish_entry ADD COLUMN cover_licence_note TEXT;
