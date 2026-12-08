// The upstream structured conversation and account-desktop state cannot be
// reused for arbitrary CLI protocols. PTY sessions remain in /terminals; each
// agent owns its authentication and durable conversation history in the guest.
const noop = () => {};
const emptyProfiles = { accounts: [], scheduling: {}, load: noop };
const emptyDesktops = { panes: [], catalog: null, clear: noop, refresh: async () => ({ instances: [] }), act: noop, rename: noop };
const emptySessions = { sessions: [], loading: false, error: "", refresh: noop, continued: noop };
export const useAgentProfiles = () => emptyProfiles;
export const useAgentDesktops = () => emptyDesktops;
export const useAgentSessions = () => emptySessions;
export const sessionsChanged = noop;
export const desktopSessionRequest = async () => { throw new Error("请在 agent 终端中管理会话历史"); };
