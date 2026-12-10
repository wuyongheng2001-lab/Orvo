import React, { useEffect, useState } from "react";
import { Download, LoaderCircle, RefreshCw, Terminal } from "lucide-react";
import { api } from "./api";
import { SafetyMessage } from "./safety-message";
import { useTranslation } from "./interface-language.mjs";
import { isVMLifecycleJobRunning } from "./plugin-desktop-app-state.mjs";

export function AgentCLI({ agent, status, visible = true, onDetails, onRun, compact = false, children }) {
  const tr = useTranslation();
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [posting, setPosting] = useState(false);
  const [operation, setOperation] = useState(null);
  const [revision, setRevision] = useState(0);
  const path = `/agents/${encodeURIComponent(agent)}/cli`;
  const global = status?.job;
  const ownGlobal = global?.kind === "agent-cli-install" && global.target === `agent-cli/${agent}` ? global : null;
  const jobID = operation?.id || ownGlobal?.id || "";
  const busy = posting || Boolean(operation?.running || ownGlobal?.running);
  const canRead = visible && status?.vm_running && !isVMLifecycleJobRunning(global);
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
          setOperation(job);
          if (job.running) { timer = setTimeout(poll, 800); return; }
          if (job.error || job.canceled) jobError = job.error || tr("操作已取消");
        }
        const next = await api(path + "/status");
        if (!disposed) { setState(next); setError(jobError); }
      } catch (e) {
        if (!disposed) {
          setError(e.message);
          if (jobID) timer = setTimeout(poll, 1500);
        }
      }
    };
    void poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [path, jobID, canRead, global?.running, revision, tr]);
  const install = async () => {
    setPosting(true); setError("");
    try { setOperation(await api(path + "/install", {})); }
    catch (e) { setError(e.message); }
    finally { setPosting(false); }
  };
  const refresh = () => { setError(""); setRevision(n => n + 1); };
  const failure = error || state?.error;
  return <section className={`agent-install-card agent-cli${compact ? " compact" : ""}`} aria-label={tr("命令行工具")}>
    <div className="agent-install-card-title"><Terminal size={19} aria-hidden="true" /><h3>{tr("命令行工具")}</h3>
      <button className="icon-button" disabled={!canRead || busy} aria-label={tr("刷新 CLI 状态")} title={tr("刷新 CLI 状态")} onClick={refresh}><RefreshCw size={14} /></button>
    </div>
    <p className="agent-cli-version">{state?.name || "CLI"}{state?.version ? ` · ${state.version}` : state?.installed ? ` · ${tr("已安装")}` : ""}</p>
    {failure && <p className="error-message" role="alert"><SafetyMessage message={failure} /></p>}
    <div className="desktop-actions">
      {busy ? <><span role="status"><LoaderCircle className="spin" size={15} />{tr("正在安装 CLI…")}</span><button className="quiet-button" onClick={onDetails}>{tr("操作详情")}</button></>
        : state?.installed && !state?.error ? <button disabled={!status?.vm_running || Boolean(global?.running)} onClick={() => onRun?.(agent)}><Terminal size={15} />{tr("运行 CLI")}</button>
        : <button className="primary" disabled={!status?.vm_running || Boolean(global?.running) || !state} onClick={install}><Download size={16} />{tr("下载并安装")}</button>}
      {failure && !busy && <button className="quiet-button" disabled={!canRead} onClick={refresh}>{tr("重新检测")}</button>}
      {!state && !failure && canRead && !busy && <span role="status">{tr("正在读取状态…")}</span>}
    </div>
    {children}
  </section>;
}
