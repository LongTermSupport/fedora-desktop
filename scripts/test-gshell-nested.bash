#!/usr/bin/env bash
# test-gshell-nested.bash — files/home/.local/bin/gshell-nested stops when a command it reads
# an answer from fails, rather than reading the failure as an answer (issue #719).
#
# The real script is run with stand-in commands first on PATH: ps and pgrep (the listing of
# nested sessions already running), bc (the window size) and dbus-run-session (the launch,
# which records what it was asked to start and returns at once).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="${REPO_ROOT}/files/home/.local/bin/gshell-nested"
TMPROOT="$(mktemp -d)"
trap 'rm -rf "${TMPROOT}"' EXIT
PASSED=0
FAILED=0

check() {
    if [[ "$2" == "$3" ]]; then
        printf 'PASS: %s\n' "$1"
        PASSED=$((PASSED + 1))
    else
        printf 'FAIL: %s\n  expected: %s\n  got:      %s\n' "$1" "$3" "$2"
        FAILED=$((FAILED + 1))
    fi
}
has() { if [[ "$1" == *"$2"* ]]; then echo yes; else echo no; fi; }

mkdir -p "${TMPROOT}/bin"
# ps and pgrep print STUB_LIST (ps under an `aux` header) and exit with STUB_LIST_RC.
cat >"${TMPROOT}/bin/ps" <<'EOF'
#!/usr/bin/env bash
[[ ${STUB_LIST_RC:-0} -eq 0 ]] && echo "USER PID %CPU %MEM VSZ RSS TTY STAT START TIME COMMAND"
[[ -n ${STUB_LIST:-} ]] && echo "user ${STUB_LIST} 0.0 0.0 1 1 ? S 00:00 0:00 gnome-shell --nested --wayland"
exit "${STUB_LIST_RC:-0}"
EOF
cat >"${TMPROOT}/bin/pgrep" <<'EOF'
#!/usr/bin/env bash
[[ -n ${STUB_LIST:-} ]] && echo "${STUB_LIST}"
if [[ -n ${STUB_LIST:-} ]]; then exit 0; fi
exit "${STUB_PGREP_RC:-1}"
EOF
# bc evaluates the one expression on its stdin, or fails with STUB_BC_RC and prints nothing.
cat >"${TMPROOT}/bin/bc" <<'EOF'
#!/usr/bin/env bash
expr=$(cat)
[[ ${STUB_BC_RC:-0} -ne 0 ]] && exit "${STUB_BC_RC}"
awk "BEGIN { printf \"%.2f\n\", ${expr#scale=2; } }"
EOF
cat >"${TMPROOT}/bin/dbus-run-session" <<'EOF'
#!/usr/bin/env bash
printf '%s %s\n' "${MUTTER_DEBUG_DUMMY_MODE_SPECS}" "$*" >>"${STUB_LAUNCHED}"
EOF
chmod +x "${TMPROOT}/bin/"*

# run ARG...: run the script with the stand-ins; sets OUT (stdout and stderr), RC and LAUNCHED.
run() {
    export STUB_LAUNCHED="${TMPROOT}/launched"
    : >"${STUB_LAUNCHED}"
    RC=0
    OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash "${SCRIPT}" "$@" 2>&1)" || RC=$?
    LAUNCHED="$(<"${STUB_LAUNCHED}")"
}

echo "== no nested session running: it launches at the size asked for"
run --res 1280 720
check "exit 0" "${RC}" "0"
check "launches the nested shell at 1280x720" "${LAUNCHED}" "1280x720 -- gnome-shell --nested --wayland"

echo "== the listing of running sessions fails: it stops, and launches nothing"
STUB_LIST_RC=1 STUB_PGREP_RC=2 run --res 1280 720
check "a non-zero exit" "$([[ ${RC} -ne 0 ]] && echo yes || echo no)" "yes"
check "nothing is launched" "${LAUNCHED}" ""

echo "== a nested session is running: it is named and signalled before the launch"
STUB_LIST=99999999 run --res 1280 720
check "exit 0" "${RC}" "0"
check "names the session it kills" "$(has "${OUT}" "killing: 99999999")" "yes"
check "then launches" "${LAUNCHED}" "1280x720 -- gnome-shell --nested --wayland"

echo "== the default size, scaled by bc"
run
check "exit 0" "${RC}" "0"
check "launches at 85% of 2560x1600" "${LAUNCHED}" "2176x1360 -- gnome-shell --nested --wayland"

echo "== bc fails: it stops, never launching a window of no size"
STUB_BC_RC=1 run
check "a non-zero exit" "$([[ ${RC} -ne 0 ]] && echo yes || echo no)" "yes"
check "nothing is launched" "${LAUNCHED}" ""

printf '\npassed: %d failed: %d\n' "${PASSED}" "${FAILED}"
[[ ${FAILED} -eq 0 ]]
