# shellcheck shell=bash
# _suite-work.inc.bash — where a test suite makes its working directory (issue #787).
#
#   suite_work_make REPO_ROOT SUITE_NAME
#
# Makes REPO_ROOT/untracked/suite-work/SUITE_NAME.XXXXXX and prints its path. It first removes
# what is older than a day there: a suite that was killed leaves its directory behind, and no
# suite runs for a day. Never untracked/scratch: the hooks daemon renames and removes what it
# finds there by age, also under a running suite.
#
# Any failure is a non-zero return with a message on stderr and no path on stdout. It sets no
# trap and does not count on the caller's errexit. A suite uses it as
#
#   work="$(suite_work_make "$REPO_ROOT" test-example)" || exit 1
#   export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"
#   trap 'rm -rf -- "$work"' EXIT

suite_work_make() {
    local root=${1:-} name=${2:-} base
    if [[ $# -ne 2 || $root != /* || ! -d $root || ! $name =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
        echo "suite_work_make: usage: suite_work_make REPO_ROOT SUITE_NAME (an absolute directory, a plain name)" >&2
        return 2
    fi
    base="$root/untracked/suite-work"
    if [[ -L $base ]]; then
        echo "suite_work_make: $base is a symlink; refusing to remove anything through it" >&2
        return 1
    fi
    mkdir -p -- "$base" || return 1
    # find follows no link, so an old symlink is removed and what it points at is not.
    if ! find "$base" -ignore_readdir_race -mindepth 1 -maxdepth 1 -mmin +1440 -exec rm -rf -- {} +; then
        echo "suite_work_make: $base holds an entry older than a day that cannot be removed (named above); remove by hand, then run the suite again" >&2
        return 1
    fi
    mktemp -d -- "$base/$name.XXXXXX"
}
