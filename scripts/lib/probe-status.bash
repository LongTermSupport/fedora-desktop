# shellcheck shell=bash
# probe-status.bash — run a probe, take its 0 as yes and its one "no" code as no, and stop on
# anything else (issue #719). It sends no signal and reads nothing under /proc, so it loads
# where $$ is not the script's own shell, as in run.bash's `(source <(curl ...))` install.
#
#   probe_yes NO_CODE COMMAND [ARG...]
#
# The probe's 0 returns 0 (yes); its NO_CODE (grep's 1) returns 1 (no). Any other status, a
# signal death (128+n) included, writes the command and its status to stderr and runs `exit`
# with that status, so it stops inside if, || and && and without errexit too. The probe's own
# stdout and stderr pass through.
#
# Where the stop lands. `exit` ends the shell or subshell that called probe_yes, no further:
# - called in a script, or in run.bash's main(), whose body runs in its own ( ) subshell, it
#   ends the run and nothing reaches the user's interactive shell;
# - called inside $( ) or ( ), it ends only that subshell, whose status the caller then sees:
#   call it at the level that must stop, never in a substitution;
# - NOT SAFE: this file sourced bare into an interactive shell and probe_yes called there; a
#   failed probe then closes that terminal.
#
# Sourcing: a missing file, a failed load or an older checkout's file without the function
# must stop, never let a later `if probe_yes` read 127 as "no". Load it so:
#   { source "<checkout>/scripts/lib/probe-status.bash" && declare -F probe_yes >/dev/null; } ||
#     { echo "probe-status.bash missing or without probe_yes" >&2; exit 1; }

probe_yes() {
    local no=${1:-} rc=0 why=""
    [[ $no =~ ^[1-9][0-9]*$ && $# -ge 2 ]] || _probe_status_stop 2 "probe_yes: usage: probe_yes NO_CODE COMMAND [ARG...], NO_CODE a non-zero status"
    shift
    "$@" || rc=$?
    ((rc == 0)) && return 0
    ((rc == no)) && return 1
    if ((rc > 128)) && why=$(kill -l "$rc"); then
        why=", killed by signal $why"
    fi
    _probe_status_stop "$rc" "probe_yes: ${*@Q} failed with status ${rc}${why}"
}

_probe_status_stop() {
    printf '%s\n' "$2" >&2
    exit "$1"
}
