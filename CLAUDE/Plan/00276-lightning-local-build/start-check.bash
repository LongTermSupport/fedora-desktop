#!/usr/bin/env bash
# start-check.bash — the start check of the installed Lightning, on its own (issue #593).
# Starts the installed lts-local's cached build offscreen for 20 s on a throwaway profile
# (~/.var/app/org.lightning_matrix.Lightning/smoke-start-profile, removed after), waits for the
# Lightning it started to be gone, and fails on a QML error, an early exit or one left running.
# It installs nothing and never closes, signals or opens a team's Lightning, so it runs with
# Lightning open: unlike deploy.bash, whose start check runs only on the install path, where
# open instances are closed. Prints "a Lightning of the start check outlived it" if one outlives
# the check; the fix of issue #593 is that a passing run prints none.
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), after a deploy.bash run that built
# the installed commit (its build cache is what this starts). Idempotent; changes nothing else.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/start-check.bash [--check] [-y|--yes] [-h|--help]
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

PLAN_USAGE="usage: start-check.bash [--check] [-y|--yes] [-h|--help]
  --check    report what is installed and print the steps; starts nothing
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

plan_require_host "it starts the installed Lightning's cached build on the desktop user's installation"
plan_start_log auto

if [[ "${PLAN_CHECK}" == "1" ]]; then
    if ! llb_check_tools || ! llb_report_installed; then
        printf '[FAIL] a probe failed under --check; nothing was changed\n' >&2
        exit 1
    fi
    llb_say "" "==> [--check] the steps a real run takes; none of them ran:" \
        "    1. find the installed ${llbBranch} commit and its cached build under ${llbWorkDir}; stop if there is none" \
        "    2. start it ${llbSmokeSeconds} s offscreen on a throwaway profile, then stop the Lightning in its sandbox; fail on a QML error," \
        "       an early exit or a Lightning left running. No team instance is closed, signalled or opened"
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
llb_start_check_legs

llb_say "" "==> START CHECK PASSED: the installed ${llbSha:0:12} stayed up ${llbSmokeSeconds} s and left nothing running"
plan_finish
