#!/usr/bin/env bash
# Drive shutdown-with-update / reboot-with-update (files/usr/local/bin/shutdown-with-update)
# for real under fakes, and read the sudoers rule that lets the desktop user run them.
#
# WHY THIS EXISTS. The script updates the machine, warns every running ccy session through
# the user's ccy-sessions, counts down and powers off or reboots. What it promises is order
# and refusal: on a desktop the update and the power action always happen; on a server (or
# with --strict-sessions) a session that cannot be warned, or a failed dnf, keeps the
# machine up, and a warning already sent is withdrawn. None of that can be tried on the
# machine running the test, so every program that would touch the machine is a recording
# fake. ccy-sessions is ccy's own command, from the pinned lts-agentic-ccy release, and is
# tested there. Three kinds of case use it here:
#   - The reaction cases (warn, withdraw, refuse, go ahead) run against a recording stand-in
#     for ccy-sessions. They need it to fail or hang on demand, which the real command cannot
#     be made to do, and it records each notify call the script makes.
#   - The consumer-install cases, the refusals before anything runs, the sudo hand-off and the
#     sudoers rule need no ccy-sessions at all (the consumer home has none).
#   - The contract group, last, fetches the real ccy-sessions of the pinned release, refused
#     unless its sha256 is the pinned one, and runs every argument list the stand-in recorded
#     against it with no sessions: each must exit 0 and warn nobody. A list the script changes
#     that the release does not accept fails there, so the stand-in cannot drift from it.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
# shellcheck source-path=SCRIPTDIR source=lib/ccy-test-release-pin.bash
. "$REPO_ROOT/scripts/lib/ccy-test-release-pin.bash" || exit 1
WITH_UPDATE="$REPO_ROOT/files/usr/local/bin/shutdown-with-update"
SUDOERS_RULE="$REPO_ROOT/files/etc/sudoers.d/fedora-desktop-shutdown-with-update.j2"

for f in "$WITH_UPDATE" "$SUDOERS_RULE"; do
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

# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
SCRATCH="$(suite_work_make "$REPO_ROOT" shutdown-with-update-test)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"  # git must not read the checkout's own remote and config
# The contract group's tmux socket directory is short-named under the system temp directory: a
# socket path under the scratch tree can pass the 108 bytes a socket address holds.
TMUX_SOCKETS="$(mktemp -d)"
cleanup() { rm -rf "$SCRATCH" "$TMUX_SOCKETS"; }
trap cleanup EXIT

BIN="$SCRATCH/bin"
LOG="$SCRATCH/calls.log"
# Every argument list the script sent the stand-in, over the whole run, for the contract group.
SESSIONS_SENT="$SCRATCH/sessions-sent"
: >"$SESSIONS_SENT"
WU_DIR="$SCRATCH/with-update"
mkdir -p "$BIN" "$WU_DIR"
export TEST_LOG="$LOG"
# The readers of a file below tell grep's "no line" (1) from grep failing (2, a file it cannot
# read): a failure prints UNREADABLE, which no check expects, so a log that could not be read
# never passes as "nothing was called".
# count_in <file> <grep options and -e patterns...> — the number of matching lines.
count_in() {
    local file="$1" n rc=0
    shift
    n="$(grep -c "$@" -- "$file")" || rc=$?
    case "$rc" in
    0 | 1) printf '%s\n' "$n" ;;
    *) printf 'UNREADABLE(grep exit %s on %s)\n' "$rc" "$file" ;;
    esac
}
# has_line <file> <grep options and -e patterns...> — yes, no, or UNREADABLE.
has_line() {
    local file="$1" rc=0
    shift
    grep -q "$@" -- "$file" || rc=$?
    case "$rc" in
    0) echo yes ;;
    1) echo no ;;
    *) printf 'UNREADABLE(grep exit %s on %s)\n' "$rc" "$file" ;;
    esac
}
# joined_calls <grep options and -e patterns...> — the matching lines of the log, joined by |.
joined_calls() {
    local got rc=0
    got="$(grep "$@" -- "$LOG")" || rc=$?
    case "$rc" in
    0 | 1) paste -sd'|' <<<"$got" ;;
    *) printf 'UNREADABLE(grep exit %s on %s)\n' "$rc" "$LOG" ;;
    esac
}
# last_call — the last line of the log.
last_call() {
    local got
    if got="$(awk 'END { print }' "$LOG")"; then
        printf '%s\n' "$got"
    else
        printf 'UNREADABLE(%s)\n' "$LOG"
    fi
}

# ── the fakes ─────────────────────────────────────────────────────────────────────────
# The real script, run by both of its names. A bare run as the user (TEST_UID not 0, read
# through the fake `id -u`) hands itself to sudo by its installed path; the fake records that
# argv exactly and runs the copy under test as root would see it (uid 0, SUDO_USER set). Real
# sudo also resets the environment, so the WITH_UPDATE_* seams would not reach a real
# elevated run; that is checked on the host. `bash -lc` through sudo (pipx and rustup) runs with
# only TEST_USER_BIN on its PATH, so no real tool can be found; TEST_LOGIN_RC fails that shell.
cp "$WITH_UPDATE" "$WU_DIR/shutdown-with-update"
cp "$WITH_UPDATE" "$WU_DIR/reboot-with-update"
cat >"$BIN/id" <<'EOF'
#!/usr/bin/env bash
if [ "$*" = "-u" ] && [ -n "${TEST_UID:-}" ]; then
    printf '%s\n' "$TEST_UID"
    exit 0
fi
exec /usr/bin/id "$@"
EOF
cat >"$BIN/sudo" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
/usr/local/bin/*)
    printf 'sudo %s\n' "$*" >>"$TEST_LOG"
    TEST_UID=0 SUDO_USER=tester exec bash "$TEST_WU_DIR/${1##*/}" "${@:2}"
    ;;
esac
[ "${1:-}" = "-u" ] && shift 2
[ "${1:-}" = "-H" ] && shift
if [ "${1:-}" = "bash" ]; then
    [ -z "${TEST_LOGIN_RC:-}" ] || exit "$TEST_LOGIN_RC"
    PATH="${TEST_USER_BIN:-/nonexistent}" exec /bin/bash -c "$3"
fi
HOME="$TEST_USER_HOME" exec "$@"
EOF
# getent: TEST_GETENT_RC fails it with that status (1: bad arguments or an unknown database;
# its "no such user" is 2).
cat >"$BIN/getent" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [ -n "${TEST_GETENT_RC:-}" ]; then
    exit "$TEST_GETENT_RC"
fi
printf '%s:x:1000:1000::%s:/bin/bash\n' "$2" "$TEST_USER_HOME"
EOF
for stub in fwupdmgr dnf flatpak; do
    cat >"$BIN/$stub" <<'EOF'
#!/usr/bin/env bash
printf '%s %s\n' "$(basename "$0")" "$*" >>"$TEST_LOG"
# TEST_DNF_RC: dnf fails with this status (a mirror or network failure).
if [ "$(basename "$0")" = dnf ] && [ -n "${TEST_DNF_RC:-}" ]; then
    exit "$TEST_DNF_RC"
fi
EOF
done
# logger: records what would reach the system journal.
cat >"$BIN/logger" <<'EOF'
#!/usr/bin/env bash
printf 'logger %s\n' "$*" >>"$TEST_LOG"
EOF
cat >"$BIN/shutdown" <<'EOF'
#!/usr/bin/env bash
printf 'shutdown %s\n' "$*" >>"$TEST_LOG"
exit "${TEST_SHUTDOWN_RC:-0}"
EOF
cat >"$BIN/systemd-inhibit" <<'EOF'
#!/usr/bin/env bash
printf 'WHO WHAT\nsomeone sleep\n'
EOF
# systemctl: records the request and does nothing, or fails when TEST_SYSTEMCTL_RC says so.
# TEST_SYSTEMCTL_TERM_CALLER=1 makes `reboot` and `poweroff` send TERM to their caller first,
# as a real shutdown does to every process while the power action is under way.
# TEST_SYSTEMCTL_REFUSE_UNFORCED=1: an inhibitor refuses any power action not given -i.
cat >"$BIN/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'systemctl %s\n' "$*" >>"$TEST_LOG"
if [ "$1" = status ]; then
    exit 3
fi
if [ -n "${TEST_SYSTEMCTL_TERM_CALLER:-}" ] && [[ "$*" == reboot* || "$*" == poweroff* ]]; then
    kill -TERM "$PPID"
    sleep 0.2
fi
if [ -n "${TEST_SYSTEMCTL_REFUSE_UNFORCED:-}" ] && [[ "$*" != *" -i"* ]]; then
    exit 1
fi
exit "${TEST_SYSTEMCTL_RC:-0}"
EOF
# pgrep: the akmods probe is `pgrep -f "[a]kmods"`, which matches any process whose command
# line mentions akmods; a real one could hold a case in the five-minute akmods wait.
# TEST_PGREP_RCS gives the status of each call in turn (the last one repeats); 1 when unset.
cat >"$BIN/pgrep" <<'EOF'
#!/usr/bin/env bash
read -ra rcs <<<"${TEST_PGREP_RCS:-1}"
printf 'pgrep\n' >>"$TEST_LOG"
call="$(grep -c '^pgrep$' "$TEST_LOG")"
[ "$call" -le "${#rcs[@]}" ] || call="${#rcs[@]}"
exit "${rcs[call - 1]}"
EOF
# sleep: returns at once, but for the stand-ins that need the time to pass.
cat >"$BIN/sleep" <<'EOF'
#!/usr/bin/env bash
[ "$1" = 5 ] || exec /usr/bin/sleep "$@"
EOF
# update-only: records the clean-up call, and fails with TEST_TIDY_RC when that is set.
cat >"$BIN/update-only" <<'EOF'
#!/usr/bin/env bash
printf 'update-only %s\n' "$*" >>"$TEST_LOG"
exit "${TEST_TIDY_RC:-0}"
EOF
chmod 755 "$BIN/id" "$BIN/sudo" "$BIN/getent" "$BIN/fwupdmgr" "$BIN/dnf" "$BIN/flatpak" \
    "$BIN/logger" "$BIN/shutdown" "$BIN/systemd-inhibit" "$BIN/systemctl" "$BIN/pgrep" "$BIN/sleep" \
    "$BIN/update-only"

# The stand-in ccy-sessions: records `ccy-sessions <args>`, fails a call whose arguments are
# exactly TEST_NOTIFY_FAIL, or whose arguments contain TEST_NOTIFY_FAIL_MATCH, and hangs on
# one whose arguments are exactly TEST_NOTIFY_HANG, far past any bound a case sets.
CCY_SESSIONS_STUB="$SCRATCH/ccy-sessions"
cat >"$CCY_SESSIONS_STUB" <<'EOF'
#!/usr/bin/env bash
printf 'ccy-sessions %s\n' "$*" >>"$TEST_LOG"
if [ -n "${TEST_NOTIFY_FAIL:-}" ] && [ "$*" = "$TEST_NOTIFY_FAIL" ]; then
    exit 1
fi
if [ -n "${TEST_NOTIFY_FAIL_MATCH:-}" ] && [[ "$*" == *"$TEST_NOTIFY_FAIL_MATCH"* ]]; then
    exit 1
fi
if [ -n "${TEST_NOTIFY_HANG:-}" ] && [ "$*" = "$TEST_NOTIFY_HANG" ]; then
    exec sleep 30
fi
EOF
chmod 755 "$CCY_SESSIONS_STUB"

# A developer's home holds the user's ccy-sessions, which is where the script looks for it.
DEV="$SCRATCH/home-developer"
mkdir -p "$DEV/.local/bin"
ln -s "$CCY_SESSIONS_STUB" "$DEV/.local/bin/ccy-sessions"
CONSUMER="$SCRATCH/home-no-ccy"
mkdir -p "$CONSUMER"

# with_update <name> <home> <args...> — status in $rc, output in $out; stdin is TEST_ANSWER.
# The recorded provisioning profile is TEST_PROFILE (default desktop), or the file
# TEST_PROFILE_FILE names; the recorded install audience is TEST_AUDIENCE (default
# developer), or TEST_AUDIENCE_FILE. It runs as root (TEST_UID 0) unless TEST_UID says
# otherwise; SUDO_USER is TEST_SUDO_USER, default tester, and an empty TEST_SUDO_USER is a
# root shell that did not come through sudo.
with_update() {
    local name="$1" home="$2" answer="${TEST_ANSWER:-}"
    shift 2
    : >"$LOG"
    printf '%s\n' "${TEST_PROFILE:-desktop}" >"$WU_DIR/profile"
    printf '%s\n' "${TEST_AUDIENCE:-developer}" >"$WU_DIR/audience"
    out="$(printf '%s' "$answer" | SUDO_USER="${TEST_SUDO_USER-tester}" TEST_USER_HOME="$home" \
        TEST_UID="${TEST_UID:-0}" TEST_WU_DIR="$WU_DIR" PATH="$BIN:$PATH" \
        WITH_UPDATE_MINUTE_SECONDS="${TEST_MINUTE_SECONDS:-0}" \
        WITH_UPDATE_PROFILE_FILE="${TEST_PROFILE_FILE:-$WU_DIR/profile}" \
        WITH_UPDATE_AUDIENCE_FILE="${TEST_AUDIENCE_FILE:-$WU_DIR/audience}" \
        WITH_UPDATE_SESSIONS_TIMEOUT_SECONDS="${TEST_SESSIONS_TIMEOUT:-120}" \
        bash "$WU_DIR/$name" "$@" 2>&1)"
    rc=$?
    awk '/^ccy-sessions / { sub(/^ccy-sessions /, ""); print }' "$LOG" >>"$SESSIONS_SENT"
}
# The fakes' lines for the power actions and the package update, matched whole by `lines`;
# `matching` counts the lines an ERE matches.
POWEROFF="shutdown -h now"
POWEROFF_FORCED="systemctl poweroff -i"
REBOOT="systemctl reboot"
REBOOT_FORCED="systemctl reboot -i"
DNF_UPGRADE="dnf -y upgrade"
lines() { count_in "$LOG" -xF -e "$1"; }
matching() { count_in "$LOG" -E -e "$1"; }
warnings() { count_in "$LOG" -e "^ccy-sessions notify going-down --minutes $1\$"; }
withdrawals() { count_in "$LOG" -e '^ccy-sessions notify reboot-cancelled$'; }

echo "=== desktop: rehearse, update, warn, power off ==="
with_update shutdown-with-update "$DEV" --in 1
check "shutdown --in 1: succeeds" "0" "$rc"
check "  the warning is rehearsed (--dry-run) before anything is updated" \
    "ccy-sessions notify going-down --minutes 1 --dry-run" "$(joined_calls -m1 -e '^ccy-sessions' -e '^dnf')"
check "  a shutdown that went ahead withdraws nothing" "0" "$(withdrawals)"
check "  the sessions are warned once" "1" "$(warnings 1)"
check "  then the machine shuts down" "1" "$(lines "$POWEROFF")"
check "  the clean-up runs once (Plan 00289)" "1" "$(lines "update-only --tidy")"
check "  after the updates and before the sessions are warned" "$DNF_UPGRADE|update-only --tidy|ccy-sessions notify going-down --minutes 1" \
    "$(joined_calls -xF -e "$DNF_UPGRADE" -e "update-only --tidy" -e "ccy-sessions notify going-down --minutes 1")"
TEST_TIDY_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "a failed clean-up: the machine still shuts down" "1" "$(lines "$POWEROFF")"
check "  and it is listed with the steps that failed" "1" \
    "$(matching 'update steps that failed before the shutdown: [a-z ,-]*regenerable-data clean-up$')"
with_update shutdown-with-update "$DEV" --in 2
check "shutdown --in 2: warned at two minutes and again at one" "0 1 1" "$rc $(warnings 2) $(warnings 1)"
with_update reboot-with-update "$DEV" --in 1
check "reboot-with-update: warns and reboots" "0 1 1" "$rc $(warnings 1) $(lines "$REBOOT")"

echo ""
echo "=== session-strict (server profile): anything the sessions refuse keeps the machine up ==="
export TEST_PROFILE=server
TEST_ANSWER=n TEST_SHUTDOWN_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "shutdown refused, answer N: exits non-zero" "1" "$rc"
check "  and the warning is withdrawn" "1" "$(withdrawals)"
check "  and nothing is forced" "0" "$(matching '^systemctl poweroff')"
check "  and it says so" "yes" "$([[ "$out" == *"Shutdown cancelled"* ]] && echo yes || echo no)"
check "  and the refusal is journalled for the next boot's report" "1" \
    "$(matching '^logger -t shutdown-with-update -p user.err -- Shutdown cancelled: [^:]* machine stays up')"

TEST_SHUTDOWN_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "shutdown refused, no answer possible (no tty): exits non-zero" "yes" "$([ "$rc" -ne 0 ] && echo yes || echo no)"
check "  and the warning is still withdrawn" "1" "$(withdrawals)"

TEST_ANSWER=y TEST_SHUTDOWN_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "shutdown refused, answer Y: forces the poweroff" "1" "$(lines "$POWEROFF_FORCED")"
check "  and withdraws nothing" "0" "$(withdrawals)"

TEST_SYSTEMCTL_RC=1 with_update reboot-with-update "$DEV" --in 1
check "a failed reboot request: exits non-zero" "yes" "$([ "$rc" -ne 0 ] && echo yes || echo no)"
check "  journalled once, by refuse, not again by the exit trap" "1 0" \
    "$(matching '^logger .* -- the reboot was refused') $(matching '^logger .* -- [a-z-]+ stopped with exit status')"
check "  and the warning is withdrawn" "1" "$(withdrawals)"

TEST_ANSWER=y TEST_SHUTDOWN_RC=1 TEST_SYSTEMCTL_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "a failed forced poweroff: exits non-zero" "yes" "$([ "$rc" -ne 0 ] && echo yes || echo no)"
check "  journalled by the exit trap, which names the status" "1" \
    "$(matching '^logger -t shutdown-with-update -p user.err -- shutdown-with-update stopped with exit status [1-9][0-9]* before the shutdown')"
check "  and the warning is withdrawn" "1" "$(withdrawals)"

TEST_NOTIFY_FAIL="notify going-down --minutes 1" with_update reboot-with-update "$DEV" --in 2
check "a failed one-minute warning: exits non-zero" "yes" "$([ "$rc" -ne 0 ] && echo yes || echo no)"
check "  and the two-minute warning is withdrawn" "1" "$(withdrawals)"
check "  and nothing reboots" "0" "$(lines "$REBOOT")"

TEST_NOTIFY_FAIL="notify going-down --minutes 1" with_update shutdown-with-update "$DEV" --in 1
check "a first warning that fails part-way: exits non-zero" "yes" "$([ "$rc" -ne 0 ] && echo yes || echo no)"
check "  and whatever was reached is withdrawn" "1" "$(withdrawals)"
check "  and nothing shuts down" "0" "$(lines "$POWEROFF")"

TEST_SYSTEMCTL_TERM_CALLER=1 with_update reboot-with-update "$DEV" --in 1
check "TERM while the reboot is under way: not treated as a cancel" "0" "$rc"
check "  and the sessions are not told the reboot is off" "0" "$(withdrawals)"

TEST_ANSWER=y TEST_SHUTDOWN_RC=1 TEST_SYSTEMCTL_TERM_CALLER=1 with_update shutdown-with-update "$DEV" --in 1
check "TERM while a forced poweroff is under way: exits 0" "0" "$rc"
check "  not treated as a cancel" "0" "$(withdrawals)"

# The rehearsal refuses before anything is updated: a session that cannot be warned.
TEST_NOTIFY_FAIL_MATCH="--dry-run" with_update shutdown-with-update "$DEV" --in 1
check "server: a session that cannot be warned refuses" "1" "$rc"
check "  before anything is updated" "0" "$(matching '^dnf')"
check "  and nothing shuts down" "0" "$(matching '^shutdown')"
unset TEST_PROFILE
TEST_NOTIFY_FAIL_MATCH="--dry-run" with_update shutdown-with-update "$DEV" --in 1 --strict-sessions
check "desktop with --strict-sessions refuses the same way" "1 0 0" \
    "$rc $(matching '^dnf') $(matching '^shutdown')"

echo ""
echo "=== desktop: the update and the power action always happen (Plan 00173) ==="
TEST_NOTIFY_FAIL_MATCH="--dry-run" with_update shutdown-with-update "$DEV" --in 1
check "a session that cannot be warned: still updates and shuts down" "0 1 1" \
    "$rc $(lines "$DNF_UPGRADE") $(lines "$POWEROFF")"
check "  and says it is going ahead" "yes" "$([[ "$out" == *"Going ahead"* ]] && echo yes || echo no)"

TEST_NOTIFY_FAIL="notify going-down --minutes 1" with_update shutdown-with-update "$DEV" --in 2
check "a warning that fails: still shuts down" "0 1" "$rc $(lines "$POWEROFF")"
check "  and withdraws nothing" "0" "$(withdrawals)"

hang_started=$SECONDS
TEST_NOTIFY_HANG="notify going-down --minutes 1" TEST_SESSIONS_TIMEOUT=1 \
    with_update shutdown-with-update "$DEV" --in 1
hang_took=$((SECONDS - hang_started))
check "a warning that hangs is cut off at its bound: still shuts down" "0 1" "$rc $(lines "$POWEROFF")"
check "  well before the hang would have ended (30 s)" "yes" "$([ "$hang_took" -lt 20 ] && echo yes || echo "no: ${hang_took}s")"
check "  saying the warning failed and it is going ahead" "yes" \
    "$([[ "$out" == *"could not all be warned"*"Going ahead"* ]] && echo yes || echo no)"

TEST_SHUTDOWN_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "an inhibited shutdown with nobody to answer: forced, not asked" "0 1" "$rc $(lines "$POWEROFF_FORCED")"
check "  and withdraws nothing" "0" "$(withdrawals)"

TEST_SYSTEMCTL_REFUSE_UNFORCED=1 with_update reboot-with-update "$DEV" --in 1
check "an inhibited reboot: forced past the inhibitors" "0 1" "$rc $(lines "$REBOOT_FORCED")"
TEST_SYSTEMCTL_RC=1 with_update reboot-with-update "$DEV" --in 1
check "a reboot that fails even when forced: exits non-zero and withdraws" "yes 1" \
    "$([ "$rc" -ne 0 ] && echo yes || echo no) $(withdrawals)"
check "  and is journalled for the next boot's report" "1" \
    "$(matching '^logger .* -- reboot-with-update stopped with exit status [1-9][0-9]* before the reboot')"

TEST_DNF_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "a failed dnf on a desktop: still warns and shuts down" "0 1 1" "$rc $(warnings 1) $(lines "$POWEROFF")"
check "  the failure is journalled under shutdown-with-update" "1" \
    "$(lines 'logger -t shutdown-with-update -p user.err -- dnf upgrade failed')"
check "  and summarised (printed and journalled) before the power action" "yes 1" \
    "$([[ "$out" == *"update steps that failed before the shutdown: dnf upgrade"* ]] && echo yes || echo no) $(matching '^logger .* -- update steps that failed before the shutdown: dnf upgrade$')"
check "  the summary comes before the shutdown" "$POWEROFF" "$(last_call)"
with_update shutdown-with-update "$DEV" --in 1
check "no failed step: nothing journalled" "0" "$(matching '^logger')"
TEST_DNF_RC=1 TEST_PROFILE=server with_update shutdown-with-update "$DEV" --in 1
check "a failed dnf on a server: exits 1, warns nobody, nothing goes down" "1 0 0" \
    "$rc $(warnings 1) $(matching '^(shutdown|systemctl)')"
check "  and the refusal is journalled" "1" "$(matching '^logger .* -- dnf upgrade failed, so the shutdown is off')"
TEST_DNF_RC=1 with_update reboot-with-update "$DEV" --in 1 --strict-sessions
check "a failed dnf with --strict-sessions: exits 1, no reboot" "1 0" "$rc $(matching '^systemctl reboot')"

echo ""
echo "=== the user's own tools, and a kernel module still building ==="
USER_BIN="$SCRATCH/user-bin"
mkdir -p "$USER_BIN"
with_update shutdown-with-update "$DEV" --in 1
check "neither pipx nor rustup: both said, and no step is listed as failed" "0 yes yes 0" \
    "$rc $([[ "$out" == *"pipx not installed for tester, skipping."* ]] && echo yes || echo no) $([[ "$out" == *"rustup not installed for tester, skipping."* ]] && echo yes || echo no) $(matching 'update steps that failed')"
TEST_LOGIN_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "a login shell that cannot start: both steps are listed, and nothing is called not installed" "1 no" \
    "$(matching 'update steps that failed before the shutdown: .*pipx upgrade-all.*rustup update') $([[ "$out" == *"not installed for"* ]] && echo yes || echo no)"
check "  and the machine still shuts down" "1" "$(lines "$POWEROFF")"
printf '#!/bin/bash\nprintf "pipx %%s\\n" "$*" >>"$TEST_LOG"\nexit "${TEST_PIPX_RC:-0}"\n' >"$USER_BIN/pipx"
chmod 755 "$USER_BIN/pipx"
TEST_USER_BIN="$USER_BIN" with_update shutdown-with-update "$DEV" --in 1
check "pipx installed: it is run once, and not listed" "1 0" "$(lines "pipx upgrade-all") $(matching 'update steps that failed')"
TEST_USER_BIN="$USER_BIN" TEST_PIPX_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "  and listed when it fails" "1" "$(matching 'update steps that failed before the shutdown: .*pipx upgrade-all')"
waited() { [[ "$out" == *"Waiting for akmods"* ]] && echo yes || echo no; }
with_update shutdown-with-update "$DEV" --in 1
check "no akmods process and its unit idle: no wait" "no" "$(waited)"
TEST_PGREP_RCS="0 1" with_update shutdown-with-update "$DEV" --in 1
check "an akmods process: waits until it has gone" "yes 1" "$(waited) $(lines "$POWEROFF")"
TEST_PGREP_RCS="3 1" with_update shutdown-with-update "$DEV" --in 1
check "a process look that failed: waits, never read as no build" "yes 1" "$(waited) $(lines "$POWEROFF")"

echo ""
echo "=== refusals before anything runs ==="
TEST_PROFILE_FILE="$WU_DIR/no-such-profile" with_update shutdown-with-update "$DEV" --in 1
check "no recorded profile: refused before anything is updated" "1 0" "$rc $(matching '^dnf')"
check "  naming the play that records it" "yes" "$([[ "$out" == *"play-basic-configs.yml"* ]] && echo yes || echo no)"
check "  and journalled with the same text" "1" \
    "$(matching '^logger .* -- [^ ]*no-such-profile is missing, .* playbooks/imports/play-basic-configs[.]yml')"
TEST_PROFILE=laptop with_update shutdown-with-update "$DEV" --in 1
check "an unknown profile: refused" "1 0" "$rc $(matching '^dnf')"

TEST_SUDO_USER=root with_update shutdown-with-update "$DEV" --in 1
check "run from a root shell (SUDO_USER=root): refused" "1" "$rc"
check "  and says to run it through sudo as the desktop user" "yes" \
    "$([[ "$out" == *"not from a root shell"* ]] && echo yes || echo no)"
check "  and nothing was updated" "0" "$(matching '^dnf')"
check "  and the refusal is journalled" "1" "$(matching '^logger .* -- [^;]*not from a root shell')"
TEST_GETENT_RC=1 with_update shutdown-with-update "$DEV" --in 1
check "getent passwd failing (1, not its 2 for no such user): refused naming its exit, nothing updated" "1 0 1" \
    "$rc $(matching '^dnf') $(matching '^logger .* -- getent passwd tester exited 1,')"
with_update shutdown-with-update "$DEV" --bogus
check "a usage error: exits 64 and journals nothing (nothing ran)" "64 0" "$rc $(matching '^logger')"
with_update shutdown-with-update "$DEV" --in 10000
check "--in past the 9999 minutes the sudoers rule allows: a usage error" "64 0" "$rc $(matching '^dnf')"

echo ""
echo "=== a bare run elevates itself through sudo (Plan 00231) ==="
TEST_UID=1000 with_update shutdown-with-update "$DEV"
check "a bare run as the user hands itself to sudo by its installed path, adding nothing" \
    "sudo /usr/local/bin/shutdown-with-update" "$(joined_calls -e '^sudo ')"
check "  and the elevated run updates, warns twice and shuts down" "0 1 1 1 1" \
    "$rc $(lines "$DNF_UPGRADE") $(warnings 2) $(warnings 1) $(lines "$POWEROFF")"
TEST_UID=1000 with_update reboot-with-update "$DEV" --in 1 --strict-sessions
check "reboot-with-update keeps its name and its arguments through sudo" \
    "sudo /usr/local/bin/reboot-with-update --in 1 --strict-sessions" "$(joined_calls -e '^sudo ')"
check "  and reboots" "0 1" "$rc $(lines "$REBOOT")"
TEST_UID=1000 with_update shutdown-with-update "$DEV" --bogus
check "a bad argument is judged by the elevated parser: 64, nothing updated" "64 0" "$rc $(matching '^dnf')"
TEST_SUDO_USER="" with_update shutdown-with-update "$DEV" --in 1
check "root that did not come through sudo: refused, nothing updated" "1 0" "$rc $(matching '^dnf')"
check "  saying to run it as the desktop user" "yes" \
    "$([[ "$out" == *"as the desktop user"* ]] && echo yes || echo no)"
# A minute that $(( )) would evaluate as code: it must be refused, never evaluated.
TEST_MINUTE_SECONDS="x\$(touch $WU_DIR/evaluated)" with_update shutdown-with-update "$DEV" --in 1
check "a minute that is not digits is refused, never evaluated" "1 0 no" \
    "$rc $(matching '^dnf') $([ -e "$WU_DIR/evaluated" ] && echo yes || echo no)"

echo ""
echo "=== no ccy on a consumer install: nothing to warn, still updates and goes down ==="
TEST_AUDIENCE=consumer with_update shutdown-with-update "$CONSUMER" --in 1
check "consumer, no ccy-sessions: updates and shuts down" "0 1 1" \
    "$rc $(lines "$DNF_UPGRADE") $(lines "$POWEROFF")"
check "  saying once that there are no ccy sessions to warn" "1" \
    "$(grep -c 'no ccy sessions to warn' <<<"$out")"
check "  and asking ccy-sessions nothing" "0" "$(matching '^ccy-sessions')"
TEST_AUDIENCE=consumer TEST_UID=1000 with_update reboot-with-update "$CONSUMER" --in 1
check "consumer, bare reboot-with-update: elevates and reboots" "0 1" "$rc $(lines "$REBOOT")"
with_update shutdown-with-update "$CONSUMER" --in 1
check "developer, ccy-sessions missing: refused before anything is updated" "1 0" "$rc $(matching '^dnf')"
check "  naming the play that deploys it" "yes" \
    "$([[ "$out" == *"play-claude-yolo.yml deploys it"* ]] && echo yes || echo no)"
TEST_AUDIENCE_FILE="$WU_DIR/no-such-audience" with_update shutdown-with-update "$DEV" --in 1
check "no recorded install audience: refused, naming the play that records it" "1 0 yes" \
    "$rc $(matching '^dnf') $([[ "$out" == *"no-such-audience is missing"*"play-basic-configs.yml"* ]] && echo yes || echo no)"
TEST_AUDIENCE=student with_update shutdown-with-update "$DEV" --in 1
check "an unknown install audience: refused" "1 0" "$rc $(matching '^dnf')"

echo ""
echo "=== the sudoers rule admits exactly the argument lists the script accepts ==="
# Each command of the drop-in is "<path> <arguments>", one to a line; the arguments are ""
# (none), a literal, or an anchored ERE, which sudo matches against the arguments joined by
# spaces, as [[ =~ ]] does here.
# sudo_allows <name> <joined-arguments> — yes when a line of the rule for that name admits them.
sudo_allows() {
    local name="$1" args="$2" line spec
    while IFS= read -r line; do
        [[ "$line" == *"/usr/local/bin/$name "* ]] || continue
        spec="${line#*"/usr/local/bin/$name "}"
        spec="${spec%\\}"
        spec="${spec% }"
        spec="${spec%,}"
        if [ "$spec" = '""' ] && [ -z "$args" ]; then echo yes && return; fi
        if [ "${spec:0:1}" = "^" ] && [ "${spec: -1}" = "\$" ] && [[ "$args" =~ $spec ]]; then echo yes && return; fi
        if [ "$spec" = "$args" ]; then echo yes && return; fi
    done <"$SUDOERS_RULE"
    echo no
}
for name in shutdown-with-update reboot-with-update; do
    for args in "" "--in 5" "--in 9999" "--strict-sessions" "--in 5 --strict-sessions" \
        "--strict-sessions --in 12" "--help" "-h"; do
        check "$name '$args' is admitted" "yes" "$(sudo_allows "$name" "$args")"
    done
    for args in "--in 0" "--in 05" "--in 10000" "--in" "--in 5 --in 6" "--in 5;id" "--bogus" \
        "--in 5 --strict-sessions --strict-sessions" "--strict-sessions --strict-sessions" "x" "--help x"; do
        check "$name '$args' is refused" "no" "$(sudo_allows "$name" "$args")"
    done
done
check "the rule is granted to the desktop user alone" "1 1" \
    "$(count_in "$SUDOERS_RULE" -e '^{{ user_login }} ALL=(root) NOPASSWD: SHUTDOWN_WITH_UPDATE$') $(count_in "$SUDOERS_RULE" -e 'NOPASSWD')"

echo ""
echo "=== contract: the pinned ccy-sessions accepts every argument list the script sent ==="
# The lists are the ones the cases above recorded from the real script, so a list the script
# changes is judged here by the release it runs against: with no sessions (an empty HOME and a
# tmux socket directory of its own, so no live session can be reached) each must exit 0 and warn
# nobody. CCY_LIB names a directory holding tmux-session.bash, the file by which ccy-sessions
# knows ccy is installed; nothing else of it is read by notify.
mapfile -t SENT < <(sort -u "$SESSIONS_SENT")
check "the cases sent a going-down warning, its --dry-run rehearsal and a withdrawal" "yes yes yes" \
    "$(has_line "$SESSIONS_SENT" -E -e '^notify going-down --minutes [0-9]+$') $(has_line "$SESSIONS_SENT" -E -e '^notify going-down --minutes [0-9]+ --dry-run$') $(has_line "$SESSIONS_SENT" -xF -e 'notify reboot-cancelled')"
if ! command -v tmux >/dev/null; then
    echo "FAIL: tmux not found: the pinned ccy-sessions reads its session list from a real tmux." >&2
    exit 1
fi
RELEASE_PIN="$REPO_ROOT/files/usr/local/share/ccy/ccy-release.pin"
ccy_release_init || exit 1
CONTRACT="$SCRATCH/contract"
mkdir -p "$CONTRACT/home" "$CONTRACT/lib"
: >"$CONTRACT/lib/tmux-session.bash"
fetch_pinned "ccy-sessions-linux-$RELEASE_GOARCH" "$CONTRACT/ccy-sessions" || exit 1
chmod 755 "$CONTRACT/ccy-sessions"
for args in "${SENT[@]}"; do
    read -ra argv <<<"$args"
    said="$(env -i HOME="$CONTRACT/home" CCY_LIB="$CONTRACT/lib" TMUX_TMPDIR="$TMUX_SOCKETS" \
        PATH=/usr/bin:/bin timeout 30 "$CONTRACT/ccy-sessions" "${argv[@]}" 2>&1)"
    said_rc=$?
    check "ccy-sessions $args: exits 0 and warns nobody" \
        "0 No CCY or cc sessions need warning; nothing to signal." "$said_rc $said"
done

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
