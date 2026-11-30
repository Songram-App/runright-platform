package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExecuteTool_DeniedWithoutAuthorizer(t *testing.T) {
	a := New(nil, Config{Provider: ProviderOllama})
	// db is nil, so executing get_job_details would panic; denial must come first.
	res, err := a.ExecuteTool(context.Background(), ToolCall{Name: "get_job_details", Arguments: json.RawMessage(`{"job_id":"x"}`)}, "u", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Success || !strings.Contains(res.Error, "no tool authorizer") {
		t.Fatalf("expected denial, got %+v", res)
	}
}

func TestExecuteTool_AuthorizerControlsExecution(t *testing.T) {
	a := New(nil, Config{Provider: ProviderOllama})
	var seenUser, seenTool string
	allow := false
	a.SetToolAuthorizer(func(_ context.Context, user, tool string) error {
		seenUser, seenTool = user, tool
		if !allow {
			return context.DeadlineExceeded
		}
		return nil
	})

	res, _ := a.ExecuteTool(context.Background(), ToolCall{Name: "get_job_details", Arguments: json.RawMessage(`{"job_id":"x"}`)}, "bob@example.com", "")
	if res.Success {
		t.Fatalf("denied call must not succeed: %+v", res)
	}
	if seenUser != "bob@example.com" || seenTool != "get_job_details" {
		t.Fatalf("authorizer saw (%q, %q)", seenUser, seenTool)
	}

	allow = true
	res, _ = a.ExecuteTool(context.Background(), ToolCall{Name: "analyze_page", Arguments: json.RawMessage(`{}`)}, "bob@example.com", "")
	if !res.Success {
		t.Fatalf("allowed call failed: %+v", res)
	}
}

func TestProviderEndpoint(t *testing.T) {
	if got := providerEndpoint("", "https://api.openai.com", "/v1/chat/completions"); got != "https://api.openai.com/v1/chat/completions" {
		t.Errorf("default endpoint = %q", got)
	}
	if got := providerEndpoint("http://llm.internal:8000/", "https://api.openai.com", "/v1/chat/completions"); got != "http://llm.internal:8000/v1/chat/completions" {
		t.Errorf("custom endpoint = %q", got)
	}
}

func TestSummaryCallsHonourBaseURL(t *testing.T) {
	var gotPath, gotAuth, gotAnthropicKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotAnthropicKey = r.Header.Get("x-api-key")
		if strings.HasSuffix(r.URL.Path, "/messages") {
			_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]string{{"type": "text", "text": "anthropic summary"}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "openai summary"}}}})
	}))
	defer srv.Close()

	oa := New(nil, Config{Provider: ProviderOpenAI, APIKey: "sk-test", BaseURL: srv.URL})
	out, err := oa.callOpenAIRaw(context.Background(), "sys", "user")
	if err != nil || out != "openai summary" {
		t.Fatalf("openai raw = %q, %v", out, err)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test" {
		t.Errorf("openai request path=%q auth=%q", gotPath, gotAuth)
	}

	an := New(nil, Config{Provider: ProviderAnthropic, APIKey: "ak-test", BaseURL: srv.URL})
	out, err = an.callAnthropicRaw(context.Background(), "sys", "user")
	if err != nil || out != "anthropic summary" {
		t.Fatalf("anthropic raw = %q, %v", out, err)
	}
	if gotPath != "/v1/messages" || gotAnthropicKey != "ak-test" {
		t.Errorf("anthropic request path=%q key=%q", gotPath, gotAnthropicKey)
	}
}
