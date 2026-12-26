package reviewer

import (
	"slices"
	"testing"
)

func TestParseAddedLines(t *testing.T) {
	patch := `--- a/example.txt
+++ b/example.txt
@@ -10,2 +12,3 @@
 unchanged
---removed
\ No newline at end of file
+++added
+
@@ -20 +23 @@
-old
+new`

	want := []AddedLine{
		{LineNumber: 13, Content: "++added"},
		{LineNumber: 14, Content: ""},
		{LineNumber: 23, Content: "new"},
	}
	if got := ParseAddedLines(patch); !slices.Equal(got, want) {
		t.Fatalf("ParseAddedLines() = %#v, want %#v", got, want)
	}
}

func TestParseAddedLinesWithoutAdditions(t *testing.T) {
	for name, patch := range map[string]string{
		"missing patch": "",
		"deleted file":  "@@ -1 +0,0 @@\n-removed",
		"invalid hunk":  "@@ -1 +invalid @@\n+ignored",
	} {
		t.Run(name, func(t *testing.T) {
			if got := ParseAddedLines(patch); len(got) != 0 {
				t.Fatalf("ParseAddedLines() = %#v, want no additions", got)
			}
		})
	}
}

func TestNumberPatchLines(t *testing.T) {
	patch := "@@ -10,3 +12,3 @@\n context\n-removed\n+added\n\\ No newline at end of file\n@@ -20 +30 @@\n+new"
	want := "@@ -10,3 +12,3 @@\n" +
		"   12  context\n" +
		"      -removed\n" +
		"   13 +added\n" +
		"      \\ No newline at end of file\n" +
		"@@ -20 +30 @@\n" +
		"   30 +new"
	if got := NumberPatchLines(patch); got != want {
		t.Fatalf("NumberPatchLines() =\n%s\nwant\n%s", got, want)
	}
}
