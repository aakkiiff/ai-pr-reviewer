package reviewer

import (
	"bytes"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

func TestValidateFindingsNormalizesPathsAndLogsRejections(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	base := ollama.Finding{
		File: "./cmd/main.go", Line: 2, Severity: "high", Category: "bug",
		Title: "Issue", Description: "Details",
	}
	backslash := base
	backslash.File = `cmd\main.go`
	otherFile := base
	otherFile.File = "other.go"
	unchangedLine := base
	unchangedLine.Line = 9

	got := ValidateFindings(
		"cmd/main.go",
		[]ollama.Finding{base, backslash, otherFile, unchangedLine},
		[]AddedLine{{LineNumber: 2}},
	)

	want := base
	want.File = "cmd/main.go"
	if !slices.Equal(got, []ollama.Finding{want}) {
		t.Fatalf("ValidateFindings() = %#v, want %#v", got, []ollama.Finding{want})
	}

	for _, msg := range []string{
		`Rejected finding: file=cmd\main.go line=2 reason=duplicate finding`,
		"Rejected finding: file=other.go line=2 reason=file does not match reviewed file cmd/main.go",
		"Rejected finding: file=./cmd/main.go line=9 reason=line was not added in this change",
	} {
		if !strings.Contains(logs.String(), msg) {
			t.Errorf("logs missing %q:\n%s", msg, &logs)
		}
	}
}
