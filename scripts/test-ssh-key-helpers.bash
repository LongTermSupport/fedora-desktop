#!/usr/bin/env bash
# Drive the three ssh key helpers of files/home/.local/bin/ (ssh-agent-start, ssh-keys-rekey and the
# library ssh-with-agent.bash) where each asks a program a yes/no question: is this key loaded, is
# this file a private key, does the agent hold anything.
#
# WHY THIS EXISTS. `ssh-add -l` exits 1 for "no identities" and 2 for "no agent", and grep exits 1
# for "no such line" and 2 for "cannot read the file". Read as plain yes/no, an agent that cannot
# be reached looks empty and a key that cannot be read looks like no key, so it is left out of a
# rekey in silence (issue 719). ssh-add, ssh-agent and grep are stand-ins that give those answers
# on demand; ssh-keygen is real, on a throwaway key.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full picture,
# and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
HELPERS="$REPO_ROOT/files/home/.local/bin"

for tool in ssh-keygen script setsid; do
    if ! command -v "$tool" >/dev/null; then
        echo "FAIL: $tool is required (installed by the playbooks)" >&2
        exit 1
    fi
done

work="$(mktemp -d)" || exit 1
trap 'rm -rf "$work"' EXIT
BIN="$work/bin"
KEYS="$work/home/.ssh"
mkdir -p "$BIN" "$KEYS" || exit 1

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %s\n        got:  %s\n        output: %s\n' "$label" "$want" "$got" "$out" >&2
    fi
}
# says <text> — whether the last run's output holds it.
says() { [[ "$out" == *"$1"* ]] && echo yes || echo no; }

# ssh-add -l prints TEST_LISTED and exits TEST_LIST_RC, in ssh-add's own words for 1 and 2.
cat >"$BIN/ssh-add" <<'EOF'
#!/usr/bin/env bash
[ "$*" = "-l" ] || exit 0
case "${TEST_LIST_RC:-0}" in
0) printf '%s\n' "${TEST_LISTED:-}" ;;
1) echo "The agent has no identities." ;;
*) echo "Could not open a connection to your authentication agent." >&2 ;;
esac
exit "${TEST_LIST_RC:-0}"
EOF
cat >"$BIN/ssh-agent" <<'EOF'
#!/usr/bin/env bash
[ "$*" = "-s" ] || exit 0
echo "SSH_AUTH_SOCK=/nonexistent/agent; export SSH_AUTH_SOCK; SSH_AGENT_PID=1; export SSH_AGENT_PID;"
EOF
# grep cannot read a file whose name ends in TEST_UNREADABLE (this may run as root, whom no file mode stops).
cat >"$BIN/grep" <<'EOF'
#!/usr/bin/env bash
if [ -n "${TEST_UNREADABLE:-}" ] && [[ "${*: -1}" == *"$TEST_UNREADABLE" ]]; then
    echo "grep: ${*: -1}: Permission denied" >&2
    exit 2
fi
exec /usr/bin/grep "$@"
EOF
chmod 755 "$BIN/ssh-add" "$BIN/ssh-agent" "$BIN/grep" || exit 1
ssh-keygen -q -t ed25519 -N "" -C "made by a test" -f "$KEYS/id_one" || exit 1
ssh-keygen -q -t ed25519 -N "" -C "made by a test" -f "$KEYS/id_two" || exit 1
listed="$(ssh-keygen -lf "$KEYS/id_one")" || exit 1
echo "not a key" >"$KEYS/notes"

echo "=== ssh-agent-start: which keys are already loaded ==="
agent_start() {
    out="$(HOME="$work/home" PATH="$BIN:$PATH" SSH_AUTH_SOCK=/nonexistent/agent \
        bash "$HELPERS/ssh-agent-start" <<<q 2>&1)"
    rc=$?
}
TEST_LISTED="$listed" agent_start
check "a loaded key is marked, by its fingerprint" "0 yes" "$rc $(says "1) id_one  [already loaded]")"
check "  and only that one" "yes" "$(says "2) id_two"$'\n')"
check "a file whose fingerprint cannot be read says so" "yes" "$(says "3) notes  [cannot tell whether it is loaded]")"
TEST_LIST_RC=1 agent_start
check "an agent with no keys: listed, none marked" "0 yes no" "$rc $(says "1) id_one"$'\n') $(says "[already loaded]")"
TEST_LIST_RC=2 agent_start
check "an agent that cannot be reached: stops, in ssh-add's words, before any choice" "1 yes no" \
    "$rc $(says "Could not open a connection") $(says "1) id_one")"
out="$(bash "$HELPERS/ssh-agent-start" --help 2>&1)"
rc=$?
check "--help prints the usage" "0 yes yes" "$rc $(says "Usage: ssh-agent-start [--all]") $(says "skips .pub, config, known_hosts")"

echo ""
echo "=== ssh-with-agent.bash: what the forwarded agent holds ==="
printf 'set -euo pipefail\n. "%s/ssh-with-agent.bash"\nswa_start_ephemeral_agent\necho went-on\n' "$HELPERS" >"$work/drive.bash"
# The chooser reads /dev/tty, so script(1) gives it a terminal. 9 picks no key.
forward() {
    out="$(printf '9\n' | HOME="$work/home" PATH="$BIN:$PATH" script -qec "bash $work/drive.bash" /dev/null 2>&1)"
    rc=$?
}
TEST_LISTED="$listed" forward
check "keys loaded: listed, and the wrapper goes on" "0 yes yes" "$rc $(says "made by a test") $(says "went-on")"
TEST_LIST_RC=1 forward
check "no keys loaded: said, and the wrapper goes on" "0 yes yes" "$rc $(says "The agent has no identities.") $(says "went-on")"
TEST_LIST_RC=2 forward
check "an agent that cannot be reached: the wrapper stops, and it is not called empty" "1 yes no no" \
    "$rc $(says "Could not open a connection") $(says "no identities") $(says "went-on")"

echo ""
echo "=== ssh-keys-rekey: which files are private keys ==="
# setsid: no terminal, so a run that gets as far as the passphrase stops there.
rekey() {
    out="$(HOME="$work/home" PATH="$BIN:$PATH" setsid -w bash "$HELPERS/ssh-keys-rekey" --dry-run "$@" 2>&1 </dev/null)"
    rc=$?
}
rekey
check "every private key is a target, and nothing else" "yes yes yes no" \
    "$(says "targeting 2 SSH private key(s)") $(says "$KEYS/id_one") $(says "$KEYS/id_two") $(says "$KEYS/notes")"
TEST_UNREADABLE=/id_two rekey
check "a file that cannot be read stops the run and is named, never left out in silence" "1 yes no" \
    "$rc $(says "Cannot tell whether $KEYS/id_two is a private key") $(says "targeting")"
TEST_UNREADABLE=/id_two rekey "$KEYS/id_one"
check "  and the other keys can still be named" "yes" "$(says "targeting 1 SSH private key(s)")"
rekey "$KEYS/notes"
check "a named file that is no key is refused" "1 yes" "$rc $(says "not an SSH private key: $KEYS/notes")"
mkdir -p "$work/empty/.ssh"
out="$(HOME="$work/empty" PATH="$BIN:$PATH" bash "$HELPERS/ssh-keys-rekey" --dry-run 2>&1 </dev/null)"
rc=$?
check "no keys at all is said" "1 yes" "$rc $(says "No private keys found")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
