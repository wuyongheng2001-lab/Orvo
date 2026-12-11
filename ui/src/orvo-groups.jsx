import React, { useEffect, useRef, useState } from "react";
import { Archive, ArrowUp, AtSign, Check, ChevronRight, FolderOpen, LoaderCircle, MessagesSquare, MessageSquare, Plus, Reply, Settings2, Square, Terminal, Users, X } from "lucide-react";
import { api } from "./api";
import { useTranslation } from "./interface-language.mjs";
import { InlineSelect } from "./inline-select";
import { Modal } from "./modal";
import { orvoCLINeedsAttention, OrvoCLIPage, orvoCLIPhases } from "./orvo-cli";
import { projectName } from "./workspace-state.mjs";
import codexAvatar from "./group-agent-icons/codex.png";
import antigravityAvatar from "./group-agent-icons/antigravity.png";
import claudeAvatar from "./group-agent-icons/claude.png";
import copilotAvatar from "./group-agent-icons/copilot.svg";
import cursorAvatar from "./group-agent-icons/cursor.png";
import grokAvatar from "./group-agent-icons/grok.png";
import opencodeAvatar from "./group-agent-icons/opencode.png";
import piAvatar from "./group-agent-icons/pi.svg";
import vibeAvatar from "./group-agent-icons/vibe.png";
import "./orvo-groups.css";

const endpoint = "/orvo-cli/groups";
const groupPath = id => endpoint + "/" + encodeURIComponent(id);
const inChat = new Set(["member_reply", "member_unavailable",
  "specialist_result", "specialist_unavailable", "peer_question", "peer_answer", "peer_unavailable", "handoff",
  "review_result", "completed", "clarifying", "blocked", "stopped"]);
const modelPattern = /^[A-Za-z0-9][A-Za-z0-9_.:/+ @-]{0,127}$/;
const customModelChoice = "__custom__";
const avatars = new Map([
  ["codex", codexAvatar], ["antigravity", antigravityAvatar], ["claude", claudeAvatar],
  ["copilot", copilotAvatar], ["cursor", cursorAvatar], ["grok", grokAvatar],
  ["opencode", opencodeAvatar], ["pi", piAvatar], ["vibe", vibeAvatar],
]);

function modelName(member) {
  return member.model_label || member.model?.replace(/^gpt-([\d.]+)-(sol|astra)$/i,
    (_, version, variant) => "GPT-" + version + " " + variant[0].toUpperCase() + variant.slice(1)) || "";
}

function GroupAvatar({ agent, name }) {
  const src = avatars.get(agent);
  return <span className="orvo-group-avatar" data-agent={agent} data-brand={Boolean(src)} title={name} role="img" aria-label={name}>
    {src ? <img src={src} alt="" /> : <Terminal size={17} aria-hidden="true" />}
  </span>;
}

export function useOrvoGroups({ ready, visible, connection, onBlocked }) {
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [revision, refresh] = useState(0);
  const notify = useRef(onBlocked);
  notify.current = onBlocked;
  const current = state?.connection === connection ? state.items : [];
  const running = current.some(item => item.running);
  const observed = useRef({ connection, turns: new Map() });

  useEffect(() => {
    if (!visible && !running && !ready && revision === 0) return;
    const controller = new AbortController();
    let timer;
    const load = async () => {
      try {
        const items = await api(endpoint, undefined, undefined, {}, { signal: controller.signal });
        if (controller.signal.aborted) return;
        const previous = observed.current.connection === connection ? observed.current.turns : new Map();
        observed.current = { connection, turns: new Map(items.map(item => [item.id, item])) };
        for (const item of items) {
          const before = previous.get(item.id);
          if (before && orvoCLINeedsAttention(item) && (before.turn !== item.turn || before.phase !== item.phase)) {
            notify.current({ id: item.turn, group: item.id });
          }
        }
        setState({ connection, items });
        setError("");
        if (items.some(item => item.running)) timer = setTimeout(load, 1100);
        else if (visible) timer = setTimeout(load, 6000);
      } catch (failure) {
        if (controller.signal.aborted) return;
        setError(failure.message);
        if (visible || running) timer = setTimeout(load, 3000);
      }
    };
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [visible, running, ready, connection, revision]);

  return {
    items: current, error, loaded: state?.connection === connection,
    refresh: () => refresh(n => n + 1),
    forget(id) {
      observed.current.turns.delete(id);
      setState(previous => previous?.connection === connection
        ? { ...previous, items: previous.items.filter(item => item.id !== id) } : previous);
      refresh(n => n + 1);
    },
  };
}

export function OrvoGroupArchives({ onConfirm, onChanged }) {
  const tr = useTranslation();
  const [items, setItems] = useState(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState("");
  const [reload, setReload] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    api(endpoint + "?archived=1", undefined, undefined, {}, { signal: controller.signal })
      .then(list => { if (!controller.signal.aborted) setItems(list); })
      .catch(failure => { if (!controller.signal.aborted) setError(failure.message); });
    return () => controller.abort();
  }, [reload]);

  const change = async (item, remove) => {
    setPending(item.id);
    setError("");
    try {
      if (remove) {
        const confirmed = await onConfirm({
          title: tr("永久删除群聊「{0}」？", item.name),
          body: tr("这会删除该群的消息、协作记录和 Orvo 本地缓存。删除后无法恢复。"),
          confirm: "永久删除",
          danger: true,
        });
        if (!confirmed) return;
        await api(groupPath(item.id), undefined, "DELETE");
      } else {
        await api(groupPath(item.id) + "/archive", { archived: false });
      }
      setItems(list => list.filter(group => group.id !== item.id));
      onChanged();
    } catch (failure) {
      setError(failure.message);
      setReload(value => value + 1);
    } finally {
      setPending("");
    }
  };

  return <section className="orvo-group-archives">
    <div className="section-title"><h3>{tr("已归档群聊")}</h3></div>
    {items?.length > 0 && <div className="settings-card">
      {items.map(item => <div className="settings-row orvo-group-archive-row" key={item.id}>
        <div className="settings-row-copy">
          <strong>{item.name}</strong>
          <small>{item.purging
            ? tr("还有本地缓存待删除")
            : new Date(item.archived_at).toLocaleString(document.documentElement.lang, { dateStyle: "medium", timeStyle: "short" })}</small>
        </div>
        <div className="orvo-group-archive-actions">
          {!item.purging && <button type="button" disabled={Boolean(pending)} onClick={() => void change(item, false)}>{tr("取消归档")}</button>}
          <button type="button" disabled={Boolean(pending)} onClick={() => void change(item, true)}>{tr("永久删除")}</button>
        </div>
      </div>)}
    </div>}
    {items?.length === 0 && <p className="muted">{tr("暂无归档群聊")}</p>}
    {!items && !error && <p role="status">{tr("正在读取…")}</p>}
    {error && <p className="error-message" role="alert">{error}</p>}
  </section>;
}

function displayMember(member, providers, defaultText = "") {
  const name = providers.find(provider => provider.id === member.agent)?.name || member.agent;
  return [name, modelName(member) || defaultText].filter(Boolean).join(" · ");
}

function GroupEditor({ group, providers, projects, groups, selectedProject, onClose, onSaved }) {
  const tr = useTranslation();
  const nextRow = useRef(1);
  const [name, setName] = useState(group?.name || "");
  const [workspace, setWorkspace] = useState(group?.workspace ?? (projects.includes(selectedProject) ? selectedProject : ""));
  const [notes, setNotes] = useState(group?.notes || "");
  const [members, setMembers] = useState(group?.members || []);
  const [leader, setLeader] = useState(group?.leader || "");
  const [agent, setAgent] = useState("");
  const [choice, setChoice] = useState("");
  const [customModel, setCustomModel] = useState("");
  const [catalog, setCatalog] = useState(null);
  const modelCache = useRef(new Map());
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!agent || modelCache.current.has(agent)) return;
    const controller = new AbortController();
    api("/orvo-cli/models/" + encodeURIComponent(agent), undefined, undefined, {}, { signal: controller.signal })
      .then(result => {
        if (controller.signal.aborted) return;
        const value = { options: result.models || [], live: result.live };
        modelCache.current.set(agent, value);
        setCatalog({ agent, ...value });
      })
      .catch(() => {
        if (!controller.signal.aborted) setCatalog({ agent, options: [], live: false });
      });
    return () => controller.abort();
  }, [agent]);
  const catalogView = modelCache.current.get(agent) || (catalog?.agent === agent ? catalog : null);
  const options = new Map((catalogView?.options || []).map(item => [item.id, item.label]));
  const modelID = choice === customModelChoice ? customModel.trim() : choice;
  const duplicate = members.some(member => member.agent === agent && member.model === modelID);
  const canAdd = Boolean(agent) && !duplicate && members.length < 12 && (!modelID || modelPattern.test(modelID));
  const add = () => {
    if (!canAdd) return;
    const member = { id: "draft-" + nextRow.current++, agent, model: modelID, model_label: options.get(modelID) || "" };
    setMembers([...members, member]);
    if (!leader) setLeader(member.id);
    setChoice("");
    setCustomModel("");
  };
  const remove = id => {
    const remaining = members.filter(member => member.id !== id);
    setMembers(remaining);
    if (leader === id) setLeader(remaining[0]?.id || "");
  };
  const save = async event => {
    event.preventDefault();
    if (pending) return;
    setPending(true);
    setError("");
    try {
      const saved = await api(group ? groupPath(group.id) : endpoint, { name, workspace, notes, members, leader });
      onSaved(saved.id);
    } catch (failure) { setError(failure.message); }
    finally { setPending(false); }
  };
  return <Modal title={tr(group ? "群设置" : "新建群聊")} onClose={pending ? undefined : onClose}>
    <form className="modal-body orvo-group-editor" onSubmit={save}>
      <div className="orvo-group-editor-grid">
        <label>{tr("群名称")}<input autoFocus required maxLength={64} value={name} onChange={event => setName(event.target.value)} /></label>
        <label>{tr("项目")}
          <select value={workspace} onChange={event => setWorkspace(event.target.value)}>
            <option value="">{tr("通用对话")}</option>
            {workspace && !projects.includes(workspace) && <option value={workspace}>{workspace}</option>}
            {projects.map(path => <option key={path} value={path}>{projectName(path, groups)}</option>)}
          </select>
        </label>
      </div>
      <label>{tr("群约定")}<textarea rows={2} maxLength={3000} value={notes} onChange={event => setNotes(event.target.value)} /></label>
      <fieldset>
        <legend>{tr("群成员")}</legend>
        <div className="orvo-group-invite">
          <label>Agent
            <select aria-label="Agent" value={agent} onChange={event => { setAgent(event.target.value); setChoice(""); setCustomModel(""); }}>
              <option value="" disabled>Agent</option>
              {providers.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
            </select>
          </label>
          <div className="orvo-model-field">
            <span>{tr("模型型号")}</span>
            <InlineSelect aria-label={tr("模型型号")} value={choice} onValueChange={setChoice} disabled={!agent || pending}>
              <option value="">{tr("CLI 默认")}</option>
              {agent && !catalogView ? <option disabled value="__loading__">{tr("正在读取…")}</option> : null}
              {options.size > 0 && <optgroup label={tr(catalogView?.live ? "可用型号" : "备选型号")}>
                {[...options].map(([id, label]) => <option key={id} value={id}>{label}</option>)}
              </optgroup>}
              <option value={customModelChoice}>{tr("自定义")}</option>
            </InlineSelect>
          </div>
          <button type="button" disabled={!canAdd || pending} onClick={add}><Plus size={14} />{tr("添加成员")}</button>
        </div>
        {choice === customModelChoice && <label className="orvo-model-custom">{tr("自定义")}
          <input aria-label={tr("自定义")} maxLength={128} value={customModel} onChange={event => setCustomModel(event.target.value)}
            onKeyDown={event => { if (event.key === "Enter" && !event.nativeEvent.isComposing) { event.preventDefault(); add(); } }} />
        </label>}
        <ul className="orvo-group-member-edit">
          {members.map(member => <li key={member.id}>
            <GroupAvatar agent={member.agent} name={displayMember(member, providers)} />
            <span className="orvo-group-member-label">{displayMember(member, providers, tr("CLI 默认"))}</span>
            <button className="icon-button" type="button" aria-label={tr("移除 {0}", displayMember(member, providers))}
              onClick={() => remove(member.id)}><X size={15} /></button>
            <label className="orvo-group-strengths">{tr("擅长方向")}
              <input aria-label={`${tr("擅长方向")} · ${displayMember(member, providers, tr("CLI 默认"))}`}
                placeholder={tr("例如：方案设计、代码实现、前端验收")} maxLength={160}
                value={member.strengths || ""} disabled={pending} dir="auto"
                onChange={event => {
                  const strengths = event.target.value;
                  setMembers(previous => previous.map(item => item.id === member.id ? { ...item, strengths } : item));
                }} />
            </label>
          </li>)}
        </ul>
      </fieldset>
      <label>{tr("主持模型")}
        <select value={leader} disabled={!members.length} onChange={event => setLeader(event.target.value)}>
          {!members.length && <option value="">{tr("选择主模型")}</option>}
          {members.map(member => <option key={member.id} value={member.id}>{displayMember(member, providers)}</option>)}
        </select>
      </label>
      {error && <p className="error-message" role="alert">{error}</p>}
      <div className="orvo-group-editor-actions">
        <button type="button" onClick={onClose} disabled={pending}>{tr("取消")}</button>
        <button type="submit" className="primary" disabled={pending || !name.trim() || !leader}>{tr("保存")}</button>
      </div>
    </form>
  </Modal>;
}

export function OrvoGroupWorkspace({ rooms, preferredGroup, onSelectGroup, ...props }) {
  const tr = useTranslation();
  const [editor, setEditor] = useState(null);
  const [revision, setRevision] = useState(0);
  const [archiving, setArchiving] = useState("");
  const [archiveError, setArchiveError] = useState("");
  const drafts = useRef(new Map());
  const showLegacy = preferredGroup === "legacy";
  const items = rooms.items;
  const active = !showLegacy && (items.find(item => item.id === preferredGroup) || items[0]);
  useEffect(() => {
    if (!rooms.loaded) return;
    const open = new Set(items.map(item => item.id));
    for (const id of drafts.current.keys()) {
      if (!open.has(id)) drafts.current.delete(id);
    }
  }, [items, rooms.loaded]);

  const archive = async item => {
    setArchiveError("");
    setArchiving(item.id);
    try {
      await api(groupPath(item.id) + "/archive", { archived: true });
      drafts.current.delete(item.id);
      if (preferredGroup === item.id) onSelectGroup("");
      rooms.forget(item.id);
    } catch (failure) {
      setArchiveError(failure.message);
    } finally {
      setArchiving("");
    }
  };

  return <section className="orvo-group-workspace">
    <aside className="orvo-group-list" aria-label={tr("群聊")}>
      <div className="orvo-group-list-title">
        <strong>{tr("群聊")}</strong>
        <button type="button" className="orvo-group-new"
          onClick={() => setEditor({ group: null })}><Plus size={15} aria-hidden="true" />{tr("新建群聊")}</button>
      </div>
      <nav>
        {items.map(item => <div className="orvo-group-list-row" key={item.id} data-active={item.id === active?.id}>
          <button type="button" aria-current={item.id === active?.id ? "page" : undefined}
            onClick={() => onSelectGroup(item.id)}>
            <span className="orvo-group-room-icon"><MessagesSquare size={16} aria-hidden="true" /></span>
            <span className="orvo-group-room-name"><strong>{item.name}</strong>
              {item.workspace && <small>{projectName(item.workspace, props.groups)}</small>}
            </span>
            {item.running ? <LoaderCircle size={13} className="orvo-cli-spinner" aria-hidden="true" />
              : orvoCLINeedsAttention(item) && <span className="orvo-group-attention" title={tr("需要处理")} />}
          </button>
          <button type="button" className="icon-button orvo-group-list-archive" title={tr("归档")}
            aria-label={tr("归档") + " " + item.name} disabled={Boolean(archiving) || item.running}
            onClick={() => void archive(item)}><Archive size={15} aria-hidden="true" /></button>
        </div>)}
        {(showLegacy || props.model.turns.length > 0 || props.model.task) &&
          <button type="button" aria-current={showLegacy ? "page" : undefined} onClick={() => onSelectGroup("legacy")}>
            <MessageSquare size={16} aria-hidden="true" /><span>{tr("原有对话")}</span>
          </button>}
      </nav>
      <button type="button" className="quiet-button orvo-group-archive-link" onClick={props.onSettings}>{tr("已归档群聊")}</button>
      {(archiveError || rooms.error) && <p className="orvo-cli-message" role="alert">{archiveError || rooms.error}</p>}
    </aside>
    {showLegacy ? <OrvoCLIPage {...props} /> : active
      ? <GroupChat key={"chat:" + active.id} meta={active} revision={revision} ready={props.ready} busy={props.busy}
        drafts={drafts.current}
        providers={props.model.providers} projects={props.projects} groups={props.groups}
        onOpenCLI={props.onOpenCLI} onEdit={group => setEditor({ group })} refreshRooms={rooms.refresh} />
      : <div className="orvo-group-empty">
        <Users size={28} aria-hidden="true" />
        <button type="button" className="primary" onClick={() => setEditor({ group: null })}>{tr("新建群聊")}</button>
      </div>}
    {editor && <GroupEditor key={"editor:" + (editor.group?.id || "new")} group={editor.group} providers={props.model.providers}
      projects={props.projects} groups={props.groups} selectedProject={props.selectedProject}
      onClose={() => setEditor(null)} onSaved={id => {
        onSelectGroup(id);
        setEditor(null);
        setRevision(value => value + 1);
        rooms.refresh();
      }} />}
  </section>;
}

function mergeTurns(older, newer) {
  const byID = new Map([...older, ...newer].map(turn => [turn.id, turn]));
  return [...byID.values()];
}

function GroupReply({ event }) {
  const tr = useTranslation();
  if (!event.agent) {
    return <p className="orvo-group-system" dir="auto" data-phase={event.phase}>{event.message}</p>;
  }
  return <div className="orvo-group-reply" data-phase={event.phase}>
    <GroupAvatar agent={event.agent} name={event.name || event.agent} />
    <div className="orvo-group-reply-copy">
      <div className="orvo-group-reply-heading">
        <strong className="orvo-group-model" dir="auto">{modelName(event) || tr("CLI 默认")}</strong>
        {(event.recipient || event.phase.startsWith("specialist_")) &&
          <span>{tr(orvoCLIPhases[event.phase])}</span>}
      </div>
      <p className="orvo-group-agent-bubble" dir="auto">
        {event.recipient && <strong className="orvo-group-recipient">@{event.recipient}</strong>}
        {event.message}
      </p>
    </div>
  </div>;
}

function groupProgress(turn) {
  const events = turn.events || [];
  const gaveReply = events.filter(event => event.phase === "member_reply").length;
  const members = new Set(events.filter(event =>
    ["member_reply", "member_unavailable"].includes(event.phase) ||
    (event.phase === "planning" && event.message === "正在等待成员回复。"))
    .map(event => event.member || event.agent).filter(Boolean));
  return {
    events,
    gaveReply,
    participants: Math.max(gaveReply, members.size),
  };
}

function GroupChat({ meta, revision, ready, busy, providers, projects, groups, onEdit, onOpenCLI, refreshRooms, drafts }) {
  const tr = useTranslation();
  const [group, setGroup] = useState(null);
  const [draft, setDraft] = useState(() => drafts.get(meta.id)?.draft || "");
  const [target, setTarget] = useState(() => drafts.get(meta.id)?.target || "");
  const [reference, setReference] = useState(() => drafts.get(meta.id)?.reference || null);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [actionError, setActionError] = useState("");
  const [loadError, setLoadError] = useState("");
  const [reload, setReload] = useState(0);
  const scroll = useRef(null);
  const input = useRef(null);
  const follow = useRef(true);
  const previousHeight = useRef(0);
  const path = groupPath(meta.id);
  const active = group?.turns?.at(-1);
  const running = Boolean(active?.running || meta.running);

  useEffect(() => { drafts.set(meta.id, { draft, target, reference }); }, [drafts, meta.id, draft, target, reference]);
  useEffect(() => {
    const controller = new AbortController();
    let timer;
    const load = async () => {
      try {
        const result = await api(path, undefined, undefined, {}, { signal: controller.signal });
        if (controller.signal.aborted) return;
        setGroup(previous => {
          const next = result.turns || [];
          if (!previous?.turns?.length) return { ...result, turns: next };
          if (!next.length) return previous;
          // A status request started before sending may finish after the
          // accepted local turn. Preserve that turn until the next refresh.
          if (Date.parse(previous.turns.at(-1).started) > Date.parse(next.at(-1).started)) return previous;
          const hasOlder = next[0].id !== previous.turns[0].id && next.some(turn => turn.id === previous.turns.at(-1).id);
          return { ...result, turns: hasOlder ? mergeTurns(previous.turns, next) : next,
            has_earlier: hasOlder ? previous.has_earlier : result.has_earlier };
        });
        setLoadError("");
        timer = setTimeout(load, result.turns?.at(-1)?.running ? 900 : 5500);
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (failure.status === 404) {
          drafts.delete(meta.id);
          setGroup(null);
          setDraft("");
          setTarget("");
          setReference(null);
        }
        setLoadError(failure.message);
        timer = setTimeout(load, 3000);
      }
    };
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [path, revision, reload, meta.id, meta.turn, meta.running, drafts]);

  const visibleTurns = group?.turns || [];
  const visibleCount = visibleTurns.length;
  const activeEventCount = active?.events?.length || 0;
  useEffect(() => {
    const node = scroll.current;
    if (!node) return;
    if (previousHeight.current) {
      node.scrollTop += node.scrollHeight - previousHeight.current;
      previousHeight.current = 0;
    } else if (follow.current) node.scrollTop = node.scrollHeight;
  }, [visibleCount, active?.id, activeEventCount]);

  const members = group?.members || [];
  const host = members.find(member => member.id === group?.leader);
  const selected = members.find(member => member.id === target);
  const targetLabel = target === "all" ? tr("所有成员") : selected ? displayMember(selected, providers) : "";
  const editable = Boolean(group && ready && !busy && !running && !pending);
  const act = async callback => {
    setPending(true);
    setActionError("");
    try { await callback(); }
    catch (failure) { setActionError(failure.message); }
    finally { setPending(false); }
  };
  const send = (event, message = null) => {
    event?.preventDefault();
    if (!editable || !(message?.prompt ?? draft).trim() || (!message && draft.trim() === "@")) return;
    const data = message || { prompt: draft, target: targetLabel ? target : "", reference: reference?.id || "" };
    void act(async () => {
      const accepted = await api(path + "/send", data);
      follow.current = true;
      setGroup(current => ({ ...current, turns: mergeTurns(current.turns, [accepted]) }));
      if (!message) { setDraft(""); setReference(null); setTarget(""); }
      setMentionOpen(false);
      refreshRooms();
      setReload(n => n + 1);
    });
  };
  const stop = () => void act(async () => {
    await api(path + "/stop", { id: active.id });
    setGroup(current => ({ ...current, turns: current.turns.map(turn =>
      turn.id === active.id && turn.running ? { ...turn, phase: "stopping" } : turn) }));
    setReload(n => n + 1);
  });
  const loadMore = async () => {
    if (!group?.has_earlier || loadingMore || !visibleTurns.length) return;
    setLoadingMore(true);
    try {
      const page = await api(path + "?before=" + encodeURIComponent(visibleTurns[0].id));
      previousHeight.current = scroll.current?.scrollHeight || 0;
      setGroup(current => ({ ...current, has_earlier: page.has_earlier, turns: mergeTurns(page.turns || [], current.turns) }));
    } catch (failure) { setActionError(failure.message); }
    finally { setLoadingMore(false); }
  };
  const chooseTarget = id => {
    setTarget(id);
    setMentionOpen(false);
    if (draft.trim() === "@") setDraft("");
    input.current?.focus();
  };
  return <section className="orvo-group-chat">
    <header className="orvo-group-header">
      <div>
        <h2>{group?.name || meta.name || tr("群聊")}</h2>
        {group?.workspace && <span className="orvo-group-project"><FolderOpen size={13} />{projectName(group.workspace, groups)}</span>}
      </div>
      <div className="orvo-group-roster">
        {members.length > 0 && <>
          <div className="orvo-group-roster-avatars">
            {members.slice(0, 4).map(member => <GroupAvatar key={member.id} agent={member.agent}
              name={displayMember(member, providers)} />)}
          </div>
          <span title={host ? tr("主持模型") + " · " + displayMember(host, providers) : undefined}>
            {tr("群成员")} {members.length}
          </span>
        </>}
        {group && <button type="button" className="icon-button" aria-label={tr("群设置")} title={tr("群设置")}
          disabled={running} onClick={() => onEdit(group)}><Settings2 size={17} /></button>}
      </div>
    </header>

    <div ref={scroll} className="orvo-group-scroll" onScroll={event => {
      const node = event.currentTarget;
      follow.current = node.scrollHeight - node.clientHeight - node.scrollTop < 48;
    }}>
      <div className="orvo-group-thread">
        {group?.has_earlier && <button type="button" className="quiet-button orvo-group-more"
          onClick={loadMore} disabled={loadingMore}>{tr("加载更早消息")}</button>}
        {group && !visibleCount && <p className="orvo-group-empty-message">{tr("开始对话")}</p>}
        {visibleTurns.map(turn => {
          const { events, gaveReply, participants } = groupProgress(turn);
          const started = new Date(turn.started);
          const progress = !turn.running && turn.phase === "completed" && participants
            ? tr("已回复 {0}/{1}", gaveReply, participants)
            : tr(turn.running && ["member_reply", "member_unavailable"].includes(turn.phase)
              ? "正在处理" : orvoCLIPhases[turn.phase] || "协作进度");
          return <article className="orvo-group-turn" key={turn.id}>
          {Number.isFinite(started.getTime()) && <time className="orvo-group-time" dateTime={turn.started}>
            {started.toLocaleString(document.documentElement.lang, { dateStyle: "medium", timeStyle: "short" })}
          </time>}
          <div className="orvo-group-user">
            <button type="button" className="icon-button" aria-label={tr("引用消息")} onClick={() => {
              setReference({ id: turn.id, preview: turn.prompt });
              input.current?.focus();
            }}><Reply size={15} /></button>
            <div className="orvo-group-user-bubble">
              {(turn.target_name || turn.target === "all") && <strong>@{turn.target_name || tr("所有成员")}</strong>}
              {turn.reference_text && <blockquote title={turn.reference_text}>{turn.reference_text}</blockquote>}
              <p dir="auto">{turn.prompt}</p>
            </div>
          </div>
          {events.map((event, index) => inChat.has(event.phase) &&
            !(event.phase === "completed" && !event.agent && gaveReply)
            && <GroupReply key={index} event={event} />)}
          {(turn.running || events.length > 2 || turn.phase === "blocked") && <div className="orvo-cli-task orvo-group-progress">
            <details>
              <summary><ChevronRight className="orvo-cli-disclosure" size={15} aria-hidden="true" />
                <span>{tr("协作进度")}</span>
                <span className="orvo-cli-progress-phase" role="status" data-phase={turn.phase}>
                  {turn.running && <LoaderCircle className="orvo-cli-spinner" size={14} aria-hidden="true" />}
                  {!turn.running && turn.phase === "completed" && <Check size={14} aria-hidden="true" />}
                  {progress}
                </span>
              </summary>
              <ol className="orvo-cli-events">{events.map((event, index) => <li key={index} data-phase={event.phase}>
                <strong>{[tr(orvoCLIPhases[event.phase] || "协作进度"), event.name, modelName(event) || (event.member && tr("CLI 默认")),
                  event.round ? tr("第 {0} 轮", event.round) : ""].filter(Boolean).join(" · ")}</strong>
                <p>{event.recipient && <strong className="orvo-group-recipient">@{event.recipient} </strong>}{event.message}</p>
              </li>)}</ol>
            </details>
            {turn === active && turn.phase === "blocked" && !turn.running && <div className="orvo-cli-actions">
              {turn.events?.at(-1)?.agent && <button type="button" disabled={!ready || busy}
                onClick={() => onOpenCLI(turn.events.at(-1).agent, projects.includes(group.workspace) ? group.workspace : undefined)}>
                <Terminal size={15} />{tr("打开相关 CLI")}
              </button>}
              <button type="button" disabled={!editable} onClick={() => send(null, {
                prompt: turn.prompt, target: turn.target, reference: turn.reference,
              })}>{tr("重试")}</button>
            </div>}
          </div>}
        </article>;
        })}
      </div>
    </div>

    <form className="orvo-group-form" onSubmit={send}>
      {reference && <div className="orvo-group-reference">
        <Reply size={14} aria-hidden="true" /><span>{reference.preview}</span>
        <button type="button" className="icon-button" aria-label={tr("取消")} onClick={() => setReference(null)}><X size={14} /></button>
      </div>}
      {mentionOpen && <div className="orvo-group-mentions" aria-label={tr("选择接收成员")}>
        <button type="button" onClick={() => chooseTarget("")}>{tr("主持模型")}</button>
        <button type="button" onClick={() => chooseTarget("all")}>@{tr("所有成员")}</button>
        {members.map(member => <button type="button" key={member.id} onClick={() => chooseTarget(member.id)}>
          {displayMember(member, providers)}
        </button>)}
      </div>}
      <div className="orvo-cli-composer">
        <button type="button" className="icon-button" aria-expanded={mentionOpen} aria-label={tr("选择接收成员")}
          disabled={!group || running} onClick={() => setMentionOpen(!mentionOpen)}><AtSign size={18} /></button>
        {targetLabel && <button type="button" className="orvo-group-target" aria-label={tr("取消")}
          disabled={running} onClick={() => setTarget("")}>@{targetLabel}<X size={12} /></button>}
        <textarea ref={input} rows={2} maxLength={4000} aria-label={tr("消息")} placeholder={tr("消息")}
          value={draft} disabled={!group || !ready} onChange={event => {
            setDraft(event.target.value);
            setMentionOpen(event.target.value.trim() === "@");
          }} onKeyDown={event => {
            if (event.key === "Escape" && mentionOpen) { event.preventDefault(); setMentionOpen(false); }
            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing && event.keyCode !== 229 && !mentionOpen) send(event);
          }} />
        {running ? <button type="button" className="orvo-cli-submit" aria-label={tr("停止协作")}
          disabled={pending || !active?.running || ["stopping", "applying"].includes(active?.phase)} onClick={stop}>
          <Square size={15} fill="currentColor" aria-hidden="true" />
        </button> : <button type="submit" className="orvo-cli-submit primary" aria-label={tr("发送")} disabled={!editable || !draft.trim() || draft.trim() === "@"}>
          <ArrowUp size={19} strokeWidth={2.2} aria-hidden="true" />
        </button>}
      </div>
      {!ready && <p className="orvo-cli-message">{tr("请先启动 Linux 环境")}</p>}
      {(loadError || actionError || active?.save_error) && <p className="orvo-cli-message" role="alert">
        {actionError || loadError || tr("保存失败")}
      </p>}
    </form>
  </section>;
}
