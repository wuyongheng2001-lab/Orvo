package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wuyongheng2001-lab/Orvo/internal/hostbridge"
)

func TestBuiltinAgentDesktopSources(t *testing.T) {
	var apps []hostbridge.DesktopApp
	if err := json.Unmarshal(agentDesktopDefinitions, &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps) != 7 {
		t.Fatal("missing desktop providers")
	}
	for _, app := range apps {
		// Exercise the same manifest contract as plugins, including safe argv,
		// source HTTPS origins and CPU formats. Claude's reserved scheme can
		// only belong to the compiled Agent, never an external plugin.
		validatedApp := app
		if app.ID == "claude" {
			if strings.Join(app.Schemes, ",") != "claude" {
				t.Fatal("missing built-in Claude callback")
			}
			validatedApp.Schemes = nil
		}
		dir := t.TempDir()
		manifest := map[string]any{"name": "agent-desktops", "version": "0.1.0", "description": "fixture", "engines": map[string]string{"orvo": ">=0.2.1"}, "kind": "guest", "permissions": []string{}, "contributes": map[string]any{"desktopApps": []hostbridge.DesktopApp{validatedApp}}}
		data, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if len(app.Source.Resolve) > 0 {
			if err := os.WriteFile(filepath.Join(dir, app.Source.Resolve[0]), agentDesktopResolver, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := hostbridge.LoadManifest(dir); err != nil {
			t.Fatalf("%s: %v", app.ID, err)
		}
		target, ok := (&Server{}).desktopAppTarget(builtinAgentPlugin, app.ID)
		if !ok || len(target.id) != 24 {
			t.Fatal(app.ID)
		}
		expected, err := prepareDesktopAppInstall(target, desktopAppReview{})
		if err != nil {
			t.Fatal(err)
		}
		// A stale or malicious target cannot broaden the compiled origin grant.
		target.app.Source.Hosts = []string{"attacker.example"}
		target.resolver = []byte("print('untrusted')")
		target.id = "../../outside"
		plan, err := prepareDesktopAppInstall(target, desktopAppReview{})
		if err != nil || len(plan.httpsHosts) == 0 || strings.Contains(strings.Join(plan.httpsHosts, " "), "attacker.example") || plan.script != expected.script {
			t.Fatalf("%s: %+v %v", app.ID, plan, err)
		}
	}
	if _, ok := builtinAgentDesktopTarget("../../claude"); ok {
		t.Fatal("accepted unknown desktop")
	}
}

func TestAgentDesktopCatalogIgnoresLegacyPreferences(t *testing.T) {
	s := testServer(t)
	path := filepath.Join(s.profile, "agents.json")
	legacy := []byte(`{"enabled_agents":["vibe","pi"]}`)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	w := request(s, "GET", "/api/agents", "", "", true)
	var data struct {
		Agents []struct {
			ID      string          `json:"id"`
			Desktop json.RawMessage `json:"desktop"`
		} `json:"agents"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil {
		t.Fatal(w.Code, w.Body)
	}
	ids := []string{}
	for _, agent := range data.Agents {
		if len(agent.Desktop) == 0 || string(agent.Desktop) == "null" {
			t.Fatal("non-desktop entry", agent.ID)
		}
		ids = append(ids, agent.ID)
	}
	if strings.Join(ids, ",") != "codex,opencode,cursor,antigravity,claude,grok,copilot" {
		t.Fatal(ids)
	}
	for _, field := range []string{`"command"`, `"install"`, `"can_login"`} {
		if strings.Contains(w.Body.String(), field) {
			t.Fatal("exposed retired catalog field", field)
		}
	}
	if w := request(s, "POST", "/api/agents", s.origin, `{"enabled_agents":[]}`, true); w.Code != 200 {
		t.Fatal("saving visibility", w.Code)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(legacy) {
		t.Fatal("modified legacy preferences", err)
	}
}
