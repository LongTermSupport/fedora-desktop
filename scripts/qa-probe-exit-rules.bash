#!/usr/bin/env bash
# qa-probe-exit-rules.bash — the rule probe-exit-read-as-answer, shell and Python (issue #719).
#
# A probe whose answer is read from its exit status alone, where a non-zero status the probe or
# the command carrying it also gives for its own failure, is read as "not there", and the code
# skips, removes or changes something on that reading. The reasoning, and how to fix a finding,
# is in CLAUDE/QA.md under "probe-exit-read-as-answer-shell". Shell files, shell templates and
# the scripts plays run and write are judged by the Go rule in src-go/qa/internal/probeexit
# (proven against tests/fixtures/probe-exit-shell/), Python by semgrep (.semgrep/probe-exit.yml,
# proven against .semgrep/probe-exit.py).
#
# The tool is Go (src-go/qa/probeexitrules, command src-go/qa/cmd/qa-probe-exit-rules);
# lib/go-tool.bash builds it into a private directory under the cache and runs it, so the exit
# code reaches the caller.
#
# Usage: scripts/qa-probe-exit-rules.bash [PATH...]   (paths: run on those files only)
# Exit: 0 clean, 1 findings or a rule that failed its fixture, 2 a tool missing or broken, a file
# that does not parse, or a handed file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-probe-exit-rules --scripts "$SCRIPT_DIR" "$@"
