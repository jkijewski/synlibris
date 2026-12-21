# Search and reports

**Prefix**: SRCH · **Version**: 0.1 · **Status**: Approved · **Design**: [05](../design-docs/05-library-search-and-reports.md#search), [13](../design-docs/13-c4-l4-code-data-model-and-api.md#search-full-text-and-typo-tolerance)

## Scope

Searching the family's own library (not the external sources, see [ADD-130](add-adding-items.md)), filters, sorting, statistics and reports.

## Requirements

### SRCH-010 One search box over the library
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#search-full-text-and-typo-tolerance)

The NAS MUST search title, people, series, publisher/label, subjects, notes and track titles, ranked with BM25 and field weights (title 10, people 5, series 2, others 1), and support prefixes while typing, phrases in quotes, `author:` filter and `-word` exclusion.

**Acceptance**
- Given "sienk", then Sienkiewicz's books are listed while typing.
- Given `"ogniem i mieczem"`, then only items with that phrase are listed.

### SRCH-020 Folded text
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#search-full-text-and-typo-tolerance)

Searchable text and queries MUST be folded (lower case, accents removed, `ł`→`l` and similar letters by an explicit table).

**Acceptance**
- Given "lodz", "Łódź" and "LODZ", then all three find the same items; "wladca" finds "Władca pierścieni".

### SRCH-030 Typo tolerance
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#search-full-text-and-typo-tolerance)

When word search finds too little, the NAS MUST correct query words against the library's own vocabulary (Damerau-Levenshtein 1 for short words, 2 for words over 5 letters) and add trigram matches on title and people. Results are merged without duplicates, and the response MUST say which correction was used ("Showing results for *Sienkiewicz*").

**Acceptance**
- Given the 16-query test set from the design (6,727 BN records), then every query has the right book in the top 3.

### SRCH-040 Filters and sorting
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

The library MUST filter by media type, language, location, tag, read status, favourite, on loan, borrowed, year range, publisher and date added, combined with search; sort by title, author (surname), year and date added, ignoring accents and SHOULD ignore leading articles.

**Acceptance**
- Given sorting by title, then "Łódź…" sorts with "L", and "The Hobbit" with "H".

### SRCH-050 Paging
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [13](../design-docs/13-c4-l4-code-data-model-and-api.md#rest-api-v1-json)

List endpoints MUST use cursor paging, so long lists scroll smoothly on the phone.

### SRCH-060 Statistics
**Priority**: Should · **Milestone**: M4 · **Status**: Partly implemented (Reports page: media type, genre, publication year by decade, language, location, value, items added per month, top 50 authors/artists/directors; not yet: publisher/label, tag, reading per year per user) · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

The NAS SHOULD provide counts and value by media type, genre, language, decade (opening into single years), publisher/label, location and tag; items added per month; the most frequent authors, artists and directors; reading per year per user. Every count MUST open the matching Library list, and the counts MUST follow the Library's media and status filters (default: everything the family has now, borrowed included, former not). Genres are the catalogues' genre terms grouped when they differ only in case, accents or spaces; an item counts under each of its genres, and items without one under "No genre".

**Acceptance**
- Given two books with the genre "Powieść polska" and "powieść  polska", then the genre report shows one line with 2, and clicking it lists both books.

### SRCH-070 Loan reports
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

Reports MUST list loans currently out and items borrowed now (with the friend, start, due date and days overdue), and per friend how many items they have from us now, how many we have of theirs, and how many loans there were in each direction.

### SRCH-080 Series and duplicates
**Priority**: Should · **Milestone**: M4 · **Status**: Approved · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

Reports SHOULD list series with missing volumes and possible duplicates (same ISBN, or trigram-similar title and author).

### SRCH-090 Data quality report
**Priority**: Must · **Milestone**: M4 · **Status**: Partly implemented (Missing data report: cover, ISBN/EAN, year, genre; not yet: location, hand-entered items with a re-check match, possibly missing national letters; the rest is planned for 1.1) · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

The web UI MUST list items without cover, ISBN/EAN, year, genre or (when used) location, with a count per kind that opens the Library list of those items; items entered by hand with any match from the monthly re-check; and items marked "possibly missing national letters" (IMP-090).

### SRCH-100 Custom reports and list export
**Priority**: Could · **Milestone**: M5 · **Status**: Partly implemented (every report downloads as CSV or XLSX and prints without the menus; no SQL console) · **Design**: [05](../design-docs/05-library-search-and-reports.md#sorting-filtering-and-reports)

The web UI MAY offer a read-only SQL console for the owner with "save as report"; every report MUST be downloadable as CSV or XLSX and printable (decided 2026-12-18; filtered library export stays withdrawn, EXP-050).

**Acceptance**
- Given an `UPDATE` or `DELETE` statement in the console, then it is refused.

Reports are in the web UI only (owner); the phone app has its Loans tab (decided 2026-12-18: basic reports only).

## Open points

- Ranking bonuses (user's language, often opened items) to be tuned with real data.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
