#!/usr/bin/env bash
# qa-proc-read-shell.bash — the shell half of the rule proc-read-ends-with-process: a command that
# reads a file under /proc/<pid> has something that takes its status, since the read fails once that
# process has ended. Reasoning and how to fix a finding: CLAUDE/QA.md, "proc-read-ends-with-process".
#
# The tool is Go (src-go/qa/procreadshell, command src-go/qa/cmd/qa-proc-read-shell); lib/go-tool.bash
# builds it into a private directory under the cache and runs it, so the exit code reaches the
# caller. The rule is proven against tests/fixtures/proc-read-shell/ on every run.
#
# Usage: scripts/qa-proc-read-shell.bash
# stdout: `passed: N failed: M`; findings on stderr.
# Exit: 0 clean, 1 findings or a rule that failed its fixture, 2 the run could not complete.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-proc-read-shell --scripts "$SCRIPT_DIR" "$@"
