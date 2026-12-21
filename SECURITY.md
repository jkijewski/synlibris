# Security policy

SynLibris runs on home NAS devices and holds a private library, loans and wishlists, so security reports are very welcome.

## Supported versions

Only the latest release gets security fixes. Please update before reporting.

## Reporting a vulnerability

Please **do not open a public issue** for a vulnerability. Use GitHub's private vulnerability reporting instead: on the repository page open *Security* → *Report a vulnerability*. Include:

- the SynLibris version (DSM package and app), and the DSM version;
- what an attacker can do, and from where (home network, internet, a shared-list link, the phone app);
- steps to reproduce, or a proof of concept.

You will get an answer within 7 days. Fixes are released as soon as they are ready, and the release notes credit the reporter unless you prefer otherwise.

## What is in scope

- The DSM package and its server `synlibrisd`: the app API (reverse-proxy port), the owner web UI (home network only), the shared-list port.
- The Android app: pairing, certificate pinning, storage on the phone.
- The build: reproducibility, dependencies, release signing.

Out of scope: DSM itself, the router, reverse-proxy and certificate set-up (although hardening advice for the [user documentation](docs/user/README.md) is welcome), and the catalogue services SynLibris asks.

## How SynLibris is built to be safe

- The owner web UI only answers clients on the home network; the phone app and shared lists use separate ports behind DSM's reverse proxy.
- Phones pair with a one-time QR code and pin the NAS certificate; each device has its own revocable token.
- Passwords are hashed with Argon2id, sign-in attempts are limited, and catalogue API keys are encrypted at rest and in backups.
- No telemetry, no analytics, no third-party SDKs, no cloud services. The only outgoing traffic is the catalogue look-ups the owner turned on.
- Every build runs `govulncheck`, `staticcheck`, Android lint and privacy checks of the app manifest.

Design details: [design chapter 15, security and privacy](design-docs/15-security-and-privacy.md).
