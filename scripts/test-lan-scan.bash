#!/usr/bin/env bash
# test-lan-scan.bash — files/home/.local/bin/lan-scan stops when a command it reads the network
# from fails, rather than reading the failure as "no interface", an empty subnet or no output
# (issue #719).
#
# The real script is run as root (id says 0, so it never re-runs itself under sudo) with
# stand-in commands first on PATH: id, ip (the default route and the interface address),
# arp-scan, nmap (writing its -oG file, or printing a report) and host (reverse DNS, which
# has no name for any address here).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="${REPO_ROOT}/files/home/.local/bin/lan-scan"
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
count() { grep -c -- "$2" <<<"$1" || [[ $? -eq 1 ]]; }

mkdir -p "${TMPROOT}/bin"
cat >"${TMPROOT}/bin/id" <<'EOF'
#!/usr/bin/env bash
echo 0
EOF
# ip: `route` prints the default route or fails with STUB_ROUTE_RC; `addr` the same with
# STUB_ADDR_RC. Several lines each, but too short to prove an awk that stops reading early
# safe under pipefail: the stub's printf ends before awk can exit, so no SIGPIPE is raised.
cat >"${TMPROOT}/bin/ip" <<'EOF'
#!/usr/bin/env bash
case "$2" in
route)
    [[ ${STUB_ROUTE_RC:-0} -ne 0 ]] && { echo "RTNETLINK answers: Operation not permitted" >&2; exit "${STUB_ROUTE_RC}"; }
    printf 'default via 192.0.2.1 dev eth0 proto dhcp metric 100\ndefault via 192.0.2.254 dev eth1 metric 600\n'
    ;;
addr)
    [[ ${STUB_ADDR_RC:-0} -ne 0 ]] && { echo "Device \"eth0\" does not exist." >&2; exit "${STUB_ADDR_RC}"; }
    printf '2: eth0: <UP>\n    inet 192.0.2.10/24 brd 192.0.2.255 scope global eth0\n    inet 192.0.2.11/24 scope global secondary eth0\n'
    ;;
esac
EOF
cat >"${TMPROOT}/bin/arp-scan" <<'EOF'
#!/usr/bin/env bash
echo "arp-scan $*" >>"${STUB_RAN}"
printf '192.0.2.20\t24:5e:be:00:00:01\tQNAP Systems, Inc.\n192.0.2.30\t02:00:00:00:00:02\tExample Vendor\n'
EOF
# nmap: with -oG it writes STUB_NMAP_GREP to that file; without it prints STUB_NMAP_OUT. It
# exits with STUB_NMAP_RC.
cat >"${TMPROOT}/bin/nmap" <<'EOF'
#!/usr/bin/env bash
echo "nmap $*" >>"${STUB_RAN}"
grepable=0
while [[ $# -gt 0 ]]; do
    [[ "$1" == -oG ]] && { printf '%b' "${STUB_NMAP_GREP:-# Nmap done\n}" >"$2"; grepable=1; }
    shift
done
[[ ${grepable} -eq 0 ]] && printf '%b' "${STUB_NMAP_OUT:-}"
exit "${STUB_NMAP_RC:-0}"
EOF
cat >"${TMPROOT}/bin/host" <<'EOF'
#!/usr/bin/env bash
echo "Host ${1}.in-addr.arpa. not found: 3(NXDOMAIN)"
exit 1
EOF
chmod +x "${TMPROOT}/bin/"*

# run ARG...: run the script with the stand-ins; sets OUT (stdout and stderr), RC and RAN (what
# arp-scan and nmap were asked to do).
run() {
    export STUB_RAN="${TMPROOT}/ran"
    : >"${STUB_RAN}"
    RC=0
    OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash "${SCRIPT}" "$@" 2>&1)" || RC=$?
    RAN="$(<"${STUB_RAN}")"
}
nonzero() { if [[ ${RC} -ne 0 ]]; then echo yes; else echo no; fi; }

echo "== scan: the QNAP is highlighted"
run scan
check "exit 0" "${RC}" "0"
check "scans on the default interface" "$(has "${RAN}" "--interface=eth0")" "yes"
check "finds the QNAP" "$(has "${OUT}" "Found 1 QNAP device(s)")" "yes"

echo "== scan: ip cannot read the routing table: it stops on ip's own error"
STUB_ROUTE_RC=2 run scan
check "a non-zero exit" "$(nonzero)" "yes"
check "ip's error is shown" "$(has "${OUT}" "RTNETLINK answers")" "yes"
check "the failure is not reported as no interface" "$(has "${OUT}" "No default network interface found")" "no"
check "nothing is scanned" "${RAN}" ""

echo "== scan: ip cannot read the interface's address: it stops, never scanning an empty subnet"
STUB_ADDR_RC=1 run scan
check "a non-zero exit" "$(nonzero)" "yes"
check "nothing is scanned" "${RAN}" ""

echo "== find-nas: a host with 8080 and 443 open, and no reverse DNS name"
STUB_NMAP_GREP='# Nmap scan\nHost: 192.0.2.20 ()\tStatus: Up\nHost: 192.0.2.20 ()\tPorts: 443/open/tcp//https///, 8080/open/tcp//http-proxy///\n# Nmap done\n' run find-nas
check "exit 0" "${RC}" "0"
check "one row for the host" "$(count "${OUT}" "192.0.2.20 ")" "1"
check "it is marked as a likely NAS" "$(has "${OUT}" "likely NAS")" "yes"
check "the tip is printed" "$(has "${OUT}" "Tip: Open")" "yes"

echo "== find-nas: no host has a port open"
run find-nas
check "exit 0" "${RC}" "0"
check "the tip is printed" "$(has "${OUT}" "Tip: Open")" "yes"

echo "== ports: nmap fails after printing part of its report"
STUB_NMAP_OUT='Nmap scan report for 192.0.2.20\n' STUB_NMAP_RC=1 run ports 192.0.2.20
check "a non-zero exit" "$(nonzero)" "yes"

echo "== ports: nmap succeeds"
STUB_NMAP_OUT='Nmap scan report for 192.0.2.20\nPORT     STATE SERVICE\n22/tcp   open  ssh\n' run ports 192.0.2.20
check "exit 0" "${RC}" "0"
check "the open port is listed" "$(has "${OUT}" "22/tcp   open  ssh")" "yes"

printf '\npassed: %d failed: %d\n' "${PASSED}" "${FAILED}"
[[ ${FAILED} -eq 0 ]]
