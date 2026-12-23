# shellcheck shell=bash
# Sourced by ~/.bashrc right after bash-git-prompt's gitprompt.sh (play-git-configure-and-tools.yml).
#
# The prompt runs git in whatever directory the shell is in, every time it draws: a checkout a
# container mounts and writes included, whose .git/config could name an fsmonitor, a pager or a
# filter for the host's git to start (Plan 00266 review 4, issue #445). So the prompt's own git
# calls, and the gitstatus.sh it runs, find git-prompt-git first on PATH as "git": git under
# gitx's hardening, and a checkout whose .git points elsewhere refused (exit 78). There the
# prompt shows no git status, only the mark below; "$GIT_PROMPT_HARDENED_DIR/git" rev-parse
# --git-dir, run there, says why.
# The person's own git is untouched: PATH is local to git_prompt_hardened, so bash puts it back
# when the prompt is drawn, or interrupted.

GIT_PROMPT_HARDENED_DIR="${GIT_PROMPT_HARDENED_DIR:-/usr/local/libexec/git-prompt}"

# Exit status of git-prompt-git for a checkout it will not run git in (term.ExitConfig).
_git_prompt_refused=78
_git_prompt_mark='(git refused) '

# bash-git-prompt runs its remote fetch, and nothing else, through async_run (the play asserts
# it), from inside the prompt; _git-prompt-fetch is itself hardened, and finds the real git
# with the prompt's directory taken off PATH again. Defined by a function, so each draw can
# define it again (_git_prompt_reharden).
function _git_prompt_harden_async_run() {
  function async_run() {
    { PATH="${PATH#"$GIT_PROMPT_HARDENED_DIR":}" _git-prompt-fetch > ~/.cache/git-prompt-fetch.log 2>&1; } 3>&- 4>&- 5>&- 6>&- 7>&- 8>&- 9>&- &
  }
}
_git_prompt_harden_async_run

# GIT_INDEX_FILE=/dev/null keeps gitprompt.sh from copying the checkout's index (createPrivateIndex,
# which would follow a link the checkout planted); git-prompt-git drops it, so git reads the
# real index (the status takes no lock).
# GIT_PROMPT_IGNORE_SUBMODULES=1 makes gitstatus.sh pass --ignore-submodules, which git-prompt-git
# forces in any case: a status that recurses starts git in each submodule under that submodule's
# own config (Plan 00266 review 5, B1), and the checkout's own .bash-git-rc can set this back to 0.
# GIT_PROMPT_WITH_USERNAME_AND_REPO=0 keeps remote.origin.url, which the checkout writes, out of
# PS1, where bash would expand a $(...) in it (review 5, N2); git-prompt-git refuses that read too.
# GIT_PROMPT_WALKED names the git directory the draw's first call walked, so its other calls do
# not walk it again (review 5, S1).
function git_prompt_hardened() {
  local -x PATH="$GIT_PROMPT_HARDENED_DIR:$PATH" GIT_INDEX_FILE=/dev/null
  local -x GIT_PROMPT_IGNORE_SUBMODULES=1 GIT_PROMPT_WITH_USERNAME_AND_REPO=0 GIT_PROMPT_WALKED
  local status=0
  _git_prompt_reharden
  GIT_PROMPT_WALKED=$(git --prompt-walk 2>/dev/null) || status=$?
  # The mark comes off first, so gitprompt.sh never keeps a marked prompt as the plain one.
  PS1="${PS1#"$_git_prompt_mark"}"
  setGitPrompt
  if [[ $status -eq $_git_prompt_refused ]]; then
    PS1="$_git_prompt_mark$PS1"
  fi
}

# gitprompt.sh sourced again on its own (not through ~/.bashrc, which sources this file after it)
# defines its plain async_run again and adds setGitPrompt to PROMPT_COMMAND again (review 5, N3).
# Each draw defines the hardened async_run again and takes the plain setGitPrompt out, and says
# so. bash read PROMPT_COMMAND for that draw before this ran, so the plain setGitPrompt still
# runs in that one draw: no hook can stop it, only sourcing this file after gitprompt.sh.
function _git_prompt_reharden() {
  _git_prompt_harden_async_run
  if [[ " ${PROMPT_COMMAND[*]-} " == *" setGitPrompt "* ]]; then
    PROMPT_COMMAND=("${PROMPT_COMMAND[@]/#setGitPrompt/:}")
    echo "git-prompt: gitprompt.sh was sourced again without /var/local/git-prompt-hardened.bash after it; hardened again, but that prompt ran plain git" >&2
  fi
}

# gitprompt.sh put setGitPrompt in PROMPT_COMMAND; the hardened call takes its place. Sourced
# again with this file after it (as ~/.bashrc does), gitprompt.sh's setGitPrompt is replaced again.
_git_prompt_entry=git_prompt_hardened
if [[ " ${PROMPT_COMMAND[*]-} " == *git_prompt_hardened* ]]; then
  _git_prompt_entry=:
fi
PROMPT_COMMAND=("${PROMPT_COMMAND[@]//setGitPrompt/$_git_prompt_entry}")
unset _git_prompt_entry
