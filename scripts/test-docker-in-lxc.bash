#!/usr/bin/env bash
# Drive docker-in-lxc (files/var/local/docker-in-lxc) for real under fakes.
#
# WHY THIS EXISTS. The script checks the host, then creates, enters, stops, destroys and
# reports one LXC container per Docker project, through sudo and lxc-*. None of that can be
# tried on the machine running the test, so every program that would touch the machine (sudo,
# lxc-*, systemctl, lsmod, sysctl, ip, git, gh, uname, sleep) is a recording fake on PATH, and
# the fake sudo runs only the fake lxc-* and tee, never a real program. What the cases hold the
# script to: each command's messages and exit status, and which lxc-* calls it makes or
# refuses to make.
#
# No case may read the terminal of the person running the suite: each run is in a session of
# its own (setsid), so /dev/tty cannot be opened and a prompt reads end of file. So no case
# answers the destroy prompt: destroy is reached only as far as its cancel.
#
# Seams for proving a change makes no difference: DIL_TEST_SCRIPT runs another copy of the
# script, DIL_TEST_SCRATCH fixes the scratch directory (so paths in the output are the same
# from run to run), and DIL_TEST_CAPTURE names a directory where each case's stdout, stderr,
# exit status and call log are saved apart.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
DIL="${DIL_TEST_SCRIPT:-$REPO_ROOT/files/var/local/docker-in-lxc}"
if [ ! -f "$DIL" ]; then
    echo "FAIL: $DIL not found" >&2
    exit 1
fi
if ! command -v setsid >/dev/null; then
    echo "FAIL: setsid not found (util-linux): the cases need it to keep the terminal out" >&2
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

if [ -n "${DIL_TEST_SCRATCH:-}" ]; then
    SCRATCH="$DIL_TEST_SCRATCH"
    rm -rf "$SCRATCH"
    mkdir -p "$SCRATCH"
else
    # shellcheck source=scripts/lib/_suite-work.inc.bash
    source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
    SCRATCH="$(suite_work_make "$REPO_ROOT" docker-in-lxc-test)" || exit 1
    export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"
    trap 'rm -rf "$SCRATCH"' EXIT
fi

BIN="$SCRATCH/bin"
LOG="$SCRATCH/calls.log"
PROJ="$SCRATCH/project"
NOREPO="$SCRATCH/not-a-repo"
HOME_TOKEN="$SCRATCH/home-one-token"
HOME_NONE="$SCRATCH/home-no-tokens"
mkdir -p "$BIN" "$PROJ/.git" "$NOREPO" "$HOME_NONE" "$SCRATCH/tmp" \
    "$HOME_TOKEN/.claude-tokens/ccy/tokens"
: >"$PROJ/docker-compose.yml"
printf '%s\n' "test-claude-token" >"$HOME_TOKEN/.claude-tokens/ccy/tokens/main.2099-12-31.token"
export TEST_LOG="$LOG" TEST_BIN="$BIN" TEST_STATE="$SCRATCH/lxc-state" \
    TEST_COUNTS="$SCRATCH/sudo-fail-count" TEST_GIT_COUNT="$SCRATCH/git-count"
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
NAME="docker-lxc-user_repo"

# ── the fakes ─────────────────────────────────────────────────────────────────────────
# sudo: records its argv and runs only the fake lxc-* and tee, by their path in $TEST_BIN.
# TEST_SUDO_FAIL is a glob matched against its whole argv; a match fails as sudo does when it
# cannot authenticate (exit 1, "a password is required"), from the TEST_SUDO_FAIL_FROM'th match
# on (default the first).
cat >"$BIN/sudo" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'sudo %s\n' "$*" >>"$TEST_LOG"
# The pattern is unquoted: it is a glob.
if [ -n "${TEST_SUDO_FAIL:-}" ] && [[ "$*" == $TEST_SUDO_FAIL ]]; then
    n=$(($(cat "$TEST_COUNTS") + 1))
    printf '%s\n' "$n" >"$TEST_COUNTS"
    if [ "$n" -ge "${TEST_SUDO_FAIL_FROM:-1}" ]; then
        printf 'sudo: a password is required\n' >&2
        exit 1
    fi
fi
case "${1:-}" in
lxc-info | lxc-create | lxc-start | lxc-stop | lxc-destroy | lxc-attach | tee)
    exec "$TEST_BIN/$1" "${@:2}"
    ;;
esac
printf 'sudo fake: refusing to run %s\n' "${1:-}" >&2
exit 99
EOF
# lxc-*: one fake under every name. The container's state is in $TEST_STATE: absent, STOPPED or
# RUNNING. lxc-info answers as the real one does: an absent container is exit 1 with
# "<name> doesn't exist"; -s prints "State: <state>", -sH the bare state, -iH the address
# (TEST_LXC_IP, default 192.0.2.15; empty is none) while running. TEST_LXC_FAIL is a glob over
# "<command> <argv>"; a match prints TEST_LXC_FAIL_MSG and exits TEST_LXC_FAIL_RC.
cat >"$BIN/lxc" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
me="${0##*/}"
printf '%s %s\n' "$me" "$*" >>"$TEST_LOG"
# The pattern is unquoted: it is a glob.
if [ -n "${TEST_LXC_FAIL:-}" ] && [[ "$me $*" == $TEST_LXC_FAIL ]]; then
    printf '%s\n' "$TEST_LXC_FAIL_MSG" >&2
    exit "$TEST_LXC_FAIL_RC"
fi
name="$2"
state="$(cat "$TEST_STATE")"
case "$me" in
lxc-info)
    if [ "$state" = absent ]; then
        printf '%s doesn'\''t exist\n' "$name" >&2
        exit 1
    fi
    case "${*: -1}" in
    -s) printf 'State:          %s\n' "$state" ;;
    -sH) printf '%s\n' "$state" ;;
    -iH)
        ip="${TEST_LXC_IP-192.0.2.15}"
        if [ "$state" = RUNNING ] && [ -n "$ip" ]; then
            printf '%s\n' "$ip"
        fi
        ;;
    *) printf 'Name:           %s\nState:          %s\n' "$name" "$state" ;;
    esac
    ;;
lxc-create) printf 'STOPPED\n' >"$TEST_STATE" ;;
lxc-start) printf '%s\n' "${TEST_START_STATE:-RUNNING}" >"$TEST_STATE" ;;
lxc-stop)
    if [ "${*: -1}" = -k ] || [ -z "${TEST_STOP_STUCK:-}" ]; then
        printf 'STOPPED\n' >"$TEST_STATE"
    fi
    ;;
lxc-destroy) printf 'absent\n' >"$TEST_STATE" ;;
lxc-attach)
    if [[ "$*" == *"docker run"* ]]; then
        exit "${TEST_DOCKER_RC:-0}"
    fi
    ;;
esac
EOF
for name in lxc-info lxc-create lxc-start lxc-stop lxc-destroy lxc-attach; do
    ln -s lxc "$BIN/$name"
done
# tee: records its argv and what it was given.
cat >"$BIN/tee" <<'EOF'
#!/usr/bin/env bash
printf 'tee %s\n' "$*" >>"$TEST_LOG"
cat >>"$TEST_LOG"
EOF
# git: answers only `git remote get-url origin`, with TEST_REMOTE. TEST_GIT_RC fails it with that
# status and TEST_GIT_MSG, from its TEST_GIT_FAIL_FROM'th call on (default the first). git's
# own "no such remote" is 2 with "error: No such remote 'origin'"; its fatal errors are 128.
cat >"$BIN/git" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
n=$(($(cat "$TEST_GIT_COUNT") + 1))
printf '%s\n' "$n" >"$TEST_GIT_COUNT"
printf 'git %s\n' "$*" >>"$TEST_LOG"
if [ "$*" != "remote get-url origin" ]; then
    printf 'git fake: unexpected arguments: %s\n' "$*" >&2
    exit 99
fi
if [ -n "${TEST_GIT_RC:-}" ] && [ "$n" -ge "${TEST_GIT_FAIL_FROM:-1}" ]; then
    printf '%s\n' "$TEST_GIT_MSG" >&2
    exit "$TEST_GIT_RC"
fi
printf '%s\n' "${TEST_REMOTE:-https://example.com/user/repo}"
EOF
# systemctl: answers only `is-active --quiet lxc`, with TEST_SYSTEMCTL_RC (default 0; 3 is
# systemctl's "not active") and TEST_SYSTEMCTL_MSG on stderr.
cat >"$BIN/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'systemctl %s\n' "$*" >>"$TEST_LOG"
if [ "$*" != "is-active --quiet lxc" ]; then
    printf 'systemctl fake: unexpected arguments: %s\n' "$*" >&2
    exit 99
fi
if [ -n "${TEST_SYSTEMCTL_MSG:-}" ]; then
    printf '%s\n' "$TEST_SYSTEMCTL_MSG" >&2
fi
exit "${TEST_SYSTEMCTL_RC:-0}"
EOF
# lsmod: every module the host check wants, less those in TEST_LSMOD_MISSING; TEST_LSMOD_RC fails it.
cat >"$BIN/lsmod" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [ -n "${TEST_LSMOD_RC:-}" ]; then
    printf 'lsmod: QUERY_MODULE: Function not implemented\n' >&2
    exit "$TEST_LSMOD_RC"
fi
printf 'Module                  Size  Used by\n'
for m in overlay br_netfilter ip_tables iptable_nat nf_nat; do
    if [[ " ${TEST_LSMOD_MISSING:-} " != *" $m "* ]]; then
        printf '%-24s%s  0\n' "$m" 12345
    fi
done
EOF
# sysctl: `sysctl -n KEY` prints TEST_SYSCTL_VALUE (default 1); for TEST_SYSCTL_FAIL_KEY it prints
# TEST_SYSCTL_MSG and exits TEST_SYSCTL_RC. A missing key is sysctl's 1 with "cannot stat
# /proc/sys/<path>: No such file or directory".
cat >"$BIN/sysctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'sysctl %s\n' "$*" >>"$TEST_LOG"
if [ "$2" = "${TEST_SYSCTL_FAIL_KEY:-}" ]; then
    printf '%s\n' "$TEST_SYSCTL_MSG" >&2
    exit "$TEST_SYSCTL_RC"
fi
printf '%s\n' "${TEST_SYSCTL_VALUE:-1}"
EOF
# ip: `ip link show lxcbr0`; TEST_IP_RC fails it with TEST_IP_MSG. iproute2's "no such device"
# is 1 with 'Device "lxcbr0" does not exist.'; 1 is also its usage error, 2 a kernel error.
cat >"$BIN/ip" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'ip %s\n' "$*" >>"$TEST_LOG"
if [ -n "${TEST_IP_RC:-}" ]; then
    printf '%s\n' "$TEST_IP_MSG" >&2
    exit "$TEST_IP_RC"
fi
printf '5: lxcbr0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP\n'
EOF
# gh: `gh auth token` prints TEST_GH_TOKEN; TEST_GH_RC fails it with TEST_GH_MSG. Not logged in
# is gh's 1 with "no oauth token found for github.com"; any other error of gh is 1 as well.
cat >"$BIN/gh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'gh %s\n' "$*" >>"$TEST_LOG"
if [ -n "${TEST_GH_RC:-}" ]; then
    printf '%s\n' "$TEST_GH_MSG" >&2
    exit "$TEST_GH_RC"
fi
printf '%s\n' "${TEST_GH_TOKEN:-test-gh-token}"
EOF
cat >"$BIN/uname" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "${TEST_ARCH:-x86_64}"
EOF
cat >"$BIN/sleep" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
chmod 755 "$BIN/sudo" "$BIN/lxc" "$BIN/tee" "$BIN/git" "$BIN/systemctl" "$BIN/lsmod" \
    "$BIN/sysctl" "$BIN/ip" "$BIN/gh" "$BIN/uname" "$BIN/sleep"

cap_n=0
# capture: with DIL_TEST_CAPTURE set, save this case's argv, TEST_ settings, status, stdout,
# stderr and call log apart.
capture() {
    [ -n "${DIL_TEST_CAPTURE:-}" ] || return 0
    local d
    cap_n=$((cap_n + 1))
    d="$DIL_TEST_CAPTURE/case-$(printf '%03d' "$cap_n")"
    mkdir -p "$d"
    printf '%s\n' "$case_argv" >"$d/argv"
    env | grep '^TEST_' | grep -v -e '^TEST_LOG=' -e '^TEST_BIN=' -e '^TEST_STATE=' \
        -e '^TEST_COUNTS=' -e '^TEST_GIT_COUNT=' | sort >"$d/env"
    printf '%s\n' "$rc" >"$d/status"
    cp "$SCRATCH/stdout" "$d/stdout"
    cp "$SCRATCH/stderr" "$d/stderr"
    cp "$LOG" "$d/calls"
}

# dil <args...>: run the script from TEST_DIR (default the project) with no terminal, as the
# user whose home is TEST_HOME (default one valid token), with the container in TEST_LXC_STATE
# (default absent). Status in $rc, stdout in $out, stderr in $err, the fakes' calls in the log.
dil() {
    : >"$LOG"
    printf '0\n' >"$TEST_COUNTS"
    printf '0\n' >"$TEST_GIT_COUNT"
    printf '%s\n' "${TEST_LXC_STATE:-absent}" >"$TEST_STATE"
    case_argv="dil $*"
    (cd "${TEST_DIR:-$PROJ}" && setsid -w env PATH="$BIN:$PATH" HOME="${TEST_HOME:-$HOME_TOKEN}" \
        TMPDIR="$SCRATCH/tmp" TERM=dumb bash "$DIL" "$@" >"$SCRATCH/stdout" 2>"$SCRATCH/stderr" </dev/null)
    rc=$?
    out="$(cat "$SCRATCH/stdout")"
    err="$(cat "$SCRATCH/stderr")"
    capture
}
# lines <exact line>: how many call-log lines are exactly it; matching <ERE>: how many match.
lines() { count_in "$LOG" -cxF "$1"; }
matching() { count_in "$LOG" -cE "$1"; }

echo "=== help, a bad option, no argument ==="
dil --help
check "--help: exits 0, prints the version and the usage, nothing on stderr, calls nothing" \
    "0 yes yes 0 0" "$rc $(has "$out" "Docker-in-LXC v") $(has "$out" "Usage: docker-in-lxc COMMAND") ${#err} $(count_in "$LOG" -c .)"
help_out="$out"
dil -h
check "-h: the same help" "0 yes" "$rc $([ "$out" = "$help_out" ] && echo yes || echo no)"
dil
check "no argument: the same help, exit 0" "0 yes" "$rc $([ "$out" = "$help_out" ] && echo yes || echo no)"
dil --bogus
check "a bad option: exits 1, says so on stderr, after the preflight checks" "1 yes yes 0" \
    "$rc $(has "$err" "ERROR: Unknown command: --bogus") $(has "$err" "Run: docker-in-lxc --help") $(matching '^sudo')"
TEST_DIR="$NOREPO" dil --bogus
check "a bad option outside a git repository: refused as not a repository" "1 yes" \
    "$rc $(has "$err" "ERROR: Not in a git repository root directory")"

echo ""
echo "=== the preflight: git repository and origin ==="
TEST_DIR="$NOREPO" dil --status
check "no .git here: refused, git never asked" "1 yes 0" \
    "$rc $(has "$err" "Not in a git repository root directory") $(matching '^git')"
TEST_GIT_RC=2 TEST_GIT_MSG="error: No such remote 'origin'" dil --status
check "no origin (git's 2): refused as having no origin" "1 yes" \
    "$rc $(has "$err" "ERROR: No git remote 'origin' configured")"
TEST_GIT_RC=2 TEST_GIT_MSG="error: No such remote 'origin'" TEST_GIT_FAIL_FROM=2 dil --status
check "origin gone by the naming step (git's 2): refused naming the container step" "1 yes yes" \
    "$rc $(has "$err" "Cannot determine the container name: no 'origin' remote here.") $(has "$err" "git said: error: No such remote 'origin'")"
rm "$PROJ/docker-compose.yml"
dil --status
check "no Docker configuration: refused" "1 yes" "$rc $(has "$err" "ERROR: No Docker configuration found")"
: >"$PROJ/Dockerfile"
dil --status
check "a Dockerfile alone is enough" "0 yes" "$rc $(has "$out" "Found Dockerfile")"
rm "$PROJ/Dockerfile"
: >"$PROJ/docker-compose.yml"
TEST_REMOTE="git@github.com:user/repo" dil --status
check "the container is named from the origin's last two parts" "0 yes" \
    "$rc $(has "$out" "Container: docker-lxc-user_repo")"

echo ""
echo "=== --create: the host check ==="
TEST_LXC_STATE=RUNNING dil --create
check "a configured host passes, then an existing container is refused" "1 yes yes 0" \
    "$rc $(has "$out" "Host is properly configured") $(has "$err" "ERROR: Container already exists: $NAME") $(matching '^lxc-create')"
check "  every host probe was asked" "1 1 1 1" \
    "$(lines "systemctl is-active --quiet lxc") $(lines "sysctl -n net.ipv4.ip_forward") $(lines "sysctl -n net.bridge.bridge-nf-call-iptables") $(lines "ip link show lxcbr0")"
TEST_SYSTEMCTL_RC=3 dil --create
check "lxc not active (systemctl's 3): reported, the play named, nothing created" "1 yes yes 0" \
    "$rc $(has "$err" "✗ LXC service is not running") $(has "$err" "ansible-playbook ./playbooks/imports/play-lxc-install-config.yml") $(matching '^lxc-create')"
TEST_LSMOD_MISSING="overlay iptable_nat" dil --create
check "two modules not loaded: each reported, both plays named" "1 yes yes yes yes" \
    "$rc $(has "$err" "Kernel module 'overlay' not loaded") $(has "$err" "Kernel module 'iptable_nat' not loaded") $(has "$err" "play-docker-in-lxc-support.yml") $(has "$err" "play-lxc-install-config.yml")"
TEST_LSMOD_RC=1 dil --create
check "lsmod failing: stops, saying nothing was checked" "1 yes" \
    "$rc $(has "$err" "Cannot check kernel modules: lsmod could not be run.")"
TEST_SYSCTL_VALUE=0 dil --create
check "a sysctl at 0: reported with its value" "1 yes" \
    "$rc $(has "$err" "sysctl: net.ipv4.ip_forward is 0, expected 1")"
TEST_SYSCTL_FAIL_KEY=net.bridge.bridge-nf-call-iptables TEST_SYSCTL_RC=1 \
    TEST_SYSCTL_MSG="sysctl: cannot stat /proc/sys/net/bridge/bridge-nf-call-iptables: No such file or directory" \
    dil --create
check "a sysctl key that does not exist (sysctl's 1, cannot stat): reported as unreadable" "1 yes" \
    "$rc $(has "$err" "sysctl: could not read net.bridge.bridge-nf-call-iptables — sysctl said: sysctl: cannot stat")"
TEST_IP_RC=1 TEST_IP_MSG='Device "lxcbr0" does not exist.' dil --create
check "no lxcbr0 (ip's 1, does not exist): reported" "1 yes 0" \
    "$rc $(has "$err" "✗ lxcbr0 bridge does not exist") $(matching '^lxc-create')"
TEST_ARCH=riscv64 dil --create
check "an architecture with no image: refused before anything is created" "1 yes 0" \
    "$rc $(has "$err" "No Fedora LXC image is published for this architecture: riscv64") $(matching '^sudo')"

echo ""
echo "=== --create: making the container ==="
dil --create
check "a new container: created, mounted, started, provisioned, exit 0" "0 1 1 1 4" \
    "$rc $(lines "lxc-create -n $NAME -t download -- -d fedora -r 44 -a amd64") $(lines "tee -a /var/lib/lxc/$NAME/config") $(lines "lxc-start -n $NAME") $(matching '^lxc-attach -n '"$NAME"' -- ')"
check "  the mount entry names the project" "1" \
    "$(lines "lxc.mount.entry = $PROJ mnt/project none bind,create=dir 0 0")"
check "  its address is read and printed, and it says it is done" "yes yes yes" \
    "$(has "$out" "Container IP: 192.0.2.15") $(has "$out" "Ansible provisioning not yet implemented") $(has "$out" "Container created and configured!")"
TEST_ARCH=aarch64 dil --create
check "aarch64 asks for the arm64 image" "0 1" "$rc $(lines "lxc-create -n $NAME -t download -- -d fedora -r 44 -a arm64")"
TEST_LXC_IP="" dil --create
check "no address within the wait: warns and exits 1 before provisioning" "1 yes 0" \
    "$rc $(has "$out" "Container network not ready after 30s") $(matching '^lxc-attach')"
TEST_START_STATE=STOPPED dil --create
check "a container that stops while booting: named at once" "1 yes" \
    "$rc $(has "$err" "Container $NAME stopped while waiting for its network (state: STOPPED)")"
TEST_LXC_FAIL="lxc-create *" TEST_LXC_FAIL_RC=1 TEST_LXC_FAIL_MSG="lxc-create: download failed" dil --create
check "lxc-create failing: refused, nothing started" "1 yes 0" \
    "$rc $(has "$err" "Failed to create LXC container") $(matching '^lxc-start')"
TEST_DOCKER_RC=1 dil --create
check "a failed docker test inside: warns, still exits 0" "0 yes" \
    "$rc $(has "$out" "Docker test failed, but installation may still be OK")"

echo ""
echo "=== --enter ==="
TEST_LXC_STATE=RUNNING dil --enter
check "a running container: entered with the one token and the gh token, nothing started" "0 0 1" \
    "$rc $(matching '^lxc-start') $(matching '^lxc-attach -n '"$NAME"' --clear-env --set-var CLAUDE_CODE_OAUTH_TOKEN=test-claude-token --set-var GH_TOKEN=test-gh-token ')"
check "  the state is read with lxc-info" "yes" "$([ "$(matching '^lxc-info -n '"$NAME"' -s')" -ge 1 ] && echo yes || echo no)"
TEST_LXC_STATE=STOPPED dil --enter
check "a stopped container: started, its address awaited, then entered" "0 1 yes 1" \
    "$rc $(lines "lxc-start -n $NAME") $(has "$out" "Container IP: 192.0.2.15") $(matching '^lxc-attach')"
dil --enter
check "no container: refused, nothing started or entered" "1 yes 0 0" \
    "$rc $(has "$err" "ERROR: Container does not exist: $NAME") $(matching '^lxc-start') $(matching '^lxc-attach')"
TEST_LXC_STATE=RUNNING TEST_HOME="$HOME_NONE" dil --enter
check "no token directory: refused as a failed selection" "1 yes 0" \
    "$rc $(has "$err" "ERROR: Token selection failed") $(matching '^lxc-attach')"

echo ""
echo "=== --stop ==="
TEST_LXC_STATE=RUNNING dil --stop
check "a running container: stopped once, not forced" "0 1 0 yes" \
    "$rc $(lines "lxc-stop -n $NAME") $(lines "lxc-stop -n $NAME -k") $(has "$out" "Container stopped")"
TEST_LXC_STATE=RUNNING TEST_STOP_STUCK=1 dil --stop
check "a container that will not stop: forced after the wait" "0 1 yes" \
    "$rc $(lines "lxc-stop -n $NAME -k") $(has "$out" "Container did not stop gracefully, forcing...")"
TEST_LXC_STATE=STOPPED dil --stop
check "already stopped: says so, stops nothing" "0 yes 0" \
    "$rc $(has "$out" "Container is already stopped") $(matching '^lxc-stop')"
dil --stop
check "no container: refused" "1 yes 0" "$rc $(has "$err" "ERROR: Container does not exist: $NAME") $(matching '^lxc-stop')"

echo ""
echo "=== --destroy ==="
TEST_LXC_STATE=RUNNING dil --destroy
check "no terminal to answer: cancelled, exit 0, nothing asked of lxc" "0 yes 0" \
    "$rc $(has "$out" "Cancelled.") $(matching '^sudo')"

echo ""
echo "=== --status ==="
dil --status
check "no container: NOT CREATED, exit 0" "0 yes" "$rc $(has "$out" "Status: NOT CREATED")"
TEST_LXC_STATE=RUNNING dil --status
check "running: lxc-info's report and the running commands" "0 yes yes" \
    "$rc $(has "$out" "State:          RUNNING") $(has "$out" "docker-in-lxc --stop     - Stop container")"
TEST_LXC_STATE=STOPPED dil --status
check "stopped: the stopped commands" "0 yes" "$rc $(has "$out" "docker-in-lxc --destroy  - Delete container")"

echo ""
echo "=== a probe that fails is not its \"no\" (issue #719) ==="
# Each probe's own "no" is its documented exit code, with its own words where the code is
# shared (sudo fails with 1, as lxc-info, ip, sysctl and gh do). Any other failure must stop
# the script naming the probe and its exit, never be read as that "no".
NOT_REPO="fatal: not a git repository (or any of the parent directories): .git"
TEST_GIT_RC=128 TEST_GIT_MSG="$NOT_REPO" dil --status
check "git remote get-url failing (128, not its 2): not read as no origin" "1 no yes" \
    "$rc $(has "$err" "No git remote 'origin' configured") $(has "$err" "git remote get-url origin exited 128")"
TEST_GIT_RC=128 TEST_GIT_MSG="$NOT_REPO" TEST_GIT_FAIL_FROM=2 dil --status
check "  the same at the naming step: not read as no origin there either" "1 no yes" \
    "$rc $(has "$err" "no 'origin' remote here") $(has "$err" "git remote get-url origin exited 128")"
TEST_SYSTEMCTL_RC=1 TEST_SYSTEMCTL_MSG="Failed to connect to bus: No such file or directory" dil --create
check "systemctl is-active failing (1, not its 3): not read as lxc not running" "1 no yes" \
    "$rc $(has "$err" "LXC service is not running") $(has "$err" "systemctl is-active lxc exited 1")"
TEST_SYSCTL_FAIL_KEY=net.ipv4.ip_forward TEST_SYSCTL_RC=1 \
    TEST_SYSCTL_MSG="sysctl: permission denied on key 'net.ipv4.ip_forward'" dil --create
check "sysctl failing (1, not cannot stat): not reported as a host setting" "1 no yes" \
    "$rc $(has "$err" "could not read net.ipv4.ip_forward") $(has "$err" "sysctl -n net.ipv4.ip_forward exited 1")"
TEST_IP_RC=1 TEST_IP_MSG="Cannot open netlink socket: Protocol not supported" dil --create
check "ip failing (1, not does not exist): not read as no lxcbr0" "1 no yes" \
    "$rc $(has "$err" "lxcbr0 bridge does not exist") $(has "$err" "ip link show lxcbr0 exited 1")"
TEST_LXC_FAIL="lxc-info -n $NAME" TEST_LXC_FAIL_RC=1 TEST_LXC_FAIL_MSG="Insufficent privileges to control $NAME" \
    dil --status
check "lxc-info failing on its own (1, not doesn't exist): not read as no container" "1 no yes" \
    "$rc $(has "$out" "NOT CREATED") $(has "$err" "lxc-info -n $NAME exited 1")"
TEST_SUDO_FAIL="lxc-info -n $NAME" dil --status
check "sudo failing (1) for lxc-info: --status does not say NOT CREATED" "1 no yes" \
    "$rc $(has "$out" "NOT CREATED") $(has "$err" "lxc-info -n $NAME exited 1")"
TEST_SUDO_FAIL="lxc-info -n $NAME" dil --create
check "  --create does not create over a container it could not look for" "1 0 yes" \
    "$rc $(matching '^lxc-create') $(has "$err" "lxc-info -n $NAME exited 1")"
TEST_SUDO_FAIL="lxc-info -n $NAME" dil --enter
check "  --enter does not say the container does not exist" "1 no yes" \
    "$rc $(has "$err" "Container does not exist") $(has "$err" "lxc-info -n $NAME exited 1")"
TEST_SUDO_FAIL="lxc-info -n $NAME" dil --stop
check "  --stop does not say the container does not exist" "1 no yes" \
    "$rc $(has "$err" "Container does not exist") $(has "$err" "lxc-info -n $NAME exited 1")"
TEST_LXC_STATE=RUNNING TEST_SUDO_FAIL="lxc-info -n $NAME -s*" dil --stop
check "the state query failing: --stop does not call it already stopped" "1 no 0 yes" \
    "$rc $(has "$out" "already stopped") $(matching '^lxc-stop') $(has "$err" "lxc-info -n $NAME -s")"
TEST_LXC_STATE=STOPPED TEST_SUDO_FAIL="lxc-info -n $NAME -iH" dil --enter
check "the address query failing while awaited: stops at once, naming it" "1 no yes" \
    "$rc $(has "$out" "Container network not ready") $(has "$err" "lxc-info -n $NAME -iH exited 1")"
TEST_SUDO_FAIL="lxc-info -n $NAME -iH" TEST_SUDO_FAIL_FROM=2 dil --create
check "the address query failing after the wait: --create does not provision as if it had none" "1 0 yes" \
    "$rc $(matching '^lxc-attach') $(has "$err" "lxc-info -n $NAME -iH exited 1")"
TEST_LXC_STATE=RUNNING TEST_GH_RC=1 TEST_GH_MSG="could not read the gh configuration: permission denied" dil --enter
check "gh auth token failing (1, not no oauth token): not read as not logged in" "1 no 0 yes" \
    "$rc $(has "$out" "No GitHub token available") $(matching '^lxc-attach') $(has "$err" "gh auth token exited 1")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
