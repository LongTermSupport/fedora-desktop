#!/usr/bin/env bash
# test-qnap-finder.bash — files/home/.local/bin/qnap-finder stops when the command it reads the
# network from fails, rather than reading the failure as "no interface" or an empty subnet
# (issue #719).
#
# The real script is run as a user (no ARP phase) with stand-in commands first on PATH: id, ip
# (the default route and the interface address), nmap (the port scan, writing its -oG file) and
# curl (the web UI probe).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="${REPO_ROOT}/files/home/.local/bin/qnap-finder"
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
cat >"${TMPROOT}/bin/id" <<'EOF'
#!/usr/bin/env bash
echo 1000
EOF
# ip: `route` prints the default route or fails with STUB_ROUTE_RC; `addr` the same with
# STUB_ADDR_RC. Several lines each, so an awk that stops reading early would be exercised.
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
# nmap writes STUB_NMAP_GREP to the file after -oG, and records the target it was given.
cat >"${TMPROOT}/bin/nmap" <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"${STUB_RAN}"
while [[ $# -gt 0 ]]; do
    [[ "$1" == -oG ]] && printf '%b' "${STUB_NMAP_GREP:-# Nmap done\n}" >"$2"
    shift
done
EOF
# curl: with -w the HTTP status, without it a page whose title names the model. With
# STUB_HTTPS_ONLY, :8080 does not answer and the HTTPS page is large (256 KiB after its title),
# so a reader that stops at the first match leaves most of it unread. With STUB_PAGE_ERROR the
# page request is an HTTP error with a page of its own: exit 22 and no page when asked to fail.
cat >"${TMPROOT}/bin/curl" <<'EOF'
#!/usr/bin/env bash
url="${*: -1}"
if [[ -n ${STUB_HTTPS_ONLY:-} && "$url" == *:8080/* ]]; then exit 7; fi
for a in "$@"; do [[ "$a" == -w ]] && { printf 200; exit 0; }; done
if [[ -n ${STUB_PAGE_ERROR:-} ]]; then
    for a in "$@"; do [[ "$a" == --fail ]] && exit 22; done
    printf '<html><head><title>QNAP 503 Service Unavailable</title></head></html>\n'
    exit 0
fi
printf '<html><head><title>QNAP TS-example</title></head>\n'
if [[ -n ${STUB_HTTPS_ONLY:-} ]]; then head -c 262144 /dev/zero | tr '\0' 'x'; echo; fi
printf '</html>\n'
EOF
chmod +x "${TMPROOT}/bin/"*

# run: run the script with the stand-ins; sets OUT (stdout and stderr), RC and RAN (what nmap
# was asked to scan).
run() {
    export STUB_RAN="${TMPROOT}/ran"
    : >"${STUB_RAN}"
    RC=0
    OUT="$(PATH="${TMPROOT}/bin:${PATH}" bash "${SCRIPT}" 2>&1)" || RC=$?
    RAN="$(<"${STUB_RAN}")"
}

echo "== a QNAP answers on :8080"
STUB_NMAP_GREP='Host: 192.0.2.20 ()\tStatus: Up\nHost: 192.0.2.20 ()\tPorts: 8080/open/tcp//http-proxy///\n' run
check "exit 0" "${RC}" "0"
check "scans the interface's subnet" "$(has "${RAN}" "192.0.2.10/24")" "yes"
check "reports the QNAP" "$(has "${OUT}" "QNAP #1: 192.0.2.20")" "yes"
check "with its title" "$(has "${OUT}" "Title: QNAP TS-example")" "yes"

echo "== a QNAP answers on HTTPS only, with a large page"
STUB_HTTPS_ONLY=1 STUB_NMAP_GREP='Host: 192.0.2.20 ()\tPorts: 8080/open/tcp//http-proxy///\n' run
check "exit 0" "${RC}" "0"
check "reports the QNAP at its HTTPS URL" "$(has "${OUT}" "URL:   https://192.0.2.20/")" "yes"

echo "== the page is an HTTP error: its title names no model, and it is no sign of a QNAP"
STUB_PAGE_ERROR=1 STUB_NMAP_GREP='Host: 192.0.2.20 ()\tPorts: 8080/open/tcp//http-proxy///\n' run
check "on :8080 exit 0" "${RC}" "0"
check "on :8080 the QNAP is reported" "$(has "${OUT}" "QNAP #1: 192.0.2.20")" "yes"
check "on :8080 the error page is no title" "$(has "${OUT}" "503 Service Unavailable")" "no"
STUB_PAGE_ERROR=1 STUB_HTTPS_ONLY=1 STUB_NMAP_GREP='Host: 192.0.2.20 ()\tPorts: 8080/open/tcp//http-proxy///\n' run
check "on HTTPS exit 0" "${RC}" "0"
check "on HTTPS none was found" "$(has "${OUT}" "No QNAP devices found.")" "yes"

echo "== nothing answers"
run
check "exit 0" "${RC}" "0"
check "says none was found" "$(has "${OUT}" "No QNAP devices found.")" "yes"

echo "== ip cannot read the routing table: it stops on ip's own error"
STUB_ROUTE_RC=2 run
check "a non-zero exit" "$([[ ${RC} -ne 0 ]] && echo yes || echo no)" "yes"
check "ip's error is shown" "$(has "${OUT}" "RTNETLINK answers")" "yes"
check "the failure is not reported as no interface" "$(has "${OUT}" "No default network interface found")" "no"
check "nothing is scanned" "${RAN}" ""

echo "== ip cannot read the interface's address: it stops, never scanning an empty subnet"
STUB_ADDR_RC=1 run
check "a non-zero exit" "$([[ ${RC} -ne 0 ]] && echo yes || echo no)" "yes"
check "nothing is scanned" "${RAN}" ""

printf '\npassed: %d failed: %d\n' "${PASSED}" "${FAILED}"
[[ ${FAILED} -eq 0 ]]
