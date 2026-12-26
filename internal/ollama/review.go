package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func (c *Client) Review(
	ctx context.Context,
	file string,
	patch string,
) (*ReviewResult, error) {

	payload := ChatRequest{
		Model:  c.Model,
		Stream: false,
		Format: reviewSchema,
		Messages: []Message{
			{
				Role:    "system",
				Content: systemPrompt,
			},
			{
				Role:    "user",
				Content: BuildPrompt(file, patch),
			},
		},
		Options: Options{
			Temperature: 0.1,
			NumCtx:      16384,
			NumPredict:  4096,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := c.BaseURL + "/api/chat"

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		url,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf(
			"Ollama returned %s: %s",
			resp.Status,
			string(responseBody),
		)
	}

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Ollama response: %w", err)
	}
	if len(responseBody) > maxResponseBytes {
		return nil, fmt.Errorf("Ollama response exceeds %d bytes", maxResponseBytes)
	}

	var result ChatResponse

	if err := json.Unmarshal(responseBody, &result); err != nil {
		return nil, fmt.Errorf("decode Ollama response: %w", err)
	}

	if result.DoneReason == "length" {
		return nil, fmt.Errorf(
			"Ollama response was cut off at the %d-token output limit",
			payload.Options.NumPredict,
		)
	}

	var review ReviewResult

	if err := json.Unmarshal(
		[]byte(result.Message.Content),
		&review,
	); err != nil {
		return nil, fmt.Errorf("decode review JSON: %w", err)
	}

	return &review, nil
}
