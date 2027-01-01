package httpx

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverLocalAiTargetsParsesOpenAIAndOllamaAndSkipsErrors(t *testing.T) {
	magpie := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"paid/m1","free":false},{"id":"free/m2","free":true},{"id":"paid/m1","free":false}]}`))
	}))
	defer magpie.Close()

	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5:7b"},{"name":"llama3.2:3b"}]}`))
	}))
	defer ollama.Close()

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer broken.Close()

	found := discoverLocalAiTargets(t.Context(), []localAiTarget{
		{id: "magpie", name: "magpie 本机网关", baseURL: magpie.URL + "/v1", probeURLs: []string{magpie.URL + "/v1/models"}},
		{id: "ollama", name: "本地 Ollama", baseURL: ollama.URL + "/v1", probeURLs: []string{ollama.URL + "/api/tags"}, ollamaTags: true},
		{id: "broken", name: "坏端点", baseURL: broken.URL + "/v1", probeURLs: []string{broken.URL + "/v1/models"}},
		{id: "remote", name: "非回环", baseURL: "https://example.com/v1", probeURLs: []string{"https://example.com/v1/models"}},
	})
	if len(found) != 2 {
		t.Fatalf("expected 2 reachable loopback services, got %+v", found)
	}
	if found[0].ID != "magpie" || found[0].DefaultModel != "free/m2" || len(found[0].Models) != 2 || len(found[0].FreeModels) != 1 || found[0].RequiresKey {
		t.Fatalf("unexpected magpie result: %+v", found[0])
	}
	if found[1].ID != "ollama" || found[1].DefaultModel != "qwen2.5:7b" || len(found[1].Models) != 2 {
		t.Fatalf("unexpected ollama result: %+v", found[1])
	}
}

func TestParseLocalModelsKeepsFreeDefaultWithinCap(t *testing.T) {
	total := maxLocalModelIDs + 6
	body := `{"data":[`
	for i := 0; i < total; i++ {
		if i > 0 {
			body += ","
		}
		free := "false"
		if i == total-2 {
			free = "true"
		}
		body += fmt.Sprintf(`{"id":"m%03d","free":%s}`, i, free)
	}
	body += `]}`
	models, freeModels, ok := parseLocalModels([]byte(body), false)
	if !ok || len(freeModels) != 1 || len(models) != maxLocalModelIDs {
		t.Fatalf("unexpected cap parse: ok=%v models=%d free=%v", ok, len(models), freeModels)
	}
	if models[0] != freeModels[0] {
		t.Fatalf("expected free model promoted into capped models list: first=%q free=%q", models[0], freeModels[0])
	}
}

func TestListProviderModelsOpenAIAndFallbackAndAuthError(t *testing.T) {
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if seenAuth == "Bearer sk-bad-secret-123456" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"bad sk-bad-secret-123456"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"gpt-4o-mini","free":true}]}`))
	}))
	defer srv.Close()

	res, err := ListProviderModels(t.Context(), srv.URL, "sk-good-key-123456")
	if err != nil {
		t.Fatalf("expected /v1/models fallback to succeed: %v", err)
	}
	if seenAuth != "Bearer sk-good-key-123456" {
		t.Fatalf("unexpected Authorization header: %q", seenAuth)
	}
	if len(res.Models) != 2 || len(res.FreeModels) != 1 || !strings.HasSuffix(res.Endpoint, "/v1/models") {
		t.Fatalf("unexpected result: %+v", res)
	}

	_, err = ListProviderModels(t.Context(), srv.URL+"/v1", "sk-bad-secret-123456")
	if err == nil || strings.Contains(err.Error(), "sk-bad-secret-123456") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected redacted 401 error, got: %v", err)
	}

	if _, err := ListProviderModels(t.Context(), "http://example.com/v1", "sk-test"); err == nil {
		t.Fatal("expected non-loopback http URL to be rejected")
	}
}
