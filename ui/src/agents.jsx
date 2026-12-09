import React, { useEffect, useRef, useState } from "react";
import { Bot, Monitor, Power, SlidersHorizontal } from "lucide-react";
import { desktopAgents } from "./agent-desktops.mjs";
import { api } from "./api";
import { getClientContext } from "./client-context.mjs";
import { Modal } from "./modal";
import { SafetyMessage } from "./safety-message";
import { useTranslation } from "./interface-language.mjs";
import "./agents.css";

export { agentDesktopPages, BUILTIN_AGENT_PLUGIN } from "./agent-desktops.mjs";

export function AgentNavigation(props) {
  // A different connection has its own profile; never flash the previous list.
  return <AgentNavigationContent key={getClientContext().connection_id} {...props} />;
}

function AgentNavigationContent({ selected, onDesktop, onHideCurrent, running, canStop, onStop }) {
  const tr = useTranslation();
  const [enabled, setEnabled] = useState(null);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  const [draft, setDraft] = useState(null);
  const [saveError, setSaveError] = useState("");
  const [saving, setSaving] = useState(false);
  const readGeneration = useRef(0);
  useEffect(() => {
    let disposed = false;
    const generation = ++readGeneration.current;
    api("/agents").then(data => {
      if (!Array.isArray(data.enabled_agents)) throw new Error(tr("读取 Agent 展示设置失败，请重试或重新选择。"));
      if (!disposed && generation === readGeneration.current) { setEnabled(data.enabled_agents); setError(""); }
    }).catch(e => { if (!disposed && generation === readGeneration.current) setError(e.message); });
    return () => { disposed = true; };
  }, [revision, tr]);
  useEffect(() => {
    if (enabled && selected && !enabled.includes(selected)) onHideCurrent?.();
  }, [enabled, selected, onHideCurrent]);
  const open = () => { setDraft([...(enabled || [])]); setSaveError(""); };
  const save = async () => {
    setSaving(true); setSaveError("");
    try {
      const data = await api("/agents", { enabled_agents: draft });
      // A slower read started before this save cannot restore an older list.
      readGeneration.current++;
      setEnabled(data.enabled_agents); setError(""); setDraft(null);
    } catch (e) { setSaveError(e.message); }
    finally { setSaving(false); }
  };
  return <div className="agent-navigation" role="group" aria-label="Agents">
    <div className="agent-navigation-heading"><Bot size={16} aria-hidden="true" /><span>Agents</span>
      <button className="icon-button" aria-label={tr("选择首页显示的 Agent")} title={tr("选择首页显示的 Agent")} onClick={open}>
        <SlidersHorizontal size={16} aria-hidden="true" />
      </button>
    </div>
    {error && <div className="agent-navigation-error" role="alert"><SafetyMessage message={error} />
      <button className="text-button" onClick={() => setRevision(n => n + 1)}>{tr("重试")}</button>
    </div>}
    {desktopAgents.filter(agent => enabled?.includes(agent.id)).map(agent => (
      <div key={agent.id} className={`sidebar-browser-row agent-navigation-row ${selected === agent.id ? "selected" : ""}`}>
        <button type="button" className="sidebar-link" aria-current={selected === agent.id ? "page" : undefined}
          onClick={() => onDesktop(agent.id)}>
          <Monitor size={17} aria-hidden="true" /><span>{agent.label}</span>
        </button>
        {running(agent.id) && <button type="button" className="icon-button agent-close-button"
          aria-label={tr("关闭 {0}", agent.label)} title={tr("关闭 {0}", agent.label)}
          disabled={!canStop(agent.id)} onClick={event => onStop(agent.id, event.currentTarget)}>
          <Power size={15} aria-hidden="true" />
        </button>}
      </div>
    ))}
    {enabled?.length === 0 && <p className="agent-navigation-empty">{tr("选择要显示的 Agent")}</p>}
    {draft && <Modal title="显示的 Agent" onClose={saving ? undefined : () => setDraft(null)} footer={<>
      <button className="button secondary" disabled={saving} onClick={() => setDraft(null)}>{tr("取消")}</button>
      <button className="button primary" disabled={saving} onClick={() => void save()}>{tr(saving ? "正在保存…" : "保存")}</button>
    </>}>
      <div className="agent-display-settings">
        <p>{tr("勾选的 Agent 会显示在侧栏。隐藏入口不会卸载应用或停止后台任务。")}</p>
        <div className="agent-display-actions">
          <button className="text-button" disabled={saving} onClick={() => setDraft(desktopAgents.map(a => a.id))}>{tr("全选")}</button>
          <button className="text-button" disabled={saving} onClick={() => setDraft([])}>{tr("全部隐藏")}</button>
        </div>
        <div className="agent-display-list">
          {desktopAgents.map(agent => <label key={agent.id}>
            <input type="checkbox" checked={draft.includes(agent.id)} disabled={saving}
              onChange={e => setDraft(current => e.target.checked ? [...current, agent.id] : current.filter(id => id !== agent.id))} />
            <span>{agent.label}</span>
          </label>)}
        </div>
        {saveError && <p className="error-message" role="alert"><SafetyMessage message={saveError} /></p>}
      </div>
    </Modal>}
  </div>;
}
