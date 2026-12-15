#!/usr/bin/env bash
# qa-statvfs-size.bash — the statvfs-block-size rule (.semgrep/statvfs-size.yml; Plan 00290).
#
# statvfs counts f_blocks, f_bfree and f_bavail in units of f_frsize, the fragment size; f_bsize
# is only the preferred I/O size. This gate finds every Python that sizes a block count by
# anything else, in every file git would publish. The rule's reasoning, and how to fix a finding,
# are in CLAUDE/QA.md under "statvfs-block-size"; the Go half is project_statfs_block_size.
#
# The rule is proven against .semgrep/statvfs-size.py on every run. qa-changed runs this gate
# whole (check statvfs-size); scripts/qa-routing.tsv has the rows.
#
# The tool is Go (src-go/qa/cmd/qa-statvfs-size, the engine of src-go/qa/sttrules run with its
# StatvfsSize spec); semgrep stays the engine. lib/go-tool.bash builds it into a private
# directory under the cache and runs it, so the exit code reaches the caller.
#
# Exit: 0 clean, 1 findings or a rule self-test failure, 2 semgrep missing or broken, or a handed
# file that was not scanned.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-statvfs-size --scripts "$SCRIPT_DIR" "$@"
