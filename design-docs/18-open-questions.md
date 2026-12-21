*SynLibris design · Part VI: Delivery*

# Open questions

1. ~~**NAS model and DSM version**~~: answered. DS220+ (x86_64, Intel Celeron J4025), so x86_64 is the first build target ([Deployment](14-deployment-dsm-and-android.md)).
2. ~~**Remote access**~~: answered. The owner sets the address and port in the web UI, and the pairing QR code carries them to phones ([C4 level 2](11-c4-l2-containers.md)).
3. ~~**Users**~~: answered. Family members with their own app accounts; only the owner uses the web UI ([Vision, goals and users](01-vision-and-goals.md)).
4. ~~**Media in v1**~~: answered. Books, CDs, vinyl, cassettes and films on physical media (VHS, VCD, DVD, Blu-ray); games later ([Metadata and cover sources](09-metadata-and-cover-sources.md)).
5. ~~**Existing data**~~: answered. A My Library CSV export (252 books) was provided on 5 December 2026 and is analysed in [Import, export, backup and restore](08-import-export-backup.md). The project stays green field; the file is a test case for the importer, not part of the repository.
6. ~~**Distribution**~~: answered. It will be published, under the MIT licence ([Repository layout and delivery plan](17-repository-and-delivery-plan.md)).

## From the design review (v0.36), answered 5 December 2026 (v0.37–v0.38)

7. ~~**How the app's address is exposed**~~: answered. The app has its own dedicated HTTPS port that forwards only to the API; DSM's ports and login are never needed from outside ([C4 level 2](11-c4-l2-containers.md), [Deployment](14-deployment-dsm-and-android.md)).
8. ~~**Owner password**~~: answered. A DSM administrator can reset it; one owner ([C4 level 2](11-c4-l2-containers.md)).
9. ~~**What a guest sees**~~: answered, later dropped: there are no guest accounts (15 December 2026); someone who borrows is a friend ([Family members and activity](07-family-and-activity.md)).
10. ~~**What members may change**~~: answered. Members edit any catalogue data, locations and tags, lend and borrow, and manage their own marks; settings, users, imports, exports and backups stay with the owner ([Family members and activity](07-family-and-activity.md)).
11. ~~**Locations**~~: answered. Optional and invisible until used; Move purpose on the scan screen ([Library, search, statuses and reports](05-library-search-and-reports.md)).
12. ~~**Languages**~~: answered. English only (changed on 5 December 2026; first answered as Polish and English).
13. ~~**Series and box sets**~~: answered. A box set with its own code is one box item; volumes with their own ISBN are separate items linked by series ([Library, search, statuses and reports](05-library-search-and-reports.md)).
14. ~~**Value and condition**~~: answered. Optional fields edited by hand; condition poor / average / good / excellent / new.
15. ~~**App and server versions**~~: answered. The NAS exposes an API version separate from the package version, changed only when the interface changes; the app asks to be updated when it isn't compatible ([C4 level 2](11-c4-l2-containers.md)).
16. ~~**Guests' personal data**~~: no longer applies: guest accounts were dropped (15 December 2026).
17. ~~**Speed targets**~~: answered. Targets to try (scan under 2 s, photo under 5 s, search under 0.3 s), with spinners and progress meters for every wait ([Quality: testing and CI](16-quality-testing-and-ci.md)).
18. ~~**Accessibility**~~: answered. Basics in v1: screen reader labels, system font size, contrast, keyboard use in the web UI ([Quality: testing and CI](16-quality-testing-and-ci.md)).

No open questions remain at v0.38.

---
[Index](README.md) · [← Repository layout and delivery plan](17-repository-and-delivery-plan.md) · [Appendix: test results →](19-appendix-test-results.md)
