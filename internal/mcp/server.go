package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"github.com/pardeike/githubcodesearch/internal/config"
	"github.com/pardeike/githubcodesearch/internal/util"
	"github.com/pardeike/githubcodesearch/internal/version"
)

const ProtocolVersion = "2025-06-18"

const ServerInstructions = `GitHubCodeSearch is a local MCP server for quota-efficient GitHub repository discovery and local evidence-backed code search.

Use this workflow:
1. Call corpus_status first to check which tools are implemented and where the local corpus will live.
2. For repository discovery, call corpus_discover with rich structured qualifiers in one request. Prefer dryRun:true first to inspect builtQuery without spending GitHub Search API quota.
3. Pack intent into one discovery call: query/terms/exactTerms, language/languages, topic/topics, organization/organizations, stars, pushed, forkMode, archived, sort, order, limit, page, and customQualifiers.
4. Treat corpus_discover as repository metadata discovery only. It does not prove code-level matches; acquire candidates before making evidence claims.
5. Use corpus_acquire to clone or refresh selected candidates into the local corpus, then code_search for line-level local evidence.
6. Use evidence_get on returned hit IDs to retrieve auditable local snippets. Use harmony_find_patches for pragmatic C# Harmony patch detection and Prefix skip-original classification.

Limits: GitHub repository search is still rate-limited by GitHub; dryRun does not spend a request; limit maps to per_page and is capped at 100; local search currently uses acquired working trees with ripgrep while Zoekt remains deferred; a fresh Codex session may be required after tool schema changes.`

const (
	errorParse          = -32700
	errorInvalidRequest = -32600
	errorMethodNotFound = -32601
	errorInvalidParams  = -32602
	errorInternal       = -32603
)

type ToolHandler struct {
	Tool    Tool
	Handler func(args map[string]interface{}) (*ToolResult, error)
}

type Server struct {
	log   util.Logger
	paths config.Paths
	mu    sync.RWMutex
	tools map[string]*ToolHandler
}

func NewServer(log util.Logger, paths config.Paths) *Server {
	return &Server{
		log:   log,
		paths: paths,
		tools: make(map[string]*ToolHandler),
	}
}

func (s *Server) RegisterTool(tool Tool, handler func(args map[string]interface{}) (*ToolResult, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools[tool.Name] = &ToolHandler{Tool: tool, Handler: handler}
}

func (s *Server) Tools() []Tool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	names := make([]string, 0, len(s.tools))
	for name := range s.tools {
		names = append(names, name)
	}
	sort.Strings(names)

	tools := make([]Tool, 0, len(names))
	for _, name := range names {
		tools = append(tools, s.tools[name].Tool)
	}
	return tools
}

func (s *Server) HandleMessage(msg *Message) *Message {
	if msg.JSONRPC != "" && msg.JSONRPC != "2.0" {
		return NewError(msg.ID, errorInvalidRequest, "jsonrpc must be 2.0", nil)
	}

	switch msg.Method {
	case "initialize":
		return NewResponse(msg.ID, InitializeResult{
			ProtocolVersion: ProtocolVersion,
			Capabilities: ServerCapabilities{
				Tools: &ToolsCapability{ListChanged: false},
			},
			ServerInfo: ServerInfo{
				Name:    "githubcodesearch",
				Title:   "GitHub Code Search",
				Version: version.Get(),
			},
			Instructions: ServerInstructions,
			Meta: map[string]interface{}{
				"instructionsVersion": 1,
				"skill": map[string]interface{}{
					"name":        "github-code-search",
					"repoPath":    "skills/github-code-search",
					"installHint": "Run scripts/install-codex-skill.sh or scripts/deploy-codex-mcp.sh, then restart Codex so the skill and MCP schema are loaded.",
				},
				"implementedTools": map[string]interface{}{
					"corpus_status":        true,
					"corpus_discover":      true,
					"corpus_acquire":       true,
					"code_search":          true,
					"harmony_find_patches": true,
					"evidence_get":         true,
				},
				"limits": []string{
					"corpus_discover uses GitHub repository search, not GitHub code search.",
					"dryRun builds the query without spending GitHub API quota.",
					"Repository discovery results are leads; code_search and harmony_find_patches operate on acquired local repositories.",
					"Local search currently uses ripgrep over working-tree clones; Zoekt indexing is still deferred.",
					"Tool schema changes generally require a fresh Codex session.",
				},
			},
		})
	case "notifications/initialized":
		return nil
	case "tools/list":
		return NewResponse(msg.ID, ToolsListResult{Tools: s.Tools()})
	case "tools/call":
		return s.handleToolCall(msg)
	case "":
		return NewError(msg.ID, errorInvalidRequest, "missing method", nil)
	default:
		return NewError(msg.ID, errorMethodNotFound, fmt.Sprintf("method not found: %s", msg.Method), nil)
	}
}

func (s *Server) handleToolCall(msg *Message) *Message {
	params, err := decodeParams[ToolCallParams](msg.Params)
	if err != nil {
		return NewError(msg.ID, errorInvalidParams, "invalid tools/call params", err.Error())
	}
	if params.Name == "" {
		return NewError(msg.ID, errorInvalidParams, "tool name is required", nil)
	}

	s.mu.RLock()
	handler, exists := s.tools[params.Name]
	s.mu.RUnlock()
	if !exists {
		return NewError(msg.ID, errorInvalidParams, fmt.Sprintf("unknown tool: %s", params.Name), nil)
	}

	args := params.Arguments
	if args == nil {
		args = map[string]interface{}{}
	}

	result, err := handler.Handler(args)
	if err != nil {
		s.log.Errorw("tool failed", "tool", params.Name, "error", err)
		return NewError(msg.ID, errorInternal, err.Error(), nil)
	}
	if result == nil {
		result = &ToolResult{}
	}
	return NewResponse(msg.ID, result)
}

func decodeParams[T any](raw interface{}) (T, error) {
	var out T
	if raw == nil {
		return out, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	return out, err
}
