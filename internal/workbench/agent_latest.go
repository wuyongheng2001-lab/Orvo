package workbench

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"time"

	"al.essio.dev/pkg/shellescape"
)

//go:embed agent-latest.py
var agentLatestProbe string

func agentLatestScript(source string, args ...string) string {
	script := "python3 -I -c " + shellescape.Quote(agentLatestProbe) + " " + source + ` "$(dpkg --print-architecture)"`
	for _, arg := range args {
		script += " " + shellescape.Quote(arg)
	}
	return script
}

func (s *Server) replyAgentLatest(w http.ResponseWriter, r *http.Request, script string) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	var result struct {
		Version string `json:"version"`
	}
	// An offline or unavailable source leaves the check inconclusive.
	if data, err := s.guest(ctx, script); err == nil {
		_ = json.Unmarshal(data, &result)
	}
	jsonReply(w, result)
}
