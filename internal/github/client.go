package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL    string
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
		BaseURL: "https://api.github.com",
		Token:   token,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) newRequest(
	ctx context.Context,
	method string,
	path string,
	body io.Reader,
) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

// StatusError is a non-success GitHub response. Its message includes GitHub's
// error body, which explains failures such as comments on lines outside the diff.
type StatusError struct {
	Action     string
	StatusCode int
	Status     string
	Body       string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: GitHub returned %s: %s", e.Action, e.Status, e.Body)
}

func statusError(action string, resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &StatusError{
		Action:     action,
		StatusCode: resp.StatusCode,
		Status:     resp.Status,
		Body:       string(body),
	}
}

const perPage = 100

// getAllPages GETs path page by page and appends every item to out, stopping at
// the first page with fewer than perPage items.
func getAllPages[T any](ctx context.Context, c *Client, action, path string, out *[]T) error {
	for page := 1; ; page++ {
		req, err := c.newRequest(
			ctx,
			http.MethodGet,
			fmt.Sprintf("%s?per_page=%d&page=%d", path, perPage, page),
			nil,
		)
		if err != nil {
			return err
		}

		items, err := func() ([]T, error) {
			resp, err := c.HTTPClient.Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				return nil, statusError(action, resp)
			}

			var items []T
			if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
				return nil, fmt.Errorf("%s: decode response: %w", action, err)
			}
			return items, nil
		}()
		if err != nil {
			return err
		}

		*out = append(*out, items...)
		if len(items) < perPage {
			return nil
		}
	}
}

// GetPullRequestFiles lists every changed file. GitHub returns at most 3000.
func (c *Client) GetPullRequestFiles(
	ctx context.Context,
	owner, repo string,
	prNumber int,
) ([]ChangedFile, error) {
	var files []ChangedFile
	err := getAllPages(
		ctx,
		c,
		"list pull request files",
		fmt.Sprintf("/repos/%s/%s/pulls/%d/files", owner, repo, prNumber),
		&files,
	)
	if err != nil {
		return nil, err
	}
	return files, nil
}

func (c *Client) GetPullRequest(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
) (*PullRequest, error) {

	req, err := c.newRequest(
		ctx,
		http.MethodGet,
		fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, prNumber),
		nil,
	)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, statusError("get pull request", resp)
	}

	var pr PullRequest

	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return nil, err
	}

	if pr.Head.SHA == "" {
		return nil, fmt.Errorf("missing PR head SHA")
	}

	return &pr, nil
}
