package ollama

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewClient("test-model")
	client.BaseURL = server.URL
	return client
}

func chatResponse(t *testing.T, content string, doneReason string) []byte {
	t.Helper()
	body, err := json.Marshal(ChatResponse{
		Message:    Message{Role: "assistant", Content: content},
		Done:       true,
		DoneReason: doneReason,
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestReviewSendsJSONSchema(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Think  *bool
			Format struct {
				Properties struct {
					Findings struct {
						MaxItems int `json:"maxItems"`
						Items    struct {
							Properties struct {
								Line     struct{ Type string }
								Severity struct{ Enum []string }
							}
						}
					}
				}
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("format is not a JSON Schema object: %v", err)
		}
		if request.Think == nil || *request.Think {
			t.Errorf("think = %v, want false so reasoning models answer directly", request.Think)
		}
		findings := request.Format.Properties.Findings
		if findings.MaxItems != MaxFindingsPerFile ||
			findings.Items.Properties.Line.Type != "integer" ||
			!slices.Equal(findings.Items.Properties.Severity.Enum, []string{"critical", "high", "medium", "low"}) {
			t.Errorf("unexpected schema: %+v", request.Format)
		}
		w.Write(chatResponse(t, `{"summary":"ok","findings":[]}`, "stop"))
	})

	result, err := client.Review(context.Background(), "app.go", "+x", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "ok" || len(result.Findings) != 0 {
		t.Errorf("Review() = %+v", result)
	}
}

func TestReviewRejectsUnusableResponses(t *testing.T) {
	tests := []struct {
		name    string
		body    func(t *testing.T) []byte
		wantErr string
	}{
		{
			name: "line is not an integer",
			body: func(t *testing.T) []byte {
				return chatResponse(t, `{"summary":"s","findings":[{"file":"main.go","line":"twenty"}]}`, "stop")
			},
			wantErr: "decode review JSON",
		},
		{
			name: "cut off at output limit",
			body: func(t *testing.T) []byte {
				return chatResponse(t, `{"summary":"s","findings":[`, "length")
			},
			wantErr: "cut off",
		},
		{
			name: "oversized response",
			body: func(t *testing.T) []byte {
				return chatResponse(t, strings.Repeat("x", maxResponseBytes), "stop")
			},
			wantErr: "exceeds",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Write(tt.body(t))
			})
			_, err := client.Review(context.Background(), "main.go", "+x", "")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Review() error = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestReviewRetriesCutOffResponse(t *testing.T) {
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })

	var requests int
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			w.Write(chatResponse(t, `{"summary":"s","findings":[`, "length"))
			return
		}
		w.Write(chatResponse(t, `{"summary":"ok","findings":[]}`, "stop"))
	})

	result, err := client.Review(context.Background(), "main.go", "+x", "")
	if err != nil {
		t.Fatalf("Review() error = %v, want the retry to succeed", err)
	}
	if requests != 2 || result.Summary != "ok" {
		t.Errorf("requests = %d, result = %+v; want 2 requests and the second response", requests, result)
	}
}
