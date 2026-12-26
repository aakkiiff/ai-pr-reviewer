package reviewer

import (
	"fmt"
	"log"
	"path"
	"strings"

	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

func ValidateFindings(
	filename string,
	findings []ollama.Finding,
	addedLines []AddedLine,
) []ollama.Finding {

	validLines := make(map[int]bool)

	for _, line := range addedLines {
		validLines[line.LineNumber] = true
	}

	validSeverities := map[string]bool{
		"critical": true,
		"high":     true,
		"medium":   true,
		"low":      true,
	}

	validCategories := map[string]bool{
		"bug":         true,
		"security":    true,
		"performance": true,
		"reliability": true,
	}

	valid := make([]ollama.Finding, 0, len(findings))

	seen := make(map[string]bool)

	reviewedFile := normalizePath(filename)

	for _, finding := range findings {
		reason := ""
		key := ""

		switch {
		case normalizePath(finding.File) != reviewedFile:
			reason = "file does not match reviewed file " + filename
		case !validLines[finding.Line]:
			reason = "line was not added in this change"
		case !validSeverities[finding.Severity]:
			reason = fmt.Sprintf("invalid severity %q", finding.Severity)
		case !validCategories[finding.Category]:
			reason = fmt.Sprintf("invalid category %q", finding.Category)
		case strings.TrimSpace(finding.Title) == "":
			reason = "empty title"
		case strings.TrimSpace(finding.Description) == "":
			reason = "empty description"
		default:
			key = fmt.Sprintf("%s:%d:%s", reviewedFile, finding.Line, finding.Title)
			if seen[key] {
				reason = "duplicate finding"
			}
		}

		if reason != "" {
			log.Printf(
				"Rejected finding: file=%s line=%d reason=%s",
				finding.File,
				finding.Line,
				reason,
			)
			continue
		}

		seen[key] = true
		finding.File = filename
		valid = append(valid, finding)
	}

	return valid
}

// normalizePath makes model-reported paths comparable to GitHub's
// repository-relative paths, e.g. "./main.go" and "main.go".
func normalizePath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	if p == "" {
		return ""
	}
	return strings.TrimPrefix(path.Clean(p), "/")
}
