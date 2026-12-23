#!/usr/bin/env bash
# rollback.bash — list the Lightning builds deploy.bash kept (the last 3 installs, in the local
# Flatpak repository under untracked/lightning-local-build/), and install the one named over the
# installed org.lightning_matrix.Lightning//lts-local. STATE-CHANGING only when a build is
# named; no root. Before installing it copies the app data aside, as deploy.bash does, and it
# refuses while any Lightning runs (quit it first). Nothing is tagged or pruned.
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), by hand: the choice is the
# owner's, so it is never queued in meta-deploy. A later deploy.bash run installs the tip of lts
# again if that is a newer commit, so keep 00276 out of meta-deploy.list until lts is fixed.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/rollback.bash [BUILD] [-h|--help]
#   with no BUILD it lists the kept builds: date, lightning commit, tag, repository commit.
#   BUILD is one of their tags (installed/YYYYMMDD-n, or the running/ tag of a build installed
#   before the build cycle) or repository commits (at least 7 leading characters).
# Idempotent: yes. Naming the build already installed installs it again, after a data copy.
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

PLAN_USAGE="usage: rollback.bash [BUILD] [-h|--help]
  with no BUILD it lists the kept builds; BUILD, a tag or repository commit from that list,
  installs that build"
plan_mode deploy
plan_parse_common_flags "$@"
set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
if [[ "$#" -gt 1 ]]; then
    printf '[FATAL] one build at most, got: %s\n%s\n' "$*" "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

plan_require_host "it reads and changes the user installation of the desktop user"
plan_start_log auto

if [[ "$#" -eq 0 ]] || [[ "${PLAN_CHECK}" == "1" ]]; then
    llb_say "==> the kept builds of ${llbAppId}//${llbBranch}, oldest first:"
    if ! llb_list_kept; then
        printf '[FAIL] could not list the kept builds; nothing was changed\n' >&2
        exit 1
    fi
    llb_say "" "    install one: rollback.bash BUILD (its tag or repository commit)"
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
llb_rollback_legs "$1"
plan_finish
