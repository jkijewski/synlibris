# DSM package (SPK)

`spk/build.sh [arch] [version]` builds `dist/synlibris-<version>-<arch>.spk` for DSM 7.2 or newer:

- `x86_64` (default): Intel and AMD models such as the DS220+; built for the baseline x86-64 instruction set, so it also runs on CPUs without AVX.
- `armv8`: 64-bit ARM models. **Experimental and completely untested**: it builds and passes `go vet` for arm64, but the maintainer has no ARM Synology, so it has never run on ARM hardware.

The version defaults to the [`VERSION`](../VERSION) and [`BUILD`](../BUILD) files (`1.0.0-121`). The build is reproducible: the same commit gives the same bytes. Releases: [docs/development/release.md](../docs/development/release.md).

| Path | Purpose |
|---|---|
| `INFO.in` | Package metadata; `@VERSION@`, checksum and size are filled in by the build |
| `conf/privilege` | Runs as the unprivileged `synlibris` package user (NFR-050) |
| `conf/resource` | Creates the `synlibris` shared folder; adds the `/synlibris` alias through Web Station (served on ports 80 and 443, not DSM's 5000/5001) → `127.0.0.1:8789` |
| `WIZARD_UIFILES/` | Install wizard: owner name and password, at least 8 characters (ACC-010), English only |
| `scripts/` | `preinst` checks the password, `postinst` creates the owner (or keeps the owner of a library already in the shared folder), `preupgrade` makes a checked database copy, `start-stop-status` runs `synlibrisd serve` |
| `ui/` | DSM main-menu icon that opens `http://<nas>/synlibris/`; the page switches to HTTPS by itself unless the owner allowed plain HTTP at home (WEB-010) |
| `share/README-shared-folder.txt` | Copied into the shared folder: files, owner password reset (ACC-030), Hyper Backup / Snapshot Replication, restore and disaster recovery (EXP-090), the app's reverse-proxy rule |

## Installing

Installation, the reverse-proxy rules for the phone app and shared lists, and updates are described for users in [docs/user/install.md](../docs/user/install.md).

Archive members must have bare names (`INFO`, not `./INFO`), or Package Center reports an invalid file format; `build.sh` takes care of that.
