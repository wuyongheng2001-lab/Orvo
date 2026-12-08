# Runs as the guest workspace user through the authenticated maintenance path.
# Node.js, Python, curl and archive tools belong to the base environment.
if command -v "$cli_command" >/dev/null 2>&1; then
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
  if [ -e "$HOME/.local/bin/$cli_command" ] || [ -L "$HOME/.local/bin/$cli_command" ]; then
    mv "$HOME/.local/bin/$cli_command" "$cli_work/previous-cli"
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
printf '%s installed: %s\n' "$cli_name" "$cli_version"
