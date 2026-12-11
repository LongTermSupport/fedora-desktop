#!/usr/bin/env bash
# rerun-desktop.bash — Plan 00117 Task 3.1: re-run the desktop scenario whose two earlier runs
# used a stale checker, so Plan 00112 Task 2.2's `deployed-extensions-active` rests on a run the
# gate vouched for. It runs `vmtest run desktop-fresh-install` and prints the run's verdict line;
# the run directory it names is the evidence to record.
#
# WHERE TO RUN: on the HOST, after play-vm-test-lab.yml has redeployed the checker. A long run
# (one desktop install and its checks). No prompt.
# Usage: rerun-desktop.bash [-h|--help]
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

PLAN_USAGE="usage: rerun-desktop.bash [-h|--help]  (no prompt: it runs the desktop-fresh-install scenario)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it runs a vmtest desktop scenario' >&2

out="$(mktemp)"
trap 'rm -f "${out}"' EXIT
vmtest run desktop-fresh-install 2>&1 | tee "${out}" >&2
printf 'verdict lines (record the run directory and the deployed-extensions-active result):\n'
grep -i 'verdict\|deployed-extensions-active\|run directory\|runs/' "${out}"
