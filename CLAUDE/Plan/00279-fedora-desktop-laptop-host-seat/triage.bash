#!/usr/bin/env bash
# triage.bash — READ-ONLY. Finds the team-admin checkout as Plan 00277 does (the one directory
# one or two levels under this checkout's parent holding shellscripts/owner-lightning.bash, or
# the one host_vars names with team_admin_checkout), says what it found, and runs that
# checkout's place script in its read-only mode, which places nothing:
#   shellscripts/bus-seats-place-laptop.bash --team fedora-desktop --check
#
# WHERE TO RUN: on the HOST (the laptop), as the owner, through meta-deploy.bash (which runs it
# before and after deploy.bash). Never in a container.
#
# Usage: ./CLAUDE/Plan/00279-fedora-desktop-laptop-host-seat/triage.bash [-h|--help]
# Idempotent: yes. It writes only under untracked/ in this checkout (the host_vars read and the
# run log).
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

PLAN_USAGE="usage: triage.bash [-h|--help]
  read-only: find the team-admin checkout and run bus-seats-place-laptop.bash --team fedora-desktop --check"
plan_mode gather
plan_parse_common_flags "$@"
if [[ "${PLAN_CHECK}" == "1" ]] || [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] triage.bash takes no arguments (it is a dry run already)\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_laptop-host-seat.inc.bash
source "${PLAN_SCRIPT_DIR}/_laptop-host-seat.inc.bash"

plan_require_host "the place script's check reads this laptop's state, never a container's"
plan_start_log auto

plan_gather_leg "read ${oltOverrideVar} from host_vars" olt_read_override
plan_gather_leg "find the team-admin checkout" olt_find_checkout
plan_gather_leg "the place script's --check for ${oltTeam}" \
    lhs_check "${PLAN_RUN_DIR}/place-check-output.txt"
plan_finish
