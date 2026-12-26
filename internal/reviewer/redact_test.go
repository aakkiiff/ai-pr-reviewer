package reviewer

import (
	"slices"
	"strings"
	"testing"
)

func TestRedactSecrets(t *testing.T) {
	secrets := []string{
		"ghp_" + strings.Repeat("a", 36),
		"AKIAABCDEFGHIJKLMNOP",
		"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		"hunter2hunter2",
		"MIIEvQIBADANBgkqhkiG9w0BAQEFAASC",
		"s3cr3tPass",
	}
	patch := strings.Join([]string{
		"@@ -1,2 +1,12 @@",
		" package config",
		`+const token = "` + secrets[0] + `"`,
		"+export AWS_ACCESS_KEY_ID=" + secrets[1],
		"+AWS_SECRET_ACCESS_KEY: " + secrets[2],
		`+DATABASE_PASSWORD = '` + secrets[3] + `'`,
		`+SSH_PRIVATE_KEY = "-----BEGIN OPENSSH PRIVATE KEY-----`,
		"+" + secrets[4],
		`+-----END OPENSSH PRIVATE KEY-----"`,
		`+dsn := "postgres://app:` + secrets[5] + `@db:5432/app"`,
		`+token := os.Getenv("GITHUB_TOKEN")`,
		`+password: ${{ secrets.DB_PASSWORD }}`,
		" func main() {}",
	}, "\n")

	got, count := RedactSecrets(patch)

	for _, secret := range secrets {
		if strings.Contains(got, secret) {
			t.Errorf("secret %q was not redacted:\n%s", secret, got)
		}
	}
	if count != len(secrets) {
		t.Errorf("count = %d, want %d:\n%s", count, len(secrets), got)
	}
	for _, kept := range []string{`os.Getenv("GITHUB_TOKEN")`, "${{ secrets.DB_PASSWORD }}"} {
		if !strings.Contains(got, kept) {
			t.Errorf("non-secret %q was changed:\n%s", kept, got)
		}
	}
	if strings.Count(got, "\n") != strings.Count(patch, "\n") {
		t.Errorf("redaction changed the number of lines")
	}
	if !slices.EqualFunc(ParseAddedLines(got), ParseAddedLines(patch), func(a, b AddedLine) bool {
		return a.LineNumber == b.LineNumber
	}) {
		t.Errorf("redaction moved added lines")
	}
}
