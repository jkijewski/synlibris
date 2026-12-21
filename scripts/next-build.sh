#!/bin/sh
# Raises the build number in BUILD by one and prints the new full version.
# Run it once for every build that will be installed anywhere (NAS, phone,
# release), then commit BUILD with the change: DSM and Android only install a
# build that is newer than the one they have.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
b=$(($(cat "$ROOT/BUILD") + 1))
echo "$b" > "$ROOT/BUILD"
echo "$(cat "$ROOT/VERSION")-$b"
