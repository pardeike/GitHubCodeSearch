package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchRepositoriesBuildsGitHubRequest(t *testing.T) {
	var gotPath string
	var gotQuery string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("q")
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Query().Get("per_page") != "2" {
			t.Fatalf("per_page = %q", r.URL.Query().Get("per_page"))
		}
		if r.URL.Query().Get("page") != "3" {
			t.Fatalf("page = %q", r.URL.Query().Get("page"))
		}
		if r.URL.Query().Get("sort") != "stars" || r.URL.Query().Get("order") != "asc" {
			t.Fatalf("sort/order = %q/%q", r.URL.Query().Get("sort"), r.URL.Query().Get("order"))
		}
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Fatalf("accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("X-RateLimit-Limit", "30")
		w.Header().Set("X-RateLimit-Remaining", "29")
		w.Header().Set("X-RateLimit-Resource", "search")
		fmt.Fprint(w, `{
			"total_count": 1,
			"incomplete_results": false,
			"items": [{
				"full_name": "owner/mod",
				"description": "RimWorld mod",
				"url": "https://api.github.com/repos/owner/mod",
				"html_url": "https://github.com/owner/mod",
				"clone_url": "https://github.com/owner/mod.git",
				"default_branch": "main",
				"language": "C#",
				"topics": ["rimworld", "harmony"],
				"stargazers_count": 7,
				"forks_count": 2,
				"open_issues_count": 1,
				"pushed_at": "2026-05-01T00:00:00Z",
				"updated_at": "2026-05-02T00:00:00Z",
				"archived": false,
				"fork": false,
				"score": 12.5
			}]
		}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.Client(), server.URL)
	result, err := client.SearchRepositories(context.Background(), SearchRepositoriesRequest{
		Query: "RimWorld Harmony",
		Limit: 2,
		Page:  3,
		Sort:  "stars",
		Order: "asc",
		Token: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/search/repositories" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotQuery != "RimWorld Harmony" {
		t.Fatalf("query = %q", gotQuery)
	}
	if gotAuth != "Bearer secret" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if result.TotalCount != 1 || result.ReturnedCount != 1 {
		t.Fatalf("counts = %+v", result)
	}
	if result.Candidates[0].ID != "github:owner/mod" {
		t.Fatalf("candidate id = %q", result.Candidates[0].ID)
	}
	if result.Candidates[0].Language != "C#" {
		t.Fatalf("language = %q", result.Candidates[0].Language)
	}
	if result.RateLimit.Remaining != 29 {
		t.Fatalf("remaining = %d", result.RateLimit.Remaining)
	}
}

func TestSearchRepositoriesReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"rate limit exceeded"}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.Client(), server.URL)
	_, err := client.SearchRepositories(context.Background(), SearchRepositoriesRequest{Query: "rimworld"})
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error type = %T", err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Fatalf("status code = %d", apiErr.StatusCode)
	}
}

func TestSearchRepositoriesNormalizesLimit(t *testing.T) {
	if got := normalizeLimit(0); got != 20 {
		t.Fatalf("default limit = %d", got)
	}
	if got := normalizeLimit(101); got != 100 {
		t.Fatalf("max limit = %d", got)
	}
}

func TestSearchRepositoriesCanRequestTextMatches(t *testing.T) {
	var gotAccept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		fmt.Fprint(w, `{"total_count":0,"items":[]}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.Client(), server.URL)
	if _, err := client.SearchRepositories(context.Background(), SearchRepositoriesRequest{Query: "rimworld", IncludeTextMatches: true}); err != nil {
		t.Fatal(err)
	}
	if gotAccept != "application/vnd.github.text-match+json" {
		t.Fatalf("accept = %q", gotAccept)
	}
}
