#!/usr/bin/env bash
# The shell prompt's git runs hardened (Plan 00266 review 4, issue #445).
#
# A real interactive bash draws its prompt in a checkout whose own .git/config names a
# core.fsmonitor (a script that writes a marker file), as a container that mounts the
# checkout could write. The prompt is bash-git-prompt's setGitPrompt: by default a stand-in
# that makes the same calls (git rev-parse --show-toplevel in the shell, then a separate
# status script running git --no-optional-locks status), or the real gitprompt.sh when
# BASH_GIT_PROMPT_DIR names a checkout of it (the play's pin). git-prompt-git is built from
# src-go (scripts/lib/go-tool.bash) and copied, as git, into a scratch directory that stands
# for /usr/local/libexec/git-prompt.
#
#   control  gitprompt.sh alone: the fsmonitor runs (the defect this suite proves red on)
#   hardened gitprompt.sh then files/var/local/git-prompt-hardened.bash: it does not run, the
#            prompt still shows the branch, and the shell's own git is the real one afterwards
#   hostile  .git a link to another repository: nothing of it runs, the prompt is marked
#   submodule  a populated submodule whose own config names a filter (Plan 00266 review 5, B1):
#            it does not run, though the stand-in passes no --ignore-submodules
#   resourced  gitprompt.sh sourced again alone (review 5, N3): only the draw bash had already
#            started runs plain git; the later draws are hardened again
#
# `set -e` is deliberately NOT used: every case runs so the summary is complete.
set -uo pipefail
unset GIT_DIR GIT_WORK_TREE

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
HARDENED="$REPO_ROOT/files/var/local/git-prompt-hardened.bash"

if ! command -v git >/dev/null; then
    echo "ERROR: git not found" >&2
    exit 2
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/shim" "$work/home/.cache" "$work/nowhere"
# run_go_command builds the command into the cache and execs it; run in a directory with no
# repository, it answers git's own refusal (128), and the binary stays in the cache.
(cd "$work/nowhere" && XDG_CACHE_HOME="$work/cache" bash -c 'source "$1" && run_go_command git-prompt-git rev-parse --git-dir' \
    go-tool "$SCRIPT_DIR/lib/go-tool.bash") 2>/dev/null
built=$?
if [ "$built" -ne 128 ] || ! cp "$work/cache/fedora-desktop-qa/cmd/git-prompt-git" "$work/shim/git"; then
    echo "FAIL: git-prompt-git did not build and run (exit $built)" >&2
    exit 1
fi

prompt_dir="${BASH_GIT_PROMPT_DIR:-$work/standin}"
if [ -z "${BASH_GIT_PROMPT_DIR:-}" ]; then
    mkdir -p "$prompt_dir"
    cat >"$prompt_dir/gitstatus.sh" <<'EOF'
#!/usr/bin/env bash
git --no-optional-locks status --porcelain --branch | awk 'NR == 1 { sub(/^## /, ""); print }'
EOF
    chmod 755 "$prompt_dir/gitstatus.sh"
    cat >"$prompt_dir/gitprompt.sh" <<EOF
setGitPrompt() {
  local repo branch
  repo=\$(git rev-parse --show-toplevel 2>/dev/null)
  if [[ -z "\$repo" ]]; then PS1='plain '; return; fi
  branch=\$("$prompt_dir/gitstatus.sh" 2>/dev/null)
  PS1="(\$branch) "
}
[[ "${PROMPT_COMMAND[*]-}" == *setGitPrompt* ]] || PROMPT_COMMAND+=(setGitPrompt)
EOF
fi

export GIT_CONFIG_GLOBAL="$work/gitconfig" GIT_CONFIG_NOSYSTEM=1
git config --file "$GIT_CONFIG_GLOBAL" user.email test@example.com
git config --file "$GIT_CONFIG_GLOBAL" user.name test

passed=0
failed=0
check() {
    if [ "$2" = "$3" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$1"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want %q\n        got  %q\n' "$1" "$2" "$3"
    fi
}

# planted <dir> — a checkout with one commit, a changed file and an fsmonitor that writes
# <dir>.ran when git starts it.
planted() {
    git init --quiet --initial-branch main "$1"
    printf 'one\n' >"$1/file"
    git -C "$1" add file
    git -C "$1" commit --quiet -m one
    printf '#!/bin/sh\necho ran >>%s.ran\n' "$1" >"$1.fsmonitor"
    chmod 700 "$1.fsmonitor"
    git -C "$1" config core.fsmonitor "$1.fsmonitor"
    printf 'two\n' >"$1/file"
}

# draw <cwd> <hardened yes|no> — an interactive bash draws a prompt in cwd; prints its PS1 and
# the git the shell finds afterwards. gitprompt.sh and the hook are sourced on one line, as
# ~/.bashrc sources both before the first prompt: a prompt drawn between them would run the
# unhardened setGitPrompt. The shell is bounded, so a prompt that hangs fails a case, not the run.
draw() {
    local extra=":"
    [ "$2" = yes ] && extra="source $HARDENED"
    local d='$'
    (cd "$1" && printf '%s\n' "GIT_PROMPT_ONLY_IN_REPO=1 GIT_PROMPT_FETCH_REMOTE_STATUS=0 GIT_PROMPT_HARDENED_DIR=$work/shim" \
        "source $prompt_dir/gitprompt.sh; $extra" ":" "${3:-:}" ":" "${4:-:}" ":" ":" "printf 'PS1:%s\n' \"${d}{PS1@P}\"" "printf 'GIT:%s\n' \"${d}(type -P git)\"" |
        HOME="$work/home" timeout 20 bash --norc --noprofile -i 2>/dev/null)
}

# line <output> <key> — the value of the last "<key>:" line.
line() { printf '%s\n' "$1" | awk -v k="$2:" 'index($0, k) == 1 { v = substr($0, length(k) + 1) } END { print v }'; }
# at <text> <part> — where part starts in text: 0 for absent, 1 for at the start.
at() { awk -v t="$1" -v p="$2" 'BEGIN { print index(t, p) }'; }
ran() { if [ -e "$1.ran" ]; then echo ran; else echo none; fi; }

echo "control: the prompt alone"
planted "$work/control"
draw "$work/control" no >/dev/null
check "the checkout's fsmonitor runs from an unhardened prompt (the defect)" ran "$(ran "$work/control")"

echo "hardened"
planted "$work/hardened"
out="$(draw "$work/hardened" yes)"
check "the checkout's fsmonitor does not run" none "$(ran "$work/hardened")"
check "the prompt still shows the branch" yes "$([ "$(at "$(line "$out" PS1)" main)" -gt 0 ] && echo yes)"
check "the shell's own git is the real one after the prompt" "$(type -P git)" "$(line "$out" GIT)"

echo "hostile .git"
planted "$work/victim"
mkdir -p "$work/hostile"
ln -s "$work/victim/.git" "$work/hostile/.git"
out="$(draw "$work/hostile" yes)"
check "nothing the linked repository names runs" none "$(ran "$work/victim")"
check "the prompt is marked refused" 1 "$(at "$(line "$out" PS1)" "(git refused) ")"

echo "submodule"
planted "$work/outer"
git -C "$work/outer" config --unset core.fsmonitor
git init --quiet --initial-branch main "$work/outer/sub"
printf '* filter=planted\n' >"$work/outer/sub/.gitattributes"
printf 'inner\n' >"$work/outer/sub/inner"
git -C "$work/outer/sub" add .gitattributes inner
git -C "$work/outer/sub" commit --quiet -m inner
printf '#!/bin/sh\necho ran >>%s.ran\ncat\n' "$work/sub" >"$work/sub.filter"
chmod 700 "$work/sub.filter"
git -C "$work/outer/sub" config filter.planted.clean "$work/sub.filter"
touch -d '2099-01-01' "$work/outer/sub/inner"
git -C "$work/outer" update-index --add --cacheinfo "160000,$(git -C "$work/outer/sub" rev-parse HEAD),sub"
git -C "$work/outer" commit --quiet -m sub
out="$(draw "$work/outer" yes)"
check "the submodule's own filter does not run" none "$(ran "$work/sub")"
check "the prompt still shows the branch" yes "$([ "$(at "$(line "$out" PS1)" main)" -gt 0 ] && echo yes)"

echo "gitprompt.sh sourced again alone"
planted "$work/resourced"
draw "$work/resourced" yes "source $prompt_dir/gitprompt.sh" "rm -f $work/resourced.ran" >/dev/null
check "the draws after the one already started run no plain git" none "$(ran "$work/resourced")"

printf '\npassed: %s failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
