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
# it), from inside the prompt; git-prompt-fetch is itself hardened, and finds the real git
# with the prompt's directory taken off PATH again.
function async_run() {
  { PATH="${PATH#"$GIT_PROMPT_HARDENED_DIR":}" git-prompt-fetch > ~/.cache/git-prompt-fetch.log 2>&1; } 3>&- 4>&- 5>&- 6>&- 7>&- 8>&- 9>&- &
}

# GIT_INDEX_FILE=/dev/null keeps gitprompt.sh from copying the checkout's index (createPrivateIndex,
# which would follow a link the checkout planted); git-prompt-git drops it, so git reads the
# real index (the status takes no lock).
function git_prompt_hardened() {
  local -x PATH="$GIT_PROMPT_HARDENED_DIR:$PATH" GIT_INDEX_FILE=/dev/null
  local status=0
  git rev-parse --git-dir >/dev/null 2>/dev/null || status=$?
  # The mark comes off first, so gitprompt.sh never keeps a marked prompt as the plain one.
  PS1="${PS1#"$_git_prompt_mark"}"
  setGitPrompt
  if [[ $status -eq $_git_prompt_refused ]]; then
    PS1="$_git_prompt_mark$PS1"
  fi
}

# gitprompt.sh put setGitPrompt in PROMPT_COMMAND; the hardened call takes its place. Sourced
# again, gitprompt.sh adds setGitPrompt again, which then becomes a no-op.
_git_prompt_entry=git_prompt_hardened
if [[ " ${PROMPT_COMMAND[*]-} " == *git_prompt_hardened* ]]; then
  _git_prompt_entry=:
fi
PROMPT_COMMAND=("${PROMPT_COMMAND[@]//setGitPrompt/$_git_prompt_entry}")
unset _git_prompt_entry
