package reviewer

import (
	"fmt"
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

	for _, finding := range findings {

		if finding.File != filename {
			continue
		}

		if !validLines[finding.Line] {
			continue
		}

		if !validSeverities[finding.Severity] {
			continue
		}

		if !validCategories[finding.Category] {
			continue
		}

		if strings.TrimSpace(finding.Title) == "" ||
			strings.TrimSpace(finding.Description) == "" {
			continue
		}

		key := fmt.Sprintf(
			"%s:%d:%s",
			finding.File,
			finding.Line,
			finding.Title,
		)

		if seen[key] {
			continue
		}

		seen[key] = true
		valid = append(valid, finding)
	}

	return valid
}
