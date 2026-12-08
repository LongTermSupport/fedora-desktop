#!/usr/bin/env bash
# qa-plan-coherence.bash — Plan 00069: no CLAUDE/Plan/**/PLAN.md task list holds a ticked task with
# an open child, or an open task whose body says DEFERRED (the defects Plan 00068 found by hand as
# D26 to D28). Active and Completed plans alike; a finding names file:line and the fix.
#
# The tool is Go (src-go/qa/plancoherence, command src-go/qa/cmd/qa-plan-coherence);
# lib/go-tool.bash builds it into a private directory under the cache and runs it, so the exit code
# reaches the caller. The hooks daemon's plan QA has no such check and is not edited here.
#
# Usage: scripts/qa-plan-coherence.bash
# Exit: 0 clean, 1 a finding, 2 the run could not complete.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-plan-coherence --scripts "$SCRIPT_DIR" "$@"
