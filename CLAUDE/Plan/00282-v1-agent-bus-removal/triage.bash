#!/usr/bin/env bash
# triage.bash — gather grounded FACTS about whether this host still holds or used v1 (the agent
# bus). Fact-finding only: it renders no verdict (R9) and changes nothing. Read-only, safe to re-run.
#
# WHERE TO RUN: on the HOST, in a terminal, through meta-deploy.bash. Enforced by
# plan_require_host (R2): a container's answer is not evidence about the host.
#
# EFFECT ON THE HOST: none. Every leg only reads (systemctl, journalctl, find, nmcli, the v1
# export under sudo, sudo's own journal, the shell history files). It needs `sudo -n` for the
# state roots and the export; a leg that cannot run fails and names itself, so a host that
# cannot be asked is never read as a host with no v1.
#
# The report lists, for each question, the command and what it printed:
#   - v1 units and unit files, and their journal entries since 2026-11-20 counted per day
#     (UTC) and unit; a failed question names its exit status and its output in the log
#   - teams `ccy-teams --list` shows, and the applied-team stamps
#   - v1 state roots, installed files and the agentbus0 network
#   - on the host that held v1 data: the export's events by type, pings by verb, the keys each
#     question carried; sudo's log of agent-bus verbs; the shell history of v1 commands
# Read it for: a v1 unit active, a team applied or listed, a state root or file present.
#
# Usage: ./triage.bash [-h|--help]
#
# EXIT CODES: 0 every probe reached an answer; 1 a probe could not be answered (the fact-finding
# is incomplete, not the host broken); 64 usage error.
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

PLAN_USAGE="usage: triage.bash [-h|--help]

Gathers facts about v1 (the agent bus) on this host: units, applied and declared teams, state
roots and files, and (where the v1 export exists) how v1 was used. Host-only, read-only, safe to
re-run. The report lands in the run directory and is named on completion."

plan_mode gather
plan_parse_common_flags "$@"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument(s): %s\n' "${PLAN_REMAINING_ARGS[*]}" >&2
    printf '%s\n' "${PLAN_USAGE}" >&2
    exit 64
fi

plan_require_host "it asks this host's systemd, sudo journal, state roots and shell history about v1"
plan_prime_sudo
plan_start_log auto

REPORT="${PLAN_RUN_DIR}/plan-00282-triage-report.md"
readonly REPORT
{
    printf '# Plan 00282 — v1 triage report\n\n'
    printf 'Written by CLAUDE/Plan/00282-v1-agent-bus-removal/triage.bash on the host.\n'
    printf 'Run directory: %s\n' "${PLAN_RUN_DIR}"
} >"${REPORT}"

plan_gather_leg "v1 on this host: units, teams, state roots, files" \
    bash "${PLAN_SCRIPT_DIR}/probe-state.bash" "${REPORT}"
plan_gather_leg "v1 use: export counts, sudo log, shell history" \
    bash "${PLAN_SCRIPT_DIR}/probe-usage.bash" "${REPORT}"

plan_finish
