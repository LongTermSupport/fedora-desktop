#!/usr/bin/env bash
# Drive the places where run.bash asks gh, lspci, lsmod and lsusb a yes/no question: is anyone
# logged in to GitHub, is this machine's key on the account, is this hardware here.
#
# WHY THIS EXISTS. Each of those programs can also fail to answer, and a failure read as "no"
# asked for a login because the network was down, uploaded a key that was already there (GitHub
# answers 422 and the install stops), and called hardware absent that nobody had looked for
# (issue 719). The pieces are cut out of run.bash and run under errexit with stand-ins.
#
# `set -e` is deliberately NOT used here: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
RUN_BASH="$REPO_ROOT/run.bash"
work="$(mktemp -d)" || exit 1
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/home/.ssh" || exit 1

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

# cut_from <first line, a prefix> <last line, whole> <file> — that piece of run.bash, or a stop.
cut_from() {
    awk -v first="$1" -v last="$2" '!p && index($0, first) == 1 {p = 1} p {print} p && $0 == last {found = 1; exit} END {exit !found}' \
        "$RUN_BASH" >"$work/$3" || { echo "FAIL: run.bash has no piece from '$1' to '$2'" >&2; exit 1; }
}
cut_from '_gh_rc=0' 'choose_primary_gh_account' login.bash
cut_from 'ssh_key_blob=' 'fi' keys.bash
cut_from 'check_hardware() {' '}' hardware.bash

cat >"$work/stand-ins.bash" <<'EOF'
set -euo pipefail
RED="" GREEN="" YELLOW="" BOLD="" NC="" ARROW="" GH_REPO=gh HEADLESS="${TEST_HEADLESS:-false}" HL_GITHUB_TOKEN=made-up repo="$2"
gh_scopes_repo() { echo "$repo"; }
choose_primary_gh_account() { :; }
confirm() { return 0; }
info() { :; }
success() { echo "success: $1"; }
error() { echo "error: $*"; }
fatal() { printf 'FATAL %s: %s (%s)\n' "$1" "$2" "$3"; exit 1; }
hl_abort() { fatal "$@"; }
EOF
# TEST_SAID on stdout or stderr as the real program would, and TEST_RC; anything but the question
# asked (gh auth login, gh ssh-key add) is recorded and succeeds.
cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = api ]; then
    if [ "$TEST_RC" = 0 ]; then printf '%s\n' "$TEST_SAID"; else printf '%s\n' "$TEST_SAID" >&2; fi
    exit "$TEST_RC"
fi
[ "$*" != "auth status" ] || exit "$TEST_RC"
if [ "${3:-}" = --with-token ]; then cat >/dev/null; exit "${TEST_LOGIN_RC:-0}"; fi
echo "gh ran: $1 $2"
EOF
for tool in lspci lsmod lsusb; do
    printf '#!/usr/bin/env bash\nprintf "%%s\\n" "${TEST_%s:-nothing}"\nexit "${TEST_%s_RC:-0}"\n' "${tool^^}" "${tool^^}" >"$work/bin/$tool"
done
chmod 755 "$work"/bin/* || exit 1
echo "ssh-ed25519 AAAAmine made by a test" >"$work/home/.ssh/id.pub"

# piece <file> [bash text to run after it]
piece() {
    out="$(HOME="$work/home" PATH="$work/bin:$PATH" bash -c '. "$1/stand-ins.bash"; . "$1/$3"; $4' _ "$work" "$REPO_ROOT" "$1" "${2:-echo went-on}" 2>&1 </dev/null)"
    rc=$?
}

echo "=== is anyone logged in to GitHub ==="
TEST_RC=0 TEST_SAID=someone piece login.bash
check "logged in: no login is asked for" "0 no yes" "$rc $(says "gh ran: auth login") $(says went-on)"
TEST_RC=4 TEST_SAID="To get started with GitHub CLI, please run:  gh auth login" piece login.bash
check "no login here: one is asked for" "0 yes" "$rc $(says "gh ran: auth login")"
TEST_RC=1 TEST_SAID="gh: Bad credentials (HTTP 401)" piece login.bash
check "a login GitHub refuses: one is asked for" "0 yes" "$rc $(says "gh ran: auth login")"
TEST_RC=1 TEST_SAID="dial tcp: lookup api.github.com: no such host" piece login.bash
check "GitHub cannot be reached: stops with gh's words, asks for no login" "1 yes no" \
    "$rc $(says "no such host") $(says "gh ran: auth login")"
by_token="GitHub authentication successful (token)"
TEST_HEADLESS=true TEST_RC=0 TEST_SAID=someone piece login.bash
check "headless, logged in: the token is not used" "0 no yes" "$rc $(says "$by_token") $(says "Already authenticated")"
TEST_HEADLESS=true TEST_RC=4 TEST_SAID="please run:  gh auth login" piece login.bash
check "headless, no login: logs in with the token, and asks nobody" "0 yes no" "$rc $(says "$by_token") $(says "gh ran: auth login")"
TEST_HEADLESS=true TEST_RC=4 TEST_SAID="please run:  gh auth login" TEST_LOGIN_RC=1 piece login.bash
check "headless, a token GitHub refuses: stops, naming the token" "1 yes" "$rc $(says "check the PAT")"
TEST_HEADLESS=true TEST_RC=1 TEST_SAID="dial tcp: no such host" TEST_LOGIN_RC=1 piece login.bash
check "headless, GitHub cannot be reached: stops with gh's words, and does not blame the token" "1 yes no" \
    "$rc $(says "no such host") $(says "check the PAT")"

echo ""
echo "=== is this machine's key on the account ==="
TEST_RC=0 TEST_SAID='[{"key":"ssh-ed25519 AAAAmine"}]' piece keys.bash
check "on it: not uploaded" "0 no" "$rc $(says "gh ran: ssh-key add")"
TEST_RC=0 TEST_SAID='[]' piece keys.bash
check "not on it: uploaded" "0 yes" "$rc $(says "gh ran: ssh-key add")"
TEST_RC=1 TEST_SAID="HTTP 502" piece keys.bash
check "a listing that failed: stops with gh's words, uploads nothing" "1 yes no" "$rc $(says "HTTP 502") $(says "gh ran: ssh-key add")"
: >"$work/home/.ssh/id.pub"
TEST_RC=0 TEST_SAID='[{"key":"ssh-ed25519 AAAAother"}]' piece keys.bash
check "an empty key file here: stops, never taken as on the account" "1 yes no" "$rc $(says "id.pub holds no public key") $(says went-on)"
rm "$work/home/.ssh/id.pub"
TEST_RC=0 TEST_SAID='[{"key":"ssh-ed25519 AAAAother"}]' piece keys.bash
check "no key file here: the same" "1 yes no" "$rc $(says "id.pub holds no public key") $(says went-on)"

echo ""
echo "=== is this hardware here ==="
hardware() { piece hardware.bash "check_hardware playbooks/imports/optional/hardware-specific/$1"; }
TEST_LSPCI="VGA: NVIDIA Corporation" hardware play-nvidia.yml
check "an NVIDIA card" "[RECOMMENDED]" "$out"
TEST_LSPCI="VGA: NVIDIA Corporation" TEST_LSMOD_RC=1 hardware play-nvidia.yml
check "an NVIDIA card where lsmod fails: the card is answer enough" "[RECOMMENDED]" "$out"
TEST_LSMOD="nouveau 1 0" hardware play-nvidia.yml
check "only its open driver" "[MAYBE]" "$out"
hardware play-nvidia.yml
check "neither" "[NOT DETECTED]" "$out"
TEST_LSPCI_RC=1 hardware play-nvidia.yml
check "lspci fails: not called absent" "[COULD NOT LOOK]" "$out"
TEST_LSMOD_RC=1 hardware play-nvidia.yml
check "lsmod fails: not called absent" "[COULD NOT LOOK]" "$out"
TEST_LSUSB="DisplayLink dock" hardware play-displaylink.yml
check "a DisplayLink dock" "[RECOMMENDED]" "$out"
hardware play-displaylink.yml
check "no dock seen" "[MANUAL CHECK]" "$out"
TEST_LSUSB_RC=1 hardware play-displaylink.yml
check "lsusb fails: said" "[COULD NOT LOOK]" "$out"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
