package workbench

import (
	"context"
	_ "embed"
	"sync"
)

//go:embed shell-login-watch.py
var shellLoginWatch string

type shellLoginWatchState struct {
	sync.Mutex
	epoch context.Context
	stop  context.CancelFunc
}

func (m *terminalManager) hasLiveShell() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.sessions {
		t.mu.Lock()
		live := !t.closed && (t.kind == "" || t.kind == "shell")
		t.mu.Unlock()
		if live {
			return true
		}
	}
	return false
}

// Each unlocked Linux guest uses one sleeping inotify reader for all ordinary
// workbench shells. Its stdin closes when the final shell exits; cancelling the
// access epoch or controller lifetime kills the connection immediately.
func (s *Server) refreshShellLoginWatch() {}
