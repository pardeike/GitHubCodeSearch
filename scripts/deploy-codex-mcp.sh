#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

SERVER_NAME="${GITHUBCODESEARCH_MCP_NAME:-github-code-search}"
INSTALL_ROOT="${GITHUBCODESEARCH_MCP_INSTALL_ROOT:-${HOME}/.codex/mcp-servers}"
INSTALL_DIR="${GITHUBCODESEARCH_MCP_INSTALL_DIR:-${INSTALL_ROOT}/${SERVER_NAME}}"
INSTALL_BIN="${INSTALL_DIR}/githubcodesearch"
CODEX_CONFIG="${CODEX_CONFIG_PATH:-${HOME}/.codex/config.toml}"
SKILL_INSTALL_SCRIPT="${PROJECT_ROOT}/scripts/install-codex-skill.sh"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

fail_step() {
	local label="$1"
	local log_file="$2"
	printf 'ERROR: %s failed\n' "${label}" >&2
	if [[ -s "${log_file}" ]]; then
		cat "${log_file}" >&2
	fi
	exit 1
}

run_step() {
	local label="$1"
	shift
	local log_file="${TMP_DIR}/${label//[^A-Za-z0-9_.-]/_}.log"
	if ! "$@" >"${log_file}" 2>&1; then
		fail_step "${label}" "${log_file}"
	fi
}

toml_escape() {
	printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

format_go() {
	cd "${PROJECT_ROOT}"
	find . -name '*.go' -type f -print0 | xargs -0 gofmt -w
}

test_go() {
	cd "${PROJECT_ROOT}"
	go test ./...
}

vet_go() {
	cd "${PROJECT_ROOT}"
	go vet ./...
}

build_server() {
	cd "${PROJECT_ROOT}"
	local version commit build_date ldflags output
	version="$(git -C "${PROJECT_ROOT}" describe --tags --always --dirty 2>/dev/null || printf '0.0.0-dev')"
	commit="$(git -C "${PROJECT_ROOT}" rev-parse --short HEAD 2>/dev/null || printf 'unknown')"
	build_date="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
	output="${TMP_DIR}/githubcodesearch"
	ldflags="-s -w"
	ldflags="${ldflags} -X github.com/pardeike/githubcodesearch/internal/version.version=${version}"
	ldflags="${ldflags} -X github.com/pardeike/githubcodesearch/internal/version.commit=${commit}"
	ldflags="${ldflags} -X github.com/pardeike/githubcodesearch/internal/version.buildDate=${build_date}"
	go build -trimpath -ldflags "${ldflags}" -o "${output}" ./cmd/githubcodesearch
}

install_server() {
	mkdir -p "${INSTALL_DIR}"
	install -m 0755 "${TMP_DIR}/githubcodesearch" "${INSTALL_BIN}"
}

install_skill() {
	"${SKILL_INSTALL_SCRIPT}" >/dev/null
}

update_codex_config() {
	mkdir -p "$(dirname -- "${CODEX_CONFIG}")"
	touch "${CODEX_CONFIG}"

	local section command_line args_line tmp_config escaped_bin
	section="[mcp_servers.${SERVER_NAME}]"
	escaped_bin="$(toml_escape "${INSTALL_BIN}")"
	command_line="command = \"${escaped_bin}\""
	args_line='args = ["server"]'
	tmp_config="${TMP_DIR}/config.toml"

	if grep -qxF "${section}" "${CODEX_CONFIG}"; then
		awk \
			-v section="${section}" \
			-v command_line="${command_line}" \
			-v args_line="${args_line}" '
function flush_missing() {
	if (inside) {
		if (!saw_command) {
			print command_line
		}
		if (!saw_args) {
			print args_line
		}
	}
}

$0 == section {
	flush_missing()
	print $0
	inside = 1
	saw_command = 0
	saw_args = 0
	next
}

inside && /^\[/ {
	flush_missing()
	inside = 0
	print $0
	next
}

inside && /^[[:space:]]*command[[:space:]]*=/ {
	print command_line
	saw_command = 1
	next
}

inside && /^[[:space:]]*args[[:space:]]*=/ {
	print args_line
	saw_args = 1
	next
}

{
	print $0
}

END {
	flush_missing()
}
' "${CODEX_CONFIG}" >"${tmp_config}"
	else
		cat "${CODEX_CONFIG}" >"${tmp_config}"
		printf '\n%s\n%s\n%s\n' "${section}" "${command_line}" "${args_line}" >>"${tmp_config}"
	fi

	if ! cmp -s "${tmp_config}" "${CODEX_CONFIG}"; then
		install -m 0600 "${tmp_config}" "${CODEX_CONFIG}"
	fi
}

verify_binary() {
	"${INSTALL_BIN}" version >/dev/null
}

verify_mcp_smoke() {
	local output
	output="$(
		printf '%s\n' \
			'{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"deploy-smoke","version":"0"}}}' \
			'{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}' \
			'{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' |
			"${INSTALL_BIN}" server --log-level error
	)"
	printf '%s' "${output}" | grep -q '"tools"'
	printf '%s' "${output}" | grep -q '"instructions"'
	printf '%s' "${output}" | grep -q '"_meta"'
}

verify_codex_config() {
	command -v codex >/dev/null
	codex mcp get "${SERVER_NAME}" >/dev/null
}

run_step "format" format_go
run_step "test" test_go
run_step "vet" vet_go
run_step "build" build_server
run_step "install" install_server
run_step "skill install" install_skill
run_step "codex config" update_codex_config
run_step "binary smoke" verify_binary
run_step "mcp smoke" verify_mcp_smoke
run_step "codex mcp config" verify_codex_config

printf 'OK\n'
