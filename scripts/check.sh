#!/bin/sh
# Runs the same checks as CI (.github/workflows/ci.yml) on this computer,
# before every delivery: Go formatting, vet, tests with the race detector
# (text recognition included), staticcheck, govulncheck, the web build and
# the privacy checks. Nothing here calls a catalogue.
# Usage: scripts/check.sh [--no-web]    (run from anywhere)
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
. "$ROOT/scripts/check-tools.sh"
export GOTELEMETRY=off GOFLAGS=-mod=readonly DO_NOT_TRACK=1

step() { printf '\n== %s\n' "$*"; }

step "OCR models (pinned, checked by SHA-256; downloaded once)"
"$ROOT/ocr/fetch-models.sh" >/dev/null

if [ "${1:-}" != "--no-web" ]; then
	step "web UI: install, type check, component tests, build"
	cd "$ROOT/web"
	npm ci --no-audit --no-fund --silent
	npm run check
	npm test
	npm run build >/dev/null
fi

cd "$ROOT/backend"
step "gofmt"
out=$(gofmt -l .)
if [ -n "$out" ]; then echo "$out"; echo "FAIL: run gofmt -w"; exit 1; fi
step "go vet"
go vet ./...
step "go test -race"
go test -race -count=1 ./...
step "staticcheck $STATICCHECK_VERSION"
go run "honnef.co/go/tools/cmd/staticcheck@$STATICCHECK_VERSION" ./...
step "govulncheck $GOVULNCHECK_VERSION"
go run "golang.org/x/vuln/cmd/govulncheck@$GOVULNCHECK_VERSION" ./...

cd "$ROOT"
step "privacy checks (manifest checks need an Android release build)"
scripts/check-privacy.sh
printf '\nAll checks passed.\n'
