#!/usr/bin/env bash
# Drive rdt (files/home/.local/bin/rdt) for real under fakes.
#
# WHY THIS EXISTS. rdt starts and stops gnome-remote-desktop and opens and closes a firewalld
# rich rule per allowed range, through systemctl --user and sudo firewall-cmd. None of that can
# be tried on the machine running the test, so every program that would touch the machine
# (systemctl, sudo, firewall-cmd, ip) is a recording fake on PATH, and the fake sudo runs only
# the fake firewall-cmd, never a real program. What the cases hold the script to: its messages
# and exit status, and which service and firewall calls it makes or refuses to make.
#
# rdt reads its configuration from a fixed path. The suite runs a copy of the script in its
# scratch directory in which that one line names the suite's own configuration file instead;
# the copy is checked to differ from the script in that line alone, so every other line,
# and its line number, is the script's own.
#
# Seams for proving a change makes no difference: RDT_TEST_SCRIPT runs another copy of the
# script, RDT_TEST_SCRATCH fixes the scratch directory (so paths in the output are the same
# from run to run), and RDT_TEST_CAPTURE names a directory where each case's stdout, stderr,
# exit status and call log are saved apart.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
RDT="${RDT_TEST_SCRIPT:-$REPO_ROOT/files/home/.local/bin/rdt}"
if [ ! -f "$RDT" ]; then
    echo "FAIL: $RDT not found" >&2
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
# has <text> <needle>: yes when the text holds the needle.
has() { if [[ "$1" == *"$2"* ]]; then echo yes; else echo no; fi; }

if [ -n "${RDT_TEST_SCRATCH:-}" ]; then
    SCRATCH="$RDT_TEST_SCRATCH"
    rm -rf "$SCRATCH"
    mkdir -p "$SCRATCH"
else
    # shellcheck source=scripts/lib/_suite-work.inc.bash
    source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
    SCRATCH="$(suite_work_make "$REPO_ROOT" rdt-test)" || exit 1
    export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"
    trap 'rm -rf "$SCRATCH"' EXIT
fi

BIN="$SCRATCH/bin"
LOG="$SCRATCH/calls.log"
CONF="$SCRATCH/rdt.conf"
COPY="$SCRATCH/rdt"
mkdir -p "$BIN"
export TEST_LOG="$LOG" TEST_BIN="$BIN" TEST_SVC="$SCRATCH/service-state" TEST_RULES="$SCRATCH/rules"
calls() { cat "$LOG"; }
# count_in <file> <grep option> <pattern>: how many of the file's lines match, or "unreadable" when
# grep could not look, so that a check expecting 0 cannot pass on a file nobody read.
count_in() {
    local n status=0
    n="$(grep "$2" -- "$3" "$1")" || status=$?
    case "$status" in
        0 | 1) printf '%s\n' "$n" ;;
        *) printf 'unreadable\n' ;;
    esac
}
SERVICE=gnome-remote-desktop.service
RULE_A="rule family=ipv4 source address=192.0.2.0/24 service name=rdp accept"
RULE_B="rule family=ipv4 source address=198.51.100.0/24 service name=rdp accept"

# ── the copy of the script, reading the suite's configuration ─────────────────────────
conf_line='readonly CONF=/etc/rdt/rdt.conf'
script="$(cat "$RDT")"
if [ "$(count_in "$RDT" -cxF "$conf_line")" != 1 ]; then
    echo "FAIL: $RDT does not hold the line '$conf_line' exactly once" >&2
    exit 1
fi
printf '%s\n' "${script/"$conf_line"/"readonly CONF=$CONF"}" >"$COPY"
# The substitution replaces the first match anywhere, so a comment holding the same text would
# be changed instead: the one changed line must be the configuration line itself.
diff_status=0
delta="$(diff "$RDT" "$COPY")" || diff_status=$?
if [ "$diff_status" != 1 ] || [ "$(awk '/^[<>]/' <<<"$delta")" != "< $conf_line"$'\n'"> readonly CONF=$CONF" ]; then
    echo "FAIL: the copy of $RDT differs from it in more than its configuration line" >&2
    exit 1
fi

# ── the fakes ─────────────────────────────────────────────────────────────────────────
# sudo: records its argv and runs only the fake firewall-cmd. TEST_SUDO_FAIL is a glob over its
# whole argv; a match fails as sudo does when it cannot authenticate (exit 1, "a password is
# required").
cat >"$BIN/sudo" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'sudo %s\n' "$*" >>"$TEST_LOG"
# The pattern is unquoted: it is a glob.
if [ -n "${TEST_SUDO_FAIL:-}" ] && [[ "$*" == $TEST_SUDO_FAIL ]]; then
    printf 'sudo: a password is required\n' >&2
    exit 1
fi
if [ "${1:-}" = firewall-cmd ]; then
    exec "$TEST_BIN/firewall-cmd" "${@:2}"
fi
printf 'sudo fake: refusing to run %s\n' "${1:-}" >&2
exit 99
EOF
# firewall-cmd: the rich rules in force are the lines of $TEST_RULES. --query-rich-rule answers
# as the real one does: "yes" and 0, or "no" and 1. TEST_FW_FAIL is a glob over its argv; a
# match prints TEST_FW_MSG and exits TEST_FW_RC (firewalld not running is 252, "FirewallD is
# not running").
cat >"$BIN/firewall-cmd" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'firewall-cmd %s\n' "$*" >>"$TEST_LOG"
# The pattern is unquoted: it is a glob.
if [ -n "${TEST_FW_FAIL:-}" ] && [[ "$*" == $TEST_FW_FAIL ]]; then
    printf '%s\n' "$TEST_FW_MSG" >&2
    exit "$TEST_FW_RC"
fi
rule="${1#*=}"
case "$1" in
--query-rich-rule=*)
    listed=0
    grep -qxF -- "$rule" "$TEST_RULES" || listed=$?
    case "$listed" in
    0) echo yes ;;
    1) echo no ;;
    *) exit 99 ;;
    esac
    exit "$listed"
    ;;
--add-rich-rule=*)
    listed=0
    grep -qxF -- "$rule" "$TEST_RULES" || listed=$?
    case "$listed" in
    0) ;;
    1) printf '%s\n' "$rule" >>"$TEST_RULES" ;;
    *) exit 99 ;;
    esac
    echo success
    ;;
--remove-rich-rule=*)
    listed=0
    kept="$(grep -vxF -- "$rule" "$TEST_RULES")" || listed=$?
    [ "$listed" -le 1 ] || exit 99
    printf '%s' "${kept:+$kept$'\n'}" >"$TEST_RULES"
    echo success
    ;;
*)
    printf 'firewall-cmd fake: unexpected arguments: %s\n' "$*" >&2
    exit 99
    ;;
esac
EOF
# systemctl: the user service's state is in $TEST_SVC, active or inactive. `is-active --quiet`
# exits 0 when active and 3 when not, as the real one does; TEST_ACTIVE_RC replaces that with
# its own status and TEST_SYSTEMCTL_MSG on stderr. start and stop set the state.
cat >"$BIN/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'systemctl %s\n' "$*" >>"$TEST_LOG"
case "$*" in
"--user is-active --quiet gnome-remote-desktop.service")
    if [ -n "${TEST_ACTIVE_RC:-}" ]; then
        printf '%s\n' "${TEST_SYSTEMCTL_MSG:-}" >&2
        exit "$TEST_ACTIVE_RC"
    fi
    if [ "$(cat "$TEST_SVC")" = active ]; then
        exit 0
    fi
    exit 3
    ;;
"--user start gnome-remote-desktop.service") echo active >"$TEST_SVC" ;;
"--user stop gnome-remote-desktop.service") echo inactive >"$TEST_SVC" ;;
*)
    printf 'systemctl fake: unexpected arguments: %s\n' "$*" >&2
    exit 99
    ;;
esac
EOF
# ip: `ip -4 -o addr show scope global`, one address.
cat >"$BIN/ip" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'ip %s\n' "$*" >>"$TEST_LOG"
printf '2: eth0    inet 192.0.2.10/24 brd 192.0.2.255 scope global eth0\\       valid_lft forever\n'
EOF
chmod 755 "$BIN/sudo" "$BIN/firewall-cmd" "$BIN/systemctl" "$BIN/ip"

cap_n=0
# capture: with RDT_TEST_CAPTURE set, save this case's argv, TEST_ settings, status, stdout,
# stderr, call log and the rules left in force apart.
capture() {
    [ -n "${RDT_TEST_CAPTURE:-}" ] || return 0
    local d
    cap_n=$((cap_n + 1))
    d="$RDT_TEST_CAPTURE/case-$(printf '%03d' "$cap_n")"
    mkdir -p "$d"
    printf '%s\n' "$case_argv" >"$d/argv"
    env | grep '^TEST_' | grep -v -e '^TEST_LOG=' -e '^TEST_BIN=' -e '^TEST_SVC=' \
        -e '^TEST_RULES=' | sort >"$d/env"
    printf '%s\n' "$rc" >"$d/status"
    cp "$SCRATCH/stdout" "$d/stdout"
    cp "$SCRATCH/stderr" "$d/stderr"
    cp "$LOG" "$d/calls"
    cp "$TEST_RULES" "$d/rules"
}

# rdt <args...>: run the copy with the service in TEST_SVC_STATE (default inactive), the rules
# in TEST_RULES_IN (default none; "A", "B" or "A B"), and the configuration file holding
# TEST_CIDRS (default both example ranges; TEST_NO_CONF=1 leaves it absent). Status in $rc,
# stdout in $out, stderr in $err, the fakes' calls in the log.
rdt() {
    : >"$LOG"
    printf '%s\n' "${TEST_SVC_STATE:-inactive}" >"$TEST_SVC"
    : >"$TEST_RULES"
    local r
    for r in ${TEST_RULES_IN:-}; do
        if [ "$r" = A ]; then printf '%s\n' "$RULE_A" >>"$TEST_RULES"; fi
        if [ "$r" = B ]; then printf '%s\n' "$RULE_B" >>"$TEST_RULES"; fi
    done
    rm -f "$CONF"
    if [ -z "${TEST_NO_CONF:-}" ]; then
        printf 'ALLOWED_CIDRS="%s"\n' "${TEST_CIDRS:-192.0.2.0/24 198.51.100.0/24}" >"$CONF"
    fi
    case_argv="rdt $*"
    env PATH="$BIN:$PATH" bash "$COPY" "$@" >"$SCRATCH/stdout" 2>"$SCRATCH/stderr" </dev/null
    rc=$?
    out="$(cat "$SCRATCH/stdout")"
    err="$(cat "$SCRATCH/stderr")"
    capture
}
# lines <exact line>: how many call-log lines are exactly it; matching <ERE>: how many match.
lines() { count_in "$LOG" -cxF "$1"; }
matching() { count_in "$LOG" -cE "$1"; }
rules() { count_in "$TEST_RULES" -c .; }

echo "=== help, a bad argument, no argument ==="
rdt help
check "help: exits 1, the usage on stderr naming the configuration, nothing on stdout, calls nothing" \
    "1 yes yes 0 0" "$rc $(has "$err" "Usage: rdt {on|off|toggle|status}") $(has "$err" "Config: $CONF") ${#out} $(count_in "$LOG" -c .)"
help_err="$err"
rdt -h
check "-h: the same usage" "1 yes" "$rc $([ "$err" = "$help_err" ] && echo yes || echo no)"
rdt --help
check "--help: the same usage" "1 yes" "$rc $([ "$err" = "$help_err" ] && echo yes || echo no)"
check "  the usage shows the configured ranges" "yes" "$(has "$help_err" "Current: 192.0.2.0/24 198.51.100.0/24")"
TEST_NO_CONF=1 rdt help
check "  with no configuration it says to edit it" "yes" "$(has "$err" "Current: (not configured — edit $CONF)")"
rdt bogus
check "a bad argument: the same usage, exit 1, calls nothing" "1 yes 0" \
    "$rc $([ "$err" = "$help_err" ] && echo yes || echo no) $(count_in "$LOG" -c .)"
rdt
check "no argument: status, OFF and exit 1 when the service is not active" "1 OFF 1" \
    "$rc $out $(lines "systemctl --user is-active --quiet $SERVICE")"

echo ""
echo "=== status ==="
TEST_SVC_STATE=active rdt status
check "active: ON, exit 0" "0 ON" "$rc $out"
rdt status
check "not active (systemctl's 3): OFF, exit 1" "1 OFF" "$rc $out"

echo ""
echo "=== on ==="
TEST_NO_CONF=1 rdt on
check "no configuration: refused with exit 2, nothing started or opened" "2 yes 0" \
    "$rc $(has "$err" "rdt: ALLOWED_CIDRS is not configured.") $(count_in "$LOG" -c .)"
TEST_CIDRS=" " rdt on
check "a blank ALLOWED_CIDRS: refused the same way" "2 yes" "$rc $(has "$err" "ALLOWED_CIDRS is not configured")"
rdt on
check "off with no rules: started, each range asked and added, exit 0" "0 1 1 1 1 1 2" \
    "$rc $(lines "systemctl --user start $SERVICE") $(lines "firewall-cmd --query-rich-rule=$RULE_A") $(lines "firewall-cmd --add-rich-rule=$RULE_A") $(lines "firewall-cmd --query-rich-rule=$RULE_B") $(lines "firewall-cmd --add-rich-rule=$RULE_B") $(rules)"
check "  it reports ON, the ranges and the listen address" "yes yes yes" \
    "$(has "$out" "Remote Desktop: ON") $(has "$out" "Allowed CIDRs: 192.0.2.0/24 198.51.100.0/24") $(has "$out" "Listen address: 192.0.2.10/24")"
check "  every firewall-cmd ran through sudo" "4" "$(matching '^sudo firewall-cmd ')"
TEST_SVC_STATE=active TEST_RULES_IN="A B" rdt on
check "already on with both rules: nothing started, nothing added, exit 0" "0 0 0 yes" \
    "$rc $(matching 'start') $(matching 'add-rich-rule') $(has "$out" "Remote Desktop: ON")"
TEST_RULES_IN="B" rdt on
check "one rule already open: only the other added" "0 1 0 2" \
    "$rc $(lines "firewall-cmd --add-rich-rule=$RULE_A") $(lines "firewall-cmd --add-rich-rule=$RULE_B") $(rules)"

echo ""
echo "=== off ==="
TEST_SVC_STATE=active TEST_RULES_IN="A B" rdt off
check "on with both rules: each removed, the service stopped, OFF, exit 0" "0 1 1 1 0 yes" \
    "$rc $(lines "firewall-cmd --remove-rich-rule=$RULE_A") $(lines "firewall-cmd --remove-rich-rule=$RULE_B") $(lines "systemctl --user stop $SERVICE") $(rules) $(has "$out" "Remote Desktop: OFF")"
rdt off
check "already off with no rules: nothing removed or stopped, OFF, exit 0" "0 0 0 2 yes" \
    "$rc $(matching 'remove-rich-rule') $(matching 'stop') $(matching '^firewall-cmd --query-rich-rule') $(has "$out" "Remote Desktop: OFF")"
TEST_NO_CONF=1 TEST_SVC_STATE=active rdt off
check "no configuration: off still stops the service, asks no firewall" "0 1 0" \
    "$rc $(lines "systemctl --user stop $SERVICE") $(matching 'firewall-cmd')"

echo ""
echo "=== toggle ==="
TEST_SVC_STATE=active TEST_RULES_IN="A B" rdt toggle
check "on: toggled off" "0 yes 1 0" "$rc $(has "$out" "Remote Desktop: OFF") $(lines "systemctl --user stop $SERVICE") $(rules)"
rdt toggle
check "off: toggled on" "0 yes 1 2" "$rc $(has "$out" "Remote Desktop: ON") $(lines "systemctl --user start $SERVICE") $(rules)"

echo ""
echo "=== a probe that fails is not its \"no\" (issues #719, #754) ==="
# firewall-cmd --query-rich-rule's "no" is exit 1 with "no" on stdout; sudo's own refusal is
# also 1, and firewalld's own errors are other codes. systemctl is-active's "not active" is 3;
# 1 is also its own failure, 4 no such unit. Any other failure must stop rdt with a non-zero
# exit, naming the probe and its exit on stderr, never be read as that "no".
TEST_SVC_STATE=active TEST_RULES_IN="A B" TEST_SUDO_FAIL="firewall-cmd --query-rich-rule=*" rdt off
check "off, sudo refusing the query (1, not its no): no OFF, a non-zero exit, the query and its exit named" \
    "no yes yes yes" \
    "$(has "$out" "Remote Desktop: OFF") $([ "$rc" -ne 0 ] && echo yes || echo no) $(has "$err" "firewall-cmd --query-rich-rule") $(has "$err" "exited 1")"
TEST_SVC_STATE=active TEST_RULES_IN="A B" TEST_FW_FAIL="--query-rich-rule=*" TEST_FW_RC=252 \
    TEST_FW_MSG="FirewallD is not running" rdt off
check "off, firewalld not running (252): no OFF, a non-zero exit, the query and its exit named" \
    "no yes yes yes" \
    "$(has "$out" "Remote Desktop: OFF") $([ "$rc" -ne 0 ] && echo yes || echo no) $(has "$err" "firewall-cmd --query-rich-rule") $(has "$err" "exited 252")"
TEST_SUDO_FAIL="firewall-cmd *" rdt on
check "on, sudo refusing every firewall-cmd: already a loud stop, no ON and a non-zero exit" "no yes" \
    "$(has "$out" "Remote Desktop: ON") $([ "$rc" -ne 0 ] && echo yes || echo no)"
TEST_SUDO_FAIL="firewall-cmd --query-rich-rule=*" rdt on
check "on, sudo refusing the query: no ON, no add, the query and its exit named" "no yes 0 yes yes" \
    "$(has "$out" "Remote Desktop: ON") $([ "$rc" -ne 0 ] && echo yes || echo no) $(matching '^firewall-cmd --add') $(has "$err" "firewall-cmd --query-rich-rule") $(has "$err" "exited 1")"
TEST_ACTIVE_RC=1 TEST_SYSTEMCTL_MSG="Failed to connect to bus: No such file or directory" rdt status
check "status, is-active failing (1, not its 3): no OFF, exit neither 0 nor 1, the probe named" "no yes yes" \
    "$(has "$out" "OFF") $([ "$rc" -gt 1 ] && echo yes || echo no) $(has "$err" "systemctl --user is-active $SERVICE exited 1")"
TEST_ACTIVE_RC=4 rdt status
check "status, is-active's 4 (no such unit): not read as OFF either" "no yes yes" \
    "$(has "$out" "OFF") $([ "$rc" -gt 1 ] && echo yes || echo no) $(has "$err" "systemctl --user is-active $SERVICE exited 4")"
TEST_ACTIVE_RC=1 TEST_SYSTEMCTL_MSG="Failed to connect to bus: No such file or directory" rdt on
check "on, is-active failing: nothing started or opened, no ON, the probe named" "no 0 0 yes" \
    "$(has "$out" "Remote Desktop: ON") $(matching '^systemctl --user start') $(matching '^firewall-cmd --add') $(has "$err" "systemctl --user is-active $SERVICE exited 1")"
TEST_ACTIVE_RC=1 TEST_SYSTEMCTL_MSG="Failed to connect to bus: No such file or directory" TEST_RULES_IN="A B" rdt off
check "off, is-active failing: no OFF, a non-zero exit, the probe named" "no yes yes" \
    "$(has "$out" "Remote Desktop: OFF") $([ "$rc" -ne 0 ] && echo yes || echo no) $(has "$err" "systemctl --user is-active $SERVICE exited 1")"
TEST_ACTIVE_RC=1 TEST_SYSTEMCTL_MSG="Failed to connect to bus: No such file or directory" rdt toggle
check "toggle, is-active failing: neither on nor off, the probe named" "no 0 0 yes" \
    "$(has "$out" "Remote Desktop:") $(matching '^systemctl --user start') $(matching 'rich-rule') $(has "$err" "systemctl --user is-active $SERVICE exited 1")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
