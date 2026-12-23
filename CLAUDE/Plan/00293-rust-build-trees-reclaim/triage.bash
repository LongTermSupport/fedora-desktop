#!/usr/bin/env bash
set -euo pipefail

# triage.bash — FACT-FINDING for Plan 00293: how much disk the cargo build trees under the
# home directory take, and how much of it is stale (not built for 14 days).
#
# Read-only: it removes nothing. Run it as the desktop user on the machine with the
# worktrees, once before `reclaim` (menu item 11) and once after; the two Stale lines and the
# free space go into PLAN.md. The measurement is `reclaim build-trees` (SPEC-reclaim.md E31a),
# built from this checkout, so the triage and the removal share one definition of a build tree
# and of its age. Its stdout is the report (StderrHygiene.md exception for report commands),
# teed by plan_start_log to untracked/plan-runs/.
#
#   CLAUDE/Plan/00293-rust-build-trees-reclaim/triage.bash
#
# The script's directory comes from realpath, not the usual cd-and-pwd form: the hooks
# daemon's secret guard refuses to write that form (hooks-daemon issue 739).

scriptDir="$(dirname "$(realpath -- "${BASH_SOURCE[0]}")")"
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
plan_start_log auto
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../../../scripts/lib/go-tool.bash
source "${repoRoot}/scripts/lib/go-tool.bash"

echo "== cargo build trees under ${HOME} =="
# run_go_command execs the built command: the subshell keeps this script running after it.
( run_go_command reclaim build-trees )
echo "== free space on the home filesystem =="
df -h --output=size,used,avail,pcent "${HOME}"
