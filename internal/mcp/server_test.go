package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pardeike/githubcodesearch/internal/config"
	"github.com/pardeike/githubcodesearch/internal/corpus"
	"github.com/pardeike/githubcodesearch/internal/util"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	server, _ := newTestServerWithPaths(t)
	return server
}

func newTestServerWithPaths(t *testing.T) (*Server, config.Paths) {
	t.Helper()
	paths, err := config.ResolvePaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(util.NewLogger("error"), paths)
	server.RegisterCoreTools()
	return server, paths
}

func TestInitialize(t *testing.T) {
	server := newTestServer(t)
	response := server.HandleMessage(&Message{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]interface{}{},
			"clientInfo":      map[string]interface{}{"name": "test", "version": "0"},
		},
	})

	if response == nil || response.Error != nil {
		t.Fatalf("response = %+v", response)
	}
	result, ok := response.Result.(InitializeResult)
	if !ok {
		t.Fatalf("result type = %T", response.Result)
	}
	if result.ServerInfo.Name != "githubcodesearch" {
		t.Fatalf("server name = %q", result.ServerInfo.Name)
	}
	if result.ServerInfo.Title != "GitHub Code Search" {
		t.Fatalf("server title = %q", result.ServerInfo.Title)
	}
	if result.Capabilities.Tools == nil {
		t.Fatal("tools capability missing")
	}
	if !strings.Contains(result.Instructions, "dryRun:true") {
		t.Fatalf("instructions do not mention dryRun: %q", result.Instructions)
	}
	if result.Meta["instructionsVersion"] != float64(1) && result.Meta["instructionsVersion"] != 1 {
		t.Fatalf("instructionsVersion = %v", result.Meta["instructionsVersion"])
	}
}

func TestToolsListStableSurface(t *testing.T) {
	server := newTestServer(t)
	response := server.HandleMessage(&Message{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	if response == nil || response.Error != nil {
		t.Fatalf("response = %+v", response)
	}
	result, ok := response.Result.(ToolsListResult)
	if !ok {
		t.Fatalf("result type = %T", response.Result)
	}

	got := make([]string, 0, len(result.Tools))
	for _, tool := range result.Tools {
		got = append(got, tool.Name)
	}
	want := []string{
		"code_search",
		"corpus_acquire",
		"corpus_discover",
		"corpus_status",
		"evidence_get",
		"harmony_find_patches",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

func TestCorpusStatusTool(t *testing.T) {
	server := newTestServer(t)
	response := server.HandleMessage(&Message{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name": "corpus_status",
		},
	})
	if response == nil || response.Error != nil {
		t.Fatalf("response = %+v", response)
	}
	result, ok := response.Result.(*ToolResult)
	if !ok {
		t.Fatalf("result type = %T", response.Result)
	}
	if result.IsError {
		t.Fatalf("result is error: %+v", result)
	}
	if result.StructuredContent["repoCount"] != 0 {
		t.Fatalf("repoCount = %v", result.StructuredContent["repoCount"])
	}
}

func TestImplementedToolsReturnStructuredResultsWithoutCorpus(t *testing.T) {
	server := newTestServer(t)
	calls := []map[string]interface{}{
		{"name": "code_search", "arguments": map[string]interface{}{"query": "TickManager.DoSingleTick"}},
		{"name": "harmony_find_patches", "arguments": map[string]interface{}{"targetType": "Verse.TickManager", "targetMethod": "DoSingleTick"}},
	}

	for _, call := range calls {
		response := server.HandleMessage(&Message{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: call})
		if response == nil || response.Error != nil {
			t.Fatalf("%s response = %+v", call["name"], response)
		}
		result, ok := response.Result.(*ToolResult)
		if !ok {
			t.Fatalf("%s result type = %T", call["name"], response.Result)
		}
		if result.StructuredContent["implemented"] != true {
			t.Fatalf("%s implemented = %v", call["name"], result.StructuredContent["implemented"])
		}
	}
}

func TestAcquireSearchEvidenceAndHarmonyFlow(t *testing.T) {
	server, paths := newTestServerWithPaths(t)
	sourceRepo := createFixtureRepo(t)

	store, err := corpus.OpenStore(paths.MetadataDB)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertCandidate(corpus.CandidateRecord{
		ID:            "github:fixture/mod",
		Source:        "github",
		FullName:      "fixture/mod",
		CloneURL:      sourceRepo,
		DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertCandidate(corpus.CandidateRecord{
		ID:            "github:fixture/mod-fork",
		Source:        "github",
		FullName:      "fixture/mod-fork",
		CloneURL:      sourceRepo,
		DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	acquire := callTool(t, server, "corpus_acquire", map[string]interface{}{
		"candidateIds": []interface{}{"github:fixture/mod", "github:fixture/mod-fork"},
		"maxRepos":     2,
	})
	if acquire.StructuredContent["implemented"] != true {
		t.Fatalf("acquire implemented = %v", acquire.StructuredContent["implemented"])
	}
	results, ok := acquire.StructuredContent["results"].([]corpus.AcquiredRepository)
	if !ok || len(results) != 2 {
		t.Fatalf("acquire results = %#v", acquire.StructuredContent["results"])
	}
	if results[0].CommitSHA == "" {
		t.Fatalf("commit missing in %+v", results[0])
	}

	searchResult := callTool(t, server, "code_search", map[string]interface{}{
		"query": "DoSingleTick",
		"mode":  "literal",
		"limit": 5,
	})
	hits, ok := searchResult.StructuredContent["hits"].([]corpus.EvidenceHit)
	if !ok || len(hits) == 0 {
		t.Fatalf("search hits = %#v", searchResult.StructuredContent["hits"])
	}
	if hits[0].Repository != "fixture/mod" || hits[0].Path != "Source/Patches.cs" {
		t.Fatalf("unexpected search hit = %+v", hits[0])
	}

	evidence := callTool(t, server, "evidence_get", map[string]interface{}{
		"hitId":        hits[0].ID,
		"contextLines": 2,
	})
	if evidence.StructuredContent["found"] != true {
		t.Fatalf("evidence found = %v", evidence.StructuredContent["found"])
	}
	if !strings.Contains(evidence.StructuredContent["contextSnippet"].(string), "DoSingleTick") {
		t.Fatalf("context = %q", evidence.StructuredContent["contextSnippet"])
	}

	harmonyResult := callTool(t, server, "harmony_find_patches", map[string]interface{}{
		"targetType":   "Verse.TickManager",
		"targetMethod": "DoSingleTick",
		"patchKind":    "Prefix",
		"skipOriginal": true,
	})
	patches, ok := harmonyResult.StructuredContent["hits"].([]corpus.EvidenceHit)
	if !ok || len(patches) != 2 {
		t.Fatalf("patch hits = %#v", harmonyResult.StructuredContent["hits"])
	}
	seenRepos := map[string]bool{}
	for _, patch := range patches {
		seenRepos[patch.Repository] = true
		if patch.Classification["skipOriginal"] != "conditional" {
			t.Fatalf("classification = %#v", patch.Classification)
		}
	}
	if !seenRepos["fixture/mod"] || !seenRepos["fixture/mod-fork"] {
		t.Fatalf("patch repositories = %#v", seenRepos)
	}
}

func TestCorpusDiscoverDryRunBuildsRichGitHubQuery(t *testing.T) {
	server := newTestServer(t)
	response := server.HandleMessage(&Message{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name": "corpus_discover",
			"arguments": map[string]interface{}{
				"query":      "rimworld harmony",
				"terms":      []interface{}{"TickManager"},
				"exactTerms": []interface{}{"DoSingleTick Prefix"},
				"language":   "C#",
				"topic":      "rimworld",
				"stars":      ">=5",
				"pushed":     ">=2024-01-01",
				"forkMode":   "include",
				"archived":   false,
				"sort":       "stars",
				"order":      "desc",
				"limit":      100,
				"dryRun":     true,
			},
		},
	})
	if response == nil || response.Error != nil {
		t.Fatalf("response = %+v", response)
	}
	result, ok := response.Result.(*ToolResult)
	if !ok {
		t.Fatalf("result type = %T", response.Result)
	}
	if result.StructuredContent["implemented"] != true {
		t.Fatalf("implemented = %v", result.StructuredContent["implemented"])
	}
	if result.StructuredContent["requestSpent"] != false {
		t.Fatalf("requestSpent = %v", result.StructuredContent["requestSpent"])
	}
	want := `rimworld harmony TickManager "DoSingleTick Prefix" language:C# topic:rimworld stars:>=5 pushed:>=2024-01-01 fork:true archived:false`
	if result.StructuredContent["builtQuery"] != want {
		t.Fatalf("builtQuery = %q, want %q", result.StructuredContent["builtQuery"], want)
	}
}

func TestServeStdioNewlineSmoke(t *testing.T) {
	server := newTestServer(t)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"corpus_status","arguments":{}}}`,
		"",
	}, "\n")
	var output bytes.Buffer
	if err := server.ServeStdio(context.Background(), strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("output lines = %d: %q", len(lines), output.String())
	}
	var msg Message
	if err := json.Unmarshal([]byte(lines[2]), &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Error != nil {
		t.Fatalf("response error = %+v", msg.Error)
	}
}

func callTool(t *testing.T, server *Server, name string, args map[string]interface{}) *ToolResult {
	t.Helper()
	response := server.HandleMessage(&Message{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      name,
			"arguments": args,
		},
	})
	if response == nil || response.Error != nil {
		t.Fatalf("%s response = %+v", name, response)
	}
	result, ok := response.Result.(*ToolResult)
	if !ok {
		t.Fatalf("%s result type = %T", name, response.Result)
	}
	if result.IsError {
		t.Fatalf("%s returned error result: %+v", name, result)
	}
	return result
}

func createFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "source")
	if err := os.MkdirAll(filepath.Join(dir, "Source"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "Source", "Patches.cs"), `using HarmonyLib;
using Verse;

[HarmonyPatch(typeof(TickManager), nameof(TickManager.DoSingleTick))]
public static class TickManager_DoSingleTick_Patch
{
    [HarmonyPrefix]
    public static bool Prefix()
    {
        if (System.DateTime.Now.Ticks > 0)
        {
            return false;
        }
        return true;
    }
}
`)
	runGitForTest(t, dir, "init", "-b", "main")
	runGitForTest(t, dir, "config", "user.name", "GitHubCodeSearch Test")
	runGitForTest(t, dir, "config", "user.email", "githubcodesearch@example.invalid")
	runGitForTest(t, dir, "add", ".")
	runGitForTest(t, dir, "commit", "-m", "fixture")
	return dir
}

func writeFile(t *testing.T, path string, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGitForTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, output)
	}
}
