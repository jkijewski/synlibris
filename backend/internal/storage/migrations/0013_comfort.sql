-- Comfort features (CAT-080, CAT-100, design 05). Locations are flat text
-- labels ("B3", "Living room, top shelf"): parent_id stays unused. A label is
-- unique regardless of case and accents. Series are the items' series_name;
-- this table only keeps what belongs to a series as a whole: how many volumes
-- it has, when the family knows it (missing volumes after the last one owned).
ALTER TABLE catalog_location ADD COLUMN name_folded TEXT;
UPDATE catalog_location SET name_folded = lower(trim(name));
CREATE UNIQUE INDEX catalog_location_name ON catalog_location(name_folded);

CREATE TABLE catalog_series (
  name_folded TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  total INTEGER CHECK (total IS NULL OR total BETWEEN 1 AND 9999),
  updated_at TEXT NOT NULL
);
CREATE INDEX catalog_item_series ON catalog_item(series_name) WHERE series_name IS NOT NULL;
