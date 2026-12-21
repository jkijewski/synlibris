#!/bin/sh
# Makes the README and user-guide pictures from a made-up demo library:
# draws the covers, starts a throwaway server, seeds it and takes the web UI
# screenshots, then renders the real phone screens with Robolectric
# (android ScreenshotsTest) against the same server. Never touches a real library.
# Needs Go, Node 22 (web/node_modules), Python 3 with Pillow and Chrome.
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
TMP=$(mktemp -d)
trap 'kill $PID 2>/dev/null || true; rm -rf "$TMP"' EXIT
python3 "$ROOT/scripts/screenshots/covers.py" "$ROOT/scripts/screenshots/demo.json" "$TMP/covers"
(cd "$ROOT/web" && npm run build >/dev/null)
(cd "$ROOT/backend" && go build -ldflags "-X github.com/jkijewski/synlibris/backend/internal/app.Version=$(cat "$ROOT/VERSION")" -o "$TMP/synlibrisd" ./cmd/synlibrisd)
printf 'correct horse\n' | "$TMP/synlibrisd" set-owner --name Ada --data "$TMP/d" --var "$TMP/v" >/dev/null
"$TMP/synlibrisd" backup --reason daily --data "$TMP/d" --var "$TMP/v" >/dev/null 2>&1 # today's copy for Hyper Backup
"$TMP/synlibrisd" serve --data "$TMP/d" --var "$TMP/v" --app 127.0.0.1:18787 --web 127.0.0.1:18789 --share 127.0.0.1:18788 >"$TMP/log" 2>&1 &
PID=$!
sleep 2
mkdir -p "$ROOT/docs/images"
(cd "$ROOT/web" && BASE=http://127.0.0.1:18789/synlibris/ APP_BASE=http://127.0.0.1:18787/ TOKEN_FILE="$TMP/token" \
	COVERS="$TMP/covers" OUT="$ROOT/docs/images" node e2e/screenshots.mjs)
# phone screens: the real Compose screens on Robolectric, talking to the same server
(cd "$ROOT/android" && ./gradlew -q testDebugUnitTest --tests '*ScreenshotsTest*' \
	-Pscreenshots.nas=http://127.0.0.1:18787 -Pscreenshots.token="$(cat "$TMP/token")" -Pscreenshots.out="$ROOT/docs/images")
python3 "$ROOT/scripts/screenshots/phones.py" "$ROOT/docs/images"
python3 "$ROOT/scripts/screenshots/banner.py" "$TMP/covers" "$ROOT/spk/ui/images/synlibris_256.png" "$ROOT/docs/images/banner.png"
