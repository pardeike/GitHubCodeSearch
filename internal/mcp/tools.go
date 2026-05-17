package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pardeike/githubcodesearch/internal/config"
	"github.com/pardeike/githubcodesearch/internal/corpus"
	githubapi "github.com/pardeike/githubcodesearch/internal/github"
	"github.com/pardeike/githubcodesearch/internal/harmony"
	"github.com/pardeike/githubcodesearch/internal/search"
)

func (s *Server) RegisterCoreTools() {
	s.RegisterTool(Tool{
		Name:        "corpus_status",
		Description: "Report local GitHubCodeSearch corpus, cache paths, and backend status.",
		InputSchema: objectSchema(nil, nil),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		cfg, store, err := s.openStore()
		if err != nil {
			return nil, err
		}
		defer store.Close()
		status, err := store.Status()
		if err != nil {
			return nil, err
		}
		backend := search.RipgrepStatus()
		structured := map[string]interface{}{
			"state":               status.State,
			"discoveredRepoCount": status.DiscoveredRepoCount,
			"repoCount":           status.RepoCount,
			"searchableRepoCount": status.RepoCount,
			"indexedRepoCount":    status.IndexedRepoCount,
			"backend":             backend,
			"plannedIndexBackend": search.PlannedZoektStatus(),
			"paths":               effectivePaths(s.paths, cfg),
			"implemented":         true,
			"stableToolSurface":   true,
			"implementedTools": map[string]interface{}{
				"corpus_discover":      true,
				"corpus_acquire":       true,
				"code_search":          true,
				"harmony_find_patches": true,
				"evidence_get":         true,
			},
			"nextActions": []map[string]interface{}{
				nextAction("corpus_discover", map[string]interface{}{"query": "rimworld harmony", "languages": []string{"C#"}, "topics": []string{"rimworld"}, "dryRun": true, "limit": 20}, "Build a rich GitHub repository discovery query without spending search quota."),
				nextAction("corpus_acquire", map[string]interface{}{"candidateIds": []string{"github:owner/repo"}, "maxRepos": 1}, "Clone or refresh selected discovery candidates into the local corpus."),
				nextAction("code_search", map[string]interface{}{"query": "TickManager.DoSingleTick", "mode": "literal"}, "Search the local acquired corpus."),
			},
		}
		return textResult("GitHubCodeSearch is running. Discovery, acquisition, local search, Harmony analysis, and evidence retrieval are implemented.", structured), nil
	})

	s.RegisterTool(Tool{
		Name:        "corpus_discover",
		Description: "Discover candidate GitHub repositories for a code-search intent using one rich GitHub repository-search request.",
		InputSchema: objectSchema(map[string]interface{}{
			"query": map[string]interface{}{
				"type":        "string",
				"description": "Raw GitHub repository search text or qualifiers, for example 'RimWorld Harmony TickManager'.",
			},
			"terms": map[string]interface{}{
				"type":        "array",
				"description": "Additional unquoted search terms.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"exactTerms": map[string]interface{}{
				"type":        "array",
				"description": "Additional exact phrase search terms.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"in": map[string]interface{}{
				"type":        "array",
				"description": "Repository fields to search.",
				"items": map[string]interface{}{
					"type": "string",
					"enum": []string{"name", "description", "readme", "topics"},
				},
			},
			"repositories": map[string]interface{}{
				"type":        "array",
				"description": "Specific repositories as owner/name.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"repository": map[string]interface{}{
				"type":        "string",
				"description": "Specific repository as owner/name.",
			},
			"users": map[string]interface{}{
				"type":        "array",
				"description": "Restrict search to repositories owned by these users.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"user": map[string]interface{}{
				"type":        "string",
				"description": "Restrict search to repositories owned by this user.",
			},
			"organizations": map[string]interface{}{
				"type":        "array",
				"description": "Restrict search to repositories owned by these organizations.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"organization": map[string]interface{}{
				"type":        "string",
				"description": "Restrict search to repositories owned by this organization.",
			},
			"languages": map[string]interface{}{
				"type":        "array",
				"description": "Repository primary languages, for example C#.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"language": map[string]interface{}{
				"type":        "string",
				"description": "Repository primary language, for example C#.",
			},
			"topics": map[string]interface{}{
				"type":        "array",
				"description": "Repository topics.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"topic": map[string]interface{}{
				"type":        "string",
				"description": "Repository topic.",
			},
			"license": map[string]interface{}{
				"type":        "string",
				"description": "License keyword, for example mit or apache-2.0.",
			},
			"visibility": map[string]interface{}{
				"type":        "string",
				"description": "Repository visibility.",
				"enum":        []string{"public", "private", "internal"},
			},
			"forkMode": map[string]interface{}{
				"type":        "string",
				"description": "Fork handling. exclude omits fork qualifiers; include adds fork:true; only adds fork:only.",
				"enum":        []string{"exclude", "include", "only"},
			},
			"archived": map[string]interface{}{
				"type":        "boolean",
				"description": "Filter archived repositories.",
			},
			"mirror": map[string]interface{}{
				"type":        "boolean",
				"description": "Filter mirror repositories.",
			},
			"template": map[string]interface{}{
				"type":        "boolean",
				"description": "Filter template repositories.",
			},
			"stars": map[string]interface{}{
				"type":        "string",
				"description": "Stars qualifier value, for example '>=10' or '10..100'.",
			},
			"forks": map[string]interface{}{
				"type":        "string",
				"description": "Forks qualifier value, for example '>=2' or '0..10'.",
			},
			"followers": map[string]interface{}{
				"type":        "string",
				"description": "Followers qualifier value.",
			},
			"size": map[string]interface{}{
				"type":        "string",
				"description": "Repository size qualifier in KB.",
			},
			"topicsCount": map[string]interface{}{
				"type":        "string",
				"description": "Number of topics qualifier value.",
			},
			"helpWantedIssues": map[string]interface{}{
				"type":        "string",
				"description": "help-wanted-issues qualifier value.",
			},
			"goodFirstIssues": map[string]interface{}{
				"type":        "string",
				"description": "good-first-issues qualifier value.",
			},
			"created": map[string]interface{}{
				"type":        "string",
				"description": "Creation date qualifier, for example '>=2024-01-01'.",
			},
			"pushed": map[string]interface{}{
				"type":        "string",
				"description": "Last-pushed date qualifier, for example '>=2024-01-01'.",
			},
			"sponsorable": map[string]interface{}{
				"type":        "boolean",
				"description": "When true, add is:sponsorable.",
			},
			"hasFundingFile": map[string]interface{}{
				"type":        "boolean",
				"description": "When true, add has:funding-file.",
			},
			"customQualifiers": map[string]interface{}{
				"type":        "array",
				"description": "Raw GitHub repository-search qualifiers for anything not modeled yet.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"limit": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum number of candidates to return in this request. GitHub caps per_page at 100.",
				"minimum":     1,
			},
			"page": map[string]interface{}{
				"type":        "integer",
				"description": "GitHub search result page.",
				"minimum":     1,
			},
			"sort": map[string]interface{}{
				"type":        "string",
				"description": "GitHub repository search sort.",
				"enum":        []string{"stars", "forks", "help-wanted-issues", "updated"},
			},
			"order": map[string]interface{}{
				"type":        "string",
				"description": "Sort order.",
				"enum":        []string{"asc", "desc"},
			},
			"includeTextMatches": map[string]interface{}{
				"type":        "boolean",
				"description": "Request GitHub text-match fragments when available.",
			},
			"dryRun": map[string]interface{}{
				"type":        "boolean",
				"description": "Build and return the GitHub query without spending a GitHub search request.",
			},
			"source": map[string]interface{}{
				"type":        "string",
				"description": "Discovery source.",
				"enum":        []string{"github"},
			},
		}, nil),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		queryOptions := repositoryQueryOptionsFromArgs(args)
		builtQuery, err := githubapi.BuildRepositorySearchQuery(queryOptions)
		if err != nil {
			return nil, err
		}
		limit := intArg(args, "limit", 20)
		page := intArg(args, "page", 1)
		source := stringArgDefault(args, "source", "github")
		sort := stringArg(args, "sort")
		order := stringArgDefault(args, "order", "desc")
		includeTextMatches := boolArg(args, "includeTextMatches", false)
		dryRun := boolArg(args, "dryRun", false)
		if source != "github" {
			return nil, fmt.Errorf("unsupported discovery source: %s", source)
		}

		base := map[string]interface{}{
			"tool":               "corpus_discover",
			"implemented":        true,
			"source":             source,
			"query":              stringArg(args, "query"),
			"builtQuery":         builtQuery,
			"limit":              normalizeToolLimit(limit),
			"page":               page,
			"sort":               sort,
			"order":              order,
			"includeTextMatches": includeTextMatches,
			"dryRun":             dryRun,
		}
		if dryRun {
			base["requestSpent"] = false
			return textResult("GitHub repository discovery dry run built the query without calling GitHub.", base), nil
		}

		cfg, err := config.Load(s.paths)
		if err != nil {
			return nil, err
		}
		tokenEnv := strings.TrimSpace(cfg.GitHub.TokenEnv)
		tokenPresent := false
		token := ""
		if tokenEnv != "" {
			token = os.Getenv(tokenEnv)
			tokenPresent = strings.TrimSpace(token) != ""
		}
		base["tokenEnv"] = tokenEnv
		base["tokenPresent"] = tokenPresent

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client := githubapi.NewClient(&http.Client{Timeout: 30 * time.Second})
		result, err := client.SearchRepositories(ctx, githubapi.SearchRepositoriesRequest{
			Query:              builtQuery,
			Limit:              limit,
			Page:               page,
			Sort:               sort,
			Order:              order,
			Token:              token,
			IncludeTextMatches: includeTextMatches,
		})
		if err != nil {
			if apiErr, ok := err.(*githubapi.APIError); ok {
				base["requestSpent"] = true
				base["rateLimit"] = apiErr.RateLimit
				base["statusCode"] = apiErr.StatusCode
				base["status"] = apiErr.Status
				base["error"] = apiErr.Error()
				result := textResult("GitHub repository discovery failed.", base)
				result.IsError = true
				return result, nil
			}
			return nil, err
		}
		records := candidateRecordsFromGitHub(result.Candidates)
		store, err := corpus.OpenStore(cfg.Corpus.MetadataDB)
		if err != nil {
			return nil, err
		}
		runID, err := store.RecordDiscovery(corpus.DiscoveryRun{
			Source:            source,
			Query:             stringArg(args, "query"),
			BuiltQuery:        builtQuery,
			TotalCount:        result.TotalCount,
			IncompleteResults: result.IncompleteResults,
			ReturnedCount:     result.ReturnedCount,
		}, records)
		closeErr := store.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		base["requestSpent"] = true
		base["totalCount"] = result.TotalCount
		base["incompleteResults"] = result.IncompleteResults
		base["returnedCount"] = result.ReturnedCount
		base["candidates"] = result.Candidates
		base["discoveryRunId"] = runID
		base["rateLimit"] = result.RateLimit
		return textResult("GitHub repository discovery completed.", base), nil
	})

	s.RegisterTool(Tool{
		Name:        "corpus_acquire",
		Description: "Clone or refresh candidate repositories into the local corpus.",
		InputSchema: objectSchema(map[string]interface{}{
			"candidateIds": map[string]interface{}{
				"type":        "array",
				"description": "Candidate IDs returned by corpus_discover.",
				"items":       map[string]interface{}{"type": "string"},
			},
			"maxRepos": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum repositories to acquire in one call.",
				"minimum":     1,
			},
			"maxBytes": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum total bytes to fetch in one call.",
				"minimum":     1,
			},
		}, []string{"candidateIds"}),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		cfg, store, err := s.openStore()
		if err != nil {
			return nil, err
		}
		defer store.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		results, err := corpus.Acquire(ctx, store, corpus.AcquireOptions{
			RepoCacheDir: cfg.Corpus.RepoCacheDir,
			CandidateIDs: stringSliceArg(args, "candidateIds"),
			MaxRepos:     intArg(args, "maxRepos", 25),
			MaxBytes:     int64Arg(args, "maxBytes", 0),
		})
		if err != nil {
			return nil, err
		}
		return textResult("Repository acquisition completed.", map[string]interface{}{
			"tool":          "corpus_acquire",
			"implemented":   true,
			"candidateIds":  stringSliceArg(args, "candidateIds"),
			"maxRepos":      intArg(args, "maxRepos", 25),
			"maxBytes":      int64Arg(args, "maxBytes", 0),
			"returnedCount": len(results),
			"results":       results,
		}), nil
	})

	s.RegisterTool(Tool{
		Name:        "code_search",
		Description: "Search locally acquired code using ripgrep-backed working-tree search.",
		InputSchema: objectSchema(map[string]interface{}{
			"query": map[string]interface{}{
				"type":        "string",
				"description": "Search query.",
			},
			"mode": map[string]interface{}{
				"type":        "string",
				"description": "Search mode.",
				"enum":        []string{"literal", "regexp"},
			},
			"repo": map[string]interface{}{
				"type":        "string",
				"description": "Optional repository filter.",
			},
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Optional path filter.",
			},
			"limit": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum hits to return.",
				"minimum":     1,
			},
		}, []string{"query"}),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		_, store, err := s.openStore()
		if err != nil {
			return nil, err
		}
		defer store.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		result, err := search.CodeSearch(ctx, store, search.Options{
			Query: stringArg(args, "query"),
			Mode:  stringArgDefault(args, "mode", "literal"),
			Repo:  stringArg(args, "repo"),
			Path:  stringArg(args, "path"),
			Limit: intArg(args, "limit", 50),
		})
		if err != nil {
			return nil, err
		}
		return textResult("Local code search completed.", map[string]interface{}{
			"tool":            "code_search",
			"implemented":     true,
			"query":           stringArg(args, "query"),
			"mode":            stringArgDefault(args, "mode", "literal"),
			"repo":            stringArg(args, "repo"),
			"path":            stringArg(args, "path"),
			"limit":           result.Limit,
			"limited":         result.Limited,
			"backend":         result.Backend,
			"repositoryCount": len(result.Repositories),
			"returnedCount":   len(result.Hits),
			"hits":            result.Hits,
		}), nil
	})

	s.RegisterTool(Tool{
		Name:        "harmony_find_patches",
		Description: "Find Harmony patches targeting a type and method, including boolean Prefix skip classification.",
		InputSchema: objectSchema(map[string]interface{}{
			"targetType": map[string]interface{}{
				"type":        "string",
				"description": "Target type, for example Verse.TickManager.",
			},
			"targetMethod": map[string]interface{}{
				"type":        "string",
				"description": "Target method, for example DoSingleTick.",
			},
			"patchKind": map[string]interface{}{
				"type":        "string",
				"description": "Patch kind to classify.",
				"enum":        []string{"Prefix", "Postfix", "Transpiler", "Finalizer"},
			},
			"skipOriginal": map[string]interface{}{
				"type":        "boolean",
				"description": "When true, return only Prefixes that may skip the original.",
			},
			"repo": map[string]interface{}{
				"type":        "string",
				"description": "Optional repository filter.",
			},
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Optional path filter.",
			},
			"limit": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum hits to return.",
				"minimum":     1,
			},
		}, []string{"targetType", "targetMethod"}),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		_, store, err := s.openStore()
		if err != nil {
			return nil, err
		}
		defer store.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		result, err := harmony.FindPatches(ctx, store, harmony.Options{
			TargetType:   stringArg(args, "targetType"),
			TargetMethod: stringArg(args, "targetMethod"),
			PatchKind:    stringArgDefault(args, "patchKind", "Prefix"),
			SkipOriginal: boolArg(args, "skipOriginal", false),
			Repo:         stringArg(args, "repo"),
			Path:         stringArg(args, "path"),
			Limit:        intArg(args, "limit", 50),
		})
		if err != nil {
			return nil, err
		}
		return textResult("Harmony patch analysis completed.", map[string]interface{}{
			"tool":            "harmony_find_patches",
			"implemented":     true,
			"targetType":      stringArg(args, "targetType"),
			"targetMethod":    stringArg(args, "targetMethod"),
			"patchKind":       stringArgDefault(args, "patchKind", "Prefix"),
			"skipOriginal":    boolArg(args, "skipOriginal", false),
			"repo":            stringArg(args, "repo"),
			"path":            stringArg(args, "path"),
			"limit":           result.Limit,
			"limited":         result.Limited,
			"repositoryCount": len(result.Repositories),
			"returnedCount":   len(result.Hits),
			"hits":            result.Hits,
		}), nil
	})

	s.RegisterTool(Tool{
		Name:        "evidence_get",
		Description: "Return exact local evidence for a prior search or analyzer hit.",
		InputSchema: objectSchema(map[string]interface{}{
			"hitId": map[string]interface{}{
				"type":        "string",
				"description": "Hit ID returned by a search or analyzer tool.",
			},
			"contextLines": map[string]interface{}{
				"type":        "integer",
				"description": "Number of context lines before and after the hit.",
				"minimum":     0,
			},
		}, []string{"hitId"}),
	}, func(args map[string]interface{}) (*ToolResult, error) {
		_, store, err := s.openStore()
		if err != nil {
			return nil, err
		}
		defer store.Close()
		hit, err := store.GetHit(stringArg(args, "hitId"))
		if errors.Is(err, corpus.ErrNotFound) {
			result := textResult("Evidence hit was not found in local metadata.", map[string]interface{}{
				"tool":        "evidence_get",
				"implemented": true,
				"hitId":       stringArg(args, "hitId"),
				"found":       false,
			})
			result.IsError = true
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		contextLines := intArg(args, "contextLines", 3)
		evidence, err := corpus.ReadEvidence(hit, contextLines)
		if err != nil {
			return nil, err
		}
		return textResult("Evidence retrieved from the local corpus.", map[string]interface{}{
			"tool":                     "evidence_get",
			"implemented":              true,
			"hitId":                    stringArg(args, "hitId"),
			"found":                    true,
			"contextLines":             contextLines,
			"hit":                      evidence.Hit,
			"contextLineStart":         evidence.ContextLineStart,
			"contextLineEnd":           evidence.ContextLineEnd,
			"contextSnippet":           evidence.ContextSnippet,
			"repository":               evidence.Hit.Repository,
			"commit":                   evidence.Hit.CommitSHA,
			"path":                     evidence.Hit.Path,
			"lineStart":                evidence.Hit.LineStart,
			"lineEnd":                  evidence.Hit.LineEnd,
			"snippet":                  evidence.Hit.Snippet,
			"classification":           evidence.Hit.Classification,
			"classificationConfidence": evidence.Hit.Confidence,
		}), nil
	})
}

func objectSchema(properties map[string]interface{}, required []string) map[string]interface{} {
	if properties == nil {
		properties = map[string]interface{}{}
	}
	schema := map[string]interface{}{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func textResult(text string, structured map[string]interface{}) *ToolResult {
	return &ToolResult{
		Content:           []Content{{Type: "text", Text: text}},
		StructuredContent: structured,
	}
}

func (s *Server) openStore() (config.Config, *corpus.Store, error) {
	cfg, err := config.Load(s.paths)
	if err != nil {
		return config.Config{}, nil, err
	}
	store, err := corpus.OpenStore(cfg.Corpus.MetadataDB)
	if err != nil {
		return config.Config{}, nil, err
	}
	return cfg, store, nil
}

func effectivePaths(paths config.Paths, cfg config.Config) map[string]interface{} {
	return map[string]interface{}{
		"configDir":  paths.ConfigDir,
		"configFile": paths.ConfigFile,
		"cacheRoot":  paths.CacheRoot,
		"repoCache":  cfg.Corpus.RepoCacheDir,
		"indexCache": cfg.Zoekt.IndexDir,
		"metadataDb": cfg.Corpus.MetadataDB,
	}
}

func nextAction(tool string, args map[string]interface{}, reason string) map[string]interface{} {
	return map[string]interface{}{
		"tool":   tool,
		"args":   args,
		"reason": reason,
	}
}

func stringArg(args map[string]interface{}, key string) string {
	if value, ok := args[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func stringArgDefault(args map[string]interface{}, key string, defaultValue string) string {
	if value := stringArg(args, key); value != "" {
		return value
	}
	return defaultValue
}

func boolArg(args map[string]interface{}, key string, defaultValue bool) bool {
	if value, ok := args[key].(bool); ok {
		return value
	}
	return defaultValue
}

func intArg(args map[string]interface{}, key string, defaultValue int) int {
	raw, ok := args[key]
	if !ok || raw == nil {
		return defaultValue
	}
	switch value := raw.(type) {
	case int:
		if value > 0 {
			return value
		}
	case int64:
		if value > 0 {
			return int(value)
		}
	case float64:
		if value > 0 && value == float64(int(value)) {
			return int(value)
		}
	}
	return defaultValue
}

func int64Arg(args map[string]interface{}, key string, defaultValue int64) int64 {
	raw, ok := args[key]
	if !ok || raw == nil {
		return defaultValue
	}
	switch value := raw.(type) {
	case int:
		if value > 0 {
			return int64(value)
		}
	case int64:
		if value > 0 {
			return value
		}
	case float64:
		if value > 0 && value == float64(int64(value)) {
			return int64(value)
		}
	}
	return defaultValue
}

func stringSliceArg(args map[string]interface{}, key string) []string {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	switch values := raw.(type) {
	case []string:
		return values
	case []interface{}:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				result = append(result, strings.TrimSpace(text))
			}
		}
		return result
	default:
		return []string{fmt.Sprint(raw)}
	}
}

func boolPtrArg(args map[string]interface{}, key string) *bool {
	if value, ok := args[key].(bool); ok {
		return &value
	}
	return nil
}

func candidateRecordsFromGitHub(candidates []githubapi.RepositoryCandidate) []corpus.CandidateRecord {
	records := make([]corpus.CandidateRecord, 0, len(candidates))
	for _, candidate := range candidates {
		records = append(records, corpus.CandidateRecord{
			ID:            candidate.ID,
			Source:        "github",
			FullName:      candidate.FullName,
			Description:   candidate.Description,
			URL:           candidate.URL,
			HTMLURL:       candidate.HTMLURL,
			CloneURL:      candidate.CloneURL,
			DefaultBranch: candidate.DefaultBranch,
			Language:      candidate.Language,
			Topics:        candidate.Topics,
			Stars:         candidate.Stars,
			Forks:         candidate.Forks,
			OpenIssues:    candidate.OpenIssues,
			SizeKB:        candidate.SizeKB,
			PushedAt:      candidate.PushedAt,
			UpdatedAt:     candidate.UpdatedAt,
			Archived:      candidate.Archived,
			Fork:          candidate.Fork,
			Score:         candidate.Score,
		})
	}
	return records
}

func repositoryQueryOptionsFromArgs(args map[string]interface{}) githubapi.RepositoryQueryOptions {
	return githubapi.RepositoryQueryOptions{
		Query:            stringArg(args, "query"),
		Terms:            stringSliceArg(args, "terms"),
		ExactTerms:       stringSliceArg(args, "exactTerms"),
		In:               stringSliceArg(args, "in"),
		Repositories:     mergeStringArgs(stringSliceArg(args, "repositories"), stringArg(args, "repository")),
		Users:            mergeStringArgs(stringSliceArg(args, "users"), stringArg(args, "user")),
		Organizations:    mergeStringArgs(stringSliceArg(args, "organizations"), stringArg(args, "organization")),
		Languages:        mergeStringArgs(stringSliceArg(args, "languages"), stringArg(args, "language")),
		Topics:           mergeStringArgs(stringSliceArg(args, "topics"), stringArg(args, "topic")),
		License:          stringArg(args, "license"),
		Visibility:       stringArg(args, "visibility"),
		ForkMode:         stringArgDefault(args, "forkMode", "exclude"),
		Archived:         boolPtrArg(args, "archived"),
		Mirror:           boolPtrArg(args, "mirror"),
		Template:         boolPtrArg(args, "template"),
		Stars:            stringArg(args, "stars"),
		Forks:            stringArg(args, "forks"),
		Followers:        stringArg(args, "followers"),
		Size:             stringArg(args, "size"),
		TopicsCount:      stringArg(args, "topicsCount"),
		HelpWantedIssues: stringArg(args, "helpWantedIssues"),
		GoodFirstIssues:  stringArg(args, "goodFirstIssues"),
		Created:          stringArg(args, "created"),
		Pushed:           stringArg(args, "pushed"),
		Sponsorable:      boolPtrArg(args, "sponsorable"),
		HasFundingFile:   boolPtrArg(args, "hasFundingFile"),
		CustomQualifiers: stringSliceArg(args, "customQualifiers"),
	}
}

func mergeStringArgs(values []string, extra string) []string {
	if text := strings.TrimSpace(extra); text != "" {
		return append(values, text)
	}
	return values
}

func normalizeToolLimit(limit int) int {
	if limit < 1 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}
