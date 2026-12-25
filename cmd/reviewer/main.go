package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
	"github.com/aakkiiff/ai-pr-reviewer/internal/reviewer"
)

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

	files, err := client.GetPullRequestFiles(
		parts[0],
		parts[1],
		prNumber,
	)
	if err != nil {
		log.Fatal(err)
	}

	var ai *ollama.Client
	if model := strings.TrimSpace(os.Getenv("OLLAMA_MODEL")); model != "" {
		ai = ollama.NewClient(model)
	} else {
		log.Print("OLLAMA_MODEL is not set; skipping AI review")
	}
	if err := reviewFiles(context.Background(), os.Stdout, files, ai); err != nil {
		log.Fatal(err)
	}
}

func reviewFiles(ctx context.Context, out io.Writer, files []github.ChangedFile, ai *ollama.Client) error {
	fmt.Fprintf(out, "Found %d changed files\n", len(files))

	for _, file := range files {
		if !reviewer.ShouldReview(file.Filename) {
			continue
		}

		fmt.Fprintln(out, "-------------------------")
		fmt.Fprintln(out, "File:", file.Filename)
		fmt.Fprintln(out, "Status:", file.Status)
		fmt.Fprintln(out, "Additions:", file.Additions)
		fmt.Fprintln(out, "Deletions:", file.Deletions)

		added := reviewer.ParseAddedLines(file.Patch)
		if len(added) > 0 {
			fmt.Fprintln(out, "Added lines:")
			for _, line := range added {
				fmt.Fprintf(out, "%d: %s\n", line.LineNumber, line.Content)
			}
		}

		if ai == nil || file.Patch == "" {
			continue
		}

		result, err := ai.Review(ctx, file.Filename, file.Patch)
		if err != nil {
			return fmt.Errorf("review %q: %w", file.Filename, err)
		}
		fmt.Fprintln(out, "AI review:")
		if err := json.NewEncoder(out).Encode(result); err != nil {
			return fmt.Errorf("write review for %q: %w", file.Filename, err)
		}
	}
	return nil
}
