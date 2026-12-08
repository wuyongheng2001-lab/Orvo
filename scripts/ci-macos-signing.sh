#!/usr/bin/env bash
# Keep signing material in a temporary CI keychain, including on failure.
set +x
set -euo pipefail
cd "$(dirname "$0")/.."

usage() { echo 'Usage: scripts/ci-macos-signing.sh run|cleanup' >&2; }
case "${1:-}" in run|cleanup) ;; *) usage; exit 2 ;; esac
[[ "$(uname -s)" == Darwin && "$(uname -m)" =~ ^(arm64|x86_64)$ ]] || { echo 'An Apple Silicon or Intel Mac is required.' >&2; exit 1; }
[[ "${GITHUB_ACTIONS:-}" == true && -n "${RUNNER_TEMP:-}" && -d "$RUNNER_TEMP" ]] || {
  echo 'This helper is restricted to a GitHub Actions runner.' >&2; exit 1;
}

cleanup() {
  local state="${ORVO_MACOS_SIGNING_STATE:-}" keychain failed=0
  [[ -n "$state" ]] || return 0
  case "$state" in "$RUNNER_TEMP"/orvo-macos-signing.*) ;; *) echo 'Refusing an unexpected signing state directory.' >&2; return 1 ;; esac
  [[ -d "$state" && ! -L "$state" ]] || return 0
  [[ -f "$state/owned-by-orvo-ci" ]] || { echo 'Signing state marker is missing.' >&2; return 1; }
  keychain="$state/signing.keychain-db"
  if [[ -f "$state/original-keychains" ]]; then
    local originals=() entry
    while IFS= read -r entry; do
      [[ -n "$entry" ]] && originals+=("$entry")
    done < "$state/original-keychains"
    if [[ ${#originals[@]} -gt 0 ]]; then
      security list-keychains -d user -s "${originals[@]}" || failed=1
    else
      security list-keychains -d user -s || failed=1
    fi
  fi
  if [[ -f "$keychain" ]]; then security delete-keychain "$keychain" || failed=1; fi
  rm -f "$state/certificate.p12" "$state/notary.p8" "$state/Orvo.provisionprofile"
  # Retain only cleanup state if Security.framework needs the workflow's
  # always() step to retry restoring the search list or deleting the keychain.
  if [[ "$failed" == 0 ]]; then rm -rf "$state"; fi
  return "$failed"
}
if [[ "$1" == cleanup ]]; then cleanup; exit; fi

for required in ORVO_MACOS_P12_BASE64 ORVO_MACOS_P12_PASSWORD ORVO_MACOS_SIGNING_IDENTITY \
  ORVO_MACOS_NOTARY_KEY_BASE64 ORVO_MACOS_NOTARY_KEY_ID ORVO_MACOS_NOTARY_ISSUER_ID; do
  [[ -n "${!required:-}" ]] || { printf 'Missing orvo-release secret: %s\n' "$required" >&2; exit 1; }
done
[[ -n "${GITHUB_ENV:-}" ]] || { echo 'GITHUB_ENV is required for the final cleanup step.' >&2; exit 1; }
umask 077
ORVO_MACOS_SIGNING_STATE="$(mktemp -d "$RUNNER_TEMP/orvo-macos-signing.XXXXXX")"
export ORVO_MACOS_SIGNING_STATE
: > "$ORVO_MACOS_SIGNING_STATE/owned-by-orvo-ci"
finish() {
  local status=$?
  trap - EXIT
  if ! cleanup; then
    echo 'Temporary signing cleanup did not fully complete.' >&2
    [[ "$status" != 0 ]] || status=1
  fi
  exit "$status"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
printf 'ORVO_MACOS_SIGNING_STATE=%s\n' "$ORVO_MACOS_SIGNING_STATE" >> "$GITHUB_ENV"

# Preserve the runner's search list. Never replace its default keychain.
security list-keychains -d user > "$ORVO_MACOS_SIGNING_STATE/original-keychains.raw"
sed -E 's/^[[:space:]]*"(.*)"[[:space:]]*$/\1/' \
  "$ORVO_MACOS_SIGNING_STATE/original-keychains.raw" > "$ORVO_MACOS_SIGNING_STATE/original-keychains"
keychain="$ORVO_MACOS_SIGNING_STATE/signing.keychain-db"
keychain_password="$(openssl rand -hex 32)"
certificate="$ORVO_MACOS_SIGNING_STATE/certificate.p12"
notary_key="$ORVO_MACOS_SIGNING_STATE/notary.p8"
printf '%s' "$ORVO_MACOS_P12_BASE64" | base64 --decode > "$certificate"
printf '%s' "$ORVO_MACOS_NOTARY_KEY_BASE64" | base64 --decode > "$notary_key"
security create-keychain -p "$keychain_password" "$keychain"
security set-keychain-settings -lut 7200 "$keychain"
security unlock-keychain -p "$keychain_password" "$keychain"
security import "$certificate" -P "$ORVO_MACOS_P12_PASSWORD" -t cert -f pkcs12 -k "$keychain" \
  -T /usr/bin/codesign -T /usr/bin/security
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$keychain_password" "$keychain" > /dev/null

original_keychains=()
while IFS= read -r entry; do [[ -n "$entry" ]] && original_keychains+=("$entry"); done \
  < "$ORVO_MACOS_SIGNING_STATE/original-keychains"
if [[ ${#original_keychains[@]} -gt 0 ]]; then
  security list-keychains -d user -s "$keychain" "${original_keychains[@]}"
else
  security list-keychains -d user -s "$keychain"
fi
# Resolve the selected Developer ID certificate inside this keychain only.
# The build receives its fingerprint, so another keychain cannot satisfy it.
identity=''
while IFS= read -r entry; do
  [[ "$entry" == *'"Developer ID Application: '* ]] || continue
  fingerprint="$(printf '%s\n' "$entry" | awk '{ print $2 }')"
  [[ "$fingerprint" =~ ^[[:xdigit:]]{40}$ ]] || continue
  if [[ "$ORVO_MACOS_SIGNING_IDENTITY" == "$fingerprint" || "$entry" == *"\"$ORVO_MACOS_SIGNING_IDENTITY\""* ]]; then
    [[ -z "$identity" ]] || { echo 'More than one Developer ID certificate matches the signing identity.' >&2; exit 1; }
    identity="$fingerprint"
  fi
done < <(security find-identity -v -p codesigning "$keychain")
[[ -n "$identity" ]] || { echo 'The requested Developer ID Application identity is not present in the temporary keychain.' >&2; exit 1; }

export ORVO_SIGNING_IDENTITY="$identity"
export ORVO_NOTARY_PROFILE=Orvo-CI
export ORVO_NOTARY_KEYCHAIN="$keychain"
xcrun notarytool store-credentials "$ORVO_NOTARY_PROFILE" --keychain "$keychain" \
  --key "$notary_key" --key-id "$ORVO_MACOS_NOTARY_KEY_ID" --issuer "$ORVO_MACOS_NOTARY_ISSUER_ID"
unset ORVO_PROVISIONING_PROFILE ORVO_BUILD_OUTPUT
if [[ -n "${ORVO_MACOS_PROVISIONING_PROFILE_BASE64:-}" ]]; then
  export ORVO_PROVISIONING_PROFILE="$ORVO_MACOS_SIGNING_STATE/Orvo.provisionprofile"
  printf '%s' "$ORVO_MACOS_PROVISIONING_PROFILE_BASE64" | base64 --decode > "$ORVO_PROVISIONING_PROFILE"
fi
rm -f "$certificate" "$notary_key"
unset ORVO_MACOS_P12_BASE64 ORVO_MACOS_P12_PASSWORD ORVO_MACOS_SIGNING_IDENTITY \
  ORVO_MACOS_NOTARY_KEY_BASE64 ORVO_MACOS_NOTARY_KEY_ID ORVO_MACOS_NOTARY_ISSUER_ID \
  ORVO_MACOS_PROVISIONING_PROFILE_BASE64 keychain_password

bash scripts/package-macos.sh
version="$(tr -d '\r\n' < VERSION)"
bash scripts/verify-macos-release.sh "$PWD/_output/releases/$version"
