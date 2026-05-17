package github

import "testing"

func TestBuildRepositorySearchQueryCombinesQualifiers(t *testing.T) {
	archived := false
	sponsorable := true
	query, err := BuildRepositorySearchQuery(RepositoryQueryOptions{
		Query:            "rimworld harmony",
		Terms:            []string{"TickManager"},
		ExactTerms:       []string{"DoSingleTick Prefix"},
		In:               []string{"name", "description", "readme", "topics"},
		Organizations:    []string{"pardeike"},
		Languages:        []string{"C#"},
		Topics:           []string{"rimworld"},
		Stars:            ">=5",
		Pushed:           ">=2024-01-01",
		ForkMode:         "include",
		Archived:         &archived,
		Sponsorable:      &sponsorable,
		CustomQualifiers: []string{"mirror:false"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := `rimworld harmony TickManager "DoSingleTick Prefix" in:name,description,readme,topics org:pardeike language:C# topic:rimworld stars:>=5 pushed:>=2024-01-01 fork:true archived:false is:sponsorable mirror:false`
	if query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
}

func TestBuildRepositorySearchQueryRequiresSomeIntent(t *testing.T) {
	if _, err := BuildRepositorySearchQuery(RepositoryQueryOptions{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestBuildRepositorySearchQueryQuotesQualifierValuesWithSpaces(t *testing.T) {
	query, err := BuildRepositorySearchQuery(RepositoryQueryOptions{
		Languages: []string{"Common Lisp"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if query != `language:"Common Lisp"` {
		t.Fatalf("query = %q", query)
	}
}
