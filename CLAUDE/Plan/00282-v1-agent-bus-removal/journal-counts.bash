#!/usr/bin/env bash
# journal-counts.bash — how much each system unit named agent-bus* logged since a date, counted
# per UTC day and unit. A question of probe-state.bash; READ-ONLY. Usage: journal-counts.bash <since>
#
# Counts, never lines: a busy v1 host logged 142,200 lines in two weeks, and the plan needs only
# whether and how much v1 logged; the lines stay in the host's journal. The units come from the
# journal's own index, because `journalctl -u 'agent-bus*'` exits 1 on a host where no such unit
# ever logged, which is an answer, not a failure. systemd's own lines about a unit (start, stop)
# are counted under that unit, not under init.scope.
#
# EXIT CODES: 0 answered (a count, or the line saying no such unit ever logged); non-zero a
# command failed; 64 usage error.
set -euo pipefail

if [[ $# -ne 1 ]]; then
    printf 'usage: journal-counts.bash <since>\n' >&2
    exit 64
fi
since="$1"

units="$(journalctl -F _SYSTEMD_UNIT)"
filters=()
while IFS= read -r unit; do
    if [[ "${unit}" == agent-bus* ]]; then
        filters+=(-u "${unit}")
    fi
done <<<"${units}"
if [[ ${#filters[@]} -eq 0 ]]; then
    printf 'no system unit named agent-bus* has ever logged to the journal\n'
    exit 0
fi
printf 'units in the journal: %s\n' "${filters[*]}"
counts="$(journalctl --no-pager "${filters[@]}" -o json --since "${since}" \
    | jq -r '[(.__REALTIME_TIMESTAMP | tonumber / 1000000 | strftime("%Y-%m-%d")),
        (if (._SYSTEMD_UNIT // "") | startswith("agent-bus") then ._SYSTEMD_UNIT
         else (.UNIT // ._SYSTEMD_UNIT // "(no unit)") end)] | @tsv' \
    | sort | uniq -c)"
printf '%s\n' "${counts:-"no entries since ${since}"}"
