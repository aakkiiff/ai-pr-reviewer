package reviewer

import (
	"fmt"
	"log"
	"strconv"
	"strings"
)

type AddedLine struct {
	LineNumber int
	Content    string
}

// hunkStart returns the first new-file line number from a "@@ -a,b +c,d @@"
// header, or false if the header is malformed.
func hunkStart(header string) (int, bool) {
	parts := strings.Fields(header)
	if len(parts) < 4 || parts[3] != "@@" || !strings.HasPrefix(parts[2], "+") {
		log.Printf("Invalid diff hunk header: %q", header)
		return 0, false
	}
	start, _, _ := strings.Cut(strings.TrimPrefix(parts[2], "+"), ",")
	number, err := strconv.Atoi(start)
	if err != nil || number < 0 {
		log.Printf("Invalid new-file line number in diff hunk header: %q", header)
		return 0, false
	}
	return number, true
}

func ParseAddedLines(patch string) []AddedLine {
	var added []AddedLine

	var newLine int

	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			newLine, _ = hunkStart(line)
			continue
		}

		if newLine == 0 || line == "" {
			continue
		}

		switch line[0] {
		case '+':
			added = append(added, AddedLine{
				LineNumber: newLine,
				Content:    line[1:],
			})
			newLine++
		case ' ':
			newLine++
		}
	}

	return added
}

// NumberPatchLines prefixes each added and context line with its new-file line
// number, so the model can copy line numbers instead of counting them. Removed
// lines get a blank prefix because they have no new-file line.
func NumberPatchLines(patch string) string {
	lines := strings.Split(patch, "\n")
	var newLine int

	for i, line := range lines {
		if strings.HasPrefix(line, "@@ ") {
			newLine, _ = hunkStart(line)
			continue
		}
		if newLine == 0 || line == "" {
			continue
		}

		switch line[0] {
		case '+', ' ':
			lines[i] = fmt.Sprintf("%5d %s", newLine, line)
			newLine++
		default:
			lines[i] = "      " + line
		}
	}

	return strings.Join(lines, "\n")
}
