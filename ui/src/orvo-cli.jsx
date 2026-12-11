import React, { useEffect, useRef, useState } from "react";
import { ArrowUp, ChevronRight, FolderOpen, LoaderCircle, Settings2, Square, SquareTerminal, Terminal } from "lucide-react";
import { api } from "./api";
import { useTranslation } from "./interface-language.mjs";
import { projectName } from "./workspace-state.mjs";
import { InlineSelect } from "./inline-select";
import "./orvo-cli.css";

export const orvoCLIPhases = {
  preparing: "准备项目",
  planning: "正在处理",
  delegated: "已分工",
  clarifying: "需要补充信息",
  implementing: "改代码",
  reviewing: "审查",
  review_result: "审查意见",
  revising: "返修",
  applying: "写回项目",
  stopping: "正在停止",
  stopped: "已停止",
  blocked: "需要处理",
  completed: "已完成",
  discussion_plan: "已分工",
  member_reply: "已完成",
  member_unavailable: "需要处理",
  specialist: "专项分析",
  specialist_result: "专项分析",
  specialist_unavailable: "需要处理",
  peer_question: "向成员提问",
  peer_answer: "回复成员",
  peer_unavailable: "成员暂未回应",
  handoff: "任务接棒",
};

export function orvoCLINeedsAttention(task) {
  return !task?.running && ["blocked", "clarifying"].includes(task?.phase);
}

export function useOrvoCLI({ ready, visible, settingsOpen, connection, onBlocked }) {
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [refresh, refreshNow] = useState(0);
  const reported = useRef("");
  const onBlockedRef = useRef(onBlocked);
  onBlockedRef.current = onBlocked;
  const current = state?.connection === connection ? state : null;
  const running = Boolean(current?.task?.running);
  const activeConnection = useRef(connection);
  activeConnection.current = connection;

  useEffect(() => {
    if (!ready && !running && !settingsOpen && !visible) return;
    const controller = new AbortController();
    let timer;
    const load = async () => {
      try {
        const value = await api("/orvo-cli", undefined, undefined, {}, { signal: controller.signal });
        if (controller.signal.aborted) return;
        setState({ ...value, connection });
        setError("");
        if (orvoCLINeedsAttention(value.task)) {
          const key = connection + ":" + value.task.id;
          if (reported.current !== key) {
            reported.current = key;
            onBlockedRef.current(value.task);
          }
        }
        if (visible || value.task?.running) timer = setTimeout(load, value.task?.running ? 1000 : 4000);
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (visible || running || settingsOpen) {
          setError(failure.message);
          timer = setTimeout(load, 3000);
        }
      }
    };
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [ready, visible, settingsOpen, connection, running, refresh]);

  return {
    task: current?.task,
    leader: current?.leader || "",
    turns: current?.turns || [],
    providers: current?.providers || [],
    error,
    async saveLeader(leader) {
      const saved = await api("/orvo-cli/settings", { leader });
      if (activeConnection.current !== connection) return;
      setState(previous => ({ ...previous, connection, leader: saved.leader }));
      refreshNow(value => value + 1);
    },
    async start(input) {
      const { task } = await api("/orvo-cli", input);
      if (activeConnection.current !== connection) return;
      if (task) setState(previous => ({ ...previous, connection, task }));
      refreshNow(value => value + 1);
    },
    async stop(task) {
      await api("/orvo-cli/stop", { id: task.id });
      if (activeConnection.current === connection) refreshNow(value => value + 1);
    },
  };
}

export function OrvoCLISettings({ model }) {
  const tr = useTranslation();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const save = async (leader) => {
    setPending(true);
    setError("");
    try { await model.saveLeader(leader); }
    catch (failure) { setError(failure.message); }
    finally { setPending(false); }
  };

  return <section>
    <div className="section-title"><h3>Orvo CLI</h3></div>
    <div className="orvo-cli-settings">
      <span>{tr("主模型")}</span>
      <InlineSelect aria-label={tr("主模型")} value={model.leader} onValueChange={save}
        disabled={pending || !model.providers.length}>
        {!model.leader && <option value="" disabled>{tr("选择主模型")}</option>}
        {model.providers.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </InlineSelect>
    </div>
    {(error || model.error) && <p role="alert">{error || model.error}</p>}
  </section>;
}

export function OrvoCLIPage({ model, projects, groups, selectedProject, ready, busy, onOpenCLI, onSettings }) {
  const tr = useTranslation();
  const { task, leader, turns, providers, error, start, stop } = model;
  const [chosenProject, setChosenProject] = useState(task?.input.workspace ?? null);
  const [prompt, setPrompt] = useState("");
  const [pending, setPending] = useState(false);
  const [actionError, setActionError] = useState("");
  const requestedProject = task?.running ? task.input.workspace : chosenProject;
  const workspace = requestedProject === "" || projects.includes(requestedProject) ? requestedProject
    : projects.includes(selectedProject) ? selectedProject : projects[0] || "";
  const activeTask = task?.input.workspace === workspace ? task : null;
  const history = turns.filter(turn => turn.workspace === workspace);
  const displayedTask = activeTask && history.at(-1)?.id !== activeTask.id;
  const needHelp = activeTask?.phase === "blocked" && !activeTask.running;
  const showProgress = activeTask && (activeTask.running || needHelp || !activeTask.leader ||
    activeTask.events.some(event => event.phase === "delegated"));
  const helper = needHelp ? activeTask.events.at(-1)?.agent : "";
  const editable = ready && !busy && !pending && !task?.running && Boolean(leader);
  const name = id => providers.find(item => item.id === id)?.name || id;
  const lastTurn = history.at(-1)?.id;
  const projectTitle = workspace ? projectName(workspace, groups) : tr("通用对话");
  const scroll = useRef(null);
  const following = useRef(true);
  useEffect(() => {
    following.current = true;
  }, [workspace, activeTask?.id]);
  useEffect(() => {
    if (scroll.current && following.current) scroll.current.scrollTop = scroll.current.scrollHeight;
  }, [workspace, activeTask?.id, lastTurn]);
  const act = async (fn) => {
    setPending(true);
    setActionError("");
    try { await fn(); }
    catch (failure) { setActionError(failure.message); }
    finally { setPending(false); }
  };
  const submit = (event) => {
    event.preventDefault();
    if (!editable || !prompt.trim()) return;
    void act(async () => {
      await start({ workspace, prompt });
      setPrompt("");
    });
  };

  return <section className="orvo-cli-page">
    <header className="orvo-cli-context orvo-cli-width">
      <div className="orvo-cli-project">
        <InlineSelect aria-label={tr("项目")} value={workspace} onValueChange={setChosenProject}
          displayLabel={<><FolderOpen size={16} aria-hidden="true" /><span>{projectTitle}</span></>}
          disabled={pending || task?.running}>
          <option value="">{tr("通用对话")}</option>
          {projects.map(path => <option key={path} value={path}>{projectName(path, groups)}</option>)}
        </InlineSelect>
      </div>
      <button className="orvo-cli-leader" type="button" title={tr("设置")} onClick={onSettings}>
        <span>{leader ? tr("主模型") : tr("选择主模型")}</span>
        {leader && <strong>{name(leader)}</strong>}
        <Settings2 size={14} aria-hidden="true" />
      </button>
    </header>

    <div className="orvo-cli-scroll" ref={scroll} onScroll={event => {
      const { scrollTop, scrollHeight, clientHeight } = event.currentTarget;
      following.current = scrollHeight - clientHeight - scrollTop < 48;
    }}>
      <div className="orvo-cli-conversation orvo-cli-width">
        {!history.length && !activeTask && <div className="orvo-cli-empty">
          <div className="orvo-cli-empty-icon"><SquareTerminal size={29} strokeWidth={1.6} aria-hidden="true" /></div>
          <h2>{tr("开始对话")}</h2>
        </div>}
        {history.length > 0 && <div className="orvo-cli-chat" aria-live="polite">
          {history.map(turn => <article key={turn.id} className="orvo-cli-turn">
            <p className="orvo-cli-user" dir="auto">{turn.prompt}</p>
            <div className="orvo-cli-reply" data-phase={turn.phase}>
              <span className="orvo-cli-avatar"><SquareTerminal size={16} aria-hidden="true" /></span>
              <div className="orvo-cli-reply-body">
                <strong>{["blocked", "stopped"].includes(turn.phase) ? "Orvo CLI" : name(turn.leader)}</strong>
                <p dir="auto">{turn.answer}</p>
              </div>
            </div>
          </article>)}
        </div>}
        {displayedTask && <p className="orvo-cli-user" dir="auto">{activeTask.input.prompt}</p>}
        {showProgress && <section className="orvo-cli-task" aria-label={tr("协作进度")}>
          <details key={activeTask.id}>
            <summary>
              <ChevronRight className="orvo-cli-disclosure" size={15} aria-hidden="true" />
              <span>{tr("协作进度")}</span>
              <span className="orvo-cli-progress-phase" role="status" data-phase={activeTask.phase}>
                {activeTask.running && <LoaderCircle className="orvo-cli-spinner" size={14} aria-hidden="true" />}
                {tr(orvoCLIPhases[activeTask.phase] || "协作进度")}
              </span>
            </summary>
            <ol className="orvo-cli-events">
              {activeTask.events.map((event, index) => <li key={index} data-phase={event.phase}>
                <strong>{event.agent && name(event.agent) + " · "}{tr(orvoCLIPhases[event.phase] || "协作进度")}
                  {event.round ? " · " + tr("第 {0} 轮", event.round) : ""}</strong>
                <p>{event.message}</p>
              </li>)}
            </ol>
          </details>
          {needHelp && <div className="orvo-cli-actions">
            {helper && <button type="button" disabled={!ready || busy} onClick={() => onOpenCLI(helper, workspace || undefined)}>
              <Terminal size={15} aria-hidden="true" />{tr("打开相关 CLI")}
            </button>}
            <button type="button" disabled={!editable}
              onClick={() => void act(() => start({ workspace, prompt: activeTask.input.prompt }))}>{tr("重试")}</button>
          </div>}
        </section>}
      </div>
    </div>

    <form className="orvo-cli-form orvo-cli-width" onSubmit={submit}>
      <div className="orvo-cli-composer">
        <textarea aria-label={tr("消息")} placeholder={tr("消息")} rows={2} maxLength={4000} value={prompt}
          onChange={event => setPrompt(event.target.value)} disabled={!ready || !leader}
          onKeyDown={event => {
            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing && event.keyCode !== 229) submit(event);
          }} />
        {activeTask?.running ? <button className="orvo-cli-submit" type="button" aria-label={tr("停止协作")}
          title={tr("停止协作")} onClick={() => void act(() => stop(activeTask))}
          disabled={pending || ["stopping", "applying"].includes(activeTask.phase)}>
          <Square size={15} fill="currentColor" aria-hidden="true" />
        </button> : <button className="orvo-cli-submit primary" type="submit" aria-label={tr("发送")} title={tr("发送")}
          aria-keyshortcuts="Enter"
          disabled={!editable || !prompt.trim()}>
          <ArrowUp size={19} strokeWidth={2.2} aria-hidden="true" />
        </button>}
      </div>
      {!ready && <p className="orvo-cli-message">{tr("请先启动 Linux 环境")}</p>}
      {(actionError || error || activeTask?.history_error) && <p className="orvo-cli-message" role="alert">
        {actionError || error || activeTask.history_error}
      </p>}
    </form>
  </section>;
}
