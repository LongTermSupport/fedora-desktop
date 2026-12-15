#!/usr/bin/env bash
# Test that play-claude-yolo.yml installs ccy's session-token failover tool from the pinned release
# and runs it from an opt-in user timer, never beside the old tool's timer (Plan 00280 Task 1.2).
#
# Static: it reads the play, the pin, the two unit files and the command-class table, and runs no
# play (never Ansible in the container). Each case names the fact it pins. The rules that keep two
# failovers from running together are each proved twice: they hold on the real play, and they FAIL
# on a copy of the play with that rule's task taken out (a mutation), so a deleted gate is caught.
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
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
PASS=0
FAIL=0

T_STOP_TIMER="Stop and Disable the Old ccy Token Failover Timer"
T_WAIT="Wait for a Running Old ccy Token Failover Service to Finish"
T_STOP_SERVICE="Stop and Disable the Old ccy Token Failover Service"
T_REMOVE_SCRIPT="Remove the Old ccy Token Failover Script"
T_NEEDS_NEW="Assert Retiring the Old ccy Token Failover Leaves the New One Declared"
T_PROBE_OLD_TIMER="Probe the Old ccy Token Failover Timer Before the New One Starts"
T_ONE_TIMER="Assert No Old ccy Token Failover Timer Runs Beside the New One"
T_SPAN="Validate the ccy Token Failover Cadence as a systemd Time Span"
T_INPUTS_TOGETHER="Assert the ccy Failover Inputs Are Declared Together"
T_RENDER="Render the ccy Failover Inputs From host_vars"
T_RENDER_FAILED="Fail With the ccy Failover Input Helper's Reason"
T_WRITE_LISTS="Write the ccy Session Token Lists"
T_WRITE_DECL="Write the ccy Session Declarations"
INPUTS_GATE="when: ccy_failover_sessions is defined"

check() { # check <description> <command...>; a failing case prints what the command said
    local what="$1" out
    shift
    if out="$("$@" 2>&1)"; then
        PASS=$((PASS + 1))
        echo "PASS $what"
    else
        FAIL=$((FAIL + 1))
        echo "FAIL $what"
        if [[ -n "$out" ]]; then
            echo "     $out"
        fi
    fi
}

block() { # block <file> <task name>: the task's lines, up to the blank line that ends it
    awk -v n="- name: $2" '{ l = $0; sub(/^ */, "", l) } l == n { on = 1 } on { print } on && /^$/ { exit }' "$1"
}

without_task() { # without_task <file> <task name>: a copy of the play with that task removed
    local out="$WORK/mutant.yml"
    awk -v n="- name: $2" '{ l = $0; sub(/^ */, "", l) } l == n { skip = 1 } !skip { print } skip && /^$/ { skip = 0 }' "$1" >"$out"
    echo "$out"
}

without_line() { # without_line <file> <fixed text>: a copy of the play with every line holding it removed
    local out="$WORK/mutant-line.yml"
    grep -vF -- "$2" "$1" >"$out"
    echo "$out"
}

fails_on_mutant() { # fails_on_mutant <check function> <mutant file>: the check must refuse the mutant
    local out
    if out="$("$1" "$2" 2>&1)"; then
        echo "the check still passes with its rule removed, so it pins nothing"
        return 1
    fi
}

line_of() { grep -n -F -- "- name: $2" "$1" | head -n 1 | cut -d: -f1; }

install_is_machine_named() {
    local block
    block="$(block "$PLAY" "Install the ccy-session-token-failover Command")"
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

service_finds_ccy_and_podman() { # the user manager's own PATH may not hold ~/.local/bin
    grep -q '^Environment=PATH=%h/.local/bin:' "$UNITS/ccy-token-failover.service"
}

timer_is_a_timer_with_an_install_section() { # Persistent= only applies to OnCalendar, so it is absent
    grep -q '^\[Timer\]$' "$UNITS/ccy-token-failover.timer.j2" &&
        grep -q '^WantedBy=timers.target$' "$UNITS/ccy-token-failover.timer.j2" &&
        ! grep -q '^Persistent=' "$UNITS/ccy-token-failover.timer.j2"
}

timer_is_opt_in() {
    grep -q 'when: ccy_token_failover | default(false) | bool' "$PLAY" &&
        grep -q 'when: not (ccy_token_failover | default(false) | bool)' "$PLAY"
}

retire_is_gated() { # the old units and the old script go only where ccy_token_failover_retire_old is true
    grep -q "ccy_token_failover_retired_units: .*if (ccy_token_failover_retire_old | default(false) | bool) else \[\]" "${1:-$PLAY}" &&
        grep -q 'when: ccy_token_failover_retire_old | default(false) | bool' <<<"$(block "${1:-$PLAY}" "$T_REMOVE_SCRIPT")"
}

retire_is_graceful() { # the old timer first, a bounded wait for a running old service, then the service
    local f="${1:-$PLAY}" a b c
    a="$(line_of "$f" "$T_STOP_TIMER")"
    b="$(line_of "$f" "$T_WAIT")"
    c="$(line_of "$f" "$T_STOP_SERVICE")"
    [[ -n "$a" && -n "$b" && -n "$c" && "$a" -lt "$b" && "$b" -lt "$c" ]] &&
        grep -q 'retries:' <<<"$(block "$f" "$T_WAIT")" &&
        grep -q 'until:' <<<"$(block "$f" "$T_WAIT")"
}

one_timer_is_asserted() { # the new timer starts only where the old timer is neither enabled nor active
    local f="${1:-$PLAY}" assert_line enable_line
    assert_line="$(line_of "$f" "$T_ONE_TIMER")"
    enable_line="$(line_of "$f" "Enable the ccy Token Failover Timer")"
    grep -q 'UnitFileState' <<<"$(block "$f" "$T_PROBE_OLD_TIMER")" &&
        grep -q 'ansible.builtin.assert' <<<"$(block "$f" "$T_ONE_TIMER")" &&
        grep -q 'UnitFileState=enabled' <<<"$(block "$f" "$T_ONE_TIMER")" &&
        grep -q 'ActiveState=active' <<<"$(block "$f" "$T_ONE_TIMER")" &&
        [[ -n "$assert_line" && -n "$enable_line" && "$assert_line" -lt "$enable_line" ]]
}

retiring_needs_the_new_timer() { # retire_old without ccy_token_failover would leave no failover at all
    grep -q 'ccy_token_failover | default(false) | bool' <<<"$(block "${1:-$PLAY}" "$T_NEEDS_NEW")" &&
        grep -q 'ansible.builtin.assert' <<<"$(block "${1:-$PLAY}" "$T_NEEDS_NEW")"
}

interval_is_a_time_span() {
    grep -q 'systemd-analyze' <<<"$(block "${1:-$PLAY}" "$T_SPAN")" &&
        grep -q 'timespan' <<<"$(block "${1:-$PLAY}" "$T_SPAN")"
}

probes_run_under_check_mode() { # a read-only probe skipped by --check leaves its result undefined for the next task
    local f="${1:-$PLAY}" name missing=""
    while IFS= read -r name; do
        grep -q 'check_mode: false' <<<"$(block "$f" "$name")" || missing="$missing [$name]"
    done < <(awk '/^ *- name: (Probe|Read Back|Wait for|Validate)/ && /[Ff]ailover/ { sub(/^ *- name: /, ""); print }' "$f")
    [[ -z "$missing" ]] || {
        echo "no check_mode: false on:$missing"
        return 1
    }
}

retire_is_proved_not_found() {
    grep -q 'Assert the Retired ccy Token Failover Units Are Not Found' "$PLAY" &&
        grep -q 'not-found' "$PLAY"
}

inputs_are_declared_together() { # a token list with no sessions, or sessions with no tokens, is a typo
    local b
    b="$(block "${1:-$PLAY}" "$T_INPUTS_TOGETHER")"
    grep -q 'ansible.builtin.assert' <<<"$b" &&
        grep -q 'ccy_failover_tokens is defined' <<<"$b" &&
        grep -q 'ccy_failover_sessions is defined' <<<"$b"
}

# The private names reach the helper on stdin, which travels in the module's arguments. Neither
# argv nor `environment:` may carry them: Ansible puts a module's environment on the /bin/sh line
# it runs, which `ps` shows. no_log keeps the registered output (every name) out of -v; the next
# task fails with the helper's own reason, which names only the item that is wrong.
inputs_are_rendered_by_the_helper() {
    local f="${1:-$PLAY}" b
    b="$(block "$f" "$T_RENDER")"
    grep -q -- '- helpers.ccy_failover_inputs.cli' <<<"$b" &&
        grep -q 'stdin: "{{ .*ccy_failover_tokens.*ccy_failover_sessions.* | to_json }}"' <<<"$b" &&
        ! grep -q -E 'environment:|CCY_FAILOVER_INPUT' <<<"$b" &&
        ! grep -q -E 'ccy_failover_(tokens|sessions)' <<<"$(awk '/argv:/ { on = 1 } /chdir:/ { on = 0 } on' <<<"$b")" &&
        grep -q 'chdir: "{{ root_dir }}"' <<<"$b" &&
        grep -q 'no_log: true' <<<"$b" &&
        grep -q 'check_mode: false' <<<"$b" &&
        grep -q 'changed_when: false' <<<"$b"
}

render_failure_stops_the_play() { # no_log hides a failure's reason, so rc is checked by a task that prints stderr
    local f="${1:-$PLAY}" r fail_line
    r="$(block "$f" "$T_RENDER")"
    fail_line="$(line_of "$f" "$T_RENDER_FAILED")"
    grep -q 'failed_when: false  # FAIL-FAST-OK:' <<<"$r" &&
        grep -q 'ansible.builtin.fail' <<<"$(block "$f" "$T_RENDER_FAILED")" &&
        grep -q 'ccy_failover_inputs_rendered.rc != 0' <<<"$(block "$f" "$T_RENDER_FAILED")" &&
        grep -q 'ccy_failover_inputs_rendered.stderr' <<<"$(block "$f" "$T_RENDER_FAILED")" &&
        [[ -n "$fail_line" && "$fail_line" -gt "$(line_of "$f" "$T_RENDER")" && "$fail_line" -lt "$(line_of "$f" "$T_WRITE_LISTS")" ]]
}

inputs_are_written_private() { # 0600, owned by the user, from the helper's output, never shown as a diff
    local f="${1:-$PLAY}" task out=""
    for task in "$T_WRITE_LISTS" "$T_WRITE_DECL"; do
        local b
        b="$(block "$f" "$task")"
        grep -q 'mode: "0600"' <<<"$b" &&
            grep -q 'owner: "{{ user_login }}"' <<<"$b" &&
            grep -q 'diff: false' <<<"$b" &&
            grep -q 'ccy_failover_inputs_rendered.stdout | from_json' <<<"$b" || out="$out [$task]"
    done
    [[ -z "$out" ]] || {
        echo "not written 0600 by the user from the helper's output, with no diff:$out"
        return 1
    }
}

inputs_are_gated_on_their_var_only() { # written wherever declared, whether or not the failover runs
    local f="${1:-$PLAY}" task out=""
    for task in "$T_RENDER" "$T_WRITE_LISTS" "$T_WRITE_DECL"; do
        local b
        b="$(block "$f" "$task")"
        grep -q -F "$INPUTS_GATE" <<<"$b" && ! grep -q 'ccy_token_failover' <<<"$b" || out="$out [$task]"
    done
    [[ -z "$out" ]] || {
        echo "not gated on ccy_failover_sessions alone:$out"
        return 1
    }
}

inputs_are_written_after_rendering() {
    local f="${1:-$PLAY}" r l d
    r="$(line_of "$f" "$T_RENDER")"
    l="$(line_of "$f" "$T_WRITE_LISTS")"
    d="$(line_of "$f" "$T_WRITE_DECL")"
    [[ -n "$r" && -n "$l" && -n "$d" && "$r" -lt "$l" && "$r" -lt "$d" ]]
}

inputs_are_checked_before_any_change() { # a bad input stops the play before its first file task
    local f="${1:-$PLAY}" first_change fail_line
    first_change="$(grep -n -E '^ +ansible\.builtin\.(file|copy|template|lineinfile|blockinfile|get_url):' "$f" | head -n 1 | cut -d: -f1)"
    fail_line="$(line_of "$f" "$T_RENDER_FAILED")"
    [[ -n "$first_change" && -n "$fail_line" && "$fail_line" -lt "$first_change" &&
        "$(line_of "$f" "$T_INPUTS_TOGETHER")" -lt "$first_change" ]] || {
        echo "the inputs are checked at line ${fail_line:-none}, after the first change at line ${first_change:-none}"
        return 1
    }
}

no_other_writer_is_claimed() { # this play is the laptop's one writer of the two files
    ! grep -q "the estate's sessions play writes" "$PLAY"
}

example_names_no_real_value() { # the .dist example declares both, commented, with placeholders for every name
    local dist="${1:-$ROOT/environment/localhost/host_vars/localhost.yml.dist}" example stripped
    example="$(awk '/^# ccy_failover_tokens:/ { on = 1 } on && !/^#/ { exit } on' "$dist")"
    stripped="$(awk '{ gsub(/<[a-z]*>/, ""); print }' <<<"$example")"
    grep -q '^# ccy_failover_sessions:' <<<"$example" &&
        ! grep -q -E '\[[^]]*[A-Za-z0-9][^]]*\]' <<<"$stripped" &&
        grep -q -E '^#  +- name: ccy-$' <<<"$stripped" &&
        ! awk '/name: / && !/name: ccy-$/ { found = 1 } END { exit !found }' <<<"$stripped" &&
        grep -q -E '^#  +dir: /path/to/' <<<"$stripped"
}

class_row_is_machine() {
    grep -q $'^~/.local/bin/_ccy-session-token-failover\tMACHINE\tccy\t' "$CLASSES"
}

check "the play installs the failover tool under its machine-only name" install_is_machine_named
check "the pin names the failover asset for both architectures" pin_names_both_architectures
check "the service is a oneshot of the installed name" service_runs_the_installed_name
check "the service sets a PATH that holds the installed commands" service_finds_ccy_and_podman
check "the timer is a timer wanted by timers.target, with no Persistent= that does nothing" timer_is_a_timer_with_an_install_section
check "the timer is enabled only where ccy_token_failover is declared" timer_is_opt_in
check "the retirement is gated on ccy_token_failover_retire_old" retire_is_gated
check "the retirement gate is held: it fails with the gate removed" fails_on_mutant retire_is_gated "$(without_line "$PLAY" "when: ccy_token_failover_retire_old | default(false) | bool")"
check "the old timer is stopped first, a running old service is waited for, then it is stopped" retire_is_graceful
check "the graceful order is held: it fails with the wait removed" fails_on_mutant retire_is_graceful "$(without_task "$PLAY" "$T_WAIT")"
check "the new timer starts only where the old timer is neither enabled nor active" one_timer_is_asserted
check "the one-timer rule is held: it fails with the assert removed" fails_on_mutant one_timer_is_asserted "$(without_task "$PLAY" "$T_ONE_TIMER")"
check "retiring the old tool needs the new timer declared" retiring_needs_the_new_timer
check "that rule is held: it fails with the assert removed" fails_on_mutant retiring_needs_the_new_timer "$(without_task "$PLAY" "$T_NEEDS_NEW")"
check "the cadence is validated as a systemd time span" interval_is_a_time_span
check "the read-only probes run under --check" probes_run_under_check_mode
check "the retirement is proved not-found" retire_is_proved_not_found
check "the command is declared MACHINE in the class table" class_row_is_machine
check "the two failover inputs are declared together or not at all" inputs_are_declared_together
check "that rule is held: it fails with the assert removed" fails_on_mutant inputs_are_declared_together "$(without_task "$PLAY" "$T_INPUTS_TOGETHER")"
check "the inputs are rendered by the tested helper, the names on its stdin, never in argv or its environment" inputs_are_rendered_by_the_helper
check "that rule is held: it fails with no_log removed" fails_on_mutant inputs_are_rendered_by_the_helper "$(without_line "$PLAY" "no_log: true")"
check "a render failure stops the play with the helper's reason" render_failure_stops_the_play
check "that rule is held: it fails with the fail task removed" fails_on_mutant render_failure_stops_the_play "$(without_task "$PLAY" "$T_RENDER_FAILED")"
check "both input files are written 0600, owned by the user, from the helper's output, with no diff" inputs_are_written_private
check "that rule is held: it fails with the mode removed" fails_on_mutant inputs_are_written_private "$(without_line "$PLAY" 'mode: "0600"')"
check "the inputs are written wherever declared, whether or not the failover timer runs" inputs_are_gated_on_their_var_only
check "that gate is held: it fails with the gate removed" fails_on_mutant inputs_are_gated_on_their_var_only "$(without_line "$PLAY" "$INPUTS_GATE")"
check "the files are written only after the helper has rendered them" inputs_are_written_after_rendering
check "the inputs are checked before the play changes anything" inputs_are_checked_before_any_change
check "the play claims no other writer of the two files" no_other_writer_is_claimed
check "the host_vars example declares both inputs, commented, with placeholders for every name" example_names_no_real_value
REAL_NAME_DIST="$WORK/real-name.dist"
awk '{ sub(/group: \[<token>, <token>\]/, "group: [sometoken, <token>]"); print }' "$ROOT/environment/localhost/host_vars/localhost.yml.dist" >"$REAL_NAME_DIST"
check "that rule is held: it fails on an example naming a real-looking token" fails_on_mutant example_names_no_real_value "$REAL_NAME_DIST"

echo ""
printf 'passed: %s   failed: %s\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
