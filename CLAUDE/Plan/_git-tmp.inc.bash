# shellcheck shell=bash
#
# _git-tmp.inc.bash — sourced, after _planlib.inc.bash, by plan scripts that make throwaway git
# repositories. Sourced, never executed: no shell options, no `exit`. Tests:
# scripts/test-planlib.bash.
#
# WHY. PLAN_RUN_DIR is inside the checkout (untracked/plan-runs/...). A repository made there
# leaves a nested .git in every worktree that runs the script, and that blocks the worktree's
# removal and the deletion of its merged branch (issue #697). The semgrep rule
# plan-git-repo-in-checkout (CLAUDE/QA.md) holds every git init, clone, worktree add and
# submodule add in a plan script to a path that names PLAN_GIT_TMP.

# The run's directory for throwaway git repositories. Inherited, so a script a plan script runs
# makes its repositories in the directory its parent owns and removes.
PLAN_GIT_TMP="${PLAN_GIT_TMP:-}"

# plan_git_tmp — make PLAN_GIT_TMP, a fresh directory under the system temp, removed on the way
# out however the run ends (plan_on_cleanup; the EXIT handler is armed here when no run log
# armed it, as plan_deploy_leg does). Idempotent; a directory inherited from the plan script
# that ran this one is used as it is, and left to that script to remove.
#
# Call it as a plain statement, after plan_init: in a subshell the directory would be made, then
# forgotten and removed when the subshell ends. A temp directory inside the checkout (TMPDIR set
# there) is refused, since it is the very place this exists to keep repositories out of.
plan_git_tmp() {
    local made="" real=""
    if [[ -z "${PLAN_REPO_ROOT:-}" ]]; then
        _plan_err "plan_git_tmp called before plan_init" || return 1
    fi
    if [[ "${BASH_SUBSHELL}" -ne 0 ]]; then
        _plan_err "plan_git_tmp must be a plain statement, not inside \$( ), ( ) or a pipeline: the directory would be removed when the subshell ends" || return 1
    fi
    if [[ -n "${PLAN_GIT_TMP}" ]]; then
        if [[ ! -d "${PLAN_GIT_TMP}" ]]; then
            _plan_err "PLAN_GIT_TMP is ${PLAN_GIT_TMP}, which is not a directory" || return 1
        fi
        export PLAN_GIT_TMP
        return 0
    fi
    if ! made="$(mktemp -d "${TMPDIR:-/tmp}/plan-git.XXXXXXXX")"; then
        _plan_err "could not make a temporary directory for git repositories under ${TMPDIR:-/tmp}" || return 1
    fi
    if ! real="$(cd -- "${made}" && pwd -P)"; then
        _plan_err "could not resolve the temporary directory ${made}" || return 1
    fi
    if [[ "${real}" == "${PLAN_REPO_ROOT}" || "${real}" == "${PLAN_REPO_ROOT}"/* ]]; then
        rmdir -- "${made}" || return 1
        _plan_err "the temporary directory ${real} is inside the checkout ${PLAN_REPO_ROOT} (TMPDIR is ${TMPDIR:-unset}); point TMPDIR outside it" || return 1
    fi
    PLAN_GIT_TMP="${real}"
    export PLAN_GIT_TMP
    plan_on_cleanup _plan_remove_git_tmp || return 1
    if [[ -z "$(trap -p EXIT)" ]]; then
        trap '_plan_finalize_log' EXIT
    fi
}

# _plan_remove_git_tmp — the cleanup plan_git_tmp registers: its directory, and nothing else.
_plan_remove_git_tmp() {
    case "${PLAN_GIT_TMP}" in
        */plan-git.*) rm -rf -- "${PLAN_GIT_TMP}" ;;
        *) _plan_err "PLAN_GIT_TMP is '${PLAN_GIT_TMP}', not a directory plan_git_tmp made; not removed" || return 1 ;;
    esac
}
