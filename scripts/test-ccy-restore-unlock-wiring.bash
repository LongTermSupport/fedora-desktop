#!/usr/bin/env bash
# Check how play-claude-yolo.yml wires the unattended SSH unlock of a ccy session restore
# (Plan 00135 Task 6.2): the passphrase file the play writes and the restore unit's drop-in
# that names it.
#
# WHY THIS EXISTS. On a headless server the session restore (ccy-sessions restore, from the
# pinned lts-agentic-ccy release) unlocks the SSH key through the file the drop-in names. A
# play run that fails part-way must never leave a drop-in naming a file not yet written, or
# the next boot restores nothing, and the drop-in and the play must name the same path. The
# restore itself is ccy's and is tested there; the play and the drop-in are this
# repository's own files, so they are tested here.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
PLAY="$REPO_ROOT/playbooks/imports/play-claude-yolo.yml"
DROPIN="$REPO_ROOT/files/home/.config/systemd/user/ccy-sessions-restore.service.d/ssh-unlock.conf"

if [ ! -f "$PLAY" ]; then
    echo "FAIL: $PLAY not found" >&2
    exit 1
fi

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
yes_if() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}

echo "=== the play writes the file before the drop-in names it ==="
play_line() { grep -nxF -- "    - name: $1" "$PLAY" | cut -d: -f1; }
write_pp="$(play_line "Write The SSH Key Passphrase For Unattended Session Restore")"
deploy_dropin="$(play_line "Deploy The Restore Unit's SSH Unlock Drop-In")"
remove_dropin="$(play_line "Remove The Restore Unit's SSH Unlock Drop-In Where It Does Not Apply")"
remove_pp="$(play_line "Remove The Session Restore SSH Key Passphrase Where It Does Not Apply")"
check "the play writes the passphrase file before it deploys the drop-in" "yes" \
    "$(yes_if test -n "$write_pp" -a -n "$deploy_dropin" -a "${write_pp:-0}" -lt "${deploy_dropin:-0}")"
check "and removes the drop-in before the file" "yes" \
    "$(yes_if test -n "$remove_dropin" -a -n "$remove_pp" -a "${remove_dropin:-0}" -lt "${remove_pp:-0}")"

echo ""
echo "=== one path, written in two places ==="
check "the restore unit's drop-in exists" "yes" "$(yes_if test -f "$DROPIN")"
dropin_path="$(grep -oP '^Environment=CCY_RESTORE_SSH_PASSPHRASE_FILE=\K.*' "$DROPIN" 2>&1)"
play_path="$(grep -oP '^    ccy_restore_ssh_passphrase_file: "\K[^"]*' "$PLAY")"
check "the drop-in's path is the one the play writes" "/home/{{ user_login }}${dropin_path#%h}" "$play_path"
# A restore whose file is missing names play-claude-yolo.yml as the play that writes it, so
# that play must be the one writing the file.
check "play-claude-yolo.yml is the play that writes that file" "1" \
    "$(grep -cxF '            dest: "{{ ccy_restore_ssh_passphrase_file }}"' "$PLAY")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
