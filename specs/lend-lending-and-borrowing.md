# Lending and borrowing

**Prefix**: LEND · **Version**: 0.1 · **Status**: Approved · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md)

## Scope

Friends (contacts entered by hand), lending copies out, borrowing in, returns, extensions, in-app reminders and prepared reminder texts. Out of scope: push notifications, automatic emails or SMS, syncing phone contacts. Friends have no app and no access to the NAS; there are no guest accounts (decided 2026-12-15: someone who wants to borrow is added as a friend).

## Requirements

### Friends

### LEND-010 Friends entered by hand
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#friends-contacts)

The NAS MUST keep one friends list for the whole family (decided 2026-12-15): name (required), phone, email, note, preferred channel (SMS / email / none, a hint only). Every family member sees and uses the same friends. Loans are made only to friends, who have no app and no access to the NAS. The app MUST NOT read phone contacts. Typing a name MUST suggest existing friends first.

**Acceptance**
- Given "Ann", then "Anna K." is suggested before "+ New friend".
- Given the app's manifest, then it has no contacts permission.

### LEND-020 Friend page and deletion
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#friends-contacts)

A friend's page MUST show what they have from us, what we have from them, and their history. Deleting a friend MUST keep loan history with the name replaced by "deleted contact", and MUST take the name out of the change history as well (the activity list and its export); a friend with an open loan cannot be deleted until it is closed. Contact details MUST NOT be stored on the phone or opened in other apps.

### Loans

### LEND-030 Lend out
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#user-flows-phone)

Owner and members MUST be able to lend a copy in at most 3 taps: Lend → friend → return date (2 weeks, 1 month, 3 months, no date, custom). The preselected period is one family-wide setting in the web UI (Settings → Lending: 2 weeks, 1 month or 3 months; default 1 month; decided 2026-12-15). With the Lend purpose, several scanned copies are lent with one friend and date. The loan records who lent it. A borrowed copy MUST NOT be lent on ("This isn't yours: it's borrowed from Piotr"; decided 2026-12-15).

**Acceptance**
- Given a book page, when the user taps Lend, picks Anna and "1 month", then the copy is Lent out with a due date one month ahead and "lent by" the user.

### LEND-040 Return
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#user-flows-phone)

Scanning or opening a lent-out copy MUST offer "Returned by Anna?"; confirming closes the loan, records who marked it, and MAY record condition. Any family member MAY mark any loan returned or extend it, whoever made it (decided 2026-12-15).

**Acceptance**
- Given a lent-out copy is scanned with purpose Add, then the app asks "Returned by Anna?" instead of offering to add it again.

### LEND-050 Borrow in
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#user-flows-phone)

With the Borrowed purpose, a scanned item MUST be added as a borrowed copy with a loan *in* (lender, due date), labelled "Borrowed · return to Anna by 15 Jan". Giving it back makes it former ("returned to owner"): hidden from the library, kept in history and search (decided 2026-12-15); reading status is kept. If a borrowed copy is removed (lost …), its loan is closed with that reason.

### LEND-060 Extend
**Priority**: Should · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#reminders-in-the-app-only-no-cloud)

A loan SHOULD be extendable by 2 weeks or to a chosen date.

### LEND-070 Loans screen
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#user-flows-phone)

The app MUST have a Loans screen (under More in the bottom bar) with tabs Lent out and Borrowed, sorted by due date with overdue first (marked, not by colour alone), showing friend and cover; actions for return, reminder text and extend on each loan. The web UI MUST have a Loans page with the same lists and actions, and a Friends list with each friend's page. The library MUST badge lent and borrowed covers.

### Reminders

### LEND-080 Due soon and overdue, in the app only
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#reminders-in-the-app-only-no-cloud)

The NAS MUST compute due-soon (default 3 days before) and overdue loans; a "Due soon / overdue" card at the top of Library MUST show them in the app and in the web UI (the app opens on Library; decided 2026-12-15), and the app's More button a badge with the overdue count. The rule MAY be changed or switched off per loan. There MUST be no push notifications, no cloud service and no automatic emails.

**Acceptance**
- Given a loan due tomorrow, when the app opens, then the home screen shows "Anna should return *Solaris* tomorrow".
- Given an overdue loan lent by Anna, then it shows "lent by Anna".

### LEND-090 Prepared reminder text with Copy
**Priority**: Must · **Milestone**: M4 · **Status**: Implemented · **Design**: [06](../design-docs/06-lending-borrowing-wishlist.md#reminders-in-the-app-only-no-cloud)

The Remind action MUST show a polite prepared text in English, with the friend's phone and email shown as plain text, and a **Copy** button (the app's only clipboard write, APP-040). The app MUST NOT open SMS, email or dialler apps. The web UI MAY also offer a `mailto:` link. The loan records when the last reminder text was prepared. The same applies to the optional message when lending.

**Acceptance**
- Given Remind, when the user taps Copy, then the clipboard holds the text and no other app opens.

## Open points

- None.

## Change log

- 0.1, 2026-12-05: first version from design v0.38.
