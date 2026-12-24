#!/usr/bin/env bash
# Check how play-claude-yolo.yml drives the units that finish a machine restart: the one call to
# the release's `ccy-sessions boot-units`, and the unattended SSH unlock it carries (Plan 00135
# Task 6.2, fedora-desktop#627).
#
# WHY THIS EXISTS. The restore, set-going and post-boot units and the restore's passphrase
# drop-in are ccy's text, written by `ccy-sessions boot-units enable` (from release v0.1.49; the pin names the one in use),
# so this repository carries no copy that could fight the verb. What stays here is the play's
# part: it writes the passphrase file, then passes its path; it removes the file only after
# the verb has removed the drop-in naming it, so a run that fails part-way never leaves a
# drop-in naming a file that is not there (the next boot would restore nothing); and it asks
# the live user manager whether the opt-in took.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
PLAY="$REPO_ROOT/playbooks/imports/play-claude-yolo.yml"
UNIT_DIR="$REPO_ROOT/files/home/.config/systemd/user"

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
play_line() { grep -nxF -- "    - name: $1" "$PLAY" | cut -d: -f1; }
# The text of one task, from its name line to the line before the next task or section rule.
task_block() {
    awk -v name="    - name: $1" '
        $0 == name { on = 1; print; next }
        on && /^    - name: / { exit }
        on && /^    # ===/ { exit }
        on { print }' "$PLAY"
}
# shellcheck source=scripts/lib/count-in.bash
source "$REPO_ROOT/scripts/lib/count-in.bash" || exit 1

echo "=== this repository carries no copy of ccy's boot units ==="
for unit in ccy-sessions-restore.service ccy-sessions-set-going.service.j2 \
    ccy-sessions-post-boot.service ccy-sessions-restore.service.d; do
    check "no $unit under files/home/.config/systemd/user" "no" "$(yes_if test -e "$UNIT_DIR/$unit")"
done
# The verb writes the drop-in at the name this repository used to deploy, so an installed old
# copy is overwritten in place; a copy kept here would be a second owner of the same file.
check "no ssh-unlock.conf anywhere under files/" "0" \
    "$(if found="$(find "$REPO_ROOT/files" -name 'ssh-unlock.conf' -printf x)"; then
        echo "${#found}"
    else echo "error: find could not search $REPO_ROOT/files"; fi)"
check "the play deploys none of the three units" "0" \
    "$(count_in "$PLAY" -E -e 'dest: "/home/\{\{ user_login \}\}/\.config/systemd/user/ccy-sessions-(restore|set-going|post-boot)\.service"')"
check "and no drop-in for the restore" "0" "$(count_in "$PLAY" -e 'ccy-sessions-restore.service.d')"

echo ""
echo "=== the play calls the release's verb ==="
enable="$(task_block "Install The ccy Boot Units")"
check "one install task exists" "yes" "$(yes_if test -n "$enable")"
check "it runs ccy-sessions boot-units enable" "yes" \
    "$(yes_if grep -qE "boot-units'?,? *'?enable" <<<"$enable")"
check "only where the restore is opted in" "1" \
    "$(count_in - -F -e "when: ccy_restore_sessions | default(false) | bool" <<<"$enable")"
check "it passes the passphrase file path only where the unlock applies" "yes" \
    "$(yes_if grep -q -- "--ssh-passphrase-file.*ccy_restore_ssh_passphrase_file.*if ccy_restore_ssh_unlock | bool" <<<"$enable")"
check "and the compact floor only where host_vars sets one" "yes" \
    "$(yes_if grep -q -- "--compact-floor-tokens.*ccy_restore_compact_floor_tokens.*if ccy_restore_compact_floor_tokens is defined" <<<"$enable")"
check "it is changed only when the verb says it wrote units" "1" "$(count_in - -F -e "'units written' in" <<<"$enable")"
disable="$(task_block "Remove The ccy Boot Units Where The Restore Is Not Opted In")"
check "a remove task exists, running boot-units disable" "yes" \
    "$(yes_if grep -qE "boot-units'?,? *'?disable" <<<"$disable")"
check "where the restore is not opted in" "1" \
    "$(count_in - -F -e "when: not (ccy_restore_sessions | default(false) | bool)" <<<"$disable")"
check "the play keeps no systemd module task for the restore or post-boot units" "0" \
    "$(count_in "$PLAY" -E -e '^        name: ccy-sessions-(restore|post-boot)\.service')"

echo ""
echo "=== the play writes the file before the verb names it ==="
write_pp="$(play_line "Write The SSH Key Passphrase For Unattended Session Restore")"
install="$(play_line "Install The ccy Boot Units")"
remove="$(play_line "Remove The ccy Boot Units Where The Restore Is Not Opted In")"
remove_pp="$(play_line "Remove The Session Restore SSH Key Passphrase Where It Does Not Apply")"
check "the passphrase file is written before the units are installed" "yes" \
    "$(yes_if test -n "$write_pp" -a -n "$install" -a "${write_pp:-0}" -lt "${install:-0}")"
check "the units (and so the drop-in) are removed before the file" "yes" \
    "$(yes_if test -n "$remove" -a -n "$remove_pp" -a "${remove:-0}" -lt "${remove_pp:-0}")"
check "the install runs after the play resolved the session user" "yes" \
    "$(yes_if test -n "$install" -a "${install:-0}" -gt "$(play_line "Resolve The Session User UID")")"

echo ""
echo "=== the play still asks the live manager whether the opt-in took ==="
assert="$(task_block "Assert The Restore Unit's Live State Matches The Opt-In")"
check "the live-manager check asks about the post-boot unit too" "yes" \
    "$(yes_if grep -qF "or (('ccy-sessions-post-boot.service' in ccy_restore_readback.stdout)" <<<"$assert")"
check "the play writes no restart declaration file" "0" "$(count_in "$PLAY" -E -e 'restart-vm-(reboot|guests)')"
check "play-claude-yolo.yml is the play that writes the passphrase file" "1" \
    "$(count_in "$PLAY" -xF -e '            dest: "{{ ccy_restore_ssh_passphrase_file }}"')"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
