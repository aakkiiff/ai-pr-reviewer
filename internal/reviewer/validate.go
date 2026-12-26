package reviewer

import (
	"fmt"
	"log"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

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
		case hasTraversal(finding.File):
			reason = "path traversal"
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
		case utf8.RuneCountInString(finding.Title) > ollama.MaxTitleLength:
			reason = fmt.Sprintf("title longer than %d characters", ollama.MaxTitleLength)
		case utf8.RuneCountInString(finding.Description) > ollama.MaxTextLength:
			reason = fmt.Sprintf("description longer than %d characters", ollama.MaxTextLength)
		case utf8.RuneCountInString(finding.Suggestion) > ollama.MaxTextLength:
			reason = fmt.Sprintf("suggestion longer than %d characters", ollama.MaxTextLength)
		default:
			// Models often restate one issue under several titles, so keep only
			// the first finding per line and category.
			key = fmt.Sprintf("%d:%s", finding.Line, finding.Category)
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

// hasTraversal reports whether p contains a ".." segment. GitHub never uses
// one in PR filenames, so such a path must not be cleaned into a valid one.
func hasTraversal(p string) bool {
	return slices.Contains(strings.Split(strings.ReplaceAll(p, `\`, "/"), "/"), "..")
}

var severityRank = map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}

// LimitFindings keeps at most ollama.MaxFindingsPerFile findings, preferring
// the most severe, and logs how many were dropped so nothing is lost silently.
func LimitFindings(filename string, findings []ollama.Finding) []ollama.Finding {
	if len(findings) <= ollama.MaxFindingsPerFile {
		return findings
	}

	sorted := slices.Clone(findings)
	slices.SortStableFunc(sorted, func(a, b ollama.Finding) int {
		return severityRank[a.Severity] - severityRank[b.Severity]
	})

	log.Printf(
		"Dropped %d of %d findings for %s: limit is %d per file",
		len(sorted)-ollama.MaxFindingsPerFile,
		len(sorted),
		filename,
		ollama.MaxFindingsPerFile,
	)
	return sorted[:ollama.MaxFindingsPerFile]
}
