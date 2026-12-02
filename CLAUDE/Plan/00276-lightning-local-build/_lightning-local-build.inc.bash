# shellcheck shell=bash
#
# _lightning-local-build.inc.bash — the leg logic of deploy.bash and remove.bash (Plan 00276).
# Sourced after _planlib.inc.bash and plan_init; sets no shell options and never exits.
#
# The build is Flathub's: the upstream commit's own root org.lightning_matrix.Lightning.yaml and
# crate list, with the lightning module's git source pointed at that commit instead of the
# release tag. It is installed into the USER installation on its own branch, so the system
# Flathub install is left as it is. Every flatpak call names --user: the Flathub install, its
# remote and its runtimes may exist only at system level, and nothing here relies on them.

readonly llbAppId="org.lightning_matrix.Lightning"
readonly llbBranch="lts-local"
readonly llbRemote="lightning-local"
readonly llbBuilderId="org.flatpak.Builder"
readonly llbFlathubName="flathub"
# The same .flatpakrepo the Matrix clients play adds at system level.
readonly llbFlathubRepoUrl="https://flathub.org/repo/flathub.flatpakrepo"
readonly llbUpstreamUrl="https://github.com/lightning-matrix/lightning.git"
readonly llbManifestName="org.lightning_matrix.Lightning.yaml"
# The manifest names its crate list by this file name, beside the manifest.
readonly llbCrateListName="cargo-sources.json"
# lightning-matrix/lightning#111 (opening a thread pins the GUI thread): the upstream fix
# "Follow a thread's newest reply without rebuilding its rows". Every build must contain it.
readonly llbFixSha="4189a7b32ba35e99047eaa9784f30001f1f92381"
# The default build: upstream main of 27 Nov 2026. It contains the fix and its crate list
# matches its Cargo.lock. --commit or --latest overrides it.
readonly llbDefaultSha="58b90b7e7b0aaa343a7066c9ee8059d20932c279"
# The build cache: gigabytes, under untracked/ so it is never committed, kept between runs so a
# rebuild reuses the downloads, the git mirror and ccache.
readonly llbWorkDir="${PLAN_REPO_ROOT}/untracked/lightning-local-build"
readonly llbSrcGit="${llbWorkDir}/upstream.git"
readonly llbStateDir="${llbWorkDir}/flatpak-builder-state"
readonly llbBuildDir="${llbWorkDir}/build-dir"
readonly llbRepoDir="${llbWorkDir}/repo"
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
readonly llbBuildMemoryDefault="16G"
readonly llbCapMemoryVar="agent_bus_lightning_memory_max"
readonly llbBuildDropInName="zz-lightning-local-build-memory.conf"
readonly llbBuildDropInDir="${XDG_RUNTIME_DIR:-}/systemd/user/app-flatpak-${llbAppId}-.scope.d"
readonly llbBuildDropIn="${llbBuildDropInDir}/${llbBuildDropInName}"
readonly llbBuildMemoryFile="${llbWorkDir}/build-memory-max"
# systemd's SD_MESSAGE_UNIT_OUT_OF_MEMORY: a unit's processes were killed by the kernel OOM killer.
readonly llbOomMessageId="fe6faa94e7774663a0da52717891d8ef"

# Set by the orchestrator's argument parse.
llbSha="${llbDefaultSha}"
llbLatest=0
# Set by the legs.
llbManifestDir=""
llbBuildLog=""
llbBackupDir=""
llbBuildMemoryMax=""
llbInstalledIsBuilt=0
llbInstallState=""

# The run report is the payload of a plan script (R13): progress to stdout, failures to stderr.
llb_say() {
    printf '%s\n' "$@"
}

llb_fail() {
    printf '%s\n' "$@" >&2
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
    for tool in flatpak git python3 awk grep find cp cmp tee uname systemctl journalctl ansible; do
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

# Read-only: where upstream main is, for --check. --check does not fetch, so it cannot test the
# ancestry of the commit; a real run does that before building.
llb_report_upstream_tip() {
    local tip target="${llbSha}"
    if ! tip="$(git ls-remote "${llbUpstreamUrl}" refs/heads/main)"; then
        llb_fail "[FAIL] could not read upstream main from ${llbUpstreamUrl}"
        return 1
    fi
    tip="${tip%%[[:space:]]*}"
    if [[ "${llbLatest}" == "1" ]]; then
        target="${tip} (--latest)"
    fi
    llb_say "    upstream main is at ${tip}; a real run builds ${target}"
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

# A blobless clone: the full history for the ancestry checks, file contents fetched on demand.
llb_fetch_upstream() {
    mkdir -p "${llbWorkDir}"
    if [[ ! -d "${llbSrcGit}" ]]; then
        git clone --bare --filter=blob:none "${llbUpstreamUrl}" "${llbSrcGit}"
    fi
    git -C "${llbSrcGit}" fetch --prune origin '+refs/heads/main:refs/heads/main'
    if [[ "${llbLatest}" == "1" ]]; then
        llbSha="$(git -C "${llbSrcGit}" rev-parse --verify 'refs/heads/main^{commit}')"
    fi
    llb_say "    building upstream ${llbSha}"
}

llb_verify_commit() {
    local subject
    if ! git -C "${llbSrcGit}" cat-file -e "${llbSha}^{commit}"; then
        llb_fail "[FAIL] ${llbSha} is not a commit in ${llbUpstreamUrl}"
        return 1
    fi
    if ! git -C "${llbSrcGit}" merge-base --is-ancestor "${llbSha}" refs/heads/main; then
        llb_fail "[FAIL] ${llbSha} is not on upstream main; only main commits are built"
        return 1
    fi
    if ! git -C "${llbSrcGit}" merge-base --is-ancestor "${llbFixSha}" "${llbSha}"; then
        llb_fail "[FAIL] ${llbSha} predates the #111 fix ${llbFixSha}; it would freeze the same way"
        return 1
    fi
    subject="$(git -C "${llbSrcGit}" log -1 --format='%cI %s' "${llbSha}")"
    llb_say "    ${llbSha} is on main and contains the #111 fix: ${subject}"
}

# The commit's own manifest, with the lightning module's single git source rewritten to
# url + commit (the tag and the release checker dropped). The edit is checked twice: awk must
# replace exactly one source, and flatpak-builder's own parse must show exactly that source.
llb_write_manifest() {
    local tmp count
    llbManifestDir="${llbWorkDir}/manifest-${llbSha}"
    mkdir -p "${llbManifestDir}"
    git -C "${llbSrcGit}" show "${llbSha}:${llbCrateListName}" >"${llbManifestDir}/${llbCrateListName}"
    git -C "${llbSrcGit}" show "${llbSha}:${llbManifestName}" >"${llbManifestDir}/upstream.yaml"
    tmp="$(mktemp "${llbManifestDir}/.${llbManifestName}.XXXXXX")"
    awk -v url="${llbUpstreamUrl}" -v sha="${llbSha}" '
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
    flatpak run --user "${llbBuilderId}" "$@"
}

llb_check_manifest() {
    local parsed="${llbManifestDir}/show-manifest.json"
    llb_builder --show-manifest "${llbManifestDir}/${llbManifestName}" >"${parsed}"
    "${llbChecker}" manifest "${llbUpstreamUrl}" "${llbSha}" "${parsed}"
}

# The crate list must match Cargo.lock, or the offline cargo build fails an hour in. The
# commit's own checker does the comparison.
llb_check_crates() {
    local upstreamChecker="${llbManifestDir}/check-crates.py"
    local lockFile="${llbManifestDir}/Cargo.lock"
    git -C "${llbSrcGit}" show "${llbSha}:rust/Cargo.lock" >"${lockFile}"
    git -C "${llbSrcGit}" show "${llbSha}:packaging-ci/tests/test-cargo-sources-lock.py" >"${upstreamChecker}"
    "${llbChecker}" crates "${upstreamChecker}" "${lockFile}" "${llbManifestDir}/${llbCrateListName}"
}

# The build's legs, called by deploy.bash as one top-level statement (and by
# test_build_memory_limit.py). The removal is registered before anything is placed, so every
# way out of the run (a failed leg, a signal) takes the build's drop-in away.
llb_build_legs() {
    plan_on_cleanup llb_build_limit_remove
    plan_deploy_leg "the build's memory limit (${llbBuildMemoryVar})" llb_read_build_memory_max
    plan_deploy_leg "build ${llbSha:0:12} (long the first time)" llb_build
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
# installed into the USER installation from the user flathub remote added above. The full
# compiler stream goes to a log in the work dir; the console gets the progress lines only.
# pipefail carries the builder's status. The build's drop-in is removed before either outcome
# is reported.
llb_build() {
    local rc=0 lines=() since
    llbBuildLog="${llbWorkDir}/build-$(date '+%Y%m%d-%H%M%S').log"
    since="$(date '+%s')" || return 1
    llb_build_limit_place || return 1
    llb_say "    full build output: ${llbBuildLog}"
    llb_builder --user --install-deps-from="${llbFlathubName}" \
        --force-clean --disable-rofiles-fuse --ccache \
        --state-dir="${llbStateDir}" \
        --default-branch="${llbBranch}" \
        --repo="${llbRepoDir}" \
        "${llbBuildDir}" "${llbManifestDir}/${llbManifestName}" 2>&1 \
        | tee "${llbBuildLog}" \
        | awk '/^(Downloading|Fetching|Installing|Updating|Building module|Starting build|Running|Committing|Exporting|Pruning|Cleaning up|Finishing|Cache hit|Error|error:)/ { print; fflush() }' \
        || rc=$?
    llb_build_limit_remove || return 1
    if [[ "${rc}" -ne 0 ]]; then
        mapfile -t lines <"${llbBuildLog}"
        llb_fail "[FAIL] flatpak-builder exited ${rc}; the last lines of ${llbBuildLog}:"
        printf '%s\n' "${lines[@]: -60}" >&2
        if llb_build_oom_seen "${since}"; then
            llb_fail "[FAIL] the build was killed for memory. It runs in Lightning's own Flatpak scope name, and had" \
                "       MemoryMax=${llbBuildMemoryMax} from ${llbBuildMemoryVar} (host_vars, ${llbBuildMemoryDefault} by default)," \
                "       raised over the app's cap ${llbCapMemoryVar} (Plan 00268) for the build only. Raise" \
                "       ${llbBuildMemoryVar}, or set it to infinity, and run again: the build is cached."
        fi
        return 1
    fi
}

# llb_read_installed: sets llbInstalledIsBuilt to 1 when the installed lts-local deploy was
# built from llbSha. flatpak-builder records the build manifest in /app/manifest.json; it is
# read from the deploy on disk, so no Lightning process starts. Fails on a flatpak error.
llb_read_installed() {
    local refs location manifest
    llbInstalledIsBuilt=0
    refs="$(llb_user_app_refs)" || return 1
    if ! llb_has_line "${refs}" "${llbAppId}/$(uname -m)/${llbBranch}"; then
        return 0
    fi
    location="$(flatpak info --user --show-location "${llbAppId}//${llbBranch}")" || return 1
    manifest="$(<"${location}/files/manifest.json")" || return 1
    if grep -Fq -- "\"${llbSha}\"" <<<"${manifest}"; then
        llbInstalledIsBuilt=1
    fi
}

# Sets llbInstallState: current (the built commit is installed), deferred (Lightning runs, so
# nothing is copied or installed this run) or install. flatpak ps lists both installations.
llb_decide_install() {
    local running
    llb_read_installed || return 1
    if [[ "${llbInstalledIsBuilt}" == "1" ]]; then
        llbInstallState="current"
        llb_say "    ${llbAppId}//${llbBranch} is already built from ${llbSha}"
        return 0
    fi
    running="$(flatpak ps --columns=application)" || return 1
    if llb_has_line "${running}" "${llbAppId}"; then
        llbInstallState="deferred"
        llb_say "    Lightning is running; the install of ${llbSha:0:12} waits for a run with it closed." \
            "    One started during the build runs under the build's memory limit, not ${llbCapMemoryVar}," \
            "    until it is quit; started again, it has the cap."
        return 0
    fi
    llbInstallState="install"
    llb_say "    ${llbSha:0:12} is not installed and Lightning is closed: copying the data, then installing"
}

# A run never fails or waits for an open Lightning: the owner talks to the team in it. With the
# built commit already installed there is nothing to do; with Lightning open the install (and
# the data copy before it) waits for the next run with Lightning closed, which reuses the cached
# build. Called by deploy.bash as one top-level statement, and by test_install_deferred.py.
llb_install_legs() {
    plan_deploy_leg "is ${llbSha:0:12} installed, and is Lightning running" llb_decide_install
    case "${llbInstallState}" in
        current)
            llb_say "" "==> LIGHTNING: ${llbSha:0:12} is the installed ${llbBranch} (user installation); nothing to install, no data copy taken"
            return 0
            ;;
        deferred)
            llb_say "" "==> LIGHTNING: built ${llbSha:0:12}; installs on the next run with Lightning closed" \
                "    Lightning is running (either build), so the data copy and the install did not run." \
                "    Keep this plan in meta-deploy.list; the next run with Lightning closed copies the data and" \
                "    installs from the cached build. The installed ${llbBranch}, if any, is unchanged."
            return 0
            ;;
    esac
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
    llb_say "    the installed ${llbAppId}//${llbBranch} was built from ${llbSha}"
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
