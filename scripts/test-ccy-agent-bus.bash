#!/usr/bin/env bash
# Unit-test the entrypoint's agent team bus step (Plan 00161 DESIGN.md section 5.3).
#
# WHY THIS TEST EXISTS. A ccy session's teams come only from the host (Plan 00203
# SPEC-hot-control.md H2): the launcher passes TEAMCHAT_MEMBERSHIP (v2), and nothing the session
# can write may choose a team or seat, so the entrypoint refuses to start when the project's
# ccy.env (tracked) or ccy.env.local sets, changes or unsets any TEAMCHAT_* variable (D62), and
# otherwise execs ccy-start-claude, which builds the session's command (src-go/internal/ccystart,
# which also refuses every v1 launch). The test cuts the real PROJECT-ENV block and the real tail
# (from the AGENT-BUS marker to the end) out of entrypoint.sh, points their paths at a throwaway
# tree, and replaces exec with a printer. The last cases hold the image and its play to carrying
# no v1 kit (Plan 00282 Task 1.4).
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
CCY_DIR="$REPO_ROOT/files/var/local/claude-yolo"
ENTRYPOINT="$CCY_DIR/entrypoint.sh"
# The image's build-context staging and build are in tasks/claude-yolo-image.yml, which
# play-claude-yolo.yml and play-claude-code-consumer.yml import (Plan 00233).
PLAY="$REPO_ROOT/tasks/claude-yolo-image.yml"

# The caller's own bus variables must not leak into the cases.
unset "${!PINGBUS_@}" "${!TEAMCHAT_@}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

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
        if [ -s "$work/step.err" ]; then
            echo "        stderr: $(cat "$work/step.err")"
        fi
    fi
}
yes_no() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}

echo "=== the steps under test ==="
image="$work/image/agent-bus"

ccy="$work/ccy"
bin="$work/bin"
# The v1 membership mount the tail once read; redirected so no fixed path is left.
desired="$work/run-ccy-membership"
mkdir -p "$ccy" "$bin" "$desired"
step="$work/step.bash"
{
    awk '/^# >>> PROJECT-ENV/ { on = 1; next } /^# <<< PROJECT-ENV/ { on = 0 } on' "$ENTRYPOINT"
    awk '/^# >>> AGENT-BUS/ { on = 1 } on' "$ENTRYPOINT"
} | awk -v ccy="$ccy" -v image="$image" -v link="$bin/pingbus" -v desired="$desired" -v home="$work/session-home" '{
    gsub("/opt/claude-yolo/optional/agent-bus", image)
    gsub("/usr/local/bin/pingbus", link)
    gsub("/workspace/.claude/ccy", ccy)
    gsub("/run/ccy/membership", desired)
    gsub("/tmp/pingbus-home", home)
    print
}' >"$step"
check "the PROJECT-ENV block is there" "yes" "$(yes_no grep -q "for _ccy_env_file in" "$step")"
check "the AGENT-BUS block is there" "yes" "$(yes_no grep -q '^# <<< AGENT-BUS' "$step")"
check "every image path was redirected" "0" "$(grep -c '/opt/claude-yolo/optional\|/usr/local/bin/pingbus\|/run/ccy/membership\|/tmp/pingbus-home' "$step")"
# The tail's one exec hands the session's command to ccy-start-claude; a second would be a path
# that skips it.
check "the tail ends in the exec of ccy-start-claude" 'exec /usr/local/bin/_ccy-start-claude "$@"' \
    "$(grep '^ *exec ' "$step")"

# A function named exec takes precedence over the builtin, so the tail's exec prints what the
# session would get instead of replacing the shell. The variables are read in a child, so
# only exported values count, as they would for the session.
cat >"$work/exec-stub.bash" <<STUB
exec() {
    local IFS='|'
    printf '%s\0' "\$@" >"$work/argv.bin"
    printf 'argv=%s\n' "\$*"
    printf 'membership=%s\n' "\$(bash -c 'printf %s "\${PINGBUS_MEMBERSHIP-unset}"')"
    printf 'teamchat=%s\n' "\$(bash -c 'printf %s "\${TEAMCHAT_MEMBERSHIP-unset}"')"
    bash -c 'printf %s "\${CCY_CLAUDE_WRAPPER-unset}"' >"$work/wrapper.seen"
    printf 'home=%s\n' "\$(bash -c 'printf %s "\${PINGBUS_HOME-unset}"')"
    printf 'teams=%s\n' "\$(bash -c 'printf %s "\${PINGBUS_TEAMS-unset}"')"
    if [ -L "$bin/pingbus" ]; then printf 'link=%s\n' "\$(readlink "$bin/pingbus")"; else printf 'link=none\n'; fi
    builtin exit 0
}
STUB

# run_step <wrapper|-|+> <args...>: the stub's lines joined with ';', or "rc=<n>" when the
# step refused. "-" is `ccy --no-supervise` (no wrapper from the host, CCY_NO_SUPERVISOR=1);
# "+" forwards neither, so the project's ccy.env or the default decides. Inherits the
# caller's environment, which is where the launcher's -e variables would be. PROJECT-ENV
# announces each file it sources on stdout; anything else there lands in the result and
# fails the exact comparisons.
run_step() {
    local wrapper="$1" out rc
    shift
    rm -f "$bin/pingbus"
    out=$(
        exec 2>"$work/step.err"
        if [ "$wrapper" = "-" ]; then
            unset CCY_CLAUDE_WRAPPER
            export CCY_NO_SUPERVISOR=1
        elif [ "$wrapper" = "+" ]; then
            unset CCY_CLAUDE_WRAPPER CCY_NO_SUPERVISOR
        else
            export CCY_CLAUDE_WRAPPER="$wrapper"
        fi
        HOME="$work/home" bash -e -c '. "$1"; shift; set -- "$@"; . "$0"' "$step" "$work/exec-stub.bash" "$@"
    )
    rc=$?
    if [ "$rc" -ne 0 ]; then
        printf 'rc=%s' "$rc"
    else
        printf '%s\n' "$out" | grep -v '^Sourcing project ccy env: ' | paste -sd';'
    fi
}
err_has() { yes_no grep -qF -- "$1" "$work/step.err"; }

# env_files <ccy.env text> <ccy.env.local text>: write the project's env files; an empty
# text means no file.
env_files() {
    rm -f "$ccy/ccy.env" "$ccy/ccy.env.local"
    if [ -n "$1" ]; then printf '%s\n' "$1" >"$ccy/ccy.env"; fi
    if [ -n "$2" ]; then printf '%s\n' "$2" >"$ccy/ccy.env.local"; fi
}

# step_with <ccy.env text> <ccy.env.local text> [VAR=value from the launcher...]: run the
# step with no supervisor and the command `claude`.
step_with() {
    env_files "$1" "$2"
    shift 2
    (
        for assignment in "$@"; do
            export "${assignment?}"
        done
        run_step - claude
    )
}

mkdir -p "$work/home"
START="/usr/local/bin/_ccy-start-claude|claude"
PLAIN_ENV="membership=off;teamchat=unset;home=unset;teams=unset;link=none"
export PINGBUS_MEMBERSHIP=off
env_files "" ""
check "no env files: the command goes to ccy-start-claude untouched" \
    "argv=$START|--dangerously-skip-permissions;$PLAIN_ENV" "$(run_step + claude --dangerously-skip-permissions)"
check "the launcher's variables reach it" "argv=$START;membership=off;teamchat=/run/teamchat/membership;home=unset;teams=unset;link=none" \
    "$(step_with '' '' TEAMCHAT_MEMBERSHIP=/run/teamchat/membership)"
env_files 'CCY_CLAUDE_WRAPPER="python3 /x.py --"' ''
check "a wrapper ccy.env sets without export reaches it" "python3 /x.py --" \
    "$(run_step + claude >/dev/null; cat "$work/wrapper.seen")"
env_files "" ""

echo "=== a bus variable set, changed or unset by ccy.env or ccy.env.local: refused ==="

# The v1 variables are no longer the entrypoint's: ccy-start-claude refuses every v1 launch.
check "PINGBUS_SEATS set by the tracked ccy.env: left to ccy-start-claude" \
    "argv=$START;$PLAIN_ENV" "$(step_with 'export PINGBUS_SEATS=dev1@team-a' '')"
check "PINGBUS_MEMBERSHIP unset by ccy.env: left to ccy-start-claude" \
    "argv=$START;membership=unset;teamchat=unset;home=unset;teams=unset;link=none" "$(step_with 'unset PINGBUS_MEMBERSHIP' '')"
check "TEAMCHAT_MEMBERSHIP set by ccy.env.local" "rc=1" \
    "$(step_with '' 'export TEAMCHAT_MEMBERSHIP=/run/teamchat/membership')"
check "  named in the refusal" "yes" "$(err_has "TEAMCHAT_MEMBERSHIP")"
check "TEAMCHAT_MEMBERSHIP unset by the tracked ccy.env" "rc=1" \
    "$(step_with 'unset TEAMCHAT_MEMBERSHIP' '' TEAMCHAT_MEMBERSHIP=/run/teamchat/membership)"
check "a TEAMCHAT_ name changed by ccy.env.local" "rc=1" \
    "$(step_with '' 'export TEAMCHAT_X=2' TEAMCHAT_X=1)"

echo "=== the image and its play carry no v1 kit (Plan 00282 Task 1.4) ==="

: >"$work/step.err"

check "the builder stage builds no v1 program" "no" \
    "$(yes_no grep -qE 'helpers\.pingbus\.bundle|cmd/pingbus-status-line|/out/optional/agent-bus' "$CCY_DIR/Dockerfile")"
check "the image links no v1 program" "no" "$(yes_no grep -qF '/usr/local/bin/pingbus' "$CCY_DIR/Dockerfile")"
check "the build fails if the context still holds the v1 kit" "yes" \
    "$(yes_no grep -qF 'if [ -e /opt/claude-yolo/optional/agent-bus ]; then' "$CCY_DIR/Dockerfile")"
check "the image copies the builder's optional/ over the context's" "yes" \
    "$(yes_no grep -qxF 'COPY --from=ccy-builder /out/optional/ /opt/claude-yolo/optional/' "$CCY_DIR/Dockerfile")"
check "the play stages nothing of the v1 kit" "no" \
    "$(yes_no grep -qF 'files/opt/claude-yolo/optional/agent-bus' "$PLAY")"
check "the play removes the v1 kit from the context" "yes" \
    "$(yes_no awk '/path: \/opt\/claude-yolo\/optional\/agent-bus$/ { p = 1 } p && /state: absent/ { f = 1 } END { exit !f }' "$PLAY")"
check "ccy-start-claude carries no v1 kit path" "no" \
    "$(yes_no grep -qE 'optional/agent-bus|pingbus-home|/usr/local/bin/pingbus' "$REPO_ROOT/src-go/internal/ccystart/ccystart.go")"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
