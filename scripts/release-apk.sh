#!/bin/sh
# Builds the release APK on the maintainer's computer, signs it with the
# release key (which never leaves that computer), checks the signature and
# writes dist/synlibris-<VERSION>-<BUILD>.apk with its SHA-256.
# Usage: scripts/release-apk.sh [--upload]
#   --upload  also attaches the APK and the updated SHA256SUMS to the draft
#             GitHub release v<VERSION> (needs the gh command, signed in)
# The key comes from android/keystore.properties or the SYNLIBRIS_KEYSTORE*
# environment variables (docs/development/release.md). Needs a JDK and the
# Android SDK (ANDROID_HOME, or sdk.dir in android/local.properties).
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
V=$(cat "$ROOT/VERSION")-$(cat "$ROOT/BUILD")
if [ -n "$(git -C "$ROOT" status --porcelain --untracked-files=no)" ]; then
	echo "Commit or stash your changes first: a release is built from a commit." >&2
	exit 1
fi
if [ ! -f "$ROOT/android/keystore.properties" ] && [ -z "${SYNLIBRIS_KEYSTORE:-}" ]; then
	echo "No release key: create android/keystore.properties or set SYNLIBRIS_KEYSTORE (docs/development/release.md)." >&2
	exit 1
fi
(cd "$ROOT/android" && ./gradlew --no-daemon -q clean assembleRelease)
APK="$ROOT/android/app/build/outputs/apk/release/app-release.apk"
[ -f "$APK" ] || { echo "No signed APK was built: check the key settings." >&2; exit 1; }

SDK=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$(sed -n 's/^sdk.dir=//p' "$ROOT/android/local.properties" 2>/dev/null)}}
SIGNER=$(ls -d "$SDK"/build-tools/*/apksigner 2>/dev/null | sort -V | tail -1)
[ -n "$SIGNER" ] || { echo "apksigner not found in $SDK/build-tools" >&2; exit 1; }
"$SIGNER" verify --min-sdk-version 26 "$APK"
CERT=$("$SIGNER" verify --print-certs "$APK" | sed -n 's/.*certificate SHA-256 digest: //p' | head -1)

mkdir -p "$ROOT/dist"
OUT="$ROOT/dist/synlibris-$V.apk"
cp "$APK" "$OUT"
(cd "$ROOT/dist" && { grep -v " synlibris-$V.apk\$" SHA256SUMS 2>/dev/null || true; sha256sum "synlibris-$V.apk"; } > SHA256SUMS.new && mv SHA256SUMS.new SHA256SUMS)
echo "$OUT"
echo "signing certificate SHA-256: $CERT"

if [ "${1:-}" = "--upload" ]; then
	TAG=v$(cat "$ROOT/VERSION")
	gh release download "$TAG" --pattern SHA256SUMS --output - --clobber > "$ROOT/dist/SHA256SUMS.release"
	(cd "$ROOT/dist" && { grep -v '\.apk$' SHA256SUMS.release; sha256sum "synlibris-$V.apk"; } > SHA256SUMS && rm SHA256SUMS.release)
	gh release upload "$TAG" "$OUT" "$ROOT/dist/SHA256SUMS" --clobber
	echo "attached to the draft release $TAG: check it on GitHub, then publish it there"
fi
