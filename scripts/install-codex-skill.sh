#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

SKILL_NAME="${GITHUBCODESEARCH_SKILL_NAME:-github-code-search}"
SOURCE_DIR="${PROJECT_ROOT}/skills/${SKILL_NAME}"
DEST_ROOT="${CODEX_HOME:-${HOME}/.codex}/skills"
DEST_DIR="${DEST_ROOT}/${SKILL_NAME}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

if [[ ! -f "${SOURCE_DIR}/SKILL.md" ]]; then
	printf 'ERROR: skill source not found: %s\n' "${SOURCE_DIR}" >&2
	exit 1
fi

mkdir -p "${DEST_ROOT}"
STAGED_DIR="${TMP_DIR}/${SKILL_NAME}"
mkdir -p "${STAGED_DIR}"
cp -R "${SOURCE_DIR}/." "${STAGED_DIR}/"
find "${STAGED_DIR}" -name '.DS_Store' -type f -delete
rm -rf "${DEST_DIR}"
mv "${STAGED_DIR}" "${DEST_DIR}"

printf 'OK\n'
