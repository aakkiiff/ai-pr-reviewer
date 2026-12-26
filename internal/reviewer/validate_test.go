package reviewer

import (
	"bytes"
	"io"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/aakkiiff/ai-pr-reviewer/internal/ollama"
)

func TestValidateFindings(t *testing.T) {
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })

	// Line 11 is unchanged context; line 12 is added.
	addedLines := ParseAddedLines("@@ -10,2 +10,3 @@\n context\n unchanged\n+added")

	valid := ollama.Finding{
		File: "app.go", Line: 12, Severity: "high", Category: "bug",
		Title: "Issue", Description: "Details",
	}
	with := func(change func(*ollama.Finding)) ollama.Finding {
		f := valid
		change(&f)
		return f
	}

	tests := []struct {
		name     string
		findings []ollama.Finding
		want     []ollama.Finding
	}{
		{"finding on an added line", []ollama.Finding{valid}, []ollama.Finding{valid}},
		{"finding on an unchanged line", []ollama.Finding{with(func(f *ollama.Finding) { f.Line = 11 })}, nil},
		{"wrong file path", []ollama.Finding{with(func(f *ollama.Finding) { f.File = "other.go" })}, nil},
		{"invalid severity", []ollama.Finding{with(func(f *ollama.Finding) { f.Severity = "urgent" })}, nil},
		{"empty description", []ollama.Finding{with(func(f *ollama.Finding) { f.Description = " " })}, nil},
		{"duplicate finding", []ollama.Finding{valid, valid}, []ollama.Finding{valid}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateFindings("app.go", tt.findings, addedLines)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("ValidateFindings() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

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
