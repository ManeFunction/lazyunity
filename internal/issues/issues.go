// Package issues counts the open issues of lazyunity's GitHub repository.
package issues

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/ManeFunction/lazyunity/internal/github"
)

// SearchAPI is GitHub's issue search. Unlike the repository's
// open_issues_count, it can leave the pull requests out.
const SearchAPI = "https://api.github.com/search/issues"

// CountOpen asks GitHub how many issues of repo are open, pull requests not
// counted. client nil means http.DefaultClient; api "" means SearchAPI.
func CountOpen(ctx context.Context, client *http.Client, api, repo string) (int, error) {
	if api == "" {
		api = SearchAPI
	}
	q := url.Values{"q": {"repo:" + repo + " is:issue is:open"}, "per_page": {"1"}}
	var body struct {
		TotalCount *int `json:"total_count"`
	}
	if err := github.GetJSON(ctx, client, api+"?"+q.Encode(), &body); err != nil {
		return 0, err
	}
	if body.TotalCount == nil {
		return 0, errors.New("GitHub answered no total_count")
	}
	return *body.TotalCount, nil
}
