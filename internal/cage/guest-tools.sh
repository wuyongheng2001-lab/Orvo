# shellcheck shell=bash
# Functions are shared by first installation and an explicit in-place upgrade.
# Each invocation owns its staging files and leaves caller traps unchanged.
# Keep only version-shaped tokens; first-run notices can precede --version.
# Read all output so pipefail cannot turn an early reader exit into SIGPIPE.
cage_tool_version() {
  awk '{ for (i=1; i<=NF; i++) if ($i ~ /^v?[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$/ && !found) { print $i; found=1 } }'
}

# Both desktop installers use APT's own partial cache and signature checks.
# Index refreshes keep the maintenance channel's shorter timeout. Only package
# transfers need longer to recover from a stalled read.
cage_desktop_apt() {
  local status archives='' options=(-o DPkg::Lock::Timeout=60)
  if [[ $1 == install ]]; then
    options+=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30)
  fi
  if sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-get "${options[@]}" "$@" </dev/null; then
    return 0
  else
    status=$?
  fi
  if [[ $1 == install ]]; then
    eval "$(APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-config shell archives Dir::Cache::archives/d 2>/dev/null || :)"
    if [[ -n $archives ]]; then
      sudo find "${archives%/}/partial" -maxdepth 1 -type f -name '*.deb' -exec wc -c {} \; 2>/dev/null |
        awk '{ total += $1 } END { if (total > 0) printf "APT_PARTIAL bytes=%.0f\n", total }' >&2 || :
    fi
  fi
  printf 'APT_FAILED exit=%s command=apt-get %s\n' "$status" "$*" >&2
  return "$status"
}

# The caller holds the checksum directory lock. Partial files survive a failed
# attempt; only a complete checksum-verified artifact is eligible for install.
cage_download_tool() (
  set -euo pipefail
  local upstream="$1" checksum="$2" artifact="$3" hash="${4:-sha256sum}" mirror="${5:-}"
  local attempts="${6:-4}" attempt status http url part host
  if [ -f "$artifact" ]; then
    if printf '%s  %s\n' "$checksum" "$artifact" | "$hash" --check --status; then return 0; fi
    rm -f "$artifact"
  fi
  for ((attempt=1; attempt<=attempts; attempt++)); do
    url="$upstream"
    part="$artifact.part"
    # Keep each source's partial separate so a failed mirror can return to the
    # official source's saved offset, even when it stopped after receiving data.
    if [ "$attempt" = 2 ] && [ -n "$mirror" ]; then
      url="$mirror"
      part="$artifact.mirror.part"
    fi
    host="${url#https://}"
    printf 'Downloading %s from %s (attempt %s/%s; resume from %s bytes).\n' "${artifact##*/}" "${host%%/*}" "$attempt" "$attempts" "$(if [ -f "$part" ]; then wc -c < "$part"; else echo 0; fi)"
    if http="$(cage_curl_download "$part" --proto '=https' --proto-redir '=https' --tlsv1.2 --fail --location \
      --connect-timeout 15 \
      --continue-at - --write-out '%{http_code}' "$url" -o "$part" </dev/null)"; then
      status=0
    else
      status=$?
    fi
    # A previous attempt can have received the whole body before cancellation.
    if [ "$status" = 0 ] || [ "$http" = 416 ]; then
      if printf '%s  %s\n' "$checksum" "$part" | "$hash" --check --status; then
        mv -f "$part" "$artifact" || return 1
        rm -rf "$artifact.part.ranges" "$artifact.mirror.part.ranges"
        rm -f "$artifact.part" "$artifact.mirror.part"
        return 0
      fi
      rm -f "$part"
      rm -rf "$part.ranges"
      if [ "$url" != "$upstream" ]; then
        echo 'Mirror checksum mismatch; retrying from the official source.' >&2
        continue
      fi
      echo 'Tool checksum mismatch; installation refused. Retry downloads a fresh copy.' >&2
      return 1
    fi
    if [ "$url" != "$upstream" ]; then
      if [ "$http" = 404 ]; then
        echo 'This version is missing on the mirror; trying the official source.' >&2
      else
        echo 'Mirror download interrupted; trying the official source.' >&2
      fi
      continue
    fi
    if [ "$attempt" = 1 ] && [ -n "$mirror" ]; then
      echo 'Official download unavailable; trying the fallback mirror.' >&2
      continue
    fi
    case "$status" in
      33|36) rm -f "$artifact.part" ;; # Server cannot resume: next attempt starts at zero.
      5|6|7|18|28|35|52|55|56|92) ;; # Connection, partial body, TLS EOF or timeout.
      22) case "$http" in 408|429|500|502|503|504) ;; *) return "$status" ;; esac ;;
      *) return "$status" ;;
    esac
    if [ "$attempt" != "$attempts" ]; then sleep "$attempt"; fi
  done
  echo 'Download interrupted; partial data is saved. Retry setup to continue.' >&2
  return "$status"
)

cage_install_mise() (
  set -euo pipefail
  local wanted="$1" arch="$2" release_url="$3" release_sum="$4" cache="$5"
  local archive="$cache/mise.tar.gz" member=mise/bin/mise npm_arch=x64
  local npm_sum="$CAGE_MISE_NPM_AMD64_SHA256" npm_url npm_archive stage
  if [ "$arch" = arm64 ]; then
    npm_arch=arm64
    npm_sum="$CAGE_MISE_NPM_ARM64_SHA256"
  fi
  # The GitHub release is preferred. The independently pinned npm archive is
  # a fallback, including when the official connection cannot make progress.
  if ! cage_download_tool "$release_url" "$release_sum" "$archive" sha256sum '' 1; then
    npm_url="https://cdn.npmmirror.com/packages/%40jdxcode/mise-linux-$npm_arch/$wanted/mise-linux-$npm_arch-$wanted.tgz"
    npm_archive="$cache/$npm_sum/mise.tar.gz"
    mkdir -p "${npm_archive%/*}"
    if cage_download_tool "$npm_url" "$npm_sum" "$npm_archive" sha256sum '' 1; then
      archive="$npm_archive"
      member=package/bin/mise
    else
      echo 'mise mirror unavailable or failed verification; retrying the official release.' >&2
    fi
  fi
  if [ "$member" = mise/bin/mise ] && [ ! -f "$archive" ]; then
    cage_download_tool "$release_url" "$release_sum" "$archive" || return $?
  fi
  if [ "${CAGE_SETUP_PROGRESS:-}" = 1 ]; then echo 'Installing mise...'; fi
  mkdir -p "$HOME/.local/bin"
  stage="$(mktemp "$HOME/.local/bin/.mise-new-XXXXXX")"
  trap 'rm -f "$stage"' EXIT
  tar -xOzf "$archive" "$member" >"$stage" || return $?
  chmod 0755 "$stage" || return $?
  mv -f "$stage" "$HOME/.local/bin/mise"
)

cage_install_tool() (
 set -euo pipefail
 cage_install_tool_package "$@"
)

cage_install_tool_package() {
  local tool="$1" arch current='' wanted url checksum artifact mirror=''
  arch="$(dpkg --print-architecture)"
  case "$arch" in arm64|amd64) ;; *) echo 'Cage tool packages support arm64 and amd64.' >&2; exit 1 ;; esac
  case "$tool" in
    gh)
      wanted="$CAGE_GH_VERSION"
      if command -v gh >/dev/null; then current="$(gh --version | awk '$1 == "gh" && $2 == "version" { print $3 }' | cage_tool_version)" || current=''; fi
      url="https://github.com/cli/cli/releases/download/v$wanted/gh_${wanted}_linux_${arch}.deb"
      if [ "$arch" = arm64 ]; then checksum="$CAGE_GH_ARM64_SHA256"; else checksum="$CAGE_GH_AMD64_SHA256"; fi
      artifact=gh.deb
      ;;
    code-server)
      wanted="$CAGE_CODE_SERVER_VERSION"
      if command -v code-server >/dev/null; then current="$(code-server --version | cage_tool_version)" || current=''; fi
      url="https://github.com/coder/code-server/releases/download/v$wanted/code-server_${wanted}_${arch}.deb"
      if [ "$arch" = arm64 ]; then checksum="$CAGE_CODE_SERVER_ARM64_SHA256"; else checksum="$CAGE_CODE_SERVER_AMD64_SHA256"; fi
      mirror="https://mirrors.ustc.edu.cn/github-release/coder/code-server/v$wanted/code-server_${wanted}_${arch}.deb"
      artifact=code-server.deb
      ;;
    mise)
      wanted="$CAGE_MISE_VERSION"
      if [ -x "$HOME/.local/bin/mise" ]; then current="$(MISE_DISABLE_UPDATE_WARNING=1 "$HOME/.local/bin/mise" --version | cage_tool_version)" || current=''; fi
      if [ "$arch" = arm64 ]; then checksum="$CAGE_MISE_ARM64_SHA256"; else checksum="$CAGE_MISE_AMD64_SHA256"; fi
      url="https://github.com/jdx/mise/releases/download/v$wanted/mise-v$wanted-linux-$(if [ "$arch" = arm64 ]; then echo arm64; else echo x64; fi).tar.gz"
      artifact=mise.tar.gz
      ;;
    codex)
      wanted="$CAGE_CODEX_VERSION"
      if command -v codex >/dev/null; then current="$(codex --version | cage_tool_version)" || current=''; fi
      ;;
    *) echo 'Unknown Cage tool.' >&2; exit 2 ;;
  esac
  if [ -n "$current" ] && dpkg --compare-versions "${current#v}" ge "$wanted"; then
    printf '%s already meets required version %s.\n' "$tool" "$wanted"
    exit 0
  fi
  if [ "$tool" = codex ]; then
    export npm_config_fetch_retries=3 npm_config_fetch_timeout=120000
    mkdir -p -m 700 "$HOME/.cache/workbench/codex-install"
    exec 8<"$HOME/.cache/workbench/codex-install"
    flock 8
    npm install --registry=https://registry.npmjs.org --prefix "$HOME/.local" --global "@openai/codex@$wanted" </dev/null
    current="$("$HOME/.local/bin/codex" --version | cage_tool_version)" || current=''
    if [ "${current#v}" != "$wanted" ]; then
      printf 'Codex CLI 安装验证失败（预期 %s，实际 %s）。\n' "$wanted" "${current:-未知}" >&2
      exit 1
    fi
    exit 0
  fi
  local cache="$HOME/.cache/tool-downloads/$checksum"
  mkdir -p "$cache"
  # First setup and maintenance can both reach this helper in a Linux guest.
  exec 9>"$cache/lock"
  flock -w 60 9
  if [ "$tool" = mise ]; then
    cage_install_mise "$wanted" "$arch" "$url" "$checksum" "$cache"
    exit $?
  fi
  cage_download_tool "$url" "$checksum" "$cache/$artifact" sha256sum "$mirror"
  if [ "${CAGE_SETUP_PROGRESS:-}" = 1 ]; then printf 'Installing %s...\n' "$tool"; fi
  sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${CAGE_APT_CONFIG:-/dev/null}" apt-get -o Acquire::Retries=3 install -y --no-install-recommends "$cache/$artifact" </dev/null
}
