package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.github.com"

type Client struct {
	httpClient *http.Client
	baseURL    string
	userAgent  string
}

type SearchRepositoriesRequest struct {
	Query              string
	Limit              int
	Page               int
	Sort               string
	Order              string
	Token              string
	IncludeTextMatches bool
}

type SearchRepositoriesResult struct {
	Query             string                `json:"query"`
	Limit             int                   `json:"limit"`
	TotalCount        int                   `json:"totalCount"`
	IncompleteResults bool                  `json:"incompleteResults"`
	ReturnedCount     int                   `json:"returnedCount"`
	Candidates        []RepositoryCandidate `json:"candidates"`
	RateLimit         RateLimit             `json:"rateLimit"`
}

type RepositoryCandidate struct {
	ID            string   `json:"id"`
	FullName      string   `json:"fullName"`
	Description   string   `json:"description,omitempty"`
	URL           string   `json:"url"`
	HTMLURL       string   `json:"htmlUrl"`
	CloneURL      string   `json:"cloneUrl"`
	DefaultBranch string   `json:"defaultBranch"`
	Language      string   `json:"language,omitempty"`
	Topics        []string `json:"topics,omitempty"`
	Stars         int      `json:"stars"`
	Forks         int      `json:"forks"`
	OpenIssues    int      `json:"openIssues"`
	SizeKB        int      `json:"sizeKb"`
	PushedAt      string   `json:"pushedAt,omitempty"`
	UpdatedAt     string   `json:"updatedAt,omitempty"`
	Archived      bool     `json:"archived"`
	Fork          bool     `json:"fork"`
	Score         float64  `json:"score"`
	TextMatches   []string `json:"textMatches,omitempty"`
}

type RateLimit struct {
	Limit     int    `json:"limit,omitempty"`
	Remaining int    `json:"remaining,omitempty"`
	ResetUnix int64  `json:"resetUnix,omitempty"`
	ResetAt   string `json:"resetAt,omitempty"`
	Resource  string `json:"resource,omitempty"`
	Used      int    `json:"used,omitempty"`
}

type APIError struct {
	StatusCode int
	Status     string
	Body       string
	RateLimit  RateLimit
}

func (e *APIError) Error() string {
	body := strings.TrimSpace(e.Body)
	if body == "" {
		return fmt.Sprintf("github api returned %s", e.Status)
	}
	return fmt.Sprintf("github api returned %s: %s", e.Status, body)
}

func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		httpClient: httpClient,
		baseURL:    defaultBaseURL,
		userAgent:  "GitHubCodeSearch",
	}
}

func NewClientWithBaseURL(httpClient *http.Client, baseURL string) *Client {
	client := NewClient(httpClient)
	client.baseURL = strings.TrimRight(baseURL, "/")
	return client
}

func (c *Client) SearchRepositories(ctx context.Context, req SearchRepositoriesRequest) (SearchRepositoriesResult, error) {
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return SearchRepositoriesResult{}, fmt.Errorf("query is required")
	}
	limit := normalizeLimit(req.Limit)

	endpoint, err := url.Parse(c.baseURL + "/search/repositories")
	if err != nil {
		return SearchRepositoriesResult{}, err
	}
	values := endpoint.Query()
	values.Set("q", query)
	values.Set("per_page", strconv.Itoa(limit))
	values.Set("page", strconv.Itoa(normalizePage(req.Page)))
	if sort := normalizeSort(req.Sort); sort != "" {
		values.Set("sort", sort)
		if order := normalizeOrder(req.Order); order != "" {
			values.Set("order", order)
		}
	}
	endpoint.RawQuery = values.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return SearchRepositoriesResult{}, err
	}
	accept := "application/vnd.github+json"
	if req.IncludeTextMatches {
		accept = "application/vnd.github.text-match+json"
	}
	httpReq.Header.Set("Accept", accept)
	httpReq.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	httpReq.Header.Set("User-Agent", c.userAgent)
	if token := strings.TrimSpace(req.Token); token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return SearchRepositoriesResult{}, err
	}
	defer resp.Body.Close()

	rateLimit := parseRateLimit(resp.Header)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		return SearchRepositoriesResult{}, &APIError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       string(body),
			RateLimit:  rateLimit,
		}
	}

	var apiResult repositorySearchAPIResult
	if err := json.NewDecoder(resp.Body).Decode(&apiResult); err != nil {
		return SearchRepositoriesResult{}, err
	}

	candidates := make([]RepositoryCandidate, 0, len(apiResult.Items))
	for _, item := range apiResult.Items {
		candidates = append(candidates, RepositoryCandidate{
			ID:            "github:" + item.FullName,
			FullName:      item.FullName,
			Description:   item.Description,
			URL:           item.URL,
			HTMLURL:       item.HTMLURL,
			CloneURL:      item.CloneURL,
			DefaultBranch: item.DefaultBranch,
			Language:      item.Language,
			Topics:        item.Topics,
			Stars:         item.StargazersCount,
			Forks:         item.ForksCount,
			OpenIssues:    item.OpenIssuesCount,
			SizeKB:        item.Size,
			PushedAt:      item.PushedAt,
			UpdatedAt:     item.UpdatedAt,
			Archived:      item.Archived,
			Fork:          item.Fork,
			Score:         item.Score,
			TextMatches:   item.TextMatches.fragments(),
		})
	}

	return SearchRepositoriesResult{
		Query:             query,
		Limit:             limit,
		TotalCount:        apiResult.TotalCount,
		IncompleteResults: apiResult.IncompleteResults,
		ReturnedCount:     len(candidates),
		Candidates:        candidates,
		RateLimit:         rateLimit,
	}, nil
}

func normalizeLimit(limit int) int {
	if limit < 1 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func normalizePage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func normalizeSort(sort string) string {
	switch strings.TrimSpace(sort) {
	case "stars", "forks", "help-wanted-issues", "updated":
		return strings.TrimSpace(sort)
	default:
		return ""
	}
}

func normalizeOrder(order string) string {
	switch strings.TrimSpace(order) {
	case "asc", "desc":
		return strings.TrimSpace(order)
	default:
		return ""
	}
}

func parseRateLimit(header http.Header) RateLimit {
	resetUnix := headerInt64(header, "X-RateLimit-Reset")
	resetAt := ""
	if resetUnix > 0 {
		resetAt = time.Unix(resetUnix, 0).UTC().Format(time.RFC3339)
	}
	return RateLimit{
		Limit:     headerInt(header, "X-RateLimit-Limit"),
		Remaining: headerInt(header, "X-RateLimit-Remaining"),
		ResetUnix: resetUnix,
		ResetAt:   resetAt,
		Resource:  header.Get("X-RateLimit-Resource"),
		Used:      headerInt(header, "X-RateLimit-Used"),
	}
}

func headerInt(header http.Header, key string) int {
	value, _ := strconv.Atoi(header.Get(key))
	return value
}

func headerInt64(header http.Header, key string) int64 {
	value, _ := strconv.ParseInt(header.Get(key), 10, 64)
	return value
}

type repositorySearchAPIResult struct {
	TotalCount        int                 `json:"total_count"`
	IncompleteResults bool                `json:"incomplete_results"`
	Items             []repositoryAPIItem `json:"items"`
}

type repositoryAPIItem struct {
	FullName        string            `json:"full_name"`
	Description     string            `json:"description"`
	URL             string            `json:"url"`
	HTMLURL         string            `json:"html_url"`
	CloneURL        string            `json:"clone_url"`
	DefaultBranch   string            `json:"default_branch"`
	Language        string            `json:"language"`
	Topics          []string          `json:"topics"`
	StargazersCount int               `json:"stargazers_count"`
	ForksCount      int               `json:"forks_count"`
	OpenIssuesCount int               `json:"open_issues_count"`
	Size            int               `json:"size"`
	PushedAt        string            `json:"pushed_at"`
	UpdatedAt       string            `json:"updated_at"`
	Archived        bool              `json:"archived"`
	Fork            bool              `json:"fork"`
	Score           float64           `json:"score"`
	TextMatches     textMatchAPIItems `json:"text_matches"`
}

type textMatchAPIItems []textMatchAPIItem

type textMatchAPIItem struct {
	Fragment string `json:"fragment"`
}

func (items textMatchAPIItems) fragments() []string {
	if len(items) == 0 {
		return nil
	}
	fragments := make([]string, 0, len(items))
	for _, item := range items {
		if text := strings.TrimSpace(item.Fragment); text != "" {
			fragments = append(fragments, text)
		}
	}
	return fragments
}
