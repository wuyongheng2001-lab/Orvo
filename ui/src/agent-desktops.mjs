export const BUILTIN_AGENT_PLUGIN = "cage-agents";

// These fixed desktop entries do not depend on old visibility preferences or
// CLI catalogs, including while the backend is still connecting.
export const desktopAgents = Object.freeze([
  { id: "codex", label: "Codex", title: "Codex · Linux Preview" },
  { id: "opencode", label: "OpenCode", title: "OpenCode Desktop" },
  { id: "cursor", label: "Cursor", title: "Cursor · Linux" },
  { id: "antigravity", label: "Antigravity", title: "Antigravity · Linux" },
].map(Object.freeze));

export function agentDesktopPages() {
  return desktopAgents.map(agent => ({
    key: `app:${BUILTIN_AGENT_PLUGIN}/${agent.id}`,
    kind: "desktop-app", plugin: BUILTIN_AGENT_PLUGIN,
    app: { id: agent.id, title: agent.title }, title: agent.title,
  }));
}
