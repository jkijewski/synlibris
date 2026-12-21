# Wishlist

**Prefix**: WISH · **Version**: 0.1 · **Status**: Approved · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

## Scope

Each user's own, private wishlist of specific items, and what happens to an entry when the item enters the library. Sharing a wishlist with other people, as a QR code or a link, is in [SHARE](share-shared-lists.md). Out of scope in this version (decided 2026-12-15): reservations against duplicate gifts, prepared gift texts, email and PDF.

## Requirements

### WISH-010 Own, private wishlist per user
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

Owner and members MUST each have a wishlist of entries for **specific items** (a catalogue record: media type, title, people, publisher, year, edition, format, codes, cover), each with a priority (★1–3, default ★2), a note (shown when the list is shared), where it was seen and a price (both private). Entries MUST be added by scanning with the purpose Wishlist, from a catalogue search, or (owner) from the web UI's Add page; there are no free-text entries such as "any book by X" (decided 2026-12-15). The same edition (same ISBN, EAN or UPC; an ISBN-10 counts as its ISBN-13) MUST NOT be on one person's list twice. A wishlist MUST be private: nobody else sees it, the owner included, until its owner shares it (SHARE-010); its changes are not written to the family history.

**Acceptance**
- Given Anna scans a book with purpose Wishlist, then it is on Anna's wishlist only, and no copy is created.
- Given Anna's wishlist, when the owner lists wishlists in the web UI, then only the owner's own entries are there, and Anna's entry answers "not found".
- Given Anna adds an edition that is already on her list, then she is told it is already on her wishlist.

### WISH-020 Gift suggestion text
**Priority**: Should · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: no email and no PDF; a wishlist is shared as a QR code or a link instead, SHARE-045) · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

Withdrawn text: from a wishlist, the user SHOULD be able to build a gift suggestion text with Copy, `mailto:` and a one-page PDF.

### WISH-030 Reservations
**Priority**: Could · **Milestone**: M4 · **Status**: Withdrawn (decided 2026-12-15: not in this version) · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

Withdrawn text: an entry MAY be marked "Reserved by …"; reserved entries are left out of the next suggestion.

### WISH-040 Closing an entry when the person gets the item
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

The owner MUST set one family-wide option in Settings → Wishlist: *Remove automatically* (default), *Ask*, *Keep*. When a person adds a copy to the library in any way (scan, photo, search, import, manual, another copy, Add to library on the entry), it applies to **that person's own** open entries only (decided 2026-12-15): with the same ISBN, EAN or UPC the entry closes as "got it" (*Remove*), or the app asks "This is on your wishlist. Remove it?" (*Ask*), or nothing happens (*Keep*). A match by title and person only (another edition) MUST always ask, never close. Other people's entries MUST NOT close and MUST NOT be mentioned to the person adding. Borrowed copies MUST NOT count. A closed entry is kept under "Got or removed" and can be put back on the list with one tap. The person can also close an entry by hand: **Got it** (also when the item does not join the library, for example a book given on to a friend) or **Remove**.

**Acceptance**
- Given *Remove automatically* and Anna's wishlist has ISBN X, when Anna adds a copy of X, then Anna's entry is closed as got and the app tells her, with Undo.
- Given *Remove automatically* and Anna's wishlist has ISBN X, when Adam adds a copy of X, then Anna's entry stays open and Adam is told nothing about it.
- Given *Ask*, then the item screen asks "This is on your wishlist: X. Remove it?".
- Given a different edition with the same title and author, then the app asks even with *Remove automatically*.
- Given X is borrowed, then the entry stays.

### WISH-050 Already in the library
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#wishlist)

When the person adds an entry for an edition the family already has, the app MUST warn first ("We have this. Add to my wishlist anyway"). An open entry whose edition the family has (a copy in the library or lent out) MUST show "Now in the library" on its owner's list.

**Acceptance**
- Given Adam adds a copy of ISBN X and Anna's open entry has X, then Anna's list shows the entry with "Now in the library".

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
