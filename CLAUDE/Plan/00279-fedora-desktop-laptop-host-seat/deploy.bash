#!/usr/bin/env bash
# deploy.bash — STATE-CHANGING. Places the fedora-desktop team's host seat on this laptop. It
# finds the team-admin checkout as Plan 00277 does, then runs, from that checkout's root:
#   shellscripts/bus-seats-place-laptop.bash --team fedora-desktop -y
# with stdin from /dev/null. That script, the administering estate's, places the one host seat
# of the team declared for this laptop and never prompts under -y. Its exit status is this
# run's. A final box then says how to start the seat: cc --teams fedora-desktop, at a terminal
# on the laptop, outside ccy's tmux, in this checkout.
#
# WHERE TO RUN: on the HOST (the laptop), as the owner, through meta-deploy.bash. Never in a
# container: the seat is placed on the host.
#
# Usage: ./CLAUDE/Plan/00279-fedora-desktop-laptop-host-seat/deploy.bash [-y|--yes] [-h|--help]
# Idempotent: as the script it runs is.
set -euo pipefail
scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repoRoot="${scriptDir}"
while [[ "${repoRoot}" != "/" ]] && [[ ! -e "${repoRoot}/ansible.cfg" ]]; do
  if [[ -e "${repoRoot}/.git" ]]; then
    printf '[FATAL] no ansible.cfg between %s and the repo root %s\n' "${scriptDir}" "${repoRoot}" >&2
    exit 1
  fi
  repoRoot="$(dirname "${repoRoot}")"
done
[[ -e "${repoRoot}/ansible.cfg" ]] || { printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2; exit 1; }
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: deploy.bash [-y|--yes] [-h|--help]
  find the team-admin checkout and run bus-seats-place-laptop.bash --team fedora-desktop -y
  -y|--yes  accepted for meta-deploy; the run always passes -y to the place script
  (no --check here: triage.bash is the dry run)"
plan_mode deploy
plan_parse_common_flags "$@"
if [[ "${PLAN_CHECK}" == "1" ]]; then
    printf '[FATAL] deploy.bash has no --check: triage.bash runs the place script with --check\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi
if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument: %s\n%s\n' "${PLAN_REMAINING_ARGS[0]}" "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_laptop-host-seat.inc.bash
source "${PLAN_SCRIPT_DIR}/_laptop-host-seat.inc.bash"

plan_require_host "the seat is placed on this laptop, never in a container"
plan_start_log auto

plan_deploy_leg "read ${oltOverrideVar} from host_vars" olt_read_override
plan_deploy_leg "find the team-admin checkout" olt_find_checkout
plan_deploy_leg "place the ${oltTeam} host seat on this laptop" \
    lhs_place "${PLAN_RUN_DIR}/place-output.txt"
lhs_start_box
plan_finish
