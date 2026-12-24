# shellcheck shell=bash
# checked-top.bash — the root of the tree a QA gate was started in (issue #752). SOURCE this.
#
#   root=$(checked_top qa-x) || exit 2
#
# git answers for the work tree it finds from the current directory. In a copy of a commit that lies
# inside another checkout that is the other checkout, and a gate would judge files that are not the
# copy's. checked_top prints the current directory only when git says it is a work tree's top level;
# otherwise it says which two directories differ and returns 2, cannot judge.

checked_top() {
    local top
    if ! top=$(git rev-parse --show-toplevel); then
        echo "ERROR: $1: git names no work tree for $PWD, so the gate cannot judge it" >&2
        return 2
    fi
    if [[ ! "$top" -ef "$PWD" ]]; then
        echo "ERROR: $1: $PWD is not the top level of the work tree git finds there ($top); run it from the top level of the tree to judge" >&2
        return 2
    fi
    printf '%s\n' "$PWD"
}
