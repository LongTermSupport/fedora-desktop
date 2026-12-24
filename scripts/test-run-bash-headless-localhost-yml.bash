#!/usr/bin/env bash
# Unit-test hl_write_localhost_yml (run.bash, Plan 00119, RUN_BASH_VERSION 1.20.0) and
# hl_reconcile_bools, which declares the boolean localhost.yml keys the RUN_BASH_* 0|1
# inputs name (ccy_restore_sessions and the two sudoers switches).
#
# Extracts the ONE function under test out of run.bash with awk into a temp file and
# sources that — run.bash itself refuses to be sourced (it provisions on load), and this
# test must never start provisioning. The function is bounded by its `hl_write_localhost_yml() {`
# line and the first `^}` after it; a refactor that moves the function keeps working, one
# that renames it fails this test loudly at extraction.
#
# WHY THIS TEST EXISTS. Headless provisioning had no way to declare the always-on
# ssh.github.com:443 route; on a box whose egress blocks port 22 the key upload (HTTPS)
# succeeded and every later SSH use of the key hung. RUN_BASH_GITHUB_SSH_443=1 writes
# `github_ssh_over_443: true` into the fresh localhost.yml. Three things are asserted:
# the flag on writes the line, the flag off does not, and an already-configured file is
# kept untouched either way (the idempotency the function has always promised).
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the
# full picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
RUN_BASH="$REPO_ROOT/run.bash"

if [ ! -f "$RUN_BASH" ]; then
    echo "FAIL: run.bash not found at $RUN_BASH" >&2
    exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The function under test and the two renderers it composes, each bounded by its own
# `name() {` … `}` at column 0.
: > "$work/fn.bash"
for fn in hl_render_github_block hl_strip_github_block hl_extract_github_block _hl_github_block_filter hl_write_localhost_yml hl_reconcile_bools; do
    awk -v fn="$fn" '$0 == fn "() {" {p=1} p {print} p && /^\}/ {exit}' "$RUN_BASH" >> "$work/fn.bash"
    if ! grep -q "^${fn}() {" "$work/fn.bash"; then
        echo "FAIL: could not extract ${fn} from run.bash" >&2
        exit 1
    fi
done

# The function's collaborators, stubbed: messages are noise here, and the config-repo
# import path is not under test.
info() { :; }
success() { :; }
error() { echo "ERROR: $*" >&2; }
hl_pull_config_source() { echo "FAIL: hl_pull_config_source must not be called" >&2; return 1; }
headless_fail() { printf 'HEADLESS_FAIL: %s | %s\n' "$1" "$2" >&2; exit 1; }
# The extract is generated at run time, so there is no tracked path for shellcheck to follow.
# shellcheck source=/dev/null
source "$work/fn.bash"

# digest <file> — its sha256, or an error line when it cannot be read.
digest() {
    local sum
    if ! sum=$(sha256sum "$1"); then
        echo "error: cannot hash $1"
        return
    fi
    printf '%s\n' "${sum%% *}"
}
# unchanged <before> <after> — yes when both are digests and equal: a file that could not be
# hashed gives two equal error lines, which must never read as "untouched".
unchanged() {
    if [[ "$1" =~ ^[0-9a-f]{64}$ ]] && [ "$1" = "$2" ]; then
        echo yes
    else
        echo "no: $1 / $2"
    fi
}

if ! declare -F hl_write_localhost_yml >/dev/null; then
    echo "FAIL: hl_write_localhost_yml is not defined after sourcing the extract" >&2
    exit 1
fi

# Read by the extracted function, so exported for shellcheck's benefit — nothing else sees them.
export HL_USER_LOGIN="tester"
export HL_USER_NAME="Test User"
export HL_USER_EMAIL="tester@example.com"
export RUN_BASH_CONFIG_SOURCE="none"
# The boolean inputs hl_reconcile_bools reads: none may leak in from the caller's environment.
unset RUN_BASH_CCY_RESTORE_SESSIONS RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        echo "  PASS: $label"
    else
        failed=$((failed + 1))
        echo "  FAIL: $label → '$got' (wanted '$want')"
    fi
}

echo "=== hl_write_localhost_yml ==="

yml="$work/on.yml"
HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="1" hl_write_localhost_yml "$yml"
check "flag 1: github_ssh_over_443 declared true" "1" "$(grep -c '^github_ssh_over_443: true$' "$yml")"
check "flag 1: the account alias is written" "1" "$(grep -c '^  bot: "example-bot"$' "$yml")"

yml="$work/off.yml"
HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml"
check "flag 0: no github_ssh_over_443 line" "0" "$(grep -c 'github_ssh_over_443' "$yml")"

yml="$work/unset.yml"
HL_GITHUB_ACCOUNTS="example-bot" hl_write_localhost_yml "$yml"
check "flag unset: no github_ssh_over_443 line" "0" "$(grep -c 'github_ssh_over_443' "$yml")"
check "flag unset: bare login gets the personal alias" "1" "$(grep -c '^  personal: "example-bot"$' "$yml")"

yml="$work/none.yml"
HL_GITHUB_ACCOUNTS="none" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml"
check "accounts none: empty map, no 443 line" "1" "$(grep -c '^github_accounts: {}$' "$yml")"
check "accounts none: no github_ssh_over_443 line" "0" "$(grep -c 'github_ssh_over_443' "$yml")"

echo "=== reconcile of an existing file (RUN_BASH_CONFIG_SOURCE=none) ==="

# A box first provisioned with no account, then declared an account: the GitHub half is
# rewritten to the inputs; identity and a vaulted value survive untouched.
yml="$work/reconcile.yml"
{
    printf 'user_login: "kept"\n'
    printf '# No GitHub identity configured (RUN_BASH_GITHUB_ACCOUNTS=none). To add one later:\n'
    printf '# scripts/gh-account-setup.bash --add=alias:username\n'
    printf 'github_accounts: {}\n\n'
    printf 'github_ssh_passphrase: !vault |\n'
    printf '          %sANSIBLE_VAULT;1.1;AES256\n' '$'
    printf '          6162636465\n'
} > "$yml"
HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="1" hl_write_localhost_yml "$yml"
check "reconcile: the declared account replaces the empty map" "1" "$(grep -c '^  bot: "example-bot"$' "$yml")"
check "reconcile: the empty map is gone" "0" "$(grep -c '^github_accounts: {}$' "$yml")"
check "reconcile: the none-path comment is gone" "0" "$(grep -c 'RUN_BASH_GITHUB_ACCOUNTS=none' "$yml")"
check "reconcile: the 443 flag is declared" "1" "$(grep -c '^github_ssh_over_443: true$' "$yml")"
check "reconcile: identity preserved" "1" "$(grep -c '^user_login: "kept"$' "$yml")"
check "reconcile: the vaulted value preserved (both lines)" "2" "$(grep -c -E '^(github_ssh_passphrase: !vault \|| +6162636465)$' "$yml")"

# Second run with the same inputs: byte-identical (the reconcile is idempotent).
before=$(digest "$yml")
HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="1" hl_write_localhost_yml "$yml"
after=$(digest "$yml")
check "reconcile: a second run with the same inputs is byte-identical" "yes" "$(unchanged "$before" "$after")"

# Flag flipped off on a later run: the 443 line is removed, the account stays.
HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml"
check "reconcile: flag 0 removes the 443 line" "0" "$(grep -c 'github_ssh_over_443' "$yml")"
check "reconcile: flag 0 keeps the account" "1" "$(grep -c '^  bot: "example-bot"$' "$yml")"

# Account changed on a later run: the old alias is replaced, not accumulated.
HL_GITHUB_ACCOUNTS="other:other-user" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml"
check "reconcile: a changed account replaces the old alias" "0" "$(grep -c 'example-bot' "$yml")"
check "reconcile: a changed account is declared" "1" "$(grep -c '^  other: "other-user"$' "$yml")"
check "reconcile: exactly one github_accounts key" "1" "$(grep -c '^github_accounts:' "$yml")"

# With a config source declared, an already-configured file is kept byte-identical.
yml="$work/kept.yml"
printf 'user_login: "kept"\ngithub_accounts:\n  old: "old-user"\n' > "$yml"
before=$(digest "$yml")
RUN_BASH_CONFIG_SOURCE="my-host" HL_GITHUB_ACCOUNTS="bot:example-bot" HL_GITHUB_SSH_443="1" hl_write_localhost_yml "$yml"
after=$(digest "$yml")
check "config source set: an already-configured file is kept byte-identical" "yes" "$(unchanged "$before" "$after")"

echo "=== hl_reconcile_bools: RUN_BASH_CCY_RESTORE_SESSIONS ==="

yml="$work/restore.yml"
printf 'user_login: "kept"\ngithub_accounts:\n  bot: "example-bot"\n' > "$yml"
before=$(digest "$yml")
RUN_BASH_CCY_RESTORE_SESSIONS="" hl_reconcile_bools "$yml"
after=$(digest "$yml")
check "restore unset: the file is untouched" "yes" "$(unchanged "$before" "$after")"

RUN_BASH_CCY_RESTORE_SESSIONS="1" hl_reconcile_bools "$yml"
check "restore 1: declared true once" "1" "$(grep -c '^ccy_restore_sessions: true$' "$yml")"
check "restore 1: the rest of the file preserved" "1" "$(grep -c '^  bot: "example-bot"$' "$yml")"

before=$(digest "$yml")
RUN_BASH_CCY_RESTORE_SESSIONS="1" hl_reconcile_bools "$yml"
after=$(digest "$yml")
check "restore 1 again: byte-identical" "yes" "$(unchanged "$before" "$after")"

RUN_BASH_CCY_RESTORE_SESSIONS="0" hl_reconcile_bools "$yml"
check "restore 0: exactly one key" "1" "$(grep -c '^ccy_restore_sessions:' "$yml")"
check "restore 0: declared false" "1" "$(grep -c '^ccy_restore_sessions: false$' "$yml")"

# A hand-edited file carrying the key twice (true then false) is collapsed to one line.
printf 'ccy_restore_sessions: true\nuser_login: "kept"\nccy_restore_sessions: false\n' > "$yml"
RUN_BASH_CCY_RESTORE_SESSIONS="1" hl_reconcile_bools "$yml"
check "duplicate keys: collapsed to one" "1" "$(grep -c '^ccy_restore_sessions:' "$yml")"
check "duplicate keys: the declared value wins" "1" "$(grep -c '^ccy_restore_sessions: true$' "$yml")"
check "duplicate keys: other lines preserved" "1" "$(grep -c '^user_login: "kept"$' "$yml")"

# A file holding only the key, flipped: grep -v selects nothing (exit 1), which must not abort.
printf 'ccy_restore_sessions: false\n' > "$yml"
RUN_BASH_CCY_RESTORE_SESSIONS="1" hl_reconcile_bools "$yml"
check "key-only file: rewritten to the declared value" "ccy_restore_sessions: true" "$(cat "$yml")"

# The sudoers input shares the reconcile and declares the key named for it.
input=RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS
{
    key="${input#RUN_BASH_}"
    key="${key,,}"
    echo "=== hl_reconcile_bools: ${input} ==="

    # First run: the file hl_write_localhost_yml writes fresh gets the key before any play.
    yml="$work/fresh-${key}.yml"
    HL_GITHUB_ACCOUNTS="none" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml"
    (export "${input}=0"; hl_reconcile_bools "$yml")
    check "${key} 0 on a fresh file: declared false once" "1" "$(grep -c "^${key}: false$" "$yml")"
    check "${key} 0 on a fresh file: identity kept" "1" "$(grep -c '^github_accounts: {}$' "$yml")"

    yml="$work/${key}.yml"
    printf 'user_login: "kept"\nccy_restore_sessions: true\n' > "$yml"
    before=$(digest "$yml")
    hl_reconcile_bools "$yml"
    after=$(digest "$yml")
    check "${key} unset: the file is untouched" "yes" "$(unchanged "$before" "$after")"

    (export "${input}=0"; hl_reconcile_bools "$yml")
    check "${key} 0: declared false once" "1" "$(grep -c "^${key}: false$" "$yml")"
    check "${key} 0: the rest of the file preserved" "2" "$(grep -c -E '^(user_login: "kept"|ccy_restore_sessions: true)$' "$yml")"

    before=$(digest "$yml")
    (export "${input}=0"; hl_reconcile_bools "$yml")
    after=$(digest "$yml")
    check "${key} 0 again: byte-identical" "yes" "$(unchanged "$before" "$after")"

    (export "${input}=1"; hl_reconcile_bools "$yml")
    check "${key} 1 over 0: exactly one key" "1" "$(grep -c "^${key}:" "$yml")"
    check "${key} 1 over 0: declared true" "1" "$(grep -c "^${key}: true$" "$yml")"
    check "${key} 1 over 0: the other boolean untouched" "1" "$(grep -c '^ccy_restore_sessions: true$' "$yml")"

    # Without a file (the preflight call) a bad value aborts, naming the input and 0 or 1.
    got=$(export "${input}=yes"; hl_reconcile_bools 2>&1)
    rc=$?
    check "${key} invalid: preflight fails" "1" "$rc"
    check "${key} invalid: the message names the input and value" "1" "$(grep -c -F "${input}='yes' is not 0 or 1." <<<"$got")"
    check "${key} invalid: the message names the allowed values" "1" "$(grep -c -F "Set 1 to declare ${key}: true" <<<"$got")"
    got=$(export "${input}=1"; hl_reconcile_bools 2>&1)
    check "${key} valid, no file: validates silently" "0:" "$?:${got}"
}

echo "=== a localhost.yml that cannot be read stops the run, and is left as it is ==="
# A run as root can read any file, so grep is a stand-in that cannot read *.unreadable.
grep() {
    if [[ "${*: -1}" == *.unreadable ]]; then
        echo "grep: ${*: -1}: Permission denied" >&2
        return 2
    fi
    command grep "$@"
}
yml="$work/localhost.unreadable"
printf 'ccy_restore_sessions: true\ngithub_accounts:\n  bot: "kept"\n' > "$yml"
before=$(digest "$yml")
got=$(HL_GITHUB_ACCOUNTS="none" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml" 2>&1)
check "inputs as the declaration: stops" "1 1" "$? $(command grep -c 'HEADLESS_FAIL: .*could not be read' <<<"$got")"
check "  and nothing is written" "yes" "$(unchanged "$before" "$(digest "$yml")")"
got=$(RUN_BASH_CONFIG_SOURCE="my-host" HL_GITHUB_ACCOUNTS="none" HL_GITHUB_SSH_443="0" hl_write_localhost_yml "$yml" 2>&1)
check "a config source: stops, and never imports over it" "1 1 0" \
    "$? $(command grep -c 'HEADLESS_FAIL: .*could not be read' <<<"$got") $(command grep -c 'must not be called' <<<"$got")"
got=$(export RUN_BASH_CCY_RESTORE_SESSIONS=1; hl_reconcile_bools "$yml" 2>&1)
check "a declared key: stops, never read as not declared" "1 1" "$? $(command grep -c 'HEADLESS_FAIL: .*could not be read' <<<"$got")"
check "  and nothing is written" "yes" "$(unchanged "$before" "$(digest "$yml")")"
unset -f grep
got=$(export RUN_BASH_CCY_RESTORE_SESSIONS=1; hl_reconcile_bools "$work/no-such.yml" 2>&1)
check "a key declared for a file that is not there: stops" "1 1" "$? $(grep -c 'HEADLESS_FAIL: .*could not be read' <<<"$got")"
check "  and makes none" "no" "$([ -e "$work/no-such.yml" ] && echo yes || echo no)"

# The v1 agent bus's sudoers input is gone with the v1 play from the main run (Plan 00282
# Task 1.1): setting it declares nothing.
echo "=== hl_reconcile_bools: the retired v1 input ==="
yml="$work/retired.yml"
printf 'user_login: "kept"\n' > "$yml"
(export RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS=1; hl_reconcile_bools "$yml")
check "the v1 sudoers input declares no key" "0" "$(grep -c '^agent_bus_read_only_sudoers:' "$yml")"
echo
echo "passed: $passed  failed: $failed"
[ "$failed" -eq 0 ]
