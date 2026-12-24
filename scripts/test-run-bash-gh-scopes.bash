#!/usr/bin/env bash
# Unit-test that GitHub scopes are asked for in ONE pass (run.bash, gh-account-setup.bash).
#
# vars/github-required-scopes.yml is the one list of scopes and helpers/github_scopes the one
# judge of what a token covers. What this gate proves is the "one pass" promise the owner
# asked for: a token short of several scopes gets ONE `gh auth refresh` carrying all of them,
# the first login asks for every scope, and a headless run fails once naming everything,
# rather than stopping at the first gap and leaving the next to fail on the re-run.
#
# run.bash's functions under test are extracted with awk and sourced, as the other run.bash
# gates do: run.bash provisions on load and must never be sourced whole. gh-account-setup.bash
# is run whole: it builds the Go command (src-go/cmd/gh-account-setup) and runs it, so these
# cases prove the wrapper and the binary end to end; the command's flows are its Go tests.
# `gh`, `git` and `ssh` are stubs on PATH. The helper and ssh-keygen are the real ones.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
RUN_BASH="${RUN_BASH_UNDER_TEST:-$REPO_ROOT/run.bash}"
SETUP="${GH_SETUP_UNDER_TEST:-$REPO_ROOT/scripts/gh-account-setup.bash}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

extract() {
    local file="$1" fn="$2"
    awk -v fn="$fn" '$0 ~ "^" fn "\\(\\) ?\\{" {p=1} p {print} p && /^\}/ {exit}' "$file" >>"$work/fn.bash"
    if ! grep -qE "^${fn}\(\) ?\{" "$work/fn.bash"; then
        echo "FAIL: could not extract ${fn} from ${file}" >&2
        exit 1
    fi
}

: >"$work/fn.bash"
for fn in info success warning error hl_abort fatal assert_clean_worktree fd_checkout promptChoice gh_scopes_repo_complete gh_scopes_repo gh_request_missing_scopes choose_primary_gh_account; do
    extract "$RUN_BASH" "$fn"
done
mv "$work/fn.bash" "$work/run-fn.bash"

RED='' ; GREEN='' ; YELLOW='' ; CYAN='' ; BOLD='' ; NC='' ; CROSS='x' ; CHECK='v' ; ARROW='>' ; INFO='i' ; WARN='!'
RUN_BASH_VERSION='test'
fedora_desktop_https_url="$(awk -F'"' '/^fedora_desktop_https_url=/ { print $2; exit }' "$RUN_BASH")"
export RED GREEN YELLOW CYAN BOLD NC CROSS CHECK ARROW INFO WARN RUN_BASH_VERSION fedora_desktop_https_url

# ── stubs ─────────────────────────────────────────────────────────────────────
# gh: `api -i user` answers with the scopes in $STUB_DIR/granted (or, with GH_TOKEN set, in
# $STUB_DIR/granted-<token>); `auth refresh` records its arguments and grants what
# $STUB_DIR/after-refresh holds; `auth token --user X` hands out token "tok-X".
mkdir -p "$work/bin"
cat >"$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
case "$1 ${2:-}" in
    "--version ")
        echo "gh version 2.103.0 (2026-10-21)"
        ;;
    "auth login")
        # The browser login leaves gh as $STUB_DIR/after-login.json says.
        printf '%s\n' "$*" >>"$STUB_DIR/login.log"
        cp "$STUB_DIR/after-login.json" "$STUB_DIR/status.json"
        # With $STUB_DIR/login-hangs, the login waits for a signal, as a browser login does.
        if [ -f "$STUB_DIR/login-hangs" ]; then
            : >"$STUB_DIR/login-started"
            exec sleep 60
        fi
        ;;
    "api user/keys")
        [ -n "${GH_TOKEN:-}" ] || { echo "the key listing must act as the account" >&2; exit 1; }
        ;;
    "ssh-key add")
        printf '%s %s\n' "${GH_TOKEN:-}" "$*" >>"$STUB_DIR/upload.log"
        ;;
    "api -i")
        if [ -n "${GH_TOKEN:-}" ]; then f="$STUB_DIR/granted-${GH_TOKEN}"; else f="$STUB_DIR/granted"; fi
        printf 'HTTP/2.0 200 OK\r\nX-Oauth-Scopes: %s\r\n\r\n{}\n' "$(cat "$f")"
        ;;
    "auth refresh")
        printf '%s\n' "$*" >>"$STUB_DIR/refresh.log"
        cp "$STUB_DIR/after-refresh" "$STUB_DIR/granted"
        ;;
    "auth token")
        for arg; do last="$arg"; done
        if [ -f "$STUB_DIR/granted-tok-$last" ]; then echo "tok-$last"; else exit 1; fi
        ;;
    "auth status")
        cat "$STUB_DIR/status.json"
        ;;
    "api repos/"*)
        owner="${2#repos/}"
        owner="${owner%%/*}"
        if [ -f "$STUB_DIR/owns-$owner" ] && [ "${GH_TOKEN:-}" = "tok-$owner" ]; then
            echo "fedora-desktop-config"
        else
            echo "Not Found" >&2
            exit 1
        fi
        ;;
    "api user")
        if [ -s "$STUB_DIR/active" ]; then cat "$STUB_DIR/active"; else echo "not logged in" >&2; exit 1; fi
        ;;
    "auth switch")
        for arg; do last="$arg"; done
        printf '%s\n' "$*" >>"$STUB_DIR/switch.log"
        if [ -f "$STUB_DIR/switch-fails" ]; then echo "switch refused" >&2; exit 1; fi
        printf '%s\n' "$last" >"$STUB_DIR/active"
        ;;
    *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
STUB
cat >"$work/bin/git" <<'STUB'
#!/usr/bin/env bash
# `git clone [--depth N] <url> <dir>`: a stand-in checkout holding the real scopes file
# and helper.
[ "$1" = clone ] || { echo "unexpected git $*" >&2; exit 99; }
args=("$@")
url="${args[-2]}" dir="${args[-1]}"
mkdir -p "$dir/vars" && cp -r "$REAL_REPO/vars/github-required-scopes.yml" "$dir/vars/" && cp -r "$REAL_REPO/helpers" "$dir/"
printf 'cloned %s into %s\n' "$url" "$dir" >>"$STUB_DIR/clone.log"
STUB
cat >"$work/bin/ssh" <<'STUB'
#!/usr/bin/env bash
# GitHub's greeting for the key in $STUB_DIR/ssh-as, and its exit status 1.
echo "Hi $(cat "$STUB_DIR/ssh-as")! You've successfully authenticated, but GitHub does not provide shell access." >&2
exit 1
STUB
chmod +x "$work/bin/gh" "$work/bin/git" "$work/bin/ssh"
STUB_DIR="$work/stub"
mkdir -p "$STUB_DIR"
REAL_REPO="$REPO_ROOT"
export STUB_DIR REAL_REPO
PATH="$work/bin:$PATH"
export PATH

# The cases run against a stand-in checkout with a scopes file of their own, so they test
# the one-pass behaviour and not whatever vars/github-required-scopes.yml lists today.
FIXTURE_REPO="$work/fixture-repo"
mkdir -p "$FIXTURE_REPO/vars"
cp -r "$REPO_ROOT/helpers" "$FIXTURE_REPO/"
printf 'github_required_scopes:\n  - gist\n  - project\n  - repo\n  - workflow\n' \
    >"$FIXTURE_REPO/vars/github-required-scopes.yml"
ALL="gist, project, repo, workflow"
SHORT="gist, project"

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
contains() {
    local label="$1" needle="$2" hay="$3"
    if [[ "$hay" == *"$needle"* ]]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        wanted to find: %s\n        in: %s\n' "$label" "$needle" "$hay" >&2
    fi
}

# run_request <headless> — gh_request_missing_scopes in a subshell, as run.bash calls it.
run_request() {
    rm -f "$STUB_DIR/refresh.log"
    OUT="$(HEADLESS="$1" bash -c 'source "$1"; gh_request_missing_scopes "$2" gh' _ "$work/run-fn.bash" "$FIXTURE_REPO" 2>&1)"
    RC=$?
    REFRESHES=""
    if [ -f "$STUB_DIR/refresh.log" ]; then
        REFRESHES="$(cat "$STUB_DIR/refresh.log")"
    fi
}

# scopes_repo_for <home> — gh_scopes_repo's answer, or FAILED and its stderr.
scopes_repo_for() {
    local answer
    if ! answer="$(HOME="$1" bash -c 'source "$1"; gh_scopes_repo' _ "$work/run-fn.bash" 2>"$work/scopes-repo.err")"; then
        answer="FAILED: $(cat "$work/scopes-repo.err")"
    fi
    printf '%s' "$answer"
}

echo "== run.bash: a token that already carries every scope"
printf '%s' "$ALL" >"$STUB_DIR/granted"
run_request false
check "accepted" 0 "$RC"
check "no refresh is asked for" "" "$REFRESHES"

echo "== run.bash: a token short of two scopes"
printf '%s' "$SHORT" >"$STUB_DIR/granted"
printf '%s' "$ALL" >"$STUB_DIR/after-refresh"
run_request false
check "accepted after the refresh" 0 "$RC"
check "exactly one refresh" 1 "$(printf '%s\n' "$REFRESHES" | grep -c 'auth refresh')"
contains "the one refresh asks for both missing scopes" "--scopes repo,workflow" "$REFRESHES"

echo "== run.bash: a refresh that still leaves a scope missing"
printf '%s' "$SHORT" >"$STUB_DIR/granted"
printf '%s' "gist, project, repo" >"$STUB_DIR/after-refresh"
run_request false
check "refused" 1 "$RC"
contains "names what is still missing" "workflow" "$OUT"

echo "== run.bash: headless, short of two scopes"
printf '%s' "$SHORT" >"$STUB_DIR/granted"
run_request true
check "refused" 1 "$RC"
check "no browser flow is started" "" "$REFRESHES"
contains "names every missing scope at once" "repo,workflow" "$OUT"

echo "== run.bash: the first login asks for every scope"
login_line="$(awk '/^[[:space:]]*if ! gh auth login/ && !/--with-token/ { print NR ":" $0 }' "$RUN_BASH")"
contains "the interactive gh auth login carries --scopes" "--scopes" "$login_line"
# grep's 1 is no such line; a run.bash grep cannot read is an UNREADABLE line, never "".
check "no private scope table remains (ghCheckTokenPermission)" "" \
    "$(table_rc=0
    table_lines="$(grep -n -e 'ghCheckTokenPermission' -- "$RUN_BASH")" || table_rc=$?
    case "$table_rc" in
        0 | 1) printf '%s' "$table_lines" ;;
        *) printf 'UNREADABLE(grep exit %s on %s)' "$table_rc" "$RUN_BASH" ;;
    esac)"

echo "== run.bash: where the scope list comes from"
fake_home="$work/home-with-checkout"
mkdir -p "$fake_home/Projects/fedora-desktop/vars" "$fake_home/Projects/fedora-desktop/helpers"
cp "$REPO_ROOT/vars/github-required-scopes.yml" "$fake_home/Projects/fedora-desktop/vars/"
cp -r "$REPO_ROOT/helpers/github_scopes" "$fake_home/Projects/fedora-desktop/helpers/"
rm -f "$STUB_DIR/clone.log"
check "an existing checkout with the helper is used" "$fake_home/Projects/fedora-desktop" "$(scopes_repo_for "$fake_home")"
check "and nothing is cloned" "" "$(cat "$STUB_DIR/clone.log" 2>/dev/null)"
old_home="$work/home-with-old-checkout"
mkdir -p "$old_home/Projects/fedora-desktop/vars"
cp "$REPO_ROOT/vars/github-required-scopes.yml" "$old_home/Projects/fedora-desktop/vars/"
check "a checkout from before the helper is not used; a fresh clone in the cache is" \
    "$old_home/.cache/fedora-desktop-scopes" "$(XDG_CACHE_HOME="" scopes_repo_for "$old_home")"
contains "that clone is the public HTTPS URL, into the cache" \
    "cloned https://github.com/LongTermSupport/fedora-desktop.git into $old_home/.cache/fedora-desktop-scopes" \
    "$(cat "$STUB_DIR/clone.log" 2>/dev/null)"
check "and the old checkout is left for the repository step to pull" "absent" \
    "$([ -e "$old_home/Projects/fedora-desktop/helpers" ] && echo present || echo absent)"
empty_home="$work/home-empty"
mkdir -p "$empty_home"
rm -f "$STUB_DIR/clone.log"
check "with no checkout, it is cloned and used" "$empty_home/Projects/fedora-desktop" "$(scopes_repo_for "$empty_home")"
contains "the clone is the public HTTPS URL" "cloned https://github.com/LongTermSupport/fedora-desktop.git" "$(cat "$STUB_DIR/clone.log" 2>/dev/null)"

# The primary account owns the config repo run.bash reads (<primary>/fedora-desktop-config).
echo "== run.bash: the primary GitHub account"
# status_json <active> <login>... : what `gh auth status --json hosts` reports.
status_json() {
    local active="$1" login sep=""
    shift
    printf '{"hosts":{"github.com":['
    for login; do
        printf '%s{"login":"%s","active":%s,"state":"success"}' "$sep" "$login" \
            "$([ "$login" = "$active" ] && echo true || echo false)"
        sep=","
    done
    printf ']}}\n'
}
# primary_case <stdin> [headless]: run the chooser; PRIMARY, RC, OUT and SWITCHES result.
# With main's IFS ($'\n\t'), under which a read split on spaces took "alice -" as one login.
primary_home="$work/primary-home"
mkdir -p "$primary_home"
primary_case() {
    rm -f "$STUB_DIR/switch.log"
    OUT="$(printf '%b' "$1" | HOME="$primary_home" HEADLESS="${2:-false}" bash -c '
        source "$1"
        IFS=$'"'"'\n\t'"'"'
        choose_primary_gh_account
        printf "PRIMARY=%s\n" "$primary_gh_username"' _ "$work/run-fn.bash" 2>&1)"
    RC=$?
    PRIMARY="$(printf '%s\n' "$OUT" | awk -F= '/^PRIMARY=/ {print $2}')"
    SWITCHES=""
    if [ -f "$STUB_DIR/switch.log" ]; then
        SWITCHES="$(cat "$STUB_DIR/switch.log")"
    fi
}
for u in alice bob carol; do printf '%s' "$ALL" >"$STUB_DIR/granted-tok-$u"; done

status_json alice alice >"$STUB_DIR/status.json"
printf 'alice\n' >"$STUB_DIR/active"
primary_case ''
check "one account logged in: it is the primary" "alice" "$PRIMARY"
check "  without a question" "" "$(printf '%s\n' "$OUT" | grep -i 'which github account')"
check "  and gh is not switched" "" "$SWITCHES"

status_json bob alice bob carol >"$STUB_DIR/status.json"
printf 'bob\n' >"$STUB_DIR/active"
touch "$STUB_DIR/owns-alice"
primary_case '\n'
contains "several accounts: the owner is asked" "Which GitHub account is your primary one" "$OUT"
contains "  the account owning the config repo is marked" "alice  ✓ owns alice/fedora-desktop-config" "$OUT"
check "  and Enter takes it, not the active account" "alice" "$PRIMARY"
contains "  and gh is switched to it" "--user alice" "$SWITCHES"
primary_case '3\n'
check "a typed choice is taken" "carol" "$PRIMARY"
primary_case 'x\n9\n2\n'
check "a typo is asked again, not fatal" "bob" "$PRIMARY"
check "  and choosing the active account switches nothing" "" "$SWITCHES"
contains "  the typo is named" "Invalid choice 'x'" "$OUT"

rm -f "$STUB_DIR/owns-alice"
mkdir -p "$primary_home/.config/gh"
printf 'carol\n' >"$primary_home/.config/gh/default-account"
primary_case '\n'
check "no config repo: the default is the saved default account" "carol" "$PRIMARY"
rm -f "$primary_home/.config/gh/default-account"
primary_case '\n'
check "no config repo, no saved default: the default is the active account" "bob" "$PRIMARY"

touch "$STUB_DIR/owns-alice" "$STUB_DIR/owns-carol"
primary_case '\n'
check "two accounts own a config repo: no default, so Enter is not taken" "1" "$RC"
primary_case '1\n'
check "  and a typed choice is" "alice" "$PRIMARY"
rm -f "$STUB_DIR/owns-alice" "$STUB_DIR/owns-carol"

primary_case '' true
check "headless keeps the active account" "bob" "$PRIMARY"
check "  without a question" "" "$(printf '%s\n' "$OUT" | grep -i 'which github account')"

status_json '' >"$STUB_DIR/status.json"
primary_case ''
check "no account logged in is fatal" "1" "$RC"
contains "  and says so" "no GitHub account is logged in" "$OUT"

check "run.bash sets the primary account with the chooser" "1" \
    "$(awk '/^choose_primary_gh_account$/ {n++} END {print n + 0}' "$RUN_BASH")"
check "  and no longer takes whichever account gh has active" "0" \
    "$(awk '/^primary_gh_username="\$\(gh api user/ {n++} END {print n + 0}' "$RUN_BASH")"

# gh-account-setup.bash, run whole: the wrapper builds the command from this checkout and runs
# it over the stubs, with a configuration, a scope list and a home of its own. The build and its
# Go cache stay in the caller's cache directory, so a new HOME does not rebuild every package.
setup_home="$work/setup-home"
mkdir -p "$setup_home"
setup_yml="$work/localhost.yml"
cache_home="${XDG_CACHE_HOME:-$HOME/.cache}"
# setup_case <args...>: run the wrapper; OUT (stdout and stderr), RC and SWITCHES result.
setup_case() {
    rm -f "$STUB_DIR/switch.log"
    OUT="$(HOME="$setup_home" XDG_CACHE_HOME="$cache_home" LOCALHOST_YML="$setup_yml" \
        SCOPES_FILE="$FIXTURE_REPO/vars/github-required-scopes.yml" "$SETUP" "$@" 2>&1 </dev/null)"
    RC=$?
    SWITCHES=""
    if [ -f "$STUB_DIR/switch.log" ]; then
        SWITCHES="$(cat "$STUB_DIR/switch.log")"
    fi
}

echo "== gh-account-setup.bash: headless audits every account before failing"
printf 'github_accounts:\n  a: alice\n  b: bob\n  c: carol\n' >"$setup_yml"
status_json alice alice bob carol >"$STUB_DIR/status.json"
printf '%s' "$ALL" >"$STUB_DIR/granted-tok-alice"
printf '%s' "$SHORT" >"$STUB_DIR/granted-tok-bob"
printf '%s' "gist" >"$STUB_DIR/granted-tok-carol"
RUN_BASH_HEADLESS=true setup_case --setup-all
check "refused" 1 "$RC"
contains "names the first short account and its scopes" "MISSING bob repo,workflow" "$OUT"
contains "and the next one, in the same failure" "MISSING carol" "$OUT"
check "a healthy account is not listed" "" "$(printf '%s\n' "$OUT" | grep 'alice')"
check "  and nothing was set up first" "" "$(printf '%s\n' "$OUT" | grep '━━━')"

# Plain gh calls act as the active account, which run.bash makes the primary one, so a run that
# logs another account in must leave the one it started on active.
echo "== gh-account-setup.bash: a login, then gh's active account is put back"
printf 'github_accounts:\n  oss: bob\n' >"$setup_yml"
status_json alice alice >"$STUB_DIR/status.json"
status_json bob alice bob >"$STUB_DIR/after-login.json"
printf '%s' "$ALL" >"$STUB_DIR/granted-tok-bob"
printf 'bob' >"$STUB_DIR/ssh-as"
printf 'alice\n' >"$STUB_DIR/active"
GITHUB_SSH_PASSPHRASE='a test passphrase' setup_case --setup-all
check "set up" 0 "$RC"
contains "the login asks for every scope" "--scopes gist,project,repo,workflow" "$(cat "$STUB_DIR/login.log" 2>/dev/null)"
key="$setup_home/.ssh/github_oss"
check "the real ssh-keygen made the key, through askpass" "yes" "$([ -f "$key" ] && echo yes)"
check "  with the given passphrase" "opened" \
    "$(if ssh-keygen -y -P 'a test passphrase' -f "$key" >"$work/pub.out" 2>"$work/pub.err"; then echo opened; else echo refused; fi)"
check "  and not without one" "refused" \
    "$(if ssh-keygen -y -P '' -f "$key" >"$work/pub.out" 2>"$work/pub.err"; then echo opened; else echo refused; fi)"

contains "  and it was uploaded as the account" "tok-bob ssh-key add $key.pub" "$(cat "$STUB_DIR/upload.log" 2>/dev/null)"
contains "the key is verified" "SSH verified: oss → bob" "$OUT"
contains "gh is switched back to the account it started on" "--user alice" "$SWITCHES"
contains "  and says so" "gh is back on alice" "$OUT"

# E26, E27: the wrapper execs the command, so a TERM sent to the wrapper reaches the command,
# which ends the login and puts gh's active account back.
echo "== gh-account-setup.bash: a TERM to the wrapper during the login"
rm -f "$STUB_DIR/switch.log" "$STUB_DIR/login-started"
status_json alice alice >"$STUB_DIR/status.json"
: >"$STUB_DIR/login-hangs"
HOME="$setup_home" XDG_CACHE_HOME="$cache_home" LOCALHOST_YML="$setup_yml" \
    SCOPES_FILE="$FIXTURE_REPO/vars/github-required-scopes.yml" GITHUB_SSH_PASSPHRASE='a test passphrase' \
    "$SETUP" --setup-all >"$work/term.out" 2>&1 </dev/null &
setup_pid=$!
waited=0
while [ ! -f "$STUB_DIR/login-started" ] && [ "$waited" -lt 1200 ] && kill -0 "$setup_pid" 2>/dev/null; do
    sleep 0.1
    waited=$((waited + 1))
done
kill -TERM "$setup_pid"
wait "$setup_pid" && RC=0 || RC=$?
rm -f "$STUB_DIR/login-hangs"
check "the login was under way" "yes" "$([ -f "$STUB_DIR/login-started" ] && echo yes)"
check "the run ends as a TERM does" 143 "$RC"
contains "gh is switched back to the account it started on" "--user alice" "$(cat "$STUB_DIR/switch.log" 2>/dev/null)"

# E29: the wrapper's own failures, and the command's status passed back through it.
echo "== gh-account-setup.bash: the wrapper's exits"
setup_case --no-such-flag
check "a usage error comes back through the wrapper" 64 "$RC"
nogo_bin="$work/nogo-bin"
mkdir -p "$nogo_bin"
ln -s "$(command -v bash)" "$nogo_bin/bash"
ln -s "$(command -v dirname)" "$nogo_bin/dirname"
OUT="$(PATH="$nogo_bin" "$SETUP" --check 2>&1)" && RC=0 || RC=$?
check "no go is exit 2" 2 "$RC"
contains "  naming the play that installs it" "play-golang.yml" "$OUT"
broken="$work/broken-checkout"
mkdir -p "$broken/scripts/lib" "$broken/src-go/cmd/gh-account-setup"
cp "$REPO_ROOT/scripts/gh-account-setup.bash" "$broken/scripts/"
cp "$REPO_ROOT/scripts/lib/go-tool.bash" "$broken/scripts/lib/"
printf 'module example.com/broken\n\ngo 1.22\n' >"$broken/src-go/go.mod"
printf 'package main\n\nfunc main() { not go }\n' >"$broken/src-go/cmd/gh-account-setup/main.go"
OUT="$(XDG_CACHE_HOME="$cache_home" "$broken/scripts/gh-account-setup.bash" --check 2>&1)" && RC=0 || RC=$?
check "a command that does not build is exit 2" 2 "$RC"
contains "  and says so" "it did not build" "$OUT"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
