#!/usr/bin/env bash
# qa-path-run-import.bash — the path-run-import-unbootstrapped rule (.semgrep/path-run-import.yml;
# issue #708).
#
# Run by path, Python puts the script's own directory on sys.path, not the checkout root, so a
# file with a __main__ block that imports this repository's helpers or tests package before
# putting the root on sys.path fails with ModuleNotFoundError. This gate finds every such import,
# in every file git would publish. The rule's reasoning, and how to fix a finding, are in
# CLAUDE/QA.md under "path-run-import-unbootstrapped".
#
# The rule is proven against .semgrep/path-run-import.py on every run. qa-changed runs this gate
# whole (check path-run-import); scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/cmd/qa-path-run-import, the engine of src-go/qa/sttrules run with its
# PathRunImport spec); semgrep stays the engine. lib/go-tool.bash builds it into a private
# directory under the cache and runs it, so the exit code reaches the caller.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-path-run-import --scripts "$SCRIPT_DIR" "$@"
