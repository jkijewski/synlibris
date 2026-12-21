# Privacy

SynLibris was written for a family that wants its catalogue at home.

- **Everything stays on your NAS**: the library, loans, friends' contact details, wishlists, photos and history. There is no SynLibris server, account or cloud.
- **No tracking**: no telemetry, analytics, crash reporting, advertising or vendor SDKs, on the NAS or in the app. The app uses no Google services.
- **Only catalogue look-ups leave your home**: the NAS asks the catalogues for an ISBN, barcode, catalogue number, or a title and author. Nothing about you or your family is sent. Covers are downloaded from the same services. Offline mode (Settings) stops even that.
- **The app asks only for the camera and network.** It does not read contacts, location or files, shares nothing with other apps, and opens no other app. The only exception is the **Copy** button on a reminder text or a wishlist link, which you press yourself.
- **Wishlists are private**: nobody sees another person's wishlist, not even the owner, unless its owner shares it.
- **Shared lists show little**: title, people, year, publisher, media and an optional small cover; never friends' names, notes, prices, places, ratings or history; Never-expose items are left out. They expire and can be stopped at any time.
- **Keys and passwords**: passwords are stored as Argon2id hashes; catalogue API keys are encrypted, also in backups.
- **Your data is yours**: export everything at any time in open formats ([Import and export](import-export.md)), or clear it.
