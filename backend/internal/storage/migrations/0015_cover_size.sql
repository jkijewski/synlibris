-- The long side of each stored cover in pixels: covers
-- smaller than catalog.SmallCover are "small" and the "Fetch missing covers"
-- run tries to replace them with a bigger one. NULL = not measured yet; the
-- run measures stored files before it starts.
ALTER TABLE catalog_item ADD COLUMN cover_px INTEGER;
