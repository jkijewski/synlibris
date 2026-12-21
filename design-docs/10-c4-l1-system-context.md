*SynLibris design · Part IV: Architecture (C4)*

# C4 level 1: system context

The C4 model describes the system at four zoom levels: **context** (see below), **containers** (the deployable and runnable parts), **components** (the modules inside a container), and **code** (data model, API, algorithms).

## Context diagram

```mermaid
C4Context
  title SynLibris: system context
  Person(owner, "Owner", "Catalogues, lends, administers")
  Person(member, "Family member", "Adds, browses, lends, keeps a wishlist")
  Person_Ext(friend, "Friend", "Borrows and lends books; no account; may open a shared list")
  System(syn, "SynLibris", "Home library catalogue on the family NAS, with an Android app and web UI")
  System_Ext(cat, "Public catalogues", "National libraries (BN, e-ISBN, DNB, BnF, LoC, BNE and more), Open Library, MusicBrainz, Cover Art Archive")
  System_Ext(keyed, "Sources with a personal key", "Discogs, Google Books, TMDB, Hardcover, TheAudioDB, fanart.tv (only when the owner adds a key)")
  System_Ext(dsm, "Synology DSM", "Hosts the package; Hyper Backup, snapshots")
  Rel(owner, syn, "Uses", "Android app, browser")
  Rel(member, syn, "Uses", "Android app")
  Rel(syn, cat, "Looks up ISBN, barcode, title", "HTTPS")
  Rel(syn, keyed, "Looks up (optional)", "HTTPS")
  Rel(owner, friend, "Sends prepared loan reminders", "copied into their own messenger")
  Rel(friend, syn, "Opens a shared library list or wishlist for a limited time", "browser, QR code or link")
  Rel(syn, dsm, "Runs on; stores data in a shared folder; served through its reverse proxy")
```

## Actors and external systems

| Element | Type | Interaction | Data exchanged |
|---|---|---|---|
| Owner, family member | People | Android app, at the home address at home and the remote address away (both set by the owner); the owner also uses the web UI on the home network | Everything in their library, according to their role; each person's wishlist is private |
| Friend | Person outside the system | No account; receives loan reminders that the user sends themselves (text prepared by SynLibris, copied with the app's Copy button or from the web UI); opens a shared library list or wishlist in a browser through a time-limited QR code or link | Name, phone, email stored by hand on the NAS; sees only the shared list |
| Public catalogues | External systems | NAS → catalogue, HTTPS, rate-limited and cached | Only an ISBN, barcode, catalogue number, or title and author |
| Catalogues with personal key | External systems, optional | Same, with the user's own key or token | Same, plus the key |
| Synology DSM | Platform | Package Center, Web Station alias and reverse-proxy rules (TLS), shared folder, Hyper Backup | Files on the NAS |

## Boundaries

- Everything inside the SynLibris box runs on hardware the family owns (NAS and phones).
- The phone app exchanges data only with the NAS. It shares nothing with other apps or services on the phone.
- The only traffic that leaves the home is catalogue lookups. There is no tracking, telemetry or cloud service ([Security and privacy](15-security-and-privacy.md)).

---
[Index](README.md) · [← Metadata and cover sources](09-metadata-and-cover-sources.md) · [C4 level 2: containers →](11-c4-l2-containers.md)
