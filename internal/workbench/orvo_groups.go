package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wuyongheng2001-lab/Orvo/internal/agents"
)

type orvoGroupMember struct {
	ID         string `json:"id"`
	Agent      string `json:"agent"`
	Model      string `json:"model"`
	ModelLabel string `json:"model_label,omitempty"`
	Strengths  string `json:"strengths,omitempty"`
}

type orvoGroupSettings struct {
	Name      string            `json:"name"`
	Workspace string            `json:"workspace"`
	Notes     string            `json:"notes"`
	Leader    string            `json:"leader"`
	Members   []orvoGroupMember `json:"members"`
}

type orvoGroup struct {
	ID         string     `json:"id"`
	Revision   int        `json:"revision"`
	Created    time.Time  `json:"created"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
	Purging    bool       `json:"purging,omitempty"`
	orvoGroupSettings
	Turns []orvoGroupTurn `json:"turns"`
}

type orvoGroupMessage struct {
	Prompt    string `json:"prompt"`
	Target    string `json:"target,omitempty"`
	Reference string `json:"reference,omitempty"`
}

type orvoGroupTurn struct {
	ID string `json:"id"`
	orvoGroupMessage
	TargetName    string         `json:"target_name,omitempty"`
	ReferenceText string         `json:"reference_text,omitempty"`
	Started       time.Time      `json:"started"`
	Phase         string         `json:"phase"`
	Running       bool           `json:"running"`
	Events        []orvoCLIEvent `json:"events"`
	SaveError     bool           `json:"save_error,omitempty"`
}

type orvoGroupContext struct {
	Name    string                 `json:"name"`
	Project string                 `json:"project,omitempty"`
	Notes   string                 `json:"notes,omitempty"`
	Target  string                 `json:"target,omitempty"`
	History []orvoGroupContextTurn `json:"history,omitempty"`
}

type orvoGroupContextTurn struct {
	ID         string         `json:"id"`
	Prompt     string         `json:"prompt"`
	Target     string         `json:"target,omitempty"`
	Referenced bool           `json:"referenced,omitempty"`
	Replies    []orvoCLIEvent `json:"replies"`
}

const orvoGroupPageSize = 30

var orvoGroupModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/+ @-]{0,127}$`)
var orvoGroupFileID = regexp.MustCompile(`^group-[a-zA-Z0-9_-]{16}$`)
var orvoTurnFileName = regexp.MustCompile(`^turn-[a-zA-Z0-9_-]{20}\.json$`)
var orvoTechnicalTerm = regexp.MustCompile(`[a-z][a-z0-9_.:/-]{2,}`)
var orvoEveryoneMention = regexp.MustCompile(`(?i)^@(?:全体成员|全體成員|所有成员|所有成員|all)(?:[\s　:：,，]+|$)`)
var orvoEveryoneReply = regexp.MustCompile(`^(?:请)?(?:(?:大家|你们|你們|所有成员|全体成员)(?:都)?|都)(?:分别)?(?:回复|回覆|回应|回應|回答)(?:我)?(?:一下)?[。！!？?]*$`)

func (s *Server) orvoGroupsPath() string {
	return filepath.Join(s.profile, "orvo-cli-groups")
}

// A room's settings and turns are separate records. Publishing a reply
// replaces only its own turn, leaving older turns and other rooms alone.
func writeGroupSettings(root string, group orvoGroup) error {
	group.Turns = nil
	return writePrivate(filepath.Join(root, group.ID, "group.json"), group)
}

func writeGroupTurn(root, group string, turn orvoGroupTurn) error {
	return writePrivate(filepath.Join(root, group, "turn-"+turn.ID+".json"), turn)
}

// Group records and the live turns share the controller mutex.
func (m *orvoCLIController) loadGroups(path string) error {
	if m.groupsLoaded {
		return nil
	}
	directories, err := os.ReadDir(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var groups []orvoGroup
	for _, dir := range directories {
		if !dir.IsDir() || !orvoGroupFileID.MatchString(dir.Name()) {
			continue
		}
		roomPath := filepath.Join(path, dir.Name())
		b, err := os.ReadFile(filepath.Join(roomPath, "group.json"))
		if errors.Is(err, os.ErrNotExist) {
			// A first save can create the directory before publishing settings.
			continue
		}
		if err != nil {
			return err
		}
		var group orvoGroup
		if err := json.Unmarshal(b, &group); err != nil || group.ID != dir.Name() {
			return errors.New("invalid Orvo CLI group settings")
		}
		if group.Purging {
			// An interrupted deletion leaves settings so it can be retried.
			// Never reload its remaining conversation records.
			groups = append(groups, group)
			continue
		}
		files, err := os.ReadDir(roomPath)
		if err != nil {
			return err
		}
		for _, file := range files {
			if !file.Type().IsRegular() || !orvoTurnFileName.MatchString(file.Name()) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(roomPath, file.Name()))
			if err != nil {
				return err
			}
			var turn orvoGroupTurn
			if err := json.Unmarshal(b, &turn); err != nil || "turn-"+turn.ID+".json" != file.Name() {
				return errors.New("invalid Orvo CLI group turn")
			}
			if turn.Running {
				turn.Running, turn.Phase = false, "stopped"
				turn.Events = append(turn.Events, orvoCLIEvent{Phase: "stopped", Message: "Orvo 已重启，这次群聊任务已停止。"})
			}
			group.Turns = append(group.Turns, turn)
		}
		slices.SortStableFunc(group.Turns, func(left, right orvoGroupTurn) int { return left.Started.Compare(right.Started) })
		groups = append(groups, group)
	}
	slices.SortStableFunc(groups, func(left, right orvoGroup) int { return left.Created.Compare(right.Created) })
	m.groups = groups
	m.groupsLoaded = true
	m.groupCancel = make(map[string]context.CancelFunc)
	return nil
}

func lastGroupTurn(group *orvoGroup) *orvoGroupTurn {
	if n := len(group.Turns); n > 0 {
		return &group.Turns[n-1]
	}
	return nil
}

func (m *orvoCLIController) findGroup(id string) int {
	return slices.IndexFunc(m.groups, func(group orvoGroup) bool { return group.ID == id })
}

// lockOrvoGroups returns with the mutex held on success.
func (s *Server) lockOrvoGroups(w http.ResponseWriter, r *http.Request) bool {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中使用群聊。", http.StatusForbidden)
		return false
	}
	m := &s.orvoCLI
	m.mu.Lock()
	if m.loadGroups(s.orvoGroupsPath()) != nil {
		m.mu.Unlock()
		http.Error(w, "无法读取 Orvo CLI 群聊记录。", http.StatusInternalServerError)
		return false
	}
	return true
}

func (s *Server) orvoGroups(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	type summary struct {
		ID         string     `json:"id"`
		Name       string     `json:"name"`
		Number     int        `json:"member_count"`
		Workspace  string     `json:"workspace,omitempty"`
		Turn       string     `json:"turn,omitempty"`
		Phase      string     `json:"phase,omitempty"`
		Running    bool       `json:"running,omitempty"`
		ArchivedAt *time.Time `json:"archived_at,omitempty"`
		Purging    bool       `json:"purging,omitempty"`
	}
	archived := r.URL.Query().Get("archived") == "1"
	groups := make([]summary, 0, len(s.orvoCLI.groups))
	for i := range s.orvoCLI.groups {
		group := &s.orvoCLI.groups[i]
		if (group.ArchivedAt != nil) != archived {
			continue
		}
		item := summary{ID: group.ID, Name: group.Name, Number: len(group.Members),
			ArchivedAt: group.ArchivedAt, Purging: group.Purging}
		if !archived {
			item.Workspace = group.Workspace
		}
		if turn := lastGroupTurn(group); !archived && turn != nil {
			item.Turn, item.Phase, item.Running = turn.ID, turn.Phase, turn.Running
		}
		groups = append(groups, item)
	}
	s.orvoCLI.mu.Unlock()
	if archived {
		slices.SortStableFunc(groups, func(left, right summary) int { return right.ArchivedAt.Compare(*left.ArchivedAt) })
	}
	jsonReply(w, groups)
}

func (s *Server) orvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	index := m.findGroup(r.PathValue("group"))
	if index < 0 || m.groups[index].ArchivedAt != nil {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	group := m.groups[index]
	end := len(group.Turns)
	if before := r.URL.Query().Get("before"); before != "" {
		end = slices.IndexFunc(group.Turns, func(turn orvoGroupTurn) bool { return turn.ID == before })
		if end < 0 {
			m.mu.Unlock()
			http.NotFound(w, r)
			return
		}
	}
	start := max(0, end-orvoGroupPageSize)
	group.Turns = slices.Clone(group.Turns[start:end])
	for i := range group.Turns {
		group.Turns[i].Events = slices.Clone(group.Turns[i].Events)
	}
	m.mu.Unlock()
	jsonReply(w, struct {
		orvoGroup
		HasEarlier bool `json:"has_earlier"`
	}{group, start > 0})
}

func normalizeOrvoGroup(input orvoGroupSettings, previous []orvoGroupMember) (orvoGroupSettings, error) {
	input.Name, input.Notes = strings.TrimSpace(input.Name), strings.TrimSpace(input.Notes)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 64 || len(input.Notes) > 12000 ||
		len(input.Workspace) > 4096 || strings.ContainsAny(input.Name, "\r\n\x00") ||
		strings.ContainsRune(input.Workspace+input.Notes, 0) {
		return input, errors.New("请输入群名，并检查群说明和项目路径。")
	}
	if len(input.Members) == 0 || len(input.Members) > 12 {
		return input, errors.New("请选择 1 到 12 位群成员。")
	}
	oldIDs := make(map[[2]string]string, len(previous))
	for _, member := range previous {
		oldIDs[[2]string{member.Agent, member.Model}] = member.ID
	}
	leader := ""
	seenPairs := make(map[[2]string]bool)
	seenRows := make(map[string]bool)
	for i, member := range input.Members {
		member.Model = strings.TrimSpace(member.Model)
		member.ModelLabel = orvoModelLabel(member.ModelLabel)
		member.Strengths = strings.TrimSpace(member.Strengths)
		if utf8.RuneCountInString(member.Strengths) > 160 || strings.IndexFunc(member.Strengths, unicode.IsControl) >= 0 {
			return input, errors.New("擅长方向最多填写 160 个字符，请用一行描述。")
		}
		if member.Model == "" {
			member.ModelLabel = ""
		}
		agent, err := agents.Lookup(member.Agent)
		if member.Agent == "" || err != nil || agent.Command == "" ||
			(member.Model != "" && !orvoGroupModelID.MatchString(member.Model)) {
			return input, errors.New("群成员的 Agent 或模型型号无效。")
		}
		pair := [2]string{member.Agent, member.Model}
		if member.ID == "" || seenRows[member.ID] || seenPairs[pair] {
			return input, errors.New("同一个 Agent 和模型只能加入一次。")
		}
		seenRows[member.ID], seenPairs[pair] = true, true
		row := member.ID
		member.ID = oldIDs[pair]
		if member.ID == "" {
			member.ID = "member-" + randomToken()[:12]
		}
		if row == input.Leader {
			leader = member.ID
		}
		input.Members[i] = member
	}
	if leader == "" {
		return input, errors.New("请从群成员中选择主持模型。")
	}
	input.Leader = leader
	return input, nil
}

func (s *Server) saveOrvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	defer m.mu.Unlock()
	var input orvoGroupSettings
	if !readJSON(w, r, &input, 32<<10) {
		return
	}
	next := slices.Clone(m.groups)
	group := orvoGroup{ID: "group-" + randomToken()[:16], Created: time.Now()}
	index := -1
	if id := r.PathValue("group"); id != "" {
		index = m.findGroup(id)
		if index < 0 {
			http.NotFound(w, r)
			return
		}
		group = next[index]
		if group.ArchivedAt != nil {
			http.Error(w, "请先恢复已归档的群聊。", http.StatusConflict)
			return
		}
		if turn := lastGroupTurn(&group); turn != nil && turn.Running {
			http.Error(w, "请等本群的任务完成后再修改成员。", http.StatusConflict)
			return
		}
	}
	settings, err := normalizeOrvoGroup(input, group.Members)
	if err != nil {
		requestError(w, err)
		return
	}
	group.orvoGroupSettings = settings
	group.Revision++
	if index < 0 {
		next = append(next, group)
	} else {
		next[index] = group
	}
	if writeGroupSettings(s.orvoGroupsPath(), group) != nil {
		http.Error(w, "无法保存群聊设置。", http.StatusInternalServerError)
		return
	}
	m.groups = next
	jsonReply(w, struct {
		ID string `json:"id"`
	}{group.ID})
}

func (s *Server) archiveOrvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	defer m.mu.Unlock()
	index := m.findGroup(r.PathValue("group"))
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	var input struct {
		Archived *bool `json:"archived"`
	}
	if !readJSON(w, r, &input, 1024) {
		return
	}
	if input.Archived == nil {
		http.Error(w, "请选择归档或恢复群聊。", http.StatusBadRequest)
		return
	}
	group := m.groups[index]
	if group.Purging {
		http.Error(w, "此群聊已开始删除，请继续完成删除。", http.StatusConflict)
		return
	}
	if turn := lastGroupTurn(&group); turn != nil && turn.Running {
		http.Error(w, "请等本群的任务结束后再归档。", http.StatusConflict)
		return
	}
	if *input.Archived != (group.ArchivedAt != nil) {
		group.ArchivedAt = nil
		if *input.Archived {
			now := time.Now().UTC()
			group.ArchivedAt = &now
		}
		group.Revision++
		if err := writeGroupSettings(s.orvoGroupsPath(), group); err != nil {
			http.Error(w, "无法保存群聊的归档状态。", http.StatusInternalServerError)
			return
		}
		m.groups[index] = group
	}
	jsonReply(w, map[string]bool{"ok": true})
}

func removeGroupFiles(path, id string) error {
	if !orvoGroupFileID.MatchString(id) {
		return errors.New("invalid Orvo CLI group path")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("Orvo CLI group is not a directory")
	}
	room, err := root.OpenRoot(id)
	if err != nil {
		return err
	}
	err = clearGroupFiles(room, id)
	closeErr := room.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Remove(id)
}

func clearGroupFiles(room *os.Root, id string) error {
	directory, err := room.Open(".")
	if err != nil {
		return err
	}
	files, err := directory.ReadDir(-1)
	_ = directory.Close()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	data, err := room.ReadFile("group.json")
	if err != nil {
		return err
	}
	var group orvoGroup
	if err := json.Unmarshal(data, &group); err != nil || group.ID != id || group.ArchivedAt == nil || !group.Purging {
		return errors.New("Orvo CLI group has no matching deletion marker")
	}
	// Keep the deletion marker until all conversation and cache files are gone.
	for _, file := range files {
		if file.Name() != "group.json" {
			if err := room.RemoveAll(file.Name()); err != nil {
				return err
			}
		}
	}
	return room.Remove("group.json")
}

func (s *Server) deleteOrvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	defer m.mu.Unlock()
	index := m.findGroup(r.PathValue("group"))
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	group := m.groups[index]
	if group.ArchivedAt == nil {
		http.Error(w, "请先归档群聊，再永久删除。", http.StatusConflict)
		return
	}
	if turn := lastGroupTurn(&group); turn != nil && turn.Running {
		http.Error(w, "请等本群的任务结束后再删除。", http.StatusConflict)
		return
	}
	path := s.orvoGroupsPath()
	if !group.Purging {
		group.Purging = true
		if err := writeGroupSettings(path, group); err != nil {
			http.Error(w, "无法开始删除群聊。", http.StatusInternalServerError)
			return
		}
		group.Turns = nil
		m.groups[index] = group
	}
	if err := removeGroupFiles(path, group.ID); err != nil {
		http.Error(w, "群聊缓存尚未清理完毕，请重试删除。", http.StatusInternalServerError)
		return
	}
	m.groups = slices.Delete(m.groups, index, index+1)
	delete(m.groupCancel, group.ID)
	jsonReply(w, map[string]bool{"ok": true})
}

func orvoGroupVisibleReply(phase string) bool {
	switch phase {
	case "discussion_plan", "delegated", "member_reply", "member_unavailable", "specialist_result",
		"peer_question", "peer_answer", "handoff", "review_result", "completed", "clarifying", "blocked", "stopped":
		return true
	}
	return false
}

func groupTerms(text string) map[string]bool {
	terms := make(map[string]bool)
	for _, term := range orvoTechnicalTerm.FindAllString(strings.ToLower(text), -1) {
		term = strings.Trim(term, "._:/-")
		switch term {
		case "the", "and", "with", "please", "this", "that", "check", "fix", "from":
		default:
			terms[term] = true
		}
	}
	var previous rune
	for _, current := range text {
		if unicode.Is(unicode.Han, current) {
			if previous != 0 {
				term := string([]rune{previous, current})
				switch term {
				case "一下", "这个", "可以", "现在", "之前", "怎么", "什么", "我们", "你们":
				default:
					terms[term] = true
				}
			}
			previous = current
		} else {
			previous = 0
		}
	}
	return terms
}

func relatedGroupTurns(turns []orvoGroupTurn, before int, prompt string) map[int]bool {
	query := groupTerms(prompt)
	if len(query) == 0 {
		return nil
	}
	type match struct{ index, score int }
	var ranked []match
	for i := 0; i < before; i++ {
		turn := turns[i]
		terms := groupTerms(turn.Prompt)
		for _, event := range turn.Events {
			if orvoGroupVisibleReply(event.Phase) {
				for term := range groupTerms(event.Message) {
					terms[term] = true
				}
			}
		}
		score := 0
		for term := range query {
			if terms[term] {
				score++
				if strings.ContainsAny(term, "./_") {
					score += 3
				}
			}
		}
		if score >= 2 {
			ranked = append(ranked, match{i, score})
		}
	}
	slices.SortFunc(ranked, func(a, b match) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return b.index - a.index
	})
	picks := make(map[int]bool, 3)
	for _, item := range ranked[:min(3, len(ranked))] {
		picks[item.index] = true
	}
	return picks
}

func groupHistory(turns []orvoGroupTurn, reference, prompt string) ([]orvoGroupContextTurn, error) {
	var history []orvoGroupContextTurn
	var quoted *orvoGroupContextTurn
	positions := make(map[string]int)
	recent := max(0, len(turns)-12)
	related := relatedGroupTurns(turns, recent, prompt)
	found := reference == ""
	for i, turn := range turns {
		found = found || turn.ID == reference
		if i < recent && !related[i] && turn.ID != reference {
			continue
		}
		positions[turn.ID] = i
		item := orvoGroupContextTurn{ID: turn.ID, Prompt: orvoCLIContextText(turn.Prompt),
			Target: turn.TargetName, Referenced: turn.ID == reference}
		if item.Referenced {
			item.Prompt = turn.Prompt
		}
		for _, event := range turn.Events {
			if orvoGroupVisibleReply(event.Phase) {
				message := orvoCLIContextText(event.Message)
				if item.Referenced {
					message = event.Message
				}
				event.Message = message
				item.Replies = append(item.Replies, event)
			}
		}
		if item.Referenced {
			quoted = &item
			continue
		}
		history = append(history, item)
	}
	if !found {
		return nil, errors.New("引用的消息不在这个群里。")
	}
	// Keep the most recent turns within the runner's input budget, reserving
	// space for the original text of the message explicitly quoted by the user.
	if quoted != nil {
		history = append(history, *quoted)
	}
	for len(history) != 0 {
		data, _ := json.Marshal(history)
		if len(data) <= 64<<10 {
			break
		}
		if history[0].Referenced {
			// Keep the original cited request. Trim older replies only if a long
			// collaboration would crowd out this turn's assignments and peer notes.
			if len(history[0].Replies) == 0 {
				break
			}
			history[0].Replies = history[0].Replies[1:]
		} else {
			history = history[1:]
		}
	}
	slices.SortFunc(history, func(left, right orvoGroupContextTurn) int {
		return positions[left.ID] - positions[right.ID]
	})
	return history, nil
}

func groupRun(group orvoGroup, input orvoGroupMessage) (orvoCLIRun, string, error) {
	history, err := groupHistory(group.Turns, input.Reference, input.Prompt)
	if err != nil {
		return orvoCLIRun{}, "", err
	}
	run := orvoCLIRun{Prompt: input.Prompt, Group: &orvoGroupContext{
		Name: group.Name, Notes: group.Notes, Target: input.Target, History: history,
	}}
	if group.Workspace != "" {
		run.Group.Project = filepath.Base(group.Workspace)
	}
	targetName := ""
	for _, member := range group.Members {
		agent, err := agents.Lookup(member.Agent)
		if err != nil || member.Agent == "" || agent.Command == "" {
			return orvoCLIRun{}, "", errors.New("群成员不可用，请检查群设置。")
		}
		provider := orvoCLIProvider{ID: agent.ID, Name: agent.Name, Command: agent.Command,
			Member: member.ID, Model: member.Model, ModelLabel: member.ModelLabel, Strengths: member.Strengths}
		if member.ID == group.Leader {
			run.Leader = &provider
		}
		if member.ID == input.Target {
			targetName = provider.Name
			if provider.ModelLabel != "" {
				targetName += " · " + provider.ModelLabel
			} else if provider.Model != "" {
				targetName += " · " + provider.Model
			}
		}
		run.Providers = append(run.Providers, provider)
	}
	if run.Leader == nil || (input.Target != "" && input.Target != "all" && targetName == "") {
		return orvoCLIRun{}, "", errors.New("请选择当前群里的主持或成员。")
	}
	return run, targetName, nil
}

func normalizeGroupMessage(input orvoGroupMessage) orvoGroupMessage {
	input.Prompt = strings.TrimSpace(input.Prompt)
	if input.Target == "" || input.Target == "all" {
		if mention := orvoEveryoneMention.FindString(input.Prompt); mention != "" {
			input.Target = "all"
			input.Prompt = strings.TrimSpace(strings.TrimPrefix(input.Prompt, mention))
		} else if input.Target == "" && orvoEveryoneReply.MatchString(input.Prompt) {
			input.Target = "all"
		}
	}
	return input
}

func (s *Server) sendOrvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.canUseOrvoCLI(r) {
		http.Error(w, "请在 Orvo 工作台中使用群聊。", http.StatusForbidden)
		return
	}
	var input orvoGroupMessage
	if !readJSON(w, r, &input, 32<<10) {
		return
	}
	input = normalizeGroupMessage(input)
	if _, err := parseOrvoCLIInput(orvoCLIInput{Prompt: input.Prompt}); err != nil {
		requestError(w, err)
		return
	}
	if !s.op.TryLock() {
		http.Error(w, "环境正在执行其他操作，请稍后再试。", http.StatusConflict)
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
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	id := r.PathValue("group")
	index := m.findGroup(id)
	if index < 0 {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	group := m.groups[index]
	if group.ArchivedAt != nil {
		m.mu.Unlock()
		http.Error(w, "请先恢复已归档的群聊。", http.StatusConflict)
		return
	}
	if turn := lastGroupTurn(&group); turn != nil && turn.Running {
		m.mu.Unlock()
		http.Error(w, "这个群已有任务在运行。", http.StatusConflict)
		return
	}
	m.mu.Unlock()
	run, targetName, err := groupRun(group, input)
	if err != nil {
		requestError(w, err)
		return
	}
	// Chat remains usable with only the shared message history. A delegated
	// code task checks the project when it actually needs a checkout.
	if group.Workspace != "" && input.Target == "" {
		workspace, err := s.connectProject(group.Workspace, false)
		if err == nil {
			run.Workspace = guestPath(workspace)
		}
		if !strings.HasPrefix(run.Workspace, "/") {
			run.Workspace, run.ProjectUnavailable = "", true
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	index = m.findGroup(id)
	if index < 0 || m.groups[index].Revision != group.Revision {
		http.Error(w, "群设置已更新，请重新发送。", http.StatusConflict)
		return
	}
	lifetime, release, err := s.beginActivity(context.Background())
	if err != nil {
		http.Error(w, "工作台正在关闭，请重试", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(lifetime, 55*time.Minute)
	turn := orvoGroupTurn{ID: randomToken()[:20], orvoGroupMessage: input, TargetName: targetName,
		Started: time.Now(), Phase: "planning", Running: true}
	if input.Reference != "" {
		for _, cited := range run.Group.History {
			if cited.Referenced {
				turn.ReferenceText = orvoCLIContextText(cited.Prompt)
				break
			}
		}
	}
	next := slices.Clone(m.groups)
	next[index].Turns = append(slices.Clone(next[index].Turns), turn)
	path := s.orvoGroupsPath()
	if writeGroupTurn(path, id, turn) != nil {
		cancel()
		release()
		http.Error(w, "无法保存这条群消息。", http.StatusInternalServerError)
		return
	}
	m.groups, m.groupCancel[id] = next, cancel
	go func() {
		defer release()
		defer cancel()
		err := s.runOrvoCLI(ctx, run, func(event orvoCLIEvent) bool {
			return m.recordGroup(id, turn.ID, path, event)
		})
		m.finishGroup(id, turn.ID, path, err, ctx.Err())
	}()
	jsonReply(w, turn)
}

func (m *orvoCLIController) runningGroupTurn(group, turn string) *orvoGroupTurn {
	if index := m.findGroup(group); index >= 0 {
		task := lastGroupTurn(&m.groups[index])
		if task != nil && task.ID == turn && task.Running {
			return task
		}
	}
	return nil
}

func (m *orvoCLIController) recordGroup(group, turn, path string, event orvoCLIEvent) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.runningGroupTurn(group, turn)
	if task == nil || task.Phase == "stopping" {
		return false
	}
	task.Phase = event.Phase
	task.Events = append(task.Events, event)
	if orvoGroupVisibleReply(event.Phase) {
		task.SaveError = writeGroupTurn(path, group, *task) != nil
	}
	return true
}

func (m *orvoCLIController) finishGroup(group, turn, path string, err, contextErr error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.runningGroupTurn(group, turn)
	if task == nil {
		return
	}
	var end orvoCLIEvent
	switch {
	case task.Phase == "stopping" || errors.Is(contextErr, context.Canceled):
		end = orvoCLIEvent{Phase: "stopped", Message: "任务已停止。"}
	case task.Phase == "completed" || task.Phase == "clarifying" || task.Phase == "blocked" || task.Phase == "stopped":
	case errors.Is(contextErr, context.DeadlineExceeded):
		end = orvoCLIEvent{Phase: "blocked", Message: "协作任务运行超时，请检查所用 CLI 后重试。"}
	case err != nil:
		end = orvoCLIEvent{Phase: "blocked", Message: "协作任务与 Linux 环境的连接中断，请检查项目和环境状态后重试。"}
	default:
		end = orvoCLIEvent{Phase: "blocked", Message: "CLI 任务提前结束，请检查项目状态后重试。"}
	}
	if end.Phase != "" {
		task.Phase = end.Phase
		task.Events = append(task.Events, end)
	}
	task.Running, task.SaveError = false, false
	delete(m.groupCancel, group)
	task.SaveError = writeGroupTurn(path, group, *task) != nil
}

func (s *Server) stopOrvoGroup(w http.ResponseWriter, r *http.Request) {
	if !s.lockOrvoGroups(w, r) {
		return
	}
	m := &s.orvoCLI
	defer m.mu.Unlock()
	var input struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &input, 1024) {
		return
	}
	id := r.PathValue("group")
	task, cancel := m.runningGroupTurn(id, input.ID), m.groupCancel[id]
	if task == nil || task.Phase == "applying" || cancel == nil {
		http.Error(w, "当前任务已结束、变更或正在写回改动", http.StatusConflict)
		return
	}
	task.Phase = "stopping"
	cancel()
	jsonReply(w, map[string]bool{"ok": true})
}
