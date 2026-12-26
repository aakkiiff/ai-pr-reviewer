package reviewer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

const (
	maxContextSymbols     = 5
	maxSymbolContextBytes = 4000
	maxContextBytes       = 12000
)

// callName matches identifiers in call position, e.g. saveOrder( or s.Save(,
// capturing the optional qualifier before the dot.
var callName = regexp.MustCompile(`(?:([A-Za-z_][A-Za-z0-9_]*)\.)?([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// Calls on these standard library packages are defined outside the
// repository, so searching for them only returns noise.
var stdlibPackages = map[string]bool{
	"atomic": true, "bufio": true, "bytes": true, "context": true,
	"errors": true, "exec": true, "filepath": true, "fmt": true, "http": true,
	"io": true, "json": true, "log": true, "maps": true, "math": true,
	"os": true, "path": true, "reflect": true, "regexp": true, "slices": true,
	"sort": true, "strconv": true, "strings": true, "sync": true,
	"testing": true, "time": true, "url": true, "utf8": true,
}

// Go keywords, builtins and basic types appear in call position but have no
// useful definition in the repository.
var ignoredSymbols = map[string]bool{
	"func": true, "if": true, "for": true, "switch": true, "return": true,
	"go": true, "defer": true, "select": true, "range": true, "case": true,
	"map": true, "chan": true, "struct": true, "interface": true, "type": true,
	"append": true, "cap": true, "clear": true, "close": true, "complex": true,
	"copy": true, "delete": true, "imag": true, "len": true, "make": true,
	"max": true, "min": true, "new": true, "panic": true, "print": true,
	"println": true, "real": true, "recover": true,
	"bool": true, "byte": true, "error": true, "rune": true, "string": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"uintptr": true, "float32": true, "float64": true, "any": true,
}

// RetrieveContext searches Go files under repoRoot for symbol as a whole word
// and returns the matches with surrounding lines. It returns "" when nothing matches.
func RetrieveContext(
	ctx context.Context,
	repoRoot string,
	symbol string,
) (string, error) {

	if strings.TrimSpace(symbol) == "" {
		return "", fmt.Errorf("symbol cannot be empty")
	}

	// Arguments go straight to rg, never through a shell, so the symbol cannot
	// inject commands.
	cmd := exec.CommandContext(
		ctx,
		"rg",
		"--no-config",
		"--color", "never",
		"--line-number",
		"--context", "3",
		"--fixed-strings",
		"--word-regexp",
		"--max-count", "5",
		"--max-columns", "300",
		"--glob", "*.go",
		"--",
		symbol,
		".",
	)
	// Running inside repoRoot keeps paths relative, so the prompt does not
	// leak the runner's directory layout.
	cmd.Dir = repoRoot

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		// ripgrep exit code 1 means no matches.
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "", nil
		}

		return "", fmt.Errorf(
			"repository search failed: %w: %s",
			err,
			strings.TrimSpace(stderr.String()),
		)
	}

	return string(output), nil
}

// ExtractSymbols returns up to maxContextSymbols names called or declared on
// the patch's added lines, in order of first appearance. This is a heuristic;
// a Go AST would be more precise.
func ExtractSymbols(patch string) []string {
	var symbols []string
	seen := make(map[string]bool)

	for _, line := range strings.Split(patch, "\n") {
		if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
			continue
		}
		code := strings.TrimSpace(line[1:])
		if strings.HasPrefix(code, "//") {
			continue
		}

		for _, match := range callName.FindAllStringSubmatch(code, -1) {
			qualifier, name := match[1], match[2]
			if stdlibPackages[qualifier] || len(name) < 3 || ignoredSymbols[name] || seen[name] {
				continue
			}
			seen[name] = true
			symbols = append(symbols, name)
			if len(symbols) == maxContextSymbols {
				return symbols
			}
		}
	}
	return symbols
}

// BuildRepositoryContext retrieves snippets for the symbols in a patch,
// within an overall size budget. Search errors for one symbol do not stop the
// others; the last error is returned alongside any context found.
func BuildRepositoryContext(
	ctx context.Context,
	repoRoot string,
	patch string,
) (string, error) {
	var out strings.Builder
	var lastErr error

	for _, symbol := range ExtractSymbols(patch) {
		snippet, err := RetrieveContext(ctx, repoRoot, symbol)
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return "", err
			}
			lastErr = err
			continue
		}
		if snippet == "" {
			continue
		}

		section := fmt.Sprintf(
			"### Matches for %s\n%s\n",
			symbol,
			truncateLines(snippet, maxSymbolContextBytes),
		)
		remaining := maxContextBytes - out.Len()
		if remaining <= 0 {
			break
		}
		out.WriteString(truncateLines(section, remaining))
	}

	return out.String(), lastErr
}

// truncateLines cuts s to at most limit bytes, ending on a whole line.
func truncateLines(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := strings.LastIndex(s[:limit], "\n")
	if cut < 0 {
		return ""
	}
	return s[:cut+1] + "[... truncated]\n"
}
