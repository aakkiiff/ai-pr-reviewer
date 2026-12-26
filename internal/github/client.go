
package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	Token      string
	HTTPClient *http.Client
}

type ChangedFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
}

func NewClient(token string) *Client {
	return &Client{
		Token: token,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}


func (c *Client) GetPullRequestFiles(
	owner, repo string,
	prNumber int,
) ([]ChangedFile, error) {

	url := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s/pulls/%d/files?per_page=100",
		owner, repo, prNumber,
	)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"GitHub API returned status: %s",
			resp.Status,
		)
	}

	var files []ChangedFile

	if err := json.NewDecoder(resp.Body).Decode(&files); err != nil {
		return nil, err
	}

	return files, nil
}
