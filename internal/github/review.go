package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type ReviewComment struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side string `json:"side"`
	Body string `json:"body"`
}

type Review struct {
	ID       int64  `json:"id"`
	CommitID string `json:"commit_id"`
	Body     string `json:"body"`
}

type CreateReviewRequest struct {
	CommitID string          `json:"commit_id"`
	Event    string          `json:"event"`
	Body     string          `json:"body"`
	Comments []ReviewComment `json:"comments"`
}

func (c *Client) CreateReview(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
	review CreateReviewRequest,
) error {

	payload, err := json.Marshal(review)
	if err != nil {
		return err
	}

	req, err := c.newRequest(
		ctx,
		http.MethodPost,
		fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", owner, repo, prNumber),
		bytes.NewReader(payload),
	)
	if err != nil {
		return err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError("create review", resp)
	}

	return nil
}

func (c *Client) ListReviews(
	ctx context.Context,
	owner string,
	repo string,
	prNumber int,
) ([]Review, error) {
	var reviews []Review
	err := getAllPages(
		ctx,
		c,
		"list reviews",
		fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", owner, repo, prNumber),
		&reviews,
	)
	if err != nil {
		return nil, err
	}
	return reviews, nil
}
