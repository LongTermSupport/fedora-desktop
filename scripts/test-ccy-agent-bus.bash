#!/usr/bin/env bash
# Hold the image's play to carrying no v1 agent bus kit (Plan 00282 Task 1.4) and to staging the
# browser session guard the image's Dockerfile copies.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
# The image's build-context staging and build are in tasks/claude-yolo-image.yml, which
# play-claude-yolo.yml and play-claude-code-consumer.yml import (Plan 00233).
PLAY="$REPO_ROOT/tasks/claude-yolo-image.yml"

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

echo "=== the image's play carries no v1 kit (Plan 00282 Task 1.4) ==="

check "the play stages nothing of the v1 kit" "no" \
    "$(yes_no grep -qF 'files/opt/claude-yolo/optional/agent-bus' "$PLAY")"
check "the play removes the v1 kit from the context" "yes" \
    "$(yes_no awk '/path: \/opt\/claude-yolo\/optional\/agent-bus$/ { p = 1 } p && /state: absent/ { f = 1 } END { exit !f }' "$PLAY")"

echo "=== the image's build context holds what its Dockerfile copies ==="

# The Dockerfile ships with the release: a dropped staging task would show only at a host build.
check "the play stages agent-browser-session-guard into the build context" "yes" \
    "$(yes_no grep -qF 'files/var/local/claude-yolo/agent-browser-session-guard"' "$PLAY")"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
