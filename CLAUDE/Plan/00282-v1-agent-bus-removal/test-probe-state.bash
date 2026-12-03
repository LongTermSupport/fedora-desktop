#!/usr/bin/env bash
# test-probe-state.bash — runs the triage's two probes against stub host commands, in the container.
#
# The stubs model what the first laptop run met: the sudoers drop-in directory is listable only
# under sudo, the v1 journal is large, and a failing command's cause must reach the log. They
# also model a host where no v1 unit ever logged (journalctl -u with an unmatched pattern exits
# 1 there) and a failing read inside a probe-usage pipeline. Each check names what it proves.
# EXIT CODES: 0 every check passed; 1 a check failed.
set -euo pipefail

here="$(dirname -- "${BASH_SOURCE[0]}")"
work="$(mktemp -d)"
trap 'rm -r -- "${work}"' EXIT
stubs="${work}/bin"
mkdir -p "${stubs}" "${work}/home"
printf 'ccy-teams list\nls\n' >"${work}/home/.bash_history"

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
# find answers for the sudoers drop-ins only as root, as on a Fedora host.
cat >"${stubs}/find" <<'EOF'
#!/usr/bin/env bash
case "$*" in *sudoers.d*) ;; *) exit 0 ;; esac
if [[ -z "${STUB_ROOT:-}" ]]; then
    printf 'find: sudoers.d: Permission denied\n' >&2
    exit 1
fi
printf 'sudoers.d/agent-bus-team\n'
EOF
# The journal: its unit index (-F), the v1 units' entries (-u, as -o json writes them: two on
# 2026-11-20, one on 2026-11-21, one systemd line about a unit), and sudo's log (_COMM=sudo).
cat >"${stubs}/journalctl" <<'EOF'
#!/usr/bin/env bash
case "$*" in
    *-F*)
        printf 'sshd.service\ninit.scope\n'
        [[ -n "${STUB_NO_V1:-}" ]] || printf 'agent-bus-a.service\nagent-bus-b.service\n'
        ;;
    *_COMM=sudo*)
        if [[ -n "${STUB_SUDOLOG_FAIL:-}" ]]; then
            printf 'Failed to open journal: Permission denied\n' >&2
            exit 1
        fi
        printf 'sudo: x : COMMAND=/usr/local/bin/agent-bus-install apply\n'
        ;;
    *-u*)
        [[ "$*" == *"-u agent-bus-a.service -u agent-bus-b.service"* ]] || exit 3
        e='{"__REALTIME_TIMESTAMP":"%s","_SYSTEMD_UNIT":"%s","MESSAGE":"RAW-JOURNAL-LINE"}\n'
        printf "${e}" 1795132800000000 agent-bus-a.service 1795132801000000 agent-bus-a.service
        printf '{"__REALTIME_TIMESTAMP":"1795132802000000","_SYSTEMD_UNIT":"init.scope","UNIT":"agent-bus-a.service"}\n'
        printf "${e}" 1795219200000000 agent-bus-b.service
        ;;
    *) exit 2 ;;
esac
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
# run <name> <probe> [VAR=value...]: runs a probe with the stubs first on PATH; sets status.
run() {
    local name="$1" probe="$2"
    shift 2
    status=0
    env "$@" HOME="${work}/home" PATH="${stubs}:${PATH}" \
        bash "${here}/${probe}" "${work}/${name}.md" 2>"${work}/${name}.err" || status=$?
}

run state probe-state.bash
check "a host whose sudoers drop-ins only root can list answers every question (exit ${status})" \
    test "${status}" -eq 0
check "the installed-files probe finds the sudoers drop-in" grep -q "sudoers.d/agent-bus-team" "${work}/state.md"
check "the journal is counted per day and unit, systemd's line about a unit under that unit" \
    grep -qE "^ *3 2026-11-20[[:space:]]+agent-bus-a.service$" "${work}/state.md"
check "the journal is counted per day and unit (1 on day two)" \
    grep -qE "^ *1 2026-11-21[[:space:]]+agent-bus-b.service$" "${work}/state.md"
raw_seen=no
if grep -q RAW-JOURNAL-LINE "${work}/state.md"; then
    raw_seen=yes
fi
check "no raw journal line reaches the report" test "${raw_seen}" = no

run nov1 probe-state.bash STUB_NO_V1=1
check "a host where no v1 unit ever logged answers every question (exit ${status})" test "${status}" -eq 0
check "and says so in the report" grep -q "no system unit named agent-bus\* has ever logged" "${work}/nov1.md"

run nmfail probe-state.bash STUB_NMCLI_FAIL=1
check "a failing question fails the probe (exit ${status})" test "${status}" -eq 1
check "the failure line in the log names its cause" \
    grep -q "WARN.*exit 8.*NetworkManager is not running" "${work}/nmfail.err"

run usage probe-usage.bash
check "probe-usage answers every question on a host with no export (exit ${status})" test "${status}" -eq 0
check "probe-usage counts the sudo log's v1 verbs" grep -qE "^ *1 COMMAND=/usr/local/bin/agent-bus-install apply$" "${work}/usage.md"
check "probe-usage counts the v1 commands in the shell history" grep -qE "^ *1 ccy-teams list$" "${work}/usage.md"

run sudolog probe-usage.bash STUB_SUDOLOG_FAIL=1
check "a failed read inside a probe-usage pipeline fails the probe (exit ${status})" test "${status}" -eq 1
check "and its cause is in the log" grep -q "WARN.*sudo's log.*Permission denied" "${work}/sudolog.err"

exit "${failures}"
