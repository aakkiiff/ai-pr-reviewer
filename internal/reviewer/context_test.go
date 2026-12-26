package reviewer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func requireRipgrep(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep (rg) is not installed")
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRetrieveContextFindsDefinitionCallersAndTests(t *testing.T) {
	requireRipgrep(t)
	repo := t.TempDir()
	writeFile(t, repo, "store/order.go", "package store\n\nfunc saveOrder(userID string) error {\n\treturn nil\n}\n")
	writeFile(t, repo, "api/handler.go", "package api\n\nfunc Handle() { saveOrder(\"u1\") }\n")
	writeFile(t, repo, "store/order_test.go", "package store\n\nfunc TestSaveOrder(t *testing.T) { saveOrder(\"u1\") }\n")
	writeFile(t, repo, "notes.md", "saveOrder is documented here\n")
	writeFile(t, repo, "store/later.go", "package store\n\nfunc saveOrderLater() {}\n")

	got, err := RetrieveContext(context.Background(), repo, "saveOrder")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"store/order.go:3:func saveOrder(userID string) error {",
		"api/handler.go:3:func Handle() { saveOrder(\"u1\") }",
		"store/order_test.go:3:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("context missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "notes.md") || strings.Contains(got, "later.go") || strings.Contains(got, repo) {
		t.Errorf("context should hold only whole-word matches with relative Go paths:\n%s", got)
	}
}

func TestRetrieveContextTreatsSymbolAsLiteral(t *testing.T) {
	requireRipgrep(t)
	repo := t.TempDir()
	writeFile(t, repo, "a.go", "package a\n\nfunc saveOrder() {}\n")

	// A regex or shell would expand these; a fixed-string search must not.
	for _, symbol := range []string{"save.*", "$(touch pwned)", "-e"} {
		got, err := RetrieveContext(context.Background(), repo, symbol)
		if err != nil || got != "" {
			t.Errorf("RetrieveContext(%q) = %q, %v; want no matches", symbol, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, "pwned")); err == nil {
		t.Error("symbol was executed by a shell")
	}

	if _, err := RetrieveContext(context.Background(), repo, "  "); err == nil {
		t.Error("RetrieveContext accepted an empty symbol")
	}
}

func TestExtractSymbols(t *testing.T) {
	patch := strings.Join([]string{
		"@@ -1,3 +1,8 @@",
		" func unchanged() { ignoredCall() }",
		"+func CreateOrder(userID string) error {",
		"+\t// commentCall() should be skipped",
		"+\tif len(userID) == 0 { return fmt.Errorf(\"empty\") }",
		"+\titems := make([]string, 0)",
		"+\treturn s.saveOrder(userID, string(items[0]))",
		"-\treturn oldCall(userID)",
		"+}",
	}, "\n")

	got := ExtractSymbols(patch)
	want := []string{"CreateOrder", "saveOrder"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ExtractSymbols() = %v, want %v", got, want)
	}
}

func TestBuildRepositoryContextRespectsBudget(t *testing.T) {
	requireRipgrep(t)
	repo := t.TempDir()
	// Many files that each mention the symbol produce far more than the budget.
	line := "func useSaveOrder() { saveOrder(\"" + strings.Repeat("x", 200) + "\") }\n"
	for i := range 200 {
		writeFile(t, repo, filepath.Join("pkg", string(rune('a'+i%26))+strings.Repeat("z", i/26)+".go"), "package pkg\n\n"+line)
	}

	got, err := BuildRepositoryContext(context.Background(), repo, "+\treturn saveOrder(id)")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "### Matches for saveOrder\n") || !strings.Contains(got, "[... truncated]") {
		t.Errorf("context = %q", got[:min(len(got), 200)])
	}
	if len(got) > maxSymbolContextBytes+100 {
		t.Errorf("context is %d bytes, want about %d", len(got), maxSymbolContextBytes)
	}
}
