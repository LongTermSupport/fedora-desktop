#!/usr/bin/env bash
# rebuild-base.bash — Plan 00117 Task 3.0: rebuild the desktop base, which the freshness verdict
# refuses ("decision=reinstall ... may not be used"), so the two desktop scenario re-runs queued
# after it (this plan's rerun-desktop.bash and Plan 00242's rerun-consumer-install.bash) have a
# base they may use. It runs `vmtest build-base desktop` and prints a PASS line naming the
# rebuilt base from vmtest's VMTEST-BASE-BUILT marker, or a [FATAL] line.
#
# WHERE TO RUN: on the HOST, after play-vm-test-lab.yml has deployed vmtest. A long run (an
# Anaconda install of the desktop base from verified media, its upgrade and flatten). No prompt.
# Usage: rebuild-base.bash [-h|--help]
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

PLAN_USAGE="usage: rebuild-base.bash [-h|--help]  (no prompt: it runs vmtest build-base desktop)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it builds a vmtest base' >&2

out="$(mktemp)"
trap 'rm -f "${out}"' EXIT
if ! vmtest build-base desktop | tee "${out}" >&2; then
  printf '[FATAL] vmtest build-base desktop failed; its ERROR line above says why\n' >&2
  exit 1
fi
built="$(awk '$1 == "VMTEST-BASE-BUILT" { print }' "${out}")"
if [[ -z "${built}" ]]; then
  printf '[FATAL] vmtest build-base desktop exited 0 but printed no VMTEST-BASE-BUILT line\n' >&2
  exit 1
fi
printf 'PASS: base rebuilt: %s\n' "${built#VMTEST-BASE-BUILT }"
