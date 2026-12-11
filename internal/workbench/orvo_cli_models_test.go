package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestOrvoCLIModelCatalogUsesDocumentedFallbackAndValidatesOptions(t *testing.T) {
	discovered := []orvoCLIModel{
		{ID: "gpt-6.2-sol", Label: " GPT-6.2 Sol "},
		{ID: "gpt-6.2-sol", Label: "repeat"},
		{ID: "copilot;unexpected", Label: "invalid"},
		{ID: "vendor/custom", Label: "invalid\nlabel"},
	}
	want := []orvoCLIModel{{"gpt-6.2-sol", "GPT-6.2 Sol"}, {"vendor/custom", "vendor/custom"}}
	if got := normalizeOrvoModels(discovered); !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %+v, want %+v", got, want)
	}
	s := &Server{token: "model-catalog-test", profile: t.TempDir()}
	request := httptest.NewRequest(http.MethodGet, "/api/orvo-cli/models/claude", nil)
	request.SetPathValue("agent", "claude")
	w := httptest.NewRecorder()
	s.orvoCLIModels(w, request)
	if w.Code != http.StatusForbidden {
		t.Fatalf("catalogue accessible without workbench proof: %d", w.Code)
	}
	request.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w = httptest.NewRecorder()
	s.orvoCLIModels(w, request)
	var result struct {
		Models []orvoCLIModel
		Live   bool
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
		result.Live || len(result.Models) != 3 || result.Models[0].ID != "sonnet" {
		t.Fatalf("unexpected fallback: %d %s", w.Code, w.Body)
	}
	request.SetPathValue("agent", "copilot")
	w = httptest.NewRecorder()
	s.orvoCLIModels(w, request)
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Live || len(result.Models) != 0 {
		t.Fatalf("Copilot advertised unverified models: %d %s", w.Code, w.Body)
	}
	request.SetPathValue("agent", "not-an-agent")
	w = httptest.NewRecorder()
	s.orvoCLIModels(w, request)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown CLI model catalogue returned: %d", w.Code)
	}
}

func TestOrvoGroupRunPreservesModelIdentityAndLabel(t *testing.T) {
	settings, err := normalizeOrvoGroup(orvoGroupSettings{
		Name: "反演", Leader: "row1",
		Members: []orvoGroupMember{
			{ID: "row1", Agent: "codex", Model: "gpt-6.2-sol", ModelLabel: " GPT-6.2 Sol "},
			{ID: "row2", Agent: "codex", ModelLabel: "not an actual model"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	group := orvoGroup{orvoGroupSettings: settings}
	run, target, err := groupRun(group, orvoGroupMessage{Prompt: "你好", Target: group.Leader})
	if err != nil || run.Leader.Model != "gpt-6.2-sol" || run.Leader.ModelLabel != "GPT-6.2 Sol" ||
		run.Providers[1].ModelLabel != "" || target != "Codex · GPT-6.2 Sol" {
		t.Fatalf("model identity lost: %+v %q %v", run, target, err)
	}
}
