package orvo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise callback dispatch without any real service, token, sudo, or VM.
func TestAgentCallbackSharedScheme(t *testing.T) {
	dir := t.TempDir()
	a, b := strings.Repeat("a", 24), strings.Repeat("b", 24)
	path := filepath.Join(dir, "schemes")
	if err := os.WriteFile(path, []byte("cursor "+a+"\ncursor "+b+"\ncursor ../../outside\ncursor "+a+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	start := strings.Index(desktopAppOpen, "registry=")
	end := strings.Index(desktopAppOpen, "runtime=")
	selection := strings.ReplaceAll(desktopAppOpen[start:end], "/usr/local/lib/desktop-apps/schemes", `"$TEST_REGISTRY"`)
	for _, tc := range []struct {
		active, want string
		fail         bool
	}{
		{"desktop-" + a, a, false}, {"desktop-" + b, b, false}, {"desktop-" + a + " desktop-" + b, "多个已打开的应用", true}, {"", "应用尚未打开", true},
	} {
		cmd := exec.Command("bash", "-s")
		cmd.Env = append(os.Environ(), "TEST_REGISTRY="+filepath.ToSlash(path), "TEST_ACTIVE="+tc.active)
		cmd.Stdin = strings.NewReader("set -euo pipefail\nscheme=cursor\nsystemctl() { local unit=${3%.service}; [[ \" $TEST_ACTIVE \" == *\" $unit \"* ]]; }\n" + selection + "printf '%s' \"$id\"\n")
		out, err := cmd.CombinedOutput()
		if (err != nil) != tc.fail || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%s: %s %v", tc.active, out, err)
		}
	}
}

func TestAgentClaudeCallbackUsesGenericOpener(t *testing.T) {
	start := strings.Index(guestOpen, "  claude://*)")
	end := strings.Index(guestOpen[start:], "    ;;") + start
	branch := strings.ReplaceAll(guestOpen[start:end], "/usr/local/bin/desktop-app-open", "callback")
	for _, identity := range []string{"orvo", "orvo-browser"} {
		for _, code := range []string{"0", "17"} {
			cmd := exec.Command("bash", "-s")
			cmd.Env = append(os.Environ(), "TEST_IDENTITY="+identity, "TEST_FAIL="+code)
			cmd.Stdin = strings.NewReader(`set -euo pipefail
id() { printf '%s' "$TEST_IDENTITY"; }
sudo() { shift 4; "$@"; }
callback() { [[ $1 == --stdin ]]; cat; return "$TEST_FAIL"; }
set -- 'claude://callback?code=private-fixture'
case "$1" in
` + branch + "\n;;\nesac\n")
			out, err := cmd.CombinedOutput()
			if (err != nil) != (code != "0") || string(out) != "claude://callback?code=private-fixture" {
				t.Fatalf("%s/%s: %s %v", identity, code, out, err)
			}
		}
	}
}
