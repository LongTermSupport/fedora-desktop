#!/usr/bin/env bash
# ccy-release-key.bash — make ccy's own release key, store its private half as the repository
# secret RELEASE_SIGNING_KEY of lts-agentic-ccy, and print its public half on stdout, as one
# allowed_signers line to commit. It is a new key: fedora-desktop's release key is trusted by
# every server under the owner's principal and stays in its own environment (docs/releases.md).
#
# The private half exists only in a directory under /dev/shm (RAM), removed on exit. gh reads it
# on stdin; it is never in argv and never printed.
#
# WHERE TO RUN: on the HOST, as the owner, with gh logged in (it sets a repository secret).
# Usage: ./CLAUDE/Plan/00270-go-repo-split/ccy-release-key.bash [-h|--help]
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

PLAN_USAGE="usage: ccy-release-key.bash [-h|--help]  (no prompt: running it makes the key and sets the secret)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it sets a repository secret with the owner gh login' >&2

readonly repo="LongTermSupport/lts-agentic-ccy"
gh auth status >&2
ramDir="$(TMPDIR=/dev/shm mktemp -d)"
trap 'rm -rf "${ramDir}"' EXIT
umask 077
signer="${ramDir}/signer"
ssh-keygen -q -t ed25519 -N '' -C 'ccy release' -f "${signer}" >&2
gh secret set RELEASE_SIGNING_KEY -R "${repo}" < "${signer}" >&2
printf 'release %s\n' "$(cat "${signer}.pub")"
