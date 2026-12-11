#!/usr/bin/env bash
# restart.bash — every running team's Lightning moved onto the installed build (issue #542).
# STATE-CHANGING, no root, nothing installed or deleted. It asks the installed repository commit
# of the app a bare 'flatpak run <app id>' starts, then teamchat-lightning restart closes each
# running team instance that is NOT on it (one SIGTERM, an orderly quit, never killed; an
# instance already on it is left alone) and opens each again from its launcher, failing naming
# any team not running on that commit within 90 s. A message typed and not sent in an encrypted
# room is lost by the close (a team room's draft survives only in an unencrypted one): the
# command says so before it acts. With --check it only reads: the skew report, which names each
# running team instance CURRENT or SKEW against the installed commit, and changes nothing.
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), in the desktop session. It is the
# owner's choice (it can lose an unsent message), so it is not queued in meta-deploy.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/restart.bash [--check] [-y|--yes] [-h|--help]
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

PLAN_USAGE="usage: restart.bash [--check] [-y|--yes] [-h|--help]
  --check    read only: name each running team instance CURRENT or SKEW against the installed build
  -y|--yes   accepted for meta-deploy; this script asks nothing"
plan_mode deploy
plan_parse_common_flags "$@"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
if [[ "$#" -gt 0 ]]; then
    printf '[FATAL] unknown argument: %s\n%s\n' "$1" "${PLAN_USAGE}" >&2
    exit 2
fi

plan_require_host "it closes and opens the desktop user's Lightning windows"
plan_start_log auto

if [[ "${PLAN_CHECK}" == "1" ]]; then
    if ! llb_check_tools || ! llb_restart_commit; then
        printf '[FAIL] a probe failed under --check; nothing was changed\n' >&2
        exit 1
    fi
    llb_say "" "==> [--check] the skew of every running team instance against the installed build:"
    if ! llb_teamchat_lightning skew --commit "${llbRepoCommit}"; then
        llb_say "    (the failure above is the skew: ${PLAN_SCRIPT_DIR}/restart.bash without --check fixes it)"
    fi
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
plan_deploy_leg "the installed build's repository commit" llb_restart_commit
plan_deploy_leg "close each skewed team instance and open it again on that build" llb_restart_skewed

llb_say "" "==> EVERY RUNNING TEAM INSTANCE RUNS THE INSTALLED BUILD (repository commit ${llbRepoCommit:0:12})"
plan_finish
