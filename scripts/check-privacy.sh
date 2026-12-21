#!/bin/sh
# Privacy and isolation checks (NFR-010, APP-040, APP-050, APP-060). Run from the repository root.
set -u
fail=0
bad() { echo "FAIL: $*"; fail=1; }

# 1. No tracking or vendor SDKs in any dependency list.
TRACKERS='firebase|crashlytics|com\.google\.android\.gms|play-services|google-analytics|mlkit|com\.google\.mlkit|sentry|bugsnag|appcenter|amplitude|mixpanel|segment|datadog|newrelic|posthog|applicationinsights'
for f in backend/go.mod backend/go.sum android/app/build.gradle.kts android/build.gradle.kts web/package.json web/package-lock.json; do
	[ -f "$f" ] && grep -Ei "$TRACKERS" "$f" && bad "tracking SDK referenced in $f"
done

# 2. APP-040: no intents to other apps, no share sheet, no clipboard in the app's code.
SRC=android/app/src/main
# The one exception is the user-tapped Copy of prepared texts (LEND-090), in ui/CopyText.kt only.
COPY=pl/synlibris/app/ui/CopyText.kt
if grep -rnE 'Intent\(|Intent\.ACTION_|ACTION_SEND|createChooser|ClipboardManager|setPrimaryClip|LocalClipboard|startActivity\(' "$SRC/java" | grep -v "$COPY:"; then
	bad "intent to another app or clipboard use in the Android app (APP-040)"
fi
if grep -nE 'Intent|startActivity|createChooser' "$SRC/java/$COPY"; then
	bad "$COPY may only copy text"
fi

# 3. APP-050: the merged manifest asks only for CAMERA and INTERNET; only the launcher is exported.
M=android/app/build/intermediates/merged_manifest/release/processReleaseMainManifest/AndroidManifest.xml
if [ -f "$M" ]; then
	perms=$(grep -o 'uses-permission android:name="[^"]*"' "$M" | sed 's/.*name="//;s/"//' | sort | tr '\n' ' ')
	[ "$perms" = "android.permission.CAMERA android.permission.INTERNET " ] || bad "unexpected permissions: $perms"
	n=$(grep -c 'android:exported="true"' "$M")
	[ "$n" -le 1 ] || bad "$n exported components (only the launcher may be)"
	grep -q 'android:allowBackup="false"' "$M" || bad "allowBackup is not false"
	grep -q 'android:usesCleartextTraffic="false"' "$M" || bad "cleartext traffic allowed"
else
	echo "note: merged manifest not built, skipped manifest checks"
fi

# 4. NFR-010: the web UI loads nothing from other hosts.
if grep -rnE 'https?://[a-z0-9]' web/src web/index.html | grep -vE 'https://library\.example\.com'; then
	bad "external URL in the web UI"
fi

[ $fail -eq 0 ] && echo "privacy checks passed"
exit $fail
