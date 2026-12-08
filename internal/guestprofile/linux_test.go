package guestprofile

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestLinuxAccountsAndRoles(t *testing.T) {
	p, e := New(Options{Username: "alex", BrowserUsername: "web"})
	if e != nil {
		t.Fatal(e)
	}
	s := p.Linux("User=orvo-browser\nGroup=orvo-audio\nUser=orvo\nsudo -H -u orvo cat /home/orvo/file\nsudo useradd --create-home --shell /bin/bash orvo-browser\norvo-browser ALL=(orvo) NOPASSWD: /usr/local/bin/tool\nsystemctl restart browser-session.service\nmessage['source'] = 'orvo-browser'\naccount = pwd.getpwnam(user)\n")
	for _, want := range []string{"User=web\n", "Group=orvo-audio\n", "User=alex\n", "-u alex cat /home/alex/file", "/bin/bash web", "web ALL=(alex)", "restart browser-session.service", "message['source'] = 'orvo-browser'", "'orvo': 'alex', 'orvo-browser': 'web'"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if p.Linux(s) != s {
		t.Fatal("rendering is not idempotent")
	}
}

func TestLinuxDimensionsAndBrowser(t *testing.T) {
	p, e := New(Options{AudioName: "speakers", AudioDescription: "My Audio", ExtensionName: "My Tabs", WebGL: "disabled", Canvas: "blocked"})
	if e != nil {
		t.Fatal(e)
	}
	s := p.Linux(`load-module module-null-sink sink_name=null rate=48000 channels=2 format=s16le
load-module module-pipe-source source_name=null_input file=/run/audio-output/input.fifo format=s16le rate=48000 channels=1
set-default-sink null
set-default-source null_input
exec /usr/local/libexec/audio-input null_input
--device=null.monitor
const flags = ["--no-first-run", "--window-size=1440,900"];
const directory = "/usr/local/lib/orvo-split";
{"name": "Orvo browser panes"}
`)
	for _, want := range []string{"sink_name=speakers", "device.description='My Audio'", "source_name=speakers_input", `source_properties="device.description='My Audio'"`, "set-default-source speakers_input", "audio-input speakers_input", "--device=speakers.monitor", "--disable-webgl", "--disable-reading-from-canvas", "browser-panes-" + p.ExtensionSuffix, `"name": "My Tabs"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if p.Linux(s) != s {
		t.Fatal("browser flags duplicated")
	}
	usb, err := New(Options{AudioModel: "scarlett-solo-4"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(usb.AudioInputName(), "alsa_input.usb-Focusrite_Scarlett_Solo_") {
		t.Fatalf("unexpected USB audio input name: %q", usb.AudioInputName())
	}
}

func TestLiteralOptionsDoNotChangeShellGrammar(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the profile script runs only in the Linux guest")
	}
	p, e := New(Options{Username: "alpha", BrowserUsername: "beta", AudioDescription: "Desktop (USB)", ExtensionName: "Tab Tools"})
	if e != nil {
		t.Fatal(e)
	}
	s := p.Linux("sudo -u orvo-browser true\ncat <<'PULSE'\nload-module module-null-sink sink_name=orvo_output sink_properties=device.description=Orvo\nPULSE\n")
	cmd := exec.Command("bash", "-n")
	cmd.Stdin = strings.NewReader(s)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("invalid generated shell: %v %s", e, b)
	}
}
