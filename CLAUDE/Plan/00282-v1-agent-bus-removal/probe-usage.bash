#!/usr/bin/env bash
# probe-usage.bash — what of v1 was actually used: the export's event types, pings by verb and
# question types, sudo's log of agent-bus verbs, and the humans' shell history.
#
# Fact-finding only: appends to the report file given as $1 and renders no verdict (R9). READ-ONLY.
# Normally a leg of triage.bash; runnable on its own: ./probe-usage.bash /tmp/report.md
#
# The export's record shape is not read from its spec here: the event type is taken from the
# `type` field of each line, which the first command prints, so a wrong field name shows as an
# empty or odd count in the report instead of a quiet zero. A host with no export directory
# answers "no export here" (a fact), and a command that cannot run fails the probe. The two
# text filters use awk, which exits 0 on "no match" where grep exits 1, so only a real failure
# fails a leg.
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
    printf 'usage: probe-usage.bash <report-file>\n' >&2
    exit 64
fi
report="$1"
failed=0
export_root=/var/lib/teamchat-admin/_v1-export
match_all="${scriptDir}/match-all.awk"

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

# The export's files are read through find, not a glob: an export with no questions file is
# "no questions", where cat of an unmatched glob would fail the pipeline.
# test exits 1 for "not a directory"; any other status (no sudo, a password wanted) is a failed probe.
has_export=0
sudo -n test -d "${export_root}" || has_export=$?
if [[ ${has_export} -gt 1 ]]; then
    printf '[WARN] sudo -n test -d %s: exit %s\n' "${export_root}" "${has_export}" >&2
    failed=1
fi
if [[ ${has_export} -eq 0 ]]; then
    ask "export: events by type" sudo -n bash -c \
        "set -o pipefail; find ${export_root} -mindepth 3 -maxdepth 3 -name 'events-*.jsonl' -exec cat {} + | jq -r '.type' | sort | uniq -c | sort -rn"
    ask "export: pings by verb" sudo -n bash -c \
        "set -o pipefail; find ${export_root} -mindepth 3 -maxdepth 3 -name events-main.jsonl -exec cat {} + | jq -r 'select(.type==\"agent_bus.ping\") | .content.verb' | sort | uniq -c"
    ask "export: keys carried by each question" sudo -n bash -c \
        "set -o pipefail; find ${export_root} -mindepth 3 -maxdepth 3 -name events-questions.jsonl -exec cat {} + | jq -c 'select(.type==\"agent_bus.question\") | .content | keys' | sort | uniq -c"
else
    ask "export: is there one here" echo "no export here: ${export_root} is absent or not readable by sudo -n"
fi
ask "sudo's log of agent-bus verbs since 2026-10-06" sudo -n bash -c \
    "set -o pipefail; journalctl --no-pager _COMM=sudo --since 2026-10-06 | awk -v re='COMMAND=[^ ]*agent-bus[^ ]*( [a-z-]+){0,2}' -f '${match_all}' | sort | uniq -c | sort -rn"
for history in "${HOME}/.bash_history" "${HOME}/.zsh_history"; do
    [[ -f "${history}" ]] || continue
    ask "shell history ${history##*/}: v1 commands typed by hand" bash -c \
        "set -o pipefail; awk -v re='(ccy-teams|agent-bus|pingbus)( [a-z-]+){0,2}' -f '${match_all}' '${history}' | sort | uniq -c | sort -rn"
done

printf '\nfacts gathered into %s\n' "${report}" >&2
exit "${failed}"
