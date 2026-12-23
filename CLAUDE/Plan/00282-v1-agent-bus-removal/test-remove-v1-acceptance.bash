#!/usr/bin/env bash
# test-remove-v1-acceptance.bash — runs remove-v1-acceptance.bash against recording fakes, in the
# container, to prove that check 5 passes only on the firewall query's own "no".
#
# The script runs byte for byte as committed, copied into a throwaway tree whose ansible.cfg
# makes that tree its repo root and whose CLAUDE/Plan/_planlib.inc.bash is a stand-in: the real
# library refuses a container and runs ansible, and neither is under test here. Every host
# command the script reaches is a fake first on PATH; sudo runs only the fakes. Each check
# names what it proves.
# EXIT CODES: 0 every check passed; 1 a check failed.
set -euo pipefail

here="$(dirname -- "${BASH_SOURCE[0]}")"
work="$(mktemp -d)"
trap 'rm -r -- "${work}"' EXIT
stubs="${work}/bin"
tree="${work}/tree"
mkdir -p "${stubs}" "${work}/home" "${work}/state/agent-bus" "${tree}/CLAUDE/Plan/00282-v1-agent-bus-removal"
: >"${tree}/ansible.cfg"
cp -- "${here}/remove-v1-acceptance.bash" "${tree}/CLAUDE/Plan/00282-v1-agent-bus-removal/"
printf 'public\trule family="ipv4" source address="192.0.2.0/24" accept\n' \
    >"${work}/state/agent-bus/firewalld.rules"

# The stand-in library: the calls the script makes, with no container refusal, no sudo prompt
# and no log, and a removal play that always refuses, naming the evidence it was given.
cat >"${tree}/CLAUDE/Plan/_planlib.inc.bash" <<'EOF'
plan_init() { :; }
plan_mode() { :; }
plan_parse_common_flags() { PLAN_REMAINING_ARGS=("$@"); }
plan_require_host() { :; }
plan_prime_sudo() { :; }
plan_start_log() { :; }
plan_ansible_playbook() {
    printf 'REFUSED: v1 still has a team (%s)\n' "$*"
    return 2
}
EOF

# sudo -n <cmd>: records the call, then refuses as sudo does when the call matches the glob in
# STUB_SUDO_REFUSE, else runs <cmd>.
cat >"${stubs}/sudo" <<'EOF'
#!/usr/bin/env bash
[[ "$1" == -n ]] && shift
printf 'sudo %s\n' "$*" >>"${STUB_CALLS}"
if [[ -n "${STUB_SUDO_REFUSE:-}" && "$*" == ${STUB_SUDO_REFUSE} ]]; then
    printf 'sudo: a password is required\n' >&2
    exit 1
fi
exec "$@"
EOF
# firewall-cmd --query-rich-rule: STUB_FW is absent ("no", 1), present ("yes", 0) or down
# (firewalld not running, 252).
cat >"${stubs}/firewall-cmd" <<'EOF'
#!/usr/bin/env bash
printf 'firewall-cmd %s\n' "$*" >>"${STUB_CALLS}"
case "${STUB_FW}" in
    absent) printf 'no\n'; exit 1 ;;
    present) printf 'yes\n'; exit 0 ;;
    down) printf 'FirewallD is not running\n' >&2; exit 252 ;;
esac
exit 99
EOF
# find: the state roots and their firewall record live under the work tree; nothing else of v1.
cat >"${stubs}/find" <<'EOF'
#!/usr/bin/env bash
case "$*" in
    "/etc /var/lib -maxdepth 1 "*) printf '%s\n' "${STUB_STATE}/agent-bus" ;;
    *"-name firewalld.rules"*) printf '%s\n' "${STUB_STATE}/agent-bus/firewalld.rules" ;;
esac
exit 0
EOF
# getent passwd: no v1 user (2), and the running user's home in the work tree.
cat >"${stubs}/getent" <<'EOF'
#!/usr/bin/env bash
[[ "$2" == agent-bus ]] && exit 2
printf '%s:x:1000:1000::%s:/bin/bash\n' "$2" "${STUB_HOME}"
EOF
cat >"${stubs}/systemctl" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat >"${stubs}/nmcli" <<'EOF'
#!/usr/bin/env bash
printf 'lo\n'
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
# run <name> [VAR=value...]: runs the acceptance with the fakes first on PATH; sets status.
run() {
    local name="$1"
    shift
    status=0
    : >"${work}/${name}.calls"
    env "$@" USER=tester STUB_CALLS="${work}/${name}.calls" STUB_STATE="${work}/state" \
        STUB_HOME="${work}/home" PATH="${stubs}:${PATH}" \
        bash "${tree}/CLAUDE/Plan/00282-v1-agent-bus-removal/remove-v1-acceptance.bash" \
        >"${work}/${name}.out" 2>"${work}/${name}.err" </dev/null || status=$?
    # grep's 1 is "no such line"; any other failure is the suite's own, never a "not passed".
    local grepStatus=0
    grep -q '^✓ 5\. ' "${work}/${name}.out" || grepStatus=$?
    case "${grepStatus}" in
        0) passed5=yes ;;
        1) passed5=no ;;
        *)
            printf 'FATAL grep of %s.out failed with exit %s\n' "${name}" "${grepStatus}" >&2
            exit 1
            ;;
    esac
}
query='--zone=public --query-rich-rule=rule family="ipv4" source address="192.0.2.0/24" accept'

run absent STUB_FW=absent
check "a rule the query answers no for (exit 1, no) passes check 5 (exit ${status})" test "${passed5}" = yes
check "and the acceptance is ACCEPTED" test "${status}" -eq 0
check "the query asked for the recorded rule in its zone" grep -q -F -- "${query}" "${work}/absent.calls"

run present STUB_FW=present
check "a rule the query answers yes for fails check 5 (exit ${status})" test "${passed5}" = no
check "and names the rule" grep -q 'found: public: rule family="ipv4"' "${work}/present.out"
check "and the acceptance is REJECTED" test "${status}" -eq 1

run refused STUB_FW=absent 'STUB_SUDO_REFUSE=firewall-cmd *'
check "a refused sudo on the query (exit 1, no no) does not pass check 5 (exit ${status})" test "${passed5}" = no
check "and the acceptance is not ACCEPTED" test "${status}" -ne 0
check "and the query and its exit are named" grep -q 'firewall-cmd.*exit 1' "${work}/refused.err"

run down STUB_FW=down
check "firewalld down (exit 252) does not pass check 5 (exit ${status})" test "${passed5}" = no
check "and the acceptance is not ACCEPTED" test "${status}" -ne 0
check "and the query and its exit are named" grep -q 'firewall-cmd.*exit 252' "${work}/down.err"

run rootsread STUB_FW=absent 'STUB_SUDO_REFUSE=find /etc /var/lib *'
check "a refused sudo on the state-root search stops the run (exit ${status})" test "${status}" -ne 0
check "and check 5 is not passed" test "${passed5}" = no

run recordsearch STUB_FW=absent 'STUB_SUDO_REFUSE=find * -name firewalld.rules *'
check "a refused sudo on the record search stops the run (exit ${status})" test "${status}" -ne 0
check "and check 5 is not passed" test "${passed5}" = no

run recordread STUB_FW=absent 'STUB_SUDO_REFUSE=cat *'
check "a refused sudo on the record read stops the run (exit ${status})" test "${status}" -ne 0
check "and check 5 is not passed" test "${passed5}" = no

exit "${failures}"
