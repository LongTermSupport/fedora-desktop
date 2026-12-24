#!/usr/bin/env bash
# test-probe-status-lib.bash — scripts/lib/probe-status.bash tells a probe's "no" from its own
# failure without signalling $$, so it loads where $$ is someone else's shell (issue #719).
#
# probe_yes NO_CODE COMMAND: the probe's 0 returns 0 (yes), its NO_CODE returns 1 (no), any
# other status or a signal death stops the calling shell with an exit. Each case is a small
# child script that loads the library by the source line a caller uses, against a stub probe.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LIB="${REPO_ROOT}/scripts/lib/probe-status.bash"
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

# The stub probe: stub CODE; CODE "TERM" kills the stub itself.
mkdir -p "${TMPROOT}/bin" "${TMPROOT}/run/lib" "${TMPROOT}/nolib" "${TMPROOT}/old/lib" "${TMPROOT}/bad/lib" "${TMPROOT}/cut/lib"
cat >"${TMPROOT}/bin/stub" <<'EOF'
#!/usr/bin/env bash
[[ "$1" == TERM ]] && kill -TERM "$$"
exit "$1"
EOF
chmod +x "${TMPROOT}/bin/stub"
ln -s "${LIB}" "${TMPROOT}/run/lib/probe-status.bash"
# An older checkout: the file is there, the function is not.
printf '# shellcheck shell=bash\n' >"${TMPROOT}/old/lib/probe-status.bash"
# A file that fails to load.
printf '# shellcheck shell=bash\nreturn 1\n' >"${TMPROOT}/bad/lib/probe-status.bash"
# A load cut short, as a `source <(curl ...)` can be: probe_yes alone, its stop helper missing.
{
    printf '# shellcheck shell=bash\n'
    PATH="${TMPROOT}/bin:${PATH}" bash -c 'source "$1" && declare -f probe_yes' _ "${LIB}"
} >"${TMPROOT}/cut/lib/probe-status.bash"
SOURCE_LINE="$(cat <<'EOF'
{ source "$(dirname "${BASH_SOURCE[0]}")/lib/probe-status.bash" && [[ ${_PROBE_STATUS_LOADED:-} == 1 ]]; } || { echo "scripts/lib/probe-status.bash is missing from this checkout or did not load: a checkout pinned (RUN_BASH_GIT_REF) to a commit from before the lib, or a damaged copy" >&2; exit 1; }
EOF
)"

# run DIR BODY: run BODY as a script in DIR after PRELUDE (errexit, nounset and pipefail by
# default) and the source line; sets OUT, ERR and RC. WRAP, when set, is the shell that starts
# the script (its "$0").
run() {
    printf '#!/usr/bin/env bash\n%s\n%s\n%s\n' "${PRELUDE:-set -euo pipefail}" "${SOURCE_LINE}" "$2" >"$1/child.bash"
    RC=0
    OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash -c "${WRAP:-exec bash \"\$0\"}" "$1/child.bash" 2>"${TMPROOT}/err")" || RC=$?
    ERR="$(<"${TMPROOT}/err")"
}
case_in() { run "${TMPROOT}/run" "$@"; }
has() { if [[ "$1" == *"$2"* ]]; then echo yes; else echo no; fi; }
stopped() {
    if [[ ${RC} -ne 0 && ${OUT} != *after* ]]; then echo stopped; else echo "went on (status ${RC}, stdout '${OUT}')"; fi
}

case_in 'if probe_yes 1 stub 0; then echo yes; else echo "no"; fi; echo after'
check "the probe's 0 is a yes" "${RC}:${OUT}" "0:yes
after"

case_in 'if probe_yes 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "the probe's no code is a no and the script goes on" "${RC}:${OUT}" "0:no
after"

case_in 'if probe_yes 1 grep -q x "'"${TMPROOT}"'/no-such-file"; then echo yes; else echo "no"; fi; echo after'
check "grep's status 2 on a file it cannot read stops the script" "$(stopped)" stopped
check "with grep's status" "${RC}" 2
check "the message names the command" "$(has "${ERR}" "grep")" yes
check "the message names the status" "$(has "${ERR}" "status 2")" yes

case_in 'if probe_yes 1 stub 2; then echo yes; else echo "no"; fi; echo after'
check "another status stops the script inside if" "$(stopped)" stopped

PRELUDE=':' case_in 'probe_yes 1 stub 2 || answer=no; echo after'
check "it stops without errexit too" "$(stopped)" stopped

case_in 'if probe_yes 1 stub TERM; then echo yes; else echo "no"; fi; echo after'
check "a probe killed by a signal stops the script" "$(stopped)" stopped
check "the message names the signal" "$(has "${ERR}" "signal TERM")" yes

case_in 'if probe_yes 0 stub 1; then echo yes; else echo "no"; fi; echo after'
check "0 as the no code is refused" "$(stopped)" stopped

case_in 'if probe_yes 1; then echo yes; else echo "no"; fi; echo after'
check "no command is refused" "$(stopped)" stopped

run "${TMPROOT}/nolib" 'if probe_yes 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "a missing lib file stops at the source line" "$(stopped)" stopped
check "and says so" "$(has "${ERR}" "probe-status.bash is missing from this checkout or did not load")" yes

run "${TMPROOT}/old" 'if probe_yes 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "a lib file without probe_yes stops at the source line" "$(stopped)" stopped

PRELUDE=':' run "${TMPROOT}/bad" 'if probe_yes 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "a function called after a failed source stops, never reads as no" "$(stopped)" stopped

PRELUDE=':' run "${TMPROOT}/cut" 'if probe_yes 1 stub 2; then echo yes; else echo "no"; fi; echo after'
check "a load cut short after probe_yes stops at the source line" "$(stopped)" stopped
check "and says so" "$(has "${ERR}" "probe-status.bash is missing from this checkout or did not load")" yes

case_in 'if probe_yes 1 stub 255; then echo yes; else echo "no"; fi; echo after'
check "a real status 255 (ssh, rsync) stops the script" "$(stopped)" stopped
check "with status 255" "${RC}" 255
check "the message names status 255" "$(has "${ERR}" "status 255")" yes
check "and claims no signal, 255 being none" "$(has "${ERR}" "signal")" no
check "and kill's own error for a status with no signal never reaches stderr" "$(has "${ERR}" "invalid signal specification")" no

case_in 'if probe_yes 1 stub 130; then echo yes; else echo "no"; fi; echo after'
check "a real status 130 stops the script" "$(stopped)" stopped
check "the message gives the status and the signal only as a maybe" "$(has "${ERR}" "status 130 (signal INT if it was killed)")" yes
check "and never says it was killed" "$(has "${ERR}" "killed by")" no

case_in 'if probe_yes 18446744073709551617 stub 1; then echo yes; else echo "no"; fi; echo after'
check "a NO_CODE over 3 digits is refused, never wrapped to 1" "$(stopped)" stopped

# Pinned limit: inside $( ) the stop ends only the substitution, so the caller reads it as no.
IN_SUBSTITUTION="$(cat <<'EOF'
if x=$(probe_yes 1 stub 2); then echo yes; else echo "no"; fi; echo after
EOF
)"
case_in "${IN_SUBSTITUTION}"
check "inside \$( ) a failure reads as no (no caller may use that form)" "${RC}:${OUT}" "0:no
after"

# A bare source into an interactive shell is refused; one in a subshell of it loads.
interactive() {
    RC=0
    OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash --norc -i -c "$1" _ "${LIB}" 2>"${TMPROOT}/err" </dev/null)" || RC=$?
    ERR="$(<"${TMPROOT}/err")"
}
BARE_SOURCE="$(cat <<'EOF'
source "$1"; echo "rc=$? $(declare -F probe_yes)"
EOF
)"
SUBSHELL_SOURCE="$(cat <<'EOF'
( source "$1" && [[ ${_PROBE_STATUS_LOADED:-} == 1 ]] && declare -F probe_yes )
EOF
)"
interactive "${BARE_SOURCE}"
check "a bare source from an interactive shell is refused" "${OUT}" "rc=1 "
check "and says so" "$(has "${ERR}" "probe-status.bash: not for an interactive shell")" yes

interactive "${SUBSHELL_SOURCE}"
check "a source in a subshell of an interactive shell loads" "${RC}:${OUT}" "0:probe_yes"

# run.bash's shape: the body in a subshell of a shell that is not the script's own. The parent
# ignores TERM and must outlive the stop: the library sends no signal to $$.
IN_SUBSHELL="$(cat <<'EOF'
trap "" TERM; ( exec bash "$0" ); echo "parent-alive $?"
EOF
)"
SOURCED_IN_SUBSHELL="$(cat <<'EOF'
trap "" TERM; ( source "$0" ); echo "parent-alive $?"
EOF
)"
WRAP="${IN_SUBSHELL}" case_in 'if probe_yes 1 stub 1; then echo yes; else echo "no"; fi; echo after'
check "it loads in a subshell whose parent ignores TERM, and answers" "${RC}:${OUT}" "0:no
after
parent-alive 0"

WRAP="${IN_SUBSHELL}" case_in 'if probe_yes 1 stub 2; then echo yes; else echo "no"; fi; echo after'
check "there a failure ends the subshell, and only the subshell" "${RC}:${OUT}" "0:parent-alive 2"

WRAP="${SOURCED_IN_SUBSHELL}" case_in 'if probe_yes 1 stub 2; then echo yes; else echo "no"; fi; echo after'
check "sourced in that subshell, as (source <(curl ...)) does, the same" "${RC}:${OUT}" "0:parent-alive 2"

printf '\npassed: %d   failed: %d\n' "${PASSED}" "${FAILED}"
if [[ "${FAILED}" -gt 0 ]]; then
    printf 'test-probe-status-lib: FAILED\n'
    exit 1
fi
printf 'test-probe-status-lib: PASSED\n'
