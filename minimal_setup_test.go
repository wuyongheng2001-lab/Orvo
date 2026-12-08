package agentvm

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestOrvoBasePackagesExcludeDevelopmentToolchains(t *testing.T) {
	_, body, ok := strings.Cut(SetupScript, "install_base_packages() {\n")
	if !ok {
		t.Fatal("base package transaction not found")
	}
	body, _, ok = strings.Cut(body, "\n}\n")
	if !ok {
		t.Fatal("base package transaction is incomplete")
	}
	for _, orvo := range []string{"1", ""} {
		cmd := exec.Command("bash", "-se")
		cmd.Env = append(os.Environ(), "ORVO_AGENTS="+orvo)
		cmd.Stdin = strings.NewReader("apt_get() { printf '%s\\n' \"$*\"; }\n" + body)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("package plan: %v %s", err, out)
		}
		plan := " " + strings.ReplaceAll(string(out), "\n", " ") + " "
		for _, runtime := range []string{"git", "curl", "jq", "zsh", "sshfs", "ca-certificates"} {
			if !strings.Contains(plan, " "+runtime+" ") {
				t.Errorf("missing base dependency %s: %s", runtime, plan)
			}
		}
		for _, optional := range []string{"build-essential", "libssl-dev", "libffi-dev", "python3-dev", "python3-pip", "code-server", "codex", "mise"} {
			if orvo == "1" && strings.Contains(plan, " "+optional+" ") {
				t.Errorf("Orvo preinstalls %s: %s", optional, plan)
			}
		}
		if orvo == "1" && !strings.Contains(plan, " python3 ") {
			t.Fatal("missing Python runtime")
		}
		if orvo == "" && !strings.Contains(plan, " build-essential ") {
			t.Fatal("standalone development VM lost its toolchain")
		}
	}
}

func TestOrvoSetupLeavesMiseForManualInstallation(t *testing.T) {
	_, body, ok := strings.Cut(SetupScript, "# Install mise (polyglot version manager")
	if !ok {
		t.Fatal("mise setup block not found")
	}
	_, body, _ = strings.Cut(body, "\n")
	body, _, ok = strings.Cut(body, `if [[ "$INSTALL_DOCKER" == "1" ]]; then`)
	if !ok {
		t.Fatal("mise setup block end not found")
	}
	cmd := exec.Command("bash", "-se")
	cmd.Env = append(os.Environ(), "ORVO_AGENTS=1", "HOME="+t.TempDir())
	cmd.Stdin = strings.NewReader(`curl() { echo 'unexpected download' >&2; exit 91; }
orvo_install_tool() { echo 'unexpected tool installation' >&2; return 92; }
` + body + `
# Loading the generated shell config succeeds without mise installed.
. "$HOME/.zshenv"
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Orvo setup downloaded or required mise: %v %s", err, out)
	}
}
