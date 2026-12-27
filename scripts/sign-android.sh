#!/bin/bash
set -euo pipefail
umask 077
: "${APK_P12_BASE64:?missing APK keystore}" "${MYGO_ANDROID_KEYSTORE_PASSWORD:?}"
ANDROID_STORE="$(mktemp "$RUNNER_TEMP/desk.XXXXXXXX.p12")"
export ANDROID_STORE
trap 'rm -f "$ANDROID_STORE"' EXIT
printf '%s' "$APK_P12_BASE64" | base64 -d > "$ANDROID_STORE"
unset APK_P12_BASE64
python3 scripts/build.py android
