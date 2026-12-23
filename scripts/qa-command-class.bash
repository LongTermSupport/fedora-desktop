#!/usr/bin/env bash
# qa-command-class.bash — the machine-only command name gate (Plan 00286): every command the
# plays or the ccy image install into a PATH directory declares HUMAN, MACHINE or BOTH in
# src-go/command-classes.tsv, and a MACHINE command on PATH is named _<family>-<name>.
#
# The tool is Go (src-go/qa/commandclass, command src-go/qa/cmd/qa-command-class);
# lib/go-tool.bash builds it into a private directory under the cache and runs it, so the exit
# code reaches the caller.
#
# Exit codes: 0 every install declared and named right, 1 a finding, 2 the run could not judge.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-command-class --scripts "$SCRIPT_DIR" "$@"
