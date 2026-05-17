# GitHubCodeSearch Instructions

GitHubCodeSearch is a local MCP server for code-corpus research.

- Read `PROGRESS.md` before continuing implementation or planning. Keep it
  current after meaningful changes so future sessions can resume from the
  latest state, limits, verification, and next-work queue.
- Treat GitHub as a discovery and fetch source, not as the trusted final search
  engine for analysis.
- The local acquired corpus is the source of truth for search and evidence.
- Preserve evidence in structured results: repository, commit, path, line span,
  snippet, and classification confidence.
- Make GitHub API calls quota-efficient. Prefer one rich `corpus_discover`
  request with structured qualifiers over several narrow searches, and use
  `dryRun` to inspect `builtQuery` before spending a request.
- Keep MCP tool names strict-safe with underscores.
- Keep the public MCP surface stable; add richer behavior behind existing tools
  before adding new tools.
- Prefer small testable packages over a large command package.
- Use `scripts/deploy-codex-mcp.sh` for local Codex deployment. A clean run
  formats Go code, runs tests and vet, builds, installs the binary to
  `~/.codex/mcp-servers/github-code-search/githubcodesearch`, installs
  `skills/github-code-search` into `${CODEX_HOME:-~/.codex}/skills`, updates
  `~/.codex/config.toml`, verifies the installed server, and prints only `OK`.
- Keep the MCP initialize `instructions` and `skills/github-code-search/SKILL.md`
  aligned. Instructions should be concise runtime hints; the skill should hold
  fuller workflow guidance and limits.
- Keep `PROGRESS.md`, MCP initialize `instructions`, and the installed skill's
  guidance consistent when capabilities or limits change.
- Do not add Workshop or decompilation support until the GitHub repository
  acquisition and local search pipeline is working.
