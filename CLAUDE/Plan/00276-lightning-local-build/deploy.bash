#!/usr/bin/env bash
# deploy.bash — build Lightning from upstream main (a pinned commit holding the
# lightning-matrix/lightning#111 thread-freeze fix) as a Flatpak on this machine, and install it
# into the USER installation as org.lightning_matrix.Lightning//lts-local, beside the Flathub
# build, which stays installed. STATE-CHANGING, no root. What a run changes, all at user level:
#   - adds the flathub remote to the user installation if it has none (or enables it);
#   - installs org.flatpak.Builder, and through it the KDE SDK and its extensions, from it;
#   - clones upstream and builds into untracked/lightning-local-build/ in this checkout;
#   - for the build only, raises the memory limit on Lightning's Flatpak scopes (the build runs
#     under their name) with a runtime systemd drop-in, agent_bus_lightning_build_memory_max
#     from host_vars (16G by default), and removes it however the run ends (issue #463);
#   - copies ~/.var/app/org.lightning_matrix.Lightning (without cache/) to
#     ~/lightning-data-backups/<stamp>-before-<commit>/ before installing;
#   - copies a system override of the app to a user override, if there is no user one;
#   - adds the local user remote lightning-local and installs the lts-local branch from it.
# remove.bash beside it uninstalls the build and its remote; app data is never deleted.
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), through meta-deploy.bash. It needs
# flatpak, git and Python 3, network, several GB of disk under untracked/, and a long while for
# the first build. Lightning may stay open during the build; the install step refuses while it
# runs (quit it and run again: the build is cached). A Lightning STARTED during the build runs
# under the build's limit, not its cap, until it is quit; the install step then refuses until
# it is, and every later start has the cap.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/deploy.bash
#            [--commit SHA | --latest] [--check] [-y|--yes] [-h|--help]
# Idempotent: yes. A re-run reuses the cached build and reinstalls the same commit; each run
# that installs takes a new data copy.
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

PLAN_USAGE="usage: deploy.bash [--commit SHA | --latest] [--check] [-y|--yes] [-h|--help]
  --commit SHA  build this full 40-character upstream main commit instead of the pinned one;
                it must contain the #111 fix
  --latest      build the current tip of upstream main
  --check       run the read-only probes and print the steps; changes nothing
  -y|--yes      accepted for meta-deploy; this script asks nothing"
plan_mode deploy
plan_parse_common_flags "$@"

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

llbCommitGiven=0
set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
while [[ "$#" -gt 0 ]]; do
    case "$1" in
        --commit)
            if [[ "$#" -lt 2 ]] || [[ ! "$2" =~ ^[0-9a-f]{40}$ ]]; then
                printf '[FATAL] --commit needs a full 40-character lower-case commit id\n%s\n' "${PLAN_USAGE}" >&2
                exit 2
            fi
            llbSha="$2"
            llbCommitGiven=1
            shift 2
            ;;
        --latest)
            llbLatest=1
            shift
            ;;
        *)
            printf '[FATAL] unknown argument: %s\n%s\n' "$1" "${PLAN_USAGE}" >&2
            exit 2
            ;;
    esac
done
if [[ "${llbCommitGiven}" == "1" ]] && [[ "${llbLatest}" == "1" ]]; then
    printf '[FATAL] --commit and --latest are exclusive\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi

plan_require_host "it builds and installs a Flatpak into the desktop user's own installation"
plan_start_log auto

# --check runs the read-only probes as plain calls, never as deploy legs, and stops before any
# change: no remote added, no install, no fetch, no build.
if [[ "${PLAN_CHECK}" == "1" ]]; then
    for llbProbe in llb_check_tools llb_report_flathub_user llb_report_builder llb_report_upstream_tip llb_report_installed; do
        if ! "${llbProbe}"; then
            printf '[FAIL] %s failed under --check; nothing was changed\n' "${llbProbe}" >&2
            exit 1
        fi
    done
    llb_say "" "==> [--check] the steps a real run takes; none of them ran:" \
        "    1. add the ${llbFlathubName} remote to the user installation if missing, enable it, check it" \
        "    2. install ${llbBuilderId} from ${llbFlathubName} (user) if missing" \
        "    3. blobless clone of upstream into ${llbSrcGit}; check the commit is on main and has the #111 fix" \
        "    4. write the manifest of the commit with the lightning source set to it; check it and the crate list" \
        "    5. read ${llbBuildMemoryVar} from host_vars (${llbBuildMemoryDefault} by default); place ${llbBuildDropIn}" \
        "       with that MemoryMax; flatpak-builder --user: SDK and extensions from ${llbFlathubName} (user), build," \
        "       export to ${llbRepoDir}; remove the drop-in (also on failure or a signal)" \
        "    6. refuse while Lightning runs; copy ${llbDataDir} (without cache/) to ${llbBackupRoot}/" \
        "    7. copy the system override to a user override if there is no user one" \
        "    8. add the local user remote ${llbRemote}; install ${llbAppId}//${llbBranch} (user); check its commit"
    plan_finish
fi

plan_deploy_leg "tools present" llb_check_tools
plan_deploy_leg "${llbFlathubName} remote at user level" llb_ensure_flathub_user
plan_deploy_leg "${llbBuilderId} installed (user)" llb_install_builder
plan_deploy_leg "fetch upstream main" llb_fetch_upstream
plan_deploy_leg "the commit is on main and has the #111 fix" llb_verify_commit
plan_deploy_leg "write the build manifest" llb_write_manifest
plan_deploy_leg "flatpak-builder reads the manifest as intended" llb_check_manifest
plan_deploy_leg "the crate list matches Cargo.lock" llb_check_crates
llb_build_legs
plan_deploy_leg "Lightning is not running" llb_check_not_running
plan_deploy_leg "copy the app data aside" llb_backup_data
plan_deploy_leg "the overrides of the app reach ${llbBranch}" llb_sync_overrides
plan_deploy_leg "install ${llbAppId}//${llbBranch} (user)" llb_install
plan_deploy_leg "verify the installed commit" llb_verify

llb_say "" "==> LIGHTNING ${llbSha:0:12} INSTALLED AS ${llbBranch} (user installation)" \
    "    run it:          flatpak run ${llbAppId}//${llbBranch}" \
    "    the Flathub one: flatpak run --system ${llbAppId}//stable" \
    "    a bare 'flatpak run ${llbAppId}' (the team launchers; the menu entry too, unchecked) now starts ${llbBranch}: the user installation wins" \
    "    both builds share ${llbDataDir}; quit one before starting the other" \
    "    data copy taken before this install: ${llbBackupDir:-none, there was no data yet}" \
    "    remove it: CLAUDE/Plan/00276-lightning-local-build/remove.bash (through meta-deploy)"
plan_finish
