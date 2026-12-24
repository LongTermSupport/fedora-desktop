#!/usr/bin/env bash
# remove-v1-acceptance.bash — Plan 00282 Task 1.3: render the VERDICT on what remove-v1.bash left behind (R9).
# HOST ONLY. Read-only apart from one refusal probe (check 9) that cannot change the host.
#
# Checks, each by v1's family name rather than a list of objects, so a stray one is found too:
#   1 no v1 unit loaded or installed          6 no v1-named Lightning unit or command in the home
#   2 no v1 file under /usr/local, no sudoers 7 no v1 unit file, drop-in or enable link on disk
#   3 no v1 system user (when --expect-purged; the play keeps the user unless it purges)
#   4 no v1 network connection                8 state roots: gone when --expect-purged, else listed
#   5 no firewall rule the state-root records name is still active
#   9 the play REFUSES on a host that declares a v1 team
#  10 the play REFUSES on an installed team with no stamp (a team.json record)
#  11 the play REFUSES on a failed homeserver unit
# Checks 9 to 11 run the removal play with the evidence injected as extra vars (a declared team,
# a team.json record, a failed unit; extra vars outrank the play's own registered results): the
# play's first act is the refusal, so nothing is removed whether or not this host holds v1.
# Each probe matches its own evidence in the refusal text, so a real refusal cannot pass it.
#
# NOT ESTABLISHABLE by a script: that the host ever held v1 data (a host that never ran v1 passes
# trivially; read triage.bash's report for that), and a second run changing nothing (run
# remove-v1.bash twice and read the second play recap: changed=0).
#
# Usage: ./remove-v1-acceptance.bash [--expect-purged] [-h|--help]
#
# EXIT CODES: 0 ACCEPTED (every declared check ran and passed); 1 REJECTED (a check failed,
# could not be judged, or never ran); 64 usage error.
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

PLAN_USAGE="usage: remove-v1-acceptance.bash [--expect-purged] [-h|--help]

Plan 00282 Task 1.3 acceptance: finds none of the objects the v1 removal play removes, and proves
the play refuses on a host that declares a v1 team. --expect-purged also requires the state roots
gone (use it after remove-v1.bash --purge-state).

EXIT STATUS
  0  ACCEPTED — every declared check ran and passed
  1  REJECTED — a check failed, could not be judged ([FATAL]), or never ran
 64  usage error"

plan_mode gather
plan_parse_common_flags "$@"

expectPurged=0
for arg in "${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}"; do
    if [[ "${arg}" == "--expect-purged" ]]; then
        expectPurged=1
    else
        printf '[FATAL] unknown argument: %s\n' "${arg}" >&2
        printf '%s\n' "${PLAN_USAGE}" >&2
        exit 64
    fi
done

plan_require_host "it asks this host's systemd, users, network, firewall and home about v1"
plan_prime_sudo
plan_start_log auto

declared=11
ran=0
failed=0
family="agent-bus"

# verdict <title> <found-text>: empty found-text passes; anything else rejects and is shown.
verdict() {
    ran=$((ran + 1))
    if [[ -z "$2" ]]; then
        printf '✓ %s\n' "$1"
    else
        failed=$((failed + 1))
        printf '✗ %s\n    found: %s\n' "$1" "${2//$'\n'/ | }"
    fi
}

units="$(systemctl list-units --all --plain --no-legend --full "${family}*")"
unitFiles="$(systemctl list-unit-files --plain --no-legend --full "${family}*")"
verdict "1. no v1 unit loaded or installed" "${units}${unitFiles}"

usrFiles="$(find /usr/local/bin /usr/local/sbin /usr/local/lib /usr/local/share /etc/sudoers.d \
    -maxdepth 1 -name "${family}*")"
verdict "2. no v1 file under /usr/local and no v1 sudoers file" "${usrFiles}"

# getent exits 2 for a name that is not there; any other failure is a failed check, not "none".
userEntry=""
userStatus=0
passwdOut="$(getent passwd "${family}")" || userStatus=$?
if [[ "${userStatus}" -eq 0 ]]; then
    userEntry="${passwdOut}"
elif [[ "${userStatus}" -ne 2 ]]; then
    printf '[FATAL] getent passwd failed with exit %s\n' "${userStatus}" >&2
    exit 1
fi
if [[ "${expectPurged}" -eq 1 ]]; then
    verdict "3. no v1 system user (--expect-purged)" "${userEntry}"
else
    verdict "3. no v1 system user: kept unless purged, listed, not judged" ""
    printf '    v1 user now: %s\n' "${userEntry:-none}"
fi

allConnections="$(nmcli -t -f NAME connection show)"
connections="$(awk '/agentbus/' <<<"${allConnections}")"
verdict "4. no v1 network connection" "${connections}"

roots="$(sudo -n find /etc /var/lib -maxdepth 1 -name "${family}*")"
records=""
if [[ -n "${roots}" ]]; then
    mapfile -t rootList <<<"${roots}"
    records="$(sudo -n find "${rootList[@]}" -name firewalld.rules -type f)"
fi
activeRules=""
# The query's "no" is exit 1 with "no" on stdout. sudo's refusal is also 1, firewalld down is
# another exit, and neither is an answer: a rule not judged must never pass check 5.
while IFS= read -r record; do
    [[ -n "${record}" ]] || continue
    recordText="$(sudo -n cat "${record}")"
    while IFS=$'\t' read -r zone rule; do
        [[ -n "${zone}" ]] || continue
        queryStatus=0
        answer="$(sudo -n firewall-cmd --zone="${zone}" --query-rich-rule="${rule}")" || queryStatus=$?
        if [[ "${queryStatus}" -eq 0 ]]; then
            activeRules="${activeRules}${zone}: ${rule}"$'\n'
        elif [[ "${queryStatus}" -ne 1 || "${answer}" != "no" ]]; then
            printf '[FATAL] check 5 could not judge: sudo -n firewall-cmd --zone=%s --query-rich-rule=%s failed with exit %s (stdout: %s)\n' \
                "${zone}" "${rule}" "${queryStatus}" "${answer:-none}" >&2
            exit 1
        fi
    done <<<"${recordText}"
done <<<"${records}"
verdict "5. no firewall rule the state-root records name is still active" "${activeRules}"

home="$(getent passwd "${USER}" | cut -d: -f6)"
homeDirs=()
for dir in "${home}/.config/systemd/user" "${home}/.local/libexec"; do
    if [[ -d "${dir}" ]]; then
        homeDirs+=("${dir}")
    fi
done
lightning=""
if [[ "${#homeDirs[@]}" -gt 0 ]]; then
    lightning="$(find "${homeDirs[@]}" -name "${family}*")"
fi
verdict "6. no v1-named Lightning unit, drop-in or command in the home" "${lightning}"

unitDisk="$(find /etc/systemd/system -name "${family}*")"
verdict "7. no v1 unit file, drop-in or enable link on disk" "${unitDisk}"

if [[ "${expectPurged}" -eq 1 ]]; then
    verdict "8. state roots gone (--expect-purged)" "${roots}"
else
    verdict "8. state roots (kept unless purged): listed, not judged" ""
    printf '    state roots now: %s\n' "${roots:-none}"
fi

# refusal_probe <title> <evidence-json> <text the refusal must carry>: run the play with injected
# evidence; it must exit non-zero with the REFUSED line and the evidence named in it.
refusal_probe() {
    local status=0 out
    out="$(plan_ansible_playbook playbooks/imports/play-agent-bus-v1-removal.yml -e "$2" 2>&1)" || status=$?
    if [[ "${status}" -ne 0 && "${out}" == *"REFUSED: v1 still has a team"* && "${out}" == *"$3"* ]]; then
        verdict "$1" ""
    else
        verdict "$1" "exit ${status}, no REFUSED line naming $3"
    fi
}
refusal_probe "9. the play refuses on a host with a declared v1 team" \
    '{"agent_bus_teams":[{"team":"acceptance-probe"}]}' "acceptance-probe"
probeRecord="/var/lib/${family}/acceptance-probe/team.json"
probeUnit="${family}-hs@acceptance-probe.service"
refusal_probe "10. the play refuses on an installed team with no stamp (team.json)" \
    "{\"agent_bus_removal_records_installed\":{\"files\":[{\"path\":\"${probeRecord}\"}]}}" "${probeRecord}"
refusal_probe "11. the play refuses on a failed homeserver unit" \
    "{\"agent_bus_removal_units\":{\"stdout_lines\":[\"${probeUnit} loaded failed failed probe\"]}}" "${probeUnit}"

printf '\ncoverage: %s of %s declared checks ran\n' "${ran}" "${declared}"
if [[ "${ran}" -ne "${declared}" ]]; then
    printf 'REJECTED: a declared check never ran\n' >&2
    exit 1
fi
if [[ "${failed}" -ne 0 ]]; then
    printf 'REJECTED: %s check(s) failed\n' "${failed}" >&2
    exit 1
fi
printf 'ACCEPTED: v1 is gone from this host and the removal play refuses while a v1 team exists\n'
