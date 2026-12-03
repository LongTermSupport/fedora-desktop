#!/usr/bin/bash
# plan-drift.bash — which plans another origin line has moved on since it split from this tree
# (Plan 00284): JOURNAL/ files added or changed there, or a task ticked there that is open here. A coordinator runs
# it before dispatching a plan; the session-start handler plan_drift.py runs it too. It reads the
# remote-tracking refs as they are, so run `git fetch origin` first for the latest.
#
# The tool is Go (src-go/qa/plandrift, command src-go/qa/cmd/plan-drift); lib/go-tool.bash
# builds it into a private directory under the cache and runs it, so the exit code reaches the
# caller. It warns and never blocks: it is in no QA gate.
#
# Exit codes: 0 no line is ahead, 1 a plan is reported, 2 bad usage or git could not answer.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool plan-drift --scripts "$SCRIPT_DIR" "$@"
