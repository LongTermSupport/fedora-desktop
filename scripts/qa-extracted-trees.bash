#!/usr/bin/env bash
# qa-extracted-trees.bash — the freeze gate for trees moved out of this repository (Plan 00270
# Task 2.1): a change that adds or modifies a file under a tree listed in
# src-go/extracted-trees.tsv fails, naming the repository the tree now lives in.
#
# The tool is Go (src-go/qa/extractedtrees, command src-go/qa/cmd/qa-extracted-trees);
# lib/go-tool.bash builds it into a private directory under the cache and runs it, so the exit
# code reaches the caller. With no flags the change is taken from QA_BASH_LIMITS_BASE (CI sets
# it), else from the merge-base of HEAD and origin's default branch; qa-changed passes its own
# --base, or --files. Other flags pass through.
#
# Exit codes: 0 nothing frozen touched, 1 a finding, 2 bad usage or the run could not complete.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
run_go_tool qa-extracted-trees --scripts "$SCRIPT_DIR" "$@"
