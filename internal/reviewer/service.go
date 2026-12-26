package reviewer

import (
	"context"
	"fmt"
	"io"
	"log"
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
	return s.reviewPR(ctx, os.Stdout, owner, repo, prNumber)
}

func (s *Service) reviewPR(
	ctx context.Context,
	out io.Writer,
	owner string,
	repo string,
	prNumber int,
) error {

	// Capture the head before reading the diff so comment line numbers match it.
	pr, err := s.GitHub.GetPullRequest(ctx, owner, repo, prNumber)
	if err != nil {
		return fmt.Errorf("get PR: %w", err)
	}

	files, err := s.GitHub.GetPullRequestFiles(
		owner,
		repo,
		prNumber,
	)
	if err != nil {
		return fmt.Errorf("fetch PR files: %w", err)
	}

	findings, err := s.reviewFiles(ctx, out, files)
	if err != nil {
		return err
	}

	if err := s.PublishFindings(ctx, owner, repo, prNumber, pr.Head.SHA, findings); err != nil {
		return fmt.Errorf("publish findings: %w", err)
	}
	return nil
}

func (s *Service) reviewFiles(
	ctx context.Context,
	out io.Writer,
	files []github.ChangedFile,
) ([]ollama.Finding, error) {
	fmt.Fprintf(out, "Found %d changed files\n", len(files))

	var all []ollama.Finding
	var reviewed, failed int
	var lastErr error

	for _, file := range files {
		if !ShouldReview(file.Filename) {
			continue
		}

		if file.Patch == "" {
			continue
		}

		addedLines := ParseAddedLines(file.Patch)

		reviewed++
		result, err := s.Ollama.Review(ctx, file.Filename, file.Patch)
		if err != nil {
			// One bad model response should not block the review of other files.
			failed++
			lastErr = fmt.Errorf("review %s: %w", file.Filename, err)
			log.Printf("Skipping file: %v", lastErr)
			continue
		}

		// Never trust raw model output.
		findings := ValidateFindings(file.Filename, result.Findings, addedLines)
		findings = LimitFindings(file.Filename, findings)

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
		all = append(all, findings...)
	}

	if reviewed > 0 && failed == reviewed {
		return nil, fmt.Errorf("all %d file reviews failed; last error: %w", failed, lastErr)
	}
	if failed > 0 {
		log.Printf("Could not review %d of %d files; see the skipped files above", failed, reviewed)
	}

	return all, nil
}

// PublishFindings posts validated findings as one review on commitID, the head
// the diff was read from. It skips publishing if the PR head has moved since,
// because the line numbers may no longer match; the new commit gets its own run.
func (s *Service) PublishFindings(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
	commitID string,
	findings []ollama.Finding,
) error {

	if len(findings) == 0 {
		return nil
	}

	pr, err := s.GitHub.GetPullRequest(ctx, owner, repo, prNumber)
	if err != nil {
		return err
	}
	if pr.Head.SHA != commitID {
		log.Printf(
			"Skipping review: PR head moved from %s to %s during review",
			commitID,
			pr.Head.SHA,
		)
		return nil
	}

	review := github.CreateReviewRequest{
		CommitID: commitID,
		Event:    "COMMENT",
		Body:     "AI code review completed.",
		Comments: ToGitHubComments(findings),
	}

	return s.GitHub.CreateReview(ctx, owner, repo, prNumber, review)
}
