#!/usr/bin/env bash
# Judge the merge at the tip of RANGE by the pre-commit hook's ccy version gates, as if it were
# being committed now (issue #311). A local hook can be skipped (--no-verify, a client with none);
# this CI step cannot. Only the tip is judged (owner, issue #472): it is the merge that lands, and
# its tree is judged against its parent on the protected line, so it holds whatever the merges
# under it brought. A merge buried in a work branch is history no push can fix, and the range
# check (qa-changed's ccy-version-bump, qa-ccy-version-bump.bash in a full run) judges the end
# state of the whole range. The merge is rebuilt in a shared clone: HEAD at its first parent, its
# own tree checked out and staged, its second parent as MERGE_HEAD. This checkout's hook then runs
# there as `pre-commit --ccy-version-only --protected-tip TIP` (its name and version gates), TIP being the
# protected line's tip before the merge: after a push the line holds both parents.
# Usage: qa-ccy-merge-commits.bash TIP RANGE   (run from the repository root)
# Exit codes: 0 the tip passes or is not a merge, 1 it is refused, 2 cannot judge, 64 usage.
set -euo pipefail

# in_clone <git args> — git in the scratch clone; a failure there cannot judge (exit 2), it is
# never a refusal.
in_clone() {
    if ! git -C "$scratch/repo" "$@"; then
        echo "ERROR: qa-ccy-merge-commits: git $1 failed in the scratch clone" >&2
        exit 2
    fi
}

if [ "$#" -ne 2 ] || [ -z "$1" ] || [ -z "$2" ]; then
    echo "usage: qa-ccy-merge-commits.bash TIP RANGE" >&2
    exit 64
fi
tip=$1 range=$2
hook="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/git-hooks/pre-commit"
if ! tip=$(git rev-parse -q --verify "$tip^{commit}"); then
    echo "ERROR: qa-ccy-merge-commits: the tip $1 is not a commit" >&2
    exit 2
fi
# --topo-order lists no commit before its children, so the first is the range's tip.
if ! end=$(git rev-list --topo-order --max-count=1 "$range"); then
    echo "ERROR: qa-ccy-merge-commits: git cannot list $range" >&2
    exit 2
fi
merges=
if [ -n "$end" ] && ! merges=$(git rev-list --no-walk --merges "$end"); then
    echo "ERROR: qa-ccy-merge-commits: git cannot read the tip $end" >&2
    exit 2
fi
if [ -z "$merges" ]; then
    echo "qa-ccy-merge-commits: the tip of $range is not a merge commit"
    exit 0
fi

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
git clone -q --shared --no-checkout . "$scratch/repo"
# The private-name guard clears names of public repositories by the list it keeps in the git
# directory; the clone's origin is a path, which names no owner to list them by (issues #648, #644).
common=$(git rev-parse --path-format=absolute --git-common-dir) || exit 2
[ ! -f "$common/public-repos" ] || cp "$common/public-repos" "$scratch/repo/.git/public-repos" || exit 2
# Git refuses update-ref on MERGE_HEAD, a pseudo-ref: it is the file a merge in progress writes.
merge_head=$(git -C "$scratch/repo" rev-parse --path-format=absolute --git-path MERGE_HEAD)
refused=0
for merge in $merges; do
    parents=$(git rev-list --no-walk --parents "$merge")
    read -r self first second extra <<<"$parents"
    if [ -n "${extra:-}" ]; then
        echo "✗ $merge: an octopus merge, which the version gates cannot judge" >&2
        refused=1
        continue
    fi
    # The tree replaces whatever the last merge left staged, then HEAD moves to the first parent.
    in_clone read-tree --reset -u "$merge"
    in_clone update-ref --no-deref HEAD "$first"
    echo "$second" >"$merge_head"
    echo "🔍 merge $self ($first + $second)"
    rc=0
    (cd "$scratch/repo" && bash "$hook" --ccy-version-only --protected-tip "$tip") || rc=$?
    case "$rc" in
    0) ;;
    1) echo "✗ merge $merge is refused by the pre-commit hook (its reason is above)" >&2 && refused=1 ;;
    *) echo "ERROR: qa-ccy-merge-commits: the hook could not judge merge $merge (exit $rc)" >&2 && exit 2 ;;
    esac
    rm "$merge_head"
done
exit "$refused"
