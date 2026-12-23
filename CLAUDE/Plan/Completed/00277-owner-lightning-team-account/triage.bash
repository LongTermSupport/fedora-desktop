#!/usr/bin/env bash
# triage.bash — READ-ONLY. Finds the team-admin checkout (the one directory one or two levels
# under this checkout's parent holding shellscripts/owner-lightning.bash, or the one host_vars
# names with team_admin_checkout),
# says what it found, and runs that script's dry run for the fedora-desktop team:
#   shellscripts/owner-lightning.bash --check --team fedora-desktop --fedora-desktop <this checkout>
# Under --check it edits no team list and threads --check into every play it runs. After a deploy
# has passed, it ends by repeating that deploy's sign-in steps.
#
# WHERE TO RUN: on the HOST, as the desktop user, through meta-deploy.bash (which runs it before
# and after deploy.bash). Never in a container: the script it runs refuses one too.
#
# Usage: ./CLAUDE/Plan/00277-owner-lightning-team-account/triage.bash [-h|--help]
# Idempotent: yes. It writes only under untracked/ in this checkout (the host_vars read and the
# run log) and wherever the dry run keeps its own log.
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
  read-only: find the team-admin checkout and run owner-lightning.bash --check for fedora-desktop"
plan_mode gather
plan_parse_common_flags "$@"
if [[ "${PLAN_CHECK}" == "1" ]] || [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] triage.bash takes no arguments (it is a dry run already)\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_owner-lightning-team-account.inc.bash
source "${PLAN_SCRIPT_DIR}/_owner-lightning-team-account.inc.bash"

plan_require_host "owner-lightning.bash runs plays against this laptop and refuses a container"
plan_start_log auto

plan_gather_leg "read ${oltOverrideVar} from host_vars" olt_read_override
plan_gather_leg "find the team-admin checkout" olt_find_checkout
plan_gather_leg "owner-lightning.bash --check for ${oltTeam}, once a deploy has passed" \
    olt_check_after_a_deploy "${PLAN_RUN_DIR}/owner-lightning-check-output.txt"
olt_repeat_sign_in
plan_finish
