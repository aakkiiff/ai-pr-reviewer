package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetPullRequestFilesReadsAllPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := map[string]int{"1": perPage, "2": 1}[r.URL.Query().Get("page")]
		files := make([]ChangedFile, count)
		for i := range files {
			files[i].Filename = fmt.Sprintf("p%s-%d.go", r.URL.Query().Get("page"), i)
		}
		json.NewEncoder(w).Encode(files)
	}))
	t.Cleanup(server.Close)
	client := NewClient("token")
	client.BaseURL = server.URL

	files, err := client.GetPullRequestFiles(context.Background(), "o", "r", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != perPage+1 || files[perPage].Filename != "p2-0.go" {
		t.Errorf("got %d files, want %d across two pages", len(files), perPage+1)
	}
}
