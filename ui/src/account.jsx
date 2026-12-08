import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import { LoaderCircle, RefreshCw } from "lucide-react";
import { api, native, nativeAvailable } from "./api";
import { useTranslation } from "./interface-language.mjs";
import "./workspace-session.css";

// Private workspace service connection; no registration or password UI.
const WorkspaceContext = createContext(null);
export const useAccount = () => useContext(WorkspaceContext);

export function AccountProvider({ children }) {
  const [account, setAccount] = useState(null);
  const [error, setError] = useState("");
  const sequence = useRef(0);
  const refresh = useCallback(async () => {
    const request = ++sequence.current;
    try {
      const value = await api("/account");
      if (request === sequence.current) { setAccount(value); setError(""); }
      return value;
    } catch (error) {
      if (request === sequence.current) setError(error.message);
      throw error;
    }
  }, []);
  useEffect(() => {
    let active = true, timer;
    const poll = async () => {
      try { await refresh(); } catch { /* Retain the last service state. */ }
      if (active) timer = setTimeout(poll, document.hidden ? 15000 : 5000);
    };
    const start = async () => {
      try {
        if (location.hash) {
          await api("/session", { token: location.hash.slice(1) });
          history.replaceState(null, "", location.pathname);
        }
        window.dispatchEvent(new Event("cage-session-ready"));
        if (active) await poll();
      } catch (error) { if (active) setError(error.message); }
    };
    void start();
    return () => { active = false; sequence.current++; clearTimeout(timer); };
  }, [refresh]);
  return <WorkspaceContext.Provider value={{ account, error, refresh }}>{children}</WorkspaceContext.Provider>;
}

export function AccountGate({ children }) {
  const { account, error, refresh } = useAccount();
  const tr = useTranslation();
  useEffect(() => {
    if (account?.unlocked && nativeAvailable()) void native("workbenchReady").catch(() => {});
  }, [account?.unlocked]);
  if (account?.unlocked) return children;
  return <main className="workspace-connection" aria-live="polite">
    <LoaderCircle size={26} className="spin" />
    <h1>{tr("正在连接工作区")}</h1>
    {error && <p role="alert">{error}</p>}
    {account && !account.unlocked && <p>{tr("本机工作区尚未就绪，请检查本地服务或使用独立配置目录。")}</p>}
    <button onClick={() => refresh().catch(() => {})}><RefreshCw size={16} />{tr("重新连接")}</button>
  </main>;
}

export function AccountMenu() {
  const tr = useTranslation();
  return <span className="sidebar-workspace-label">{tr("本机工作区")}</span>;
}
