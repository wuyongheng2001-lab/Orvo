package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOrvoCLIValidatesTask(t *testing.T) {
	input := orvoCLIInput{Workspace: "/project", Prompt: "  fix the counter  ", Author: "codex", Reviewer: "claude"}
	run, err := parseOrvoCLIInput(input)
	if err != nil || run.Author.Command != "codex" || run.Reviewer.Command != "claude" || run.Prompt != "fix the counter" {
		t.Fatalf("validated run = %+v, %v", run, err)
	}
	input.Author = "sh;touch ignored"
	if _, err := parseOrvoCLIInput(input); err == nil {
		t.Fatal("allowed an executable outside the agent registry")
	}
	input.Author = input.Reviewer
	if _, err := parseOrvoCLIInput(input); err == nil {
		t.Fatal("allowed the same session provider to review its own work")
	}
	if run, err := parseOrvoCLIInput(orvoCLIInput{Workspace: "/project", Prompt: "fix it"}); err != nil || run.Author.ID != "" {
		t.Fatalf("automatic task: %+v, %v", run, err)
	}
	if _, err := parseOrvoCLIInput(orvoCLIInput{Prompt: "你好"}); err != nil {
		t.Fatalf("chat without a project: %v", err)
	}
	if _, err := parseOrvoCLIInput(orvoCLIInput{Prompt: "fix it", Author: "codex", Reviewer: "claude"}); err == nil {
		t.Fatal("allowed a manually delegated code task without a project")
	}
}

func TestOrvoCLISavesLeaderAndScopesHistory(t *testing.T) {
	s := &Server{origin: "http://localhost:47891", token: "test-controller", profile: t.TempDir()}
	request := func(method, path, body string) *http.Request {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		return r
	}
	w := httptest.NewRecorder()
	s.saveOrvoCLISettings(w, request(http.MethodPost, "/api/orvo-cli/settings", `{"leader":"codex"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("save returned %d: %s", w.Code, w.Body.String())
	}
	s.orvoCLI.task = orvoCLITask{ID: "request", Leader: "codex", Running: true, Phase: "clarifying",
		Input:  orvoCLIInput{Workspace: "/project", Prompt: "Please fix the counter."},
		Events: []orvoCLIEvent{{Phase: "clarifying", Message: "What should it count?"}}}
	s.orvoCLI.finish(nil, nil, s.orvoCLIStatePath())

	reopened := &Server{origin: s.origin, token: s.token, profile: s.profile}
	w = httptest.NewRecorder()
	reopened.orvoCLIStatus(w, request(http.MethodGet, "/api/orvo-cli", ""))
	var saved orvoCLIState
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.Leader != "codex" {
		t.Fatalf("reopened state: %s", w.Body.String())
	}
	history := orvoCLIHistory(saved.Turns, "/project")
	if len(history) != 1 || history[0].Answer != "What should it count?" || history[0].Workspace != "" || len(orvoCLIHistory(saved.Turns, "/other")) != 0 {
		t.Fatalf("history escaped its project or lost the clarification: %+v", history)
	}
}

func TestOrvoCLIRequiresDesktopView(t *testing.T) {
	s := &Server{origin: "http://localhost:47891", token: "test-controller", profile: t.TempDir()}
	r := httptest.NewRequest(http.MethodGet, "/api/orvo-cli", nil)
	for _, test := range []struct {
		name      string
		initiator string
		trusted   bool
		want      int
	}{
		{"web", "", false, http.StatusForbidden},
		{"desktop", "", true, http.StatusOK},
		{"agent", jobInitiatorAgent, true, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := r.Clone(context.Background())
			req.Header.Set(jobInitiatorHeader, test.initiator)
			if test.trusted {
				req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
			}
			w := httptest.NewRecorder()
			s.orvoCLIStatus(w, req)
			if w.Code != test.want {
				t.Fatalf("got status %d, want %d", w.Code, test.want)
			}
		})
	}
}

func TestOrvoCLICancellationRejectsWriteback(t *testing.T) {
	m := &orvoCLIController{task: orvoCLITask{ID: "test", Running: true, Phase: "stopping"}}
	if m.record(orvoCLIEvent{Phase: "applying"}) {
		t.Fatal("a stopped workflow was authorized to apply changes")
	}
	m.finish(nil, context.Canceled, "")
	if m.task.Running || m.task.Phase != "stopped" {
		t.Fatalf("unexpected stopped task %+v", m.task)
	}
}

func TestOrvoCLIStreamsRunner(t *testing.T) {
	// The embedded source alone exceeds the Windows command-line limit.
	if n := len(orvoCLICommand()); n >= 32767 {
		t.Fatalf("Orvo CLI launch command is too long for Windows: %d bytes", n)
	}
	python := findOrvoCLITestPython(t)
	home := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-X", "utf8", "-u", "-c", orvoCLILoader)
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	input := orvoCLIRun{Workspace: filepath.Join(home, "missing-project"), Prompt: "协作测试"}
	if err := writeOrvoCLIInput(stdin, input); err != nil {
		cancel()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("streamed runner failed: %v\n%s", err, stderr.String())
	}
	var event orvoCLIEvent
	if err := json.Unmarshal(stdout.Bytes(), &event); err != nil || event.Phase != "blocked" ||
		!strings.Contains(event.Message, "Linux 环境无法访问所选项目") {
		t.Fatalf("runner did not receive the task: %s (%v)", stdout.String(), err)
	}
}

func findOrvoCLITestPython(t *testing.T) string {
	t.Helper()
	python, err := exec.LookPath("python")
	if err != nil {
		python, err = exec.LookPath("python3")
	}
	if err != nil {
		t.Skip("Python unavailable")
	}
	return python
}

func TestOrvoCLIWorkflow(t *testing.T) {
	python := findOrvoCLITestPython(t)
	cmd := exec.Command(python, "-B", "-X", "utf8", "orvo_cli_test.py")
	cmd.Env = append(os.Environ(), "ORVO_CLI_test_providers="+orvoCLIProviderIDs())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("guest workflow tests: %v\n%s", err, output)
	}
}

func orvoCLIProviderIDs() string {
	var result string
	for _, provider := range orvoCLIProviders() {
		if result != "" {
			result += ","
		}
		result += provider.ID
	}
	return result
}
