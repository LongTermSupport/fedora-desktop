#!/usr/bin/env bash
# qa-exit-count.bash — the exit-count-read-as-code rule (.semgrep/exit-count.yml; Plan 00286).
#
# rpm exits with the number of arguments that failed, capped at 254, so Python that hands it a
# list and accepts only 0 and 1 (or tests == 1) misreads a correct answer. This gate finds every
# such reading in every file git would publish. The rule's reasoning, and how to fix a finding,
# are in CLAUDE/QA.md under "exit-count-read-as-code".
#
# The rule is proven against .semgrep/exit-count.py on every run. qa-changed runs this gate whole
# (check exit-count); scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/cmd/qa-exit-count, the engine of src-go/qa/sttrules run with its
# ExitCount spec); semgrep stays the engine. lib/go-tool.bash builds it into a private directory
# under the cache and runs it, so the exit code reaches the caller.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-exit-count --scripts "$SCRIPT_DIR" "$@"
