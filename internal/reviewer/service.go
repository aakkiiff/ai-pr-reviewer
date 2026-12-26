package reviewer

import (
	"context"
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

	for _, file := range files {
		if !ShouldReview(file.Filename) {
			continue
		}

		if file.Patch == "" {
			continue
		}

		addedLines := ParseAddedLines(file.Patch)

		result, err := s.Ollama.Review(ctx, file.Filename, file.Patch)
		if err != nil {
			return fmt.Errorf("review %s: %w", file.Filename, err)
		}

		// Never trust raw model output.
		findings := ValidateFindings(file.Filename, result.Findings, addedLines)

		for _, finding := range findings {
			fmt.Fprintf(
				out,
				"[%s] %s:%d - %s\n",
				finding.Severity,
				finding.File,
				finding.Line,
				finding.Title,
			)
		}
	}

	return nil
}
