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
# The checks read PLAY and UNIT, which the environment may override; the last section runs this
# script over deliberately broken copies and requires each to fail, so a check that cannot go red
# shows up as a failed case.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
PLAY="${PLAY:-$REPO_ROOT/playbooks/imports/play-claude-yolo.yml}"
UNIT="${UNIT:-$REPO_ROOT/files/home/.config/systemd/user/ccy-sessions-post-boot.service}"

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
count() { grep -cE -e "$1" "$2"; }
# The text of one play task, from its "- name:" line to the next task or comment banner.
task_block() {
    awk -v name="$1" '
        $0 == "    - name: " name { f = 1; print; next }
        f && /^    (- name:|# ====)/ { exit }
        f { print }
    ' "$PLAY"
}
block_has() { printf '%s\n' "$1" | grep -cxF -e "$2"; }

echo "=== the unit finishes a restart and starts none ==="
check "its one command, after the wait, is restart-vm --post-boot" \
    "ExecStart=/usr/bin/bash -c 'while systemctl --user is-active --quiet ccy-sessions-set-going.service; do sleep 5; done; exec %h/.local/bin/ccy-sessions restart-vm --post-boot'" \
    "$(grep -E '^ExecStart=' "$UNIT")"
check "it has exactly one ExecStart" "1" "$(count '^ExecStart=' "$UNIT")"
exec_line="$(grep -E '^ExecStart=' "$UNIT")"
check "every restart-vm on its command line is the post-boot mode" "$(grep -o 'restart-vm' <<<"$exec_line" | wc -l)" \
    "$(grep -o 'restart-vm --post-boot' <<<"$exec_line" | wc -l)"
check "its command line names no dry run and no run without a reboot" "0" "$(grep -cE -e '--dry-run|--no-reboot' <<<"$exec_line")"
check "the wait is not a start-pre step (default.target would wait for it)" "0" "$(count '^ExecStartPre=' "$UNIT")"
check "and no start timeout stands in for one" "0" "$(count '^TimeoutStartSec=' "$UNIT")"

echo ""
echo "=== it follows the restore and waits out the boot's set-going ==="
check "ordered after the session restore" "1" "$(count '^After=ccy-sessions-restore.service$' "$UNIT")"
check "ordered after the set-going unit's start" "1" "$(count '^After=ccy-sessions-set-going.service$' "$UNIT")"
check "no Requires= on the restore (one failed record must not stop it)" "0" "$(count '^(Requires|BindsTo|Wants)=' "$UNIT")"
check "an exec unit, so default.target does not wait on its prompt waits" "Type=exec" "$(grep -E '^Type=' "$UNIT")"
check "wanted by default.target" "WantedBy=default.target" "$(grep -E '^WantedBy=' "$UNIT")"

echo ""
echo "=== the play deploys it and ties its switch to the restore's ==="
check "the play deploys the unit beside the restore unit" "1" \
    "$(count 'dest: "/home/\{\{ user_login \}\}/.config/systemd/user/ccy-sessions-post-boot.service"' "$PLAY")"
enable="$(task_block "Enable the ccy Session Post-Boot Unit")"
check "the enable task exists" "1" "$(block_has "$enable" "    - name: Enable the ccy Session Post-Boot Unit")"
check "it enables the post-boot unit" "1" "$(block_has "$enable" "        name: ccy-sessions-post-boot.service")"
check "in the user manager" "1" "$(block_has "$enable" "        scope: user")"
check "and really enables it" "1" "$(block_has "$enable" "        enabled: true")"
check "under the restore's own switch" "1" "$(block_has "$enable" "      when: ccy_restore_sessions | default(false) | bool")"
leave="$(task_block "Leave the ccy Session Post-Boot Unit Disabled")"
check "its wants-symlink is removed" "1" \
    "$(block_has "$leave" '        path: "/home/{{ user_login }}/.config/systemd/user/default.target.wants/ccy-sessions-post-boot.service"')"
check "as absent" "1" "$(block_has "$leave" "        state: absent")"
check "when the restore is off" "1" "$(block_has "$leave" "      when: not (ccy_restore_sessions | default(false) | bool)")"
assert="$(task_block "Assert The Restore Unit's Live State Matches The Opt-In")"
check "the live-manager check asks about the post-boot unit too" "1" \
    "$(block_has "$assert" "        or (('ccy-sessions-post-boot.service' in ccy_restore_readback.stdout)")"
check "the play writes no restart declaration file" "0" "$(count 'restart-vm-(reboot|guests)' "$PLAY")"

if [ -z "${CCY_POST_BOOT_MUTANT:-}" ]; then
    echo ""
    echo "=== each deliberate breakage turns the checks red ==="
    work="$(mktemp -d)"
    trap 'rm -rf "$work"' EXIT
    unit_text="$(<"$UNIT")"
    play_text="$(<"$PLAY")"
    mutant() {
        local label="$1" which="$2" old="$3" new="$4" text
        cp "$PLAY" "$work/play"
        cp "$UNIT" "$work/unit"
        if [ "$which" = unit ]; then text="$unit_text"; else text="$play_text"; fi
        if [ "${text/"$old"/"$new"}" = "$text" ]; then
            failed=$((failed + 1))
            printf '  FAIL  %s: the text to break is not there: %q\n' "$label" "$old" >&2
            return
        fi
        printf '%s\n' "${text/"$old"/"$new"}" > "$work/$which"
        if CCY_POST_BOOT_MUTANT=1 PLAY="$work/play" UNIT="$work/unit" bash "${BASH_SOURCE[0]}" > "$work/run.log" 2>&1; then
            failed=$((failed + 1))
            printf '  FAIL  %s: the checks still passed\n' "$label" >&2
        elif ! grep -q '^  FAIL  ' "$work/run.log"; then
            # Red without a failed check means the child died, not that a check caught it.
            failed=$((failed + 1))
            printf '  FAIL  %s: the run ended without any check failing\n' "$label" >&2
        else
            passed=$((passed + 1))
            printf '  PASS  %s (caught by: %s)\n' "$label" "$(grep -m1 '^  FAIL  ' "$work/run.log" | cut -c9-90)"
        fi
    }
    enable_tail="
      environment:
        XDG_RUNTIME_DIR: \"/run/user/{{ ansible_facts['getent_passwd'][user_login][1] }}\"
      when: ccy_restore_sessions | default(false) | bool

    - name: Leave the ccy Session Post-Boot"
    mutant "a Requires= on the restore" unit "Type=exec" $'Type=exec\nRequires=ccy-sessions-restore.service'
    mutant "Type=oneshot" unit "Type=exec" "Type=oneshot"
    mutant "a second ExecStart" unit "ExecStart=/usr/bin/bash" $'ExecStart=/bin/true\nExecStart=/usr/bin/bash'
    mutant "a dry run on the command line" unit "restart-vm --post-boot" "restart-vm --post-boot --dry-run"
    mutant "the bare full run" unit "restart-vm --post-boot" "restart-vm"
    mutant "no wait for the set-going unit" unit "while systemctl" "while false"
    mutant "the wait moved into a start-pre step" unit "ExecStart=/usr/bin/bash" "ExecStartPre=/usr/bin/bash"
    mutant "a start timeout standing in for the wait" unit "[Service]" $'[Service]\nTimeoutStartSec=30min'
    mutant "the enable task switched off" play "        enabled: true$enable_tail" "        enabled: false$enable_tail"
    mutant "the enable task off the restore's switch" play \
        "      when: ccy_restore_sessions | default(false) | bool

    - name: Leave the ccy Session Post-Boot" "      when: true

    - name: Leave the ccy Session Post-Boot"
    mutant "the live-manager check dropping the post-boot unit" play \
        "        or (('ccy-sessions-post-boot.service' in" "        or (('ccy-sessions-restore.service' in"
fi

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
