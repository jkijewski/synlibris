*SynLibris design · Part V: Deployment and cross-cutting concerns*

# Deployment: DSM package and Android app

## Synology package (SPK) layout

Built by `spk/build.sh [x86_64|armv8]`; reproducible (the same commit gives the same bytes).

```
synlibris-<version>-<arch>.spk
├── INFO                    package="synlibris", version="1.0.0-<build>", os_min_ver="7.2-64561",
│                           arch="x86_64" or "armv8", dsmuidir="ui", dsmappname="SYNO.SDS.SynLibris",
│                           install_dep_packages="WebStation", silent_upgrade="yes", thirdparty="yes"
├── PACKAGE_ICON.PNG, PACKAGE_ICON_256.PNG, LICENSE
├── package.tgz
│   ├── bin/synlibrisd      the whole server, web UI and shared-list page included
│   ├── models/             PaddleOCR PP-OCRv5 detection and Latin recognition models (ONNX)
│   ├── share/              README for the shared folder, LICENSE, THIRD_PARTY_LICENSES.md
│   └── ui/                 DSM main-menu entry: config + icons synlibris_{16,24,32,48,64,72,256}.png
├── conf/
│   ├── privilege           {"defaults":{"run-as":"package"}}
│   └── resource            data-share + webservice (below)
├── scripts/
│   ├── start-stop-status   start/stop/status of synlibrisd (pid file and log in /var/packages/synlibris/var)
│   ├── preinst             checks the wizard's password
│   ├── postinst            creates the owner, or keeps the owner of a library already in the shared folder
│   ├── preupgrade          checked copy of the database to backups/ before migrating
│   └── postupgrade, preuninst, postuninst
└── WIZARD_UIFILES/         install wizard: owner name and password (English only)
```

`conf/resource`:

```json
{
  "data-share": { "shares": [ { "name": "synlibris", "permission": { "rw": ["synlibris"] } } ] },
  "webservice": {
    "services": [{
      "service": "synlibris", "display_name": "SynLibris", "type": "reverse_proxy",
      "support_alias": true, "support_server": false, "icon": "ui/images/synlibris_{0}.png",
      "proxy_target": "http://127.0.0.1:8789", "connect_timeout": 30, "read_timeout": 120, "send_timeout": 120
    }],
    "portals": [ { "service": "synlibris", "name": "synlibris", "app": "SYNO.SDS.SynLibris", "type": "alias", "alias": "synlibris" } ],
    "pkg_dir_prepare": []
  }
}
```

Facts this relies on (DSM 7 developer guide, checked on a DS220+ with DSM 7.2):

- DSM 7 packages must run as an unprivileged package user (`run-as: package`; the user is named after the package, `synlibris`).
- `data-share` creates the `synlibris` shared folder, gives the package rights to it, and leaves it in place on uninstall.
- `webservice` with a `reverse_proxy` service and an `alias` portal makes the web UI available at `https://<nas>/synlibris/` (Web Station alias on ports 80 and 443, not DSM's 5000/5001) through DSM's own nginx and certificate. The owner may allow plain `http://<nas>/synlibris/` at home to avoid the warning for DSM's self-signed certificate (WEB-010); the DSM menu icon opens the HTTP address and the page switches to HTTPS unless that is allowed. Web Station is installed first if it is missing.
- The phone app's port and the shared-list port are **not** created by the package: the owner adds two reverse-proxy rules in Control Panel → Login Portal → Advanced, so nothing is exposed until the owner decides ([user documentation](../docs/user/install.md)).
- DSM 7.2 has no trust-level setting for third-party packages: Package Center shows a warning that the owner accepts once per install or upgrade.

CI (`.github/workflows/ci.yml`) builds both architectures on every push and keeps the `.spk` files as build artifacts; releases attach them ([release guide](../docs/development/release.md)).

## DSM-specific considerations

| Topic | Recommendation |
|---|---|
| DSM versions | Target **DSM 7.2 and 7.3**, `os_min_ver` 7.2. Re-check the developer guide for 7.3 changes in M0 (the guide read for this document is the 7.2.2 edition). |
| CPU architectures | **x86_64**, tested on a **DS220+** (Intel Celeron J4025, 2 GB RAM). **armv8** (64-bit ARM) is built from the same code and marked experimental until someone runs it on ARM hardware; the pure-Go engine needs no per-architecture libraries, but text recognition speed there is not measured. 32-bit `armv7` is not built. |
| Privileges | Run as the `package` user (DSM 7 requirement). Ask only for the resources needed: `data-share` (one shared folder) and `webservice` (the `/synlibris` alias). No root, no `run-as: system`. |
| Ports | Listen on `127.0.0.1` only: 8787 app API, 8788 shared lists, 8789 web UI and owner API ([ADR 0003](adr/0003-three-local-listeners.md)). The **app has its own dedicated HTTPS port** (decided 5 December 2026; for example 9443, chosen by the owner): a DSM reverse proxy rule on that port, with DSM's certificate, forwards to the API listener and nowhere else, so DSM's own ports 5000/5001 and its login never have to be reachable from outside. The owner's web UI is opened only from the home network, through the `/synlibris` alias on 443; it refuses clients from outside. Shared lists use a second listener on `127.0.0.1:8788` (share routes only); for shared lists the owner creates a second DSM reverse proxy rule on a **dedicated HTTPS port** (for example 9444) pointing to it, enters that port in Settings → Connection and switches shared lists on. Network setup beyond the NAS (routers) is outside SynLibris ([Security and privacy](15-security-and-privacy.md)). |
| Memory | Tens of MB normally; about 180 MB at peak while the text recognition models are loaded (on the first photo, unloaded after 10 minutes idle; soft heap limit 160 MiB). Many NAS models have 1–2 GB. |
| Disk | Database and covers in the `synlibris` shared folder (on the user's chosen volume), never on the system partition. Covers: about 100–200 KB each, so 5,000 items ≈ 1 GB including photos. |
| glibc and cgo | Everything is pure Go, OCR included ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)), so the binary does not depend on DSM's glibc. |
| Upgrades | `preupgrade` checked copy; numbered, forward-only migrations at start; refuse to start against a newer schema (protects against downgrades). |
| Hibernation, UPS shutdowns | SQLite WAL + `synchronous=NORMAL` survives power loss up to the last commit; the daily checked copy (`integrity_check`) notices any damage. Background jobs avoid waking disks needlessly: no polling, and covers/OCR run only when work is queued. |
| Updates | The SPKs are published on GitHub releases and installed with Package Center → Manual install; the library and its owner are kept. A package source for update notifications may follow. |
| Logs and support | `synlibrisd.log` in the package's `var` folder (no personal data); the health status in the web UI; debug mode keeps recognition photos for a while when the owner turns it on. |

## OCR packaging on DSM

- The OCR engine is part of the Go binary ([ADR 0004](adr/0004-pure-go-ocr-runtime.md)). The PaddleOCR models are fetched at build time by `ocr/fetch-models.sh` (pinned revisions, SHA-256 checked) and shipped in the SPK's `models/` folder (SPK about 19 MB). There are no Python or system dependencies. How to move to newer models: [release guide](../docs/development/release.md#updating-the-text-recognition-models).
- Memory: models are loaded on the first photo and unloaded after 10 minutes idle; peak about 180 MB.
- Text recognition runs inside the request, one photo at a time; the app waits up to 60 s for it. About 3 s per photo on 4 desktop cores; on a DS220+ (no AVX) it is expected to take noticeably longer and has not been measured yet.

## Android distribution

An APK signed with the project's release key on GitHub releases (installable directly or through Obtainium); F-Droid later, Google Play optional. The app will be published under the MIT licence ([Repository layout and delivery plan](17-repository-and-delivery-plan.md)). No Google Play services are required.

---
[Index](README.md) · [← C4 level 4: data model, storage, search and API](13-c4-l4-code-data-model-and-api.md) · [Security and privacy →](15-security-and-privacy.md)
