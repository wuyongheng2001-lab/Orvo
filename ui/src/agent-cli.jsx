import React, { useEffect, useRef, useState } from "react";
import { Download, LoaderCircle, RefreshCw, Terminal, Trash2 } from "lucide-react";
import { api } from "./api";
import { SafetyMessage } from "./safety-message";
import { useTranslation } from "./interface-language.mjs";
import { isVMLifecycleJobRunning } from "./plugin-desktop-app-state.mjs";
import { useWindowVisibility } from "./window-visibility";
import { useAgentLatest } from "./use-agent-latest";

export function AgentCLI({ agent, status, visible = true, onDetails, onConfirm, onRun, compact = false }) {
  const tr = useTranslation();
  const windowVisible = useWindowVisibility();
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [pollError, setPollError] = useState("");
  const [posting, setPosting] = useState(false);
  const [operation, setOperation] = useState(null);
  const [revision, setRevision] = useState(0);
  const finishedJob = useRef("");
  const path = `/agents/${encodeURIComponent(agent)}/cli`;
  const global = status?.job;
  const ownGlobal = global?.kind?.startsWith("agent-cli-") && global.target === `agent-cli/${agent}` ? global : null;
  const jobID = (ownGlobal?.running && ownGlobal.id !== finishedJob.current ? ownGlobal.id : operation?.id) || "";
  const busy = posting || Boolean(jobID);
  const canRead = visible && windowVisible && status?.vm_running && !isVMLifecycleJobRunning(global);
  const latest = useAgentLatest(path, state?.version,
    canRead && state?.managed && state.installed && !busy && !global?.running, revision);
  useEffect(() => {
    if (!canRead) return;
    let disposed = false, timer;
    const poll = async () => {
      try {
        let jobError = "";
        if (jobID) {
          let job;
          try { job = await api(`/agent/jobs/${encodeURIComponent(jobID)}`); }
          catch (e) {
            if (e.status !== 404) throw e;
            // A restarted controller can lose a completed job record. Recheck
            // the executable instead of leaving an endless installing state.
            job = { id: jobID, running: false };
          }
          if (disposed) return;
          if (job.running) { setOperation(job); timer = setTimeout(poll, 800); return; }
          if (job.error || job.canceled) jobError = job.error || tr("操作已取消");
        }
        const next = await api(path + "/status");
        if (!disposed) {
          setState(next);
          setPollError("");
          if (jobID) {
            finishedJob.current = jobID;
            setOperation(null);
            setError(jobError);
            // A completed operation must be checked against the new local version.
            setRevision(n => n + 1);
          }
        }
      } catch (e) {
        if (!disposed) {
          setPollError(e.message);
          if (jobID) timer = setTimeout(poll, 1500);
        }
      }
    };
    void poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [path, jobID, canRead, global?.running, revision, tr]);
  const change = async action => {
    if (action === "remove" && !await onConfirm({
      title: tr("卸载 {0}？", (state.name || agent) + " CLI"),
      body: tr("卸载会删除应用文件。登录、设置和项目留在环境中，重新安装后继续使用。"),
      confirm: tr("卸载"),
    })) return;
    setPosting(true); setError("");
    try { setOperation(await api(path + "/" + action, {})); }
    catch (e) { setError(e.message); }
    finally { setPosting(false); }
  };
  const refresh = () => { setError(""); setPollError(""); setRevision(n => n + 1); };
  const failure = error || pollError || state?.error;
  const pendingKind = ownGlobal?.running ? ownGlobal.kind : operation?.kind;
  const operationLabel = pendingKind === "agent-cli-remove" ? tr("正在卸载…")
    : pendingKind === "agent-cli-update" ? tr("正在更新…") : tr("正在安装 CLI…");
  const disabled = busy || !status?.vm_running || Boolean(global?.running);
  return <section className={`agent-install-card agent-cli${compact ? " compact" : ""}`} aria-label={tr("命令行工具")}>
    <div className="agent-install-card-title"><Terminal size={19} aria-hidden="true" /><h3>{tr("命令行工具")}</h3>
      <button className="icon-button" disabled={!canRead || busy} aria-label={tr("刷新 CLI 状态")} title={tr("刷新 CLI 状态")} onClick={refresh}><RefreshCw size={14} /></button>
    </div>
    {failure && <p className="error-message" role="alert"><SafetyMessage message={failure} /></p>}
    <div className="desktop-actions">
      {state?.installed && !state.error ? <>
        <button disabled={disabled} onClick={() => onRun?.(agent)}><Terminal size={15} />{tr("运行 CLI")}</button>
        {latest && !busy && <button className="quiet-button" title={latest} disabled={disabled} onClick={() => change("update")}>{tr("更新")}</button>}
        <button className="quiet-button" disabled={disabled || !state.managed}
          title={!state.managed ? tr("请在原安装位置管理此 CLI") : undefined}
          onClick={() => change("remove")}><Trash2 size={15} />{tr("卸载")}</button>
      </> : <button className="primary" disabled={disabled || !state} onClick={() => change("install")}><Download size={16} />{tr("下载并安装")}</button>}
      {busy && <><span role="status"><LoaderCircle className="spin" size={15} />{operationLabel}</span>
        {ownGlobal?.running && <button className="quiet-button" onClick={onDetails}>{tr("操作详情")}</button>}</>}
      {failure && !busy && <button className="quiet-button" disabled={!canRead} onClick={refresh}>{tr("重新检测")}</button>}
      {!state && !failure && canRead && !busy && <span role="status">{tr("正在读取状态…")}</span>}
    </div>
  </section>;
}
