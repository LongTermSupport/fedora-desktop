#!/usr/bin/env bash
# qa-private-names.bash — install-specific names must not reach this public repository
# (Plan 00245 Phase 3). Learns the names from the agent bus and the machine's names, keeps them in
# <git dir>/private-terms (never tracked) and scans: `staged` (pre-commit), `push REMOTE URL`
# (pre-push, ref lines on stdin), `range ARG...`, `tree REV` (the QA gate), `refresh`, and
# `denylist FILE` (the blocking terms as go-qa-ci's public-safety denylist, written outside the repo),
# and `pin` (play-git-hooks-security.yml writes <git dir>/private-terms-pinned with it).
# Findings name a place and a source, never the name. The tool is Go (src-go/qa/privatenames).
# The list file may start with a `# private-terms format N` line, read here and not yet written; a
# list of a newer format than this checkout knows, or an unreadable version, is refused, never rewritten. Every scan prints which list file it used and counts.
#
# In a ccy container a list that cannot be built is exit 2, never a skip.
# Exit codes: 0 clean, 1 findings, 2 bad usage or the guard could not judge.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-private-names "$@"
