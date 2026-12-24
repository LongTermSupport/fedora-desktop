#!/usr/bin/env bash
# test-count-in-lib.bash — scripts/lib/count-in.bash counts matching lines, and a grep that failed
# never reads as "none" (issue #719).
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %q\n        got:  %q\n' "$label" "$want" "$got" >&2
    fi
}

# shellcheck source=scripts/lib/count-in.bash
source "$REPO_ROOT/scripts/lib/count-in.bash" || exit 1

work="$(mktemp -d)" || exit 1
trap 'rm -rf "$work"' EXIT
printf 'one fish\ntwo fish fish\na.c\nabc\n--dash\n' >"$work/text"
: >"$work/empty"

echo "=== a file ==="
check "found: the number of matching lines, not of matches" "2" "$(count_in "$work/text" -e fish)"
check "no match: 0" "0" "$(count_in "$work/text" -e absent)"
check "an empty file: 0" "0" "$(count_in "$work/empty" -e '')"
check "a pattern is a regular expression" "2" "$(count_in "$work/text" -x -e 'a.c')"
check "grep's options are passed on: -F, a fixed string" "1" "$(count_in "$work/text" -x -F -e 'a.c')"
check "  -v, the lines that do not match" "3" "$(count_in "$work/text" -v -e fish)"
check "  several patterns" "3" "$(count_in "$work/text" -e one -e '^a')"
check "a pattern that starts with a dash" "1" "$(count_in "$work/text" -F -e '--dash')"

echo "=== a grep that failed ==="
check "a missing file: UNREADABLE, naming it" "UNREADABLE(grep exit 2 on $work/none)" \
    "$(count_in "$work/none" -e fish 2>"$work/err")"
check "  and grep's own message reaches stderr" "yes" \
    "$([[ "$(<"$work/err")" == *"$work/none"* ]] && echo yes || echo no)"
check "a bad pattern: UNREADABLE" "UNREADABLE(grep exit 2 on $work/text)" \
    "$(count_in "$work/text" -E -e '(' 2>/dev/null)"
check "a bad pattern on stdin: UNREADABLE" "UNREADABLE(grep exit 2 on -)" \
    "$(count_in - -E -e '(' <<<"fish" 2>/dev/null)"

echo "=== stdin ==="
check "text: the number of matching lines" "2" "$(count_in - -e fish <"$work/text")"
check "text with no match: 0" "0" "$(count_in - -e absent <<<"one fish")"
check "empty stdin: 0" "0" "$(count_in - -e '' </dev/null)"
check "an empty here-string is one empty line, which '.' does not match" "1 0" \
    "$(count_in - -e '' <<<"") $(count_in - -e . <<<"")"

echo "=== the source line a caller uses ==="
# child <repo root>: run a script under errexit that loads the library from there by the callers'
# line; prints its stdout and its status.
cat >"$work/child.bash" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
REPO_ROOT="$1"
source "$REPO_ROOT/scripts/lib/count-in.bash" || exit 1
none="$(count_in "$2" -e absent)"
unread="$(count_in "$2.none" -e absent)"
echo "none=$none unread=${unread%%(*}"
EOF
child() {
    local out rc=0
    out="$(bash "$work/child.bash" "$1" "$work/text" 2>/dev/null)" || rc=$?
    printf '%s rc=%s\n' "$out" "$rc"
}
check "it loads, and neither answer stops a script under set -e" "none=0 unread=UNREADABLE rc=0" \
    "$(child "$REPO_ROOT")"
check "a missing library stops the caller at that line" " rc=1" "$(child "$work/no-checkout")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
