package workbench

import (
	_ "embed"
	"encoding/json"

	"github.com/Lee-xeo/Claude-Cage/internal/hostbridge"
)

const builtinAgentPlugin = "cage-agents"

// These definitions and the resolver are compiled into this edition. They do
// not read installed plugins or inherit the original Cage profile's credentials.
//
//go:embed agent-desktops.json
var agentDesktopDefinitions []byte

//go:embed agent-desktop-resolve.py
var agentDesktopResolver []byte

func builtinAgentDesktopTarget(id string) (desktopAppTarget, bool) {
	var apps []hostbridge.DesktopApp
	if json.Unmarshal(agentDesktopDefinitions, &apps) != nil {
		return desktopAppTarget{}, false
	}
	for _, app := range apps {
		if app.ID == id {
			return desktopAppTarget{plugin: builtinAgentPlugin, app: app, id: desktopAppInstance(builtinAgentPlugin, id), resolver: agentDesktopResolver}, true
		}
	}
	return desktopAppTarget{}, false
}
