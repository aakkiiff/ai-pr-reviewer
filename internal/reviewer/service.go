package reviewer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

const (
	// GitHub tends to fail with 502s on reviews carrying many inline comments,
	// so findings are posted in batches.
	maxCommentsPerReview = 20
	publishAttempts      = 3
)

type Service struct {
	GitHub *github.Client
	Ollama *ollama.Client

	// RepoRoot is a checkout searched for context about symbols in each diff.
	// Empty disables retrieval.
	RepoRoot string

	// retryDelay is the base delay between publish attempts; it grows linearly.
	retryDelay time.Duration
}

func NewService(
	githubClient *github.Client,
	ollamaClient *ollama.Client,
) *Service {
	return &Service{
		GitHub:     githubClient,
		Ollama:     ollamaClient,
		retryDelay: 5 * time.Second,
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
		ctx,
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

		// Line numbers come from the original patch; redaction keeps every line.
		patch, redacted := RedactSecrets(file.Patch)
		if redacted > 0 {
			log.Printf("Redacted %d possible secrets in %s before review", redacted, file.Filename)
		}

		reviewed++
		result, err := s.Ollama.Review(
			ctx,
			file.Filename,
			NumberPatchLines(patch),
			s.repositoryContext(ctx, file.Filename, patch),
		)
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

// PublishFindings posts validated findings on commitID, the head the diff was
// read from, as one or more reviews of at most maxCommentsPerReview comments.
// It skips publishing if the PR head has moved since, because the line numbers
// may no longer match; the new commit gets its own run. Each review carries a
// hidden marker so retries and re-runs never post the same batch twice.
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

	existing, err := s.GitHub.ListReviews(ctx, owner, repo, prNumber)
	if err != nil {
		return err
	}

	batches := slices.Collect(slices.Chunk(ToGitHubComments(findings), maxCommentsPerReview))
	for i, comments := range batches {
		marker := reviewMarker(commitID, i+1, len(batches))
		if hasReview(existing, commitID, marker) {
			log.Printf("Skipping review %d of %d: already posted on %s", i+1, len(batches), commitID)
			continue
		}

		body := "AI code review completed."
		if len(batches) > 1 {
			body = fmt.Sprintf("AI code review completed (part %d of %d).", i+1, len(batches))
		}
		review := github.CreateReviewRequest{
			CommitID: commitID,
			Event:    "COMMENT",
			Body:     body + "\n\n" + marker,
			Comments: comments,
		}
		if err := s.createReview(ctx, owner, repo, prNumber, review, marker); err != nil {
			return fmt.Errorf("review %d of %d: %w", i+1, len(batches), err)
		}
	}
	return nil
}

func (s *Service) createReview(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
	review github.CreateReviewRequest,
	marker string,
) error {
	for attempt := 1; ; attempt++ {
		err := s.GitHub.CreateReview(ctx, owner, repo, prNumber, review)
		if err == nil || attempt == publishAttempts || !retryable(ctx, err) {
			return err
		}
		log.Printf("Create review attempt %d of %d failed, retrying: %v", attempt, publishAttempts, err)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.retryDelay * time.Duration(attempt)):
		}

		// GitHub can return a 5xx after it has already created the review.
		reviews, listErr := s.GitHub.ListReviews(ctx, owner, repo, prNumber)
		if listErr == nil && hasReview(reviews, review.CommitID, marker) {
			log.Printf("Review was created despite the error; not posting it again")
			return nil
		}
	}
}

// retryable reports whether err is a GitHub server error or a network failure.
func retryable(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var statusErr *github.StatusError
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode >= 500
	}
	return true
}

func reviewMarker(commitID string, part, total int) string {
	return fmt.Sprintf("<!-- ai-pr-reviewer commit=%s part=%d/%d -->", commitID, part, total)
}

func hasReview(reviews []github.Review, commitID, marker string) bool {
	return slices.ContainsFunc(reviews, func(r github.Review) bool {
		return r.CommitID == commitID && strings.Contains(r.Body, marker)
	})
}

// repositoryContext returns retrieved snippets for a Go file's diff, or "" if
// retrieval is disabled or fails; the review goes ahead without context.
func (s *Service) repositoryContext(ctx context.Context, filename, patch string) string {
	if s.RepoRoot == "" || !strings.HasSuffix(filename, ".go") {
		return ""
	}

	repoContext, err := BuildRepositoryContext(ctx, s.RepoRoot, patch)
	if errors.Is(err, exec.ErrNotFound) {
		log.Printf("ripgrep (rg) is not installed; reviewing without repository context")
		s.RepoRoot = ""
		return ""
	}
	if err != nil {
		log.Printf("Repository context for %s is incomplete: %v", filename, err)
	}

	repoContext, redacted := RedactSecrets(repoContext)
	if redacted > 0 {
		log.Printf("Redacted %d possible secrets in repository context for %s", redacted, filename)
	}
	return repoContext
}
