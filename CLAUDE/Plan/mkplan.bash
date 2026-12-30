#!/usr/bin/env bash
#
# DAEMON-OWNED FILE - do not edit. Deployed into your project by the
# claude-code-hooks-daemon installer and refreshed on every upgrade, so local
# changes are discarded. See the daemon clone's CLAUDE/LLM-INSTALL.md,
# "Which Files Under .claude/ Are Yours?", for the full list and the
# linter exclusions.
#
# mkplan.bash — scaffold the next numbered plan folder, in this script's own
# directory. Drop it into any hooks-daemon / plan-workflow project's plan
# folder (conventionally CLAUDE/Plan/) and run it from anywhere.
#
# Usage:
#   <plan-dir>/mkplan.bash "descriptive-kebab-name"
#   <plan-dir>/mkplan.bash --journal <plan-number|plan-folder-name> <category> <body-file> [--ref R] [--title T]
#   <plan-dir>/mkplan.bash --resolve-conflict <day-file>
#
# Deployment contract (READ THIS):
#   The script scaffolds plans in ITS OWN directory, resolved from BASH_SOURCE
#   (intermediate symlinks are followed) — never the current working directory.
#   So the REAL script file must live in the plan dir. A convenience symlink
#   pointing AT it from elsewhere (e.g. bin/mkplan) works correctly: the plan
#   still lands in the plan dir.
#
#   The one layout that does NOT auto-work is the reverse — a symlink placed
#   INSIDE the plan dir that points at a real file OUTSIDE it (e.g. a shared
#   tools/mkplan.bash). BASH_SOURCE resolves to the real file, so plans would
#   land next to the real file. For that packaging, set MKPLAN_PLAN_DIR to the
#   plan dir explicitly and it overrides all self-location.
#
#   Wherever the plan dir resolves IS the project's configured plan dir — the
#   SSoT stays with the daemon's .claude/hooks-daemon config, which is why the
#   script is placed there.
#
# What it does (fail-fast at every step):
#   1. Requires exactly one non-empty argument: the plan name.
#   2. Normalises + validates the name into a safe kebab slug that starts
#      with a letter (matches the daemon's NNNNN-[a-zA-Z] plan pattern).
#   3. Takes an exclusive, portable lock in the repository's COMMON git dir
#      (shared by every linked worktree, like the counter it guards) so
#      concurrent runs (two agents, or an agent + a human, in any checkout)
#      cannot assign the same number. If the common git dir cannot be
#      resolved to an existing absolute path, the lock falls back to the
#      plan dir, which serialises runners of that one checkout only.
#   4. Resolves the next plan number from the git-anchored counter
#      (`hooksdaemon.latestPlanNumber`), bootstrapping from a filesystem
#      scan when the counter is unset — exactly like the hooks daemon does.
#      A brand-new project (no counter, no plans) starts at 00001.
#   5. Sanity-checks the number against the folders on disk: advances a lagging
#      counter to the highest plan on disk, and refuses to proceed on collision.
#   6. Creates <plan-dir>/NNNNN-name/ and scaffolds PLAN.md.
#   7. Advances the git counter so the next plan reads counter + 1.
#
# The script is the SOLE writer of the counter when it creates a plan: the
# folder + PLAN.md are written with bash (mkdir / cat), NOT the Claude Code
# Write tool, so the daemon's plan-numbering handler never sees the write and
# never double-increments. The lock (step 3) closes the multi-process race.
#
# --journal <plan-number> <category> <body-file> (Plan 00427): appends one
# entry to an EXISTING plan's JOURNAL/, reading the clock itself in UTC so
# the caller never supplies (and cannot mis-estimate) a timestamp. It does
# NOT take the lock above and NEVER touches the counter — the two operations
# have different lifecycles and must stay provably separate (D6a).
#
# --resolve-conflict <day-file> (ledger 00474 N345): resolves a merge conflict
# in a JOURNAL day-file to the union of both sides' entries (time order, each
# entry once) and stages it. The one sanctioned route: a hand edit is denied,
# and `git checkout --ours/--theirs` discards the other side's entries.

set -euo pipefail
# A git hook names its own repository in these, and they win over git -C.
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE

readonly COUNTER_KEY="hooksdaemon.latestPlanNumber"
readonly NUMBER_WIDTH=5
readonly MAX_NAME_LENGTH=80
readonly LOCK_BASENAME=".mkplan.lock"
# Lock name inside the common git dir; distinct from any file git keeps there.
readonly COMMON_DIR_LOCK_BASENAME="hooksdaemon-mkplan.lock"
readonly LOCK_MAX_ATTEMPTS=100
readonly LOCK_RETRY_SECONDS=0.1
readonly CONFIG_LOCK_MAX_ATTEMPTS=30
readonly CONFIG_LOCK_RETRY_SECONDS=0.1
# Remote plan-number scan (GitHub #154). The fetch budget equals the daemon's
# Timeout.GIT_FETCH_SESSION; a test pins the two together.
readonly REMOTE_FETCH_TIMEOUT_DEFAULT_SECONDS=30
# MKPLAN_REMOTE_FETCH_TIMEOUT_SECONDS lowers (or raises) it, mainly for tests.
REMOTE_FETCH_TIMEOUT_SECONDS="${MKPLAN_REMOTE_FETCH_TIMEOUT_SECONDS:-$REMOTE_FETCH_TIMEOUT_DEFAULT_SECONDS}"
readonly REMOTE_FETCH_TIMEOUT_SECONDS
readonly REMOTE_ARCHIVE_FOLDERS=(Completed Cancelled)
# Overall deadline for listing the remote's plan folders (the fetch has its own).
# MKPLAN_REMOTE_SCAN_BUDGET_SECONDS overrides it, mainly for tests.
REMOTE_SCAN_BUDGET_SECONDS="${MKPLAN_REMOTE_SCAN_BUDGET_SECONDS:-20}"
readonly REMOTE_SCAN_BUDGET_SECONDS

# Journal assets (Plan 00163), also used by --journal (Plan 00427).
readonly JOURNAL_DIR_BASENAME="JOURNAL"
readonly JOURNAL_TEMPLATE_BASENAME="_JOURNAL_TEMPLATE_.md"
# A day-file's own name, as --resolve-conflict (ledger 00474 N345) requires.
readonly JOURNAL_DAYFILE_NAME_PATTERN='^[0-9]{1,5}-Journal-[0-9]{2}-[0-9]{2}-[0-9]{2}\.md$'

# The grammar's legal category set (Plan 00427 D5), mirrored from
# _JOURNAL_TEMPLATE_.md's "Entry grammar" line -- the template is the prose
# SSoT, this array is the enforcement copy. Keep them in sync by hand.
readonly JOURNAL_CATEGORIES=(action finding decision thought blocker handoff correction)

# A `correction` entry (ledger 00422 N3) names the entry it corrects in its
# REF: HH:MM for an entry stamped today, or YY-MM-DD/HH:MM for one on an
# earlier day of the same plan. The entry must exist when it is named.
readonly JOURNAL_CORRECTION_CATEGORY="correction"
#
# The two forms are written ONCE, as the words the help prints; the regex is
# built from them (each pair of letters is a two-digit field), so the help
# text and the validator cannot drift apart.
readonly JOURNAL_REF_TIME_FORM='HH:MM'
readonly JOURNAL_REF_DAY_FORM='YY-MM-DD'
_ref_form_to_pattern() {
    local form="$1"
    printf '%s' "${form//[HMYD][HMYD]/[0-9]{2\}}"
}
JOURNAL_CORRECTION_REF_PATTERN="^(($(_ref_form_to_pattern "$JOURNAL_REF_DAY_FORM"))/)?($(_ref_form_to_pattern "$JOURNAL_REF_TIME_FORM"))\$"
readonly JOURNAL_CORRECTION_REF_PATTERN

# What a plan folder name's slug may hold: letters, digits, dot, underscore,
# plus and hyphen, starting with a letter or digit and never containing "..".
# No slash, whitespace or glob character can pass, so the slug cannot be read
# as a path or a pattern; the exact existing-directory check is the real gate.
readonly JOURNAL_SLUG_PATTERN='^[A-Za-z0-9][A-Za-z0-9._+-]*$'

# Populated once the lock file is held, so the EXIT trap only ever removes a lock
# this process actually owns (never another runner's lock on a timeout-die).
lock_held=""
lock_owner_pid=""

# --- helpers ---------------------------------------------------------------

die() {
    printf 'mkplan: error: %s\n' "$1" >&2
    exit 1
}

# The --journal synopsis, printed with $1 as the first line's lead-in and the
# same width of blanks on the second. It names the legal categories (read from
# JOURNAL_CATEGORIES, so it cannot drift) and the --ref format a correction
# needs, because a wrong category or a missing --ref is the usual mistake.
journal_synopsis() {
    local lead="$1" categories blank
    categories="$(IFS='|'; printf '%s' "${JOURNAL_CATEGORIES[*]}")"
    blank="${lead//?/ }"
    printf '%smkplan.bash --journal <plan-number|plan-folder-name> <%s> <body-file> [--ref R] [--title T]\n' \
        "$lead" "$categories"
    printf '%s  (a correction REQUIRES --ref: %s for an entry stamped today, %s/%s for an earlier day)\n' \
        "$blank" "$JOURNAL_REF_TIME_FORM" "$JOURNAL_REF_DAY_FORM" "$JOURNAL_REF_TIME_FORM"
}

usage() {
    printf 'Usage: mkplan.bash "descriptive-kebab-name"\n' >&2
    journal_synopsis "       " >&2
    printf '       mkplan.bash --resolve-conflict <day-file>\n' >&2
    cat >&2 <<'USAGE'

Creates the next sequentially-numbered plan folder (in this script's own
directory, or $MKPLAN_PLAN_DIR if set) and scaffolds its PLAN.md.

Arguments:
  name   Required. A single non-empty string describing the plan. It is
         normalised to a kebab-case slug and MUST start with a letter.
         Do NOT include a number prefix — the script assigns it.

Environment:
  MKPLAN_PLAN_DIR   Optional. Absolute path to the plan dir. Overrides
                    self-location (use when the script is symlinked into the
                    plan dir from a shared location elsewhere).

Examples:
  mkplan.bash "wsdl-patch-pipeline-hardening"
  mkplan.bash "Order despatch retries"   # -> 000NN-Order-despatch-retries

USAGE
    journal_usage
}

# Release the scaffold lock. Only removes the lock if THIS process took it
# (lock_held set) and the file is still present — never another runner's lock.
release_lock() {
    # The EXIT trap can fire in a command-substitution subshell on some bash
    # builds; that subshell shares lock_held but is not the owner, and removing
    # the lock there would let a second runner in while the first still works.
    # BASHPID is the current process (bash 4+); $$ is the fallback where it is
    # unset, which keeps the old behaviour on bash 3.2.
    if [[ -n "$lock_held" && "${BASHPID:-$$}" == "$lock_owner_pid" ]]; then
        # Remove only a lock still holding OUR pid, and forget it either way:
        # after an early release a later runner may own a lock at this path.
        if [[ -f "$lock_held" && "$(<"$lock_held")" == "$lock_owner_pid" ]]; then
            rm -f -- "$lock_held"
        fi
        lock_held=""
    fi
}

# True (0) iff $1 is a single line, starts with a slash, and names an existing
# directory.
is_usable_git_dir() {
    local candidate="$1"
    [[ "${candidate:0:1}" == "/" ]] || return 1
    [[ "$candidate" != *$'\n'* ]] || return 1
    [[ -d "$candidate" ]]
}

# Print the common git dir of the checkout $1 is in; non-zero when git cannot name it.
# A git older than 2.31 does not know the path-format option, echoes it back and
# exits 0, so the exit status alone proves nothing: an answer that is not one
# absolute directory is retried with the plain form, resolved from $1.
common_git_dir() {
    local answer plain
    if answer="$(git -C "$1" rev-parse --path-format=absolute --git-common-dir)" &&
        is_usable_git_dir "$answer"; then
        printf '%s\n' "$answer"
        return 0
    fi
    plain="$(git -C "$1" rev-parse --git-common-dir)" && [[ -n "$plain" ]] &&
        (cd "$1" && cd "$plain" && pwd -P)
}

# Print the scaffold lock file's path. It lives in the repository's common git
# dir when git can name that, else in the plan dir.
scaffold_lock_dir() {
    local plan_dir="$1" answer
    if answer="$(common_git_dir "$plan_dir")"; then
        printf '%s/%s\n' "$answer" "$COMMON_DIR_LOCK_BASENAME"
    else
        # A warning, not a failure: the run can still be safe on its own, but the
        # shared lock is gone, so say so. git's own message is already on stderr.
        printf 'mkplan: warning: could not resolve the common git dir of %s; using the plan-dir lock, which concurrent runs in other worktrees will not share\n' \
            "$plan_dir" >&2
        printf '%s/%s\n' "$plan_dir" "$LOCK_BASENAME"
    fi
}

# Create the lock file exclusively, holding $2 (the owner pid). Bash's
# noclobber redirect opens a missing file with O_CREAT|O_EXCL, so exactly one
# caller can succeed; set -C is scoped to the subshell. The external `mkdir`
# is NOT used: the uutils mkdir on Ubuntu 25.10+ let two runners both
# "create" one lock directory (Plan 00474 N568). A lock DIRECTORY left at the
# path by an older mkplan makes the open fail too, so it is honoured as held.
create_lock_file() {
    (set -C && printf '%s\n' "$2" > "$1")
}

# Acquire an exclusive lock via an exclusive file create. Portable
# (Linux + macOS/BSD, no `flock` dependency) and silent: the create's stderr
# is captured (2>&1 into a var, NOT discarded) and only surfaced on timeout.
acquire_lock() {
    local lock_file="$1"
    local attempts=0 err owner="${BASHPID:-$$}"
    while ! err="$(create_lock_file "$lock_file" "$owner" 2>&1)"; do
        attempts=$((attempts + 1))
        if (( attempts >= LOCK_MAX_ATTEMPTS )); then
            die "timed out acquiring plan lock '$lock_file' (concurrent run, or a stale lock — remove it if no other mkplan is running). Last error: $err"
        fi
        sleep "$LOCK_RETRY_SECONDS"
    done
    lock_held="$lock_file"
    lock_owner_pid="$owner"
    # Release on any exit path once we hold it. INT/TERM must EXIT (which runs
    # the EXIT trap). A trap that only released the lock would return into the
    # critical section, unlocked, and let a second runner allocate the same
    # number (Plan 00474).
    trap release_lock EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
}

# Write the counter to the local git config. Git does not retry its own
# .git/config.lock, so any concurrent git process (another tool, an IDE, a
# parallel runner's git call) can make a single write fail. Retry ONLY that
# failure, briefly; any other git error is fatal at once. stderr is captured
# into a variable, never discarded.
write_counter() {
    local repo="$1" value="$2"
    local attempts=0 err
    while ! err="$(git -C "$repo" config --local "$COUNTER_KEY" "$value" 2>&1)"; do
        if [[ "$err" != *"could not lock config file"* ]]; then
            die "failed to write git counter $COUNTER_KEY: $err"
        fi
        attempts=$((attempts + 1))
        if (( attempts >= CONFIG_LOCK_MAX_ATTEMPTS )); then
            die "timed out waiting for the git config lock while writing $COUNTER_KEY (another git process holds config.lock, or it is stale -- remove it if no git is running). Last error: $err"
        fi
        sleep "$CONFIG_LOCK_RETRY_SECONDS"
    done
}

# Walk one directory for filesystem_highest, recursing into every folder that is not
# itself a plan. Sets the global `scan_highest_result`. Callers own the glob
# options (nullglob, dotglob).
scan_plan_tree() {
    local dir="$1" entry base num
    for entry in "$dir"/*/; do
        entry="${entry%/}"
        base="${entry##*/}"
        if [[ "$base" =~ ^([0-9]{1,5})-[a-zA-Z] ]]; then
            # A numbered folder is a plan: it holds its number and is not searched.
            num=$((10#${BASH_REMATCH[1]}))
            if (( num > scan_highest_result )); then
                scan_highest_result=$num
            fi
        else
            scan_plan_tree "$entry"
        fi
    done
}

# Highest existing plan number on disk. The same single rule as the daemon's
# highest_plan_number (handlers/utils/plan_numbering.py), pinned by
# tests/unit/scripts/test_mkplan_scan_depth_parity.py:
#   - a folder named NNNNN-name holds that number and is NOT searched further
#   - every other folder (Completed/, Completed/2025/, archive/, ...) is searched,
#     at any depth, dot-prefixed folders included
# Pattern requires a letter after the hyphen so date dirs (2026-06-19) are not
# read as plan 2026; they are searched like any other organisational folder.
filesystem_highest() {
    local plan_dir="$1"
    scan_highest_result=0
    shopt -s nullglob dotglob
    scan_plan_tree "$plan_dir"
    shopt -u nullglob dotglob
    printf '%d' "$scan_highest_result"
}

# Remote scan (GitHub #154): the counter and the disk are both local, so two
# clones can take the same number. Mirrors remote_highest_plan_number
# (handlers/utils/plan_numbering.py); the fetch budget is Timeout.GIT_FETCH_SESSION,
# pinned by tests/unit/scripts/test_mkplan_remote_scan.py. READ-ONLY: it fetches
# and lists tree names, and never pushes. mkplan is the only caller that fetches;
# the daemon's hook path reads the already-fetched refs. A ref that is not a
# commit, a failed ls-tree, or an exceeded scan deadline leaves the remote
# unchecked, as in the daemon. Unlike the daemon (one cat-file --batch) this
# runs one ls-tree per DISTINCT plan folder tree: bash cannot parse the raw
# tree bytes, so the deadline is what bounds it.
default_remote() {
    local root="$1" remotes
    remotes="$(git -C "$root" remote)" || return 1
    [[ -n "$remotes" ]] || return 1
    if grep -qx 'origin' <<<"$remotes"; then
        printf 'origin'
    else
        printf '%s' "${remotes%%$'\n'*}"
    fi
}

# Sets the global `remote_highest_result` (0 when no plan is on the remote) and
# returns 0, or returns 1 when the remote could not be checked.
remote_highest() {
    local root="$1" rel="$2" remote ref name
    remote_highest_result=0
    remote="$(default_remote "$root")" || return 1
    local refs listing
    # Stock macOS ships no `timeout` (coreutils installs it as `gtimeout`).
    # With neither present the fetch runs WITHOUT a time limit rather than
    # always failing, so a hung remote can stall here on such a host.
    local -a limiter=()
    if command -v timeout >/dev/null; then
        limiter=(timeout "$REMOTE_FETCH_TIMEOUT_SECONDS")
    elif command -v gtimeout >/dev/null; then
        limiter=(gtimeout "$REMOTE_FETCH_TIMEOUT_SECONDS")
    fi
    # The ${arr[@]+...} form keeps an empty array safe under `set -u` on bash 3.2.
    if ! GIT_TERMINAL_PROMPT=0 ${limiter[@]+"${limiter[@]}"} \
        git -C "$root" fetch --quiet --no-tags "$remote" >/dev/null; then
        return 1
    fi
    # One overall deadline for the listing, however many branches exist. Branch
    # trees are deduplicated (and so are the plan folders inside them) before any
    # ls-tree runs, so a branch that changed no plan costs no process.
    local deadline=$((SECONDS + REMOTE_SCAN_BUDGET_SECONDS)) line otype tree spec
    local -a trees=() specs=()
    refs="$(git -C "$root" for-each-ref --format='%(objecttype) %(tree) %(refname)' \
        "refs/remotes/$remote/")" || return 1
    while IFS= read -r line; do
        [[ -n "$line" ]] || continue
        otype="${line%% *}"
        tree="${line#* }"
        tree="${tree%% *}"
        [[ "$otype" == commit && -n "$tree" ]] || return 1
        trees+=("$tree")
    done <<<"$refs"
    (( ${#trees[@]} > 0 )) || return 0
    while IFS= read -r tree; do
        for spec in "$rel" "${REMOTE_ARCHIVE_FOLDERS[@]/#/$rel/}"; do
            specs+=("$tree:$spec")
        done
    done < <(printf '%s\n' "${trees[@]}" | sort -u)
    # `missing` lines are plan folders a branch does not have; real ones are shas.
    listing="$(printf '%s\n' "${specs[@]}" | git -C "$root" cat-file --batch-check)" || return 1
    local -a folder_ids=()
    while IFS= read -r line; do
        [[ "$line" == *" tree "* ]] && folder_ids+=("${line%% *}")
    done <<<"$listing"
    (( ${#folder_ids[@]} > 0 )) || return 0
    refs="$(printf '%s\n' "${folder_ids[@]}" | sort -u)"
    while IFS= read -r ref; do
        (( SECONDS < deadline )) || return 1
        listing="$(git -C "$root" ls-tree --name-only "$ref")" || return 1
        while IFS= read -r name; do
            name="${name##*/}"
            if [[ "$name" =~ ^([0-9]{1,5})-[a-zA-Z] ]]; then
                if (( 10#${BASH_REMATCH[1]} > remote_highest_result )); then
                    remote_highest_result=$((10#${BASH_REMATCH[1]}))
                fi
            fi
        done <<<"$listing"
    done <<<"$refs"
    return 0
}

# Plan folders in the plan ROOT only -- the same set the dedupe scout is told
# to enumerate, so the two numbers are comparable. Archived plans live one
# level down under Completed/ and Cancelled/ and are deliberately not counted
# (Plan 00434): the scout reports them separately, under its own heading.
root_plan_folder_count() {
    local plan_dir="$1"
    local count=0 dir base
    shopt -s nullglob
    for dir in "$plan_dir"/*/; do
        base="$(basename "$dir")"
        if [[ "$base" =~ ^[0-9]{1,5}-[a-zA-Z] ]]; then
            count=$((count + 1))
        fi
    done
    shopt -u nullglob
    printf '%d' "$count"
}

# Resolve the plan dir (override, else this script's own dir) into the global
# `plan_dir`. Shared by the plan-creation path and --journal (Plan 00427 D6):
# both need the same self-location logic, neither needs the counter lock.
resolve_plan_dir() {
    if [[ -n "${MKPLAN_PLAN_DIR:-}" ]]; then
        # Explicit override for shared/symlinked deployments.
        [[ -d "$MKPLAN_PLAN_DIR" ]] || die "MKPLAN_PLAN_DIR is set but not a directory: $MKPLAN_PLAN_DIR"
        plan_dir="$(cd -P "$MKPLAN_PLAN_DIR" && pwd)"
        return
    fi

    # Resolve the real directory containing this script, following symlinks,
    # so the plan dir is wherever the script physically lives -- independent
    # of CWD.
    local source_path link_dir
    source_path="${BASH_SOURCE[0]}"
    while [[ -L "$source_path" ]]; do
        link_dir="$(cd -P "$(dirname "$source_path")" && pwd)"
        source_path="$(readlink "$source_path")"
        [[ "$source_path" == /* ]] || source_path="$link_dir/$source_path"
    done
    plan_dir="$(cd -P "$(dirname "$source_path")" && pwd)"
}

# Set repo_root to the repository of the folder $1; $2 says what cannot be done without one.
# Git passes over a .git it cannot use and answers for the repository around it, so such a
# .git between the folder and the answer stops the script.
find_repository() {
    local dir="$1"
    if ! repo_root="$(git -C "$dir" rev-parse --show-toplevel)"; then
        die "$dir is not inside a git repository — $2"
    fi
    while [[ "$dir" != "$repo_root" && "$dir" != "/" ]]; do
        if [[ -e "$dir/.git" || -L "$dir/.git" ]]; then
            die "git cannot use $dir/.git and answers for the repository around it, $repo_root — $2. Repair or remove $dir/.git first"
        fi
        dir="$(dirname "$dir")"
    done
}

# Print the folder of the project $1 (a plan dir) belongs to when that project is only a
# subfolder of the repository $2, else nothing. The project is the nearest folder above the
# plan dir with a .claude, else the one above a plan dir in the default place.
nested_project_root() {
    local dir="$1" root="$2"
    while [[ "$dir" != "$root" && "$dir" != "/" ]]; do
        if [[ -d "$dir/.claude" ]]; then
            printf '%s' "$dir"
            return
        fi
        dir="$(dirname "$dir")"
    done
    if [[ "$1" == "$root"/*/CLAUDE/Plan ]]; then
        printf '%s' "${1%/CLAUDE/Plan}"
    fi
}

# A project copy without a repository of its own is numbered from the repository git finds
# above it (GitHub #1148). Stop where that repository ignores the copy: the plan could never be
# committed there. Name the repository otherwise. An explicit MKPLAN_PLAN_DIR is a choice.
check_enclosing_repository() {
    local project ignored=0
    [[ -z "${MKPLAN_PLAN_DIR:-}" ]] || return 0
    project="$(nested_project_root "$1" "$2")"
    [[ -n "$project" ]] || return 0
    git -C "$2" check-ignore --quiet -- "$project" || ignored=$?
    if (( ignored == 0 )); then
        die "$project has no git repository of its own, and the repository around it, $2, ignores it: the plan would take its number from there and could not be committed. Run 'git init' in $project, or set MKPLAN_PLAN_DIR=$1 to go on all the same"
    fi
    printf 'mkplan: %s uses the plan counter of the repository %s\n' "$project" "$2" >&2
}

# --- hybrid storage (Plan 00649) --------------------------------------------
# With plan_workflow.storage: hybrid, NEW plans live on the orphan `plans`
# branch, checked out in one shared worktree, and show up in the plan dir as
# links. The daemon CLI owns that config, so ask it. With no CLI, or with
# storage: tree (the default), nothing below changes what this script does.
# MKPLAN_HOOKS_DAEMON names the CLI explicitly (tests, unusual layouts).
meta_dir=""
meta_cli=""

find_daemon_cli() {
    local root="$1" candidate
    if [[ -n "${MKPLAN_HOOKS_DAEMON:-}" ]]; then
        meta_cli="$MKPLAN_HOOKS_DAEMON"
        return 0
    fi
    for candidate in "$root/bin/hooks-daemon" "$root/.claude/hooks-daemon/bin/hooks-daemon"; do
        if [[ -x "$candidate" ]]; then
            meta_cli="$candidate"
            return 0
        fi
    done
    return 1
}

# Run `hooks-daemon plans <args>` for this repository ($repo_root is set by the caller).
plans_cli() {
    "$meta_cli" plans "$@" --project-root "$repo_root"
}

# Print the checkout whose config decides the plan storage, for a common git dir
# whose last component is not `.git` (a submodule's .git/modules/<name>, a bare
# repository, a separate git dir). $1 is the checkout mkplan runs in, $2 the
# absolute common dir. The common dir's own core.worktree names the main checkout
# (relative to the common dir); failing that, a checkout whose git dir IS the
# common dir is the main checkout itself. Anything else has no main checkout this
# script can find (a bare repository has none at all): the worktree's own config
# decides, and stderr says so. Never silent, never a refusal (the owner's rule).
main_checkout_of_common_dir() {
    local checkout="$1" common_dir="$2" worktree="" git_dir="" status=0
    worktree="$(git config --file "$common_dir/config" --get core.worktree)" || status=$?
    # Defensive: a config git cannot parse makes git refuse the repository before
    # this point, so exit 2+ here is rare; it still never passes in silence.
    if ((status > 1)); then
        printf 'mkplan: warning: could not read core.worktree from %s/config (git config exit %s)\n' \
            "$common_dir" "$status" >&2
    elif ((status == 0)) && [[ -n "$worktree" ]]; then
        [[ "${worktree:0:1}" == "/" ]] || worktree="$common_dir/$worktree"
        if [[ -d "$worktree" ]]; then
            (cd "$worktree" && pwd -P)
            return 0
        fi
        printf 'mkplan: warning: core.worktree in %s/config names %s, which is not a directory\n' \
            "$common_dir" "$worktree" >&2
    fi
    if git_dir="$(git -C "$checkout" rev-parse --absolute-git-dir)" && [[ "$git_dir" == "$common_dir" ]]; then
        printf '%s\n' "$checkout"
        return 0
    fi
    printf 'mkplan: warning: %s has no main checkout mkplan can find (its common git dir %s is a bare repository, a separate git dir or names no usable core.worktree); its own config decides the plan storage\n' \
        "$checkout" "$common_dir" >&2
    printf '%s\n' "$checkout"
}

# Sets the global meta_dir: the plans worktree (a resolved path) in hybrid mode,
# empty otherwise. A CLI failure is fatal: guessing "tree" would put a plan in
# the wrong store.
resolve_meta_dir() {
    local storage
    meta_dir=""
    # The cheap text check comes first: a tree-mode project (the default) never
    # starts the Python CLI on a mkplan run. Only a config that asks for the
    # plans branch needs the CLI, and then a missing or failing CLI is fatal:
    # guessing "tree" there would put the plan in the wrong store, and take a
    # number the plans branch could not use.
    # The clone's config is the MAIN checkout's (where the shared plans worktree sits),
    # whichever worktree this is: a linked worktree on an older branch must not decide
    # the storage differently. The daemon's own readers use the same rule.
    # A failed lookup is never hidden: git's own message stays on stderr. Inside a
    # checkout, a common dir git cannot name at all stops the run, since no config
    # can be chosen with any reason; a common dir that is found but has no main
    # checkout falls back to the worktree's own config with a warning (see
    # main_checkout_of_common_dir). The --git-dir probe is defensive: callers have
    # already refused a directory outside any checkout.
    local config_root="$1" common_dir=""
    if common_dir="$(common_git_dir "$1")"; then
        :
    elif git -C "$1" rev-parse --git-dir >/dev/null; then
        die "git could not resolve the common git dir of $1; refusing to guess which config decides the plan storage"
    else
        common_dir=""
    fi
    if [[ -n "$common_dir" ]]; then
        if [[ "${common_dir##*/}" == ".git" ]]; then
            config_root="${common_dir%/*}"
        else
            config_root="$(main_checkout_of_common_dir "$1" "$common_dir")" ||
                die "could not work out which checkout's config decides the plan storage for $1"
        fi
    fi
    local config_file="$config_root/.claude/hooks-daemon.yaml" config_text=""
    if [[ -f "$config_file" ]]; then
        config_text="$(<"$config_file")"
    fi
    if ! [[ "$config_text" =~ (^|$'\n')[[:space:]]*storage:[[:space:]]*(hybrid|meta_branch) ]]; then
        return 0
    fi
    find_daemon_cli "$1" ||
        die "plan_workflow.storage asks for the plans branch but no hooks-daemon CLI was found (looked for $1/bin/hooks-daemon and $1/.claude/hooks-daemon/bin/hooks-daemon); install or repair the daemon, then run mkplan again"
    storage="$(plans_cli query storage)" ||
        die "plan_workflow.storage asks for the plans branch but $meta_cli failed; fix it (for a missing venv: $meta_cli repair)"
    case "$storage" in
        tree) return 0 ;;
        hybrid) ;;
        *) die "plan_workflow.storage '$storage' is not supported by mkplan.bash (use tree or hybrid)" ;;
    esac
    meta_dir="$(plans_cli query worktree)" || die "could not read the plans worktree from $meta_cli"
}

# Best effort: bring origin's plans branch up to date so its plan numbers count.
fetch_meta_branch() {
    local remote branch fetch_err
    remote="$(default_remote "$repo_root")" || return 0
    branch="$(plans_cli query branch)" || die "could not read the plans branch name"
    local -a limiter=()
    if command -v timeout >/dev/null; then
        limiter=(timeout "$REMOTE_FETCH_TIMEOUT_SECONDS")
    fi
    if ! fetch_err="$(GIT_TERMINAL_PROMPT=0 ${limiter[@]+"${limiter[@]}"} \
        git -C "$repo_root" fetch --quiet --no-tags "$remote" \
        "refs/heads/$branch:refs/remotes/$remote/$branch" 2>&1)"; then
        printf 'mkplan: could not fetch %s/%s (%s); using local plans-branch numbers only\n' \
            "$remote" "$branch" "$fetch_err" >&2
    fi
}

# True (0) iff $1 is one of the legal journal categories.
_journal_category_is_valid() {
    local candidate="$1" known
    for known in "${JOURNAL_CATEGORIES[@]}"; do
        [[ "$known" == "$candidate" ]] && return 0
    done
    return 1
}

journal_usage() {
    journal_synopsis "Usage: " >&2
    local category_list
    category_list="$(IFS=,; printf '%s' "${JOURNAL_CATEGORIES[*]/#/ }")"
    category_list="${category_list# }"
    cat >&2 <<'USAGE'

Adds one entry to an existing plan's JOURNAL/ as its own new file,
JOURNAL/YYYY-MM-DD/HHMMSSZ-<category>-<hex>.md. The script reads the clock
itself (UTC) -- it never accepts a time from the caller. It never opens an
existing file, so two branches that journal the same day cannot conflict.

This is THE way to add a journal entry. The hooks daemon denies an entry
written by hand (Edit, Write, a heredoc or a redirect into JOURNAL/),
because a hand-typed time can be wrong and an append-only journal cannot
correct it until the clock has passed the wrong time.

Arguments:
  plan-number  Required. The plan's number, e.g. 427 or 00427, or its full
               folder name, e.g. 00427-my-plan (which must exist exactly).
USAGE
    printf '  category     Required. One of: %s.\n' "$category_list" >&2
    cat >&2 <<'USAGE'
  body-file    Required. Path to a file holding the entry body (markdown).

Options:
  --ref R      Optional task/phase reference (e.g. T2.1, P1). Defaults to
               the grammar's "no ref" marker (an em dash). REQUIRED for a
USAGE
    printf '               correction, where it names the entry being corrected: %s\n' \
        "$JOURNAL_REF_TIME_FORM" >&2
    printf '               for an entry stamped today, or %s/%s for one on an\n' \
        "$JOURNAL_REF_DAY_FORM" "$JOURNAL_REF_TIME_FORM" >&2
    cat >&2 <<'USAGE'
               earlier day (in its entry folder or a legacy day-file). That
               entry must exist. The corrected
               entry is never edited or moved.
  --title T    Optional short title appended to the heading.

Example (write the BODY first, e.g. with the Write tool; the script writes
the "## HH:MM · category · REF" heading itself):
  mkplan.bash --journal 427 finding untracked/scratch/ttl-60m/<unix>-entry/entry.md --title "short title"
  mkplan.bash --journal 427 correction untracked/scratch/ttl-60m/<unix>-fix/fix.md --ref 09:50
The body file is scratch, in an entry made by `hooks-daemon scratch new <name> --ttl 60m`:
once appended, the journal entry is what git keeps, and the sweep removes the body when
its limit is up.
USAGE
}

# True (0) iff $1 holds an entry heading "## $2 " outside a fenced block --
# the same rule the daemon's journal parser applies, so a heading quoted in a
# fenced log is never mistaken for the entry a correction names.
_journal_has_entry_at() {
    local dayfile="$1" entry_time="$2"
    [[ -f "$dayfile" ]] || return 1
    awk -v heading="## $entry_time" '
        match($0, /^[[:space:]]*(```|~~~)/) {
            marker = substr($0, RSTART + RLENGTH - 3, 3)
            if (!in_fence) { in_fence = 1; fence = marker }
            else if (marker == fence) { in_fence = 0 }
            next
        }
        !in_fence && (substr($0, 1, length(heading)) == heading) {
            rest = substr($0, length(heading) + 1)
            if (rest == "" || rest ~ /^[^0-9A-Za-z_]/) { found = 1; exit }
        }
        END { exit found ? 0 : 1 }
    ' "$dayfile"
}

# True (0) iff a journal entry stamped HH:MM exists for the day YY-MM-DD: in
# that day's legacy day-file, or in any file of that day's entry folder.
_journal_day_has_entry_at() {
    local journal_dir="$1" padded_number="$2" day_yy="$3" entry_time="$4"
    local entry_file
    _journal_has_entry_at "$journal_dir/$padded_number-Journal-$day_yy.md" "$entry_time" && return 0
    for entry_file in "$journal_dir/20$day_yy"/*.md; do
        [[ -f "$entry_file" ]] || continue
        _journal_has_entry_at "$entry_file" "$entry_time" && return 0
    done
    return 1
}

# Write ONE new journal entry file and print its path (Plan 00543).
#   $1 journal dir   $2 YYYY-MM-DD   $3 HHMMSS   $4 category   $5 entry text
# Layout: JOURNAL/YYYY-MM-DD/HHMMSSZ-<category>-<6 hex>.md. The file is created
# with noclobber, so a name collision fails loudly and never overwrites.
_write_journal_entry() {
    local journal_dir="$1" entry_ymd="$2" entry_hms="$3" category="$4" text="$5"
    local day_dir="$journal_dir/$entry_ymd" suffix entry_file
    mkdir -p "$day_dir" || return 1
    suffix="$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')" || return 1
    entry_file="$day_dir/${entry_hms}Z-$category-$suffix.md"
    ( set -o noclobber; printf '%s\n' "$text" > "$entry_file" ) || return 1
    printf '%s\n' "$entry_file"
}

# Append a plan folder to the caller's `matches` array when its numeric prefix
# equals NUMBER by VALUE (so a legacy 3-digit folder 022-old matches 22, 022 and
# 00022) and, when SLUG is given, the rest of its name equals SLUG exactly.
#   $1 folder path   $2 number   $3 slug (may be empty)
_journal_note_plan_match() {
    local folder="$1" number="$2" slug="$3" name
    name="${folder##*/}"
    [[ "$name" =~ ^([0-9]+)-(.*)$ ]] || return 0
    (( 10#${BASH_REMATCH[1]} == 10#$number )) || return 0
    if [[ -n "$slug" && "${BASH_REMATCH[2]}" != "$slug" ]]; then
        return 0
    fi
    matches+=( "$folder/" )
}

# Append one journal entry to an existing plan's JOURNAL/, per Plan 00427
# D1-D6a. Every validation happens BEFORE any filesystem mutation, so a
# rejected call writes nothing (D5). Deliberately does NOT call acquire_lock
# and NEVER touches $COUNTER_KEY (D6a) -- a journal append happens far more
# often than a plan is created, and must not contend with, or be confused
# for, plan-number assignment.
run_journal_mode() {
    shift # drop the leading --journal

    if [[ $# -lt 3 ]]; then
        journal_usage
        die "--journal expects at least 3 arguments (plan-number, category, body-file), got $#"
    fi

    local plan_arg="$1" plan_number="$1" category="$2" body_file="$3"
    shift 3

    local ref="—" entry_title=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --ref)
                [[ $# -ge 2 ]] || die "--ref requires a value"
                ref="$2"
                shift 2
                ;;
            --title)
                [[ $# -ge 2 ]] || die "--title requires a value"
                entry_title="$2"
                shift 2
                ;;
            *)
                journal_usage
                die "unrecognised --journal argument: $1"
                ;;
        esac
    done

    # The plan is named by number (427, 00427) or by its full folder name
    # (00427-my-plan, a trailing slash from tab completion tolerated).
    local plan_slug=""
    plan_number="${plan_number%/}"
    if [[ "$plan_number" =~ ^([0-9]{1,5})-(.*)$ ]]; then
        plan_number="${BASH_REMATCH[1]}"
        plan_slug="${BASH_REMATCH[2]}"
        if [[ ! "$plan_slug" =~ $JOURNAL_SLUG_PATTERN || "$plan_slug" == *..* ]]; then
            die "invalid plan '$plan_arg' -- a plan folder name is NNNNN- then letters, digits, . _ + or - only (no slash, space, glob character or '..')"
        fi
    fi
    if [[ ! "$plan_number" =~ ^[0-9]{1,5}$ ]]; then
        die "invalid plan '$plan_arg' -- expected a number (427 or 00427) or a plan folder name (00427-my-plan)"
    fi
    local padded_number
    printf -v padded_number '%0*d' "$NUMBER_WIDTH" "$((10#$plan_number))"

    if ! _journal_category_is_valid "$category"; then
        die "invalid category '$category' -- must be one of: ${JOURNAL_CATEGORIES[*]}"
    fi

    local corrected_day="" corrected_time=""
    if [[ "$category" == "$JOURNAL_CORRECTION_CATEGORY" ]]; then
        if [[ ! "$ref" =~ $JOURNAL_CORRECTION_REF_PATTERN ]]; then
            die "a correction needs --ref naming the entry it corrects: HH:MM for an entry stamped today, or YY-MM-DD/HH:MM for one on an earlier day (got '$ref')"
        fi
        corrected_day="${BASH_REMATCH[2]}"
        corrected_time="${BASH_REMATCH[3]}"
    fi

    if [[ ! -f "$body_file" ]]; then
        die "body file not found: $body_file"
    fi
    local body
    if ! body="$(cat "$body_file")"; then
        die "could not read body file: $body_file"
    fi
    if [[ -z "${body//[[:space:]]/}" ]]; then
        die "body file is empty: $body_file"
    fi

    resolve_plan_dir
    local repo_root
    find_repository "$plan_dir" "cannot resolve the plan folder"

    # Locate the plan folder for this number: direct child, or one level
    # inside a non-numbered subdir (Completed/, archive/...). Read-only.
    local matches=() nullglob_was_set=0
    if shopt -q nullglob; then
        nullglob_was_set=1
    fi
    shopt -s nullglob
    local top sub
    for top in "$plan_dir"/*/; do
        # A numbered top-level folder is a plan; any other is a container
        # (Completed, archive) whose children are plans.
        if [[ "${top%/}" =~ /[0-9]+-[^/]*$ ]]; then
            _journal_note_plan_match "${top%/}" "$plan_number" "$plan_slug"
        else
            for sub in "$top"*/; do
                _journal_note_plan_match "${sub%/}" "$plan_number" "$plan_slug"
            done
        fi
    done
    # A plan on the plans branch is linked into the plan dir only while it sits
    # at the top of the meta worktree; once archived there (Completed/) it has
    # no link, so look in the meta worktree itself (Plan 00649).
    # The plans store is consulted only when the tree scan found nothing, or found a
    # link into it: a plan that is a real tree folder needs no daemon CLI at all.
    meta_dir=""
    if [[ ${#matches[@]} -eq 0 || ( ${#matches[@]} -eq 1 && -L "${matches[0]%/}" ) ]]; then
        resolve_meta_dir "$repo_root"
    fi
    if [[ ${#matches[@]} -eq 0 && -n "$meta_dir" ]]; then
        # A checkout that never ran `plans mount` (another seat's plans are not here
        # yet) mounts on demand, as creating a plan does; the scan then sees them.
        # There is deliberately no "does this number exist on plans?" pre-check before
        # the mount: the local copy of origin/plans can be stale, so it would say "not
        # found" for a plan another seat pushed since the last fetch. (The highest
        # plans number already counts Completed/, so that is not the reason.)
        if [[ ! -d "$meta_dir/.git" && ! -f "$meta_dir/.git" ]]; then
            printf 'mkplan: plan %s is not in this checkout; mounting the plans branch to look for it\n' \
                "$plan_arg" >&2
            plans_cli mount --quiet >&2 || die "plans mount failed"
        fi
        for top in "$meta_dir"/*/; do
            if [[ "${top%/}" =~ /[0-9]+-[^/]*$ ]]; then
                _journal_note_plan_match "${top%/}" "$plan_number" "$plan_slug"
            else
                for sub in "$top"*/; do
                    _journal_note_plan_match "${sub%/}" "$plan_number" "$plan_slug"
                done
            fi
        done
    fi
    if (( ! nullglob_was_set )); then
        shopt -u nullglob
    fi
    if [[ ${#matches[@]} -eq 0 ]]; then
        die "no plan folder found for '$plan_arg' (number $plan_number${plan_slug:+, name $plan_slug}) under $plan_dir${meta_dir:+ or $meta_dir} -- accepted: the number in any zero-padding (22, 022, 00022) or the full folder name (022-old, 00022-my-plan)"
    fi
    if [[ ${#matches[@]} -gt 1 ]]; then
        die "multiple plan folders match number $plan_number: ${matches[*]} -- name one by its full folder name"
    fi
    local plan_folder="${matches[0]%/}"
    local folder_number="${plan_folder##*/}"
    folder_number="${folder_number%%-*}"

    local journal_template_file="$plan_dir/$JOURNAL_TEMPLATE_BASENAME"
    if [[ ! -f "$journal_template_file" ]]; then
        die "no $JOURNAL_TEMPLATE_BASENAME in $plan_dir -- journalling is not enabled for this project"
    fi

    local journal_dir="$plan_folder/$JOURNAL_DIR_BASENAME"

    # Read the clock ITSELF, normalised to UTC (D2, D3) -- the caller never
    # supplies a time, so a two-writer cross-zone pair stays consistent. A
    # SINGLE `date` call produces the folder date and the time so a
    # midnight-UTC straddle can't pair a pre-boundary day with a post-boundary
    # time (or vice versa).
    local journal_stamp journal_ymd journal_hms journal_day journal_time
    journal_stamp="$(date -u +%Y-%m-%d' '%H%M%S)"
    journal_ymd="${journal_stamp%% *}"
    journal_hms="${journal_stamp##* }"
    journal_day="${journal_ymd:2}"
    journal_time="${journal_hms:0:2}:${journal_hms:2:2}"

    # A correction's named entry is checked before anything is written, so a
    # dangling reference writes nothing (D5).
    if [[ -n "$corrected_time" ]]; then
        local corrected_yy="${corrected_day:-$journal_day}"
        if ! _journal_day_has_entry_at "$journal_dir" "$folder_number" "$corrected_yy" "$corrected_time"; then
            die "--ref $ref names no entry: there is no '## $corrected_time' entry for $corrected_yy in ${journal_dir#"$repo_root"/}"
        fi
    fi

    # --- validation complete; every mutation below this line -----------

    # One NEW file per entry (Plan 00543): an existing journal file is never
    # opened, so two branches journalling the same plan on the same day add
    # different files and merge without a conflict.
    local heading="## $journal_time · $category · $ref"
    if [[ -n "$entry_title" ]]; then
        # Single spaces only: formatters collapse a run of spaces in a
        # heading, and an entry is immutable once committed (Plan 00594).
        heading="$heading — $entry_title"
    fi
    local journal_file
    journal_file="$(_write_journal_entry "$journal_dir" "$journal_ymd" "$journal_hms" "$category" "$heading"$'\n\n'"$body")" \
        || die "could not write a journal entry under $journal_dir"

    printf 'mkplan: wrote a %s entry to %s\n' "$category" "${journal_file#"$repo_root"/}" >&2

    # A plan on the plans branch is reached through a link in the plan dir, or
    # found in the meta worktree itself when archived there (a tree plan is a
    # real folder in the plan dir): commit the entry on plans (Plan 00649).
    if [[ -n "$meta_dir" && ( -L "$plan_folder" || "$plan_folder" == "$meta_dir"/* ) ]]; then
        plans_cli commit -m "Plan $padded_number journal: $category" "$journal_file" >&2 \
            || die "could not commit the journal entry on the plans branch"
    fi
    printf '%s\n' "$journal_file"
}

resolve_conflict_usage() {
    cat >&2 <<'USAGE'
Usage: mkplan.bash --resolve-conflict <day-file>

Resolves a merge conflict in a plan JOURNAL/ day-file by writing the UNION of
both sides: the header once, every entry exactly once (byte-identical entries
are merged), ordered by time with ours first on equal stamps. The result is
staged with `git add`. Entries keep their original time and day.

Reads the index stages (`git show :2:` ours, `:3:` theirs), or the conflict
markers in the working file when the index holds no stages. Refuses, writing
nothing, when the path is not a day-file, holds no conflict, has only one side,
or when either side cannot be read as a header followed by `## HH:MM` entries.

Use this instead of `git checkout --ours/--theirs`, which discards the other
side's entries, and instead of editing the day-file by hand.
USAGE
}

# Split a day-file carrying conflict markers into the two sides: $2 receives
# everything outside a hunk plus each hunk's first (HEAD) side, $3 the same with
# each hunk's second side. A diff3 base section is dropped. Prints the number of
# hunks on stdout; an unterminated or out-of-order hunk is an error.
_journal_split_markers() {
    awk -v ours_path="$2" -v theirs_path="$3" '
        BEGIN { state = 0; hunks = 0; printf "" > ours_path; printf "" > theirs_path }
        function bad(why) {
            printf "mkplan: error: malformed conflict markers at line %d: %s\n", NR, why > "/dev/stderr"
            failed = 1; exit 2
        }
        /^<<<<<<<( |$)/ { if (state != 0) bad("nested hunk"); state = 1; hunks++; next }
        /^\|\|\|\|\|\|\|( |$)/ { if (state != 1) bad("base marker outside a hunk side"); state = 2; next }
        /^=======$/ { if (state != 1 && state != 2) bad("separator outside a hunk"); state = 3; next }
        /^>>>>>>>( |$)/ { if (state != 3) bad("closing marker without a separator"); state = 0; next }
        {
            if (state == 0 || state == 1) print > ours_path
            if (state == 0 || state == 3) print > theirs_path
        }
        END {
            if (failed) exit 2
            if (state != 0) { print "mkplan: error: a conflict hunk is never closed" > "/dev/stderr"; exit 2 }
            print hunks
        }
    ' "$1"
}

# Print the union of two day-file sides ($1 ours, $2 theirs): the header once,
# then each entry once, in time order (ties keep ours first). Exits 2 with a
# message when either side cannot be read as a header plus entries -- an
# unclosed fence, a `## ` heading that is no entry, no header, or headers that
# differ -- because dropping what cannot be placed is the loss this mode exists
# to prevent. An entry is delimited as the daemon's journal parser does: a
# `## HH:MM` heading outside a fenced block runs to the next one.
_journal_union() {
    awk '
        function fail(why) {
            printf "mkplan: error: %s\n", why > "/dev/stderr"
            failed = 1; exit 2
        }
        function add_line(line) {
            if (line ~ /^[[:space:]]*$/) {
                if (has) pend = pend "\n" line
                return
            }
            cur = has ? cur pend "\n" line : line
            has = 1; pend = ""
        }
        function close_block() {
            if (has) {
                if (kind == "pre") { pre[side] = cur }
                else { n++; etext[n] = cur; etime[n] = substr(cur, 4, 5) }
            }
            cur = ""; has = 0; pend = ""
        }
        function side_name() { return side == 1 ? "ours" : "theirs" }
        function finish_side() {
            close_block()
            if (in_fence) fail("the " side_name() " side has an unclosed code fence, so its entries cannot be told apart")
            if (pre[side] == "") fail("the " side_name() " side has no header text above its first entry")
        }
        FNR == 1 {
            if (NR > 1) finish_side()
            side++; in_fence = 0; kind = "pre"; cur = ""; has = 0; pend = ""
        }
        {
            line = $0
            if (match(line, /^[[:space:]]*(```|~~~)/)) {
                marker = substr(line, RSTART + RLENGTH - 3, 3)
                if (!in_fence) { in_fence = 1; fence = marker }
                else if (marker == fence) { in_fence = 0 }
                add_line(line)
                next
            }
            if (!in_fence && line ~ /^## /) {
                if (line ~ /^## [0-9][0-9]:[0-9][0-9]([^0-9A-Za-z_]|$)/) {
                    close_block(); kind = "entry"; add_line(line)
                    next
                }
                fail("the " side_name() " side has a heading that is not a journal entry: " line)
            }
            add_line(line)
        }
        END {
            if (failed) exit 2
            finish_side()
            if (side != 2) fail("expected two sides, read " side)
            if (pre[1] != pre[2]) fail("the two sides have different header text above their entries; resolve that by hand")
            for (i = 1; i <= n; i++) {
                if (etext[i] in seen) continue
                seen[etext[i]] = 1
                kept[++m] = i
            }
            for (a = 2; a <= m; a++) {
                moving = kept[a]; b = a - 1
                while (b >= 1 && etime[kept[b]] > etime[moving]) { kept[b + 1] = kept[b]; b-- }
                kept[b + 1] = moving
            }
            print pre[1]
            for (a = 1; a <= m; a++) { print ""; print etext[kept[a]] }
        }
    ' "$1" "$2"
}

# True (0) iff the index holds stage $2 of path $3 in the repository at $1.
_journal_has_stage() {
    git -C "$1" ls-files --unmerged -- "$3" | awk -v stage="$2" '$3 == stage { found = 1 } END { exit found ? 0 : 1 }'
}

# Resolve a conflicted JOURNAL day-file to the union of both sides, then stage
# it. Every refusal happens before the day-file is touched. Takes no lock and
# never touches $COUNTER_KEY, like --journal.
run_resolve_conflict_mode() {
    shift # drop the leading --resolve-conflict

    if [[ $# -ne 1 ]]; then
        resolve_conflict_usage
        die "--resolve-conflict expects exactly one argument (the day-file), got $#"
    fi

    local arg="$1" base dir_arg dir abs repo_root rel
    base="$(basename "$arg")"
    dir_arg="$(dirname "$arg")"
    if [[ ! "$base" =~ $JOURNAL_DAYFILE_NAME_PATTERN ]]; then
        die "not a journal day-file (expected NNNNN-Journal-YY-MM-DD.md inside a $JOURNAL_DIR_BASENAME/ folder): $arg"
    fi
    if [[ ! -d "$dir_arg" ]]; then
        die "day-file not found: $arg"
    fi
    dir="$(cd -P "$dir_arg" && pwd)"
    if [[ "$(basename "$dir")" != "$JOURNAL_DIR_BASENAME" ]]; then
        die "not a journal day-file (it is not inside a $JOURNAL_DIR_BASENAME/ folder): $arg"
    fi
    abs="$dir/$base"
    if [[ ! -f "$abs" ]]; then
        die "day-file not found: $arg"
    fi
    find_repository "$dir" "cannot resolve the conflict"
    rel="${abs#"$repo_root"/}"
    local ignored=0
    git -C "$repo_root" check-ignore --quiet -- "$rel" || ignored=$?
    if (( ignored == 0 )); then
        die "the repository $repo_root ignores $rel, so the resolved file could not be staged"
    fi

    # Global, not local: the EXIT trap runs after this function has returned.
    resolve_scratch="$(mktemp -d)"
    trap 'rm -rf "$resolve_scratch"' EXIT
    local ours="$resolve_scratch/ours" theirs="$resolve_scratch/theirs" result="$resolve_scratch/result"

    local has_ours=0 has_theirs=0
    if _journal_has_stage "$repo_root" 2 "$rel"; then has_ours=1; fi
    if _journal_has_stage "$repo_root" 3 "$rel"; then has_theirs=1; fi

    if (( has_ours && has_theirs )); then
        git -C "$repo_root" show ":2:$rel" > "$ours" || die "could not read the ours side of $rel"
        git -C "$repo_root" show ":3:$rel" > "$theirs" || die "could not read the theirs side of $rel"
    elif (( has_ours || has_theirs )); then
        die "only one side of the conflict in $rel is present in the index, so there is nothing to union -- decide that case by hand"
    else
        local hunks
        hunks="$(_journal_split_markers "$abs" "$ours" "$theirs")" || exit 1
        if (( hunks == 0 )); then
            die "no merge conflict in $rel: the index holds no unmerged stages and the file has no conflict markers"
        fi
    fi

    if [[ ! -s "$ours" || ! -s "$theirs" ]]; then
        die "one side of the conflict in $rel is empty, so there is nothing to union -- decide that case by hand"
    fi

    _journal_union "$ours" "$theirs" > "$result" || exit 1

    cat "$result" > "$abs" || die "could not write $rel"
    git -C "$repo_root" add -- "$rel" || die "could not stage $rel"
    printf 'mkplan: resolved %s to the union of both sides and staged it\n' "$rel" >&2
}

# --- argument handling -----------------------------------------------------

if [[ $# -eq 1 ]] && { [[ "$1" == "-h" ]] || [[ "$1" == "--help" ]]; }; then
    usage
    exit 0
fi

if [[ "${1:-}" == "--journal" ]]; then
    run_journal_mode "$@"
    exit 0
fi

if [[ "${1:-}" == "--resolve-conflict" ]]; then
    run_resolve_conflict_mode "$@"
    exit 0
fi

if [[ $# -ne 1 ]]; then
    usage
    die "expected exactly one argument (the plan name), got $#"
fi

raw_name="$1"

# Trim surrounding whitespace.
raw_name="${raw_name#"${raw_name%%[![:space:]]*}"}"
raw_name="${raw_name%"${raw_name##*[![:space:]]}"}"

if [[ -z "$raw_name" ]]; then
    die "plan name must be a non-empty string"
fi

# Normalise: whitespace -> hyphen, collapse repeats, trim stray hyphens.
name="${raw_name//[[:space:]]/-}"
while [[ "$name" == *--* ]]; do
    name="${name//--/-}"
done
name="${name#-}"
name="${name%-}"

if [[ -z "$name" ]]; then
    die "plan name normalised to empty — provide letters/digits"
fi

if (( ${#name} > MAX_NAME_LENGTH )); then
    die "plan name too long (${#name} chars, max ${MAX_NAME_LENGTH})"
fi

# Must start with a letter and contain only [A-Za-z0-9-]. This both keeps the
# folder filesystem-safe and satisfies the daemon's NNNNN-[a-zA-Z] convention.
if [[ ! "$name" =~ ^[A-Za-z][A-Za-z0-9-]*$ ]]; then
    die "invalid plan name '$name' — must start with a letter and contain only letters, digits and hyphens (no number prefix, no path separators)"
fi

# --- locate the plan dir (override, else this script's own dir) + the repo --

resolve_plan_dir

# The counter lives in the enclosing repo's git config — resolve it from the
# plan dir (not CWD) so the script works from anywhere, including nested repos.
repo_root=""
find_repository "$plan_dir" "cannot resolve the plan counter"

plan_rel="${plan_dir#"$repo_root"/}"
check_enclosing_repository "$plan_dir" "$repo_root"

# Hybrid storage (Plan 00649): the plans worktree must exist before a number is
# taken, and its plan numbers (local and origin's) count towards the next one.
meta_highest=0
resolve_meta_dir "$repo_root"
if [[ -n "$meta_dir" ]]; then
    plans_cli mount --quiet >&2 || die "plans mount failed"
    # Refuse an index the new row cannot go into while nothing is made yet.
    plans_cli index-check >&2 || die "the plans index cannot take a new row; fix the reason above, then run mkplan again"
    fetch_meta_branch
    meta_highest="$(plans_cli query highest)" || die "could not read the plans branch's highest plan number"
fi

# --- take the lock, then resolve + sanity-check the next number ------------

# Everything from here to the counter write is the critical section: a single
# exclusively-created lock file serialises concurrent runners so no two assign
# the same N.
# The remote scan runs BEFORE the lock: a fetch can take up to its whole budget
# and a waiting runner gives up on the lock sooner than that.
if remote_highest "$repo_root" "$plan_rel"; then
    remote_highest_value="$remote_highest_result"
else
    remote_highest_value=0
    printf 'mkplan: remote could not be checked; using local plan numbers only\n' >&2
fi

acquire_lock "$(scaffold_lock_dir "$plan_dir")"

fs_highest="$(filesystem_highest "$plan_dir")"

if counter_raw="$(git -C "$repo_root" config --local --get "$COUNTER_KEY")"; then
    if [[ ! "$counter_raw" =~ ^[0-9]+$ ]]; then
        printf 'mkplan: counter %s is non-numeric (%q); bootstrapping from filesystem (%s)\n' \
            "$COUNTER_KEY" "$counter_raw" "$fs_highest" >&2
        counter="$fs_highest"
    else
        counter=$((10#$counter_raw))
    fi
else
    printf 'mkplan: counter %s unset; bootstrapping from filesystem high-water mark (%s)\n' \
        "$COUNTER_KEY" "$fs_highest" >&2
    counter="$fs_highest"
fi

# Drift guard: the counter lives in each clone's local git config, so a clone
# can lag the plan folders it holds (plans pulled from elsewhere). The disk is
# the truth about which numbers are taken: advance the counter to it rather
# than refuse, and allocate the number after it. The advanced value is written
# with the new plan below, like any other allocation.
if (( fs_highest > counter )); then
    printf 'mkplan: counter (%s) is behind the highest plan on disk (%s); advancing it\n' \
        "$counter" "$fs_highest" >&2
    counter="$fs_highest"
fi

# Other clones' pushed plans take numbers too (GitHub #154).
if (( remote_highest_value > counter )); then
    printf 'mkplan: highest plan on the remote (%s) is ahead of the counter (%s); advancing it\n' \
        "$remote_highest_value" "$counter" >&2
    counter="$remote_highest_value"
fi

if (( meta_highest > counter )); then
    printf 'mkplan: highest plan on the plans branch (%s) is ahead of the counter (%s); advancing it\n' \
        "$meta_highest" "$counter" >&2
    counter="$meta_highest"
fi

next=$((counter + 1))
printf -v padded '%0*d' "$NUMBER_WIDTH" "$next"

# No separate collision scan: the counter is at least filesystem_highest (above),
# so $next is above every number the one shared scan rule can find. A second
# scan with a different rule would refuse numbers the daemon considers free.

target="$plan_dir/$padded-$name"
# In hybrid mode the folder is created on the plans branch and reached through
# a link at $target, which is also the path reported to the caller.
link_target="$target"
if [[ -n "$meta_dir" ]]; then
    target="$meta_dir/$padded-$name"
fi
if [[ -e "$target" || -e "$link_target" || -L "$link_target" ]]; then
    die "target folder already exists: $link_target"
fi

# --- create the folder + scaffold PLAN.md ----------------------------------

if ! mkdir "$target"; then
    die "could not create plan folder '$target' (permissions, or a concurrent run won the race)"
fi

title="${name//-/ }"
created="$(date +%F)"
plan_file="$target/PLAN.md"

# Owner from git identity, with a portable fallback.
if ! owner="$(git -C "$repo_root" config user.name)" || [[ -z "$owner" ]]; then
    owner="Unknown"
fi

# Project-managed template (Plan 00144): when the plan dir carries a tracked
# _TEMPLATE_.md, render it with pure-bash placeholder substitution — projects
# own their template while still getting the daemon default as a starting
# point (the deploy seeds it when missing and never overwrites it). Without
# one, fall back to the built-in skeleton below so the script stays drop-in
# self-contained.
readonly TEMPLATE_BASENAME="_TEMPLATE_.md"
template_file="$plan_dir/$TEMPLATE_BASENAME"
if [[ -f "$template_file" ]]; then
    if ! body="$(cat "$template_file")"; then
        die "could not read plan template '$template_file'"
    fi
    body="${body//\{\{PLAN_NUMBER\}\}/$padded}"
    body="${body//\{\{PLAN_TITLE\}\}/$title}"
    body="${body//\{\{CREATED_DATE\}\}/$created}"
    body="${body//\{\{OWNER\}\}/$owner}"
    printf '%s\n' "$body" > "$plan_file"
else
cat > "$plan_file" <<PLAN
# Plan $padded: $title

**Status**: Not Started
**Created**: $created
**Owner**: $owner
**Priority**: Medium

## Overview

<!-- 2-3 paragraphs: what this plan achieves and why. -->

## Goals

- <!-- clear, measurable goal -->

## Non-Goals

- <!-- what this plan will NOT do -->

## Tasks

### Phase 1: <!-- phase name -->

- [ ] ⬜ **Task 1.1**: <!-- description -->

## Success Criteria

- [ ] <!-- criterion that must be met -->

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/YYYY-MM-DD/<entry>.md — see CLAUDE/PlanJournalling.md. -->

- <!-- milestone or delivery commit hash -->
PLAN
fi

# --- scaffold the plan JOURNAL/ (Plan 00163) -------------------------------

# First-class plan journalling: a JOURNAL/ subfolder of per-day folders holding
# one append-only file per entry (JOURNAL/YYYY-MM-DD/HHMMSSZ-<category>-<hex>.md)
# — the linear activity log complementary to PLAN.md. Gated on a project-owned _JOURNAL_TEMPLATE_.md whose presence is the
# "this project journals" marker, so non-journalling projects get clean plans.
# Written with bash (mkdir / cat), not the Write tool — same reason as PLAN.md.
# (JOURNAL_DIR_BASENAME / JOURNAL_TEMPLATE_BASENAME are declared once, near
# the top, shared with --journal / Plan 00427.)
journal_template_file="$plan_dir/$JOURNAL_TEMPLATE_BASENAME"
if [[ -f "$journal_template_file" ]]; then
    journal_dir="$target/$JOURNAL_DIR_BASENAME"
    if ! mkdir "$journal_dir"; then
        die "could not create journal folder '$journal_dir'"
    fi
    # UTC, not local (Plan 00427 D3). ONE `date` call for the folder date and
    # the time, so a midnight-UTC straddle cannot split them.
    journal_stamp="$(date -u +%Y-%m-%d' '%H%M%S)"
    journal_ymd="${journal_stamp%% *}"
    journal_hms="${journal_stamp##* }"
    journal_day="${journal_ymd:2}"
    journal_time="${journal_hms:0:2}:${journal_hms:2:2}"
    if ! journal_body="$(cat "$journal_template_file")"; then
        die "could not read journal template '$journal_template_file'"
    fi
    # The template's seeded `## {{TIME}} · action` entry records plan CREATION;
    # it becomes this plan's first entry file (Plan 00543).
    seed_marker="## {{TIME}}"
    if [[ "$journal_body" != *"$seed_marker"* ]]; then
        die "journal template '$journal_template_file' has no seeded '$seed_marker' entry"
    fi
    journal_body="$seed_marker${journal_body#*"$seed_marker"}"
    journal_body="${journal_body//\{\{PLAN_NUMBER\}\}/$padded}"
    journal_body="${journal_body//\{\{PLAN_TITLE\}\}/$title}"
    journal_body="${journal_body//\{\{DATE\}\}/$journal_day}"
    journal_body="${journal_body//\{\{TIME\}\}/$journal_time}"
    journal_body="${journal_body//\{\{OWNER\}\}/$owner}"
    _write_journal_entry "$journal_dir" "$journal_ymd" "$journal_hms" action "$journal_body" >/dev/null \
        || die "could not write the seeded journal entry under '$journal_dir'"
fi

# --- advance the counter (only after a successful write) -------------------

# High-water-mark write (mirrors the daemon's max() semantics, Plan 00112): the
# lock guarantees `next` is monotonic, and max() is belt-and-braces against ever
# lowering the counter.
new_counter="$next"
if (( counter > new_counter )); then
    new_counter="$counter"
fi
write_counter "$repo_root" "$new_counter"

# Lock is released by the EXIT trap (release_lock).

# --- hybrid storage: link, commit and publish the new plan (Plan 00649) -----

# The number is taken, so release the numbering lock before the plans verbs
# take their own: the two locks are never nested.
if [[ -n "$meta_dir" ]]; then
    release_lock
    plans_cli mount --quiet >&2 || die "plans mount failed after creating $target"
    # The plan is committed now, so its index row has to be in the same commit
    # (plan QA's index-at-birth judges every plans commit).
    plans_cli index-add "$padded-$name" >&2 \
        || die "could not add the index row for $padded-$name on the plans branch"
    # The folder and its index row are written but not committed. Both must go in
    # ONE commit, or a later plan's commit sweeps up the row alone.
    plans_cli commit -m "Plan $padded: create $name" "$target" "$meta_dir/README.md" >&2 \
        || die "could not commit the new plan on the plans branch: $target and its index row are written but not committed; fix the reason above, then run: hooks-daemon plans commit -m 'Plan $padded: create $name' $target $meta_dir/README.md"
    # A rejected or offline push never loses the plan: it is committed locally,
    # and the next `plans push` publishes it.
    if ! plans_cli push >&2; then
        printf 'mkplan: warning: the new plan is committed on the plans branch but not pushed; run: hooks-daemon plans push\n' >&2
    fi
fi

# --- report ----------------------------------------------------------------

rel_target="${link_target#"$repo_root"/}"
# Stated for the dedupe dispatch below. The scout is asked to report how many
# live plans it checked, and until now the only thing that number could be
# reconciled against was the scout's own enumeration -- which is no check at
# all when the enumeration is what went wrong (Plan 00434, ledger 00422 N13).
root_plan_count="$(root_plan_folder_count "$plan_dir")"
cat >&2 <<DONE
mkplan: created plan $padded
  folder: $rel_target/
  plan:   $rel_target/PLAN.md
  counter $COUNTER_KEY -> $new_counter

Next steps (not done automatically):
  - Check nothing already covers this, BEFORE you invest in filling it in.
    Dispatch the hooks-daemon-plan-dedupe-scout agent with what this plan is
    about; it reads the still-live plans and names any that already cover it.
    TELL IT there are $root_plan_count plan folders in $plan_rel/ right now,
    this one included. Its report must say 'Checked N live plans.' - when that
    N is not $root_plan_count it read a different tree, so re-dispatch rather
    than act on the verdict. The number is stated here because the agent
    cannot audit its own count.
    Nothing is invested yet, so merging or superseding now costs one 'git rm -r'.
    Suggested, not required - it never blocks, and it can be wrong.
  - Fill in PLAN.md (overview, goals, tasks).
  - Add a row to $plan_rel/README.md under "Active Plans" (if the project keeps one).
DONE
if [[ -n "$meta_dir" ]]; then
    printf '  - This plan lives on the plans branch: its index row is already in %s/README.md\n' "$meta_dir" >&2
    printf '    and committed with it, so add NO row to %s/README.md; edit that row there when\n' "$plan_rel" >&2
    printf '    the status changes, and commit it with hooks-daemon plans commit.\n' >&2
fi

printf '%s\n' "$link_target"
