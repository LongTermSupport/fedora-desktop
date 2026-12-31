#!/usr/bin/env bash
# Unit-test what the pre-commit hook's secret scan reads.
#
# Vendored Go modules are third-party files exactly as go mod vendor writes them (Plan 00204):
# their authors' contact addresses are not ours to rewrite. The scan list comes from
# scripts/git-hooks/lib/staged-scan-list.bash, which skips src-go/vendor only when qa-go-deps
# passes over the STAGED tree (vendor/ byte for byte what the module's requirements and checksums
# describe; the file names are not spelled here, because qa-changed picks a suite whose text names
# a changed file's basename); the same address anywhere else is still rejected.
#
# The repository here has the real layout (scripts/git-hooks) and a stand-in qa-go-deps.bash that
# logs the vendored file it was shown under --root and exits as told.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail
unset GIT_DIR GIT_WORK_TREE

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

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
has() { yes_no grep -q -F -- "$1" "$work/hook.out"; }

scan="$work/scan"
mkdir -p "$scan/scripts" "$scan/src-go/vendor/example.org/mod" "$scan/src-go/internal"
cp -R "$SCRIPT_DIR/git-hooks" "$scan/scripts/git-hooks"
printf '#!/bin/sh\nexit 0\n' >"$scan/scripts/qa-private-names.bash" && chmod 755 "$scan/scripts/qa-private-names.bash"
printf '#!/bin/sh\nexit 0\n' >"$scan/scripts/qa-nested-scratch.bash" && chmod 755 "$scan/scripts/qa-nested-scratch.bash"
cat >"$scan/scripts/qa-go-deps.bash" <<'GATE'
#!/usr/bin/env bash
set -euo pipefail
root=""
while [ "$#" -gt 0 ]; do
    if [ "$1" = "--root" ]; then root="$2"; shift; fi
    shift
done
cat "$root/src-go/vendor/example.org/mod/SECURITY.md" >>"$GATE_LOG"
exit "$(cat "$GATE_RC")"
GATE
chmod 755 "$scan/scripts/qa-go-deps.bash"
export GATE_LOG="$work/gate.log" GATE_RC="$work/gate.rc"
git -C "$scan" init -q
git -C "$scan" config user.name test
git -C "$scan" config user.email test@example.com
printf 'package internal\n' >"$scan/src-go/internal/a.go"
git -C "$scan" add -A
git -C "$scan" commit -q --no-verify -m baseline

# scan_status — stage everything, run the real hook in the scan repository, print its status.
scan_status() {
    local rc=0
    git -C "$scan" add -A
    (cd "$scan" && bash scripts/git-hooks/pre-commit) >"$work/hook.out" 2>&1 || rc=$?
    echo "$rc"
}

echo "=== the secret scan's scope ==="
# The address is assembled from two halves so this file's own commit is not rejected.
email="maintainer@""gmail.com"
vendored="$scan/src-go/vendor/example.org/mod/SECURITY.md"
: >"$GATE_LOG"
echo 0 >"$GATE_RC"
printf 'Report to %s\n' "$email" >"$vendored"
check "an address in a vendored Go module passes when qa-go-deps passes" "0" "$(scan_status)"
check "…and the gate was shown the staged vendored file" "yes" "$(yes_no grep -q -F -- "$email" "$GATE_LOG")"
echo 1 >"$GATE_RC"
check "a vendored change qa-go-deps rejects fails the commit" "1 yes" "$(scan_status) $(has 'qa-go-deps')"
echo 0 >"$GATE_RC"
: >"$GATE_LOG"
git -C "$scan" add -A
printf 'Report to someone else\n' >"$vendored"
(cd "$scan" && bash scripts/git-hooks/pre-commit) >"$work/hook.out" 2>&1
check "the gate judges the staged content, not the working tree" "yes" "$(yes_no grep -q -F -- "$email" "$GATE_LOG")"
git -C "$scan" add -A
git -C "$scan" commit -q --no-verify -m vendored
: >"$GATE_LOG"
printf 'package internal\n\nvar B = 1\n' >"$scan/src-go/internal/a.go"
check "a commit staging nothing under src-go/vendor does not run the gate" "0 0" "$(scan_status) $(wc -c <"$GATE_LOG")"
printf 'Report to %s\n' "$email" >"$scan/src-go/internal/NOTES.md"
check "the same address outside src-go/vendor is rejected" "1 yes" "$(scan_status) $(has 'Email address')"

echo "=== a merge git completes on its own (pre-merge-commit) ==="
# The name-only mode is an argument, never the environment.
rc=0
(cd "$scan" && NAMES_ONLY=1 names_only=1 bash scripts/git-hooks/pre-commit) >"$work/hook.out" 2>&1 || rc=$?
check "an exported name does not skip the secret scan" "1 yes" "$rc $(has 'Email address')"
git -C "$scan" reset -q --hard
git -C "$scan" clean -q -f -d
git -C "$scan" config core.hooksPath scripts/git-hooks
# merge_clean <branch> — commit a file on a new branch, unchecked, and merge it with the hooks on.
merge_clean() {
    local rc=0
    git -C "$scan" switch -q -c "$1"
    printf 'Report to %s\n' "$email" >"$scan/$1.txt"
    git -C "$scan" add -A
    git -C "$scan" commit -q --no-verify -m "$1"
    git -C "$scan" switch -q -
    git -C "$scan" merge -q --no-ff -m "land $1" "$1" >"$work/hook.out" 2>&1 || rc=$?
    echo "$rc"
}
check "a clean merge runs the name gates without the per-file secret scan" "0 no" \
    "$(merge_clean one) $(has 'No sensitive patterns detected')"
printf '#!/bin/sh\necho NAME-REFUSED\nexit 1\n' >"$scan/scripts/qa-private-names.bash"
git -C "$scan" add -A
git -C "$scan" commit -q --no-verify -m refusing
check "a clean merge a name gate refuses is refused" "1 yes" "$(merge_clean two) $(has 'NAME-REFUSED')"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
