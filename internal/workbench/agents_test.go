package workbench

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentHTTPBoundary(t *testing.T) {
	s := testServer(t)
	if w := request(s, "GET", "/api/agents", "", "", false); w.Code != 401 {
		t.Fatalf("catalog authentication: %d", w.Code)
	}
	w := request(s, "GET", "/api/agents", "", "", true)
	var catalog struct {
		Default string `json:"default"`
		Agents  []struct {
			ID string `json:"id"`
		} `json:"agents"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &catalog) != nil || catalog.Default != "codex" || len(catalog.Agents) != 7 {
		t.Fatalf("catalog: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"/api/claude-accounts", "/api/claude-desktop/start", "/api/cli/sessions", "/api/mobile/cli/sessions"} {
		if w := request(s, "GET", path, "", "", true); w.Code != 404 {
			t.Fatalf("retired %s: %d", path, w.Code)
		}
	}
	if w := request(s, "POST", "/api/terminals", "https://attacker.example", `{"kind":"agent","agent_id":"codex"}`, true); w.Code != 403 {
		t.Fatalf("cross-origin terminal creation: %d", w.Code)
	}
	if w := request(s, "POST", "/api/terminals", s.origin, `{"kind":"agent","agent_id":"codex;id"}`, true); w.Code != 400 {
		t.Fatalf("unknown agent: %d %s", w.Code, w.Body)
	}
}

func TestAgentsEditionBoundary(t *testing.T) {
	for _, path := range []string{"/api/claude-accounts", "/api/claude-desktop/start", "/api/cli/sessions", "/api/mobile/cli/sessions", "/api/token-usage", "/api/desktop-instances"} {
		if !retiredAgentPath(path) {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"/api/client/language", "/api/agents", "/api/account", "/api/terminals", "/api/clipboard"} {
		if retiredAgentPath(path) {
			t.Fatal(path)
		}
	}
	for _, op := range AgentOperations() {
		if retiredAgentPath(op.path) {
			t.Fatal("advertises retired operation", op.Name)
		}
	}
	for _, in := range []terminalRequest{{Kind: "claude"}, {Kind: "claude-login"}, {Kind: "shell", AgentID: "codex"}, {Kind: "agent", AgentID: "codex;id"}} {
		if validateAgentTerminal(in) == nil {
			t.Fatalf("accepted %#v", in)
		}
	}
}

func TestAgentTerminalIsolation(t *testing.T) {
	script, err := agentTerminalScript("/project/a'b;touch /tmp/unwanted", "codex", false, "term123")
	if err != nil || !strings.Contains(script, "codex") || strings.Contains(script, "dangerously") {
		t.Fatalf("%s %v", script, err)
	}
	login, err := agentTerminalScript("/shared/untrusted", "codex", true, "")
	if err != nil || !strings.HasPrefix(login, `cd "$HOME" &&`) || strings.Contains(login, "/shared/untrusted") || !strings.Contains(login, "--device-auth") {
		t.Fatalf("%s %v", login, err)
	}
}
