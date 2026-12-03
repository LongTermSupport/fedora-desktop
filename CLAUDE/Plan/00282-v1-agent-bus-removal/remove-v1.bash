#!/usr/bin/env bash
# remove-v1.bash — Plan 00282 Task 1.3: run the v1 removal play on THIS host. HOST ONLY.
#
# NOT in meta-deploy.list on purpose: a queued run reaches every host at once, and this play
# is run per host, after that host's triage (triage.bash) reports no v1 team and after Task 1.2's
# v2-named Lightning units are in place. The owner or coordinator queues it then.
#
# ORDER: Plan 00282 Task 1.1 must land first. playbook-main.yml:48 still imports play-agent-bus.yml,
# so a main run after this removal reinstalls v1.
#
# EFFECT ON THE HOST: removes v1's units, firewall rules, files under /usr/local, sudoers files,
# network connection and v1-named Lightning units. The play refuses, changing nothing, while a v1
# team is declared, installed (team.json), applied (stamp) or running or failed (unit). With
# --purge-state it also deletes v1's state roots (the data) and the v1 system user (kept
# otherwise so its UID cannot be reused over the secrets); that switch is gated on Task 0.3 (the owner's read of the v1
# history export), so pass it only once that is answered.
#
# Usage: ./remove-v1.bash [--purge-state] [--check] [-h|--help]
#
# EXIT CODES: 0 done (a second run changes nothing); 1 the play refused or failed; 64 usage error.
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
[[ -e "${repoRoot}/ansible.cfg" ]] || {
    printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2
    exit 1
}
# shellcheck source-path=SCRIPTDIR/..
# shellcheck source=_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: remove-v1.bash [--purge-state] [--check] [-h|--help]

Removes v1 (the agent bus) from this host with playbooks/imports/play-agent-bus-v1-removal.yml.
It refuses while a v1 team is declared, installed, applied or running/failed. Task 1.1 must land
first (the main playbook still imports the v1 play). --purge-state also deletes v1's state roots
and system user; use it only after Plan 00282 Task 0.3 (the owner read the v1 history export) is answered.
Run remove-v1-acceptance.bash afterwards."

plan_mode deploy
plan_parse_common_flags "$@"

purge=false
for arg in "${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}"; do
    if [[ "${arg}" == "--purge-state" ]]; then
        purge=true
    else
        printf '[FATAL] unknown argument: %s\n' "${arg}" >&2
        printf '%s\n' "${PLAN_USAGE}" >&2
        exit 64
    fi
done

plan_require_host "it removes v1's units, files, user and network connection from this machine"
plan_prime_sudo
plan_start_log auto

plan_deploy_leg "play-agent-bus-v1-removal.yml (purge state: ${purge})" \
    plan_ansible_playbook playbooks/imports/play-agent-bus-v1-removal.yml \
    -e "{\"agent_bus_removal_purge_state\":${purge}}"

plan_finish
