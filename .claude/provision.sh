#!/bin/bash
#
# DAEMON-OWNED FILE - do not edit. Deployed into your project by the
# claude-code-hooks-daemon installer and refreshed on every upgrade, so local
# changes are discarded. See CLAUDE/LLM-INSTALL.md, "Which Files Under
# .claude/ Are Yours?", for the full list and the linter exclusions.
#
# Claude Code Hooks Daemon - Provision a fresh checkout (Plan 00477)
#
# A fresh clone of a project that uses the daemon carries the tracked assets
# (hook forwarders, init.sh, settings.json, hooks-daemon.yaml) but not the
# daemon itself: .claude/hooks-daemon/ is gitignored and per-checkout. This
# script builds that local part, at EXACTLY the version the project names, and
# starts the daemon. It is tracked so that it exists before the daemon does.
#
# Usage:
#   bash .claude/provision.sh [--skip-reading-confirmation=<digest>]
#   bash .claude/provision.sh --background
#
# What it does:
#   1. Resolves the expected version: daemon.expected_version in
#      .claude/hooks-daemon.yaml, else the .claude/HOOKS-DAEMON.md header.
#      Unknown or malformed: it stops and says so. It never guesses, and it
#      never installs main.
#   2. Fetches that one TAG (vX.Y.Z, depth 1) into .claude/hooks-daemon/.
#   3. Builds the venv through the clone own venv build path and lock
#      (scripts/venv_bootstrap.sh repair).
#   4. Provisions the relay binary through the clone's own
#      scripts/install/relay_provision.sh, the step install and upgrade run
#      (Plan 00608): the binary built or downloaded for the tag, and the
#      forwarders regenerated for the transport. A failure never aborts or
#      rolls back the sync (the bash transport still enforces every rule), but
#      it is loud: the step's stdout and stderr are printed, the closing lines
#      repeat it, and provision exits 4 instead of 0. Nothing is done when
#      daemon.transport.relay_enabled is false.
#   5. Starts the daemon through init.sh, as a hook would.
#
# A clone at the expected version gets the relay step too, but only when its
# binary is missing, defective or not recorded as deployed for $TAG
# (relay_deploy --check --version-tag), so a rerun retries a failed step. A synced clone gets it
# for the new tag. A --background run never builds or downloads: it reports a
# missing or defective relay and names `hooks-daemon transport on`, or a stale
# but working one and names `bash .claude/provision.sh`, which updates it.
#
# A clone that is already there is SYNCED to the expected version instead
# (a pull changed daemon.expected_version, so the gitignored clone is behind or
# ahead of it). First, in a STAGE under the clone's untracked/, writing nothing
# else of the live clone: the tag fetched from the same URL into a clone of its
# own, its version checked, the target release's own pre-deploy gate run from
# there (the one upgrade runs; it may stop for the reading list, and
# --skip-reading-confirmation=<digest> confirms it), the target's venv built
# there by its own build path and rebound to the live path. Only then the
# switch: the old daemon is stopped, the daemon's state under untracked/ is moved
# into the stage, the stage is swapped in by renames, the old clone is kept
# beside it, and the new daemon is started; the old clone goes once the new
# daemon answers. A marker keeps hooks from starting a daemon mid-switch. A
# clone already at the version is left alone. A failure before the switch
# changes nothing and never stops the old daemon; one during it swaps the old
# clone back and starts its daemon again, and a switch a killed run left
# half-done is undone the same way by the next run.
#
# --background is that sync, started detached by the tracked session-start
# forwarder at every session start (Plan 00477 Task 5.2); it does nothing unless
# a pulled daemon.expected_version names a NEWER version than the clone. It only
# ever syncs an existing clone forward: never a fresh checkout, never a
# downgrade. It waits for the old daemon to be running, takes a lock so two
# syncs never overlap, and records each target version's outcome in
# .claude/hooks-daemon/untracked/background-sync/v<version>.state (its output
# goes to v<version>.log beside it); that file is also the marker that the
# version was attempted, so it is attempted once. The SessionStart version check
# reads it back, and a failure is reported at every session start with the
# command to run by hand. The running daemon serves until the restart.
#
# What it never does:
#   - write a tracked file (everything it creates is under the gitignored
#     .claude/hooks-daemon/), with one exception it reports: the relay step
#     regenerates the forwarders under .claude/hooks/ when they lack the relay
#     guard, which a project that never ran install or upgrade with the relay
#     on has not got;
#   - take the clone URL from the environment or from project config: the URL
#     is the constant below, the same one install.sh trusts;
#   - keep a fetched tag whose version.py does not name the version asked for;
#   - replace a modified clone: one with tracked changes, files outside
#     untracked/, a foreign origin or no git checkout is refused untouched. A
#     clean one is synced; its gitignored build caches outside untracked/
#     (__pycache__ and the like) stay with the old clone;
#   - run config migrations or regenerate docs: moving a PROJECT to a new
#     version is upgrade, which also writes the tracked files.
#
# Hooks never run this. A person or an agent runs it, deliberately.
#

set -euo pipefail
# A git hook names its own repository in these, and they win over git -C.
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE

# The trusted clone source. Keep equal to DAEMON_REPO in install.sh (a test
# asserts it). Deliberately not overridable.
readonly PROVISION_REPO_URL="https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon.git"

_provision_say() {
    printf '%s\n' "$*"
}

_provision_fail() {
    _PROVISION_FAIL_REASON="$1"
    printf 'PROVISION FAILED: %s\n' "$1" >&2
    shift
    local line
    for line in "$@"; do
        printf '  %s\n' "$line" >&2
    done
    exit 1
}

# BEGIN linked-worktree-guard
# No daemon is provisioned or installed inside a LINKED git worktree (one made
# by `git worktree add`): its hooks come from the main checkout's install
# (GitHub issue #597). This block is carried byte-identical in provision.sh,
# install.sh, scripts/upgrade.sh, the skill's install.sh, init.sh and bin/hooks-daemon, because
# each is fetched or deployed standalone and cannot source another;
# tests/integration/test_linked_worktree_refusal.py pins that.

# _hooks_daemon_linked_worktree_main <dir> - succeeds, printing the main
# checkout, when <dir> is inside a linked worktree: its git directory differs
# from the common directory every worktree shares. A plain checkout, the main
# worktree, a directory outside a repository and a host without git return 1.
# git's own GIT_* variables are dropped for that one call: a git hook exports
# them (GIT_DIR overrides -C), so a hook in a worktree would otherwise make
# every directory, the main checkout included, read as that worktree (#1040).
_hooks_daemon_linked_worktree_main() {
    local _dirs _git_dir _common_dir
    command -v git > /dev/null || return 1
    _dirs="$(env -u GIT_DIR -u GIT_WORK_TREE -u GIT_COMMON_DIR -u GIT_INDEX_FILE git -C "$1" rev-parse --path-format=absolute --git-dir --git-common-dir 2>&1)" || return 1
    { IFS= read -r _git_dir && IFS= read -r _common_dir; } <<< "$_dirs" || return 1
    [ "${_git_dir:0:1}" = "/" ] || return 1
    [ "${_common_dir:0:1}" = "/" ] || return 1
    [ "$_git_dir" != "$_common_dir" ] || return 1
    dirname "$_common_dir"
}

# _hooks_daemon_refuse_linked_worktree <what> <dir> - exits 1, naming the main
# checkout, when <dir> is inside a linked worktree; returns 0 otherwise.
_hooks_daemon_refuse_linked_worktree() {
    local _main
    _main="$(_hooks_daemon_linked_worktree_main "$2")" || return 0
    printf '%s\n' \
        "REFUSED: $1 does not run in a linked git worktree." \
        "  $2 is a worktree of the main checkout $_main." \
        "  A daemon is never provisioned or installed inside a worktree. This session" \
        "  should use the main checkout's install (run Claude Code from $_main)," \
        "  or work here without the daemon. Nothing was changed." >&2
    exit 1
}
# END linked-worktree-guard

# The caller confirms it has read the target release's pre-deploy gate listing
# with --skip-reading-confirmation=<digest>, the digest the stop printed. A bare
# flag is passed on as an empty acknowledgement, which matches no listing.
READING_ACKNOWLEDGED=false
READING_ACKNOWLEDGEMENT=""
BACKGROUND=false
for _provision_arg in "$@"; do
    case "$_provision_arg" in
        --background)
            BACKGROUND=true
            ;;
        --skip-reading-confirmation=*)
            READING_ACKNOWLEDGED=true
            READING_ACKNOWLEDGEMENT="${_provision_arg#*=}"
            ;;
        --skip-reading-confirmation)
            READING_ACKNOWLEDGED=true
            READING_ACKNOWLEDGEMENT=""
            ;;
        *)
            _provision_fail "unknown argument: $_provision_arg" \
                "Usage: bash .claude/provision.sh [--skip-reading-confirmation=<digest>]" \
                "       bash .claude/provision.sh --background"
            ;;
    esac
done

_PROVISION_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
_PROVISION_PROJECT_ROOT="$(dirname "$_PROVISION_SCRIPT_DIR")"

[[ "$(basename "$_PROVISION_SCRIPT_DIR")" == ".claude" ]] ||
    _provision_fail "this script must live in the project .claude/ directory (found in $_PROVISION_SCRIPT_DIR)"

# The daemon own repository is set up by scripts/bootstrap-self-install.sh, and
# sourcing init.sh there would report the unconfigured repository instead.
if [[ -f "$_PROVISION_PROJECT_ROOT/src/claude_code_hooks_daemon/version.py" ]]; then
    _provision_fail "this is the hooks-daemon repository itself, not a project that uses it." \
        "Set it up for development with: scripts/bootstrap-self-install.sh"
fi

[[ -f "$_PROVISION_SCRIPT_DIR/init.sh" ]] ||
    _provision_fail "$_PROVISION_SCRIPT_DIR/init.sh is missing." \
        "It is a tracked file of the project; restore it from git, then run this again."

command -v git > /dev/null ||
    _provision_fail "git is not installed." "Install git, then run this again."

_hooks_daemon_refuse_linked_worktree "provision.sh" "$_PROVISION_PROJECT_ROOT"

# init.sh supplies the ONE version resolver and the clone-state probes. Sourcing
# it creates the empty .claude/hooks-daemon/untracked/ skeleton, which is
# expected and handled below.
# shellcheck source=init.sh
source "$_PROVISION_SCRIPT_DIR/init.sh"

DAEMON_DIR="$HOOKS_DAEMON_ROOT_DIR"
if [[ "$DAEMON_DIR" != "$PROJECT_PATH/.claude/hooks-daemon" ]]; then
    _provision_fail "the daemon root is overridden to $DAEMON_DIR (HOOKS_DAEMON_ROOT_DIR)." \
        "Provision only builds the standard location, $PROJECT_PATH/.claude/hooks-daemon."
fi

# ------------------------------------------------------------------
# The switch to another version, and undoing one a killed run left
# ------------------------------------------------------------------
# A sync builds the target in a stage under the clone's gitignored untracked/.
# With the old daemon stopped, the old clone's untracked/ entries (the daemon's
# state) are moved into the stage, each name written to the stage's manifest
# first, and three renames swap it in:
#   1. the live clone                       -> SYNC_ASIDE_DIR, beside it
#   2. SYNC_ASIDE_DIR/untracked/sync-stage  -> the live path
#   3. SYNC_ASIDE_DIR                       -> <live>/untracked/sync-previous
# The old clone stays there until the new daemon answers, then it is renamed to
# sync-previous.discard and removed. A run killed anywhere in between leaves a
# state the next run tells apart by what exists, and undoes (Plan 00477).
readonly SYNC_STAGE_DIR_NAME="sync-stage"
readonly SYNC_PREVIOUS_DIR_NAME="sync-previous"
readonly SYNC_CARRIED_MANIFEST=".sync-carried"
# Under the clone's untracked/. Keep equal to SYNC_STATE_DIR_NAME in
# install/background_sync.py, which reads the state back (a test asserts it).
readonly SYNC_STATE_DIR_NAME="background-sync"
readonly SYNC_STAGE_DIR="$DAEMON_DIR/untracked/$SYNC_STAGE_DIR_NAME"
readonly SYNC_PREVIOUS_DIR="$DAEMON_DIR/untracked/$SYNC_PREVIOUS_DIR_NAME"
readonly SYNC_ASIDE_DIR="$DAEMON_DIR.$SYNC_PREVIOUS_DIR_NAME"

# Rename a directory to a path nothing holds. Should a directory appear there
# first, mv would move the source INTO it; that is undone and is a failure.
_provision_rename() {
    local from="$1" to="$2"
    if [[ -e "$to" || -L "$to" ]]; then
        _provision_say "Cannot rename $from to $to: something is already there."
        return 1
    fi
    mv -- "$from" "$to" || return 1
    if [[ -e "$to/${from##*/}" && ! -e "$from" ]]; then
        mv -- "$to/${from##*/}" "$from"
        _provision_say "Cannot rename $from to $to: a directory appeared there first."
        return 1
    fi
}

# Is this directory only the untracked/ skeleton init.sh creates when a hook
# runs while the live path is empty? Nothing holding a checkout, source, a
# venv or a switch's directories counts.
_provision_is_skeleton() {
    local dir="$1" entry
    local -a entries
    shopt -s nullglob dotglob
    entries=("$dir"/* "$dir"/untracked/*)
    shopt -u nullglob dotglob
    for entry in ${entries[@]+"${entries[@]}"}; do
        case "${entry#"$dir"/}" in
            untracked) ;;
            untracked/venv-* | "untracked/$SYNC_STAGE_DIR_NAME" | "untracked/$SYNC_PREVIOUS_DIR_NAME") return 1 ;;
            untracked/*) ;;
            *) return 1 ;;
        esac
    done
}

# Rename a clone onto the live path, clearing a skeleton a hook left there in
# the instant the path was empty.
_provision_rename_onto_live() {
    if [[ -d "$DAEMON_DIR" ]] && _provision_is_skeleton "$DAEMON_DIR"; then
        rm -rf -- "$DAEMON_DIR"
    fi
    _provision_rename "$1" "$DAEMON_DIR"
}

# A live process, other than this one, holding a switch marker anywhere a switch
# leaves one. Prints its pid; returns 1 when there is none.
_provision_live_switch_holder() {
    local dir marker holder
    for dir in "$DAEMON_DIR" "$SYNC_STAGE_DIR" "$SYNC_ASIDE_DIR" "$SYNC_ASIDE_DIR/untracked/$SYNC_STAGE_DIR_NAME"; do
        marker="$dir/untracked/$_HOOKS_DAEMON_SWITCH_MARKER_NAME"
        [[ -f "$marker" ]] || continue
        holder=""
        IFS= read -r holder < "$marker" || [[ -n "$holder" ]] || continue
        if [[ "$holder" =~ ^[0-9]+$ && "$holder" != "$$" ]] && kill -0 "$holder" 2> /dev/null; then
            printf '%s' "$holder"
            return 0
        fi
    done
    return 1
}

# is_daemon_running, asked afresh. A sync asks about more than one daemon (the
# old one, then the one it starts), and init.sh's helper proves at most one pid
# per process, answering "not proven" for any other; a subshell starts clean.
_provision_daemon_running() (
    _HOOKS_DAEMON_HELPER_KEY=""
    is_daemon_running
)

# Stop the daemon running from the clone, if one is. Returns 1 when it would not.
_provision_stop_daemon() {
    local running=0
    _provision_daemon_running || running=$?
    if ((running == 1)); then
        return 0
    fi
    bash "$DAEMON_DIR/bin/hooks-daemon" stop
}

# Stop the old daemon so the staged target can be swapped in. The config is
# judged by the release being provisioned TO, never by the one running now:
# a config the target wrote holds keys an older release's models forbid, and
# an older CLI validates the whole config before it stops anything, so its
# stop fails with the daemon still up and no switch could ever complete. So
# the target's own CLI, run from the stage, stops the daemon: it reads the
# config with the target's models (and a release carrying this script's
# version reads none at all for `stop`), and stops by the same proof (the
# pid serves this project and is not a reused one). The staged venv's
# editable .pth already names the live src, still the old release here, so
# PYTHONPATH puts the stage's src first.
#
# The old release's CLI is asked only when the target's could not stop it:
# its stop failed, or it reported success while the daemon still runs (a
# release whose runtime paths differ looks in the wrong place). Returns 1,
# with the manual recovery printed, when neither stopped it.
_provision_stop_for_switch() {
    local running=0
    _provision_daemon_running || running=$?
    if ((running == 1)); then
        return 0
    fi
    local venv_python="$SYNC_STAGE_DIR/untracked/$SYNC_NEW_VENV_NAME/bin/python"
    local resolver="$SYNC_STAGE_DIR/scripts/lib/resolve_venv.sh" usable=false
    # The stage's own gate judges its interpreter (it runs, at its venv's major.minor).
    # shellcheck source=/dev/null
    if [[ -n "$SYNC_NEW_VENV_NAME" && -f "$resolver" && -d "$SYNC_STAGE_DIR/src" ]] \
        && (source "$resolver" && venv_python_usable "$venv_python"); then
        usable=true
    fi
    if [[ "$usable" == true ]]; then
        _provision_say "Stopping v$PRESENT_VERSION with the CLI of $TAG ..."
        if PYTHONPATH="$SYNC_STAGE_DIR/src" CLAUDE_HOOKS_DAEMON_CALLER_ROOT="$PROJECT_PATH" \
            "$venv_python" -m claude_code_hooks_daemon.daemon.cli --project-root "$PROJECT_PATH" stop; then
            running=0
            _provision_daemon_running || running=$?
            if ((running == 1)); then
                return 0
            fi
        fi
        _provision_say "The CLI of $TAG did not stop the daemon; asking the CLI of v$PRESENT_VERSION ..."
    fi
    if _provision_stop_daemon; then
        return 0
    fi
    _provision_say "Neither the CLI of $TAG nor that of v$PRESENT_VERSION stopped the running daemon (their output is above)."
    _provision_say "If v$PRESENT_VERSION rejects .claude/hooks-daemon.yaml for keys a newer release added: remove"
    _provision_say "  those keys from it, run this again, then put them back. The daemon is never killed by hand here."
    _provision_say "  See 'Upgrade fails: the old daemon will not stop' in docs/guides/TROUBLESHOOTING.md."
    return 1
}

# Remove the stage, and the target clone and venv in it.
_provision_stage_remove() {
    rm -rf -- "$SYNC_STAGE_DIR"
}

# Move the daemon's state back from the stage to the live untracked/, by the
# manifest written before each entry was moved. An entry the live untracked/
# holds again (a hook re-created it) stays in the stage and goes with it.
_provision_uncarry() {
    local stage_untracked="$SYNC_STAGE_DIR/untracked" name
    while IFS= read -r name; do
        [[ -n "$name" ]] || continue
        if [[ -e "$stage_untracked/$name" || -L "$stage_untracked/$name" ]] \
            && [[ ! -e "$DAEMON_DIR/untracked/$name" ]]; then
            mv -- "$stage_untracked/$name" "$DAEMON_DIR/untracked/$name" || return 1
        fi
    done < "$stage_untracked/$SYNC_CARRIED_MANIFEST"
}

# A background sync's record left at "running" by a process that is gone is
# rewritten as failed, naming the switch that was undone.
_provision_record_interrupted() {
    local state key value status pid line
    local -a states lines
    shopt -s nullglob
    states=("$DAEMON_DIR/untracked/$SYNC_STATE_DIR_NAME"/v*.state)
    shopt -u nullglob
    for state in ${states[@]+"${states[@]}"}; do
        status=""
        pid=""
        lines=()
        while IFS='=' read -r key value; do
            case "$key" in
                status) status="$value" ;;
                pid) pid="$value" ;;
                detail) continue ;;
            esac
            lines+=("$key=$value")
        done < "$state"
        [[ "$status" == "running" && "$pid" =~ ^[0-9]+$ ]] || continue
        if kill -0 "$pid" 2> /dev/null; then
            continue
        fi
        {
            for line in "${lines[@]}"; do
                [[ "$line" == status=* ]] && line="status=failed"
                printf '%s\n' "$line"
            done
            printf 'detail=%s\n' "the sync (pid $pid) was killed during the switch; the previous version was put back"
        } > "$state.tmp.$$" && mv -f "$state.tmp.$$" "$state"
    done
}

# Undo a switch from whatever it left, and start the previous daemon again.
# Returns 0 when no switch had begun or it was undone; 1, with the reason
# printed, when it could not be.
_provision_recover_switch() {
    local recovered=false
    if [[ -d "$SYNC_PREVIOUS_DIR.discard" ]]; then
        rm -rf -- "$SYNC_PREVIOUS_DIR.discard"
    fi
    if [[ -d "$SYNC_ASIDE_DIR" ]]; then
        recovered=true
        if [[ -e "$DAEMON_DIR/.git" ]]; then
            # After the second rename: the target is live, the old clone beside it.
            _provision_rename "$SYNC_ASIDE_DIR" "$SYNC_PREVIOUS_DIR" || return 1
        else
            # After the first: only the old clone, beside an empty live path.
            _provision_rename_onto_live "$SYNC_ASIDE_DIR" || return 1
        fi
    fi
    if [[ -d "$SYNC_PREVIOUS_DIR" ]]; then
        recovered=true
        if ! _provision_stop_daemon; then
            _provision_say "The daemon running from the swapped-in clone did not stop, so the old clone was not put back."
            return 1
        fi
        _provision_rename "$SYNC_PREVIOUS_DIR" "$SYNC_ASIDE_DIR" || return 1
        _provision_rename "$DAEMON_DIR" "$SYNC_ASIDE_DIR/untracked/$SYNC_STAGE_DIR_NAME" || return 1
        _provision_rename_onto_live "$SYNC_ASIDE_DIR" || return 1
    fi
    if [[ -f "$SYNC_STAGE_DIR/untracked/$SYNC_CARRIED_MANIFEST" ]]; then
        recovered=true
        _provision_uncarry || return 1
    fi
    [[ "$recovered" == true ]] || return 0

    _provision_stage_remove
    rm -f "$DAEMON_DIR/untracked/$_HOOKS_DAEMON_SWITCH_MARKER_NAME"
    _provision_record_interrupted
    local previous
    previous="$(_clone_version)" || previous="unreadable"
    if bash "$DAEMON_DIR/bin/hooks-daemon" restart; then
        _provision_say "RECOVERED: a switch to another version was undone; v$previous is back in place and its daemon was started again."
    else
        _provision_say "RECOVERED: a switch to another version was undone; v$previous is back in place."
        _provision_say "WARNING: its daemon did not start, and none is running. Try: $DAEMON_DIR/bin/hooks-daemon restart"
        _provision_say "  If that reports an invalid .claude/hooks-daemon.yaml, v$previous does not know keys a newer"
        _provision_say "  release added: remove those keys, run 'bash .claude/provision.sh' again, then put them back."
        _provision_say "  See 'Upgrade fails: the old daemon will not stop' in docs/guides/TROUBLESHOOTING.md."
    fi
}

if _PROVISION_SWITCH_HOLDER="$(_provision_live_switch_holder)"; then
    if [[ "$BACKGROUND" == true ]]; then
        _provision_say "Another provision (pid $_PROVISION_SWITCH_HOLDER) is switching the daemon clone; nothing to do."
        exit 0
    fi
    _provision_fail "another provision (pid $_PROVISION_SWITCH_HOLDER) is switching the daemon clone to another version right now." \
        "Nothing was changed. Wait for it to finish, then run this again."
fi
if ! _provision_recover_switch; then
    _provision_fail "a switch to another version that a killed run left half-done could not be undone (the reason is above)." \
        "Nothing else was changed. Fix that, then run this again: it retries the undo first."
fi

# ------------------------------------------------------------------
# Step 1: which version?
# ------------------------------------------------------------------
if ! _resolve_expected_version; then
    if [[ "$_HOOKS_DAEMON_EXPECTED_VERSION_SOURCE" == "config-invalid" ]]; then
        _provision_fail "daemon.expected_version in .claude/hooks-daemon.yaml is not X.Y.Z." \
            "It must be a released version such as 3.68.0 (no v prefix, no branch name)." \
            "Correct it in that file, commit it, then run this again."
    fi
    _provision_fail "the daemon version this project expects is unknown." \
        "Neither daemon.expected_version in .claude/hooks-daemon.yaml nor the" \
        "  .claude/HOOKS-DAEMON.md header names one, and provision will not guess." \
        "Ask whoever maintains the project, or set daemon.expected_version to the" \
        "  released version the project was last upgraded to, commit it, and run this again."
fi
VERSION="$_HOOKS_DAEMON_EXPECTED_VERSION"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] ||
    _provision_fail "refusing to use $VERSION as a git tag: it is not X.Y.Z."
TAG="v$VERSION"

_provision_say "Provisioning the hooks daemon $TAG for this checkout (version from $_HOOKS_DAEMON_EXPECTED_VERSION_SOURCE)."

# ------------------------------------------------------------------
# Syncing a clone that is already here (Plan 00477 Tasks 5.2a, 5.2)
# ------------------------------------------------------------------
# The same gate, python floor and time limit scripts/upgrade_version.sh uses.
readonly GATE_PYTHON_FLOOR="3.11"
readonly GATE_TIMEOUT_SECONDS=300
readonly GATE_NEEDS_ACKNOWLEDGEMENT=3
readonly SYNC_STAMP_FILE=".daemon-version"

# How far a sync has got: staged (beside the live daemon, which is untouched),
# then switching (the old daemon is being stopped, or is down).
SYNC_PHASE="staged"
PRESENT_VERSION=""
# The live venv's name, which stays with the old clone, and the staged venv's
# name once it is rebound to the live path.
SYNC_OLD_VENV_NAME=""
SYNC_NEW_VENV_NAME=""
# Set when the relocated venv failed its check and was rebuilt in place: why.
SYNC_VENV_NOTE=""

_provision_clone_git() {
    git -C "$DAEMON_DIR" "$@"
}

# The version a version.py text names, by the rule init.sh applies to the file
# (_clone_version).
_provision_version_in_text() {
    local line
    line="$(grep -m1 -oE '^__version__ = "[0-9]+\.[0-9]+\.[0-9]+"' <<< "$1")" || return 1
    line="${line#*\"}"
    printf '%s' "${line%\"}"
}

# Refuse before anything in the clone has changed: the reason, the manual route.
_provision_sync_refuse() {
    local reason="$1"
    shift
    _provision_fail "$reason" ${@+"$@"} \
        "The clone was not touched." \
        "To move the whole project to another version, use: /hooks-daemon upgrade" \
        "To have provision build a fresh clone instead, move $DAEMON_DIR aside and run this again."
}

# The checks that decide whether provision may touch this clone at all. Sets
# SYNC_OLD_VENV_NAME when the live venv is one of the clone's own.
_provision_sync_preflight() {
    local toplevel real_dir origin dirty line count=0
    local -a shown=()
    if [[ ! -e "$DAEMON_DIR/.git" ]]; then
        _provision_sync_refuse "$DAEMON_DIR is not a git checkout, so there is no version to sync from."
    fi
    if ! toplevel="$(_provision_clone_git rev-parse --show-toplevel)"; then
        _provision_sync_refuse "$DAEMON_DIR is not a git checkout that git can read."
    fi
    real_dir="$(cd "$DAEMON_DIR" && pwd -P)"
    if [[ "$toplevel" != "$real_dir" ]]; then
        _provision_sync_refuse "$DAEMON_DIR is not a git checkout of its own (git sees $toplevel)."
    fi
    if ! origin="$(_provision_clone_git config --get remote.origin.url)"; then
        origin=""
    fi
    if [[ "$origin" != "$PROVISION_REPO_URL" ]]; then
        _provision_sync_refuse "the clone's origin is ${origin:-not set}, not $PROVISION_REPO_URL." \
            "Provision fetches only from that URL, and only into a clone that came from it."
    fi
    if ! dirty="$(_provision_clone_git status --porcelain --untracked-files=all -- . ':(exclude)untracked')"; then
        _provision_sync_refuse "git could not report the state of the clone."
    fi
    if [[ -n "$dirty" ]]; then
        while IFS= read -r line; do
            count=$((count + 1))
            if [[ "$count" -le 10 ]]; then
                shown+=("$line")
            fi
        done <<< "$dirty"
        _provision_sync_refuse "the clone has local changes outside untracked/, and a sync would carry them across versions." \
            "Commit, move or discard them yourself first. Changed ($count):" \
            "${shown[@]}"
    fi
    local old_venv
    if old_venv="$(_provision_own_venv_dir)"; then
        SYNC_OLD_VENV_NAME="${old_venv##*/}"
    fi
}

# The venv the resolver chose, when it is one of this clone's own
# (untracked/venv-*), as a physical path comparison: an override naming another
# interpreter is neither read for a stamp nor moved. Prints the directory.
_provision_own_venv_dir() {
    local venv_dir="${PYTHON_CMD%/bin/*}" venv_real daemon_real
    venv_real="$(cd "$venv_dir" && pwd -P)" || return 1
    daemon_real="$(cd "$DAEMON_DIR" && pwd -P)" || return 1
    case "$venv_real" in
        "$daemon_real"/untracked/venv-*) printf '%s' "$venv_dir" ;;
        *) return 1 ;;
    esac
}

# The target release's own pre-deploy gate, run from the staged tree the way
# scripts/upgrade_version.sh runs it: under env -i, a standard-library-only Python found in a trusted system
# location, a verdict file only this function can write. The FROM side is the
# installed version (the venv stamp, else the clone's version before the sync) and
# the TO side is the target. Exit 0 proceeds, 3 stops for the reading, anything
# else could not decide. A target that predates the gate has none to run, exactly
# as upgrading to it runs none.
_provision_gate() (
    local gate_script="$SYNC_STAGE_DIR/src/claude_code_hooks_daemon/install/upgrade_gate_standalone.py"
    local sanitise="$SYNC_STAGE_DIR/scripts/install/env_sanitise.sh"
    local discovery="$SYNC_STAGE_DIR/scripts/lib/python_discovery.sh"
    if [[ ! -f "$gate_script" ]]; then
        _provision_say "$TAG predates the pre-deploy gate, so there is none to run (upgrading to it runs none either)."
        exit 0
    fi
    if [[ ! -f "$sanitise" || ! -f "$discovery" ]]; then
        printf 'The pre-deploy gate of %s cannot run: scripts/install/env_sanitise.sh or scripts/lib/python_discovery.sh is missing.\n' "$TAG" >&2
        exit 1
    fi
    # shellcheck source=/dev/null
    source "$sanitise"
    # shellcheck source=/dev/null
    source "$discovery"
    local PATH
    PATH="$(_gate_trusted_path)"

    local gate_python env_bin od_bin timeout_bin nonce verdict_dir verdict_file
    if ! gate_python="$(unset HOOKS_DAEMON_PYTHON HOOKS_DAEMON_VENV_PATH; find_latest_python "$GATE_PYTHON_FLOOR" "$SYNC_STAGE_DIR/pyproject.toml")"; then
        printf 'No Python %s+ interpreter for the pre-deploy gate in a system location (%s).\n' "$GATE_PYTHON_FLOOR" "$GATE_SAFE_PATH" >&2
        exit 1
    fi
    if ! env_bin="$(_gate_tool env)" || ! od_bin="$(_gate_tool od)"; then
        printf 'The pre-deploy gate needs env and od from a system location (%s).\n' "$GATE_SAFE_PATH" >&2
        exit 1
    fi
    nonce="$("$od_bin" -An -N16 -tx1 /dev/urandom)" || nonce=""
    nonce="${nonce//[[:space:]]/}"
    if [[ -z "$nonce" ]] || ! verdict_dir="$(mktemp -d -p /tmp)"; then
        printf 'Could not set up the pre-deploy gate verdict file (no /dev/urandom, or mktemp failed).\n' >&2
        exit 1
    fi
    verdict_file="$verdict_dir/verdict"

    # The installed side: the venv stamp when the venv is one of this clone own,
    # else the version the clone reported before the checkout.
    local installed_stamp="" venv_dir
    if venv_dir="$(_provision_own_venv_dir)" && [[ -f "$venv_dir/$SYNC_STAMP_FILE" ]]; then
        IFS= read -r installed_stamp < "$venv_dir/$SYNC_STAMP_FILE" || [[ -n "$installed_stamp" ]]
    fi
    local -a gate_args=(
        --daemon-dir "$SYNC_STAGE_DIR"
        --project-root "$PROJECT_PATH"
        --to "$TAG"
        --target-stamp "$TAG"
        --target-ref "$TAG"
    )
    if [[ -n "$installed_stamp" ]]; then
        gate_args+=(--installed-stamp "$installed_stamp")
    else
        gate_args+=(--from "$PRESENT_VERSION")
    fi
    if [[ "$READING_ACKNOWLEDGED" == true ]]; then
        gate_args+=(--acknowledgement "$READING_ACKNOWLEDGEMENT")
    fi
    gate_args+=(--verdict-file "$verdict_file" --nonce "$nonce")

    local -a runner=("$env_bin" -i "PATH=$GATE_SAFE_PATH" "LANG=C.UTF-8")
    if [[ -n "${HOME:-}" ]]; then
        runner+=("HOME=$HOME")
    fi
    if timeout_bin="$(_gate_tool timeout)"; then
        runner+=("$timeout_bin" "$GATE_TIMEOUT_SECONDS")
    else
        printf 'No timeout command in a system location, so the gate runs without a time limit.\n' >&2
    fi
    _provision_say "Pre-deploy gate: what moving from v$PRESENT_VERSION to $TAG changes (run by $gate_python) ..."
    local gate_output gate_exit=0
    gate_output="$("${runner[@]}" "$gate_python" -I -S "$gate_script" "${gate_args[@]}" 2>&1)" || gate_exit=$?
    printf '%s\n' "$gate_output" >&2

    # A zero exit counts only with the verdict file this run's nonce heads.
    local nonce_line="" line="" verdict=""
    if [[ -f "$verdict_file" && ! -L "$verdict_file" && -O "$verdict_file" ]]; then
        {
            IFS= read -r nonce_line || nonce_line=""
            while IFS= read -r line; do
                case "$line" in
                    verdict=*) verdict="${line#verdict=}" ;;
                esac
            done
        } < "$verdict_file"
    fi
    rm -rf -- "$verdict_dir"
    if [[ "$gate_exit" -eq 0 ]] && { [[ "$nonce_line" != "nonce=$nonce" ]] || [[ "$verdict" != "proceed" ]]; }; then
        printf 'The pre-deploy gate exited 0 without writing this run verdict; %s did not run the gate.\n' "$gate_python" >&2
        exit 1
    fi
    if [[ "$gate_exit" -eq "$GATE_NEEDS_ACKNOWLEDGEMENT" ]]; then
        if [[ "$gate_output" =~ --skip-reading-confirmation=([^[:space:]]+) ]]; then
            printf 'Read every document listed above, then run:\n  bash .claude/provision.sh --skip-reading-confirmation=%s\n' "${BASH_REMATCH[1]}" >&2
        fi
        exit "$GATE_NEEDS_ACKNOWLEDGEMENT"
    fi
    exit "$gate_exit"
)

# The target as a clone of its own in the stage, the one tag fetched from the
# fixed URL. Nothing of the live clone, its git directory included, is written.
# A stage a killed sync or a stop for the reading left is replaced. Fails, and exits,
# when the tag cannot be fetched or does not name its own version.
_provision_stage_target() {
    local -a stage_git=(git -C "$SYNC_STAGE_DIR")
    _provision_stage_remove
    mkdir -p "$SYNC_STAGE_DIR"
    if ! "${stage_git[@]}" -c init.defaultBranch=main init -q \
        || ! "${stage_git[@]}" remote add origin "$PROVISION_REPO_URL"; then
        _provision_stage_remove
        _provision_fail "could not create a git checkout at $SYNC_STAGE_DIR." "The clone was not changed."
    fi
    if ! "${stage_git[@]}" fetch -q --depth 1 origin "refs/tags/$TAG:refs/tags/$TAG"; then
        _provision_stage_remove
        _provision_fail "could not fetch tag $TAG from $PROVISION_REPO_URL." \
            "Check that $TAG is a released version and that this machine can reach the repository." \
            "The clone was not changed."
    fi
    local tag_source tag_version=""
    if ! tag_source="$("${stage_git[@]}" show "refs/tags/$TAG:src/claude_code_hooks_daemon/version.py")"; then
        _provision_stage_remove
        _provision_fail "tag $TAG has no src/claude_code_hooks_daemon/version.py." \
            "The clone was not changed. Report this: a release tag should name its own version."
    fi
    if ! tag_version="$(_provision_version_in_text "$tag_source")"; then
        tag_version=""
    fi
    if [[ "$tag_version" != "$VERSION" ]]; then
        _provision_stage_remove
        _provision_fail "tag $TAG carries daemon version ${tag_version:-unreadable}, not $VERSION." \
            "The clone was not changed. Report this: a release tag should name its own version."
    fi
    if ! "${stage_git[@]}" -c advice.detachedHead=false checkout -q "refs/tags/$TAG"; then
        _provision_sync_abort "could not check out $TAG in the stage at $SYNC_STAGE_DIR."
    fi
}

# Replace each FROM with its TO in a text file, byte for byte, keeping its mode.
# Args: the file, then FROM TO pairs, applied in order.
_provision_replace_in_file() (
    LC_ALL=C
    local file="$1" content
    shift
    content="$(cat -- "$file" && printf x)" || exit 1
    content="${content%x}"
    while (($# >= 2)); do
        content="${content//"$1"/"$2"}"
        shift 2
    done
    printf '%s' "$content" > "$file"
)

# Rebind the stage's venv to the live path the stage is about to be renamed to.
#
# A venv is bound to the absolute path it was built at in two ways. Its NAME:
# the resolver looks for venv-<path slug>-<interpreter> under the clone. And
# TEXT files that spell the path: the editable install's .pth (<stage>/src) and
# direct_url.json, console-script shebangs, the activate scripts and
# .daemon-metadata.json. Nothing else holds it: bin/python links to the base
# interpreter, outside both paths, and a cached .pyc is not trusted for its
# path (importlib gives the code object the path it was loaded from). So the
# stage's path becomes the live one in every text file of the venv, and the
# venv takes the live path's name; renaming the whole stage onto the live path
# then makes every path it names true. Returns 1 when the venv is not the one
# the stage's build made, or a file still names the stage.
_provision_rebind_stage_venv() {
    local fingerprints="$SYNC_STAGE_DIR/scripts/install/python_fingerprint.sh"
    local -a built
    shopt -s nullglob
    built=("$SYNC_STAGE_DIR"/untracked/venv-*)
    shopt -u nullglob
    if [[ "${#built[@]}" -ne 1 || ! -f "$fingerprints" ]]; then
        _provision_say "The stage holds ${#built[@]} venvs, or no scripts/install/python_fingerprint.sh; expected one venv it built."
        return 1
    fi
    local venv="${built[0]}" stage_fp live_fp stage_path live_path stage_real live_real
    # shellcheck source=/dev/null
    stage_fp="$(source "$fingerprints" && python_venv_fingerprint "$venv/bin/python" "$SYNC_STAGE_DIR")" || return 1
    # shellcheck source=/dev/null
    live_fp="$(source "$fingerprints" && python_venv_fingerprint "$venv/bin/python" "$DAEMON_DIR")" || return 1
    if [[ "${venv##*/}" != "venv-$stage_fp" ]]; then
        _provision_say "The stage's venv is ${venv##*/}, not venv-$stage_fp, the one its build names."
        return 1
    fi
    stage_path="$(cd "$SYNC_STAGE_DIR" && pwd)" && live_path="$(cd "$DAEMON_DIR" && pwd)" || return 1
    stage_real="$(cd "$SYNC_STAGE_DIR" && pwd -P)" && live_real="$(cd "$DAEMON_DIR" && pwd -P)" || return 1
    local -a pairs=(
        "$stage_path/untracked/venv-$stage_fp" "$live_path/untracked/venv-$live_fp"
        "$stage_real/untracked/venv-$stage_fp" "$live_real/untracked/venv-$live_fp"
        "$stage_path" "$live_path"
        "$stage_real" "$live_real"
        "$stage_fp" "$live_fp"
    )
    local file
    local -a files=()
    while IFS= read -r -d '' file; do
        files+=("$file")
    done < <(grep -rlIF --null -e "$stage_path" -e "$stage_real" -- "$venv")
    for file in ${files[@]+"${files[@]}"}; do
        _provision_replace_in_file "$file" "${pairs[@]}" || return 1
    done

    SYNC_NEW_VENV_NAME="venv-$live_fp"
    local rebound="$SYNC_STAGE_DIR/untracked/$SYNC_NEW_VENV_NAME" search=0
    if [[ "$venv" != "$rebound" ]]; then
        _provision_rename "$venv" "$rebound" || return 1
    fi
    grep -rqIF -e "$stage_path" -e "$stage_real" -- "$rebound" || search=$?
    if ((search != 1)); then
        _provision_say "A file in $rebound still names the stage, or the venv could not be searched (grep exit $search)."
        return 1
    fi
    _provision_say "The venv for $TAG was rebound to $live_path (${#files[@]} files named the stage)."
}

# Can the new daemon run from the venv the swap put in place? init.sh's own
# pre-start check (validate_venv: the resolver, then the package import), and
# two facts the swap must have made true: the resolver chose the rebound venv,
# and the package loads from the live clone's src. Prints why not.
_provision_venv_healthy() (
    local expected="$DAEMON_DIR/untracked/$SYNC_NEW_VENV_NAME/bin/python" loaded loaded_dir live_src
    PYTHON_CMD=""
    if ! validate_venv; then
        printf '%s' "$VENV_ERROR"
        exit 1
    fi
    if [[ "$PYTHON_CMD" != "$expected" ]]; then
        printf 'the resolver chose %s, not the relocated %s' "$PYTHON_CMD" "$expected"
        exit 1
    fi
    if ! loaded="$("$PYTHON_CMD" -c 'import claude_code_hooks_daemon; print(claude_code_hooks_daemon.__file__)')"; then
        printf 'claude_code_hooks_daemon could not be imported to say where it loads from'
        exit 1
    fi
    live_src="$(cd "$DAEMON_DIR/src" && pwd -P)" || exit 1
    if ! loaded_dir="$(cd "${loaded%/*}" && pwd -P)" || [[ "$loaded_dir/" != "$live_src/"* ]]; then
        printf 'claude_code_hooks_daemon loads from %s, not from %s' "$loaded" "$live_src"
        exit 1
    fi
)

# Swap the staged target in for the live clone and start its daemon; the old
# clone goes only once the new daemon answers. See "The switch to another
# version" above for the renames, and _provision_recover_switch for their undo.
_provision_switch() {
    local live_untracked="$DAEMON_DIR/untracked" stage_untracked="$SYNC_STAGE_DIR/untracked"
    local marker="$_HOOKS_DAEMON_SWITCH_MARKER_NAME" entry name
    local manifest="$stage_untracked/$SYNC_CARRIED_MANIFEST"

    # The marker keeps hooks from starting a daemon until the new one is up. It
    # is held in the live untracked/ and in the stage's, which becomes it. The
    # manifest records that the switch has begun, and what it carried.
    SYNC_PHASE="switching"
    printf '%s\n' "$$" > "$live_untracked/$marker"
    printf '%s\n' "$$" > "$stage_untracked/$marker"
    : > "$manifest"
    _provision_say "Stopping v$PRESENT_VERSION to switch to $TAG ..."
    if ! _provision_stop_for_switch; then
        _provision_sync_abort "the running daemon v$PRESENT_VERSION did not stop, so the clone was not switched."
    fi

    # The stage keeps only the rebound venv of what its build left in untracked/.
    # The old clone's untracked/, the daemon's state, moves into it, except the
    # old venv, which stays with the old clone.
    local -a stage_entries live_entries
    shopt -s nullglob dotglob
    stage_entries=("$stage_untracked"/*)
    live_entries=("$live_untracked"/*)
    shopt -u nullglob dotglob
    for entry in ${stage_entries[@]+"${stage_entries[@]}"}; do
        case "${entry##*/}" in
            "$SYNC_NEW_VENV_NAME" | "$marker" | "$SYNC_CARRIED_MANIFEST") ;;
            *) rm -rf -- "$entry" ;;
        esac
    done
    for entry in ${live_entries[@]+"${live_entries[@]}"}; do
        name="${entry##*/}"
        case "$name" in
            "$SYNC_STAGE_DIR_NAME" | "$marker" | "$SYNC_OLD_VENV_NAME") continue ;;
        esac
        if [[ -e "$stage_untracked/$name" || -L "$stage_untracked/$name" ]]; then
            continue
        fi
        printf '%s\n' "$name" >> "$manifest"
        if ! mv -- "$entry" "$stage_untracked/$name"; then
            _provision_sync_abort "could not move $entry into the stage."
        fi
    done

    if ! _provision_rename "$DAEMON_DIR" "$SYNC_ASIDE_DIR" \
        || ! _provision_rename_onto_live "$SYNC_ASIDE_DIR/untracked/$SYNC_STAGE_DIR_NAME" \
        || ! _provision_rename "$SYNC_ASIDE_DIR" "$SYNC_PREVIOUS_DIR"; then
        _provision_sync_abort "could not swap the staged $TAG in for the clone."
    fi

    # The rebind is proven on the uv of today only: a path a later uv writes
    # where a text rewrite cannot see it fails this check, and the venv is then
    # rebuilt in place by the clone's own build path, with the daemon down.
    local unhealthy rebuilt_unhealthy=""
    if ! unhealthy="$(_provision_venv_healthy)"; then
        _provision_say "The relocated venv failed its check: $unhealthy"
        _provision_say "Rebuilding it in place with the clone's scripts/venv_bootstrap.sh (the daemon stays down meanwhile) ..."
        rm -rf -- "$live_untracked/${SYNC_NEW_VENV_NAME:?}"
        if ! bash "$DAEMON_DIR/scripts/venv_bootstrap.sh" repair "$DAEMON_DIR" \
            || ! rebuilt_unhealthy="$(_provision_venv_healthy)"; then
            _provision_sync_abort "the relocated venv failed its check ($unhealthy), and rebuilding it in place failed${rebuilt_unhealthy:+ ($rebuilt_unhealthy)}."
        fi
        SYNC_VENV_NOTE="the relocated venv failed its check ($unhealthy) and was rebuilt in place"
    fi

    # restart returns 0 once the started daemon answers on its socket; its PID
    # file is checked as well.
    _provision_say "Starting the daemon at $TAG ..."
    if ! bash "$DAEMON_DIR/bin/hooks-daemon" restart; then
        _provision_sync_abort "the daemon did not start at $TAG."
    fi
    local running=0
    _provision_daemon_running || running=$?
    if ((running != 0)); then
        _provision_sync_abort "the daemon at $TAG did not answer after it was started."
    fi
    rm -f "$live_untracked/$marker" "$manifest"
    # Renamed first, so a removal cut short is never taken for an old clone to put back.
    if mv -- "$SYNC_PREVIOUS_DIR" "$SYNC_PREVIOUS_DIR.discard"; then
        rm -rf -- "$SYNC_PREVIOUS_DIR.discard"
    else
        _provision_say "WARNING: the old clone at $SYNC_PREVIOUS_DIR could not be removed; delete it by hand."
    fi
}

# Undo a sync that failed, and fail loudly. Before the switch nothing live was
# touched: only the stage goes. After it began: the old clone, its venv and the
# daemon's state are put back and its daemon started again.
_provision_sync_abort() {
    local what="$1"
    if [[ "$SYNC_PHASE" == "staged" ]]; then
        _provision_stage_remove
        _provision_fail "$what" \
            "Nothing in the clone changed, and the running daemon v$PRESENT_VERSION was never stopped. No tracked file was changed."
    fi
    if ! _provision_recover_switch; then
        _provision_fail "$what" \
            "The previous version v$PRESENT_VERSION could NOT be put back (the reason is above)." \
            "Run this again: it retries putting it back first. No tracked file was changed."
    fi
    _provision_fail "$what" "The previous version v$PRESENT_VERSION is back in place. No tracked file was changed."
}

_provision_sync_clone() {
    _provision_say "The daemon clone is at v$PRESENT_VERSION and this project expects $TAG: syncing it."
    _provision_sync_preflight

    # In the stage, beside the live daemon: the target's clone, its gate, and
    # its venv, built and rebound to the live path. Nothing the running daemon
    # imports from is touched, so any failure here leaves it serving as it was.
    _provision_say "Fetching $TAG from $PROVISION_REPO_URL into $SYNC_STAGE_DIR ..."
    _provision_stage_target

    local gate_status=0
    _provision_gate || gate_status=$?
    if [[ "$gate_status" -eq "$GATE_NEEDS_ACKNOWLEDGEMENT" ]]; then
        # The stage holds the documents just listed; the next sync replaces it.
        _provision_say ""
        _provision_say "PROVISION STOPPED before changing anything: the target release asks for its reading list to be confirmed."
        _provision_say "The clone is still at v$PRESENT_VERSION; no venv was built and the daemon was not stopped."
        _provision_say "The documents stay in $SYNC_STAGE_DIR until the next run of this script."
        exit "$GATE_NEEDS_ACKNOWLEDGEMENT"
    elif [[ "$gate_status" -ne 0 ]]; then
        _provision_sync_abort "the pre-deploy gate of $TAG could not decide (its output is above)."
    fi

    local stage_bootstrap="$SYNC_STAGE_DIR/scripts/venv_bootstrap.sh"
    if [[ ! -f "$stage_bootstrap" ]]; then
        _provision_sync_abort "$TAG predates the venv build driver (scripts/venv_bootstrap.sh)."
    fi
    _provision_say "Building the venv for $TAG beside the running daemon (this can take a while on a cold cache) ..."
    if ! bash "$stage_bootstrap" repair "$SYNC_STAGE_DIR"; then
        _provision_sync_abort "the venv for $TAG could not be built (the output above says which condition failed)."
    fi
    if ! _provision_rebind_stage_venv; then
        _provision_sync_abort "the venv built for $TAG could not be rebound to $DAEMON_DIR (the reason is above)."
    fi

    _provision_switch

    _provision_say ""
    _provision_say "SYNCED: the hooks daemon moved from v$PRESENT_VERSION to $TAG and was restarted."
    if [[ -n "$SYNC_VENV_NOTE" ]]; then
        _provision_say "Note: $SYNC_VENV_NOTE."
    fi
    _provision_relay_after_build
    _provision_closing_notes --says-no-tracked-change
}

# BEGIN upgrade-lock
# The shared upgrade lock. Every route that moves the daemon clone (upgrade.sh
# and provision.sh, foreground and background) takes this ONE lock; the block is
# carried byte-identical in both scripts (tests/integration/test_upgrade_lock.py
# pins that), because each is fetched or deployed standalone and cannot source
# the other. The functions print nothing: callers read the return code and
# $_UPGRADE_LOCK_HOLDER.
#
# The lock is a file created with noclobber (O_CREAT|O_EXCL), never a directory,
# holding the owner record (token, host, boot_id, pidns, pid, pid_start,
# started, purpose). The owner rewrites <lock>.beat from a background loop that
# ends when the owner process is gone. A lock is taken over only when its owner
# is provably dead (same boot and pid namespace, pid gone or reused) or expired
# (no sign of life for _UPGRADE_LOCK_EXPIRY_SECONDS), and the takeover itself is
# serialised by numbered generations <lock>.takeover.<N>, each made with an
# exclusive create and never removed by another taker. Release removes the lock only if it still
# carries this run's token. No process is ever signalled.
_UPGRADE_LOCK_HEARTBEAT_SECONDS="${_UPGRADE_LOCK_HEARTBEAT_SECONDS:-20}"
_UPGRADE_LOCK_EXPIRY_SECONDS=600
_UPGRADE_LOCK_TAKEOVER_STALE_SECONDS=60
_UPGRADE_LOCK_FILE=""
_UPGRADE_LOCK_TOKEN=""
_UPGRADE_LOCK_HEARTBEAT_PID=""
_UPGRADE_LOCK_HOLDER=""
_UPGRADE_LOCK_REC=""
_UPGRADE_LOCK_CREATE_ERR=""

# _git_answers_for_another <dir> - succeeds when <dir> has a .git that git cannot
# use, so that git answers for the repository around <dir> instead.
_git_answers_for_another() {
    local _prefix
    [[ -e "$1/.git" || -L "$1/.git" ]] || return 1
    _prefix="$(git -C "$1" rev-parse --show-prefix 2> /dev/null)" || return 1
    [[ -n "$_prefix" ]]
}

# _upgrade_lock_path <project-root> - the lock file: inside the git common
# directory (shared by every worktree, never tracked, never in git status),
# else <root>/.claude/ for a project without a repository that git can use.
_upgrade_lock_path() {
    local _root="$1" _common _resolved
    if ! _git_answers_for_another "$_root" \
        && _common="$(git -C "$_root" rev-parse --git-common-dir 2>&1)"; then
        case "$_common" in
            /*) ;;
            *) _common="$_root/$_common" ;;
        esac
        if _resolved="$(cd "$_common" && pwd -P)"; then
            printf '%s/hooks-daemon-upgrade.lock\n' "$_resolved"
            return 0
        fi
    fi
    printf '%s/.claude/hooks-daemon-upgrade.lock\n' "$_root"
}

# _upgrade_lock_mtime <file> - the file's modification time in epoch seconds.
_upgrade_lock_mtime() {
    local _out
    if _out="$(stat -c %Y "$1" 2>&1)"; then
        printf '%s\n' "$_out"
        return 0
    fi
    if _out="$(stat -f %m "$1" 2>&1)"; then
        printf '%s\n' "$_out"
        return 0
    fi
    return 1
}

# _upgrade_lock_pid_start <pid> - field 22 of /proc/<pid>/stat, which tells a
# pid from a later process that reused the number.
_upgrade_lock_pid_start() {
    local _stat _fields
    _stat="$(cat "/proc/$1/stat" 2>&1)" || return 1
    _stat="${_stat##*) }"
    read -r -a _fields <<< "$_stat"
    [ -n "${_fields[19]:-}" ] || return 1
    printf '%s\n' "${_fields[19]}"
}

# _upgrade_lock_pid_alive <pid> - the process exists and is not a zombie.
_upgrade_lock_pid_alive() {
    local _stat _out
    if [ -r /proc/self/stat ]; then
        _stat="$(cat "/proc/$1/stat" 2>&1)" || return 1
        _stat="${_stat##*) }"
        case "$_stat" in
            Z* | X*) return 1 ;;
        esac
        return 0
    fi
    _out="$(ps -p "$1" 2>&1)" || return 1
    return 0
}

# _upgrade_lock_read <file> - load the file into $_UPGRADE_LOCK_REC.
_upgrade_lock_read() {
    _UPGRADE_LOCK_REC=""
    _UPGRADE_LOCK_REC="$(cat "$1" 2>&1)" || { _UPGRADE_LOCK_REC=""; return 1; }
}

# _upgrade_lock_rec_field <key> - a value from the loaded record.
_upgrade_lock_rec_field() {
    local _line
    while IFS= read -r _line; do
        case "$_line" in
            "$1="*) printf '%s\n' "${_line#*=}"; return 0 ;;
        esac
    done <<< "$_UPGRADE_LOCK_REC"
    return 1
}

# _upgrade_lock_proc_is_ours - /proc describes this shell's pid namespace. Not
# so in a pid namespace whose /proc was never remounted: there a pid of ours
# names some other process (or none) in /proc, so a pid proves nothing.
_upgrade_lock_proc_is_ours() {
    local _self="" _rest
    [ -r /proc/self/stat ] || return 1
    read -r _self _rest < /proc/self/stat || return 1
    [ "$_self" = "$BASHPID" ]
}

# _upgrade_lock_pidns - this process's pid namespace, or empty when /proc cannot
# vouch for its pids (which sends every judge to the expiry rule).
_upgrade_lock_pidns() {
    _upgrade_lock_proc_is_ours || return 1
    readlink /proc/self/ns/pid
}

# _upgrade_lock_record <token> <purpose> - the owner record of THIS process.
_upgrade_lock_record() {
    local _host _boot _ns _start
    _host="${HOSTNAME:-}"
    if [ -z "$_host" ]; then
        _host="$(hostname 2>&1)" || _host="unknown"
    fi
    _boot="$(cat /proc/sys/kernel/random/boot_id 2>&1)" || _boot=""
    _ns="$(_upgrade_lock_pidns 2>&1)" || _ns=""
    _start="$(_upgrade_lock_pid_start "$$")" || _start=""
    printf 'token=%s\nhost=%s\nboot_id=%s\npidns=%s\npid=%s\npid_start=%s\nstarted=%s\npurpose=%s\n' \
        "$1" "$_host" "$_boot" "$_ns" "$$" "$_start" "$(date +%s)" "$2"
}

# _upgrade_lock_create <file> <content> - create the file, failing when it exists.
_upgrade_lock_create() {
    local _err
    if _err="$( (set -C; printf '%s\n' "$2" > "$1") 2>&1 )"; then
        return 0
    fi
    _UPGRADE_LOCK_CREATE_ERR="$_err"
    return 1
}

# _upgrade_lock_beat <lock> - rewrite <lock>.beat with the current epoch.
_upgrade_lock_beat() {
    local _tmp="$1.beat.$$"
    date +%s > "$_tmp" && mv -f "$_tmp" "$1.beat"
}

# _upgrade_lock_heartbeat <lock> <token> <owner-pid> - runs in the background:
# rewrite the beat every _UPGRADE_LOCK_HEARTBEAT_SECONDS, and end as soon as the
# owner and its writer are both gone, or the lock is no longer this owner's.
_upgrade_lock_heartbeat() {
    local _lock="$1" _token="$2" _owner="$3" _ticks=0 _stored _wpid
    while :; do
        sleep 1
        _upgrade_lock_read "$_lock" || return 0
        _stored="$(_upgrade_lock_rec_field token)" || return 0
        [ "$_stored" = "$_token" ] || return 0
        if ! _upgrade_lock_pid_alive "$_owner"; then
            _wpid="$(_upgrade_lock_rec_field writer)" || return 0
            _upgrade_lock_pid_alive "$_wpid" || return 0
        fi
        _ticks=$((_ticks + 1))
        if [ "$_ticks" -ge "$_UPGRADE_LOCK_HEARTBEAT_SECONDS" ]; then
            _ticks=0
            _upgrade_lock_beat "$_lock" || return 0
        fi
    done
}

# _upgrade_lock_owner_dead <pid> <pid_start> - the pid is gone, or now belongs to
# a later process. Only meaningful in the judge's own boot and pid namespace.
_upgrade_lock_owner_dead() {
    local _cur_start
    _upgrade_lock_pid_alive "$1" || return 0
    _cur_start="$(_upgrade_lock_pid_start "$1")" || return 0
    [ "$_cur_start" != "$2" ]
}

# _upgrade_lock_judge <file> [expiry-seconds] - 0: the holder is provably dead or
# expired (takeable), 1: held, 2: the file is gone. Sets $_UPGRADE_LOCK_HOLDER to
# describe the holder. A record may name a second owner, the writer
# (_upgrade_lock_run_writer); it is dead only when every owner it names is.
_upgrade_lock_judge() {
    local _lock="$1" _expiry="${2:-$_UPGRADE_LOCK_EXPIRY_SECONDS}" _now _mtime _host _boot _ns _pid _pstart _started _purpose
    local _beat="" _newest _age _cur_boot _cur_ns _wpid _wstart
    _upgrade_lock_read "$_lock" || return 2
    _now="$(date +%s)"
    _host="$(_upgrade_lock_rec_field host)" || _host="?"
    _boot="$(_upgrade_lock_rec_field boot_id)" || _boot=""
    _ns="$(_upgrade_lock_rec_field pidns)" || _ns=""
    _pid="$(_upgrade_lock_rec_field pid)" || _pid=""
    _pstart="$(_upgrade_lock_rec_field pid_start)" || _pstart=""
    _started="$(_upgrade_lock_rec_field started)" || _started=""
    _purpose="$(_upgrade_lock_rec_field purpose)" || _purpose="?"
    _wpid="$(_upgrade_lock_rec_field writer)" || _wpid=""
    _wstart="$(_upgrade_lock_rec_field writer_start)" || _wstart=""
    _mtime="$(_upgrade_lock_mtime "$_lock")" || return 2
    case "$_pid" in '' | *[!0-9]*) _pid="" ;; esac
    case "$_wpid" in '' | *[!0-9]*) _wpid="" ;; esac
    case "$_started" in '' | *[!0-9]*) _started="" ;; esac
    _age=$((_now - ${_started:-$_mtime}))
    _UPGRADE_LOCK_HOLDER="host=$_host pid=${_pid:-?} purpose=$_purpose age=${_age}s"
    if [ -n "$_wpid" ]; then
        _UPGRADE_LOCK_HOLDER="$_UPGRADE_LOCK_HOLDER writer=$_wpid"
    fi

    # A record that is empty or half written: held until its file is old.
    if [ -z "$_pid" ] || [ -z "$_started" ]; then
        if [ $((_now - _mtime)) -gt "$_expiry" ]; then
            return 0
        fi
        return 1
    fi

    # Same kernel and same pid namespace: the pid means something, so a gone
    # pid, or one that now belongs to a different process, is a dead owner.
    # Only when /proc vouches for pids here, and the record carries a start.
    # A named writer without a start cannot be proved dead: held.
    _cur_boot="$(cat /proc/sys/kernel/random/boot_id 2>&1)" || _cur_boot=""
    _cur_ns="$(_upgrade_lock_pidns 2>&1)" || _cur_ns=""
    if [ -n "$_boot" ] && [ -n "$_ns" ] && [ -n "$_pstart" ] && [ "$_boot" = "$_cur_boot" ] && [ "$_ns" = "$_cur_ns" ]; then
        _upgrade_lock_owner_dead "$_pid" "$_pstart" || return 1
        if [ -n "$_wpid" ]; then
            [ -n "$_wstart" ] || return 1
            _upgrade_lock_owner_dead "$_wpid" "$_wstart" || return 1
        fi
        return 0
    fi

    # Anywhere else a pid proves nothing: only silence for a long time does.
    if [ -f "$_lock.beat" ]; then
        _beat="$(cat "$_lock.beat" 2>&1)" || _beat=""
    fi
    case "$_beat" in '' | *[!0-9]*) _beat="" ;; esac
    _newest="$_started"
    if [ -n "$_beat" ] && [ "$_beat" -gt "$_newest" ]; then
        _newest="$_beat"
    fi
    if [ $((_now - _newest)) -gt "$_expiry" ]; then
        return 0
    fi
    return 1
}

# _upgrade_lock_own <lock> <token> - this process now holds the lock: write the
# first beat and start the heartbeat with its descriptors closed, so a caller
# capturing this process's output never waits on the loop.
_upgrade_lock_own() {
    _UPGRADE_LOCK_FILE="$1"
    _UPGRADE_LOCK_TOKEN="$2"
    _upgrade_lock_beat "$1" || return 1
    _upgrade_lock_heartbeat "$1" "$2" "$$" >&- 2>&- <&- &
    _UPGRADE_LOCK_HEARTBEAT_PID="$!"
}

# _upgrade_lock_stored_token <lock> - print the token the lock file carries.
_upgrade_lock_stored_token() {
    _upgrade_lock_read "$1" || return 1
    _upgrade_lock_rec_field token
}

# _upgrade_lock_takeover_top <lock> - the highest takeover generation present
# (<lock>.takeover.<N>), 0 when there is none.
_upgrade_lock_takeover_top() {
    local _f _g _top=0
    for _f in "$1".takeover.*; do
        if [ ! -e "$_f" ]; then
            continue
        fi
        _g="${_f##*.takeover.}"
        case "$_g" in '' | *[!0-9]*) continue ;; esac
        _g=$((10#$_g))
        if [ "$_g" -gt "$_top" ]; then
            _top="$_g"
        fi
    done
    printf '%s\n' "$_top"
}

# _upgrade_lock_takeover <lock> <token> <record> - replace a stale lock, under a
# takeover generation. 0 taken, 1 busy or lost, 3 the lock vanished (retry).
#
# Takeover is serialised by generation files, and no process ever removes a
# takeover file it did not create: a check of a file followed by a removal by
# path can always remove a fresher file that replaced it, which let two takers
# in at once. The taker judges the highest generation N like a lock record (its
# creator provably dead, or silent for _UPGRADE_LOCK_TAKEOVER_STALE_SECONDS),
# creates N+1 exclusively, and only the one creator of N+1 goes on. A crashed
# taker's generation stays on disk, passed over, and costs nothing.
_upgrade_lock_takeover() {
    local _lock="$1" _token="$2" _rec="$3" _top _gen _take _tv=0 _verdict=0 _judged _now_token _holder
    _holder="$_UPGRADE_LOCK_HOLDER"
    _top="$(_upgrade_lock_takeover_top "$_lock")"
    if [ "$_top" -gt 0 ]; then
        _upgrade_lock_judge "$_lock.takeover.$_top" "$_UPGRADE_LOCK_TAKEOVER_STALE_SECONDS" || _tv=$?
        _UPGRADE_LOCK_HOLDER="$_holder"
        # 2, the generation vanished: its taker just finished, so busy too.
        if [ "$_tv" -ne 0 ]; then
            return 1
        fi
    fi
    _gen=$((_top + 1))
    _take="$_lock.takeover.$_gen"
    _upgrade_lock_create "$_take" "$_rec" || return 1
    # A generation above ours means a taker judged ours stale: not alone.
    if [ "$(_upgrade_lock_takeover_top "$_lock")" -ne "$_gen" ]; then
        rm -f "$_take"
        return 1
    fi
    _judged="$(_upgrade_lock_stored_token "$_lock")" || _judged=""
    _upgrade_lock_judge "$_lock" || _verdict=$?
    if [ "$_verdict" -eq 1 ]; then
        rm -f "$_take"
        return 1
    fi
    if [ "$_verdict" -eq 0 ]; then
        # Judged under the takeover file: remove the lock only if it is still
        # the very record that was judged, never a fresh one that replaced it.
        _now_token="$(_upgrade_lock_stored_token "$_lock")" || _now_token=""
        if [ "$_judged" != "$_now_token" ]; then
            rm -f "$_take"
            return 1
        fi
        rm -f "$_lock" "$_lock.beat"
    fi
    if _upgrade_lock_create "$_lock" "$_rec"; then
        rm -f "$_take"
        _upgrade_lock_own "$_lock" "$_token" || return 1
        return 0
    fi
    rm -f "$_take"
    _UPGRADE_LOCK_HOLDER="another process took the lock first"
    return 1
}

# _upgrade_lock_try <lock> <purpose> - one attempt. 0 acquired, 1 held,
# 2 error, 3 the lock vanished while it was judged (try again).
_upgrade_lock_try() {
    local _lock="$1" _purpose="$2" _token _rec _verdict=0 _rc=0
    mkdir -p "$(dirname "$_lock")" || return 2
    _token="$$.$(date +%s).$RANDOM.$RANDOM"
    _rec="$(_upgrade_lock_record "$_token" "$_purpose")" || return 2
    if _upgrade_lock_create "$_lock" "$_rec"; then
        _upgrade_lock_own "$_lock" "$_token" || return 2
        return 0
    fi
    _upgrade_lock_judge "$_lock" || _verdict=$?
    case "$_verdict" in
        0)
            _upgrade_lock_takeover "$_lock" "$_token" "$_rec" || _rc=$?
            return "$_rc"
            ;;
        1) return 1 ;;
        *) return 3 ;;
    esac
}

# _upgrade_lock_acquire <lock> <purpose> [wait-seconds] - take the lock, polling
# for up to wait-seconds while it is held. 0 acquired; 1 held (the holder is in
# $_UPGRADE_LOCK_HOLDER); 2 error (the reason is in $_UPGRADE_LOCK_HOLDER).
_upgrade_lock_acquire() {
    local _lock="$1" _purpose="$2" _wait="${3:-0}" _deadline _rc _vanished=0
    # 10#: a leading zero ("08") is decimal seconds, not an invalid octal number.
    _wait=$((10#$_wait))
    _deadline=$(($(date +%s) + _wait))
    while :; do
        _rc=0
        _upgrade_lock_try "$_lock" "$_purpose" || _rc=$?
        case "$_rc" in
            0) return 0 ;;
            1)
                # -gt, not -ge: the clock has whole seconds, so -ge could give
                # up after barely more than wait-1 seconds.
                if [ "$_wait" -le 0 ] || [ "$(date +%s)" -gt "$_deadline" ]; then
                    return 1
                fi
                sleep 1
                ;;
            3)
                _vanished=$((_vanished + 1))
                if [ "$_vanished" -gt 5 ]; then
                    _UPGRADE_LOCK_HOLDER="cannot create $_lock: $_UPGRADE_LOCK_CREATE_ERR"
                    return 2
                fi
                ;;
            *)
                _UPGRADE_LOCK_HOLDER="cannot take $_lock: $_UPGRADE_LOCK_CREATE_ERR"
                return 2
                ;;
        esac
    done
}

# _upgrade_lock_release - give the lock up if it is still this run's, stop the
# heartbeat (it ends by itself within a second once the lock is gone) and
# remove the beat. Safe to call twice, and when the lock was never taken.
_upgrade_lock_release() {
    local _stored="" _removed="false" _kept="false" _status=0 _wpid
    if [ -z "$_UPGRADE_LOCK_TOKEN" ]; then
        return 0
    fi
    if _upgrade_lock_read "$_UPGRADE_LOCK_FILE"; then
        _stored="$(_upgrade_lock_rec_field token)" || _stored=""
        if [ "$_stored" = "$_UPGRADE_LOCK_TOKEN" ]; then
            _wpid="$(_upgrade_lock_rec_field writer)" || _wpid=""
            if [ -n "$_wpid" ] && _upgrade_lock_pid_alive "$_wpid"; then
                # The writer outlives this process: the lock stays its, and
                # its heartbeat goes on beating until the writer is gone.
                _kept="true"
            else
                rm -f "$_UPGRADE_LOCK_FILE"
                _removed="true"
            fi
        fi
    fi
    if [ -n "$_UPGRADE_LOCK_HEARTBEAT_PID" ] && [ "$_kept" = "false" ]; then
        wait "$_UPGRADE_LOCK_HEARTBEAT_PID" || _status=$?
    fi
    if [ "$_removed" = "true" ]; then
        rm -f "$_UPGRADE_LOCK_FILE.beat"
    fi
    _UPGRADE_LOCK_TOKEN=""
    _UPGRADE_LOCK_HEARTBEAT_PID=""
    return 0
}

# _upgrade_lock_add_writer <pid> - name <pid> in this run's lock record as its
# writer, replacing the record in one rename. Fails when the lock is not ours.
_upgrade_lock_add_writer() {
    local _start _stored _line _body="" _tmp="$_UPGRADE_LOCK_FILE.rec.$1"
    [ -n "$_UPGRADE_LOCK_TOKEN" ] || return 1
    _upgrade_lock_read "$_UPGRADE_LOCK_FILE" || return 1
    _stored="$(_upgrade_lock_rec_field token)" || return 1
    [ "$_stored" = "$_UPGRADE_LOCK_TOKEN" ] || return 1
    _start="$(_upgrade_lock_pid_start "$1")" || _start=""
    while IFS= read -r _line; do
        case "$_line" in
            writer=* | writer_start=*) ;;
            *) _body="$_body$_line"$'\n' ;;
        esac
    done <<< "$_UPGRADE_LOCK_REC"
    printf '%swriter=%s\nwriter_start=%s\n' "$_body" "$1" "$_start" > "$_tmp" || return 1
    mv -f "$_tmp" "$_UPGRADE_LOCK_FILE"
}

# _upgrade_lock_run_writer <command...> - run the command in the foreground as
# the lock's writer. Its pid is in the record before it starts (the subshell
# names itself, then execs the command under the same pid), so the lock is
# held while the writer lives even when this process is killed outright, and
# the heartbeat goes on for it. Exits 75, running nothing, when the lock is
# not this run's. The pid is read in the subshell itself, never inside a
# command substitution, which would be a further child.
_upgrade_lock_run_writer() {
    (
        _me="${BASHPID:-}"
        if [ -z "$_me" ]; then
            _me="$(exec sh -c 'echo "$PPID"')"
        fi
        _upgrade_lock_add_writer "$_me" || exit 75
        exec "$@"
    )
}

# _upgrade_lock_hold_through_signals - a TERM or HUP ends this process only
# after the foreground command (the writer) has returned: bash runs a trap
# once the foreground child finishes, so the EXIT trap's release comes after
# the writer, never under it.
_upgrade_lock_hold_through_signals() {
    trap 'exit 143' TERM
    trap 'exit 129' HUP
}
# END upgrade-lock

# ------------------------------------------------------------------
# The background sync (Plan 00477 Task 5.2)
# ------------------------------------------------------------------
SYNC_STATE_DIR=""
SYNC_STATE_FILE=""
# The session-start forwarder starts the sync while that same hook may still be
# starting the old daemon. The sync waits this long for it, so it never moves a
# clone a daemon is starting from, and the old one serves until the restart.
readonly BACKGROUND_DAEMON_WAIT_SECONDS=30

# Is a daemon running from the clone? Waits up to BACKGROUND_DAEMON_WAIT_SECONDS.
_provision_background_daemon_up() {
    local deadline=$((SECONDS + BACKGROUND_DAEMON_WAIT_SECONDS)) running
    while true; do
        running=0
        _provision_daemon_running || running=$?
        if ((running == 0)); then
            return 0
        fi
        if ((SECONDS >= deadline)); then
            return 1
        fi
        sleep 1
    done
}

# Record the background sync's state: status, then a one-line detail.
_provision_background_record() {
    local tmp="$SYNC_STATE_FILE.tmp.$$"
    {
        printf 'status=%s\n' "$1"
        printf 'target=%s\n' "$VERSION"
        printf 'from=%s\n' "$PRESENT_VERSION"
        printf 'pid=%s\n' "$$"
        printf 'detail=%s\n' "${2//$'\n'/ }"
    } > "$tmp" && mv -f "$tmp" "$SYNC_STATE_FILE"
}

# Take the shared upgrade lock (purpose provision-sync), the one upgrade.sh
# takes as well. Returns 1 while another holder has it, printing who; any other
# failure to take it is fatal.
_provision_take_lock() {
    local lock_file rc=0
    lock_file="$(_upgrade_lock_path "$_PROVISION_PROJECT_ROOT")"
    _upgrade_lock_acquire "$lock_file" "provision-sync" 0 || rc=$?
    case "$rc" in
        0) return 0 ;;
        1)
            _provision_say "Another upgrade or sync holds the upgrade lock ($_UPGRADE_LOCK_HOLDER): $lock_file"
            return 1
            ;;
        *) _provision_fail "could not take the upgrade lock: $_UPGRADE_LOCK_HOLDER" ;;
    esac
}

# On exit: record the outcome from the exit status, then release the lock.
_provision_background_finish() {
    local rc="$1"
    case "$rc" in
        0)
            _provision_background_record synced \
                "moved from v$PRESENT_VERSION to $TAG and restarted${SYNC_VENV_NOTE:+; $SYNC_VENV_NOTE}"
            ;;
        "$RELAY_STEP_FAILED_EXIT_CODE")
            _provision_background_record synced \
                "moved from v$PRESENT_VERSION to $TAG and restarted; the relay binary step FAILED (see this log), rerun provision.sh to retry it${SYNC_VENV_NOTE:+; $SYNC_VENV_NOTE}"
            ;;
        "$GATE_NEEDS_ACKNOWLEDGEMENT")
            _provision_background_record needs-reading \
                "$TAG asks for its upgrade guides to be read and confirmed before it is deployed; nothing was changed"
            ;;
        *)
            _provision_background_record failed "${_PROVISION_FAIL_REASON:-provision exited $rc without naming a reason}"
            ;;
    esac
    _upgrade_lock_release
}

# Claim the sync to $VERSION: forward only, under the lock, once per target.
# Exits 0 without changing anything when another sync holds the lock or this
# target was already attempted; from here on, every exit records an outcome.
_provision_background_claim() {
    if _version_lt "$VERSION" "$PRESENT_VERSION"; then
        _provision_fail "a background sync never downgrades: $TAG is older than the installed v$PRESENT_VERSION." \
            "Confirm the downgrade is intended, then run by hand: bash .claude/provision.sh"
    fi
    if ! _provision_background_daemon_up; then
        _provision_say "No daemon is running from the clone after ${BACKGROUND_DAEMON_WAIT_SECONDS}s, so there is none to keep serving during a sync; nothing was changed, and a later session start tries again."
        exit 0
    fi
    SYNC_STATE_DIR="$DAEMON_DIR/untracked/$SYNC_STATE_DIR_NAME"
    SYNC_STATE_FILE="$SYNC_STATE_DIR/v$VERSION.state"
    mkdir -p "$SYNC_STATE_DIR"
    if ! _provision_take_lock; then
        _provision_say "This background sync stops without changing anything."
        exit 0
    fi
    if [[ -e "$SYNC_STATE_FILE" ]]; then
        _upgrade_lock_release
        _provision_say "A background sync to $TAG was already attempted ($SYNC_STATE_FILE); it is not repeated."
        _provision_say "To sync by hand, run: bash .claude/provision.sh"
        exit 0
    fi
    _provision_background_record running "syncing from v$PRESENT_VERSION to $TAG"
    trap '_provision_background_finish $?' EXIT
    _provision_say "Syncing to $TAG in the background; the output is in $SYNC_STATE_DIR/v$VERSION.log"
    exec >> "$SYNC_STATE_DIR/v$VERSION.log" 2>&1
}

# Is the venv at $1 built for the clone's current pyproject.toml / uv.lock? The
# comparison is venv.sh's venv_lock_hash_matches, the one the restart path uses.
# Anything but a proven match (stale, unreadable metadata, no helper to ask) is
# "not current": a hash that cannot be read is never reported as a match.
_provision_venv_is_current() {
    local venv_dir="$1"
    local venv_sh="$DAEMON_DIR/scripts/install/venv.sh"
    [[ -f "$venv_sh" ]] || return 1
    bash -c 'source "$1" && venv_lock_hash_matches "$2" "$3"' _ \
        "$venv_sh" "$DAEMON_DIR" "$venv_dir" > /dev/null 2>&1
}

# ------------------------------------------------------------------
# The relay binary (Plan 00608)
# ------------------------------------------------------------------
# install_version.sh and upgrade_version.sh put the relay binary in place through
# the clone's scripts/install/relay_provision.sh; provision does the same, so a
# provisioned checkout does not run on the fallback transport for want of a
# binary. The step WARNS and never aborts: a failure prints the helper's banner
# and is recorded for the closing lines, because the bash transport enforces every
# rule. The helper is the clone's own, sourced in a child shell so none of its
# names reach this script.
_PROVISION_RELAY_FAILED=false
_PROVISION_FORWARDERS_CHANGED=false
readonly RELAY_CHECK_MISSING_EXIT_CODE=3
readonly RELAY_CHECK_OLD_CLI_EXIT_CODE=2
# Present and working, but deployed for another tag (or no marker): mirrors
# RELAY_STALE_EXIT_CODE in install/relay_deploy.py.
readonly RELAY_CHECK_STALE_EXIT_CODE=4
# Set when the relay step failed while the binary already in place still works,
# so the closing advice names provision (which retries) rather than transport on.
_PROVISION_RELAY_OLD_SERVES=false
# provision's own exit status when the relay step failed (issue 968): the sync or
# build is kept and the run still finishes, but the status is no longer 0, so a
# caller that gates on it sees the failure. Distinct from 1 (provision failed),
# 3 (the gate needs the reading list read) and 75 (the lock is held).
readonly RELAY_STEP_FAILED_EXIT_CODE=4

# The tracked forwarders' state, to tell whether the relay step rewrote them.
_provision_hooks_state() {
    local state="" content=""
    if _git_answers_for_another "$PROJECT_PATH"; then
        (cd "$PROJECT_PATH/.claude/hooks" && cksum -- *)
        return 0
    fi
    if ! state="$(git -C "$PROJECT_PATH" status --porcelain -- .claude/hooks 2> /dev/null)"; then
        state=""
    fi
    # The status lines alone cannot tell a rewrite of an already-modified
    # forwarder (its line is the same before and after); its content can.
    if ! content="$(git -C "$PROJECT_PATH" diff HEAD -- .claude/hooks 2> /dev/null)"; then
        content=""
    fi
    printf '%s\n%s' "$state" "$content"
}

# Provision the relay binary and regenerate the forwarders. $1 is the venv
# interpreter. Always returns 0.
_provision_relay_provision() {
    local python_cmd="$1"
    local helper="$DAEMON_DIR/scripts/install/relay_provision.sh"
    if [[ ! -f "$helper" ]]; then
        _provision_say "The relay binary step was skipped: $TAG predates scripts/install/relay_provision.sh."
        _provision_say "To put the relay binary in place, run: $DAEMON_DIR/bin/hooks-daemon transport on"
        return 0
    fi
    local before after rc=0
    before="$(_provision_hooks_state)"
    _provision_say "Provisioning the relay binary (daemon.transport) ..."
    bash -c 'source "$1" || { echo "The relay step could not source its helper: $1"; exit 2; }
        provision_relay_binary "$2" "$3" "$4" "$5"; exit "${RELAY_PROVISION_FAILED:-2}"' \
        _ "$helper" "$python_cmd" "$DAEMON_DIR" "$PROJECT_PATH" "$TAG" || rc=$?
    if ((rc != 0)); then
        _PROVISION_RELAY_FAILED=true
        # An untagged check judges usability only: 0 means an older binary still serves.
        # Deliberately not the helper's _relay_old_binary_serves: the helper sourced
        # above may be an older clone's, which lacks that function.
        if "$python_cmd" -m claude_code_hooks_daemon.install.relay_deploy --check \
            --daemon-dir "$DAEMON_DIR" --project-root "$PROJECT_PATH" > /dev/null; then
            _PROVISION_RELAY_OLD_SERVES=true
        fi
    fi
    after="$(_provision_hooks_state)"
    if [[ "$before" != "$after" ]]; then
        _PROVISION_FORWARDERS_CHANGED=true
    fi
    return 0
}

# Is the relay binary missing or defective? $1 is the venv interpreter. Prints
# the CLI's answer. Returns 0 when it is, 1 when it is not, 2 when the clone's
# CLI cannot say (argparse rejects --check on a release before it: the caller then
# provisions), 3 when the check itself failed (the output says why), and 4 when the
# binary works but was deployed for another tag (the output says which).
_provision_relay_needed() {
    local python_cmd="$1" rc=0
    "$python_cmd" -m claude_code_hooks_daemon.install.relay_deploy --check \
        --daemon-dir "$DAEMON_DIR" --project-root "$PROJECT_PATH" --version-tag "$TAG" 2>&1 || rc=$?
    case "$rc" in
        0) return 1 ;;
        "$RELAY_CHECK_MISSING_EXIT_CODE") return 0 ;;
        "$RELAY_CHECK_OLD_CLI_EXIT_CODE") return 2 ;;
        "$RELAY_CHECK_STALE_EXIT_CODE") return 4 ;;
        *) return 3 ;;
    esac
}

# The relay step for a clone that is already in place at its version: provision
# only a binary that is missing or defective; a background run reports it instead.
_provision_relay_ensure() {
    local python_cmd="$1" needed=0 answer
    answer="$(_provision_relay_needed "$python_cmd")" || needed=$?
    if ((needed == 1)); then
        return 0
    fi
    if ((needed == 3)); then
        _provision_say "The relay check failed, so the relay binary was not provisioned: $answer"
        _PROVISION_RELAY_FAILED=true
        return 0
    fi
    if [[ "$BACKGROUND" == true ]]; then
        if ((needed == 0)); then
            _provision_say "$answer"
            _provision_say "The relay is on, but its binary is not usable, so hooks run on the slower fallback transport. A background run does not build or download it."
            _provision_say "Provision it by running: $DAEMON_DIR/bin/hooks-daemon transport on"
        elif ((needed == 4)); then
            _provision_say "$answer"
            _provision_say "The relay binary in place still works; it was deployed for another version. A background run does not build or download, so a foreground provision updates it: bash .claude/provision.sh"
        fi
        return 0
    fi
    if ((needed == 0 || needed == 4)); then
        _provision_say "$answer"
    fi
    _provision_relay_provision "$python_cmd"
}

# The relay step for a clone that was just built or moved to $TAG. The venv
# interpreter is resolved again: the one in hand may belong to a clone that is no
# longer the live one. A background sync only reports.
_provision_relay_after_build() {
    PYTHON_CMD=""
    local python_cmd=""
    if _resolve_python_cmd && [[ -n "$PYTHON_CMD" && -f "$PYTHON_CMD" ]]; then
        python_cmd="$PYTHON_CMD"
    fi
    if [[ -z "$python_cmd" ]]; then
        _provision_say "The relay binary step was skipped: no venv interpreter resolves. Run: $DAEMON_DIR/bin/hooks-daemon transport on"
        return 0
    fi
    if [[ "$BACKGROUND" == true ]]; then
        _provision_relay_ensure "$python_cmd"
        return 0
    fi
    _provision_relay_provision "$python_cmd"
}

# The lines that close a run: the relay step's failure repeated, so it is the last
# thing read, and what the run did to tracked files, truthfully.
_provision_closing_notes() {
    if [[ "$_PROVISION_RELAY_FAILED" == true ]]; then
        if [[ "$_PROVISION_RELAY_OLD_SERVES" == true ]]; then
            _provision_say "WARNING: the relay binary step FAILED, so the relay binary was not updated (the output above says why)."
            _provision_say "The older relay binary already in place still serves hooks; every rule is still enforced. The daemon sync itself is kept."
            _provision_say "To update it, fix the error above, then run: bash .claude/provision.sh"
        else
            _provision_say "WARNING: the relay binary step FAILED, so the relay binary is NOT provisioned (the output above says why)."
            _provision_say "Hooks run on the slower bash transport; every rule is still enforced. The daemon sync itself is kept."
            _provision_say "To fix it, run: $DAEMON_DIR/bin/hooks-daemon transport on"
        fi
        _provision_say "Running provision again retries the relay step; this run exits $RELAY_STEP_FAILED_EXIT_CODE because of it."
    fi
    if [[ "$_PROVISION_FORWARDERS_CHANGED" == true ]]; then
        _provision_say "Note: the relay step regenerated tracked forwarders under .claude/hooks/ (see git status); commit them."
    elif [[ "${1:-}" == --says-no-tracked-change ]]; then
        _provision_say "No tracked file was changed."
    fi
}

# The run's exit status: 0, or RELAY_STEP_FAILED_EXIT_CODE when the relay step failed.
_provision_exit_status() {
    if [[ "$_PROVISION_RELAY_FAILED" == true ]]; then
        return "$RELAY_STEP_FAILED_EXIT_CODE"
    fi
    return 0
}

# Ends the run with that status. The script's own last line calls
# _provision_exit_status and falls off the end instead, so the end of the script
# stays reachable and the EXIT trap of a background sync is seen to run.
_provision_finish() {
    _provision_exit_status || exit "$?"
    exit 0
}

# The clone is at the expected version. That says nothing about its venv, which a
# pull that changed the lock file leaves stale (Plan 00581): a foreground run
# repairs it through the bootstrap repair; a background run only reports it,
# because a rebuild is not what a session-start sync may do unasked.
# $1 is the resolved venv interpreter; it is passed in rather than read from
# PYTHON_CMD here, because _provision_venv_healthy resets that global inside
# its own subshell.
_provision_equal_version() {
    local python_cmd="$1" venv_dir
    venv_dir="$(dirname "$(dirname "$python_cmd")")"
    if _provision_venv_is_current "$venv_dir"; then
        _provision_say "The daemon clone is already at $TAG, the expected version: nothing to do."
        _provision_relay_ensure "$python_cmd"
        return 0
    fi
    if [[ "$BACKGROUND" == true ]]; then
        _provision_say "The daemon clone is at $TAG, but its venv ($venv_dir) is stale: it was not built for the current pyproject.toml and uv.lock. A background run does not rebuild it."
        _provision_say "Repair it by running: $DAEMON_DIR/bin/hooks-daemon repair"
        _provision_relay_ensure "$python_cmd"
        return 0
    fi
    local bootstrap="$DAEMON_DIR/scripts/venv_bootstrap.sh"
    _provision_say "The daemon clone is at $TAG, but its venv is stale (not built for the current pyproject.toml and uv.lock): rebuilding it ..."
    if [[ ! -f "$bootstrap" ]] || ! bash "$bootstrap" repair "$DAEMON_DIR"; then
        _provision_fail "the clone is at $TAG but its stale venv could not be rebuilt." \
            "The output above says which condition failed. Once fixed, run:" \
            "  $DAEMON_DIR/bin/hooks-daemon repair"
    fi
    _provision_say "The venv was rebuilt for the current pyproject.toml and uv.lock."
    _provision_relay_ensure "$python_cmd"
}

# ------------------------------------------------------------------
# Step 2: is this a fresh checkout?
# ------------------------------------------------------------------
SYNC_WITHOUT_VENV=false
if _daemon_clone_present; then
    # The resolved interpreter must also exist on disk, so it is judged as well
    # as the status of _resolve_python_cmd.
    PYTHON_CMD=""
    if ! _resolve_python_cmd; then
        PYTHON_CMD=""
    fi
    if [[ ! -f "$PYTHON_CMD" && ! -f "$DAEMON_DIR/bin/hooks-daemon" ]]; then
        # A clone from before the wrapper has no command that could build its venv
        # (GitHub #834). A sync needs neither, so it is the repair.
        if ! PRESENT_VERSION="$(_clone_version)" || [[ "$PRESENT_VERSION" == "$VERSION" ]]; then
            _provision_fail "a daemon clone is already here, with no venv for this project path and no bin/hooks-daemon to build one." \
                "Move $DAEMON_DIR aside, then run this again: it installs $TAG afresh."
        fi
        _provision_say "The daemon clone has no venv for this project path and no bin/hooks-daemon to build one: replacing it."
        SYNC_WITHOUT_VENV=true
    fi
    if [[ "$SYNC_WITHOUT_VENV" == true || (-n "$PYTHON_CMD" && -f "$PYTHON_CMD") ]]; then
        if ! PRESENT_VERSION="$(_clone_version)"; then
            _provision_fail "a daemon clone is already here, but its version.py cannot be read, so it cannot be compared with $TAG." \
                "Repair it first: $DAEMON_DIR/bin/hooks-daemon repair" \
                "To move the whole project to another version, use: /hooks-daemon upgrade"
        fi
        if [[ "$PRESENT_VERSION" == "$VERSION" ]]; then
            _provision_equal_version "$PYTHON_CMD"
            _provision_closing_notes
            _provision_finish
        fi
        if [[ "$BACKGROUND" == true ]]; then
            _provision_background_claim
        else
            _provision_take_lock || {
                _provision_say "Nothing was changed. Retry when the holder has finished."
                exit 75
            }
            trap '_upgrade_lock_release' EXIT
        fi
        _provision_sync_clone
        _provision_finish
    fi
    _provision_fail "a daemon clone is already here, but no venv resolves for this project path." \
        "That is a different repair, and it keeps the clone: run" \
        "  $DAEMON_DIR/bin/hooks-daemon repair" \
        "Then run this again: if the clone is at the wrong version it is synced to $TAG."
fi

# Fresh provisioning is run deliberately, by a person or an agent (the owner's
# ruling): the background sync only ever moves an existing clone.
if [[ "$BACKGROUND" == true ]]; then
    _provision_fail "--background only syncs an existing clone, and there is no daemon clone here." \
        "Provision this checkout by running: bash .claude/provision.sh"
fi

# Anything in the daemon directory besides the untracked/ skeleton (or a venv
# under it) is someone work, or a clone too damaged to recognise. Neither is
# ours to overwrite.
_provision_unexpected_entries() {
    local entry
    shopt -s nullglob dotglob
    for entry in "$DAEMON_DIR"/*; do
        [[ "$(basename "$entry")" == "untracked" ]] && continue
        printf '%s\n' "$entry"
    done
    shopt -u nullglob dotglob
}
_PROVISION_UNEXPECTED="$(_provision_unexpected_entries)"
if [[ -n "$_PROVISION_UNEXPECTED" ]] || _daemon_orphan_venv_present; then
    _provision_fail "$DAEMON_DIR is not empty, and is not a clone provision recognises." \
        "Provision never overwrites what it did not create. Inspect it, move it aside" \
        "  if it is disposable, and run this again."
fi

# ------------------------------------------------------------------
# Step 3: fetch exactly the tag
# ------------------------------------------------------------------
# init + fetch rather than clone: the directory already holds the untracked/
# skeleton init.sh made, and clone refuses a non-empty directory. The result is
# the same as a depth 1 clone of the tag: a detached checkout with origin set.
# Removing what this step made is safe because the check above established that
# nothing but the skeleton was there before it.
_provision_abort_clone() {
    local entry
    shopt -s nullglob dotglob
    for entry in "$DAEMON_DIR"/*; do
        [[ "$(basename "$entry")" == "untracked" ]] && continue
        rm -rf "$entry"
    done
    shopt -u nullglob dotglob
}

_provision_say "Fetching $TAG from $PROVISION_REPO_URL ..."
mkdir -p "$DAEMON_DIR"
git -C "$DAEMON_DIR" -c init.defaultBranch=main init -q
git -C "$DAEMON_DIR" remote add origin "$PROVISION_REPO_URL"
if ! git -C "$DAEMON_DIR" fetch -q --depth 1 origin "refs/tags/$TAG:refs/tags/$TAG"; then
    _provision_abort_clone
    _provision_fail "could not fetch tag $TAG from $PROVISION_REPO_URL." \
        "Check that $TAG is a released version and that this machine can reach the repository." \
        "Nothing was installed."
fi
if ! git -C "$DAEMON_DIR" -c advice.detachedHead=false checkout -q "refs/tags/$TAG"; then
    _provision_abort_clone
    _provision_fail "could not check out tag $TAG." "Nothing was installed."
fi

CLONE_VERSION=""
if ! CLONE_VERSION="$(_clone_version)"; then
    CLONE_VERSION=""
fi
if [[ "$CLONE_VERSION" != "$VERSION" ]]; then
    _provision_abort_clone
    _provision_fail "tag $TAG carries daemon version ${CLONE_VERSION:-unreadable}, not $VERSION." \
        "Nothing was installed. Report this: a release tag should name its own version."
fi

# ------------------------------------------------------------------
# Step 4: the venv, through the clone own build path and lock
# ------------------------------------------------------------------
BOOTSTRAP="$DAEMON_DIR/scripts/venv_bootstrap.sh"
if [[ ! -f "$BOOTSTRAP" ]]; then
    _provision_abort_clone
    _provision_fail "$TAG predates the venv build driver (scripts/venv_bootstrap.sh)." \
        "Nothing was installed. Set daemon.expected_version to a newer release, or use /hooks-daemon upgrade."
fi
_provision_say "Building the venv (this can take a while on a cold cache) ..."
if ! bash "$BOOTSTRAP" repair "$DAEMON_DIR"; then
    _provision_fail "the clone is in place at $TAG but its venv could not be built." \
        "The output above says which condition failed. Once fixed, run:" \
        "  $DAEMON_DIR/bin/hooks-daemon repair" \
        "No tracked file was changed."
fi

# ------------------------------------------------------------------
# Step 4b: the relay binary, as install and upgrade provide it (Plan 00608)
# ------------------------------------------------------------------
# Before the start deadline below is set, so the build and download take none of
# the daemon's start budget. A failure warns and never stops the provision.
_provision_relay_after_build

# ------------------------------------------------------------------
# Step 5: start the daemon, the way a hook would
# ------------------------------------------------------------------
# start_daemon waits until a deadline measured from the start of the script,
# sized for a hook. A build before it would have used that budget up.
_HOOKS_DAEMON_START_DEADLINE=$((SECONDS + 60))
PYTHON_CMD=""
if ! start_daemon; then
    _provision_fail "the clone and venv are in place at $TAG but the daemon did not start." \
        "Try: $DAEMON_DIR/bin/hooks-daemon restart" \
        "Then: $DAEMON_DIR/bin/hooks-daemon logs"
fi

_provision_say ""
_provision_say "PROVISIONED: hooks daemon $TAG is running for this checkout."
_provision_closing_notes --says-no-tracked-change
SETTINGS="$PROJECT_PATH/.claude/settings.json"
if [[ -f "$SETTINGS" ]] && grep -q '\.claude/hooks/' "$SETTINGS"; then
    _provision_say "No session restart is needed: the hooks are already registered in"
    _provision_say ".claude/settings.json, and the next tool call reaches the running daemon."
else
    _provision_say "WARNING: .claude/settings.json does not register the hooks, so nothing will"
    _provision_say "call this daemon yet. That file is tracked and belongs to the project;"
    _provision_say "restore it from git or ask whoever maintains the project."
fi
_provision_exit_status
