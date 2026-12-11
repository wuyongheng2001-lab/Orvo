package workbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentCLIHTTPBoundary(t *testing.T) {
	s := testServer(t)
	for _, id := range []string{"codex", "opencode", "cursor", "antigravity", "claude", "grok", "copilot"} {
		base := "/api/agents/" + id + "/cli"
		if w := request(s, "GET", base+"/status", "", "", false); w.Code != 401 {
			t.Fatalf("status authentication: %d", w.Code)
		}
		if w := request(s, "POST", base+"/install", "https://attacker.example", `{}`, true); w.Code != 403 {
			t.Fatalf("install origin: %d", w.Code)
		}
		if w := request(s, "POST", base+"/install", s.origin, `{}`, false); w.Code != 401 {
			t.Fatalf("install authentication: %d", w.Code)
		}
		if w := request(s, "GET", base+"/status", "", "", true); w.Code != 409 {
			t.Fatalf("stopped guest: %d %s", w.Code, w.Body)
		}
		if w := request(s, "GET", base+"/latest", "", "", true); w.Code != 409 {
			t.Fatalf("latest requires running guest: %d %s", w.Code, w.Body)
		}
		for _, action := range []string{"update", "remove"} {
			if w := request(s, "POST", base+"/"+action, "https://attacker.example", `{}`, true); w.Code != 403 {
				t.Fatalf("%s origin: %d", action, w.Code)
			}
		}
	}
	for _, id := range []string{"vibe", "pi", "unknown"} {
		if w := request(s, "POST", "/api/agents/"+id+"/cli/install", s.origin, `{}`, true); w.Code != 404 {
			t.Fatalf("unexpected CLI installer %s: %d", id, w.Code)
		}
	}
}

func TestAgentCLISourcesAndMaintenanceScope(t *testing.T) {
	for id, command := range map[string]string{"codex": "codex", "opencode": "opencode", "cursor": "cursor-agent", "antigravity": "agy", "claude": "claude", "grok": "grok", "copilot": "copilot"} {
		spec, ok := builtinAgentCLI(id)
		if !ok || spec.Command != command {
			t.Fatalf("missing CLI %s", id)
		}
		proxy := maintenanceProxy{installHTTPSHosts: spec.httpsHosts}
		for _, host := range spec.httpsHosts {
			if !proxy.allowsDestination(host+":443", true) || proxy.allowsDestination(host+":80", false) {
				t.Fatalf("invalid CLI source scope: %s", host)
			}
		}
		if proxy.allowsDestination("attacker.example:443", true) {
			t.Fatal("arbitrary CLI source allowed")
		}
		if strings.Contains(agentCLIStatusScript(spec), "npm install") || strings.Contains(agentCLIStatusScript(spec), spec.installerURL) && spec.installerURL != "" {
			t.Fatal("status request contains an installer")
		}
	}
	for _, id := range []string{"", "codex;id", "../codex", "pi", "vibe"} {
		if _, ok := builtinAgentCLI(id); ok {
			t.Fatalf("unreviewed CLI %q", id)
		}
	}
	if !isMaintenanceInstallJob("agent-cli-install") || !desktopAppSessionAllowedDuringJob(Job{Kind: "agent-cli-install", Running: true}, "orvo/codex") {
		t.Fatal("CLI installation interrupts existing desktop supervision")
	}
}

func TestAgentCLIInstallUsesOfficialSourceAndVerifiesResult(t *testing.T) {
	for _, id := range []string{"codex", "opencode", "cursor", "antigravity", "claude", "grok", "copilot"} {
		for _, fail := range []bool{false, true} {
			t.Run(id+map[bool]string{false: "/success", true: "/version-failure"}[fail], func(t *testing.T) {
				spec, _ := builtinAgentCLI(id)
				dir := filepath.ToSlash(t.TempDir())
				prelude := `
set -euo pipefail
export PATH=/usr/bin:/bin
uname() { if [ "$1" = -s ]; then echo Linux; else echo x86_64; fi; }
sudo() { echo unexpected-privilege >&2; return 91; }
systemctl() { echo unexpected-desktop >&2; return 92; }
node() { echo v24.0.0; }
make_cli() {
  local prefix="${TEST_PREFIX:-$HOME/.local}"
  mkdir -p "$prefix/bin"
  local destination="$prefix/bin/$TEST_COMMAND"
  if [ "$TEST_COMMAND" = grok ] && [ -n "${GROK_HOME:-}" ]; then
    mkdir -p "$GROK_HOME/bin"
    destination="$GROK_HOME/bin/grok"
    # Model the extra aliases and shell changes the vendor installer writes.
    touch "$HOME/.local/bin/cursor-agent" "$HOME/.local/bin/agent" "$HOME/.bashrc"
  fi
  if [ "$TEST_FAIL" = 1 ]; then
    printf '#!/bin/bash\nexit 17\n' > "$destination"
  else
    printf '#!/bin/bash\necho 9.9.9\n' > "$destination"
  fi
  chmod +x "$destination"
}
npm() {
  printf 'npm %s\n' "$*" >> "$HOME/calls"
  local prefix=''
  while [ $# -gt 0 ]; do
    if [ "$1" = --prefix ]; then prefix=$2; shift 2; else shift; fi
  done
  TEST_PREFIX="$prefix" make_cli
}
curl() {
  printf 'curl %s\n' "$*" >> "$HOME/calls"
  local output=''
  while [ $# -gt 0 ]; do
    if [ "$1" = --output ]; then output=$2; shift 2; else shift; fi
  done
  declare -f make_cli > "$output"
  echo make_cli >> "$output"
}
`
				run := func(action string) ([]byte, error) {
					cmd := exec.Command("bash", "-s")
					cmd.Env = append(os.Environ(), "HOME="+dir, "TEST_COMMAND="+spec.Command, "TEST_FAIL="+map[bool]string{false: "0", true: "1"}[fail])
					cmd.Stdin = strings.NewReader(prelude + "cli_action=" + action + "\n" + agentCLIInstallScript(spec))
					return cmd.CombinedOutput()
				}
				out, err := run("install")
				if id == "grok" {
					for _, path := range []string{".local/bin/cursor-agent", ".local/bin/agent", ".bashrc"} {
						if _, err := os.Lstat(filepath.Join(dir, path)); !os.IsNotExist(err) {
							t.Fatalf("Grok changed another CLI or shell configuration: %s", path)
						}
					}
				}
				if fail {
					if err == nil || strings.Contains(string(out), " installed:") {
						t.Fatalf("bad executable reported success: %v %s", err, out)
					}
					fail = false
					if out, err := run("install"); err != nil || !strings.Contains(string(out), "installed: 9.9.9") {
						t.Fatalf("failed installation could not be retried: %v %s", err, out)
					}
					return
				}
				if err != nil || !strings.Contains(string(out), "installed: 9.9.9") {
					t.Fatalf("installation: %v %s", err, out)
				}
				calls, err := os.ReadFile(filepath.FromSlash(dir + "/calls"))
				if err != nil {
					t.Fatal(err)
				}
				source := spec.installerURL
				if spec.packageName != "" {
					source = spec.packageName + "@latest"
				}
				if !strings.Contains(string(calls), source) {
					t.Fatalf("wrong source: %s", calls)
				}
				if out, err := run("install"); err != nil || !strings.Contains(string(out), "already installed") {
					t.Fatalf("repeat installation: %v %s", err, out)
				}
				again, _ := os.ReadFile(filepath.FromSlash(dir + "/calls"))
				if string(again) != string(calls) {
					t.Fatal("repeat installation downloaded again")
				}
				if out, err := run("update"); err != nil || !strings.Contains(string(out), "installed: 9.9.9") {
					t.Fatalf("update skipped the installed CLI: %v %s", err, out)
				}
				updated, err := os.ReadFile(filepath.FromSlash(dir + "/calls"))
				if err != nil || strings.Count(string(updated), source) != 2 {
					t.Fatalf("update did not reuse the official source: %v %s", err, updated)
				}
				if id == "codex" {
					entry := filepath.Join(dir, ".local/bin/codex")
					before, err := os.Readlink(entry)
					if err != nil {
						t.Fatalf("Codex was not published through a staged entry: %v", err)
					}
					// npm still succeeds, as when the platform package is omitted,
					// but the new launcher fails its first invocation.
					fail = true
					if out, err := run("update"); err == nil || !strings.Contains(string(out), "现有入口未改动") {
						t.Fatalf("broken update was accepted: %v %s", err, out)
					}
					after, err := os.Readlink(entry)
					if err != nil || before != after {
						t.Fatalf("broken update changed the old entry: %q %q %v", before, after, err)
					}
					if _, err := os.Stat(entry); err != nil {
						t.Fatalf("broken update removed the working version: %v", err)
					}
				}

				credentials := filepath.Join(filepath.FromSlash(dir), ".example-credentials")
				if err := os.WriteFile(credentials, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("bash", "-s")
				cmd.Env = append(os.Environ(), "HOME="+dir)
				cmd.Stdin = strings.NewReader("export PATH=/usr/bin:/bin\n" + agentCLIRemoveScript(spec))
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("uninstall: %v %s", err, out)
				}
				if _, err := os.Lstat(filepath.FromSlash(dir + "/.local/bin/" + spec.Command)); !os.IsNotExist(err) {
					t.Fatalf("uninstall retained the CLI entry point: %v", err)
				}
				if contents, err := os.ReadFile(credentials); err != nil || string(contents) != "keep" {
					t.Fatalf("uninstall changed user files: %v", err)
				}
			})
		}
	}
}
