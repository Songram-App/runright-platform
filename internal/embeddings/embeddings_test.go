package embeddings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNew_ProviderSelection(t *testing.T) {
	tests := []struct {
		name         string
		cfg          Config
		wantProvider Provider
		wantModel    string
		wantDims     int
	}{
		{"api key only means hosted OpenAI", Config{APIKey: "sk"}, ProviderOpenAI, "text-embedding-3-small", 1536},
		{"url means Ollama", Config{BaseURL: "http://ollama:11434"}, ProviderOllama, "nomic-embed-text", 768},
		{"nothing set defaults to local Ollama", Config{}, ProviderOllama, "nomic-embed-text", 768},
		{"explicit provider wins over inference", Config{Provider: ProviderOpenAI, BaseURL: "http://compat:8000", APIKey: "sk"}, ProviderOpenAI, "text-embedding-3-small", 1536},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(nil, tt.cfg)
			if s.cfg.Provider != tt.wantProvider || s.cfg.Model != tt.wantModel || s.cfg.Dimensions != tt.wantDims {
				t.Errorf("got provider=%s model=%s dims=%d", s.cfg.Provider, s.cfg.Model, s.cfg.Dimensions)
			}
			if !s.IsConfigured() {
				t.Error("expected service to be configured")
			}
		})
	}
}

func TestEmbedOpenAI_HonoursBaseURL(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"embedding": []float32{0.1, 0.2}}}})
	}))
	defer srv.Close()

	s := New(nil, Config{Provider: ProviderOpenAI, APIKey: "sk-test", BaseURL: srv.URL})
	vec, err := s.GenerateEmbedding(context.Background(), "hello")
	if err != nil || len(vec) != 2 {
		t.Fatalf("embedding = %v, %v", vec, err)
	}
	if gotPath != "/v1/embeddings" || gotAuth != "Bearer sk-test" {
		t.Errorf("request path=%q auth=%q", gotPath, gotAuth)
	}
}
