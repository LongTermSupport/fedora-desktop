#!/usr/bin/env bash
# test-probe-state.bash — runs probe-state.bash against stub host commands, in the container.
#
# The stubs model the host faults the first laptop run met: the sudoers drop-in directory is
# listable only under sudo, the v1 journal is large, and a failing command's cause must reach
# the log. Each check names what it proves. EXIT CODES: 0 every check passed; 1 a check failed.
set -euo pipefail

here="${BASH_SOURCE[0]%/*}"
work="$(mktemp -d)"
trap 'rm -r -- "${work}"' EXIT
stubs="${work}/bin"
mkdir -p "${stubs}"

# sudo -n <cmd>: runs <cmd> with STUB_ROOT=1, which the privileged stubs below require.
cat >"${stubs}/sudo" <<'EOF'
#!/usr/bin/env bash
[[ "$1" == -n ]] && shift
STUB_ROOT=1 exec "$@"
EOF
cat >"${stubs}/systemctl" <<'EOF'
#!/usr/bin/env bash
printf '0 loaded units listed.\n'
EOF
cat >"${stubs}/ccy-teams" <<'EOF'
#!/usr/bin/env bash
printf '(no teams)\n'
EOF
cat >"${stubs}/nmcli" <<'EOF'
#!/usr/bin/env bash
if [[ -n "${STUB_NMCLI_FAIL:-}" ]]; then
    printf 'Error: NetworkManager is not running.\n' >&2
    exit 8
fi
printf 'lo\n'
EOF
# find and ls answer for the sudoers drop-ins only as root, as on a Fedora host.
cat >"${stubs}/find" <<'EOF'
#!/usr/bin/env bash
case "$*" in *sudoers.d*) ;; *) exit 0 ;; esac
if [[ -z "${STUB_ROOT:-}" ]]; then
    printf 'find: sudoers.d: Permission denied\n' >&2
    exit 1
fi
printf 'sudoers.d/agent-bus-team\n'
EOF
cat >"${stubs}/ls" <<'EOF'
#!/usr/bin/env bash
case "$*" in *sudoers.d*) ;; *) exit 0 ;; esac
if [[ -z "${STUB_ROOT:-}" ]]; then
    printf 'ls: cannot access sudoers.d: Permission denied\n' >&2
    exit 2
fi
printf 'sudoers.d/agent-bus-team\n'
EOF
# Three journal entries of two v1 units over two days, as journalctl -o json writes them.
cat >"${stubs}/journalctl" <<'EOF'
#!/usr/bin/env bash
for e in "1763640000000000 agent-bus-a.service" "1763640001000000 agent-bus-a.service" \
    "1763726400000000 agent-bus-b.service"; do
    read -r ts unit <<<"${e}"
    printf '{"__REALTIME_TIMESTAMP":"%s","_SYSTEMD_UNIT":"%s","MESSAGE":"RAW-JOURNAL-LINE"}\n' "${ts}" "${unit}"
done
EOF
chmod 755 "${stubs}"/*

failures=0
check() {
    local what="$1"
    shift
    if "$@"; then
        printf 'PASS %s\n' "${what}" >&2
    else
        printf 'FAIL %s\n' "${what}" >&2
        failures=1
    fi
}

report="${work}/report.md"
status=0
PATH="${stubs}:${PATH}" bash "${here}/probe-state.bash" "${report}" 2>"${work}/err" || status=$?
check "a host whose sudoers drop-ins only root can list answers every question (exit ${status})" \
    test "${status}" -eq 0
check "the installed-files probe finds the sudoers drop-in" grep -q "sudoers.d/agent-bus-team" "${report}"
check "the journal is counted per day and unit (2 on day one)" \
    grep -qE "^ *2 2025-11-20[[:space:]]+agent-bus-a.service$" "${report}"
check "the journal is counted per day and unit (1 on day two)" \
    grep -qE "^ *1 2025-11-21[[:space:]]+agent-bus-b.service$" "${report}"
raw_seen=no
if grep -q RAW-JOURNAL-LINE "${report}"; then
    raw_seen=yes
fi
check "no raw journal line reaches the report" test "${raw_seen}" = no

report2="${work}/report2.md"
status=0
STUB_NMCLI_FAIL=1 PATH="${stubs}:${PATH}" bash "${here}/probe-state.bash" "${report2}" 2>"${work}/err2" || status=$?
check "a failing question fails the probe (exit ${status})" test "${status}" -eq 1
check "the failure line in the log names its cause" \
    grep -q "WARN.*exit 8.*NetworkManager is not running" "${work}/err2"

exit "${failures}"
