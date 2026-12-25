#!/usr/bin/env bash
# Unit-test scripts/qa-ccy-merge-commits.bash (issues #311, #472): CI judges the merge at a range's
# tip by the pre-commit ccy version gates, as if it were being committed, so a merge made with
# --no-verify, or completed by a client with no hooks, cannot carry an unbumped ccy change past the
# protected line. It runs against throwaway repositories whose merges were all committed with
# --no-verify, and the real hook, libraries and Go tool of this checkout.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail
unset GIT_DIR GIT_WORK_TREE

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TOOL="$SCRIPT_DIR/qa-ccy-merge-commits.bash"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        echo "  PASS: $label"
    else
        failed=$((failed + 1))
        echo "  FAIL: $label → '$got' (wanted '$want')"
    fi
}
yes_no() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}
has() { yes_no grep -q -F -- "$1" "$work/out"; }

# repo — a fresh repository at ccy 1.0.0 with two libraries on F44; prints its path.
repo() {
    local m
    m=$(mktemp -d -p "$work" repo.XXXXXX)
    git -C "$m" init -q -b F44
    git -C "$m" config user.name test
    git -C "$m" config user.email test@example.com
    mkdir -p "$m/files/var/local/claude-yolo/lib"
    put "$m" 1.0.0 a 0 b 0 base
    echo "$m"
}
# put <repo> <ccy-version> <lib> <value> [<lib> <value>...] <message> — set and commit, no hooks.
put() {
    local m="$1" lib="$1/files/var/local/claude-yolo/lib"
    printf '#!/usr/bin/env bash\nCCY_VERSION="%s"\n' "$2" >"$m/files/var/local/claude-yolo/claude-yolo"
    shift 2
    while [ "$#" -gt 1 ]; do
        printf 'VALUE=%s\n' "$2" >"$lib/$1.bash"
        shift 2
    done
    git -C "$m" add -A
    git -C "$m" commit -q --no-verify -m "$1"
}
# judge <repo> <tip> <range> — run the tool in the repository; print its status.
judge() {
    local rc=0
    (cd "$1" && "$TOOL" "$2" "$3") >"$work/out" 2>&1 || rc=$?
    echo "$rc"
}

echo "=== qa-ccy-merge-commits (issues #311, #472) ==="

# A copy inside another checkout: git would answer for that checkout, so nothing is judged (#752);
# scripts/lib/checked-top.bash refuses it.
m=$(repo)
mkdir "$m/copy"
check "a directory inside another checkout cannot be judged" "2 yes" "$(judge "$m/copy" HEAD HEAD) $(has 'is not the top level')"

# F44 and a work branch both move to 1.0.1 with different library changes: identical version lines,
# so git merges cleanly, and the merge owes a bump it never made.
m=$(repo)
git -C "$m" switch -q -c work
put "$m" 1.0.1 b 1 work
git -C "$m" switch -q F44
put "$m" 1.0.1 a 1 f44
tip=$(git -C "$m" rev-parse F44)
git -C "$m" switch -q work
git -C "$m" merge -q --no-verify --no-ff -m sync F44
sync=$(git -C "$m" rev-parse HEAD)
check "an unbumped merge committed past the hook is refused" "1 yes" "$(judge "$m" "$tip" "$tip..HEAD") $(has 'CCY version bump required')"
check "…and the refusal names the merge" "yes" "$(has "✗ merge $sync is refused by the pre-commit hook")"

put "$m" 1.0.2 b 2 bumped
git -C "$m" switch -q F44
git -C "$m" merge -q --no-verify --no-ff -m land work
land=$(git -C "$m" rev-parse HEAD)
# Owner, issue #472: only the merge that lands is judged. The unbumped sync is buried in the work
# branch, and the landing merge above F44's version holds what it brought.
check "a merge buried under the tip is not judged; the tip is, and passes" "0 no yes no" \
    "$(judge "$m" "$tip" "$tip..HEAD") $(has "🔍 merge $sync") $(has "🔍 merge $land") $(has "✗ merge $land")"
check "a range whose tip is not a merge passes, its merges unjudged" "0 no yes" \
    "$(judge "$m" "$tip" "$tip..work") $(has "🔍 merge") $(has 'is not a merge commit')"
# A hook of a linked worktree runs with GIT_DIR set: the scratch clone is still the one changed.
check "with the checkout's own GIT_DIR set the verdict is the same" "0" "$(GIT_DIR="$m/.git" judge "$m" "$tip" "$tip..$land")"
check "…and the checkout keeps its HEAD" "$land" "$(git -C "$m" rev-parse HEAD)"

# The replay judges names as this checkout's own hook does (issues #648, #644): a team named after a
# public repository, kept in the git directory's public-repos, passes; the bus's private member
# handle is refused, and the refusal does not blame the version gates. The bus is faked on PATH.
# land <repo> <text> — on a work branch, write README.txt and commit; merge it into F44; prints
# F44's tip from before the merge.
land() {
    local before
    before=$(GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git rev-parse F44)
    GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git switch -q -C work F44
    echo "$2" >"$1/README.txt"
    GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git add -A
    GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git commit -q --no-verify -m notes
    GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git switch -q F44
    GIT_DIR="$1/.git" GIT_WORK_TREE="$1" git merge -q --no-verify --no-ff -m land work
    echo "$before"
}
mkdir -p "$work/bin"
printf '#!/bin/sh\nprintf "TEAM\\twidgetlab\\twidgetlab.1+testsite.podman\\n"\n' >"$work/bin/pingbus"
printf '#!/bin/sh\nexit 69\n' >"$work/bin/teamchat"
chmod +x "$work/bin/pingbus" "$work/bin/teamchat"
m=$(repo)
echo widgetlab >"$m/.git/public-repos"
tip=$(land "$m" 'widgetlab notes')
check "a merge naming a public repository passes in the replay as in the hook" "0" \
    "$(PATH="$work/bin:$PATH" judge "$m" "$tip" "$tip..HEAD")"
tip=$(land "$m" 'widgetlab.1+testsite.podman notes')
check "a merge naming the bus's private handle is refused for that name, not as a version bump" "1 yes no" \
    "$(PATH="$work/bin:$PATH" judge "$m" "$tip" "$tip..HEAD") $(has 'PRIVATE-NAME README.txt') $(has 'CCY version bump required')"

# Two syncs of F44 changing the same library: the second merge's checkout must not trip over the
# first merge's tree, left staged in the scratch clone.
m=$(repo)
git -C "$m" switch -q -c work
put "$m" 1.0.1 b 1 work
git -C "$m" switch -q F44
put "$m" 1.0.1 a 1 f44
git -C "$m" switch -q work
git -C "$m" merge -q --no-verify --no-ff --no-commit F44
put "$m" 1.0.2 a 1 b 1 sync-one
one=$(git -C "$m" rev-parse HEAD)
git -C "$m" switch -q F44
put "$m" 1.0.3 a 2 f44-again
tip=$(git -C "$m" rev-parse F44)
git -C "$m" switch -q work
git -C "$m" merge -q --no-verify --no-ff --no-commit F44
put "$m" 1.0.4 a 2 b 1 sync-two
two=$(git -C "$m" rev-parse HEAD)
first_tip=$(git -C "$m" rev-parse F44~1)
check "of two syncs changing one library only the tip is judged, and passes" "0 no yes" \
    "$(judge "$m" "$first_tip" "$first_tip..HEAD") $(has "🔍 merge $one") $(has "🔍 merge $two")"

# The same work merged above F44's version passes, as does a range with no merge at all.
m=$(repo)
git -C "$m" switch -q -c work
put "$m" 1.0.1 b 1 work
git -C "$m" switch -q F44
put "$m" 1.0.1 a 1 f44
tip=$(git -C "$m" rev-parse F44)
git -C "$m" switch -q work
git -C "$m" merge -q --no-verify --no-ff --no-commit F44
put "$m" 1.0.2 a 1 b 1 sync
check "a merge above F44's version passes" "0" "$(judge "$m" "$tip" "$tip..HEAD")"
check "a range with no merge passes" "0 yes" "$(judge "$m" "$tip" "$tip..$tip") $(has 'is not a merge commit')"

# The tip is the line before the merges: one that is not a commit cannot judge.
check "a tip that is not a commit cannot judge" "2" "$(judge "$m" 0000000000000000000000000000000000000000 "$tip..HEAD")"
check "a missing argument is a usage error" "64" "$(judge "$m" "$tip" "")"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
