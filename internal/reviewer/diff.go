package reviewer

import (
	"log"
	"strconv"
	"strings"
)

type AddedLine struct {
	LineNumber int
	Content    string
}

func ParseAddedLines(patch string) []AddedLine {
	var added []AddedLine

	var newLine int

	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			newLine = 0
			parts := strings.Fields(line)
			if len(parts) < 4 || parts[3] != "@@" || !strings.HasPrefix(parts[2], "+") {
				log.Printf("Invalid diff hunk header: %q", line)
				continue
			}
			start, _, _ := strings.Cut(strings.TrimPrefix(parts[2], "+"), ",")
			number, err := strconv.Atoi(start)
			if err != nil || number < 0 {
				log.Printf("Invalid new-file line number in diff hunk header: %q", line)
				continue
			}
			newLine = number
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
