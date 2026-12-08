// Package issues counts the open issues of lazyunity's GitHub repository.
package issues

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Repo is the GitHub repository whose issues are counted.
const Repo = "ManeFunction/lazyunity"

// SearchAPI is GitHub's issue search. Unlike the repository's
// open_issues_count, it can leave the pull requests out.
const SearchAPI = "https://api.github.com/search/issues"

// CountOpen asks GitHub how many issues of repo are open, pull requests not
// counted. client nil means http.DefaultClient; api "" means SearchAPI.
func CountOpen(ctx context.Context, client *http.Client, api, repo string) (int, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if api == "" {
		api = SearchAPI
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	q := url.Values{"q": {"repo:" + repo + " is:issue is:open"}, "per_page": {"1"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var body struct {
		TotalCount *int `json:"total_count"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return 0, err
	}
	if body.TotalCount == nil {
		return 0, fmt.Errorf("GitHub answered no total_count")
	}
	return *body.TotalCount, nil
}
