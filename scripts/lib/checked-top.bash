# shellcheck shell=bash
# checked-top.bash — the root of the tree a gate or tool was started in (issue #752). SOURCE this.
#
#   root=$(checked_top qa-x) || exit 2
#
# git answers for the work tree it finds from the current directory. In a copy of a commit that lies
# inside another checkout that is the other checkout, and a gate would judge files that are not the
# copy's. checked_top prints the current directory only when git says it is a work tree's top level;
# otherwise it says which two directories differ and returns 2, cannot judge. With GIT_DIR or
# GIT_WORK_TREE set git calls any directory the top (it sets GIT_DIR for a linked worktree's hook), so
# git must then find the same repository without them.

checked_top() {
    local top named found
    if ! top=$(git rev-parse --show-toplevel); then
        echo "ERROR: $1: git names no work tree for $PWD, so $1 cannot work there" >&2
        return 2
    fi
    if [[ ! "$top" -ef "$PWD" ]]; then
        echo "ERROR: $1: $PWD is not the top level of the work tree git finds there ($top), so git would answer for that tree; $1 works only at the top level of a checkout of its own" >&2
        return 2
    fi
    if [[ -n "${GIT_DIR:-}${GIT_WORK_TREE:-}" ]]; then
        named=$(git rev-parse --show-toplevel --absolute-git-dir) || return 2
        found=$(env -u GIT_DIR -u GIT_WORK_TREE git rev-parse --show-toplevel --absolute-git-dir) || found="no repository"
        if [[ "$named" != "$found" ]]; then
            echo "ERROR: $1: GIT_DIR or GIT_WORK_TREE names another repository than the one at $PWD, so git would answer for that one" >&2
            return 2
        fi
    fi
    printf '%s\n' "$PWD"
}
