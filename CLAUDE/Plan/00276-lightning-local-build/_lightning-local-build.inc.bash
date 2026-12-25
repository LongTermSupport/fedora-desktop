# shellcheck shell=bash
#
# _lightning-local-build.inc.bash — the leg logic of deploy.bash and remove.bash (Plan 00276).
# Sourced after _planlib.inc.bash and plan_init; sets no shell options and never exits, except
# llb_check_finish, which ends a --check run in place of plan_finish.
#
# The source is a ref of lightning-lts (by default the tip of its branch lts: upstream main
# plus our commits), which must contain the latest upstream main. The build is Flathub's: that
# commit's own root org.lightning_matrix.Lightning.yaml and crate list, with the lightning
# module's git source pointed at the commit in the local lightning-lts mirror. It is installed
# into the USER installation on its own branch, so the system Flathub install is left as it is.
# Every flatpak call names --user: the Flathub install, its remote and its runtimes may exist
# only at system level, and nothing here relies on them.
#
# The build cycle: a build is exported to the local Flatpak repository (one commit per install
# on branch lts-local) only when it is about to be installed. Once it has installed, the
# lightning commit is tagged installed/<YYYYMMDD>-<n> (signed, pushed to lightning-lts), and
# the repository is pruned to the last three installs, which rollback.bash lists and installs.

unset GIT_DIR GIT_WORK_TREE

# plan_git_cache: the lightning-lts mirror is kept outside the checkout (issue #697).
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_git-cache.inc.bash
source "${PLAN_REPO_ROOT}/CLAUDE/Plan/_git-cache.inc.bash"

readonly llbAppId="org.lightning_matrix.Lightning"
# Two builds, each its own flatpak branch beside the other (issue #474): the variant lts is our
# fork's lts (upstream main plus our commits) on lts-local, the variant upstream is clean
# upstream main on upstream-local. llb_set_variant picks one; llbBranch and llbLedger follow it.
readonly llbLtsBranch="lts-local"
readonly llbUpstreamBranch="upstream-local"
llbVariant="lts"
llbBranch="${llbLtsBranch}"
# 1 (--replace-build) lets a build empty a finished build no install has taken (issue #665).
llbReplaceBuild=0
readonly llbRemote="lightning-local"
readonly llbBuilderId="org.flatpak.Builder"
readonly llbFlathubName="flathub"
# The same .flatpakrepo the Matrix clients play adds at system level.
readonly llbFlathubRepoUrl="https://flathub.org/repo/flathub.flatpakrepo"
# Not readonly: test_build_cycle.py points these at repositories on disk.
llbUpstreamUrl="https://github.com/lightning-matrix/lightning.git"
# lightning-matrix/lightning#111 (opening a thread pins the GUI thread): the upstream fix
# "Follow a thread's newest reply without rebuilding its rows". Every build must contain it.
llbFixSha="4189a7b32ba35e99047eaa9784f30001f1f92381"
# The private repository of our Lightning code. It is reached the way this checkout's origin
# is (llb_lts_url_from), so the ssh host alias there picks the GitHub account and key.
readonly llbLtsSlug="LongTermSupport/lightning-lts"
readonly llbCheckoutSlug="LongTermSupport/fedora-desktop"
readonly llbDefaultRef="lts"
# Clean upstream main, as the source mirror holds it (llb_fetch_source).
readonly llbUpstreamRef="refs/upstream/main"
readonly llbManifestName="org.lightning_matrix.Lightning.yaml"
# The manifest names its crate list by this file name, beside the manifest.
readonly llbCrateListName="cargo-sources.json"
# The build cache: gigabytes, under untracked/ so it is never committed, kept between runs so a
# rebuild reuses the downloads and ccache.
readonly llbWorkDir="${PLAN_REPO_ROOT}/untracked/lightning-local-build"
# A full (not blobless) mirror: flatpak-builder clones the lightning source from it. Kept between
# runs too, but outside the checkout, in the user's cache (plan_git_cache): a repository under
# untracked/ is a nested .git that keeps a worktree from being removed (issue #697).
llbSrcGit="$(plan_git_cache lightning-lts.git)" || return 1
readonly llbSrcGit
# The builder is a Flatpak app: it reads the mirror through this grant, whatever its own
# filesystem permissions are.
llbSrcGitGrant="--filesystem=$(dirname "${llbSrcGit}"):ro"
readonly llbSrcGitGrant
readonly llbSourceUrl="file://${llbSrcGit}"
readonly llbStateDir="${llbWorkDir}/flatpak-builder-state"
readonly llbBuildDir="${llbWorkDir}/build-dir"
# What the build directory holds when a build finished there: "<flatpak branch> <commit>". Both
# variants build into the one directory, so the branch is part of it. Written when a build
# succeeds, removed before any build starts and checked beside the directory itself (issue #663):
# a later run, an install after a build-only run included, then exports that build and builds
# nothing.
readonly llbBuiltRecord="${llbWorkDir}/built-commit"
# flock(1) on this file keeps a second run out of the build legs (llb_lock_run). It is the user's,
# not the checkout's: the build's drop-in (llbBuildDropIn) is in XDG_RUNTIME_DIR, which every
# checkout of this user shares.
readonly llbRunLock="${XDG_RUNTIME_DIR:-}/lightning-local-build.lock"
llbRunLockFd=""
readonly llbRepoDir="${llbWorkDir}/repo"
# The installed builds kept in llbRepoDir, oldest first: date, lightning commit, repository
# commit, tag. Rewritten after each prune to the ones still in the repository.
readonly llbLedgerLts="${llbWorkDir}/installed-builds.tsv"
readonly llbLedgerUpstream="${llbWorkDir}/installed-builds-upstream.tsv"
llbLedger="${llbLedgerLts}"
# The teams whose Lightning a run closed for an install, each with its launcher, until they are
# opened again (teamchat-lightning close and reopen).
readonly llbClosedRecord="${llbWorkDir}/closed-lightning-teams.tsv"
# The smoke start's throwaway profile, a folder under the app's data (the sandbox sees it at
# the same path), and how long the new build must stay up there before any window is closed.
readonly llbSmokeName="smoke-start-profile"
# LLB_SMOKE_SECONDS shortens the wait for the plan's own tests, which run the real legs.
readonly llbSmokeSeconds="${LLB_SMOKE_SECONDS:-20}"
# Lightning's own log of the smoke start (--log-file), and the lines in it that fail the check:
# a QML file that did not load or threw.
readonly llbSmokeLogName="smoke-start.log"
readonly llbSmokeErrors='QQmlApplicationEngine failed|qrc:/[^ ]*: (ReferenceError|TypeError)|module ".*" is not installed'
llbSmokeLog=""
# A start-check Lightning still running after it (out of the signal's reach) is sent TERM, then
# KILL, each followed by up to llbSmokeReapSteps looks 0.2 s apart. llbProc is where processes
# are read.
llbSmokeReapSteps=25
# The start check's flatpak client is given up to llbSmokeGraceSteps looks 0.2 s apart to end
# once its Lightning has been stopped, before it is sent TERM itself.
llbSmokeGraceSteps=50
llbProc="/proc"
readonly llbKeepBuilds=3
readonly llbChecker="${PLAN_SCRIPT_DIR}/_lightning-local-build-manifest-check.py"
readonly llbBackupRoot="${HOME}/lightning-data-backups"
readonly llbDataDir="${HOME}/.var/app/${llbAppId}"
readonly llbSystemOverride="/var/lib/flatpak/overrides/${llbAppId}"
readonly llbUserOverride="${XDG_DATA_HOME:-${HOME}/.local/share}/flatpak/overrides/${llbAppId}"
# The build's memory limit (issue #463). `flatpak build`, which flatpak-builder runs for each
# build command, puts the build in a scope named app-flatpak-<app id>-<instance>.scope, the
# same name a running Lightning gets, so Plan 00268's cap (the drop-in agent-bus-memory-cap.conf
# in ~/.config/systemd/user/app-flatpak-<app id>-.scope.d/) caps the build too. For the build
# only, a drop-in of another name in the RUNTIME unit dir raises the limit: systemd applies
# differently named drop-ins in lexicographic order whatever their directory, so this name must
# sort after the cap's. Under $XDG_RUNTIME_DIR it cannot outlive a reboot.
readonly llbBuildMemoryVar="agent_bus_lightning_build_memory_max"
readonly llbBuildMemoryDefault="32G"
# The build needs its limit free in MemAvailable, plus this margin for the desktop.
readonly llbMemoryMarginKib=$((4 * 1024 * 1024))
llbMeminfo="/proc/meminfo"
readonly llbCapMemoryVar="agent_bus_lightning_memory_max"
readonly llbBuildDropInName="zz-lightning-local-build-memory.conf"
readonly llbBuildDropInDir="${XDG_RUNTIME_DIR:-}/systemd/user/app-flatpak-${llbAppId}-.scope.d"
readonly llbBuildDropIn="${llbBuildDropInDir}/${llbBuildDropInName}"
readonly llbBuildMemoryFile="${llbWorkDir}/build-memory-max"
# The build's free disk. flatpak build-export and flatpak install write through ostree, which
# refuses to leave its filesystem under min-free-space-percent (ostree's default 3%, which these
# repositories keep; the check assumes it), so a build that fits but leaves less fails at the
# export, after the whole build. The run stops first unless the work dir's filesystem holds that
# floor plus the space the build needs (host_vars; a build's peak, its module trees, is gone by
# the time it ends, so it is declared, not measured), plus the installed app when the user
# installation shares that filesystem; on a filesystem of its own, the installation needs the
# floor plus the app.
readonly llbBuildDiskVar="agent_bus_lightning_build_disk_free"
readonly llbBuildDiskDefault="40G"
readonly llbBuildDiskFile="${llbWorkDir}/build-disk-free"
readonly llbMinFreePercent=3
readonly llbAppDisk="4G"
readonly llbUserFlatpakDir="${XDG_DATA_HOME:-${HOME}/.local/share}/flatpak"
# Each build writes a log of its full output; the newest llbKeepBuildLogs are kept.
readonly llbKeepBuildLogs=5
# systemd's SD_MESSAGE_UNIT_OUT_OF_MEMORY: a unit's processes were killed by the kernel OOM killer.
readonly llbOomMessageId="fe6faa94e7774663a0da52717891d8ef"

# Set by the orchestrator's argument parse.
llbRef="${llbDefaultRef}"
# Set by the legs.
llbLtsUrl=""
llbSha=""
llbUpstreamSha=""
llbRepoCommit=""
llbTag=""
llbManifestDir=""
llbBuildLog=""
llbBackupDir=""
llbBuildMemoryMax=""
llbInstalledIsBuilt=0
llbInstalledFrom=0
llbWaitingState=""
llbWaitingBranch=""
llbWaitingSha=""
llbReopenRan=0
llbInstallState=""

# llb_set_variant <lts|upstream> [ref]: which build this run makes. lts takes the ref given or
# the tip of lts; upstream is always clean upstream main and takes no ref.
llb_set_variant() {
    case "$1" in
        lts)
            llbVariant="lts"
            llbBranch="${llbLtsBranch}"
            llbLedger="${llbLedgerLts}"
            llbRef="${2:-${llbDefaultRef}}"
            ;;
        upstream)
            if [[ -n "${2:-}" ]]; then
                llb_fail "[FAIL] --ref and --variant upstream together: the upstream variant is always upstream main"
                return 1
            fi
            llbVariant="upstream"
            llbBranch="${llbUpstreamBranch}"
            llbLedger="${llbLedgerUpstream}"
            llbRef="${llbUpstreamRef}"
            ;;
        *)
            llb_fail "[FAIL] --variant '$1': it is lts or upstream"
            return 1
            ;;
    esac
}

# The run report is the payload of a plan script (R13): progress to stdout, failures to stderr.
llb_say() {
    printf '%s\n' "$@"
}

llb_fail() {
    printf '%s\n' "$@" >&2
}

# llb_last_lines <n> <line>...: the last n lines given, or all of them when there are fewer, on
# stderr. ("${a[@]: -n}" expands to nothing when the array is shorter than n.)
llb_last_lines() {
    local n="$1"
    shift
    if [[ "$#" -gt "${n}" ]]; then
        shift "$(($# - n))"
    fi
    if [[ "$#" -gt 0 ]]; then
        printf '%s\n' "$@" >&2
    fi
}

# llb_has_line <text> <line>: is <line> one whole line of <text>?
llb_has_line() {
    grep -Fxq -- "$2" <<<"$1"
}

llb_user_remotes() {
    flatpak remotes --user --columns=name
}

llb_user_app_refs() {
    flatpak list --user --app --columns=ref
}

llb_check_tools() {
    local tool missing=0
    if [[ "${EUID}" -eq 0 ]]; then
        llb_fail "[FAIL] run this as your own user, not root: everything goes into the user installation"
        return 1
    fi
    for tool in flatpak git python3 awk grep find cp cmp tee uname systemctl journalctl ansible flock; do
        if ! command -v "${tool}" >/dev/null; then
            llb_fail "[FAIL] ${tool} is not on PATH"
            missing=1
        fi
    done
    if [[ ! -x "${llbChecker}" ]]; then
        llb_fail "[FAIL] ${llbChecker} is missing or not executable"
        missing=1
    fi
    [[ "${missing}" -eq 0 ]]
}

# Read-only, for --check: a real run adds the user flathub remote if it is missing.
llb_report_flathub_user() {
    local remotes
    remotes="$(llb_user_remotes)"
    if llb_has_line "${remotes}" "${llbFlathubName}"; then
        llb_say "    the user installation has the ${llbFlathubName} remote"
    else
        llb_say "    the user installation has no enabled ${llbFlathubName} remote; a real run adds it from ${llbFlathubRepoUrl}"
    fi
}

# The SDK, its extensions and the builder all come from flathub into the USER installation, so
# the user installation needs its own flathub remote: a system-only one (the usual Fedora setup,
# and what the Matrix clients play makes) is not used by a --user install. --if-not-exists leaves
# an existing user remote alone, so an existing but disabled one is enabled, then checked.
llb_ensure_flathub_user() {
    flatpak remote-add --user --if-not-exists "${llbFlathubName}" "${llbFlathubRepoUrl}"
    flatpak remote-modify --user --enable "${llbFlathubName}"
    if ! llb_has_line "$(llb_user_remotes)" "${llbFlathubName}"; then
        llb_fail "[FAIL] the user installation still lists no enabled ${llbFlathubName} remote after adding it"
        return 1
    fi
    llb_say "    the user installation has the ${llbFlathubName} remote"
}

# Read-only: whether the builder is present, for --check.
llb_report_builder() {
    if llb_has_line "$(flatpak list --user --app --columns=application)" "${llbBuilderId}"; then
        llb_say "    ${llbBuilderId} is installed (user)"
    else
        llb_say "    ${llbBuilderId} is not installed (user); a real run installs it from ${llbFlathubName}"
    fi
}

llb_report_installed() {
    local ref
    ref="${llbAppId}/$(uname -m)/${llbBranch}"
    if llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        llb_say "    ${ref} is installed (user):"
        flatpak info --user "${llbAppId}//${llbBranch}"
    else
        llb_say "    ${ref} is not installed (user)"
    fi
}

# Installed from the USER flathub remote. Its runtime comes from either installation: a user
# app may run on a system runtime, and a missing one is pulled from the user remote.
llb_install_builder() {
    local ref
    ref="${llbBuilderId}/$(uname -m)/stable"
    flatpak install --user --noninteractive --or-update "${llbFlathubName}" "app/${ref}"
    if ! llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        llb_fail "[FAIL] ${ref} is not in the user installation after installing it"
        return 1
    fi
}

# llb_lts_url_from <origin url>: prints lightning-lts's URL in the form of this checkout's
# origin, so the fetch uses the same ssh host alias, and so the same GitHub account and key.
llb_lts_url_from() {
    local base="${1%.git}"
    if [[ "${base}" != *[:/]"${llbCheckoutSlug}" ]]; then
        llb_fail "[FAIL] this checkout's origin is '$1', not ${llbCheckoutSlug}: ${llbLtsSlug} is fetched the way" \
            "       that origin is (its ssh host picks the GitHub account), so it cannot be found from here"
        return 1
    fi
    printf '%s\n' "${base%"${llbCheckoutSlug}"}${llbLtsSlug}.git"
}

llb_resolve_lts_url() {
    local origin top
    if [[ -n "${llbLtsUrl}" ]]; then
        return 0
    fi
    # shellcheck source-path=SCRIPTDIR source=../../../scripts/lib/checked-top.bash
    if ! top="$(source "${PLAN_REPO_ROOT}/scripts/lib/checked-top.bash" && cd -- "${PLAN_REPO_ROOT}" && checked_top "plan 00276")" \
        || ! origin="$(git -C "${top}" remote get-url origin)"; then
        llb_fail "[FAIL] this checkout is not its own work tree's top level or has no origin remote, so the URL of ${llbLtsSlug} cannot be derived"
        return 1
    fi
    llbLtsUrl="$(llb_lts_url_from "${origin}")" || return 1
}

llb_lts_access_hint() {
    printf '%s' "${llbLtsSlug} is private: this user needs the ssh key of a GitHub account that can read it, through the host in ${llbLtsUrl} (the one this checkout's origin uses)"
}

# A full fetch mirror of lightning-lts (every branch and tag, pruned to the remote's, so a tag
# made locally by a run whose push failed is dropped), then upstream main as refs/upstream/main.
llb_fetch_source() {
    local old="${llbWorkDir}/lightning-lts.git" part="${llbSrcGit}.partial" mirror=""
    mkdir -p "${llbWorkDir}" || return 1
    llb_resolve_lts_url || return 1
    # A mirror an earlier run kept in the checkout moves to the user's cache once (issue #697).
    # The two may be on different filesystems, where a move is a copy then a delete, so the copy
    # goes to a temporary name beside the mirror and only a complete one is renamed into place:
    # an interrupted run leaves no partial mirror that the next run would take as present. The
    # old one is removed only once the mirror is in place (and left over then, it is removed).
    if [[ -d "${old}" ]]; then
        if [[ ! -e "${llbSrcGit}" ]]; then
            rm -rf -- "${part}" || return 1
            cp -a -- "${old}" "${part}" || return 1
            mv -T -- "${part}" "${llbSrcGit}" || return 1
            llb_say "    moved the lightning-lts mirror out of the checkout, to ${llbSrcGit}"
        fi
        rm -rf -- "${old}" || return 1
    fi
    if [[ ! -d "${llbSrcGit}" ]]; then
        # The path is assigned before git runs: a failing plan_git_cache inside git's own
        # arguments would hand it an empty path, which set -e does not stop.
        if ! mirror="$(plan_git_cache lightning-lts.git)" || ! git init --quiet --bare "${mirror}"; then
            return 1
        fi
        git --git-dir="${llbSrcGit}" remote add --mirror=fetch origin "${llbLtsUrl}" || return 1
    fi
    # --git-dir names the mirror itself, in every call: git never looks above it for another one.
    if ! git --git-dir="${llbSrcGit}" rev-parse --git-dir >/dev/null; then
        llb_fail "[FAIL] ${llbSrcGit} is not a git repository; move it away and run this again"
        return 1
    fi
    git --git-dir="${llbSrcGit}" remote set-url origin "${llbLtsUrl}" || return 1
    if ! git --git-dir="${llbSrcGit}" fetch --quiet --prune origin; then
        llb_fail "[FAIL] could not fetch ${llbLtsUrl}. $(llb_lts_access_hint)."
        return 1
    fi
    if ! git --git-dir="${llbSrcGit}" fetch --quiet "${llbUpstreamUrl}" "+refs/heads/main:refs/upstream/main"; then
        llb_fail "[FAIL] could not fetch upstream main from ${llbUpstreamUrl}"
        return 1
    fi
    llbUpstreamSha="$(git --git-dir="${llbSrcGit}" rev-parse --verify "refs/upstream/main^{commit}")" || return 1
    if ! llbSha="$(git --git-dir="${llbSrcGit}" rev-parse --verify --quiet "${llbRef}^{commit}")"; then
        llb_fail "[FAIL] '${llbRef}' is not a branch, tag or commit of ${llbLtsSlug}"
        return 1
    fi
    llb_say "    building ${llbLtsSlug} ${llbRef} at ${llbSha}; upstream main is at ${llbUpstreamSha}"
}

# Nothing is merged here: the ref must already hold upstream main, and the #111 fix.
# The upstream gate of the lts variant. lts must hold the floor its own docs/last-resync.txt
# records (the lines upstream_sha=<40 hex> and upstream_date=<ISO 8601 with offset>, written in
# the commit that moves lts), and that floor may
# not be more than three days older than live upstream main; live main being ahead of the floor is
# a warning, never a stop. A marker that is missing, unreadable or names no sha or no date stops
# the run: the gate fails closed.
llb_marker_value() {
    local key="$1" line
    while IFS= read -r line; do
        if [[ "${line}" == "${key}="* ]]; then
            printf '%s\n' "${line#"${key}="}"
            return 0
        fi
    done <<<"$2"
}

llb_verify_floor() {
    local marker="docs/last-resync.txt" text floor floorDate floorEpoch floorCommitEpoch floorAuthorEpoch mainEpoch behind
    if ! text="$(git --git-dir="${llbSrcGit}" show "${llbSha}:${marker}" 2>&1)"; then
        llb_fail "[FAIL] ${llbLtsSlug} ${llbRef} (${llbSha}) has no readable ${marker}: ${text}" \
            "       Nothing is built: the Lightning seat writes it (upstream sha and date) in the commit that moves lts."
        return 1
    fi
    floor="$(llb_marker_value upstream_sha "${text}")"
    floorDate="$(llb_marker_value upstream_date "${text}")"
    if [[ ! "${floor}" =~ ^[0-9a-f]{40}$ ]]; then
        llb_fail "[FAIL] ${marker} at ${llbSha} has no upstream_sha=<40 hex digits> line; nothing is built."
        return 1
    fi
    if [[ ! "${floorDate}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(Z|[+-][0-9]{2}:[0-9]{2})$ ]] ||
        ! floorEpoch="$(date -u -d "${floorDate}" +%s 2>/dev/null)"; then
        llb_fail "[FAIL] ${marker} at ${llbSha} has no upstream_date=<ISO 8601 commit date with offset> line; nothing is built."
        return 1
    fi
    if ! git --git-dir="${llbSrcGit}" cat-file -e "${floor}^{commit}" 2>/dev/null; then
        llb_fail "[FAIL] the floor ${floor} in ${marker} is not a commit of the ${llbLtsSlug} mirror; nothing is built."
        return 1
    fi
    if ! git --git-dir="${llbSrcGit}" merge-base --is-ancestor "${floor}" "${llbSha}"; then
        llb_fail "[FAIL] ${llbLtsSlug} ${llbRef} (${llbSha}) does not contain the floor ${floor} (${marker})." \
            "       Nothing is built: the Lightning seat merges upstream main into lts in ${llbLtsSlug}, then this runs again."
        return 1
    fi
    if ! git --git-dir="${llbSrcGit}" merge-base --is-ancestor "${floor}" "${llbUpstreamSha}"; then
        llb_fail "[FAIL] the floor ${floor} in ${marker} is not a commit of upstream main ${llbUpstreamSha}; nothing is built."
        return 1
    fi
    if ! floorCommitEpoch="$(git --git-dir="${llbSrcGit}" log -1 --format=%ct "${floor}")" ||
        ! floorAuthorEpoch="$(git --git-dir="${llbSrcGit}" log -1 --format=%at "${floor}")" ||
        ! mainEpoch="$(git --git-dir="${llbSrcGit}" log -1 --format=%ct "${llbUpstreamSha}")"; then
        llb_fail "[FAIL] git could not read the commit times of the floor ${floor} and upstream main in the ${llbLtsSlug} mirror; nothing is built."
        return 1
    fi
    if [[ "${floorEpoch}" != "${floorCommitEpoch}" && "${floorEpoch}" != "${floorAuthorEpoch}" ]]; then
        llb_fail "[FAIL] upstream_date ${floorDate} in ${marker} disagrees with the commit time of the floor ${floor}; nothing is built."
        return 1
    fi
    if ((mainEpoch - floorCommitEpoch > 3 * 86400)); then
        llb_fail "[FAIL] the floor ${floor} is more than 3 days older than live upstream main ${llbUpstreamSha}." \
            "       Nothing is built: the Lightning seat merges upstream main into lts and moves the floor, then this runs again."
        return 1
    fi
    if ! behind="$(git --git-dir="${llbSrcGit}" rev-list --count "${llbUpstreamSha}" "^${llbSha}")"; then
        llb_fail "[FAIL] git could not count the upstream main commits ${llbLtsSlug} lacks; nothing is built."
        return 1
    fi
    if ((behind > 0)); then
        llb_say "    [WARN] lts is ${behind} commits behind live upstream main (floor ${floor}); going on."
    fi
}

llb_verify_commit() {
    local subject
    if [[ "${llbVariant}" == "lts" ]]; then
        llb_verify_floor || return 1
    fi
    if ! git --git-dir="${llbSrcGit}" merge-base --is-ancestor "${llbFixSha}" "${llbSha}"; then
        llb_fail "[FAIL] ${llbSha} lacks the #111 fix ${llbFixSha}; it would freeze the same way"
        return 1
    fi
    subject="$(git --git-dir="${llbSrcGit}" log -1 --format='%cI %s' "${llbSha}")" || return 1
    llb_say "    ${llbSha} contains upstream main and the #111 fix: ${subject}"
}

# The commit's own manifest, with the lightning module's single git source rewritten to the
# local lightning-lts mirror + commit (the tag and the release checker dropped): the private
# repository is fetched once, by the run, and flatpak-builder clones the mirror on disk. The edit is checked twice: awk must
# replace exactly one source, and flatpak-builder's own parse must show exactly that source.
llb_write_manifest() {
    local tmp count
    llbManifestDir="${llbWorkDir}/manifest-${llbSha}"
    mkdir -p "${llbManifestDir}"
    git --git-dir="${llbSrcGit}" show "${llbSha}:${llbCrateListName}" >"${llbManifestDir}/${llbCrateListName}"
    git --git-dir="${llbSrcGit}" show "${llbSha}:${llbManifestName}" >"${llbManifestDir}/upstream.yaml"
    tmp="$(mktemp "${llbManifestDir}/.${llbManifestName}.XXXXXX")"
    awk -v url="${llbSourceUrl}" -v sha="${llbSha}" '
        /^  - name: / { inMod = ($0 == "  - name: lightning"); skipping = 0 }
        skipping && /^        / { next }
        skipping { skipping = 0 }
        inMod && $0 == "      - type: git" {
            print $0
            print "        url: " url
            print "        commit: " sha
            n++
            skipping = 1
            next
        }
        { print }
        END { print n + 0 > "/dev/stderr" }
    ' "${llbManifestDir}/upstream.yaml" >"${tmp}" 2>"${llbManifestDir}/.replaced"
    count="$(<"${llbManifestDir}/.replaced")"
    if [[ "${count}" != "1" ]]; then
        llb_fail "[FAIL] expected to rewrite one git source in the lightning module, rewrote '${count}'"
        return 1
    fi
    mv "${tmp}" "${llbManifestDir}/${llbManifestName}"
    llb_say "    manifest: ${llbManifestDir}/${llbManifestName}"
}

llb_builder() {
    flatpak run --user "${llbSrcGitGrant}" "${llbBuilderId}" "$@"
}

llb_check_manifest() {
    local parsed="${llbManifestDir}/show-manifest.json"
    llb_builder --show-manifest "${llbManifestDir}/${llbManifestName}" >"${parsed}"
    "${llbChecker}" manifest "${llbSourceUrl}" "${llbSha}" "${parsed}"
}

# The crate list must match Cargo.lock, or the offline cargo build fails an hour in. The
# commit's own checker does the comparison.
llb_check_crates() {
    local upstreamChecker="${llbManifestDir}/check-crates.py"
    local lockFile="${llbManifestDir}/Cargo.lock"
    git --git-dir="${llbSrcGit}" show "${llbSha}:rust/Cargo.lock" >"${lockFile}"
    git --git-dir="${llbSrcGit}" show "${llbSha}:packaging-ci/tests/test-cargo-sources-lock.py" >"${upstreamChecker}"
    "${llbChecker}" crates "${upstreamChecker}" "${lockFile}" "${llbManifestDir}/${llbCrateListName}"
}

# The build's legs, called by deploy.bash as one top-level statement (and by
# test_build_memory_limit.py). The removal is registered before anything is placed, so every
# way out of the run (a failed leg, a signal) takes the build's drop-in away.
llb_build_legs() {
    # The drop-in, the record and the build directory are one per work dir: a second run waits
    # for none of them, it stops (issue #665). A failed leg ends the process, which frees the lock.
    plan_deploy_leg "no other run is in the build legs (${llbRunLock})" llb_lock_run
    # A run ended by SIGKILL or a power cut ran no cleanup; its drop-in goes first (issue #665).
    plan_deploy_leg "no build memory limit left by an earlier run" llb_build_limit_clear_stale
    # A rerun after an install whose later legs failed (the tag, the prune) builds nothing: the
    # install legs find the build current and run only those legs.
    plan_deploy_leg "is ${llbSha:0:12} already installed" llb_read_installed
    if [[ "${llbInstalledIsBuilt}" == "1" ]]; then
        llb_say "    ${llbSha:0:12} is installed already: no build"
        llb_unlock_run
        return 0
    fi
    if llb_build_finished; then
        llb_say "    ${llbSha:0:12} is already built (${llbBuildDir}, from an earlier run): no build"
        llb_unlock_run
        return 0
    fi
    plan_deploy_leg "no finished build waiting for its install is lost" llb_check_waiting_build
    plan_on_cleanup llb_build_limit_remove
    plan_deploy_leg "the build's memory limit (${llbBuildMemoryVar})" llb_read_build_memory_max
    plan_deploy_leg "that much memory is free" llb_check_free_memory
    plan_deploy_leg "the build's free disk (${llbBuildDiskVar})" llb_read_build_disk_free
    plan_deploy_leg "that much disk is free" llb_check_free_disk
    plan_deploy_leg "build ${llbSha:0:12} (long the first time)" llb_build
    llb_unlock_run
}

# deploy.bash --check (issue #703): every gate a real run runs that neither compiles nor changes
# the user installation, the Flatpak scopes of Lightning or a running Lightning. They run as the
# same deploy legs, so a ref the real run refuses is refused here with the same words. It takes
# the run lock before anything else, so a held lock stops it before it writes anything. It fetches
# the lightning-lts mirror (a cache outside the checkout) and writes the manifest and the
# host_vars reads into the work dir, as a real run does; the flathub remote, the builder and a
# stale build drop-in are read, never changed. A gate it cannot run is named [NOT RUN], and
# llb_check_finish then fails the run instead of claiming all legs OK.
llbCheckNotRun=""

llb_not_run() {
    llb_fail "[NOT RUN] $1: $2"
    llbCheckNotRun="${llbCheckNotRun}${llbCheckNotRun:+, }$1"
}

llb_check_legs() {
    local apps
    # The run lock comes first, unlike a real run: a --check during a real build would otherwise
    # move the mirror and rewrite the manifest under the run that holds it. It is held through
    # the build gates; a failed leg ends the process, which frees it.
    plan_deploy_leg "no other run is in the build legs (${llbRunLock})" llb_lock_run
    plan_deploy_leg "tools present" llb_check_tools
    plan_deploy_leg "[--check] the ${llbFlathubName} remote at user level (read, never added)" llb_report_flathub_user
    plan_deploy_leg "[--check] ${llbBuilderId} (read, never installed)" llb_report_builder
    plan_deploy_leg "[--check] what is installed" llb_report_installed
    plan_deploy_leg "fetch ${llbLtsSlug} and upstream main" llb_fetch_source
    plan_deploy_leg "${llbRef} contains upstream main and the #111 fix" llb_verify_commit
    plan_deploy_leg "write the build manifest" llb_write_manifest
    apps="$(flatpak list --user --app --columns=application)"
    if llb_has_line "${apps}" "${llbBuilderId}"; then
        plan_deploy_leg "flatpak-builder reads the manifest as intended" llb_check_manifest
    else
        llb_not_run "flatpak-builder reads the manifest as intended" \
            "${llbBuilderId} is not installed (user), and only a real run installs it"
    fi
    plan_deploy_leg "the crate list matches Cargo.lock" llb_check_crates
    llb_check_build_gates
}

# The gates of llb_build_legs, in its order, short of placing the drop-in and building. The run
# lock they start with is already held: llb_check_legs took it first.
llb_check_build_gates() {
    plan_deploy_leg "[--check] no build memory limit left by an earlier run (read, never removed)" llb_report_stale_limit
    plan_deploy_leg "is ${llbSha:0:12} already installed" llb_read_installed
    if [[ "${llbInstalledIsBuilt}" == "1" ]]; then
        llb_say "    ${llbSha:0:12} is installed already: a real run builds nothing"
        llb_unlock_run
        return 0
    fi
    if llb_build_finished; then
        llb_say "    ${llbSha:0:12} is already built (${llbBuildDir}): a real run builds nothing"
        llb_unlock_run
        return 0
    fi
    plan_deploy_leg "[--check] the build cache" llb_report_waiting_build
    plan_deploy_leg "no finished build waiting for its install is lost" llb_check_waiting_build
    plan_deploy_leg "the build memory limit (${llbBuildMemoryVar})" llb_with_ansible_writing llb_read_build_memory_max
    plan_deploy_leg "that much memory is free" llb_check_free_memory
    plan_deploy_leg "the free disk the build needs (${llbBuildDiskVar})" llb_with_ansible_writing llb_read_build_disk_free
    plan_deploy_leg "that much disk is free" llb_check_free_disk
    llb_say "    [--check] the build itself is not run: it compiles"
    llb_unlock_run
}

# The host_vars reads are an ad-hoc copy of the value into a file in the work dir. Under
# --check, plan_ansible_adhoc passes --check, the copy only pretends, and no value arrives, so
# the memory and disk gates could not run: here the copy writes. The local array shadows the
# library one for this call and the calls it makes, and only for them. (-x tells shellcheck the
# library reads it; bash passes no array to a child process, so it changes nothing else.)
llb_with_ansible_writing() {
    local -x PLAN_CHECK_ARGS=()
    "$@"
}

llb_report_stale_limit() {
    if [[ -e "${llbBuildDropIn}" ]]; then
        llb_say "    an earlier run left the build memory limit ${llbBuildDropIn} in place; a real run removes it first"
    fi
}

# llb_check_finish: the end of a --check run, which it ends as plan_finish does. With a gate not
# run it fails, naming it, and never prints all legs OK.
llb_check_finish() {
    if [[ -n "${llbCheckNotRun}" ]]; then
        llb_fail "" "==> NOT OK under --check: not run here: ${llbCheckNotRun}. A real run runs them; nothing was changed."
        llb_say "==> run log: ${PLAN_RUN_LOG}"
        exit 1
    fi
    plan_finish
}

# llb_lock_run: takes the work dir's run lock, without waiting. It is held only through the build
# legs: the install legs reopen Lightning, which would inherit the descriptor and keep it.
llb_lock_run() {
    if [[ -z "${XDG_RUNTIME_DIR:-}" ]] || [[ ! -d "${XDG_RUNTIME_DIR}" ]]; then
        llb_fail "[FAIL] XDG_RUNTIME_DIR names no directory: the run lock and the build's memory drop-in live there"
        return 1
    fi
    exec {llbRunLockFd}>>"${llbRunLock}" || return 1
    if ! flock --nonblock "${llbRunLockFd}"; then
        llb_fail "[FAIL] another run holds ${llbRunLock}: it is building, or deciding whether to, from this or" \
            "       another checkout. Wait for it to end; this run changed nothing."
        return 1
    fi
}

llb_unlock_run() {
    exec {llbRunLockFd}>&-
}

# A K, M or G size (powers of 1024) in KiB, printed; the caller has checked its form.
llb_size_kib() {
    local number="${1%[KMG]}" factor
    case "${1: -1}" in
        K) factor=1 ;;
        M) factor=1024 ;;
        G) factor=$((1024 * 1024)) ;;
        *) llb_fail "[FAIL] unexpected unit in the size ${1}"; return 1 ;;
    esac
    printf '%s\n' "$((10#${number} * factor))"
}

llb_read_build_disk_free() {
    mkdir -p "${llbWorkDir}" || return 1
    rm -f "${llbBuildDiskFile}" || return 1
    plan_ansible_adhoc localhost -m ansible.builtin.copy \
        -a "content='{{ ${llbBuildDiskVar} | default(\"${llbBuildDiskDefault}\") }}' dest=${llbBuildDiskFile} mode=0644" \
        || return 1
    llbBuildDiskFree="$(<"${llbBuildDiskFile}")" || return 1
    if [[ ! "${llbBuildDiskFree}" =~ ^[1-9][0-9]*[KMG]$ ]]; then
        llb_fail "[FAIL] ${llbBuildDiskVar} in host_vars is '${llbBuildDiskFree}': it must be a whole number and K, M or G" \
            "       (${llbBuildDiskDefault} is the default; see localhost.yml.dist)"
        return 1
    fi
    llb_say "    the build needs ${llbBuildDiskFree} free above ostree's ${llbMinFreePercent}% floor (${llbBuildDiskVar})"
}

# The nearest existing directory at or above $1, printed: df needs a path that exists, and the
# user installation does not before its first install.
llb_existing_parent() {
    local path="$1"
    while [[ ! -d "${path}" ]]; do
        path="$(dirname "${path}")"
    done
    printf '%s\n' "${path}"
}

# "device total avail mount" for df -Pk on $1 (KiB, POSIX format). The device says which
# filesystem it is: btrfs subvolumes (Fedora's / and /home) share one device and its free space
# under different mount points. The mount point is last, so read keeps one with a space in it.
llb_df_row() {
    local out device="" total="" avail="" mount=""
    out="$(df -Pk "$1")" || {
        llb_fail "[FAIL] df could not read the filesystem of ${1}, so the free disk cannot be checked before the build"
        return 1
    }
    # The header line, then: filesystem, size, used, available, capacity, mount point.
    { read -r _ && read -r device total _ avail _ mount; } <<<"${out}"
    if [[ -z "${device}" || ! "${total}" =~ ^[0-9]+$ || ! "${avail}" =~ ^[0-9]+$ || -z "${mount}" ]]; then
        llb_fail "[FAIL] df printed no size for the filesystem of ${1}, so the free disk cannot be checked"
        return 1
    fi
    printf '%s %s %s %s\n' "${device}" "${total}" "${avail}" "${mount}"
}

# The work dir's filesystem needs the floor plus the build's need; the user installation's, the
# floor plus the app. One filesystem holding both needs both.
llb_check_free_disk() {
    local buildKib appKib workRow flatpakRow device mount total avail needKib floorKib what
    buildKib="$(llb_size_kib "${llbBuildDiskFree}")" || return 1
    appKib="$(llb_size_kib "${llbAppDisk}")" || return 1
    workRow="$(llb_df_row "$(llb_existing_parent "${llbWorkDir}")")" || return 1
    flatpakRow="$(llb_df_row "$(llb_existing_parent "${llbUserFlatpakDir}")")" || return 1
    if [[ "${workRow%% *}" == "${flatpakRow%% *}" ]]; then
        set -- "${workRow}" "$((buildKib + appKib))" "${llbBuildDiskFree} (${buildKib} kB) for the build and ${llbAppDisk} (${appKib} kB) for the installed app"
    else
        set -- "${workRow}" "${buildKib}" "${llbBuildDiskFree} (${buildKib} kB) for the build" \
            "${flatpakRow}" "${appKib}" "${llbAppDisk} (${appKib} kB) for the installed app"
    fi
    while (($# > 0)); do
        read -r device total avail mount <<<"$1"
        needKib="$2"
        what="$3"
        shift 3
        floorKib=$(((total * llbMinFreePercent + 99) / 100))
        if ((avail < floorKib + needKib)); then
            llb_fail "[FAIL] not enough free disk for the build on the filesystem mounted on ${mount}: ${avail} kB free," \
                "       below the ${llbMinFreePercent}% floor (${floorKib} kB), ostree's min-free-space-percent, plus ${what}." \
                "       flatpak would refuse the export or the install after the whole build. Free space there and run" \
                "       again, or lower ${llbBuildDiskVar} in host_vars (environment/localhost/host_vars/localhost.yml)."
            return 1
        fi
        llb_say "    ${mount}: ${avail} kB free covers the ${llbMinFreePercent}% floor (${floorKib} kB) and ${what}"
    done
}

# Each run's build log is kept for reading after it; only the newest llbKeepBuildLogs stay.
# The names carry their date and time, so their sorted order is their age.
llb_prune_build_logs() {
    local logs=()
    shopt -s nullglob
    logs=("${llbWorkDir}"/build-*.log)
    shopt -u nullglob
    while ((${#logs[@]} > llbKeepBuildLogs)); do
        rm -f -- "${logs[0]}" || return 1
        logs=("${logs[@]:1}")
    done
}

# The build's limit must be free now, plus a margin for the desktop, or the build would push the
# machine into swap or the OOM killer. Read from MemAvailable, in kB (KiB); systemd's K, M and G
# are powers of 1024 too.
llb_check_free_memory() {
    local key value rest availKib="" number factor limitKib
    while read -r key value rest; do
        if [[ "${key}" == "MemAvailable:" ]]; then
            availKib="${value}"
        fi
    done <"${llbMeminfo}" || return 1
    if [[ ! "${availKib}" =~ ^[0-9]+$ ]]; then
        llb_fail "[FAIL] no MemAvailable line in ${llbMeminfo}, so the free memory cannot be checked before the build"
        return 1
    fi
    if [[ "${llbBuildMemoryMax}" == "infinity" ]]; then
        llb_say "    MemAvailable ${availKib} kB; the build has no limit (infinity), so none is checked against it"
        return 0
    fi
    number="${llbBuildMemoryMax%[KMG]}"
    case "${llbBuildMemoryMax: -1}" in
        K) factor=1 ;;
        M) factor=1024 ;;
        G) factor=$((1024 * 1024)) ;;
        *) llb_fail "[FAIL] unexpected unit in MemoryMax=${llbBuildMemoryMax}"; return 1 ;;
    esac
    limitKib=$((10#${number} * factor))
    if ((availKib - llbMemoryMarginKib < limitKib)); then
        llb_fail "[FAIL] not enough free memory for the build: MemAvailable ${availKib} kB, less the 4G margin, is below" \
            "       the build's MemoryMax=${llbBuildMemoryMax} (${limitKib} kB). Close programs and run again, or lower" \
            "       ${llbBuildMemoryVar} in host_vars (environment/localhost/host_vars/localhost.yml)."
        return 1
    fi
    llb_say "    MemAvailable ${availKib} kB covers MemoryMax=${llbBuildMemoryMax} (${limitKib} kB) and the 4G margin"
}

# The value comes from host_vars through Ansible, which owns them (and their vault): an ad-hoc
# copy writes the templated value to a file, so no output is parsed. The default is here, once.
# A leg runs under plan_deploy_leg's `if !`, where errexit is off, so each step here and in the
# drop-in functions below carries its own `|| return 1`.
llb_read_build_memory_max() {
    mkdir -p "${llbWorkDir}" || return 1
    rm -f "${llbBuildMemoryFile}" || return 1
    plan_ansible_adhoc localhost -m ansible.builtin.copy \
        -a "content='{{ ${llbBuildMemoryVar} | default(\"${llbBuildMemoryDefault}\") }}' dest=${llbBuildMemoryFile} mode=0644" \
        || return 1
    llbBuildMemoryMax="$(<"${llbBuildMemoryFile}")" || return 1
    if [[ ! "${llbBuildMemoryMax}" =~ ^([1-9][0-9]*[KMG]|infinity)$ ]]; then
        llb_fail "[FAIL] ${llbBuildMemoryVar} in host_vars is '${llbBuildMemoryMax}': it must be a whole number and K, M or G" \
            "       (${llbBuildMemoryDefault} is the default), or infinity for no limit on the build (see localhost.yml.dist)"
        return 1
    fi
    llb_say "    the build runs with MemoryMax=${llbBuildMemoryMax} (${llbBuildMemoryVar}); a running Lightning keeps ${llbCapMemoryVar}"
}

# Swap is allowed for the build; the cap allows none, which suits the app, not a compiler.
llb_build_limit_place() {
    local tmp
    if [[ -z "${XDG_RUNTIME_DIR:-}" ]] || [[ ! -d "${XDG_RUNTIME_DIR}" ]]; then
        llb_fail "[FAIL] XDG_RUNTIME_DIR is not set to a directory, so the build's memory limit cannot be placed"
        return 1
    fi
    mkdir -p "${llbBuildDropInDir}" || return 1
    tmp="$(mktemp "${llbBuildDropInDir}/.${llbBuildDropInName}.XXXXXX")" || return 1
    printf '%s\n' "# Plan 00276 (issue #463): the local Lightning build's limit, removed when the build ends." \
        "[Scope]" "MemoryMax=${llbBuildMemoryMax}" "MemorySwapMax=infinity" >"${tmp}" || return 1
    mv "${tmp}" "${llbBuildDropIn}" || return 1
    systemctl --user daemon-reload || return 1
    llb_say "    placed ${llbBuildDropIn} (MemoryMax=${llbBuildMemoryMax}) for the build"
}

# Idempotent: a no-op once the drop-in is gone, so it is safe as the build's last step AND as
# the run's cleanup. A Lightning started during the build runs under the build's limit until it
# is quit; every start after this has the cap again.
llb_build_limit_remove() {
    if [[ ! -e "${llbBuildDropIn}" ]]; then
        return 0
    fi
    if ! rm -f "${llbBuildDropIn}"; then
        llb_fail "[FAIL] could not remove ${llbBuildDropIn}; Lightning runs without its cap until it is removed"
        return 1
    fi
    rmdir --ignore-fail-on-non-empty "${llbBuildDropInDir}" || return 1
    if ! systemctl --user daemon-reload; then
        llb_fail "[FAIL] removed ${llbBuildDropIn}, but systemctl --user daemon-reload failed; Lightning's cap is back only after a reload"
        return 1
    fi
    llb_say "    removed the build's memory limit ${llbBuildDropIn}; Lightning's cap applies again"
}

# Was the failed build killed for memory? The user manager logs a kernel OOM kill in a unit
# under systemd's SD_MESSAGE_UNIT_OUT_OF_MEMORY id, and cargo reports a killed rustc as SIGKILL.
llb_build_oom_seen() {
    local since="$1" journal
    if ! journal="$(journalctl --user --no-pager --quiet --output=short --since="@${since}" "MESSAGE_ID=${llbOomMessageId}")"; then
        llb_fail "[FAIL] could not read the user journal to tell whether the build was killed for memory"
        return 1
    fi
    grep -Fq -- "app-flatpak-${llbAppId}-" <<<"${journal}" || grep -Fq -- "SIGKILL" "${llbBuildLog}"
}

# --user with --install-deps-from: the SDK and its extensions (KDE SDK, rust-stable) are
# installed into the USER installation from the user flathub remote added above. With no
# --repo the build is finished in the build dir and exported nowhere: llb_export puts it in the
# repository only when it is about to be installed. The full
# compiler stream goes to a log in the work dir; the console gets the progress lines only.
# pipefail carries the builder's status. The build's drop-in is removed before either outcome
# is reported.
llb_build() {
    local rc=0 lines=() since
    llbBuildLog="${llbWorkDir}/build-$(date '+%Y%m%d-%H%M%S').log"
    since="$(date '+%s')" || return 1
    # --force-clean empties the build directory: from here it holds no finished build.
    rm -f "${llbBuiltRecord}" || return 1
    llb_build_limit_place || return 1
    llb_say "    full build output: ${llbBuildLog}"
    llb_builder --user --install-deps-from="${llbFlathubName}" \
        --force-clean --disable-rofiles-fuse --ccache \
        --state-dir="${llbStateDir}" \
        --default-branch="${llbBranch}" \
        "${llbBuildDir}" "${llbManifestDir}/${llbManifestName}" 2>&1 \
        | tee "${llbBuildLog}" \
        | awk '/^(Downloading|Fetching|Installing|Updating|Building module|Starting build|Running|Committing|Exporting|Pruning|Cleaning up|Finishing|Cache hit|Error|error:)/ { print; fflush() }' \
        || rc=$?
    llb_build_limit_remove || return 1
    llb_prune_build_logs || return 1
    if [[ "${rc}" -ne 0 ]]; then
        mapfile -t lines <"${llbBuildLog}"
        llb_fail "[FAIL] flatpak-builder exited ${rc}; the last lines of ${llbBuildLog}:"
        llb_last_lines 60 "${lines[@]}"
        if llb_build_oom_seen "${since}"; then
            llb_fail "[FAIL] the build was killed for memory. It runs in Lightning's own Flatpak scope name, and had" \
                "       MemoryMax=${llbBuildMemoryMax} from ${llbBuildMemoryVar} (host_vars, ${llbBuildMemoryDefault} by default)," \
                "       raised over the app's cap ${llbCapMemoryVar} (Plan 00268) for the build only. Raise" \
                "       ${llbBuildMemoryVar}, or set it to infinity, and run again: the build is cached."
        fi
        return 1
    fi
    printf '%s %s\n' "${llbBranch}" "${llbSha}" >"${llbBuiltRecord}" || return 1
}

# llb_waiting_build: what the one build directory and its record hold, read-only (issue #665).
# Sets llbWaitingState to none (no finished build), this (this run's build), installed (a build
# its branch has installed: the deploy now, or a kept one in its ledger, as after a rollback or
# a remove) or waiting (never installed); llbWaitingBranch and llbWaitingSha name the build.
llb_waiting_build() {
    local record ledger
    llbWaitingState="none"
    llbWaitingBranch=""
    llbWaitingSha=""
    if [[ ! -s "${llbBuiltRecord}" ]] || [[ ! -e "${llbBuildDir}/files/manifest.json" ]]; then
        return 0
    fi
    record="$(<"${llbBuiltRecord}")" || return 1
    read -r llbWaitingBranch llbWaitingSha <<<"${record}"
    case "${llbWaitingBranch}" in
        "${llbLtsBranch}") ledger="${llbLedgerLts}" ;;
        "${llbUpstreamBranch}") ledger="${llbLedgerUpstream}" ;;
        *) ledger="" ;;
    esac
    if [[ -z "${llbWaitingSha}" ]] || [[ -z "${ledger}" ]]; then
        llb_fail "[FAIL] ${llbBuiltRecord} holds no branch and commit this script builds: '${record}'"
        return 1
    fi
    if [[ "${llbWaitingBranch}" == "${llbBranch}" ]] && [[ "${llbWaitingSha}" == "${llbSha}" ]]; then
        llbWaitingState="this"
        return 0
    fi
    llbWaitingState="installed"
    if llb_ledger_has_sha "${ledger}" "${llbWaitingSha}"; then
        return 0
    fi
    llb_installed_from "${llbWaitingBranch}" "${llbWaitingSha}" || return 1
    if [[ "${llbInstalledFrom}" != "1" ]]; then
        llbWaitingState="waiting"
    fi
}

# How to install the waiting build, for the refusal and the report.
llb_waiting_install_hint() {
    if [[ "${llbWaitingBranch}" == "${llbUpstreamBranch}" ]]; then
        printf '%s' "run again with --variant upstream while upstream main is still ${llbWaitingSha:0:12} (a later main builds over it)"
    else
        printf '%s' "run again with --ref ${llbWaitingSha}, without --build-only"
    fi
}

# llb_check_waiting_build: a build empties the build directory and its record, so it is refused
# while they hold a build of another commit or variant that its branch never installed, unless
# llbReplaceBuild is 1 (--replace-build): a tested candidate waiting for its install is kept.
llb_check_waiting_build() {
    if [[ "${llbReplaceBuild}" == "1" ]]; then
        return 0
    fi
    llb_waiting_build || return 1
    if [[ "${llbWaitingState}" != "waiting" ]]; then
        return 0
    fi
    llb_fail "[FAIL] ${llbBuildDir} holds a finished ${llbWaitingBranch} build of ${llbWaitingSha:0:12} that was never installed;" \
        "       building ${llbBranch} ${llbSha:0:12} would discard it. To install it, $(llb_waiting_install_hint);" \
        "       or run again with --replace-build to build over it."
    return 1
}

# Read-only, for --check: the build the cache holds and what a real run does with it. Each case
# says what a run of that build, and a run of another, would do; llb_check_waiting_build, after
# it, is the gate.
llb_report_waiting_build() {
    llb_waiting_build || return 1
    case "${llbWaitingState}" in
        none) llb_say "    the build cache holds no finished build" ;;
        this) llb_say "    the build cache holds this run's ${llbBranch} build of ${llbSha:0:12}: a real run builds nothing" ;;
        installed)
            llb_say "    the build cache holds a ${llbWaitingBranch} build of ${llbWaitingSha:0:12}, installed before: a real run of" \
                "    another commit or variant builds over it"
            ;;
        waiting)
            llb_say "    the build cache holds a ${llbWaitingBranch} build of ${llbWaitingSha:0:12} that was never installed:" \
                "    a real run of ${llbWaitingSha:0:12} installs it; a run of another commit or variant stops to keep it," \
                "    unless --replace-build is given. To install it, $(llb_waiting_install_hint)."
            ;;
    esac
}

# llb_build_limit_clear_stale: removes the build's drop-in when one is in place before this run
# placed any. It runs under the run lock, so no live build owns it: only a run that ended with no
# cleanup leaves one.
llb_build_limit_clear_stale() {
    if [[ ! -e "${llbBuildDropIn}" ]]; then
        return 0
    fi
    llb_say "    an earlier run left the build's memory limit ${llbBuildDropIn} in place"
    llb_build_limit_remove
}

# llb_build_finished: does the build directory hold a finished build of this commit, for this
# flatpak branch? The record and the directory's own manifest must both be there.
llb_build_finished() {
    [[ -s "${llbBuiltRecord}" ]] \
        && [[ "$(<"${llbBuiltRecord}")" == "${llbBranch} ${llbSha}" ]] \
        && [[ -e "${llbBuildDir}/files/manifest.json" ]]
}

# --build-only (issue #663): the run ends here, after the build legs, with the build finished in
# the build directory and nothing installed, exported, closed, copied or tagged. The owner's
# rule: a build runs while the owner is away, an install may wait for a go. A run without the
# flag, later, finds the build finished and goes straight to the export and the install.
llb_build_only_stop() {
    llb_say "" "==> LIGHTNING ${llbSha:0:12} BUILT, NOT INSTALLED (--build-only): the build is in ${llbBuildDir}." \
        "    Nothing was installed, exported, closed, copied or tagged; the installed ${llbBranch}, if any, and every" \
        "    running Lightning are as they were. To install it, run this script again without --build-only:" \
        "    it builds nothing and goes on to the install."
}

# llb_read_installed: sets llbInstalledIsBuilt to 1 when the installed lts-local deploy was
# built from llbSha. flatpak-builder records the build manifest in /app/manifest.json; it is
# read from the deploy on disk, so no Lightning process starts. Fails on a flatpak error.
llb_read_installed() {
    llb_installed_from "${llbBranch}" "${llbSha}" || return 1
    llbInstalledIsBuilt="${llbInstalledFrom}"
}

# llb_installed_from BRANCH SHA: sets llbInstalledFrom to 1 when the installed BRANCH deploy was
# built from SHA, else 0 (none installed included). Fails on a flatpak error.
llb_installed_from() {
    local branch="$1" sha="$2" refs location manifest
    llbInstalledFrom=0
    refs="$(llb_user_app_refs)" || return 1
    if ! llb_has_line "${refs}" "${llbAppId}/$(uname -m)/${branch}"; then
        return 0
    fi
    location="$(flatpak info --user --show-location "${llbAppId}//${branch}")" || return 1
    manifest="$(<"${location}/files/manifest.json")" || return 1
    if grep -Fq -- "\"${sha}\"" <<<"${manifest}"; then
        llbInstalledFrom=1
    fi
}

# Sets llbInstallState: current (the built commit is installed), restart (Lightning runs: its
# instances are closed for the install and opened again after) or install. flatpak ps lists
# both installations.
llb_decide_install() {
    local running
    llb_read_installed || return 1
    if [[ "${llbInstalledIsBuilt}" == "1" ]]; then
        llbInstallState="current"
        llb_say "    ${llbAppId}//${llbBranch} is already built from ${llbSha}"
        return 0
    fi
    if [[ "${llbVariant}" == "upstream" ]]; then
        llbInstallState="install"
        llb_say "    ${llbSha:0:12} (clean upstream main) is not installed: it goes in beside ${llbLtsBranch}, and no running Lightning is closed"
        return 0
    fi
    running="$(flatpak ps --columns=application)" || return 1
    if llb_has_line "${running}" "${llbAppId}"; then
        llbInstallState="restart"
        llb_say "    Lightning is running: each team's instance is closed for the install of ${llbSha:0:12}," \
            "    then opened again from its launcher (and so with ${llbCapMemoryVar}, not the build's limit)"
        return 0
    fi
    llbInstallState="install"
    llb_say "    ${llbSha:0:12} is not installed and Lightning is closed: copying the data, then installing"
}

# A run never waits or prompts for an open Lightning: the owner talks to the team in it. With
# the built commit already installed there is nothing to do, and the run passes. With Lightning
# open, each team's instance is closed (one SIGTERM, an orderly quit), the data copied and the
# build installed, and the same teams opened again (issue #543). Closing that cannot be done (an
# instance that does not quit, one no launcher opens, no desktop session) FAILS the run: a build
# left uninstalled is never a pass, or the owner keeps running the old build believing the fork
# is in. The teams closed are recorded in llbClosedRecord before the first is signalled, and
# opened again however the run ends. Called by deploy.bash as one top-level statement, and by
# test_install_deferred.py and test_build_cycle.py.
#
# A build is tagged and kept only once it has installed. One installed by an earlier run whose
# tag failed is tagged by the next run, which finds it current.
llb_install_legs() {
    plan_deploy_leg "is ${llbSha:0:12} installed, and is Lightning running" llb_decide_install
    if [[ "${llbVariant}" == "upstream" ]]; then
        llb_install_upstream_legs
        return 0
    fi
    case "${llbInstallState}" in
        current)
            plan_deploy_leg "the installed build's repository commit" llb_read_repo_commit
            plan_deploy_leg "the installed build is tagged in ${llbLtsSlug}" llb_tag_if_untagged
            plan_deploy_leg "keep the last ${llbKeepBuilds} installed builds" llb_keep_builds
            plan_deploy_leg "${llbLtsBranch} is the branch a bare flatpak run starts" llb_lts_current
            plan_deploy_leg "open again the Lightning teams an earlier run closed" llb_reopen_instances
            plan_deploy_leg "no running team instance is on another build" llb_report_skew
            llb_say "" "==> LIGHTNING: ${llbSha:0:12} is the installed ${llbBranch} (user installation); nothing to install, no data copy taken"
            return 0
            ;;
    esac
    # Everything slow runs while Lightning is still open: the build (before these legs), the
    # export and, with Lightning running, a start of the new build on a throwaway profile. Only
    # the data copy, the install and its check fall between the close and the reopen; the tag
    # (network) and the prune come after the reopen.
    plan_deploy_leg "export the build to ${llbRepoDir}" llb_export
    if [[ "${llbInstallState}" == "restart" ]]; then
        plan_deploy_leg "the new build starts, on a throwaway profile, before any window closes" llb_smoke_start
        plan_deploy_leg "close the running Lightning instances for the install" llb_close_instances
    fi
    plan_deploy_leg "copy the app data aside" llb_backup_data
    plan_deploy_leg "the overrides of the app reach ${llbBranch}" llb_sync_overrides
    plan_deploy_leg "the build installed now is kept to roll back to" llb_record_previous
    plan_deploy_leg "install ${llbAppId}//${llbBranch} (user)" llb_install
    plan_deploy_leg "verify the installed commit" llb_verify
    plan_deploy_leg "${llbLtsBranch} is the branch a bare flatpak run starts" llb_lts_current
    plan_deploy_leg "open again the Lightning teams closed for the install" llb_reopen_instances
    plan_deploy_leg "tag ${llbSha:0:12} installed in ${llbLtsSlug}" llb_tag_installed
    plan_deploy_leg "keep the last ${llbKeepBuilds} installed builds" llb_keep_builds
    plan_deploy_leg "no running team instance is on another build" llb_report_skew
    llb_say "" "==> LIGHTNING ${llbSha:0:12} INSTALLED AS ${llbBranch} (user installation), tagged ${llbTag}" \
        "    run it:          flatpak run ${llbAppId}//${llbBranch}" \
        "    the Flathub one: flatpak run --system ${llbAppId}//stable" \
        "    a bare 'flatpak run ${llbAppId}' (the team launchers; the menu entry too, unchecked) now starts ${llbBranch}: the user installation wins" \
        "    both builds share ${llbDataDir}; quit one before starting the other" \
        "    data copy taken before this install: ${llbBackupDir:-none, there was no data yet}" \
        "    roll back to a kept build: CLAUDE/Plan/00276-lightning-local-build/rollback.bash" \
        "    remove it: CLAUDE/Plan/00276-lightning-local-build/remove.bash (through meta-deploy)"
}

# The upstream variant (issue #474): clean upstream main installed as upstream-local beside
# lts-local. Nothing running is touched: a second branch deploys into its own directory, the app
# data is not written by an install, so no instance is closed, no data copy is taken and no
# smoke start is made, and nothing is tagged (the commit is upstream's). A bare flatpak run keeps
# starting lts-local (llb_lts_current); switch.bash is the one way to move the teams over.
llb_install_upstream_legs() {
    llbTag="-"
    if [[ "${llbInstallState}" == "current" ]]; then
        plan_deploy_leg "the installed build's repository commit" llb_read_repo_commit
        plan_deploy_leg "keep the last ${llbKeepBuilds} installed builds" llb_keep_builds
        plan_deploy_leg "${llbLtsBranch} is the branch a bare flatpak run starts" llb_lts_current
        llb_say "" "==> LIGHTNING: ${llbSha:0:12} is the installed ${llbBranch} (user installation); nothing to install"
        return 0
    fi
    plan_deploy_leg "export the build to ${llbRepoDir}" llb_export
    plan_deploy_leg "the overrides of the app reach ${llbBranch}" llb_sync_overrides
    plan_deploy_leg "the build installed now is kept to roll back to" llb_record_previous
    plan_deploy_leg "install ${llbAppId}//${llbBranch} (user)" llb_install
    plan_deploy_leg "verify the installed commit" llb_verify
    plan_deploy_leg "${llbLtsBranch} is the branch a bare flatpak run starts" llb_lts_current
    plan_deploy_leg "keep the last ${llbKeepBuilds} installed builds" llb_keep_builds
    llb_say "" "==> LIGHTNING ${llbSha:0:12} (clean upstream main) INSTALLED AS ${llbBranch} (user installation), beside ${llbLtsBranch}" \
        "    run it once:     flatpak run --user ${llbAppId}//${llbBranch}   (quit a running Lightning first: both share ${llbDataDir})" \
        "    move the teams:  CLAUDE/Plan/00276-lightning-local-build/switch.bash upstream   (and 'lts' to come back)" \
        "    a bare 'flatpak run ${llbAppId}' (the team launchers) still starts ${llbLtsBranch}" \
        "    reproduce a fault here before raising it upstream; kept builds: ${llbLedger}"
}

# llb_lts_current: with upstream-local installed too, lts-local stays the branch a bare flatpak
# run starts, so a deploy never moves the teams to the other build; only switch.bash does.
# Nothing is called when upstream-local is not installed.
llb_lts_current() {
    local refs
    refs="$(llb_user_app_refs)" || return 1
    if ! llb_has_line "${refs}" "${llbAppId}/$(uname -m)/${llbUpstreamBranch}"; then
        return 0
    fi
    if ! llb_has_line "${refs}" "${llbAppId}/$(uname -m)/${llbLtsBranch}"; then
        return 0
    fi
    llb_make_current "${llbLtsBranch}"
}

# llb_make_current <branch>: that branch is the one a bare flatpak run starts, read back from
# flatpak, which names the ref a bare app id resolves to.
llb_make_current() {
    local ref
    flatpak make-current --user "${llbAppId}" "$1" || return 1
    ref="$(flatpak info --user --show-ref "${llbAppId}")" || return 1
    if [[ "${ref}" != "app/${llbAppId}/$(uname -m)/$1" ]]; then
        llb_fail "[FAIL] flatpak make-current ${llbAppId} $1 ran, and a bare '${llbAppId}' resolves to '${ref}'"
        return 1
    fi
    llb_say "    a bare 'flatpak run ${llbAppId}' starts $1"
}

# llb_teamchat_lightning <verb> [args...]: teamchat-lightning built from this checkout, whose
# close and reopen verbs (internal/lightning L21-L26) no play need have installed yet.
# run_go_command execs the command, so it runs in a subshell.
llb_teamchat_lightning() {
    (
        # shellcheck source-path=SCRIPTDIR source=../../../scripts/lib/go-tool.bash
        source "${PLAN_REPO_ROOT}/scripts/lib/go-tool.bash"
        run_go_command teamchat-lightning "$@"
    )
}

# llb_smoke_start: the finished build started from the build dir (flatpak-builder --run, as an
# install would run it, before it is installed) with its own XDG data, config and cache in a
# throwaway folder under the app's data (so its single-instance lock and settings are its own;
# the live profile and every team's instance are never touched), offscreen, for
# llbSmokeSeconds. The flatpak client runs in the background and is not signalled: a signal sent
# to it does not reach the sandbox, so the Lightning inside is stopped directly (llb_smoke_reap,
# expected) once the time is up. Still running then, with no QML error in its log, is a pass; an
# exit before it, or a QML error, is a failure, and the run stops with every open Lightning
# untouched. A Lightning still there after that stop is reported and ended (llb_smoke_reap): it
# is offscreen, so nobody could quit it, and teamchat-lightning close would refuse every later
# run over it.
# Lightning has no profile flag: its profile, and its single-instance lock,
# are keyed on $XDG_DATA_HOME, so a start on the live root would hand off to the open window and
# prove nothing, and a fresh root is a separate instance. The team launchers set the same
# variables the same way (env inside the sandbox, which overrides flatpak's own).
llb_smoke_start() {
    local profile="${llbDataDir}/${llbSmokeName}" rc=0 lines=() started client up=0
    llbSmokeLog="${llbWorkDir}/smoke-start-$(date '+%Y%m%d-%H%M%S').log"
    llb_smoke_reap "${profile}" || return 1
    rm -rf -- "${profile}" || return 1
    mkdir -p -- "${profile}/data" "${profile}/config" "${profile}/cache" || return 1
    started="$(llb_clock)" || return 1
    flatpak run --user "${llbBuilderId}" --run --state-dir="${llbStateDir}" \
        "${llbBuildDir}" "${llbManifestDir}/${llbManifestName}" \
        env "XDG_DATA_HOME=${profile}/data" "XDG_CONFIG_HOME=${profile}/config" \
        "XDG_CACHE_HOME=${profile}/cache" QT_QPA_PLATFORM=offscreen \
        lightning-matrix --log-file "${profile}/cache/${llbSmokeLogName}" \
        >"${llbSmokeLog}" 2>&1 &
    client=$!
    if llb_smoke_client_up "${client}" "${started}"; then
        up=1
        if ! llb_smoke_reap "${profile}" expected "${client}"; then
            llb_smoke_client_end "${client}"
            return 1
        fi
        llb_smoke_client_end "${client}"
    fi
    wait "${client}" || rc=$?
    llb_smoke_reap "${profile}" || return 1
    if [[ -e "${profile}/cache/${llbSmokeLogName}" ]]; then
        cat -- "${profile}/cache/${llbSmokeLogName}" >>"${llbSmokeLog}" || return 1
    fi
    rm -rf -- "${profile}" || return 1
    mapfile -t lines <"${llbSmokeLog}"
    if [[ "${up}" != "1" ]] || grep -Eq -- "${llbSmokeErrors}" "${llbSmokeLog}"; then
        llb_fail "[FAIL] the new build ${llbSha:0:12} did not stay up ${llbSmokeSeconds} s cleanly (exit ${rc}" \
            "       before the time was up, or a QML error in its log); no window was closed and nothing was installed." \
            "       The last lines of ${llbSmokeLog}:"
        llb_last_lines 40 "${lines[@]}"
        return 1
    fi
    llb_say "    the new build stayed up ${llbSmokeSeconds} s on a throwaway profile"
}

# llb_start_check_find: the build the start check runs, found without a build: the installed
# lts-local's lightning commit (llbSha) and the cached build dir and manifest the last deploy left
# for it. A cache of another commit, or none, stops the check with the step that makes one.
llb_start_check_find() {
    local ref location
    ref="${llbAppId}/$(uname -m)/${llbBranch}"
    if ! llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        llb_fail "[FAIL] ${ref} is not installed (user): run the 00276 deploy first, there is nothing to start-check"
        return 1
    fi
    location="$(flatpak info --user --show-location "${llbAppId}//${llbBranch}")" || return 1
    llbSha="$("${llbChecker}" lightning-commit "${location}/files/manifest.json")" || return 1
    llbManifestDir="${llbWorkDir}/manifest-${llbSha}"
    if [[ ! -e "${llbManifestDir}/${llbManifestName}" ]] || [[ ! -e "${llbBuildDir}/files/manifest.json" ]] \
        || ! grep -Fq -- "\"${llbSha}\"" "${llbBuildDir}/files/manifest.json"; then
        llb_fail "[FAIL] the build cache under ${llbWorkDir} is not the installed ${llbSha:0:12}:" \
            "       run the 00276 deploy (it builds, or finds the build cached) and then this again"
        return 1
    fi
    llb_say "    start check of the installed ${llbSha:0:12}, from its cached build"
}

# llb_start_check_legs: only the start check (llb_smoke_start) of the installed build, on its
# throwaway profile. It never closes, signals or opens a team instance and installs nothing, so
# it is safe with Lightning open (issue #593).
llb_start_check_legs() {
    plan_deploy_leg "the installed build and its cached build" llb_start_check_find
    plan_deploy_leg "the installed build starts, on a throwaway profile, and leaves nothing running" llb_smoke_start
}

# llb_clock: microseconds since the epoch (EPOCHREALTIME without its locale's decimal mark).
llb_clock() {
    printf '%s\n' "${EPOCHREALTIME//[!0-9]/}"
}

# llb_kill <signal> <pid>
llb_kill() {
    kill -s "$1" -- "$2"
}

# llb_smoke_left <profile>: the pid of each process of this user still running with the start
# check's XDG_DATA_HOME, one per line. Another user's process (environ unreadable) is not one.
llb_smoke_left() {
    local dir held comm
    for dir in "${llbProc}"/[0-9]*; do
        if [[ ! "${dir##*/}" =~ ^[0-9]+$ ]]; then
            continue
        fi
        # comm is a few bytes: only a Lightning's environment is read, not every process's (a
        # look at all of them took 1.15 s on a desktop with 1,220, and the wait was 50 looks).
        if ! read -r comm 2>/dev/null <"${dir}/comm" || [[ "${comm}" != lightning-matri* ]]; then
            continue # not a Lightning, or ended since the listing
        fi
        held=0
        llb_smoke_holds "${dir##*/}" "$1" || held=$?
        case "${held}" in
            0) printf '%s\n' "${dir##*/}" ;;
            1) ;;
            *) return 1 ;;
        esac
    done
}

# llb_smoke_holds <pid> <profile>: 0 when pid is a process of this user running with the start
# check's XDG_DATA_HOME now, 1 when it is not, 2 (said on stderr) when its environment could not
# be read for any other reason. A pid whose environment the kernel refuses (another user's, or one
# of ours with more capabilities) or that has ended since the listing is not one: skipped, by
# design and silently. grep opens the file itself, so its message names the cause.
llb_smoke_holds() {
    local err found=0
    err="$(LC_ALL=C grep -qzxF -e "XDG_DATA_HOME=$2/data" -- "${llbProc}/$1/environ" 2>&1)" || found=$?
    case "${found}:${err}" in
        0:) return 0 ;;
        1:) return 1 ;;
        2:*": Permission denied" | 2:*": No such process" | 2:*": No such file or directory") return 1 ;;
    esac
    llb_fail "[FAIL] the environment of pid $1 could not be read (exit ${found}): ${err}"
    return 2
}

# llb_smoke_client_up <pid> <started>: 0 when the flatpak client is still running llbSmokeSeconds
# after started (the build stayed up), 1 when it ended before.
llb_smoke_client_up() {
    local now
    while kill -0 "$1" 2>/dev/null; do
        now="$(llb_clock)" || return 1
        if ((now - $2 >= llbSmokeSeconds * 1000000)); then
            return 0
        fi
        sleep 0.2
    done
    return 1
}

# llb_smoke_client_end <pid>: the flatpak client ends by itself once its sandbox is empty; one
# still there after llbSmokeGraceSteps looks is the client's own process, ended with TERM.
llb_smoke_client_end() {
    local step
    for ((step = 0; step < llbSmokeGraceSteps; step++)); do
        if ! kill -0 "$1" 2>/dev/null; then
            return 0
        fi
        sleep 0.2
    done
    if kill -0 "$1" 2>/dev/null; then
        kill -s TERM -- "$1"
    fi
}

# llb_smoke_reap <profile> [expected [client]]: no process of the start check left running: each is sent
# TERM, then KILL (it holds only the throwaway profile), and one still there after both fails the
# run by pid, before any window is closed. With "expected" the first signal is the normal end of
# the check, so it warns of nothing; a process still there after it is warned of as always. The
# flatpak client's pid, when given, ends a wait early: the client ends once its sandbox is empty. Each pid's environment is read again just before its signal,
# so a pid the kernel gave to another process since the last look (a team's window) is skipped.
llb_smoke_reap() {
    local left sig pid step held
    left="$(llb_smoke_left "$1")" || return 1
    for sig in TERM KILL; do
        if [[ -z "${left}" ]]; then
            return 0
        fi
        if [[ "${2:-}" != "expected" || "${sig}" == "KILL" ]]; then
            llb_fail "[WARN] a Lightning of the start check outlived it (pid ${left//$'\n'/, pid }): sending ${sig}"
        fi
        while IFS= read -r pid; do
            held=0
            llb_smoke_holds "${pid}" "$1" || held=$?
            if ((held == 2)); then
                return 1
            elif ((held == 1)); then
                continue # it ended, and its pid may be another process's now
            fi
            llb_kill "${sig}" "${pid}" || llb_fail "[WARN] pid ${pid} took no ${sig}; it may have just ended"
        done <<<"${left}"
        for ((step = 0; step < llbSmokeReapSteps; step++)); do
            left="$(llb_smoke_left "$1")" || return 1
            if [[ -z "${left}" ]]; then
                return 0
            fi
            if [[ -n "${3:-}" ]] && ! kill -0 "$3" 2>/dev/null; then
                return 0 # the client is gone, so its sandbox is: the look after the wait judges what is left
            fi
            sleep 0.2
        done
    done
    llb_fail "[FAIL] a Lightning of the start check (pid ${left//$'\n'/, pid }, offscreen, on $1) is still" \
        "       running after TERM and KILL; no window was closed and nothing was installed. It is not a" \
        "       team's Lightning, so teamchat-lightning close would refuse every run while it runs."
    return 1
}

# llb_close_instances: every running team instance quit, the teams recorded first, and opened
# again however the run ends (the reopen leg does it on a pass). Anything that leaves Lightning
# running is the not-installed failure.
llb_close_instances() {
    plan_on_cleanup llb_reopen_on_exit || return 1
    if ! llb_teamchat_lightning close --record "${llbClosedRecord}"; then
        llb_not_installed "Lightning could not be closed for the install (the line above says why)"
        return 1
    fi
    local running
    running="$(flatpak ps --columns=application)" || return 1
    if llb_has_line "${running}" "${llbAppId}"; then
        llb_not_installed "a Lightning is still running after the team instances were closed"
        return 1
    fi
}

# llb_reopen_instances: the teams llbClosedRecord names opened again from their launchers, and
# each one waited for until it runs again (internal/lightning L26), on the repository commit
# installed once llbRepoCommit has been read; a team that does not come back fails it. With no
# record, nothing.
llb_reopen_instances() {
    local args=(reopen --record "${llbClosedRecord}")
    if [[ -n "${llbRepoCommit}" ]]; then
        args+=(--commit "${llbRepoCommit}")
    fi
    llbReopenRan=1
    llb_teamchat_lightning "${args[@]}"
}

# llb_reopen_on_exit: the cleanup of a run that closed Lightning and stopped with the record of
# closed teams still there: before its reopen leg, or after a reopen that failed (its own line
# says why). It runs the reopen once more, which launches only a recorded team not running (a
# team already running is checked, never launched again: internal/lightning L26), so a team no
# reopen launched is retried. Once the reopen has passed there is no record and nothing is done.
llb_reopen_on_exit() {
    if [[ ! -e "${llbClosedRecord}" ]]; then
        return 0
    fi
    if [[ "${llbReopenRan}" == "1" ]]; then
        llb_fail "[WARN] the reopen failed (the line above says why) and ${llbClosedRecord} still names teams;" \
            "       running the reopen again: a recorded team not running is launched, one running is only checked"
    else
        llb_fail "[WARN] the run stopped with Lightning teams closed; opening them again on the installed build"
    fi
    llb_reopen_instances
}

# llb_not_installed <why>: a run that built a commit it could not install, because Lightning
# could not be closed. It always fails, naming the one step; under meta-deploy the step also
# goes to its owner steps, which its summary prints last.
llb_not_installed() {
    local step="quit every Lightning window, then run ./CLAUDE/Plan/meta-deploy.bash again"
    llb_fail "" "==> LIGHTNING ${llbSha:0:12} IS BUILT BUT NOT INSTALLED: $1" \
        "    The data copy and the install did not run; the installed ${llbBranch}, if any, is unchanged," \
        "    so a bare 'flatpak run ${llbAppId}' still starts the old build." \
        "    NEXT: ${step}." \
        "    That run installs from the cached build, after a data copy."
    if [[ -n "${META_DEPLOY_OWNER_STEPS:-}" ]]; then
        printf 'Plan 00276: Lightning %s is built but NOT installed: %s.\n    NEXT: %s.\n' \
            "${llbSha:0:12}" "$1" "${step}" >"${META_DEPLOY_OWNER_STEPS}/00276-lightning-not-installed.txt" || return 1
    fi
    return 1
}

# The finished build in the build dir goes into the repository as one new commit on
# lts-local. --export-only reuses the build dir and state dir llb_build left; no --force-clean,
# which would empty the build dir it exports.
llb_export() {
    llb_builder --user --disable-rofiles-fuse --export-only \
        --state-dir="${llbStateDir}" \
        --default-branch="${llbBranch}" \
        --repo="${llbRepoDir}" \
        --subject="Lightning ${llbSha} (${llbLtsSlug} ${llbRef})" \
        "${llbBuildDir}" "${llbManifestDir}/${llbManifestName}"
}

# llb_repo_has <commit>: is the commit still in the repository? An ostree archive repository
# keeps each commit object as objects/<first 2 hex>/<other 62>.commit.
llb_repo_has() {
    [[ "$1" =~ ^[0-9a-f]{64}$ ]] && [[ -e "${llbRepoDir}/objects/${1:0:2}/${1:2}.commit" ]]
}

# llb_ledger_has <repository commit>
llb_ledger_has() {
    local date sha commit tag
    if [[ ! -e "${llbLedger}" ]]; then
        return 1
    fi
    while IFS=$'\t' read -r date sha commit tag; do
        if [[ "${commit}" == "$1" ]]; then
            return 0
        fi
    done <"${llbLedger}"
    return 1
}

# llb_ledger_has_sha <ledger> <lightning commit>: was a build of that commit installed there?
llb_ledger_has_sha() {
    local date sha commit tag
    if [[ ! -e "$1" ]]; then
        return 1
    fi
    while IFS=$'\t' read -r date sha commit tag; do
        if [[ "${sha}" == "$2" ]]; then
            return 0
        fi
    done <"$1"
    return 1
}

# llb_ledger_add <lightning commit> <repository commit> <tag>
llb_ledger_add() {
    printf '%s\t%s\t%s\t%s\n' "$(date '+%Y-%m-%d %H:%M')" "$1" "$2" "$3" >>"${llbLedger}"
}

llb_read_repo_commit() {
    llbRepoCommit="$(flatpak info --user --show-commit "${llbAppId}//${llbBranch}")" || return 1
    if [[ ! "${llbRepoCommit}" =~ ^[0-9a-f]{64}$ ]]; then
        llb_fail "[FAIL] flatpak gave '${llbRepoCommit}' as the commit of the installed ${llbBranch}"
        return 1
    fi
}

# The build installed before this cycle existed (or one installed by hand) is in the repository
# but not in the ledger: record it before it is replaced, so it can be rolled back to.
llb_record_previous() {
    local location prevCommit prevSha prevTag=""
    if ! llb_has_line "$(llb_user_app_refs)" "${llbAppId}/$(uname -m)/${llbBranch}"; then
        return 0
    fi
    prevCommit="$(flatpak info --user --show-commit "${llbAppId}//${llbBranch}")" || return 1
    if ! llb_repo_has "${prevCommit}" || llb_ledger_has "${prevCommit}"; then
        return 0
    fi
    location="$(flatpak info --user --show-location "${llbAppId}//${llbBranch}")" || return 1
    prevSha="$("${llbChecker}" lightning-commit "${location}/files/manifest.json")" || return 1
    if git --git-dir="${llbSrcGit}" cat-file -e "${prevSha}^{commit}"; then
        prevTag="$(git --git-dir="${llbSrcGit}" tag --points-at "${prevSha}" --list 'installed/*' 'running/*')" || return 1
    fi
    prevTag="${prevTag%%$'\n'*}"
    llb_ledger_add "${prevSha}" "${prevCommit}" "${prevTag:--}" || return 1
    llb_say "    the installed build of ${prevSha:0:12} (${prevTag:-untagged}) is kept to roll back to"
}

# The next free installed/<YYYYMMDD>-<n> in lightning-lts, signed with this user's git signing
# setup and pushed. Its message names the upstream main it includes, the repository commit and
# the host.
llb_tag_installed() {
    local day tags line suffix n=0 message arch host
    if ! git --git-dir="${llbSrcGit}" fetch --quiet origin; then
        llb_fail "[FAIL] could not fetch the tags of ${llbLtsUrl}; ${llbSha:0:12} is installed but not tagged, and the next run tags it"
        return 1
    fi
    day="$(date '+%Y%m%d')" || return 1
    tags="$(git --git-dir="${llbSrcGit}" tag --list "installed/${day}-*")" || return 1
    while IFS= read -r line; do
        suffix="${line##*-}"
        if [[ "${suffix}" =~ ^[0-9]+$ ]] && ((10#${suffix} > n)); then
            n=$((10#${suffix}))
        fi
    done <<<"${tags}"
    llbTag="installed/${day}-$((n + 1))"
    arch="$(uname -m)" || return 1
    host="$(uname -n)" || return 1
    message="Lightning ${llbSha} built and installed (fedora-desktop Plan 00276)

Upstream main included: ${llbUpstreamSha}
Flatpak repository commit: ${llbRepoCommit} (app/${llbAppId}/${arch}/${llbBranch})
Host: ${host}"
    if ! git --git-dir="${llbSrcGit}" tag -s -m "${message}" "${llbTag}" "${llbSha}"; then
        llb_fail "[FAIL] could not make the signed tag ${llbTag} (git signs with this user's user.signingkey and gpg.format);" \
            "       ${llbSha:0:12} is installed but not tagged, and the next run tags it"
        return 1
    fi
    if ! git --git-dir="${llbSrcGit}" push --quiet origin "refs/tags/${llbTag}"; then
        llb_fail "[FAIL] could not push ${llbTag} to ${llbLtsUrl}; ${llbSha:0:12} is installed but not tagged, and the next run tags it"
        return 1
    fi
    llb_say "    tagged ${llbSha:0:12} ${llbTag} in ${llbLtsSlug}"
}

llb_tag_if_untagged() {
    local tags
    tags="$(git --git-dir="${llbSrcGit}" tag --points-at "${llbSha}" --list 'installed/*')" || return 1
    if [[ -n "${tags}" ]]; then
        llbTag="${tags%%$'\n'*}"
        llb_say "    ${llbSha:0:12} is already tagged ${llbTag}"
    else
        llb_tag_installed || return 1
    fi
}

# flatpak's own prune keeps the head of lts-local and its llbKeepBuilds-1 parents: one commit
# per install, so the last llbKeepBuilds installs. The ledger is cut to those still there.
llb_keep_builds() {
    local date sha commit tag kept=() tmp
    if ! llb_ledger_has "${llbRepoCommit}"; then
        llb_ledger_add "${llbSha}" "${llbRepoCommit}" "${llbTag}" || return 1
    fi
    flatpak build-update-repo --prune --prune-depth="$((llbKeepBuilds - 1))" "${llbRepoDir}" || return 1
    while IFS=$'\t' read -r date sha commit tag; do
        if llb_repo_has "${commit}"; then
            kept+=("${date}"$'\t'"${sha}"$'\t'"${commit}"$'\t'"${tag}")
        fi
    done <"${llbLedger}"
    if [[ "${#kept[@]}" -gt "${llbKeepBuilds}" ]]; then
        llb_fail "[FAIL] ${#kept[@]} installed builds are still in ${llbRepoDir} after pruning it to ${llbKeepBuilds}"
        return 1
    fi
    tmp="$(mktemp "${llbLedger}.XXXXXX")" || return 1
    if [[ "${#kept[@]}" -gt 0 ]]; then
        printf '%s\n' "${kept[@]}" >"${tmp}" || return 1
    fi
    mv "${tmp}" "${llbLedger}" || return 1
    llb_say "    the kept builds, oldest first (rollback.bash installs one):"
    llb_list_kept
}

# The kept builds, oldest first, the installed one marked. Read-only.
llb_list_kept() {
    local date sha commit tag installed="" mark
    if [[ ! -s "${llbLedger}" ]]; then
        llb_say "    no kept builds yet: a deploy.bash run that installs a build keeps it"
        return 0
    fi
    if llb_has_line "$(llb_user_app_refs)" "${llbAppId}/$(uname -m)/${llbBranch}"; then
        installed="$(flatpak info --user --show-commit "${llbAppId}//${llbBranch}")" || return 1
    fi
    while IFS=$'\t' read -r date sha commit tag; do
        if ! llb_repo_has "${commit}"; then
            continue
        fi
        mark=""
        if [[ "${commit}" == "${installed}" ]]; then
            mark="  <- installed now"
        fi
        llb_say "    ${date}  lightning ${sha:0:12}  ${tag}  repository commit ${commit:0:12}${mark}"
    done <"${llbLedger}"
}

# llb_find_kept <tag | repository commit prefix>: sets llbSha, llbRepoCommit and llbTag from
# the one kept build it names.
llb_find_kept() {
    local date sha commit tag found=0
    if [[ -e "${llbLedger}" ]]; then
        while IFS=$'\t' read -r date sha commit tag; do
            if ! llb_repo_has "${commit}"; then
                continue
            fi
            if [[ "$1" == "${tag}" ]] || { [[ "${#1}" -ge 7 ]] && [[ "${commit}" == "$1"* ]]; }; then
                found=$((found + 1))
                llbSha="${sha}"
                llbRepoCommit="${commit}"
                llbTag="${tag}"
            fi
        done <"${llbLedger}"
    fi
    if [[ "${found}" -ne 1 ]]; then
        llb_fail "[FAIL] '$1' names ${found} of the kept builds, not one; give a tag or a repository commit from this list:"
        llb_list_kept >&2
        return 1
    fi
    llb_say "    ${llbTag}: lightning ${llbSha}, repository commit ${llbRepoCommit}"
}

llb_require_closed() {
    local running
    running="$(flatpak ps --columns=application)" || return 1
    if llb_has_line "${running}" "${llbAppId}"; then
        llb_fail "[FAIL] Lightning is running: quit Lightning (every team's window) and run this again"
        return 1
    fi
}

llb_rollback_install() {
    flatpak update --user --noninteractive --commit="${llbRepoCommit}" "${llbAppId}//${llbBranch}"
}

llb_rollback_verify() {
    local wanted="${llbRepoCommit}"
    llb_verify || return 1
    if [[ "${llbRepoCommit}" != "${wanted}" ]]; then
        llb_fail "[FAIL] the installed ${llbBranch} is repository commit ${llbRepoCommit}, not ${wanted}"
        return 1
    fi
}

# llb_rollback_legs <tag | repository commit>: installs a kept build over the installed one,
# after a data copy, with Lightning closed. Called by rollback.bash and test_build_cycle.py.
llb_rollback_legs() {
    plan_deploy_leg "find $1 among the kept builds" llb_find_kept "$1"
    plan_deploy_leg "Lightning is closed" llb_require_closed
    plan_deploy_leg "copy the app data aside" llb_backup_data
    plan_deploy_leg "install ${llbTag} (user)" llb_rollback_install
    plan_deploy_leg "verify the installed commit" llb_rollback_verify
    llb_say "" "==> LIGHTNING ROLLED BACK to ${llbTag} (lightning ${llbSha:0:12}) as ${llbBranch}" \
        "    data copy taken before it: ${llbBackupDir:-none, there was no data yet}" \
        "    a deploy.bash run installs the tip of lts again if it is a newer commit: keep the plan out of" \
        "    meta-deploy.list until lts is fixed"
}

# Both builds read and write the same ~/.var/app/<app id>. A newer build may migrate the stores
# forward, so a copy is taken before the newer one runs; cache/ is left out.
llb_backup_data() {
    local entry
    if [[ ! -d "${llbDataDir}" ]]; then
        llb_say "    no ${llbDataDir} yet; nothing to back up"
        return 0
    fi
    llbBackupDir="${llbBackupRoot}/$(date '+%Y%m%d-%H%M%S')-before-${llbSha:0:12}"
    mkdir -p "${llbBackupDir}"
    chmod 0700 "${llbBackupRoot}" "${llbBackupDir}"
    while IFS= read -r -d '' entry; do
        if [[ "${entry}" == "${llbDataDir}/cache" ]]; then
            continue
        fi
        cp -a --reflink=auto "${entry}" "${llbBackupDir}/"
    done < <(find "${llbDataDir}" -mindepth 1 -maxdepth 1 -print0)
    llb_say "    app data (without cache/) copied to ${llbBackupDir}"
}

# System overrides do not apply to a user-installed app: the flatpak deploy loader reads them
# only for system installs. Copy the system file to the user one when the user has none. User
# overrides apply to both installs, so the Flathub build then sees the same values twice.
llb_sync_overrides() {
    local tmp
    if [[ ! -e "${llbSystemOverride}" ]]; then
        llb_say "    no system override for ${llbAppId}; nothing to carry over"
        return 0
    fi
    if [[ ! -e "${llbUserOverride}" ]]; then
        mkdir -p "$(dirname "${llbUserOverride}")"
        tmp="$(mktemp "${llbUserOverride}.XXXXXX")"
        cp "${llbSystemOverride}" "${tmp}"
        if ! cmp -s "${llbSystemOverride}" "${tmp}"; then
            llb_fail "[FAIL] the copy of ${llbSystemOverride} does not match it"
            return 1
        fi
        mv "${tmp}" "${llbUserOverride}"
        llb_say "    system override copied to the user override, so ${llbBranch} gets it too:" "$(<"${llbUserOverride}")"
        return 0
    fi
    if cmp -s "${llbSystemOverride}" "${llbUserOverride}"; then
        llb_say "    the user override already matches the system one"
        return 0
    fi
    llb_say "    [WARN] a system AND a different user override exist; only the user one reaches ${llbBranch}." \
        "    system (${llbSystemOverride}):" "$(<"${llbSystemOverride}")" \
        "    user (${llbUserOverride}):" "$(<"${llbUserOverride}")" \
        "    anything ${llbBranch} needs from the system one must be added as a user override"
}

# An unsigned remote is acceptable only because it is a local directory this run just filled.
llb_install() {
    if ! llb_has_line "$(llb_user_remotes)" "${llbRemote}"; then
        flatpak remote-add --user --no-gpg-verify "${llbRemote}" "file://${llbRepoDir}"
    fi
    flatpak install --user --noninteractive --reinstall "${llbRemote}" "app/${llbAppId}/$(uname -m)/${llbBranch}"
}

llb_verify() {
    llb_read_installed || return 1
    if [[ "${llbInstalledIsBuilt}" != "1" ]]; then
        llb_fail "[FAIL] the manifest of the installed ${llbBranch} build does not name ${llbSha}"
        return 1
    fi
    llb_read_repo_commit || return 1
    llb_say "    the installed ${llbAppId}//${llbBranch} was built from ${llbSha} (repository commit ${llbRepoCommit})"
    flatpak info --user "${llbAppId}//${llbBranch}"
}

# Removes only what deploy.bash added for this build: the lts-local build and its local remote.
# The user flathub remote, the builder and the SDK stay (other user installs may use them); app
# data, the data copies, a copied user override and the build cache are never deleted.
llb_uninstall() {
    local ref
    ref="${llbAppId}/$(uname -m)/${llbBranch}"
    if llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        flatpak uninstall --user --noninteractive "${llbAppId}//${llbBranch}"
    else
        llb_say "    ${ref} is not installed (user)"
    fi
    if llb_has_line "$(llb_user_remotes)" "${llbRemote}"; then
        flatpak remote-delete --user --force "${llbRemote}"
    fi
    if llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        llb_fail "[FAIL] ${ref} is still installed (user) after uninstalling it"
        return 1
    fi
    llb_say "    ${ref} and the ${llbRemote} remote are gone from the user installation"
}

# llb_switch_close: every running team instance quit and recorded, to be opened again on the
# branch chosen. Nothing is installed, so a refusal fails with its own step and changes nothing.
llb_switch_close() {
    plan_on_cleanup llb_reopen_on_exit || return 1
    local running
    if ! llb_teamchat_lightning close --record "${llbClosedRecord}"; then
        llb_fail "[FAIL] Lightning could not be closed (the line above says why); nothing was switched." \
            "       Quit every Lightning window, then run switch.bash again."
        return 1
    fi
    running="$(flatpak ps --columns=application)" || return 1
    if llb_has_line "${running}" "${llbAppId}"; then
        llb_fail "[FAIL] a Lightning is still running after the team instances were closed; nothing was switched." \
            "       Quit every Lightning window, then run switch.bash again."
        return 1
    fi
}

# llb_switch_target: llbBranch is installed (the variant's), and its repository commit is read,
# so the teams are opened again only once they run it.
llb_switch_target() {
    local ref script="deploy.bash"
    ref="${llbAppId}/$(uname -m)/${llbBranch}"
    if [[ "${llbVariant}" == "upstream" ]]; then
        script="deploy-upstream.bash"
    fi
    if ! llb_has_line "$(llb_user_app_refs)" "${ref}"; then
        llb_fail "[FAIL] ${ref} is not installed (user). Install it first:" \
            "       CLAUDE/Plan/00276-lightning-local-build/${script} (through meta-deploy)"
        return 1
    fi
    llb_read_repo_commit || return 1
}

# llb_switch_make_current: the chosen branch is the one a bare flatpak run starts.
llb_switch_make_current() {
    llb_make_current "${llbBranch}"
}

# llb_report_skew: each running team instance asked whether it runs the installed repository
# commit (teamchat-lightning skew, L29, issue #542). A skewed one is reported, never restarted:
# a restart loses a message typed and not sent in an encrypted room, which is the owner's call
# (restart.bash). Under meta-deploy the step also goes to the owner steps. Never fails the run.
llb_report_skew() {
    local step="${PLAN_SCRIPT_DIR}/restart.bash"
    if [[ -z "${llbRepoCommit}" ]]; then
        llb_read_repo_commit || return 1
    fi
    if llb_teamchat_lightning skew --commit "${llbRepoCommit}"; then
        llb_say "    every running team instance runs the installed build (repository commit ${llbRepoCommit:0:12})"
        return 0
    fi
    llb_fail "[WARN] a running team instance is not on the installed build (the lines above name it)." \
        "       NEXT: ${step} closes and opens each again; a message typed and not sent is lost in an encrypted room."
    if [[ -n "${META_DEPLOY_OWNER_STEPS:-}" ]]; then
        printf 'Plan 00276: a running Lightning team instance is not on the installed build.\n    NEXT: %s (it closes and opens each skewed instance; an unsent message is lost in an encrypted room).\n' \
            "${step}" >"${META_DEPLOY_OWNER_STEPS}/00276-lightning-skew.txt" || return 1
    fi
}

# llb_restart_legs: every skewed team instance closed and opened again on the installed commit
# (teamchat-lightning restart, L30). The teams are recorded before the first is signalled and
# opened again however the run ends.
llb_restart_commit() {
    llbRepoCommit="$(flatpak info --show-commit "${llbAppId}")" || return 1
    if [[ ! "${llbRepoCommit}" =~ ^[0-9a-f]{64}$ ]]; then
        llb_fail "[FAIL] flatpak gave '${llbRepoCommit}' as the commit of the installed ${llbAppId}"
        return 1
    fi
    llb_say "    the installed ${llbAppId} is repository commit ${llbRepoCommit}"
}

llb_restart_skewed() {
    plan_on_cleanup llb_reopen_on_exit || return 1
    llb_teamchat_lightning restart --record "${llbClosedRecord}" --commit "${llbRepoCommit}"
}
