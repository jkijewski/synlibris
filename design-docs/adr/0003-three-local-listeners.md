# ADR 0003: Separate local listener for the web UI and owner API

- **Date**: 2026-12-05
- **Status**: Accepted (decided 2026-12-08)
- **Decided by**: the maintainer (proposed by Claude during implementation)
- **Specs affected**: NFR-050 (lists only 8787 and 8788), ACC-090, WEB-010

## Context

NFR-050 says `synlibrisd` listens on `127.0.0.1` with the API on 8787 and shares on 8788, reached through DSM reverse-proxy rules: the dedicated app port, the dedicated share port and the `/synlibris` alias for the web UI. ACC-090 says the dedicated app port MUST serve only the SynLibris API, with no web UI login.

If the app port and the `/synlibris` alias both forwarded to 8787, the server could not tell an app request from a browser request, so it could not keep the web UI, owner login and owner-only endpoints (users, pairing codes, source keys, settings) off the app port.

## Decision

`synlibrisd` opens **three** listeners, all on `127.0.0.1` only:

| Port | Reached through | Serves | Accepts |
|---|---|---|---|
| 8787 | dedicated app HTTPS port (ACC-090) | `/api/v1/…` routes for the app; everything else 404 | device token (`Authorization: Bearer`) only |
| 8789 | DSM `/synlibris` alias (443, home network only) | web UI and the owner's API | owner session cookie + `X-CSRF-Token` only |
| 8788 | dedicated share port (SHARE-080) | shared lists (M4); 404 until then | anonymous share tokens |

Which listener serves which route is declared in `api/openapi.yaml` (`x-listeners`) and checked by a contract test. The listen addresses can be changed with `--app`, `--web`, `--share` (or `SYNLIBRIS_*_LISTEN`).

## Alternatives considered

| Option | Why not |
|---|---|
| One listener, tell the two apart by `Host` or `X-Forwarded-Port` | Headers set by the proxy are easy to get wrong in DSM's UI; a mistake would expose the owner login on the internet-facing port. |
| One listener, owner endpoints only with a cookie | The web UI's static files and login page would still be reachable on the app port, which ACC-090 forbids. |

## Consequences

- NFR-050 should list three local ports (8787 app, 8788 shares, 8789 web) if this ADR is accepted; until then the spec is unchanged.
- Nothing extra is exposed: 8789 is reachable only through DSM's own HTTPS and login-protected alias, as before.
