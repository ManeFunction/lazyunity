package issues

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ManeFunction/lazyunity/internal/github"
)

func TestCountOpen(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query().Get("q")
		w.Write([]byte(`{"total_count": 7, "items": []}`))
	}))
	defer srv.Close()
	n, err := CountOpen(context.Background(), srv.Client(), srv.URL, github.Repo)
	if err != nil || n != 7 {
		t.Fatalf("got %d, %v", n, err)
	}
	if query != "repo:ManeFunction/lazyunity is:issue is:open" {
		t.Errorf("query: %q", query)
	}
}

func TestCountOpenFails(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"status":   func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "rate limited", http.StatusForbidden) },
		"no count": func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"message": "x"}`)) },
		"garbage":  func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`<html>`)) },
	} {
		srv := httptest.NewServer(h)
		if _, err := CountOpen(context.Background(), srv.Client(), srv.URL, github.Repo); err == nil {
			t.Errorf("%s: no error", name)
		}
		srv.Close()
	}
}
