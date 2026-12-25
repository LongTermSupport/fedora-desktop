#!/usr/bin/env bash
# The kickstart's pre-clone step (fedora-install/ks.cfg) only ever makes a new checkout: it changes
# no repository and no file that is already there, and a refused clone does not stop the install
# (issue #791).
#
# The step is read from ks.cfg, never copied here. `su` is a function, /home is a temp directory,
# and the repository it clones is a local one.
# `set -e` is not used: every case runs so the summary is complete.
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
KS="${KS_CFG:-$REPO_ROOT/fedora-install/ks.cfg}"
passed=0
failed=0

# shellcheck source=scripts/lib/count-in.bash
source "$REPO_ROOT/scripts/lib/count-in.bash" || exit 1

work="$(mktemp -d)" || exit 1
trap 'rm -rf "$work"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com
export GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com

check() {
    if [[ "$2" == "$3" ]]; then
        printf 'PASS: %s\n' "$1"
        passed=$((passed + 1))
    else
        printf 'FAIL: %s\n  expected: %s\n  got:      %s\n' "$1" "$3" "$2" >&2
        failed=$((failed + 1))
    fi
}

# new_repo DIR FILE makes a repository whose F44 branch holds FILE.
new_repo() {
    if ! { git init -q -b F44 "$1" && echo committed > "$1/$2" && git -C "$1" add "$2" && git -C "$1" commit -q -m "$2"; }; then
        echo "ERROR: could not make the test repository $1" >&2
        exit 2
    fi
}

new_repo "$work/origin" run.bash
{
    cat << 'EOF'
su() { HOME="$CASE_HOME/tester" bash -c "$4"; }
KS_USERNAME=tester
EOF
    awk '/^SETUP_BRANCH=/ { on = 1 } on && /Repository cloned/ { exit } on { print }' "$KS"
    printf '%s\n' 'echo cloned; else echo refused; fi'
} > "$work/step.bash"
step=$(< "$work/step.bash")
step=${step//https:\/\/github.com\/LongTermSupport\/fedora-desktop.git/$work/origin}
printf '%s\n' "${step//\/home\//\$CASE_HOME/}" > "$work/step.bash"
check "ks.cfg holds the pre-clone step" "$(count_in "$work/step.bash" -e 'git clone -b')" 1
check "the step names no real home" "$(count_in "$work/step.bash" -e '/home/')" 0
check "the step names no repository on the network" "$(count_in "$work/step.bash" -e 'github\.com')" 0

# preclone runs the step for the user "tester" of $CASE_HOME and prints cloned or refused last.
preclone() {
    bash "$work/step.bash" 2> "$work/step.err" | awk '{ last = $0 } END { print last }'
}

export CASE_HOME="$work/fresh"
mkdir -p "$CASE_HOME/tester"
check "an empty home gets the checkout" "$(preclone)" cloned
check "the checkout holds the repository" "$(cat "$CASE_HOME/tester/Projects/fedora-desktop/run.bash")" committed

CASE_HOME="$work/taken"
mkdir -p "$CASE_HOME"
new_repo "$CASE_HOME/tester" notes
git -C "$CASE_HOME/tester" remote add origin "$work/origin"
echo edited > "$CASE_HOME/tester/notes"
mkdir -p "$CASE_HOME/tester/Projects/fedora-desktop"
echo kept > "$CASE_HOME/tester/Projects/fedora-desktop/file"
before=$(git -C "$CASE_HOME/tester" rev-parse HEAD)
check "a directory that is already there is refused, not updated" "$(preclone)" refused
check "a file in the home stays as it was" "$(cat "$CASE_HOME/tester/notes")" edited
check "no commit moves" "$(git -C "$CASE_HOME/tester" rev-parse HEAD)" "$before"
check "the directory keeps its file" "$(cat "$CASE_HOME/tester/Projects/fedora-desktop/file")" kept

echo "RESULT: passed: $passed failed: $failed"
[[ $failed -eq 0 ]]
