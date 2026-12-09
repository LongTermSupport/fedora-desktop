#!/usr/bin/env bash
# live-break.bash — Plan 00117 Task 1.4: prove the deployed-checker gate can fail. It alters the
# deployed server checker on the host, runs `vmtest run server-fast-provision`, and demands that
# the run is refused as a HARNESS failure (the gate fires before anything boots, so this takes
# seconds), then restores the checker byte for byte, on any exit. A gate nobody has watched fail
# is a comment.
#
# WHERE TO RUN: on the HOST, after play-vm-test-lab.yml has deployed the checker. No prompt.
# Prints: PASS (and the refusal line) or a [FATAL] line. Usage: live-break.bash [-h|--help]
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

PLAN_USAGE="usage: live-break.bash [-h|--help]  (no prompt: it alters then restores the deployed server checker)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it alters the deployed vmtest checker and runs vmtest' >&2

readonly checker="${HOME}/.local/share/vmtest/guest-acceptance-server.bash"
[[ -f "${checker}" ]] || { printf '[FATAL] %s is not deployed: run play-vm-test-lab.yml first\n' "${checker}" >&2; exit 1; }
backup="$(mktemp)"
out="$(mktemp)"
cp -p "${checker}" "${backup}"
restore() { cp -p "${backup}" "${checker}" && rm -f "${backup}" "${out}"; }
trap restore EXIT
# The unaltered deployed copy must equal the commit's, or a refusal below proves nothing.
original="$(sha256sum "${backup}" | cut -d' ' -f1)"
printf '\n# live-break.bash: deliberately altered\n' >> "${checker}"
altered="$(sha256sum "${checker}" | cut -d' ' -f1)"
if vmtest run server-fast-provision > "${out}" 2>&1; then
  cat "${out}" >&2
  printf '[FATAL] the run SUCCEEDED with an altered checker: the gate did not fire\n' >&2
  exit 1
fi
# Accept only the gate's own refusal naming the altered copy against the commit's copy.
grep -q "differs from the commit under test (stage: harness): deployed ${altered}, commit ${original}" "${out}" \
  || { cat "${out}" >&2; printf '[FATAL] the run failed, but not with the gate refusing the altered checker (a different harness failure, or the deployed copy already differed from the commit)\n' >&2; exit 1; }
grep 'differs from the commit under test' "${out}"
printf 'PASS an altered deployed checker is refused as a harness failure, naming the altered and the commit hashes (the checker is restored on exit)\n'
