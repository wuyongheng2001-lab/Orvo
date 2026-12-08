package workbench

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"al.essio.dev/pkg/shellescape"
	"github.com/wuyongheng2001-lab/Orvo/internal/agents"
)

// Visibility is a host profile preference, independent of installation and
// guest processes. Preserve the legacy agents.json file used by older editions.
type agentDisplayPreferences struct {
	EnabledAgents *[]string `json:"enabled_agents"`
}

func normalizeAgentDisplay(input *[]string) ([]string, error) {
	if input == nil {
		return nil, errors.New("请提供 enabled_agents 列表")
	}
	known := agents.DefaultVisible()
	seen := make(map[string]bool)
	for _, id := range *input {
		if !slices.Contains(known, id) || seen[id] {
			return nil, errors.New("Agent 列表含有不支持或重复的名称")
		}
		seen[id] = true
	}
	result := make([]string, 0, len(seen))
	for _, id := range known {
		if seen[id] {
			result = append(result, id)
		}
	}
	return result, nil
}

func (s *Server) readAgentDisplay() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(s.profile, "agent-display.json"))
	if errors.Is(err, os.ErrNotExist) {
		return agents.DefaultVisible(), nil
	}
	if err != nil {
		return nil, err
	}
	var preferences agentDisplayPreferences
	if len(data) > 16384 || json.Unmarshal(data, &preferences) != nil {
		return nil, errors.New("Agent 展示设置无效")
	}
	return normalizeAgentDisplay(preferences.EnabledAgents)
}

func agentCatalog(enabled []string) any {
	type desktopAgent struct {
		ID      string          `json:"id"`
		Name    string          `json:"name"`
		Label   string          `json:"label"`
		Desktop *agents.Desktop `json:"desktop"`
	}
	items := make([]desktopAgent, 0, len(agents.DefaultVisible()))
	for _, id := range agents.DefaultVisible() {
		agent, _ := agents.Lookup(id)
		items = append(items, desktopAgent{ID: id, Name: agent.Label, Label: agent.Label, Desktop: agent.Desktop})
	}
	return map[string]any{"default": agents.Default, "agents": items, "enabled_agents": enabled}
}

func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	s.agentDisplayMu.Lock()
	defer s.agentDisplayMu.Unlock()
	if r.Method == http.MethodPost {
		var input agentDisplayPreferences
		if !readJSON(w, r, &input) {
			return
		}
		enabled, err := normalizeAgentDisplay(input.EnabledAgents)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := writePrivate(filepath.Join(s.profile, "agent-display.json"), agentDisplayPreferences{EnabledAgents: &enabled}); err != nil {
			http.Error(w, "保存 Agent 展示设置失败，请重试。", http.StatusInternalServerError)
			return
		}
		jsonReply(w, agentCatalog(enabled))
		return
	}
	enabled, err := s.readAgentDisplay()
	if err != nil {
		http.Error(w, "读取 Agent 展示设置失败，请重试或重新选择。", http.StatusInternalServerError)
		return
	}
	jsonReply(w, agentCatalog(enabled))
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
	body := `export PATH="$HOME/.local/bin:$HOME/.opencode/bin:$PATH"; if command -v ` + shellescape.Quote(args[0]) + ` >/dev/null 2>&1; then ` + shellescape.QuoteCommand(args) + `; else printf '%s\n' ` + shellescape.Quote("CLI 尚未安装，请在对应 Agent 页面的命令行工具中点击“下载并安装”后重试。") + ` >&2; fi; exec bash -il`
	return prefix + "bash -lic " + shellescape.Quote(body), nil
}
