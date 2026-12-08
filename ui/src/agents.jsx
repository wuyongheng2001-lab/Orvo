import React from "react";
import { Bot, Monitor } from "lucide-react";
import { desktopAgents } from "./agent-desktops.mjs";
import "./agents.css";

export { agentDesktopPages, BUILTIN_AGENT_PLUGIN } from "./agent-desktops.mjs";

export function AgentNavigation({ selected, onDesktop }) {
  return <div className="agent-navigation" role="group" aria-label="Agents">
    <div className="agent-navigation-heading"><Bot size={16} aria-hidden="true" /><span>Agents</span></div>
    {desktopAgents.map(agent => <button key={agent.id}
      className={`sidebar-link ${selected === agent.id ? "selected" : ""}`}
      aria-current={selected === agent.id ? "page" : undefined}
      onClick={() => onDesktop(agent.id)}>
      <Monitor size={17} aria-hidden="true" /><span>{agent.label}</span>
    </button>)}
  </div>;
}
