#!/usr/bin/env bash
# Drive scripts/check-pinned-versions.bash with a stand-in gh (issue #711, search finding 29).
#
# The script judges a pin against releases/latest, and against the first entry of GitHub's tag
# list when a repository has no release. GitHub lists tags in its own order, not in version
# order, so a verdict reached through the tag list says so: "(latest by GitHub's tag order)" on
# that row, and on no row whose latest came from a release.
#
# The real script runs against the real manifest (vars/version-pins.yml); only gh is replaced,
# by a stub on PATH that answers the two queries as a case asks. `set -e` is deliberately NOT
# used: every case runs, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SUBJECT="$SCRIPT_DIR/check-pinned-versions.bash"
LABEL="(latest by GitHub's tag order)"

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

work="$(mktemp -d)" || exit 2
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin" || exit 2
# GH_STUB_RELEASES=ok answers releases/latest with GH_STUB_TAG; anything else fails it as a
# repository with no release does. The tag list answers GH_STUB_TAG, or GH_STUB_MATCH_TAG for
# the one repository GH_STUB_MATCH_REPO names.
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
case "$2" in
    */releases/latest)
        if [ "${GH_STUB_RELEASES:-}" = ok ]; then
            printf '%s\n' "$GH_STUB_TAG"
            exit 0
        fi
        if [ "${GH_STUB_RELEASES:-}" = error ]; then
            echo "gh: Bad Gateway (HTTP 502)"
            exit 1
        fi
        echo "gh: Not Found (HTTP 404)"
        exit 1
        ;;
    */tags)
        if [ "$2" = "repos/${GH_STUB_MATCH_REPO:-}/tags" ]; then
            printf '%s\n' "$GH_STUB_MATCH_TAG"
        else
            printf '%s\n' "$GH_STUB_TAG"
        fi
        ;;
    *)
        echo "gh stub: unexpected call: $*" >&2
        exit 3
        ;;
esac
EOF
chmod +x "$work/bin/gh" || exit 2

# $work/rows: the rows a repository was asked for, so not the two header lines, a manual pin or the
# result. A run whose rows cannot be read answers "no rows read", which no status check expects.
run_subject() {
    local rc=0
    PATH="$work/bin:$PATH" GH_STUB_TAG=v0.0.0-stub "$@" bash "$SUBJECT" >"$work/out" 2>"$work/err" || rc=$?
    awk 'NR > 2 && NF && $1 != "(manual)" && $1 !~ /^Result:/ && $1 ~ /\//' "$work/out" >"$work/rows" ||
        rc="no rows read"
    echo "$rc"
}

# rows_with <text>: how many of those rows hold the text.
rows_with() { awk -v text="$1" 'index($0, text) { n++ } END { print n + 0 }' "$work/rows"; }

echo "--- every repository has a release"
check "exit status (pins behind the stub's tag)" 1 "$(run_subject env GH_STUB_RELEASES=ok)"
rows="$(awk 'END { print NR }' "$work/rows")"
check "at least one automated row" yes "$([ "$rows" -gt 0 ] && echo yes || echo no)"
check "no row claims the tag order" 0 "$(grep -cF -- "$LABEL" "$work/out")"
first_repo="$(awk 'NR == 1 {print $1}' "$work/rows")"
first_pin="$(awk 'NR == 1 {print $3}' "$work/rows")"

echo "--- no repository has a release: every verdict comes from the tag list"
check "exit status" 1 "$(run_subject env GH_STUB_RELEASES=none)"
check "every automated row is labelled" "$rows" "$(rows_with "$LABEL")"
check "the LATEST column holds the tag alone" "$rows" "$(awk '$4 == "v0.0.0-stub" { n++ } END { print n + 0 }' "$work/rows")"
check "a behind pin is OUTDATED by tag order" "$rows" \
    "$(rows_with ">> OUTDATED $LABEL")"

echo "--- the tag list's first entry is the pin: up to date, by tag order"
check "exit status" 1 "$(run_subject env GH_STUB_RELEASES=none GH_STUB_MATCH_REPO="$first_repo" GH_STUB_MATCH_TAG="$first_pin")"
check "the matching row is up to date by tag order" 1 \
    "$(awk -v r="$first_repo" -v text="up-to-date $LABEL" '$1 == r && index($0, text) { n++ } END { print n + 0 }' "$work/rows")"

echo "--- the release query fails for its own reason: a failed query, never the tag list (#719)"
check "exit status" 1 "$(run_subject env GH_STUB_RELEASES=error)"
check "no row claims the tag order" 0 "$(grep -cF -- "$LABEL" "$work/out")"
check "every automated row is a failed query" "$rows" "$(rows_with "!! query failed")"

echo
echo "passed: $passed"
echo "failed: $failed"
[ "$failed" -eq 0 ]
