#!/usr/bin/env bash
# qa-download-fail.bash — the rule download-without-fail: a curl whose output is run or installed
# must carry --fail (-f). Reasoning and how to fix a finding: CLAUDE/QA.md, "download-without-fail".
#
# The tool is Go (src-go/qa/downloadfail, command src-go/qa/cmd/qa-download-fail); lib/go-tool.bash
# builds it into a private directory under the cache and runs it, so the exit code reaches the
# caller. The rule is proven against tests/fixtures/download-without-fail/ on every run.
#
# Usage: scripts/qa-download-fail.bash
# stdout: `passed: N failed: M`; findings on stderr.
# Exit: 0 clean, 1 findings or a rule that failed its fixture, 2 the run could not complete.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-download-fail --scripts "$SCRIPT_DIR" "$@"
