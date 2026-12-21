#!/bin/sh
# Builds dist/synlibris-<version>-<arch>.spk for DSM 7.2 or newer.
# Usage: spk/build.sh [arch] [version]
#   arch     x86_64 (default; DS220+ and other Intel/AMD models) or armv8
#            (64-bit ARM models; experimental, not yet tested on ARM hardware)
#   version  DSM format feature-build; default: the VERSION and BUILD files,
#            e.g. 1.0.0-121. BUILD goes up by one for every build that is
#            installed anywhere (scripts/next-build.sh), so DSM always sees a
#            newer package, whatever happens to the git history. The same
#            commit always builds the same bytes.
# SYNLIBRIS_TEST_BUILD=yes makes a test build with the owner's debug mode
# (NFR-200); release builds have none.
# Needs Go, and Node 22 unless backend/internal/web/dist is already built.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ARCH=${1:-x86_64}
VERSION=${2:-$(cat "$ROOT/VERSION")-$(cat "$ROOT/BUILD")}
case "$ARCH" in
x86_64) GOARCH=amd64; export GOAMD64=v1 ;;
armv8) GOARCH=arm64 ;;
*) echo "unknown arch $ARCH (x86_64 or armv8)" >&2; exit 2 ;;
esac
OUT="$ROOT/dist"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

if [ ! -f "$ROOT/backend/internal/web/dist/index.html" ]; then
	(cd "$ROOT/web" && npm ci && npm run build)
fi

mkdir -p "$WORK/pkg/bin" "$WORK/pkg/share" "$WORK/spk" "$OUT"
(cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=$GOARCH go build -trimpath \
	-ldflags "-s -w -X github.com/jkijewski/synlibris/backend/internal/app.Version=$VERSION -X github.com/jkijewski/synlibris/backend/internal/app.TestBuild=${SYNLIBRIS_TEST_BUILD:-}" \
	-o "$WORK/pkg/bin/synlibrisd" ./cmd/synlibrisd)
# never ship a server built with an older Go than go.mod's toolchain line:
# older releases have known vulnerabilities in the standard library
want=$(sed -n 's/^toolchain //p' "$ROOT/backend/go.mod")
got=$(go version "$WORK/pkg/bin/synlibrisd" | awk '{print $2}')
if [ -n "$want" ] && [ "$(printf '%s\n%s\n' "$want" "$got" | sort -V | head -1)" != "$want" ]; then
	echo "built with $got, but backend/go.mod asks for $want or newer (GOTOOLCHAIN=local?)" >&2
	exit 1
fi
cp "$ROOT/spk/share/"* "$WORK/pkg/share/"
cp "$ROOT/LICENSE" "$WORK/pkg/share/LICENSE"
cp "$ROOT/THIRD_PARTY_LICENSES.md" "$ROOT/THIRD_PARTY_NOTICES.txt" "$WORK/pkg/share/"
cp -r "$ROOT/spk/ui" "$WORK/pkg/ui"
# OCR models (ADD-070/080): fetched pinned and checksummed, kept out of git
"$ROOT/ocr/fetch-models.sh" "$ROOT/ocr/models" >/dev/null
mkdir -p "$WORK/pkg/models"
cp -r "$ROOT/ocr/models/"* "$WORK/pkg/models/"

# reproducible archives: fixed owner, order and times
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git -C "$ROOT" log -1 --format=%ct 2>/dev/null || date +%s)}
TAR="tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@$SOURCE_DATE_EPOCH"
# DSM looks entries up by bare name (INFO, not ./INFO), so archive names without a ./ prefix
(cd "$WORK/pkg" && $TAR -cf - -- *) | gzip -n > "$WORK/spk/package.tgz"

sed "s/@VERSION@/$VERSION/; s/@ARCH@/$ARCH/" "$ROOT/spk/INFO.in" > "$WORK/spk/INFO"
{
	echo "checksum=\"$(md5sum "$WORK/spk/package.tgz" | cut -d' ' -f1)\""
	echo "extractsize=\"$(du -sk "$WORK/pkg" | cut -f1)\""
	echo "create_time=\"$(date -u -d "@$SOURCE_DATE_EPOCH" +%Y%m%d-%H:%M:%S)\""
} >> "$WORK/spk/INFO"
cp -r "$ROOT/spk/conf" "$ROOT/spk/scripts" "$ROOT/spk/WIZARD_UIFILES" "$WORK/spk/"
cp "$ROOT/spk/PACKAGE_ICON.PNG" "$ROOT/spk/PACKAGE_ICON_256.PNG" "$ROOT/LICENSE" "$WORK/spk/"
chmod 755 "$WORK/spk/scripts/"*

SPK="$OUT/synlibris-$VERSION-$ARCH.spk"
(cd "$WORK/spk" && $TAR -cf "$SPK" -- *)
echo "$SPK"
