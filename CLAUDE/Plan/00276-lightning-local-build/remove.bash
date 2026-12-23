#!/usr/bin/env bash
# remove.bash — uninstall the local Lightning build deploy.bash installed: the
# org.lightning_matrix.Lightning//lts-local build in the user installation, and its
# lightning-local remote. STATE-CHANGING, no root. The Flathub build (system), the user flathub
# remote, the builder, the SDK, app data, the data copies in ~/lightning-data-backups, a user
# override deploy.bash copied from the system one, the build cache under
# untracked/lightning-local-build/ and the lightning-lts mirror under
# ${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00276/ are all kept (delete them by hand to
# free their space).
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), through meta-deploy.bash.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/remove.bash [--check] [-y|--yes] [-h|--help]
# Idempotent: yes. With nothing installed it says so and passes.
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

PLAN_USAGE="usage: remove.bash [--check] [-y|--yes] [-h|--help]
  --check       report what is installed and print the steps; changes nothing
  -y|--yes      accepted for meta-deploy; this script asks nothing"
plan_mode deploy
plan_parse_common_flags "$@"
set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
if [[ "$#" -gt 0 ]]; then
    printf '[FATAL] unknown argument: %s\n%s\n' "$1" "${PLAN_USAGE}" >&2
    exit 2
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

plan_require_host "it uninstalls a Flatpak from the user installation of the desktop user"
plan_start_log auto

if [[ "${PLAN_CHECK}" == "1" ]]; then
    if ! llb_check_tools || ! llb_report_installed; then
        printf '[FAIL] a probe failed under --check; nothing was changed\n' >&2
        exit 1
    fi
    llb_say "" "==> [--check] the steps a real run takes; none of them ran:" \
        "    1. flatpak uninstall --user ${llbAppId}//${llbBranch}" \
        "    2. flatpak remote-delete --user ${llbRemote}" \
        "    app data in ${llbDataDir} and the build cache in ${llbWorkDir} are kept"
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
plan_deploy_leg "what is installed" llb_report_installed
plan_deploy_leg "uninstall ${llbBranch} (user)" llb_uninstall

llb_say "" "==> LTS-LOCAL BUILD REMOVED" \
    "    the Flathub build is the only one left: flatpak run ${llbAppId}" \
    "    app data is kept; the build cache is ${llbWorkDir} (delete it by hand to free the space)"
plan_finish
