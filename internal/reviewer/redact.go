package reviewer

import (
	"regexp"
	"strings"
)

// RedactedSecret replaces credentials before a diff is sent to the model.
const RedactedSecret = "[REDACTED_SECRET]"

const secretName = `[A-Za-z0-9_.\-]*(?i:password|passwd|secret|token|api[_\-]?key|access[_\-]?key|private[_\-]?key|credential)[A-Za-z0-9_.\-]*`

var (
	// Private key bodies, up to the END marker or, if the diff is cut off, the
	// end of the patch.
	privateKeyBlock = regexp.MustCompile(`(?s)(-----BEGIN [A-Z ]*PRIVATE KEY-----)(.*?)(-----END [A-Z ]*PRIVATE KEY-----|\z)`)

	knownTokens = regexp.MustCompile(strings.Join([]string{
		`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`,          // AWS access key ID
		`\bgh[pousr]_[A-Za-z0-9]{36,}\b`,         // GitHub token
		`\bgithub_pat_[A-Za-z0-9_]{22,}\b`,       // GitHub fine-grained token
		`\bxox[abprs]-[A-Za-z0-9\-]{10,}\b`,      // Slack token
		`\bAIza[0-9A-Za-z_\-]{35}\b`,             // Google API key
		`\bsk-[A-Za-z0-9_\-]{20,}\b`,             // OpenAI-style key
		`\beyJ[\w\-]{10,}\.[\w\-]{10,}\.[\w\-]+`, // JWT
	}, "|"))

	// user:password@host in connection strings and URLs.
	urlPassword = regexp.MustCompile(`(://[^\s:/@"'\x60]+:)([^\s@/"'\x60]+)(@)`)

	// DATABASE_PASSWORD = "value", "apiKey": "value", const token = `value`.
	quotedAssignment = regexp.MustCompile(`(` + secretName + `["']?\s*(?::=|=|:)\s*)(["'\x60])([^"'\x60\n]{8,})(["'\x60])`)

	// Whole-line env, YAML, and properties style: export AWS_SECRET_ACCESS_KEY=value.
	// Values that look like code or interpolation (calls, ${...}, commas) are kept.
	plainAssignment = regexp.MustCompile(`(?m)^([+\- ]\s*(?:export\s+)?` + secretName + `\s*[=:]\s*)([^\s"'\x60(){}$,;]{8,})(\s*)$`)
)

// RedactSecrets removes likely credentials from a unified diff so they are
// never sent to the model. It keeps every line and its diff prefix, so line
// numbers parsed from the original patch still match. It returns the number
// of redactions, never the values.
func RedactSecrets(patch string) (string, int) {
	count := 0

	patch = privateKeyBlock.ReplaceAllStringFunc(patch, func(block string) string {
		m := privateKeyBlock.FindStringSubmatch(block)
		lines := strings.Split(m[2], "\n")
		for i, line := range lines {
			prefix := ""
			if i > 0 && line != "" && strings.ContainsRune("+- ", rune(line[0])) {
				prefix, line = line[:1], line[1:]
			}
			if strings.TrimSpace(line) != "" {
				lines[i] = prefix + RedactedSecret
			}
		}
		count++
		return m[1] + strings.Join(lines, "\n") + m[3]
	})

	patch = knownTokens.ReplaceAllStringFunc(patch, func(string) string {
		count++
		return RedactedSecret
	})

	for _, r := range []struct {
		re   *regexp.Regexp
		repl string
	}{
		{urlPassword, "${1}" + RedactedSecret + "${3}"},
		{quotedAssignment, "${1}${2}" + RedactedSecret + "${4}"},
		{plainAssignment, "${1}" + RedactedSecret + "${3}"},
	} {
		patch = r.re.ReplaceAllStringFunc(patch, func(match string) string {
			if strings.Contains(match, RedactedSecret) {
				return match
			}
			count++
			return r.re.ReplaceAllString(match, r.repl)
		})
	}

	return patch, count
}
