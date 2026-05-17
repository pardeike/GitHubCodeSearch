# GitHubCodeSearch

GitHubCodeSearch is a local MCP server for building a practical code research
pipeline over GitHub-hosted source. The current implementation:

1. Discovers candidate repositories from GitHub metadata.
2. Persists discovery metadata in SQLite.
3. Acquires selected repositories into a local working-tree cache.
4. Searches acquired code locally with ripgrep.
5. Returns evidence-backed hits with repository, commit, path, line span, and
   snippet.
6. Runs a pragmatic C# Harmony patch analyzer with Prefix skip-original
   classification.

GitHub is used for discovery and fetching. The local acquired corpus is the
source of truth for code evidence.

`example-config.json` shows the config shape. The server resolves paths and
loads config from `~/.githubcodesearch/config.json` when present.

## Quick Start

```bash
go test ./...
go run ./cmd/githubcodesearch version
go run ./cmd/githubcodesearch server
```

## Deploy For Codex

```bash
scripts/deploy-codex-mcp.sh
```

The deploy script formats Go code, runs tests and vet, builds the server,
installs it to `~/.codex/mcp-servers/github-code-search/githubcodesearch`,
installs the companion Codex skill to
`${CODEX_HOME:-~/.codex}/skills/github-code-search`, updates
`~/.codex/config.toml`, smoke-tests the installed MCP server, verifies the
Codex MCP entry, and prints only `OK` on success.

To install only the skill:

```bash
scripts/install-codex-skill.sh
```

HTTP mode is also available for local testing:

```bash
go run ./cmd/githubcodesearch server http --addr localhost:8080
curl http://localhost:8080/health
```

## Codex MCP Config

```toml
[mcp_servers.github-code-search]
command = "/Users/ap/.codex/mcp-servers/github-code-search/githubcodesearch"
args = ["server"]
```

## GitHub Discovery

`corpus_discover` builds one rich GitHub repository-search request so expensive
discovery intent is packed into a single quota hit. Use `dryRun` first to see
the exact query without calling GitHub:

```json
{
  "query": "rimworld harmony",
  "terms": ["TickManager"],
  "exactTerms": ["DoSingleTick Prefix"],
  "in": ["name", "description", "readme", "topics"],
  "languages": ["C#"],
  "topics": ["rimworld"],
  "stars": ">=5",
  "pushed": ">=2024-01-01",
  "forkMode": "include",
  "archived": false,
  "sort": "stars",
  "order": "desc",
  "limit": 100,
  "dryRun": true
}
```

Supported structured qualifiers include singular and array forms for
`repository`/`repositories`, `user`/`users`,
`organization`/`organizations`, `language`/`languages`, and
`topic`/`topics`, plus `license`, `visibility`, `forkMode`, `archived`,
`mirror`, `template`, `stars`, `forks`, `followers`, `size`, `topicsCount`,
`helpWantedIssues`, `goodFirstIssues`, `created`, `pushed`, `sponsorable`,
`hasFundingFile`, and `customQualifiers` for raw GitHub search tokens not
modeled yet. `sort`, `order`, `page`, `limit`, and `includeTextMatches` map to
GitHub Search API request parameters.

## Tools

- `corpus_status` - Report local config/cache paths and backend status.
- `corpus_discover` - Discover GitHub repositories with rich structured
  repository-search qualifiers, and persist returned candidates.
- `corpus_acquire` - Clone or refresh selected candidates into the local
  corpus.
- `code_search` - Search acquired working trees locally with literal or regexp
  mode, repo/path filters, stable hit IDs, and line-level snippets.
- `harmony_find_patches` - Find C# Harmony patches targeting a type/method and
  classify Prefix skip behavior as `always`, `conditional`, `never`, or
  `unknown`.
- `evidence_get` - Retrieve exact local evidence snippets for a prior search or
  analyzer hit ID.

All tool names use strict-safe MCP names.

## Local Corpus

Default paths:

```text
~/.githubcodesearch/config.json
~/.githubcodesearch/cache/repos
~/.githubcodesearch/cache/zoekt
~/.githubcodesearch/cache/metadata.sqlite
```

`corpus_acquire` uses normal shallow working-tree clones so the first local
search backend can inspect files directly. Zoekt remains a planned indexing
backend; the implemented backend is currently ripgrep over acquired working
trees.

## MCP Guidance Surface

The server returns protocol `instructions` in the initialize response so MCP
clients can pass workflow guidance to the model. The initialize result also
includes `_meta` with implemented-tool status, known limits, and the companion
skill install hint. This guidance is intentionally short; the fuller Codex
workflow lives in [skills/github-code-search/SKILL.md](skills/github-code-search/SKILL.md).
