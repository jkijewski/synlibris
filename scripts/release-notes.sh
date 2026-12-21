#!/bin/sh
# Prints the CHANGELOG.md section of one version, for the GitHub release, and
# the lines every release carries (checksums, provenance, the APK's key).
# Usage: scripts/release-notes.sh 1.0.0
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
V=$1
awk -v v="$V" '
	index($0, "## [" v "]") == 1 { on = 1; next }
	on && /^## \[/ { exit }
	on { print }
' "$ROOT/CHANGELOG.md" | sed '/./,$!d'
cat <<NOTES

---

**Which file?** \`synlibris-$V-*-x86_64.spk\` for Intel and AMD Synology models (for example DS220+, DS920+), \`synlibris-$V-*-armv8.spk\` for 64-bit ARM models (**experimental and completely untested**: the maintainer has no ARM Synology), and \`synlibris-$V-*.apk\` for Android 8.0 or newer. Installation: [user guide](https://github.com/jkijewski/synlibris/blob/v$V/docs/user/install.md).

**Checking the download.** \`sha256sum -c SHA256SUMS\`. The packages were built by GitHub Actions from this tag: \`gh attestation verify <file> --repo jkijewski/synlibris\`. The APK is signed with the SynLibris release key; its certificate's SHA-256 is in [docs/development/release.md](https://github.com/jkijewski/synlibris/blob/v$V/docs/development/release.md#release-signing-key).
NOTES
