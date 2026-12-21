# ADR 0002: Svelte 5 for the owner web UI

- **Date**: 2026-12-05
- **Status**: Accepted (decided 2026-12-08)
- **Decided by**: the maintainer (proposed by Claude during implementation)
- **Specs affected**: WEB-010, WEB-080 (closes the WEB open point "Svelte or Vue")

## Context

WEB-010 asks for a static single-page app embedded in the Go binary, with no third-party content and a strict CSP. The spec left the choice between Svelte and Vue to the start of M1. The UI is small (sign-in, library, item, add, settings, users and devices), is used by one person, and should stay easy to maintain without a large toolchain.

## Decision

Use **Svelte 5** with **Vite**, plain JavaScript (no TypeScript), hash routing and no UI component library. The build writes to `backend/internal/web/dist/`, which `go:embed` puts into `synlibrisd`. Texts are in `web/src/lib/i18n.js` (Polish and English, chosen by the browser language). A Playwright + axe-core smoke test (`web/e2e/smoke.mjs`, run in CI against a local server and a local Chrome) checks the pages and WCAG 2.1 AA rules.

## Alternatives considered

| Option | Why not |
|---|---|
| Vue 3 | Equally suitable; larger runtime (about 2×) and more concepts (options/composition API, SFC macros) for a UI of six pages. |
| No framework (plain JS) | Smallest, but forms with lists (contributors, identifiers) and reactive state get verbose and error-prone. |
| Server-rendered HTML (Go templates + htmx) | Would mix UI into the backend and need a second set of handlers next to the REST API the app uses. |

## Consequences

- Build needs Node 22 only at development/CI time; nothing from npm runs on the NAS or in the browser except the compiled bundle (about 110 KB, 38 KB gzipped).
- Dependencies are pinned exact in `web/package.json`; none of them sends telemetry (NFR-010).
- Design chapter 05 updated to Svelte in design 1.2.
