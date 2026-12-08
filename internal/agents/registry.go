// Package agents defines guest CLI launchers. Commands are fixed argv, never
// shell fragments supplied by an HTTP client. Authentication stays in the guest.
package agents

import "fmt"

const Default = "codex"

type Agent struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      string   `json:"command"`
	Install      string   `json:"install"`
	Login        []string `json:"-"`
	CanLogin     bool     `json:"can_login"`
	Preinstalled bool     `json:"preinstalled"`
	Label        string   `json:"label"`
	Desktop      *Desktop `json:"desktop,omitempty"`
}

type Desktop struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Preview       bool   `json:"preview,omitempty"`
	Documentation string `json:"documentation"`
}

func DefaultVisible() []string { return []string{"codex", "opencode", "cursor", "antigravity"} }

func List() []Agent {
	return []Agent{
		{ID: "codex", Label: "Codex", Name: "Codex CLI", Command: "codex", Install: "npm install --global --prefix \"$HOME/.local\" @openai/codex@0.174.0", Login: []string{"login", "--device-auth"}, CanLogin: true, Preinstalled: true, Desktop: &Desktop{ID: "codex", Title: "Codex · Linux Preview", Preview: true, Documentation: "https://learn.chatgpt.com/docs/linux/linux-app"}},
		{ID: "opencode", Label: "OpenCode", Name: "OpenCode", Command: "opencode", Install: "npm install --global --prefix \"$HOME/.local\" opencode-ai", Desktop: &Desktop{ID: "opencode", Title: "OpenCode Desktop", Documentation: "https://opencode.ai/desktop"}},
		{ID: "cursor", Label: "Cursor", Name: "Cursor", Desktop: &Desktop{ID: "cursor", Title: "Cursor · Linux", Documentation: "https://cursor.com/download"}},
		{ID: "antigravity", Label: "Antigravity", Name: "Antigravity", Desktop: &Desktop{ID: "antigravity", Title: "Antigravity · Linux", Documentation: "https://antigravity.google/download?os=linux"}},
		{ID: "vibe", Label: "Mistral Vibe", Name: "Mistral Vibe", Command: "vibe", Install: "uv tool install mistral-vibe"},
		{ID: "pi", Label: "Pi", Name: "Pi", Command: "pi", Install: "npm install --global --prefix \"$HOME/.local\" @mariozechner/pi-coding-agent"},
	}
}

func Lookup(id string) (Agent, error) {
	if id == "" {
		id = Default
	}
	for _, a := range List() {
		if a.ID == id {
			return a, nil
		}
	}
	return Agent{}, fmt.Errorf("不支持的 agent：%q", id)
}

func Argv(id string, login bool) ([]string, error) {
	a, err := Lookup(id)
	if err != nil {
		return nil, err
	}
	if a.Command == "" {
		return nil, fmt.Errorf("%s 请使用 Linux 桌面入口", a.Label)
	}
	args := []string{a.Command}
	if login {
		if !a.CanLogin {
			return nil, fmt.Errorf("请在 %s 内完成登录", a.Name)
		}
		args = append(args, a.Login...)
	}
	return args, nil
}
