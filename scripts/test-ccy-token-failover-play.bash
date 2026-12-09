#!/usr/bin/env bash
# Test that play-claude-yolo.yml installs ccy's session-token failover tool from the pinned release
# and runs it from an opt-in user timer (Plan 00280 Task 1.2).
#
# Static: it reads the play, the pin, the two unit files and the command-class table, and runs no
# play (never Ansible in the container). Each case names the fact it pins.
#
# `set -e` is deliberately NOT used: every case runs so the summary shows the whole picture, and
# each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PLAY="$ROOT/playbooks/imports/play-claude-yolo.yml"
PIN="$ROOT/files/usr/local/share/ccy/ccy-release.pin"
UNITS="$ROOT/files/home/.config/systemd/user"
CLASSES="$ROOT/src-go/command-classes.tsv"
PASS=0
FAIL=0

check() { # check <description> <command...>; a failing case prints what the command said
    local what="$1" out
    shift
    if out="$("$@" 2>&1)"; then
        PASS=$((PASS + 1))
        echo "PASS $what"
    else
        FAIL=$((FAIL + 1))
        echo "FAIL $what"
        [[ -z "$out" ]] || echo "     $out"
    fi
}

install_task() { # the import of the shared release-command task for the failover tool
    awk '/- name: Install the ccy-session-token-failover Command/ { on = 1 } on { print } on && /^$/ { exit }' "$PLAY"
}

retire_task() {
    awk '/- name: Retire the Old ccy Token Failover Units/ { on = 1 } on { print } on && /^$/ { exit }' "$PLAY"
}

install_is_machine_named() {
    local block
    block="$(install_task)"
    grep -q 'ccy_command_name: ccy-session-token-failover$' <<<"$block" &&
        grep -q 'ccy_command_dest: "/home/{{ user_login }}/.local/bin/_ccy-session-token-failover"' <<<"$block"
}

pin_names_both_architectures() {
    grep -q '^  ccy-session-token-failover-linux-amd64: [0-9a-f]\{64\}$' "$PIN" &&
        grep -q '^  ccy-session-token-failover-linux-arm64: [0-9a-f]\{64\}$' "$PIN"
}

service_runs_the_installed_name() {
    grep -q '^Type=oneshot$' "$UNITS/ccy-token-failover.service" &&
        grep -q '^ExecStart=%h/.local/bin/_ccy-session-token-failover$' "$UNITS/ccy-token-failover.service"
}

timer_is_a_timer_with_an_install_section() {
    grep -q '^\[Timer\]$' "$UNITS/ccy-token-failover.timer.j2" &&
        grep -q '^WantedBy=timers.target$' "$UNITS/ccy-token-failover.timer.j2" &&
        grep -q '^Persistent=true$' "$UNITS/ccy-token-failover.timer.j2"
}

timer_is_opt_in() {
    grep -q 'when: ccy_token_failover | default(false) | bool' "$PLAY" &&
        grep -q 'when: not (ccy_token_failover | default(false) | bool)' "$PLAY"
}

retire_stops_disables_and_removes() {
    local block
    block="$(retire_task)"
    grep -q 'ccy_token_failover_retired_units' <<<"$block" &&
        grep -q 'state: absent' <<<"$block"
}

retire_is_proved_not_found() {
    grep -q 'Assert the Retired ccy Token Failover Units Are Not Found' "$PLAY" &&
        grep -q 'not-found' "$PLAY"
}

class_row_is_machine() {
    grep -q $'^~/.local/bin/_ccy-session-token-failover\tMACHINE\tccy\t' "$CLASSES"
}

check "the play installs the failover tool under its machine-only name" install_is_machine_named
check "the pin names the failover asset for both architectures" pin_names_both_architectures
check "the service is a oneshot of the installed name" service_runs_the_installed_name
check "the timer is a persistent timer wanted by timers.target" timer_is_a_timer_with_an_install_section
check "the timer is enabled only where ccy_token_failover is declared" timer_is_opt_in
check "the retired units are stopped, disabled and removed from a variable" retire_stops_disables_and_removes
check "the retirement is proved not-found" retire_is_proved_not_found
check "the command is declared MACHINE in the class table" class_row_is_machine

echo ""
printf 'passed: %s   failed: %s\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
