export const BUILTIN_AGENT_PLUGIN = "orvo";

// Keep the selected desktop plus at most two previously used desktop viewers.
export function rememberAgentDesktop(recent, key) {
  return recent[0] === key ? recent : [key, ...recent.filter(item => item !== key)].slice(0, 3);
}

// Definitions remain available when hidden; visibility never changes installs.
export const desktopAgents = Object.freeze([
  {
    "id": "codex",
    "label": "Codex",
    "title": "Codex"
  },
  {
    "id": "opencode",
    "label": "OpenCode",
    "title": "OpenCode"
  },
  {
    "id": "cursor",
    "label": "Cursor",
    "title": "Cursor"
  },
  {
    "id": "antigravity",
    "label": "Antigravity",
    "title": "Antigravity"
  },
  {
    "id": "claude",
    "label": "Claude",
    "title": "Claude"
  },
  {
    "id": "grok",
    "label": "Grok",
    "title": "Grok"
  },
  {
    "id": "copilot",
    "label": "GitHub Copilot",
    "title": "GitHub Copilot"
  }
].map(Object.freeze));

export function agentDesktopPages() {
  return desktopAgents.map(agent => ({
    key: `app:${BUILTIN_AGENT_PLUGIN}/${agent.id}`,
    kind: "desktop-app", plugin: BUILTIN_AGENT_PLUGIN,
    app: { id: agent.id, title: agent.title }, title: agent.title,
  }));
}
