# Family, permissions and history

**Prefix**: FAM · **Version**: 0.1 · **Status**: Approved · **Design**: [07](../design-docs/07-family-and-activity.md)

## Scope

What each role may see and do, the change history and the activity feed. There are two roles, owner and member; guest accounts were withdrawn (FAM-030, FAM-060). Accounts and pairing are in [ACC](acc-accounts-and-pairing.md).

## Requirements

### FAM-010 Permissions enforced on the NAS
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [15](../design-docs/15-security-and-privacy.md#recommendations-for-the-backend-dsm)

Every API use case MUST check the caller's role on the NAS, not only in the UI, following this table:

| Action | Owner | Member |
|---|---|---|
| Browse and search the library | ✓ | ✓ |
| Add items, edit catalogue data, locations, tags, Never expose | ✓ | ✓ |
| Lend, borrow, return, extend, prepare reminders (any family loan) | ✓ | ✓ |
| Remove a copy (former) | ✓ | ✓ |
| Delete a record | ✓ | only records they added |
| Own marks (reading, rating, favourite) | ✓ | ✓ |
| Own wishlist, gift suggestions, shares | ✓ | ✓ |
| See other family members' marks and wishlists | ✓ | ✓ |
| Friends' contact details | ✓ | ✓ |
| Settings, users, devices, sources, imports, exports, backups, restore | ✓ | – |

A token of any other role (there is none) is refused every change.

**Acceptance**
- Given a member's token, when it calls an owner-only endpoint (for example `POST /api/v1/import`), then 403.
- Given the owner tries to create a guest account, then it is refused (`bad_role`).

### FAM-020 Undo instead of delete
**Priority**: Must · **Milestone**: M2 · **Status**: Implemented · **Design**: [07](../design-docs/07-family-and-activity.md)

Everything except deleting a record MUST be undoable from the history.

### FAM-030 Guest view
**Priority**: Must · **Milestone**: M2 · **Status**: Withdrawn (decided 2026-12-15: guest accounts are dropped; someone who borrows is a friend in the lending list, without an app or an account) · **Design**: [07](../design-docs/07-family-and-activity.md)

Withdrawn text: guests MUST see every item's publication details, covers and state (at home, lent out, without names), except Never expose items. They MUST NOT see notes, prices, values, locations, loans with names, friends, history, or any other user's marks or wishlists.

**Acceptance**
- Given a guest, when an item with notes and Anna's rating is opened, then neither is in the API response.

### FAM-040 History of every change
**Priority**: Must · **Milestone**: M1 · **Status**: Implemented · **Design**: [07](../design-docs/07-family-and-activity.md)

Every change (add, edit, remove, sell, lend, return, borrow, cover change, import, Never expose, wishlist close) MUST be recorded with user, device, time, and old and new values, written in the same transaction as the change.

**Acceptance**
- Given an edit of a title, then the item history shows "Title changed by Adam, <time>, from … to …" and the old value can be restored.

### FAM-050 Item history and activity feed
**Priority**: Must · **Milestone**: M2 (item), M4 (feed) · **Status**: Partly implemented (item history; activity feed with M4; the rest is planned for 1.1) · **Design**: [07](../design-docs/07-family-and-activity.md)

The item page MUST show its history in plain words; the app and the web UI MUST show an activity feed of recent changes by all family members, filterable by person and type.

### FAM-060 Removing a guest deletes their data
**Priority**: Must · **Milestone**: M2 · **Status**: Withdrawn (decided 2026-12-15: guest accounts are dropped; someone who borrows is a friend in the lending list, without an app or an account) · **Design**: [07](../design-docs/07-family-and-activity.md)

Withdrawn text: removing a guest MUST delete their name and contact details and unpair their phones; history keeps "former guest".

**Notes**: the NAS update that withdrew guests (0.1.0-33, migration 0011) removes any existing guest account the same way: phones unpaired, name and contact details deleted. A friend's contact details are deleted with the friend (LEND-020).

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
