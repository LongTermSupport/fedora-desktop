# shellcheck shell=bash
#
# _git-cache.inc.bash — sourced, after _planlib.inc.bash, by plan scripts that keep a git
# repository between runs (a mirror, a clone they work in). Sourced, never executed: no shell
# options, no `exit`. Tests: scripts/test-planlib.bash. Its own file beside _git-tmp.inc.bash,
# which holds the throwaway kind, so that each stays within the bash limits.
#
# WHY. A repository kept under the checkout's untracked/ leaves a nested .git in every worktree
# that runs the script, which blocks the worktree's removal and the deletion of its merged branch
# (issue #697). The semgrep rule plan-git-repo-in-checkout (CLAUDE/QA.md) holds every git init,
# clone, worktree add and submodule add in a plan script to a path that names PLAN_GIT_TMP or
# calls plan_git_cache on that line.

# plan_git_cache <name> — print the path of <name>:
# "${XDG_CACHE_HOME:-$HOME/.cache}/fedora-desktop/plan-<NNNNN>/<name>", per user and outside the
# checkout. Makes the directory it sits in, never the repository itself, so a script can still
# ask whether the repository is there yet. Call it on the line that makes the repository, and
# assign the path before git runs (a failure inside git's own arguments would hand git an empty
# path, which set -e does not stop):
#   if ! repo="$(plan_git_cache mirror.git)" || ! git init --quiet --bare "${repo}"; then
#       return 1
#   fi
# A cache inside the checkout is refused, checked by name before anything is made and again once
# the directory resolves (through a link).
plan_git_cache() {
    local name="${1:-}" root="${XDG_CACHE_HOME:-${HOME:+${HOME}/.cache}}" dir="" real=""
    if [[ -z "${PLAN_REPO_ROOT:-}" ]]; then
        _plan_err "plan_git_cache called before plan_init" || return 1
    fi
    if [[ ! "${name}" =~ ^[A-Za-z0-9_][A-Za-z0-9._-]*$ ]]; then
        _plan_err "plan_git_cache: '${name}' is not a plain name (letters, digits, . _ -, no /)" || return 1
    fi
    if [[ "${root}" != /* ]]; then
        _plan_err "plan_git_cache: XDG_CACHE_HOME (or HOME) is '${root}', not an absolute path" || return 1
    fi
    if [[ ! "$(basename "${PLAN_SCRIPT_DIR}")" =~ ^([0-9]{5})- ]]; then
        _plan_err "plan_git_cache: ${PLAN_SCRIPT_DIR} is not a plan folder (NNNNN-name)" || return 1
    fi
    dir="${root}/fedora-desktop/plan-${BASH_REMATCH[1]}"
    _plan_git_cache_outside "${dir}" || return 1
    real="$(mkdir -p -- "${dir}" && cd -- "${dir}" && pwd -P)" || return 1
    _plan_git_cache_outside "${real}" || return 1
    printf '%s/%s\n' "${dir}" "${name}"
}

_plan_git_cache_outside() {
    if [[ "$1" == "${PLAN_REPO_ROOT}" || "$1" == "${PLAN_REPO_ROOT}"/* ]]; then
        _plan_err "plan_git_cache: $1 is inside the checkout ${PLAN_REPO_ROOT}; point XDG_CACHE_HOME outside it" || return 1
    fi
}
