#!/usr/bin/env bash
# deploy.bash — build Lightning from a ref of LongTermSupport/lightning-lts (by default the tip
# of its branch lts: upstream main plus our commits, holding the lightning-matrix/lightning#111
# thread-freeze fix) as a Flatpak on this machine, and install it into the USER installation as
# org.lightning_matrix.Lightning//lts-local, beside the Flathub build, which stays installed.
# STATE-CHANGING, no root. What a run changes, all at user level:
#   - adds the flathub remote to the user installation if it has none (or enables it);
#   - installs org.flatpak.Builder, and through it the KDE SDK and its extensions, from it;
#   - mirrors lightning-lts (over this checkout's own git/ssh setup for that account) and
#     upstream main into ${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00276/lightning-lts.git,
#     outside the checkout (the builder app is granted that directory read-only); stops unless
#     the ref contains the latest upstream main (nothing is merged here);
#   - stops unless MemAvailable covers the build's limit plus a 4G margin; for the build only,
#     raises the memory limit on Lightning's Flatpak scopes (the build runs under their name)
#     with a runtime systemd drop-in, agent_bus_lightning_build_memory_max from host_vars (32G
#     by default), and removes it however the run ends (issue #463);
#   - only when lts-local is not already the commit built: exports the build to the local
#     Flatpak repository untracked/lightning-local-build/repo (one commit on lts-local); if
#     Lightning is running, first starts the new build from the build dir for 20 s, offscreen,
#     on a throwaway profile (~/.var/app/org.lightning_matrix.Lightning/smoke-start-profile,
#     removed after), and stops, closing nothing, unless it stays up; then closes each team's
#     instance (teamchat-lightning close, built from this checkout: one SIGTERM, an orderly
#     quit, up to 30 s, never killed), recording the teams in
#     untracked/lightning-local-build/closed-lightning-teams.tsv first; then copies
#     ~/.var/app/org.lightning_matrix.Lightning (without cache/) to
#     ~/lightning-data-backups/<stamp>-before-<commit>/, copies a system override of the app to a
#     user override if there is no user one, adds the local user remote lightning-local and
#     installs lts-local from it;
#   - once installed and verified: opens each closed team again from its launcher (gio launch,
#     in a user scope of its own, its output in the journal under the launcher's name), on whichever workspace GNOME gives it, and fails naming any team not running again on the
#     installed commit within 90 s; a team already running is checked, never launched again
#     (a run that ends with teams still recorded, before this reopen or after it failed, runs
#     the reopen once more on the way out); then tags the lightning commit installed/<YYYYMMDD>-<n> (signed) in
#     lightning-lts and pushes the tag, then prunes the repository to the last 3 installs.
#     Lightning is closed only for the data copy, the install and its check.
# --variant upstream (issue #474; deploy-upstream.bash is the one-word form for meta-deploy)
# builds clean upstream main instead, and installs it as upstream-local beside lts-local: the
# same build, with no lightning-lts tag and nothing closed, copied or restarted (a second
# branch deploys into its own directory and an install does not write app data). A bare
# flatpak run, which the team launchers use, keeps starting lts-local; switch.bash moves the
# teams between the two, so a fault is reproduced on clean upstream before it is raised there.
# rollback.bash beside it lists the kept builds and installs one; remove.bash uninstalls the
# build and its remote; app data is never deleted.
#
# WHERE TO RUN: on the HOST, as the desktop user (never sudo), through meta-deploy.bash. It needs
# flatpak, git, go, gio and Python 3, network, read and tag-push access to lightning-lts,
# several GB of disk under untracked/, the desktop session (to close and reopen Lightning), and
# a long while for the first build. It never prompts. With the built commit already installed
# it has nothing to do. A run that cannot close a running Lightning (one that does not quit in
# 30 s, one started from no team launcher, no desktop session) FAILS, never passes, printing
# "<commit> IS BUILT BUT NOT INSTALLED" and the step: quit every Lightning window, then run
# ./CLAUDE/Plan/meta-deploy.bash again (issue #543); that run installs from the cached build. A
# Lightning STARTED during the build runs under the build's limit, not its cap, until it is quit.
#
# --build-only (issue #663): stops after the build legs (step 5 of --check), passing, with the
# build finished in untracked/lightning-local-build/build-dir and recorded in built-commit: no
# export, install, close, data copy, tag or reopen, so no running Lightning is touched (the
# build's own memory drop-in, placed for the build and removed after it, is the one thing it
# sets on the app's scopes). The owner's rule: a build runs while the owner is away, an install
# may wait for a go. A run without the flag, later, finds that build finished and builds
# nothing: it goes on to the export and the install. The cache holds one build: a run of another
# commit (or variant) stops while it holds a finished build its branch never installed (neither
# the deploy now nor a kept build), keeping it, unless --replace-build is given (issue #665). A
# second run, from this checkout or another, stops while one is in the build legs (a lock in
# XDG_RUNTIME_DIR, beside the drop-in's own tree), and a build memory
# drop-in an earlier run left, one that ended with no cleanup, is removed first.
#
# Usage: ./CLAUDE/Plan/00276-lightning-local-build/deploy.bash
#            [--variant lts|upstream] [--ref REF] [--build-only] [--replace-build] [--check]
#            [-y|--yes] [-h|--help]
# Idempotent: yes. A re-run reuses the cached build; with the commit installed it copies and
# installs nothing (and tags it, if an earlier run could not). Each install takes a data copy
# first.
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

PLAN_USAGE="usage: deploy.bash [--variant lts|upstream] [--ref REF] [--build-only] [--replace-build] [--check] [-y|--yes] [-h|--help]
  --build-only  build the Flatpak into the build cache and stop, passing: nothing is installed,
                exported, closed, copied or tagged, and the installed app and every running
                Lightning are untouched. A later run without it builds nothing and installs
  --replace-build
                build even when the cache holds a finished build of another commit (or
                variant) never installed; without it such a run stops and keeps that build
  --variant V   lts (the default): our fork's lts as lts-local; upstream: clean upstream main
                as upstream-local, beside it, closing and tagging nothing
  --ref REF     build this branch, tag or commit of LongTermSupport/lightning-lts instead of
                the tip of lts; it must contain the latest upstream main and the #111 fix
                (not with --variant upstream)
  --check       run every gate a real run runs short of the build and the install (it fetches the
                source mirror and writes the manifest, as a real run does) and print the steps;
                installs, builds, closes and tags nothing, and fails naming any gate it could not run
  -y|--yes      accepted for meta-deploy; this script asks nothing"
plan_mode deploy
plan_parse_common_flags "$@"

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_lightning-local-build.inc.bash
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"

set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
llbVariantArg="lts"
llbRefArg=""
llbBuildOnlyArg=0
while [[ "$#" -gt 0 ]]; do
    case "$1" in
        --build-only)
            llbBuildOnlyArg=1
            shift
            ;;
        --replace-build)
            llbReplaceBuild=1
            shift
            ;;
        --variant)
            if [[ "$#" -lt 2 ]] || [[ ! "$2" =~ ^(lts|upstream)$ ]]; then
                printf '[FATAL] --variant is lts or upstream\n%s\n' "${PLAN_USAGE}" >&2
                exit 2
            fi
            llbVariantArg="$2"
            shift 2
            ;;
        --ref)
            if [[ "$#" -lt 2 ]] || [[ ! "$2" =~ ^[A-Za-z0-9][A-Za-z0-9._/-]*$ ]]; then
                printf '[FATAL] --ref needs a branch, tag or commit name\n%s\n' "${PLAN_USAGE}" >&2
                exit 2
            fi
            llbRefArg="$2"
            shift 2
            ;;
        *)
            printf '[FATAL] unknown argument: %s\n%s\n' "$1" "${PLAN_USAGE}" >&2
            exit 2
            ;;
    esac
done

llb_set_variant "${llbVariantArg}" "${llbRefArg}" || exit 2

plan_require_host "it builds and installs a Flatpak into the desktop user's own installation"
plan_start_log auto

# --check (issue #703) runs every gate a real run runs that neither compiles nor changes the user
# installation or a running Lightning, so it refuses what a real run refuses (llb_check_legs):
# it takes the run lock first (a held one stops it before it writes anything), then fetches the
# mirror, writes the manifest, checks it and the crate list, and runs the build
# legs' gates. No remote is added, nothing is installed, built, closed, copied or tagged.
if [[ "${PLAN_CHECK}" == "1" ]]; then
    llb_check_legs
    if [[ "${llbVariant}" == "upstream" ]]; then
        llb_say "" "==> [--check] variant upstream: ${llbRef} as ${llbBranch}, beside ${llbLtsBranch}. Steps 1-5 as below; then," \
            "    if ${llbBranch} is already that commit: keep the builds, stop, passing; else export, install ${llbAppId}//${llbBranch}," \
            "    check its commit, keep the last ${llbKeepBuilds} builds. Nothing is closed, copied, tagged or restarted;" \
            "    a bare flatpak run keeps starting ${llbLtsBranch} (switch.bash moves the teams)."
    fi
    llb_say "" "==> [--check] the steps a real run takes. Above, --check read steps 1 and 2 and ran the gates of" \
        "    steps 3 to 5; it changed nothing in step 1, 2 or 5 and ran no build; nothing from step 6 on ran:" \
        "    1. add the ${llbFlathubName} remote to the user installation if missing, enable it, check it" \
        "    2. install ${llbBuilderId} from ${llbFlathubName} (user) if missing" \
        "    3. mirror ${llbLtsSlug} into ${llbSrcGit} and fetch upstream main; stop unless ${llbRef}" \
        "       contains upstream main and the #111 fix" \
        "    4. write the manifest of the commit with the lightning source set to the mirror; check it and the crate list" \
        "    5. take ${llbRunLock}, stopping if another run holds it; remove a build drop-in an earlier run left;" \
        "       stop, keeping it, if the build cache holds a build of another commit or variant never installed" \
        "       (the cache line above says which), unless --replace-build;" \
        "       read ${llbBuildMemoryVar} from host_vars (${llbBuildMemoryDefault} by default); stop unless MemAvailable" \
        "       covers it plus 4G; read ${llbBuildDiskVar} (${llbBuildDiskDefault} by default); stop unless the build's" \
        "       filesystem has it free above ostree's ${llbMinFreePercent}% floor, plus ${llbAppDisk} when the user installation shares that" \
        "       filesystem (one device, btrfs subvolumes included), or the floor plus ${llbAppDisk} on the installation's own;" \
        "       place ${llbBuildDropIn} with that MemoryMax;" \
        "       flatpak-builder --user: SDK and extensions from ${llbFlathubName} (user), build; remove the drop-in" \
        "    6. if ${llbBranch} is already that commit: tag it if untagged, prune, stop, passing;" \
        "       export to ${llbRepoDir}; if Lightning runs: start the new build ${llbSmokeSeconds} s on a throwaway" \
        "       profile (stop, closing nothing, unless it stays up), then close each team's instance" \
        "       (recorded in ${llbClosedRecord}); one that cannot be closed FAILS the run, not installed;" \
        "       copy ${llbDataDir} (without cache/) to ${llbBackupRoot}/" \
        "    7. copy the system override to a user override if there is no user one" \
        "    8. add the local user remote ${llbRemote}; install ${llbAppId}//${llbBranch} (user); check its commit" \
        "    9. open each closed team again from its launcher; fail naming any not running the installed commit within 90 s" \
        "   10. tag the commit installed/<YYYYMMDD>-<n> (signed) in ${llbLtsSlug}, push it; keep the last ${llbKeepBuilds} builds" \
        "   --build-only stops after step 5 (and step 5 builds nothing when an earlier run finished this build): no step from 6 on runs"
    llb_check_finish
fi

plan_deploy_leg "tools present" llb_check_tools
plan_deploy_leg "${llbFlathubName} remote at user level" llb_ensure_flathub_user
plan_deploy_leg "${llbBuilderId} installed (user)" llb_install_builder
plan_deploy_leg "fetch ${llbLtsSlug} and upstream main" llb_fetch_source
plan_deploy_leg "${llbRef} contains upstream main and the #111 fix" llb_verify_commit
plan_deploy_leg "write the build manifest" llb_write_manifest
plan_deploy_leg "flatpak-builder reads the manifest as intended" llb_check_manifest
plan_deploy_leg "the crate list matches Cargo.lock" llb_check_crates
llb_build_legs
if [[ "${llbBuildOnlyArg}" == "1" ]]; then
    llb_build_only_stop
    plan_finish
fi
llb_install_legs
plan_finish
