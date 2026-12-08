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
	Error     string `json:"error,omitempty"`
}

const agentCLIPath = `export PATH="$HOME/.local/bin:$HOME/.opencode/bin:$PATH"` + "\n"

// Status executes only the fixed --version probe, without auth or installation.
func agentCLIStatusScript(spec agentCLISpec) string {
	return agentCLIPath + "python3 -I - " + shellescape.Quote(spec.Command) + ` <<'ORVO_CLI_STATE'
import json, os, re, shutil, subprocess, sys
command = shutil.which(sys.argv[1])
state = {'installed': bool(command), 'version': ''}
if command:
    try:
        result = subprocess.run([command, '--version'], capture_output=True, text=True, timeout=5,
            env={**os.environ, 'DISABLE_AUTOUPDATER': '1', 'NO_COLOR': '1', 'CI': '1'})
        text = re.sub(r'\x1b\[[0-9;]*m', '', result.stdout).strip()
        if result.returncode == 0 and text:
            state['version'] = text.splitlines()[0][:200]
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

func (s *Server) agentCLI(w http.ResponseWriter, r *http.Request) {
	spec, ok := builtinAgentCLI(r.PathValue("agent"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.accountDesktopsSupported() || !s.vmRunning() {
		http.Error(w, "请先启动 Linux 环境", http.StatusConflict)
		return
	}
	if r.Method == http.MethodGet {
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
	s.launchRequestWithTarget(w, r, "agent-cli-install", "agent-cli/"+spec.ID, func() error {
		s.mu.Lock()
		allowed, tls := s.toolsNetworkAllowedLocked(), s.preferences.InstallTLS12Compat
		s.mu.Unlock()
		if !allowed {
			return errors.New("工作台正在退出，请稍后重试安装")
		}
		stopMonitor := s.keepNetworkAliveDuringInstall(s.operationContext())
		defer stopMonitor()
		s.setMessage(fmt.Sprintf("正在下载并安装 %s，可在操作详情查看进度…", spec.Name))
		script := orvo.InstallTLS12Prelude(tls) + agentCLIInstallScript(spec)
		return runInstallMaintenanceScript(s.operationContext(), s.configPath, script,
			maintenanceOptions{installHTTPSHosts: spec.httpsHosts}, s.jobs.execution(), s.jobs.execution())
	})
}
