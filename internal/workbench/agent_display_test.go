package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wuyongheng2001-lab/Orvo/internal/agents"
)

func TestAgentDisplayPreferences(t *testing.T) {
	s := testServer(t)
	path := filepath.Join(s.profile, "agent-display.json")
	get := func() []string {
		t.Helper()
		w := request(s, "GET", "/api/agents", "", "", true)
		var data struct {
			Enabled []string `json:"enabled_agents"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatalf("catalog %d %s", w.Code, w.Body)
		}
		return data.Enabled
	}
	if !reflect.DeepEqual(get(), agents.DefaultVisible()) {
		t.Fatal("unexpected defaults")
	}
	for _, tc := range []struct {
		origin string
		auth   bool
		code   int
	}{
		{s.origin, false, 401}, {"https://attacker.example", true, 403},
	} {
		if w := request(s, "POST", "/api/agents", tc.origin, `{"enabled_agents":[]}`, tc.auth); w.Code != tc.code {
			t.Fatal(w.Code, w.Body)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unauthorized write", err)
	}
	if w := request(s, "POST", "/api/agents", s.origin, `{"enabled_agents":["copilot","codex","claude"]}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	expected := []string{"codex", "claude", "copilot"}
	if !reflect.DeepEqual(get(), expected) {
		t.Fatal(get())
	}
	// A fresh server reads the same on-disk preference without an active guest.
	fresh := &Server{profile: s.profile}
	if got, err := fresh.readAgentDisplay(); err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatal(got, err)
	}
	before, _ := os.ReadFile(path)
	for _, input := range []string{`{}`, `{"enabled_agents":null}`, `{"enabled_agents":["vibe"]}`, `{"enabled_agents":["codex","codex"]}`, `{"enabled_agents":["../claude"]}`, `{"enabled_agents":[],"install":true}`} {
		w := request(s, "POST", "/api/agents", s.origin, input, true)
		if w.Code != 400 {
			t.Fatalf("invalid preferences %s: %d %s", input, w.Code, w.Body)
		}
		after, _ := os.ReadFile(path)
		if string(after) != string(before) {
			t.Fatal("invalid request changed saved settings")
		}
	}
	if w := request(s, "POST", "/api/agents", s.origin, `{"enabled_agents":[]}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if got := get(); got == nil || len(got) != 0 {
		t.Fatal("empty selection was not preserved", got)
	}
	if s.vmRunning() {
		t.Fatal("display preferences started the guest")
	}
}

func TestAgentDisplayCorruptionDoesNotRevealHiddenAgents(t *testing.T) {
	s := testServer(t)
	path := filepath.Join(s.profile, "agent-display.json")
	for _, bad := range []string{`{`, `{"enabled_agents":null}`, `{"enabled_agents":["retired"]}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		w := request(s, "GET", "/api/agents", "", "", true)
		if w.Code != 500 {
			t.Fatal("silently showed default list", w.Code, w.Body)
		}
		after, _ := os.ReadFile(path)
		if string(after) != bad {
			t.Fatal("read overwrote invalid preferences")
		}
	}
	if w := request(s, "POST", "/api/agents", s.origin, `{"enabled_agents":["grok"]}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if got, err := s.readAgentDisplay(); err != nil || !reflect.DeepEqual(got, []string{"grok"}) {
		t.Fatal(got, err)
	}
}

func TestAgentProductNamesAndSources(t *testing.T) {
	for _, id := range agents.DefaultVisible() {
		a, _ := agents.Lookup(id)
		cli, ok := builtinAgentCLI(id)
		desktop, found := builtinAgentDesktopTarget(id)
		if !ok || !found || a.Name != a.Label || a.Desktop.Title != a.Label || desktop.app.Title != a.Label || cli.Name != a.Label {
			t.Fatalf("decorated or missing product name: %s", id)
		}
	}
	claude, _ := builtinAgentDesktopTarget("claude")
	plan, err := prepareDesktopAppInstall(claude, desktopAppReview{})
	if err != nil || !reflect.DeepEqual(plan.httpsHosts, []string{"downloads.claude.ai"}) {
		t.Fatalf("Claude apt scope %+v %v", plan, err)
	}
	grok, _ := builtinAgentDesktopTarget("grok")
	if grok.app.Source.Type != "archive" || grok.app.Command[0] != "usr/share/cursor/grokbuild" {
		t.Fatal("Grok must not replace Cursor's system package")
	}
}
