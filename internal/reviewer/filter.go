
package reviewer

import (
	"path/filepath"
	"strings"
)

func ShouldReview(filename string) bool {
	name := filepath.Base(filename)

	skipFiles := []string{
		"go.sum",
		"package-lock.json",
		"yarn.lock",
		"pnpm-lock.yaml",
	}

	for _, file := range skipFiles {
		if name == file {
			return false
		}
	}

	skipDirs := []string{
		"vendor/",
		"node_modules/",
		"dist/",
		"build/",
	}

	normalized := filepath.ToSlash(filename)

	for _, dir := range skipDirs {
		if strings.Contains(normalized, dir) {
			return false
		}
	}

	if strings.HasSuffix(name, ".min.js") {
		return false
	}

	return true
}
