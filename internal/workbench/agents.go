package workbench

import (
	"errors"
	"net/http"
	"strings"

	"al.essio.dev/pkg/shellescape"
	"github.com/Lee-xeo/Claude-Cage/internal/agents"
)

// The UI catalog is a fixed desktop-only list. Legacy visibility files are
// ignored and preserved; they cannot hide or add sidebar entries.
func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	type desktopAgent struct {
		ID      string          `json:"id"`
		Name    string          `json:"name"`
		Label   string          `json:"label"`
		Desktop *agents.Desktop `json:"desktop"`
	}
	items := make([]desktopAgent, 0, 4)
	for _, id := range agents.DefaultVisible() {
		agent, err := agents.Lookup(id)
		if err != nil || agent.Desktop == nil {
			continue
		}
		items = append(items, desktopAgent{ID: id, Name: agent.Label, Label: agent.Label, Desktop: agent.Desktop})
	}
	jsonReply(w, map[string]any{"default": agents.Default, "agents": items})
}

// Legacy account and conversation engines speak the upstream vendor protocol.
// They must not be reachable through either UI, mobile or automation requests.
func retiredAgentPath(path string) bool {
	if strings.HasPrefix(path, "/api/claude-") || strings.HasPrefix(path, "/api/account/") {
		return true
	}
	for _, prefix := range []string{"/api/cli", "/api/mobile/cli", "/api/desktop-instances", "/api/token-usage"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func validateAgentTerminal(input terminalRequest) error {
	if input.Kind == "claude" || input.Kind == "claude-login" || input.ClaudeAccountID != "" || input.AutoHandoff != nil || input.BackgroundLogin || input.LoginProxyNode != nil {
		return errors.New("此版本已移除 Claude 账号和会话功能，请选择 Agents")
	}
	if input.Kind == "agent" || input.Kind == "agent-login" {
		_, err := agents.Argv(input.AgentID, input.Kind == "agent-login")
		return err
	}
	if input.AgentID != "" {
		return errors.New("agent_id 只能用于 agent 终端")
	}
	return nil
}

func agentTerminalScript(workspace, id string, login bool, terminalID string) (string, error) {
	args, err := agents.Argv(id, login)
	if err != nil {
		return "", err
	}
	prefix := terminalEnvironment(workspace, terminalID)
	if login {
		prefix = `cd "$HOME" && exec env TERM=xterm-256color COLORTERM=truecolor WORKBENCH_TERMINAL=1 `
	}
	// Failed launch leaves a usable shell and a clear error; reconnecting to the
	// same PTY does not repeat the login or start a second agent.
	body := `export PATH="$HOME/.local/bin:$HOME/.opencode/bin:$PATH"; if command -v ` + shellescape.Quote(args[0]) + ` >/dev/null 2>&1; then ` + shellescape.QuoteCommand(args) + `; else printf '%s\n' ` + shellescape.Quote("未安装 "+args[0]+"。请从 Agents 页面复制安装命令到普通终端执行。") + ` >&2; fi; exec bash -il`
	return prefix + "bash -lic " + shellescape.Quote(body), nil
}
