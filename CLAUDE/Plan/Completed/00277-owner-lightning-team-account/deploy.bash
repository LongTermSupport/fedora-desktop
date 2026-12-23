#!/usr/bin/env bash
# deploy.bash — STATE-CHANGING. Gives the owner a Lightning account for this repository's agent
# team, fedora-desktop. It finds the team-admin checkout as triage.bash does, then runs, from it:
#   shellscripts/ansible-run.bash home-server -- ansible-playbook <the bus-CA play> -e operator_desktop_id=<user>@<host>
#     (the first pass, which installs the team's CA; owner-lightning.bash runs only the second)
#   shellscripts/owner-lightning.bash --team fedora-desktop --fedora-desktop <this checkout> -y --add-entry
# That script installs Lightning, makes it trust the team's CA, adds the team's item to this
# checkout's host_vars team lists (--add-entry: without asking, with a backup), and prints the
# owner's last steps, which it never runs: fetch the password, sign in, run the proof. Its exit
# status is this run's. A final box then says to sign in.
#
# WHERE TO RUN: on the HOST, as the desktop user, through meta-deploy.bash. Never in a container:
# the script it runs writes the user's home and the host's /etc/hosts, and refuses one too. That
# script also needs this checkout's tracked tree clean and at the commit it pins.
#
# Usage: ./CLAUDE/Plan/00277-owner-lightning-team-account/deploy.bash [-y|--yes] [-h|--help]
# Idempotent: yes, as the script it runs is; a re-run after a failure is safe.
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
  find the team-admin checkout and run owner-lightning.bash -y --add-entry for fedora-desktop
  -y|--yes  accepted for meta-deploy; the run always passes -y to owner-lightning.bash
  (no --check here: triage.bash is the dry run)"
plan_mode deploy
plan_parse_common_flags "$@"
if [[ "${PLAN_CHECK}" == "1" ]]; then
    printf '[FATAL] deploy.bash has no --check: triage.bash runs owner-lightning.bash --check\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi
if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument: %s\n%s\n' "${PLAN_REMAINING_ARGS[0]}" "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_owner-lightning-team-account.inc.bash
source "${PLAN_SCRIPT_DIR}/_owner-lightning-team-account.inc.bash"

plan_require_host "owner-lightning.bash runs plays against this laptop and refuses a container"
plan_start_log auto

oltOutput="${PLAN_RUN_DIR}/owner-lightning-output.txt"
plan_deploy_leg "read ${oltOverrideVar} from host_vars" olt_read_override
plan_deploy_leg "find the team-admin checkout" olt_find_checkout
plan_deploy_leg "the bus-CA play's first pass: the ${oltTeam} CA onto this machine" olt_run_bus_ca_first_pass
# The last leg prints the owner's steps; nothing but the box below is printed after them.
plan_deploy_leg "owner-lightning.bash -y --add-entry for ${oltTeam}" \
    olt_run_owner_lightning "${oltOutput}" -y --add-entry
olt_record_output "${oltOutput}"
olt_hand_steps_to_meta_deploy "${oltOutput}"
olt_sign_in_box
plan_finish
