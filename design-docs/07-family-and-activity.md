*SynLibris design · Part II: Functions*

# Family members and activity

- Accounts: **Owner** (everything, including settings, users, backups and restore), **Member** (add items and edit any catalogue data, locations and tags; lend, borrow and remove; their own wishlist, reading status and ratings; settings, users, imports, exports and backups stay with the owner). There are no guest accounts (decided 15 December 2026): someone outside the family who borrows is a **friend** in the family's friends list, with no app and no access to the NAS ([Lending, borrowing and wishlist](06-lending-borrowing-wishlist.md)). Only the owner signs in to the web UI; members use the app. The owner creates their accounts and shows each a pairing QR code, and each person pairs their own phone ([C4 level 2: containers](11-c4-l2-containers.md)).
- Removing a member unpairs their phones at once; history keeps their name.
- Every change is saved with **who** made it, from **which device**, and **when** (`change_log.user_id`, `device_id`). This covers adding, editing, removing or selling, lending, returning, borrowing, changing the cover, and imports.
- **Item history** on the item page, for example: "Added by Ada, 3 Dec 2026 (scan) · Lent to Tomek by Anna, 10 Jan 2027 · Returned, 2 Feb 2027 (marked by Ada) · Sold by Ada, 2031".
- **Activity feed** in the app (and in the owner's web UI): recent changes by all family members, filterable by person and type. Overdue loans show who lent the book ("lent by Anna"), so the right person reminds the friend.
- Deleting a record is limited to the person who added it and the owner; anything else can be undone from the history.

---
[Index](README.md) · [← Lending, borrowing, wishlist and shared lists](06-lending-borrowing-wishlist.md) · [Import, export, backup and restore →](08-import-export-backup.md)
