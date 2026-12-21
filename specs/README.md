# SynLibris specifications

Version 0.2, 5 December 2026 · Status: **Approved for development, changes expected**

The specifications say **what** SynLibris must do, in numbered, testable requirements. They are the working contract for development. The **why** and the **how** (architecture, technology choices, tests of the catalogues) are in the [initial design](../design-docs/README.md) (version 1.0), which each requirement links to.

| If you want to… | Read |
|---|---|
| know why something is built this way | [design-docs](../design-docs/README.md) |
| know exactly what to build and how it is accepted | the spec files below |
| know what to build first | [Backlog by milestone](backlog.md) |
| change a requirement | "Changing a spec" below |

## Spec files

| File | Prefix | Area | Design chapters |
|---|---|---|---|
| [glossary.md](glossary.md) | – | Terms used in all specs | all |
| [acc-accounts-and-pairing.md](acc-accounts-and-pairing.md) | ACC | Owner, members, pairing, connection settings | 07, 11 |
| [add-adding-items.md](add-adding-items.md) | ADD | Scanning, photos, recognition, catalogue search, manual entry | 04, 12 |
| [lkp-metadata-and-covers.md](lkp-metadata-and-covers.md) | LKP | Provider chain, routing, budgets, credentials, covers | 09 |
| [cat-catalogue.md](cat-catalogue.md) | CAT | Items, copies, statuses, locations, series, value, reading marks | 05, 13 |
| [srch-search-and-reports.md](srch-search-and-reports.md) | SRCH | Search, filters, sorting, reports | 05, 13 |
| [lend-lending-and-borrowing.md](lend-lending-and-borrowing.md) | LEND | Friends, loans, borrowing, reminders | 06 |
| [wish-wishlist.md](wish-wishlist.md) | WISH | Wishlists, gift suggestions, reservations | 06 |
| [share-shared-lists.md](share-shared-lists.md) | SHARE | Shared lists for visitors through a QR link | 06, 15 |
| [fam-family-and-history.md](fam-family-and-history.md) | FAM | Permissions, history, activity feed | 07 |
| [imp-import.md](imp-import.md) | IMP | Import wizard, verification, clean-up | 08 |
| [exp-export-backup-restore.md](exp-export-backup-restore.md) | EXP | Exports, JSON format, backups, restore | 08 |
| [app-android-app.md](app-android-app.md) | APP | Android client rules, screens, languages, accessibility | 05, 11, 12, 15 |
| [web-web-ui.md](web-web-ui.md) | WEB | Owner's web UI | 05 |
| [nfr-platform-and-quality.md](nfr-platform-and-quality.md) | NFR | Privacy, security, package, API, speed, operations | 11–16 |

---

# Spec format guidelines

## 1. One file per area

Each file covers one functional area and has the same parts, in this order (see [_template.md](_template.md)):

1. **Header**: title, prefix, version, status, design references.
2. **Scope**: two or three sentences: what is in, what is explicitly out.
3. **Requirements**, grouped under `##` subheadings.
4. **Open points**: anything not decided yet (never hidden inside a requirement).
5. **Change log**.

## 2. Requirement format

```markdown
### ADD-050 Batch scan (example; the requirement is withdrawn)
**Priority**: Must · **Milestone**: M4 · **Status**: Approved · **Design**: [04](../design-docs/04-adding-items.md#scan-screen)

The app MUST let the user scan barcodes continuously, queue them, and review all results before saving.

**Acceptance**
- Given batch mode is on, when the user scans 10 different barcodes, then the phone vibrates 10 times and the review list shows 10 entries.
- Given a code was scanned twice in one batch, then it appears once, with "scanned twice".

**Notes**: lookups run on the NAS; nothing is queued on the phone when the NAS is unreachable (APP-010).
```

- **ID**: `PREFIX-NNN`, numbered in steps of 10 so new requirements can be inserted (ADD-055). An ID is **never reused or renumbered**. A dropped requirement stays in the file, marked `Status: Withdrawn`, with the reason.
- **Title**: a short noun phrase.
- **Statement**: one requirement per ID, written with the keywords **MUST** (required), **MUST NOT**, **SHOULD** (expected, may be skipped with a recorded reason), **MAY** (optional). The subject is the system part: *the NAS*, *the app*, *the web UI*, *the share page*.
- **Priority**: **Must** (the milestone is not done without it), **Should**, **Could**.
- **Milestone**: M0–M5 from the [delivery plan](../design-docs/17-repository-and-delivery-plan.md), or **Later** for agreed future versions.
- **Status**: **Draft** (still being discussed) → **Approved** (ready to build) → **Implemented** (code merged, acceptance tests pass) → **Withdrawn**. **Partly implemented (what is missing)** marks a requirement whose first part is built and in use. Until CI runs on a remote, local test runs and use on the NAS count as passing (decided 2026-12-09).
- **Acceptance**: one or more **Given / When / Then** criteria that a test (automatic where possible) can check. A requirement without acceptance criteria is not ready.
- **Notes**: optional clarifications, examples, links to related IDs.
- **Design**: a link to the design chapter (and section) that explains it.

## 3. Words and style

- Plain English, short sentences, the terms from the [glossary](glossary.md). Use *item*, *copy*, *owner*, *member*, *visitor*, *friend* exactly as defined there.
- State behaviour that can be observed (screens, API responses, stored data), not implementation, unless the implementation is itself a rule (for example "no Google SDKs").
- Numbers instead of adjectives: "under 2 s", "at most 1 request per second", not "fast", "gently".
- Texts the user sees are written in quotes and are examples; the final wording lives in the resource files (English only).

## 4. Traceability

- **Tests** name the requirement they check: Go test functions carry a `// spec: ADD-050` comment, Android tests a `@Spec("ADD-050")` annotation or comment, and the test report lists covered IDs.
- **Commits and pull requests** name the IDs they implement: `ADD-050: batch scan review list`.
- When all acceptance criteria of a requirement pass in CI, its status becomes **Implemented** in the same pull request.
- [backlog.md](backlog.md) lists every requirement by milestone; it is updated in the same change as the spec.

## 5. Changing a spec

The specs will change. The rules keep it easy to see what changed and why:

1. Change the requirement in place (never copy it to a new ID just to edit it). If its meaning changes substantially, withdraw it and add a new ID.
2. Add a line to the file's **Change log**: date, version, IDs, what changed and who decided it ("maintainer, 2026-12-10").
3. Bump the file's version: `0.x` → `0.x+1` for any approved change; the specs set as a whole gets the next version in this README's change log.
4. If the change contradicts the initial design, the **spec wins**. Architecture-level changes (a technology, a container, a security boundary) are also recorded as an **ADR** in `design-docs/adr/` ([ADR template](../design-docs/adr/0000-template.md)); the design chapters are then updated to match, and dropped options are removed from them.
5. A change to the REST API also changes `api/openapi.yaml` and, if it breaks compatibility, raises the API version (NFR-130).

## 6. Definition of Ready and Done

**Ready** (a requirement may be built when): status Approved, acceptance criteria written, milestone set, dependencies (other IDs) named, open points resolved or explicitly deferred.

**Done** (a requirement is Implemented when):
- code merged on `main` with the ID in the commit or PR;
- automatic tests for every acceptance criterion that can be automated; the rest checked in the manual release round and noted in the PR;
- CI green: lint, vet, `govulncheck`, the telemetry check (NFR-020), Android lint, accessibility checks (APP-150);
- user-visible texts in English (the only user-interface language);
- user documentation in `docs/` updated where the behaviour is visible to users;
- status updated here and in [backlog.md](backlog.md).

## Change log

- 0.1, 2026-12-05: initial specification derived from design v0.38 (frozen as initial design 1.0). Maintainer: "this design document would be initial design … there will be changes".
- 0.2, 2026-12-05: ACC 0.2 (owner password minimum 8 characters).
