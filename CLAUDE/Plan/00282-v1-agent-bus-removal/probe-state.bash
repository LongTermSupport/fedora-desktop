#!/usr/bin/env bash
# probe-state.bash — is anything of v1 present on THIS host: units, applied teams, declared teams.
#
# Fact-finding only: appends to the report file given as $1 and renders no verdict (R9). READ-ONLY.
# Normally a leg of triage.bash; runnable on its own: ./probe-state.bash /tmp/report.md
#
# Each question is asked once and its answer printed with the command that gave it. A command
# that cannot run (no sudo, no systemctl) FAILS the probe rather than reading as "none": absence
# of an answer is not an answer. The declared v1 teams are what `ccy-teams --list` reads from
# the host's declarations, so no declaration file is opened here.
#
# EXIT CODES: 0 every question answered; 1 a question could not be answered; 64 usage error.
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

if [[ $# -ne 1 ]]; then
    printf 'usage: probe-state.bash <report-file>\n' >&2
    exit 64
fi
report="$1"
failed=0

# ask <title> <command...>: print the command, its output and its exit status into the report.
ask() {
    local title="$1" out status=0
    shift
    out="$("$@" 2>&1)" || status=$?
    {
        printf '\n## %s\n\n' "${title}"
        printf 'command: %s\nexit: %s\n\n' "$*" "${status}"
        printf '%s\n' "${out:-"(no output)"}"
    } >>"${report}"
    if [[ ${status} -ne 0 ]]; then
        out="${out//$'\n'/ | }"
        printf '[WARN] %s: exit %s: %s\n' "${title}" "${status}" "${out:0:400}" >&2
        failed=1
    fi
    return 0
}

# A unit list with no v1 unit is exit 0 and "0 loaded units listed".
ask "v1 units on this host (all states)" systemctl list-units --no-pager --all 'agent-bus*'
ask "v1 unit files installed" systemctl list-unit-files --no-pager 'agent-bus*'
# Counted per day and unit, not printed: a busy v1 host logged 142,200 lines in two weeks. The
# raw lines stay in the host's journal; this command with -o short-iso prints them.
ask "journal entries of any v1 unit since 2026-11-20, per day and unit" bash -c \
    "set -o pipefail; journalctl --no-pager -u 'agent-bus*' -o json --since 2026-11-20 | jq -r '[(.__REALTIME_TIMESTAMP | tonumber / 1000000 | strftime(\"%Y-%m-%d\")), (._SYSTEMD_UNIT // \"(no unit)\")] | @tsv' | sort | uniq -c"
ask "teams ccy-teams lists on this host" ccy-teams --list
# One find for every v1 state root and what is in it (the applied-team stamps included), by the
# family name rather than a list of roots, so a root this script does not know is found too.
ask "v1 state roots, and the applied-team stamps in them" sudo -n find /etc /var/lib -maxdepth 2 -path '*/agent-bus*'
# Under sudo -n like the state roots, since only root may list the sudoers drop-ins; find, not
# ls, because a v1-free host has nothing to match and that is an answer, not a failure.
ask "v1 installed files" sudo -n find /usr/local/bin /usr/local/sbin /usr/local/lib /usr/local/share /etc/sudoers.d -maxdepth 1 -name 'agent-bus*'
ask "network connections (agentbus0 is v1's)" nmcli -t -f NAME connection show

printf '\nfacts gathered into %s\n' "${report}" >&2
exit "${failed}"
