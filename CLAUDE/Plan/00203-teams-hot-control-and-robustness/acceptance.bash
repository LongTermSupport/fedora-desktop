#!/usr/bin/env bash
# acceptance.bash — Plan 00203's host acceptance, one milestone per sourced file. This is the
# dispatcher: bootstrap, flags, the run log, the report and check_leg. Each milestone's
# _acceptance-<milestone>.inc.bash holds its own constants, legs, checks, cleanup and runner;
# ACCEPTANCE.md has a section per milestone.
#   m2      _acceptance-m2.inc.bash      the bus kit in every ccy session (M2 a-f)
#   m1      _acceptance-m1.inc.bash      the seat keeper (M1 a-b); uses M2's session launch
#   m3      _acceptance-m3.inc.bash      hot add and remove (M3 a-f); uses M2's cleanup
#   m4      _acceptance-m4.inc.bash      role, move, locks, edge cases (M4 a-f); uses M2's and M3's
#   m6      _acceptance-m6.inc.bash      cc sessions hot-controlled (M6 a-c); uses M2's, M3's and M4's
#   robust  _acceptance-robust.inc.bash  server-side robustness (gaps 3, 4, 9, 10), R1-R9
#
# RETIRED with the v1 agent bus (Plan 00282 records what it covered): the run refuses (64).
# It ran on the host, as the desktop user, after play-claude-yolo.yml and play-agent-bus.yml.
#
# EXIT CODES: 64, always (usage, or the retired host run).
set -euo pipefail

# ── R1 bootstrap: script-relative, filesystem-only, bounded at the repo boundary ──────────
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
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_members.inc.bash
source "${repoRoot}/CLAUDE/Plan/_members.inc.bash"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_image-build.inc.bash
source "${repoRoot}/CLAUDE/Plan/_image-build.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: acceptance.bash [-h|--help]

Plan 00203's host acceptance, each milestone in turn (ACCEPTANCE.md): M2, the bus kit in every
ccy session, on two throwaway headless sessions in ccy's tmux (plain and --no-bus); M1, the
seat keeper (the helper tests, then a third throwaway plain session); M3, hot add and remove,
on a throwaway headless session and the throwaway teams acc-m3a and acc-m3b; M4, role, move,
the locks and the edge cases, on two throwaway headless sessions and the throwaway teams
acc-m4a and acc-m4b; M6, cc sessions moved, freed and joined from the bus, on three throwaway
cc sessions and the throwaway teams acc-m6a and acc-m6b; then server-side robustness, R1-R9, on the throwaway team acc-robust. Every throwaway is removed on the way
out. Exit 0 ACCEPTED, 1 REJECTED, 64 usage. Prompts for sudo once, before the run log opens."

plan_mode deploy
plan_parse_common_flags "$@"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument: %s\n%s\n' "${PLAN_REMAINING_ARGS[0]}" "${PLAN_USAGE}" >&2
    exit 64
fi
if [[ "${PLAN_CHECK}" == "1" ]]; then
    printf '[FATAL] --check has nothing to rehearse here: the checks need real sessions and a real team\n' >&2
    exit 64
fi
# The host run is retired: every milestone drives the v1 agent bus (agent-bus-install, pingbus,
# the v1 kit), which Plan 00282 removes, and reads ccy-teams' trees (hot.go's session label, the
# membership directories), which Plan 00270 deleted from this repository. Plan 00282's PLAN.md
# names the coverage this drops. The milestone files stay as the record of what was run.
printf '[FATAL] the host run is retired with the v1 agent bus (Plan 00282)\n' >&2
exit 64
