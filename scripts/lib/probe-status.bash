# shellcheck shell=bash
# probe-status.bash — run a probe, take its 0 as yes and its one "no" code as no, and stop on
# anything else (issue #719). It sends no signal and reads nothing under /proc, so it loads
# where $$ is not the script's own shell, as in run.bash's `(source <(curl ...))` install.
#
#   probe_yes NO_CODE COMMAND [ARG...]
#
# The probe's 0 returns 0 (yes); its NO_CODE (grep's 1; 1 to 3 digits) returns 1 (no). Any
# other status writes the command and its status to stderr and runs `exit` with that status,
# so it stops inside if, || and && and without errexit too. A status above 128 may be a real
# exit code (ssh and rsync use 255), so the message names a signal only as a maybe:
# "status 130 (signal INT if it was killed)". The probe's own stdout and stderr pass through.
# The message quotes the whole command: never pass a token or password as an argument.
#
# Where the stop lands. `exit` ends the shell or subshell that called probe_yes, no further:
# - called in a script, or in run.bash's main(), whose body runs in its own ( ) subshell, it
#   ends the run and nothing reaches the user's interactive shell;
# - called inside $( ) or ( ), it ends only that subshell: `if x=$(probe_yes ...)` reads the
#   stop as "no" and goes on. Call it at the level that must stop, never in a substitution;
# - a bare source into an interactive shell is refused at load, since a failed probe there
#   would close the terminal; a ( ) subshell of that shell loads.
#
# Sourcing: a missing file, a failed load, a load cut short or an older checkout's file must
# stop, never let a later `if probe_yes` read 127 as "no". The last line sets a sentinel, so
# test it, not a function:
#   { source "<checkout>/scripts/lib/probe-status.bash" && [[ ${_PROBE_STATUS_LOADED:-} == 1 ]]; } ||
#     { echo "scripts/lib/probe-status.bash is missing from this checkout or did not load: a checkout pinned (RUN_BASH_GIT_REF) to a commit from before the lib, or a damaged copy" >&2; exit 1; }

[[ $- == *i* && ${BASH_SUBSHELL} -eq 0 ]] && { echo "probe-status.bash: not for an interactive shell" >&2; return 1; }

_probe_status_stop() {
    printf '%s\n' "$2" >&2
    exit "$1"
}

probe_yes() {
    local no=${1:-} rc=0 why=""
    [[ $no =~ ^[1-9][0-9]{0,2}$ && $# -ge 2 ]] || _probe_status_stop 2 "probe_yes: usage: probe_yes NO_CODE COMMAND [ARG...], NO_CODE a non-zero status of 1 to 3 digits"
    shift
    "$@" || rc=$?
    ((rc == 0)) && return 0
    ((rc == no)) && return 1
    if ((rc > 128)) && why=$(kill -l "$rc" 2>/dev/null); then
        why=" (signal $why if it was killed)"
    fi
    _probe_status_stop "$rc" "probe_yes: ${*@Q} failed with status ${rc}${why}"
}

_PROBE_STATUS_LOADED=1
