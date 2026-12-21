SynLibris export
================

Exported at: %s
SynLibris version: %s
Format version (schema_version): %d

This zip holds your whole library in open, documented formats. The data
belongs to you: read it with any tool (jq, Python, a spreadsheet, a database)
without SynLibris running.

  library.json    Everything in the library: family accounts (names only, no
                  passwords or phones), people, locations, items with their
                  codes, contributors, copies, field sources and everyone's
                  reading marks, friends with their contact details, loans,
                  and everyone's wishlist. API keys only if you ticked them.
  history.ndjson  The change history, one change per line, oldest first. The
                  first line is a header like the top of library.json.
  schema.json     The JSON Schema of both files.

Conventions
-----------
- UTF-8, JSON pretty-printed. Field names are the names SynLibris stores.
- Ids are UUIDs and stay the same in every export, so exports from
  different dates can be compared or merged.
- Timestamps are ISO 8601 in UTC (2026-12-15T19:24:43.123Z); dates are
  YYYY-MM-DD. Languages are ISO 639 codes. ISBNs have no hyphens.
- A field without a value is left out rather than written as null.
- Covers are not in the zip: items name their file (cover_path, relative
  to the synlibris shared folder on the NAS).
- Within one schema_version fields are only added. A change that removes or
  renames a field raises the version; SynLibris reads every older version.

Importing it back
-----------------
In the SynLibris web UI, Settings > Export and data > Import a SynLibris
export. The library must be empty (Clear all data first). Ids, dates and
the history are kept; covers come back when their files are still in the
shared folder, otherwise "Fetch missing covers" finds them again.

If this export holds API keys, they are in plain text in library.json:
keep the file somewhere safe and delete it when you no longer need it.
