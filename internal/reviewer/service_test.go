package reviewer

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

const testPatch = "@@ -1 +1 @@\n-old\n+new"

var validFinding = ollama.Finding{
	File: "app.go", Line: 1, Severity: "high", Category: "bug",
	Title: "Valid finding", Description: "A specific issue.", Suggestion: "Fix it.",
}

func newTestOllama(t *testing.T, requests *atomic.Int32) *ollama.Client {
	t.Helper()
	invalid := validFinding
	invalid.Line = 2
	response, err := json.Marshal(ollama.ReviewResult{
		Summary:  "Reviewed app.go",
		Findings: []ollama.Finding{validFinding, invalid, validFinding},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var request ollama.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode Ollama request: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/api/chat" || request.Model != "test-model" ||
			!strings.Contains(request.Messages[1].Content, NumberPatchLines(testPatch)) {
			t.Errorf("unexpected Ollama request %s: %+v", r.URL.Path, request)
		}
		if err := json.NewEncoder(w).Encode(ollama.ChatResponse{
			Message: ollama.Message{Content: string(response)},
		}); err != nil {
			t.Errorf("write Ollama response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client := ollama.NewClient("test-model")
	client.BaseURL = server.URL
	return client
}

// newTestGitHub serves the head SHAs in order, one per GetPullRequest call,
// and records submitted reviews. postStatuses, if set, are the HTTP statuses
// returned for successive review POSTs; the review is recorded either way, as
// GitHub may create a review and still return a 5xx.
func newTestGitHub(t *testing.T, heads []string, reviews *[]github.CreateReviewRequest, postStatuses ...int) *github.Client {
	t.Helper()
	var prCalls, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing auth on %s %s", r.Method, r.URL.Path)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/7":
			sha := heads[min(int(prCalls.Add(1))-1, len(heads)-1)]
			json.NewEncoder(w).Encode(map[string]any{"head": map[string]string{"sha": sha}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/7/files":
			json.NewEncoder(w).Encode([]github.ChangedFile{
				{Filename: "go.sum", Patch: testPatch},
				{Filename: "image.png"},
				{Filename: "app.go", Patch: testPatch},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/7/reviews":
			existing := []github.Review{}
			for _, review := range *reviews {
				existing = append(existing, github.Review{CommitID: review.CommitID, Body: review.Body})
			}
			json.NewEncoder(w).Encode(existing)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/pulls/7/reviews":
			var review github.CreateReviewRequest
			if err := json.NewDecoder(r.Body).Decode(&review); err != nil {
				t.Errorf("decode review: %v", err)
			}
			*reviews = append(*reviews, review)
			status := http.StatusOK
			if n := int(posts.Add(1)); n <= len(postStatuses) {
				status = postStatuses[n-1]
			}
			w.WriteHeader(status)
		default:
			t.Errorf("unexpected GitHub request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := github.NewClient("test-token")
	client.BaseURL = server.URL
	return client
}

func TestReviewPRPublishesValidatedFindings(t *testing.T) {
	silenceLogs(t)
	var ollamaRequests atomic.Int32
	var reviews []github.CreateReviewRequest
	service := NewService(
		newTestGitHub(t, []string{"sha1"}, &reviews),
		newTestOllama(t, &ollamaRequests),
	)

	var out bytes.Buffer
	if err := service.reviewPR(context.Background(), &out, "o", "r", 7); err != nil {
		t.Fatal(err)
	}

	if n := ollamaRequests.Load(); n != 1 {
		t.Errorf("Ollama requests = %d, want 1", n)
	}
	if want := "Found 3 changed files\n[high] app.go:1 - Valid finding\n"; out.String() != want {
		t.Errorf("output = %q, want %q", &out, want)
	}
	want := []github.CreateReviewRequest{{
		CommitID: "sha1",
		Event:    "COMMENT",
		Body:     "AI code review completed.\n\n<!-- ai-pr-reviewer commit=sha1 part=1/1 -->",
		Comments: []github.ReviewComment{{
			Path: "app.go",
			Line: 1,
			Side: "RIGHT",
			Body: "**[HIGH] Valid finding**\n\nA specific issue.\n\n**Suggestion:** Fix it.",
		}},
	}}
	if !slices.EqualFunc(reviews, want, func(a, b github.CreateReviewRequest) bool {
		return a.CommitID == b.CommitID && a.Event == b.Event && a.Body == b.Body &&
			slices.Equal(a.Comments, b.Comments)
	}) {
		t.Errorf("reviews = %+v, want %+v", reviews, want)
	}
}

func TestReviewPRSkipsPublishingWhenHeadMoves(t *testing.T) {
	silenceLogs(t)
	var ollamaRequests atomic.Int32
	var reviews []github.CreateReviewRequest
	service := NewService(
		newTestGitHub(t, []string{"sha1", "sha2"}, &reviews),
		newTestOllama(t, &ollamaRequests),
	)

	if err := service.reviewPR(context.Background(), io.Discard, "o", "r", 7); err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 0 {
		t.Errorf("published %d reviews after head moved, want 0", len(reviews))
	}
}

func silenceLogs(t *testing.T) {
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })
}

func TestReviewFilesSkipsFailedFiles(t *testing.T) {
	silenceLogs(t)
	response, err := json.Marshal(ollama.ReviewResult{Findings: []ollama.Finding{validFinding}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request ollama.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode Ollama request: %v", err)
		}
		if strings.Contains(request.Messages[1].Content, "bad.go") {
			http.Error(w, "model failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(ollama.ChatResponse{Message: ollama.Message{Content: string(response)}})
	}))
	t.Cleanup(server.Close)
	ai := ollama.NewClient("test-model")
	ai.BaseURL = server.URL
	service := NewService(nil, ai)

	bad := github.ChangedFile{Filename: "bad.go", Patch: testPatch}
	good := github.ChangedFile{Filename: "app.go", Patch: testPatch}

	findings, err := service.reviewFiles(context.Background(), io.Discard, []github.ChangedFile{bad, good})
	if err != nil {
		t.Fatalf("one failed file should not fail the review: %v", err)
	}
	if !slices.Equal(findings, []ollama.Finding{validFinding}) {
		t.Errorf("findings = %+v, want findings from app.go only", findings)
	}

	if _, err := service.reviewFiles(context.Background(), io.Discard, []github.ChangedFile{bad}); err == nil ||
		!strings.Contains(err.Error(), "all 1 file reviews failed") {
		t.Errorf("error when every file fails = %v", err)
	}
}

func TestReviewFilesNeverSendsSecretsToOllama(t *testing.T) {
	silenceLogs(t)
	secrets := []string{"AKIAABCDEFGHIJKLMNOP", "ghp_" + strings.Repeat("a", 36), "hunter2hunter2"}
	patch := "@@ -0,0 +1,3 @@\n" +
		"+awsKey := \"" + secrets[0] + "\"\n" +
		"+client := github.NewClient(\"" + secrets[1] + "\")\n" +
		"+DATABASE_PASSWORD=" + secrets[2]

	finding := validFinding
	finding.Line = 3
	response, err := json.Marshal(ollama.ReviewResult{Findings: []ollama.Finding{finding}})
	if err != nil {
		t.Fatal(err)
	}
	var prompt, userMessage string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		prompt = string(body)
		var request ollama.ChatRequest
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decode Ollama request: %v", err)
		} else {
			userMessage = request.Messages[1].Content
		}
		json.NewEncoder(w).Encode(ollama.ChatResponse{Message: ollama.Message{Content: string(response)}})
	}))
	t.Cleanup(server.Close)
	ai := ollama.NewClient("test-model")
	ai.BaseURL = server.URL

	findings, err := NewService(nil, ai).reviewFiles(
		context.Background(), io.Discard,
		[]github.ChangedFile{{Filename: "app.go", Patch: patch}},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if strings.Contains(prompt, secret) {
			t.Errorf("Ollama request contains secret %q", secret)
		}
	}
	if n := strings.Count(userMessage, RedactedSecret); n != len(secrets) {
		t.Errorf("redactions in Ollama request = %d, want %d", n, len(secrets))
	}
	// Redaction keeps lines, so a finding on the original line 3 is still valid.
	if len(findings) != 1 || findings[0].Line != 3 {
		t.Errorf("findings = %+v, want one on line 3", findings)
	}
}

func findingsOnLines(n int) []ollama.Finding {
	findings := make([]ollama.Finding, n)
	for i := range findings {
		findings[i] = validFinding
		findings[i].Line = i + 1
	}
	return findings
}

func TestPublishFindingsBatchesComments(t *testing.T) {
	silenceLogs(t)
	var reviews []github.CreateReviewRequest
	service := NewService(newTestGitHub(t, []string{"sha1"}, &reviews), nil)

	if err := service.PublishFindings(context.Background(), "o", "r", 7, "sha1", findingsOnLines(maxCommentsPerReview+5)); err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 2 || len(reviews[0].Comments) != maxCommentsPerReview || len(reviews[1].Comments) != 5 {
		t.Fatalf("got %d reviews, want 2 batches of %d and 5", len(reviews), maxCommentsPerReview)
	}
	if !strings.HasPrefix(reviews[1].Body, "AI code review completed (part 2 of 2).") {
		t.Errorf("second review body = %q", reviews[1].Body)
	}

	// A re-run for the same commit must not post the batches again.
	if err := service.PublishFindings(context.Background(), "o", "r", 7, "sha1", findingsOnLines(maxCommentsPerReview+5)); err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 2 {
		t.Errorf("re-run posted %d more reviews, want 0", len(reviews)-2)
	}
}

func TestPublishFindingsRetriesServerErrors(t *testing.T) {
	silenceLogs(t)
	var reviews []github.CreateReviewRequest
	client := newTestGitHub(t, []string{"sha1"}, &reviews, http.StatusBadGateway)
	service := NewService(client, nil)
	service.retryDelay = 0

	if err := service.PublishFindings(context.Background(), "o", "r", 7, "sha1", []ollama.Finding{validFinding}); err != nil {
		t.Fatalf("PublishFindings() error = %v, want the 502 handled", err)
	}
	// The fake records the review despite the 502, like GitHub can, so the
	// retry must find it instead of posting a duplicate.
	if len(reviews) != 1 {
		t.Errorf("posted %d reviews, want 1", len(reviews))
	}
}

func TestPublishFindingsGivesUpOnClientErrors(t *testing.T) {
	silenceLogs(t)
	var reviews []github.CreateReviewRequest
	client := newTestGitHub(t, []string{"sha1"}, &reviews, http.StatusUnprocessableEntity)
	service := NewService(client, nil)
	service.retryDelay = 0

	err := service.PublishFindings(context.Background(), "o", "r", 7, "sha1", []ollama.Finding{validFinding})
	if err == nil || !strings.Contains(err.Error(), "422") {
		t.Fatalf("PublishFindings() error = %v, want 422", err)
	}
	if len(reviews) != 1 {
		t.Errorf("POST attempts = %d, want 1 (no retry on 4xx)", len(reviews))
	}
}
