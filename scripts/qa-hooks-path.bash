#!/usr/bin/env bash
# qa-hooks-path.bash — whether the repository's git hooks run in this checkout (Plan 00265 R84,
# issue #427): core.hooksPath must name the checkout's own scripts/git-hooks and every hook there
# must be executable, or git runs none of the pre-commit scans, commit-msg and pre-push, silently.
#
# The tool is Go (src-go/qa/hookspath, command src-go/qa/cmd/qa-hooks-path); lib/go-tool.bash
# builds it into a private directory under the cache and runs it, so the exit code reaches the
# caller. qa-changed.bash runs it on every local run; CI makes no commit, so CI does not.
#
# Exit codes: 0 the hooks run, 1 a finding, 2 bad usage or the run could not complete.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-hooks-path --scripts "$SCRIPT_DIR" "$@"
