#!/bin/bash
# Only called from the reviewed signed release job on an ephemeral Mac.
set -euo pipefail
umask 077
: "${MAC_P12_BASE64:?missing Developer ID certificate}" "${MAC_P12_PASSWORD:?}" "${MAC_IDENTITY:?}"
: "${NOTARY_KEY_BASE64:?}" "${NOTARY_KEY_ID:?}" "${NOTARY_ISSUER:?}"
dir="$(mktemp -d "$RUNNER_TEMP/desk.XXXXXXXX")"
chain="$dir/desk.keychain-db"
cleanup() {
  security delete-keychain "$chain" >/dev/null 2>&1 || true
  rm -f "$dir/sign.p12" "$dir/notary.p8"
  rmdir "$dir" || true
}
trap cleanup EXIT
password="$(openssl rand -hex 32)"
printf '%s' "$MAC_P12_BASE64" | base64 -D > "$dir/sign.p12"
printf '%s' "$NOTARY_KEY_BASE64" | base64 -D > "$dir/notary.p8"
security create-keychain -p "$password" "$chain"
security unlock-keychain -p "$password" "$chain"
security set-keychain-settings -lut 3600 "$chain"
security list-keychains -d user -s "$chain"
security import "$dir/sign.p12" -k "$chain" -P "$MAC_P12_PASSWORD" -T /usr/bin/codesign
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$chain" >/dev/null
xcrun notarytool store-credentials desk-notary --keychain "$chain" --key "$dir/notary.p8" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER"
unset MAC_P12_BASE64 MAC_P12_PASSWORD NOTARY_KEY_BASE64 NOTARY_KEY_ID NOTARY_ISSUER
rm -f "$dir/sign.p12" "$dir/notary.p8"
MAC_CHAIN="$chain" python3 scripts/build.py macos
