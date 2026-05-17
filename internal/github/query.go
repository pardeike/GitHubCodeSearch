package github

import (
	"fmt"
	"strings"
)

type RepositoryQueryOptions struct {
	Query            string
	Terms            []string
	ExactTerms       []string
	In               []string
	Repositories     []string
	Users            []string
	Organizations    []string
	Languages        []string
	Topics           []string
	License          string
	Visibility       string
	ForkMode         string
	Archived         *bool
	Mirror           *bool
	Template         *bool
	Stars            string
	Forks            string
	Followers        string
	Size             string
	TopicsCount      string
	HelpWantedIssues string
	GoodFirstIssues  string
	Created          string
	Pushed           string
	Sponsorable      *bool
	HasFundingFile   *bool
	CustomQualifiers []string
}

func BuildRepositorySearchQuery(opts RepositoryQueryOptions) (string, error) {
	parts := make([]string, 0, 32)
	appendRaw := func(value string) {
		if text := strings.TrimSpace(value); text != "" {
			parts = append(parts, text)
		}
	}
	appendQualifier := func(name string, value string) {
		if text := strings.TrimSpace(value); text != "" {
			parts = append(parts, name+":"+quoteQualifierValue(text))
		}
	}
	appendBoolQualifier := func(name string, value *bool) {
		if value != nil {
			parts = append(parts, fmt.Sprintf("%s:%t", name, *value))
		}
	}

	appendRaw(opts.Query)
	for _, term := range opts.Terms {
		appendRaw(quoteSearchTerm(term, false))
	}
	for _, term := range opts.ExactTerms {
		appendRaw(quoteSearchTerm(term, true))
	}
	if len(opts.In) > 0 {
		parts = append(parts, "in:"+strings.Join(cleanList(opts.In), ","))
	}
	for _, repo := range opts.Repositories {
		appendQualifier("repo", repo)
	}
	for _, user := range opts.Users {
		appendQualifier("user", user)
	}
	for _, org := range opts.Organizations {
		appendQualifier("org", org)
	}
	for _, language := range opts.Languages {
		appendQualifier("language", language)
	}
	for _, topic := range opts.Topics {
		appendQualifier("topic", topic)
	}
	appendQualifier("license", opts.License)
	appendQualifier("stars", stripQualifierPrefix(opts.Stars, "stars"))
	appendQualifier("forks", stripQualifierPrefix(opts.Forks, "forks"))
	appendQualifier("followers", stripQualifierPrefix(opts.Followers, "followers"))
	appendQualifier("size", stripQualifierPrefix(opts.Size, "size"))
	appendQualifier("topics", stripQualifierPrefix(opts.TopicsCount, "topics"))
	appendQualifier("help-wanted-issues", stripQualifierPrefix(opts.HelpWantedIssues, "help-wanted-issues"))
	appendQualifier("good-first-issues", stripQualifierPrefix(opts.GoodFirstIssues, "good-first-issues"))
	appendQualifier("created", stripQualifierPrefix(opts.Created, "created"))
	appendQualifier("pushed", stripQualifierPrefix(opts.Pushed, "pushed"))
	appendVisibility(opts.Visibility, &parts)
	appendForkMode(opts.ForkMode, &parts)
	appendBoolQualifier("archived", opts.Archived)
	appendBoolQualifier("mirror", opts.Mirror)
	appendBoolQualifier("template", opts.Template)
	if opts.Sponsorable != nil && *opts.Sponsorable {
		parts = append(parts, "is:sponsorable")
	}
	if opts.HasFundingFile != nil && *opts.HasFundingFile {
		parts = append(parts, "has:funding-file")
	}
	for _, qualifier := range opts.CustomQualifiers {
		appendRaw(qualifier)
	}

	query := strings.Join(parts, " ")
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("at least one query term or qualifier is required")
	}
	return query, nil
}

func appendVisibility(value string, parts *[]string) {
	switch strings.TrimSpace(value) {
	case "public", "private", "internal":
		*parts = append(*parts, "is:"+strings.TrimSpace(value))
	}
}

func appendForkMode(value string, parts *[]string) {
	switch strings.TrimSpace(value) {
	case "", "exclude":
		return
	case "include":
		*parts = append(*parts, "fork:true")
	case "only":
		*parts = append(*parts, "fork:only")
	}
}

func quoteSearchTerm(value string, always bool) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if always || strings.ContainsAny(text, " \t\n\r") {
		return quoteGitHubValue(text)
	}
	return text
}

func quoteQualifierValue(value string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if strings.ContainsAny(text, " \t\n\r") {
		return quoteGitHubValue(text)
	}
	return text
}

func quoteGitHubValue(value string) string {
	text := strings.ReplaceAll(strings.TrimSpace(value), `\`, `\\`)
	text = strings.ReplaceAll(text, `"`, `\"`)
	return `"` + text + `"`
}

func stripQualifierPrefix(value string, name string) string {
	text := strings.TrimSpace(value)
	prefix := name + ":"
	if strings.HasPrefix(text, prefix) {
		return strings.TrimSpace(strings.TrimPrefix(text, prefix))
	}
	return text
}

func cleanList(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text := strings.TrimSpace(value); text != "" {
			result = append(result, text)
		}
	}
	return result
}
