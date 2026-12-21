# ADR 0005: Each module owns its tables, checked by a test

- **Date**: 2026-12-15
- **Status**: Accepted (decided 2026-12-15: "All four steps" of the code review clean-up)
- **Decided by**: the maintainer (proposed by Claude in the code review)
- **Specs affected**: NFR-160 (quality checks)

## Context

Chapter 12 says each module owns its tables. The code review of 2026-12-15 found that `covers` updated `catalog_item` columns, `importer` updated `catalog_copy` and wrote `reading_mark`, `share`, `recheck` and `importer` read `catalog_*` tables directly, and `importer` deleted `platform_job` rows. A change to the catalogue's schema could break five modules without any test noticing.

## Decision

A module reads and writes only its own tables. Other modules ask its service: the catalogue offers a small set of methods for them in `catalog/facts.go` (counts, live item ids, briefs with titles, finding an item by code, cover state of the cover run, the items a shared list may show, and the transactional writes an import needs), and the job queue offers `DropQueuedTx`.

Agreed read-only exceptions: names of people and devices may be joined from `identity_user` and `identity_device` to show who did what (history, shares, "added by"), and the backup manifest counts the items of the copied file.

`backend/internal/archtest` enforces this: it reads every SQL string in the Go code and fails when a package uses a table of another module, or a table that has no owner. It also fails when a module imports `httpapi` or `app`.

## Alternatives considered

| Option | Why not |
|---|---|
| Keep direct reads and record them | Cheaper now, but every catalogue change would need a search through all modules, and nothing would stop new shortcuts |
| A separate repository layer for every table | More code and indirection than a home-NAS application needs; the services already are the boundary |

## Consequences

Cross-module reads cost a second query in a few places (titles for result lists), which is negligible at home-library sizes. A new table must be added to the owner map in `archtest`. Chapter 12 describes the rule and the exceptions.
