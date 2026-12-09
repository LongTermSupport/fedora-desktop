#!/usr/bin/env bash
# rerun-consumer-install.bash — Plan 00242 Task 1.1: the live check of the "Update fedora-desktop"
# launcher. It runs `vmtest run desktop-consumer-install`, whose checker (21 checks) judges that
# the launcher entry is present with the right Exec and Terminal on a consumer box. It prints the
# verdict lines. What it cannot show: that GNOME accepts the entry, that it launches, and whether
# the terminal stays open after run.bash ends; those need a look at a screen.
#
# WHERE TO RUN: on the HOST, after play-vm-test-lab.yml has deployed the 21-check checker. A long
# run (an attended consumer install and its re-run). No prompt.
# Usage: rerun-consumer-install.bash [-h|--help]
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

PLAN_USAGE="usage: rerun-consumer-install.bash [-h|--help]  (no prompt: it runs the desktop-consumer-install scenario)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it runs a vmtest desktop scenario' >&2

out="$(mktemp)"
trap 'rm -f "${out}"' EXIT
vmtest run desktop-consumer-install 2>&1 | tee "${out}" >&2
printf 'verdict lines (record the update-launcher-present result and the run directory):\n'
grep -i 'verdict\|update-launcher-present\|run directory\|runs/' "${out}"
