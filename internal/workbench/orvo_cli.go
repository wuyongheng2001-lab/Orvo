package workbench

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/wuyongheng2001-lab/Orvo/internal/agents"
)

//go:embed orvo_cli.py
var orvoCLIScript string

// Keep the SSH argument independent of the embedded script's size so Windows
// can start the process. Read exactly the script bytes, leaving the task JSON
// and subsequent writeback approval on the same input stream.
const orvoCLILoader = `import sys
stream = sys.stdin.buffer
size = int(stream.readline(20))
if size <= 0:
    raise ValueError("Invalid Orvo CLI script length")
source = stream.read(size)
if len(source) != size:
    raise EOFError("Incomplete Orvo CLI script")
exec(compile(source, "orvo_cli.py", "exec"))
`

func orvoCLICommand() string {
	return "exec /usr/bin/python3 -I -u -c " + shellescape.Quote(orvoCLILoader)
}

func writeOrvoCLIInput(w io.Writer, input orvoCLIRun) error {
	if _, err := fmt.Fprintf(w, "%d\n%s", len(orvoCLIScript), orvoCLIScript); err != nil {
		return err
	}
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(input)
}

type orvoCLIInput struct {
	Workspace string `json:"workspace"`
	Prompt    string `json:"prompt"`
	Author    string `json:"author"`
	Reviewer  string `json:"reviewer"`
}

type orvoCLIProvider struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Command    string `json:"command"`
	Member     string `json:"member,omitempty"`
	Model      string `json:"model,omitempty"`
	ModelLabel string `json:"model_label,omitempty"`
	Strengths  string `json:"strengths,omitempty"`
}

type orvoCLIRun struct {
	Workspace          string            `json:"workspace"`
	Prompt             string            `json:"prompt"`
	Author             orvoCLIProvider   `json:"author"`
	Reviewer           orvoCLIProvider   `json:"reviewer"`
	Leader             *orvoCLIProvider  `json:"leader,omitempty"`
	Providers          []orvoCLIProvider `json:"providers,omitempty"`
	History            []orvoCLITurn     `json:"history,omitempty"`
	ProjectUnavailable bool              `json:"project_unavailable,omitempty"`
	Group              *orvoGroupContext `json:"group,omitempty"`
}

type orvoCLIEvent struct {
	Phase      string `json:"phase"`
	Message    string `json:"message"`
	Agent      string `json:"agent,omitempty"`
	Round      int    `json:"round,omitempty"`
	Member     string `json:"member,omitempty"`
	Name       string `json:"name,omitempty"`
	Model      string `json:"model,omitempty"`
	ModelLabel string `json:"model_label,omitempty"`
	Recipient  string `json:"recipient,omitempty"`
}

type orvoCLITask struct {
	ID           string         `json:"id"`
	Input        orvoCLIInput   `json:"input"`
	Phase        string         `json:"phase"`
	Running      bool           `json:"running"`
	Leader       string         `json:"leader,omitempty"`
	Events       []orvoCLIEvent `json:"events"`
	HistoryError string         `json:"history_error,omitempty"`
}

type orvoCLIController struct {
	mu           sync.Mutex
	task         orvoCLITask
	cancel       context.CancelFunc
	state        orvoCLIState
	loaded       bool
	applyMu      sync.Mutex
	groups       []orvoGroup
	groupsLoaded bool
	groupCancel  map[string]context.CancelFunc
}

type orvoCLIState struct {
	Leader string        `json:"leader"`
	Turns  []orvoCLITurn `json:"turns"`
}

type orvoCLITurn struct {
	ID        string `json:"id,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	Leader    string `json:"leader,omitempty"`
	Prompt    string `json:"prompt"`
	Answer    string `json:"answer"`
	Phase     string `json:"phase"`
}

const orvoCLIHistoryLimit = 12

// load runs under m.mu. A missing file represents a fresh workbench.
func (m *orvoCLIController) load(path string) error {
	if m.loaded {
		return nil
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &m.state); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	m.loaded = true
	return nil
}

func (s *Server) orvoCLIStatePath() string {
	return filepath.Join(s.profile, "orvo-cli.json")
}

func orvoCLIProviders() []orvoCLIProvider {
	var providers []orvoCLIProvider
	for _, agent := range agents.List() {
		if agent.Command != "" {
			providers = append(providers, orvoCLIProvider{ID: agent.ID, Name: agent.Name, Command: agent.Command})
		}
	}
	return providers
}

func parseOrvoCLIInput(input orvoCLIInput) (orvoCLIRun, error) {
	var run orvoCLIRun
	run.Prompt = strings.TrimSpace(input.Prompt)
	if run.Prompt == "" || len(run.Prompt) > 12000 || strings.ContainsRune(run.Prompt, 0) {
		return run, errors.New("请输入任务内容，长度须在 12000 个 UTF-8 字节以内")
	}
	if input.Author == "" && input.Reviewer == "" {
		return run, nil
	}
	if input.Workspace == "" {
		return run, errors.New("请选择协作项目")
	}
	for _, provider := range orvoCLIProviders() {
		if provider.ID == input.Author {
			run.Author = provider
		}
		if provider.ID == input.Reviewer {
			run.Reviewer = provider
		}
	}
	if run.Author.ID == "" || run.Reviewer.ID == "" || run.Author.ID == run.Reviewer.ID {
		return run, errors.New("请选择两个不同的 CLI 负责改代码和审查")
	}
	return run, nil
}

func (s *Server) orvoCLIStatus(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中打开协作任务", http.StatusForbidden)
		return
	}
	m := &s.orvoCLI
	m.mu.Lock()
	if m.load(s.orvoCLIStatePath()) != nil {
		m.mu.Unlock()
		http.Error(w, "无法读取 Orvo CLI 设置和对话", http.StatusInternalServerError)
		return
	}
	task := m.task
	task.Events = append([]orvoCLIEvent(nil), task.Events...)
	state := m.state
	state.Turns = append([]orvoCLITurn(nil), state.Turns...)
	m.mu.Unlock()
	response := struct {
		Providers []orvoCLIProvider `json:"providers"`
		Task      *orvoCLITask      `json:"task"`
		orvoCLIState
	}{Providers: orvoCLIProviders(), orvoCLIState: state}
	if task.ID != "" {
		response.Task = &task
	}
	jsonReply(w, response)
}

func (s *Server) canUseOrvoCLI(r *http.Request) bool {
	return s.hasPluginControlView(r) && requestInitiator(r) != jobInitiatorAgent
}

func (s *Server) saveOrvoCLISettings(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中设置主模型", http.StatusForbidden)
		return
	}
	var input struct {
		Leader string `json:"leader"`
	}
	if !readJSON(w, r, &input, 1024) {
		return
	}
	provider, err := agents.Lookup(input.Leader)
	if input.Leader == "" || err != nil || provider.Command == "" {
		requestError(w, errors.New("请选择有效的 Orvo CLI 主模型"))
		return
	}
	m := &s.orvoCLI
	m.mu.Lock()
	defer m.mu.Unlock()
	path := s.orvoCLIStatePath()
	if m.load(path) != nil {
		http.Error(w, "无法读取 Orvo CLI 设置和对话", http.StatusInternalServerError)
		return
	}
	next := m.state
	next.Leader = provider.ID
	if writePrivate(path, next) != nil {
		http.Error(w, "无法保存 Orvo CLI 主模型", http.StatusInternalServerError)
		return
	}
	m.state = next
	jsonReply(w, input)
}

func orvoCLIHistory(turns []orvoCLITurn, workspace string) []orvoCLITurn {
	var history []orvoCLITurn
	for _, turn := range turns {
		if turn.Workspace == workspace {
			history = append(history, orvoCLITurn{Prompt: orvoCLIContextText(turn.Prompt), Answer: orvoCLIContextText(turn.Answer), Phase: turn.Phase})
		}
	}
	if len(history) > 4 {
		history = history[len(history)-4:]
	}
	return history
}

func orvoCLIContextText(value string) string {
	characters := []rune(value)
	if len(characters) > 1000 {
		return string(characters[:1000]) + "…"
	}
	return value
}

func (s *Server) startOrvoCLI(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中启动协作任务", http.StatusForbidden)
		return
	}
	var input orvoCLIInput
	if !readJSON(w, r, &input, 32<<10) {
		return
	}
	run, err := parseOrvoCLIInput(input)
	if err != nil {
		requestError(w, err)
		return
	}
	if !s.op.TryLock() {
		http.Error(w, "环境正在执行其他操作，请稍后再试", http.StatusConflict)
		return
	}
	defer s.op.Unlock()
	s.mu.Lock()
	ready := s.ready && !s.closing
	s.mu.Unlock()
	if !ready || !s.vmRunning() || s.busy() {
		http.Error(w, "请先启动 Linux 环境", http.StatusConflict)
		return
	}
	if input.Workspace != "" {
		workspace, err := s.connectProject(input.Workspace, false)
		if err != nil && run.Author.ID != "" {
			s.projectConnectionError(w, err)
			return
		}
		if err == nil {
			run.Workspace = guestPath(workspace)
		}
		if !strings.HasPrefix(run.Workspace, "/") {
			if run.Author.ID != "" {
				requestError(w, errors.New("无法找到此项目在 Linux 环境中的位置"))
				return
			}
			run.Workspace, run.ProjectUnavailable = "", true
		}
	}

	m := &s.orvoCLI
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.task.Running {
		http.Error(w, "已有协作任务在运行", http.StatusConflict)
		return
	}
	path := s.orvoCLIStatePath()
	if m.load(path) != nil {
		http.Error(w, "无法读取 Orvo CLI 设置和对话", http.StatusInternalServerError)
		return
	}
	if run.Author.ID == "" {
		run.Providers = orvoCLIProviders()
		for _, provider := range run.Providers {
			if provider.ID == m.state.Leader {
				run.Leader = &provider
				break
			}
		}
		if run.Leader == nil {
			requestError(w, errors.New("请先在 Orvo CLI 设置中选择主模型"))
			return
		}
		run.History = orvoCLIHistory(m.state.Turns, input.Workspace)
	}
	lifetime, release, err := s.beginActivity(context.Background())
	if err != nil {
		http.Error(w, "工作台正在关闭，请重试", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(lifetime, 43*time.Minute)
	task := orvoCLITask{ID: randomToken()[:20], Input: input, Phase: "preparing", Running: true, Events: []orvoCLIEvent{
		{Phase: "preparing", Message: "正在准备项目副本。"},
	}}
	if run.Leader != nil {
		task.Leader = run.Leader.ID
		task.Phase = "planning"
		task.Events = []orvoCLIEvent{{Phase: "planning", Agent: task.Leader, Message: "正在将消息交给主模型。"}}
	}
	m.task, m.cancel = task, cancel
	go func() {
		defer release()
		defer cancel()
		err := s.runOrvoCLI(ctx, run, m.record)
		m.finish(err, ctx.Err(), path)
	}()
	jsonReply(w, struct {
		Task orvoCLITask `json:"task"`
	}{task})
}

func (s *Server) stopOrvoCLI(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中停止协作任务", http.StatusForbidden)
		return
	}
	var input struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &input, 1024) {
		return
	}
	m := &s.orvoCLI
	m.mu.Lock()
	defer m.mu.Unlock()
	if input.ID == "" || input.ID != m.task.ID || !m.task.Running || m.task.Phase == "applying" {
		http.Error(w, "当前任务已结束、变更或正在写回改动", http.StatusConflict)
		return
	}
	m.task.Phase = "stopping"
	m.cancel()
	jsonReply(w, map[string]bool{"ok": true})
}

func (m *orvoCLIController) record(event orvoCLIEvent) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.task.Phase == "stopping" {
		return false
	}
	m.task.Phase = event.Phase
	m.task.Events = append(m.task.Events, event)
	return true
}

func (m *orvoCLIController) finish(err, contextErr error, path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var event orvoCLIEvent
	switch {
	case m.task.Phase == "completed" || m.task.Phase == "blocked" || m.task.Phase == "stopped" || m.task.Phase == "clarifying":
	case m.task.Phase == "stopping":
		event = orvoCLIEvent{Phase: "stopped", Message: "任务已停止。"}
	case errors.Is(contextErr, context.DeadlineExceeded):
		event = orvoCLIEvent{Phase: "blocked", Message: "协作任务运行超时，请检查所用 CLI 后重试。"}
	case err != nil:
		event = orvoCLIEvent{Phase: "blocked", Message: "协作任务与 Linux 环境的连接中断，请检查项目和环境状态后重试。"}
	default:
		event = orvoCLIEvent{Phase: "blocked", Message: "CLI 任务提前结束，请检查项目状态后重试。"}
	}
	if event.Phase != "" {
		m.task.Events = append(m.task.Events, event)
		m.task.Phase = event.Phase
	}
	if m.task.Leader != "" && len(m.task.Events) != 0 {
		last := m.task.Events[len(m.task.Events)-1]
		m.state.Turns = append(m.state.Turns, orvoCLITurn{
			ID: m.task.ID, Workspace: m.task.Input.Workspace, Leader: m.task.Leader,
			Prompt: m.task.Input.Prompt, Answer: last.Message, Phase: last.Phase,
		})
		if len(m.state.Turns) > orvoCLIHistoryLimit {
			m.state.Turns = m.state.Turns[len(m.state.Turns)-orvoCLIHistoryLimit:]
		}
		if writePrivate(path, m.state) != nil {
			m.task.HistoryError = "本次对话暂时无法保存到磁盘。"
		}
	}
	m.task.Running, m.cancel = false, nil
}

func (s *Server) runOrvoCLI(lifetime context.Context, input orvoCLIRun, accept func(orvoCLIEvent) bool) error {
	ctx, cancel := context.WithCancel(lifetime)
	defer cancel()
	applying := false
	defer func() {
		if applying {
			s.orvoCLI.applyMu.Unlock()
		}
	}()
	cmd := s.link().inputCommand(ctx, orvoCLICommand())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := writeOrvoCLIInput(stdin, input); err != nil {
		cancel()
		_ = cmd.Wait()
		return err
	}
	events := bufio.NewScanner(stdout)
	for i := 0; events.Scan(); i++ {
		var event orvoCLIEvent
		if i >= 64 || json.Unmarshal(events.Bytes(), &event) != nil {
			cancel()
			_ = cmd.Wait()
			return errors.New("invalid Orvo CLI event")
		}
		if event.Phase == "applying" && !applying {
			s.orvoCLI.applyMu.Lock()
			applying = true
		}
		if ctx.Err() == nil && accept(event) && event.Phase == "applying" {
			if _, err := stdin.Write([]byte("A")); err != nil {
				cancel()
				_ = cmd.Wait()
				return err
			}
		}
	}
	if err := events.Err(); err != nil {
		cancel()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}
