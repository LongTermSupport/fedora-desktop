#!/usr/bin/env bash
# Plan 00276 — look.bash: give each existing team Lightning instance the look of the team its
# agent_bus_element_teams entry names in lightning_look_from.
#
# WHAT THIS CHANGES (HOST-only; running it is the consent, CLAUDE/PlanScriptStandards.md R8):
#   play-agent-bus-element.yml --tags agent-bus-lightning-look — for each lightning team whose
#   entry has lightning_look_from, runs agent-bus-lightning copy-look --from <that team> --to
#   <team> as the desktop user: the appearance keys of the named team's settings file (theme,
#   fonts, scale, layout, pane widths, timeline style; never an account, homeserver, window
#   place or path) are written into the team's own settings file, every other line kept. A team
#   whose instance is open is left alone ("skipped: <team> is open"): close it and run this
#   again. A team whose named team has no settings yet is skipped too. Nothing is installed:
#   the tagged tasks only validate the team list and run the copy, with the agent-bus-lightning
#   the play-agent-bus-element.yml entry before this one in meta-deploy.list built. With no
#   team naming lightning_look_from it changes nothing.
#
# Usage: ./look.bash [--check] [-y|--yes] [-h|--help]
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
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: look.bash [--check] [-y|--yes] [-h|--help]

Runs play-agent-bus-element.yml --tags agent-bus-lightning-look on the HOST: each lightning
team with lightning_look_from gets that team's look while its instance is closed."

plan_mode deploy
plan_parse_common_flags "$@"

if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument(s): %s\n' "${PLAN_REMAINING_ARGS[*]}" >&2
    printf '%s\n' "${PLAN_USAGE}" >&2
    exit 64
fi

plan_require_host "it runs agent-bus-lightning on the desktop user's Lightning instances"

# Before the run log, so a password prompt is not flooded by the tee (R3).
plan_prime_sudo

plan_start_log auto

plan_deploy_leg "play-agent-bus-element.yml --tags agent-bus-lightning-look" \
    plan_ansible_playbook playbooks/imports/optional/common/play-agent-bus-element.yml --tags agent-bus-lightning-look

printf '\n'
printf 'A team shown "skipped: <team> is open" above keeps its own look until it is closed and\n'
printf 'this runs again; no other setting of any team is touched.\n'

plan_finish
