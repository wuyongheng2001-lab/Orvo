package workbench

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"al.essio.dev/pkg/shellescape"
	"github.com/wuyongheng2001-lab/Orvo/internal/agents"
)

//go:embed orvo_cli_models.py
var orvoCLIModelsScript string

type orvoCLIModel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func orvoModelLabel(label string) string {
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > 128 || strings.ContainsFunc(label, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf)
	}) {
		return ""
	}
	return label
}

func normalizeOrvoModels(models []orvoCLIModel) []orvoCLIModel {
	out := make([]orvoCLIModel, 0, min(len(models), 240))
	seen := make(map[string]bool)
	for _, model := range models {
		if !orvoGroupModelID.MatchString(model.ID) || seen[model.ID] {
			continue
		}
		model.Label = orvoModelLabel(model.Label)
		if model.Label == "" {
			model.Label = model.ID
		}
		out = append(out, model)
		seen[model.ID] = true
		if len(out) == 240 {
			break
		}
	}
	return out
}

// Fall back to documented CLI model IDs or aliases when live discovery is
// unavailable. These entries do not imply entitlement for the current account.
func orvoModelPresets(agent string) []orvoCLIModel {
	switch agent {
	case "codex":
		return []orvoCLIModel{{"gpt-6.2-sol", "GPT-6.2 Sol"}, {"gpt-6.2-astra", "GPT-6.2 Astra"}}
	case "claude":
		return []orvoCLIModel{{"sonnet", "Claude Sonnet"}, {"opus", "Claude Opus"}, {"haiku", "Claude Haiku"}}
	case "antigravity":
		return []orvoCLIModel{{"gemini-4-hydrogen-medium", "Gemini 4 Hydrogen (Medium)"}, {"gemini-4-neon-high", "Gemini 4 Neon (High)"}}
	default:
		return []orvoCLIModel{}
	}
}

func (s *Server) orvoCLIModels(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中使用群聊。", http.StatusForbidden)
		return
	}
	agent, err := agents.Lookup(r.PathValue("agent"))
	if err != nil || agent.ID != r.PathValue("agent") || agent.Command == "" {
		http.NotFound(w, r)
		return
	}
	models := orvoModelPresets(agent.ID)
	live := false
	switch agent.ID {
	case "codex", "antigravity", "opencode", "cursor", "copilot":
		if s.vmRunning() {
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			script := agentCLIPath + "exec /usr/bin/timeout -k 1s 9s /usr/bin/python3 -I -c " +
				shellescape.Quote(orvoCLIModelsScript) + " " + shellescape.Quote(agent.ID) + " " + shellescape.Quote(agent.Command)
			if data, err := s.link().Run(ctx, script); err == nil {
				var discovered []orvoCLIModel
				if json.Unmarshal(data, &discovered) == nil {
					if options := normalizeOrvoModels(discovered); len(options) > 0 {
						models, live = options, true
					}
				}
			}
		}
	}
	jsonReply(w, struct {
		Models []orvoCLIModel `json:"models"`
		Live   bool           `json:"live"`
	}{models, live})
}
