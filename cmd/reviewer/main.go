package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/aakkiiff/ai-pr-reviewer/internal/github"
	"github.com/aakkiiff/ai-pr-reviewer/internal/reviewer"
)

func main() {
	token := os.Getenv("GITHUB_TOKEN")
	repository := os.Getenv("GITHUB_REPOSITORY")
	prNumberStr := os.Getenv("PR_NUMBER")

	if token == "" || repository == "" || prNumberStr == "" {
		log.Fatal("Missing required environment variables")
	}

	parts := strings.SplitN(repository, "/", 2)
	if len(parts) != 2 {
		log.Fatal("Invalid GITHUB_REPOSITORY")
	}

	prNumber, err := strconv.Atoi(prNumberStr)
	if err != nil {
		log.Fatal("Invalid PR_NUMBER:", err)
	}

	client := github.NewClient(token)

	files, err := client.GetPullRequestFiles(
		parts[0],
		parts[1],
		prNumber,
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Found %d changed files\n", len(files))

	for _, file := range files {
		if !reviewer.ShouldReview(file.Filename) {
			continue
		}

		fmt.Println("-------------------------")
		fmt.Println("File:", file.Filename)
		fmt.Println("Status:", file.Status)
		fmt.Println("Additions:", file.Additions)
		fmt.Println("Deletions:", file.Deletions)

		added := reviewer.ParseAddedLines(file.Patch)
		if len(added) > 0 {
			fmt.Println("Added lines:")
			for _, line := range added {
				fmt.Printf("%d: %s\n", line.LineNumber, line.Content)
			}
		}
	}
}
