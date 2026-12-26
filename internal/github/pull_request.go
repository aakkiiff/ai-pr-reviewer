package github

type PullRequest struct {
	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}
