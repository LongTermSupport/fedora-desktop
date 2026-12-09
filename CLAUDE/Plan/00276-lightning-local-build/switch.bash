#!/usr/bin/env bash
# switch.bash — moves every team's Lightning between the two builds installed side by side
# (issue #474): lts (our fork's lts, flatpak branch lts-local) and upstream (clean upstream main,
# upstream-local). STATE-CHANGING, no root, nothing installed or deleted. It closes each running
# team instance (teamchat-lightning close: one SIGTERM, an orderly quit, never killed), makes the
# chosen branch the one a bare 'flatpak run <app id>' starts (flatpak make-current, which the
# team launchers use), reads that back, and opens each team again from its launcher, failing
# naming any not running on the chosen build within 90 s. A team that cannot be closed FAILS the
# run with nothing switched. App data is shared by both builds and not touched.
# Use: run a fault on upstream first (switch.bash upstream), then come back (switch.bash lts).
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo). Not queued in meta-deploy: it is
# the owner's choice of build, one command. A deploy.bash run puts lts-local back as the one a
# bare flatpak run starts.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/switch.bash lts|upstream [--check] [-y|--yes]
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

PLAN_USAGE="usage: switch.bash lts|upstream [--check] [-y|--yes] [-h|--help]
  lts        our fork's lts (flatpak branch lts-local) for every team
  upstream   clean upstream main (upstream-local) for every team
  --check    report what is installed and print the steps; changes nothing"
plan_mode deploy
plan_parse_common_flags "$@"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
if [[ "$#" -ne 1 ]] || [[ ! "$1" =~ ^(lts|upstream)$ ]]; then
    printf '[FATAL] give the build to switch to: lts or upstream\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi
llb_set_variant "$1" "" || exit 2

plan_require_host "it closes and opens the desktop user's Lightning windows"
plan_start_log auto

if [[ "${PLAN_CHECK}" == "1" ]]; then
    if ! llb_check_tools || ! llb_report_installed; then
        printf '[FAIL] a probe failed under --check; nothing was changed\n' >&2
        exit 1
    fi
    llb_say "" "==> [--check] the steps a real run takes; none of them ran:" \
        "    1. ${llbAppId}//${llbBranch} must be installed (user); read its repository commit" \
        "    2. close each team's instance (recorded in ${llbClosedRecord}); one that cannot be closed FAILS, nothing switched" \
        "    3. flatpak make-current --user ${llbAppId} ${llbBranch}; read back that a bare ${llbAppId} resolves to it" \
        "    4. open each closed team again from its launcher; fail naming any not running that commit within 90 s"
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
plan_deploy_leg "${llbBranch} is installed" llb_switch_target
plan_deploy_leg "close the running Lightning instances" llb_switch_close
plan_deploy_leg "${llbBranch} is the branch a bare flatpak run starts" llb_switch_make_current
plan_deploy_leg "open again the Lightning teams closed" llb_reopen_instances

llbOther="lts"
if [[ "${llbVariant}" == "lts" ]]; then
    llbOther="upstream"
fi
llb_say "" "==> EVERY TEAM'S LIGHTNING NOW RUNS ${llbBranch} (${llbVariant}); app data is shared by both builds" \
    "    back: CLAUDE/Plan/00276-lightning-local-build/switch.bash ${llbOther}"
plan_finish
