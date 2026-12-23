#!/usr/bin/env bash
#
# _laptop-host-seat-run.inc.bash — runs the team-admin checkout's place script (Plan 00279).
# Sourced by _laptop-host-seat.inc.bash, never run; sets no shell options and never exits. It
# takes everything it needs as arguments, so it names nothing another include defines.
#
# shellscripts/bus-seats-place-laptop.bash is run from that checkout's root, on the laptop as
# the owner, never in a container. With -y it reads no terminal and never prompts; --check is
# one read-only call. It finds this checkout by itself.

readonly lhsScriptRel="shellscripts/bus-seats-place-laptop.bash"

# lhs_run_in_checkout <checkout> <output file> <script args...> — stdin from /dev/null, every
# exported PLAN* variable of this run unset (the script may source a plan library of its own,
# which must start from its own flags), its output shown live and kept in <output file>.
# Returns the script's own exit status when it fails, 1 for any other failure.
lhs_run_in_checkout() {
    local checkout="$1" output="$2"
    shift 2
    local unsetArgs=() name statuses
    if [[ -z "${checkout}" ]]; then
        printf '[FAIL] the team-admin checkout was not found (the leg above says why), so %s is not run\n' "${lhsScriptRel}" >&2
        return 1
    fi
    if [[ ! -x "${checkout}/${lhsScriptRel}" ]]; then
        printf '[FAIL] %s is missing or not executable; update that checkout to a commit that ships it, then run again.\n' \
            "${checkout}/${lhsScriptRel}" >&2
        return 1
    fi
    for name in $(compgen -e PLAN); do
        unsetArgs+=(-u "${name}")
    done
    printf '==> in %s:\n    ./%s %s\n\n' "${checkout}" "${lhsScriptRel}" "$*"
    # This runs inside a deploy leg, where errexit is live: the statuses are taken in the ||
    # branch, so a failing script is reported below with its status instead of ending the run.
    statuses=(0 0)
    (cd "${checkout}" && exec env "${unsetArgs[@]}" "./${lhsScriptRel}" "$@") </dev/null 2>&1 | tee -- "${output}" \
        || statuses=("${PIPESTATUS[@]}")
    if [[ "${statuses[0]}" -ne 0 ]]; then
        printf '[FAIL] %s exited %s; its output above says why (kept in %s)\n' "${lhsScriptRel}" "${statuses[0]}" "${output}" >&2
        return "${statuses[0]}"
    fi
    if [[ "${statuses[1]}" -ne 0 ]]; then
        printf '[FAIL] the script passed, but its output could not be kept in %s\n' "${output}" >&2
        return 1
    fi
}
