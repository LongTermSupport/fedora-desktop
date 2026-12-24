#!/usr/bin/env bash
# Unit-test hl_ssh_agent_start (run.bash --headless): the login key is unlocked through a
# transient SSH_ASKPASS, and a WRONG passphrase fails instead of hanging.
#
# ssh-add asks a wrong askpass answer "Bad passphrase, try again" for ever (measured for
# Plan 00135: OpenSSH asked 24 times in 5 seconds), so a helper that answers every question
# turns a wrong RUN_BASH_GITHUB_SSH_PASSPHRASE into a run that never ends. The helper must
# answer only ssh-add's first question for the key.
#
# Uses the real ssh-keygen, ssh-agent and ssh-add with a throwaway encrypted key under a
# scratch HOME. The functions are extracted with awk and sourced, as the other run.bash gates
# do: run.bash provisions on load and must never be sourced whole.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
RUN_BASH="${RUN_BASH_UNDER_TEST:-$REPO_ROOT/run.bash}"

for tool in ssh-keygen ssh-agent ssh-add timeout; do
    if ! command -v "$tool" >/dev/null; then
        echo "FAIL: $tool is required (installed by the playbooks)" >&2
        exit 1
    fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

extract() {
    local fn="$1"
    awk -v fn="$fn" '$0 ~ "^" fn "\\(\\) ?\\{" {p=1} p {print} p && /^\}/ {exit}' "$RUN_BASH" >>"$work/fn.bash"
    if ! grep -qE "^${fn}\(\) ?\{" "$work/fn.bash"; then
        echo "FAIL: could not extract ${fn} from ${RUN_BASH}" >&2
        exit 1
    fi
}
: >"$work/fn.bash"
for fn in hl_abort success hl_ssh_agent_start; do
    extract "$fn"
done

PASSPHRASE='correct horse battery'
mkdir -p "$work/home/.ssh"
if ! (cd "$REPO_ROOT" && python3 -m helpers.ssh_passphrase.cli generate "$work/home/.ssh/id" test-key) \
    <<<"$PASSPHRASE" >"$work/keygen.out" 2>&1; then
    echo "FAIL: could not make the test key: $(cat "$work/keygen.out")" >&2
    exit 1
fi

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %s\n        got:  %s\n' "$label" "$want" "$got" >&2
    fi
}

# start <passphrase> — hl_ssh_agent_start in a fresh shell with nobody at a terminal (setsid
# detaches it, so ssh-add cannot fall back to asking on a tty). Writes its output to
# $work/out and the agent's listing to $work/listed, kills the agent, and prints "returned",
# "stopped" (hl_abort) or "hung".
cat >"$work/driver.bash" <<'DRIVER'
# driver.bash <fn.bash> <passphrase> <work dir>
source "$1"
HL_SECRET_FILES=()
HL_GITHUB_SSH_PASSPHRASE="$2"
cleanup() {
    if [ -n "${SSH_AGENT_PID:-}" ]; then kill "$SSH_AGENT_PID"; fi
    rm -f "${HL_SECRET_FILES[@]}"
}
trap cleanup EXIT
hl_ssh_agent_start
cp "$HL_ASKPASS" "$3/helper.copy"
ssh-add -l >"$3/listed" 2>&1
echo returned
DRIVER

# yes_no <grep args...> — yes on grep's 0, no on its 1; grep's own failure (a file it cannot
# read) is an error line, which no check expects, never "no".
yes_no() {
    local rc=0
    grep -q "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: grep exit $rc" ;;
    esac
}

# opens_without_passphrase <key> — yes when ssh-keygen reads the key with an empty passphrase,
# no only on its own "incorrect passphrase" words; any other failure (no key file) is an error.
opens_without_passphrase() {
    local rc=0
    ssh-keygen -y -P '' -f "$1" >"$work/probe" 2>&1 || rc=$?
    if [ "$rc" -eq 0 ]; then
        echo yes
    elif [ "$(yes_no -F 'incorrect passphrase supplied to decrypt private key' "$work/probe")" = yes ]; then
        echo no
    else
        echo "error: ssh-keygen exit $rc: $(cat "$work/probe")"
    fi
}

start() {
    local verdict code=0
    timeout 15 setsid bash "$work/driver.bash" "$work/fn.bash" "$1" "$work" >"$work/out" 2>&1 </dev/null || code=$?
    if [ "$code" -eq 124 ]; then
        verdict=hung
    else
        case "$(yes_no -x returned "$work/out")" in
            yes) verdict=returned ;;
            no) verdict=stopped ;;
            *) verdict="unknown: cannot read $work/out" ;;
        esac
    fi
    echo "$verdict"
}

echo "== the right passphrase"
rm -f "$work/listed" "$work/helper.copy"
check "the run carries on" "returned" "$(HOME="$work/home" start "$PASSPHRASE")"
check "  with the key in the agent" "yes" "$(yes_no -F test-key "$work/listed")"
check "  and the helper's text holds no passphrase" "no" "$(yes_no -F -f <(printf '%s\n' "$PASSPHRASE") "$work/helper.copy")"

echo "== a wrong passphrase"
check "the run stops, and does not hang" "stopped" "$(HOME="$work/home" start 'not the passphrase')"
check "  saying why" "yes" "$(yes_no -F 'could not be loaded' "$work/out")"
check "  and never prints the passphrase" "no" "$(yes_no -F 'not the passphrase' "$work/out")"

echo "== no key yet (issue #220): made through the same helper, never with -P on argv"
mkdir -p "$work/fresh/.ssh"
check "the run carries on" "returned" "$(HOME="$work/fresh" start "$PASSPHRASE")"
check "  with the new key in the agent" "yes" "$(yes_no -F ED25519 "$work/listed")"
check "  and the new key does not open without its passphrase" "no" "$(opens_without_passphrase "$work/fresh/.ssh/id")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
