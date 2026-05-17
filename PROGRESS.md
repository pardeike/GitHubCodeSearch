# GitHubCodeSearch Progress

Last updated: 2026-05-17

This file is the handoff point for future Codex sessions. Read it before
continuing implementation.

## Goal

Build a professional local MCP server that makes broad GitHub-hosted code
research practical for agents:

1. Discover candidate repositories through GitHub metadata and API calls.
2. Acquire selected repositories into a local corpus.
3. Index/search acquired code locally without depending on GitHub code search,
   browser auth, or fragile web sessions.
4. Return evidence-backed answers with repository, commit, path, line span,
   snippet, and classification.
5. Add domain analyzers such as RimWorld Harmony patch detection, including
   boolean Prefix skip-original classification.

Core principle: GitHub is a discovery and fetch source. The local corpus is the
source of truth for code evidence.

## Current State

The project is a Go MCP server in `/Users/ap/Projects/GitHubCodeSearch`.

Implemented:

- Stdio MCP server with JSON-RPC framing.
- Basic HTTP mode for local health/testing.
- Stable MCP tools:
  - `corpus_status`
  - `corpus_discover`
  - `corpus_acquire`
  - `code_search`
  - `harmony_find_patches`
  - `evidence_get`
- `corpus_status` reports paths, backend status, stable tool surface, and
  implemented-tool state.
- `corpus_discover` is implemented for GitHub repository search.
- Rich GitHub repository-search query builder:
  - free-form `query`
  - `terms`, `exactTerms`
  - `in`
  - `repository` / `repositories`
  - `user` / `users`
  - `organization` / `organizations`
  - `language` / `languages`
  - `topic` / `topics`
  - `license`, `visibility`, `forkMode`
  - `archived`, `mirror`, `template`
  - `stars`, `forks`, `followers`, `size`, `topicsCount`
  - `helpWantedIssues`, `goodFirstIssues`
  - `created`, `pushed`
  - `sponsorable`, `hasFundingFile`
  - `customQualifiers`
  - `limit`, `page`, `sort`, `order`, `includeTextMatches`
  - `dryRun`
- `dryRun:true` builds and returns `builtQuery` without spending GitHub quota.
- GitHub API token env is loaded from `~/.githubcodesearch/config.json`;
  default token env is `GITHUB_TOKEN`.
- MCP initialize response includes useful `instructions` and `_meta`:
  - implemented tool status
  - known limits
  - companion skill install hint
- Repo-local Codex skill exists at `skills/github-code-search`.
- Skill install script exists at `scripts/install-codex-skill.sh`.
- Deployment script exists at `scripts/deploy-codex-mcp.sh`.
- SQLite metadata persistence at `~/.githubcodesearch/cache/metadata.sqlite`.
- `corpus_discover` persists discovery runs and candidate repository metadata.
- `corpus_acquire` resolves candidate IDs, clones or refreshes shallow working
  trees under the repo cache, records resolved commits, and returns structured
  per-repo acquisition results.
- `code_search` searches acquired working trees locally with ripgrep, supports
  literal/regexp modes plus repo/path filters, stores stable hit IDs, and
  returns repository, commit, path, line span, snippet, and local path.
- `evidence_get` retrieves context snippets for prior hit IDs from local cached
  files.
- `harmony_find_patches` performs pragmatic C# text analysis for common
  Harmony attribute and manual patch forms, including Prefix skip-original
  classification (`always`, `conditional`, `never`, `unknown`).
- `harmony_find_patches` deduplicates hits per repository, path, line span, and
  source so identical forks do not collapse into one result.
- `EXAMPLE.md` documents a real test research pass for RimWorld mods patching
  `TickManager.DoSingleTick`, including discovery/acquisition/search tool calls
  and audited evidence IDs.

Deferred:

- Zoekt indexing. The current implemented search backend is ripgrep over
  acquired working trees.
- Workshop, decompilation, and RimWorld-specific mod metadata sources.

## Installed Local Integration

Codex MCP config entry:

```toml
[mcp_servers.github-code-search]
command = "/Users/ap/.codex/mcp-servers/github-code-search/githubcodesearch"
args = ["server"]
```

Installed MCP binary:

```text
/Users/ap/.codex/mcp-servers/github-code-search/githubcodesearch
```

Installed Codex skill:

```text
/Users/ap/.codex/skills/github-code-search/SKILL.md
```

Default corpus/config paths:

```text
~/.githubcodesearch/config.json
~/.githubcodesearch/cache/repos
~/.githubcodesearch/cache/zoekt
~/.githubcodesearch/cache/metadata.sqlite
```

Use the deploy script after code or skill changes:

```bash
scripts/deploy-codex-mcp.sh
```

Successful deployment prints only:

```text
OK
```

The deploy script currently formats Go code, runs tests and vet, builds the
server, installs the binary, installs the skill, updates Codex MCP config,
smoke-tests the installed MCP server, verifies `instructions` and `_meta`, and
checks `codex mcp get github-code-search`.

## Current Tool Semantics

`corpus_status`

- Safe first call.
- Shows implemented tools, local paths, discovered/acquired/searchable corpus
  counts, ripgrep backend status, and deferred Zoekt status.

`corpus_discover`

- Uses GitHub REST repository search.
- Returns candidate repositories.
- Persists discovery runs and returned candidates in SQLite.
- Packs rich qualifiers into one GitHub search request.
- `dryRun:true` returns `builtQuery` and `requestSpent:false`.
- Non-dry-run requests are still GitHub API calls and can hit GitHub search
  limits.
- Discovery results are leads, not final evidence.

`corpus_acquire`

- Accepts candidate IDs from discovery, plus direct `github:owner/repo` IDs.
- Resolves candidate metadata from SQLite when available.
- Clones or refreshes shallow working-tree clones under
  `~/.githubcodesearch/cache/repos/github/<owner>/<repo>`.
- Records path, commit SHA, status, size, timestamp, and error text if any.
- Avoids recloning existing working trees and respects `maxRepos`; `maxBytes`
  is applied before clone when GitHub size metadata is available.

`code_search`

- Uses ripgrep over acquired working-tree clones.
- Supports literal and regexp modes, repo filters, path filters, and result
  limits.
- Stores stable hit IDs in SQLite for later `evidence_get`.
- Returns repository, commit, path, local path, line span, snippet, and
  confidence.

`harmony_find_patches`

- Scans acquired `.cs` files.
- Detects common `[HarmonyPatch]` / `[HarmonyPrefix]` attribute forms and
  manual `.Patch(...)` windows.
- Classifies Prefix skip behavior as `always`, `conditional`, `never`, or
  `unknown`.
- Returns evidence-backed hits with stable IDs and classification confidence.

`evidence_get`

- Retrieves exact hit metadata and context snippets from local cached files.
- Returns repository, commit, path, line span, snippet, classification, and
  context range.

## Known Limits

- GitHub repository search is not code search.
- GitHub API search is still rate-limited.
- GitHub repository search `limit` maps to `per_page` and is capped at 100.
- GitHub repository search can only discover likely source repos; it cannot
  prove call sites or patch behavior.
- Running Codex sessions may not pick up new MCP tools or schema changes until
  restarted.
- Replacing the installed stdio binary does not update an already-running child
  process.
- Local search currently depends on `rg` being available on PATH.
- Harmony analysis is pragmatic text analysis, not a full C# semantic parser;
  returned classifications should be audited from the evidence snippets.
- Current project is not a git repo, so installed versions report
  `0.0.0-dev (unknown)`.
- The local skill validator requires PyYAML; base Python on this machine did
  not have it installed. A temporary venv with `PyYAML` works.
- Harmony analyzer context windows can still produce false positives when an
  unrelated Prefix is near a matching target patch. Use `evidence_get` before
  treating analyzer classifications as final.

## Verification So Far

Known passing checks:

```bash
go test ./...
go vet ./...
scripts/install-codex-skill.sh
scripts/deploy-codex-mcp.sh
```

Manual installed-binary smoke checks have verified:

- MCP initialize works.
- `tools/list` works.
- initialize result includes `instructions`.
- initialize result includes `_meta`.
- installed skill exists under `~/.codex/skills/github-code-search`.

Additional targeted check from the `TickManager.DoSingleTick` example pass:

```bash
go test ./internal/mcp -run TestAcquireSearchEvidenceAndHarmonyFlow -v
```

That test now covers acquiring the same fixture as two repositories and expects
both `harmony_find_patches` hits to remain visible.

## Design Invariants

- Keep MCP tool names strict-safe with underscores.
- Keep the public MCP surface stable where possible; add richer behavior behind
  existing tools before adding new tools.
- Preserve evidence in structured results:
  - repository
  - commit
  - path
  - line span
  - snippet
  - classification confidence
- Keep GitHub calls quota-efficient. Prefer one rich `corpus_discover` request
  over multiple narrow requests.
- Use structured APIs/parsers where practical.
- When adding Workshop or decompilation support, keep source provenance explicit
  and preserve the local-corpus evidence contract.
- Keep MCP initialize `instructions`, `skills/github-code-search/SKILL.md`, and
  this file aligned.

## Completed Implementation

### 1. Metadata Persistence

- SQLite metadata is implemented at `~/.githubcodesearch/cache/metadata.sqlite`.
- Tables cover:
  - discovered repositories
  - discovery runs
  - candidate IDs
  - acquisition status
  - search/analyzer hits
- Stored fields include:
  - owner/name
  - clone URL
  - default branch
  - pushed/updated timestamps
  - topics/language/stars
  - discovery query and timestamp
  - current acquisition path
  - resolved commit SHA after fetch

### 2. Repository Acquisition

- Accept candidate IDs from `corpus_discover`.
- Resolve candidates from metadata.
- Clone or fetch repositories into `~/.githubcodesearch/cache/repos`.
- Avoid recloning when a repo already exists.
- Record the resolved commit SHA.
- Respect `maxRepos` and `maxBytes` where practical.
- Return structured acquisition results per repo:
  - candidate ID
  - full name
  - path
  - commit
  - status
  - error if any
- Uses normal shallow working-tree clones to make `rg` search and evidence
  snippets simple.

### 3. Local Search Backend

- Literal and regexp modes.
- Repo and path filters.
- Limit handling.
- Stable hit IDs.
- Return local path, repo, commit, line number/span, and snippet.
- Never depend on GitHub code search for final evidence.
- Zoekt remains deferred until evidence IDs and acquisition behavior have had
  more runtime use.

### 4. Evidence Retrieval

- Accept a stable hit ID returned by `code_search` or analyzers.
- Return exact repo, commit, path, line span, and snippet.
- Prefer local cached files.
- Include enough context lines to audit the classification.

### 5. Harmony Patch Analyzer

Target use case:

```json
{
  "targetType": "Verse.TickManager",
  "targetMethod": "DoSingleTick",
  "patchKind": "Prefix",
  "skipOriginal": true
}
```

Analyzer should detect at least:

- Attribute patch forms:
  - `[HarmonyPatch(typeof(TickManager), nameof(TickManager.DoSingleTick))]`
  - `[HarmonyPatch(typeof(TickManager), "DoSingleTick")]`
  - split class/method attributes
- Manual `harmony.Patch(...)` calls.
- Common wrapper APIs if encountered in RimWorld mods.
- Prefix method return type:
  - `bool Prefix(...)`
  - expression-bodied bool Prefix
  - wrapper/helper Prefix naming
- Skip behavior:
  - always skip
  - conditional skip
  - never skip
  - unknown

First implementation is pragmatic C# text/regex analysis and is covered by a
local git fixture test. Later, consider a C# parser if false positives become
costly.

Known real examples from the exploratory run that should become fixtures later:

- `cseelhoff/RimThreaded`: custom wrapper Prefix patch on
  `TickManager.DoSingleTick`, returns `false`.
- `AndersonHK/DTimeControl`: bool Prefix on `TickManager.DoSingleTick`, calls
  `TimeControlBase.TickManagerTick(__instance)`, returns `false`.
- `bnelz/Multiplayer`: `DoSingleTickShortcut` boolean Prefix can return
  `false`.
- `YaBoiBoots/Minecraft-Servers`: manual patch with `DoSingleTick_Prefix()`
  returning `false` conditionally.
- `pardeike/NoPauseChallenge`: bool Prefix can skip when cutscene map is set.

These were gathered before the tool existed. Reacquire and verify from source
before treating them as current facts.

## Planned Work

### 1. Zoekt Indexing

Add Zoekt once the ripgrep-backed evidence flow has had enough runtime use:

- Build/update indexes for acquired commits.
- Keep `code_search` hit IDs stable across backend changes.
- Preserve local file context for `evidence_get`.
- Report both index freshness and working-tree availability in `corpus_status`.

### 2. Real-World Harmony Fixture Expansion

Reacquire the known example repositories above and turn the confirmed current
forms into fixtures. Keep false-positive and false-negative examples so the
text analyzer can be replaced or tightened without losing coverage.

### 3. Hot Redeploy / Daemon Mode

Current stdio deployment is reliable but schema changes need Codex restart.

Potential future improvement:

- Run `githubcodesearch server http` as a local daemon.
- Manage it with `launchctl` or a small supervisor.
- Configure Codex to a stable local HTTP MCP endpoint.
- Deploy script restarts daemon and smoke-tests `/health` plus MCP initialize.

Tool schema changes will still usually require a fresh Codex session.

### 4. Source Expansion

Now that the GitHub acquisition/search path works, possible source expansion
areas are:

- Steam Workshop source/package acquisition.
- Decompilation integration.
- RimWorld-specific mod metadata loaders.

When adding non-GitHub sources, keep evidence provenance explicit.

## Suggested Next Session Start

After restarting Codex in this repo:

1. Confirm the `github-code-search` skill is available or read
   `skills/github-code-search/SKILL.md`.
2. Call `corpus_status` through the MCP server.
3. Use `corpus_discover` with `dryRun:true` to validate the richer schema is
   active.
4. If a code research task is active, run `corpus_discover`, then
   `corpus_acquire`, then `code_search` or `harmony_find_patches`, and audit
   selected hits with `evidence_get`.
5. If continuing implementation, the next valuable slices are Zoekt indexing,
   real-world Harmony fixture expansion, or daemonized hot redeploy.

Suggested dry run:

```json
{
  "query": "rimworld harmony",
  "terms": ["TickManager"],
  "exactTerms": ["DoSingleTick Prefix"],
  "in": ["name", "description", "readme", "topics"],
  "language": "C#",
  "topic": "rimworld",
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
