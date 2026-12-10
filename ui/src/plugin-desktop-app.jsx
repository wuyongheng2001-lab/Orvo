import React, { useEffect, useRef, useState } from "react";
import { Download, FolderOpen, Maximize, Monitor, Power, RefreshCw, Trash2 } from "lucide-react";
import { api, nativeAvailable } from "./api";
import { localizeBackendMessage } from "./backend-message.mjs";
import { DesktopPane } from "./account-desktops";
import { BrowserUploads } from "./browser-uploads";
import { ProjectDialog } from "./project-dialog";
import { SafetyMessage } from "./safety-message";
import { useWindowVisibility } from "./window-visibility";
import { useTranslation } from "./interface-language.mjs";
import { derivePluginDesktopAppState } from "./plugin-desktop-app-state.mjs";
import { AgentCLI } from "./agent-cli";
import { isWindows } from "./platform.mjs";
import "./desktop-app.css";

export const desktopAppPath = (plugin, app) =>
  `/desktop-apps/${encodeURIComponent(plugin)}/${encodeURIComponent(app)}`;

// PluginDesktopApp is a vendor's application that a plugin runs in the
// environment: installed from the vendor's source at its latest release,
// updated from here, and shown in a display of its own.
export function PluginDesktopApp({ plugin, app, titleId, hidden = false, autoStart = true, refreshSignal = 0, onRunningChange, onSessionAction, sessionAction, onInstanceChange, status, uploads = [], visible = true, keyboard, systemClipboard = true,
  onStatus, onFallback, onConfirm, onDetails, onErrorDetails, onProjectOpened, agentCLI = false, onRunCLI, systemDesktop = false, onShareFolder,
  desktopQuality, onDesktopQualityChange }) {
  const tr = useTranslation();
  const displayTitle = systemDesktop ? tr("Linux 桌面") : app.title;
  const path = desktopAppPath(plugin, app.id);
  const windowVisible = useWindowVisibility();
  const root = useRef(null);
  const [state, setState] = useState(null);
  const [entered, setEntered] = useState(false);
  const [reconnect, setReconnect] = useState(0);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [jobID, setJobID] = useState("");
  const [pollRevision, setPollRevision] = useState(0);
  const [closedChooser, setClosedChooser] = useState("");
  const opened = useRef(false);
  const seenJob = useRef(false);
  const launchAfterJob = useRef("");
  const lastRunning = useRef(null);
  const {
    ownJob,
    ownGlobalJobRunning,
    otherGlobalJobRunning,
    sessionBlockedByGlobalJob,
    sessionBusy,
    maintenanceBusy,
    canPollStatus,
    progressMessage,
    progressHasDetails,
    refreshDisabled,
  } = derivePluginDesktopAppState({
    plugin,
    appID: app.id,
    status,
    state,
    submitting: submitting || Boolean(sessionAction),
    jobID,
    visible,
    windowVisible,
  });
  const maintenanceHint = otherGlobalJobRunning ? tr("另一个操作仍在进行，请稍候") : undefined;
  const refresh = async (valid = () => true) => {
    try {
      const value = await api(path + "/status");
      if (valid()) { setState(value); setError(""); }
      return value;
    } catch (e) {
      if (valid()) setError(e.message);
      return null;
    }
  };
  const run = async (action) => {
    setSubmitting(true);
    setError("");
    try {
      const job = await api(`${path}/${action}`, {});
      if (job?.local) {
        onSessionAction?.(action);
        setState((prev) => prev
          ? { ...prev, busy: true, action, message: job.message || prev.message, error: "" }
          : prev);
        setPollRevision((n) => n + 1);
      } else if (job?.id) {
        if (action === "install" || action === "update") launchAfterJob.current = job.id;
        seenJob.current = false;
        setJobID(job.id);
      }
    } catch (e) {
      setError(e.message);
    } finally {
      setSubmitting(false);
    }
  };
  useEffect(() => {
    opened.current = false;
    seenJob.current = false;
    launchAfterJob.current = "";
    lastRunning.current = null;
    setEntered(false);
    setJobID("");
    setError("");
    setState(null);
  }, [path]);
  useEffect(() => {
    if (systemDesktop && (!status?.vm_running || (lastRunning.current && state && !state.running))) {
      setEntered(false);
    }
    if (!state) return;
    const isRunning = Boolean(state.running);
    if (lastRunning.current !== isRunning) {
      lastRunning.current = isRunning;
      onRunningChange?.(isRunning);
    }
  }, [state, onRunningChange, status?.vm_running, systemDesktop]);
  useEffect(() => {
    if (ownJob && status?.job?.running && status.job.id && jobID !== status.job.id) {
      seenJob.current = true;
      setJobID(status.job.id);
    }
  }, [ownJob, status?.job?.id, status?.job?.running, jobID]);
  useEffect(() => {
    if (!canPollStatus) return;
    let disposed = false, timer;
    const poll = async () => {
      const value = await refresh(() => !disposed);
      if (disposed) return;
      if (value && !opened.current) {
        if (autoStart && value.installed && !value.running && !value.failed && !value.busy && !sessionBlockedByGlobalJob && !ownGlobalJobRunning && !jobID) {
          opened.current = true;
          await run("start");
        } else if (!autoStart || value.running || value.busy || value.failed || !value.installed) {
          opened.current = true;
        }
      }
      if (!disposed) timer = setTimeout(poll, value?.busy ? 800 : 5000);
    };
    poll();
    return () => { disposed = true; clearTimeout(timer); };
  }, [canPollStatus, path, autoStart, sessionBlockedByGlobalJob, ownGlobalJobRunning, pollRevision, refreshSignal]);
  useEffect(() => {
    if (!jobID) return;
    if (status?.job?.id === jobID) {
      seenJob.current = true;
      if (status.job.running) return;
      setJobID("");
      if (status.job.error || status.job.canceled) {
        setError(status.job.error || tr("操作已取消"));
        return;
      }
      const shouldLaunch = !systemDesktop && (!agentCLI || launchAfterJob.current === jobID);
      if (shouldLaunch && ["desktop-app-install", "desktop-app-update"].includes(status.job.kind)) run("start");
      else refresh();
      return;
    }
    if (seenJob.current && status?.job?.id && status.job.id !== jobID) {
      seenJob.current = false;
      setJobID("");
      void refresh();
    }
  }, [status?.job, jobID]);
  // The instance ID comes from this application's own status, which the
  // workbench answers only for the plugin and app in this view's path.
  const desktopReady = state?.running && status?.vm_running && (!systemDesktop || entered);
  const runningInstance = !hidden && desktopReady && state.id ? state.id : "";
  const instanceReport = useRef(onInstanceChange);
  instanceReport.current = onInstanceChange;
  useEffect(() => {
    instanceReport.current?.(runningInstance);
    return () => instanceReport.current?.("");
  }, [runningInstance]);
  const appUploads = uploads.filter((item) => !hidden && (!systemDesktop || entered) && state?.id && item.desktop === state.id);
  const directoryRequest = appUploads.find((item) => item.directory && item.id !== closedChooser);
  const update = async () => {
    if (state?.running && !await onConfirm({ title: tr("更新 {0}？", displayTitle), body: tr("请先保存应用内的工作。更新会关闭应用，安装官方最新版本后重新打开；登录与设置继续保留。"), confirm: tr("更新应用") })) return;
    run("update");
  };
  const remove = async () => {
    if (!await onConfirm({ title: tr("卸载 {0}？", displayTitle), body: tr("卸载会删除应用文件。登录、设置和项目留在环境中，重新安装后继续使用。"), confirm: tr("卸载应用") })) return;
    run("remove");
  };
  const enter = () => {
    if (systemDesktop) setEntered(true);
    if (!state?.running) void run("start");
  };
  const stopDesktop = async () => {
    if (!await onConfirm({ title: tr("停止 Linux 桌面？"), body: tr("桌面中的程序将关闭，请先保存工作。"), confirm: tr("停止桌面") })) return;
    await run("stop");
  };
  const fullscreen = async () => {
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else await root.current.requestFullscreen();
    } catch { onStatus?.(tr("当前窗口暂不支持全屏。")); }
  };
  const shareFolder = onShareFolder && <button className="quiet-button" onClick={onShareFolder}>
    <FolderOpen size={16} aria-hidden="true" />{tr("共享本机文件夹")}
  </button>;
  const windowsDesktop = isWindows && nativeAvailable();
  const adjustableQuality = windowsDesktop && (systemDesktop || agentCLI);
  const sharp = adjustableQuality && desktopQuality === "sharp";
  const desktopQualityControl = adjustableQuality && (
    <select className="desktop-quality-select" aria-label={tr("桌面画质")} value={desktopQuality} onChange={event => onDesktopQualityChange(event.target.value)}>
      <option value="smooth">{tr("流畅模式")}</option>
      <option value="sharp">{tr("清晰模式")}</option>
    </select>
  );
  let visibleError = error || state?.error;
  if (!visibleError && state?.failed) {
    visibleError = state.failure_reason === "oom-kill"
      ? tr("环境内存不足，{0} 已被系统关闭。请在设置中检查计算资源后重新打开。", displayTitle)
      : tr("{0} 未能启动。可重新打开，或点“更新应用”安装官方最新版本；仍失败时可能需要升级插件。", displayTitle);
  }
  return (
    <section ref={root} className="claude-desktop-view plugin-desktop-app" hidden={hidden} aria-label={displayTitle}>
      <h1 id={titleId} className="sr-only" tabIndex={-1}>{displayTitle}</h1>
      {systemDesktop && desktopReady && <header className="linux-desktop-toolbar">
        <strong>{displayTitle}</strong>
        {desktopQualityControl}
        {shareFolder}
        <button className="icon-button" aria-label={tr("重新连接桌面")} title={tr("重新连接桌面")} onClick={() => setReconnect(n => n + 1)}><RefreshCw size={16} /></button>
        <button className="icon-button" aria-label={tr("切换桌面全屏")} title={tr("切换桌面全屏")} onClick={fullscreen}><Maximize size={16} /></button>
        <button disabled={sessionBusy} onClick={stopDesktop}><Power size={15} />{tr("停止桌面")}</button>
      </header>}
      {agentCLI && state?.running && (
        <AgentCLI agent={app.id} status={status} visible={visible} onDetails={onDetails} onRun={onRunCLI} compact>
          {desktopReady && desktopQualityControl}
        </AgentCLI>
      )}
      {!nativeAvailable() && <BrowserUploads requests={appUploads} onStatus={onStatus} />}
      {directoryRequest && status && <ProjectDialog
        key={directoryRequest.id}
        status={status}
        activate={false}
        onClose={() => {
          setClosedChooser(directoryRequest.id);
          void api("/input/files/cancel", { target: "desktop", id: directoryRequest.id, desktop: directoryRequest.desktop }).catch((e) => onStatus?.(e.message));
        }}
        onOpened={async (workspace) => {
          await api("/input/files/directory", { target: "desktop", id: directoryRequest.id, desktop: directoryRequest.desktop, workspace });
          setClosedChooser(directoryRequest.id);
          await onProjectOpened?.(workspace);
        }}
      />}
      {visibleError && (
        <div className="connection-banner" role="alert">
          <SafetyMessage message={visibleError} />
          {onErrorDetails && <button onClick={() => onErrorDetails({ title: displayTitle, error: visibleError, log: error ? "" : state?.log })}>{tr("操作详情")}</button>}
        </div>
      )}
      {progressMessage && (
        <div className="desktop-progress" role="status">
          <RefreshCw size={16} className="spin" />
          {localizeBackendMessage(progressMessage, tr)}
          {progressHasDetails && onDetails && <button className="text-button" onClick={onDetails}>{tr("查看进度")}</button>}
        </div>
      )}
      <div className="desktop-screen">
        {desktopReady ? (
          <div className="account-desktop-panes">
            <DesktopPane
              key={reconnect}
              account={{ id: state.id, label: displayTitle }}
              claudeDesktop
              path={path}
              heading={displayTitle}
              showHeader={false}
              inputLabel={tr("{0} 输入", displayTitle)}
              closeLabel="关闭应用"
              visible={visible}
              windowVisible={windowVisible}
              retainConnection={agentCLI || systemDesktop}
              focused
              onFocus={() => {}}
              keyboard={keyboard}
              maxPixels={windowsDesktop ? (sharp ? 3840 * 2160 : 1920 * 1080) : undefined}
              systemClipboard={systemClipboard}
              onStatus={onStatus}
              onFallback={onFallback}
              onControl={() => {}}
              busy={sessionBusy}
              close={systemDesktop ? stopDesktop : () => run("stop")}
            />
          </div>
        ) : (
          <div className="desktop-empty">
            <Monitor size={36} />
            <div className="desktop-empty-heading">
              <h2>{displayTitle}</h2>
              {state?.version && <span className="desktop-version">{`v${state.version}`}</span>}
            </div>
            <p>{systemDesktop ? tr("在 Linux 文件管理器中访问虚拟机文件和已共享的本机文件夹。")
              : tr("在环境中运行官方应用。应用从官方渠道安装，默认使用最新版本，登录与数据保留在环境里。")}</p>
            <div className={agentCLI ? "agent-install-grid" : undefined}>
            <section className={agentCLI ? "agent-install-card" : undefined} aria-label={agentCLI ? tr("桌面应用") : undefined}>
            {agentCLI && <div className="agent-install-card-title"><Monitor size={19} aria-hidden="true" /><h3>{tr("桌面应用")}</h3></div>}
            {agentCLI && <p className="agent-install-note">{tr("Linux 版应用，在 Orvo 内独立打开。")}</p>}
            <div className="desktop-actions">
              {state ? (
                !state.installed ? (
                  <button className="primary" disabled={maintenanceBusy || !status?.vm_running} title={maintenanceHint} onClick={() => run("install")}>
                    <Download size={16} />{systemDesktop ? tr("安装桌面") : tr("下载并安装")}
                  </button>
                ) : (
                  <>
                    <button className="primary" disabled={sessionBusy || !status?.vm_running} onClick={enter}>
                      <Monitor size={16} />{systemDesktop ? tr("进入桌面") : tr("打开应用")}
                    </button>
                    <button className="quiet-button" disabled={maintenanceBusy} title={maintenanceHint} onClick={update}>
                      {systemDesktop ? tr("修复桌面") : tr("更新应用")}
                    </button>
                    {!systemDesktop && <button className="quiet-button" disabled={maintenanceBusy} title={maintenanceHint} onClick={remove}>
                      <Trash2 size={15} />{tr("卸载")}
                    </button>}
                  </>
                )
              ) : !status?.vm_running ? (
                <button className="primary" disabled>
                  <Download size={16} />{systemDesktop ? tr("安装桌面") : tr("下载并安装")}
                </button>
              ) : error ? (
                <button className="quiet-button" disabled={refreshDisabled} onClick={() => refresh()}>
                  {tr("重新读取状态")}
                </button>
              ) : null}
              {shareFolder}
            </div>
            </section>
            {agentCLI && <AgentCLI agent={app.id} status={status} visible={visible} onDetails={onDetails} onRun={onRunCLI} />}
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
