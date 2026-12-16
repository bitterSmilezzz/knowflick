package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/creds"
)

func TestMeetingChatBodyAndEndpoint(t *testing.T) {
	if got := completionEndpoint("https://api.deepseek.com/"); got != "https://api.deepseek.com/chat/completions" {
		t.Fatalf("endpoint: %q", got)
	}
	if got := completionEndpoint("https://x.example/v1/chat/completions"); got != "https://x.example/v1/chat/completions" {
		t.Fatalf("endpoint keep: %q", got)
	}
	body, err := meetingChatBody("", "sys", "usr")
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	var parsed struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("json: %v", err)
	}
	if parsed.Model != "deepseek-chat" || len(parsed.Messages) != 2 || parsed.Messages[0].Content != "sys" || parsed.Messages[1].Content != "usr" {
		t.Fatalf("parsed body: %+v", parsed)
	}
}

func TestMeetingCompleteFuncCallsConfiguredEndpoint(t *testing.T) {
	var sawAuth, sawPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		sawPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "决定周五上线") {
			t.Errorf("request body missing prompt: %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"## 纪要\n- 周五上线"}}]}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"baseURL":"`+server.URL+`","model":"m1"}`), 0o600); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	if err := creds.WriteAPIKey(dir, "sk-test"); err != nil {
		t.Fatalf("write key: %v", err)
	}
	complete := meetingCompleteFunc(dir)
	out, err := complete(context.Background(), "系统提示", "决定周五上线")
	if err != nil || out != "## 纪要\n- 周五上线" {
		t.Fatalf("complete result: %q %v", out, err)
	}
	if sawAuth != "Bearer sk-test" || sawPath != "/chat/completions" {
		t.Fatalf("request: auth=%q path=%q", sawAuth, sawPath)
	}
}
