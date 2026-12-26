package reviewer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

type Service struct {
	GitHub *github.Client
	Ollama *ollama.Client
}

func NewService(
	githubClient *github.Client,
	ollamaClient *ollama.Client,
) *Service {
	return &Service{
		GitHub: githubClient,
		Ollama: ollamaClient,
	}
}

func (s *Service) ReviewPR(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
) error {

	files, err := s.GitHub.GetPullRequestFiles(
		owner,
		repo,
		prNumber,
	)
	if err != nil {
		return fmt.Errorf("fetch PR files: %w", err)
	}
	return s.reviewFiles(ctx, os.Stdout, files)
}

func (s *Service) reviewFiles(ctx context.Context, out io.Writer, files []github.ChangedFile) error {
	fmt.Fprintf(out, "Found %d changed files\n", len(files))
	encoder := json.NewEncoder(out)

	for _, file := range files {
		if !ShouldReview(file.Filename) {
			continue
		}

		fmt.Fprintln(out, "-------------------------")
		fmt.Fprintln(out, "File:", file.Filename)
		fmt.Fprintln(out, "Status:", file.Status)
		fmt.Fprintln(out, "Additions:", file.Additions)
		fmt.Fprintln(out, "Deletions:", file.Deletions)

		added := ParseAddedLines(file.Patch)
		if len(added) > 0 {
			fmt.Fprintln(out, "Added lines:")
			for _, line := range added {
				fmt.Fprintf(out, "%d: %s\n", line.LineNumber, line.Content)
			}
		}

		if s.Ollama == nil || file.Patch == "" {
			continue
		}

		result, err := s.Ollama.Review(ctx, file.Filename, file.Patch)
		if err != nil {
			return fmt.Errorf("review %q: %w", file.Filename, err)
		}
		result.Findings = ValidateFindings(file.Filename, result.Findings, added)
		fmt.Fprintln(out, "AI review:")
		if err := encoder.Encode(result); err != nil {
			return fmt.Errorf("write review for %q: %w", file.Filename, err)
		}
	}

	return nil
}
