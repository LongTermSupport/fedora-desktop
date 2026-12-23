#!/usr/bin/env bash
# staged-scan-content.bash PATH — the staged text of PATH the pre-commit secret scan judges, on
# stdout. Run (not sourced) by scripts/git-hooks/pre-commit from the repository root.
#
# Outside a merge: the whole staged file. In a merge (MERGE_HEAD present), every line of the
# staged file that is also a line of PATH in HEAD or in a MERGE_HEAD parent is printed as an
# empty line, so only the merge's own lines (the resolutions) remain and line numbers hold.
# Content a parent holds was judged when it landed on that parent; a conflicted merge goes
# through pre-commit and listed it all again, while a clean one is not scanned (issue #613).
# A parent without PATH contributes no lines, so a file new to both parents is judged whole.
#
# Exit: 0 the text is complete, non-zero git failed (which fails the hook).

set -euo pipefail

path="$1"
merge_heads="$(git rev-parse --git-path MERGE_HEAD)"
if [ ! -f "$merge_heads" ]; then
    exec git show ":$path"
fi
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
git show ":$path" >"$scratch/staged"
: >"$scratch/parents"
mapfile -t parents <"$merge_heads"
for parent in HEAD "${parents[@]}"; do
    entry="$(git ls-tree "$parent" -- "$path")"
    if [ -n "$entry" ]; then
        git show "$parent:$path" >>"$scratch/parents"
        echo >>"$scratch/parents"
    fi
done
awk 'FILENAME == ARGV[1] { held[$0] = 1; next } { print (($0 in held) ? "" : $0) }' \
    "$scratch/parents" "$scratch/staged"
