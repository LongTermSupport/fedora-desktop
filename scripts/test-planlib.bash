#!/usr/bin/env bash
# Unit tests for CLAUDE/Plan/_planlib.inc.bash — the plan-script helper library.
#
# No network, no ansible, no sudo password, no host mutation. Every assertion is pure logic, a
# temp-directory fixture, or a structural invariant read from the library's OWN source. The
# tee'd run log IS exercised for real, because a run log that silently truncates is the
# failure mode that matters most.
#
#   scripts/test-planlib.bash
#
# Exits non-zero if any assertion failed; CI-able and safe to run inside the CCY container.
#
# Style note 1: assertions that must observe a global the library sets run the library
# function IN THIS SHELL. Functions that legitimately `exit` (plan_deploy_leg, plan_finish,
# --help) are run in an explicit subshell — otherwise the test process would exit mid-suite
# and report success for everything it never reached.
#
# Style note 2: the banned-idiom needles are ASSEMBLED FROM FRAGMENTS. Written literally,
# this file would contain the very error-hiding patterns it exists to forbid.
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
readonly HERE
REPO_ROOT="$(cd "${HERE}/.." && pwd -P)"
readonly REPO_ROOT
LIB="${REPO_ROOT}/CLAUDE/Plan/_planlib.inc.bash"
readonly LIB

if [[ ! -e "${LIB}" ]]; then
    printf 'FATAL: library not found: %s\n' "${LIB}" >&2
    exit 1
fi

# shellcheck source-path=SCRIPTDIR
# shellcheck source=../CLAUDE/Plan/_planlib.inc.bash
source "${LIB}"
# The members library beside it (plan_lxc_online), tested at the end.
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../CLAUDE/Plan/_members.inc.bash
source "${REPO_ROOT}/CLAUDE/Plan/_members.inc.bash"
# And the image build library (plan_image_build), tested after it.
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../CLAUDE/Plan/_image-build.inc.bash
source "${REPO_ROOT}/CLAUDE/Plan/_image-build.inc.bash"
# And the throwaway git repository library (plan_git_tmp), tested after plan_on_cleanup.
GIT_TMP_INC="${REPO_ROOT}/CLAUDE/Plan/_git-tmp.inc.bash"
readonly GIT_TMP_INC
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../CLAUDE/Plan/_git-tmp.inc.bash
source "${REPO_ROOT}/CLAUDE/Plan/_git-tmp.inc.bash"
# And the kept repository library (plan_git_cache), tested after it.
GIT_CACHE_INC="${REPO_ROOT}/CLAUDE/Plan/_git-cache.inc.bash"
readonly GIT_CACHE_INC
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../CLAUDE/Plan/_git-cache.inc.bash
source "${REPO_ROOT}/CLAUDE/Plan/_git-cache.inc.bash"

LIB_SRC="$(cat "${LIB}")"
readonly LIB_SRC

TMPROOT="$(mktemp -d)"
readonly TMPROOT
trap 'rm -rf "${TMPROOT}"' EXIT
CAPTURE_FILE="${TMPROOT}/capture.txt"
readonly CAPTURE_FILE

FAILED=0
PASSED=0
FAILED_CHECKS=0
pass() { PASSED=$((PASSED + 1)); printf 'PASS: %s\n' "$1"; }
fail() {
    printf 'FAIL: %s\n     expected: %s\n     actual:   %s\n' "$1" "$2" "$3"
    FAILED=1
    FAILED_CHECKS=$((FAILED_CHECKS + 1))
}
# A check we could not run at all. Counted and reported distinctly, because "did not run" is
# not "passed" — carry the third state rather than rounding it up to green.
UNVERIFIED=0
unverified() {
    printf 'UNVERIFIED: %s (%s)\n' "$1" "$2"
    UNVERIFIED=$((UNVERIFIED + 1))
}

assert_eq() {
    local label="$1" want="$2" got="$3"
    if [[ "${want}" == "${got}" ]]; then pass "${label}"; else fail "${label}" "${want}" "${got}"; fi
}
assert_contains() {
    local label="$1" needle="$2" haystack="$3"
    if [[ "${haystack}" == *"${needle}"* ]]; then
        pass "${label}"
    else
        fail "${label}" "text containing '${needle}'" "${haystack}"
    fi
}
assert_not_contains() {
    local label="$1" needle="$2" haystack="$3"
    if [[ "${haystack}" != *"${needle}"* ]]; then
        pass "${label}"
    else
        # Report the OFFENDING LINES, not the whole haystack: dumping a whole file into a
        # failure message buries the one line that matters.
        local hits
        hits="$(printf '%s\n' "${haystack}" | grep -n -F -- "${needle}")"
        fail "${label}" "text WITHOUT '${needle}'" "found at: ${hits}"
    fi
}

# run_capture <cmd...> — run it IN THIS SHELL, combined output in OUT, status in RC.
#
# Output goes through a temp FILE rather than OUT="$(cmd 2>&1)" for two reasons, both learned
# by writing it the wrong way first in the sibling repo:
#   1. Command substitution forks a SUBSHELL, so every global the library sets is discarded
#      on return and assertions on them silently compare empty strings.
#   2. BASH_SUBSHELL is non-zero inside a command substitution, so plan_deploy_leg's misuse
#      guard fires and its `kill -TERM $$` takes down the TEST process partway through.
OUT=""
RC=0
run_capture() {
    "$@" >"${CAPTURE_FILE}" 2>&1
    RC=$?
    OUT="$(cat "${CAPTURE_FILE}")"
}

# make_repo <path> [--no-marker] [--no-git] — build a fake repo fixture.
make_repo() {
    local path="$1" marker=1 gitdir=1 arg
    shift
    for arg in "$@"; do
        case "${arg}" in
            --no-marker) marker=0 ;;
            --no-git) gitdir=0 ;;
            *)
                printf 'FATAL: make_repo got unknown arg %s\n' "${arg}" >&2
                exit 1
                ;;
        esac
    done
    mkdir -p "${path}/CLAUDE/Plan"
    if [[ "${marker}" -eq 1 ]]; then : >"${path}/ansible.cfg"; fi
    if [[ "${gitdir}" -eq 1 ]]; then mkdir -p "${path}/.git"; fi
}

# ── R1: repo-root resolution — the incident this library exists to prevent ────────────────
#
# Plan 00068's triage.bash used `git rev-parse --show-toplevel` (which THIS repo's
# PlanWorkflow.md recommended), and that is CWD-relative. Run by path from a different repo's
# root it resolved to that repo, wrote its report there, and the deployed-vs-checkout probe
# compared against a path that does not exist. These cases pin the replacement behaviour.

make_repo "${TMPROOT}/a/repo"
mkdir -p "${TMPROOT}/a/repo/CLAUDE/Plan/00001-x/deep/deeper"
run_capture _plan_find_repo_root "${TMPROOT}/a/repo/CLAUDE/Plan/00001-x/deep/deeper"
assert_eq "find_repo_root resolves the root from a deep plan subdir" "${TMPROOT}/a/repo" "${OUT}"

# THE case that matters most for THIS repo: it is routinely checked out INSIDE example-team at
# untracked/repos/fedora-desktop, and BOTH repos have an ansible.cfg at their root. An
# unbounded walk from a plan script here finds the OUTER repo's marker and appears to work.
make_repo "${TMPROOT}/b/outer"
make_repo "${TMPROOT}/b/outer/untracked/repos/fedora-desktop" --no-marker
mkdir -p "${TMPROOT}/b/outer/untracked/repos/fedora-desktop/CLAUDE/Plan/00066-y"
run_capture _plan_find_repo_root "${TMPROOT}/b/outer/untracked/repos/fedora-desktop/CLAUDE/Plan/00066-y"
assert_eq "a nested checkout with no marker FAILS rather than escaping to the outer repo" "1" "${RC}"
assert_not_contains "the outer repo path is never returned" "${TMPROOT}/b/outer" "${OUT}"

# Same nesting, inner repo has its own marker (the real-world shape): it must win.
make_repo "${TMPROOT}/c/outer"
make_repo "${TMPROOT}/c/outer/untracked/repos/fedora-desktop"
mkdir -p "${TMPROOT}/c/outer/untracked/repos/fedora-desktop/CLAUDE/Plan/00066-y"
run_capture _plan_find_repo_root "${TMPROOT}/c/outer/untracked/repos/fedora-desktop/CLAUDE/Plan/00066-y"
assert_eq "the nested checkout WITH a marker resolves to itself, not the outer repo" \
    "${TMPROOT}/c/outer/untracked/repos/fedora-desktop" "${OUT}"

# A worktree's `.git` is a FILE, not a directory. The bound uses -e so both shapes stop the
# walk; a `-d` test would leak out of a worktree.
make_repo "${TMPROOT}/d/wt" --no-marker --no-git
: >"${TMPROOT}/d/wt/.git"
mkdir -p "${TMPROOT}/d/wt/CLAUDE/Plan/00001-z"
: >"${TMPROOT}/d/ansible.cfg"
run_capture _plan_find_repo_root "${TMPROOT}/d/wt/CLAUDE/Plan/00001-z"
assert_eq "a worktree .git FILE bounds the walk (not just a .git dir)" "1" "${RC}"

mkdir -p "${TMPROOT}/e/nothing/here"
run_capture _plan_find_repo_root "${TMPROOT}/e/nothing/here"
assert_eq "no marker and no repo boundary anywhere above => failure" "1" "${RC}"

# ── plan_init ────────────────────────────────────────────────────────────────────────────

make_repo "${TMPROOT}/f/repo"
mkdir -p "${TMPROOT}/f/repo/CLAUDE/Plan/00007-init"
FAKE_SCRIPT="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/deploy.bash"
: >"${FAKE_SCRIPT}"

run_capture plan_init "${FAKE_SCRIPT}"
assert_eq "plan_init succeeds inside a well-formed repo" "0" "${RC}"
assert_eq "plan_init exports PLAN_REPO_ROOT" "${TMPROOT}/f/repo" "${PLAN_REPO_ROOT}"
assert_eq "plan_init exports PLAN_SCRIPT_DIR (the plan folder, not the cwd)" \
    "${TMPROOT}/f/repo/CLAUDE/Plan/00007-init" "${PLAN_SCRIPT_DIR}"

# plan_init must be immune to the caller's cwd — that is the entire point.
run_capture bash -c "cd / && source '${LIB}' && plan_init '${FAKE_SCRIPT}' && printf '%s' \"\${PLAN_REPO_ROOT}\""
assert_eq "plan_init resolves the same root when invoked from an unrelated cwd" \
    "${TMPROOT}/f/repo" "${OUT}"

run_capture plan_init "${TMPROOT}/e/nothing/here/x.bash"
assert_eq "plan_init fails when the marker walk finds nothing" "1" "${RC}"
assert_contains "plan_init failure names the marker it looked for" "ansible.cfg" "${OUT}"
assert_contains "plan_init failure explains the deliberate boundary bound" "ON PURPOSE" "${OUT}"

# ── the container guard (new here; not in the donor) ──────────────────────────────────────
#
# Both branches are exercised. A guard that has only ever been tested one way is a guard
# nobody has actually verified — and this one exists precisely because a nested podman probe
# returned a confident wrong answer.

run_capture _plan_in_container "${TMPROOT}/definitely-absent-marker"
assert_eq "in_container returns 1 when no marker exists" "1" "${RC}"

MARKER="${TMPROOT}/fake-containerenv"
: >"${MARKER}"
run_capture _plan_in_container "${TMPROOT}/definitely-absent-marker" "${MARKER}"
assert_eq "in_container returns 0 when any marker exists" "0" "${RC}"
assert_eq "in_container echoes the marker it found" "${MARKER}" "${OUT}"

PLAN_CONTAINER_MARKERS=("${MARKER}")
run_capture plan_require_host "this probes the host container engine"
assert_eq "require_host REFUSES when a container marker is present" "1" "${RC}"
assert_contains "the refusal names the marker found" "${MARKER}" "${OUT}"
assert_contains "the refusal says a result here would be a wrong answer, not a missing one" \
    "confident wrong answer" "${OUT}"
assert_contains "the refusal tells the operator what to do instead" "on the HOST" "${OUT}"

PLAN_CONTAINER_MARKERS=("${TMPROOT}/definitely-absent-marker")
run_capture plan_require_host "this probes the host container engine"
assert_eq "require_host PASSES when no container marker is present" "0" "${RC}"
assert_contains "the pass is announced, never silent" "running on the host" "${OUT}"

# The real markers: this suite is expected to run inside the CCY container, so assert the
# guard actually fires there. If it does not, we are on the host and the check is reported as
# unverified rather than quietly passing.
PLAN_CONTAINER_MARKERS=(/run/.containerenv /.dockerenv)
if _plan_in_container "${PLAN_CONTAINER_MARKERS[@]}" >/dev/null; then
    run_capture plan_require_host "probe host state"
    assert_eq "with the REAL markers, require_host refuses inside this container" "1" "${RC}"
else
    unverified "require_host against the real container markers" \
        "this run is on the host, so there is no container to detect"
fi

# ── the mirror guard: plan_require_container ──────────────────────────────────────────────
#
# Both branches again, for the same reason. This one refuses on the HOST, so its refusing
# branch is the one a container-run suite would never reach by accident.

PLAN_CONTAINER_MARKERS=("${TMPROOT}/definitely-absent-marker")
run_capture plan_require_container "this probes what the entrypoint installed"
assert_eq "require_container REFUSES when no container marker is present" "1" "${RC}"
assert_contains "the refusal says a result here would be a wrong answer, not a missing one" \
    "confident wrong answer" "${OUT}"
assert_contains "the refusal tells the operator what to do instead" "INSIDE the CCY container" \
    "${OUT}"

PLAN_CONTAINER_MARKERS=("${MARKER}")
run_capture plan_require_container "this probes what the entrypoint installed"
assert_eq "require_container PASSES when a container marker is present" "0" "${RC}"
assert_contains "the pass names the marker found, never silent" "${MARKER}" "${OUT}"

# The two guards must disagree on every input, or one of them is wrong. Assert the
# opposition directly rather than trusting two independent reads of the same predicate.
PLAN_CONTAINER_MARKERS=("${MARKER}")
run_capture plan_require_host "probe host state"
HOST_RC_IN_CONTAINER="${RC}"
run_capture plan_require_container "probe container state"
assert_eq "with a marker present, require_host and require_container disagree" \
    "1 0" "${HOST_RC_IN_CONTAINER} ${RC}"

PLAN_CONTAINER_MARKERS=("${TMPROOT}/definitely-absent-marker")
run_capture plan_require_host "probe host state"
HOST_RC_ON_HOST="${RC}"
run_capture plan_require_container "probe container state"
assert_eq "with no marker present, require_host and require_container disagree" \
    "0 1" "${HOST_RC_ON_HOST} ${RC}"

# ── pure helpers ─────────────────────────────────────────────────────────────────────────

assert_eq "strip_cr removes a single trailing CR" "yes" "$(_plan_strip_cr $'yes\r')"
assert_eq "strip_cr is a no-op without a CR" "yes" "$(_plan_strip_cr 'yes')"
assert_eq "strip_cr leaves an interior CR alone" $'a\rb' "$(_plan_strip_cr $'a\rb')"

if _plan_mode_allows_leg deploy deploy && _plan_mode_allows_leg gather gather &&
    ! _plan_mode_allows_leg deploy gather && ! _plan_mode_allows_leg gather deploy; then
    pass "mode state machine pairs deploy<->deploy_leg and gather<->gather_leg only"
else
    fail "mode state machine" "deploy/deploy + gather/gather only" "mismatched pairing accepted"
fi

# ── plan_mode ────────────────────────────────────────────────────────────────────────────

run_capture plan_mode deploy
assert_eq "plan_mode accepts deploy" "0" "${RC}"
run_capture plan_mode gather
assert_eq "plan_mode accepts gather" "0" "${RC}"
run_capture plan_mode bogus
assert_eq "plan_mode rejects an unknown mode" "1" "${RC}"
assert_contains "plan_mode rejection names the legal values" "deploy" "${OUT}"

# ── sudo priming order (the localhost analogue of loading an ssh key) ─────────────────────

PLAN_LOG_STARTED=1
run_capture plan_prime_sudo
assert_eq "prime_sudo is refused after start_log" "1" "${RC}"
assert_contains "the refusal explains the ordering requirement" "plan_start_log" "${OUT}"
assert_contains "the refusal says why the ordering matters" "flooded and garbled" "${OUT}"
PLAN_LOG_STARTED=0

# A NOPASSWD host answers `sudo -n -v` with "a password is required" — `-v` extends a
# TIMESTAMP, and sudo declines to create one when no password was ever needed. Probing only
# `-v` therefore concludes "needs a password" on a host that needs none, then demands a
# terminal for a prompt that will never appear, and kills every non-interactive deploy.
# Measured on a `(ALL) NOPASSWD: ALL` host: `sudo -n -v` rc=1, `sudo -n true` rc=0.
#
# Both stubs are real executables rather than function overrides, so these cases exercise the
# same command-execution path the library uses against the real sudo.
SUDO_STUB_DIR="${TMPROOT}/sudo-stubs"
mkdir -p "${SUDO_STUB_DIR}"

cat >"${SUDO_STUB_DIR}/nopasswd" <<'STUB'
#!/usr/bin/env bash
# `-n true` succeeds (NOPASSWD), `-n -v` cannot mint a timestamp.
[[ "$1" == "-n" && "$2" == "true" ]] && exit 0
printf 'sudo: a password is required\n' >&2
exit 1
STUB
chmod +x "${SUDO_STUB_DIR}/nopasswd"

cat >"${SUDO_STUB_DIR}/needs-password" <<'STUB'
#!/usr/bin/env bash
printf 'sudo: a password is required\n' >&2
exit 1
STUB
chmod +x "${SUDO_STUB_DIR}/needs-password"

PLAN_SUDO_CMD=("${SUDO_STUB_DIR}/nopasswd")
PLAN_MODE="deploy"
PLAN_SUDO_PRIMED=0
run_capture plan_prime_sudo
assert_eq "prime_sudo succeeds on a NOPASSWD host with no terminal" "0" "${RC}"
assert_contains "it says why it did not prompt" "no password" "${OUT}"
assert_eq "and records that sudo is usable" "1" "${PLAN_SUDO_PRIMED}"

# The genuine no-terminal failure must still be fatal in deploy mode: sudo wants a password
# AND cannot be run without one, so there is nothing to fall back on.
PLAN_SUDO_CMD=("${SUDO_STUB_DIR}/needs-password")
PLAN_SUDO_PRIMED=0
run_capture plan_prime_sudo
assert_eq "prime_sudo still fails when sudo really does need a password and there is no tty" "1" "${RC}"
assert_contains "the fatal message keeps its remedy" "sudo -v" "${OUT}"

PLAN_MODE="gather"
PLAN_SUDO_PRIMED=0
run_capture plan_prime_sudo
assert_eq "the same case only warns in gather mode" "0" "${RC}"
assert_contains "and the warning is recorded, not swallowed" "WARN" "${OUT}"

PLAN_SUDO_CMD=(sudo)
PLAN_MODE="deploy"
PLAN_SUDO_PRIMED=0

# ── there is no change gate, and that is asserted ────────────────────────────────────────
#
# The library once made every deploy stop and wait for the operator to type
# "change-this-machine". It was removed: running deploy.bash is itself the consent, and a
# prompt arriving minutes into an unattended batch reads as a hang rather than a question.
# Asserted rather than merely deleted, so a future reintroduction fails here instead of
# quietly returning the pause to every deploy in the tree.
PLAN_MODE="deploy"
run_capture declare -F plan_gate_change
assert_eq "plan_gate_change does not exist (see PlanScriptStandards.md R8)" "1" "${RC}"
run_capture declare -F _plan_assert_change_allowed
assert_eq "its enforcement backstop does not exist either" "1" "${RC}"

# ── ansible guards (no ansible is invoked; the refusals happen first) ─────────────────────

run_capture plan_init "${FAKE_SCRIPT}"
assert_eq "re-init for the ansible guard tests" "0" "${RC}"

PLAN_MODE="gather"
run_capture plan_ansible_playbook "${TMPROOT}/no-such-play.yml"
assert_eq "a missing playbook is refused before ansible is invoked" "1" "${RC}"
assert_contains "the missing-playbook error names the path" "no-such-play.yml" "${OUT}"

# A relative playbook path is relative to the REPO ROOT, whatever the cwd. Plan 00092's
# deploy.bash passed playbooks/imports/play-claude-yolo.yml; run as ./deploy.bash from the
# plan folder, the existence check looked in the plan folder and refused a play that was
# there all along. A stub ansible-playbook on PATH proves the call reaches ansible from the
# repo root with the path intact.
mkdir -p "${TMPROOT}/f/repo/playbooks/imports" "${TMPROOT}/stub-bin"
: >"${TMPROOT}/f/repo/playbooks/imports/relative-play.yml"
cat >"${TMPROOT}/stub-bin/ansible-playbook" <<'EOF'
#!/usr/bin/env bash
printf 'STUB-ANSIBLE cwd=%s argv=%s\n' "${PWD}" "$*"
EOF
chmod 755 "${TMPROOT}/stub-bin/ansible-playbook"
ORIG_PATH="${PATH}"
PATH="${TMPROOT}/stub-bin:${PATH}"
cd "${TMPROOT}/f/repo/CLAUDE/Plan/00007-init" || {
    printf 'FATAL: could not enter the plan-folder fixture\n' >&2
    exit 1
}
run_capture plan_ansible_playbook playbooks/imports/relative-play.yml
assert_eq "a repo-relative playbook is found when the cwd is the plan folder" "0" "${RC}"
assert_contains "the play runs from the repo root, not the plan folder" \
    "cwd=${TMPROOT}/f/repo argv=" "${OUT}"
assert_contains "the play path reaches ansible unchanged" \
    "argv=playbooks/imports/relative-play.yml" "${OUT}"
run_capture plan_ansible_playbook playbooks/imports/absent-play.yml
assert_eq "a repo-relative playbook that is absent is still refused" "1" "${RC}"
assert_contains "the refusal names where it looked, the repo root" \
    "${TMPROOT}/f/repo/playbooks/imports/absent-play.yml" "${OUT}"
cd "${REPO_ROOT}" || {
    printf 'FATAL: could not return to the repo root\n' >&2
    exit 1
}
PATH="${ORIG_PATH}"

# A deploy-mode ansible run needs no gate to have passed first — there is no gate. What
# still has to hold is that the play exists and the mode was declared.
PLAY="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/play.yml"
: >"${PLAY}"
PLAN_MODE="deploy"
run_capture plan_ansible_playbook "${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/absent.yml"
assert_eq "a play that does not exist is refused" "1" "${RC}"
assert_contains "the refusal names the missing playbook" "not found" "${OUT}"
PLAN_MODE=""

# ── legs ─────────────────────────────────────────────────────────────────────────────────

PLAN_MODE="gather"
PLAN_FAILED_LEGS=""
run_capture plan_gather_leg "ok-leg" true
assert_eq "a passing gather leg returns 0" "0" "${RC}"
assert_eq "a passing gather leg records no failure" "" "${PLAN_FAILED_LEGS}"

run_capture plan_gather_leg "bad-leg" false
assert_eq "a failing gather leg CONTINUES (returns 0)" "0" "${RC}"
assert_eq "a failing gather leg is recorded by name" "bad-leg" "${PLAN_FAILED_LEGS}"
run_capture plan_gather_leg "worse-leg" false
assert_eq "multiple failing gather legs accumulate" "bad-leg worse-leg" "${PLAN_FAILED_LEGS}"

run_capture plan_deploy_leg "wrong-mode" true
assert_eq "deploy_leg is refused in gather mode" "1" "${RC}"
PLAN_MODE="deploy"
run_capture plan_gather_leg "wrong-mode" true
assert_eq "gather_leg is refused in deploy mode" "1" "${RC}"

OUT="$(bash -c "
    set -euo pipefail
    source '${LIB}'
    PLAN_MODE=deploy
    plan_deploy_leg 'canary' false
    printf 'REACHED-NEXT-LEG'
" 2>&1)"
RC=$?
assert_eq "a failed deploy leg exits non-zero" "1" "${RC}"
assert_not_contains "a failed deploy leg never reaches the next leg" "REACHED-NEXT-LEG" "${OUT}"
assert_contains "a failed deploy leg says it is aborting" "ABORT" "${OUT}"

# A leg whose MIDDLE command fails. Run as a condition (`if ! "$@"`), bash ignores `set -e`
# inside the whole leg, so the leg went on and its last command decided the result: the run
# reported success after a failed step. Both runners must stop the leg at the first failure.
MID_LEG_FN='mid_leg() { printf "FIRST-STEP\n"; false; printf "AFTER-FAILED-STEP\n"; }'
OUT="$(bash -c "
    set -euo pipefail
    source '${LIB}'
    PLAN_MODE=deploy
    ${MID_LEG_FN}
    plan_deploy_leg 'mid-leg' mid_leg
    printf 'REACHED-NEXT-LEG'
" 2>&1)"
RC=$?
assert_contains "a deploy leg runs up to its failing step" "FIRST-STEP" "${OUT}"
assert_not_contains "a deploy leg stops at a failing MIDDLE command" "AFTER-FAILED-STEP" "${OUT}"
assert_not_contains "a deploy leg failing mid-leg never reaches the next leg" "REACHED-NEXT-LEG" "${OUT}"
assert_contains "a deploy leg failing mid-leg names the leg it aborts in" 'leg "mid-leg" failed' "${OUT}"
if [[ "${RC}" -ne 0 ]]; then
    pass "a deploy leg failing mid-leg exits non-zero"
else
    fail "a deploy leg failing mid-leg exits non-zero" "non-zero" "${RC}"
fi

# A deploy leg keeps running in the caller's shell, so a leg can hand a value to the next.
OUT="$(bash -c "
    set -euo pipefail
    source '${LIB}'
    PLAN_MODE=deploy
    set_value() { HANDED_ON=from-leg-one; }
    plan_deploy_leg 'sets' set_value
    printf 'VALUE=%s\n' \"\${HANDED_ON}\"
" 2>&1)"
assert_contains "a deploy leg's variables reach the legs after it" "VALUE=from-leg-one" "${OUT}"

# Without the caller's errexit the runner cannot stop a leg mid-way, so it refuses.
OUT="$(bash -c "
    source '${LIB}'
    PLAN_MODE=deploy
    plan_deploy_leg 'no-errexit' true
    printf 'LEG-STATUS=%s\n' \"\$?\"
" 2>&1)"
assert_contains "a deploy leg without the caller's set -e is refused" "LEG-STATUS=1" "${OUT}"
assert_contains "the refusal names set -e" "set -e" "${OUT}"

OUT="$(bash -c "
    set -euo pipefail
    source '${LIB}'
    PLAN_MODE=gather
    PLAN_FAILED_LEGS=''
    ${MID_LEG_FN}
    set_flag() { GATHER_FLAG=set-by-leg; }
    checked_leg() { printf 'FIRST-STEP\n'; false || return 1; printf 'AFTER-FAILED-STEP\n'; }
    plan_gather_leg 'sets' set_flag
    plan_gather_leg 'checked' checked_leg
    printf 'REACHED-NEXT-LEG FLAG=%s FAILED=%s\n' \"\${GATHER_FLAG}\" \"\${PLAN_FAILED_LEGS}\"
" 2>&1)"
RC=$?
# The gather contract (the leg runs as a condition, in this shell, so later legs see what it
# set): `set -e` is ignored in it, so a step fails the leg only through its own `|| return 1`.
assert_contains "a gather leg's variables reach the legs after it, and a checked step fails its leg" \
    "REACHED-NEXT-LEG FLAG=set-by-leg FAILED=checked" "${OUT}"
assert_not_contains "a gather leg stops at a step checked with || return 1" "AFTER-FAILED-STEP" "${OUT}"
assert_eq "a failed gather leg does not end the run" "0" "${RC}"

OUT="$(bash -c "
    set -euo pipefail
    source '${LIB}'
    ${MID_LEG_FN}
    later_cleanup() { printf 'LATER-CLEANUP\n'; }
    plan_on_cleanup mid_leg
    plan_on_cleanup later_cleanup
    _plan_run_cleanups
" 2>&1)"
assert_not_contains "a cleanup stops at a failing MIDDLE command" "AFTER-FAILED-STEP" "${OUT}"
assert_contains "a cleanup failing mid-way is named" "cleanup mid_leg exited non-zero" "${OUT}"
assert_contains "a cleanup after one failing mid-way still runs" "LATER-CLEANUP" "${OUT}"

# The subshell guard: inside $(...) the abort would kill only the subshell and control would
# flow on to the NEXT leg. Misuse must take the whole run down.
OUT="$(bash -c "
    source '${LIB}'
    PLAN_MODE=deploy
    captured=\$(plan_deploy_leg 'in-substitution' true)
    printf 'REACHED-NEXT-LEG %s' \"\${captured}\"
" 2>&1)"
RC=$?
assert_not_contains "deploy_leg inside a command substitution does not let the run continue" \
    "REACHED-NEXT-LEG" "${OUT}"
assert_contains "the subshell abort names BASH_SUBSHELL so the cause is obvious" \
    "BASH_SUBSHELL" "${OUT}"
if [[ "${RC}" -ne 0 ]]; then
    pass "deploy_leg misused in a subshell exits non-zero"
else
    fail "deploy_leg misused in a subshell exits non-zero" "non-zero" "${RC}"
fi

PLAN_MODE=""
PLAN_FAILED_LEGS=""

# ── plan_finish ──────────────────────────────────────────────────────────────────────────

OUT="$(bash -c "source '${LIB}'; PLAN_FAILED_LEGS=''; plan_finish" 2>&1)"
RC=$?
assert_eq "plan_finish exits 0 when every leg passed" "0" "${RC}"
assert_contains "plan_finish says all legs were OK" "all legs OK" "${OUT}"

OUT="$(bash -c "source '${LIB}'; PLAN_FAILED_LEGS='a b'; plan_finish" 2>&1)"
RC=$?
assert_eq "plan_finish exits non-zero when a leg failed" "1" "${RC}"
assert_contains "plan_finish names the failed legs" "a b" "${OUT}"

# ── plan_parse_common_flags ──────────────────────────────────────────────────────────────

PLAN_CHECK=0
PLAN_ASSUME_YES=0
PLAN_CHECK_ARGS=()
plan_parse_common_flags --check -y --only-this extra
assert_eq "--check sets PLAN_CHECK" "1" "${PLAN_CHECK}"
assert_eq "--check populates the ansible --check argv" "--check" "${PLAN_CHECK_ARGS[*]}"
assert_eq "-y sets PLAN_ASSUME_YES" "1" "${PLAN_ASSUME_YES}"
assert_eq "unknown args are left for the plan script" "--only-this extra" "${PLAN_REMAINING_ARGS[*]}"

PLAN_CHECK=0
PLAN_ASSUME_YES=0
PLAN_CHECK_ARGS=()
plan_parse_common_flags
assert_eq "no args leaves an empty remainder" "0" "${#PLAN_REMAINING_ARGS[@]}"

OUT="$(bash -c "source '${LIB}'; PLAN_USAGE='USAGE-SENTINEL'; plan_parse_common_flags --help" 2>&1)"
RC=$?
assert_eq "--help exits 0" "0" "${RC}"
assert_contains "--help prints PLAN_USAGE" "USAGE-SENTINEL" "${OUT}"

# ── plan_confirm without a tty ───────────────────────────────────────────────────────────

PLAN_ASSUME_YES=1
run_capture plan_confirm "auto path"
assert_eq "plan_confirm returns 0 under PLAN_ASSUME_YES with no tty" "0" "${RC}"
assert_contains "the auto-confirm is announced, never silent" "auto-confirmed" "${OUT}"
PLAN_ASSUME_YES=0

if [[ -n "$(command -v setsid)" ]]; then
    OUT="$(setsid bash -c "source '${LIB}'; plan_confirm 'needs a tty'" </dev/null 2>&1)"
    RC=$?
    assert_eq "plan_confirm with no controlling terminal fails (never hangs)" "1" "${RC}"
    assert_contains "the no-tty failure names the -y escape hatch" "--yes" "${OUT}"
    assert_not_contains "the no-tty failure is not a raw bash error" "unbound variable" "${OUT}"
else
    unverified "plan_confirm no-tty path" "setsid not available in this environment"
fi

# ── the tee'd run log, end to end ────────────────────────────────────────────────────────
#
# A run log that loses its final buffered chunk is worse than no log: the missing lines are
# exactly the ones written as the run died.

LOGTEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/logtest.bash"
cat >"${LOGTEST}" <<LOGTEST_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
plan_start_log auto
printf 'FIRST-LINE\n'
i=0
while [ "\${i}" -lt 400 ]; do
    printf 'filler line %s\n' "\${i}"
    i=\$((i + 1))
done
printf '\033[31mCOLOURED-LINE\033[0m\n'
printf 'LAST-LINE-BEFORE-EXIT\n'
LOGTEST_EOF
chmod +x "${LOGTEST}"

run_capture bash "${LOGTEST}"
assert_eq "a script using plan_start_log exits 0" "0" "${RC}"
assert_contains "the run log path is announced to the operator" "untracked/plan-runs/" "${OUT}"
# The location IS the control: untracked/ is excluded wholesale and self-excluding, so a
# log that lands there cannot reach an index by accident. A log beside the plan's tracked
# files relied on a `*-runs/` glob still matching the directory's name.
assert_contains "the run log lands under untracked/, not beside the plan's tracked files" \
    "/untracked/plan-runs/00007-init/logtest/" "${OUT}"
assert_contains "the operator is told the log is unscrubbed" "UNSCRUBBED" "${OUT}"
# Named for the plan and the script, so two plans' logs cannot collide under one tree.
LOGFILE="$(find "${TMPROOT}/f/repo/untracked/plan-runs/00007-init/logtest" -name 'logtest.log' -type f)"
if [[ -z "${LOGFILE}" ]]; then
    fail "start_log writes a log file under untracked/plan-runs/<plan>/<script>/<timestamp>/" \
        "a logtest.log" "none found"
else
    pass "start_log writes a log file under untracked/plan-runs/<plan>/<script>/<timestamp>/"
    LOGBODY="$(cat "${LOGFILE}")"
    assert_contains "the log captures the first line" "FIRST-LINE" "${LOGBODY}"
    assert_contains "the log captures the LAST line (deterministic tee drain)" \
        "LAST-LINE-BEFORE-EXIT" "${LOGBODY}"
    assert_contains "the log captures all 400 filler lines" "filler line 399" "${LOGBODY}"
    assert_contains "the log keeps the coloured line's text" "COLOURED-LINE" "${LOGBODY}"
    assert_not_contains "the log strips ANSI escapes (logs stay monochrome)" \
        $'\033[' "${LOGBODY}"
    if [[ -n "$(find "$(dirname "${LOGFILE}")" -name '*.fifo*')" ]]; then
        fail "start_log leaves no stray fifo in the run dir" "no .fifo" "a .fifo remains"
    else
        pass "start_log leaves no stray fifo in the run dir"
    fi
fi

# No secret scrubber exists in this repo, so start_log must SAY the log is unscrubbed. A
# silent omission of the donor's scrub step would ship its shape without its safety.
assert_contains "the operator is told the run log is UNSCRUBBED and gitignored" "UNSCRUBBED" "${OUT}"

# A Ctrl-C'd run must still flush the log.
INTTEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/inttest.bash"
cat >"${INTTEST}" <<INTTEST_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
plan_start_log auto
printf 'BEFORE-SIGNAL\n'
kill -INT \$\$
printf 'AFTER-SIGNAL-SHOULD-NOT-APPEAR\n'
INTTEST_EOF
chmod +x "${INTTEST}"

run_capture bash "${INTTEST}"
if [[ "${RC}" -eq 0 ]]; then
    fail "an interrupted run exits non-zero" "non-zero" "${RC}"
else
    pass "an interrupted run exits non-zero"
fi
INTLOG="$(find "${TMPROOT}/f/repo/untracked/plan-runs/00007-init/inttest" -name 'inttest.log' -type f)"
if [[ -z "${INTLOG}" ]]; then
    fail "an interrupted run still leaves a log" "inttest.log" "none found"
else
    INTBODY="$(cat "${INTLOG}")"
    assert_contains "an interrupted run's log is still flushed to disk" "BEFORE-SIGNAL" "${INTBODY}"
    assert_not_contains "an interrupted run stops where it was interrupted" \
        "AFTER-SIGNAL-SHOULD-NOT-APPEAR" "${INTBODY}"
fi

# Console output captured to a FILE must match the run log (issue #704). The console branch
# once reopened the operator's stdout through its /dev/fd path: for a regular file that is a
# second open with its own offset and O_TRUNC, so the line printed before the log opened was
# wiped and the closing banner, written through the original descriptor, overwrote the start
# of the run's output. A pipe or a terminal has no offset, which is why only a file showed it.
FILETEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/filetest.bash"
cat >"${FILETEST}" <<FILETEST_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode deploy
PLAN_CONTAINER_MARKERS=("${TMPROOT}/no-such-container-marker")
plan_require_host "the fixture reads nothing"
plan_start_log auto
for build in one two three; do
    printf '    kept build %s\n' "\${build}"
done
printf 'a diagnostic on stderr\n' >&2
plan_finish
FILETEST_EOF
chmod +x "${FILETEST}"

FILECAP="${TMPROOT}/filetest-console.txt"
bash "${FILETEST}" >"${FILECAP}" 2>&1
FILERC=$?
assert_eq "a logged script whose console is a file exits 0" "0" "${FILERC}"
FILECONSOLE="$(cat "${FILECAP}")"
FILELOG="$(find "${TMPROOT}/f/repo/untracked/plan-runs/00007-init/filetest" -name 'filetest.log' -type f)"
if [[ -z "${FILELOG}" ]]; then
    fail "the file-console run leaves a log" "filetest.log" "none found"
else
    FILELOGBODY="$(cat "${FILELOG}")"
    assert_contains "the console file holds the line printed before the log opened" \
        "==> host check: no container marker found" "${FILECONSOLE}"
    assert_contains "the console file holds the whole run log, in order and uncut" \
        "${FILELOGBODY}" "${FILECONSOLE}"
    assert_contains "the console file ends with the closing banner" \
        "is dormant), so this log is unscrubbed" "${FILECONSOLE}"
fi

# The log writer waits on its stripper, a process substitution: bash 5.1 or later. An older
# bash is refused by name before any fifo is made, never left to hang or lose the log's tail.
BASHOK=""
for version in 5.1 5.2 6.0; do
    if ! _plan_bash_waits_procsub "${version%.*}" "${version#*.}"; then BASHOK="${BASHOK} refused ${version};"; fi
done
for version in 5.0 4.4 3.2; do
    if _plan_bash_waits_procsub "${version%.*}" "${version#*.}"; then BASHOK="${BASHOK} accepted ${version};"; fi
done
if ! _plan_bash_waits_procsub "${BASH_VERSINFO[0]}" "${BASH_VERSINFO[1]}"; then
    BASHOK="${BASHOK} refused this bash ${BASH_VERSION};"
fi
assert_eq "bash 5.1 and later are accepted for the log writer, 5.0 and earlier refused" "" "${BASHOK}"

# The check forced to say "too old": plan_start_log refuses, names bash 5.1, and makes no fifo.
OLDBASHTEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/oldbash.bash"
cat >"${OLDBASHTEST}" <<OLDBASH_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
_plan_bash_waits_procsub() { return 1; }
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
plan_start_log "\$1"
printf 'OLDBASH-REACHED\n'
OLDBASH_EOF
OLDBASHRC=0
OLDBASHOUT="$(timeout 20 bash "${OLDBASHTEST}" "${TMPROOT}/oldbash.log" 2>&1)" || OLDBASHRC=$?
assert_eq "plan_start_log under a bash too old for its writer exits non-zero" "1" "$((OLDBASHRC != 0))"
assert_contains "plan_start_log names the bash it needs" "bash 5.1 or later" "${OLDBASHOUT}"
assert_not_contains "plan_start_log stops before the script goes on" "OLDBASH-REACHED" "${OLDBASHOUT}"

# The log writer's opens must not race the unlink of the fifos (issue #704). The fifos were
# once removed by the parent as soon as its own write-open returned, while tee (and awk) still
# had to open the second fifo BY NAME: when that open lost the race it failed with ENOENT, tee
# exited, and the run lost both its log and its console. STRESSTEST runs one logged script;
# a run is complete only when its log holds every line through the last.
STRESSTEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/stresstest.bash"
cat >"${STRESSTEST}" <<STRESSTEST_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
plan_start_log "\$1"
i=0
while [ "\${i}" -lt 50 ]; do
    printf 'stress line %s\n' "\${i}"
    i=\$((i + 1))
done
printf 'STRESS-LAST-LINE\n'
STRESSTEST_EOF
chmod +x "${STRESSTEST}"

# stress_run <dir> [PATH] — one logged run into <dir>; prints why it was incomplete, if it was.
stress_run() {
    local dir="$1" path="${2:-${PATH}}" rc=0 body=""
    mkdir -p "${dir}"
    PATH="${path}" timeout 20 bash "${STRESSTEST}" "${dir}/stress.log" >"${dir}/console.txt" 2>&1
    rc=$?
    if [[ "${rc}" -ne 0 ]]; then
        printf '%s: exit %s\n' "${dir}" "${rc}"
        return 0
    fi
    if [[ -f "${dir}/stress.log" ]]; then
        body="$(cat "${dir}/stress.log")"
    fi
    if [[ "${body}" != *$'stress line 49\nSTRESS-LAST-LINE'* ]]; then
        printf '%s: log incomplete\n' "${dir}"
    fi
}

# Deterministic: tee and awk that start late, so their own opens come long after the parent's
# write-open has returned. Any open of a fifo by name in the writer then meets a removed path.
SLOWBIN="${TMPROOT}/slowbin"
mkdir -p "${SLOWBIN}"
for slow in tee awk; do
    printf '#!/usr/bin/env bash\nsleep 0.3\nexec %q "$@"\n' "$(command -v "${slow}")" >"${SLOWBIN}/${slow}"
    chmod +x "${SLOWBIN}/${slow}"
done
SLOWBAD="$(stress_run "${TMPROOT}/stress/slow" "${SLOWBIN}:${PATH}")"
assert_eq "a log writer that opens late still writes the whole log (fifos not unlinked under it)" \
    "" "${SLOWBAD}"

# Under load: 200 starts, four at a time, every one complete.
STRESSBAD=""
for batch in $(seq 0 49); do
    STRESSPIDS=()
    for slot in 0 1 2 3; do
        stress_run "${TMPROOT}/stress/run-$((batch * 4 + slot))" >"${TMPROOT}/stress/result-$((batch * 4 + slot))" &
        STRESSPIDS+=("$!")
    done
    for pid in "${STRESSPIDS[@]}"; do
        wait "${pid}"
    done
done
STRESSBAD="$(cat "${TMPROOT}"/stress/result-*)"
assert_eq "200 log starts, four at a time, each write the whole log" "" "${STRESSBAD}"

# ── plan_on_cleanup ──────────────────────────────────────────────────────────────────────
#
# A script needing teardown — a throwaway container, a signal raised to a live session —
# used to install its own `trap … EXIT`, which REPLACES the library's handler and loses the
# log's final chunk. The alternative reached for instead was chaining `_plan_finalize_log`
# into a hand-written trap string, which couples the script to a private name: rename it and
# teardown stops running in a script nobody would re-test, leaving the resource behind.

CLEANTEST="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/cleantest.bash"
cat > "${CLEANTEST}" << CLEANTEST_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
teardown_one() { printf 'TEARDOWN-ONE\n'; }
teardown_two() { printf 'TEARDOWN-TWO\n'; return 3; }
teardown_three() { printf 'TEARDOWN-THREE\n'; }
plan_on_cleanup teardown_one
plan_on_cleanup teardown_two
plan_on_cleanup teardown_three
plan_start_log auto
printf 'BODY-RAN\n'
CLEANTEST_EOF
chmod +x "${CLEANTEST}"

run_capture bash "${CLEANTEST}"
assert_eq "a script registering cleanups still exits 0" "0" "${RC}"
CLEANLOG="$(find "${TMPROOT}/f/repo/untracked/plan-runs/00007-init/cleantest" -name 'cleantest.log' -type f)"
if [[ -z "${CLEANLOG}" ]]; then
    fail "a script using plan_on_cleanup still writes its run log" "cleantest.log" "none found"
else
    CLEANBODY="$(cat "${CLEANLOG}")"
    # IN the log, not after it: teardown output is part of the run's record, and a
    # cleanup that ran after the drain would leave no trace of what it did.
    assert_contains "a registered cleanup runs, and its output is IN the run log" \
        "TEARDOWN-ONE" "${CLEANBODY}"
    # The one place continuing past a failure is right: stopping would leak every
    # resource after the first one that could not be released.
    assert_contains "a cleanup after a FAILING cleanup still runs" \
        "TEARDOWN-THREE" "${CLEANBODY}"
    assert_contains "the run log is still complete alongside the cleanups" \
        "BODY-RAN" "${CLEANBODY}"
    # Asserted against the LOG, not the terminal: cleanups run while stderr still points
    # at the log fifo, which is where every other line of the run goes. A teardown that
    # could not release its resource is a fact about the run, and the run's record is the
    # log — whose path plan_finish prints.
    assert_contains "a failing cleanup is NAMED rather than swallowed" \
        "cleanup teardown_two exited non-zero" "${CLEANBODY}"
fi

# Registering a name that is not a function is caught AT REGISTRATION, where the script
# can still be fixed — not at teardown, where the only symptom is a resource left behind.
BADCLEAN="${TMPROOT}/f/repo/CLAUDE/Plan/00007-init/badclean.bash"
cat > "${BADCLEAN}" << BADCLEAN_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
plan_on_cleanup no_such_teardown_function
printf 'SHOULD-NOT-REACH-HERE\n'
BADCLEAN_EOF
chmod +x "${BADCLEAN}"

run_capture bash "${BADCLEAN}"
if [[ "${RC}" -eq 0 ]]; then
    fail "registering a non-existent cleanup fails the run" "non-zero" "${RC}"
else
    pass "registering a non-existent cleanup fails the run"
fi
assert_contains "the refusal names the missing function" "no_such_teardown_function" "${OUT}"
assert_not_contains "the script does not continue past the refusal" \
    "SHOULD-NOT-REACH-HERE" "${OUT}"

# ── plan_git_tmp (_git-tmp.inc.bash) ─────────────────────────────────────────────────────
#
# PLAN_RUN_DIR is inside the checkout, so a git fixture made there left a nested .git in every
# worktree that ran the script, which blocked the worktree's removal and its merged branch's
# deletion (issue #697). plan_git_tmp hands the script a directory under the system temp and
# removes it on the way out, with or without a run log.

GITTMP_SYS="${TMPROOT}/systmp"
mkdir -p "${GITTMP_SYS}"
GITTMP_REPO="${TMPROOT}/f/repo"
GITTMP_PLAN="${GITTMP_REPO}/CLAUDE/Plan/00007-init"

# gittmp_script <name> <log|nolog> < body — a plan script that sources both libraries, then
# runs the body read from stdin.
gittmp_script() {
    local path="${GITTMP_PLAN}/$1.bash" log=""
    if [[ "$2" == log ]]; then log="plan_start_log auto"; fi
    cat >"${path}" <<GITTMP_EOF
#!/usr/bin/env bash
set -euo pipefail
source '${LIB}'
source '${GIT_TMP_INC}'
source '${GIT_CACHE_INC}'
plan_init "\${BASH_SOURCE[0]}"
plan_mode gather
${log}
GITTMP_EOF
    cat >>"${path}"
    chmod +x "${path}"
    printf '%s' "${path}"
}

GITTMP_LOGGED="$(gittmp_script gittmp-log log <<'GITTMP_EOF'
plan_git_tmp
git init -q "${PLAN_GIT_TMP}/fixture"
printf "GITTMP=%s\n" "${PLAN_GIT_TMP}" >&9
test -d "${PLAN_GIT_TMP}/fixture/.git"
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_SYS}" bash "${GITTMP_LOGGED}"
assert_eq "a logged script that makes a repository under PLAN_GIT_TMP exits 0" "0" "${RC}"
GITTMP_DIR="$(printf '%s\n' "${OUT}" | awk -F= '/^GITTMP=/ { print $2 }')"
case "${GITTMP_DIR}" in
    "${GITTMP_SYS}"/plan-git.*) pass "PLAN_GIT_TMP is a fresh directory under the system temp" ;;
    *) fail "PLAN_GIT_TMP is a fresh directory under the system temp" "${GITTMP_SYS}/plan-git.*" "${GITTMP_DIR:-none printed}" ;;
esac
if [[ -n "${GITTMP_DIR}" && ! -e "${GITTMP_DIR}" ]]; then
    pass "the directory and the repository in it are removed when the run ends"
else
    fail "the directory and the repository in it are removed when the run ends" "gone" "${GITTMP_DIR:-none printed}"
fi
GITTMP_NESTED="$(find "${GITTMP_REPO}/untracked" -name .git -print)"
assert_eq "no .git is left anywhere under the checkout's untracked/" "" "${GITTMP_NESTED}"

GITTMP_BARE="$(gittmp_script gittmp-nolog nolog <<'GITTMP_EOF'
plan_git_tmp
plan_git_tmp
git init -q "${PLAN_GIT_TMP}/fixture"
printf "GITTMP=%s\n" "${PLAN_GIT_TMP}"
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_SYS}" bash "${GITTMP_BARE}"
assert_eq "a script with no run log can call plan_git_tmp, twice" "0" "${RC}"
GITTMP_DIR="$(printf '%s\n' "${OUT}" | awk -F= '/^GITTMP=/ { print $2 }')"
if [[ -n "${GITTMP_DIR}" && ! -e "${GITTMP_DIR}" ]]; then
    pass "with no run log the directory is still removed on exit"
else
    fail "with no run log the directory is still removed on exit" "gone" "${GITTMP_DIR:-none printed}"
fi

GITTMP_FAILING="$(gittmp_script gittmp-fail nolog <<'GITTMP_EOF'
plan_git_tmp
printf "GITTMP=%s\n" "${PLAN_GIT_TMP}"
false
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_SYS}" bash "${GITTMP_FAILING}"
assert_eq "a failing script still fails" "1" "${RC}"
GITTMP_DIR="$(printf '%s\n' "${OUT}" | awk -F= '/^GITTMP=/ { print $2 }')"
if [[ -n "${GITTMP_DIR}" && ! -e "${GITTMP_DIR}" ]]; then
    pass "a run that fails still removes the directory"
else
    fail "a run that fails still removes the directory" "gone" "${GITTMP_DIR:-none printed}"
fi

# A script run by a plan script makes its repositories in the directory its parent owns, and
# does not remove it: the parent does.
GITTMP_CHILD="$(gittmp_script gittmp-child nolog <<'GITTMP_EOF'
plan_git_tmp
git init -q "${PLAN_GIT_TMP}/from-child"
GITTMP_EOF
)"
GITTMP_PARENT="$(gittmp_script gittmp-parent nolog <<GITTMP_EOF
plan_git_tmp
bash '${GITTMP_CHILD}'
test -d "\${PLAN_GIT_TMP}/from-child/.git"
printf 'GITTMP=%s\n' "\${PLAN_GIT_TMP}"
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_SYS}" bash "${GITTMP_PARENT}"
assert_eq "a child script uses its parent's directory and leaves it in place" "0" "${RC}"
GITTMP_DIR="$(printf '%s\n' "${OUT}" | awk -F= '/^GITTMP=/ { print $2 }')"
if [[ -n "${GITTMP_DIR}" && ! -e "${GITTMP_DIR}" ]]; then
    pass "the parent removes the directory its child used"
else
    fail "the parent removes the directory its child used" "gone" "${GITTMP_DIR:-none printed}"
fi

# A temp directory inside the checkout is the place this exists to keep repositories out of.
mkdir -p "${GITTMP_REPO}/untracked/tmp"
GITTMP_INSIDE="$(gittmp_script gittmp-inside nolog <<'GITTMP_EOF'
plan_git_tmp
printf "SHOULD-NOT-REACH-HERE\n"
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_REPO}/untracked/tmp" bash "${GITTMP_INSIDE}"
assert_eq "a TMPDIR inside the checkout is refused" "1" "${RC}"
assert_contains "the refusal says the directory is inside the checkout" "inside the checkout" "${OUT}"
assert_not_contains "the script does not continue past it" "SHOULD-NOT-REACH-HERE" "${OUT}"
GITTMP_LEFT="$(find "${GITTMP_REPO}/untracked/tmp" -mindepth 1 -print)"
assert_eq "the refused directory is not left behind" "" "${GITTMP_LEFT}"

GITTMP_SUB="$(gittmp_script gittmp-sub nolog <<'GITTMP_EOF'
dir="$(plan_git_tmp)"
printf "SHOULD-NOT-REACH-HERE %s\n" "${dir}"
GITTMP_EOF
)"
run_capture env TMPDIR="${GITTMP_SYS}" bash "${GITTMP_SUB}"
assert_eq "plan_git_tmp in a command substitution is refused" "1" "${RC}"
assert_contains "the refusal says why" "plain statement" "${OUT}"

run_capture bash -c "source '${LIB}'; source '${GIT_TMP_INC}'; plan_git_tmp"
assert_eq "plan_git_tmp before plan_init is refused" "1" "${RC}"
assert_contains "the refusal names plan_init" "plan_init" "${OUT}"
GITTMP_STRAY="$(find "${GITTMP_SYS}" -mindepth 1 -maxdepth 1 -print)"
assert_eq "no run left a directory in the system temp" "" "${GITTMP_STRAY}"

# ── plan_git_cache (_git-cache.inc.bash) ──────────────────────────────────────────────────
#
# A repository a plan script keeps between runs (a mirror, an extraction clone) went under the
# checkout's untracked/, with the same nested .git as a throwaway one (issue #697). plan_git_cache
# names a fixed per-user place outside the checkout, makes the directory it sits in and never
# the repository itself, so the script can still ask whether the repository exists.
GITCACHE_ROOT="${TMPROOT}/xdgcache"
GITCACHE_OK="$(gittmp_script gitcache-ok nolog <<'GITTMP_EOF'
mirror="$(plan_git_cache mirror.git)"
printf "CACHE=%s\n" "${mirror}"
test -d "$(dirname "${mirror}")"
test ! -e "${mirror}"
git init -q --bare "$(plan_git_cache mirror.git)"
GITTMP_EOF
)"
run_capture env XDG_CACHE_HOME="${GITCACHE_ROOT}" bash "${GITCACHE_OK}"
assert_eq "plan_git_cache prints a path a script can make its repository at" "0" "${RC}"
assert_contains "the path is the plan's own, under XDG_CACHE_HOME" \
    "CACHE=${GITCACHE_ROOT}/fedora-desktop/plan-00007/mirror.git" "${OUT}"
if [[ -d "${GITCACHE_ROOT}/fedora-desktop/plan-00007/mirror.git/refs" ]]; then
    pass "the repository is kept after the run ends"
else
    fail "the repository is kept after the run ends" "a bare repository" "missing"
fi

GITCACHE_HOME="${TMPROOT}/cachehome"
mkdir -p "${GITCACHE_HOME}"
GITCACHE_DEFAULT="$(gittmp_script gitcache-default nolog <<'GITTMP_EOF'
printf "CACHE=%s\n" "$(plan_git_cache split-clone)"
GITTMP_EOF
)"
run_capture env -u XDG_CACHE_HOME HOME="${GITCACHE_HOME}" bash "${GITCACHE_DEFAULT}"
assert_eq "with no XDG_CACHE_HOME, plan_git_cache uses HOME/.cache" "0" "${RC}"
assert_contains "the default path is under HOME/.cache" \
    "CACHE=${GITCACHE_HOME}/.cache/fedora-desktop/plan-00007/split-clone" "${OUT}"

GITCACHE_REFUSED="$(gittmp_script gitcache-refused nolog <<'GITTMP_EOF'
plan_git_cache "${CACHE_NAME}"
printf "SHOULD-NOT-REACH-HERE\n"
GITTMP_EOF
)"
run_capture env XDG_CACHE_HOME="${GITTMP_REPO}/untracked/cache" CACHE_NAME=mirror.git bash "${GITCACHE_REFUSED}"
assert_eq "a cache inside the checkout is refused" "1" "${RC}"
assert_contains "the refusal says it is inside the checkout" "inside the checkout" "${OUT}"
assert_not_contains "the script stops there" "SHOULD-NOT-REACH-HERE" "${OUT}"
run_capture env XDG_CACHE_HOME="relative/cache" CACHE_NAME=mirror.git bash "${GITCACHE_REFUSED}"
assert_eq "a relative XDG_CACHE_HOME is refused" "1" "${RC}"
assert_contains "the refusal names XDG_CACHE_HOME" "XDG_CACHE_HOME" "${OUT}"
for GITCACHE_BAD in "" "a/b" ".." "."; do
    run_capture env XDG_CACHE_HOME="${GITCACHE_ROOT}" CACHE_NAME="${GITCACHE_BAD}" bash "${GITCACHE_REFUSED}"
    assert_eq "the name '${GITCACHE_BAD}' is refused" "1" "${RC}"
done
# The documented form assigns the path before git runs, on the git line: a plan_git_cache that
# fails inside git's own arguments would hand git an empty path, and set -e does not stop a
# failing substitution there.
GITCACHE_WORK="${TMPROOT}/gitcache-cwd"
mkdir -p "${GITCACHE_WORK}"
GITCACHE_STOPS="$(gittmp_script gitcache-stops nolog <<'GITTMP_EOF'
cd "${CACHE_CWD}"
if ! repo="$(plan_git_cache "bad/name")" || ! git init -q --bare "${repo}"; then
    printf "STOPPED-BEFORE-GIT\n"
    exit 3
fi
printf "SHOULD-NOT-REACH-HERE\n"
GITTMP_EOF
)"
run_capture env XDG_CACHE_HOME="${GITCACHE_ROOT}" CACHE_CWD="${GITCACHE_WORK}" bash "${GITCACHE_STOPS}"
assert_eq "a refused name stops the git line" "3" "${RC}"
assert_contains "the script stops before git runs" "STOPPED-BEFORE-GIT" "${OUT}"
assert_not_contains "git is never reached" "SHOULD-NOT-REACH-HERE" "${OUT}"
GITCACHE_MADE="$(find "${GITCACHE_WORK}" -mindepth 1 -print)"
assert_eq "nothing is made in the current directory" "" "${GITCACHE_MADE}"
GITCACHE_BAD_DIR="$(find "${GITCACHE_ROOT}" -name 'bad*' -print)"
assert_eq "nothing is made in the cache for the refused name" "" "${GITCACHE_BAD_DIR}"

run_capture bash -c "source '${LIB}'; source '${GIT_CACHE_INC}'; plan_git_cache mirror.git"
assert_eq "plan_git_cache before plan_init is refused" "1" "${RC}"
assert_contains "the refusal names plan_init" "plan_init" "${OUT}"
GITCACHE_NESTED="$(find "${GITTMP_REPO}" -mindepth 2 -name .git -print)"
assert_eq "no repository was made inside the fake checkout" "" "${GITCACHE_NESTED}"

# ── structural invariants over the library's own source ──────────────────────────────────
#
# Checked against the source with whole-line comments removed: the header DOCUMENTS the banned
# idioms by name, and a check that cannot tell an explanation from an occurrence would force
# the library to stop explaining itself.
LIB_CODE="$(printf '%s\n' "${LIB_SRC}" | grep -v '^[[:space:]]*#')"
readonly LIB_CODE

DEVNULL='/dev'"/null"
NEEDLE_DISCARD_ALL=">${DEVNULL} 2>&"'1'
NEEDLE_DISCARD_ERR='2>'"${DEVNULL}"
NEEDLE_OR_TRUE='||'" true"
NEEDLE_OR_NOOP='||'" :"
NEEDLE_SET_PLUS_E='set'" +e"

assert_not_contains "the library code never calls git rev-parse (R1)" "git rev-parse" "${LIB_CODE}"
assert_not_contains "the library code never hardcodes the container path (R1)" \
    "/work""space" "${LIB_CODE}"
assert_not_contains "the library never discards stdout+stderr" "${NEEDLE_DISCARD_ALL}" "${LIB_CODE}"
assert_not_contains "the library never discards stderr alone" "${NEEDLE_DISCARD_ERR}" "${LIB_CODE}"
assert_not_contains "the library never swallows a non-zero exit" "${NEEDLE_OR_TRUE}" "${LIB_CODE}"
assert_not_contains "the library never swallows a non-zero exit via a no-op" \
    "${NEEDLE_OR_NOOP}" "${LIB_CODE}"
assert_not_contains "the library never disables errexit" "${NEEDLE_SET_PLUS_E}" "${LIB_CODE}"
assert_not_contains "the library carries no linter suppression" "shellcheck dis""able" "${LIB_CODE}"
# funcs_containing <pattern> — the sorted set of function names containing a matching line.
funcs_containing() {
    local pattern="$1"
    printf '%s\n' "${LIB_SRC}" | awk -v pat="${pattern}" '
        /^[A-Za-z_][A-Za-z0-9_]*\(\)[[:space:]]*\{/ { fn = $0; sub(/\(\).*/, "", fn) }
        $0 ~ pat { if (fn != "") print fn }
    ' | sort -u | tr '\n' ' '
}

# A library never sets the caller's shell options — the caller owns the shell. The one `set`
# allowed is the `set -e` inside the subshell _plan_run_cleanups runs each cleanup in, which
# ends with that subshell.
SETTING_FUNCS="$(funcs_containing '^[[:space:]]*set -[euo]')"
assert_eq "the library sets no shell options outside _plan_run_cleanups's own subshell" \
    "_plan_run_cleanups " "${SETTING_FUNCS}"
if [[ "$(grep -cE '^[[:space:]]*set -[euo]' <<<"$(printf '%s\n' "${LIB_CODE}")")" -eq 1 ]]; then
    pass "the library has exactly one set statement (_plan_run_cleanups's subshell)"
else
    fail "the library has exactly one set statement (_plan_run_cleanups's subshell)" "1" \
        "$(grep -cE '^[[:space:]]*set -[euo]' <<<"$(printf '%s\n' "${LIB_CODE}")")"
fi

# Three functions deviate from "a library never exits", deliberately. Pin it to exactly those
# three so no fourth can grow one unnoticed. The pattern is anchored to the start of a line so
# it matches a real `exit` STATEMENT, not the word inside a diagnostic string.
EXITING_FUNCS="$(funcs_containing '^[[:space:]]*exit ')"
assert_eq "only deploy_leg, finish and --help abort (the documented deviation)" \
    "plan_deploy_leg plan_finish plan_parse_common_flags " "${EXITING_FUNCS}"

extract_func() {
    printf '%s\n' "${LIB_SRC}" | awk -v fn="$1() {" 'index($0, fn)==1{ins=1} ins{print} ins && $0=="}"{ins=0}'
}

START_LOG_BODY="$(extract_func plan_start_log)"
for sig in EXIT INT TERM HUP; do
    if grep -Eq "trap .* ${sig}\b" <<<"$(printf '%s\n' "${START_LOG_BODY}")"; then
        pass "start_log arms the finalize handler for ${sig}"
    else
        fail "start_log arms the finalize handler for ${sig}" "a trap on ${sig}" "no trap on ${sig}"
    fi
done

FINALIZE_BODY="$(extract_func _plan_finalize_log)"
WAIT_LINE="$(printf '%s\n' "${FINALIZE_BODY}" | grep -n 'wait "' | cut -d: -f1)"
NOTICE_LINE="$(printf '%s\n' "${FINALIZE_BODY}" | grep -n 'UNSCRUBBED' | cut -d: -f1)"
if [[ -n "${WAIT_LINE}" ]] && [[ -n "${NOTICE_LINE}" ]] && [[ "${WAIT_LINE}" -lt "${NOTICE_LINE}" ]]; then
    pass "finalize waits for the tee drain BEFORE reporting on the log"
else
    fail "finalize waits for the tee drain BEFORE reporting on the log" \
        "a wait before the notice" "wait=${WAIT_LINE} notice=${NOTICE_LINE}"
fi

CONFIRM_BODY="$(extract_func plan_confirm)"
if grep -Eq '>[[:space:]]*/dev/tty' <<<"$(printf '%s\n' "${CONFIRM_BODY}")"; then
    fail "plan_confirm routes the prompt through ordered stdout" \
        "no write to /dev/tty" "a direct /dev/tty write (races ahead of the tee'd banner)"
else
    pass "plan_confirm routes the prompt through ordered stdout"
fi
# Matched with a pattern rather than a literal, because `</dev/tty` and `< /dev/tty` are
# the same redirect and the literal form failed on the second spelling — a false failure
# about whitespace, in a test whose subject is where the reply is read from.
if grep -Eq '<[[:space:]]*/dev/tty' <<<"$(printf '%s\n' "${CONFIRM_BODY}")"; then
    pass "plan_confirm reads the reply from /dev/tty (ansible drains stdin)"
else
    fail "plan_confirm reads the reply from /dev/tty (ansible drains stdin)" \
        "a read redirected from /dev/tty" "no such redirect in the function body"
fi

# The prompt must survive a typo. A single-shot compare discarded a whole deploy mid-batch
# when the reply arrived with two extra words in front of the expected token, which is the
# recoverable input mistake InteractiveScripts.md says to re-prompt on.
assert_contains "plan_confirm re-prompts rather than aborting on the first wrong answer" \
    "attempt" "${CONFIRM_BODY}"

DEPLOY_BODY="$(extract_func plan_deploy_leg)"
assert_contains "deploy_leg carries the BASH_SUBSHELL guard" "BASH_SUBSHELL" "${DEPLOY_BODY}"

# No runner in the library runs the command it is handed as a condition: `if ! "$@"` and
# `if ! "${fn}"` are how the leg runners came to ignore a failing middle step, because bash
# ignores `set -e` in everything a condition runs. The one exception is plan_gather_leg, whose
# documented contract is exactly that (its legs hand values on, so it cannot use a subshell).
# Braces as bracket expressions: awk -v processes escapes, so `\{` drew a warning per run.
RUNNER_RE="(if|elif|while|until|!)[[:space:]]+\"[\$](@|[{][A-Za-z_]+[}])\""
assert_eq "only plan_gather_leg runs a handed command as a condition (set -e is ignored in it)" \
    "plan_gather_leg " "$(funcs_containing "${RUNNER_RE}")"
assert_contains "plan_gather_leg documents that set -e is ignored in its legs" \
    "set -e\` is IGNORED inside it" "${LIB_SRC}"

# The ansible wrappers MUST cd to the repo root: ansible.cfg's inventory, roles_path, fact
# cache and vault_password_file are all RELATIVE, so running from elsewhere silently picks up
# different ones. This is the fedora-desktop-specific invariant.
# Needle assembled from fragments: written literally it is a single-quoted expansion, which
# the linter reads as an accidental non-expansion.
CD_NEEDLE='cd "'"${DOLLAR_SIGN:=$}"'{PLAN_REPO_ROOT}"'
for fn in plan_ansible_playbook plan_ansible_adhoc; do
    body="$(extract_func "${fn}")"
    assert_contains "${fn} cds to PLAN_REPO_ROOT (ansible.cfg paths are relative)" \
        "${CD_NEEDLE}" "${body}"
    assert_contains "${fn} closes stdin so ansible cannot drain it" "</dev/null" "${body}"
done

# Every array expansion must use the set -u-safe [@]+ form: a bare "${arr[@]}" aborts on an
# empty array under `set -u` on bash < 4.4, a hard failure in a caller running set -euo.
DOLLAR='$'
LENGTH_PREFIX="${DOLLAR}{#"
UNGUARDED_LINES=""
while IFS= read -r line; do
    case "${line}" in
        *'[@]+'*) ;;
        *"${LENGTH_PREFIX}"*) ;;
        *) UNGUARDED_LINES="${UNGUARDED_LINES}${line}
" ;;
    esac
done < <(printf '%s\n' "${LIB_CODE}" | grep -F '[@]')
assert_eq "every array expansion uses the set -u-safe bracket-at-plus form" "" "${UNGUARDED_LINES}"

# ── plan_lxc_online: an offline member is named and left out, never a failure ────────────

FAKE_LXC="${TMPROOT}/lxc"
mkdir -p "${FAKE_LXC}"
# The fake lxc-info answers `-n NAME -sH` with NAME.state from its directory; no file is a
# container that does not exist (lxc-info exits 1).
cat >"${FAKE_LXC}/lxc-info" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="$(dirname "$0")/$2.state"
if [[ "$3" != "-sH" ]] || [[ ! -f "${state}" ]]; then
    printf '%s does not exist\n' "$2" >&2
    exit 1
fi
cat -- "${state}"
EOF
chmod 0755 "${FAKE_LXC}/lxc-info"
printf 'RUNNING\n' >"${FAKE_LXC}/up-a.state"
printf 'STOPPED\n' >"${FAKE_LXC}/down-b.state"
printf 'RUNNING\n' >"${FAKE_LXC}/up-c.state"
PLAN_LXC_INFO=("${FAKE_LXC}/lxc-info")
ONLINE="$(plan_lxc_online up-a down-b up-c 2>"${CAPTURE_FILE}")"
RC=$?
OUT="$(cat "${CAPTURE_FILE}")"
assert_eq "plan_lxc_online succeeds with an offline container among them" "0" "${RC}"
assert_eq "plan_lxc_online prints the running containers only, in order" $'up-a\nup-c' "${ONLINE}"
assert_contains "plan_lxc_online names the offline one on its fixed prefix" "offline: down-b (container stopped)" "${OUT}"
ONLINE="$(plan_lxc_online down-b 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "every container offline is still not a failure" "0" "${RC}"
assert_eq "every container offline prints no online one" "" "${ONLINE}"
ONLINE="$(plan_lxc_online 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "no container named is not a failure" "0" "${RC}"
assert_eq "no container named prints nothing" "" "${ONLINE}"
ONLINE="$(plan_lxc_online up-a missing-d 2>"${CAPTURE_FILE}")"
RC=$?
OUT="$(cat "${CAPTURE_FILE}")"
assert_eq "a container lxc-info cannot read is a failure (a wrong entry, not offline)" "1" "${RC}"
assert_contains "the failure names the container" "missing-d" "${OUT}"
printf 'FROZEN\n' >"${FAKE_LXC}/frozen-e.state"
printf 'ABORTING\n' >"${FAKE_LXC}/broken-f.state"
ONLINE="$(plan_lxc_online frozen-e 2>"${CAPTURE_FILE}")"
RC=$?
OUT="$(cat "${CAPTURE_FILE}")"
assert_eq "a container in another state (frozen) is not online and not a failure" "0" "${RC}"
assert_contains "it is named by its own state, not called stopped" "offline: frozen-e (container frozen)" "${OUT}"
ONLINE="$(plan_lxc_online up-a broken-f 2>"${CAPTURE_FILE}")"
RC=$?
OUT="$(cat "${CAPTURE_FILE}")"
assert_eq "a container ABORTING is a failure (broken, not offline)" "1" "${RC}"
assert_contains "the ABORTING failure names the container" "container broken-f is ABORTING" "${OUT}"

# plan_lxc_online_named: offline lines go to the report; any other stderr is passed through
# and never reported as an offline container.
NAMED_REPORT="${TMPROOT}/named-report.md"
: >"${NAMED_REPORT}"
printf '#!/usr/bin/env bash\nprintf "sudo: a warning\\n" >&2\nexec "%s" "$@"\n' "${FAKE_LXC}/lxc-info" >"${FAKE_LXC}/noisy-lxc-info"
chmod 0755 "${FAKE_LXC}/noisy-lxc-info"
PLAN_LXC_INFO=("${FAKE_LXC}/noisy-lxc-info")
SAVED_RUN_DIR="${PLAN_RUN_DIR:-}"
PLAN_RUN_DIR="${TMPROOT}"
ONLINE="$(plan_lxc_online_named "${NAMED_REPORT}" up-a down-b 2>"${CAPTURE_FILE}")"
RC=$?
OUT="$(cat "${CAPTURE_FILE}")"
REPORTED="$(cat "${NAMED_REPORT}")"
assert_eq "plan_lxc_online_named succeeds with an offline container" "0" "${RC}"
assert_eq "plan_lxc_online_named prints the online one" "up-a" "${ONLINE}"
assert_eq "only the offline container is reported" "- down-b (container stopped): offline, not judged" "${REPORTED}"
assert_contains "other stderr is passed through" "sudo: a warning" "${OUT}"
ONLINE="$(plan_lxc_online_named "${NAMED_REPORT}" up-a missing-d 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "plan_lxc_online_named fails as plan_lxc_online does" "1" "${RC}"
PLAN_RUN_DIR="${SAVED_RUN_DIR}"
PLAN_LXC_INFO=(sudo -n lxc-info)

# ── plan_image_build: a launch's image build is seen, so a start wait can allow for it ────

SAVED_XDG="${XDG_RUNTIME_DIR:-}"
export XDG_RUNTIME_DIR="${TMPROOT}/rt"
BUILDS="${XDG_RUNTIME_DIR}/ccy/image-builds"
LOCK="${BUILDS}/claude-yolo_latest.lock"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "no build lock directory is no build" "3" "${RC}"
mkdir -p "${BUILDS}"
chmod 0700 "${BUILDS}"
# A build as the launcher's lock records one: the process holds an exclusive flock on the lock
# file and writes `<pid> <start epoch> <image>` into it; the build is a sleep. That the launcher's
# lib writes this very record is pinned by ccy's image-build-lock suite (here as
# scripts/test-ccy-image-build-lock.bash until it moves with Task 4.3), not by this one.
(umask 077 && : >"${LOCK}")
flock -x "${LOCK}" sleep 8 &
BUILDER=$!
# Wait for the condition the readers probe: the exclusive lock is held (bounded, 10 s).
for _ in $(seq 1 50); do
    if ! flock -n -s "${LOCK}" true 2>/dev/null || ! kill -0 "${BUILDER}" 2>/dev/null; then
        break
    fi
    sleep 0.2
done
printf '%s %s claude-yolo:latest\n' "${BUILDER}" "${EPOCHSECONDS}" >"${LOCK}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "a build holding its lock, with its record written, is a build" "0" "${RC}"
assert_eq "it names the builder and the image" "${BUILDER} claude-yolo:latest" "${FOUND}"
run_capture plan_image_build_grace "a fixture wait" 600
assert_eq "plan_image_build_grace says a build is running" "0" "${RC}"
assert_contains "and says the wait starts again after it" "a fixture wait: waiting for the image build of claude-yolo:latest (pid ${BUILDER}) to end; the 600 s wait starts again then" "${OUT}"
assert_contains "and how to stop a hung one" "ccy --build-lock" "${OUT}"
run_capture plan_image_build_grace "a fixture wait" 600
assert_eq "it says so at most once a minute" "" "${OUT}"
# The lock still held, its record rewritten as ccy --build-lock must refuse it.
printf '%s %s claude-yolo:latest\n' "${BUILDER}" "$((EPOCHSECONDS - 100))" >"${LOCK}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "a held lock whose pid started after its build began (a reused pid) is no build" "3" "${RC}"
bash -c 'exit 0' &
GONE=$!
wait "${GONE}"
printf '%s %s claude-yolo:latest\n' "${GONE}" "${EPOCHSECONDS}" >"${LOCK}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "a held lock whose record names a process that has gone is no build" "3" "${RC}"
printf 'half a rec' >"${LOCK}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "a held lock with no record yet is a build starting" "0" "${RC}"
assert_eq "named by its lock file's image" "? claude-yolo:latest" "${FOUND}"
wait "${BUILDER}"
RC=$?
assert_eq "the fixture build ends cleanly" "0" "${RC}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "once the build has ended and its lock is let go there is no build" "3" "${RC}"
printf '%s %s claude-yolo:latest\n' "$$" "${EPOCHSECONDS}" >"${LOCK}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
assert_eq "a live-looking record with nothing holding its lock is stale, no build" "3" "${RC}"
rm -f -- "${LOCK}"
chmod 0000 "${BUILDS}"
FOUND="$(plan_image_build 2>"${CAPTURE_FILE}")"
RC=$?
chmod 0700 "${BUILDS}"
if [[ "${EUID}" -eq 0 ]]; then
    unverified "an unreadable lock directory is a failure" "root reads a mode 0000 directory"
else
    assert_eq "an unreadable lock directory is a failure" "1" "${RC}"
fi
if [[ -n "${SAVED_XDG}" ]]; then
    XDG_RUNTIME_DIR="${SAVED_XDG}"
else
    unset XDG_RUNTIME_DIR
fi

# ── summary ──────────────────────────────────────────────────────────────────────────────

printf '\n'
printf 'passed: %d   failed: %d\n' "${PASSED}" "${FAILED_CHECKS}"
if [[ "${UNVERIFIED}" -gt 0 ]]; then
    printf '%s check(s) could not be run in this environment (reported above).\n' "${UNVERIFIED}"
fi
if [[ "${FAILED}" -eq 0 ]]; then
    printf 'test-planlib: PASSED (library version %s)\n' "${PLANLIB_VERSION}"
    exit 0
fi
printf 'test-planlib: FAILED\n' >&2
exit 1
