package workbench

import "testing"

func TestSystemDesktopRemoved(t *testing.T) {
	s := testServer(t)
	if _, ok := s.desktopAppTarget("orvo-system", "linux-desktop"); ok {
		t.Fatal("removed system desktop still resolves to an application")
	}
	base := "/api/desktop-apps/orvo-system/linux-desktop/"
	for _, action := range []string{"status", "vnc", "vnc-credentials", "clipboard", "input"} {
		if w := request(s, "GET", base+action, "", "", true); w.Code != 404 {
			t.Fatalf("removed desktop GET %s: %d %s", action, w.Code, w.Body)
		}
	}
	for _, action := range []string{"install", "update", "remove", "start", "stop", "resize"} {
		if w := request(s, "POST", base+action, s.origin, `{}`, true); w.Code != 404 {
			t.Fatalf("removed desktop POST %s: %d %s", action, w.Code, w.Body)
		}
	}
	for _, id := range []string{"codex", "opencode", "cursor", "antigravity"} {
		if _, ok := s.desktopAppTarget(builtinAgentPlugin, id); !ok {
			t.Fatalf("removing the system desktop removed Agent %s", id)
		}
		if _, ok := builtinAgentCLI(id); !ok {
			t.Fatalf("removing the system desktop removed CLI %s", id)
		}
	}
}
