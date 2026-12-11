package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOrvoGroupArchivePreservesHistoryAndDeletePurgesOnlyThatGroup(t *testing.T) {
	s := &Server{origin: "http://localhost:47891", token: "orvo-archive-test", profile: t.TempDir()}
	root := s.orvoGroupsPath()
	call := func(server *Server, handler http.HandlerFunc, method, suffix, group, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/orvo-cli/groups"+suffix, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.SetPathValue("group", group)
		r.AddCookie(&http.Cookie{Name: server.cookieName() + "-desktop", Value: trustedViewProof(server.token)})
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, suffix, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	settings := orvoGroupSettings{
		Name: "Group archive fixture", Leader: "member-a",
		Members: []orvoGroupMember{{ID: "member-a", Agent: "codex"}},
	}
	first, second := "group-"+strings.Repeat("a", 16), "group-"+strings.Repeat("b", 16)
	for _, id := range []string{first, second} {
		group := orvoGroup{ID: id, Created: time.Now(), orvoGroupSettings: settings}
		if err := writeGroupSettings(root, group); err != nil {
			t.Fatal(err)
		}
		turn := orvoGroupTurn{ID: strings.Repeat("t", 20), Started: time.Now(), Phase: "completed",
			orvoGroupMessage: orvoGroupMessage{Prompt: "Saved question"},
			Events:           []orvoCLIEvent{{Phase: "member_reply", Message: "Saved answer"}},
		}
		if err := writeGroupTurn(root, id, turn); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, first, ".orvo-write-fixture"), []byte("staged turn cache"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.profile, "unrelated.json"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	// Deleting a child link may unlink it, but must never traverse the target.
	_ = os.Symlink(filepath.Join(root, second), filepath.Join(root, first, "linked-room"))

	call(s, s.deleteOrvoGroup, http.MethodDelete, "/"+first, first, "", http.StatusConflict)
	lastGroupTurn(&s.orvoCLI.groups[s.orvoCLI.findGroup(first)]).Running = true
	call(s, s.archiveOrvoGroup, http.MethodPost, "/"+first+"/archive", first, `{"archived":true}`, http.StatusConflict)
	lastGroupTurn(&s.orvoCLI.groups[s.orvoCLI.findGroup(first)]).Running = false
	call(s, s.archiveOrvoGroup, http.MethodPost, "/"+first+"/archive", first, `{"archived":true}`, http.StatusOK)
	if data := call(s, s.orvoGroups, http.MethodGet, "", "", "", http.StatusOK); strings.Contains(data, first) || !strings.Contains(data, second) {
		t.Fatalf("active group list incorrect: %s", data)
	}
	archived := call(s, s.orvoGroups, http.MethodGet, "?archived=1", "", "", http.StatusOK)
	if !strings.Contains(archived, first) || strings.Contains(archived, second) || strings.Contains(archived, "Saved question") {
		t.Fatalf("archive listing must expose only archived summaries: %s", archived)
	}
	reopened := &Server{origin: s.origin, token: s.token, profile: s.profile}
	call(reopened, reopened.orvoGroup, http.MethodGet, "/"+first, first, "", http.StatusNotFound)
	call(reopened, reopened.archiveOrvoGroup, http.MethodPost, "/"+first+"/archive", first, `{"archived":false}`, http.StatusOK)
	restored := call(reopened, reopened.orvoGroup, http.MethodGet, "/"+first, first, "", http.StatusOK)
	if !strings.Contains(restored, "Saved question") || !strings.Contains(restored, "Saved answer") {
		t.Fatalf("archive and restore lost messages: %s", restored)
	}
	call(reopened, reopened.archiveOrvoGroup, http.MethodPost, "/"+first+"/archive", first, `{"archived":true}`, http.StatusOK)
	call(reopened, reopened.deleteOrvoGroup, http.MethodDelete, "/"+first, first, "", http.StatusOK)
	if _, err := os.Stat(filepath.Join(root, first)); !os.IsNotExist(err) {
		t.Fatalf("deleted group's files still exist: %v", err)
	}
	if reopened.orvoCLI.findGroup(first) != -1 {
		t.Fatal("deleted group's in-memory history still exists")
	}
	if _, err := os.Stat(filepath.Join(root, second, "turn-"+strings.Repeat("t", 20)+".json")); err != nil {
		t.Fatalf("sibling group content was touched: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(s.profile, "unrelated.json")); err != nil || string(got) != "keep" {
		t.Fatalf("unrelated profile data was touched: %q %v", got, err)
	}
	restarted := &Server{origin: s.origin, token: s.token, profile: s.profile}
	if got := call(restarted, restarted.orvoGroups, http.MethodGet, "?archived=1", "", "", http.StatusOK); strings.TrimSpace(got) != "[]" {
		t.Fatalf("deleted group reappeared after restart: %s", got)
	}
}

func TestOrvoGroupInterruptedPurgeReadsOnlyMarkerAndCanResume(t *testing.T) {
	profile := t.TempDir()
	now := time.Now()
	group := orvoGroup{ID: "group-" + strings.Repeat("c", 16), Created: now, ArchivedAt: &now, Purging: true}
	s := &Server{profile: profile}
	root := s.orvoGroupsPath()
	if err := writeGroupSettings(root, group); err != nil {
		t.Fatal(err)
	}
	turn := filepath.Join(root, group.ID, "turn-"+strings.Repeat("t", 20)+".json")
	if err := os.WriteFile(turn, []byte("incomplete cached turn"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.orvoCLI.loadGroups(root); err != nil || len(s.orvoCLI.groups) != 1 || len(s.orvoCLI.groups[0].Turns) != 0 {
		t.Fatalf("reloaded pending-deletion content: %v", err)
	}
	if err := removeGroupFiles(root, group.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(turn); !os.IsNotExist(err) {
		t.Fatalf("interrupted deletion left its cached turn: %v", err)
	}
	if err := removeGroupFiles(root, "../unrelated"); err == nil {
		t.Fatal("accepted an unrelated path")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("group root was removed: %v", err)
	}
	remaining, err := os.ReadDir(root)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("left group files: %v %v", remaining, err)
	}
}

func TestGroupEveryoneMention(t *testing.T) {
	for _, tc := range []struct{ text, target, prompt, recipient string }{
		{"都回应我一下", "", "都回应我一下", "all"},
		{"请大家都分别回答一下！", "", "请大家都分别回答一下！", "all"},
		{"@全体成员 这段代码做了什么？", "", "这段代码做了什么？", "all"},
		{" @ALL: Hello ", "", "Hello", "all"},
		{"@所有成员：", "", "", "all"},
		{"都回应我一下", "member-x", "都回应我一下", "member-x"},
		{"不用大家回应我一下", "", "不用大家回应我一下", ""},
		{"@allow 这个参数", "", "@allow 这个参数", ""},
		{"请给我解释 @all", "", "请给我解释 @all", ""},
	} {
		got := normalizeGroupMessage(orvoGroupMessage{Prompt: tc.text, Target: tc.target, Reference: "ref"})
		if got.Prompt != tc.prompt || got.Target != tc.recipient || got.Reference != "ref" {
			t.Errorf("normalizeGroupMessage(%q, %q) = %+v", tc.text, tc.target, got)
		}
	}
}

func TestOrvoGroupMembershipAndContextSurviveRestart(t *testing.T) {
	s := &Server{origin: "http://localhost:47891", token: "orvo-group-test", profile: t.TempDir()}
	call := func(server *Server, handler http.HandlerFunc, method, group, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/orvo-cli/groups", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.SetPathValue("group", group)
		r.AddCookie(&http.Cookie{Name: server.cookieName() + "-desktop", Value: trustedViewProof(server.token)})
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	create := func(body string) string {
		t.Helper()
		w := call(s, s.saveOrvoGroup, http.MethodPost, "", body)
		var result struct{ ID string }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.ID == "" {
			t.Fatalf("creating group: %d %s", w.Code, w.Body)
		}
		return result.ID
	}
	alpha := create(`{"name":"Alpha","workspace":"/project/a","notes":"Preserve order.","members":[{"id":"1","agent":"claude","model":"sonnet","strengths":"  前端验收  "},{"id":"2","agent":"claude","model":"opus","strengths":"方案设计"}],"leader":"2"}`)
	beta := create(`{"name":"Beta","members":[{"id":"1","agent":"codex","model":""}],"leader":"1"}`)
	if alpha == beta {
		t.Fatal("the two groups share an identity")
	}
	duplicate := call(s, s.saveOrvoGroup, http.MethodPost, "", `{"name":"Duplicate","leader":"1","members":[{"id":"1","agent":"claude","model":"opus"},{"id":"2","agent":"claude","model":"opus"}]}`)
	if duplicate.Code != http.StatusBadRequest {
		t.Fatalf("duplicate accepted: %d %s", duplicate.Code, duplicate.Body)
	}
	invalid := call(s, s.saveOrvoGroup, http.MethodPost, "", `{"name":"Invalid strengths","leader":"1","members":[{"id":"1","agent":"claude","model":"opus","strengths":"front end\nbackend"}]}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("multiline strengths accepted: %d %s", invalid.Code, invalid.Body)
	}
	first := orvoGroupTurn{ID: strings.Repeat("a", 20), orvoGroupMessage: orvoGroupMessage{Prompt: "Original requirement: " + strings.Repeat("long context ", 100)},
		Started: time.Now(), Phase: "completed", Events: []orvoCLIEvent{
			{Phase: "member_reply", Name: "Claude", Model: "sonnet", Message: "Alpha decision"},
			{Phase: "peer_question", Name: "Claude", Model: "sonnet", Recipient: "Claude · opus", Message: "Which constraint applies?"},
		}}
	if err := writeGroupTurn(s.orvoGroupsPath(), alpha, first); err != nil {
		t.Fatal(err)
	}
	if err := writeGroupTurn(s.orvoGroupsPath(), beta, orvoGroupTurn{
		ID: strings.Repeat("b", 20), orvoGroupMessage: orvoGroupMessage{Prompt: "Beta private context"},
		Started: time.Now(), Running: true, Phase: "planning",
	}); err != nil {
		t.Fatal(err)
	}
	reopened := &Server{origin: s.origin, token: s.token, profile: s.profile}
	w := call(reopened, reopened.orvoGroup, http.MethodGet, alpha, "")
	var room orvoGroup
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &room) != nil || len(room.Turns) != 1 {
		t.Fatalf("reopened room: %s", w.Body)
	}
	run, _, err := groupRun(room, orvoGroupMessage{Prompt: "Continue", Reference: first.ID})
	if err != nil || run.Group.Notes != "Preserve order." || run.Leader.Model != "opus" ||
		run.Leader.Strengths != "方案设计" || run.Providers[0].Strengths != "前端验收" ||
		len(run.Group.History) != 1 || run.Group.History[0].Prompt != first.Prompt ||
		len(run.Group.History[0].Replies) != 2 || run.Group.History[0].Replies[0].Message != "Alpha decision" ||
		run.Group.History[0].Replies[1].Recipient != "Claude · opus" {
		t.Fatalf("group prompt lost member binding or original context: %+v %v", run.Group, err)
	}
	if _, _, err := groupRun(room, orvoGroupMessage{Prompt: "Continue", Reference: strings.Repeat("b", 20)}); err == nil {
		t.Fatal("accepted a reference from another group")
	}
	w = call(reopened, reopened.orvoGroup, http.MethodGet, beta, "")
	if !strings.Contains(w.Body.String(), "Beta private context") || !strings.Contains(w.Body.String(), `"phase":"stopped"`) ||
		strings.Contains(w.Body.String(), "Alpha decision") {
		t.Fatalf("restart recovery or room isolation failed: %s", w.Body)
	}
}

func TestOrvoGroupWritebackAndHistoryAreScopedToTheTurn(t *testing.T) {
	m := &orvoCLIController{groups: []orvoGroup{{ID: "a"}, {ID: "b"}}}
	for i := range m.groups {
		m.groups[i].Turns = []orvoGroupTurn{{ID: m.groups[i].ID + "1", Running: true, Phase: "planning"}}
	}
	path := t.TempDir()
	if m.recordGroup("b", "a1", path, orvoCLIEvent{Phase: "applying"}) {
		t.Fatal("another group's turn was allowed to write back")
	}
	if !m.recordGroup("a", "a1", path, orvoCLIEvent{Phase: "completed", Message: "a done"}) {
		t.Fatal("current turn rejected")
	}
	m.finishGroup("a", "a1", path, nil, nil)
	if m.groups[0].Turns[0].Running || !m.groups[1].Turns[0].Running {
		t.Fatal("finishing one room affected the other")
	}
}

func TestOrvoGroupHistoryFindsOlderTechnicalDecisions(t *testing.T) {
	turns := []orvoGroupTurn{{ID: "older", orvoGroupMessage: orvoGroupMessage{Prompt: "Keep the old response shape in gateway/route.go."}},
		{ID: "irrelevant", orvoGroupMessage: orvoGroupMessage{Prompt: "Pick a wallpaper."}}}
	for i := range 13 {
		turns = append(turns, orvoGroupTurn{ID: strings.Repeat("x", i+1), orvoGroupMessage: orvoGroupMessage{Prompt: "Today we ran package checks."}})
	}
	history, err := groupHistory(turns, "", "Review the latest change to gateway/route.go.")
	if err != nil || len(history) != 13 || history[0].ID != "older" {
		t.Fatalf("lost the earlier technical decision or included unrelated history: %+v %v", history, err)
	}
}
