package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
	"github.com/aakkiiff/ai-pr-reviewer/internal/reviewer"
)

const defaultOllamaModel = "qwen3.6:27b"
 
 
 
func main() {
	token := os.Getenv("GITHUB_TOKEN")
	repository := os.Getenv("GITHUB_REPOSITORY")
	prNumberStr := os.Getenv("PR_NUMBER")

	if token == "" || repository == "" || prNumberStr == "" {
		log.Fatal("Missing required environment variables")
	}

	parts := strings.SplitN(repository, "/", 2)
	if len(parts) != 2 {
		log.Fatal("Invalid GITHUB_REPOSITORY")
	}

	prNumber, err := strconv.Atoi(prNumberStr)
	if err != nil {
		log.Fatal("Invalid PR_NUMBER:", err)
	}

	client := github.NewClient(token)

	model := strings.TrimSpace(os.Getenv("OLLAMA_MODEL"))
	if model == "" {
		model = defaultOllamaModel
	}

	service := reviewer.NewService(client, ollama.NewClient(model))
	// The workflow checks out the trusted base commit here; it is searched,
	// never executed, for context about symbols in each diff.
	service.RepoRoot = "."

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if err := service.ReviewPR(ctx, parts[0], parts[1], prNumber); err != nil {
		log.Fatal(err)
	}
}
