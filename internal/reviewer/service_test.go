package reviewer

import (
	"bytes"
	"context"
	"encoding/json"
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
	valid := ollama.Finding{
		File: "app.go", Line: 1, Severity: "high", Category: "bug",
		Title: "Valid finding", Description: "A specific issue.",
	}
	invalid := valid
	invalid.Line = 2
	response, err := json.Marshal(ollama.ReviewResult{
		Summary: "Reviewed app.go", Findings: []ollama.Finding{valid, invalid, valid},
	})
	if err != nil {
		t.Fatal(err)
	}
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
		if err := json.NewEncoder(w).Encode(ollama.ChatResponse{
			Message: ollama.Message{Content: string(response)},
		}); err != nil {
			t.Errorf("write Ollama response: %v", err)
		}
	}))
	defer server.Close()

	ai := ollama.NewClient("test-model")
	ai.BaseURL = server.URL
	var out bytes.Buffer
	service := NewService(nil, ai)
	err = service.reviewFiles(context.Background(), &out, []github.ChangedFile{
		{Filename: "go.sum", Patch: patch},
		{Filename: "image.png"},
		{Filename: "app.go", Patch: patch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("Ollama requests = %d, want 1", n)
	}
	_, reviewJSON, found := strings.Cut(out.String(), "AI review:\n")
	if !strings.Contains(out.String(), "1: new\n") || !found {
		t.Errorf("unexpected review output: %s", &out)
	}
	var result ollama.ReviewResult
	if err := json.Unmarshal([]byte(reviewJSON), &result); err != nil {
		t.Fatal(err)
	}
	if result.Summary != "Reviewed app.go" ||
		len(result.Findings) != 1 || result.Findings[0] != valid {
		t.Errorf("unexpected review result: %+v", result)
	}
}
