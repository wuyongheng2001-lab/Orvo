# Runs as the guest workspace user through the authenticated maintenance path.
# Node.js, Python, curl and archive tools belong to the base environment.
if [[ ${cli_action:-install} == update ]]; then
  if [[ "$(command -v "$cli_command" || :)" != "$HOME/.local/bin/$cli_command" ]]; then
    echo '此 CLI 由环境外的安装方式管理，请在原安装位置更新。' >&2
    exit 1
  fi
elif command -v "$cli_command" >/dev/null 2>&1; then
  if current_version=$(timeout 15 env DISABLE_AUTOUPDATER=1 NO_COLOR=1 CI=1 "$cli_command" --version 2>/dev/null) && [ -n "$current_version" ]; then
    printf '%s is already installed: %s\n' "$cli_name" "$current_version"
    exit 0
  fi
fi
case "$(uname -s)/$(uname -m)" in
  Linux/x86_64|Linux/aarch64|Linux/amd64|Linux/arm64) ;;
  *) echo 'CLI installation requires an x64 or ARM64 Linux environment.' >&2; exit 1 ;;
esac
mkdir -p "$HOME/.local/bin" "$HOME/.cache/orvo-cli"
install_codex_candidate() (
  # npm can succeed while omitting an unavailable platform dependency.
  # Give each candidate its own prefix so npm never reconciles the live package.
  local root="$HOME/.local/share/orvo-cli/codex"
  local entry="$HOME/.local/bin/codex"
  local candidate version work
  mkdir -p -m 0700 -- "$root"
  work=$(mktemp -d "$root/install.XXXXXX")
  candidate="$work/bin/codex"
  # After the entry points at the candidate, it owns that prefix even if the
  # installer is interrupted immediately after publication.
  trap 'if [[ "$(readlink -- "$entry" || :)" != "$candidate" ]]; then rm -rf -- "$work"; fi' EXIT
  if ! npm install --global --prefix "$work" --registry=https://registry.npmjs.org/ \
      --include=optional --prefer-online --no-audit --no-fund "$cli_package@latest" </dev/null ||
      ! version=$(timeout 15 env DISABLE_AUTOUPDATER=1 NO_COLOR=1 CI=1 "$candidate" --version </dev/null) ||
      [[ -z ${version//[[:space:]]/} ]]; then
    echo 'Codex CLI 新版未通过启动验证，现有入口未改动。' >&2
    return 1
  fi
  # Replace the command in one step. The old prefix stays available to running
  # processes and is never moved out of the way during validation.
  python3 -I - "$candidate" "$entry" <<'ORVO_PUBLISH_CODEX' || return
import os
from pathlib import Path
import sys
import tempfile

candidate, entry = map(Path, sys.argv[1:])
with tempfile.TemporaryDirectory(prefix=".codex-", dir=entry.parent) as directory:
    link = Path(directory) / entry.name
    link.symlink_to(candidate)
    os.replace(link, entry)
ORVO_PUBLISH_CODEX
  printf '%s installed: %s\n' "$cli_name" "$version"
)
if [[ "$cli_package" == '@openai/codex' ]]; then
  install_codex_candidate
  exit
fi

if [ -n "$cli_package" ]; then
  if ! command -v npm >/dev/null || ! command -v node >/dev/null; then
    echo '缺少 Node.js 运行组件，请先修复基础环境，再重试安装 CLI。' >&2
    exit 1
  fi
  npm install --global --prefix "$HOME/.local" --registry=https://registry.npmjs.org/ --no-audit --no-fund "$cli_package@latest" </dev/null
else
  # Keep the download on failure for diagnostics. No installer is piped into
  # a privileged shell and no desktop session or product sign-in is launched.
  cli_work=$(mktemp -d "$HOME/.cache/orvo-cli/install.XXXXXX")
  curl --fail --location --proto '=https' --proto-redir '=https' --tlsv1.2 \
    --retry 3 --connect-timeout 20 --speed-limit 1024 --speed-time 60 \
    --output "$cli_work/install.sh" "$cli_installer" </dev/null
  # Some vendor installers skip an existing binary even when it is broken.
  # Preserve that executable before retrying, without touching sign-in data.
  cli_entry="$HOME/.local/bin/$cli_command"
  cli_alias="$HOME/.local/bin/agent"
  cli_success=
  restore_alias=
  restore_cli_entry() {
    if [[ -z $cli_success && ( -e $cli_work/previous-cli || -L $cli_work/previous-cli ) ]]; then
      mv -Tf -- "$cli_work/previous-cli" "$cli_entry"
    fi
    if [[ -e $cli_work/previous-alias || -L $cli_work/previous-alias ]]; then
      if [[ -z $cli_success || -n $restore_alias ]]; then mv -Tf -- "$cli_work/previous-alias" "$cli_alias"; fi
    fi
  }
  trap restore_cli_entry EXIT
  if [[ $cli_command == cursor-agent && ( -e $cli_alias || -L $cli_alias ) ]]; then
    alias_target=$(readlink -f -- "$cli_alias" || :)
    cli_target=$(readlink -f -- "$cli_entry" || :)
    if [[ ! -L $cli_alias || $alias_target != "$cli_target" ]]; then
      restore_alias=1
    fi
    mv -- "$cli_alias" "$cli_work/previous-alias"
  fi
  if [[ -e $cli_entry || -L $cli_entry ]]; then
    mv -- "$cli_entry" "$cli_work/previous-cli"
  fi
  if [ "$cli_command" = grok ]; then
    # Grok's unified installer also publishes 'agent' and, when free,
    # 'cursor-agent'. Stage those shell aliases in a private HOME and publish
    # only Grok. Keep its own data in the user's normal ~/.grok directory.
    cli_home=$HOME
    mkdir -p "$cli_work/home"
    HOME="$cli_work/home" XDG_CONFIG_HOME="$cli_work/home/.config" CURSOR_CONFIG_DIR="$cli_work/home/.cursor" \
      GROK_HOME="$cli_home/.grok" bash "$cli_work/install.sh" </dev/null
    test -x "$cli_home/.grok/bin/grok" || { echo 'Grok installer did not provide its executable.' >&2; exit 1; }
    ln -s "$cli_home/.grok/bin/grok" "$cli_home/.local/bin/grok"
  else
    bash "$cli_work/install.sh" </dev/null
  fi
fi
hash -r
if ! command -v "$cli_command" >/dev/null 2>&1; then
  echo "Installation did not provide $cli_command." >&2
  exit 1
fi
cli_version=$(timeout 15 env DISABLE_AUTOUPDATER=1 NO_COLOR=1 CI=1 "$cli_command" --version)
if [ -z "$cli_version" ]; then
  echo 'CLI version verification returned no output.' >&2
  exit 1
fi
cli_success=1
printf '%s installed: %s\n' "$cli_name" "$cli_version"
