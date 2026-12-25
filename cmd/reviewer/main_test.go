package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

func TestReviewFilesWithOllama(t *testing.T) {
	const patch = "@@ -1 +1 @@\n-old\n+new"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Errorf("unexpected Ollama request: %s %s", r.Method, r.URL.Path)
		}
		var request ollama.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode Ollama request: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if request.Model != "test-model" || len(request.Messages) != 2 ||
			!strings.Contains(request.Messages[1].Content, "app.go") ||
			!strings.Contains(request.Messages[1].Content, patch) {
			t.Errorf("unexpected Ollama payload: %+v", request)
		}
		fmt.Fprint(w, `{"message":{"content":"{\"summary\":\"Reviewed app.go\",\"findings\":[]}"}}`)
	}))
	defer server.Close()

	ai := ollama.NewClient("test-model")
	ai.BaseURL = server.URL
	var out bytes.Buffer
	err := reviewFiles(context.Background(), &out, []github.ChangedFile{
		{Filename: "go.sum", Patch: patch},
		{Filename: "image.png"},
		{Filename: "app.go", Patch: patch},
	}, ai)
	if err != nil {
		t.Fatal(err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("Ollama requests = %d, want 1", n)
	}
	if !strings.Contains(out.String(), "1: new\n") ||
		!strings.Contains(out.String(), "AI review:\n{\"summary\":\"Reviewed app.go\",\"findings\":[]}") {
		t.Errorf("unexpected review output: %s", &out)
	}
}
