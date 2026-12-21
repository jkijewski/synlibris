# ADR 0001: Design 1.0 as baseline, specs as the working contract

- **Date**: 2026-12-05
- **Status**: Accepted
- **Decided by**: the maintainer
- **Specs affected**: all

## Context

The design grew from v0.1 to v0.38 in review with the maintainer. Development needs a stable, testable statement of what to build, while changes are still expected.

## Decision

Design v0.38 becomes **initial design 1.0** and is kept as the baseline and rationale. Requirements are written in `specs/` following the spec format guidelines (numbered IDs, Given/When/Then acceptance, change log per file). Where a spec and the design differ, the spec wins. Architecture-level changes are recorded as ADRs in this folder.

## Alternatives considered

| Option | Why not |
|---|---|
| Keep editing the design chapters | Rationale and requirements mixed; hard to test against and to see what changed |
| Issue tracker only | Requirements would leave the repository and be harder to version with the code |

## Consequences

Every feature change touches a spec file and its change log; tests and commits reference requirement IDs.
