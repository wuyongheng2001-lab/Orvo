package workbench

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/wuyongheng2001-lab/Orvo/internal/orvo"
)

// CLI sources are maintained here, never supplied by HTTP clients or plugins.
// The desktop application and its CLI are independent optional installations.
type agentCLISpec struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Command       string `json:"command"`
	Documentation string `json:"documentation"`
	packageName   string
	installerURL  string
	httpsHosts    []string
}

func builtinAgentCLI(id string) (agentCLISpec, bool) {
	for _, spec := range []agentCLISpec{
		{ID: "codex", Name: "Codex", Command: "codex", Documentation: "https://learn.chatgpt.com/docs/codex/cli", packageName: "@openai/codex"},
		{ID: "opencode", Name: "OpenCode", Command: "opencode", Documentation: "https://opencode.ai/docs/", packageName: "@opencode/cli"},
		{ID: "cursor", Name: "Cursor", Command: "cursor-agent", Documentation: "https://cursor.com/install", installerURL: "https://cursor.com/install", httpsHosts: []string{"cursor.com", "downloads.cursor.com"}},
		{ID: "antigravity", Name: "Antigravity", Command: "agy", Documentation: "https://antigravity.google/docs/getting-started/?tab=cli", installerURL: "https://antigravity.google/cli/install.sh", httpsHosts: []string{"antigravity.google", "antigravity-cli-auto-updater-974169037036.us-central1.run.app", "storage.googleapis.com"}},
		{ID: "claude", Name: "Claude", Command: "claude", Documentation: "https://code.claude.com/docs/en/setup", packageName: "@anthropic-ai/claude-code"},
		{ID: "grok", Name: "Grok", Command: "grok", Documentation: "https://docs.grok.com/build/overview", installerURL: "https://x.ai/cli/unified/install.sh", httpsHosts: []string{"x.ai", "storage.googleapis.com"}},
		{ID: "copilot", Name: "GitHub Copilot", Command: "copilot", Documentation: "https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/install-copilot-cli", packageName: "@github/copilot"},
	} {
		if spec.ID == id {
			return spec, true
		}
	}
	return agentCLISpec{}, false
}

type agentCLIState struct {
	agentCLISpec
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	Managed   bool   `json:"managed"`
	Error     string `json:"error,omitempty"`
}

const agentCLIPath = `export PATH="$HOME/.local/bin:$HOME/.opencode/bin:$PATH"` + "\n"

// Status executes only the fixed --version probe, without auth or installation.
func agentCLIStatusScript(spec agentCLISpec) string {
	return agentCLIPath + "python3 -I - " + shellescape.Quote(spec.Command) + ` <<'ORVO_CLI_STATE'
import json, os, re, shutil, subprocess, sys
command = shutil.which(sys.argv[1])
entry = os.path.join(os.path.expanduser('~'), '.local/bin', sys.argv[1])
state = {'installed': bool(command), 'version': '', 'managed': command == entry}
if command:
    try:
        result = subprocess.run([command, '--version'], capture_output=True, text=True, timeout=5,
            env={**os.environ, 'DISABLE_AUTOUPDATER': '1', 'NO_COLOR': '1', 'CI': '1'})
        text = re.sub(r'\x1b\[[0-9;]*m', '', result.stdout).strip()
        if result.returncode == 0 and text:
            state['version'] = text.splitlines()[0][:200]
        elif sys.argv[1] == 'codex' and 'Missing optional dependency @openai/codex-' in result.stderr:
            state['error'] = 'Codex CLI 缺少 Linux 平台组件，请在 Codex 页面重新安装后重试。'
        else:
            state['error'] = 'CLI 已找到，但版本检测未通过，请重新检测。'
    except (OSError, subprocess.TimeoutExpired, UnicodeError):
        state['error'] = 'CLI 已找到，但版本检测未通过，请重新检测。'
print(json.dumps(state))
ORVO_CLI_STATE
`
}

//go:embed agent-cli-install.sh
var agentCLIInstall string

func agentCLIInstallScript(spec agentCLISpec) string {
	return "set -euo pipefail\n" + agentCLIPath +
		"cli_command=" + shellescape.Quote(spec.Command) + "\n" +
		"cli_name=" + shellescape.Quote(spec.Name) + "\n" +
		"cli_package=" + shellescape.Quote(spec.packageName) + "\n" +
		"cli_installer=" + shellescape.Quote(spec.installerURL) + "\n" + agentCLIInstall
}

func agentCLIRemoveScript(spec agentCLISpec) string {
	return "set -euo pipefail\n" + agentCLIPath +
		"cli_command=" + shellescape.Quote(spec.Command) + "\n" +
		"cli_package=" + shellescape.Quote(spec.packageName) + "\n" + `
entry="$HOME/.local/bin/$cli_command"
[[ "$(command -v "$cli_command" || :)" == "$entry" ]] || {
  echo '此 CLI 由环境外的安装方式管理，请在原安装位置卸载。' >&2; exit 1;
}
target=$(readlink -f -- "$entry")
if [[ -n $cli_package && $target == "$HOME/.local/lib/node_modules/$cli_package/"* ]]; then
  npm uninstall --global --prefix "$HOME/.local" --offline --ignore-scripts --no-audit --no-fund "$cli_package"
else
  mkdir -p -m 0700 "$HOME/.cache/orvo-cli"
  backup=$(mktemp -d "$HOME/.cache/orvo-cli/removed.XXXXXX")
  alias="$HOME/.local/bin/agent"
  if [[ $cli_command == cursor-agent && -L $alias && $(readlink -f -- "$alias") == "$target" ]]; then
    mv -- "$alias" "$backup/agent"
  fi
  mv -- "$entry" "$backup/$cli_command"
  grok_entry="$HOME/.grok/bin/grok"
  if [[ $cli_command == grok && -f $grok_entry && $(readlink -f -- "$grok_entry") == "$target" ]]; then
    mv -- "$grok_entry" "$backup/grok-vendor-entry"
  fi
fi
printf '已卸载 %s。\n' "$cli_command"
`
}

func (s *Server) agentCLI(w http.ResponseWriter, r *http.Request) {
	spec, ok := builtinAgentCLI(r.PathValue("agent"))
	action := r.PathValue("action")
	validAction := r.Method == http.MethodGet && (action == "status" || action == "latest") ||
		r.Method == http.MethodPost && (action == "install" || action == "update" || action == "remove")
	if !ok || !validAction {
		http.NotFound(w, r)
		return
	}
	if !s.accountDesktopsSupported() || !s.vmRunning() {
		http.Error(w, "请先启动 Linux 环境", http.StatusConflict)
		return
	}
	if r.Method == http.MethodGet {
		if action == "latest" {
			s.replyAgentLatest(w, r, agentLatestScript("cli", spec.ID, spec.packageName, spec.installerURL))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		data, err := s.guestQuick(ctx, agentCLIStatusScript(spec))
		state := agentCLIState{agentCLISpec: spec}
		if err != nil || json.Unmarshal(data, &state) != nil {
			http.Error(w, "读取 CLI 状态失败，请重试。", http.StatusBadGateway)
			return
		}
		jsonReply(w, state)
		return
	}
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	s.launchRequestWithTarget(w, r, "agent-cli-"+action, "agent-cli/"+spec.ID, func() error {
		if action == "remove" {
			s.setMessage("正在卸载 " + spec.Name + " CLI…")
			return s.runDesktopScript(agentCLIRemoveScript(spec), 2*time.Minute)
		}
		s.mu.Lock()
		allowed, tls := s.toolsNetworkAllowedLocked(), s.preferences.InstallTLS12Compat
		s.mu.Unlock()
		if !allowed {
			return errors.New("工作台正在退出，请稍后重试安装")
		}
		stopMonitor := s.keepNetworkAliveDuringInstall(s.operationContext())
		defer stopMonitor()
		message := "正在下载并安装 %s，可在操作详情查看进度…"
		if action == "update" {
			message = "正在把 %s 更新到官方最新版本，可在操作详情查看进度…"
		}
		s.setMessage(fmt.Sprintf(message, spec.Name+" CLI"))
		script := orvo.InstallTLS12Prelude(tls) + "cli_action=" + action + "\n" + agentCLIInstallScript(spec)
		return runInstallMaintenanceScript(s.operationContext(), s.configPath, script,
			maintenanceOptions{installHTTPSHosts: spec.httpsHosts}, s.jobs.execution(), s.jobs.execution())
	})
}
