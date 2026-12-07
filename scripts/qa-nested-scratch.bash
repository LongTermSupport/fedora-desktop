#!/usr/bin/env bash
# qa-nested-scratch.bash — no commit may add a path with an untracked/ segment (except the
# top-level untracked/.gitignore) or a file over 5 MiB. Modes: `staged` (pre-commit),
# `push REMOTE URL` (pre-push, ref lines on stdin), `range ARG...` (CI and qa-changed: each
# commit's own additions, so a file added then deleted in the range is found) and `tree REV`
# (the full gate). The tool is Go (src-go/qa/nestedscratch).
# Exit codes: 0 clean, 1 findings, 2 cannot judge.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-nested-scratch "$@"
