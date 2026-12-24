#!/usr/bin/env bash
# test-probe-lib.bash — scripts/lib/probe.bash tells a probe's "no" from its own failure.
#
# A probe's documented "no" code returns 1 and the script goes on; 0 returns 0; any other status,
# a signal included, stops the calling script with a message on stderr, also where set -e does
# not apply (if, while, ||, &&, a script without errexit) and from a subshell or command
# substitution. Each case is a small child script that sources the library by the one line a
# checkout-run script uses, against a stub probe that exits with the status and writes the text
# it is told to.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LIB="${REPO_ROOT}/scripts/lib/probe.bash"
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

# The stub probe: stub CODE [STDERR-TEXT [STDOUT-TEXT]]; CODE "TERM" kills the stub itself.
mkdir -p "${TMPROOT}/bin" "${TMPROOT}/run/lib" "${TMPROOT}/nolib"
cat >"${TMPROOT}/bin/stub" <<'EOF'
#!/usr/bin/env bash
[[ -n "${3:-}" ]] && printf '%s\n' "$3"
[[ -n "${2:-}" ]] && printf '%s\n' "$2" >&2
[[ "$1" == TERM ]] && kill -TERM "$$"
exit "$1"
EOF
chmod +x "${TMPROOT}/bin/stub"
ln -s "${LIB}" "${TMPROOT}/run/lib/probe.bash"
SOURCE_LINE="$(cat <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/lib/probe.bash" || { echo "probe.bash missing" >&2; exit 1; }
EOF
)"

# run DIR [BODY]: run BODY (or stdin) as a script in DIR after its options (PRELUDE, by default
# errexit, nounset and pipefail) and the source line; sets OUT, ERR and RC.
run() {
    local body
    if [[ $# -ge 2 ]]; then body="$2"; else body="$(cat)"; fi
    printf '#!/usr/bin/env bash\n%s\n%s\n%s\n' "${PRELUDE:-set -euo pipefail}" "${SOURCE_LINE}" "${body}" >"$1/child.bash"
    RC=0
    if [[ -n "${IGNORE_TERM_ON_ENTRY:-}" ]]; then
        OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash -c 'trap "" TERM; exec bash "$0"' "$1/child.bash" 2>"${TMPROOT}/err")" || RC=$?
    else
        OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash "$1/child.bash" 2>"${TMPROOT}/err")" || RC=$?
    fi
    ERR="$(<"${TMPROOT}/err")"
}
case_in() { run "${TMPROOT}/run" "$@"; }
has() { if [[ "$1" == *"$2"* ]]; then echo yes; else echo no; fi; }
stopped() {
    if [[ ${RC} -ne 0 && ${OUT} != *after* ]]; then echo stopped; else echo "went on (status ${RC}, stdout '${OUT}')"; fi
}

case_in 'if probe_ok 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "the no code returns 1 and the script goes on" "${RC}:${OUT}" "0:no
after"

case_in 'if probe_ok 1 stub 0; then echo yes; else echo "no"; fi; echo after'
check "a yes returns 0" "${RC}:${OUT}" "0:yes
after"

case_in 'probe_ok 1 stub 0 "" payload; echo after'
check "the probe's stdout passes through; the helper adds none" "${RC}:${OUT}" "0:payload
after"

case_in 'if probe_ok 1,3 stub 3; then echo yes; else echo "no"; fi; echo after'
check "any listed code is a no" "${RC}:${OUT}" "0:no
after"

case_in 'probe_ok 1 stub 2 "cannot look"; echo after'
check "another code stops the script" "$(stopped)" stopped
check "the message names the command" "$(has "${ERR}" stub)" yes
check "the message names the status" "$(has "${ERR}" "status 2")" yes
check "the message carries the probe's stderr" "$(has "${ERR}" "cannot look")" yes

case_in 'probe_ok 1 stub TERM; echo after'
check "a probe killed by TERM stops the script" "$(stopped)" stopped
check "the message names the signal" "$(has "${ERR}" "signal TERM")" yes

case_in 'probe_ok 1 timeout --preserve-status -s TERM 0.2 sleep 5; echo after'
check "a timeout -s TERM child stops the script" "$(stopped)" stopped

case_in 'probe_ok 1 timeout 0.2 sleep 5; echo after'
check "a timeout that expires (124) stops the script" "$(stopped)" stopped

case_in 'probe_ok 1 no-such-command-here; echo after'
check "a probe that cannot start (127) stops the script" "$(stopped)" stopped

case_in 'if probe_ok 1 stub 2; then echo yes; else echo "no"; fi; echo after'
check "inside if, a failure still stops" "$(stopped)" stopped

case_in 'probe_ok 1 stub 2 || answer=no; echo after'
check "inside ||, a failure still stops" "$(stopped)" stopped

case_in 'probe_ok 1 stub 2 && echo yes; echo after'
check "inside &&, a failure still stops" "$(stopped)" stopped

case_in 'while probe_ok 1 stub 2; do break; done; echo after'
check "inside while, a failure still stops" "$(stopped)" stopped

PRELUDE=':' case_in 'probe_ok 1 stub 2; echo after'
check "in a script without errexit, a failure still stops" "$(stopped)" stopped

case_in <<'EOF'
trap "echo exit-trap-ran >&2" EXIT; x=$(probe_ok 1 stub 2) || x=""; echo "after${x}"
EOF
check "in a command substitution, a failure stops the whole script" "$(stopped)" stopped
check "the script's EXIT trap still runs" "$(has "${ERR}" exit-trap-ran)" yes

case_in '( probe_ok 1 stub 2 ) || answer=no; echo after'
check "in a subshell, a failure stops the whole script" "$(stopped)" stopped

case_in 'if probe_ok 1 -e "^thing not found$" stub 1 "thing not found"; then echo yes; else echo "no"; fi; echo after'
check "a no code with the probe's own words is a no" "${RC}:${OUT}" "0:no
after"

case_in 'probe_ok 1 -e "^thing not found$" stub 1 "sudo: a password is required" || answer=no; echo after'
check "a no code with a carrier's words stops the script" "$(stopped)" stopped
check "that message carries the carrier's words" "$(has "${ERR}" "a password is required")" yes

case_in 'probe_ok 1 -e "not found" stub 1 "sudo: sudo: command not found" || answer=no; echo after'
check "the ERE must match the whole stderr, not a part of it" "$(stopped)" stopped

case_in 'if probe_ok 1 -e "^$" stub 1; then echo yes; else echo "no"; fi; echo after'
check "an ERE of ^\$ takes a silent no code as a no" "${RC}:${OUT}" "0:no
after"

case_in <<'EOF'
if probe_ok 1 -e "not found" bash -c '[[ $LC_ALL == C ]] || exit 7; echo not found >&2; exit 1'; then echo yes; else echo "no"; fi; echo after
EOF
check "the ERE is matched in the C locale" "${RC}:${OUT}" "0:no
after"

case_in <<'EOF'
probe_capture got 1 stub 0 "" "one two"; echo "rc=$? got=${got}"
EOF
check "probe_capture sets the variable on a yes" "${RC}:${OUT}" "0:rc=0 got=one two"

case_in <<'EOF'
got=old; if probe_capture got 3 stub 3 "" inactive; then echo yes; else echo "no got=${got}"; fi; echo after
EOF
check "probe_capture sets the variable on a no" "${RC}:${OUT}" "0:no got=inactive
after"

case_in <<'EOF'
got=old; probe_capture got 1 stub 2 "" partial || answer=no; echo "after ${got}"
EOF
check "probe_capture stops on a failure" "$(stopped)" stopped

case_in <<'EOF'
readonly got=old; probe_capture got 1 stub 0 "" new && echo "yes ${got}"; echo after
EOF
check "probe_capture stops when it cannot set the variable" "$(stopped)" stopped

PRELUDE="set -euo pipefail; trap '' TERM" case_in 'echo after'
check "the library refuses to load where TERM is ignored" "$(stopped)" stopped
check "and says why" "$(has "${ERR}" "TERM is ignored")" yes

IGNORE_TERM_ON_ENTRY=1 case_in 'echo after'
check "the library refuses to load where TERM was ignored on entry" "$(stopped)" stopped

case_in 'probe_capture "bad name" 1 stub 0; echo after'
check "probe_capture refuses a bad variable name" "$(stopped)" stopped

case_in 'probe_ok 0 stub 0; echo after'
check "0 as a no code is refused" "$(stopped)" stopped

case_in 'probe_ok x stub 1; echo after'
check "a no code that is not a number is refused" "$(stopped)" stopped

case_in 'probe_ok 1; echo after'
check "no command is refused" "$(stopped)" stopped

run "${TMPROOT}/nolib" 'echo after'
check "a missing library stops at the source line" "$(stopped)" stopped
check "and says so" "$(has "${ERR}" "probe.bash missing")" yes

printf '\npassed: %d   failed: %d\n' "${PASSED}" "${FAILED}"
if [[ "${FAILED}" -gt 0 ]]; then
    printf 'test-probe-lib: FAILED\n'
    exit 1
fi
printf 'test-probe-lib: PASSED\n'
