#!/usr/bin/env bash
# Unit-test that run.bash reaches the config repo as the PRIMARY account (run.bash).
#
# <primary>/fedora-desktop-config is private, so only the primary account can see it. gh's
# active account is not trusted to still be the primary by the time the config step runs:
# the gh-<alias> wrappers switch account and then switch to the SAVED default, not back to
# whatever was active. A config-repo call that rode on the active account got a 404 and was
# reported as "No config repo found" for a repo that exists. So every config-repo call
# carries the primary's own token, and a failed existence check that is not a 404 stops the
# run with gh's own words instead of being read as "not there".
#
# The functions under test are extracted with awk and sourced, as the other run.bash gates
# do: run.bash provisions on load and must never be sourced whole. `gh` is a stub on PATH.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
RUN_BASH="${RUN_BASH_UNDER_TEST:-$REPO_ROOT/run.bash}"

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
for fn in info success warning error hl_abort fatal gh_primary config_repo_read config_repo_exists push_config_to_repo hl_pull_config_source; do
    extract "$RUN_BASH" "$fn"
done

RED='' ; GREEN='' ; YELLOW='' ; CYAN='' ; BOLD='' ; NC='' ; CROSS='x' ; CHECK='v' ; ARROW='>' ; INFO='i' ; WARN='!'
export RED GREEN YELLOW CYAN BOLD NC CROSS CHECK ARROW INFO WARN

# ── stubs ─────────────────────────────────────────────────────────────────────
# gh: `auth token --user X` hands out "tok-X" unless $STUB_DIR/no-token exists. `api repos/O/…`
# answers only when GH_TOKEN is "tok-O" (the repo is private to its owner); any other caller
# gets gh's real 404 wording. $STUB_DIR/api-error makes every api call fail with its content
# instead, as an expired token or a network fault does. $STUB_DIR/missing names one path that
# answers 404. Every api call is logged with the token it carried, and a PUT's --input body is
# kept in $STUB_DIR/put-body. A read answers by its --jq filter.
mkdir -p "$work/bin"
cat >"$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
case "$1 $2" in
    "auth token")
        for arg; do last="$arg"; done
        if [ -f "$STUB_DIR/no-token" ]; then echo "no oauth token found for $last" >&2; exit 1; fi
        echo "tok-$last"
        ;;
    "api repos/"*)
        printf '%s %s\n' "${GH_TOKEN:-<none>}" "$*" >>"$STUB_DIR/api.log"
        if [ -f "$STUB_DIR/api-error" ]; then cat "$STUB_DIR/api-error" >&2; exit 1; fi
        owner="${2#repos/}"
        owner="${owner%%/*}"
        if [ "${GH_TOKEN:-}" != "tok-$owner" ]; then
            echo "gh: Not Found (HTTP 404)" >&2
            exit 1
        fi
        if [ -f "$STUB_DIR/missing" ] && [ "$2" = "$(cat "$STUB_DIR/missing")" ] && [ "$3" != "--method" ]; then
            echo "gh: Not Found (HTTP 404)" >&2
            exit 1
        fi
        prev=""
        for arg; do
            if [ "$prev" = "--input" ]; then cp "$arg" "$STUB_DIR/put-body"; fi
            if [ "$prev" = "--jq" ]; then filter="$arg"; fi
            prev="$arg"
        done
        case "${filter:-}" in
            .name) echo "fedora-desktop-config" ;;
            .private) echo "true" ;;
            .sha) echo "sha-1" ;;
            .content) printf 'x: 1\n' | base64 ;;
            ".[].name") printf 'h.yml\nother.yml\n' ;;
        esac
        ;;
    *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
STUB
chmod +x "$work/bin/gh"
STUB_DIR="$work/stub"
mkdir -p "$STUB_DIR"
export STUB_DIR
PATH="$work/bin:$PATH"
export PATH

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
    if grep -qF -- "$needle" <<<"$hay"; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        wanted to find: %s\n        in: %s\n' "$label" "$needle" "$hay" >&2
    fi
}

reset_stub() {
    rm -f "$STUB_DIR/api.log" "$STUB_DIR/api-error" "$STUB_DIR/no-token" "$STUB_DIR/missing" "$STUB_DIR/put-body"
}

# exists <primary> <repo> — config_repo_exists in a subshell; prints "ok" or "failed", then its
# output. GH_TOKEN starts as another account's, as a leftover would.
exists() {
    local out verdict=ok
    out="$(GH_TOKEN=tok-someone-else primary_gh_username="$1" bash -c 'source "$1"; if config_repo_exists "$2"; then echo found; else echo absent; fi' _ "$work/fn.bash" "$2" 2>&1)" || verdict=failed
    printf '%s\n%s' "$verdict" "$out"
}
first_line() { printf '%s\n' "$1" | awk 'NR==1'; }
last_line() { printf '%s\n' "$1" | awk 'END {print}'; }

echo "== config_repo_exists"
reset_stub
OUT="$(exists alice alice/fedora-desktop-config)"
check "the primary's private repo is found" "found" "$(last_line "$OUT")"
check "  asked with the primary's own token" "tok-alice api repos/alice/fedora-desktop-config --jq .name" \
    "$(cat "$STUB_DIR/api.log")"

reset_stub
OUT="$(exists alice bob/fedora-desktop-config)"
check "a repo GitHub answers 404 for is reported as absent, silently" "ok
absent" "$OUT"

reset_stub
printf 'gh: Bad credentials (HTTP 401)\n' >"$STUB_DIR/api-error"
OUT="$(exists alice alice/fedora-desktop-config)"
check "any other failure stops the run" "failed" "$(first_line "$OUT")"
check "  rather than reading as absent" "no" "$(grep -qxE 'found|absent' <<<"$OUT" && echo yes || echo no)"
contains "  with gh's own words" "Bad credentials (HTTP 401)" "$OUT"
contains "  naming the repo" "github.com/alice/fedora-desktop-config" "$OUT"

reset_stub
touch "$STUB_DIR/no-token"
OUT="$(exists alice alice/fedora-desktop-config)"
check "a primary with no token stops the run" "failed" "$(first_line "$OUT")"
check "  rather than reading as absent" "no" "$(grep -qxE 'found|absent' <<<"$OUT" && echo yes || echo no)"
contains "  saying whose token is missing" "could not read alice's gh token" "$OUT"
check "  and never calls the API with someone else's token" "no" \
    "$([ -s "$STUB_DIR/api.log" ] && echo yes || echo no)"

echo "== config_repo_read"
# read_path <path> <jq> — config_repo_read as alice, in the main shell as run.bash calls it.
# Prints "read:<value>" or "absent", and nothing of its own when it stopped the run.
read_path() {
    GH_TOKEN=tok-someone-else primary_gh_username=alice bash -c 'source "$1"; if config_repo_read alice/fedora-desktop-config "$2" "$3"; then echo "read:${config_repo_value}"; else echo absent; fi' _ "$work/fn.bash" "$1" "$2" 2>&1
}
reset_stub
check "a file's field is read into config_repo_value" "read:sha-1" "$(read_path hosts/h.yml .sha)"
contains "  from its contents endpoint" "repos/alice/fedora-desktop-config/contents/hosts/h.yml" "$(cat "$STUB_DIR/api.log")"
reset_stub
echo "repos/alice/fedora-desktop-config/contents/hosts/h.yml" >"$STUB_DIR/missing"
check "a 404 leaves it empty and reads as absent" "absent" "$(read_path hosts/h.yml .sha)"
reset_stub
echo "gh: connection reset" >"$STUB_DIR/api-error"
OUT="$(read_path hosts/h.yml .content)"
check "a network fault stops the run" "no" "$(grep -qE '^(read:|absent)' <<<"$OUT" && echo yes || echo no)"
contains "  with gh's words" "connection reset" "$OUT"

echo "== push_config_to_repo"
# push — push_config_to_repo as alice; its last line is "pushed" when it returned.
push() {
    GH_TOKEN=tok-someone-else primary_gh_username=alice bash -c 'source "$1"; push_config_to_repo "$2" alice/fedora-desktop-config hosts/h.yml h && echo pushed' _ "$work/fn.bash" "$work/local.yml" 2>&1
}
body_field() {
    python3 -c 'import json, sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], "-"))' "$STUB_DIR/put-body" "$1" 2>&1
}
echo "x: 1" >"$work/local.yml"
local_b64="$(base64 -w0 "$work/local.yml")"
reset_stub
OUT="$(push)"
check "the push succeeds" "pushed" "$(last_line "$OUT")"
check "  every call carries the primary's token" "0" "$(awk '$1 != "tok-alice"' "$STUB_DIR/api.log" | wc -l | tr -d ' ')"
check "  the config is not on gh's command line" "no" "$(grep -qF "$local_b64" "$STUB_DIR/api.log" && echo yes || echo no)"
check "  it travels in the request body" "$local_b64" "$(body_field content)"
check "  updating the existing file by its sha" "sha-1" "$(body_field sha)"
check "  with the commit message" "Update config from h" "$(body_field message)"
reset_stub
echo "repos/alice/fedora-desktop-config/contents/hosts/h.yml" >"$STUB_DIR/missing"
OUT="$(push)"
check "a first save creates the file" "pushed" "$(last_line "$OUT")"
check "  with no sha" "-" "$(body_field sha)"
reset_stub
echo "gh: Bad credentials (HTTP 401)" >"$STUB_DIR/api-error"
OUT="$(push)"
check "a failed sha lookup stops the save" "no" "$(grep -qx pushed <<<"$OUT" && echo yes || echo no)"
check "  before anything is uploaded" "no" "$([ -e "$STUB_DIR/put-body" ] && echo yes || echo no)"

echo "== hl_pull_config_source (headless)"
reset_stub
pull_out="$(GH_TOKEN=tok-someone-else primary_gh_username=alice HEADLESS=true bash -c 'source "$1"; hl_pull_config_source "$2" hosts/h.yml' _ "$work/fn.bash" "$work/pulled.yml" 2>&1)"
check "the headless pull writes the saved config" "x: 1" "$(cat "$work/pulled.yml" 2>&1)"
check "  reading as the primary" "0" "$(awk '$1 != "tok-alice"' "$STUB_DIR/api.log" | wc -l | tr -d ' ')"
contains "  and says so" "pulled config hosts/h.yml" "$pull_out"

echo "== the config step's menus, on a machine with no saved config"
# The real block from run.bash: from the local-config flag, computed once before the existence
# check, to the end of the configuration menu. Answers come on stdin; promptChoice takes its
# default at end of input.
awk '/^_has_local_config=false$/ {p = 1} p {print} /^fi  # end: the configuration menu/ {exit}' "$RUN_BASH" >"$work/menu.bash"
check "the menu block is found in run.bash" "yes" "$([ -s "$work/menu.bash" ] && grep -q 'end: the configuration menu' "$work/menu.bash" && echo yes || echo no)"
: >"$work/menu-fn.bash"
for fn in promptChoice backup_config; do
    awk -v fn="$fn" '$0 ~ "^" fn "\\(\\) ?\\{" {p=1} p {print} p && /^\}/ {exit}' "$RUN_BASH" >>"$work/menu-fn.bash"
done
# The block's probes are probe_yes calls; run.bash sources the helper before the config step.
cat "$(dirname "$RUN_BASH")/scripts/lib/probe-status.bash" >>"$work/menu-fn.bash"
# menu <answers> <local config: yes|no> — runs the block as alice on host "thisbox", whose
# hosts/thisbox.yml does not exist; the repo also holds hosts/h.yml and hosts/other.yml.
menu() {
    local home="$work/menu-home"
    rm -rf "$home"
    mkdir -p "$home"
    if [ "$2" = yes ]; then
        printf 'github_accounts:\n  a: alice\n' >"$home/localhost.yml"
    fi
    reset_stub
    echo "repos/alice/fedora-desktop-config/contents/hosts/thisbox.yml" >"$STUB_DIR/missing"
    printf '%b' "$1" | (cd "$home" && GH_TOKEN=tok-someone-else primary_gh_username=alice bash -c '
        source "$1"; source "$2"
        localhost_yml="$PWD/localhost.yml" config_repo=alice/fedora-desktop-config
        config_hostname=thisbox config_host_path=hosts/thisbox.yml
        has_config_repo=false has_remote_config=false raw_content="" config_source_label=""
        source "$3"
        echo "settled=${_config_settled:-false}"
    ' _ "$work/fn.bash" "$work/menu-fn.bash" "$work/menu.bash" 2>&1)
}
OUT="$(menu '' yes)"
check "with a local config, Enter adds this machine as a new host" "yes" "$(grep -qF "Added new host 'thisbox'" <<<"$OUT" && echo yes || echo no)"
check "  offering it first, by name" "yes" "$(grep -qF "1) Add new host 'thisbox'" <<<"$OUT" && echo yes || echo no)"
check "  saving the local config as hosts/thisbox.yml" "$(base64 -w0 "$work/menu-home/localhost.yml")" "$(body_field content)"
check "  and the second menu does not ask again" "no" "$(grep -qF 'How would you like to configure this system?' <<<"$OUT" && echo yes || echo no)"
OUT="$(menu '2\n' yes)"
check "choosing another machine starts from its config" "yes" "$(grep -qF 'Using config from h' <<<"$OUT" && echo yes || echo no)"
check "  saying it copies that machine's settings" "yes" "$(grep -qF "Start from h's saved config (copies that machine's settings here)" <<<"$OUT" && echo yes || echo no)"
check "  without saving anything" "no" "$([ -e "$STUB_DIR/put-body" ] && echo yes || echo no)"
check "  and the second menu still runs" "yes" "$(grep -qF 'How would you like to configure this system?' <<<"$OUT" && echo yes || echo no)"
OUT="$(menu '' no)"
check "with no local config, there is nothing to add" "no" "$(grep -qF 'Add new host' <<<"$OUT" && echo yes || echo no)"
check "  the legacy file is named as such" "yes" "$(grep -qF '3) Start from the legacy shared localhost.yml' <<<"$OUT" && echo yes || echo no)"
check "  and Enter skips (option 4)" "yes" "$(grep -qF '4) Skip' <<<"$OUT" && grep -qF 'Skipping saved config' <<<"$OUT" && echo yes || echo no)"
check "  saving nothing" "no" "$([ -e "$STUB_DIR/put-body" ] && echo yes || echo no)"

echo "== the probe helper's source line, in a checkout without the helper"
# The real lines from run.bash: from the probe_yes comment to the stop after the source. A
# checkout whose ref predates scripts/lib/probe-status.bash (a pinned RUN_BASH_GIT_REF) has no
# helper to source.
awk '/^# probe_yes \(#719\)/ {p = 1} p {print} /_PROBE_STATUS_LOADED/ {s = 1} p && s && /exit 1; }$/ {exit}' "$RUN_BASH" >"$work/source-line.bash"
check "the source line is found in run.bash" "yes" "$(grep -q '_PROBE_STATUS_LOADED' "$work/source-line.bash" && echo yes || echo no)"
# source_line <home> — runs the lines with that home; prints the exit status, then the output.
source_line() {
    local out rc=0
    out="$(HOME="$1" bash -c 'set -euo pipefail; source "$1"; echo LOADED' _ "$work/source-line.bash" 2>&1)" || rc=$?
    printf '%s\n%s' "$rc" "$out"
}
mkdir -p "$work/helper-home/Projects/fedora-desktop/scripts/lib" "$work/no-helper-home/Projects/fedora-desktop"
cp "$(dirname "$RUN_BASH")/scripts/lib/probe-status.bash" "$work/helper-home/Projects/fedora-desktop/scripts/lib/"
OUT="$(source_line "$work/helper-home")"
check "with the helper, the run goes on" "0 LOADED" "$(first_line "$OUT") $(last_line "$OUT")"
OUT="$(source_line "$work/no-helper-home")"
check "without it, the run stops" "1" "$(first_line "$OUT")"
check "  saying the checkout does not have the helper yet, on one line" "1" \
    "$(grep -c 'this checkout does not have scripts/lib/probe-status.bash yet' <<<"$OUT")"
check "  naming a pinned RUN_BASH_GIT_REF as the likely cause, on that line" "yes" \
    "$(last_line "$OUT" | grep -qF 'RUN_BASH_GIT_REF' && echo yes || echo no)"
# A helper that is there but does not load: one whose first command fails, and one that never
# sets its sentinel (a damaged or older file). Neither is a missing file.
for broken in 'return 1' ':'; do
    mkdir -p "$work/broken-home/Projects/fedora-desktop/scripts/lib"
    printf '# shellcheck shell=bash\n%s\n' "$broken" >"$work/broken-home/Projects/fedora-desktop/scripts/lib/probe-status.bash"
    OUT="$(source_line "$work/broken-home")"
    check "with a helper that does not load ($broken), the run stops" "1" "$(first_line "$OUT")"
    LAST="$(last_line "$OUT")"
    check "  saying the helper is there but did not load, on one line" "yes" \
        "$([[ $LAST == *'is in this checkout but did not load'* ]] && echo yes || echo no)"
    check "  suggesting it is damaged or out of date, on that line" "yes" \
        "$([[ $LAST == *'damaged or out of date'* ]] && echo yes || echo no)"
    check "  never saying the checkout does not have it" "0" \
        "$(grep -c 'does not have scripts/lib/probe-status.bash' <<<"$OUT")"
    check "  nor blaming a pinned RUN_BASH_GIT_REF" "0" "$(grep -c 'RUN_BASH_GIT_REF' <<<"$OUT")"
done

echo "== run.bash: the wiring"
# Turned round, so a new spelling cannot slip past: EVERY `api … repos/` line, whatever runs it,
# whatever flags come first and however the repo is quoted, must be gh_primary, or the
# account-choice probe that hands each account its own token.
check "every repos/ API call carries a named account's token" "" "$(grep -nE '(^|[^[:alnum:]_])api([[:space:]]|$).*repos/' "$RUN_BASH" | grep -vE 'gh_primary api |GH_TOKEN="[$]token" gh api ')"
check "no gh repo subcommand runs outside a printed hint" "" "$(awk '{ line = $0; gsub(/"[^"]*"/, "", line); if (line ~ /(^|[^[:alnum:]_-])(gh|GH_REPO[}]?|gh-[a-z]+)[[:space:]]+repo[[:space:]]/) print NR ": " $0 }' "$RUN_BASH")"
check "no file content is passed to gh as an argument" "" "$(grep -nE -- '--(field|raw-field|f|F)[[:space:]]+"?content=' "$RUN_BASH")"
check "the config step asks config_repo_exists" "yes" "$(grep -qE '^if config_repo_exists "[$]config_repo"; then' "$RUN_BASH" && echo yes || echo no)"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
