#!/usr/bin/env bash
# Drive collect-diagnostics.bash's capture functions for real under fakes.
#
# WHY THIS EXISTS. collect-diagnostics.bash runs as root and reads the whole machine, so it is
# never run here. Its capture functions decide what each probe's file and manifest row say,
# and capture_treat_empty_as_clean rewrites a probe's non-zero exit to 0 ("clean") when the
# probe's output matches a pattern (ausearch's "<no matches>", systemctl's "0 unit files
# listed"). The suite loads the script's own function definitions (everything before its first
# probe, unchanged, so line numbers are the script's) and calls them against a fake probe on
# PATH. Everything the definitions run that reads the machine (id, getent, hostname, date) is
# a fake too. What the cases hold the script to: each file's text, the manifest row and the
# progress line, and that only the probe's own output can make a failure "clean" (issue #719).
#
# Seam: CD_TEST_SCRIPT runs another copy of the script.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
CD="${CD_TEST_SCRIPT:-$REPO_ROOT/scripts/collect-diagnostics.bash}"
if [ ! -f "$CD" ]; then
    echo "FAIL: $CD not found" >&2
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
        printf '  FAIL  %s\n        want: %q\n        got:  %q\n' "$label" "$want" "$got" >&2
    fi
}

# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
SCRATCH="$(suite_work_make "$REPO_ROOT" collect-diagnostics-test)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"
trap 'rm -rf "$SCRATCH"' EXIT
BIN="$SCRATCH/bin"
OUT="$SCRATCH/out"
LOG="$SCRATCH/calls.log"
FUNCS="$SCRATCH/functions.bash"
mkdir -p "$BIN"
export TEST_LOG="$LOG"

# ── the script's function definitions ─────────────────────────────────────────────────
# Everything before the first line that reports the collection starting: the argument check,
# the user lookups, the manifest header and the capture functions. No probe runs there.
first_probe_line="echo \"==> Collecting diagnostics for user '\$USER_LOGIN' (uid=\$USER_UID, home=\$USER_HOME)\" >&2"
if [ "$(LINE="$first_probe_line" awk '$0 == ENVIRON["LINE"] { n++ } END { print n + 0 }' "$CD")" != 1 ]; then
    echo "FAIL: $CD does not hold the line '$first_probe_line' exactly once" >&2
    exit 1
fi
script="$(cat "$CD")"
printf '%s' "${script%%"$first_probe_line"*}" >"$FUNCS"

# ── the fakes ─────────────────────────────────────────────────────────────────────────
cat >"$BIN/id" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'id %s\n' "$*" >>"$TEST_LOG"
echo 4242
EOF
cat >"$BIN/getent" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'getent %s\n' "$*" >>"$TEST_LOG"
echo "tester:x:4242:4242::/srv/tester:/bin/bash"
EOF
cat >"$BIN/hostname" <<'EOF'
#!/usr/bin/env bash
echo testhost
EOF
cat >"$BIN/date" <<'EOF'
#!/usr/bin/env bash
echo 2026-01-01T00:00:00+00:00
EOF
# The probe: records its name and argv, prints TEST_OUT on stdout and TEST_ERR on stderr
# (each only when set), and exits TEST_RC (default 0). systemctl and ausearch are this probe.
cat >"$BIN/probe" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s %s\n' "$(basename "$0")" "$*" >>"$TEST_LOG"
if [ -n "${TEST_OUT:-}" ]; then printf '%s\n' "$TEST_OUT"; fi
if [ -n "${TEST_ERR:-}" ]; then printf '%s\n' "$TEST_ERR" >&2; fi
exit "${TEST_RC:-0}"
EOF
cp "$BIN/probe" "$BIN/systemctl"
cp "$BIN/probe" "$BIN/ausearch"
# The driver: driver.bash <definitions> <output dir> <function> <args...> loads the
# definitions as the script would run them (output dir and user as its two arguments, its own
# strict mode), then calls the function.
cat >"$SCRATCH/driver.bash" <<'EOF'
source "$1" "$2" tester
shift 2
"$@"
EOF
chmod 755 "$BIN/id" "$BIN/getent" "$BIN/hostname" "$BIN/date" "$BIN/probe" "$BIN/systemctl" "$BIN/ausearch"

# run <function> <args...>: load the definitions with a fresh output directory and the user
# "tester", then call the function. Status in $rc, stderr in $err, the manifest's rows after
# its header in $rows, the fakes' calls in the log.
run() {
    rm -rf "$OUT"
    : >"$LOG"
    env PATH="$BIN:$PATH" bash "$SCRATCH/driver.bash" "$FUNCS" "$OUT" "$@" \
        >"$SCRATCH/stdout" 2>"$SCRATCH/stderr" </dev/null
    rc=$?
    err="$(cat "$SCRATCH/stderr")"
    out="$(cat "$SCRATCH/stdout")"
    rows="$(awk '$0 != "subdir\tname\texit_code"' "$OUT/_manifest.tsv")"
}
file() { cat "$OUT/$1.txt"; }
calls() { awk '!/^(id|getent) /' "$LOG"; }
lines() { printf '%s\n' "$@"; }
header() { # header <subdir/name> <command>
    lines "# Diagnostic: $1" "# Command  : $2" "# Captured : 2026-01-01T00:00:00+00:00" "# Host     : testhost"
}
clean_header() { # clean_header <subdir/name> <command> <pattern>
    header "$1" "$2"
    lines "# Note     : exit-non-zero with output matching /$3/" "#            is treated as 'clean / no findings' (rc=0)"
}

echo "=== capture ==="
TEST_OUT="Linux testhost" run capture 01-identity uname probe -a
check "exit 0: status 0, nothing on stdout, one ok line on stderr" "0 0" "$rc ${#out}"
check "  the progress line" "  ok    01-identity/uname" "$err"
check "  the manifest row" $'01-identity\tuname\t0' "$rows"
check "  the file: header, output, footer" \
    "$(header 01-identity/uname "probe -a" && lines "# ---- BEGIN OUTPUT ----" "Linux testhost" "# ---- END OUTPUT ----" "# Exit code: 0")" \
    "$(file 01-identity/uname)"
check "  the probe ran once with its argv" "probe -a" "$(calls)"
TEST_ERR="probe: failed" TEST_RC=3 run capture 02-hardware lscpu probe
check "a failing probe: the function still succeeds; its exit is in the row and the file" \
    "0 "$'02-hardware\tlscpu\t3' "$rc $rows"
check "  the progress line" "  rc=3   02-hardware/lscpu" "$err"
check "  the file keeps the probe's stderr and its exit" \
    "$(header 02-hardware/lscpu "probe" && lines "# ---- BEGIN OUTPUT ----" "probe: failed" "# ---- END OUTPUT ----" "# Exit code: 3")" \
    "$(file 02-hardware/lscpu)"

echo ""
echo "=== capture_treat_empty_as_clean ==="
UNITS=(systemctl list-unit-files --state=masked --no-pager)
TEST_OUT="sshd.service masked" run capture_treat_empty_as_clean 04-systemd masked-unit-files '0 unit files listed' "${UNITS[@]}"
check "exit 0: row 0, an ok line" "0 "$'04-systemd\tmasked-unit-files\t0'" yes" \
    "$rc $rows $([ "$err" = "  ok    04-systemd/masked-unit-files" ] && echo yes || echo no)"
check "  the file: the note in the header, no rewrite line" \
    "$(clean_header 04-systemd/masked-unit-files "${UNITS[*]}" '0 unit files listed' && lines "# ---- BEGIN OUTPUT ----" "sshd.service masked" "# ---- END OUTPUT ----" "# Exit code: 0")" \
    "$(file 04-systemd/masked-unit-files)"
check "  the probe ran once with its argv" "${UNITS[*]}" "$(calls)"
TEST_OUT="0 unit files listed." TEST_RC=1 run capture_treat_empty_as_clean 04-systemd masked-unit-files '0 unit files listed' "${UNITS[@]}"
check "systemctl's 1 with \"0 unit files listed\": clean, row 0, an ok line" \
    "0 "$'04-systemd\tmasked-unit-files\t0'" yes" \
    "$rc $rows $([ "$err" = "  ok    04-systemd/masked-unit-files" ] && echo yes || echo no)"
check "  the file records the original exit and the rewrite" \
    "$(clean_header 04-systemd/masked-unit-files "${UNITS[*]}" '0 unit files listed' && lines "# ---- BEGIN OUTPUT ----" "0 unit files listed." "# ---- END OUTPUT ----" "# Original exit code: 1 (rewritten to 0: matched clean pattern)" "# Exit code: 0")" \
    "$(file 04-systemd/masked-unit-files)"
AUDIT=(ausearch -m "AVC,USER_AVC" -ts boot)
TEST_ERR="<no matches>" TEST_RC=1 run capture_treat_empty_as_clean 05-logs selinux-denials '<no matches>' "${AUDIT[@]}"
check "ausearch's 1 with \"<no matches>\" on stderr: clean, row 0" "0 "$'05-logs\tselinux-denials\t0' "$rc $rows"
check "  the file records the original exit and the rewrite" \
    "$(clean_header 05-logs/selinux-denials "${AUDIT[*]}" '<no matches>' && lines "# ---- BEGIN OUTPUT ----" "<no matches>" "# ---- END OUTPUT ----" "# Original exit code: 1 (rewritten to 0: matched clean pattern)" "# Exit code: 0")" \
    "$(file 05-logs/selinux-denials)"

echo ""
echo "=== only the probe's own output is \"clean\" (issue #719) ==="
# The header written before the probe runs quotes the pattern. A failure is clean only when
# the probe's own output matches it; any other failure keeps its exit, in the row, the file
# and the progress line.
TEST_ERR="Error opening config file (Permission denied)" TEST_RC=1 \
    run capture_treat_empty_as_clean 05-logs selinux-denials '<no matches>' "${AUDIT[@]}"
check "ausearch's 1 with its own error: not rewritten, row 1" $'05-logs\tselinux-denials\t1' "$rows"
check "  the progress line names the exit" "  rc=1   05-logs/selinux-denials" "$err"
check "  the file keeps the exit, with no rewrite line" \
    "$(clean_header 05-logs/selinux-denials "${AUDIT[*]}" '<no matches>' && lines "# ---- BEGIN OUTPUT ----" "Error opening config file (Permission denied)" "# ---- END OUTPUT ----" "# Exit code: 1")" \
    "$(file 05-logs/selinux-denials)"
TEST_ERR="Failed to connect to bus: No such file or directory" TEST_RC=1 \
    run capture_treat_empty_as_clean 04-systemd masked-unit-files '0 unit files listed' "${UNITS[@]}"
check "systemctl's 1 failing to reach the bus: not rewritten, row 1" $'04-systemd\tmasked-unit-files\t1' "$rows"
TEST_RC=4 run capture_treat_empty_as_clean 05-logs audit-anomaly '<no matches>' ausearch -m ANOM_ABEND -ts boot
check "a silent exit 4: not rewritten, row 4, the file's exit 4" $'05-logs\taudit-anomaly\t4 # Exit code: 4' \
    "$rows $(awk '/^# Exit code:/' "$OUT/05-logs/audit-anomaly.txt")"
check "  the output directory holds only the probe's file and the manifest" \
    $'05-logs\n05-logs/audit-anomaly.txt\n_manifest.tsv' "$(cd "$OUT" && find . -mindepth 1 -printf '%P\n' | sort)"
# The clean-pattern grep failing to read (its 2) must leave the probe's exit: the probe's output
# matches the pattern here, so only the grep's failure can keep it from being rewritten. The
# fake grep answers 2 to the script's -qE read and is gone after this one run.
real_grep="$(command -v grep)"
cat >"$BIN/grep" <<EOF
#!/usr/bin/env bash
if [ "\$1" = "-qE" ]; then
    echo "grep: \$3: Input/output error" >&2
    exit 2
fi
exec "$real_grep" "\$@"
EOF
chmod 755 "$BIN/grep"
TEST_OUT="0 unit files listed." TEST_RC=1 \
    run capture_treat_empty_as_clean 04-systemd masked-unit-files '0 unit files listed' "${UNITS[@]}"
rm "$BIN/grep"
check "the clean-pattern grep cannot read (2): not rewritten, row 1, the file's exit 1" \
    $'04-systemd\tmasked-unit-files\t1 # Exit code: 1' \
    "$rows $("$real_grep" '^# Exit code:' "$OUT/04-systemd/masked-unit-files.txt")"

echo ""
echo "RESULT: passed: $passed failed: $failed"
if [ "$failed" -ne 0 ]; then
    exit 1
fi
