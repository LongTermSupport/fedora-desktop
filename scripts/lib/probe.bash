# shellcheck shell=bash
# probe.bash — run a probe and tell its documented "no" from its own failure (issue #719).
#
# A probe answers by its exit status, but the probe, or a carrier such as sudo, ssh, timeout or
# podman exec, can also fail for its own reasons with a non-zero status. These functions take
# only the codes the caller names as "no"; any other status stops the script.
#
#   probe_ok NO_CODES [-e ERE] COMMAND [ARG...]
#   probe_capture VAR NO_CODES [-e ERE] COMMAND [ARG...]
#
# NO_CODES is a comma list of non-zero statuses that mean "no" (1, or 1,3). Status 0 returns 0;
# a "no" code returns 1; any other status, a signal (128+n) included, writes the command, its
# status and its stderr to stderr and ends the calling script. It ends the script with an
# explicit exit, so it stops inside if, while, && and || and without errexit too. Called in a
# subshell or a command substitution, it also sends TERM to the script's own shell ($$), so
# the whole script stops (its EXIT trap runs; a TERM trap must end the script). Not for an
# interactive shell, which it would close.
#
# -e ERE: a "no" code counts as "no" only when the probe's whole stderr (trailing newlines
# removed) matches ERE, for a carrier that shares the probe's code (sudo's 1). The probe then
# runs with LC_ALL=C, so its words are the C locale's; ^$ takes a silent probe's code as "no".
#
# The probe's stdout passes through (probe_ok) or goes into VAR on 0 and on "no"
# (probe_capture, without a subshell around the call). Its stderr is captured and shown only
# with a failure. COMMAND is a program: a shell function given as COMMAND runs without errexit.
#
# Sourcing, from a script run from the checkout (the path relative to that script):
#   source "$(dirname "${BASH_SOURCE[0]}")/lib/probe.bash" || { echo "probe.bash missing" >&2; exit 1; }

probe_ok() {
    _probe_run "" "$@"
}

probe_capture() {
    [[ ${1:-} =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || _probe_fail 2 "probe_capture: '${1:-}' is not a variable name"
    if _probe_run 1 "${@:2}"; then
        printf -v "$1" '%s' "$_PROBE_STDOUT"
        return 0
    fi
    printf -v "$1" '%s' "$_PROBE_STDOUT"
    return 1
}

_probe_run() {
    local _probe_capture=$1 _probe_codes=${2:-} _probe_ere="" _probe_err _probe_text _probe_rc=0 _probe_why _probe_sig
    _PROBE_STDOUT=""
    [[ $_probe_codes =~ ^[1-9][0-9]*(,[1-9][0-9]*)*$ ]] || _probe_fail 2 "probe: '$_probe_codes' is not a list of non-zero statuses such as 1 or 1,3"
    shift 2
    if [[ ${1:-} == -e ]]; then
        [[ -n ${2:-} ]] || _probe_fail 2 "probe: -e needs an ERE"
        _probe_ere=$2
        shift 2
        local -x LC_ALL=C
    fi
    (($#)) || _probe_fail 2 "probe: no command given"
    _probe_err=$(mktemp) || _probe_fail 2 "probe: cannot make a file for the stderr of $1"
    if [[ -n $_probe_capture ]]; then
        _PROBE_STDOUT=$("$@" 2>"$_probe_err") || _probe_rc=$?
    else
        "$@" 2>"$_probe_err" || _probe_rc=$?
    fi
    _probe_text=$(<"$_probe_err") || _probe_fail 2 "probe: cannot read the stderr of $1"
    rm -f -- "$_probe_err" || _probe_fail 2 "probe: cannot remove $_probe_err"
    ((_probe_rc == 0)) && return 0
    if [[ ,$_probe_codes, == *",$_probe_rc,"* ]]; then
        [[ -z $_probe_ere || $_probe_text =~ $_probe_ere ]] && return 1
        _probe_why=", a no code but not the probe's own words (ERE $_probe_ere)"
    elif ((_probe_rc > 128)) && _probe_sig=$(kill -l "$_probe_rc" 2>/dev/null); then
        _probe_why=", killed by signal $_probe_sig"
    fi
    _probe_fail "$_probe_rc" "probe: ${*@Q} failed with status $_probe_rc${_probe_why:-}${_probe_text:+; its stderr:
$_probe_text}"
}

_probe_fail() {
    printf '%s\n' "$2" >&2
    [[ $BASHPID == "$$" ]] || kill -TERM "$$"
    exit "$1"
}
