#!/usr/bin/env bash
# Drive run.bash's single-play mode end to end (Plan 00137 T1.4 + T2.1): the unattended
# `--headless <play>.yml` path, and the play lock both modes now take.
#
# The REAL run.bash and the REAL lock helper run in a throwaway checkout, against stubs
# for everything that would touch the machine: ansible-playbook (records what it was
# given, what its stdin was, and whether the play lock was held while it ran), sudo (a
# NOPASSWD or password-sudo box, on request) and whoami (run.bash refuses root, and the
# CCY container is root). Nothing here runs a play or needs a TTY.
#
# `set -e` is deliberately NOT used: every case must run so the summary shows the whole
# picture, and each result is checked explicitly.

set -uo pipefail
unset GIT_DIR GIT_WORK_TREE

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %q\n        got:  %q\n' "$label" "$want" "$got" >&2
    fi
}
yes_if() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}

for tool in flock python3 git go; do
    if ! command -v "$tool" >/dev/null; then
        echo "FAIL: $tool is required by the code under test and is not installed" >&2
        exit 1
    fi
done

# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
SCRATCH="$(suite_work_make "$REPO_ROOT" single-play-test)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"  # git must not read the checkout's own remote and config
cleanup() { rm -rf "$SCRATCH"; }
trap cleanup EXIT

# ── a throwaway checkout: the real run.bash and lock helper, one fixture play ─────────
CHECKOUT="$SCRATCH/checkout"
mkdir -p "$CHECKOUT/helpers/play_lock" "$CHECKOUT/playbooks/imports"
cp "$REPO_ROOT/run.bash" "$CHECKOUT/run.bash"
cp "$REPO_ROOT/helpers/play_lock/lock.py" "$CHECKOUT/helpers/play_lock/lock.py"
printf -- '- hosts: localhost\n  tasks: []\n' >"$CHECKOUT/playbooks/imports/play-fixture.yml"
PLAY="playbooks/imports/play-fixture.yml"
# The checkout gate (R78) runs for real: the checkout is a git repository level with a bare
# upstream, and run.bash builds src-go/cmd/checkout-gate from this repository's own src-go.
mkdir -p "$CHECKOUT/scripts/lib"
cp "$REPO_ROOT/scripts/lib/go-tool.bash" "$CHECKOUT/scripts/lib/go-tool.bash"
ln -s "$REPO_ROOT/src-go" "$CHECKOUT/src-go"
# The gate's git reaches only https or ssh remotes, and over ssh only a trusted one (gitx,
# Plan 00266), so the upstream is this repository's own ssh remote, which gitx trusts with no
# list; the fake ssh below serves it from the local bare repository.
BIN="$SCRATCH/bin"
mkdir -p "$BIN"
UPSTREAM_URL="git@github.com:LongTermSupport/fedora-desktop.git"
cat >"$BIN/ssh" <<'EOF'
#!/usr/bin/env bash
# git runs ssh [option]... host command; the command runs here, as sshd would run it remotely.
set -euo pipefail
cmd="${!#}"
case "$cmd" in
"git-upload-pack 'LongTermSupport/fedora-desktop.git'" | "git-receive-pack 'LongTermSupport/fedora-desktop.git'")
    exec "${cmd%% *}" "$(dirname "$0")/../upstream.git" ;;
esac
echo "fake ssh: not the fixture's upstream: $cmd" >&2
exit 1
EOF
chmod +x "$BIN/ssh"
g() { PATH="$BIN:$PATH" git -C "$CHECKOUT" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false "$@"; }
git init -q --bare -b F44 "$SCRATCH/upstream.git"
g init -q -b F44
printf 'src-go\n__pycache__/\n' >>"$CHECKOUT/.git/info/exclude"
g add -A
g commit -q -m fixture
g remote add origin "$UPSTREAM_URL"
g push -q -u origin F44

RUNTIME="$SCRATCH/runtime"
mkdir -m 700 "$RUNTIME"
LOCK="$RUNTIME/fedora-desktop-plays.lock"
LOG="$SCRATCH/calls.log"
FAKE_HOME="$SCRATCH/home"
mkdir -p "$FAKE_HOME/.local/bin"
# run.bash's own temporary files land here, so the fake play can look for a password copy.
TEST_TMP="$SCRATCH/tmp"
mkdir -p "$TEST_TMP"

# ── the fakes ────────────────────────────────────────────────────────────────────────
ln -s "$(command -v go)" "$BIN/go"
# ansible-playbook lives ONLY in ~/.local/bin, as pipx puts it, so a headless run that did
# not add that directory to PATH cannot find it.
cat >"$FAKE_HOME/.local/bin/ansible-playbook" <<'EOF'
#!/usr/bin/env bash
{
    printf 'argv:'
    printf ' %s' "$@"
    printf '\n'
    printf 'binary: %s\n' "$0"
    printf 'stdin: %s\n' "$(readlink /proc/self/fd/0)"
    prev=""
    for a in "$@"; do
        if [ "$prev" = "--become-password-file" ]; then
            printf 'become-file: %s\n' "$a"
            # As the real CLI does: `-` is read from stdin to EOF; any other value is
            # realpath'd first, which turns a pipe's /dev/fd/N into a path that does not exist.
            if [ "$a" = "-" ]; then
                printf 'become-kind: %s\n' "$(stat -L -c %F /proc/self/fd/0)"
                secret="$(cat)"
            elif [ -e "$(realpath -m -- "$a")" ]; then
                printf 'become-kind: %s\n' "$(stat -L -c %F -- "$a")"
                secret="$(cat -- "$a")"
            else
                echo "ERROR! The password file $a was not found" >&2
                exit 5
            fi
            printf 'become: %s\n' "$secret"
            # Any copy of the password while the play runs, in the three places run.bash
            # could write one (its temporary files, the home, the runtime directory): a
            # same-uid process could read it from there.
            # grep's 1 is no copy; 2 (a file or directory it could not read) is no answer.
            copies_rc=0
            copies="$(grep -rlF -- "$secret" "$TMPDIR" "$HOME" "$XDG_RUNTIME_DIR")" || copies_rc=$?
            case "$copies_rc" in
            0) printf 'tmp-copies: %s\n' "$(grep -c '' <<<"$copies")" ;;
            1) printf 'tmp-copies: 0\n' ;;
            *) printf 'tmp-copies: unknown, grep exit %s\n' "$copies_rc" ;;
            esac
        fi
        prev="$a"
    done
    if flock -n "$TEST_LOCK" true; then echo "lock: free"; else echo "lock: held"; fi
} >>"$TEST_LOG"
exit "${FAKE_PLAY_RC:-0}"
EOF
# sudo: `-k -n true` is the NOPASSWD probe; `-k -S -p '' true` reads the password on stdin,
# which is how an unattended single play proves it without writing it to a file.
cat >"$BIN/sudo" <<'EOF'
#!/usr/bin/env bash
case "$*" in
"-k -n true")
    if [ "${FAKE_NOPASSWD:-0}" = 1 ]; then exit 0; fi
    echo "sudo: a password is required" >&2
    exit 1
    ;;
"-k -S -p  true")
    given=""
    IFS= read -r given
    if [ "$given" = "${FAKE_SUDO_PASSWORD:-}" ]; then exit 0; fi
    echo "sudo: 1 incorrect password attempt" >&2
    exit 1
    ;;
*)
    echo "fake sudo: unexpected call: $*" >&2
    exit 97
    ;;
esac
EOF
printf '#!/usr/bin/env bash\necho tester\n' >"$BIN/whoami"
chmod 755 "$BIN/sudo" "$BIN/whoami" "$FAKE_HOME/.local/bin/ansible-playbook"

# run_play [env assignments...] -- <run.bash args...>. stdin is a PIPE, not /dev/null, so
# the "stdin is closed" check proves run.bash's own redirect rather than this harness's.
run_play() {
    local -a assigns=()
    while [ "$1" != "--" ]; do
        assigns+=("$1")
        shift
    done
    shift
    : >"$LOG"
    out="$(printf '' | env -u RUN_BASH_HEADLESS -u FEDORA_DESKTOP_PLAY_LOCK_FD \
        HOME="$FAKE_HOME" PATH="$BIN:/usr/bin:/bin" XDG_RUNTIME_DIR="$RUNTIME" TMPDIR="$TEST_TMP" \
        TEST_LOG="$LOG" TEST_LOCK="$LOCK" GOCACHE="$GO_BUILD_CACHE" "${assigns[@]}" \
        bash "$CHECKOUT/run.bash" "$@" 2>&1)"
    rc=$?
}
# from_log <grep options and -e patterns...> — the matching lines of the fake's log. grep's 1 is
# no such line; any other failure (a log it cannot read) prints an error line, which no check
# expects, so a log that could not be read never passes as "the play never ran".
from_log() {
    local got rc=0
    got="$(grep "$@" -- "$LOG")" || rc=$?
    case "$rc" in
    0 | 1) printf '%s\n' "$got" ;;
    *) echo "error: exit $rc from grep on $LOG" ;;
    esac
}
ran() { from_log -c -e '^argv:'; }
GO_BUILD_CACHE="$(go env GOCACHE)"

echo "=== --headless <play>: an unattended play on a NOPASSWD box ==="
run_play FAKE_NOPASSWD=1 -- --headless "$PLAY" -e some=var
check "exits 0" "0" "$rc"
check "runs the play once" "1" "$(ran)"
check "with no become flag (NOPASSWD)" "0" "$(from_log -c -e '--become-password-file')"
check "forwards the ansible-playbook arguments" "yes" "$(yes_if grep -q -- 'argv: .*play-fixture.yml -e some=var$' "$LOG")"
check "stdin is closed (/dev/null)" "stdin: /dev/null" "$(from_log -e '^stdin:')"
check "finds ansible-playbook in ~/.local/bin although PATH lacked it" "1" "$(ran)"
check "holds the play lock while the play runs" "lock: held" "$(from_log -e '^lock:')"
check "says the preflight was sudo-only" "yes" "$(yes_if grep -q 'Unattended play preflight OK.*sudo=NOPASSWD:ALL' <<<"$out")"
check "the lock is free again afterwards" "yes" "$(yes_if flock -n "$LOCK" true)"
check "and names the last holder" "yes" "$(yes_if grep -q "what=run.bash $PLAY" "$LOCK")"

echo "=== RUN_BASH_HEADLESS=1 through the same path (what a play's shebang does) ==="
run_play FAKE_NOPASSWD=1 RUN_BASH_HEADLESS=1 -- "$CHECKOUT/$PLAY"
check "exits 0" "0" "$rc"
check "runs the play" "1" "$(ran)"

echo "=== password sudo, the password handed over as an inherited descriptor ==="
PW="$SCRATCH/sudo-pass"
printf 'correct horse' >"$PW"
chmod 600 "$PW"
: >"$LOG"
out="$(env -u FEDORA_DESKTOP_PLAY_LOCK_FD HOME="$FAKE_HOME" PATH="$BIN:/usr/bin:/bin" \
    XDG_RUNTIME_DIR="$RUNTIME" TMPDIR="$TEST_TMP" TEST_LOG="$LOG" TEST_LOCK="$LOCK" \
    FAKE_NOPASSWD=0 FAKE_SUDO_PASSWORD='correct horse' RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/3 \
    bash "$CHECKOUT/run.bash" --headless "$PLAY" </dev/null 3<"$PW" 2>&1)"
rc=$?
check "exits 0" "0" "$rc"
check "Ansible gets the password through --become-password-file" "become: correct horse" "$(from_log -e '^become:')"
check "through a pipe, not a file" "become-kind: fifo" "$(from_log -e '^become-kind:')"
check "and no copy of it is in TMPDIR, HOME or XDG_RUNTIME_DIR while the play runs" "tmp-copies: 0" "$(from_log -e '^tmp-copies:')"
check "says the password route was proven" "yes" "$(yes_if grep -q 'sudo=password' <<<"$out")"

# The descriptor must be READ, never reopened by its /dev/fd path. On the host the caller
# is root and the password file is root-only 0600: a user opening /dev/fd/3 re-checks the
# file's permissions and gets EACCES, even though the descriptor it inherited is readable.
# A socket reproduces that for any user, root included: its /dev/fd path cannot be opened
# at all, while reading the descriptor works.
: >"$LOG"
out="$(env -u FEDORA_DESKTOP_PLAY_LOCK_FD HOME="$FAKE_HOME" PATH="$BIN:/usr/bin:/bin" \
    XDG_RUNTIME_DIR="$RUNTIME" TMPDIR="$TEST_TMP" TEST_LOG="$LOG" TEST_LOCK="$LOCK" \
    FAKE_NOPASSWD=0 FAKE_SUDO_PASSWORD='correct horse' RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/3 \
    python3 -c '
import os, socket, sys
ours, theirs = socket.socketpair()
ours.sendall(b"correct horse")
ours.close()
os.dup2(theirs.fileno(), 3)
os.execvp("bash", ["bash", *sys.argv[1:]])
' "$CHECKOUT/run.bash" --headless "$PLAY" </dev/null 2>&1)"
rc=$?
check "a descriptor whose path cannot be reopened: exits 0" "0" "$rc"
check "and Ansible still gets the password" "become: correct horse" "$(from_log -e '^become:')"

run_play FAKE_NOPASSWD=0 FAKE_SUDO_PASSWORD='right' RUN_BASH_SUDO_PASSWORD_FILE="$PW" -- --headless "$PLAY"
check "a wrong password refuses the run" "1" "$rc"
check "before the play runs" "0" "$(ran)"

run_play FAKE_NOPASSWD=0 -- --headless "$PLAY"
check "no NOPASSWD and no password refuses the run" "1" "$rc"
check "and runs nothing" "0" "$(ran)"
check "naming the two ways to fix it" "yes" "$(yes_if grep -q 'RUN_BASH_SUDO_PASSWORD_FILE' <<<"$out")"

echo "=== a failing play ==="
run_play FAKE_NOPASSWD=1 FAKE_PLAY_RC=4 -- --headless "$PLAY"
check "exits with the play's own status" "4" "$rc"
check "and asks nothing (no issue-filing prompt)" "no" "$(yes_if grep -q 'create a GitHub issue' <<<"$out")"

echo "=== the play lock: one play run per host ==="
exec 8<>"$LOCK"
flock -n 8
printf 'pid=999 what=cycle since=now\n' >"$LOCK"
run_play FAKE_NOPASSWD=1 FEDORA_DESKTOP_PLAY_LOCK_WAIT=1 -- --headless "$PLAY"
check "a run while another holds the lock waits its bound, then exits 75" "75" "$rc"
check "and runs nothing" "0" "$(ran)"
check "and names the holder" "yes" "$(yes_if grep -q 'what=cycle' <<<"$out")"
check "and says it waited" "yes" "$(yes_if grep -q 'waiting up to 1 minute' <<<"$out")"
run_play FAKE_NOPASSWD=1 FEDORA_DESKTOP_PLAY_LOCK_WAIT=1 PATH="$FAKE_HOME/.local/bin:$BIN:/usr/bin:/bin" -- --interactive "$PLAY"
check "the interactive single play is refused the same way" "75" "$rc"

run_play FAKE_NOPASSWD=1 FEDORA_DESKTOP_PLAY_LOCK_FD=8 -- --headless "$PLAY"
check "a holder that delegates its descriptor lets the child run" "0" "$rc"
check "and the lock stays held throughout" "lock: held" "$(from_log -e '^lock:')"
exec 8>&-

run_play FAKE_NOPASSWD=1 FEDORA_DESKTOP_PLAY_LOCK_FD=9 -- --headless "$PLAY"
check "a delegation claim that is not a held lock is an error" "1" "$rc"
check "and runs nothing" "0" "$(ran)"

echo "=== the interactive single play, lock free, is unchanged ==="
run_play FAKE_NOPASSWD=1 PATH="$FAKE_HOME/.local/bin:$BIN:/usr/bin:/bin" -- --interactive "$PLAY"
check "exits 0" "0" "$rc"
check "runs the play bare on NOPASSWD" "0" "$(from_log -c -e '--become-password-file')"
check "prints no unattended banner" "no" "$(yes_if grep -q 'Unattended play preflight' <<<"$out")"
check "holds the lock while it runs" "lock: held" "$(from_log -e '^lock:')"

echo "=== an attended failing play in a batch (RUN_BASH_OFFER_ISSUE=0) ==="
run_play FAKE_NOPASSWD=1 FAKE_PLAY_RC=4 RUN_BASH_OFFER_ISSUE=0 \
    PATH="$FAKE_HOME/.local/bin:$BIN:/usr/bin:/bin" -- --interactive "$PLAY"
check "exits with the play's own status" "4" "$rc"
check "and does not offer to file an issue" "no" "$(yes_if grep -q 'create a GitHub issue' <<<"$out")"

echo "=== RUN_BASH_ANSIBLE_PLAYBOOK: a caller pins the ansible it trusts ==="
SYSTEM_BIN="$SCRATCH/system-bin"
mkdir -p "$SYSTEM_BIN"
cp "$FAKE_HOME/.local/bin/ansible-playbook" "$SYSTEM_BIN/ansible-playbook"
chmod 755 "$SYSTEM_BIN/ansible-playbook"
run_play FAKE_NOPASSWD=1 PATH="$SYSTEM_BIN:$BIN:/usr/bin:/bin" \
    RUN_BASH_ANSIBLE_PLAYBOOK="$SYSTEM_BIN/ansible-playbook" -- --headless "$PLAY"
check "a pinned ansible-playbook that PATH resolves to runs" "0" "$rc"
check "and it is the pinned one, not the pipx one in ~/.local/bin" \
    "binary: $SYSTEM_BIN/ansible-playbook" "$(from_log -e '^binary:')"
run_play FAKE_NOPASSWD=1 RUN_BASH_ANSIBLE_PLAYBOOK="$SYSTEM_BIN/ansible-playbook" -- --headless "$PLAY"
check "a pinned ansible-playbook that PATH does not resolve to is refused" "1" "$rc"
check "and runs nothing" "0" "$(ran)"
check "and says which one it found" "yes" "$(yes_if grep -q 'RUN_BASH_ANSIBLE_PLAYBOOK' <<<"$out")"
run_play FAKE_NOPASSWD=1 PATH="$SYSTEM_BIN:$BIN:/usr/bin:/bin" \
    RUN_BASH_ANSIBLE_PLAYBOOK="system-bin/ansible-playbook" -- --headless "$PLAY"
check "a relative pin is refused" "1" "$rc"
check "and runs nothing" "0" "$(ran)"
run_play FAKE_NOPASSWD=1 PATH="$FAKE_HOME/.local/bin:$BIN:/usr/bin:/bin" \
    RUN_BASH_ANSIBLE_PLAYBOOK="$SYSTEM_BIN/ansible-playbook" -- --interactive "$PLAY"
check "a pin outside an unattended single play is refused, not ignored" "1" "$rc"
check "and runs nothing" "0" "$(ran)"

echo "=== the checkout gate (R78): a single play runs only what the remote holds ==="
run_play FAKE_NOPASSWD=1 -- --headless "$PLAY"
check "level with its upstream: the play runs" "1" "$(ran)"
check "and the gate says so" "yes" "$(yes_if grep -q 'clean and level with origin/F44' <<<"$out")"
[ "$(ran)" = 1 ] || printf '        the run said:\n%s\n' "$out"
INTERACTIVE_PATH="$FAKE_HOME/.local/bin:$BIN:/usr/bin:/bin"
# gated <what> <the cause as the refusal names it>: refused in both modes, run with --force.
gated() {
    run_play FAKE_NOPASSWD=1 -- --headless "$PLAY"
    check "$1: refused" "1" "$rc"
    check "$1: and runs nothing" "0" "$(ran)"
    check "$1: naming the cause" "yes" "$(yes_if grep -qF -- "$2" <<<"$out")"
    check "$1: and the command that runs it anyway" "yes" \
        "$(yes_if grep -qF -- "To run anyway: ./run.bash --force --headless $PLAY" <<<"$out")"
    run_play FAKE_NOPASSWD=1 PATH="$INTERACTIVE_PATH" -- --interactive "$PLAY"
    check "$1: the interactive play is refused too" "1:0" "$rc:$(ran)"
    run_play FAKE_NOPASSWD=1 -- --force --headless "$PLAY"
    check "$1: --force runs it" "0:1" "$rc:$(ran)"
    check "$1: saying what it overrode" "yes" "$(yes_if grep -q -- '--force: running anyway' <<<"$out")"
}
printf 'notes\n' >"$CHECKOUT/notes.txt"
gated "an uncommitted file" "1 uncommitted path(s): notes.txt"
run_play FAKE_NOPASSWD=1 PATH="$SYSTEM_BIN:$BIN:/usr/bin:/bin" \
    RUN_BASH_ANSIBLE_PLAYBOOK="$SYSTEM_BIN/ansible-playbook" -- --headless "$PLAY"
check "the self-update cycle's pinned play is not gated (update.py judged its clone)" "0:1" "$rc:$(ran)"
rm "$CHECKOUT/notes.txt"
g commit -q --allow-empty -m "local only"
gated "a commit no remote holds" "1 commit(s) ahead of origin/F44"
g push -q origin F44
PATH="$BIN:$PATH" git clone -q -b F44 "$UPSTREAM_URL" "$SCRATCH/elsewhere"
git -C "$SCRATCH/elsewhere" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false \
    commit -q --allow-empty -m "pushed from elsewhere"
PATH="$BIN:$PATH" git -C "$SCRATCH/elsewhere" push -q origin F44
gated "behind its upstream" "1 commit(s) behind origin/F44"
g pull -q --ff-only
run_play FAKE_NOPASSWD=1 -- --headless "$PLAY"
check "level again: the play runs" "0:1" "$rc:$(ran)"

echo "=== --optional-only and the install meet the same gate ==="
mkdir -p "$FAKE_HOME/Projects"
ln -s "$CHECKOUT" "$FAKE_HOME/Projects/fedora-desktop"
printf 'notes\n' >"$CHECKOUT/notes.txt"
run_play FAKE_NOPASSWD=1 RUN_BASH_OPTIONAL_PLAYBOOKS=none -- --headless --optional-only
check "--optional-only from a dirty checkout: refused" "1" "$rc"
check "with the command that runs it anyway" "yes" \
    "$(yes_if grep -qF -- 'To run anyway: ./run.bash --force --headless --optional-only' <<<"$out")"
run_play FAKE_NOPASSWD=1 RUN_BASH_OPTIONAL_PLAYBOOKS=none -- --force --headless --optional-only
check "and with --force it runs" "0" "$rc"
check "saying what it overrode" "yes" "$(yes_if grep -q -- '--force: running anyway' <<<"$out")"
rm "$CHECKOUT/notes.txt" "$FAKE_HOME/Projects/fedora-desktop"
# The install's main playbook cannot run here (it provisions the machine), so where the gate
# sits is checked in the text: run.bash's top level, after the last pull of the checkout, before
# the SSH agent that fetch may need is stopped, and before every Ansible step.
first_line() { awk -v re="$1" '$0 ~ re {print NR; found=1; exit} END {if (!found) print 0}' "$REPO_ROOT/run.bash"; }
last_line() { awk -v re="$1" '$0 ~ re {n=NR} END {print n+0}' "$REPO_ROOT/run.bash"; }
gate_at="$(first_line '^checkout_gate ".HOME/Projects/fedora-desktop"')"
pull_at="$(last_line '^fd_checkout .* pull$')"
check "the install's gate is at the top level" "yes" "$(yes_if [ "$gate_at" -gt 0 ])"
check "after the last pull" "yes" "$(yes_if [ "$gate_at" -gt "$pull_at" ])"
for step in '^  hl_ssh_agent_stop$' '^if ! ansible-galaxy install ' '^  ansible-playbook playbooks/playbook-main.yml '; do
    check "before: ${step}" "yes" "$(yes_if [ "$gate_at" -lt "$(first_line "$step")" ])"
done

echo "=== refusals ==="
run_play FAKE_NOPASSWD=1 -- --headless /etc/passwd.yml
check "a path outside the checkout's playbooks/ is refused" "1" "$rc"
check "and runs nothing" "0" "$(ran)"
chmod 777 "$RUNTIME"
run_play FAKE_NOPASSWD=1 -- --headless "$PLAY"
check "an unsafe runtime directory refuses the run" "1" "$rc"
check "and runs nothing" "0" "$(ran)"
chmod 700 "$RUNTIME"

printf '\npassed: %s failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
