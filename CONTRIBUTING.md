# Contributing to SynLibris

Thank you for helping. Bug reports and ideas are welcome as [issues](../../issues); security problems go through [SECURITY.md](SECURITY.md) instead.

## Building and running

| Part | Needs | Commands |
|---|---|---|
| Server and web UI | Go (version in `backend/go.mod`), Node 22 | `cd web && npm ci && npm run build`, then `cd backend && go run ./cmd/synlibrisd serve --data /tmp/synlibris` |
| Web UI with live reload | the server running | `cd web && npm run dev` |
| DSM package | Go, Node 22 | `spk/build.sh [x86_64\|armv8]` → `dist/` |
| Android app | JDK 17+, Android SDK (compileSdk 37.1) | `cd android && ./gradlew assembleDebug` |
| All checks | the above | `scripts/check.sh` |

Text recognition tests need the models once: `ocr/fetch-models.sh` (about 20 MB, checked by SHA-256).

## Where things are decided

1. **Specs** (`specs/`) say what to build. Start from the [backlog](specs/backlog.md), pick a requirement whose status is *Approved*, and read its acceptance criteria.
2. **Design** (`design-docs/`) explains why. Read the chapter linked from the requirement.
3. **ADRs** (`design-docs/adr/`) record architecture decisions made after the initial design.

If something is unclear or wrong, change the spec first (see "Changing a spec" in the [spec guidelines](specs/README.md#5-changing-a-spec)), then the code.

## Workflow

- Branch from `main`: `feature/<ID>-short-name`, for example `feature/ADD-050-batch-scan`.
- Commit messages start with the requirement IDs: `ADD-050: batch scan review list`.
- Tests name the requirement they cover (`// spec: ADD-050` in Go, `@Spec("ADD-050")` or a comment in Kotlin).
- A pull request lists the IDs it implements, which acceptance criteria are tested automatically, and which were checked by hand.
- Before a pull request, run `scripts/check.sh`: it runs the same checks as CI (formatting, vet, race tests including text recognition, staticcheck, govulncheck, web type check, component tests and build, privacy checks). If you changed `android/`, also run `./gradlew testDebugUnitTest lintDebug` there; lint must stay at zero warnings.
- Add a line to `CHANGELOG.md` under *Unreleased* for anything a user would notice.
- Releases: [docs/development/release.md](docs/development/release.md).
- A requirement is done when it meets the [Definition of Done](specs/README.md#6-definition-of-ready-and-done); its status becomes *Implemented* in the same pull request.

## Rules that are never broken

- **No tracking**: no telemetry, analytics, crash reporting or vendor SDKs, in the package or the app. Check every new dependency for "phone home" behaviour before adding it (NFR-010, NFR-020).
- **The app shares nothing** with other apps, and asks only for CAMERA and INTERNET (APP-040, APP-050).
- **Be gentle with catalogues**: tests use recorded responses, never live services. A manual smoke test makes at most one call per source per day (NFR-150).
- **No secrets or private data in the repository**: API keys and tokens live in `.secrets.env` (ignored) or the NAS settings; real library exports (such as a My Library CSV) stay in `private-testdata/` (ignored) and are never committed (IMP-100).
- **Licences**: only MIT-compatible dependencies; record each in `THIRD_PARTY_LICENSES.md` (NFR-170).

## Languages

Code, comments, commit messages and documentation are in English. User-visible texts are in resource files, in English (the only user-interface language).
