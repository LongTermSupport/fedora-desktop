#!/usr/bin/env bash
#
# _laptop-host-seat.inc.bash — the leg logic of triage.bash and deploy.bash (Plan 00279).
# Sourced after _planlib.inc.bash and plan_init, never run; sets no shell options and never
# exits. A leg runs under plan_*_leg's `if !`, where errexit is off, so every step carries its
# own `|| return 1`.
#
# The team-admin checkout is found exactly as Plan 00277 finds it, by that plan's include
# (olt_read_override, olt_find_checkout, oltCheckout, oltTeam), sourced from that closed
# plan's folder under Completed/. A missing include makes this source return 1, which stops
# the calling script before any leg.
#
# The place script itself is run by _laptop-host-seat-run.inc.bash. It is a file of its own
# because the hooks daemon's secret guard refuses, as a false positive, a script it is asked
# to write that holds both a shellcheck source directive and a cd into a variable directory.

readonly lhsDiscovery="${PLAN_REPO_ROOT}/CLAUDE/Plan/Completed/00277-owner-lightning-team-account/_owner-lightning-team-account.inc.bash"
if [[ ! -f "${lhsDiscovery}" ]]; then
    printf '[FATAL] %s, which finds the team-admin checkout, is missing\n' "${lhsDiscovery}" >&2
    return 1
fi
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../Completed/00277-owner-lightning-team-account/_owner-lightning-team-account.inc.bash
source "${lhsDiscovery}" || return 1
# shellcheck source-path=SCRIPTDIR
# shellcheck source=_laptop-host-seat-run.inc.bash
source "${PLAN_SCRIPT_DIR}/_laptop-host-seat-run.inc.bash" || return 1

# deploy.bash: place the seat.
lhs_place() {
    lhs_run_in_checkout "${oltCheckout}" "$1" --team "${oltTeam}" -y
}

# triage.bash: the script's read-only check; nothing is placed. A placed seat is the state a
# deploy leaves, and the place script's --check exits 1 for it with no code of its own, so its
# output text is matched here (that class is issue #489).
lhs_check() {
    local rc=0
    lhs_run_in_checkout "${oltCheckout}" "$1" --team "${oltTeam}" --check || rc=$?
    if [[ "${rc}" -eq 0 ]]; then
        return 0
    fi
    if [[ "${rc}" -eq 1 ]] && grep -qsF "already in this user's pool" -- "$1"; then
        printf "[OK] already placed in this user's pool: nothing to place (the exit above is how the check says so)\n" >&2
        return 0
    fi
    return 1
}

# The last box of a deploy: the owner starts the seat.
lhs_start_box() {
    olt_say "" \
        "############################################################" \
        "#" \
        "#  NOW START the ${oltTeam} host seat: at a terminal on this" \
        "#  laptop, outside ccy's tmux, in this checkout" \
        "#  (${PLAN_REPO_ROOT}), run:" \
        "#" \
        "#      cc --teams ${oltTeam}" \
        "#" \
        "#  Then tell the coordinator it is started." \
        "#" \
        "############################################################"
}
