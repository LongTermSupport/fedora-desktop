#!/usr/bin/env bash
# Drive `run.bash --changed` end to end (Plan 00141): list the plays whose inputs changed
# since they ran here, ask once, run them in order through the single-play runner, and
# stop at the first failure.
#
# The REAL run.bash and the REAL lock helper run in a throwaway checkout. Which plays
# changed is decided by helpers/play_ledger/changed_plays.py, tested on its own
# (tests/helpers/play_ledger/test_changed_plays.py); here a stand-in prints the marker
# lines a case writes. ansible-playbook, sudo (NOPASSWD) and whoami are stubs, and the
# answer to the confirmation arrives on stdin.
#
# `set -e` is deliberately NOT used: every case must run so the summary shows the whole
# picture, and each result is checked explicitly.

set -uo pipefail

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

for tool in flock python3; do
    if ! command -v "$tool" >/dev/null; then
        echo "FAIL: $tool is required by the code under test and is not installed" >&2
        exit 1
    fi
done

# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
SCRATCH="$(suite_work_make "$REPO_ROOT" changed-plays-test)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"  # git must not read the checkout's own remote and config
cleanup() { rm -rf "$SCRATCH"; }
trap cleanup EXIT

# ── a throwaway checkout: the real run.bash and lock helper, a stand-in for the judge ──
CHECKOUT="$SCRATCH/checkout"
mkdir -p "$CHECKOUT/helpers/play_lock" "$CHECKOUT/helpers/play_ledger" "$CHECKOUT/playbooks/imports"
cp "$REPO_ROOT/run.bash" "$CHECKOUT/run.bash"
cp "$REPO_ROOT/helpers/play_lock/lock.py" "$CHECKOUT/helpers/play_lock/lock.py"
# The checkout gate (R78) is src-go/cmd/checkout-gate, proven by its Go tests; here a stand-in
# for go-tool.bash records how run.bash calls it and refuses when TEST_GATE_RC says so.
mkdir -p "$CHECKOUT/scripts/lib"
cat >"$CHECKOUT/scripts/lib/go-tool.bash" <<'EOF'
run_go_command() {
    { printf 'gate:'; printf ' %s' "$@"; echo; } >>"$TEST_LOG"  # run.bash narrows IFS, so not "$*"
    [ -z "${TEST_GATE_RC:-}" ] || { echo "✗ run.bash refused: stand-in gate" >&2; exit "$TEST_GATE_RC"; }
    exit 0
}
EOF
: >"$CHECKOUT/helpers/__init__.py"
: >"$CHECKOUT/helpers/play_ledger/__init__.py"
cat >"$CHECKOUT/helpers/play_ledger/changed_plays.py" <<'EOF'
import os, sys
with open(os.environ["TEST_LOG"], "a") as log:
    log.write("judge: " + " ".join(sys.argv[1:]) + "\n")
with open(os.environ["TEST_MARKERS"]) as markers:
    sys.stdout.write(markers.read())
if os.environ.get("TEST_JUDGE_ERR"):
    sys.stderr.write(os.environ["TEST_JUDGE_ERR"] + "\n")
sys.exit(int(os.environ.get("TEST_JUDGE_RC", "0")))
EOF
for name in play-a play-b play-c play-d; do
    printf -- '- hosts: localhost\n  tasks: []\n' >"$CHECKOUT/playbooks/imports/$name.yml"
done
A="playbooks/imports/play-a.yml"
B="playbooks/imports/play-b.yml"
C="playbooks/imports/play-c.yml"
D="playbooks/imports/play-d.yml"

RUNTIME="$SCRATCH/runtime"
mkdir -m 700 "$RUNTIME"
LOCK="$RUNTIME/fedora-desktop-plays.lock"
LOG="$SCRATCH/calls.log"
MARKERS="$SCRATCH/markers"
printf 's3cret' >"$SCRATCH/sudo-pw"
chmod 600 "$SCRATCH/sudo-pw"
FAKE_HOME="$SCRATCH/home"
mkdir -p "$FAKE_HOME/.local/bin"

BIN="$SCRATCH/bin"
mkdir -p "$BIN"
# ansible-playbook records each play it is given and whether the play lock was held;
# FAKE_FAIL_PLAY names a play that fails with exit 4.
cat >"$BIN/ansible-playbook" <<'EOF'
#!/usr/bin/env bash
play="$1"
if flock -n "$TEST_LOCK" true; then lock=free; else lock=held; fi
pwfile=none
if [ "${2:-}" = "--become-password-file" ]; then pwfile="$(cat -- "$3")"; fi
printf 'play: %s lock=%s pwfile=%s\n' "${play##*/}" "$lock" "$pwfile" >>"$TEST_LOG"
if [ -n "${FAKE_FAIL_PLAY:-}" ] && [ "${play##*/}" = "$FAKE_FAIL_PLAY" ]; then exit 4; fi
exit 0
EOF
# FAKE_SUDO_PW set: sudo needs that password, and takes it only from SUDO_ASKPASS (-A).
cat >"$BIN/sudo" <<'EOF'
#!/usr/bin/env bash
if [ -n "${FAKE_SUDO_PW:-}" ]; then
    [ "$*" = "-k -n true" ] && { echo "sudo: a password is required" >&2; exit 1; }
    [ "$*" = "-k -A true" ] && [ "$("$SUDO_ASKPASS")" = "$FAKE_SUDO_PW" ] && exit 0
fi
[ -z "${FAKE_SUDO_PW:-}" ] && [ "$*" = "-k -n true" ] && exit 0
echo "fake sudo: unexpected call: $*" >&2
exit 97
EOF
printf '#!/usr/bin/env bash\necho tester\n' >"$BIN/whoami"
# git refuses every call: the --changed path asks git nothing itself (the gate does), so a
# new git call in it shows up here.
cat >"$BIN/git" <<'EOF'
#!/usr/bin/env bash
echo "fake git: unexpected call: $*" >&2
exit 97
EOF
chmod 755 "$BIN/ansible-playbook" "$BIN/sudo" "$BIN/whoami" "$BIN/git"

# run_changed <stdin text> [env assignments...] -- <run.bash args...>
run_changed() {
    local input="$1"
    shift
    local -a assigns=()
    while [ "$1" != "--" ]; do
        assigns+=("$1")
        shift
    done
    shift
    : >"$LOG"
    out="$(printf '%b' "$input" | env -u RUN_BASH_HEADLESS -u FEDORA_DESKTOP_PLAY_LOCK_FD \
        HOME="$FAKE_HOME" PATH="$BIN:/usr/bin:/bin" XDG_RUNTIME_DIR="$RUNTIME" \
        TEST_LOG="$LOG" TEST_LOCK="$LOCK" TEST_MARKERS="$MARKERS" TEST_CHECKOUT="$CHECKOUT" "${assigns[@]}" \
        bash "$CHECKOUT/run.bash" "$@" 2>"${STDERR_TO:-/dev/stdout}")"
    rc=$?
}
# The log's readers: grep's 1 is no such line, and a log that cannot be read is an error line,
# which no check expects, never "nothing ran" (run_changed makes the log before every run).
from_log() {
    local got rc=0
    got="$(grep "$@" -- "$LOG")" || rc=$?
    case "$rc" in
        0 | 1) printf '%s\n' "$got" ;;
        *) echo "error: exit $rc from grep on $LOG" ;;
    esac
}
plays_run() {
    local log
    if ! log="$(cat -- "$LOG")"; then
        echo "error: cannot read $LOG"
        return
    fi
    awk '/^play: / { printf "%s ", $2 }' <<<"$log"
}

echo "=== two changed plays, confirmed ==="
printf 'RUN %s\nRUN %s\n' "$A" "$B" >"$MARKERS"
run_changed 'y\n' -- --changed
check "exits 0" "0" "$rc"
check "asks the judge once, about this checkout" "1" "$(from_log -c -e "^judge: --repo-root $CHECKOUT$")"
check "runs both, in the judge's order" "play-a.yml play-b.yml " "$(plays_run)"
check "each under the play lock" "2" "$(from_log -c -e 'lock=held')"
check "lists them before asking" "yes" "$(yes_if grep -q "$A" <<<"$out")"
check "and says it finished" "yes" "$(yes_if grep -q 'All 2 changed play(s) ran' <<<"$out")"
check "asks the checkout gate once, about this checkout, before the question" "gate: checkout-gate $CHECKOUT --changed" \
    "$(from_log -e '^gate: ')"

echo "=== the checkout gate (R78) ==="
run_changed 'y\n' TEST_GATE_RC=1 -- --changed
check "a refusal is the run's status" "1" "$rc"
check "and runs nothing" "" "$(plays_run)"
check "nor asks to" "no" "$(yes_if grep -q 'Run them now' <<<"$out")"
check "and passes on the gate's words" "yes" "$(yes_if grep -q 'stand-in gate' <<<"$out")"
run_changed 'y\n' -- --changed --force
check "--force reaches the gate, with the words run.bash was given" "gate: checkout-gate --force $CHECKOUT --changed --force" "$(from_log -e '^gate: ')"
check "and the plays run" "play-a.yml play-b.yml " "$(plays_run)"

echo "=== declined ==="
run_changed 'n\n' -- --changed
check "exits 0" "0" "$rc"
check "runs nothing" "" "$(plays_run)"

echo "=== --yes: no question, for an unattended caller such as meta-deploy ==="
run_changed '' -- --changed --yes
check "exits 0 with nothing on stdin" "0" "$rc"
check "runs both" "play-a.yml play-b.yml " "$(plays_run)"
check "asks nothing" "no" "$(yes_if grep -q 'Run them now' <<<"$out")"
run_changed '' -- --yes
check "--yes without --changed: refused" "1" "$rc"
check "and runs nothing" "" "$(plays_run)"
run_changed 'q\n' -- --rerun --yes
check "--yes with --rerun: refused (the pick is the answer)" "1" "$rc"
check "and says why" "yes" "$(yes_if grep -q -- '--yes only answers' <<<"$out")"
printf 'RUN %s\nRUN %s\n' "$A" "$B" >"$MARKERS"
run_changed '' FAKE_FAIL_PLAY=play-a.yml -- --changed --yes
check "a failure under --yes: the play's status" "4" "$rc"
check "with no offer to file a public issue" "no" "$(yes_if grep -q 'create a GitHub issue' <<<"$out")"

echo "=== a failure stops the run ==="
printf 'RUN %s\nRUN %s\nRUN %s\n' "$A" "$B" "$C" >"$MARKERS"
run_changed 'y\nn\n' FAKE_FAIL_PLAY=play-b.yml -- --changed
check "exits with the failed play's status" "4" "$rc"
check "runs up to and including the failure, and no further" "play-a.yml play-b.yml " "$(plays_run)"
check "names the play that failed" "yes" "$(yes_if grep -q 'play-b' <<<"$out")"
check "and the one not run" "yes" "$(yes_if grep -q "Not run: $C" <<<"$out")"

echo "=== nothing changed ==="
: >"$MARKERS"
run_changed '' -- --changed
check "exits 0" "0" "$rc"
check "runs nothing" "" "$(plays_run)"
check "says nothing changed" "yes" "$(yes_if grep -q 'No play has changed since it last ran here' <<<"$out")"
check "with nothing to run, no gate (and no fetch)" "" "$(from_log -e '^gate: ')"

echo "=== plays the judge cannot follow, and plays that are gone ==="
printf 'UNRESOLVED %s %s:12: {{ root_dir }}/vars/x.yml\nGONE %s\nRUN %s\n' "$B" "$B" "$C" "$A" >"$MARKERS"
run_changed 'y\n' -- --changed
check "exits 0" "0" "$rc"
check "runs only the changed play" "play-a.yml " "$(plays_run)"
check "names the play it cannot judge, and the reference" "yes" \
    "$(yes_if grep -q "$B.*vars/x.yml" <<<"$out")"
check "names the play that is gone" "yes" "$(yes_if grep -q "$C" <<<"$out")"
printf 'UNRESOLVED %s %s:12: ref\n' "$B" "$B" >"$MARKERS"
run_changed '' -- --changed
check "with only those, nothing runs and it still names them" " yes" \
    "$(plays_run) $(yes_if grep -q -- "$B" <<<"$out")"

echo "=== plays with no ledger record that show no run here (issue #323) ==="
printf 'UNSEEN %s\nUNSEEN %s\nUNJUDGED %s\nRUN %s\n' "$B" "$C" "$D" "$A" >"$MARKERS"
run_changed 'y\n' -- --changed
check "exits 0" "0" "$rc"
check "runs only the RUN play, neither UNSEEN nor UNJUDGED" "play-a.yml " "$(plays_run)"
check "counts the UNSEEN plays and says no evidence either way (issue #711)" "yes" \
    "$(yes_if grep -q "2 play(s) have no ledger record here and no file they deploy was found here, which is no evidence either way (packages and services are not looked at); they are not run:" <<<"$out")"
check "and names them on one line" "yes" "$(yes_if grep -q "^     play-b.yml play-c.yml$" <<<"$out")"
check "counts the UNJUDGED play and says it cannot be told" "yes" \
    "$(yes_if grep -q "1 play(s) have no ledger record here and deploy no file that can be looked for, so whether they ran here cannot be told and they are not run:" <<<"$out")"
check "and names it" "yes" "$(yes_if grep -q "^     play-d.yml$" <<<"$out")"
run_changed 'y\n' STDERR_TO=/dev/null -- --changed
check "both lists are on stdout, beside the gone and cannot-tell lines" "2" \
    "$(grep -c "have no ledger record here" <<<"$out")"
printf 'UNSEEN %s\nUNJUDGED %s\n' "$B" "$D" >"$MARKERS"
run_changed '' -- --changed
check "with only those, nothing runs and it still names them" " yes yes" \
    "$(plays_run) $(yes_if grep -q "play-b.yml" <<<"$out") $(yes_if grep -q "play-d.yml" <<<"$out")"

echo "=== the judge cannot answer ==="
printf 'RUN %s\n' "$A" >"$MARKERS"
run_changed 'y\n' TEST_JUDGE_RC=2 TEST_JUDGE_ERR="changed-plays: the ledger cannot be read" -- --changed
check "refuses" "1" "$rc"
check "runs nothing, not even what it printed" "" "$(plays_run)"
check "passes on the judge's reason" "yes" "$(yes_if grep -q 'the ledger cannot be read' <<<"$out")"

echo "=== a marker it does not know ==="
printf 'RUN %s\nMAYBE %s\n' "$A" "$B" >"$MARKERS"
run_changed 'y\n' -- --changed
check "refuses" "1" "$rc"
check "and runs nothing" "" "$(plays_run)"

echo "=== flags it does not combine with ==="
printf 'RUN %s\n' "$A" >"$MARKERS"
run_changed 'y\n' -- --changed "$A"
check "with a playbook path: refused" "1" "$rc"
run_changed 'y\n' -- --changed --optional-only
check "with --optional-only: refused" "1" "$rc"
run_changed 'y\n' -- --changed --headless
check "headless without --yes: refused (nobody can answer its question)" "1" "$rc"
check "and names the unattended form" "yes" "$(yes_if grep -q -- '--changed --yes' <<<"$out")"
check "none of those ran anything" "" "$(plays_run)"

# An unattended run of plays on a provisioned box is held to the one-play contract (a sudo
# credential), never the first-install one (identity, GitHub, vault): meta-deploy's case.
echo "=== headless --changed --yes: the unattended-play preflight, not the provisioning one ==="
printf 'RUN %s\nRUN %s\n' "$A" "$B" >"$MARKERS"
run_changed '' -- --changed --yes --headless
check "exits 0" "0" "$rc"
check "runs both" "play-a.yml play-b.yml " "$(plays_run)"
check "through the unattended-play preflight" "yes" "$(yes_if grep -q 'Unattended play preflight OK' <<<"$out")"
check "asking for no provisioning input" "no" "$(yes_if grep -q 'RUN_BASH_USER_EMAIL' <<<"$out")"
run_changed '' RUN_BASH_OFFER_ISSUE=0 -- --changed --yes
check "headless by auto-detect (no TTY, a RUN_BASH_* set): exits 0" "0" "$rc"
check "and runs both" "play-a.yml play-b.yml " "$(plays_run)"
run_changed '' FAKE_SUDO_PW=s3cret RUN_BASH_SUDO_PASSWORD_FILE="$SCRATCH/sudo-pw" -- --changed --yes --headless
check "a sudo password file: exits 0" "0" "$rc"
check "and every play gets it as its become password" "2" "$(from_log -c -e 'pwfile=s3cret$')"
run_changed '' -- --optional-only --headless
check "headless --optional-only: the unattended-play preflight too" "yes" "$(yes_if grep -q 'Unattended play preflight OK' <<<"$out")"
check "asking for no provisioning input" "no" "$(yes_if grep -q 'RUN_BASH_USER_EMAIL' <<<"$out")"
check "and exits 0 with no optional play requested" "0" "$rc"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
