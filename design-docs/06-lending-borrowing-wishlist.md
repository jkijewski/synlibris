*SynLibris design · Part II: Functions*

# Lending, borrowing, wishlist and shared lists

SynLibris handles both directions:

- **Lent out**: my book is at a friend's place.
- **Borrowed in**: a friend's book is at my place. It appears in my library, clearly marked as not mine.

## Friends (contacts)

A small address book kept by SynLibris itself, **entered by hand, not synced with the phone's contacts**, so the app needs no contacts permission. There is **one friends list for the whole family**: every family member sees and uses the same friends. Friends have no app and no access to the NAS; anyone who wants to borrow something is simply added as a friend (decided 15 December 2026).

| Field | Notes |
|---|---|
| Name | Required. Free text ("Anna K.", "Tomek from work") |
| Phone | Optional; shown on the friend's page so the user can contact them from their own phone. The app never opens the SMS app or dialler |
| Email | Optional; shown on the friend's page, and used by the owner's web UI for a `mailto:` link. SynLibris never sends email itself |
| Note | Optional ("prefers SMS", "neighbour, flat 4") |
| Preferred channel | SMS / email / none (a hint for the user) |

- Typing a name shows existing friends first, so the same person isn't entered twice.
- Each friend's page shows what they have from me, what I have from them, and their history.
- Deleting a friend keeps the loan history but replaces the name with "deleted contact". A friend with an open loan can be deleted only after it is closed.
- Contact data stays on the NAS; the phone only displays it and keeps no copy. It is not part of CSV exports unless the user ticks "include contacts".

## User flows (phone)

**Lend a book (3 taps)**
1. On the book, tap **Lend**. Or choose **Lend** in the purpose switch on the scan screen ([Adding items](04-adding-items.md)) and scan several books one after another.
2. Pick a friend from the list (most recent first), or tap **+ New friend** and type a name. Phone and email are optional.
3. Pick the return date: **2 weeks / 1 month / 3 months / no date / custom**. The preselected one is a single setting for the whole family, made by the owner in the web UI (Settings → Lending: 2 weeks, 1 month or 3 months; 1 month at first).

A book I borrowed is not mine to lend: the app says "This isn't yours: it's borrowed from Piotr".
4. Optional: **Prepare a message**. The app shows a prepared text with a **Copy** button, for example "Hi Anna, enjoy *Solaris*! Please bring it back by 15 January. – Adam", which the user pastes and sends themselves. The app opens no other apps.

**Return (1 scan)**: scan the book's barcode (or open it). The app sees it is lent out and asks **"Returned by Anna?" → Yes**. It can optionally note its condition. Any family member can mark any loan returned or extend it; the loan records who did.

**Borrow from a friend**
1. On the scan screen, choose **Borrowed from someone** in the purpose switch (or switch the toggle on the add screen).
2. Scan or photograph the book as usual. Metadata and cover are looked up the same way as for my own books, and I can take my own cover photo.
3. Pick the friend who lent it and the return date.
4. The book appears in my library with a **"Borrowed · return to Anna by 15 Jan"** label, and in the **Borrowed** filter.
5. Giving it back: **Given back** → the copy becomes `former` with the reason "returned to owner": hidden from the library, kept in history and search.

**Loans screen** (under **More** in the app's bottom bar, which holds only Library, Scan and More; a page in the web UI): two tabs, **Lent out** and **Borrowed**. Each is sorted by due date, with overdue items at the top, marked in words and in red, with the friend's name and the cover. Each loan has buttons: **Returned**, **+2 weeks** and **Reminder**. From there the **Friends** list opens each friend's page.

**Library view**: a small badge on the cover. An arrow out means lent out, an arrow in means borrowed. The filter bar has **On loan** and **Borrowed**.

## Reminders (in the app only, no cloud)

Decision: reminders live **inside SynLibris**: no push notifications, no Firebase or other cloud service, and no automatic emails.

| Reminder | How |
|---|---|
| **For me, on the phone** | The app opens on Library, which starts with a **"Due soon / overdue"** card when anything is due within 3 days or overdue, for example "Anna should return *Solaris* tomorrow" or "*Dune* from Piotr is 5 days overdue". The **Loans** tab shows a red badge with the number of overdue loans. The NAS computes this; the phone only shows it. |
| **For me, in the web UI** | Library starts with the same card, and the **Loans** link in the menu shows the number of overdue loans. |
| **For the friend** | A **Reminder** button on the loan shows a prepared, polite text in English, for example "Hi Anna, could you bring back *Solaris* when you have a moment? Thanks! – Adam", together with the friend's phone and email. A **Copy** button puts the text on the clipboard so the user can paste it into any messenger themselves; this is the phone app's only exception to "shares nothing": a **Copy** button that the user taps on purpose. The app does not open SMS or email apps. In the owner's web UI the same text can also be copied or opened as a `mailto:` link in the computer's mail program. SynLibris sends nothing itself. The loan records when the last reminder was prepared. |

Default reminder rule for each loan: shown as **due soon 3 days before** the due date, then **overdue** after it. It can be changed per loan or switched off. **Extend** moves the due date by 2 weeks (or a chosen date).

Note: a phone notification that pops up while the app is closed would *not* need Firebase or any cloud. Android can schedule a local notification from the app itself. It would need the notification permission, though, so it is left out to keep things simple. It can be added later without changing the design.

## Wishlist

The wishlist holds books, records and films I want. **Each family member has their own, and it is private**: nobody else sees it, not even the owner, until its owner shares it (decided 15 December 2026). It is stored as wishlist entries, not as copies ([C4 level 4](13-c4-l4-code-data-model-and-api.md)). In the app it is under **More → Wishlist**; the owner also has a **Wishlist** page in the web UI.

**Adding**: only **specific items** (decided 15 December 2026): scan with the purpose **Wishlist** in a shop or at a friend's place, or pick a record from a catalogue search (the owner can also use the web UI's Add page). There are no free-text wishes such as "any Pratchett I don't have". If the family already has the edition, the app warns first ("We have this. Add to my wishlist anyway"). The same edition can't be on one person's list twice.

Each entry keeps the catalogue record (so it can join the library in one step later) and has a **priority** (★1–3), a **note** that is shown when the list is shared ("hardcover please"), and, private to its owner, **where it was seen** and **for how much**.

**Sharing**: the owner of the list shares **the whole list**, as a QR code or a link to copy and send, valid for 1, 7, 30 or 60 days (see [Sharing a list with friends](#sharing-a-list-with-friends-qr-link)). Givers see titles, authors, editions, the ISBN or EAN, the note and a **Where to buy** link.

**Not in this version** (decided 15 December 2026): reservations against duplicate gifts ("Reserved by Mum") and prepared gift texts with email or PDF. Givers coordinate among themselves.

**Got it: closing an entry.** When a person adds an item to the library (scanned, photographed, found in the catalogues, imported, entered by hand, another copy, or **Add to library** on the entry itself), **their own** matching entry follows the family-wide setting:

- **Setting** (one switch for the whole family, set by the owner in the web UI under Settings → Wishlist): *Remove it automatically* (default) · *Ask* · *Keep it on the wishlist*. *Ask* shows a short question on the item screen ("This is on your wishlist: Solaris. Remove it?"). An automatic removal is announced with **Undo**.
- **Only the adder's own list** (decided 15 December 2026). If Adam adds a book that is on Anna's wishlist, Anna's entry stays and Adam is told nothing, so a wish stays private and a gift stays a surprise. Anna sees **Now in the library** on her entry and closes it herself if she wants. A book usually joins the library only when the person who wanted it adds it; Anna may also get a book and give it on to a friend, so **Got it** works without adding anything.
- **Match**: the same ISBN, EAN or UPC (an ISBN-10 counts as its ISBN-13). If only the title and author match (another edition), the app always asks, because the wish may be for a particular edition.
- Borrowed books don't count: borrowing an item that is on the wishlist leaves the entry in place.
- Closed entries are kept under **Got or removed** and can be put back on the list with one tap. Wishlist changes are not written to the family history, so they stay private.

## Sharing a list with friends (QR link)

**Scenario**: friends meet to talk about books or records, at home or elsewhere, and someone wants to show what the family has (or what they would like). They don't install anything: they scan a QR code from the family member's phone and get a simple, searchable list in their browser, valid for a limited time. A wishlist can also be sent as a link to relatives far away, for birthdays and holidays.

**Who and what**

- **Owner and family members** can create a shared list. The list is not "theirs": it shows the **family library** (or the creator's **wishlist**), and the link itself belongs to nobody. It just works until it expires. The history records who created it and when.
- Two kinds of list:
  - **Library**: items the family owns and has at home.
  - **Wishlist**: the creator's own wishlist, all of it (title, people, edition, priority, the note, the ISBN or EAN and a **Where to buy** link, which is a web search for that code that the visitor's browser opens), for gift ideas. Where an item was seen and its price are never shown. Visitors cannot reserve anything; they tell the person.
- Always included: title, author or artist, year, publisher or label, media type and format, a small cover.
- Only the **official publication data and covers**. **Never included**: friends' names or contact data, who borrowed what, item notes, prices, shelf locations, ratings, reading status, history.
- Items marked **Never expose** ([Library, search, statuses and reports](05-library-search-and-reports.md)) are always left out. No setting or option can include them.
- **Visitors are anonymous.** Nobody types a name or signs in: scan, and the list is on the screen.

**Presentation settings (bypassable)**

What goes into a library list is set once per person in the app's settings (**Shared lists**), so creating a share stays a single tap (a wishlist is always shared whole):

| Setting | Default |
|---|---|
| Items lent out | Shown, marked "currently lent" (without saying to whom) |
| Items borrowed from others | Hidden |
| Former items (sold, given away) | Hidden |
| Media types | All |
| Covers | Shown (Discogs images are always replaced by a placeholder, and attribution is shown where a source requires it; see [cover licence notes](09-metadata-and-cover-sources.md#cover-licence-notes)) |
| Default validity | The evening (until 23:59 today) |

On the share screen these defaults are already applied. An **Options** link lets the person change them for this one share (for example "only vinyl", or "include borrowed books") without touching the saved settings. "Never expose" items stay out regardless.

**Flow**

1. In the app: **Library → Share list**, or **More → Wishlist → Share**. For the library choose 2 hours, the evening (until midnight in the phone's time zone), 1 day or 7 days (30 days at most; the saved default is already selected) and optionally open **Options**. A wishlist is just a list of wishes and may live longer: 1, 7, 30 (preselected) or 60 days (decided 15 December 2026).
2. The phone shows a **QR code** full screen (the NAS draws it; the screen stays on), with the expiry time and a **Stop sharing** button. Showing a code on screen hands nothing to other apps, so this fits the app's "shares nothing" rule. A library link can't be copied from the app. A **wishlist** also has **Copy link** (decided 15 December 2026): it uses the same single clipboard exception as the loan reminder texts, and the person pastes it into a message themselves; the link goes through the same share port.
3. Friends scan it with their camera and open `https://<address>:<share port>/s/<token>`.
4. The page shows the list with a search box, a switch for where the search looks (anything, title or author), sorting (title, author, year; a wishlist first by most wanted) and a filter by media type. Search runs in the browser, and the searched words are highlighted in the records found.
5. The share ends by itself at the expiry time, or earlier with **Stop sharing**. **Active shared lists** (in the app: Settings → Shared lists, next to the saved defaults; for the owner also in the web UI under Settings → Connection) lists the person's own open links (the owner sees all) with their expiry and how many times each was opened.

**How it works, from the visitor's side**

- One basic HTML page with a small plain JavaScript file and a stylesheet, all served by the NAS. No frameworks from CDNs, fonts, analytics or cookies.
- The page loads **one static JSON file** with the filtered list (a few hundred KB even for thousands of items) and searches it locally, using the same folded text (`ł`→`l`, accents removed) as the app. Typing sends nothing to the server.
- The JSON is generated when it is requested. **Refreshing the page gets the current list**, as long as the link is valid. There is no polling and no live connection.
- After expiry or revocation, the link shows a short "This list is no longer available" page. No data is served.
- Works in any recent browser and adapts to the screen: one column on phones, two or three columns with larger covers on tablets and desktops (decided 9 December 2026). The page is in English.

**Address and port**

- SynLibris offers **one dedicated HTTPS port on the NAS that serves shared lists and nothing else** (not the app's API, the web UI or DSM). That's all it does about the network: it doesn't configure routers, port forwarding, relays, tunnels or cloud services, and doesn't offer anything to visitors beyond the link.
- The owner turns this port on in the web UI ("Shared lists", off by default) and picks its number.
- The address is the same one the app uses (set by the owner in the web UI and carried to phones by the pairing QR code), with the shared-list port, for example `https://<address>:8443/s/<token>`. Every shared-list QR code uses it, at home or anywhere else.
- If a visitor can't reach that address and port, the share simply fails. SynLibris doesn't diagnose or work around it.

The app needs no extra Android permissions for any of this, and it opens no other apps (no SMS, email or calendar intents); the full permission list is in [Security and privacy](15-security-and-privacy.md). The data model for loans and contacts is in [C4 level 4](13-c4-l4-code-data-model-and-api.md).

---
[Index](README.md) · [← Library, search, statuses and reports](05-library-search-and-reports.md) · [Family members and activity →](07-family-and-activity.md)
