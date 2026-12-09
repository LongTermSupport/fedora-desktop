#!/usr/bin/env bash
# Fails a ci/ branch that holds a commit with no signature (rule unsigned-commit-at-push,
# CLAUDE/QA.md, issue 601): F44's repository rule refuses such a commit at the push to F44, after
# a full CI run. The base job of .github/workflows/qa.yml runs it with --head COMMIT --base COMMIT
# for pushes made from a clone with no pre-push hook; the pre-push gate (src-go/qa/pushgate) asks
# the same package. The tool is Go (src-go/qa/unsigned, command src-go/qa/cmd/qa-unsigned-commits).
# Exit codes: 0 every commit is signed, 1 one is not, 2 could not judge.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-unsigned-commits "$@"
