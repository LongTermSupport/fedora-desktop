#!/usr/bin/env bash
# file-at-revision.bash REV PATH — the text of PATH at REV, on stdout, or nothing when REV holds
# no such path. Run (not sourced) by scripts/git-hooks/pre-commit from the repository root.
#
# `git show REV:PATH` ends with 128 for a path that is not there and for a repository git cannot
# read alike, so the path is asked of the tree first: `git ls-tree` prints nothing, with status
# 0, for a path REV does not hold, and fails only for its own reasons (issue #719).
#
# Exit: 0 the answer is on stdout, git's own status when git failed (its words on stderr).

set -euo pipefail

rev="$1" path="$2"
trap 'echo "✗ git cannot read $path at revision \"$rev\"" >&2' ERR
entry=$(git ls-tree "$rev" -- "$path")
if [ -n "$entry" ]; then
    git show "$rev:$path"
fi
