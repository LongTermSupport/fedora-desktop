#!/usr/bin/env bash
# qa-notice-stack.bash — the repeated-notice-stacks rule (.semgrep/notice-stack.yml; issue #565).
#
# A unit started again and again (a start limit, a restart) that sends a desktop notice each run
# adds a new notice each run, so a lasting failure stacks them on screen. This gate finds every
# such unit, in every file git would publish, that never passes --replace-id. The rule's
# reasoning, and how to fix a finding, are in CLAUDE/QA.md under "repeated-notice-stacks".
#
# The rule is proven against .semgrep/notice-stack.fixture on every run. qa-changed runs this gate
# whole (check notice-stack); scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/cmd/qa-notice-stack, the engine of src-go/qa/ghscopes run with its
# NoticeStack spec); semgrep stays the engine. lib/go-tool.bash builds it into a private
# directory under the cache and runs it, so the exit code reaches the caller.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-notice-stack --scripts "$SCRIPT_DIR" "$@"
