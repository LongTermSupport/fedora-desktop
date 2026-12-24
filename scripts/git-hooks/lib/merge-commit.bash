#!/usr/bin/env bash
# merge-commit.bash — the commit MERGE_HEAD names, on stdout, or nothing when no merge is in
# progress. Run (not sourced) by scripts/git-hooks/pre-commit from the repository root.
#
# A merge is a MERGE_HEAD that names a commit: a MERGE_HEAD file holding anything else is not one.
# `git rev-parse -q --verify` gives 1 both for no MERGE_HEAD and for one naming no commit, and 128
# when git itself fails; only 1 is "no merge" (issue #719).
#
# Exit: 0 the answer is on stdout, 1 git failed (its status and words on stderr).

set -euo pipefail

merge_rc=0
merge_commit=$(git rev-parse -q --verify MERGE_HEAD) || merge_rc=$?
if [ "$merge_rc" -gt 1 ]; then
    echo "✗ git rev-parse could not read MERGE_HEAD (exit $merge_rc)" >&2
    exit 1
fi
printf '%s\n' "$merge_commit"
