package reviewer

import (
	"fmt"
	"strings"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

// ToGitHubComments expects findings that already passed ValidateFindings.
func ToGitHubComments(findings []ollama.Finding) []github.ReviewComment {
	comments := make([]github.ReviewComment, 0, len(findings))

	for _, f := range findings {
		body := fmt.Sprintf(
			"**[%s] %s**\n\n%s",
			strings.ToUpper(f.Severity),
			f.Title,
			f.Description,
		)
		if suggestion := strings.TrimSpace(f.Suggestion); suggestion != "" {
			body += "\n\n**Suggestion:** " + suggestion
		}

		comments = append(comments, github.ReviewComment{
			Path: f.File,
			Line: f.Line,
			Side: "RIGHT",
			Body: body,
		})
	}

	return comments
}
