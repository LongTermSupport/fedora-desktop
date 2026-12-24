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
T_INPUTS_TOGETHER="Assert the ccy Failover Inputs Are Declared Together"
T_RENDER="Render the ccy Failover Inputs From host_vars"
T_RENDER_FAILED="Fail With the ccy Failover Input Helper's Reason"
T_WRITE_LISTS="Write the ccy Session Token Lists"
T_WRITE_DECL="Write the ccy Session Declarations"
INPUTS_COND="ccy_failover_sessions is defined"

# has_gate <block text> <condition>: the task is gated on the condition, whether `when:` holds it on
# one line or as an item of a list (a write guarded by the dry-run register rule has a list, the
# gate its first item).
has_gate() { grep -q -F -e "when: $2" -e "- $2" <<<"$1"; }

# A file a check could not read is recorded in READ_ERRORS, and check fails any case that left one:
# most checks are also run on a mutant copy of the play and must FAIL there, so a read that failed
# (grep's 2, awk or ansible failing) would otherwise pass as a refused mutant or a missing line.
READ_ERRORS="$WORK/read-errors"
read_failed() { printf '%s\n' "$*" >>"$READ_ERRORS"; }
# in_file <file> <grep args...> — grep -q on the file: 0 found, 1 not, 2 recorded as a failed read.
in_file() {
    local file="$1" rc=0
    shift
    grep -q "$@" -- "$file" || rc=$?
    case "$rc" in
        0) return 0 ;;
        1) return 1 ;;
        *)
            read_failed "grep could not read $file (exit $rc)"
            return 2
            ;;
    esac
}

check() { # check <description> <command...>; a failing case prints what the command said
    local what="$1" out rc=0
    shift
    : >"$READ_ERRORS"
    out="$("$@" 2>&1)" || rc=$?
    if [[ -s "$READ_ERRORS" ]]; then
        out="a read failed, so nothing was checked: $(cat "$READ_ERRORS")"
        rc=2
    fi
    if [[ "$rc" -eq 0 ]]; then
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
    awk -v n="- name: $2" '{ l = $0; sub(/^ */, "", l) } l == n { on = 1 } on { print } on && /^$/ { exit }' "$1" ||
        read_failed "awk could not read $1"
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

line_of() { # line_of <file> <task name>: the line of its first task of that name; none when absent
    local hit rc=0
    hit="$(grep -n -m1 -F -- "- name: $2" "$1")" || rc=$?
    case "$rc" in
        0) printf '%s\n' "${hit%%:*}" ;;
        1) ;;
        *) read_failed "grep could not read $1 (exit $rc)" ;;
    esac
}

install_is_machine_named() {
    local block
    block="$(block "$PLAY" "Install the ccy-session-token-failover Command")"
    grep -q 'ccy_command_name: ccy-session-token-failover$' <<<"$block" &&
        grep -q 'ccy_command_dest: "/home/{{ user_login }}/.local/bin/_ccy-session-token-failover"' <<<"$block"
}

pin_names_both_architectures() {
    in_file "$PIN" -e '^  ccy-session-token-failover-linux-amd64: [0-9a-f]\{64\}$' &&
        in_file "$PIN" -e '^  ccy-session-token-failover-linux-arm64: [0-9a-f]\{64\}$'
}

T_ENABLE_FAILOVER="Enable the ccy Token Failover Timer"
T_DISABLE_FAILOVER="Disable the ccy Token Failover Timer Where It Is Not Declared"
T_INTERVAL_RETIRED="Assert the ccy Token Failover Interval Is No Longer Declared"

release_owns_the_failover_units() { # ccy writes the two units; a copy here would be rewritten at every restore
    [[ ! -e "$UNITS/ccy-token-failover.service" && ! -e "$UNITS/ccy-token-failover.timer.j2" ]] &&
        ! grep -q 'ccy-token-failover.service"' <(grep -v '^ *#' "$PLAY" | grep -F 'dest:')
}

failover_is_enabled_through_ccy() {
    local b
    b="$(block "${1:-$PLAY}" "$T_ENABLE_FAILOVER")"
    grep -q 'ccy-sessions' <<<"$b" &&
        grep -q 'failover' <<<"$b" &&
        grep -q 'enable' <<<"$b" &&
        grep -q 'XDG_RUNTIME_DIR' <<<"$b" &&
        grep -q 'when: ccy_token_failover | default(false) | bool' <<<"$b"
}

failover_is_disabled_through_ccy_where_not_declared() {
    local b
    b="$(block "${1:-$PLAY}" "$T_DISABLE_FAILOVER")"
    grep -q 'ccy-sessions' <<<"$b" &&
        grep -q 'failover' <<<"$b" &&
        grep -q 'disable' <<<"$b" &&
        grep -q 'when: not (ccy_token_failover | default(false) | bool)' <<<"$b"
}

interval_is_refused() { # the release's timer runs once a minute; a declared cadence would be silently ignored
    local b
    b="$(block "${1:-$PLAY}" "$T_INTERVAL_RETIRED")"
    grep -q 'ansible.builtin.assert' <<<"$b" &&
        grep -q 'ccy_token_failover_interval is not defined' <<<"$b"
}

retire_is_gated() { # the old units and the old script go only where ccy_token_failover_retire_old is true
    in_file "${1:-$PLAY}" "ccy_token_failover_retired_units: .*if (ccy_token_failover_retire_old | default(false) | bool) else \[\]" &&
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
    in_file "$PLAY" -e 'Assert the Retired ccy Token Failover Units Are Not Found' &&
        in_file "$PLAY" -e 'not-found'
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
        has_gate "$b" "$INPUTS_COND" && ! grep -q 'ccy_token_failover' <<<"$b" || out="$out [$task]"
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
    local hit rc=0
    hit="$(grep -n -m1 -E '^ +ansible\.builtin\.(file|copy|template|lineinfile|blockinfile|get_url):' "$f")" || rc=$?
    case "$rc" in
        0) first_change="${hit%%:*}" ;;
        1) first_change="" ;;
        *)
            read_failed "grep could not read $f (exit $rc)"
            return 2
            ;;
    esac
    fail_line="$(line_of "$f" "$T_RENDER_FAILED")"
    [[ -n "$first_change" && -n "$fail_line" && "$fail_line" -lt "$first_change" &&
        "$(line_of "$f" "$T_INPUTS_TOGETHER")" -lt "$first_change" ]] || {
        echo "the inputs are checked at line ${fail_line:-none}, after the first change at line ${first_change:-none}"
        return 1
    }
}

no_other_writer_is_claimed() { # this play is the laptop's one writer of the two files
    ! in_file "$PLAY" -e "the estate's sessions play writes"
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
    in_file "$CLASSES" -e $'^~/.local/bin/_ccy-session-token-failover\tMACHINE\tccy\t'
}

T_SW_INSTALL="Install the ccy-session-screen-watch Command"
T_SW_ENABLE="Enable the ccy Session Screen Watch"

screen_watch_is_enabled_by_the_play() { # hosts are IaC: the release's unit is enabled by the play, never by hand
    local b
    b="$(block "${1:-$PLAY}" "$T_SW_ENABLE")"
    grep -q 'ccy-sessions' <<<"$b" &&
        grep -q 'screen-watch' <<<"$b" &&
        grep -q 'enable' <<<"$b" &&
        grep -q 'XDG_RUNTIME_DIR' <<<"$b"
}

screen_watch_is_opt_in_until_teamchat_has_the_verb() { # default off; the commit that pins a teamchat with the notice verb flips it
    grep -q -- '- ccy_screen_watch | default(false) | bool' <<<"$(block "${1:-$PLAY}" "$T_SW_ENABLE")" &&
        ! grep -q 'ccy_screen_watch | default(true)' "${1:-$PLAY}"
}

screen_watch_is_enabled_after_its_command_is_installed() { # enable refuses a unit whose binary is not there
    local f="${1:-$PLAY}" a b
    a="$(line_of "$f" "$T_SW_INSTALL")"
    b="$(line_of "$f" "$T_SW_ENABLE")"
    [[ -n "$a" && -n "$b" && "$a" -lt "$b" ]]
}

screen_watch_reports_a_change_only_when_it_wrote_units() { # a second run must report no change
    grep -q 'changed_when:.*units written' <<<"$(block "${1:-$PLAY}" "$T_SW_ENABLE")"
}

T_TMUX_PROBE="Probe the tmux Version"
T_TMUX_ASSERT="Assert tmux Is 3.2 or Newer"

tmux_version_is_probed() { # a restored session starts with tmux new-session -e (3.2): an older tmux fails it after a reboot
    local b
    b="$(block "${1:-$PLAY}" "$T_TMUX_PROBE")"
    grep -q 'tmux' <<<"$b" &&
        grep -q -- '-V' <<<"$b" &&
        grep -q 'check_mode: false' <<<"$b" &&
        grep -q 'register:' <<<"$b"
}

tmux_version_is_asserted() {
    local b
    b="$(block "${1:-$PLAY}" "$T_TMUX_ASSERT")"
    grep -q 'ansible.builtin.assert' <<<"$b" &&
        grep -q "version('3.2', '>=')" <<<"$b" &&
        grep -q 'fail_msg' <<<"$b"
}

tmux_is_checked_before_the_units_are_enabled() {
    local f="${1:-$PLAY}" a b
    a="$(line_of "$f" "$T_TMUX_ASSERT")"
    b="$(line_of "$f" "$T_SW_ENABLE")"
    [[ -n "$a" && -n "$b" && "$a" -lt "$b" ]]
}

major_only_tmux_regex() { # a copy of the play whose tmux condition reads only the major number
    local out="$WORK/mutant-tmux.yml"
    awk '/regex_search/ { gsub(/\[0-9\]\+\[\.\]\[0-9\]\+/, "[0-9]+") } { print }' "$1" >"$out"
    echo "$out"
}

tmux_assert_is_skipped_in_check_mode_without_tmux() { # --check installs nothing, so a fresh host has no tmux to read
    grep -q 'when: not (ansible_check_mode and ccy_tmux_version.rc != 0)' <<<"$(block "${1:-$PLAY}" "$T_TMUX_ASSERT")"
}

tmux_expression_gives_the_right_answers() { # runs the play's own condition through ansible's Jinja, not a copy of it
    local f="${1:-$PLAY}" expr cfg="$WORK/empty-ansible.cfg" sample want got
    expr="$(awk '/regex_search/ { sub(/^ *- /, ""); print; exit }' <<<"$(block "$f" "$T_TMUX_ASSERT")")"
    [[ -n "$expr" ]] || {
        echo "no tmux version condition found in the assert"
        return 1
    }
    printf '[defaults]\n' >"$cfg"
    for pair in "tmux 3.3a|true" "tmux 3.10|true" "tmux 3.1|false" "tmux master|false"; do
        sample="${pair%|*}"
        want="${pair#*|}"
        # An ansible that could not run is a failed read, never a refused mutant.
        if ! said="$(ANSIBLE_CONFIG="$cfg" ansible localhost -m ansible.builtin.debug \
            -a "msg={{ $expr }}" -e "{\"ccy_tmux_version\": {\"stdout\": \"$sample\", \"rc\": 0}}" 2>&1)"; then
            read_failed "ansible could not evaluate the tmux condition for \"$sample\": $said"
            return 2
        fi
        got="$(awk '/"msg"/ { print $NF }' <<<"$said")"
        [[ "$got" == "$want" ]] || {
            echo "\"$sample\" gave '$got', wanted '$want'"
            return 1
        }
    done
}

failover_timer_is_off_unless_declared() { # ccy's failover moves a session without compacting first, so no host gets the timer by default
    ! in_file "${1:-$PLAY}" -e 'ccy_token_failover | default(true)' &&
        in_file "${1:-$PLAY}" -e 'ccy_token_failover | default(false) | bool'
}

failover_default_turned_on() { # a copy of the play whose failover switch defaults to on
    local out="$WORK/mutant-failover-on.yml"
    awk '{ gsub(/ccy_token_failover \| default\(false\)/, "ccy_token_failover | default(true)"); print }' "$1" >"$out"
    echo "$out"
}

T_STATE_DIR="Ensure the ccy State Directory Exists Where the Failover Is Declared"
T_MARKER_WRITE="Write the ccy Failover Opt-In Marker Where the Failover Is Declared"
T_MARKER_REMOVE="Remove the ccy Failover Opt-In Marker Where the Failover Is Not Declared"
DECLARED_COND='ccy_token_failover | default(false) | bool'

marker_is_written_only_where_declared_before_the_enable() { # ccy v0.1.32 restore enables the timer only where the marker exists, so only a declaring host may have it
    local f="${1:-$PLAY}" d w e
    grep -q 'failover-autostart' <<<"$(block "$f" "$T_MARKER_WRITE")" &&
        grep -q 'content: ""' <<<"$(block "$f" "$T_MARKER_WRITE")" &&
        grep -q 'force: false' <<<"$(block "$f" "$T_MARKER_WRITE")" &&
        grep -q 'owner: "{{ user_login }}"' <<<"$(block "$f" "$T_MARKER_WRITE")" &&
        has_gate "$(block "$f" "$T_MARKER_WRITE")" "$DECLARED_COND" &&
        has_gate "$(block "$f" "$T_STATE_DIR")" "$DECLARED_COND" || return 1
    d="$(line_of "$f" "$T_STATE_DIR")"
    w="$(line_of "$f" "$T_MARKER_WRITE")"
    e="$(line_of "$f" "$T_ENABLE_FAILOVER")"
    [[ -n "$d" && -n "$w" && -n "$e" && "$d" -lt "$w" && "$w" -lt "$e" ]]
}

marker_is_removed_before_the_disable_where_not_declared() {
    local f="${1:-$PLAY}" r x b
    b="$(block "$f" "$T_MARKER_REMOVE")"
    grep -q 'failover-autostart' <<<"$b" &&
        grep -q 'state: absent' <<<"$b" &&
        grep -q -F 'when: not (ccy_token_failover | default(false) | bool)' <<<"$b" || return 1
    r="$(line_of "$f" "$T_MARKER_REMOVE")"
    x="$(line_of "$f" "$T_DISABLE_FAILOVER")"
    [[ -n "$r" && -n "$x" && "$r" -lt "$x" ]]
}

marker_written_unconditionally() { # a copy of the play whose marker is written on every host
    local out="$WORK/mutant-marker-always.yml"
    awk -v n="- name: $T_MARKER_WRITE" '
        { l = $0; sub(/^ */, "", l) }
        l == n { on = 1 }
        on && (/when: ccy_token_failover/ || /- ccy_token_failover \| default/) { on = 0; next }
        { print }' "$1" >"$out"
    echo "$out"
}

swapped_notice_task_names() { # a copy of the play with the probe and the assert exchanging names
    local out="$WORK/mutant-swap.yml"
    awk -v p="$T_NOTICE_PROBE" -v a="$T_NOTICE_ASSERT" '
        $0 == "    - name: " p { print "    - name: " a; next }
        $0 == "    - name: " a { print "    - name: " p; next }
        { print }' "$1" >"$out"
    echo "$out"
}

reworded_notice_message() { # a copy of the play whose assert no longer says what it needs
    local out="$WORK/mutant-words.yml"
    awk '{ gsub(/needs a teamchat with the/, "wants some teamchat"); print }' "$1" >"$out"
    echo "$out"
}

T_NOTICE_PROBE="Probe the teamchat Notice Verb"
T_NOTICE_ASSERT="Assert the teamchat Has the Notice Verb the ccy Screen Watch Needs"

notice_verb_is_probed_before_the_screen_watch() { # ccy's enable refuses a teamchat with no notice verb
    local f="${1:-$PLAY}" b p a c
    b="$(block "$f" "$T_NOTICE_PROBE")"
    p="$(line_of "$f" "$T_NOTICE_PROBE")"
    a="$(line_of "$f" "$T_NOTICE_ASSERT")"
    c="$(line_of "$f" "$T_SW_ENABLE")"
    grep -q 'teamchat, help, notice' <<<"$b" &&
        grep -q 'check_mode: false' <<<"$b" &&
        grep -q 'failed_when: false  # FAIL-FAST-OK:' <<<"$b" &&
        grep -q -- '- ccy_screen_watch | default(false) | bool' <<<"$b" &&
        [[ -n "$p" && -n "$a" && -n "$c" && "$p" -lt "$a" && "$a" -lt "$c" ]]
}

missing_notice_verb_fails_the_play() { # fail fast: a wanted detector on a teamchat that cannot feed it is an error, never a skip
    local b
    b="$(block "${1:-$PLAY}" "$T_NOTICE_ASSERT")"
    grep -q 'ansible.builtin.assert' <<<"$b" &&
        grep -q 'ccy_teamchat_notice.rc == 0' <<<"$b" &&
        grep -q 'fail_msg' <<<"$b" &&
        grep -q 'needs a teamchat with the .notice. verb' <<<"$b" &&
        grep -q 'Plan 00019' <<<"$b" &&
        grep -q -- '- ccy_screen_watch | default(false) | bool' <<<"$b" &&
        ! grep -q 'ansible.builtin.debug' <<<"$b"
}

no_skip_and_warn_is_left_in_the_screen_watch_tasks() {
    ! grep -q 'Warn the ccy Screen Watch' "${1:-$PLAY}"
}

units_are_driven_by_the_right_verbs() { # the word alone matched the register name: pin the argv and the change report
    local s f d
    s="$(block "${1:-$PLAY}" "$T_SW_ENABLE")"
    f="$(block "${1:-$PLAY}" "$T_ENABLE_FAILOVER")"
    d="$(block "${1:-$PLAY}" "$T_DISABLE_FAILOVER")"
    grep -q 'screen-watch, enable\]' <<<"$s" &&
        grep -q "changed_when: \"'units written' in ccy_screen_watch_enable.stdout\"" <<<"$s" &&
        grep -q 'failover, enable\]' <<<"$f" &&
        grep -q "changed_when: \"'units written' in ccy_token_failover_enable.stdout\"" <<<"$f" &&
        grep -q 'failover, disable\]' <<<"$d" &&
        grep -q "changed_when: \"'DISABLED' in ccy_token_failover_disable.stdout\"" <<<"$d"
}

interval_refusal_has_no_when() { # intended: a host with the timer off but the variable declared is refused too
    ! grep -q '^      when:' <<<"$(block "${1:-$PLAY}" "$T_INTERVAL_RETIRED")"
}

tmux_assert_survives_odd_probes() { # no digits in the output, or no tmux at all, reaches the message
    local p a
    p="$(block "${1:-$PLAY}" "$T_TMUX_PROBE")"
    a="$(block "${1:-$PLAY}" "$T_TMUX_ASSERT")"
    grep -q 'failed_when: false  # FAIL-FAST-OK:' <<<"$p" &&
        grep -q 'ccy_tmux_version.rc == 0' <<<"$a" &&
        grep -q "default('0'" <<<"$a"
}

check "the teamchat notice verb is probed before the screen watch is enabled" notice_verb_is_probed_before_the_screen_watch
check "that probe is held: it fails with the probe removed" fails_on_mutant notice_verb_is_probed_before_the_screen_watch "$(without_task "$PLAY" "$T_NOTICE_PROBE")"
check "the probe must come before its assert: swapped names fail" fails_on_mutant notice_verb_is_probed_before_the_screen_watch "$(swapped_notice_task_names "$PLAY")"
check "the assert's message is pinned: a reworded one fails" fails_on_mutant missing_notice_verb_fails_the_play "$(reworded_notice_message "$PLAY")"
check "a missing notice verb fails the play with the reason" missing_notice_verb_fails_the_play
check "that failure is held: it fails with the assert removed" fails_on_mutant missing_notice_verb_fails_the_play "$(without_task "$PLAY" "$T_NOTICE_ASSERT")"
check "no skip-and-warn task is left for the screen watch" no_skip_and_warn_is_left_in_the_screen_watch_tasks
check "each unit task runs the right verb and reports a change only on its own line" units_are_driven_by_the_right_verbs
check "the disable is held: it fails with the task removed" fails_on_mutant failover_is_disabled_through_ccy_where_not_declared "$(without_task "$PLAY" "$T_DISABLE_FAILOVER")"
check "the interval refusal holds whether or not the timer is declared" interval_refusal_has_no_when
check "the tmux assert reaches its message on odd probe output" tmux_assert_survives_odd_probes
check "the tmux assert is skipped in check mode where tmux is not installed yet" tmux_assert_is_skipped_in_check_mode_without_tmux
check "the tmux condition, run through ansible, passes 3.3a and 3.10 and refuses 3.1 and a build with no number" tmux_expression_gives_the_right_answers
check "the opt-in marker is written only where declared, before the timer is enabled" marker_is_written_only_where_declared_before_the_enable
check "that is held: it fails with the marker task removed" fails_on_mutant marker_is_written_only_where_declared_before_the_enable "$(without_task "$PLAY" "$T_MARKER_WRITE")"
check "that is held: it fails with the marker written on every host" fails_on_mutant marker_is_written_only_where_declared_before_the_enable "$(marker_written_unconditionally "$PLAY")"
check "the marker is removed before the disable where the failover is not declared" marker_is_removed_before_the_disable_where_not_declared
check "that is held: it fails with the removal task removed" fails_on_mutant marker_is_removed_before_the_disable_where_not_declared "$(without_task "$PLAY" "$T_MARKER_REMOVE")"
check "the failover timer is off unless ccy_token_failover is declared" failover_timer_is_off_unless_declared
check "that default is held: a play defaulting it on fails" fails_on_mutant failover_timer_is_off_unless_declared "$(failover_default_turned_on "$PLAY")"
check "the tmux condition is held: a major-only regex fails the run" fails_on_mutant tmux_expression_gives_the_right_answers "$(major_only_tmux_regex "$PLAY")"
check "the play probes the tmux version" tmux_version_is_probed
check "the play asserts tmux 3.2 or newer with a message" tmux_version_is_asserted
check "that assert is held: it fails with the assert removed" fails_on_mutant tmux_version_is_asserted "$(without_task "$PLAY" "$T_TMUX_ASSERT")"
check "tmux is checked before the ccy units are enabled" tmux_is_checked_before_the_units_are_enabled
check "the play enables the screen-watch unit through ccy-sessions" screen_watch_is_enabled_by_the_play
check "the screen watch is opt-in (default off) until a teamchat with the notice verb is pinned" screen_watch_is_opt_in_until_teamchat_has_the_verb
check "the screen watch is enabled after its command is installed" screen_watch_is_enabled_after_its_command_is_installed
check "the screen-watch enable reports a change only when it wrote units" screen_watch_reports_a_change_only_when_it_wrote_units
check "the enabling is held: it fails with the task removed" fails_on_mutant screen_watch_is_enabled_by_the_play "$(without_task "$PLAY" "$T_SW_ENABLE")"
check "the opt-in is held: it fails with the gate removed" fails_on_mutant screen_watch_is_opt_in_until_teamchat_has_the_verb "$(without_line "$PLAY" "- ccy_screen_watch | default(false) | bool")"
check "the play installs the failover tool under its machine-only name" install_is_machine_named
check "the pin names the failover asset for both architectures" pin_names_both_architectures
check "the release owns the failover units: the play deploys no copy of them" release_owns_the_failover_units
check "the timer is enabled through ccy-sessions where ccy_token_failover is declared" failover_is_enabled_through_ccy
check "the enabling is held: it fails with the task removed" fails_on_mutant failover_is_enabled_through_ccy "$(without_task "$PLAY" "$T_ENABLE_FAILOVER")"
check "the timer is disabled through ccy-sessions where it is not declared" failover_is_disabled_through_ccy_where_not_declared
check "a declared ccy_token_failover_interval is refused, never ignored" interval_is_refused
check "that refusal is held: it fails with the assert removed" fails_on_mutant interval_is_refused "$(without_task "$PLAY" "$T_INTERVAL_RETIRED")"
check "the retirement is gated on ccy_token_failover_retire_old" retire_is_gated
check "the retirement gate is held: it fails with the gate removed" fails_on_mutant retire_is_gated "$(without_line "$PLAY" "when: ccy_token_failover_retire_old | default(false) | bool")"
check "the old timer is stopped first, a running old service is waited for, then it is stopped" retire_is_graceful
check "the graceful order is held: it fails with the wait removed" fails_on_mutant retire_is_graceful "$(without_task "$PLAY" "$T_WAIT")"
check "the new timer starts only where the old timer is neither enabled nor active" one_timer_is_asserted
check "the one-timer rule is held: it fails with the assert removed" fails_on_mutant one_timer_is_asserted "$(without_task "$PLAY" "$T_ONE_TIMER")"
check "retiring the old tool needs the new timer declared" retiring_needs_the_new_timer
check "that rule is held: it fails with the assert removed" fails_on_mutant retiring_needs_the_new_timer "$(without_task "$PLAY" "$T_NEEDS_NEW")"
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
check "that gate is held: it fails with the gate removed" fails_on_mutant inputs_are_gated_on_their_var_only "$(without_line "$PLAY" "$INPUTS_COND")"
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
