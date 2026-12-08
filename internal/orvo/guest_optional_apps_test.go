package orvo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeMaintenanceDoesNotManageUserApplications(t *testing.T) {
	const update = "apt-get update </dev/null\n"
	_, body, ok := strings.Cut(ToolsUpdateScript(), update)
	if !ok {
		t.Fatal("runtime update transaction not found")
	}
	cmd := exec.Command("bash", "-se")
	cmd.Stdin = strings.NewReader(`sudo() { printf 'runtime: %s\n' "$*"; }
orvo_install_chromium() { echo browser-updated; }
orvo_install_tool() { echo "unexpected user application: $*"; return 91; }
` + body)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "browser-updated") {
		t.Fatalf("runtime maintenance: %v %s", err, out)
	}
	for _, name := range []string{"code_server", "codex", "mise", "gh"} {
		if version := RequiredToolVersions()[name]; version != "" {
			t.Errorf("optional app %s is required: %s", name, version)
		}
	}
}

func TestGuestStartWithOptionalEditor(t *testing.T) {
	const start = "if [ -x /usr/bin/code-server ]; then\n"
	_, body, ok := strings.Cut(guestStart, start)
	if !ok {
		t.Fatal("optional editor startup not found")
	}
	body, _, ok = strings.Cut(body, "# Restored editor tabs")
	if !ok {
		t.Fatal("optional editor startup end not found")
	}
	for _, installed := range []bool{false, true} {
		editor := filepath.ToSlash(filepath.Join(t.TempDir(), "code-server"))
		if installed {
			if err := os.WriteFile(editor, []byte("fixture"), 0755); err != nil {
				t.Fatal(err)
			}
		}
		// Test presence and the resulting service operations. The fixture is not
		// executed, and all service and Python actions stay within these stubs.
		script := `set -euo pipefail
sudo() { printf 'service: %s\n' "$*"; }
systemctl() { return 1; }
python3() { cat >/dev/null; echo editor-profile; }
`
		script += strings.Replace(start, "-x /usr/bin/code-server", `-f "$TEST_EDITOR"`, 1) + body
		cmd := exec.Command("bash", "-s")
		cmd.Env = append(os.Environ(), "TEST_EDITOR="+editor)
		cmd.Stdin = strings.NewReader(script)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "service: systemctl start browser-web-viewer.socket") {
			t.Fatalf("installed=%t startup: %v %s", installed, err, out)
		}
		if got := strings.Contains(string(out), "service: systemctl start code-editor.socket"); got != installed {
			t.Errorf("installed=%t editor activation=%t: %s", installed, got, out)
		}
		if got := strings.Contains(string(out), "editor-profile"); got != installed {
			t.Errorf("installed=%t editor profile initialized=%t", installed, got)
		}
		if !installed && !strings.Contains(string(out), "systemctl stop code-editor.socket code-editor-forward.service code-editor.service") {
			t.Fatal("missing editor left a stale activation listener", string(out))
		}
	}
}
