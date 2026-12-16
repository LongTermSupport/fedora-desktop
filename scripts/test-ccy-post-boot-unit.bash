#!/usr/bin/env bash
# Check the post-boot unit the claude-yolo play ships for an unattended machine restart: the
# user unit that runs `ccy-sessions restart-vm --post-boot`, and how the play wires it.
#
# WHY THIS EXISTS. `ccy-sessions restart-vm` winds the sessions down, keeps its state and
# reboots; the half after the boot is this unit. Its command, its ordering after the session
# restore and its switch are this repository's own files, while the command is ccy's and tested
# there. A unit that also started a reboot, or ran without the restore, or ran where the restore
# is off, would restart a machine or leave sessions unfinished, so each fact is held here.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
PLAY="$REPO_ROOT/playbooks/imports/play-claude-yolo.yml"
UNIT="$REPO_ROOT/files/home/.config/systemd/user/ccy-sessions-post-boot.service"

for f in "$PLAY" "$UNIT"; do
    if [ ! -f "$f" ]; then
        echo "FAIL: $f not found" >&2
        exit 1
    fi
done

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
count() { grep -cE -- "$1" "$2"; }

echo "=== the unit finishes a restart and starts none ==="
check "its one command is restart-vm --post-boot" "ExecStart=%h/.local/bin/ccy-sessions restart-vm --post-boot" \
    "$(grep -E '^ExecStart=' "$UNIT")"
check "it has exactly one ExecStart" "1" "$(count '^ExecStart=' "$UNIT")"
check "it names no mode that reboots" "0" "$(count '--no-reboot|--dry-run|restart-vm$' "$UNIT")"

echo ""
echo "=== it follows the restore without depending on it ==="
check "ordered after the session restore" "After=ccy-sessions-restore.service" \
    "$(grep -E '^After=' "$UNIT")"
check "no Requires= on the restore (one failed record must not stop it)" "0" "$(count '^(Requires|BindsTo)=' "$UNIT")"
check "an exec unit, so default.target does not wait on its prompt waits" "Type=exec" "$(grep -E '^Type=' "$UNIT")"
check "wanted by default.target" "WantedBy=default.target" "$(grep -E '^WantedBy=' "$UNIT")"

echo ""
echo "=== the play deploys it and ties its switch to the restore's ==="
check "the play deploys the unit beside the restore unit" "1" \
    "$(count 'dest: "/home/\{\{ user_login \}\}/.config/systemd/user/ccy-sessions-post-boot.service"' "$PLAY")"
enable_when="$(awk '/- name: Enable the ccy Session Post-Boot Unit/{f=1} f&&/when:/{print; exit}' "$PLAY")"
check "it is enabled under the restore's own switch" "      when: ccy_restore_sessions | default(false) | bool" "$enable_when"
leave_when="$(awk '/- name: Leave the ccy Session Post-Boot Unit Disabled/{f=1} f&&/when:/{print; exit}' "$PLAY")"
check "and its wants-symlink removed when the restore is off" "      when: not (ccy_restore_sessions | default(false) | bool)" "$leave_when"
check "the play writes no restart declaration file" "0" "$(count 'restart-vm-(reboot|guests)' "$PLAY")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
