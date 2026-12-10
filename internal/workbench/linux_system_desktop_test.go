package workbench

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxSystemDesktopInstallIsCanonical(t *testing.T) {
	target, ok := (&Server{}).desktopAppTarget(linuxSystemDesktopPlugin, linuxSystemDesktopApp)
	if !ok || !validClaudeID(target.id) {
		t.Fatal("system desktop target is unavailable")
	}
	for _, agent := range []string{"codex", "opencode", "cursor", "antigravity", "claude", "grok", "copilot"} {
		original, exists := builtinAgentDesktopTarget(agent)
		if !exists || original.id == target.id {
			t.Fatal("system desktop shares an Agent instance", agent)
		}
	}
	want, err := prepareDesktopAppInstall(target, desktopAppReview{})
	if err != nil {
		t.Fatal(err)
	}
	target.id = "../../other"
	target.app.Command = []string{"/bin/sh", "-c", "arbitrary-command"}
	target.app.Source.Hosts = []string{"untrusted.example"}
	target.resolver = []byte("untrusted-resolver")
	got, err := prepareDesktopAppInstall(target, desktopAppReview{})
	if err != nil || got.script != want.script || len(got.httpsHosts) != 0 || got.allowedAPTAppID != "" || got.unreviewedPlugin != "" {
		t.Fatalf("installer accepted caller-supplied inputs: %+v %v", got, err)
	}
	target.app.ID = "unknown-desktop"
	if _, err := prepareDesktopAppInstall(target, desktopAppReview{}); err == nil {
		t.Fatal("unknown system desktop accepted")
	}
}

func TestLinuxSystemDesktopStartStopScopeAndAuth(t *testing.T) {
	s := testServer(t)
	path := "/api/desktop-apps/" + linuxSystemDesktopPlugin + "/" + linuxSystemDesktopApp
	if w := request(s, "POST", path+"/start", s.origin, "{}", false); w.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated start", w.Code)
	}
	if w := request(s, "POST", path+"/start", "https://untrusted.example", "{}", true); w.Code != http.StatusForbidden {
		t.Fatal("cross-origin start", w.Code)
	}
	if w := request(s, "POST", path+"/remove", s.origin, "{}", true); w.Code != http.StatusMethodNotAllowed {
		t.Fatal("system desktop uninstall accepted", w.Code)
	}
	if err := writePrivate(filepath.Join(s.instanceDir(), "orvo-running.json"), map[string]int{"pid": os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	s.setJobForTest(Job{ID: "codex-install", Kind: "desktop-app-install", Target: builtinAgentPlugin + "/codex", Running: true})
	called := make(chan string, 1)
	s.desktopAppOpRunner = func(ctx context.Context, target desktopAppTarget, action string) error {
		if !isLinuxSystemDesktop(target) || target.id != desktopAppInstance(linuxSystemDesktopPlugin, linuxSystemDesktopApp) {
			t.Error("operation targeted another desktop")
		}
		called <- action
		return nil
	}
	for _, action := range []string{"start", "stop"} {
		w := request(s, "POST", path+"/"+action, s.origin, "{}", true)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
		select {
		case got := <-called:
			if got != action {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("operation did not execute")
		}
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			if busy, _, _, _, _ := s.desktopAppOps.snapshot(desktopAppInstance(linuxSystemDesktopPlugin, linuxSystemDesktopApp)); !busy {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	if job := s.jobs.snapshot(); job.ID != "codex-install" || !job.Running {
		t.Fatal("system desktop replaced the Agent maintenance job", job)
	}
}
