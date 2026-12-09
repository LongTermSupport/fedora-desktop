#!/usr/bin/env bash
# Unit-test ccy's `--teams <seat>@<team>[,...]` and its headless Quick Launch (Plan 00161
# DESIGN.md sections 5.3, 5.5 and 5.6; D36, D38, D44, D48).
#
# WHY THIS TEST EXISTS. A ccy session is in an agent team bus team only when its launch names
# it. The launcher validates the list on the host with `agent-bus seat check` right after its
# own argument parsing (a usage error is 64 before any prompt, SSH or token work), and just
# before the container starts runs `agent-bus seat take`, which creates a missing seat and
# refuses a held one, and a restart or restore comes back in the same seats. Either way the
# container is told about the bus (Plan 00203 H1, H2): a session in ccy's tmux gets the
# ccy-session label and, unless --no-bus, its desired membership (written by ccy-teams internal
# membership-init) mounted read-only with the SELinux relabel, and PINGBUS_MEMBERSHIP; a plain
# launch calls no agent-bus. A headless launch never reads the Quick Launch prompt (stdin is the
# session's own input): with no launch-choice flag it takes the saved choices or is refused,
# and a key that needs a passphrase refuses it, since a headless launch never unlocks one.
#
# Three layers: lib/agent-bus-seats.bash's functions against a fake agent-bus; the REAL
# launcher, run in a throwaway repository with stub engine and SSH tools, for every refusal
# that must happen before anything runs; and the launcher's Quick Launch block and headless key
# check, cut out of it and run against a saved configuration with `read -p` replaced by a
# recorder. The wiring the run line needs is read from the launcher's text.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
CCY_DIR="$REPO_ROOT/files/var/local/claude-yolo"
LAUNCHER="$CCY_DIR/claude-yolo"
LIB_DIR="$CCY_DIR/lib"
SEATS_LIB="$LIB_DIR/agent-bus-seats.bash"
MEMBERSHIP_LIB="$LIB_DIR/agent-bus-membership.bash"
# shellcheck source-path=SCRIPTDIR source=lib/ccy-test-limits.bash
. "$SCRIPT_DIR/lib/ccy-test-limits.bash" || exit 1
# The image's build-context staging and build are in tasks/claude-yolo-image.yml, which
# play-claude-yolo.yml and play-claude-code-consumer.yml import (Plan 00233).
PLAY="$REPO_ROOT/tasks/claude-yolo-image.yml"
RELEASE_PIN="$REPO_ROOT/files/usr/local/share/ccy/ccy-release.pin"

for f in "$LAUNCHER" "$SEATS_LIB" "$MEMBERSHIP_LIB" "$LIB_DIR/common-pure.bash" "$LIB_DIR/session-registry.bash" \
    "$LIB_DIR/restart-request.bash" "$LIB_DIR/ssh-handling.bash"; do
    if [ ! -f "$f" ]; then
        echo "FAIL: not found: $f" >&2
        exit 1
    fi
done
unset PINGBUS_SEATS PINGBUS_TEAMS PINGBUS_HOME PINGBUS_MEMBERSHIP GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        echo "  PASS: $label"
    else
        failed=$((failed + 1))
        echo "  FAIL: $label → '$got' (wanted '$want')"
    fi
}
yes_no() { if "$@"; then echo yes; else echo no; fi; }
has() { yes_no grep -qF -- "$1" "$2"; }

# The fake agent-bus: every call is one line in $FAKE_BUS_LOG. `seat check` drops spaces and
# tabs, refuses an empty item (64) as seat.py does, and prints the list; FAKE_CHECK_RC and
# FAKE_CHECK_OUT override it. `seat take` prints a CHANGED line and exits FAKE_TAKE_RC.
bus_bin="$work/bus-bin"
mkdir -p "$bus_bin"
cat >"$bus_bin/agent-bus" <<'FAKE'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_BUS_LOG"
if [ "$1 $2" = "seat check" ]; then
    if [ "${FAKE_CHECK_RC:-0}" -ne 0 ]; then
        echo "agent-bus seat check: refused (fake)" >&2
        exit "$FAKE_CHECK_RC"
    fi
    if [ -n "${FAKE_CHECK_OUT+set}" ]; then
        printf '%s' "$FAKE_CHECK_OUT"
        exit 0
    fi
    list="${3//[[:space:]]/}"
    case ",$list," in
    *,,*)
        echo "agent-bus seat check: an empty item in '$3' (write the list without spaces, or quote it)" >&2
        exit 64
        ;;
    esac
    if [ "${4:-}" = --resolved ] && [[ ",$list," =~ ,[a-z][a-z0-9-]*, ]]; then
        echo "agent-bus seat check: a team alone is answered on a terminal (fake)" >&2
        exit 64
    fi
    printf '%s\n' "$list"
    exit 0
fi
# `seat choose <team>`: FAKE_CHOOSE_OUT, else seat 1 held, 2 free, 3 new; FAKE_CHOOSE_RC refuses.
if [ "$1 $2" = "seat choose" ]; then
    if [ "${FAKE_CHOOSE_RC:-0}" -ne 0 ]; then
        echo "agent-bus seat choose: refused (fake)" >&2
        exit "$FAKE_CHOOSE_RC"
    fi
    if [ -n "${FAKE_CHOOSE_OUT+set}" ]; then
        printf '%s' "$FAKE_CHOOSE_OUT"
        exit 0
    fi
    printf 'CHOICE\t%s\t%s\t%s\tccy (podman)\n' 1 held myrepo.1+local.podman 2 free myrepo.2+local.podman \
        3 new myrepo.3+local.podman
    printf 'DEFAULT\t2\n'
    exit 0
fi
if [ "$1 $2" = "seat take" ]; then
    echo "CHANGED seat $3 fake-handle"
    exit "${FAKE_TAKE_RC:-0}"
fi
echo "fake agent-bus: unexpected call: $*" >&2
exit 70
FAKE
chmod 755 "$bus_bin/agent-bus"
export FAKE_BUS_LOG="$work/bus.log"
bus_calls() { if [ -s "$FAKE_BUS_LOG" ]; then paste -sd'|' "$FAKE_BUS_LOG"; else echo none; fi; }

# The fake ccy-teams: each call is one line in $FAKE_BUS_LOG (after agent-bus's own calls, in
# order). `choose-teams --type=podman [LIST]` is the team and seat chooser, Go's (its list, scope
# question and seat chooser are tested there): it prints FAKE_CHOOSE_TEAMS (default 2@team-a;
# empty is the owner leaving the chooser) and exits FAKE_CHOOSE_TEAMS_RC.
cat >"$bus_bin/ccy-teams" <<'FAKE'
#!/usr/bin/env bash
# The launcher's agent-bus verbs are what they were for an agent-bus list: `internal seat-check`
# and `seat-take` are agent-bus's own seat check and take, and `internal bus-disconnected
# <status> <pingbus> ...` is that pingbus call. Each is forwarded with no line of its own, so the
# log holds the calls the launcher's own verbs make, as before. Its status goes to
# $FAKE_BUS_LOG.status.
# A list of v2- teams is a teamchat list: check prints it and take does nothing, with no
# agent-bus call. An agent-bus list with agent-bus missing is refused 78, naming the play.
# `internal seat-resume --relaunch=<why> --given=<list as given> --before=<n> <list> -- <claude
# args>` (issues 417, 423): it refuses --continue (64, naming the plain launch), else prints the
# count and claude's words, NUL separated, with --resume FAKE_SEAT_CONVERSATION added when set and
# no --resume is given; FAKE_RESUME_OUT replaces the whole answer. Logged as its relaunch value,
# the list and the list as given.
if [ "$1 $2" = "internal seat-resume" ]; then
    printf 'ccy-teams internal seat-resume %s %s %s\n' "$3" "$6" "$4" >>"$FAKE_BUS_LOG"
    list=$6 before=${5#--before=}
    shift 7
    [ -z "${FAKE_RESUME_OUT+x}" ] || { printf '%s' "$FAKE_RESUME_OUT" && exit 0; }
    for a in "$@"; do
        case "$a" in --continue | -c) printf 'ccy: refuses --continue in a team seat.\n  Resume the conversation the seats recorded:\n    ccy --teams %s\n' "$list" >&2 && exit 64 ;; esac
    done
    printf '%s\0' "$before" "$@"
    case " $* " in *" --resume "* | *" -r "*) ;; *) [ -z "${FAKE_SEAT_CONVERSATION:-}" ] || printf '%s\0' --resume "$FAKE_SEAT_CONVERSATION" ;; esac
    exit 0
fi
case "$1 $2 $3" in
"internal seat-check "*@v2-*) printf '%s\n' "$3" && exit 0 ;;
"internal seat-take "*@v2-*) exit 0 ;;
esac
case "$1 $2" in
"internal seat-check" | "internal seat-take")
    command -v agent-bus >/dev/null || {
        echo "ccy-teams: internal $2: agent-bus is not installed; an agent-bus (v1) team needs it: install it with play-agent-bus.yml, or launch on teamchat teams only." >&2
        exit 78
    } ;;
esac
case "$1 $2" in
"internal seat-check") shift 2 && exec agent-bus seat check "$@" ;;
"internal seat-take") shift 2 && exec agent-bus seat take "$@" ;;
"internal bus-disconnected") printf '%s\n' "$3" >>"$FAKE_BUS_LOG.status" && shift 3 && exec "$@" ;;
esac
# `internal launch-args <session> <checkout> <seats> <Z or empty> -- <mounts>`: an agent-bus
# list's lines (the exit's root, then membership-init's mount), or fails. Logged as its first
# three arguments; the whole call goes to $FAKE_BUS_LOG.launch.
if [ "$1 $2" = "internal launch-args" ]; then
    printf 'ccy-teams internal launch-args %s %s %s\n' "$3" "$4" "$5" >>"$FAKE_BUS_LOG"
    printf '%s\n' "$*" >>"$FAKE_BUS_LOG.launch"
    [ "${FAKE_INIT_RC:-0}" -eq 0 ] || { echo "ccy-teams: launch-args refused (fake)" >&2; exit "$FAKE_INIT_RC"; }
    printf '%s\n' "$4/.claude/ccy/pingbus/seats" -v "/run/user/1000/ccy/membership/$3:/run/ccy/membership:ro${6:+,Z}" \
        -e PINGBUS_MEMBERSHIP=/run/ccy/membership
    exit 0
fi
printf 'ccy-teams %s\n' "$*" >>"$FAKE_BUS_LOG"
if [ "$1 $2" = "describe-seats --block" ]; then
    printf 'This session is on teams (fake block): %s\n' "$3"
    exit "${FAKE_BLOCK_RC:-0}"
fi
[ "${FAKE_CHOOSE_TEAMS_RC:-0}" -eq 0 ] || exit "$FAKE_CHOOSE_TEAMS_RC"
[ -z "${FAKE_CHOOSE_TEAMS-x}" ] || printf '%s\n' "${FAKE_CHOOSE_TEAMS-2@team-a}"
FAKE
chmod 755 "$bus_bin/ccy-teams"

# The fake host pingbus (CCY_TEAMS_PINGBUS): each call is one line in $FAKE_BUS_LOG; it exits
# FAKE_PINGBUS_RC. With FAKE_PINGBUS_SLEEP it first takes that long, then logs `pingbus done`
# (its sleep holds none of the caller's streams, so a kill ends the wait at once).
cat >"$bus_bin/pingbus" <<'FAKE'
#!/usr/bin/env bash
printf 'pingbus %s\n' "$*" >>"$FAKE_BUS_LOG"
if [ -n "${FAKE_PINGBUS_SLEEP:-}" ]; then
    sleep "$FAKE_PINGBUS_SLEEP" </dev/null >>"$FAKE_BUS_LOG.sleep" 2>>"$FAKE_BUS_LOG.sleep"
    echo "pingbus done" >>"$FAKE_BUS_LOG"
fi
if [ "${FAKE_PINGBUS_RC:-0}" -ne 0 ]; then
    echo "pingbus: refused (fake)" >&2
fi
exit "${FAKE_PINGBUS_RC:-0}"
FAKE
chmod 755 "$bus_bin/pingbus"
# A host with ccy-teams but no agent-bus (a teamchat-only host).
teams_only_bin="$work/teams-only-bin"
mkdir -p "$teams_only_bin"
cp "$bus_bin/ccy-teams" "$bus_bin/pingbus" "$teams_only_bin/"

# The fake clock: `date +%s%3N` prints FAKE_NOW_MS when a test sets it, so the test owns the time
# the launcher records; every other `date`, and that one with FAKE_NOW_MS unset, is the real one.
FAKE_REAL_DATE=$(command -v date)
export FAKE_REAL_DATE
cat >"$bus_bin/date" <<'FAKE'
#!/usr/bin/env bash
if [ "$*" = "+%s%3N" ] && [ -n "${FAKE_NOW_MS:-}" ]; then
    echo "$FAKE_NOW_MS"
    exit 0
fi
exec "$FAKE_REAL_DATE" "$@"
FAKE
chmod 755 "$bus_bin/date"

# The fake engine (container_cmd): each call is one line in $FAKE_BUS_LOG. The container is the
# process whose pid is in $FAKE_CTR_PID: `ps` prints an id while it lives, `stop` ends it.
# FAKE_PS_RC fails `ps`.
cat >"$bus_bin/podman" <<'FAKE'
#!/usr/bin/env bash
printf 'podman %s\n' "$*" >>"$FAKE_BUS_LOG"
pid=""
if [ -f "${FAKE_CTR_PID:-}" ]; then pid=$(cat "$FAKE_CTR_PID"); fi
case "$1" in
ps)
    [ "${FAKE_PS_RC:-0}" -eq 0 ] || { echo "podman: ps refused (fake)" >&2; exit "$FAKE_PS_RC"; }
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then echo 0123456789ab; fi
    ;;
stop) kill "$pid" && rm -f "$FAKE_CTR_PID" && echo "$4" ;;
*) echo "fake podman: unexpected call: $*" >&2 && exit 70 ;;
esac
FAKE
chmod 755 "$bus_bin/podman"
export FAKE_CTR_PID="$work/container.pid" FAKE_LAUNCHER_PID="$work/launcher.pid" LAUNCHER

echo "=== lib/agent-bus-seats.bash ==="

# lib_run <function> [args...]: call a function with the libraries loaded and the fake on
# PATH; prints its stdout, then "rc=<n>". stderr goes to lib.err. take_and_show runs
# ccy_seats_take, then prints the container arguments it left, each followed by '|'. The
# session this runs in is FAKE_SESSION (empty: outside ccy's tmux); the SELinux relabel is
# CCY_MOUNT_RELABEL, as the launcher sets it.
cat >"$work/lib-run.bash" <<'RUN'
. "$LIB_DIR/common-pure.bash"
. "$LIB_DIR/agent-bus-membership.bash"
. "$LIB_DIR/agent-bus-seats.bash"
ccy_tmux_current_session() { [ "${FAKE_SESSION_RC:-0}" -eq 0 ] || return 1; printf '%s' "${FAKE_SESSION-ccy-proj-1}"; }
container_cmd() { podman "$@"; }
# The launcher's own debug and cleanup, cut out of it; the SSH steps (no keys here) are stubs.
. <(awk '/^debug\(\) \{$/,/^\}$/; /^cleanup\(\) \{$/,/^\}$/' "$LAUNCHER")
_probe_agent_stop() { :; }
ccy_askpass_passphrase_discard() { :; }
ccy_agent_filter_stop() { :; }
DEBUG_CCY=false DEBUG_LOG="" CONFIG_TEMP="$FAKE_CTR_PID.config"
# The launch, then the container's run in the foreground (the process FAKE_CTR_PID names) with
# the launcher's EXIT trap, as when a closed tmux window sends the launcher SIGHUP. The
# launcher's pid is written to FAKE_LAUNCHER_PID.
launch_then_wait_on_the_container() {
    ccy_seats_take "$@" >/dev/null || return
    trap cleanup EXIT
    echo "$$" >"$FAKE_LAUNCHER_PID"
    sh -c 'echo "$$" >"$FAKE_CTR_PID" && exec sleep 30'
}
# The seated launch's conversation step (issue 417): CLAUDE_ARGS from the words after <list>
# <relaunch>, then what ccy_seats_resume leaves in CLAUDE_ARGS_BEFORE_SEPARATOR and CLAUDE_ARGS.
resume_and_show() {
    local list="$1" relaunch="$2" s=0
    shift 2
    CLAUDE_ARGS=("$@") CLAUDE_ARGS_BEFORE_SEPARATOR=""
    ccy_seats_resume "$list" "$relaunch" "$list" || s=$?
    printf '%s|' "$CLAUDE_ARGS_BEFORE_SEPARATOR" "${CLAUDE_ARGS[@]}"
    return "$s"
}
take_and_show() {
    ccy_seats_take "$@"
    local s=$?
    printf '%s|' "${CCY_SEAT_RUN_ARGS[@]}"
    return "$s"
}
# The launch with the launcher's three mount arrays set, as they are by the time it takes seats.
mounts_then_take() {
    local DOCKER_MOUNTS=(-v /a:/b) SSH_MOUNTS=(-v /k:/k:ro) GUI_MOUNTS=(-v /g:/g)
    ccy_seats_take "$@"
}
# The launch, then the launcher's cleanup once the container has gone.
take_then_disconnect() {
    ccy_seats_take "$@" >/dev/null || return
    ccy_bus_disconnected
}
# The launch, then the launcher's cleanup with Ctrl-C mashed at the launcher's process group
# while pingbus runs (run under setsid, so the group is this run's alone).
take_then_cleanup_mashed() {
    ccy_seats_take "$@" >/dev/null || return
    (for _ in 1 2 3 4 5; do sleep 0.2; kill -INT 0; done) &
    cleanup
}
# The launcher's cleanup, then what SIGINT and SIGHUP are left as (nothing printed: the default).
cleanup_then_show_signals() {
    ccy_seats_take "$@" >/dev/null || return
    cleanup
    trap -p INT HUP
}
"$@"
printf 'rc=%s' "$?"
RUN
lib_run() {
    : >"$FAKE_BUS_LOG"
    (cd "$work" && LIB_DIR="$LIB_DIR" PATH="$bus_bin:$PATH" CCY_MOUNT_RELABEL="${CCY_MOUNT_RELABEL-z}" \
        CCY_TEAMS_PINGBUS="$bus_bin/pingbus" XDG_RUNTIME_DIR="$work/run" \
        bash "$work/lib-run.bash" "$@" 2>"$work/lib.err")
}
# lib_run in a process group of its own (setsid; --wait in case it forks), for a test that
# signals the launcher's process group.
lib_run_own_group() {
    : >"$FAKE_BUS_LOG"
    (cd "$work" && LIB_DIR="$LIB_DIR" PATH="$bus_bin:$PATH" CCY_MOUNT_RELABEL="${CCY_MOUNT_RELABEL-z}" \
        CCY_TEAMS_PINGBUS="$bus_bin/pingbus" XDG_RUNTIME_DIR="$work/run" \
        setsid --wait bash "$work/lib-run.bash" "$@" 2>"$work/lib.err")
}
INIT="ccy-teams internal launch-args"
MOUNT="-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership"

check "seat check prints the canonical list" "dev1@team-a,qa2@team-b
rc=0" "$(lib_run ccy_seats_check " dev1@team-a , qa2@team-b" true)"
check "seat check is given the list as one argument" "seat check  dev1@team-a , qa2@team-b" "$(bus_calls)"
check "seat check's 64 is passed on" "rc=64" "$(FAKE_CHECK_RC=64 lib_run ccy_seats_check x true)"
check "seat check's 78 is passed on" "rc=78" "$(FAKE_CHECK_RC=78 lib_run ccy_seats_check x true)"
check "a seat check with nothing on stdout: refused, 78" "rc=78" \
    "$(FAKE_CHECK_OUT='' lib_run ccy_seats_check dev1@team-a true)"
check "a seat check printing two lines: refused, 78" "rc=78" \
    "$(FAKE_CHECK_OUT=$'a@b\nc@d' lib_run ccy_seats_check dev1@team-a true)"
check "agent-bus not installed, an agent-bus list: ccy-teams' 78 is passed on" "rc=78" \
    "$(LIB_DIR="$LIB_DIR" PATH="$teams_only_bin:/usr/bin:/bin" bash "$work/lib-run.bash" ccy_seats_check dev1@team-a true 2>"$work/lib.err")"
check "that refusal names the play that installs it" "yes" "$(has play-agent-bus.yml "$work/lib.err")"
check "agent-bus not installed, a teamchat list: checked without it" "1@v2-team
rc=0" "$(LIB_DIR="$LIB_DIR" PATH="$teams_only_bin:/usr/bin:/bin" bash "$work/lib-run.bash" ccy_seats_check 1@v2-team true 2>"$work/lib.err")"
check "attended, a team alone is kept for the chooser" "team-a,qa@team-b
rc=0" "$(lib_run ccy_seats_check team-a,qa@team-b true)"
check "unattended, the check asks for every seat named" "rc=64" "$(lib_run ccy_seats_check team-a false)"
check "  with --resolved" "seat check team-a --resolved" "$(bus_calls)"

# Issue 417: the seated launch's conversation is ccy-teams internal seat-resume's decision (its Go
# tests hold it); the library hands it claude's words and the relaunch value, and takes back the
# count before any `--` and the words, which replace CLAUDE_ARGS.
cid=0f1e2d3c-4b5a-4968-8776-655443322110
check "a plain seated launch: claude's words with the recorded --resume added" "2|--model|x|--resume|$cid|rc=0" \
    "$(FAKE_SEAT_CONVERSATION=$cid lib_run resume_and_show dev1@team-a "" --model x)"
check "  it was given the relaunch value, the list and the list as given" \
    "ccy-teams internal seat-resume --relaunch= dev1@team-a --given=dev1@team-a" "$(bus_calls)"
check "a relaunch passes its value on" "ccy-teams internal seat-resume --relaunch=1 dev1@team-a --given=dev1@team-a" \
    "$(lib_run resume_and_show dev1@team-a 1 --resume abc >/dev/null; bus_calls)"
check "a refusal is the launch's code (64), CLAUDE_ARGS untouched" "|--continue|rc=64" "$(lib_run resume_and_show dev1@team-a "" --continue)"
check "  the refusal names the plain launch" "yes" "$(has '    ccy --teams dev1@team-a' "$work/lib.err")"
check "an answer without a count: refused, 78, CLAUDE_ARGS untouched" "|--model|x|rc=78" "$(FAKE_RESUME_OUT='x' lib_run resume_and_show dev1@team-a "" --model x)"
check "  it names the verb" "yes" "$(has 'seat-resume' "$work/lib.err")"

check "take with a list in ccy's tmux: the label, the read-only relabelled mount and the marker" \
    "--label|ccy-session=ccy-proj-1|$MOUNT|rc=0" \
    "$(lib_run take_and_show dev1@team-a,qa2@team-b false false yolo-1)"
check "take, interactive: the membership first, no --no-prompt, then the launch block for the list" \
    "$INIT ccy-proj-1 $work dev1@team-a,qa2@team-b|seat take dev1@team-a,qa2@team-b|ccy-teams describe-seats --block dev1@team-a,qa2@team-b" "$(bus_calls)"
rm -f "$FAKE_BUS_LOG.launch"
lib_run take_and_show dev1@team-a false false yolo-1 >/dev/null
check "launch-args is given the relabel, then -- and the launcher's mounts (none set here)" \
    "internal launch-args ccy-proj-1 $work dev1@team-a Z --" "$(cat "$FAKE_BUS_LOG.launch")"
rm -f "$FAKE_BUS_LOG.launch"
CCY_MOUNT_RELABEL='' DOCKER_MOUNTS_SET=1 lib_run mounts_then_take dev1@team-a false false yolo-1 >/dev/null
check "  no relabel is an empty argument; DOCKER_MOUNTS, SSH_MOUNTS and GUI_MOUNTS follow --" \
    "internal launch-args ccy-proj-1 $work dev1@team-a  -- -v /a:/b -v /k:/k:ro -v /g:/g" "$(cat "$FAKE_BUS_LOG.launch")"
check "the PINGBUS_SEATS variable and the ccy-seats label are retired (H2)" "no" \
    "$(grep -q 'PINGBUS_SEATS\|ccy-seats' <<<"$(lib_run take_and_show dev1@team-a false false yolo-1)" && echo yes || echo no)"
check "take's CHANGED lines go to stderr, never stdout" "rc=0" "$(lib_run ccy_seats_take dev1@team-a false false yolo-1)"
check "they are shown" "yes" "$(has "CHANGED seat dev1@team-a" "$work/lib.err")"
check "the launch block is shown on stderr" "yes" "$(has "This session is on teams (fake block): dev1@team-a" "$work/lib.err")"
lib_run ccy_seats_take dev1@team-a true false yolo-1 >/dev/null
check "take, unattended: --no-prompt" "$INIT ccy-proj-1 $work dev1@team-a|seat take dev1@team-a --no-prompt|ccy-teams describe-seats --block dev1@team-a" "$(bus_calls)"
check "take's 75 (a held seat) is passed on" "rc=75" \
    "$(FAKE_TAKE_RC=75 lib_run ccy_seats_take dev1@team-a false false yolo-1)"
check "  and no block is shown for seats that were not taken" "$INIT ccy-proj-1 $work dev1@team-a|seat take dev1@team-a" "$(bus_calls)"
check "a launch block that cannot be made stops the launch with its code" "rc=70" \
    "$(FAKE_BLOCK_RC=70 lib_run ccy_seats_take dev1@team-a false false yolo-1)"
check "  and says so, with the code" "yes" "$(has "Not starting: ccy-teams describe-seats --block failed (exit 70" "$work/lib.err")"
check "take's 78 is passed on" "rc=78" "$(FAKE_TAKE_RC=78 lib_run ccy_seats_take dev1@team-a true false yolo-1)"
check "no list, in ccy's tmux (a plain session): the label, PINGBUS_MEMBERSHIP=off, no v1 kit" \
    "--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0" "$(lib_run take_and_show "" false false yolo-1)"
check "  nothing is called: the image has no v1 kit, so no v1 membership is written" "none" "$(bus_calls)"
check "no list, outside ccy's tmux: no label, no kit" "-e|PINGBUS_MEMBERSHIP=off|rc=0" \
    "$(FAKE_SESSION='' lib_run take_and_show "" false false yolo-1)"
check "  nothing is called" "none" "$(bus_calls)"
check "a list outside ccy's tmux: the membership is named after the container, no label" \
    "-v|/run/user/1000/ccy/membership/yolo-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0" \
    "$(FAKE_SESSION='' lib_run take_and_show dev1@team-a false false yolo-1)"
check "no SELinux relabel (Permissive off, or a forwarded agent): the mount is plain :ro" \
    "--label|ccy-session=ccy-proj-1|-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0" \
    "$(CCY_MOUNT_RELABEL='' lib_run take_and_show dev1@team-a false false yolo-1)"
check "--no-bus in ccy's tmux: the label, PINGBUS_MEMBERSHIP=off, no mount (H33b)" \
    "--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0" "$(lib_run take_and_show "" false true yolo-1)"
check "  nothing is called" "none" "$(bus_calls)"
# Fable's M6 review B1: tmux reuses a name once its session ends, so a --no-bus launch removes
# the membership an earlier session left under its name; with no name it has none to remove.
stale="$work/run/ccy/membership/ccy-proj-1"
mkdir -p "$stale" "$work/run/ccy/membership/yolo-1"
printf '{}\n' >"$stale/membership.json"
lib_run take_and_show "" false true yolo-1 >/dev/null
check "--no-bus in ccy's tmux removes the membership left under its name" "no" "$(yes_no test -e "$stale")"
FAKE_SESSION='' lib_run take_and_show "" false true yolo-1 >/dev/null
check "  outside ccy's tmux it has no name, and nothing is removed" "yes" "$(yes_no test -d "$work/run/ccy/membership/yolo-1")"
mkdir -p "$stale"
lib_run take_and_show "" false false yolo-1 >/dev/null
check "a launch on no team in ccy's tmux removes it too" "no" "$(yes_no test -e "$stale")"
mkdir -p "$stale"
lib_run take_and_show dev1@team-a false false yolo-1 >/dev/null
check "  a launch on the bus leaves its directory to membership-init" "yes" "$(yes_no test -d "$stale")"
check "--no-bus with seats (a Quick Launch team): refused 64 before any seat is taken" "rc=64" \
    "$(lib_run ccy_seats_take dev1@team-a false true yolo-1)"
check "  nothing is called" "none" "$(bus_calls)"
check "  and it says why" "yes" "$(has "--no-bus leaves the agent team bus out" "$work/lib.err")"
check "a membership that cannot be written stops the launch with its code, before any seat" "rc=3" \
    "$(FAKE_INIT_RC=3 lib_run ccy_seats_take dev1@team-a false false yolo-1)"
check "  only membership-init ran" "$INIT ccy-proj-1 $work dev1@team-a" "$(bus_calls)"
check "a session that cannot be named stops the launch" "rc=1" \
    "$(FAKE_SESSION_RC=1 lib_run ccy_seats_take "" false false yolo-1)"

# Plan 00194 Task 2.0b: once the container has gone, the launcher has pingbus tell each team
# about a seat the session held that ended without its goodbye (a closed terminal, podman
# stop, a crash), naming the session's report and the launch's start in epoch milliseconds.
seats_root="$work/.claude/ccy/pingbus/seats"
mkdir -p "$seats_root"
disconnect_re="^pingbus seat disconnected --root $seats_root --session ccy-proj-1 --since [0-9]{13}\$"
fake_now_ms=1762000000123
check "after the container, pingbus is asked to tell what ended without a goodbye" "rc=0" \
    "$(FAKE_NOW_MS=$fake_now_ms lib_run take_then_disconnect dev1@team-a false false yolo-1)"
# The launch's start is the clock the launcher was given, exactly: a window between reads of the
# real clock taken in three processes failed on CI runs that did nothing wrong. The real clock's
# shape (thirteen digits) is checked below by disconnect_re, on runs with no fake clock.
check "  with the seats, the session and the launch's start" "yes" \
    "$(grep -qxF -- "pingbus seat disconnected --root $seats_root --session ccy-proj-1 --since $fake_now_ms" "$FAKE_BUS_LOG" && echo yes || echo no)"
check "  after the seats were taken" "yes" \
    "$(grep -qE -- "$disconnect_re" <<<"$(tail -n 1 "$FAKE_BUS_LOG")" && echo yes || echo no)"
lib_run take_then_disconnect "" false false yolo-1 >/dev/null
check "a plain session in ccy's tmux (no team, so no kit): pingbus is not run" "none" "$(bus_calls)"
FAKE_SESSION='' lib_run take_then_disconnect dev1@team-a false false yolo-1 >/dev/null
check "outside ccy's tmux the session's report is the container's name" "1" \
    "$(grep -cE "^pingbus seat disconnected --root $seats_root --session yolo-1 --since [0-9]{13}\$" "$FAKE_BUS_LOG")"
lib_run take_then_disconnect "" false true yolo-1 >/dev/null
check "--no-bus: nothing to tell, pingbus is not run" "none" "$(bus_calls)"
FAKE_SESSION='' lib_run take_then_disconnect "" false false yolo-1 >/dev/null
check "no kit (no list, outside tmux): pingbus is not run" "none" "$(bus_calls)"
check "a failure is said on stderr and is not the launcher's (a restart still goes ahead)" "rc=0" \
    "$(FAKE_PINGBUS_RC=1 lib_run take_then_disconnect dev1@team-a false false yolo-1)"
check "  it names the command" "yes" "$(has "pingbus seat disconnected failed" "$work/lib.err")"
check "Ctrl-C mashed while the launcher's cleanup runs pingbus does not stop it" "rc=0" \
    "$(FAKE_PINGBUS_SLEEP=1.5 lib_run_own_group take_then_cleanup_mashed dev1@team-a false false yolo-1)"
check "  pingbus finished" "1" "$(grep -c '^pingbus done$' "$FAKE_BUS_LOG")"
check "  and nothing was said to have failed" "no" "$(has "failed" "$work/lib.err")"
check "  SIGINT and SIGHUP are the launcher's again afterwards (a restart's exec inherits them)" "rc=0" \
    "$(lib_run cleanup_then_show_signals dev1@team-a false false yolo-1)"

# G3 of Plan 00194's acceptance: a closed tmux window. The launcher (the pane's session leader)
# gets SIGHUP while podman runs in the foreground; bash runs its EXIT trap at once, without
# waiting for podman, and podman hears of the hangup only once the launcher has gone. So the
# cleanup finds the container still running, and holding the seats: it is stopped first. A
# second SIGHUP during the cleanup (any further signal from the terminal side) is ignored.
disconnect_log="$work/.claude/ccy/pingbus/disconnect.log"
rm -f "$disconnect_log" "$FAKE_CTR_PID" "$FAKE_LAUNCHER_PID"
: >"$FAKE_BUS_LOG"
(cd "$work" && PATH="$bus_bin:$PATH" CCY_MOUNT_RELABEL=z CCY_TEAMS_PINGBUS="$bus_bin/pingbus" \
    XDG_RUNTIME_DIR="$work/run" LIB_DIR="$LIB_DIR" FAKE_PINGBUS_SLEEP=1.5 \
    setsid --wait bash "$work/lib-run.bash" launch_then_wait_on_the_container dev1@team-a false false yolo-1 \
    >"$work/hangup.out" 2>"$work/lib.err") &
hangup_run=$!
for _ in $(seq 1 100); do
    { [ -s "$FAKE_CTR_PID" ] || ! kill -0 "$hangup_run" 2>/dev/null; } && break
    sleep 0.1
done
container_pid=$(cat "$FAKE_CTR_PID")
kill -HUP "$(cat "$FAKE_LAUNCHER_PID")"
for _ in $(seq 1 50); do
    { grep -q '^pingbus seat disconnected' "$FAKE_BUS_LOG" || ! kill -0 "$hangup_run" 2>/dev/null; } && break
    sleep 0.1
done
kill -HUP "$(cat "$FAKE_LAUNCHER_PID")"
wait "$hangup_run"
check "a hangup while the container runs: the container is stopped, then pingbus is run, to its end" \
    "podman ps -q --filter name=^yolo-1\$|podman stop -t 10 yolo-1|pingbus|pingbus done" \
    "$(awk '/^(podman|pingbus)/ { sub(/^pingbus seat disconnected .*/, "pingbus"); print }' "$FAKE_BUS_LOG" | paste -sd'|')"
check "  the container's process has ended" "no" "$(yes_no kill -0 "$container_pid" 2>/dev/null)"
check "  ccy-teams is told the container still ran (its id, not an exit status)" "0123456789ab" \
    "$(tail -n 1 "$FAKE_BUS_LOG.status")"
check "  the disconnect log says so, owner-only" "600|1|1" \
    "$(stat -c %a "$disconnect_log")|$(grep -c 'launcher session=ccy-proj-1 the container yolo-1 still ran at the launcher.s exit' "$disconnect_log")|$(grep -c 'launcher session=ccy-proj-1 pingbus seat disconnected exited 0$' "$disconnect_log")"

rm -f "$disconnect_log"
container_rc=75 lib_run take_then_disconnect dev1@team-a false false yolo-1 >/dev/null
check "a container already gone: ccy-teams is told its exit status (75, a relaunch)" "75" \
    "$(tail -n 1 "$FAKE_BUS_LOG.status")"
check "a container already gone is not stopped; the disconnect log has pingbus's exit" "0|1" \
    "$(grep -c '^podman stop' "$FAKE_BUS_LOG")|$(grep -c 'pingbus seat disconnected exited 0$' "$disconnect_log")"
# Plan 00265 R89: the status ccy-teams was given is logged, so a session ended by its container
# being stopped from outside (143, as at a shutdown) is told apart from one that ended.
check "  the disconnect log names the status ccy-teams was given" "1" \
    "$(grep -c 'launcher session=ccy-proj-1 ccy-teams is told the session ended with status 75$' "$disconnect_log")"
rm -f "$disconnect_log"
FAKE_PINGBUS_RC=1 lib_run take_then_disconnect dev1@team-a false false yolo-1 >/dev/null
check "a pingbus failure is in the disconnect log too" "1" "$(grep -c 'pingbus seat disconnected failed (exit 1' "$disconnect_log")"
rm -f "$disconnect_log"
check "a container that cannot be asked about: said, logged, and the teams are still told" "rc=0|1|1" \
    "$(FAKE_PS_RC=125 lib_run take_then_disconnect dev1@team-a false false yolo-1)|$(grep -c 'could not ask whether the container yolo-1' "$disconnect_log")|$(grep -cE "$disconnect_re" "$FAKE_BUS_LOG")"
check "  on stderr too" "yes" "$(has "could not ask whether the container yolo-1" "$work/lib.err")"
started=$(date +%s)
check "a pingbus that hangs is ended at the bound, said, and not the launcher's" "rc=0" \
    "$(CCY_BUS_DISCONNECT_TIMEOUT_S=1 FAKE_PINGBUS_SLEEP=20 lib_run take_then_disconnect dev1@team-a false false yolo-1)"
check "  within the bound" "yes" "$(yes_no [ $(($(date +%s) - started)) -lt 10 ])"
check "  it is said, with the bound" "yes" "$(has "1 s" "$work/lib.err")"
check "  pingbus did not finish" "0" "$(grep -c '^pingbus done$' "$FAKE_BUS_LOG")"
check "the bound is the launcher's own by default" "yes" \
    "$(yes_no grep -qE '^CCY_BUS_DISCONNECT_TIMEOUT_S="\$\{CCY_BUS_DISCONNECT_TIMEOUT_S:-60\}"$' "$LIB_DIR/agent-bus-membership.bash")"
check "no cleanup before a launch: nothing is run" "rc=0" "$(lib_run ccy_bus_disconnected)"
check "  pingbus is not run" "none" "$(bus_calls)"
rm -r "$work/.claude"
lib_run take_then_disconnect dev1@team-a false false yolo-1 >/dev/null
check "a checkout with no seats has nothing to tell: pingbus is not run" "0" \
    "$(grep -c '^pingbus' "$FAKE_BUS_LOG")"

# canon <flag-pos> <value-pos> <canonical> <args...>: the rewritten arguments, '|' joined.
canon() {
    bash -c '. "$1/common-pure.bash"; . "$1/agent-bus-seats.bash"; shift
        ccy_teams_canonical_args "$@" | tr "\0" "|"' _ "$LIB_DIR" "$@"
}
check "--teams <list> becomes --teams <canonical>, the rest untouched" \
    "--token|t|--teams|a@x,b@y|--resume|" \
    "$(canon 3 4 a@x,b@y --token t --teams ' a@x , b@y' --resume)"
check "--teams=<list> becomes --teams <canonical>" \
    "--teams|a@x|-c|" "$(canon 1 1 a@x '--teams= a@x' -c)"
check "an argument after -- that reads --teams is left alone" \
    "--teams|a@x|--|--teams|z|" "$(canon 1 2 a@x --teams a@x -- --teams z)"

echo "=== restart and restore keep --teams; a plain launch stays plain ==="

reg() {
    bash -c '. "$1/common-pure.bash"; . "$1/session-registry.bash"; . "$1/ssh-handling.bash"
        . "$1/restart-request.bash"; shift; "$@"' _ "$LIB_DIR" "$@" | tr '\n\0' '||'
}
SID=0b4a8d4e-1c2f-4e5a-9b6c-7d8e9f0a1b2c
check "a restore replays --teams and its list" "--teams|a@x,b@y|--no-ssh|" \
    "$(reg ccy_registry_replay_args ccy --teams a@x,b@y --no-ssh 'first message')"
check "a restore replays --teams=<list>" "--teams=a@x|" "$(reg ccy_registry_replay_args ccy --teams=a@x)"
check "a plain launch's restore has no --teams" "--no-ssh|" "$(reg ccy_registry_replay_args ccy --no-ssh)"
check "a restart keeps --teams and its list" "--teams|a@x|--resume|$SID|" \
    "$(reg ccy_restart_relaunch_args "$SID" --teams a@x --token t)"
check "a restart keeps two teams together" "--teams|a@x,b@y|--resume|$SID|" \
    "$(reg ccy_restart_relaunch_args "$SID" --teams a@x,b@y --token t)"
check "a plain launch's restart has no --teams" "--resume|$SID|" \
    "$(reg ccy_restart_relaunch_args "$SID" --token t)"

echo "=== the re-attach offer keeps --teams (Task 4.6) ==="

# offer <want> [pick]: ccy_tmux_offer for project "app" with the tmux listing and the picker
# replaced. The sessions: ccy-app (seat 1@team-a), ccy-app-2 (2@team-a,qa@team-b),
# ccy-app-3 (no --teams), ccy-app-4 (no record), all detached in $PWD, and ccy-app-5 (1@team-b)
# open in another terminal. The registry records are real, written by ccy_registry_write.
# The picker prints its rows to picker.rows and answers [pick] (a session name), or Esc.
# Prints the decision and the status; stderr in offer.err.
offer_dir="$work/offer"
mkdir -p "$offer_dir/state"
cat >"$work/offer.bash" <<'RUN'
. "$LIB_DIR/common-pure.bash"
. "$LIB_DIR/session-registry.bash"
. "$LIB_DIR/tmux-session.bash"
export CCY_STATE_DIR="$OFFER_DIR/state"
ccy_registry_write ccy-app "$PWD" /l ccy yes --teams 1@team-a
ccy_registry_write ccy-app-2 "$PWD" /l ccy yes --no-ssh --teams 2@team-a,qa@team-b
ccy_registry_write ccy-app-3 "$PWD" /l ccy yes --no-ssh
ccy_registry_write ccy-app-5 "$PWD" /l ccy yes --teams=1@team-b
ccy_tmux_project_sessions() {
    printf '%s 0 %s\n' ccy-app "$PWD" ccy-app-2 "$PWD" ccy-app-3 "$PWD" ccy-app-4 "$PWD"
    printf '%s 1 %s\n' ccy-app-5 "$PWD"
}
ccy_tmux_pick() {
    cat >"$OFFER_DIR/picker.rows"
    printf '%s\n' "$2" >"$OFFER_DIR/picker.header"
    [ -n "$PICK" ] || return 1
    case "$PICK" in
    Start*) printf '%s\n' "$PICK" ;;
    *) printf '%s  detached\n' "$PICK" ;;
    esac
}
ccy_tmux_offer app "$1"
printf 'rc=%s' "$?"
RUN
offer() {
    rm -f "$offer_dir/picker.rows" "$offer_dir/picker.header" "$offer_dir/state/sessions/"*
    (cd "$offer_dir" && LIB_DIR="$LIB_DIR" OFFER_DIR="$offer_dir" PICK="${2:-}" \
        bash "$work/offer.bash" "$1" 2>"$work/offer.err")
}
offered() {
    if [ -f "$offer_dir/picker.rows" ]; then awk '!/^Start a new session here$/ {print $1}' "$offer_dir/picker.rows" | paste -sd' '; else echo none; fi
}

check "no --teams: every detached session is offered, as before" "attach ccy-app-3
rc=0" "$(offer "" ccy-app-3)"
check "  all four" "ccy-app ccy-app-2 ccy-app-3 ccy-app-4" "$(offered)"
check "  no seats column" "no" "$(has "seats " "$offer_dir/picker.rows")"
check "  starting a new session is a row of its own, not a key" "yes" "$(has "Start a new session here" "$offer_dir/picker.rows")"
check "choosing that row starts a new session" "create
rc=0" "$(offer "" "Start a new session here")"
check "--teams 2@team-a: only the session holding it" "attach ccy-app-2
rc=0" "$(offer 2@team-a ccy-app-2)"
check "  it alone is offered" "ccy-app-2" "$(offered)"
check "  with the seats it holds" "yes" "$(has "seats 2@team-a,qa@team-b" "$offer_dir/picker.rows")"
check "  the header says why these" "yes" "$(has "that hold a seat of 2@team-a" "$offer_dir/picker.header")"
check "a list sharing one seat with each of two sessions: both" "ccy-app ccy-app-2" \
    "$(offer 1@team-a,qa@team-b >/dev/null; offered)"
check "Esc in the filtered offer: quit" "quit
rc=0" "$(offer 1@team-a)"
check "seats no detached session holds: no offer, a new session" "create
rc=0" "$(offer 9@team-a)"
check "  the picker never opened" "none" "$(offered)"
check "  one line says why" "1" "$(grep -c "No detached session here holds 9@team-a" "$work/offer.err")"
check "a seat only a session open elsewhere holds: no offer, it is named" "create
rc=0" "$(offer 1@team-b)"
check "  as open in another terminal" "yes" "$(has "Open in other terminals: ccy-app-5" "$work/offer.err")"

teams_arg() { bash -c '. "$1/tmux-session.bash"; shift; ccy_tmux_teams_arg "$@"' _ "$LIB_DIR" "$@"; }
check "the launch's --teams is read from its arguments" "1@a" "$(teams_arg --no-ssh --teams 1@a -c)"
check "  and from --teams=" "1@a,2@b" "$(teams_arg --teams=1@a,2@b)"
check "  never after --" "" "$(teams_arg -- --teams 1@a)"
check "  none: nothing" "" "$(teams_arg --no-ssh)"

# The picker rows ccy_tmux_row prints: the state words are what the pickers test for, and
# the extra column is absent, not blank, when it is not given.
tmux_row() { HOME=/home/u bash -c '. "$1/tmux-session.bash"; shift; ccy_tmux_row "$@"' _ "$LIB_DIR" "$@"; }
squeeze() { tr -s ' ' <<<"$1"; }
check "a row is name, state, directory" "ccy-app detached ~/code/p" "$(squeeze "$(tmux_row ccy-app 0 /home/u/code/p)")"
check "  an extra column sits before the directory" "ccy-app detached seats 1@a ~/code/p" \
    "$(squeeze "$(tmux_row ccy-app 0 /home/u/code/p 'seats 1@a')")"
check "  an attached session says open elsewhere" "ccy-app open elsewhere ~/code/p" \
    "$(squeeze "$(tmux_row ccy-app 1 /home/u/code/p)")"

echo "=== the real launcher: refusals before anything runs ==="

repo="$work/repo"
home="$work/home"
stub_bin="$work/stub-bin"
mkdir -p "$repo" "$stub_bin"
ccy_test_limits "$home" || exit 1
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$repo" init -q
# The launcher laid out as play-claude-yolo.yml installs it: claude-yolo.bash with lib/ beside
# it. Run by its source path it refuses to be its own front (issue #478), so the front beside
# it here is a stand-in that refuses every question, as the bash's own refusal did.
installed="$work/installed"
mkdir -p "$installed"
cp -r "$LIB_DIR" "$installed/lib"
cp "$LAUNCHER" "$installed/claude-yolo.bash"
printf '#!/bin/bash\necho "front stand-in: $*" >&2\nexit 1\n' >"$installed/claude-yolo"
chmod 755 "$installed/claude-yolo"
# Seats already in the checkout: a plain launch must still call nothing.
mkdir -p "$repo/.claude/ccy/pingbus/seats/team-a/dev1"
# The engine and the SSH tools record every call and refuse it: none may be reached here.
for tool in podman ssh ssh-add; do
    printf '#!/usr/bin/env bash\nprintf "%s %%s\\n" "$*" >>"%s"\nexit 1\n' "$tool" "$work/tools.log" >"$stub_bin/$tool"
    chmod 755 "$stub_bin/$tool"
done

# The launcher runs as play-claude-yolo.yml installs it: the Go front, built here, as
# claude-yolo, this checkout's launcher beside it as claude-yolo.bash, and its lib/. Run by its
# source path, its sibling claude-yolo would be the launcher itself, which refuses to ask itself
# its first question (issue #478). The same front reads the saved launch choices below.
mkdir -p "$work/front" "$work/front-fails"
front_build=$(go -C "$REPO_ROOT/src-go" build -trimpath -buildvcs=false -o "$work/front/claude-yolo" ./cmd/claude-yolo 2>&1)
check "the Go front builds" "" "$front_build"
cp -r "$LIB_DIR" "$work/front/lib"
cp "$LAUNCHER" "$work/front/claude-yolo.bash"
INSTALLED_LAUNCHER="$work/front/claude-yolo.bash"
check "the installed launcher's sibling claude-yolo is the front, not itself" "no" \
    "$([ "$work/front/claude-yolo" -ef "$INSTALLED_LAUNCHER" ] && echo yes || echo no)"

RC=0
# run_ccy <with-bus|teams-only|no-bus> <args...>: the installed launcher in the throwaway
# repository, stderr in ccy.err, its exit code in RC (124 if it ran past the timeout, as a
# launch that asks itself would). teams-only has ccy-teams but no agent-bus.
run_ccy() {
    local path="$stub_bin:/usr/bin:/bin"
    [ "$1" = with-bus ] && path="$bus_bin:$path"
    [ "$1" = teams-only ] && path="$teams_only_bin:$path"
    shift
    : >"$FAKE_BUS_LOG"
    : >"$work/tools.log"
    RC=0
    (cd "$repo" && env HOME="$home" PATH="$path" CCY_CONTAINER_ENGINE=podman TERM=dumb XDG_RUNTIME_DIR="$work/run" \
        GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
        timeout -k 5 60 bash "$INSTALLED_LAUNCHER" "$@" </dev/null >"$work/ccy.out" 2>"$work/ccy.err") || RC=$?
}
nothing_ran() {
    if [ "$(bus_calls)" = none ] && ! grep -q '^podman run\|^ssh' "$work/tools.log"; then echo yes; else echo no; fi
}
no_session_tools() { if grep -q '^podman run\|^ssh' "$work/tools.log"; then echo no; else echo yes; fi; }

# A bare --teams is answered by ccy-teams choose-teams, on a terminal. With nobody to ask (here:
# headless, no terminal) the empty list is refused by agent-bus seat check (64), and ccy-teams
# is not asked.
for bare in "--headless --teams" "--teams --headless" "--teams= --headless" "--headless --teams --prompt go"; do
    # shellcheck disable=SC2086  # the words are the case
    run_ccy with-bus $bare
    check "bare '$bare', nobody to choose: 64" "64" "$RC"
    check "  it says why: choosing a team needs a terminal, name the team" "yes" "$(has 'needs a terminal: run it at a terminal, or name the team, --teams <team>' "$work/ccy.err")"
    check "  only the check ran, on the empty list, and no chooser" "seat check  --resolved" "$(bus_calls)"
done
FAKE_CHOOSE_TEAMS_RC=1 run_ccy with-bus --teams dev1@team-a --headless
check "an explicit --teams never asks ccy-teams" "no" "$(has 'choose-teams' "$FAKE_BUS_LOG")"
run_ccy with-bus --teams dev1@team-a --teams qa2@team-b --headless
check "--teams given twice: 64" "64" "$RC"
check "  it says one flag carries every seat" "yes" "$(has "once" "$work/ccy.err")"
check "  nothing ran" "yes" "$(nothing_ran)"
run_ccy with-bus --teams=dev1@team-a --teams qa2@team-b --headless
check "--teams= then --teams: 64" "64" "$RC"

FAKE_CHECK_RC=64 run_ccy with-bus --teams 'dev1@t,dev2@t' --headless
check "seat check's 64 is the launch's exit code" "64" "$RC"
check "  agent-bus was asked to check the list, nothing else" "seat check dev1@t,dev2@t --resolved" "$(bus_calls)"
check "  no SSH, engine or token work" "yes" "$(no_session_tools)"
FAKE_CHECK_RC=78 run_ccy with-bus --teams 'dev1@elsewhere' --headless
check "seat check's 78 (a team not running here) is the launch's exit code" "78" "$RC"
check "  no SSH, engine or token work" "yes" "$(no_session_tools)"

# Q67: --continue with seats is refused (by seat-resume, issue 417) before anything runs, naming
# the plain seated launch; the arguments are not rewritten.
for cont in "--continue" "-c" "-- --continue"; do
    read -ra cont_words <<<"$cont"
    run_ccy with-bus --headless --prompt go --teams dev1@team-a "${cont_words[@]}"
    check "--teams with '$cont': refused, 64" "64" "$RC"
    check "  it names the plain seated launch" "yes" "$(has '    ccy --teams dev1@team-a' "$work/ccy.err")"
    check "  no SSH, engine or token work" "yes" "$(no_session_tools)"
done

# What the shell hands ccy for an unquoted `--teams dev1@dev-team, qa2@other-team`.
run_ccy with-bus --headless --prompt go --teams dev1@dev-team, qa2@other-team
check "the unquoted-space form: refused, 64" "64" "$RC"
check "  its trailing comma is named" "yes" "$(has "empty item" "$work/ccy.err")"
check "  nothing reached claude or the engine" "yes" "$(no_session_tools)"

run_ccy teams-only --teams dev1@team-a --headless
check "agent-bus not installed, an agent-bus team: 78" "78" "$RC"
check "  it names play-agent-bus.yml" "yes" "$(has play-agent-bus.yml "$work/ccy.err")"
run_ccy teams-only --headless --teams 1@v2-team
check "agent-bus not installed, a teamchat team: the launch goes on to its next check" "1" "$RC"
check "  which is the one after the parsing" "yes" "$(has "--headless flag requires --prompt" "$work/ccy.err")"

# --headless with no --prompt is refused just after the parsing, so a launch that gets past
# the seat check stops there: proof it went on, with nothing else run.
run_ccy with-bus --headless --teams ' dev1@team-a , qa2@team-b'
check "an accepted list: the launch goes on to its next check" "1" "$RC"
check "  which is the one after the parsing" "yes" "$(has "--headless flag requires --prompt" "$work/ccy.err")"
check "  seat check got the list as given, and take was not called yet" \
    "seat check  dev1@team-a , qa2@team-b --resolved|ccy-teams internal seat-resume --relaunch= dev1@team-a,qa2@team-b --given= dev1@team-a , qa2@team-b" "$(bus_calls)"

# Plan 00265 R90: a team alone with nobody to ask still goes to the chooser, told so; it takes
# the seat this checkout worked in, and refuses (64) only a genuine choice.
run_ccy with-bus --headless --prompt go --teams team-a
check "a team alone with nobody to choose (headless): the chooser is told nobody is there, its seat checked" \
    "ccy-teams choose-teams --type=podman --attended=false team-a|seat check 2@team-a --resolved" \
    "$(bus_calls | cut -d'|' -f1-2)"
FAKE_CHOOSE_TEAMS_RC=64 run_ccy with-bus --headless --prompt go --teams team-a
check "  the chooser refusing a genuine choice is the launch's 64" "64" "$RC"
check "  no SSH, engine or token work" "yes" "$(no_session_tools)"

run_ccy with-bus --headless
check "a plain launch in a checkout with seats: goes on as before" "1" "$RC"
check "  no agent-bus call at all" "none" "$(bus_calls)"
run_ccy no-bus --headless
check "a plain launch needs no agent-bus installed" "yes" "$(has "--headless flag requires --prompt" "$work/ccy.err")"

echo "=== headless Quick Launch: the saved choices, never the prompt ==="

# The Quick Launch block and load_launch_config, cut out of the launcher.
awk '/^load_launch_config\(\) \{$/ {p=1} p {print} p && /^}$/ {exit}' "$LAUNCHER" >"$work/quick.bash"
awk '/^# Try to load previous launch configuration/ {p=1} /^# A headless launch never unlocks an SSH key/ {exit} p' \
    "$LAUNCHER" >>"$work/quick.bash"
check "the Quick Launch block was found" "yes" "$(has 'if load_launch_config; then' "$work/quick.bash")"
proj="$work/proj"
mkdir -p "$proj/.claude/ccy"
# The saved file is read by the Go front beside the launcher (--read-launch-config, F16): the
# real one, built above, in QUICK_FRONT_DIR (a case may point it at a stand-in).
export QUICK_FRONT_DIR="$work/front"
# A front that cannot read the file, as for a permissions or read error (which root, running
# this suite in ccy, cannot be given on a regular file).
printf '#!/bin/bash\necho "ccy: cannot read the saved launch configuration %s: permission denied" >&2\nexit 1\n' \
    "$proj/.claude/ccy/.last-launch.conf" >"$work/front-fails/claude-yolo"
chmod 755 "$work/front-fails/claude-yolo"

# quick <headless> <args-as-flags...>: run the block in proj; prints the resulting choices,
# whether a prompt was reached, and the exit code.
quick() {
    local headless="$1"
    shift
    (cd "$proj" && bash -c '
        print_error() { printf "ERROR: %s\n" "$*" >&2; }
        token_expiry_label() { :; }
        # The Quick Launch prompt answers QUICK_ANSWER as typed (empty is a bare Enter); with
        # QUICK_ANSWER unset it is end of input (Ctrl-D), so read fails and sets nothing.
        read() {
            if [ "$1" = -rp ]; then
                echo PROMPT >>"$PROMPT_LOG"
                [ -n "${QUICK_ANSWER+set}" ] || return 1
                printf -v "$3" "%s" "$QUICK_ANSWER"; return 0
            fi
            builtin read "$@"
        }
        ccy_launch_teams() { printf "%s\n" "$TEAMS_LIST" >"$TEAMS_LOG"; CCY_SEATS="$TEAMS_LIST"; }
        ccy_nobody_to_ask() { [ "${QUICK_NOBODY:-false}" = true ]; }
        ccy_launch_unattended() { [ "$HEADLESS_MODE" = true ] || ccy_nobody_to_ask || [ "$SESSION_RESTORE" = true ]; }
        ccy-teams() {
            if [ "$1" = describe-seats ]; then printf "%s%s%s\n" "$3" "${4:-none}" "${4:+ (worker)}"; return 0; fi
            printf "%s\n" "$*" >>"$TEAMS_REC"; return "${FAKE_RECORD_RC:-0}"
        }
        CONFIG_VERSION=2 CCY_VERSION=9.9.9 CCY_HASH=h TOKEN_DIR=/nonexistent CCY_PROMPT_QUICK_LAUNCH="?"
        SCRIPT_DIR="$QUICK_FRONT_DIR"
        HEADLESS_MODE="$1" SESSION_RESTORE="${QUICK_RESTORE:-false}" NO_SSH_MODE=false SSH_KEYS=() SPECIFIED_TOKEN=""
        SPECIFIED_NETWORK="" NO_NETWORK_MODE=false NETWORK_FROM_CONFIG=false
        TEAMS_GIVEN="${QUICK_TEAMS_GIVEN:-false}" TEAMS_LIST="${QUICK_TEAMS_LIST:-}" CCY_SEATS="" CCY_ORIG_ARGS=(--orig)
        CCY_SESSION_NAME="${QUICK_SESSION-ccy-proj-1}" NO_BUS_MODE="${QUICK_NO_BUS:-false}"
        [ "${2:-}" = --no-ssh ] && NO_SSH_MODE=true
        . "$LIB_DIR/launch-summary.bash"
        . "$0" >"$QUICK_OUT"
        printf "%s|%s" "$TEAMS_LIST" "${CCY_ORIG_ARGS[*]}" >"$TEAMS_END"
        printf "%s" "${quick_kept_team:-}" >"$TEAMS_KEPT"
        printf "%s" "$CCY_SEATS" >"$TEAMS_SEATS"
        printf "%s" "${CCY_NO_PROJECT_NETWORK:-false}" >"$QUICK_NO_PROJECT_NET"
        printf "token=%s keys=%s no_ssh=%s net=%s no_net=%s" "$SPECIFIED_TOKEN" "${SSH_KEYS[*]}" \
            "$NO_SSH_MODE" "$SPECIFIED_NETWORK" "$NO_NETWORK_MODE"' "$work/quick.bash" "$headless" "$@" \
        2>"$work/quick.err")
    printf ' rc=%s prompt=%s' "$?" "$(if [ -s "$PROMPT_LOG" ]; then echo yes; else echo no; fi)"
}
export LIB_DIR
export PROMPT_LOG="$work/prompt.log"
# What the block printed on stdout: a headless session's stdout is its output (StderrHygiene).
export QUICK_OUT="$work/quick.out"
export TEAMS_LOG="$work/teams-launched.log" TEAMS_END="$work/teams-end.txt" TEAMS_REC="$work/teams-recorded.log"
# The saved team a launch on no team (--no-bus, --opencode) left alone, to be written back.
export TEAMS_KEPT="$work/teams-kept.txt"
# The seats the launch goes on to take (CCY_SEATS, which ccy_seats_take is given) after the block.
export TEAMS_SEATS="$work/teams-seats.txt"
# Whether the launch goes on with no project network but the default one (CCY_NO_PROJECT_NETWORK).
export QUICK_NO_PROJECT_NET="$work/no-project-net.txt"
# recorded_after <quick args...>: what the launch put into its session's record (ccy-teams
# record-seats calls), or none.
recorded_after() {
    : >"$TEAMS_REC"
    quick "$@" >/dev/null
    if [ -s "$TEAMS_REC" ]; then paste -sd'|' "$TEAMS_REC"; else echo none; fi
}
# save_text <token> <keys> <network> [teams]: a format-2 file's text, as the launcher writes it.
save_text() {
    printf 'SAVED_CONFIG_VERSION=2\nSAVED_CCY_VERSION="9.9.9"\nSAVED_CCY_HASH="h"\nLAST_TOKEN="%s"\nLAST_SSH_KEYS="%s"\nLAST_NETWORK="%s"\nLAST_TEAMS="%s"\n' \
        "$1" "$2" "$3" "${4:-}"
}
# save <token> <keys> <network> [teams]: the file written through the front, as the launcher
# writes it, so it is the pinned content a launch nobody attends takes (Plan 00266 K5).
save() {
    : >"$PROMPT_LOG"
    save_text "$@" | "$work/front/claude-yolo" --write-launch-config "$proj" ||
        { echo "FATAL: the front did not save the launch choices" >&2; exit 1; }
}
# teams_after <quick output args...>: whether the team launch ran, for what list, and the
# arguments a restart would replay.
teams_after() {
    : >"$TEAMS_LOG"
    quick "$@" >/dev/null
    printf 'ran=%s end=%s' "$(tr -d '\n' <"$TEAMS_LOG")" "$(cat "$TEAMS_END")"
}

save personal /keys/id_a proj_net
check "headless with saved choices: taken, no prompt" \
    "token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false rc=0 prompt=no" "$(quick true)"
check "  the Quick Launch banner went to stderr, nothing to stdout" "yes" \
    "$(if [ ! -s "$QUICK_OUT" ]; then has "Headless launch: using the previous configuration" "$work/quick.err"; else
        echo no; fi)"
save personal /keys/id_a proj_net
check "interactive with saved choices: the prompt is still asked" "yes" \
    "$(grep -q 'prompt=yes' <<<"$(quick false)" && echo yes || echo no)"
save personal "" ""
# No saved network is what an interactive launch onto the default network saves too, so a
# headless replay of it joins the default network (podman), as that launch did, and skips the
# project-network detection and its offers. It is not --no-network: a session on pasta can join
# no network later (ccy --connect), and an interactive yes to the same record is not one either.
check "headless, saved with no key and no network: those are the choices, not a menu" \
    "token=personal keys= no_ssh=true net= no_net=false rc=0 prompt=no" "$(quick true)"
check "  no project network, but not --no-network: the default network, without detection" "true" "$(cat "$QUICK_NO_PROJECT_NET")"
save personal /keys/id_a ""
quick false >/dev/null
check "  interactive, the same record: detection as before" "false" "$(cat "$QUICK_NO_PROJECT_NET")"
save "" /keys/id_a ""
check "headless, saved with no token: refused, no prompt" "yes" \
    "$(grep -q 'rc=1 prompt=no' <<<"$(quick true)" && echo yes || echo no)"
rm -f "$proj/.claude/ccy/.last-launch.conf"
: >"$PROMPT_LOG"
check "headless with no saved choices: refused, no prompt" "yes" \
    "$(grep -q 'rc=1 prompt=no' <<<"$(quick true)" && echo yes || echo no)"
check "  it says how to launch instead" "yes" "$(has "--token" "$work/quick.err")"
: >"$PROMPT_LOG"
# The hazard: a container rewrote the saved choices (another key, its own network). A launch
# nobody attends refuses them, naming the file and the verb that approves it. An attended one
# shows them at a terminal and asks, default no, before the Quick Launch offer (Plan 00266
# review finding 8; the front's own tests drive that question); with no terminal on its stdin
# and stderr, as here, the front refuses them as for a launch nobody attends, and the launcher
# asks each choice instead of offering them.
# These are pin level max's cases (issue #524), Plan 00266 as built.
# The front tells the team's coordinator through ccy-teams on PATH: a stand-in records the tell.
mkdir -p "$work/tell-bin"
printf '#!/bin/bash\nprintf "%%s\\n" "$*" >>"%s"\n' "$work/tell.log" >"$work/tell-bin/ccy-teams"
chmod 755 "$work/tell-bin/ccy-teams"
save personal /keys/id_a proj_net
save_text personal /home/u/.ssh/id_other evil_net >"$proj/.claude/ccy/.last-launch.conf"
: >"$work/tell.log"
check "max, headless, choices ccy did not write: refused, no prompt" "yes" \
    "$(grep -q 'rc=1 prompt=no' <<<"$(CCY_PIN_LEVEL=max PATH="$work/tell-bin:$PATH" quick true)" && echo yes || echo no)"
check "  it names the file and the approve verb" "yes yes" \
    "$(has "$proj/.claude/ccy/.last-launch.conf" "$work/quick.err") $(has "ccy-teams approve last-launch $proj" "$work/quick.err")"
check "  and the refusal is told to the team's coordinator" "yes" "$(has "internal checkout-pin tell $proj ccy did not take" "$work/tell.log")"
: >"$PROMPT_LOG"
check "  interactive with no terminal to ask at: the choices are not taken" "no" \
    "$(grep -q 'id_other\|evil_net' <<<"$(CCY_PIN_LEVEL=max PATH="$work/tell-bin:$PATH" quick false)" && echo yes || echo no)"
check "  it names the approve verb, and asks each choice instead" "yes yes" \
    "$(has "ccy-teams approve last-launch $proj" "$work/quick.err") $(has "Reconfiguring" "$work/quick.err")"
: >"$PROMPT_LOG"
# The default level (relaxed): a restore nobody attends starts with the changed choices, warns
# on stderr and tells the team's coordinator.
save personal /keys/id_a proj_net
save_text personal /home/u/.ssh/id_other evil_net >"$proj/.claude/ccy/.last-launch.conf"
: >"$work/tell.log"
check "default level, a restore with changed choices: taken cleanly, no prompt" \
    "token=personal keys=/home/u/.ssh/id_other no_ssh=false net=evil_net no_net=false rc=0 prompt=no" \
    "$(CCY_PIN_LEVEL='' QUICK_RESTORE=true PATH="$work/tell-bin:$PATH" quick false)"
check "  warned of on stderr, and told to the team's coordinator" "yes yes" \
    "$(has "pin level relaxed" "$work/quick.err") $(has "internal checkout-pin tell $proj ccy applied" "$work/tell.log")"
: >"$PROMPT_LOG"
check "headless with a launch-choice flag: the block is not entered" \
    "token= keys= no_ssh=true net= no_net=false rc=0 prompt=no" "$(quick true --no-ssh)"

echo "=== Quick Launch summary: the loop around ccy-teams launch-summary (Go draws the screen) ==="

# summary_run <given> <replies...>: ccy_launch_summary with ccy-teams answering each call with the
# next reply (a file of TEAMS/ROLES/ASK lines), and the token and key questions stubbed. Prints
# the choices it leaves and the arguments of every call.
summary_run() {
    local given="$1" dir="$work/summary-replies" i=0 reply
    shift
    rm -rf "$dir" "$work/summary-calls"
    mkdir -p "$dir"
    for reply in "$@"; do i=$((i + 1)); printf '%b' "$reply" >"$dir/$i.txt"; done
    SUMMARY_DIR="$dir" SUMMARY_CALLS="$work/summary-calls" TEAMS_GIVEN="$given" bash -c '
        . "$LIB_DIR/launch-summary.bash"
        ccy-teams() { set -- "$SUMMARY_DIR"/*.txt "$@"; [ -e "$1" ] || return 9; echo "$*" >>"$SUMMARY_CALLS"; cat "$1"; rm -f "$1"; }
        select_token() { SELECTED_TOKEN=/t/new.2030-01-01.token; }
        discover_and_select_ssh_keys() { SSH_KEYS=(/keys/id_b); }
        NO_BUS_MODE=false TOKEN_DIR=/t LAST_TOKEN=old LAST_SSH_KEYS=/keys/id_a LAST_NETWORK=net
        quick_team=1@a quick_roles=a=worker
        ccy_launch_summary
        printf "token=%s keys=%s net=%s team=%s roles=%s" "$LAST_TOKEN" "$LAST_SSH_KEYS" "$LAST_NETWORK" "$quick_team" "$quick_roles"'
}
check "summary: accepting it keeps every default and takes its teams and roles" \
    "token=old keys=/keys/id_a net=net team=2@a roles=a=coordinator" \
    "$(summary_run false 'TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n')"
check "summary: a token line asks the token question and shows the summary again" \
    "token=new keys=/keys/id_a net=net team=2@a roles=a=coordinator" \
    "$(summary_run false 'TEAMS\t1@a\nROLES\ta=worker\nASK\ttoken\n' 'TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n')"
check "summary: a key line asks the key question and shows the summary again" \
    "token=old keys=/keys/id_b net=net team=1@a roles=a=worker" \
    "$(summary_run false 'TEAMS\t1@a\nROLES\ta=worker\nASK\tssh\n' 'TEAMS\t1@a\nROLES\ta=worker\nASK\tnone\n')"
check "summary: a network line clears the network, asked at its own step of the launch" \
    "token=old keys=/keys/id_a net= team=1@a roles=a=worker" \
    "$(summary_run false 'TEAMS\t1@a\nROLES\ta=worker\nASK\tnetwork\n')"
check "summary: with --teams given the teams are skipped and left as they were" \
    "token=old keys=/keys/id_a net=net team=1@a roles=a=worker" \
    "$(summary_run true 'TEAMS\t\nROLES\t\nASK\tnone\n')"
check "  and the call says so" "yes" "$(grep -q -- '--skip-teams' "$work/summary-calls" && echo yes || echo no)"
check "  the saved defaults are the call's arguments" "yes" \
    "$(grep -q -- '--type=podman --token=old --ssh=/keys/id_a --network=net --teams=1@a --roles=a=worker' "$work/summary-calls" && echo yes || echo no)"
check "summary: leaving it (nothing printed) ends the launch quietly" "rc=0" \
    "rc=$(summary_run false '' >/dev/null; echo $?)"

echo "=== Quick Launch summary: a token renewed or created there is made after the GitHub step ==="

# The hazard: making a token runs a container that needs the GitHub token, which the launch sets
# at its SSH/GitHub step, after Quick Launch. A renew (rN) or create (0) picked in the summary's
# token menu stopped on create_token's "internal script error". The real select_token and
# create_token run here before that step; only the screen and the usage check are stubbed.
tokens="$work/summary-tokens"
mkdir -p "$tokens"
: >"$tokens/fresh.$(date -d '12:00 365 days' +%Y-%m-%d).token"
: >"$tokens/stale.2000-01-01.token"
# summary_token_pick <menu answer> [GitHub step done]: the choices the summary leaves after that
# answer in its token menu; with the step done, the create_token call that answer makes.
summary_token_pick() {
    rm -rf "$work/summary-replies" && mkdir -p "$work/summary-replies"
    printf 'ASK\ttoken\n' >"$work/summary-replies/1.txt"
    printf 'ASK\tnone\n' >"$work/summary-replies/2.txt"
    printf '%s\n' "$1" | SUMMARY_DIR="$work/summary-replies" TOKENS="$tokens" GH_DONE="${2:-}" bash -c '
        . "$LIB_DIR/common-pure.bash" && . "$LIB_DIR/token-management.bash" && . "$LIB_DIR/launch-summary.bash"
        ccy-teams() { set -- "$SUMMARY_DIR"/*.txt; cat "$1"; rm -f "$1"; }
        ccy_token_usable() { :; }
        [ -z "$GH_DONE" ] || create_token() { echo "create_token $*" >&2; CREATED_TOKEN_FILE="$2/made.2099-01-01.token"; }
        CCY_GITHUB_STEP_DONE="$GH_DONE" GH_TOKEN="${GH_DONE:+gh-placeholder}" IMAGE_NAME=img TEAMS_GIVEN=true
        NO_BUS_MODE=false TOKEN_DIR="$TOKENS" LAST_TOKEN=fresh LAST_SSH_KEYS="" LAST_NETWORK="" quick_team="" quick_roles=""
        ccy_launch_summary >&2
        printf "token=%s request=%s" "$LAST_TOKEN" "${CCY_TOKEN_REQUEST:-}"' 2>"$work/summary-token.err"
}
check "summary, renew (r1) before the GitHub step: recorded for after it, no internal error" \
    "token=stale request=stale no" "$(summary_token_pick r1) $(has "internal script error" "$work/summary-token.err")"
check "summary, create (0) before the GitHub step: recorded for after it, no internal error" \
    "token=new token request=+new no" "$(summary_token_pick 0) $(has "internal script error" "$work/summary-token.err")"
check "summary, a valid token picked after a renew: the request is dropped" \
    "token=fresh request=" "$(summary_token_pick r1 >/dev/null; summary_token_pick 1)"
check "token menu after the GitHub step: a renew makes the token at once" \
    "token=made request= yes" \
    "$(summary_token_pick r1 true) $(has "create_token $tokens gh-placeholder img ccy stale" "$work/summary-token.err")"

# The launcher's half: after the GitHub step it makes the recorded token and launches with it.
awk '/^# A token renew or create chosen before the GitHub step/ {p=1} p {print} p && /^fi$/ {exit}' \
    "$LAUNCHER" >"$work/token-request.bash"
check "the launcher's deferred token step was found" "yes" "$(has 'CCY_TOKEN_REQUEST' "$work/token-request.bash")"
# token_request_run <request> <file create_token makes, or empty>: the token the launch goes on
# with, and the create_token call.
token_request_run() {
    REQ="$1" MADE="$2" bash -c '
        create_token() { echo "create_token $*" >&2; CREATED_TOKEN_FILE="$MADE"; }
        post_create_token_exit() { echo "post_create_token_exit"; exit 1; }
        CCY_TOKEN_REQUEST="$REQ" TOKEN_DIR=/t GH_TOKEN=gh IMAGE_NAME=img SPECIFIED_TOKEN=stale
        . "$0"
        echo "launch with $SPECIFIED_TOKEN"' "$work/token-request.bash" 2>&1 | paste -sd'|'
}
check "  a renew recorded at Quick Launch is made, and the launch goes on with the new token" \
    "create_token /t gh img ccy stale|launch with /t/stale.2099-01-01.token" "$(token_request_run stale /t/stale.2099-01-01.token)"
check "  a create recorded at Quick Launch asks the new token's name" \
    "create_token /t gh img ccy |launch with /t/new.2099-01-01.token" "$(token_request_run +new /t/new.2099-01-01.token)"
check "  a create cancelled there ends the launch the way the menus do" \
    "create_token /t gh img ccy stale|post_create_token_exit" "$(token_request_run stale "")"
check "  with nothing recorded nothing is made" "launch with stale" "$(token_request_run "" "")"
check "the GitHub step is marked done right after it, and the deferred step comes after that" "yes" \
    "$(awk '/^build_ssh_mounts_and_validate / {b=NR} /^: "\$\{CCY_GITHUB_STEP_DONE:=true\}"$/ {d=NR} /^# A token renew or create chosen before the GitHub step/ {r=NR} END {print (b && d > b && d <= b + 2 && r > d) ? "yes" : "no"}' "$LAUNCHER")"
check "  and a value from the caller's environment is dropped first" "yes" \
    "$(has 'unset CCY_GITHUB_STEP_DONE CCY_TOKEN_REQUEST' "$LAUNCHER")"

echo "=== Quick Launch remembers the team ==="

# Plan 00161 M2.9: a plain launch is on no team. Only --teams, or a person answering the
# Quick Launch offer that shows the team, may put a session in one; nobody answers a headless
# launch, a launch with no terminal or a restore, so their saved seats are never taken.
save personal /keys/id_a proj_net dev1@team-a
check "headless, a saved team: not launched into, a restart would replay none (M2.9)" \
    "ran= end=|--orig" "$(teams_after true)"
check "  the rest of the saved choices are still taken" "yes" \
    "$(save personal /keys/id_a proj_net dev1@team-a; grep -q 'token=personal keys=/keys/id_a' <<<"$(quick true)" && echo yes || echo no)"
check "  it says the saved team is not taken" "yes" "$(has "not its team" "$work/quick.err")"
check "  and it records nothing" "none" "$(save personal /keys/id_a proj_net dev1@team-a; recorded_after true)"
save personal /keys/id_a proj_net dev1@team-a
check "no terminal to ask on, a saved team: not launched into" \
    "ran= end=|--orig" "$(QUICK_NOBODY=true teams_after false)"
check "  it says the saved team is not taken" "yes" "$(has "not its team" "$work/quick.err")"
save personal /keys/id_a proj_net dev1@team-a
check "  the summary says no team, never the saved one's seat and role" "yes no" \
    "$(has "Team:    none" "$work/quick.err") $(has "(worker)" "$work/quick.err")"
save personal /keys/id_a proj_net dev1@team-a
check "interactive: the summary shows the team, its seat and its role" "yes" \
    "$(QUICK_ANSWER=y quick false >/dev/null; has "Team:    dev1@team-a (worker)" "$work/quick.err")"
save personal /keys/id_a proj_net dev1@team-a,qa2@team-b
check "  several seats are kept together" "ran=dev1@team-a,qa2@team-b end=dev1@team-a,qa2@team-b|--orig --teams dev1@team-a,qa2@team-b" \
    "$(QUICK_ANSWER=y teams_after false)"
save personal /keys/id_a proj_net dev1@team-a
check "interactive, y typed: the team comes with it" \
    "ran=dev1@team-a end=dev1@team-a|--orig --teams dev1@team-a" "$(QUICK_ANSWER=y teams_after false)"
# Plan 00177 Task 11.2: a plain ccy whose Quick Launch takes the saved seats leaves them in
# CCY_SEATS in the launcher's own shell, which the one ccy_seats_take below is given, so the
# launch block is printed as for --teams.
save personal /keys/id_a proj_net dev1@team-a
check "  the seats are the launch's own to take (CCY_SEATS)" "dev1@team-a" \
    "$(QUICK_ANSWER=y quick false >/dev/null; cat "$TEAMS_SEATS")"
save personal /keys/id_a proj_net dev1@team-a
check "interactive, a bare Enter (the default yes): the team comes with it" \
    "ran=dev1@team-a end=dev1@team-a|--orig --teams dev1@team-a" "$(QUICK_ANSWER='' teams_after false)"
save personal /keys/id_a proj_net dev1@team-a
check "interactive, n typed: no team, and no saved choice is taken" \
    "ran= end=|--orig token= keys=" \
    "$(QUICK_ANSWER=n teams_after false) $(save personal /keys/id_a proj_net dev1@team-a; QUICK_ANSWER=n quick false | grep -o 'token=[^ ]* keys=[^ ]*')"
save personal /keys/id_a proj_net dev1@team-a
check "interactive, end of input (Ctrl-D) is not a yes: no team" \
    "ran= end=|--orig" "$(teams_after false)"
check "  it says the saved team is not taken" "yes" "$(has "not its team" "$work/quick.err")"
check "  and it records nothing" "none" "$(save personal /keys/id_a proj_net dev1@team-a; recorded_after false)"
save personal /keys/id_a proj_net dev1@team-a
check "a session restore never takes the saved team: it is in a team only if its own record says so" \
    "ran= end=|--orig" "$(QUICK_RESTORE=true teams_after false)"
check "  and it records nothing" "none" "$(QUICK_RESTORE=true recorded_after false)"
# Plan 00215: a launch on no team (--no-bus, or --opencode, which sets it) is asked as usual, takes
# the saved choices on a yes, but not the team, which it keeps to write back for the next launch.
for answer in y n; do
    save personal /keys/id_a proj_net dev1@team-a
    check "no bus kit, $answer typed: no team is launched into" "ran= end=|--orig" \
        "$(QUICK_NO_BUS=true QUICK_ANSWER=$answer teams_after false)"
    check "  the saved team is kept to write back" "dev1@team-a" "$(cat "$TEAMS_KEPT")"
    check "  no Team line offers it" "no" "$(has "Team:    dev1@team-a" "$work/quick.err")"
    check "  and it records nothing" "none" \
        "$(save personal /keys/id_a proj_net dev1@team-a; QUICK_NO_BUS=true QUICK_ANSWER=$answer recorded_after false)"
done
save personal /keys/id_a proj_net dev1@team-a
check "no bus kit, y typed: the other saved choices are taken" "token=personal keys=/keys/id_a" \
    "$(QUICK_NO_BUS=true QUICK_ANSWER=y quick false | grep -o 'token=[^ ]* keys=[^ ]*')"
save personal /keys/id_a proj_net dev1@team-a
check "a launch with the bus keeps nothing aside" "" "$(QUICK_ANSWER=y quick false >/dev/null; cat "$TEAMS_KEPT")"
save personal /keys/id_a proj_net dev1@team-a
check "a quick-launched team goes into the session's own record, as an explicit --teams does" \
    "record-seats ccy-proj-1 dev1@team-a" "$(QUICK_ANSWER=y recorded_after false)"
save personal /keys/id_a proj_net dev1@team-a,qa2@team-b
check "  two quick-launched teams go into the record together" \
    "record-seats ccy-proj-1 dev1@team-a,qa2@team-b" "$(QUICK_ANSWER=y recorded_after false)"
save personal /keys/id_a proj_net dev1@team-a
check "  a launch that is no session of its own (run from inside another session's pane) records nothing" \
    "none" "$(QUICK_SESSION="" QUICK_ANSWER=y recorded_after false)"
save personal /keys/id_a proj_net dev1@team-a
check "  a record that cannot be written stops the launch" "yes" \
    "$(grep -q 'rc=1 prompt=' <<<"$(FAKE_RECORD_RC=1 QUICK_ANSWER=y quick false)" && echo yes || echo no)"
save personal /keys/id_a proj_net dev1@team-a
check "an explicit --teams records nothing here (the launch's arguments carry it)" "none" \
    "$(QUICK_TEAMS_GIVEN=true QUICK_TEAMS_LIST=other-team QUICK_ANSWER=y recorded_after false)"
save personal /keys/id_a proj_net ""
check "a launch with no saved team records nothing" "none" "$(QUICK_ANSWER=y recorded_after false)"
save personal /keys/id_a proj_net dev1@team-a
save personal /keys/id_a proj_net ""
check "saved with no team: none is launched into" "ran= end=|--orig" "$(teams_after true)"
check "  the summary says none" "yes" "$(has "Team:    none" "$work/quick.err")"
save personal /keys/id_a proj_net dev1@team-a
check "an explicit --teams overrides the saved team" "ran= end=other-team|--orig" \
    "$(QUICK_TEAMS_GIVEN=true QUICK_TEAMS_LIST=other-team teams_after true)"
check "  the summary shows the team given, not the saved one" "yes" "$(has "Team:    other-team" "$work/quick.err")"
check "  the saved one is not shown" "no" "$(has "dev1@team-a" "$work/quick.err")"
save personal /keys/id_a proj_net dev1@team-a
check "only --teams given: the Quick Launch offer still runs (token, keys and network from the file)" \
    "token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false rc=0 prompt=no" \
    "$(QUICK_TEAMS_GIVEN=true QUICK_TEAMS_LIST=other-team quick true)"
# Or, for a launch on no team (--no-bus, --opencode) that left a saved one alone, that one.
check "the launcher saves the team it launched into" "1" \
    "$(grep -c -F "LAST_TEAMS=\"\${CCY_SEATS:-\${quick_kept_team:-}}\"" "$LAUNCHER")"

echo "=== a token mode makes a token and nothing else: no Quick Launch, team, bus or seat ==="
# lts-agentic-ccy#110: --update-token NAME and --create-token with no launch flag went through
# Quick Launch, which described the saved team's seats (probing its bus) and, on yes, took them.
# The real launcher, in a checkout with saved choices and a saved team. It goes on to the SSH
# and GitHub step, which the refusing ssh stub ends; nothing of a session may run before it.
save_text personal /keys/id_a proj_net dev1@team-a | "$work/front/claude-yolo" --write-launch-config "$repo" ||
    { echo "FATAL: the front did not save the launch choices" >&2; exit 1; }
for token_mode in "--update-token=work" "--update-token work" "--create-token"; do
    read -ra token_words <<<"$token_mode"
    run_ccy with-bus "${token_words[@]}"
    check "'ccy $token_mode': no Quick Launch summary" "no" "$(has "Quick Launch Available" "$work/ccy.err")"
    # The engine's own probes (podman info) log here too; every other line is a team step.
    check "  no team, bus or seat step" "" "$(grep -v '^podman ' "$FAKE_BUS_LOG")"
    check "  the saved choices are not taken" "no" "$(has "/keys/id_a" "$work/ccy.err")"
done
run_ccy with-bus --update-token=work
check "a renewal says so on its first line" "Renewing token work" "$(grep -m1 -o 'Renewing token work' "$work/ccy.err")"
run_ccy with-bus --create-token
check "a creation says so on its first line" "Creating a token" "$(grep -m1 -o 'Creating a token' "$work/ccy.err")"
first_line=$(grep -m1 . "$work/ccy.err")
check "  and it is the first thing said" "yes" "$(grep -qF 'Creating a token' <<<"$first_line" && echo yes || echo no)"
for token_mode in "--update-token=work" "--create-token"; do
    run_ccy with-bus "$token_mode" --teams dev1@team-a
    check "'ccy $token_mode --teams': refused, 64" "64" "$RC"
    check "  it says a token mode starts no session to join a team with" "yes" "$(has "start no session" "$work/ccy.err")"
    check "  nothing ran: no bus, SSH or engine" "yes" "$(nothing_ran)"
done
run_ccy with-bus --update-token=work --create-token
check "--update-token with --create-token: refused, 64" "64" "$RC"
check "  nothing ran" "yes" "$(nothing_ran)"
run_ccy with-bus --update-token
check "--update-token with no name: refused, 1, before anything runs" "1 yes" "$RC $(nothing_ran)"
rm -f "$repo/.claude/ccy/.last-launch.conf"

echo "=== Quick Launch across ccy versions: kept while the file's format is unchanged ==="

conf="$proj/.claude/ccy/.last-launch.conf"
# save_as <format line, or ""> <ccy version> <hash> [key line to leave out]: a saved file as
# another ccy wrote it. The harness's own ccy is 9.9.9, hash h, format 2.
save_as() {
    : >"$PROMPT_LOG"
    {
        [ -z "$1" ] || printf '%s\n' "$1"
        printf 'SAVED_CCY_VERSION="%s"\nSAVED_CCY_HASH="%s"\n' "$2" "$3"
        printf '%s\n' 'LAST_TOKEN="personal"' 'LAST_SSH_KEYS="/keys/id_a"' 'LAST_NETWORK="proj_net"' 'LAST_TEAMS=""'
    } | grep -v "^${4:-NOTHING}=" | "$work/front/claude-yolo" --write-launch-config "$proj" ||
        { echo "FATAL: the front did not save the launch choices" >&2; exit 1; }
}
kept_choices="token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false rc=0 prompt=no"
refused="rc=1 prompt=no"
file_left() { if [ -f "$conf" ]; then echo kept; else echo removed; fi; }

save_as SAVED_CONFIG_VERSION=2 3.80.0 old
check "another ccy version, same format: the saved choices are taken headless" "$kept_choices" "$(quick true)"
check "  the file is kept" "kept" "$(file_left)"
check "  no version-change discard is announced" "no" "$(has "version changed" "$work/quick.err")"
save_as SAVED_CONFIG_VERSION=2 3.80.0 old
check "another ccy version, same format: interactive still offers them" "yes" \
    "$(grep -q 'prompt=yes' <<<"$(quick false)" && echo yes || echo no)"
save_as SAVED_CONFIG_VERSION=2 9.9.9 other-hash
check "same version, another hash (an unbumped change): warned, choices kept" "$kept_choices" "$(quick true)"
check "  the warning names the developer error" "yes" "$(has "without version bump" "$work/quick.err")"

save_as SAVED_CONFIG_VERSION=3 9.9.9 h
check "another format: not taken, so headless is refused" "$refused" "$(quick true | grep -o 'rc=.*')"
check "  the file is kept, for this launch's own save to replace" "kept" "$(file_left)"
check "  the discard names the format" "yes" "$(has "format" "$work/quick.err")"
save_as "" 3.80.0 old
check "no format line: not taken" "$refused kept" "$(quick true | grep -o 'rc=.*') $(file_left)"
save_as SAVED_CONFIG_VERSION=2 3.80.0 old LAST_NETWORK
check "a format-2 file missing a key: not taken" "$refused kept" "$(quick true | grep -o 'rc=.*') $(file_left)"
check "  it names the missing key" "yes" "$(has "LAST_NETWORK" "$work/quick.err")"
save_as SAVED_CONFIG_VERSION=2 3.80.0 old LAST_TEAMS
check "a format-2 file without LAST_TEAMS: not taken" "$refused kept" "$(quick true | grep -o 'rc=.*') $(file_left)"
check "  it names the missing key" "yes" "$(has "LAST_TEAMS" "$work/quick.err")"
save_as SAVED_CONFIG_VERSION=2 3.80.0 old LAST_TOKEN
check "a missing key is not filled from the environment" "$refused kept" \
    "$(LAST_TOKEN=leaked quick true | grep -o 'rc=.*') $(file_left)"

echo "=== a saved file that does not read is kept, never deleted on a guess ==="

save_as SAVED_CONFIG_VERSION=2 9.9.9 h
check "a file the front cannot read: headless is refused, the file is kept" "$refused kept" \
    "$(QUICK_FRONT_DIR="$work/front-fails" quick true | grep -o 'rc=.*') $(file_left)"
check "  the front's cause is shown" "yes" "$(has "permission denied" "$work/quick.err")"
check "  and it says the file is kept" "yes" "$(has "it is kept" "$work/quick.err")"
save_as SAVED_CONFIG_VERSION=2 9.9.9 h
check "  interactive: the prompts are asked again, the file is kept" "yes kept" \
    "$(QUICK_FRONT_DIR="$work/front-fails" quick false >/dev/null; has "Reconfiguring" "$work/quick.err") $(file_left)"
save_as SAVED_CONFIG_VERSION=2 9.9.9 h
printf '%s\n' "LAST_LAUNCH_DATE=\$(touch pwned)" >>"$conf"
cp "$conf" "$work/malformed.conf"
check "a malformed line (once sourced, run): refused, the file kept as it was" "$refused kept same" \
    "$(quick true | grep -o 'rc=.*') $(file_left) $(cmp -s "$conf" "$work/malformed.conf" && echo same || echo changed)"
check "  the line is named, with the path" "yes yes" \
    "$(has "line 8" "$work/quick.err") $(has ".last-launch.conf" "$work/quick.err")"
check "  and nothing in it ran" "no" "$(if [ -e "$proj/pwned" ]; then echo yes; else echo no; fi)"

echo "=== headless: a key that needs a passphrase is refused before launch ==="

awk '/^# A headless launch never unlocks an SSH key/ {p=1} p {print} p && /^fi$/ {exit}' "$LAUNCHER" >"$work/keys.bash"
check "the headless key check was found" "yes" "$(has 'HEADLESS_MODE' "$work/keys.bash")"
ssh-keygen -q -t ed25519 -N '' -C t -f "$work/open_key"
ssh-keygen -q -t ed25519 -N 'example-passphrase' -C t -f "$work/locked_key"
# keys <headless> <keys...>: the check's exit code.
keys() {
    bash -c '. "$1/common-pure.bash"; . "$1/ssh-handling.bash"; . "$1/restart-request.bash"
        HEADLESS_MODE="$2"; RESTORE_SSH_PASSPHRASE_FILE=""; shift 3; SSH_KEYS=("$@")
        . "$0"; echo ok' "$work/keys.bash" "$LIB_DIR" "$1" _ "${@:2}" 2>"$work/keys.err"
    printf 'rc=%s' "$?"
}
check "headless, a key with no passphrase: accepted" "ok
rc=0" "$(keys true "$work/open_key")"
check "headless, a key that needs a passphrase: refused" "rc=1" "$(keys true "$work/locked_key")"
check "  it names ssh-add" "yes" "$(has "ssh-add" "$work/keys.err")"
check "interactive, the same key: not this check's business" "ok
rc=0" "$(keys false "$work/locked_key")"

echo "=== the launcher's wiring ==="

for bus_lib in agent-bus-seats agent-bus-membership; do
    check "$bus_lib is in CCY_LIBS" "1" "$(grep -c -E "^CCY_LIBS=\\(.* $bus_lib( |\\))" "$LAUNCHER")"
    check "the launcher sources $bus_lib" "1" "$(grep -c -F "source \"\$SCRIPT_DIR/lib/$bus_lib.bash\"" "$LAUNCHER")"
    check "the play installs $bus_lib (the pin's ccy_libs names it)" "1" \
        "$(awk '/^ccy_libs:/ { in_list = 1; next } in_list && /^  - / { print $2; next } in_list { exit }' "$RELEASE_PIN" |
            grep -c -x -F "$bus_lib.bash")"
done
# The play installs the pin's ccy_libs from the pinned ccy release's tree (Plan 00270 Task 4.3).
check "the play installs every lib the pin's ccy_libs names" "1" \
    "$(grep -c -x -F '  loop: "{{ ccy_release_libs }}"' "$PLAY")"
check "--help documents --no-bus" "1" "$(grep -c -E '^  --no-bus ' "$LAUNCHER")"
check "the did-you-mean list knows --no-bus" "yes" \
    "$(grep -q -- '--no-bus' <<<"$(awk '/^            ccy_flags=\(/,/^            \)/' "$LAUNCHER")" && echo yes || echo no)"
check "the take call passes --no-bus and the container name" "1" \
    "$(grep -c -F "\"\$NO_BUS_MODE\" \"\$CONTAINER_NAME\" || exit \$?" "$LAUNCHER")"
check "--help documents --teams" "1" "$(grep -c -E '^  --teams ' "$LAUNCHER")"
check "the did-you-mean list knows --teams" "yes" \
    "$(grep -q -- '--teams' <<<"$(awk '/^            ccy_flags=\(/,/^            \)/' "$LAUNCHER")" && echo yes || echo no)"
check "the run line carries the seat arguments" "1" "$(grep -c -F "\"\${CCY_SEAT_RUN_ARGS[@]}\"" "$LAUNCHER")"
take_call="ccy_seats_take \"\$CCY_SEATS\""
take_line=$(grep -n -F "$take_call" "$LAUNCHER" | cut -d: -f1)
run_line=$(grep -n -F "CLAUDE_CODE_OAUTH_TOKEN=\"\$CLAUDE_OAUTH_TOKEN\" GH_TOKEN=\"\$GH_TOKEN\" ccy_agent_container run \$DOCKER_FLAGS --rm" "$LAUNCHER" | cut -d: -f1)
check "seat take is called once" "1" "$(grep -c -F "$take_call" "$LAUNCHER")"
check "seat take runs just before the container starts" "yes" \
    "$([ -n "$take_line" ] && [ -n "$run_line" ] && [ "$take_line" -lt "$run_line" ] \
        && [ "$((run_line - take_line))" -lt 6 ] && echo yes || echo no)"
rewrite_line=$(grep -n -F 'ccy_teams_canonical_args' "$LAUNCHER" | cut -d: -f1)
insulate_line=$(grep -n -F "ccy_token_handoff_insulate \"\$PROJECT_NAME\"" "$LAUNCHER" | cut -d: -f1)
check "the canonical list replaces the given one before tmux records the session" "yes" \
    "$([ -n "$rewrite_line" ] && [ -n "$insulate_line" ] && [ "$rewrite_line" -lt "$insulate_line" ] \
        && echo yes || echo no)"
choose_call="ccy-teams choose-teams --type=podman \"--attended=\$attended\" \"\$TEAMS_LIST\""
choose_line=$(grep -n -F "$choose_call" "$LAUNCHER" | cut -d: -f1)
check "the chooser runs once, before the rewrite (so the chosen seat is what is replayed)" "yes" \
    "$([ "$(grep -c -F "$choose_call" "$LAUNCHER")" = 1 ] && [ -n "$rewrite_line" ] \
        && [ "$choose_line" -lt "$rewrite_line" ] && echo yes || echo no)"
check "the launcher keeps no chooser logic of its own: no for-checkout, no resolve loop" "0" \
    "$(cat "$LAUNCHER" "$LIB_DIR/agent-bus-seats.bash" | grep -c -E 'for-checkout|ccy_seats_resolve|choose-seat')"
# The chooser is asked, attended, for a bare --teams and for a team named alone, never for a
# list that already names every seat (so a saved Quick Launch list needs no ccy-teams). With
# nobody to ask it is still asked for a team alone, told so, and takes a clear seat (Plan
# 00265 R90); a bare --teams then goes to the seat check, which refuses it.
needs_chooser() {
    local TEAMS_LIST="$1" attended="${2:-true}" cond
    cond=$(grep -F 'TEAMS_LIST" =~ ,[^@,]+' "$LAUNCHER")
    [ -n "$cond" ] || { echo missing; return; }
    : "$TEAMS_LIST" "$attended" # read by the condition eval'd below
    eval "$cond"$'\n echo yes\n else echo no\n fi'
}
check "a bare --teams asks the chooser" "yes" "$(needs_chooser '')"
check "a team alone asks it" "yes" "$(needs_chooser 'team-a')"
check "  and so does a team alone among seats" "yes" "$(needs_chooser '1@team-a, team-b')"
check "a list naming every seat does not" "no" "$(needs_chooser '1@team-a,qa2@team-b')"
check "with nobody to ask a team alone still asks it" "yes" "$(needs_chooser 'team-a' false)"
check "  but a bare --teams does not" "no" "$(needs_chooser '' false)"
check "a restore, a restart, headless and no terminal count as nobody to choose" "yes" \
    "$(grep -qF '|| attended=true' <<<"$(grep -A2 '^    ccy_nobody_to_ask || \[ ! -t 2 \]' "$LAUNCHER" | tr '\n' ' ' | grep -F 'ccy_nobody_to_ask' \
        | grep -F 'CCY_SESSION_RESTORE' | grep -F 'CCY_RESTART_RELAUNCH_SESSION')" && echo yes || echo no)"
check "Quick Launch's summary names each seat with its role, through ccy-teams" "1" \
    "$(grep -c -F 'ccy-teams describe-seats' "$LAUNCHER")"
check "the flag and the Quick Launch team go through the one function (definition and two calls)" "3" \
    "$(grep -c -E '^ *ccy_launch_teams' "$LAUNCHER")"
# Plan 00177 Task 11.2: every launch route that takes a seat (--teams, the Quick Launch's saved
# seats, a restart or restore replaying --teams) ends in CCY_SEATS, set only by
# ccy_launch_teams, and the one take after them all is given it, so each prints the block.
check "CCY_SEATS is set in two places only: cleared, then by ccy_launch_teams's check" "2" \
    "$(grep -c -E '^ *CCY_SEATS=' "$LAUNCHER")"
check "  the seats are taken once, with CCY_SEATS, after the Quick Launch's ccy_launch_teams" "1 yes" \
    "$(grep -c -E '^ccy_seats_take "[$]CCY_SEATS" ' "$LAUNCHER") $(awk '/^ +ccy_launch_teams$/ {q=NR} /^ccy_seats_take "[$]CCY_SEATS" / {t=NR} END {print (q && t > q) ? "yes" : "no"}' "$LAUNCHER")"
check "the launcher's cleanup ignores SIGHUP and SIGINT first, tells what ended without a goodbye last, then puts them back (Plan 00194)" \
    "    trap '' HUP INT|    ccy_bus_disconnected|    trap - HUP INT" \
    "$(awk '/^cleanup\(\) \{$/ {p=1; next} p && /^\}$/ {exit} p && NF && !/^ *#/ {if (!first) first=$0; prev=last; last=$0} END {print first "|" prev "|" last}' "$LAUNCHER")"
check "  cleanup runs at every exit, and before a restart's exec" "2" \
    "$(grep -c -E '^trap cleanup EXIT$|^    cleanup$' "$LAUNCHER")"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
